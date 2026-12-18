package capacity

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
)

type planHTTP struct {
	t     *testing.T
	fail  string
	calls int
	slow  int
}

func (m *planHTTP) Sign(*http.Request) error { return nil }
func (m *planHTTP) Do(r *http.Request) (*http.Response, error) {
	m.calls++
	if r.Method != "GET" || r.URL.Query().Get("compartmentId") != "hidden" {
		m.t.Fatal(r.Method, r.URL.Path)
	}
	if r.URL.Path == "/shapes" && m.slow > 0 {
		m.slow--
		if trace := httptrace.ContextClientTrace(r.Context()); trace != nil {
			trace.TLSHandshakeStart()
		}
		return nil, context.DeadlineExceeded
	}
	if m.fail == r.URL.Path {
		return nil, io.ErrUnexpectedEOF
	}
	h := http.Header{}
	h.Set("Content-Type", "application/json")
	var body string
	switch r.URL.Path {
	case "/availabilityDomains":
		body = `[{"name":"TEST:AP-TOKYO-1-AD-1"}]`
	case "/shapes":
		if r.URL.Query().Get("availabilityDomain") != ad {
			m.t.Fatal("missing AD")
		}
		body = `[{"shape":"VM.Standard.A1.Flex","ocpuOptions":{"min":1,"max":80},"memoryOptions":{"minInGBs":1,"maxInGBs":512,"maxPerOcpuInGBs":64}}]`
	case "/images":
		if r.URL.Query().Get("shape") != target.Shape {
			m.t.Fatal("missing shape")
		}
		if r.URL.Query().Get("page") == "" {
			h.Set("opc-next-page", "second")
			body = "[]"
		} else {
			body = `[{"displayName":"Canonical-Ubuntu-26.04-aarch64-2026.05.01-0","id":"hidden","operatingSystemVersion":"26.04","lifecycleState":"AVAILABLE","sizeInMBs":51200,"timeCreated":"2026-05-01T00:00:00.000Z"},{"displayName":"Canonical-Ubuntu-26.04-aarch64-2026.06.01-0","id":"hidden","operatingSystemVersion":"26.04","lifecycleState":"AVAILABLE","sizeInMBs":51200,"timeCreated":"2026-06-01T00:00:00.000Z"}]`
		}
	case "/subnets":
		body = `[{"id":"hidden","lifecycleState":"AVAILABLE","cidrBlock":"10.0.0.0/24","ipv6CidrBlocks":["fd00::/64","2603::/64"],"prohibitPublicIpOnVnic":false}]`
	default:
		m.t.Fatal(r.URL.Path)
	}
	return &http.Response{Request: r, Header: h, Body: io.NopCloser(strings.NewReader(body)), StatusCode: 200}, nil
}

func TestReadOnlyPlan(t *testing.T) {
	for _, fail := range []string{"", "/subnets"} {
		m := &planHTTP{t: t, fail: fail}
		base := common.BaseClient{UserAgent: "test", Signer: m, HTTPClient: m, Host: "https://mock.invalid"}
		o := OCI{compartment: common.String("hidden")}
		o.id.BaseClient = base
		o.compute.BaseClient = base
		vcn := core.VirtualNetworkClient{BaseClient: base}
		p := October(target)
		p.ValidateLocal(2, true)
		p.inspect(t.Context(), &o, &vcn, "")
		b, err := json.Marshal(p)
		if err != nil || strings.Contains(string(b), "hidden") || m.calls != 5 || !strings.Contains(p.Image, "06.01") {
			t.Fatalf("%s %v calls=%d", b, err, m.calls)
		}
		if fail == "" {
			if p.Outcome != "REVIEW" || p.Subnets != 1 || p.Failure != nil || !p.DryRun {
				t.Fatal(string(b))
			}
		} else if p.Outcome != "ERROR" || p.Failure == nil || p.Failure.Operation != "ListSubnets" {
			t.Fatal(string(b))
		}
	}
}

func TestNetworkSelection(t *testing.T) {
	s := core.Subnet{Id: common.String("a"), LifecycleState: "AVAILABLE", CidrBlock: common.String("10.0.0.0/24"), Ipv6CidrBlock: common.String("2603::/64"), ProhibitPublicIpOnVnic: common.Bool(false)}
	b := s
	b.Id = common.String("b")
	private := s
	private.ProhibitInternetIngress = common.Bool(true)
	local := s
	local.Ipv6CidrBlock = common.String("fd00::/64")
	other := s
	other.AvailabilityDomain = common.String("OTHER")
	for _, tc := range []struct {
		items          []core.Subnet
		selected, want string
	}{
		{nil, "", "BLOCKED"}, {[]core.Subnet{private, local, other}, "", "BLOCKED"},
		{[]core.Subnet{s, b}, "", "BLOCKED"}, {[]core.Subnet{s, b}, "b", "REVIEW"}, {[]core.Subnet{s}, "b", "BLOCKED"},
	} {
		p := October(target)
		p.Domain = ad
		p.checkNetwork(tc.items, tc.selected)
		if p.Outcome != tc.want {
			t.Fatal(p.Findings)
		}
	}
}

func TestPlanBlockers(t *testing.T) {
	for _, bad := range []func(*Plan){
		func(p *Plan) { p.checkImage(nil) },
		func(p *Plan) {
			p.checkImage([]core.Image{{Id: common.String("custom"), CompartmentId: common.String("owner"), DisplayName: common.String("Canonical-Ubuntu-26.04-aarch64-2026.05.01-0"), OperatingSystemVersion: common.String("26.04"), LifecycleState: "AVAILABLE"}})
		},
		func(p *Plan) { p.checkShape(nil) },
		func(p *Plan) { p.VPU = 130; p.ValidateLocal(2, true) },
		func(p *Plan) { p.Disk = 49; p.ValidateLocal(2, true) },
		func(p *Plan) { p.ValidateLocal(1, false) },
	} {
		p := October(target)
		bad(&p)
		if p.Outcome != "BLOCKED" {
			t.Fatal(p)
		}
	}
}

func TestShapeTimeout(t *testing.T) {
	for _, slow := range []int{1, 3} {
		m := &planHTTP{t: t, slow: slow}
		base := common.BaseClient{UserAgent: "test", Signer: m, HTTPClient: m, Host: "https://mock.invalid"}
		o := OCI{compartment: common.String("hidden")}
		o.compute.BaseClient = base
		item, err := o.findShape(t.Context(), ad, target.Shape)
		if slow == 1 {
			if item == nil || err != nil || m.calls != 2 {
				t.Fatalf("retry: %v %d", err, m.calls)
			}
		} else {
			d := diagnose("ListShapes", err)
			if m.calls != 3 || d.Kind != "TIMEOUT" || !strings.Contains(d.Message, "TLS") || !strings.Contains(d.Message, "3 次") {
				t.Fatalf("%+v calls=%d", d, m.calls)
			}
		}
	}
}
func TestReadStops(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	_, err := readPage(ctx, func(context.Context) (int, error) { calls++; cancel(); return 0, context.Canceled })
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatal(err, calls)
	}
}
