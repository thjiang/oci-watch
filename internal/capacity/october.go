package capacity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
)

// Placement is private to the Go process. Never send its inputs to the webview.
type Placement struct {
	client      *OCI
	network     core.VirtualNetworkClient
	storage     core.BlockstorageClient
	plan        Plan
	keys, guard string
}

type Progress struct {
	Stage   string `json:"stage"`
	Message string `json:"message"`
	IPv4    string `json:"ipv4,omitempty"`
	IPv6    string `json:"ipv6,omitempty"`
}

func status(stage, message string) Progress { return Progress{Stage: stage, Message: message} }

func PrepareOctober(ctx context.Context, client *OCI, provider common.ConfigurationProvider, t Target, proxy, subnet, dir string, keys []string) (*Placement, Progress) {
	seen := map[string]bool{}
	for _, key := range keys {
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n") || seen[key] {
			return nil, status("blocked", "无效或重复的公钥")
		}
		seen[key] = true
	}
	if dir == "" || len(keys) == 0 {
		return nil, status("blocked", "缺少本地状态目录或公钥")
	}
	network, err := core.NewVirtualNetworkClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, status("blocked", "无法初始化网络客户端")
	}
	storage, err := core.NewBlockstorageClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, status("blocked", "无法初始化存储客户端")
	}
	network.SetRegion(t.Region)
	storage.SetRegion(t.Region)
	if applyProxy(proxy, network.HTTPClient, storage.HTTPClient) != nil {
		return nil, status("blocked", "无法设置网络与存储客户端代理")
	}
	a := &Placement{client: client, network: network, storage: storage, plan: October(t), keys: strings.Join(keys, "\n"),
		guard: filepath.Join(dir, fmt.Sprintf("october-%x.pending", sha256.Sum256([]byte(value(client.compartment)+t.Region))))}
	if p := a.existing(ctx); p.Stage != "" {
		return nil, p
	}
	a.plan.ValidateLocal(len(keys), true)
	a.plan.inspect(ctx, client, &a.network, subnet)
	if p := a.validate(); p.Stage != "" {
		return nil, p
	}
	return a, status("armed", "预检通过，等待可用容量 · "+a.plan.Image)
}

func (a *Placement) validate() Progress {
	p := a.plan
	if p.Failure != nil {
		return status("blocked", "预检失败 · "+p.Failure.Operation+" · "+p.Failure.Kind)
	}
	for _, f := range p.Findings {
		if f.Status != "PASS" && !(f.Check == "bootVolume" && f.Status == "REVIEW" && p.Disk == 200 && p.VPU == 120) {
			return status("blocked", f.Detail)
		}
	}
	if p.Outcome == "BLOCKED" || p.Domain == "" || p.imageID == "" || p.subnetID == "" || p.prefix == "" || p.Keys < 1 || p.Keys != strings.Count(a.keys, "\n")+1 || a.keys == "" || p.Disk != 200 || p.VPU != 120 {
		return status("blocked", "创建参数不完整")
	}
	return Progress{}
}

func (a *Placement) request(token string) core.LaunchInstanceRequest {
	p := a.plan
	return core.LaunchInstanceRequest{OpcRetryToken: &token, RequestMetadata: once(), LaunchInstanceDetails: core.LaunchInstanceDetails{
		CompartmentId: a.client.compartment, AvailabilityDomain: &p.Domain, DisplayName: &p.Name, Shape: &p.Shape,
		ShapeConfig:   &core.LaunchInstanceShapeConfigDetails{Ocpus: &p.OCPUs, MemoryInGBs: &p.Memory},
		SourceDetails: core.InstanceSourceViaImageDetails{ImageId: &p.imageID, BootVolumeSizeInGBs: &p.Disk, BootVolumeVpusPerGB: &p.VPU},
		LaunchOptions: &core.LaunchOptions{BootVolumeType: core.LaunchOptionsBootVolumeTypeParavirtualized},
		CreateVnicDetails: &core.CreateVnicDetails{SubnetId: &p.subnetID, AssignPublicIp: common.Bool(true), AssignIpv6Ip: common.Bool(true),
			Ipv6AddressIpv6SubnetCidrPairDetails: []core.Ipv6AddressIpv6SubnetCidrPairDetails{{Ipv6SubnetCidr: &p.prefix}}},
		Metadata: map[string]string{"ssh_authorized_keys": a.keys},
	}}
}

func (a *Placement) existing(ctx context.Context) Progress {
	items, err := pages(ctx, func(page *string) ([]core.Instance, *string, error) {
		r, err := a.client.compute.ListInstances(ctx, core.ListInstancesRequest{CompartmentId: a.client.compartment, DisplayName: &a.plan.Name, Page: page, RequestMetadata: once()})
		return r.Items, r.OpcNextPage, err
	})
	if err != nil {
		return status("blocked", "同名实例检查失败 · "+diagnose("ListInstances", err).Kind)
	}
	for _, item := range items {
		if item.LifecycleState != core.InstanceLifecycleStateTerminated && value(item.DisplayName) == a.plan.Name {
			return status("exists", "根区间已存在 October，停止创建 · "+string(item.LifecycleState))
		}
	}
	if _, err := os.Lstat(a.guard); !errors.Is(err, os.ErrNotExist) {
		return status("uncertain", "本机有历史提交记录，请在 OCI 核对，未再次提交")
	}
	return Progress{}
}

// Reserve the one allowed creation before sending anything. Keep the marker
// across restarts even if the process dies before the response arrives.
func (a *Placement) reserve(token string) error {
	dir := filepath.Dir(a.guard)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(a.guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(token + "\n")
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func lostCapacity(err error) bool {
	var svc common.ServiceError
	if !errors.As(err, &svc) {
		return false
	}
	msg := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(svc.GetMessage())), ".")
	return svc.GetCode() == "OutOfHostCapacity" || (svc.GetHTTPStatusCode() == 500 && svc.GetCode() == "InternalError" && msg == "out of host capacity")
}

func (a *Placement) Attempt(ctx context.Context, r Result, notify func(Progress)) Progress {
	if p := a.validate(); p.Stage != "" {
		return p
	}
	if r.Target != a.plan.Target || r.Domain != a.plan.Domain || r.Failure != nil || r.Outcome != "AVAILABLE" {
		return status("blocked", "容量报告与创建计划不一致")
	}
	call, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if p := a.existing(call); p.Stage != "" {
		return p
	}
	if call.Err() != nil {
		return status("blocked", "提交前已取消")
	}
	token := rand.Text()
	if a.reserve(token) != nil {
		return status("blocked", "无法独占创建记录，未提交，请检查是否已有任务")
	}
	response, err := a.client.compute.LaunchInstance(call, a.request(token))
	if err != nil {
		if lostCapacity(err) && os.Remove(a.guard) == nil {
			return status("waiting", "提交时容量已耗尽，等待下一轮")
		}
		d := diagnose("LaunchInstance", err)
		if d.HTTP == 400 || d.HTTP == 401 || d.HTTP == 403 || d.HTTP == 404 || d.HTTP == 422 {
			if os.Remove(a.guard) == nil {
				return status("rejected", "创建请求被拒绝 · "+d.Kind+" "+d.Code+"，请修正后重新授权")
			}
			return status("rejected", "创建请求被拒绝 · "+d.Kind+" "+d.Code+"，保留提交记录")
		}
		reconcile, stop := context.WithTimeout(ctx, 15*time.Second)
		defer stop()
		if p := a.existing(reconcile); p.Stage == "exists" {
			return p
		}
		return status("uncertain", "提交结果未确认 · "+d.Kind+"，请在 OCI 核对，不会再次提交")
	}
	if value(response.Id) == "" {
		return status("uncertain", "响应缺少实例 ID，请在 OCI 核对")
	}
	notify(status("verifying", "OCI 已受理，正在核对实例、引导卷与双栈地址"))
	return a.verify(ctx, response.Id)
}
