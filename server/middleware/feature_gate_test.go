package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"nvs-server/models"
)

// setupFeatureGateTestDB 用唯一内存库避免与其他包/其他测试共享同一库。
func setupFeatureGateTestDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:feature_gate_%d_test?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	if err := models.AutoMigrateAll(db); err != nil {
		t.Fatalf("迁移测试库失败: %v", err)
	}
	models.DB = db
	t.Cleanup(func() {
		models.InvalidateFeatureCache()
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestFeatureGateBlocksDisabledFeature(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupFeatureGateTestDB(t)
	if err := models.SetFeatureToggles(map[string]bool{"feed": false}); err != nil {
		t.Fatalf("保存开关失败: %v", err)
	}

	r := gin.New()
	r.Use(FeatureGate())
	for _, p := range []string{"/api/feed", "/discover", "/api/admin/config", "/admin/feature-toggles", "/health", "/api/novels"} {
		r.GET(p, func(c *gin.Context) { c.Status(http.StatusOK) })
	}

	cases := []struct {
		path string
		want int
	}{
		{"/api/feed", http.StatusForbidden},       // 被关闭的后端接口
		{"/discover", http.StatusForbidden},       // 被关闭的前端深链
		{"/api/admin/config", http.StatusOK},      // 管理端永远放行
		{"/admin/feature-toggles", http.StatusOK}, // 站长进得去后台
		{"/health", http.StatusOK},                // 基础设施
		{"/api/novels", http.StatusOK},            // 未关闭的功能
	}
	for _, tc := range cases {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.want {
			t.Fatalf("%s: got %d, want %d", tc.path, w.Code, tc.want)
		}
		if tc.want == http.StatusForbidden && !strings.Contains(w.Body.String(), "发现流") {
			t.Fatalf("%s: 拒绝响应应带功能名，实际 %q", tc.path, w.Body.String())
		}
	}
}

func TestFeatureGateAPIPrefixBoundary(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupFeatureGateTestDB(t)
	if err := models.SetFeatureToggles(map[string]bool{"novels": false}); err != nil {
		t.Fatalf("保存开关失败: %v", err)
	}
	if !models.IsFeatureEnabled("feed") {
		t.Fatal("未关闭的功能必须默认开启")
	}
	if models.IsFeatureEnabled("novels") {
		t.Fatal("已关闭的功能必须被识别")
	}

	r := gin.New()
	r.Use(FeatureGate())
	r.GET("/api/novels", func(c *gin.Context) { c.Status(200) })
	r.GET("/api/novelsXYZ", func(c *gin.Context) { c.Status(200) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/novelsXYZ", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("前缀必须按路径边界匹配，误拦截 /api/novelsXYZ: %d", w.Code)
	}
}

func TestFeatureGateAdminContextBypass(t *testing.T) {
	gin.SetMode(gin.TestMode)
	setupFeatureGateTestDB(t)
	if err := models.SetFeatureToggles(map[string]bool{"feed": false}); err != nil {
		t.Fatalf("保存开关失败: %v", err)
	}

	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set(CtxUserRole, "admin"); c.Next() })
	r.Use(FeatureGate())
	r.GET("/api/feed", func(c *gin.Context) { c.Status(200) })

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/feed", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("站长不应被功能开关拦截: %d", w.Code)
	}
}
