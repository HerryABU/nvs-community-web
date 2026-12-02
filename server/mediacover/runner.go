package mediacover

// ════════════════ ffmpeg 调用安全加固 ════════════════
//
// ffmpeg 本身可信，输入不可信。除 validate.go 的格式校验外，调用本身还要：
//   - 全局 -nostdin：避免 ffmpeg 读 stdin 或被管道数据影响
//   - -threads 1 / -filter_threads 1：限制解码/滤镜线程，防止 fork 炸弹式资源占用
//   - -probesize / -analyzeduration：限制分析的数据量，避免恶意文件让 ffmpeg 扫全片
//   - -max_alloc：限制单次内存分配
//   - context 超时：已有，保留
//
// 沙箱边界（可选）：主程序零嵌入，但允许站长通过 SetSandboxProvider 注入
// 自己的隔离包装命令（如 docker run --rm --memory=512m --network=none ...）。
// 默认不包装；依赖中心会明确警告「当前裸进程调用」。

import (
	"context"
	"os/exec"
	"strings"
)

// sandboxProvider 把 (ffmpeg 路径, 参数) 包装成隔离环境里的 (命令, 参数)。
// 返回值必须仍然以 ffmpeg 可执行文件为实际执行体，不能替换成任意命令。
// 由上层（管理员配置）注入；nil 表示裸调用。
var sandboxProvider func(bin string, args []string) (string, []string)

// SetSandboxProvider 设置 ffmpeg 沙箱包装器。
// 例：docker run --rm --network=none --memory=512m --cpus=1 -v <dir>:/m ...
func SetSandboxProvider(p func(bin string, args []string) (string, []string)) { sandboxProvider = p }

// SandboxEnabled 是否配置了沙箱包装（供依赖中心展示）
func SandboxEnabled() bool { return sandboxProvider != nil }

// hardenedArgs 在用户可控参数前插入全局安全参数。
// 注意：ffmpeg 全局参数必须出现在第一个 -i 之前才生效。
func hardenedArgs() []string {
	return []string{
		"-nostdin",
		"-threads", "1",
		"-filter_threads", "1",
		"-probesize", "5000000", // 分析前 5MB
		"-analyzeduration", "5000000", // 分析前 5 秒
		"-max_alloc", "67108864", // 单次分配上限 64MB
	}
}

// buildCommand 构造加固后的 exec.Cmd（含可选沙箱包装）。
func buildCommand(ctx context.Context, bin string, args []string) *exec.Cmd {
	all := append(hardenedArgs(), args...)
	actualBin, actualArgs := bin, all
	if sandboxProvider != nil {
		wrappedBin, wrappedArgs := sandboxProvider(bin, all)
		// 防御性校验：包装器不能把执行体换成空命令
		if strings.TrimSpace(wrappedBin) != "" {
			actualBin, actualArgs = wrappedBin, wrappedArgs
		}
	}
	return exec.CommandContext(ctx, actualBin, actualArgs...)
}
