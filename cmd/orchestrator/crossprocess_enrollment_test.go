package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal/tpm"
)

var orchestratorWorkersStartOnce sync.Once

func startOrchestratorWorkersOnce(t *testing.T) {
	t.Helper()
	orchestratorWorkersStartOnce.Do(func() { StartAttestationWorkers(1) })
}

// TestOrchestratorCrossProcessEnrollmentProvisioning simulates process A (the
// node issuer) provisioning a quote for node X to the shared identity store and
// process B (this orchestrator, with no in-memory enrollment for the quote)
// verifying it through an attestation worker job.
func TestOrchestratorCrossProcessEnrollmentProvisioning(t *testing.T) {
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir()
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	nodeID := "orchestrator-crossprocess-node-x"

	issueCrossProcessQuote(t, caCert, caKey, seed, sharedDir, quotePath, nodeID, true)

	quote, err := os.ReadFile(quotePath)
	if err != nil {
		t.Fatalf("read issued quote: %v", err)
	}
	t.Setenv("MOHAWK_TPM_CA_CERT_FILE", caCert)
	t.Setenv("MOHAWK_TPM_CA_KEY_FILE", caKey)
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", sharedDir)
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureXMSS))

	startOrchestratorWorkersOnce(t)
	body, err := json.Marshal(map[string]any{"node_id": nodeID, "quote": quote})
	if err != nil {
		t.Fatalf("marshal attestation request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/attest", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	(&Server{}).HandleAttest(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("attest status=%d body=%s, want 200 for a provisioned cross-process quote", rec.Code, rec.Body.String())
	}
}

// TestOrchestratorCrossProcessFailsClosedWithoutProvisioning is the negative:
// an issuer that did not provision the per-(nodeID, signature index) enrollment
// must be rejected by the orchestrator worker with 403.
func TestOrchestratorCrossProcessFailsClosedWithoutProvisioning(t *testing.T) {
	caCert, caKey := writeCrossProcessCA(t)
	seed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir() // intentionally empty: the issuer did not provision
	quotePath := filepath.Join(t.TempDir(), "quote.json")
	nodeID := "orchestrator-crossprocess-node-y"

	issueCrossProcessQuote(t, caCert, caKey, seed, sharedDir, quotePath, nodeID, false)

	quote, err := os.ReadFile(quotePath)
	if err != nil {
		t.Fatalf("read issued quote: %v", err)
	}
	t.Setenv("MOHAWK_TPM_CA_CERT_FILE", caCert)
	t.Setenv("MOHAWK_TPM_CA_KEY_FILE", caKey)
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", sharedDir)
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureXMSS))

	startOrchestratorWorkersOnce(t)
	body, err := json.Marshal(map[string]any{"node_id": nodeID, "quote": quote})
	if err != nil {
		t.Fatalf("marshal attestation request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/attest", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	(&Server{}).HandleAttest(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("attest status=%d body=%s, want 403 without a provisioned enrollment", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "attestation failed") {
		t.Fatalf("expected attestation failure response, got: %s", rec.Body.String())
	}
}

// TestCrossProcessIssuerHelper is the child-process entry point used by the
// cross-process tests above. It issues a quote with the shared directory unset
// (in-memory-only enrollment) and, when requested, provisions the per-index
// record to the shared store before writing the quote.
func TestCrossProcessIssuerHelper(t *testing.T) {
	mode := os.Getenv("CROSS_PROCESS_HELPER_MODE")
	if mode == "" {
		t.Skip("cross-process helper: invoked only by the cross-process tests")
	}
	if mode != "issue" {
		t.Fatalf("unexpected cross-process helper mode %q", mode)
	}
	nodeID := os.Getenv("CROSS_PROCESS_NODE_ID")
	sharedDir := os.Getenv("CROSS_PROCESS_SHARED_DIR")
	os.Unsetenv("MOHAWK_TPM_IDENTITY_STATE_DIR")
	quote, err := tpm.GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("issue quote: %v", err)
	}
	if os.Getenv("CROSS_PROCESS_PROVISION") == "1" {
		if err := os.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", sharedDir); err != nil {
			t.Fatalf("set identity state dir: %v", err)
		}
		if err := tpm.ProvisionEnrollmentFromQuote(quote); err != nil {
			t.Fatalf("provision enrollment: %v", err)
		}
	}
	if err := os.WriteFile(os.Getenv("CROSS_PROCESS_QUOTE_OUT"), quote, 0o600); err != nil {
		t.Fatalf("write quote: %v", err)
	}
}

func issueCrossProcessQuote(t *testing.T, caCert, caKey, seed, sharedDir, quoteOut, nodeID string, provision bool) {
	t.Helper()
	env := os.Environ()
	env = removeEnvVar(env, "MOHAWK_TPM_IDENTITY_STATE_DIR")
	env = append(env,
		"MOHAWK_TPM_CA_CERT_FILE="+caCert,
		"MOHAWK_TPM_CA_KEY_FILE="+caKey,
		"MOHAWK_TPM_HASHSIG_SEED_FILE="+seed,
		"MOHAWK_TPM_IDENTITY_SIG_MODE="+string(tpm.AttestationSignatureXMSS),
		"CROSS_PROCESS_HELPER_MODE=issue",
		"CROSS_PROCESS_NODE_ID="+nodeID,
		"CROSS_PROCESS_SHARED_DIR="+sharedDir,
		"CROSS_PROCESS_QUOTE_OUT="+quoteOut,
	)
	if provision {
		env = append(env, "CROSS_PROCESS_PROVISION=1")
	} else {
		env = append(env, "CROSS_PROCESS_PROVISION=0")
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrossProcessIssuerHelper$", "-test.v")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("issuer helper failed: %v\n%s", err, out)
	}
}

func writeCrossProcessCA(t *testing.T) (string, string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		t.Fatalf("generate CA key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "Cross-Process Orchestrator Test CA"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().Add(time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create CA certificate: %v", err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "ca.pem")
	keyPath := filepath.Join(dir, "ca-key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("write CA cert: %v", err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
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
