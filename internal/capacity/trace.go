package capacity

import (
	"context"
	"net/http"
	"time"
)

// Only fixed labels and timings cross the desktop and archive boundary.
type QueryTrace struct {
	DurationMS int64          `json:"durationMs"`
	Requests   []RequestTrace `json:"requests"`
}

type RequestTrace struct {
	Operation  string `json:"operation"`
	Attempt    int    `json:"attempt"`
	DurationMS int64  `json:"durationMs"`
	Route      string `json:"route"`
	Stage      string `json:"stage"`
	Outcome    string `json:"outcome"`
	Reason     string `json:"reason,omitempty"`
}

type recorderKey struct{}
type queryRecorder struct {
	trace             QueryTrace
	identity, compute string
}

func routeLabel(proxy, endpoint string) string {
	switch proxy {
	case "direct":
		return "直连"
	case "env":
		req, err := http.NewRequest(http.MethodGet, endpoint, nil)
		if err != nil || req.URL.Host == "" {
			return "继承环境"
		}
		u, err := http.ProxyFromEnvironment(req)
		if err != nil {
			return "环境代理配置异常"
		}
		if u == nil {
			return "环境直连"
		}
		return "环境代理"
	default:
		return "自定义代理"
	}
}

// A recorder belongs to one sequential capacity check, never to the shared client.
func (o *OCI) TracedCheck(ctx context.Context, t Target, proxy string) Result {
	start := time.Now()
	rec := queryRecorder{identity: routeLabel(proxy, o.id.Host), compute: routeLabel(proxy, o.compute.Host)}
	rec.trace.Requests = []RequestTrace{}
	r := Check(context.WithValue(ctx, recorderKey{}, &rec), o, t)
	rec.trace.DurationMS = time.Since(start).Milliseconds()
	r.Trace = &rec.trace
	return r
}

func (r *queryRecorder) record(op string, n int, stage string, elapsed time.Duration, err error) {
	route := r.compute
	if op == "ListAvailabilityDomains" || op == "ListFaultDomains" {
		route = r.identity
	}
	entry := RequestTrace{Operation: op, Attempt: n, Stage: stage, Route: route, DurationMS: elapsed.Milliseconds(), Outcome: "OK"}
	if err != nil {
		d := diagnose(op, err)
		entry.Outcome = d.Kind
		switch d.Kind {
		case "NETWORK", "TIMEOUT":
			entry.Reason = networkReason(err, "请求未完成", "")
		case "SDK":
			entry.Reason = "SDK 请求失败"
		}
	}
	r.trace.Requests = append(r.trace.Requests, entry)
}
