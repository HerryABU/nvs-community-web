package reversesec

import (
	"net/http"
	"testing"
)

func TestSanitizeResponseFramingHeaders(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Set("Content-Type", "text/html")
	resp.Header.Add("Content-Length", "5")
	resp.Header.Add("Content-Length", "99")
	resp.Header.Set("Connection", "keep-alive, X-Internal")
	resp.Header.Set("X-Internal", "secret")
	resp.Header.Set("Transfer-Encoding", "chunked")
	resp.Header.Set("Keep-Alive", "timeout=5")

	SanitizeResponse(resp)

	if _, ok := resp.Header["Content-Length"]; ok {
		t.Errorf("conflicting Content-Length must be removed: %v", resp.Header.Values("Content-Length"))
	}
	for _, k := range []string{"Connection", "Transfer-Encoding", "Keep-Alive", "X-Internal"} {
		if resp.Header.Get(k) != "" {
			t.Errorf("%s must be removed", k)
		}
	}
	if resp.Header.Get("Content-Type") != "text/html" {
		t.Error("end-to-end header must survive")
	}
}

func TestSanitizeResponseSingleContentLength(t *testing.T) {
	resp := &http.Response{Header: http.Header{}}
	resp.Header.Set("Content-Length", "42")
	SanitizeResponse(resp)
	if got := resp.Header.Get("Content-Length"); got != "42" {
		t.Errorf("valid Content-Length changed to %q", got)
	}

	resp.Header.Set("Content-Length", "fourty-two")
	SanitizeResponse(resp)
	if _, ok := resp.Header["Content-Length"]; ok {
		t.Error("non-decimal Content-Length must be removed")
	}
}

func TestSanitizeResponseNil(t *testing.T) {
	SanitizeResponse(nil)
}

func TestSanitizeResponseKeepsUpgradeHeaders(t *testing.T) {
	// 101 协议切换必须保留 Connection/Upgrade，否则 WebSocket 被降级成 502。
	resp := &http.Response{StatusCode: http.StatusSwitchingProtocols, Header: http.Header{}}
	resp.Header.Set("Connection", "Upgrade")
	resp.Header.Set("Upgrade", "websocket")
	SanitizeResponse(resp)
	if resp.Header.Get("Connection") != "Upgrade" || resp.Header.Get("Upgrade") != "websocket" {
		t.Errorf("101 响应头被误删: %v", resp.Header)
	}
}
