package version

import (
	"os"
	"strings"
	"testing"
)

// 验证编译期内嵌的版本与唯一版本源 VERSION 严格一致。
func TestAppVersionMatchesSourceFile(t *testing.T) {
	b, err := os.ReadFile("VERSION")
	if err != nil {
		t.Fatalf("读不到唯一版本源 VERSION: %v", err)
	}
	want := strings.TrimSpace(string(b))
	if AppVersion != want {
		t.Fatalf("AppVersion = %q，VERSION 文件 = %q", AppVersion, want)
	}
}
