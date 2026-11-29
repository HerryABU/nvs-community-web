package aimedia

import (
	"encoding/json"
	"log"
	"nvs-server/aiclient"
	"nvs-server/handlers/hctx"
	"nvs-server/utils/infra"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	aim "nvs-server/models/ai"
	aicost "nvs-server/models/aicost"
	aihub "nvs-server/models/aihub"
	wallet "nvs-server/models/wallet"
)

// ==================== AI 工作台：绘画 / 视频（§5.4，按次计费） ====================

// AiHubImage POST /api/ai/image — 绘画（同步出图，成功才扣款）
// AiHubVideoSubmit POST /api/ai/video — 视频生成（异步：提交即扣款，失败退款）
func AiHubVideoSubmit(c *gin.Context) {
	if !aim.IsAiEnabled() {
		infra.BadRequest(c, "AI 功能未开启")
		return
	}
	userID := hctx.CurrentUserID(c)
	var req struct {
		ModelID  uint   `json:"model_id"`
		Prompt   string `json:"prompt"`
		Duration int    `json:"duration"`
		Size     string `json:"size"`
		// 自备密钥（§5.5 BYOK）
		Byok      bool   `json:"byok"`
		ByokModel string `json:"byok_model"`
		ByokKeyID uint   `json:"byok_key_id"`
		Confirm   bool   `json:"confirm"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		infra.BadRequest(c, "请求有误，请检查后重试")
		return
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		infra.BadRequest(c, "请输入视频提示词")
		return
	}
	if len([]rune(prompt)) > 4000 {
		infra.BadRequest(c, "提示词过长（上限 4000 字）")
		return
	}
	// 模型解析：BYOK 用伪模型（0 费、不进平台池）
	var m *aim.AiModel
	if req.Byok {
		m = &aim.AiModel{ID: 0, Name: "自备密钥", PriceCall: 0}
	} else {
		mm, merr := aim.GetEnabledAiModelOfKind(req.ModelID, aim.AiKindVideo)
		if merr != nil || mm == nil {
			infra.BadRequest(c, "视频模型不可用")
			return
		}
		m = mm
	}
	// 免费额度优先（按次消耗 1 次）
	freeOK, _, _ := aihub.CheckAiFreeQuota(userID, 0)
	// 资金闸门：按次单价的单次上限与二次确认
	if !freeOK && !req.Byok && m.PriceCall > 0 {
		allowed, needConfirm, reason := aihub.CallGuard(m.PriceCall, req.Confirm)
		if !allowed {
			infra.BadRequest(c, reason+"（未扣款）")
			return
		}
		if needConfirm {
			infra.Error(c, 428, 42801, reason+"，请确认后重试")
			return
		}
	}
	// 非免费预检：余额 ≥ 单次价（BYOK 不扣平台代币）
	if !freeOK && !req.Byok {
		if !wallet.IsTokenEnabled() {
			infra.BadRequest(c, "代币系统未开启，无法使用付费 AI")
			return
		}
		if m.PriceCall > 0 && wallet.GetTokenBalance(userID) < m.PriceCall {
			infra.Error(c, 429, 42902, "余额不足：本次需 "+strconv.FormatInt(m.PriceCall, 10)+
				"，当前余额 "+strconv.FormatInt(wallet.GetTokenBalance(userID), 10)+"，请先充值")
			return
		}
	}
	task, terr := aim.CreateAiMediaTask(userID, m, aim.AiKindVideo, prompt, aim.AiMediaParams{
		Duration: req.Duration, Size: strings.TrimSpace(req.Size),
	})
	if terr != nil {
		infra.InternalError(c, "创建任务失败")
		return
	}
	lease, kerr := aihub.AcquireModelKey(m)
	apiKey := ""
	if lease != nil {
		apiKey = lease.Key
	}
	if kerr != nil {
		aim.FailAiMediaTask(task.ID, "密钥不可用", false)
		infra.InternalError(c, "模型密钥不可用，请联系站长")
		return
	}
	// BYOK 视频：用用户自备密钥提交，任务记 0 费、不扣平台代币
	var uk *aicost.UserAiKey
	baseURL, upModel := m.BaseURL, m.ModelID
	byok := req.Byok
	if byok {
		var uerr error
		uk, uerr = aicost.ResolveUserAiKey(userID, req.ByokKeyID)
		if uerr != nil || uk == nil {
			aim.FailAiMediaTask(task.ID, "自备密钥不可用", false)
			infra.BadRequest(c, "自备密钥不可用：请先在「我的钱包 → 上游密钥」中添加")
			return
		}
		ukKey, derr := uk.DecryptApiKey()
		if derr != nil {
			aim.FailAiMediaTask(task.ID, "自备密钥解密失败", false)
			infra.InternalError(c, "自备密钥解密失败，请删除后重新添加")
			return
		}
		baseURL, apiKey = uk.BaseURL, ukKey
		upModel = strings.TrimSpace(req.ByokModel)
		if upModel == "" {
			aim.FailAiMediaTask(task.ID, "缺少上游模型标识", false)
			infra.BadRequest(c, "使用自备密钥时需填写上游模型标识")
			return
		}
	}
	client := aiclient.NewClient(baseURL, apiKey, 60*time.Second)
	remoteID, status, verr := client.CreateVideo(aiclient.VideosCreateRequest{
		Model: upModel, Prompt: prompt,
		Duration: req.Duration, Size: strings.TrimSpace(req.Size),
	})
	if verr != nil {
		if !byok {
			lease.Fail()
		}
		aim.FailAiMediaTask(task.ID, verr.Error(), false)
		infra.BadRequest(c, "视频提交失败："+verr.Error()+"（未扣款）")
		return
	}
	// 提交成功：免费额度/BYOK 记零费；否则先扣款再转 running（扣款失败则任务失败）
	var nb int64
	switch {
	case byok:
		_ = aim.MarkAiMediaFree(task.ID)
		nb = wallet.GetTokenBalance(userID)
	case freeOK:
		_ = aim.MarkAiMediaFree(task.ID)
		_ = aihub.RecordAiFreeUsage(userID, 1, 0)
		nb = wallet.GetTokenBalance(userID)
	default:
		var cerr error
		nb, cerr = aim.ChargeAiMediaTask(task.ID)
		if cerr != nil {
			aim.FailAiMediaTask(task.ID, cerr.Error(), false)
			infra.Error(c, 429, 42902, cerr.Error()+"（未扣款，请充值后重试）")
			return
		}
	}
	if byok {
		aicost.TouchUserAiKey(uk.ID)
	}
	aim.MarkAiMediaSubmitted(task.ID, remoteID)
	infra.Success(c, gin.H{
		"task_id":       task.ID,
		"status":        status,
		"cost":          map[bool]int64{true: 0, false: m.PriceCall}[freeOK || byok],
		"free":          freeOK && !byok,
		"byok":          byok,
		"balance_after": nb,
	})
}

// AiHubVideoStatus GET /api/ai/video/:id — 视频任务轮询
func AiHubVideoStatus(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	task, err := aim.GetAiMediaTask(uint(id), userID)
	if err != nil {
		infra.NotFound(c, "任务不存在")
		return
	}
	// 终态直接返回，不再打上游：已取消的任务若漏在这里，会被继续轮询到成功，
	// 已退的款又变回「已扣款」——既多花钱又对不上账。
	if aim.IsAiMediaTerminal(task.Status) {
		infra.Success(c, gin.H{
			"task_id": task.ID, "status": task.Status,
			"result": task.Result, "error": task.Error, "cost": task.Cost,
			"refunded": task.Refunded,
		})
		return
	}
	if task.RemoteID == "" {
		infra.Success(c, gin.H{"task_id": task.ID, "status": task.Status, "error": task.Error, "cost": task.Cost})
		return
	}
	// BYOK 任务（ModelID=0）：用用户默认自备密钥轮询上游
	if task.ModelID == 0 {
		uk, uerr := aicost.ResolveUserAiKey(userID, 0)
		if uerr != nil || uk == nil {
			infra.BadRequest(c, "自备密钥不可用，无法查询任务状态")
			return
		}
		ukKey, derr := uk.DecryptApiKey()
		if derr != nil {
			infra.InternalError(c, "自备密钥解密失败")
			return
		}
		client := aiclient.NewClient(uk.BaseURL, ukKey, 30*time.Second)
		status, videoURL, upErr, qerr := client.QueryVideo(task.RemoteID)
		if qerr != nil {
			infra.Success(c, gin.H{"task_id": task.ID, "status": task.Status, "error": qerr.Error(), "cost": task.Cost})
			return
		}
		switch status {
		case "succeeded", "success", "completed":
			if videoURL == "" {
				infra.Success(c, gin.H{"task_id": task.ID, "status": aim.AiMediaRunning, "cost": task.Cost})
				return
			}
			// AIGC 标识：出结果即烧录交付副本（外部 ffmpeg，不内联）
			marked, labeled := DeliverAIMedia(userID, task.ID, videoURL, aigcMediaVideo)
			rj, _ := json.Marshal(gin.H{"video": marked, "labeled": labeled})
			aim.UpdateAiMediaResult(task.ID, string(rj))
			infra.Success(c, gin.H{
				"task_id": task.ID, "status": aim.AiMediaSucceeded,
				"result": task.Result, "video": marked, "labeled": labeled, "cost": task.Cost,
			})
		case "failed", "error", "cancelled", "canceled":
			msg := upErr
			if msg == "" {
				msg = "上游任务失败"
			}
			aim.FailAiMediaTask(task.ID, msg, false)
			infra.Success(c, gin.H{"task_id": task.ID, "status": aim.AiMediaFailed, "error": msg, "cost": task.Cost})
		default:
			infra.Success(c, gin.H{"task_id": task.ID, "status": aim.AiMediaRunning, "cost": task.Cost})
		}
		return
	}
	m, merr := aim.GetAiModel(task.ModelID)
	if merr != nil {
		infra.BadRequest(c, "模型已删除，无法继续查询")
		return
	}
	lease, kerr := aihub.AcquireModelKey(m)
	apiKey := ""
	if lease != nil {
		apiKey = lease.Key
	}
	if kerr != nil {
		infra.InternalError(c, "模型密钥不可用")
		return
	}
	client := aiclient.NewClient(m.BaseURL, apiKey, 30*time.Second)
	status, videoURL, upErr, qerr := client.QueryVideo(task.RemoteID)
	if qerr != nil {
		// 查询本身失败：保持原状态，前端继续轮询
		infra.Success(c, gin.H{"task_id": task.ID, "status": task.Status, "error": qerr.Error(), "cost": task.Cost})
		return
	}
	switch status {
	case "succeeded", "success", "completed":
		if videoURL == "" {
			infra.Success(c, gin.H{"task_id": task.ID, "status": aim.AiMediaRunning, "cost": task.Cost})
			return
		}
		// AIGC 标识：出结果即烧录交付副本（外部 ffmpeg，不内联）
		marked, labeled := DeliverAIMedia(userID, task.ID, videoURL, aigcMediaVideo)
		rj, _ := json.Marshal(gin.H{"video": marked, "labeled": labeled})
		aim.UpdateAiMediaResult(task.ID, string(rj))
		infra.Success(c, gin.H{
			"task_id": task.ID, "status": aim.AiMediaSucceeded,
			"result": task.Result, "video": marked, "labeled": labeled, "cost": task.Cost,
		})
	case "failed", "error", "cancelled", "canceled":
		msg := upErr
		if msg == "" {
			msg = "上游任务失败"
		}
		// 已扣款任务退款。退款成功时 RefundAiMediaTask 自己会把状态落成 failed + refunded，
		// 所以这里不能再调 FailAiMediaTask（那会把 refunded 覆盖回 false，前端就报错账）。
		refunded := false
		if task.Cost > 0 && !task.Refunded {
			if _, rerr := aim.RefundAiMediaTask(task.ID, "视频生成失败退款"); rerr == nil {
				refunded = true
			} else {
				aim.FailAiMediaTask(task.ID, msg, false)
			}
		} else {
			aim.FailAiMediaTask(task.ID, msg, false)
		}
		infra.Success(c, gin.H{
			"task_id": task.ID, "status": aim.AiMediaFailed,
			"error": msg, "cost": task.Cost, "refunded": refunded,
		})
	default:
		infra.Success(c, gin.H{"task_id": task.ID, "status": aim.AiMediaRunning, "cost": task.Cost})
	}
}

// AiHubVideoCancel POST /api/ai/video/:id/cancel — 用户主动取消视频任务
//
// 为什么需要它：视频是异步任务，一次常要几分钟。原来前端只能一直轮询到上游出结果，
// 想放弃就只能刷新页面（轮询还在后台跑），已扣的代币也拿不回来。
// 现在：立即置终态停止等待，已扣款原路退回。
//
// 上游账单说明：是否真的撤销了上游任务取决于上游是否支持（本实现会尝试一次 best-effort
// 取消），撤销不了的部分由站长承担——这一点在 UI 的确认文案里如实写明。
func AiHubVideoCancel(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	id, _ := strconv.ParseUint(c.Param("id"), 10, 64)
	if id == 0 {
		infra.BadRequest(c, "任务 ID 无效")
		return
	}
	task, err := aim.GetAiMediaTask(uint(id), userID)
	if err != nil {
		infra.NotFound(c, "任务不存在")
		return
	}
	if task.Kind != aim.AiKindVideo {
		infra.BadRequest(c, "只有异步任务支持取消")
		return
	}
	// best-effort：上游若支持撤销就撤销，失败不影响本地退款
	if task.RemoteID != "" {
		cancelUpstreamVideo(task, userID)
	}
	refunded, cerr := aim.CancelAiMediaTask(uint(id), userID)
	if cerr != nil {
		infra.BadRequest(c, cerr.Error())
		return
	}
	infra.Success(c, gin.H{
		"task_id":       task.ID,
		"status":        aim.AiMediaCancelled,
		"refunded":      refunded > 0,
		"refund_amount": refunded,
		"balance_after": wallet.GetTokenBalance(userID),
		"message":       map[bool]string{true: "已取消，费用已退回", false: "已取消"}[refunded > 0],
	})
}

// cancelUpstreamVideo 尝试撤销上游任务（尽力而为，失败只记日志）
func cancelUpstreamVideo(task *aim.AiMediaTask, userID uint) {
	var baseURL, apiKey string
	if task.ModelID == 0 {
		// BYOK 任务：用用户自己的密钥
		uk, err := aicost.ResolveUserAiKey(userID, 0)
		if err != nil || uk == nil {
			return
		}
		k, derr := uk.DecryptApiKey()
		if derr != nil {
			return
		}
		baseURL, apiKey = uk.BaseURL, k
	} else {
		m, merr := aim.GetAiModel(task.ModelID)
		if merr != nil {
			return
		}
		lease, kerr := aihub.AcquireModelKey(m)
		if kerr != nil {
			return
		}
		baseURL, apiKey = m.BaseURL, lease.Key
	}
	client := aiclient.NewClient(baseURL, apiKey, 10*time.Second)
	if err := client.CancelVideo(task.RemoteID); err != nil {
		log.Printf("[ai-video] 上游取消失败（不影响本地退款）task=%d remote=%s err=%v",
			task.ID, task.RemoteID, err)
	}
}

// AiHubMediaHistory GET /api/ai/media — 我的绘画/视频历史（kind=image/video）
func AiHubMediaHistory(c *gin.Context) {
	userID := hctx.CurrentUserID(c)
	kind := strings.TrimSpace(c.Query("kind"))
	if kind != aim.AiKindImage && kind != aim.AiKindVideo {
		infra.BadRequest(c, "kind 需为 image 或 video")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	list, total, err := aim.ListAiMediaTasks(userID, kind, page, 20)
	if err != nil {
		infra.InternalError(c, "查询失败")
		return
	}
	// 交付副本的取图地址带过期签名，读历史时按当前用户重签一次（文件本身不动）
	for i := range list {
		list[i].Result = resignResult(list[i].Result, userID)
	}
	infra.Success(c, gin.H{"list": list, "total": total, "page": page})
}

// ---------- 绘画协议族分发 ----------

// aspectRatioOf 把尺寸映射成 MJ 需要的 --ar 值
// mjBotTypeOf 模型标识里含 niji 即走 Niji 机器人
// generateImagesByApiKind 按上游协议族分发：
//   - mj     ：Midjourney 代理（含 Niji），同步轮询出图，单次 1 张
//   - gemini ：generateContent（nanobanana），base64 内联返回
//   - openai ：/v1/images/generations（豆包 Seedream / gpt-image-2 / 多数中转）
// sizeOfRatio 五档比例 → 上游尺寸（MJ 会再折算成 --ar）
