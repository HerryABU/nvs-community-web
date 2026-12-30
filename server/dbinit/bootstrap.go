package dbinit

import (
	"nvs-server/aisafety"
	"nvs-server/gate"
	"nvs-server/honeypot"
	"nvs-server/moderation"
	"nvs-server/oc"
	"nvs-server/police"
	"nvs-server/risk"
	"nvs-server/scriptmode"
	"nvs-server/selfhost"
	"nvs-server/sentiment/store"
	"nvs-server/supervise"

	"gorm.io/gorm"
)

// BootstrapModules 在数据库连接可用后执行「所有独立功能包的建表与内存钩子」。
//
// main 启动、建站向导安装、数据库迁移热切换后必须保证同一套初始化，
// 否则新装站点会出现 sentimentstore.DB == nil 等 panic（评论写入直接 500）。
func BootstrapModules(db *gorm.DB) error {
	if err := MigrateAll(db); err != nil {
		return err
	}
	if err := selfhost.Migrate(db); err != nil {
		return err
	}
	if err := selfhost.MigratePortMaps(db); err != nil {
		return err
	}
	if err := honeypot.Bootstrap(db); err != nil {
		return err
	}
	if err := gate.Migrate(db); err != nil {
		return err
	}
	if err := risk.Migrate(db); err != nil {
		return err
	}
	if err := police.Migrate(db); err != nil {
		return err
	}
	if err := moderation.Migrate(db); err != nil {
		return err
	}
	if err := aisafety.Migrate(db); err != nil {
		return err
	}
	if err := supervise.Migrate(db); err != nil {
		return err
	}
	store.SetDB(db)
	if err := store.Migrate(db); err != nil {
		return err
	}
	moderation.Init()
	oc.ReloadCustomEmotes()
	scriptmode.RegisterCustomEmotes(oc.CustomEmoteMap())
	return nil
}
