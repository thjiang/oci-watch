package bridge

import (
	"context"
	"testing"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

func TestOctoberOptIn(t *testing.T) {
	stopped := make(chan Snapshot, 1)
	m, closeApp := NewMonitor(func(_ string, data ...any) bool {
		snap := data[0].(Snapshot)
		if snap.Mode == "stopped" {
			stopped <- snap
		}
		return false
	})
	defer closeApp()
	calls := 0
	m.prepare = func(context.Context, string) (watch.Check, attempt, capacity.Progress) {
		check := func(context.Context) capacity.Result {
			return capacity.Result{Outcome: "AVAILABLE", Rows: []capacity.Row{{FD: "FD1", Status: "AVAILABLE"}}}
		}
		launch := func(ctx context.Context, r capacity.Result, notify func(capacity.Progress)) capacity.Progress {
			calls++
			notify(capacity.Progress{Stage: "verifying"})
			return capacity.Progress{Stage: "created"}
		}
		return check, launch, capacity.Progress{Stage: "armed"}
	}
	if m.StartOctober(60, "env", false, false) == nil || m.Snapshot().Mode != "idle" {
		t.Fatal("missing consent")
	}
	if err := m.StartOctober(60, "env", false, true); err != nil {
		t.Fatal(err)
	}
	select {
	case snap := <-stopped:
		if calls != 1 || !snap.Auto || snap.Placement.Stage != "created" || len(snap.Events) != 3 || snap.Events[2].Reason != "created" || snap.Events[1].NextAt != 0 {
			t.Fatal(snap, calls)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no completion")
	}
}

func TestPendingCommandPreventsLaunch(t *testing.T) {
	for _, cmd := range []watch.Command{watch.Pause, watch.Stop} {
		m, shutdown := NewMonitor(func(string, ...any) bool { return false })
		s := &session{commands: make(chan watch.Command, 1)}
		m.prepare = func(context.Context, string) (watch.Check, attempt, capacity.Progress) {
			return func(context.Context) capacity.Result { return capacity.Result{} }, func(context.Context, capacity.Result, func(capacity.Progress)) capacity.Progress {
				t.Fatal("submitted despite pending command")
				return capacity.Progress{}
			}, capacity.Progress{Stage: "armed"}
		}
		_, do := m.autoCheck(t.Context(), s)
		s.commands <- cmd
		if do(t.Context(), capacity.Result{}) != "" {
			t.Fatal("interfered with command")
		}
		shutdown()
	}
}

func TestLaunchPanicRequiresReview(t *testing.T) {
	stopped := make(chan Snapshot, 1)
	m, shutdown := NewMonitor(func(_ string, args ...any) bool {
		s := args[0].(Snapshot)
		if s.Mode == "stopped" {
			stopped <- s
		}
		return true
	})
	defer shutdown()
	calls := 0
	m.prepare = func(context.Context, string) (watch.Check, attempt, capacity.Progress) {
		check := func(context.Context) capacity.Result {
			return capacity.Result{Outcome: "AVAILABLE", Rows: []capacity.Row{{FD: "FD1", Status: "AVAILABLE"}}}
		}
		launch := func(context.Context, capacity.Result, func(capacity.Progress)) capacity.Progress {
			calls++
			panic("sensitive SDK response")
		}
		return check, launch, capacity.Progress{Stage: "armed"}
	}
	if err := m.StartOctober(60, "env", false, true); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-stopped:
		if calls != 1 || s.Placement == nil || s.Placement.Stage != "uncertain" || s.Warning == "" {
			t.Fatal(s, calls)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no stop following panic")
	}
}
