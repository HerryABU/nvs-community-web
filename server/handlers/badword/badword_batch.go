package badword

import (
	"fmt"
	"strings"

	"nvs-server/handlers/admincommon"
	"nvs-server/models"
	securitym "nvs-server/models/security"
	"nvs-server/utils/infra"

	"github.com/gin-gonic/gin"
)

// ════════════════ 违禁词批量操作 ════════════════
//
// 词库大了以后逐条改动作/归类非常痛苦：同一批「赌博」关键词要一条条点开
// 改成 delete。单独拆文件，不往 badword.go（已 500+ 行）里堆。

type batchBadWordReq struct {
	IDs []uint `json:"ids" binding:"required,min=1,max=500"`
}

// BatchUpdateBadWords POST /api/admin/bad-words/batch-update
//
// 一次改多条规则的动作 / 分类 / 启用状态。字段全部是指针：
//   - 不传 → 不改
//   - 传空串 → 分类归一化为「其他」；动作归一化为 mark
//
// 用 map 更新，避免 enabled=false、空字符串这类零值被 GORM 跳过。
func BatchUpdateBadWords(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		IDs      []uint  `json:"ids" binding:"required,min=1,max=500"`
		Action   *string `json:"action"`
		Category *string `json:"category"`
		Enabled  *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if req.Action == nil && req.Category == nil && req.Enabled == nil {
		infra.BadRequest(c, "没有指定要修改的内容")
		return
	}

	fields := map[string]interface{}{}
	if req.Action != nil {
		fields["action"] = normalizeBadWordAction(*req.Action)
	}
	if req.Category != nil {
		fields["category"] = normalizeBadWordCategory(*req.Category)
	}
	if req.Enabled != nil {
		fields["enabled"] = *req.Enabled
	}

	res := models.DB.Model(&securitym.BadWord{}).Where("id IN ?", req.IDs).Updates(fields)
	if res.Error != nil {
		infra.InternalError(c, "批量修改失败")
		return
	}

	// 规则表是内存热加载的，改完必须重载，否则要等重启才生效
	ReloadBadWords()
	infra.Success(c, gin.H{"updated": res.RowsAffected, "message": "已批量修改"})
}

// BatchDeleteBadWords POST /api/admin/bad-words/batch-delete
//
// 一次删多条规则。硬删（与单条删除一致），删完重载内存规则表。
func BatchDeleteBadWords(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req batchBadWordReq
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	res := models.DB.Where("id IN ?", req.IDs).Delete(&securitym.BadWord{})
	if res.Error != nil {
		infra.InternalError(c, "批量删除失败")
		return
	}
	ReloadBadWords()
	infra.Success(c, gin.H{"deleted": res.RowsAffected, "message": "已批量删除"})
}

// CleanDuplicateBadWords POST /api/admin/bad-words/dedupe
//
// 清理历史重复：按 (match_type, pattern) 分组，每组只留最早创建的一条。
// 此前判重把规则名算进 key，改名重复导入会绕过，库里可能已经有重复词。
func CleanDuplicateBadWords(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	n, err := securitym.DeleteDuplicateBadWords()
	if err != nil {
		infra.InternalError(c, "清理重复词失败")
		return
	}
	ReloadBadWords()
	infra.Success(c, gin.H{"deleted": n, "message": fmt.Sprintf("已清理 %d 条重复规则", n)})
}

// ListBadWordGroups GET /api/admin/bad-words/groups
//
// 「建组」直接复用规则的 category 字段：同一分类下的词就是一个组。
// 返回各组的词数，供前端做分组筛选与批量选中整组。
func ListBadWordGroups(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	type group struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	var groups []group
	if err := models.DB.Model(&securitym.BadWord{}).
		Select("category AS name, count(*) AS count").
		Group("category").Order("count DESC").Scan(&groups).Error; err != nil {
		infra.InternalError(c, "查询分组失败")
		return
	}
	// 老数据的 category 可能是空串，单列一组没意义，归到「未分类」
	for i := range groups {
		if strings.TrimSpace(groups[i].Name) == "" {
			groups[i].Name = "未分类"
		}
	}
	infra.Success(c, gin.H{"groups": groups})
}
