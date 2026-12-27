// Package autoupdate 提供 NVS 软件自身的 GitHub Release 自动更新能力。
//
// 设计边界：
//   - 只从固定仓库（默认 HerryABU/nvs-community-web）的 GitHub Releases 拉取；
//   - 下载必须校验同 Release 的 SHA256SUMS，拒绝任何未校验的二进制；
//   - 解压只提取单个 nvs-server 可执行文件，拒绝脚本与路径穿越；
//   - 替换由平台生成的本地脚本完成，不执行任何来自 Release 的代码；
//   - 默认只自动检查，自动下载与自动应用重启需站长显式开启。
package autoupdate

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"

	"nvs-server/models"
)

const (
	DefaultRepo    = "HerryABU/nvs-community-web"
	DefaultAPIBase = "https://api.github.com"

	configKey = "auto_update_config"
	stateKey  = "auto_update_state"

	maxHistory = 20
)

// GitHub owner 不含点号（用户名/组织名规则），repo 可含点号但不允许 .. —— 防止把任意域名当仓库
var repoPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?/[A-Za-z0-9_.-]+$`)

// Config 自动更新配置，持久化在 platform_configs.auto_update_config。
type Config struct {
	Enabled            bool   `json:"enabled"`              // 定时自动检查 GitHub Release
	Repo               string `json:"repo"`                 // owner/repo
	APIBase            string `json:"api_base"`             // 可选 GitHub API 镜像（必须 https）
	CheckIntervalHours int    `json:"check_interval_hours"` // 检查间隔（小时，1~168）
	AutoDownload       bool   `json:"auto_download"`        // 发现新版本后自动下载并校验
	AutoApply          bool   `json:"auto_apply"`           // 下载完成后自动替换并重启
	IgnoreVersion      string `json:"ignore_version"`       // 忽略某个版本（本次不提示）
}

// DefaultConfig 默认配置：自动检查开启，下载与应用需站长手动触发或显式开启。
func DefaultConfig() Config {
	return Config{
		Enabled:            true,
		Repo:               DefaultRepo,
		APIBase:            DefaultAPIBase,
		CheckIntervalHours: 6,
	}
}

// Normalize 规范化并校验配置，避免任意仓库/任意 URL 造成的 SSRF 与重定向风险。
func (c Config) Normalize() (Config, error) {
	c.Repo = strings.Trim(strings.TrimSpace(c.Repo), "/")
	if c.Repo == "" {
		c.Repo = DefaultRepo
	}
	if !repoPattern.MatchString(c.Repo) || strings.Contains(c.Repo, "..") {
		return c, errInvalidRepo
	}
	c.APIBase = strings.TrimRight(strings.TrimSpace(c.APIBase), "/")
	if c.APIBase == "" {
		c.APIBase = DefaultAPIBase
	}
	if !isAllowedAPIBase(c.APIBase) {
		return c, errInvalidAPIBase
	}
	if c.CheckIntervalHours < 1 {
		c.CheckIntervalHours = 6
	}
	if c.CheckIntervalHours > 168 {
		c.CheckIntervalHours = 168
	}
	c.IgnoreVersion = strings.TrimSpace(strings.TrimPrefix(c.IgnoreVersion, "v"))
	return c, nil
}

// HistoryEntry 更新流水（只保留最近 maxHistory 条）。
type HistoryEntry struct {
	Time    string `json:"time"`
	Action  string `json:"action"`
	Version string `json:"version"`
	Message string `json:"message"`
}

// State 更新状态，持久化在 platform_configs.auto_update_state。
type State struct {
	LastCheck         string         `json:"last_check"`
	LastError         string         `json:"last_error"`
	LatestVersion     string         `json:"latest_version"`
	LatestTag         string         `json:"latest_tag"`
	LatestURL         string         `json:"latest_url"`
	LatestNotes       string         `json:"latest_notes"`
	PublishedAt       string         `json:"published_at"`
	AssetName         string         `json:"asset_name"`
	AssetSize         int64          `json:"asset_size"`
	DownloadedVersion string         `json:"downloaded_version"`
	DownloadedAt      string         `json:"downloaded_at"`
	PendingVersion    string         `json:"pending_version"`
	AppliedVersion    string         `json:"applied_version"`
	AppliedAt         string         `json:"applied_at"`
	Busy              string         `json:"busy"`
	History           []HistoryEntry `json:"history"`
}

var (
	stateMu  sync.Mutex
	configMu sync.Mutex
)

func LoadConfig() Config {
	configMu.Lock()
	defer configMu.Unlock()
	c := DefaultConfig()
	if raw := strings.TrimSpace(models.GetPlatformConfig(configKey)); raw != "" {
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return DefaultConfig()
		}
	}
	norm, err := c.Normalize()
	if err != nil {
		return DefaultConfig()
	}
	return norm
}

// SaveConfig 保存并校验配置，成功后再让后台调度器按新间隔运行。
func SaveConfig(c Config) (Config, error) {
	norm, err := c.Normalize()
	if err != nil {
		return c, err
	}
	configMu.Lock()
	defer configMu.Unlock()
	b, err := json.Marshal(norm)
	if err != nil {
		return norm, err
	}
	if err := models.SetPlatformConfig(configKey, string(b)); err != nil {
		return norm, err
	}
	reloadScheduler()
	return norm, nil
}

func loadState() State {
	stateMu.Lock()
	defer stateMu.Unlock()
	var st State
	if raw := strings.TrimSpace(models.GetPlatformConfig(stateKey)); raw != "" {
		_ = json.Unmarshal([]byte(raw), &st)
	}
	if st.History == nil {
		st.History = []HistoryEntry{}
	}
	return st
}

func saveState(st State) {
	if len(st.History) > maxHistory {
		st.History = st.History[:maxHistory]
	}
	b, err := json.Marshal(st)
	if err != nil {
		return
	}
	stateMu.Lock()
	defer stateMu.Unlock()
	_ = models.SetPlatformConfig(stateKey, string(b))
}

func updateState(fn func(*State)) {
	st := loadState()
	fn(&st)
	saveState(st)
}

func appendHistory(st *State, action, version, message string) {
	st.History = append([]HistoryEntry{{
		Time:    nowISO(),
		Action:  action,
		Version: version,
		Message: message,
	}}, st.History...)
	if len(st.History) > maxHistory {
		st.History = st.History[:maxHistory]
	}
}
