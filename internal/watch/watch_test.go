package watch

import (
	"context"
	"errors"
	"oci-watch/internal/capacity"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func sample(status string) capacity.Result {
	return capacity.Result{Outcome: status, Rows: []capacity.Row{{FD: "FD1", Status: status}}}
}
func failed(kind string) capacity.Result {
	return capacity.Result{Outcome: "ERROR", Failure: &capacity.Diagnostic{Kind: kind}}
}

func TestTransitions(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		seq := []capacity.Result{sample("AVAILABLE"), failed("THROTTLED"), sample("AVAILABLE"), sample("UNKNOWN"), sample("AVAILABLE"), sample("OUT_OF_HOST_CAPACITY"), sample("AVAILABLE")}
		var alerts, changes []int
		var times []time.Time
		var deadline int64
		err := Run(t.Context(), Options{time.Minute, len(seq)}, nil, func(context.Context) capacity.Result {
			if deadline != 0 && time.Now().UnixMilli() != deadline {
				t.Fatalf("query started at %d, expected %d", time.Now().UnixMilli(), deadline)
			}
			r := seq[0]
			seq = seq[1:]
			time.Sleep(3 * time.Second)
			return r
		}, func(e Event) error {
			if e.Type == "sample" {
				deadline = e.NextAt
				if (e.Next != "") != (deadline != 0) {
					t.Fatal("deadline and nextIn disagree")
				}
				times = append(times, e.Time)
			}
			if e.Changed {
				changes = append(changes, e.Round)
			}
			if len(e.Available) > 0 {
				alerts = append(alerts, e.Round)
			}
			return nil
		})
		if err != nil || !slices.Equal(alerts, []int{1, 7}) || !slices.Equal(changes, []int{4, 5, 6, 7}) {
			t.Fatal(err, alerts, changes)
		}
		if delta := times[2].Sub(times[1]); delta < 123*time.Second || delta >= 147*time.Second {
			t.Fatal(delta)
		}
		if times[3].Sub(times[2]) != 63*time.Second {
			t.Fatal("interval did not reset")
		}
	})
}

func TestPauseAndStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		commands := make(chan Command)
		done := make(chan error, 1)
		var events []string
		calls, active := 0, 0
		go func() {
			done <- Run(t.Context(), Options{Interval: time.Minute}, commands, func(ctx context.Context) capacity.Result {
				calls++
				active++
				<-ctx.Done()
				active--
				return failed("CANCELED")
			}, func(e Event) error { events = append(events, e.Type); return nil })
		}()
		synctest.Wait()
		commands <- Pause
		synctest.Wait()
		time.Sleep(time.Hour)
		if calls != 1 || active != 0 {
			t.Fatal(calls, active)
		}
		commands <- Resume
		synctest.Wait()
		commands <- Stop
		if err := <-done; err != nil || calls != 2 || active != 0 || !slices.Equal(events, []string{"started", "paused", "resumed", "stopped"}) {
			t.Fatal(err, calls, active, events)
		}
	})
}

func TestBoundedFailure(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		count int
	}{{"PERMISSION", 1}, {"AUTHENTICATION", 1}, {"NETWORK", 5}, {"TIMEOUT", 5}, {"THROTTLED", 5}} {
		t.Run(tc.kind, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				err := Run(t.Context(), Options{Interval: time.Minute}, nil, func(context.Context) capacity.Result { calls++; return failed(tc.kind) }, func(Event) error { return nil })
				if !errors.Is(err, ErrFailed) || calls != tc.count {
					t.Fatal(err, calls)
				}
			})
		})
	}
}
func TestFaultDomainChanges(t *testing.T) {
	var h history
	a := sample("AVAILABLE")
	a.Rows = append(a.Rows, capacity.Row{FD: "FD2", Status: "OUT_OF_HOST_CAPACITY"})
	e := Event{Result: &a}
	h.observe(&e)
	slices.Reverse(a.Rows)
	e = Event{Result: &a}
	h.observe(&e)
	if e.Changed || len(e.Available) != 0 {
		t.Fatal(e)
	}
	a.Rows[0].Status = "AVAILABLE"
	e = Event{Result: &a}
	h.observe(&e)
	if !e.Changed || !slices.Equal(e.Available, []string{"FD2"}) {
		t.Fatal(e)
	}
}

func TestAvailableAction(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		zero := int64(0)
		empty := sample("AVAILABLE")
		empty.Rows[0].Count = &zero
		seq := []capacity.Result{sample("UNKNOWN"), sample("OUT_OF_HOST_CAPACITY"), failed("NETWORK"), empty, sample("AVAILABLE"), sample("AVAILABLE")}
		attempts := 0
		var reason string
		err := RunWithAction(t.Context(), Options{Interval: time.Minute, Count: len(seq)}, nil,
			func(context.Context) capacity.Result { r := seq[0]; seq = seq[1:]; return r },
			func(e Event) error {
				if e.Type == "stopped" {
					reason = e.Reason
				}
				return nil
			},
			func(context.Context, capacity.Result) string {
				attempts++
				if attempts == 1 {
					return ""
				}
				return "created"
			})
		if err != nil || len(seq) != 0 || attempts != 2 || reason != "created" {
			t.Fatal(err, len(seq), attempts, reason)
		}
	})
}
