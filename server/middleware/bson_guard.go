package middleware

import (
	"mime"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// BSONGuard 拒绝 application/bson 请求体（CVE-2026-150704 纵深防御）。
//
// Gin ≤1.12.0 的 bsonBinding.BindBody 跳过 struct-tag 校验，攻击者可用
// Content-Type: application/bson 绕过 required/max 等约束。该 CVE 官方尚无补丁。
//
// NVS 当前所有 handler 均使用 ShouldBindJSON（强制 JSON binding，不按
// Content-Type 分派），因此这条攻击路径实际不可达；但作为纵深防御，统一在入口
// 拒绝该媒体类型，避免后续代码误用 Bind/ShouldBind 时重新打开攻击面。
//
// NVS 不使用 BSON 作为任何 API 的传输格式（mongo-driver 仅作间接依赖），
// 因此拒绝不会误伤正常业务。
func BSONGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		ct := c.GetHeader("Content-Type")
		if ct == "" {
			c.Next()
			return
		}
		mediaType, _, err := mime.ParseMediaType(ct)
		if err == nil && strings.EqualFold(mediaType, "application/bson") {
			c.AbortWithStatus(http.StatusUnsupportedMediaType)
			return
		}
		c.Next()
	}
}
