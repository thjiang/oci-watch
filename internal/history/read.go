package history

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"oci-watch/internal/watch"
)

type Page struct {
	Partial     bool          `json:"partial,omitempty"`
	Unavailable int           `json:"unavailable"`
	Total       int           `json:"total"`
	Ready       int           `json:"ready"`
	Failed      int           `json:"failed"`
	Samples     []watch.Event `json:"samples"`
}

func Read(in io.Reader, limit int, available bool) (Page, error) {
	filter := ""
	if available {
		filter = "AVAILABLE"
	}
	return read(in, limit, filter, false)
}

func ReadFiltered(in io.Reader, limit int, filter string) (Page, error) {
	return read(in, limit, filter, true)
}

func read(in io.Reader, limit int, filter string, recoverTail bool) (Page, error) {
	if filter != "" && filter != "AVAILABLE" && filter != "ERROR" {
		return Page{}, fmt.Errorf("无效的筛选条件")
	}
	if limit < 1 || limit > 10000 {
		return Page{}, fmt.Errorf("无效的记录条数")
	}
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 1024*1024)
	partial := false
	if recoverTail {
		// Only tolerate an incomplete final JSON object without a newline.
		scanner.Split(func(data []byte, eof bool) (int, []byte, error) {
			if eof && !bytes.Contains(data, []byte{'\n'}) && bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) && !json.Valid(data) {
				partial = true
				return len(data), nil, nil
			}
			return bufio.ScanLines(data, eof)
		})
	}
	// Keep only the last matching samples, even for long-running watches.
	recent := make([]watch.Event, limit)
	var line, total, ready, failed, unavailable, matched int
	for scanner.Scan() {
		line++
		var e watch.Event
		invalid := fmt.Errorf("第 %d 行不是有效的监控事件", line)
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.Time.IsZero() {
			return Page{}, invalid
		}
		switch e.Type {
		case "started", "paused", "resumed", "stopped":
			continue
		case "sample":
			if e.Result == nil || e.Result.Outcome == "" {
				return Page{}, invalid
			}
		default:
			return Page{}, invalid
		}
		total++
		switch e.Result.Outcome {
		case "AVAILABLE":
			ready++
		case "OUT_OF_HOST_CAPACITY":
			unavailable++
		case "ERROR":
			failed++
		}
		if filter != "" && e.Result.Outcome != filter {
			continue
		}
		recent[matched%limit] = e
		matched++
	}
	if scanner.Err() != nil {
		return Page{}, fmt.Errorf("读取第 %d 行失败，请检查文件或单行大小", line+1)
	}

	samples := make([]watch.Event, 0, min(matched, limit))
	for i := max(0, matched-limit); i < matched; i++ {
		samples = append(samples, recent[i%limit])
	}
	return Page{Partial: partial, Total: total, Ready: ready, Failed: failed, Unavailable: unavailable, Samples: samples}, nil
}
