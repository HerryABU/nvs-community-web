package outbound

// ════════════════ 出站 SSRF 防护 ════════════════
//
// 用户填的 upstream 即使通过了字符串白名单（ValidateUpstream 拒 localhost），
// 仍可能通过 DNS rebinding / 泛域名解析指回 127.0.0.1 或内网段。
// 字符串校验挡不住这种攻击：必须在真正建立 TCP 连接时校验解析后的 IP。
//
// 这里提供 SafeDialContext：解析域名 → 逐个 IP 校验是否公网 → 用校验过的
// 那个 IP 直连（Host 头仍保持原域名），杜绝「校验一个 IP、连另一个 IP」的
// DNS rebinding 时间差。

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// ErrPrivateUpstream 出站目标解析到私网/保留地址
var ErrPrivateUpstream = fmt.Errorf("upstream 解析到私网或保留地址，出于安全考虑拒绝连接")

// safeDialer 返回只连公网 IP 的 DialContext。
// timeout 由调用方传入（与既有 Transport 保持一致）。
func SafeDialContext(timeout time.Duration, allowLoopback ...bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	// allowLoopback 仅供本机测试后端（httptest）使用；生产调用方不要传 true
	permitLoopback := len(allowLoopback) > 0 && allowLoopback[0]
	accept := func(ip net.IP) bool {
		if permitLoopback && ip.IsLoopback() {
			return true
		}
		return isPublicIP(ip)
	}
	resolver := &net.Resolver{}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		// 字面量 IP：直接校验
		if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
			if !accept(ip) {
				return nil, ErrPrivateUpstream
			}
			d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
			return d.DialContext(ctx, network, addr)
		}
		// 域名：解析后校验每个 IP，用通过校验的 IP 直连
		ips, err := resolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("解析 upstream 域名失败: %w", err)
		}
		var lastErr error
		for _, ipa := range ips {
			if !accept(ipa.IP) {
				lastErr = ErrPrivateUpstream
				continue
			}
			d := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
			// 直连已校验的 IP，但 SNI/Host 仍由上层 TLS/HTTP 用原 host
			conn, err := d.DialContext(ctx, network, net.JoinHostPort(ipa.IP.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, ErrPrivateUpstream
	}
}

// isPublicIP 拒绝所有不应被代理访问的地址段
func isPublicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	// IPv4 保留段：0/8、169.254/16、172.16/12、192.168/16、100.64/10(CGNAT)、
	// 198.18/15(基准测试)、224/4 以上。IsPrivate 已覆盖大部分，补 CGNAT 与基准段。
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return false
		}
		if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
			return false
		}
	}
	// IPv6 唯一本地地址 fc00::/7
	if v6 := ip.To16(); v6 != nil && ip.To4() == nil {
		if v6[0]&0xfe == 0xfc {
			return false
		}
	}
	return true
}
