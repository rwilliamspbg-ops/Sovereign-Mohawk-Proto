// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

// AG-14: timing side-channel probe around Multi-Krum selection and a
// hash-commitment verify.
//
// Two data-dependent comparisons are measured in-process, with samples
// interleaved class-by-class so slow drift cancels:
//
//  1. Multi-Krum selection over an honest-only batch vs. a batch with one
//     Byzantine outlier. The selection arithmetic is identical (the same
//     pairwise distance and k-nearest-sum work regardless of the values), so a
//     real timing difference would be a data-dependent branch.
//  2. A SHA-256 hash-commitment verify on a matching commitment vs. a tampered
//     one, compared with crypto/subtle.ConstantTimeCompare. The recomputation
//     is identical for both, so a real difference would be a compare-time leak.
//
// For each comparison the probe computes a Welch t statistic and a two-sample
// Kolmogorov-Smirnov max gap inline (no external dependencies) and asserts both
// stay below the stated bound. The result is a LOCAL, in-process timing signal
// on this host, not a remote side-channel proof: it cannot see cache, branch
// predictor, network, or cross-tenant effects.
//
// Every case is recorded (case, expected, actual, verdict, notes) into
// results/go-live/evidence/adversarial-2026-12-26/sidechannel_timing_adversarial.json.

package internal

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

const (
	sctSamples  = 200      // timing samples per class
	sctWarmup   = 20       // warmup rounds per class before sampling
	sctBatchNS  = 10000000 // per-sample batch target (~10ms) to beat the ~0.5ms clock quantum
	sctMaxIters = 5000000  // hard cap on iterations per sample
	sctTBound   = 10.0     // stated bound on |Welch t|
	sctKSBound  = 0.25     // stated bound on the two-sample KS max gap
)

// sctSink / sctSinkBool keep the measured work observable so the compiler
// cannot eliminate it.
var (
	sctSink     float64
	sctSinkBool bool
)

// ---------------------------------------------------------------------------
// artifact plumbing
// ---------------------------------------------------------------------------

type sctCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

type sctArtifact struct {
	SchemaVersion string    `json:"schema_version"`
	Issue         string    `json:"issue"`
	Suite         string    `json:"suite"`
	Date          string    `json:"date"`
	GeneratedAt   string    `json:"generated_at"`
	Cases         []sctCase `json:"cases"`
}

func sctArtifactPath() string {
	return filepath.Join(ldaRepoRoot(), "results", "go-live", "evidence",
		"adversarial-2026-12-26", "sidechannel_timing_adversarial.json")
}

func sctWriteArtifact(t *testing.T, cases []sctCase) {
	t.Helper()
	path := sctArtifactPath()
	art := sctArtifact{
		SchemaVersion: "1",
		Issue:         "AG-14",
		Suite:         "sidechannel_timing_adversarial",
		Date:          "2026-12-26",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Cases:         cases,
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create evidence dir: %v", err)
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal side-channel artifact: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write side-channel artifact %s: %v", path, err)
	}
	t.Logf("side-channel timing artifact: %s (%d cases)", path, len(cases))
}

// ---------------------------------------------------------------------------
// inline statistics (no external dependencies)
// ---------------------------------------------------------------------------

func sctMean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func sctVar(xs []float64, mean float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	s := 0.0
	for _, x := range xs {
		d := x - mean
		s += d * d
	}
	return s / float64(len(xs)-1)
}

func sctMedian(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// sctWelchT is the Welch two-sample t statistic (unequal variances).
func sctWelchT(a, b []float64) float64 {
	na, nb := float64(len(a)), float64(len(b))
	if na < 2 || nb < 2 {
		return 0
	}
	ma, mb := sctMean(a), sctMean(b)
	denom := math.Sqrt(sctVar(a, ma)/na + sctVar(b, mb)/nb)
	if denom == 0 {
		return 0
	}
	return (ma - mb) / denom
}

// sctKS is the two-sample Kolmogorov-Smirnov statistic: the maximum gap between
// the two empirical CDFs.
func sctKS(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	sa := append([]float64(nil), a...)
	sb := append([]float64(nil), b...)
	sort.Float64s(sa)
	sort.Float64s(sb)
	na, nb := float64(len(sa)), float64(len(sb))
	maxGap := 0.0
	i, j := 0, 0
	for i < len(sa) && j < len(sb) {
		if sa[i] <= sb[j] {
			i++
		} else {
			j++
		}
		gap := math.Abs(float64(i)/na - float64(j)/nb)
		if gap > maxGap {
			maxGap = gap
		}
	}
	return maxGap
}

// sctTimeBatch times op over a batch of iterations and returns the mean
// per-iteration duration in nanoseconds. Batching is required because the
// monotonic clock on some hosts (e.g. Windows) quantises at ~0.5ms, far coarser
// than a single aggregation or hash; accumulating to >= sctBatchNS per sample
// makes each sample span many clock ticks.
func sctTimeBatch(op func()) float64 {
	start := time.Now()
	iters := 0
	for {
		op()
		iters++
		if iters >= sctMaxIters {
			break
		}
		if time.Since(start).Nanoseconds() >= sctBatchNS {
			break
		}
	}
	elapsed := time.Since(start).Nanoseconds()
	if iters == 0 {
		return 0
	}
	return float64(elapsed) / float64(iters)
}

// sctMeasure runs the ops interleaved (A,B,A,B,...) for n rounds after a warmup,
// returning one sample slice per op. Interleaving cancels slow clock/scheduler
// drift between the two classes.
func sctMeasure(ops []func(), n int) [][]float64 {
	for w := 0; w < sctWarmup; w++ {
		for _, op := range ops {
			op()
		}
	}
	out := make([][]float64, len(ops))
	for i := 0; i < n; i++ {
		for k, op := range ops {
			out[k] = append(out[k], sctTimeBatch(op))
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// measured operations
// ---------------------------------------------------------------------------

// sctKrumInput builds a deterministic n x dim batch; byzantine replaces the last
// row with a far outlier (same shape, same arithmetic, different values).
func sctKrumInput(byzantine bool) [][]float64 {
	const (
		n   = 48
		dim = 24
	)
	rng := rand.New(rand.NewSource(4242))
	out := make([][]float64, n)
	for i := range out {
		out[i] = make([]float64, dim)
		for j := range out[i] {
			out[i][j] = rng.NormFloat64()
		}
	}
	if byzantine {
		out[n-1] = make([]float64, dim)
		for j := range out[n-1] {
			out[n-1][j] = 50
		}
	}
	return out
}

func sctCommit(data []byte, salt uint64) [32]byte {
	h := sha256.New()
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], salt)
	h.Write(b[:])
	h.Write(data)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

func sctVerify(data []byte, salt uint64, want [32]byte) bool {
	got := sctCommit(data, salt)
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

// ---------------------------------------------------------------------------
// probe
// ---------------------------------------------------------------------------

func sctCompare(t *testing.T, name, labelA, labelB string, opA, opB func()) sctCase {
	t.Helper()
	samples := sctMeasure([]func(){opA, opB}, sctSamples)
	a, b := samples[0], samples[1]
	tStat := sctWelchT(a, b)
	ks := sctKS(a, b)
	medA, medB := sctMedian(a), sctMedian(b)

	verdict := "pass"
	notes := fmt.Sprintf("LOCAL TIMING SIGNAL, not a remote side-channel proof: in-process samples on this host, %d/class after %d warmup rounds, interleaved to cancel drift; each sample batches iterations to ~%dms to beat the ~0.5ms host clock quantum. Stated bounds: |Welch t| < %.1f and KS max gap < %.2f.", sctSamples, sctWarmup, sctBatchNS/1000000, sctTBound, sctKSBound)
	if math.Abs(tStat) >= sctTBound || ks >= sctKSBound {
		verdict = "fail"
		t.Errorf("%s: observed timing difference exceeds the stated bound (|t|=%.2f bound=%.1f; KS=%.3f bound=%.2f)", name, math.Abs(tStat), sctTBound, ks, sctKSBound)
	}
	return sctCase{
		Case:     name,
		Expected: fmt.Sprintf("%s and %s take the same time (|Welch t| < %.1f and KS max gap < %.2f over %d samples/class)", labelA, labelB, sctTBound, sctKSBound, sctSamples),
		Actual:   fmt.Sprintf("Welch t = %.3f; KS max gap = %.4f; median = %.0f ns vs %.0f ns", tStat, ks, medA, medB),
		Verdict:  verdict,
		Notes:    notes,
	}
}

func TestAdversarialSidechannelTiming(t *testing.T) {
	var cases []sctCase

	// (a) Multi-Krum selection: honest-only vs. one Byzantine outlier.
	honestKrum := sctKrumInput(false)
	byzKrum := sctKrumInput(true)
	opHonest := func() {
		mean, _, _, err := MultiKrumAggregate(honestKrum, 2, 0)
		if err == nil && len(mean) > 0 {
			sctSink += mean[0]
		}
	}
	opByz := func() {
		mean, _, _, err := MultiKrumAggregate(byzKrum, 2, 0)
		if err == nil && len(mean) > 0 {
			sctSink += mean[0]
		}
	}
	cases = append(cases, sctCompare(t, "multikrum_selection_timing",
		"Multi-Krum selection over an honest-only batch",
		"Multi-Krum selection over a batch with one Byzantine outlier",
		opHonest, opByz))

	// (b) Hash-commitment verify: matching vs. tampered commitment.
	data := []byte("mohawk-sidechannel-commitment-probe")
	salt := uint64(0x5eed)
	want := sctCommit(data, salt)
	tampered := want
	tampered[0] ^= 0x01
	opValid := func() { sctSinkBool = sctVerify(data, salt, want) }
	opTampered := func() { sctSinkBool = sctVerify(data, salt, tampered) }
	cases = append(cases, sctCompare(t, "hash_commitment_verify_timing",
		"hash-commitment verify on a matching commitment",
		"hash-commitment verify on a tampered commitment",
		opValid, opTampered))

	sctWriteArtifact(t, cases)
	t.Logf("side-channel timing: %d comparison(s) recorded; Multi-Krum sink=%.3g commitment sink=%v", len(cases), sctSink, sctSinkBool)
}
