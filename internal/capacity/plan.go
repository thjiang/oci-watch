package capacity

import (
	"context"
	"net/netip"
	"regexp"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
)

// Only exported fields are for display. Resolved IDs and the network prefix stay private.
type Plan struct {
	imageID, subnetID, prefix string
	Target
	DryRun     bool        `json:"dryRun"`
	Name       string      `json:"displayName"`
	Domain     string      `json:"availabilityDomain,omitempty"`
	OS         string      `json:"os"`
	Image      string      `json:"image,omitempty"`
	PublicIPv4 string      `json:"publicIPv4"`
	IPv6       string      `json:"ipv6"`
	Keys       int         `json:"sshKeyCount"`
	Disk       int64       `json:"bootVolumeSizeInGBs"`
	VPU        int64       `json:"bootVolumeVpusPerGB"`
	Subnets    int         `json:"eligibleSubnets"`
	Findings   []Finding   `json:"checks"`
	Outcome    string      `json:"outcome"`
	Failure    *Diagnostic `json:"error,omitempty"`
}
type Finding struct {
	Check  string `json:"check"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

func October(t Target) Plan {
	return Plan{Target: t, DryRun: true, Name: "October", OS: "Ubuntu 26.04 ARM64", PublicIPv4: "AUTO", IPv6: "AUTO", Disk: 200, VPU: 120, Outcome: "REVIEW"}
}

func (p *Plan) add(check, status, detail string) {
	p.Findings = append(p.Findings, Finding{check, status, detail})
	if status == "BLOCKED" {
		p.Outcome = "BLOCKED"
	}
}

func (p *Plan) Fail(d *Diagnostic) {
	p.Failure = d
	p.Outcome = "ERROR"
}

func (p *Plan) Inspect(ctx context.Context, o *OCI, provider common.ConfigurationProvider, subnet string) {
	vcn, err := core.NewVirtualNetworkClientWithConfigurationProvider(provider)
	if err != nil {
		p.Fail(&Diagnostic{Operation: "VirtualNetworkClient", Kind: "CONFIG", Message: "网络客户端初始化失败"})
		return
	}
	vcn.SetRegion(p.Region)
	p.inspect(ctx, o, &vcn, subnet)
}

func (p *Plan) inspect(ctx context.Context, o *OCI, vcn *core.VirtualNetworkClient, subnet string) {
	names, err := o.Domains(ctx)
	if err != nil {
		p.Fail(diagnose("ListAvailabilityDomains", err))
		return
	}
	ad, d := matchDomain(names, p.AD)
	if d != nil {
		p.Fail(d)
		return
	}
	p.Domain = ad
	shape, err := o.findShape(ctx, ad, p.Shape)
	if err != nil {
		p.Fail(diagnose("ListShapes", err))
		return
	}
	p.checkShape(shape)
	images, err := o.images(ctx, p.Shape)
	if err != nil {
		p.Fail(diagnose("ListImages", err))
		return
	}
	p.checkImage(images)
	subnets, err := listSubnets(ctx, vcn, o.compartment)
	if err != nil {
		p.Fail(diagnose("ListSubnets", err))
		return
	}
	p.checkNetwork(subnets, subnet)
}

func (p *Plan) checkShape(s *core.Shape) {
	if s == nil {
		p.add("shape", "BLOCKED", "目标 AD 未列出该规格")
		return
	}
	cpu, mem := s.OcpuOptions, s.MemoryOptions
	if cpu == nil || mem == nil || cpu.Min == nil || cpu.Max == nil || mem.MinInGBs == nil || mem.MaxInGBs == nil {
		p.add("shape", "REVIEW", "规格可见，但缺少配置范围")
		return
	}
	ratio := p.Memory / p.OCPUs
	if p.OCPUs < *cpu.Min || p.OCPUs > *cpu.Max || p.Memory < *mem.MinInGBs || p.Memory > *mem.MaxInGBs ||
		(mem.MinPerOcpuInGBs != nil && ratio < *mem.MinPerOcpuInGBs) || (mem.MaxPerOcpuInGBs != nil && ratio > *mem.MaxPerOcpuInGBs) {
		p.add("shape", "BLOCKED", "CPU 或内存超出规格范围")
		return
	}
	p.add("shape", "PASS", "符合 API 返回的 CPU 和内存范围")
}

// OCI platform images have no customer compartment. Exclude Minimal and custom images.
var ubuntuARM = regexp.MustCompile(`^Canonical-Ubuntu-26\.04-aarch64-[0-9.]+-[0-9]+$`)

func (p *Plan) checkImage(images []core.Image) {
	var best *core.Image
	for i := range images {
		im := &images[i]
		if im.LifecycleState != "AVAILABLE" || value(im.Id) == "" || value(im.CompartmentId) != "" || !ubuntuARM.MatchString(value(im.DisplayName)) || value(im.OperatingSystemVersion) != "26.04" {
			continue
		}
		if best == nil || (im.TimeCreated != nil && (best.TimeCreated == nil || im.TimeCreated.After(best.TimeCreated.Time))) ||
			(im.TimeCreated == nil && best.TimeCreated == nil && value(im.DisplayName) > value(best.DisplayName)) {
			best = im
		}
	}
	if best == nil {
		p.add("image", "BLOCKED", "未匹配到适配 A1 的标准 Canonical Ubuntu 26.04 ARM64 平台镜像，请核对区域与镜像命名")
		return
	}
	p.imageID = value(best.Id)
	p.Image = value(best.DisplayName)
	p.add("image", "PASS", "已按 Shape 过滤并选择最新匹配版本")
	if best.SizeInMBs == nil || *best.SizeInMBs <= 0 {
		p.add("imageSize", "REVIEW", "缺少镜像启动卷大小")
	} else if *best.SizeInMBs > p.Disk*1024 {
		p.add("imageSize", "BLOCKED", "镜像要求的启动卷超过目标大小")
	} else {
		p.add("imageSize", "PASS", "启动卷可容纳镜像")
	}
}

func (p *Plan) checkNetwork(items []core.Subnet, selected string) {
	public := 0
	matched := false
	for _, s := range items {
		if value(s.Id) == "" || s.LifecycleState != "AVAILABLE" || (value(s.AvailabilityDomain) != "" && value(s.AvailabilityDomain) != p.Domain) {
			continue
		}
		if (s.ProhibitPublicIpOnVnic == nil && s.ProhibitInternetIngress == nil) ||
			(s.ProhibitPublicIpOnVnic != nil && *s.ProhibitPublicIpOnVnic) || (s.ProhibitInternetIngress != nil && *s.ProhibitInternetIngress) {
			continue
		}
		if value(s.CidrBlock) == "" && len(s.Ipv4CidrBlocks) == 0 {
			continue
		}
		public++
		prefixes := append([]string{value(s.Ipv6CidrBlock)}, s.Ipv6CidrBlocks...)
		for _, cidr := range prefixes {
			prefix, err := netip.ParsePrefix(cidr)
			if err == nil && prefix.Bits() == 64 && netip.MustParsePrefix("2000::/3").Contains(prefix.Addr()) {
				p.Subnets++
				if selected == "" || selected == value(s.Id) {
					p.subnetID = value(s.Id)
					p.prefix = cidr
				}
				if selected == value(s.Id) {
					matched = true
				}
				break
			}
		}
	}
	switch {
	case selected != "" && !matched:
		p.add("subnet", "BLOCKED", "指定子网不在候选中，请核对根区间、AD 和双栈配置")
	case public == 0:
		p.add("subnet", "BLOCKED", "根区间未找到允许公网 IPv4 的可用子网")
	case p.Subnets == 0:
		p.add("subnet", "BLOCKED", "公网子网缺少可识别的全局 IPv6 /64 前缀")
	case p.Subnets > 1 && !matched:
		p.add("subnet", "BLOCKED", "多个候选，请用 OCI_WATCH_SUBNET_ID 指定子网 OCID")
	default:
		p.add("subnet", "PASS", "找到公有双栈候选，未验证路由、安全规则或地址余量")
	}
}

func (p *Plan) ValidateLocal(keys int, valid bool) {
	p.Keys = keys
	if !valid || keys < 1 {
		p.add("ssh", "BLOCKED", "需要一把或多把不重复的 Ed25519 公钥，每行一把")
	} else {
		p.add("ssh", "PASS", "一把或多把不重复的 Ed25519 公钥")
	}
	if p.Disk < 50 || p.Disk > 32768 || p.VPU < 10 || p.VPU > 120 || p.VPU%10 != 0 {
		p.add("bootVolume", "BLOCKED", "启动卷容量或性能参数超出范围")
	} else {
		p.add("bootVolume", "REVIEW", "参数范围有效，未确认超高性能挂载支持和费用，不能保证免费")
	}
}
