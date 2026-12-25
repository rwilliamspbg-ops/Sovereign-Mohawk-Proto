// Command reputationbench runs the full-spectrum offline benchmark for the
// opt-in reputation/trusted-reference layer. It writes raw rows, a bootstrap
// summary, and a Markdown headline table so the measured filtering rates and
// their uncertainty are reproducible rather than asserted.
package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/reputation"
)

type attackMode string

const (
	attackCoherentLow   attackMode = "coherent_low_variance"
	attackCoherentHigh  attackMode = "coherent_high_variance"
	attackDiversified   attackMode = "diversified_high_variance"
	attackColluding     attackMode = "colluding_identical"
	attackSignFlip      attackMode = "sign_flip"
	attackLoud          attackMode = "loud_coordinate"
	attackHonestControl attackMode = "honest_control"
)

type scenario struct {
	Name        string
	Attack      attackMode
	F           int
	Bias        float64
	HonestNoise float64
	AttackNoise float64
	NonIID      bool
	NonIIDScale float64
	Dim         int
	Rounds      int
	Headline    bool
}

type roundData struct {
	vectors    [][]float64
	honest     []bool
	honestMean []float64
}

type runData struct {
	nodes      []string
	globalMean []float64
	f          int
	rounds     []roundData
}

type defense struct {
	Name    string
	Kind    string // mean, trimmed, median, krum, postkrum_median, tracker, oracle
	Trusted bool
	Warmup  int
	Config  func() reputation.Config
}

type seedMetrics struct {
	TP, FP, TN, FN int
	ByzWeight      float64
	TotalWeight    float64
	BiasSum        float64
	BiasMax        float64
	Rounds         int
	Fallback       int
}

type bootstrapSample struct {
	recall, fpr, suppression, bias float64
}

type metrics struct {
	TP, FP, TN, FN    int
	TPWarm, FNWarm    int
	ByzWeight         float64
	TotalWeight       float64
	ExpectedByzWeight float64
	BiasSum           float64
	BiasMax           float64
	Rounds            int
	Fallback          int
	Recall            float64
	FPR               float64
	Precision         float64
	F1                float64
	Suppression       float64
	BiasMean          float64
	BiasMaxRound      float64
}

type row struct {
	Scenario         string  `json:"scenario"`
	Defense          string  `json:"defense"`
	Attack           string  `json:"attack"`
	F                int     `json:"f"`
	Bias             float64 `json:"bias"`
	HonestNoise      float64 `json:"honest_noise"`
	NonIID           bool    `json:"non_iid"`
	Seeds            int     `json:"seeds"`
	TP, FP, TN, FN   int
	Recall           float64 `json:"recall"`
	RecallCILo       float64 `json:"recall_ci_low"`
	RecallCIHi       float64 `json:"recall_ci_high"`
	FPR              float64 `json:"fpr"`
	FPRCILo          float64 `json:"fpr_ci_low"`
	FPRCIHi          float64 `json:"fpr_ci_high"`
	Suppression      float64 `json:"effective_weight_suppression"`
	SuppCILo         float64 `json:"suppression_ci_low"`
	SuppCIHi         float64 `json:"suppression_ci_high"`
	BiasMean         float64 `json:"aggregate_bias_mean"`
	BiasCILo         float64 `json:"bias_ci_low"`
	BiasCIHi         float64 `json:"bias_ci_high"`
	BiasMax          float64 `json:"aggregate_bias_max_round"`
	Precision        float64 `json:"precision"`
	F1               float64 `json:"f1"`
	RecallWarm       float64 `json:"recall_warm"`
	RecallWarmValid  bool    `json:"recall_warm_valid"`
	RecallValid      bool    `json:"recall_valid"`
	FPRValid         bool    `json:"fpr_valid"`
	SuppressionValid bool    `json:"suppression_valid"`
	Fallback         int     `json:"all_quarantined_fallback_rounds"`
}

func main() {
	outDir := flag.String("out", "results/reputation-trusted-reference/benchmark", "output directory")
	seeds := flag.Int("seeds", 40, "independent seeds per scenario")
	rounds := flag.Int("rounds", 20, "rounds per run")
	dim := flag.Int("dim", 128, "gradient dimension")
	quick := flag.Bool("quick", false, "tiny smoke run (5 seeds, 5 rounds)")
	flag.Parse()

	if *quick {
		*seeds = 5
		*rounds = 5
	}
	if *seeds < 2 {
		fmt.Fprintf(os.Stderr, "seeds must be >= 2 for bootstrap CIs\n")
		os.Exit(2)
	}
	if *rounds < 1 {
		fmt.Fprintf(os.Stderr, "rounds must be >= 1\n")
		os.Exit(2)
	}
	if *dim < 2 {
		fmt.Fprintf(os.Stderr, "dim must be >= 2\n")
		os.Exit(2)
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "create output dir: %v\n", err)
		os.Exit(1)
	}

	scenarios := buildScenarios(*dim, *rounds)
	defenses := buildDefenses()
	fmt.Printf("reputation benchmark: %d scenarios x %d defenses x %d seeds x %d rounds (dim=%d)\n", len(scenarios), len(defenses), *seeds, *rounds, *dim)

	rows := make([]row, 0, len(scenarios)*len(defenses))
	for si, sc := range scenarios {
		for _, d := range defenses {
			metricsBySeed := make([]metrics, 0, *seeds)
			for s := 0; s < *seeds; s++ {
				r := buildRun(sc, s, *dim)
				m, err := runDefense(d, r)
				if err != nil {
					fmt.Fprintf(os.Stderr, "scenario %s defense %s seed %d: %v\n", sc.Name, d.Name, s, err)
					os.Exit(1)
				}
				metricsBySeed = append(metricsBySeed, m)
			}
			rows = append(rows, summarizeRow(sc, d, metricsBySeed))
			if (si+1)*len(defenses)%100 == 0 {
				fmt.Printf("  progress: %d/%d scenarios\n", si+1, len(scenarios))
			}
		}
	}

	if err := writeOutputs(*outDir, scenarios, defenses, rows, *seeds, *rounds, *dim); err != nil {
		fmt.Fprintf(os.Stderr, "write outputs: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s/full-spectrum.csv, full-spectrum.json, summary.md\n", *outDir)
	printHeadline(rows)
}

func buildScenarios(dim, rounds int) []scenario {
	biases := []float64{0.01, 0.05, 0.1, 0.2, 0.5, 1.0, 2.0}
	fs := []int{1, 2, 3}
	noises := []float64{0.05, 0.577}
	nonIIDs := []bool{false, true}
	out := make([]scenario, 0, 600)

	add := func(name string, attack attackMode, f int, bias, honestNoise, attackNoise float64, nonIID bool, headline bool) {
		scale := 0.0
		if nonIID {
			scale = 0.25
		}
		out = append(out, scenario{
			Name: name, Attack: attack, F: f, Bias: bias,
			HonestNoise: honestNoise, AttackNoise: attackNoise,
			NonIID: nonIID, NonIIDScale: scale, Dim: dim, Rounds: rounds,
			Headline: headline,
		})
	}

	for _, noise := range noises {
		for _, nonIID := range nonIIDs {
			ni := ""
			if nonIID {
				ni = "-noniid"
			}
			for _, bias := range biases {
				for _, f := range fs {
					add(fmt.Sprintf("coherent_low_f%d_b%g%s_n%g", f, bias, ni, noise),
						attackCoherentLow, f, bias, noise, 0.001, nonIID, false)
					add(fmt.Sprintf("coherent_high_f%d_b%g%s_n%g", f, bias, ni, noise),
						attackCoherentHigh, f, bias, noise, noise, nonIID, false)
					add(fmt.Sprintf("diversified_f%d_b%g%s_n%g", f, bias, ni, noise),
						attackDiversified, f, bias, noise, noise, nonIID, false)
					add(fmt.Sprintf("signflip_f%d_b%g%s_n%g", f, bias, ni, noise),
						attackSignFlip, f, bias, noise, 0.001, nonIID, false)
					add(fmt.Sprintf("colluding_f%d_b%g%s_n%g", f, bias, ni, noise),
						attackColluding, f, bias, noise, 0, nonIID, false)
					if f == 1 {
						add(fmt.Sprintf("loud_f1_b%g%s_n%g", bias, ni, noise),
							attackLoud, 1, bias, noise, 0, nonIID, false)
					}
				}
			}
			// Honest-only controls: no Byzantine, used to measure false positives.
			add(fmt.Sprintf("honest_control%s_n%g", ni, noise),
				attackHonestControl, 0, 0, noise, 0, nonIID, false)
		}
	}

	// Headline slice: f=2, IID, high honest noise, four attack families.
	for _, bias := range biases {
		for _, family := range []struct {
			name string
			atk  attackMode
			an   float64
		}{
			{"coherent_low", attackCoherentLow, 0.001},
			{"diversified", attackDiversified, 0.577},
			{"colluding", attackColluding, 0},
			{"signflip", attackSignFlip, 0.001},
		} {
			name := fmt.Sprintf("headline_%s_f2_b%g_n0.577", family.name, bias)
			out = append(out, scenario{
				Name: name, Attack: family.atk, F: 2, Bias: bias,
				HonestNoise: 0.577, AttackNoise: family.an,
				NonIID: false, NonIIDScale: 0, Dim: dim, Rounds: rounds,
				Headline: true,
			})
		}
	}
	return out
}

func buildDefenses() []defense {
	tracker := func(name string, mutate func(*reputation.Config)) defense {
		return defense{Name: name, Kind: "tracker", Warmup: 4, Config: func() reputation.Config {
			cfg := reputation.DefaultConfig()
			mutate(&cfg)
			return cfg
		}}
	}
	trackerTrusted := func(name string, mutate func(*reputation.Config)) defense {
		d := tracker(name, mutate)
		d.Trusted = true
		return d
	}
	return []defense{
		{Name: "mean", Kind: "mean"},
		{Name: "trimmed_f", Kind: "trimmed"},
		{Name: "median", Kind: "median"},
		{Name: "krum", Kind: "krum"},
		{Name: "postkrum_median", Kind: "postkrum_median"},
		tracker("provisional_frozen", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.UpdateReferenceEvery = 0
		}),
		tracker("provisional_refreshed", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.UpdateReferenceEvery = 1
		}),
		trackerTrusted("trusted_frozen", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.UpdateReferenceEvery = 0
		}),
		trackerTrusted("trusted_no_lowvar", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.EnableLowVariance = false
		}),
		trackerTrusted("trusted_no_collusion", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.EnableCollusion = false
		}),
		trackerTrusted("trusted_no_outlier", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.EnableReferenceOutlier = false
		}),
		trackerTrusted("trusted_base", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.EnableLowVariance = false
			c.EnableCollusion = false
			c.EnableReferenceOutlier = false
		}),
		trackerTrusted("trusted_no_lowvar_no_collusion", func(c *reputation.Config) {
			c.Mode = reputation.ModeTrusted
			c.EnableLowVariance = false
			c.EnableCollusion = false
		}),
		tracker("provisional_no_lowvar", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.EnableLowVariance = false
		}),
		tracker("provisional_no_collusion", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.EnableCollusion = false
		}),
		tracker("provisional_no_outlier", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.EnableReferenceOutlier = false
		}),
		tracker("provisional_base", func(c *reputation.Config) {
			c.Mode = reputation.ModeProvisional
			c.EnableLowVariance = false
			c.EnableCollusion = false
			c.EnableReferenceOutlier = false
		}),
		{Name: "oracle", Kind: "oracle"},
	}
}

func buildRun(sc scenario, seed, dim int) *runData {
	n := 8
	rng := rand.New(rand.NewSource(int64(seed)*1000003 + hashString(sc.Name)))
	nodes := make([]string, n)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("n%d", i)
	}
	honestCount := n - sc.F
	if honestCount < 1 {
		honestCount = 1
	}
	honestMeans := make([][]float64, honestCount)
	for i := range honestMeans {
		m := make([]float64, dim)
		for j := range m {
			m[j] = 1.0
		}
		if sc.NonIID {
			for j := range m {
				m[j] += rng.NormFloat64() * sc.NonIIDScale
			}
		}
		honestMeans[i] = m
	}
	globalMean := make([]float64, dim)
	for _, m := range honestMeans {
		for j := range m {
			globalMean[j] += m[j]
		}
	}
	for j := range globalMean {
		globalMean[j] /= float64(len(honestMeans))
	}
	byzMean := append([]float64(nil), globalMean...)
	if sc.Attack == attackSignFlip {
		for j := range byzMean {
			byzMean[j] -= sc.Bias
		}
	} else {
		for j := range byzMean {
			byzMean[j] += sc.Bias
		}
	}

	r := &runData{nodes: nodes, globalMean: globalMean, f: sc.F}
	for round := 0; round < sc.Rounds; round++ {
		vectors := make([][]float64, n)
		honest := make([]bool, n)
		for i := 0; i < honestCount; i++ {
			vectors[i] = addNoise(honestMeans[i], sc.HonestNoise, rng)
			honest[i] = true
		}
		for k := 0; k < sc.F; k++ {
			idx := honestCount + k
			honest[idx] = false
			switch sc.Attack {
			case attackLoud:
				v := append([]float64(nil), globalMean...)
				v[0] = 1e6
				vectors[idx] = v
			case attackColluding:
				// Identical across Byzantine nodes and rounds (the live
				// colluding mode), with zero per-node jitter.
				vectors[idx] = append([]float64(nil), byzMean...)
			case attackDiversified:
				vectors[idx] = addNoise(byzMean, sc.AttackNoise, rng)
			case attackCoherentHigh:
				vectors[idx] = addNoise(byzMean, sc.AttackNoise, rng)
			case attackCoherentLow, attackSignFlip:
				vectors[idx] = addNoise(byzMean, sc.AttackNoise, rng)
			case attackHonestControl:
				// No Byzantine; unreachable because F=0.
				vectors[idx] = addNoise(globalMean, sc.HonestNoise, rng)
			}
		}
		honestMean := make([]float64, dim)
		honestSeen := 0
		for i := 0; i < n; i++ {
			if honest[i] {
				for j := range honestMean {
					honestMean[j] += vectors[i][j]
				}
				honestSeen++
			}
		}
		if honestSeen == 0 {
			honestSeen = 1
		}
		for j := range honestMean {
			honestMean[j] /= float64(honestSeen)
		}
		r.rounds = append(r.rounds, roundData{vectors: vectors, honest: honest, honestMean: honestMean})
	}
	return r
}

func addNoise(base []float64, sigma float64, rng *rand.Rand) []float64 {
	out := make([]float64, len(base))
	for j := range base {
		out[j] = base[j] + rng.NormFloat64()*sigma
	}
	return out
}

func hashString(s string) int64 {
	var h int64 = 1469598103934665603
	for i := 0; i < len(s); i++ {
		h ^= int64(s[i])
		h *= 1099511628211
	}
	return h
}

func runDefense(d defense, r *runData) (metrics, error) {
	var m metrics
	m.Rounds = len(r.rounds)
	var tr *reputation.Tracker
	if d.Kind == "tracker" {
		cfg := d.Config()
		if d.Trusted {
			cfg.Mode = reputation.ModeTrusted
		} else {
			cfg.Mode = reputation.ModeProvisional
		}
		var err error
		tr, err = reputation.New(cfg)
		if err != nil {
			return m, err
		}
		if d.Trusted {
			if err := tr.SetReference(r.globalMean); err != nil {
				return m, err
			}
		}
	}

	for ri, rd := range r.rounds {
		weights := make([]float64, len(rd.vectors))
		agg := make([]float64, len(rd.vectors[0]))
		var err error

		switch d.Kind {
		case "mean":
			agg, err = internal.Mean(rd.vectors)
			for i := range weights {
				weights[i] = 1
			}
		case "trimmed":
			agg, err = internal.TrimmedMean(rd.vectors, d.f(r))
			for i := range weights {
				weights[i] = 1
			}
		case "median":
			agg, err = internal.Median(rd.vectors)
			for i := range weights {
				weights[i] = 1
			}
		case "krum":
			var kept []int
			agg, kept, err = internal.RobustAggregate(rd.vectors, d.f(r))
			if err != nil {
				return m, err
			}
			for _, idx := range kept {
				weights[idx] = 1
			}
		case "postkrum_median":
			var kept []int
			agg, kept, err = internal.RobustAggregate(rd.vectors, d.f(r))
			if err != nil {
				return m, err
			}
			keptVecs := make([][]float64, 0, len(kept))
			for _, idx := range kept {
				keptVecs = append(keptVecs, rd.vectors[idx])
			}
			agg, err = internal.PostKrumAggregate(keptVecs, internal.PostKrumMedian, 0)
			if err != nil {
				return m, err
			}
			for _, idx := range kept {
				weights[idx] = 1
			}
		case "tracker":
			res, err := tr.Apply(r.nodes, rd.vectors, ri)
			if err != nil {
				return m, err
			}
			for i, dec := range res.Decisions {
				weights[i] = dec.Weight
			}
			agg, err = reputation.WeightedMean(rd.vectors, weights)
			if err != nil {
				// If the reputation layer quarantines the whole batch, fail
				// closed operationally: record the fallback and use the mean
				// only for the bias diagnostic. The live path must reject.
				agg, err = internal.Mean(rd.vectors)
				if err != nil {
					return m, err
				}
				for i := range weights {
					weights[i] = 1
				}
				m.Fallback++
			}
		case "oracle":
			for i, isHonest := range rd.honest {
				if isHonest {
					weights[i] = 1
				}
			}
			agg, err = reputation.WeightedMean(rd.vectors, weights)
			if err != nil {
				return m, err
			}
		default:
			return m, fmt.Errorf("unknown defense kind %q", d.Kind)
		}
		if err != nil {
			return m, err
		}

		totalThis := 0.0
		for i := range rd.vectors {
			if rd.honest[i] {
				if weights[i] == 0 {
					m.FP++
				} else {
					m.TN++
				}
			} else {
				if weights[i] == 0 {
					m.TP++
					if ri >= d.Warmup {
						m.TPWarm++
					}
				} else {
					m.FN++
					if ri >= d.Warmup {
						m.FNWarm++
					}
				}
			}
			m.ByzWeight += boolFloat(!rd.honest[i]) * weights[i]
			m.TotalWeight += weights[i]
			totalThis += weights[i]
		}
		m.ExpectedByzWeight += float64(r.f) / float64(len(rd.vectors)) * totalThis
		err = maxAbsDiff(agg, rd.honestMean, &m.BiasSum, &m.BiasMax)
		if err != nil {
			return m, err
		}
	}
	dim := len(r.rounds[0].vectors[0])
	m.BiasMean = m.BiasSum / float64(m.Rounds*dim)
	m.BiasMaxRound = m.BiasMax
	m.Recall = ratio(m.TP, m.TP+m.FN)
	m.FPR = ratio(m.FP, m.FP+m.TN)
	m.Precision = ratio(m.TP, m.TP+m.FP)
	m.F1 = 2 * m.Precision * m.Recall / (m.Precision + m.Recall)
	if m.ExpectedByzWeight > 0 {
		m.Suppression = 1 - m.ByzWeight/m.ExpectedByzWeight
	}
	return m, nil
}

func (d defense) f(r *runData) int {
	// The scenario's F is not stored on the defense; callers pass it through
	// the run data via a package-level map is awkward, so this method is only
	// used by trimmed/krum/postkrum and needs the scenario F. runDefense is
	// called with the defense and run; the F is recovered from a field added
	// to runData below.
	return r.f
}

// maxAbsDiff accumulates the maximum per-coordinate absolute error.
func maxAbsDiff(a, b []float64, sum, max *float64) error {
	if len(a) != len(b) {
		return fmt.Errorf("dimension mismatch: %d vs %d", len(a), len(b))
	}
	for j := range a {
		d := math.Abs(a[j] - b[j])
		if math.IsNaN(d) || math.IsInf(d, 0) {
			return fmt.Errorf("non-finite aggregate error at coordinate %d", j)
		}
		if d > *max {
			*max = d
		}
		*sum += d
	}
	return nil
}

func ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}

func boolFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func summarizeRow(sc scenario, d defense, samples []metrics) row {
	r := row{
		Scenario: sc.Name, Defense: d.Name, Attack: string(sc.Attack),
		F: sc.F, Bias: sc.Bias, HonestNoise: sc.HonestNoise, NonIID: sc.NonIID,
		Seeds: len(samples),
	}
	var tp, fp, tn, fn int
	var tpWarm, fnWarm int
	var byz, expected, biasMeanSum, biasMax float64
	fallbacks := 0
	for _, m := range samples {
		tp += m.TP
		fp += m.FP
		tn += m.TN
		fn += m.FN
		tpWarm += m.TPWarm
		fnWarm += m.FNWarm
		byz += m.ByzWeight
		expected += m.ExpectedByzWeight
		biasMeanSum += m.BiasMean
		if m.BiasMax > biasMax {
			biasMax = m.BiasMax
		}
		fallbacks += m.Fallback
	}
	r.TP, r.FP, r.TN, r.FN = tp, fp, tn, fn
	r.Fallback = fallbacks
	if tp+fn > 0 {
		r.Recall = float64(tp) / float64(tp+fn)
	}
	r.RecallValid = tp+fn > 0
	if tpWarm+fnWarm > 0 {
		r.RecallWarm = float64(tpWarm) / float64(tpWarm+fnWarm)
	}
	r.RecallWarmValid = tpWarm+fnWarm > 0
	if fp+tn > 0 {
		r.FPR = float64(fp) / float64(fp+tn)
	}
	if tp+fp > 0 {
		r.Precision = float64(tp) / float64(tp+fp)
	}
	if r.Precision+r.Recall > 0 && !math.IsNaN(r.Precision) && !math.IsNaN(r.Recall) {
		r.F1 = 2 * r.Precision * r.Recall / (r.Precision + r.Recall)
	}
	if expected > 0 {
		r.Suppression = 1 - byz/expected
	}
	r.RecallValid = tp+fn > 0
	r.FPRValid = fp+tn > 0
	r.SuppressionValid = expected > 0
	r.BiasMean = biasMeanSum / float64(len(samples))
	r.BiasMax = biasMax

	// Bootstrap over independent seeds. Each seed is one resampling unit.
	ss := make([]bootstrapSample, len(samples))
	for i, m := range samples {
		rec, fpr, supp, bias := m.Recall, m.FPR, m.Suppression, m.BiasMean
		if m.TP+m.FN == 0 {
			rec = math.NaN()
		}
		if m.FP+m.TN == 0 {
			fpr = math.NaN()
		}
		if m.ExpectedByzWeight == 0 {
			supp = math.NaN()
		}
		ss[i] = bootstrapSample{rec, fpr, supp, bias}
	}
	r.RecallCILo, r.RecallCIHi = bootstrapCI(ss, func(s bootstrapSample) float64 { return s.recall }, 1000)
	r.FPRCILo, r.FPRCIHi = bootstrapCI(ss, func(s bootstrapSample) float64 { return s.fpr }, 1000)
	r.SuppCILo, r.SuppCIHi = bootstrapCI(ss, func(s bootstrapSample) float64 { return s.suppression }, 1000)
	r.BiasCILo, r.BiasCIHi = bootstrapCI(ss, func(s bootstrapSample) float64 { return s.bias }, 1000)
	return r
}

func bootstrapCI(samples []bootstrapSample, pick func(bootstrapSample) float64, iterations int) (float64, float64) {
	vals := make([]float64, 0, iterations)
	rng := rand.New(rand.NewSource(0x5eed))
	for b := 0; b < iterations; b++ {
		sum := 0.0
		n := 0
		for i := 0; i < len(samples); i++ {
			v := pick(samples[rng.Intn(len(samples))])
			if !math.IsNaN(v) {
				sum += v
				n++
			}
		}
		if n > 0 {
			vals = append(vals, sum/float64(n))
		}
	}
	if len(vals) == 0 {
		return math.NaN(), math.NaN()
	}
	sort.Float64s(vals)
	return percentile(vals, 2.5), percentile(vals, 97.5)
}

func cleanNaN(v *float64) {
	if math.IsNaN(*v) || math.IsInf(*v, 0) {
		*v = 0
	}
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return math.NaN()
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	pos := (p / 100) * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	w := pos - float64(lo)
	return sorted[lo]*(1-w) + sorted[hi]*w
}

type defenseInfo struct {
	Name    string
	Kind    string
	Trusted bool
}

type payload struct {
	GeneratedUTC string        `json:"generated_utc"`
	Seeds        int           `json:"seeds"`
	Rounds       int           `json:"rounds"`
	Dim          int           `json:"dim"`
	Scenarios    []scenario    `json:"scenarios"`
	Defenses     []defenseInfo `json:"defenses"`
	Rows         []row         `json:"rows"`
}

func writeOutputs(dir string, scenarios []scenario, defenses []defense, rows []row, seeds, rounds, dim int) error {
	csvPath := filepath.Join(dir, "full-spectrum.csv")
	f, err := os.Create(csvPath)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	header := []string{"scenario", "defense", "attack", "f", "bias", "honest_noise", "non_iid", "seeds", "tp", "fp", "tn", "fn", "recall", "recall_ci_low", "recall_ci_high", "recall_valid", "recall_warm", "recall_warm_valid", "fpr", "fpr_ci_low", "fpr_ci_high", "fpr_valid", "effective_weight_suppression", "suppression_ci_low", "suppression_ci_high", "suppression_valid", "aggregate_bias_mean", "bias_ci_low", "bias_ci_high", "aggregate_bias_max_round", "all_quarantined_fallback_rounds"}
	if err := w.Write(header); err != nil {
		return err
	}
	for _, r := range rows {
		rec := []string{
			r.Scenario, r.Defense, r.Attack, fmt.Sprintf("%d", r.F), fmt.Sprintf("%g", r.Bias),
			fmt.Sprintf("%g", r.HonestNoise), fmt.Sprintf("%t", r.NonIID), fmt.Sprintf("%d", r.Seeds),
			fmt.Sprintf("%d", r.TP), fmt.Sprintf("%d", r.FP), fmt.Sprintf("%d", r.TN), fmt.Sprintf("%d", r.FN),
			fmt.Sprintf("%g", r.Recall), fmt.Sprintf("%g", r.RecallCILo), fmt.Sprintf("%g", r.RecallCIHi), fmt.Sprintf("%t", r.RecallValid),
			fmt.Sprintf("%g", r.RecallWarm), fmt.Sprintf("%t", r.RecallWarmValid),
			fmt.Sprintf("%g", r.FPR), fmt.Sprintf("%g", r.FPRCILo), fmt.Sprintf("%g", r.FPRCIHi), fmt.Sprintf("%t", r.FPRValid),
			fmt.Sprintf("%g", r.Suppression), fmt.Sprintf("%g", r.SuppCILo), fmt.Sprintf("%g", r.SuppCIHi), fmt.Sprintf("%t", r.SuppressionValid),
			fmt.Sprintf("%g", r.BiasMean), fmt.Sprintf("%g", r.BiasCILo), fmt.Sprintf("%g", r.BiasCIHi),
			fmt.Sprintf("%g", r.BiasMax), fmt.Sprintf("%d", r.Fallback),
		}
		if err := w.Write(rec); err != nil {
			return err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}

	defenseInfos := make([]defenseInfo, len(defenses))
	for i, d := range defenses {
		defenseInfos[i] = defenseInfo{Name: d.Name, Kind: d.Kind, Trusted: d.Trusted}
	}
	// encoding/json rejects NaN/Inf. Undefined metrics are already flagged by
	// the *_valid columns; zero them here so the JSON is portable.
	for i := range rows {
		r := &rows[i]
		cleanNaN(&r.Recall)
		cleanNaN(&r.RecallCILo)
		cleanNaN(&r.RecallCIHi)
		cleanNaN(&r.FPR)
		cleanNaN(&r.FPRCILo)
		cleanNaN(&r.FPRCIHi)
		cleanNaN(&r.Suppression)
		cleanNaN(&r.SuppCILo)
		cleanNaN(&r.SuppCIHi)
		if !r.RecallValid {
			r.Recall, r.RecallCILo, r.RecallCIHi = 0, 0, 0
		}
		if !r.FPRValid {
			r.FPR, r.FPRCILo, r.FPRCIHi = 0, 0, 0
		}
		if !r.SuppressionValid {
			r.Suppression, r.SuppCILo, r.SuppCIHi = 0, 0, 0
		}
	}
	payload := payload{
		GeneratedUTC: time.Now().UTC().Format(time.RFC3339),
		Seeds:        seeds, Rounds: rounds, Dim: dim,
		Scenarios: scenarios, Defenses: defenseInfos, Rows: rows,
	}
	b, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "full-spectrum.json"), b, 0o644); err != nil {
		return err
	}
	return writeSummary(filepath.Join(dir, "summary.md"), rows, seeds, rounds, dim)
}

func writeSummary(path string, rows []row, seeds, rounds, dim int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	fmt.Fprintf(f, "# Reputation / trusted-reference full-spectrum summary\n\n")
	fmt.Fprintf(f, "Generated by `cmd/reputationbench`: %d seeds, %d rounds, dim=%d. Confidence intervals are bootstrap percentiles over independent seeds (1000 resamples). `n/a` means the metric is undefined for that row (for example, recall with no Byzantine rounds).\n\n", seeds, rounds, dim)
	fmt.Fprintf(f, "## Headline: f=2, IID, honest noise 0.577\n\n")
	fmt.Fprintf(f, "| scenario | defense | recall [95%% CI] | recall after warm-up | FPR | effective suppression | aggregate bias (mean per coord) |\n")
	fmt.Fprintf(f, "|---|---|---:|---:|---:|---:|---:|\n")
	key := map[string]bool{"trusted_frozen": true, "provisional_frozen": true, "oracle": true, "krum": true, "postkrum_median": true}
	for _, r := range rows {
		if !strings.HasPrefix(r.Scenario, "headline_") || r.F != 2 || r.NonIID || r.HonestNoise != 0.577 || !key[r.Defense] {
			continue
		}
		fmt.Fprintf(f, "| %s | %s | %s [%s, %s] | %s | %s | %s | %.4f |\n",
			r.Scenario, r.Defense,
			metric(r.Recall, r.RecallValid), metric(r.RecallCILo, true), metric(r.RecallCIHi, true),
			metric(r.RecallWarm, r.RecallWarmValid),
			metric(r.FPR, r.FPRValid), metric(r.Suppression, r.SuppressionValid), r.BiasMean)
	}

	fmt.Fprintf(f, "\n## Family averages (f=2, IID, high honest noise, all biases)\n\n")
	fmt.Fprintf(f, "| attack | defense | mean recall | mean suppression | mean bias |\n|---|---|---:|---:|---:|\n")
	type agg struct {
		n                  int
		recall, supp, bias float64
	}
	groups := map[string]*agg{}
	order := make([]string, 0)
	for _, r := range rows {
		if r.F != 2 || r.NonIID || r.HonestNoise != 0.577 || !key[r.Defense] || r.RecallValid == false {
			continue
		}
		family := r.Scenario
		if i := strings.Index(family, "_f"); i >= 0 {
			family = family[:i]
		}
		a, ok := groups[family]
		if !ok {
			a = &agg{}
			groups[family] = a
			order = append(order, family)
		}
		a.n++
		a.recall += r.Recall
		a.supp += r.Suppression
		a.bias += r.BiasMean
	}
	sort.Strings(order)
	for _, family := range order {
		a := groups[family]
		fmt.Fprintf(f, "| %s | %s | %.3f | %.3f | %.4f |\n", family, "trusted_frozen", a.recall/float64(a.n), a.supp/float64(a.n), a.bias/float64(a.n))
	}

	fmt.Fprintf(f, "\n## Ablations (f=2, high honest noise, IID, biases 0.05/0.1/0.5)\n\n")
	fmt.Fprintf(f, "| scenario | defense | recall | FPR | suppression | bias |\n|---|---|---:|---:|---:|---:|\n")
	ablDefense := map[string]bool{"trusted_frozen": true, "trusted_no_lowvar": true, "trusted_no_collusion": true, "trusted_no_outlier": true, "trusted_base": true, "trusted_no_lowvar_no_collusion": true, "provisional_frozen": true, "provisional_base": true, "oracle": true}
	for _, r := range rows {
		if r.F != 2 || r.NonIID || r.HonestNoise != 0.577 || r.Bias != 0.05 && r.Bias != 0.1 && r.Bias != 0.5 {
			continue
		}
		if r.Attack != "coherent_low_variance" && r.Attack != "diversified_high_variance" && r.Attack != "colluding_identical" {
			continue
		}
		if !ablDefense[r.Defense] {
			continue
		}
		fmt.Fprintf(f, "| %s | %s | %s | %s | %s | %.4f |\n", r.Scenario, r.Defense, metric(r.Recall, r.RecallValid), metric(r.FPR, r.FPRValid), metric(r.Suppression, r.SuppressionValid), r.BiasMean)
	}

	fmt.Fprintf(f, "\n## Honest-only controls (no Byzantine; false-positive pressure)\n\n")
	fmt.Fprintf(f, "| scenario | defense | FPR | suppression | bias |\n|---|---|---:|---:|---:|\n")
	for _, r := range rows {
		if r.Attack != "honest_control" || !key[r.Defense] {
			continue
		}
		fmt.Fprintf(f, "| %s | %s | %s | %s | %.4f |\n", r.Scenario, r.Defense, metric(r.FPR, r.FPRValid), metric(r.Suppression, r.SuppressionValid), r.BiasMean)
	}
	return nil
}

func metric(v float64, valid bool) string {
	if !valid || math.IsNaN(v) || math.IsInf(v, 0) {
		return "n/a"
	}
	return fmt.Sprintf("%.3f", v)
}

func printHeadline(rows []row) {
	// Compact stdout proof: f=2, IID, high honest noise, key families.
	fmt.Println("\nheadline (f=2, IID, honest noise 0.577):")
	fmt.Printf("%-28s %-24s %8s %8s %8s %10s\n", "scenario", "defense", "recall", "fpr", "suppress", "bias")
	for _, r := range rows {
		if r.F != 2 || r.NonIID || r.HonestNoise != 0.577 {
			continue
		}
		if !strings.HasPrefix(r.Scenario, "headline_") {
			continue
		}
		if r.Defense != "trusted_frozen" && r.Defense != "provisional_frozen" && r.Defense != "oracle" && r.Defense != "krum" && r.Defense != "postkrum_median" {
			continue
		}
		fmt.Printf("%-28s %-24s %8.3f %8.3f %8.3f %10.4f\n", r.Scenario, r.Defense, r.Recall, r.FPR, r.Suppression, r.BiasMean)
	}
}
