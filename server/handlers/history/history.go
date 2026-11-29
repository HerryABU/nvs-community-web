// Package history 用户的「足迹」：浏览了什么、看了多久、看到哪一集哪一章。
//
// 设计取舍：
//   - 只记录登录用户。游客没有稳定身份，记录会变成噪音，也不符合最小化收集原则。
//   - 一人一内容一行（upsert）。前台要的是「最近看过什么」，不是全量日志。
//   - 停留时长由前端在离开页面时上报，服务端只做累加与上限保护（见 AddDwell）。
package history

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"nvs-server/handlers/hctx"
	"nvs-server/models"
	blogm "nvs-server/models/blog"
	feedm "nvs-server/models/feed"
	"nvs-server/models/social"
	"nvs-server/utils/infra"
)

// viewWindow 同一内容在这个窗口内重复打开，只刷新时间，不重复记一次「打开」。
// 为什么要窗口：读者在章节间来回翻、视频暂停又播，都不该算新的一次浏览。
const viewWindow = 30 * time.Minute

type trackViewReq struct {
	Kind     string `json:"kind" binding:"required"`
	TargetID uint   `json:"target_id" binding:"required"`
	Chapter  int    `json:"chapter"`
	Progress int    `json:"progress"`
}

type trackDwellReq struct {
	Kind     string `json:"kind" binding:"required"`
	TargetID uint   `json:"target_id" binding:"required"`
	Seconds  int    `json:"seconds"`
	Progress int    `json:"progress"`
	Chapter  int    `json:"chapter"`
}

// ==================== 内部：解析内容快照 ====================

type contentMeta struct {
	Title         string
	Cover         string
	AuthorID      uint
	AuthorName    string
	ChapterTitle  string
	TotalChapters int
	Path          string
	// feedKind 仅短视频域使用：video / music / micro，决定落到哪个详情路由
	feedKind string
}

// resolveMeta 按类型回表取标题/封面/作者。内容不存在返回 nil。
// 为什么不让前端直接传标题：标题可被伪造，足迹列表会变成任意文案的展示位。
func resolveMeta(kind string, id uint, chapter int) *contentMeta {
	m := &contentMeta{}
	switch kind {
	case social.ViewKindNovel:
		var n models.Novel
		if err := models.DB.Select("id, author_id, title, cover_url, total_chapters").
			First(&n, id).Error; err != nil {
			return nil
		}
		m.Title = n.Title
		m.Cover = n.CoverURL
		m.AuthorID = n.AuthorID
		m.TotalChapters = n.TotalChapters
		if chapter > 0 {
			var ch models.Chapter
			if err := models.DB.Select("id, title").Where("novel_id = ? AND chapter_number = ?", id, chapter).
				Limit(1).Find(&ch).Error; err == nil && ch.ID != 0 {
				m.ChapterTitle = ch.Title
			}
			m.Path = "/novel/" + itoa(id) + "/read/" + itoa(uint(chapter))
		} else {
			m.Path = "/novel/" + itoa(id)
		}
	case social.ViewKindBlog:
		var b blogm.AuthorBlog
		if err := models.DB.Select("id, author_id, title, cover_url").
			First(&b, id).Error; err != nil {
			return nil
		}
		m.Title = b.Title
		m.Cover = b.CoverURL
		m.AuthorID = b.AuthorID
		m.Path = "/author/" + itoa(b.AuthorID) + "/blogs/" + itoa(b.ID)
	case social.ViewKindThread:
		var t models.Thread
		if err := models.DB.Select("id, user_id, title").First(&t, id).Error; err != nil {
			return nil
		}
		m.Title = t.Title
		m.AuthorID = t.UserID
		m.Path = "/thread/" + itoa(t.ID)
	case social.ViewKindFeed:
		var p feedm.Post
		if err := models.DB.Select("id, user_id, kind, title, cover_url, images, duration").
			First(&p, id).Error; err != nil {
			return nil
		}
		m.Title = p.Title
		if m.Title == "" {
			m.Title = firstLine(p.Content, 40)
		}
		m.Cover = p.CoverURL
		m.AuthorID = p.UserID
		m.feedKind = p.Kind
		m.Path = feedPath(p.Kind, p.ID, p.Images)
	default:
		return nil
	}
	if m.AuthorID > 0 {
		var u models.User
		if err := models.DB.Select("id, username, nickname").First(&u, m.AuthorID).Error; err == nil {
			m.AuthorName = u.Nickname
			if m.AuthorName == "" {
				m.AuthorName = u.Username
			}
		}
	}
	return m
}

func feedPath(kind string, id uint, imagesJSON string) string {
	switch kind {
	case feedm.KindVideo:
		return "/video/" + itoa(id)
	case feedm.KindMusic:
		return "/music/" + itoa(id)
	}
	// 微文：有图走图片详情，纯文字走微文详情（与前端 postPath 一致）
	if imagesJSON != "" && imagesJSON != "[]" {
		return "/image/" + itoa(id)
	}
	return "/micro/" + itoa(id)
}

func itoa(v uint) string { return strconv.FormatUint(uint64(v), 10) }

func firstLine(s string, max int) string {
	r := []rune(s)
	// 取首个非空行，超过 max 截断加省略号
	line := ""
	for _, ch := range r {
		if ch == '\n' {
			if line != "" {
				break
			}
			continue
		}
		line += string(ch)
		if len([]rune(line)) >= max {
			return line + "…"
		}
	}
	return line
}

// ==================== POST /api/track/view ====================

// TrackView 记录一次浏览：写足迹 + 累加当日活跃。
// 游客调用直接返回 counted=false，不落库也不报错（前端不必判断登录态）。
func TrackView(c *gin.Context) {
	var req trackViewReq
	if err := c.ShouldBindJSON(&req); err != nil || !social.IsValidViewKind(req.Kind) || req.TargetID == 0 {
		infra.BadRequest(c, "参数不完整")
		return
	}
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Success(c, gin.H{"counted": false, "guest": true})
		return
	}
	meta := resolveMeta(req.Kind, req.TargetID, req.Chapter)
	if meta == nil {
		// 内容已删或不存在：静默成功，避免详情页因埋点报错
		infra.Success(c, gin.H{"counted": false})
		return
	}

	now := time.Now()
	prev, err := social.GetViewLog(uid, req.Kind, req.TargetID)
	if err != nil {
		infra.InternalError(c, "记录失败")
		return
	}

	progress := clampPct(req.Progress)
	if req.Kind == social.ViewKindNovel && req.Chapter > 0 && meta.TotalChapters > 0 {
		p := req.Chapter * 100 / meta.TotalChapters
		if p > progress {
			progress = p
		}
	}

	counted := prev == nil || now.Sub(prev.LastAt) > viewWindow

	if prev == nil {
		row := social.ViewLog{
			UserID: uid, Kind: req.Kind, TargetID: req.TargetID,
			Title: meta.Title, Cover: meta.Cover, Path: meta.Path,
			AuthorID: meta.AuthorID, AuthorName: meta.AuthorName,
			Chapter: req.Chapter, ChapterTitle: meta.ChapterTitle,
			Progress: progress, Opens: 1, FirstAt: now, LastAt: now,
		}
		if err := models.DB.Create(&row).Error; err != nil {
			// 并发首行冲突：退化为更新，不影响用户
			_ = models.DB.Model(&social.ViewLog{}).
				Where("user_id = ? AND kind = ? AND target_id = ?", uid, req.Kind, req.TargetID).
				Updates(map[string]interface{}{"last_at": now, "opens": gorm.Expr("opens + 1")}).Error
		}
	} else {
		upd := map[string]interface{}{
			"last_at":     now,
			"title":       meta.Title,
			"cover":       meta.Cover,
			"path":        meta.Path,
			"author_id":   meta.AuthorID,
			"author_name": meta.AuthorName,
		}
		if progress > prev.Progress {
			upd["progress"] = progress
		}
		if req.Chapter > 0 {
			upd["chapter"] = req.Chapter
			upd["chapter_title"] = meta.ChapterTitle
		}
		if counted {
			upd["opens"] = gorm.Expr("opens + 1")
		}
		if err := models.DB.Model(&social.ViewLog{}).Where("id = ?", prev.ID).Updates(upd).Error; err != nil {
			infra.InternalError(c, "记录失败")
			return
		}
	}

	// 当日活跃：读小说额外把作品浏览量补上（此前 novels.view_count 从未自增过）
	if counted {
		_ = social.TouchDaily(uid, now.Format("2006-01-02"), req.Kind, 0)
		if req.Kind == social.ViewKindNovel {
			models.DB.Model(&models.Novel{}).Where("id = ?", req.TargetID).
				UpdateColumn("view_count", gorm.Expr("view_count + 1"))
		}
	}

	infra.Success(c, gin.H{"counted": counted})
}

// ==================== POST /api/track/dwell ====================

// TrackDwell 上报本次停留时长（秒）。前端在离开页面 / 切后台 / 切换章节时调用。
func TrackDwell(c *gin.Context) {
	var req trackDwellReq
	if err := c.ShouldBindJSON(&req); err != nil || !social.IsValidViewKind(req.Kind) || req.TargetID == 0 {
		infra.BadRequest(c, "参数不完整")
		return
	}
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Success(c, gin.H{"saved": false, "guest": true})
		return
	}
	// 小于 3 秒的停留不计（误触 / 秒退），但也不报错
	if req.Seconds < 3 {
		infra.Success(c, gin.H{"saved": false})
		return
	}
	if err := social.AddDwell(uid, req.Kind, req.TargetID, req.Seconds, clampPct(req.Progress)); err != nil {
		infra.InternalError(c, "记录失败")
		return
	}
	if req.Chapter > 0 {
		models.DB.Model(&social.ViewLog{}).
			Where("user_id = ? AND kind = ? AND target_id = ?", uid, req.Kind, req.TargetID).
			Update("chapter", req.Chapter)
	}
	infra.Success(c, gin.H{"saved": true})
}

// ==================== GET /api/me/history ====================

// ListMyHistory 我的足迹（按最近时间倒序，可按类型筛选）。
func ListMyHistory(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "请先登录")
		return
	}
	kind := c.Query("kind")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))

	rows, total, err := social.ListViewLogs(uid, kind, size, (page-1)*size)
	if err != nil {
		infra.InternalError(c, "读取足迹失败")
		return
	}
	infra.Success(c, gin.H{
		"items":        rows,
		"total":        total,
		"page":         page,
		"page_size":    size,
		"week_seconds": social.WeekSeconds(uid),
	})
}

// DeleteHistoryItem DELETE /api/me/history/:id
func DeleteHistoryItem(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "请先登录")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "记录不存在")
		return
	}
	if err := social.DeleteViewLog(uid, uint(id)); err != nil {
		infra.InternalError(c, "删除失败")
		return
	}
	infra.SuccessMessage(c, "已从足迹中移除", nil)
}

// ClearHistory DELETE /api/me/history?kind=
func ClearHistory(c *gin.Context) {
	uid := hctx.CurrentUserID(c)
	if uid == 0 {
		infra.Unauthorized(c, "请先登录")
		return
	}
	if err := social.ClearViewLogs(uid, c.Query("kind")); err != nil {
		infra.InternalError(c, "清空失败")
		return
	}
	infra.SuccessMessage(c, "足迹已清空", nil)
}

func clampPct(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
