package apikey

// API Key 体系 handler：
//   - 用户侧：创建/查看/修改/重生成/删除自己的 API Key（配额在管理员角色上限内自设）
//   - 管理员侧：全局各角色配额配置、爬虫规则、限流日志与统计、全站 Key 一览
// 联邦 Key 的管理（/api/admin/sites/:id/keys/*）见 admin_site.go。

import (
	"fmt"
	"net"
	"nvs-server/handlers/admincommon"
	"nvs-server/handlers/hctx"
	"nvs-server/models"
	"nvs-server/security"
	"nvs-server/utils/infra"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"
	apikeym "nvs-server/models/apikey"
)

// apiKeyRoleForUser 用户角色 → Key 角色（vip_author 归入 author）
func apiKeyRoleForUser(role string) string {
	switch role {
	case "admin":
		return "admin"
	case "author", "vip_author":
		return "author"
	default:
		return "reader"
	}
}

// parseOptionalTime 解析可选时间（支持 RFC3339 / "2006-01-02 15:04:05" / "2006-01-02"；空 = nil）
func parseOptionalTime(s string) (*time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"}
	for _, l := range layouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			if l == "2006-01-02" {
				// 仅日期 → 当天 23:59:59 过期
				t = t.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
			}
			return &t, nil
		}
	}
	return nil, fmt.Errorf("时间格式无效")
}

// validateAllowedIPs 校验 IP/CIDR 白名单（逗号分隔；空 = 不限制）
func validateAllowedIPs(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "/") {
			if _, _, err := net.ParseCIDR(part); err != nil {
				return fmt.Errorf("网段格式无效: %s", part)
			}
		} else if net.ParseIP(part) == nil {
			return fmt.Errorf("IP 格式无效: %s", part)
		}
	}
	return nil
}

// ==================== 用户侧：我的 API Key ====================

// ListMyAPIKeys GET /api/apikeys —— 我的 Key 列表 + 当前角色配额上限
func ListMyAPIKeys(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	var list []apikeym.APIKey
	models.DB.Where("user_id = ?", uid).Order("id DESC").Find(&list)
	role := apiKeyRoleForUser(hctx.CurrentUserRole(c))
	cfg := apikeym.LoadAPIRateLimitConfig()
	quota := cfg.RoleQuotaFor(role)
	// 管理员按人限流：叠加用户专属策略（展示为「实际生效配额」）
	effective := gin.H{"req": quota.Req, "window": quota.Window}
	limits := gin.H{"max_keys": 0, "keys_banned": false, "ban_reason": ""}
	if p := apikeym.GetUserAPIPolicy(uid); p != nil {
		req, win := quota.Req, quota.Window
		if p.QuotaPerMin > 0 && p.QuotaPerMin < req {
			req = p.QuotaPerMin
		}
		if p.WindowSecs > 0 {
			win = p.WindowSecs
		}
		effective = gin.H{"req": req, "window": win}
		limits = gin.H{"max_keys": p.MaxKeys, "keys_banned": p.IsBannedNow(), "ban_reason": p.BanReason}
	}
	infra.Success(c, gin.H{
		"list":            list,
		"role":            role,
		"role_quota":      gin.H{"req": quota.Req, "window": quota.Window},
		"effective_quota": effective,
		"limits":          limits,
	})
}

// CreateAPIKey POST /api/apikeys —— 创建 Key（完整 Key 仅此一次返回）
func CreateAPIKey(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	var req struct {
		Name        string `json:"name"`
		QuotaPerMin int    `json:"quota_per_min"` // 0 = 使用角色上限
		AllowedIPs  string `json:"allowed_ips"`
		ExpiresAt   string `json:"expires_at"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := validateAllowedIPs(req.AllowedIPs); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	expiresAt, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		infra.BadRequest(c, "过期时间格式无效（支持 YYYY-MM-DD / YYYY-MM-DD HH:MM:SS / RFC3339）")
		return
	}
	if expiresAt != nil && expiresAt.Before(time.Now()) {
		infra.BadRequest(c, "过期时间不能早于当前时间")
		return
	}

	// 管理员按人管控：封禁中禁止新建 Key；达到 Key 数上限同样拒绝
	if policy := apikeym.GetUserAPIPolicy(uid); policy != nil {
		if policy.IsBannedNow() {
			reason := policy.BanReason
			if reason == "" {
				reason = "管理员已封禁你的 API 访问"
			}
			infra.Forbidden(c, reason)
			return
		}
		if policy.MaxKeys > 0 {
			var used int64
			models.DB.Model(&apikeym.APIKey{}).Where("user_id = ?", uid).Count(&used)
			if int(used) >= policy.MaxKeys {
				infra.Forbidden(c, fmt.Sprintf("管理员限制了你最多持有 %d 个 API Key，请先删除后再创建", policy.MaxKeys))
				return
			}
		}
	}

	role := apiKeyRoleForUser(hctx.CurrentUserRole(c))
	cfg := apikeym.LoadAPIRateLimitConfig()
	roleQuota := cfg.RoleQuotaFor(role)
	quota := req.QuotaPerMin
	if quota <= 0 {
		quota = roleQuota.Req
	}
	if quota > roleQuota.Req {
		infra.BadRequest(c, fmt.Sprintf("请求配额不能超过当前角色上限 %d 次/%d 秒", roleQuota.Req, roleQuota.Window))
		return
	}

	full, prefix, hash, err := apikeym.GenerateAPIKey(role)
	if err != nil {
		infra.InternalError(c, "生成 Key 失败")
		return
	}
	policy := bluemonday.StrictPolicy()
	key := &apikeym.APIKey{
		UserID: uid, Name: policy.Sanitize(strings.TrimSpace(req.Name)),
		Role: role, KeyHash: hash, KeyPrefix: prefix,
		QuotaPerMin: quota, AllowedIPs: strings.TrimSpace(req.AllowedIPs),
		ExpiresAt: expiresAt, IsActive: true,
	}
	if err := models.DB.Create(key).Error; err != nil {
		infra.InternalError(c, "保存 Key 失败")
		return
	}
	infra.Success(c, gin.H{
		"id": key.ID, "key": full, "key_prefix": prefix, "role": role,
		"quota_per_min": quota, "name": key.Name,
	})
}

// UpdateAPIKey PATCH /api/apikeys/:id —— 修改（名称/配额/IP 白名单/过期/启停）
func UpdateAPIKey(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var key apikeym.APIKey
	if err := models.DB.Where("id = ? AND user_id = ?", id, uid).First(&key).Error; err != nil {
		infra.NotFound(c, "Key 不存在")
		return
	}
	var req struct {
		Name        *string `json:"name"`
		QuotaPerMin *int    `json:"quota_per_min"`
		AllowedIPs  *string `json:"allowed_ips"`
		ExpiresAt   *string `json:"expires_at"` // 传空串 = 清除过期
		IsActive    *bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = bluemonday.StrictPolicy().Sanitize(strings.TrimSpace(*req.Name))
	}
	if req.QuotaPerMin != nil {
		roleQuota := apikeym.LoadAPIRateLimitConfig().RoleQuotaFor(key.Role)
		q := *req.QuotaPerMin
		if q <= 0 || q > roleQuota.Req {
			infra.BadRequest(c, fmt.Sprintf("请求配额需在 1 ~ %d 之间", roleQuota.Req))
			return
		}
		updates["quota_per_min"] = q
	}
	if req.AllowedIPs != nil {
		if err := validateAllowedIPs(*req.AllowedIPs); err != nil {
			infra.BadRequest(c, err.Error())
			return
		}
		updates["allowed_ips"] = strings.TrimSpace(*req.AllowedIPs)
	}
	if req.ExpiresAt != nil {
		t, err := parseOptionalTime(*req.ExpiresAt)
		if err != nil {
			infra.BadRequest(c, "过期时间格式无效")
			return
		}
		updates["expires_at"] = t
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if len(updates) > 0 {
		models.DB.Model(&key).Updates(updates)
	}
	infra.Success(c, gin.H{"message": "已更新", "key_prefix": key.KeyPrefix})
}

// RegenerateAPIKey POST /api/apikeys/:id/regenerate —— 重新生成（旧 Key 立即失效）
func RegenerateAPIKey(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var key apikeym.APIKey
	if err := models.DB.Where("id = ? AND user_id = ?", id, uid).First(&key).Error; err != nil {
		infra.NotFound(c, "Key 不存在")
		return
	}
	full, prefix, hash, err := apikeym.GenerateAPIKey(key.Role)
	if err != nil {
		infra.InternalError(c, "生成 Key 失败")
		return
	}
	models.DB.Model(&key).Updates(map[string]interface{}{
		"key_hash": hash, "key_prefix": prefix, "last_used_at": nil, "total_calls": 0,
	})
	infra.Success(c, gin.H{"message": "已重新生成，旧 Key 立即失效", "key": full, "key_prefix": prefix})
}

// DeleteAPIKey DELETE /api/apikeys/:id —— 删除（吊销）
func DeleteAPIKey(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "未登录")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	res := models.DB.Where("id = ? AND user_id = ?", id, uid).Delete(&apikeym.APIKey{})
	if res.RowsAffected == 0 {
		infra.NotFound(c, "Key 不存在")
		return
	}
	infra.Success(c, gin.H{"message": "已删除（吊销）"})
}

// ==================== 管理员侧：全局限流配置 ====================

// GetRateLimitConfig GET /api/admin/ratelimit/config
func GetRateLimitConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	cfg := apikeym.LoadAPIRateLimitConfig()
	infra.Success(c, gin.H{
		"config":                 cfg,
		"builtin_bot_keywords":   security.BuiltinBotKeywords(),
		"builtin_block_keywords": security.BuiltinBlockKeywords(),
	})
}

// UpdateRateLimitConfig PUT /api/admin/ratelimit/config —— 保存后立即热生效
func UpdateRateLimitConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var cfg apikeym.APIRateLimitConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := apikeym.SaveAPIRateLimitConfig(cfg); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	security.ReloadBotRules()
	infra.Success(c, gin.H{"message": "限流配置已保存并立即生效"})
}

// ListRateLimitLogs GET /api/admin/ratelimit/logs?type=&page=&page_size=
func ListRateLimitLogs(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	idType := strings.TrimSpace(c.Query("type"))
	list, total, err := apikeym.ListAccessLogs(page, pageSize, idType)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	infra.Success(c, gin.H{"list": list, "total": total})
}

// GetRateLimitStats GET /api/admin/ratelimit/stats
func GetRateLimitStats(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	infra.Success(c, security.RateLimitStats())
}

// ClearRateLimits POST /api/admin/ratelimit/clear —— 清空内存限流计数（误判解封）
func ClearRateLimits(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	security.ClearRateLimits()
	infra.Success(c, gin.H{"message": "限流计数已清空（如属误判，对应 IP/Key 已解封）"})
}

// AdminListAPIKeys GET /api/admin/ratelimit/keys —— 全站用户 Key 一览（附用户名）
func AdminListAPIKeys(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var keys []apikeym.APIKey
	models.DB.Order("id DESC").Limit(500).Find(&keys)

	// 收集用户名
	userIDs := make([]uint, 0, len(keys))
	for _, k := range keys {
		userIDs = append(userIDs, k.UserID)
	}
	names := map[uint]string{}
	if len(userIDs) > 0 {
		var users []models.User
		models.DB.Where("id IN ?", userIDs).Find(&users)
		for _, u := range users {
			names[u.ID] = u.Username
		}
	}
	// 用户级策略（整体封禁 / 专属配额）命中情况，供列表直接展示
	policies, _ := apikeym.ListUserAPIPolicies()
	policyMap := map[uint]*apikeym.UserAPIPolicy{}
	for i := range policies {
		policyMap[policies[i].UserID] = &policies[i]
	}
	type keyRow struct {
		apikeym.APIKey
		Username   string `json:"username"`
		UserBanned bool   `json:"user_banned"`   // 该用户名下 Key 被整体封禁
		UserQuota  int    `json:"user_quota"`    // 按人专属配额（0 = 跟随角色全局）
		Effective  int    `json:"effective_req"` // 实际生效配额
	}
	rows := make([]keyRow, 0, len(keys))
	for _, k := range keys {
		row := keyRow{APIKey: k, Username: names[k.UserID], Effective: k.QuotaPerMin}
		if p, ok := policyMap[k.UserID]; ok {
			row.UserBanned = p.IsBannedNow()
			row.UserQuota = p.QuotaPerMin
			if p.QuotaPerMin > 0 && (row.Effective <= 0 || p.QuotaPerMin < row.Effective) {
				row.Effective = p.QuotaPerMin
			}
		}
		rows = append(rows, row)
	}
	infra.Success(c, rows)
}

// ==================== 管理员侧：全站 Key 管理（绕过归属校验） ====================

// AdminRegenerateAPIKey POST /api/admin/ratelimit/keys/:id/regenerate —— 管理员重生成任意 Key（旧 Key 立即失效）
func AdminRegenerateAPIKey(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var key apikeym.APIKey
	if err := models.DB.First(&key, id).Error; err != nil {
		infra.NotFound(c, "Key 不存在")
		return
	}
	full, prefix, hash, err := apikeym.GenerateAPIKey(key.Role)
	if err != nil {
		infra.InternalError(c, "生成 Key 失败")
		return
	}
	models.DB.Model(&key).Updates(map[string]interface{}{
		"key_hash": hash, "key_prefix": prefix, "last_used_at": nil, "total_calls": 0,
	})
	infra.Success(c, gin.H{"message": "已重新生成，旧 Key 立即失效", "key": full, "key_prefix": prefix})
}

// AdminUpdateAPIKey PATCH /api/admin/ratelimit/keys/:id —— 管理员修改任意 Key（启停 / 备注）
func AdminUpdateAPIKey(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var key apikeym.APIKey
	if err := models.DB.First(&key, id).Error; err != nil {
		infra.NotFound(c, "Key 不存在")
		return
	}
	var req struct {
		Name     *string `json:"name"`
		IsActive *bool   `json:"is_active"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil {
		updates["name"] = bluemonday.StrictPolicy().Sanitize(strings.TrimSpace(*req.Name))
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if len(updates) > 0 {
		models.DB.Model(&key).Updates(updates)
	}
	infra.Success(c, gin.H{"message": "已更新", "key_prefix": key.KeyPrefix})
}

// AdminDeleteAPIKey DELETE /api/admin/ratelimit/keys/:id —— 管理员删除（吊销）任意 Key
func AdminDeleteAPIKey(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	res := models.DB.Delete(&apikeym.APIKey{}, id)
	if res.RowsAffected == 0 {
		infra.NotFound(c, "Key 不存在")
		return
	}
	infra.Success(c, gin.H{"message": "已删除（吊销）"})
}

// AdminTestAPIKey POST /api/admin/ratelimit/keys/:id/test
// 平台 API Key 连通性/有效性体检。
// 原始密钥仅存 sha256 哈希（创建时展示一次），无法做网络级 ping，
// 故此处校验「该 Key 当前是否可正常用于鉴权」：活跃、未封禁、未过期、
// 归属账号存在且未被按人策略禁用、配额 > 0。任一项异常即标记不通。
func AdminTestAPIKey(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var key apikeym.APIKey
	if err := models.DB.First(&key, id).Error; err != nil {
		infra.NotFound(c, "Key 不存在")
		return
	}
	now := time.Now()
	ok := true
	note := func(passed bool, name, passDetail, failDetail string) gin.H {
		if !passed {
			ok = false
		}
		d := passDetail
		if !passed {
			d = failDetail
		}
		return gin.H{"name": name, "ok": passed, "detail": d}
	}
	checks := []gin.H{
		note(key.IsActive, "密钥启用", "已启用", "已停用（IsActive=false）"),
		note(!key.IsBanned, "未被封禁", "未被封禁", "已被封禁："+key.BanReason),
		note(key.ExpiresAt == nil || key.ExpiresAt.After(now), "未过期",
			"无过期时间", "已于 "+key.ExpiresAt.Format("2006-01-02 15:04:05")+" 过期"),
		note(key.QuotaPerMin > 0, "配额有效", "配额 "+strconv.Itoa(key.QuotaPerMin)+" 次/分", "配额 ≤ 0，请求将被拒绝"),
	}

	// 归属账号与按人策略
	if u, uerr := models.GetUserByID(key.UserID); uerr != nil || u == nil {
		checks = append(checks, gin.H{"name": "归属账号", "ok": false, "detail": "归属用户不存在或已删除"})
		ok = false
	} else {
		checks = append(checks, gin.H{"name": "归属账号", "ok": true, "detail": "用户 @" + u.Username + " 存在"})
		if p := apikeym.GetUserAPIPolicy(key.UserID); p != nil && p.IsBannedNow() {
			reason := p.BanReason
			if reason == "" {
				reason = "管理员已封禁该用户 API 访问"
			}
			checks = append(checks, gin.H{"name": "按人策略", "ok": false, "detail": reason})
			ok = false
		} else {
			checks = append(checks, gin.H{"name": "按人策略", "ok": true, "detail": "无按人封禁"})
		}
	}

	msg := "连通性正常，Key 可用于鉴权"
	if !ok {
		msg = "检测到异常，Key 可能无法正常使用"
	}
	infra.Success(c, gin.H{"ok": ok, "message": msg, "checks": checks})
}
