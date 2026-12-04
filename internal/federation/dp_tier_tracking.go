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
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/dpmechanism"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
)

// DPTierTracker tracks differential privacy epsilon accounting per aggregation
// tier.
//
// Each recorded aggregation is one sampled-Gaussian mechanism step. The
// sensitivity is the L2 sensitivity of the released aggregate, the noise
// magnitude is the absolute Gaussian standard deviation, and the sampling
// rate is the Poisson subsampling rate. The mechanism and accountant live in
// internal/dpmechanism; the ZK circuit is not a DP mechanism and is not
// involved in this accounting.
type DPTierTracker struct {
	mu sync.RWMutex

	// Per-tier accountants
	accountants map[string]*dpmechanism.Accountant // tierNodeID -> accountant

	// Global DP budget
	globalBudget *dpmechanism.Accountant
	delta        float64

	// Aggregation statistics
	aggregationsPerTier map[string]int64 // tierNodeID -> count
	totalAggregations   int64
	budgetExhausted     bool
}

// NewDPTierTracker creates a DP tracker for multi-tier federation.
// maxGlobalEpsilon: global privacy budget (e.g., 2.0)
// delta: privacy failure probability (e.g., 1e-7)
//
// The tracker uses the repository's fixed RDP order of 10. The per-tier
// accountants are reporting sub-ledgers with a 100 epsilon cap; the global
// accountant is authoritative.
func NewDPTierTracker(maxGlobalEpsilon float64, delta float64) *DPTierTracker {
	global, err := dpmechanism.NewAccountant(maxGlobalEpsilon, delta, 10)
	if err != nil {
		panic(fmt.Sprintf("federation: invalid DP tracker config: %v", err))
	}
	return &DPTierTracker{
		accountants:         make(map[string]*dpmechanism.Accountant),
		globalBudget:        global,
		delta:               delta,
		aggregationsPerTier: make(map[string]int64),
	}
}

// RecordAggregation records DP epsilon spent during an aggregation at a
// specific tier.
//
// tierNodeID: unique tier node (e.g., "regional-1", "continental-1", "global-1")
// gradientCount: number of gradients aggregated (metadata; the sensitivity
// is supplied explicitly and is the quantity that enters the RDP bound)
// samplingRate: Poisson subsampling rate in (0,1]
// noiseMagnitude: absolute Gaussian noise standard deviation
// sensitivity: L2 sensitivity of the released aggregate
func (t *DPTierTracker) RecordAggregation(tierNodeID string, gradientCount int, samplingRate float64, noiseMagnitude float64, sensitivity float64) (err error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	result := "rejected"
	defer func() {
		if err == nil {
			result = "ok"
			metrics.ObserveDPBudget("global", "all", t.globalBudget.Epsilon(), t.globalBudget.MaxEpsilon())
			if tier, ok := t.accountants[tierNodeID]; ok {
				metrics.ObserveDPBudget("tier", tierNodeID, tier.Epsilon(), tier.MaxEpsilon())
			}
		} else if t.budgetExhausted {
			result = "budget_exhausted"
			metrics.ObserveDPBudgetExhausted("global", tierNodeID)
		}
		metrics.ObserveDPSteps("global", tierNodeID, result)
	}()

	if t.budgetExhausted {
		return fmt.Errorf("DP budget exhausted for tier %s", tierNodeID)
	}
	if tierNodeID == "" {
		return fmt.Errorf("tierNodeID must be non-empty")
	}
	if gradientCount <= 0 {
		return fmt.Errorf("invalid DP parameters: gradient_count=%d", gradientCount)
	}
	if samplingRate <= 0 || samplingRate > 1 {
		return fmt.Errorf("invalid DP parameters: sampling_rate=%f", samplingRate)
	}
	if noiseMagnitude <= 0 {
		return fmt.Errorf("invalid DP parameters: noise=%f", noiseMagnitude)
	}
	if sensitivity <= 0 {
		return fmt.Errorf("invalid DP parameters: sensitivity=%f", sensitivity)
	}

	step, err := dpmechanism.NewSampledGaussian(sensitivity, noiseMagnitude, t.delta, samplingRate)
	if err != nil {
		return err
	}
	if err := t.globalBudget.Record(step); err != nil {
		t.budgetExhausted = true
		log.Printf("WARNING: Global DP budget exhausted at tier %s (epsilon=%.4f, budget=%.4f)",
			tierNodeID, t.globalBudget.Epsilon(), t.globalBudget.MaxEpsilon())
		return fmt.Errorf("global DP budget exhausted: %w", err)
	}

	tier, ok := t.accountants[tierNodeID]
	if !ok {
		var err error
		tier, err = dpmechanism.NewAccountant(100.0, t.delta, 10)
		if err != nil {
			return fmt.Errorf("create tier accountant: %w", err)
		}
		t.accountants[tierNodeID] = tier
	}
	if err := tier.Record(step); err != nil {
		// The global accountant is authoritative. The per-tier ledger is a
		// reporting sub-ledger; a tier-cap breach is logged, not used to
		// roll back a step the global ledger already accepted.
		log.Printf("WARNING: tier %s DP budget exhausted (reporting only): %v", tierNodeID, err)
	}

	t.aggregationsPerTier[tierNodeID]++
	t.totalAggregations++

	log.Printf("[DP-tracking] Tier=%s, Agg=%d, Samples=%d, Tier-Epsilon=%.4f, Global-Epsilon=%.4f",
		tierNodeID, t.aggregationsPerTier[tierNodeID], gradientCount, tier.Epsilon(), t.globalBudget.Epsilon())
	return nil
}

// GetTierEpsilon returns cumulative epsilon spent by a specific tier
func (t *DPTierTracker) GetTierEpsilon(tierNodeID string) float64 {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if accountant, ok := t.accountants[tierNodeID]; ok {
		return accountant.Epsilon()
	}
	return 0.0
}

// GetGlobalEpsilon returns cumulative global epsilon
func (t *DPTierTracker) GetGlobalEpsilon() float64 {
	t.mu.RLock()
	defer t.mu.RUnlock()

	return t.globalBudget.Epsilon()
}

// GetTierStats returns aggregation statistics for a tier
func (t *DPTierTracker) GetTierStats(tierNodeID string) map[string]interface{} {
	t.mu.RLock()
	defer t.mu.RUnlock()

	stats := map[string]interface{}{
		"aggregations": t.aggregationsPerTier[tierNodeID],
		"epsilon":      0.0,
	}

	if accountant, ok := t.accountants[tierNodeID]; ok {
		stats["epsilon"] = accountant.Epsilon()
	}

	return stats
}

// GetGlobalStats returns overall DP accounting statistics
func (t *DPTierTracker) GetGlobalStats() map[string]interface{} {
	t.mu.RLock()
	defer t.mu.RUnlock()

	tierStats := make(map[string]float64, len(t.accountants))
	for tierID, accountant := range t.accountants {
		tierStats[tierID] = accountant.Epsilon()
	}

	return map[string]interface{}{
		"total_aggregations": t.totalAggregations,
		"global_epsilon":     t.globalBudget.Epsilon(),
		"tier_epsilon":       tierStats,
		"budget_exhausted":   t.budgetExhausted,
		"num_tiers":          len(t.accountants),
	}
}

// CoordinatorWithDP wraps Coordinator with per-tier DP tracking
type CoordinatorWithDP struct {
	coordinator *Coordinator
	dpTracker   *DPTierTracker

	tierNodeID     string
	samplingRate   float64
	noiseMagnitude float64
	sensitivity    float64
}

// NewCoordinatorWithDP creates a coordinator with DP tracking
func NewCoordinatorWithDP(config TierConfig, serverAddr string, parentAddr string,
	dpTracker *DPTierTracker) (*CoordinatorWithDP, error) {

	coordinator, err := NewCoordinator(config, serverAddr, parentAddr)
	if err != nil {
		return nil, err
	}

	return &CoordinatorWithDP{
		coordinator:    coordinator,
		dpTracker:      dpTracker,
		tierNodeID:     config.TierID,
		samplingRate:   1.0,   // Default: no sampling
		noiseMagnitude: 0.001, // Small noise (high utility)
		// The default is a placeholder; production must call
		// SetDPSensitivity with the exact L2 sensitivity of the released
		// aggregate. See internal/dpmechanism and the DP analysis doc.
		sensitivity: 1.0,
	}, nil
}

// SetDPSensitivity sets the L2 sensitivity of the released aggregate. It
// must be called before RecordAggregation in production; the zero value is
// rejected.
func (c *CoordinatorWithDP) SetDPSensitivity(sensitivity float64) {
	if sensitivity > 0 {
		c.sensitivity = sensitivity
	}
}

// SetDPParameters configures sampling and noise level for this tier
func (c *CoordinatorWithDP) SetDPParameters(samplingRate, noiseMagnitude float64) {
	if samplingRate > 0 && samplingRate <= 1.0 {
		c.samplingRate = samplingRate
	}
	if noiseMagnitude > 0 {
		c.noiseMagnitude = noiseMagnitude
	}
}

// RecordAggregation records aggregation and updates DP accounting
func (c *CoordinatorWithDP) RecordAggregation(gradientCount int) error {
	if c.dpTracker == nil {
		return nil
	}
	if c.sensitivity <= 0 {
		return fmt.Errorf("DPSensitivity is not set; call SetDPSensitivity")
	}
	return c.dpTracker.RecordAggregation(c.tierNodeID, gradientCount, c.samplingRate, c.noiseMagnitude, c.sensitivity)
}

// Start wraps coordinator start with DP context
func (c *CoordinatorWithDP) Start(ctx context.Context, listenAddr string) error {
	return c.coordinator.Start(ctx, listenAddr)
}

// Stop cleanly shuts down coordinator
func (c *CoordinatorWithDP) Stop() error {
	if c.coordinator.rpcClient != nil {
		return c.coordinator.rpcClient.Close()
	}
	return nil
}

// GetDPStats returns current DP accounting statistics
func (c *CoordinatorWithDP) GetDPStats() map[string]interface{} {
	return c.dpTracker.GetGlobalStats()
}

// MonitorDPBudget periodically checks DP budget status across all tiers
func MonitorDPBudget(ctx context.Context, tracker *DPTierTracker, checkInterval time.Duration) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			stats := tracker.GetGlobalStats()
			globalEpsilon := stats["global_epsilon"].(float64)
			numTiers := stats["num_tiers"].(int)

			log.Printf("[DP-Monitor] Global Epsilon: %.4f, Tiers: %d, Exhausted: %v",
				globalEpsilon, numTiers, stats["budget_exhausted"].(bool))

			// Alert if approaching budget limit
			if globalEpsilon > 1.5 { // 1.5 out of 2.0 default
				log.Printf("WARNING: DP budget approaching limit (%.4f/2.0)", globalEpsilon)
			}
		}
	}
}
