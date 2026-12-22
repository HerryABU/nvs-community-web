package aiadmin

// ai_channel_spend.go — 渠道花费「自动监控」读接口。
// 后端每 10 分钟自动采样各渠道余额（models/aicost.channelBalanceSampler），
// 本接口只读取样本做窗口估算，不再实时打上游——打开后台就能看到最新花费，
// 不需要站长逐个点「渠道余额」才刷新。

import (
	"sort"
	"time"

	"nvs-server/handlers/admincommon"
	"nvs-server/models"
	ai "nvs-server/models/ai"
	aicost "nvs-server/models/aicost"
	aihub "nvs-server/models/aihub"
	"nvs-server/utils/infra"

	"github.com/gin-gonic/gin"
)

type channelTrendPoint struct {
	At        string  `json:"at"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
}

type channelSpendItem struct {
	BaseURL   string                   `json:"base_url"`
	Label     string                   `json:"label"`
	Remaining float64                  `json:"remaining"`
	Used      float64                  `json:"used"`
	Granted   float64                  `json:"granted"`
	Currency  string                   `json:"currency"`
	Supported bool                     `json:"supported"`
	SampledAt string                   `json:"sampled_at"`
	Error     string                   `json:"error,omitempty"`
	Low       bool                     `json:"low_balance"`
	Window    aicost.ChannelWindowCost `json:"window"`
	Trend     []channelTrendPoint      `json:"trend"`
}

// AdminChannelSpend GET /api/admin/ai/channels/spend
func AdminChannelSpend(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	if models.DB == nil {
		infra.InternalError(c, "数据库未就绪")
		return
	}
	since := time.Now().Add(-24 * time.Hour)
	var samples []aicost.ChannelBalanceSample
	if err := models.DB.Where("sampled_at >= ?", since).
		Order("base_url, sampled_at ASC").Limit(5000).Find(&samples).Error; err != nil {
		infra.InternalError(c, "读取采样数据失败")
		return
	}

	// 按 base_url 分组：最新样本 + 近 24h 趋势（最多 48 点，避免前端画几千个点）
	type group struct {
		latest aicost.ChannelBalanceSample
		trend  []channelTrendPoint
	}
	groups := map[string]*group{}
	for i := range samples {
		s := samples[i]
		g, ok := groups[s.BaseURL]
		if !ok {
			g = &group{}
			groups[s.BaseURL] = g
		}
		g.latest = s
		g.trend = append(g.trend, channelTrendPoint{
			At: s.SampledAt.Format(time.RFC3339), Used: s.Used, Remaining: s.Remaining,
		})
	}

	labels := channelSpendLabels()
	items := make([]channelSpendItem, 0, len(groups))
	lastRun := ""
	for base, g := range groups {
		s := g.latest
		trend := g.trend
		if len(trend) > 48 {
			trend = trend[len(trend)-48:]
		}
		if sampled := s.SampledAt.Format(time.RFC3339); sampled > lastRun {
			lastRun = sampled
		}
		label := base
		if l, ok := labels[base]; ok && l != "" {
			label = l
		}
		item := channelSpendItem{
			BaseURL: base, Label: label, Remaining: s.Remaining, Used: s.Used,
			Granted: s.Granted, Currency: s.Currency, Supported: s.Supported,
			SampledAt: s.SampledAt.Format(time.RFC3339),
			Window:    aicost.ResolveChannelWindowCost(base),
			Trend:     trend,
		}
		// 低余额：只在已知总额度且确实有额度时提示，避免误报
		item.Low = s.Supported && s.Granted > 0 && s.Remaining >= 0 && s.Remaining < s.Granted*0.1
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].BaseURL < items[j].BaseURL })

	infra.Success(c, gin.H{
		"channels": items,
		"auto_sample": gin.H{
			"interval_minutes": 10,
			"last_run":         lastRun,
			"channels":         len(items),
		},
		"note": "每 10 分钟自动采样上游余额；窗口消耗为估算值（余额差 ÷ 期间请求数），不是精确账单。",
	})
}

// channelSpendLabels 给每条渠道一个可读名称：优先渠道账户备注，其次模型名
func channelSpendLabels() map[string]string {
	out := map[string]string{}
	var accounts []aihub.AiChannelAccount
	if err := models.DB.Select("base_url", "label").Find(&accounts).Error; err == nil {
		for _, a := range accounts {
			if a.Label != "" {
				out[a.BaseURL] = a.Label
			}
		}
	}
	var modelsList []ai.AiModel
	if err := models.DB.Select("base_url", "name").Order("id").Find(&modelsList).Error; err == nil {
		for _, m := range modelsList {
			if _, ok := out[m.BaseURL]; !ok && m.Name != "" {
				out[m.BaseURL] = m.Name
			}
		}
	}
	return out
}
