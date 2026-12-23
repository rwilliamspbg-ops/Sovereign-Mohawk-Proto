// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

//go:build lean_diff

package internal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Differential test: the pure Go aggregation core (SimpleAggregateMean,
// MultiKrumAggregate, DeriveByzantineF — the functions behind
// RPCHandler.simpleAggregate, multiKrumAggregateF and aggregateCommittee)
// versus the Lean oracle (proofs/LeanFormalization/AggregationOracle.lean).
//
// Lean cannot be inlined into a Go test and Go cannot call Lean, so the two
// sides are compared through a shared text grammar: this test builds a case
// file (checked-in vectors + fuzzed cases), pipes it to the oracle via
// `lake env lean --run`, and compares the oracle's RESULT lines to the Go core
// exactly (float64 bit patterns, selected indices, and fail-closed error tags).
//
// The oracle output is parsed strictly: one RESULT per input case, in input
// order, with complete/valid tokens. A truncated, reordered, duplicated, or
// malformed result fails instead of being silently dropped by a map. Each
// Lean invocation has a timeout, and a JSONL artifact records every case (and
// any minimized repro) for CI upload.
//
// Run with: go test -tags lean_diff ./internal/ -run TestAggregation_LeanDifferentialFuzz -count=1
// Optional flags: -lean-diff-iterations N (default 300), -lean-diff-seed S,
// -lean-diff-timeout D (default 60s), -lean-diff-artifact PATH (default
// test-results/aggregation-differential/lean_diff.jsonl; empty disables).

var (
	aggDiffIterations = flag.Int("lean-diff-iterations", 300, "randomized aggregation differential cases")
	aggDiffSeed       = flag.Int64("lean-diff-seed", 7001, "RNG seed for the differential test")
	aggDiffTimeout    = flag.Duration("lean-diff-timeout", 60*time.Second, "timeout for each Lean oracle invocation")
	aggDiffArtifact   = flag.String("lean-diff-artifact", defaultAggArtifact(), "JSONL differential artifact path (empty disables)")
)

// aggCase is one aggregation request in the shared text grammar. Rows are
// bit patterns (ragged rows are allowed and exercise the dimension-mismatch
// path); the header D is the declared dimension (equal to the first row's
// length for well-formed cases).
type aggCase struct {
	ID         string
	Mode       string // "mean" | "mdkrum" | "committee"
	N, D, F, M int
	FracBits   uint64
	Rows       [][]uint64
	// Checked-in expectation (corpus RESULT line), used for corpus-drift checks.
	WantOK   bool
	WantMean []uint64
	WantSel  []int
	WantErr  string
}

type aggArtifactRow struct {
	Seed        int64    `json:"seed"`
	Iteration   int      `json:"iteration"` // -1 for checked-in vectors
	CaseID      string   `json:"case_id"`
	Domain      string   `json:"domain"` // "vector" or "fuzz"
	InputSHA256 string   `json:"input_sha256"`
	GoOK        bool     `json:"go_ok"`
	GoMean      []uint64 `json:"go_mean_bits,omitempty"`
	GoSel       []int    `json:"go_selected,omitempty"`
	GoErr       string   `json:"go_err,omitempty"`
	LeanOK      bool     `json:"lean_ok"`
	LeanMean    []uint64 `json:"lean_mean_bits,omitempty"`
	LeanSel     []int    `json:"lean_selected,omitempty"`
	LeanErr     string   `json:"lean_err,omitempty"`
	Match       bool     `json:"match"`
	Error       string   `json:"error,omitempty"`
	Minimized   *aggCase `json:"minimized,omitempty"`
}

type aggArtifact struct {
	t    *testing.T
	path string
	rows []aggArtifactRow
}

func repoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "."
		}
		dir = parent
	}
}

func defaultAggArtifact() string {
	return filepath.Join(repoRoot(), "test-results", "aggregation-differential", "lean_diff.jsonl")
}

func newAggArtifact(t *testing.T) *aggArtifact {
	path := *aggDiffArtifact
	if path != "" && !filepath.IsAbs(path) {
		// The test process cwd is the package directory; resolve relative
		// artifact paths against the repo root so CI paths like
		// test-results/full-validation/... land where the upload step expects.
		path = filepath.Join(repoRoot(), path)
	}
	a := &aggArtifact{t: t, path: path}
	if a.path == "" {
		return a
	}
	if err := os.MkdirAll(filepath.Dir(a.path), 0o755); err != nil {
		t.Fatalf("create differential artifact dir %s: %v", filepath.Dir(a.path), err)
	}
	return a
}

func (a *aggArtifact) record(row aggArtifactRow) {
	if a == nil || a.path == "" {
		return
	}
	a.rows = append(a.rows, row)
}

func (a *aggArtifact) write() {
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

// parseAggVectors parses proofs/aggregation_vectors.txt: CASE headers with n
// update lines (`<len> <len UInt64 bits...>`) and a RESULT line per case.
// CRLF is normalized. Malformed structure is a hard error (the corpus is
// generated by the Lean oracle; a hand-edit must fail loudly).
func parseAggVectors(t *testing.T) []aggCase {
	t.Helper()
	path := filepath.Join(repoRoot(), "proofs", "aggregation_vectors.txt")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read aggregation vectors: %v", err)
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := make([]string, 0, len(strings.Split(text, "\n")))
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, strings.TrimSpace(line))
		}
	}

	var cases []aggCase
	var cur *aggCase
	flush := func() {
		if cur != nil {
			cases = append(cases, *cur)
			cur = nil
		}
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "#") {
			continue
		}
		toks := strings.Fields(line)
		switch toks[0] {
		case "CASE":
			flush()
			if len(toks) != 8 {
				t.Fatalf("malformed CASE line %q: want 8 fields", line)
			}
			n, err1 := strconv.Atoi(toks[3])
			d, err2 := strconv.Atoi(toks[4])
			f, err3 := strconv.Atoi(toks[5])
			m, err4 := strconv.Atoi(toks[6])
			frac, err5 := strconv.ParseUint(toks[7], 10, 64)
			if err1 != nil || err2 != nil || err3 != nil || err4 != nil || err5 != nil {
				t.Fatalf("malformed CASE line %q: %v %v %v %v %v", line, err1, err2, err3, err4, err5)
			}
			cur = &aggCase{ID: toks[1], Mode: toks[2], N: n, D: d, F: f, M: m, FracBits: frac}
		case "RESULT":
			if cur == nil {
				t.Fatalf("RESULT without CASE: %q", line)
			}
			applyAggResult(cur, toks)
		default:
			// update line: <len> <len bits>
			if cur == nil {
				t.Fatalf("update line without CASE: %q", line)
			}
			len64, err := strconv.Atoi(toks[0])
			if err != nil || len64 != len(toks)-1 {
				t.Fatalf("malformed update line %q", line)
			}
			row := make([]uint64, len64)
			for i := 0; i < len64; i++ {
				b, err := strconv.ParseUint(toks[i+1], 10, 64)
				if err != nil {
					t.Fatalf("malformed update bit %q in %q", toks[i+1], line)
				}
				row[i] = b
			}
			cur.Rows = append(cur.Rows, row)
		}
	}
	flush()
	if len(cases) == 0 {
		t.Fatal("no aggregation vectors found")
	}
	seen := make(map[string]struct{}, len(cases))
	for _, c := range cases {
		if _, exists := seen[c.ID]; exists {
			t.Fatalf("duplicate aggregation vector ID %q", c.ID)
		}
		seen[c.ID] = struct{}{}
	}
	return cases
}

// applyAggResult parses a RESULT line into the case's checked-in expectation.
func applyAggResult(c *aggCase, toks []string) {
	if len(toks) < 4 || toks[1] != c.ID {
		c.WantErr = "malformedResult"
		return
	}
	switch toks[2] {
	case "OK":
		if len(toks) < 5+1 {
			c.WantErr = "malformedOK"
			return
		}
		d, err := strconv.Atoi(toks[3])
		if err != nil || d != c.D {
			c.WantErr = "OK dimension mismatch"
			return
		}
		if len(toks) < 5+d {
			c.WantErr = "OK truncated"
			return
		}
		mean := make([]uint64, d)
		for i := 0; i < d; i++ {
			b, err := strconv.ParseUint(toks[4+i], 10, 64)
			if err != nil {
				c.WantErr = "OK bad bit"
				return
			}
			mean[i] = b
		}
		k, err := strconv.Atoi(toks[4+d])
		if err != nil || k != len(toks)-(5+d) {
			c.WantErr = "OK selected count mismatch"
			return
		}
		sel := make([]int, 0, k)
		for i := 0; i < k; i++ {
			v, err := strconv.Atoi(toks[5+d+i])
			if err != nil || v < 0 || v >= c.N {
				c.WantErr = "OK bad selected index"
				return
			}
			sel = append(sel, v)
		}
		c.WantOK = true
		c.WantMean = mean
		c.WantSel = sel
	case "ERR":
		tag := toks[3]
		switch tag {
		case "fAdjusted":
			if len(toks) != 5 {
				c.WantErr = "malformed fAdjusted"
				return
			}
			f, err := strconv.Atoi(toks[4])
			if err != nil {
				c.WantErr = "malformed fAdjusted"
				return
			}
			c.WantErr = fmt.Sprintf("fAdjusted %d", f)
		case "precondition", "scoreOverflow", "nonFiniteInput", "dimensionMismatch", "emptyInput", "distanceOverflow", "nonFiniteMean":
			if len(toks) != 4 {
				c.WantErr = "malformed ERR"
				return
			}
			c.WantErr = tag
		default:
			c.WantErr = "unknown ERR tag " + tag
		}
	default:
		c.WantErr = "unknown result tag " + toks[2]
	}
}

func (c aggCase) updates() [][]float64 {
	out := make([][]float64, len(c.Rows))
	for i, row := range c.Rows {
		vals := make([]float64, len(row))
		for j, b := range row {
			vals[j] = math.Float64frombits(b)
		}
		out[i] = vals
	}
	return out
}

type aggOutcome struct {
	OK   bool
	Mean []uint64
	Sel  []int
	Err  string
}

// goErrTag maps a Go core error to the oracle's fail-closed tag.
func goErrTag(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errNonFiniteGradient):
		return "nonFiniteInput"
	case errors.Is(err, errDistanceOverflow):
		return "distanceOverflow"
	case errors.Is(err, errScoreOverflow):
		return "scoreOverflow"
	case errors.Is(err, errNonFiniteMean):
		return "nonFiniteMean"
	case strings.Contains(err.Error(), "dimension"):
		return "dimensionMismatch"
	case strings.Contains(err.Error(), "n > 2f+2"), strings.Contains(err.Error(), "non-negative f"), strings.Contains(err.Error(), "invalid multi-krum neighbor count"):
		return "precondition"
	case errors.Is(err, errNonFiniteMeanInput):
		return "nonFiniteInput"
	case strings.Contains(err.Error(), "at least one update"):
		return "emptyInput"
	default:
		return "error:" + err.Error()
	}
}

// goCompute runs the pure Go core for a case, in the same mode/order as the
// oracle's evalSpec.
func (c aggCase) goCompute() aggOutcome {
	updates := c.updates()
	if len(updates) == 0 {
		return aggOutcome{Err: "emptyInput"}
	}
	switch c.Mode {
	case "mean":
		mean, err := SimpleAggregateMean(updates)
		if err != nil {
			return aggOutcome{Err: goErrTag(err)}
		}
		return aggOutcome{OK: true, Mean: MeanBits(mean)}
	case "committee":
		der := DeriveByzantineF(c.N, math.Float64frombits(c.FracBits))
		if der.Adjusted {
			return aggOutcome{Err: fmt.Sprintf("fAdjusted %d", der.F)}
		}
		mean, sel, _, err := MultiKrumAggregate(updates, der.F, 0)
		if err != nil {
			return aggOutcome{Err: goErrTag(err)}
		}
		return aggOutcome{OK: true, Mean: MeanBits(mean), Sel: sel}
	default: // mdkrum
		mean, sel, _, err := MultiKrumAggregate(updates, c.F, c.M)
		if err != nil {
			return aggOutcome{Err: goErrTag(err)}
		}
		return aggOutcome{OK: true, Mean: MeanBits(mean), Sel: sel}
	}
}

// sameMeanBits compares bit patterns, normalizing signed zero (-0.0 and 0.0
// are numerically equal; the oracle and Go may legitimately differ in the
// sign of a zero result).
func sameMeanBits(a, b []uint64) bool {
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

func sameOutcome(a, b aggOutcome) bool {
	if a.OK != b.OK {
		return false
	}
	if a.OK {
		return sameMeanBits(a.Mean, b.Mean) && equalInts(a.Sel, b.Sel)
	}
	return a.Err == b.Err
}

func equalInts(a, b []int) bool {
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

// leanOutcome is the parsed oracle RESULT for one case.
type leanOutcome struct {
	OK   bool
	Mean []uint64
	Sel  []int
	Err  string
}

// leanInput renders cases in the oracle's input grammar.
func renderAggInput(cases []aggCase) string {
	var b strings.Builder
	for _, c := range cases {
		fmt.Fprintf(&b, "CASE %s %s %d %d %d %d %d\n", c.ID, c.Mode, c.N, c.D, c.F, c.M, c.FracBits)
		for _, row := range c.Rows {
			fmt.Fprintf(&b, "%d", len(row))
			for _, bit := range row {
				fmt.Fprintf(&b, " %d", bit)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// parseLeanResultsStrict parses the oracle's RESULT lines and enforces the full
// framing: one line per input case, in input order, exact token counts, valid
// bit patterns, selected indices that are in range and unique, and ERR forms
// with the exact arity. Truncated/reordered/duplicated/malformed output fails
// closed instead of being dropped by a map.
func parseLeanResultsStrict(cases []aggCase, out string) (map[string]leanOutcome, error) {
	if len(cases) == 0 {
		return nil, fmt.Errorf("no cases")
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
	results := make(map[string]leanOutcome, len(cases))
	seen := make(map[string]struct{}, len(cases))
	for i, line := range lines {
		if !strings.HasPrefix(line, "RESULT ") {
			return nil, fmt.Errorf("line %d: expected RESULT, got %q", i+1, line)
		}
		toks := strings.Fields(line)
		if len(toks) < 4 {
			return nil, fmt.Errorf("line %d: RESULT has too few tokens: %q", i+1, line)
		}
		if toks[1] != cases[i].ID {
			return nil, fmt.Errorf("line %d: case ID %q does not match input case %q", i+1, toks[1], cases[i].ID)
		}
		if _, exists := results[toks[1]]; exists {
			return nil, fmt.Errorf("line %d: duplicate result for case %q", i+1, toks[1])
		}
		seen[toks[1]] = struct{}{}
		switch toks[2] {
		case "OK":
			if len(toks) < 6 {
				return nil, fmt.Errorf("line %d: OK result is missing a count", i+1)
			}
			if len(cases[i].Rows) == 0 {
				return nil, fmt.Errorf("line %d: case has no updates", i+1)
			}
			d, err := strconv.Atoi(toks[3])
			if err != nil || d != len(cases[i].Rows[0]) {
				return nil, fmt.Errorf("line %d: OK dimension %d does not match input", i+1, d)
			}
			if len(toks) < 5+d {
				return nil, fmt.Errorf("line %d: OK truncated (need at least the selected count)", i+1)
			}
			k, err := strconv.Atoi(toks[4+d])
			if err != nil {
				return nil, fmt.Errorf("line %d: OK bad selected count %q", i+1, toks[4+d])
			}
			if want := 5 + d + k; len(toks) != want {
				return nil, fmt.Errorf("line %d: OK has %d tokens, want %d", i+1, len(toks), want)
			}
			mean := make([]uint64, d)
			for j := 0; j < d; j++ {
				b, err := strconv.ParseUint(toks[4+j], 10, 64)
				if err != nil {
					return nil, fmt.Errorf("line %d: OK bad mean bit %q", i+1, toks[4+j])
				}
				mean[j] = b
			}
			sel := make([]int, 0, k)
			seenSel := make(map[int]struct{}, k)
			for j := 0; j < k; j++ {
				v, err := strconv.Atoi(toks[5+d+j])
				if err != nil || v < 0 || v >= len(cases[i].Rows) {
					return nil, fmt.Errorf("line %d: OK selected index %d out of range", i+1, v)
				}
				if _, exists := seenSel[v]; exists {
					return nil, fmt.Errorf("line %d: duplicate selected index %d", i+1, v)
				}
				seenSel[v] = struct{}{}
				sel = append(sel, v)
			}
			results[toks[1]] = leanOutcome{OK: true, Mean: mean, Sel: sel}
		case "ERR":
			tag := toks[3]
			switch tag {
			case "fAdjusted":
				if len(toks) != 5 {
					return nil, fmt.Errorf("line %d: fAdjusted wants one count", i+1)
				}
				f, err := strconv.Atoi(toks[4])
				if err != nil {
					return nil, fmt.Errorf("line %d: fAdjusted bad count", i+1)
				}
				results[toks[1]] = leanOutcome{Err: fmt.Sprintf("fAdjusted %d", f)}
			case "precondition", "scoreOverflow", "nonFiniteInput", "dimensionMismatch", "emptyInput", "distanceOverflow", "nonFiniteMean":
				if len(toks) != 4 {
					return nil, fmt.Errorf("line %d: ERR %s wants no detail", i+1, tag)
				}
				results[toks[1]] = leanOutcome{Err: tag}
			default:
				return nil, fmt.Errorf("line %d: unknown ERR tag %q", i+1, tag)
			}
		default:
			return nil, fmt.Errorf("line %d: unknown result tag %q", i+1, toks[2])
		}
	}
	if len(seen) != len(cases) {
		return nil, fmt.Errorf("lean oracle returned results for %d cases, want %d", len(seen), len(cases))
	}
	return results, nil
}

// runLeanOracle pipes the cases to the Lean oracle and returns its results.
func runLeanOracle(t *testing.T, cases []aggCase) (map[string]leanOutcome, error) {
	t.Helper()
	if _, err := exec.LookPath("lake"); err != nil {
		return nil, fmt.Errorf("lake not found on PATH (needed to run the Lean oracle): %w", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *aggDiffTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "lake", "env", "lean", "--run", "LeanFormalization/AggregationOracle.lean")
	cmd.Dir = filepath.Join(repoRoot(), "proofs")
	cmd.Stdin = strings.NewReader(renderAggInput(cases))
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("lean oracle timed out after %s\nstdout: %s\nstderr: %s",
				*aggDiffTimeout, tailLinesAgg(stdout.String(), 5), tailLinesAgg(stderr.String(), 5))
		}
		return nil, fmt.Errorf("lean oracle failed: %w\n--- stdout ---\n%s\n--- stderr ---\n%s",
			err, tailLinesAgg(stdout.String(), 10), tailLinesAgg(stderr.String(), 10))
	}
	results, parseErr := parseLeanResultsStrict(cases, stdout.String())
	if parseErr != nil {
		return nil, fmt.Errorf("lean oracle output malformed: %w\n--- stdout ---\n%s\n--- stderr ---\n%s",
			parseErr, tailLinesAgg(stdout.String(), 10), tailLinesAgg(stderr.String(), 10))
	}
	return results, nil
}

func tailLinesAgg(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

func inputHashAgg(c aggCase) string {
	sum := sha256.Sum256([]byte(renderAggInput([]aggCase{c})))
	return hex.EncodeToString(sum[:])
}

// randomAggCase generates a case exercising the documented domain: finite and
// non-finite inputs, ties, large/small magnitudes, ragged rows, explicit and
// default m, f values that satisfy and violate n > 2f+2, and committee modes
// with several tolerance fractions.
func randomAggCase(rng *rand.Rand, idx int) aggCase {
	pool := []string{
		"0", "1", "-1", "2", "-2", "3", "-3", "0.1", "-0.1", "0.5", "1.5", "-1.5",
		"1e308", "-1e308", "1e154", "-1e154", "5e-324", "-5e-324", "0.3333333333333333",
	}
	mode := []string{"mean", "mdkrum", "committee"}[rng.Intn(3)]
	n := 1 + rng.Intn(12)
	d := 1 + rng.Intn(6)
	if mode == "mean" {
		n = 1 + rng.Intn(8)
	}
	f := rng.Intn(5)
	m := 0
	if rng.Intn(2) == 0 {
		m = 1 + rng.Intn(n+2)
	}
	fracBits := uint64(0)
	if mode == "committee" {
		switch rng.Intn(6) {
		case 0:
			fracBits = math.Float64bits(0)
		case 1:
			fracBits = math.Float64bits(0.1)
		case 2:
			fracBits = math.Float64bits(0.33)
		case 3:
			fracBits = math.Float64bits(0.5)
		case 4:
			fracBits = math.Float64bits(0.9)
		default:
			fracBits = math.Float64bits(rng.Float64())
		}
	}

	mkVals := func(k int) []uint64 {
		row := make([]uint64, k)
		for j := range row {
			switch rng.Intn(12) {
			case 0:
				row[j] = math.Float64bits(math.NaN())
			case 1:
				row[j] = math.Float64bits(math.Inf(1))
			case 2:
				row[j] = math.Float64bits(math.Inf(-1))
			case 3:
				row[j] = math.Float64bits(-0.0)
			case 4:
				row[j] = math.Float64bits(1e154) // finite distances, overflowing 3-sums
			case 5:
				row[j] = math.Float64bits(1e308) // overflowing distances
			default:
				v, err := strconv.ParseFloat(pool[rng.Intn(len(pool))], 64)
				if err != nil {
					v = 0
				}
				row[j] = math.Float64bits(v)
			}
		}
		return row
	}

	rows := make([][]uint64, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, mkVals(d))
	}
	// Ragged rows exercise the dimension-mismatch path (header keeps D).
	if rng.Intn(20) == 0 && len(rows) > 1 {
		target := 1 + rng.Intn(len(rows)-1)
		if rng.Intn(2) == 0 {
			rows[target] = append(rows[target], math.Float64bits(7))
		} else if len(rows[target]) > 1 {
			rows[target] = rows[target][:len(rows[target])-1]
		}
	}
	return aggCase{
		ID:       fmt.Sprintf("fuzz_%d", idx),
		Mode:     mode,
		N:        n,
		D:        d,
		F:        f,
		M:        m,
		FracBits: fracBits,
		Rows:     rows,
	}
}

func parseFloatOrNaN(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// shrinkAgg minimizes failing cases by dropping rows and lowering f/m while
// the Go-vs-Lean disagreement persists. All probes of a pass are batched into
// one Lean invocation (the oracle is a process), and the loop is bounded.
func shrinkAgg(t *testing.T, cases []aggCase) []aggCase {
	if len(cases) == 0 {
		return cases
	}
	best := append([]aggCase(nil), cases...)
	for pass := 0; pass < 32; pass++ {
		type variant struct {
			parent    aggCase
			candidate aggCase
		}
		variants := make([]variant, 0, len(best)*(len(best[0].Rows)+4))
		for _, c := range best {
			for i := range c.Rows {
				v := c
				v.Rows = append(append([][]uint64(nil), c.Rows[:i]...), c.Rows[i+1:]...)
				v.ID = fmt.Sprintf("%s_drop%d", c.ID, i)
				variants = append(variants, variant{c, v})
			}
			if c.F > 0 {
				v := c
				v.F--
				v.ID = fmt.Sprintf("%s_f%d", c.ID, c.F)
				variants = append(variants, variant{c, v})
			}
			if c.M > 0 {
				v := c
				v.M--
				v.ID = fmt.Sprintf("%s_m%d", c.ID, c.M)
				variants = append(variants, variant{c, v})
			}
		}
		candidateCases := make([]aggCase, len(variants))
		for i, sv := range variants {
			candidateCases[i] = sv.candidate
		}
		lean, err := runLeanOracle(t, candidateCases)
		if err != nil {
			t.Fatalf("shrink: lean oracle failed: %v", err)
		}
		next := make([]aggCase, 0, len(best))
		any := false
		for _, c := range best {
			found := false
			for _, sv := range variants {
				if sv.parent.ID != c.ID {
					continue
				}
				lr := lean[sv.candidate.ID]
				leanRes := aggOutcome{OK: lr.OK, Mean: lr.Mean, Sel: lr.Sel, Err: lr.Err}
				if !sameOutcome(leanRes, c.goCompute()) {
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

// TestAggregation_LeanDifferentialFuzz differentially tests the pure Go
// aggregation core against the Lean oracle on the checked-in vectors
// (staleness + agreement) and seeded fuzzed cases (agreement, with a minimized
// repro on failure). Every case is written to the JSONL artifact.
func TestAggregation_LeanDifferentialFuzz(t *testing.T) {
	vectors := parseAggVectors(t)

	rng := rand.New(rand.NewSource(*aggDiffSeed))
	fuzz := make([]aggCase, 0, *aggDiffIterations)
	for i := 0; i < *aggDiffIterations; i++ {
		fuzz = append(fuzz, randomAggCase(rng, i))
	}

	all := make([]aggCase, 0, len(vectors)+len(fuzz))
	all = append(all, vectors...)
	all = append(all, fuzz...)

	vectorIDs := make(map[string]struct{}, len(vectors))
	for _, c := range vectors {
		vectorIDs[c.ID] = struct{}{}
	}
	fuzzIndex := make(map[string]int, len(fuzz))
	for i, c := range fuzz {
		fuzzIndex[c.ID] = i
	}

	artifact := newAggArtifact(t)
	t.Cleanup(artifact.write)

	lean, err := runLeanOracle(t, all)
	if err != nil {
		t.Fatalf("lean oracle: %v", err)
	}

	// 1. The checked-in corpus must agree with the oracle (catches a stale
	// proofs/aggregation_vectors.txt after a deliberate oracle change).
	for _, c := range vectors {
		r := lean[c.ID]
		want := aggOutcome{OK: c.WantOK, Mean: c.WantMean, Sel: c.WantSel, Err: c.WantErr}
		if !sameOutcome(aggOutcome{OK: r.OK, Mean: r.Mean, Sel: r.Sel, Err: r.Err}, want) {
			t.Errorf("CORPUS STALE/DIVERGED: case %s: lean ok=%v mean=%v sel=%v err=%q; checked-in ok=%v mean=%v sel=%v err=%q",
				c.ID, r.OK, r.Mean, r.Sel, r.Err, c.WantOK, c.WantMean, c.WantSel, c.WantErr)
		}
	}

	type mismatch struct {
		c         aggCase
		goRes     aggOutcome
		leanRes   aggOutcome
		iteration int
		domain    string
	}
	mismatches := make([]mismatch, 0, 5)
	for _, c := range all {
		goRes := c.goCompute()
		r := lean[c.ID]
		leanRes := aggOutcome{OK: r.OK, Mean: r.Mean, Sel: r.Sel, Err: r.Err}
		domain := "fuzz"
		iteration := fuzzIndex[c.ID]
		if _, isVector := vectorIDs[c.ID]; isVector {
			domain = "vector"
			iteration = -1
		}
		if sameOutcome(leanRes, goRes) {
			artifact.record(aggArtifactRow{
				Seed: *aggDiffSeed, Iteration: iteration, CaseID: c.ID, Domain: domain,
				InputSHA256: inputHashAgg(c),
				GoOK:        goRes.OK, GoMean: goRes.Mean, GoSel: goRes.Sel, GoErr: goRes.Err,
				LeanOK: leanRes.OK, LeanMean: leanRes.Mean, LeanSel: leanRes.Sel, LeanErr: leanRes.Err,
				Match: true,
			})
			continue
		}
		mismatches = append(mismatches, mismatch{c, goRes, leanRes, iteration, domain})
		if len(mismatches) >= 5 {
			t.Errorf("... 5 mismatches shown; further mismatches suppressed")
			break
		}
	}
	if len(mismatches) == 0 {
		t.Logf("aggregation lean differential: %d vectors + %d fuzz cases matched (seed %d, artifact %s)",
			len(vectors), len(fuzz), *aggDiffSeed, artifact.path)
		return
	}

	// Minimize all failures together (one Lean batch per shrink pass), then
	// verify each minimized repro still mismatches before reporting it.
	originals := make([]aggCase, len(mismatches))
	for i, m := range mismatches {
		originals[i] = m.c
	}
	minimized := shrinkAgg(t, originals)
	for i, m := range mismatches {
		min := minimized[i]
		goMin := min.goCompute()
		leanMin, err := runLeanOracle(t, []aggCase{min})
		if err != nil {
			t.Fatalf("shrink: lean oracle failed: %v", err)
		}
		leanMinOutcome := aggOutcome{OK: leanMin[min.ID].OK, Mean: leanMin[min.ID].Mean, Sel: leanMin[min.ID].Sel, Err: leanMin[min.ID].Err}
		if sameOutcome(leanMinOutcome, goMin) {
			// Canonical/minimized repro no longer reproduces; keep the original.
			min = m.c
			goMin = m.goRes
			leanMinOutcome = aggOutcome{OK: m.leanRes.OK, Mean: m.leanRes.Mean, Sel: m.leanRes.Sel, Err: m.leanRes.Err}
		}
		artifact.record(aggArtifactRow{
			Seed: *aggDiffSeed, Iteration: m.iteration, CaseID: m.c.ID, Domain: m.domain,
			InputSHA256: inputHashAgg(m.c),
			GoOK:        goMin.OK, GoMean: goMin.Mean, GoSel: goMin.Sel, GoErr: goMin.Err,
			LeanOK: leanMinOutcome.OK, LeanMean: leanMinOutcome.Mean, LeanSel: leanMinOutcome.Sel, LeanErr: leanMinOutcome.Err,
			Match: false, Error: "DIFFERENTIAL MISMATCH",
			Minimized: &min,
		})
		t.Errorf("DIFFERENTIAL MISMATCH seed=%d case=%s\n  input:  %s\n  go:     ok=%v mean=%v sel=%v err=%q\n  lean:   ok=%v mean=%v sel=%v err=%q\n  minimized: %s\n  go(min):     ok=%v mean=%v sel=%v err=%q\n  lean(min):   ok=%v mean=%v sel=%v err=%q",
			*aggDiffSeed, m.c.ID, renderAggInput([]aggCase{m.c}),
			goMin.OK, goMin.Mean, goMin.Sel, goMin.Err,
			leanMinOutcome.OK, leanMinOutcome.Mean, leanMinOutcome.Sel, leanMinOutcome.Err,
			renderAggInput([]aggCase{min}),
			goMin.OK, goMin.Mean, goMin.Sel, goMin.Err,
			leanMinOutcome.OK, leanMinOutcome.Mean, leanMinOutcome.Sel, leanMinOutcome.Err)
	}
	t.Logf("aggregation lean differential: %d vectors + %d fuzz cases checked (seed %d, %d mismatches, artifact %s)",
		len(vectors), len(fuzz), *aggDiffSeed, len(mismatches), artifact.path)
}

// TestAggregation_LeanDifferentialStrict covers the strict oracle-output parser
// without invoking Lean: reordered/truncated/duplicated/malformed RESULT lines,
// invalid bit patterns, duplicate/out-of-range selected indices, and invalid
// input cases must all fail closed.
func TestAggregation_LeanDifferentialStrict(t *testing.T) {
	okLine := func(id string, mean []uint64, sel []int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "RESULT %s OK %d", id, len(mean))
		for _, bit := range mean {
			fmt.Fprintf(&b, " %d", bit)
		}
		fmt.Fprintf(&b, " %d", len(sel))
		for _, v := range sel {
			fmt.Fprintf(&b, " %d", v)
		}
		return b.String()
	}
	base := []aggCase{{ID: "ok1", Mode: "mdkrum", N: 3, D: 1, F: 0, M: 0,
		Rows: [][]uint64{{math.Float64bits(1)}, {math.Float64bits(2)}, {math.Float64bits(3)}}}}
	under := []aggCase{{ID: "z4", Mode: "mdkrum", N: 3, D: 1, F: 1, M: 0,
		Rows: [][]uint64{{math.Float64bits(1)}, {math.Float64bits(2)}, {math.Float64bits(3)}}}}

	tests := []struct {
		name    string
		cases   []aggCase
		out     string
		wantErr bool
	}{
		{"valid OK", base, okLine("ok1", []uint64{math.Float64bits(1)}, []int{0}), false},
		{"valid fAdjusted", []aggCase{{ID: "z0", Mode: "committee", N: 5, D: 1, FracBits: math.Float64bits(0.5),
			Rows: [][]uint64{{1}, {2}, {3}, {4}, {5}}}}, "RESULT z0 ERR fAdjusted 1", false},
		{"valid precondition", under, "RESULT z4 ERR precondition", false},
		{"wrong order/case ID", base, "RESULT other OK 1 1 0", true},
		{"missing line", []aggCase{base[0], {ID: "ok2", Mode: "mean", N: 1, D: 1, Rows: [][]uint64{{1}}}},
			okLine("ok1", []uint64{math.Float64bits(1)}, []int{0}), true},
		{"extra line", base, okLine("ok1", []uint64{math.Float64bits(1)}, []int{0}) + "\n" + okLine("ok1", []uint64{math.Float64bits(1)}, []int{0}), true},
		{"malformed OK count", base, "RESULT ok1 OK 2 1 0", true},
		{"truncated mean bits", base, "RESULT ok1 OK 1 1 0 0", true},
		{"trailing token", base, okLine("ok1", []uint64{math.Float64bits(1.5)}, []int{0}) + " 100", true},
		{"bad mean bit", base, "RESULT ok1 OK 1 xyz 0", true},
		{"duplicate selected index", base, "RESULT ok1 OK 1 1 2 0 0", true},
		{"out-of-range selected index", base, "RESULT ok1 OK 1 1 2 0 5", true},
		{"OK dimension mismatch", base, "RESULT ok1 OK 2 1 1 0", true},
		{"ERR with detail", under, "RESULT z4 ERR precondition 3 1", true},
		{"unknown ERR tag", under, "RESULT z4 ERR bogus", true},
		{"duplicate input case ID", []aggCase{base[0], base[0]}, okLine("ok1", []uint64{math.Float64bits(1.5)}, []int{0}) + "\n" + okLine("ok1", []uint64{math.Float64bits(1.5)}, []int{0}), true},
		{"empty input case ID", []aggCase{{ID: "", Mode: "mean", N: 1, D: 1, Rows: [][]uint64{{1}}}},
			"RESULT  OK 1 1 0", true},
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

// TestAggregationDeriveByzantineF checks the pure tolerance derivation used by
// the committee wrapper, including the rejection (adjusted) case.
func TestAggregationDeriveByzantineF(t *testing.T) {
	tests := []struct {
		n       int
		frac    float64
		wantCfg int
		wantF   int
		wantAdj bool
	}{
		{10, 0.33, 3, 3, false},
		{6, 0.33, 1, 1, false},
		{5, 0.5, 2, 1, true},
		{4, 0.5, 2, 0, true},
		{2, 0.5, 1, 0, true},
		{10, 0, 0, 0, false},
		{3, 0.33, 0, 0, false},
	}
	for _, tc := range tests {
		got := DeriveByzantineF(tc.n, tc.frac)
		if got.ConfiguredF != tc.wantCfg || got.F != tc.wantF || got.Adjusted != tc.wantAdj {
			t.Errorf("DeriveByzantineF(%d, %v) = %+v, want cfg=%d f=%d adjusted=%v",
				tc.n, tc.frac, got, tc.wantCfg, tc.wantF, tc.wantAdj)
		}
	}
}

// TestAggregationPureCoreErrors checks the pure core's fail-closed inputs
// (empty and ragged) without invoking Lean.
func TestAggregationPureCoreErrors(t *testing.T) {
	if _, err := SimpleAggregateMean(nil); err == nil {
		t.Error("SimpleAggregateMean(empty) = nil error, want error")
	}
	if _, err := SimpleAggregateMean([][]float64{{1, 2}, {3}}); err == nil {
		t.Error("SimpleAggregateMean(ragged) = nil error, want error")
	}
	if _, _, _, err := MultiKrumAggregate([][]float64{{1, 2}, {3, 4}, {5, 6}}, 1, 0); err == nil {
		t.Error("MultiKrumAggregate(n=3 f=1) = nil error, want precondition")
	}
	// Valid mean matches the documented per-addend order.
	mean, err := SimpleAggregateMean([][]float64{{1, 2, 3}, {3, 2, 1}})
	if err != nil {
		t.Fatalf("SimpleAggregateMean: %v", err)
	}
	if len(mean) != 3 || mean[0] != 2 || mean[1] != 2 || mean[2] != 2 {
		t.Errorf("SimpleAggregateMean = %v, want [2 2 2]", mean)
	}
}

// TestAggregationArtifactJSON verifies the JSONL artifact writer and the
// exported/minimized shape without invoking Lean.
func TestAggregationArtifactJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "aggregation_diff.jsonl")
	artifact := &aggArtifact{t: t, path: path, rows: []aggArtifactRow{
		{Seed: 7, Iteration: 0, CaseID: "fuzz_0", Domain: "fuzz", InputSHA256: "abc",
			GoOK: true, LeanOK: true, Match: true},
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

// TestAggregationCorpusShape checks the checked-in corpus structure (unique
// IDs, consistent headers, every case carrying a RESULT) without invoking Lean.
func TestAggregationCorpusShape(t *testing.T) {
	cases := parseAggVectors(t)
	if len(cases) < 15 {
		t.Errorf("aggregation corpus has %d cases, want at least 15", len(cases))
	}
	for _, c := range cases {
		if c.Mode != "mean" && c.Mode != "mdkrum" && c.Mode != "committee" {
			t.Errorf("case %s: unknown mode %q", c.ID, c.Mode)
		}
		if len(c.Rows) == 0 {
			t.Errorf("case %s: no updates", c.ID)
		}
		if c.WantOK == false && c.WantErr == "" {
			t.Errorf("case %s: neither OK nor ERR expectation parsed", c.ID)
		}
		if c.WantOK {
			if len(c.WantMean) != len(c.Rows[0]) {
				t.Errorf("case %s: OK mean dim %d != first row %d", c.ID, len(c.WantMean), len(c.Rows[0]))
			}
			for _, idx := range c.WantSel {
				if idx < 0 || idx >= len(c.Rows) {
					t.Errorf("case %s: selected index %d out of range", c.ID, idx)
				}
			}
		}
	}
	// The ragged corpus case must be present and flagged as dimensionMismatch.
	found := false
	for _, c := range cases {
		if c.ID == "mdkrum_dimension_mismatch_n6_f1_d2" {
			found = true
			if c.WantErr != "dimensionMismatch" {
				t.Errorf("dimension-mismatch case: want ERR dimensionMismatch, got %q", c.WantErr)
			}
		}
	}
	if !found {
		t.Error("dimension-mismatch corpus case missing")
	}

	// Committee-mode regression: header m must be ignored in favour of the
	// RPC default. Non-adjusted (n=3, f=0), header m=4 vs default m=1. The
	// old oracle selected all three (mean 1/3); the fixed oracle selects [0]
	// (mean 0). Pin the expectation so the drift gate catches a revert to s.m.
	foundReg := false
	for _, c := range cases {
		if c.ID != "committee_frac000_n3_d1_m4_default_m" {
			continue
		}
		foundReg = true
		if c.Mode != "committee" || c.N != 3 || c.D != 1 || c.M != 4 || c.FracBits != 0 {
			t.Errorf("committee m regression header = n=%d d=%d m=%d frac=%d f=%d, want n=3 d=1 m=4 frac=0 f=0",
				c.N, c.D, c.M, c.FracBits, c.F)
		}
		if !c.WantOK || len(c.WantMean) != 1 || c.WantMean[0] != 0 ||
			len(c.WantSel) != 1 || c.WantSel[0] != 0 {
			t.Errorf("committee m regression: want OK mean 0 sel [0], got ok=%v mean=%v sel=%v",
				c.WantOK, c.WantMean, c.WantSel)
		}
	}
	if !foundReg {
		t.Error("committee m regression case missing")
	}
}

// Ensure the fuzz generator's domain is internally consistent: every row's
// declared dimension is D except deliberately ragged cases, and N matches the
// row count. (Cheap invariant check used by the differential test.)
func TestAggFuzzGenerationShape(t *testing.T) {
	rng := rand.New(rand.NewSource(99))
	for i := 0; i < 200; i++ {
		c := randomAggCase(rng, i)
		if len(c.Rows) != c.N {
			t.Errorf("case %s: N=%d rows=%d", c.ID, c.N, len(c.Rows))
		}
		for _, row := range c.Rows {
			if len(row) != c.D && len(row) != c.D+1 && len(row) != c.D-1 {
				t.Errorf("case %s: row dim %d outside D=%d +- 1", c.ID, len(row), c.D)
			}
		}
		if c.M == 0 && c.Mode == "mdkrum" {
			// default m is valid by construction
		}
	}
}
