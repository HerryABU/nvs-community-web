package aiworkbench

import (
	"nvs-server/handlers/hctx"
	"nvs-server/utils/infra"
	"strconv"

	"github.com/gin-gonic/gin"
	aiops "nvs-server/models/aiops"
)

// ==================== AI 提示词库（§5.4） ====================

// AiPromptList GET /api/ai/prompts?kind=&q= — 我的提示词 + 平台预设
func AiPromptList(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	list, err := aiops.ListAiPrompts(userID, c.Query("kind"), c.Query("q"))
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	// 去掉 content 之外的无用字段无必要；这里原样返回，前端按需展示
	infra.Success(c, gin.H{
		"list":       list,
		"categories": aiops.ListAiPromptCategories(userID),
	})
}

type aiPromptReq struct {
	Kind     string `json:"kind"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Content  string `json:"content"`
}

// AiPromptCreate POST /api/ai/prompts — 新建自定义提示词
func AiPromptCreate(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	var req aiPromptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	p, err := aiops.CreateAiPrompt(userID, req.Kind, req.Category, req.Title, req.Content)
	if err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, p)
}

// AiPromptUpdate PUT /api/ai/prompts/:id — 修改自定义提示词
func AiPromptUpdate(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	var req aiPromptReq
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := aiops.UpdateAiPrompt(uint(id), userID, req.Kind, req.Category, req.Title, req.Content); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"message": "已保存"})
}

// AiPromptDelete DELETE /api/ai/prompts/:id — 删除自定义提示词
func AiPromptDelete(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if err := aiops.DeleteAiPrompt(uint(id), userID); err != nil {
		infra.BadRequest(c, err.Error())
		return
	}
	infra.Success(c, gin.H{"message": "已删除"})
}

// AiPromptUse POST /api/ai/prompts/:id/use — 记录使用（用于常用排序）
func AiPromptUse(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	p, err := aiops.GetAiPrompt(uint(id), userID)
	if err != nil {
		infra.NotFound(c, "提示词不存在")
		return
	}
	aiops.TouchAiPrompt(p.ID)
	infra.Success(c, gin.H{"message": "ok"})
}
