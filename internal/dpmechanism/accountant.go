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

package dpmechanism

import (
	"fmt"
	"math"
	"sync"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

const defaultAlpha = 10.0

// Accountant composes RDP mechanisms with the existing
// internal.RDPAccountant. Record adds one step; Check enforces the budget.
// The accountant is safe for concurrent use; the inner accountant is also
// safe, but the step counter is guarded by mu.
type Accountant struct {
	inner *internal.RDPAccountant
	mu    sync.Mutex
	steps int
}

// NewAccountant creates an accountant with a total epsilon budget, delta, and
// RDP order. A zero alpha selects the repository default of 10. The alpha must
// be greater than 1 because the RDP-to-DP conversion divides by alpha-1.
func NewAccountant(maxEpsilon, delta, alpha float64) (*Accountant, error) {
	if !(maxEpsilon > 0) || math.IsInf(maxEpsilon, 0) || math.IsNaN(maxEpsilon) {
		return nil, fmt.Errorf("dpmechanism: max epsilon must be finite and positive, got %g", maxEpsilon)
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 || delta >= 1 {
		return nil, fmt.Errorf("dpmechanism: delta must be strictly between 0 and 1, got %g", delta)
	}
	if alpha == 0 {
		alpha = defaultAlpha
	}
	if !isPositiveFinite(alpha) || alpha <= 1 {
		return nil, fmt.Errorf("dpmechanism: alpha must be finite and > 1, got %g", alpha)
	}
	a := &Accountant{inner: internal.NewRDPAccountant(maxEpsilon, delta)}
	a.inner.Alpha = alpha
	return a, nil
}

// Record adds one mechanism step. The mechanism's RDP is evaluated at the
// accountant's alpha, so the composition and final conversion use one
// consistent order.
func (a *Accountant) Record(m RDPMechanism) error {
	if a == nil || a.inner == nil {
		return fmt.Errorf("dpmechanism: nil accountant")
	}
	if m == nil {
		return fmt.Errorf("dpmechanism: nil mechanism")
	}
	rdp, err := m.RDP(a.inner.Alpha)
	if err != nil {
		return fmt.Errorf("dpmechanism: mechanism RDP: %w", err)
	}
	if math.IsInf(rdp, 0) || math.IsNaN(rdp) || rdp < 0 {
		return fmt.Errorf("dpmechanism: mechanism RDP is not finite and non-negative: %g", rdp)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	ok, projected := a.inner.CanRecordRDP(rdp)
	if !ok {
		return fmt.Errorf("dpmechanism: privacy budget exhausted: next step would reach epsilon %.6g > budget %.6g", projected, a.inner.MaxBudgetFloat())
	}
	a.inner.RecordStep(rdp)
	a.steps++
	return nil
}

// RecordGaussian records one Gaussian mechanism step with L2 sensitivity and
// a noise multiplier (the ratio of absolute noise standard deviation to
// sensitivity). It is the fast path for the Gaussian mechanism and performs
// the same pre-check as Record.
func (a *Accountant) RecordGaussian(sensitivity, noiseMultiplier float64) error {
	if !isPositiveFinite(sensitivity) {
		return fmt.Errorf("dpmechanism: sensitivity must be finite and positive, got %g", sensitivity)
	}
	if !isPositiveFinite(noiseMultiplier) {
		return fmt.Errorf("dpmechanism: noise multiplier must be finite and positive, got %g", noiseMultiplier)
	}
	sigma := sensitivity * noiseMultiplier
	rdp := a.inner.Alpha * sensitivity * sensitivity / (2 * sigma * sigma)
	a.mu.Lock()
	defer a.mu.Unlock()
	ok, projected := a.inner.CanRecordRDP(rdp)
	if !ok {
		return fmt.Errorf("dpmechanism: privacy budget exhausted: next step would reach epsilon %.6g > budget %.6g", projected, a.inner.MaxBudgetFloat())
	}
	if err := a.inner.RecordGaussianStepRDPWithSensitivity(sigma, sensitivity); err != nil {
		return err
	}
	a.steps++
	return nil
}

// Epsilon returns the current converted (epsilon, delta) total.
func (a *Accountant) Epsilon() float64 {
	if a == nil || a.inner == nil {
		return 0
	}
	return a.inner.GetCurrentEpsilon()
}

// Check reports whether the current total is within the budget.
func (a *Accountant) Check() error {
	if a == nil || a.inner == nil {
		return fmt.Errorf("dpmechanism: nil accountant")
	}
	return a.inner.CheckBudget()
}

// Steps returns the number of recorded steps.
func (a *Accountant) Steps() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.steps
}

// MaxEpsilon returns the configured total epsilon budget.
func (a *Accountant) MaxEpsilon() float64 {
	if a == nil || a.inner == nil {
		return 0
	}
	return a.inner.MaxBudgetFloat()
}

// Inner returns the underlying internal.RDPAccountant. It is exposed for
// diagnostics and for the existing trace sink; callers should prefer the
// wrapper so the step count and mechanism evaluation stay consistent.
func (a *Accountant) Inner() *internal.RDPAccountant {
	if a == nil {
		return nil
	}
	return a.inner
}

func finiteNonNegative(v float64) bool {
	return !math.IsInf(v, 0) && !math.IsNaN(v) && v >= 0
}
