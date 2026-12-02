// Package selfhost 实现「自托管项目」平台能力：运行时目录、源码/编译产物托管、
// 提交审核、以及审核通过后的反向代理路由。
//
// 安全边界：平台**不在本机执行用户代码**；作者自带服务，平台只做文件托管、审核与转发。
// 反代核心改写/跳数守卫/目标解析移植自同作者、同许可证（AGPL-3.0）的 gatewayhub v1.6.0。
package selfhost

import (
	"regexp"
	"time"

	"gorm.io/gorm"
	"nvs-server/models"
)

// ─── 常量 ───

const (
	ModeSource   = "source"   // 源码模式：只提交源码，作者自行编译运行
	ModeCompiled = "compiled" // 编译版模式：源码 + 可执行文件
)

const (
	ReviewDraft     = "draft"
	ReviewPending   = "pending"
	ReviewApproved  = "approved"
	ReviewRejected  = "rejected"
	ReviewSuspended = "suspended"
)

const (
	VisPrivate = "private"
	VisPublic  = "public"
)

const (
	RouteStopped = "stopped"
	RouteRunning = "running"
	RouteError   = "error"
)

// PlatformConfigKey 站长开关：编译型语言是否必须附源码。
// value 为 "1" 表示强制（默认），"0" 表示可豁免；逐项目豁免需管理员操作。
const SourceRequiredConfigKey = "selfhost_source_required"

// MaxSourceBytes / MaxBinaryBytes 单项目文件上限。
const (
	MaxSourceBytes = 50 << 20
	MaxBinaryBytes = 200 << 20
)

var (
	slugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,63}$`)
	prefixRe   = regexp.MustCompile(`^/[a-z0-9][a-z0-9_/-]{0,127}$`)
	langRe     = regexp.MustCompile(`^[a-z0-9+#.-]{1,32}$`)
	versionRe  = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,32}$`)
	trustedExt = map[string]bool{
		".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".tar.gz": true,
	}
	binaryExt = map[string]bool{
		".jar": true, ".war": true, ".exe": true, ".bin": true, ".app": true,
		".dll": true, ".so": true, ".pyz": true, ".class": true, ".wasm": true,
	}
)

// ─── 模型 ───

// Runtime 语言/运行时版本目录（站长维护，平台不负责安装）。
type Runtime struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	Language    string    `gorm:"size:32;not null;index" json:"language"` // java / go / node / python / dotnet ...
	Version     string    `gorm:"size:32;not null" json:"version"`        // 21 / 1.26 / 22 ...
	Label       string    `gorm:"size:64;not null;default:''" json:"label"`
	Kind        string    `gorm:"size:16;not null;default:interpreted" json:"kind"` // compiled / interpreted
	InstallHint string    `gorm:"type:text" json:"install_hint"`
	DownloadURL string    `gorm:"size:512;default:''" json:"download_url"`
	Checksum    string    `gorm:"size:128;default:''" json:"checksum"`
	ExecPath    string    `gorm:"size:512;default:''" json:"exec_path"` // 管理员登记的可执行文件位置（扫描所得或手动填写）
	Enabled     bool      `gorm:"default:true;index" json:"enabled"`
	Sort        int       `gorm:"default:0" json:"sort"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Runtime) TableName() string { return "selfhost_runtimes" }

// Project 自托管项目。source_file / binary_file 是相对 SelfHostDir 的安全路径，
// 由后端生成，绝不接受客户端传入。
type Project struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	UserID       uint       `gorm:"not null;index" json:"user_id"`
	Name         string     `gorm:"size:128;not null" json:"name"`
	Slug         string     `gorm:"size:64;not null;uniqueIndex" json:"slug"`
	Description  string     `gorm:"size:512;default:''" json:"description"`
	Language     string     `gorm:"size:32;not null;index" json:"language"`
	RuntimeID    uint       `gorm:"not null;index;default:0" json:"runtime_id"`
	Mode         string     `gorm:"size:16;not null;default:source;index" json:"mode"`
	SourceFile   string     `gorm:"size:512;default:''" json:"source_file"`
	BinaryFile   string     `gorm:"size:512;default:''" json:"binary_file"`
	SourceName   string     `gorm:"size:256;default:''" json:"source_name"` // 原始文件名（仅展示）
	BinaryName   string     `gorm:"size:256;default:''" json:"binary_name"`
	BuildCommand string     `gorm:"size:512;default:''" json:"build_command"`
	StartCommand string     `gorm:"size:512;default:''" json:"start_command"`
	Upstream     string     `gorm:"size:512;default:''" json:"upstream"` // 作者自带服务的 http(s)://host:port/root
	Visibility   string     `gorm:"size:16;default:private;index" json:"visibility"`
	ReviewStatus string     `gorm:"size:16;default:draft;index" json:"review_status"`
	ReviewNote   string     `gorm:"size:512;default:''" json:"review_note"`
	ReviewedBy   uint       `gorm:"default:0" json:"reviewed_by"`
	ReviewedAt   *time.Time `json:"reviewed_at"`
	SourceWaived bool       `gorm:"default:false" json:"source_waived"` // 管理员逐项目豁免源码要求
	LocalExec    bool       `gorm:"default:false" json:"local_exec"`    // 预留，当前恒 false
	// 文件共享开关：默认 false。公开项目 ≠ 公开源码，下载必须另有授权。
	SourceShared bool           `gorm:"default:false" json:"source_shared"`
	BinaryShared bool           `gorm:"default:false" json:"binary_shared"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	DeletedAt    gorm.DeletedAt `gorm:"index" json:"-"`

	User    *models.User `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Runtime *Runtime     `gorm:"foreignKey:RuntimeID" json:"runtime,omitempty"`
	Route   *Route       `gorm:"foreignKey:ProjectID" json:"route,omitempty"`
}

func (Project) TableName() string { return "selfhost_projects" }

// Route 反向代理路由（一个项目一条，后台独立管理页维护）。
type Route struct {
	ID            uint   `gorm:"primaryKey" json:"id"`
	ProjectID     uint   `gorm:"not null;uniqueIndex" json:"project_id"`
	Prefix        string `gorm:"size:128;not null;uniqueIndex" json:"prefix"` // /demo、/a/b
	Target        string `gorm:"size:512;not null" json:"target"`
	StripPrefix   bool   `gorm:"default:true" json:"strip_prefix"`
	Timeout       int    `gorm:"default:10" json:"timeout"` // 秒，1..120
	Enabled       bool   `gorm:"default:false;index" json:"enabled"`
	Status        string `gorm:"size:16;default:stopped;index" json:"status"`
	CookieHat     string `gorm:"size:64;default:''" json:"cookie_hat"` // GWh 同款帽子（请求侧脱帽 + 响应侧加帽）
	DropForeign   bool   `gorm:"default:false" json:"drop_foreign_cookies"`
	TLSSkipVerify bool   `gorm:"default:false" json:"tls_insecure_skip_verify"`
	SDKOriginAuth bool   `gorm:"default:false" json:"sdk_origin_auth"`
	WXAppid       string `gorm:"size:64;default:''" json:"wx_appid"`
	// 以下为 GWh models.Route 同款调参 + NVS 可见性开关。
	OAuthRedirectMap string    `gorm:"size:1000;default:''" json:"oauth_redirect_map"`
	Passthrough      bool      `gorm:"default:false" json:"passthrough"`
	ResponseStrip    string    `gorm:"size:1000;default:''" json:"response_strip"`
	IframeBridge     string    `gorm:"size:1000;default:''" json:"iframe_bridge"`
	Visibility       string    `gorm:"size:16;default:'public'" json:"visibility"` // public/login/admin
	LastError        string    `gorm:"size:512;default:''" json:"last_error"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

func (Route) TableName() string { return "selfhost_routes" }

// ReviewLog 审核留痕。
type ReviewLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	ProjectID  uint      `gorm:"not null;index" json:"project_id"`
	OperatorID uint      `gorm:"not null;index" json:"operator_id"`
	Action     string    `gorm:"size:32;not null" json:"action"`
	Note       string    `gorm:"size:512;default:''" json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

func (ReviewLog) TableName() string { return "selfhost_review_logs" }

// FileGrant 单个用户对单个项目某类文件的访问授权。
// 一次性授权（approved）长期有效，可由所有者/管理员撤销；默认没有任何授权。
type FileGrant struct {
	ID         uint       `gorm:"primaryKey" json:"id"`
	ProjectID  uint       `gorm:"not null;index" json:"project_id"`
	UserID     uint       `gorm:"not null;index" json:"user_id"`
	Kind       string     `gorm:"size:16;not null" json:"kind"` // source | binary | all
	Status     string     `gorm:"size:16;default:pending;index" json:"status"`
	Note       string     `gorm:"size:512;default:''" json:"note"`
	ReviewedBy uint       `gorm:"default:0" json:"reviewed_by"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

func (FileGrant) TableName() string { return "selfhost_file_grants" }

// ─── 迁移 ───

func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(&Runtime{}, &Project{}, &Route{}, &ReviewLog{}, &FileGrant{}); err != nil {
		return err
	}
	// 默认强制提供源码。必须在 DB 就绪后写，不能放 init()（那时 models.DB 还是 nil）。
	if models.GetPlatformConfig(SourceRequiredConfigKey) == "" {
		_ = models.SetPlatformConfig(SourceRequiredConfigKey, "1")
	}
	if err := MigrateDirect(db); err != nil {
		return err
	}
	if err := MigrateUsage(db); err != nil {
		return err
	}
	if err := MigrateRuntimeRequests(db); err != nil {
		return err
	}
	if err := MigrateMonitor(db); err != nil {
		return err
	}
	if err := MigrateFileScan(db); err != nil {
		return err
	}
	return MigrateIsoServices(db)
}
