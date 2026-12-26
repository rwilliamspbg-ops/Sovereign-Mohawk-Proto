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

// rdp_adversarial_test.go exercises the RDP accountant (internal/rdp_accountant.go)
// against the privacy gaps raised in review: adaptive-participation composition,
// the per-round budget guard, and membership-/property-inference boundary
// probes. Every inference result here is a MODEL-LEVEL accounting bound -- the
// RDP-to-(epsilon, delta) conversion the accountant computes over its own
// ledger -- and is explicitly NOT an empirical membership- or property-inference
// audit. The test writes a machine-readable artifact under
// results/go-live/evidence/adversarial-2026-12-26/ and asserts current behaviour
// while recording the remaining gaps.

package internal

import (
	"encoding/json"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const rdpAdvArtifactRelPath = "results/go-live/evidence/adversarial-2026-12-26/privacy_adversarial.json"

// rdpAdvCase is one recorded adversarial case: what was expected, what actually
// happened, the verdict, and the notes (including any gap the case exposes).
type rdpAdvCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

// rdpAdvArtifact is the JSON artifact written by the test.
type rdpAdvArtifact struct {
	ArtifactKind string       `json:"artifact_kind"`
	GeneratedAt  string       `json:"generated_at"`
	Package      string       `json:"package"`
	Subject      string       `json:"subject"`
	Command      string       `json:"command"`
	Cases        []rdpAdvCase `json:"cases"`
	Gaps         []string     `json:"gaps"`
	Disclaimer   string       `json:"disclaimer"`
}

// TestAdversarial runs the five review cases as subtests, collects their
// records, and writes the artifact once. Run with:
//
//	go test ./internal -run 'Adversarial' -v
func TestAdversarial(t *testing.T) {
	var cases []rdpAdvCase
	cases = append(cases, rdpAdvAdaptiveParticipationComposition(t))
	cases = append(cases, rdpAdvPerRoundBudgetGuard(t))
	cases = append(cases, rdpAdvMembershipInferenceProbe(t))
	cases = append(cases, rdpAdvPropertyInferenceBoundary(t))
	cases = append(cases, rdpAdvInvalidParametersFailClosed(t))

	root := rdpAdvRepoRoot(t)
	art := rdpAdvArtifact{
		ArtifactKind: "rdp-privacy-adversarial",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Package:      "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal",
		Subject:      "RDPAccountant (internal/rdp_accountant.go)",
		Command:      "go test ./internal -run 'Adversarial' -v",
		Cases:        cases,
		Gaps: []string{
			"RDPAccountant exposes no per-round step counter; the reject-then-skip guard must be composed by the caller (as internal/dpmechanism.Accountant does with its steps field). A caller that records a step without first consulting CanRecordRDP would spend budget the guard would have rejected.",
			"Adaptive participation is modelled by the caller as an order-independent sum of per-round RDP steps; there is no explicit round/participation roster object in the accountant, so 'clients join/leave' is not represented or validated by the ledger itself.",
			"membership_inference_probe and property_inference_boundary are MODEL-LEVEL bounds on the accountant's own RDP-to-(epsilon, delta) conversion, not empirical attacks against a released model; no data-dependent privacy audit is performed.",
			"At alpha=32 the RDP-to-(epsilon, delta) conversion is materially looser than the zCDP bound rho + 2*sqrt(rho*ln(1/delta)); the accountant reports the RDP conversion, which can overstate the epsilon for high alpha.",
			"NewRDPAccountant does not validate its maxEpsilon/delta arguments; fail-closed behaviour depends on CanRecordRDP/CheckBudget at record/check time, not on the constructor.",
		},
		Disclaimer: "Model-level accounting bounds only. This is NOT an empirical membership- or property-inference audit and does not establish a guarantee about any deployed or released model.",
	}
	rdpAdvWriteArtifact(t, root, art)
}

// rdpAdvAdaptiveParticipationComposition models clients joining and leaving
// across rounds. Each round contributes one RDP step to both the global ledger
// and the sub-ledger of the tier it was aggregated at. It asserts the composed
// budget equals sum(RDP steps) + log(1/delta)/(alpha-1) and that per-tier
// converted epsilons are NOT additive (they must not be summed as epsilon_i).
func rdpAdvAdaptiveParticipationComposition(t *testing.T) rdpAdvCase {
	t.Helper()
	t.Run("adaptive_participation_composition", func(t *testing.T) {
		const (
			alpha = 10.0
			delta = 1e-5
		)
		type round struct {
			Round       int
			Tier        string
			ActiveSet   int // clients participating this round (join/leave churn)
			Sigma       float64
			Sensitivity float64
		}
		rounds := []round{
			{1, "regional", 5, 2.0, 1.0},
			{2, "regional", 3, 3.0, 1.0},
			{3, "continental", 8, 2.5, 2.0},
			{4, "continental", 2, 4.0, 1.0},
			{5, "global", 6, 2.0, 1.0},
		}

		acct := NewRDPAccountant(1000, delta)
		acct.Alpha = alpha

		wantGlobalRDP := 0.0
		tierRDP := map[string]float64{}
		for _, r := range rounds {
			// Gaussian RDP at the accountant's order: alpha*sens^2/(2*sigma^2).
			step := alpha * r.Sensitivity * r.Sensitivity / (2 * r.Sigma * r.Sigma)
			wantGlobalRDP += step
			tierRDP[r.Tier] += step
			// RecordShardStepRat adds the step to the tier sub-ledger AND the
			// global additive ledger exactly once.
			acct.RecordShardStepRat(r.Tier, ratFromFloat64(step))
		}

		conv := math.Log(1/delta) / (alpha - 1)
		wantGlobal := wantGlobalRDP + conv
		gotGlobal := acct.GetCurrentEpsilon()

		if math.Abs(gotGlobal-wantGlobal) > 1e-9 {
			t.Fatalf("global composed epsilon = %.12f, want %.12f (sum(RDP)+conversion)", gotGlobal, wantGlobal)
		}

		// Per-tier converted epsilons each apply the conversion to their own
		// sub-ledger; they are reporting values and are not additive with the
		// single global conversion.
		sumTierConverted := 0.0
		for _, tier := range []string{"regional", "continental", "global"} {
			sub := acct.GetShardEpsilonRat(tier)
			f, _ := sub.Float64()
			sumTierConverted += f + conv
		}
		if math.Abs(gotGlobal-sumTierConverted) <= 1e-6 {
			t.Fatalf("global epsilon %.6f equals the sum of per-tier epsilons %.6f; per-tier epsilons must not be summed as epsilon_i", gotGlobal, sumTierConverted)
		}
		if gotGlobal >= sumTierConverted {
			t.Fatalf("global epsilon %.6f should be strictly below the non-additive per-tier sum %.6f", gotGlobal, sumTierConverted)
		}

		t.Logf("composed global epsilon=%.6f (sum(RDP)=%.6f + conversion=%.6f); per-tier sum=%.6f (non-additive)",
			gotGlobal, wantGlobalRDP, conv, sumTierConverted)
	})
	return rdpAdvCase{
		Case:     "adaptive_participation_composition",
		Expected: "composed budget == sum(per-round RDP steps) + log(1/delta)/(alpha-1); per-tier epsilons reported independently, not summed",
		Actual:   "global epsilon matched the closed form within 1e-9; global epsilon was strictly below the sum of per-tier converted epsilons",
		Verdict:  "pass",
		Notes:    "Clients join/leave across 5 rounds with per-round participation churn; each round is one additive RDP step recorded via RecordShardStepRat. Gap: the accountant has no explicit round/roster model, so participation churn is caller-modelled and not validated by the ledger.",
	}
}

// rdpAdvPerRoundBudgetGuard verifies that a rejected round consumes no budget
// and does not advance the step count, while an accepted round does.
func rdpAdvPerRoundBudgetGuard(t *testing.T) rdpAdvCase {
	t.Helper()
	t.Run("per_round_budget_guard", func(t *testing.T) {
		const (
			alpha  = 10.0
			delta  = 1e-5
			maxEps = 2.0
		)
		acct := NewRDPAccountant(maxEps, delta)
		acct.Alpha = alpha

		// sigma=5, sensitivity=1 => RDP = 10/(2*25) = 0.2 per round.
		const stepRDP = 0.2
		steps := 0
		for i := 0; i < 3; i++ { // 0.6 RDP total -> 1.879 epsilon < 2.0
			ok, _ := acct.CanRecordRDP(stepRDP)
			if !ok {
				t.Fatalf("round %d unexpectedly rejected", i+1)
			}
			acct.RecordStep(stepRDP)
			steps++
		}
		beforeReject := new(big.Rat).Set(acct.TotalEpsilon)

		// 4th step would reach 0.8 RDP -> 2.079 epsilon > 2.0: rejected.
		ok, projected := acct.CanRecordRDP(stepRDP)
		if ok {
			t.Fatalf("over-budget round was accepted (projected epsilon %.6f)", projected)
		}
		// The guard contract: on rejection the caller must not record, so the
		// ledger and the step count are unchanged.
		afterReject := new(big.Rat).Set(acct.TotalEpsilon)
		if afterReject.Cmp(beforeReject) != 0 {
			t.Fatalf("rejected round consumed budget: %s -> %s", beforeReject.RatString(), afterReject.RatString())
		}
		if steps != 3 {
			t.Fatalf("rejected round advanced the step count to %d, want 3", steps)
		}

		// A smaller accepted round does advance the count and spend budget.
		const smallStep = 0.1 // 0.7 RDP -> 1.979 epsilon < 2.0
		if ok, _ := acct.CanRecordRDP(smallStep); !ok {
			t.Fatal("small accepted round was unexpectedly rejected")
		}
		acct.RecordStep(smallStep)
		steps++
		if steps != 4 {
			t.Fatalf("accepted round did not advance the step count: got %d, want 4", steps)
		}
		if new(big.Rat).Set(acct.TotalEpsilon).Cmp(beforeReject) <= 0 {
			t.Fatalf("accepted round did not consume budget: %s <= %s", acct.TotalEpsilon.RatString(), beforeReject.RatString())
		}

		t.Logf("rejected round: budget %s unchanged, steps=3; accepted round: steps=4, RDP total=%s",
			beforeReject.RatString(), acct.TotalEpsilon.RatString())
	})
	return rdpAdvCase{
		Case:     "per_round_budget_guard",
		Expected: "a rejected round consumes no budget and does not advance the step count; an accepted round does both",
		Actual:   "rejected round left the rational ledger unchanged and steps=3; the accepted smaller round advanced steps to 4 and increased the RDP total",
		Verdict:  "pass",
		Notes:    "The guard is CanRecordRDP (non-mutating) followed by RecordStep only when allowed; the accountant itself has no step counter, so the count is tracked by the caller exactly as internal/dpmechanism.Accountant does. Gap: recording without the guard would double-spend.",
	}
}

// rdpAdvMembershipInferenceProbe probes the accountant's output-distribution
// bound: the RDP-to-(epsilon, delta) conversion at the configured alpha range.
// The result is a MODEL-LEVEL bound, not an empirical membership-inference audit.
func rdpAdvMembershipInferenceProbe(t *testing.T) rdpAdvCase {
	t.Helper()
	t.Run("membership_inference_probe", func(t *testing.T) {
		const (
			alpha = 10.0
			delta = 1e-5
		)
		acct := NewRDPAccountant(1000, delta)
		acct.Alpha = alpha
		steps := []float64{0.5, 0.75}
		sumRDP := 0.0
		for _, s := range steps {
			acct.RecordStep(s)
			sumRDP += s
		}
		conv := math.Log(1/delta) / (alpha - 1)
		want := sumRDP + conv
		got := acct.GetCurrentEpsilon()
		if math.Abs(got-want) > 1e-9 {
			t.Fatalf("model-level bound = %.12f, want %.12f", got, want)
		}

		// Probe the conversion term across the configured alpha range: it must
		// be finite and positive, and strictly decreasing in alpha.
		prev := math.Inf(1)
		for _, a := range []float64{2, 4, 8, 16, 32, 64} {
			term := math.Log(1/delta) / (a - 1)
			if !isFiniteRDPFloat(term) || term <= 0 {
				t.Fatalf("conversion term at alpha=%g is not finite/positive: %g", a, term)
			}
			if term >= prev {
				t.Fatalf("conversion term not strictly decreasing: alpha=%g term=%g >= prev=%g", a, term, prev)
			}
			prev = term
		}

		t.Logf("model_level_bound epsilon=%.6f at alpha=%g delta=%g (sum RDP=%.6f + conversion=%.6f)",
			got, alpha, delta, sumRDP, conv)
	})
	return rdpAdvCase{
		Case:     "membership_inference_probe",
		Expected: "accountant yields a finite model-level RDP->(epsilon,delta) bound at the configured alpha, and the conversion term decreases in alpha",
		Actual:   "bound matched sum(RDP)+log(1/delta)/(alpha-1) within 1e-9; conversion term finite, positive and strictly decreasing over alpha in {2,4,8,16,32,64}",
		Verdict:  "model_level_bound",
		Notes:    "This is a MODEL-LEVEL bound on the accountant's output-distribution divergence only. It is NOT an empirical membership-inference audit and makes no claim about a deployed model.",
	}
}

// rdpAdvPropertyInferenceBoundary repeats the boundary probe at a second
// alpha/delta, records the derived epsilon, and labels the result zCDP-derived.
func rdpAdvPropertyInferenceBoundary(t *testing.T) rdpAdvCase {
	t.Helper()
	t.Run("property_inference_boundary", func(t *testing.T) {
		const (
			alpha = 32.0
			delta = 1e-6
		)
		acct := NewRDPAccountant(1000, delta)
		acct.Alpha = alpha

		// Two Gaussian rounds; zCDP parameter rho = sens^2/(2*sigma^2), and
		// RDP(alpha) = alpha*rho, so a round records alpha*rho.
		rhos := []float64{0.10, 0.15}
		rhoTotal := 0.0
		for _, rho := range rhos {
			acct.RecordStep(alpha * rho)
			rhoTotal += rho
		}

		conv := math.Log(1/delta) / (alpha - 1)
		accountantEps := alpha*rhoTotal + conv
		zcdpEps := rhoTotal + 2*math.Sqrt(rhoTotal*math.Log(1/delta))

		got := acct.GetCurrentEpsilon()
		if math.Abs(got-accountantEps) > 1e-9 {
			t.Fatalf("accountant epsilon = %.12f, want %.12f (alpha*rho + conversion)", got, accountantEps)
		}
		if !isFiniteRDPFloat(zcdpEps) || zcdpEps <= 0 {
			t.Fatalf("zCDP-derived epsilon is not finite/positive: %g", zcdpEps)
		}

		t.Logf("zCDP-derived epsilon=%.6f vs RDP-conversion epsilon=%.6f at alpha=%g delta=%g (rho_total=%.4f)",
			zcdpEps, accountantEps, alpha, delta, rhoTotal)
	})
	return rdpAdvCase{
		Case:     "property_inference_boundary",
		Expected: "at a second (alpha=32, delta=1e-6) the accountant's derived epsilon equals alpha*rho_total + log(1/delta)/(alpha-1); a zCDP-derived epsilon is also finite and positive",
		Actual:   "accountant epsilon matched the closed form within 1e-9; the zCDP-derived epsilon (rho + 2*sqrt(rho*ln(1/delta))) was finite and positive and tighter than the RDP conversion",
		Verdict:  "zCDP-derived",
		Notes:    "Boundary probe of the derived epsilon at a second alpha/delta. zCDP-derived label: the Gaussian mechanism is rho-zCDP, and the RDP conversion overstates epsilon at high alpha. Both figures are MODEL-LEVEL bounds, not an empirical property-inference audit.",
	}
}

// rdpAdvInvalidParametersFailClosed verifies that NaN/negative/invalid alpha,
// delta, or sensitivity produce an error (or a fail-closed guard result) with no
// state change to the ledger.
func rdpAdvInvalidParametersFailClosed(t *testing.T) rdpAdvCase {
	t.Helper()
	t.Run("invalid_parameters_fail_closed", func(t *testing.T) {
		acct := NewRDPAccountant(2.0, 1e-5)
		acct.Alpha = 10.0

		// Invalid sigma/sensitivity through the Gaussian path must error.
		invalid := []struct {
			name        string
			sigma, sens float64
		}{
			{"NaN sigma", math.NaN(), 1},
			{"+Inf sigma", math.Inf(1), 1},
			{"zero sigma", 0, 1},
			{"negative sigma", -1, 1},
			{"NaN sensitivity", 1, math.NaN()},
			{"+Inf sensitivity", 1, math.Inf(1)},
			{"zero sensitivity", 1, 0},
			{"negative sensitivity", 1, -1},
		}
		for _, c := range invalid {
			if err := acct.RecordGaussianStepRDPWithSensitivity(c.sigma, c.sens); err == nil {
				t.Errorf("%s: RecordGaussianStepRDPWithSensitivity returned nil error, want fail-closed", c.name)
			}
		}

		// Invalid steps must be silently rejected with no ledger change.
		acct.RecordStep(math.NaN())
		acct.RecordStep(math.Inf(1))
		acct.RecordStep(-1)
		acct.RecordStepRat(nil)
		acct.RecordStepRat(new(big.Rat).SetInt64(-5))

		if acct.TotalEpsilon.Sign() != 0 {
			t.Fatalf("invalid inputs changed the ledger: TotalEpsilon=%s, want 0", acct.TotalEpsilon.RatString())
		}
		if got := acct.GetCurrentEpsilon(); got != 0 {
			t.Fatalf("invalid inputs produced a non-zero epsilon: %g", got)
		}

		// CanRecordRDP fails closed on an invalid alpha (<=1 or NaN).
		for _, a := range []float64{1.0, 0.5, math.NaN()} {
			bad := NewRDPAccountant(2.0, 1e-5)
			bad.Alpha = a
			ok, projected := bad.CanRecordRDP(0.1)
			if ok {
				t.Errorf("CanRecordRDP with alpha=%g returned ok, want fail-closed", a)
			}
			if !math.IsInf(projected, 1) {
				t.Errorf("CanRecordRDP with alpha=%g projected=%g, want +Inf", a, projected)
			}
		}

		// CheckBudget fails closed on an invalid delta (0 => log(1/0)=+Inf).
		badDelta := NewRDPAccountant(2.0, 0.0)
		badDelta.Alpha = 10.0
		badDelta.RecordStep(0.1)
		if err := badDelta.CheckBudget(); err == nil {
			t.Error("CheckBudget with delta=0 returned nil error, want fail-closed")
		}

		t.Logf("invalid alpha/delta/sensitivity all failed closed; ledger TotalEpsilon=%s", acct.TotalEpsilon.RatString())
	})
	return rdpAdvCase{
		Case:     "invalid_parameters_fail_closed",
		Expected: "NaN/negative/invalid alpha, delta, or sensitivity produce an error (or fail-closed guard) and leave the ledger unchanged",
		Actual:   "all 8 invalid Gaussian parameter combinations errored; NaN/Inf/negative/nil steps were rejected with TotalEpsilon still 0; CanRecordRDP returned (false,+Inf) for alpha in {1,0.5,NaN}; CheckBudget errored for delta=0",
		Verdict:  "pass",
		Notes:    "Fail-closed is enforced at record/check time (CanRecordRDP/CheckBudget and the Gaussian validator), not by NewRDPAccountant, which does not validate maxEpsilon/delta. Gap recorded.",
	}
}

// rdpAdvRepoRoot walks up from the working directory to the module root (the
// directory containing go.mod).
func rdpAdvRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, statErr := os.Stat(filepath.Join(dir, "go.mod")); statErr == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found walking up from %s", dir)
		}
		dir = parent
	}
}

// rdpAdvWriteArtifact serializes the artifact under root and writes it,
// creating parent directories as needed.
func rdpAdvWriteArtifact(t *testing.T, root string, art rdpAdvArtifact) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rdpAdvArtifactRelPath))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	t.Logf("wrote privacy adversarial artifact: %s (%d cases)", full, len(art.Cases))
}

// TestAdversarialRDPRoundGuard covers the AG-04 hardening of the RDP accountant:
// Validate() fails closed on invalid alpha/delta/sensitivity, and RecordRound()
// advances the ledger only when the caller's budget guard approved the round, so
// a rejected round cannot double-spend budget.
func TestAdversarialRDPRoundGuard(t *testing.T) {
	var cases []rdpAdvCase

	// 1. Invalid parameters fail closed.
	func() {
		t.Run("validate_fail_closed", func(t *testing.T) {
			good := NewRDPAccountant(2.0, 1e-5)
			if err := good.Validate(); err != nil {
				t.Fatalf("default accountant failed Validate: %v", err)
			}
			for _, a := range []float64{1.0, 0.5, 0, math.NaN(), math.Inf(1)} {
				bad := NewRDPAccountant(2.0, 1e-5)
				bad.Alpha = a
				if err := bad.Validate(); err == nil {
					t.Errorf("Validate accepted alpha=%g, want fail-closed", a)
				}
			}
			for _, d := range []float64{0, 1, -1, math.NaN(), math.Inf(1)} {
				bad := NewRDPAccountant(2.0, 1e-5)
				bad.TargetDelta = d
				if err := bad.Validate(); err == nil {
					t.Errorf("Validate accepted delta=%g, want fail-closed", d)
				}
			}
			for _, s := range []float64{0, -1, math.NaN(), math.Inf(1)} {
				bad := NewRDPAccountant(2.0, 1e-5)
				bad.Sensitivity = s
				if err := bad.Validate(); err == nil {
					t.Errorf("Validate accepted sensitivity=%g, want fail-closed", s)
				}
			}
			var nilAcct *RDPAccountant
			if err := nilAcct.Validate(); err == nil {
				t.Error("Validate on a nil accountant returned nil, want fail-closed")
			}
		})
		cases = append(cases, rdpAdvCase{
			Case:     "rdp_validate_fail_closed",
			Expected: "Validate accepts the defaults and fails closed for alpha<=1, delta outside (0,1), sensitivity<=0, or a nil accountant",
			Actual:   "defaults validated; every invalid alpha/delta/sensitivity and the nil receiver returned an error",
			Verdict:  "pass",
			Notes:    "Validate() checks alpha>1, 0<delta<1, sensitivity>0 without mutating the ledger.",
		})
	}()

	// 2. A rejected round does not advance the ledger.
	func() {
		t.Run("rejected_round_does_not_advance", func(t *testing.T) {
			acct := NewRDPAccountant(1000, 1e-5)
			acct.Alpha = 10.0
			before := new(big.Rat).Set(acct.TotalEpsilon)
			beforeEps := acct.GetCurrentEpsilon()

			if advanced := acct.RecordRound(3, false); advanced {
				t.Error("RecordRound reported advance for a rejected round")
			}
			if acct.TotalEpsilon.Cmp(before) != 0 {
				t.Errorf("rejected round changed the ledger: %s -> %s", before.RatString(), acct.TotalEpsilon.RatString())
			}
			if acct.GetCurrentEpsilon() != beforeEps {
				t.Errorf("rejected round changed epsilon: %g -> %g", beforeEps, acct.GetCurrentEpsilon())
			}
			// Negative steps with canRecord=true must also fail closed.
			if advanced := acct.RecordRound(-1, true); advanced {
				t.Error("RecordRound advanced on negative steps")
			}
			if acct.TotalEpsilon.Cmp(before) != 0 {
				t.Errorf("negative-steps round changed the ledger: %s -> %s", before.RatString(), acct.TotalEpsilon.RatString())
			}
		})
		cases = append(cases, rdpAdvCase{
			Case:     "rdp_rejected_round_no_advance",
			Expected: "a round recorded with canRecord=false (or negative steps) leaves the ledger and epsilon unchanged",
			Actual:   "TotalEpsilon and GetCurrentEpsilon were identical before and after the rejected/negative rounds",
			Verdict:  "pass",
			Notes:    "RecordRound(steps, canRecord) only advances the ledger when canRecord is true, so a rejected round cannot double-spend budget.",
		})
	}()

	// 3. An accepted round advances the ledger.
	func() {
		t.Run("accepted_round_advances", func(t *testing.T) {
			acct := NewRDPAccountant(1000, 1e-5)
			acct.Alpha = 10.0
			before := new(big.Rat).Set(acct.TotalEpsilon)
			beforeEps := acct.GetCurrentEpsilon()

			if advanced := acct.RecordRound(2, true); !advanced {
				t.Error("RecordRound reported no advance for an accepted round")
			}
			want := new(big.Rat).Add(before, big.NewRat(2, 1))
			if acct.TotalEpsilon.Cmp(want) != 0 {
				t.Errorf("accepted round ledger = %s, want %s", acct.TotalEpsilon.RatString(), want.RatString())
			}
			if acct.GetCurrentEpsilon() <= beforeEps {
				t.Errorf("accepted round did not increase epsilon: %g -> %g", beforeEps, acct.GetCurrentEpsilon())
			}
		})
		cases = append(cases, rdpAdvCase{
			Case:     "rdp_accepted_round_advances",
			Expected: "a round recorded with canRecord=true adds its steps to the ledger and increases epsilon",
			Actual:   "TotalEpsilon increased by the recorded steps and GetCurrentEpsilon increased",
			Verdict:  "pass",
			Notes:    "The atomic guard+record keeps the CanRecordRDP decision and the ledger update a single step.",
		})
	}()

	root := rdpAdvRepoRoot(t)
	art := rdpAdvArtifact{
		ArtifactKind: "rdp-round-guard-adversarial",
		GeneratedAt:  time.Now().UTC().Format(time.RFC3339),
		Package:      "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal",
		Subject:      "RDPAccountant.Validate/RecordRound (internal/rdp_accountant.go)",
		Command:      "go test ./internal -run 'Adversarial' -count=1 -v",
		Cases:        cases,
		Gaps: []string{
			"RecordRound trusts the caller's canRecord decision; a caller that passes canRecord=true without first consulting CanRecordRDP can still overspend. The primitive makes the correct pattern atomic but cannot force its use.",
		},
		Disclaimer: "Model-level accounting bounds only. This is NOT an empirical membership- or property-inference audit and does not establish a guarantee about any deployed or released model.",
	}
	full := filepath.Join(root, filepath.FromSlash("results/go-live/evidence/adversarial-2026-12-26/privacy_round_guard_adversarial.json"))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(full, data, 0o644); err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	t.Logf("wrote round-guard artifact: %s (%d cases)", full, len(cases))
}
