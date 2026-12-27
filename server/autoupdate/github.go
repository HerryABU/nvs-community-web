package autoupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"nvs-server/version"
)

var (
	errInvalidRepo    = errors.New("仓库名必须形如 owner/repo")
	errInvalidAPIBase = errors.New("GitHub API 地址必须为 https（本地回环测试除外）")
	errReleaseNoAsset = errors.New("当前平台没有对应的 Release 资产")
	errReleaseNoSum   = errors.New("Release 缺少 SHA256SUMS 校验文件")
	errUnexpectedHTTP = errors.New("GitHub 返回异常状态码")
)

const (
	apiTimeout    = 20 * time.Second
	maxAPIBody    = 4 << 20   // Release 元数据上限 4MB
	maxSumBody    = 128 << 10 // SHA256SUMS 上限 128KB
	maxAssetBytes = 600 << 20 // 单资产上限 600MB
)

// Release GitHub Release 元数据（只用得上的字段）。
type Release struct {
	TagName     string  `json:"tag_name"`
	Name        string  `json:"name"`
	HTMLURL     string  `json:"html_url"`
	Body        string  `json:"body"`
	PublishedAt string  `json:"published_at"`
	Draft       bool    `json:"draft"`
	Prerelease  bool    `json:"prerelease"`
	Assets      []Asset `json:"assets"`
}

// Asset Release 附件。
type Asset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

// isAllowedAPIBase 要求 https，或仅允许本机回环 http（便于离线/镜像测试）。
func isAllowedAPIBase(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Scheme == "https" {
		return true
	}
	if u.Scheme == "http" {
		host := u.Hostname()
		return host == "127.0.0.1" || host == "localhost" || host == "::1"
	}
	return false
}

// testTransport 仅供单元测试注入自签 TLS 传输（生产恒为 nil，使用系统默认传输）。
var testTransport http.RoundTripper

func httpClient(timeout time.Duration) *http.Client {
	tr := http.DefaultTransport
	if testTransport != nil {
		tr = testTransport
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		// 不跟随跨主机重定向到非 https 地址；GitHub 资产下载会重定向到 objects.githubusercontent.com，
		// 由 CheckRedirect 校验目标必须为 https。
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return errors.New("重定向次数过多")
			}
			if req.URL.Scheme != "https" {
				return errors.New("拒绝非 https 的重定向")
			}
			return nil
		},
	}
}

func newAPIRequest(ctx context.Context, method, rawURL string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "nvs-server/"+version.AppVersion+" (auto-update)")
	return req, nil
}

// FetchLatest 拉取指定仓库的最新稳定 Release。
func FetchLatest(ctx context.Context, cfg Config) (*Release, error) {
	if _, err := cfg.Normalize(); err != nil {
		return nil, err
	}
	u := cfg.APIBase + "/repos/" + cfg.Repo + "/releases/latest"
	req, err := newAPIRequest(ctx, http.MethodGet, u)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient(apiTimeout).Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 GitHub Release 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %d", errUnexpectedHTTP, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIBody+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxAPIBody {
		return nil, errors.New("Release 元数据超出大小上限")
	}
	var rel Release
	if err := json.Unmarshal(b, &rel); err != nil {
		return nil, fmt.Errorf("解析 Release 失败: %w", err)
	}
	if rel.Draft || rel.Prerelease || rel.TagName == "" {
		return nil, errors.New("最新 Release 无效或为预发布")
	}
	return &rel, nil
}

// SelectAsset 按当前 GOOS/GOARCH 选择平台压缩包，严格匹配 release.yml 的命名规则。
func SelectAsset(rel *Release) (Asset, error) {
	suffix := AssetSuffix()
	ext := ArchiveExt()
	re := regexp.MustCompile(`^nvs-server_.+_` + regexp.QuoteMeta(suffix) + regexp.QuoteMeta(ext) + `$`)
	for _, a := range rel.Assets {
		if re.MatchString(a.Name) && a.BrowserDownloadURL != "" {
			return a, nil
		}
	}
	return Asset{}, fmt.Errorf("%w: nvs-server_*_%s%s", errReleaseNoAsset, suffix, ext)
}

// FindChecksumAsset 找到同 Release 的 SHA256SUMS。
func FindChecksumAsset(rel *Release) (Asset, error) {
	for _, a := range rel.Assets {
		if a.Name == "SHA256SUMS" && a.BrowserDownloadURL != "" {
			return a, nil
		}
	}
	return Asset{}, errReleaseNoSum
}

// fetchText 拉取小体积文本附件（SHA256SUMS）。
func fetchText(ctx context.Context, rawURL string, limit int64) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", errors.New("附件地址必须为 https")
	}
	req, err := newAPIRequest(ctx, http.MethodGet, rawURL)
	if err != nil {
		return "", err
	}
	resp, err := httpClient(apiTimeout).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %d", errUnexpectedHTTP, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return "", err
	}
	if int64(len(b)) > limit {
		return "", errors.New("校验文件超出大小上限")
	}
	return string(b), nil
}

// parseChecksum 从 SHA256SUMS 文本中提取指定文件的十六进制摘要。
func parseChecksum(sums, filename string) (string, error) {
	for _, line := range strings.Split(sums, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		if len(hash) == 64 && isHex(hash) && name == filename {
			return hash, nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS 中找不到 %s 的校验值", filename)
}

func isHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}
