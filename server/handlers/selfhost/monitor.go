package selfhosthandler

// 自托管「管理员可见」的资源体检接口：流量限额 + 应用数据 + 应用权限。

import (
	"github.com/gin-gonic/gin"
	"nvs-server/middleware"
	"nvs-server/selfhost"
	"nvs-server/utils/infra"
)

// GET /api/admin/selfhost/monitor  全站体检（含汇总）
func AdminMonitor(c *gin.Context) {
	list, err := selfhost.ListProjectHealth()
	if err != nil {
		infra.InternalError(c, "体检数据读取失败")
		return
	}
	infra.Success(c, gin.H{
		"items":   list,
		"summary": selfhost.SummarizeHealth(list),
	})
}

// GET /api/admin/selfhost/monitor/:id  单项目体检
func AdminProjectHealth(c *gin.Context) {
	h, err := selfhost.GetProjectHealth(parseUint(c.Param("id")))
	if err != nil {
		infra.NotFound(c, "项目不存在")
		return
	}
	infra.Success(c, gin.H{"health": h})
}

// PUT /api/admin/selfhost/limits  保存限额
func AdminSaveLimit(c *gin.Context) {
	var in selfhost.ProjectLimit
	if err := c.ShouldBindJSON(&in); err != nil {
		infra.BadRequest(c, "参数不合法")
		return
	}
	l, err := selfhost.SaveLimit(in)
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"limit": l})
}

// POST /api/admin/selfhost/monitor/refresh  立即重算限额拦截快照
func AdminRefreshMonitor(c *gin.Context) {
	selfhost.StartQuotaWatcher()
	selfhost.RefreshQuotaNow()
	infra.SuccessMessage(c, "已重新检测", nil)
}

// GET /api/selfhost/projects/:id/monitor — 用户查看自己项目的资源用量
//
// 只返回本人项目；即使项目已公开，也不向他人暴露流量/体积/限额详情。
func MyProjectHealth(c *gin.Context) {
	uid := middleware.UserID(c)
	p, err := selfhost.GetProject(parseUint(c.Param("id")))
	if err != nil || p.UserID != uid {
		infra.NotFound(c, "项目不存在")
		return
	}
	h, err := selfhost.GetProjectHealth(p.ID)
	if err != nil {
		infra.InternalError(c, "体检数据读取失败")
		return
	}
	// 不把管理员专属的 OwnerName / 审核内部字段带给用户
	infra.Success(c, gin.H{"health": h})
}

// GET /api/selfhost/monitor — 我所有项目的用量汇总
func MyMonitor(c *gin.Context) {
	uid := middleware.UserID(c)
	all, err := selfhost.ListProjectHealth()
	if err != nil {
		infra.InternalError(c, "体检数据读取失败")
		return
	}
	mine := make([]selfhost.ProjectHealth, 0, len(all))
	for _, h := range all {
		if h.OwnerID == uid {
			mine = append(mine, h)
		}
	}
	infra.Success(c, gin.H{"items": mine})
}

// GET /api/admin/selfhost/scans — 上传安全扫描记录
func AdminScans(c *gin.Context) {
	list, err := selfhost.RecentScans(100)
	if err != nil {
		infra.InternalError(c, "扫描记录读取失败")
		return
	}
	infra.Success(c, gin.H{"items": list})
}

// POST /api/admin/selfhost/users/:id/ban — 封禁/解封用户的自托管功能
func AdminBanUser(c *gin.Context) {
	uid := parseUint(c.Param("id"))
	var req struct {
		Banned bool   `json:"banned"`
		Reason string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误")
		return
	}
	if err := selfhost.BanUser(uid, req.Banned, req.Reason); err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.SuccessMessage(c, "已更新用户自托管权限", nil)
}
