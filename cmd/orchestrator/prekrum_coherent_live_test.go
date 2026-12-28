package main

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

// preKrumLiveBatch builds honestN honest gradients uniform in [0,2) (mean ~1,
// the AG-08 honest cloud) plus byzN Byzantine gradients in a tight cluster
// around (1+bias) with tiny per-coordinate jitter (the adaptive low-bias
// coherent minority). Byzantine are appended after the honest ones, so their
// node names are "n<honestN>".."n<honestN+byzN-1>". This mirrors the live
// AG-08 adaptive structure that the pre-Krum guard targets.
func preKrumLiveBatch(honestN, byzN int, bias float64) [][]float64 {
	rng := rand.New(rand.NewSource(20261228))
	const dim = 128
	vectors := make([][]float64, 0, honestN+byzN)
	for i := 0; i < honestN; i++ {
		v := make([]float64, dim)
		for j := range v {
			v[j] = rng.Float64() * 2.0
		}
		vectors = append(vectors, v)
	}
	center := 1.0 + bias
	for k := 0; k < byzN; k++ {
		v := make([]float64, dim)
		for j := range v {
			v[j] = center + (rng.Float64()-0.5)*0.02 // tight cluster: pairwise cosine ~0.9999
		}
		vectors = append(vectors, v)
	}
	return vectors
}

func preKrumTestCollector(size, f, m int, preKrumExclusion bool, cfg internal.PreKrumExclusionConfig) (*gradientBatchCollector, error) {
	return newGradientBatchCollectorWithPreKrumExclusion(size, f, m, "multikrum", string(internal.PostKrumMean), 0, newReplayGuard(0), preKrumExclusion, cfg)
}

// TestPreKrumLiveAdaptiveExcludesByzantineAndAggregatesHonest proves that with
// the guard ON, an adaptive low-bias coherent Byzantine pair (0.01/0.05) is
// excluded before the Multi-Krum m-draw: the Byzantine nodes land in
// filtered_nodes, the honest nodes are selected, and the aggregate equals the
// all-honest mean (bias ~0), with effective f/m disclosed (f'=0, m'=n').
func TestPreKrumLiveAdaptiveExcludesByzantineAndAggregatesHonest(t *testing.T) {
	for _, bias := range []float64{0.01, 0.05} {
		vectors := preKrumLiveBatch(6, 2, bias)
		byzNodes := []string{"n6", "n7"}
		honestMean := coherentLiveHonestMean(vectors, 6)
		c, err := preKrumTestCollector(8, 2, 6, true, internal.DefaultPreKrumExclusionConfig())
		if err != nil {
			t.Fatalf("bias %v: constructor: %v", bias, err)
		}
		dl, logOut := coherentLiveFeed(t, c, vectors)
		if dl.F != 2 || dl.M != 6 {
			t.Errorf("bias %v: configured f/m = %d/%d, want 2/6", bias, dl.F, dl.M)
		}
		// Byzantine excluded, honest kept.
		if len(dl.FilteredNodes) != 2 || dl.FilteredNodes[0] != "n6" || dl.FilteredNodes[1] != "n7" {
			t.Errorf("bias %v: filtered_nodes = %v, want [n6 n7]", bias, dl.FilteredNodes)
		}
		if len(dl.SelectedNodes) != 6 {
			t.Errorf("bias %v: selected_nodes = %v (len %d), want 6 honest", bias, dl.SelectedNodes, len(dl.SelectedNodes))
		}
		for _, n := range byzNodes {
			for _, s := range dl.SelectedNodes {
				if s == n {
					t.Errorf("bias %v: Byzantine %s still selected", bias, n)
				}
			}
		}
		// Aggregate == all-honest mean (honest-only, bias ~0).
		if !coherentLiveCloseTo(dl.Aggregate, honestMean, 1e-9) {
			t.Errorf("bias %v: aggregate != honest mean (pre-Krum exclusion failed to isolate honest-only)", bias)
		}
		// Decision record transparency: effective f/m and excluded labels.
		if dl.EffectiveF != 0 || dl.EffectiveM != 6 {
			t.Errorf("bias %v: effective f/m = %d/%d, want 0/6 (honest pool aggregated in full)", bias, dl.EffectiveF, dl.EffectiveM)
		}
		if len(dl.PreKrumExcluded) != 2 || dl.PreKrumExcluded[0] != "n6" || dl.PreKrumExcluded[1] != "n7" {
			t.Errorf("bias %v: pre_krum_excluded = %v, want [n6 n7]", bias, dl.PreKrumExcluded)
		}
		if dl.PreKrumExcludedCount != 2 {
			t.Errorf("bias %v: pre_krum_excluded_count = %d, want 2", bias, dl.PreKrumExcludedCount)
		}
		if dl.PreKrumReason != "excluded" {
			t.Errorf("bias %v: pre_krum_reason = %q, want excluded", bias, dl.PreKrumReason)
		}
		if !strings.Contains(logOut, "pre_krum_exclusion_decision") {
			t.Errorf("bias %v: expected a pre_krum_exclusion_decision log line", bias)
		}
	}
}

// TestPreKrumLiveOffIsOldBehaviorAndEmitsNoFields proves the guard OFF keeps
// the original Multi-Krum behavior (Byzantine selected, biased aggregate) and
// emits no pre-Krum fields or log lines (bit-identical to the pre-fork path).
func TestPreKrumLiveOffIsOldBehaviorAndEmitsNoFields(t *testing.T) {
	vectors := preKrumLiveBatch(6, 2, 0.05)
	honestMean := coherentLiveHonestMean(vectors, 6)
	c, err := preKrumTestCollector(8, 2, 6, false, internal.DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("constructor: %v", err)
	}
	dl, logOut := coherentLiveFeed(t, c, vectors)
	// Old behavior: Byzantine can be selected (Multi-Krum keeps a coherent
	// minority inside the honest cloud), and the aggregate is biased.
	selectedByz := false
	for _, n := range []string{"n6", "n7"} {
		for _, s := range dl.SelectedNodes {
			if s == n {
				selectedByz = true
			}
		}
	}
	if !selectedByz {
		t.Errorf("guard OFF: expected the old Multi-Krum behavior to be able to select Byzantine; got selected=%v", dl.SelectedNodes)
	}
	if coherentLiveCloseTo(dl.Aggregate, honestMean, 1e-9) {
		t.Errorf("guard OFF: aggregate unexpectedly equals honest mean (should include Byzantine)")
	}
	// No pre-Krum fields / log lines when off (bit-identical to pre-fork).
	if dl.PreKrumReason != "" || dl.EffectiveF != 0 || dl.PreKrumExcludedCount != 0 {
		t.Errorf("guard OFF: unexpected pre-Krum decision fields: reason=%q effF=%d count=%d", dl.PreKrumReason, dl.EffectiveF, dl.PreKrumExcludedCount)
	}
	if strings.Contains(logOut, "pre_krum_exclusion_decision") {
		t.Errorf("guard OFF: unexpected pre_krum_exclusion_decision log line")
	}
}

// TestPreKrumLiveCleanNoExclusionBitCompat proves that on a clean (all-honest)
// batch the guard ON excludes nothing and produces the same selected/filtered/
// aggregate as the guard OFF (no false positive; bit-compatible when no cluster
// is excluded).
func TestPreKrumLiveCleanNoExclusionBitCompat(t *testing.T) {
	vectors := preKrumLiveBatch(8, 0, 0) // all honest, no Byzantine
	on, err := preKrumTestCollector(8, 2, 6, true, internal.DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("ON constructor: %v", err)
	}
	off, err := preKrumTestCollector(8, 2, 6, false, internal.DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("OFF constructor: %v", err)
	}
	dlOn, _ := coherentLiveFeed(t, on, vectors)
	dlOff, _ := coherentLiveFeed(t, off, vectors)
	if dlOn.PreKrumReason != "no_coherent_cluster" {
		t.Errorf("clean ON: pre_krum_reason = %q, want no_coherent_cluster", dlOn.PreKrumReason)
	}
	if dlOn.PreKrumExcludedCount != 0 || dlOn.EffectiveF != 0 {
		t.Errorf("clean ON: unexpected exclusion (count=%d effF=%d)", dlOn.PreKrumExcludedCount, dlOn.EffectiveF)
	}
	// Bit-compatible with OFF when no cluster is excluded.
	if strings.Join(dlOn.SelectedNodes, ",") != strings.Join(dlOff.SelectedNodes, ",") {
		t.Errorf("clean ON selected = %v, OFF = %v (should match when no exclusion)", dlOn.SelectedNodes, dlOff.SelectedNodes)
	}
	if strings.Join(dlOn.FilteredNodes, ",") != strings.Join(dlOff.FilteredNodes, ",") {
		t.Errorf("clean ON filtered = %v, OFF = %v (should match when no exclusion)", dlOn.FilteredNodes, dlOff.FilteredNodes)
	}
	if !coherentLiveCloseTo(dlOn.Aggregate, dlOff.Aggregate, 1e-12) {
		t.Errorf("clean ON aggregate != OFF aggregate (should match when no exclusion)")
	}
}

// TestPreKrumLiveConstructorFailClosed proves the guard fails closed on invalid
// configuration or a non-multikrum aggregator when enabled.
func TestPreKrumLiveConstructorFailClosed(t *testing.T) {
	if _, err := preKrumTestCollector(8, 2, 6, true, internal.PreKrumExclusionConfig{Tau: 0, MaxExcludeFraction: 0.4}); err == nil {
		t.Error("enabled with tau=0: expected fail-closed constructor error")
	}
	if _, err := preKrumTestCollector(8, 2, 6, true, internal.PreKrumExclusionConfig{Tau: 1.5, MaxExcludeFraction: 0.4}); err == nil {
		t.Error("enabled with tau=1.5: expected fail-closed constructor error")
	}
	if _, err := preKrumTestCollector(8, 2, 6, true, internal.PreKrumExclusionConfig{Tau: 0.95, MaxExcludeFraction: 1.0}); err == nil {
		t.Error("enabled with maxExcludeFraction=1.0: expected fail-closed constructor error")
	}
	// Aggregator must be multikrum when enabled; the test helper hardcodes
	// multikrum, so exercise the full constructor with robust directly.
	if _, err := newGradientBatchCollectorWithPreKrumExclusionAndCoherentBiasAndReputationAndGuard(8, 2, 6, "robust", string(internal.PostKrumMean), 0, nil, newReplayGuard(0), false, 10, true, internal.DefaultPreKrumExclusionConfig()); err == nil {
		t.Error("enabled with robust aggregator: expected fail-closed constructor error")
	}
	// Valid default: no error.
	if _, err := preKrumTestCollector(8, 2, 6, true, internal.DefaultPreKrumExclusionConfig()); err != nil {
		t.Errorf("valid default config: unexpected constructor error: %v", err)
	}
}

// TestPreKrumLiveLargeCoherentGroupNotExcluded documents the cap safety: two
// far-apart tight honest groups (5 and 3 nodes) are each internally coherent,
// but the larger group (5) exceeds the 40% exclusion cap, so the guard excludes
// nothing rather than dropping a coherent majority. This is the false-positive
// boundary: an honest cloud that is mutually >Tau coherent AND forms the
// largest clique AND is under the cap would be the residual risk (default-off,
// calibrated on the AG-08 honest cloud whose pairwise cosine tops ~0.83).
func TestPreKrumLiveHonestNonUniformNotExcluded(t *testing.T) {
	// Honest: two tight groups far apart (non-IID) plus scattered — the groups
	// are internally coherent but each group is < cap and not a Byzantine-style
	// consensus at the global center; the guard should not drop the honest bulk.
	rng := rand.New(rand.NewSource(4242))
	const dim = 64
	mk := func(center []float64, jitter float64) []float64 {
		v := make([]float64, dim)
		for j := range v {
			v[j] = center[j] + (rng.Float64()-0.5)*jitter
		}
		return v
	}
	centerA := make([]float64, dim)
	centerB := make([]float64, dim)
	for j := range centerA {
		centerA[j] = rng.Float64() * 2.0
		centerB[j] = rng.Float64() * 2.0
	}
	vectors := make([][]float64, 0, 8)
	for i := 0; i < 5; i++ { // group A tight
		vectors = append(vectors, mk(centerA, 0.01))
	}
	for i := 0; i < 3; i++ { // group B tight
		vectors = append(vectors, mk(centerB, 0.01))
	}
	// Guard should exclude the larger tight group (size 5) only if <= cap and
	// leaves >=3; cap=0.4*8=3.2, so size 5 > cap -> unsafe -> no exclusion.
	c, err := preKrumTestCollector(8, 2, 6, true, internal.DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("constructor: %v", err)
	}
	dl, _ := coherentLiveFeed(t, c, vectors)
	// The large coherent group exceeds the cap -> no exclusion (unsafe), so the
	// aggregation keeps the full Multi-Krum selection and does not drop the bulk.
	if dl.PreKrumExcludedCount != 0 {
		t.Errorf("large coherent group over cap should not be excluded, got count=%d", dl.PreKrumExcludedCount)
	}
}
