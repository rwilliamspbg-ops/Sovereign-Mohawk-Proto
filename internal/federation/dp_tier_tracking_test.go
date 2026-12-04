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

package federation

import (
	"context"
	"math"
	"testing"
	"time"
)

func TestNewDPTierTrackerStartsAtZero(t *testing.T) {
	tracker := NewDPTierTracker(2.0, 1e-7)

	if got := tracker.GetGlobalEpsilon(); got != 0 {
		t.Errorf("global epsilon = %v, want 0", got)
	}
	if got := tracker.GetTierEpsilon("regional-1"); got != 0 {
		t.Errorf("unseen tier epsilon = %v, want 0", got)
	}

	stats := tracker.GetGlobalStats()
	if stats["total_aggregations"].(int64) != 0 {
		t.Errorf("total_aggregations = %v, want 0", stats["total_aggregations"])
	}
	if stats["budget_exhausted"].(bool) {
		t.Error("budget should not be exhausted at construction")
	}
}

// The tracker's configured global budget must be the limit it actually
// enforces. With sensitivity 1 and noise 5, the first sampled-Gaussian step
// is 1.99 epsilon at delta=1e-7; the second exceeds a 2.0 budget.
func TestRecordAggregationEnforcesConfiguredGlobalBudget(t *testing.T) {
	tracker := NewDPTierTracker(2.0, 1e-7)

	if err := tracker.RecordAggregation("regional-1", 1, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("first RecordAggregation: %v", err)
	}
	if err := tracker.RecordAggregation("regional-1", 1, 1.0, 5.0, 1.0); err == nil {
		t.Fatal("expected the second aggregation to exhaust the configured 2.0 budget")
	}

	stats := tracker.GetGlobalStats()
	if !stats["budget_exhausted"].(bool) {
		t.Error("budget_exhausted should be set in stats")
	}
	if stats["total_aggregations"].(int64) != 1 {
		t.Errorf("total_aggregations = %v, want 1 (the rejected step must not count)", stats["total_aggregations"])
	}
	if err := tracker.RecordAggregation("regional-1", 1, 1.0, 5.0, 1.0); err == nil {
		t.Error("expected subsequent aggregations to be refused after exhaustion")
	}
}

func TestRecordAggregationAccumulatesEpsilon(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)

	if err := tracker.RecordAggregation("regional-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("RecordAggregation: %v", err)
	}

	first := tracker.GetTierEpsilon("regional-1")
	if first <= 0 {
		t.Fatalf("tier epsilon = %v, want > 0", first)
	}

	if err := tracker.RecordAggregation("regional-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("second RecordAggregation: %v", err)
	}
	second := tracker.GetTierEpsilon("regional-1")
	if second <= first {
		t.Errorf("epsilon did not accumulate: first = %v, second = %v", first, second)
	}

	stats := tracker.GetGlobalStats()
	if stats["total_aggregations"].(int64) != 2 {
		t.Errorf("total_aggregations = %v, want 2", stats["total_aggregations"])
	}
}

func TestRecordAggregationPerTierIsolation(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)

	if err := tracker.RecordAggregation("regional-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("regional-1: %v", err)
	}

	if got := tracker.GetTierEpsilon("regional-2"); got != 0 {
		t.Errorf("regional-2 epsilon = %v, want 0 (tiers are independent)", got)
	}

	if err := tracker.RecordAggregation("continental-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("continental-1: %v", err)
	}

	stats := tracker.GetGlobalStats()
	if stats["num_tiers"].(int) != 2 {
		t.Errorf("num_tiers = %v, want 2", stats["num_tiers"])
	}
	tierEps := stats["tier_epsilon"].(map[string]float64)
	if len(tierEps) != 2 {
		t.Errorf("tier_epsilon has %d entries, want 2", len(tierEps))
	}
	for _, tier := range []string{"regional-1", "continental-1"} {
		if tierEps[tier] <= 0 {
			t.Errorf("tier %q epsilon = %v, want > 0", tier, tierEps[tier])
		}
	}
	// The global ledger is authoritative: Rényi costs add, then the
	// conversion is applied once. Per-tier epsilons each apply the conversion
	// to their own sub-ledger, so they are reporting values and are not
	// additive with the global figure.
	conversion := math.Log(1/1e-7) / 9
	stepRDP := 10.0 / (2 * 5 * 5) // alpha=10, sensitivity=1, noise=5
	wantGlobal := 2*stepRDP + conversion
	if global := stats["global_epsilon"].(float64); math.Abs(global-wantGlobal) > 1e-9 {
		t.Errorf("global epsilon = %g, want %g (two steps plus one conversion)", global, wantGlobal)
	}
	if global, sum := stats["global_epsilon"].(float64), tierEps["regional-1"]+tierEps["continental-1"]; global >= sum {
		t.Errorf("global epsilon %g should be below the sum of non-additive tier epsilons %g", global, sum)
	}
}

func TestRecordAggregationRejectsInvalidParameters(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	for _, tc := range []struct {
		name        string
		tier        string
		count       int
		sample      float64
		noise       float64
		sensitivity float64
	}{
		{"zero count", "regional-1", 0, 1.0, 5.0, 1.0},
		{"negative count", "regional-1", -1, 1.0, 5.0, 1.0},
		{"zero sampling rate", "regional-1", 10, 0.0, 5.0, 1.0},
		{"negative sampling rate", "regional-1", 10, -0.5, 5.0, 1.0},
		{"zero noise", "regional-1", 10, 1.0, 0.0, 1.0},
		{"negative noise", "regional-1", 10, 1.0, -0.01, 1.0},
		{"zero sensitivity", "regional-1", 10, 1.0, 5.0, 0.0},
		{"negative sensitivity", "regional-1", 10, 1.0, 5.0, -1.0},
		{"empty tier", "", 10, 1.0, 5.0, 1.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tracker.RecordAggregation(tc.tier, tc.count, tc.sample, tc.noise, tc.sensitivity); err == nil {
				t.Error("expected an error for invalid DP parameters")
			}
		})
	}

	// Rejected calls must not have advanced the counters or created tiers.
	if got := tracker.GetGlobalStats()["total_aggregations"].(int64); got != 0 {
		t.Errorf("total_aggregations = %d, want 0 — invalid calls must not count", got)
	}
	if got := tracker.GetGlobalStats()["num_tiers"].(int); got != 0 {
		t.Errorf("num_tiers = %d, want 0 — invalid calls must not create an accountant", got)
	}
}

func TestGetTierStatsReflectsRecordings(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	stats := tracker.GetTierStats("regional-1")
	if stats["aggregations"].(int64) != 0 {
		t.Errorf("aggregations = %v, want 0", stats["aggregations"])
	}

	if err := tracker.RecordAggregation("regional-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("RecordAggregation: %v", err)
	}

	stats = tracker.GetTierStats("regional-1")
	if stats["aggregations"].(int64) != 1 {
		t.Errorf("aggregations = %v, want 1", stats["aggregations"])
	}
	if stats["epsilon"].(float64) <= 0 {
		t.Errorf("epsilon = %v, want > 0", stats["epsilon"])
	}
}

// More noise means less privacy loss; a lower Poisson sampling rate also
// lowers the sampled-Gaussian RDP for the same sensitivity and noise.
func TestRecordAggregationEpsilonDependsOnNoiseAndSampling(t *testing.T) {
	newTracker := func() *DPTierTracker {
		return NewDPTierTracker(1000.0, 1e-7)
	}

	lowNoise := newTracker()
	if err := lowNoise.RecordAggregation("tier", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("low noise: %v", err)
	}
	highNoise := newTracker()
	if err := highNoise.RecordAggregation("tier", 10, 1.0, 10.0, 1.0); err != nil {
		t.Fatalf("high noise: %v", err)
	}
	if highNoise.GetTierEpsilon("tier") >= lowNoise.GetTierEpsilon("tier") {
		t.Errorf("more noise should not increase epsilon: low=%v high=%v",
			lowNoise.GetTierEpsilon("tier"), highNoise.GetTierEpsilon("tier"))
	}

	noSampling := newTracker()
	if err := noSampling.RecordAggregation("tier", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("no sampling: %v", err)
	}
	sampled := newTracker()
	if err := sampled.RecordAggregation("tier", 10, 0.5, 5.0, 1.0); err != nil {
		t.Fatalf("sampled: %v", err)
	}
	if sampled.GetTierEpsilon("tier") >= noSampling.GetTierEpsilon("tier") {
		t.Errorf("sampling should not increase epsilon: no-sampling=%v sampled=%v",
			noSampling.GetTierEpsilon("tier"), sampled.GetTierEpsilon("tier"))
	}
}

func TestSetDPParametersValidatesInput(t *testing.T) {
	c := &CoordinatorWithDP{samplingRate: 1.0, noiseMagnitude: 0.001, sensitivity: 1.0}

	c.SetDPParameters(0.5, 0.01)
	if c.samplingRate != 0.5 {
		t.Errorf("samplingRate = %v, want 0.5", c.samplingRate)
	}
	if c.noiseMagnitude != 0.01 {
		t.Errorf("noiseMagnitude = %v, want 0.01", c.noiseMagnitude)
	}

	// Out-of-range and non-positive values must be ignored, not applied.
	c.SetDPParameters(1.5, -1.0)
	if c.samplingRate != 0.5 {
		t.Errorf("samplingRate = %v, want 0.5 (out-of-range rejected)", c.samplingRate)
	}
	if c.noiseMagnitude != 0.01 {
		t.Errorf("noiseMagnitude = %v, want 0.01 (negative rejected)", c.noiseMagnitude)
	}

	c.SetDPParameters(0, 0)
	if c.samplingRate != 0.5 {
		t.Errorf("samplingRate = %v, want 0.5 (zero rejected)", c.samplingRate)
	}
}

func TestSetDPSensitivityValidatesInput(t *testing.T) {
	c := &CoordinatorWithDP{sensitivity: 1.0}
	c.SetDPSensitivity(0)
	if c.sensitivity != 1.0 {
		t.Errorf("sensitivity = %v, want 1.0 (zero rejected)", c.sensitivity)
	}
	c.SetDPSensitivity(-2.0)
	if c.sensitivity != 1.0 {
		t.Errorf("sensitivity = %v, want 1.0 (negative rejected)", c.sensitivity)
	}
	c.SetDPSensitivity(2.5)
	if c.sensitivity != 2.5 {
		t.Errorf("sensitivity = %v, want 2.5", c.sensitivity)
	}
}

// A CoordinatorWithDP with no tracker must be a safe no-op rather than a panic.
func TestRecordAggregationWithoutTracker(t *testing.T) {
	c := &CoordinatorWithDP{samplingRate: 1.0, noiseMagnitude: 0.01, sensitivity: 1.0}

	if err := c.RecordAggregation(10); err != nil {
		t.Errorf("RecordAggregation with nil tracker = %v, want nil", err)
	}
}

func TestCoordinatorWithDPRecordsThroughTracker(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	c, err := NewCoordinatorWithDP(dpTestTierConfig("regional-7"), "127.0.0.1:0", "", tracker)
	if err != nil {
		t.Fatalf("NewCoordinatorWithDP: %v", err)
	}
	c.SetDPParameters(1.0, 5.0)
	c.SetDPSensitivity(1.0)

	if err := c.RecordAggregation(25); err != nil {
		t.Fatalf("RecordAggregation: %v", err)
	}

	if got := tracker.GetTierEpsilon("regional-7"); got <= 0 {
		t.Errorf("tier epsilon = %v, want > 0 — aggregation did not reach the tracker", got)
	}
	if got := tracker.GetGlobalStats()["total_aggregations"].(int64); got != 1 {
		t.Errorf("total_aggregations = %d, want 1", got)
	}
}

// MonitorDPBudget must return promptly when its context is cancelled, and must
// not panic on a tracker that has recorded nothing.
func TestMonitorDPBudgetHonorsContextCancellation(t *testing.T) {
	tracker := NewDPTierTracker(2.0, 1e-7)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		MonitorDPBudget(ctx, tracker, 5*time.Millisecond)
		close(done)
	}()

	time.Sleep(20 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("MonitorDPBudget did not return after context cancellation")
	}
}

func TestMonitorDPBudgetRunsTicksWithoutPanic(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	if err := tracker.RecordAggregation("regional-1", 10, 1.0, 5.0, 1.0); err != nil {
		t.Fatalf("RecordAggregation: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()

	done := make(chan struct{})
	go func() {
		MonitorDPBudget(ctx, tracker, 5*time.Millisecond)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("MonitorDPBudget did not exit at context deadline")
	}
}

func TestGetDPStatsAfterRecordings(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	c, err := NewCoordinatorWithDP(dpTestTierConfig("regional-9"), "127.0.0.1:0", "", tracker)
	if err != nil {
		t.Fatalf("NewCoordinatorWithDP: %v", err)
	}
	defer func() { _ = c.coordinator.Close() }()

	c.SetDPParameters(1.0, 5.0)
	c.SetDPSensitivity(1.0)
	for i := 0; i < 2; i++ {
		if err := c.RecordAggregation(25); err != nil {
			t.Fatalf("RecordAggregation %d: %v", i, err)
		}
	}

	stats := c.GetDPStats()
	if got := stats["total_aggregations"].(int64); got != 2 {
		t.Errorf("total_aggregations = %d, want 2", got)
	}
	if got := stats["num_tiers"].(int); got != 1 {
		t.Errorf("num_tiers = %d, want 1", got)
	}
	if got := stats["global_epsilon"].(float64); got <= 0 {
		t.Errorf("global_epsilon = %v, want > 0", got)
	}
	tierEps := stats["tier_epsilon"].(map[string]float64)
	if got := tierEps["regional-9"]; got <= 0 {
		t.Errorf("tier epsilon = %v, want > 0", got)
	}
	if stats["budget_exhausted"].(bool) {
		t.Error("budget_exhausted = true, want false")
	}
}

func TestGetDPStatsAfterRejectedAggregation(t *testing.T) {
	tracker := NewDPTierTracker(1000.0, 1e-7)
	c, err := NewCoordinatorWithDP(dpTestTierConfig("regional-1"), "127.0.0.1:0", "", tracker)
	if err != nil {
		t.Fatalf("NewCoordinatorWithDP: %v", err)
	}
	defer func() { _ = c.coordinator.Close() }()

	c.SetDPParameters(1.0, 5.0)
	c.SetDPSensitivity(1.0)

	if err := c.RecordAggregation(0); err == nil {
		t.Fatal("RecordAggregation(0) should be rejected")
	}
	if err := c.RecordAggregation(-5); err == nil {
		t.Fatal("RecordAggregation(-5) should be rejected")
	}

	stats := c.GetDPStats()
	if got := stats["total_aggregations"].(int64); got != 0 {
		t.Errorf("total_aggregations = %d, want 0", got)
	}
	if got := stats["global_epsilon"].(float64); got != 0 {
		t.Errorf("global_epsilon = %v, want 0", got)
	}
	// Validation happens before a per-tier accountant is created, so a
	// rejected call must not leave an empty tier entry behind.
	if got := stats["num_tiers"].(int); got != 0 {
		t.Errorf("num_tiers = %d, want 0 — rejected calls must not create an accountant", got)
	}
}
