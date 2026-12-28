package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// Server wraps an http.Server so the composition root can start it before the
// UI and stop it on shutdown. It does not build routes or handlers.
type Server struct {
	httpServer  *http.Server
	listener    net.Listener
	tlsConfig   *tls.Config
	connections *connections
}

// New creates a server that will serve handler on addr once Start is called.
func New(addr string, handler http.Handler) *Server {
	return &Server{
		httpServer: &http.Server{
			Addr:              addr,
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			// WebSocket 和大文件下载会长期占连接，不能设 ReadTimeout；空闲的
			// keep-alive 连接则不需要一直占着 fd 和 goroutine。
			IdleTimeout: 120 * time.Second,
		},
	}
}

// NewTLS 创建一个在同一个地址上同时接受明文 HTTP 和 TLS 连接的 Server：
// 连接按首字节分流，TLS 使用给定的 tls.Config。
func NewTLS(addr string, handler http.Handler, tlsConfig *tls.Config) *Server {
	server := New(addr, handler)
	server.tlsConfig = tlsConfig
	return server
}

// Start binds addr and serves in the background. Listening happens
// synchronously so a busy port surfaces as an error here instead of inside a
// goroutine that can only log it.
func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.httpServer.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.httpServer.Addr, err)
	}
	if runtime.GOOS == "darwin" && listener.Addr().(*net.TCPAddr).IP.IsUnspecified() {
		if err := verifyLoopback(listener.(*net.TCPListener)); err != nil {
			return errors.Join(err, listener.Close())
		}
	}
	// 在 TLS 分流之前登记底层连接，覆盖尚未发出首字节和已升级的 WebSocket。
	s.connections = &connections{Listener: listener, open: make(map[net.Conn]struct{}), drained: make(chan struct{})}
	listener = s.connections
	if s.tlsConfig != nil {
		listener = newAutoTLSListener(listener, s.tlsConfig)
	}
	s.listener = listener

	go func() {
		if err := s.httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server stopped unexpectedly", "addr", listener.Addr().String(), "err", err)
		}
	}()
	return nil
}

// macOS 允许通配监听与已有的 IPv4 回环监听共存。业务开始前只建立 TCP 连接，
// 根据两端地址确认桌面请求会到达自己的监听器，不向其他进程发送任何内容。
func verifyLoopback(listener *net.TCPListener) (err error) {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	const timeout = time.Second
	probe, err := net.DialTimeout("tcp4", addr, timeout)
	if err != nil {
		return fmt.Errorf("无法连接桌面服务 %s：%w", addr, err)
	}
	defer func() { err = errors.Join(err, probe.Close()) }()
	if err := listener.SetDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}
	for {
		conn, err := listener.AcceptTCP()
		if err != nil {
			return fmt.Errorf("无法确认桌面服务 %s 的归属，请检查端口占用：%w", addr, err)
		}
		match := conn.LocalAddr().String() == addr && conn.RemoteAddr().String() == probe.LocalAddr().String()
		if err := conn.Close(); err != nil {
			return err
		}
		if match {
			return listener.SetDeadline(time.Time{})
		}
	}
}

// Addr returns the address the server is bound to. Before Start it is the
// configured address; afterwards it is the resolved one, which is how tests
// learn the port when they listen on :0.
func (s *Server) Addr() string {
	if s.listener == nil {
		return s.httpServer.Addr
	}
	return s.listener.Addr().String()
}

// Shutdown stops accepting connections and waits for in-flight requests until
// ctx expires. It is safe to call when the server never started or is already
// stopped.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.listener == nil {
		return nil
	}
	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.ForceClose()
		return fmt.Errorf("shutdown http server: %w", err)
	}
	// net/http 不等待被接管的连接；等 WebSocket 关闭握手实际结束。
	select {
	case <-s.connections.drained:
		return nil
	case <-ctx.Done():
		s.ForceClose()
		return ctx.Err()
	}
}

// ForceClose 在退出预算用尽时关闭仍占用的底层连接，包括已被接管的连接。
func (s *Server) ForceClose() {
	if s.connections == nil {
		return
	}
	if err := s.connections.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		slog.Error("关闭监听失败", "err", err)
	}
	s.connections.mu.Lock()
	defer s.connections.mu.Unlock()
	for conn := range s.connections.open {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			slog.Error("强制关闭连接失败", "err", err)
		}
	}
}

type connections struct {
	net.Listener
	mu      sync.Mutex
	open    map[net.Conn]struct{}
	closed  bool
	drained chan struct{}
}

func (l *connections) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil, errors.Join(net.ErrClosed, conn.Close())
	}
	l.open[conn] = struct{}{}
	return &trackedConn{Conn: conn, owner: l}, nil
}

func (l *connections) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if len(l.open) == 0 {
		close(l.drained)
	}
	return l.Listener.Close()
}

type trackedConn struct {
	net.Conn
	owner *connections
}

func (c *trackedConn) Close() error {
	err := c.Conn.Close()
	l := c.owner
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, ok := l.open[c.Conn]; ok {
		delete(l.open, c.Conn)
		if l.closed && len(l.open) == 0 {
			close(l.drained)
		}
	}
	return err
}
