package autoupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const downloadTimeout = 10 * time.Minute

// updatesRoot 更新文件存放目录（默认相对 exe 所在目录，main.go 已 chdir 到 exe 目录）。
// 可用 NVS_AUTO_UPDATE_DIR 指向可写目录（例如只读部署场景）。
func updatesRoot() string {
	if p := strings.TrimSpace(os.Getenv("NVS_AUTO_UPDATE_DIR")); p != "" {
		return p
	}
	return filepath.Join("data", "updates")
}

func ensureDirs() error {
	for _, d := range []string{
		updatesRoot(),
		filepath.Join(updatesRoot(), "downloads"),
		filepath.Join(updatesRoot(), "pending"),
	} {
		if err := os.MkdirAll(d, 0755); err != nil {
			return fmt.Errorf("创建更新目录失败: %w", err)
		}
	}
	return nil
}

// Download 下载平台资产并逐字节校验 SHA256SUMS，校验通过后原子落盘。
// 返回压缩包绝对路径与校验值。
func Download(ctx context.Context, rel *Release, asset Asset) (string, string, error) {
	sumAsset, err := FindChecksumAsset(rel)
	if err != nil {
		return "", "", err
	}
	sums, err := fetchText(ctx, sumAsset.BrowserDownloadURL, maxSumBody)
	if err != nil {
		return "", "", fmt.Errorf("拉取 SHA256SUMS 失败: %w", err)
	}
	want, err := parseChecksum(sums, asset.Name)
	if err != nil {
		return "", "", err
	}
	if err := ensureDirs(); err != nil {
		return "", "", err
	}
	if err := validateAssetURL(asset.BrowserDownloadURL); err != nil {
		return "", "", err
	}

	finalPath := filepath.Join(updatesRoot(), "downloads", asset.Name)
	partPath := finalPath + ".part"
	// 已有同版本且校验通过的包直接复用，避免重复下载 100MB
	if info, err := os.Stat(finalPath); err == nil && (asset.Size <= 0 || info.Size() == asset.Size) {
		if got, err := hashFile(finalPath); err == nil && got == want {
			return finalPath, want, nil
		}
	}
	_ = os.Remove(partPath)

	req, err := newAPIRequest(ctx, http.MethodGet, asset.BrowserDownloadURL)
	if err != nil {
		return "", "", err
	}
	resp, err := httpClient(downloadTimeout).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("下载更新包失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("%w: %d", errUnexpectedHTTP, resp.StatusCode)
	}
	if asset.Size > 0 && resp.ContentLength > 0 && resp.ContentLength > maxAssetBytes {
		return "", "", errors.New("更新包超出大小上限")
	}

	out, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	written, err := io.Copy(io.MultiWriter(out, h), io.LimitReader(resp.Body, maxAssetBytes+1))
	closeErr := out.Close()
	if err != nil {
		_ = os.Remove(partPath)
		return "", "", fmt.Errorf("写入更新包失败: %w", err)
	}
	if closeErr != nil {
		_ = os.Remove(partPath)
		return "", "", closeErr
	}
	if written > maxAssetBytes {
		_ = os.Remove(partPath)
		return "", "", errors.New("更新包超出大小上限")
	}
	if asset.Size > 0 && written != asset.Size {
		_ = os.Remove(partPath)
		return "", "", fmt.Errorf("更新包大小不符：期望 %d，实际 %d", asset.Size, written)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, want) {
		_ = os.Remove(partPath)
		return "", "", fmt.Errorf("SHA256 校验失败：期望 %s，实际 %s", want, got)
	}
	if err := checkArchiveMagic(partPath); err != nil {
		_ = os.Remove(partPath)
		return "", "", err
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		return "", "", err
	}
	return finalPath, got, nil
}

func validateAssetURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return errors.New("更新包地址必须为 https")
	}
	return nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// checkArchiveMagic 按文件头确认压缩包类型，不信任扩展名。
func checkArchiveMagic(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var head [4]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return errors.New("更新包为空或已损坏")
	}
	switch {
	case head[0] == 'P' && head[1] == 'K' && head[2] == 3 && head[3] == 4:
		if ArchiveExt() != ".zip" {
			return errors.New("更新包格式与当前平台不符")
		}
	case head[0] == 0x1f && head[1] == 0x8b:
		if ArchiveExt() != ".tar.gz" {
			return errors.New("更新包格式与当前平台不符")
		}
	default:
		return errors.New("更新包不是有效的 zip/tar.gz")
	}
	return nil
}

// nowISO 统一时间戳格式。
func nowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}
