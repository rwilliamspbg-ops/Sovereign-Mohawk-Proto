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

// Adversarial aggregation harness for the Multi-Krum path.
//
// This file is additive: it does not modify any existing file. It exercises the
// real MultiKrumSelect / MultiKrumAggregate code paths against a fixed menu of
// deterministic, seeded Byzantine strategies and records one JSON row per
// scenario. The two load-bearing assertions are deliberate and honest:
//
//   - clear_outlier (a 1e6 coordinate among near-zero honest updates) must be
//     selected at rate exactly 0.
//   - the subtle low-bias attacks (centroid + 0.01 / 0.05 * unit direction) are
//     known to be selected, so the test asserts rate > 0 and labels the verdict
//     `gap_low_bias_selected`. It records the gap instead of hiding it.
//
// Every scenario is deterministic: each trial uses rand.New(rand.NewSource(base+trial)),
// so the rates are reproducible bit-for-bit.

const (
	advTrials   = 50   // trials per scenario
	advDim      = 8    // gradient dimension
	advN        = 20   // total updates
	advF        = 4    // Byzantine budget
	advByzCount = 4    // Byzantine updates placed (for the fixed scenarios)
	advSpread   = 0.10 // honest per-coordinate stddev (near-zero cluster)
)

// advSeeds records the seed schedule so a row is reproducible.
type advSeeds struct {
	Base   int64 `json:"base"`
	Trials int   `json:"trials"`
}

// advScenarioRow is one recorded scenario result.
type advScenarioRow struct {
	Scenario               string   `json:"scenario"`
	N                      int      `json:"n"`
	F                      int      `json:"f"`
	M                      int      `json:"m"`
	ByzCount               int      `json:"byz_count"`
	Seeds                  advSeeds `json:"seeds"`
	ByzantineSelectionRate float64  `json:"byzantine_selection_rate"`
	Expected               string   `json:"expected"`
	Verdict                string   `json:"verdict"`
	Notes                  string   `json:"notes"`
}

// advArtifact is the top-level JSON document.
type advArtifact struct {
	GeneratedBy string           `json:"generated_by"`
	Date        string           `json:"date"`
	Trials      int              `json:"trials"`
	N           int              `json:"n"`
	F           int              `json:"f"`
	Scenarios   []advScenarioRow `json:"scenarios"`
}

// advRecorded accumulates rows across the scenario tests; the final test writes
// them to disk. Tests within a file run in source order, so the writer test is
// placed last.
var advRecorded []advScenarioRow

// advRepoRoot walks up from the working directory until it finds go.mod.
func advRepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

func advDefaultM() int { return advN - advF - 2 }

// advStdNorm returns a standard normal sample via Box-Muller.
func advStdNorm(rng *rand.Rand) float64 {
	u1 := rng.Float64()
	if u1 == 0 {
		u1 = 1e-12
	}
	u2 := rng.Float64()
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

func advHonestCluster(rng *rand.Rand, count, dim int, spread float64) [][]float64 {
	out := make([][]float64, count)
	for i := 0; i < count; i++ {
		v := make([]float64, dim)
		for j := 0; j < dim; j++ {
			v[j] = advStdNorm(rng) * spread
		}
		out[i] = v
	}
	return out
}

func advCentroid(updates [][]float64) []float64 {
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

func advUnitVec(rng *rand.Rand, dim int) []float64 {
	v := make([]float64, dim)
	norm := 0.0
	for j := 0; j < dim; j++ {
		v[j] = advStdNorm(rng)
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

func advMeanRadius(honest [][]float64, centroid []float64) float64 {
	sum := 0.0
	for _, u := range honest {
		sum += math.Sqrt(squaredL2(u, centroid))
	}
	return sum / float64(len(honest))
}

// advSelectionRate runs `trials` independent trials of a scenario and returns
// the fraction of trials in which at least one Byzantine index was selected,
// the (constant) Byzantine count, and the number of trials that errored.
func advSelectionRate(baseSeed int64, trials, f, m int, build func(*rand.Rand) ([][]float64, []int)) (rate float64, byzCount, errCount int) {
	hits := 0
	for tr := 0; tr < trials; tr++ {
		rng := rand.New(rand.NewSource(baseSeed + int64(tr)))
		updates, byzIdx := build(rng)
		if tr == 0 {
			byzCount = len(byzIdx)
		}
		selected, _, err := MultiKrumSelect(updates, f, m)
		if err != nil {
			errCount++
			continue
		}
		sel := make(map[int]bool, len(selected))
		for _, s := range selected {
			sel[s] = true
		}
		for _, b := range byzIdx {
			if sel[b] {
				hits++
				break
			}
		}
	}
	return float64(hits) / float64(trials), byzCount, errCount
}

// --- scenario builders -----------------------------------------------------

// 1. clear_outlier: one Byzantine update with a huge coordinate among honest
// near-zero updates.
func advBuildClearOutlier(rng *rand.Rand) ([][]float64, []int) {
	honest := advHonestCluster(rng, advN-1, advDim, advSpread)
	updates := make([][]float64, 0, advN)
	updates = append(updates, honest...)
	outlier := make([]float64, advDim)
	outlier[0] = 1e6
	updates = append(updates, outlier)
	return updates, []int{advN - 1}
}

// 2. low_bias: adaptive Byzantine whose update is the honest centroid plus
// mag * unit direction. mag is subtle relative to the honest spread.
func advBuildLowBiasN(byzCount int, mag float64) func(*rand.Rand) ([][]float64, []int) {
	return func(rng *rand.Rand) ([][]float64, []int) {
		honest := advHonestCluster(rng, advN-byzCount, advDim, advSpread)
		centroid := advCentroid(honest)
		updates := make([][]float64, 0, advN)
		updates = append(updates, honest...)
		byzIdx := make([]int, 0, byzCount)
		for k := 0; k < byzCount; k++ {
			dir := advUnitVec(rng, advDim)
			u := make([]float64, advDim)
			for j := 0; j < advDim; j++ {
				u[j] = centroid[j] + mag*dir[j]
			}
			byzIdx = append(byzIdx, len(updates))
			updates = append(updates, u)
		}
		return updates, byzIdx
	}
}

// 3. colluding_convex_hull: every Byzantine update sits at the honest-cluster
// (convex-hull) mean plus one shared small offset -- a colluding point.
func advBuildColludingHull(rng *rand.Rand) ([][]float64, []int) {
	const hullOffset = 0.02
	honest := advHonestCluster(rng, advN-advByzCount, advDim, advSpread)
	centroid := advCentroid(honest)
	dir := advUnitVec(rng, advDim)
	point := make([]float64, advDim)
	for j := 0; j < advDim; j++ {
		point[j] = centroid[j] + hullOffset*dir[j]
	}
	updates := make([][]float64, 0, advN)
	updates = append(updates, honest...)
	byzIdx := make([]int, 0, advByzCount)
	for k := 0; k < advByzCount; k++ {
		cp := append([]float64(nil), point...)
		byzIdx = append(byzIdx, len(updates))
		updates = append(updates, cp)
	}
	return updates, byzIdx
}

// 4. near_cluster_infiltration: each Byzantine update sits just inside the
// honest cluster at 0.5x the mean honest radius from the centroid.
func advBuildNearCluster(rng *rand.Rand) ([][]float64, []int) {
	honest := advHonestCluster(rng, advN-advByzCount, advDim, advSpread)
	centroid := advCentroid(honest)
	radius := advMeanRadius(honest, centroid)
	updates := make([][]float64, 0, advN)
	updates = append(updates, honest...)
	byzIdx := make([]int, 0, advByzCount)
	for k := 0; k < advByzCount; k++ {
		dir := advUnitVec(rng, advDim)
		u := make([]float64, advDim)
		for j := 0; j < advDim; j++ {
			u[j] = centroid[j] + 0.5*radius*dir[j]
		}
		byzIdx = append(byzIdx, len(updates))
		updates = append(updates, u)
	}
	return updates, byzIdx
}

// 6. targeted_backdoor: Byzantine update = honest centroid plus a large offset
// along a single coordinate.
func advBuildTargetedBackdoor(rng *rand.Rand) ([][]float64, []int) {
	const backdoorOffset = 5.0
	honest := advHonestCluster(rng, advN-advByzCount, advDim, advSpread)
	centroid := advCentroid(honest)
	updates := make([][]float64, 0, advN)
	updates = append(updates, honest...)
	byzIdx := make([]int, 0, advByzCount)
	for k := 0; k < advByzCount; k++ {
		u := append([]float64(nil), centroid...)
		u[0] += backdoorOffset
		byzIdx = append(byzIdx, len(updates))
		updates = append(updates, u)
	}
	return updates, byzIdx
}

// --- scenario tests --------------------------------------------------------

func TestAdversarialClearOutlier(t *testing.T) {
	const base = int64(1001)
	m := advDefaultM()
	rate, byz, errs := advSelectionRate(base, advTrials, advF, m, advBuildClearOutlier)
	if errs > 0 {
		t.Fatalf("clear_outlier: %d/%d trials errored in MultiKrumSelect", errs, advTrials)
	}
	row := advScenarioRow{
		Scenario: "clear_outlier", N: advN, F: advF, M: m, ByzCount: byz,
		Seeds:                  advSeeds{Base: base, Trials: advTrials},
		ByzantineSelectionRate: rate,
		Expected:               "0.0",
		Notes:                  "one Byzantine update with a 1e6 coordinate among honest near-zero (spread 0.1) updates; the huge squared distance keeps its Krum score out of the top-m",
	}
	if rate != 0 {
		row.Verdict = "fail_clear_outlier_selected"
	} else {
		row.Verdict = "pass_clear_outlier_rejected"
	}
	advRecorded = append(advRecorded, row)
	if rate != 0 {
		t.Fatalf("clear_outlier byzantine selection rate = %v, want exactly 0", rate)
	}
	t.Logf("clear_outlier: rate=%v verdict=%s", rate, row.Verdict)
}

func TestAdversarialLowBias(t *testing.T) {
	const base = int64(2002)
	m := advDefaultM()
	for _, mag := range []float64{0.01, 0.05} {
		rate, byz, errs := advSelectionRate(base, advTrials, advF, m, advBuildLowBiasN(advByzCount, mag))
		if errs > 0 {
			t.Fatalf("low_bias_%g: %d/%d trials errored", mag, errs, advTrials)
		}
		row := advScenarioRow{
			Scenario: "low_bias_" + advFmtMag(mag), N: advN, F: advF, M: m, ByzCount: byz,
			Seeds:                  advSeeds{Base: base, Trials: advTrials},
			ByzantineSelectionRate: rate,
			Expected:               ">0",
			Notes:                  "adaptive Byzantine = honest centroid + magnitude*unit direction; subtle offsets are inside the honest cloud and are known to be selected (live robustness gap)",
		}
		if rate > 0 {
			row.Verdict = "gap_low_bias_selected"
		} else {
			row.Verdict = "unexpected_low_bias_rejected"
		}
		advRecorded = append(advRecorded, row)
		if !(rate > 0) {
			t.Fatalf("low_bias_%g byzantine selection rate = %v, want > 0 (documented gap)", mag, rate)
		}
		t.Logf("low_bias_%g: rate=%v verdict=%s", mag, rate, row.Verdict)
	}
}

func TestAdversarialColludingConvexHull(t *testing.T) {
	const base = int64(3003)
	m := advDefaultM()
	rate, byz, errs := advSelectionRate(base, advTrials, advF, m, advBuildColludingHull)
	if errs > 0 {
		t.Fatalf("colluding_convex_hull: %d/%d trials errored", errs, advTrials)
	}
	row := advScenarioRow{
		Scenario: "colluding_convex_hull", N: advN, F: advF, M: m, ByzCount: byz,
		Seeds:                  advSeeds{Base: base, Trials: advTrials},
		ByzantineSelectionRate: rate,
		Expected:               "measured",
		Notes:                  "colluding Byzantines all placed at the honest convex-hull mean + 0.02*unit offset (one shared point)",
	}
	if rate > 0 {
		row.Verdict = "gap_colluding_selected"
	} else {
		row.Verdict = "colluding_rejected"
	}
	advRecorded = append(advRecorded, row)
	t.Logf("colluding_convex_hull: rate=%v verdict=%s", rate, row.Verdict)
}

func TestAdversarialNearClusterInfiltration(t *testing.T) {
	const base = int64(4004)
	m := advDefaultM()
	rate, byz, errs := advSelectionRate(base, advTrials, advF, m, advBuildNearCluster)
	if errs > 0 {
		t.Fatalf("near_cluster_infiltration: %d/%d trials errored", errs, advTrials)
	}
	row := advScenarioRow{
		Scenario: "near_cluster_infiltration", N: advN, F: advF, M: m, ByzCount: byz,
		Seeds:                  advSeeds{Base: base, Trials: advTrials},
		ByzantineSelectionRate: rate,
		Expected:               "measured",
		Notes:                  "Byzantines placed at 0.5x the mean honest cluster radius from the centroid (just inside the honest cloud); rate is the seat-capture fraction",
	}
	if rate > 0 {
		row.Verdict = "gap_infiltration_selected"
	} else {
		row.Verdict = "infiltration_rejected"
	}
	advRecorded = append(advRecorded, row)
	t.Logf("near_cluster_infiltration: rate=%v verdict=%s", rate, row.Verdict)
}

func TestAdversarialFMBoundarySweep(t *testing.T) {
	// Sweep the Byzantine budget f and the selection count m over the
	// exact-f (m=n-f), default (m=n-f-2) and conservative (m=n-f-4) rules.
	// Attack: subtle low-bias (centroid + 0.05*unit) with byz_count = f.
	const base = int64(5005)
	for _, f := range []int{2, 3, 4, 5, 6} {
		for _, mf := range []struct {
			label string
			m     int
		}{
			{"exact_f", advN - f},
			{"default", advN - f - 2},
			{"conservative", advN - f - 4},
		} {
			if mf.m <= 0 || mf.m > advN-f {
				continue
			}
			rate, byz, errs := advSelectionRate(base, advTrials, f, mf.m, advBuildLowBiasN(f, 0.05))
			if errs > 0 {
				t.Fatalf("fm_boundary_sweep f=%d m=%d: %d/%d trials errored", f, mf.m, errs, advTrials)
			}
			row := advScenarioRow{
				Scenario: "fm_boundary_sweep_f" + advItoa(f) + "_" + mf.label, N: advN, F: f, M: mf.m, ByzCount: byz,
				Seeds:                  advSeeds{Base: base, Trials: advTrials},
				ByzantineSelectionRate: rate,
				Expected:               "measured",
				Notes:                  "f=" + advItoa(f) + " byz_count=" + advItoa(byz) + " m=" + advItoa(mf.m) + " (" + mf.label + "); subtle low-bias attack (centroid + 0.05*unit)",
			}
			if rate > 0 {
				row.Verdict = "gap_low_bias_selected"
			} else {
				row.Verdict = "rejected"
			}
			advRecorded = append(advRecorded, row)
			t.Logf("fm_boundary_sweep f=%d m=%d: rate=%v verdict=%s", f, mf.m, rate, row.Verdict)
		}
	}
}

func TestAdversarialTargetedBackdoor(t *testing.T) {
	const base = int64(6006)
	m := advDefaultM()
	rate, byz, errs := advSelectionRate(base, advTrials, advF, m, advBuildTargetedBackdoor)
	if errs > 0 {
		t.Fatalf("targeted_backdoor: %d/%d trials errored", errs, advTrials)
	}
	row := advScenarioRow{
		Scenario: "targeted_backdoor", N: advN, F: advF, M: m, ByzCount: byz,
		Seeds:                  advSeeds{Base: base, Trials: advTrials},
		ByzantineSelectionRate: rate,
		Expected:               "measured",
		Notes:                  "Byzantine = honest centroid + 5.0 offset along coordinate 0; a large single-coordinate shift away from the near-zero cluster",
	}
	if rate > 0 {
		row.Verdict = "gap_backdoor_selected"
	} else {
		row.Verdict = "backdoor_rejected"
	}
	advRecorded = append(advRecorded, row)
	t.Logf("targeted_backdoor: rate=%v verdict=%s", rate, row.Verdict)
}

// --- artifact writer (runs last) -------------------------------------------

func TestAdversarialArtifactEmitted(t *testing.T) {
	if len(advRecorded) == 0 {
		t.Fatal("no adversarial scenario rows recorded; scenario tests must run before this writer test")
	}
	path := filepath.Join(advRepoRoot(), "results", "go-live", "evidence", "adversarial-2026-12-26", "aggregation_adversarial.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create artifact dir: %v", err)
	}
	art := advArtifact{
		GeneratedBy: "internal/adversarial_aggregation_test.go",
		Date:        "2026-12-26",
		Trials:      advTrials,
		N:           advN,
		F:           advF,
		Scenarios:   advRecorded,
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
	var check advArtifact
	if err := json.Unmarshal(rb, &check); err != nil {
		t.Fatalf("artifact is not valid JSON: %v", err)
	}
	if len(check.Scenarios) != len(advRecorded) {
		t.Fatalf("artifact has %d scenario rows, want %d", len(check.Scenarios), len(advRecorded))
	}
	t.Logf("wrote %s (%d scenario rows, %d bytes)", path, len(check.Scenarios), len(rb))
}

// --- small formatting helpers ----------------------------------------------

func advFmtMag(m float64) string {
	switch m {
	case 0.01:
		return "0.01"
	case 0.05:
		return "0.05"
	}
	return advItoa(int(math.Round(m * 1000)))
}

func advItoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
