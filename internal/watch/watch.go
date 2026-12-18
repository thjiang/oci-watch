// Package watch schedules one capacity query at a time. Only Run owns the state.
package watch

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"slices"
	"time"

	"oci-watch/internal/capacity"
)

type Command string

const (
	Pause  Command = "pause"
	Resume Command = "resume"
	Stop   Command = "stop"
)

type Options struct {
	Interval time.Duration
	Count    int // zero keeps monitoring until stopped
}

func (o Options) Valid() bool {
	return o.Interval >= time.Second && o.Interval <= 24*time.Hour && o.Count >= 0
}

type Event struct {
	Time      time.Time        `json:"time"`
	Type      string           `json:"type"`
	Round     int              `json:"round"`
	Result    *capacity.Result `json:"result,omitempty"`
	Changed   bool             `json:"changed"`
	Available []string         `json:"newlyAvailable,omitempty"`
	NextAt    int64            `json:"nextAt,omitempty"`
	Next      string           `json:"nextIn,omitempty"`
	Reason    string           `json:"reason,omitempty"`
}

type Check func(context.Context) capacity.Result
type Emit func(Event) error

var ErrFailed = errors.New("monitor failed")

// Unknown or failed observations cannot establish that a previous alert has cleared.
type history struct {
	last    map[string]string
	outcome string
	alerted map[string]bool
}

func (h *history) observe(e *Event) {
	r := e.Result
	if r.Failure != nil || r.Outcome == "ERROR" {
		return
	}
	if h.alerted == nil {
		h.alerted = map[string]bool{}
	}
	statuses := map[string]string{}
	for _, row := range r.Rows {
		statuses[row.FD] = row.Status
		switch row.Status {
		case "AVAILABLE":
			if !h.alerted[row.FD] {
				e.Available = append(e.Available, row.FD)
			}
			h.alerted[row.FD] = true
		case "OUT_OF_HOST_CAPACITY", "HARDWARE_NOT_SUPPORTED":
			delete(h.alerted, row.FD)
		}
	}
	slices.Sort(e.Available)
	e.Changed = h.last != nil && (h.outcome != r.Outcome || !maps.Equal(h.last, statuses))
	h.last, h.outcome = statuses, r.Outcome
}

func transient(d *capacity.Diagnostic) bool {
	return d != nil && (d.Kind == "NETWORK" || d.Kind == "TIMEOUT" || d.Kind == "THROTTLED" || d.HTTP >= 500 && d.HTTP < 600)
}

func backoff(interval time.Duration, failures int) time.Duration {
	if failures == 0 {
		return interval
	}
	delay := interval
	for i := 0; i < failures; i++ {
		delay = min(delay*2, max(interval, 15*time.Minute))
	}
	return delay + rand.N(delay/5)
}

// Run delivers events synchronously. A paused query is cancelled and joined before resuming.
func Run(ctx context.Context, opt Options, commands <-chan Command, check Check, emit Emit) error {
	return RunWithAction(ctx, opt, commands, check, emit, nil)
}

// RunWithAction optionally attempts one placement after a successful capacity report.
// A nonempty reason ends monitoring. A lost capacity race starts a fresh wait.
func RunWithAction(ctx context.Context, opt Options, commands <-chan Command, check Check, emit Emit, action func(context.Context, capacity.Result) string) error {
	if !opt.Valid() {
		return errors.New("invalid watch options")
	}
	var h history
	rounds, failures := 0, 0
	send := func(e Event) error { e.Time = time.Now().UTC(); e.Round = rounds; return emit(e) }
	if err := send(Event{Type: "started"}); err != nil {
		return err
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	var due <-chan time.Time = timer.C
	var result chan capacity.Result
	var cancel context.CancelFunc
	join := func() {
		if result != nil {
			cancel()
			<-result
			result = nil
		}
	}
	defer join()
	finish := func(reason string, err error) error {
		join()
		if writeErr := send(Event{Type: "stopped", Reason: reason}); writeErr != nil {
			return writeErr
		}
		return err
	}
	paused := false
	var next time.Time
	for {
		select {
		case <-ctx.Done():
			return finish("canceled", nil)
		case cmd, ok := <-commands:
			if !ok {
				commands = nil
				continue
			}
			switch cmd {
			case Stop:
				return finish("user", nil)
			case Pause:
				if paused {
					continue
				}
				paused = true
				timer.Stop()
				due = nil
				join()
				if err := send(Event{Type: "paused"}); err != nil {
					return err
				}
			case Resume:
				if !paused {
					continue
				}
				paused = false
				// Preserve the next permitted poll time, including any throttling backoff.
				wait := max(time.Until(next), 0)
				timer.Reset(wait)
				due = timer.C
				if err := send(Event{Type: "resumed", NextAt: time.Now().Add(wait).UnixMilli(), Next: wait.Round(time.Millisecond).String()}); err != nil {
					return err
				}
			}
		case <-due:
			if ctx.Err() != nil {
				return finish("canceled", nil)
			}
			due = nil
			call, stop := context.WithTimeout(ctx, 45*time.Second)
			cancel = stop
			result = make(chan capacity.Result, 1)
			go func(ch chan<- capacity.Result) { ch <- safeCheck(call, check) }(result)
		case r := <-result:
			cancel()
			result = nil
			if ctx.Err() != nil {
				return finish("canceled", nil)
			}
			rounds++
			e := Event{Type: "sample", Result: &r}
			h.observe(&e)
			reason := ""
			var exit error
			if r.Failure != nil || r.Outcome == "ERROR" {
				failures++
				if !transient(r.Failure) {
					reason = "permanent_error"
					exit = ErrFailed
				} else if failures >= 5 {
					reason = "failure_limit"
					exit = ErrFailed
				}
			} else {
				failures = 0
			}
			if reason == "" && action != nil && r.Failure == nil && r.Outcome == "AVAILABLE" {
				for _, row := range r.Rows {
					if row.Status == "AVAILABLE" && row.FD != "" && (row.Count == nil || *row.Count > 0) {
						reason = action(ctx, r)
						break
					}
				}
			}
			if reason == "" && opt.Count > 0 && rounds >= opt.Count {
				reason = "count"
				if failures > 0 {
					exit = ErrFailed
				}
			}
			if reason == "" {
				delay := backoff(opt.Interval, failures)
				next = time.Now().Add(delay)
				e.NextAt = next.UnixMilli()
				e.Next = delay.Round(time.Millisecond).String()
				timer.Reset(delay)
				due = timer.C
			}
			if err := send(e); err != nil {
				return err
			}
			if reason != "" {
				return finish(reason, exit)
			}
		}
	}
}

// A failed worker must always deliver one result, including while join waits.
// Never include panic values, which can contain SDK request data.
func safeCheck(ctx context.Context, check Check) (result capacity.Result) {
	defer func() {
		if recover() != nil {
			result = capacity.Result{Outcome: "ERROR", Failure: &capacity.Diagnostic{Operation: "CapacityCheck", Kind: "INTERNAL"}}
		}
	}()
	return check(ctx)
}
