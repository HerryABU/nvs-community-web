package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestBSONGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cases := []struct {
		name        string
		contentType string
		wantStatus  int
	}{
		{"bson 被拒", "application/bson", http.StatusUnsupportedMediaType},
		{"bson 带参数被拒", "application/bson; charset=utf-8", http.StatusUnsupportedMediaType},
		{"bson 大写被拒", "Application/BSON", http.StatusUnsupportedMediaType},
		{"json 放行", "application/json", http.StatusOK},
		{"无 Content-Type 放行", "", http.StatusOK},
		{"form 放行", "application/x-www-form-urlencoded", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gin.New()
			r.Use(BSONGuard())
			r.POST("/t", func(c *gin.Context) { c.Status(http.StatusOK) })

			req := httptest.NewRequest(http.MethodPost, "/t", nil)
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tc.wantStatus {
				t.Errorf("%q: 期望 %d, 得到 %d", tc.contentType, tc.wantStatus, w.Code)
			}
		})
	}
}
