// Package sampledcheck benchmarks: per-sample CPU cost of the Goal-B
// Freivalds-style sampled consistency check (Make + Verify round-trip). This
// is the MEASURED figure for Goal B (design doc go/zk-research-tracks.md §2.3).
package sampledcheck

import (
	"testing"
)

// BenchmarkRoundTripPerSample measures the end-to-end CPU cost of one
// Goal-B sampled consistency check (Make + Verify round-trip) across
// b.N iterations, then reports the per-sample time. The fixture is a
// honest noised-gradient vector whose values match the production ZK
// weight tests; the statement mirrors the gnark public inputs.
func BenchmarkRoundTripPerSample(b *testing.B) {
	st := Statement{
		ModelHashBefore:   "0x1234567",
		DatasetCommitment: "0xdeadbeef",
		UpdateHash:        "0x0",
		DPEpsilon:         3.0,
		NoiseNormBound:    0.5,
	}
	// honest noised gradient vector
	noised := []float64{0.5, -0.25, 1.0, -1.5, 2.0, -0.75, 0.125, -0.5}
	s := uint64(4) // default sample count
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		c, err := Make(st, noised, s, 0)
		if err != nil {
			b.Fatalf("Make: %v", err)
		}
		if err := Verify(st, noised, c); err != nil {
			b.Fatalf("Verify: %v", err)
		}
	}
}
