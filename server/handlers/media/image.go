package media

import (
	"bytes"
	"fmt"
	"image"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"nvs-server/utils/infra"
	"os"
	"path/filepath"
	"strings"
	"time"

	"nvs-server/config"
	"nvs-server/handlers/hctx"
	"nvs-server/models"

	"github.com/gin-gonic/gin"
	"github.com/microcosm-cc/bluemonday"
	"golang.org/x/image/webp"
)

// POST /api/author/image — 作者上传图片（重新编码防图片马）
func UploadImage(c *gin.Context) {
	userID := hctx.CurrentUserID(c)

	file, header, err := c.Request.FormFile("image")
	if err != nil {
		infra.BadRequest(c, "请选择要上传的图片")
		return
	}
	defer file.Close()

	// 安全检查：限制文件大小（最大 10MB）
	const maxSize = 10 * 1024 * 1024
	if header.Size > maxSize {
		infra.BadRequest(c, "图片大小不能超过 10MB")
		return
	}

	// 安全检查：只允许图片类型（含 webp）
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExts := map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true}
	if !allowedExts[ext] {
		infra.BadRequest(c, "只支持 JPG/PNG/GIF/WebP 格式的图片")
		return
	}

	// 读取原始数据
	rawData, err := io.ReadAll(file)
	if err != nil {
		infra.InternalError(c, "读取图片失败")
		return
	}
	// 空/过小文件防护（magic bytes 读取会越界）
	if len(rawData) < 8 {
		infra.BadRequest(c, "图片文件为空或已损坏")
		return
	}

	// 按文件头嗅探实际格式（扩展名仅作准入，实际格式以内容为准，
	// 兼容 WebP 内容配 .jpg 后缀等合法场景；防马由「解码重编码」保证）
	actual := SniffImageFormat(rawData)
	if actual == "" {
		infra.BadRequest(c, "无法识别的图片格式（支持 JPG/PNG/GIF/WebP）")
		return
	}

	// 验证 MIME 类型（第二层防护）
	contentType := http.DetectContentType(rawData)
	if !strings.HasPrefix(contentType, "image/") {
		infra.BadRequest(c, "文件不是有效的图片格式")
		return
	}

	// 重新编码：解码 → 丢弃所有元数据和隐藏 payload → 重新编码（防图片马）
	var img image.Image
	if actual == "webp" {
		img, err = webp.Decode(bytes.NewReader(rawData))
	} else {
		img, _, err = image.Decode(bytes.NewReader(rawData))
	}
	if err != nil {
		infra.BadRequest(c, "无法解码图片，文件可能已损坏")
		return
	}

	// 创建上传目录
	imgDir := filepath.Join(config.UploadDir, "images")
	if err := os.MkdirAll(imgDir, 0755); err != nil {
		infra.InternalError(c, "无法创建图片目录，请检查 data/uploads 权限: "+err.Error())
		return
	}

	// 先编码到内存 buffer，确定最终格式后再写文件（避免后缀不一致）
	var buf bytes.Buffer
	outExt := ".png"
	encodeErr := png.Encode(&buf, img)
	if encodeErr != nil {
		buf.Reset()
		encodeErr = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90})
		if encodeErr != nil {
			buf.Reset()
			encodeErr = gif.Encode(&buf, img, nil)
			if encodeErr != nil {
				infra.InternalError(c, "图片编码失败")
				return
			}
			outExt = ".gif"
		} else {
			outExt = ".jpg"
		}
	}

	filename := fmt.Sprintf("img_%d_%d%s", userID, time.Now().UnixNano(), outExt)
	imgPath := filepath.Join(imgDir, filename)

	if err := os.WriteFile(imgPath, buf.Bytes(), 0644); err != nil {
		infra.InternalError(c, "保存图片失败")
		return
	}

	imageURL := fmt.Sprintf("/uploads/images/%s", filename)
	infra.Success(c, gin.H{
		"url":     imageURL,
		"message": "图片上传成功",
	})
}

// SniffImageFormat 按文件头嗅探图片实际格式，返回 "jpeg"/"png"/"gif"/"webp"/"bmp"/""。
// 兼容「扩展名与实际内容不符」的合法图片（如 WebP 内容但命名为 .jpg）。
func SniffImageFormat(data []byte) string {
	if len(data) < 12 {
		return ""
	}
	switch {
	case data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF:
		return "jpeg"
	case data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47:
		return "png"
	case data[0] == 'G' && data[1] == 'I' && data[2] == 'F' && data[3] == '8':
		return "gif"
	case data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F' && string(data[8:12]) == "WEBP":
		return "webp"
	case data[0] == 'B' && data[1] == 'M':
		return "bmp"
	}
	return ""
}

// hasImageMagicBytes 验证文件头魔术字节是否匹配声称的扩展名
func hasImageMagicBytes(data []byte, ext string) bool {
	switch ext {
	case ".jpg", ".jpeg":
		return data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF
	case ".png":
		return data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4E && data[3] == 0x47 &&
			data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A
	case ".gif":
		return data[0] == 'G' && data[1] == 'I' && data[2] == 'F' && data[3] == '8'
	case ".webp":
		return data[0] == 'R' && data[1] == 'I' && data[2] == 'F' && data[3] == 'F'
	case ".bmp":
		return data[0] == 'B' && data[1] == 'M'
	default:
		return false
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// PUT /api/author/profile — 更新作者资料（昵称、签名、简介、头像、隔离开关）
func UpdateAuthorProfile(c *gin.Context) {
	userID := hctx.CurrentUserID(c)

	var req struct {
		Nickname    *string `json:"nickname"`
		Signature   *string `json:"signature"`
		Bio         *string `json:"bio"`          // 个人简介（主页展示，可多行）
		AvatarURL   *string `json:"avatar_url"`   // 头像地址（站内 /uploads/... 或 http(s)）
		WallEnabled *bool   `json:"wall_enabled"` // 针对某个作品
		NovelID     *uint   `json:"novel_id"`     // 可选：指定作品
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}

	// 更新昵称（用户可自行修改）
	if req.Nickname != nil {
		nick := strings.TrimSpace(*req.Nickname)
		n := len([]rune(nick))
		if n < 1 || n > 32 {
			infra.BadRequest(c, "昵称长度需为 1-32 个字符")
			return
		}
		// 昵称不允许使用控制字符与 HTML 标签
		nick = bluemonday.StrictPolicy().Sanitize(nick)
		models.DB.Model(&models.User{}).Where("id = ?", userID).Update("nickname", nick)
	}

	// 更新签名
	if req.Signature != nil {
		sig := strings.TrimSpace(*req.Signature)
		if len([]rune(sig)) > 128 {
			infra.BadRequest(c, "签名不能超过128个字符")
			return
		}
		models.DB.Model(&models.User{}).Where("id = ?", userID).Update("signature", bluemonday.StrictPolicy().Sanitize(sig))
	}

	// 更新个人简介（主页展示；保留换行，剥标签）
	if req.Bio != nil {
		bio := strings.TrimSpace(*req.Bio)
		if len([]rune(bio)) > 500 {
			infra.BadRequest(c, "简介不能超过 500 个字符")
			return
		}
		bio = bluemonday.StrictPolicy().Sanitize(bio)
		models.DB.Model(&models.User{}).Where("id = ?", userID).Update("bio", bio)
	}

	// 更新头像地址：只接受站内上传路径或 http(s) 图片，禁止 javascript:/data:text 等
	if req.AvatarURL != nil {
		av := strings.TrimSpace(*req.AvatarURL)
		if len(av) > 512 {
			infra.BadRequest(c, "头像地址过长")
			return
		}
		if av != "" && !isSafeAvatarURL(av) {
			infra.BadRequest(c, "头像地址仅支持站内上传（/uploads/...）或 http(s) 链接")
			return
		}
		models.DB.Model(&models.User{}).Where("id = ?", userID).Update("avatar_url", av)
	}

	// 更新作品隔离墙开关
	if req.WallEnabled != nil && req.NovelID != nil {
		models.DB.Model(&models.Novel{}).
			Where("id = ? AND author_id = ?", *req.NovelID, userID).
			Update("wall_enabled", *req.WallEnabled)
	}

	infra.SuccessMessage(c, "更新成功", nil)
}

// isSafeAvatarURL 头像地址白名单：站内相对上传路径 / 或 http(s) 绝对地址。
// 显式拒绝 javascript:、data:（可承载 SVG 脚本）、协议相对 //evil.com 等。
func isSafeAvatarURL(u string) bool {
	if strings.HasPrefix(u, "/uploads/") || strings.HasPrefix(u, "/static/") {
		return true
	}
	lower := strings.ToLower(u)
	return strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://")
}
