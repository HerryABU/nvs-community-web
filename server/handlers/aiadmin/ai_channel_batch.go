package aiadmin

import (
	"nvs-server/aiclient"
	"nvs-server/handlers/admincommon"
	"nvs-server/models"
	aim "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
	"nvs-server/utils/infra"
	"strings"

	"github.com/gin-gonic/gin"
)

// ════════════════ 渠道批量操作 ════════════════
//
// 渠道在 NVS 里不是一条独立记录，而是按 base_url 把 ai_models 聚合出来的视图。
// 同一个 base_url 下可能同时存在：模型（ai_models）、渠道账号（ai_channel_accounts，
// 存 nap_/sk_ 凭据）、卡密池（ai_channel_keys）。所以「批量删除/停用一条渠道」
// 必须三张表一起处理，否则删完模型再次拉取时旧凭据还在，或者反过来凭据清了模型还在。
//
// 单独拆文件，不往 ai_pool.go / ai_channel.go 里堆。

const maxBatchChannels = 50

type batchChannelReq struct {
	BaseURLs []string `json:"base_urls" binding:"required,min=1,max=50"`
}

// normalizeChannelURLs 归一化并去重，空串丢掉。
// 与拉取/导入走同一个 aiclient.NormalizeBaseURL，避免「页面上看着是同一条渠道，
// 但库里带不带尾斜杠不一致」导致批量操作漏行。
func normalizeChannelURLs(raw []string) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, u := range raw {
		n := aiclient.NormalizeBaseURL(strings.TrimSpace(u))
		// 判重按小写：三张表口径不同，但同一渠道只是大小写差异。
		// 输出仍保留站长原样，供模型表（保留大小写）查询用。
		key := strings.ToLower(n)
		if n == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, n)
	}
	return out
}

// lowerURLs 给卡密池/账号用：这两张表存的是小写地址（normalizeChannelURL /
// normalizeAccountBase 都转小写），模型表则保留站长输入原样。
// 批量操作必须按各自口径查，否则带大写字母的渠道会「模型删了、卡密还在」。
func lowerURLs(urls []string) []string {
	out := make([]string, 0, len(urls))
	for _, u := range urls {
		out = append(out, strings.ToLower(u))
	}
	return out
}

// matchChannel 生成兼容大小写的查询条件：同时匹配原样与小写，
// 一张表里两种口径混存时也不会漏。
func matchChannel(urls []string) []string {
	seen := make(map[string]bool, len(urls)*2)
	out := make([]string, 0, len(urls)*2)
	for _, u := range urls {
		for _, v := range []string{u, strings.ToLower(u)} {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// BatchDeleteAiChannels POST /api/admin/ai/channels/batch-delete
//
// 一次删掉若干条渠道：该地址下的全部模型 + 渠道账号 + 卡密池。硬删除，不可恢复，
// 前端必须二次确认。模型删除沿用既有 DeleteAiModel，不额外造级联逻辑。
func BatchDeleteAiChannels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req batchChannelReq
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	urls := normalizeChannelURLs(req.BaseURLs)
	if len(urls) == 0 {
		infra.BadRequest(c, "没有指定要删除的渠道")
		return
	}
	if len(urls) > maxBatchChannels {
		infra.BadRequest(c, "一次最多处理 50 条渠道")
		return
	}

	counts := gin.H{"models": 0, "accounts": 0, "keys": 0}

	// 模型：先查出 ID 再逐条走既有删除入口，保持行为与单条删除一致
	var modelsToDelete []aim.AiModel
	if err := models.DB.Where("base_url IN ?", matchChannel(urls)).Find(&modelsToDelete).Error; err != nil {
		infra.InternalError(c, "查询渠道模型失败")
		return
	}
	for _, m := range modelsToDelete {
		if err := aim.DeleteAiModel(m.ID); err != nil {
			infra.InternalError(c, "删除模型失败")
			return
		}
	}
	counts["models"] = len(modelsToDelete)

	// 渠道账号：按归一化地址逐个删（现有入口按 ID 删）
	var accounts []aihub.AiChannelAccount
	if err := models.DB.Where("base_url IN ?", matchChannel(urls)).Find(&accounts).Error; err != nil {
		infra.InternalError(c, "查询渠道账号失败")
		return
	}
	for _, a := range accounts {
		if err := aihub.DeleteAiChannelAccount(a.ID); err != nil {
			infra.InternalError(c, "删除渠道账号失败")
			return
		}
	}
	counts["accounts"] = len(accounts)

	// 卡密池：用 map 更新删除标记由 GORM 的 Delete 负责；这里直接按地址硬删
	res := models.DB.Where("base_url IN ?", lowerURLs(urls)).Delete(&aihub.AiChannelKey{})
	if res.Error != nil {
		infra.InternalError(c, "删除卡密失败")
		return
	}
	counts["keys"] = res.RowsAffected

	infra.Success(c, gin.H{
		"deleted": len(urls),
		"detail":  counts,
		"message": "已删除所选渠道及对应的模型、账号与卡密",
	})
}

// BatchToggleAiChannels POST /api/admin/ai/channels/batch-toggle
//
// 批量停用/启用。三张表都有 enabled 字段，必须一起改：只停模型的话，
// 拉取时依然会拿旧凭据去连上游；只停账号的话，模型调用仍可能走卡密池。
func BatchToggleAiChannels(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		BaseURLs []string `json:"base_urls" binding:"required,min=1,max=50"`
		Enabled  bool     `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	urls := normalizeChannelURLs(req.BaseURLs)
	if len(urls) == 0 {
		infra.BadRequest(c, "没有指定要操作的渠道")
		return
	}
	if len(urls) > maxBatchChannels {
		infra.BadRequest(c, "一次最多处理 50 条渠道")
		return
	}

	// 必须用 map：结构体 Updates 会跳过零值，enabled=false 根本写不进去
	fields := map[string]interface{}{"enabled": req.Enabled}
	counts := gin.H{"models": int64(0), "accounts": int64(0), "keys": int64(0)}

	if r := models.DB.Model(&aim.AiModel{}).Where("base_url IN ?", matchChannel(urls)).Updates(fields); r.Error != nil {
		infra.InternalError(c, "更新模型状态失败")
		return
	} else {
		counts["models"] = r.RowsAffected
	}
	if r := models.DB.Model(&aihub.AiChannelAccount{}).Where("base_url IN ?", matchChannel(urls)).Updates(fields); r.Error != nil {
		infra.InternalError(c, "更新渠道账号状态失败")
		return
	} else {
		counts["accounts"] = r.RowsAffected
	}
	if r := models.DB.Model(&aihub.AiChannelKey{}).Where("base_url IN ?", lowerURLs(urls)).Updates(fields); r.Error != nil {
		infra.InternalError(c, "更新卡密状态失败")
		return
	} else {
		counts["keys"] = r.RowsAffected
	}

	verb := "停用"
	if req.Enabled {
		verb = "启用"
	}
	infra.Success(c, gin.H{
		"updated": len(urls),
		"detail":  counts,
		"message": "已" + verb + "所选渠道",
	})
}
