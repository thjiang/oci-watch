package capacity

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/oracle/oci-go-sdk/v65/common"
)

var target = Target{"ap-tokyo-1", "AP-TOKYO-1-AD-1", "VM.Standard.A1.Flex", 2, 12}

const ad = "TEST:AP-TOKYO-1-AD-1"

// No socket or key provider. Exercise SDK marshalling and response decoding.
type mockHTTP struct {
	t     *testing.T
	body  string
	posts int
}

func (m *mockHTTP) Sign(*http.Request) error { return nil }
func (m *mockHTTP) Do(req *http.Request) (*http.Response, error) {
	t := m.t
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	q := req.URL.Query()
	var body string
	switch req.Method + " " + req.URL.Path {
	case "GET /availabilityDomains":
		body = `[{"name":"OTHER"},{"name":"TEST:AP-TOKYO-1-AD-1"}]`
	case "GET /shapes":
		if q.Get("availabilityDomain") != ad {
			t.Fatal(q)
		}
		if q.Get("page") == "" {
			h.Set("opc-next-page", "next")
			body = "[]"
		} else {
			body = `[{"shape":"VM.Standard.A1.Flex"}]`
		}
	case "GET /faultDomains":
		if q.Get("availabilityDomain") != ad {
			t.Fatal(q)
		}
		body = `[{"name":"FAULT-DOMAIN-1"},{"name":"FAULT-DOMAIN-2"},{"name":"FAULT-DOMAIN-3"}]`
	case "POST /computeCapacityReports":
		m.posts++
		var data struct {
			CompartmentId, AvailabilityDomain string
			ShapeAvailabilities               []struct {
				FaultDomain, InstanceShape string
				InstanceShapeConfig        struct {
					Ocpus, MemoryInGBs float32
					Nvmes              *int
				}
			}
		}
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			t.Fatal(err)
		}
		if data.CompartmentId != "test-root" || data.AvailabilityDomain != ad || len(data.ShapeAvailabilities) != 3 {
			t.Fatal(data)
		}
		for i, item := range data.ShapeAvailabilities {
			c := item.InstanceShapeConfig
			if item.FaultDomain != fmt.Sprintf("FAULT-DOMAIN-%d", i+1) || item.InstanceShape != target.Shape || c.Ocpus != 2 || c.MemoryInGBs != 12 || c.Nvmes != nil {
				t.Fatal(item)
			}
		}
		body = m.body
	default:
		t.Fatal(req.Method, req.URL.Path)
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: req}, nil
}

func TestReport(t *testing.T) {
	data, err := os.ReadFile("testdata/tokyo.json")
	if err != nil {
		t.Fatal(err)
	}
	const out = "OUT_OF_HOST_CAPACITY"
	for _, tc := range []struct {
		status string
		n      int
		want   string
	}{
		{out, 3, out}, {"AVAILABLE", 1, "AVAILABLE"}, {"FUTURE", 1, "UNKNOWN"}, {"", 3, "UNKNOWN"}, {"HARDWARE_NOT_SUPPORTED", 3, "HARDWARE_NOT_SUPPORTED"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			m := &mockHTTP{t: t, body: strings.Replace(string(data), out, tc.status, tc.n)}
			o := OCI{compartment: common.String("test-root")}
			base := common.BaseClient{UserAgent: "offline-test", Host: "https://mock.invalid", Signer: m, HTTPClient: m}
			o.compute.BaseClient = base
			o.id.BaseClient = base
			r := Check(t.Context(), &o, target)
			if r.Outcome != tc.want || m.posts != 1 || len(r.Rows) != 3 || r.Rows[0].Count != nil {
				t.Fatalf("%+v %+v", r, r.Failure)
			}
			b, err := json.Marshal(r)
			if err != nil || strings.Count(string(b), `"availableCount":null`) != 3 {
				t.Fatal(string(b), err)
			}
		})
	}
}

type apiError struct {
	status int
	code   string
}

func (e apiError) Error() string           { return "never log secret" }
func (e apiError) GetHTTPStatusCode() int  { return e.status }
func (e apiError) GetCode() string         { return e.code }
func (e apiError) GetMessage() string      { return "invalid ocid1.user.oc1..hidden parameter" }
func (e apiError) GetOpcRequestID() string { return "req-123" }

func TestDiagnostic(t *testing.T) {
	for _, tc := range []struct {
		err  error
		kind string
	}{
		{apiError{400, "CannotParseRequest"}, "BAD_REQUEST"},
		{apiError{401, "NotAuthenticated"}, "AUTHENTICATION"},
		{apiError{403, "NotAuthorized"}, "PERMISSION"},
		{apiError{404, "NotAuthorizedOrNotFound"}, "FORBIDDEN_OR_NOT_FOUND"},
		{apiError{429, "TooManyRequests"}, "THROTTLED"},
		{apiError{503, "Unavailable"}, "SERVICE"},
		{context.DeadlineExceeded, "TIMEOUT"}, {context.Canceled, "CANCELED"},
		{&net.DNSError{}, "NETWORK"},
	} {
		d := diagnose("test", fmt.Errorf("wrapped: %w", tc.err))
		if d.Kind != tc.kind {
			t.Fatal(d)
		}
		if e, ok := tc.err.(apiError); ok && (d.HTTP != e.status || d.Code != e.code || d.RequestID != "req-123" || d.Message != "invalid [redacted] parameter") {
			t.Fatal(d)
		}
	}
	if clean("Authorization: Signature keyId=secret") != "[redacted]" {
		t.Fatal("signature leaked")
	}
}
