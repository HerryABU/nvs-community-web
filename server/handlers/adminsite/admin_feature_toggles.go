package adminsite

// admin_feature_toggles.go — 站长功能开关管理接口。
//
// GET  /api/admin/feature-toggles      读取功能目录与开关状态（仅站长）
// PUT  /api/admin/feature-toggles      保存开关状态（仅站长）
// GET  /api/feature-toggles            公开读取已关闭的功能键（前端隐藏入口用）

import (
	"net/http"

	"nvs-server/handlers/admincommon"
	"nvs-server/models"
	"nvs-server/utils/infra"

	"github.com/gin-gonic/gin"
)

// GetFeatureToggles 读取功能目录与开关状态。
func GetFeatureToggles(c *gin.Context) {
	if !admincommon.EnsureSuperAdmin(c) {
		return
	}
	defs := models.FeatureDefinitions()
	enabled := models.FeatureEnabledMap()
	items := make([]gin.H, 0, len(defs))
	for _, d := range defs {
		items = append(items, gin.H{
			"key": d.Key, "label": d.Label, "description": d.Description,
			"paths": d.Paths, "apiPrefixes": d.APIPrefixes,
			"enabled": enabled[d.Key],
		})
	}
	infra.Success(c, gin.H{"features": items})
}

// SaveFeatureToggles 保存功能开关（只接受已登记的键）。
func SaveFeatureToggles(c *gin.Context) {
	if !admincommon.EnsureSuperAdmin(c) {
		return
	}
	var req struct {
		Enabled map[string]bool `json:"enabled" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := models.SetFeatureToggles(req.Enabled); err != nil {
		infra.InternalError(c, "保存功能开关失败")
		return
	}
	infra.Success(c, gin.H{"message": "功能开关已保存"})
}

// PublicFeatureToggles 公开接口：返回已关闭的功能键，供前端隐藏入口（后端门禁仍是唯一真相）。
func PublicFeatureToggles(c *gin.Context) {
	enabled := models.FeatureEnabledMap()
	disabled := make([]string, 0)
	for k, v := range enabled {
		if !v {
			disabled = append(disabled, k)
		}
	}
	c.Header("Cache-Control", "no-cache")
	c.JSON(http.StatusOK, gin.H{"code": 0, "data": gin.H{"disabled": disabled}})
}
