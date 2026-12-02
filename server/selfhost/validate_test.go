package selfhost

import "testing"

func TestIsReservedSPARoot(t *testing.T) {
	for _, s := range []string{"api", "admin", "assets", "note", "selfhost", "login"} {
		if !IsReservedSPARoot(s) {
			t.Errorf("%s 应判为保留段", s)
		}
	}
	for _, s := range []string{"java-order", "demo", "my-app", ""} {
		if IsReservedSPARoot(s) {
			t.Errorf("%s 不应判为保留段", s)
		}
	}
	// 大小写/空白归一化
	if !IsReservedSPARoot("  API  ") {
		t.Error("应忽略大小写与空白")
	}
}
