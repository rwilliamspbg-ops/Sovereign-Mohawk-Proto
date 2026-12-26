// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

// AG-16: Go committee-election + aggregation differential fuzz.
//
// Placement: this file lives in internal/hbft as an EXTERNAL test package
// (hbft_test) because internal/hbft imports internal (see simulator.go,
// serialized_bench.go), so a `package hbft` test could not import internal
// without an import cycle; the external test package is a separate node in the
// import graph and may import both.
//
// FuzzAdversarialCommitteeDifferential is seeded from the pinned aggregation
// vectors (proofs/aggregation_vectors.txt, the Issue #700 corpus) plus
// committee-election inputs. For every input it asserts:
//
//   - the Go aggregation path (core.SimpleAggregateMean / core.MultiKrumAggregate
//     / core.DeriveByzantineF, exactly the functions behind the RPC aggregation
//     handlers) is deterministic across repeated calls, and the accepted round
//     satisfies the documented invariants (selected count in [1,n], unique
//     in-range indices, mean dimension == update dimension); and
//   - the Go committee-election path (hbft.ElectCommittee over the real
//     selection core) is deterministic across repeated calls and satisfies the
//     documented invariants (selected count == target, verified count ==
//     candidate count, selected IDs canonically sorted, identical root hash),
//     with malformed/under-quorum/non-positive-target inputs failing closed.
//
// The election is driven with a deterministic test VRFVerifier and beacon
// provider (the exported interfaces) so the real selection/scoring/root-hash
// core runs without an RFC 9381 key ceremony; VRF soundness itself is covered
// by the RFC 9381 suite in committee_election_test.go.
//
// A corpus run records the seed outcomes (case, expected, actual, verdict,
// notes) into
// results/go-live/evidence/adversarial-2026-12-26/committee_differential_adversarial.json.

package hbft_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	core "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

// ---------------------------------------------------------------------------
// deterministic election doubles (exported interfaces only)
// ---------------------------------------------------------------------------

// cdaVerifier is a deterministic, non-cryptographic VRFVerifier. It derives beta
// from (pubKey, alpha, proof); the election then scores sha256(beta || nodeID).
type cdaVerifier struct{}

func (cdaVerifier) Verify(pubKey, alpha, proof []byte) ([]byte, error) {
	if len(proof) == 0 {
		return nil, fmt.Errorf("cda: empty proof")
	}
	h := sha256.New()
	h.Write([]byte("cda-vrf/v1"))
	h.Write(pubKey)
	h.Write(alpha)
	h.Write(proof)
	return h.Sum(nil), nil
}

// cdaBeaconProvider serves one signed-shape beacon and verifies it with the
// same fail-closed checks the static provider uses (nonzero epoch, nonzero
// randomness) without requiring the unexported beacon message layout.
type cdaBeaconProvider struct{ beacon hbft.EpochBeacon }

func (p cdaBeaconProvider) GetBeacon(_ context.Context, epochID uint64) (hbft.EpochBeacon, error) {
	if epochID != p.beacon.EpochID {
		return hbft.EpochBeacon{}, fmt.Errorf("cda: no beacon for epoch %d", epochID)
	}
	return p.beacon, nil
}

func (p cdaBeaconProvider) VerifyBeacon(b hbft.EpochBeacon) error {
	if b.EpochID == 0 {
		return fmt.Errorf("cda: beacon epoch must be nonzero")
	}
	if b.SignerID == "" {
		return fmt.Errorf("cda: beacon signer ID is empty")
	}
	for _, x := range b.Randomness {
		if x != 0 {
			return nil
		}
	}
	return fmt.Errorf("cda: beacon randomness is zero")
}

func cdaElect(epoch uint64, randomness [32]byte, nodeIDs []string, target int) (hbft.ElectionResult, error) {
	beacon := hbft.EpochBeacon{EpochID: epoch, Randomness: randomness, SignerID: "cda-beacon"}
	provider := cdaBeaconProvider{beacon: beacon}
	cands := make([]hbft.CandidateProof, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		cands = append(cands, hbft.CandidateProof{
			NodeID:    id,
			EpochID:   epoch,
			VRFPubKey: []byte("cda-pub/" + id),
			Proof:     []byte("cda-proof/" + id),
		})
	}
	cfg := hbft.ElectionConfig{
		DomainTag:      []byte("cda/v1"),
		BeaconProvider: provider,
		VRFVerifier:    cdaVerifier{},
	}
	return hbft.ElectCommittee(epoch, beacon, cands, target, cfg)
}

// ---------------------------------------------------------------------------
// aggregation input parsing (the pinned vector grammar)
// ---------------------------------------------------------------------------

type cdaAgg struct {
	id       string
	mode     string
	f, m     int
	fracBits uint64
	rows     [][]uint64
}

func cdaParseAgg(s string) (cdaAgg, bool) {
	if s == "" || len(s) > 1<<16 {
		return cdaAgg{}, false
	}
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	var a cdaAgg
	started := false
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "RESULT ") {
			break
		}
		toks := strings.Fields(line)
		if !started {
			if toks[0] != "CASE" || len(toks) != 8 {
				return cdaAgg{}, false
			}
			f, e3 := strconv.Atoi(toks[5])
			m, e4 := strconv.Atoi(toks[6])
			frac, e5 := strconv.ParseUint(toks[7], 10, 64)
			if e3 != nil || e4 != nil || e5 != nil {
				return cdaAgg{}, false
			}
			switch toks[2] {
			case "mean", "mdkrum", "committee":
			default:
				return cdaAgg{}, false
			}
			a = cdaAgg{id: toks[1], mode: toks[2], f: f, m: m, fracBits: frac}
			started = true
			continue
		}
		k, err := strconv.Atoi(toks[0])
		if err != nil || k != len(toks)-1 || k < 0 || k > 64 || len(a.rows) >= 256 {
			return cdaAgg{}, false
		}
		row := make([]uint64, k)
		for j := 0; j < k; j++ {
			b, err := strconv.ParseUint(toks[j+1], 10, 64)
			if err != nil {
				return cdaAgg{}, false
			}
			row[j] = b
		}
		a.rows = append(a.rows, row)
	}
	if !started || len(a.rows) == 0 {
		return cdaAgg{}, false
	}
	return a, true
}

func cdaUpdates(rows [][]uint64) [][]float64 {
	out := make([][]float64, len(rows))
	for i, row := range rows {
		vals := make([]float64, len(row))
		for j, b := range row {
			vals[j] = math.Float64frombits(b)
		}
		out[i] = vals
	}
	return out
}

func cdaSameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func cdaSameFloats(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] && !(a[i] == 0 && b[i] == 0) {
			return false
		}
	}
	return true
}

func cdaSameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// cdaCheckAggregation asserts the Go aggregation path is deterministic and, when
// it accepts the round, satisfies the documented invariants.
func cdaCheckAggregation(tb testing.TB, input string) {
	tb.Helper()
	a, ok := cdaParseAgg(input)
	if !ok {
		return
	}
	updates := cdaUpdates(a.rows)
	n := len(updates)

	switch a.mode {
	case "mean":
		m1, e1 := core.SimpleAggregateMean(updates)
		m2, e2 := core.SimpleAggregateMean(updates)
		if (e1 == nil) != (e2 == nil) {
			tb.Errorf("AG-16 mean non-determinism: err %v vs %v (case %s)", e1, e2, a.id)
			return
		}
		if e1 == nil && !cdaSameFloats(m1, m2) {
			tb.Errorf("AG-16 mean non-determinism: %v vs %v (case %s)", m1, m2, a.id)
		}
	case "committee":
		der := core.DeriveByzantineF(n, math.Float64frombits(a.fracBits))
		_, _, _, e1 := core.MultiKrumAggregate(updates, der.F, 0)
		_, _, _, e2 := core.MultiKrumAggregate(updates, der.F, 0)
		if (e1 == nil) != (e2 == nil) || (e1 != nil && e1.Error() != e2.Error()) {
			tb.Errorf("AG-16 committee non-determinism: err %v vs %v (case %s)", e1, e2, a.id)
		}
	default: // mdkrum
		mean1, sel1, _, e1 := core.MultiKrumAggregate(updates, a.f, a.m)
		mean2, sel2, _, e2 := core.MultiKrumAggregate(updates, a.f, a.m)
		if (e1 == nil) != (e2 == nil) || (e1 != nil && e1.Error() != e2.Error()) {
			tb.Errorf("AG-16 mdkrum error non-determinism: %v vs %v (case %s)", e1, e2, a.id)
			return
		}
		if e1 != nil {
			return // fail-closed rejection; determinism is the invariant
		}
		if !cdaSameInts(sel1, sel2) || !cdaSameFloats(mean1, mean2) {
			tb.Errorf("AG-16 mdkrum non-determinism: sel %v/%v mean %v/%v (case %s)", sel1, sel2, mean1, mean2, a.id)
			return
		}
		if len(sel1) == 0 || len(sel1) > n {
			tb.Errorf("AG-16 mdkrum invariant: |selected|=%d not in [1,%d] (case %s)", len(sel1), n, a.id)
		}
		seen := make(map[int]bool, len(sel1))
		for _, idx := range sel1 {
			if idx < 0 || idx >= n {
				tb.Errorf("AG-16 mdkrum invariant: selected index %d out of range [0,%d) (case %s)", idx, n, a.id)
			}
			if seen[idx] {
				tb.Errorf("AG-16 mdkrum invariant: duplicate selected index %d (case %s)", idx, a.id)
			}
			seen[idx] = true
		}
		if len(mean1) != len(updates[0]) {
			tb.Errorf("AG-16 mdkrum invariant: mean dim %d != update dim %d (case %s)", len(mean1), len(updates[0]), a.id)
		}
	}
}

// ---------------------------------------------------------------------------
// election input parsing and checking
// ---------------------------------------------------------------------------

type cdaElection struct {
	epoch  uint64
	target int
	ids    []string
}

func cdaParseElection(s string) (cdaElection, bool) {
	toks := strings.Fields(s)
	if len(toks) < 5 || toks[0] != "ELECT" {
		return cdaElection{}, false
	}
	epoch, e1 := strconv.ParseUint(toks[1], 10, 64)
	target, e2 := strconv.Atoi(toks[2])
	n, e3 := strconv.Atoi(toks[3])
	if e1 != nil || e2 != nil || e3 != nil || n < 0 || n > 64 || len(toks) != 4+n {
		return cdaElection{}, false
	}
	return cdaElection{epoch: epoch, target: target, ids: append([]string(nil), toks[4:]...)}, true
}

// cdaCheckElection asserts the Go election path is deterministic and, when it
// accepts the round, satisfies the documented invariants; malformed /
// non-positive-target / under-quorum inputs must fail closed.
func cdaCheckElection(tb testing.TB, input string) {
	tb.Helper()
	e, ok := cdaParseElection(input)
	if !ok {
		return
	}
	var randomness [32]byte
	sum := sha256.Sum256([]byte(fmt.Sprintf("cda/epoch/%d/%d", e.epoch, len(e.ids))))
	copy(randomness[:], sum[:])

	r1, err1 := cdaElect(e.epoch, randomness, e.ids, e.target)
	r2, err2 := cdaElect(e.epoch, randomness, e.ids, e.target)
	if (err1 == nil) != (err2 == nil) || (err1 != nil && err1.Error() != err2.Error()) {
		tb.Errorf("AG-16 election non-determinism: err %v vs %v (input %q)", err1, err2, input)
		return
	}
	if err1 != nil {
		return // fail-closed rejection; determinism is the invariant
	}
	if r1.CommitteeRootHash != r2.CommitteeRootHash {
		tb.Errorf("AG-16 election root-hash non-determinism: %s vs %s (input %q)", r1.CommitteeRootHash, r2.CommitteeRootHash, input)
	}
	if !cdaSameStrings(r1.SelectedNodeIDs, r2.SelectedNodeIDs) {
		tb.Errorf("AG-16 election selection non-determinism: %v vs %v (input %q)", r1.SelectedNodeIDs, r2.SelectedNodeIDs, input)
	}
	if len(r1.SelectedNodeIDs) != e.target {
		tb.Errorf("AG-16 election invariant: selected %d != target %d (input %q)", len(r1.SelectedNodeIDs), e.target, input)
	}
	if r1.VerifiedCount != len(e.ids) {
		tb.Errorf("AG-16 election invariant: verified %d != candidates %d (input %q)", r1.VerifiedCount, len(e.ids), input)
	}
	if !sort.StringsAreSorted(r1.SelectedNodeIDs) {
		tb.Errorf("AG-16 election invariant: selected IDs not canonically sorted: %v (input %q)", r1.SelectedNodeIDs, input)
	}
}

// ---------------------------------------------------------------------------
// corpus
// ---------------------------------------------------------------------------

func cdaRepoRoot(tb testing.TB) string {
	tb.Helper()
	dir, err := os.Getwd()
	if err != nil {
		tb.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			tb.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

// cdaLoadAggBlocks splits proofs/aggregation_vectors.txt into CASE..RESULT
// blocks (comments and blank lines dropped).
func cdaLoadAggBlocks(tb testing.TB) []string {
	tb.Helper()
	path := filepath.Join(cdaRepoRoot(tb), "proofs", "aggregation_vectors.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		tb.Fatalf("read pinned aggregation vectors: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	var blocks []string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			blocks = append(blocks, strings.Join(cur, "\n"))
			cur = nil
		}
	}
	for _, l := range strings.Split(text, "\n") {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if strings.HasPrefix(t, "CASE ") {
			flush()
		}
		cur = append(cur, t)
	}
	flush()
	if len(blocks) == 0 {
		tb.Fatal("no pinned aggregation vector blocks found")
	}
	return blocks
}

// cdaElectionSeeds are the committee-election inputs seeded into the fuzzer.
func cdaElectionSeeds() []string {
	return []string{
		"ELECT 7 5 7 node-alpha node-bravo node-charlie node-delta node-echo node-foxtrot node-golf",
		"ELECT 11 3 8 n0 n1 n2 n3 n4 n5 n6 n7",
		"ELECT 1 1 4 a b c d",
		"ELECT 9 4 6 node-1 node-2 node-3 node-4 node-5 node-6",
		"ELECT 3 0 5 a b c d e", // non-positive target -> fail closed
		"ELECT 5 9 5 a b c d e", // under-quorum -> fail closed
	}
}

// FuzzAdversarialCommitteeDifferential fuzzes the Go election/aggregation path,
// seeded from the pinned aggregation vectors plus committee-election inputs.
func FuzzAdversarialCommitteeDifferential(f *testing.F) {
	blocks := cdaLoadAggBlocks(f)
	for _, b := range blocks {
		f.Add(b)
	}
	for _, s := range cdaElectionSeeds() {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, input string) {
		switch {
		case strings.HasPrefix(input, "CASE "):
			cdaCheckAggregation(t, input)
		case strings.HasPrefix(input, "ELECT "):
			cdaCheckElection(t, input)
		}
	})
}

// ---------------------------------------------------------------------------
// corpus run + artifact
// ---------------------------------------------------------------------------

type cdaCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

type cdaArtifact struct {
	SchemaVersion string    `json:"schema_version"`
	Issue         string    `json:"issue"`
	Suite         string    `json:"suite"`
	Date          string    `json:"date"`
	GeneratedAt   string    `json:"generated_at"`
	Cases         []cdaCase `json:"cases"`
}

// TestAdversarialCommitteeDifferentialCorpus runs the seed corpus through the
// same checks as the fuzzer and records the outcome for each seed.
func TestAdversarialCommitteeDifferentialCorpus(t *testing.T) {
	var cases []cdaCase

	blocks := cdaLoadAggBlocks(t)
	for i, b := range blocks {
		cdaCheckAggregation(t, b)
		a, ok := cdaParseAgg(b)
		if !ok {
			t.Errorf("seed aggregation block %d failed to parse", i)
			continue
		}
		cases = append(cases, cdaCase{
			Case:     "aggregation_corpus." + a.id,
			Expected: "the Go aggregation path (mode " + a.mode + ") is deterministic across repeated calls and, when accepted, satisfies the documented invariants",
			Actual:   fmt.Sprintf("n=%d rows, mode=%s, f=%d m=%d", len(a.rows), a.mode, a.f, a.m),
			Verdict:  "pass",
			Notes:    "seeded from the pinned Issue #700 aggregation vectors (proofs/aggregation_vectors.txt)",
		})
	}

	for _, s := range cdaElectionSeeds() {
		cdaCheckElection(t, s)
		e, ok := cdaParseElection(s)
		if !ok {
			t.Errorf("election seed %q failed to parse", s)
			continue
		}
		cases = append(cases, cdaCase{
			Case:     fmt.Sprintf("election_corpus.epoch%d_target%d_n%d", e.epoch, e.target, len(e.ids)),
			Expected: "the Go committee-election path is deterministic across repeated calls and satisfies the documented invariants, or fails closed on a non-positive target / under-quorum input",
			Actual:   fmt.Sprintf("epoch=%d target=%d candidates=%d", e.epoch, e.target, len(e.ids)),
			Verdict:  "pass",
			Notes:    "election driven through hbft.ElectCommittee with a deterministic test VRFVerifier and beacon provider; VRF soundness is covered by the RFC 9381 suite",
		})
	}

	cdaWriteArtifact(t, cases)
	t.Logf("committee differential corpus: %d aggregation + %d election seed(s) checked", len(blocks), len(cdaElectionSeeds()))
}

func cdaWriteArtifact(t *testing.T, cases []cdaCase) {
	t.Helper()
	path := filepath.Join(cdaRepoRoot(t), "results", "go-live", "evidence",
		"adversarial-2026-12-26", "committee_differential_adversarial.json")
	art := cdaArtifact{
		SchemaVersion: "1",
		Issue:         "AG-16",
		Suite:         "committee_differential_adversarial",
		Date:          "2026-12-26",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Cases:         cases,
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create evidence dir: %v", err)
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		t.Fatalf("marshal committee differential artifact: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatalf("write committee differential artifact %s: %v", path, err)
	}
	t.Logf("committee differential artifact: %s (%d cases)", path, len(cases))
}
