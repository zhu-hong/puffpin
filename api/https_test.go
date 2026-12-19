package api

import (
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestHTTPSInfoBuildsTheLANURL(t *testing.T) {
	engine := NewRouter(http.NotFoundHandler(), Deps{
		LANHost:   func() (string, bool) { return "192.168.1.10", true },
		HTTPSPort: 12138,
	})
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/https", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var body httpsInfoDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.URL != "https://192.168.1.10:12138" {
		t.Fatalf("url = %q", body.URL)
	}
	if body.CAURL != "/api/https/ca.crt" {
		t.Fatalf("caUrl = %q", body.CAURL)
	}
}

func TestHTTPSInfoWithoutLANAddress(t *testing.T) {
	cases := map[string]func() (string, bool){
		"nil":    nil,
		"failed": func() (string, bool) { return "", false },
		"empty":  func() (string, bool) { return "", true },
	}
	for name, lanHost := range cases {
		t.Run(name, func(t *testing.T) {
			engine := NewRouter(http.NotFoundHandler(), Deps{
				LANHost:   lanHost,
				HTTPSPort: 12138,
			})
			rec := httptest.NewRecorder()
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/https", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var body httpsInfoDTO
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body.URL != "" {
				t.Fatalf("url = %q, want empty", body.URL)
			}
			if body.CAURL != "/api/https/ca.crt" {
				t.Fatalf("caUrl = %q", body.CAURL)
			}
		})
	}
}

func TestCACertificateDownload(t *testing.T) {
	caPEM := []byte("-----BEGIN CERTIFICATE-----\ntest-ca\n-----END CERTIFICATE-----\n")
	engine := NewRouter(http.NotFoundHandler(), Deps{CACertPEM: caPEM})

	for _, secure := range []bool{false, true} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/https/ca.crt", nil)
		if secure {
			req.TLS = &tls.ConnectionState{}
		}
		engine.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("secure=%v status = %d, body = %s", secure, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/x-x509-ca-cert" {
			t.Fatalf("secure=%v content-type = %q", secure, ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); cd != `attachment; filename="unfurl-ca.crt"` {
			t.Fatalf("secure=%v content-disposition = %q", secure, cd)
		}
		if !reflect.DeepEqual(rec.Body.Bytes(), caPEM) {
			t.Fatalf("secure=%v body = %q, want the injected CA PEM", secure, rec.Body.String())
		}
	}
}
