package selfhost

// ════════════════ 自托管上传安全扫描 ════════════════
//
// 用户上传的源码包在落盘后、提交审核前做静态恶意指令扫描。
// 复用 security.ClassifyScan 的规则库（反弹 shell / 下载执行 / C2 / 挖矿 /
// 凭据窃取等），critical/high 命中即阻断并自动关停项目 + 上报警台；
// medium/low 只记录告警，交人工复核，避免误伤正常的 child_process 等写法。

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"mime/multipart"
	"path/filepath"
	"strings"
	"time"

	"gorm.io/gorm"
	"nvs-server/models"
	"nvs-server/police"
	"nvs-server/security"
)

// ScanVerdict 扫描结论
const (
	ScanClean   = "clean"
	ScanWarn    = "warn"    // medium/low，仅告警
	ScanBlocked = "blocked" // critical/high
	ScanSkipped = "skipped" // 二进制/无法解析，跳过
)

// FileScan 一次上传的扫描结果
type FileScan struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ProjectID uint      `gorm:"not null;index" json:"project_id"`
	UserID    uint      `gorm:"not null;index" json:"user_id"`
	Kind      string    `gorm:"size:16;not null" json:"kind"` // source / binary
	FileName  string    `gorm:"size:256;not null" json:"file_name"`
	Verdict   string    `gorm:"size:16;not null;index" json:"verdict"`
	Threats   string    `gorm:"type:text" json:"threats"`  // JSON，阻断级
	Warnings  string    `gorm:"type:text" json:"warnings"` // JSON，告警级
	Detail    string    `gorm:"type:text" json:"detail"`   // 扫描摘要/跳过原因
	CreatedAt time.Time `json:"created_at"`
}

func (FileScan) TableName() string { return "selfhost_file_scans" }

func MigrateFileScan(db *gorm.DB) error { return db.AutoMigrate(&FileScan{}) }

// 单文件读取上限（解压后），防止 zip bomb 打爆内存
const maxScanFileBytes = 2 << 20
const maxScanTotalBytes = 32 << 20
const maxScanEntries = 2000

// ScanUpload 扫描上传文件，返回结论与命中的威胁/告警。
// 源码包（zip/tar/tar.gz）逐个文本文件扫描；二进制只跳过，不做无意义正则。
func ScanUpload(fh *multipart.FileHeader, kind, name string) (verdict string, threats, warnings []security.Threat, detail string) {
	f, err := fh.Open()
	if err != nil {
		return ScanSkipped, nil, nil, "打开文件失败: " + err.Error()
	}
	defer f.Close()

	if kind == "binary" {
		return ScanSkipped, nil, nil, "可执行文件不做文本特征扫描（正则对二进制无效），由审核流程人工复核"
	}

	ext := strings.ToLower(filepath.Ext(name))
	// 从文件头识别真实格式，不信任扩展名
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	_, _ = f.Seek(0, io.SeekStart)

	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")):
		return scanZip(f, fh.Size, name)
	case bytes.HasPrefix(head, []byte("\x1f\x8b")):
		return scanTarGz(f, fh.Size, name)
	case isTextExt(ext):
		data, err := io.ReadAll(io.LimitReader(f, maxScanFileBytes))
		if err != nil {
			return ScanSkipped, nil, nil, "读取文件失败: " + err.Error()
		}
		return judgeScan(string(data), name)
	default:
		return ScanSkipped, nil, nil, fmt.Sprintf("未知格式（扩展名 %s），跳过文本扫描", ext)
	}
}

func isTextExt(ext string) bool {
	switch ext {
	case ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".py", ".sh", ".bash", ".bat", ".cmd",
		".go", ".java", ".php", ".rb", ".pl", ".ps1", ".lua", ".c", ".cc", ".cpp", ".h", ".cs",
		".html", ".htm", ".vue", ".json", ".yaml", ".yml", ".toml", ".ini", ".env", ".sql",
		".txt", ".md", ".xml", ".conf", ".cfg", ".properties":
		return true
	}
	return false
}

func scanZip(f multipart.File, size int64, name string) (string, []security.Threat, []security.Threat, string) {
	data, err := io.ReadAll(io.LimitReader(f, maxScanTotalBytes<<1))
	if err != nil {
		return ScanSkipped, nil, nil, "读取 ZIP 失败: " + err.Error()
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ScanSkipped, nil, nil, "ZIP 格式非法: " + err.Error()
	}
	return scanEntries(len(zr.File), func(yield func(string, string)) error {
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() || !isTextExt(strings.ToLower(filepath.Ext(zf.Name))) {
				continue
			}
			if zf.UncompressedSize64 > maxScanFileBytes {
				continue
			}
			rc, err := zf.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(rc, maxScanFileBytes))
			rc.Close()
			if err != nil {
				continue
			}
			yield(zf.Name, string(b))
		}
		return nil
	}, name)
}

func scanTarGz(f multipart.File, size int64, name string) (string, []security.Threat, []security.Threat, string) {
	gz, err := gzip.NewReader(io.LimitReader(f, maxScanTotalBytes<<1))
	if err != nil {
		return ScanSkipped, nil, nil, "gzip 格式非法: " + err.Error()
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, maxScanTotalBytes))
	return scanEntries(0, func(yield func(string, string)) error {
		for {
			h, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if h.Typeflag != tar.TypeReg || !isTextExt(strings.ToLower(filepath.Ext(h.Name))) {
				continue
			}
			if h.Size > maxScanFileBytes {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(tr, maxScanFileBytes))
			if err != nil {
				continue
			}
			yield(h.Name, string(b))
		}
	}, name)
}

// scanEntries 汇总多个文件的扫描结果。count=0 表示未知（tar 流），靠 yield 内计数。
func scanEntries(count int, walk func(yield func(string, string)) error, name string) (string, []security.Threat, []security.Threat, string) {
	var allThreats, allWarnings []security.Threat
	scanned, total := 0, 0
	err := walk(func(fileName, content string) {
		if scanned >= maxScanEntries || total >= maxScanTotalBytes {
			return
		}
		scanned++
		total += len(content)
		blocked, t, w := security.ClassifyScan(content, fileName)
		if blocked {
			for _, x := range t {
				x.Detail = fileName + ": " + x.Detail
			}
		}
		for _, x := range w {
			x.Detail = fileName + ": " + x.Detail
		}
		allThreats = append(allThreats, t...)
		allWarnings = append(allWarnings, w...)
	})
	if err != nil {
		return ScanSkipped, nil, nil, "遍历压缩包失败: " + err.Error()
	}
	return judgeResult(len(allThreats) > 0, allThreats, allWarnings,
		fmt.Sprintf("扫描 %d 个文本文件，命中 %d 个阻断级 / %d 个告警级", scanned, len(allThreats), len(allWarnings)))
}

func judgeScan(content, name string) (string, []security.Threat, []security.Threat, string) {
	blocked, t, w := security.ClassifyScan(content, name)
	return judgeResult(blocked, t, w, "")
}

func judgeResult(blocked bool, t, w []security.Threat, detail string) (string, []security.Threat, []security.Threat, string) {
	switch {
	case blocked:
		return ScanBlocked, t, w, detail
	case len(w) > 0:
		return ScanWarn, t, w, detail
	default:
		return ScanClean, t, w, detail
	}
}

// SaveScan 落库扫描结果
func SaveScan(s *FileScan) error {
	return models.DB.Create(s).Error
}

// RecentScans 最近扫描记录（管理员用）
func RecentScans(limit int) ([]FileScan, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var list []FileScan
	err := models.DB.Order("id DESC").Limit(limit).Find(&list).Error
	return list, err
}

// IsUserBanned 用户是否因自托管恶意行为被封禁
func IsUserBanned(userID uint) bool {
	v := models.GetPlatformConfig(fmt.Sprintf("selfhost_banned_%d", userID))
	return v == "true"
}

// BanUser 封禁/解封用户的自托管功能
func BanUser(userID uint, banned bool, reason string) error {
	v := "false"
	if banned {
		v = "true"
	}
	if err := models.SetPlatformConfig(fmt.Sprintf("selfhost_banned_%d", userID), v); err != nil {
		return err
	}
	return models.SetPlatformConfig(fmt.Sprintf("selfhost_banned_%d_reason", userID), reason)
}

// HandleMaliciousUpload 恶意上传的统一处置：关停项目 + 上报警台 + 审计。
//
// operatorID 为触发上传的用户（本人），警台工单的 requesterID 用 0 表示系统自动建单。
// 封禁用户功能不在这里直接执行：单次命中可能是误报，先关停项目让管理员复核，
// 重复恶意由管理员在后台显式封禁（BanUser）。
func HandleMaliciousUpload(p *Project, scan *FileScan, operatorID uint) {
	// 1. 立即关停项目（撤销路由，Stop 后不再转发）
	_ = SuspendProject(p.ID, 0, true,
		fmt.Sprintf("自动关停：上传文件 %s 命中恶意指令（%s），扫描记录 #%d",
			scan.FileName, scan.Verdict, scan.ID))

	// 2. 上报警台（系统自动建单，高优先级）
	_, _ = police.Create(0, police.CreateInput{
		Kind:     police.KindAbuse,
		Priority: police.PriHigh,
		Title:    "自托管上传命中恶意指令",
		Summary: fmt.Sprintf("项目 %s（ID %d，用户 %d）上传 %s 命中：%s。扫描记录 #%d",
			p.Name, p.ID, p.UserID, scan.FileName, scan.Threats, scan.ID),
		SubjectUserID: p.UserID,
		Evidence:      fmt.Sprintf("selfhost_file_scans:%d", scan.ID),
		DueHours:      24,
	})

	// 3. 审计落 trace（与既有审核日志同一张表）
	_ = addLog(p.ID, operatorID, "security_block",
		fmt.Sprintf("自动处置：文件 %s 命中恶意指令，项目已关停，警台已告警", scan.FileName))
}
