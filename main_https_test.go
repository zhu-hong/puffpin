package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/puffpin/api"
	"local/puffpin/internal/platform/localnet"
	"local/puffpin/internal/repo/localcert"
	"local/puffpin/internal/server"
)

// TestHTTPSListenerServesTheAppWithLocalCA 用同一套 handler 和本地 CA 起一个
// Server，确认页面、HTTPS 信息和 CA 下载都能用该 CA 通过校验，同一地址也还能走明文 HTTP。
func TestHTTPSListenerServesTheAppWithLocalCA(t *testing.T) {
	authority, err := localcert.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	certificate, err := authority.ServerCertificate(localnet.TLSHosts())
	if err != nil {
		t.Fatalf("ServerCertificate: %v", err)
	}
	handler := api.NewRouter(application.AssetFileServerFS(assets), api.Deps{
		LANHost:   localnet.IPv4,
		HTTPSPort: listenPort,
		CACertPEM: authority.CACertPEM(),
	})
	srv := server.NewTLS("127.0.0.1:0", handler, &tls.Config{
		Certificates: []tls.Certificate{certificate},
		MinVersion:   tls.VersionTLS12,
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(authority.CACertPEM()) {
		t.Fatal("CA PEM could not be added to the root pool")
	}
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
	}}
	get := func(path string) (int, http.Header, []byte) {
		t.Helper()
		resp, err := client.Get("https://" + srv.Addr() + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return resp.StatusCode, resp.Header, body
	}

	status, _, body := get("/api/https")
	if status != http.StatusOK {
		t.Fatalf("GET /api/https status = %d", status)
	}
	var info struct {
		CAURL string `json:"caUrl"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		t.Fatalf("decode https info: %v", err)
	}
	if info.CAURL != "/api/https/ca.crt" {
		t.Fatalf("caUrl = %q", info.CAURL)
	}

	status, header, body := get("/api/https/ca.crt")
	if status != http.StatusOK {
		t.Fatalf("GET CA status = %d", status)
	}
	if got := header.Get("Content-Type"); got != "application/x-x509-ca-cert" {
		t.Fatalf("CA content-type = %q", got)
	}
	if string(body) != string(authority.CACertPEM()) {
		t.Fatal("downloaded CA does not match the authority")
	}

	status, _, body = get("/")
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d", status)
	}
	if !strings.Contains(string(body), `id="root"`) {
		t.Fatalf("page does not look like the app shell: %.100s", body)
	}

	// 同一个地址仍要接受 Wails 窗口使用的明文 HTTP。
	plainResp, err := http.Get("http://" + srv.Addr() + "/api/https")
	if err != nil {
		t.Fatalf("plain HTTP GET on the same address: %v", err)
	}
	defer plainResp.Body.Close()
	if plainResp.StatusCode != http.StatusOK {
		t.Fatalf("plain HTTP status = %d", plainResp.StatusCode)
	}
}
