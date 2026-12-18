package internal

import (
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"
)

// This file is an empirical fixed-vector pin of the real Go MultiKrum runtime
// (MultiKrumSelect), not a full runtime or IEEE-754 claim.
//
// It records what the current Go implementation does for a handful of fixed
// inputs: finite score ordering under the (score ascending, candidate index
// ascending) comparator; exclusion of +Inf score candidates when at least m
// candidates have finite scores; errScoreOverflow when fewer than m scores are
// finite; and errDistanceOverflow when a finite pair's squared L2 distance is
// not representable as a float64.
//
// The pin is deliberately narrow. It is not a machine-checked cross-language
// equality with proofs/LeanFormalization/GoFloatSemantics.lean or
// GoRuntimeBoundary.lean: those are scoped models with explicit hypotheses, and
// a passing test here neither discharges their axioms nor shows that their
// hypotheses hold for every Go input. It is also not a claim of full IEEE-754
// or full Go runtime conformance. Only the fixed vectors below are pinned;
// unspecified cases (for example non-finite gradients or inputs whose scores
// are not determined) are intentionally not asserted. No production behavior
// is changed: this file only observes MultiKrumSelect.

// TestMultiKrumRuntimePin_FiniteOrderingAndTieBreak pins finite score ordering
// and the index tie-break on two fixed all-finite batches. The first has a
// tie at the selection cutoff; the second has six distinct scores.
func TestMultiKrumRuntimePin_FiniteOrderingAndTieBreak(t *testing.T) {
	t.Run("tie_at_cutoff_breaks_by_lower_index", func(t *testing.T) {
		// n=6, f=0, m=3 -> neighbors = n-f-2 = 4.
		// Candidates 0 and 1 are identical, so their scores tie at 10005;
		// the third slot therefore goes to index 0 by the index tie-break.
		updates := [][]float64{{0}, {0}, {1}, {2}, {100}, {200}}
		gotSelected, gotScores, err := MultiKrumSelect(updates, 0, 3)
		if err != nil {
			t.Fatalf("MultiKrumSelect(tie batch) = %v, %v, %v; want a selection", gotSelected, gotScores, err)
		}
		t.Logf("updates=%v f=0 m=3", updates)
		t.Logf("scores=%v selected=%v", gotScores, gotSelected)

		// scores[i] is the Krum score of updates[i], in input order (not the
		// sorted order). The values are exact small integers.
		wantScores := []float64{10005, 10005, 9804, 9613, 39405, 128805}
		wantSelected := []int{3, 2, 0}
		wantOrder := []int{3, 2, 0, 1, 4, 5}
		if !pinSameFloat64Bits(gotScores, wantScores) {
			t.Fatalf("scores = %v, want %v (per input index, exact bits)", gotScores, wantScores)
		}
		if !pinSameInts(gotSelected, wantSelected) {
			t.Fatalf("selected = %v, want %v", gotSelected, wantSelected)
		}
		if got := pinSortedOrder(gotScores); !pinSameInts(got, wantOrder) {
			t.Fatalf("explicit (score asc, index asc) order = %v, want %v", got, wantOrder)
		}
		if math.Float64bits(gotScores[0]) != math.Float64bits(gotScores[1]) {
			t.Fatalf("candidates 0 and 1 do not tie exactly: %v vs %v", gotScores[0], gotScores[1])
		}
		if pinContainsInt(gotSelected, 1) || !pinContainsInt(gotSelected, 0) {
			t.Fatalf("selected = %v, want tied candidate 0 in slot 3 and not 1", gotSelected)
		}
	})

	t.Run("strict_order_no_tie", func(t *testing.T) {
		// n=6, f=0, m=3 -> neighbors = 4. All six scores are distinct:
		// 284, 237, 173, 165, 629, 35084 for candidates 0..5.
		updates := [][]float64{{0}, {1}, {3}, {7}, {15}, {100}}
		gotSelected, gotScores, err := MultiKrumSelect(updates, 0, 3)
		if err != nil {
			t.Fatalf("MultiKrumSelect(strict batch) = %v, %v, %v; want a selection", gotSelected, gotScores, err)
		}
		t.Logf("updates=%v f=0 m=3", updates)
		t.Logf("scores=%v selected=%v", gotScores, gotSelected)

		wantScores := []float64{284, 237, 173, 165, 629, 35084}
		wantSelected := []int{3, 2, 1}
		wantOrder := []int{3, 2, 1, 0, 4, 5}
		if !pinSameFloat64Bits(gotScores, wantScores) {
			t.Fatalf("scores = %v, want %v (per input index, exact bits)", gotScores, wantScores)
		}
		if !pinSameInts(gotSelected, wantSelected) {
			t.Fatalf("selected = %v, want %v", gotSelected, wantSelected)
		}
		if got := pinSortedOrder(gotScores); !pinSameInts(got, wantOrder) {
			t.Fatalf("explicit (score asc, index asc) order = %v, want %v", got, wantOrder)
		}
	})
}

// TestMultiKrumRuntimePin_OverflowScoresSelectFiniteTopM pins the +Inf score
// case: one candidate's Krum sum overflows to +Inf, but six candidates have
// finite scores and m=3, so the round must select the three smallest finite
// scores and must not reject.
func TestMultiKrumRuntimePin_OverflowScoresSelectFiniteTopM(t *testing.T) {
	// n=7, f=1, m=3 -> neighbors = n-f-2 = 4. Candidate 6 is at 1e154 and
	// its four nearest distances are each ~1e308, so its Krum sum is +Inf.
	// The six tight candidates have finite scores; 6 >= m, so the round must
	// select the three smallest finite scores and must not reject.
	updates := [][]float64{{0}, {1}, {2}, {3}, {4}, {5}, {1e154}}
	gotSelected, gotScores, err := MultiKrumSelect(updates, 1, 3)
	if err != nil {
		t.Fatalf("MultiKrumSelect(+Inf score with 6 finite) = %v, %v, %v; want a selection", gotSelected, gotScores, err)
	}
	t.Logf("updates=%v f=1 m=3", updates)
	t.Logf("scores=%v selected=%v", gotScores, gotSelected)

	// scores[i] is the Krum score of updates[i], in input order. Candidate 6
	// is +Inf; the tight scores are exact integers. Candidates 2/3 tie at 10,
	// 1/4 tie at 15, and 0/5 tie at 30.
	wantScores := []float64{30, 15, 10, 10, 15, 30, math.Inf(1)}
	if !pinSameFloat64Bits(gotScores, wantScores) {
		t.Fatalf("scores = %v, want %v (candidate 6 +Inf, candidates 0-5 finite)", gotScores, wantScores)
	}
	wantSelected := []int{2, 3, 1}
	if !pinSameInts(gotSelected, wantSelected) {
		t.Fatalf("selected = %v, want %v (three smallest finite scores; 2/3 tie at 10, 1/4 tie at 15)", gotSelected, wantSelected)
	}
	if pinContainsInt(gotSelected, 6) {
		t.Fatalf("selected %v includes the +Inf-score candidate 6", gotSelected)
	}
	// The +Inf candidate sorts last under the same comparator, and the
	// selection is the prefix of the finite part of that order.
	wantOrder := []int{2, 3, 1, 4, 0, 5, 6}
	if got := pinSortedOrder(gotScores); !pinSameInts(got, wantOrder) {
		t.Fatalf("explicit (score asc, index asc) order = %v, want %v", got, wantOrder)
	}
	if !math.IsInf(gotScores[6], 1) {
		t.Fatalf("scores[6] = %v, want +Inf (not a large finite sentinel)", gotScores[6])
	}
}

// TestMultiKrumRuntimePin_FewerThanMFiniteScoresRejects pins the fail-closed
// case: five candidates have finite Krum scores and two overflow to +Inf, so
// with m=6 the top-6 would have to include a +Inf candidate whose order
// against another +Inf is not determined. The round must reject with
// errScoreOverflow and no partial results.
func TestMultiKrumRuntimePin_FewerThanMFiniteScoresRejects(t *testing.T) {
	// n=7, f=0, m=6 -> neighbors = 5. Candidates 0-4 are the tight cluster;
	// candidates 5 and 6 are at +/-6e153 and their Krum sums overflow to
	// +Inf. Only 5 scores are finite, so a top-6 would need an overflowing
	// candidate and must reject.
	updates := [][]float64{{0}, {1}, {2}, {3}, {4}, {-6e153}, {6e153}}
	selected, scores, err := MultiKrumSelect(updates, 0, 6)
	if err == nil {
		t.Fatalf("MultiKrumSelect(5 finite < m=6) selected %v with scores %v (err %v); want errScoreOverflow", selected, scores, err)
	}
	if !errors.Is(err, errScoreOverflow) {
		t.Fatalf("error = %v, want errors.Is(err, errScoreOverflow)", err)
	}
	if selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
	}
	t.Logf("updates=%v f=0 m=6 err=%v", updates, err)
	if !strings.Contains(err.Error(), "fewer than m=6") {
		t.Errorf("error %q does not state the fewer-than-m condition", err.Error())
	}
	if !strings.Contains(err.Error(), "candidate 5") {
		t.Errorf("error %q does not name the first overflowing candidate 5", err.Error())
	}
}

// TestMultiKrumRuntimePin_PairwiseDistanceOverflowRejected pins the finite-pair
// squared-distance overflow: the only non-representable pair is (0,3), whose
// squared distance is 1.8225e308, above MaxFloat64. The round must reject with
// errDistanceOverflow and no partial results, naming that pair.
func TestMultiKrumRuntimePin_PairwiseDistanceOverflowRejected(t *testing.T) {
	// n=4, f=0, m=2 -> neighbors = 2. The only pair whose squared distance is
	// not representable is (0,3): (1.35e154)^2 = 1.8225e308 > MaxFloat64.
	// The nearest competing pair (1,3) is (1.25e154)^2 = 1.5625e308, finite.
	updates := [][]float64{{0}, {1e153}, {1e154}, {1.35e154}}
	selected, scores, err := MultiKrumSelect(updates, 0, 2)
	if err == nil {
		t.Fatalf("MultiKrumSelect(distance overflow) selected %v with scores %v (err %v); want errDistanceOverflow", selected, scores, err)
	}
	if !errors.Is(err, errDistanceOverflow) {
		t.Fatalf("error = %v, want errors.Is(err, errDistanceOverflow)", err)
	}
	if selected != nil || scores != nil {
		t.Fatalf("rejection returned partial results: selected=%v scores=%v, want nil/nil", selected, scores)
	}
	t.Logf("updates=%v f=0 m=2 err=%v", updates, err)
	if !strings.Contains(err.Error(), "between gradients 0 and 3") {
		t.Errorf("error %q does not name the overflowing pair 0/3", err.Error())
	}

	// Independently verify the fixed vector: the named pair really exceeds
	// MaxFloat64 and every other pair is finite, so this is a distance
	// overflow and not a score overflow or a non-finite input.
	max := new(big.Rat).SetFloat64(math.MaxFloat64)
	overflowPairs := 0
	for i := 0; i < len(updates); i++ {
		for j := i + 1; j < len(updates); j++ {
			d := pinExactSquaredDistance(updates[i], updates[j])
			if d.Cmp(max) > 0 {
				overflowPairs++
				if i != 0 || j != 3 {
					t.Errorf("unexpected overflowing pair %d/%d (exact %s), want only 0/3", i, j, d.RatString())
				}
			}
		}
	}
	if overflowPairs != 1 {
		t.Errorf("overflowing pairs = %d, want exactly 1 (0/3)", overflowPairs)
	}
	for i, g := range updates {
		for j, v := range g {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				t.Errorf("gradient %d component %d is non-finite (%v), but the case is specified as finite", i, j, v)
			}
		}
	}
}

// pinSortedOrder returns the indices ordered by the (score ascending, index
// ascending) comparator, using an independent insertion sort rather than the
// production sort call. +Inf sorts above every finite score.
func pinSortedOrder(scores []float64) []int {
	idx := make([]int, len(scores))
	for i := range idx {
		idx[i] = i
	}
	for i := 1; i < len(idx); i++ {
		for j := i; j > 0; j-- {
			a, b := idx[j-1], idx[j]
			if scores[a] < scores[b] || (scores[a] == scores[b] && a < b) {
				break
			}
			idx[j-1], idx[j] = idx[j], idx[j-1]
		}
	}
	return idx
}

// pinExactSquaredDistance returns the exact squared L2 distance of the float64
// inputs, using the exact binary values those float64s represent. It is used
// only to verify that a fixed pair really overflows float64.
func pinExactSquaredDistance(a, b []float64) *big.Rat {
	sum := new(big.Rat)
	for i := range a {
		d := new(big.Rat).Sub(new(big.Rat).SetFloat64(a[i]), new(big.Rat).SetFloat64(b[i]))
		sum.Add(sum, new(big.Rat).Mul(d, d))
	}
	return sum
}

func pinSameInts(got, want []int) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func pinSameFloat64Bits(got, want []float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if math.Float64bits(got[i]) != math.Float64bits(want[i]) {
			return false
		}
	}
	return true
}

func pinContainsInt(xs []int, want int) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}
