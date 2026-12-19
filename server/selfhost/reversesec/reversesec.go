// Package reversesec 提供反向代理链上的协议层纵深防御。
//
// 三条 2026 年 Go 反代 CVE 的根因都在「代理把上游输入原样透传给下游」：
//   - CVE-2026-78660：HTTP/2 transport 把上游畸形 framing 头（多重
//     Content-Length、Connection、Transfer-Encoding）透传给 HTTP/1 客户端 → 响应走私。
//   - CVE-2026-97047：恶意后端返回海量 trailer，HTTP/2 server 去重 O(N²) → CPU 耗尽。
//   - CVE-2026-39825：query 参数超过 urlmaxqueryparams 后 ParseQuery 失败，
//     Rewrite/Director 看不到但 ReverseProxy 仍原样转发 → 参数走私绕过。
//
// 官方升级（Go ≥1.26.12 / x/net ≥0.64.0）是根治；本包在升级之外加一层
// 「不信任上游输入」的显式清理，即便将来 Go 版本回退或配置漏改，也不会把
// 畸形头/隐藏参数放行。与 GatewayHub internal/reversesec 保持同源，便于同步。
package reversesec
