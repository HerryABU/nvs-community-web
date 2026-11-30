package platform

import (
	"fmt"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"nvs-server/models"
)

func setupAppealTestDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:appeal_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Appeal{}); err != nil {
		t.Fatal(err)
	}
	old := models.DB
	models.DB = db
	t.Cleanup(func() { models.DB = old })
}

// 同一用户对同一内容只能有一条 pending 申诉
func TestHasPendingAppeal(t *testing.T) {
	setupAppealTestDB(t)
	if HasPendingAppeal(1, "post", 42) {
		t.Fatal("空库不应有待处理申诉")
	}
	a := &Appeal{AppellantID: 1, TargetType: "post", TargetID: 42, Reason: "误判", Status: "pending"}
	models.DB.Create(a)
	if !HasPendingAppeal(1, "post", 42) {
		t.Fatal("应检测到待处理申诉")
	}
	if HasPendingAppeal(2, "post", 42) {
		t.Fatal("其他用户的申诉不应算进来")
	}
	if HasPendingAppeal(1, "post", 43) {
		t.Fatal("其他内容不应算进来")
	}
	// 已处理的申诉不再算 pending
	models.DB.Model(a).Update("status", "rejected")
	if HasPendingAppeal(1, "post", 42) {
		t.Fatal("已驳回的申诉不应再算 pending")
	}
}
