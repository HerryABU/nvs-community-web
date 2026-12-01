package adminsite

import (
	"strings"

	"github.com/gin-gonic/gin"
	"nvs-server/handlers/admincommon"
	"nvs-server/mediacover"
	"nvs-server/models"
	"nvs-server/utils/infra"
)

// ════════════════ 依赖检测 ════════════════
//
// ffmpeg 是可选依赖（封面抽帧/时长解析），不随包分发——许可证红线。
// 站长可以在这里填自己机器上的 ffmpeg 可执行文件路径；没装就明确告知，
// 而不是让用户面对「封面一直不出来」却不知道为什么。

const ffmpegPathKey = "ffmpeg_path"

func init() {
	// 把后台配置接进 mediacover，避免工具包反向依赖 models
	mediacover.SetPathProvider(func() string {
		return strings.TrimSpace(models.GetPlatformConfig(ffmpegPathKey))
	})
}

// GetDependencies GET /api/admin/dependencies — 依赖状态
func GetDependencies(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	path, ok := mediacover.Probe()
	var hint string
	if !ok {
		hint = "未检测到 FFmpeg。视频封面自动抽帧、时长解析不可用；不影响发布，可手动上传封面。" +
			"可安装 FFmpeg 并在下方填写可执行文件路径，或通过环境变量 NVS_FFMPEG_PATH 指定。"
	}
	infra.Success(c, gin.H{
		"ffmpeg": gin.H{
			"available":  ok,
			"path":       path,
			"configured": strings.TrimSpace(models.GetPlatformConfig(ffmpegPathKey)) != "",
			"hint":       hint,
		},
	})
}

// SetFFmpegPath PUT /api/admin/dependencies/ffmpeg — 设置 FFmpeg 路径
func SetFFmpegPath(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误")
		return
	}
	p := strings.Trim(strings.TrimSpace(req.Path), `"`)
	if err := models.SetPlatformConfig(ffmpegPathKey, p); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	path, ok := mediacover.Probe()
	infra.Success(c, gin.H{
		"available": ok,
		"path":      path,
		"message":   map[bool]string{true: "FFmpeg 已就绪", false: "路径已保存，但未找到可用的 FFmpeg，请检查路径"}[ok],
	})
}
