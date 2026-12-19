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

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// identityEnrollment is the trusted per-node, per-quote record produced when a
// quote is issued and required by Verify before an XMSS quote is accepted.
//
// The XMSS public key in a quote is ephemeral: it is derived from the node's
// hash seed and the signature index, so a quote cannot be authenticated by
// trusting HashSigPublic on its own. Recording the exact public key identifier
// and signature index that were issued for a node binds the quote to that node
// and prevents a quote from being re-signed or re-labelled with a different
// key. The certificate fingerprint and hash-sig key id pin the record to the
// node's certificate and key family.
type identityEnrollment struct {
	NodeID          string    `json:"node_id"`
	CertFingerprint string    `json:"cert_fingerprint"`
	HashSigKeyID    string    `json:"hash_sig_key_id"`
	HashSigPubKeyID string    `json:"hash_sig_pubkey_id"`
	SignatureIndex  uint64    `json:"signature_index"`
	EnrolledAt      time.Time `json:"enrolled_at"`
}

const (
	identityStateDirEnv = "MOHAWK_TPM_IDENTITY_STATE_DIR"
	// maxEnrollmentsPerNode bounds the in-memory index so a long-lived verifier
	// cannot be driven to unbounded memory by a stream of quotes.
	maxEnrollmentsPerNode = 64
)

var (
	enrollmentMu sync.Mutex
	// enrollments is keyed by nodeID, then by signature index.
	enrollments = make(map[string]map[uint64]identityEnrollment)
)

// certFingerprint returns the SHA-256 of the exact DER encoding of cert.
func certFingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// hashSigPubKeyID returns the SHA-256 of the XMSS public key carried in a quote.
func hashSigPubKeyID(publicKey []byte) string {
	sum := sha256.Sum256(publicKey)
	return hex.EncodeToString(sum[:])
}

// certIdentities returns every identity the certificate asserts for binding:
// the Subject CN when set, plus every DNS SAN and URI SAN. Exact string
// equality against nodeID is required by verifyNodeIdentity; no wildcard or
// suffix matching is performed.
func certIdentities(cert *x509.Certificate) []string {
	if cert == nil {
		return nil
	}
	identities := make([]string, 0, 1+len(cert.DNSNames)+len(cert.URIs))
	if cn := cert.Subject.CommonName; cn != "" {
		identities = append(identities, cn)
	}
	identities = append(identities, cert.DNSNames...)
	for _, uri := range cert.URIs {
		if uri != nil {
			identities = append(identities, uri.String())
		}
	}
	return identities
}

// certIdentity returns the canonical identity asserted by cert: the Subject CN
// when set, otherwise the first DNS SAN, otherwise the first URI SAN. It
// returns an error when the certificate asserts no usable identity.
func certIdentity(cert *x509.Certificate) (string, error) {
	identities := certIdentities(cert)
	if len(identities) == 0 {
		return "", fmt.Errorf("certificate has no Subject CN, DNS SAN, or URI SAN to bind as node identity")
	}
	return identities[0], nil
}

// verifyNodeIdentity requires cert to assert nodeID exactly through its Subject
// CN, a DNS SAN, or a URI SAN. It returns a descriptive error otherwise so the
// rejection is never silent.
func verifyNodeIdentity(cert *x509.Certificate, nodeID string) error {
	identities := certIdentities(cert)
	if len(identities) == 0 {
		return fmt.Errorf("certificate for node %s asserts no Subject CN, DNS SAN, or URI SAN", nodeID)
	}
	for _, identity := range identities {
		if identity == nodeID {
			return nil
		}
	}
	canonical, _ := certIdentity(cert)
	return fmt.Errorf("certificate identity %q (also %v) does not match node ID %q", canonical, identities, nodeID)
}

// verifyEnvelopeCertificateFingerprint requires the envelope to carry the
// fingerprint of the certificate that was chain-validated above, so the signed
// fingerprint and the presented certificate cannot be swapped.
func verifyEnvelopeCertificateFingerprint(envelope QuoteEnvelope, cert *x509.Certificate) error {
	if envelope.CertFingerprint == "" {
		return fmt.Errorf("attestation is missing certificate fingerprint")
	}
	if got := certFingerprint(cert); got != envelope.CertFingerprint {
		return fmt.Errorf("certificate fingerprint mismatch: signed %s, presented %s", envelope.CertFingerprint, got)
	}
	return nil
}

// verifyEnrolledIdentity checks that every value in envelope matches the
// previously-enrolled record for that exact signature index. It is a pure
// helper so the binding can be unit-tested without a quote or a clock.
func verifyEnrolledIdentity(envelope QuoteEnvelope, enrolled identityEnrollment) error {
	if enrolled.NodeID != envelope.NodeID {
		return fmt.Errorf("xmss enrollment node %q does not match quote node %q", enrolled.NodeID, envelope.NodeID)
	}
	if enrolled.SignatureIndex != envelope.SignatureIndex {
		return fmt.Errorf("xmss enrollment signature index %d does not match quote index %d", enrolled.SignatureIndex, envelope.SignatureIndex)
	}
	if enrolled.CertFingerprint != envelope.CertFingerprint {
		return fmt.Errorf("xmss enrollment certificate fingerprint does not match quote")
	}
	if enrolled.HashSigKeyID != envelope.HashSigKeyID {
		return fmt.Errorf("xmss enrollment hash-sig key id %q does not match quote %q", enrolled.HashSigKeyID, envelope.HashSigKeyID)
	}
	if enrolled.HashSigPubKeyID != envelope.HashSigPubKeyID {
		return fmt.Errorf("xmss enrollment public key id %q does not match quote %q", enrolled.HashSigPubKeyID, envelope.HashSigPubKeyID)
	}
	if got := hashSigPubKeyID(envelope.HashSigPublic); got != envelope.HashSigPubKeyID {
		return fmt.Errorf("xmss hash_sig_public does not match hash_sig_pubkey_id")
	}
	return nil
}

// enrollIdentity records the exact values of a freshly issued quote for
// (nodeID, signature index). The in-memory record is authoritative for the
// life of the process; when MOHAWK_TPM_IDENTITY_STATE_DIR is set the record is
// also persisted so a verifier can be given the same enrollment material.
func enrollIdentity(envelope QuoteEnvelope, cert *x509.Certificate) error {
	record := identityEnrollment{
		NodeID:          envelope.NodeID,
		CertFingerprint: certFingerprint(cert),
		HashSigKeyID:    envelope.HashSigKeyID,
		HashSigPubKeyID: envelope.HashSigPubKeyID,
		SignatureIndex:  envelope.SignatureIndex,
		EnrolledAt:      time.Now().UTC(),
	}

	enrollmentMu.Lock()
	byIndex := enrollments[envelope.NodeID]
	if byIndex == nil {
		byIndex = make(map[uint64]identityEnrollment)
		enrollments[envelope.NodeID] = byIndex
	}
	byIndex[envelope.SignatureIndex] = record
	if len(byIndex) > maxEnrollmentsPerNode {
		oldest := make([]uint64, 0, len(byIndex))
		for index := range byIndex {
			oldest = append(oldest, index)
		}
		sort.Slice(oldest, func(i, j int) bool { return byIndex[oldest[i]].EnrolledAt.Before(byIndex[oldest[j]].EnrolledAt) })
		for len(byIndex) > maxEnrollmentsPerNode {
			delete(byIndex, oldest[0])
			oldest = oldest[1:]
		}
	}
	enrollmentMu.Unlock()

	return writeEnrollmentRecord(envelope.NodeID, envelope.SignatureIndex, record)
}

// ErrEnrollmentNotProvisioned is the verifier-side fail-closed signal for a
// quote that is well-formed but has no enrollment record for its exact
// (nodeID, signature index). The issuer/attestor must provision the record to
// the shared identity store before the quote crosses a process boundary.
var ErrEnrollmentNotProvisioned = errors.New("xmss enrollment not provisioned")

// ProvisionEnrollment records the enrollment for a quote issued by this process
// in the process-local registry and, when MOHAWK_TPM_IDENTITY_STATE_DIR is set,
// in the shared durable identity store so a verifier in another process can
// accept the quote.
//
// This is an issuer/attestor API. A verifier must not call it: copying the
// enrollment from a quote it received would accept a substituted XMSS
// public-key/signature pair and re-open the hole that the per-index enrollment
// gate closes. The record must come from the process that issued the quote.
func ProvisionEnrollment(envelope QuoteEnvelope, cert *x509.Certificate) error {
	if cert == nil {
		return fmt.Errorf("provision enrollment: nil certificate")
	}
	if err := verifyEnvelopeCertificateFingerprint(envelope, cert); err != nil {
		return fmt.Errorf("provision enrollment: %w", err)
	}
	if err := verifyNodeIdentity(cert, envelope.NodeID); err != nil {
		return fmt.Errorf("provision enrollment: %w", err)
	}
	if envelope.HashSigPublic == nil || envelope.HashSigPubKeyID == "" {
		return fmt.Errorf("provision enrollment: quote is missing hash_sig_public/hash_sig_pubkey_id")
	}
	if envelope.SignatureAlgo != "" && envelope.SignatureAlgo != string(AttestationSignatureXMSS) {
		return fmt.Errorf("provision enrollment: quote signature algorithm %q is not XMSS", envelope.SignatureAlgo)
	}
	if got := hashSigPubKeyID(envelope.HashSigPublic); got != envelope.HashSigPubKeyID {
		return fmt.Errorf("provision enrollment: hash_sig_public does not match hash_sig_pubkey_id")
	}
	return enrollIdentity(envelope, cert)
}

// ProvisionEnrollmentFromQuote provisions the enrollment encoded in a quote
// issued by this process. It is the issuer-side entry point for cross-process
// and cross-attestor verification, to be called at the point the quote is
// handed to another process (or another attestor). It is a no-op for RSA quotes,
// which are bound by the certificate chain and do not use the per-index XMSS
// enrollment.
func ProvisionEnrollmentFromQuote(quote []byte) error {
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		return fmt.Errorf("parse quote for enrollment provisioning: %w", err)
	}
	if envelope.SignatureAlgo != string(AttestationSignatureXMSS) {
		return nil
	}
	cert, err := parseCertificate(envelope.CertificatePEM)
	if err != nil {
		return fmt.Errorf("parse quote certificate for enrollment provisioning: %w", err)
	}
	return ProvisionEnrollment(envelope, cert)
}

// ProvisioningEnabled reports whether MOHAWK_TPM_IDENTITY_STATE_DIR is set,
// i.e. whether enrollment records are written to a shared durable store that a
// separate verifier process can read. When false, enrollment is in-memory only
// and cross-process verification fails closed.
func ProvisioningEnabled() bool {
	return strings.TrimSpace(os.Getenv(identityStateDirEnv)) != ""
}

// QuoteRequiresEnrollment reports whether a quote uses the per-signature-index
// XMSS enrollment gate. RSA quotes are bound by the certificate chain and do not
// require enrollment provisioning.
func QuoteRequiresEnrollment(quote []byte) (bool, error) {
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		return false, fmt.Errorf("parse quote for enrollment check: %w", err)
	}
	mode := ParseAttestationSignatureMode(envelope.SignatureAlgo)
	if envelope.SignatureAlgo == "" {
		mode = AttestationSignatureRSA
	}
	return mode == AttestationSignatureXMSS, nil
}

// CheckEnrollmentProvisioned is a read-only verifier-side gate: it returns
// ErrEnrollmentNotProvisioned when a quote has no enrolled (nodeID, signature
// index) record, and nil otherwise. It never writes an enrollment, because
// deriving the record from the quote would accept a substituted XMSS
// public-key/signature pair. Verifier call sites use it to fail with a precise
// provisioning error before running the full Verify path.
func CheckEnrollmentProvisioned(quote []byte) error {
	requires, err := QuoteRequiresEnrollment(quote)
	if err != nil {
		return err
	}
	if !requires {
		return nil
	}
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		return fmt.Errorf("parse quote for enrollment check: %w", err)
	}
	if _, ok := lookupIdentityEnrollment(envelope.NodeID, envelope.SignatureIndex); !ok {
		return fmt.Errorf("%w for node %s signature index %d", ErrEnrollmentNotProvisioned, envelope.NodeID, envelope.SignatureIndex)
	}
	return nil
}

// removeIdentityEnrollment deletes the enrollment record for (nodeID,
// signature index) from the in-process registry and, when a durable identity
// state directory is configured, from disk. It is used to roll back a quote
// that was signed but could not be enrolled, so a failed issuance never leaves
// an index that the verifier would accept without a matching issuer record.
func removeIdentityEnrollment(nodeID string, signatureIndex uint64) {
	enrollmentMu.Lock()
	if byIndex, ok := enrollments[nodeID]; ok {
		delete(byIndex, signatureIndex)
		if len(byIndex) == 0 {
			delete(enrollments, nodeID)
		}
	}
	enrollmentMu.Unlock()

	dir := strings.TrimSpace(os.Getenv(identityStateDirEnv))
	if dir == "" {
		return
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.identity", hex.EncodeToString([]byte(nodeID)), signatureIndex))
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		log.Printf("attestation warning: remove enrollment record %s: %v", path, err)
	}
}

// lookupIdentityEnrollment returns the enrollment record for a node and exact
// signature index, from the in-process registry or the identity state directory.
func lookupIdentityEnrollment(nodeID string, signatureIndex uint64) (identityEnrollment, bool) {
	enrollmentMu.Lock()
	if byIndex, ok := enrollments[nodeID]; ok {
		if record, found := byIndex[signatureIndex]; found {
			enrollmentMu.Unlock()
			return record, true
		}
	}
	enrollmentMu.Unlock()

	dir := strings.TrimSpace(os.Getenv(identityStateDirEnv))
	if dir == "" {
		return identityEnrollment{}, false
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.identity", hex.EncodeToString([]byte(nodeID)), signatureIndex))
	raw, err := os.ReadFile(path)
	if err != nil {
		return identityEnrollment{}, false
	}
	var record identityEnrollment
	if err := json.Unmarshal(raw, &record); err != nil {
		return identityEnrollment{}, false
	}
	if record.NodeID != nodeID || record.SignatureIndex != signatureIndex {
		return identityEnrollment{}, false
	}
	return record, true
}

// writeEnrollmentRecord persists one enrollment record atomically. It is a no-op
// when MOHAWK_TPM_IDENTITY_STATE_DIR is unset (in-memory enrollment only).
func writeEnrollmentRecord(nodeID string, signatureIndex uint64, record identityEnrollment) error {
	dir := strings.TrimSpace(os.Getenv(identityStateDirEnv))
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create identity state dir: %w", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%d.identity", hex.EncodeToString([]byte(nodeID)), signatureIndex))
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal enrollment record: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".identity-*")
	if err != nil {
		return fmt.Errorf("create enrollment temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write enrollment record: %w", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("chmod enrollment record: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close enrollment record: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("install enrollment record: %w", err)
	}
	tmpName = ""
	return nil
}
