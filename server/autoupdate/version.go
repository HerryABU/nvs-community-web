package autoupdate

import (
	"fmt"
	"runtime"
	"strconv"
	"strings"
)

// CompareVersion 比较两个语义化版本号（允许 v 前缀与预发布后缀）。
// 返回 1 表示 a > b，-1 表示 a < b，0 表示相等；无法解析时退化为字符串比较。
func CompareVersion(a, b string) int {
	pa, ma := parseVersion(a)
	pb, mb := parseVersion(b)
	if !ma || !mb {
		return strings.Compare(strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v"))
	}
	for i := 0; i < 3; i++ {
		va, vb := pa.num[i], pb.num[i]
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	// 预发布版本（如 5.2.0-rc1）低于正式版 5.2.0
	switch {
	case pa.pre == "" && pb.pre != "":
		return 1
	case pa.pre != "" && pb.pre == "":
		return -1
	default:
		return strings.Compare(pa.pre, pb.pre)
	}
}

type parsedVersion struct {
	num [3]int
	pre string
}

func parseVersion(raw string) (parsedVersion, bool) {
	var out parsedVersion
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "v"))
	if i := strings.IndexAny(s, "-+"); i >= 0 {
		out.pre = s[i+1:]
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i := 0; i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return out, false
		}
		out.num[i] = n
	}
	return out, true
}

// NormalizeVersion 去掉 v 前缀，便于与 version.AppVersion 对齐。
func NormalizeVersion(tag string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tag), "v"))
}

// AssetSuffix 返回与当前编译平台对应的 Release 资产后缀，与 .github/workflows/release.yml 一致。
func AssetSuffix() string {
	arch := runtime.GOARCH
	if runtime.GOOS == "linux" && arch == "arm" {
		arch = "armv7"
	}
	return fmt.Sprintf("%s-%s", runtime.GOOS, arch)
}

// BinaryName 当前平台的二进制文件名（与 Release 压缩包内一致）。
func BinaryName() string {
	if runtime.GOOS == "windows" {
		return "nvs-server.exe"
	}
	return "nvs-server"
}

// ArchiveExt 当前平台的压缩包扩展名。
func ArchiveExt() string {
	if runtime.GOOS == "windows" {
		return ".zip"
	}
	return ".tar.gz"
}
