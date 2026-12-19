package reversesec

import (
	"net/http"
	"testing"
)

// TestSanitizeUpgradeResponseStripsInjectedHeaders 101 响应中恶意上游注入的逐跳头、
// Connection 点名头与 Alt-Svc 必须被剥离（Caddy CVE-2026-55458 同类）。
// Set-Cookie 是端到端头且有合法用途（升级时建会话），代理层不剥离。
func TestSanitizeUpgradeResponseStripsInjectedHeaders(t *testing.T) {
	h := http.Header{
		"Upgrade":            []string{"websocket"},
		"Connection":         []string{"Upgrade, X-Injected"},
		"Alt-Svc":            []string{"h3=\":443\"; ma=86400"},
		"Keep-Alive":         []string{"timeout=5"},
		"Proxy-Authenticate": []string{"Basic realm=evil"},
		"X-Injected":         []string{"session=attacker"},
	}
	sanitizeUpgradeResponse(h)

	for _, k := range []string{"Alt-Svc", "Keep-Alive", "Proxy-Authenticate", "X-Injected"} {
		if got := h.Get(k); got != "" {
			t.Errorf("%s 未被剥离: %q", k, got)
		}
	}
	if got := h.Get("Upgrade"); got != "websocket" {
		t.Errorf("Upgrade 应保留为 websocket, 得到 %q", got)
	}
	if got := h.Get("Connection"); got != "Upgrade" {
		t.Errorf("Connection 应规范为 Upgrade, 得到 %q", got)
	}
}

// TestSanitizeUpgradeResponsePreservesWebSocket 正常 WebSocket 升级头必须完整保留，
// 不得被降级成 502（上一轮放行的原始动机）。
func TestSanitizeUpgradeResponsePreservesWebSocket(t *testing.T) {
	h := http.Header{
		"Upgrade":    []string{"websocket"},
		"Connection": []string{"Upgrade"},
	}
	sanitizeUpgradeResponse(h)
	if got := h.Get("Upgrade"); got != "websocket" {
		t.Errorf("Upgrade 丢失: %q", got)
	}
	if got := h.Get("Connection"); got != "Upgrade" {
		t.Errorf("Connection 丢失: %q", got)
	}
}

// TestSanitizeUpgradeResponseNoUpgrade 上游未声明 Upgrade 时不得凭空制造升级响应。
func TestSanitizeUpgradeResponseNoUpgrade(t *testing.T) {
	h := http.Header{
		"Connection": []string{"Keep-Alive"},
		"Keep-Alive": []string{"timeout=5"},
	}
	sanitizeUpgradeResponse(h)
	if got := h.Get("Upgrade"); got != "" {
		t.Errorf("无 Upgrade 时应保持为空, 得到 %q", got)
	}
	if got := h.Get("Connection"); got != "" {
		t.Errorf("无 Upgrade 时 Connection 应为空, 得到 %q", got)
	}
}

// TestSanitizeResponse_101 通过统一入口验证 101 分支走的是剥离而非放行。
func TestSanitizeResponse_101(t *testing.T) {
	resp := &http.Response{
		StatusCode: http.StatusSwitchingProtocols,
		Header: http.Header{
			"Upgrade":    []string{"websocket"},
			"Connection": []string{"Upgrade, Alt-Svc"},
			"Alt-Svc":    []string{"h3=\":443\""},
		},
	}
	SanitizeResponse(resp)
	if got := resp.Header.Get("Alt-Svc"); got != "" {
		t.Errorf("Alt-Svc 未被剥离: %q", got)
	}
	if got := resp.Header.Get("Upgrade"); got != "websocket" {
		t.Errorf("Upgrade 丢失: %q", got)
	}
}
