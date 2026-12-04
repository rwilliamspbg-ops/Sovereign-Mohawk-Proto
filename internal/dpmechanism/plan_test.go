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
	"testing"
)

func TestPlanPlainGaussianMatchesClosedForm(t *testing.T) {
	const (
		sensitivity = 1.0
		delta       = 1e-5
		steps       = 100
		target      = 2.0
		alpha       = 10.0
	)
	plan, err := NewPlan(sensitivity, delta, steps, target, alpha, 0)
	if err != nil {
		t.Fatalf("NewPlan: %v", err)
	}
	sigma, err := plan.Sigma()
	if err != nil {
		t.Fatalf("Sigma: %v", err)
	}
	conversion := math.Log(1/delta) / (alpha - 1)
	want := math.Sqrt(float64(steps) * alpha * sensitivity * sensitivity / (2 * (target - conversion)))
	if math.Abs(sigma-want) > 1e-9*want {
		t.Fatalf("calibrated sigma = %g, closed form = %g", sigma, want)
	}
	eps, err := plan.Epsilon()
	if err != nil {
		t.Fatalf("Epsilon: %v", err)
	}
	if eps > target+1e-9 {
		t.Fatalf("calibrated epsilon = %g, want <= %g", eps, target)
	}
}

func TestPlanSampledAmplifies(t *testing.T) {
	const (
		sensitivity = 1.0
		delta       = 1e-5
		steps       = 100
		target      = 2.0
		alpha       = 10.0
	)
	plain, err := NewPlan(sensitivity, delta, steps, target, alpha, 1)
	if err != nil {
		t.Fatalf("NewPlan(plain): %v", err)
	}
	sampled, err := NewPlan(sensitivity, delta, steps, target, alpha, 0.1)
	if err != nil {
		t.Fatalf("NewPlan(sampled): %v", err)
	}
	plainSigma, err := plain.Sigma()
	if err != nil {
		t.Fatalf("plain Sigma: %v", err)
	}
	sampledSigma, err := sampled.Sigma()
	if err != nil {
		t.Fatalf("sampled Sigma: %v", err)
	}
	if sampledSigma >= plainSigma {
		t.Fatalf("sampled sigma %g should be below plain sigma %g", sampledSigma, plainSigma)
	}
	if eps, err := sampled.Epsilon(); err != nil {
		t.Fatalf("sampled Epsilon: %v", err)
	} else if eps > target+1e-9 {
		t.Fatalf("sampled epsilon = %g, want <= %g", eps, target)
	}
}

func TestPlanRejectsTargetBelowConversion(t *testing.T) {
	plan, err := NewPlan(1, 1e-5, 10, 1.0, 10, 1)
	if err != nil {
		t.Fatalf("NewPlan: %v", err)
	}
	if _, err := plan.Sigma(); err == nil {
		t.Fatal("Sigma with target below the conversion term = nil error, want rejection")
	}
}

func TestPlanRejectsInvalidPlans(t *testing.T) {
	for _, tc := range []struct {
		name  string
		steps int
		rate  float64
		alpha float64
	}{
		{"zero steps", 0, 1, 10},
		{"negative steps", -1, 1, 10},
		{"rate above one", 10, 1.5, 10},
		{"negative rate", 10, -0.1, 10},
		{"alpha one", 10, 1, 1},
		{"alpha below one", 10, 1, 0.5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewPlan(1, 1e-5, tc.steps, 2, tc.alpha, tc.rate); err == nil {
				t.Fatal("NewPlan accepted an invalid plan")
			}
		})
	}
	for _, tc := range []struct {
		name  string
		sens  float64
		delta float64
	}{
		{"zero sensitivity", 0, 1e-5},
		{"negative sensitivity", -1, 1e-5},
		{"zero delta", 1, 0},
		{"delta one", 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewPlan(tc.sens, tc.delta, 10, 2, 10, 1); err == nil {
				t.Fatal("NewPlan accepted an invalid sensitivity/delta")
			}
		})
	}
}

func TestPlanTightTargetRequiresMoreNoise(t *testing.T) {
	loose, err := NewPlan(1, 1e-5, 100, 1.9, 10, 1)
	if err != nil {
		t.Fatalf("NewPlan(loose): %v", err)
	}
	tight, err := NewPlan(1, 1e-5, 100, 1.5, 10, 1)
	if err != nil {
		t.Fatalf("NewPlan(tight): %v", err)
	}
	looseSigma, err := loose.Sigma()
	if err != nil {
		t.Fatalf("loose Sigma: %v", err)
	}
	tightSigma, err := tight.Sigma()
	if err != nil {
		t.Fatalf("tight Sigma: %v", err)
	}
	if tightSigma <= looseSigma {
		t.Fatalf("tight sigma %g should exceed loose sigma %g", tightSigma, looseSigma)
	}
	if eps, err := tight.Epsilon(); err != nil {
		t.Fatalf("tight Epsilon: %v", err)
	} else if eps > 1.5+1e-9 {
		t.Fatalf("tight epsilon = %g, want <= 1.5", eps)
	}
}
