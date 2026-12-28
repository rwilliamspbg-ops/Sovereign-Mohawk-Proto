package internal

import (
	"math"
	"math/rand"
	"reflect"
	"testing"
)

// preKrumHonestBatch builds honestN honest gradients uniform in [0,2) (mean ~1,
// matching the AG-08 honest cloud) plus byzN Byzantine gradients in a tight
// cluster around (1+bias) with tiny per-node jitter (the adaptive/colluding
// coherent minority). Byzantine vectors are appended after the honest ones, so
// their indices are honestN..honestN+byzN-1.
func preKrumHonestBatch(honestN, byzN int, bias float64, tight bool) [][]float64 {
	rng := rand.New(rand.NewSource(12345))
	vectors := make([][]float64, 0, honestN+byzN)
	for i := 0; i < honestN; i++ {
		v := make([]float64, 128)
		for j := range v {
			v[j] = rng.Float64() * 2.0 // uniform [0,2)
		}
		vectors = append(vectors, v)
	}
	center := 1.0 + bias
	for k := 0; k < byzN; k++ {
		v := make([]float64, 128)
		for j := range v {
			if tight {
				v[j] = center + (rng.Float64()-0.5)*0.02 // tiny jitter: coherent cluster
			} else {
				v[j] = center // identical
			}
		}
		vectors = append(vectors, v)
	}
	return vectors
}

func TestPreKrumExcludesAdaptiveLowBiasPair(t *testing.T) {
	for _, bias := range []float64{0.01, 0.05} {
		vectors := preKrumHonestBatch(6, 2, bias, true)
		cfg := DefaultPreKrumExclusionConfig()
		res, err := ExcludeCoherentCluster(vectors, cfg)
		if err != nil {
			t.Fatalf("bias %v: unexpected error: %v", bias, err)
		}
		if res.Reason != PreKrumReasonExcluded {
			t.Fatalf("bias %v: reason = %q, want %q", bias, res.Reason, PreKrumReasonExcluded)
		}
		// The Byzantine pair (indices 6,7) must be excluded; honest 0-5 kept.
		if len(res.Excluded) != 2 || res.Excluded[0] != 6 || res.Excluded[1] != 7 {
			t.Errorf("bias %v: excluded = %v, want [6 7]", bias, res.Excluded)
		}
		for i := 0; i < 6; i++ {
			if !res.Keep[i] {
				t.Errorf("bias %v: honest node %d wrongly excluded", bias, i)
			}
		}
		if res.Keep[6] || res.Keep[7] {
			t.Errorf("bias %v: Byzantine node still kept", bias)
		}
	}
}

func TestPreKrumExcludesColludingIdentical(t *testing.T) {
	vectors := preKrumHonestBatch(6, 2, 0.0, false) // identical Byzantine at center 1.0
	res, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Reason != PreKrumReasonExcluded {
		t.Fatalf("reason = %q, want excluded", res.Reason)
	}
	if len(res.Excluded) != 2 || res.Excluded[0] != 6 || res.Excluded[1] != 7 {
		t.Errorf("excluded = %v, want [6 7]", res.Excluded)
	}
}

func TestPreKrumCleanNoFalseExclusion(t *testing.T) {
	vectors := preKrumHonestBatch(8, 0, 0, false) // all honest, no Byzantine
	res, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Reason != PreKrumReasonNoCoherentCluster {
		t.Errorf("reason = %q, want no_coherent_cluster", res.Reason)
	}
	for i := range res.Keep {
		if !res.Keep[i] {
			t.Errorf("honest node %d wrongly excluded", i)
		}
	}
	if len(res.Excluded) != 0 {
		t.Errorf("excluded = %v, want empty", res.Excluded)
	}
}

func TestPreKrumLargeCoherentSetNotExcluded(t *testing.T) {
	// 6 mutually near-identical (a large coherent set, > 40% of 8) plus 2
	// different: the largest clique exceeds the cap, so nothing is excluded
	// (ambiguous large set is left alone rather than dropping a majority).
	rng := rand.New(rand.NewSource(999))
	vectors := make([][]float64, 0, 8)
	center := make([]float64, 128)
	for j := range center {
		center[j] = rng.Float64() * 2.0
	}
	for i := 0; i < 6; i++ {
		v := make([]float64, 128)
		for j := range v {
			v[j] = center[j] + (rng.Float64()-0.5)*0.001 // nearly identical -> clique
		}
		vectors = append(vectors, v)
	}
	for k := 0; k < 2; k++ {
		v := make([]float64, 128)
		for j := range v {
			v[j] = rng.Float64() * 2.0
		}
		vectors = append(vectors, v)
	}
	res, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Reason != PreKrumReasonUnsafe {
		t.Errorf("reason = %q, want unsafe (large coherent set over cap)", res.Reason)
	}
	for i := range res.Keep {
		if !res.Keep[i] {
			t.Errorf("node %d wrongly excluded from a large coherent set", i)
		}
	}
}

func TestPreKrumUnsafeLeavesFewThanThree(t *testing.T) {
	// n=4 with a coherent pair: excluding it leaves 2 (<3) -> unsafe, no exclusion.
	rng := rand.New(rand.NewSource(7))
	vectors := make([][]float64, 0, 4)
	center := make([]float64, 32)
	for j := range center {
		center[j] = rng.Float64() * 2.0
	}
	for i := 0; i < 2; i++ {
		v := make([]float64, 32)
		for j := range v {
			v[j] = center[j] + (rng.Float64()-0.5)*0.001
		}
		vectors = append(vectors, v)
	}
	for k := 0; k < 2; k++ {
		v := make([]float64, 32)
		for j := range v {
			v[j] = rng.Float64() * 2.0
		}
		vectors = append(vectors, v)
	}
	res, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Reason != PreKrumReasonUnsafe {
		t.Errorf("reason = %q, want unsafe (would leave <3)", res.Reason)
	}
	for i := range res.Keep {
		if !res.Keep[i] {
			t.Errorf("node %d wrongly excluded", i)
		}
	}
}

func TestPreKrumInvalidConfigFailsClosed(t *testing.T) {
	vectors := preKrumHonestBatch(6, 2, 0.01, true)
	bad := []PreKrumExclusionConfig{
		{Tau: 0, MaxExcludeFraction: 0.4},
		{Tau: 1.5, MaxExcludeFraction: 0.4},
		{Tau: math.NaN(), MaxExcludeFraction: 0.4},
		{Tau: 0.95, MaxExcludeFraction: 0},
		{Tau: 0.95, MaxExcludeFraction: 1.0},
		{Tau: 0.95, MaxExcludeFraction: math.Inf(1)},
	}
	for _, cfg := range bad {
		if _, err := ExcludeCoherentCluster(vectors, cfg); err == nil {
			t.Errorf("cfg %+v: expected error (fail closed), got nil", cfg)
		}
	}
	// Valid default config must not error.
	if _, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig()); err != nil {
		t.Errorf("default config: unexpected error: %v", err)
	}
}

func TestPreKrumMalformedInput(t *testing.T) {
	if _, err := ExcludeCoherentCluster(nil, DefaultPreKrumExclusionConfig()); err == nil {
		t.Error("empty batch: expected error")
	}
	ragged := [][]float64{{1, 2, 3}, {1, 2}}
	if _, err := ExcludeCoherentCluster(ragged, DefaultPreKrumExclusionConfig()); err == nil {
		t.Error("ragged dims: expected error")
	}
	zeroDim := [][]float64{{}, {}}
	if _, err := ExcludeCoherentCluster(zeroDim, DefaultPreKrumExclusionConfig()); err == nil {
		t.Error("zero-dim: expected error")
	}
}

func TestPreKrumDeterministic(t *testing.T) {
	vectors := preKrumHonestBatch(6, 2, 0.05, true)
	a, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	b, err := ExcludeCoherentCluster(vectors, DefaultPreKrumExclusionConfig())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("non-deterministic: %+v vs %+v", a, b)
	}
}
