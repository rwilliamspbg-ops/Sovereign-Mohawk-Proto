package hbft_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const (
	adaptiveF = 2
	adaptiveM = 6
)

// adaptiveHonest builds a deterministic honest cluster around 0.5 with a tiny
// spread, so the colluding variants can move the Byzantine cluster relative to
// the honest centroid without changing the honest inputs.
func adaptiveHonest(n, dim int) [][]float64 {
	g := make([][]float64, n)
	for i := range g {
		g[i] = make([]float64, dim)
		for d := range g[i] {
			g[i][d] = 0.5 + float64(((i*3+d*7)%5)-2)*0.01
		}
	}
	return g
}

func adaptiveMean(gradients [][]float64) []float64 {
	dim := len(gradients[0])
	mean := make([]float64, dim)
	for _, g := range gradients {
		for d := 0; d < dim; d++ {
			mean[d] += g[d]
		}
	}
	for d := range mean {
		mean[d] /= float64(len(gradients))
	}
	return mean
}

type adaptiveResult struct {
	selectedByz int
	aggregate   []float64
	selected    []int
}

func adaptiveRunOnce(adv hbft.AdversaryStrategy, honest [][]float64, seed uint64) adaptiveResult {
	byz := adv.Craft(rand.New(rand.NewPCG(seed, 0)), len(honest[0]), honest, 2)
	updates := append(append([][]float64(nil), honest...), byz...)
	mean, selected, _, err := internal.MultiKrumAggregate(updates, adaptiveF, adaptiveM)
	if err != nil {
		panic(err)
	}
	byzSelected := 0
	for _, idx := range selected {
		if idx >= len(honest) {
			byzSelected++
		}
	}
	return adaptiveResult{selectedByz: byzSelected, aggregate: mean, selected: selected}
}

// TestMultiKrumAdaptiveColludingBoundary pins the adaptive/colluding boundary
// that the live multihost runner exercises: a small coherent bias is close
// enough to the honest cluster that Multi-Krum can select Byzantine gradients,
// while a large bias is separated and filtered. The test uses the same
// adversary implementations as the hbft simulator but calls the production
// aggregation directly, so the assertion is about the selected set and the
// aggregate vector rather than simulator bookkeeping.
func TestMultiKrumAdaptiveColludingBoundary(t *testing.T) {
	honest := adaptiveHonest(6, 8)

	cases := []struct {
		name  string
		adv   func() hbft.AdversaryStrategy
		large bool
		small bool
	}{
		{"collusion-zero", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 0} }, false, true},
		{"collusion-small", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 0.01} }, false, true},
		{"collusion-mid", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 0.5} }, false, false},
		{"collusion-large", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 2.0} }, true, false},
		{"krum-targeting-large", func() hbft.AdversaryStrategy { return hbft.KrumTargetingAdversary{Bias: 2.0} }, true, false},
		{"equivocation-large", func() hbft.AdversaryStrategy { return hbft.EquivocationAdversary{Bias: 1.0} }, true, false},
		{"zero-slack-large", func() hbft.AdversaryStrategy { return hbft.ZeroSlackAdversary{Bias: 2.0} }, true, false},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			counts := make([]int, 0, 32)
			totalSelected := 0
			for seed := uint64(0); seed < 32; seed++ {
				r := adaptiveRunOnce(tc.adv(), honest, seed)
				counts = append(counts, r.selectedByz)
				totalSelected += r.selectedByz
				if r.selectedByz == 0 {
					want := adaptiveMean(honest)
					for d := range want {
						if math.Abs(r.aggregate[d]-want[d]) > 1e-12 {
							t.Errorf("seed %d: aggregate[%d] = %v, want honest mean %v when no Byzantine were selected",
								seed, d, r.aggregate[d], want[d])
						}
					}
				}
			}
			if tc.large && totalSelected != 0 {
				t.Errorf("large-bias Byzantine selected in %d/%d rounds (per-seed counts %v); expected zero", totalSelected, len(counts), counts)
			}
			if tc.small && totalSelected == 0 {
				t.Errorf("small-bias Byzantine were never selected (per-seed counts %v); the indistinguishability limitation is not reproduced", counts)
			}
			t.Logf("selected Byzantine total %d/%d rounds, per-seed counts %v", totalSelected, len(counts), counts)
		})
	}

	// Sweep the coherent-bias axis so the transition is visible, not just
	// asserted at two endpoints. The endpoints are deterministic assertions;
	// the intermediate rows are logged as the measured boundary.
	t.Run("collusion-bias-sweep", func(t *testing.T) {
		for _, bias := range []float64{0, 0.01, 0.05, 0.1, 0.2, 0.3, 0.4, 0.5, 1.0, 2.0} {
			total := 0
			for seed := uint64(0); seed < 32; seed++ {
				r := adaptiveRunOnce(hbft.CollusionAdversary{Bias: bias}, honest, seed)
				total += r.selectedByz
			}
			t.Logf("bias %.2f: Byzantine selected %d/%d selections", bias, total, 32*6)
			if bias <= 0.01 && total == 0 {
				t.Errorf("bias %.2f: Byzantine were never selected; the indistinguishability limitation is not reproduced", bias)
			}
			if bias >= 0.5 && total != 0 {
				t.Errorf("bias %.2f: Byzantine were selected (%d/%d selections); expected separation at this bias", bias, total, 32*6)
			}
		}
	})
}

// TestMultiKrumAdaptiveAggregateIdenticalAndTies covers identical honest
// gradients and tied honest clusters. The aggregate must still equal the
// intended mean; whether Multi-Krum can label the Byzantine gradients is a
// separate property, and identical gradients are indistinguishable by design.
func TestMultiKrumAdaptiveAggregateIdenticalAndTies(t *testing.T) {
	t.Run("identical_honest_and_byzantine", func(t *testing.T) {
		honest := make([][]float64, 6)
		for i := range honest {
			honest[i] = []float64{1, 2, 3}
		}
		byz := [][]float64{{1, 2, 3}, {1, 2, 3}}
		updates := append(append([][]float64(nil), honest...), byz...)
		mean, selected, _, err := internal.MultiKrumAggregate(updates, 2, 6)
		if err != nil {
			t.Fatalf("MultiKrumAggregate: %v", err)
		}
		if len(mean) != 3 || mean[0] != 1 || mean[1] != 2 || mean[2] != 3 {
			t.Errorf("aggregate = %v, want [1 2 3] (identical gradients)", mean)
		}
		if len(selected) != 6 {
			t.Errorf("len(selected) = %d, want 6", len(selected))
		}
		// The selection may include Byzantine indices when every gradient is
		// identical; the aggregate remains correct. Record the ambiguity.
		byzSelected := 0
		for _, idx := range selected {
			if idx >= len(honest) {
				byzSelected++
			}
		}
		t.Logf("identical gradients: aggregate is correct; Byzantine selected in %d/%d selections (indistinguishable)", byzSelected, len(selected))
	})

	t.Run("honest_ties_far_byzantine", func(t *testing.T) {
		honest := [][]float64{{0}, {0}, {1}, {1}, {2}, {2}}
		byz := [][]float64{{100}, {100}}
		updates := append(append([][]float64(nil), honest...), byz...)
		mean, selected, _, err := internal.MultiKrumAggregate(updates, 2, 6)
		if err != nil {
			t.Fatalf("MultiKrumAggregate: %v", err)
		}
		byzSelected := 0
		for _, idx := range selected {
			if idx >= len(honest) {
				byzSelected++
			}
		}
		if byzSelected != 0 {
			t.Errorf("Byzantine selected despite a large separation; selected=%v", selected)
		}
		want := 1.0 // mean of {0,0,1,1,2,2}
		if math.Abs(mean[0]-want) > 1e-12 {
			t.Errorf("aggregate = %v, want [%v] (mean of tied honest gradients)", mean, want)
		}
	})
}
