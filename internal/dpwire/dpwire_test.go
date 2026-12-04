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

package dpwire

import (
	"context"
	"errors"
	"math"
	"sync"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
)

// zeroReader makes GaussianNoise return exact zeros: unitOpenInterval maps a
// zero byte to 1, so the Box-Muller radius is zero. It is a test-only
// deterministic source for arithmetic tests and must never be used in
// production.
type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 0
	}
	return len(p), nil
}

func meanConfig() Config {
	return Config{
		Dimension:       3,
		ClipNorm:        1,
		Participation:   4,
		Adjacency:       dpmechanism.AdjacencyReplaceOne,
		NoiseMultiplier: 1,
		Rand:            zeroReader{},
	}
}

func closeEnough(got, want, tol float64) bool {
	return math.Abs(got-want) <= tol
}

func TestAggregateDPMeanClipsAndDividesByFixedParticipation(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	updates := [][]float64{
		{3, 0, 0},
		{0, 0, 0},
		{0, 4, 0},
		{0, 0, 0},
	}

	res, err := AggregateDP(context.Background(), ledger, cfg, updates)
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	want := []float64{0.25, 0.25, 0}
	for i := range want {
		if !closeEnough(res.Vector[i], want[i], 1e-12) {
			t.Fatalf("vector[%d] = %v, want %v", i, res.Vector[i], want[i])
		}
	}
	if !closeEnough(res.Sensitivity, 0.5, 1e-15) {
		t.Errorf("sensitivity = %v, want 0.5 (2C/n)", res.Sensitivity)
	}
	if res.InputCount != 4 || res.Participation != 4 || res.ClippedCount != 2 {
		t.Errorf("counts = input %d participation %d clipped %d, want 4/4/2",
			res.InputCount, res.Participation, res.ClippedCount)
	}
	if res.Rate != 1 || res.Selection != string(SelectionNone) {
		t.Errorf("rate/selection = %v/%q, want 1/none", res.Rate, res.Selection)
	}
	// RDP = alpha/(2*noiseMultiplier^2) because sigma = noiseMultiplier*sensitivity.
	const rdp = 5.0
	if !closeEnough(res.RDP, rdp, 1e-12) {
		t.Errorf("RDP = %v, want %v", res.RDP, rdp)
	}
	conversion := math.Log(1/1e-5) / 9
	if !closeEnough(res.Epsilon, rdp+conversion, 1e-9) {
		t.Errorf("epsilon = %v, want %v", res.Epsilon, rdp+conversion)
	}

	snap, err := ledger.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.Steps != 1 || snap.RecordCount != 1 {
		t.Errorf("ledger steps/records = %d/%d, want 1/1", snap.Steps, snap.RecordCount)
	}
	records := ledger.Records()
	if len(records) != 1 {
		t.Fatalf("records = %d, want 1", len(records))
	}
	if records[0].Seq != 1 || !closeEnough(records[0].RDP, rdp, 1e-12) {
		t.Errorf("record = %+v, want seq 1 RDP %v", records[0], rdp)
	}
	if records[0].Sensitivity != res.Sensitivity || records[0].InputCount != 4 || records[0].ClippedCount != 2 {
		t.Errorf("record metadata = %+v", records[0])
	}
}

func TestAggregateDPAddRemoveSensitivity(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	cfg.Adjacency = dpmechanism.AdjacencyAddRemove

	res, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	if !closeEnough(res.Sensitivity, 0.25, 1e-15) {
		t.Errorf("sensitivity = %v, want 0.25 (C/n)", res.Sensitivity)
	}
	// RDP = alpha * (C/n)^2 / (2*(sigmaMult*C/n)^2) = alpha/2.
	if !closeEnough(res.RDP, 5, 1e-12) {
		t.Errorf("RDP = %v, want 5", res.RDP)
	}
}

func TestAggregateDPFewerUpdatesUseFixedDenominator(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	updates := [][]float64{{4, 0, 0}, {0, 0, 0}}

	res, err := AggregateDP(context.Background(), ledger, cfg, updates)
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	// Only one nonzero update after clipping, divided by the fixed roster 4.
	if !closeEnough(res.Vector[0], 0.25, 1e-12) {
		t.Errorf("vector[0] = %v, want 0.25 (one update over fixed n=4)", res.Vector[0])
	}
	if res.InputCount != 2 {
		t.Errorf("InputCount = %d, want 2", res.InputCount)
	}
	if !closeEnough(res.Sensitivity, 0.5, 1e-15) {
		t.Errorf("sensitivity = %v, want 0.5 even with 2 of 4 slots", res.Sensitivity)
	}
	if res.ClippedCount != 1 {
		t.Errorf("ClippedCount = %d, want 1", res.ClippedCount)
	}
}

func TestAggregateDPRejectsMoreThanParticipation(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	updates := make([][]float64, 5)
	for i := range updates {
		updates[i] = []float64{1, 0, 0}
	}
	_, err = AggregateDP(context.Background(), ledger, meanConfig(), updates)
	if err == nil {
		t.Fatal("expected an error for more updates than the fixed roster")
	}
	snap, _ := ledger.Snapshot()
	if snap.Steps != 0 || len(ledger.Records()) != 0 {
		t.Errorf("rejected release consumed budget: steps=%d records=%d", snap.Steps, len(ledger.Records()))
	}
}

func TestAggregateDPRejectsDataDependentSelection(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	cfg.Selection = SelectionMultiKrum

	_, err = AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 1, 0}})
	if !errors.Is(err, ErrDataDependentSelection) {
		t.Fatalf("error = %v, want ErrDataDependentSelection", err)
	}
	snap, _ := ledger.Snapshot()
	if snap.Steps != 0 {
		t.Errorf("rejected selection consumed budget: steps=%d", snap.Steps)
	}
}

func TestAggregateDPBudgetFailClosed(t *testing.T) {
	const (
		delta = 1e-5
		alpha = 10.0
		rdp   = 5.0 // alpha/(2*noiseMultiplier^2)
	)
	conversionValue := math.Log(1/delta) / (alpha - 1)
	// Enough for one step (projected rdp+conversion) but not two.
	ledger, err := NewAccountantLedger(LedgerConfig{
		MaxEpsilon: conversionValue + 1.5*rdp,
		Delta:      delta,
		Alpha:      alpha,
	})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()

	if _, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}); err != nil {
		t.Fatalf("first release: %v", err)
	}
	_, err = AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}})
	if !errors.Is(err, ErrBudgetExhausted) {
		t.Fatalf("second release error = %v, want ErrBudgetExhausted", err)
	}
	if got := len(ledger.Records()); got != 1 {
		t.Errorf("records = %d after a rejected release, want 1", got)
	}
	snap, _ := ledger.Snapshot()
	if snap.Steps != 1 {
		t.Errorf("steps = %d after a rejected release, want 1", snap.Steps)
	}
}

func TestAggregateDPNoDoubleCountingAndOneRecordPerRelease(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 1000, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	updates := [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}

	res, err := AggregateDP(context.Background(), ledger, cfg, updates)
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	if len(ledger.Records()) != 1 || res.Steps != 1 {
		t.Fatalf("records/steps = %d/%d after one release, want 1/1", len(ledger.Records()), res.Steps)
	}

	// Direct mechanism: the same sensitivity, noise multiplier, delta, and
	// order, recorded once. The ledger must match it exactly, not double it.
	sens := res.Sensitivity
	sigma := res.NoiseMultiplier * sens
	direct, err := dpmechanism.NewAccountant(1000, 1e-5, 10)
	if err != nil {
		t.Fatalf("direct accountant: %v", err)
	}
	sg, err := dpmechanism.NewSampledGaussian(sens, sigma, 1e-5, 1)
	if err != nil {
		t.Fatalf("NewSampledGaussian: %v", err)
	}
	if err := direct.Record(sg); err != nil {
		t.Fatalf("direct record: %v", err)
	}
	if !closeEnough(res.Epsilon, direct.Epsilon(), 1e-9) {
		t.Errorf("ledger epsilon %v != direct accountant epsilon %v (double counting?)", res.Epsilon, direct.Epsilon())
	}

	// Sequential composition of two identical steps.
	second, err := AggregateDP(context.Background(), ledger, cfg, updates)
	if err != nil {
		t.Fatalf("third AggregateDP: %v", err)
	}
	// Sequential composition of two identical steps, not a product or a
	// fourth of the budget.
	if !closeEnough(second.Epsilon, 2*res.RDP+conversionTerm(10, 1e-5), 1e-9) {
		t.Errorf("two-step epsilon %v != 2*RDP + conversion %v", second.Epsilon, 2*res.RDP+conversionTerm(10, 1e-5))
	}
	if len(ledger.Records()) != 2 {
		t.Errorf("records = %d after two releases, want 2", len(ledger.Records()))
	}
}

func conversionTerm(alpha, delta float64) float64 {
	return math.Log(1/delta) / (alpha - 1)
}

// The curator pre-sampled a 2-of-4 subset independently of the update
// values; ReleaseWithDP does not sample. Passing the full roster here
// would record a sampled-Gaussian RDP for a full-roster release.
func TestAggregateDPSampledGaussianRateUsesPreSampledSubset(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	cfg.Rate = 0.5

	res, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 1, 0}})
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	if res.Rate != 0.5 {
		t.Errorf("Rate = %v, want 0.5", res.Rate)
	}
	sigma := res.NoiseMultiplier * res.Sensitivity
	want, err := dpmechanism.NewSampledGaussian(res.Sensitivity, sigma, 1e-5, 0.5)
	if err != nil {
		t.Fatalf("NewSampledGaussian: %v", err)
	}
	rdp, err := want.RDP(10)
	if err != nil {
		t.Fatalf("RDP: %v", err)
	}
	if !closeEnough(res.RDP, rdp, 1e-12) {
		t.Errorf("RDP = %v, want sampled-Gaussian RDP %v", res.RDP, rdp)
	}
	if res.RDP >= 5 {
		t.Errorf("sampled RDP %v is not below the unamplified Gaussian RDP 5", res.RDP)
	}
	if got := ledger.Records()[0].RDP; !closeEnough(got, rdp, 1e-12) {
		t.Errorf("record RDP = %v, want %v", got, rdp)
	}
}

func TestAggregateDPRejectsInvalidConfig(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	valid := meanConfig()
	cases := map[string]func(*Config){
		"dimension":     func(c *Config) { c.Dimension = 0 },
		"clip norm":     func(c *Config) { c.ClipNorm = 0 },
		"participation": func(c *Config) { c.Participation = 0 },
		"noise":         func(c *Config) { c.NoiseMultiplier = 0 },
		"rate":          func(c *Config) { c.Rate = 2 },
		"sensitivity":   func(c *Config) { c.Sensitivity = -1 },
		"mode":          func(c *Config) { c.ReleaseMode = "bogus" },
		"selection":     func(c *Config) { c.Selection = SelectionMultiKrum },
		"nan clip":      func(c *Config) { c.ClipNorm = math.NaN() },
		"inf noise":     func(c *Config) { c.NoiseMultiplier = math.Inf(1) },
		"nan rate":      func(c *Config) { c.Rate = math.NaN() },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := valid
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatalf("Validate accepted invalid config %+v", cfg)
			}
			if _, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}}); err == nil {
				t.Fatalf("AggregateDP accepted invalid config")
			}
		})
	}
}

func TestAggregateDPRejectsBadInputs(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()

	bad := map[string][][]float64{
		"empty":        {},
		"dimension":    {{1, 0}},
		"nan":          {{math.NaN(), 0, 0}},
		"inf":          {{0, math.Inf(1), 0}},
		"negative inf": {{0, 0, math.Inf(-1)}},
	}
	for name, updates := range bad {
		t.Run(name, func(t *testing.T) {
			if _, err := AggregateDP(context.Background(), ledger, cfg, updates); err == nil {
				t.Fatalf("AggregateDP accepted invalid updates %v", updates)
			}
		})
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 0 {
		t.Errorf("invalid releases consumed budget: steps=%d", snap.Steps)
	}
}

func TestAggregateDPSumModeSensitivity(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	cfg.ReleaseMode = ReleaseSum
	cfg.Participation = 4 // metadata only; the sum has no denominator

	res, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{3, 0, 0}, {0, 4, 0}})
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	if !closeEnough(res.Sensitivity, 2, 1e-15) {
		t.Errorf("sensitivity = %v, want 2 (2C for the sum)", res.Sensitivity)
	}
	// Clipped updates are [1,0] and [0,1]; the zero-noise sum is [1,1].
	if !closeEnough(res.Vector[0], 1, 1e-12) || !closeEnough(res.Vector[1], 1, 1e-12) {
		t.Errorf("vector = %v, want [1 1]", res.Vector)
	}
	// RDP = alpha*(2C)^2/(2*(noiseMult*2C)^2) = alpha/2.
	if !closeEnough(res.RDP, 5, 1e-12) {
		t.Errorf("RDP = %v, want 5", res.RDP)
	}
}

func TestAggregateDPExplicitSensitivityIsTrusted(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	cfg.Sensitivity = 0.125 // 1/4 of the derived 0.5: the integrator's responsibility

	res, err := AggregateDP(context.Background(), ledger, cfg, [][]float64{{1, 0, 0}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0}})
	if err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	if !closeEnough(res.Sensitivity, 0.125, 1e-15) {
		t.Errorf("sensitivity = %v, want the explicit 0.125", res.Sensitivity)
	}
	// RDP = alpha*sens^2/(2*(noiseMult*sens)^2) = alpha/2 regardless of sens.
	if !closeEnough(res.RDP, 5, 1e-12) {
		t.Errorf("RDP = %v, want 5", res.RDP)
	}
}

func TestAggregateDPRejectsNilLedger(t *testing.T) {
	cfg := meanConfig()
	if _, err := NewReleaser(cfg, nil); err == nil {
		t.Fatal("NewReleaser accepted a nil ledger")
	}
}

func TestAggregateDPDoesNotMutateInputs(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	updates := [][]float64{{3, 0, 0}, {0, 4, 0}, {0, 0, 0}, {0, 0, 0}}
	before := make([][]float64, len(updates))
	for i := range updates {
		before[i] = append([]float64(nil), updates[i]...)
	}
	if _, err := AggregateDP(context.Background(), ledger, meanConfig(), updates); err != nil {
		t.Fatalf("AggregateDP: %v", err)
	}
	for i := range updates {
		for j := range updates[i] {
			if updates[i][j] != before[i][j] {
				t.Fatalf("input %d[%d] changed from %v to %v", i, j, before[i][j], updates[i][j])
			}
		}
	}
}

func TestAggregateDPConcurrentReleases(t *testing.T) {
	const (
		goroutines = 20
		alpha      = 10.0
		rdp        = 5.0
		delta      = 1e-5
	)
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 1000, Delta: delta, Alpha: alpha})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	updates := [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}

	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := AggregateDP(context.Background(), ledger, cfg, updates); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent release: %v", err)
	}

	snap, err := ledger.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.Steps != goroutines || len(ledger.Records()) != goroutines {
		t.Fatalf("steps/records = %d/%d, want %d/%d", snap.Steps, len(ledger.Records()), goroutines, goroutines)
	}
	wantEpsilon := goroutines*rdp + conversionTerm(alpha, delta)
	if !closeEnough(snap.Epsilon, wantEpsilon, 1e-9) {
		t.Errorf("epsilon = %v, want %v (lost or double-counted steps?)", snap.Epsilon, wantEpsilon)
	}
	records := ledger.Records()
	seen := make(map[int64]bool, goroutines)
	for _, rec := range records {
		if seen[rec.Seq] {
			t.Fatalf("duplicate record sequence %d", rec.Seq)
		}
		seen[rec.Seq] = true
	}
}

func TestAggregateDPContextCanceled(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := AggregateDP(ctx, ledger, meanConfig(), [][]float64{{1, 0, 0}}); err == nil {
		t.Fatal("AggregateDP accepted a canceled context")
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 0 {
		t.Errorf("canceled release consumed budget: steps=%d", snap.Steps)
	}
}

func TestAccountantLedgerPrecheckDoesNotConsumeBudget(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	step := Step{
		Sensitivity:     0.5,
		NoiseMultiplier: 1,
		Rate:            1,
		Participation:   4,
		InputCount:      4,
		ClippedCount:    0,
		Adjacency:       "replace-one",
		Selection:       string(SelectionNone),
	}
	check, err := ledger.Precheck(step)
	if err != nil {
		t.Fatalf("Precheck: %v", err)
	}
	if !check.Allowed {
		t.Fatalf("Precheck denied an affordable step: %+v", check)
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 0 || len(ledger.Records()) != 0 {
		t.Fatalf("Precheck mutated the ledger: %+v", snap)
	}
	if _, err := ledger.Record(step); err != nil {
		t.Fatalf("Record after allowed Precheck: %v", err)
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 1 {
		t.Fatalf("steps = %d after Record, want 1", snap.Steps)
	}
}

func TestAccountantLedgerRejectsDataDependentStep(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	step := Step{
		Sensitivity:     0.5,
		NoiseMultiplier: 1,
		Rate:            1,
		Participation:   4,
		InputCount:      4,
		Selection:       string(SelectionMultiKrum),
	}
	if _, err := ledger.Record(step); !errors.Is(err, ErrDataDependentSelection) {
		t.Fatalf("Record error = %v, want ErrDataDependentSelection", err)
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 0 {
		t.Errorf("rejected step consumed budget: steps=%d", snap.Steps)
	}
}

func TestAccountantLedgerMaxRecordsFailsClosed(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 1000, Delta: 1e-5, MaxRecords: 1})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	cfg := meanConfig()
	updates := [][]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0, 0, 0}}
	if _, err := AggregateDP(context.Background(), ledger, cfg, updates); err != nil {
		t.Fatalf("first release: %v", err)
	}
	_, err = AggregateDP(context.Background(), ledger, cfg, updates)
	if !errors.Is(err, ErrLedgerFull) {
		t.Fatalf("second release error = %v, want ErrLedgerFull", err)
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 1 {
		t.Errorf("steps = %d after ErrLedgerFull, want 1", snap.Steps)
	}
}

func TestAccountantLedgerRejectsInvalidStep(t *testing.T) {
	ledger, err := NewAccountantLedger(LedgerConfig{MaxEpsilon: 100, Delta: 1e-5})
	if err != nil {
		t.Fatalf("NewAccountantLedger: %v", err)
	}
	base := Step{
		Sensitivity:     0.5,
		NoiseMultiplier: 1,
		Rate:            1,
		Participation:   4,
		InputCount:      4,
	}
	cases := map[string]func(*Step){
		"zero sensitivity":   func(s *Step) { s.Sensitivity = 0 },
		"zero noise":         func(s *Step) { s.NoiseMultiplier = 0 },
		"bad rate":           func(s *Step) { s.Rate = 2 },
		"zero participation": func(s *Step) { s.Participation = 0 },
		"zero inputs":        func(s *Step) { s.InputCount = 0 },
		"clipped too many":   func(s *Step) { s.ClippedCount = 5 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			step := base
			mutate(&step)
			if _, err := ledger.Record(step); err == nil {
				t.Fatalf("Record accepted invalid step %+v", step)
			}
		})
	}
	if snap, _ := ledger.Snapshot(); snap.Steps != 0 {
		t.Errorf("invalid steps consumed budget: steps=%d", snap.Steps)
	}
}
