package middleware

// feature_gate.go — 站长功能开关的**服务端**门禁。
//
// 只在后端拦截，前端隐藏入口只是体验优化，篡改 URL / 裸调 API 同样会被打回。
// 管理端（/admin、/api/admin）与登录、建站、静态资源等基础设施路径永远放行，
// 否则站长关闭功能后自己就进不了后台把它打开。

import (
	"fmt"
	"net/http"
	"strings"

	"nvs-server/config"
	"nvs-server/models"
	"nvs-server/models/social"
	"nvs-server/utils/infra"
	"nvs-server/utils/secure"

	"github.com/gin-gonic/gin"
)

// FeatureGate 功能开关门禁：关闭的功能对应前端路由与后端接口统一返回 403。
func FeatureGate() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if featureGateAlwaysAllowed(path) || featureGateAdmin(c) {
			c.Next()
			return
		}

		key := featureGateBlockedKey(path)
		if key == "" {
			c.Next()
			return
		}

		label := key
		for _, d := range models.FeatureDefinitions() {
			if d.Key == key {
				label = d.Label
				break
			}
		}
		if strings.HasPrefix(path, "/api/") {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"code":    infra.CodeForbidden,
				"message": fmt.Sprintf("「%s」功能已由站长关闭", label),
				"data":    gin.H{"feature": key, "feature_disabled": true},
			})
			return
		}

		home := config.URLPrefix
		if home == "" || !strings.HasPrefix(home, "/") {
			home = "/"
		} else {
			home = strings.TrimSuffix(home, "/") + "/"
		}
		c.Header("Cache-Control", "no-store")
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.AbortWithStatus(http.StatusForbidden)
		_, _ = c.Writer.WriteString(fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>功能已关闭 · NVS</title>
<style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#f5f7fa;color:#303133;font-family:system-ui,-apple-system,"Microsoft YaHei",sans-serif}
.card{background:#fff;border-radius:14px;padding:44px 48px;max-width:460px;text-align:center;box-shadow:0 8px 32px rgba(0,0,0,.08)}
h1{font-size:22px;margin:0 0 14px}p{color:#606266;line-height:1.8;margin:0 0 26px}
a{display:inline-block;background:#409eff;color:#fff;text-decoration:none;border-radius:8px;padding:10px 26px}</style></head>
<body><div class="card"><h1>「%s」功能已关闭</h1><p>该功能已由站长暂时关闭，如需访问请联系站点管理员。</p><a href="%s">返回首页</a></div></body></html>`, label, home))
	}
}

// featureGateBlockedKey 返回路径命中的已关闭功能键；空串表示放行。
func featureGateBlockedKey(path string) string {
	clean := strings.TrimPrefix(path, "/")
	seg := clean
	if i := strings.IndexByte(seg, '/'); i >= 0 {
		seg = seg[:i]
	}
	api := strings.HasPrefix(path, "/api/")
	for _, d := range models.FeatureDefinitions() {
		if models.IsFeatureEnabled(d.Key) {
			continue
		}
		if api {
			for _, prefix := range d.APIPrefixes {
				if path == prefix || strings.HasPrefix(path, prefix+"/") {
					return d.Key
				}
			}
			continue
		}
		for _, p := range d.Paths {
			if seg == p {
				return d.Key
			}
		}
	}
	return ""
}

// featureGateAlwaysAllowed 基础设施路径不受功能开关影响。
func featureGateAlwaysAllowed(path string) bool {
	always := []string{
		"/health", "/api/health", "/api/setup", "/install", "/setup",
		"/login", "/register", "/api/auth/", "/api/admin", "/admin",
		"/api/police", "/police", "/api/feature-toggles",
		"/api/site-info", "/api/nav-layout", "/api/maintenance",
		"/robots.txt", "/robot.txt", "/assets/", "/uploads/", "/sandbox/", "/hp/",
	}
	for _, p := range always {
		if path == p || strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// featureGateAdmin 站长/管理员不受门禁限制（SPA 页面请求没有鉴权上下文，这里从 cookie 就地解析）。
func featureGateAdmin(c *gin.Context) bool {
	if social.IsElevated(UserRole(c)) {
		return true
	}
	token, err := c.Cookie("token")
	if err != nil || token == "" {
		return false
	}
	claims, err := secure.ParseToken(token)
	if err != nil || claims == nil {
		return false
	}
	return social.IsElevated(claims.Role)
}
