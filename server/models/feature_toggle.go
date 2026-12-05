package models

// feature_toggle.go — 站长功能开关：可关闭整块功能，用户访问对应页面/接口统一打回。
//
// 设计要点：
//   - 目录是**代码内白名单**：站长只能关闭已登记的键，无法注入任意路径规则；
//   - 缺省全部开启（未写库 = 开启），老站点零迁移；
//   - 配置在 platform_configs 里存 JSON（key -> enabled），带 5 秒进程内缓存，
//     保存时主动失效，避免每条请求都打一次 DB。

import (
	"encoding/json"
	"sync"
	"time"
)

// FeatureToggleKey 平台配置键：值为 map[featureKey]enabled 的 JSON。
const FeatureToggleKey = "feature_toggles"

// FeatureDefinition 一个可关闭的功能块。
type FeatureDefinition struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Paths       []string `json:"paths"`       // 前端路由首段（SPA 根段）
	APIPrefixes []string `json:"apiPrefixes"` // 后端接口前缀（按路径边界匹配）
}

// FeatureDefinitions 全部可关闭功能。新增功能必须在这里登记，前端管理页自动出现开关。
func FeatureDefinitions() []FeatureDefinition {
	return []FeatureDefinition{
		{
			Key: "novels", Label: "小说", Description: "小说阅读、分类与书架",
			Paths:       []string{"novel", "novels", "bookshelf", "category", "reading"},
			APIPrefixes: []string{"/api/novels", "/api/bookshelf", "/api/reading"},
		},
		{
			Key: "blogs", Label: "博客", Description: "博客列表与正文",
			Paths:       []string{"blog", "blogs"},
			APIPrefixes: []string{"/api/blogs", "/api/blog"},
		},
		{
			Key: "forums", Label: "论坛", Description: "论坛版块、主题与评论网络",
			Paths:       []string{"forum", "forums", "thread", "topics", "comment-network"},
			APIPrefixes: []string{"/api/forums", "/api/forum", "/api/topics", "/api/threads"},
		},
		{
			Key: "groups", Label: "群组", Description: "群组广场与群内互动",
			Paths:       []string{"group", "groups"},
			APIPrefixes: []string{"/api/groups", "/api/group"},
		},
		{
			Key: "feed", Label: "发现流", Description: "短视频、微文、笔记、音乐与图片内容流",
			Paths:       []string{"discover", "feed", "shorts", "micro", "video", "music", "image", "note", "plaza", "tag"},
			APIPrefixes: []string{"/api/feed", "/api/shorts"},
		},
		{
			Key: "subculture", Label: "亚文化创作区", Description: "OC 工作台与世界设定",
			Paths:       []string{"subculture", "oc"},
			APIPrefixes: []string{"/api/oc", "/api/subculture"},
		},
		{
			Key: "ai", Label: "AI 工作台", Description: "站内 AI 写作、AI 助手与绘图",
			Paths:       []string{"ai", "ai-write"},
			APIPrefixes: []string{"/api/ai"},
		},
		{
			Key: "federation", Label: "联邦互联", Description: "跨站互通过载页与联邦作品流",
			Paths:       []string{"federation"},
			APIPrefixes: []string{"/api/federated"},
		},
		{
			Key: "selfhost", Label: "自托管广场", Description: "用户自托管项目广场（不影响后台管理）",
			Paths:       []string{"selfhost"},
			APIPrefixes: []string{"/api/selfhost"},
		},
		{
			Key: "live", Label: "直播", Description: "直播入口页",
			Paths:       []string{"live"},
			APIPrefixes: []string{"/api/live"},
		},
		{
			Key: "collab", Label: "协作创作", Description: "协作创作工作台",
			Paths:       []string{"collab"},
			APIPrefixes: []string{"/api/collab"},
		},
		{
			Key: "pay", Label: "会员与支付", Description: "会员、钱包与付费入口",
			Paths:       []string{"pay", "wallet", "membership"},
			APIPrefixes: []string{"/api/payment", "/api/vipcard", "/api/wallet"},
		},
	}
}

// FeatureEnabledMap 返回各功能开关状态（缺省 true）。
func FeatureEnabledMap() map[string]bool {
	out := make(map[string]bool)
	for _, d := range FeatureDefinitions() {
		out[d.Key] = true
	}
	var stored map[string]bool
	if err := json.Unmarshal([]byte(cachedFeatureToggles()), &stored); err == nil {
		for k, v := range stored {
			if _, ok := out[k]; ok {
				out[k] = v
			}
		}
	}
	return out
}

// IsFeatureEnabled 判断某个功能是否开启；未登记的键一律视为开启（不影响既有行为）。
func IsFeatureEnabled(key string) bool {
	if key == "" {
		return true
	}
	if v, ok := FeatureEnabledMap()[key]; ok {
		return v
	}
	return true
}

// SetFeatureToggles 保存开关状态：只接受已登记的键，缺省值补 true，写库后刷新缓存。
func SetFeatureToggles(values map[string]bool) error {
	defs := FeatureDefinitions()
	next := make(map[string]bool, len(defs))
	for _, d := range defs {
		next[d.Key] = true
	}
	for _, d := range defs {
		if v, ok := values[d.Key]; ok {
			next[d.Key] = v
		}
	}
	b, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := SetPlatformConfig(FeatureToggleKey, string(b)); err != nil {
		return err
	}
	featureCacheMu.Lock()
	featureCacheRaw = string(b)
	featureCacheAt = time.Now()
	featureCacheMu.Unlock()
	return nil
}

// ============ 进程内缓存（5 秒，保存时主动失效） ============

var (
	featureCacheMu  sync.RWMutex
	featureCacheRaw string
	featureCacheAt  time.Time
	featureCacheTTL = 5 * time.Second
)

func cachedFeatureToggles() string {
	featureCacheMu.RLock()
	raw, at := featureCacheRaw, featureCacheAt
	featureCacheMu.RUnlock()
	if !at.IsZero() && time.Since(at) < featureCacheTTL {
		return raw
	}
	raw = GetPlatformConfig(FeatureToggleKey)
	featureCacheMu.Lock()
	featureCacheRaw, featureCacheAt = raw, time.Now()
	featureCacheMu.Unlock()
	return raw
}

// InvalidateFeatureCache 强制下次读取回库（外部直接改库或单测时用）。
func InvalidateFeatureCache() {
	featureCacheMu.Lock()
	featureCacheAt = time.Time{}
	featureCacheMu.Unlock()
}
