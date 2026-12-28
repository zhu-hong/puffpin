package chat

import (
	"errors"
	"sync"
	"testing"
)

// fakeConn records what the Hub sends and how it closes, so the Hub can be
// tested without a network connection.
type fakeConn struct {
	mu     sync.Mutex
	sent   [][]byte
	code   int
	full   bool
	closed bool
}

func (f *fakeConn) Send(p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.full {
		return errors.New("queue full")
	}
	f.sent = append(f.sent, p)
	return nil
}

func (f *fakeConn) Close(code int, _ string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.code = code
	f.closed = true
}

func TestJoinSameIDReplacesOld(t *testing.T) {
	h := NewHub(1)
	old, current := &fakeConn{}, &fakeConn{}
	if err := h.Join("client-a", old); err != nil {
		t.Fatal(err)
	}
	if err := h.Join("client-a", current); err != nil {
		t.Fatal(err)
	}
	if old.code != CloseReplaced || h.BroadcastFrom("client-a", old, []byte("旧消息")) {
		t.Fatal("旧连接未被顶替")
	}
	h.Leave("client-a", old)
	if !h.BroadcastFrom("client-a", current, []byte("新消息")) || len(current.sent) != 1 || string(current.sent[0]) != "新消息" {
		t.Fatalf("新连接收到的消息 = %q", current.sent)
	}
}

func TestLeaveReleasesSlot(t *testing.T) {
	h := NewHub(1)
	a, b := &fakeConn{}, &fakeConn{}
	if err := h.Join("client-a", a); err != nil {
		t.Fatal(err)
	}
	if err := h.Join("client-b", b); !errors.Is(err, ErrFull) {
		t.Fatalf("满员时加入返回 %v", err)
	}
	h.Leave("client-a", a)
	if err := h.Join("client-b", b); err != nil {
		t.Fatal(err)
	}
	if h.BroadcastFrom("client-a", a, []byte("旧消息")) || len(b.sent) != 0 {
		t.Fatal("离开的连接仍能广播")
	}
}

func TestCloseClosesAll(t *testing.T) {
	h := NewHub(20)
	a := &fakeConn{}
	b := &fakeConn{}
	if err := h.Join("client-a", a); err != nil {
		t.Fatalf("join a: %v", err)
	}
	if err := h.Join("client-b", b); err != nil {
		t.Fatalf("join b: %v", err)
	}

	h.Close()

	for name, conn := range map[string]*fakeConn{"a": a, "b": b} {
		if !conn.closed {
			t.Fatalf("conn %s not closed", name)
		}
		if conn.code != CloseGoingAway {
			t.Fatalf("conn %s close code = %d, want %d", name, conn.code, CloseGoingAway)
		}
	}
	if h.BroadcastFrom("client-a", a, []byte("旧消息")) {
		t.Fatal("关闭后仍能广播")
	}
}

func TestBroadcastFromRejectsDroppedSender(t *testing.T) {
	h := NewHub(20)
	sender := &fakeConn{}
	listener := &fakeConn{}
	if err := h.Join("sender-id", sender); err != nil {
		t.Fatalf("join sender: %v", err)
	}
	if err := h.Join("listener-id", listener); err != nil {
		t.Fatalf("join listener: %v", err)
	}

	sender.full = true
	if !h.BroadcastFrom("listener-id", listener, []byte("hello")) || sender.code != CloseSlowClient {
		t.Fatal("应移除慢连接并保留发送者")
	}
	if h.BroadcastFrom("sender-id", sender, []byte("late message")) {
		t.Fatal("已移除的连接仍能广播")
	}
	if len(listener.sent) != 1 || string(listener.sent[0]) != "hello" {
		t.Fatalf("收到的消息 = %q", listener.sent)
	}
}

func TestBroadcastFromDeliversForCurrentSender(t *testing.T) {
	h := NewHub(20)
	sender := &fakeConn{}
	listener := &fakeConn{}
	if err := h.Join("sender-id", sender); err != nil {
		t.Fatalf("join sender: %v", err)
	}
	if err := h.Join("listener-id", listener); err != nil {
		t.Fatalf("join listener: %v", err)
	}

	if !h.BroadcastFrom("sender-id", sender, []byte("hello")) {
		t.Fatal("当前连接无法广播")
	}
	if len(sender.sent) != 1 || string(sender.sent[0]) != "hello" {
		t.Fatalf("发送者收到的消息 = %q", sender.sent)
	}
	if len(listener.sent) != 1 || string(listener.sent[0]) != "hello" {
		t.Fatalf("listener sent = %q, want hello", listener.sent)
	}
}
