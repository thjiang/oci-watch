package capacity

import (
	"context"
	"errors"

	"github.com/oracle/oci-go-sdk/v65/common"
	"github.com/oracle/oci-go-sdk/v65/core"
	"github.com/oracle/oci-go-sdk/v65/identity"
)

type OCI struct {
	id          identity.IdentityClient
	compute     core.ComputeClient
	compartment *string
}

func NewOCI(p common.ConfigurationProvider, region, compartment string) (*OCI, error) {
	var err error
	if compartment == "" {
		compartment, err = p.TenancyOCID()
		if err != nil || compartment == "" {
			return nil, errors.New("missing tenancy")
		}
	}
	id, err := identity.NewIdentityClientWithConfigurationProvider(p)
	if err != nil {
		return nil, err
	}
	compute, err := core.NewComputeClientWithConfigurationProvider(p)
	if err != nil {
		return nil, err
	}
	id.SetRegion(region)
	compute.SetRegion(region)
	return &OCI{id, compute, &compartment}, nil
}

func once() common.RequestMetadata {
	policy := common.NoRetryPolicy()
	return common.RequestMetadata{RetryPolicy: &policy}
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (o *OCI) Domains(ctx context.Context) ([]string, error) {
	res, err := readOperation(ctx, "ListAvailabilityDomains", func(ctx context.Context) (identity.ListAvailabilityDomainsResponse, error) {
		return o.id.ListAvailabilityDomains(ctx, identity.ListAvailabilityDomainsRequest{CompartmentId: o.compartment, RequestMetadata: once()})
	})
	if err != nil {
		return nil, err
	}
	var names []string
	for _, ad := range res.Items {
		names = append(names, value(ad.Name))
	}
	return names, nil
}

func (o *OCI) HasShape(ctx context.Context, ad, shape string) (bool, error) {
	item, err := o.findShape(ctx, ad, shape)
	return item != nil, err
}

func (o *OCI) findShape(ctx context.Context, ad, shape string) (*core.Shape, error) {
	req := core.ListShapesRequest{CompartmentId: o.compartment, AvailabilityDomain: &ad, RequestMetadata: once()}
	for {
		res, err := readOperation(ctx, "ListShapes", func(ctx context.Context) (core.ListShapesResponse, error) { return o.compute.ListShapes(ctx, req) })
		if err != nil {
			return nil, err
		}
		for _, item := range res.Items {
			if value(item.Shape) == shape {
				return &item, nil
			}
		}
		if value(res.OpcNextPage) == "" {
			return nil, nil
		}
		if value(res.OpcNextPage) == value(req.Page) {
			return nil, errors.New("repeated page")
		}
		req.Page = res.OpcNextPage
	}
}

func (o *OCI) Faults(ctx context.Context, ad string) ([]string, error) {
	res, err := readOperation(ctx, "ListFaultDomains", func(ctx context.Context) (identity.ListFaultDomainsResponse, error) {
		return o.id.ListFaultDomains(ctx, identity.ListFaultDomainsRequest{CompartmentId: o.compartment, AvailabilityDomain: &ad, RequestMetadata: once()})
	})
	if err != nil {
		return nil, err
	}
	var names []string
	for _, fd := range res.Items {
		names = append(names, value(fd.Name))
	}
	return names, nil
}

func reportRequest(compartment *string, ad string, t Target, fds []string) core.CreateComputeCapacityReportRequest {
	body := core.CreateComputeCapacityReportDetails{CompartmentId: compartment, AvailabilityDomain: &ad}
	for _, fd := range fds {
		body.ShapeAvailabilities = append(body.ShapeAvailabilities, core.CreateCapacityReportShapeAvailabilityDetails{
			FaultDomain: &fd, InstanceShape: &t.Shape, InstanceShapeConfig: &core.CapacityReportInstanceShapeConfig{Ocpus: &t.OCPUs, MemoryInGBs: &t.Memory},
		})
	}
	return core.CreateComputeCapacityReportRequest{CreateComputeCapacityReportDetails: body, RequestMetadata: once()}
}

func (o *OCI) Report(ctx context.Context, ad string, t Target, fds []string) ([]Row, string, error) {
	call, finish := beginAttempt(ctx, "CreateComputeCapacityReport", 1)
	res, err := o.compute.CreateComputeCapacityReport(call, reportRequest(o.compartment, ad, t, fds))
	finish(err)
	rid := cleanID(value(res.OpcRequestId))
	if err != nil {
		return nil, rid, err
	}
	if value(res.AvailabilityDomain) != ad {
		return nil, rid, errors.New("unexpected AD")
	}
	var rows []Row
	for _, item := range res.ShapeAvailabilities {
		cfg := item.InstanceShapeConfig
		if value(item.InstanceShape) != t.Shape || cfg == nil || cfg.Ocpus == nil || *cfg.Ocpus != t.OCPUs || cfg.MemoryInGBs == nil || *cfg.MemoryInGBs != t.Memory {
			return nil, rid, errors.New("unexpected shape configuration")
		}
		rows = append(rows, Row{value(item.FaultDomain), string(item.AvailabilityStatus), item.AvailableCount})
	}
	return rows, rid, nil
}
