package bridge

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

// Only preferences and restart intent cross the process boundary.
type preferences struct {
	Interval int
	Proxy    string
	Archive  bool
	Task     string
}

func ConfigureDesktop(m *Monitor, path string, notify func(string)) func() {
	m.path, m.notify = path, notify
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) && path != "" {
		return func() {}
	}
	var p preferences
	if err != nil || json.Unmarshal(data, &p) != nil || p.Interval < 1 || p.Interval > 86400 || capacity.ValidateProxy(p.Proxy) != nil ||
		(p.Task != "" && p.Task != "monitor" && p.Task != "review") {
		m.state.Warning = "无法读取设置，已使用默认值，未恢复任务"
		return func() {}
	}
	m.state.Interval, m.state.Proxy, m.state.Archive = p.Interval, p.Proxy, p.Archive
	return sync.OnceFunc(func() {
		if p.Task != "" {
			review := p.Task == "review"
			if err := m.start(p.Interval, p.Proxy, p.Archive, review, review); err != nil {
				m.mu.Lock()
				if m.closed || m.current != nil {
					m.mu.Unlock()
					return
				}
				m.state.Warning = "未能恢复上次任务，请检查设置及配置目录权限"
				m.state.Revision++
				snap := m.state
				m.mu.Unlock()
				m.emit(MonitorEvent, snap)
				if notify != nil {
					notify(snap.Warning)
				}
			}
		}
	})
}

func (m *Monitor) persist(s Snapshot, active bool) error {
	if m.path == "" {
		return nil
	}
	p := preferences{Interval: s.Interval, Proxy: s.Proxy, Archive: s.Archive}
	if active {
		p.Task = "monitor"
		if s.Auto {
			p.Task = "review"
		}
	}
	dir := filepath.Dir(m.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), m.path)
}

func notification(s Snapshot, e watch.Event) string {
	if e.Type == "sample" && !s.Auto && len(e.Available) > 0 {
		return "东京 A1 出现可用容量"
	}
	if e.Type != "stopped" {
		return ""
	}
	if s.Placement != nil {
		switch s.Placement.Stage {
		case "created":
			return "October 已创建并通过核验"
		case "exists":
			return "已发现 October，未重复创建"
		case "review", "uncertain", "verifying":
			return "请在 OCI 控制台核对 October 创建结果"
		case "blocked", "rejected":
			return "October 创建受阻，请打开窗口查看原因"
		case "checked":
			return "October 恢复检查完成，创建需重新授权"
		}
	}
	if e.Reason != "user" && e.Reason != "canceled" {
		return "监控已停止，请打开窗口查看原因"
	}
	return ""
}

// Called with m.mu held, before acknowledging a command to the window.
func (m *Monitor) saveIntent(active bool) {
	if m.persist(m.state, active) != nil {
		m.state.Warning = "设置写入失败，下次启动可能恢复旧任务"
	}
}
