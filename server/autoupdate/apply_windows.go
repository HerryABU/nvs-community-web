//go:build windows

package autoupdate

import (
	"fmt"
	"os/exec"
	"syscall"
)

// spawnDetached 启动独立的 Windows 替换进程，不受当前服务退出影响。
func spawnDetached(script string) error {
	cmd := exec.Command("cmd", "/c", "start", "", "/min", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | syscall.CREATE_NEW_PROCESS_GROUP, // DETACHED_PROCESS
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动更新替换进程失败: %w", err)
	}
	return nil
}
