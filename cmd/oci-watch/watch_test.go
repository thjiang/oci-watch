package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"oci-watch/internal/capacity"
	"oci-watch/internal/watch"
)

func TestWatchCommands(t *testing.T) {
	ch := make(chan watch.Command, 3)
	readCommands(t.Context(), strings.NewReader("p\nresume\nq\n"), ch)
	for _, want := range []watch.Command{watch.Pause, watch.Resume, watch.Stop} {
		if got := <-ch; got != want {
			t.Fatal(got)
		}
	}
}
func TestWatchEvent(t *testing.T) {
	var b bytes.Buffer
	e := watch.Event{Type: "sample", Result: &capacity.Result{Domain: "hidden", Domains: []string{"hidden"}}, Available: []string{"FD1"}}
	if err := printEvent(&b, e, true); err != nil || !json.Valid(b.Bytes()) || strings.Contains(b.String(), "hidden") || bytes.Contains(b.Bytes(), []byte{7}) {
		t.Fatal(b.String())
	}
	b.Reset()
	if err := printEvent(&b, e, false); err != nil || !strings.Contains(b.String(), "容量可用") {
		t.Fatal(b.String())
	}
}
func TestProxy(t *testing.T) {
	for _, name := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(name, "test")
	}
	if proxyMode("http://user:pass@localhost:1234") == nil {
		t.Fatal("accepted credentials")
	}
	if proxyMode("env") != nil || os.Getenv("HTTPS_PROXY") != "test" {
		t.Fatal("env")
	}
	if proxyMode("http://localhost:7897") != nil || os.Getenv("https_proxy") != "http://localhost:7897" || os.Getenv("NO_PROXY") != "" {
		t.Fatal("explicit")
	}
	if proxyMode("direct") != nil || os.Getenv("HTTPS_PROXY") != "" {
		t.Fatal("direct")
	}
}
