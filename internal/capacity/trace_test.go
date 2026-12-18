package capacity

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/oracle/oci-go-sdk/v65/common"
)

type retryTransport struct {
	mockHTTP
	failures int
}

func (m *retryTransport) Do(req *http.Request) (*http.Response, error) {
	if req.URL.Path == "/faultDomains" && m.failures > 0 {
		m.failures--
		trace := httptrace.ContextClientTrace(req.Context())
		trace.DNSStart(httptrace.DNSStartInfo{Host: "hidden.invalid"})
		trace.WroteRequest(httptrace.WroteRequestInfo{})
		return nil, &url.Error{Op: "Get", URL: req.URL.String(), Err: context.DeadlineExceeded}
	}
	return m.mockHTTP.Do(req)
}

func TestTracedCheck(t *testing.T) {
	body, err := os.ReadFile("testdata/tokyo.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, failures := range []int{1, 3} {
		m := &retryTransport{mockHTTP: mockHTTP{t: t, body: string(body)}, failures: failures}
		o := OCI{compartment: common.String("test-root")}
		base := common.BaseClient{UserAgent: "offline", Host: "https://hidden.invalid", Signer: m, HTTPClient: m}
		o.compute.BaseClient = base
		o.id.BaseClient = base
		r := o.TracedCheck(t.Context(), target, "http://hidden.proxy:7890")
		calls := r.Trace.Requests
		if len(calls) != 6 || r.Trace.DurationMS < 300 {
			t.Fatalf("%+v", r.Trace)
		}
		for i := 0; i < failures; i++ {
			c := calls[3+i]
			if c.Operation != "ListFaultDomains" || c.Attempt != i+1 || c.Stage != "等待响应" || c.Outcome != "TIMEOUT" || c.Reason == "" || c.Route != "自定义代理" {
				t.Fatal(c)
			}
		}
		if failures == 1 && (r.Failure != nil || calls[4].Attempt != 2 || calls[5].Operation != "CreateComputeCapacityReport" || m.posts != 1) {
			t.Fatal(r)
		}
		if failures == 3 && (r.Failure == nil || m.posts != 0) {
			t.Fatal(r)
		}
		data, err := json.Marshal(r.Trace)
		if err != nil || strings.Contains(string(data), "hidden") || strings.Contains(string(data), "test-root") {
			t.Fatal(string(data), err)
		}
	}
}
