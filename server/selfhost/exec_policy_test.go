package selfhost

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"nvs-server/models"
)

func setupExecPolicyDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:exec_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&models.PlatformConfig{}); err != nil {
		t.Fatal(err)
	}
	old := models.DB
	models.DB = db
	t.Cleanup(func() { models.DB = old })
}

func TestWasmAlwaysAllowed(t *testing.T) {
	// wasm 在浏览器沙箱执行，不受可执行程序自托管策略影响
	if err := CheckExecAllowed("game.wasm", []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}); err != nil {
		t.Fatalf("wasm 应始终放行，得到 %v", err)
	}
	if !IsWasmBinary("GAME.WASM") {
		t.Fatal("wasm 扩展名判断应忽略大小写")
	}
}

func TestExecBlockedWithoutConfig(t *testing.T) {
	setupExecPolicyDB(t)
	// 没有手动开启配置 → 默认关闭（探测结果本机可能没有隔离运行时；
	// 若本机恰好有，跳过这个断言，避免环境依赖）
	if HasHardBoundary(ProbeIsolationRuntimes(true)) {
		t.Skip("本机存在隔离运行时，跳过默认关闭断言")
	}
	if err := CheckExecAllowed("app.exe", nil); err == nil {
		t.Fatal("无隔离运行时且未手动开启时，可执行程序应被拒绝")
	}
}

func TestExecManualOverride(t *testing.T) {
	setupExecPolicyDB(t)
	if err := SetExecManualEnabled(true); err != nil {
		t.Fatal(err)
	}
	p := GetExecPolicy()
	if !p.Enabled || !p.ManualEnabled {
		t.Fatalf("手动开启后策略应为 enabled，得到 %+v", p)
	}
	if err := CheckExecAllowed("app.jar", nil); err != nil {
		t.Fatalf("手动开启后应放行，得到 %v", err)
	}
}

// 把 exe 改名成 .wasm 不能绕过策略：文件头不是 \0asm 就拒绝
func TestWasmHeaderSpoofRejected(t *testing.T) {
	setupExecPolicyDB(t)
	err := CheckExecAllowed("fake.wasm", []byte("MZ\x90\x00exe binary"))
	if err == nil {
		t.Fatal("伪装 wasm 应被拒绝")
	}
}
