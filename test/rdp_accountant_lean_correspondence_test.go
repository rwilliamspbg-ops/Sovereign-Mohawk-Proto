package test

import (
	"encoding/json"
	"math/big"
	"os"
	"testing"

	internal "github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal"
)

// correspondenceVectorsPath is the generated Go <-> Lean vector file, written by
// proofs/CorrespondenceVectors.lean and drift-gated by
// scripts/ci/check_correspondence_vectors.py. It is resolved relative to the
// package directory (a Go test's working directory).
const correspondenceVectorsPath = "../proofs/correspondence_vectors.json"

// loadCorrespondenceVectors reads the generated vector JSON. A missing file
// returns nil so each subtest falls back to its hard-coded pinned value; a
// malformed file is fatal, because silently ignoring it would hide drift.
func loadCorrespondenceVectors(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(correspondenceVectorsPath)
	if err != nil {
		return nil
	}
	var vectors map[string]string
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatalf("parse %s: %v", correspondenceVectorsPath, err)
	}
	return vectors
}

// vectorRat returns the value of a Lean-emitted rational vector as a *big.Rat.
// When the vector file is absent or the key is missing it returns fallback; when
// present it must equal fallback (proving the generated file covers the pinned
// value) and the generated value is returned.
func vectorRat(t *testing.T, vectors map[string]string, key string, fallback *big.Rat) *big.Rat {
	t.Helper()
	if vectors == nil {
		return fallback
	}
	raw, ok := vectors[key]
	if !ok {
		t.Logf("vector %s absent from %s; using pinned fallback", key, correspondenceVectorsPath)
		return fallback
	}
	got, ok := new(big.Rat).SetString(raw)
	if !ok {
		t.Fatalf("vector %s = %q is not a rational literal", key, raw)
	}
	if got.Cmp(fallback) != 0 {
		t.Fatalf("vector %s = %s disagrees with the pinned fallback %s", key, got.RatString(), fallback.RatString())
	}
	return got
}

// TestRDPAccountantLeanCorrespondence checks RDPAccountant.TotalEpsilon
// against outputs independently computed from the Lean spec (composeRDP in
// proofs/Specification/Privacy.lean) via `#eval` on the same inputs. Both
// sides use exact rational arithmetic (Lean's ℚ, Go's *big.Rat), so the
// correspondence is checked for exact equality, not approximation — see
// proofs/Refinement/RDPAccountant.lean for the full documented
// correspondence, including the (ε, δ)-DP conversion gap this test does not
// cover (CheckBudget applies a conversion the Lean spec does not model).
//
// The same values are now also emitted from Lean into
// proofs/correspondence_vectors.json; when that file is present its value is
// authoritative and is cross-checked against the pinned fallback below, so a
// spec change that moves a value fails this test (and
// scripts/ci/check_correspondence_vectors.py) instead of drifting silently.
func TestRDPAccountantLeanCorrespondence(t *testing.T) {
	vectors := loadCorrespondenceVectors(t)

	t.Run("flat_list_matches_composeRDP", func(t *testing.T) {
		// composeRDP [1/10, 3/20, 7/100, 1/5] = 13/25 (Lean #eval).
		acc := internal.NewRDPAccountant(1000.0, 1e-5)
		acc.RecordStepRat(big.NewRat(1, 10))
		acc.RecordStepRat(big.NewRat(3, 20))
		acc.RecordStepRat(big.NewRat(7, 100))
		acc.RecordStepRat(big.NewRat(1, 5))

		want := vectorRat(t, vectors, "composeRDP.flat", big.NewRat(13, 25))
		if acc.TotalEpsilon.Cmp(want) != 0 {
			t.Fatalf("TotalEpsilon = %s, want %s (Lean composeRDP value)", acc.TotalEpsilon.RatString(), want.RatString())
		}
	})

	t.Run("shard_split_matches_flat_composeRDP", func(t *testing.T) {
		// Same four steps as above, grouped into two shards instead of one
		// flat sequence. composeRDP_append / accountant_impl_append prove
		// composition doesn't care how the list is split; this checks Go's
		// per-shard ledger agrees empirically: total is still 13/25.
		acc := internal.NewRDPAccountant(1000.0, 1e-5)
		acc.RecordShardStepRat("shard-a", big.NewRat(1, 10))
		acc.RecordShardStepRat("shard-a", big.NewRat(3, 20))
		acc.RecordShardStepRat("shard-b", big.NewRat(7, 100))
		acc.RecordShardStepRat("shard-b", big.NewRat(1, 5))

		want := vectorRat(t, vectors, "composeRDP.shard_split_total", big.NewRat(13, 25))
		if acc.TotalEpsilon.Cmp(want) != 0 {
			t.Fatalf("TotalEpsilon = %s, want %s (Lean composeRDP value)", acc.TotalEpsilon.RatString(), want.RatString())
		}

		// 1/10 + 3/20 = 5/20 = 1/4.
		wantShardA := vectorRat(t, vectors, "composeRDP.shard_a", big.NewRat(1, 4))
		if got := acc.GetShardEpsilonRat("shard-a"); got.Cmp(wantShardA) != 0 {
			t.Fatalf("shard-a epsilon = %s, want %s", got.RatString(), wantShardA.RatString())
		}
	})

	t.Run("gaussian_step_matches_gaussianStepRDP", func(t *testing.T) {
		// gaussianStepRDP 10 2 = 10/(2*2*2) = 5/4 (Lean #eval); Go's fixed
		// Alpha is 10.0 (set in NewRDPAccountant), matching Lean's alpha=10
		// input here. 1.25 is exactly representable in float64, so the
		// float64->big.Rat conversion in RecordStep is exact.
		acc := internal.NewRDPAccountant(1000.0, 1e-5)
		if err := acc.RecordGaussianStepRDP(2.0); err != nil {
			t.Fatalf("RecordGaussianStepRDP failed: %v", err)
		}

		want := vectorRat(t, vectors, "gaussianStepRDP.alpha10_sigma2", big.NewRat(5, 4))
		if acc.TotalEpsilon.Cmp(want) != 0 {
			t.Fatalf("TotalEpsilon = %s, want %s (Lean gaussianStepRDP value)", acc.TotalEpsilon.RatString(), want.RatString())
		}
	})

	t.Run("empty_ledger_matches_composeRDP_nil", func(t *testing.T) {
		// composeRDP [] = 0 (Lean #eval).
		acc := internal.NewRDPAccountant(1000.0, 1e-5)
		if acc.TotalEpsilon.Sign() != 0 {
			t.Fatalf("TotalEpsilon = %s, want 0 (Lean composeRDP [] value)", acc.TotalEpsilon.RatString())
		}
		want := vectorRat(t, vectors, "composeRDP.empty", big.NewRat(0, 1))
		if acc.TotalEpsilon.Cmp(want) != 0 {
			t.Fatalf("TotalEpsilon = %s, want %s (Lean composeRDP [] value)", acc.TotalEpsilon.RatString(), want.RatString())
		}
	})
}
