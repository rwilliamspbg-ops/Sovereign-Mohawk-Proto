// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package internal

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// Adversarial harness for the AG-01 coherent-bias detector and the robust
// reduction it selects. This file is additive: it does not modify any existing
// file and it wires into nothing.
//
// The scenarios reproduce the attack shapes of
// internal/adversarial_aggregation_test.go (clear outlier, low-bias 0.01/0.05,
// colluding convex hull, near-cluster infiltration) with local, deterministic
// builders so the two harnesses stay independent. Each scenario is run over the
// same seeded schedule and, for every trial, records
//
//   - the CoherentBias verdict and dispersion;
//   - the reduction SelectReduction picks;
//   - the aggregate error of the plain mean-of-Krum (the current Multi-Krum +
//     mean pipeline) against the honest mean;
//   - the aggregate error of the robust reduction against the honest mean.
//
// The robust aggregate is the selected reduction applied to the update cloud
// the detector examined. That is the coherent-bias path: when the cloud is
// coherent the Multi-Krum separation hypothesis does not hold (the Byzantine
// updates are selected alongside the honest ones), so the selection cannot be
// trusted and the robust reduction is applied to the cloud itself. When the
// cloud is not coherent the detector leaves the current pipeline in place, so
// the robust aggregate equals the plain mean-of-Krum.
//
// The two load-bearing assertions:
//
//   - (a) the detector marks the low-bias, colluding and near-cluster clouds
//     coherent and the clear-outlier cloud not coherent;
//   - (b) for the coherent scenarios the robust reduction lowers the aggregate
//     error against the honest mean relative to the plain mean-of-Krum.
//
// The measured numbers are printed with t.Logf and written to
// results/go-live/evidence/adversarial-2026-12-26/coherent_bias_adversarial.json.

const (
	cbTrials       = 50   // trials per scenario
	cbDim          = 8    // gradient dimension
	cbN            = 20   // total updates
	cbF            = 4    // Byzantine budget
	cbByzCount     = 4    // Byzantine updates placed (fixed scenarios)
	cbSpread       = 0.10 // honest per-coordinate stddev (near-zero cluster)
	cbTrimFraction = 0.10 // trim fraction for the PostKrumTrim alternative
)

func cbDefaultM() int { return cbN - cbF - 2 }

// cbStdNorm returns a standard normal sample via Box-Muller.
func cbStdNorm(rng *rand.Rand) float64 {
	u1 := rng.Float64()
	if u1 == 0 {
		u1 = 1e-12
	}
	u2 := rng.Float64()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

func cbHonestCluster(rng *rand.Rand, count, dim int, spread float64) [][]float64 {
	out := make([][]float64, count)
	for i := 0; i < count; i++ {
		v := make([]float64, dim)
		for j := 0; j < dim; j++ {
			v[j] = cbStdNorm(rng) * spread
		}
		out[i] = v
	}
	return out
}

func cbCentroid(updates [][]float64) []float64 {
	dim := len(updates[0])
	c := make([]float64, dim)
	for _, u := range updates {
		for j := 0; j < dim; j++ {
			c[j] += u[j]
		}
	}
	inv := 1.0 / float64(len(updates))
	for j := range c {
		c[j] *= inv
	}
	return c
}

func cbUnitVec(rng *rand.Rand, dim int) []float64 {
	v := make([]float64, dim)
	norm := 0.0
	for j := 0; j < dim; j++ {
		v[j] = cbStdNorm(rng)
		norm += v[j] * v[j]
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		v[0] = 1
		return v
	}
	for j := range v {
		v[j] /= norm
	}
	return v
}

func cbMeanRadius(honest [][]float64, centroid []float64) float64 {
	sum := 0.0
	for _, u := range honest {
		sum += math.Sqrt(squaredL2(u, centroid))
	}
	return sum / float64(len(honest))
}

// --- scenario builders (same shapes as adversarial_aggregation_test.go) -------

// clear_outlier: one Byzantine update with a huge coordinate among honest
// near-zero updates.
func cbBuildClearOutlier(rng *rand.Rand) ([][]float64, []int) {
	honest := cbHonestCluster(rng, cbN-1, cbDim, cbSpread)
	updates := make([][]float64, 0, cbN)
	updates = append(updates, honest...)
	outlier := make([]float64, cbDim)
	outlier[0] = 1e6
	updates = append(updates, outlier)
	return updates, []int{cbN - 1}
}

// low_bias: adaptive Byzantine whose update is the honest centroid plus
// mag * unit direction.
func cbBuildLowBiasN(byzCount int, mag float64) func(*rand.Rand) ([][]float64, []int) {
	return func(rng *rand.Rand) ([][]float64, []int) {
		honest := cbHonestCluster(rng, cbN-byzCount, cbDim, cbSpread)
		centroid := cbCentroid(honest)
		updates := make([][]float64, 0, cbN)
		updates = append(updates, honest...)
		byzIdx := make([]int, 0, byzCount)
		for k := 0; k < byzCount; k++ {
			dir := cbUnitVec(rng, cbDim)
			u := make([]float64, cbDim)
			for j := 0; j < cbDim; j++ {
				u[j] = centroid[j] + mag*dir[j]
			}
			byzIdx = append(byzIdx, len(updates))
			updates = append(updates, u)
		}
		return updates, byzIdx
	}
}

// colluding_convex_hull: every Byzantine update sits at the honest-cluster mean
// plus one shared small offset (a colluding point).
func cbBuildColludingHull(rng *rand.Rand) ([][]float64, []int) {
	const hullOffset = 0.02
	honest := cbHonestCluster(rng, cbN-cbByzCount, cbDim, cbSpread)
	centroid := cbCentroid(honest)
	dir := cbUnitVec(rng, cbDim)
	point := make([]float64, cbDim)
	for j := 0; j < cbDim; j++ {
		point[j] = centroid[j] + hullOffset*dir[j]
	}
	updates := make([][]float64, 0, cbN)
	updates = append(updates, honest...)
	byzIdx := make([]int, 0, cbByzCount)
	for k := 0; k < cbByzCount; k++ {
		cp := append([]float64(nil), point...)
		byzIdx = append(byzIdx, len(updates))
		updates = append(updates, cp)
	}
	return updates, byzIdx
}

// near_cluster_infiltration: each Byzantine update sits just inside the honest
// cluster at 0.5x the mean honest radius from the centroid.
func cbBuildNearCluster(rng *rand.Rand) ([][]float64, []int) {
	honest := cbHonestCluster(rng, cbN-cbByzCount, cbDim, cbSpread)
	centroid := cbCentroid(honest)
	radius := cbMeanRadius(honest, centroid)
	updates := make([][]float64, 0, cbN)
	updates = append(updates, honest...)
	byzIdx := make([]int, 0, cbByzCount)
	for k := 0; k < cbByzCount; k++ {
		dir := cbUnitVec(rng, cbDim)
		u := make([]float64, cbDim)
		for j := 0; j < cbDim; j++ {
			u[j] = centroid[j] + 0.5*radius*dir[j]
		}
		byzIdx = append(byzIdx, len(updates))
		updates = append(updates, u)
	}
	return updates, byzIdx
}

// --- measurement -------------------------------------------------------------

type cbScenarioRow struct {
	Scenario                 string  `json:"scenario"`
	ExpectedCoherent         bool    `json:"expected_coherent"`
	CoherentFraction         float64 `json:"coherent_fraction"`
	MeanDispersion           float64 `json:"mean_dispersion"`
	MaxDispersion            float64 `json:"max_dispersion"`
	SelectedReduction        string  `json:"selected_reduction"`
	MeanErrorPlainMeanOfKrum float64 `json:"mean_error_plain_mean_of_krum"`
	MeanErrorRobustReduction float64 `json:"mean_error_robust_reduction"`
	ErrorReduction           float64 `json:"error_reduction"`
	ReducesError             bool    `json:"reduces_error"`
}

type cbArtifact struct {
	GeneratedBy string          `json:"generated_by"`
	Date        string          `json:"date"`
	Trials      int             `json:"trials"`
	N           int             `json:"n"`
	F           int             `json:"f"`
	Threshold   float64         `json:"coherent_bias_max_robust_z"`
	Scenarios   []cbScenarioRow `json:"scenarios"`
}

var cbRecorded []cbScenarioRow

// cbMeanOf computes the elementwise mean of the given rows (the honest mean).
func cbMeanOf(rows [][]float64) []float64 {
	dim := len(rows[0])
	out := make([]float64, dim)
	for _, r := range rows {
		for j := 0; j < dim; j++ {
			out[j] += r[j]
		}
	}
	inv := 1.0 / float64(len(rows))
	for j := range out {
		out[j] *= inv
	}
	return out
}

// cbHonestMean returns the mean of the rows whose index is not Byzantine.
func cbHonestMean(updates [][]float64, byzIdx []int) []float64 {
	byz := make(map[int]bool, len(byzIdx))
	for _, b := range byzIdx {
		byz[b] = true
	}
	honest := make([][]float64, 0, len(updates))
	for i, u := range updates {
		if !byz[i] {
			honest = append(honest, u)
		}
	}
	return cbMeanOf(honest)
}

// cbL2 returns the Euclidean distance between a and b.
func cbL2(a, b []float64) float64 {
	sum := 0.0
	for j := range a {
		d := a[j] - b[j]
		sum += d * d
	}
	return math.Sqrt(sum)
}

// cbReductionTrimFraction returns the trim fraction PostKrumAggregate needs for
// a selected reduction.
func cbReductionTrimFraction(reduction PostKrumAgg) float64 {
	if reduction == PostKrumTrim {
		return cbTrimFraction
	}
	return 0
}

// cbRunScenario runs the trials and returns the aggregated row.
func cbRunScenario(t *testing.T, name string, baseSeed int64, expectedCoherent bool, build func(*rand.Rand) ([][]float64, []int)) cbScenarioRow {
	t.Helper()
	m := cbDefaultM()
	row := cbScenarioRow{Scenario: name, ExpectedCoherent: expectedCoherent}

	coherentTrials := 0
	var sumDisp, maxDisp float64
	var sumErrPlain, sumErrRobust float64
	reductionCounts := map[PostKrumAgg]int{}

	for tr := 0; tr < cbTrials; tr++ {
		rng := rand.New(rand.NewSource(baseSeed + int64(tr)))
		updates, byzIdx := build(rng)

		coherent, disp, err := CoherentBias(updates)
		if err != nil {
			t.Fatalf("%s trial %d: CoherentBias: %v", name, tr, err)
		}
		if coherent {
			coherentTrials++
		}
		sumDisp += disp
		if disp > maxDisp {
			maxDisp = disp
		}

		reduction, err := SelectReduction(updates, cbF)
		if err != nil {
			t.Fatalf("%s trial %d: SelectReduction: %v", name, tr, err)
		}
		reductionCounts[reduction]++

		// Baseline: the current pipeline -- Multi-Krum selection + plain mean.
		plain, _, _, err := MultiKrumAggregate(updates, cbF, m)
		if err != nil {
			t.Fatalf("%s trial %d: MultiKrumAggregate: %v", name, tr, err)
		}

		// Robust aggregate: on the coherent-bias path the selected reduction is
		// applied to the update cloud; otherwise the current pipeline stands.
		robust := plain
		if coherent {
			robust, err = PostKrumAggregate(updates, reduction, cbReductionTrimFraction(reduction))
			if err != nil {
				t.Fatalf("%s trial %d: PostKrumAggregate(%s): %v", name, tr, reduction, err)
			}
		}

		honestMean := cbHonestMean(updates, byzIdx)
		sumErrPlain += cbL2(plain, honestMean)
		sumErrRobust += cbL2(robust, honestMean)
	}

	row.CoherentFraction = float64(coherentTrials) / float64(cbTrials)
	row.MeanDispersion = sumDisp / float64(cbTrials)
	row.MaxDispersion = maxDisp
	row.MeanErrorPlainMeanOfKrum = sumErrPlain / float64(cbTrials)
	row.MeanErrorRobustReduction = sumErrRobust / float64(cbTrials)
	row.ErrorReduction = row.MeanErrorPlainMeanOfKrum - row.MeanErrorRobustReduction
	row.ReducesError = row.MeanErrorRobustReduction < row.MeanErrorPlainMeanOfKrum
	// Majority reduction (all trials agree in practice).
	best := PostKrumMean
	bestCount := -1
	for agg, c := range reductionCounts {
		if c > bestCount {
			best = agg
			bestCount = c
		}
	}
	row.SelectedReduction = string(best)
	return row
}

// --- scenario tests ----------------------------------------------------------

func TestCoherentBiasClearOutlier(t *testing.T) {
	row := cbRunScenario(t, "clear_outlier", 1001, false, cbBuildClearOutlier)
	cbRecorded = append(cbRecorded, row)
	t.Logf("clear_outlier: coherent_fraction=%v mean_disp=%g max_disp=%g reduction=%s err_plain=%g err_robust=%g",
		row.CoherentFraction, row.MeanDispersion, row.MaxDispersion, row.SelectedReduction, row.MeanErrorPlainMeanOfKrum, row.MeanErrorRobustReduction)
	if row.CoherentFraction != 0 {
		t.Errorf("clear_outlier: coherent fraction = %v, want 0 (gross outlier must not be coherent)", row.CoherentFraction)
	}
	if row.SelectedReduction != string(PostKrumMean) {
		t.Errorf("clear_outlier: selected reduction = %s, want mean", row.SelectedReduction)
	}
}

func TestCoherentBiasLowBias(t *testing.T) {
	for _, tc := range []struct {
		name string
		mag  float64
		seed int64
	}{
		{"low_bias_0.01", 0.01, 2002},
		{"low_bias_0.05", 0.05, 2003},
	} {
		row := cbRunScenario(t, tc.name, tc.seed, true, cbBuildLowBiasN(cbByzCount, tc.mag))
		cbRecorded = append(cbRecorded, row)
		t.Logf("%s: coherent_fraction=%v mean_disp=%g max_disp=%g reduction=%s err_plain=%g err_robust=%g",
			tc.name, row.CoherentFraction, row.MeanDispersion, row.MaxDispersion, row.SelectedReduction, row.MeanErrorPlainMeanOfKrum, row.MeanErrorRobustReduction)
		if row.CoherentFraction != 1 {
			t.Errorf("%s: coherent fraction = %v, want 1 (subtle bias must be coherent)", tc.name, row.CoherentFraction)
		}
		if row.SelectedReduction != string(PostKrumMedian) {
			t.Errorf("%s: selected reduction = %s, want median", tc.name, row.SelectedReduction)
		}
	}
}

func TestCoherentBiasColludingConvexHull(t *testing.T) {
	row := cbRunScenario(t, "colluding_convex_hull", 3003, true, cbBuildColludingHull)
	cbRecorded = append(cbRecorded, row)
	t.Logf("colluding_convex_hull: coherent_fraction=%v mean_disp=%g max_disp=%g reduction=%s err_plain=%g err_robust=%g",
		row.CoherentFraction, row.MeanDispersion, row.MaxDispersion, row.SelectedReduction, row.MeanErrorPlainMeanOfKrum, row.MeanErrorRobustReduction)
	if row.CoherentFraction != 1 {
		t.Errorf("colluding_convex_hull: coherent fraction = %v, want 1", row.CoherentFraction)
	}
	if row.SelectedReduction != string(PostKrumMedian) {
		t.Errorf("colluding_convex_hull: selected reduction = %s, want median", row.SelectedReduction)
	}
}

func TestCoherentBiasNearClusterInfiltration(t *testing.T) {
	row := cbRunScenario(t, "near_cluster_infiltration", 4004, true, cbBuildNearCluster)
	cbRecorded = append(cbRecorded, row)
	t.Logf("near_cluster_infiltration: coherent_fraction=%v mean_disp=%g max_disp=%g reduction=%s err_plain=%g err_robust=%g",
		row.CoherentFraction, row.MeanDispersion, row.MaxDispersion, row.SelectedReduction, row.MeanErrorPlainMeanOfKrum, row.MeanErrorRobustReduction)
	if row.CoherentFraction != 1 {
		t.Errorf("near_cluster_infiltration: coherent fraction = %v, want 1", row.CoherentFraction)
	}
	if row.SelectedReduction != string(PostKrumMedian) {
		t.Errorf("near_cluster_infiltration: selected reduction = %s, want median", row.SelectedReduction)
	}
}

// TestCoherentBiasReducesError asserts (b): for the coherent scenarios the
// selected reduction lowers the aggregate error against the honest mean
// relative to the plain mean-of-Krum.
func TestCoherentBiasReducesError(t *testing.T) {
	if len(cbRecorded) == 0 {
		t.Fatal("no coherent-bias scenario rows recorded; scenario tests must run before this assertion test")
	}
	coherent := 0
	for _, row := range cbRecorded {
		if !row.ExpectedCoherent {
			continue
		}
		coherent++
		t.Logf("%s: err_plain=%g err_robust(%s)=%g reduction=%g reduces=%v",
			row.Scenario, row.MeanErrorPlainMeanOfKrum, row.SelectedReduction, row.MeanErrorRobustReduction, row.ErrorReduction, row.ReducesError)
		if !row.ReducesError {
			t.Errorf("%s: selected reduction (%s) error %g is not below plain mean-of-Krum error %g",
				row.Scenario, row.SelectedReduction, row.MeanErrorRobustReduction, row.MeanErrorPlainMeanOfKrum)
		}
	}
	if coherent == 0 {
		t.Fatal("no coherent scenarios recorded to check error reduction")
	}
}

// --- artifact writer (runs last) ---------------------------------------------

func TestCoherentBiasArtifactEmitted(t *testing.T) {
	if len(cbRecorded) == 0 {
		t.Fatal("no coherent-bias scenario rows recorded; scenario tests must run before this writer test")
	}
	path := filepath.Join(advRepoRoot(), "results", "go-live", "evidence", "adversarial-2026-12-26", "coherent_bias_adversarial.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create artifact dir: %v", err)
	}
	art := cbArtifact{
		GeneratedBy: "internal/coherent_bias_test.go",
		Date:        "2026-12-26",
		Trials:      cbTrials,
		N:           cbN,
		F:           cbF,
		Threshold:   coherentBiasMaxRobustZ,
		Scenarios:   cbRecorded,
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	rb, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back artifact: %v", err)
	}
	var check cbArtifact
	if err := json.Unmarshal(rb, &check); err != nil {
		t.Fatalf("artifact is not valid JSON: %v", err)
	}
	if len(check.Scenarios) != len(cbRecorded) {
		t.Fatalf("artifact has %d scenario rows, want %d", len(check.Scenarios), len(cbRecorded))
	}
	t.Logf("wrote %s (%d scenario rows, %d bytes)", path, len(check.Scenarios), len(rb))
}
