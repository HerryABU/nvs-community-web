package reversesec

import (
	"net/http"
	"strings"
)

// sanitizeUpgradeResponse 清理 101 Switching Protocols 响应。
//
// 对应 Caddy CVE-2026-55458 的同类缺陷：代理处理协议升级响应时若整体跳过逐跳头
// 剥离，恶意或被攻陷的上游即可在 101 响应里注入 Alt-Svc / Keep-Alive /
// Proxy-Authenticate，以及经 Connection 点名的任意头（如 Set-Cookie）。在
// HTTP/2/3 的扩展 CONNECT 场景里上游 101 会被转换成 200 写回，浏览器会把这些头
// 当作对目标站点的响应处理，造成 Alt-Svc 连接劫持、代理认证钓鱼或 Cookie 注入。
//
// 与常规响应不同，101 必须保留 Upgrade 与规范的 Connection: Upgrade 才能完成
// 切换，因此采取「先保存 → 全量剥离 → 再恢复」的顺序，而不是整体放行。
func sanitizeUpgradeResponse(h http.Header) {
	if h == nil {
		return
	}

	// 1) 保存上游声明的 Upgrade（可能是任意协议，不只有 websocket）。
	upgrade := h.Get("Upgrade")

	// 2) 收集 Connection 点名的头，再连同 RFC 逐跳头一起剥离。
	//    先收集后删除，避免边遍历边改导致遗漏。
	var named []string
	for _, v := range h.Values("Connection") {
		for _, token := range strings.Split(v, ",") {
			if t := strings.TrimSpace(token); t != "" {
				named = append(named, t)
			}
		}
	}
	for _, k := range hopByHopHeaders {
		h.Del(k)
	}
	for _, k := range named {
		h.Del(k)
	}

	// Alt-Svc 是 Caddy CVE-2026-55458 点名的连接劫持载体：101 升级响应里
	// 它对切换本身毫无用处，却能在 HTTP/2/3 扩展 CONNECT 场景里改写客户端
	// 后续连接的目标。此处单独剥离（常规响应不动，避免破坏正常的 h3 协商）。
	h.Del("Alt-Svc")

	// 3) 恢复升级必需头。若上游未声明 Upgrade，说明并非真正的协议切换，
	//    保持剥离后的干净状态即可，不凭空制造升级响应。
	if upgrade != "" {
		h.Set("Upgrade", upgrade)
		h.Set("Connection", "Upgrade")
	}
}
