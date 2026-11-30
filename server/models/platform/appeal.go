package platform

import (
	"nvs-server/models"
	"time"
)

// Appeal 内容处置申诉。
//
// 与 Report（举报）的区别：举报是「别人发现违规内容」，申诉是「内容作者
// 对自己的处置结果有异议」。两者字段相近但语义不同，分开存便于分别统计
// 与设置权限，不污染举报数据。
//
// 典型来源：违禁词 mark 待审被确认、AI 审核自动隐藏、管理员封禁/软删后，
// 作者认为属于误判，提交理由请求复核。
type Appeal struct {
	ID uint `gorm:"primaryKey" json:"id"`

	AppellantID uint         `gorm:"not null;index" json:"appellant_id"`
	Appellant   *models.User `gorm:"foreignKey:AppellantID" json:"appellant,omitempty"`

	// 被处置的内容：类型 + ID，与 Report/BadWordFlag 口径一致
	TargetType string `gorm:"size:32;not null;index:idx_appeals_target,priority:1" json:"target_type"`
	TargetID   uint   `gorm:"not null;index:idx_appeals_target,priority:2" json:"target_id"`
	// 处置来源：badword / moderation / admin / recycle / ai_safety
	Source string `gorm:"size:32;default:'';index" json:"source"`
	// 处置原因快照（提交申诉时带上，便于管理员复核时看到当时为什么被拦）
	DecisionReason string `gorm:"type:text" json:"decision_reason"`

	// 申诉理由与佐证
	Reason string `gorm:"type:text;not null" json:"reason"`
	// 同一人对同一内容只能有一条 pending 申诉；驳回后是否允许再次申诉由后端判定
	Status string `gorm:"size:16;not null;default:'pending';index" json:"status"` // pending / accepted / rejected

	HandlerID  *uint      `json:"handler_id"`
	Verdict    string     `gorm:"type:text" json:"verdict"`
	ResolvedAt *time.Time `json:"resolved_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (Appeal) TableName() string { return "appeals" }

// HasPendingAppeal 同一用户对同一内容是否已有待处理申诉
func HasPendingAppeal(userID uint, targetType string, targetID uint) bool {
	var n int64
	models.DB.Model(&Appeal{}).
		Where("appellant_id = ? AND target_type = ? AND target_id = ? AND status = ?",
			userID, targetType, targetID, "pending").
		Count(&n)
	return n > 0
}
