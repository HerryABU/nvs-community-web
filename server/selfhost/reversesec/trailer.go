package reversesec

import "net/http"

// MaxTrailers 是允许转发到客户端的 trailer 上限。
// 正常 HTTP 应用几乎不会用到 64 个以上的 trailer；截断后既不影响业务，
// 又把 CVE-2026-97047 的 O(N²) 输入规模钉死在常数级。
const MaxTrailers = 64

// clampTrailers 把恶意后端返回的海量 trailer 截到上限。
// CVE-2026-97047：HTTP/2 server 对 trailer 去重是 O(N²)，
// 反代若原样转发成千上万条 trailer，客户端 CPU 会被打满。
func clampTrailers(resp *http.Response) {
	if resp == nil || len(resp.Trailer) <= MaxTrailers {
		return
	}
	kept := make(http.Header, MaxTrailers)
	n := 0
	for k, v := range resp.Trailer {
		if n >= MaxTrailers {
			break
		}
		kept[k] = v
		n++
	}
	resp.Trailer = kept
}
