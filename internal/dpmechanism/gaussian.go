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
)

// RDPMechanism is a mechanism whose Rényi divergence at a given order can be
// computed. Implementations must return a finite, non-negative value for a
// valid alpha; the accountant rejects non-finite values.
type RDPMechanism interface {
	RDP(alpha float64) (float64, error)
}

// Gaussian is the standard Gaussian mechanism with L2 sensitivity
// Sensitivity and absolute noise standard deviation Sigma. The noise
// multiplier is Sigma/Sensitivity. RDP order alpha must be > 1.
type Gaussian struct {
	Sensitivity float64
	Sigma       float64
	Delta       float64
}

// NewGaussian validates the mechanism parameters. Sigma is the absolute
// standard deviation of the additive Gaussian noise; Sensitivity is the L2
// sensitivity of the query. Delta is the DP failure probability.
func NewGaussian(sensitivity, sigma, delta float64) (*Gaussian, error) {
	if err := validateDPParams(sensitivity, sigma, delta); err != nil {
		return nil, err
	}
	return &Gaussian{Sensitivity: sensitivity, Sigma: sigma, Delta: delta}, nil
}

// RDP returns the Rényi divergence of order alpha for the Gaussian mechanism:
// epsilon(alpha) = alpha * Delta^2 / (2 * sigma^2).
func (g *Gaussian) RDP(alpha float64) (float64, error) {
	if err := validateAlpha(alpha); err != nil {
		return 0, err
	}
	rdp := alpha * g.Sensitivity * g.Sensitivity / (2 * g.Sigma * g.Sigma)
	if math.IsInf(rdp, 0) || math.IsNaN(rdp) || rdp < 0 {
		return 0, fmt.Errorf("RDP is not finite and non-negative: %g", rdp)
	}
	return rdp, nil
}

// Epsilon returns the (epsilon, delta)-DP bound at order alpha, using the
// standard RDP-to-DP conversion:
// epsilon = RDP(alpha) + log(1/delta)/(alpha-1).
func (g *Gaussian) Epsilon(alpha, delta float64) (float64, error) {
	rdp, err := g.RDP(alpha)
	if err != nil {
		return 0, err
	}
	return rdp + conversionTerm(alpha, delta), nil
}

// NoiseMultiplier returns Sigma/Sensitivity, the noise scale in units of the
// query sensitivity.
func (g *Gaussian) NoiseMultiplier() float64 {
	if g.Sensitivity == 0 {
		return math.Inf(1)
	}
	return g.Sigma / g.Sensitivity
}

func validateDPParams(sensitivity, sigma, delta float64) error {
	if !isPositiveFinite(sensitivity) {
		return fmt.Errorf("dpmechanism: sensitivity must be finite and positive, got %g", sensitivity)
	}
	if !isPositiveFinite(sigma) {
		return fmt.Errorf("dpmechanism: sigma must be finite and positive, got %g", sigma)
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 || delta >= 1 {
		return fmt.Errorf("dpmechanism: delta must be strictly between 0 and 1, got %g", delta)
	}
	return nil
}

func validateAlpha(alpha float64) error {
	if !isPositiveFinite(alpha) || alpha <= 1 {
		return fmt.Errorf("dpmechanism: alpha must be finite and > 1, got %g", alpha)
	}
	return nil
}

// conversionTerm is log(1/delta)/(alpha-1).
func conversionTerm(alpha, delta float64) float64 {
	return math.Log(1.0/delta) / (alpha - 1.0)
}
