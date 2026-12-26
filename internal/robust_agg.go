package internal

import (
	"fmt"
	"math"
	"sort"
)

// TrimmedMean returns the coordinate-wise trimmed mean of updates: for every
// coordinate it discards the f smallest and f largest values and averages the
// remaining n-2f values.
//
// This is the real Go implementation behind the "trimmed_mean" defense in the
// synthetic non-IID benchmark (benchmarks/adaptive_noniid/experiment.py), which
// previously re-implemented the same math in numpy. The semantics are the
// benchmark's: per-coordinate sort, drop f lowest + f highest, average the
// rest, and fall back to the plain mean when n <= 2*f because the trim window
// would be empty (the benchmark documents that degenerate case as the mean).
//
// Validation matches the rest of the aggregation layer: the matrix must be
// non-empty and rectangular, and every component must be finite. A NaN or
// +/-Inf component is rejected rather than averaged -- it would propagate into
// every coordinate and silently poison the round.
//
// @ requires len(updates) > 0
// @ requires f >= 0
// @ requires forall i int :: 0 <= i && i < len(updates) ==> len(updates[i]) == len(updates[0])
// @ requires forall i int :: 0 <= i && i < len(updates) ==> forall j int :: 0 <= j && j < len(updates[i]) ==> !isNaN(updates[i][j]) && !isInf(updates[i][j])
// @ ensures err == nil ==> len(result) == len(updates[0])
// @ ensures err == nil ==> forall j int :: 0 <= j && j < len(result) ==> !isNaN(result[j]) && !isInf(result[j])
func TrimmedMean(updates [][]float64, f int) ([]float64, error) {
	n, dim, err := validateRobustMatrix(updates, "trimmed mean")
	if err != nil {
		return nil, err
	}
	if f < 0 {
		return nil, fmt.Errorf("trimmed mean requires non-negative f (got %d)", f)
	}
	if n <= 2*f {
		// Degenerate: trimming would delete every value of every coordinate.
		// The benchmark's reference implementation falls back to the plain mean
		// here; mirror it so the Go and numpy paths agree on legal input.
		return Mean(updates)
	}

	out := make([]float64, dim)
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = updates[i][j]
		}
		sort.Float64s(col)
		sum := 0.0
		for _, v := range col[f : n-f] {
			sum += v
		}
		out[j] = sum / float64(n-2*f)
	}
	return out, nil
}

// Median returns the coordinate-wise median of updates: for every coordinate it
// sorts the n values and returns the middle one, or the average of the two
// middle values when n is even (numpy's median semantics).
//
// Like TrimmedMean it operates on the flat-delta matrix (same shape as
// internal.MultiKrumAggregate's updates) and shares its validation: non-empty,
// rectangular, and finite.
//
// @ requires len(updates) > 0
// @ requires forall i int :: 0 <= i && i < len(updates) ==> len(updates[i]) == len(updates[0])
// @ requires forall i int :: 0 <= i && i < len(updates) ==> forall j int :: 0 <= j && j < len(updates[i]) ==> !isNaN(updates[i][j]) && !isInf(updates[i][j])
// @ ensures err == nil ==> len(result) == len(updates[0])
// @ ensures err == nil ==> forall j int :: 0 <= j && j < len(result) ==> !isNaN(result[j]) && !isInf(result[j])
func Median(updates [][]float64) ([]float64, error) {
	n, dim, err := validateRobustMatrix(updates, "median")
	if err != nil {
		return nil, err
	}

	out := make([]float64, dim)
	mid := n / 2
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = updates[i][j]
		}
		sort.Float64s(col)
		if n%2 == 1 {
			out[j] = col[mid]
			continue
		}
		// Even n: average the two middle values. The sum can overflow float64
		// for components near MaxFloat64; numpy's median computes the mean of
		// the two middle values the same way, so keep the IEEE sum and let the
		// caller see the same non-finite result instead of silently rescaling.
		out[j] = (col[mid-1] + col[mid]) / 2
	}
	return out, nil
}

// Mean returns the elementwise mean of updates (the FedAvg baseline). It
// validates its input like the other aggregations and refuses to publish a
// non-finite component, recomputing in a scaled domain when the naive sum
// overflowed even though the true mean is finite.
func Mean(updates [][]float64) ([]float64, error) {
	n, dim, err := validateRobustMatrix(updates, "mean")
	if err != nil {
		return nil, err
	}

	sum := make([]float64, dim)
	for _, g := range updates {
		accumulateFloat64Unrolled(sum, g)
	}

	out := make([]float64, dim)
	for j := 0; j < dim; j++ {
		if math.IsInf(sum[j], 0) || math.IsNaN(sum[j]) {
			// The naive sum overflowed even though the mean may still be finite
			// (e.g. two 1e308 updates). Recompute this component in a scaled
			// domain: dividing by the component max cannot overflow when the
			// mean is finite.
			maxAbs := 0.0
			for i := range updates {
				if a := math.Abs(updates[i][j]); a > maxAbs {
					maxAbs = a
				}
			}
			if maxAbs == 0 || math.IsInf(maxAbs, 0) || math.IsNaN(maxAbs) {
				return nil, fmt.Errorf("mean: component %d is not finite; refusing to publish", j)
			}
			var scaledSum float64
			for i := range updates {
				scaledSum += updates[i][j] / maxAbs
			}
			out[j] = maxAbs * (scaledSum / float64(n))
			if math.IsInf(out[j], 0) || math.IsNaN(out[j]) {
				return nil, fmt.Errorf("mean: component %d is not finite after scaled averaging; refusing to publish", j)
			}
			continue
		}
		out[j] = sum[j] / float64(n)
	}
	return out, nil
}

// validateRobustMatrix checks the rectangular, finite input matrix shared by
// the coordinate-wise aggregations (Mean, TrimmedMean, Median) and returns the
// row count and the dimension (length of the first row).
func validateRobustMatrix(updates [][]float64, what string) (n, dim int, err error) {
	if len(updates) == 0 {
		return 0, 0, fmt.Errorf("%s requires at least one update", what)
	}
	dim = len(updates[0])
	if dim == 0 {
		return 0, 0, fmt.Errorf("%s requires non-empty updates (dimension 0)", what)
	}
	for i, g := range updates {
		if len(g) != dim {
			return 0, 0, fmt.Errorf("%s: gradient %d has dimension %d, want %d", what, i, len(g), dim)
		}
		for j, v := range g {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				kind := "NaN"
				switch {
				case math.IsInf(v, 1):
					kind = "+Inf"
				case math.IsInf(v, -1):
					kind = "-Inf"
				}
				return 0, 0, fmt.Errorf("%s: gradient %d component %d is %s; refusing to aggregate non-finite updates",
					what, i, j, kind)
			}
		}
	}
	return len(updates), dim, nil
}

// RobustAggregate is a gross-outlier filter plus mean: it computes the
// coordinate-wise median, scores each update by Euclidean distance to that
// median, and drops at most f updates whose distance exceeds twice the median
// distance. The remaining updates are averaged. Unlike Multi-Krum it does not
// try to identify a Byzantine cluster by neighbour distance; it only rejects
// updates that are gross outliers relative to the bulk. Updates that sit inside
// the honest cloud (including a small coherent Byzantine bias) are retained and
// contribute their normal 1/n weight, so the aggregate bias is bounded by
// f/n times the Byzantine offset rather than being selected into an m-subset.
//
// The 2x median-distance threshold is a heuristic, not a theorem: it assumes
// the honest bulk dominates the distance distribution. With n=8 and f=2 it
// drops two separated Byzantine vectors in the live harness while retaining
// low-bias coherent Byzantine vectors. It is not a full BFT/consensus protocol,
// and it does not bound an arbitrary Byzantine placement inside the honest
// cloud beyond the f/n weight bound.
//
// @ requires len(updates) > 0
// @ requires f >= 0
// @ requires f < len(updates)
// @ requires forall i int :: 0 <= i && i < len(updates) ==> len(updates[i]) == len(updates[0])
// @ requires forall i int :: 0 <= i && i < len(updates) ==> forall j int :: 0 <= j && j < len(updates[i]) ==> !isNaN(updates[i][j]) && !isInf(updates[i][j])
// @ ensures err == nil ==> len(result) == len(updates[0])
// @ ensures err == nil ==> forall j int :: 0 <= j && j < len(result) ==> !isNaN(result[j]) && !isInf(result[j])
func RobustAggregate(updates [][]float64, f int) ([]float64, []int, error) {
	n, dim, err := validateRobustMatrix(updates, "robust aggregate")
	if err != nil {
		return nil, nil, err
	}
	if f < 0 {
		return nil, nil, fmt.Errorf("robust aggregate requires non-negative f (got %d)", f)
	}
	if f >= n {
		return nil, nil, fmt.Errorf("robust aggregate requires f < n (f=%d n=%d)", f, n)
	}
	if n == 1 {
		return append([]float64(nil), updates[0]...), []int{0}, nil
	}

	median := make([]float64, dim)
	for j := 0; j < dim; j++ {
		col := make([]float64, n)
		for i := 0; i < n; i++ {
			col[i] = updates[i][j]
		}
		sort.Float64s(col)
		if n%2 == 1 {
			median[j] = col[n/2]
		} else {
			median[j] = (col[n/2-1] + col[n/2]) / 2
		}
	}

	dist := make([]float64, n)
	for i, g := range updates {
		sum := 0.0
		for j := 0; j < dim; j++ {
			d := g[j] - median[j]
			sum += d * d
		}
		dist[i] = math.Sqrt(sum)
	}
	sortedDist := append([]float64(nil), dist...)
	sort.Float64s(sortedDist)
	// For even n, dist[n/2] is the upper middle; using it as the reference
	// keeps the threshold at least as large as a typical honest distance. The
	// filter then drops at most f updates above 2x that reference.
	reference := sortedDist[n/2]
	threshold := 2 * reference
	if threshold < 1e-12 {
		threshold = 1e-12
	}

	type outlier struct {
		idx  int
		dist float64
	}
	outliers := make([]outlier, 0, n)
	for i, d := range dist {
		if d > threshold {
			outliers = append(outliers, outlier{idx: i, dist: d})
		}
	}
	sort.Slice(outliers, func(a, b int) bool {
		if outliers[a].dist == outliers[b].dist {
			return outliers[a].idx < outliers[b].idx
		}
		return outliers[a].dist > outliers[b].dist
	})
	if len(outliers) > f {
		outliers = outliers[:f]
	}
	drop := make(map[int]bool, len(outliers))
	for _, o := range outliers {
		drop[o.idx] = true
	}

	kept := make([][]float64, 0, n-len(drop))
	keptIdx := make([]int, 0, n-len(drop))
	for i := 0; i < n; i++ {
		if drop[i] {
			continue
		}
		kept = append(kept, updates[i])
		keptIdx = append(keptIdx, i)
	}
	if len(kept) == 0 {
		return nil, nil, fmt.Errorf("robust aggregate removed every update")
	}
	agg, err := Mean(kept)
	if err != nil {
		return nil, nil, fmt.Errorf("robust aggregate: %w", err)
	}
	return agg, keptIdx, nil
}
