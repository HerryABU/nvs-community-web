package selfhost

import (
	"testing"
	"time"
)

func TestTokenBucketUnlimited(t *testing.T) {
	b := newTokenBucket(0)
	if d := b.wait(1 << 20); d != 0 {
		t.Fatalf("不限速应返回 0，得到 %v", d)
	}
}

func TestTokenBucketThrottle(t *testing.T) {
	b := newTokenBucket(1) // 1 KB/s = 1024 B/s
	// 初始桶有 1KB，第一次取满后应无等待
	if d := b.wait(1024); d != 0 {
		t.Fatalf("首次取应无等待，得到 %v", d)
	}
	// 再取 1KB 需等待约 1 秒
	d := b.wait(1024)
	if d < 800*time.Millisecond || d > 1200*time.Millisecond {
		t.Fatalf("1KB/s 限速下再取 1KB 应等约 1s，得到 %v", d)
	}
}

func TestTokenBucketRecovers(t *testing.T) {
	b := newTokenBucket(10) // 10 KB/s
	b.wait(10 * 1024)       // 取空
	time.Sleep(120 * time.Millisecond)
	if d := b.wait(1024); d > 0 {
		t.Fatalf("等待后应恢复令牌，得到等待 %v", d)
	}
}
