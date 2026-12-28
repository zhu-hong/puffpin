package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"local/puffpin/internal/repo/localcert"
)

func TestServerServesAndShutsDown(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pong"))
	})
	srv := New("127.0.0.1:0", handler)
	if err := srv.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	})

	resp, err := http.Get("http://" + srv.Addr())
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "pong" {
		t.Fatalf("body = %q, want %q", body, "pong")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	conn, err := net.DialTimeout("tcp", srv.Addr(), 100*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Fatal("listener still accepts connections after Shutdown")
	}
}

func TestStartReportsBusyPort(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer occupied.Close()

	srv := New(occupied.Addr().String(), http.NotFoundHandler())
	if err := srv.Start(); err == nil {
		t.Fatal("Start succeeded on an address that is already in use")
	}
}

func TestWildcardListenerRejectsOccupiedLoopback(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("仅 macOS 需要验证重叠监听")
	}
	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := occupied.Close(); err != nil {
			t.Error(err)
		}
	}()
	addr := ":" + strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port)
	srv := New(addr, http.NotFoundHandler())
	if err := srv.Start(); err == nil {
		srv.ForceClose()
		t.Fatal("已有进程接收桌面请求时不应启动")
	}
	// 失败只释放新建的通配监听，不关闭其他进程的回环监听。
	rebound, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if err := rebound.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestWildcardListenerServesLoopback(t *testing.T) {
	srv := New(":0", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.ForceClose()
	_, port, err := net.SplitHostPort(srv.Addr())
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("收到其他服务的响应：%d", resp.StatusCode)
	}
}

func newTLSTestServer(t *testing.T, handler http.Handler) (*Server, *http.Client) {
	t.Helper()
	authority, err := localcert.LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	certificate, err := authority.ServerCertificate([]string{"127.0.0.1"})
	if err != nil {
		t.Fatalf("ServerCertificate: %v", err)
	}
	srv := NewTLS("127.0.0.1:0", handler, &tls.Config{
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
	return srv, client
}

func TestTLSServerServesHTTPAndHTTPSOnOneAddress(t *testing.T) {
	srv, client := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			_, _ = w.Write([]byte("secure"))
			return
		}
		_, _ = w.Write([]byte("plain"))
	}))
	getBody := func(client *http.Client, url string) string {
		t.Helper()
		resp, err := client.Get(url)
		if err != nil {
			t.Fatalf("GET %s: %v", url, err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read %s: %v", url, err)
		}
		return string(body)
	}
	if got := getBody(client, "https://"+srv.Addr()+"/"); got != "secure" {
		t.Fatalf("HTTPS body = %q, want secure", got)
	}
	if got := getBody(&http.Client{Timeout: time.Second}, "http://"+srv.Addr()+"/"); got != "plain" {
		t.Fatalf("HTTP body = %q, want plain", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	conn, err := net.DialTimeout("tcp", srv.Addr(), 100*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Fatal("listener still accepts connections after Shutdown")
	}
}

func TestTLSDetectionDoesNotBlockOtherConnections(t *testing.T) {
	srv, client := newTLSTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("pong"))
	}))
	idle, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatalf("open idle connection: %v", err)
	}
	defer idle.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+srv.Addr()+"/", nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET while an idle connection is open: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(body) != "pong" {
		t.Fatalf("body = %q, want pong", body)
	}
}

func TestShutdownWaitsForHijackedConnection(t *testing.T) {
	upgraded := make(chan net.Conn, 1)
	srv := New("127.0.0.1:0", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
		}
		upgraded <- conn
	}))
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.ForceClose()
	client, err := net.DialTimeout("tcp", srv.Addr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := io.WriteString(client, "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	conn := <-upgraded
	if conn == nil {
		t.Fatal("接管连接失败")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := srv.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("对端未关闭时应等到超时，得到 %v", err)
	}
	if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("超时后底层连接未关闭：%v", err)
	}
	if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
}

func TestServerSetsIdleTimeout(t *testing.T) {
	srv := New("127.0.0.1:0", http.NotFoundHandler())
	if srv.httpServer.IdleTimeout != 120*time.Second {
		t.Fatalf("IdleTimeout = %v, want 120s", srv.httpServer.IdleTimeout)
	}
}

type temporaryAcceptError struct{}

func (temporaryAcceptError) Error() string   { return "temporary accept failure" }
func (temporaryAcceptError) Timeout() bool   { return true }
func (temporaryAcceptError) Temporary() bool { return true }

// flakyListener 第一次 Accept 返回 Temporary 错误，之后正常转发。
type flakyListener struct {
	net.Listener
	failed atomic.Bool
}

func (l *flakyListener) Accept() (net.Conn, error) {
	if l.failed.CompareAndSwap(false, true) {
		return nil, temporaryAcceptError{}
	}
	return l.Listener.Accept()
}

func TestAutoTLSListenerRetriesTemporaryAcceptError(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	listener := newAutoTLSListener(&flakyListener{Listener: inner}, &tls.Config{MinVersion: tls.VersionTLS12})
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()

	var conn net.Conn
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		conn, err = net.DialTimeout("tcp", listener.Addr().String(), 50*time.Millisecond)
		if err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("listener did not accept after a temporary error: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("G")); err != nil {
		t.Fatalf("write first byte: %v", err)
	}

	select {
	case got := <-accepted:
		_ = got.Close()
	case err := <-acceptErr:
		t.Fatalf("Accept failed after a temporary error: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("Accept did not return the connection")
	}
}
