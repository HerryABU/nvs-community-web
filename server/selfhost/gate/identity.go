// Package gate 提供反向代理（管理员自设路由 / 自托管项目路由）的「外人可见」门禁。
//
// 独立成叶子包的原因：
//   - 代理请求落到 Gin 的 NoRoute，不经过任何 /api 组的鉴权中间件，
//     c.Get("userID") 必为空 —— 必须「从请求自身（token cookie）就地解析」；
//   - 门禁策略（public/login/admin）是代理路由的属性，与 proxycore 的转发编排解耦，
//     放在这里避免 proxycore 依赖 models/social、utils/secure 形成环路。
package gate

import (
	"github.com/gin-gonic/gin"

	"nvs-server/models/social"
	"nvs-server/utils/infra"
	"nvs-server/utils/secure"
)

// 可见性取值（与前端表单、数据库字段一一对应）。
const (
	VisPublic = "public" // 任何人可访问（默认，兼容旧行为）
	VisLogin  = "login"  // 仅登录用户
	VisAdmin  = "admin"  // 仅管理端（super/admin/manager）
)

// Normalize 归一化可见性取值；空值/非法值一律退回 public（向后兼容旧路由）。
func Normalize(v string) string {
	switch v {
	case VisLogin, VisAdmin:
		return v
	default:
		return VisPublic
	}
}

// IdentityFromRequest 从请求自身解析登录态；不依赖 gin 上下文，可用于 NoRoute 代理入口。
// 只做 JWT 验签 + 过期校验，不查库、不校验设备绑定（代理请求多为 iframe/子资源，
// 不带 X-Device-Fingerprint，强制绑定会误拒正常登录用户）。
func IdentityFromRequest(c *gin.Context) (*secure.Claims, bool) {
	raw, err := c.Cookie("token")
	if err != nil || raw == "" {
		return nil, false
	}
	claims, err := secure.ParseToken(raw)
	if err != nil {
		return nil, false
	}
	return claims, true
}

// Allowed 判断当前请求是否满足可见性要求。
// 返回 (是否放行, 未放行的状态类别 "login"/"role")，由调用方决定响应形式。
func Allowed(c *gin.Context, visibility string) (bool, string) {
	switch Normalize(visibility) {
	case VisPublic:
		return true, ""
	case VisLogin:
		if _, ok := IdentityFromRequest(c); ok {
			return true, ""
		}
		return false, "login"
	case VisAdmin:
		claims, ok := IdentityFromRequest(c)
		if !ok {
			return false, "login"
		}
		if social.IsElevated(claims.Role) {
			return true, ""
		}
		return false, "role"
	}
	return true, ""
}

// Reject 按拒绝类别返回项目统一口径的 JSON 响应（401/403）。
func Reject(c *gin.Context, why string) {
	if why == "role" {
		infra.Forbidden(c, "该代理服务仅管理员可访问")
		return
	}
	infra.Unauthorized(c, "该代理服务需登录后访问")
}
