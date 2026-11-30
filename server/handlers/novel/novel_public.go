package novel

import (
	"fmt"
	"net/http"
	"nvs-server/handlers/adminsite"
	"nvs-server/utils/infra"
	"strconv"
	"strings"

	"nvs-server/collab"
	"nvs-server/handlers/gate"
	"nvs-server/handlers/hctx"
	"nvs-server/models"
	"nvs-server/novelindex"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"
	"gorm.io/gorm"
	"nvs-server/models/blog"
	"nvs-server/models/feed"
	searchm "nvs-server/models/search"
	softdel "nvs-server/models/softdel"
)

// 分类列表（从数据库动态读取，不再硬编码）
// 使用 models.GetCategories() 替代

type CreateNovelInput struct {
	Title           string   `json:"title" binding:"required,max=256"`
	Category        string   `json:"category" binding:"max=64"`
	Categories      []string `json:"categories"`
	Tags            string   `json:"tags" binding:"max=4096"`
	Summary         string   `json:"summary" binding:"max=65536"`
	PricePerChapter float64  `json:"price_per_chapter"`
	Status          string   `json:"status"`
	SourceType      string   `json:"source_type"`     // original / reprint
	CreationMethod  string   `json:"creation_method"` // human / ai / human_ai_assisted
	Mode            string   `json:"mode"`            // prose（散文体）/ script（话本气泡体）
	ReadPermission  *string  `json:"read_permission"` // #65 作品级阅读权限等级
	PaidPrice       *int64   `json:"paid_price"`      // #65 paid 等级售价（代币）
	// 评论区开关：默认开启，作者可关闭本作品评论区（含章评）
	CommentsEnabled *bool `json:"comments_enabled"`
	// #76 同人衍生
	DerivativeType           string `json:"derivative_type"`            // ""原创 / site站内同人 / external站外同人
	DerivativeOriginID       uint   `json:"derivative_origin_id"`       // 站内原著 id
	DerivativeExternalSource string `json:"derivative_external_source"` // 站外同人来源标注
}

type UpdateNovelInput struct {
	Title           string   `json:"title" binding:"max=256"`
	Category        string   `json:"category" binding:"max=64"`
	Categories      []string `json:"categories"`
	Tags            string   `json:"tags" binding:"max=4096"`
	Summary         string   `json:"summary" binding:"max=65536"`
	CoverURL        string   `json:"cover_url" binding:"max=512"`
	PricePerChapter float64  `json:"price_per_chapter"`
	Status          string   `json:"status"`
	SourceType      string   `json:"source_type"`     // original / reprint
	CreationMethod  string   `json:"creation_method"` // human / ai / human_ai_assisted
	WallEnabled     *bool    `json:"wall_enabled"`
	WallWarning     *string  `json:"wall_warning"`
	Mode            string   `json:"mode"`            // prose / script
	ReadPermission  *string  `json:"read_permission"` // #65
	PaidPrice       *int64   `json:"paid_price"`      // #65
	// 评论区开关；nil=不修改
	CommentsEnabled *bool `json:"comments_enabled"`
	// #76 同人衍生（空字符串表示不改动）
	DerivativeType           string `json:"derivative_type"`
	DerivativeOriginID       uint   `json:"derivative_origin_id"`
	DerivativeExternalSource string `json:"derivative_external_source"`
}

var htmlSanitizer = bluemonday.UGCPolicy()

// GET /api/novels
func ListNovels(c *gin.Context) {
	// 站级开关：关闭「允许未登录浏览」后，作品列表也不再对匿名开放
	// （否则虽读不到正文，仍可整站枚举书目）
	if !gate.RequireGuestRead(c) {
		return
	}
	// 联邦同步会携带 source_name/source_url 自报身份，此时记录入站连接（谁连了我）
	if c.Query("source_name") != "" || c.Query("source_url") != "" {
		adminsite.RecordInbound(c, "novels")
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	category := c.Query("category")
	search := c.Query("search")
	sortBy := c.DefaultQuery("sort_by", "featured")
	// 白名单校验 sort_by 值，防止 SQL 注入
	if sortBy != "featured" && sortBy != "created_at" && sortBy != "updated_at" {
		sortBy = "featured"
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 20
	}

	novels, total, err := models.GetNovelsSorted(category, search, sortBy, page, pageSize)
	if err != nil {
		infra.InternalError(c, "获取作品列表失败")
		return
	}
	novels, removed := filterListableNovels(c, novels)
	total -= int64(removed)

	// 搜索埋点（F9：搜索热词来源之一）
	if search != "" {
		searchm.RecordSearchQuery(search, hctx.CurrentUserID(c), "novels", int(total))
	}

	infra.Success(c, gin.H{
		"list":      novels,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GET /api/search/authors — 搜索作者（公开）
func SearchAuthors(c *gin.Context) {
	if !gate.RequireGuestSearch(c) {
		return
	}
	search := c.Query("search")
	if search == "" {
		infra.Success(c, gin.H{"list": []models.User{}, "total": 0})
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))

	like := "%" + search + "%"
	var total int64
	query := models.DB.Model(&models.User{}).
		Where("role IN ('author','vip_author')").
		Where("(username LIKE ? OR nickname LIKE ?)", like, like)
	query.Count(&total)

	var users []models.User
	offset := (page - 1) * pageSize
	query.Offset(offset).Limit(pageSize).Order("nickname ASC").Find(&users)
	// 脱敏
	models.SanitizeUserEmails(users)
	// 搜索埋点（F9：搜索热词来源之一）
	searchm.RecordSearchQuery(search, hctx.CurrentUserID(c), "authors", int(total))
	infra.Success(c, gin.H{"list": users, "total": total})
}

// GET /api/search — 统一搜索（公开）：作品 / 作者 / 博客 / HTML 扩展 / 专栏 / 话题 / 论坛
func UnifiedSearch(c *gin.Context) {
	// 站级开关：关闭「允许未登录搜索」后匿名用户不能调搜索
	if !gate.RequireGuestSearch(c) {
		return
	}
	q := strings.TrimSpace(c.Query("q"))
	if q == "" {
		infra.Success(c, gin.H{"q": "", "novels": []models.Novel{}, "authors": []models.User{}, "blogs": []blog.AuthorBlog{}, "htmls": []softdel.UserHTML{}})
		return
	}
	like := "%" + q + "%"
	const limit = 10

	// 1) 作品：书名 / 简介 / tag / 作者名
	var novels []models.Novel
	models.DB.Model(&models.Novel{}).Where("status = ?", "published").
		Joins("LEFT JOIN users ON users.id = novels.author_id").
		Where("(novels.title LIKE ? OR novels.summary LIKE ? OR novels.tags LIKE ? OR users.nickname LIKE ? OR users.username LIKE ?)",
			like, like, like, like, like).
		Preload("Author").Order("novels.updated_at DESC").Limit(limit).Find(&novels)

	// 2) 作者：用户名 / 昵称
	var authors []models.User
	models.DB.Model(&models.User{}).Where("role IN ('author','vip_author')").
		Where("(username LIKE ? OR nickname LIKE ?)", like, like).
		Order("nickname ASC").Limit(limit).Find(&authors)
	models.SanitizeUserEmails(authors)

	// 3) 博客：标题 / 摘要（含关键词）
	var blogs []blog.AuthorBlog
	models.DB.Model(&blog.AuthorBlog{}).
		Where("(title LIKE ? OR summary LIKE ?)", like, like).
		Preload("Author").Order("created_at DESC").Limit(limit).Find(&blogs)
	for i := range blogs {
		if blogs[i].Author != nil {
			blogs[i].Author.Email = ""
		}
	}

	// 4) HTML 扩展应用：名称 / 描述 / 项目名（仅公开且已审查）
	var htmls []softdel.UserHTML
	models.DB.Model(&softdel.UserHTML{}).
		Where("(name LIKE ? OR description LIKE ? OR project_name LIKE ?) AND is_public = ? AND review_status = ?",
			like, like, like, true, "approved").
		Preload("User").Order("created_at DESC").Limit(limit).Find(&htmls)

	// 5) 专栏（博客分类）：分类名（仅已公开 approved 分类）
	type categoryHit struct {
		ID          uint   `json:"id"`
		Name        string `json:"name"`
		FullName    string `json:"full_name"`
		CreatorID   uint   `json:"created_by"`
		CreatorName string `json:"creator_name"`
		BlogCount   int64  `json:"blog_count"`
	}
	var cats []blog.BlogCategory
	models.DB.Model(&blog.BlogCategory{}).Where("status = ? AND name LIKE ?", "approved", like).
		Order("id ASC").Limit(limit).Find(&cats)
	categories := make([]categoryHit, 0, len(cats))
	for _, c := range cats {
		hit := categoryHit{
			ID: c.ID, Name: c.Name,
			FullName:  blog.GetBlogCategoryName(c.ID),
			CreatorID: c.CreatedBy,
		}
		models.DB.Model(&blog.AuthorBlog{}).Where("category_id = ?", c.ID).Count(&hit.BlogCount)
		if c.CreatedBy > 0 {
			if u, err := models.GetUserByID(c.CreatedBy); err == nil && u != nil {
				hit.CreatorName = u.Nickname
				if hit.CreatorName == "" {
					hit.CreatorName = u.Username
				}
			}
		}
		categories = append(categories, hit)
	}

	// 6) 话题：话题名 / 描述
	var topics []blog.BlogTopic
	models.DB.Model(&blog.BlogTopic{}).Where("name LIKE ? OR description LIKE ?", like, like).
		Order("id ASC").Limit(limit).Find(&topics)

	// 7) 论坛：名称 / 描述（公开论坛）
	var forums []models.Forum
	models.DB.Model(&models.Forum{}).
		Where("(name LIKE ? OR description LIKE ?) AND is_public = ?", like, like, true).
		Order("thread_count DESC").Limit(limit).Find(&forums)

	// 8) 帖子：标题 / 正文（只搜公开且已过审、非加密非敏感区的版块，
	//    与首页「最新帖」同一套可见性判定，避免搜出本该进不去的内容）
	var threads []models.Thread
	models.DB.Model(&models.Thread{}).
		Joins("JOIN forums ON forums.id = threads.forum_id").
		Where("forums.password_hash = ? AND forums.review_status = ?", "", "approved").
		Where("forums.type != ? OR forums.is_public = ?", "custom", true).
		Where("forums.type != ?", "sensitive").
		Where("forums.deleted_at IS NULL").
		Where("(threads.title LIKE ? OR threads.content LIKE ?)", like, like).
		Preload("User").Preload("Forum").
		Order("threads.created_at DESC").Limit(limit).Find(&threads)
	for i := range threads {
		if threads[i].User != nil {
			threads[i].User.Email = ""
		}
	}

	// 9) 动态：正文 / 标题 / 标签（只看已发布的）
	var posts []feed.Post
	models.DB.Model(&feed.Post{}).Where("status = ?", "published").
		Where("(content LIKE ? OR title LIKE ? OR tags LIKE ?)", like, like, like).
		Order("created_at DESC").Limit(limit).Find(&posts)

	// 搜索埋点（F9：搜索热词主入口；粗略命中数 = 各分区结果条数之和）
	hitCount := len(novels) + len(authors) + len(blogs) + len(htmls) +
		len(categories) + len(topics) + len(forums) + len(threads) + len(posts)
	searchm.RecordSearchQuery(q, hctx.CurrentUserID(c), "unified", hitCount)

	infra.Success(c, gin.H{
		"q": q, "novels": novels, "authors": authors, "blogs": blogs, "htmls": htmls,
		"categories": categories, "topics": topics, "forums": forums,
		"threads": threads, "posts": posts,
	})
}

// GET /api/novels/:id/index.json
// 从库内副本取章节清单：纯数据库模式下没有静态文件，读者端走这个端点。
// 老数据若还没有库内副本，按 DB 章节现场重建一次（之后就有副本了）。
func GetNovelIndex(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		infra.BadRequest(c, "作品编号不正确")
		return
	}
	buf, ok := novelindex.Load(uint(id))
	if !ok {
		var n models.Novel
		if models.DB == nil || models.DB.First(&n, uint(id)).Error != nil {
			infra.NotFound(c, "作品不存在")
			return
		}
		buf = novelindex.Write(n.AuthorID, n.ID, n.Title)
	}
	if len(buf) == 0 {
		infra.InternalError(c, "生成章节清单失败")
		return
	}
	c.Data(http.StatusOK, "application/json; charset=utf-8", buf)
}

// GET /api/novels/:id
func GetNovel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		infra.BadRequest(c, "作品编号不正确")
		return
	}

	novel, err := models.GetNovelByID(uint(id))
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			infra.NotFound(c, "作品不存在")
			return
		}
		infra.InternalError(c, "获取作品失败")
		return
	}

	// 🔒 访客查看门禁（3.1/3.2/3.3）：匿名且需登录/作者上锁时拒绝，登录后可正常查看与爬取
	isLogin := hctx.CurrentUserID(c) != 0
	if !guardNovelPermission(c, novel) {
		return
	}
	access := ResolveNovelAccess(novel, isLogin, hctx.CurrentUserRole(c))
	if access.RequiresLogin && !isLogin {
		infra.Unauthorized(c, "该作品需登录后查看")
		return
	}
	if access.IsTrial {
		access.TrialLimit = ComputeTrialLimit(novel.TotalChapters)
	}

	infra.Success(c, NovelView{
		Novel:         *novel,
		RequiresLogin: access.RequiresLogin,
		IsTrial:       access.IsTrial,
		TrialLimit:    access.TrialLimit,
		Byline:        collab.Byline(novel.ID),
	})
}

// GET /api/novels/:id/likes — 点赞数 + 当前用户是否已点赞
func GetNovelLikes(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "作品编号不正确")
		return
	}
	userID := hctx.CurrentUserID(c)
	var count int64
	models.DB.Model(&models.NovelLike{}).Where("novel_id = ?", id).Count(&count)
	infra.Success(c, gin.H{
		"count": count,
		"liked": models.UserLikedNovel(uint(id), userID),
	})
}

// POST /api/novels/:id/like — 点赞/取消点赞（toggle）
func ToggleNovelLike(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	if userID == 0 {
		infra.Unauthorized(c, "请先登录")
		return
	}
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "作品编号不正确")
		return
	}
	novel, err := models.GetNovelByID(uint(id))
	if err != nil {
		infra.NotFound(c, "作品不存在")
		return
	}
	liked, err := models.ToggleNovelLike(novel.ID, userID)
	if err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	var count int64
	models.DB.Model(&models.NovelLike{}).Where("novel_id = ?", novel.ID).Count(&count)
	infra.Success(c, gin.H{"liked": liked, "count": count})
}

// GET /api/categories
func ListCategories(c *gin.Context) {
	infra.Success(c, models.GetCategories())
}

// GET /api/categories/stats — 每个分类的作品数 + 前3部预览
func ListCategoryStats(c *gin.Context) {
	cats := models.GetCategories()
	result := make([]gin.H, 0, len(cats))
	for _, cat := range cats {
		novels, total, err := models.GetNovelsSorted(cat, "", "featured", 1, 3)
		if err != nil {
			continue
		}
		result = append(result, gin.H{
			"name":        cat,
			"novel_count": total,
			"novels":      novels,
		})
	}
	infra.Success(c, result)
}

// RedirectNovelReader 小说阅读路径301重定向
// /novel/:id/read/:chapter → /author/:authorId/novel/:id/read/:chapter
func RedirectNovelReader(c *gin.Context) {
	novelIDStr := c.Param("id")
	chapter := c.Param("chapter")

	// 如果参数为空，尝试从路径直接解析
	if novelIDStr == "" || chapter == "" {
		// Gin 可能没有正确解析参数，回退到手动解析
		path := c.Request.URL.Path
		// /novel/{id}/read/{chapter}
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) >= 4 && parts[0] == "novel" && parts[2] == "read" {
			novelIDStr = parts[1]
			chapter = parts[3]
		}
	}

	authorID := uint(0)
	if nid, err := strconv.ParseUint(novelIDStr, 10, 64); err == nil && nid > 0 {
		if novel, err := models.GetNovelByID(uint(nid)); err == nil {
			authorID = novel.AuthorID
		}
	}

	target := fmt.Sprintf("/author/%d/novel/%s/read/%s", authorID, novelIDStr, chapter)
	c.Header("Location", target)
	c.Status(301)
	c.Abort()
}

// RedirectNovelDetail 作品详情路径301重定向
// /novel/:id → /author/:authorId/novel/:id
func RedirectNovelDetail(c *gin.Context) {
	novelIDStr := c.Param("id")
	authorID := uint(0)
	if nid, err := strconv.ParseUint(novelIDStr, 10, 64); err == nil && nid > 0 {
		if novel, err := models.GetNovelByID(uint(nid)); err == nil {
			authorID = novel.AuthorID
		}
	}
	target := fmt.Sprintf("/author/%d/novel/%s", authorID, novelIDStr)
	c.Header("Location", target)
	c.Status(301)
	c.Abort()
}
