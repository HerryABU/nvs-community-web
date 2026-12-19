package reversesec

import (
	"strings"
	"testing"
)

func TestCleanQuery(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"empty", "", ""},
		{"normal", "a=1&b=2", "a=1&b=2"},
		{"encoded", "a=%E4%B8%AD&b=x+y", "a=%E4%B8%AD&b=x+y"},
		{"bad escape", "a=1&b=%zz", ""},
		{"semicolon rejected", "a=1;b=2", ""}, // ParseQuery 视分号为非法分隔符，整串丢弃更安全
	}
	for _, c := range cases {
		if got := CleanQuery(c.raw); got != c.want {
			t.Errorf("%s: CleanQuery(%q)=%q want %q", c.name, c.raw, got, c.want)
		}
	}
}

func TestCleanQueryOverLimit(t *testing.T) {
	// 超过 10000 个参数时 ParseQuery 会失败，必须整体丢弃，
	// 不能让「Director 看不见」的尾随参数被转发。
	var b strings.Builder
	for i := 0; i < MaxQueryParams+2; i++ {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString("a=")
	}
	b.WriteString("&hidden=y")
	if got := CleanQuery(b.String()); got != "" {
		t.Errorf("over-limit query must be dropped, got %q", got)
	}
}

func TestQueryParamCount(t *testing.T) {
	if got := QueryParamCount(""); got != 0 {
		t.Errorf("empty count=%d", got)
	}
	if got := QueryParamCount("a=1&b=2"); got != 2 {
		t.Errorf("count=%d want 2", got)
	}
	if got := QueryParamCount("a=%zz"); got != -1 {
		t.Errorf("invalid count=%d want -1", got)
	}
}
