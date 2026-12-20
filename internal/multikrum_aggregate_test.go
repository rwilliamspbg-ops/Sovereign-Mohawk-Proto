package internal

import (
	"math"
	"reflect"
	"testing"
)

// TestMultiKrumAggregate_MeanOfSelectedSet pins the Go-facing aggregate content
// of matrix row 16 (MultiKrumAggregate mirrors the Lean mkAggregate mean-of-selected
// rule). The Lean convergence theorem is not machine-checked against Go; this
// test pins the aggregate the row's Go reference actually computes: the
// elementwise mean of the selected updates, with Byzantine outliers filtered.
func TestMultiKrumAggregate_MeanOfSelectedSet(t *testing.T) {
	updates := [][]float64{
		{1.0, 1.0},
		{1.1, 0.9},
		{0.9, 1.1},
		{10.0, 10.0}, // Byzantine outlier
		{1.0, 1.05},
	}
	const f, m = 1, 3

	mean, selected, _, err := MultiKrumAggregate(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumAggregate failed: %v", err)
	}
	selectedOnly, _, err := MultiKrumSelect(updates, f, m)
	if err != nil {
		t.Fatalf("MultiKrumSelect failed: %v", err)
	}
	if !reflect.DeepEqual(selected, selectedOnly) {
		t.Fatalf("aggregate selected = %v, select selected = %v; the aggregate must use the same selection", selected, selectedOnly)
	}
	if len(selected) != m {
		t.Fatalf("len(selected) = %d, want %d", len(selected), m)
	}
	for _, idx := range selected {
		if idx == 3 {
			t.Fatalf("outlier index 3 selected; Multi-Krum must filter it")
		}
	}

	dim := len(updates[0])
	if len(mean) != dim {
		t.Fatalf("len(mean) = %d, want %d", len(mean), dim)
	}
	for j := 0; j < dim; j++ {
		sum := 0.0
		for _, idx := range selected {
			sum += updates[idx][j]
		}
		want := sum / float64(len(selected))
		if math.Abs(mean[j]-want) > 1e-12*max(1.0, math.Abs(want)) {
			t.Errorf("mean[%d] = %v, want %v (mean of selected %v)", j, mean[j], want, selected)
		}
		if math.IsNaN(mean[j]) || math.IsInf(mean[j], 0) {
			t.Errorf("mean[%d] = %v, want finite", j, mean[j])
		}
	}
}
