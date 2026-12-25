package loginsecurity

import (
	"regexp"
	"strings"
)

// Environment 描述一次登录所处的客户端环境。
type Environment struct {
	Browser     string
	OS          string
	DeviceType  string
	Fingerprint string
	IP          string
	Region      string
	UserAgent   string
}

// EnvKey 是「浏览器 + 操作系统」的组合键，用于识别不同浏览器/系统登录。
func (e Environment) EnvKey() string {
	return e.Browser + " / " + e.OS
}

var (
	reWindowsNT = regexp.MustCompile(`Windows NT (\d+\.\d+)`)
	reAndroid   = regexp.MustCompile(`Android (\d+(?:\.\d+)?)`)
	reIOSVer    = regexp.MustCompile(`(?:iPhone OS|CPU OS) (\d+[._]\d+)`)
	reHarmony   = regexp.MustCompile(`HarmonyOS(?:[ /](\d+(?:\.\d+)?))?`)
	reChromeVer = regexp.MustCompile(`Chrome/(\d+)`)
	reEdgVer    = regexp.MustCompile(`Edg/(\d+)`)
	reFFVer     = regexp.MustCompile(`Firefox/(\d+)`)
	reSafariVer = regexp.MustCompile(`Version/(\d+)`)
	reMicroMsg  = regexp.MustCompile(`MicroMessenger/(\d+(?:\.\d+){1,2})`)
)

// ParseUA 从 User-Agent 解析浏览器、操作系统与设备类型（纯函数，不依赖第三方库）。
// 顺序很重要：微信/QQ/Edge/Opera 等特征串里都含 Chrome/Safari，必须先匹配具体客户端。
func ParseUA(ua string) (browser, osName, deviceType string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "未知客户端", "未知系统", "unknown"
	}
	lower := strings.ToLower(ua)

	// 1) 操作系统
	switch {
	case reHarmony.MatchString(ua):
		v := reHarmony.FindStringSubmatch(ua)[1]
		osName = "HarmonyOS"
		if v != "" {
			osName += " " + v
		}
	case strings.Contains(lower, "ipad"):
		osName = "iPadOS"
	case strings.Contains(lower, "android") && !strings.Contains(lower, "mobile"):
		osName = "Android 平板"
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipod") || strings.Contains(lower, "cpu os"):
		osName = "iOS"
		if m := reIOSVer.FindStringSubmatch(ua); len(m) > 1 {
			osName += " " + strings.ReplaceAll(m[1], "_", ".")
		}
	case strings.Contains(lower, "android"):
		osName = "Android"
		if m := reAndroid.FindStringSubmatch(ua); len(m) > 1 {
			osName += " " + m[1]
		}
	case strings.Contains(lower, "windows nt"):
		osName = "Windows"
		if m := reWindowsNT.FindStringSubmatch(ua); len(m) > 1 {
			switch m[1] {
			case "10.0":
				osName += " 10/11"
			case "6.3":
				osName += " 8.1"
			case "6.2":
				osName += " 8"
			case "6.1":
				osName += " 7"
			default:
				osName += " " + m[1]
			}
		}
	case strings.Contains(lower, "mac os x") || strings.Contains(lower, "macintosh"):
		osName = "macOS"
	case strings.Contains(lower, "cros"):
		osName = "ChromeOS"
	case strings.Contains(lower, "linux"):
		osName = "Linux"
	default:
		osName = "其他系统"
	}

	// 2) 浏览器 / 客户端（细分优先于通用）
	switch {
	case strings.Contains(lower, "micromessenger"):
		browser = "微信内置浏览器"
		if m := reMicroMsg.FindStringSubmatch(ua); len(m) > 1 {
			browser += " " + m[1]
		}
	case strings.Contains(lower, "qqbrowser") || strings.Contains(lower, "mqqbrowser"):
		browser = "QQ 浏览器"
	case strings.Contains(lower, "ucbrowser") || strings.Contains(lower, "ucweb"):
		browser = "UC 浏览器"
	case strings.Contains(lower, "baiduboxapp") || strings.Contains(lower, "baidubrowser"):
		browser = "百度浏览器"
	case strings.Contains(lower, "weibo"):
		browser = "微博内置浏览器"
	case strings.Contains(lower, "alipayclient"):
		browser = "支付宝内置浏览器"
	case strings.Contains(lower, "dingtalk"):
		browser = "钉钉内置浏览器"
	case strings.Contains(lower, "edg/"):
		browser = "Microsoft Edge"
		if m := reEdgVer.FindStringSubmatch(ua); len(m) > 1 {
			browser += " " + m[1]
		}
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		browser = "Opera"
	case strings.Contains(lower, "firefox/") || strings.Contains(lower, "fxios"):
		browser = "Firefox"
		if m := reFFVer.FindStringSubmatch(ua); len(m) > 1 {
			browser += " " + m[1]
		}
	case strings.Contains(lower, "chrome/") || strings.Contains(lower, "crios"):
		browser = "Chrome"
		if m := reChromeVer.FindStringSubmatch(ua); len(m) > 1 {
			browser += " " + m[1]
		}
	case strings.Contains(lower, "safari/") && !strings.Contains(lower, "chrome"):
		browser = "Safari"
		if m := reSafariVer.FindStringSubmatch(ua); len(m) > 1 {
			browser += " " + m[1]
		}
	case strings.Contains(lower, "msie") || strings.Contains(lower, "trident/"):
		browser = "Internet Explorer"
	case strings.Contains(lower, "curl/"):
		browser = "curl"
	case strings.Contains(lower, "postmanruntime"):
		browser = "Postman"
	case strings.Contains(lower, "python-requests") || strings.Contains(lower, "python-urllib"):
		browser = "Python 客户端"
	case strings.Contains(lower, "headless") || strings.Contains(lower, "playwright") || strings.Contains(lower, "selenium"):
		browser = "自动化客户端"
	default:
		browser = "其他客户端"
	}

	// 3) 设备类型
	switch {
	case strings.Contains(lower, "bot") || strings.Contains(lower, "spider") || strings.Contains(lower, "crawler") ||
		strings.Contains(lower, "curl/") || strings.Contains(lower, "postmanruntime") || strings.Contains(lower, "headless"):
		deviceType = "bot"
	case strings.Contains(lower, "ipad") || strings.Contains(lower, "tablet") || (strings.Contains(lower, "android") && !strings.Contains(lower, "mobile")):
		deviceType = "tablet"
	case strings.Contains(lower, "iphone") || strings.Contains(lower, "ipod") || strings.Contains(lower, "mobile") ||
		strings.Contains(lower, "android") || strings.Contains(lower, "harmonyos"):
		deviceType = "mobile"
	case strings.Contains(lower, "windows") || strings.Contains(lower, "macintosh") || strings.Contains(lower, "mac os x") ||
		strings.Contains(lower, "linux") || strings.Contains(lower, "cros"):
		deviceType = "desktop"
	default:
		deviceType = "unknown"
	}
	return browser, osName, deviceType
}

// truncate 限制入库长度，避免畸形超长请求头写爆字段。
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
