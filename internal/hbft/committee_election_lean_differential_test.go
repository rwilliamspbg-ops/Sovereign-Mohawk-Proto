// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

//go:build lean_diff

package hbft

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Differential test: the Go selection core (selectCommitteeByScores, the real
// ElectCommittee path) versus the Lean oracle
// (proofs/LeanFormalization/CommitteeElectionOracle.lean).
//
// Lean cannot be inlined into a Go test and Go cannot call Lean, so the two
// sides are compared through a shared text grammar: this test builds a case
// file (checked-in vectors + fuzzed cases), pipes it to the oracle via
// `lake env lean --run`, and compares the oracle's RESULT lines to the Go
// core exactly. Any divergence fails with the seed, the case, and a minimized
// repro.
//
// The oracle output is parsed strictly: one RESULT per input case, in input
// order, with complete/valid tokens. A truncated, reordered, duplicated, or
// malformed result fails instead of being silently dropped by a map. Each
// Lean invocation has a timeout, and a JSONL artifact records every case
// (and any minimized repro) for CI upload.
//
// Run with: go test -tags lean_diff ./internal/hbft/ -run TestCommitteeSelection_LeanDifferentialFuzz -count=1
// Optional flags: -lean-diff-iterations N (default 300), -lean-diff-seed S,
// -lean-diff-timeout D (default 60s), -lean-diff-artifact PATH (default
// test-results/committee-election-differential/lean_diff.jsonl; empty disables).

var (
	leanDiffIterations = flag.Int("lean-diff-iterations", 300, "randomized committee-selection differential cases")
	leanDiffSeed       = flag.Int64("lean-diff-seed", 7001, "RNG seed for the differential test")
	leanDiffTimeout    = flag.Duration("lean-diff-timeout", 60*time.Second, "timeout for each Lean oracle invocation")
	leanDiffArtifact   = flag.String("lean-diff-artifact", defaultDiffArtifact(), "JSONL differential artifact path (empty disables)")
)

type leanResult struct {
	ok  bool
	ids []string
	err string // "invalidTarget" or "underQuorum <valid> <target>"
}

type artifactKey struct {
	NodeID string   `json:"node_id"`
	Score  [32]byte `json:"score"`
}

type artifactCase struct {
	ID     string        `json:"id"`
	Target int           `json:"target"`
	Keys   []artifactKey `json:"keys"`
}

type diffArtifactRow struct {
	Seed        int64         `json:"seed"`
	Iteration   int           `json:"iteration"` // -1 for checked-in vectors
	CaseID      string        `json:"case_id"`
	Domain      string        `json:"domain"` // "vector" or "fuzz"
	InputSHA256 string        `json:"input_sha256"`
	GoOK        bool          `json:"go_ok"`
	GoIDs       []string      `json:"go_ids,omitempty"`
	GoErr       string        `json:"go_err,omitempty"`
	LeanOK      bool          `json:"lean_ok"`
	LeanIDs     []string      `json:"lean_ids,omitempty"`
	LeanErr     string        `json:"lean_err,omitempty"`
	Match       bool          `json:"match"`
	Error       string        `json:"error,omitempty"`
	Minimized   *artifactCase `json:"minimized,omitempty"`
}

type diffArtifact struct {
	t    *testing.T
	path string
	rows []diffArtifactRow
}

func repoRoot() string {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return "."
	}
	return root
}

func defaultDiffArtifact() string {
	return filepath.Join(repoRoot(), "test-results", "committee-election-differential", "lean_diff.jsonl")
}

func newDiffArtifact(t *testing.T) *diffArtifact {
	path := *leanDiffArtifact
	if path != "" && !filepath.IsAbs(path) {
		// The test process cwd is the package directory; resolve relative
		// artifact paths against the repo root so CI paths like
		// test-results/full-validation/... land where the upload step expects.
		path = filepath.Join(repoRoot(), path)
	}
	a := &diffArtifact{t: t, path: path}
	if a.path == "" {
		return a
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		t.Fatalf("create differential artifact dir %s: %v", filepath.Dir(a.path), err)
	}
	return a
}

func (a *diffArtifact) record(row diffArtifactRow) {
	if a == nil || a.path == "" {
		return
	}
	a.rows = append(a.rows, row)
}

func (a *diffArtifact) write() {
	if a == nil || a.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		a.t.Errorf("create differential artifact dir %s: %v", filepath.Dir(a.path), err)
		return
	}
	f, err := os.Create(a.path)
	if err != nil {
		a.t.Errorf("write differential artifact %s: %v", a.path, err)
		return
	}
	enc := json.NewEncoder(f)
	for _, row := range a.rows {
		if err := enc.Encode(row); err != nil {
			f.Close()
			a.t.Errorf("write differential artifact %s: %v", a.path, err)
			return
		}
	}
	if err := f.Close(); err != nil {
		a.t.Errorf("close differential artifact %s: %v", a.path, err)
	}
}

func (c vecCase) artifact() artifactCase {
	keys := make([]artifactKey, len(c.keys))
	for i, k := range c.keys {
		keys[i] = artifactKey{NodeID: k.nodeID, Score: k.score}
	}
	return artifactCase{ID: c.id, Target: c.target, Keys: keys}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func inputHash(c vecCase) string {
	sum := sha256.Sum256([]byte(renderLeanInput([]vecCase{c})))
	return hex.EncodeToString(sum[:])
}

func makeRow(
	seed int64,
	iteration int,
	domain string,
	c vecCase,
	got []string,
	gerr error,
	r leanResult,
	match bool,
	minimized *artifactCase,
	errMsg string,
) diffArtifactRow {
	row := diffArtifactRow{
		Seed:        seed,
		Iteration:   iteration,
		CaseID:      c.id,
		Domain:      domain,
		InputSHA256: inputHash(c),
		GoOK:        gerr == nil,
		GoIDs:       got,
		GoErr:       errorString(gerr),
		LeanOK:      r.ok,
		LeanIDs:     r.ids,
		LeanErr:     r.err,
		Match:       match,
	}
	if minimized != nil {
		row.Minimized = minimized
	}
	if errMsg != "" {
		row.Error = errMsg
	}
	return row
}

func proofsDir() string {
	return filepath.Join("..", "..", "proofs")
}

// renderLeanInput renders cases in the oracle's input grammar (CASE blocks and
// key lines only; RESULT lines are an output convention, not input).
func renderLeanInput(cases []vecCase) string {
	var b strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&b, "CASE %s %d %d\n", c.id, c.target, len(c.keys))
		for _, k := range c.keys {
			fmt.Fprintf(&b, "%d", len(k.nodeID))
			for i := 0; i < len(k.nodeID); i++ {
				fmt.Fprintf(&b, " %d", k.nodeID[i])
			}
			for i := 0; i < 32; i++ {
				fmt.Fprintf(&b, " %d", k.score[i])
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// validateCases enforces the oracle's input domain: non-empty, unique case IDs;
// non-empty, unique node IDs per case; and no empty case batch. The Go harness
// only feeds verified candidates with unique non-empty IDs.
func validateCases(cases []vecCase) error {
	if len(cases) == 0 {
		return fmt.Errorf("no cases")
	}
	seenCases := make(map[string]struct{}, len(cases))
	for _, c := range cases {
		if c.id == "" {
			return fmt.Errorf("case with empty ID")
		}
		if _, exists := seenCases[c.id]; exists {
			return fmt.Errorf("duplicate case ID %q", c.id)
		}
		seenCases[c.id] = struct{}{}
		seenKeys := make(map[string]struct{}, len(c.keys))
		for _, k := range c.keys {
			if k.nodeID == "" {
				return fmt.Errorf("case %q: empty node ID", c.id)
			}
			if _, exists := seenKeys[k.nodeID]; exists {
				return fmt.Errorf("case %q: duplicate node ID %q", c.id, k.nodeID)
			}
			seenKeys[k.nodeID] = struct{}{}
		}
	}
	return nil
}

// parseLeanResultsStrict parses the oracle's RESULT lines and enforces the
// full framing: one line per input case, in input order, no duplicate case IDs,
// complete OK/ERR token counts, valid bytes, selected IDs that are candidates
// and unique, and underQuorum/invalidTarget counts matching the CASE header.
// The old map-based parser silently dropped malformed lines and collapsed
// duplicate IDs; this version fails closed.
func parseLeanResultsStrict(cases []vecCase, out string) (map[string]leanResult, error) {
	if err := validateCases(cases); err != nil {
		return nil, err
	}
	normalized := strings.ReplaceAll(out, "\r\n", "\n")
	lines := make([]string, 0, len(normalized))
	for _, line := range strings.Split(normalized, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) != len(cases) {
		return nil, fmt.Errorf("lean oracle returned %d RESULT lines for %d cases", len(lines), len(cases))
	}

	results := make(map[string]leanResult, len(cases))
	for i, line := range lines {
		if !strings.HasPrefix(line, "RESULT ") {
			return nil, fmt.Errorf("line %d: expected RESULT, got %q", i+1, line)
		}
		toks := strings.Fields(line)
		if len(toks) < 4 {
			return nil, fmt.Errorf("line %d: RESULT has too few tokens: %q", i+1, line)
		}
		if toks[1] != cases[i].id {
			return nil, fmt.Errorf("line %d: case ID %q does not match input case %q", i+1, toks[1], cases[i].id)
		}
		if _, exists := results[toks[1]]; exists {
			return nil, fmt.Errorf("line %d: duplicate result for case %q", i+1, toks[1])
		}
		allowed := make(map[string]struct{}, len(cases[i].keys))
		for _, k := range cases[i].keys {
			allowed[k.nodeID] = struct{}{}
		}

		switch toks[2] {
		case "OK":
			if len(toks) < 4 {
				return nil, fmt.Errorf("line %d: OK result is missing a count", i+1)
			}
			count, err := strconv.Atoi(toks[3])
			if err != nil || count <= 0 {
				return nil, fmt.Errorf("line %d: invalid selected count %q", i+1, toks[3])
			}
			index := 4
			ids := make([]string, 0, count)
			seenIDs := make(map[string]struct{}, count)
			for j := 0; j < count; j++ {
				if index >= len(toks) {
					return nil, fmt.Errorf("line %d: truncated selected ID", i+1)
				}
				idLen, err := strconv.Atoi(toks[index])
				if err != nil || idLen <= 0 {
					return nil, fmt.Errorf("line %d: invalid selected ID length %q", i+1, toks[index])
				}
				index++
				if index+idLen > len(toks) {
					return nil, fmt.Errorf("line %d: truncated selected ID bytes", i+1)
				}
				idBytes := make([]byte, idLen)
				for b := 0; b < idLen; b++ {
					value, err := strconv.Atoi(toks[index+b])
					if err != nil || value < 0 || value > 255 {
						return nil, fmt.Errorf("line %d: invalid selected ID byte %q", i+1, toks[index+b])
					}
					idBytes[b] = byte(value)
				}
				index += idLen
				id := string(idBytes)
				if _, exists := seenIDs[id]; exists {
					return nil, fmt.Errorf("line %d: duplicate selected ID %q", i+1, id)
				}
				if _, exists := allowed[id]; !exists {
					return nil, fmt.Errorf("line %d: selected ID %q is not a candidate", i+1, id)
				}
				seenIDs[id] = struct{}{}
				ids = append(ids, id)
			}
			if index != len(toks) {
				return nil, fmt.Errorf("line %d: %d trailing token(s) after selected IDs", i+1, len(toks)-index)
			}
			results[toks[1]] = leanResult{ok: true, ids: ids}
		case "ERR":
			if len(toks) == 4 && toks[3] == "invalidTarget" {
				if cases[i].target != 0 {
					return nil, fmt.Errorf("line %d: invalidTarget for non-zero target %d", i+1, cases[i].target)
				}
				results[toks[1]] = leanResult{err: "invalidTarget"}
			} else if len(toks) == 6 && toks[3] == "underQuorum" {
				valid, errValid := strconv.Atoi(toks[4])
				target, errTarget := strconv.Atoi(toks[5])
				if errValid != nil || errTarget != nil {
					return nil, fmt.Errorf("line %d: invalid underQuorum counts", i+1)
				}
				if valid != len(cases[i].keys) || target != cases[i].target {
					return nil, fmt.Errorf(
						"line %d: underQuorum counts %d/%d do not match case %d/%d",
						i+1, valid, target, len(cases[i].keys), cases[i].target,
					)
				}
				results[toks[1]] = leanResult{err: fmt.Sprintf("underQuorum %d %d", valid, target)}
			} else {
				return nil, fmt.Errorf("line %d: unknown ERR form %q", i+1, line)
			}
		default:
			return nil, fmt.Errorf("line %d: unknown result tag %q", i+1, toks[2])
		}
	}
	return results, nil
}

// runLeanOracle pipes the cases to the Lean oracle and returns its results.
// It fails the test if Lean is missing, errors, times out, or returns a
// malformed/truncated result set (silent truncation would hide a differential).
func runLeanOracle(t *testing.T, cases []vecCase) (map[string]leanResult, error) {
	t.Helper()
	if err := validateCases(cases); err != nil {
		return nil, err
	}
	if _, err := exec.LookPath("lake"); err != nil {
		return nil, fmt.Errorf("lake not found on PATH (needed to run the Lean oracle): %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *leanDiffTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lake", "env", "lean", "--run", "LeanFormalization/CommitteeElectionOracle.lean")
	cmd.Dir = proofsDir()
	cmd.Stdin = strings.NewReader(renderLeanInput(cases))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("lean oracle timed out after %s\nstdout: %s\nstderr: %s",
				*leanDiffTimeout, tailLines(stdout.String(), 5), tailLines(stderr.String(), 5))
		}
		return nil, fmt.Errorf("lean oracle failed: %w\n--- stdout ---\n%s\n--- stderr ---\n%s",
			err, tailLines(stdout.String(), 10), tailLines(stderr.String(), 10))
	}
	results, parseErr := parseLeanResultsStrict(cases, stdout.String())
	if parseErr != nil {
		return nil, fmt.Errorf("lean oracle output malformed: %w\n--- stdout ---\n%s\n--- stderr ---\n%s",
			parseErr, tailLines(stdout.String(), 10), tailLines(stderr.String(), 10))
	}
	return results, nil
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

// leanMatchesExpectation checks the oracle's answer against a checked-in
// vector's expected result (catches corpus drift).
func leanMatchesExpectation(r leanResult, c vecCase) bool {
	if c.wantOK {
		return r.ok && equalStrings(r.ids, c.want)
	}
	return !r.ok && r.err == c.wantErr
}

// leanMatchesGo checks the oracle's answer against the Go core's answer.
func leanMatchesGo(r leanResult, got []string, err error) bool {
	if r.ok {
		return err == nil && equalStrings(got, r.ids)
	}
	return err != nil && goErrMatches(err, r.err)
}

// randomCase generates a verified-candidate set in the oracle's domain:
// unique node IDs, arbitrary 32-byte scores (including ties and full-range
// values), and targets that exercise exact fit, under-quorum, and the
// non-positive rejection.
func randomCase(rng *rand.Rand, idx int) vecCase {
	pool := []string{
		"n00", "n01", "n02", "n03", "n04", "n05", "n06", "n07",
		"n08", "n09", "n10", "n11", "n12", "a", "b", "node-1", "node-10", "N1", "x_y",
	}
	n := rng.Intn(11) // 0..10 candidates
	target := rng.Intn(n + 3)

	perm := rng.Perm(len(pool))
	keys := make([]vecKey, 0, n)
	for i := 0; i < n; i++ {
		var score [32]byte
		switch rng.Intn(4) {
		case 0:
			// Small scores: abundant exact ties.
			score = be32(uint64(rng.Intn(4)))
		case 1:
			// 32-bit scores: ties possible, exercises the high half.
			score = be32(rng.Uint64() << 32)
		default:
			// Full-range scores: exercises byte order across all 32 bytes.
			for b := range score {
				score[b] = byte(rng.Intn(256))
			}
		}
		keys = append(keys, vecKey{nodeID: pool[perm[i]], score: score})
	}
	return vecCase{
		id:     fmt.Sprintf("fuzz_%d", idx),
		target: target,
		keys:   keys,
	}
}

// be32 builds the big-endian 32-byte encoding of v (zero-extended), matching
// the Lean oracle's score encoding.
func be32(v uint64) [32]byte {
	var s [32]byte
	for i := 0; i < 8; i++ {
		s[32-8+i] = byte(v >> (8 * uint(7-i)))
	}
	return s
}

// goSelect runs the Go core on a case.
func goSelect(c vecCase) ([]string, error) {
	return selectCommitteeByScores(c.candidates(), c.target)
}

// canonicalCase returns a copy with keys sorted by (score, nodeID), the same
// order the oracle/Go use. The input order is semantically irrelevant, but a
// canonical minimized repro is easier to review and diff. Callers must verify
// the canonical case still mismatches before using it as the repro.
func canonicalCase(c vecCase) vecCase {
	keys := append([]vecKey(nil), c.keys...)
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].score != keys[j].score {
			return bytes.Compare(keys[i].score[:], keys[j].score[:]) < 0
		}
		return keys[i].nodeID < keys[j].nodeID
	})
	c.keys = keys
	return c
}

// mismatchShrink minimizes a failing case by dropping candidates and lowering
// the target while the Go-vs-Lean disagreement persists. All probes of a pass
// are batched into one Lean invocation (the oracle is a process, so per-probe
// calls would be prohibitively slow), and the loop is bounded by the case size.
// shrinkAll minimizes every failing case in one batch: each pass probes all
// one-drop and one-target-decrement variants of all current failures in a
// single Lean invocation, so the number of oracle calls is O(number of shrink
// passes), not O(failures * passes).
func shrinkAll(t *testing.T, cases []vecCase) []vecCase {
	if len(cases) == 0 {
		return cases
	}
	best := append([]vecCase(nil), cases...)
	for pass := 0; pass < 32; pass++ {
		type shrinkVariant struct {
			parent    vecCase
			candidate vecCase
		}
		variants := make([]shrinkVariant, 0, len(best)*(len(best[0].keys)+1))
		for _, c := range best {
			for i := range c.keys {
				v := c
				v.keys = append(append([]vecKey(nil), c.keys[:i]...), c.keys[i+1:]...)
				v.id = fmt.Sprintf("%s_drop%d", c.id, i)
				variants = append(variants, shrinkVariant{c, v})
			}
			if c.target > 0 {
				v := c
				v.target--
				v.id = fmt.Sprintf("%s_target%d", c.id, c.target)
				variants = append(variants, shrinkVariant{c, v})
			}
		}
		candidateCases := make([]vecCase, len(variants))
		for i, sv := range variants {
			candidateCases[i] = sv.candidate
		}
		lean, err := runLeanOracle(t, candidateCases)
		if err != nil {
			t.Fatalf("shrink: lean oracle failed: %v", err)
		}
		next := make([]vecCase, 0, len(best))
		any := false
		for _, c := range best {
			found := false
			for _, sv := range variants {
				if sv.parent.id != c.id {
					continue
				}
				got, gerr := goSelect(sv.candidate)
				if !leanMatchesGo(lean[sv.candidate.id], got, gerr) {
					next = append(next, sv.candidate)
					found = true
					any = true
					break
				}
			}
			if !found {
				next = append(next, c)
			}
		}
		if !any {
			return best
		}
		best = next
	}
	return best
}

// TestCommitteeSelection_LeanDifferentialFuzz differentially tests the Go
// selection core against the Lean oracle on the checked-in vectors (staleness
// + agreement) and on seeded fuzzed cases (agreement, with a minimized repro
// on failure). Every case is written to the JSONL artifact.
func TestCommitteeSelection_LeanDifferentialFuzz(t *testing.T) {
	vectors := parseElectionVectors(t)
	if len(vectors) == 0 {
		t.Fatal("no committee election vectors found")
	}

	rng := rand.New(rand.NewSource(*leanDiffSeed))
	fuzz := make([]vecCase, 0, *leanDiffIterations)
	for i := 0; i < *leanDiffIterations; i++ {
		fuzz = append(fuzz, randomCase(rng, i))
	}

	all := make([]vecCase, 0, len(vectors)+len(fuzz))
	all = append(all, vectors...)
	all = append(all, fuzz...)

	vectorIDs := make(map[string]struct{}, len(vectors))
	for _, c := range vectors {
		vectorIDs[c.id] = struct{}{}
	}
	fuzzIndex := make(map[string]int, len(fuzz))
	for i, c := range fuzz {
		fuzzIndex[c.id] = i
	}

	artifact := newDiffArtifact(t)
	t.Cleanup(artifact.write)

	lean, err := runLeanOracle(t, all)
	if err != nil {
		t.Fatalf("lean oracle: %v", err)
	}

	for _, c := range vectors {
		r := lean[c.id]
		if !leanMatchesExpectation(r, c) {
			t.Errorf("CORPUS STALE/DIVERGED: case %s: lean=%s checked-in ok=%v want=%v",
				c.id, describeLean(r), c.wantOK, c.wantErr)
		}
	}

	type mismatch struct {
		c         vecCase
		got       []string
		gerr      error
		r         leanResult
		iteration int
		domain    string
	}
	mismatches := make([]mismatch, 0, 5)
	for _, c := range all {
		r := lean[c.id]
		got, gerr := goSelect(c)
		domain := "fuzz"
		iteration := fuzzIndex[c.id]
		if _, isVector := vectorIDs[c.id]; isVector {
			domain = "vector"
			iteration = -1
		}
		if leanMatchesGo(r, got, gerr) {
			artifact.record(makeRow(*leanDiffSeed, iteration, domain, c, got, gerr, r, true, nil, ""))
			continue
		}
		mismatches = append(mismatches, mismatch{c, got, gerr, r, iteration, domain})
		if len(mismatches) >= 5 {
			t.Errorf("... 5 mismatches shown; further mismatches suppressed")
			break
		}
	}
	if len(mismatches) == 0 {
		t.Logf("lean differential: %d vectors + %d fuzz cases matched (seed %d, artifact %s)",
			len(vectors), len(fuzz), *leanDiffSeed, artifact.path)
		return
	}

	// Minimize all failures together (one Lean batch per shrink pass), then
	// canonicalize each minimized repro and verify it still mismatches before
	// using it in the artifact/report.
	originals := make([]vecCase, len(mismatches))
	for i, m := range mismatches {
		originals[i] = m.c
	}
	minimized := shrinkAll(t, originals)
	candidates := make([]vecCase, len(minimized))
	for i, m := range minimized {
		candidates[i] = canonicalCase(m)
	}
	leanCandidates, err := runLeanOracle(t, candidates)
	if err != nil {
		t.Fatalf("shrink: lean oracle failed: %v", err)
	}
	final := append([]vecCase(nil), minimized...)
	for i := range final {
		got, gerr := goSelect(candidates[i])
		if leanMatchesGo(leanCandidates[candidates[i].id], got, gerr) {
			final[i] = candidates[i]
		}
	}
	leanFinal, err := runLeanOracle(t, final)
	if err != nil {
		t.Fatalf("shrink: lean oracle failed: %v", err)
	}

	for i, m := range mismatches {
		gotMin, gerrMin := goSelect(final[i])
		minimizedCopy := final[i].artifact()
		artifact.record(makeRow(*leanDiffSeed, m.iteration, m.domain, m.c, m.got, m.gerr, m.r, false, &minimizedCopy, "DIFFERENTIAL MISMATCH"))
		t.Errorf("DIFFERENTIAL MISMATCH seed=%d case=%s\n  input:     %s\n  lean:      %s\n  go:        %v (err=%v)\n  minimized: %s\n  go(min):    %v (err=%v)\n  lean(min):  %s",
			*leanDiffSeed, m.c.id, renderLeanInput([]vecCase{m.c}), describeLean(m.r), m.got, m.gerr,
			renderLeanInput([]vecCase{final[i]}), gotMin, gerrMin, describeLean(leanFinal[final[i].id]))
	}
	t.Logf("lean differential: %d vectors + %d fuzz cases checked (seed %d, %d mismatches, artifact %s)",
		len(vectors), len(fuzz), *leanDiffSeed, len(mismatches), artifact.path)
}

func describeLean(r leanResult) string {
	if r.ok {
		return fmt.Sprintf("OK %v", r.ids)
	}
	return "ERR " + r.err
}

// TestCommitteeSelection_LeanDifferentialStrict covers the strict oracle-output
// parser without invoking Lean: reordered/truncated/duplicated/malformed RESULT
// lines, invalid counts, non-candidate IDs, and invalid input domains must all
// fail closed.
func TestCommitteeSelection_LeanDifferentialStrict(t *testing.T) {
	key := func(nodeID string, score byte) vecKey {
		var s [32]byte
		s[0] = score
		return vecKey{nodeID: nodeID, score: s}
	}
	renderOK := func(id string, ids ...string) string {
		var b strings.Builder
		fmt.Fprintf(&b, "RESULT %s OK %d", id, len(ids))
		for _, id := range ids {
			fmt.Fprintf(&b, " %d", len(id))
			for i := 0; i < len(id); i++ {
				fmt.Fprintf(&b, " %d", id[i])
			}
		}
		return b.String()
	}
	base := []vecCase{{id: "ok1", target: 1, keys: []vecKey{key("a", 1), key("b", 2)}}}
	under := []vecCase{{id: "z4", target: 4, keys: []vecKey{key("a", 1), key("b", 2), key("c", 3)}}}

	tests := []struct {
		name    string
		cases   []vecCase
		out     string
		wantErr bool
	}{
		{"valid OK", base, renderOK("ok1", "a"), false},
		{"valid invalidTarget", []vecCase{{id: "z0", target: 0, keys: []vecKey{key("a", 1)}}}, "RESULT z0 ERR invalidTarget", false},
		{"valid underQuorum", under, "RESULT z4 ERR underQuorum 3 4", false},
		{"wrong order/case ID", base, "RESULT other OK 1 1 97", true},
		{"missing line", []vecCase{base[0], {id: "ok2", target: 1, keys: []vecKey{key("c", 3)}}}, renderOK("ok1", "a"), true},
		{"extra line", base, renderOK("ok1", "a") + "\n" + renderOK("ok1", "a"), true},
		{"malformed OK count", base, "RESULT ok1 OK 2 1 97", true},
		{"trailing token", base, "RESULT ok1 OK 1 1 97 100", true},
		{"empty selected ID", base, "RESULT ok1 OK 1 0", true},
		{"bad selected ID byte", base, "RESULT ok1 OK 1 1 300", true},
		{"duplicate selected ID", base, "RESULT ok1 OK 2 1 97 1 97", true},
		{"unknown selected ID", base, "RESULT ok1 OK 1 1 99", true},
		{"invalidTarget nonzero target", []vecCase{{id: "z1", target: 1, keys: []vecKey{key("a", 1)}}}, "RESULT z1 ERR invalidTarget", true},
		{"underQuorum count mismatch", under, "RESULT z4 ERR underQuorum 4 4", true},
		{"duplicate input case ID", []vecCase{base[0], base[0]}, renderOK("ok1", "a") + "\n" + renderOK("ok1", "a"), true},
		{"empty input case ID", []vecCase{{id: "", target: 1, keys: []vecKey{key("a", 1)}}}, "RESULT  OK 1 1 97", true},
		{"duplicate input key ID", []vecCase{{id: "dup", target: 2, keys: []vecKey{key("a", 1), key("a", 2)}}}, "RESULT dup OK 2 1 97 1 97", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseLeanResultsStrict(tc.cases, tc.out)
			if (err != nil) != tc.wantErr {
				t.Errorf("parseLeanResultsStrict error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// TestCommitteeSelectionCanonicalCase checks the canonical key ordering used
// for minimized repros.
func TestCommitteeSelectionCanonicalCase(t *testing.T) {
	c := vecCase{
		id:     "canon",
		target: 2,
		keys: []vecKey{
			{nodeID: "b", score: mustScore(2)},
			{nodeID: "a", score: mustScore(1)},
			{nodeID: "c", score: mustScore(2)},
		},
	}
	canon := canonicalCase(c)
	got := []string{canon.keys[0].nodeID, canon.keys[1].nodeID, canon.keys[2].nodeID}
	want := []string{"a", "b", "c"}
	if !equalStrings(got, want) {
		t.Errorf("canonical keys = %v, want %v", got, want)
	}
}

func mustScore(v byte) [32]byte {
	var s [32]byte
	s[0] = v
	return s
}

// TestDifferentialArtifactJSON verifies the JSONL artifact writer and the
// exported/minimized shape without invoking Lean.
func TestDifferentialArtifactJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "lean_diff.jsonl")
	artifact := &diffArtifact{t: t, path: path, rows: []diffArtifactRow{
		{Seed: 7, Iteration: 0, CaseID: "fuzz_0", Domain: "fuzz", InputSHA256: "abc", GoOK: true, LeanOK: true, Match: true},
	}}
	artifact.write()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	if !strings.Contains(string(data), `"case_id":"fuzz_0"`) || !strings.Contains(string(data), `"match":true`) {
		t.Errorf("artifact JSON missing expected fields: %s", data)
	}
}
