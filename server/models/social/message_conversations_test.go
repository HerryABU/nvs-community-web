package social

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"nvs-server/models"
)

// TestListConversationsSQLite 覆盖 SQLite 下私信会话列表：
// 聚合时间列 MAX(created_at) 在 SQLite 返回文本，直接 Scan 到 time.Time 会 500。
func TestListConversationsSQLite(t *testing.T) {
	dsn := fmt.Sprintf("file:social_conv_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&Message{}, &models.User{}); err != nil {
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

	base := time.Now().Add(-2 * time.Minute)
	if err := db.Create(&Message{
		SenderID: 2, ReceiverID: 1, Content: "hello", CreatedAt: base,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&Message{
		SenderID: 1, ReceiverID: 3, Content: "world", CreatedAt: base.Add(time.Minute),
	}).Error; err != nil {
		t.Fatal(err)
	}

	convs, err := ListConversations(1)
	if err != nil {
		t.Fatalf("ListConversations 失败: %v", err)
	}
	if len(convs) != 2 {
		t.Fatalf("期望 2 个会话，实际 %d", len(convs))
	}
	if convs[0].PeerID != 3 || convs[1].PeerID != 2 {
		t.Fatalf("会话排序错误: %d, %d", convs[0].PeerID, convs[1].PeerID)
	}
	if convs[0].LastAt.IsZero() || convs[1].LastAt.IsZero() {
		t.Fatal("LastAt 不应为零值")
	}
}
