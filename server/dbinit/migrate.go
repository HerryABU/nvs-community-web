// Package dbinit 统一执行 NVS 全量建表。
//
// 除 models 域子包（由 models.AutoMigrateAll 聚合）外，还有若干独立功能包因避免
// 「models 反向 import 功能包」而未纳入主迁移。main、建站向导、数据库在线迁移必须
// 共用同一入口，否则新库会缺少这些表，导致跨库复制中途报「no such table」。
package dbinit

import (
	"nvs-server/chaptervcs"
	"nvs-server/collab"
	"nvs-server/groups"
	"nvs-server/models"
	"nvs-server/oc"
	"nvs-server/prompttpl"

	"gorm.io/gorm"
)

// MigrateAll 在目标库上建立所有业务表（幂等）。
func MigrateAll(db *gorm.DB) error {
	if err := models.AutoMigrateAll(db); err != nil {
		return err
	}
	standalone := []func(*gorm.DB) error{
		groups.Migrate,
		prompttpl.Migrate,
		collab.Migrate,
		chaptervcs.Migrate,
		oc.Migrate,
		oc.MigrateEmote,
	}
	for _, fn := range standalone {
		if err := fn(db); err != nil {
			return err
		}
	}
	return nil
}
