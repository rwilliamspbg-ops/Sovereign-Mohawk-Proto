package internal

import (
	"errors"
	"math"
	"testing"
)

func TestMultiKrumAggregate_LargeIdenticalMeanFinite(t *testing.T) {
	for _, v := range []float64{1e308, math.MaxFloat64} {
		updates := make([][]float64, 6)
		for i := range updates {
			updates[i] = []float64{v, v}
		}
		mean, selected, _, err := MultiKrumAggregate(updates, 0, 3)
		if err != nil {
			t.Fatalf("v=%v: MultiKrumAggregate failed: %v", v, err)
		}
		if len(mean) != 2 || len(selected) != 3 {
			t.Fatalf("v=%v: got dim=%d selected=%d, want 2/3", v, len(mean), len(selected))
		}
		for i, m := range mean {
			if math.IsInf(m, 0) || math.IsNaN(m) {
				t.Fatalf("v=%v component %d: non-finite mean %v", v, i, m)
			}
			if math.Abs(m-v) > math.Abs(v)*1e-12 {
				t.Fatalf("v=%v component %d: mean=%v, want %v", v, i, m, v)
			}
		}
	}
}

func TestMultiKrumAggregate_CrossSignDistanceOverflowRejected(t *testing.T) {
	// Large same-sign updates overflow the *sum*; opposite-sign updates make
	// the pairwise squared distance overflow and must be rejected before
	// ranking (the fail-closed behavior, not a non-finite aggregate).
	updates := [][]float64{
		{1e308}, {1e308}, {1e308}, {-1e308}, {-1e308}, {-1e308},
	}
	_, _, _, err := MultiKrumAggregate(updates, 0, 3)
	if err == nil {
		t.Fatal("expected distance-overflow rejection")
	}
	if !errors.Is(err, errDistanceOverflow) {
		t.Fatalf("got %v, want errDistanceOverflow", err)
	}
}

func TestMultiKrumAggregate_NonFiniteRejected(t *testing.T) {
	updates := [][]float64{
		{1, 2, 3}, {4, 5, 6}, {7, 8, 9},
		{math.NaN(), 1, 1}, {2, 2, 2}, {3, 3, 3},
	}
	_, _, _, err := MultiKrumAggregate(updates, 0, 3)
	if err == nil {
		t.Fatal("expected non-finite gradient rejection")
	}
	if !errors.Is(err, errNonFiniteGradient) {
		t.Fatalf("got %v, want errNonFiniteGradient", err)
	}
}

func TestMultiKrumAggregate_NormalMeanFinite(t *testing.T) {
	updates := [][]float64{{1, 2, 3}, {3, 2, 1}, {2, 2, 2}}
	mean, _, _, err := MultiKrumAggregate(updates, 0, 3)
	if err != nil {
		t.Fatalf("MultiKrumAggregate failed: %v", err)
	}
	for i, want := range []float64{2, 2, 2} {
		if math.Abs(mean[i]-want) > 1e-12 {
			t.Fatalf("component %d = %v, want %v", i, mean[i], want)
		}
	}
}
