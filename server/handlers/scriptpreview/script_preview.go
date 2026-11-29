package scriptpreview

import (
	"nvs-server/handlers/hctx"
	"nvs-server/models"
	"nvs-server/scriptmode"
	"nvs-server/utils/infra"

	"github.com/gin-gonic/gin"
	social "nvs-server/models/social"
)

// ==================== 话本气泡体（script mode）预览 ====================

// ScriptPreview POST /api/script-preview { content, novel_id? }
// 编辑器侧实时预览：把「角色：台词」源文渲染成气泡 HTML（全部转义，无 XSS 面）。
// novel_id 存在时校验当前用户是否为该作品的创作成员，避免当成开放渲染服务滥用。
func ScriptPreview(c *gin.Context) {
	var req struct {
		Content string `json:"content"`
		NovelID uint   `json:"novel_id"`
		Mode    string `json:"mode"` // script（纯话本，默认） / mixed（散文与话本混排）
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if len([]rune(req.Content)) > 20000 {
		infra.BadRequest(c, "预览内容过长（上限 20000 字）")
		return
	}
	if req.NovelID > 0 {
		novel, err := models.GetNovelByID(req.NovelID)
		if err != nil {
			infra.NotFound(c, "作品不存在")
			return
		}
		uid := hctx.CurrentUserID(c)
		if uid == 0 {
			infra.Unauthorized(c, "请先登录")
			return
		}
		if novel.AuthorID != uid && hctx.CurrentUserRole(c) != social.RoleAdmin && hctx.CurrentUserRole(c) != social.RolePolice {
			infra.Forbidden(c, "仅作品创作成员可预览")
			return
		}
	}
	lines, speakers := scriptmode.CountDialogue(req.Content)
	html := scriptmode.RenderHTML(req.Content)
	if req.Mode == "mixed" {
		html = scriptmode.RenderMixedHTML(req.Content)
	}
	infra.Success(c, gin.H{
		"html":          html,
		"speakers":      scriptmode.Speakers(req.Content),
		"lines":         lines,
		"speaker_count": speakers,
		"emote_keys":    scriptmode.EmoteKeys(), // 编辑器表情提示
	})
}
