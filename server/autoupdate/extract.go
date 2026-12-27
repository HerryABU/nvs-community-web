package autoupdate

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxUncompressedBinary = 300 << 20 // 单个可执行文件解压上限 300MB
	maxArchiveEntries     = 64
)

// ExtractBinary 从已校验的压缩包中提取唯一的可执行文件到 data/updates/pending/<version>/。
// 安全边界：
//   - 只接受路径恰好为 nvs-server / nvs-server.exe 的普通文件；
//   - 拒绝任何目录、符号链接、路径穿越与多余文件；
//   - 解压大小有硬上限，避免 zip bomb。
func ExtractBinary(archivePath, version string) (string, error) {
	if err := checkArchiveMagic(archivePath); err != nil {
		return "", err
	}
	if err := ensureDirs(); err != nil {
		return "", err
	}
	wantName := BinaryName()
	targetDir := filepath.Join(updatesRoot(), "pending", version)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return "", err
	}
	targetPath := filepath.Join(targetDir, wantName)
	tmpPath := targetPath + ".part"
	_ = os.Remove(tmpPath)

	var found bool
	var err error
	if strings.HasSuffix(archivePath, ".zip") {
		found, err = extractZipBinary(archivePath, tmpPath)
	} else {
		found, err = extractTarGzBinary(archivePath, tmpPath)
	}
	if err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if !found {
		return "", fmt.Errorf("压缩包内未找到可执行文件 %s", wantName)
	}
	if err := os.Chmod(tmpPath, 0755); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if err := os.Rename(tmpPath, targetPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return targetPath, nil
}

func isExpectedBinary(name string) bool {
	// 允许归档内的 "./nvs-server" 形式，但绝不允许子目录
	clean := strings.TrimPrefix(strings.TrimPrefix(name, "./"), "/")
	return clean == "nvs-server" || clean == "nvs-server.exe"
}

func extractZipBinary(archivePath, dest string) (bool, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return false, err
	}
	defer zr.Close()
	if len(zr.File) > maxArchiveEntries || len(zr.File) == 0 {
		return false, errors.New("压缩包条目数量异常")
	}
	for _, f := range zr.File {
		if !isExpectedBinary(f.Name) || f.FileInfo().IsDir() {
			continue
		}
		if f.FileInfo().Mode()&os.ModeSymlink != 0 {
			return false, errors.New("压缩包包含符号链接，已拒绝")
		}
		if f.UncompressedSize64 > maxUncompressedBinary {
			return false, errors.New("二进制文件超出解压上限")
		}
		rc, err := f.Open()
		if err != nil {
			return false, err
		}
		written, copyErr := copyLimited(dest, rc)
		_ = rc.Close()
		if copyErr != nil {
			return false, copyErr
		}
		if written == 0 {
			return false, errors.New("解压出的二进制为空")
		}
		return true, nil
	}
	return false, nil
}

func extractTarGzBinary(archivePath, dest string) (bool, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return false, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	entries := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
		entries++
		if entries > maxArchiveEntries {
			return false, errors.New("压缩包条目数量异常")
		}
		if !isExpectedBinary(hdr.Name) {
			continue
		}
		if hdr.Typeflag != tar.TypeReg && hdr.Typeflag != tar.TypeRegA {
			return false, errors.New("压缩包包含非普通文件，已拒绝")
		}
		if hdr.Size > maxUncompressedBinary || hdr.Size <= 0 {
			return false, errors.New("二进制文件大小异常")
		}
		written, copyErr := copyLimited(dest, tr)
		if copyErr != nil {
			return false, copyErr
		}
		if written == 0 {
			return false, errors.New("解压出的二进制为空")
		}
		return true, nil
	}
	return false, nil
}

func copyLimited(dest string, r io.Reader) (int64, error) {
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, io.LimitReader(r, maxUncompressedBinary+1))
	closeErr := out.Close()
	if copyErr != nil {
		return 0, copyErr
	}
	if closeErr != nil {
		return 0, closeErr
	}
	if n > maxUncompressedBinary {
		return 0, errors.New("二进制文件超出解压上限")
	}
	return n, nil
}
