package loginsecurity

import (
	"log"
	"nvs-server/handlers/hctx"
	"nvs-server/middleware"
	"nvs-server/models"
	"nvs-server/models/apikey"
	"nvs-server/models/siteops"
	"nvs-server/utils/infra"
	"strconv"

	"github.com/gin-gonic/gin"
)

// ListMyLoginRecords GET /api/me/login-records — 查看本人登录记录（含风险标记与原因）。
func ListMyLoginRecords(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	if userID == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	page, _ := strconv.Atoi(c.Query("page"))
	pageSize, _ := strconv.Atoi(c.Query("page_size"))
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}

	var total int64
	base := models.DB.Model(&LoginRecord{}).Where("user_id = ?", userID)
	if err := base.Count(&total).Error; err != nil {
		infra.InternalError(c, "获取登录记录失败")
		return
	}
	var items []LoginRecord
	if err := base.Order("id desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(&items).Error; err != nil {
		infra.InternalError(c, "获取登录记录失败")
		return
	}
	var anomalyCount int64
	_ = models.DB.Model(&LoginRecord{}).
		Where("user_id = ? AND risk_level = ?", userID, RiskAnomaly).Count(&anomalyCount)

	infra.Success(c, gin.H{
		"total":         total,
		"anomaly_count": anomalyCount,
		"items":         items,
	})
}

// LogoutAllDevices POST /api/me/logout-all — 主动撤销所有设备的刷新令牌并清除当前 HttpOnly Cookie。
// 由于刷新令牌采用单 JTI 族设计，此操作会令全部会话在下一次续期时失效，相当于「退出所有设备」。
func LogoutAllDevices(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	if userID == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	if err := siteops.DeleteRefreshState(userID); err != nil {
		log.Printf("[loginsecurity] 退出所有设备失败（用户 %d）：%v", userID, err)
		infra.InternalError(c, "退出失败，请重试")
		return
	}
	apikey.RecordUserAudit(&apikey.UserAuditLog{
		UserID:    userID,
		Action:    apikey.AuditLogout,
		IP:        c.ClientIP(),
		UserAgent: c.Request.UserAgent(),
		Detail:    "主动退出所有设备",
		Result:    "success",
	})
	middleware.ClearTokenCookie(c)
	middleware.ClearRefreshCookie(c)
	infra.SuccessMessage(c, "已退出所有设备，请重新登录", nil)
}
