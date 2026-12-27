package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// coherentLiveBatch builds an honest cloud (deterministic small jitter around
// zero) plus a Byzantine minority. With byzOffset small and no gross outlier the
// Byzantine sits INSIDE the honest cloud (coherent), so Multi-Krum keeps it and
// only a robust reduction (median) removes its influence. With grossOutlier an
// extra vector with a 1e6 coordinate is appended (not coherent; Multi-Krum
// excludes it). Note: byzN Byzantine vectors at byzOffset are appended BEFORE
// the gross outlier; pass byzN=0 for a pure honest+gross-outlier batch.
func coherentLiveBatch(honestN, byzN int, byzOffset float64, grossOutlier bool) [][]float64 {
	vectors := make([][]float64, 0, honestN+byzN+1)
	for i := 0; i < honestN; i++ {
		v := make([]float64, 8)
		for j := range v {
			v[j] = float64(((i*7+j*3)%17)-8) / 100.0 // ~[-0.08, 0.08]
		}
		vectors = append(vectors, v)
	}
	for k := 0; k < byzN; k++ {
		v := make([]float64, 8)
		for j := range v {
			v[j] = byzOffset
		}
		vectors = append(vectors, v)
	}
	if grossOutlier {
		v := make([]float64, 8)
		v[0] = 1e6
		vectors = append(vectors, v)
	}
	return vectors
}

// coherentLiveHonestMean returns the mean of the first honestN rows (the honest
// vectors; any Byzantine/gross rows are appended after them).
func coherentLiveHonestMean(vectors [][]float64, honestN int) []float64 {
	dim := len(vectors[0])
	mean := make([]float64, dim)
	for i := 0; i < honestN; i++ {
		for j := range mean {
			mean[j] += vectors[i][j]
		}
	}
	inv := 1.0 / float64(honestN)
	for j := range mean {
		mean[j] *= inv
	}
	return mean
}

// coherentLiveFeed feeds a full batch (one gradient per node, single round) and
// returns the decision log plus the captured log output.
func coherentLiveFeed(t *testing.T, c *gradientBatchCollector, vectors [][]float64) (*decisionLog, string) {
	t.Helper()
	var buf strings.Builder
	orig := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(orig)
	for i, v := range vectors {
		if ok, reason := c.add(fmt.Sprintf("n%d", i), "t", 1, v); !ok {
			t.Fatalf("add %d rejected: %s", i, reason)
		}
	}
	dl, _, _ := c.snapshot()
	if dl == nil {
		t.Fatal("no decision logged after full batch")
	}
	return dl, buf.String()
}

// coherentLiveGuardDecision extracts and parses the coherent_bias_decision log
// line (handling the standard log timestamp prefix), if present.
func coherentLiveGuardDecision(logOut string) (map[string]any, bool) {
	const marker = "coherent_bias_decision "
	for _, line := range strings.Split(logOut, "\n") {
		if idx := strings.Index(line, marker); idx >= 0 {
			payload := strings.TrimSpace(line[idx+len(marker):])
			var m map[string]any
			if err := json.Unmarshal([]byte(payload), &m); err == nil {
				return m, true
			}
		}
	}
	return nil, false
}

func coherentLiveCloseTo(a, b []float64, tol float64) bool {
	if len(a) != len(b) {
		return false
	}
	for j := range a {
		if math.Abs(a[j]-b[j]) > tol {
			return false
		}
	}
	return true
}

// coherentLiveKeptVectors returns the Multi-Krum-selected vectors (in selection
// order) so the expected robust/mean reduction can be computed on the exact set
// the collector applies it to.
func coherentLiveKeptVectors(vectors [][]float64, f, m int) ([][]float64, error) {
	_, kept, _, err := internal.MultiKrumAggregate(vectors, f, m)
	if err != nil {
		return nil, err
	}
	out := make([][]float64, len(kept))
	for i, idx := range kept {
		out[i] = vectors[idx]
	}
	return out, nil
}

// TestCollectorCoherentBiasGuardLowBiasUsesMedian proves the guard ON switches
// Stage-B to the median for a coherent low-bias cloud: the aggregate equals the
// median of the Multi-Krum-selected set (the robust reduction the guard selected,
// which neutralizes the Byzantine minority), while the guard OFF aggregate equals
// the plain mean of the same selected set (bit-compatible), and the decision log
// records coherent=true/override=true/reduction=median (ON) or no line (OFF).
func TestCollectorCoherentBiasGuardLowBiasUsesMedian(t *testing.T) {
	const honestN, byzN, f = 16, 4, 4
	n := honestN + byzN
	vectors := coherentLiveBatch(honestN, byzN, 0.05, false)
	keptVecs, err := coherentLiveKeptVectors(vectors, f, n-f-2)
	if err != nil {
		t.Fatalf("MultiKrumAggregate: %v", err)
	}
	wantMedian, err := internal.PostKrumAggregate(keptVecs, internal.PostKrumMedian, 0)
	if err != nil {
		t.Fatalf("PostKrumAggregate(median): %v", err)
	}
	wantMean, err := internal.PostKrumAggregate(keptVecs, internal.PostKrumMean, 0)
	if err != nil {
		t.Fatalf("PostKrumAggregate(mean): %v", err)
	}

	cOn, err := newGradientBatchCollectorWithCoherentBiasGuard(n, f, n-f-2, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), true, 10.0)
	if err != nil {
		t.Fatalf("constructor(guard on): %v", err)
	}
	dlOn, logOn := coherentLiveFeed(t, cOn, vectors)
	d, ok := coherentLiveGuardDecision(logOn)
	if !ok {
		t.Fatal("guard ON: no coherent_bias_decision line logged")
	}
	if coherent, _ := d["coherent"].(bool); !coherent {
		t.Errorf("guard ON: coherent = %v, want true", d["coherent"])
	}
	if reduction, _ := d["reduction"].(string); reduction != string(internal.PostKrumMedian) {
		t.Errorf("guard ON: reduction = %v, want median", d["reduction"])
	}
	if override, _ := d["override"].(bool); !override {
		t.Errorf("guard ON: override = %v, want true", d["override"])
	}
	if !coherentLiveCloseTo(dlOn.Aggregate, wantMedian, 1e-12) {
		t.Errorf("guard ON aggregate = %v, want median-of-Krum-selected %v (the robust reduction the guard selected)", dlOn.Aggregate, wantMedian)
	}

	// Guard OFF: no log, aggregate == plain mean-of-Krum (bit-compatible).
	cOff, err := newGradientBatchCollectorWithCoherentBiasGuard(n, f, n-f-2, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), false, 10.0)
	if err != nil {
		t.Fatalf("constructor(guard off): %v", err)
	}
	dlOff, logOff := coherentLiveFeed(t, cOff, vectors)
	if !coherentLiveCloseTo(dlOff.Aggregate, wantMean, 1e-12) {
		t.Errorf("guard OFF aggregate = %v, want plain mean-of-Krum %v (bit-compat)", dlOff.Aggregate, wantMean)
	}
	if _, ok := coherentLiveGuardDecision(logOff); ok {
		t.Errorf("guard OFF: should not log a coherent_bias_decision line, but found one")
	}
}

// TestCollectorCoherentBiasGuardClearOutlierUsesMean proves that for a gross
// outlier (honest + one 1e6 coordinate, no Byzantine offset) the detector marks
// the cloud NOT coherent, so the guard keeps the configured mean (no override)
// and Multi-Krum still excludes the outlier: the aggregate equals the mean of the
// selected set and the log records coherent=false/override=false/reduction=mean.
func TestCollectorCoherentBiasGuardClearOutlierUsesMean(t *testing.T) {
	const honestN, f = 17, 1
	vectors := coherentLiveBatch(honestN, 0, 0, true) // honestN honest + 1 gross outlier
	n := len(vectors)
	keptVecs, err := coherentLiveKeptVectors(vectors, f, n-f-2)
	if err != nil {
		t.Fatalf("MultiKrumAggregate: %v", err)
	}
	wantMean, err := internal.PostKrumAggregate(keptVecs, internal.PostKrumMean, 0)
	if err != nil {
		t.Fatalf("PostKrumAggregate(mean): %v", err)
	}

	c, err := newGradientBatchCollectorWithCoherentBiasGuard(n, f, n-f-2, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), true, 10.0)
	if err != nil {
		t.Fatalf("constructor: %v", err)
	}
	dl, logOut := coherentLiveFeed(t, c, vectors)
	if !coherentLiveCloseTo(dl.Aggregate, wantMean, 1e-12) {
		t.Errorf("aggregate = %v, want mean-of-Krum-selected %v (gross outlier excluded by Multi-Krum, no robust override)", dl.Aggregate, wantMean)
	}
	d, ok := coherentLiveGuardDecision(logOut)
	if !ok {
		t.Fatal("no coherent_bias_decision line logged")
	}
	if coherent, _ := d["coherent"].(bool); coherent {
		t.Errorf("clear outlier: coherent = true, want false (gross outlier is not a coherent cloud)")
	}
	if reduction, _ := d["reduction"].(string); reduction != string(internal.PostKrumMean) {
		t.Errorf("clear outlier: reduction = %v, want mean (no override)", d["reduction"])
	}
	if override, _ := d["override"].(bool); override {
		t.Errorf("clear outlier: override = true, want false")
	}
}

// TestCollectorCoherentBiasGuardHonestCleanNoFalseQuarantine proves that an
// all-honest coherent cloud keeps the median path but does NOT quarantine honest
// nodes: the aggregate tracks the honest mean and the selected count matches
// Multi-Krum's m (the dropped entries are honest, distance-based).
func TestCollectorCoherentBiasGuardHonestCleanNoFalseQuarantine(t *testing.T) {
	const n = 20
	vectors := coherentLiveBatch(n, 0, 0, false) // all honest
	honestMean := coherentLiveHonestMean(vectors, n)

	c, err := newGradientBatchCollectorWithCoherentBiasGuard(n, 1, n-1-2, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), true, 10.0)
	if err != nil {
		t.Fatalf("constructor: %v", err)
	}
	dl, logOut := coherentLiveFeed(t, c, vectors)
	if !coherentLiveCloseTo(dl.Aggregate, honestMean, 0.02) {
		t.Errorf("all-honest aggregate = %v, want ~honest mean %v (median of honest ~ mean)", dl.Aggregate, honestMean)
	}
	// Multi-Krum with m=n-f-2 selects m of n; the dropped entries are honest
	// (distance-based), not Byzantine. The guard must not further quarantine
	// honest nodes: assert the count matches m and the log records the coherent
	// median override (not a Byzantine-driven quarantine).
	if len(dl.SelectedNodes) != n-3 {
		t.Errorf("all-honest: selected = %d, want %d (m=n-f-2)", len(dl.SelectedNodes), n-3)
	}
	d, ok := coherentLiveGuardDecision(logOut)
	if !ok {
		t.Fatal("no coherent_bias_decision line logged")
	}
	if coherent, _ := d["coherent"].(bool); !coherent {
		t.Errorf("all-honest: coherent = false, want true (homogeneous honest cloud)")
	}
	if reduction, _ := d["reduction"].(string); reduction != string(internal.PostKrumMedian) {
		t.Errorf("all-honest: reduction = %v, want median", d["reduction"])
	}
	if override, _ := d["override"].(bool); !override {
		t.Errorf("all-honest: override = %v, want true", d["override"])
	}
}

// TestCollectorCoherentBiasGuardInvalidThresholdFailsClosed proves the collector
// rejects an invalid robust-Z threshold when the guard is enabled (fail closed).
func TestCollectorCoherentBiasGuardInvalidThresholdFailsClosed(t *testing.T) {
	for _, bad := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := newGradientBatchCollectorWithCoherentBiasGuard(8, 1, 6, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), true, bad); err == nil {
			t.Errorf("guard ON with robustBiasMax=%v: expected an error (fail closed), got nil", bad)
		}
	}
	// Guard OFF with a garbage threshold is fine (the threshold is unused).
	if _, err := newGradientBatchCollectorWithCoherentBiasGuard(8, 1, 6, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), false, 0); err != nil {
		t.Errorf("guard OFF with robustBiasMax=0: expected nil (threshold unused), got %v", err)
	}
}

// TestCollectorCoherentBiasEffectivePostUnit directly exercises the reducer
// selection: coherent -> median (or trim if static is trim) with override;
// not-coherent or guard-off -> static with no override.
func TestCollectorCoherentBiasEffectivePostUnit(t *testing.T) {
	lowBias := coherentLiveBatch(16, 4, 0.05, false)
	clearOut := coherentLiveBatch(16, 1, 0, true)

	newC := func(guard bool, postAgg string, trim float64) *gradientBatchCollector {
		c, err := newGradientBatchCollectorWithCoherentBiasGuard(20, 4, 14, "multikrum", postAgg, trim, newReplayGuard(0), guard, 10.0)
		if err != nil {
			t.Fatalf("constructor: %v", err)
		}
		return c
	}

	// coherent + guard ON + static mean -> median override.
	post, trim, coherent, _, override, err := newC(true, string(internal.PostKrumMean), 0).coherentBiasEffectivePost(lowBias)
	if err != nil {
		t.Fatalf("effectivePost(lowBias): %v", err)
	}
	if !coherent || !override || post != string(internal.PostKrumMedian) || trim != 0 {
		t.Errorf("coherent+guard ON+mean: post=%s trim=%v coherent=%v override=%v, want median/0/true/true", post, trim, coherent, override)
	}

	// coherent + guard ON + static trim(0.1) -> trim override (keeps trim).
	post, trim, coherent, _, override, err = newC(true, string(internal.PostKrumTrim), 0.1).coherentBiasEffectivePost(lowBias)
	if err != nil {
		t.Fatalf("effectivePost(lowBias,trim): %v", err)
	}
	if !coherent || !override || post != string(internal.PostKrumTrim) || trim != 0.1 {
		t.Errorf("coherent+guard ON+trim: post=%s trim=%v coherent=%v override=%v, want trim/0.1/true/true", post, trim, coherent, override)
	}

	// not coherent + guard ON -> static mean, no override.
	post, trim, coherent, _, override, err = newC(true, string(internal.PostKrumMean), 0).coherentBiasEffectivePost(clearOut)
	if err != nil {
		t.Fatalf("effectivePost(clearOut): %v", err)
	}
	if coherent || override || post != string(internal.PostKrumMean) {
		t.Errorf("clear-out+guard ON+mean: post=%s coherent=%v override=%v, want mean/false/false", post, coherent, override)
	}

	// guard OFF -> static regardless of coherence.
	post, trim, coherent, _, override, err = newC(false, string(internal.PostKrumMean), 0).coherentBiasEffectivePost(lowBias)
	if err != nil {
		t.Fatalf("effectivePost(lowBias,guard off): %v", err)
	}
	if coherent || override || post != string(internal.PostKrumMean) {
		t.Errorf("guard OFF+lowBias: post=%s coherent=%v override=%v, want static mean/false/false", post, coherent, override)
	}
}
