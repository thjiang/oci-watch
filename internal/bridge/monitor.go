package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/ociconfig"
	"oci-watch/internal/watch"
)

const MonitorEvent = "oci-watch:monitor"
const interval = time.Minute

type Snapshot struct {
	Warning   string             `json:"warning,omitempty"`
	Auto      bool               `json:"auto"`
	Placement *capacity.Progress `json:"placement,omitempty"`
	Revision  int                `json:"revision"`
	Mode      string             `json:"mode"`
	Proxy     string             `json:"proxy"`
	Archive   bool               `json:"archive"`
	Interval  int                `json:"interval"`
	Events    []watch.Event      `json:"events"`
}

type session struct {
	review   bool
	auto     bool
	seconds  int
	proxy    string
	archive  bool
	commands chan watch.Command
	cancel   context.CancelFunc
	done     chan struct{}
}

type Monitor struct {
	path    string
	notify  func(string)
	mu      sync.Mutex
	state   Snapshot
	current *session
	closed  bool
	emit    func(string, ...any) bool
	dir     string
	prepare prepareFunc
	connect func(string) (watch.Check, *capacity.Diagnostic)
}

func NewMonitor(emit func(string, ...any) bool) (*Monitor, func()) {
	m := &Monitor{
		dir:     historyDir(),
		state:   Snapshot{Mode: "idle", Proxy: "env", Interval: int(interval / time.Second), Events: []watch.Event{}},
		emit:    emit,
		connect: connectOCI, prepare: prepare,
	}
	return m, m.shutdown
}

func connectOCI(proxy string) (watch.Check, *capacity.Diagnostic) {
	t := ociconfig.Tokyo()
	client, _, failure := ociconfig.Connect(t)
	if failure != nil {
		return nil, failure
	}
	if client.SetProxy(proxy) != nil {
		return nil, &capacity.Diagnostic{Kind: "CONFIG", Message: "无法设置代理，未发出查询"}
	}
	return func(ctx context.Context) capacity.Result { return client.TracedCheck(ctx, t, proxy) }, nil
}

func (m *Monitor) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

func (m *Monitor) Start(seconds int, proxy string, archive bool) error {
	return m.start(seconds, proxy, archive, false, false)
}

func (m *Monitor) start(seconds int, proxy string, archive, auto, review bool) error {
	if seconds < 1 || seconds > 86400 {
		return errors.New("间隔必须为 1 至 86400 秒")
	}
	if capacity.ValidateProxy(proxy) != nil {
		return errors.New("代理地址无效，请填写不含账号密码的完整地址和端口")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.current != nil {
		return errors.New("无法重复启动")
	}
	next := Snapshot{Auto: auto, Mode: "starting", Interval: seconds, Proxy: proxy, Archive: archive, Revision: m.state.Revision + 1, Events: []watch.Event{}}
	if m.persist(next, true) != nil {
		return errors.New("无法保存设置，请检查配置目录权限")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{review: review, auto: auto, seconds: seconds, proxy: proxy, archive: archive, commands: make(chan watch.Command, 1), cancel: cancel, done: make(chan struct{})}
	m.current = s
	m.state = next
	go m.run(ctx, s)
	return nil
}

func (m *Monitor) Command(action string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("窗口正在关闭")
	}
	s := m.current
	if s == nil {
		return errors.New("任务已结束")
	}
	if action == "stop" && (m.state.Mode == "creating" || m.state.Mode == "starting") {
		s.cancel()
		if m.state.Mode == "starting" {
			m.saveIntent(false)
		}
		return nil
	}
	cmd := watch.Command(action)
	if !(cmd == watch.Stop || cmd == watch.Pause && m.state.Mode == "running" || cmd == watch.Resume && m.state.Mode == "paused") {
		return errors.New("当前状态不支持此操作")
	}
	select {
	case s.commands <- cmd:
		m.saveIntent(cmd == watch.Resume)
		return nil
	default:
		return errors.New("上一条指令处理中")
	}
}

func (m *Monitor) run(ctx context.Context, s *session) {
	defer close(s.done)
	defer s.cancel()
	defer func() {
		if recover() == nil {
			return
		}
		m.mu.Lock()
		if m.current != s || m.closed {
			m.mu.Unlock()
			return
		}
		m.state.Warning = "任务异常中断，请检查配置后重新启动"
		if s.auto {
			m.state.Placement = &capacity.Progress{Stage: "uncertain", Message: "任务异常中断，请在 OCI 控制台核对实例和提交状态，切勿重复创建"}
			m.state.Warning = "自动创建已停止，需人工核对"
		}
		m.mu.Unlock()
		m.publish(watch.Event{Type: "stopped", Reason: "internal", Time: time.Now().UTC()})
	}()
	var check watch.Check
	var action func(context.Context, capacity.Result) string
	var failure *capacity.Diagnostic
	if s.auto {
		check, action = m.autoCheck(ctx, s)
		if check == nil {
			return
		}
	} else {
		check, failure = m.connect(s.proxy)
	}
	if failure != nil {
		m.publish(redact(watch.Event{Time: time.Now().UTC(), Type: "stopped", Reason: "config", Result: &capacity.Result{Outcome: "ERROR", Failure: failure}}))
		return
	}
	var file *os.File
	archiveError := func(round int) {
		m.publish(watch.Event{Type: "stopped", Reason: "archive", Time: time.Now().UTC(), Round: round})
	}
	if s.archive {
		var err error
		file, err = m.createArchive()
		if err != nil {
			archiveError(0)
			return
		}
		defer func() {
			if file != nil {
				file.Close()
			}
		}()
	}
	emit := func(e watch.Event) error {
		e = redact(e)
		if file != nil {
			err := json.NewEncoder(file).Encode(e)
			if err == nil && (e.Type == "stopped" || e.Type == "sample") {
				err = file.Sync()
			}
			if e.Type == "stopped" {
				closeErr := file.Close()
				file = nil
				if err == nil {
					err = closeErr
				}
			}
			if err != nil {
				archiveError(e.Round)
				return err
			}
		}
		return m.publish(e)
	}
	_ = watch.RunWithAction(ctx, watch.Options{Interval: time.Duration(s.seconds) * time.Second}, s.commands, check, emit, action)
}

func redact(e watch.Event) watch.Event {
	if e.Result != nil {
		r := *e.Result
		r.Domains = nil
		r.Domain = ""
		r.RequestID = ""
		if r.Failure != nil {
			d := *r.Failure
			d.RequestID = ""
			if d.Kind != "CONFIG" {
				d.Message = ""
			}
			r.Failure = &d
		}
		e.Result = &r
	}
	return e
}

func (m *Monitor) publish(e watch.Event) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return context.Canceled
	}
	switch e.Type {
	case "sample":
		if m.state.Mode == "creating" && e.Next != "" {
			m.state.Mode = "running"
		}
	case "started", "resumed":
		m.state.Mode = "running"
	case "paused":
		m.state.Mode = "paused"
	case "stopped":
		m.state.Mode = "stopped"
		m.current = nil
	}
	if e.Type == "stopped" {
		m.saveIntent(false)
	}
	m.state.Revision++
	// Published snapshots may still be encoding in Wails. Never mutate their slices.
	events := m.state.Events
	m.state.Events = append(slices.Clone(events[max(0, len(events)-99):]), e)
	snap := m.state
	m.mu.Unlock()
	m.emit(MonitorEvent, snap)
	if m.notify != nil {
		if msg := notification(snap, e); msg != "" {
			m.notify(msg)
		}
	}
	return nil
}

func (m *Monitor) shutdown() {
	m.mu.Lock()
	m.closed = true
	s := m.current
	m.mu.Unlock()
	if s != nil {
		s.cancel()
		<-s.done
	}
}
