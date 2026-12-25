package loginsecurity

import (
	"encoding/json"
	"log"
	"nvs-server/middleware"
	"nvs-server/models"
	"nvs-server/models/apikey"
	"nvs-server/utils/secure"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// Result 一次登录的风险判定结果，仅含可安全展示给本人的摘要，不含设备指纹原文。
type Result struct {
	Level    string   `json:"level"`
	Reasons  []string `json:"reasons"`
	Summary  string   `json:"summary"`
	Risky    bool     `json:"risky"`
	RecordID uint     `json:"record_id"`
}

const (
	historyLimit     = 500
	auditHistorySize = 200
	notifyCooldown   = 24 * time.Hour
)

// InspectAndRecord 在登录成功后调用：比对历史登录环境、落库登录记录、必要时发站内安全通知。
// 任何存储异常均降级为「不阻断登录」，只记录服务端日志，避免把合法用户锁在门外。
func InspectAndRecord(c *gin.Context, userID uint, method string) *Result {
	if c == nil || userID == 0 || models.DB == nil {
		return nil
	}
	env := Environment{
		Browser:     "",
		OS:          "",
		DeviceType:  "",
		Fingerprint: truncate(strings.TrimSpace(c.GetHeader(middleware.DeviceFingerprintHeader)), 64),
		IP:          truncate(c.ClientIP(), 45),
		Region:      truncate(secure.RegionForBinding(c.ClientIP()), 64),
		UserAgent:   truncate(c.Request.UserAgent(), 512),
	}
	env.Browser, env.OS, env.DeviceType = ParseUA(env.UserAgent)

	history, hasHistory := loadHistory(userID)
	reasons := detectReasons(env, history, hasHistory)
	level := RiskNormal
	if len(reasons) > 0 {
		level = RiskSuspicious
		for _, r := range reasons {
			if strings.HasPrefix(r, "anomaly:") {
				level = RiskAnomaly
				break
			}
		}
	}
	cleanReasons := make([]string, 0, len(reasons))
	summaryParts := make([]string, 0, len(reasons))
	for _, r := range reasons {
		cleanReasons = append(cleanReasons, strings.TrimPrefix(r, "anomaly:"))
		summaryParts = append(summaryParts, strings.TrimPrefix(r, "anomaly:"))
	}
	summary := strings.Join(summaryParts, "；")

	reasonsJSON, _ := json.Marshal(cleanReasons)
	rec := &LoginRecord{
		UserID:      userID,
		Method:      truncate(method, 24),
		Browser:     truncate(env.Browser, 64),
		OS:          truncate(env.OS, 64),
		DeviceType:  truncate(env.DeviceType, 24),
		Fingerprint: env.Fingerprint,
		IP:          env.IP,
		Region:      env.Region,
		RiskLevel:   level,
		Reasons:     string(reasonsJSON),
		UserAgent:   env.UserAgent,
		CreatedAt:   time.Now(),
	}
	if err := models.DB.Create(rec).Error; err != nil {
		log.Printf("[loginsecurity] 写入登录记录失败（用户 %d）：%v", userID, err)
	}

	res := &Result{
		Level:    level,
		Reasons:  cleanReasons,
		Summary:  summary,
		Risky:    level != RiskNormal,
		RecordID: rec.ID,
	}
	if res.Risky {
		notifyAnomaly(c, userID, env, res)
	}
	return res
}

// RecordBaseline 为「注册即登录」写入一条 normal 基线记录，
// 避免新账号首次登录被误报为「此前没有登录日志」，同时让后续换环境登录可被检出。
func RecordBaseline(c *gin.Context, userID uint, method string) {
	if c == nil || userID == 0 || models.DB == nil {
		return
	}
	env := Environment{
		Fingerprint: truncate(strings.TrimSpace(c.GetHeader(middleware.DeviceFingerprintHeader)), 64),
		IP:          truncate(c.ClientIP(), 45),
		Region:      truncate(secure.RegionForBinding(c.ClientIP()), 64),
		UserAgent:   truncate(c.Request.UserAgent(), 512),
	}
	env.Browser, env.OS, env.DeviceType = ParseUA(env.UserAgent)
	reasonsJSON, _ := json.Marshal([]string{"注册自动登录"})
	rec := &LoginRecord{
		UserID:      userID,
		Method:      truncate(method, 24),
		Browser:     truncate(env.Browser, 64),
		OS:          truncate(env.OS, 64),
		DeviceType:  truncate(env.DeviceType, 24),
		Fingerprint: env.Fingerprint,
		IP:          env.IP,
		Region:      env.Region,
		RiskLevel:   RiskNormal,
		Reasons:     string(reasonsJSON),
		UserAgent:   env.UserAgent,
		CreatedAt:   time.Now(),
	}
	if err := models.DB.Create(rec).Error; err != nil {
		log.Printf("[loginsecurity] 写入注册基线失败（用户 %d）：%v", userID, err)
	}
}

// loadHistory 加载历史登录环境。优先用结构化 login_records；
// 老库在本功能上线前没有该表数据，则回退读取 user_audit_logs 的 login_success 记录作为基线。
func loadHistory(userID uint) ([]Environment, bool) {
	var records []LoginRecord
	if err := models.DB.Model(&LoginRecord{}).
		Where("user_id = ?", userID).Order("id desc").Limit(historyLimit).
		Find(&records).Error; err == nil && len(records) > 0 {
		out := make([]Environment, 0, len(records))
		for _, r := range records {
			out = append(out, Environment{
				Browser:     r.Browser,
				OS:          r.OS,
				DeviceType:  r.DeviceType,
				Fingerprint: r.Fingerprint,
				IP:          r.IP,
				Region:      r.Region,
				UserAgent:   r.UserAgent,
			})
		}
		return out, true
	}

	var audits []apikey.UserAuditLog
	if err := models.DB.Model(&apikey.UserAuditLog{}).
		Where("user_id = ? AND action = ?", userID, apikey.AuditLoginSuccess).
		Order("id desc").Limit(auditHistorySize).
		Find(&audits).Error; err != nil || len(audits) == 0 {
		return nil, false
	}
	out := make([]Environment, 0, len(audits))
	for _, a := range audits {
		b, o, d := ParseUA(a.UserAgent)
		out = append(out, Environment{
			Browser: b, OS: o, DeviceType: d,
			IP: a.IP, UserAgent: a.UserAgent,
		})
	}
	return out, true
}

// detectReasons 返回命中的风险原因；带 "anomaly:" 前缀的为严重异常，其余为需留意。
func detectReasons(cur Environment, history []Environment, hasHistory bool) []string {
	if !hasHistory {
		return []string{"anomaly:此前没有登录日志，这是首次登录"}
	}
	reasons := make([]string, 0, 3)
	envSeen, fpSeen, regionSeen := false, false, false
	hasFpHistory, hasRegionHistory := false, false
	for _, h := range history {
		if h.Browser == cur.Browser && h.OS == cur.OS {
			envSeen = true
		}
		if h.Fingerprint != "" {
			hasFpHistory = true
			if h.Fingerprint == cur.Fingerprint {
				fpSeen = true
			}
		}
		if h.Region != "" {
			hasRegionHistory = true
			if h.Region == cur.Region {
				regionSeen = true
			}
		}
	}
	if !envSeen {
		reasons = append(reasons, "anomaly:首次从 "+cur.EnvKey()+" 登录")
	}
	// 老库回退的 user_audit_logs 不含指纹与地区，无历史基线时不得据此误报
	if cur.Fingerprint != "" && hasFpHistory && !fpSeen && envSeen {
		reasons = append(reasons, "设备指纹与历史登录设备不同")
	}
	if cur.Region != "" && hasRegionHistory && !regionSeen {
		reasons = append(reasons, "登录地区与历史不同（"+cur.Region+"）")
	}
	return reasons
}

// notifyAnomaly 写合规审计并发送站内安全提醒；同一用户同一环境 24 小时内只提醒一次，避免刷屏。
func notifyAnomaly(c *gin.Context, userID uint, env Environment, res *Result) {
	detail := "异常登录检测：" + res.Summary + " | IP " + env.IP + " | " + env.EnvKey()
	apikey.RecordUserAudit(&apikey.UserAuditLog{
		UserID:    userID,
		Action:    AuditLoginAnomaly,
		IP:        env.IP,
		UserAgent: env.UserAgent,
		Detail:    truncate(detail, 1000),
		Result:    "warn",
	})

	title := "异常登录提醒：" + env.EnvKey()
	var count int64
	if err := models.DB.Model(&models.Notification{}).
		Where("user_id = ? AND type = ? AND title = ? AND created_at > ?",
			userID, NotifTypeLoginAnomaly, title, time.Now().Add(-notifyCooldown)).
		Count(&count).Error; err != nil || count > 0 {
		return
	}
	content := res.Summary + "（IP " + env.IP + "）。如非本人操作，请立即修改密码并退出所有设备。"
	_ = models.PushNotification(0, userID, NotifTypeLoginAnomaly, title, truncate(content, 500), "/me/security")
}
