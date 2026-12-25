package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/reputation"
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

func newReputationCollector(t *testing.T, size, f, m int, cfg reputation.Config, reference []float64) (*gradientBatchCollector, *reputation.Tracker) {
	t.Helper()
	tr, err := reputation.New(cfg)
	if err != nil {
		t.Fatalf("reputation.New: %v", err)
	}
	if reference != nil {
		if err := tr.SetReference(reference); err != nil {
			t.Fatalf("SetReference: %v", err)
		}
	}
	c, err := newGradientBatchCollectorWithReputationAndGuard(size, f, m, "multikrum", string(internal.PostKrumMean), 0, tr, newReplayGuard(0))
	if err != nil {
		t.Fatalf("newGradientBatchCollectorWithReputationAndGuard: %v", err)
	}
	return c, tr
}

// liveLikeBatch models the live seeded honest distribution (per-node/per-round
// uniform in [0,2), mean 1.0) plus one adaptive Byzantine at 0.95 with the
// live generator's ±0.01 jitter. The Byzantine is inside the honest cloud, so
// Multi-Krum keeps it; the reputation layer is the only thing that can remove it.
func expectedKrumHonestMean(log *decisionLog, exclude string) []float64 {
	selected := make(map[string]bool)
	for _, n := range log.SelectedNodes {
		if n != exclude {
			selected[n] = true
		}
	}
	if len(selected) == 0 || len(log.Entries) == 0 {
		return nil
	}
	dim := len(log.Entries[0].Vector)
	sum := make([]float64, dim)
	for _, e := range log.Entries {
		if !selected[e.Node] {
			continue
		}
		for j := 0; j < dim && j < len(e.Vector); j++ {
			sum[j] += e.Vector[j]
		}
	}
	out := make([]float64, dim)
	for j := range out {
		out[j] = sum[j] / float64(len(selected))
	}
	return out
}

func liveLikeBatch(round int) [][]float64 {
	vectors := make([][]float64, 8)
	for i := 0; i < 7; i++ {
		v := make([]float64, 8)
		for j := range v {
			h := uint64(round)*1000003 + uint64(i*131+j*17)
			h = h*6364136223846793005 + 1442695040888963407
			v[j] = float64(h>>33%2000000) / 1000000.0
		}
		vectors[i] = v
	}
	byzantine := make([]float64, 8)
	for j := range byzantine {
		byzantine[j] = 0.95 + 0.01*math.Sin(float64(round*7+j*3)+0.5)
	}
	vectors[7] = byzantine
	return vectors
}

func quietBatch(honest []float64, byzantine []float64) [][]float64 {
	vectors := make([][]float64, 0, 8)
	for i := 0; i < 7; i++ {
		vectors = append(vectors, honest)
	}
	vectors = append(vectors, byzantine)
	return vectors
}

// TestCollectorReputationQuarantinesQuietPersistentOffset is the live-path
// analogue of the offline full-spectrum result: a low-bias Byzantine update that
// Multi-Krum keeps must be quarantined after MinHistory, and the aggregate must
// converge to the honest mean. It also pins the warm-up: the same Byzantine must
// not be quarantined before MinHistory observations.
func TestCollectorReputationQuarantinesQuietPersistentOffset(t *testing.T) {
	cfg := reputation.DefaultConfig()
	cfg.Mode = reputation.ModeProvisional
	cfg.MinHistory = 4
	cfg.Window = 8
	cfg.MinCumulativeBias = 0.02
	c, _ := newReputationCollector(t, 8, 1, 7, cfg, nil)

	for round := 1; round <= 8; round++ {
		vectors := liveLikeBatch(round)
		for i, v := range vectors {
			if ok, reason := c.add(fmt.Sprintf("n%d", i), "t", round, v); !ok {
				t.Fatalf("round %d node %d rejected: %s", round, i, reason)
			}
		}
		_, lastRep, lastAgg := c.snapshot()
		if lastRep == nil {
			t.Fatalf("round %d: no reputation decision recorded", round)
		}
		lastLog, _, lastAgg := c.snapshot()
		if lastLog == nil || lastAgg == nil {
			t.Fatalf("round %d: no decision/aggregate recorded", round)
		}
		byzDecision := lastRep.Decision("n7")
		if round < 4 {
			if byzDecision.Action != reputation.ActionAccept {
				t.Errorf("round %d: Byzantine action=%s (%s), want accept before MinHistory", round, byzDecision.Action, byzDecision.Reason)
			}
		}
		if round == 4 {
			if byzDecision.Action != reputation.ActionQuarantine {
				t.Errorf("round 4: Byzantine action=%s (%s), want quarantine after MinHistory", byzDecision.Action, byzDecision.Reason)
			}
			expected := expectedKrumHonestMean(lastLog, "n7")
			if expected == nil {
				t.Fatalf("round 4: no Krum-selected honest entries to compare against")
			}
			maxErr := 0.0
			for j := range expected {
				maxErr = max(maxErr, abs(lastAgg[j]-expected[j]))
			}
			if maxErr > 1e-9 {
				t.Fatalf("round 4 post-quarantine aggregate error vs Krum-kept honest mean = %g, want <= 1e-9", maxErr)
			}
		}
	}
	lastLog, lastRep, lastAgg := c.snapshot()
	if lastLog == nil || lastRep == nil || lastAgg == nil {
		t.Fatal("no final reputation/aggregate recorded")
	}
	maxErr := 0.0
	expected := expectedKrumHonestMean(lastLog, "n7")
	if expected == nil {
		t.Fatal("final: no Krum-selected honest entries to compare against")
	}
	for j := range expected {
		maxErr = max(maxErr, abs(lastAgg[j]-expected[j]))
	}
	if maxErr > 1e-9 {
		t.Fatalf("final post-quarantine aggregate error vs honest mean = %g, want <= 1e-9", maxErr)
	}
	for _, d := range lastRep.Decisions {
		if d.Node == "n7" {
			if d.Action != reputation.ActionQuarantine {
				t.Errorf("final Byzantine action=%s (%s), want quarantine", d.Action, d.Reason)
			}
			continue
		}
		if d.Action != reputation.ActionAccept {
			t.Errorf("honest %s action=%s (%s), want accept", d.Node, d.Action, d.Reason)
		}
	}
}

// TestCollectorReputationTrustedMissingFailsClosed verifies that trusted mode
// with no explicit reference rejects the batch instead of falling back to a
// batch median or unfiltered aggregation.
func TestCollectorReputationTrustedMissingFailsClosed(t *testing.T) {
	cfg := reputation.DefaultConfig()
	cfg.Mode = reputation.ModeTrusted
	c, _ := newReputationCollector(t, 8, 1, 7, cfg, nil)
	vectors := make([][]float64, 8)
	for i := range vectors {
		vectors[i] = make([]float64, 8)
		for j := range vectors[i] {
			vectors[i][j] = float64(i*8 + j)
		}
	}
	for i, v := range vectors {
		ok, reason := c.add(fmt.Sprintf("n%d", i), "t", 1, v)
		if i < len(vectors)-1 {
			if !ok {
				t.Fatalf("buffered node %d rejected before batch completion: %s", i, reason)
			}
			continue
		}
		if ok {
			t.Fatalf("node %d accepted with trusted reference missing", i)
		}
		if !strings.Contains(reason, "reputation") || !strings.Contains(reason, "trusted") {
			t.Fatalf("node %d reason = %q, want a trusted-reference fail-closed reason", i, reason)
		}
	}
	if len(c.pending) != 0 {
		t.Fatalf("pending = %d, want 0 after trusted-reference fail-closed rejection", len(c.pending))
	}
}

// TestCollectorReputationAllQuarantinedFailsClosed verifies that a batch where
// every kept node is quarantined is rejected rather than aggregated with zero
// weights or silently falling back to the mean.
func TestCollectorReputationAllQuarantinedFailsClosed(t *testing.T) {
	cfg := reputation.DefaultConfig()
	cfg.Mode = reputation.ModeTrusted
	cfg.MinHistory = 1
	reference := make([]float64, 8)
	for j := range reference {
		reference[j] = 100.0
	}
	c, _ := newReputationCollector(t, 8, 1, 7, cfg, reference)
	vectors := make([][]float64, 8)
	for i := range vectors {
		vectors[i] = make([]float64, 8) // all at 0, far from the 100 reference
	}
	for i, v := range vectors {
		ok, reason := c.add(fmt.Sprintf("n%d", i), "t", 1, v)
		if i < len(vectors)-1 {
			if !ok {
				t.Fatalf("buffered node %d rejected before batch completion: %s", i, reason)
			}
			continue
		}
		if ok {
			t.Fatalf("node %d accepted an all-quarantined batch", i)
		}
		if !strings.Contains(reason, "reputation") {
			t.Fatalf("node %d reason = %q, want a reputation fail-closed reason", i, reason)
		}
	}
	if len(c.pending) != 0 {
		t.Fatalf("pending = %d, want 0 after all-quarantined rejection", len(c.pending))
	}
}

// TestCollectorReputationDisabledMatchesPlainPostKrum verifies the default-off
// invariant: with the layer disabled the collector uses the unchanged Multi-Krum
// + post-Krum mean path, records no reputation decision, and omits the reputation
// field from the decision JSON.
func TestCollectorReputationDisabledMatchesPlainPostKrum(t *testing.T) {
	c := newGradientBatchCollectorWithGuard(8, 1, 7, newReplayGuard(0))
	honest := make([]float64, 8)
	for j := range honest {
		honest[j] = 1.0
	}
	byzantine := make([]float64, 8)
	for j := range byzantine {
		byzantine[j] = 0.9
	}
	vectors := quietBatch(honest, byzantine)
	for i, v := range vectors {
		if ok, reason := c.add(fmt.Sprintf("n%d", i), "t", 1, v); !ok {
			t.Fatalf("node %d rejected: %s", i, reason)
		}
	}
	dl, rep, _ := c.snapshot()
	if dl == nil || rep != nil {
		t.Fatal("disabled decision log contains a reputation result")
	}
	kept, err := processLiveMultiKrumIndices(vectors, 1, 7)
	if err != nil {
		t.Fatalf("Multi-Krum: %v", err)
	}
	want, err := vectorsToAggregate(vectors, kept, string(internal.PostKrumMean), 0)
	if err != nil {
		t.Fatalf("plain post-Krum aggregate: %v", err)
	}
	if dl == nil {
		t.Fatal("disabled collector has no decision log")
	}
	for j := range want {
		if dl.Aggregate[j] != want[j] {
			t.Fatalf("coordinate %d aggregate = %v, want plain post-Krum %v", j, dl.Aggregate[j], want[j])
		}
	}
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func abs(a float64) float64 {
	if a < 0 {
		return -a
	}
	return a
}
