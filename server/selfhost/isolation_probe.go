package selfhost

// ════════════════ 硬件隔离运行时探测 ════════════════
//
// 用户上传的不可信可执行程序如果要由平台代跑，必须有真正的隔离边界。
// WSL / 进程容器 / seccomp 都不是安全边界（与宿主共享内核）——这里只认：
//   - gVisor (runsc)：Linux 用户态内核
//   - Firecracker：Linux KVM microVM
//   - Microsandbox (msb)：跨平台 microVM（Windows 需 WHP）
//   - Docker：仅作辅助信息（默认容器隔离不是安全边界，不能作为放行依据）
//
// 探测结果只影响「可执行程序自托管」是否默认可用，不自动启用任何执行能力。
// 站长可手动覆盖（风险自担），html-wasm 不受影响（浏览器沙箱执行）。

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// IsolationRuntime 单个隔离运行时的探测结果
type IsolationRuntime struct {
	Key          string `json:"key"` // gvisor / firecracker / microsandbox / docker
	Label        string `json:"label"`
	Available    bool   `json:"available"`
	Path         string `json:"path"`
	Version      string `json:"version"`
	HardBoundary bool   `json:"hard_boundary"` // 是否可作为硬件/内核级安全边界
	Note         string `json:"note"`
}

type isolationProbe struct {
	key, label, command string
	args                []string
	hardBoundary        bool
	note                string
}

// 固定命令表：不拼接用户输入、不走 shell，避免恶意 PATH 注入
var isolationProbes = []isolationProbe{
	{key: "gvisor", label: "gVisor (runsc)", command: "runsc", args: []string{"--version"}, hardBoundary: true,
		note: "Linux 用户态内核；需 runsc 在 PATH 中"},
	{key: "firecracker", label: "Firecracker", command: "firecracker", args: []string{"--version"}, hardBoundary: true,
		note: "Linux KVM microVM；需 /dev/kvm 可读写"},
	{key: "microsandbox", label: "Microsandbox", command: "msb", args: []string{"--version"}, hardBoundary: true,
		note: "跨平台 microVM；Windows 需启用 WHP（Windows Hypervisor Platform）"},
	{key: "docker", label: "Docker", command: "docker", args: []string{"--version"}, hardBoundary: false,
		note: "默认容器隔离与宿主共享内核，不是安全边界；仅作参考信息"},
}

var (
	probeMu       sync.RWMutex
	probeCache    []IsolationRuntime
	probeAt       time.Time
	probeDuration = 30 * time.Minute
)

// ProbeIsolationRuntimes 探测隔离运行时，带 30 分钟缓存。
// force=true 强制重新探测（管理页「重新检测」按钮）。
func ProbeIsolationRuntimes(force bool) []IsolationRuntime {
	probeMu.RLock()
	if !force && probeCache != nil && time.Since(probeAt) < probeDuration {
		out := append([]IsolationRuntime(nil), probeCache...)
		probeMu.RUnlock()
		return out
	}
	probeMu.RUnlock()

	out := make([]IsolationRuntime, 0, len(isolationProbes))
	for _, p := range isolationProbes {
		r := IsolationRuntime{
			Key: p.key, Label: p.label, HardBoundary: p.hardBoundary, Note: p.note,
		}
		path, err := exec.LookPath(p.command)
		if err == nil && path != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			raw, runErr := exec.CommandContext(ctx, path, p.args...).CombinedOutput()
			cancel()
			text := string(raw)
			if len(text) > 2048 {
				text = text[:2048]
			}
			r.Available = true
			r.Path = path
			r.Version = firstVersionLine(text)
			if runErr != nil && r.Version == "" {
				r.Note += "（版本探测失败：可执行性未验证）"
				r.Available = false
			}
		}
		out = append(out, r)
	}

	probeMu.Lock()
	probeCache = out
	probeAt = time.Now()
	probeMu.Unlock()
	return append([]IsolationRuntime(nil), out...)
}

func firstVersionLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			if len(line) > 120 {
				line = line[:120]
			}
			return line
		}
	}
	return ""
}

// HasHardBoundary 是否存在任一可作为安全边界的隔离运行时
func HasHardBoundary(list []IsolationRuntime) bool {
	for _, r := range list {
		if r.Available && r.HardBoundary {
			return true
		}
	}
	return false
}
