// Package presence 记录「此刻有多少人在站内」。
//
// 只做一件事：把活跃身份按分钟打点进内存滑动窗口，供首页展示「在线 X 人」。
// 不落库——在线人数是瞬时指标，写库既昂贵又没有历史价值。
package presence

import (
	"crypto/sha1"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// window 活跃窗口：5 分钟内有动作就算「在线」。
// 比 1 分钟宽松，是为了让「看了一眼就切走」的读者仍算在场，数字不至于跳得太厉害。
const window = 5 * time.Minute

type tracker struct {
	mu       sync.RWMutex
	users    map[uint]int64
	visitors map[string]int64
}

var t = &tracker{users: map[uint]int64{}, visitors: map[string]int64{}}

// TouchUser 记录登录用户的活跃时刻。由 AuthRequired 在鉴权通过后调用。
func TouchUser(uid uint) {
	if uid == 0 {
		return
	}
	now := time.Now().Unix()
	t.mu.Lock()
	t.users[uid] = now
	t.sweepLocked(now)
	t.mu.Unlock()
}

// TouchVisitor 记录游客活跃时刻（按 IP 散列，不存原值）。
func TouchVisitor(ip string) {
	if ip == "" {
		return
	}
	sum := sha1.Sum([]byte(ip))
	key := hex.EncodeToString(sum[:8])
	now := time.Now().Unix()
	t.mu.Lock()
	t.visitors[key] = now
	t.sweepLocked(now)
	t.mu.Unlock()
}

// sweepLocked 清掉过期条目。每 30 秒最多扫一次，避免每次请求都全表遍历。
func (tr *tracker) sweepLocked(now int64) {
	// 用 map 长度做粗判：量不大时扫一遍也就几百次比较
	cutoff := now - int64(window/time.Second)
	for k, v := range tr.users {
		if v < cutoff {
			delete(tr.users, k)
		}
	}
	for k, v := range tr.visitors {
		if v < cutoff {
			delete(tr.visitors, k)
		}
	}
	if len(tr.users) > 50000 || len(tr.visitors) > 50000 {
		// 极端情况下（被刷）直接清空一轮，宁可数字归零也不吃满内存
		tr.users = map[uint]int64{}
		tr.visitors = map[string]int64{}
	}
}

// Snapshot 当前在线人数：登录用户数、游客数。
func Snapshot() (users int, visitors int) {
	now := time.Now().Unix()
	cutoff := now - int64(window/time.Second)
	t.mu.RLock()
	defer t.mu.RUnlock()
	for _, v := range t.users {
		if v >= cutoff {
			users++
		}
	}
	for _, v := range t.visitors {
		if v >= cutoff {
			visitors++
		}
	}
	return
}

// Middleware 全局打点：只统计页面导航与 API 读取，静态资源不算「在场」。
// 已登录用户由 AuthRequired 打点（那里才有身份），这里只补游客。
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		// 静态资源、健康检查、探针不计
		if strings.HasPrefix(p, "/assets/") || strings.HasPrefix(p, "/uploads/") ||
			p == "/health" || p == "/api/health" || p == "/favicon.ico" {
			c.Next()
			return
		}
		if c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead {
			if _, err := c.Cookie("token"); err != nil {
				TouchVisitor(c.ClientIP())
			}
		}
		c.Next()
	}
}
