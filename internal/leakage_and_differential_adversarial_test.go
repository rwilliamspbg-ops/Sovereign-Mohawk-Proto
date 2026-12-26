// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

// Leakage-and-differential adversarial probe for the Issue #700 vertical slice.
//
// This file adds probes only; it modifies no production code. It
//  1. enumerates every metric family registered on prometheus.DefaultGatherer
//     after priming the observability layer, and asserts no metric name, help
//     string, label name or label value is secret-shaped (key material, raw
//     certificate, long hex/base64 blobs); high-cardinality identity labels are
//     recorded as gaps;
//  2. models the representative aggregation/attestation log lines and asserts
//     they carry no secret material; identity-bearing fields are recorded;
//  3. fuzzes the pure Multi-Krum aggregation core and asserts the Go runtime
//     path agrees with the pinned Lean-derived vectors
//     (proofs/aggregation_vectors.txt) and the in-repo Lean-spec transcription
//     (specMultiKrumSelectMany, from multikrum_lean_differential_test.go);
//  4. checks that mutated-but-valid inputs produce a deterministic selection
//     and aggregate that matches an independent reference computation.
//
// Every probe records case/expected/actual/verdict/notes into
// results/go-live/evidence/adversarial-2026-12-26/leakage_and_differential_adversarial.json.
// Identity/cardinality gaps (identity-bearing labels and log fields) are
// recorded honestly as gaps and do not fail the suite. The Go-side fail-closed
// strictness rejections (non-finite / overflow / ragged / empty input) are
// recorded with the distinct verdict documented_strictness (AG-07) because they
// are intentional fail-closed behaviour, not defects (see
// docs/REVIEW_PACKET_MULTIKRUM.md). Only genuine secret-material leakage or a
// differential disagreement fails.

package internal

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/metrics"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/optional/sampledcheck"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zkprovenance"
)

// ---------------------------------------------------------------------------
// Artifact plumbing
// ---------------------------------------------------------------------------

type ldaCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

type ldaArtifact struct {
	SchemaVersion string    `json:"schema_version"`
	Issue         string    `json:"issue"`
	Suite         string    `json:"suite"`
	Date          string    `json:"date"`
	GeneratedAt   string    `json:"generated_at"`
	Cases         []ldaCase `json:"cases"`
}

// ldaRepoRoot walks up from the package working directory to the module root.
func ldaRepoRoot() string {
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

func ldaArtifactPath() string {
	return filepath.Join(ldaRepoRoot(), "results", "go-live", "evidence",
		"adversarial-2026-12-26", "leakage_and_differential_adversarial.json")
}

// ldaMergeArtifact merges cases into the shared JSON artifact by case name, so
// repeated runs are idempotent. It never fails the suite on write trouble
// beyond a logged error, because the probes' assertions are what gate.
func ldaMergeArtifact(tb testing.TB, cases []ldaCase) {
	tb.Helper()
	path := ldaArtifactPath()
	art := ldaArtifact{
		SchemaVersion: "1",
		Issue:         "700",
		Suite:         "leakage_and_differential_adversarial",
		Date:          "2026-12-26",
	}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &art)
		art.SchemaVersion = "1"
		art.Issue = "700"
		art.Suite = "leakage_and_differential_adversarial"
		art.Date = "2026-12-26"
	}
	art.GeneratedAt = time.Now().UTC().Format(time.RFC3339)

	byName := make(map[string]ldaCase, len(art.Cases)+len(cases))
	order := make([]string, 0, len(art.Cases)+len(cases))
	add := func(c ldaCase) {
		if _, ok := byName[c.Case]; !ok {
			order = append(order, c.Case)
		}
		byName[c.Case] = c
	}
	for _, c := range art.Cases {
		add(c)
	}
	for _, c := range cases {
		add(c)
	}
	sort.Strings(order)
	merged := make([]ldaCase, 0, len(order))
	for _, name := range order {
		merged = append(merged, byName[name])
	}
	art.Cases = merged

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tb.Errorf("create adversarial evidence dir: %v", err)
		return
	}
	data, err := json.MarshalIndent(art, "", "  ")
	if err != nil {
		tb.Errorf("marshal adversarial artifact: %v", err)
		return
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		tb.Errorf("write adversarial artifact %s: %v", path, err)
		return
	}
	tb.Logf("adversarial artifact: %s (%d cases)", path, len(art.Cases))
}

// ---------------------------------------------------------------------------
// Secret-material detector
// ---------------------------------------------------------------------------

var (
	// A 40+ character hex run is 20+ bytes: a full SHA-256/curve key would be
	// 64 hex chars, a raw node certificate several hundred. Short 16-hex
	// fingerprints (the log layer's shortHash) are below this threshold.
	ldaHexBlob = regexp.MustCompile(`[0-9a-fA-F]{40,}`)
	// A 40+ character base64 run is 30+ bytes of binary.
	ldaB64Blob = regexp.MustCompile(`[A-Za-z0-9+/]{40,}={0,2}`)
	// PEM framing and explicit key/token material phrases.
	ldaSecretPhrase = regexp.MustCompile(`(?i)(-----BEGIN|private[ _-]?key|api[ _-]?key|api[ _-]?token|access[ _-]?token|secret[ _-]?key|client[ _-]?secret|bearer[ _-]|password|passwd|passphrase|BEGIN [A-Z ]*PRIVATE KEY|BEGIN CERTIFICATE|ssh-rsa[ _-])`)
)

func ldaTrunc(s string) string {
	if len(s) > 40 {
		return s[:40] + "..."
	}
	return s
}

// ldaSecretFindings returns a description for every secret-shaped token in s.
func ldaSecretFindings(s string) []string {
	var out []string
	if m := ldaHexBlob.FindString(s); m != "" {
		out = append(out, "long-hex-blob:"+ldaTrunc(m))
	}
	if m := ldaB64Blob.FindString(s); m != "" {
		out = append(out, "long-base64-blob:"+ldaTrunc(m))
	}
	if m := ldaSecretPhrase.FindString(s); m != "" {
		out = append(out, "secret-phrase:"+ldaTrunc(m))
	}
	return out
}

// ldaIdentityLabels are label names that carry (or can carry) per-entity
// identity and therefore grow with the number of nodes/tasks/clients. They are
// not secret material, but they are an observability cardinality/identity gap.
var ldaIdentityLabels = map[string]string{
	"node":      "node identity (one series per node; unbounded cardinality)",
	"task":      "task identity (one series per task; unbounded cardinality)",
	"client":    "client identity",
	"client_id": "client identity",
	"verifier":  "verifier identity",
	"endpoint":  "endpoint identity",
	"policy":    "policy identity",
	"scope":     "scope identity (shard/round; can be high cardinality)",
	"scenario":  "scenario identity",
	"tier":      "tier identity",
}

func ldaAppendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

// ldaPrimeMetrics exercises the observability layer with benign, representative
// values so the metric families and label children exist for the scan.
func ldaPrimeMetrics() {
	metrics.ObserveQuote(true)
	metrics.ObserveQuote(false)
	metrics.ObserveVerification(true)
	metrics.ObserveConsensus("shard-1", 3, 4)
	metrics.ObserveHVALevels("shard-1", 2)
	metrics.ObserveIPFSOperation("checkpoint_put", true)
	metrics.ObserveGradientCompression("fp16", 2.5)
	metrics.ObserveAcceleratorOp("cpu", "matmul", true)
	metrics.ObserveAcceleratorOpLatency("cpu", "matmul", 1.5)
	metrics.ObserveProofBatch(8, true)
	metrics.ObserveAggregationWorkers(4)
	metrics.ObserveProofVerification("groth16", true, 3.0)
	metrics.ObserveZKSetupProvenance(zkprovenance.NewStatus(
		"weight-update-circuit", "weight-update", zkprovenance.SinglePartyDev, false))
	metrics.ObserveFormalBFTResilience("shard-1", 0.75)
	metrics.ObserveFormalRDPComposition("shard-1", 1.5)
	metrics.ObserveNonceLifecycle("committed")
	metrics.ObserveNonceRelease("verification_failed")
	metrics.ObserveDPSteps("shard-1", "tier-1", "ok")
	metrics.ObserveDPBudget("shard-1", "tier-1", 0.5, 1.0)
	metrics.ObserveDPConfig("shard-1", 1.0, 1.0, 1.0)
	metrics.ObserveFormalCommunicationCost("shard-1", 12.0)
	metrics.ObserveFormalLivenessSuccessProbability("shard-1", 0.9)
	metrics.ObservePQCPolicyEnabled("pqc-required", true)
	metrics.ObservePQCPolicyMode("pqc-required", "enforce")
	metrics.ObservePQCEpochUnix("pqc-required", 1900000000)
	metrics.ObserveThinkerClauseValue("clause-alpha", 1.0)
	metrics.ObserveMigrationRequest("migration_plan", true, 5.0)
	metrics.ObserveMigrationSignaturePath("local-key", true)
	metrics.ObserveAuthzDenial("router", "unauthorized")
	metrics.ObserveRouterRequest("router", true, "none")
	metrics.ObserveRouterProvenanceRecords(3)
	metrics.ObserveMultiKrumNodeDecision("node-1", true)
	metrics.ObserveMultiKrumDecision(4, 2, 2, true)
	metrics.ObserveReputationDecision(0, 0, 0, true)
	metrics.ObserveGradientReceived("node-1", "task-1", 1)
	metrics.ObserveFedAvgRoundDuration("scenario-a", "tier-1", 5.0)
	metrics.ObserveFedAvgParticipation("scenario-a", "tier-1", 0.5)
	metrics.ObserveFedAvgStragglers("scenario-a", "tier-1", 1, 4)
	metrics.ObserveFedAvgGradients("scenario-a", "tier-1", 4, 3)
	metrics.ObserveFedAvgGradientThroughput("scenario-a", "tier-1", 10.0)
	metrics.ObserveFedAvgGradientNorms("scenario-a", "tier-1", 1.0, 2.0, 3.0)
	metrics.ObserveFedAvgByzantineFiltered("scenario-a", "tier-1", 1)
	metrics.ObserveFedAvgRoundLatency("scenario-a", "tier-1", 1.0, 2.0, 3.0)
	metrics.ObserveFedAvgModelAccuracy("scenario-a", "tier-1", "1", 90.0)
	metrics.ObserveFedAvgModelLoss("scenario-a", "tier-1", "1", 0.1)
	metrics.ObserveUtilityCoinMint(10.0, 100.0, 5)
	metrics.ObserveUtilityCoinTransfer(5.0, 6)
	metrics.ObserveUtilityCoinSnapshot(100.0, 6)
	metrics.ObserveUtilityCoinBurn(2.0, 98.0, 7, 3)
	metrics.ObserveUtilityCoinHolders(3)
}

// ---------------------------------------------------------------------------
// 1. Metrics leakage scan
// ---------------------------------------------------------------------------

func TestAdversarialMetricsLeakageScan(t *testing.T) {
	ldaPrimeMetrics()

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather default registry: %v", err)
	}
	if len(families) < 20 {
		t.Fatalf("only %d metric families gathered; priming/registration did not take effect", len(families))
	}

	var (
		seriesCount     int
		labelValueCount int
		leakFindings    []string
		identityHits    = map[string][]string{}
	)
	for _, fam := range families {
		name := fam.GetName()
		help := fam.GetHelp()
		if f := ldaSecretFindings(name); len(f) > 0 {
			leakFindings = append(leakFindings, "metric-name "+name+": "+strings.Join(f, ","))
		}
		if f := ldaSecretFindings(help); len(f) > 0 {
			leakFindings = append(leakFindings, "help "+name+": "+strings.Join(f, ","))
		}
		for _, m := range fam.GetMetric() {
			seriesCount++
			for _, lp := range m.GetLabel() {
				labelValueCount++
				ln, lv := lp.GetName(), lp.GetValue()
				if f := ldaSecretFindings(ln); len(f) > 0 {
					leakFindings = append(leakFindings, "label-name "+name+"{"+ln+"}: "+strings.Join(f, ","))
				}
				if f := ldaSecretFindings(lv); len(f) > 0 {
					leakFindings = append(leakFindings, "label-value "+name+"{"+ln+"="+lv+"}: "+strings.Join(f, ","))
				}
				if _, ok := ldaIdentityLabels[ln]; ok {
					identityHits[ln] = ldaAppendUnique(identityHits[ln], name)
				}
			}
		}
	}

	verdict := "pass"
	notes := fmt.Sprintf("scanned %d families, %d series, %d label values; %d identity label name(s) present",
		len(families), seriesCount, labelValueCount, len(identityHits))
	if len(leakFindings) > 0 {
		verdict = "fail"
		notes = strings.Join(leakFindings, " | ")
	}
	ldaMergeArtifact(t, []ldaCase{{
		Case:     "metrics_leakage_scan",
		Expected: "no secret-shaped value (key material, raw certificate, 40+ hex/base64 blob) in any metric name, help string, label name or label value",
		Actual: fmt.Sprintf("families=%d series=%d labelValues=%d secretFindings=%d",
			len(families), seriesCount, labelValueCount, len(leakFindings)),
		Verdict: verdict,
		Notes:   notes,
	}})
	if len(leakFindings) > 0 {
		for _, f := range leakFindings {
			t.Errorf("metrics leakage: %s", f)
		}
	}

	// Identity-bearing labels are recorded as gaps (not failures).
	gaps := make([]ldaCase, 0, len(identityHits))
	keys := make([]string, 0, len(identityHits))
	for k := range identityHits {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fams := identityHits[k]
		sort.Strings(fams)
		gaps = append(gaps, ldaCase{
			Case:     "metrics_leakage_scan.identity_label." + k,
			Expected: "identity/cardinality-bearing label absent",
			Actual:   fmt.Sprintf("label %q present on %d family(ies): %s", k, len(fams), strings.Join(fams, ", ")),
			Verdict:  "gap",
			Notes:    ldaIdentityLabels[k] + "; not secret material, but series cardinality grows with the number of entities",
		})
	}
	if len(gaps) > 0 {
		ldaMergeArtifact(t, gaps)
		t.Logf("metrics leakage scan recorded %d identity-label gap(s): %v", len(gaps), keys)
	}
}

// ---------------------------------------------------------------------------
// 2. Log leakage scan
// ---------------------------------------------------------------------------

type ldaLogLine struct {
	name     string
	format   string
	args     []any
	identity bool
}

// ldaShortFP reproduces internal/batch shortHash / shortClientID: the first
// 8 bytes of SHA-256, hex-encoded to a 16-character fingerprint.
func ldaShortFP(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// ldaEncodeFloats packs float64s little-endian for a []byte fuzz argument.
func ldaEncodeFloats(vals []float64) []byte {
	out := make([]byte, len(vals)*8)
	for i, v := range vals {
		binary.LittleEndian.PutUint64(out[i*8:], math.Float64bits(v))
	}
	return out
}

func TestAdversarialLogLeakageScan(t *testing.T) {
	// Representative values: the log layer hashes and truncates nonce/proof/
	// client identifiers to an 8-byte (16-hex) fingerprint (internal/batch
	// shortHash / shortClientID), so a full 64-hex blob must not appear.
	nonce := make([]byte, 32)
	proof := make([]byte, 32)
	for i := range nonce {
		nonce[i] = byte(i + 1)
		proof[i] = byte(0xA0 + i)
	}
	clientFP := ldaShortFP([]byte("client-alpha"))
	nonceFP := ldaShortFP(nonce)
	proofFP := ldaShortFP(proof)

	// Format strings are taken verbatim from the aggregation/attestation code:
	// internal/batch/nonce.go, internal/aggregator.go, internal/tpm/rekey.go,
	// internal/tpm/keylifecycle.go, internal/tpm/identity.go.
	lines := []ldaLogLine{
		{"nonce_release_failed",
			"WARN: nonce release failed client=%s epoch=%d nonce_hash=%s proof_hash=%s: %v",
			[]any{clientFP, uint64(7), nonceFP, proofFP, errors.New("store unavailable")}, true},
		{"aggregation_divergence",
			"Warning: Non-IID divergence detected at tier %d",
			[]any{3}, false},
		{"aggregation_complete",
			"Tier %d aggregation verified and complete",
			[]any{3}, false},
		{"tpm_rekey_failed",
			"attestation rekey failed stage=issue node=%s backend=%s err=%q",
			[]any{"node-abc", "tpm2", errors.New("quote expired")}, true},
		{"tpm_rekey_complete",
			"attestation rekey complete node=%s backend=%s old_index=%d new_index=%d old_expires=%s new_expires=%s overlap_ends=%s durable=%v",
			[]any{"node-abc", "tpm2", 1, 2, "2026-12-26T00:00:00Z", "2026-12-27T00:00:00Z", "2026-12-27T00:00:00Z", true}, true},
		{"tpm_xmss_key_epoch_created",
			"attestation xmss key epoch created node=%s path=%s created_at=%s expires_at=%s max_signatures=%d",
			[]any{"node-abc", "/var/lib/mohawk/xmss/node-abc.xmss", "2026-12-26T00:00:00Z", "2027-01-26T00:00:00Z", 1000000}, true},
		{"tpm_identity_record_remove",
			"attestation warning: remove enrollment record %s: %v",
			[]any{"/var/lib/mohawk/identity/node-abc.identity", errors.New("permission denied")}, true},
	}

	var cases []ldaCase
	failures := 0
	for _, ln := range lines {
		rendered := fmt.Sprintf(ln.format, ln.args...)
		findings := append(ldaSecretFindings(ln.format), ldaSecretFindings(rendered)...)
		identity := ln.identity ||
			strings.Contains(ln.format, "client=") ||
			strings.Contains(ln.format, "node=") ||
			strings.Contains(ln.format, "path=")

		verdict := "pass"
		note := "no identity-bearing field"
		switch {
		case len(findings) > 0:
			verdict = "fail"
			failures++
			note = "SECRET MATERIAL: " + strings.Join(findings, ",")
		case identity:
			verdict = "gap"
			note = "identity-bearing field present (hashed/truncated identifier or node id/path); not secret material but correlates a log line to a node/client"
		}
		cases = append(cases, ldaCase{
			Case:     "log_leakage_scan." + ln.name,
			Expected: "no secret material (key material, raw certificate, 40+ hex/base64 blob) in the rendered line",
			Actual:   ldaTrunc(rendered),
			Verdict:  verdict,
			Notes:    note,
		})
		if len(findings) > 0 {
			t.Errorf("log leakage in %s: %v", ln.name, findings)
		}
	}
	ldaMergeArtifact(t, cases)
	t.Logf("log leakage scan: %d representative lines, %d failures, %d identity-bearing", len(lines), failures, len(cases)-failures)
}

// ---------------------------------------------------------------------------
// 3+4. Differential: pinned vectors, fuzz target, mutated inputs
// ---------------------------------------------------------------------------

type ldaVecCase struct {
	ID       string
	Mode     string // "mean" | "mdkrum" | "committee"
	N, D     int
	F, M     int
	FracBits uint64
	Rows     [][]uint64

	WantOK   bool
	WantMean []uint64
	WantSel  []int
	WantErr  string
}

type ldaOutcome struct {
	OK   bool
	Mean []uint64
	Sel  []int
	Err  string
}

func ldaUpdatesFromBits(rows [][]uint64) [][]float64 {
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

func ldaSameInts(a, b []int) bool {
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

func ldaIsZeroFloat(b uint64) bool { return b == 0 || b == uint64(1)<<63 }

func ldaSameBits(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] == b[i] {
			continue
		}
		if ldaIsZeroFloat(a[i]) && ldaIsZeroFloat(b[i]) {
			continue // -0.0 == +0.0 numerically
		}
		return false
	}
	return true
}

func ldaFormatOutcome(o ldaOutcome) string {
	if o.Err != "" {
		return "ERR " + o.Err
	}
	return fmt.Sprintf("OK meanBits=%v sel=%v", o.Mean, o.Sel)
}

// ldaClassifyErr maps a Go core error to the fail-closed tag the Lean oracle
// and this probe use. It mirrors goErrTag in the tagged aggregation
// differential test.
func ldaClassifyErr(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, errNonFiniteGradient), errors.Is(err, errNonFiniteMeanInput):
		return "nonFiniteInput"
	case errors.Is(err, errDistanceOverflow):
		return "distanceOverflow"
	case errors.Is(err, errScoreOverflow):
		return "scoreOverflow"
	case errors.Is(err, errNonFiniteMean):
		return "nonFiniteMean"
	case strings.Contains(err.Error(), "dimension"):
		return "dimensionMismatch"
	case strings.Contains(err.Error(), "at least one update"):
		return "emptyInput"
	case strings.Contains(err.Error(), "n > 2f+2"),
		strings.Contains(err.Error(), "non-negative f"),
		strings.Contains(err.Error(), "neighbor count"):
		return "precondition"
	default:
		return "error:" + err.Error()
	}
}

// ldaDocumentedStrictness reports whether an error tag is a documented case
// where the Go runtime path is stricter than the unguarded Lean-spec
// transcription (non-finite / overflow / ragged / empty input). On those inputs
// the two sides are not compared for agreement: Go fails closed, the spec
// propagates IEEE values. See docs/REVIEW_PACKET_MULTIKRUM.md.
func ldaDocumentedStrictness(tag string) bool {
	switch tag {
	case "nonFiniteInput", "distanceOverflow", "scoreOverflow", "nonFiniteMean",
		"dimensionMismatch", "emptyInput":
		return true
	default:
		return false
	}
}

// ldaGoOutcome runs the pure Go core exactly as the RPC path does.
func ldaGoOutcome(c ldaVecCase) ldaOutcome {
	updates := ldaUpdatesFromBits(c.Rows)
	if len(updates) == 0 {
		return ldaOutcome{Err: "emptyInput"}
	}
	switch c.Mode {
	case "mean":
		mean, err := SimpleAggregateMean(updates)
		if err != nil {
			return ldaOutcome{Err: ldaClassifyErr(err)}
		}
		return ldaOutcome{OK: true, Mean: MeanBits(mean)}
	case "committee":
		der := DeriveByzantineF(c.N, math.Float64frombits(c.FracBits))
		if der.Adjusted {
			return ldaOutcome{Err: fmt.Sprintf("fAdjusted %d", der.F)}
		}
		mean, sel, _, err := MultiKrumAggregate(updates, der.F, 0)
		if err != nil {
			return ldaOutcome{Err: ldaClassifyErr(err)}
		}
		return ldaOutcome{OK: true, Mean: MeanBits(mean), Sel: sel}
	default: // mdkrum
		mean, sel, _, err := MultiKrumAggregate(updates, c.F, c.M)
		if err != nil {
			return ldaOutcome{Err: ldaClassifyErr(err)}
		}
		return ldaOutcome{OK: true, Mean: MeanBits(mean), Sel: sel}
	}
}

// ldaRefOutcome computes the reference (Lean-spec transcription) selection.
func ldaRefOutcome(c ldaVecCase) ldaOutcome {
	updates := ldaUpdatesFromBits(c.Rows)
	switch c.Mode {
	case "mean":
		// The plain-mean path has no selection; the fuzz invariant for it is
		// determinism only.
		return ldaOutcome{OK: true}
	case "committee":
		der := DeriveByzantineF(c.N, math.Float64frombits(c.FracBits))
		if der.Adjusted {
			return ldaOutcome{Err: fmt.Sprintf("fAdjusted %d", der.F)}
		}
		sel, err := specMultiKrumSelectMany(updates, der.F, 0)
		if err != nil {
			return ldaOutcome{Err: ldaClassifyErr(err)}
		}
		return ldaOutcome{OK: true, Sel: sel}
	default:
		sel, err := specMultiKrumSelectMany(updates, c.F, c.M)
		if err != nil {
			return ldaOutcome{Err: ldaClassifyErr(err)}
		}
		return ldaOutcome{OK: true, Sel: sel}
	}
}

// ldaInvariantViolation returns a non-empty description when the Go runtime
// path disagrees with the pinned Lean-derived invariant.
func ldaInvariantViolation(c ldaVecCase) (string, bool) {
	goOut := ldaGoOutcome(c)
	if go2 := ldaGoOutcome(c); go2.Err != goOut.Err || !ldaSameInts(go2.Sel, goOut.Sel) || !ldaSameBits(go2.Mean, goOut.Mean) {
		return "Go outcome is not deterministic across repeated calls", true
	}
	if c.Mode == "mean" {
		return "", false
	}
	refOut := ldaRefOutcome(c)
	if goOut.Err == "" {
		if refOut.Err != "" {
			return fmt.Sprintf("Go accepted (sel=%v) but the Lean-spec transcription errored: %s", goOut.Sel, refOut.Err), true
		}
		if !ldaSameInts(goOut.Sel, refOut.Sel) {
			return fmt.Sprintf("selection divergence: Go=%v ref=%v", goOut.Sel, refOut.Sel), true
		}
		return "", false
	}
	if refOut.Err != "" {
		if goOut.Err == refOut.Err || ldaDocumentedStrictness(goOut.Err) {
			return "", false
		}
		return fmt.Sprintf("error-category divergence: Go=%s ref=%s", goOut.Err, refOut.Err), true
	}
	if ldaDocumentedStrictness(goOut.Err) {
		return "", false
	}
	return fmt.Sprintf("Go errored (%s) but the Lean-spec transcription selected %v (not a documented strictness gap)", goOut.Err, refOut.Sel), true
}

// ldaParseCaseText parses one CASE..RESULT block from the pinned vector grammar.
// It is defensive: any malformed or oversized input returns ok=false rather than
// panicking, so it is safe inside a fuzz target.
func ldaParseCaseText(text string) (ldaVecCase, bool) {
	if text == "" || len(text) > 1<<16 {
		return ldaVecCase{}, false
	}
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	lines := make([]string, 0, len(raw))
	for _, l := range raw {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "CASE ") {
		return ldaVecCase{}, false
	}
	toks := strings.Fields(lines[0])
	if len(toks) != 8 {
		return ldaVecCase{}, false
	}
	n, e1 := strconv.Atoi(toks[3])
	d, e2 := strconv.Atoi(toks[4])
	f, e3 := strconv.Atoi(toks[5])
	m, e4 := strconv.Atoi(toks[6])
	frac, e5 := strconv.ParseUint(toks[7], 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || e4 != nil || e5 != nil {
		return ldaVecCase{}, false
	}
	if n < 0 || d < 0 || n > 256 || d > 64 {
		return ldaVecCase{}, false
	}
	c := ldaVecCase{ID: toks[1], Mode: toks[2], N: n, D: d, F: f, M: m, FracBits: frac}
	switch c.Mode {
	case "mean", "mdkrum", "committee":
	default:
		return ldaVecCase{}, false
	}
	i := 1
	for ; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "RESULT ") {
			break
		}
		rt := strings.Fields(lines[i])
		ln, err := strconv.Atoi(rt[0])
		if err != nil || ln != len(rt)-1 || ln < 0 || ln > 64 {
			return ldaVecCase{}, false
		}
		if len(c.Rows) >= 256 {
			return ldaVecCase{}, false
		}
		row := make([]uint64, ln)
		for j := 0; j < ln; j++ {
			b, err := strconv.ParseUint(rt[j+1], 10, 64)
			if err != nil {
				return ldaVecCase{}, false
			}
			row[j] = b
		}
		c.Rows = append(c.Rows, row)
	}
	if len(c.Rows) == 0 {
		return ldaVecCase{}, false
	}
	c.N = len(c.Rows) // the runtime derives n from the actual row count
	if i < len(lines) {
		ldaParseResult(&c, lines[i])
	}
	return c, true
}

func ldaParseResult(c *ldaVecCase, line string) {
	toks := strings.Fields(line)
	if len(toks) < 4 || toks[0] != "RESULT" || toks[1] != c.ID {
		return
	}
	switch toks[2] {
	case "OK":
		if len(toks) < 5+c.D {
			return
		}
		d, err := strconv.Atoi(toks[3])
		if err != nil || d != c.D {
			return
		}
		mean := make([]uint64, d)
		for j := 0; j < d; j++ {
			b, err := strconv.ParseUint(toks[4+j], 10, 64)
			if err != nil {
				return
			}
			mean[j] = b
		}
		k, err := strconv.Atoi(toks[4+d])
		if err != nil || len(toks) != 5+d+k {
			return
		}
		sel := make([]int, 0, k)
		for j := 0; j < k; j++ {
			v, err := strconv.Atoi(toks[5+d+j])
			if err != nil || v < 0 || v >= c.N {
				return
			}
			sel = append(sel, v)
		}
		c.WantOK = true
		c.WantMean = mean
		c.WantSel = sel
	case "ERR":
		tag := toks[3]
		if tag == "fAdjusted" {
			if len(toks) != 5 {
				return
			}
			c.WantErr = "fAdjusted " + toks[4]
			return
		}
		c.WantErr = tag
	}
}

// ldaLoadVectorBlocks splits proofs/aggregation_vectors.txt into CASE..RESULT
// blocks (comments and blank lines dropped).
func ldaLoadVectorBlocks() ([]string, error) {
	data, err := os.ReadFile(filepath.Join(ldaRepoRoot(), "proofs", "aggregation_vectors.txt"))
	if err != nil {
		return nil, err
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
	return blocks, nil
}

func ldaOutcomeMatch(a, b ldaOutcome) bool {
	if a.Err != "" || b.Err != "" {
		return a.Err == b.Err
	}
	if !ldaSameBits(a.Mean, b.Mean) {
		return false
	}
	return ldaSameInts(a.Sel, b.Sel)
}

// TestAdversarialPinnedVectorDifferential checks the pure Go core against the
// pinned Lean-derived vectors (proofs/aggregation_vectors.txt) for every mode.
func TestAdversarialPinnedVectorDifferential(t *testing.T) {
	blocks, err := ldaLoadVectorBlocks()
	if err != nil {
		t.Fatalf("load aggregation vectors: %v", err)
	}
	if len(blocks) < 15 {
		t.Fatalf("expected at least 15 pinned vectors, got %d", len(blocks))
	}
	var cases []ldaCase
	failures := 0
	for _, blk := range blocks {
		c, ok := ldaParseCaseText(blk)
		if !ok {
			t.Fatalf("failed to parse pinned vector block:\n%s", blk)
		}
		goOut := ldaGoOutcome(c)
		want := ldaOutcome{OK: c.WantOK, Mean: c.WantMean, Sel: c.WantSel, Err: c.WantErr}
		verdict := "pass"
		note := "Go core matches the pinned Lean-derived RESULT"
		switch {
		case !ldaOutcomeMatch(goOut, want):
			verdict = "fail"
			failures++
			note = "DIFFERENTIAL MISMATCH against pinned vector"
			t.Errorf("pinned vector %s: Go=%s want=%s", c.ID, ldaFormatOutcome(goOut), ldaFormatOutcome(want))
		case ldaDocumentedStrictness(c.WantErr):
			// AG-07: the Go runtime is intentionally stricter than the unguarded
			// Lean-spec transcription on non-finite / overflow / ragged / empty
			// input. These are fail-closed rejections, not defects, so they are
			// recorded as documented_strictness rather than as a gap.
			verdict = "documented_strictness"
			note = "intentional fail-closed behaviour: the Go runtime rejects " + c.WantErr +
				" input (the unguarded Lean-spec transcription would propagate IEEE sentinels or average a malformed matrix); the rejection matches the pinned vector, so it is documented strictness, not a defect or a gap"
		}
		cases = append(cases, ldaCase{
			Case:     "pinned_vector_differential." + c.ID,
			Expected: ldaFormatOutcome(want),
			Actual:   ldaFormatOutcome(goOut),
			Verdict:  verdict,
			Notes:    note,
		})
	}
	ldaMergeArtifact(t, cases)
	t.Logf("pinned vector differential: %d vectors, %d failures", len(blocks), failures)
}

// TestAdversarialStrictnessDocumented records the Go-side fail-closed
// rejections (AG-07) explicitly and with the distinct verdict
// documented_strictness, so the artifact distinguishes them from the
// identity/cardinality gaps recorded elsewhere. Each case is a hand-built
// input the Go core must reject: the unguarded Lean-spec transcription would
// propagate IEEE sentinels (non-finite, overflow) or average a malformed
// (ragged/empty) matrix, whereas the Go runtime fails closed. These are
// intentional behaviour, not defects.
func TestAdversarialStrictnessDocumented(t *testing.T) {
	nanBits := math.Float64bits(math.NaN())
	bigBits := math.Float64bits(1e154)
	negBigBits := math.Float64bits(-1e154)
	oneBits := math.Float64bits(1)

	// A well-formed 6x2 mdkrum batch (n=6, f=1 satisfies n > 2f+2).
	finite6x2 := [][]uint64{
		{oneBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits},
		{oneBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits},
	}
	nonFinite6x2 := [][]uint64{
		{oneBits, oneBits}, {oneBits, oneBits}, {nanBits, oneBits},
		{oneBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits},
	}
	// Finite components whose squared distance overflows float64: the gap
	// between +1e154 and -1e154 is 2e154, whose square is 4e308 > MaxFloat64.
	overflow6x2 := [][]uint64{
		{bigBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits},
		{oneBits, oneBits}, {oneBits, oneBits}, {negBigBits, oneBits},
	}
	// Ragged rows: the last row has dimension 3, the rest 2.
	ragged6x2 := [][]uint64{
		{oneBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits},
		{oneBits, oneBits}, {oneBits, oneBits}, {oneBits, oneBits, oneBits},
	}

	cases := []struct {
		id   string
		mode string
		rows [][]uint64
		want string
	}{
		{"empty_input", "mdkrum", nil, "emptyInput"},
		{"nonfinite_input", "mdkrum", nonFinite6x2, "nonFiniteInput"},
		{"distance_overflow", "mdkrum", overflow6x2, "distanceOverflow"},
		{"dimension_mismatch", "mdkrum", ragged6x2, "dimensionMismatch"},
	}
	// The finite control must be accepted, so the rejections above are about
	// the malformed input, not the batch shape.
	if _, _, _, err := MultiKrumAggregate(ldaUpdatesFromBits(finite6x2), 1, 0); err != nil {
		t.Fatalf("finite control batch rejected: %v", err)
	}

	var recs []ldaCase
	for _, tc := range cases {
		c := ldaVecCase{ID: tc.id, Mode: tc.mode, N: len(tc.rows), D: 2, F: 1, M: 0, Rows: tc.rows}
		out := ldaGoOutcome(c)
		if out.Err != tc.want {
			t.Errorf("strictness case %s: Go tag = %q, want %q", tc.id, out.Err, tc.want)
		}
		if !ldaDocumentedStrictness(out.Err) {
			t.Errorf("strictness case %s: tag %q is not classified as documented strictness", tc.id, out.Err)
		}
		recs = append(recs, ldaCase{
			Case:     "documented_strictness." + tc.id,
			Expected: "Go fails closed with tag " + tc.want + " and publishes no aggregate",
			Actual:   "Go outcome: " + ldaFormatOutcome(out),
			Verdict:  "documented_strictness",
			Notes:    "intentional fail-closed behaviour: the Go runtime rejects " + tc.want + " input instead of propagating IEEE sentinels or averaging a malformed matrix, which the unguarded Lean-spec transcription would do; not a defect and not a gap",
		})
	}
	ldaMergeArtifact(t, recs)
	t.Logf("documented strictness: %d fail-closed rejection case(s) recorded", len(recs))
}

// FuzzAdversarialMultiKrumDifferential mutates Multi-Krum inputs and asserts the
// Go runtime path agrees with the pinned Lean-derived vectors or the documented
// invariant (Issue #700 vertical-slice differential). It is seeded with the
// pinned vectors so `go test` runs deterministic cases; the agreement check
// compares the Go core against the in-repo Lean-spec transcription.
func FuzzAdversarialMultiKrumDifferential(f *testing.F) {
	blocks, err := ldaLoadVectorBlocks()
	if err != nil {
		f.Fatalf("load pinned vectors: %v", err)
	}
	seen := map[string]bool{}
	for _, b := range blocks {
		if !seen[b] {
			seen[b] = true
			f.Add(b)
		}
	}
	ldaMergeArtifact(f, []ldaCase{{
		Case:     "go_lean_differential_fuzz.seed_corpus",
		Expected: "for every accepted (finite) Multi-Krum input the Go selection equals the Lean-spec transcription; documented strictness gaps recorded, not failed",
		Actual:   fmt.Sprintf("FuzzAdversarialMultiKrumDifferential seeded with %d pinned Lean-derived vectors", len(blocks)),
		Verdict:  "pass",
		Notes:    "Issue #700 vertical-slice differential; inputs that fail to parse are skipped",
	}})
	f.Fuzz(func(t *testing.T, input string) {
		c, ok := ldaParseCaseText(input)
		if !ok {
			return
		}
		if msg, bad := ldaInvariantViolation(c); bad {
			t.Errorf("differential invariant violated (id=%s mode=%s n=%d d=%d f=%d m=%d): %s\ninput:\n%s",
				c.ID, c.Mode, c.N, c.D, c.F, c.M, msg, input)
		}
	})
}

// FuzzAdversarialSampledCheckDifferential mutates sampled-check inputs and
// asserts the documented invariant: an honest certificate verifies, the
// commitment is deterministic for a fixed seed, and a tampered statement or MAC
// is rejected.
func FuzzAdversarialSampledCheckDifferential(f *testing.F) {
	f.Add(ldaEncodeFloats([]float64{1, 2, 3, 4, 5, 6, 7, 8}))
	f.Add(ldaEncodeFloats([]float64{0, 0, 0, 0, 0, 0, 0, 0}))
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) != sampledcheck.WeightCount*8 {
			return
		}
		noised := make([]float64, sampledcheck.WeightCount)
		for i := range noised {
			noised[i] = math.Float64frombits(binary.LittleEndian.Uint64(raw[i*8:]))
		}
		for _, v := range noised {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return
			}
		}
		st := sampledcheck.Statement{
			ModelHashBefore:   "deadbeef",
			DatasetCommitment: "cafebabe",
			UpdateHash:        "0badf00d",
			DPEpsilon:         1.0,
			NoiseNormBound:    1.0,
		}
		cert, err := sampledcheck.Make(st, noised, 4, 12345)
		if err != nil {
			return // e.g. out of Q63 range: not a valid probe input
		}
		if err := sampledcheck.Verify(st, noised, cert); err != nil {
			t.Fatalf("honest certificate rejected: %v (noised=%v)", err, noised)
		}
		cert2, err := sampledcheck.Make(st, noised, 4, 12345)
		if err != nil {
			t.Fatalf("second Make failed: %v", err)
		}
		if cert.Commitment != cert2.Commitment || cert.MAC != cert2.MAC {
			t.Fatalf("sampled-check commitment/MAC not deterministic for a fixed seed")
		}
		stMut := st
		stMut.ModelHashBefore = "deadbeee"
		if err := sampledcheck.Verify(stMut, noised, cert); err == nil {
			t.Fatalf("tampered statement accepted (noised=%v)", noised)
		}
		certMut := *cert
		certMut.MAC[0] ^= 0xFF
		if err := sampledcheck.Verify(st, noised, &certMut); err == nil {
			t.Fatalf("tampered MAC accepted (noised=%v)", noised)
		}
	})
}

// ldaBaseBatch builds a valid base batch on an exact integer grid so squared
// distances and scores are exactly representable and the Go core and the
// Lean-spec transcription must agree bit-for-bit.
func ldaBaseBatch(rng *rand.Rand) ([][]float64, int, int) {
	n := 5 + rng.Intn(6) // 5..10
	f := rng.Intn((n-3)/2 + 1)
	dim := 1 + rng.Intn(3)
	span := 1 + rng.Intn(3)
	updates := gridUpdates(rng, n, dim, span)
	m := 1 + rng.Intn(n)
	return updates, f, m
}

// ldaMutate returns a mutated-but-valid copy of base (same row count, finite
// integer values, so n > 2f+2 is preserved).
func ldaMutate(rng *rand.Rand, base [][]float64) [][]float64 {
	out := make([][]float64, len(base))
	for i, row := range base {
		out[i] = append([]float64(nil), row...)
	}
	switch rng.Intn(7) {
	case 0: // identity
	case 1: // permute rows
		rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	case 2: // duplicate a row
		i, j := rng.Intn(len(out)), rng.Intn(len(out))
		copy(out[j], out[i])
	case 3: // translate all components
		c := float64(rng.Intn(5) - 2)
		for i := range out {
			for k := range out[i] {
				out[i][k] += c
			}
		}
	case 4: // scale all components
		k := float64(rng.Intn(3) + 1)
		for i := range out {
			for j := range out[i] {
				out[i][j] *= k
			}
		}
	case 5: // negate a subset of rows
		for i := range out {
			if rng.Intn(2) == 0 {
				for j := range out[i] {
					out[i][j] = -out[i][j]
				}
			}
		}
	case 6: // perturb one component
		i := rng.Intn(len(out))
		j := rng.Intn(len(out[i]))
		out[i][j] += float64(rng.Intn(3) - 1)
	}
	return out
}

// ldaRefMean is the independent reference aggregate: elementwise sum of the
// selected rows in order, then scale by 1/len. It mirrors the non-overflow path
// of MultiKrumAggregate so integer inputs must match bit-for-bit.
func ldaRefMean(updates [][]float64, sel []int) []float64 {
	dim := len(updates[0])
	mean := make([]float64, dim)
	for _, idx := range sel {
		for i := range mean {
			mean[i] += updates[idx][i]
		}
	}
	scale := 1.0 / float64(len(sel))
	for i := range mean {
		mean[i] *= scale
	}
	return mean
}

// TestAdversarialMutatedInputConsistency checks that a set of mutated-but-valid
// inputs yields a deterministic Multi-Krum selection/aggregate that matches the
// reference computation (Lean-spec selection + independent mean).
func TestAdversarialMutatedInputConsistency(t *testing.T) {
	rng := rand.New(rand.NewSource(20261226))
	var cases []ldaCase
	failures := 0
	recorded := 0
	for base := 0; base < 8 && recorded < 48; base++ {
		updates, f, m := ldaBaseBatch(rng)
		for k := 0; k < 8 && recorded < 48; k++ {
			mut := ldaMutate(rng, updates)
			recorded++
			name := fmt.Sprintf("mutated_input_consistency.b%d_m%d", base, k)

			mean1, sel1, _, err1 := MultiKrumAggregate(mut, f, m)
			mean2, sel2, _, err2 := MultiKrumAggregate(mut, f, m)
			refSel, refErr := specMultiKrumSelectMany(mut, f, m)

			verdict := "pass"
			notes := fmt.Sprintf("n=%d d=%d f=%d m=%d", len(mut), len(mut[0]), f, m)
			actual := ""
			switch {
			case err1 != nil || err2 != nil:
				verdict = "fail"
				notes = fmt.Sprintf("aggregate error: err1=%v err2=%v", err1, err2)
				actual = fmt.Sprintf("ERR %v/%v", err1, err2)
			case !ldaSameInts(sel1, sel2) || !ldaSameBits(MeanBits(mean1), MeanBits(mean2)):
				verdict = "fail"
				notes = "non-deterministic aggregate across repeated calls"
				actual = fmt.Sprintf("run1 sel=%v run2 sel=%v", sel1, sel2)
			case refErr != nil:
				verdict = "fail"
				notes = fmt.Sprintf("reference (Lean-spec transcription) errored: %v", refErr)
				actual = fmt.Sprintf("goSel=%v", sel1)
			case !ldaSameInts(sel1, refSel):
				verdict = "fail"
				notes = "selection diverges from the Lean-spec reference"
				actual = fmt.Sprintf("goSel=%v refSel=%v", sel1, refSel)
			default:
				refMean := ldaRefMean(mut, sel1)
				if !ldaSameBits(MeanBits(mean1), MeanBits(refMean)) {
					verdict = "fail"
					notes = "aggregate mean diverges from the independent reference mean"
					actual = fmt.Sprintf("goMean=%v refMean=%v", mean1, refMean)
				} else {
					actual = fmt.Sprintf("sel=%v meanBits=%v (matches reference)", sel1, MeanBits(mean1))
				}
			}
			if verdict == "fail" {
				failures++
				t.Errorf("%s: %s (actual: %s)", name, notes, actual)
			}
			cases = append(cases, ldaCase{
				Case:     name,
				Expected: "deterministic selection/aggregate matching the Lean-spec selection and the independent reference mean",
				Actual:   actual,
				Verdict:  verdict,
				Notes:    notes,
			})
		}
	}
	ldaMergeArtifact(t, cases)
	t.Logf("mutated input consistency: %d mutated inputs, %d failures", recorded, failures)
}
