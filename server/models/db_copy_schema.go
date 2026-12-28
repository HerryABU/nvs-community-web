package models

import (
	"fmt"
	"strings"

	"gorm.io/gorm"
)

// ensureTargetTable 目标库缺少源表时按源列类型创建宽类型兼容表。
//
// 历史库里可能存在「模型已删/改名但表与数据仍在」的表（如 honeypot_settings）。
// AutoMigrateAll 不会建这些表，若直接 INSERT 会报 1146 / 42P01 / no such table。
// 与其逐表补建表代码，不如在迁移阶段按源表列自动兜底，保证数据不丢。
func ensureTargetTable(dst, src *gorm.DB, table string) error {
	if dst.Migrator().HasTable(table) {
		return nil
	}
	cols, err := src.Migrator().ColumnTypes(table)
	if err != nil {
		return err
	}
	driver := dst.Dialector.Name()
	quote := func(name string) string {
		if driver == "mysql" {
			return "`" + strings.ReplaceAll(name, "`", "``") + "`"
		}
		return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
	}
	defs := make([]string, 0, len(cols))
	for _, c := range cols {
		defs = append(defs, quote(c.Name())+" "+mapGenericSQLType(c.DatabaseTypeName(), driver))
	}
	if len(defs) == 0 {
		return fmt.Errorf("源表 %s 无有效列", table)
	}
	stmt := fmt.Sprintf("CREATE TABLE %s (%s)", quote(table), strings.Join(defs, ", "))
	return dst.Exec(stmt).Error
}

// WidenMySQLTextColumns 把 MySQL 目标库中的 TEXT 列统一扩为 LONGTEXT。
//
// MySQL 的 TEXT 上限仅 64KB，而 SQLite 不限长度；实际库里 novel_indexes.data 等
// JSON/索引副本单行可达 100KB+，迁移时会报 Error 1406 (Data too long)。
// LONGTEXT 是 MySQL 专用类型，其它驱动直接跳过。
func WidenMySQLTextColumns(db *gorm.DB) error {
	if db.Dialector.Name() != "mysql" {
		return nil
	}
	tables, err := db.Migrator().GetTables()
	if err != nil {
		return err
	}
	for _, table := range tables {
		cols, err := db.Migrator().ColumnTypes(table)
		if err != nil {
			continue
		}
		for _, c := range cols {
			t := strings.ToLower(c.DatabaseTypeName())
			if t != "text" {
				continue
			}
			stmt := fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` LONGTEXT",
				strings.ReplaceAll(table, "`", "``"), strings.ReplaceAll(c.Name(), "`", "``"))
			if err := db.Exec(stmt).Error; err != nil {
				return fmt.Errorf("扩宽列 %s.%s 失败: %w", table, c.Name(), err)
			}
		}
	}
	return nil
}

// mapGenericSQLType 把源列类型映射为目标库的宽类型（宁宽勿窄，避免长度截断）。
func mapGenericSQLType(raw, driver string) string {
	t := strings.ToLower(raw)
	switch {
	case strings.Contains(t, "bool"):
		switch driver {
		case "postgres":
			return "BOOLEAN"
		case "mysql":
			return "TINYINT(1)"
		default:
			return "NUMERIC"
		}
	case strings.Contains(t, "int"):
		return "BIGINT"
	case strings.Contains(t, "real"), strings.Contains(t, "floa"), strings.Contains(t, "doub"),
		strings.Contains(t, "deci"), strings.Contains(t, "nume"):
		if driver == "postgres" {
			return "DOUBLE PRECISION"
		}
		return "DOUBLE"
	case strings.Contains(t, "blob"), strings.Contains(t, "bytea"), strings.Contains(t, "binary"):
		switch driver {
		case "postgres":
			return "BYTEA"
		case "mysql":
			return "LONGBLOB"
		default:
			return "BLOB"
		}
	case strings.Contains(t, "date"), strings.Contains(t, "time"):
		if driver == "postgres" {
			return "TIMESTAMP"
		}
		return "DATETIME"
	default:
		return "TEXT"
	}
}
