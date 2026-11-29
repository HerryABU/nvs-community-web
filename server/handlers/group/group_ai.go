package grouphandler

import (
	"fmt"
	"nvs-server/groups"
	"nvs-server/oc"
	"nvs-server/security"
	"nvs-server/utils/infra"
	"strconv"
	"strings"
	"sync"
	"time"

	"nvs-server/aicall"
	"nvs-server/models"

	"github.com/gin-gonic/gin"
	ai "nvs-server/models/ai"
	wallet "nvs-server/models/wallet"
)

// ==================== 群组 @ai 智能体（群内机器人） ====================
// 触发条件：Group.AiEnabled = true 且正文包含 @ai / @智能体名。
// 身份：复用平台机器人账号（EnsureAiBotUser），权限等同普通群成员（只能发帖/回复，不能管理群）。
// 计费：消耗发起人（免费额度优先 → 代币），与评论区机器人、AI 工作台共用同一账本。
// 安全：输入/输出都过违禁词；输出带「AI 生成 + 模型」标识；按群 × 人限流。

var (
	groupAiMu     sync.Mutex
	groupAiRecent = map[string]time.Time{} // key: group:post → 最近触发

	// 群内多 AI 角色轮选游标（round robin）：@ai 未指定角色时依次发言
	groupAiRoleMu     sync.Mutex
	groupAiRoleCursor = map[uint]uint{}
)

const groupAiDedupWindow = 60 * time.Second

// maybeTriggerGroupAi 新帖触发（机器人在该帖下回复）
func maybeTriggerGroupAi(g *groups.Group, postID, triggerUser uint, title, content string) {
	triggerGroupAi(g, postID, triggerUser, title+"\n"+content)
}

// maybeTriggerGroupAiReply 回帖触发（机器人跟帖回复）
func maybeTriggerGroupAiReply(g *groups.Group, postID, triggerUser uint, content string, replyID uint) {
	triggerGroupAi(g, postID, triggerUser, content)
}

func triggerGroupAi(g *groups.Group, postID, triggerUser uint, content string) {
	if g == nil || !g.AiEnabled || !ai.IsAiEnabled() || !ai.IsAiBotEnabled() {
		return
	}
	agentName, prompt, ok := ai.ParseAiBotInvocation(content)
	if !ok || strings.TrimSpace(prompt) == "" {
		return
	}
	cfg := ai.GetAiBotConfig()
	if !ai.CheckAiBotQuota(triggerUser, cfg.DailyLimit) {
		return // 超限静默（前端在 AI 设置里可见剩余次数）
	}
	key := fmt.Sprintf("%d:%d", g.ID, postID)
	groupAiMu.Lock()
	if last, seen := groupAiRecent[key]; seen && time.Since(last) < groupAiDedupWindow {
		groupAiMu.Unlock()
		return
	}
	groupAiRecent[key] = time.Now()
	groupAiMu.Unlock()

	groupID, agentID, post := g.ID, g.AiAgentID, postID
	question := prompt
	if len([]rune(question)) > 800 {
		question = string([]rune(question)[:800]) + "…"
	}
	go func() {
		defer func() { _ = recover() }()
		generateGroupAiReply(groupID, agentID, post, triggerUser, agentName, question, cfg)
	}()
}

// pickGroupAiRole 从群内 AI 角色（oc_agents）中选一个：
//   - @角色名 指定时按角色卡名精确匹配；
//   - 未指定时 round robin 依次发言（多 AI 轮流，避免总是同一个）。
//
// 返回人设提示词与角色名；群内无启用角色返回 ok=false（回退平台智能体）。
func pickGroupAiRole(groupID uint, wantName string) (persona, displayName string, ok bool) {
	agents, err := oc.ListAgents(groupID)
	if err != nil || len(agents) == 0 {
		return "", "", false
	}
	enabled := make([]oc.Agent, 0, len(agents))
	for _, a := range agents {
		if a.Enabled {
			enabled = append(enabled, a)
		}
	}
	if len(enabled) == 0 {
		return "", "", false
	}
	want := strings.TrimSpace(wantName)
	var picked *oc.Agent
	if want != "" {
		for i := range enabled {
			if enabled[i].CharacterName == want {
				picked = &enabled[i]
				break
			}
		}
		if picked == nil {
			return "", "", false
		}
	} else {
		groupAiRoleMu.Lock()
		idx := groupAiRoleCursor[groupID] % uint(len(enabled))
		groupAiRoleCursor[groupID]++
		groupAiRoleMu.Unlock()
		picked = &enabled[idx]
	}
	ch, err := oc.GetCharacterByID(picked.CharacterID)
	if err != nil || ch == nil {
		return "", "", false
	}
	return oc.BuildOcPersona(ch), ch.Name, true
}

// generateGroupAiReply 异步生成并以机器人身份回帖
func generateGroupAiReply(groupID, agentID, postID, triggerUser uint, agentName, question string, cfg ai.AiBotConfig) {
	// 人设：群内多 AI 角色（OC）优先——@角色名 指定或 round robin 轮选；
	// 群内没有角色时回退群绑定的平台智能体，再回退平台默认。
	systemPrompt := "你是群组里的 AI 助手，回答简洁、贴合讨论，直接输出内容，不要解释。"
	roleName := ""
	if persona, name, ok := pickGroupAiRole(groupID, agentName); ok {
		systemPrompt = persona + "\n（请以该角色身份、按其说话风格简洁回复，直接输出内容）"
		roleName = name
	} else {
		pickedID := agentID
		if pickedID == 0 && cfg.AgentID > 0 {
			pickedID = cfg.AgentID
		}
		if pickedID > 0 {
			if a, aerr := ai.GetAiAgent(pickedID); aerr == nil && a.Enabled {
				systemPrompt = ai.BuildAgentPersona(a) + "\n（请以该人设简洁回复，直接输出内容）"
			}
		}
	}

	// 统一调用入口：按路由策略选模型，失败自动降级并在正文里明确提示（不静默换模型）
	res, aerr := aicall.Complete(aicall.Request{
		PayerID: triggerUser, Scene: "group_bot", Action: "group_bot",
		RefType: "group_post", RefID: postID,
		System: systemPrompt, User: question,
		MaxTokens: 512, Temperature: 0.7,
	})
	if aerr != nil {
		return
	}
	ai.RecordAiBotUsage(triggerUser)

	botID, berr := ai.EnsureAiBotUser()
	if berr != nil {
		return
	}
	// 输出侧过违禁词（与用户投稿同一套规则）
	cleaned, _ := security.ApplyBadWords(res.Content, "group")
	byline := "AI 生成"
	if roleName != "" {
		byline = roleName + " · AI 生成"
	}
	body := cleaned + "\n\n—— " + byline + " · " + res.ModelName
	if res.Cost > 0 {
		body += fmt.Sprintf(" · 消耗 %d %s", res.Cost, wallet.GetTokenName())
	}
	if note := res.Notice(); note != "" {
		body += "\n—— " + note
	}
	reply := &groups.GroupPostReply{
		GroupID: groupID, PostID: postID, UserID: botID,
		Content: body, Status: groups.GroupPostPublished, CreatedAt: time.Now(),
	}
	if err := models.DB.Create(reply).Error; err != nil {
		return
	}
	models.DB.Model(&groups.GroupPostReply{}).Where("id = ?", reply.ID).Update("status", groups.GroupPostPublished)
	models.DB.Model(&groups.GroupPost{}).Where("id = ?", postID).
		UpdateColumn("reply_cnt", models.DB.Raw("reply_cnt + 1"))
}

// AiStatus GET /api/groups/:id/ai —— 群 AI 可用性（前端展示 @ai 提示）
func AiStatus(c *gin.Context) {
	id64, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	id := uint(id64)
	if id == 0 {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	g, err := groups.GetGroup(id)
	if err != nil {
		infra.NotFound(c, "群组不存在")
		return
	}
	agentName := ""
	if g.AiAgentID > 0 {
		if a, aerr := ai.GetAiAgent(g.AiAgentID); aerr == nil {
			agentName = a.Name
		}
	}
	roleCount := 0
	if agents, aerr := oc.ListAgents(g.ID); aerr == nil {
		for _, a := range agents {
			if a.Enabled {
				roleCount++
			}
		}
	}
	infra.Success(c, gin.H{
		"enabled":    g.AiEnabled && ai.IsAiEnabled() && ai.IsAiBotEnabled(),
		"agent_id":   g.AiAgentID,
		"agent_name": agentName,
		"role_count": roleCount,
	})
}
