package capacity

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/oracle/oci-go-sdk/v65/common"
)

type launchMock struct {
	*planHTTP
	scenario string
	posts    int
}

func (m *launchMock) Do(r *http.Request) (*http.Response, error) {
	code := 200
	var body string
	switch r.Method + " " + r.URL.Path {
	case "GET /instances":
		if r.URL.Query().Get("displayName") != "October" {
			m.t.Fatal("missing duplicate filter")
		}
		body = "[]"
		if m.scenario == "exists" {
			body = `[{"displayName":"October","lifecycleState":"STOPPED"}]`
		}
	case "POST /instances":
		m.posts++
		if r.Header.Get("opc-retry-token") == "" {
			m.t.Fatal("missing idempotency token")
		}
		var got struct {
			DisplayName, Shape, AvailabilityDomain string
			ShapeConfig                            struct{ Ocpus, MemoryInGBs float32 }
			SourceDetails                          struct {
				SourceType, ImageId                      string
				BootVolumeSizeInGBs, BootVolumeVpusPerGB int
			}
			CreateVnicDetails struct {
				SubnetId                             string
				AssignPublicIp, AssignIpv6Ip         bool
				Ipv6AddressIpv6SubnetCidrPairDetails []struct{ Ipv6SubnetCidr string }
			}
			LaunchOptions struct{ BootVolumeType string }
			Metadata      map[string]string
			FaultDomain   *string
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			m.t.Fatal(err)
		}
		v := got.CreateVnicDetails
		d := got.SourceDetails
		if got.DisplayName != "October" || got.Shape != target.Shape || got.AvailabilityDomain != ad || got.FaultDomain != nil || got.ShapeConfig.Ocpus != 2 || got.ShapeConfig.MemoryInGBs != 12 || d.SourceType != "image" || d.ImageId != "hidden" || d.BootVolumeSizeInGBs != 200 || d.BootVolumeVpusPerGB != 120 || v.SubnetId != "hidden" || !v.AssignPublicIp || !v.AssignIpv6Ip || len(v.Ipv6AddressIpv6SubnetCidrPairDetails) != 1 || v.Ipv6AddressIpv6SubnetCidrPairDetails[0].Ipv6SubnetCidr != "2603::/64" || got.LaunchOptions.BootVolumeType != "PARAVIRTUALIZED" || got.Metadata["ssh_authorized_keys"] != "key1\nkey2" {
			m.t.Fatalf("unexpected simulated payload %+v", got)
		}
		switch m.scenario {
		case "lost":
			code = 500
			body = `{"code":"InternalError","message":"Out of host capacity."}`
		case "timeout":
			return nil, context.DeadlineExceeded
		case "rejected":
			code = 400
			body = `{"code":"InvalidParameter","message":"private"}`
		default:
			body = `{"id":"vm"}`
		}
	case "GET /instances/vm":
		body = `{"id":"vm","imageId":"hidden","displayName":"October","availabilityDomain":"TEST:AP-TOKYO-1-AD-1","shape":"VM.Standard.A1.Flex","shapeConfig":{"ocpus":2,"memoryInGBs":12},"lifecycleState":"RUNNING"}`
	case "GET /bootVolumeAttachments":
		body = `[{"bootVolumeId":"disk","lifecycleState":"ATTACHED"}]`
	case "GET /bootVolumes/disk":
		body = `{"sizeInGBs":200,"vpusPerGB":120}`
		if m.scenario == "wrongVolume" {
			body = `{"sizeInGBs":200,"vpusPerGB":10}`
		}
	case "GET /vnicAttachments":
		body = `[{"vnicId":"net","lifecycleState":"ATTACHED"}]`
	case "GET /vnics/net":
		body = `{"isPrimary":true,"subnetId":"hidden","publicIp":"192.0.2.4","ipv6Addresses":["2603::123"]}`
	default:
		return m.planHTTP.Do(r)
	}
	return &http.Response{Request: r, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), StatusCode: code}, nil
}

func TestOctoberLaunch(t *testing.T) {
	for scenario, want := range map[string]string{"success": "created", "timeout": "uncertain", "lost": "waiting", "exists": "exists", "rejected": "rejected", "wrongVolume": "review"} {
		t.Run(scenario, func(t *testing.T) {
			m := &launchMock{planHTTP: &planHTTP{t: t}, scenario: scenario}
			base := common.BaseClient{UserAgent: "test", Signer: m, HTTPClient: m, Host: "https://mock.invalid"}
			a := Placement{client: &OCI{compartment: common.String("hidden")}, plan: October(target), keys: "key1\nkey2", guard: filepath.Join(t.TempDir(), "pending")}
			a.client.compute.BaseClient = base
			a.client.id.BaseClient = base
			a.storage.BaseClient = base
			a.network.BaseClient = base
			a.plan.ValidateLocal(2, true)
			a.plan.inspect(t.Context(), a.client, &a.network, "")
			r := Result{Target: target, Domain: ad, Outcome: "AVAILABLE", Rows: []Row{{FD: "FD1", Status: "AVAILABLE"}}}
			attempt := func() Progress {
				ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
				defer cancel()
				return a.Attempt(ctx, r, func(Progress) {})
			}
			p := attempt()
			if p.Stage != want || strings.Contains(p.Message, "private") {
				t.Fatal(p)
			}
			if want == "created" && (p.IPv4 != "192.0.2.4" || p.IPv6 != "2603::123") {
				t.Fatal(p)
			}
			if want == "exists" {
				if m.posts != 0 {
					t.Fatal("duplicate")
				}
				return
			}
			if m.posts != 1 {
				t.Fatal(m.posts)
			}
			m.scenario = "success"
			again := attempt()
			if want == "waiting" || want == "rejected" {
				if again.Stage != "created" || m.posts != 2 {
					t.Fatal(again, m.posts)
				}
			} else if again.Stage != "uncertain" || m.posts != 1 {
				t.Fatal(again, m.posts)
			}
		})
	}
}
