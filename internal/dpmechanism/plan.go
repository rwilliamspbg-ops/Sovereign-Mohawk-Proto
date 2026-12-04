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

// Plan calibrates a Gaussian or Poisson-sampled Gaussian mechanism to a
// multi-step (epsilon, delta) budget at a fixed RDP order. Use Mechanism to
// obtain the concrete noise scale, then record the same mechanism in an
// Accountant at runtime. The plan and the accountant must use the same
// sensitivity, delta, alpha, rate, and step count.
type Plan struct {
	Sensitivity   float64
	Delta         float64
	Steps         int
	TargetEpsilon float64
	Alpha         float64
	Rate          float64
}

// NewPlan validates a calibration plan. Rate is the Poisson subsampling rate;
// 0 selects 1.0 (no subsampling).
func NewPlan(sensitivity, delta float64, steps int, targetEpsilon, alpha, rate float64) (*Plan, error) {
	if !isPositiveFinite(sensitivity) {
		return nil, fmt.Errorf("dpmechanism: sensitivity must be finite and positive, got %g", sensitivity)
	}
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta <= 0 || delta >= 1 {
		return nil, fmt.Errorf("dpmechanism: delta must be strictly between 0 and 1, got %g", delta)
	}
	if steps <= 0 {
		return nil, fmt.Errorf("dpmechanism: steps must be positive, got %d", steps)
	}
	if !isPositiveFinite(targetEpsilon) {
		return nil, fmt.Errorf("dpmechanism: target epsilon must be finite and positive, got %g", targetEpsilon)
	}
	if !isPositiveFinite(alpha) || alpha <= 1 {
		return nil, fmt.Errorf("dpmechanism: alpha must be finite and > 1, got %g", alpha)
	}
	if rate == 0 {
		rate = 1
	}
	if math.IsNaN(rate) || math.IsInf(rate, 0) || rate <= 0 || rate > 1 {
		return nil, fmt.Errorf("dpmechanism: rate must be in (0,1], got %g", rate)
	}
	return &Plan{
		Sensitivity:   sensitivity,
		Delta:         delta,
		Steps:         steps,
		TargetEpsilon: targetEpsilon,
		Alpha:         alpha,
		Rate:          rate,
	}, nil
}

// Mechanism returns the calibrated mechanism with the minimum sigma that meets
// the plan's budget at Plan.Alpha.
func (p *Plan) Mechanism() (*SampledGaussian, error) {
	sigma, err := p.Sigma()
	if err != nil {
		return nil, err
	}
	return NewSampledGaussian(p.Sensitivity, sigma, p.Delta, p.Rate)
}

// Sigma returns the calibrated absolute noise standard deviation.
func (p *Plan) Sigma() (float64, error) {
	conversion := conversionTerm(p.Alpha, p.Delta)
	if p.TargetEpsilon <= conversion {
		return 0, fmt.Errorf(
			"dpmechanism: target epsilon %g must exceed the fixed conversion term %g at alpha %g",
			p.TargetEpsilon, conversion, p.Alpha,
		)
	}

	rdpTotal := func(sigma float64) (float64, error) {
		m, err := NewSampledGaussian(p.Sensitivity, sigma, p.Delta, p.Rate)
		if err != nil {
			return 0, err
		}
		rdp, err := m.RDP(p.Alpha)
		if err != nil {
			return 0, err
		}
		return float64(p.Steps) * rdp, nil
	}

	lo := 1e-12
	hi := 1.0
	for {
		total, err := rdpTotal(hi)
		if err != nil {
			return 0, err
		}
		if total+conversion <= p.TargetEpsilon {
			break
		}
		hi *= 2
		if math.IsInf(hi, 0) || hi > 1e12 {
			return 0, fmt.Errorf(
				"dpmechanism: could not calibrate sigma to target epsilon %g (alpha %g, steps %d, rate %g)",
				p.TargetEpsilon, p.Alpha, p.Steps, p.Rate,
			)
		}
	}
	for i := 0; i < 200; i++ {
		mid := (lo + hi) / 2
		total, err := rdpTotal(mid)
		if err != nil {
			return 0, err
		}
		if total+conversion <= p.TargetEpsilon {
			hi = mid
		} else {
			lo = mid
		}
		if hi-lo <= 1e-12*math.Max(1, hi) {
			break
		}
	}
	return hi, nil
}

// Epsilon returns the composed (epsilon, delta) bound at the calibrated sigma.
func (p *Plan) Epsilon() (float64, error) {
	m, err := p.Mechanism()
	if err != nil {
		return 0, err
	}
	rdp, err := m.RDP(p.Alpha)
	if err != nil {
		return 0, err
	}
	return float64(p.Steps)*rdp + conversionTerm(p.Alpha, p.Delta), nil
}
