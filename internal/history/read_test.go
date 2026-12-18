package history

import (
	"strings"
	"testing"
)

func TestFilterBeforeLimit(t *testing.T) {
	sample := func(status string) string {
		return `{"time":"2026-12-18T01:23:45Z","type":"sample","result":{"outcome":"` + status + `"}}` + "\n"
	}
	input := sample("ERROR") + sample("UNKNOWN") + sample("AVAILABLE") + strings.Repeat(sample("OUT_OF_HOST_CAPACITY"), 101)
	page, err := ReadFiltered(strings.NewReader(input), 100, "ERROR")
	if err != nil || page.Total != 104 || page.Ready != 1 || page.Failed != 1 || page.Unavailable != 101 || len(page.Samples) != 1 || page.Samples[0].Result.Outcome != "ERROR" {
		t.Fatalf("unexpected history: %+v, %v", page, err)
	}
}

func TestDesktopTruncatedTail(t *testing.T) {
	data := `{"time":"2026-12-18T01:23:45Z","type":"sample","result":{"outcome":"AVAILABLE"}}` + "\n" + `{"time":`
	page, err := ReadFiltered(strings.NewReader(data), 100, "")
	if err != nil || !page.Partial || page.Ready != 1 {
		t.Fatal(page, err)
	}
	if _, err := ReadFiltered(strings.NewReader(data+"\n"), 100, ""); err == nil {
		t.Fatal("ignored broken complete line")
	}
	if _, err := Read(strings.NewReader(data), 100, false); err == nil {
		t.Fatal("CLI must remain strict")
	}
}
