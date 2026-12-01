package outbound

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestIsPublicIP(t *testing.T) {
	private := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.169.254", // 云元数据端点，SSRF 必拦
		"0.0.0.0", "100.64.0.1", "198.18.0.1", "224.0.0.1",
		"::1", "fe80::1", "fc00::1",
	}
	for _, s := range private {
		if isPublicIP(net.ParseIP(s)) {
			t.Errorf("%s 应判为私网/保留地址", s)
		}
	}
	public := []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:4700:4700::1111"}
	for _, s := range public {
		if !isPublicIP(net.ParseIP(s)) {
			t.Errorf("%s 应判为公网地址", s)
		}
	}
}

func TestSafeDialRejectsLoopback(t *testing.T) {
	dial := SafeDialContext(time.Second)
	_, err := dial(context.Background(), "tcp", "127.0.0.1:80")
	if err != ErrPrivateUpstream {
		t.Fatalf("回环地址应被拒绝，实际 %v", err)
	}
	_, err = dial(context.Background(), "tcp", "169.254.169.254:80")
	if err != ErrPrivateUpstream {
		t.Fatalf("云元数据地址应被拒绝，实际 %v", err)
	}
}
