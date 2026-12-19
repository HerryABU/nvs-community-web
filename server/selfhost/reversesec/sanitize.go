package reversesec

import (
	"net/http"
	"strconv"
	"strings"
)

// hopByHopHeaders 是 RFC 7230 规定的逐跳头，代理不得转发。
// 其中 Connection / Transfer-Encoding / Keep-Alive 正是响应走私的关键载体。
var hopByHopHeaders = []string{
	"Connection",
	"Proxy-Connection",
	"Keep-Alive",
	"Proxy-Authenticate",
	"Proxy-Authorization",
	"Te",
	"Trailer",
	"Transfer-Encoding",
	"Upgrade",
}

// SanitizeResponse 在代理把上游响应交给客户端之前清理协议层输入。
// 应在 ModifyResponse 的开头调用（改写逻辑随后会重设正确的 Content-Length）。
func SanitizeResponse(resp *http.Response) {
	if resp == nil {
		return
	}
	// 101 是协议切换响应：Connection/Upgrade 是完成切换必需的逐跳头，
	// 且该响应不携带 body、没有走私载体，官方修复也已在 transport 层生效。
	// 这里必须放行，否则 WebSocket 升级会被降级成 502。
	if resp.StatusCode == http.StatusSwitchingProtocols {
		return
	}
	h := resp.Header
	if h == nil {
		return
	}

	// Connection 里逐项列出的头也属于逐跳头，先收集再删，避免边遍历边改。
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

	// Content-Length：只接受「单一、纯十进制」的取值。
	// 多重/冲突/非数字取值是 HTTP/1 与 HTTP/2 对响应边界判定分歧的根源。
	cls := h.Values("Content-Length")
	if len(cls) != 1 || !isDecimal(cls[0]) {
		h.Del("Content-Length")
	} else {
		h.Set("Content-Length", cls[0])
	}

	// 截断海量 trailer：把 CVE-2026-97047 的 O(N²) 规模钉死在常数级。
	clampTrailers(resp)
}

func isDecimal(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	_, err := strconv.ParseUint(s, 10, 64)
	return err == nil
}
