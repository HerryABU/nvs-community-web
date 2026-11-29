package selfhost

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"nvs-server/config"
	"nvs-server/models"
)

func TestLimitSaveAndZeroReset(t *testing.T) {
	setupDB(t)
	p, err := CreateProject(7, Project{Name: "限额项目", Slug: "quota-one", Language: "go", RuntimeID: 1, Mode: ModeCompiled})
	if err != nil {
		t.Fatalf("建项目失败: %v", err)
	}

	// 首次保存：表里还没有行，走 Create + map 回填。
	l, err := SaveLimit(ProjectLimit{
		ProjectID: p.ID, DailyDownBytes: 100 << 20, MaxStorageBytes: 10 << 20,
		MaxFileCount: 20, DailyRequests: 1000, EnforceMode: EnforceBlock,
	})
	if err != nil {
		t.Fatalf("保存限额失败: %v", err)
	}
	if l.DailyDownBytes != 100<<20 || l.EnforceMode != EnforceBlock {
		t.Fatalf("首次保存字段丢失: %+v", l)
	}

	// 关键回归：把限额改回 0（= 不限）必须真正落库。
	// GORM 结构体 Updates 会跳过零值，这里走 map 才正确。
	if _, err := SaveLimit(ProjectLimit{ProjectID: p.ID, DailyDownBytes: 0, EnforceMode: EnforceWarn}); err != nil {
		t.Fatalf("重置限额失败: %v", err)
	}
	got := GetLimit(p.ID)
	if got.DailyDownBytes != 0 || got.MaxFileCount != 0 {
		t.Fatalf("限额未归零（GORM 零值被跳过）: %+v", got)
	}
	if got.EnforceMode != EnforceWarn {
		t.Fatalf("非法/缺省模式应归一为 warn，实得 %q", got.EnforceMode)
	}
	var n int64
	models.DB.Model(&ProjectLimit{}).Where("project_id = ?", p.ID).Count(&n)
	if n != 1 {
		t.Fatalf("重复保存不应产生多行，实得 %d 行", n)
	}

	// 未知模式必须回退到 warn，不能被原样存进库。
	if _, err := SaveLimit(ProjectLimit{ProjectID: p.ID, EnforceMode: "whatever"}); err != nil {
		t.Fatalf("保存异常模式失败: %v", err)
	}
	if GetLimit(p.ID).EnforceMode != EnforceWarn {
		t.Error("未知 enforce_mode 未回退为 warn")
	}
}

func TestStorageStatCountsDirectory(t *testing.T) {
	setupDB(t)
	p, err := CreateProject(8, Project{Name: "体积项目", Slug: "quota-dir", Language: "go", RuntimeID: 1, Mode: ModeCompiled})
	if err != nil {
		t.Fatalf("建项目失败: %v", err)
	}
	dir := filepath.Join(config.SelfHostDir, strconv.FormatUint(uint64(p.UserID), 10), strconv.FormatUint(uint64(p.ID), 10))
	if err := os.MkdirAll(filepath.Join(dir, "nested"), 0o750); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	writeFile(t, filepath.Join(dir, "app.jar"), 100)
	writeFile(t, filepath.Join(dir, "nested", "lib.so"), 250)

	bytes, files := StorageStat(p)
	if files != 2 {
		t.Fatalf("文件数应为 2（含子目录），实得 %d", files)
	}
	if bytes != 350 {
		t.Fatalf("体积应为 350，实得 %d", bytes)
	}
}

func TestBuildHealthFlagsQuotaAndPermission(t *testing.T) {
	setupDB(t)
	p, err := CreateProject(9, Project{Name: "体检项目", Slug: "quota-health", Language: "go", RuntimeID: 1, Mode: ModeSource})
	if err != nil {
		t.Fatalf("建项目失败: %v", err)
	}
	p, _ = GetProjectRaw(p.ID)

	// 公开但仍是草稿 ⇒ 权限 block。
	models.DB.Model(&Project{}).Where("id = ?", p.ID).Updates(map[string]interface{}{
		"visibility": VisPublic, "review_status": ReviewDraft,
	})
	// 造一条今天的流量并设一个极小的下行限额 ⇒ 流量 warn。
	models.DB.Create(&UsageDaily{ProjectID: p.ID, Day: todayStr(), Requests: 5, BytesUp: 10, BytesDown: 4096})
	if _, err := SaveLimit(ProjectLimit{ProjectID: p.ID, DailyDownBytes: 1024, EnforceMode: EnforceWarn}); err != nil {
		t.Fatalf("设限额失败: %v", err)
	}

	// 源码模式缺源码包 ⇒ 数据 warn。
	p, _ = GetProjectRaw(p.ID)
	h := buildHealth(p, nil, nil, "tester")

	if h.TodayRequests != 5 || h.TodayDown != 4096 {
		t.Fatalf("今日用量聚合错误: %+v", h.Today)
	}
	byKey := map[string]HealthItem{}
	for _, it := range h.Items {
		byKey[it.Key] = it
	}
	if byKey["traffic"].Status != "warn" {
		t.Errorf("超额应为 warn，实得 %+v", byKey["traffic"])
	}
	if byKey["data"].Status != "warn" {
		t.Errorf("缺源码包应为 warn，实得 %+v", byKey["data"])
	}
	if byKey["permission"].Status != "block" {
		t.Errorf("公开草稿应为 block，实得 %+v", byKey["permission"])
	}
	if h.Status != "block" {
		t.Errorf("整体状态应取最严重值 block，实得 %q", h.Status)
	}
	if h.Issues != 3 {
		t.Errorf("应有 3 项问题，实得 %d", h.Issues)
	}

	// 设为 block 后，代理入口必须能按前缀拦到。
	models.DB.Create(&Route{ProjectID: p.ID, Prefix: "/quota-health", Target: "http://example.com:9000", Enabled: true, Status: RouteRunning})
	if _, err := SaveLimit(ProjectLimit{ProjectID: p.ID, DailyDownBytes: 1024, EnforceMode: EnforceBlock}); err != nil {
		t.Fatalf("设为拦截失败: %v", err)
	}
	if reason, blocked := QuotaBlockedByPath("/quota-health/index.html"); !blocked {
		t.Fatalf("超额拦截未生效（reason=%q）", reason)
	}
	if _, blocked := QuotaBlockedByPath("/quota-healthy/index.html"); blocked {
		t.Error("相似前缀不应被误拦")
	}
	// 改回 warn 后必须解除拦截。
	if _, err := SaveLimit(ProjectLimit{ProjectID: p.ID, DailyDownBytes: 1024, EnforceMode: EnforceWarn}); err != nil {
		t.Fatalf("改回 warn 失败: %v", err)
	}
	if _, blocked := QuotaBlockedByPath("/quota-health/index.html"); blocked {
		t.Error("warn 模式不应拦截")
	}
}

func TestSummarizeHealth(t *testing.T) {
	list := []ProjectHealth{
		{Status: "ok", TodayUp: 10, TodayDown: 20, TodayRequests: 1, StorageBytes: 100},
		{Status: "warn", TodayUp: 1, TodayDown: 2, TodayRequests: 2, StorageBytes: 50},
		{Status: "block", TodayUp: 5, TodayDown: 5, TodayRequests: 3, StorageBytes: 25},
	}
	s := SummarizeHealth(list)
	if s.Projects != 3 || s.OK != 1 || s.Warn != 1 || s.Block != 1 {
		t.Fatalf("计数错误: %+v", s)
	}
	if s.TodayUp != 16 || s.TodayDown != 27 || s.TodayReqs != 6 || s.StorageUsed != 175 {
		t.Fatalf("汇总求和错误: %+v", s)
	}
}

// ─── 小工具 ───

func writeFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.WriteFile(path, make([]byte, size), 0o600); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
}
