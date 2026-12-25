package internal

import (
	"strings"
	"testing"
)

// TestMultiKrumSelect_InvalidFDistribution pins the f >= n/2 style invalid
// configs. MultiKrumSelect requires n > 2f+2, so these must reject before
// constructing distances or selecting a top-m.
func TestMultiKrumSelect_InvalidFDistribution(t *testing.T) {
	cases := []struct {
		name    string
		updates [][]float64
		f       int
	}{
		{"n6_f3", [][]float64{{0}, {1}, {2}, {3}, {4}, {5}}, 3},
		{"n8_f4", [][]float64{{0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}}, 4},
		{"n10_f5", [][]float64{{0}, {1}, {2}, {3}, {4}, {5}, {6}, {7}, {8}, {9}}, 5},
		{"n5_f2", [][]float64{{0}, {1}, {2}, {3}, {4}}, 2},
		{"n4_f1", [][]float64{{0}, {1}, {2}, {3}}, 1},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			selected, scores, err := MultiKrumSelect(tc.updates, tc.f, 0)
			if err == nil {
				t.Fatalf("MultiKrumSelect(n=%d f=%d) succeeded (selected %v, scores %v); the envelope requires n > 2f+2",
					len(tc.updates), tc.f, selected, scores)
			}
			if selected != nil || scores != nil {
				t.Fatalf("invalid f returned partial results: selected=%v scores=%v", selected, scores)
			}
			if !strings.Contains(err.Error(), "n > 2f+2") {
				t.Errorf("error %q does not state the n > 2f+2 precondition", err.Error())
			}
		})
	}
}

// TestMultiKrumSelect_EmptyGradientDimensionRejected pins the zero-dimension
// case: a gradient with no components carries no information and would make
// every distance zero, so the selector must reject it rather than fabricate a
// selection. The mixed-dimension case is already covered separately; this
// covers the all-empty and one-empty inner slices.
func TestMultiKrumSelect_EmptyGradientDimensionRejected(t *testing.T) {
	cases := []struct {
		name    string
		updates [][]float64
		want    string
	}{
		{"all_empty", [][]float64{{}, {}, {}, {}, {}, {}}, "non-empty"},
		{"one_empty", [][]float64{{1}, {}, {2}, {3}, {4}, {5}}, "dimension"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			selected, scores, err := MultiKrumSelect(tc.updates, 1, 2)
			if err == nil {
				t.Fatalf("MultiKrumSelect accepted a zero-dimension gradient (selected %v, scores %v)", selected, scores)
			}
			if selected != nil || scores != nil {
				t.Fatalf("zero-dimension input returned partial results: selected=%v scores=%v", selected, scores)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err.Error(), tc.want)
			}
		})
	}
}

// TestMultiKrumAggregate_EmptyDimensionRejected pins the aggregate wrapper: it
// must not publish a mean for a zero-dimension update batch.
func TestMultiKrumAggregate_EmptyDimensionRejected(t *testing.T) {
	mean, selected, scores, err := MultiKrumAggregate([][]float64{{}, {}, {}, {}, {}, {}}, 1, 2)
	if err == nil {
		t.Fatalf("MultiKrumAggregate accepted a zero-dimension gradient (mean %v, selected %v, scores %v)", mean, selected, scores)
	}
	if mean != nil || selected != nil || scores != nil {
		t.Fatalf("zero-dimension aggregate returned partial results: mean=%v selected=%v scores=%v", mean, selected, scores)
	}
	if !strings.Contains(err.Error(), "non-empty") {
		t.Errorf("error %q does not mention the non-empty dimension requirement", err.Error())
	}
}
