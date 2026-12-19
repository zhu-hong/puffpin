package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestRequest 给 httptest 的相对路径请求补一个本机 Host，避免每条测试
// 都写一遍；绝对地址的请求保留它自己的 Host（例如局域网地址测试）。
func newTestRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	if req.Host == "example.com" {
		req.Host = "127.0.0.1:12138"
	}
	return req
}

func TestHostAllowed(t *testing.T) {
	cases := []struct {
		host string
		want bool
	}{
		{"127.0.0.1:12138", true},
		{"localhost:12138", true},
		{"[::1]:12138", true},
		{"wails.localhost:12138", true},
		{"192.168.1.10:12138", true},
		{"10.0.0.5", true},
		{"evil.example:12138", false},
		{"evil.example", false},
		{"", false},
		{"localhost.evil.example", false},
	}
	for _, tc := range cases {
		if got := hostAllowed(tc.host); got != tc.want {
			t.Errorf("hostAllowed(%q) = %v, want %v", tc.host, got, tc.want)
		}
	}
}

func TestOriginAllowed(t *testing.T) {
	req := newTestRequest(http.MethodGet, "http://192.168.1.10:12138/api/https", nil)
	cases := []struct {
		name   string
		origin string
		want   bool
	}{
		{"empty", "", true},
		{"wails scheme", "wails://wails", true},
		{"wails windows host", "http://wails.localhost", true},
		{"loopback vite", "http://localhost:9245", true},
		{"ipv6 loopback", "http://[::1]:9245", true},
		{"same host", "http://192.168.1.10:12138", true},
		{"https same host", "https://192.168.1.10:12138", true},
		{"other site", "http://evil.example", false},
		{"other public ip", "http://203.0.113.5:12138", false},
		{"null origin", "null", false},
		{"malformed", "://", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := req.Clone(req.Context())
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if got := originAllowed(r); got != tc.want {
				t.Fatalf("originAllowed(%q) = %v, want %v", tc.origin, got, tc.want)
			}
		})
	}
}

func TestRouterRejectsForeignOrigin(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		t.Run(method, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := newTestRequest(method, "/api/https", nil)
			req.Header.Set("Origin", "http://evil.example")
			NewRouter(http.NotFoundHandler(), Deps{}).ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
			}
			if got := decodeError(t, rec).Code; got != CodeForbiddenOrigin {
				t.Fatalf("code = %q, want %q", got, CodeForbiddenOrigin)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Fatalf("allow-origin = %q, want empty", got)
			}
		})
	}
}

func TestRouterRejectsForeignHost(t *testing.T) {
	rec := httptest.NewRecorder()
	req := newTestRequest(http.MethodGet, "/healthz", nil)
	req.Host = "evil.example:12138"
	NewRouter(http.NotFoundHandler(), Deps{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if got := decodeError(t, rec).Code; got != CodeForbiddenHost {
		t.Fatalf("code = %q, want %q", got, CodeForbiddenHost)
	}
}

func TestRouterEchoesAllowedOrigin(t *testing.T) {
	rec := httptest.NewRecorder()
	req := newTestRequest(http.MethodGet, "/api/https", nil)
	req.Header.Set("Origin", "wails://wails")
	NewRouter(http.NotFoundHandler(), Deps{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "wails://wails" {
		t.Fatalf("allow-origin = %q, want wails://wails", got)
	}
	if got := rec.Header().Get("Vary"); got != "Origin" {
		t.Fatalf("vary = %q, want Origin", got)
	}
}

func TestRouterNoOriginHasNoCORSHeader(t *testing.T) {
	rec := httptest.NewRecorder()
	req := newTestRequest(http.MethodGet, "/api/https", nil)
	NewRouter(http.NotFoundHandler(), Deps{}).ServeHTTP(rec, req)

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("allow-origin = %q, want empty", got)
	}
}
