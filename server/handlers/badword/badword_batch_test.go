package badword

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"nvs-server/models"
	securitym "nvs-server/models/security"
)

func setupBatchBadWordTestDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:badwordbatch_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&securitym.BadWord{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	old := models.DB
	models.DB = db
	t.Cleanup(func() { models.DB = old })
}

// 批量改动作/分类/启停必须真正落库：enabled=false 是零值，
// 用 struct Updates 会被 GORM 跳过，这正是此前多次踩的坑。
func TestBatchBadWordUpdatesZeroValues(t *testing.T) {
	setupBatchBadWordTestDB(t)
	ids := []uint{}
	for i := 0; i < 3; i++ {
		w := &securitym.BadWord{Name: fmt.Sprintf("w%d", i), Pattern: fmt.Sprintf("词%d", i), Category: "其他", Action: "mark", Enabled: true}
		if err := models.DB.Create(w).Error; err != nil {
			t.Fatal(err)
		}
		ids = append(ids, w.ID)
	}

	fields := map[string]interface{}{
		"action":   normalizeBadWordAction("delete"),
		"category": normalizeBadWordCategory("赌博"),
		"enabled":  false,
	}
	if r := models.DB.Model(&securitym.BadWord{}).Where("id IN ?", ids).Updates(fields); r.RowsAffected != 3 {
		t.Fatalf("应更新 3 行，实际 %d", r.RowsAffected)
	}

	var list []securitym.BadWord
	models.DB.Where("id IN ?", ids).Find(&list)
	if len(list) != 3 {
		t.Fatalf("查回数量不对: %d", len(list))
	}
	for _, w := range list {
		if w.Action != "delete" || w.Category != "赌博" || w.Enabled {
			t.Fatalf("零值/字段未落库: %+v", w)
		}
	}
}

// 非法动作要回退为 mark，不能把垃圾值写进库
func TestBatchBadWordActionFallback(t *testing.T) {
	if got := normalizeBadWordAction("危险动作"); got != "mark" {
		t.Fatalf("非法动作应回退 mark，实际 %q", got)
	}
	if got := normalizeBadWordCategory("  赌博  "); got != "赌博" {
		t.Fatalf("分类应去空白，实际 %q", got)
	}
}

// 建组复用 category：按分类统计词数，供前端分组筛选
func TestBadWordGroupCounts(t *testing.T) {
	setupBatchBadWordTestDB(t)
	for _, c := range []string{"赌博", "赌博", "诈骗"} {
		if err := models.DB.Create(&securitym.BadWord{Name: c, Pattern: c, Category: c, Action: "mark"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	type group struct {
		Name  string
		Count int64
	}
	var groups []group
	models.DB.Model(&securitym.BadWord{}).Select("category AS name, count(*) AS count").Group("category").Order("count DESC").Scan(&groups)
	if len(groups) != 2 {
		t.Fatalf("应有 2 组，实际 %d", len(groups))
	}
	if groups[0].Name != "赌博" || groups[0].Count != 2 {
		t.Fatalf("赌博组应排第一且有 2 条: %+v", groups[0])
	}
}

// 判重按「匹配方式 + 词」，规则名不参与：同一个词换个名字也算重复。
func TestBadWordDedupeIgnoresName(t *testing.T) {
	setupBatchBadWordTestDB(t)
	for _, w := range []struct{ name, pattern string }{
		{"赌博-旧版", "博彩"},
		{"赌博-新版", "博彩"},     // 改名重复
		{"大小写不同", "Casino"}, // 字面模式区分大小写，不算重复
	} {
		if err := models.DB.Create(&securitym.BadWord{Name: w.name, Pattern: w.pattern, MatchType: "literal", Action: "mark"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	n, err := securitym.DeleteDuplicateBadWords()
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("应删 1 条改名重复，实际 %d", n)
	}
	var left []securitym.BadWord
	models.DB.Order("id asc").Find(&left)
	if len(left) != 2 || left[0].Name != "赌博-旧版" {
		t.Fatalf("应保留最早一条与大小写不同的那条，实际 %+v", left)
	}
}
