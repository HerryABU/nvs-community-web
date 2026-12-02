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
// 探测是"系统级"的：主程序只调用系统已安装的命令，不嵌入任何二进制。
// 可用性判定不只看命令在不在 PATH，还要验关键前提：
//   - Firecracker 必须有可访问的 /dev/kvm
//   - Docker 必须 daemon 在跑（docker info 成功）
//   - gVisor / Microsandbox 以 --version 可执行为准
//
// 探测结果只影响「可执行程序自托管」是否默认可用，不自动启用任何执行能力。
// 站长可手动覆盖（风险自担），html-wasm 不受影响（浏览器沙箱执行）。

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// IsolationRuntime 单个隔离运行时的探测结果
type IsolationRuntime struct {
	Key          string `json:"key"` // gvisor / firecracker / microsandbox / docker
	Label        string `json:"label"`
	Available    bool   `json:"available"` // 命令存在 + 前提满足 + 真正可执行
	Path         string `json:"path"`
	Version      string `json:"version"`
	HardBoundary bool   `json:"hard_boundary"` // 是否可作为硬件/内核级安全边界
	Note         string `json:"note"`          // 用途说明
	Requirement  string `json:"requirement"`   // 当前前提满足情况（给站长看）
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
		note: "纯 Go 应用内核；Linux only，需 root/内核支持"},
	{key: "firecracker", label: "Firecracker", command: "firecracker", args: []string{"--version"}, hardBoundary: true,
		note: "Linux KVM microVM；还需 guest 内核与根文件系统"},
	{key: "microsandbox", label: "Microsandbox", command: "msb", args: []string{"--version"}, hardBoundary: true,
		note: "跨平台 microVM；Windows 需启用 WHP；beta 状态"},
	{key: "docker", label: "Docker", command: "docker", args: []string{"--version"}, hardBoundary: false,
		note: "默认容器与宿主共享内核，不是安全边界；仅作参考"},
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
		if err != nil || path == "" {
			r.Requirement = "未安装：PATH 中找不到 " + p.command
			out = append(out, r)
			continue
		}
		r.Path = path
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		raw, runErr := exec.CommandContext(ctx, path, p.args...).CombinedOutput()
		cancel()
		text := string(raw)
		if len(text) > 2048 {
			text = text[:2048]
		}
		r.Version = firstVersionLine(text)
		if runErr != nil && r.Version == "" {
			r.Requirement = "已安装但无法执行 " + p.command + " --version（可能损坏或权限不足）"
			out = append(out, r)
			continue
		}

		// 各运行时的关键前提
		switch p.key {
		case "firecracker":
			if runtime.GOOS != "linux" {
				r.Requirement = "当前平台 " + runtime.GOOS + " 不支持 Firecracker（需 Linux + KVM）"
			} else if st, e := os.Stat("/dev/kvm"); e != nil {
				r.Requirement = "已安装，但 /dev/kvm 不存在（需在 BIOS 开启虚拟化并加载 kvm 模块）"
			} else if st.IsDir() {
				r.Requirement = "已安装，但 /dev/kvm 不是设备文件"
			} else {
				r.Requirement = "已安装，/dev/kvm 存在（仍需 root 权限与 guest 内核/根文件系统）"
				r.Available = true
			}
		case "gvisor":
			if runtime.GOOS != "linux" {
				r.Requirement = "当前平台 " + runtime.GOOS + " 不支持 gVisor（需 Linux）"
			} else {
				r.Requirement = "已安装且可执行（仍需 root 权限与内核支持）"
				r.Available = true
			}
		case "microsandbox":
			r.Available = true
			if runtime.GOOS == "windows" {
				r.Requirement = "已安装且可执行；Windows 还需启用 WHP（Hyper-V 平台）才能真正运行 microVM"
			} else {
				r.Requirement = "已安装且可执行（Linux 需 KVM、macOS 需 Apple Silicon）"
			}
		case "docker":
			// daemon 探测：docker info 成功才算真可用
			ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
			_, infoErr := exec.CommandContext(ctx2, path, "info").CombinedOutput()
			cancel2()
			if infoErr != nil {
				r.Requirement = "已安装 CLI，但 Docker daemon 未运行（docker info 失败）"
			} else {
				r.Requirement = "CLI + daemon 均正常（仅参考，不是安全边界）"
				r.Available = true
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
