// Package loginsecurity 负责异常登录检测与登录留痕。
//
// 与 user_audit_logs 的分工：
//   - user_audit_logs 是 176 号令合规审计（登录成功/失败/改密/登出等全量行为）；
//   - login_records 是结构化的「登录环境」台账（浏览器 / 操作系统 / 设备指纹 / IP / 地区 / 风险判定），
//     作为异常登录判定的事实来源，并对用户本人开放查询。
//
// 会话 Cookie 始终由 middleware.SetTokenCookie / SetRefreshCookie 写入，
// 保持 HttpOnly + SameSite=Lax；本包不签发任何 JS 可读凭据。
package loginsecurity

import (
	"nvs-server/models"
	"time"
)

// 风险等级
const (
	RiskNormal     = "normal"     // 与历史环境一致
	RiskSuspicious = "suspicious" // 新设备指纹 / 新地区，需留意
	RiskAnomaly    = "anomaly"    // 此前无登录日志，或首次出现的新浏览器 / 操作系统组合
)

// 站内通知类型（消息中心据此展示安全告警样式）
const NotifTypeLoginAnomaly = "login_anomaly"

// 审计动作（写入 user_audit_logs.action，size:30）
const AuditLoginAnomaly = "login_anomaly"

// LoginRecord 一次成功登录的环境快照与风险判定结果。
type LoginRecord struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"not null;index:idx_login_records_user_time,priority:1" json:"user_id"`
	Method      string    `gorm:"size:24;not null;default:''" json:"method"`      // password / phone / wechat / register
	Browser     string    `gorm:"size:64;not null;default:''" json:"browser"`     // 解析后的浏览器
	OS          string    `gorm:"size:64;not null;default:''" json:"os"`          // 解析后的操作系统
	DeviceType  string    `gorm:"size:24;not null;default:''" json:"device_type"` // desktop / mobile / tablet / bot / unknown
	Fingerprint string    `gorm:"size:64;not null;default:'';index:idx_login_records_fp" json:"-"`
	IP          string    `gorm:"size:45;not null;default:''" json:"ip"`
	Region      string    `gorm:"size:64;not null;default:''" json:"region"`
	RiskLevel   string    `gorm:"size:16;not null;default:normal;index" json:"risk_level"`
	Reasons     string    `gorm:"type:text" json:"reasons"`    // JSON 字符串数组
	UserAgent   string    `gorm:"type:text" json:"user_agent"` // 仅本人可见，前端截断展示
	CreatedAt   time.Time `gorm:"index:idx_login_records_user_time,priority:2" json:"created_at"`
}

func (LoginRecord) TableName() string { return "login_records" }

// Models 返回本域需要迁移的模型，由 init 注册到根包统一迁移。
func Models() []interface{} {
	return []interface{}{&LoginRecord{}}
}

func init() {
	models.RegisterDomainModels(Models)
}
