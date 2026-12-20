package main

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal/tpm"
)

// TestProvisionQuoteEnrollmentRequiresSharedStoreForCrossProcess checks the
// issuer fail-closed gate: a node with a remote orchestrator/router must not
// submit an XMSS quote unless the per-(nodeID, signature index) enrollment record
// can be written to the shared identity store.
func TestProvisionQuoteEnrollmentRequiresSharedStoreForCrossProcess(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureXMSS))
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", "")
	quote, err := tpm.GetVerifiedQuote("node-agent-provision-crossprocess")
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	conf := Config{OrchestratorURL: "https://orch.example"}
	err = provisionQuoteEnrollment(conf, quote)
	if err == nil {
		t.Fatalf("expected provisioning failure when cross-process but MOHAWK_TPM_IDENTITY_STATE_DIR is unset")
	}
	if !strings.Contains(err.Error(), "MOHAWK_TPM_IDENTITY_STATE_DIR") {
		t.Fatalf("expected shared-store error, got: %v", err)
	}
}

// TestProvisionQuoteEnrollmentLocalOnlyWithoutSharedStore checks that a
// local-only node can still rely on in-memory enrollment when no remote peer
// needs the shared record.
func TestProvisionQuoteEnrollmentLocalOnlyWithoutSharedStore(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureXMSS))
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", "")
	quote, err := tpm.GetVerifiedQuote("node-agent-provision-local")
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	if err := provisionQuoteEnrollment(Config{}, quote); err != nil {
		t.Fatalf("local-only provisioning without a shared store should be allowed: %v", err)
	}
}

// TestProvisionQuoteEnrollmentWritesSharedRecord checks the issuer boundary
// writes the enrollment record to the shared store so a separate verifier can
// read it.
func TestProvisionQuoteEnrollmentWritesSharedRecord(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureXMSS))
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", "")
	quote, err := tpm.GetVerifiedQuote("node-agent-provision-shared")
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	sharedDir := t.TempDir()
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", sharedDir)
	conf := Config{OrchestratorURL: "https://orch.example"}
	if err := provisionQuoteEnrollment(conf, quote); err != nil {
		t.Fatalf("provision quote enrollment: %v", err)
	}
	var envelope tpm.QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		t.Fatalf("decode quote: %v", err)
	}
	path := filepath.Join(sharedDir, hex.EncodeToString([]byte(envelope.NodeID))+"-"+strconv.FormatUint(envelope.SignatureIndex, 10)+".identity")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected enrollment record at %s: %v", path, err)
	}
}

// TestProvisionQuoteEnrollmentIgnoresRSAQuotes checks that RSA quotes do not
// require enrollment provisioning, so a cross-process RSA node without a shared
// identity store still starts.
func TestProvisionQuoteEnrollmentIgnoresRSAQuotes(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(tpm.AttestationSignatureRSA))
	t.Setenv("MOHAWK_TPM_IDENTITY_STATE_DIR", "")
	quote, err := tpm.GetVerifiedQuote("node-agent-provision-rsa")
	if err != nil {
		t.Fatalf("generate rsa quote: %v", err)
	}
	conf := Config{OrchestratorURL: "https://orch.example"}
	if err := provisionQuoteEnrollment(conf, quote); err != nil {
		t.Fatalf("RSA quote should not require enrollment provisioning: %v", err)
	}
}
