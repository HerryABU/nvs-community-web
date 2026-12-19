package reversesec

import (
	"net/http"
	"testing"
)

func TestClampTrailers(t *testing.T) {
	resp := &http.Response{Header: http.Header{}, Trailer: http.Header{}}
	for i := 0; i < MaxTrailers+50; i++ {
		resp.Trailer.Set("X-T-"+string(rune('A'+i%26))+string(rune('a'+i/26)), "v")
	}
	clampTrailers(resp)
	if len(resp.Trailer) != MaxTrailers {
		t.Errorf("trailers=%d want %d", len(resp.Trailer), MaxTrailers)
	}
}

func TestClampTrailersUnderLimit(t *testing.T) {
	resp := &http.Response{Header: http.Header{}, Trailer: http.Header{}}
	resp.Trailer.Set("X-One", "1")
	resp.Trailer.Set("X-Two", "2")
	clampTrailers(resp)
	if len(resp.Trailer) != 2 {
		t.Errorf("under-limit trailers changed: %d", len(resp.Trailer))
	}
}

func TestClampTrailersViaSanitize(t *testing.T) {
	// 验证 SanitizeResponse 确实调用了 clampTrailers（协议层统一入口）。
	resp := &http.Response{Header: http.Header{}, Trailer: http.Header{}}
	for i := 0; i < MaxTrailers+10; i++ {
		resp.Trailer.Set("X-T-"+string(rune('a'+i)), "v")
	}
	SanitizeResponse(resp)
	if len(resp.Trailer) != MaxTrailers {
		t.Errorf("SanitizeResponse trailers=%d want %d", len(resp.Trailer), MaxTrailers)
	}
}
