package remotehttp

import (
	"errors"
	"io"
	"local/puffpin/internal/domain/bfzy"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLineProbe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "https://example.com/", 302)
		case "/denied":
			w.WriteHeader(403)
		case "/invalid":
			http.Error(w, "<title>验证</title>", 200)
		default:
			if _, err := io.WriteString(w, "<title>暴风资源</title>"); err != nil {
				t.Error(err)
			}
		}
	}))
	defer server.Close()
	p := NewLineProbe()
	for path, want := range map[string]error{"/": nil, "/redirect": bfzy.ErrLineRedirect, "/denied": bfzy.ErrLineDenied, "/invalid": bfzy.ErrLinePage} {
		elapsed, err := p.Measure(t.Context(), server.URL+path)
		if !errors.Is(err, want) || (want == nil && elapsed <= 0) {
			t.Errorf("%s: %v %v", path, elapsed, err)
		}
	}
}
