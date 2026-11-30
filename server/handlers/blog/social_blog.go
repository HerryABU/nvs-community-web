package blog

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"nvs-server/utils/infra"
	"nvs-server/utils/sanitize"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"nvs-server/config"
	"nvs-server/contentstore"
	"nvs-server/handlers/auth"
	"nvs-server/handlers/badword"
	datahandler "nvs-server/handlers/data"
	"nvs-server/handlers/hctx"
	"nvs-server/handlers/publish"
	readpermh "nvs-server/handlers/readperm"
	"nvs-server/models"
	"nvs-server/moderation"
	"nvs-server/readperm"
	"nvs-server/security"

	"github.com/gin-gonic/gin"
	aihub "nvs-server/models/aihub"
	apikey "nvs-server/models/apikey"
	blogm "nvs-server/models/blog"
	quota "nvs-server/models/quota"
)

// ============ 阅读权限（#65） ============

// guardBlogPermission 博客详情 / 正文的作品级阅读权限闸门。
// 必须在读取正文文件之前调用，否则受限内容会被写进 HTTP 响应。
func guardBlogPermission(c *gin.Context, b *blogm.AuthorBlog) bool {
	actor := readperm.NewActor(hctx.CurrentUserID(c), hctx.CurrentUserRole(c))
	d := readperm.Check(actor, readperm.BlogContent(b.ID, b.AuthorID, b.ReadPermission, b.PaidPrice))
	if d.Allowed {
		return true
	}
	readpermh.WriteDeny(c, d)
	return false
}

// filterListableBlogs 列表页剔除当前访问者无权列出的私密博客。
// 其余等级（登录 / 粉丝 / VIP / 付费）只在列表展示标题与摘要，正文由
// guardBlogPermission 拦截 —— 这与付费内容的常规展示方式一致。
// 返回过滤后的切片与被剔除条数，调用方据此修正 total。
func filterListableBlogs(c *gin.Context, blogs []blogm.AuthorBlog) ([]blogm.AuthorBlog, int) {
	actor := readperm.NewActor(hctx.CurrentUserID(c), hctx.CurrentUserRole(c))
	out := make([]blogm.AuthorBlog, 0, len(blogs))
	removed := 0
	for i := range blogs {
		b := &blogs[i]
		if b.ReadPermission == readperm.LevelPrivate {
			d := readperm.Check(actor, readperm.BlogContent(b.ID, b.AuthorID, b.ReadPermission, b.PaidPrice))
			if !d.Allowed {
				removed++
				continue
			}
		}
		out = append(out, *b)
	}
	return out, removed
}

// applyBlogPermissionInput 校验并写入博客阅读权限（#65）。
// updates 为 nil 时表示创建流程（整行 Create），否则同步写入 updates map。
func applyBlogPermissionInput(c *gin.Context, b *blogm.AuthorBlog, updates map[string]interface{}, perm *string, price *int64) bool {
	if perm == nil && price == nil {
		return true
	}
	level := b.ReadPermission
	if perm != nil {
		level = *perm
	}
	p := b.PaidPrice
	if price != nil {
		p = *price
	}
	if err := readperm.ValidateSelection(level, p); err != nil {
		infra.BadRequest(c, err.Error())
		return false
	}
	b.ReadPermission = level
	b.PaidPrice = p
	if updates != nil {
		updates["read_permission"] = level
		updates["paid_price"] = p
	}
	return true
}

// ============ 作者博客 ============

// 博客文件存储根目录：data/blogs
func blogDataDir() string {
	return filepath.Join(filepath.Dir(config.NovelDataDir), "blogs")
}

func computeBlogHash(content string) string {
	h := sha256.Sum256([]byte(content))
	return hex.EncodeToString(h[:])
}

type CreateBlogInput struct {
	Title      string   `json:"title" binding:"required,max=256"`
	Content    string   `json:"content" binding:"required"`
	Summary    string   `json:"summary"`
	CategoryID uint     `json:"category_id"`
	Tags       []string `json:"tags"`   // 博客标签（#tag）
	Topics     []string `json:"topics"` // 博客话题（#话题）
	// AI 辅助生成标识（176 号令）：作者在编辑器用过 AI 且未全部改写时置 true
	AiAssisted bool   `json:"ai_assisted"`
	AiModel    string `json:"ai_model"`
	// #65 作品级阅读权限（等级集合由站长在后台配置）
	ReadPermission *string `json:"read_permission"`
	PaidPrice      *int64  `json:"paid_price"`
	// 评论区开关：默认开启，作者可关闭本文评论区
	CommentsEnabled *bool `json:"comments_enabled"`
	// 封面图（头图）URL：仅允许站内上传路径 /uploads/images/…
	CoverURL string `json:"cover_url" binding:"max=512"`
}

type UpdateBlogInput struct {
	Title      string   `json:"title"`
	Content    string   `json:"content"`
	Summary    string   `json:"summary"`
	IsPinned   *bool    `json:"is_pinned"`
	CategoryID *uint    `json:"category_id"`
	AiAssisted bool     `json:"ai_assisted"`
	AiModel    string   `json:"ai_model"`
	Tags       []string `json:"tags"`   // 博客标签（#tag），null=不修改
	Topics     []string `json:"topics"` // 博客话题（#话题），null=不修改
	// #65 作品级阅读权限；null=不修改
	ReadPermission *string `json:"read_permission"`
	PaidPrice      *int64  `json:"paid_price"`
	// 评论区开关；null=不修改
	CommentsEnabled *bool `json:"comments_enabled"`
	// 封面图（头图）URL；空字符串表示不改动
	CoverURL string `json:"cover_url" binding:"max=512"`
}

// POST /api/blogs/import/batch — 批量导入博客（multipart，每个文件一篇博客，标题取文件名去扩展名）
func ImportBlogs(c *gin.Context) {
	userID := hctx.CurrentUserID(c)

	form, err := c.MultipartForm()
	if err != nil {
		infra.BadRequest(c, "请上传文件")
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		infra.BadRequest(c, "请至少上传一个文件")
		return
	}
	// 目标分类（可选）：导入后自动归入该分类（CSDN 式：导入时可指定专栏）
	categoryID, _ := strconv.ParseUint(c.PostForm("category_id"), 10, 64)
	if categoryID > 0 {
		var cat blogm.BlogCategory
		if err := models.DB.First(&cat, categoryID).Error; err != nil {
			infra.BadRequest(c, "目标分类不存在")
			return
		}
	}

	authorDir := filepath.Join(blogDataDir(), fmt.Sprintf("%d", userID))
	os.MkdirAll(authorDir, 0755)

	created := make([]gin.H, 0, len(files))
	createdIDs := make([]uint, 0, len(files))
	skipped := 0
	for _, fh := range files {
		f, err := fh.Open()
		if err != nil {
			skipped++
			continue
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			skipped++
			continue
		}
		content, err := datahandler.ReadImportContent(data, fh.Filename)
		if err != nil {
			skipped++
			continue
		}
		content = strings.TrimSpace(content)
		if content == "" {
			skipped++
			continue
		}

		title := security.SanitizePlainText(datahandler.StripExt(fh.Filename))
		if title == "" {
			title = "未命名博客"
		}
		content = security.SanitizeUserContent(content)
		raw := content
		content, badHits := badword.ProcessBadWords(raw, "blog")
		summary := ""
		if len(content) > 120 {
			runes := []rune(content)
			summary = string(runes[:120])
		}

		blog := &blogm.AuthorBlog{
			AuthorID: userID,
			Title:    title,
			Summary:  summary,
		}
		if err := blogm.CreateBlog(blog); err != nil {
			skipped++
			continue
		}
		// 违禁词 mark 动作命中 → 写入待审标记记录
		badword.FlagBadWords(badHits, "blog", blog.ID, userID, raw, title)
		contentPath := filepath.Join(authorDir, fmt.Sprintf("%d.md", blog.ID))
		if err := contentstore.Put(contentstore.RefBlog, blog.ID, contentPath, content); err != nil {
			skipped++
			continue
		}
		contentHash := computeBlogHash(content)
		models.DB.Model(blog).Updates(map[string]interface{}{
			"content_path": filepath.ToSlash(contentPath),
			"content_hash": contentHash,
		})
		if categoryID > 0 {
			models.DB.Model(blog).Update("category_id", categoryID)
			blog.CategoryID = uint(categoryID)
		}
		created = append(created, gin.H{
			"id":      blog.ID,
			"title":   title,
			"summary": summary,
			"words":   len([]rune(content)),
		})
		createdIDs = append(createdIDs, blog.ID)
	}

	if len(created) == 0 {
		infra.BadRequest(c, "未能从上传文件中解析出任何博客内容")
		return
	}
	infra.Success(c, gin.H{
		"count":       len(created),
		"skipped":     skipped,
		"created":     created,
		"created_ids": createdIDs,
		"category_id": categoryID,
		"message":     fmt.Sprintf("成功导入 %d 篇博客", len(created)),
	})
}

// POST /api/blogs — 创建博客
func CreateBlog(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	// 未成年保护门禁（strict 模式下未成年人不可发布作品）
	if auth.CheckMinorPublishRestricted(c) {
		return
	}
	var req CreateBlogInput
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请填写博客标题和内容")
		return
	}

	// 净化内容（XSS + 违禁词库 + 话题维度：作者填的 #话题 决定黑话语境）
	raw := security.SanitizeUserContent(req.Content)
	content, badHits := badword.ProcessBadWordsWithTopics(raw, "blog", req.Topics...)
	title := security.SanitizePlainText(req.Title)
	summary := security.SanitizePlainText(req.Summary)

	// 每日发文限额预检（§13.4；后台关闭时不生效）
	blogWords := len([]rune(content))
	if !publish.EnforceDailyPublish(c, quota.PublishKindBlog, blogWords) {
		return
	}

	// 先创建数据库记录获取 ID
	blog := &blogm.AuthorBlog{
		AuthorID:        userID,
		Title:           title,
		Summary:         summary,
		CoverURL:        req.CoverURL,
		CommentsEnabled: req.CommentsEnabled == nil || *req.CommentsEnabled,
	}
	if !applyBlogPermissionInput(c, blog, nil, req.ReadPermission, req.PaidPrice) {
		return
	}
	if req.CategoryID > 0 {
		var cat blogm.BlogCategory
		if err := models.DB.First(&cat, req.CategoryID).Error; err == nil {
			blog.CategoryID = req.CategoryID
		}
	}
	if err := blogm.CreateBlog(blog); err != nil {
		infra.InternalError(c, "创建失败")
		return
	}
	// 发布流水记账（计入每日发文限额）
	quota.RecordPublish(userID, quota.PublishKindBlog, blog.ID, blogWords)

	// 违禁词 mark 动作命中 → 写入待审标记记录
	badword.FlagBadWords(badHits, "blog", blog.ID, userID, raw, blog.Title)

	// AI 生成内容标识（合规）
	if req.AiAssisted {
		_ = aihub.MarkAiContent(aihub.AiMarkBlog, blog.ID, req.AiModel)
	}

	// 写入文件系统
	authorDir := filepath.Join(blogDataDir(), fmt.Sprintf("%d", userID))
	os.MkdirAll(authorDir, 0755)
	contentPath := filepath.Join(authorDir, fmt.Sprintf("%d.md", blog.ID))
	if err := contentstore.Put(contentstore.RefBlog, blog.ID, contentPath, content); err != nil {
		infra.InternalError(c, "写入内容失败")
		return
	}

	// 更新路径和哈希到数据库（存库统一正斜杠，跨平台可移植）
	contentHash := computeBlogHash(content)
	models.DB.Model(blog).Updates(map[string]interface{}{
		"content_path": filepath.ToSlash(contentPath),
		"content_hash": contentHash,
	})
	blog.ContentPath = filepath.ToSlash(contentPath)
	blog.ContentHash = contentHash
	blog.Content = content
	blog.Category = blogm.GetBlogCategoryName(blog.CategoryID)
	// AI 内容审核（博客发布时送检，链路逻辑见 moderation.ReviewOnWrite，开关来自后台配置）
	go moderation.ReviewOnWrite(moderation.ScopeBlog, blog.ID)
	// 同步标签（去重/去#前缀）
	if len(req.Tags) > 0 {
		if err := blogm.SyncBlogTags(blog.ID, req.Tags); err == nil {
			blog.Tags = blogm.GetBlogTags(blog.ID)
		}
	}
	// 同步话题（#话题）
	if len(req.Topics) > 0 {
		if err := blogm.SyncBlogTopics(blog.ID, req.Topics); err == nil {
			blog.Topics = blogm.GetBlogTopics(blog.ID)
		}
	}

	infra.Success(c, blog)
}

// 辅助：从文件系统加载博客内容
func loadBlogContent(blog *blogm.AuthorBlog) {
	path := ""
	if blog.ContentPath != "" {
		path = sanitize.ResolveContentPath(blog.ContentPath)
	}
	// 混合模式优先文件，纯数据库模式走 ContentBlob
	text, err := contentstore.Get(contentstore.RefBlog, blog.ID, path)
	if err == nil {
		blog.Content = text
	}
}

// GET /api/blogs — 公开博客列表（支持分类过滤：category_id，传一级分类则包含其下二级）
func ListPublicBlogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "12"))
	categoryID, _ := strconv.ParseUint(c.DefaultQuery("category_id", "0"), 10, 64)
	tag := strings.TrimSpace(c.DefaultQuery("tag", ""))

	var blogs []blogm.AuthorBlog
	var total int64
	var err error
	if tag != "" {
		// 按标签筛选
		ids, e := blogm.GetBlogIDsByTag(tag)
		if e != nil {
			infra.InternalError(c, "查询失败")
			return
		}
		if len(ids) == 0 {
			infra.Success(c, gin.H{"list": []blogm.AuthorBlog{}, "total": 0})
			return
		}
		blogs, total, err = blogm.ListBlogsByIDs(ids, uint(categoryID), page, pageSize)
	} else {
		blogs, total, err = blogm.ListAllBlogs(uint(categoryID), page, pageSize)
	}
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	blogs, removed := filterListableBlogs(c, blogs)
	total -= int64(removed)
	FillBlogCategories(blogs)
	blogm.FillBlogTags(blogs)
	blogm.FillBlogTopics(blogs)
	infra.Success(c, gin.H{"list": blogs, "total": total})
}

// GET /api/blog-tags — 全站标签云（按文章数降序）
func ListBlogTags(c *gin.Context) {
	cloud := blogm.GetBlogTagCloud(30)
	infra.Success(c, cloud)
}

// GET /api/blogs/:id — 获取博客详情
func GetBlog(c *gin.Context) {
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	blog, err := blogm.GetBlogByID(uint(id))
	if err != nil {
		infra.NotFound(c, "博客不存在")
		return
	}
	if !guardBlogPermission(c, blog) {
		return
	}
	loadBlogContent(blog)
	blogm.IncrementBlogView(uint(id))
	blog.Category = blogm.GetBlogCategoryName(blog.CategoryID)
	blog.Tags = blogm.GetBlogTags(blog.ID)
	blog.Topics = blogm.GetBlogTopics(blog.ID)
	if blog.Author != nil {
		blog.Author.Email = ""
	}
	infra.Success(c, blog)
}

// GET /api/author/:id/blogs/:blogId — 获取某作者的某篇博客详情（独立 URL）
// :id 兼容数字主键 id 与用户名（username）
func GetAuthorBlog(c *gin.Context) {
	author, err := apikey.ResolveUserKey(c.Param("id"))
	if err != nil || author == nil {
		infra.NotFound(c, "作者不存在")
		return
	}
	blogID, err := strconv.ParseUint(c.Param("blogId"), 10, 64)
	if err != nil || blogID == 0 {
		infra.BadRequest(c, "博客编号不正确")
		return
	}

	blog, err := blogm.GetBlogByID(uint(blogID))
	if err != nil || blog.AuthorID != author.ID {
		infra.NotFound(c, "博客不存在")
		return
	}
	if !guardBlogPermission(c, blog) {
		return
	}

	loadBlogContent(blog)
	blogm.IncrementBlogView(uint(blogID))
	blog.Category = blogm.GetBlogCategoryName(blog.CategoryID)
	blog.Tags = blogm.GetBlogTags(blog.ID)
	blog.Topics = blogm.GetBlogTopics(blog.ID)
	if blog.Author != nil {
		blog.Author.Email = ""
	}
	infra.Success(c, blog)
}

// GET /api/author/:id/blogs — 获取某作者的博客列表（支持 category_id 筛选）
func ListAuthorBlogs(c *gin.Context) {
	// :id 兼容数字主键 id 与用户名（username）
	author, err := apikey.ResolveUserKey(c.Param("id"))
	if err != nil || author == nil {
		infra.NotFound(c, "作者不存在")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	// category_id：缺省=全部；"0"=未分类；>0=该分类
	// exclude_category_id：>0 时排除该分类（"新增到分类"视图）
	var cid *uint
	if catStr := c.Query("category_id"); catStr != "" {
		if v, err := strconv.ParseUint(catStr, 10, 64); err == nil {
			u := uint(v)
			cid = &u
		}
	}
	excludeID, _ := strconv.ParseUint(c.DefaultQuery("exclude_category_id", "0"), 10, 64)

	blogs, total, err := blogm.GetBlogsByAuthorFilter(author.ID, cid, uint(excludeID), page, 10)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	blogs, removed := filterListableBlogs(c, blogs)
	total -= int64(removed)
	FillBlogCategories(blogs)
	for i := range blogs {
		if blogs[i].Author != nil {
			blogs[i].Author.Email = ""
		}
	}
	blogm.FillBlogTags(blogs)
	blogm.FillBlogTopics(blogs)
	infra.Success(c, gin.H{"list": blogs, "total": total})
}

// PUT /api/blogs/:id — 更新博客
func UpdateBlog(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	blog, err := blogm.GetBlogByID(uint(id))
	if err != nil || blog.AuthorID != userID {
		infra.Forbidden(c, "无权编辑此博客")
		return
	}

	var req UpdateBlogInput
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}

	updates := map[string]interface{}{}
	if req.Title != "" {
		blog.Title = security.SanitizePlainText(req.Title)
		updates["title"] = blog.Title
	}
	if req.Content != "" {
		content := security.SanitizeUserContent(req.Content)
		raw := content
		var badHits []security.BadWordHit
		content, badHits = badword.ProcessBadWordsWithTopics(raw, "blog", req.Topics...)
		{
			path := ""
			if blog.ContentPath != "" {
				path = sanitize.ResolveContentPath(blog.ContentPath)
			}
			_ = contentstore.Put(contentstore.RefBlog, blog.ID, path, content)
		}
		contentHash := computeBlogHash(content)
		blog.ContentHash = contentHash
		updates["content_hash"] = contentHash
		// 违禁词 mark 动作命中 → 写入待审标记记录
		badword.FlagBadWords(badHits, "blog", blog.ID, userID, raw, blog.Title)
	}
	if req.Summary != "" {
		blog.Summary = security.SanitizePlainText(req.Summary)
		updates["summary"] = blog.Summary
	}
	if req.IsPinned != nil {
		blog.IsPinned = *req.IsPinned
		updates["is_pinned"] = *req.IsPinned
	}
	if req.CategoryID != nil {
		cid := *req.CategoryID
		if cid > 0 {
			var cat blogm.BlogCategory
			if err := models.DB.First(&cat, cid).Error; err != nil {
				infra.BadRequest(c, "分类不存在")
				return
			}
		}
		blog.CategoryID = cid
		updates["category_id"] = cid
	}
	if !applyBlogPermissionInput(c, blog, updates, req.ReadPermission, req.PaidPrice) {
		return
	}
	// 评论区开关：仅当请求显式携带 comments_enabled 字段时同步（null 表示不修改）
	if req.CommentsEnabled != nil {
		blog.CommentsEnabled = *req.CommentsEnabled
		updates["comments_enabled"] = *req.CommentsEnabled
	}
	// 封面图：空字符串表示不改动（仅当显式传非空时才更新）
	if req.CoverURL != "" {
		blog.CoverURL = req.CoverURL
		updates["cover_url"] = req.CoverURL
	}
	// 标签：仅当请求显式携带 tags 字段时同步（null 表示不修改）
	if req.Tags != nil {
		if err := blogm.SyncBlogTags(blog.ID, req.Tags); err != nil {
			infra.InternalError(c, "标签保存失败")
			return
		}
	}
	// 话题：仅当请求显式携带 topics 字段时同步
	if req.Topics != nil {
		if err := blogm.SyncBlogTopics(blog.ID, req.Topics); err != nil {
			infra.InternalError(c, "话题保存失败")
			return
		}
	}

	if len(updates) > 0 {
		if err := models.DB.Model(blog).Updates(updates).Error; err != nil {
			infra.InternalError(c, "更新失败")
			return
		}
	}
	// AI 内容审核（博客内容被更新后送检，开关来自后台配置）
	if req.Content != "" {
		go moderation.ReviewOnWrite(moderation.ScopeBlog, blog.ID)
	}

	loadBlogContent(blog)
	blog.Category = blogm.GetBlogCategoryName(blog.CategoryID)
	blog.Tags = blogm.GetBlogTags(blog.ID)
	blog.Topics = blogm.GetBlogTopics(blog.ID)
	infra.Success(c, blog)
}

// DELETE /api/blogs/:id — 删除博客
func DeleteBlog(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)

	blog, err := blogm.GetBlogByID(uint(id))
	if err != nil || blog.AuthorID != userID {
		infra.Forbidden(c, "无权删除此博客")
		return
	}

	// 合规留存：软删除，保留正文文件（不物理移除），审计可追溯原始内容
	if err := blogm.DeleteBlog(uint(id)); err != nil {
		infra.InternalError(c, "删除失败")
		return
	}

	// 标记为「用户自删」（区别于管理员封禁：deleted_by='admin'），回收站据此区分
	_ = models.DB.Unscoped().Model(&blogm.AuthorBlog{}).Where("id = ?", id).Update("deleted_by", "user")
	infra.Success(c, gin.H{"message": "已删除"})
}

// BatchSetBlogCategory POST /api/blogs/batch-category — 批量设置博客分类（CSDN 式批量操作）
// body: { ids: [1,2,3], category_id: 5 }（category_id=0 表示移出到未分类）
func BatchSetBlogCategory(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var req struct {
		IDs        []uint `json:"ids" binding:"required"`
		CategoryID uint   `json:"category_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		infra.BadRequest(c, "请选择要操作的博客")
		return
	}
	if len(req.IDs) > 200 {
		infra.BadRequest(c, "单次最多操作 200 篇")
		return
	}
	// 校验归属：只能操作自己的博客
	var cnt int64
	models.DB.Model(&blogm.AuthorBlog{}).
		Where("id IN ? AND author_id = ?", req.IDs, userID).Count(&cnt)
	if cnt != int64(len(req.IDs)) {
		infra.Forbidden(c, "存在无权操作的博客")
		return
	}
	if req.CategoryID > 0 {
		var cat blogm.BlogCategory
		if err := models.DB.First(&cat, req.CategoryID).Error; err != nil {
			infra.BadRequest(c, "分类不存在")
			return
		}
	}
	if err := models.DB.Model(&blogm.AuthorBlog{}).
		Where("id IN ?", req.IDs).Update("category_id", req.CategoryID).Error; err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.Success(c, gin.H{"updated": len(req.IDs), "category_id": req.CategoryID})
}
