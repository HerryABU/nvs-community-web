package proxycore

// Route 是 gatewayhub 的路径级路由结构在 NVS 侧的等价体。
// Prefix **不带前导斜杠**（与 GWh 完全一致，如 "java-order" 或 "team/app"）；
// NVS 数据库里存的是 "/java-order"，由 server/selfhost 适配层负责转换。
type Route struct {
	ID      uint
	Prefix  string
	Target  string
	Timeout int
	Status  string
	// CookieHat 非空时启用 GWh 同款 cookie 帽子：请求侧脱帽 + 响应侧加帽 + Path 收紧。
	// 为空时保持普通代理行为（只收紧 Path、不改名），避免后端读不到自己下的 cookie。
	CookieHat     string
	DropForeign   bool
	TLSSkipVerify bool   // 网关→后端自签 HTTPS 时跳过证书校验（默认严格）
	SDKOriginAuth bool   // 第三方 OAuth 回调回原站域名（开放平台白名单）
	WXAppid       string // 微信登录官方 appid（分层欺骗）
	// 以下为 GWh models.Route 同款调参（v1.7.x 同步）。
	OAuthRedirectMap string // JSON {旧域名:新域名}，通用 OAuth 回调域名修正
	Passthrough      bool   // 完全零改写零注入（反爬严格站点）
	ResponseStrip    string // JSON {"headers":[],"cookies":[]}，按名删响应头/按前缀删 Set-Cookie
	IframeBridge     string // JSON {origin,host,timeout,mode}，官方域名 iframe 透传
	Visibility       string // public/login/admin，外人可见性（gate 包判定）
	// AllowLoopback 仅供本机测试后端使用；生产路由绝不能开启。
	AllowLoopback bool
}

// StatusActive 与 GWh 的 models.StatusActive 语义一致。
const StatusActive = "active"
