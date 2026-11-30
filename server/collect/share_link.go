// 分享链接基址（2026-10-16）：搜集通的分享链接是发给**没有 NAS 账号的队员**
// 免登录填写的，而飞牛统一网关会在转发到应用之前校验 NAS 登录态——网关路径上
// 队员打开只会拿到纯文本 "invalid token"（飞牛接入层 nginx 直出，请求根本到不了
// 应用）。所以网关域上必须换成应用自己的直连地址（http://<Host>:<端口><前缀>），
// 直连监听器只认应用自己的账号，公开填写页才能被外人打开。
//
// 与 rental 的登记链接同思路（见 rental/server/rental/applications.go 的
// applyLinkBase）：主机名沿用组织者的请求 Host，IP 与 DDNS 域名都照用——域名
// 本身就是公网可达的入口，退化成本机局域网 IP 会让外网队员必打不开。
package collect

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"smallgo/server/config"
	"smallgo/server/middleware"
	"smallgo/server/sysconfig"
)

// shareBaseConfigKey 「分享链接基址」系统配置键（留空 = 自动推导）。
const shareBaseConfigKey = "collect_share_base"

func init() {
	sysconfig.RegisterConfig(sysconfig.ConfigDef{
		Key:         shareBaseConfigKey,
		Scope:       sysconfig.ScopeSystem,
		Type:        sysconfig.TypeString,
		Default:     "",
		Group:       "collect",
		Label:       "分享链接基址",
		Description: "分享给队员的填写链接用哪个域名开头。留空自动推导：网关域上沿用你当前访问飞牛的地址（DDNS 域名会自动用上），端口换成应用端口；直连端口上用当前访问地址。队员不在同一网络时，把公网地址填到这里，如 http://pai.example.com:8912（飞牛包会自动补 /app/techfunway-collect）",
	})
}

// shareLinkBase 计算分享链接的基址（末尾不带 /）。
//
// 返回：基址、这次请求是否走网关域、基址是否来自管理员配置。
func shareLinkBase(c *gin.Context, db *gorm.DB) (base string, viaGateway, configured bool) {
	viaGateway = middleware.OnFnOSGateway(c.Request.Context())

	// 管理员配置优先：只填域名/端口时补上网关前缀（飞牛模式下应用路由全在
	// /app/<包名> 下，少了这一段直连地址会 404）。
	if v, err := sysconfig.GetConfig(db, shareBaseConfigKey, 0); err == nil {
		if trimmed := strings.TrimRight(strings.TrimSpace(v), "/"); trimmed != "" {
			if config.C.FnOSApp && urlPathEmpty(trimmed) {
				trimmed += "/" + strings.Trim(config.C.GatewayPrefix, "/")
			}
			return trimmed, viaGateway, true
		}
	}

	// 应用在飞牛模式下的所有路由都挂在网关前缀下（直连端口同样如此，
	// 见 server.newDirectHandler），所以直连地址也要带前缀。
	prefix := ""
	if config.C.FnOSApp {
		prefix = "/" + strings.Trim(config.C.GatewayPrefix, "/")
	}

	if viaGateway {
		port := config.C.Port
		if port <= 0 {
			port = 8912
		}
		if host := gatewayDirectHost(c); host != "" {
			return "http://" + net.JoinHostPort(host, strconv.Itoa(port)) + prefix, true, false
		}
	}
	return strings.TrimRight(requestOrigin(c)+prefix, "/"), viaGateway, false
}

// gatewayDirectHost 在网关域上挑一个「应用直连地址」的主机名。
//
// 组织者多半是拿 NAS 的 IP/域名访问飞牛桌面的，请求 Host 就是那个地址，把它配上
// 应用端口即可。域名直接用（DDNS / fn Connect 域名本身就是公网可达的入口），
// IP 照用；localhost 与 .local 这类仅本机有意义的主机名排除，由配置覆盖。
func gatewayDirectHost(c *gin.Context) string {
	host := c.Request.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "" {
		return ""
	}
	if net.ParseIP(host) == nil && isLocalOnlyHost(host) {
		return ""
	}
	return host
}

// isLocalOnlyHost 判断主机名是否只在本机/本网段有意义（对队员无价值）。
func isLocalOnlyHost(host string) bool {
	lower := strings.ToLower(host)
	return lower == "localhost" || strings.HasSuffix(lower, ".localhost") || strings.HasSuffix(lower, ".local")
}

// requestOrigin 当前请求的来源（scheme://host）。
//
// X-Forwarded-Proto 只在飞牛网关域上采信：那里是网关自己注入的，来源可信。
// 直连端口上这个头完全由客户端控制——早先无条件采信，任何人 curl 带上
// `X-Forwarded-Proto: https` 就能让生成的 share_base 变成 https://，http 部署
// 下队员点开必然连不上（2026-10-18 审查实测复现）。scheme 仍优先取真实 TLS。
func requestOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil {
		scheme = "https"
	} else if middleware.OnFnOSGateway(c.Request.Context()) {
		if p := c.Request.Header.Get("X-Forwarded-Proto"); p != "" {
			scheme = strings.ToLower(strings.TrimSpace(p))
		}
	}
	return scheme + "://" + c.Request.Host
}

// urlPathEmpty 判断一个 URL 是否没有路径部分（决定要不要补网关前缀）。
func urlPathEmpty(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return true
	}
	return u.Path == "" || u.Path == "/"
}
