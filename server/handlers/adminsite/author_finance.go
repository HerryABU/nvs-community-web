package adminsite

// author_finance.go — VIP 作者申请、作者收益与提现闭环。
// 与会员等级卡密（handlers/vipcard）区分：这里处理的是「作者身份申请」与「法币收益账」，
// 与代币（models/wallet）两套账目物理隔离。

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"nvs-server/handlers/admincommon"
	"nvs-server/handlers/hctx"
	"nvs-server/models"
	platform "nvs-server/models/platform"
	"nvs-server/utils/infra"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 提现按用户串行：SQLite 无行锁，同一用户并发提交会同时通过余额检查导致超提。
// NVS 单进程部署，进程内互斥即可覆盖真实并发场景；跨实例由 DB 唯一索引/事务兜底。
var withdrawalLocks sync.Map // userID -> *sync.Mutex

func withdrawalLock(userID uint) *sync.Mutex {
	l, _ := withdrawalLocks.LoadOrStore(userID, &sync.Mutex{})
	return l.(*sync.Mutex)
}

// earningsSummaryTx 事务内计算余额，供提现写入时复用（避免读旧快照）。
func earningsSummaryTx(tx *gorm.DB, userID uint) (total, held, available float64) {
	tx.Model(&platform.EarningsRecord{}).
		Where("user_id = ?", userID).
		Select("COALESCE(SUM(amount),0)").Scan(&total)
	tx.Model(&platform.WithdrawalRequest{}).
		Where("user_id = ? AND status IN ?", userID, []string{withdrawPending, withdrawApproved, withdrawPaid}).
		Select("COALESCE(SUM(amount),0)").Scan(&held)
	available = math.Max(0, math.Round((total-held)*100)/100)
	return
}

const (
	vipAppPending  = "pending"
	vipAppApproved = "approved"
	vipAppRejected = "rejected"

	withdrawPending  = "pending"
	withdrawApproved = "approved"
	withdrawPaid     = "paid"
	withdrawRejected = "rejected"
)

// earningsSummary 计算某作者的可提现余额（总收益 - 待处理/已打款提现）。
// 被驳回的提现不占用余额；pending/approved/paid 均占用，避免重复提现。
func earningsSummary(userID uint) (total, held, available float64, records []platform.EarningsRecord, withdrawals []platform.WithdrawalRequest) {
	models.DB.Model(&platform.EarningsRecord{}).
		Where("user_id = ?", userID).
		Select("COALESCE(SUM(amount),0)").Scan(&total)
	models.DB.Model(&platform.WithdrawalRequest{}).
		Where("user_id = ? AND status IN ?", userID, []string{withdrawPending, withdrawApproved, withdrawPaid}).
		Select("COALESCE(SUM(amount),0)").Scan(&held)
	available = math.Max(0, math.Round((total-held)*100)/100)
	models.DB.Where("user_id = ?", userID).Order("created_at DESC").Limit(50).Find(&records)
	models.DB.Where("user_id = ?", userID).Order("created_at DESC").Limit(50).Find(&withdrawals)
	return
}

// ApplyVip POST /api/author/apply-vip — 申请成为 VIP 作者
func ApplyVip(c *gin.Context) {
	if !models.IsVipEnabled() {
		infra.Forbidden(c, "VIP 付费功能暂未开放")
		return
	}
	userID := hctx.CurrentUserID(c)
	user, err := models.GetUserByID(userID)
	if err != nil || (user.Role != "author" && user.Role != "vip_author") {
		infra.Forbidden(c, "需要先成为认证作者")
		return
	}
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)

	var app platform.VipApplication
	if err := models.DB.Where("user_id = ?", userID).First(&app).Error; err == nil {
		if app.Status == vipAppPending || app.Status == vipAppApproved {
			infra.Success(c, app)
			return
		}
		// 上次被驳回：允许重新提交
		if err := models.DB.Model(&app).Updates(map[string]any{
			"status": vipAppPending, "reason": req.Reason, "reviewed_at": nil,
		}).Error; err != nil {
			infra.InternalError(c, "提交失败")
			return
		}
		app.Status = vipAppPending
		app.Reason = req.Reason
		app.ReviewedAt = nil
		infra.SuccessMessage(c, "已重新提交申请", app)
		return
	}
	app = platform.VipApplication{UserID: userID, Status: vipAppPending, Reason: req.Reason}
	if err := models.DB.Create(&app).Error; err != nil {
		infra.InternalError(c, "提交失败")
		return
	}
	infra.SuccessMessage(c, "已提交申请，等待站长审核", app)
}

// MyVipApplication GET /api/author/vip-application — 查看我当前的 VIP 申请状态
func MyVipApplication(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var app platform.VipApplication
	if err := models.DB.Where("user_id = ?", userID).First(&app).Error; err != nil {
		infra.Success(c, gin.H{"status": "", "application": nil})
		return
	}
	infra.Success(c, gin.H{"status": app.Status, "application": app, "vip_enabled": models.IsVipEnabled()})
}

// ListVipApplications GET /api/admin/vip-applications — 查看 VIP 申请列表
func ListVipApplications(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var apps []platform.VipApplication
	models.DB.Preload("User").Order("created_at DESC").Find(&apps)
	infra.Success(c, apps)
}

// ApproveVip POST /api/admin/vip-applications/:id/approve — 批准 VIP 申请
func ApproveVip(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "请求有误")
		return
	}
	var app platform.VipApplication
	if err := models.DB.First(&app, id).Error; err != nil {
		infra.NotFound(c, "申请不存在")
		return
	}
	if app.Status != vipAppPending {
		infra.BadRequest(c, "该申请已处理，不能重复审核")
		return
	}
	now := time.Now()
	res := models.DB.Model(&platform.VipApplication{}).
		Where("id = ? AND status = ?", id, vipAppPending).
		Updates(map[string]any{"status": vipAppApproved, "reviewed_at": now})
	if res.Error != nil || res.RowsAffected == 0 {
		infra.BadRequest(c, "该申请已处理，不能重复审核")
		return
	}
	// 只升级仍是 author 的账号：审核期间若被提升为管理员/警方，不能被降级
	models.DB.Model(&models.User{}).Where("id = ? AND role = ?", app.UserID, "author").
		Update("role", "vip_author")
	infra.SuccessMessage(c, "已批准", gin.H{"id": id, "status": vipAppApproved, "reviewed_at": now})
}

// RejectVip POST /api/admin/vip-applications/:id/reject — 驳回 VIP 申请
func RejectVip(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "请求有误")
		return
	}
	var app platform.VipApplication
	if err := models.DB.First(&app, id).Error; err != nil {
		infra.NotFound(c, "申请不存在")
		return
	}
	if app.Status != vipAppPending {
		infra.BadRequest(c, "该申请已处理，不能重复审核")
		return
	}
	now := time.Now()
	res := models.DB.Model(&platform.VipApplication{}).
		Where("id = ? AND status = ?", id, vipAppPending).
		Updates(map[string]any{"status": vipAppRejected, "reviewed_at": now})
	if res.Error != nil || res.RowsAffected == 0 {
		infra.BadRequest(c, "该申请已处理，不能重复审核")
		return
	}
	infra.SuccessMessage(c, "已驳回", gin.H{"id": id, "status": vipAppRejected, "reviewed_at": now})
}

// GetEarnings GET /api/author/earnings — 我的收益与提现记录
func GetEarnings(c *gin.Context) {
	total, held, available, records, withdrawals := earningsSummary(hctx.CurrentUserID(c))
	infra.Success(c, gin.H{
		"total_earnings": total,
		"held_amount":    held,
		"available":      available,
		"records":        records,
		"withdrawals":    withdrawals,
	})
}

// RequestWithdraw POST /api/author/withdraw — 发起提现申请
func RequestWithdraw(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var req struct {
		Amount  float64 `json:"amount"`
		Method  string  `json:"method"`
		Account string  `json:"account"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Amount <= 0 || math.IsNaN(req.Amount) || math.IsInf(req.Amount, 0) {
		infra.BadRequest(c, "请填写正确的提现金额")
		return
	}
	req.Amount = math.Round(req.Amount*100) / 100
	req.Method = strings.TrimSpace(req.Method)
	req.Account = strings.TrimSpace(req.Account)
	if req.Method == "" || req.Account == "" {
		infra.BadRequest(c, "请填写收款方式与收款账号")
		return
	}
	// 同一用户串行：余额检查 + pending 检查 + 建单必须原子，否则并发请求可各自通过检查导致超提
	mu := withdrawalLock(userID)
	mu.Lock()
	defer mu.Unlock()

	wr := &platform.WithdrawalRequest{
		UserID: userID, Amount: req.Amount, Method: req.Method,
		Account: req.Account, Status: withdrawPending,
	}
	err := models.DB.Transaction(func(tx *gorm.DB) error {
		var u models.User
		if e := tx.Select("id").Where("id = ?", userID).First(&u).Error; e != nil {
			return errors.New("用户不存在")
		}
		var pendingCount int64
		if e := tx.Model(&platform.WithdrawalRequest{}).
			Where("user_id = ? AND status IN ?", userID, []string{withdrawPending, withdrawApproved}).
			Count(&pendingCount).Error; e != nil {
			return e
		}
		if pendingCount > 0 {
			return errors.New("已有待处理的提现申请，请等待审核完成")
		}
		_, _, available := earningsSummaryTx(tx, userID)
		if req.Amount > available {
			return errors.New("提现金额超过可提现余额")
		}
		return tx.Create(wr).Error
	})
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.SuccessMessage(c, "提现申请已提交，等待站长审核", wr)
}

// ListWithdrawals GET /api/admin/withdrawals — 管理端提现申请列表
func ListWithdrawals(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var list []platform.WithdrawalRequest
	models.DB.Preload("User").Order("created_at DESC").Limit(200).Find(&list)
	infra.Success(c, list)
}

// ReviewWithdrawal POST /api/admin/withdrawals/:id/review — 审核提现申请
// body: { action: "approve" | "paid" | "reject", note?: string }
func ReviewWithdrawal(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "请求有误")
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误")
		return
	}
	target := req.Action
	if target == "approve" {
		target = withdrawApproved
	} else if target == "paid" {
		target = withdrawPaid
	} else if target == "reject" {
		target = withdrawRejected
	} else {
		infra.BadRequest(c, "不支持的审核动作")
		return
	}
	var wr platform.WithdrawalRequest
	if err := models.DB.First(&wr, id).Error; err != nil {
		infra.NotFound(c, "提现申请不存在")
		return
	}
	if wr.Status == withdrawPaid || wr.Status == withdrawRejected {
		infra.BadRequest(c, "该申请已结案，不能重复审核")
		return
	}
	if err := models.DB.Model(&platform.WithdrawalRequest{}).Where("id = ?", id).
		Update("status", target).Error; err != nil {
		infra.InternalError(c, "审核失败")
		return
	}
	wr.Status = target
	infra.SuccessMessage(c, "审核已保存", wr)
}

// GetFinanceOverview GET /api/admin/finance — 财务总览
func GetFinanceOverview(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var totalTips float64
	models.DB.Model(&platform.EarningsRecord{}).Select("COALESCE(SUM(amount),0)").Scan(&totalTips)
	var pendingWithdraw, paidWithdraw float64
	models.DB.Model(&platform.WithdrawalRequest{}).Where("status = ?", withdrawPending).
		Select("COALESCE(SUM(amount),0)").Scan(&pendingWithdraw)
	models.DB.Model(&platform.WithdrawalRequest{}).Where("status = ?", withdrawPaid).
		Select("COALESCE(SUM(amount),0)").Scan(&paidWithdraw)

	var userCount int64
	models.DB.Model(&models.User{}).Count(&userCount)

	infra.Success(c, gin.H{
		"total_earnings":    totalTips,
		"platform_fee":      totalTips * 0.10,
		"pending_withdraws": pendingWithdraw,
		"paid_withdraws":    paidWithdraw,
		"user_count":        userCount,
	})
}
