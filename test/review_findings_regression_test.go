package test

import (
	"math"
	"math/big"
	"testing"

	internal "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// F6: non-finite and out-of-domain privacy parameters must not silently turn
// into a zero ledger or a passing budget check.
func TestReviewF6_InvalidPrivacyCostsRejected(t *testing.T) {
	t.Run("NaN sigma", func(t *testing.T) {
		acc := internal.NewRDPAccountant(2.0, 1e-5)
		if err := acc.RecordGaussianStepRDP(math.NaN()); err == nil {
			t.Fatal("NaN sigma was accepted")
		}
		if acc.TotalEpsilon.Sign() != 0 {
			t.Fatalf("NaN sigma recorded a nonzero ledger: %s", acc.TotalEpsilon.RatString())
		}
	})
	t.Run("underflow sigma", func(t *testing.T) {
		acc := internal.NewRDPAccountant(2.0, 1e-5)
		if err := acc.RecordGaussianStepRDP(1e-200); err == nil {
			t.Fatal("sigma whose cost overflows to infinity was accepted")
		}
	})
	t.Run("NaN config falls back", func(t *testing.T) {
		t.Setenv("MOHAWK_DP_SIGMA", "NaN")
		got := internal.LoadDPConfig().Sigma
		if math.IsNaN(got) || got <= 0 {
			t.Fatalf("NaN config accepted as sigma: %v", got)
		}
	})
	t.Run("delta zero fails closed", func(t *testing.T) {
		acc := internal.NewRDPAccountant(2.0, 0)
		acc.RecordStepRat(big.NewRat(1, 1))
		if err := acc.CheckBudget(); err == nil {
			t.Fatal("delta=0 conversion dropped the infinite term and passed the budget")
		}
	})
	t.Run("negative increment ignored", func(t *testing.T) {
		acc := internal.NewRDPAccountant(100.0, 1e-5)
		acc.RecordStepRat(big.NewRat(1, 1))
		acc.RecordStepRat(big.NewRat(-1, 1))
		if acc.TotalEpsilon.Cmp(big.NewRat(1, 1)) != 0 {
			t.Fatalf("negative cost refunded the ledger: %s", acc.TotalEpsilon.RatString())
		}
	})
}

// F7: reported active nodes must be the observed participation count; the
// small-deployment liveness floor is a separate, explicit modeling input.
func TestReviewF7_ActiveNodesAreObserved(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "5")
	agg := internal.NewAggregator(internal.Regional)
	updates := [][]float64{{1, 1, 1}}
	result, err := agg.ProcessGradientBatch(updates, 1000, internal.BatchProcessingOptions{})
	if err != nil {
		t.Fatalf("ProcessGradientBatch: %v", err)
	}
	if result.ActiveNodes != 1 {
		t.Fatalf("ActiveNodes=%d, want observed 1", result.ActiveNodes)
	}
	if result.LivenessNodes != internal.DefaultMinLivenessNodes {
		t.Fatalf("LivenessNodes=%d, want modeled floor %d", result.LivenessNodes, internal.DefaultMinLivenessNodes)
	}
}

// F9: a caller-supplied m equal to n must not retain every candidate.
func TestReviewF9_CallerCannotDisableFiltering(t *testing.T) {
	updates := [][]float64{{0}, {0}, {0}, {0}, {100}}
	mean, selected, _, err := internal.MultiKrumAggregate(updates, 1, 5)
	if err != nil {
		t.Fatalf("MultiKrumAggregate: %v", err)
	}
	if len(selected) != 4 {
		t.Fatalf("selected %d updates (%v), want the n-f cap of 4", len(selected), selected)
	}
	if math.Abs(mean[0]) > 1e-9 {
		t.Fatalf("outlier retained: aggregate mean = %v", mean)
	}
}
