package tpm

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCrossProcessEnrollmentProvisioning simulates process A issuing and
// enrolling a quote for node X and process B (a fresh process with empty
// in-memory enrollment) verifying it from the shared identity store. Process A
// generates the quote with the shared directory unset, then provisions the
// record at the cross-process boundary; Process B must succeed from disk alone.
func TestCrossProcessEnrollmentProvisioning(t *testing.T) {
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir()
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	nodeID := "crossprocess-node-x"

	// Process A: issue with in-memory-only enrollment, then provision the
	// per-(nodeID, signature index) record to the shared store at the boundary.
	runCrossProcessHelper(t, "issue", crossProcessEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID, true))

	quote := readCrossProcessQuote(t, quotePath)
	if !crossProcessEnrollmentExists(t, sharedDir, quote) {
		t.Fatalf("expected issuer to provision the enrollment record for %s in %s", nodeID, sharedDir)
	}

	// Process B: fresh process, no in-memory enrollment, same shared store.
	runCrossProcessHelper(t, "verify", crossProcessVerifyEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID))
}

// TestCrossProcessEnrollmentFailsClosedWithoutProvisioning is the negative:
// when the issuer does not provision the record, a fresh verifier must fail
// closed instead of accepting the quote.
func TestCrossProcessEnrollmentFailsClosedWithoutProvisioning(t *testing.T) {
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir() // intentionally empty: the issuer did not provision
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	nodeID := "crossprocess-node-y"

	// Process A: issue without provisioning (shared dir unset at issuance and
	// no explicit boundary provisioning).
	runCrossProcessHelper(t, "issue", crossProcessEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID, false))

	if entries, err := os.ReadDir(sharedDir); err != nil || len(entries) != 0 {
		t.Fatalf("expected empty shared identity store before verification, got %v (err=%v)", entries, err)
	}

	// Process B: fresh verifier with the shared store must fail closed.
	out, err := runCrossProcessHelperOutput(t, "verify", crossProcessVerifyEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID))
	if err == nil {
		t.Fatalf("expected verification to fail without provisioning, got success")
	}
	if !strings.Contains(out, "no enrollment record") {
		t.Fatalf("expected missing-enrollment failure, got output: %s", out)
	}
}

// TestCrossProcessEnrollmentUnsharedStoreFailsClosed covers the deployment
// residual where the verifier is not actually sharing the issuer's store. The
// same quote must verify from the issuer's directory (positive control, so the
// negatives are meaningful), but must fail closed when the verifier is pointed
// at a different empty directory or has the directory unset: a verifier that
// is not sharing the issuer's store must not fall back to the quote or to
// in-memory enrollment.
func TestCrossProcessEnrollmentUnsharedStoreFailsClosed(t *testing.T) {
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	issuerDir := t.TempDir()
	unsharedDir := t.TempDir() // the verifier's own store: empty, not the issuer's
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	nodeID := "crossprocess-node-unshared"

	// Issuer issues with the store unset, then provisions the record to the
	// issuer's store at the cross-process boundary (the node-agent wiring).
	runCrossProcessHelper(t, "issue", crossProcessEnv(caCert, caKey, seed, issuerDir, quotePath, nodeID, true))

	quote := readCrossProcessQuote(t, quotePath)
	if !crossProcessEnrollmentExists(t, issuerDir, quote) {
		t.Fatalf("expected issuer to provision the enrollment record for %s in %s", nodeID, issuerDir)
	}

	// Positive control: the same quote verifies from the issuer's store.
	runCrossProcessHelper(t, "verify", crossProcessVerifyEnv(caCert, caKey, seed, issuerDir, quotePath, nodeID))

	// Unshared store: the verifier has its own empty directory, so the record
	// the issuer wrote is not visible to it.
	if out, err := runCrossProcessHelperOutput(t, "verify", crossProcessVerifyEnv(caCert, caKey, seed, unsharedDir, quotePath, nodeID)); err == nil {
		t.Fatalf("expected verification to fail against an unshared store, got success\n%s", out)
	} else if !strings.Contains(out, "no enrollment record") {
		t.Fatalf("expected missing-enrollment failure, got output: %s", out)
	}

	// Absent store: MOHAWK_TPM_IDENTITY_STATE_DIR is unset, so the verifier has
	// in-memory enrollment only and must still fail closed.
	absentEnv := removeEnvVar(crossProcessVerifyEnv(caCert, caKey, seed, issuerDir, quotePath, nodeID), "MOHAWK_TPM_IDENTITY_STATE_DIR")
	if out, err := runCrossProcessHelperOutput(t, "verify", absentEnv); err == nil {
		t.Fatalf("expected verification to fail with the identity state dir unset, got success\n%s", out)
	} else if !strings.Contains(out, "no enrollment record") {
		t.Fatalf("expected missing-enrollment failure, got output: %s", out)
	}
}

// TestCrossProcessVerifierGateDoesNotSelfProvision proves the verifier-side
// gate is read-only: an enrollment that exists for the real (nodeID, index) does
// not let a substituted XMSS public-key/signature pair through. This is the
// #556 substitution attack; provisioning must come from the issuer, not the
// verifier, or this acceptance would return.
func TestCrossProcessVerifierGateDoesNotSelfProvision(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	victim := mustXMSSAttestor(t, "crossprocess-gate-victim")
	attacker := mustXMSSAttestor(t, "crossprocess-gate-attacker")

	realQuote, err := GetVerifiedQuote(victim.nodeID)
	if err != nil {
		t.Fatalf("generate victim quote: %v", err)
	}
	real := decodeTestQuote(t, realQuote)

	// Attacker keeps the victim's certificate and signature index but signs with
	// its own XMSS key. The enrollment for the victim's index exists, so a
	// verifier that copied the record from the quote would accept this.
	attackEnv := QuoteEnvelope{
		NodeID:          real.NodeID,
		PCRDigest:       real.PCRDigest,
		IssuedAt:        real.IssuedAt,
		ExpiresAt:       real.ExpiresAt,
		SignatureAlgo:   real.SignatureAlgo,
		HashSigKeyID:    real.HashSigKeyID,
		CertFingerprint: real.CertFingerprint,
		SignatureIndex:  real.SignatureIndex,
		CertificatePEM:  real.CertificatePEM,
	}
	attackerPub := buildHashSigPublicKey(attacker.hashSeed, real.SignatureIndex)
	swapped := craftXMSSQuote(t, attacker, attackEnv, attackerPub, false)

	if err := CheckEnrollmentProvisioned(realQuote); err != nil {
		t.Fatalf("real quote should satisfy the read-only enrollment gate: %v", err)
	}
	// The swapped quote passes the enrollment *existence* gate (the real index
	// is enrolled) but must still fail the enrolled-identity binding in Verify.
	if err := CheckEnrollmentProvisioned(swapped); err != nil {
		t.Fatalf("swapped quote unexpectedly failed the read-only gate: %v", err)
	}
	if err := Verify(victim.nodeID, swapped); err == nil {
		t.Fatalf("expected Verify to reject the substituted XMSS public key")
	} else if !strings.Contains(err.Error(), "public key id") {
		t.Fatalf("expected enrolled-pubkey binding rejection, got: %v", err)
	}
}

// TestCrossProcessHelper is the child-process entry point. The parent tests
// re-exec this test binary with CROSS_PROCESS_HELPER_MODE set; when run directly
// it skips so `go test ./...` stays clean.
func TestCrossProcessHelper(t *testing.T) {
	mode := os.Getenv("CROSS_PROCESS_HELPER_MODE")
	if mode == "" {
		t.Skip("cross-process helper: invoked only by the cross-process tests")
	}
	switch mode {
	case "issue":
		nodeID := os.Getenv("CROSS_PROCESS_NODE_ID")
		sharedDir := os.Getenv("CROSS_PROCESS_SHARED_DIR")
		// Generate with the shared directory unset so the quote starts with
		// in-memory-only enrollment. The issuer must provision explicitly at the
		// boundary; this is the wiring the node-agent performs before submitting
		// or publishing the quote.
		os.Unsetenv("MOHAWK_TPM_IDENTITY_STATE_DIR")
		quote, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("issue quote: %v", err)
		}
		if os.Getenv("CROSS_PROCESS_PROVISION") == "1" {
			if err := os.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", sharedDir); err != nil {
				t.Fatalf("set identity state dir: %v", err)
			}
			if err := ProvisionEnrollmentFromQuote(quote); err != nil {
				t.Fatalf("provision enrollment: %v", err)
			}
		}
		if err := os.WriteFile(os.Getenv("CROSS_PROCESS_QUOTE_OUT"), quote, 0o600); err != nil {
			t.Fatalf("write quote: %v", err)
		}
	case "verify":
		nodeID := os.Getenv("CROSS_PROCESS_NODE_ID")
		quote, err := os.ReadFile(os.Getenv("CROSS_PROCESS_QUOTE_OUT"))
		if err != nil {
			t.Fatalf("read quote: %v", err)
		}
		// Prove the verifier is not relying on an in-memory record: it must read
		// the shared store that the issuer wrote.
		var envelope QuoteEnvelope
		if err := json.Unmarshal(quote, &envelope); err != nil {
			t.Fatalf("decode quote: %v", err)
		}
		if inMemoryEnrollmentExists(envelope.NodeID, envelope.SignatureIndex) {
			t.Fatalf("verifier unexpectedly has an in-memory enrollment for %s index %d", envelope.NodeID, envelope.SignatureIndex)
		}
		if err := Verify(nodeID, quote); err != nil {
			t.Fatalf("verify quote: %v", err)
		}
	default:
		t.Fatalf("unknown cross-process helper mode %q", mode)
	}
}

func crossProcessEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID string, provision bool) []string {
	env := os.Environ()
	env = removeEnvVar(env, "MOHAWK_TPM_IDENTITY_STATE_DIR")
	env = append(env,
		"MOHAWK_TPM_CA_CERT_FILE="+caCert,
		"MOHAWK_TPM_CA_KEY_FILE="+caKey,
		"MOHAWK_TPM_HASHSIG_SEED_FILE="+seed,
		"MOHAWK_TPM_IDENTITY_SIG_MODE="+string(AttestationSignatureXMSS),
		"CROSS_PROCESS_HELPER_MODE=issue",
		"CROSS_PROCESS_NODE_ID="+nodeID,
		"CROSS_PROCESS_SHARED_DIR="+sharedDir,
		"CROSS_PROCESS_QUOTE_OUT="+quotePath,
	)
	if provision {
		env = append(env, "CROSS_PROCESS_PROVISION=1")
	} else {
		env = append(env, "CROSS_PROCESS_PROVISION=0")
	}
	return env
}

func crossProcessVerifyEnv(caCert, caKey, seed, sharedDir, quotePath, nodeID string) []string {
	env := os.Environ()
	env = removeEnvVar(env, "MOHAWK_TPM_IDENTITY_STATE_DIR")
	env = append(env,
		"MOHAWK_TPM_CA_CERT_FILE="+caCert,
		"MOHAWK_TPM_CA_KEY_FILE="+caKey,
		"MOHAWK_TPM_HASHSIG_SEED_FILE="+seed,
		"MOHAWK_TPM_IDENTITY_SIG_MODE="+string(AttestationSignatureXMSS),
		"MOHAWK_TPM_IDENTITY_STATE_DIR="+sharedDir,
		"CROSS_PROCESS_HELPER_MODE=verify",
		"CROSS_PROCESS_NODE_ID="+nodeID,
		"CROSS_PROCESS_QUOTE_OUT="+quotePath,
	)
	return env
}

func runCrossProcessHelper(t *testing.T, mode string, env []string) string {
	t.Helper()
	out, err := runCrossProcessHelperOutput(t, mode, env)
	if err != nil {
		t.Fatalf("cross-process helper %s failed: %v\n%s", mode, err, out)
	}
	return out
}

func runCrossProcessHelperOutput(t *testing.T, mode string, env []string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessHelper$", "-test.v")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeCrossProcessCA(t *testing.T) (string, string) {
	t.Helper()
	ca, err := newAuthority("Cross-Process Enrollment Test CA")
	if err != nil {
		t.Fatalf("create test CA: %v", err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.pem")
	keyPath := filepath.Join(dir, "ca-key.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.cert.Raw})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(ca.key)})
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatalf("write CA cert: %v", err)
	}
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatalf("write CA key: %v", err)
	}
	return certPath, keyPath
}

func writeCrossProcessSeed(t *testing.T) string {
	t.Helper()
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		t.Fatalf("generate hash-sig seed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "hash-seed.hex")
	if err := os.WriteFile(path, []byte(hex.EncodeToString(seed)), 0o600); err != nil {
		t.Fatalf("write hash-sig seed: %v", err)
	}
	return path
}

func readCrossProcessQuote(t *testing.T, path string) []byte {
	t.Helper()
	quote, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read issued quote: %v", err)
	}
	return quote
}

func crossProcessEnrollmentExists(t *testing.T, dir string, quote []byte) bool {
	t.Helper()
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		t.Fatalf("decode issued quote: %v", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.identity", hex.EncodeToString([]byte(envelope.NodeID)), envelope.SignatureIndex))
	_, err := os.Stat(path)
	return err == nil
}

func removeEnvVar(env []string, key string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// inMemoryEnrollmentExists reports whether the process-local enrollment registry
// (not the shared identity store) contains the record. The cross-process verifier
// uses it to prove it is reading the issuer's shared store rather than a copy of
// the issuer's memory.
func inMemoryEnrollmentExists(nodeID string, signatureIndex uint64) bool {
	enrollmentMu.Lock()
	defer enrollmentMu.Unlock()
	_, ok := enrollments[nodeID][signatureIndex]
	return ok
}
