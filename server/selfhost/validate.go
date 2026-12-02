package selfhost

import (
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nvs-server/config"
)

// ─── 规则 ───

func isAdmin(role string) bool { return role == "admin" || role == "super" }

func normalizeLang(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func ValidateRuntime(in *Runtime) error {
	in.Language = normalizeLang(in.Language)
	in.Version = strings.TrimSpace(in.Version)
	in.Label = strings.TrimSpace(in.Label)
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind != "compiled" && in.Kind != "interpreted" {
		return errors.New("运行时类型只能是 compiled 或 interpreted")
	}
	if !langRe.MatchString(in.Language) {
		return errors.New("语言标识不合法")
	}
	if !versionRe.MatchString(in.Version) {
		return errors.New("版本号不合法")
	}
	if len([]rune(in.InstallHint)) > 2000 {
		return errors.New("安装说明过长")
	}
	return nil
}

// IsCompiledLanguage 判断语言是否需要编译（可由运行时目录的 kind 覆盖）。
func IsCompiledLanguage(lang string) bool {
	switch normalizeLang(lang) {
	case "java", "go", "dotnet", "csharp", "rust", "c", "cpp", "kotlin", "swift":
		return true
	}
	return false
}

// SourceRequired 判断该项目是否必须提供源码。
func SourceRequired(lang string, waived bool) bool {
	if waived {
		return false
	}
	return IsCompiledLanguage(lang)
}

func ValidateSlug(s string) error {
	if !slugRe.MatchString(s) {
		return errors.New("项目标识只能使用小写字母、数字、连字符和下划线（2-64 位）")
	}
	return nil
}

// reservedProxyPrefixes 不能被代理路由占用：与 Gin 显式路由、静态资源或前端 SPA 根段冲突时，
// NoRoute 会被代理抢先命中，导致后台/API/前端页面被劫持。新增前端根段时也要同步这里。
var reservedProxyPrefixes = map[string]bool{
	"api": true, "uploads": true, "sandbox": true, "health": true, "assets": true, "hp": true,
	"admin": true, "author": true, "blog": true, "blogs": true, "bookshelf": true,
	"category": true, "comment-network": true, "docs": true, "forum": true, "forums": true,
	"frames": true, "htmls": true, "install": true, "login": true, "novel": true,
	"novels": true, "plaza": true, "register": true, "selfhost": true, "reports": true,
	"run": true, "settings": true, "setup": true, "thread": true, "wasm": true, "pay": true,
	"groups": true, "group": true, "about": true, "ai": true, "api-spider": true,
	"feed": true, "me": true, "messages": true, "my-keys": true, "police-console": true,
	"police": true, "reading": true, "topics": true, "user": true, "wallet": true,
	"membership": true, "collab": true, "live": true, "oc": true, "ai-write": true,
	"subculture": true, "federation": true, "shorts": true, "micro": true,
	"blog-theme": true, "discover": true, "note": true,
}

func ValidatePrefix(s string) error {
	if !prefixRe.MatchString(s) || strings.HasSuffix(s, "/") {
		return errors.New("代理前缀格式不合法（示例 /demo 或 /team/app）")
	}
	if strings.Contains(s, "//") || strings.Contains(s, "..") {
		return errors.New("代理前缀不能包含 // 或 ..")
	}
	first := strings.SplitN(strings.TrimPrefix(s, "/"), "/", 2)[0]
	if reservedProxyPrefixes[first] {
		return errors.New("该首段属于平台保留路径（API / 静态资源 / 前端页面），不能用作代理前缀")
	}
	return nil
}

// SafeRelPath 把客户端提供的相对路径收敛为 SelfHostDir 下的安全相对路径。
func SafeRelPath(userID, projectID uint, name, suffix string) (string, error) {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "." || name == ".." || name == "" || strings.ContainsAny(name, `/\:`) {
		return "", errors.New("文件名不合法")
	}
	rel := filepath.Join(strconv.FormatUint(uint64(userID), 10), strconv.FormatUint(uint64(projectID), 10), suffix+"-"+name)
	return filepath.ToSlash(rel), nil
}

func AbsStoredPath(rel string) (string, error) {
	if rel == "" {
		return "", errors.New("文件不存在")
	}
	clean := filepath.Clean(filepath.FromSlash(rel))
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", errors.New("文件路径不合法")
	}
	return filepath.Join(config.SelfHostDir, clean), nil
}

func ProjectDir(userID, projectID uint) (string, error) {
	dir := filepath.Join(config.SelfHostDir, strconv.FormatUint(uint64(userID), 10), strconv.FormatUint(uint64(projectID), 10))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	return dir, nil
}

func allowedExt(name, suffix string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	if suffix == "source" {
		return trustedExt[ext]
	}
	return binaryExt[ext]
}

func CheckSourceName(name string) error {
	if !allowedExt(name, "source") {
		return errors.New("源码包只支持 zip/tar/gz/tgz")
	}
	return nil
}

func CheckBinaryName(name string) error {
	if !allowedExt(name, "binary") {
		return errors.New("可执行文件后缀不在白名单（jar/war/exe/bin/app/dll/so/pyz/class/wasm）")
	}
	return nil
}

// ValidateUpstream 校验作者自带服务地址，拦掉明显指向本机的 SSRF 目标。
// 接受 :8080、:8080/root、http(s)://host:port/root；拒绝相对路径与协议头注入。
func ValidateUpstream(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("请填写服务地址")
	}
	if strings.HasPrefix(raw, "//") {
		return "", errors.New("服务地址不合法")
	}
	if !strings.Contains(raw, "://") {
		if strings.HasPrefix(raw, ":") {
			raw = "http://127.0.0.1" + raw
		} else {
			raw = "http://" + raw
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", errors.New("服务地址不合法")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("服务地址只支持 http/https")
	}
	host := u.Hostname()
	if host == "" || strings.EqualFold(host, "localhost") {
		return "", errors.New("服务地址不能指向本机 localhost")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			return "", errors.New("服务地址不能指向本机或链路本地地址")
		}
	}
	return u.String(), nil
}

// ─── 查询 ───

// IsReservedSPARoot 判断首段是否是平台保留路径（API / 静态资源 / 前端 SPA 根）。
// 供运行期二次判定使用：即使历史脏数据把保留字写进了代理路由表，
// 也不能让它劫持平台自己的页面与接口。
func IsReservedSPARoot(first string) bool {
	return reservedProxyPrefixes[strings.ToLower(strings.TrimSpace(first))]
}
