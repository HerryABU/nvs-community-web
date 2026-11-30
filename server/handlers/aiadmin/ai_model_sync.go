package aiadmin

import (
	"encoding/json"
	"log"
	"nvs-server/handlers/admincommon"
	"nvs-server/utils/infra"
	"strconv"
	"strings"

	"nvs-server/aiapi"
	"nvs-server/aiapi/vendor"
	"nvs-server/aiclient"
	"nvs-server/models"

	"github.com/gin-gonic/gin"
	aim "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
)

// AdminPullAiModels POST /api/admin/ai/models/pull
// 从 OpenAI 兼容渠道一次性拉取全部模型，返回服务端推断的分类标签，站长按需勾选导入。
func AdminPullAiModels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		BaseURL string `json:"base_url" binding:"required"`
		APIKey  string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	// 没填密钥 → 用该渠道已加密保存的模型密钥（站长不用每次粘贴一遍）
	if strings.TrimSpace(req.APIKey) == "" {
		req.APIKey = savedChannelKeyFor(req.BaseURL)
	}
	sugs, err := aiapi.PullProviderModels(req.BaseURL, req.APIKey)
	if err != nil {
		infra.InternalError(c, "拉取失败："+err.Error())
		return
	}
	infra.Success(c, gin.H{"items": sugs})
}

// AdminImportAiModels POST /api/admin/ai/models/import
// 批量导入从渠道拉取的模型（站长勾选的子集）。默认对用户隐藏，由站长按需开放。
func AdminImportAiModels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		BaseURL string `json:"base_url" binding:"required"`
		APIKey  string `json:"api_key"`
		Channel string `json:"channel"`
		Items   []struct {
			RawID       string `json:"raw_id" binding:"required"`
			Alias       string `json:"alias"`
			Vendor      string `json:"vendor"`
			Category    string `json:"category"`
			UserVisible bool   `json:"user_visible"`
		} `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if len(req.Items) == 0 {
		infra.BadRequest(c, "未选择任何模型")
		return
	}
	if strings.TrimSpace(req.APIKey) == "" {
		req.APIKey = savedChannelKeyFor(req.BaseURL)
	}
	created := 0
	skipped := 0 // 已存在，按 (归一化地址, 模型 ID) 判重
	failed := 0  // 落库失败，记日志不中断整批
	for _, it := range req.Items {
		category := it.Category
		if category == "" {
			category = "chat"
		}
		kind := aim.AiKindChat
		switch category {
		case "image":
			kind = aim.AiKindImage
		case "video":
			kind = aim.AiKindVideo
		}
		alias := it.Alias
		if alias == "" {
			alias = it.RawID
		}
		uv := it.UserVisible
		// 解析「前缀-版本-亚版本」（如 deepseek-v3.1-turbo）→ 落库 version/sub_version，
		// 便于管理端按版本矩阵比较「谁最新」；用户侧始终只看主名字（不暴露亚版本噪声）。
		parsed := vendor.ParseModelID(it.RawID)
		m := &aim.AiModel{
			Name:         alias,
			Kind:         kind,
			ModelID:      it.RawID,
			BaseURL:      req.BaseURL,
			ApiKind:      aim.AiApiOpenAI,
			Vendor:       it.Vendor,
			Channel:      req.Channel,
			Alias:        alias,
			CategoryTags: mustJSONStr([]string{category}),
			UserVisible:  &uv,
			Enabled:      true,
			MaxTokens:    2048,
			Temperature:  0.7,
			Version:      parsed.Version,
			SubVersion:   parsed.SubVersion,
		}
		// 未显式给价时套用分类默认价（管理员在「聚合分类定价」里维护）
		if m.PriceIn == 0 && m.PriceOut == 0 && m.PriceCall == 0 {
			if cp := aim.GetCategoryPrice(kind); cp.Kind != "" {
				m.PriceIn = cp.PriceIn
				m.PriceOut = cp.PriceOut
				m.PriceCall = cp.PriceCall
			}
		}
		// 判重：同一地址 + 同一模型 ID 已存在就跳过。此前没有判重，
		// 站长从同一个渠道反复拉取会把模型堆成几十条重复记录，列表和计费都对不上。
		// 地址按归一化口径比较，避免 /v1 与不带 /v1 被当成两条渠道重复导入。
		base := aiclient.NormalizeBaseURL(req.BaseURL)
		var exists int64
		models.DB.Model(&aim.AiModel{}).
			Where("model_id = ?", it.RawID).
			Where("base_url IN ?", []string{req.BaseURL, base, strings.ToLower(base)}).
			Count(&exists)
		if exists > 0 {
			skipped++
			continue
		}
		if err := aim.CreateAiModel(m, req.APIKey); err != nil {
			failed++
			log.Printf("[ai-import] 导入模型 %s 失败: %v", it.RawID, err)
			continue
		}
		created++
	}
	infra.Success(c, gin.H{"created": created, "skipped": skipped, "failed": failed})
}

// AdminSetModelVisibility POST /api/admin/ai/models/:id/visibility
// 开放/收回某模型对用户的可见性（站长按需选择开放哪些渠道/模型，严禁硬编码名单）。
func AdminSetModelVisibility(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req struct {
		UserVisible bool `json:"user_visible"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	uv := req.UserVisible
	if err := models.DB.Model(&aim.AiModel{}).Where("id = ?", id).
		Updates(map[string]interface{}{"user_visible": &uv}).Error; err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.Success(c, gin.H{"message": "已更新可见性"})
}

// AdminMergeModels POST /api/admin/ai/models/merge
// 按渠道合并：将指定模型归入同一渠道分组（前端按渠道聚合展示给用户）。
func AdminMergeModels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		IDs     []uint `json:"ids" binding:"required"`
		Channel string `json:"channel" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := models.DB.Model(&aim.AiModel{}).Where("id IN ?", req.IDs).
		Update("channel", req.Channel).Error; err != nil {
		infra.InternalError(c, "合并失败")
		return
	}
	infra.Success(c, gin.H{"message": "已合并到渠道 " + req.Channel})
}

// AdminSplitModels POST /api/admin/ai/models/split
// 拆分：清除指定模型的渠道分组，各自独立展示。
func AdminSplitModels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		IDs []uint `json:"ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := models.DB.Model(&aim.AiModel{}).Where("id IN ?", req.IDs).
		Update("channel", "").Error; err != nil {
		infra.InternalError(c, "拆分失败")
		return
	}
	infra.Success(c, gin.H{"message": "已拆分（清除渠道分组）"})
}

// mustJSONStr 把字符串切片序列化为 JSON 数组字符串（分类标签落库）。
func mustJSONStr(s []string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// savedChannelKeyFor 取该渠道加密保存的密钥（优先 sk_ 模型密钥，其次 nap_ 账户令牌）。
// 只用于「拉取/导入模型」这类需要 Bearer 的调用；解出来的明文不落日志、不回传。
// savedChannelKeyFor 拉取/导入时补密钥：站长在渠道里已经存过就不用重复粘贴。
//
// 回退顺序：渠道账号的 sk 模型密钥 → 账号访问令牌 → 卡密池里按权重选中的可用 key。
// 此前漏了卡密池这一支，导致「在卡密池加了 key，点拉取还是说密钥无效」，
// 而实际上同一 base_url 下已经存在可用密钥。
func savedChannelKeyFor(baseURL string) string {
	acc, err := aihub.GetAiChannelAccount(baseURL)
	if err == nil && acc != nil {
		if mk, e := acc.DecryptModelKey(); e == nil && mk != "" {
			return mk
		}
		if t, e := acc.DecryptAccessToken(); e == nil && t != "" {
			return t
		}
	}
	if k := aihub.PickAiChannelKey(baseURL); k != nil {
		if plain, e := aihub.DecryptAiChannelKey(k); e == nil && plain != "" {
			return plain
		}
	}
	return ""
}
