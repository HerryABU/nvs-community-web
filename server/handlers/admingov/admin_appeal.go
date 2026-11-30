package admingov

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"
	"nvs-server/handlers/admincommon"
	"nvs-server/handlers/hctx"
	"nvs-server/models"
	"nvs-server/models/platform"
	"nvs-server/utils/infra"
)

// ════════════════ 内容处置申诉 ════════════════
//
// 用户对自己的内容被拦截/隐藏/封禁有异时提交申诉；管理员复核后决定
// 维持或撤销处置。与举报（别人发现违规）分开存，语义不混。

var appealTargetTypes = map[string]bool{
	"novel": true, "chapter": true, "blog": true, "thread": true,
	"post": true, "comment": true, "feed": true, "forum": true,
}

// CreateAppeal POST /api/appeals — 用户提交申诉
func CreateAppeal(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var req struct {
		TargetType     string `json:"target_type" binding:"required"`
		TargetID       uint   `json:"target_id" binding:"required"`
		Source         string `json:"source"`
		DecisionReason string `json:"decision_reason"`
		Reason         string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if !appealTargetTypes[req.TargetType] {
		infra.BadRequest(c, "不支持的申诉对象类型")
		return
	}
	reason := bluemonday.UGCPolicy().Sanitize(req.Reason)
	if len([]rune(reason)) < 5 || len([]rune(reason)) > 2000 {
		infra.BadRequest(c, "申诉理由请写 5 到 2000 个字")
		return
	}
	if platform.HasPendingAppeal(userID, req.TargetType, req.TargetID) {
		infra.BadRequest(c, "这条内容已有申诉在处理中，请等待处理结果")
		return
	}

	a := &platform.Appeal{
		AppellantID:    userID,
		TargetType:     req.TargetType,
		TargetID:       req.TargetID,
		Source:         req.Source,
		DecisionReason: bluemonday.UGCPolicy().Sanitize(req.DecisionReason),
		Reason:         reason,
		Status:         "pending",
	}
	if err := models.DB.Create(a).Error; err != nil {
		infra.InternalError(c, "提交申诉失败")
		return
	}
	infra.Success(c, a)
}

// ListMyAppeals GET /api/me/appeals — 查看自己的申诉与处理结果
func ListMyAppeals(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var list []platform.Appeal
	if err := models.DB.Where("appellant_id = ?", userID).Order("id DESC").Limit(100).Find(&list).Error; err != nil {
		infra.InternalError(c, "获取申诉记录失败")
		return
	}
	infra.Success(c, gin.H{"list": list})
}

// ListAppeals GET /api/admin/appeals — 管理员复核列表
func ListAppeals(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	query := models.DB.Preload("Appellant").Order("id DESC")
	if s := c.Query("status"); s != "" {
		query = query.Where("status = ?", s)
	}
	var list []platform.Appeal
	query.Find(&list)
	infra.Success(c, gin.H{"list": list})
}

// HandleAppeal POST /api/admin/appeals/:id/handle — 管理员复核
//
// accepted 表示申诉成立：调用方（前端）据此提示用户内容已恢复。
// 实际恢复动作由管理员按处置来源执行（软删恢复 / 解除隐藏 / 撤销标记），
// 这里只记录复核结论，避免在处理申诉时越权自动改内容状态。
func HandleAppeal(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	adminID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		Status  string `json:"status" binding:"required"`
		Verdict string `json:"verdict"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || (req.Status != "accepted" && req.Status != "rejected") {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	var a platform.Appeal
	if models.DB.First(&a, id).Error != nil {
		infra.NotFound(c, "申诉不存在")
		return
	}
	if a.Status != "pending" {
		infra.BadRequest(c, "这条申诉已经处理过了")
		return
	}
	now := time.Now()
	if err := models.DB.Model(&platform.Appeal{}).Where("id = ?", id).Updates(map[string]interface{}{
		"status":      req.Status,
		"handler_id":  adminID,
		"verdict":     bluemonday.UGCPolicy().Sanitize(req.Verdict),
		"resolved_at": now,
	}).Error; err != nil {
		infra.InternalError(c, "处理申诉失败")
		return
	}
	infra.Success(c, gin.H{"message": "已处理申诉"})
}
