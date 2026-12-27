package autoupdate

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"nvs-server/version"
)

var (
	schedOnce sync.Once
	reloadCh  = make(chan struct{}, 1)
	busyCh    = make(chan struct{}, 1)
)

// Status 返回给管理端的完整更新视图。
type Status struct {
	CurrentVersion string `json:"current_version"`
	LatestVersion  string `json:"latest_version"`
	HasUpdate      bool   `json:"has_update"`
	Ignored        bool   `json:"ignored"`
	Platform       string `json:"platform"`
	AssetSuffix    string `json:"asset_suffix"`
	CanSelfUpdate  bool   `json:"can_self_update"`
	PendingReady   bool   `json:"pending_ready"`
	Config         Config `json:"config"`
	State          State  `json:"state"`
}

// StartScheduler 启动后台定时检查（main.go 在数据库就绪后调用）。
func StartScheduler() {
	schedOnce.Do(func() {
		go schedulerLoop()
	})
}

func reloadScheduler() {
	select {
	case reloadCh <- struct{}{}:
	default:
	}
}

func schedulerLoop() {
	// 启动后延迟 30 秒首次检查，避免拖慢开站首屏；配置变更会立即通过 reloadCh 唤醒。
	select {
	case <-time.After(30 * time.Second):
	case <-reloadCh:
	}
	for {
		cfg := LoadConfig()
		if cfg.Enabled {
			if _, err := Check(context.Background(), false); err != nil {
				log.Printf("[autoupdate] 定时检查失败: %v", err)
			}
		}
		interval := time.Duration(cfg.CheckIntervalHours) * time.Hour
		timer := time.NewTimer(interval)
		select {
		case <-timer.C:
		case <-reloadCh:
			timer.Stop()
		}
	}
}

func setBusy(label string) bool {
	select {
	case busyCh <- struct{}{}:
		updateState(func(st *State) { st.Busy = label })
		return true
	default:
		return false
	}
}

func clearBusy() {
	<-busyCh
	updateState(func(st *State) { st.Busy = "" })
}

// Check 检查 GitHub 最新 Release；force=true 时忽略开关与忽略版本。
// 返回最新状态；网络或协议错误会写入 state.last_error 并通过第二个返回值返回。
func Check(ctx context.Context, force bool) (Status, error) {
	cfg := LoadConfig()
	if !force && !cfg.Enabled {
		return StatusView(), nil
	}
	if !setBusy("检查更新") {
		return StatusView(), fmt.Errorf("更新任务正在进行中，请稍候")
	}
	defer clearBusy()

	rel, err := FetchLatest(ctx, cfg)
	if err != nil {
		updateState(func(st *State) {
			st.LastCheck = nowISO()
			st.LastError = err.Error()
			appendHistory(st, "check_failed", "", err.Error())
		})
		return StatusView(), err
	}
	latest := NormalizeVersion(rel.TagName)
	asset, assetErr := SelectAsset(rel)
	st := loadState()
	st.LastCheck = nowISO()
	st.LastError = ""
	st.LatestVersion = latest
	st.LatestTag = rel.TagName
	st.LatestURL = rel.HTMLURL
	st.LatestNotes = truncate(rel.Body, 2000)
	st.PublishedAt = rel.PublishedAt
	if assetErr == nil {
		st.AssetName = asset.Name
		st.AssetSize = asset.Size
	} else {
		st.AssetName = ""
		st.AssetSize = 0
		st.LastError = assetErr.Error()
	}
	newer := CompareVersion(latest, version.AppVersion) > 0
	appendHistory(&st, "check", latest, map[bool]string{
		true:  fmt.Sprintf("发现新版本 %s（当前 %s）", latest, version.AppVersion),
		false: "已是最新版本",
	}[newer])
	saveState(st)

	ignored := cfg.IgnoreVersion != "" && cfg.IgnoreVersion == latest
	// 自动下载：仅当发现新版本、未忽略、有可用资产且当前无待应用包时执行
	if newer && !ignored && assetErr == nil && cfg.AutoDownload && PendingBinary(latest) == "" {
		if _, _, err := DownloadAndExtract(ctx, rel, asset); err != nil {
			updateState(func(s *State) {
				s.LastError = "自动下载失败: " + err.Error()
				appendHistory(s, "download_failed", latest, err.Error())
			})
			return StatusView(), err
		}
	}
	// 自动应用：必须显式开启，且包已就绪
	if cfg.AutoApply && PendingBinary(latest) != "" && CompareVersion(latest, version.AppVersion) > 0 {
		if _, err := Apply(latest); err != nil {
			updateState(func(s *State) {
				s.LastError = "自动应用失败: " + err.Error()
				appendHistory(s, "apply_failed", latest, err.Error())
			})
			return StatusView(), err
		}
	}
	return StatusView(), nil
}

// DownloadAndExtract 下载、校验并解压指定 Release 资产。
func DownloadAndExtract(ctx context.Context, rel *Release, asset Asset) (string, string, error) {
	path, sum, err := Download(ctx, rel, asset)
	if err != nil {
		return "", "", err
	}
	extracted, err := ExtractBinary(path, NormalizeVersion(rel.TagName))
	if err != nil {
		return "", "", err
	}
	updateState(func(st *State) {
		st.DownloadedVersion = NormalizeVersion(rel.TagName)
		st.DownloadedAt = nowISO()
		st.LastError = ""
		appendHistory(st, "download", st.DownloadedVersion, fmt.Sprintf("校验通过（sha256=%s），已解压待安装", sum[:12]))
	})
	return extracted, sum, nil
}

// StartDownloadAsync 在后台下载最新版本的平台资产（避免大文件拖住 HTTP 请求）。
func StartDownloadAsync() error {
	if !setBusy("下载更新包") {
		return fmt.Errorf("更新任务正在进行中，请稍候")
	}
	go func() {
		defer clearBusy()
		cfg := LoadConfig()
		rel, err := FetchLatest(context.Background(), cfg)
		if err != nil {
			updateState(func(st *State) {
				st.LastError = err.Error()
				appendHistory(st, "download_failed", "", err.Error())
			})
			return
		}
		asset, err := SelectAsset(rel)
		if err != nil {
			updateState(func(st *State) {
				st.LastError = err.Error()
				appendHistory(st, "download_failed", "", err.Error())
			})
			return
		}
		if _, _, err := DownloadAndExtract(context.Background(), rel, asset); err != nil {
			updateState(func(st *State) {
				st.LastError = err.Error()
				appendHistory(st, "download_failed", NormalizeVersion(rel.TagName), err.Error())
			})
		}
	}()
	return nil
}

// ApplyLatest 应用已解压的最新版本并触发优雅停机 + 替换重启。
func ApplyLatest(targetVersion string) error {
	target := NormalizeVersion(targetVersion)
	script, err := Apply(target)
	if err != nil {
		updateState(func(st *State) {
			st.LastError = err.Error()
			appendHistory(st, "apply_failed", target, err.Error())
		})
		return err
	}
	updateState(func(st *State) {
		st.LastError = ""
		st.AppliedVersion = target
		st.AppliedAt = nowISO()
		appendHistory(st, "apply", target, "已启动替换脚本，服务即将重启："+script)
	})
	return nil
}

// StatusView 组装当前状态快照。
func StatusView() Status {
	cfg := LoadConfig()
	st := loadState()
	latest := st.LatestVersion
	hasUpdate := latest != "" && CompareVersion(latest, version.AppVersion) > 0
	pending := PendingBinary(latest)
	st.PendingVersion = ""
	if pending != "" {
		st.PendingVersion = latest
	}
	return Status{
		CurrentVersion: version.AppVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		Ignored:        cfg.IgnoreVersion != "" && cfg.IgnoreVersion == latest,
		Platform:       fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
		AssetSuffix:    AssetSuffix(),
		CanSelfUpdate:  canSelfUpdate(),
		PendingReady:   pending != "" && hasUpdate,
		Config:         cfg,
		State:          st,
	}
}

// canSelfUpdate 检查 exe 所在目录是否可写（Windows 运行中的 exe 自身被锁，
// 由独立替换脚本在进程退出后完成覆盖，因此不能拿 exe 的 O_WRONLY 做判据）。
func canSelfUpdate() bool {
	exe, err := os.Executable()
	if err != nil || validateScriptPath(exe) != nil {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(exe), ".nvs-update-check-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func truncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit]) + "…"
}
