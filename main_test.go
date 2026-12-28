package main

import (
	"context"
	"io"
	catalogapi "local/puffpin/internal/repo/bfzy"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"local/puffpin/api"
	"local/puffpin/internal/platform/player"
	"local/puffpin/internal/repo/remotehttp"
	"local/puffpin/internal/repo/subscriptions"
	"local/puffpin/internal/server"
	"local/puffpin/internal/usecase/adblock"
	"local/puffpin/internal/usecase/subscription"
)

func TestStartupDirectoryFailure(t *testing.T) {
	for _, name := range []string{"https", "files"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("AppData", home)
			root, err := os.UserConfigDir()
			if err != nil || (root != home && !strings.HasPrefix(root, home+string(os.PathSeparator))) {
				t.Fatalf("配置目录未隔离：%q, %v", root, err)
			}
			dir := filepath.Join(root, "Puffpin")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			blocked := filepath.Join(dir, name)
			if err := os.WriteFile(blocked, []byte("保留"), 0o600); err != nil {
				t.Fatal(err)
			}
			if name == "https" {
				_, err = prepareHTTPS()
			} else {
				_, err = registerServices(nil)
			}
			if err == nil || !strings.Contains(err.Error(), blocked) {
				t.Fatalf("启动错误没有指出不可用的目录：%v", err)
			}
			if data, err := os.ReadFile(blocked); err != nil || string(data) != "保留" {
				t.Fatalf("启动失败破坏了原文件：%q, %v", data, err)
			}
		})
	}
}

// TestHTTPServiceServesFrontendAtRoot exercises the real composition: the same
// asset handler Wails gives the native window answers the service port root.
func TestHTTPServiceServesFrontendAtRoot(t *testing.T) {
	srv := server.New("127.0.0.1:0", api.NewRouter(application.AssetFileServerFS(assets), api.Deps{
		AdBlock:       newTestAdBlockService(),
		Subscriptions: newTestSubscriptionService(t),
	}))
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	get := func(path string) (int, string) {
		t.Helper()
		resp, err := http.Get("http://" + srv.Addr() + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return resp.StatusCode, string(body)
	}

	status, body := get("/")
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", status, http.StatusOK)
	}
	if !strings.Contains(body, `id="root"`) {
		t.Fatal("GET / did not return the app shell")
	}

	// The bundle referenced by the shell has to load through the same port.
	script := regexp.MustCompile(`src="\.(/assets/[^"]+\.js)"`).FindStringSubmatch(body)
	if script == nil {
		t.Fatal("index.html references no frontend bundle")
	}
	if status, _ := get(script[1]); status != http.StatusOK {
		t.Fatalf("GET %s status = %d, want %d", script[1], status, http.StatusOK)
	}

	// API routes keep their own behaviour; unknown paths are not the app shell.
	if status, _ := get("/healthz"); status != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want %d", status, http.StatusOK)
	}
	if status, _ := get("/does-not-exist"); status != http.StatusNotFound {
		t.Fatalf("GET /does-not-exist status = %d, want %d", status, http.StatusNotFound)
	}
}

// newTestAdBlockService 用真实依赖构建过滤器；player 是平台启动器，测试不会调用它。
func newTestAdBlockService() *adblock.Service {
	return adblock.New(
		remotehttp.New(remotehttp.NewClient(15*time.Second)),
		player.New(),
	)
}

// newTestSubscriptionService 用临时文件建一套真实依赖；测试只访问前端和
// healthz，不会触发订阅请求。
func newTestSubscriptionService(t *testing.T) *subscription.Service {
	t.Helper()
	return subscription.New(
		catalogapi.New(remotehttp.New(remotehttp.NewClient(15*time.Second))),
		subscriptions.NewStore(filepath.Join(t.TempDir(), "subscriptions.json")),
	)
}
