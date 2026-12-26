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

// Reference: /proofs/differential_privacy.md
// Theorem 2: Real-time Rényi DP privacy loss tracking with automatic enforcement.
package internal

import (
	"fmt"
	"io"
	"math"
	"math/big"
	"sync"
	"sync/atomic"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
)

// RDPAccountant tracks cumulative privacy leakage using Rényi Differential Privacy.
// It implements Theorem 2: sequential composition of RDP mechanisms.
type RDPAccountant struct {
	mu           sync.RWMutex
	Alpha        float64  // Rényi divergence order
	Sensitivity  float64  // L2 sensitivity of the released query (validated by Validate)
	TotalEpsilon *big.Rat // Cumulative RDP epsilon
	MaxBudget    *big.Rat // Target (ε, δ)-DP limit (e.g., 2.0)
	TargetDelta  float64  // Fixed delta (e.g., 10⁻⁵)
	ShardEpsilon map[string]*big.Rat

	// TraceSink, when non-nil, receives one JSONL TraceEvent line per
	// RecordStepRat/RecordShardStepRat/CheckBudget call -- see
	// proofs/TraceValidator/RDPAccountant.lean. Nil by default: strictly
	// opt-in, zero behavior change and zero overhead when untraced.
	TraceSink io.Writer
	traceSeq  atomic.Int64
}

// NewRDPAccountant initializes the accountant with research-backed defaults.
func NewRDPAccountant(maxEpsilon float64, delta float64) *RDPAccountant {
	maxBudget := new(big.Rat)
	if maxBudget.SetFloat64(maxEpsilon) == nil {
		maxBudget = new(big.Rat)
	}
	return &RDPAccountant{
		Alpha:        10.0, // Optimized alpha for hierarchical composition
		Sensitivity:  1.0,  // Unit L2 sensitivity preserves historical behaviour
		TotalEpsilon: new(big.Rat),
		MaxBudget:    maxBudget,
		TargetDelta:  delta,
		ShardEpsilon: map[string]*big.Rat{},
	}
}

// Validate reports whether the accountant's privacy parameters are usable. It
// fails closed (returns a non-nil error) unless alpha is finite and strictly
// greater than 1, delta lies strictly in (0,1), and sensitivity is finite and
// strictly positive. It does not mutate the ledger; a caller that sees an error
// must not record further steps.
func (a *RDPAccountant) Validate() error {
	if a == nil {
		return fmt.Errorf("rdp: nil accountant")
	}
	if !isFiniteRDPFloat(a.Alpha) || !(a.Alpha > 1) {
		return fmt.Errorf("rdp: alpha must be finite and > 1, got %g", a.Alpha)
	}
	if !isFiniteRDPFloat(a.TargetDelta) || !(a.TargetDelta > 0) || !(a.TargetDelta < 1) {
		return fmt.Errorf("rdp: delta must be finite and strictly between 0 and 1, got %g", a.TargetDelta)
	}
	if !isFiniteRDPFloat(a.Sensitivity) || !(a.Sensitivity > 0) {
		return fmt.Errorf("rdp: sensitivity must be finite and > 0, got %g", a.Sensitivity)
	}
	return nil
}

// RecordRound atomically advances the ledger by one aggregation round's RDP
// cost, but only when the caller's budget guard approved it (canRecord). When
// canRecord is false -- or steps is negative -- the ledger is left completely
// untouched, so a rejected round cannot double-spend budget by recording after a
// failed CanRecordRDP check. steps is the round's RDP cost in whole step units;
// it is added to the cumulative RDP ledger on success. RecordRound returns
// whether it advanced the ledger.
//
// Callers obtain canRecord from CanRecordRDP; RecordRound does not re-evaluate
// the budget, so the check and the record stay a single caller decision.
func (a *RDPAccountant) RecordRound(steps int, canRecord bool) bool {
	if a == nil || !canRecord || steps < 0 {
		return false
	}
	a.RecordStepRat(new(big.Rat).SetInt64(int64(steps)))
	return true
}

// RecordStep adds the RDP epsilon of a new mechanism to the running sum.
// Reference: /proofs/differential_privacy.md
func (a *RDPAccountant) RecordStep(epsilon float64) {
	// Non-finite or negative costs are never recorded: silently converting
	// them to zero (ratFromFloat64's legacy behavior) lets a privacy budget
	// appear unspent. See the RDP accountant validation regression tests.
	if !isFiniteRDPFloat(epsilon) || epsilon < 0 {
		return
	}
	rat := ratFromFloat64(epsilon)
	a.RecordStepRat(rat)
}

// RecordStepRat adds the RDP epsilon using rational arithmetic to avoid
// cumulative floating-point drift across many composition steps.
func (a *RDPAccountant) RecordStepRat(epsilon *big.Rat) {
	a.mu.Lock()
	defer a.mu.Unlock()
	// A negative increment would let a later step refund an earlier one,
	// breaking the nonnegative-increment hypothesis of the Lean ledger's
	// monotonicity theorem. Reject it rather than recording it.
	if epsilon == nil || epsilon.Sign() < 0 {
		return
	}
	a.TotalEpsilon.Add(a.TotalEpsilon, epsilon)
	if a.TraceSink != nil {
		a.writeTrace(TraceEvent{
			Event:             "record_step",
			Seq:               a.traceSeq.Add(1),
			Epsilon:           epsilon.RatString(),
			CumulativeEpsilon: a.TotalEpsilon.RatString(),
		})
	}
}

// RecordShardStep tracks epsilon usage in a shard-level sub-ledger while
// maintaining a global additive ledger.
func (a *RDPAccountant) RecordShardStep(shardID string, epsilon float64) {
	if !isFiniteRDPFloat(epsilon) || epsilon < 0 {
		return
	}
	a.RecordShardStepRat(shardID, ratFromFloat64(epsilon))
}

// RecordShardStepRat adds epsilon for a specific shard using rational arithmetic.
func (a *RDPAccountant) RecordShardStepRat(shardID string, epsilon *big.Rat) {
	if epsilon == nil || epsilon.Sign() < 0 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ShardEpsilon == nil {
		a.ShardEpsilon = map[string]*big.Rat{}
	}
	if _, ok := a.ShardEpsilon[shardID]; !ok {
		a.ShardEpsilon[shardID] = new(big.Rat)
	}
	a.ShardEpsilon[shardID].Add(a.ShardEpsilon[shardID], epsilon)
	a.TotalEpsilon.Add(a.TotalEpsilon, epsilon)
	if a.TraceSink != nil {
		a.writeTrace(TraceEvent{
			Event:             "record_shard_step",
			Seq:               a.traceSeq.Add(1),
			ShardID:           shardID,
			Epsilon:           epsilon.RatString(),
			CumulativeEpsilon: a.TotalEpsilon.RatString(),
		})
	}
}

// GetShardEpsilonRat returns the shard-level cumulative epsilon.
func (a *RDPAccountant) GetShardEpsilonRat(shardID string) *big.Rat {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.ShardEpsilon == nil {
		return new(big.Rat)
	}
	v, ok := a.ShardEpsilon[shardID]
	if !ok || v == nil {
		return new(big.Rat)
	}
	return new(big.Rat).Set(v)
}

// RecordGaussianStepRDP records one Gaussian mechanism step with unit L2
// sensitivity using the standard RDP composition formula
// epsilon(alpha) = alpha/(2*sigma^2).
func (a *RDPAccountant) RecordGaussianStepRDP(sigma float64) error {
	return a.RecordGaussianStepRDPWithSensitivity(sigma, 1.0)
}

// RecordGaussianStepRDPWithSensitivity records one Gaussian mechanism step
// with L2 sensitivity sensitivity and absolute noise standard deviation
// sigma. The RDP cost is alpha*sensitivity^2/(2*sigma^2), matching the
// Gaussian mechanism with sensitivity-scaled noise.
func (a *RDPAccountant) RecordGaussianStepRDPWithSensitivity(sigma, sensitivity float64) error {
	if !(sigma > 0) || !isFiniteRDPFloat(sigma) {
		return fmt.Errorf("sigma must be finite and positive, got %g", sigma)
	}
	if !(sensitivity > 0) || !isFiniteRDPFloat(sensitivity) {
		return fmt.Errorf("sensitivity must be finite and positive, got %g", sensitivity)
	}
	epsilon := a.Alpha * sensitivity * sensitivity / (2.0 * sigma * sigma)
	if !(epsilon > 0) || !isFiniteRDPFloat(epsilon) {
		return fmt.Errorf("computed RDP cost is not finite and positive (sigma=%g, sensitivity=%g, alpha=%g)", sigma, sensitivity, a.Alpha)
	}
	a.RecordStep(epsilon)
	return nil
}

// CanRecordRDP reports whether recording an additional RDP cost would keep
// the accountant within its budget, and returns the projected converted
// epsilon. It does not mutate the ledger. A zero total with a zero step
// returns (true, 0), matching GetCurrentEpsilon.
func (a *RDPAccountant) CanRecordRDP(stepRDP float64) (bool, float64) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if math.IsNaN(stepRDP) || math.IsInf(stepRDP, 0) || stepRDP < 0 {
		return false, math.Inf(1)
	}
	if a.Alpha <= 1 || a.TargetDelta <= 0 || a.TargetDelta >= 1 {
		return false, math.Inf(1)
	}
	total := new(big.Rat).Add(a.TotalEpsilon, ratFromFloat64(stepRDP))
	if total.Sign() == 0 {
		return true, 0
	}
	conversion := math.Log(1.0/a.TargetDelta) / (a.Alpha - 1.0)
	projectedFloat, _ := total.Float64()
	projected := projectedFloat + conversion
	if !isFiniteRDPFloat(projected) {
		return false, math.Inf(1)
	}
	return projected <= a.MaxBudgetFloat(), projected
}

// GetCurrentEpsilon converts cumulative RDP to standard (ε, δ)-DP.
// Conversion formula: ε = ε_rdp + log(1/δ) / (α - 1)
func (a *RDPAccountant) GetCurrentEpsilon() float64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.epsilonForRDP(a.TotalEpsilon)
}

// epsilonForRDP converts a cumulative RDP ledger to the converted epsilon at
// the accountant's alpha and target delta. The caller must hold a.mu.
func (a *RDPAccountant) epsilonForRDP(total *big.Rat) float64 {
	if total == nil || total.Sign() == 0 {
		return 0
	}
	conversion := math.Log(1.0/a.TargetDelta) / (a.Alpha - 1.0)
	value, _ := total.Float64()
	return value + conversion
}

// GetCurrentEpsilonRat returns the current epsilon as a rational value derived
// from the rational ledger plus the converted (epsilon, delta) term.
func (a *RDPAccountant) GetCurrentEpsilonRat() *big.Rat {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.TotalEpsilon.Sign() == 0 {
		return new(big.Rat)
	}
	conversion := math.Log(1.0/a.TargetDelta) / (a.Alpha - 1.0)
	current := new(big.Rat).Set(a.TotalEpsilon)
	if isFiniteRDPFloat(conversion) {
		current.Add(current, ratFromFloat64(conversion))
	}
	return current
}

// MaxBudgetFloat returns the configured epsilon budget as float64 for callers
// that need stable formatting/logging.
func (a *RDPAccountant) MaxBudgetFloat() float64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.MaxBudget == nil {
		return 0
	}
	v, _ := a.MaxBudget.Float64()
	return v
}

// CheckBudget verifies if the system is still within the verified privacy bound.
func (a *RDPAccountant) CheckBudget() error {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if a.TotalEpsilon.Sign() == 0 {
		return nil
	}

	conversion := math.Log(1.0/a.TargetDelta) / (a.Alpha - 1.0)
	if !isFiniteRDPFloat(conversion) || a.TargetDelta <= 0 || a.TargetDelta >= 1 || !(a.Alpha > 1) {
		// An invalid (alpha, delta) pair makes the conversion term meaningless
		// (delta=0 gives log(1/0)=+Inf). Fail closed: treat the budget as
		// exhausted instead of dropping the infinite term and passing.
		return fmt.Errorf(
			"privacy budget exhausted: invalid conversion parameters (delta=%g, alpha=%g)",
			a.TargetDelta, a.Alpha,
		)
	}
	current := new(big.Rat).Set(a.TotalEpsilon)
	current.Add(current, ratFromFloat64(conversion))
	if currentFloat, ok := current.Float64(); ok {
		metrics.ObserveFormalRDPComposition("accountant", currentFloat)
	}
	exceeded := current.Cmp(a.MaxBudget) > 0
	if a.TraceSink != nil {
		ok := !exceeded
		a.writeTrace(TraceEvent{
			Event:             "check_budget",
			Seq:               a.traceSeq.Add(1),
			CumulativeEpsilon: a.TotalEpsilon.RatString(),
			MaxBudget:         a.MaxBudget.RatString(),
			ConversionTerm:    ratFromFloat64(conversion).RatString(),
			BudgetOK:          &ok,
		})
	}
	if exceeded {
		return fmt.Errorf(
			"privacy budget exhausted: current ε=%s exceeds limit ε=%s",
			current.RatString(),
			a.MaxBudget.RatString(),
		)
	}
	return nil
}

// isFiniteRDPFloat reports whether v is usable as a finite privacy cost.
// NaN and both infinities must never enter the rational ledger.
func isFiniteRDPFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func ratFromFloat64(v float64) *big.Rat {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return new(big.Rat)
	}
	return new(big.Rat).SetFloat64(v)
}
