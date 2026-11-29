package adminsite

import (
	"nvs-server/handlers/admincommon"
	"nvs-server/handlers/admingov"
	"nvs-server/utils/infra"
	"strconv"

	"nvs-server/models"
	"nvs-server/security"

	"github.com/gin-gonic/gin"
)

// GET /api/admin/forums — 列出所有论坛（管理员）
func AdminListForums(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	forums, err := models.ListAllForums("")
	if err != nil {
		infra.InternalError(c, "获取论坛列表失败")
		return
	}
	infra.Success(c, forums)
}

// POST /api/admin/forums — 创建论坛（管理员）
func AdminCreateForum(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}

	var req struct {
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		Type        string `json:"type"`
		Zone        string `json:"zone"`
		ParentID    *uint  `json:"parent_id"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请填写论坛名称")
		return
	}
	if req.Type == "" {
		req.Type = "general"
	}

	forum := &models.Forum{
		Name:        req.Name,
		Description: req.Description,
		Type:        req.Type,
		Zone:        req.Zone,
		ParentID:    req.ParentID,
		SortOrder:   req.SortOrder,
	}
	if err := models.CreateForum(forum); err != nil {
		infra.InternalError(c, "创建论坛失败")
		return
	}
	infra.Success(c, forum)
}

// PUT /api/admin/forums/:id — 更新论坛（管理员）
func AdminUpdateForum(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		infra.BadRequest(c, "论坛编号不正确")
		return
	}

	forum, err := models.GetForumByID(uint(id))
	if err != nil {
		infra.NotFound(c, "论坛不存在")
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Type        *string `json:"type"`
		Zone        *string `json:"zone"`
		ParentID    *uint   `json:"parent_id"`
		SortOrder   *int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "无效的请求数据")
		return
	}

	if req.Name != nil {
		forum.Name = *req.Name
	}
	if req.Description != nil {
		forum.Description = *req.Description
	}
	if req.Type != nil {
		forum.Type = *req.Type
	}
	if req.Zone != nil {
		forum.Zone = *req.Zone
	}
	if req.ParentID != nil {
		forum.ParentID = req.ParentID
	}
	if req.SortOrder != nil {
		forum.SortOrder = *req.SortOrder
	}

	if err := models.UpdateForum(forum); err != nil {
		infra.InternalError(c, "更新论坛失败")
		return
	}
	infra.Success(c, forum)
}

// DELETE /api/admin/forums/:id — 删除论坛（软删除 + 留证）
func AdminDeleteForum(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		infra.BadRequest(c, "论坛编号不正确")
		return
	}

	if err := admingov.SoftDeleteContent(c, "forum", uint(id), "管理员删除论坛", "admin", "delete"); err != nil {
		if err == admingov.ErrContentNotFound {
			infra.NotFound(c, "论坛不存在")
		} else {
			infra.InternalError(c, err.Error())
		}
		return
	}
	infra.Success(c, gin.H{"message": "论坛已删除（留证）"})
}

// POST /api/admin/forums/:id/review — 审查自建论坛（通过/驳回）
func AdminReviewForum(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}

	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		infra.BadRequest(c, "论坛编号不正确")
		return
	}

	var req struct {
		Action string `json:"action" binding:"required"` // approve / reject
		Note   string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if req.Action != "approve" && req.Action != "reject" {
		infra.BadRequest(c, "无效的操作")
		return
	}

	status := "approved"
	if req.Action == "reject" {
		status = "rejected"
	}

	models.DB.Model(&models.Forum{}).Where("id = ?", id).Updates(map[string]interface{}{
		"review_status": status,
		"review_note":   security.SanitizePlainText(req.Note),
	})
	infra.Success(c, gin.H{"message": "已审查"})
}
