package community

import (
	"math"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"nvs-server/models"
	"nvs-server/utils/infra"
)

// 跨类型热榜。
//
// 为什么不用「按时间窗口筛选再排序」：本站内容密度还不高，只算近 24 小时
// 常常一条都没有，热榜会变成空白页。这里改成「全量候选 + 时间衰减」——
// 老内容不会长期霸榜（半衰期到点权重就掉一半），新内容只要有点击就能冒头。

type hotRow struct {
	Kind      string
	ID        uint
	Title     string
	Cover     string
	AuthorID  uint
	Views     int
	Likes     int
	Comments  int
	CreatedAt time.Time
}

type hotItem struct {
	Kind       string  `json:"kind"`
	KindLabel  string  `json:"kind_label"`
	ID         uint    `json:"id"`
	Title      string  `json:"title"`
	Cover      string  `json:"cover"`
	AuthorID   uint    `json:"author_id"`
	AuthorName string  `json:"author_name"`
	Views      int     `json:"views"`
	Likes      int     `json:"likes"`
	Comments   int     `json:"comments"`
	Path       string  `json:"path"`
	Score      float64 `json:"score"`
}

var kindLabels = map[string]string{
	"novel":  "小说",
	"blog":   "博客",
	"thread": "帖子",
	"feed":   "动态",
}

// Hot GET /api/community/hot?period=day|week|month&limit=12
func Hot(c *gin.Context) {
	period := c.DefaultQuery("period", "week")
	halfLifeDays := 7.0
	switch period {
	case "day":
		halfLifeDays = 1
	case "month":
		halfLifeDays = 30
	case "week":
		halfLifeDays = 7
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "12"))
	if limit <= 0 || limit > 50 {
		limit = 12
	}

	const candidate = 40
	rows := make([]hotRow, 0, candidate*4)

	var novels []hotRow
	models.DB.Raw(`SELECT 'novel' AS kind, id, title, cover_url AS cover, author_id,
		view_count AS views, like_count AS likes, 0 AS comments, created_at
		FROM novels WHERE deleted_at IS NULL AND status = 'published'
		ORDER BY (view_count + like_count * 3) DESC LIMIT ?`, candidate).Scan(&novels)
	rows = append(rows, novels...)

	var blogs []hotRow
	models.DB.Raw(`SELECT 'blog' AS kind, id, title, cover_url AS cover, author_id,
		view_count AS views, like_count AS likes, 0 AS comments, created_at
		FROM author_blogs WHERE deleted_at IS NULL
		ORDER BY (view_count + like_count * 3) DESC LIMIT ?`, candidate).Scan(&blogs)
	rows = append(rows, blogs...)

	var threads []hotRow
	models.DB.Raw(`SELECT 'thread' AS kind, id, title, '' AS cover, user_id AS author_id,
		view_count AS views, 0 AS likes, post_count AS comments, created_at
		FROM threads WHERE deleted_at IS NULL
		ORDER BY (view_count + post_count * 3) DESC LIMIT ?`, candidate).Scan(&threads)
	rows = append(rows, threads...)

	var feeds []hotRow
	models.DB.Raw(`SELECT 'feed' AS kind, id, title, cover_url AS cover, user_id AS author_id,
		view_count AS views, like_count AS likes, comment_count AS comments, created_at
		FROM feed_posts WHERE status = 'published'
		ORDER BY (view_count + like_count * 3) DESC LIMIT ?`, candidate).Scan(&feeds)
	rows = append(rows, feeds...)

	if len(rows) == 0 {
		infra.Success(c, gin.H{"period": period, "items": []hotItem{}})
		return
	}

	// 补齐评论数：小说/博客的评论在 comments 表（novel_id / blog_id 两种归属）
	fillComments(rows)

	now := time.Now()
	items := make([]hotItem, 0, len(rows))
	for _, r := range rows {
		age := now.Sub(r.CreatedAt).Hours() / 24
		if age < 0 {
			age = 0
		}
		weight := math.Pow(0.5, age/halfLifeDays)
		score := float64(r.Views+r.Likes*3+r.Comments*5) * weight
		items = append(items, hotItem{
			Kind: r.Kind, KindLabel: kindLabels[r.Kind], ID: r.ID,
			Title: r.Title, Cover: r.Cover, AuthorID: r.AuthorID,
			Views: r.Views, Likes: r.Likes, Comments: r.Comments,
			Path: hotPath(r), Score: math.Round(score*10) / 10,
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].Score > items[j].Score })
	if len(items) > limit {
		items = items[:limit]
	}
	fillAuthorNames(items)

	infra.Success(c, gin.H{"period": period, "items": items})
}

func hotPath(r hotRow) string {
	switch r.Kind {
	case "novel":
		return "/novel/" + uitoa(r.ID)
	case "blog":
		return "/author/" + uitoa(r.AuthorID) + "/blogs/" + uitoa(r.ID)
	case "thread":
		return "/thread/" + uitoa(r.ID)
	default:
		return "/micro/" + uitoa(r.ID)
	}
}

func uitoa(v uint) string { return strconv.FormatUint(uint64(v), 10) }

// fillComments 一次性把小说/博客的评论数补进候选行，避免在循环里逐条查询。
func fillComments(rows []hotRow) {
	novelIdx := map[uint]int{}
	blogIdx := map[uint]int{}
	for i, r := range rows {
		switch r.Kind {
		case "novel":
			novelIdx[r.ID] = i
		case "blog":
			blogIdx[r.ID] = i
		}
	}
	if len(novelIdx) > 0 {
		var out []struct {
			ID  uint
			Cnt int
		}
		models.DB.Raw(`SELECT novel_id AS id, COUNT(*) AS cnt FROM comments
			WHERE deleted_at IS NULL AND novel_id > 0 GROUP BY novel_id`).Scan(&out)
		for _, o := range out {
			if i, ok := novelIdx[o.ID]; ok {
				rows[i].Comments = o.Cnt
			}
		}
	}
	if len(blogIdx) > 0 {
		var out []struct {
			ID  uint
			Cnt int
		}
		models.DB.Raw(`SELECT blog_id AS id, COUNT(*) AS cnt FROM comments
			WHERE deleted_at IS NULL AND blog_id > 0 GROUP BY blog_id`).Scan(&out)
		for _, o := range out {
			if i, ok := blogIdx[o.ID]; ok {
				rows[i].Comments = o.Cnt
			}
		}
	}
}

// fillAuthorNames 批量取作者昵称（一次 IN 查询，避免 N+1）。
func fillAuthorNames(items []hotItem) {
	ids := make([]uint, 0, len(items))
	seen := map[uint]bool{}
	for _, it := range items {
		if it.AuthorID > 0 && !seen[it.AuthorID] {
			seen[it.AuthorID] = true
			ids = append(ids, it.AuthorID)
		}
	}
	if len(ids) == 0 {
		return
	}
	var users []models.User
	models.DB.Select("id, username, nickname").Where("id IN ?", ids).Find(&users)
	name := map[uint]string{}
	for _, u := range users {
		n := u.Nickname
		if n == "" {
			n = u.Username
		}
		name[u.ID] = n
	}
	for i := range items {
		items[i].AuthorName = name[items[i].AuthorID]
	}
}
