package capacity

import (
	"context"
	"net/netip"
	"time"

	"github.com/oracle/oci-go-sdk/v65/core"
)

func (a *Placement) verify(parent context.Context, id *string) Progress {
	ctx, cancel := context.WithTimeout(parent, 5*time.Minute)
	defer cancel()
	for {
		p := a.inspectInstance(ctx, id)
		if p.Stage != "" {
			return p
		}
		select {
		case <-ctx.Done():
			return status("review", "OCI 已受理，核验未完成，请在控制台确认")
		case <-time.After(10 * time.Second):
		}
	}
}

func (a *Placement) inspectInstance(ctx context.Context, id *string) Progress {
	c := a.client
	p := a.plan
	instance, err := c.compute.GetInstance(ctx, core.GetInstanceRequest{InstanceId: id, RequestMetadata: once()})
	if err != nil {
		return Progress{}
	}
	switch instance.LifecycleState {
	case "PROVISIONING", "STARTING", "CREATING":
		return Progress{}
	case "RUNNING":
	default:
		return status("review", "请核对实例状态 · "+string(instance.LifecycleState))
	}
	shape := instance.ShapeConfig
	if value(instance.Id) != *id || value(instance.DisplayName) != p.Name || value(instance.Shape) != p.Shape || value(instance.AvailabilityDomain) != p.Domain || value(instance.ImageId) != p.imageID || shape == nil || shape.Ocpus == nil || *shape.Ocpus != p.OCPUs || shape.MemoryInGBs == nil || *shape.MemoryInGBs != p.Memory {
		return status("review", "实例已运行，规格或镜像未通过核验，请检查控制台")
	}
	boots, err := c.compute.ListBootVolumeAttachments(ctx, core.ListBootVolumeAttachmentsRequest{CompartmentId: c.compartment, AvailabilityDomain: &p.Domain, InstanceId: id, RequestMetadata: once()})
	if err != nil {
		return Progress{}
	}
	diskOK := false
	for _, item := range boots.Items {
		if item.LifecycleState != "ATTACHED" || value(item.BootVolumeId) == "" {
			continue
		}
		disk, err := a.storage.GetBootVolume(ctx, core.GetBootVolumeRequest{BootVolumeId: item.BootVolumeId, RequestMetadata: once()})
		if err != nil {
			return Progress{}
		}
		if disk.SizeInGBs == nil || *disk.SizeInGBs != p.Disk || disk.VpusPerGB == nil || *disk.VpusPerGB != p.VPU {
			return status("review", "实例已运行，启动卷大小或性能未通过核验")
		}
		diskOK = true
		break
	}
	if !diskOK {
		return Progress{}
	}
	vnics, err := c.compute.ListVnicAttachments(ctx, core.ListVnicAttachmentsRequest{CompartmentId: c.compartment, InstanceId: id, RequestMetadata: once()})
	if err != nil {
		return Progress{}
	}
	prefix, err := netip.ParsePrefix(p.prefix)
	if err != nil {
		return status("review", "无法核验 IPv6 前缀")
	}
	for _, attachment := range vnics.Items {
		if attachment.LifecycleState != "ATTACHED" || value(attachment.VnicId) == "" {
			continue
		}
		nic, err := a.network.GetVnic(ctx, core.GetVnicRequest{VnicId: attachment.VnicId, RequestMetadata: once()})
		if err != nil || nic.IsPrimary == nil || !*nic.IsPrimary || value(nic.SubnetId) != p.subnetID {
			continue
		}
		ip, err := netip.ParseAddr(value(nic.PublicIp))
		if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			continue
		}
		for _, raw := range nic.Ipv6Addresses {
			addr, err := netip.ParseAddr(raw)
			if err == nil && prefix.Contains(addr) {
				return Progress{Stage: "created", Message: "October 已运行，规格、启动卷与双栈地址核验通过", IPv4: ip.String(), IPv6: addr.String()}
			}
		}
	}
	return Progress{}
}
