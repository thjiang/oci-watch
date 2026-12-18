package bridge

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

func testMonitor(t *testing.T) (*Monitor, func(string) Snapshot) {
	t.Helper()
	updates := make(chan Snapshot, 16)
	m, shutdown := NewMonitor(func(name string, data ...any) bool {
		if name != MonitorEvent {
			t.Errorf("event %s", name)
		}
		updates <- data[0].(Snapshot)
		return false
	})
	t.Cleanup(shutdown)
	return m, func(want string) Snapshot {
		t.Helper()
		select {
		case state := <-updates:
			if got := state.Events[len(state.Events)-1].Type; got != want {
				t.Fatalf("got %s want %s", got, want)
			}
			return state
		case <-time.After(3 * time.Second):
			t.Fatal("timeout waiting for " + want)
			return Snapshot{}
		}
	}
}

func TestMonitorLifecycle(t *testing.T) {
	m, next := testMonitor(t)
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) {
		return func(context.Context) capacity.Result {
			return capacity.Result{Outcome: "AVAILABLE", Domain: "private", RequestID: "private", Rows: []capacity.Row{{FD: "FD1", Status: "AVAILABLE"}}}
		}, nil
	}
	command := func(action string) {
		t.Helper()
		if err := m.Command(action); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.Start(60, "env", false); err != nil {
		t.Fatal(err)
	}
	next("started")
	if m.Start(60, "env", false) == nil {
		t.Fatal("duplicate")
	}
	s := next("sample")
	data, _ := json.Marshal(s)
	if strings.Contains(string(data), "private") || len(s.Events[1].Available) != 1 {
		t.Fatal(string(data))
	}
	command("pause")
	if next("paused").Mode != "paused" {
		t.Fatal("pause")
	}
	command("resume")
	next("resumed")
	command("stop")
	if next("stopped").Mode != "stopped" {
		t.Fatal("stop")
	}
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) { return nil, &capacity.Diagnostic{Kind: "CONFIG"} }
	if err := m.Start(60, "env", false); err != nil {
		t.Fatal(err)
	}
	failed := next("stopped")
	if len(failed.Events) != 1 || failed.Events[0].Reason != "config" || failed.Revision <= s.Revision {
		t.Fatal(failed)
	}
}

func TestCloseJoinsCheck(t *testing.T) {
	m, next := testMonitor(t)
	started, done := make(chan struct{}), make(chan struct{})
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) {
		return func(ctx context.Context) capacity.Result {
			close(started)
			<-ctx.Done()
			close(done)
			return capacity.Result{}
		}, nil
	}
	if err := m.Start(60, "env", false); err != nil {
		t.Fatal(err)
	}
	next("started")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("not started")
	}
	m.shutdown()
	select {
	case <-done:
	default:
		t.Fatal("check still running")
	}
	if m.Start(60, "env", false) == nil {
		t.Fatal("restarted after shutdown")
	}
}

func TestArchiveAndOptions(t *testing.T) {
	m, next := testMonitor(t)
	m.dir = t.TempDir()
	const proxy = "http://127.0.0.1:7897"
	m.connect = func(raw string) (watch.Check, *capacity.Diagnostic) {
		if raw != proxy {
			t.Errorf("got %s", raw)
		}
		return func(context.Context) capacity.Result {
			return capacity.Result{Domain: "secret", RequestID: "secret", Outcome: "OUT_OF_HOST_CAPACITY"}
		}, nil
	}
	if m.Start(0, proxy, true) == nil || m.Start(86401, proxy, true) == nil || m.Start(60, "http://user:pass@localhost:7897", true) == nil {
		t.Fatal("invalid settings")
	}
	if err := m.Start(90, proxy, true); err != nil {
		t.Fatal(err)
	}
	next("started")
	s := next("sample")
	if s.Interval != 90 || s.Events[1].Next != "1m30s" || s.Events[1].NextAt == 0 {
		t.Fatal(s)
	}
	if err := m.Command("stop"); err != nil {
		t.Fatal(err)
	}
	next("stopped")
	files, err := m.Archives()
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	page, err := m.History(files[0], false)
	if err != nil || page.Total != 1 || len(page.Samples) != 1 || page.Samples[0].Result.RequestID != "" || page.Samples[0].Result.Domain != "" {
		t.Fatal(page, err)
	}
	page, err = m.History(files[0], true)
	if err != nil || page.Total != 1 || len(page.Samples) != 0 {
		t.Fatal(page, err)
	}
	if _, err := m.History("../"+files[0], false); err == nil {
		t.Fatal("accepted traversal")
	}
}

func TestTraceArchiveRedaction(t *testing.T) {
	m, next := testMonitor(t)
	m.dir = t.TempDir()
	m.connect = func(string) (watch.Check, *capacity.Diagnostic) {
		return func(context.Context) capacity.Result {
			return capacity.Result{Outcome: "ERROR", RequestID: "private", Failure: &capacity.Diagnostic{Kind: "TIMEOUT", Message: "private", RequestID: "private"}, Trace: &capacity.QueryTrace{DurationMS: 12345, Requests: []capacity.RequestTrace{{Stage: "TLS 握手", Attempt: 2}}}}
		}, nil
	}
	if err := m.Start(60, "http://private:8080", true); err != nil {
		t.Fatal(err)
	}
	next("started")
	next("sample")
	if err := m.Command("stop"); err != nil {
		t.Fatal(err)
	}
	next("stopped")
	names, err := m.Archives()
	if err != nil || len(names) != 1 {
		t.Fatal(names, err)
	}
	page, err := m.History(names[0], false)
	if err != nil || page.Total != 1 {
		t.Fatal(page, err)
	}
	data, err := json.Marshal(page)
	if err != nil || strings.Contains(string(data), "private") || !strings.Contains(string(data), "TLS 握手") || !strings.Contains(string(data), "12345") {
		t.Fatal(string(data), err)
	}
}
