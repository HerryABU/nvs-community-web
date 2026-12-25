package loginsecurity

import "testing"

func TestParseUA(t *testing.T) {
	cases := []struct {
		name       string
		ua         string
		browser    string
		os         string
		deviceType string
	}{
		{
			name:    "Edge on Windows 11",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36 Edg/131.0.2903.99",
			browser: "Microsoft Edge 131", os: "Windows 10/11", deviceType: "desktop",
		},
		{
			name:    "Chrome on macOS",
			ua:      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
			browser: "Chrome 131", os: "macOS", deviceType: "desktop",
		},
		{
			name:    "Safari on iPhone",
			ua:      "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1",
			browser: "Safari 17", os: "iOS 17.5", deviceType: "mobile",
		},
		{
			name:    "WeChat on Android",
			ua:      "Mozilla/5.0 (Linux; Android 14; Pixel 8 Build/UQ1A) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36 MicroMessenger/8.0.49",
			browser: "微信内置浏览器 8.0.49", os: "Android 14", deviceType: "mobile",
		},
		{
			name:    "Firefox on Linux",
			ua:      "Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0",
			browser: "Firefox 132", os: "Linux", deviceType: "desktop",
		},
		{
			name:    "iPad",
			ua:      "Mozilla/5.0 (iPad; CPU OS 17_5 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Mobile/15E148 Safari/604.1",
			browser: "Safari 17", os: "iPadOS", deviceType: "tablet",
		},
		{
			name: "empty",
			ua:   "", browser: "未知客户端", os: "未知系统", deviceType: "unknown",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, o, d := ParseUA(tc.ua)
			if b != tc.browser || o != tc.os || d != tc.deviceType {
				t.Fatalf("ParseUA = (%q, %q, %q), want (%q, %q, %q)", b, o, d, tc.browser, tc.os, tc.deviceType)
			}
		})
	}
}
