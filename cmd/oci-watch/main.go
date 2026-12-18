package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"

	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/ociconfig"
)

func main() {
	ociconfig.Quiet()
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	t := ociconfig.Tokyo()
	if len(args) > 0 && args[0] == "history" {
		return runHistory(args[1:], out)
	}
	if len(args) > 0 && args[0] == "watch" {
		return runWatch(ctx, args[1:], t, os.Stdin, out)
	}
	flags := flag.NewFlagSet("check", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "输出 JSON")
	if len(args) == 0 || (args[0] != "check" && args[0] != "plan") || flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "oci-watch (check|plan) [--json] | watch --help | history --help")
		return 2
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	if args[0] == "plan" {
		return runPlan(ctx, t, out, *asJSON)
	}
	client, _, failure := ociconfig.Connect(t)
	r := capacity.Result{Target: t, Outcome: "ERROR", Failure: failure}
	if failure == nil {
		r = capacity.Check(ctx, client, t)
	}
	if *asJSON {
		if err := json.NewEncoder(out).Encode(r); err != nil {
			return 1
		}
	} else {
		printResult(out, r)
	}
	if r.Failure != nil {
		return 1
	}
	return 0
}

func printResult(w io.Writer, r capacity.Result) {
	fmt.Fprintf(w, "Region          %s\nShape           %s\nOCPUs           %g\nMemory          %g GB\n", r.Region, r.Shape, r.OCPUs, r.Memory)
	if len(r.Domains) > 0 {
		fmt.Fprintln(w, "AD list (签名请求成功)", r.Domains)
	}
	if r.Domain != "" {
		fmt.Fprintln(w, "AD             ", r.Domain)
	}
	if r.ShapeListed != nil {
		fmt.Fprintln(w, "Shape listed   ", *r.ShapeListed)
	}
	for _, row := range r.Rows {
		count := "null"
		if row.Count != nil {
			count = fmt.Sprint(*row.Count)
		}
		fmt.Fprintf(w, "%-15s %-24s availableCount=%s\n", row.FD, row.Status, count)
	}
	if r.RequestID != "" {
		fmt.Fprintln(w, "Report ID      ", r.RequestID)
	}
	fmt.Fprintln(w, "Outcome        ", r.Outcome)
	if r.Outcome == "AVAILABLE" {
		fmt.Fprintln(w, "容量快照不保证实例创建成功或免费。")
	}
	printDiagnostic(w, r.Failure)
}
func printDiagnostic(w io.Writer, d *capacity.Diagnostic) {
	if d != nil {
		fmt.Fprintln(w, d.Operation, d.Kind, d.Message)
		if d.HTTP != 0 {
			fmt.Fprintf(w, "HTTP %d %s opc-request-id=%s\n", d.HTTP, d.Code, d.RequestID)
		}
	}
}
