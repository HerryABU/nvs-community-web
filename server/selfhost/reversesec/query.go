package reversesec

import "net/url"

// MaxQueryParams 与 net/url 的 defaultMaxParams 对齐。
// 超过这个数量的 query 不再信任，避免 ParseQuery 截断造成「Director 看不见」的参数。
const MaxQueryParams = 10000

// CleanQuery 把原始 query 解析后重新编码，保证「Director 看到的」与
// 「真正转发给后端的」是同一份参数。
//
// CVE-2026-39825：url.ParseQuery 在参数超过 MaxQueryParams（或遇到 %zz 这类
// 非法转义）时返回错误，此时直接返回空串。Go 1.26.3+ 的 ReverseProxy 也是
// 这么做的——宁可丢掉整个 query，也不能让未解析的参数绕过 Director 被偷传。
func CleanQuery(raw string) string {
	if raw == "" {
		return ""
	}
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return ""
	}
	// ParseQuery 可能只返回部分值（GODEBUG=urlmaxqueryparams 调低时），
	// 重编码后只保留它真正解析出来的部分，多余参数自然消失。
	return vals.Encode()
}

// QueryParamCount 返回 query 中「能被 ParseQuery 解析」的参数个数。
// 供入口处做超限时拒绝（400）用；解析失败返回 -1。
func QueryParamCount(raw string) int {
	if raw == "" {
		return 0
	}
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return -1
	}
	return len(vals)
}
