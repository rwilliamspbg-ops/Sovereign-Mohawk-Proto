// @notice: Adversarial tests for the MOHAWK hash-commitment verifier.
//
// IMPORTANT: VerifyHashCommitment / VerifyZKProof / Verifier.VerifyProof are a
// keyed SHA-256 hash-commitment equality check (SHA-256(proofData [|| salt])),
// NOT a zk-SNARK verifier. These tests therefore exercise commitment integrity
// under adversarial inputs only; they make NO claim about SNARK soundness,
// succinctness or zero-knowledge. Cases that expose a genuine protocol-level
// gap (e.g. a stateless verifier accepting a replayed commitment) are recorded
// honestly with a `gap_*` verdict rather than being hidden or overclaimed.
//
// This file is self-contained and does not modify any existing file. It writes
// a machine-readable artifact under
// results/go-live/evidence/adversarial-2026-12-26/zk_adversarial.json.
package proofs

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// advRoot independently re-implements the verifier's documented hashing rule
// (SHA-256 of proofData, with the 32-byte salt appended only when it is not the
// all-zero value). It is written from the specification rather than by calling
// the code under test, so the assertions pin behaviour instead of echoing it.
func advRoot(data []byte, salt [32]byte) string {
	var empty [32]byte
	buf := append([]byte{}, data...)
	if salt != empty {
		buf = append(buf, salt[:]...)
	}
	sum := sha256.Sum256(buf)
	return fmt.Sprintf("%x", sum)
}

// adversarialCase is one row of the artifact: what we tested, what we expected,
// what actually happened, the resulting verdict and any caveats.
type adversarialCase struct {
	Case     string `json:"case"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
	Verdict  string `json:"verdict"`
	Notes    string `json:"notes"`
}

// adversarialArtifact is the JSON document written to disk. The `implementation`
// field is a deliberate, machine-checkable disclaimer that this suite targets a
// SHA-256 hash commitment, not a zk-SNARK.
type adversarialArtifact struct {
	Implementation string            `json:"implementation"`
	GeneratedAt    string            `json:"generated_at"`
	Package        string            `json:"package"`
	Verifier       string            `json:"verifier"`
	Cases          []adversarialCase `json:"cases"`
	Summary        map[string]int    `json:"summary"`
}

// findRepoRoot walks up from the current working directory until it finds the
// go.mod that identifies the module root, then returns that directory.
func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found walking up from %q", dir)
		}
		dir = parent
	}
}

func TestAdversarialHashCommitment(t *testing.T) {
	var records []adversarialCase

	// ---------------------------------------------------------------------
	// Case 1: forged_proof — valid root, tampered proofData.
	// ---------------------------------------------------------------------
	{
		data := []byte("forged-proof-fixture-payload")
		salt := [32]byte{}
		root := advRoot(data, salt)

		tampered := append([]byte{}, data...)
		tampered[len(tampered)/2] ^= 0xFF // flip every bit of the middle byte

		valid, err := VerifyHashCommitment(root, tampered, salt)
		if valid || err == nil {
			t.Fatalf("forged_proof: expected tampered proofData to be rejected, got valid=%v err=%v", valid, err)
		}
		records = append(records, adversarialCase{
			Case:     "forged_proof",
			Expected: "rejected (tampered proofData cannot reproduce the published root)",
			Actual:   fmt.Sprintf("rejected: valid=%v, err=%q", valid, errStr(err)),
			Verdict:  "rejected_as_expected",
			Notes:    "Valid root + single-byte-flipped proofData. SHA-256 avalanche => digest mismatch. Integrity check holds.",
		})
	}

	// ---------------------------------------------------------------------
	// Case 2: statement_proof_mismatch_reencoded — root re-encoded
	// (uppercase / mixed case / leading 0x) or proof bytes re-encoded.
	// ---------------------------------------------------------------------
	{
		data := []byte("reencoding-fixture-payload")
		salt := [32]byte{0x5A}
		root := advRoot(data, salt)

		upperRoot := strings.ToUpper(root)
		if upperRoot == root {
			t.Fatalf("statement_proof_mismatch_reencoded: fixture error, uppercase form equals lowercase")
		}

		mixed := []byte(root)
		changed := false
		for i, c := range mixed {
			if c >= 'a' && c <= 'f' && i%2 == 0 {
				mixed[i] = c - ('a' - 'A')
				changed = true
			}
		}
		if !changed {
			t.Fatalf("statement_proof_mismatch_reencoded: fixture error, no hex letter to case-swap")
		}
		mixedRoot := string(mixed)

		prefixedRoot := "0x" + root
		reencodedProof := []byte(hex.EncodeToString(data)) // ASCII hex string, not raw bytes

		type variant struct {
			name  string
			root  string
			proof []byte
		}
		variants := []variant{
			{"uppercase_root", upperRoot, data},
			{"mixed_case_root", mixedRoot, data},
			{"0x_prefixed_root", prefixedRoot, data},
			{"hex_reencoded_proof", root, reencodedProof},
		}
		var detail []string
		for _, v := range variants {
			valid, err := VerifyHashCommitment(v.root, v.proof, salt)
			if valid || err == nil {
				t.Fatalf("statement_proof_mismatch_reencoded[%s]: expected rejection, got valid=%v err=%v", v.name, valid, err)
			}
			detail = append(detail, v.name+"=rejected")
		}
		records = append(records, adversarialCase{
			Case:     "statement_proof_mismatch_reencoded",
			Expected: "rejected for every re-encoded root/proof form (comparison is exact lowercase-hex equality)",
			Actual:   "rejected: " + strings.Join(detail, ", "),
			Verdict:  "rejected_as_expected",
			Notes:    "Constant-time compare against fmt.Sprintf(\"%x\") output: uppercase, mixed-case, 0x-prefixed roots and hex-string-re-encoded proof bytes all fail. Callers must pass raw proof bytes and canonical lowercase-hex roots.",
		})
	}

	// ---------------------------------------------------------------------
	// Case 3: batch_mixed_valid_invalid — one valid among several invalid.
	// ---------------------------------------------------------------------
	{
		dataV := []byte("batch-valid-payload")
		saltV := [32]byte{0x11}
		rootV := advRoot(dataV, saltV)

		tamperedV := append([]byte{}, dataV...)
		tamperedV[0] ^= 0x01

		type batchItem struct {
			name      string
			root      string
			proof     []byte
			salt      [32]byte
			wantValid bool
		}
		items := []batchItem{
			{"valid", rootV, dataV, saltV, true},
			{"tampered_data", rootV, tamperedV, saltV, false},
			{"wrong_root", "deadbeef", dataV, saltV, false},
			{"wrong_salt", rootV, dataV, [32]byte{0x22}, false},
			{"uppercase_root", strings.ToUpper(rootV), dataV, saltV, false},
		}
		var detail []string
		for _, it := range items {
			valid, err := VerifyHashCommitment(it.root, it.proof, it.salt)
			if valid != it.wantValid {
				t.Fatalf("batch_mixed_valid_invalid[%s]: valid=%v want=%v err=%v", it.name, valid, it.wantValid, err)
			}
			if it.wantValid && err != nil {
				t.Fatalf("batch_mixed_valid_invalid[%s]: expected no error, got %v", it.name, err)
			}
			if !it.wantValid && err == nil {
				t.Fatalf("batch_mixed_valid_invalid[%s]: expected error for invalid item", it.name)
			}
			state := "rejected"
			if valid {
				state = "accepted"
			}
			detail = append(detail, it.name+"="+state)
		}
		records = append(records, adversarialCase{
			Case:     "batch_mixed_valid_invalid",
			Expected: "the single valid item accepted; every invalid item rejected independently",
			Actual:   strings.Join(detail, ", "),
			Verdict:  "batch_isolated_as_expected",
			Notes:    "No cross-contamination between entries; verification is per-call and independent.",
		})
	}

	// ---------------------------------------------------------------------
	// Case 4: cross_round_replay — identical commitment accepted twice.
	// ---------------------------------------------------------------------
	{
		data := []byte("replay-fixture-payload")
		salt := [32]byte{0x42}
		root := advRoot(data, salt)

		first, err1 := VerifyHashCommitment(root, data, salt)
		second, err2 := VerifyHashCommitment(root, data, salt)

		if !first || err1 != nil {
			t.Fatalf("cross_round_replay: first call rejected: valid=%v err=%v", first, err1)
		}
		if !second || err2 != nil {
			t.Fatalf("cross_round_replay: second call rejected: valid=%v err=%v", second, err2)
		}
		records = append(records, adversarialCase{
			Case:     "cross_round_replay",
			Expected: "accepted both times (documented: verifier is stateless)",
			Actual:   fmt.Sprintf("accepted both times: first=%v, second=%v", first, second),
			Verdict:  "gap_stateless_replay_accepted",
			Notes:    "GAP: VerifyHashCommitment holds no per-round nonce/session/seen-set state, so the exact same (root, proofData, salt) tuple verifies indefinitely. Any protocol needing single-use commitments (anti-replay) must bind a round id / nonce into proofData or track seen commitments at a higher layer. This is a property of a stateless hash-commitment check, not a SNARK soundness claim.",
		})
	}

	// ---------------------------------------------------------------------
	// Case 5: commitment_collision_length_extension — appended/concatenated
	// payloads must not verify against the original root.
	// ---------------------------------------------------------------------
	{
		dataA := []byte("round-a-commitment")
		dataB := []byte("round-b-commitment")
		salt := [32]byte{0x07}
		rootA := advRoot(dataA, salt)

		// Append extra bytes to A (classic length-extension / suffix-tamper probe).
		appended := append(append([]byte{}, dataA...), dataB...)
		appendedRoot := advRoot(appended, salt)

		// Concatenation of two individually valid payloads.
		concat := append(append([]byte{}, dataA...), dataB...)

		if appendedRoot == rootA {
			t.Fatalf("commitment_collision_length_extension: fixture error, appended root equals original")
		}
		// Neither the appended payload nor its own root should verify against
		// the original root.
		validAppended, errAppended := VerifyHashCommitment(rootA, appended, salt)
		if validAppended || errAppended == nil {
			t.Fatalf("commitment_collision_length_extension: appended payload verified against original root")
		}
		validConcat, errConcat := VerifyHashCommitment(rootA, concat, salt)
		if validConcat || errConcat == nil {
			t.Fatalf("commitment_collision_length_extension: concatenated payload verified against original root")
		}
		// And a root derived from the concatenation must not equal rootA.
		if appendedRoot == rootA {
			t.Fatalf("commitment_collision_length_extension: derived concat root collided with original")
		}

		records = append(records, adversarialCase{
			Case:     "commitment_collision_length_extension",
			Expected: "appended/concatenated payload does NOT verify against the original root; no trivial collision",
			Actual:   fmt.Sprintf("rejected: appended(valid=%v, err=%q), concat(valid=%v, err=%q), rootA != concatRoot", validAppended, errStr(errAppended), validConcat, errStr(errConcat)),
			Verdict:  "rejected_as_expected",
			Notes:    "No SHA-256 collision/second-preimage was produced (none expected). The salt is a suffix (SHA-256(data || salt)), so the classic Merkle-Damgard length-extension construction does not directly apply, and proofData is public in current call paths. Trivial append/concat therefore yields a distinct digest and is rejected. This does not prove collision resistance; it only refutes trivial structural tampering.",
		})
	}

	// ---------------------------------------------------------------------
	// Case 6: empty_nil_and_salt — nil vs empty data, zero vs non-zero salt.
	// ---------------------------------------------------------------------
	{
		emptyRoot := advRoot([]byte(""), [32]byte{})
		// The well-known SHA-256 of the empty string, asserted independently.
		if emptyRoot != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			t.Fatalf("empty_nil_and_salt: fixture error, empty digest mismatch: %s", emptyRoot)
		}

		validNil, errNil := VerifyHashCommitment(emptyRoot, nil, [32]byte{})
		validEmpty, errEmpty := VerifyHashCommitment(emptyRoot, []byte{}, [32]byte{})
		if !validNil || errNil != nil {
			t.Fatalf("empty_nil_and_salt: nil data rejected: valid=%v err=%v", validNil, errNil)
		}
		if !validEmpty || errEmpty != nil {
			t.Fatalf("empty_nil_and_salt: empty data rejected: valid=%v err=%v", validEmpty, errEmpty)
		}

		data := []byte("salt-semantics-fixture")
		zeroSalt := [32]byte{}
		nonZeroSalt := [32]byte{0x01}
		zeroRoot := advRoot(data, zeroSalt)
		nonZeroRoot := advRoot(data, nonZeroSalt)

		if zeroRoot == nonZeroRoot {
			t.Fatalf("empty_nil_and_salt: fixture error, zero/non-zero salt roots collide")
		}
		// zero salt == no salt: the plain SHA-256 digest must verify.
		if plain := fmt.Sprintf("%x", sha256.Sum256(data)); zeroRoot != plain {
			t.Fatalf("empty_nil_and_salt: zero-salt root is not the plain SHA-256 digest")
		}
		// Wrong-salt rejection: non-zero root verified with zero salt and vice versa.
		validWrongSaltA, errWrongSaltA := VerifyHashCommitment(nonZeroRoot, data, zeroSalt)
		validWrongSaltB, errWrongSaltB := VerifyHashCommitment(zeroRoot, data, nonZeroSalt)
		if validWrongSaltA || errWrongSaltA == nil {
			t.Fatalf("empty_nil_and_salt: non-zero-salt root accepted under zero salt")
		}
		if validWrongSaltB || errWrongSaltB == nil {
			t.Fatalf("empty_nil_and_salt: zero-salt root accepted under non-zero salt")
		}

		records = append(records, adversarialCase{
			Case:     "empty_nil_and_salt",
			Expected: "nil proofData == empty proofData (both verify empty digest); zero salt == no salt; wrong salt rejected",
			Actual:   fmt.Sprintf("nil=%v empty=%v (equivalent); zeroSaltRoot==sha256(data) and != nonZeroSaltRoot; wrong-salt cross-checks rejected (%q, %q)", validNil, validEmpty, errStr(errWrongSaltA), errStr(errWrongSaltB)),
			Verdict:  "accepted_as_documented",
			Notes:    "Documented equivalence: all-zero salt is treated as 'no salt' (not folded in), and sha256.Write treats nil and empty identically. Wrong (mismatched) salt is a rejection, confirming salt participates in the commitment.",
		})
	}

	// ---------------------------------------------------------------------
	// Emit the JSON artifact.
	// ---------------------------------------------------------------------
	summary := map[string]int{}
	for _, r := range records {
		summary[r.Verdict]++
	}
	artifact := adversarialArtifact{
		Implementation: "sha256_hash_commitment_not_snark",
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		Package:        "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/proofs",
		Verifier:       "VerifyHashCommitment (alias VerifyZKProof; Verifier.VerifyProof)",
		Cases:          records,
		Summary:        summary,
	}

	root := findRepoRoot(t)
	dir := filepath.Join(root, "results", "go-live", "evidence", "adversarial-2026-12-26")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dir, err)
	}
	blob, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("json.MarshalIndent: %v", err)
	}
	blob = append(blob, '\n')
	out := filepath.Join(dir, "zk_adversarial.json")
	if err := os.WriteFile(out, blob, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", out, err)
	}
	t.Logf("adversarial artifact written: %s (%d cases)", out, len(records))
}

func errStr(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

// TestAdversarialArtifactRoundTrips is a light guard that the JSON we emit is
// well-formed and carries the required non-SNARK disclaimer. It is skipped
// when run without the sibling case test having produced the artifact.
func TestAdversarialArtifactRoundTrips(t *testing.T) {
	root := findRepoRoot(t)
	out := filepath.Join(root, "results", "go-live", "evidence", "adversarial-2026-12-26", "zk_adversarial.json")
	blob, err := os.ReadFile(out)
	if err != nil {
		t.Skipf("artifact not present (run TestAdversarialHashCommitment first): %v", err)
	}
	var decoded adversarialArtifact
	if err := json.Unmarshal(blob, &decoded); err != nil {
		t.Fatalf("artifact is not valid JSON: %v", err)
	}
	if decoded.Implementation != "sha256_hash_commitment_not_snark" {
		t.Fatalf("unexpected implementation field: %q", decoded.Implementation)
	}
	if len(decoded.Cases) == 0 {
		t.Fatalf("artifact contains no cases")
	}
	if bytes.Contains(blob, []byte("snark_verified")) {
		t.Fatalf("artifact must not claim SNARK verification")
	}
}

// advContextRoot independently re-implements the context-bound hashing rule
// (SHA-256 of proofData, with the 32-byte salt appended only when non-zero,
// followed by the length-prefixed context fields) from the specification
// rather than by calling the code under test, so the assertions pin behaviour.
func advContextRoot(data []byte, salt [32]byte, ctx ProofContext) string {
	var empty [32]byte
	buf := append([]byte{}, data...)
	if salt != empty {
		buf = append(buf, salt[:]...)
	}
	for _, f := range []string{ctx.Round, ctx.Tier, ctx.Commitment, ctx.Nonce} {
		var l [4]byte
		binary.BigEndian.PutUint32(l[:], uint32(len(f)))
		buf = append(buf, l[:]...)
		buf = append(buf, f...)
	}
	sum := sha256.Sum256(buf)
	return fmt.Sprintf("%x", sum)
}

// TestAdversarialProofContextReplay covers the AG-02 fix: the context-bound
// verifier rejects an exact replay of an already-accepted context, while the
// legacy stateless VerifyHashCommitment still accepts the same tuple twice
// (documented, unchanged behaviour).
func TestAdversarialProofContextReplay(t *testing.T) {
	var records []adversarialCase

	// A per-run unique nonce keeps the bounded seen-set from tripping a second
	// run of the same test in one process (-count=2).
	unique := fmt.Sprintf("run-%d", time.Now().UnixNano())
	data := []byte("context-bound-replay-fixture")
	salt := [32]byte{0x5C}
	ctx := ProofContext{Round: "42", Tier: "regional", Commitment: "commit-abc", Nonce: "nonce-" + unique}
	root := advContextRoot(data, salt, ctx)

	// 1. First use of the context is accepted.
	first, errFirst := VerifyHashCommitmentWithContext(ctx, root, data, salt)
	if !first || errFirst != nil {
		t.Fatalf("proof_context_replay: first use rejected: valid=%v err=%v", first, errFirst)
	}

	// 2. Exact replay of the same context is rejected.
	second, errSecond := VerifyHashCommitmentWithContext(ctx, root, data, salt)
	if second || errSecond == nil {
		t.Fatalf("proof_context_replay: replay was accepted: valid=%v err=%v", second, errSecond)
	}
	records = append(records, adversarialCase{
		Case:     "proof_context_replay_rejected",
		Expected: "first use accepted, exact same context rejected on replay",
		Actual:   fmt.Sprintf("first=%v (err=%q), replay=%v (err=%q)", first, errStr(errFirst), second, errStr(errSecond)),
		Verdict:  "pass_replay_rejected",
		Notes:    "VerifyHashCommitmentWithContext folds (Round,Tier,Commitment,Nonce) into the digest and keeps a bounded (4096, FIFO) per-process seen-set, so an accepted context cannot be replayed. The stateless VerifyHashCommitment is untouched.",
	})

	// 3. A different context is a different commitment: the old root no longer
	// verifies, and the context's own root does.
	other := ctx
	other.Nonce = "nonce-" + unique + "-b"
	otherRoot := advContextRoot(data, salt, other)
	if otherRoot == root {
		t.Fatalf("proof_context_replay: fixture error, distinct contexts produced equal roots")
	}
	okWrong, errWrong := VerifyHashCommitmentWithContext(other, root, data, salt)
	if okWrong || errWrong == nil {
		t.Fatalf("proof_context_replay: root for context A verified under context B: valid=%v err=%v", okWrong, errWrong)
	}
	okRight, errRight := VerifyHashCommitmentWithContext(other, otherRoot, data, salt)
	if !okRight || errRight != nil {
		t.Fatalf("proof_context_replay: distinct context with its own root rejected: valid=%v err=%v", okRight, errRight)
	}
	records = append(records, adversarialCase{
		Case:     "proof_context_cross_context_rejected",
		Expected: "a root bound to context A does not verify under context B; context B's own root does",
		Actual:   fmt.Sprintf("cross=%v (err=%q), own=%v (err=%q)", okWrong, errStr(errWrong), okRight, errStr(errRight)),
		Verdict:  "pass_context_bound",
		Notes:    "The context is part of the digest, so a proof/commitment is non-transferable across rounds/tiers/commitments/nonces.",
	})

	// 4. Legacy stateless function still accepts the identical tuple twice.
	legacyRoot := advRoot(data, salt)
	l1, e1 := VerifyHashCommitment(legacyRoot, data, salt)
	l2, e2 := VerifyHashCommitment(legacyRoot, data, salt)
	if !l1 || e1 != nil || !l2 || e2 != nil {
		t.Fatalf("proof_context_replay: legacy stateless function changed behaviour: first=%v/%v second=%v/%v", l1, e1, l2, e2)
	}
	records = append(records, adversarialCase{
		Case:     "legacy_stateless_still_accepts_twice",
		Expected: "accepted both times (documented: VerifyHashCommitment stays stateless)",
		Actual:   fmt.Sprintf("accepted both times: first=%v, second=%v", l1, l2),
		Verdict:  "accepted_as_documented",
		Notes:    "AG-02 is additive: VerifyHashCommitment/VerifyZKProof/Verifier.VerifyProof keep their stateless, replay-permitting behaviour so no existing caller breaks. Callers needing anti-replay opt into VerifyHashCommitmentWithContext.",
	})

	summary := map[string]int{}
	for _, r := range records {
		summary[r.Verdict]++
	}
	artifact := adversarialArtifact{
		Implementation: "sha256_hash_commitment_not_snark",
		GeneratedAt:    time.Now().UTC().Format(time.RFC3339),
		Package:        "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/proofs",
		Verifier:       "VerifyHashCommitmentWithContext (AG-02 replay guard) vs stateless VerifyHashCommitment",
		Cases:          records,
		Summary:        summary,
	}

	root2 := findRepoRoot(t)
	dir := filepath.Join(root2, "results", "go-live", "evidence", "adversarial-2026-12-26")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dir, err)
	}
	blob, err := json.MarshalIndent(artifact, "", "  ")
	if err != nil {
		t.Fatalf("json.MarshalIndent: %v", err)
	}
	blob = append(blob, '\n')
	out := filepath.Join(dir, "zk_context_adversarial.json")
	if err := os.WriteFile(out, blob, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", out, err)
	}
	t.Logf("context adversarial artifact written: %s (%d cases)", out, len(records))
}
