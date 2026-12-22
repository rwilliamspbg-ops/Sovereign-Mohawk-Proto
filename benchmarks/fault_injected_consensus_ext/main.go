// Command fault_injected_consensus_ext extends the fault-injected consensus runner
// with multi-seed safety-vs-rate curves (95% CI), multiple topologies (nodes-per-
// committee / tiers), multiple adversary strategies (Collusion with several biases,
// Outlier magnitudes), and more rounds. Reports the empirical all-safe threshold and
// break point per (topology, adversary) with CIs.
//
// Uses the real internal/hbft simulator + AdversaryStrategy + internal.MultiKrumSelect.
// Honesty: simulation (single process), not wire; "safety" is the credited
// safe-leaf-weight bookkeeping (documented hierarchical-composition caveat).
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const (
	seeds   = 3
	roundsN = 40
	dim     = 8
)

type topo struct {
	name                string
	tiers, committees, npc int
}

type adv struct {
	name string
	make func() hbft.AdversaryStrategy
}

type key struct{ topology, adversary string }

type cell struct {
	Topology      string    `json:"topology"`
	Adversary     string    `json:"adversary"`
	Rate          float64   `json:"byzantine_rate"`
	SeedSafeRates []float64 `json:"seed_safe_rates"`
	MeanSafeRate  float64   `json:"mean_safe_rate"`
	CI95          [2]float64 `json:"mean_safe_rate_ci95"`
	MinSafeLeaf   int       `json:"min_safe_leaf_weight"`
}

type thresh struct {
	Topology      string  `json:"topology"`
	Adversary     string  `json:"adversary"`
	AllSafeRate   float64 `json:"empirical_all_safe_rate"`
	BreakRate     float64 `json:"empirical_break_rate"`
}

var tCrit = map[int]float64{1: 12.706, 2: 4.303, 3: 3.182, 4: 2.776}

func tc(df int) float64 { if v, ok := tCrit[df]; ok { return v }; return 1.96 }
func mean(v []float64) float64 { s := 0.0; for _, x := range v { s += x }; return s / float64(len(v)) }
func std(v []float64) float64 {
	if len(v) < 2 { return 0 }
	m := mean(v); s := 0.0
	for _, x := range v { s += (x - m) * (x - m) }
	return math.Sqrt(s / float64(len(v)-1))
}
func ci95(v []float64) [2]float64 {
	m := mean(v)
	if len(v) < 2 { return [2]float64{m, m} }
	h := tc(len(v)-1) * std(v) / math.Sqrt(float64(len(v)))
	return [2]float64{m - h, m + h}
}

func runCell(t topo, a adv, rate float64, seed uint64) (float64, int) {
	sim, err := hbft.NewSimulator(hbft.SimulatorConfig{
		Topology: hbft.TopologyConfig{Tiers: t.tiers, CommitteesPerTier: t.committees, NodesPerCommittee: t.npc},
		ByzantineRate: rate, Adversary: a.make(), Dimension: dim, Seed: seed,
	})
	if err != nil { return 0, 0 }
	safe, total, minW := 0, 0, int(1)<<30
	for r := 0; r < roundsN; r++ {
		rr, err := sim.RunRound()
		if err != nil { break }
		total++
		if rr.RootSafe { safe++ }
		for _, tr := range rr.Tiers { if tr.SafeLeafWeight < minW { minW = tr.SafeLeafWeight } }
	}
	if total == 0 { return 0, 0 }
	if minW > 1<<29 { minW = 0 }
	return float64(safe) / float64(total), minW
}

func main() {
	topos := []topo{
		{"t3c4n51", 3, 4, 51},
		{"t2c6n31", 2, 6, 31},
		{"t4c3n101", 4, 3, 101},
	}
	advs := []adv{
		{"collusion_b1", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 1} }},
		{"collusion_b2", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 2} }},
		{"collusion_b5", func() hbft.AdversaryStrategy { return hbft.CollusionAdversary{Bias: 5} }},
		{"outlier_m100", func() hbft.AdversaryStrategy { return hbft.OutlierAdversary{Magnitude: 100} }},
	}
	rates := []float64{0, 0.1, 0.2, 0.3, 0.4, 4.0 / 9.0, 0.45, 0.5}

	cells := []cell{}
	for _, t := range topos {
		for _, a := range advs {
			for _, rate := range rates {
				fr := make([]float64, 0, seeds)
				minLeaf := int(1) << 30
				for s := 0; s < seeds; s++ {
					sf, ml := runCell(t, a, rate, uint64(1000+int(rate*1000)+s*7+t.npc))
					fr = append(fr, sf)
					if ml < minLeaf { minLeaf = ml }
				}
				cells = append(cells, cell{
					Topology: t.name, Adversary: a.name, Rate: rate,
					SeedSafeRates: fr, MeanSafeRate: mean(fr), CI95: ci95(fr),
					MinSafeLeaf: minLeaf,
				})
			}
		}
	}

	groups := map[key][]cell{}
	for _, c := range cells { groups[key{c.Topology, c.Adversary}] = append(groups[key{c.Topology, c.Adversary}], c) }
	thrs := []thresh{}
	for k, cs := range groups {
		allSafe, breakR := 0.0, 0.0
		for _, c := range cs {
			if c.MeanSafeRate >= 0.99 { allSafe = c.Rate } else if breakR == 0 && c.MeanSafeRate < 0.5 { breakR = c.Rate }
		}
		thrs = append(thrs, thresh{Topology: k.topology, Adversary: k.adversary, AllSafeRate: allSafe, BreakRate: breakR})
	}

	res := map[string]any{
		"seeds_per_cell": seeds, "rounds_per_cell": roundsN, "dimension": dim,
		"cells": cells, "empirical_thresholds": thrs,
		"note": "multi-seed (3) safety-vs-rate with 95% CI across 3 topologies x 4 adversaries; simulation of the real hbft simulator + MultiKrumSelect, not wire; safety is the credited safe-leaf-weight bookkeeping (documented hierarchical-composition caveat).",
	}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
	_ = rand.New
}