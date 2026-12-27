// Package adminupdate 提供站长后台的 GitHub Release 自动更新管理接口。
// 所有接口均要求 admin 角色（police 不在治理白名单内）。
package adminupdate

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"nvs-server/autoupdate"
	"nvs-server/handlers/admincommon"
	"nvs-server/utils/infra"
)

// GetStatus GET /api/admin/update/status — 当前版本 / 最新版本 / 配置 / 更新流水
func GetStatus(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	infra.Success(c, autoupdate.StatusView())
}

// Check POST /api/admin/update/check — 立即向 GitHub 检查最新 Release
func Check(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	st, err := autoupdate.Check(ctx, true)
	if err != nil {
		infra.SuccessMessage(c, "检查失败："+err.Error(), st)
		return
	}
	msg := "已是最新版本"
	if st.HasUpdate {
		msg = "发现新版本 " + st.LatestVersion
	}
	infra.SuccessMessage(c, msg, st)
}

// SaveConfig PUT /api/admin/update/config — 修改自动更新策略
func SaveConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req autoupdate.Config
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误")
		return
	}
	cfg, err := autoupdate.SaveConfig(req)
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.SuccessMessage(c, "自动更新设置已保存", gin.H{"config": cfg})
}

// Download POST /api/admin/update/download — 后台下载并校验最新平台更新包
func Download(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	st := autoupdate.StatusView()
	if !st.HasUpdate {
		infra.SuccessMessage(c, "当前已是最新版本", st)
		return
	}
	if err := autoupdate.StartDownloadAsync(); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.SuccessMessage(c, "已开始下载并通过 SHA256SUMS 校验，请稍候刷新状态", autoupdate.StatusView())
}

// Apply POST /api/admin/update/apply — 应用已就绪的待安装版本并重启服务
func Apply(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	_ = c.ShouldBindJSON(&req)
	target := req.Version
	if target == "" {
		target = autoupdate.StatusView().LatestVersion
	}
	if err := autoupdate.ApplyLatest(target); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.SuccessMessage(c, "更新已就绪，正在替换二进制并重启服务（约数秒后自动恢复）", autoupdate.StatusView())
}

// Dismiss POST /api/admin/update/dismiss — 忽略指定版本，不再提示
func Dismiss(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Version string `json:"version"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误")
		return
	}
	cfg := autoupdate.LoadConfig()
	cfg.IgnoreVersion = req.Version
	cfg, err := autoupdate.SaveConfig(cfg)
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.SuccessMessage(c, "已忽略该版本", gin.H{"config": cfg})
}
