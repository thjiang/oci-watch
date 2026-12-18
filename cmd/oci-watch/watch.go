package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"os"

	"strings"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/ociconfig"
	"oci-watch/internal/watch"
)

// Configure only this CLI process, before constructing SDK clients.
func proxyMode(raw string) error {
	if raw == "env" {
		return nil
	}
	if raw == "direct" {
		raw = ""
	} else {
		if err := capacity.ValidateProxy(raw); err != nil {
			return err
		}
	}
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy"} {
		if err := os.Setenv(name, raw); err != nil {
			return err
		}
	}
	for _, name := range []string{"NO_PROXY", "no_proxy"} {
		if err := os.Unsetenv(name); err != nil {
			return err
		}
	}
	return nil
}

func runWatch(parent context.Context, args []string, t capacity.Target, in io.Reader, out io.Writer) (code int) {
	fs := flag.NewFlagSet("watch", flag.ContinueOnError)
	var opt watch.Options
	fs.DurationVar(&opt.Interval, "interval", time.Minute, "每轮完成后的间隔，1s 至 24h")
	fs.IntVar(&opt.Count, "count", 0, "完成多少轮后退出，0 表示持续运行")
	jsonMode := fs.Bool("json", false, "每行一个 JSON 事件")
	archive := fs.String("history", "", "保存事件到新文件（NDJSON，禁止覆盖）")
	proxy := fs.String("proxy", "env", "env、direct 或 http://127.0.0.1:7897")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || !opt.Valid() {
		fmt.Fprintln(os.Stderr, "请检查 --interval (1s~24h) 和 --count (>=0)")
		return 2
	}
	if proxyMode(*proxy) != nil {
		fmt.Fprintln(os.Stderr, "代理配置无效，请使用 env、direct 或不含凭证的代理 URL（含端口）")
		return 2
	}
	var logFile *os.File
	if *archive != "" {
		f, err := os.OpenFile(*archive, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, "无法新建历史文件，请检查目录权限并使用未占用的文件名")
			return 1
		}
		logFile = f
		defer func() {
			if f.Close() != nil {
				fmt.Fprintln(os.Stderr, "关闭历史文件失败")
				code = 1
			}
		}()
	}
	emit := func(e watch.Event) error {
		if logFile != nil {
			if err := printEvent(logFile, e, true); err != nil {
				fmt.Fprintln(os.Stderr, "历史文件写入失败")
				return err
			}
		}
		return printEvent(out, e, *jsonMode)
	}
	client, _, failure := ociconfig.Connect(t)
	if failure != nil {
		_ = emit(watch.Event{Type: "stopped", Time: time.Now().UTC(), Reason: "config", Result: &capacity.Result{Target: t, Outcome: "ERROR", Failure: failure}})
		return 1
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	commands := make(chan watch.Command)
	go readCommands(ctx, in, commands)
	if !*jsonMode {
		mode := *proxy
		if mode != "env" && mode != "direct" {
			mode = "explicit"
		}
		fmt.Fprintf(out, "OCI Watch  %s  %s  %g OCPUs / %g GB  interval=%s  proxy=%s\n输入 p 暂停、r 恢复、q 退出，按回车确认。Ctrl+C 可停止。\n", t.Region, t.Shape, t.OCPUs, t.Memory, opt.Interval, mode)
	}
	err := watch.Run(ctx, opt, commands, func(c context.Context) capacity.Result { return capacity.Check(c, client, t) }, emit)
	if err != nil {
		return 1
	}
	return 0
}

func readCommands(ctx context.Context, in io.Reader, ch chan<- watch.Command) {
	defer close(ch)
	s := bufio.NewScanner(in)
	for s.Scan() {
		var cmd watch.Command
		switch strings.ToLower(strings.TrimSpace(s.Text())) {
		case "p", "pause":
			cmd = watch.Pause
		case "r", "resume":
			cmd = watch.Resume
		case "q", "stop", "quit":
			cmd = watch.Stop
		default:
			continue
		}
		select {
		case <-ctx.Done():
			return
		case ch <- cmd:
		}
		if cmd == watch.Stop {
			return
		}
	}
}

func printEvent(w io.Writer, e watch.Event, jsonMode bool) error {
	if jsonMode {
		// A watch stream may be archived. Omit tenant-specific AD names.
		if e.Result != nil {
			snapshot := *e.Result
			snapshot.Domains = nil
			snapshot.Domain = ""
			e.Result = &snapshot
		}
		return json.NewEncoder(w).Encode(e)
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s  #%d %s", e.Time.Local().Format(time.RFC3339), e.Round, e.Type)
	if e.Reason != "" {
		fmt.Fprintf(&b, " %s", e.Reason)
	}
	if e.Changed {
		b.WriteString("  状态变化")
	}
	if e.Result != nil {
		fmt.Fprintf(&b, "  %s", e.Result.Outcome)
		for _, row := range e.Result.Rows {
			fmt.Fprintf(&b, "  %s=%s", row.FD, row.Status)
		}
	}
	if e.Next != "" {
		fmt.Fprintf(&b, "  下次 %s 后", e.Next)
	}
	b.WriteByte('\n')
	if e.Result != nil {
		printDiagnostic(&b, e.Result.Failure)
	}
	if len(e.Available) > 0 {
		fmt.Fprintf(&b, "\a容量可用：%s（仅通知，未申请实例）\n", strings.Join(e.Available, ", "))
	}
	_, err := b.WriteTo(w)
	return err
}
