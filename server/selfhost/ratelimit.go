package selfhost

// ════════════════ 自托管代理限流 ════════════════
//
// 管理员在 ProjectLimit.RateLimitKBPS 设置的带宽上限此前是死字段（只存不用）。
// 这里把它接进 NoRoute 代理链路：按项目前缀取限速值，用令牌桶对响应体节流。
//
// 注意：RateLimitKBPS=0 表示不限（与字段注释一致）。

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"nvs-server/models"
)

var (
	rateMu      sync.RWMutex
	ratePrefix  = map[string]int{} // 代理前缀（无前导 /） → KB/s，0 表示不限
	rateBuckets = map[string]*tokenBucket{}
)

// tokenBucket 简单令牌桶：每秒补充 rate*1024 个令牌，取用不足则等待。
type tokenBucket struct {
	mu       sync.Mutex
	rate     int64 // bytes/s
	tokens   float64
	lastTime time.Time
}

func newTokenBucket(kbps int) *tokenBucket {
	return &tokenBucket{rate: int64(kbps) * 1024, tokens: float64(kbps) * 1024, lastTime: time.Now()}
}

// wait 取 n 字节令牌，返回需要等待的时长（调用方据此 sleep）
func (b *tokenBucket) wait(n int) time.Duration {
	if b.rate <= 0 {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := time.Now()
	elapsed := now.Sub(b.lastTime).Seconds()
	b.lastTime = now
	b.tokens += elapsed * float64(b.rate)
	if cap := float64(b.rate); b.tokens > cap {
		b.tokens = cap // 最多攒 1 秒，避免突发
	}
	if b.tokens >= float64(n) {
		b.tokens -= float64(n)
		return 0
	}
	need := (float64(n) - b.tokens) / float64(b.rate)
	b.tokens = 0
	return time.Duration(need * float64(time.Second))
}

// refreshRateState 重建限速前缀表（与配额快照同一时机刷新）。
func refreshRateState() {
	var limits []ProjectLimit
	if err := models.DB.Where("rate_limit_kbps > ?", 0).Find(&limits).Error; err != nil {
		return
	}
	next := map[string]int{}
	if len(limits) > 0 {
		var routes []Route
		models.DB.Where("enabled = ?", true).Find(&routes)
		byProject := map[uint][]string{}
		for i := range routes {
			byProject[routes[i].ProjectID] = append(byProject[routes[i].ProjectID], routes[i].Prefix)
		}
		for _, l := range limits {
			for _, p := range byProject[l.ProjectID] {
				next[strings.Trim(p, "/")] = l.RateLimitKBPS
			}
		}
	}
	rateMu.Lock()
	ratePrefix = next
	// 限速值变了就重建桶，避免旧桶容量残留
	rateBuckets = map[string]*tokenBucket{}
	rateMu.Unlock()
}

// rateLimitForPath 返回路径匹配的限速桶；不限返回 nil。
func rateLimitForPath(path string) (*tokenBucket, string) {
	clean := strings.TrimPrefix(path, "/")
	rateMu.RLock()
	defer rateMu.RUnlock()
	for prefix, kbps := range ratePrefix {
		if kbps > 0 && (clean == prefix || strings.HasPrefix(clean, prefix+"/")) {
			b, ok := rateBuckets[prefix]
			if !ok {
				b = newTokenBucket(kbps)
				rateBuckets[prefix] = b
			}
			return b, prefix
		}
	}
	return nil, ""
}

// rateLimitedWriter 对响应 Write 做令牌桶节流。
type rateLimitedWriter struct {
	gin.ResponseWriter
	bucket *tokenBucket
}

func (w *rateLimitedWriter) Write(b []byte) (int, error) {
	if d := w.bucket.wait(len(b)); d > 0 && d < 30*time.Second {
		time.Sleep(d)
	}
	return w.ResponseWriter.Write(b)
}

// Flush 需要转发到底层，避免流式响应被卡住
func (w *rateLimitedWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// ApplyRateLimit 在 NoRoute 代理入口调用：命中限速前缀则替换 Writer。
// 返回原 Writer，调用方在转发结束后无需还原（请求结束即销毁）。
func ApplyRateLimit(c *gin.Context) {
	b, _ := rateLimitForPath(c.Request.URL.Path)
	if b == nil {
		return
	}
	c.Writer = &rateLimitedWriter{ResponseWriter: c.Writer, bucket: b}
}
