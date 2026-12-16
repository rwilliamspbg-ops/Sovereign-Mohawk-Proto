package token

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
)

// buildLegacyECDSAData generates an ECDSA P-256 key and signs digest,
// returning the PKIX public key and ASN.1 signature as standard base64.
func buildLegacyECDSAData(t *testing.T, digest []byte) (publicKey string, signature string) {
	t.Helper()
	legacyPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("legacy keygen: %v", err)
	}
	legacySig, err := ecdsa.SignASN1(rand.Reader, legacyPriv, digest)
	if err != nil {
		t.Fatalf("legacy sign: %v", err)
	}
	legacyPubBytes, err := x509.MarshalPKIXPublicKey(&legacyPriv.PublicKey)
	if err != nil {
		t.Fatalf("marshal legacy pub key: %v", err)
	}
	return base64.StdEncoding.EncodeToString(legacyPubBytes), base64.StdEncoding.EncodeToString(legacySig)
}

// buildValidBundle produces a MigrationSignatureBundle with real ECDSA
// P-256 (legacy) and Ed25519 (pqc) signatures over the given digest.
//
// The PQC leg is deliberately labelled "ed25519": that is the only classical
// verifier wired into the PQC path. Labelling this Ed25519 key/signature
// "ml-dsa-*" was the vulnerability under test -- see
// TestVerifyMigrationSignatureBundle_MLDSALabelsRejected. Genuine ML-DSA
// bundles are built by buildValidMLDSABundle instead.
func buildValidBundle(t *testing.T, digest []byte) MigrationSignatureBundle {
	t.Helper()
	legacyPub, legacySig := buildLegacyECDSAData(t, digest)
	pqcPub, pqcPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("pqc keygen: %v", err)
	}
	pqcSig := ed25519.Sign(pqcPriv, digest)
	return MigrationSignatureBundle{
		LegacyAlgorithm: "ecdsa-p256-sha256",
		LegacyPublicKey: legacyPub,
		LegacySignature: legacySig,
		PQCAlgorithm:    "ed25519",
		PQCPublicKey:    base64.StdEncoding.EncodeToString(pqcPub),
		PQCSignature:    base64.StdEncoding.EncodeToString(pqcSig),
	}
}

// buildBundleWithPQCAlgorithm returns buildValidBundle with the PQC algorithm
// label overridden. The underlying key pair and signature are always Ed25519,
// so the helper lets a test pin the label independently of the algorithm that
// produced the signature -- which is exactly the confusion the ML-DSA rejection
// tests rely on.
func buildBundleWithPQCAlgorithm(t *testing.T, digest []byte, pqcAlgorithm string) MigrationSignatureBundle {
	t.Helper()
	bundle := buildValidBundle(t, digest)
	bundle.PQCAlgorithm = pqcAlgorithm
	return bundle
}

// mlDSATestCase wires one FIPS 204 parameter set to circl's implementation for
// tests. Keys are derived from fixed seeds (salted), so every test is
// reproducible and wrong-key/wrong-parameter negatives are deterministic.
type mlDSATestCase struct {
	label         string
	publicKeySize int
	signatureSize int
	newKeyPair    func(t *testing.T, salt int) (publicKey, privateKey []byte)
	sign          func(t *testing.T, privateKey, message []byte) []byte
}

// mlDSATestCases returns every supported ML-DSA parameter set in a stable order.
func mlDSATestCases() []mlDSATestCase {
	seedFor := func(label string, salt int) [32]byte {
		return sha256.Sum256([]byte(fmt.Sprintf("sovereign-mohawk/mldsa/test/%s/salt/%d", label, salt)))
	}
	withKeyPair := func(tc mlDSATestCase, newKey func(t *testing.T, seed *[32]byte) (publicKey, privateKey []byte)) mlDSATestCase {
		tc.newKeyPair = func(t *testing.T, salt int) (publicKey, privateKey []byte) {
			seed := seedFor(tc.label, salt)
			return newKey(t, &seed)
		}
		return tc
	}

	new44 := func(t *testing.T, seed *[32]byte) (publicKey, privateKey []byte) {
		t.Helper()
		pub, priv := mldsa44.NewKeyFromSeed(seed)
		pubBytes, err := pub.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-44 marshal public key: %v", err)
		}
		privBytes, err := priv.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-44 marshal private key: %v", err)
		}
		return pubBytes, privBytes
	}
	sign44 := func(t *testing.T, privateKey, message []byte) []byte {
		t.Helper()
		var sk mldsa44.PrivateKey
		if err := sk.UnmarshalBinary(privateKey); err != nil {
			t.Fatalf("ml-dsa-44 unmarshal private key: %v", err)
		}
		sig := make([]byte, mldsa44.SignatureSize)
		if err := mldsa44.SignTo(&sk, message, nil, false, sig); err != nil {
			t.Fatalf("ml-dsa-44 sign: %v", err)
		}
		return sig
	}

	new65 := func(t *testing.T, seed *[32]byte) (publicKey, privateKey []byte) {
		t.Helper()
		pub, priv := mldsa65.NewKeyFromSeed(seed)
		pubBytes, err := pub.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-65 marshal public key: %v", err)
		}
		privBytes, err := priv.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-65 marshal private key: %v", err)
		}
		return pubBytes, privBytes
	}
	sign65 := func(t *testing.T, privateKey, message []byte) []byte {
		t.Helper()
		var sk mldsa65.PrivateKey
		if err := sk.UnmarshalBinary(privateKey); err != nil {
			t.Fatalf("ml-dsa-65 unmarshal private key: %v", err)
		}
		sig := make([]byte, mldsa65.SignatureSize)
		if err := mldsa65.SignTo(&sk, message, nil, false, sig); err != nil {
			t.Fatalf("ml-dsa-65 sign: %v", err)
		}
		return sig
	}

	new87 := func(t *testing.T, seed *[32]byte) (publicKey, privateKey []byte) {
		t.Helper()
		pub, priv := mldsa87.NewKeyFromSeed(seed)
		pubBytes, err := pub.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-87 marshal public key: %v", err)
		}
		privBytes, err := priv.MarshalBinary()
		if err != nil {
			t.Fatalf("ml-dsa-87 marshal private key: %v", err)
		}
		return pubBytes, privBytes
	}
	sign87 := func(t *testing.T, privateKey, message []byte) []byte {
		t.Helper()
		var sk mldsa87.PrivateKey
		if err := sk.UnmarshalBinary(privateKey); err != nil {
			t.Fatalf("ml-dsa-87 unmarshal private key: %v", err)
		}
		sig := make([]byte, mldsa87.SignatureSize)
		if err := mldsa87.SignTo(&sk, message, nil, false, sig); err != nil {
			t.Fatalf("ml-dsa-87 sign: %v", err)
		}
		return sig
	}

	return []mlDSATestCase{
		withKeyPair(mlDSATestCase{label: "ml-dsa-44", publicKeySize: mldsa44.PublicKeySize, signatureSize: mldsa44.SignatureSize, sign: sign44}, new44),
		withKeyPair(mlDSATestCase{label: "ml-dsa-65", publicKeySize: mldsa65.PublicKeySize, signatureSize: mldsa65.SignatureSize, sign: sign65}, new65),
		withKeyPair(mlDSATestCase{label: "ml-dsa-87", publicKeySize: mldsa87.PublicKeySize, signatureSize: mldsa87.SignatureSize, sign: sign87}, new87),
	}
}

// mlDSATestCaseByLabel returns the test case for label, failing if it is not a
// supported parameter set.
func mlDSATestCaseByLabel(t *testing.T, label string) mlDSATestCase {
	t.Helper()
	for _, tc := range mlDSATestCases() {
		if tc.label == label {
			return tc
		}
	}
	t.Fatalf("unknown ML-DSA test label %q", label)
	return mlDSATestCase{}
}

// buildValidMLDSABundle returns a complete dual-signature bundle whose PQC leg
// is a genuine ML-DSA signature over digest for tc's parameter set. The legacy
// leg is ECDSA P-256, exactly like buildValidBundle.
func buildValidMLDSABundle(t *testing.T, digest []byte, tc mlDSATestCase) MigrationSignatureBundle {
	t.Helper()
	legacyPub, legacySig := buildLegacyECDSAData(t, digest)
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)
	return MigrationSignatureBundle{
		LegacyAlgorithm: "ecdsa-p256-sha256",
		LegacyPublicKey: legacyPub,
		LegacySignature: legacySig,
		PQCAlgorithm:    tc.label,
		PQCPublicKey:    base64.StdEncoding.EncodeToString(publicKey),
		PQCSignature:    base64.StdEncoding.EncodeToString(signature),
	}
}

// --- MigrationSigningDigest --------------------------------------------------

func TestMigrationSigningDigestDeterministicAndFixedLength(t *testing.T) {
	d1, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "idem", 1)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	d2, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "idem", 1)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if len(d1) != 32 {
		t.Fatalf("expected 32-byte sha256 digest, got %d", len(d1))
	}
	if string(d1) != string(d2) {
		t.Fatal("expected identical inputs to produce identical digests")
	}
}

func TestMigrationSigningDigestSymbolCaseInsensitive(t *testing.T) {
	lower, err := MigrationSigningDigest("mhc", "legacy", "pqc", 100, "memo", "idem", 1)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	upper, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "idem", 1)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if string(lower) != string(upper) {
		t.Fatal("expected symbol casing to be normalized before digesting")
	}
}

func TestMigrationSigningDigestSensitiveToEachField(t *testing.T) {
	base, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "idem", 1)
	if err != nil {
		t.Fatalf("base digest: %v", err)
	}
	variants := map[string][]byte{}
	mustDigest := func(name, symbol, legacy, pqc string, amount int64, memo, idem string, nonce uint64) {
		d, err := MigrationSigningDigest(symbol, legacy, pqc, amount, memo, idem, nonce)
		if err != nil {
			t.Fatalf("%s digest: %v", name, err)
		}
		variants[name] = d
	}
	mustDigest("legacy-account", "MHC", "legacy-2", "pqc", 100, "memo", "idem", 1)
	mustDigest("pqc-account", "MHC", "legacy", "pqc-2", 100, "memo", "idem", 1)
	mustDigest("amount", "MHC", "legacy", "pqc", 101, "memo", "idem", 1)
	mustDigest("memo", "MHC", "legacy", "pqc", 100, "memo-2", "idem", 1)
	mustDigest("idempotency", "MHC", "legacy", "pqc", 100, "memo", "idem-2", 1)
	mustDigest("nonce", "MHC", "legacy", "pqc", 100, "memo", "idem", 2)

	for name, d := range variants {
		if string(d) == string(base) {
			t.Errorf("expected changing %q to change the digest", name)
		}
	}
}

// --- verifyMigrationSignatureBundle (unexported) -----------------------------

func TestVerifyMigrationSignatureBundle_EmptyBundleIsRejected(t *testing.T) {
	// Regression test for a fixed security bug: an empty bundle used to be
	// treated as "not enabled" and passed with no error at all, which let
	// MigrateWithDualSignatureCryptographic authorize an unverified
	// migration (see TestMigrateWithDualSignatureCryptographic_EmptyBundleIsRejected
	// in ledger_test.go). It must now be rejected outright.
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	if err := verifyMigrationSignatureBundle(digest, MigrationSignatureBundle{}); err == nil {
		t.Fatal("expected an empty bundle to be rejected, got nil error")
	}
}

func TestVerifyMigrationSignatureBundle_IncompleteBundleErrors(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	bundle.LegacySignature = "" // enabled (PQC sig present) but now incomplete
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected an incomplete-but-enabled bundle to fail")
	}
}

func TestVerifyMigrationSignatureBundle_ValidBundleSucceeds(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
		t.Fatalf("expected valid bundle to verify, got: %v", err)
	}
}

func TestVerifyMigrationSignatureBundle_TamperedLegacySignatureFails(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	raw, err := base64.StdEncoding.DecodeString(bundle.LegacySignature)
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	raw[0] ^= 0xFF
	bundle.LegacySignature = base64.StdEncoding.EncodeToString(raw)
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected tampered legacy signature to fail verification")
	}
}

func TestVerifyMigrationSignatureBundle_TamperedPQCSignatureFails(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	raw, err := base64.StdEncoding.DecodeString(bundle.PQCSignature)
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	raw[0] ^= 0xFF
	bundle.PQCSignature = base64.StdEncoding.EncodeToString(raw)
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected tampered pqc signature to fail verification")
	}
}

func TestVerifyMigrationSignatureBundle_WrongDigestFails(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	otherDigest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 101, "memo", "", 0)
	if err != nil {
		t.Fatalf("other digest: %v", err)
	}
	if err := verifyMigrationSignatureBundle(otherDigest, bundle); err == nil {
		t.Fatal("expected signature bound to a different digest to fail")
	}
}

func TestVerifyMigrationSignatureBundle_UnsupportedLegacyAlgorithm(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	bundle.LegacyAlgorithm = "rsa-pss"
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected unsupported legacy algorithm to fail")
	}
}

func TestVerifyMigrationSignatureBundle_UnsupportedPQCAlgorithm(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	bundle.PQCAlgorithm = "falcon-512"
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected unsupported pqc algorithm to fail")
	}
}

func TestVerifyMigrationSignatureBundle_WrongLengthPQCSignatureFails(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	bundle.PQCSignature = base64.StdEncoding.EncodeToString([]byte("too-short"))
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected wrong-length pqc signature to fail")
	}
}

// --- decodeMaterial ------------------------------------------------------------

func TestDecodeMaterial(t *testing.T) {
	raw := []byte{0x01, 0x02, 0x03, 0xFF}
	pemBlock := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: raw}))

	tests := []struct {
		name    string
		input   string
		wantErr bool
	}{
		{"std base64", base64.StdEncoding.EncodeToString(raw), false},
		{"raw unpadded base64", base64.RawStdEncoding.EncodeToString(raw), false},
		{"hex no prefix", hex.EncodeToString(raw), false},
		{"hex with 0x prefix", "0x" + hex.EncodeToString(raw), false},
		{"pem block", pemBlock, false},
		{"empty string", "", true},
		{"whitespace only", "   ", true},
		{"garbage", "not-valid-material!!", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoded, err := decodeMaterial(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error decoding %q", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error decoding %q: %v", tt.input, err)
			}
			if len(decoded) == 0 {
				t.Fatalf("expected non-empty decoded material for %q", tt.input)
			}
		})
	}
}

// --- parseECDSAP256PublicKey ----------------------------------------------------

func TestParseECDSAP256PublicKey_PKIXEncoded(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal pub key: %v", err)
	}
	pub, err := parseECDSAP256PublicKey(der)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !pub.Equal(&priv.PublicKey) {
		t.Fatal("parsed public key does not match original")
	}
}

func TestParseECDSAP256PublicKey_RawUncompressedPoint(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	raw := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y) //nolint:staticcheck // exercising legacy uncompressed-point path
	pub, err := parseECDSAP256PublicKey(raw)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !pub.Equal(&priv.PublicKey) {
		t.Fatal("parsed public key does not match original")
	}
}

func TestParseECDSAP256PublicKey_InvalidLength(t *testing.T) {
	if _, err := parseECDSAP256PublicKey([]byte{0x04, 0x01, 0x02}); err == nil {
		t.Fatal("expected invalid-length key to fail")
	}
}

func TestParseECDSAP256PublicKey_InvalidPrefix(t *testing.T) {
	buf := make([]byte, 65)
	buf[0] = 0x02 // compressed-point prefix, not supported by this raw path
	if _, err := parseECDSAP256PublicKey(buf); err == nil {
		t.Fatal("expected non-0x04-prefixed key to fail")
	}
}

func TestParseECDSAP256PublicKey_PointNotOnCurve(t *testing.T) {
	buf := make([]byte, 65)
	buf[0] = 0x04
	for i := 1; i < 65; i++ {
		buf[i] = 0x01
	}
	if _, err := parseECDSAP256PublicKey(buf); err == nil {
		t.Fatal("expected point not on curve to fail")
	}
}

// --- parseEd25519PublicKey ----------------------------------------------------

func TestParseEd25519PublicKey_RawSize(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	parsed, err := parseEd25519PublicKey(pub)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if string(parsed) != string(pub) {
		t.Fatal("parsed key does not match original")
	}
}

func TestParseEd25519PublicKey_PKIXEncoded(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal pub key: %v", err)
	}
	parsed, err := parseEd25519PublicKey(der)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if string(parsed) != string(pub) {
		t.Fatal("parsed key does not match original")
	}
}

func TestParseEd25519PublicKey_InvalidSize(t *testing.T) {
	if _, err := parseEd25519PublicKey([]byte{0x01, 0x02, 0x03}); err == nil {
		t.Fatal("expected invalid-size key to fail")
	}
}

// --- verifyECDSASignature -----------------------------------------------------

func TestVerifyECDSASignature_ASN1AndRawForms(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	digest := []byte("0123456789abcdef0123456789abcdef")[:32]

	asn1Sig, err := ecdsa.SignASN1(rand.Reader, priv, digest)
	if err != nil {
		t.Fatalf("sign asn1: %v", err)
	}
	if !verifyECDSASignature(&priv.PublicKey, digest, asn1Sig) {
		t.Fatal("expected ASN.1 signature to verify")
	}

	r, s, err := ecdsa.Sign(rand.Reader, priv, digest)
	if err != nil {
		t.Fatalf("sign raw: %v", err)
	}
	raw := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	if !verifyECDSASignature(&priv.PublicKey, digest, raw) {
		t.Fatal("expected raw r||s signature to verify")
	}
}

func TestVerifyECDSASignature_InvalidRejected(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	digest := []byte("0123456789abcdef0123456789abcdef")[:32]
	if verifyECDSASignature(&priv.PublicKey, digest, []byte("too-short")) {
		t.Fatal("expected malformed signature to be rejected")
	}
	if verifyECDSASignature(&priv.PublicKey, digest, make([]byte, 64)) {
		t.Fatal("expected all-zero raw signature to be rejected")
	}
}

// --- algorithm label policy: ML-DSA rejected, Ed25519 classical-only --------

// TestVerifyMigrationSignatureBundle_MLDSALabelsRejected is the key negative
// control for the ML-DSA label defect: a genuine Ed25519 key pair and
// signature must NOT satisfy a bundle labelled with any ML-DSA algorithm.
// Before the fix every one of these labels was accepted by an Ed25519-only
// "compat" path, so an ML-DSA label could be smuggled past the PQC gate with
// a non-ML-DSA signature. With real ML-DSA verification, the concrete labels
// now fail as verification errors (the Ed25519 key/size is wrong for the
// parameter set), while the labels that name no parameter set -- and the
// deprecated compat alias -- still fail with ErrMLDSANotImplemented. All six
// remain rejected.
func TestVerifyMigrationSignatureBundle_MLDSALabelsRejected(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	t.Run("concrete_parameter_sets_reject_ed25519_material", func(t *testing.T) {
		for _, algo := range []string{"ml-dsa-44", "ml-dsa-65", "ml-dsa-87"} {
			t.Run(algo, func(t *testing.T) {
				bundle := buildBundleWithPQCAlgorithm(t, digest, algo)
				err := verifyMigrationSignatureBundle(digest, bundle)
				if err == nil {
					t.Fatalf("expected ML-DSA label %q to reject Ed25519 material, got nil", algo)
				}
				if errors.Is(err, ErrMLDSANotImplemented) {
					t.Errorf("expected %q to fail as an ML-DSA verification error, not be reported unimplemented", algo)
				}
				if !strings.Contains(err.Error(), algo) {
					t.Errorf("error for %q should name the rejected label, got: %v", algo, err)
				}
			})
		}
	})
	t.Run("unparameterized_and_compat_labels_rejected", func(t *testing.T) {
		for _, algo := range []string{"ml-dsa", "mldsa", "mldsa-ed25519-compat"} {
			t.Run(algo, func(t *testing.T) {
				bundle := buildBundleWithPQCAlgorithm(t, digest, algo)
				err := verifyMigrationSignatureBundle(digest, bundle)
				if err == nil {
					t.Fatalf("expected ML-DSA label %q to be rejected, got nil", algo)
				}
				if !errors.Is(err, ErrMLDSANotImplemented) {
					t.Errorf("expected ErrMLDSANotImplemented for %q, got: %v", algo, err)
				}
				if !strings.Contains(err.Error(), algo) {
					t.Errorf("error for %q should name the rejected label, got: %v", algo, err)
				}
			})
		}
	})
}

// TestVerifyPQCSignatureCompat_Ed25519UnderMLDSALabelRejected pins the defect
// at the verifier level: the same Ed25519 key/signature verifies under the
// explicit classical label and is rejected under every ML-DSA label.
func TestVerifyPQCSignatureCompat_Ed25519UnderMLDSALabelRejected(t *testing.T) {
	digest := []byte("0123456789abcdef0123456789abcdef0123456789")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	sig := ed25519.Sign(priv, digest)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	sigB64 := base64.StdEncoding.EncodeToString(sig)

	// Control: the identical material is accepted under the classical label.
	if err := verifyPQCSignatureCompat(digest, "ed25519", pubB64, sigB64); err != nil {
		t.Fatalf("control: Ed25519 under \"ed25519\" should verify, got: %v", err)
	}

	// Concrete parameter sets are implemented, so the Ed25519 key/signature
	// must fail as a real ML-DSA verification error (wrong key type/size),
	// not be reported as unimplemented.
	for _, algo := range []string{"ml-dsa-44", "ml-dsa-65", "ml-dsa-87"} {
		err := verifyPQCSignatureCompat(digest, algo, pubB64, sigB64)
		if err == nil {
			t.Errorf("expected %q to reject a genuine Ed25519 signature, got nil", algo)
			continue
		}
		if errors.Is(err, ErrMLDSANotImplemented) {
			t.Errorf("expected %q to fail as an ML-DSA verification error, not be reported unimplemented", algo)
		}
		if !strings.Contains(err.Error(), algo) {
			t.Errorf("error for %q should name the rejected label, got: %v", algo, err)
		}
	}

	// Labels with no concrete parameter set, and the deprecated compat alias,
	// remain unimplemented and must not fall through to Ed25519.
	for _, algo := range []string{"ml-dsa", "mldsa", "mldsa-ed25519-compat"} {
		err := verifyPQCSignatureCompat(digest, algo, pubB64, sigB64)
		if err == nil {
			t.Errorf("expected %q to reject a genuine Ed25519 signature, got nil", algo)
			continue
		}
		if !errors.Is(err, ErrMLDSANotImplemented) {
			t.Errorf("expected ErrMLDSANotImplemented for %q, got: %v", algo, err)
		}
	}
}

// TestVerifyPQCSignatureCompat_MLDSALabelRejectedBeforeKeyParsing was
// replaced by TestVerifyPQCSignatureCompat_MLDALengthAloneIsNotSufficient:
// with real ML-DSA verification, correctly sized but invalid ML-DSA-65
// material must be rejected by the verifier (not reported unimplemented), and
// a truncated signature must produce an explicit size error. That test is the
// direct successor and keeps the "length alone is not sufficient" control.

// TestVerifyPQCSignatureCompat_EmptyAlgorithmRejectedWithoutDefaultingToMLDSA
// pins that an empty label is an error: the previous behaviour defaulted it to
// "ml-dsa-65", i.e. silently selected the PQC path for an unlabeled bundle.
func TestVerifyPQCSignatureCompat_EmptyAlgorithmRejectedWithoutDefaultingToMLDSA(t *testing.T) {
	digest := []byte("0123456789abcdef0123456789abcdef0123456789")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen: %v", err)
	}
	sig := ed25519.Sign(priv, digest)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	sigB64 := base64.StdEncoding.EncodeToString(sig)

	err = verifyPQCSignatureCompat(digest, "", pubB64, sigB64)
	if err == nil {
		t.Fatal("expected an empty PQC algorithm label to be rejected")
	}
	if errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatal("empty algorithm must not silently default to ML-DSA")
	}
	if !strings.Contains(err.Error(), "required") {
		t.Errorf("expected an explicit 'algorithm is required' error, got: %v", err)
	}

	// A genuine ML-DSA-65 signature must not be selected by an empty label
	// either: the missing label is an error, not a default to ML-DSA-65.
	mlDSATC := mlDSATestCaseByLabel(t, "ml-dsa-65")
	mlDSAPub, mlDSAPriv := mlDSATC.newKeyPair(t, 0)
	mlDSASig := mlDSATC.sign(t, mlDSAPriv, digest)
	err = verifyPQCSignatureCompat(digest, "",
		base64.StdEncoding.EncodeToString(mlDSAPub),
		base64.StdEncoding.EncodeToString(mlDSASig))
	if err == nil {
		t.Fatal("expected an empty PQC algorithm label to be rejected even with a genuine ML-DSA-65 signature")
	}
	if errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatal("empty algorithm must not be reported as unimplemented ML-DSA")
	}
	if !strings.Contains(err.Error(), "required") {
		t.Errorf("expected an explicit 'algorithm is required' error, got: %v", err)
	}
}

// TestVerifyMigrationSignatureBundle_Ed25519ClassicalLabelAccepted is the
// positive control: Ed25519 under its explicit classical label still verifies,
// including case and whitespace tolerance in the label.
func TestVerifyMigrationSignatureBundle_Ed25519ClassicalLabelAccepted(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	for _, algo := range []string{"ed25519", "Ed25519", "  ed25519  "} {
		bundle := buildBundleWithPQCAlgorithm(t, digest, algo)
		if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
			t.Errorf("expected Ed25519 under classical label %q to verify, got: %v", algo, err)
		}
	}
}

// TestVerifyMigrationSignatureBundle_RejectsUnknownNonMLDSAlgorithm keeps the
// old unsupported-algorithm behavior for schemes that are neither Ed25519 nor
// ML-DSA (e.g. Falcon), so the rejection is not a blanket "anything but
// ed25519 passes".
func TestVerifyMigrationSignatureBundle_RejectsUnknownNonMLDSAlgorithm(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	for _, algo := range []string{"falcon-512", "dilithium3", "rsa-pss"} {
		bundle := buildBundleWithPQCAlgorithm(t, digest, algo)
		if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
			t.Errorf("expected unsupported algorithm %q to be rejected", algo)
		}
	}
}

func TestVerifyMigrationSignatureBundle_RejectsUnknownJunkPublicKey(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	bundle := buildValidBundle(t, digest)
	bundle.LegacyPublicKey = strings.Repeat("z", 10) // undecodable
	if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
		t.Fatal("expected undecodable legacy public key to fail")
	}
}

// --- ML-DSA verification (circl) ---------------------------------------------

// TestVerifyMigrationSignatureBundle_MLDSA446587ValidBundlesAccept is the
// positive control for real ML-DSA verification: a complete bundle with a
// genuine ML-DSA-44/65/87 PQC leg (circl-generated keys, signed over the
// canonical digest) must verify. This is what the old #558 rejection could not
// do. circl v1.6.3's checked-in ACVP sigVer corpus only passes the packages'
// internal compatibility path, not the public mldsaXX.Verify API, so the
// positive uses deterministic fixed-seed sign/verify round-trips; the negative
// controls below pin the label/key/parameter bindings independently.
func TestVerifyMigrationSignatureBundle_MLDSA446587ValidBundlesAccept(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			bundle := buildValidMLDSABundle(t, digest, tc)
			if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
				t.Fatalf("expected genuine %s bundle to verify, got: %v", tc.label, err)
			}
		})
	}
}

// TestMLDSATestCaseKeysHavePackedSizes guards the test fixtures themselves:
// each generated key/signature must match the packed FIPS 204 sizes the
// verifier expects, so a wrong circl constant cannot silently turn a positive
// or negative into a size-mismatch path.
func TestMLDSATestCaseKeysHavePackedSizes(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			if len(publicKey) != tc.publicKeySize {
				t.Fatalf("%s public key is %d bytes, want %d", tc.label, len(publicKey), tc.publicKeySize)
			}
			if len(privateKey) == 0 {
				t.Fatalf("%s private key is empty", tc.label)
			}
			signature := tc.sign(t, privateKey, []byte("packed-size check"))
			if len(signature) != tc.signatureSize {
				t.Fatalf("%s signature is %d bytes, want %d", tc.label, len(signature), tc.signatureSize)
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_MLDAWrongKeyRejected is the wrong-key negative:
// a genuine signature by one key must not verify under a different key of the
// same parameter set.
func TestVerifyPQCSignatureCompat_MLDAWrongKeyRejected(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			digest := []byte("sovereign-mohawk ml-dsa wrong-key negative control")
			_, privA := tc.newKeyPair(t, 0)
			pubB, _ := tc.newKeyPair(t, 1)
			signature := tc.sign(t, privA, digest)

			err := verifyPQCSignatureCompat(digest, tc.label,
				base64.StdEncoding.EncodeToString(pubB),
				base64.StdEncoding.EncodeToString(signature))
			if err == nil {
				t.Fatalf("expected %s signature by a different key to be rejected", tc.label)
			}
			if !strings.Contains(err.Error(), tc.label) {
				t.Errorf("error should name %q, got: %v", tc.label, err)
			}
			if !strings.Contains(err.Error(), "verification failed") {
				t.Errorf("expected a verification failure, got: %v", err)
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_MLDAWrongParameterSetRejected is the
// wrong-parameter negative: a genuine ML-DSA-XX signature must not verify
// under a different ML-DSA label, even though all three are implemented.
func TestVerifyPQCSignatureCompat_MLDAWrongParameterSetRejected(t *testing.T) {
	cases := mlDSATestCases()
	for _, signer := range cases {
		for _, verifier := range cases {
			if signer.label == verifier.label {
				continue
			}
			t.Run(signer.label+"_as_"+verifier.label, func(t *testing.T) {
				digest := []byte("sovereign-mohawk ml-dsa wrong-parameter-set negative control")
				publicKey, privateKey := signer.newKeyPair(t, 0)
				signature := signer.sign(t, privateKey, digest)

				err := verifyPQCSignatureCompat(digest, verifier.label,
					base64.StdEncoding.EncodeToString(publicKey),
					base64.StdEncoding.EncodeToString(signature))
				if err == nil {
					t.Fatalf("expected %s signature under %s label to be rejected", signer.label, verifier.label)
				}
				if !strings.Contains(err.Error(), verifier.label) {
					t.Errorf("error should name %q, got: %v", verifier.label, err)
				}
				// The packed sizes differ per parameter set, so this must fail as
				// an explicit size mismatch rather than a coincidental verify.
				if !strings.Contains(err.Error(), "signature is") && !strings.Contains(err.Error(), "public key is") {
					t.Errorf("expected an explicit size mismatch, got: %v", err)
				}
			})
		}
	}
}

// TestVerifyPQCSignatureCompat_MLDATamperedSignatureRejected flips a byte in a
// genuine signature and requires rejection by the real verifier.
func TestVerifyPQCSignatureCompat_MLDATamperedSignatureRejected(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			digest := []byte("sovereign-mohawk ml-dsa tamper negative control")
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)
			signature[0] ^= 0xFF

			err := verifyPQCSignatureCompat(digest, tc.label,
				base64.StdEncoding.EncodeToString(publicKey),
				base64.StdEncoding.EncodeToString(signature))
			if err == nil {
				t.Fatalf("expected tampered %s signature to be rejected", tc.label)
			}
			if !strings.Contains(err.Error(), "verification failed") {
				t.Errorf("expected a verification failure, got: %v", err)
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_MLDAGenericLabelDoesNotDefaultToParameterSet
// pins that a genuine ML-DSA-65 signature under the generic "ml-dsa" label is
// not silently verified as ML-DSA-65 (and not as Ed25519): the label names no
// parameter set, so it is rejected as unimplemented.
func TestVerifyPQCSignatureCompat_MLDAGenericLabelDoesNotDefaultToParameterSet(t *testing.T) {
	for _, label := range []string{"ml-dsa", "mldsa"} {
		t.Run(label, func(t *testing.T) {
			digest := []byte("sovereign-mohawk ml-dsa generic label negative control")
			tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)

			err := verifyPQCSignatureCompat(digest, label,
				base64.StdEncoding.EncodeToString(publicKey),
				base64.StdEncoding.EncodeToString(signature))
			if !errors.Is(err, ErrMLDSANotImplemented) {
				t.Fatalf("expected %q to be rejected as unimplemented rather than defaulting to a parameter set, got: %v", label, err)
			}
			if strings.Contains(err.Error(), "verification failed") {
				t.Fatalf("generic label must not run a parameter-set verification: %v", err)
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_CompatAliasNeverSatisfied pins that the legacy
// mldsa-ed25519-compat alias is never remapped to a real parameter set and
// never satisfied by Ed25519.
func TestVerifyPQCSignatureCompat_CompatAliasNeverSatisfied(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa compat alias negative control")

	// A genuine ML-DSA-65 signature must not be silently remapped to the alias.
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)
	err := verifyPQCSignatureCompat(digest, "mldsa-ed25519-compat",
		base64.StdEncoding.EncodeToString(publicKey),
		base64.StdEncoding.EncodeToString(signature))
	if !errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected the deprecated compat alias to reject a genuine ML-DSA-65 signature, got: %v", err)
	}

	// Ed25519 material must remain rejected under the alias.
	edPub, edPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	edSig := ed25519.Sign(edPriv, digest)
	err = verifyPQCSignatureCompat(digest, "mldsa-ed25519-compat",
		base64.StdEncoding.EncodeToString(edPub),
		base64.StdEncoding.EncodeToString(edSig))
	if !errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected Ed25519 material under the compat alias to be rejected, got: %v", err)
	}
}

// TestVerifyPQCSignatureCompat_MLDALengthAloneIsNotSufficient uses correctly
// sized but all-zero ML-DSA-65 key/signature material: the verifier must run
// and reject it, and a truncated signature must produce an explicit size error.
// Length alone is never sufficient.
func TestVerifyPQCSignatureCompat_MLDALengthAloneIsNotSufficient(t *testing.T) {
	digest := bytes.Repeat([]byte{0x42}, 32)
	publicKey := base64.StdEncoding.EncodeToString(make([]byte, mldsa65.PublicKeySize))
	signature := base64.StdEncoding.EncodeToString(make([]byte, mldsa65.SignatureSize))

	err := verifyPQCSignatureCompat(digest, "ml-dsa-65", publicKey, signature)
	if err == nil {
		t.Fatal("expected correctly sized but all-zero ML-DSA-65 key/signature to be rejected")
	}
	if errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected a real verification failure, got unimplemented: %v", err)
	}
	if !strings.Contains(err.Error(), "verification failed") && !strings.Contains(err.Error(), "public key") {
		t.Errorf("expected a verification/key failure, got: %v", err)
	}

	truncated := base64.StdEncoding.EncodeToString(make([]byte, mldsa65.SignatureSize-1))
	err = verifyPQCSignatureCompat(digest, "ml-dsa-65", publicKey, truncated)
	if err == nil {
		t.Fatal("expected a truncated ML-DSA-65 signature to be rejected")
	}
	if !strings.Contains(err.Error(), "signature is") {
		t.Errorf("expected an explicit truncated-signature size error, got: %v", err)
	}
}
