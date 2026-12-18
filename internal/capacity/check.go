package capacity

import (
	"context"
	"strings"
)

type Target struct {
	Region string  `json:"region"`
	AD     string  `json:"adSuffix"`
	Shape  string  `json:"shape"`
	OCPUs  float32 `json:"ocpus"`
	Memory float32 `json:"memoryInGBs"`
}

type Row struct {
	FD     string `json:"faultDomain"`
	Status string `json:"availabilityStatus"`
	Count  *int64 `json:"availableCount"`
}

type Result struct {
	Trace *QueryTrace `json:"trace,omitempty"`
	Target
	Domains     []string    `json:"availabilityDomains,omitempty"`
	Domain      string      `json:"availabilityDomain,omitempty"`
	ShapeListed *bool       `json:"shapeListed,omitempty"`
	RequestID   string      `json:"reportRequestId,omitempty"`
	Rows        []Row       `json:"shapeAvailabilities,omitempty"`
	Outcome     string      `json:"outcome"`
	Failure     *Diagnostic `json:"error,omitempty"`
}

type Source interface {
	Domains(context.Context) ([]string, error)
	HasShape(context.Context, string, string) (bool, error)
	Faults(context.Context, string) ([]string, error)
	Report(context.Context, string, Target, []string) ([]Row, string, error)
}

// Check retains successful discovery steps even when a later operation fails.
func Check(ctx context.Context, s Source, t Target) Result {
	r := Result{Target: t, Outcome: "ERROR"}
	var err error
	r.Domains, err = s.Domains(ctx)
	if err != nil {
		r.Failure = diagnose("ListAvailabilityDomains", err)
		return r
	}
	r.Domain, r.Failure = matchDomain(r.Domains, t.AD)
	if r.Failure != nil {
		return r
	}
	ok, err := s.HasShape(ctx, r.Domain, t.Shape)
	if err != nil {
		r.Failure = diagnose("ListShapes", err)
		return r
	}
	r.ShapeListed = &ok
	if !ok {
		r.Outcome = "SHAPE_NOT_LISTED"
		return r
	}
	fds, err := s.Faults(ctx, r.Domain)
	if err != nil {
		r.Failure = diagnose("ListFaultDomains", err)
		return r
	}
	pending := map[string]bool{}
	for _, fd := range fds {
		if fd == "" || pending[fd] {
			r.Failure = invalid("ListFaultDomains", "FD 为空或重复")
			return r
		}
		pending[fd] = true
	}
	if len(fds) == 0 {
		r.Failure = invalid("ListFaultDomains", "没有返回 FD")
		return r
	}
	const op = "CreateComputeCapacityReport"
	r.Rows, r.RequestID, err = s.Report(ctx, r.Domain, t, fds)
	if err != nil {
		r.Failure = diagnose(op, err)
		return r
	}
	statuses := map[string]bool{}
	for _, row := range r.Rows {
		if !pending[row.FD] {
			r.Failure = invalid(op, "报告包含重复或未请求的 FD")
			return r
		}
		delete(pending, row.FD)
		statuses[row.Status] = true
	}
	if len(pending) > 0 {
		r.Failure = invalid(op, "报告缺少部分 FD")
		return r
	}
	switch {
	case statuses["AVAILABLE"]:
		r.Outcome = "AVAILABLE"
	case len(statuses) == 1 && statuses["OUT_OF_HOST_CAPACITY"]:
		r.Outcome = "OUT_OF_HOST_CAPACITY"
	case len(statuses) == 1 && statuses["HARDWARE_NOT_SUPPORTED"]:
		r.Outcome = "HARDWARE_NOT_SUPPORTED"
	default:
		r.Outcome = "UNKNOWN"
	}
	return r
}

func matchDomain(names []string, suffix string) (string, *Diagnostic) {
	var match string
	for _, name := range names {
		if name == suffix || strings.HasSuffix(name, ":"+suffix) {
			if match != "" {
				return "", invalid("ListAvailabilityDomains", "目标 AD 匹配多项")
			}
			match = name
		}
	}
	if match == "" {
		return "", invalid("ListAvailabilityDomains", "没有找到目标 AD")
	}
	return match, nil
}
