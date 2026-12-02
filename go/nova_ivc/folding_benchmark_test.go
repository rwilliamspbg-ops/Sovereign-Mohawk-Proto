// Package nova_ivc_test holds the benchmark placeholder for Goal D.
//
// Honest-labelling rule (Goal D): until a measurement exists, the only value
// this placeholder ever prints is ErrNotMeasured. No number — not even an
// estimate — is reported. Cite go/zk-research-tracks.md Goal D for the
// measurement surface this placeholder is waiting to fill.
package nova_ivc

import (
	"fmt"
	"testing"
)

// BenchmarkSchemeProve is a placeholder, not a measurement. It records the
// invariant that the Nova/IVC prover does not exist yet: it fails via
// ErrNotMeasured on every call.
func BenchmarkSchemeProve(b *testing.B) {
	s := &Scheme{Arity: 7}
	for i := 0; i < b.N; i++ {
		if _, err := s.Prove(Step{}); err != ErrNotMeasured {
			b.Fatalf("unexpected error: %v", err)
		}
	}
}

// BenchRow prints the measurement surface the final artifact must fill. Every
// row is honoured as NOT-YET-MEASURED; no number is reported here.
func BenchRow(name string, v interface{}) {
	fmt.Printf("benchmark status: NOT-YET-MEASURED | %s = %v\n", name, v)
}
