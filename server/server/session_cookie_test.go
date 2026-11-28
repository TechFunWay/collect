package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"smallgo/server/middleware"
)

// TestGatewaySessionCookieKeepsLogin 验证网关域上「账密登录 → 刷新不掉登录态」。
//
// 背景：飞牛统一网关会拦截应用自己的 Authorization 头，SPA 留在网关域名下时
// 应用 JWT 没有传输通道。前端因此在网关域停发 Authorization，登录态改由
// HttpOnly 会话 Cookie 承担。此前搜集通只在 authenticate 里「读」token Cookie，
// 却从不「种」它——于是手机端从飞牛 App 打开时，登录成功后 JWT 传不回应用，
// 下一次请求就没了登录态，表现为「一进去马上闪退回登录页」。
func TestGatewaySessionCookieKeepsLogin(t *testing.T) {
	r, _ := setupFnOSTestRouter(t)
	const base = "/app/techfunway-collect"

	// 先注册一个应用账号（账密路径，不绑定 NAS 身份）。
	if w := doFnOSJSON(r, http.MethodPost, base+"/api/auth/register", "1000", "nas-admin", map[string]string{
		"username": "cookie-admin", "password": "cookie-pass-123",
	}).Code; w != http.StatusOK {
		t.Fatalf("gateway register status %d", w)
	}

	// 网关连接上用账密登录（不绑定 NAS 身份，符合「账密登录不隐式认人」）。
	w := doFnOSJSON(r, http.MethodPost, base+"/api/auth/login", "1000", "nas-admin", map[string]string{
		"username": "cookie-admin", "password": "cookie-pass-123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("gateway login status %d body %s", w.Code, w.Body.String())
	}

	// 登录响应必须种出会话 Cookie，且 Path 落在网关前缀下。
	var sessionCookie *http.Cookie
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "token" {
			sessionCookie = cookie
		}
	}
	if sessionCookie == nil {
		t.Fatalf("gateway login did not set session cookie: %v", w.Result().Cookies())
	}
	if sessionCookie.Value == "" {
		t.Fatal("gateway session cookie is empty")
	}
	if !sessionCookie.HttpOnly {
		t.Fatal("gateway session cookie must be HttpOnly")
	}
	if sessionCookie.Path != base {
		t.Fatalf("gateway session cookie path = %q, want %q", sessionCookie.Path, base)
	}

	// 关键：下一次请求只带 Cookie、不带任何 Authorization（网关域的真实情形），
	// 登录态必须依然成立。
	req := httptest.NewRequest(http.MethodGet, base+"/api/auth/check", nil)
	req.AddCookie(sessionCookie)
	req = req.WithContext(middleware.MarkFnOSGateway(req.Context()))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("gateway check with cookie status %d body %s", rec.Code, rec.Body.String())
	}
	if decode(t, rec)["data"].(map[string]interface{})["authenticated"] != true {
		t.Fatalf("gateway session cookie did not keep login: %s", rec.Body.String())
	}

	// 退出登录必须清掉 Cookie，否则刷新后又被自动登录回来。
	w = doFnOSJSON(r, http.MethodPost, base+"/api/auth/logout", "", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("gateway logout status %d", w.Code)
	}
	cleared := false
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "token" && cookie.Value == "" && cookie.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatalf("gateway logout did not clear session cookie: %v", w.Result().Cookies())
	}
}

// TestDirectPortSkipsSessionCookie 验证直连端口维持纯 JWT：不该种 Cookie
// （否则浏览器会在同主机名下把令牌带给兄弟应用）。
func TestDirectPortSkipsSessionCookie(t *testing.T) {
	r, _, _ := setupTestRouter(t)
	if w := doJSON(r, http.MethodPost, "/api/auth/register", "", map[string]string{
		"username": "direct-admin", "password": "direct-pass-123",
	}).Code; w != http.StatusOK {
		t.Fatalf("direct register status %d", w)
	}
	w := doJSON(r, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": "direct-admin", "password": "direct-pass-123",
	})
	if w.Code != http.StatusOK {
		t.Fatalf("direct login status %d body %s", w.Code, w.Body.String())
	}
	for _, cookie := range w.Result().Cookies() {
		if cookie.Name == "token" {
			t.Fatalf("direct port must not set session cookie: %v", cookie)
		}
	}
}

// TestSessionCookieIgnoredOnDirectPort 验证直连端口上 Cookie 不被当凭证：
// 网关 Cookie 的 Path 只覆盖网关前缀，直连端口的请求拿不到它，也不该被采信。
func TestSessionCookieIgnoredOnDirectPort(t *testing.T) {
	r, _, _ := setupTestRouter(t)
	req := httptest.NewRequest(http.MethodGet, "/api/auth/check", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: "forged-token-value"})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("check status %d", rec.Code)
	}
	if decode(t, rec)["data"].(map[string]interface{})["authenticated"] != false {
		t.Fatalf("forged cookie must not authenticate: %s", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "forged-token-value") {
		t.Fatal("response leaked cookie value")
	}
}
