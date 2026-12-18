package bridge

import "testing"

func TestProbe(t *testing.T) {
	calls := 0
	s := Service{Emit: func(name string, args ...any) bool {
		calls++
		if name != SampleEvent || len(args) != 1 || args[0] != calls {
			t.Fatalf("%s %v", name, args)
		}
		return false
	}}
	for n := 1; n <= 3; n++ {
		if s.Probe(n) != n || calls != n {
			t.Fatal(n, calls)
		}
	}
}
