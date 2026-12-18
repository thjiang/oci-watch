package capacity

import (
	"context"
	"errors"
	"github.com/oracle/oci-go-sdk/v65/core"
)

// An empty page can still carry an opc-next-page token.
func pages[T any](ctx context.Context, fetch func(*string) ([]T, *string, error)) ([]T, error) {
	var all []T
	var page *string
	seen := map[string]bool{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		items, next, err := fetch(page)
		if err != nil {
			return nil, err
		}
		all = append(all, items...)
		token := value(next)
		if token == "" {
			return all, nil
		}
		if seen[token] {
			return nil, errors.New("repeated page")
		}
		seen[token] = true
		page = next
	}
}

func (o *OCI) images(ctx context.Context, shape string) ([]core.Image, error) {
	return pages(ctx, func(page *string) ([]core.Image, *string, error) {
		r, err := readPage(ctx, func(ctx context.Context) (core.ListImagesResponse, error) {
			return o.compute.ListImages(ctx, core.ListImagesRequest{
				CompartmentId: o.compartment, Shape: &shape, LifecycleState: core.ImageLifecycleStateAvailable, Page: page, RequestMetadata: once(),
			})
		})
		return r.Items, r.OpcNextPage, err
	})
}

func listSubnets(ctx context.Context, vcn *core.VirtualNetworkClient, compartment *string) ([]core.Subnet, error) {
	return pages(ctx, func(page *string) ([]core.Subnet, *string, error) {
		r, err := readPage(ctx, func(ctx context.Context) (core.ListSubnetsResponse, error) {
			return vcn.ListSubnets(ctx, core.ListSubnetsRequest{CompartmentId: compartment, LifecycleState: core.SubnetLifecycleStateAvailable, Page: page, RequestMetadata: once()})
		})
		return r.Items, r.OpcNextPage, err
	})
}
