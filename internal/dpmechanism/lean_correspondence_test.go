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
	"math/big"
	"testing"
)

// This file pins the Go Gaussian mechanism's RDP value to the exact rational
// values produced by the Lean-formalized Gaussian mechanism bound.
//
// Lean counterpart: LeanFormalization.GaussianMechanism
// (proofs/LeanFormalization/GaussianMechanism.lean), traceability-matrix row 50.
// The exact Lean declarations this test corresponds to are:
//
//	gaussianMechanism_rdp
//	    D_alpha(M(x) || M(x')) <= alpha * Delta^2 / (2 * sigma^2)
//	    for adjacent inputs with |q x - q x'| <= Delta.
//	gaussianRDPBound_measure_general
//	    the exact divergence alpha * (m2 - m1)^2 / (2 * sigma^2) of two normals
//	    with equal variance and arbitrary means, from which the bound follows.
//
// WHAT THIS IS, AND WHAT IT IS NOT. Lean cannot invoke Go (and Go cannot invoke
// Lean), so this is NOT a machine-checked cross-language equality. It is a
// *pinned empirical correspondence*: the exact rational values the Lean
// expression produces on four fixed inputs are written below, and the Go
// implementation is asserted to return exactly those rationals. If either side's
// formula drifts, this pin fails.
//
// The comparison is exact, with no floating-point tolerance: the returned
// float64 is converted with big.Rat.SetFloat64, which yields the *exact*
// rational value of the float (never an approximation), and compared against the
// expected rational with Cmp == 0. SetFloat64 returns nil only for non-finite
// inputs (+/-Inf and NaN); every finite float64 has an exact rational value.

// leanRow is one input to both the Lean expression and the Go implementation,
// together with the exact rational results the Lean side produces.
type leanRow struct {
	name        string
	sensitivity float64
	sigma       float64
	alpha       float64
	wantRDP     string // exact rational alpha*Delta^2/(2*sigma^2), as a string
	wantNoise   string // exact rational Sigma/Sensitivity, as a string
}

// leanRows are the four fixed inputs the correspondence is pinned on. The want
// values are the exact rationals of the Lean expression alpha*Delta^2/(2*sigma^2):
//
//	(1,1,10) -> 10*1^2/(2*1^2) = 5
//	(3,2,2)  -> 2*9/(2*4)      = 9/4
//	(2,4,4)  -> 4*4/(2*16)     = 1/2
//	(1,2,8)  -> 8*1/(2*4)      = 1
var leanRows = []leanRow{
	{"unit", 1, 1, 10, "5", "1"},
	{"scaled sensitivity", 3, 2, 2, "9/4", "2/3"},
	{"scaled sigma", 2, 4, 4, "1/2", "2"},
	{"unit sensitivity large alpha", 1, 2, 8, "1", "2"},
}

func mustRat(t *testing.T, s string) *big.Rat {
	t.Helper()
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		t.Fatalf("invalid expected rational %q", s)
	}
	return r
}

// TestGaussianRDPMatchesLeanMechanismBound asserts the Go RDP value equals, as an
// exact rational, the value produced by gaussianMechanism_rdp /
// gaussianRDPBound_measure_general on each pinned input.
func TestGaussianRDPMatchesLeanMechanismBound(t *testing.T) {
	for _, tc := range leanRows {
		t.Run(tc.name, func(t *testing.T) {
			g, err := NewGaussian(tc.sensitivity, tc.sigma, 1e-5)
			if err != nil {
				t.Fatalf("NewGaussian: %v", err)
			}
			got, err := g.RDP(tc.alpha)
			if err != nil {
				t.Fatalf("RDP: %v", err)
			}
			gotRat := new(big.Rat).SetFloat64(got)
			if gotRat == nil {
				t.Fatalf("RDP(%g) = %g is not finite; cannot convert to an exact rational", tc.alpha, got)
			}
			want := mustRat(t, tc.wantRDP)
			if gotRat.Cmp(want) != 0 {
				t.Fatalf("RDP(%g) = %s (from %g), want the Lean rational %s",
					tc.alpha, gotRat.RatString(), got, want.RatString())
			}
		})
	}
}

// TestGaussianNoiseMultiplierMatchesLeanRows pins NoiseMultiplier = Sigma/Sensitivity
// on the same rows: 1, 2/3, 2, 2.
func TestGaussianNoiseMultiplierMatchesLeanRows(t *testing.T) {
	for _, tc := range leanRows {
		t.Run(tc.name, func(t *testing.T) {
			g, err := NewGaussian(tc.sensitivity, tc.sigma, 1e-5)
			if err != nil {
				t.Fatalf("NewGaussian: %v", err)
			}
			got := g.NoiseMultiplier()
			gotRat := new(big.Rat).SetFloat64(got)
			if gotRat == nil {
				t.Fatalf("NoiseMultiplier() = %g is not finite", got)
			}
			want := mustRat(t, tc.wantNoise)
			// Sigma/Sensitivity is a ratio of two inputs and need not be a dyadic
			// rational: 2/3 has no exact float64. For such rows the exact-rational
			// pin is the correctly-rounded IEEE-754 value of the rational, which is
			// still compared exactly (Cmp == 0), with no tolerance.
			wantFloat, exact := want.Float64()
			if exact {
				if gotRat.Cmp(want) != 0 {
					t.Fatalf("NoiseMultiplier() = %s (from %g), want %s",
						gotRat.RatString(), got, want.RatString())
				}
				return
			}
			wantRat := new(big.Rat).SetFloat64(wantFloat)
			if wantRat == nil {
				t.Fatalf("expected NoiseMultiplier %s is not finite as float64", want.RatString())
			}
			if gotRat.Cmp(wantRat) != 0 {
				t.Fatalf("NoiseMultiplier() = %s (from %g), want the correctly-rounded float64 of %s (= %s)",
					gotRat.RatString(), got, want.RatString(), wantRat.RatString())
			}
		})
	}
}

// TestGaussianRDPRejectsVarianceForSigma is the negative control: it shows the pin
// above can actually fail. A common confusion is to treat sigma as the *variance*
// rather than the standard deviation, giving alpha*Delta^2/(2*sigma) instead of
// alpha*Delta^2/(2*sigma^2). On the (sensitivity=3, sigma=2, alpha=2) row the two
// differ: correct 2*9/(2*4) = 9/4 = 2.25, wrong 2*9/(2*2) = 9/2 = 4.5. We assert
// the Go implementation returns the correct value and NOT the wrong one, so the
// pin discriminates between the two formulas.
func TestGaussianRDPRejectsVarianceForSigma(t *testing.T) {
	const sensitivity, sigma, alpha float64 = 3, 2, 2

	g, err := NewGaussian(sensitivity, sigma, 1e-5)
	if err != nil {
		t.Fatalf("NewGaussian: %v", err)
	}
	got, err := g.RDP(alpha)
	if err != nil {
		t.Fatalf("RDP: %v", err)
	}
	gotRat := new(big.Rat).SetFloat64(got)
	if gotRat == nil {
		t.Fatalf("RDP(%g) = %g is not finite", alpha, got)
	}

	correct := new(big.Rat).SetFrac64(
		int64(alpha)*int64(sensitivity)*int64(sensitivity),
		int64(2)*int64(sigma)*int64(sigma),
	)
	wrong := new(big.Rat).SetFrac64(
		int64(alpha)*int64(sensitivity)*int64(sensitivity),
		int64(2)*int64(sigma),
	)

	if correct.Cmp(wrong) == 0 {
		t.Fatalf("test setup is wrong: the correct and sigma-as-variance rationals coincide")
	}
	if gotRat.Cmp(correct) != 0 {
		t.Fatalf("RDP(%g) = %s, want the Lean rational %s", alpha, gotRat.RatString(), correct.RatString())
	}
	if gotRat.Cmp(wrong) == 0 {
		t.Fatalf("RDP(%g) = %s equals the sigma-as-variance value %s; the pin does not discriminate",
			alpha, gotRat.RatString(), wrong.RatString())
	}
}
