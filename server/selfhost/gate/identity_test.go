package gate

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"":        VisPublic,
		"public":  VisPublic,
		"login":   VisLogin,
		"admin":   VisAdmin,
		"garbage": VisPublic, // 非法值退回公开，兼容旧路由
		"LOGIN":   VisPublic, // 大小写敏感，非精确匹配退回公开
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
