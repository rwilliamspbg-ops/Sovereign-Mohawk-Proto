package internal

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"sort"
	"testing"
)

// Exact-arithmetic reference for the Multi-Krum selection and mean.
//
// This is deliberately naive: every pairwise squared distance and every
// k-nearest score is computed in *big.Rat from the exact rational values of
// the float64 inputs (no float64 intermediate rounding), the k smallest
// distances per row are summed exactly, and candidates are ordered by
// (exact score, ascending index) -- the same order MultiKrumSelect documents.
// It is used as an oracle on small integer grids where float64 cannot
// overflow, so any disagreement is a real selection/mean bug rather than a
// rounding difference. It is not a proof and it does not model the float64
// overflow paths (those are covered by the runtime-pin tests).
//
// The mean helper returns the correctly rounded float64 of the exact rational
// mean, so it is the best possible float64 answer, not a re-implementation of
// the Go summation order.

// exactSqDist returns the exact squared Euclidean distance between a and b.
func exactRationalSqDist(a, b []float64) *big.Rat {
	sum := new(big.Rat)
	for i := range a {
		diff := new(big.Rat).Sub(new(big.Rat).SetFloat64(a[i]), new(big.Rat).SetFloat64(b[i]))
		sum.Add(sum, new(big.Rat).Mul(diff, diff))
	}
	return sum
}

type exactScored struct {
	index int
	score *big.Rat
}

// exactReferenceSelect implements the documented Multi-Krum selection with
// exact rational distances/scores. m <= 0 means the default n-f-2; m > n-f is
// capped to n-f, matching MultiKrumSelect.
func exactReferenceSelect(updates [][]float64, f, m int) ([]int, error) {
	n := len(updates)
	if n == 0 {
		return nil, fmt.Errorf("reference: empty update set")
	}
	if f < 0 {
		return nil, fmt.Errorf("reference: negative f")
	}
	if n <= 2*f+2 {
		return nil, fmt.Errorf("reference: n=%d is not > 2f+2=%d", n, 2*f+2)
	}
	dim := len(updates[0])
	for i, g := range updates {
		if len(g) != dim {
			return nil, fmt.Errorf("reference: gradient %d has dimension %d, want %d", i, len(g), dim)
		}
		for j, v := range g {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("reference: gradient %d component %d is non-finite", i, j)
			}
		}
	}
	// The score window is always n-f-2 (the Krum k-nearest sum); m only
	// controls how many candidates are selected, capped at n-f. Using m as
	// the score window would test a different algorithm.
	scoreK := n - f - 2
	selectK := scoreK
	if m > 0 {
		selectK = m
	}
	if selectK > n-f {
		selectK = n - f
	}
	if selectK <= 0 {
		return nil, fmt.Errorf("reference: selected count k=%d is not positive", selectK)
	}

	dists := make([][]*big.Rat, n)
	for i := range dists {
		dists[i] = make([]*big.Rat, n)
		for j := range dists[i] {
			dists[i][j] = new(big.Rat)
		}
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := exactRationalSqDist(updates[i], updates[j])
			dists[i][j] = d
			dists[j][i] = d
		}
	}

	ranked := make([]exactScored, n)
	for i := 0; i < n; i++ {
		row := make([]*big.Rat, 0, n-1)
		for j := 0; j < n; j++ {
			if j != i {
				row = append(row, dists[i][j])
			}
		}
		sort.Slice(row, func(a, b int) bool { return row[a].Cmp(row[b]) < 0 })
		sum := new(big.Rat)
		for k2 := 0; k2 < scoreK; k2++ {
			sum.Add(sum, row[k2])
		}
		ranked[i] = exactScored{index: i, score: sum}
	}
	sort.Slice(ranked, func(a, b int) bool {
		if c := ranked[a].score.Cmp(ranked[b].score); c != 0 {
			return c < 0
		}
		return ranked[a].index < ranked[b].index
	})
	selected := make([]int, selectK)
	for i := 0; i < selectK; i++ {
		selected[i] = ranked[i].index
	}
	return selected, nil
}

// exactMean returns the correctly rounded float64 elementwise mean of the
// selected updates, computed in exact rational arithmetic.
func exactMean(updates [][]float64, selected []int) []float64 {
	dim := len(updates[selected[0]])
	mean := make([]float64, dim)
	for j := 0; j < dim; j++ {
		sum := new(big.Rat)
		for _, idx := range selected {
			sum.Add(sum, new(big.Rat).SetFloat64(updates[idx][j]))
		}
		sum.Quo(sum, new(big.Rat).SetInt64(int64(len(selected))))
		f, _ := sum.Float64()
		mean[j] = f
	}
	return mean
}

// sameFloatWithin2ULP reports whether got equals want or sits within two
// representable float64 steps of it. Used only for means, where the Go
// implementation may sum then scale (rounding 1/m separately) while the
// reference is correctly rounded; the selected sets are compared exactly.
func sameFloatWithin2ULP(got, want float64) bool {
	if got == want {
		return true
	}
	if math.IsNaN(got) || math.IsNaN(want) || math.IsInf(got, 0) || math.IsInf(want, 0) {
		return false
	}
	up, down := want, want
	for i := 0; i < 2; i++ {
		up = math.Nextafter(up, math.Inf(1))
		down = math.Nextafter(down, math.Inf(-1))
		if got == up || got == down {
			return true
		}
	}
	return false
}

// smallIntGradients builds a deterministic finite batch from a small integer
// grid: exact float64 values, ties common, distances and sums exact, and far
// too small for any squared distance or score sum to overflow.
func smallIntGradients(rng *rand.Rand, n, dim, span int) [][]float64 {
	updates := make([][]float64, n)
	for i := range updates {
		row := make([]float64, dim)
		for j := range row {
			row[j] = float64(rng.IntN(2*span+1) - span)
		}
		updates[i] = row
	}
	return updates
}

// TestMultiKrumSelect_MatchesExactArithmeticReference differentially tests the
// real MultiKrumSelect/MultiKrumAggregate against the exact rational reference
// over hundreds of small finite batches, including ties, explicit m, the
// default m, and m above the cap. It checks the selected set (exact, order
// included), every reported score (bit-exact: small-integer scores are
// exactly representable), and the aggregate mean (within 2 ulp of the exact
// rational mean).
func TestMultiKrumSelect_MatchesExactArithmeticReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x5EED, 1))
	const trials = 300
	for iter := 0; iter < trials; iter++ {
		n := 4 + rng.IntN(6) // 4..9
		f := rng.IntN((n-3)/2 + 1)
		if n <= 2*f+2 {
			continue // generator guard; should not happen
		}
		dim := 1 + rng.IntN(3)
		updates := smallIntGradients(rng, n, dim, 8)

		var m int
		switch rng.IntN(5) {
		case 0:
			m = 0 // default n-f-2
		case 1:
			m = 1 + rng.IntN(n) // 1..n, may exceed n-f and hit the cap
		case 2:
			m = n - f - 2 // explicit default
		case 3:
			m = n - f + 1 + rng.IntN(4) // above the cap
		default:
			m = rng.IntN(n + 1) // includes 0 and every m
		}

		want, err := exactReferenceSelect(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: exact reference failed (n=%d f=%d m=%d dim=%d): %v", iter, n, f, m, dim, err)
		}
		got, scores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumSelect(n=%d f=%d m=%d dim=%d) = %v; updates=%v", iter, n, f, m, dim, err, updates)
		}
		if !pinSameInts(got, want) {
			t.Fatalf("iter %d: selected %v, exact-arithmetic reference %v (n=%d f=%d m=%d dim=%d)\nupdates=%v\nscores=%v",
				iter, got, want, n, f, m, dim, updates, scores)
		}
		if len(got) != len(want) {
			t.Fatalf("iter %d: len(selected) = %d, want %d", iter, len(got), len(want))
		}
		// Reported scores equal the exact scores bit-for-bit: with integer
		// coordinates in [-8,8] and dim <= 3 every distance and k-sum is a
		// small integer, so any difference is a real computation bug.
		for i := range updates {
			exactScore := new(big.Rat)
			row := make([]*big.Rat, 0, n-1)
			for j := range updates {
				if j != i {
					row = append(row, exactRationalSqDist(updates[i], updates[j]))
				}
			}
			sort.Slice(row, func(a, b int) bool { return row[a].Cmp(row[b]) < 0 })
			scoreK := n - f - 2 // the Krum score window, independent of m
			for k2 := 0; k2 < scoreK; k2++ {
				exactScore.Add(exactScore, row[k2])
			}
			wantScore, _ := exactScore.Float64()
			if math.Float64bits(scores[i]) != math.Float64bits(wantScore) {
				t.Fatalf("iter %d: score[%d] = %v, exact score = %v (n=%d f=%d m=%d)\nupdates=%v",
					iter, i, scores[i], wantScore, n, f, m, updates)
			}
		}

		// Aggregate: same selection and mean equal to the exact rational mean
		// of the selected set (within 2 ulp for the sum-then-scale rounding).
		mean, selected2, _, err := MultiKrumAggregate(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumAggregate = %v", iter, err)
		}
		if !pinSameInts(selected2, want) {
			t.Fatalf("iter %d: aggregate selected %v, select selected %v, reference %v", iter, selected2, got, want)
		}
		wantMean := exactMean(updates, want)
		for j := range wantMean {
			if !sameFloatWithin2ULP(mean[j], wantMean[j]) {
				t.Fatalf("iter %d: mean[%d] = %v, exact mean = %v (selected %v, n=%d f=%d m=%d)",
					iter, j, mean[j], wantMean[j], want, n, f, m)
			}
			if math.IsNaN(mean[j]) || math.IsInf(mean[j], 0) {
				t.Fatalf("iter %d: mean[%d] = %v, want finite", iter, j, mean[j])
			}
		}
	}
}

// TestMultiKrumSelectExactF_MatchesExactArithmeticReference checks the exact-f
// variant against the same oracle: it must equal the n-f selection and drop
// exactly f candidates, not the default n-f-2.
func TestMultiKrumSelectExactF_MatchesExactArithmeticReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(0xF00D, 2))
	for iter := 0; iter < 100; iter++ {
		n := 5 + rng.IntN(6) // 5..10
		f := 1 + rng.IntN((n-4)/2+1)
		if n <= 2*f+2 {
			continue
		}
		dim := 1 + rng.IntN(2)
		updates := smallIntGradients(rng, n, dim, 6)

		got, _, err := MultiKrumSelectExactF(updates, f)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumSelectExactF(n=%d f=%d) = %v; updates=%v", iter, n, f, err, updates)
		}
		want, err := exactReferenceSelect(updates, f, n-f)
		if err != nil {
			t.Fatalf("iter %d: exact reference: %v", iter, err)
		}
		if !pinSameInts(got, want) {
			t.Fatalf("iter %d: exact-f selected %v, reference(m=n-f) %v (n=%d f=%d)\nupdates=%v", iter, got, want, n, f, updates)
		}
		if len(got) != n-f {
			t.Fatalf("iter %d: len(exact-f) = %d, want n-f = %d", iter, len(got), n-f)
		}
		// The default m = n-f-2 selection must be a prefix-subset of the
		// exact-f set (same ranking, shorter prefix) on all-finite inputs.
		def, _, err := MultiKrumSelect(updates, f, 0)
		if err != nil {
			t.Fatalf("iter %d: default MultiKrumSelect: %v", iter, err)
		}
		inExact := make(map[int]struct{}, len(got))
		for _, idx := range got {
			inExact[idx] = struct{}{}
		}
		for _, idx := range def {
			if _, ok := inExact[idx]; !ok {
				t.Fatalf("iter %d: default selection %v is not a subset of exact-f %v", iter, def, got)
			}
		}
	}
}

// TestMultiKrumSelect_InvariantsOnRandomFiniteInputs checks the postconditions
// and the "no silent fallback" invariants over many all-finite small batches:
// selected size equals the requested/capped size, indices are valid and unique,
// selected scores are finite, results are deterministic, the default m is
// bit-identical to the explicit m=n-f-2, and m above n-f is capped rather
// than rejected or ignored.
func TestMultiKrumSelect_InvariantsOnRandomFiniteInputs(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x1234567, 3))
	const trials = 200
	for iter := 0; iter < trials; iter++ {
		n := 3 + rng.IntN(8) // 3..10
		f := rng.IntN((n-2)/2 + 1)
		if n <= 2*f+2 {
			continue
		}
		dim := 1 + rng.IntN(3)
		updates := smallIntGradients(rng, n, dim, 6)
		cap := n - f
		defaultM := n - f - 2

		m := []int{0, 1, cap - 1, cap, cap + 1 + rng.IntN(5), n + 1 + rng.IntN(3)}
		for _, mm := range m {
			if mm < 0 {
				continue
			}
			wantLen := defaultM
			if mm > 0 {
				wantLen = mm
			}
			if wantLen > cap {
				wantLen = cap
			}
			if wantLen <= 0 {
				// n-f-2 could be 0 only when n == 2f+2, which is excluded.
				wantLen = 1
			}

			selected, scores, err := MultiKrumSelect(updates, f, mm)
			if err != nil {
				t.Fatalf("iter %d m=%d: MultiKrumSelect = %v; all-finite small inputs must not error; updates=%v", iter, mm, err, updates)
			}
			if len(selected) != wantLen {
				t.Fatalf("iter %d m=%d: len(selected) = %d, want %d (n=%d f=%d cap=%d default=%d)",
					iter, mm, len(selected), wantLen, n, f, cap, defaultM)
			}
			seen := make(map[int]struct{}, len(selected))
			for _, idx := range selected {
				if idx < 0 || idx >= n {
					t.Fatalf("iter %d m=%d: selected index %d out of range [0,%d)", iter, mm, idx, n)
				}
				if _, dup := seen[idx]; dup {
					t.Fatalf("iter %d m=%d: duplicate selected index %d in %v", iter, mm, idx, selected)
				}
				seen[idx] = struct{}{}
				if math.IsNaN(scores[idx]) || math.IsInf(scores[idx], 0) {
					t.Fatalf("iter %d m=%d: selected candidate %d has non-finite score %v", iter, mm, idx, scores[idx])
				}
			}
			if len(scores) != n {
				t.Fatalf("iter %d m=%d: len(scores) = %d, want n = %d", iter, mm, len(scores), n)
			}

			// Determinism: a repeat call must return the same selection and
			// bit-identical scores.
			again, againScores, err := MultiKrumSelect(updates, f, mm)
			if err != nil {
				t.Fatalf("iter %d m=%d: repeat call failed: %v", iter, mm, err)
			}
			if !pinSameInts(selected, again) || !pinSameFloat64Bits(scores, againScores) {
				t.Fatalf("iter %d m=%d: non-deterministic result: %v/%v vs %v/%v", iter, mm, selected, scores, again, againScores)
			}

			// Default m is bit-identical to the explicit n-f-2.
			if mm == 0 {
				explicit, explicitScores, err := MultiKrumSelect(updates, f, defaultM)
				if err != nil {
					t.Fatalf("iter %d: explicit default m=%d: %v", iter, defaultM, err)
				}
				if !pinSameInts(selected, explicit) || !pinSameFloat64Bits(scores, explicitScores) {
					t.Fatalf("iter %d: default m=0 %v/%v != explicit m=%d %v/%v",
						iter, selected, scores, defaultM, explicit, explicitScores)
				}
			}

			// All-finite inputs must not error and must not be treated as
			// score-overflow: every reported score is finite here.
			for i, s := range scores {
				if math.IsInf(s, 0) || math.IsNaN(s) {
					t.Fatalf("iter %d m=%d: all-finite input produced non-finite score %d = %v", iter, mm, i, s)
				}
			}
		}
	}
}

// TestMultiKrumSelect_NoSilentFallbackOnError asserts that every rejected
// input returns no selection and no mean, and that a plain mean over the same
// input would be contaminated/non-finite, so the error is a rejection rather
// than a silent fallback. The sentinels distinguish input, distance-overflow,
// score-overflow, and mean failures.
func TestMultiKrumSelect_NoSilentFallbackOnError(t *testing.T) {
	nan := math.NaN()
	inf := math.Inf(1)
	cases := []struct {
		name    string
		updates [][]float64
		f       int
		m       int
		wantIs  error
	}{
		{"empty", nil, 0, 0, nil},
		{"negative f", [][]float64{{0}, {1}, {2}}, -1, 0, nil}, // checked by message only
		{"dimension mismatch", [][]float64{{0, 0}, {1}}, 0, 1, nil},
		{"n at envelope", [][]float64{{0}, {1}, {2}, {3}}, 1, 0, nil},
		{"nan in would-be-selected", [][]float64{{0}, {nan}, {2}, {3}, {4}}, 1, 3, errNonFiniteGradient},
		{"inf in unselected outlier", [][]float64{{0}, {1}, {2}, {3}, {4}, {inf}}, 1, 3, errNonFiniteGradient},
		{"distance overflow", [][]float64{{0}, {1e153}, {1e154}, {1.35e154}}, 0, 2, errDistanceOverflow},
		{"score overflow below m", [][]float64{{0}, {1}, {2}, {3}, {4}, {-6e153}, {6e153}}, 0, 6, errScoreOverflow},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			selected, scores, err := MultiKrumSelect(tc.updates, tc.f, tc.m)
			if err == nil {
				t.Fatalf("MultiKrumSelect succeeded (selected %v, scores %v); this input must be rejected", selected, scores)
			}
			if selected != nil || scores != nil {
				t.Fatalf("rejection returned partial results: selected=%v scores=%v; the API must not fall back", selected, scores)
			}
			if tc.wantIs != nil && !errors.Is(err, tc.wantIs) {
				t.Fatalf("error = %v, want errors.Is(err, %v)", err, tc.wantIs)
			}
			// No mean may be published either: MultiKrumAggregate must fail
			// with the same sentinel and return nil components.
			mean, sel, sc, err := MultiKrumAggregate(tc.updates, tc.f, tc.m)
			if err == nil {
				t.Fatalf("MultiKrumAggregate succeeded (mean %v, selected %v) on an input MultiKrumSelect rejects", mean, sel)
			}
			if mean != nil || sel != nil || sc != nil {
				t.Fatalf("MultiKrumAggregate returned partial results on rejection: mean=%v selected=%v scores=%v", mean, sel, sc)
			}
			if tc.wantIs != nil && !errors.Is(err, tc.wantIs) {
				t.Fatalf("aggregate error = %v, want errors.Is(err, %v)", err, tc.wantIs)
			}
			// Demonstrate the fallback that must NOT happen: for the
			// non-finite and dimension cases a naive elementwise mean would
			// produce NaN/panic-free garbage, which is why the selector
			// rejects instead.
			if tc.name == "nan in would-be-selected" || tc.name == "inf in unselected outlier" {
				plain := make([]float64, len(tc.updates[0]))
				for _, g := range tc.updates {
					for j := range plain {
						plain[j] += g[j]
					}
				}
				for j := range plain {
					plain[j] /= float64(len(tc.updates))
				}
				if !hasNonFinite(plain) {
					t.Fatalf("test setup: naive mean %v is finite, so this case does not demonstrate the rejected fallback", plain)
				}
			}
		})
	}
}

func hasNonFinite(values []float64) bool {
	for _, v := range values {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return true
		}
	}
	return false
}

func allIndices(n int) []int {
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	return idx
}
