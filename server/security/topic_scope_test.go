package security

import (
	"strings"
	"testing"
)

func TestBuildTopicScopes(t *testing.T) {
	cases := []struct {
		signals []string
		want    []string
	}{
		{[]string{"二次元区"}, []string{"topic:二次元区"}},
		{[]string{"二次元同人区"}, []string{"topic:二次元同人区", "topic:二次元区"}},
		{[]string{"政治文学区"}, []string{"topic:政治文学区"}},
		{[]string{"饭圈,控评,明星"}, []string{"topic:饭圈"}},
		{[]string{"键政"}, []string{"topic:政治文学区"}},
		// 一个内容可以同时命中多个话题
		{[]string{"二次元同人区", "饭圈"}, []string{"topic:二次元同人区", "topic:二次元区", "topic:饭圈"}},
		// 无关话题不误判
		{[]string{"类型文学理论研讨"}, nil},
	}
	for _, tc := range cases {
		got := BuildTopicScopes(tc.signals...)
		if len(got) != len(tc.want) {
			t.Errorf("%v: 期望 %v，实际 %v", tc.signals, tc.want, got)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("%v: 第 %d 项期望 %q，实际 %q", tc.signals, i, tc.want[i], got[i])
				break
			}
		}
	}
}

// 话题规则只在匹配的话题语境下生效；历史单模块调用行为不变。
func TestTopicScopeRuleMatching(t *testing.T) {
	SetDynamicBadWords([]DynamicBadWord{
		{Name: "饭圈黑话", Pattern: "纯路人", Action: "delete", Scope: "topic:饭圈"},
		{Name: "全站通用", Pattern: "赌博", Action: "delete", Scope: "all"},
		{Name: "仅评论", Pattern: "微信", Action: "delete", Scope: "comment"},
	})

	// 普通论坛语境：饭圈规则不生效，全站规则生效
	_, hits := ApplyBadWords("纯路人 赌博", JoinScopes("forum", nil))
	if hasHit(hits, "纯路人") {
		t.Fatal("非饭圈语境不应命中饭圈规则")
	}
	if !hasHit(hits, "赌博") {
		t.Fatal("all 规则应始终生效")
	}

	// 饭圈话题语境：饭圈规则命中并删除
	cleaned, hits := ApplyBadWords("纯路人 赌博", JoinScopes("forum", BuildTopicScopes("饭圈,控评")))
	if !hasHit(hits, "纯路人") || strings.Contains(cleaned, "纯路人") {
		t.Fatalf("饭圈语境应删除黑话：cleaned=%q hits=%v", cleaned, hits)
	}

	// 历史单模块调用仍生效
	_, hits = ApplyBadWords("加微信", "comment")
	if !hasHit(hits, "微信") {
		t.Fatal("历史单模块 scope 应继续生效")
	}
}
