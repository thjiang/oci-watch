package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"oci-watch/internal/history"
)

func runHistory(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintln(fs.Output(), "oci-watch history [选项] <NDJSON 文件>"); fs.PrintDefaults() }
	limit := fs.Int("limit", 20, "最近匹配的采样数，1 至 10000")
	available := fs.Bool("available", false, "只看容量可用的采样（包括连续可用）")
	asJSON := fs.Bool("json", false, "输出 NDJSON 采样")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 1 || *limit < 1 || *limit > 10000 {
		fs.Usage()
		return 2
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "无法打开历史文件")
		return 1
	}
	defer f.Close()
	if err := showHistory(f, out, *limit, *available, *asJSON); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func showHistory(in io.Reader, out io.Writer, limit int, available, asJSON bool) error {
	page, err := history.Read(in, limit, available)
	if err != nil {
		return err
	}
	if !asJSON {
		if _, err := fmt.Fprintf(out, "共 %d 轮，可用 %d 轮，失败 %d 轮，显示最近 %d 轮匹配记录\n", page.Total, page.Ready, page.Failed, len(page.Samples)); err != nil {
			return err
		}
	}
	for _, e := range page.Samples {
		if asJSON {
			if err := printEvent(out, e, true); err != nil {
				return err
			}
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s  #%d  %s", e.Time.Local().Format("2006-01-02 15:04:05 -0700"), e.Round, e.Result.Outcome)
		for _, row := range e.Result.Rows {
			fmt.Fprintf(&b, "  %s=%s", row.FD, row.Status)
		}
		if len(e.Available) > 0 {
			fmt.Fprintf(&b, "  当时提醒 %s", strings.Join(e.Available, ", "))
		}
		if d := e.Result.Failure; d != nil {
			fmt.Fprintf(&b, "  %s %s", d.Operation, d.Kind)
		}
		if _, err := fmt.Fprintln(out, b.String()); err != nil {
			return err
		}
	}
	return nil
}
