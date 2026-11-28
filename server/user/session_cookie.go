package user

// 网关域的会话 Cookie 通道（家族定调，medcare/session_cookie.go 为参考实现）：
// 飞牛统一网关会拦截应用自身的 Authorization 头，SPA 留在网关域名下时应用 JWT
// 没有传输通道。搜集通此前只在 authenticate 里「读」token Cookie，却从不「种」它——
// 于是网关域上登录成功后 JWT 传不回应用，下一次请求就没了登录态，前端被弹回登录页
// （手机端表现为「一进去马上闪退回登录页」）。
//
// 硬规矩（记忆 fnos-login-explicit-only）：账密登录/注册绝不读取网关注入身份，
// 这里只是给应用自己的会话补传输通道，不做任何隐式认人。

import (
	"net/http"

	"smallgo/server/middleware"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const sessionCookieName = "token"

// sessionCookieMaxAge 跟随登录令牌 TTL（login_expiry_days）；db 为 nil 时
// （单元测试）退回默认的 7 天。
func sessionCookieMaxAge(db *gorm.DB) int {
	if db == nil {
		return 7 * 24 * 3600
	}
	return int(loginTokenTTL(db).Seconds())
}

func setSessionCookie(c *gin.Context, prefix, token string, maxAge int) {
	if prefix == "" || token == "" {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, token, maxAge, prefix, "", false, true)
}

func clearSessionCookie(c *gin.Context, prefix string) {
	if prefix == "" {
		return
	}
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(sessionCookieName, "", -1, prefix, "", false, true)
}

// issueSessionCookie 在网关请求上为刚签发的令牌种会话 Cookie；
// 直连端口请求维持纯 JWT（Authorization 头），不种。
func issueSessionCookie(c *gin.Context, db *gorm.DB, prefix string, result map[string]interface{}) {
	if !middleware.OnFnOSGateway(c.Request.Context()) {
		return
	}
	token, _ := result["token"].(string)
	if token == "" {
		return
	}
	setSessionCookie(c, prefix, token, sessionCookieMaxAge(db))
}
