package config

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// ==================== 建站向导状态 ====================
// 状态不存数据库（向导本身要配置数据库），改用磁盘标记：
//   - data/secure-config.json   存在 = 已完成安装（加密的数据库配置，向导永久关闭）
//   - data/.setup_key           一次性安装密钥（首次运行生成，完成后删除）
//
// 严防死守：
//   - 未安装时服务端只挂载安装路由，业务 API 由门禁中间件返回 503；
//   - 安装接口仅接受「安装密钥」（只在服务器控制台打印一次），且受 sync.Once 安装锁保护；
//   - 安装完成后安装路由在代码层面注销（内存原子标志，404），连判断文件存在的机会都不给。

const (
	setupKeyFile = "data/.setup_key"
	setupKeyEnv  = "NVS_SETUP_KEY"
)

// 缓存安装状态（进程内只读一次磁盘，安装完成时原子置位）
var (
	installedOnce  sync.Once
	installedState atomic.Bool
)

// IsInstalled 系统是否已完成建站向导（内存原子标志，无文件 I/O）
func IsInstalled() bool {
	installedOnce.Do(func() {
		installedState.Store(SecureConfigExists())
	})
	return installedState.Load()
}

// GetOrCreateSetupKey 获取或生成一次性安装密钥（写入 data/.setup_key）。
// 支持 NVS_SETUP_KEY 环境变量覆盖（新应用/容器部署可预置，免手动复制控制台输出）。
// 返回规范化（去首尾空白）的密钥，保证控制台打印值与校验值严格一致。
func GetOrCreateSetupKey() string {
	if env := normalizeSetupKey(os.Getenv(setupKeyEnv)); env != "" {
		return env
	}
	if b, err := os.ReadFile(setupKeyFile); err == nil {
		if key := normalizeSetupKey(string(b)); key != "" {
			if key != string(b) {
				_ = os.WriteFile(setupKeyFile, []byte(key), 0600)
			}
			return key
		}
	}
	key := randomHex(32)
	if err := os.MkdirAll("data", 0755); err != nil {
		log.Fatalf("无法创建 data 目录以保存安装密钥: %v", err)
	}
	if err := os.WriteFile(setupKeyFile, []byte(key), 0600); err != nil {
		log.Fatalf("无法写入安装密钥文件 %s: %v", setupKeyFile, err)
	}
	return key
}

// SetupKeyPath 返回安装密钥文件的绝对路径，便于启动日志定位当前实例的工作目录。
func SetupKeyPath() string {
	if abs, err := filepath.Abs(setupKeyFile); err == nil {
		return abs
	}
	return setupKeyFile
}

// VerifySetupKey 校验一次性安装密钥（忽略首尾空白/BOM，恒定时间比较防时序侧信道）
func VerifySetupKey(key string) bool {
	key = normalizeSetupKey(key)
	if key == "" {
		return false
	}
	expected := normalizeSetupKey(os.Getenv(setupKeyEnv))
	if expected == "" {
		b, err := os.ReadFile(setupKeyFile)
		if err != nil {
			return false
		}
		expected = normalizeSetupKey(string(b))
	}
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(key), []byte(expected)) == 1
}

func normalizeSetupKey(s string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "\ufeff"))
}

// MarkInstalled 删除一次性安装密钥并置位安装状态（向导永久关闭）。
// 注意：加密配置需在此之前已由 WriteSecureConfig 写入。
func MarkInstalled() error {
	_ = os.Remove(setupKeyFile)
	installedState.Store(true)
	return nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "setup-key-fallback-please-restart"
	}
	return hex.EncodeToString(b)
}
