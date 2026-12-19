package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSONBodyIsBounded(t *testing.T) {
	engine := NewRouter(http.NotFoundHandler(), Deps{})
	body := `{"url":"https://example.com/` + strings.Repeat("a", maxJSONBodyBytes) + `"}`
	req := newTestRequest(http.MethodPost, "/api/bf/subscriptions", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	engine.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if got := decodeError(t, rec).Code; got != CodeBadRequest {
		t.Fatalf("code = %q, want %q", got, CodeBadRequest)
	}
}
