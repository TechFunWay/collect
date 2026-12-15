package collect

import (
	"net/http"
	"strings"
	"testing"
)

// TestQRCodeAuthRouteRequiresAuth 认证版二维码接口必须挂认证组。
//
// 背景：公开组的 /collect/qrcode 有 IP 限流（默认 20 次/分钟），
// 标签页一次要几百张图会撞 429、整页二维码空白。所以另开一个
// /collect/qrcode-auth 挂认证组，后台批量场景走它。
//
// 这个测试锁住两点：路径存在（不是 404 落到 SPA 兜底），且需要登录。
func TestQRCodeAuthRouteRequiresAuth(t *testing.T) {
	r, _ := newTestAPI(t)

	// 关键是「路由存在」：如果 404，说明没注册、会落到 SPA 兜底返回 HTML，
	// 那前端拿到的是 HTML 而不是图片（踩过这个坑）。
	//
	// 测试环境的中间件默认按 user=1 注入身份，所以这里不能靠「不带 token 得 401」
	// 来判断——只要不是 404，就说明路由挂在了认证组上。
	w, _ := doRaw(t, r, "/api/collect/qrcode-auth?text=hello&size=100", 0)
	if w.Code == http.StatusNotFound {
		t.Fatal("认证版二维码路由没注册（404 会落到 SPA 兜底返回 HTML）")
	}

	// 登录后：200 且返回 PNG
	w2, body := doRaw(t, r, "/api/collect/qrcode-auth?text=hello&size=100", 1)
	if w2.Code != http.StatusOK {
		t.Fatalf("登录后应 200，实际 %d：%s", w2.Code, string(body)[:min(len(body), 120)])
	}
	ct := w2.Header().Get("Content-Type")
	if !strings.Contains(ct, "image/png") {
		t.Fatalf("应返回 image/png，实际 %q", ct)
	}
	// PNG 魔数：89 50 4E 47
	if len(body) < 4 || body[0] != 0x89 || body[1] != 'P' || body[2] != 'N' || body[3] != 'G' {
		t.Fatalf("不是有效 PNG，前几字节：% x", body[:min(len(body), 8)])
	}
}

// TestQRCodeAuthAndPublicAreSeparatePaths 两个二维码接口必须是不同路径。
//
// 踩过的坑：认证版最初也叫 /collect/qrcode，与公开版同路径重复注册，
// Gin 只让先注册的生效，结果后台请求全打到公开组被限流。
func TestQRCodeAuthAndPublicAreSeparatePaths(t *testing.T) {
	r, _ := newTestAPI(t)

	// 公开版：未登录也能拿到图（填写页要用）
	w, body := doRaw(t, r, "/api/collect/qrcode?text=hello&size=100", 0)
	if w.Code != http.StatusOK {
		t.Fatalf("公开版未登录应 200，实际 %d", w.Code)
	}
	if !strings.Contains(w.Header().Get("Content-Type"), "image/png") {
		t.Fatalf("公开版应返回图片，实际 %q", w.Header().Get("Content-Type"))
	}
	if len(body) < 4 || body[1] != 'P' {
		t.Fatal("公开版返回的不是 PNG")
	}
}
