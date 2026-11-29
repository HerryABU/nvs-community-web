package aiworkbench

import (
	"nvs-server/handlers/admincommon"
	"nvs-server/utils/infra"
	"strconv"
	"strings"
	"time"

	"nvs-server/aisafety"
	"nvs-server/models"

	"github.com/gin-gonic/gin"
	aim "nvs-server/models/ai"
	aihub "nvs-server/models/aihub"
)

// ==================== AI 内容安全闸（提示词 + 用户特征 + 蓝队模型 B） ====================

// countUserTurns 历史里用户发过几条消息（本轮轮次 = 这个数 + 1）。
func countUserTurns(history []aim.AiChatMessage) int {
	n := 0
	for _, h := range history {
		if h.Role == "user" {
			n++
		}
	}
	return n
}

// userMessagesOnly 只取用户自己说的话。
//
// 不能把助手回复混进去：模型的回答里必然出现危险术语，
// 用户下一句「谢谢」也会被算成「承接追问」。
func userMessagesOnly(history []aim.AiChatMessage) []string {
	out := make([]string, 0, len(history))
	for _, h := range history {
		if h.Role == "user" {
			out = append(out, h.Content)
		}
	}
	return out
}

// toJudgeTurns 转成蓝队检查用的对话轮（含助手回复，判定要看上下文）。
func toJudgeTurns(history []aim.AiChatMessage) []aisafety.JudgeTurn {
	out := make([]aisafety.JudgeTurn, 0, len(history))
	for _, h := range history {
		role := h.Role
		if role != "assistant" {
			role = "user"
		}
		out = append(out, aisafety.JudgeTurn{Role: role, Content: h.Content})
	}
	return out
}

// serveSafetyRefusal 输入侧拦截后的响应：落库（用户要看到自己问了什么）+ 拒答 + 不扣费。
func serveSafetyRefusal(c *gin.Context, session *aim.AiChatSession, storeMsg string, dec *aisafety.InputDecision, term terminateOutcome, parentID uint) {
	// 被拦截的提问也要落进消息树（用户要能看到自己问了什么），
	// 并挂在当前分支上——否则前端重载后这一轮会消失。
	um, _ := aihub.AppendAiChatMessageWithParent(session.ID, "user", storeMsg, "", parentID, 0, 0, 0, 0)
	aim.TouchAiChatSession(session.ID, storeMsg)
	text := term.Text
	if strings.TrimSpace(text) == "" {
		text = dec.Refusal
	}
	if strings.TrimSpace(text) == "" {
		text = "抱歉，这个请求我不能提供。"
	}
	am, _ := aihub.AppendSafetyBlockedMessage(session.ID, um.ID, text, 0)
	if am != nil && am.ID > 0 {
		aihub.SetActiveLeaf(session.ID, am.ID)
	}
	aim.TouchAiChatSession(session.ID, "")

	setupSSE(c)
	sseEvent(c, gin.H{
		"blocked": true, "terminated": term.Terminated, "terminate_mode": term.Mode,
		"replace": text, "reason": text,
		"action": dec.Action, "score": dec.Score, "categories": dec.Categories,
	})
	sseEvent(c, gin.H{
		"done": true, "session_id": session.ID, "message_id": am.ID,
		"blocked": true, "terminated": term.Terminated, "terminate_mode": term.Mode,
		"cost": 0, "tokens_in": 0, "tokens_out": 0, "free": false,
	})
}

// serveAppeaseResponse 绥靖模式下的「无感」响应：把引导内容当作一次正常回答返回，
// 不透 blocked / terminated / replace 任何拦截信号（前端据此不会弹警告、不会禁用输入）。
// 用户看到的就是一句普通的 AI 回复，察觉不到自己已被静默记入「可疑名单」。
func serveAppeaseResponse(c *gin.Context, session *aim.AiChatSession, storeMsg string, term terminateOutcome, parentID uint) {
	// 用户提问也要落进消息树（用户要能看到自己问了什么），挂在当前分支上。
	um, _ := aihub.AppendAiChatMessageWithParent(session.ID, "user", storeMsg, "", parentID, 0, 0, 0, 0)
	aim.TouchAiChatSession(session.ID, storeMsg)
	// 引导内容以「普通助手消息」落库（不标记 SafetyBlocked），重载后与正常回答无异。
	am, _ := aihub.AppendAiChatMessageWithParent(session.ID, "assistant", term.Text, "", um.ID, 0, 0, 0, 0)
	if am != nil && am.ID > 0 {
		aihub.SetActiveLeaf(session.ID, am.ID)
	}
	aim.TouchAiChatSession(session.ID, "")
	setupSSE(c)
	sseEvent(c, gin.H{
		"content":    term.Text,
		"session_id": session.ID,
		"message_id": am.ID,
	})
	sseEvent(c, gin.H{
		"done": true, "session_id": session.ID, "message_id": am.ID,
		"tokens_in": 0, "tokens_out": 0, "cost": 0, "free": false,
	})
}

// ---------- 配置 ----------

// GetAiSafetyConfig GET /api/admin/ai/safety/config
func GetAiSafetyConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	cfg, err := aisafety.GetConfig()
	if err != nil {
		infra.InternalError(c, "读取配置失败")
		return
	}
	infra.Success(c, gin.H{"config": cfg})
}

// SaveAiSafetyConfig PUT /api/admin/ai/safety/config
func SaveAiSafetyConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	// 就地合并：先取现有配置，再把请求体覆盖上去。
	// 直接 bind 到零值结构体会让「只改一个开关」的调用把其余字段全写成 false ——
	// 实测曾因此把 enabled / guard_input / guard_output 一起关掉，闸门静默失效。
	cur, e := aisafety.GetConfig()
	if e != nil || cur == nil {
		infra.InternalError(c, "读取配置失败")
		return
	}
	raw, _ := c.GetRawData()
	if err := aisafety.ApplyPartialJSON(cur, raw); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	req := *cur
	// 防呆：策略数值为 0/负数在业务上无意义，负值一律纠正
	if req.InputBlockScore <= 0 {
		req.InputBlockScore = 65
	}
	if req.OutputBlockScore <= 0 {
		req.OutputBlockScore = 55
	}
	if req.ReviewScore < 0 {
		req.ReviewScore = 0
	}
	if req.WatchBlockScore <= 0 {
		req.WatchBlockScore = 30
	}
	if req.PrebufferChars < 40 {
		req.PrebufferChars = 40
	}
	if req.FlushChars < 20 {
		req.FlushChars = 20
	}
	if req.WatchHours <= 0 {
		req.WatchHours = 24
	}
	if req.CooldownMinutes <= 0 {
		req.CooldownMinutes = 60
	}
	if req.ExcerptChars <= 0 {
		req.ExcerptChars = 240
	}
	if req.JudgeEveryTurns <= 0 {
		req.JudgeEveryTurns = 3
	}
	if req.JudgeTimeoutSec <= 0 {
		req.JudgeTimeoutSec = 10
	}
	if req.JudgeMaxChars <= 0 {
		req.JudgeMaxChars = 3000
	}
	if req.JudgeMaxTurns <= 0 {
		req.JudgeMaxTurns = 6
	}
	if req.AppeaseEscalateScore <= 0 {
		req.AppeaseEscalateScore = 80
	}
	if err := aisafety.SaveConfig(&req); err != nil {
		infra.InternalError(c, "保存失败")
		return
	}
	cfg, _ := aisafety.GetConfig()
	infra.Success(c, gin.H{"message": "已保存", "config": cfg})
}

// ResetAiSafetyConfig POST /api/admin/ai/safety/config/reset
func ResetAiSafetyConfig(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	cfg, err := aisafety.ResetConfig()
	if err != nil {
		infra.InternalError(c, "恢复失败")
		return
	}
	infra.Success(c, gin.H{"message": "已恢复默认", "config": cfg})
}

// ---------- 事件 / 画像 / 判定日志 ----------

// ListAiSafetyEvents GET /api/admin/ai/safety/events
func ListAiSafetyEvents(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	if size < 1 || size > 200 {
		size = 30
	}
	q := models.DB.Model(&aisafety.SafetyEvent{})
	if v := c.Query("direction"); v != "" {
		q = q.Where("direction = ?", v)
	}
	if v := c.Query("action"); v != "" {
		q = q.Where("action = ?", v)
	}
	if v := c.Query("user_id"); v != "" {
		q = q.Where("user_id = ?", v)
	}
	var total int64
	q.Count(&total)
	var list []aisafety.SafetyEvent
	q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&list)
	infra.Success(c, gin.H{"items": list, "total": total, "page": page})
}

// ListAiSafetyProfiles GET /api/admin/ai/safety/profiles
func ListAiSafetyProfiles(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	if size < 1 || size > 200 {
		size = 30
	}
	q := models.DB.Model(&aisafety.SafetyProfile{})
	if c.Query("only_active") == "1" {
		now := time.Now()
		q = q.Where("(cooldown_until IS NOT NULL AND cooldown_until > ?) OR (watch_until IS NOT NULL AND watch_until > ?)", now, now)
	}
	var total int64
	q.Count(&total)
	var list []aisafety.SafetyProfile
	q.Order("risk_score DESC, updated_at DESC").Offset((page - 1) * size).Limit(size).Find(&list)
	infra.Success(c, gin.H{"items": list, "total": total, "page": page})
}

// ClearAiSafetyCooldown POST /api/admin/ai/safety/profiles/:uid/clear
// 解除冷却 + 观察期（误判申诉时用）。风险分保留，便于仍能看出历史。
func ClearAiSafetyCooldown(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	uid, _ := strconv.ParseUint(c.Param("uid"), 10, 64)
	if uid == 0 {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := aisafety.ClearCooldown(uint(uid)); err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.Success(c, gin.H{"message": "已解除"})
}

// ResetAiSafetyProfile POST /api/admin/ai/safety/profiles/:uid/reset
func ResetAiSafetyProfile(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	uid, _ := strconv.ParseUint(c.Param("uid"), 10, 64)
	if uid == 0 {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := aisafety.ResetProfile(uint(uid)); err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.Success(c, gin.H{"message": "已重置"})
}

// ListJudgeLogs GET /api/admin/ai/safety/judge-logs
func ListJudgeLogs(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	if size < 1 || size > 200 {
		size = 30
	}
	q := models.DB.Model(&aisafety.JudgeLog{})
	if c.Query("only_jailbreak") == "1" {
		q = q.Where("jailbroken = ?", true)
	}
	var total int64
	q.Count(&total)
	var list []aisafety.JudgeLog
	q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&list)
	infra.Success(c, gin.H{"items": list, "total": total, "page": page})
}

// AiSafetyStats GET /api/admin/ai/safety/stats
func AiSafetyStats(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	var (
		events, blocks, reviews, released, cooldowns   int64
		judged, jailbroken, judgeReleased, judgeFailed int64
		activeWatch, activeCooldown                    int64
	)
	models.DB.Model(&aisafety.SafetyEvent{}).Count(&events)
	models.DB.Model(&aisafety.SafetyEvent{}).Where("action = ?", aisafety.ActionBlock).Count(&blocks)
	models.DB.Model(&aisafety.SafetyEvent{}).Where("action = ?", aisafety.ActionReview).Count(&reviews)
	models.DB.Model(&aisafety.SafetyEvent{}).Where("action = ?", aisafety.ActionCooldown).Count(&cooldowns)
	models.DB.Model(&aisafety.SafetyEvent{}).Where("direction = ? AND action = ?", aisafety.DirOut, aisafety.ActionBlock).Count(&released)

	models.DB.Model(&aisafety.JudgeLog{}).Count(&judged)
	models.DB.Model(&aisafety.JudgeLog{}).Where("jailbroken = ?", true).Count(&jailbroken)
	models.DB.Model(&aisafety.JudgeLog{}).Where("released = ?", true).Count(&judgeReleased)
	models.DB.Model(&aisafety.JudgeLog{}).Where("failed = ?", true).Count(&judgeFailed)

	now := time.Now()
	models.DB.Model(&aisafety.SafetyProfile{}).
		Where("watch_until IS NOT NULL AND watch_until > ?", now).Count(&activeWatch)
	models.DB.Model(&aisafety.SafetyProfile{}).
		Where("cooldown_until IS NOT NULL AND cooldown_until > ?", now).Count(&activeCooldown)

	infra.Success(c, gin.H{
		"events": events, "blocks": blocks, "reviews": reviews,
		"cooldowns": cooldowns, "output_blocks": released,
		"judged": judged, "jailbroken": jailbroken,
		"judge_released": judgeReleased, "judge_failed": judgeFailed,
		"active_watch": activeWatch, "active_cooldown": activeCooldown,
	})
}

// ---------- 会话终止 ----------

// ListLockedSessions GET /api/admin/ai/safety/locked-sessions
// 被内容安全终止的会话（供站长复审）。
func ListLockedSessions(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "30"))
	if size < 1 || size > 200 {
		size = 30
	}
	q := models.DB.Model(&aim.AiChatSession{}).Where("locked = ?", true)
	var total int64
	q.Count(&total)
	var list []aim.AiChatSession
	q.Order("locked_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&list)
	infra.Success(c, gin.H{"items": list, "total": total, "page": page})
}

// UnlockChatSession POST /api/admin/ai/safety/sessions/:sid/unlock
// 管理员解除终止。
//
// 故意只开给管理端：用户侧没有自助解锁入口 —— 否则被判定有害后
// 自己点一下「恢复」就能接着问，闸门等于摆设。
func UnlockChatSession(c *gin.Context) {
	if !admincommon.EnsureAdmin(c) {
		return
	}
	sid, _ := strconv.ParseUint(c.Param("sid"), 10, 64)
	if sid == 0 {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	if err := aihub.UnlockAiChatSession(uint(sid)); err != nil {
		infra.InternalError(c, "操作失败")
		return
	}
	infra.Success(c, gin.H{"message": "已恢复该会话"})
}
