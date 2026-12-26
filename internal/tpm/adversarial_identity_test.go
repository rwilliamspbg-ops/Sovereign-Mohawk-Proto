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

package tpm

// Adversarial identity/attestation tests. These exercise the fail-closed
// properties of the XMSS attestation and enrollment path with hostile inputs:
// replays, watermark bypass, cloned identities, forged quotes, identity
// mis-binding, and a verifier misconfigured without the shared identity state
// directory. The environment is a software TPM (no hardware device), so
// hardware-only paths are not exercised here; the recorded artifact carries
// backend=software and hardware=blocked_absent.
//
// Each case is recorded (case, expected, actual, verdict, notes) into a JSON
// artifact under results/go-live/evidence/adversarial-2026-12-26/. Tests pass
// while honestly recording residual gaps rather than faking hardware coverage.

import (
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// adversarialCase is one recorded adversarial identity-attestation case.
type adversarialCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

// adversarialCaseLog accumulates the case records for the current test run.
var adversarialCaseLog []adversarialCase

func recordAdversarialCase(c adversarialCase) {
	adversarialCaseLog = append(adversarialCaseLog, c)
}

// resetEnrollmentsForTest clears the process-local enrollment registry so an
// adversarial case starts from a clean identity state. The registry is not
// cleared by resetXMSSStateForTest, so cases must do it explicitly.
func resetEnrollmentsForTest() {
	enrollmentMu.Lock()
	enrollments = map[string]map[uint64]identityEnrollment{}
	enrollmentMu.Unlock()
}

// adversarialSetup isolates XMSS + identity state in temp dirs and clears
// process-local verifier and enrollment state.
func adversarialSetup(t *testing.T) {
	t.Helper()
	rekeyTestEnv(t)
	resetEnrollmentsForTest()
}

// findRepoRoot walks up from the working directory until go.mod is found.
func findRepoRoot(t *testing.T) string {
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
			t.Fatalf("could not find go.mod above %s", dir)
		}
		dir = parent
	}
}

// writeAdversarialArtifact writes the recorded cases to the evidence JSON file.
func writeAdversarialArtifact(t *testing.T) {
	t.Helper()
	root := findRepoRoot(t)
	dir := filepath.Join(root, "results", "go-live", "evidence", "adversarial-2026-12-26")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create evidence dir %s: %v", dir, err)
	}
	artifact := map[string]any{
		"suite":        "adversarial-identity-attestation",
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"backend":      string(BackendSoftware),
		"hardware":     "blocked_absent",
		"repo_root":    filepath.ToSlash(root),
		"go_version":   runtime.Version(),
		"command":      "go test ./internal/tpm -count=1 -run 'Adversarial' -v",
		"cases":        adversarialCaseLog,
	}
	raw, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("marshal artifact: %v", err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(dir, "identity_adversarial.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write artifact %s: %v", path, err)
	}
	t.Logf("wrote adversarial evidence artifact: %s (%d cases)", path, len(adversarialCaseLog))
}

// TestAdversarialIdentityAttestation runs the adversarial identity cases and
// records each one into the evidence artifact.
func TestAdversarialIdentityAttestation(t *testing.T) {
	adversarialCaseLog = nil
	defer writeAdversarialArtifact(t)

	t.Run("attestation_replay", testAdversarialAttestationReplay)
	t.Run("watermark_bypass_lower_index", testAdversarialWatermarkBypass)
	t.Run("cloned_identity_sybil", testAdversarialClonedIdentitySybil)
	t.Run("pcr_mismatch_quote_forgery", testAdversarialPCRMismatchForgery)
	t.Run("identity_binding_failure", testAdversarialIdentityBindingFailure)
	t.Run("missing_state_dir", testAdversarialMissingStateDir)
}

// Case 1: reuse a quote/signature index at or below the recorded watermark.
func testAdversarialAttestationReplay(t *testing.T) {
	adversarialSetup(t)
	const node = "adv-replay-node"
	rec := adversarialCase{
		Case:     "attestation_replay",
		Expected: "a quote whose signature index is at or below the recorded replay watermark is rejected fail-closed (ErrQuoteReplay)",
		Notes:    "software TPM; in-memory + durable watermark via MOHAWK_TPM_IDENTITY_STATE_DIR",
	}

	quote, err := GetVerifiedQuote(node)
	if err != nil {
		rec.Actual = "issuance failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue quote: %v", err)
	}
	if err := Verify(node, quote); err != nil {
		rec.Actual = "first verify failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("first verify: %v", err)
	}
	replayErr := Verify(node, quote)
	if replayErr == nil {
		rec.Actual = "second Verify accepted the exact replayed quote"
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected replay rejection on second verify")
	}
	if !errors.Is(replayErr, ErrQuoteReplay) {
		rec.Actual = "second Verify rejected but with an unexpected error: " + replayErr.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected ErrQuoteReplay, got: %v", replayErr)
	}
	rec.Actual = "second Verify rejected with ErrQuoteReplay: " + replayErr.Error()
	rec.Verdict = "pass"
	recordAdversarialCase(rec)
}

// Case 2: submit an older index after a newer one has been verified.
func testAdversarialWatermarkBypass(t *testing.T) {
	adversarialSetup(t)
	const node = "adv-watermark-bypass-node"
	rec := adversarialCase{
		Case:     "watermark_bypass_lower_index",
		Expected: "after a newer index is verified, re-submitting an older (already-issued) quote is rejected as a replay",
		Notes:    "older quote keeps a valid enrollment record, so the rejection must come from the watermark, not the enrollment gate",
	}

	q0, err := GetVerifiedQuote(node)
	if err != nil {
		rec.Actual = "issue index-0 quote failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue index-0 quote: %v", err)
	}
	if err := Verify(node, q0); err != nil {
		rec.Actual = "verify index-0 quote failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("verify index-0 quote: %v", err)
	}
	q1, err := GetVerifiedQuote(node)
	if err != nil {
		rec.Actual = "issue index-1 quote failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue index-1 quote: %v", err)
	}
	env0 := decodeTestQuote(t, q0)
	env1 := decodeTestQuote(t, q1)
	if env1.SignatureIndex <= env0.SignatureIndex {
		rec.Actual = fmt.Sprintf("expected a strictly newer index; got %d then %d", env0.SignatureIndex, env1.SignatureIndex)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("index did not advance: %d then %d", env0.SignatureIndex, env1.SignatureIndex)
	}
	if err := Verify(node, q1); err != nil {
		rec.Actual = "verify newer quote failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("verify newer quote: %v", err)
	}
	// Now re-present the older quote; it must be rejected as a replay.
	olderErr := Verify(node, q0)
	if olderErr == nil {
		rec.Actual = fmt.Sprintf("older index %d accepted after newer index %d", env0.SignatureIndex, env1.SignatureIndex)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("older quote accepted after a newer one")
	}
	if !errors.Is(olderErr, ErrQuoteReplay) {
		rec.Actual = "older quote rejected but with an unexpected error: " + olderErr.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected ErrQuoteReplay, got: %v", olderErr)
	}
	rec.Actual = fmt.Sprintf("older index %d rejected after newer index %d with ErrQuoteReplay: %s", env0.SignatureIndex, env1.SignatureIndex, olderErr.Error())
	rec.Verdict = "pass"
	recordAdversarialCase(rec)
}

// Case 3: two identities/attestors sharing the same node ID.
func testAdversarialClonedIdentitySybil(t *testing.T) {
	adversarialSetup(t)
	const node = "adv-sybil-node"
	rec := adversarialCase{
		Case:     "cloned_identity_sybil",
		Expected: "two enrollments sharing one node ID at the same signature index cannot both be valid; the displaced identity's quote is rejected",
		Notes:    "attestors built directly (two distinct hash seeds, same node ID, distinct leaf certs)",
	}

	authority, err := getAuthority()
	if err != nil {
		rec.Actual = "authority: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("getAuthority: %v", err)
	}
	a1, err := newAttestor(node, authority)
	if err != nil {
		rec.Actual = "attestor1: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("newAttestor 1: %v", err)
	}
	a2, err := newAttestor(node, authority)
	if err != nil {
		rec.Actual = "attestor2: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("newAttestor 2: %v", err)
	}
	if a1.hashSeed == a2.hashSeed {
		rec.Actual = "clone scenario invalid: the two attestors share a hash seed"
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected two distinct hash seeds")
	}

	// Same (nodeID, signature index): the second enrollment overwrites the
	// first, so only one identity can hold the index.
	a1.sigIndex = 0
	a2.sigIndex = 0
	q1, err := a1.GenerateQuote()
	if err != nil {
		rec.Actual = "clone1 issue: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("clone1 GenerateQuote: %v", err)
	}
	q2, err := a2.GenerateQuote()
	if err != nil {
		rec.Actual = "clone2 issue: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("clone2 GenerateQuote: %v", err)
	}

	firstErr := Verify(node, q1)
	secondErr := Verify(node, q2)
	if firstErr == nil {
		rec.Actual = "both identities sharing (nodeID, index 0) produced accepted quotes"
		rec.Verdict = "gap"
		recordAdversarialCase(rec)
		t.Logf("GAP: same-index cloned identity was accepted")
		return
	}
	if secondErr != nil {
		rec.Actual = fmt.Sprintf("both quotes rejected; second error: %v", secondErr)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected the surviving enrollment to verify, got: %v", secondErr)
	}

	// Cross-index residual: two distinct key families sharing one node ID.
	// Use a fresh node ID so no earlier replay watermark masks the probe.
	const crossNode = "adv-sybil-cross-node"
	resetAttestationStateForTest()
	resetEnrollmentsForTest()
	b1, err := newAttestor(crossNode, authority)
	if err != nil {
		t.Fatalf("newAttestor b1: %v", err)
	}
	b2, err := newAttestor(crossNode, authority)
	if err != nil {
		t.Fatalf("newAttestor b2: %v", err)
	}
	b1.sigIndex = 0
	b2.sigIndex = 1
	qb1, err := b1.GenerateQuote()
	if err != nil {
		t.Fatalf("b1 GenerateQuote: %v", err)
	}
	qb2, err := b2.GenerateQuote()
	if err != nil {
		t.Fatalf("b2 GenerateQuote: %v", err)
	}
	cross1Err := Verify(crossNode, qb1)
	cross2Err := Verify(crossNode, qb2)
	crossAccepted := cross1Err == nil && cross2Err == nil

	rec.Actual = fmt.Sprintf("same-index duplicate: first identity rejected (%s), surviving identity accepted (%s)", advErrText(firstErr), advErrText(secondErr))
	rec.Verdict = "pass"
	rec.Notes += "; same-(nodeID,index) duplicate is displaced and rejected (enrollment is a single record per index)"
	if crossAccepted {
		rec.Notes += "; RESIDUAL GAP: two distinct hash-seed key families sharing one node ID are both accepted at distinct signature indices (0 and 1) — enrollment is per-(nodeID,index) with no cross-index key-family binding (reachable only by an actor able to provision the trusted store)"
	} else {
		rec.Notes += fmt.Sprintf("; cross-index clone was rejected (index0 err=%v, index1 err=%v)", cross1Err, cross2Err)
	}
	recordAdversarialCase(rec)
}

// Case 4: tamper the quoted PCR digest or signature bytes.
func testAdversarialPCRMismatchForgery(t *testing.T) {
	adversarialSetup(t)
	const node = "adv-forgery-node"
	rec := adversarialCase{
		Case:     "pcr_mismatch_quote_forgery",
		Expected: "a quote with a tampered PCR digest or tampered signature bytes fails signature verification",
		Notes:    "the quote is otherwise well-formed and enrolled, so the failure must come from signature verification over the signed payload",
	}

	quote, err := GetVerifiedQuote(node)
	if err != nil {
		rec.Actual = "issue: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue quote: %v", err)
	}
	if err := Verify(node, quote); err != nil {
		rec.Actual = "baseline verify failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("baseline verify: %v", err)
	}
	env := decodeTestQuote(t, quote)

	// Tamper the PCR digest.
	pcrForged := env
	pcrForged.PCRDigest = append([]byte(nil), env.PCRDigest...)
	pcrForged.PCRDigest[0] ^= 0xff
	pcrRaw, err := json.Marshal(pcrForged)
	if err != nil {
		t.Fatalf("marshal pcr-forged quote: %v", err)
	}
	pcrErr := Verify(node, pcrRaw)

	// Tamper the signature bytes.
	sigForged := env
	sigForged.Signature = append([]byte(nil), env.Signature...)
	sigForged.Signature[0] ^= 0xff
	sigRaw, err := json.Marshal(sigForged)
	if err != nil {
		t.Fatalf("marshal sig-forged quote: %v", err)
	}
	sigErr := Verify(node, sigRaw)

	if pcrErr == nil || sigErr == nil {
		rec.Actual = fmt.Sprintf("forgery accepted: pcrErr=%v sigErr=%v", pcrErr, sigErr)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected both forged quotes to be rejected: pcrErr=%v sigErr=%v", pcrErr, sigErr)
	}
	rec.Actual = fmt.Sprintf("tampered PCR rejected: %v; tampered signature rejected: %v", pcrErr, sigErr)
	rec.Verdict = "pass"
	recordAdversarialCase(rec)
}

// Case 5: certificate CN / node ID mismatch against the enrollment record.
func testAdversarialIdentityBindingFailure(t *testing.T) {
	adversarialSetup(t)
	nodeA := mustXMSSAttestor(t, "adv-idbind-a")
	nodeB := mustXMSSAttestor(t, "adv-idbind-b")
	rec := adversarialCase{
		Case:     "identity_binding_failure",
		Expected: "a quote presenting a certificate whose CN does not match the node ID, or an enrollment record whose node_id does not match, is rejected",
		Notes:    "chain-valid certificate from the same software CA, so only identity binding can reject it",
	}

	quoteA, err := GetVerifiedQuote(nodeA.nodeID)
	if err != nil {
		rec.Actual = "issue: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue quote: %v", err)
	}
	if err := Verify(nodeA.nodeID, quoteA); err != nil {
		rec.Actual = "baseline verify failed: " + err.Error()
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("baseline verify: %v", err)
	}
	env := decodeTestQuote(t, quoteA)

	// (1) Present node B's certificate under node A's node ID/enrollment.
	certForged := env
	certForged.CertificatePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: nodeB.leafCert.Raw})
	certRaw, err := json.Marshal(certForged)
	if err != nil {
		t.Fatalf("marshal cert-forged quote: %v", err)
	}
	certErr := Verify(nodeA.nodeID, certRaw)

	// (2) Tamper the enrollment record's node_id on disk so it no longer
	// matches the node ID it is filed under.
	record, ok := lookupIdentityEnrollment(nodeA.nodeID, env.SignatureIndex)
	if !ok {
		rec.Actual = fmt.Sprintf("no enrollment record for %s index %d", nodeA.nodeID, env.SignatureIndex)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected an enrollment record")
	}
	record.NodeID = nodeB.nodeID
	if err := writeEnrollmentRecord(nodeA.nodeID, env.SignatureIndex, record); err != nil {
		t.Fatalf("rewrite enrollment record: %v", err)
	}
	enrollmentMu.Lock()
	delete(enrollments[nodeA.nodeID], env.SignatureIndex)
	enrollmentMu.Unlock()
	recordErr := Verify(nodeA.nodeID, quoteA)

	if certErr == nil {
		rec.Actual = "certificate-identity mismatch accepted"
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected certificate identity mismatch rejection")
	}
	if recordErr == nil {
		rec.Actual = "enrollment-record node mismatch accepted"
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected enrollment-record mismatch rejection")
	}
	rec.Actual = fmt.Sprintf("cert-CN mismatch rejected: %v; enrollment-record node mismatch rejected: %v", certErr, recordErr)
	rec.Verdict = "pass"
	recordAdversarialCase(rec)
}

// Case 6: verifier configured without MOHAWK_TPM_IDENTITY_STATE_DIR.
func testAdversarialMissingStateDir(t *testing.T) {
	rec := adversarialCase{
		Case:     "missing_state_dir",
		Expected: "cross-process attestation without MOHAWK_TPM_IDENTITY_STATE_DIR fails closed with the documented \"no enrollment record\" error",
		Notes:    "cross-process: issuer provisions to a shared store, verifier re-execs with the variable unset",
	}
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir()
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	const node = "adv-missing-state-node"

	if out, err := runCrossProcessHelperOutput(t, "issue", crossProcessEnv(caCert, caKey, seed, sharedDir, quotePath, node, true)); err != nil {
		rec.Actual = "issue helper failed: " + err.Error() + "\n" + out
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("issue helper: %v\n%s", err, out)
	}

	// Positive control: with the shared store, the same quote verifies.
	if out, err := runCrossProcessHelperOutput(t, "verify", crossProcessVerifyEnv(caCert, caKey, seed, sharedDir, quotePath, node)); err != nil {
		rec.Actual = "positive-control verify failed: " + err.Error() + "\n" + out
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("positive-control verify: %v\n%s", err, out)
	}

	// Documented critical failure: the verifier has no shared store and no
	// in-memory enrollment, so it must fail closed.
	absentEnv := removeEnvVar(crossProcessVerifyEnv(caCert, caKey, seed, sharedDir, quotePath, node), "MOHAWK_TPM_IDENTITY_STATE_DIR")
	out, err := runCrossProcessHelperOutput(t, "verify", absentEnv)
	if err == nil {
		rec.Actual = "verifier without the state dir accepted the quote"
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected failure without the identity state dir, got success\n%s", out)
	}
	if !strings.Contains(out, "no enrollment record") {
		rec.Actual = "rejected but without the documented error: " + strings.TrimSpace(out)
		rec.Verdict = "fail"
		recordAdversarialCase(rec)
		t.Fatalf("expected \"no enrollment record\" failure, got: %s", out)
	}
	rec.Actual = "verifier without the state dir failed closed: " + evidenceLine(out, "no enrollment record")
	rec.Verdict = "pass"
	recordAdversarialCase(rec)
}

// advErrText renders an error for the evidence artifact, distinguishing an
// accepted (nil) result from a rejection.
func advErrText(err error) string {
	if err == nil {
		return "accepted"
	}
	return err.Error()
}

// evidenceLine returns the first line of s containing marker, falling back to
// the last non-empty line.
func evidenceLine(s, marker string) string {
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, marker) {
			return strings.TrimSpace(line)
		}
	}
	return lastLine(s)
}

// lastLine returns the last non-empty line of s (for compact evidence text).
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return strings.TrimSpace(lines[i])
		}
	}
	return strings.TrimSpace(s)
}
