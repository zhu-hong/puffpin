package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"local/puffpin/internal/usecase/chat"
	"local/puffpin/internal/usecase/chatfile"
)

// chatServer starts the real router on a real port: upgrading needs an
// http.Hijacker, which httptest.ResponseRecorder does not provide.
func chatServer(t *testing.T, maxClients int) (*httptest.Server, *chat.Hub) {
	t.Helper()
	server, hub, _ := chatServerWithFiles(t, maxClients)
	return server, hub
}

func chatServerWithFiles(t *testing.T, maxClients int) (*httptest.Server, *chat.Hub, *chatfile.Service) {
	t.Helper()
	hub := chat.NewHub(maxClients)
	files := newTestChatFiles()
	server := httptest.NewServer(NewRouter(http.NotFoundHandler(), Deps{
		Chat:      hub,
		ChatFiles: files,
		LANHost:   func() (string, bool) { return "192.168.1.10", true },
	}))
	t.Cleanup(server.Close)
	return server, hub, files
}

func dialChat(t *testing.T, server *httptest.Server, id, name string) *websocket.Conn {
	t.Helper()
	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") +
		"/api/chat/ws?id=" + url.QueryEscape(id) + "&name=" + url.QueryEscape(name)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := websocket.Dial(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", wsURL, err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func readFrame[T any](t *testing.T, conn *websocket.Conn) T {
	t.Helper()
	var frame T

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if err := json.Unmarshal(data, &frame); err != nil {
		t.Fatalf("decode %q: %v", data, err)
	}
	return frame
}

func writeFrame(t *testing.T, conn *websocket.Conn, payload string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := conn.Write(ctx, websocket.MessageText, []byte(payload)); err != nil {
		t.Fatalf("write %q: %v", payload, err)
	}
}

// readCloseCode reads until the connection closes and returns its status.
func readCloseCode(t *testing.T, conn *websocket.Conn) websocket.StatusCode {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	for {
		if _, _, err := conn.Read(ctx); err != nil {
			return websocket.CloseStatus(err)
		}
	}
}

func TestChatSocketDeliversMessages(t *testing.T) {
	server, _ := chatServer(t, 20)

	a := dialChat(t, server, "client-a", "甲")
	welcome := readFrame[map[string]any](t, a)
	if len(welcome) != 1 || welcome["type"] != "welcome" {
		t.Fatalf("welcome = %+v", welcome)
	}

	b := dialChat(t, server, "client-b", "乙")
	readFrame[welcomeFrame](t, b)

	writeFrame(t, a, `{"type":"message","kind":"text","text":"你好"}`)

	for name, conn := range map[string]*websocket.Conn{"a": a, "b": b} {
		msg := readFrame[messageFrame](t, conn)
		if msg.Type != "message" || msg.Kind != "text" || msg.From.ID != "client-a" || msg.Text != "你好" {
			t.Fatalf("message for %s = %+v", name, msg)
		}
		if msg.TS <= 0 {
			t.Fatalf("message ts = %d", msg.TS)
		}
	}
}

func TestChatSocketRequiresUpgrade(t *testing.T) {
	server, _ := chatServer(t, 20)

	resp, err := http.Get(server.URL + "/api/chat/ws?id=client-a&name=" + url.QueryEscape("甲"))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}

	var body errorResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Code != CodeBadRequest {
		t.Fatalf("code = %q, want %q", body.Error.Code, CodeBadRequest)
	}
}

func TestChatSocketRejectsBadName(t *testing.T) {
	server, _ := chatServer(t, 20)

	resp, err := http.Get(server.URL + "/api/chat/ws?id=client-a&name=%20%20")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestChatSocketRejectsBadID(t *testing.T) {
	server, _ := chatServer(t, 20)

	resp, err := http.Get(server.URL + "/api/chat/ws?id=short&name=" + url.QueryEscape("甲"))
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestChatSocketFull(t *testing.T) {
	server, _ := chatServer(t, 1)

	first := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, first)

	second := dialChat(t, server, "client-b", "乙")
	full := readFrame[errorFrame](t, second)
	if full.Code != "chat_full" {
		t.Fatalf("error frame = %+v", full)
	}
	if code := readCloseCode(t, second); code != chat.CloseRoomFull {
		t.Fatalf("close code = %d, want %d", code, chat.CloseRoomFull)
	}
}

func TestChatSocketReplaced(t *testing.T) {
	server, _ := chatServer(t, 20)

	old := dialChat(t, server, "client-a", "旧名")
	readFrame[welcomeFrame](t, old)

	current := dialChat(t, server, "client-a", "新名")
	readFrame[welcomeFrame](t, current)
	writeFrame(t, current, `{"type":"message","kind":"text","text":"你好"}`)
	if msg := readFrame[messageFrame](t, current); msg.From.Name != "新名" {
		t.Fatalf("顶替后发送者 = %+v", msg.From)
	}
	if code := readCloseCode(t, old); code != chat.CloseReplaced {
		t.Fatalf("old close code = %d, want %d", code, chat.CloseReplaced)
	}
}

func TestChatSocketRejectsBadFrames(t *testing.T) {
	server, _ := chatServer(t, 20)

	conn := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, conn)

	bad := []string{
		"not json",
		`{"type":"join"}`,
		`{"type":"message","kind":"text","text":"   "}`,
		`{"type":"message","text":"缺 kind"}`,
		`{"type":"message","kind":"video"}`,
		`{"type":"message","kind":"text","text":"` + strings.Repeat("字", 2001) + `"}`,
	}
	for _, payload := range bad {
		writeFrame(t, conn, payload)
		frame := readFrame[errorFrame](t, conn)
		if frame.Code != "chat_bad_message" {
			t.Fatalf("payload %q error frame = %+v", payload, frame)
		}
	}

	writeFrame(t, conn, `{"type":"message","kind":"text","text":"还活着"}`)
	msg := readFrame[messageFrame](t, conn)
	if msg.Text != "还活着" {
		t.Fatalf("message after errors = %+v", msg)
	}
}

func TestLateWebSocketJoinsDuringShutdown(t *testing.T) {
	closing := make(chan struct{})
	close(closing)
	srv := httptest.NewServer(NewRouter(http.NotFoundHandler(), Deps{
		Closing: closing, Chat: chat.NewHub(1), Trackpad: mustTrackpadService(t, true),
	}))
	defer srv.Close()
	for _, path := range []string{"/api/chat/ws?id=client-a&name=test", "/api/trackpad/ws"} {
		conn := dialTrackpadAt(t, srv, path, nil)
		if got := readCloseCode(t, conn); got != websocket.StatusGoingAway {
			t.Fatalf("%s 退出时关闭码 = %d", path, got)
		}
	}
}

func TestChatSocketHubClose(t *testing.T) {
	server, hub := chatServer(t, 20)

	conn := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, conn)

	hub.Close()

	if code := readCloseCode(t, conn); code != chat.CloseGoingAway {
		t.Fatalf("close code = %d, want %d", code, chat.CloseGoingAway)
	}
}

func TestChatSocketPingPong(t *testing.T) {
	server, _ := chatServer(t, 20)

	conn := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, conn)

	writeFrame(t, conn, `{"type":"ping"}`)

	pong := readFrame[map[string]string](t, conn)
	if pong["type"] != "pong" {
		t.Fatalf("pong frame = %+v", pong)
	}

	writeFrame(t, conn, `{"type":"message","kind":"text","text":"还在"}`)
	msg := readFrame[messageFrame](t, conn)
	if msg.Text != "还在" {
		t.Fatalf("message after ping = %+v", msg)
	}
}

func TestChatSocketLeaveKeepsOtherConnectionActive(t *testing.T) {
	server, _ := chatServer(t, 20)

	a := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, a)

	b := dialChat(t, server, "client-b", "乙")
	readFrame[welcomeFrame](t, b)

	if err := b.Close(websocket.StatusNormalClosure, ""); err != nil {
		t.Fatalf("close b: %v", err)
	}

	writeFrame(t, a, `{"type":"ping"}`)
	if frame := readFrame[pongFrame](t, a); frame.Type != "pong" {
		t.Fatalf("对方离开后收到 %q，期望 pong", frame.Type)
	}
}

func TestChatSocketRejectsBadFile(t *testing.T) {
	server, _ := chatServer(t, 20)

	conn := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, conn)

	bad := []string{
		`{"type":"message","kind":"file"}`,
		`{"type":"message","kind":"file","file":{"name":"a.png","size":1,"mime":"image/png"}}`,
		`{"type":"message","kind":"file","file":{"name":"a.png","size":1,"mime":"image/png","url":"ftp://host/a"}}`,
		`{"type":"message","kind":"file","file":{"name":"","size":1,"mime":"image/png","url":"http://host/a"}}`,
		`{"type":"message","kind":"file","file":{"name":"a.png","size":-1,"mime":"image/png","url":"http://host/a"}}`,
	}
	for _, payload := range bad {
		writeFrame(t, conn, payload)
		frame := readFrame[errorFrame](t, conn)
		if frame.Code != "chat_bad_message" {
			t.Fatalf("payload %q error frame = %+v", payload, frame)
		}
	}
}

func TestChatSocketRename(t *testing.T) {
	server, _ := chatServer(t, 20)

	a := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, a)

	b := dialChat(t, server, "client-b", "乙")
	readFrame[welcomeFrame](t, b)

	writeFrame(t, a, `{"type":"rename","name":"甲改"}`)

	writeFrame(t, a, `{"type":"message","kind":"text","text":"改名后"}`)
	for name, conn := range map[string]*websocket.Conn{"a": a, "b": b} {
		msg := readFrame[messageFrame](t, conn)
		if msg.From.ID != "client-a" || msg.From.Name != "甲改" {
			t.Fatalf("message for %s from = %+v, want the new name", name, msg.From)
		}
	}
}

func TestChatSocketRenameRejectsBadName(t *testing.T) {
	server, _ := chatServer(t, 20)

	a := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, a)

	writeFrame(t, a, `{"type":"rename","name":"  "}`)
	errFrame := readFrame[errorFrame](t, a)
	if errFrame.Code != "chat_bad_message" {
		t.Fatalf("error frame = %+v, want chat_bad_message", errFrame)
	}

	// 连接还在，后续消息按原名字发出。
	writeFrame(t, a, `{"type":"message","kind":"text","text":"还在"}`)
	msg := readFrame[messageFrame](t, a)
	if msg.From.Name != "甲" {
		t.Fatalf("message from = %+v, want the original name", msg.From)
	}
}

func TestChatSocketBroadcastsFileMessages(t *testing.T) {
	server, _, files := chatServerWithFiles(t, 20)

	status, err := files.Create("截图 1.png", 5, "image/png", fileSHA256("hello"))
	if err != nil {
		t.Fatalf("create file: %v", err)
	}
	if _, err := files.WriteChunk(status.ID, 0, []byte("hello")); err != nil {
		t.Fatalf("write chunk: %v", err)
	}
	if _, err := files.Complete(status.ID); err != nil {
		t.Fatalf("complete file: %v", err)
	}
	uploading, err := files.Create("half.bin", 5, "", strings.Repeat("b", 64))
	if err != nil {
		t.Fatalf("create uploading file: %v", err)
	}

	first := dialChat(t, server, "client-a", "甲")
	readFrame[welcomeFrame](t, first)
	second := dialChat(t, server, "client-b", "乙")
	readFrame[welcomeFrame](t, second)

	wantURL := "/api/chat/files/" + status.ID + "/content"

	sendFile := func(fileID string) {
		writeFrame(t, first, `{"type":"message","kind":"file","fileId":"`+fileID+`"}`)
	}
	readMessage := func(conn *websocket.Conn) messageFrame {
		t.Helper()
		msg := readFrame[messageFrame](t, conn)
		if msg.Type != "message" || msg.Kind != "file" || msg.From.ID != "client-a" || msg.From.Name != "甲" {
			t.Fatalf("file message = %+v", msg)
		}
		if msg.File == nil {
			t.Fatalf("file message without file: %+v", msg)
		}
		return msg
	}

	sendFile(status.ID)
	seen := make([]string, 0, 2)
	for name, conn := range map[string]*websocket.Conn{"a": first, "b": second} {
		msg := readMessage(conn)
		if msg.ID == "" || msg.TS <= 0 {
			t.Fatalf("message for %s = %+v", name, msg)
		}
		if msg.File.Name != "截图 1.png" || msg.File.Size != 5 || msg.File.Mime != "image/png" {
			t.Fatalf("file for %s = %+v", name, msg.File)
		}
		if msg.File.URL != wantURL {
			t.Fatalf("file url for %s = %q, want %q", name, msg.File.URL, wantURL)
		}
		seen = append(seen, msg.ID)
	}

	// Sending the same file again creates a second message with its own id.
	sendFile(status.ID)
	for name, conn := range map[string]*websocket.Conn{"a": first, "b": second} {
		msg := readMessage(conn)
		if msg.ID == seen[0] || msg.ID == seen[1] {
			t.Fatalf("repeat message for %s reused id %q", name, msg.ID)
		}
	}

	// An uploading file is not ready.
	sendFile(uploading.ID)
	if frame := readFrame[errorFrame](t, first); frame.Code != "chat_file_missing" {
		t.Fatalf("uploading file error = %+v", frame)
	}
	// A well-formed id nobody registered is also missing.
	sendFile(strings.Repeat("0", 32))
	if frame := readFrame[errorFrame](t, first); frame.Code != "chat_file_missing" {
		t.Fatalf("unknown file error = %+v", frame)
	}
	// A malformed id is a bad frame.
	writeFrame(t, first, `{"type":"message","kind":"file","fileId":"nope"}`)
	if frame := readFrame[errorFrame](t, first); frame.Code != "chat_bad_message" {
		t.Fatalf("bad file id error = %+v", frame)
	}

	// Errors leave the connection usable.
	writeFrame(t, first, `{"type":"message","kind":"text","text":"还在"}`)
	if msg := readFrame[messageFrame](t, first); msg.Kind != "text" || msg.Text != "还在" {
		t.Fatalf("message after file errors = %+v", msg)
	}
	readFrame[messageFrame](t, second)
}
