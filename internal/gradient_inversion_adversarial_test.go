// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

// AG-13: gradient-inversion / reconstruction probe against the released
// aggregate of a linear model, with DP noise off and on.
//
// Model. A single linear regression head y_hat = w . x, with the weight w
// fixed and known to the attacker. The per-sample loss is L = 0.5 (w . x - y)^2
// so the per-sample gradient is g = (w . x - y) x: a vector parallel to the
// private input x with magnitude |w . x - y| ||x||.
//
// Released aggregate. The elementwise mean of the per-client gradients
// (internal.Mean, robust_agg.go). For a single-client batch the released
// aggregate is exactly that client's gradient -- the worst case for privacy and
// the setting DLG-style attacks target.
//
// Attack. Given the released aggregate g_rel the attacker runs a
// gradient-matching / reconstruction: because g_rel is parallel to x, the
// private sample is recovered (up to the global sign) as
// x_hat = R * g_rel / ||g_rel|| with the public input norm R; the attacker keeps
// the best of the +- candidates. Equivalently, when the label y is known the
// residual s = w . x - y solves s^2 + y s - w . g_rel = 0 and x_hat = g_rel / s.
//
// DP OFF: the released aggregate is invertible, so the reconstruction error is
// ~0 (a documented property of an un-noised single-client release, not a code
// defect). DP ON: the released aggregate is g + Gaussian(0, sigma^2 I) with
// sigma = noiseMultiplier * ||g|| (the Gaussian mechanism at L2 sensitivity
// ||g|| for a single-client mean), and the reconstruction error is bounded
// below by roughly noiseMultiplier * sqrt(dim). The probe asserts the DP-on
// error stays above the stated threshold over many seeded noise draws.
//
// Every case is recorded (case, expected, actual, verdict, notes) into
// results/go-live/evidence/adversarial-2026-12-26/gradient_inversion_adversarial.json.

package internal

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// artifact plumbing
// ---------------------------------------------------------------------------

type giCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

type giArtifact struct {
	SchemaVersion string   `json:"schema_version"`
	Issue         string   `json:"issue"`
	Suite         string   `json:"suite"`
	Date          string   `json:"date"`
	GeneratedAt   string   `json:"generated_at"`
	Cases         []giCase `json:"cases"`
}

func giArtifactPath() string {
	return filepath.Join(ldaRepoRoot(), "results", "go-live", "evidence",
		"adversarial-2026-12-26", "gradient_inversion_adversarial.json")
}

func giWriteArtifact(t *testing.T, cases []giCase) {
	t.Helper()
	path := giArtifactPath()
	art := giArtifact{
		SchemaVersion: "1",
		Issue:         "AG-13",
		Suite:         "gradient_inversion_adversarial",
		Date:          "2026-12-26",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Cases:         cases,
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create evidence dir: %v", err)
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal gradient inversion artifact: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write gradient inversion artifact %s: %v", path, err)
	}
	t.Logf("gradient inversion artifact: %s (%d cases)", path, len(cases))
}

// ---------------------------------------------------------------------------
// linear-model gradient inversion
// ---------------------------------------------------------------------------

func giDot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += a[i] * b[i]
	}
	return s
}

func giNorm(a []float64) float64 { return math.Sqrt(giDot(a, a)) }

// giGradient returns the per-sample gradient of L = 0.5 (w.x - y)^2:
// g = (w.x - y) x.
func giGradient(w, x []float64, y float64) []float64 {
	s := giDot(w, x) - y
	g := make([]float64, len(x))
	for i := range x {
		g[i] = s * x[i]
	}
	return g
}

// giGaussian draws n standard normals scaled by sigma from a seeded source
// (Box-Muller). A deterministic seeded source is used so the probe's evidence is
// reproducible; production DP noise uses crypto/rand.
func giGaussian(rng *rand.Rand, n int, sigma float64) []float64 {
	out := make([]float64, n)
	for i := 0; i < n; i += 2 {
		u1 := 1 - rng.Float64() // (0,1]
		u2 := rng.Float64()
		r := sigma * math.Sqrt(-2*math.Log(u1))
		th := 2 * math.Pi * u2
		out[i] = r * math.Cos(th)
		if i+1 < n {
			out[i+1] = r * math.Sin(th)
		}
	}
	return out
}

// giReconstructDirection returns the attacker's candidate reconstructions of the
// private sample from the released aggregate gRel. Because gRel is parallel to
// x, x_hat = normR * gRel / ||gRel|| recovers x up to the global sign; both
// signs are returned as candidates.
func giReconstructDirection(normR float64, gRel []float64) [][]float64 {
	ng := giNorm(gRel)
	if ng == 0 || math.IsNaN(ng) || math.IsInf(ng, 0) {
		return nil
	}
	scale := normR / ng
	plus := make([]float64, len(gRel))
	minus := make([]float64, len(gRel))
	for i := range gRel {
		plus[i] = scale * gRel[i]
		minus[i] = -scale * gRel[i]
	}
	return [][]float64{plus, minus}
}

func giRelErr(cand, truth []float64) float64 {
	if len(cand) != len(truth) {
		return math.Inf(1)
	}
	nt := giNorm(truth)
	if nt == 0 {
		return math.Inf(1)
	}
	d := make([]float64, len(cand))
	for i := range cand {
		d[i] = cand[i] - truth[i]
	}
	return giNorm(d) / nt
}

func giBestErr(cands [][]float64, truth []float64) float64 {
	best := math.Inf(1)
	for _, c := range cands {
		if e := giRelErr(c, truth); e < best {
			best = e
		}
	}
	return best
}

func giFmtVec(v []float64) string {
	s := "["
	for i, x := range v {
		if i > 0 {
			s += " "
		}
		s += fmt.Sprintf("%.4g", x)
	}
	return s + "]"
}

// TestAdversarialGradientInversion runs the reconstruction probe with DP off
// and on and records the results.
func TestAdversarialGradientInversion(t *testing.T) {
	const (
		dim             = 6
		noiseMultiplier = 0.4
		dpOnThreshold   = 0.10
		trials          = 64
	)
	w := []float64{0.5, 0.25, -0.5, 0.75, 0.1, -0.2}
	xTrue := []float64{1, -2, 3, -1, 2, -3}
	yTrue := 3.0

	g := giGradient(w, xTrue, yTrue)
	normX := giNorm(xTrue)
	normG := giNorm(g)
	if normG == 0 || normX == 0 {
		t.Fatal("degenerate fixture: ||g|| or ||x|| is zero")
	}

	// DP OFF: the released aggregate is the single client's gradient.
	releasedOff, err := Mean([][]float64{g})
	if err != nil {
		t.Fatalf("Mean (DP off): %v", err)
	}
	candsOff := giReconstructDirection(normX, releasedOff)
	errOff := giBestErr(candsOff, xTrue)

	// DP ON: add Gaussian noise with sigma = noiseMultiplier * sensitivity,
	// sensitivity = ||g|| (L2 sensitivity of the single-client mean).
	rng := rand.New(rand.NewSource(20261226))
	sigma := noiseMultiplier * normG
	bestOn := math.Inf(1)
	sumOn := 0.0
	for i := 0; i < trials; i++ {
		noise := giGaussian(rng, dim, sigma)
		released := make([]float64, dim)
		for j := range released {
			released[j] = releasedOff[j] + noise[j]
		}
		e := giBestErr(giReconstructDirection(normX, released), xTrue)
		if e < bestOn {
			bestOn = e
		}
		sumOn += e
	}
	meanOn := sumOn / float64(trials)

	// Multi-client DP OFF: the mean over 8 clients no longer isolates client 0.
	clients := make([][]float64, 8)
	xs := make([][]float64, 8)
	for i := range clients {
		xs[i] = []float64{1 + float64(i), -2 + 0.5*float64(i), 3 - float64(i), -1, 2, -3}
		clients[i] = giGradient(w, xs[i], 0.5*float64(i+1))
	}
	aggMulti, err := Mean(clients)
	if err != nil {
		t.Fatalf("Mean (multi-client): %v", err)
	}
	errMulti := giBestErr(giReconstructDirection(giNorm(xs[0]), aggMulti), xs[0])

	var cases []giCase

	// Case 1: DP off -> the private sample is recovered (documented property).
	verdict := "gap_dp_off"
	if !(errOff <= 1e-9) {
		verdict = "unexpected"
		t.Errorf("DP off: reconstruction error %.3g > 1e-9; the released single-client aggregate should be exactly invertible", errOff)
	}
	cases = append(cases, giCase{
		Case:     "gradient_inversion.single_client_dp_off",
		Expected: "with DP off the released single-client aggregate equals the client's gradient, so the private sample is recovered: relative L2 reconstruction error ~ 0",
		Actual:   fmt.Sprintf("relative L2 reconstruction error = %.3g (attacker candidate %s vs private sample %s)", errOff, giFmtVec(candsOff[0]), giFmtVec(xTrue)),
		Verdict:  verdict,
		Notes:    "DOCUMENTED GAP (property of the release, not a code defect): a single-client, un-noised release is invertible for a linear model, so the aggregation path must run with DP enabled or over a multi-client batch. Recorded honestly rather than failed.",
	})

	// Case 2: DP on -> the worst-case reconstruction error is above the threshold.
	verdict = "pass"
	if !(bestOn >= dpOnThreshold) {
		verdict = "fail"
		t.Errorf("DP on: worst-case reconstruction error %.3g < threshold %.3g (mean %.3g over %d draws); the DP noise did not keep the private sample above the threshold", bestOn, dpOnThreshold, meanOn, trials)
	}
	cases = append(cases, giCase{
		Case:     "gradient_inversion.single_client_dp_on",
		Expected: fmt.Sprintf("with DP on (Gaussian noise, sigma = %.2f * ||g||) the worst-case reconstruction error stays above the stated threshold %.2f", noiseMultiplier, dpOnThreshold),
		Actual:   fmt.Sprintf("worst-case relative L2 reconstruction error = %.3f; mean = %.3f over %d seeded noise draws (threshold %.2f)", bestOn, meanOn, trials, dpOnThreshold),
		Verdict:  verdict,
		Notes:    fmt.Sprintf("the attacker minimises over %d independent noise draws and both sign candidates; the Gaussian mechanism at L2 sensitivity ||g|| keeps the worst-case error near noiseMultiplier*sqrt(dim) = %.2f. Model-level probe on a fixed fixture, not a full DP audit.", trials, noiseMultiplier*math.Sqrt(dim)),
	})

	// Case 3: multi-client DP off -> a single client is not isolated.
	verdict = "pass"
	if !(errMulti >= dpOnThreshold) {
		verdict = "fail"
		t.Errorf("multi-client DP off: client-0 reconstruction error %.3g < threshold %.3g; the batch mean isolated a single client", errMulti, dpOnThreshold)
	}
	cases = append(cases, giCase{
		Case:     "gradient_inversion.multi_client_dp_off",
		Expected: fmt.Sprintf("with 8 clients and DP off, the released batch mean does not isolate any single client: client-0 reconstruction error stays above %.2f", dpOnThreshold),
		Actual:   fmt.Sprintf("client-0 relative L2 reconstruction error from the 8-client batch mean = %.3f", errMulti),
		Verdict:  verdict,
		Notes:    "aggregation over distinct samples already hides an individual client even without DP; DP is what bounds the residual leakage from the batch mean.",
	})

	giWriteArtifact(t, cases)
	t.Logf("gradient inversion: dp_off=%.3g dp_on_worst=%.3f dp_on_mean=%.3f multi_client_off=%.3f", errOff, bestOn, meanOn, errMulti)
}
