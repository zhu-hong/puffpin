package chat

import (
	"errors"
	"sync"

	domainchat "local/puffpin/internal/domain/chat"
)

// Member is one participant of the room. It is re-exported so the HTTP layer
// can build its DTOs without importing the domain package too.
type Member = domainchat.Member

// ValidID and ValidName expose the domain input rules to the HTTP layer.
func ValidID(id string) bool     { return domainchat.ValidID(id) }
func ValidName(name string) bool { return domainchat.ValidName(name) }

// ErrFull reports a join that the room cannot accept.
var ErrFull = errors.New("chat room full")

// Close codes this usecase asks the transport to send. 4000-4999 is the
// application range; 1001 and 1008 are the protocol's own.
const (
	CloseGoingAway  = 1001
	CloseSlowClient = 1008
	CloseRoomFull   = 4001
	CloseReplaced   = 4002
)

// Conn is the write side of one connection. Send must not block: a full
// queue returns an error and the Hub drops the connection.
type Conn interface {
	Send(payload []byte) error
	Close(code int, reason string)
}

// Hub 按身份管理单个房间的连接。
type Hub struct {
	mu    sync.Mutex
	max   int
	peers map[string]Conn
}

func NewHub(maxClients int) *Hub {
	return &Hub{max: maxClients, peers: make(map[string]Conn, maxClients)}
}

// Join 允许同一身份在满员时顶替旧连接。
func (h *Hub) Join(id string, conn Conn) error {
	h.mu.Lock()
	old, exists := h.peers[id]
	if !exists && len(h.peers) >= h.max {
		h.mu.Unlock()
		return ErrFull
	}
	h.peers[id] = conn
	h.mu.Unlock()

	// 关闭握手不能阻塞其他连接。
	if exists && old != conn {
		old.Close(CloseReplaced, "replaced")
	}
	return nil
}

func (h *Hub) Leave(id string, conn Conn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.peers[id] == conn {
		delete(h.peers, id)
	}
}

// BroadcastFrom 在同一把锁下检查发送者并广播，防止已被顶替或移除的连接继续发消息。
// 返回值表示发送者能否继续读下一帧。
func (h *Hub) BroadcastFrom(id string, conn Conn, payload []byte) bool {
	h.mu.Lock()
	if h.peers[id] != conn {
		h.mu.Unlock()
		return false
	}
	var dropped []Conn
	for key, peer := range h.peers {
		if err := peer.Send(payload); err != nil {
			dropped = append(dropped, peer)
			delete(h.peers, key)
		}
	}
	active := h.peers[id] == conn
	h.mu.Unlock()

	for _, peer := range dropped {
		peer.Close(CloseSlowClient, "slow client")
	}
	return active
}

// Close drops every connection and asks it to report CloseGoingAway. The map
// is emptied first so a second Close does not close anything twice.
func (h *Hub) Close() {
	h.mu.Lock()
	conns := h.peers
	h.peers = make(map[string]Conn)
	h.mu.Unlock()

	for _, conn := range conns {
		conn.Close(CloseGoingAway, "going away")
	}
}
