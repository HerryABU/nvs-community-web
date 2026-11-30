package aiadmin

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"nvs-server/models"
	aim "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
)

func setupBatchChannelTestDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:batchchan_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存测试库失败: %v", err)
	}
	if err := db.AutoMigrate(&aim.AiModel{}, &aihub.AiChannelAccount{}, &aihub.AiChannelKey{}); err != nil {
		t.Fatalf("迁移失败: %v", err)
	}
	old := models.DB
	models.DB = db
	t.Cleanup(func() { models.DB = old })
}

// 归一化必须同时产出「原样」与「小写」两种形式：三张表的 base_url 口径不一致，
// 只查一种会漏。带尾斜杠 /v1 的站长填法也要能收敛。
func TestNormalizeChannelURLsAndMatch(t *testing.T) {
	urls := normalizeChannelURLs([]string{
		"  https://API.Example.com/v1/  ",
		"https://api.example.com/v1", // 与上一条归一化后重复
		"",
	})
	if len(urls) != 1 {
		t.Fatalf("应去重且丢空串，实际 %q", urls)
	}
	m := matchChannel(urls)
	if len(m) < 2 {
		t.Fatalf("应同时产出原样与小写两种口径，实际 %q", m)
	}
	// matchChannel 必须覆盖归一化后的变体：/v1、尾斜杠、大小写都要能命中
	variants := matchChannel(urls)
	joined := strings.Join(variants, "|")
	for _, want := range []string{"https://API.Example.com", "https://api.example.com"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("变体里缺少 %q：%q", want, variants)
		}
	}

	// 回归：传带 /v1 的地址时，原样必须保留。此前 normalizeChannelURLs 提前剥了
	// /v1，导致库里存 https://api.hcnsec.cn/v1 的模型匹配不到，批量停用返回
	// 成功但 models:0，页面状态一直显示「启用」。
	src := normalizeChannelURLs([]string{"https://api.hcnsec.cn/v1"})
	if len(src) != 1 || src[0] != "https://api.hcnsec.cn/v1" {
		t.Fatalf("normalizeChannelURLs 不应剥掉 /v1：%q", src)
	}
	vs := matchChannel(src)
	hasRaw, hasStripped := false, false
	for _, v := range vs {
		if v == "https://api.hcnsec.cn/v1" {
			hasRaw = true
		}
		if v == "https://api.hcnsec.cn" {
			hasStripped = true
		}
	}
	if !hasRaw || !hasStripped {
		t.Fatalf("应同时保留原样与剥 /v1 的变体：%q", vs)
	}
}

// 停用必须能把 enabled 写成 false —— GORM 用结构体 Updates 会跳过零值，
// 这是最容易踩的坑：接口返回成功，但库里还是 true。
func TestBatchToggleWritesFalse(t *testing.T) {
	setupBatchChannelTestDB(t)
	const base = "https://api.example.com/v1"
	const baseLower = "https://api.example.com/v1"

	models.DB.Create(&aim.AiModel{Name: "m", ModelID: "gpt-x", BaseURL: base, Enabled: true})
	models.DB.Create(&aihub.AiChannelAccount{BaseURL: baseLower, Enabled: true})
	models.DB.Create(&aihub.AiChannelKey{BaseURL: baseLower, Fingerprint: "fp1", Enabled: true})

	fields := map[string]interface{}{"enabled": false}
	urls := []string{base}
	for _, tc := range []struct {
		name string
		run  func() int64
	}{
		{"模型", func() int64 {
			return models.DB.Model(&aim.AiModel{}).Where("base_url IN ?", matchChannel(urls)).Updates(fields).RowsAffected
		}},
		{"账号", func() int64 {
			return models.DB.Model(&aihub.AiChannelAccount{}).Where("base_url IN ?", matchChannel(urls)).Updates(fields).RowsAffected
		}},
		{"卡密", func() int64 {
			return models.DB.Model(&aihub.AiChannelKey{}).Where("base_url IN ?", matchChannel(urls)).Updates(fields).RowsAffected
		}},
	} {
		if n := tc.run(); n != 1 {
			t.Errorf("%s 应更新 1 行，实际 %d", tc.name, n)
		}
	}

	var m aim.AiModel
	var a aihub.AiChannelAccount
	var k aihub.AiChannelKey
	models.DB.First(&m)
	models.DB.First(&a)
	models.DB.First(&k)
	if m.Enabled || a.Enabled || k.Enabled {
		t.Fatalf("三张表的 enabled 都应写成 false：model=%v account=%v key=%v", m.Enabled, a.Enabled, k.Enabled)
	}
}

// 批量删除要三张表一起清，不能只删模型留下凭据。
func TestBatchDeleteClearsAllThreeTables(t *testing.T) {
	setupBatchChannelTestDB(t)
	const base = "https://api.example.com/v1"

	models.DB.Create(&aim.AiModel{Name: "m", ModelID: "gpt-x", BaseURL: base, Enabled: true})
	models.DB.Create(&aihub.AiChannelAccount{BaseURL: base, Enabled: true})
	models.DB.Create(&aihub.AiChannelKey{BaseURL: base, Fingerprint: "fp2", Enabled: true})

	urls := []string{base}
	if err := models.DB.Where("base_url IN ?", matchChannel(urls)).Delete(&aim.AiModel{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := models.DB.Where("base_url IN ?", matchChannel(urls)).Delete(&aihub.AiChannelAccount{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := models.DB.Where("base_url IN ?", matchChannel(urls)).Delete(&aihub.AiChannelKey{}).Error; err != nil {
		t.Fatal(err)
	}

	var nm, na, nk int64
	models.DB.Model(&aim.AiModel{}).Count(&nm)
	models.DB.Model(&aihub.AiChannelAccount{}).Count(&na)
	models.DB.Model(&aihub.AiChannelKey{}).Count(&nk)
	if nm != 0 || na != 0 || nk != 0 {
		t.Fatalf("三张表都应清空：model=%d account=%d key=%d", nm, na, nk)
	}
}
