package tpm

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestVerifyAcceptsMatchingIdentityXMSS is the positive case: a quote issued by
// a node verifies for that same node, and the envelope carries the certificate
// fingerprint and XMSS public key identifier that the signature covers.
func TestVerifyAcceptsMatchingIdentityXMSS(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	nodeID := "identity-binding-positive-xmss"

	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	envelope := decodeTestQuote(t, quote)
	if envelope.CertFingerprint == "" {
		t.Fatalf("expected quote to carry a certificate fingerprint")
	}
	if envelope.HashSigPubKeyID == "" {
		t.Fatalf("expected quote to carry an XMSS public key identifier")
	}
	if got, want := envelope.CertFingerprint, certFingerprint(mustParseTestCertPEM(t, envelope.CertificatePEM)); got != want {
		t.Fatalf("certificate fingerprint = %s, want %s", got, want)
	}
	if got, want := envelope.HashSigPubKeyID, hashSigPubKeyID(envelope.HashSigPublic); got != want {
		t.Fatalf("xmss public key id = %s, want %s", got, want)
	}
	if err := Verify(nodeID, quote); err != nil {
		t.Fatalf("verify matching-identity xmss quote: %v", err)
	}
}

// TestVerifyAcceptsMatchingIdentityRSA covers the RSA path: the certificate key
// signs the payload, which now includes the certificate fingerprint.
func TestVerifyAcceptsMatchingIdentityRSA(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureRSA))
	nodeID := "identity-binding-positive-rsa"

	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate rsa quote: %v", err)
	}
	envelope := decodeTestQuote(t, quote)
	if envelope.CertFingerprint == "" {
		t.Fatalf("expected quote to carry a certificate fingerprint")
	}
	if err := Verify(nodeID, quote); err != nil {
		t.Fatalf("verify matching-identity rsa quote: %v", err)
	}
}

// TestVerifyRejectsCertIdentityMismatch presents a validly signed quote whose
// certificate belongs to node A but which claims node B. The signature is
// cryptographically valid; only the certificate-identity binding must reject it.
func TestVerifyRejectsCertIdentityMismatch(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	nodeA := mustXMSSAttestor(t, "identity-binding-mismatch-a")
	const index = 4242

	env := QuoteEnvelope{
		NodeID:          "identity-binding-mismatch-b",
		PCRDigest:       nodeA.pcrDigest,
		IssuedAt:        time.Now().UTC().Add(-time.Minute),
		ExpiresAt:       time.Now().UTC().Add(time.Minute),
		SignatureAlgo:   string(AttestationSignatureXMSS),
		HashSigKeyID:    nodeA.hashKeyID,
		CertFingerprint: certFingerprint(nodeA.leafCert),
		SignatureIndex:  index,
		CertificatePEM:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: nodeA.leafCert.Raw}),
	}
	quote := craftXMSSQuote(t, nodeA, env, nil, false)

	// Sanity check: the substituted quote is genuinely well-formed and signed by
	// the key it carries, so the rejection must come from the identity binding.
	parsed := decodeTestQuote(t, quote)
	payload, err := parsed.payloadDigest()
	if err != nil {
		t.Fatalf("payload digest: %v", err)
	}
	if err := verifyStatefulHashSignature(payload, parsed.Signature, parsed.HashSigPublic); err != nil {
		t.Fatalf("attack quote signature should verify under its own key: %v", err)
	}

	if err := Verify("identity-binding-mismatch-b", quote); err == nil {
		t.Fatalf("expected rejection when the certificate identity does not match nodeID")
	} else if !strings.Contains(err.Error(), "does not match node ID") {
		t.Fatalf("expected certificate identity mismatch error, got: %v", err)
	}
}

// TestVerifyRejectsSwappedXMSSPubkey replaces the XMSS public key and signature
// with another node's while keeping the victim's certificate, nodeID, and
// signature index. The substituted pair is self-consistent; the enrollment
// record for the victim's index is what must reject it.
func TestVerifyRejectsSwappedXMSSPubkey(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	victim := mustXMSSAttestor(t, "identity-binding-swap-victim")
	attacker := mustXMSSAttestor(t, "identity-binding-swap-attacker")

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
	// The attacker signs with its own key at the victim's signature index.
	attackerPub := buildHashSigPublicKey(attacker.hashSeed, real.SignatureIndex)
	quote := craftXMSSQuote(t, attacker, attackEnv, attackerPub, false)

	parsed := decodeTestQuote(t, quote)
	payload, err := parsed.payloadDigest()
	if err != nil {
		t.Fatalf("payload digest: %v", err)
	}
	if err := verifyStatefulHashSignature(payload, parsed.Signature, parsed.HashSigPublic); err != nil {
		t.Fatalf("substituted signature should verify under the substituted key: %v", err)
	}

	if err := Verify(victim.nodeID, quote); err == nil {
		t.Fatalf("expected rejection when the XMSS public key is substituted")
	} else if !strings.Contains(err.Error(), "enrollment public key id") {
		t.Fatalf("expected enrolled-pubkey binding error, got: %v", err)
	}
}

// TestNegativeControlPreFixAcceptedIdentityMismatch documents the pre-fix
// behavior with a quote in the old payload format: the old verifier accepted a
// node-A certificate presented as node B because it never compared the
// certificate identity to nodeID. The fixed verifier rejects the same quote.
func TestNegativeControlPreFixAcceptedIdentityMismatch(t *testing.T) {
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	nodeA := mustXMSSAttestor(t, "identity-binding-control-a")

	env := QuoteEnvelope{
		NodeID:         "identity-binding-control-b",
		PCRDigest:      nodeA.pcrDigest,
		IssuedAt:       time.Now().UTC().Add(-time.Minute),
		ExpiresAt:      time.Now().UTC().Add(time.Minute),
		SignatureAlgo:  string(AttestationSignatureXMSS),
		HashSigKeyID:   nodeA.hashKeyID,
		SignatureIndex: 4343,
		CertificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: nodeA.leafCert.Raw}),
	}
	quote := craftXMSSQuote(t, nodeA, env, nil, true)

	if err := legacyVerifyQuote("identity-binding-control-b", quote); err != nil {
		t.Fatalf("pre-fix logic should accept this identity-mismatched quote (negative control): %v", err)
	}
	if err := Verify("identity-binding-control-b", quote); err == nil {
		t.Fatalf("fixed Verify must reject the identity-mismatched quote")
	}
}

// TestNegativeControlPreFixAcceptedSwappedXMSSPubkey documents the pre-fix
// pubkey substitution: the old signed payload did not cover HashSigPublic, so a
// different key/signature pair verified for the victim. The fixed verifier
// rejects it because the substituted key is not the enrolled key for that
// node/index.
func TestNegativeControlPreFixAcceptedSwappedXMSSPubkey(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	victim := mustXMSSAttestor(t, "identity-binding-control2-victim")
	attacker := mustXMSSAttestor(t, "identity-binding-control2-attacker")

	const index = 777
	env := QuoteEnvelope{
		NodeID:         victim.nodeID,
		PCRDigest:      victim.pcrDigest,
		IssuedAt:       time.Now().UTC().Add(-time.Minute),
		ExpiresAt:      time.Now().UTC().Add(time.Minute),
		SignatureAlgo:  string(AttestationSignatureXMSS),
		HashSigKeyID:   victim.hashKeyID,
		SignatureIndex: index,
		CertificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: victim.leafCert.Raw}),
	}
	attackerPub := buildHashSigPublicKey(attacker.hashSeed, index)
	quote := craftXMSSQuote(t, attacker, env, attackerPub, true)

	if err := legacyVerifyQuote(victim.nodeID, quote); err != nil {
		t.Fatalf("pre-fix logic should accept substituted XMSS public key (negative control): %v", err)
	}
	if err := Verify(victim.nodeID, quote); err == nil {
		t.Fatalf("fixed Verify must reject a substituted XMSS public key")
	}
}

// TestVerifyRejectsUnenrolledXMSSQuote proves the enrollment gate is
// fail-closed: a well-formed, correctly signed quote is rejected once its
// enrollment record is unavailable.
func TestVerifyRejectsUnenrolledXMSSQuote(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	nodeID := "identity-binding-unenrolled"

	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	forgetEnrollments(t, nodeID)

	if err := Verify(nodeID, quote); err == nil {
		t.Fatalf("expected rejection without an enrollment record")
	} else if !strings.Contains(err.Error(), "no enrollment record") {
		t.Fatalf("expected missing-enrollment error, got: %v", err)
	}
}

// TestEnrollmentPersistsAcrossAttestorRecreate checks the on-disk enrollment
// record is usable as the verifier-side copy: after the in-memory record is
// gone (process restart), verification still succeeds from the state directory.
func TestEnrollmentPersistsAcrossAttestorRecreate(t *testing.T) {
	resetXMSSStateForTest()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	t.Setenv(identityStateDirEnv, t.TempDir())
	nodeID := "identity-binding-persist"

	quote, err := GetVerifiedQuote(nodeID)
	if err != nil {
		t.Fatalf("generate xmss quote: %v", err)
	}
	forgetEnrollments(t, nodeID)

	if err := Verify(nodeID, quote); err != nil {
		t.Fatalf("expected enrollment to load from the identity state dir: %v", err)
	}
}

// TestCertIdentityExtraction covers the pure identity extraction helper across
// CN-only, DNS-SAN-only, URI-SAN-only, multi-identity, and no-identity cases.
func TestCertIdentityExtraction(t *testing.T) {
	uri, err := url.Parse("https://node-uri.example")
	if err != nil {
		t.Fatalf("parse URI SAN: %v", err)
	}

	cnOnly := mustTestCert(t, makeTestCert(t, "node-cn", nil, nil))
	if got, err := certIdentity(cnOnly); err != nil || got != "node-cn" {
		t.Fatalf("certIdentity = %q, %v; want %q, nil", got, err, "node-cn")
	}
	if err := verifyNodeIdentity(cnOnly, "node-cn"); err != nil {
		t.Fatalf("verifyNodeIdentity(cnOnly, node-cn): %v", err)
	}
	if err := verifyNodeIdentity(cnOnly, "node-cn-2"); err == nil || !strings.Contains(err.Error(), "does not match node ID") {
		t.Fatalf("expected identity mismatch, got: %v", err)
	}

	dnsOnly := mustTestCert(t, makeTestCert(t, "", []string{"node.dns"}, nil))
	if got, err := certIdentity(dnsOnly); err != nil || got != "node.dns" {
		t.Fatalf("certIdentity = %q, %v; want %q, nil", got, err, "node.dns")
	}
	if err := verifyNodeIdentity(dnsOnly, "node.dns"); err != nil {
		t.Fatalf("verifyNodeIdentity(dnsOnly, node.dns): %v", err)
	}

	uriOnly := mustTestCert(t, makeTestCert(t, "", nil, []*url.URL{uri}))
	if got, err := certIdentity(uriOnly); err != nil || got != "https://node-uri.example" {
		t.Fatalf("certIdentity = %q, %v; want URI SAN, nil", got, err)
	}
	if err := verifyNodeIdentity(uriOnly, "https://node-uri.example"); err != nil {
		t.Fatalf("verifyNodeIdentity(uriOnly, URI SAN): %v", err)
	}

	multi := mustTestCert(t, makeTestCert(t, "wrong-cn", []string{"node-san"}, nil))
	if err := verifyNodeIdentity(multi, "node-san"); err != nil {
		t.Fatalf("expected a DNS SAN to satisfy the identity binding, got: %v", err)
	}
	if err := verifyNodeIdentity(multi, "wrong-cn"); err != nil {
		t.Fatalf("expected the Subject CN to satisfy the identity binding, got: %v", err)
	}

	noIdentity := mustTestCert(t, makeTestCert(t, "", nil, nil))
	if _, err := certIdentity(noIdentity); err == nil {
		t.Fatalf("expected certIdentity to reject a certificate with no identity")
	}
	if err := verifyNodeIdentity(noIdentity, "anything"); err == nil {
		t.Fatalf("expected verifyNodeIdentity to reject a certificate with no identity")
	}
}

// TestVerifyEnrolledIdentityRejectsTamperedFields unit-tests the enrolled/payload
// pubkey binding helper directly, including the case where the presented public
// key no longer hashes to the advertised identifier.
func TestVerifyEnrolledIdentityRejectsTamperedFields(t *testing.T) {
	publicKey := make([]byte, hashSignatureBits*2*hashSignatureWordBytes)
	for i := range publicKey {
		publicKey[i] = byte(i)
	}
	pubKeyID := hashSigPubKeyID(publicKey)
	enrolled := identityEnrollment{
		NodeID:          "tampered-node",
		CertFingerprint: "cert-fp",
		HashSigKeyID:    "key-id",
		HashSigPubKeyID: pubKeyID,
		SignatureIndex:  9,
	}
	base := QuoteEnvelope{
		NodeID:          "tampered-node",
		CertFingerprint: "cert-fp",
		HashSigKeyID:    "key-id",
		HashSigPubKeyID: pubKeyID,
		SignatureIndex:  9,
		HashSigPublic:   publicKey,
	}

	if err := verifyEnrolledIdentity(base, enrolled); err != nil {
		t.Fatalf("matching binding should pass, got: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*QuoteEnvelope)
	}{
		{"public key identifier", func(e *QuoteEnvelope) { e.HashSigPubKeyID = "deadbeef" }},
		{"certificate fingerprint", func(e *QuoteEnvelope) { e.CertFingerprint = "deadbeef" }},
		{"hash-sig key id", func(e *QuoteEnvelope) { e.HashSigKeyID = "other-key" }},
		{"signature index", func(e *QuoteEnvelope) { e.SignatureIndex = 10 }},
		{"node id", func(e *QuoteEnvelope) { e.NodeID = "other-node" }},
		{"presented public key does not match identifier", func(e *QuoteEnvelope) {
			e.HashSigPublic = append([]byte(nil), publicKey...)
			e.HashSigPublic[0] ^= 0xff
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mutated := base
			mutated.HashSigPublic = append([]byte(nil), base.HashSigPublic...)
			tc.mutate(&mutated)
			if err := verifyEnrolledIdentity(mutated, enrolled); err == nil {
				t.Fatalf("expected rejection for tampered %s", tc.name)
			}
		})
	}
}

// TestSignStatefulHashDigestRefactorKeepsSignature guards the split that lets
// the per-index public key be fixed before the payload digest is computed: the
// refactored sign/derive path must produce byte-identical output to the
// original combined helper.
func TestSignStatefulHashDigestRefactorKeepsSignature(t *testing.T) {
	seed := [32]byte{0x5a, 0x01, 0x02, 0x03}
	index := uint64(17)
	digest := []byte("identity-binding refactor guard 0123456789abcdef")

	publicKey := buildHashSigPublicKey(seed, index)
	newSignature, err := signStatefulHashDigestWithPublicKey(seed, index, digest, publicKey)
	if err != nil {
		t.Fatalf("signStatefulHashDigestWithPublicKey: %v", err)
	}
	oldSignature, oldPublicKey := signStatefulHashDigest(seed, index, digest)
	if !bytes.Equal(newSignature, oldSignature) {
		t.Fatalf("refactored signer produced a different signature")
	}
	if !bytes.Equal(publicKey, oldPublicKey) {
		t.Fatalf("refactored public key derivation produced a different key")
	}
}

// --- helpers -------------------------------------------------------------

func mustXMSSAttestor(t *testing.T, nodeID string) *Attestor {
	t.Helper()
	t.Setenv("MOHAWK_TPM_IDENTITY_SIG_MODE", string(AttestationSignatureXMSS))
	attestor, err := getAttestor(nodeID)
	if err != nil {
		t.Fatalf("getAttestor(%q): %v", nodeID, err)
	}
	return attestor
}

func decodeTestQuote(t *testing.T, quote []byte) QuoteEnvelope {
	t.Helper()
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		t.Fatalf("unmarshal quote: %v", err)
	}
	return envelope
}

func mustParseTestCertPEM(t *testing.T, pemBytes []byte) *x509.Certificate {
	t.Helper()
	cert, err := parseCertificate(pemBytes)
	if err != nil {
		t.Fatalf("parse test certificate: %v", err)
	}
	return cert
}

func mustTestCert(t *testing.T, cert *x509.Certificate) *x509.Certificate {
	t.Helper()
	if cert == nil {
		t.Fatalf("nil test certificate")
	}
	return cert
}

// craftXMSSQuote builds a quote signed by signer's hash seed. When pubOverride
// is non-nil it is used as the public key (allowing another node's key to sign
// the victim's envelope); otherwise the key is derived for the envelope's index.
// With legacy=true the pre-fix payload (without the certificate fingerprint and
// XMSS public key identifier) is signed and those fields are left empty.
func craftXMSSQuote(t *testing.T, signer *Attestor, env QuoteEnvelope, pubOverride []byte, legacy bool) []byte {
	t.Helper()
	if env.CertificatePEM == nil {
		env.CertificatePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: signer.leafCert.Raw})
	}
	cert, err := parseCertificate(env.CertificatePEM)
	if err != nil {
		t.Fatalf("parse envelope certificate: %v", err)
	}
	if !legacy {
		if env.CertFingerprint == "" {
			env.CertFingerprint = certFingerprint(cert)
		}
		if env.HashSigKeyID == "" {
			env.HashSigKeyID = signer.hashKeyID
		}
	}
	// SignatureIndex is taken verbatim: a copied real quote may legitimately
	// carry index 0, and callers building from scratch pass an explicit index.
	publicKey := pubOverride
	if publicKey == nil {
		publicKey = buildHashSigPublicKey(signer.hashSeed, env.SignatureIndex)
	}
	env.HashSigPublic = publicKey
	env.HashSigPubKeyID = hashSigPubKeyID(publicKey)

	var digest []byte
	if legacy {
		digest, err = legacyPayloadDigest(env)
	} else {
		digest, err = env.payloadDigest()
	}
	if err != nil {
		t.Fatalf("payload digest: %v", err)
	}
	signature, err := signStatefulHashDigestWithPublicKey(signer.hashSeed, env.SignatureIndex, digest, publicKey)
	if err != nil {
		t.Fatalf("sign crafted quote: %v", err)
	}
	env.Signature = signature
	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatalf("marshal crafted quote: %v", err)
	}
	return raw
}

// legacyQuotePayload is the pre-fix signed payload structure. It exists only to
// build negative controls that reproduce what the old verifier accepted.
type legacyQuotePayload struct {
	NodeID         string    `json:"node_id"`
	PCRDigest      []byte    `json:"pcr_digest"`
	IssuedAt       time.Time `json:"issued_at"`
	ExpiresAt      time.Time `json:"expires_at"`
	SignatureAlgo  string    `json:"signature_algo,omitempty"`
	HashSigKeyID   string    `json:"hash_sig_key_id,omitempty"`
	SignatureIndex uint64    `json:"signature_index,omitempty"`
}

func legacyPayloadDigest(q QuoteEnvelope) ([]byte, error) {
	payload := legacyQuotePayload{
		NodeID:         q.NodeID,
		PCRDigest:      q.PCRDigest,
		IssuedAt:       q.IssuedAt,
		ExpiresAt:      q.ExpiresAt,
		SignatureAlgo:  q.SignatureAlgo,
		HashSigKeyID:   q.HashSigKeyID,
		SignatureIndex: q.SignatureIndex,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(encoded)
	return sum[:], nil
}

// legacyVerifyQuote reproduces the pre-fix Verify acceptance path: chain
// validation, nodeID/expiry checks, and a signature over the legacy payload,
// with no certificate-identity binding and no enrollment lookup.
func legacyVerifyQuote(nodeID string, quote []byte) error {
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		return err
	}
	if envelope.NodeID != nodeID {
		return fmt.Errorf("node mismatch: expected %s, got %s", nodeID, envelope.NodeID)
	}
	if time.Now().After(envelope.ExpiresAt) {
		return fmt.Errorf("attestation for %s expired", nodeID)
	}
	cert, err := parseCertificate(envelope.CertificatePEM)
	if err != nil {
		return err
	}
	authority, err := getAuthority()
	if err != nil {
		return err
	}
	pool := x509.NewCertPool()
	pool.AddCert(authority.cert)
	if _, err := cert.Verify(x509.VerifyOptions{Roots: pool, CurrentTime: time.Now()}); err != nil {
		return err
	}
	payload, err := legacyPayloadDigest(envelope)
	if err != nil {
		return err
	}
	mode := ParseAttestationSignatureMode(envelope.SignatureAlgo)
	if envelope.SignatureAlgo == "" {
		mode = AttestationSignatureRSA
	}
	switch mode {
	case AttestationSignatureRSA:
		pub, ok := cert.PublicKey.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("attestor certificate is not RSA")
		}
		return rsa.VerifyPSS(pub, crypto.SHA256, payload, envelope.Signature, nil)
	case AttestationSignatureXMSS:
		if len(envelope.HashSigPublic) == 0 {
			return fmt.Errorf("xmss verification failed: missing hash_sig_public")
		}
		return verifyStatefulHashSignature(payload, envelope.Signature, envelope.HashSigPublic)
	default:
		return fmt.Errorf("unsupported signature mode %q", envelope.SignatureAlgo)
	}
}

func forgetEnrollments(t *testing.T, nodeID string) {
	t.Helper()
	enrollmentMu.Lock()
	delete(enrollments, nodeID)
	enrollmentMu.Unlock()
}

func makeTestCert(t *testing.T, cn string, dnsNames []string, uris []*url.URL) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate test key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		DNSNames:     dnsNames,
		URIs:         uris,
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create test certificate: %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse test certificate: %v", err)
	}
	return cert
}
