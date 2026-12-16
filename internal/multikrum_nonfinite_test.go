package internal

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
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
// TestMultiKrumSelect_OverflowRejected checks the overflow contract after the
// fail-closed over-rejection reduction: a pairwise distance that is not
// representable still rejects with errDistanceOverflow, and a score-sum overflow
// rejects only when fewer than m candidates have a finite score. When at least m
// scores are finite the round selects the m smallest finite scores and the
// overflowing candidates keep their +Inf score in the returned slice. The
// score_sum_overflow_with_finite_distances subtest is the corrected form of the
// old whole-round negative: the same batch that used to reject now selects
// {2,1}, because candidate 0 is provably outside the top-2.
func TestMultiKrumSelect_OverflowRejected(t *testing.T) {
	cases := []struct {
		name                 string
		updates              [][]float64
		f, m                 int
		want                 error // nil when the round must select
		wantSelected         []int // non-nil when the round must select
		wantInfScore         int   // candidate whose score must be +Inf, -1 when none
		wantPairA, wantPairB int   // -1 when the error is not a pairwise-distance error
		wantCandidate        int   // -1 when the error is not a score error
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
			// Candidate 0 is outside the top-2 (the other three scores are
			// finite), so the round selects the two smallest finite scores
			// instead of rejecting: corrected form of the old whole-round
			// negative control, which asserted rejection for this batch.
			updates: [][]float64{{0}, {1e154}, {1.1e154}, {1.2e154}},
			f:       0, m: 2,
			want:         nil,
			wantSelected: []int{2, 1},
			wantInfScore: 0,
		},
		{
			name: "score_sum_overflow_below_m_finite",
			// Only five candidates have finite scores and m=6, so any valid
			// top-6 must include an overflowing candidate whose +Inf score does
			// not order against another +Inf: rejection is genuinely required.
			updates: [][]float64{{-2}, {-1}, {0}, {1}, {2}, {-6e153}, {6e153}},
			f:       0, m: 6,
			want:          errScoreOverflow,
			wantPairA:     -1,
			wantPairB:     -1,
			wantCandidate: 5,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			selected, scores, err := MultiKrumSelect(tc.updates, tc.f, tc.m)
			if tc.want != nil {
				if err == nil {
					t.Fatalf("MultiKrumSelect accepted the batch (selected %v, scores %v); want %v", selected, scores, tc.want)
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
						t.Errorf("error %q does not name the overflowing candidate %d", msg, tc.wantCandidate)
					}
				}
				return
			}

			// Selection path: the round must succeed with exactly m selected and
			// the expected finite-score ranking, and the overflowing candidate(s)
			// must carry +Inf in the returned scores.
			if err != nil {
				t.Fatalf("MultiKrumSelect rejected a batch with >= m finite scores: %v; an overflowing candidate outside the top-m must not reject the round", err)
			}
			if !sameIntSlices(selected, tc.wantSelected) {
				t.Fatalf("selected = %v, want %v", selected, tc.wantSelected)
			}
			if len(scores) != len(tc.updates) {
				t.Fatalf("len(scores) = %d, want %d", len(scores), len(tc.updates))
			}
			if tc.wantInfScore >= 0 && !math.IsInf(scores[tc.wantInfScore], 1) {
				t.Errorf("scores[%d] = %v, want +Inf", tc.wantInfScore, scores[tc.wantInfScore])
			}
			for i, s := range scores {
				if i == tc.wantInfScore {
					continue
				}
				if math.IsInf(s, 0) || math.IsNaN(s) {
					t.Errorf("score[%d] = %v, want finite (only the intended candidate overflows)", i, s)
				}
			}

			// The selected set must be exactly the m indices with the smallest
			// finite scores (ties by ascending index), i.e. the overflowing
			// candidates must occupy the last ranks.
			type scoredIndex struct {
				idx   int
				score float64
			}
			ranked := make([]scoredIndex, 0, len(scores))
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
			if len(ranked) < tc.m {
				t.Fatalf("len(finite scores) = %d, want >= m=%d", len(ranked), tc.m)
			}
			for i := 0; i < tc.m; i++ {
				if selected[i] != ranked[i].idx {
					t.Errorf("selected[%d] = %d, want the %d-th smallest finite-score candidate %d",
						i, selected[i], i+1, ranked[i].idx)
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
// TestMultiKrumAggregate_RejectsNonFiniteAndOverflow checks that the aggregate
// path propagates the same rejections with no partial mean/selection/scores, so
// a caller cannot silently consume a contaminated average. The score-overflow
// case is now a genuine rejection (five finite scores < m=6 with two tied +Inf
// outliers); the old over-rejection batch is covered by the corrected
// TestMultiKrumSelect_OverflowRejected subtest and by the m=5 control below.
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

	// Genuine rejection: 5 finite scores < m=6, so the top-6 must include one
	// of the two tied outliers whose +Inf score does not order.
	over := [][]float64{{-2}, {-1}, {0}, {1}, {2}, {-6e153}, {6e153}}
	if mean, selected, scores, err := MultiKrumAggregate(over, 0, 6); err == nil {
		t.Fatalf("MultiKrumAggregate accepted a genuinely ambiguous batch (mean %v, selected %v, scores %v); 5 finite scores < m=6 must reject", mean, selected, scores)
	} else if !errors.Is(err, errScoreOverflow) {
		t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
	} else if mean != nil || selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: mean=%v selected=%v scores=%v, want nil/nil/nil", mean, selected, scores)
	}

	// Control: the same batch with m=5 has five finite scores >= m and must
	// select the five tight candidates, showing the aggregate path follows the
	// same reduction as MultiKrumSelect.
	mean, selected, scores, err := MultiKrumAggregate(over, 0, 5)
	if err != nil {
		t.Fatalf("MultiKrumAggregate m=5 rejected a selectable batch: %v", err)
	}
	oracleSelected, _, err := oracleFiniteSelect(over, 0, 5)
	if err != nil {
		t.Fatalf("oracle: %v", err)
	}
	if !sameIntSlices(selected, oracleSelected) {
		t.Errorf("selected = %v, want oracle finite-score top-5 %v", selected, oracleSelected)
	}
	// The set must be exactly the five tight candidates; the order among the
	// huge near-equal tight scores is float64 rounding (pre-existing, not the
	// reduction), so compare the set to the exact top-5 rather than the order.
	exact := exactTopK(over, 5, 5)
	exactSet := make(map[int]bool, len(exact))
	for _, i := range exact {
		exactSet[i] = true
	}
	if len(exact) != 5 {
		t.Fatalf("exact top-5 = %v, want 5 entries", exact)
	}
	for _, i := range selected {
		if !exactSet[i] {
			t.Errorf("selected %v includes %d, which is not in the exact top-5 %v", selected, i, exact)
		}
	}
	for _, i := range exact {
		if !containsInt(selected, i) {
			t.Errorf("exact top-5 %v misses %d, which the float64 selection omitted", exact, i)
		}
	}
	if containsInt(selected, 5) || containsInt(selected, 6) {
		t.Errorf("selected %v includes an overflowing outlier; the top-5 must be the five tight candidates", selected)
	}
	if !math.IsInf(scores[5], 1) || !math.IsInf(scores[6], 1) {
		t.Errorf("outlier scores = %v %v, want +Inf", scores[5], scores[6])
	}
	if math.IsInf(mean[0], 0) || math.IsNaN(mean[0]) {
		t.Errorf("mean[0] = %v, want finite", mean[0])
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
//   - finite gradients, >= m finite score sums -> select the m smallest finite
//     scores; an overflowing (+Inf) candidate sits outside the top-m and the
//     round proceeds (the fail-closed over-rejection reduction)
//   - finite gradients, < m finite score sums   -> reject errScoreOverflow: the
//     top-m would require an overflowing candidate whose +Inf order is not
//     determined (genuinely ambiguous, not over-rejection)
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
// For inputs with at least m finite scores this is now the deployed behaviour:
// MultiKrumSelect selects the m smallest finite scores and leaves the overflowing
// candidates at +Inf. It remains an independent check because it re-derives the
// scores from squaredL2 without sharing the selector's ranking code. For inputs
// with fewer than m finite scores it returns errOracleAmbiguous, matching the
// deployed rejection.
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
// TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateSelects covers the
// over-rejection half of the boundary after the reduction: a candidate whose
// score overflows but which is provably last (and therefore cannot affect the
// selected top-m) no longer rejects the round; the selector returns the m
// smallest finite scores and keeps the +Inf in the scores slice. This test is
// renamed from ...OverflowLastRankedCandidateOverRejects because its expectation
// flipped from rejection to selection when the reduction landed; the batches and
// exact margins are unchanged.
//
// n=6, f=1, m=3 -> neighbors=3. The five tight candidates (0,1,2,4,8) have
// exact scores 9..101. The sixth at 1e154 has an exact score of ~3e308, well
// above MaxFloat64, so it is last by an exact margin. With 5 finite scores and
// m=3 the top-3 is determined; the selector returns {2,1,0} and reports
// candidate 5 as +Inf instead of rejecting. The oracle confirms the same
// selection and that exactly one candidate overflows.
func TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateSelects(t *testing.T) {
	t.Run("overflow_in_last_indexed_candidate", func(t *testing.T) {
		updates := [][]float64{{0}, {1}, {2}, {4}, {8}, {1e154}}
		const f, m = 1, 3

		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("MultiKrumSelect rejected a batch with 5 finite scores and m=3: %v; an overflowing candidate outside the top-m must not reject the round", err)
		}
		if !sameIntSlices(selected, []int{2, 1, 0}) {
			t.Errorf("selected = %v, want [2 1 0] (the tight cluster)", selected)
		}
		if len(scores) != 6 {
			t.Fatalf("len(scores) = %d, want 6", len(scores))
		}
		if !math.IsInf(scores[5], 1) {
			t.Errorf("scores[5] = %v, want +Inf for the overflowing last-ranked candidate", scores[5])
		}
		for i := 0; i < 5; i++ {
			if math.IsInf(scores[i], 0) || math.IsNaN(scores[i]) {
				t.Errorf("scores[%d] = %v, want finite", i, scores[i])
			}
		}
		if containsInt(selected, 5) {
			t.Errorf("selected %v includes the overflowing candidate 5", selected)
		}

		oracleSelected, oracleScores, err := oracleFiniteSelect(updates, f, m)
		if err != nil {
			t.Fatalf("oracle: %v; with 5 finite scores and m=3 the top-3 is determined", err)
		}
		if !sameIntSlices(oracleSelected, selected) {
			t.Errorf("oracle top-3 = %v, want %v", oracleSelected, selected)
		}
		for i := range scores {
			if math.Float64bits(oracleScores[i]) != math.Float64bits(scores[i]) {
				t.Errorf("score[%d] = %v, want oracle %v", i, scores[i], oracleScores[i])
			}
		}
		if n := countExactOverflowingScores(updates, 3); n != 1 {
			t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1 (the last-ranked outlier)", n)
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
		// Same geometry with the outlier moved to index 0. The reduction does
		// not care about position: with 5 finite scores and m=3 the top-3 is
		// still determined, so the round selects instead of rejecting.
		updates := [][]float64{{1e154}, {10}, {11}, {12}, {14}, {16}}
		const f, m = 1, 3

		selected, scores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("MultiKrumSelect rejected: %v; 5 finite scores and m=3 determine the top-3", err)
		}
		if !sameIntSlices(selected, []int{3, 2, 4}) {
			t.Errorf("selected = %v, want [3 2 4]", selected)
		}
		if !math.IsInf(scores[0], 1) {
			t.Errorf("scores[0] = %v, want +Inf for the overflowing first-indexed candidate", scores[0])
		}
		for i := 1; i < 6; i++ {
			if math.IsInf(scores[i], 0) || math.IsNaN(scores[i]) {
				t.Errorf("scores[%d] = %v, want finite", i, scores[i])
			}
		}
		if containsInt(selected, 0) {
			t.Errorf("selected %v includes the overflowing candidate 0", selected)
		}
		oracleSelected, _, err := oracleFiniteSelect(updates, f, m)
		if err != nil {
			t.Fatalf("oracle: %v", err)
		}
		if !sameIntSlices(oracleSelected, selected) {
			t.Errorf("oracle top-3 = %v, want %v", oracleSelected, selected)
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
// the round selects; at 8e153 the sum is ~1.92e308 (overflow) but the outlier
// is still outside the top-3 with five finite scores, so the round selects it
// as +Inf instead of rejecting. The tight candidates' scores are identical in
// both batches, so the flip is caused solely by the outlier's score crossing
// MaxFloat64.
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
	// At 8e153 the outlier's score overflows float64, but it is last and the
	// five tight scores are finite, so the reduction selects instead of
	// rejecting; the flip from the 7e153 case is the outlier's score crossing
	// MaxFloat64, not a change in the tight ranking.
	aboveSelected, aboveScores, err := MultiKrumSelect(above, f, m)
	if err != nil {
		t.Fatalf("8e153 batch rejected: %v; the overflowing outlier is outside the top-3 with 5 finite scores, so the round must select", err)
	}
	if want := []int{2, 1, 0}; !sameIntSlices(aboveSelected, want) {
		t.Errorf("selected = %v, want %v (the tight cluster)", aboveSelected, want)
	}
	if !math.IsInf(aboveScores[5], 1) {
		t.Errorf("outlier score at 8e153 = %v, want +Inf", aboveScores[5])
	}
	if n := countExactOverflowingScores(above, 3); n != 1 {
		t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1 (the outlier)", n)
	}
	if got := exactTopK(above, 3, 3); !sameIntSlices(got, []int{2, 1, 0}) {
		t.Errorf("exact top-3 = %v, want [2 1 0]", got)
	}

	// The oracle shows the 8e153 round selects the same tight top-3, with only
	// the outlier's score differing; the tight scores are bit-identical because
	// the outlier is outside their 3 nearest neighbours.
	_, oracleScores, err := oracleFiniteSelect(above, f, m)
	if err != nil {
		t.Fatalf("oracle: %v", err)
	}
	if !math.IsInf(aboveScores[5], 1) {
		t.Errorf("oracle outlier score at 8e153 = %v, want +Inf", aboveScores[5])
	}
	for i := 0; i < 5; i++ {
		if oracleScores[i] != scores[i] {
			t.Errorf("tight candidate %d score differs between 7e153 (%v) and 8e153 (%v); the flip must be caused solely by the outlier",
				i, scores[i], oracleScores[i])
		}
	}
}

// TestMultiKrumSelect_ScoreOverflowInNonSelectedCandidateSelects is the
// positive reduction case for an overflowing candidate that is neither first
// nor last in index order: it sits outside the selected top-m while at least m
// candidates have finite scores, so the round must select the m smallest finite
// scores instead of rejecting.
//
// n=6, f=1, m=3 -> neighbors=3. Candidate 2 (the middle index) is the
// overflowing one: its three nearest distances are ~1e154 each, summing past
// MaxFloat64. The five tight candidates have finite scores (6, 14, 6, 6, 14),
// so 5 finite >= m=3 and candidate 2 is provably outside the top-m by an exact
// margin.
func TestMultiKrumSelect_ScoreOverflowInNonSelectedCandidateSelects(t *testing.T) {
	updates := [][]float64{{0}, {1}, {1e154}, {2}, {3}, {4}}
	const f, m = 1, 3

	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumSelect rejected a batch with 5 finite scores and m=3: %v; an overflowing candidate outside the top-m must not reject the round", err)
	}
	if want := []int{1, 3, 4}; !sameIntSlices(selected, want) {
		t.Errorf("selected = %v, want %v (the three smallest finite scores)", selected, want)
	}
	if len(scores) != len(updates) {
		t.Fatalf("len(scores) = %d, want %d", len(scores), len(updates))
	}
	if !math.IsInf(scores[2], 1) {
		t.Errorf("scores[2] = %v, want +Inf for the overflowing middle-indexed candidate", scores[2])
	}
	for i := 0; i < len(scores); i++ {
		if i == 2 {
			continue
		}
		if math.IsInf(scores[i], 0) || math.IsNaN(scores[i]) {
			t.Errorf("score[%d] = %v, want finite (only candidate 2 overflows)", i, scores[i])
		}
	}
	if containsInt(selected, 2) {
		t.Errorf("selected %v includes the overflowing candidate 2, which must be outside the top-m when 5 finite scores exist", selected)
	}

	// The selection must equal the exact mathematical top-m and the oracle's
	// finite-score selection, and exactly one candidate must overflow exactly.
	if got := exactTopK(updates, 3, m); !sameIntSlices(got, selected) {
		t.Errorf("exact top-m = %v, want the selection %v", got, selected)
	}
	oracleSelected, _, err := oracleFiniteSelect(updates, f, m)
	if err != nil {
		t.Fatalf("oracle: %v", err)
	}
	if !sameIntSlices(oracleSelected, selected) {
		t.Errorf("oracle selection = %v, want %v", oracleSelected, selected)
	}
	if n := countExactOverflowingScores(updates, 3); n != 1 {
		t.Errorf("candidates with exact score above MaxFloat64 = %d, want 1 (candidate 2)", n)
	}

	// Exact margin: candidate 2's exact score is above MaxFloat64 and strictly
	// above every selected finite score, so no finite candidate can outrank it.
	exact := exactKrumScores(updates, 3)
	max := new(big.Rat).SetFloat64(math.MaxFloat64)
	if exact[2].Cmp(max) <= 0 {
		t.Fatalf("candidate 2 exact score %s is not above MaxFloat64", exact[2].RatString())
	}
	for _, idx := range selected {
		if exact[2].Cmp(exact[idx]) <= 0 {
			t.Errorf("candidate 2 exact %s is not strictly above candidate %d exact %s",
				exact[2].RatString(), idx, exact[idx].RatString())
		}
	}
}

// legacyMultiKrumSelect reproduces the pre-reduction ranking exactly: the same
// neighbor count, the same squaredL2, the same sequential accumulation over the
// sorted row, the same score-then-index sort, and the same first-m slice. It
// exists only to compare against on all-finite inputs, where the deployed
// selector must be bit-identical to it.
func legacyMultiKrumSelect(updates [][]float64, f, m int) ([]int, []float64) {
	n := len(updates)
	neighbors := n - f - 2
	dist := make([]float64, n*n)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := squaredL2(updates[i], updates[j])
			dist[i*n+j] = d
			dist[j*n+i] = d
		}
	}
	scores := make([]float64, n)
	row := make([]float64, n-1)
	for i := 0; i < n; i++ {
		rowIdx := 0
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			row[rowIdx] = dist[i*n+j]
			rowIdx++
		}
		sort.Float64s(row)
		sum := 0.0
		for k := 0; k < neighbors; k++ {
			sum += row[k]
		}
		scores[i] = sum
	}
	type scoredIndex struct {
		idx   int
		score float64
	}
	ranked := make([]scoredIndex, 0, n)
	for i, s := range scores {
		ranked = append(ranked, scoredIndex{idx: i, score: s})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].idx < ranked[j].idx
		}
		return ranked[i].score < ranked[j].score
	})
	selected := make([]int, m)
	for i := 0; i < m; i++ {
		selected[i] = ranked[i].idx
	}
	return selected, scores
}

// TestMultiKrumSelect_AllFiniteBitIdenticalToLegacyRanking is the targeted
// all-finite comparison behind the reduction: on batches whose scores are all
// finite, MultiKrumSelect must return bit-identical scores (same IEEE values,
// not merely equal) and the same selection in the same order as the
// pre-reduction ranking. The new path filters +Inf scores and re-ranks the
// finite subset; with zero +Inf entries that subset is all n candidates and the
// comparator is unchanged, so every bit must match. Batches cover the pinned
// finite boundaries (1e150 scale, 1e153-scale huge finite scores), ties and
// duplicates, dimension 1..5, and several m values including m=n-f.
func TestMultiKrumSelect_AllFiniteBitIdenticalToLegacyRanking(t *testing.T) {
	oneDim := func(vals ...float64) [][]float64 {
		out := make([][]float64, len(vals))
		for i, v := range vals {
			out[i] = []float64{v}
		}
		return out
	}
	batches := []struct {
		name string
		u    [][]float64
	}{
		{"pinned_threshold_below", oneDim(0, 1, 3, 7, 15, 7e153)},
		{"huge_finite_last_ranked", oneDim(0, 1e153, 2e153, 4e153, 8e153, 1e154)},
		{"large_but_finite", oneDim(0, 1e150, 1.1e150, 1.2e150)},
		{"ties_and_duplicates", oneDim(0, 0, 1, 1, 2, 2)},
		{"dim1_cluster", oneDim(-2, -1, 0, 1, 2, 3)},
		{"large_dim1_finite", oneDim(0, 1e150, 2e150, 3e150, 4e150, 5e150)},
		{
			name: "dim3",
			u: [][]float64{
				{0, 0, 0}, {1, 1, 1}, {2, 2, 2}, {3, 3, 3}, {4, 4, 4}, {100, 100, 100},
			},
		},
		{
			name: "dim5_ties",
			u: [][]float64{
				{0.1, 0.1, 0.1, 0.1, 0.1},
				{0.1, 0.1, 0.1, 0.1, 0.1},
				{0.12, 0.09, 0.11, 0.1, 0.1},
				{100, -100, 50, -50, 0},
				{-99, 98, 1, 2, 3},
				{0.1, 0.1, 0.1, 0.1, 0.11},
			},
		},
	}
	ms := []struct{ f, m int }{
		{0, 1}, {0, 2}, {0, 3}, {0, 4}, {0, 5}, {0, 6},
		{1, 1}, {1, 2}, {1, 3}, {1, 4}, {1, 5},
		{2, 2}, {2, 3}, {2, 4},
	}
	for _, b := range batches {
		for _, mm := range ms {
			if len(b.u) <= 2*mm.f+2 {
				continue // outside the n > 2f+2 envelope
			}
			m := mm.m
			if m > len(b.u)-mm.f {
				m = len(b.u) - mm.f
			}
			if m <= 0 {
				continue
			}
			wantSel, wantScores := legacyMultiKrumSelect(b.u, mm.f, m)
			allFinite := true
			for _, s := range wantScores {
				if math.IsInf(s, 0) || math.IsNaN(s) {
					allFinite = false
					t.Logf("%s f=%d m=%d: k-nearest scores overflow, so this (batch, f, m) is not an all-finite input and is skipped",
						b.name, mm.f, m)
					break
				}
			}
			if !allFinite {
				continue
			}
			gotSel, gotScores, err := MultiKrumSelect(b.u, mm.f, m)
			if err != nil {
				t.Errorf("%s f=%d m=%d: unexpected rejection: %v", b.name, mm.f, m, err)
				continue
			}
			if !sameIntSlices(gotSel, wantSel) {
				t.Errorf("%s f=%d m=%d: selected = %v, want (legacy) %v", b.name, mm.f, m, gotSel, wantSel)
			}
			if len(gotScores) != len(wantScores) {
				t.Errorf("%s f=%d m=%d: len(scores) = %d, want %d", b.name, mm.f, m, len(gotScores), len(wantScores))
				continue
			}
			for i := range wantScores {
				if math.Float64bits(gotScores[i]) != math.Float64bits(wantScores[i]) {
					t.Errorf("%s f=%d m=%d: score[%d] = %v (bits %x), want legacy %v (bits %x)",
						b.name, mm.f, m, i, gotScores[i], math.Float64bits(gotScores[i]), wantScores[i], math.Float64bits(wantScores[i]))
				}
			}
		}
	}

	// Randomized all-finite batches: coordinates bounded by 1e100 keep every
	// squared distance (at most ~4e200 for dim 4) and every k-nearest sum
	// (k <= n-2 <= 10) far below MaxFloat64, so every trial is in the
	// all-finite domain by construction.
	rng := rand.New(rand.NewPCG(7, 1))
	for trial := 0; trial < 300; trial++ {
		n := 4 + rng.IntN(9) // 4..12
		dim := 1 + rng.IntN(4)
		updates := make([][]float64, n)
		for i := range updates {
			g := make([]float64, dim)
			for j := range g {
				g[j] = (rng.Float64()*2 - 1) * math.Pow(10, float64(rng.IntN(101)))
			}
			updates[i] = g
		}
		f := rng.IntN(3)
		if n <= 2*f+2 {
			continue
		}
		m := 1 + rng.IntN(n-f)
		wantSel, wantScores := legacyMultiKrumSelect(updates, f, m)
		for i, s := range wantScores {
			if math.IsInf(s, 0) || math.IsNaN(s) {
				t.Fatalf("trial %d: fixture has a non-finite score[%d]=%v; coordinates must stay all-finite", trial, i, s)
			}
		}
		gotSel, gotScores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Errorf("trial %d (n=%d f=%d m=%d): unexpected rejection: %v", trial, n, f, m, err)
			continue
		}
		if !sameIntSlices(gotSel, wantSel) {
			t.Errorf("trial %d (n=%d f=%d m=%d): selected = %v, want legacy %v", trial, n, f, m, gotSel, wantSel)
		}
		for i := range wantScores {
			if math.Float64bits(gotScores[i]) != math.Float64bits(wantScores[i]) {
				t.Errorf("trial %d (n=%d f=%d m=%d): score[%d] differs from legacy: %v vs %v", trial, n, f, m, i, gotScores[i], wantScores[i])
			}
		}
	}
}

// TestMultiKrumSelect_ScoreOverflowBelowMFiniteRejects pins the genuine
// rejection side of the reduction with one batch and two m values: the same
// inputs must select when m=5 (five finite scores >= m) and reject when m=6
// (five finite < m, so the top-6 would need a +Inf outlier whose order is not
// determined). This is the negative control the over-rejection reduction must
// not flip.
func TestMultiKrumSelect_ScoreOverflowBelowMFiniteRejects(t *testing.T) {
	updates := [][]float64{{-2}, {-1}, {0}, {1}, {2}, {-6e153}, {6e153}}

	t.Run("m_five_selects_the_five_finite_scores", func(t *testing.T) {
		selected, scores, err := MultiKrumSelect(updates, 0, 5)
		if err != nil {
			t.Fatalf("MultiKrumSelect m=5 rejected: %v; five finite scores >= m=5 must select", err)
		}
		oracleSelected, _, err := oracleFiniteSelect(updates, 0, 5)
		if err != nil {
			t.Fatalf("oracle: %v", err)
		}
		if !sameIntSlices(selected, oracleSelected) {
			t.Errorf("selected = %v, want oracle finite-score top-5 %v", selected, oracleSelected)
		}
		// Set equality with the exact top-5 (order among the huge near-equal
		// tight scores is float64 rounding, pre-existing and not the reduction).
		exact := exactTopK(updates, 5, 5)
		exactSet := make(map[int]bool, len(exact))
		for _, i := range exact {
			exactSet[i] = true
		}
		for _, i := range selected {
			if !exactSet[i] {
				t.Errorf("selected %v includes %d, which is not in the exact top-5 %v", selected, i, exact)
			}
		}
		for _, i := range exact {
			if !containsInt(selected, i) {
				t.Errorf("exact top-5 %v misses %d, which the float64 selection omitted", exact, i)
			}
		}
		for _, i := range []int{5, 6} {
			if !math.IsInf(scores[i], 1) {
				t.Errorf("scores[%d] = %v, want +Inf for the tied outliers", i, scores[i])
			}
		}
		for _, i := range selected {
			if i == 5 || i == 6 {
				t.Errorf("selected %v includes an overflowing outlier; the top-5 must be the five tight candidates", selected)
			}
		}
	})

	t.Run("m_six_rejects_genuinely", func(t *testing.T) {
		selected, scores, err := MultiKrumSelect(updates, 0, 6)
		if err == nil {
			t.Fatalf("MultiKrumSelect m=6 selected %v (scores %v); 5 finite scores < m=6 must reject, the top-6 would need a +Inf outlier whose order is not determined", selected, scores)
		}
		if !errors.Is(err, errScoreOverflow) {
			t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
		}
		if selected != nil || scores != nil {
			t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
		}
		if !strings.Contains(err.Error(), "fewer than m=6") {
			t.Errorf("error %q does not state the < m finite condition", err.Error())
		}
	})
}

// containsInt reports whether xs contains want.
func containsInt(xs []int, want int) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

// FuzzMultiKrumSelectReduction fuzzes the fail-closed reduction invariant on
// finite gradients with finite pairwise distances: MultiKrumSelect either
// selects exactly m candidates whose scores are the m smallest finite scores
// (ties by index), or rejects with errScoreOverflow and no partial results
// exactly when fewer than m scores are finite. It never rejects a round with
// m finite scores available and never selects an overflowing candidate then.
func FuzzMultiKrumSelectReduction(f *testing.F) {
	f.Add(make([]byte, 4*4*8), uint8(0), uint8(0))
	f.Fuzz(func(t *testing.T, raw []byte, fParam, mParam uint8) {
		const dim = 4
		if len(raw) < dim*8 {
			return
		}
		n := len(raw) / (dim * 8)
		if n == 0 || n > 12 {
			return
		}
		updates := make([][]float64, n)
		for i := 0; i < n; i++ {
			g := make([]float64, dim)
			for j := 0; j < dim; j++ {
				idx := (i*dim + j) * 8
				v := math.Float64frombits(binary.LittleEndian.Uint64(raw[idx : idx+8]))
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return
				}
				g[j] = v
			}
			updates[i] = g
		}
		distancesFinite := true
		for i := 0; i < n && distancesFinite; i++ {
			for j := i + 1; j < n; j++ {
				d := squaredL2(updates[i], updates[j])
				if math.IsInf(d, 0) || math.IsNaN(d) {
					distancesFinite = false
					break
				}
			}
		}
		if !distancesFinite {
			return // outside the finite-distance domain of this invariant
		}
		fv := int(fParam)
		if n <= 2*fv+2 {
			return
		}
		m := int(mParam)
		if m <= 0 {
			m = n - fv - 2
		}
		if m > n-fv {
			m = n - fv
		}

		selected, scores, err := MultiKrumSelect(updates, fv, m)
		finite := 0
		for _, s := range scores {
			if !math.IsInf(s, 0) && !math.IsNaN(s) {
				finite++
			}
		}
		if err != nil {
			if selected != nil || scores != nil {
				t.Fatalf("error %v with partial results: selected=%v scores=%v", err, selected, scores)
			}
			if !errors.Is(err, errScoreOverflow) {
				t.Fatalf("unexpected error %v for n=%d f=%d m=%d", err, n, fv, m)
			}
			if finite >= m {
				t.Fatalf("rejected with %d finite scores and m=%d; the reduction must select when finite >= m", finite, m)
			}
			return
		}
		if finite < m {
			t.Fatalf("selected with only %d finite scores and m=%d; the reduction must reject when finite < m", finite, m)
		}
		if len(selected) != m {
			t.Fatalf("len(selected) = %d, want %d", len(selected), m)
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
		for i := 0; i < m; i++ {
			if selected[i] != ranked[i].idx {
				t.Fatalf("selected[%d] = %d, want the %d-th smallest finite-score candidate %d (scores %v, m=%d)",
					i, selected[i], i+1, ranked[i].idx, scores, m)
			}
		}
		for _, idx := range selected {
			if math.IsInf(scores[idx], 0) || math.IsNaN(scores[idx]) {
				t.Fatalf("selected %d has a non-finite score %v while %d finite scores exist", idx, scores[idx], finite)
			}
		}
	})
}
