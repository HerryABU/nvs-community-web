package loginsecurity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"nvs-server/middleware"
	"nvs-server/models"
	"nvs-server/models/apikey"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

const (
	uaChromeWin = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	uaSafariMac = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.5 Safari/605.1.15"
)

func setupDetectTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:loginsecurity_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&LoginRecord{}, &apikey.UserAuditLog{}, &models.Notification{}, &models.User{}); err != nil {
		t.Fatalf("迁移测试库失败: %v", err)
	}
	old := models.DB
	models.DB = db
	t.Cleanup(func() {
		models.DB = old
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func loginContext(ua, fp, ip string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.Header.Set("User-Agent", ua)
	if fp != "" {
		req.Header.Set(middleware.DeviceFingerprintHeader, fp)
	}
	req.RemoteAddr = ip + ":54321"
	c.Request = req
	return c
}

func TestDetectReasons(t *testing.T) {
	base := Environment{
		Browser: "Chrome 131", OS: "Windows 10/11", DeviceType: "desktop",
		Fingerprint: "fp-aaa", Region: "CN|广东",
	}
	history := []Environment{base}

	if got := detectReasons(base, history, true); len(got) != 0 {
		t.Fatalf("相同环境不应报异常，got %v", got)
	}
	got := detectReasons(Environment{Browser: "Safari 17", OS: "macOS", Fingerprint: "fp-bbb", Region: "CN|广东"}, history, true)
	if len(got) != 1 || !strings.HasPrefix(got[0], "anomaly:") {
		t.Fatalf("不同浏览器/系统应判 anomaly，got %v", got)
	}
	got = detectReasons(Environment{Browser: base.Browser, OS: base.OS, Fingerprint: "fp-bbb", Region: "CN|广东"}, history, true)
	if len(got) != 1 || got[0] != "设备指纹与历史登录设备不同" {
		t.Fatalf("同浏览器/系统换指纹应判 suspicious，got %v", got)
	}
	got = detectReasons(Environment{Browser: base.Browser, OS: base.OS, Fingerprint: "fp-aaa", Region: "CN|北京"}, history, true)
	if len(got) != 1 || !strings.Contains(got[0], "登录地区") {
		t.Fatalf("不同地区应判 suspicious，got %v", got)
	}
	got = detectReasons(Environment{Browser: base.Browser, OS: base.OS}, nil, false)
	if len(got) != 1 || got[0] != "anomaly:此前没有登录日志，这是首次登录" {
		t.Fatalf("无历史登录日志应判 anomaly，got %v", got)
	}
}

// TestInspectAndRecordNoPriorLogin 覆盖用户诉求：前面没有任何登录日志时，必须检出异常并通知本人。
func TestInspectAndRecordNoPriorLogin(t *testing.T) {
	setupDetectTestDB(t)
	const uid = 1001
	res := InspectAndRecord(loginContext(uaChromeWin, "fp-1", "203.0.113.10"), uid, "password")
	if res == nil || res.Level != RiskAnomaly || !res.Risky || len(res.Reasons) != 1 {
		t.Fatalf("首次登录应判 anomaly，got %+v", res)
	}
	if !strings.Contains(res.Reasons[0], "此前没有登录日志") {
		t.Fatalf("原因应包含无登录日志，got %v", res.Reasons)
	}

	var records []LoginRecord
	if err := models.DB.Where("user_id = ?", uid).Find(&records).Error; err != nil || len(records) != 1 {
		t.Fatalf("应落库 1 条登录记录，got %d err=%v", len(records), err)
	}
	if records[0].Browser != "Chrome 131" || records[0].OS != "Windows 10/11" {
		t.Fatalf("环境解析未落库: %+v", records[0])
	}
	var reasons []string
	if err := json.Unmarshal([]byte(records[0].Reasons), &reasons); err != nil || len(reasons) != 1 {
		t.Fatalf("原因 JSON 异常: %q err=%v", records[0].Reasons, err)
	}
	var audits []apikey.UserAuditLog
	models.DB.Where("user_id = ? AND action = ?", uid, AuditLoginAnomaly).Find(&audits)
	if len(audits) != 1 {
		t.Fatalf("应写 1 条异常登录审计，got %d", len(audits))
	}
	var notifs []models.Notification
	models.DB.Where("user_id = ? AND type = ?", uid, NotifTypeLoginAnomaly).Find(&notifs)
	if len(notifs) != 1 || notifs[0].Link != "/me/security" {
		t.Fatalf("应发 1 条异常登录站内信，got %+v", notifs)
	}
}

// TestInspectAndRecordNewBrowserAndDedup 覆盖：不同浏览器/系统检出异常，同环境 24h 内通知去重。
func TestInspectAndRecordNewBrowserAndDedup(t *testing.T) {
	setupDetectTestDB(t)
	const uid = 1002

	first := InspectAndRecord(loginContext(uaChromeWin, "fp-1", "203.0.113.11"), uid, "password")
	if first == nil || first.Level != RiskAnomaly || !strings.Contains(first.Reasons[0], "此前没有登录日志") {
		t.Fatalf("首次登录应判 anomaly，got %+v", first)
	}
	// 同环境重复登录 → 正常，不再告警
	same := InspectAndRecord(loginContext(uaChromeWin, "fp-1", "203.0.113.11"), uid, "password")
	if same == nil || same.Level != RiskNormal || same.Risky {
		t.Fatalf("同环境再次登录应为 normal，got %+v", same)
	}
	// 换浏览器与系统 → 检出新浏览器/系统异常
	other := InspectAndRecord(loginContext(uaSafariMac, "fp-2", "203.0.113.11"), uid, "password")
	if other == nil || other.Level != RiskAnomaly || !strings.Contains(other.Reasons[0], "Safari 17 / macOS") {
		t.Fatalf("不同浏览器/系统应判 anomaly，got %+v", other)
	}
	// 24h 通知去重：同一标题的站内信仍仅 1 条
	var notifs []models.Notification
	models.DB.Where("user_id = ? AND type = ?", uid, NotifTypeLoginAnomaly).Find(&notifs)
	if len(notifs) != 2 {
		t.Fatalf("两段不同环境提醒应为 2 条，got %d", len(notifs))
	}
	again := InspectAndRecord(loginContext(uaSafariMac, "fp-2", "203.0.113.11"), uid, "password")
	if again == nil || again.Level != RiskNormal {
		t.Fatalf("已确认环境再次登录应为 normal，got %+v", again)
	}
	models.DB.Where("user_id = ? AND type = ?", uid, NotifTypeLoginAnomaly).Find(&notifs)
	if len(notifs) != 2 {
		t.Fatalf("同一环境重复提醒未去重，got %d", len(notifs))
	}
}

// TestInspectAndRecordAuditFallback 覆盖老库：login_records 为空但 user_audit_logs 有历史登录日志时不误报首次登录。
func TestInspectAndRecordAuditFallback(t *testing.T) {
	setupDetectTestDB(t)
	const uid = 1003
	apikey.RecordUserAudit(&apikey.UserAuditLog{
		UserID: uid, Action: apikey.AuditLoginSuccess,
		IP: "203.0.113.12", UserAgent: uaChromeWin, Result: "success",
	})
	same := InspectAndRecord(loginContext(uaChromeWin, "fp-1", "203.0.113.12"), uid, "password")
	if same == nil || same.Level != RiskNormal {
		t.Fatalf("命中历史审计日志的同环境登录不应误报，got %+v", same)
	}
	other := InspectAndRecord(loginContext(uaSafariMac, "fp-2", "203.0.113.12"), uid, "password")
	if other == nil || other.Level != RiskAnomaly {
		t.Fatalf("老库换浏览器/系统仍应检出异常，got %+v", other)
	}
}
