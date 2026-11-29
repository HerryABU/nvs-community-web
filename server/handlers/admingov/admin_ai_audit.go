package admingov

import (
	"nvs-server/handlers/admincommon"
	"nvs-server/utils/infra"
	"sort"
	"strconv"
	"strings"

	"nvs-server/aiapi/vendor"
	"nvs-server/models"

	"github.com/gin-gonic/gin"
	ai "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
	aiops "nvs-server/models/aiops"
)

// ==================== AI 管理后台：审计 / 功能开关 / 厂商字典 ====================

// AdminAiAuditStats GET /api/admin/ai/audit/stats — 概览
func AdminAiAuditStats(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	infra.Success(c, ai.AiAuditStats())
}

// AdminAiAuditSessions GET /api/admin/ai/audit/sessions?user_id=&page=
func AdminAiAuditSessions(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	uid, _ := strconv.ParseUint(c.Query("user_id"), 10, 64)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	list, total, err := ai.AdminListAiSessions(uint(uid), page, 20)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	items := make([]gin.H, 0, len(list))
	for i := range list {
		s := &list[i]
		msgCount, _ := ai.CountAiChatMessages(s.ID)
		items = append(items, gin.H{
			"id": s.ID, "user_id": s.UserID, "title": s.Title,
			"agent_id": s.AgentID, "agent_name": s.AgentName,
			"model_id": s.ModelID, "messages": msgCount,
			"shared": s.ShareToken != nil, "coze_conv": s.ThirdConvID != "",
			"created_at": s.CreatedAt, "updated_at": s.UpdatedAt,
		})
	}
	infra.Success(c, gin.H{"list": items, "total": total, "page": page})
}

// AdminAiAuditSessionMessages GET /api/admin/ai/audit/sessions/:id/messages
func AdminAiAuditSessionMessages(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var s ai.AiChatSession
	if err := models.DB.Where("id = ?", id).First(&s).Error; err != nil {
		infra.NotFound(c, "会话不存在")
		return
	}
	msgs, err := ai.ListAiChatMessages(s.ID, 500)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	infra.Success(c, gin.H{"session": s, "messages": msgs})
}

// AdminAiAuditMedia GET /api/admin/ai/audit/media?kind=&status=&page=
func AdminAiAuditMedia(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	list, total, err := ai.AdminListAiMedia(c.Query("kind"), c.Query("status"), page, 20)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	items := make([]gin.H, 0, len(list))
	for i := range list {
		t := &list[i]
		items = append(items, gin.H{
			"id": t.ID, "user_id": t.UserID, "kind": t.Kind, "model_name": t.ModelName,
			"prompt": t.Prompt, "status": t.Status, "cost": t.Cost, "error": t.Error,
			"is_public": t.IsPublic, "title": t.Title, "style": t.Style, "likes": t.Likes,
			"result": t.Result, "created_at": t.CreatedAt,
		})
	}
	infra.Success(c, gin.H{"list": items, "total": total, "page": page})
}

// AdminAiAuditCalls GET /api/admin/ai/audit/calls?status=&page=
func AdminAiAuditCalls(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	list, total, err := ai.AdminListAiCallLogs(c.Query("status"), page, 20)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	infra.Success(c, gin.H{"list": list, "total": total, "page": page})
}

// AdminGetAiFeatures GET /api/admin/ai/features — AI 功能开关
func AdminGetAiFeatures(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	infra.Success(c, aihub.GetAiFeatureFlags())
}

// AdminSetAiFeatures PUT /api/admin/ai/features
func AdminSetAiFeatures(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req aihub.AiFeatureFlags
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := aihub.SetAiFeatureFlags(req); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	infra.Success(c, gin.H{"message": "已保存（立即生效）"})
}

// ---------- 厂商字典 ----------

// AdminListAiVendors GET /api/admin/ai/vendors
func AdminListAiVendors(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	list, err := aiops.ListAiVendors(false)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	// 附带每个厂商下的模型数，便于判断能否删除
	type row struct {
		aiops.AiVendor
		Models int64 `json:"models"`
	}
	out := make([]row, 0, len(list))
	for _, v := range list {
		var n int64
		models.DB.Model(&ai.AiModel{}).Where("vendor = ?", v.Name).Count(&n)
		out = append(out, row{AiVendor: v, Models: n})
	}
	infra.Success(c, gin.H{"list": out})
}

// AdminCreateAiVendor POST /api/admin/ai/vendors
func AdminCreateAiVendor(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Name      string `json:"name"`
		Prefix    string `json:"prefix"`
		SortOrder int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	v, err := aiops.CreateAiVendor(req.Name, req.SortOrder, req.Prefix)
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, v)
}

// AdminUpdateAiVendor PUT /api/admin/ai/vendors/:id
func AdminUpdateAiVendor(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		Name      string `json:"name"`
		Prefix    string `json:"prefix"`
		SortOrder int    `json:"sort_order"`
		Enabled   *bool  `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	if err := aiops.UpdateAiVendor(uint(id), strings.TrimSpace(req.Name), req.SortOrder, enabled, req.Prefix); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"message": "已保存"})
}

// AdminDeleteAiVendor DELETE /api/admin/ai/vendors/:id
func AdminDeleteAiVendor(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := aiops.DeleteAiVendor(uint(id)); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"message": "已删除"})
}

// ---------- 聚合分类定价（§厂商管理：按 chat/image/video 设价） ----------

// AdminGetCategoryPrices GET /api/admin/ai/category-prices — 3 种聚合分类的默认单价
func AdminGetCategoryPrices(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	list, err := ai.AllCategoryPrices()
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	infra.Success(c, gin.H{"list": list})
}

// AdminSetCategoryPrice PUT /api/admin/ai/category-prices — 保存某分类默认价
func AdminSetCategoryPrice(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Kind      string `json:"kind"`
		PriceIn   int64  `json:"price_in"`
		PriceOut  int64  `json:"price_out"`
		PriceCall int64  `json:"price_call"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	req.Kind = ai.NormalizeAiKind(req.Kind)
	if req.Kind != ai.AiKindChat && req.Kind != ai.AiKindImage && req.Kind != ai.AiKindVideo {
		infra.BadRequest(c, "kind 必须是 chat/image/video 之一")
		return
	}
	if req.PriceIn < 0 || req.PriceOut < 0 || req.PriceCall < 0 {
		infra.BadRequest(c, "价格不能为负")
		return
	}
	if err := ai.SetCategoryPrice(req.Kind, req.PriceIn, req.PriceOut, req.PriceCall); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	infra.Success(c, gin.H{"message": "已保存"})
}

// ---------- 厂商→版本→亚版本矩阵（管理端专用，含 newest 标记） ----------

// matrixModel 归一化后的矩阵条目：老数据缺 vendor/version/sub_version 时，
// 用模型 ID 的「前缀-版本-亚版本」兜底推导（功能上线前建的模型不用重导也能归类）。
type matrixModel struct {
	ai.AiModel
	VendorName string
	Version    string
	Sub        string
}

// normalizeMatrixModel 归一化单条模型
func normalizeMatrixModel(m ai.AiModel) matrixModel {
	p := vendor.ParseModelID(m.ModelID)
	name := m.Vendor
	if name == "" {
		// 前缀 → 厂商（如 DeepSeek-V4-Flash 的 DeepSeek → deepseek 前缀命中 DeepSeek）
		if v := aiops.MatchVendorByPrefix(p.Prefix); v != nil {
			name = v.Name
		}
	}
	if name == "" {
		name = "未分类"
	}
	ver := m.Version
	if ver == "" {
		ver = p.Version
	}
	sub := m.SubVersion
	if sub == "" {
		sub = p.SubVersion
	}
	return matrixModel{AiModel: m, VendorName: name, Version: ver, Sub: sub}
}

// buildVendorGroup 把一个厂商下的模型聚成「版本 → 亚版本」两级
func buildVendorGroup(group []matrixModel) []gin.H {
	byVer := map[string][]matrixModel{}
	for _, m := range group {
		ver := m.Version
		if ver == "" {
			ver = "—"
		}
		byVer[ver] = append(byVer[ver], m)
	}
	// 版本按名字排序，保证每次返回顺序稳定（map 遍历是随机的）
	verKeys := make([]string, 0, len(byVer))
	for k := range byVer {
		verKeys = append(verKeys, k)
	}
	sort.Strings(verKeys)

	versions := make([]gin.H, 0, len(verKeys))
	for _, ver := range verKeys {
		items := byVer[ver]
		subs := make([]string, 0, len(items))
		for _, m := range items {
			if m.Sub != "" {
				subs = append(subs, m.Sub)
			}
		}
		newest := ""
		if len(subs) > 0 {
			newest = vendor.NewestSubVersion(subs)
		}
		subItems := make([]gin.H, 0, len(items))
		for _, m := range items {
			uv := m.UserVisible == nil || *m.UserVisible
			subItems = append(subItems, gin.H{
				"id": m.ID, "name": m.Name, "model_id": m.ModelID,
				"sub_version": m.Sub,
				// 只有真的存在亚版本、且就是最新那个时才打星；
				// 空亚版本（如手工建的模型）不该被标成「最新」
				"newest":  newest != "" && m.Sub == newest,
				"enabled": m.Enabled, "user_visible": uv,
			})
		}
		versions = append(versions, gin.H{
			"version": ver, "newest_sub_version": newest,
			"count": len(items), "items": subItems,
		})
	}
	return versions
}

// AdminAiVendorMatrix GET /api/admin/ai/vendors/matrix
// 把模型按「厂商→版本→亚版本」三级聚合，并在同一版本下标出最新亚版本（newest）。
// 该「谁最新」比较仅管理端可见，用户侧只看厂商主名字（不暴露亚版本噪声）。
func AdminAiVendorMatrix(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	vendors, err := aiops.ListAiVendors(false)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	allModels, err := ai.ListAiModels(false)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}

	byVendor := map[string][]matrixModel{}
	for _, m := range allModels {
		n := normalizeMatrixModel(m)
		byVendor[n.VendorName] = append(byVendor[n.VendorName], n)
	}

	out := make([]gin.H, 0, len(vendors)+1)
	seen := map[string]bool{}
	for _, v := range vendors {
		group := byVendor[v.Name]
		seen[v.Name] = true
		out = append(out, gin.H{
			"id": v.ID, "name": v.Name, "prefix": v.Prefix, "enabled": v.Enabled,
			"models": len(group), "versions": buildVendorGroup(group),
		})
	}
	// 未在厂商字典里的模型（未分类 / 自建厂商名）单独成组，避免遗漏
	rest := make([]string, 0, len(byVendor))
	for name := range byVendor {
		if !seen[name] {
			rest = append(rest, name)
		}
	}
	sort.Strings(rest)
	for _, name := range rest {
		group := byVendor[name]
		out = append(out, gin.H{
			"id": 0, "name": name, "prefix": "", "enabled": true,
			"models": len(group), "versions": buildVendorGroup(group),
		})
	}
	infra.Success(c, gin.H{"vendors": out})
}
