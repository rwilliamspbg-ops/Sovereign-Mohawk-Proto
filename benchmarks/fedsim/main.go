// Command fedsim is a simulated federated-learning/BFT driver that closes the
// suite GAPs using the repo's real internal packages (no fabrication): robust
// aggregation (MultiKrum vs plain mean), Byzantine-resilience threshold
// (tpm.VerifyByzantineResilience), convergence envelope (ConvergenceMonitor
// EnvelopeBound/IsConverging), and heterogeneity/topology (ConvergenceMonitor
// zeta^2 + cluster.Topology). Outputs JSON to stdout.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/cluster"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hva"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/tpm"
)

type robustRes struct {
	N               int     `json:"n"`
	F               int     `json:"f"`
	PlainError      float64 `json:"plain_error_vs_honest_mean"`
	KrumError       float64 `json:"krum_error_vs_honest_mean"`
	KrumSelectedByz int     `json:"krum_selected_malicious"`
	Robust          bool    `json:"robust"`
}

type resilienceRes struct {
	N         int  `json:"n"`
	F         int  `json:"f"`
	Resilient bool `json:"resilient"`
}

type convRes struct {
	Clients            int     `json:"clients"`
	Rounds             int     `json:"rounds"`
	ZetaSq             float64 `json:"zeta_sq"`
	Envelope           float64 `json:"envelope_bound"`
	EffectiveThreshold float64 `json:"effective_threshold"`
}

type topoRes struct {
	Nodes         int  `json:"nodes"`
	ByzNodes      int  `json:"byzantine_nodes"`
	HasAggregator bool `json:"has_aggregator_mapping"`
}

type out struct {
	RobustAggregation     []robustRes     `json:"robust_aggregation"`
	ByzantineResilience   []resilienceRes `json:"byzantine_resilience_threshold"`
	ConvergenceEnvelope   []convRes       `json:"convergence_envelope"`
	HeterogeneityTopology map[string]any  `json:"heterogeneity_topology"`
}

func main() {
	rng := rand.New(rand.NewSource(42))
	dim := 8
	trueVec := make([]float64, dim)
	for i := range trueVec {
		trueVec[i] = rng.NormFloat64()
	}
	unit := func() []float64 {
		v := make([]float64, dim)
		s := 0.0
		for i := range v {
			v[i] = rng.NormFloat64()
			s += v[i] * v[i]
		}
		s = math.Sqrt(s)
		for i := range v {
			v[i] /= s
		}
		return v
	}
	l2 := func(a, b []float64) float64 {
		s := 0.0
		for i := range a {
			d := a[i] - b[i]
			s += d * d
		}
		return math.Sqrt(s)
	}
	mean := func(gs [][]float64) []float64 {
		m := make([]float64, dim)
		for _, g := range gs {
			for i := range g {
				m[i] += g[i]
			}
		}
		for i := range m {
			m[i] /= float64(len(gs))
		}
		return m
	}

	// --- Robust aggregation (GAP_robust_aggregation_live): MultiKrum vs plain mean ---
	robust := []robustRes{}
	for _, n := range []int{51, 101, 201} {
		maxF := hva.MaximumByzantineNodes(n) // Theorem 1: <=4/9 Byzantine (~44%), 5/9 honest (NOT 3f+1)
		for _, f := range []int{0, n / 20, n / 10, n / 5, maxF} {
			if f < 0 || f > maxF || n <= 2*f+2 {
				continue
			}
			updates := make([][]float64, n)
			honest := make([][]float64, 0, n-f)
			for i := 0; i < n-f; i++ {
				g := make([]float64, dim)
				for d := range g {
					g[d] = trueVec[d] + 0.1*rng.NormFloat64()
				}
				updates[i] = g
				honest = append(honest, g)
			}
			for k := 0; k < f; k++ { // malicious: far outlier
				off := unit()
				g := make([]float64, dim)
				for d := range g {
					g[d] = trueVec[d] + 10*off[d]
				}
				updates[n-f+k] = g
			}
			hm := mean(honest)
			plain := mean(updates)
			m := n - f
			if m > n-f {
				m = n - f
			}
			krumMean, selected, _, err := internal.MultiKrumAggregate(updates, f, m)
			res := robustRes{N: n, F: f, PlainError: l2(plain, hm), KrumError: l2(krumMean, hm)}
			if err == nil {
				for _, idx := range selected {
					if idx >= n-f {
						res.KrumSelectedByz++
					}
				}
				res.Robust = res.KrumError < res.PlainError && res.KrumSelectedByz == 0
			} else {
				res.Robust = false
			}
			robust = append(robust, res)
		}
	}

	// --- Byzantine-resilience threshold + convergence envelope (GAP_federated_convergence) ---
	resil := []resilienceRes{}
	for _, n := range []int{51, 101, 201} {
		for f := 0; f <= hva.MaximumByzantineNodes(n); f++ {
			ok, err := tpm.VerifyByzantineResilience(n, f)
			if err != nil {
				ok = false
			}
			resil = append(resil, resilienceRes{N: n, F: f, Resilient: ok})
		}
	}
	conv := []convRes{}
	for _, clients := range []int{10, 100, 1000} {
		for _, rounds := range []int{10, 100, 1000} {
			for _, z := range []float64{0, 0.1, 1.0} {
				mon := internal.NewConvergenceMonitor(0.5, z)
				conv = append(conv, convRes{Clients: clients, Rounds: rounds, ZetaSq: z,
					Envelope:           mon.EnvelopeBound(clients, rounds),
					EffectiveThreshold: mon.EffectiveThreshold()})
			}
		}
	}

	// --- Heterogeneity / topology (GAP_heterogeneity_topology) ---
	topo := cluster.NewTopology()
	for i := 0; i < 30; i++ {
		role := cluster.EdgeNode
		if i%5 == 0 {
			role = cluster.RegionalAggregator
		}
		_ = topo.RegisterNode(fmt.Sprintf("n%d", i), role)
	}
	byz := 0
	for i := 0; i < 5; i++ {
		topo.UpdateReputation(fmt.Sprintf("n%d", i), -0.9) // Byzantine scoring
		byz++
	}
	_ = topo.AssignAggregator("n0", []string{"n0", "n5", "n10"})
	_, hasAgg := topo.GetAssignedAggregators("n0")

	ht := map[string]any{
		"nodes_registered":       30,
		"byzantine_reputation":   byz,
		"has_aggregator_mapping": hasAgg,
		"note": "topology: 3-way aggregator redundancy + Byzantine reputation scoring; " +
			"heterogeneity effect measured via convergence envelope zeta^2 floor above",
	}

	res := out{RobustAggregation: robust, ByzantineResilience: resil,
		ConvergenceEnvelope: conv, HeterogeneityTopology: ht}
	raw, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(raw))
	_ = os.Stdout
}
