package internal

import (
	"fmt"
	"math"
	"strings"
)

// PostKrumAgg selects the optional Stage-B reduction applied to the set
// surviving Multi-Krum (or to the full selected set when ByzantineF is 0).
// The default is PostKrumMean, which reproduces today's mean-of-selected
// behavior bit-for-bit; trim/median are opt-in and never change the default.
type PostKrumAgg string

const (
	PostKrumMean   PostKrumAgg = "mean"
	PostKrumTrim   PostKrumAgg = "trim"
	PostKrumMedian PostKrumAgg = "median"
)

// ParsePostKrumAgg validates a configured post-stage name. Unknown values
// fail closed rather than silently falling back to mean.
func ParsePostKrumAgg(value string) (PostKrumAgg, error) {
	switch PostKrumAgg(strings.ToLower(strings.TrimSpace(value))) {
	case "", PostKrumMean:
		return PostKrumMean, nil
	case PostKrumTrim:
		return PostKrumTrim, nil
	case PostKrumMedian:
		return PostKrumMedian, nil
	default:
		return "", fmt.Errorf("unknown post-krum aggregation %q (want mean, trim, or median)", value)
	}
}

// PostKrumAggregate applies the optional Stage-B reduction to the Krum-selected
// (or fully selected) matrix. trimFraction is the fraction of the selected set
// removed from each tail for PostKrumTrim; it must be in [0, 0.5). The trim
// count is ceil(n*trimFraction); if that leaves an empty window the call fails
// closed instead of silently degrading to mean. PostKrumMedian ignores the
// fraction and rejects a non-zero value so the configuration cannot be
// ambiguous. PostKrumMean requires trimFraction == 0.
//
// This is runtime policy, not a Lean theorem: the Lean Multi-Krum models are
// unchanged, and the reduction is documented as empirical. It also does not
// change n_used, so any DP noise denominator based on the selected count is
// unchanged.
func PostKrumAggregate(updates [][]float64, agg PostKrumAgg, trimFraction float64) ([]float64, error) {
	n, _, err := validateRobustMatrix(updates, "post-krum aggregation")
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("post-krum aggregation requires at least one update")
	}

	switch agg {
	case PostKrumMean:
		if trimFraction != 0 {
			return nil, fmt.Errorf("mean post-krum aggregation requires trimFraction 0 (got %v)", trimFraction)
		}
		return Mean(updates)
	case PostKrumTrim:
		if trimFraction < 0 || trimFraction >= 0.5 {
			return nil, fmt.Errorf("trim fraction must be in [0, 0.5) (got %v)", trimFraction)
		}
		f := int(math.Ceil(float64(n) * trimFraction))
		if 2*f >= n {
			return nil, fmt.Errorf("trim fraction %v leaves an empty window for n=%d (f=%d); reduce TrimFraction", trimFraction, n, f)
		}
		return TrimmedMean(updates, f)
	case PostKrumMedian:
		if trimFraction != 0 {
			return nil, fmt.Errorf("median post-krum aggregation requires trimFraction 0 (got %v)", trimFraction)
		}
		return Median(updates)
	default:
		return nil, fmt.Errorf("unknown post-krum aggregation %q", agg)
	}
}
