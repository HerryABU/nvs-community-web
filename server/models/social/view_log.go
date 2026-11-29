package social

import (
	"time"

	"nvs-server/models"
)

// ==================== 浏览足迹 / 停留时长 ====================
// 一句话语义：
//   - ViewLog      「这个人最近看过什么，看了多久，看到哪了」——一人一内容一行，随时覆盖。
//   - DailyStat    「这个人哪天来过、看了几次、待了多久」——一人一天一行，只累加。
//
// 为什么不用一张大事件表：社区站的内容浏览是高频写，事件表会迅速膨胀到千万级，
// 而前台真正要的只有「足迹列表」和「活跃日历」两件事，聚合表足够且查询恒定成本。

const (
	// 内容类型（与前端 feedRoute / 各详情页一致）
	ViewKindNovel  = "novel"  // 小说（章节级进度）
	ViewKindBlog   = "blog"   // 博客
	ViewKindThread = "thread" // 论坛帖子
	ViewKindFeed   = "feed"   // 短视频 / 微文 / 音乐
)

// IsValidViewKind 校验内容类型，避免埋点被塞入任意字符串。
func IsValidViewKind(kind string) bool {
	switch kind {
	case ViewKindNovel, ViewKindBlog, ViewKindThread, ViewKindFeed:
		return true
	}
	return false
}

// ViewLog 用户足迹：一个用户对同一内容只保留一行，重复浏览只刷新时间与累计时长。
type ViewLog struct {
	ID     uint `gorm:"primaryKey" json:"id"`
	UserID uint `gorm:"not null;uniqueIndex:uk_view_user_target,priority:1" json:"user_id"`
	// Kind + TargetID 组成内容标识；priority 保证唯一索引顺序稳定（SQLite/GORM 兼容）
	Kind     string `gorm:"size:16;not null;uniqueIndex:uk_view_user_target,priority:2" json:"kind"`
	TargetID uint   `gorm:"not null;uniqueIndex:uk_view_user_target,priority:3" json:"target_id"`

	// 展示用快照：列表页不必再回表 join 四张内容表
	Title      string `gorm:"size:200;default:''" json:"title"`
	Cover      string `gorm:"size:512;default:''" json:"cover"`
	AuthorID   uint   `gorm:"default:0;index" json:"author_id"`
	AuthorName string `gorm:"size:64;default:''" json:"author_name"`
	// Path 写入时算好的站内直达路径（如 /novel/12/read/3），前端直接跳转，不必再拼
	Path string `gorm:"size:200;default:''" json:"path"`

	// 小说专用：读到第几章 / 章节名（其它类型为 0 / 空）
	Chapter      int    `gorm:"default:0" json:"chapter"`
	ChapterTitle string `gorm:"size:128;default:''" json:"chapter_title"`

	// Seconds 累计停留秒数；LastSeconds 本次停留秒数（用于「有没有真的在看」的判定）
	Seconds     int `gorm:"not null;default:0" json:"seconds"`
	LastSeconds int `gorm:"not null;default:0" json:"last_seconds"`
	// Progress 进度百分比 0-100（小说按章节/总章节，视频按播放位置，其它为 0）
	Progress int `gorm:"not null;default:0" json:"progress"`
	// Opens 该用户打开过几次（同一内容多次点开）
	Opens int `gorm:"not null;default:1" json:"opens"`

	FirstAt time.Time `json:"first_at"`
	LastAt  time.Time `gorm:"index" json:"last_at"`
}

func (ViewLog) TableName() string { return "content_view_logs" }

// DailyStat 一人一天的活跃汇总：供活跃日历与「本周阅读时长」使用。
type DailyStat struct {
	ID     uint   `gorm:"primaryKey" json:"id"`
	UserID uint   `gorm:"not null;uniqueIndex:uk_daily_user_date,priority:1" json:"user_id"`
	Date   string `gorm:"size:10;not null;uniqueIndex:uk_daily_user_date,priority:2" json:"date"` // YYYY-MM-DD

	Views   int `gorm:"not null;default:0" json:"views"`   // 打开内容次数（去重后）
	Seconds int `gorm:"not null;default:0" json:"seconds"` // 停留秒数
	Novels  int `gorm:"not null;default:0" json:"novels"`
	Blogs   int `gorm:"not null;default:0" json:"blogs"`
	Threads int `gorm:"not null;default:0" json:"threads"`
	Feeds   int `gorm:"not null;default:0" json:"feeds"`
}

func (DailyStat) TableName() string { return "user_daily_stats" }

// ==================== 读写 ====================

// GetViewLog 取某用户对某内容的足迹行（不存在返回 nil, nil）。
func GetViewLog(userID uint, kind string, targetID uint) (*ViewLog, error) {
	var row ViewLog
	err := models.DB.Where("user_id = ? AND kind = ? AND target_id = ?", userID, kind, targetID).
		Limit(1).Find(&row).Error
	if err != nil {
		return nil, err
	}
	if row.ID == 0 {
		return nil, nil
	}
	return &row, nil
}

// TouchDaily 累加当日活跃汇总（不存在则建行）。
// 用 SQLite/MySQL 都支持的 ON CONFLICT 语义由 GORM 的 clause 处理，这里手写更直观：
// 先尝试 UPDATE，影响 0 行再 INSERT，冲突再 UPDATE —— 三步足够覆盖并发首行。
func TouchDaily(userID uint, date, kind string, seconds int) error {
	if userID == 0 {
		return nil
	}
	col := "novels"
	switch kind {
	case ViewKindBlog:
		col = "blogs"
	case ViewKindThread:
		col = "threads"
	case ViewKindFeed:
		col = "feeds"
	}
	// 单条 UPDATE 自增，避免读改写竞态
	res := models.DB.Exec(
		"UPDATE user_daily_stats SET views = views + 1, seconds = seconds + ?, "+col+" = "+col+" + 1 WHERE user_id = ? AND date = ?",
		seconds, userID, date,
	)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	row := DailyStat{UserID: userID, Date: date, Views: 1, Seconds: seconds}
	switch kind {
	case ViewKindNovel:
		row.Novels = 1
	case ViewKindBlog:
		row.Blogs = 1
	case ViewKindThread:
		row.Threads = 1
	case ViewKindFeed:
		row.Feeds = 1
	}
	// 并发下可能已被别的请求插入，忽略唯一键冲突即可
	if err := models.DB.Create(&row).Error; err != nil {
		return models.DB.Exec(
			"UPDATE user_daily_stats SET views = views + 1, seconds = seconds + ?, "+col+" = "+col+" + 1 WHERE user_id = ? AND date = ?",
			seconds, userID, date,
		).Error
	}
	return nil
}

// AddDwell 只累加停留时长（不发新足迹），用于「看了 40 秒后上报」。
func AddDwell(userID uint, kind string, targetID uint, seconds, progress int) error {
	if userID == 0 || seconds <= 0 {
		return nil
	}
	if seconds > 3600*6 { // 单次上报上限，防止后台标签页挂一夜
		seconds = 3600 * 6
	}
	row, err := GetViewLog(userID, kind, targetID)
	if err != nil || row == nil {
		return err
	}
	newProgress := row.Progress
	if progress > newProgress {
		newProgress = progress
	}
	err = models.DB.Model(&ViewLog{}).Where("id = ?", row.ID).Updates(map[string]interface{}{
		"seconds":      row.Seconds + seconds,
		"last_seconds": seconds,
		"progress":     newProgress,
		"last_at":      time.Now(),
	}).Error
	if err != nil {
		return err
	}
	return TouchDailySeconds(userID, seconds)
}

// TouchDailySeconds 只加时长不加浏览次数（停留上报专用）。
func TouchDailySeconds(userID uint, seconds int) error {
	if userID == 0 || seconds <= 0 {
		return nil
	}
	date := time.Now().Format("2006-01-02")
	res := models.DB.Exec(
		"UPDATE user_daily_stats SET seconds = seconds + ? WHERE user_id = ? AND date = ?",
		seconds, userID, date,
	)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	return models.DB.Create(&DailyStat{UserID: userID, Date: date, Seconds: seconds}).Error
}

// ListViewLogs 我的足迹，按最近时间倒序；kind 为空表示全部。
func ListViewLogs(userID uint, kind string, limit, offset int) ([]ViewLog, int64, error) {
	q := models.DB.Model(&ViewLog{}).Where("user_id = ?", userID)
	if kind != "" && IsValidViewKind(kind) {
		q = q.Where("kind = ?", kind)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var rows []ViewLog
	err := q.Order("last_at DESC").Limit(limit).Offset(offset).Find(&rows).Error
	return rows, total, err
}

// DeleteViewLog 删除单条足迹（校验归属，避免越权）。
func DeleteViewLog(userID, id uint) error {
	return models.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&ViewLog{}).Error
}

// ClearViewLogs 清空我的足迹；kind 为空表示全部清空。
func ClearViewLogs(userID uint, kind string) error {
	q := models.DB.Where("user_id = ?", userID)
	if kind != "" && IsValidViewKind(kind) {
		q = q.Where("kind = ?", kind)
	}
	return q.Delete(&ViewLog{}).Error
}

// WeekSeconds 近 7 天停留总时长（秒），用于个人中心「本周沉浸 X 分钟」。
func WeekSeconds(userID uint) int {
	var sum int
	since := time.Now().AddDate(0, 0, -6).Format("2006-01-02")
	models.DB.Raw("SELECT COALESCE(SUM(seconds),0) FROM user_daily_stats WHERE user_id = ? AND date >= ?", userID, since).Scan(&sum)
	return sum
}

// DailySeries 近 N 天的活跃序列（含 0），供活跃日历合并展示。
func DailySeries(userID uint, days int) map[string]int64 {
	out := map[string]int64{}
	if userID == 0 || days <= 0 {
		return out
	}
	since := time.Now().AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	var rows []struct {
		D   string
		Cnt int64
	}
	// 浏览量 + 停留行为都算活跃：以 views 为准，纯停留也计入（seconds>0）
	models.DB.Raw(
		"SELECT date AS d, (views + CASE WHEN seconds > 0 THEN 1 ELSE 0 END) AS cnt FROM user_daily_stats WHERE user_id = ? AND date >= ?",
		userID, since,
	).Scan(&rows)
	for _, r := range rows {
		if r.D != "" {
			out[r.D] += r.Cnt
		}
	}
	return out
}
