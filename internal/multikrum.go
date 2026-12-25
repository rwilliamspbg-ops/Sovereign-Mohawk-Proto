package internal

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// MultiKrumSelect returns the selected update indices and Krum scores.
//
// n: number of updates
// f: Byzantine upper bound
// m: number of selected updates (if <= 0 defaults to n-f-2)
// @ requires len(updates) > 2*f+2
// @ requires f >= 0
// @ requires forall i int :: 0 <= i && i < len(updates) ==> len(updates[i]) == len(updates[0])
// @ requires forall i int :: 0 <= i && i < len(updates) ==> forall j int :: 0 <= j && j < len(updates[i]) ==> !isNaN(updates[i][j]) && !isInf(updates[i][j])
// @ requires forall i j int :: 0 <= i && i < len(updates) && 0 <= j && j < len(updates) ==> isFinite(squaredL2(updates[i], updates[j]))
// @ ensures err == nil ==> 0 < len(selected)
// @ ensures err == nil ==> len(selected) <= len(updates)
// @ ensures err == nil ==> forall k int :: 0 <= k && k < len(selected) ==> 0 <= selected[k] && selected[k] < len(updates)
//
// Non-finite inputs are rejected, not scored: a NaN component propagates into
// every pairwise distance and an Inf component dominates all of them, so either
// way the ranking would be decided by IEEE sentinels instead of by the updates.
// A finite pair whose squared distance overflows float64 is likewise rejected
// rather than capped at MaxFloat64, which would fabricate a finite score for an
// infinite distance. A candidate whose score sum overflows float64 is recorded
// as +Inf but no longer rejects the round by itself: the selector rejects only
// when fewer than m candidates have a finite score, because then the top-m
// would have to include an overflowing candidate whose float64 score is +Inf
// and whose order against another +Inf is not determined. With at least m
// finite scores the m smallest finite scores are selected and every +Inf
// candidate is provably outside the top-m. See the
// errNonFiniteGradient / errDistanceOverflow / errScoreOverflow sentinels and
// docs/REVIEW_PACKET_MULTIKRUM.md ("Saturation semantics").
func MultiKrumSelect(updates [][]float64, f int, m int) ([]int, []float64, error) {
	n := len(updates)
	if n == 0 {
		return nil, nil, fmt.Errorf("multi-krum requires at least one update")
	}
	if f < 0 {
		return nil, nil, fmt.Errorf("multi-krum requires non-negative f")
	}
	if n <= 2*f+2 {
		return nil, nil, fmt.Errorf("multi-krum requires n > 2f+2 (n=%d f=%d)", n, f)
	}
	dim := len(updates[0])
	if dim == 0 {
		return nil, nil, fmt.Errorf("multi-krum requires non-empty gradient dimensions")
	}
	for i := 1; i < n; i++ {
		if len(updates[i]) != dim {
			return nil, nil, fmt.Errorf("gradient %d dimension %d != %d", i, len(updates[i]), dim)
		}
	}

	neighbors := n - f - 2
	if neighbors <= 0 {
		return nil, nil, fmt.Errorf("invalid multi-krum neighbor count")
	}
	if m <= 0 {
		m = neighbors
	}
	// Safety cap: selecting n updates retains every candidate, including all f
	// Byzantine ones, so a caller-controlled m can disable filtering entirely.
	// At most n-f updates may be selected: at least one candidate is then left
	// out, which is the minimum required for the robustness argument. The
	// default m = neighbors = n-f-2 is stricter and is unaffected.
	if m > n-f {
		m = n - f
	}

	// Build a full pairwise distance matrix once, then reuse for per-row Krum scores.
	// Optimized to flat 1D array of size n*n to require exactly 1 allocation instead of n+1.
	//
	// Validation happens before any distance or score exists: non-finite
	// components are rejected outright (errNonFiniteGradient) and a finite pair
	// whose squared distance overflows float64 is rejected (errDistanceOverflow)
	// instead of being capped at MaxFloat64. Both failures leave the selector
	// with no ranking to report, so callers see an error rather than a selection
	// produced by sentinels.
	if err := validateFiniteGradients(updates); err != nil {
		return nil, nil, err
	}
	distMatrix := make([]float64, n*n)
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := squaredL2(updates[i], updates[j])
			if math.IsNaN(d) || math.IsInf(d, 0) {
				// NaN is unreachable after validateFiniteGradients, but the
				// check is kept so a future change to squaredL2 cannot silently
				// reintroduce a capped or NaN distance.
				return nil, nil, fmt.Errorf("%w: squared distance between gradients %d and %d is not finite (an intermediate difference or squared term overflows float64); refusing to score instead of capping to MaxFloat64",
					errDistanceOverflow, i, j)
			}
			distMatrix[i*n+j] = d
			distMatrix[j*n+i] = d
		}
	}

	scores := make([]float64, n)
	// Reusing a single row buffer across loop iterations saves n heap allocations of size n-1.
	rowBuf := make([]float64, n-1)
	for i := 0; i < n; i++ {
		rowIdx := 0
		for j := 0; j < n; j++ {
			if j == i {
				continue
			}
			rowBuf[rowIdx] = distMatrix[i*n+j]
			rowIdx++
		}
		sort.Float64s(rowBuf)
		sum := 0.0
		for k := 0; k < neighbors; k++ {
			sum += rowBuf[k]
		}
		// No rejection here: an overflowing sum is +Inf, a valid float64 score.
		// Whether it can affect the top-m is decided once every score exists.
		// Distances are non-negative, so a +Inf sum means the exact score exceeds
		// MaxFloat64 and is strictly greater than every finite score.
		scores[i] = sum
	}

	type scoredIndex struct {
		idx   int
		score float64
	}
	// Collect the finite scores and count them. Overflowing (+Inf) scores are
	// excluded from the ranking but kept in `scores` for the caller: the value
	// is the honest IEEE result of the k-nearest sum.
	ranked := make([]scoredIndex, 0, n)
	finiteCount := 0
	for i, s := range scores {
		if math.IsInf(s, 0) || math.IsNaN(s) {
			continue
		}
		finiteCount++
		ranked = append(ranked, scoredIndex{idx: i, score: s})
	}
	if finiteCount < m {
		// Fewer than m candidates have a finite score, so any valid top-m must
		// include at least one candidate whose float64 score is +Inf. +Inf does
		// not order against another +Inf, and the exact score is only known to
		// exceed MaxFloat64, so the selected set is not determined: reject the
		// round (fail-closed) instead of inventing an order by index.
		for i, s := range scores {
			if math.IsInf(s, 0) || math.IsNaN(s) {
				return nil, nil, fmt.Errorf("%w: only %d of %d candidates have a finite Krum score, fewer than m=%d, so the top-m would require an overflowing candidate; its float64 score is +Inf and does not order against another +Inf, so the selection is indeterminate and the round is rejected (first overflowing candidate %d)",
					errScoreOverflow, finiteCount, n, m, i)
			}
		}
		// Unreachable: finiteCount < m implies at least one non-finite score.
		return nil, nil, fmt.Errorf("%w: fewer than %d candidates have a finite Krum score (%d finite of %d)",
			errScoreOverflow, m, finiteCount, n)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].idx < ranked[j].idx
		}
		return ranked[i].score < ranked[j].score
	})

	// When every score is finite, `ranked` holds all n candidates and this is
	// exactly the previous ranking, so all-finite inputs are bit-identical.
	selected := make([]int, 0, m)
	for i := 0; i < m; i++ {
		selected = append(selected, ranked[i].idx)
	}
	return selected, scores, nil
}

// MultiKrumSelectExactF is the zero-slack / exact-f variant: it selects exactly
// n-f updates, dropping EXACTLY f (not the default m = n-f-2, which drops f+2
// and therefore carries ~2 Byzantine of slack -- the wire broke at byz = f+3,
// not f+1). With exact-f exclusion the robust-break is at byz = f+1 precisely,
// pinning the 4/9 boundary (f = MaximumByzantineNodes(n) ~ 4n/9) with no slack.
// Distinct from the default MultiKrumSelect (m = n-f-2, drop f+2). For f >= 0
// and n > 2f+2 the requirement holds; the m = n-f selection is permitted by
// MultiKrumSelect's cap (m > n-f is clamped to n-f, and m = n-f is allowed).
func MultiKrumSelectExactF(updates [][]float64, f int) ([]int, []float64, error) {
	n := len(updates)
	if n == 0 {
		return nil, nil, fmt.Errorf("multi-krum requires at least one update")
	}
	if f < 0 {
		return nil, nil, fmt.Errorf("multi-krum requires non-negative f")
	}
	// select exactly n-f (drop exactly f); MultiKrumSelect permits m = n-f.
	return MultiKrumSelect(updates, f, n-f)
}

// MultiKrumAggregate computes the elementwise mean of selected updates.
func MultiKrumAggregate(updates [][]float64, f int, m int) ([]float64, []int, []float64, error) {
	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		return nil, nil, nil, err
	}
	dim := len(updates[0])
	mean := make([]float64, dim)
	for _, idx := range selected {
		accumulateFloat64Unrolled(mean, updates[idx])
	}
	scale := 1.0 / float64(len(selected))
	for i := range mean {
		// Keep the naive finite mean bit-identical to the previous
		// sum-then-scale behaviour. If a component's partial sum overflowed
		// (+Inf) even though the true mean is finite (e.g. three identical
		// 1e308 updates), recompute that component with scaled addends.
		if math.IsInf(mean[i], 0) || math.IsNaN(mean[i]) {
			// Recompute this component in a scaled domain: divide by the
			// component's max magnitude before summing, then rescale. This
			// cannot overflow when the true mean is finite, including
			// MaxFloat64, because |scaled sum| <= len(selected).
			maxAbs := 0.0
			for _, idx := range selected {
				if a := math.Abs(updates[idx][i]); a > maxAbs {
					maxAbs = a
				}
			}
			if maxAbs == 0 || math.IsNaN(maxAbs) || math.IsInf(maxAbs, 0) {
				return nil, nil, nil, fmt.Errorf("%w: component %d; refusing to publish a non-finite mean", errNonFiniteMean, i)
			}
			var scaledSum float64
			for _, idx := range selected {
				scaledSum += updates[idx][i] / maxAbs
			}
			mean[i] = maxAbs * (scaledSum / float64(len(selected)))
			if math.IsInf(mean[i], 0) || math.IsNaN(mean[i]) {
				return nil, nil, nil, fmt.Errorf("%w: component %d; refusing to publish a non-finite mean", errNonFiniteMean, i)
			}
			continue
		}
		mean[i] *= scale
	}
	return mean, selected, scores, nil
}

// squaredL2 returns the squared Euclidean distance between a and b.
//
// It performs no validation and no saturation. A non-finite component yields
// NaN/Inf, and a finite pair whose squared terms overflow float64 yields +Inf
// (IEEE-754). Callers must reject those cases before ranking: MultiKrumSelect
// validates every gradient and every pairwise distance and returns an error
// instead of capping. The previous implementation clamped non-finite sums to
// math.MaxFloat64, which fabricated a finite score for an infinite distance
// (finding F2); the clamp is gone so the raw IEEE value is observable.
func squaredL2(a []float64, b []float64) float64 {
	sum := 0.0
	i := 0
	for ; i+3 < len(a); i += 4 {
		d0 := a[i] - b[i]
		d1 := a[i+1] - b[i+1]
		d2 := a[i+2] - b[i+2]
		d3 := a[i+3] - b[i+3]
		sum += d0*d0 + d1*d1 + d2*d2 + d3*d3
	}
	for ; i < len(a); i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	return sum
}

// errNonFiniteGradient reports a NaN or +/-Inf component in an input gradient.
// It is wrapped with the offending index and component in MultiKrumSelect.
var errNonFiniteGradient = errors.New("multi-krum: non-finite gradient component")

// errDistanceOverflow reports a finite gradient pair whose squared L2 distance
// is not representable as a float64. It is wrapped with the pair indices.
var errDistanceOverflow = errors.New("multi-krum: pairwise squared distance overflow")

// errScoreOverflow reports a round that cannot be ranked because fewer than m
// candidates have a finite Krum score: the top-m would have to include an
// overflowing candidate whose float64 score is +Inf and whose order against
// another +Inf is not determined. An individual overflowing k-nearest sum is
// not itself an error when at least m candidates have finite scores — its +Inf
// score is then provably outside the top-m and the round proceeds.
var errScoreOverflow = errors.New("multi-krum: Krum score overflow")

// errNonFiniteMean reports an aggregate mean that is still not finite after
// the scaled recomputation. It is distinct from the input/ranking sentinels so
// callers can log the aggregation stage.
var errNonFiniteMean = errors.New("multi-krum: non-finite aggregate mean")

// IsNonFiniteGradientError reports whether err is caused by non-finite input
// data or a non-finite aggregate mean. Callers must not fall back to a plain
// mean for these: the plain mean would reintroduce the contaminated/NaN value.
func IsNonFiniteGradientError(err error) bool {
	return errors.Is(err, errNonFiniteGradient) || errors.Is(err, errNonFiniteMean)
}

// IsNonFiniteAggregationError additionally covers finite inputs whose squared
// distances or Krum scores overflow float64. A mean fallback can reintroduce
// Inf/NaN (or select a different, unrobust set), so callers should reject the
// round rather than silently fall back.
func IsNonFiniteAggregationError(err error) bool {
	return IsNonFiniteGradientError(err) ||
		errors.Is(err, errDistanceOverflow) ||
		errors.Is(err, errScoreOverflow)
}

// validateFiniteGradients rejects any NaN or +/-Inf component before scoring.
// Non-finite components have no meaningful Krum score: NaN propagates into every
// pairwise distance and Inf dominates all of them, so either way the ranking
// would be decided by IEEE sentinels rather than by the updates. Rejecting up
// front keeps the selection inside the finite domain the Lean spec's FloatOrderLaws
// side conditions assume and avoids a silent cap that would fabricate scores.
func validateFiniteGradients(updates [][]float64) error {
	for i, g := range updates {
		for j, v := range g {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				kind := "NaN"
				switch {
				case math.IsInf(v, 1):
					kind = "+Inf"
				case math.IsInf(v, -1):
					kind = "-Inf"
				}
				return fmt.Errorf("%w: gradient %d component %d is %s; refusing to score non-finite updates", errNonFiniteGradient, i, j, kind)
			}
		}
	}
	return nil
}

func accumulateFloat64Unrolled(dst []float64, src []float64) {
	i := 0
	for ; i+3 < len(dst); i += 4 {
		dst[i] += src[i]
		dst[i+1] += src[i+1]
		dst[i+2] += src[i+2]
		dst[i+3] += src[i+3]
	}
	for ; i < len(dst); i++ {
		dst[i] += src[i]
	}
}
