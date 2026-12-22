package aiadmin

import (
	"nvs-server/aiclient"
	aim "nvs-server/models/ai"
	aicost "nvs-server/models/aicost"
)

// resolveModelBalance 按模型的「余额查询方式」取余额。
// 口径统一放在 models/aicost，定时自动采样与手动查询共用同一份逻辑；
// 本文件只保留薄封装，避免两边规则漂移（New API 用户 ID / 自定义端点曾各自实现）。
func resolveModelBalance(m *aim.AiModel, key string) aiclient.ChannelBalance {
	return aicost.ResolveModelBalance(m, key)
}
