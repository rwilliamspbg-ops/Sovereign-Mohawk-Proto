package metrics

import (
	"math"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// TestObserveDPBudgetAndConfig exercises the production DP observability
// surface without requiring a full aggregation. Unique labels keep the test
// isolated from other metric usage in the process.
func TestObserveDPBudgetAndConfig(t *testing.T) {
	const scope, tier = "dp-metrics-test", "tier-0"

	ObserveDPBudget(scope, tier, 0.25, 2.0)
	if got := testutil.ToFloat64(dpEpsilonUsed.WithLabelValues(scope, tier)); math.Abs(got-0.25) > 1e-12 {
		t.Fatalf("epsilon used = %v, want 0.25", got)
	}
	if got := testutil.ToFloat64(dpEpsilonBudget.WithLabelValues(scope, tier)); math.Abs(got-2.0) > 1e-12 {
		t.Fatalf("epsilon budget = %v, want 2.0", got)
	}
	if got := testutil.ToFloat64(dpEpsilonRemaining.WithLabelValues(scope, tier)); math.Abs(got-1.75) > 1e-12 {
		t.Fatalf("epsilon remaining = %v, want 1.75", got)
	}

	// A recorded epsilon must not be clamped in the used metric; the
	// remaining metric is clamped at zero so violations are visible.
	ObserveDPBudget(scope, tier, 3.0, 2.0)
	if got := testutil.ToFloat64(dpEpsilonUsed.WithLabelValues(scope, tier)); math.Abs(got-3.0) > 1e-12 {
		t.Fatalf("epsilon used = %v, want 3.0", got)
	}
	if got := testutil.ToFloat64(dpEpsilonRemaining.WithLabelValues(scope, tier)); got != 0 {
		t.Fatalf("epsilon remaining = %v, want 0", got)
	}

	ObserveDPConfig(scope, 1.5, 0.5, 0.1)
	if got := testutil.ToFloat64(dpNoiseMultiplier.WithLabelValues(scope)); math.Abs(got-1.5) > 1e-12 {
		t.Fatalf("noise multiplier = %v, want 1.5", got)
	}
	if got := testutil.ToFloat64(dpSensitivity.WithLabelValues(scope)); math.Abs(got-0.5) > 1e-12 {
		t.Fatalf("sensitivity = %v, want 0.5", got)
	}
	if got := testutil.ToFloat64(dpSamplingRate.WithLabelValues(scope)); math.Abs(got-0.1) > 1e-12 {
		t.Fatalf("sampling rate = %v, want 0.1", got)
	}

	ObserveDPSteps(scope, tier, "ok")
	if got := testutil.ToFloat64(dpStepsTotal.WithLabelValues(scope, tier, "ok")); got != 1 {
		t.Fatalf("dp steps = %v, want 1", got)
	}

	ObserveDPBudgetExhausted(scope, tier)
	if got := testutil.ToFloat64(dpBudgetExhaustedTotal.WithLabelValues(scope, tier)); got != 1 {
		t.Fatalf("budget exhausted = %v, want 1", got)
	}
}
