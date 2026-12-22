package aicost

// balance_resolve.go — 渠道余额查询口径下沉到模型层，供「定时自动采样」与「管理端手动查询」共用。
// 之前自动采样只走 QueryChannelBalance（不带 user_id、不认识自定义端点），
// 导致 New API 中转渠道与站长自定义端点在后台永远显示「无数据」，只能靠手动点按钮查。

import (
	"strings"
	"time"

	"nvs-server/aiclient"
	aim "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
)

// ResolveModelBalance 按模型配置的「余额查询方式」取余额。
// 与 handlers/aiadmin 原实现同一口径：none/custom/deepseek/newapi/auto。
func ResolveModelBalance(m *aim.AiModel, key string) aiclient.ChannelBalance {
	if m == nil {
		return aiclient.ChannelBalance{Supported: false, Error: "模型不存在", FetchedAt: time.Now().Format(time.RFC3339)}
	}
	provider := strings.ToLower(strings.TrimSpace(m.BalanceProvider))
	acct, _ := m.DecryptAccountToken()

	switch provider {
	case "none":
		return aiclient.ChannelBalance{
			Provider: "none", Supported: false,
			Error: "该模型已设置为「不查询余额」", FetchedAt: time.Now().Format(time.RFC3339),
		}
	case "custom":
		return aiclient.QueryCustomBalance(aiclient.CustomBalanceSpec{
			URL: m.BalanceURL, Field: m.BalanceField,
			Divisor: m.BalanceDivisor, Multiplier: m.BalanceMultiplier,
			Currency: m.BalanceCurrency,
		}, key, m.TokenUserID, 15*time.Second)
	case "deepseek":
		return aiclient.QueryChannelBalanceWithUser("https://api.deepseek.com", key, m.ProviderHint, m.TokenUserID)
	case "newapi":
		return queryNewAPIAccount(m.BaseURL, acct, m.TokenUserID)
	}
	if strings.TrimSpace(acct) != "" {
		return queryNewAPIAccount(m.BaseURL, acct, m.TokenUserID)
	}
	return aiclient.QueryChannelBalanceWithUser(m.BaseURL, key, m.ProviderHint, m.TokenUserID)
}

// ResolveAccountBalance 用「渠道账户」保存的凭据查余额（New API 系的 nap_ + 用户 ID）。
// 这是自动采样覆盖「只保存了渠道账户、没建模型」场景的关键。
func ResolveAccountBalance(acc *aihub.AiChannelAccount) aiclient.ChannelBalance {
	if acc == nil || acc.BaseURL == "" {
		return aiclient.ChannelBalance{Supported: false, Error: "渠道地址为空"}
	}
	token, err := acc.DecryptAccessToken()
	if err != nil || strings.TrimSpace(token) == "" {
		return aiclient.ChannelBalance{Supported: false, Error: "该渠道未保存系统访问令牌（nap_）"}
	}
	return queryNewAPIAccount(acc.BaseURL, token, acc.UserID)
}

func queryNewAPIAccount(baseURL, accessToken, userID string) aiclient.ChannelBalance {
	na := aiclient.QueryNewAPIAccount(baseURL, accessToken, userID, 15*time.Second)
	return aiclient.ChannelBalance{
		Provider: "newapi", TotalRemaining: na.Quota, TotalUsed: na.UsedQuota,
		Currency: na.Currency, Supported: na.OK,
		FetchedAt: time.Now().Format(time.RFC3339), Error: na.Error,
	}
}
