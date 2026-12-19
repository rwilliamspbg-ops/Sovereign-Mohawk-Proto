package internal

import (
	"errors"
	"flag"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"sort"
	"strings"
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
// Domain. Both sides are compared on FINITE inputs. Go rejects any gradient
// containing NaN/±Inf and any finite pair whose squared distance (or whose
// score sum) overflows float64 before ranking; the Lean transcription has no
// such guard and propagates the IEEE value. The two sides therefore differ by
// Go's stricter precondition on non-finite inputs, which is a documented
// rejection rather than a ranking disagreement on a domain both accept (see
// TestMultiKrumDifferential_F3NonFiniteRejected). All generated inputs here are
// finite and non-overflowing by construction.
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

// specClampM transcribes Specification.multiKrumClampM
// (proofs/Specification/System.lean), the Lean model of Go's m-selection
// policy: a caller-supplied m == 0 means the default neighbor count n-f-2,
// otherwise m is capped at n-f so a caller cannot select every candidate and
// thereby retain all f Byzantine updates. Go's runtime uses `m <= 0` for the
// default (int domain); that is the same rule on the non-negative inputs this
// generator draws. This cap is the guard finding F9 added -- see
// docs/PRELIMINARY_FINDINGS_RESPONSE.md and docs/REVIEW_PACKET_MULTIKRUM.md --
// and the Lean spec now models it too (theorems
// Refinement.multiKrumSelectManyCappedImpl_eq_min / _default_eq), so this
// oracle transcribes the capped Lean spec instead of re-adding a cap the Lean
// spec lacked.
func specClampM(n, f, m int) int {
	if m <= 0 {
		return n - f - 2
	}
	if m > n-f {
		return n - f
	}
	return m
}

// specMultiKrumSelectMany transcribes Specification.multiKrumSelectManyCappedImpl
// (the capped sibling of Specification.multiKrumSelectManyImpl) with Go's
// precondition. Ranking is a stable ascending sort by score, which matches
// sortAscByScore's stable insertion sort; Go's own ranking breaks ties by index
// explicitly, so the two agree. The `m` count is the Lean spec's
// multiKrumClampM (via specClampM above), not an oracle-local cap.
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
	m = specClampM(n, f, m)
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
		f := rng.Intn((n-3)/2 + 1)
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
		f := rng.Intn((n-3)/2 + 1)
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
// domain for a semantic comparison. All generated and pinned inputs here are
// finite and non-overflowing, so they stay inside the domain Go accepts; the
// non-finite and overflow behaviours are covered as rejection controls by
// TestMultiKrumSelect_NonFiniteGradientRejected and
// TestMultiKrumSelect_OverflowRejected (internal/multikrum_nonfinite_test.go)
// and by the F2/F3 witnesses below.
//
// Findings after the non-finite fix:
//
//   F1. squaredL2 (internal/multikrum.go) accumulates four products per
//       iteration, while Specification.sqDist (System.lean:38) folds
//       sequentially. For dimension >= 5 and non-exact binary64 operands the
//       two associations differ by one ULP. On an EXACT TIE that ULP difference
//       can decide which of two equally-good candidates is listed first; it is
//       a score-level floating-point difference, not a semantic divergence,
//       because the exact scores are equal. TestMultiKrumDifferential_F1...
//       proves the tie with exact rational arithmetic and includes a control
//       where the exact scores genuinely differ and both implementations agree.
//   F2. RESOLVED BY REJECTION (was a clamping deviation). squaredL2 no longer
//       caps NaN/Inf sums at math.MaxFloat64; it returns the raw IEEE value
//       (+Inf), matching the spec's sqDist. MultiKrumSelect now rejects
//       non-finite components (errNonFiniteGradient) and finite pairs whose
//       squared distance or score sum overflows (errDistanceOverflow /
//       errScoreOverflow) before ranking, so there is no capped value to
//       disagree about. The spec still propagates +Inf; that is the documented
//       spec-side behaviour, not a Go ranking disagreement.
//   F3. RESOLVED BY REJECTION (was a selection divergence). Go no longer ranks
//       a NaN gradient: it rejects the batch, so the old "finite candidate
//       wins" artefact cannot occur. The spec transcription still propagates
//       NaN, which is recorded as a precondition gap, not as a Go defect.
//
// These are CHARACTERIZATION tests: they pin the current behaviour so a
// reviewer can see it, and they fail if the behaviour changes so the review
// packet must be revisited. They are ordinary Go tests (no new workflow, no
// required CI gate) and they never skip. Full analysis lives in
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

// exactSqDist returns the exact squared distance as a rational, so a test can
// distinguish a genuine score difference from a summation-order artifact: two
// float64 scores that differ by ULPs are only semantically different if the
// exact values differ.
func exactSqDist(a, b []float64) *big.Rat {
	sum := new(big.Rat)
	for i := range a {
		d := new(big.Rat).SetFloat64(a[i] - b[i])
		d.Mul(d, d)
		sum.Add(sum, d)
	}
	return sum
}

// exactKrumScores returns each candidate's Krum score -- the sum of the k
// smallest squared distances -- in exact rational arithmetic.
func exactKrumScores(updates [][]float64, k int) []*big.Rat {
	n := len(updates)
	out := make([]*big.Rat, n)
	for i := 0; i < n; i++ {
		dists := make([]*big.Rat, 0, n-1)
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			dists = append(dists, exactSqDist(updates[i], updates[j]))
		}
		sort.Slice(dists, func(a, b int) bool { return dists[a].Cmp(dists[b]) < 0 })
		score := new(big.Rat)
		for s := 0; s < k && s < len(dists); s++ {
			score.Add(score, dists[s])
		}
		out[i] = score
	}
	return out
}

// ulpBits returns the number of representable float64 steps between two
// positive finite numbers (their bit-pattern difference, which is monotonic in
// value for non-negative floats).
func ulpBits(a, b float64) uint64 {
	ba, bb := math.Float64bits(a), math.Float64bits(b)
	if ba >= bb {
		return ba - bb
	}
	return bb - ba
}

// TestMultiKrumDifferential_F1SummationOrderTieOnly pins finding F1 in its
// corrected form. The witness is finite and exactly specified, but the two
// candidates are an EXACT TIE: base and perm are permutations of each other, so
// their exact squared distances to far/far2 are identical and their exact
// scores are the same rational. The two implementations select different indices
// only because their summation orders order the tie differently -- a score-level
// floating-point difference on a tie, not a semantic divergence. The test proves
// the tie with exact rational arithmetic, bounds both sides to a few ULPs of the
// exact score, and checks that whichever candidate each side picks is an exact
// minimizer.
func TestMultiKrumDifferential_F1SummationOrderTieOnly(t *testing.T) {
	base := []float64{1, 1, 1, 1, 0.1, 0.1, 0.1, 0.1}
	perm := []float64{1, 0.1, 0.1, 1, 0.1, 1, 1, 0.1}
	far := []float64{1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000}
	far2 := []float64{2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000}
	updates := [][]float64{base, perm, far, far2}

	const f, m = 0, 1
	neighbors := 4 - f - 2 // n-f-2 = 2
	exact := exactKrumScores(updates, neighbors)

	if got := exact[0].Cmp(exact[1]); got != 0 {
		t.Fatalf("F1 premise broken: candidates 0 and 1 are not an exact tie (exact scores %s vs %s); this is no longer a tie-only witness",
			exact[0].RatString(), exact[1].RatString())
	}
	// Candidates 2 and 3 are strictly worse, so the tie is specific to 0/1 and
	// the winner must be one of them.
	for _, loser := range []int{2, 3} {
		if exact[loser].Cmp(exact[0]) <= 0 {
			t.Fatalf("F1 premise broken: candidate %d is not strictly worse than the tied pair (exact %s vs %s)",
				loser, exact[loser].RatString(), exact[0].RatString())
		}
	}

	goSel, goScores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumSelect: %v", err)
	}
	specSel, err := specMultiKrumSelectMany(updates, f, m)
	if err != nil {
		t.Fatalf("spec transcription: %v", err)
	}
	specScoreVals := specScores(updates, f)

	exactFloat, _ := exact[0].Float64()
	const tolULP = 4
	for i := 0; i < 2; i++ {
		if got := ulpBits(goScores[i], exactFloat); got > tolULP {
			t.Errorf("F1: Go score[%d]=%.17g is %d ULPs from the exact score %.17g", i, goScores[i], got, exactFloat)
		}
		if got := ulpBits(specScoreVals[i], exactFloat); got > tolULP {
			t.Errorf("F1: spec score[%d]=%.17g is %d ULPs from the exact score %.17g", i, specScoreVals[i], got, exactFloat)
		}
	}
	if goScores[0] == goScores[1] {
		t.Errorf("F1: expected the two summation orders to differ by at least an ULP on this tie, got identical scores %.17g; update finding F1 in docs/REVIEW_PACKET_MULTIKRUM.md", goScores[0])
	}
	t.Logf("F1 (tie only): exact scores of 0 and 1 are equal (%s); Go selected %v with scores %v, spec selected %v with scores %v; ULP gap Go-vs-spec = %d",
		exact[0].RatString(), goSel, goScores[:2], specSel, specScoreVals[:2], ulpBits(goScores[0], specScoreVals[0]))

	// Each side must pick one of the tied minimizers and must pick its own
	// lower float64 score. When the selections differ, the cause is the tie,
	// never a genuine score difference.
	check := func(name string, sel []int, scores []float64) {
		t.Helper()
		if len(sel) != 1 {
			t.Fatalf("F1: expected one selection, got %v", sel)
		}
		winner := sel[0]
		if winner != 0 && winner != 1 {
			t.Fatalf("F1: selected %d, which is not one of the tied minimizers 0/1", winner)
		}
		other := 1 - winner
		if scores[winner] > scores[other] {
			t.Errorf("%s selected %d but scored it higher (%.17g > %.17g)", name, winner, scores[winner], scores[other])
		}
	}
	check("Go", goSel, goScores)
	check("spec", specSel, specScoreVals)
	if !sameIndices(goSel, specSel) {
		t.Logf("F1: selections differ (%v vs %v) on the EXACT tie; each side chose its own lower float64 score. This is summation-order noise on a tie, not a semantic divergence.", goSel, specSel)
	} else {
		t.Logf("F1: selections agree (%v) although the float64 scores still differ by %d ULP(s)", goSel, ulpBits(goScores[0], specScoreVals[0]))
	}
}

// TestMultiKrumDifferential_F1ExactScoreDifferenceAgrees is the control for the
// witness above: when the two candidates' exact scores genuinely differ (not a
// tie), both implementations must select the strict winner. This keeps the F1
// witness honest -- it shows the differential harness catches a real selection
// divergence on finite inputs, and that the F1 flip is confined to exact ties.
func TestMultiKrumDifferential_F1ExactScoreDifferenceAgrees(t *testing.T) {
	base := []float64{1, 1, 1, 1, 0.1, 0.1, 0.1, 0.1}
	// Move one component of perm away from the far vectors (0.1 -> 0.099) so
	// perm's exact score becomes strictly larger than base's; the perturbation
	// is ~1e0 in score, roughly nine orders of magnitude above the ULP gap seen
	// in the tie witness.
	perm := []float64{1, 0.099, 0.1, 1, 0.1, 1, 1, 0.1}
	far := []float64{1000, 1000, 1000, 1000, 1000, 1000, 1000, 1000}
	far2 := []float64{2000, 2000, 2000, 2000, 2000, 2000, 2000, 2000}
	updates := [][]float64{base, perm, far, far2}

	const f, m = 0, 1
	neighbors := 4 - f - 2
	exact := exactKrumScores(updates, neighbors)
	if exact[0].Cmp(exact[1]) >= 0 {
		t.Fatalf("control premise broken: exact scores must differ with perm strictly worse, got %s vs %s", exact[0].RatString(), exact[1].RatString())
	}

	goSel, goScores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumSelect: %v", err)
	}
	specSel, err := specMultiKrumSelectMany(updates, f, m)
	if err != nil {
		t.Fatalf("spec transcription: %v", err)
	}
	if !sameIndices(goSel, specSel) {
		t.Fatalf("control: genuine exact-score difference but selections differ: Go %v (scores %v), spec %v (scores %v)",
			goSel, goScores, specSel, specScores(updates, f))
	}
	if goSel[0] != 0 {
		t.Fatalf("control: expected index 0 (strictly smaller exact score %s), got %v (scores %v)", exact[0].RatString(), goSel, goScores)
	}
	t.Logf("F1 control: exact scores 0=%s 1=%s; both select %v (Go scores %v, spec scores %v)",
		exact[0].RatString(), exact[1].RatString(), goSel, goScores, specScores(updates, f))
}

// TestMultiKrumDifferential_F2NoClampRawIEEE pins finding F2 in its corrected
// form. squaredL2 no longer caps a non-finite sum at math.MaxFloat64: it returns
// the raw IEEE value, so the distance level now agrees with the spec's sqDist
// (+Inf), and MultiKrumSelect rejects the overflowing input instead of ranking
// on a fabricated finite score. This is a rejection, not a clamping deviation.
func TestMultiKrumDifferential_F2NoClampRawIEEE(t *testing.T) {
	a := []float64{1e200, 1e200}
	z := []float64{0, 0}
	goDist := squaredL2(a, z)
	specDist := specSqDist(a, z)
	t.Logf("F2: squaredL2=%v (MaxFloat64=%v), specSqDist=%v (IsInf=%v)", goDist, goDist == math.MaxFloat64, specDist, math.IsInf(specDist, 1))
	if !math.IsInf(goDist, 1) || !math.IsInf(specDist, 1) {
		t.Fatalf("F2: expected +Inf from both sides (raw IEEE, no cap), got squaredL2=%v spec=%v", goDist, specDist)
	}
	if goDist == math.MaxFloat64 {
		t.Fatalf("F2: squaredL2 still caps at MaxFloat64")
	}

	// The selector must reject the overflowing pair, not return a ranking.
	updates := [][]float64{{0, 0}, {1, 1}, {2, 2}, {3, 3}, a}
	if _, _, err := MultiKrumSelect(updates, 1, 1); !errors.Is(err, errDistanceOverflow) {
		t.Fatalf("F2: expected errDistanceOverflow for the overflowing pair, got %v", err)
	}

	// Score-sum overflow with finite pairwise distances (1e154-scale terms):
	// every pairwise distance is finite but candidate 0's k-nearest sum
	// overflows. Candidate 0 is outside the top-2 (three finite scores), so the
	// fail-closed reduction selects the two smallest finite scores instead of
	// rejecting and still reports the +Inf score; with fewer than m finite
	// scores the same overflow must reject because the ambiguity is genuine.
	scoreOver := [][]float64{{0}, {1e154}, {1.1e154}, {1.2e154}}
	if selected, scores, err := MultiKrumSelect(scoreOver, 0, 2); err != nil {
		t.Fatalf("F2: expected selection (3 finite scores >= m=2) for the finite-distance score-sum overflow, got %v", err)
	} else if want := []int{2, 1}; !sameIntSlices(selected, want) {
		t.Errorf("F2: selected = %v, want %v (the two smallest finite scores)", selected, want)
	} else if !math.IsInf(scores[0], 1) {
		t.Errorf("F2: scores[0] = %v, want +Inf for the overflowing candidate", scores[0])
	}
	if _, _, err := MultiKrumSelect([][]float64{{-2}, {-1}, {0}, {1}, {2}, {-6e153}, {6e153}}, 0, 6); !errors.Is(err, errScoreOverflow) {
		t.Errorf("F2: expected errScoreOverflow when only 5 of 7 scores are finite and m=6, got %v; that ambiguity is genuinely undecidable", err)
	}

	// Control: large but finite magnitudes still score and select.
	if _, _, err := MultiKrumSelect([][]float64{{0}, {1e150}, {1.1e150}, {1.2e150}}, 0, 2); err != nil {
		t.Fatalf("F2 control: large finite batch rejected: %v", err)
	}
}

// TestMultiKrumDifferential_F3NonFiniteRejected pins finding F3 in its corrected
// form. Go no longer ranks a NaN gradient: it rejects the batch before scoring
// (errNonFiniteGradient) and returns no partial selection, so the old "finite
// candidate wins" artefact cannot occur. The spec transcription has no guard and
// still propagates NaN; that is a documented precondition gap between the strict
// Go contract and the unguarded spec, not a ranking disagreement on a domain both
// accept. The non-NaN side condition of FloatOrderLaws stays load-bearing: the
// Lean theorems are scoped to finite inputs, and Go now enforces exactly that
// scope at runtime.
func TestMultiKrumDifferential_F3NonFiniteRejected(t *testing.T) {
	updates := [][]float64{{0, 0}, {1, 1}, {2, 2}, {3, 3}, {math.NaN(), 0}}
	goSel, goScores, err := MultiKrumSelect(updates, 1, 1)
	if err == nil {
		t.Fatalf("F3: Go accepted a NaN gradient (selected %v, scores %v); it must reject before scoring", goSel, goScores)
	}
	if !errors.Is(err, errNonFiniteGradient) {
		t.Fatalf("F3: error = %v, want errors.Is(err, errNonFiniteGradient)", err)
	}
	if goSel != nil || goScores != nil {
		t.Fatalf("F3: rejection returned partial results (selected=%v scores=%v), want nil/nil", goSel, goScores)
	}
	if !strings.Contains(err.Error(), "gradient 4 component 0 is NaN") {
		t.Errorf("F3: error does not identify the offending component: %v", err)
	}

	// The spec side, for the record: it propagates NaN and still returns a
	// meaningless selection.
	goErr := err
	specSel, specErr := specMultiKrumSelectMany(updates, 1, 1)
	if specErr != nil {
		t.Fatalf("spec transcription: %v", specErr)
	}
	specScoreVals := specScores(updates, 1)
	t.Logf("F3: Go rejects (%v); spec transcription selects %v with scores %v (NaN propagates)", goErr, specSel, specScoreVals)
	for i, s := range specScoreVals {
		if !math.IsNaN(s) {
			t.Errorf("F3: spec score[%d] = %v, want NaN: the unguarded spec propagates NaN", i, s)
		}
	}
}

// TestMultiKrumDifferential_FiniteLargeMagnitudesAgree is the positive control
// for the rejection work: finite inputs with large magnitudes (coordinates
// around 2^100, so squared distances are ~2^200 and scores ~2^201, still far
// below the overflow boundary) must score and select exactly as the spec says.
// Each vector repeats its coordinate four times, so dim=4 exercises squaredL2's
// unrolled grouping while every distance and score stays exact in binary64; the
// two summation orders must therefore agree bit-for-bit.
func TestMultiKrumDifferential_FiniteLargeMagnitudesAgree(t *testing.T) {
	c := math.Ldexp(1, 100)
	d := math.Ldexp(1, 90)
	vec := func(v float64) []float64 { return []float64{v, v, v, v} }
	updates := [][]float64{
		vec(c - 2*d),
		vec(c - d),
		vec(c),
		vec(c + 2*d),
		vec(c + 5*d),
		vec(math.Ldexp(1, 103)),
	}
	const f, m = 1, 3

	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("large finite batch rejected: %v", err)
	}
	want := []int{2, 1, 0}
	if !sameIndices(selected, want) {
		t.Fatalf("selected %v, want %v (the three closest candidates)", selected, want)
	}
	specSel, err := specMultiKrumSelectMany(updates, f, m)
	if err != nil {
		t.Fatalf("spec transcription: %v", err)
	}
	if !sameIndices(selected, specSel) {
		t.Fatalf("selection %v, spec %v", selected, specSel)
	}
	specScoreVals := specScores(updates, f)
	for i := range scores {
		if math.IsInf(scores[i], 0) || math.IsNaN(scores[i]) {
			t.Errorf("score[%d] = %v, want finite", i, scores[i])
			continue
		}
		if scores[i] != specScoreVals[i] {
			t.Errorf("score[%d] = %.17g, spec %.17g (large finite inputs must agree bit-for-bit)", i, scores[i], specScoreVals[i])
		}
	}
	for _, idx := range selected {
		if idx == 5 {
			t.Errorf("outlier index 5 selected: %v", selected)
		}
	}
	mean, _, _, err := MultiKrumAggregate(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumAggregate: %v", err)
	}
	for i, v := range mean {
		if math.IsInf(v, 0) || math.IsNaN(v) {
			t.Errorf("mean[%d] = %v, want finite", i, v)
		}
	}
	t.Logf("large finite magnitudes: selected %v scores %v (spec %v), mean %v", selected, scores, specSel, mean)
}

// TestMultiKrumDifferential_NonGridCharacterization extends the original
// integer-grid fuzz to non-exact binary64 vectors of dimension 5..8, where the
// four-way grouping in squaredL2 is active. It reports how often score and
// selection diverge without asserting either count: those counts are review
// evidence, not a contract. Structural postconditions are still asserted.
// All draws are in [-1,1] with dim <= 8, so every distance and score is finite
// and non-overflowing: the inputs stay inside Go's accepted domain (the
// rejection paths are covered separately).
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

// TestMultiKrumSelect_ClampedAtN pins the Go-side `m > n-f` clamp (finding F9)
// against the Lean capped spec. A caller passing m = n must NOT get every
// candidate back: MultiKrumSelect clamps m to n-f, leaving at least one
// candidate out. This is the differential-test counterpart of the runtime
// regression TestReviewF9_CallerCannotDisableFiltering
// (test/review_findings_regression_test.go), which pins the same clamp through
// MultiKrumAggregate; this test additionally requires the clamped selection to
// equal the Lean spec transcription (specMultiKrumSelectMany, which now
// transcribes Specification.multiKrumSelectManyCappedImpl), so the Go clamp and
// the modeled Lean clamp are checked against each other, not just against a
// hard-coded length.
func TestMultiKrumSelect_ClampedAtN(t *testing.T) {
	updates := [][]float64{{0, 0}, {1, 1}, {2, 2}, {3, 3}, {100, 100}, {101, 101}, {0.5, 0.5}}
	const f = 1
	n := len(updates)

	selected, _, err := MultiKrumSelect(updates, f, n)
	if err != nil {
		t.Fatalf("MultiKrumSelect(m=n): %v", err)
	}
	if want := n - f; len(selected) != want {
		t.Fatalf("m=n clamped selection length=%d, want n-f=%d (selected %v)", len(selected), want, selected)
	}

	want, err := specMultiKrumSelectMany(updates, f, n)
	if err != nil {
		t.Fatalf("spec transcription (m=n): %v", err)
	}
	if !sameIndices(selected, want) {
		t.Fatalf("m=n selection %v, Lean capped spec %v", selected, want)
	}

	// Any m above n-f must clamp to the identical selection.
	for _, m := range []int{n + 1, n + 10, 1 << 20} {
		got, _, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			t.Fatalf("MultiKrumSelect(m=%d): %v", m, err)
		}
		if !sameIndices(got, selected) {
			t.Fatalf("m=%d selection %v != m=n clamped selection %v", m, got, selected)
		}
	}
}
