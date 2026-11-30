package badword

import (
	"nvs-server/models"
	"nvs-server/security"
)

// ProcessBadWordsWithTopics 在模块 scope 之外追加话题 scope。
//
// 饭圈/键政会把正常词征用成黑话：同一个词在普通版块无害，在
// 「二次元区」「政治文学区」等话题下必须按黑话处理。话题信号由调用方
// 传入（版块名、话题标签、父作品分类等），统一在这里归纳为 topic:* scope。
//
// 没有任何话题信号时退化为原来的 ProcessBadWords，老行为不变。
func ProcessBadWordsWithTopics(content, module string, signals ...string) (string, []security.BadWordHit) {
	topics := security.BuildTopicScopes(signals...)
	if len(topics) == 0 {
		return ProcessBadWords(content, module)
	}
	return security.ApplyBadWords(content, security.JoinScopes(module, topics))
}

// ForumTopicSignals 取版块的话题信号（名称 + 所属分区 + 关联分类）。
// 论坛没有独立话题字段，用版块信息代理——这是现有数据里最可靠的话题来源。
func ForumTopicSignals(forumID uint) []string {
	var f models.Forum
	if models.DB.Select("name", "zone", "ref_id", "type").First(&f, forumID).Error != nil {
		return nil
	}
	return []string{f.Name, f.Zone, f.RefID}
}
