package server

import (
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"time"
)

// tlsPeekTimeout 限制一个连接在读第一个字节前能占用多久。分类在独立
// goroutine 里做，所以空闲连接不会挡住 Accept。
const tlsPeekTimeout = 10 * time.Second

// autoTLSListener 在同一个 TCP 端口上接收明文 HTTP 和 TLS：按连接的第一个
// 字节分流，0x16 是 TLS 握手记录，其余按普通 HTTP 处理。TLS 连接被包成
// *tls.Conn 交给 http.Server，它会完成握手并填充 Request.TLS。
type autoTLSListener struct {
	net.Listener
	tlsConfig *tls.Config
	conns     chan net.Conn
	done      chan struct{}
	closeOnce sync.Once

	mu  sync.Mutex
	err error
}

func newAutoTLSListener(inner net.Listener, tlsConfig *tls.Config) *autoTLSListener {
	listener := &autoTLSListener{
		Listener:  inner,
		tlsConfig: tlsConfig,
		conns:     make(chan net.Conn),
		done:      make(chan struct{}),
	}
	go listener.acceptLoop()
	return listener
}

func (l *autoTLSListener) acceptLoop() {
	var tempDelay time.Duration
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			if l.isClosed() {
				return
			}
			// 文件描述符耗尽这类临时错误退避重试，和 net/http.Server.Serve
			// 的做法一致；一刀切关掉 listener 会让服务一直停到重启。
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Temporary() {
				if tempDelay == 0 {
					tempDelay = 5 * time.Millisecond
				} else {
					tempDelay *= 2
				}
				if tempDelay > time.Second {
					tempDelay = time.Second
				}
				time.Sleep(tempDelay)
				continue
			}
			l.mu.Lock()
			if l.err == nil {
				l.err = err
			}
			l.mu.Unlock()
			_ = l.Close()
			return
		}
		tempDelay = 0
		go l.classify(conn)
	}
}

func (l *autoTLSListener) classify(conn net.Conn) {
	if err := conn.SetReadDeadline(time.Now().Add(tlsPeekTimeout)); err != nil {
		_ = conn.Close()
		return
	}
	var first [1]byte
	if _, err := io.ReadFull(conn, first[:]); err != nil {
		_ = conn.Close()
		return
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		_ = conn.Close()
		return
	}

	var wrapped net.Conn = &prefixConn{Conn: conn, prefix: first[:]}
	if first[0] == 0x16 {
		wrapped = tls.Server(wrapped, l.tlsConfig)
	}
	select {
	case l.conns <- wrapped:
	case <-l.done:
		_ = wrapped.Close()
	}
}

func (l *autoTLSListener) Accept() (net.Conn, error) {
	select {
	case <-l.done:
		return nil, l.acceptError()
	default:
	}
	select {
	case conn := <-l.conns:
		return conn, nil
	case <-l.done:
		return nil, l.acceptError()
	}
}

func (l *autoTLSListener) Close() error {
	l.closeOnce.Do(func() {
		close(l.done)
	})
	err := l.Listener.Close()
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func (l *autoTLSListener) acceptError() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err != nil {
		return l.err
	}
	return net.ErrClosed
}

func (l *autoTLSListener) isClosed() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// prefixConn 先吐出分类时读到的那个字节，再读底层连接。
type prefixConn struct {
	net.Conn
	prefix []byte
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.prefix) == 0 {
		return c.Conn.Read(p)
	}
	n := copy(p, c.prefix)
	c.prefix = c.prefix[n:]
	return n, nil
}
