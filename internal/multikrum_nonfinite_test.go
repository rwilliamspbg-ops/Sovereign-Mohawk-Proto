package internal

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

// finiteCluster is a well-conditioned finite batch: five honest gradients
// clustered near 2^100 (powers of two, so every squared distance and score is
// exact in binary64) plus one far outlier at 2^103. n=6 f=1 m=3 selects the
// three closest candidates {2,1,0}; the outlier is never selected, which makes
// it the right place to put a non-finite component when testing that rejection
// is global rather than selection-dependent.
func finiteCluster() [][]float64 {
	c := math.Ldexp(1, 100)
	d := math.Ldexp(1, 90)
	return [][]float64{
		{c - 2*d},
		{c - d},
		{c},
		{c + 2*d},
		{c + 5*d},
		{math.Ldexp(1, 103)},
	}
}

// finiteDim3 is a dimension-3 batch for component-level cases.
func finiteDim3() [][]float64 {
	return [][]float64{
		{0, 0, 0}, {1, 1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 4}, {100, 100, 100},
	}
}

// TestMultiKrumSelect_NonFiniteGradientRejected is the primary negative control
// for the fix: any NaN or +/-Inf component in ANY gradient -- including one in a
// candidate that could never be selected, and one in a candidate that would be
// selected -- is rejected before any distance or score is computed, with a clear
// error naming the gradient and component and no partial results. The finite
// control on the same batch proves the rejection is caused by the non-finite
// value, not by the batch.
func TestMultiKrumSelect_NonFiniteGradientRejected(t *testing.T) {
	base := finiteCluster()
	dim3 := finiteDim3()

	cases := []struct {
		name      string
		updates   [][]float64
		gradient  int
		component int
		value     float64
	}{
		{"nan_in_unselected_outlier", base, 5, 0, math.NaN()},
		{"nan_in_would_be_selected_candidate", base, 1, 0, math.NaN()},
		{"nan_in_first_gradient", base, 0, 0, math.NaN()},
		{"pos_inf_in_unselected_outlier", base, 5, 0, math.Inf(1)},
		{"neg_inf_in_would_be_selected_candidate", base, 2, 0, math.Inf(-1)},
		{"nan_in_middle_component_dim3", dim3, 4, 2, math.NaN()},
		{"pos_inf_in_middle_component_dim3", dim3, 0, 1, math.Inf(1)},
		{"neg_inf_in_last_component_dim3", dim3, 3, 2, math.Inf(-1)},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			updates := make([][]float64, len(tc.updates))
			for i := range tc.updates {
				updates[i] = append([]float64(nil), tc.updates[i]...)
			}
			updates[tc.gradient][tc.component] = tc.value

			selected, scores, err := MultiKrumSelect(updates, 1, 3)
			if err == nil {
				t.Fatalf("MultiKrumSelect accepted a %s at gradient %d component %d (selected %v, scores %v); non-finite inputs must be rejected before scoring",
					nonFiniteName(tc.value), tc.gradient, tc.component, selected, scores)
			}
			if !errors.Is(err, errNonFiniteGradient) {
				t.Fatalf("error = %v, want errors.Is(err, errNonFiniteGradient)", err)
			}
			if selected != nil || scores != nil {
				t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
			}
			want := "gradient " + strconv.Itoa(tc.gradient) + " component " + strconv.Itoa(tc.component) + " is " + nonFiniteName(tc.value)
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not identify %q", err.Error(), want)
			}
			if !strings.Contains(err.Error(), "refusing to score non-finite updates") {
				t.Errorf("error %q lacks the refusing-to-score explanation", err.Error())
			}
		})
	}

	// Finite control: the untouched batch must still work, so the rejection
	// above is attributable to the injected non-finite value.
	if _, _, err := MultiKrumSelect(base, 1, 3); err != nil {
		t.Fatalf("finite control batch rejected: %v", err)
	}
	if _, _, err := MultiKrumSelect(dim3, 1, 3); err != nil {
		t.Fatalf("finite dim3 control batch rejected: %v", err)
	}
}

// nonFiniteName renders a non-finite float the way the error message does.
func nonFiniteName(v float64) string {
	switch {
	case math.IsNaN(v):
		return "NaN"
	case math.IsInf(v, 1):
		return "+Inf"
	case math.IsInf(v, -1):
		return "-Inf"
	}
	return "finite"
}

// TestMultiKrumSelect_OverflowRejected checks the second half of the fix:
// finite inputs whose squared distance or score sum is not representable are
// rejected with a distinct sentinel, and squaredL2 itself no longer saturates.
// The large-but-finite control proves the boundary is at overflow, not at size.
func TestMultiKrumSelect_OverflowRejected(t *testing.T) {
	cases := []struct {
		name                 string
		updates              [][]float64
		f, m                 int
		want                 error
		wantPairA, wantPairB int // -1 when the error is not a pairwise-distance error
		wantCandidate        int // -1 when the error is not a score error
	}{
		{
			name:    "pairwise_distance_overflow",
			updates: [][]float64{{0}, {1.5e154}, {-1.5e154}, {1e153}},
			f:       0, m: 2,
			want:          errDistanceOverflow,
			wantPairA:     0,
			wantPairB:     1,
			wantCandidate: -1,
		},
		{
			name: "score_sum_overflow_with_finite_distances",
			// Every pairwise distance here is finite (1.44e308 < MaxFloat64),
			// but candidate 0's two nearest distances sum past MaxFloat64.
			updates: [][]float64{{0}, {1e154}, {1.1e154}, {1.2e154}},
			f:       0, m: 2,
			want:          errScoreOverflow,
			wantPairA:     -1,
			wantPairB:     -1,
			wantCandidate: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			selected, scores, err := MultiKrumSelect(tc.updates, tc.f, tc.m)
			if err == nil {
				t.Fatalf("MultiKrumSelect accepted an overflowing batch (selected %v, scores %v); it must reject", selected, scores)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want errors.Is(err, %v)", err, tc.want)
			}
			if selected != nil || scores != nil {
				t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
			}
			msg := err.Error()
			if tc.wantPairA >= 0 {
				if !strings.Contains(msg, "between gradients "+strconv.Itoa(tc.wantPairA)+" and "+strconv.Itoa(tc.wantPairB)) {
					t.Errorf("error %q does not identify the overflowing pair %d/%d", msg, tc.wantPairA, tc.wantPairB)
				}
			}
			if tc.wantCandidate >= 0 {
				if !strings.Contains(msg, "candidate "+strconv.Itoa(tc.wantCandidate)) {
					t.Errorf("error %q does not identify the overflowing candidate %d", msg, tc.wantCandidate)
				}
			}
		})
	}
}

// TestSquaredL2_DoesNotClamp pins the removal of the old MaxFloat64 saturation:
// the raw IEEE value is observable, so an overflowing or NaN distance is
// detectable by the caller instead of being disguised as a finite maximum.
func TestSquaredL2_DoesNotClamp(t *testing.T) {
	if got := squaredL2([]float64{1e200, 1e200}, []float64{0, 0}); !math.IsInf(got, 1) {
		t.Errorf("squaredL2 overflow = %v, want +Inf (no saturation)", got)
	}
	if got := squaredL2([]float64{math.NaN(), 0}, []float64{0, 0}); !math.IsNaN(got) {
		t.Errorf("squaredL2 with NaN = %v, want NaN (no saturation)", got)
	}
	if got := squaredL2([]float64{1, 2, 3}, []float64{0, 0, 0}); got != 14 {
		t.Errorf("squaredL2 finite = %v, want 14", got)
	}
}

// TestMultiKrumAggregate_RejectsNonFiniteAndOverflow checks that the aggregate
// path propagates the same rejections with no partial mean/selection/scores,
// so a caller cannot silently consume a contaminated average.
func TestMultiKrumAggregate_RejectsNonFiniteAndOverflow(t *testing.T) {
	bad := finiteCluster()
	bad[5][0] = math.NaN()
	if mean, selected, scores, err := MultiKrumAggregate(bad, 1, 3); err == nil {
		t.Fatalf("MultiKrumAggregate accepted a NaN gradient (mean %v, selected %v, scores %v)", mean, selected, scores)
	} else if !errors.Is(err, errNonFiniteGradient) {
		t.Fatalf("error = %v, want errors.Is(err, errNonFiniteGradient)", err)
	} else if mean != nil || selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: mean=%v selected=%v scores=%v, want nil/nil/nil", mean, selected, scores)
	}

	over := [][]float64{{0}, {1e154}, {1.1e154}, {1.2e154}}
	if mean, selected, scores, err := MultiKrumAggregate(over, 0, 2); err == nil {
		t.Fatalf("MultiKrumAggregate accepted a score-overflow batch (mean %v, selected %v, scores %v)", mean, selected, scores)
	} else if !errors.Is(err, errScoreOverflow) {
		t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
	} else if mean != nil || selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: mean=%v selected=%v scores=%v, want nil/nil/nil", mean, selected, scores)
	}
}

// TestMultiKrumSelect_LargeButFiniteStillWorks is the positive boundary test:
// 1e150-scale coordinates give ~1e300 squared distances, well below overflow,
// and must still score and select normally. The 1e154 case in
// TestMultiKrumSelect_OverflowRejected is just past it for the score sum.
func TestMultiKrumSelect_LargeButFiniteStillWorks(t *testing.T) {
	updates := [][]float64{{0}, {1e150}, {1.1e150}, {1.2e150}}
	selected, scores, err := MultiKrumSelect(updates, 0, 2)
	if err != nil {
		t.Fatalf("large finite batch rejected: %v", err)
	}
	want := []int{2, 1}
	if len(selected) != len(want) {
		t.Fatalf("selected %v, want %v", selected, want)
	}
	for i := range want {
		if selected[i] != want[i] {
			t.Fatalf("selected %v, want %v", selected, want)
		}
	}
	for i, s := range scores {
		if math.IsInf(s, 0) || math.IsNaN(s) {
			t.Fatalf("score[%d] = %v, want finite", i, s)
		}
	}
	mean, _, _, err := MultiKrumAggregate(updates, 0, 2)
	if err != nil {
		t.Fatalf("MultiKrumAggregate on large finite batch: %v", err)
	}
	for i, v := range mean {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			t.Errorf("mean[%d] = %v, want finite", i, v)
		}
	}
}
