package security

import "strings"

// ════════════════ 话题维度 scope ════════════════
//
// 「饭圈 / 键政 / 二次元」会把正常词征用成黑话：同一个词在普通小说里无害，
// 放在特定话题语境下却必须按黑话拦截。因此违禁词规则的 scope 除了模块
// （chapter/comment/forum/blog/feed），还要能按话题限定。
//
// 话题 scope 统一写成 "topic:<名字>"，与模块 scope 用逗号拼接后传给
// ApplyBadWords / ScanBadWords。例如论坛「二次元区」的帖子传
// "forum,topic:二次元区"，只配了 topic:二次元区 的规则就会命中。
//
// 名字沿用平台已有的隔离墙分区（二次元区 / 二次元同人区 / 政治文学区），
// 不另造分类；额外补「饭圈」这一常见但尚无分区的语境。

const topicScopePrefix = "topic:"

// TopicScope 把话题名转成 scope 片段
func TopicScope(name string) string {
	return topicScopePrefix + strings.TrimSpace(name)
}

// buildTopicScopes 从一组「话题信号」（版块名 / 话题标签 / 分类 / ref_id 等）
// 归纳出命中的话题 scope 片段。一个内容可能同时属于多个话题，全部返回。
//
// 判定用关键词包含而非精确等于，因为真实信号形态很多：
//   - 论坛名「二次元区」「政治文学区」
//   - feed tags「饭圈,明星,控评」
//   - 博客话题「同人创作」
func BuildTopicScopes(signals ...string) []string {
	joined := strings.ToLower(strings.Join(signals, " "))
	seen := map[string]bool{}
	var out []string
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, TopicScope(name))
		}
	}
	// 顺序有含义：更具体的先判，避免「二次元同人区」被「二次元区」抢先归类后漏掉
	if containsAny(joined, "二次元同人", "同人创作", "同人区", "doujin", "fandom") {
		add("二次元同人区")
	}
	if containsAny(joined, "二次元", "acgn", "动漫", "动画", "漫画", "galgame", "轻小说") {
		add("二次元区")
	}
	if containsAny(joined, "政治文学", "键政", "时政", "政治隐喻", "politics") {
		add("政治文学区")
	}
	if containsAny(joined, "饭圈", "粉丝圈", "控评", "打投", "站姐", "粉圈", "idol", "爱豆") {
		add("饭圈")
	}
	return out
}

// JoinScopes 把模块 scope 与话题 scope 拼成 ApplyBadWords 接受的形式
func JoinScopes(module string, topics []string) string {
	parts := []string{module}
	parts = append(parts, topics...)
	return strings.Join(parts, ",")
}

func containsAny(s string, words ...string) bool {
	for _, w := range words {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}
