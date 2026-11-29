package internal

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"sort"
	"testing"
)

// Randomized differential test between Go's real MultiKrumSelect and an
// independent Go transcription of the Lean spec
// (Specification.multiKrumSelectManyImpl / neighborScore / sqDist in
// proofs/Specification/System.lean).
//
// Why a transcription rather than calling Lean: Lean cannot invoke Go and Go
// cannot invoke Lean, so the two sides can only be compared through a shared
// artifact. The pinned `#eval` vectors in multikrum_lean_correspondence_test.go
// are one such artifact, but they cover four hand-picked inputs. This test
// re-derives the spec side independently in Go and compares it against the real
// implementation over thousands of random configurations.
//
// Exactness. Go's squaredL2 uses a 4-way unrolled accumulation, while the Lean
// spec folds sequentially (`(List.zipWith …).foldl (fun acc x => acc + x) 0.0`).
// Those differ in floating-point association, so a comparison on arbitrary
// floats could disagree in the last bit and flip a near-tie. The generator below
// therefore draws gradients from a small integer grid: squared distances and
// their sums are then exactly representable, the two summation orders agree
// bit-for-bit, and any disagreement is a real semantic difference rather than
// rounding noise. Integer grids also make exact score ties common, which
// exercises the lower-index-wins tie-break.

var (
	diffIterations = flag.Int("multikrum-diff-iterations", 2000, "randomized Multi-Krum differential configurations")
	diffSeed       = flag.Int64("multikrum-diff-seed", 20261118, "RNG seed for the Multi-Krum differential test")
)

// specSqDist transcribes Specification.sqDist exactly: a sequential fold in
// index order, NOT Go's unrolled squaredL2.
func specSqDist(a, b []float64) float64 {
	sum := 0.0
	for i := 0; i < len(a) && i < len(b); i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	return sum
}

// specNeighborScore transcribes Specification.neighborScore.
func specNeighborScore(gradients [][]float64, idx, k int) float64 {
	if idx < 0 || idx >= len(gradients) {
		return 0.0
	}
	g := gradients[idx]
	dists := make([]float64, 0, len(gradients))
	for j, h := range gradients {
		if j == idx {
			continue
		}
		dists = append(dists, specSqDist(g, h))
	}
	sort.Float64s(dists)
	if k > len(dists) {
		k = len(dists)
	}
	sum := 0.0
	for _, x := range dists[:k] {
		sum += x
	}
	return sum
}

type specPair struct {
	idx   int
	score float64
}

// specMultiKrumSelectMany transcribes Specification.multiKrumSelectManyImpl with
// Go's precondition and m-handling. Ranking is a stable ascending sort by score,
// which matches sortAscByScore's stable insertion sort; Go's own ranking breaks
// ties by index explicitly, so the two agree.
func specMultiKrumSelectMany(updates [][]float64, f, m int) ([]int, error) {
	n := len(updates)
	if n == 0 {
		return nil, errors.New("multi-krum requires at least one update")
	}
	if f < 0 {
		return nil, errors.New("multi-krum requires non-negative f")
	}
	if n <= 2*f+2 {
		return nil, fmt.Errorf("multi-krum requires n > 2f+2 (n=%d f=%d)", n, f)
	}
	neighbors := n - f - 2
	if neighbors <= 0 {
		return nil, errors.New("invalid multi-krum neighbor count")
	}
	if m <= 0 {
		m = neighbors
	}
	// Mirrors the runtime's safety cap: selecting n candidates would retain
	// every Byzantine update, so MultiKrumSelect never selects more than n-f.
	// This is a deliberate divergence from the raw Lean `.take m` spec, which
	// has no such cap; it is the guard that finding F9 (Multi-Krum selection
	// count) requires. See docs/REVIEW_PACKET_MULTIKRUM.md.
	if m > n-f {
		m = n - f
	}
	// Lean's internal clamp: Nat.min k (gradients.length - 1). Under the
	// precondition this never fires (Refinement.go_neighbors_no_clamp), but the
	// transcription keeps it so the two sides stay comparable.
	k := neighbors
	if k > n-1 {
		k = n - 1
	}

	scored := make([]specPair, 0, n)
	for i := 0; i < n; i++ {
		scored = append(scored, specPair{idx: i, score: specNeighborScore(updates, i, k)})
	}
	sort.SliceStable(scored, func(a, b int) bool { return scored[a].score < scored[b].score })

	out := make([]int, 0, m)
	for i := 0; i < m; i++ {
		out = append(out, scored[i].idx)
	}
	return out, nil
}

// gridUpdates draws n gradients of the given dimension with integer coordinates
// in [-span, span], so every squared distance and score is exactly representable.
func gridUpdates(rng *rand.Rand, n, dim, span int) [][]float64 {
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, dim)
		for j := range out[i] {
			out[i][j] = float64(rng.Intn(2*span+1) - span)
		}
	}
	return out
}

func TestMultiKrumSelect_DifferentialAgainstLeanSpec(t *testing.T) {
	rng := rand.New(rand.NewSource(*diffSeed))

	for iter := 0; iter < *diffIterations; iter++ {
		n := 3 + rng.Intn(10) // 3..12
		f := rng.Intn((n - 3) / 2 + 1)
		if n <= 2*f+2 {
			t.Fatalf("iter %d: generator produced n=%d f=%d outside the envelope", iter, n, f)
		}
		dim := 1 + rng.Intn(3)
		span := 1 + rng.Intn(3)
		updates := gridUpdates(rng, n, dim, span)

		// Exercise m <= 0, 1 <= m <= n, and m > n.
		var m int
		switch rng.Intn(4) {
		case 0:
			m = -1
		case 1:
			m = 1 + rng.Intn(n)
		case 2:
			m = n + 1 + rng.Intn(3)
		default:
			m = 1
		}

		want, err := specMultiKrumSelectMany(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: spec transcription failed (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		got, _, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumSelect failed (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		if len(got) != len(want) {
			t.Fatalf("iter %d: n=%d f=%d m=%d dim=%d span=%d: len(got)=%d, len(want)=%d\ngot:  %v\nwant: %v\nupdates: %v",
				iter, n, f, m, dim, span, len(got), len(want), got, want, updates)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("iter %d: n=%d f=%d m=%d dim=%d span=%d: selected[%d]=%d, want %d\ngot:  %v\nwant: %v\nupdates: %v",
					iter, n, f, m, dim, span, i, got[i], want[i], got, want, updates)
			}
		}
	}
}

// TestMultiKrumSelect_DifferentialTieHeavy hammers the tie-break: dimension 1
// with coordinates in {-1, 0, 1} makes exact score ties the common case, so a
// disagreement in the lower-index-wins rule cannot hide behind distinct scores.
func TestMultiKrumSelect_DifferentialTieHeavy(t *testing.T) {
	rng := rand.New(rand.NewSource(*diffSeed + 1))

	for iter := 0; iter < *diffIterations; iter++ {
		n := 3 + rng.Intn(8)
		f := rng.Intn((n - 3) / 2 + 1)
		updates := gridUpdates(rng, n, 1, 1)
		m := 1 + rng.Intn(n)

		want, err := specMultiKrumSelectMany(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: spec transcription failed (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		got, _, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumSelect failed (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		if len(got) != len(want) {
			t.Fatalf("iter %d: n=%d f=%d m=%d: len(got)=%d, len(want)=%d\ngot:  %v\nwant: %v\nupdates: %v",
				iter, n, f, m, len(got), len(want), got, want, updates)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("iter %d: n=%d f=%d m=%d: selected[%d]=%d, want %d\ngot:  %v\nwant: %v\nupdates: %v",
					iter, n, f, m, i, got[i], want[i], got, want, updates)
			}
		}
	}
}

// ---------------------------------------------------------------------------
// WS6 external-reviewer packet: edge-case differential coverage.
//
// The two tests above deliberately draw from an integer grid so that every
// squared distance and score is exactly representable. That is the right
// domain for a semantic comparison, but it also hides three genuine
// differences between the deployed Go path and the Lean spec transcription:
//
//   F1. squaredL2 (internal/multikrum.go:120) accumulates four products per
//       iteration, while Specification.sqDist (System.lean:38) folds
//       sequentially. For dimension >= 5 and non-exact binary64 operands the
//       two associations differ by one ULP, which can flip a near-tie winner.
//   F2. squaredL2 clamps NaN/Inf sums to math.MaxFloat64; the spec has no
//       such guard.
//   F3. Consequently NaN inputs are ranked differently: Go's guard produces a
//       finite cap and its explicit index tie-break still selects a finite
//       candidate, while the spec propagates NaN into a stable score sort that
//       keeps the NaN candidate at its original index.
//
// These are CHARACTERIZATION tests: they pin the divergences so a reviewer
// can see them, and they fail if the behaviour changes so the review packet
// must be revisited. They are ordinary Go tests (no new workflow, no required
// CI gate) and they never skip. Full analysis lives in
// docs/REVIEW_PACKET_MULTIKRUM.md.
// ---------------------------------------------------------------------------

// specScores transcribes Specification.neighborScore for every candidate with
// Go's derived neighbor count k = n - f - 2. The Lean clamp at
// Nat.min k (n-1) is reproduced for completeness; inside Go's n > 2f+2
// envelope it never fires (Refinement.go_neighbors_no_clamp).
func specScores(updates [][]float64, f int) []float64 {
	n := len(updates)
	k := n - f - 2
	if k > n-1 {
		k = n - 1
	}
	out := make([]float64, n)
	for i := range updates {
		out[i] = specNeighborScore(updates, i, k)
	}
	return out
}

func sameIndices(a, b []int) bool {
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

// TestMultiKrumDifferential_EdgeRepresentableCasesAgree covers ties, duplicates,
// near-equal-but-exactly-representable scores, and float32/float64 boundary
// values. All scores here are exactly representable and dimension <= 4, so the
// four-way unrolled accumulation and the sequential fold agree bit-for-bit:
// these cases MUST match the spec in both selection and score.
func TestMultiKrumDifferential_EdgeRepresentableCasesAgree(t *testing.T) {
	f32max := float64(math.Float32frombits(0x7f7fffff))
	cases := []struct {
		name    string
		updates [][]float64
		f       int
		m       int
	}{
		{
			name: "all_ties_lowest_indices_win",
			updates: [][]float64{
				{1, 2, 3}, {1, 2, 3}, {1, 2, 3}, {1, 2, 3}, {1, 2, 3},
			},
			f: 1, m: 3,
		},
		{
			name: "duplicate_gradients",
			updates: [][]float64{
				{0, 0}, {0, 0}, {1, 1}, {1, 1}, {2, 2}, {2, 2},
			},
			f: 1, m: 2,
		},
		{
			name: "near_equal_but_exact_scores",
			updates: [][]float64{
				{0, 0}, {0.5, 0}, {1, 0}, {1.5, 0}, {2, 0},
			},
			f: 1, m: 2,
		},
		{
			name: "float32_boundary_values_are_read_as_float64",
			updates: [][]float64{
				{f32max, 0}, {f32max - 1, 0}, {0, 0}, {1, 1}, {2, 2},
			},
			f: 1, m: 2,
		},
		{
			name: "float64_underflow_and_large_finite",
			updates: [][]float64{
				{math.SmallestNonzeroFloat64, 0}, {math.SmallestNonzeroFloat64 * 2, 0},
				{math.MaxFloat64 / 1e300, 0}, {0, 0}, {1, 1},
			},
			f: 1, m: 2,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, gotScores, err := MultiKrumSelect(c.updates, c.f, c.m)
			if err != nil {
				t.Fatalf("MultiKrumSelect: %v", err)
			}
			want, err := specMultiKrumSelectMany(c.updates, c.f, c.m)
			if err != nil {
				t.Fatalf("spec transcription: %v", err)
			}
			if !sameIndices(got, want) {
				t.Fatalf("selection: got %v, spec %v", got, want)
			}
			wantScores := specScores(c.updates, c.f)
			for i := range gotScores {
				if gotScores[i] != wantScores[i] {
					t.Fatalf("scores[%d]: got %.17g, spec %.17g", i, gotScores[i], wantScores[i])
				}
			}
		})
	}
}

// TestMultiKrumDifferential_KnownSummationOrderFlip pins finding F1: a finite,
// exactly-specified binary64 input on which the two accumulation orders rank
// two candidates in opposite directions and therefore select different
// indices. Candidate 1 is a permutation of candidate 0; their exact squared
// distance to the common far vector is identical, so only association differs.
func TestMultiKrumDifferential_KnownSummationOrderFlip(t *testing.T) {
	base := []float64{1, 1, 1, 1, 0.1, 0.1, 0.1, 0.1}
	perm := []float64{1, 0.1, 0.1, 1, 0.1, 1, 1, 0.1}
	far := []float64{1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000}
	far2 := []float64{2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000}
	updates := [][]float64{base, perm, far, far2}

	goSel, goScores, err := MultiKrumSelect(updates, 0, 1)
	if err != nil {
		t.Fatalf("MultiKrumSelect: %v", err)
	}
	specSel, err := specMultiKrumSelectMany(updates, 0, 1)
	if err != nil {
		t.Fatalf("spec transcription: %v", err)
	}
	specScoreVals := specScores(updates, 0)

	t.Logf("F1 KNOWN DIVERGENCE (summation order): Go selected %v with scores %.17g; spec selected %v with scores %.17g",
		goSel, goScores[:2], specSel, specScoreVals[:2])
	t.Logf("F1 distance-level cause: squaredL2(base,far)=%.17g specSqDist(base,far)=%.17g; squaredL2(perm,far)=%.17g specSqDist(perm,far)=%.17g",
		squaredL2(base, far), specSqDist(base, far), squaredL2(perm, far), specSqDist(perm, far))

	if sameIndices(goSel, specSel) {
		t.Fatalf("F1 no longer reproduces (Go and spec now agree); update finding F1 in docs/REVIEW_PACKET_MULTIKRUM.md")
	}
}

// TestMultiKrumDifferential_KnownOverflowGuard pins finding F2: squaredL2
// clamps a NaN/Inf sum to MaxFloat64 whereas Specification.sqDist propagates
// the IEEE value. The guard is load-bearing for F3 but is itself a deviation.
func TestMultiKrumDifferential_KnownOverflowGuard(t *testing.T) {
	a := []float64{1e200, 1e200}
	z := []float64{0, 0}
	goDist := squaredL2(a, z)
	specDist := specSqDist(a, z)
	t.Logf("F2 KNOWN DIVERGENCE (overflow guard): squaredL2=%v (MaxFloat64=%v), specSqDist=%v (IsInf=%v)",
		goDist, goDist == math.MaxFloat64, specDist, math.IsInf(specDist, 1))
	if goDist != math.MaxFloat64 {
		t.Errorf("F2: expected Go guard to clamp to MaxFloat64, got %v", goDist)
	}
	if !math.IsInf(specDist, 1) {
		t.Errorf("F2: expected spec distance +Inf, got %v", specDist)
	}
}

// TestMultiKrumDifferential_KnownNaNDivergence pins finding F3: a NaN gradient
// component makes Go's guarded score finite (+Inf after summing caps) while
// the spec propagates NaN into a stable sort, so the two paths select
// different indices. This is the empirical demonstration that the non-NaN
// side condition of FloatOrderLaws is load-bearing, not cosmetic.
func TestMultiKrumDifferential_KnownNaNDivergence(t *testing.T) {
	updates := [][]float64{{0, 0}, {1, 1}, {2, 2}, {3, 3}, {math.NaN(), 0}}
	goSel, goScores, err := MultiKrumSelect(updates, 1, 1)
	if err != nil {
		t.Fatalf("MultiKrumSelect: %v", err)
	}
	specSel, err := specMultiKrumSelectMany(updates, 1, 1)
	if err != nil {
		t.Fatalf("spec transcription: %v", err)
	}
	specScoreVals := specScores(updates, 1)
	t.Logf("F3 KNOWN DIVERGENCE (NaN): Go selected %v with scores %v; spec selected %v with scores %v",
		goSel, goScores, specSel, specScoreVals)
	if sameIndices(goSel, specSel) {
		t.Fatalf("F3 no longer reproduces (Go and spec now agree on the NaN input); update finding F3 in docs/REVIEW_PACKET_MULTIKRUM.md")
	}
}

// TestMultiKrumDifferential_NonGridCharacterization extends the original
// integer-grid fuzz to non-exact binary64 vectors of dimension 5..8, where the
// four-way grouping in squaredL2 is active. It reports how often score and
// selection diverge without asserting either count: those counts are review
// evidence, not a contract. Structural postconditions are still asserted.
func TestMultiKrumDifferential_NonGridCharacterization(t *testing.T) {
	rng := rand.New(rand.NewSource(*diffSeed + 2))
	const trials = 2000
	scoreDivergences, selectionDivergences := 0, 0
	for iter := 0; iter < trials; iter++ {
		n := 4 + rng.Intn(6) // 4..9
		f := rng.Intn((n-3)/2 + 1)
		dim := 5 + rng.Intn(4) // 5..8: unrolled grouping is active
		updates := make([][]float64, n)
		for i := range updates {
			row := make([]float64, dim)
			for j := range row {
				row[j] = rng.Float64()*2 - 1 // non-exact binary64
			}
			updates[i] = row
		}
		m := 1 + rng.Intn(n)

		goSel, goScores, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: MultiKrumSelect (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		specSel, err := specMultiKrumSelectMany(updates, f, m)
		if err != nil {
			t.Fatalf("iter %d: spec transcription (n=%d f=%d m=%d): %v", iter, n, f, m, err)
		}
		wantLen := m
		if wantLen > n-f {
			wantLen = n - f
		}
		if len(goSel) != wantLen || len(specSel) != wantLen {
			t.Fatalf("iter %d: unexpected selection lengths got=%d spec=%d want=%d", iter, len(goSel), len(specSel), wantLen)
		}
		specScoreVals := specScores(updates, f)
		for i := range goScores {
			if goScores[i] != specScoreVals[i] {
				scoreDivergences++
				break
			}
		}
		if !sameIndices(goSel, specSel) {
			selectionDivergences++
		}
	}
	t.Logf("WS6 non-grid characterization: %d trials, scoreDivergences=%d, selectionDivergences=%d",
		trials, scoreDivergences, selectionDivergences)
}
