// share_link_test.go — 分享链接基址（2026-10-16）。
//
// 事实：飞牛统一网关路径 /app/techfunway-collect/… 会先在接入层校验 NAS 登录态，
// 未登录请求直接被 nginx 拦成纯文本 "invalid token"，请求到不了应用。队员没有
// NAS 账号，所以分享链接必须指向应用自己的直连地址（不校验 NAS 会话）。
package collect

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"smallgo/server/config"
	"smallgo/server/database"
	"smallgo/server/middleware"
	"smallgo/server/sysconfig"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

const shareTestPrefix = "/app/techfunway-collect"

// withFnOSConfig 临时把进程级配置切成飞牛模式。
func withFnOSConfig(t *testing.T, port int) {
	t.Helper()
	old := config.C
	config.C = config.Config{FnOSApp: true, GatewayPrefix: shareTestPrefix, Port: port}
	t.Cleanup(func() { config.C = old })
}

// gatewayContext 造一个「从网关 socket 进来」的 gin 上下文，Host 为网关地址。
func gatewayContext(host string) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Host = host
	c.Request = c.Request.WithContext(middleware.MarkFnOSGateway(c.Request.Context()))
	return c
}

// TestShareLinkBaseOnGatewayUsesDirectAddress：网关域上必须换成应用直连地址，
// 主机沿用组织者的 Host、端口换成服务端口（队员没有 NAS 账号，打不开网关路径）。
func TestShareLinkBaseOnGatewayUsesDirectAddress(t *testing.T) {
	withFnOSConfig(t, 8912)
	db := openTestDB(t)
	c := gatewayContext("172.18.99.151:5643")

	base, viaGateway, configured := shareLinkBase(c, db)
	if want := "http://172.18.99.151:8912" + shareTestPrefix; base != want {
		t.Fatalf("网关域上的分享基址 = %q，期望 %q", base, want)
	}
	if !viaGateway {
		t.Fatal("viaGateway 应为 true")
	}
	if configured {
		t.Fatal("未配置时应为 configured=false")
	}
}

// TestShareLinkBaseOnGatewayKeepsDomain：组织者用 DDNS 域名访问飞牛桌面时，
// 分享链接必须沿用该域名（端口换成应用端口），不能退化成本机内网 IP。
func TestShareLinkBaseOnGatewayKeepsDomain(t *testing.T) {
	withFnOSConfig(t, 8912)
	db := openTestDB(t)
	c := gatewayContext("m5plus.wycto.cc:5643")

	base, _, _ := shareLinkBase(c, db)
	if want := "http://m5plus.wycto.cc:8912" + shareTestPrefix; base != want {
		t.Fatalf("网关域（域名）上的分享基址 = %q，期望 %q", base, want)
	}
}

// TestShareLinkBaseHonorsConfigured：配置了基址就照用；只填域名端口时自动补前缀。
func TestShareLinkBaseHonorsConfigured(t *testing.T) {
	withFnOSConfig(t, 8912)
	db := openTestDB(t)
	c := gatewayContext("172.18.99.151:5643")

	if err := sysconfig.UpdateConfig(db, shareBaseConfigKey, "http://pai.example.com:8912/", 0); err != nil {
		t.Fatalf("set share base: %v", err)
	}
	base, _, configured := shareLinkBase(c, db)
	if want := "http://pai.example.com:8912" + shareTestPrefix; base != want {
		t.Fatalf("配置基址后的分享基址 = %q，期望 %q", base, want)
	}
	if !configured {
		t.Fatal("配置后 configured 应为 true")
	}
}

// TestGatewayDirectHostExcludesLocalOnly：localhost 与 .local 对本网段外无意义，
// 排除后由配置覆盖；IP 与公网域名照用。
func TestGatewayDirectHostExcludesLocalOnly(t *testing.T) {
	for _, c := range []struct{ host, want string }{
		{"nas.example.com:5643", "nas.example.com"},
		{"172.18.99.151:5643", "172.18.99.151"},
		{"localhost:5643", ""},
		{"mynas.local:5643", ""},
		{"", ""},
	} {
		if got := gatewayDirectHost(gatewayContext(c.host)); got != c.want {
			t.Errorf("gatewayDirectHost(%q) = %q，期望 %q", c.host, got, c.want)
		}
	}
}

// TestUrlPathEmptyShare：基址路径判定（决定要不要补网关前缀）。
func TestUrlPathEmptyShare(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"http://host:8912", true},
		{"http://host:8912/", true},
		{"http://pai.example.com/pai", false},
		{"http://pai.example.com/app/techfunway-collect", false},
	} {
		if got := urlPathEmpty(c.in); got != c.want {
			t.Errorf("urlPathEmpty(%q) = %v，期望 %v", c.in, got, c.want)
		}
	}
}

// openTestDB 建一个临时 SQLite 库并跑齐 AutoMigrate（sysconfig 表要在）。
func openTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "share-test.db")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&Collection{}, &Response{}, &Attachment{},
		&database.SystemConfig{}, &database.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

// directContext 造一个「直连端口进来」的 gin 上下文（不是网关 socket）。
func directContext(host string) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
	c.Request.Host = host
	return c
}

// TestRequestOriginIgnoresForwardedProtoOnDirectPort 锁住 2026-10-18 审查发现的问题：
// 直连端口上 X-Forwarded-Proto 完全由客户端控制，采信它会让攻击者或误配的反代
// 把分享链接的 scheme 改掉——http 部署下生成 https:// 链接，队员全部打不开。
func TestRequestOriginIgnoresForwardedProtoOnDirectPort(t *testing.T) {
	c := directContext("nas.example.com:8912")
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	if got, want := requestOrigin(c), "http://nas.example.com:8912"; got != want {
		t.Fatalf("直连端口伪造 X-Forwarded-Proto 后的 origin = %q，期望 %q（不得采信该头）", got, want)
	}

	// 不发该头时同样是 http（无 TLS）。
	c2 := directContext("nas.example.com:8912")
	if got, want := requestOrigin(c2), "http://nas.example.com:8912"; got != want {
		t.Fatalf("直连端口无头 origin = %q，期望 %q", got, want)
	}
}

// TestRequestOriginTrustsForwardedProtoOnGateway 网关域上该头是网关自己注入的，
// 仍然采信（反代 TLS 终结后需要它把 scheme 传下来）。
func TestRequestOriginTrustsForwardedProtoOnGateway(t *testing.T) {
	c := gatewayContext("nas.example.com:5643")
	c.Request.Header.Set("X-Forwarded-Proto", "https")
	if got, want := requestOrigin(c), "https://nas.example.com:5643"; got != want {
		t.Fatalf("网关域 origin = %q，期望 %q（应采信网关注入的头）", got, want)
	}
}

// TestRequestOriginPrefersTLSScheme：真实 TLS 优先于可伪造的头。
func TestRequestOriginPrefersTLSScheme(t *testing.T) {
	c := directContext("nas.example.com:8912")
	c.Request.Header.Set("X-Forwarded-Proto", "http")
	c.Request.TLS = &tls.ConnectionState{}
	if got, want := requestOrigin(c), "https://nas.example.com:8912"; got != want {
		t.Fatalf("TLS 请求 origin = %q，期望 %q", got, want)
	}
}

// TestShareLinkBaseDirectPortNotSpoofed 端到端：直连端口上伪造 X-Forwarded-Proto
// 不能改变分享基址。
func TestShareLinkBaseDirectPortNotSpoofed(t *testing.T) {
	withFnOSConfig(t, 8912)
	db := openTestDB(t)
	c := directContext("172.18.99.151:8912")
	c.Request.Header.Set("X-Forwarded-Proto", "https")

	base, _, _ := shareLinkBase(c, db)
	if want := "http://172.18.99.151:8912" + shareTestPrefix; base != want {
		t.Fatalf("直连端口伪造头后的分享基址 = %q，期望 %q", base, want)
	}
}
