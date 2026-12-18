// Package bridge provides the local desktop communication check.
package bridge

//go:generate go run ./generate

const SampleEvent = "oci-watch:demo-sample"

type Service struct {
	Emit func(string, ...any) bool
}

// Probe sends the same sequence number via independent event and reply paths.
func (s *Service) Probe(sequence int) int {
	s.Emit(SampleEvent, sequence)
	return sequence
}
