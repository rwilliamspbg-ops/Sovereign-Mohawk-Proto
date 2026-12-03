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

func TestGaussianRDPMatchesClosedForm(t *testing.T) {
	for _, tc := range []struct {
		name        string
		sensitivity float64
		sigma       float64
		alpha       float64
	}{
		{"unit", 1, 1, 10},
		{"scaled sensitivity", 2, 3, 4},
		{"small sensitivity", 0.5, 2, 100},
		{"large sensitivity", 10, 0.25, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := NewGaussian(tc.sensitivity, tc.sigma, 1e-5)
			if err != nil {
				t.Fatalf("NewGaussian: %v", err)
			}
			got, err := g.RDP(tc.alpha)
			if err != nil {
				t.Fatalf("RDP: %v", err)
			}
			want := tc.alpha * tc.sensitivity * tc.sensitivity / (2 * tc.sigma * tc.sigma)
			if math.Abs(got-want) > 1e-12*math.Max(1, math.Abs(want)) {
				t.Fatalf("RDP(%g) = %g, want %g", tc.alpha, got, want)
			}
		})
	}
}

func TestGaussianEpsilonConversion(t *testing.T) {
	const alpha = 10
	const delta = 1e-5
	g, err := NewGaussian(1, 2, delta)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	rdp, err := g.RDP(alpha)
	if err != nil {
		t.Fatalf("RDP: %v", err)
	}
	want := rdp + math.Log(1/delta)/(alpha-1)
	got, err := g.Epsilon(alpha, delta)
	if err != nil {
		t.Fatalf("Epsilon: %v", err)
	}
	if math.Abs(got-want) > 1e-12*math.Max(1, math.Abs(want)) {
		t.Fatalf("Epsilon = %g, want %g", got, want)
	}
}

func TestGaussianRejectsInvalidParams(t *testing.T) {
	for _, tc := range []struct {
		name        string
		sensitivity float64
		sigma       float64
		delta       float64
	}{
		{"zero sensitivity", 0, 1, 1e-5},
		{"negative sensitivity", -1, 1, 1e-5},
		{"nan sensitivity", math.NaN(), 1, 1e-5},
		{"infinite sensitivity", math.Inf(1), 1, 1e-5},
		{"zero sigma", 1, 0, 1e-5},
		{"negative sigma", 1, -1, 1e-5},
		{"infinite sigma", 1, math.Inf(1), 1e-5},
		{"zero delta", 1, 1, 0},
		{"delta one", 1, 1, 1},
		{"negative delta", 1, 1, -1e-5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewGaussian(tc.sensitivity, tc.sigma, tc.delta); err == nil {
				t.Fatal("expected NewGaussian to reject invalid parameters")
			}
		})
	}
}

func TestGaussianRejectsInvalidAlpha(t *testing.T) {
	g, err := NewGaussian(1, 1, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	for _, alpha := range []float64{1, 0.5, 0, -1, math.Inf(1), math.NaN()} {
		if _, err := g.RDP(alpha); err == nil {
			t.Errorf("RDP(%g) = nil error, want rejection", alpha)
		}
	}
}

func TestGaussianNoiseMultiplier(t *testing.T) {
	g, err := NewGaussian(2, 6, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	if got, want := g.NoiseMultiplier(), 3.0; math.Abs(got-want) > 1e-12 {
		t.Fatalf("NoiseMultiplier = %g, want %g", got, want)
	}
}
