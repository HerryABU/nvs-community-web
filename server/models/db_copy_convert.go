package models

import (
	"encoding/json"
	"reflect"
	"strconv"
	"strings"

	"gorm.io/gorm"
)

// normalizeRowsForTarget 按目标库列类型把 map 扫描出的值转换为驱动可编码的类型。
//
// 背景：SQLite（glebarez/sqlite）把 bool 列读成 int64(0/1)，把 JSON 列读成字符串；
// PostgreSQL（pgx 二进制协议）严格要求 bool 列传 Go bool，MySQL/PG 的 JSON 列也拒绝非法串。
// 逐表读取一次目标列类型，按目标类型归一，避免「SQLite 能读、目标库写不进去」。
func normalizeRowsForTarget(dst *gorm.DB, table string, rows []map[string]interface{}) []map[string]interface{} {
	if len(rows) == 0 {
		return rows
	}
	colTypes := targetColumnTypes(dst, table)
	if len(colTypes) == 0 {
		return rows
	}
	for _, row := range rows {
		for col, v := range row {
			if v == nil {
				continue
			}
			ctype, ok := colTypes[strings.ToLower(col)]
			if !ok {
				continue
			}
			row[col] = coerceValueForColumn(v, ctype)
		}
	}
	return rows
}

func targetColumnTypes(dst *gorm.DB, table string) map[string]string {
	cts, err := dst.Migrator().ColumnTypes(table)
	if err != nil {
		return nil
	}
	out := make(map[string]string, len(cts))
	for _, ct := range cts {
		out[strings.ToLower(ct.Name())] = strings.ToUpper(ct.DatabaseTypeName())
	}
	return out
}

func coerceValueForColumn(v interface{}, ctype string) interface{} {
	switch {
	case isBoolColumn(ctype):
		return coerceBool(v)
	case isIntColumn(ctype):
		return coerceInt(v)
	case isFloatColumn(ctype):
		return coerceFloat(v)
	case isJSONColumn(ctype):
		return coerceJSON(v)
	}
	// 驱动无关的 []byte → string（SQLite/MySQL 常把 TEXT 读成 []byte）
	if b, ok := v.([]byte); ok && !isBinaryColumn(ctype) {
		return string(b)
	}
	return v
}

func isBoolColumn(t string) bool {
	return strings.Contains(t, "BOOL")
}

func isIntColumn(t string) bool {
	return strings.Contains(t, "INT") && !strings.Contains(t, "POINT")
}

func isFloatColumn(t string) bool {
	return strings.Contains(t, "FLOAT") || strings.Contains(t, "DOUBLE") || strings.Contains(t, "REAL") || strings.Contains(t, "DECIMAL") || strings.Contains(t, "NUMERIC")
}

func isJSONColumn(t string) bool {
	return strings.Contains(t, "JSON")
}

func isBinaryColumn(t string) bool {
	return strings.Contains(t, "BLOB") || strings.Contains(t, "BYTEA") || strings.Contains(t, "BINARY") || strings.Contains(t, "VARBINARY")
}

func coerceBool(v interface{}) interface{} {
	if b, ok := v.([]byte); ok {
		return coerceBool(string(b))
	}
	switch x := v.(type) {
	case string:
		return x == "1" || strings.EqualFold(x, "true") || strings.EqualFold(x, "t")
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return rv.Uint() != 0
	case reflect.Float32, reflect.Float64:
		return rv.Float() != 0
	}
	return v
}

func coerceInt(v interface{}) interface{} {
	if b, ok := v.([]byte); ok {
		return coerceInt(string(b))
	}
	switch x := v.(type) {
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n
		}
		return v
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		if rv.Bool() {
			return int64(1)
		}
		return int64(0)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return int64(rv.Float())
	}
	return v
}

func coerceFloat(v interface{}) interface{} {
	if b, ok := v.([]byte); ok {
		return coerceFloat(string(b))
	}
	switch x := v.(type) {
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(x), 64); err == nil {
			return f
		}
		return v
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(rv.Uint())
	case reflect.Bool:
		if rv.Bool() {
			return float64(1)
		}
		return float64(0)
	}
	return v
}

func coerceJSON(v interface{}) interface{} {
	switch x := v.(type) {
	case string:
		if strings.TrimSpace(x) == "" {
			return "[]"
		}
		return x
	case []byte:
		return coerceJSON(string(x))
	case map[string]interface{}, []interface{}:
		if b, err := json.Marshal(x); err == nil {
			return string(b)
		}
	}
	return v
}
