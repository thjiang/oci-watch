package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/ociconfig"
	"oci-watch/internal/watch"
)

type attempt func(context.Context, capacity.Result, func(capacity.Progress)) capacity.Progress
type prepareFunc func(context.Context, string) (watch.Check, attempt, capacity.Progress)

func prepare(ctx context.Context, proxy string) (watch.Check, attempt, capacity.Progress) {
	blocked := func(msg string) (watch.Check, attempt, capacity.Progress) {
		return nil, nil, capacity.Progress{Stage: "blocked", Message: msg}
	}
	f, err := os.Open("config/october_authorized_keys.pub")
	if err != nil {
		return blocked("请检查 config/october_authorized_keys.pub")
	}
	keys, ok := ociconfig.AuthorizedKeys(f)
	f.Close()
	if !ok {
		return blocked("需要一把或多把不重复的 Ed25519 公钥")
	}
	t := ociconfig.Tokyo()
	client, provider, failure := ociconfig.Connect(t)
	if failure != nil {
		return blocked(failure.Message)
	}
	if client.SetProxy(proxy) != nil {
		return blocked("无法设置代理")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return blocked("无法确定本地配置目录")
	}
	placement, progress := capacity.PrepareOctober(ctx, client, provider, t, proxy, os.Getenv("OCI_WATCH_SUBNET_ID"), filepath.Join(dir, "oci-watch"), keys)
	if placement == nil {
		return nil, nil, progress
	}
	return func(ctx context.Context) capacity.Result { return client.TracedCheck(ctx, t, proxy) }, placement.Attempt, progress
}

// StartOctober is a separate opt-in path. Start and the CLI always stay read-only.
func (m *Monitor) StartOctober(seconds int, proxy string, archive, acceptCosts bool) error {
	if !acceptCosts {
		return errors.New("未确认费用和自动创建授权")
	}
	return m.start(seconds, proxy, archive, true, false)
}

func (m *Monitor) progress(p capacity.Progress) {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.state.Placement = &p
	m.state.Revision++
	snap := m.state
	m.mu.Unlock()
	m.emit(MonitorEvent, snap)
}

func (m *Monitor) autoCheck(ctx context.Context, s *session) (watch.Check, func(context.Context, capacity.Result) string) {
	preflight, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	check, launch, p := m.prepare(preflight, s.proxy)
	if s.review && p.Stage == "armed" {
		p = capacity.Progress{Stage: "checked", Message: "未发现同名实例或本机提交记录。继续自动创建需重新授权。"}
	}
	m.progress(p)
	if s.review || check == nil || launch == nil || p.Stage != "armed" || ctx.Err() != nil {
		m.publish(watch.Event{Type: "stopped", Reason: "preflight", Time: time.Now().UTC()})
		return nil, nil
	}
	return check, func(ctx context.Context, r capacity.Result) string {
		m.mu.Lock()
		// A command accepted before this transition wins over the launch.
		if m.closed || ctx.Err() != nil || len(s.commands) > 0 {
			m.mu.Unlock()
			return ""
		}
		m.state.Mode = "creating"
		m.mu.Unlock()
		m.progress(capacity.Progress{Stage: "creating", Message: "检测到可用容量，正在复查同名实例并提交 October"})
		result := launch(ctx, r, m.progress)
		m.progress(result)
		if result.Stage == "waiting" {
			return ""
		}
		return result.Stage
	}
}
