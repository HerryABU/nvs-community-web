package auth

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"nvs-server/config"
	"nvs-server/models"
	"nvs-server/models/siteops"
	"nvs-server/utils/secure"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func setupRefreshTestDB(t *testing.T) (*gorm.DB, uint) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:auth_refresh_revoke_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&models.User{}, &siteops.RefreshState{}); err != nil {
		t.Fatalf("迁移测试库失败: %v", err)
	}
	oldDB, oldSecret := models.DB, config.JWTSecret
	models.DB = db
	config.JWTSecret = "auth-refresh-revoke-test-secret"
	t.Cleanup(func() {
		models.DB = oldDB
		config.JWTSecret = oldSecret
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
	u := &models.User{Username: "refresh_u", Email: "refresh_u@test.local", PasswordHash: "x", Role: "reader"}
	if err := db.Create(u).Error; err != nil {
		t.Fatalf("创建测试用户失败: %v", err)
	}
	return db, u.ID
}

func callRefresh(t *testing.T, refreshToken string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/refresh", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0.0.0")
	req.AddCookie(&http.Cookie{Name: "refresh_token", Value: refreshToken})
	c.Request = req
	Refresh(c)
	return w
}

// TestRefreshRejectedAfterLogoutAll 验证：退出所有设备/登出后，旧刷新令牌必须被拒绝续期。
func TestRefreshRejectedAfterLogoutAll(t *testing.T) {
	_, uid := setupRefreshTestDB(t)
	const jti = "jti-revoked-1"
	if err := siteops.SetRefreshState(uid, jti); err != nil {
		t.Fatalf("写入刷新状态失败: %v", err)
	}
	token, err := secure.GenerateRefreshToken(uid, "refresh_u@test.local", "reader", jti)
	if err != nil {
		t.Fatalf("生成刷新令牌失败: %v", err)
	}
	// 退出所有设备（与 Logout / LogoutAllDevices 相同：删除刷新状态）
	if err := siteops.DeleteRefreshState(uid); err != nil {
		t.Fatalf("删除刷新状态失败: %v", err)
	}
	w := callRefresh(t, token)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("撤销后刷新应返回 401，got %d body=%s", w.Code, w.Body.String())
	}
}

// TestRefreshRotationInvalidatesOldToken 验证：刷新轮换后旧刷新令牌立即失效。
func TestRefreshRotationInvalidatesOldToken(t *testing.T) {
	_, uid := setupRefreshTestDB(t)
	const jti = "jti-rotate-1"
	if err := siteops.SetRefreshState(uid, jti); err != nil {
		t.Fatalf("写入刷新状态失败: %v", err)
	}
	token, err := secure.GenerateRefreshToken(uid, "refresh_u@test.local", "reader", jti)
	if err != nil {
		t.Fatalf("生成刷新令牌失败: %v", err)
	}
	w := callRefresh(t, token)
	if w.Code != http.StatusOK {
		t.Fatalf("有效刷新令牌应续期成功，got %d body=%s", w.Code, w.Body.String())
	}
	// 旧 token 的 JTI 已被轮换 → 再次使用必须 401
	w2 := callRefresh(t, token)
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("旧刷新令牌应失效（401），got %d body=%s", w2.Code, w2.Body.String())
	}
}

// TestRefreshLegacyTokenWithoutJTICompatible 验证：升级前无 JTI 的旧刷新令牌仍可首刷兼容。
func TestRefreshLegacyTokenWithoutJTICompatible(t *testing.T) {
	_, uid := setupRefreshTestDB(t)
	token, err := secure.GenerateRefreshToken(uid, "refresh_u@test.local", "reader", "")
	if err != nil {
		t.Fatalf("生成旧式刷新令牌失败: %v", err)
	}
	w := callRefresh(t, token)
	if w.Code != http.StatusOK {
		t.Fatalf("无 JTI 旧令牌应兼容放行，got %d body=%s", w.Code, w.Body.String())
	}
}
