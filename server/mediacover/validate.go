package mediacover

// ════════════════ 输入媒体格式校验 ════════════════
//
// ffmpeg 本身可信，但解析的是用户上传的字节——历史上 ffmpeg 解析畸形
// 媒体文件的 CVE 很多（堆溢出 / UAF / 越界读）。不能把任意文件直接喂给
// ffmpeg。这里在调用前按文件头识别真实容器格式，不信任扩展名，
// 并限制文件大小，挡掉明显的伪装文件与超大输入。
//
// ⚠️ 这是第一道闸门，不是沙箱：格式头正确不代表内容无害。
// 真正的边界靠 runner.go 的资源限制与可选隔离环境。

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// 默认输入上限：2GB（超过这个体积的封面抽帧请求不合理）
const MaxInputBytes int64 = 2 << 30

// 读多少字节做文件头识别
const magicSize = 64

var (
	ErrInputTooLarge = errors.New("媒体文件超过大小上限")
	ErrBadFormat     = errors.New("不是受支持的媒体文件格式")
)

// mediaKind 识别出的媒体大类
type mediaKind string

const (
	kindVideo mediaKind = "video"
	kindAudio mediaKind = "audio"
)

// ValidateMediaForFrame 校验「抽帧/时长解析」的输入：必须是视频容器。
func ValidateMediaForFrame(path string) (mediaKind, error) {
	return validate(path, true)
}

// ValidateMediaForMark 校验「AIGC 标识烧录」的输入：视频或音频容器均可。
func ValidateMediaForMark(path string) (mediaKind, error) {
	return validate(path, false)
}

func validate(path string, videoOnly bool) (mediaKind, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("读取媒体文件失败: %w", err)
	}
	if st.IsDir() {
		return "", ErrBadFormat
	}
	if st.Size() > MaxInputBytes {
		return "", ErrInputTooLarge
	}
	if st.Size() < 12 {
		return "", ErrBadFormat
	}

	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开媒体文件失败: %w", err)
	}
	defer f.Close()
	buf := make([]byte, magicSize)
	n, err := io.ReadFull(f, buf)
	if err != nil && n < 12 {
		return "", ErrBadFormat
	}
	magic := buf[:n]

	if k, ok := detectContainer(magic); ok {
		if videoOnly && k != kindVideo {
			return "", fmt.Errorf("%w：需要视频文件，实际是音频容器", ErrBadFormat)
		}
		return k, nil
	}
	return "", fmt.Errorf("%w：文件头无法识别（不是 MP4/WebM/MKV/AVI/MOV/FLV/MPEG/TS 等媒体容器）", ErrBadFormat)
}

// detectContainer 按文件头 magic bytes 识别容器，不信任扩展名。
func detectContainer(b []byte) (mediaKind, bool) {
	if len(b) < 12 {
		return "", false
	}
	// MP4 / MOV / M4A：4 字节长度 + "ftyp"（ISO BMFF）
	if b[4] == 'f' && b[5] == 't' && b[6] == 'y' && b[7] == 'p' {
		// major brand 判断是纯音频 M4A 还是视频 MP4/MOV
		brand := string(b[8:12])
		if brand == "M4A " || brand == "M4B " {
			return kindAudio, true
		}
		return kindVideo, true
	}
	// Matroska / WebM：EBML 头 1A 45 DF A3
	if b[0] == 0x1A && b[1] == 0x45 && b[2] == 0xDF && b[3] == 0xA3 {
		// WebM 的 DocType 在 EBML 头里；统一按视频处理（抽帧失败会降级）
		return kindVideo, true
	}
	// AVI：RIFF....AVI
	if string(b[0:4]) == "RIFF" && string(b[8:12]) == "AVI " {
		return kindVideo, true
	}
	// WAV：RIFF....WAVE
	if string(b[0:4]) == "RIFF" && string(b[8:12]) == "WAVE" {
		return kindAudio, true
	}
	// FLV
	if b[0] == 'F' && b[1] == 'L' && b[2] == 'V' && b[3] == 0x01 {
		return kindVideo, true
	}
	// MPEG-PS / MPEG-TS
	if b[0] == 0x00 && b[1] == 0x00 && b[2] == 0x01 && (b[3] == 0xBA || b[3] == 0xB3) {
		return kindVideo, true
	}
	if b[0] == 0x47 && len(b) > 188 && b[188] == 0x47 {
		return kindVideo, true
	}
	// MP3：ID3 或 MPEG 帧同步
	if string(b[0:3]) == "ID3" || (b[0] == 0xFF && (b[1]&0xE0) == 0xE0) {
		return kindAudio, true
	}
	// FLAC / OGG
	if string(b[0:4]) == "fLaC" {
		return kindAudio, true
	}
	if string(b[0:4]) == "OggS" {
		return kindAudio, true
	}
	return "", false
}

// KindLabel 给日志/提示用
func KindLabel(k mediaKind) string {
	if k == kindVideo {
		return "视频"
	}
	if strings.TrimSpace(string(k)) == "" {
		return "未知"
	}
	return "音频"
}
