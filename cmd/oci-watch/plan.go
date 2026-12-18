package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"oci-watch/internal/capacity"
	"oci-watch/internal/ociconfig"
)

func runPlan(ctx context.Context, t capacity.Target, out io.Writer, jsonMode bool) int {
	p := capacity.October(t)
	file, err := os.Open("config/october_authorized_keys.pub")
	if err != nil {
		p.Fail(&capacity.Diagnostic{Operation: "SSH", Kind: "CONFIG", Message: "无法打开 config/october_authorized_keys.pub"})
		return writePlan(out, p, jsonMode)
	}
	count, ok := keys(file)
	file.Close()
	p.ValidateLocal(count, ok)
	if p.Outcome == "BLOCKED" {
		return writePlan(out, p, jsonMode)
	}
	client, provider, d := ociconfig.Connect(t)
	if d != nil {
		p.Fail(d)
	} else {
		p.Inspect(ctx, client, provider, os.Getenv("OCI_WATCH_SUBNET_ID"))
	}
	return writePlan(out, p, jsonMode)
}

func keys(r io.Reader) (int, bool) { lines, ok := ociconfig.AuthorizedKeys(r); return len(lines), ok }

func writePlan(w io.Writer, p capacity.Plan, jsonMode bool) int {
	if jsonMode {
		if err := json.NewEncoder(w).Encode(p); err != nil {
			return 1
		}
	} else {
		image := p.Image
		if image == "" {
			image = "未检查"
			if p.Failure != nil && p.Failure.Operation == "ListImages" {
				image = "查询失败"
			}
			for _, finding := range p.Findings {
				if finding.Check == "image" {
					image = "未匹配"
				}
			}
		}
		fmt.Fprintf(w, "Instance Plan   DRY RUN (只读)\nName            %s\nRegion          %s\nAD suffix       %s\nAD              %s\nShape           %s (%g OCPUs / %g GB)\nOS              %s\nImage           %s\nPublic IPv4     %s\nIPv6            %s\nSSH keys        %d\nBoot volume     %d GB / %d VPUs/GB\n", p.Name, p.Region, p.AD, p.Domain, p.Shape, p.OCPUs, p.Memory, p.OS, image, p.PublicIPv4, p.IPv6, p.Keys, p.Disk, p.VPU)
		for _, f := range p.Findings {
			if f.Check == "subnet" {
				fmt.Fprintln(w, "Eligible subnets", p.Subnets)
			}
			fmt.Fprintf(w, "%-15s %-8s %s\n", f.Check, f.Status, f.Detail)
		}
		printDiagnostic(w, p.Failure)
		fmt.Fprintln(w, "Outcome        ", p.Outcome)
	}
	if p.Outcome == "BLOCKED" || p.Failure != nil {
		return 1
	}
	return 0
}
