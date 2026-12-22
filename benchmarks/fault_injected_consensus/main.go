// Command fault_injected_consensus empirically injects Byzantine faults (via the
// real internal/hbft simulator + AdversaryStrategy + internal.MultiKrumSelect) and
// measures SAFETY (RootSafe / safe-leaf-weight per round) as a function of the
// Byzantine rate and adversary strategy. It sweeps the rate across the Theorem-1
// 4/9 bound and beyond, using the COLLUSION adversary (the interesting case:
// colluding nodes biased toward a shifted target look like a cluster to Krum)
// and the OUTLIER adversary (trivial baseline). Outputs JSON to stdout.
//
// Honesty: this is a SIMULATION of the real hbft simulator + MultiKrumSelect
// (single process), not a wire deployment; "safety" is the simulator's RootSafe /
// credited-safe-leaf-weight bookkeeping (which the repo documents has a
// hierarchical-composition caveat), not an independently proven agreement proof.
package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const rounds = 40

type rateResult struct {
	Adversary      string  `json:"adversary"`
	ByzantineRate  float64 `json:"byzantine_rate"`
	Rounds         int     `json:"rounds"`
	SafeRounds     int     `json:"safe_rounds"`     // RootSafe
	UnsafeRounds   int     `json:"unsafe_rounds"`
	RootSafeRate   float64 `json:"root_safe_rate"`
	MinSafeLeafWgt int     `json:"min_safe_leaf_weight"`
	// Bound49 = the 4/9 Theorem-1 per-committee bound in nodes (for reference)
	Bound49 int `json:"theorem1_bound_f"`
}

func runRate(adversary hbft.AdversaryStrategy, name string, rate float64, seed uint64) rateResult {
	cfg := hbft.SimulatorConfig{
		Topology: hbft.TopologyConfig{
			Tiers:               3,
			CommitteesPerTier:   4,
			NodesPerCommittee:   51, // f = MaximumByzantineNodes(51) = 22 (~4/9), 2f+2=46 < 51
		},
		ByzantineRate: rate,
		Adversary:     adversary,
		Dimension:     8,
		Seed:          seed,
	}
	sim, err := hbft.NewSimulator(cfg)
	if err != nil {
		// topology/bound rejects this rate config; report as not run
		return rateResult{Adversary: name, ByzantineRate: rate, Rounds: 0,
			Bound49: 22}
	}
	safe, unsafe, minW := 0, 0, int(1)<<30
	for r := 0; r < rounds; r++ {
		rr, err := sim.RunRound()
		if err != nil {
			break
		}
		if rr.RootSafe {
			safe++
		} else {
			unsafe++
		}
		// track min safe leaf weight across tiers
		for _, t := range rr.Tiers {
			if t.SafeLeafWeight < minW {
				minW = t.SafeLeafWeight
			}
		}
	}
	total := safe + unsafe
	rate_ := 0.0
	if total > 0 {
		rate_ = float64(safe) / float64(total)
	}
	if minW > 1<<29 {
		minW = 0
	}
	return rateResult{Adversary: name, ByzantineRate: rate, Rounds: total,
		SafeRounds: safe, UnsafeRounds: unsafe, RootSafeRate: rate_,
		MinSafeLeafWgt: minW, Bound49: 22}
}

func main() {
	// rates: sweep across the 4/9 (~0.444) bound and slightly beyond
	rates := []float64{0, 0.1, 0.2, 0.3, 0.4, 4.0 / 9.0, 0.45, 0.5}
	out := []rateResult{}
	seed := uint64(7)
	for _, rate := range rates {
		out = append(out, runRate(hbft.CollusionAdversary{Bias: 2.0}, "collusion_bias2", rate, seed))
		out = append(out, runRate(hbft.OutlierAdversary{Magnitude: 100}, "outlier_mag100", rate, seed+1))
	}
	// empirical safety threshold: max rate with root_safe_rate == 1.0 (all safe)
	threshold := 0.0
	for _, r := range out {
		if r.RootSafeRate >= 1.0 {
			threshold = r.ByzantineRate
		} else {
			break
		}
	}
	res := map[string]any{
		"rounds_per_config": rounds,
		"topology":          map[string]any{"tiers": 3, "committees_per_tier": 4,
			"nodes_per_committee": 51, "dimension": 8,
			"note": "per-committee f = MaximumByzantineNodes(51) = 22 (~4/9)"},
		"results":             out,
		"empirical_safe_threshold_rate": threshold,
		"note": "safety = hbft RoundResult.RootSafe (credited safe-leaf-weight bookkeeping, which has a documented hierarchical-composition caveat); simulation of the real hbft simulator + MultiKrumSelect, not a wire deployment. The COLLUSION adversary is the interesting attack (looks like a cluster to Krum); outlier is a strawman baseline.",
	}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
	_ = rand.New
}