package selfhost

// ════════════════ 可执行程序自托管策略 ════════════════
//
// 用户上传的不可信可执行程序如果要由平台代跑，必须有硬件/内核级隔离边界。
// 没有隔离运行时时默认关闭，并明确告知站长风险；站长可手动开启（风险自担）。
//
// html-wasm 不受此限制：wasm 在浏览器沙箱里执行，不进入平台进程。

import (
	"fmt"
	"path/filepath"
	"strings"

	"nvs-server/models"
)

const execManualKey = "selfhost_exec_manual_enabled"

// ExecPolicy 当前可执行程序自托管策略
type ExecPolicy struct {
	Enabled       bool   `json:"enabled"`        // 是否允许上传非 wasm 可执行程序
	HasBoundary   bool   `json:"has_boundary"`   // 探测到硬件隔离运行时
	ManualEnabled bool   `json:"manual_enabled"` // 站长手动开启
	Reason        string `json:"reason"`         // 给站长看的说明
}

// GetExecPolicy 计算策略（每次读，保证管理员改完立即生效）。
func GetExecPolicy() ExecPolicy {
	runtimes := ProbeIsolationRuntimes(false)
	has := HasHardBoundary(runtimes)
	manual := models.GetPlatformConfig(execManualKey) == "true"

	p := ExecPolicy{HasBoundary: has, ManualEnabled: manual}
	switch {
	case has:
		p.Enabled = true
		p.Reason = "已检测到硬件隔离运行时；可执行程序自托管可用。仍建议开启前复核每个项目。"
	case manual:
		p.Enabled = true
		p.Reason = "未检测到硬件隔离运行时，但站长已手动开启可执行程序自托管。" +
			"当前没有 microVM / gVisor 边界，用户上传的程序若由平台代跑存在逃逸风险——请自行承担。"
	default:
		p.Enabled = false
		p.Reason = "未检测到 gVisor / Firecracker / Microsandbox 等硬件隔离运行时，" +
			"可执行程序自托管已默认关闭（防止不可信代码逃逸）。html-wasm 不受影响。站长可在外部依赖页手动开启。"
	}
	return p
}

// SetExecManualEnabled 站长手动开启/关闭可执行程序自托管
func SetExecManualEnabled(on bool) error {
	v := "false"
	if on {
		v = "true"
	}
	return models.SetPlatformConfig(execManualKey, v)
}

// IsWasmBinary 是否浏览器沙箱执行的 wasm 产物
func IsWasmBinary(name string) bool {
	return strings.EqualFold(filepath.Ext(name), ".wasm")
}

// CheckExecAllowed 校验可执行程序上传是否被策略允许。
//
// wasm 在浏览器沙箱执行，不受此开关影响——但必须校验文件头真的是 wasm，
// 否则把 .exe 改名成 .wasm 就能绕过策略（name 来自用户输入）。
// header 为 nil 时按扩展名放行（兼容调用方拿不到文件流的场景）。
func CheckExecAllowed(name string, header []byte) error {
	if IsWasmBinary(name) {
		if header == nil {
			return nil
		}
		if len(header) >= 4 && header[0] == 0x00 && header[1] == 'a' &&
			header[2] == 's' && header[3] == 'm' {
			return nil
		}
		return fmt.Errorf("文件名以 .wasm 结尾，但内容不是有效的 WebAssembly 模块（文件头应为 \\0asm），拒绝以此绕过可执行程序限制")
	}
	p := GetExecPolicy()
	if !p.Enabled {
		return fmt.Errorf("可执行程序自托管当前关闭：%s", p.Reason)
	}
	return nil
}
