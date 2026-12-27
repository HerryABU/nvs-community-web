package autoupdate

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"nvs-server/version"
)

var (
	shutdownOnce sync.Once
	shutdownFn   func()
)

// SetGracefulShutdown 注册优雅停机回调（由 main.go 注入 srv.Shutdown）。
// 应用更新时先拉起独立替换脚本，再触发回调退出本进程，随后脚本完成替换并重启。
func SetGracefulShutdown(fn func()) {
	shutdownFn = fn
}

func triggerShutdownSoon() {
	shutdownOnce.Do(func() {
		if shutdownFn == nil {
			return
		}
		go func() {
			time.Sleep(800 * time.Millisecond)
			shutdownFn()
		}()
	})
}

// PendingBinary 返回已解压待应用的二进制路径；若无则为空。
func PendingBinary(pendingVersion string) string {
	if pendingVersion == "" {
		return ""
	}
	p := filepath.Join(updatesRoot(), "pending", pendingVersion, BinaryName())
	if st, err := os.Stat(p); err == nil && st.Size() > 0 {
		return p
	}
	return ""
}

// PrepareApply 校验待应用版本并生成替换重启脚本（不立即停机）。
// 返回脚本路径与提示信息。
func PrepareApply(targetVersion string) (string, error) {
	targetVersion = NormalizeVersion(targetVersion)
	if CompareVersion(targetVersion, version.AppVersion) <= 0 {
		return "", fmt.Errorf("目标版本 %s 不高于当前版本 %s", targetVersion, version.AppVersion)
	}
	src := PendingBinary(targetVersion)
	if src == "" {
		return "", fmt.Errorf("版本 %s 尚未下载并解压完成", targetVersion)
	}
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("无法确定当前程序路径: %w", err)
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	src, err = filepath.Abs(src)
	if err != nil {
		return "", err
	}
	if err := ensureDirs(); err != nil {
		return "", err
	}
	pid := os.Getpid()
	bak := exe + ".bak-" + targetVersion
	script := filepath.Join(updatesRoot(), "apply-"+targetVersion+scriptExt())

	content, err := renderScript(exe, src, bak, pid)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(script, []byte(content), 0700); err != nil {
		return "", fmt.Errorf("写入更新脚本失败: %w", err)
	}
	return script, nil
}

// Apply 准备替换脚本、拉起独立进程并触发当前服务优雅停机。
func Apply(targetVersion string) (string, error) {
	script, err := PrepareApply(targetVersion)
	if err != nil {
		return "", err
	}
	if err := spawnDetached(script); err != nil {
		return "", err
	}
	triggerShutdownSoon()
	return script, nil
}

func scriptExt() string {
	if runtime.GOOS == "windows" {
		return ".bat"
	}
	return ".sh"
}

// validateScriptPath 防止路径中的特殊字符破坏脚本语法（不执行任何来自 Release 的内容）。
func validateScriptPath(p string) error {
	if strings.ContainsAny(p, "\"\r\n%&|<>\x00!") {
		return errors.New("路径包含不受支持的字符，无法安全生成更新脚本")
	}
	return nil
}

func renderScript(exe, src, bak string, pid int) (string, error) {
	if err := validateScriptPath(exe); err != nil {
		return "", err
	}
	if err := validateScriptPath(src); err != nil {
		return "", err
	}
	if err := validateScriptPath(bak); err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`@echo off
rem NVS 自动更新替换脚本（由服务端本地生成，不含任何远程下发代码）
set "PID=%d"
set "EXE=%s"
set "SRC=%s"
set "BAK=%s"
:wait
tasklist /FI "PID eq %%PID%%" /NH | findstr /R /C:"[ ]%%PID%%[ ]" >nul
if not errorlevel 1 (
  ping -n 2 127.0.0.1 >nul
  goto wait
)
if not exist "%%SRC%%" exit /b 1
copy /Y "%%EXE%%" "%%BAK%%" >nul
if errorlevel 1 exit /b 1
move /Y "%%SRC%%" "%%EXE%%" >nul
if errorlevel 1 (
  copy /Y "%%BAK%%" "%%EXE%%" >nul
  exit /b 1
)
start "" "%%EXE%%"
`, pid, exe, src, bak), nil
	}
	return fmt.Sprintf(`#!/bin/sh
# NVS 自动更新替换脚本（由服务端本地生成，不含任何远程下发代码）
PID=%d
EXE='%s'
SRC='%s'
BAK='%s'
i=0
while kill -0 "$PID" 2>/dev/null && [ "$i" -lt 60 ]; do
  sleep 0.5
  i=$((i + 1))
done
if kill -0 "$PID" 2>/dev/null; then exit 1; fi
[ -f "$SRC" ] || exit 1
cp -p "$EXE" "$BAK" || exit 1
mv -f "$SRC" "$EXE" || { cp -p "$BAK" "$EXE"; exit 1; }
chmod +x "$EXE"
nohup "$EXE" >/dev/null 2>&1 &
`, pid, posixQuote(exe), posixQuote(src), posixQuote(bak)), nil
}

func posixQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// DiscardPending 清理已下载/解压的待应用文件。
func DiscardPending() error {
	downloads := filepath.Join(updatesRoot(), "downloads")
	pending := filepath.Join(updatesRoot(), "pending")
	if err := os.RemoveAll(pending); err != nil {
		return err
	}
	if err := os.MkdirAll(pending, 0755); err != nil {
		return err
	}
	entries, err := os.ReadDir(downloads)
	if err != nil {
		return nil
	}
	for _, e := range entries {
		_ = os.Remove(filepath.Join(downloads, e.Name()))
	}
	return nil
}
