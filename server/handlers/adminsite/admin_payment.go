package adminsite

import (
	"nvs-server/handlers/admincommon"
	"nvs-server/utils/infra"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	wallet "nvs-server/models/wallet"
)

// ==================== 支付通道管理端（§7.4） ====================
// 密钥纪律：secret 只写不读——GET 仅返回 secret_set 布尔；
// PUT 用指针语义：nil=保持原值，""=清空，非空=更新。

// AdminGetPaymentConfig GET /api/admin/payment/config — 读取配置（密钥掩码）
func AdminGetPaymentConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	cfg := wallet.GetPaymentConfig()
	infra.Success(c, gin.H{
		"enabled":       wallet.IsPaymentEnabled(),
		"provider":      cfg.Provider,
		"gateway_url":   cfg.GatewayURL,
		"app_id":        cfg.AppID,
		"secret_set":    cfg.Secret != "",
		"notify_url":    cfg.NotifyURL,
		"return_url":    cfg.ReturnURL,
		"token_per_fen": cfg.TokenPerFen,
		"min_fen":       cfg.MinFen,
		"max_fen":       cfg.MaxFen,
		"order_ttl_min": cfg.OrderTTLMin,
		// #67 官方直连：非敏感字段可读，私钥/密钥只返回「是否已设置」
		"wx_app_id":    cfg.WxAppID,
		"wx_mch_id":    cfg.WxMchID,
		"wx_serial_no": cfg.WxSerialNo,
		"ali_app_id":   cfg.AliAppID,
		"ali_sandbox":  cfg.AliSandbox,
		"direct_set":   cfg.DirectSensitiveSet(),
		"tiers":        wallet.GetPaymentTiers(),
		"stats":        wallet.PaymentStats(),
	})
}

// AdminSetPaymentConfig PUT /api/admin/payment/config — 保存配置（立即生效）
func AdminSetPaymentConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Enabled     *bool   `json:"enabled"`
		Provider    string  `json:"provider"`
		GatewayURL  string  `json:"gateway_url"`
		AppID       string  `json:"app_id"`
		Secret      *string `json:"secret"` // nil=保持，""=清空
		NotifyURL   string  `json:"notify_url"`
		ReturnURL   string  `json:"return_url"`
		TokenPerFen int64   `json:"token_per_fen"`
		MinFen      int64   `json:"min_fen"`
		MaxFen      int64   `json:"max_fen"`
		OrderTTLMin int     `json:"order_ttl_min"`
		// #67 官方直连凭据（私钥类用指针：nil=保持原值，""=清空）
		WxAppID        string  `json:"wx_app_id"`
		WxMchID        string  `json:"wx_mch_id"`
		WxSerialNo     string  `json:"wx_serial_no"`
		WxAPIV3Key     *string `json:"wx_api_v3_key"`
		WxPrivateKey   *string `json:"wx_private_key"`
		WxPlatformCert *string `json:"wx_platform_cert"`
		AliAppID       string  `json:"ali_app_id"`
		AliPrivateKey  *string `json:"ali_private_key"`
		AliPublicKey   *string `json:"ali_public_key"`
		AliSandbox     *bool   `json:"ali_sandbox"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	cfg := wallet.GetPaymentConfig() // 以现值起步，未传字段保持
	cfg.Provider = req.Provider
	cfg.GatewayURL = req.GatewayURL
	cfg.AppID = req.AppID
	if req.Secret != nil {
		cfg.Secret = *req.Secret
	}
	cfg.NotifyURL = req.NotifyURL
	cfg.ReturnURL = req.ReturnURL
	if req.TokenPerFen > 0 {
		cfg.TokenPerFen = req.TokenPerFen
	}
	if req.MinFen > 0 {
		cfg.MinFen = req.MinFen
	}
	if req.MaxFen > 0 {
		cfg.MaxFen = req.MaxFen
	}
	if req.OrderTTLMin > 0 {
		cfg.OrderTTLMin = req.OrderTTLMin
	}
	// #67 直连凭据：非敏感字段直接覆盖，敏感字段仅在显式传入时改动
	cfg.WxAppID = req.WxAppID
	cfg.WxMchID = req.WxMchID
	cfg.WxSerialNo = req.WxSerialNo
	cfg.AliAppID = req.AliAppID
	if req.AliSandbox != nil {
		cfg.AliSandbox = *req.AliSandbox
	}
	if req.WxAPIV3Key != nil {
		cfg.WxAPIV3Key = *req.WxAPIV3Key
	}
	if req.WxPrivateKey != nil {
		cfg.WxPrivateKey = *req.WxPrivateKey
	}
	if req.WxPlatformCert != nil {
		cfg.WxPlatformCert = *req.WxPlatformCert
	}
	if req.AliPrivateKey != nil {
		cfg.AliPrivateKey = *req.AliPrivateKey
	}
	if req.AliPublicKey != nil {
		cfg.AliPublicKey = *req.AliPublicKey
	}
	if err := wallet.SetPaymentConfig(cfg); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	if req.Enabled != nil {
		if err := wallet.SetPaymentEnabled(*req.Enabled); err != nil {
			infra.InternalError(c, "保存失败")
			return
		}
	}
	infra.Success(c, gin.H{"message": "支付配置已保存（立即生效）"})
}

// AdminSetPaymentTiers PUT /api/admin/payment/tiers — 保存充值档位
func AdminSetPaymentTiers(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		Tiers []wallet.PaymentTier `json:"tiers"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := wallet.SetPaymentTiers(req.Tiers); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"message": "档位已保存（立即生效，仅影响新订单）"})
}

// AdminListPaymentOrders GET /api/admin/payment/orders — 订单列表（status/user_id 筛选）
func AdminListPaymentOrders(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	userID64, _ := strconv.ParseUint(strings.TrimSpace(c.Query("user_id")), 10, 64)
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	list, total, err := wallet.AdminListRechargeOrders(c.Query("status"), uint(userID64), page, pageSize)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	infra.Success(c, gin.H{"list": list, "total": total, "page": page, "page_size": pageSize})
}

// AdminMarkOrderPaid POST /api/admin/payment/orders/mark-paid — 手动补单（留痕）
func AdminMarkOrderPaid(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var req struct {
		OrderNo       string `json:"order_no"`
		TransactionID string `json:"transaction_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	req.OrderNo = strings.TrimSpace(req.OrderNo)
	if req.OrderNo == "" {
		infra.BadRequest(c, "订单号不能为空")
		return
	}
	if req.TransactionID == "" {
		req.TransactionID = "ADMIN-" + req.OrderNo
	}
	order, credited, err := wallet.MarkOrderPaid(req.OrderNo, strings.TrimSpace(req.TransactionID), "manual mark-paid by admin")
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	msg := "补单完成，代币已到账"
	if !credited {
		msg = "该订单此前已到账（幂等，未重复入账）"
	}
	infra.Success(c, gin.H{
		"message":      msg,
		"credited":     credited,
		"token_amount": order.TokenAmount,
		"balance":      wallet.GetTokenBalance(order.UserID),
	})
}
