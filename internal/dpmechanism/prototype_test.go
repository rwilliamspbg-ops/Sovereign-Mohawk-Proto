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
	"math"
	"math/rand"
	"testing"
)

// TestPrototypeEndToEndAccounting is the prototype accounting check called
// for by docs/ZK_CLARITY_DP_BOUNDARY.md. It simulates central DP-SGD: each
// client's update is clipped to C, the clipped updates are averaged, and the
// average is released once per round with Gaussian noise calibrated for a
// Poisson-sampled Gaussian mechanism with rate q. The mechanism records the
// same sampled-Gaussian steps against the existing internal.RDPAccountant.
//
// This is an accounting check, not a privacy audit: it does not estimate
// empirical privacy loss, and it does not turn the ZK circuit into a DP
// mechanism. The circuit remains a deterministic relation.
func TestPrototypeEndToEndAccounting(t *testing.T) {
	const (
		dim      = 8
		clipNorm = 1.0
		clients  = 100
		rounds   = 50
		rate     = 0.2
		delta    = 1e-5
		target   = 2.0
		alpha    = 10.0
	)
	// Replace-one sensitivity of the average of n clipped updates:
	// two clipped clients can differ by 2*C, divided by n.
	sensitivity := 2 * clipNorm / float64(clients)

	plan, err := NewPlan(sensitivity, delta, rounds, target, alpha, rate)
	if err != nil {
		t.Fatalf("NewPlan: %v", err)
	}
	sigma, err := plan.Sigma()
	if err != nil {
		t.Fatalf("Plan.Sigma: %v", err)
	}

	m := newTestMechanism(t, Config{
		Dim:             dim,
		ClipNorm:        clipNorm,
		NoiseMultiplier: sigma / sensitivity,
		Rate:            rate,
		Sensitivity:     sensitivity,
		MaxEpsilon:      target,
		Delta:           delta,
		Alpha:           alpha,
	})

	rng := rand.New(rand.NewSource(7))
	for round := 0; round < rounds; round++ {
		sum := make([]float64, dim)
		for c := 0; c < clients; c++ {
			grad := make([]float64, dim)
			for j := range grad {
				grad[j] = rng.NormFloat64()
			}
			clipped, _, _, err := ClipVector(grad, clipNorm)
			if err != nil {
				t.Fatalf("clip client %d: %v", c, err)
			}
			for j := range clipped {
				sum[j] += clipped[j]
			}
		}
		avg := make([]float64, dim)
		for j := range sum {
			avg[j] = sum[j] / float64(clients)
		}
		if _, err := m.Step(avg); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
	}

	if got := m.accountant.Steps(); got != rounds {
		t.Fatalf("accountant steps = %d, want %d", got, rounds)
	}
	if got := m.accountant.Epsilon(); got > target+1e-9 {
		t.Fatalf("accountant epsilon = %g, want <= %g", got, target)
	}
	planEpsilon, err := plan.Epsilon()
	if err != nil {
		t.Fatalf("Plan.Epsilon: %v", err)
	}
	t.Logf("prototype: sigma=%g, plan epsilon=%g, accountant epsilon=%g, steps=%d",
		sigma, planEpsilon, m.accountant.Epsilon(), m.accountant.Steps())
	if math.Abs(planEpsilon-m.accountant.Epsilon()) > 1e-9 {
		t.Fatalf("plan epsilon = %g, accountant epsilon = %g; the plan and ledger disagree", planEpsilon, m.accountant.Epsilon())
	}
}
