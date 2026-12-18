package main

import (
	"bytes"
	"strings"
	"testing"

	"oci-watch/internal/capacity"
)

func TestOutput(t *testing.T) {
	zero := int64(0)
	r := capacity.Result{Outcome: "UNKNOWN", Rows: []capacity.Row{
		{FD: "FD-A", Status: "NEW"},
		{FD: "FD-B", Status: "OUT_OF_HOST_CAPACITY", Count: &zero},
	}}
	var buf bytes.Buffer
	printResult(&buf, r)
	for _, s := range []string{"FD-A", "NEW", "availableCount=null", "FD-B", "availableCount=0", "UNKNOWN"} {
		if !strings.Contains(buf.String(), s) {
			t.Fatal(buf.String())
		}
	}
}
