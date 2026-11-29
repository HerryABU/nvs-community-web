package community

import (
	"time"

	"github.com/gin-gonic/gin"

	"nvs-server/models"
	"nvs-server/presence"
	"nvs-server/utils/infra"
)

// Pulse GET /api/community/pulse
//
// 首页顶部那一行「此刻的社区」。全部是廉价计数（COUNT + 内存快照），
// 可以放心被每个访客拉一次。返回的字段名就是前端要展示的中文语义。
func Pulse(c *gin.Context) {
	onlineUsers, onlineVisitors := presence.Snapshot()
	today := time.Now().Format("2006-01-02")

	var activeToday, newUsers, newNovels, newBlogs, newThreads, newFeeds, checkins int64
	var totalUsers, totalNovels, totalBlogs, totalThreads, totalFeeds int64

	db := models.DB
	// 今日活跃：有浏览或有时长的人
	db.Raw("SELECT COUNT(DISTINCT user_id) FROM user_daily_stats WHERE date = ? AND (views > 0 OR seconds > 0)", today).Scan(&activeToday)
	// 今日新增
	db.Raw("SELECT COUNT(*) FROM users WHERE date(created_at) = ? AND deleted_at IS NULL", today).Scan(&newUsers)
	db.Raw("SELECT COUNT(*) FROM novels WHERE date(created_at) = ? AND deleted_at IS NULL AND status = 'published'", today).Scan(&newNovels)
	db.Raw("SELECT COUNT(*) FROM author_blogs WHERE date(created_at) = ? AND deleted_at IS NULL", today).Scan(&newBlogs)
	db.Raw("SELECT COUNT(*) FROM threads WHERE date(created_at) = ? AND deleted_at IS NULL", today).Scan(&newThreads)
	db.Raw("SELECT COUNT(*) FROM feed_posts WHERE date(created_at) = ? AND status = 'published'", today).Scan(&newFeeds)
	db.Raw("SELECT COUNT(*) FROM checkin_records WHERE date = ?", today).Scan(&checkins)
	// 站点体量
	db.Raw("SELECT COUNT(*) FROM users WHERE deleted_at IS NULL").Scan(&totalUsers)
	db.Raw("SELECT COUNT(*) FROM novels WHERE deleted_at IS NULL AND status = 'published'").Scan(&totalNovels)
	db.Raw("SELECT COUNT(*) FROM author_blogs WHERE deleted_at IS NULL").Scan(&totalBlogs)
	db.Raw("SELECT COUNT(*) FROM threads WHERE deleted_at IS NULL").Scan(&totalThreads)
	db.Raw("SELECT COUNT(*) FROM feed_posts WHERE status = 'published'").Scan(&totalFeeds)

	infra.Success(c, gin.H{
		"online_users":    onlineUsers,
		"online_visitors": onlineVisitors,
		"online_total":    onlineUsers + onlineVisitors,
		"active_today":    activeToday,
		"new_users":       newUsers,
		"new_contents":    newNovels + newBlogs + newThreads + newFeeds,
		"checkins":        checkins,
		"total_users":     totalUsers,
		"total_contents":  totalNovels + totalBlogs + totalThreads + totalFeeds,
	})
}
