// Package version 集中管理 NVS 版本号，供 handlers / main / 前端统一引用。
//
// 唯一版本源：同目录 VERSION 文件（纯文本 x.y.z，编译期由 go:embed 内嵌）。
// 改版本只需改 VERSION 并运行 `bash scripts/check-version.sh --set x.y.z`
// 同步 npm 元数据与 README 徽章；后端与前端编译时都直接读这一个文件，
// 无需手工修改 Go 源码或传 -ldflags。
package version

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var rawVersion string

// AppVersion 当前版本号（不带 v 前缀，展示时自行拼接）。
var AppVersion = strings.TrimSpace(rawVersion)
