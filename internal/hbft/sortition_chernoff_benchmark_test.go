// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Deterministic sortition-vs-Chernoff benchmark (test only).
//
// This file drives the production election path (ElectCommittee with the RFC
// 9381 VRF verifier) over fixed toy parameters and compares the observed
// per-candidate selection counts with the i.i.d. Bernoulli model and a
// Chernoff/Hoeffding tail bound.
//
// It is an empirical regression tripwire, not a proof, not a security argument,
// and not deployment evidence. A failure means the election path or its test
// fixtures regressed in a way that changes the selection distribution; it does
// not establish or refute any property of a deployed system.

package hbft

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/vrf"
)

const (
	// sortitionBenchCandidates/sortitionBenchTargetSize/sortitionBenchEpochs
	// are the toy parameters: 20 candidates, a 5-node committee, 2000 epochs.
	sortitionBenchCandidates = 20
	sortitionBenchTargetSize = 5
	sortitionBenchEpochs     = 2000

	// Fixed seeds and labels keep the fixture reproducible. The seed is part of
	// every derived beacon and VRF key, so changing it changes the fixture but
	// never introduces run-to-run randomness.
	sortitionBenchSeed = uint64(0x5EEDC0FFEE)

	// Domain tag and signer ID are fixture-local; they never enter production
	// configuration.
	sortitionBenchDomain = "test/sortition-vs-chernoff/v1"
	sortitionBenchSigner = "sortition-bench-signer"

	// sortitionBenchDelta is the half-width of the acceptance interval, in
	// probability mass: every candidate's selection frequency must lie within
	// delta of target/candidates. With 2000 epochs that is a +/-100 selection
	// tolerance around the expected 500, i.e. about 5.2 standard deviations for
	// Binomial(2000, 0.25).
	sortitionBenchDelta = 0.05

	// The determinism check re-runs a prefix of the sweep and requires every
	// committee root to match exactly.
	sortitionBenchDeterminismEpochs = 250

	// The tripwire fails closed if the union bound is not a wide-margin bound.
	sortitionBenchMaxUnionBound = 0.01
)

// sortitionBenchFixture is a fully deterministic test fixture: one fixed Ed25519
// beacon signer, one fixed beacon per epoch derived from the seed, and one fixed
// VRF key per candidate derived from the seed. It is not a mock beacon: the
// beacons are real signed Ed25519 messages that StaticBeaconProvider verifies
// with the same fail-closed checks production uses. What the fixture cannot
// model is beacon unpredictability or an adversary controlling the beacon.
type sortitionBenchFixture struct {
	provider *StaticBeaconProvider
	nodeIDs  []string
	nodeSet  map[string]struct{}
	keys     []vrf.PrivateKey
	domain   []byte
}

func newSortitionBenchFixture(epochs int, seed uint64) (*sortitionBenchFixture, error) {
	if epochs <= 0 {
		return nil, fmt.Errorf("sortition benchmark: epochs must be positive, got %d", epochs)
	}
	signer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x42}, ed25519.SeedSize))
	beacons := make(map[uint64]EpochBeacon, epochs)
	for epoch := uint64(1); epoch <= uint64(epochs); epoch++ {
		randomness := sha256.Sum256([]byte(fmt.Sprintf("sortition-vs-chernoff/beacon/v1/%d/%d", seed, epoch)))
		beacon := EpochBeacon{EpochID: epoch, Randomness: randomness, SignerID: sortitionBenchSigner}
		beacon.Signature = ed25519.Sign(signer, beaconMessage(beacon))
		beacons[epoch] = beacon
	}
	provider := NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{sortitionBenchSigner: signer.Public().(ed25519.PublicKey)},
		beacons,
	)

	nodeIDs := make([]string, sortitionBenchCandidates)
	keys := make([]vrf.PrivateKey, sortitionBenchCandidates)
	nodeSet := make(map[string]struct{}, sortitionBenchCandidates)
	for i := range nodeIDs {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
		nodeSet[nodeIDs[i]] = struct{}{}
		keySeed := sha256.Sum256([]byte(fmt.Sprintf("sortition-vs-chernoff/vrf-key/v1/%d/%d", seed, i)))
		keys[i] = vrf.NewKeyFromSeed(keySeed[:])
	}
	return &sortitionBenchFixture{
		provider: provider,
		nodeIDs:  nodeIDs,
		nodeSet:  nodeSet,
		keys:     keys,
		domain:   []byte(sortitionBenchDomain),
	}, nil
}

// sortitionBenchRun is one complete sweep over an inclusive epoch range.
type sortitionBenchRun struct {
	counts map[string]int
	roots  map[uint64]string
	digest [32]byte
	total  int
}

// run elects every epoch in [from, to] through the production path and folds
// the selections into counts, per-epoch roots, and a digest over the roots in
// epoch order.
func (f *sortitionBenchFixture) run(from, to uint64) (sortitionBenchRun, error) {
	run := sortitionBenchRun{
		counts: make(map[string]int, len(f.nodeIDs)),
		roots:  make(map[uint64]string, to-from+1),
	}
	hasher := sha256.New()
	for epoch := from; epoch <= to; epoch++ {
		beacon, err := f.provider.GetBeacon(context.Background(), epoch)
		if err != nil {
			return run, fmt.Errorf("epoch %d beacon: %w", epoch, err)
		}
		alpha := electionAlpha(epoch, beaconHashBytes(beacon), f.domain)
		candidates := make([]CandidateProof, 0, len(f.nodeIDs))
		for i, nodeID := range f.nodeIDs {
			proof, err := f.keys[i].Prove(alpha)
			if err != nil {
				return run, fmt.Errorf("epoch %d candidate %s: %w", epoch, nodeID, err)
			}
			publicKey := f.keys[i].PublicKey()
			candidates = append(candidates, CandidateProof{
				NodeID:    nodeID,
				EpochID:   epoch,
				VRFPubKey: publicKey[:],
				Proof:     proof[:],
			})
		}

		result, err := ElectCommittee(epoch, beacon, candidates, sortitionBenchTargetSize, ElectionConfig{
			DomainTag:      f.domain,
			BeaconProvider: f.provider,
		})
		if err != nil {
			return run, fmt.Errorf("epoch %d election: %w", epoch, err)
		}
		if len(result.SelectedNodeIDs) != sortitionBenchTargetSize {
			return run, fmt.Errorf("epoch %d: selected %d nodes, want %d", epoch, len(result.SelectedNodeIDs), sortitionBenchTargetSize)
		}
		seen := make(map[string]struct{}, sortitionBenchTargetSize)
		for _, nodeID := range result.SelectedNodeIDs {
			if _, ok := seen[nodeID]; ok {
				return run, fmt.Errorf("epoch %d: duplicate selection %q", epoch, nodeID)
			}
			seen[nodeID] = struct{}{}
			if _, ok := f.nodeSet[nodeID]; !ok {
				return run, fmt.Errorf("epoch %d: selection %q is not a candidate", epoch, nodeID)
			}
			run.counts[nodeID]++
			run.total++
		}
		run.roots[epoch] = result.CommitteeRootHash
		hasher.Write([]byte(result.CommitteeRootHash))
		hasher.Write([]byte{0})
	}
	copy(run.digest[:], hasher.Sum(nil))
	return run, nil
}

// sortitionBenchAnalysis holds the measured outcome and the model comparison.
type sortitionBenchAnalysis struct {
	fixture      *sortitionBenchFixture
	full         sortitionBenchRun
	expected     float64
	tolerance    float64
	maxDeviation float64
	minCount     int
	maxCount     int
	chernoffPer  float64
	chernoffAll  float64
	hoeffdingPer float64
	hoeffdingAll float64
	rootsMatch   bool
}

// analyzeSortitionBench runs the full sweep plus a determinism prefix and
// computes the i.i.d. Bernoulli reference and the two tail bounds.
func analyzeSortitionBench(t *testing.T) *sortitionBenchAnalysis {
	t.Helper()
	fixture, err := newSortitionBenchFixture(sortitionBenchEpochs, sortitionBenchSeed)
	if err != nil {
		t.Fatalf("build sortition benchmark fixture: %v", err)
	}
	full, err := fixture.run(1, sortitionBenchEpochs)
	if err != nil {
		t.Fatalf("run sortition benchmark: %v", err)
	}
	prefix, err := fixture.run(1, sortitionBenchDeterminismEpochs)
	if err != nil {
		t.Fatalf("re-run determinism prefix: %v", err)
	}

	p := float64(sortitionBenchTargetSize) / float64(sortitionBenchCandidates)
	tolerance := sortitionBenchDelta * float64(sortitionBenchEpochs)
	ana := &sortitionBenchAnalysis{
		fixture:      fixture,
		full:         full,
		expected:     float64(sortitionBenchEpochs) * p,
		tolerance:    tolerance,
		minCount:     1 << 30,
		chernoffPer:  chernoffBinomialTwoSidedBound(sortitionBenchEpochs, p, tolerance),
		hoeffdingPer: 2 * math.Exp(-2*tolerance*tolerance/float64(sortitionBenchEpochs)),
	}
	ana.chernoffAll = ana.chernoffPer * float64(len(fixture.nodeIDs))
	ana.hoeffdingAll = ana.hoeffdingPer * float64(len(fixture.nodeIDs))
	ana.maxDeviation = 0
	for _, nodeID := range fixture.nodeIDs {
		count := full.counts[nodeID]
		if count < ana.minCount {
			ana.minCount = count
		}
		if count > ana.maxCount {
			ana.maxCount = count
		}
		if deviation := math.Abs(float64(count) - ana.expected); deviation > ana.maxDeviation {
			ana.maxDeviation = deviation
		}
	}
	ana.rootsMatch = rootsEqual(prefix.roots, full.roots, sortitionBenchDeterminismEpochs)
	return ana
}

// chernoffBinomialTwoSidedBound bounds P(|X - np| >= t) for X ~ Binomial(n, p)
// with the standard multiplicative Chernoff bound: the upper tail uses
// exp(-mu*gamma^2/(2+gamma)) and the lower tail exp(-mu*gamma^2/2), where
// mu = n*p and gamma = t/mu. It requires 0 < t < mu.
func chernoffBinomialTwoSidedBound(n int, p, t float64) float64 {
	mu := float64(n) * p
	if t <= 0 || t >= mu {
		return 1
	}
	gamma := t / mu
	upper := math.Exp(-mu * gamma * gamma / (2 + gamma))
	lower := math.Exp(-mu * gamma * gamma / 2)
	return upper + lower
}

// rootsEqual reports whether got and want agree for every epoch in [1, epochs]
// and both contain at least that many entries.
func rootsEqual(got, want map[uint64]string, epochs uint64) bool {
	if uint64(len(got)) < epochs || uint64(len(want)) < epochs {
		return false
	}
	for epoch := uint64(1); epoch <= epochs; epoch++ {
		if got[epoch] != want[epoch] {
			return false
		}
	}
	return true
}

// TestSortitionVsChernoffTripwire is a deterministic empirical regression
// tripwire for the production VRF sortition path. It is not a proof and not
// deployment evidence: it checks that the observed selection counts stay inside
// a wide interval around the i.i.d. Bernoulli(target/candidates) expectation and
// that the resulting Chernoff union bound is small. A failure indicates a
// regression (for example a domain-tag or beacon-reuse bug, score inflation, or
// a deterministic/order-dependent selection), not a proved security property.
//
// The test is fixed-seed and deterministic: re-running the same epochs must
// reproduce every committee root. It runs the real ElectCommittee path with the
// RFC 9381 verifier and a fail-closed signed test beacon, so a change to the
// production election logic is exercised rather than bypassed.
//
// Runtime is dominated by 40,000 RFC 9381 proofs plus 40,000 verifications
// (about 17s total on the development machine, including the ~2s determinism prefix); it is
// the heaviest test in this package and is intentionally not skipped.
func TestSortitionVsChernoffTripwire(t *testing.T) {
	ana := analyzeSortitionBench(t)

	if ana.full.total != sortitionBenchEpochs*sortitionBenchTargetSize {
		t.Errorf("total selections = %d, want %d", ana.full.total, sortitionBenchEpochs*sortitionBenchTargetSize)
	}
	if len(ana.full.roots) != sortitionBenchEpochs {
		t.Errorf("recorded %d epoch roots, want %d", len(ana.full.roots), sortitionBenchEpochs)
	}
	if !ana.rootsMatch {
		t.Errorf("determinism: re-running epochs 1..%d did not reproduce every committee root", sortitionBenchDeterminismEpochs)
	}

	if ana.maxDeviation > ana.tolerance {
		t.Errorf("max per-candidate deviation %.1f selections exceeds the +/-%.1f tolerance (%.1f percentage points)",
			ana.maxDeviation, ana.tolerance, sortitionBenchDelta*100)
	}
	if ana.chernoffAll >= sortitionBenchMaxUnionBound {
		t.Errorf("Chernoff union bound %.3g is not a wide-margin bound (want < %g)",
			ana.chernoffAll, sortitionBenchMaxUnionBound)
	}
	if ana.hoeffdingAll >= sortitionBenchMaxUnionBound {
		t.Errorf("Chernoff-Hoeffding union bound %.3g is not a wide-margin bound (want < %g)",
			ana.hoeffdingAll, sortitionBenchMaxUnionBound)
	}

	t.Logf("sortition-vs-Chernoff tripwire: %d candidates, target %d, %d epochs, seed %d",
		sortitionBenchCandidates, sortitionBenchTargetSize, sortitionBenchEpochs, sortitionBenchSeed)
	t.Logf("i.i.d. Bernoulli model: p = %d/%d = %.6f, expected per candidate = %.1f, tolerance = +/-%.1f (%.1f percentage points)",
		sortitionBenchTargetSize, sortitionBenchCandidates, sortitionBenchTargetSize/float64(sortitionBenchCandidates),
		ana.expected, ana.tolerance, sortitionBenchDelta*100)
	t.Logf("%-12s %8s %10s %10s %10s", "node", "count", "expected", "deviation", "frequency")
	for _, nodeID := range ana.fixture.nodeIDs {
		count := ana.full.counts[nodeID]
		deviation := math.Abs(float64(count) - ana.expected)
		t.Logf("%-12s %8d %10.1f %10.1f %10.4f", nodeID, count, ana.expected, deviation, float64(count)/float64(sortitionBenchEpochs))
	}
	t.Logf("observed: min=%d max=%d max deviation=%.1f selections (%.4f frequency, margin %.2fx tolerance)",
		ana.minCount, ana.maxCount, ana.maxDeviation,
		ana.maxDeviation/float64(sortitionBenchEpochs),
		ana.tolerance/ana.maxDeviation)
	t.Logf("bounds: two-sided Chernoff per candidate %.3g, union over %d candidates %.3g; Hoeffding per candidate %.3g, union %.3g (false-failure target < %g)",
		ana.chernoffPer, len(ana.fixture.nodeIDs), ana.chernoffAll, ana.hoeffdingPer, ana.hoeffdingAll, sortitionBenchMaxUnionBound)
	t.Logf("determinism: %d-epoch prefix roots match: %v; selection digest %s",
		sortitionBenchDeterminismEpochs, ana.rootsMatch, hex.EncodeToString(ana.full.digest[:]))
}

// TestWriteSortitionChernoffReport regenerates the recorded benchmark report.
// It is skipped unless SMM_WRITE_SORTITION_CHERNOFF_REPORT=1, so normal CI runs
// never write artifacts.
func TestWriteSortitionChernoffReport(t *testing.T) {
	if os.Getenv("SMM_WRITE_SORTITION_CHERNOFF_REPORT") == "" {
		t.Skip("set SMM_WRITE_SORTITION_CHERNOFF_REPORT=1 to regenerate results/hbft/sortition_chernoff_report.json")
	}
	ana := analyzeSortitionBench(t)
	report := sortitionChernoffReport{
		GeneratedBy: "internal/hbft/sortition_chernoff_benchmark_test.go",
		Parameters: sortitionBenchParameters{
			Candidates:          sortitionBenchCandidates,
			TargetSize:          sortitionBenchTargetSize,
			Epochs:              sortitionBenchEpochs,
			Seed:                sortitionBenchSeed,
			DomainTag:           sortitionBenchDomain,
			ToleranceFraction:   sortitionBenchDelta,
			ToleranceSelections: int(math.Round(ana.tolerance)),
		},
		ExpectedSelectionsPerCandidate: int(math.Round(ana.expected)),
		TotalSelections:                ana.full.total,
		Counts:                         ana.full.counts,
		MinCount:                       ana.minCount,
		MaxCount:                       ana.maxCount,
		MaxAbsDeviation:                ana.maxDeviation,
		MaxDeviationOverExpected:       ana.maxDeviation / ana.expected,
		MarginFactor:                   ana.tolerance / ana.maxDeviation,
		ChernoffPerCandidate:           ana.chernoffPer,
		ChernoffUnionBound:             ana.chernoffAll,
		HoeffdingPerCandidate:          ana.hoeffdingPer,
		HoeffdingUnionBound:            ana.hoeffdingAll,
		DeterminismPrefixEpochs:        sortitionBenchDeterminismEpochs,
		DeterminismRootsMatch:          ana.rootsMatch,
		SelectionDigest:                hex.EncodeToString(ana.full.digest[:]),
		Note:                           "Empirical regression tripwire only: not a proof, not a security argument, and not deployment evidence.",
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		t.Fatalf("marshal sortition benchmark report: %v", err)
	}
	data = append(data, '\n')
	path := filepath.Join("..", "..", "results", "hbft", "sortition_chernoff_report.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create results directory: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write sortition benchmark report: %v", err)
	}
	t.Logf("wrote %s", path)
}

// sortitionBenchParameters is the parameter block of the report.
type sortitionBenchParameters struct {
	Candidates          int     `json:"candidates"`
	TargetSize          int     `json:"target_size"`
	Epochs              int     `json:"epochs"`
	Seed                uint64  `json:"seed"`
	DomainTag           string  `json:"domain_tag"`
	ToleranceFraction   float64 `json:"tolerance_fraction"`
	ToleranceSelections int     `json:"tolerance_selections"`
}

// sortitionChernoffReport is the recorded benchmark report. It is a snapshot of
// one fixed-seed run, not a proof and not deployment evidence.
type sortitionChernoffReport struct {
	GeneratedBy                    string                   `json:"generated_by"`
	Parameters                     sortitionBenchParameters `json:"parameters"`
	ExpectedSelectionsPerCandidate int                      `json:"expected_selections_per_candidate"`
	TotalSelections                int                      `json:"total_selections"`
	Counts                         map[string]int           `json:"counts"`
	MinCount                       int                      `json:"min_count"`
	MaxCount                       int                      `json:"max_count"`
	MaxAbsDeviation                float64                  `json:"max_abs_deviation"`
	MaxDeviationOverExpected       float64                  `json:"max_deviation_over_expected"`
	MarginFactor                   float64                  `json:"margin_factor"`
	ChernoffPerCandidate           float64                  `json:"chernoff_per_candidate"`
	ChernoffUnionBound             float64                  `json:"chernoff_union_bound"`
	HoeffdingPerCandidate          float64                  `json:"hoeffding_per_candidate"`
	HoeffdingUnionBound            float64                  `json:"hoeffding_union_bound"`
	DeterminismPrefixEpochs        int                      `json:"determinism_prefix_epochs"`
	DeterminismRootsMatch          bool                     `json:"determinism_roots_match"`
	SelectionDigest                string                   `json:"selection_digest"`
	Note                           string                   `json:"note"`
}
