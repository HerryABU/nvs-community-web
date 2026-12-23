package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withTempSetupDir(t *testing.T) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
	t.Setenv(setupKeyEnv, "")
}

func TestSetupKeyGeneratedAndVerified(t *testing.T) {
	withTempSetupDir(t)
	key := GetOrCreateSetupKey()
	if len(key) != 64 {
		t.Fatalf("期望 64 位 hex 密钥，实际 %d", len(key))
	}
	b, err := os.ReadFile(filepath.Join("data", ".setup_key"))
	if err != nil {
		t.Fatalf("密钥文件未写入: %v", err)
	}
	if string(b) != key {
		t.Fatalf("打印密钥与文件内容不一致: %q vs %q", key, string(b))
	}
	if !VerifySetupKey(key) || !VerifySetupKey("  "+key+"\n") {
		t.Fatal("正确密钥（含复制空白）应校验通过")
	}
	if VerifySetupKey(key[:len(key)-1]) || VerifySetupKey("") {
		t.Fatal("错误或空密钥应被拒绝")
	}
}

func TestSetupKeyFileWithTrailingNewline(t *testing.T) {
	withTempSetupDir(t)
	if err := os.MkdirAll("data", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("data", ".setup_key"), []byte("abc123\n"), 0600); err != nil {
		t.Fatal(err)
	}
	key := GetOrCreateSetupKey()
	if key != "abc123" {
		t.Fatalf("期望规范化密钥 abc123，实际 %q", key)
	}
	if !VerifySetupKey("abc123") || !VerifySetupKey("\ufeff abc123 \r\n") {
		t.Fatal("带换行/BOM 的密钥文件应能正常校验")
	}
	b, _ := os.ReadFile(filepath.Join("data", ".setup_key"))
	if strings.TrimSpace(string(b)) != "abc123" {
		t.Fatalf("密钥文件应被规范化，实际 %q", string(b))
	}
}

func TestSetupKeyEnvOverride(t *testing.T) {
	withTempSetupDir(t)
	t.Setenv(setupKeyEnv, "  custom-key-123\n")
	key := GetOrCreateSetupKey()
	if key != "custom-key-123" {
		t.Fatalf("环境变量密钥应被去空白使用，实际 %q", key)
	}
	if !VerifySetupKey("custom-key-123") || !VerifySetupKey(" custom-key-123 ") {
		t.Fatal("环境变量密钥应校验通过")
	}
	if VerifySetupKey("wrong") {
		t.Fatal("错误密钥应被拒绝")
	}
	if _, err := os.Stat(filepath.Join("data", ".setup_key")); !os.IsNotExist(err) {
		t.Fatal("环境变量模式下不应生成密钥文件")
	}
}
