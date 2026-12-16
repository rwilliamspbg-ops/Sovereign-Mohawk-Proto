package internal

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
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

// ---------------------------------------------------------------------------
// Boundary tests for the over-rejection residual gap (#557)
// ---------------------------------------------------------------------------
//
// Saturation semantics pinned here (see docs/REVIEW_PACKET_MULTIKRUM.md):
//
//   - non-finite gradient component            -> reject errNonFiniteGradient
//   - finite gradients, distance not finite    -> reject errDistanceOverflow
//   - finite gradients, score sum not finite   -> reject errScoreOverflow
//   - finite gradients, all distances and      -> score and select normally
//     score sums finite
//
// The deployed selector never saturates: it has no MaxFloat64 clamp and never
// ranks on an IEEE sentinel. The one gap these tests pin is whole-round
// over-rejection: an overflowing candidate that is provably last (or otherwise
// outside a determined top-m) still rejects the round even though the top-m is
// selectable from the finite scores. The opposite case — too few finite scores
// for m — is genuinely ambiguous and must reject.
//
// errOracleAmbiguous is returned by oracleFiniteSelect when fewer than m
// candidates have a finite float64 Krum score. The true top-m would then have
// to include at least one candidate whose IEEE score is +Inf, and +Inf does not
// order relative to another +Inf, so no selection can be justified.
var errOracleAmbiguous = errors.New("oracle: fewer than m candidates have finite Krum scores")

// oracleFiniteSelect is a TEST-ONLY oracle for the residual gap documented in
// docs/REVIEW_PACKET_MULTIKRUM.md. It reproduces MultiKrumSelect's float64 score
// computation (same neighbor count, same squaredL2, same sequential
// accumulation over the sorted row) but records +Inf instead of returning
// errScoreOverflow, then:
//   - if at least m candidates have finite scores, returns the m smallest finite
//     scores. An overflowing float64 score is strictly greater than MaxFloat64
//     and therefore strictly greater than every finite score, so it cannot belong
//     in the top-m while m finite scores exist;
//   - otherwise returns errOracleAmbiguous, because the true top-m must include
//     at least one +Inf candidate whose relative order the float64 value does
//     not determine.
//
// It is not the deployed behaviour and must not be read as a recommendation to
// accept these rounds; production MultiKrumSelect still rejects every overflow.
// It exists only to classify each boundary case as over-rejection (a selection
// was determined) or as a rejection the selector cannot avoid.
func oracleFiniteSelect(updates [][]float64, f, m int) ([]int, []float64, error) {
	n := len(updates)
	neighbors := n - f - 2
	scores := make([]float64, n)
	row := make([]float64, 0, n-1)
	for i := 0; i < n; i++ {
		row = row[:0]
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			d := squaredL2(updates[i], updates[j])
			if math.IsNaN(d) || math.IsInf(d, 0) {
				return nil, nil, fmt.Errorf("oracle: non-finite squared distance between gradients %d and %d", i, j)
			}
			row = append(row, d)
		}
		sort.Float64s(row)
		sum := 0.0
		for k := 0; k < neighbors; k++ {
			sum += row[k]
			// Distances are non-negative, so once the sum is +Inf it stays +Inf;
			// stopping is equivalent to continuing and avoids the pointless work.
			if math.IsInf(sum, 0) {
				break
			}
		}
		scores[i] = sum
	}

	finite := 0
	for _, s := range scores {
		if !math.IsInf(s, 0) && !math.IsNaN(s) {
			finite++
		}
	}
	if finite < m {
		return nil, scores, errOracleAmbiguous
	}

	type scoredIndex struct {
		idx   int
		score float64
	}
	ranked := make([]scoredIndex, 0, finite)
	for i, s := range scores {
		if math.IsInf(s, 0) || math.IsNaN(s) {
			continue
		}
		ranked = append(ranked, scoredIndex{idx: i, score: s})
	}
	sort.Slice(ranked, func(a, b int) bool {
		if ranked[a].score == ranked[b].score {
			return ranked[a].idx < ranked[b].idx
		}
		return ranked[a].score < ranked[b].score
	})
	selected := make([]int, m)
	for i := 0; i < m; i++ {
		selected[i] = ranked[i].idx
	}
	return selected, scores, nil
}

// exactTopK returns the indices of the k smallest exact Krum scores (ties by
// ascending index) using exact rational arithmetic, so it is the true
// mathematical ranking even when float64 scores overflow.
func exactTopK(updates [][]float64, neighbors, k int) []int {
	scores := exactKrumScores(updates, neighbors)
	type scoredIndex struct {
		idx int
		s   *big.Rat
	}
	ranked := make([]scoredIndex, len(updates))
	for i, s := range scores {
		ranked[i] = scoredIndex{idx: i, s: s}
	}
	sort.Slice(ranked, func(a, b int) bool {
		if c := ranked[a].s.Cmp(ranked[b].s); c != 0 {
			return c < 0
		}
		return ranked[a].idx < ranked[b].idx
	})
	out := make([]int, k)
	for i := 0; i < k; i++ {
		out[i] = ranked[i].idx
	}
	return out
}

// countExactOverflowingScores reports how many candidates' exact Krum scores
// exceed the largest finite float64, i.e. whose float64 score would overflow.
func countExactOverflowingScores(updates [][]float64, neighbors int) int {
	max := new(big.Rat).SetFloat64(math.MaxFloat64)
	count := 0
	for _, s := range exactKrumScores(updates, neighbors) {
		if s.Cmp(max) > 0 {
			count++
		}
	}
	return count
}

// sameIntSlices compares two index slices element-wise.
func sameIntSlices(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// assertScoreOverflowRejects asserts the fail-closed contract for a score-sum
// overflow: a non-nil errScoreOverflow, nil partial results, and a message that
// names the expected candidate.
func assertScoreOverflowRejects(t *testing.T, updates [][]float64, f, m, wantCandidate int) {
	t.Helper()
	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err == nil {
		t.Fatalf("MultiKrumSelect accepted the batch (selected %v, scores %v); a score-sum overflow must reject", selected, scores)
	}
	if !errors.Is(err, errScoreOverflow) {
		t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
	}
	if selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
	}
	if !strings.Contains(err.Error(), "candidate "+strconv.Itoa(wantCandidate)) {
		t.Errorf("error %q does not name candidate %d", err, wantCandidate)
	}
}

// TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateOverRejects pins the
// over-rejection half of the residual gap: a candidate whose score overflows
// but which is provably last (and therefore cannot affect the selected top-m)
// still rejects the whole round, even though the top-m is fully determined.
//
// n=6, f=1, m=3 -> neighbors=3. The five tight candidates (0,1,2,4,8) have
// exact scores 9..101. The sixth at 1e154 has an exact score of ~3e308, well
// above MaxFloat64, so it is last by an exact margin. With 5 finite scores and
// m=3 the top-3 is determined; the deployed selector nonetheless rejects with
// errScoreOverflow naming the last-ranked candidate. The oracle confirms the
// round was selectable ({2,1,0}) and that exactly one candidate overflows.
func TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateOverRejects(t *testing.T) {
	t.Run("overflow_in_last_indexed_candidate", func(t *testing.T) {
		updates := [][]float64{{0}, {1}, {2}, {4}, {8}, {1e154}}
		const f, m = 1, 3

		assertScoreOverflowRejects(t, updates, f, m, 5)

		selected, scores, err := oracleFiniteSelect(updates, f, m)
		if err != nil {
			t.Fatalf("oracle: %v; with 5 finite scores and m=3 the top-3 is determined, so this rejection is over-rejection", err)
		}
		const topK = 3
		if got := exactTopK(updates, 3, topK); !sameIntSlices(got, []int{2, 1, 0}) {
			t.Errorf("exact top-3 = %v, want [2 1 0] (the tight cluster)", got)
		}
		if !sameIntSlices(selected, []int{2, 1, 0}) {
			t.Errorf("oracle top-3 = %v, want [2 1 0]", selected)
		}
		if n := countExactOverflowingScores(updates, 3); n != 1 {
			t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1 (the last-ranked outlier)", n)
		}
		if len(scores) != 6 || !math.IsInf(scores[5], 1) {
			t.Fatalf("oracle scores = %v, want candidate 5 = +Inf", scores)
		}
		for i := 0; i < 5; i++ {
			if math.IsInf(scores[i], 0) {
				t.Errorf("oracle score[%d] = %v, want finite", i, scores[i])
			}
		}

		// Exact margin: candidate 5 is above MaxFloat64 and above every other
		// exact score, so no finite-scored candidate can outrank it.
		exact := exactKrumScores(updates, 3)
		max := new(big.Rat).SetFloat64(math.MaxFloat64)
		if exact[5].Cmp(max) <= 0 {
			t.Fatalf("candidate 5 exact score %s is not above MaxFloat64", exact[5].RatString())
		}
		for i := 0; i < 5; i++ {
			if exact[5].Cmp(exact[i]) <= 0 {
				t.Errorf("candidate 5 exact %s is not strictly above candidate %d exact %s",
					exact[5].RatString(), i, exact[i].RatString())
			}
		}
	})

	t.Run("overflow_in_first_indexed_candidate", func(t *testing.T) {
		// Same geometry with the outlier moved to index 0. The rejection is not
		// about being last; any candidate's score overflow rejects the round.
		updates := [][]float64{{1e154}, {10}, {11}, {12}, {14}, {16}}
		const f, m = 1, 3

		assertScoreOverflowRejects(t, updates, f, m, 0)

		selected, _, err := oracleFiniteSelect(updates, f, m)
		if err != nil {
			t.Fatalf("oracle: %v; 5 finite scores and m=3 determine a top-3, so this rejection is over-rejection", err)
		}
		if got := exactTopK(updates, 3, 3); !sameIntSlices(got, []int{3, 2, 4}) {
			t.Errorf("exact top-3 = %v, want [3 2 4]", got)
		}
		if !sameIntSlices(selected, []int{3, 2, 4}) {
			t.Errorf("oracle top-3 = %v, want [3 2 4]", selected)
		}
		if n := countExactOverflowingScores(updates, 3); n != 1 {
			t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1", n)
		}
	})
}

// TestMultiKrumSelect_BoundaryOverflowPotentialWinnerRejects pins the other
// half of the residual gap: overflow in a candidate that MUST be able to enter
// the selected set, where rejecting is required rather than conservative.
//
// n=7, f=0, m=6 -> neighbors=5. The five tight candidates (-2..2) have finite
// exact scores (~3.6e307, below MaxFloat64). The two symmetric outliers at
// +/-6e153 have EQUAL exact scores of ~1.8e308, which overflow float64, and
// their mutual distance (1.2e154) is finite. Only 5 candidates have finite
// scores but m=6, so any valid top-6 must include exactly one of the two tied
// outliers; the float64 value is +Inf for both and does not order them. The
// selected set is therefore genuinely ambiguous, and rejecting is necessary.
func TestMultiKrumSelect_BoundaryOverflowPotentialWinnerRejects(t *testing.T) {
	updates := [][]float64{{-2}, {-1}, {0}, {1}, {2}, {-6e153}, {6e153}}
	const f, m = 0, 6

	assertScoreOverflowRejects(t, updates, f, m, 5)

	selected, scores, err := oracleFiniteSelect(updates, f, m)
	if !errors.Is(err, errOracleAmbiguous) {
		t.Fatalf("oracle error = %v, want errOracleAmbiguous: 5 finite scores < m=6 means the top-6 must include a +Inf candidate", err)
	}
	if selected != nil {
		t.Errorf("oracle returned a selection %v despite the ambiguity, want nil", selected)
	}

	inf := 0
	for i, s := range scores {
		if math.IsInf(s, 1) {
			inf++
			if i != 5 && i != 6 {
				t.Errorf("candidate %d has a +Inf float64 score, want only 5 and 6", i)
			}
		}
	}
	if inf != 2 {
		t.Errorf("candidates with +Inf float64 scores = %d, want 2 (indices 5 and 6)", inf)
	}

	// The two outliers are exact mirrors: equal exact scores, both above
	// MaxFloat64, while all five tight candidates are finite. Any top-6 must
	// be the five tight candidates plus exactly one outlier, and the float64
	// score cannot say which, so the set is not determined.
	exact := exactKrumScores(updates, 5)
	max := new(big.Rat).SetFloat64(math.MaxFloat64)
	if exact[5].Cmp(exact[6]) != 0 {
		t.Errorf("outlier exact scores differ (%s vs %s); the case requires an exact tie",
			exact[5].RatString(), exact[6].RatString())
	}
	if exact[5].Cmp(max) <= 0 {
		t.Errorf("outlier exact score %s is not above MaxFloat64", exact[5].RatString())
	}
	for i := 0; i < 5; i++ {
		if exact[i].Cmp(max) > 0 {
			t.Errorf("tight candidate %d exact score %s overflows; want all 5 tight finite", i, exact[i].RatString())
		}
	}
	if n := countExactOverflowingScores(updates, 5); n != 2 {
		t.Errorf("candidates with exact score above MaxFloat64 = %d, want 2", n)
	}
}

// TestMultiKrumSelect_BoundaryHugeFiniteLastRankedSelects pins the finite side
// of the boundary: a last-ranked candidate with a huge but finite score (1.04e308,
// close to MaxFloat64) must not reject the round, and the selection must still
// be correct. This is the finite counterpart of the overflow case: absolute
// magnitude is not what triggers rejection, only a non-representable k-nearest
// sum.
func TestMultiKrumSelect_BoundaryHugeFiniteLastRankedSelects(t *testing.T) {
	updates := [][]float64{{0}, {1e153}, {2e153}, {4e153}, {8e153}, {1e154}}
	const f, m = 1, 3

	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("finite batch with huge scores rejected: %v; huge finite scores must not trigger the overflow rejection", err)
	}
	want := []int{2, 1, 0}
	if !sameIntSlices(selected, want) {
		t.Errorf("selected = %v, want %v", selected, want)
	}
	for i, s := range scores {
		if math.IsInf(s, 0) || math.IsNaN(s) {
			t.Errorf("score[%d] = %v, want finite", i, s)
		}
	}
	if got := exactTopK(updates, 3, 3); !sameIntSlices(got, []int{2, 1, 0}) {
		t.Errorf("exact top-3 = %v, want [2 1 0]", got)
	}

	// The last-ranked candidate is finite and enormous, and is correctly not
	// selected; its score sits just below MaxFloat64.
	if scores[5] < 1e308 {
		t.Errorf("score[5] = %v, want >= 1e308 to be a meaningful huge-finite boundary", scores[5])
	}
	if scores[5] >= math.MaxFloat64 {
		t.Errorf("score[5] = %v, want strictly below MaxFloat64", scores[5])
	}
	exact := exactKrumScores(updates, 3)
	max := new(big.Rat).SetFloat64(math.MaxFloat64)
	if exact[5].Cmp(max) > 0 {
		t.Errorf("candidate 5 exact score %s overflows; want finite", exact[5].RatString())
	}
	for i := 0; i < 5; i++ {
		if exact[5].Cmp(exact[i]) < 0 {
			t.Errorf("candidate 5 exact %s should rank last, but candidate %d exact %s is larger",
				exact[5].RatString(), i, exact[i].RatString())
		}
	}
}

// TestMultiKrumSelect_BoundaryOverflowThresholdPaired pins the exact boundary
// with one variable: the same five tight candidates (0,1,3,7,15) and the same
// outlier position, varying only the outlier's magnitude across the k-nearest
// sum boundary. At 7e153 the outlier's 3-nearest sum is ~1.47e308 (finite) and
// the round selects; at 8e153 the sum is ~1.92e308 (overflow) and the round
// rejects. The tight candidates' scores are identical in both batches, so the
// flip is caused solely by the outlier's score crossing MaxFloat64.
func TestMultiKrumSelect_BoundaryOverflowThresholdPaired(t *testing.T) {
	base := []float64{0, 1, 3, 7, 15}
	makeBatch := func(outlier float64) [][]float64 {
		updates := make([][]float64, 0, len(base)+1)
		for _, v := range base {
			updates = append(updates, []float64{v})
		}
		return append(updates, []float64{outlier})
	}
	const f, m = 1, 3

	below := makeBatch(7e153)
	selected, scores, err := MultiKrumSelect(below, f, m)
	if err != nil {
		t.Fatalf("7e153 batch rejected: %v; the outlier's 3-nearest sum (~1.47e308) is finite", err)
	}
	if want := []int{2, 1, 0}; !sameIntSlices(selected, want) {
		t.Errorf("selected = %v, want %v (the tight cluster)", selected, want)
	}
	if got := exactTopK(below, 3, 3); !sameIntSlices(got, []int{2, 1, 0}) {
		t.Errorf("exact top-3 = %v, want [2 1 0]", got)
	}
	if scores[5] >= math.MaxFloat64 {
		t.Errorf("outlier score at 7e153 = %v, want finite below MaxFloat64", scores[5])
	}

	above := makeBatch(8e153)
	assertScoreOverflowRejects(t, above, f, m, 5)
	if n := countExactOverflowingScores(above, 3); n != 1 {
		t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1 (the outlier)", n)
	}

	// The oracle shows the 8e153 round would otherwise select the same tight
	// top-3, with only the outlier's score differing; the tight scores are
	// bit-identical because the outlier is outside their 3 nearest neighbours.
	_, aboveScores, err := oracleFiniteSelect(above, f, m)
	if err != nil {
		t.Fatalf("oracle: %v", err)
	}
	if !math.IsInf(aboveScores[5], 1) {
		t.Errorf("oracle outlier score at 8e153 = %v, want +Inf", aboveScores[5])
	}
	for i := 0; i < 5; i++ {
		if aboveScores[i] != scores[i] {
			t.Errorf("tight candidate %d score differs between 7e153 (%v) and 8e153 (%v); the flip must be caused solely by the outlier",
				i, scores[i], aboveScores[i])
		}
	}
}
