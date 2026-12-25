package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestAuthCookiesHttpOnly 固化认证 Cookie 的安全属性：
// token 与 refresh_token 的设置与清除全部必须 HttpOnly + SameSite=Lax，杜绝 JS 读取凭据。
func TestAuthCookiesHttpOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cases := []struct {
		name    string
		set     func(*gin.Context)
		cookie  string
		maxAge  int
		wantMin int
	}{
		{"SetTokenCookie", func(c *gin.Context) { SetTokenCookie(c, "access-token-value") }, "token", 900, 1},
		{"ClearTokenCookie", func(c *gin.Context) { ClearTokenCookie(c) }, "token", -1, -1},
		{"SetRefreshCookie", func(c *gin.Context) { SetRefreshCookie(c, "refresh-token-value") }, "refresh_token", 720 * 3600, 1},
		{"ClearRefreshCookie", func(c *gin.Context) { ClearRefreshCookie(c) }, "refresh_token", -1, -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			tc.set(c)

			raw := w.Header().Values("Set-Cookie")
			if len(raw) != 1 {
				t.Fatalf("应只写 1 条 Set-Cookie，got %v", raw)
			}
			sc, err := http.ParseSetCookie(raw[0])
			if err != nil {
				t.Fatalf("Set-Cookie 解析失败: %v (%q)", err, raw[0])
			}
			if sc.Name != tc.cookie {
				t.Fatalf("cookie 名 = %q, want %q", sc.Name, tc.cookie)
			}
			if !sc.HttpOnly {
				t.Fatalf("%s 必须带 HttpOnly，实际 %q", tc.cookie, raw[0])
			}
			if sc.SameSite != http.SameSiteLaxMode {
				t.Fatalf("%s SameSite = %v, want Lax", tc.cookie, sc.SameSite)
			}
			if sc.Path != "/" {
				t.Fatalf("%s Path = %q, want /", tc.cookie, sc.Path)
			}
			if tc.wantMin > 0 && sc.MaxAge <= 0 {
				t.Fatalf("%s MaxAge 应大于 0，实际 %d", tc.cookie, sc.MaxAge)
			}
			if tc.wantMin < 0 && sc.MaxAge >= 0 {
				t.Fatalf("清除 %s 时 MaxAge 应为负数，实际 %d", tc.cookie, sc.MaxAge)
			}
			if !strings.Contains(raw[0], "HttpOnly") {
				t.Fatalf("Set-Cookie 头中缺少 HttpOnly 标记: %q", raw[0])
			}
		})
	}
}
