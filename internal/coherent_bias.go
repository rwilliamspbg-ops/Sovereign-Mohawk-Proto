package internal

import (
	"fmt"
	"math"
	"sort"
)

// Coherent-bias detector and robust-reduction selector (AG-01).
//
// This file is additive: it wires into nothing. It provides a MAD-based
// per-coordinate dispersion detector for a candidate update matrix and a
// helper that maps the detector verdict onto the optional Stage-B reduction
// (internal/post_krum.go). The default aggregation path is unchanged; a caller
// that adopts SelectReduction is opting in.
//
// Motivation. Multi-Krum selects the m updates with the smallest summed
// distance to their neighbours, which is exactly the honest cloud when a
// Byzantine minority places itself *inside* that cloud (a coherent bias): a
// centroid + small-offset update has a low neighbour-distance sum and is
// selected alongside the honest updates, so the separation hypothesis Multi-Krum
// relies on does not hold. A coordinate-wise median or trimmed mean over the
// selected set rejects a coherent minority (it is strictly less than half the
// selected set) without needing to identify it. A gross, isolated outlier (e.g.
// a 1e6 coordinate) is a different regime: Multi-Krum already excludes it, the
// cloud is not coherent, and the plain mean of the selected set is the right
// answer.
//
// Detector. For each coordinate j the robust centre is the median and the
// robust scale is the scaled median absolute deviation sigma_j =
// 1.4826 * MAD_j (the factor makes sigma_j a consistent estimator of the
// Gaussian standard deviation). The per-coordinate scale is floored at the
// pooled scale 1.4826 * median_j(MAD_j) so a single coordinate whose sample MAD
// happens to be small cannot inflate the dispersion on its own; the pooled
// scale is itself robust and, in the homogeneous clouds this detector targets,
// matches the true per-coordinate scale. The dispersion is the largest
// per-coordinate robust z-score over the matrix:
//
//	dispersion = max_{i,j} |updates[i][j] - median_j| / max(sigma_j, pooledScale)
//
// A tight cloud -- honest updates plus a coherent Byzantine minority -- has all
// z-scores O(1), so the dispersion is small and the matrix is "coherent". A
// single gross outlier drives one z-score to ~10^6, so the dispersion is large
// and the matrix is not coherent. MAD is used for the scale precisely because
// it is not inflated by the same outlier the detector is trying to catch; the
// extreme deviation (not the scale) is what carries the signal.

// coherentBiasMaxRobustZ is the per-coordinate robust z-score above which the
// update cloud is classified as NOT coherent (a gross outlier is present). For
// an honest Gaussian cloud of this size the floored statistic's maximum is
// ~3-6 (the max of ~n*dim standardised deviations), so the threshold sits
// above it, while the z-score of any isolated gross outlier is orders of
// magnitude larger -- the two regimes are separated by a wide margin rather
// than a tuned boundary.
const coherentBiasMaxRobustZ = 10.0

// CoherentBias reports whether the update cloud is coherent and its measured
// per-coordinate robust dispersion.
//
// coherent is true when dispersion <= coherentBiasMaxRobustZ: the updates form
// a single tight cloud, so a coherent Byzantine minority can hide inside the
// honest majority and a robust (median/trim) reduction is warranted. coherent
// is false when a gross outlier inflates the dispersion; that regime is already
// handled by Multi-Krum selection and the plain mean of the selected set is the
// appropriate reduction.
//
// The input is validated like the rest of the aggregation layer (non-empty,
// rectangular, finite components); an invalid matrix returns an error and
// coherent=false.
// CoherentBias reports whether the update cloud is coherent and its measured
// per-coordinate robust dispersion, using the default robust-Z threshold
// coherentBiasMaxRobustZ. It is a wrapper around CoherentBiasThreshold.
func CoherentBias(updates [][]float64) (coherent bool, dispersion float64, err error) {
	return coherentBiasWithZ(updates, coherentBiasMaxRobustZ)
}

// CoherentBiasThreshold is CoherentBias with a configurable robust-Z threshold:
// coherent is true when dispersion <= zMax. The threshold is in robust-Z units
// (the same scale as coherentBiasMaxRobustZ), not a raw gradient magnitude.
func CoherentBiasThreshold(updates [][]float64, zMax float64) (coherent bool, dispersion float64, err error) {
	return coherentBiasWithZ(updates, zMax)
}

// coherentBiasWithZ is the shared detector core: it computes the per-coordinate
// median and scaled MAD (floored at the pooled scale), then returns whether the
// largest robust z-score is within zMax and the measured dispersion. The input
// is validated like the rest of the aggregation layer (non-empty, rectangular,
// finite components); an invalid matrix returns an error and coherent=false.
func coherentBiasWithZ(updates [][]float64, zMax float64) (coherent bool, dispersion float64, err error) {
	n, dim, err := validateRobustMatrix(updates, "coherent bias detection")
	if err != nil {
		return false, 0, err
	}

	// Per-coordinate robust centre (median) and scaled MAD.
	centre := make([]float64, dim)
	mad := make([]float64, dim)
	scratch := make([]float64, n)
	for j := 0; j < dim; j++ {
		for i := 0; i < n; i++ {
			scratch[i] = updates[i][j]
		}
		sort.Float64s(scratch)
		centre[j] = medianSorted(scratch)
		for i := 0; i < n; i++ {
			scratch[i] = math.Abs(scratch[i] - centre[j])
		}
		sort.Float64s(scratch)
		mad[j] = medianSorted(scratch)
	}

	// Pooled robust scale (median of the per-coordinate MADs). If every
	// coordinate is constant across the whole matrix there is no dispersion at
	// all: the cloud is trivially coherent.
	pooledMAD := medianOfCopy(mad)
	if pooledMAD == 0 {
		return true, 0, nil
	}
	pooledScale := 1.4826 * pooledMAD

	disp := 0.0
	for j := 0; j < dim; j++ {
		scale := 1.4826 * mad[j]
		if scale < pooledScale {
			scale = pooledScale
		}
		for i := 0; i < n; i++ {
			z := math.Abs(updates[i][j]-centre[j]) / scale
			if z > disp {
				disp = z
			}
		}
	}
	return disp <= zMax, disp, nil
}

// SelectReduction maps the CoherentBias verdict (default threshold) onto the
// optional Stage-B reduction (internal/post_krum.go) for the Krum-selected set.
// It is a wrapper around SelectReductionThreshold.
func SelectReduction(updates [][]float64, f int) (PostKrumAgg, error) {
	return SelectReductionThreshold(updates, f, coherentBiasMaxRobustZ)
}

// SelectReductionThreshold maps the CoherentBiasThreshold verdict onto the
// optional Stage-B reduction with a configurable robust-Z threshold zMax.
//
// When the cloud is coherent (a Byzantine minority can hide inside the honest
// majority, so the Multi-Krum separation hypothesis does not hold) it returns
// PostKrumMedian, the strongest coordinate-wise robust reduction: a
// coordinate-wise median rejects a coherent minority because that minority is
// strictly less than half the selected set. (PostKrumTrim with a 0.1 trim
// fraction is the documented alternative; median is chosen here because it
// needs no additional fraction and is unambiguous.) When the cloud is not
// coherent it returns PostKrumMean, reproducing the current mean-of-selected
// behaviour -- a gross outlier is already excluded by Multi-Krum selection, so
// no further reduction is warranted.
//
// f is the Byzantine budget the caller intends to pass to Multi-Krum. It is
// validated here so a caller cannot silently select a reduction for a negative
// budget; the reduction choice itself does not depend on f. The input matrix is
// validated through CoherentBiasThreshold.
func SelectReductionThreshold(updates [][]float64, f int, zMax float64) (PostKrumAgg, error) {
	if f < 0 {
		return "", fmt.Errorf("coherent-bias reduction selection requires non-negative f (got %d)", f)
	}
	coherent, _, err := CoherentBiasThreshold(updates, zMax)
	if err != nil {
		return "", err
	}
	if coherent {
		return PostKrumMedian, nil
	}
	return PostKrumMean, nil
}

// medianSorted returns the median of an already-sorted slice using numpy's
// convention: the middle element for odd length, the mean of the two middle
// elements for even length. It does not copy or validate.
func medianSorted(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return math.NaN()
	}
	mid := n / 2
	if n%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

// medianOfCopy returns the median of a copy of xs (numpy convention) without
// mutating the caller's slice.
func medianOfCopy(xs []float64) float64 {
	cp := make([]float64, len(xs))
	copy(cp, xs)
	sort.Float64s(cp)
	return medianSorted(cp)
}
