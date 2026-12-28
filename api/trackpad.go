package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/gin-gonic/gin"

	domaintrackpad "local/puffpin/internal/domain/trackpad"
	trackpad "local/puffpin/internal/usecase/trackpad"
)

const (
	trackpadReadLimit    = 64 << 10
	trackpadWriteTimeout = 5 * time.Second
	trackpadPingInterval = 30 * time.Second
	trackpadPingTimeout  = 5 * time.Second
	// trackpadErrorMessageLimit 限制回传给界面的错误说明长度，避免把超长字段值塞进 toast。
	trackpadErrorMessageLimit = 120
)

type trackpadStatusDTO struct {
	Supported bool `json:"supported"`
	Trusted   bool `json:"trusted"`
	Running   bool `json:"running"`
}

type trackpadIncomingFrame struct {
	Type   string  `json:"type"`
	DX     float64 `json:"dx,omitempty"`
	DY     float64 `json:"dy,omitempty"`
	Button string  `json:"button,omitempty"`
	Text   string  `json:"text,omitempty"`
	Key    string  `json:"key,omitempty"`
}

type controlFrame struct {
	Type   string                `json:"type"`
	State  trackpad.ControlState `json:"state"`
	Reason string                `json:"reason,omitempty"`
}

type typedFrame struct {
	Type  string `json:"type"`
	Chars int    `json:"chars"`
}

type keyedFrame struct {
	Type string `json:"type"`
	Key  string `json:"key"`
}

type awakeFrame struct {
	Type string `json:"type"`
}

func registerTrackpadRoutes(engine *gin.Engine, deps Deps) {
	engine.POST("/api/trackpad/check", trackpadCheckHandler(deps))
	engine.GET("/api/trackpad/ws", trackpadSocketHandler(deps))
}

func trackpadCheckHandler(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if deps.Trackpad == nil {
			abortWithError(c, http.StatusInternalServerError, CodeInternal, "trackpad unavailable")
			return
		}
		status, err := deps.Trackpad.Refresh()
		if err != nil {
			slog.Warn("trackpad permission refresh failed", "err", err)
		}
		c.JSON(http.StatusOK, trackpadStatusDTO{
			Supported: status.Supported,
			Trusted:   status.Trusted,
			Running:   status.Running,
		})
	}
}

// trackpadSocketHandler 在未授权时连握手都不创建控制会话。鉴权失败必须返回
// 错误信封，不能静默拒绝；浏览器读不到 WS 握手状态，但普通 HTTP 客户端能读。
func trackpadSocketHandler(deps Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if deps.Trackpad == nil || !deps.Trackpad.Status().Running {
			abortWithError(c, http.StatusForbidden, CodeTrackpadPermissionRequired, "需要辅助功能权限")
			return
		}
		if !checkWebSocketUpgrade(c) {
			return
		}

		conn, err := websocket.Accept(c.Writer, c.Request, &websocket.AcceptOptions{
			// 来源已由 checkWebSocketUpgrade 校验；Wails 的 origin 和请求 Host
			// 不同源，不能交给库的默认校验。
			InsecureSkipVerify: true,
		})
		if err != nil {
			slog.Warn("trackpad accept failed", "err", err)
			return
		}
		conn.SetReadLimit(trackpadReadLimit)
		socket := newTrackpadSocket(conn)

		sessionID, err := deps.Trackpad.Join(socket)
		if err != nil {
			if errors.Is(err, trackpad.ErrNotRunning) {
				_ = sendTrackpadError(socket, "trackpad_permission_required", "需要辅助功能权限")
				socket.Close(trackpad.ClosePermission, "permission required")
				return
			}
			slog.Warn("trackpad session join failed", "err", err)
			_ = sendTrackpadError(socket, "trackpad_input_failed", "控制会话无法启动")
			socket.Close(int(websocket.StatusInternalError), "session failed")
			return
		}

		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("trackpad handler panic", "panic", recovered, "stack", string(debug.Stack()))
				socket.Close(int(websocket.StatusInternalError), "internal error")
				return
			}
			socket.Close(int(websocket.StatusNormalClosure), "")
		}()
		defer func() {
			if err := deps.Trackpad.Leave(sessionID); err != nil {
				slog.Warn("trackpad session leave failed", "err", err)
			}
		}()

		select {
		case <-deps.Closing:
			socket.Close(trackpad.CloseGoingAway, "going away")
			return
		default:
		}

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go socket.writeControls(ctx)
		stopPing := startTrackpadPing(conn, deps.Trackpad)
		defer stopPing()

		readTrackpadMessages(deps.Trackpad, conn, socket, sessionID)
	}
}

func readTrackpadMessages(svc *trackpad.Service, conn *websocket.Conn, socket *trackpadSocket, sessionID uint64) {
	for {
		typ, data, err := conn.Read(context.Background())
		if err != nil {
			return
		}
		if typ != websocket.MessageText {
			if sendTrackpadError(socket, "trackpad_bad_message", "只接受文本消息") {
				continue
			}
			return
		}

		frame, err := decodeTrackpadFrame(data)
		if err != nil {
			if sendTrackpadError(socket, "trackpad_bad_message", "消息格式不对："+trackpadErrorMessage(err.Error())) {
				continue
			}
			return
		}
		switch frame.Type {
		case "ping", "acquire", "takeover":
			if frame.hasInputFields() {
				if !sendTrackpadError(socket, "trackpad_bad_message", frame.Type+" 不接受其他字段") {
					return
				}
				continue
			}
			switch frame.Type {
			case "ping":
				if !sendTrackpadFrame(socket, pongFrame{Type: "pong"}) {
					return
				}
			case "acquire":
				err = svc.Acquire(sessionID)
			case "takeover":
				err = svc.Takeover(sessionID)
			}
			if err != nil {
				slog.Warn("触摸板控制权切换失败", "err", err)
				_ = sendTrackpadError(socket, "trackpad_input_failed", "无法切换控制权，请检查辅助功能权限。")
				return
			}
			continue
		}

		command := frame.command()
		ack, err := svc.Handle(sessionID, command)
		if errors.Is(err, trackpad.ErrSuperseded) {
			// 失权通知到达前发出的输入可能仍在路上。
			continue
		}
		if errors.Is(err, trackpad.ErrInvalidCommand) {
			message := "消息格式不对"
			var invalid *trackpad.InvalidCommandError
			if errors.As(err, &invalid) && invalid.Reason != "" {
				message = trackpadErrorMessage(invalid.Reason)
			}
			if sendTrackpadError(socket, "trackpad_bad_message", message) {
				continue
			}
			return
		}
		if err != nil {
			slog.Warn("trackpad input injection failed", "err", err)
			_ = sendTrackpadError(socket, "trackpad_input_failed", "输入注入失败，请检查辅助功能权限。")
			socket.Close(int(websocket.StatusInternalError), "input injection failed")
			return
		}
		if ack.Awake {
			if !sendTrackpadFrame(socket, awakeFrame{Type: "awake"}) {
				return
			}
			continue
		}

		switch command.Type {
		case domaintrackpad.CommandText:
			if !sendTrackpadFrame(socket, typedFrame{Type: "typed", Chars: ack.TextChars}) {
				return
			}
		case domaintrackpad.CommandKey:
			if !sendTrackpadFrame(socket, keyedFrame{Type: "keyed", Key: ack.Key}) {
				return
			}
		}
	}
}

func decodeTrackpadFrame(data []byte) (trackpadIncomingFrame, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	var frame trackpadIncomingFrame
	if err := decoder.Decode(&frame); err != nil {
		return frame, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return frame, errors.New("unexpected data after JSON frame")
	}
	return frame, nil
}

func (f trackpadIncomingFrame) hasInputFields() bool {
	return f.DX != 0 || f.DY != 0 || f.Button != "" || f.Text != "" || f.Key != ""
}

func (f trackpadIncomingFrame) command() domaintrackpad.Command {
	return domaintrackpad.Command{
		Type:   domaintrackpad.CommandType(f.Type),
		DX:     f.DX,
		DY:     f.DY,
		Button: domaintrackpad.Button(f.Button),
		Text:   f.Text,
		Key:    f.Key,
	}
}

func startTrackpadPing(conn *websocket.Conn, svc *trackpad.Service) func() {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		ticker := time.NewTicker(trackpadPingInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				status, err := svc.Recheck()
				if err != nil {
					slog.Warn("触摸板权限复查失败", "err", err)
				}
				if !status.Running {
					return
				}
				pingCtx, pingCancel := context.WithTimeout(ctx, trackpadPingTimeout)
				err = conn.Ping(pingCtx)
				pingCancel()
				if err != nil {
					slog.Debug("trackpad ping failed", "err", err)
					if closeErr := conn.CloseNow(); closeErr != nil {
						slog.Debug("trackpad close after ping failed", "err", closeErr)
					}
					return
				}
			}
		}
	}()
	return cancel
}

func sendTrackpadFrame(socket *trackpadSocket, value any) bool {
	payload := encodeFrame(value)
	if payload == nil {
		return false
	}
	if err := socket.Send(payload); err != nil {
		slog.Debug("trackpad frame send failed", "err", err)
		return false
	}
	return true
}

func sendTrackpadError(socket *trackpadSocket, code, message string) bool {
	return sendTrackpadFrame(socket, errorFrame{Type: "error", Code: code, Message: message})
}

func trackpadErrorMessage(detail string) string {
	runes := []rune(detail)
	if len(runes) <= trackpadErrorMessageLimit {
		return detail
	}
	return string(runes[:trackpadErrorMessageLimit]) + "…"
}

type trackpadSocket struct {
	controls  chan trackpad.Control
	conn      *websocket.Conn
	writeMu   sync.Mutex
	closeOnce sync.Once
}

func newTrackpadSocket(conn *websocket.Conn) *trackpadSocket {
	return &trackpadSocket{conn: conn, controls: make(chan trackpad.Control, 16)}
}

// 每个会话独立顺序写入。积压时断开慢连接，不丢弃中间的失权事件。
func (s *trackpadSocket) Notify(event trackpad.Control) {
	select {
	case s.controls <- event:
	default:
		s.Close(int(websocket.StatusTryAgainLater), "control queue full")
	}
}

func (s *trackpadSocket) writeControls(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-s.controls:
			frame := controlFrame{Type: "control", State: event.State}
			if event.TakenOver {
				frame.Reason = "takeover"
			}
			if !sendTrackpadFrame(s, frame) {
				s.Close(int(websocket.StatusTryAgainLater), "control write failed")
				return
			}
		}
	}
}

func (s *trackpadSocket) Send(payload []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), trackpadWriteTimeout)
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageText, payload)
}

func (s *trackpadSocket) Close(code int, reason string) {
	s.closeOnce.Do(func() {
		go func() {
			s.writeMu.Lock()
			defer s.writeMu.Unlock()
			if err := s.conn.Close(websocket.StatusCode(code), reason); err != nil {
				slog.Debug("trackpad close failed", "code", code, "err", err)
			}
		}()
	})
}
