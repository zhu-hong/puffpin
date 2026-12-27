// Package trackpad 管理触摸板的权限状态、单控制器会话和输入注入。
package trackpad

import (
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"

	domaintrackpad "local/puffpin/internal/domain/trackpad"
)

var (
	// ErrNotRunning 表示控制服务未启动，通常因为缺少辅助功能权限。
	ErrNotRunning = errors.New("trackpad control service is not running")
	// ErrSuperseded 表示当前连接已经被新的控制器接管。
	ErrSuperseded = errors.New("trackpad controller was superseded")
	// ErrInvalidCommand 表示命令没有通过字段校验，不是输入注入失败。
	ErrInvalidCommand = errors.New("invalid trackpad command")
)

// InvalidCommandError 携带字段校验的具体原因；errors.Is(err, ErrInvalidCommand) 仍为真。
type InvalidCommandError struct {
	Reason string
}

func (e *InvalidCommandError) Error() string { return e.Reason }

func (e *InvalidCommandError) Unwrap() error { return ErrInvalidCommand }

// 关闭码使用 WebSocket 标准范围和私有应用范围。
const (
	CloseGoingAway  = 1001
	ClosePermission = 4004
)

// Input 是平台提供的输入注入和权限能力。
type Input interface {
	Supported() bool
	Trusted() bool
	OpenAccessibilitySettings() error
	AllDisplaysAsleep() (bool, error)
	DeclareUserActivity() error
	MoveRelative(dx, dy int) error
	Scroll(dx, dy int) error
	Zoom(dy int) error
	Click(button string) error
	MouseDown(button string) error
	MouseUp(button string) error
	TypeText(chunks [][]uint16) error
	KeyTap(key string) error
}

type ControlState string

const (
	Available ControlState = "available"
	Occupied  ControlState = "occupied"
	Granted   ControlState = "granted"
)

type Control struct {
	State     ControlState
	TakenOver bool
}

// Notify 在仲裁锁内按序调用，只能入队，不能等待网络。
type Conn interface {
	Notify(Control)
	Close(code int, reason string)
}

// Status 是权限和运行状态，不包含任何窗口里的临时输入状态。
type Status struct {
	Supported bool
	Trusted   bool
	Running   bool
}

// Ack 是文字和按键注入成功后返回给传输层的确认信息；
// Awake 表示这次输入只用于唤醒显示器，没有实际注入。
type Ack struct {
	TextChars int
	Key       string
	Awake     bool
}

// Service 允许多个在线会话，只有控制者可以注入输入。
type Service struct {
	// mu 只保护 status：查询权限、状态时
	// 不会等一次点击的 hold 或整段文字注入。inputMu 串行化所有输入注入
	// 以及位移累积、按下按键、显示器睡眠门这些输入状态。
	mu           sync.Mutex
	inputMu      sync.Mutex
	input        Input
	status       Status
	sessions     map[uint64]Conn
	controllerID uint64

	nextSession  uint64
	moveX        float64
	moveY        float64
	scrollX      float64
	scrollY      float64
	zoomY        float64
	pressed      map[domaintrackpad.Button]bool
	displaySleep *displaySleepGate
}

// New 创建服务，但不检查权限。启动时需显式调用一次 Refresh。
func New(input Input) *Service {
	return &Service{
		input:        input,
		sessions:     make(map[uint64]Conn),
		status:       Status{Supported: input.Supported()},
		pressed:      make(map[domaintrackpad.Button]bool),
		displaySleep: newDisplaySleepGate(input),
	}
}

// Refresh 由启动流程或用户显式检查权限时调用。
func (s *Service) Refresh() (Status, error) {
	return s.refresh(true)
}

// Recheck 只检查已运行的服务，避免退出时在途的心跳重新启动服务。
func (s *Service) Recheck() (Status, error) {
	return s.refresh(false)
}

func (s *Service) refresh(allowStart bool) (Status, error) {
	s.inputMu.Lock()
	if !allowStart {
		if status := s.Status(); !status.Running {
			s.inputMu.Unlock()
			return status, nil
		}
	}
	supported := s.input.Supported()
	trusted := supported && s.input.Trusted()

	s.mu.Lock()
	s.status.Supported = supported
	s.status.Trusted = trusted

	var releaseErr error
	var previous map[uint64]Conn
	if trusted && !s.status.Running {
		s.status.Running = true
		s.resetMotionLocked()
	}
	if !trusted && s.status.Running {
		s.status.Running = false
		previous = s.detachLocked()
		releaseErr = s.releaseAllLocked()
		s.resetMotionLocked()
	}
	status := s.status
	s.mu.Unlock()
	s.inputMu.Unlock()

	for _, conn := range previous {
		conn.Close(ClosePermission, "permission required")
	}
	return status, releaseErr
}

// Status 返回最近一次检查后的状态，不重新读取系统权限。
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Supported 表示当前平台是否有触摸板实现。
func (s *Service) Supported() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status.Supported
}

func (s *Service) detachLocked() map[uint64]Conn {
	previous := s.sessions
	s.sessions = make(map[uint64]Conn)
	s.controllerID = 0
	return previous
}

// Join 只注册观察者，是否申请由客户端根据页面可见性决定。
func (s *Service) Join(conn Conn) (uint64, error) {
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	if !s.Status().Running {
		return 0, ErrNotRunning
	}
	s.nextSession++
	s.sessions[s.nextSession] = conn
	state := Available
	if s.controllerID != 0 {
		state = Occupied
	}
	conn.Notify(Control{State: state})
	return s.nextSession, nil
}

func (s *Service) Acquire(id uint64) error  { return s.claim(id, false) }
func (s *Service) Takeover(id uint64) error { return s.claim(id, true) }

func (s *Service) claim(id uint64, takeover bool) error {
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	conn, ok := s.sessions[id]
	if !ok {
		return ErrSuperseded
	}
	old := s.controllerID
	if old == id {
		conn.Notify(Control{State: Granted})
		return nil
	}
	if old != 0 && !takeover {
		conn.Notify(Control{State: Occupied})
		return nil
	}
	if err := s.releaseAllLocked(); err != nil {
		return err
	}
	s.resetMotionLocked()
	s.controllerID = id
	if old != 0 {
		s.sessions[old].Notify(Control{State: Occupied, TakenOver: true})
	} else {
		for other, observer := range s.sessions {
			if other != id {
				observer.Notify(Control{State: Occupied})
			}
		}
	}
	conn.Notify(Control{State: Granted})
	return nil
}

func (s *Service) Leave(id uint64) error {
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	delete(s.sessions, id)
	if s.controllerID == 0 || s.controllerID != id {
		return nil
	}
	s.controllerID = 0
	err := s.releaseAllLocked()
	s.resetMotionLocked()
	for _, observer := range s.sessions {
		observer.Notify(Control{State: Available})
	}
	return err
}

// Handle 校验并执行一条命令；字段校验失败返回 ErrInvalidCommand。
func (s *Service) Handle(id uint64, command domaintrackpad.Command) (Ack, error) {
	if err := domaintrackpad.Validate(command); err != nil {
		return Ack{}, &InvalidCommandError{Reason: err.Error()}
	}

	// inputMu 串行化所有输入注入；s.mu 只有会话检查这一小段，会 sleep 的
	// 注入调用不在 s.mu 里，Status 和权限查询不会被它挡住。
	s.inputMu.Lock()
	defer s.inputMu.Unlock()

	if id == 0 || s.controllerID != id {
		return Ack{}, ErrSuperseded
	}

	if s.displaySleep.shouldSuppressInput() {
		s.resetMotionLocked()
		return Ack{Awake: true}, nil
	}

	switch command.Type {
	case domaintrackpad.CommandMove:
		s.moveX += command.DX
		s.moveY += command.DY
		return Ack{}, s.flushMoveLocked()
	case domaintrackpad.CommandScroll:
		s.scrollX += command.DX
		s.scrollY += command.DY
		return Ack{}, s.flushScrollLocked()
	case domaintrackpad.CommandZoom:
		s.zoomY += command.DY
		return Ack{}, s.flushZoomLocked()
	case domaintrackpad.CommandClick:
		return Ack{}, s.input.Click(string(command.Button))
	case domaintrackpad.CommandDown:
		if s.pressed[command.Button] {
			return Ack{}, nil
		}
		if err := s.input.MouseDown(string(command.Button)); err != nil {
			return Ack{}, err
		}
		s.pressed[command.Button] = true
		return Ack{}, nil
	case domaintrackpad.CommandUp:
		if !s.pressed[command.Button] {
			return Ack{}, nil
		}
		delete(s.pressed, command.Button)
		return Ack{}, s.input.MouseUp(string(command.Button))
	case domaintrackpad.CommandText:
		chunks := domaintrackpad.SplitText(command.Text, domaintrackpad.MaxTextChunkUTF16)
		if err := s.input.TypeText(chunks); err != nil {
			return Ack{}, err
		}
		return Ack{TextChars: utf8.RuneCountInString(command.Text)}, nil
	case domaintrackpad.CommandKey:
		if err := s.input.KeyTap(command.Key); err != nil {
			return Ack{}, err
		}
		return Ack{Key: command.Key}, nil
	default:
		return Ack{}, fmt.Errorf("不支持的命令类型 %q", command.Type)
	}
}

// Close 停止服务并释放当前控制器按住的鼠标键。
func (s *Service) Close() error {
	s.inputMu.Lock()
	defer s.inputMu.Unlock()
	s.mu.Lock()
	s.status.Running = false
	previous := s.detachLocked()
	err := s.releaseAllLocked()
	s.resetMotionLocked()
	s.mu.Unlock()

	for _, conn := range previous {
		conn.Close(CloseGoingAway, "going away")
	}
	return err
}

func (s *Service) flushMoveLocked() error {
	dx, dy := int(s.moveX), int(s.moveY)
	if dx == 0 && dy == 0 {
		return nil
	}
	s.moveX -= float64(dx)
	s.moveY -= float64(dy)
	return s.input.MoveRelative(dx, dy)
}

func (s *Service) flushScrollLocked() error {
	dx, dy := int(s.scrollX), int(s.scrollY)
	if dx == 0 && dy == 0 {
		return nil
	}
	s.scrollX -= float64(dx)
	s.scrollY -= float64(dy)
	return s.input.Scroll(dx, dy)
}

func (s *Service) flushZoomLocked() error {
	dy := int(s.zoomY)
	if dy == 0 {
		return nil
	}
	s.zoomY -= float64(dy)
	return s.input.Zoom(dy)
}

func (s *Service) releaseAllLocked() error {
	var errs []error
	for _, button := range []domaintrackpad.Button{
		domaintrackpad.ButtonLeft,
		domaintrackpad.ButtonRight,
		domaintrackpad.ButtonMiddle,
	} {
		if !s.pressed[button] {
			continue
		}
		if err := s.input.MouseUp(string(button)); err != nil {
			errs = append(errs, fmt.Errorf("释放鼠标键 %s：%w", button, err))
			// 注入失败时物理按键可能还按着：保留记录，后续 Leave/Close 还能再试。
			continue
		}
		delete(s.pressed, button)
	}
	return errors.Join(errs...)
}

func (s *Service) resetMotionLocked() {
	s.moveX = 0
	s.moveY = 0
	s.scrollX = 0
	s.scrollY = 0
	s.zoomY = 0
}
