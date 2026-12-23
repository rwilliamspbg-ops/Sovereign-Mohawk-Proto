package internal

import (
	"errors"
	"fmt"
	"math"
)

// errNonFiniteMeanInput reports a NaN/±Inf component in an update passed to
// SimpleAggregateMean. The function is fail-closed on non-finite input: a NaN
// would otherwise propagate into every component and be published as the
// round aggregate. The RPC path's Multi-Krum rejection already prevents the
// mean fallback from seeing non-finite gradients; this makes the pure core's
// contract explicit and matches the Lean oracle.
var errNonFiniteMeanInput = errors.New("aggregation: non-finite update component")

// ToleranceDerivation is the pure Byzantine-tolerance derivation performed by
// the committee-bounded aggregation path (RPCHandler.aggregateCommittee).
//
// The configured tolerance is floor(toleranceFrac * n); if that f cannot
// satisfy Multi-Krum's n > 2f+2 precondition it is decremented one at a time
// while f > 0 and n <= 2f+2. When the configured f had to be reduced the
// committee path rejects the round rather than publish an aggregate with a
// weaker guard, which is what Adjusted reports.
type ToleranceDerivation struct {
	ConfiguredF int
	F           int
	Adjusted    bool
}

// DeriveByzantineF reproduces the tolerance derivation in
// RPCHandler.aggregateCommittee exactly: the same float64 multiplication and
// truncation toward zero, and the same downward loop. It is pure (no handler,
// no clock, no I/O) so the Lean oracle can differential-test the wrapper's f
// derivation against the Go core.
func DeriveByzantineF(n int, toleranceFrac float64) ToleranceDerivation {
	configuredF := int(toleranceFrac * float64(n))
	f := configuredF
	for f > 0 && n <= 2*f+2 {
		f--
	}
	return ToleranceDerivation{ConfiguredF: configuredF, F: f, Adjusted: f != configuredF}
}

// SimpleAggregateMean computes the elementwise mean exactly as
// RPCHandler.simpleAggregate does: every addend is pre-divided by the number of
// updates and accumulated per component in input order (no Kahan summation, no
// pairwise or scaled accumulation). The result slice is fresh; the inputs are
// not modified.
//
// Preconditions (all enforced, never panicking): at least one update, all
// updates rectangular (same dimension), and the RPC path's finiteness
// guarantee — the non-finite/overflow rejection in the Multi-Krum path means a
// plain-mean fallback never sees NaN/Inf components. Non-finite inputs are
// therefore not part of this function's contract; callers that must accept
// arbitrary bytes should validate first (the RPC layer does).
func SimpleAggregateMean(updates [][]float64) ([]float64, error) {
	if len(updates) == 0 {
		return nil, fmt.Errorf("aggregation: simple mean requires at least one update")
	}
	dim := len(updates[0])
	for i, u := range updates {
		if len(u) != dim {
			return nil, fmt.Errorf("aggregation: update %d has dimension %d, want %d", i, len(u), dim)
		}
	}
	for i, u := range updates {
		for j, val := range u {
			if math.IsNaN(val) || math.IsInf(val, 0) {
				return nil, fmt.Errorf("%w: update %d component %d", errNonFiniteMeanInput, i, j)
			}
		}
	}
	mean := make([]float64, dim)
	n := float64(len(updates))
	for _, u := range updates {
		for i, val := range u {
			mean[i] += val / n
		}
	}
	return mean, nil
}

// MeanBits returns the bit patterns of mean (helper for tests/differential
// reporting); it does not validate.
func MeanBits(mean []float64) []uint64 {
	out := make([]uint64, len(mean))
	for i, v := range mean {
		out[i] = math.Float64bits(v)
	}
	return out
}
