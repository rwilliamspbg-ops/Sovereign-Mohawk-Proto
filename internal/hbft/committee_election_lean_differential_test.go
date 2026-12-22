// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

//go:build lean_diff

package hbft

import (
	"flag"
	"fmt"
	"math/rand"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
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
// Run with: go test -tags lean_diff ./internal/hbft/ -run TestCommitteeSelection_LeanDifferentialFuzz -count=1
// Optional flags: -lean-diff-iterations N (default 300), -lean-diff-seed S.

var (
	leanDiffIterations = flag.Int("lean-diff-iterations", 300, "randomized committee-selection differential cases")
	leanDiffSeed       = flag.Int64("lean-diff-seed", 7001, "RNG seed for the differential test")
)

type leanResult struct {
	ok  bool
	ids []string
	err string // "invalidTarget" or "underQuorum <valid> <target>"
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

func parseLeanResults(out string) map[string]leanResult {
	res := make(map[string]leanResult)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "RESULT ") {
			continue
		}
		toks := strings.Fields(line)
		if len(toks) < 4 {
			continue
		}
		id := toks[1]
		switch toks[2] {
		case "OK":
			r := leanResult{ok: true}
			k := 0
			fmt.Sscanf(toks[3], "%d", &k)
			idx := 4
			for i := 0; i < k; i++ {
				if idx+1 >= len(toks) {
					return res
				}
				var idLen int
				fmt.Sscanf(toks[idx], "%d", &idLen)
				idx++
				idBytes := make([]byte, 0, idLen)
				for j := 0; j < idLen; j++ {
					if idx >= len(toks) {
						return res
					}
					var b int
					fmt.Sscanf(toks[idx], "%d", &b)
					idBytes = append(idBytes, byte(b))
					idx++
				}
				r.ids = append(r.ids, string(idBytes))
			}
			res[id] = r
		case "ERR":
			if len(toks) >= 5 && toks[3] == "underQuorum" {
				res[id] = leanResult{err: "underQuorum " + toks[4] + " " + toks[5]}
			} else if len(toks) >= 4 && toks[3] == "invalidTarget" {
				res[id] = leanResult{err: "invalidTarget"}
			}
		}
	}
	return res
}

// runLeanOracle pipes the cases to the Lean oracle and returns its results.
// It fails the test if Lean is missing, errors, or returns a different number
// of RESULT lines than cases (silent truncation would hide a differential).
func runLeanOracle(t *testing.T, cases []vecCase) (map[string]leanResult, error) {
	t.Helper()
	if _, err := exec.LookPath("lake"); err != nil {
		return nil, fmt.Errorf("lake not found on PATH (needed to run the Lean oracle): %w", err)
	}
	cmd := exec.Command("lake", "env", "lean", "--run", "LeanFormalization/CommitteeElectionOracle.lean")
	cmd.Dir = proofsDir()
	cmd.Stdin = strings.NewReader(renderLeanInput(cases))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("lean oracle failed: %w\n%s", err, out)
	}
	res := parseLeanResults(string(out))
	if len(res) != len(cases) {
		return nil, fmt.Errorf("lean oracle returned %d results for %d cases (tail: %s)", len(res), len(cases), tailLines(string(out), 5))
	}
	return res, nil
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

// mismatchShrink minimizes a failing case by dropping candidates and lowering
// the target while the Go-vs-Lean disagreement persists. All probes of a pass
// are batched into one Lean invocation (the oracle is a process, so per-probe
// calls would be prohibitively slow), and the loop is bounded by the case size.
func mismatchShrink(t *testing.T, c vecCase) vecCase {
	best := c
	for pass := 0; pass < 32; pass++ {
		variants := make([]vecCase, 0, len(best.keys)+1)
		for i := range best.keys {
			v := best
			v.keys = append(append([]vecKey(nil), best.keys[:i]...), best.keys[i+1:]...)
			v.id = fmt.Sprintf("%s_drop%d", best.id, i)
			variants = append(variants, v)
		}
		if best.target > 0 {
			v := best
			v.target--
			v.id = fmt.Sprintf("%s_target%d", best.id, best.target)
			variants = append(variants, v)
		}
		lean, err := runLeanOracle(t, variants)
		if err != nil {
			t.Fatalf("shrink: lean oracle failed: %v", err)
		}
		next, ok := vecCase{}, false
		for _, v := range variants {
			got, gerr := goSelect(v)
			if !leanMatchesGo(lean[v.id], got, gerr) {
				next, ok = v, true
				break
			}
		}
		if !ok {
			return best
		}
		best = next
	}
	return best
}

// TestCommitteeSelection_LeanDifferentialFuzz differentially tests the Go
// selection core against the Lean oracle on the checked-in vectors (staleness
// + agreement) and on seeded fuzzed cases (agreement, with a minimized repro
// on failure).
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

	shrunk := 0
	for _, c := range all {
		r := lean[c.id]
		got, gerr := goSelect(c)
		if leanMatchesGo(r, got, gerr) {
			continue
		}
		if shrunk == 0 {
			minimal := mismatchShrink(t, c)
			leanMin, err := runLeanOracle(t, []vecCase{minimal})
			if err != nil {
				t.Fatalf("shrink: lean oracle failed: %v", err)
			}
			t.Errorf("DIFFERENTIAL MISMATCH seed=%d case=%s\n  input:     %s\n  lean:      %s\n  go:        %v (err=%v)\n  minimized: %s\n  lean(min): %s",
				*leanDiffSeed, c.id, renderLeanInput([]vecCase{c}), describeLean(r), got, gerr,
				renderLeanInput([]vecCase{minimal}), describeLean(leanMin[minimal.id]))
			shrunk++
			continue
		}
		t.Errorf("DIFFERENTIAL MISMATCH seed=%d case=%s (not shrunk; first mismatch was minimized)\n  input: %s\n  lean:  %s\n  go:    %v (err=%v)",
			*leanDiffSeed, c.id, renderLeanInput([]vecCase{c}), describeLean(r), got, gerr)
		shrunk++
		if shrunk >= 5 {
			t.Errorf("... 5 mismatches shown; further mismatches suppressed")
			break
		}
	}

	t.Logf("lean differential: %d vectors + %d fuzz cases matched (seed %d)", len(vectors), len(fuzz), *leanDiffSeed)
}

func describeLean(r leanResult) string {
	if r.ok {
		return fmt.Sprintf("OK %v", r.ids)
	}
	return "ERR " + r.err
}