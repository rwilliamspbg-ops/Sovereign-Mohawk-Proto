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

// Correspondence tests for the default XMSS enrollment/verify path.
//
// Scope: these tests pin the Go runtime behaviour that a CORRESPONDENCE_XMSS.md
// document describes. They are empirical, black-box-ish tests over the real
// quote/verify code path; they add no formal claim and do not touch Lean.
//
// The guards under test are:
//   - the issuer-side per-(nodeID, signature index) enrollment written by
//     GenerateQuote (identity.go enrollIdentity) and provisioned at a
//     cross-process boundary (ProvisionEnrollmentFromQuote);
//   - the verifier-side read-only gate CheckEnrollmentProvisioned and the
//     enrolled-identity binding verifyEnrolledIdentity inside Verify.
//
// Every negative case below is constructed to be cryptographically valid under
// its own key, so a rejection can only come from an enrollment/identity guard.

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// decodeHexSeedFile reads a 32-byte hex-encoded hash-sig seed from path.
func decodeHexSeedFile(t *testing.T, path string) [32]byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read hash-sig seed %q: %v", path, err)
	}
	seedBytes, err := hex.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatalf("decode hash-sig seed %q: %v", path, err)
	}
	if len(seedBytes) != 32 {
		t.Fatalf("hash-sig seed %q is %d bytes, want 32", path, len(seedBytes))
	}
	var seed [32]byte
	copy(seed[:], seedBytes)
	return seed
}

// writeXMSSNodeIdentity mints a leaf certificate (CN and DNS SAN = nodeID) signed
// by the test CA, plus its RSA key, and returns the PEM paths used by
// MOHAWK_TPM_CERT_FILE / MOHAWK_TPM_KEY_FILE. The leaf is stable across a
// simulated restart, unlike a freshly generated in-memory attestor key.
func writeXMSSNodeIdentity(t *testing.T, caCertPath, caKeyPath, nodeID string) (string, string) {
	t.Helper()
	ca, err := loadAuthorityFromFiles(caCertPath, caKeyPath)
	if err != nil {
		t.Fatalf("load test CA: %v", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate node key: %v", err)
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject: pkix.Name{
			CommonName:   nodeID,
			Organization: []string{"Sovereign-Mohawk Nodes"},
		},
		DNSNames:    []string{nodeID},
		NotBefore:   now.Add(-time.Minute),
		NotAfter:    now.Add(12 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatalf("create node certificate: %v", err)
	}
	dir := t.TempDir()
	certPath := filepath.Join(dir, "leaf.pem")
	keyPath := filepath.Join(dir, "leaf-key.pem")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("write node certificate: %v", err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}), 0o600); err != nil {
		t.Fatalf("write node key: %v", err)
	}
	return certPath, keyPath
}

// enrollmentRecordPath returns the durable enrollment file name used by
// lookupIdentityEnrollment/writeEnrollmentRecord for a (nodeID, index).
func enrollmentRecordPath(dir, nodeID string, signatureIndex uint64) string {
	return filepath.Join(dir, fmt.Sprintf("%s-%d.identity", hex.EncodeToString([]byte(nodeID)), signatureIndex))
}

// TestXMSSEnrollmentRecordMatchesQuote pins the durable enrollment artifact that
// a separate verifier process reads: every binding field in the .identity record
// equals the corresponding field of the quote issued for that (nodeID, index),
// and the record's public key identifier equals the hash of the quote's public
// key. This is the cross-host evidence Stream C relies on.
func TestXMSSEnrollmentRecordMatchesQuote(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	stateDir := t.TempDir()
	t.Setenv(identityStateDirEnv, stateDir)

	nodeID := "xsms-enrollment-record"
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	env := decodeTestQuote(t, quote)

	rec, ok := lookupIdentityEnrollment(nodeID, env.SignatureIndex)
	if !ok {
		t.Fatalf("no in-memory/durable enrollment for %s index %d after issuance", nodeID, env.SignatureIndex)
	}
	raw, err := os.ReadFile(enrollmentRecordPath(stateDir, nodeID, env.SignatureIndex))
	if err != nil {
		t.Fatalf("read durable enrollment record: %v", err)
	}
	var persisted identityEnrollment
	if err := json.Unmarshal(raw, &persisted); err != nil {
		t.Fatalf("parse durable enrollment record: %v", err)
	}

	if persisted.NodeID != env.NodeID {
		t.Errorf("record node_id = %q, quote node_id = %q", persisted.NodeID, env.NodeID)
	}
	if persisted.SignatureIndex != env.SignatureIndex {
		t.Errorf("record signature_index = %d, quote signature_index = %d", persisted.SignatureIndex, env.SignatureIndex)
	}
	if persisted.HashSigPubKeyID != env.HashSigPubKeyID {
		t.Errorf("record hash_sig_pubkey_id = %s, quote = %s", persisted.HashSigPubKeyID, env.HashSigPubKeyID)
	}
	if persisted.HashSigKeyID != env.HashSigKeyID {
		t.Errorf("record hash_sig_key_id = %q, quote = %q", persisted.HashSigKeyID, env.HashSigKeyID)
	}
	if persisted.CertFingerprint != env.CertFingerprint {
		t.Errorf("record cert_fingerprint = %s, quote = %s", persisted.CertFingerprint, env.CertFingerprint)
	}
	if got, want := hashSigPubKeyID(env.HashSigPublic), env.HashSigPubKeyID; got != want {
		t.Errorf("quote hash_sig_public hashes to %s, hash_sig_pubkey_id = %s", got, want)
	}
	if persisted.EnrolledAt.IsZero() {
		t.Errorf("record enrolled_at is zero")
	} else if persisted.EnrolledAt.Before(env.IssuedAt.Add(-time.Minute)) {
		t.Errorf("record enrolled_at %s precedes quote issued_at %s", persisted.EnrolledAt, env.IssuedAt)
	}
	// The record must equal the in-memory record for the same (node, index).
	if persisted.NodeID != rec.NodeID || persisted.SignatureIndex != rec.SignatureIndex ||
		persisted.HashSigPubKeyID != rec.HashSigPubKeyID || persisted.CertFingerprint != rec.CertFingerprint {
		t.Errorf("durable record %+v differs from in-memory record %+v", persisted, rec)
	}
}

// TestXMSSReplayedAndStaleIndexRejected pins the replay/stale controls: a quote
// already verified, and an older index verified after a newer one, are both
// rejected; a forward sequence verifies; an expired quote carrying a valid
// signature and a real enrollment is rejected on expiry.
func TestXMSSReplayedAndStaleIndexRejected(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))

	t.Run("replayed quote is rejected", func(t *testing.T) {
		nodeID := "xsms-replay-exact"
		first, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate first quote: %v", err)
		}
		second, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate second quote: %v", err)
		}
		if err := Verify(nodeID, first); err != nil {
			t.Fatalf("verify first quote: %v", err)
		}
		if err := Verify(nodeID, second); err != nil {
			t.Fatalf("verify second quote: %v", err)
		}
		if err := Verify(nodeID, second); err == nil || !strings.Contains(err.Error(), "replay index") {
			t.Fatalf("expected replay-index rejection for a repeated quote, got %v", err)
		}
	})

	t.Run("stale lower index after a newer one is rejected", func(t *testing.T) {
		nodeID := "xsms-replay-stale"
		older, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate older quote: %v", err)
		}
		newer, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate newer quote: %v", err)
		}
		if newerStale := decodeTestQuote(t, newer); newerStale.SignatureIndex != decodeTestQuote(t, older).SignatureIndex+1 {
			t.Fatalf("newer quote index %d is not older index + 1", newerStale.SignatureIndex)
		}
		if err := Verify(nodeID, older); err != nil {
			t.Fatalf("verify older quote: %v", err)
		}
		if err := Verify(nodeID, newer); err != nil {
			t.Fatalf("verify newer quote: %v", err)
		}
		// The older quote is genuine and well-formed, but its index is not ahead
		// of the newest verified index.
		if err := Verify(nodeID, older); err == nil || !strings.Contains(err.Error(), "replay index") {
			t.Fatalf("expected stale-index rejection, got %v", err)
		}
	})

	t.Run("forward sequence verifies in order", func(t *testing.T) {
		nodeID := "xsms-replay-forward"
		for i := uint64(0); i < 3; i++ {
			quote, err := GetVerifiedQuote(nodeID)
			if err != nil {
				t.Fatalf("generate quote %d: %v", i, err)
			}
			if got := decodeTestQuote(t, quote).SignatureIndex; got != i {
				t.Fatalf("quote %d has index %d, want %d", i, got, i)
			}
			if err := Verify(nodeID, quote); err != nil {
				t.Fatalf("verify quote %d: %v", i, err)
			}
		}
	})

	t.Run("expired quote with valid signature and enrollment is rejected", func(t *testing.T) {
		nodeID := "xsms-expired"
		att := mustXMSSAttestor(t, nodeID)
		valid, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate quote: %v", err)
		}
		env := decodeTestQuote(t, valid)
		if env.ExpiresAt.IsZero() {
			t.Fatalf("quote has no expiry")
		}
		env.ExpiresAt = time.Now().UTC().Add(-time.Minute)
		expired := craftXMSSQuote(t, att, env, nil, false)

		// Positive control: the re-signed payload is well-formed and the
		// substitution is only the expiry, so the rejection must not be a
		// missing-enrollment or signature failure.
		if err := CheckEnrollmentProvisioned(expired); err != nil {
			t.Fatalf("expired quote should carry an enrollment: %v", err)
		}
		if err := Verify(nodeID, expired); err == nil || !strings.Contains(err.Error(), "expired") {
			t.Fatalf("expected expiry rejection, got %v", err)
		}
	})
}

// TestXMSSSubstitutedKeyAndSignatureRejected pins the substituted XMSS
// public-key+signature control: an attacker-signed pair at the victim's exact
// (nodeID, index) with the victim's certificate is rejected. With the real
// enrollment present the rejection is the enrolled-identity binding; with the
// enrollment removed it is the existence gate. Both quotes are cryptographically
// valid under their own key.
func TestXMSSSubstitutedKeyAndSignatureRejected(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	t.Setenv(identityStateDirEnv, t.TempDir())

	victim := mustXMSSAttestor(t, "xsms-swap-victim")
	attacker := mustXMSSAttestor(t, "xsms-swap-attacker")

	realQuote, err := GetVerifiedQuote(victim.nodeID)
	if err != nil {
		t.Fatalf("generate victim quote: %v", err)
	}
	real := decodeTestQuote(t, realQuote)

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
	// The attacker signs the victim's payload with its own per-index key.
	attackerPub := buildHashSigPublicKey(attacker.hashSeed, real.SignatureIndex)
	swapped := craftXMSSQuote(t, attacker, attackEnv, attackerPub, false)

	// Positive control: the substituted pair is self-consistent and verifies
	// under its own key, so only the enrollment binding can reject it.
	parsed := decodeTestQuote(t, swapped)
	payload, err := parsed.payloadDigest()
	if err != nil {
		t.Fatalf("payload digest: %v", err)
	}
	if err := verifyStatefulHashSignature(payload, parsed.Signature, parsed.HashSigPublic); err != nil {
		t.Fatalf("substituted signature should verify under the substituted key: %v", err)
	}

	// Gate 1: the enrollment for the victim's index exists (and the read-only
	// gate passes), so the quote is not rejected for being unenrolled.
	if err := CheckEnrollmentProvisioned(swapped); err != nil {
		t.Fatalf("swapped quote unexpectedly failed the read-only enrollment gate: %v", err)
	}
	if err := Verify(victim.nodeID, swapped); err == nil {
		t.Fatalf("expected Verify to reject the substituted XMSS public key/signature")
	} else if !strings.Contains(err.Error(), "enrollment public key id") {
		t.Fatalf("expected enrolled-pubkey binding rejection, got: %v", err)
	}

	// Gate 2: remove the victim's enrollment from memory and the durable store;
	// the same substituted pair is now rejected by the existence gate instead.
	forgetEnrollments(t, victim.nodeID)
	if err := os.Remove(enrollmentRecordPath(os.Getenv(identityStateDirEnv), victim.nodeID, real.SignatureIndex)); err != nil {
		t.Fatalf("remove durable enrollment record: %v", err)
	}
	if err := CheckEnrollmentProvisioned(swapped); !errors.Is(err, ErrEnrollmentNotProvisioned) {
		t.Fatalf("expected ErrEnrollmentNotProvisioned after removing the enrollment, got %v", err)
	}
	if err := Verify(victim.nodeID, swapped); err == nil || !strings.Contains(err.Error(), "no enrollment record") {
		t.Fatalf("expected missing-enrollment rejection, got %v", err)
	}
}

// TestXMSSRSAInXMSSModeRejected pins mode confusion: a quote labelled XMSS that
// carries an RSA-PSS signature by the certificate key is rejected, and an
// XMSS-signed quote labelled RSA is rejected. Each case is constructed so the
// other primitive genuinely verifies over the same payload, so the rejection is
// the mode/label binding, not a malformed input.
func TestXMSSRSAInXMSSModeRejected(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	victim := mustXMSSAttestor(t, "xsms-mode-confusion")
	quote, err := GetVerifiedQuote(victim.nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	env := decodeTestQuote(t, quote)
	if _, ok := victim.leafCert.PublicKey.(*rsa.PublicKey); !ok {
		t.Fatalf("test certificate is not RSA, cannot build the RSA-mode control")
	}

	t.Run("rsa-PSS signature labelled xmss is rejected", func(t *testing.T) {
		payload, err := env.payloadDigest()
		if err != nil {
			t.Fatalf("payload digest: %v", err)
		}
		rsaSig, err := rsa.SignPSS(rand.Reader, victim.key, crypto.SHA256, payload, nil)
		if err != nil {
			t.Fatalf("sign RSA-PSS control: %v", err)
		}
		// The RSA signature is genuine over the exact signed payload.
		pub, ok := victim.leafCert.PublicKey.(*rsa.PublicKey)
		if !ok {
			t.Fatalf("test certificate is not RSA")
		}
		if err := rsa.VerifyPSS(pub, crypto.SHA256, payload, rsaSig, nil); err != nil {
			t.Fatalf("control RSA-PSS signature should verify: %v", err)
		}
		labelled := env
		labelled.Signature = rsaSig // HashSigPublic/PubKeyID stay the real XMSS values
		labelledQuote, err := json.Marshal(labelled)
		if err != nil {
			t.Fatalf("marshal mode-confusion quote: %v", err)
		}

		if err := Verify(victim.nodeID, labelledQuote); err == nil {
			t.Fatalf("expected rejection of an RSA-PSS signature in XMSS mode")
		} else if !strings.Contains(err.Error(), "xmss verification failed") {
			t.Fatalf("expected XMSS-mode rejection, got: %v", err)
		}
	})

	t.Run("xmss signature labelled rsa is rejected", func(t *testing.T) {
		labelled := env
		labelled.SignatureAlgo = string(AttestationSignatureRSA)
		// Re-sign the RSA-labelled payload with the XMSS one-time key for the
		// same index so the XMSS primitive genuinely covers the payload.
		payload, err := labelled.payloadDigest()
		if err != nil {
			t.Fatalf("payload digest: %v", err)
		}
		publicKey := buildHashSigPublicKey(victim.hashSeed, labelled.SignatureIndex)
		signature, err := signStatefulHashDigestWithPublicKey(victim.hashSeed, labelled.SignatureIndex, payload, publicKey)
		if err != nil {
			t.Fatalf("sign XMSS control: %v", err)
		}
		labelled.HashSigPublic = publicKey
		labelled.HashSigPubKeyID = hashSigPubKeyID(publicKey)
		labelled.Signature = signature
		labelledQuote, err := json.Marshal(labelled)
		if err != nil {
			t.Fatalf("marshal mode-confusion quote: %v", err)
		}

		// The XMSS signature is genuine under the XMSS key for this payload.
		if err := verifyStatefulHashSignature(payload, signature, publicKey); err != nil {
			t.Fatalf("control XMSS signature should verify under its own key: %v", err)
		}
		if err := Verify(victim.nodeID, labelledQuote); err == nil {
			t.Fatalf("expected rejection of an XMSS signature labelled RSA")
		} else if !strings.Contains(err.Error(), "rsa-pss verification failed") {
			t.Fatalf("expected RSA-mode rejection, got: %v", err)
		}
	})
}

// TestXMSSPerIndexPublicKeyValueBinding pins the ephemeral per-index public key:
// distinct indexes derive distinct keys, an index-0 signature does not verify
// under index-1's key, and a quote relabeled to the next index (carrying the
// next index's enrolled key but the previous index's signature) is rejected.
func TestXMSSPerIndexPublicKeyValueBinding(t *testing.T) {
	resetXMSSStateForTest()
	seed := [32]byte{0x42, 0x43, 0x44, 0x45, 0x46, 0x47, 0x48, 0x49,
		0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x4f, 0x50, 0x51,
		0x52, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59,
		0x5a, 0x5b, 0x5c, 0x5d, 0x5e, 0x5f, 0x60, 0x61}

	seen := make(map[string]uint64, 32)
	for i := uint64(0); i < 32; i++ {
		id := hashSigPubKeyID(buildHashSigPublicKey(seed, i))
		if prev, ok := seen[id]; ok {
			t.Fatalf("index %d derives the same public key as index %d", i, prev)
		}
		seen[id] = i
	}

	digest := []byte("per-index ephemerality probe 0123456789")
	key0 := buildHashSigPublicKey(seed, 0)
	key1 := buildHashSigPublicKey(seed, 1)
	sig0, err := signStatefulHashDigestWithPublicKey(seed, 0, digest, key0)
	if err != nil {
		t.Fatalf("sign with index 0 key: %v", err)
	}
	if err := verifyStatefulHashSignature(digest, sig0, key0); err != nil {
		t.Fatalf("index 0 signature should verify under index 0 key: %v", err)
	}
	if err := verifyStatefulHashSignature(digest, sig0, key1); err == nil {
		t.Fatalf("index 0 signature verified under index 1 public key; per-index binding broken")
	}

	// Live path: the signature index is inside the signed payload and the key is
	// bound to that index by the enrollment record.
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	nodeID := "xsms-per-index-live"
	q0, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate quote 0: %v", err)
	}
	q1, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate quote 1: %v", err)
	}
	e0 := decodeTestQuote(t, q0)
	e1 := decodeTestQuote(t, q1)
	if e1.SignatureIndex != e0.SignatureIndex+1 {
		t.Fatalf("second quote index %d is not first index %d + 1", e1.SignatureIndex, e0.SignatureIndex)
	}

	// Positive control: the real quote 1 verifies under its own key/index.
	if err := Verify(nodeID, q1); err != nil {
		t.Fatalf("verify real quote 1: %v", err)
	}

	// Relabel quote 0 to quote 1's index, keep quote 1's enrolled key and id,
	// but keep quote 0's signature (made over the index-0 payload).
	relabeled := e0
	relabeled.SignatureIndex = e1.SignatureIndex
	relabeled.HashSigPublic = e1.HashSigPublic
	relabeled.HashSigPubKeyID = e1.HashSigPubKeyID
	relabeled.Signature = e0.Signature

	relabeledQuote, err := json.Marshal(relabeled)
	if err != nil {
		t.Fatalf("marshal relabeled quote: %v", err)
	}

	// The enrollment for the target index exists, so the read-only gate passes;
	// the rejection must be the signature/index binding.
	if err := CheckEnrollmentProvisioned(relabeledQuote); err != nil {
		t.Fatalf("relabeled quote should satisfy the enrollment existence gate: %v", err)
	}
	if err := Verify(nodeID, relabeledQuote); err == nil {
		t.Fatalf("expected rejection when a quote is relabeled to another signature index")
	} else if !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("expected signature/index binding rejection, got: %v", err)
	}
}

// TestXMSSIndexPersistsAcrossAttestorRestart pins index persistence across a
// simulated process restart: the cached attestor and in-memory enrollments are
// dropped, the on-disk counter and durable enrollment records survive, the
// rebuilt attestor continues at the next index, and previously issued quotes
// still verify (same leaf certificate) while a replay is still rejected.
func TestXMSSIndexPersistsAcrossAttestorRestart(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	caCert, caKey := writeCrossProcessCA(t)
	seedPath := writeCrossProcessSeed(t)
	leafCertPath, leafKeyPath := writeXMSSNodeIdentity(t, caCert, caKey, "xsms-restart-node")
	stateDir := t.TempDir()
	t.Setenv("MOHAWK_TPM_XMSS_STATE_DIR", stateDir)
	t.Setenv("MOHAWK_TPM_CA_CERT_FILE", caCert)
	t.Setenv("MOHAWK_TPM_CA_KEY_FILE", caKey)
	t.Setenv("MOHAWK_TPM_CERT_FILE", leafCertPath)
	t.Setenv("MOHAWK_TPM_KEY_FILE", leafKeyPath)
	t.Setenv("MOHAWK_TPM_HASHSIG_SEED_FILE", seedPath)
	t.Setenv(identityStateDirEnv, stateDir)

	nodeID := "xsms-restart-node"
	quotes := make([][]byte, 0, 4)
	for i := uint64(0); i < 4; i++ {
		quote, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate quote %d before restart: %v", i, err)
		}
		if got := decodeTestQuote(t, quote).SignatureIndex; got != i {
			t.Fatalf("pre-restart quote %d has index %d, want %d", i, got, i)
		}
		quotes = append(quotes, quote)
	}

	// Simulate a process restart: drop the cached attestor and the in-memory
	// enrollment registry, but keep the durable state directory.
	attestorMutex.Lock()
	delete(attestors, nodeID)
	attestorMutex.Unlock()
	forgetEnrollments(t, nodeID)

	// The rebuilt attestor must continue from the persisted counter, not 0.
	rebuilt := mustXMSSAttestor(t, nodeID)
	if rebuilt.sigIndex != 4 {
		t.Fatalf("rebuilt attestor index = %d, want 4 (persisted counter not restored)", rebuilt.sigIndex)
	}
	raw, err := os.ReadFile(xmssStateFilePath(nodeID))
	if err != nil {
		t.Fatalf("read persisted index file: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "4" {
		t.Fatalf("persisted index file = %q, want %q", got, "4")
	}

	postRestart, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate quote after restart: %v", err)
	}
	if got := decodeTestQuote(t, postRestart).SignatureIndex; got != 4 {
		t.Fatalf("post-restart quote index = %d, want 4", got)
	}

	// Fresh replay watermark: a new verifier process has only the durable
	// enrollment records. All pre- and post-restart quotes must verify.
	xmssSeenMutex.Lock()
	delete(xmssSeenIndex, nodeID)
	xmssSeenMutex.Unlock()
	for i, quote := range quotes {
		if err := Verify(nodeID, quote); err != nil {
			t.Fatalf("verify pre-restart quote %d after restart: %v", i, err)
		}
	}
	if err := Verify(nodeID, postRestart); err != nil {
		t.Fatalf("verify post-restart quote: %v", err)
	}
	if err := Verify(nodeID, quotes[0]); err == nil || !strings.Contains(err.Error(), "replay index") {
		t.Fatalf("expected replay rejection of the oldest quote after restart, got %v", err)
	}
}

// TestXMSSSingleUseAdvance pins single use: successive issuances advance the
// index by one each time, every quote verifies exactly once in order, and any
// repeated quote is rejected as a replay.
func TestXMSSSingleUseAdvance(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	t.Setenv(identityStateDirEnv, t.TempDir())
	nodeID := "xsms-single-use"

	quotes := make([][]byte, 0, 5)
	for i := uint64(0); i < 5; i++ {
		quote, err := GetVerifiedQuote(nodeID)
		if err != nil {
			t.Fatalf("generate quote %d: %v", i, err)
		}
		env := decodeTestQuote(t, quote)
		if env.SignatureIndex != i {
			t.Fatalf("quote %d has index %d, want %d (index did not advance)", i, env.SignatureIndex, i)
		}
		quotes = append(quotes, quote)
		if err := Verify(nodeID, quote); err != nil {
			t.Fatalf("verify quote %d on first use: %v", i, err)
		}
	}
	for i := range quotes {
		if err := Verify(nodeID, quotes[i]); err == nil || !strings.Contains(err.Error(), "replay index") {
			t.Fatalf("quote %d was not single-use: %v", i, err)
		}
	}
}

// TestVerifierEnrollmentGateIsReadOnly pins that the verifier-side gate is
// read-only: CheckEnrollmentProvisioned must not create enrollment records, and
// it must reject an index with no record instead of deriving one from the quote.
func TestVerifierEnrollmentGateIsReadOnly(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	// Issue with the shared store unset so the enrollment exists only in memory.
	t.Setenv(identityStateDirEnv, "")
	nodeID := "xsms-readonly-gate"
	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}

	// Point the shared store at a fresh empty directory; the gate must pass from
	// the in-memory record and must not write a file there.
	store := t.TempDir()
	t.Setenv(identityStateDirEnv, store)
	if err := CheckEnrollmentProvisioned(quote); err != nil {
		t.Fatalf("read-only gate failed on the real quote: %v", err)
	}
	entries, err := os.ReadDir(store)
	if err != nil {
		t.Fatalf("read shared store: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("CheckEnrollmentProvisioned wrote %d entries (%v), want 0: the verifier gate must be read-only", len(entries), entries)
	}

	// An index with no enrollment anywhere is rejected by the same read-only
	// gate, and still writes nothing.
	attacker := mustXMSSAttestor(t, "xsms-readonly-attacker")
	unenrolledEnv := QuoteEnvelope{
		NodeID:         "xsms-readonly-unenrolled",
		PCRDigest:      attacker.pcrDigest,
		IssuedAt:       time.Now().UTC().Add(-time.Minute),
		ExpiresAt:      time.Now().UTC().Add(time.Minute),
		SignatureAlgo:  string(AttestationSignatureXMSS),
		HashSigKeyID:   attacker.hashKeyID,
		SignatureIndex: 987654,
		CertificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: attacker.leafCert.Raw}),
	}
	unenrolled := craftXMSSQuote(t, attacker, unenrolledEnv, nil, false)
	if err := CheckEnrollmentProvisioned(unenrolled); !errors.Is(err, ErrEnrollmentNotProvisioned) {
		t.Fatalf("expected ErrEnrollmentNotProvisioned for an unenrolled index, got %v", err)
	}
	entries, err = os.ReadDir(store)
	if err != nil {
		t.Fatalf("read shared store after unenrolled check: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("verifier gate wrote %d entries while rejecting an unenrolled quote, want 0", len(entries))
	}
}

// TestXSMSCrossProcessSubstitutedKeyRejectedByFreshVerifier is the end-to-end
// cross-host version of the substituted-key negative: process A issues and
// provisions the real enrollment, process B crafts a quote signed by an
// attacker key at the victim's index, and process C (a fresh process with an
// empty in-memory registry, reading only the shared store) must reject it on
// the enrolled-identity binding. C's positive control confirms the substituted
// signature is valid under its own key, so the rejection is the enrollment gate.
func TestXSMSCrossProcessSubstitutedKeyRejectedByFreshVerifier(t *testing.T) {
	resetXMSSStateForTest()
	caCert, caKey := writeCrossProcessCA(t)
	victimSeed := writeCrossProcessSeed(t)
	attackerSeed := writeCrossProcessSeed(t)
	sharedDir := t.TempDir()
	victimQuotePath := filepath.Join(t.TempDir(), "victim.json")
	swappedQuotePath := filepath.Join(t.TempDir(), "swapped.json")
	nodeID := "xsms-crossprocess-substituted"

	// Process A: issue the real quote and provision the per-(node,index) record.
	// Reuses the existing cross-process helper (issue mode) and its environment
	// builder so the issuer wiring is the same one the existing tests exercise.
	runCrossProcessHelper(t, "issue", crossProcessEnv(caCert, caKey, victimSeed, sharedDir, victimQuotePath, nodeID, true))

	// Process B: craft the substituted quote (no shared store, no provisioning).
	runXSMSHelperOutput(t, "issue-swapped", xsmsSwappedEnv(caCert, caKey, victimSeed, attackerSeed, victimQuotePath, swappedQuotePath, nodeID))

	// Process C: fresh verifier with only the shared store, which contains the
	// real enrollment and nothing else. The helper exits 0 only when the fresh
	// verifier rejected the substituted pair on the enrolled-identity binding
	// after first asserting the substituted signature is self-consistent.
	out, err := runXSMSHelperOutput(t, "verify-substituted", xsmsVerifySubstitutedEnv(caCert, caKey, victimSeed, sharedDir, swappedQuotePath, nodeID))
	if err != nil {
		t.Fatalf("fresh verifier did not cleanly reject the substituted XMSS key/signature: %v\n%s", err, out)
	}
	if !strings.Contains(out, "CROSS-PROCESS SUBSTITUTED KEY REJECTED") || !strings.Contains(out, "public key id") {
		t.Fatalf("expected the enrolled-pubkey binding rejection, got output: %s", out)
	}
	if !strings.Contains(out, "positive control: substituted signature verifies under its own key") {
		t.Fatalf("expected the helper to assert the substituted signature is self-consistent, got: %s", out)
	}
}

// xsmsSwappedEnv builds the environment for the helper that crafts a substituted
// quote. It deliberately has no identity state directory, so it cannot
// provision anything.
func xsmsSwappedEnv(caCert, caKey, victimSeed, attackerSeed, victimQuotePath, swappedQuotePath, nodeID string) []string {
	env := os.Environ()
	env = removeEnvVar(env, "MOHAWK_TPM_IDENTITY_STATE_DIR")
	env = append(env,
		"MOHAWK_TPM_CA_CERT_FILE="+caCert,
		"MOHAWK_TPM_CA_KEY_FILE="+caKey,
		"MOHAWK_TPM_HASHSIG_SEED_FILE="+victimSeed,
		"MOHAWK_TPM_IDENTITY_SIG_MODE="+string(AttestationSignatureXMSS),
		"CROSS_PROCESS_HELPER_MODE=issue-swapped",
		"CROSS_PROCESS_NODE_ID="+nodeID,
		"CROSS_PROCESS_VICTIM_QUOTE="+victimQuotePath,
		"CROSS_PROCESS_ATTACKER_SEED_FILE="+attackerSeed,
		"CROSS_PROCESS_SWAP_OUT="+swappedQuotePath,
	)
	return env
}

// xsmsVerifySubstitutedEnv builds the environment for the fresh verifier process.
func xsmsVerifySubstitutedEnv(caCert, caKey, seed, sharedDir, swappedQuotePath, nodeID string) []string {
	env := os.Environ()
	env = removeEnvVar(env, "MOHAWK_TPM_IDENTITY_STATE_DIR")
	env = append(env,
		"MOHAWK_TPM_CA_CERT_FILE="+caCert,
		"MOHAWK_TPM_CA_KEY_FILE="+caKey,
		"MOHAWK_TPM_HASHSIG_SEED_FILE="+seed,
		"MOHAWK_TPM_IDENTITY_SIG_MODE="+string(AttestationSignatureXMSS),
		"MOHAWK_TPM_IDENTITY_STATE_DIR="+sharedDir,
		"CROSS_PROCESS_HELPER_MODE=verify-substituted",
		"CROSS_PROCESS_NODE_ID="+nodeID,
		"CROSS_PROCESS_SWAP_OUT="+swappedQuotePath,
	)
	return env
}

// runXSMSHelperOutput runs a helper mode in a child test process.
func runXSMSHelperOutput(t *testing.T, mode string, env []string) (string, error) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestXSMSCrossProcessHelper$", "-test.v")
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestXSMSCrossProcessHelper is the child-process entry point for the
// cross-host substituted-key negative. When run directly it skips so
// `go test ./internal/tpm/...` stays clean.
func TestXSMSCrossProcessHelper(t *testing.T) {
	mode := os.Getenv("CROSS_PROCESS_HELPER_MODE")
	if mode == "" {
		t.Skip("xsms cross-process helper: invoked only by the cross-process test")
	}
	switch mode {
	case "issue-swapped":
		victimQuote, err := os.ReadFile(os.Getenv("CROSS_PROCESS_VICTIM_QUOTE"))
		if err != nil {
			t.Fatalf("read victim quote: %v", err)
		}
		var victim QuoteEnvelope
		if err := json.Unmarshal(victimQuote, &victim); err != nil {
			t.Fatalf("decode victim quote: %v", err)
		}
		attackerSeed := decodeHexSeedFile(t, os.Getenv("CROSS_PROCESS_ATTACKER_SEED_FILE"))
		publicKey := buildHashSigPublicKey(attackerSeed, victim.SignatureIndex)
		// Fix the public key and its identifier before computing the digest, so
		// the identifier is covered by the signature exactly as GenerateQuote does.
		victim.HashSigPublic = publicKey
		victim.HashSigPubKeyID = hashSigPubKeyID(publicKey)
		digest, err := victim.payloadDigest()
		if err != nil {
			t.Fatalf("victim payload digest: %v", err)
		}
		signature, err := signStatefulHashDigestWithPublicKey(attackerSeed, victim.SignatureIndex, digest, publicKey)
		if err != nil {
			t.Fatalf("sign substituted quote: %v", err)
		}
		victim.Signature = signature
		out, err := json.Marshal(victim)
		if err != nil {
			t.Fatalf("marshal substituted quote: %v", err)
		}
		if err := os.WriteFile(os.Getenv("CROSS_PROCESS_SWAP_OUT"), out, 0o600); err != nil {
			t.Fatalf("write substituted quote: %v", err)
		}
	case "verify-substituted":
		quote, err := os.ReadFile(os.Getenv("CROSS_PROCESS_SWAP_OUT"))
		if err != nil {
			t.Fatalf("read substituted quote: %v", err)
		}
		var env QuoteEnvelope
		if err := json.Unmarshal(quote, &env); err != nil {
			t.Fatalf("decode substituted quote: %v", err)
		}
		// Positive control: the substituted signature is genuine under the
		// substituted key and the quoted payload, so the fresh verifier's
		// rejection cannot be a malformed-signature artefact.
		payload, err := env.payloadDigest()
		if err != nil {
			t.Fatalf("substituted payload digest: %v", err)
		}
		if err := verifyStatefulHashSignature(payload, env.Signature, env.HashSigPublic); err != nil {
			t.Fatalf("positive control failed: substituted signature should verify under its own key: %v", err)
		}
		fmt.Println("positive control: substituted signature verifies under its own key")
		// Negative: the fresh verifier has an empty in-memory registry and only
		// the real enrollment in the shared store. Exit 0 only on the expected
		// rejection, so the parent can distinguish "rejected correctly" from
		// "accepted" (a clean exit would otherwise be ambiguous).
		if err := Verify(os.Getenv("CROSS_PROCESS_NODE_ID"), quote); err == nil {
			t.Fatalf("expected a fresh verifier to reject the substituted XMSS key/signature, got success")
		} else if !strings.Contains(err.Error(), "public key id") {
			t.Fatalf("expected enrolled-pubkey binding rejection, got: %v", err)
		} else {
			fmt.Printf("CROSS-PROCESS SUBSTITUTED KEY REJECTED: %v\n", err)
		}
	default:
		t.Fatalf("unknown xsms cross-process helper mode %q", mode)
	}
}
