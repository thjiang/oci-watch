package capacity

import (
	"context"
	"errors"
	"math/rand/v2"
	"net"
	"net/http/httptrace"
	"sync/atomic"
	"time"
)

// Only list operations use this wrapper. The SDK's own retries stay disabled.
type readFailure struct {
	cause    error
	attempts int
	stage    string
}

func (e *readFailure) Error() string { return "OCI list request timed out" }
func (e *readFailure) Unwrap() error { return e.cause }

func timedOut(err error) bool {
	var n net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &n) && n.Timeout()
}

// Track only stage names, never request data, hosts or addresses.
func readPage[T any](ctx context.Context, fetch func(context.Context) (T, error)) (T, error) {
	return readOperation(ctx, "", fetch)
}

func readOperation[T any](ctx context.Context, operation string, fetch func(context.Context) (T, error)) (T, error) {
	var zero T
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return zero, err
		}
		traced, finish := beginAttempt(ctx, operation, attempt)
		call, cancel := context.WithTimeout(traced, 12*time.Second)
		result, err := fetch(call)
		last := finish(err)
		cancel()
		if err == nil || !timedOut(err) {
			return result, err
		}
		failure := &readFailure{err, attempt, last}
		if attempt >= 3 || ctx.Err() != nil {
			return zero, failure
		}
		delay := time.Duration(1<<(attempt-1))*300*time.Millisecond + rand.N(200*time.Millisecond)
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-time.After(delay):
		}
	}
}

// HTTP callbacks may outlive fetch. Snapshot the stage once on return.
func beginAttempt(ctx context.Context, operation string, attempt int) (context.Context, func(error) string) {
	started := time.Now()
	var stage atomic.Value
	stage.Store("准备请求")
	trace := &httptrace.ClientTrace{
		GetConn:           func(string) { stage.Store("获取连接") },
		DNSStart:          func(httptrace.DNSStartInfo) { stage.Store("DNS 解析") },
		ConnectStart:      func(string, string) { stage.Store("连接建立") },
		TLSHandshakeStart: func() { stage.Store("TLS 握手") },
		GotConn:           func(httptrace.GotConnInfo) { stage.Store("已取得连接") },
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				stage.Store("等待响应")
			}
		},
		GotFirstResponseByte: func() { stage.Store("读取响应") },
	}

	return httptrace.WithClientTrace(ctx, trace), func(err error) string {
		last := stage.Load().(string)
		if recorder, ok := ctx.Value(recorderKey{}).(*queryRecorder); ok {
			recorder.record(operation, attempt, last, time.Since(started), err)
		}
		return last
	}
}
