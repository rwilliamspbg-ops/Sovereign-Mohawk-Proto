package main

import (
	"fmt"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func poisonedBatch() [][]float64 {
	batch := make([][]float64, 0, 6)
	for n := 0; n < 5; n++ {
		v := make([]float64, 128)
		for i := range v {
			v[i] = float64((i+n)%7-3) / 10.0
		}
		batch = append(batch, v)
	}
	poison := make([]float64, 128)
	poison[0] = 1000000.0
	batch = append(batch, poison)
	return batch
}

func TestProcessLiveMultiKrumFiltersPoison(t *testing.T) {
	selected, filtered, err := processLiveMultiKrum(poisonedBatch(), 1, 0)
	if err != nil {
		t.Fatalf("Multi-Krum failed: %v", err)
	}
	if filtered < 1 {
		t.Fatalf("filtered = %d, want at least 1", filtered)
	}
	if selected != 6-filtered {
		t.Fatalf("selected=%d filtered=%d, inconsistent", selected, filtered)
	}
}

func TestProcessLiveMultiKrumRequiresEnoughUpdates(t *testing.T) {
	if _, _, err := processLiveMultiKrum(poisonedBatch()[:2], 1, 0); err == nil {
		t.Fatal("expected precondition error for n=2 f=1")
	}
}

func TestProcessLiveMultiKrumIndicesIdentifiesPoison(t *testing.T) {
	batch := poisonedBatch()
	indices, err := processLiveMultiKrumIndices(batch, 1, 0)
	if err != nil {
		t.Fatalf("Multi-Krum failed: %v", err)
	}
	for _, idx := range indices {
		if idx == len(batch)-1 {
			t.Fatal("poisoned gradient was selected by Multi-Krum")
		}
	}
}

func TestProcessLiveMultiKrumM5FiltersOnlyPoison(t *testing.T) {
	batch := poisonedBatch()
	indices, err := processLiveMultiKrumIndices(batch, 1, 5)
	if err != nil {
		t.Fatalf("Multi-Krum failed: %v", err)
	}
	if len(indices) != 5 {
		t.Fatalf("selected = %d, want 5", len(indices))
	}
	for _, idx := range indices {
		if idx == len(batch)-1 {
			t.Fatal("poisoned gradient was selected with m=5")
		}
	}
}

// TestCollectorRejectsWhenMultiKrumDisabled verifies the fail-closed default:
// with f <= 0 every submission is rejected (including stale/duplicate rounds)
// and nothing is staged for aggregation.
func TestCollectorRejectsWhenMultiKrumDisabled(t *testing.T) {
	c := newGradientBatchCollectorWithGuard(10, 0, 0, newReplayGuard(0))

	cases := []struct {
		name   string
		node   string
		task   string
		round  int
		vector []float64
	}{
		{"fresh", "n1", "t", 1, []float64{1, 2, 3}},
		{"duplicate", "n1", "t", 1, []float64{1, 2, 3}},
		{"stale", "n1", "t", 0, []float64{4, 5, 6}},
	}
	for _, tc := range cases {
		if ok, reason := c.add(tc.node, tc.task, tc.round, tc.vector); ok {
			t.Fatalf("%s: gradient accepted with f=0 (no aggregation)", tc.name)
		} else if reason != "multikrum_disabled_failclosed" {
			t.Fatalf("%s: reason = %q, want multikrum_disabled_failclosed", tc.name, reason)
		}
	}
	if len(c.pending) != 0 {
		t.Fatalf("pending = %d, want 0 when Multi-Krum is disabled", len(c.pending))
	}
}

// TestCollectorRejectsBatchOnAggregationError verifies that a batch which
// cannot be aggregated is not acknowledged: the completing submission returns
// false and no entries remain staged.
func TestCollectorReplacesStaleNodePending(t *testing.T) {
	c := newGradientBatchCollectorWithGuard(10, 2, 6, newReplayGuard(0))
	vec := func(i int) []float64 {
		v := make([]float64, 8)
		for j := range v {
			v[j] = float64(i*8 + j)
		}
		return v
	}
	for i := 0; i < 9; i++ {
		if ok, reason := c.add(fmt.Sprintf("n%d", i), "t", i+1, vec(i)); !ok {
			t.Fatalf("buffered gradient %d rejected: %q", i, reason)
		}
	}
	// A newer round for an already-pending node replaces the stale pending entry.
	if ok, reason := c.add("n0", "t", 4, vec(0)); !ok {
		t.Fatalf("newer round for pending n0 rejected: %q", reason)
	}
	if ok, reason := c.add("n0", "t", 5, vec(0)); !ok {
		t.Fatalf("newer round for pending n0 rejected: %q", reason)
	}
	// An older round for n0 must be rejected by the replay guard.
	if ok, reason := c.add("n0", "t", 3, vec(0)); ok {
		t.Fatalf("stale n0 round 3 accepted (reason %q)", reason)
	}
	if len(c.pending) != 9 {
		t.Fatalf("pending = %d, want 9 unique nodes", len(c.pending))
	}
	rounds := make(map[string]int, len(c.pending))
	for _, e := range c.pending {
		if _, exists := rounds[e.node]; exists {
			t.Fatalf("duplicate pending node %s", e.node)
		}
		rounds[e.node] = e.round
	}
	if rounds["n0"] != 5 {
		t.Fatalf("pending n0 round = %d, want 5", rounds["n0"])
	}
}

func TestCollectorRejectsBatchOnAggregationError(t *testing.T) {
	c := newGradientBatchCollectorWithGuard(5, 1, 0, newReplayGuard(0))
	for i := 0; i < 4; i++ {
		v := make([]float64, 8)
		for j := range v {
			v[j] = float64(i*8 + j)
		}
		if ok, reason := c.add(fmt.Sprintf("n%d", i), "t", i+1, v); !ok {
			t.Fatalf("buffered gradient %d rejected: %q", i, reason)
		}
	}

	huge := make([]float64, 8)
	for j := range huge {
		huge[j] = 1e200
	}
	if ok, reason := c.add("poison", "t", 5, huge); ok {
		t.Fatal("gradient admitted into a batch that cannot be aggregated")
	} else if reason != "multikrum_aggregation_failed" {
		t.Fatalf("reason = %q, want multikrum_aggregation_failed", reason)
	}
	if len(c.pending) != 0 {
		t.Fatalf("pending = %d, want 0 after rejected batch", len(c.pending))
	}
}

func postKrumTestVectors() [][]float64 {
	rows := make([][]float64, 0, 8)
	for i := 0; i < 6; i++ {
		rows = append(rows, []float64{0, 0})
	}
	rows = append(rows, []float64{0.05, 0.05}, []float64{0.05, 0.05})
	return rows
}

func TestVectorsToAggregatePostKrumMedian(t *testing.T) {
	vectors := postKrumTestVectors()
	kept := []int{0, 1, 2, 3, 4, 5, 6, 7}
	got, err := vectorsToAggregate(vectors, kept, string(internal.PostKrumMedian), 0)
	if err != nil {
		t.Fatalf("vectorsToAggregate(median) error = %v", err)
	}
	want, err := internal.Median(vectors)
	if err != nil {
		t.Fatalf("Median error = %v", err)
	}
	for j := range want {
		if got[j] != want[j] {
			t.Fatalf("coordinate %d = %v, want %v", j, got[j], want[j])
		}
	}
}

func TestVectorsToAggregateDefaultMeanUnchanged(t *testing.T) {
	vectors := postKrumTestVectors()
	kept := []int{0, 1, 2, 3, 4, 5, 6, 7}
	got, err := vectorsToAggregate(vectors, kept, "mean", 0)
	if err != nil {
		t.Fatalf("vectorsToAggregate(mean) error = %v", err)
	}
	want, err := internal.Mean(vectors)
	if err != nil {
		t.Fatalf("Mean error = %v", err)
	}
	for j := range want {
		if got[j] != want[j] {
			t.Fatalf("coordinate %d = %v, want mean %v", j, got[j], want[j])
		}
	}
}

func TestVectorsToAggregateInvalidConfigFailsClosed(t *testing.T) {
	vectors := postKrumTestVectors()
	kept := []int{0, 1, 2, 3, 4, 5, 6, 7}
	if _, err := vectorsToAggregate(vectors, kept, "bogus", 0); err == nil {
		t.Fatal("unknown post-Krum mode returned nil error")
	}
	if _, err := vectorsToAggregate(vectors, kept, string(internal.PostKrumMedian), 0.1); err == nil {
		t.Fatal("median with non-zero trim fraction returned nil error")
	}
	if _, err := vectorsToAggregate(vectors, kept, string(internal.PostKrumTrim), 0.9); err == nil {
		t.Fatal("trim fraction 0.9 for n=8 returned nil error")
	}
}

func TestCollectorRejectsRobustWithPostReduction(t *testing.T) {
	if _, err := newGradientBatchCollectorWithPostModeAndGuard(10, 1, 0, "robust", string(internal.PostKrumMedian), 0, newReplayGuard(0)); err == nil {
		t.Fatal("robust aggregator accepted a non-default post-Krum reduction")
	}
}
