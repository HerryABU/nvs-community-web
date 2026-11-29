package social

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"nvs-server/models"
)

// newViewTestDB 每个测试用独立的共享内存库名。
// 不能用 file::memory:?cache=shared —— 那是进程内全局同名库，会和同包/跨包测试互相污染。
func newViewTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:social_view_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&ViewLog{}, &DailyStat{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	prev := models.DB
	models.DB = db
	t.Cleanup(func() {
		models.DB = prev
		if sqlDB, e := db.DB(); e == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func TestViewLogDwellAndStats(t *testing.T) {
	newViewTestDB(t)
	const uid = uint(7)
	now := time.Now()

	row := ViewLog{
		UserID: uid, Kind: ViewKindNovel, TargetID: 12,
		Title: "山海旧事", Path: "/novel/12/read/3", Chapter: 3,
		Progress: 30, Opens: 1, FirstAt: now, LastAt: now,
	}
	if err := models.DB.Create(&row).Error; err != nil {
		t.Fatalf("写入足迹失败: %v", err)
	}

	// 停留累加：秒数累加、进度只增不减
	if err := AddDwell(uid, ViewKindNovel, 12, 45, 20); err != nil {
		t.Fatalf("累加时长失败: %v", err)
	}
	got, _ := GetViewLog(uid, ViewKindNovel, 12)
	if got == nil {
		t.Fatal("足迹应存在")
	}
	if got.Seconds != 45 || got.LastSeconds != 45 {
		t.Errorf("时长累加不对: seconds=%d last=%d", got.Seconds, got.LastSeconds)
	}
	if got.Progress != 30 {
		t.Errorf("进度不应被更小的值覆盖: %d", got.Progress)
	}

	// 当日汇总首次创建 + 再次累加
	if err := TouchDaily(uid, time.Now().Format("2006-01-02"), ViewKindNovel, 0); err != nil {
		t.Fatalf("当日汇总失败: %v", err)
	}
	if err := TouchDaily(uid, time.Now().Format("2006-01-02"), ViewKindBlog, 0); err != nil {
		t.Fatalf("当日汇总二次失败: %v", err)
	}
	var st DailyStat
	if err := models.DB.Where("user_id = ? AND date = ?", uid, time.Now().Format("2006-01-02")).First(&st).Error; err != nil {
		t.Fatalf("读当日汇总失败: %v", err)
	}
	if st.Views != 2 || st.Novels != 1 || st.Blogs != 1 {
		t.Errorf("当日汇总计数不对: %+v", st)
	}

	if w := WeekSeconds(uid); w != 45 {
		t.Errorf("本周时长应为 45，实际 %d", w)
	}
	if s := DailySeries(uid, 7); s[time.Now().Format("2006-01-02")] == 0 {
		t.Error("活跃序列应包含今天")
	}

	// 列表与删除
	rows, total, err := ListViewLogs(uid, ViewKindNovel, 20, 0)
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("足迹列表不对: total=%d len=%d err=%v", total, len(rows), err)
	}
	if rows2, _, _ := ListViewLogs(uid, ViewKindBlog, 20, 0); len(rows2) != 0 {
		t.Error("类型筛选应只返回对应类型")
	}

	// 越权删除：别的用户删不掉
	if err := DeleteViewLog(999, rows[0].ID); err != nil {
		t.Fatalf("删除调用报错: %v", err)
	}
	if got, _ := GetViewLog(uid, ViewKindNovel, 12); got == nil {
		t.Error("他人不应能删除我的足迹")
	}
	if err := DeleteViewLog(uid, rows[0].ID); err != nil {
		t.Fatalf("本人删除失败: %v", err)
	}
	if got, _ := GetViewLog(uid, ViewKindNovel, 12); got != nil {
		t.Error("本人删除后应查不到")
	}
}

func TestIsValidViewKind(t *testing.T) {
	for _, k := range []string{ViewKindNovel, ViewKindBlog, ViewKindThread, ViewKindFeed} {
		if !IsValidViewKind(k) {
			t.Errorf("%s 应合法", k)
		}
	}
	for _, k := range []string{"", "video", "../x", "NOVEL"} {
		if IsValidViewKind(k) {
			t.Errorf("%q 应非法", k)
		}
	}
}
