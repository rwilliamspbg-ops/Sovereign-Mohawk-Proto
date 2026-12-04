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

func TestSampledGaussianAlpha2MatchesClosedForm(t *testing.T) {
	const (
		rate  = 0.1
		sigma = 2.0
	)
	got, err := sampledGaussianRDP(2, rate, sigma)
	if err != nil {
		t.Fatalf("sampledGaussianRDP: %v", err)
	}
	want := math.Log(1 + rate*rate*(math.Exp(1/(sigma*sigma))-1))
	if math.Abs(got-want) > 1e-12*math.Max(1, math.Abs(want)) {
		t.Fatalf("alpha=2 RDP = %g, want %g", got, want)
	}
}

func TestSampledGaussianRateOneEqualsGaussian(t *testing.T) {
	g, err := NewGaussian(2, 3, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	s, err := NewSampledGaussian(2, 3, 1e-5, 1)
	if err != nil {
		t.Fatalf("NewSampledGaussian: %v", err)
	}
	for _, alpha := range []float64{1.5, 2, 10, 100} {
		want, err := g.RDP(alpha)
		if err != nil {
			t.Fatalf("Gaussian RDP(%g): %v", alpha, err)
		}
		got, err := s.RDP(alpha)
		if err != nil {
			t.Fatalf("Sampled RDP(%g): %v", alpha, err)
		}
		if math.Abs(got-want) > 1e-12*math.Max(1, math.Abs(want)) {
			t.Errorf("alpha=%g: sampled RDP = %g, Gaussian RDP = %g", alpha, got, want)
		}
	}
}

func TestSampledGaussianNonIntegerUsesUnamplifiedBound(t *testing.T) {
	g, err := NewGaussian(1, 2, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	s, err := NewSampledGaussian(1, 2, 1e-5, 0.1)
	if err != nil {
		t.Fatalf("NewSampledGaussian: %v", err)
	}
	got, err := s.RDP(10.5)
	if err != nil {
		t.Fatalf("Sampled RDP: %v", err)
	}
	want, err := g.RDP(10.5)
	if err != nil {
		t.Fatalf("Gaussian RDP: %v", err)
	}
	if math.Abs(got-want) > 1e-15 {
		t.Fatalf("non-integer RDP = %g, want conservative unamplified bound %g", got, want)
	}
}

func TestSampledGaussianLargeAlphaFallsBack(t *testing.T) {
	g, err := NewGaussian(1, 2, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	s, err := NewSampledGaussian(1, 2, 1e-5, 0.1)
	if err != nil {
		t.Fatalf("NewSampledGaussian: %v", err)
	}
	// The exact formula is implemented for integer alpha <= 1024; beyond
	// that the unamplified Gaussian RDP is the documented conservative bound.
	got, err := s.RDP(2048)
	if err != nil {
		t.Fatalf("Sampled RDP: %v", err)
	}
	want, err := g.RDP(2048)
	if err != nil {
		t.Fatalf("Gaussian RDP: %v", err)
	}
	if math.Abs(got-want) > 1e-15 {
		t.Fatalf("alpha=2048 RDP = %g, want unamplified bound %g", got, want)
	}
}

func TestSampledGaussianRejectsInvalidRate(t *testing.T) {
	for _, rate := range []float64{0, -0.1, 1.1, math.NaN(), math.Inf(1)} {
		if _, err := NewSampledGaussian(1, 1, 1e-5, rate); err == nil {
			t.Errorf("NewSampledGaussian(rate=%g) = nil error, want rejection", rate)
		}
	}
}

func TestSampledGaussianRejectsInvalidAlpha(t *testing.T) {
	if _, err := sampledGaussianRDP(1, 0.1, 2); err == nil {
		t.Error("sampledGaussianRDP(alpha=1) = nil error, want rejection")
	}
	if _, err := sampledGaussianRDP(2, 0, 2); err == nil {
		t.Error("sampledGaussianRDP(rate=0) = nil error, want rejection")
	}
	if _, err := sampledGaussianRDP(2, 0.1, 0); err == nil {
		t.Error("sampledGaussianRDP(sigma=0) = nil error, want rejection")
	}
}
