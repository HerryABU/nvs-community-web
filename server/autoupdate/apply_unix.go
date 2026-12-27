//go:build !windows

package autoupdate

import (
	"fmt"
	"os/exec"
	"syscall"
)

// spawnDetached 启动独立的 POSIX 替换进程（setsid 脱离当前会话）。
func spawnDetached(script string) error {
	cmd := exec.Command("/bin/sh", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动更新替换进程失败: %w", err)
	}
	return nil
}
