package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

func TestHistory(t *testing.T) {
	var in, out bytes.Buffer
	for i, status := range []string{"AVAILABLE", "ERROR", "AVAILABLE", "AVAILABLE", "UNKNOWN"} {
		e := watch.Event{Time: time.Now(), Round: i + 1, Type: "sample", Result: &capacity.Result{Outcome: status, Domain: "private"}}
		if i == 2 {
			e.Available = []string{"FD1"}
		}
		if err := printEvent(&in, e, true); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(t.TempDir(), "test.ndjson")
	if err := os.WriteFile(path, in.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if run([]string{"history", "--available", "--limit", "2", path}, &out) != 0 {
		t.Fatal("history")
	}
	s := out.String()
	if !strings.Contains(s, "共 5 轮，可用 3 轮，失败 1 轮") || !strings.Contains(s, "#3  AVAILABLE  当时提醒 FD1\n") || !strings.Contains(s, "#4  AVAILABLE") || strings.ContainsAny(s, "\a") || strings.Contains(s, "#1") {
		t.Fatal(s)
	}
	out.Reset()
	if run([]string{"history", "--json", path}, &out) != 0 || out.String() != in.String() {
		t.Fatal(out.String())
	}
	if err := showHistory(strings.NewReader(in.String()+"{"), &out, 1, false, false); err == nil || !strings.Contains(err.Error(), "6") {
		t.Fatal(err)
	}
	if run([]string{"history", "--limit", "0", path}, &out) != 2 {
		t.Fatal("invalid limit")
	}
}

func TestWatchArchive(t *testing.T) {
	t.Setenv("OCI_CONFIG_FILE", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("TF_VAR_region", "blocked")
	path := filepath.Join(t.TempDir(), "session.ndjson")
	var out bytes.Buffer
	args := []string{"watch", "--history", path}
	if run(args, &out) != 1 {
		t.Fatal("expected config error")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(data, []byte(`"reason":"config"`)) {
		t.Fatal(err, string(data))
	}
	if run(args, &out) != 1 {
		t.Fatal("existing file")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, after) {
		t.Fatal("archive modified")
	}
}
