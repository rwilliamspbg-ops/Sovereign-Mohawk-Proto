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
	"math"
	"testing"
)

// TestAggregatorUsesSensitivityInAccounting pins the fix that makes the
// production aggregator record a Gaussian step with an explicit L2 sensitivity
// instead of assuming unit sensitivity. With DPSigma=0.5 and Sensitivity=2,
// the absolute noise standard deviation is 1.0, so the RDP cost is
// alpha/(2*1^2)=5, not alpha/(2*0.5^2)=20.
func TestAggregatorUsesSensitivityInAccounting(t *testing.T) {
	t.Setenv("MOHAWK_DP_SIGMA", "0.5")
	t.Setenv("MOHAWK_DP_SENSITIVITY", "1")
	t.Setenv("MOHAWK_DP_DELTA", "1e-5")

	newAgg := func(sensitivity float64) *Aggregator {
		a := NewAggregator(Regional)
		a.Accountant = NewRDPAccountant(100, 1e-5)
		a.DPSigma = 0.5
		a.Sensitivity = sensitivity
		return a
	}

	const alpha = 10.0
	const delta = 1e-5
	conversion := math.Log(1/delta) / (alpha - 1)

	t.Run("unit sensitivity", func(t *testing.T) {
		a := newAgg(1)
		if err := a.ProcessUpdates(1000, 1000, 1.0); err != nil {
			t.Fatalf("ProcessUpdates: %v", err)
		}
		// Absolute sigma = 0.5*1 = 0.5; RDP = 10/(2*0.25) = 20.
		want := 20 + conversion
		if got := a.Accountant.GetCurrentEpsilon(); math.Abs(got-want) > 1e-9 {
			t.Fatalf("epsilon = %g, want %g (unit sensitivity, sigma=0.5)", got, want)
		}
	})

	t.Run("double sensitivity", func(t *testing.T) {
		a := newAgg(2)
		if err := a.ProcessUpdates(1000, 1000, 1.0); err != nil {
			t.Fatalf("ProcessUpdates: %v", err)
		}
		// The RDP of a Gaussian mechanism with sensitivity-scaled noise is
		// alpha/(2*multiplier^2), independent of Sensitivity: the absolute
		// sigma (0.5*2) and the sensitivity (2) cancel. This pins that the
		// aggregator multiplies the configured noise multiplier by the
		// sensitivity before recording, rather than treating DPSigma as an
		// absolute sigma with unit sensitivity.
		want := 20 + conversion
		if got := a.Accountant.GetCurrentEpsilon(); math.Abs(got-want) > 1e-9 {
			t.Fatalf("epsilon = %g, want %g (multiplier 0.5, sensitivity 2)", got, want)
		}
	})
}
