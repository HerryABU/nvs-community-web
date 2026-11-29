package blog

import (
	"nvs-server/models"
	"time"

	"gorm.io/gorm"
)

// AuthorBlog 作者博客文章
type AuthorBlog struct {
	ID            uint   `gorm:"primaryKey" json:"id"`
	AuthorID      uint   `gorm:"not null;index:idx_author_blog" json:"author_id"`
	Title         string `gorm:"size:256;not null" json:"title"`
	Content       string `gorm:"-" json:"content,omitempty"`
	ContentPath   string `gorm:"size:512;not null" json:"-"`
	ContentHash   string `gorm:"size:64;default:''" json:"content_hash,omitempty"`
	Summary       string `gorm:"size:512;default:''" json:"summary"`
	CategoryID    uint   `gorm:"default:0;index:idx_blog_category" json:"category_id"` // 博客分类（blog_categories 表，0=未分类）
	Category      string `gorm:"-" json:"category,omitempty"`                          // 运行时填充：分类名（含父级前缀）
	LikeCount     int    `gorm:"default:0" json:"like_count"`                          // 点赞数（blog_likes 冗余计数）
	IsPinned      bool   `gorm:"default:false;index" json:"is_pinned"`
	ViewCount     int    `gorm:"default:0" json:"view_count"`
	FavoriteCount int    `gorm:"default:0" json:"favorite_count"` // 收藏数（blog_favorites 冗余计数）
	// 封面图（头图）：作者可上传，列表/详情展示
	CoverURL string `gorm:"size:512;default:''" json:"cover_url"`
	// 评论区开关：作者可关闭本文评论区，默认开启
	CommentsEnabled bool `gorm:"not null;default:true" json:"comments_enabled"`
	// 作品级阅读权限（与小说同一套 readperm 模型；站长在后台配置可选等级集合）
	ReadPermission string         `gorm:"size:16;not null;default:public;index" json:"read_permission"`
	PaidPrice      int64          `gorm:"not null;default:0" json:"paid_price"`           // paid 等级售价（代币）
	DeletedBy      string         `gorm:"size:16;default:''" json:"deleted_by,omitempty"` // user=用户自删 / admin=管理员封禁删除 / 空=未删除或旧数据
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
	DeletedAt      gorm.DeletedAt `gorm:"index" json:"-"` // 合规留存：软删除标记

	Author *models.User `gorm:"foreignKey:AuthorID" json:"author,omitempty"`
	Tags   []BlogTag    `gorm:"-" json:"tags,omitempty"`   // 博客标签（多对多，通过 blog_tag_links 关联）
	Topics []BlogTopic  `gorm:"-" json:"topics,omitempty"` // 博客话题（多对多，通过 blog_topic_links 关联）
}

func (AuthorBlog) TableName() string { return "author_blogs" }

func CreateBlog(blog *AuthorBlog) error {
	err := models.DB.Create(blog).Error
	return err
}

func GetBlogByID(id uint) (*AuthorBlog, error) {
	var blog AuthorBlog
	err := models.DB.Preload("Author").First(&blog, id).Error
	if err != nil {
		return nil, err
	}
	return &blog, nil
}

// GetBlogsByAuthor 作者博客列表（categoryID>0 时按分类筛选；0=不过滤）
func GetBlogsByAuthor(authorID, categoryID uint, page, pageSize int) ([]AuthorBlog, int64, error) {
	var cid *uint
	if categoryID > 0 {
		cid = &categoryID
	}
	return GetBlogsByAuthorFilter(authorID, cid, 0, page, pageSize)
}

// GetBlogsByAuthorFilter 作者博客列表（增强筛选）
//
//	categoryID：nil=全部，*0=仅未分类，*>0=仅该分类
//	excludeCategoryID：>0 时排除该分类（用于"新增到分类"视图：显示不在本分类的文章）
func GetBlogsByAuthorFilter(authorID uint, categoryID *uint, excludeCategoryID uint, page, pageSize int) ([]AuthorBlog, int64, error) {
	var blogs []AuthorBlog
	var total int64

	query := models.DB.Model(&AuthorBlog{}).Where("author_id = ?", authorID)
	if categoryID != nil {
		query = query.Where("category_id = ?", *categoryID)
	}
	if excludeCategoryID > 0 {
		query = query.Where("category_id <> ?", excludeCategoryID)
	}
	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Preload("Author").Order("is_pinned DESC, created_at DESC").
		Offset(offset).Limit(pageSize).Find(&blogs).Error
	return blogs, total, err
}

// ListBlogsByIDs 按博客 id 集合查询（支持分类二次筛选；保持置顶+时间倒序）
func ListBlogsByIDs(ids []uint, categoryID uint, page, pageSize int) ([]AuthorBlog, int64, error) {
	var blogs []AuthorBlog
	var total int64

	query := models.DB.Model(&AuthorBlog{}).Where("id IN ?", ids)
	if categoryID > 0 {
		query = query.Where("category_id = ?", categoryID)
	}
	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Preload("Author").Order("is_pinned DESC, created_at DESC").
		Offset(offset).Limit(pageSize).Find(&blogs).Error
	for i := range blogs {
		if blogs[i].Author != nil {
			blogs[i].Author.Email = ""
		}
	}
	return blogs, total, err
}

func UpdateBlog(blog *AuthorBlog) error {
	return models.DB.Save(blog).Error
}

func DeleteBlog(id uint) error {
	return models.DB.Delete(&AuthorBlog{}, id).Error
}

// ListAllBlogs 博客列表（categoryID>0 时按分类过滤；一级分类自动包含其下全部子孙分类）
func ListAllBlogs(categoryID uint, page, pageSize int) ([]AuthorBlog, int64, error) {
	var blogs []AuthorBlog
	var total int64

	query := models.DB.Model(&AuthorBlog{})
	if categoryID > 0 {
		// 收集该分类全部子孙（最多三级），过滤其下所有博客
		ids := []uint{categoryID}
		var kids1 []uint
		models.DB.Model(&BlogCategory{}).Where("parent_id = ?", categoryID).Pluck("id", &kids1)
		ids = append(ids, kids1...)
		if len(kids1) > 0 {
			var kids2 []uint
			models.DB.Model(&BlogCategory{}).Where("parent_id IN ?", kids1).Pluck("id", &kids2)
			ids = append(ids, kids2...)
		}
		query = query.Where("category_id IN ?", ids)
	}
	query.Count(&total)

	offset := (page - 1) * pageSize
	err := query.Preload("Author").Order("is_pinned DESC, created_at DESC").
		Offset(offset).Limit(pageSize).Find(&blogs).Error
	// 脱敏
	for i := range blogs {
		if blogs[i].Author != nil {
			blogs[i].Author.Email = ""
		}
	}
	return blogs, total, err
}

func IncrementBlogView(id uint) {
	// 这里必须用 gorm.Expr：早前误传 models.DB.Raw(...)（一个 *gorm.DB），
	// 生成的是 compare 表达式而非自增，导致博客浏览量长期只有 0 或 1。
	models.DB.Model(&AuthorBlog{}).Where("id = ?", id).
		UpdateColumn("view_count", gorm.Expr("view_count + 1"))
}
