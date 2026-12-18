package bridge

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

func TestDesktopResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	m, next := testMonitor(t)
	ConfigureDesktop(m, path, nil)()
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) {
		return func(context.Context) capacity.Result {
			return capacity.Result{Outcome: "AVAILABLE", RequestID: "secret", Rows: []capacity.Row{{FD: "FD1", Status: "AVAILABLE"}}}
		}, nil
	}
	if err := m.Start(73, "direct", false); err != nil {
		t.Fatal(err)
	}
	next("started")
	next("sample")
	m.shutdown()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "secret") {
		t.Fatal("leaked request")
	}
	n, read := testMonitor(t)
	n.connect = m.connect
	ConfigureDesktop(n, path, nil)()
	s := read("started")
	if s.Auto || s.Interval != 73 || s.Proxy != "direct" {
		t.Fatal(s)
	}
	read("sample")
	for _, cmd := range []string{"pause", "resume", "stop"} {
		if err := n.Command(cmd); err != nil {
			t.Fatal(err)
		}
		read(map[string]string{"pause": "paused", "resume": "resumed", "stop": "stopped"}[cmd])
		data, _ = os.ReadFile(path)
		if strings.Contains(string(data), "monitor") != (cmd == "resume") {
			t.Fatal(string(data))
		}
	}
}

func TestDesktopRecoveryNeverLaunches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	m, shutdown := NewMonitor(func(string, ...any) bool { return false })
	defer shutdown()
	m.path = path
	if err := m.persist(Snapshot{Auto: true, Interval: 60, Proxy: "env"}, true); err != nil {
		t.Fatal(err)
	}
	m.prepare = func(context.Context, string) (watch.Check, attempt, capacity.Progress) {
		return func(context.Context) capacity.Result { panic("unexpected poll") }, func(context.Context, capacity.Result, func(capacity.Progress)) capacity.Progress {
			panic("unexpected launch")
		}, capacity.Progress{Stage: "armed"}
	}
	done := make(chan string, 1)
	ConfigureDesktop(m, path, func(msg string) { done <- msg })()
	select {
	case <-done:
		if s := m.Snapshot(); s.Mode != "stopped" || s.Placement.Stage != "checked" {
			t.Fatal(s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing notification")
	}
}

func TestDesktopInvalidSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"Interval":60,"Proxy":"http://user:pass@localhost:1234","Task":"monitor"}`), 0600); err != nil {
		t.Fatal(err)
	}
	m, _ := testMonitor(t)
	ConfigureDesktop(m, path, nil)()
	if s := m.Snapshot(); s.Warning == "" || s.Mode != "idle" || s.Proxy != "env" {
		t.Fatal(s)
	}
}

func TestDesktopNotifications(t *testing.T) {
	e := watch.Event{Type: "sample", Available: []string{"FD1", "FD2"}}
	if notification(Snapshot{}, e) == "" || notification(Snapshot{Auto: true}, e) != "" {
		t.Fatal("availability")
	}
	e.Available = nil
	if notification(Snapshot{}, e) != "" {
		t.Fatal("repeat")
	}
	s := Snapshot{Placement: &capacity.Progress{Stage: "created", IPv4: "secret"}}
	if msg := notification(s, watch.Event{Type: "stopped"}); msg == "" || strings.Contains(msg, "secret") {
		t.Fatal(msg)
	}
}

func TestStopBeforeEngineAcknowledgement(t *testing.T) {
	m, _ := testMonitor(t)
	m.path = filepath.Join(t.TempDir(), "settings.json")
	m.state.Mode = "running"
	if err := m.persist(m.state, true); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	close(done)
	m.current = &session{commands: make(chan watch.Command, 1), cancel: func() {}, done: done}
	if err := m.Command("stop"); err != nil {
		t.Fatal(err)
	}
	m.shutdown()
	data, err := os.ReadFile(m.path)
	if err != nil || strings.Contains(string(data), "monitor") {
		t.Fatal(err, string(data))
	}
}

func TestWorkerFailureStopsAndAllowsRestart(t *testing.T) {
	m, next := testMonitor(t)
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) {
		return func(context.Context) capacity.Result { panic("private") }, nil
	}
	if err := m.Start(60, "env", false); err != nil {
		t.Fatal(err)
	}
	next("started")
	sample := next("sample")
	if sample.Events[1].Result.Failure.Kind != "INTERNAL" {
		t.Fatal(sample)
	}
	next("stopped")
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) { panic("secret") }
	if err := m.Start(60, "env", false); err != nil {
		t.Fatal(err)
	}
	s := next("stopped")
	if s.Warning == "" || strings.Contains(s.Warning, "secret") {
		t.Fatal(s)
	}
}

func TestRestoreOnceAndNilNotifier(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"Interval":60,"Proxy":"env","Task":"monitor"}`), 0600); err != nil {
		t.Fatal(err)
	}
	m, closeMonitor := NewMonitor(func(string, ...any) bool { return true })
	defer closeMonitor()
	restore := ConfigureDesktop(m, path, nil)
	m.path = filepath.Join(path, "invalid")
	restore()
	s := m.Snapshot()
	restore()
	if s.Warning == "" || s.Revision != m.Snapshot().Revision || s.Mode != "idle" {
		t.Fatal(s)
	}
}
