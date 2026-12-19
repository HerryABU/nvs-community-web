package siteops

import (
	"nvs-server/models"
	"time"
)

// ─────────────────────────────────────────────────────────────
// 狂暴模式配置（F19：评论区实时更新 / SSE 弹幕）
// 单行表（固定 ID=1）：管理员开关 + 带宽控制参数。
// 默认关闭——未保存过配置时 GetRageConfig 返回全默认值，SSE 端点拒绝连接（403）。
// ─────────────────────────────────────────────────────────────

// RageConfig 狂暴模式配置（单行，ID 固定为 1）
type RageConfig struct {
	ID               uint `gorm:"primaryKey" json:"id"`
	Enabled          bool `gorm:"default:false" json:"enabled"`        // 总开关（默认关闭，SSE 基线）
	BatchIntervalSec int  `gorm:"default:3" json:"batch_interval_sec"` // 批量 flush 周期（秒，1-60）
	BatchSize        int  `gorm:"default:20" json:"batch_size"`        // pending 累积立即 flush 阈值（1-100）
	MaxConns         int  `gorm:"default:2000" json:"max_conns"`       // 全局 SSE 连接数上限（100-10000）

	// 按需开启的额外传输协议（总开关 Enabled 仍控制 SSE 基线；以下为可选叠加层）。
	// 全部默认关闭——狂暴模式的核心仍是 SSE，其余协议仅在站长显式开启时拉起独立端口。
	WsEnabled   bool `gorm:"default:false" json:"ws_enabled"`   // WebSocket 长连接订阅（复用 Hub.Client）
	MqttEnabled bool `gorm:"default:false" json:"mqtt_enabled"` // 内嵌 MQTT Broker（独立端口）
	// 🔒 默认绑回环地址：MQTT/gRPC 均无认证，显式 0.0.0.0 才暴露全网（站长自行承担）。
	MqttBind    string `gorm:"size:64;default:'127.0.0.1'" json:"mqtt_bind"`
	MqttPort    int    `gorm:"default:1883" json:"mqtt_port"`
	GrpcEnabled bool   `gorm:"default:false" json:"grpc_enabled"` // 内嵌 gRPC 服务端（HTTP/2 流式）
	GrpcBind    string `gorm:"size:64;default:'127.0.0.1'" json:"grpc_bind"`
	GrpcPort    int    `gorm:"default:50051" json:"grpc_port"`

	UpdatedAt time.Time `json:"updated_at"`
}

func (RageConfig) TableName() string { return "rage_configs" }

// 狂暴模式默认值（与 gorm tag / 文档保持一致，读取时兜底）
const (
	rageDefaultBatchIntervalSec = 3
	rageDefaultBatchSize        = 20
	rageDefaultMaxConns         = 2000
	rageDefaultMqttBind         = "127.0.0.1"
	rageDefaultMqttPort         = 1883
	rageDefaultGrpcBind         = "127.0.0.1"
	rageDefaultGrpcPort         = 50051
)

// GetRageConfig 读取狂暴模式配置。
// 无记录（从未保存过）返回默认值：Enabled=false + 保守带宽参数。
// 另兜底纠正历史脏数据（0/负值），避免批量周期为 0 导致忙循环或连接上限失效。
func GetRageConfig() RageConfig {
	cfg := RageConfig{
		Enabled:          false,
		BatchIntervalSec: rageDefaultBatchIntervalSec,
		BatchSize:        rageDefaultBatchSize,
		MaxConns:         rageDefaultMaxConns,
		MqttBind:         rageDefaultMqttBind,
		MqttPort:         rageDefaultMqttPort,
		GrpcBind:         rageDefaultGrpcBind,
		GrpcPort:         rageDefaultGrpcPort,
	}
	if models.DB == nil {
		return cfg
	}
	var row RageConfig
	if err := models.DB.First(&row, 1).Error; err != nil {
		return cfg
	}
	// Enabled 零值即 false（未保存过 = 关闭），无需纠正
	if row.BatchIntervalSec <= 0 {
		row.BatchIntervalSec = rageDefaultBatchIntervalSec
	}
	if row.BatchSize <= 0 {
		row.BatchSize = rageDefaultBatchSize
	}
	if row.MaxConns <= 0 {
		row.MaxConns = rageDefaultMaxConns
	}
	if row.MqttBind == "" {
		row.MqttBind = rageDefaultMqttBind
	}
	if row.MqttPort <= 0 {
		row.MqttPort = rageDefaultMqttPort
	}
	if row.GrpcBind == "" {
		row.GrpcBind = rageDefaultGrpcBind
	}
	if row.GrpcPort <= 0 {
		row.GrpcPort = rageDefaultGrpcPort
	}
	return row
}

// UpdateRageConfig 保存狂暴模式配置（单行 upsert）。
// 🔒 GORM 零值坑：结构体 Updates 会跳过零值字段，Enabled=false 永远写不进库，
// 因此必须用 map 精确写列。行不存在时创建（ID 固定 1）。
func UpdateRageConfig(cfg RageConfig) error {
	if models.DB == nil {
		return nil
	}
	// bind 字段空串兜底默认（避免把 DB 默认值覆盖成空）
	mqttBind := cfg.MqttBind
	if mqttBind == "" {
		mqttBind = rageDefaultMqttBind
	}
	grpcBind := cfg.GrpcBind
	if grpcBind == "" {
		grpcBind = rageDefaultGrpcBind
	}
	var existing RageConfig
	if err := models.DB.First(&existing, 1).Error; err != nil {
		cfg.ID = 1
		cfg.MqttBind = mqttBind
		cfg.GrpcBind = grpcBind
		cfg.UpdatedAt = time.Now()
		return models.DB.Create(&cfg).Error
	}
	return models.DB.Model(&RageConfig{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"enabled":            cfg.Enabled,
		"batch_interval_sec": cfg.BatchIntervalSec,
		"batch_size":         cfg.BatchSize,
		"max_conns":          cfg.MaxConns,
		"ws_enabled":         cfg.WsEnabled,
		"mqtt_enabled":       cfg.MqttEnabled,
		"mqtt_bind":          mqttBind,
		"mqtt_port":          cfg.MqttPort,
		"grpc_enabled":       cfg.GrpcEnabled,
		"grpc_bind":          grpcBind,
		"grpc_port":          cfg.GrpcPort,
		"updated_at":         time.Now(),
	}).Error
}
