package selfhost

// 自托管项目「体检」：流量限额、应用数据（体积/文件数）、应用权限（可见性/路由/隔离）。
//
// 设计原则：
//   - 限额配置独立成表 selfhost_project_limits，不塞进 selfhost_projects（避免每次读项目都拉一堆阈值）；
//   - 用量全部取自既有事实源：selfhost_usage_daily（流量/请求）与实时目录遍历（体积/文件数）；
//   - 超额默认只标记不拦截（EnforceMode=warn），站长显式改成 block 才在代理入口返回 429。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"nvs-server/config"
	"nvs-server/models"
)

// ─── 限额配置 ───

const (
	EnforceOff   = "off"   // 不检测
	EnforceWarn  = "warn"  // 只标记（默认）
	EnforceBlock = "block" // 超额后在代理入口拒绝转发
)

// ProjectLimit 单项目的资源限额。0 表示该维度不限。
type ProjectLimit struct {
	ID        uint `gorm:"primaryKey" json:"id"`
	ProjectID uint `gorm:"not null;uniqueIndex" json:"project_id"`

	DailyUpBytes     int64 `gorm:"not null;default:0" json:"daily_up_bytes"`
	DailyDownBytes   int64 `gorm:"not null;default:0" json:"daily_down_bytes"`
	MonthlyUpBytes   int64 `gorm:"not null;default:0" json:"monthly_up_bytes"`
	MonthlyDownBytes int64 `gorm:"not null;default:0" json:"monthly_down_bytes"`
	DailyRequests    int64 `gorm:"not null;default:0" json:"daily_requests"`

	MaxStorageBytes int64 `gorm:"not null;default:0" json:"max_storage_bytes"`
	MaxFileCount    int64 `gorm:"not null;default:0" json:"max_file_count"`

	RateLimitKBPS int `gorm:"not null;default:0" json:"rate_limit_kbps"`

	EnforceMode string    `gorm:"size:16;not null;default:'warn'" json:"enforce_mode"`
	Note        string    `gorm:"size:256;not null;default:''" json:"note"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (ProjectLimit) TableName() string { return "selfhost_project_limits" }

func MigrateMonitor(db *gorm.DB) error { return db.AutoMigrate(&ProjectLimit{}) }

func normalizeEnforce(v string) string {
	switch strings.TrimSpace(v) {
	case EnforceOff:
		return EnforceOff
	case EnforceBlock:
		return EnforceBlock
	default:
		return EnforceWarn
	}
}

// GetLimit 读取限额；没有记录时返回「全不限」的零值（不落库）。
func GetLimit(projectID uint) ProjectLimit {
	var l ProjectLimit
	if projectID == 0 {
		return l
	}
	if err := models.DB.Where("project_id = ?", projectID).First(&l).Error; err != nil {
		return ProjectLimit{ProjectID: projectID, EnforceMode: EnforceWarn}
	}
	l.EnforceMode = normalizeEnforce(l.EnforceMode)
	return l
}

// SaveLimit 保存限额。必须用 map 更新：GORM 结构体 Updates 会跳过零值，
// 而「把限额改回 0（不限）」正是最常见的操作。
func SaveLimit(in ProjectLimit) (*ProjectLimit, error) {
	if in.ProjectID == 0 {
		return nil, errString("缺少项目 ID")
	}
	if _, err := GetProjectRaw(in.ProjectID); err != nil {
		return nil, errString("项目不存在")
	}
	neg := func(n int64) int64 {
		if n < 0 {
			return 0
		}
		return n
	}
	fields := map[string]interface{}{
		"daily_up_bytes":     neg(in.DailyUpBytes),
		"daily_down_bytes":   neg(in.DailyDownBytes),
		"monthly_up_bytes":   neg(in.MonthlyUpBytes),
		"monthly_down_bytes": neg(in.MonthlyDownBytes),
		"daily_requests":     neg(in.DailyRequests),
		"max_storage_bytes":  neg(in.MaxStorageBytes),
		"max_file_count":     neg(in.MaxFileCount),
		"rate_limit_kbps":    neg(int64(in.RateLimitKBPS)),
		"enforce_mode":       normalizeEnforce(in.EnforceMode),
		"note":               strings.TrimSpace(in.Note),
		"updated_at":         time.Now(),
	}
	var cur ProjectLimit
	err := models.DB.Where("project_id = ?", in.ProjectID).First(&cur).Error
	if err != nil {
		row := &ProjectLimit{ProjectID: in.ProjectID, EnforceMode: normalizeEnforce(in.EnforceMode)}
		if err := models.DB.Create(row).Error; err != nil {
			return nil, err
		}
		if err := models.DB.Model(&ProjectLimit{}).Where("id = ?", row.ID).Updates(fields).Error; err != nil {
			return nil, err
		}
	} else if err := models.DB.Model(&ProjectLimit{}).Where("id = ?", cur.ID).Updates(fields).Error; err != nil {
		return nil, err
	}
	refreshQuotaState()
	l := GetLimit(in.ProjectID)
	return &l, nil
}

// ─── 应用数据：目录体积 / 文件数 ───

// dirStat 递归统计目录下的文件数与总字节；超出 maxFiles 时提前收敛（防大目录拖垮请求）。
func dirStat(dir string, maxFiles int64) (bytes int64, files int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	for _, e := range entries {
		if maxFiles > 0 && files > maxFiles {
			return bytes, files
		}
		full := filepath.Join(dir, e.Name())
		if e.IsDir() {
			b, f := dirStat(full, maxFiles)
			bytes += b
			files += f
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		bytes += info.Size()
		files++
	}
	return bytes, files
}

// StorageStat 项目落盘体积与文件数（目录级，包含源码包、可执行文件与任何附加文件）。
func StorageStat(p *Project) (bytes int64, files int64) {
	if p == nil {
		return 0, 0
	}
	dir := filepath.Join(config.SelfHostDir,
		strconv.FormatUint(uint64(p.UserID), 10), strconv.FormatUint(uint64(p.ID), 10))
	if _, err := os.Stat(dir); err != nil {
		// 目录不存在时仍按单文件兜底，避免历史数据被算成 0。
		return StorageBytes(p), 0
	}
	return dirStat(dir, 0)
}

// ─── 用量聚合 ───

func todayStr() string { return time.Now().Format("2006-01-02") }
func monthStr() string { return time.Now().Format("2006-01") }

type trafficAgg struct {
	Requests int64
	Up       int64
	Down     int64
}

func aggregateTraffic(projectID uint, dayLike string) trafficAgg {
	var a trafficAgg
	q := models.DB.Model(&UsageDaily{}).Where("project_id = ?", projectID)
	if dayLike != "" {
		q = q.Where("day LIKE ?", dayLike+"%")
	}
	q.Select("COALESCE(SUM(requests),0) AS r, COALESCE(SUM(bytes_up),0) AS u, COALESCE(SUM(bytes_down),0) AS d").
		Row().Scan(&a.Requests, &a.Up, &a.Down)
	return a
}

// ─── 体检报告 ───

// QuotaMeter 单个限额维度的实测值。
type QuotaMeter struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Unit     string `json:"unit"` // bytes | count
	Used     int64  `json:"used"`
	Limit    int64  `json:"limit"` // 0 = 不限
	Percent  int    `json:"percent"`
	Exceeded bool   `json:"exceeded"`
}

// HealthItem 三项体检中的单条结论。
type HealthItem struct {
	Key     string `json:"key"` // traffic | data | permission
	Label   string `json:"label"`
	Status  string `json:"status"` // ok | warn | block
	Message string `json:"message"`
}

// ProjectHealth 单项目的完整体检结果。
type ProjectHealth struct {
	ProjectID    uint   `json:"project_id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	OwnerID      uint   `json:"owner_id"`
	OwnerName    string `json:"owner_name"`
	Language     string `json:"language"`
	ReviewStatus string `json:"review_status"`
	Visibility   string `json:"visibility"`

	RouteEnabled bool   `json:"route_enabled"`
	RouteStatus  string `json:"route_status"`
	RoutePrefix  string `json:"route_prefix"`
	LastError    string `json:"last_error"`

	StorageBytes int64 `json:"storage_bytes"`
	StorageFiles int64 `json:"storage_files"`

	Today trafficAgg `json:"-"`
	Month trafficAgg `json:"-"`

	TodayRequests int64 `json:"today_requests"`
	TodayUp       int64 `json:"today_up"`
	TodayDown     int64 `json:"today_down"`
	MonthRequests int64 `json:"month_requests"`
	MonthUp       int64 `json:"month_up"`
	MonthDown     int64 `json:"month_down"`

	Limit  ProjectLimit `json:"limit"`
	Meters []QuotaMeter `json:"meters"`
	Items  []HealthItem `json:"items"`
	Status string       `json:"status"` // ok | warn | block
	Issues int          `json:"issues"`
}

func meter(key, label, unit string, used, limit int64) QuotaMeter {
	m := QuotaMeter{Key: key, Label: label, Unit: unit, Used: used, Limit: limit}
	if limit > 0 {
		m.Percent = int(used * 100 / limit)
		if m.Percent > 999 {
			m.Percent = 999
		}
		m.Exceeded = used > limit
	}
	return m
}

func worst(a, b string) string {
	rank := map[string]int{"ok": 0, "warn": 1, "block": 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// buildHealth 组装单项目体检（不查库外的额外信息，便于批量复用）。
func buildHealth(p *Project, route *Route, isoIssues []IsolationIssue, ownerName string) ProjectHealth {
	h := ProjectHealth{
		ProjectID: p.ID, Name: p.Name, Slug: p.Slug, OwnerID: p.UserID, OwnerName: ownerName,
		Language: p.Language, ReviewStatus: p.ReviewStatus, Visibility: p.Visibility,
	}
	h.StorageBytes, h.StorageFiles = StorageStat(p)

	h.Today = aggregateTraffic(p.ID, todayStr())
	h.Month = aggregateTraffic(p.ID, monthStr())
	h.TodayRequests, h.TodayUp, h.TodayDown = h.Today.Requests, h.Today.Up, h.Today.Down
	h.MonthRequests, h.MonthUp, h.MonthDown = h.Month.Requests, h.Month.Up, h.Month.Down

	if route != nil {
		h.RouteEnabled, h.RouteStatus, h.RoutePrefix, h.LastError = route.Enabled, route.Status, route.Prefix, route.LastError
	}
	h.Limit = GetLimit(p.ID)

	// —— 一、流量限额 ——
	h.Meters = []QuotaMeter{
		meter("daily_up", "今日上行", "bytes", h.TodayUp, h.Limit.DailyUpBytes),
		meter("daily_down", "今日下行", "bytes", h.TodayDown, h.Limit.DailyDownBytes),
		meter("daily_total", "今日合计", "bytes", h.TodayUp+h.TodayDown, h.Limit.DailyUpBytes+h.Limit.DailyDownBytes),
		meter("daily_requests", "今日请求", "count", h.TodayRequests, h.Limit.DailyRequests),
		meter("monthly_up", "本月上行", "bytes", h.MonthUp, h.Limit.MonthlyUpBytes),
		meter("monthly_down", "本月下行", "bytes", h.MonthDown, h.Limit.MonthlyDownBytes),
	}
	trafficStatus, trafficMsg := "ok", "流量在限额内"
	if h.Limit.EnforceMode == EnforceOff {
		trafficStatus, trafficMsg = "ok", "未启用限额检测"
	} else if over := exceededMeters(h.Meters); len(over) > 0 {
		trafficStatus = "warn"
		if h.Limit.EnforceMode == EnforceBlock {
			trafficStatus = "block"
		}
		trafficMsg = "超出限额：" + strings.Join(over, "、")
	}
	h.Items = append(h.Items, HealthItem{Key: "traffic", Label: "流量限额", Status: trafficStatus, Message: trafficMsg})

	// —— 二、应用数据 ——
	dataStatus, dataMsg := "ok", "数据占用正常"
	dataOver := []string{}
	if h.Limit.MaxStorageBytes > 0 && h.StorageBytes > h.Limit.MaxStorageBytes {
		dataOver = append(dataOver, "占用体积超出上限")
	}
	if h.Limit.MaxFileCount > 0 && h.StorageFiles > h.Limit.MaxFileCount {
		dataOver = append(dataOver, "文件数超出上限")
	}
	if p.SourceFile == "" && p.Mode == ModeSource {
		dataOver = append(dataOver, "源码模式下缺少源码包")
	}
	if len(dataOver) > 0 {
		dataStatus, dataMsg = "warn", strings.Join(dataOver, "、")
	}
	h.Items = append(h.Items, HealthItem{Key: "data", Label: "应用数据", Status: dataStatus, Message: dataMsg})

	// —— 三、应用权限 ——
	permStatus, permMsg := "ok", "权限配置正常"
	permIssues := []string{}
	for _, is := range isoIssues {
		if is.ProjectID != p.ID {
			continue
		}
		if is.Level == "block" {
			permStatus = "block"
		} else if permStatus == "ok" {
			permStatus = "warn"
		}
		permIssues = append(permIssues, is.Reason)
	}
	if p.Visibility == VisPublic && p.ReviewStatus != ReviewApproved {
		permStatus = "block"
		permIssues = append(permIssues, "对外可见但尚未通过审核")
	}
	if h.RouteEnabled && strings.TrimSpace(p.Upstream) == "" && strings.TrimSpace(h.RoutePrefix) == "" {
		permStatus = "block"
		permIssues = append(permIssues, "路由已启用但没有配置上游")
	}
	if route != nil && route.Enabled && route.Status == RouteError {
		permStatus = worst(permStatus, "warn")
		permIssues = append(permIssues, "路由最近一次转发报错："+route.LastError)
	}
	if len(permIssues) > 0 {
		permMsg = strings.Join(permIssues, "；")
	}
	h.Items = append(h.Items, HealthItem{Key: "permission", Label: "应用权限", Status: permStatus, Message: permMsg})

	h.Status = "ok"
	for _, it := range h.Items {
		h.Status = worst(h.Status, it.Status)
		if it.Status != "ok" {
			h.Issues++
		}
	}
	return h
}

func exceededMeters(ms []QuotaMeter) []string {
	out := make([]string, 0)
	for _, m := range ms {
		if m.Exceeded {
			out = append(out, m.Label)
		}
	}
	return out
}

// ListProjectHealth 全站体检（含未配置限额的项目）。
func ListProjectHealth() ([]ProjectHealth, error) {
	var projects []Project
	if err := models.DB.Select("id", "user_id", "name", "slug", "language", "mode",
		"source_file", "binary_file", "upstream", "visibility", "review_status").
		Find(&projects).Error; err != nil {
		return nil, err
	}
	if len(projects) == 0 {
		return []ProjectHealth{}, nil
	}

	// 路由、用户、隔离问题各查一次，避免逐项目 N+1。
	routes := map[uint]*Route{}
	var rs []Route
	models.DB.Find(&rs)
	for i := range rs {
		routes[rs[i].ProjectID] = &rs[i]
	}

	names := map[uint]string{}
	ownerIDs := make([]uint, 0, len(projects))
	for _, p := range projects {
		ownerIDs = append(ownerIDs, p.UserID)
	}
	var users []models.User
	models.DB.Select("id", "username", "nickname").Where("id IN ?", ownerIDs).Find(&users)
	for _, u := range users {
		n := u.Nickname
		if n == "" {
			n = u.Username
		}
		names[u.ID] = n
	}

	iso := CheckIsolation()

	out := make([]ProjectHealth, 0, len(projects))
	for i := range projects {
		p := &projects[i]
		out = append(out, buildHealth(p, routes[p.ID], iso, names[p.UserID]))
	}
	return out, nil
}

// GetProjectHealth 单项目体检。
func GetProjectHealth(projectID uint) (*ProjectHealth, error) {
	p, err := GetProjectRaw(projectID)
	if err != nil {
		return nil, err
	}
	var route *Route
	var r Route
	if err := models.DB.Where("project_id = ?", projectID).First(&r).Error; err == nil {
		route = &r
	}
	ownerName := ""
	var u models.User
	if err := models.DB.Select("id", "username", "nickname").Where("id = ?", p.UserID).First(&u).Error; err == nil {
		ownerName = u.Nickname
		if ownerName == "" {
			ownerName = u.Username
		}
	}
	h := buildHealth(p, route, CheckIsolation(), ownerName)
	return &h, nil
}

// HealthSummary 全站汇总，给后台首页一眼看规模。
type HealthSummary struct {
	Projects    int   `json:"projects"`
	OK          int   `json:"ok"`
	Warn        int   `json:"warn"`
	Block       int   `json:"block"`
	TodayUp     int64 `json:"today_up"`
	TodayDown   int64 `json:"today_down"`
	TodayReqs   int64 `json:"today_requests"`
	StorageUsed int64 `json:"storage_used"`
	StorageCap  int64 `json:"storage_cap"`
}

func SummarizeHealth(list []ProjectHealth) HealthSummary {
	s := HealthSummary{Projects: len(list)}
	for _, h := range list {
		switch h.Status {
		case "block":
			s.Block++
		case "warn":
			s.Warn++
		default:
			s.OK++
		}
		s.TodayUp += h.TodayUp
		s.TodayDown += h.TodayDown
		s.TodayReqs += h.TodayRequests
		s.StorageUsed += h.StorageBytes
		s.StorageCap += h.Limit.MaxStorageBytes
	}
	return s
}

// ─── 限额拦截状态（内存快照，60s 刷新） ───

var (
	quotaMu       sync.RWMutex
	blockedPrefix = map[string]string{} // 代理前缀（无前导 /） → 拒绝原因
	quotaOnce     sync.Once
)

// refreshQuotaState 重新计算「因超额而被拦截」的代理前缀集合。
// 只做一次全表扫描 + 内存比对，把每请求的判定压成一次 map 命中。
func refreshQuotaState() {
	var limits []ProjectLimit
	if err := models.DB.Where("enforce_mode = ?", EnforceBlock).Find(&limits).Error; err != nil {
		return
	}
	next := map[string]string{}
	if len(limits) > 0 {
		var routes []Route
		models.DB.Where("enabled = ?", true).Find(&routes)
		byProject := map[uint]*Route{}
		for i := range routes {
			byProject[routes[i].ProjectID] = &routes[i]
		}
		for _, l := range limits {
			t := aggregateTraffic(l.ProjectID, todayStr())
			m := aggregateTraffic(l.ProjectID, monthStr())
			reason := ""
			switch {
			case l.DailyUpBytes > 0 && t.Up > l.DailyUpBytes:
				reason = "今日上行流量已达限额"
			case l.DailyDownBytes > 0 && t.Down > l.DailyDownBytes:
				reason = "今日下行流量已达限额"
			case l.DailyRequests > 0 && t.Requests > l.DailyRequests:
				reason = "今日请求数已达限额"
			case l.MonthlyUpBytes > 0 && m.Up > l.MonthlyUpBytes:
				reason = "本月上行流量已达限额"
			case l.MonthlyDownBytes > 0 && m.Down > l.MonthlyDownBytes:
				reason = "本月下行流量已达限额"
			}
			if reason == "" {
				continue
			}
			if r := byProject[l.ProjectID]; r != nil {
				next[strings.TrimPrefix(r.Prefix, "/")] = reason
			}
		}
	}
	quotaMu.Lock()
	blockedPrefix = next
	quotaMu.Unlock()
	// 带宽限速前缀与配额快照同一时机刷新（管理员改完限额立即生效）
	refreshRateState()
}

// StartQuotaWatcher 后台每 60 秒刷新一次拦截快照；只启动一次。
func StartQuotaWatcher() {
	quotaOnce.Do(func() {
		refreshQuotaState()
		go func() {
			t := time.NewTicker(60 * time.Second)
			defer t.Stop()
			for range t.C {
				refreshQuotaState()
			}
		}()
	})
}

// RefreshQuotaNow 立即重算一次拦截快照（管理端「重新检测」按钮）。
func RefreshQuotaNow() { refreshQuotaState() }

// QuotaBlockedByPath 判断路径是否落在「已超额且设为拦截」的项目前缀下。
func QuotaBlockedByPath(path string) (string, bool) {
	quotaMu.RLock()
	defer quotaMu.RUnlock()
	if len(blockedPrefix) == 0 {
		return "", false
	}
	clean := strings.TrimPrefix(path, "/")
	for prefix, reason := range blockedPrefix {
		if clean == prefix || strings.HasPrefix(clean, prefix+"/") {
			return reason, true
		}
	}
	return "", false
}

// ─── 小工具 ───

type errString string

func (e errString) Error() string { return string(e) }
