package token

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"
)

// hexEncodeForms returns the hex encodings of raw: plain, 0x-prefixed, and
// uppercase. Hex text is also valid base64, which is why the decoder has to
// disambiguate by length instead of trying base64 first.
func hexEncodeForms(raw []byte) map[string]string {
	encoded := hex.EncodeToString(raw)
	return map[string]string{
		"hex":           encoded,
		"hex 0x prefix": "0x" + encoded,
		"hex uppercase": strings.ToUpper(encoded),
	}
}

// TestDecodeMaterial ports the old single-function decoder table to the
// length-disambiguated reader: every accepted encoding must yield the original
// bytes, and empty/whitespace/garbage values must still be rejected.
func TestDecodeMaterial(t *testing.T) {
	raw := []byte{0x01, 0x02, 0x03, 0xFF, 0x4A, 0x5B, 0x6C, 0x7D}
	const size = 8
	pemBlock := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: raw}))

	tests := []struct {
		name  string
		input string
		want  []byte
	}{
		{"std base64", base64.StdEncoding.EncodeToString(raw), raw},
		{"raw unpadded base64", base64.RawStdEncoding.EncodeToString(raw), raw},
		{"hex no prefix", hex.EncodeToString(raw), raw},
		{"hex with 0x prefix", "0x" + hex.EncodeToString(raw), raw},
		{"hex uppercase", strings.ToUpper(hex.EncodeToString(raw)), raw},
		{"pem block", pemBlock, raw},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decoded, err := exactMaterialReading(tt.input, size)
			if err != nil {
				t.Fatalf("unexpected error decoding %q: %v", tt.input, err)
			}
			if !bytes.Equal(decoded, tt.want) {
				t.Fatalf("decoded %q to %d bytes, want the original %d", tt.input, len(decoded), len(tt.want))
			}
		})
	}

	for _, input := range []string{"", "   ", "not-valid-material!!"} {
		t.Run("rejects "+input, func(t *testing.T) {
			if _, err := exactMaterialReading(input, size); err == nil {
				t.Fatalf("expected error decoding %q", input)
			}
		})
	}
}

// TestMaterialReadingsHexAndBase64Overlap pins why the decoder cannot simply
// try base64 first: a hex encoding is itself valid base64 and decodes to 1.5x
// the plaintext length, so base64-first misroutes hex material.
func TestMaterialReadingsHexAndBase64Overlap(t *testing.T) {
	raw := bytes.Repeat([]byte{0xA5, 0x5A}, 100) // hex digits only, so the hex string is valid base64
	hexValue := hex.EncodeToString(raw)

	readings := materialReadings(hexValue)
	if len(readings) != 2 {
		t.Fatalf("expected a hex reading and a base64 reading for %d hex chars, got %d", len(hexValue), len(readings))
	}
	if !bytes.Equal(readings[0], raw) {
		t.Error("first reading is not the hex decoding")
	}
	base64Decoded, err := base64.StdEncoding.DecodeString(hexValue)
	if err != nil {
		t.Fatalf("hex value should be valid base64: %v", err)
	}
	if !bytes.Equal(readings[1], base64Decoded) {
		t.Error("second reading is not the base64 decoding")
	}
	if len(base64Decoded) <= len(raw) {
		t.Errorf("base64(hex) length = %d, want more than the %d-byte plaintext", len(base64Decoded), len(raw))
	}
}

// TestExactMaterialReadingSelectsEncoding pins the disambiguator: for every
// encoding of a packed ml-dsa-65 public key, the reading of exactly 1952 bytes
// is the original key, including hex (which is also valid base64) and PEM.
func TestExactMaterialReadingSelectsEncoding(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, _ := tc.newKeyPair(t, 0)
	if len(publicKey) != tc.publicKeySize {
		t.Fatalf("public key is %d bytes, want %d", len(publicKey), tc.publicKeySize)
	}
	hexValue := hex.EncodeToString(publicKey)
	if base64Decoded, err := base64.StdEncoding.DecodeString(hexValue); err != nil || len(base64Decoded) == len(publicKey) {
		t.Fatalf("precondition: base64(hex key) should not be %d bytes (err=%v, len=%d)", len(publicKey), err, len(base64Decoded))
	}

	tests := []struct {
		name string
		raw  string
	}{
		{"hex", hexValue},
		{"hex 0x prefix", "0x" + hexValue},
		{"hex uppercase", strings.ToUpper(hexValue)},
		{"base64 std", base64.StdEncoding.EncodeToString(publicKey)},
		{"base64 raw", base64.RawStdEncoding.EncodeToString(publicKey)},
		{"pem", string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA PUBLIC KEY", Bytes: publicKey}))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := exactMaterialReading(tt.raw, tc.publicKeySize)
			if err != nil {
				t.Fatalf("exactMaterialReading(%s, %d): %v", tt.name, tc.publicKeySize, err)
			}
			if !bytes.Equal(got, publicKey) {
				t.Errorf("%s decoded to the wrong %d bytes", tt.name, len(publicKey))
			}
		})
	}
}

// TestExactMaterialReadingRejectsWrongSize pins that material decoding to a
// different length is rejected rather than accepted under the wrong reading.
func TestExactMaterialReadingRejectsWrongSize(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, _ := tc.newKeyPair(t, 0)
	oversized := append(append([]byte(nil), publicKey...), 0x00)

	tests := []struct {
		name string
		raw  string
	}{
		{"hex truncated", hex.EncodeToString(publicKey[:len(publicKey)-1])},
		{"base64 truncated", base64.StdEncoding.EncodeToString(publicKey[:len(publicKey)-1])},
		{"hex oversized", hex.EncodeToString(oversized)},
		{"base64 oversized", base64.StdEncoding.EncodeToString(oversized)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := exactMaterialReading(tt.raw, tc.publicKeySize); err == nil {
				t.Fatal("expected wrong-size material to be rejected")
			}
		})
	}
}

// TestMaterialReadingsRejectsUndecodable pins that empty, whitespace-only, and
// non-material values yield no readings (and are rejected, not defaulted).
func TestMaterialReadingsRejectsUndecodable(t *testing.T) {
	for _, raw := range []string{"", "   ", "not-valid-material!!"} {
		if readings := materialReadings(raw); len(readings) != 0 {
			t.Errorf("materialReadings(%q) returned %d readings, want 0", raw, len(readings))
		}
		if _, err := exactMaterialReading(raw, 32); err == nil {
			t.Errorf("exactMaterialReading(%q, 32) succeeded, want error", raw)
		}
	}
	// "0x" is valid raw base64 (one byte), so it is not undecodable, but it
	// must not satisfy a real key length.
	if _, err := exactMaterialReading("0x", 32); err == nil {
		t.Error(`exactMaterialReading("0x", 32) succeeded, want error`)
	}
}

// TestDecodeMLDSAMaterialHexAndBase64 pins the field-level decoder: hex and
// base64 of the exact packed size both decode, and wrong-size hex is diagnosed
// by its own length rather than the 1.5x base64 length.
func TestDecodeMLDSAMaterialHexAndBase64(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, []byte("decode ml-dsa material"))
	if len(signature) != tc.signatureSize {
		t.Fatalf("signature is %d bytes, want %d", len(signature), tc.signatureSize)
	}

	tests := []struct {
		name  string
		raw   string
		want  []byte
		field string
		size  int
	}{
		{"public key hex", hex.EncodeToString(publicKey), publicKey, "public key", tc.publicKeySize},
		{"public key hex 0x prefix", "0x" + hex.EncodeToString(publicKey), publicKey, "public key", tc.publicKeySize},
		{"public key base64", base64.StdEncoding.EncodeToString(publicKey), publicKey, "public key", tc.publicKeySize},
		{"public key pem", string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA PUBLIC KEY", Bytes: publicKey})), publicKey, "public key", tc.publicKeySize},
		{"signature hex", hex.EncodeToString(signature), signature, "signature", tc.signatureSize},
		{"signature base64", base64.StdEncoding.EncodeToString(signature), signature, "signature", tc.signatureSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeMLDSAMaterial(tt.raw, "ml-dsa-65", tt.field, tt.size)
			if err != nil {
				t.Fatalf("decodeMLDSAMaterial(%s): %v", tt.name, err)
			}
			if !bytes.Equal(got, tt.want) {
				t.Errorf("%s decoded to the wrong %d bytes", tt.name, len(tt.want))
			}
		})
	}

	t.Run("truncated hex is diagnosed by hex length", func(t *testing.T) {
		_, err := decodeMLDSAMaterial(hex.EncodeToString(publicKey[:len(publicKey)-1]), "ml-dsa-65", "public key", tc.publicKeySize)
		if err == nil {
			t.Fatal("expected truncated hex key to be rejected")
		}
		want := fmt.Sprintf("public key is %d bytes, want %d", len(publicKey)-1, tc.publicKeySize)
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	})
}

// TestDecodeEd25519PublicKeyHexBase64AndPKIX pins the Ed25519 public key
// resolver: hex/raw/base64/PEM for the packed 32-byte key and for PKIX DER,
// with a wrong-length key still rejected.
func TestDecodeEd25519PublicKeyHexBase64AndPKIX(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal ed25519 public key: %v", err)
	}

	tests := []struct {
		name string
		raw  string
		want ed25519.PublicKey
	}{
		{"hex", hex.EncodeToString(pub), pub},
		{"hex 0x prefix", "0x" + hex.EncodeToString(pub), pub},
		{"hex uppercase", strings.ToUpper(hex.EncodeToString(pub)), pub},
		{"base64", base64.StdEncoding.EncodeToString(pub), pub},
		{"base64 raw", base64.RawStdEncoding.EncodeToString(pub), pub},
		{"pem", string(pem.EncodeToMemory(&pem.Block{Type: "ED25519 PUBLIC KEY", Bytes: pub})), pub},
		{"hex pkix", hex.EncodeToString(der), pub},
		{"base64 pkix", base64.StdEncoding.EncodeToString(der), pub},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEd25519PublicKey(tt.raw)
			if err != nil {
				t.Fatalf("decodeEd25519PublicKey(%s): %v", tt.name, err)
			}
			if !bytes.Equal(got, tt.want) {
				t.Error("decoded public key does not match the original")
			}
		})
	}

	if _, err := decodeEd25519PublicKey(hex.EncodeToString(pub[:ed25519.PublicKeySize-1])); err == nil {
		t.Error("expected a truncated hex Ed25519 public key to be rejected")
	}
}

// TestDecodeECDSAPublicKeyHexBase64AndPEM pins the legacy ECDSA public key
// resolver: hex/base64/PEM for the 65-byte uncompressed point and for PKIX
// DER, with junk still rejected.
func TestDecodeECDSAPublicKeyHexBase64AndPEM(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal ecdsa public key: %v", err)
	}
	rawPoint := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y) //nolint:staticcheck // exercising the legacy uncompressed-point path

	tests := []struct {
		name string
		raw  string
	}{
		{"hex uncompressed point", hex.EncodeToString(rawPoint)},
		{"base64 uncompressed point", base64.StdEncoding.EncodeToString(rawPoint)},
		{"hex pkix", hex.EncodeToString(der)},
		{"base64 pkix", base64.StdEncoding.EncodeToString(der)},
		{"pem", string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pub, err := decodeECDSAP256PublicKeyField(tt.raw)
			if err != nil {
				t.Fatalf("decodeECDSAP256PublicKeyField(%s): %v", tt.name, err)
			}
			if !pub.Equal(&priv.PublicKey) {
				t.Error("decoded public key does not match the original")
			}
		})
	}

	if _, err := decodeECDSAP256PublicKeyField(strings.Repeat("z", 40)); err == nil {
		t.Error("expected junk public key material to be rejected")
	}
}

// TestVerifyPQCSignatureCompat_HexMLDSAMaterialRoundTrips is the regression
// test for the hex misdecode: hex-encoded ml-dsa-44/65/87 public keys and
// signatures must verify, even though the hex text is also valid base64 that
// decodes to 1.5x the packed size. The old base64-first decoder rejected all
// three with a spurious size mismatch (e.g. a 1952-byte ml-dsa-65 key became
// 2928 bytes).
func TestVerifyPQCSignatureCompat_HexMLDSAMaterialRoundTrips(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa hex round trip")
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)

			hexPub := hex.EncodeToString(publicKey)
			if base64Decoded, err := base64.StdEncoding.DecodeString(hexPub); err != nil || len(base64Decoded) == tc.publicKeySize {
				t.Fatalf("precondition: base64(hex key) should not be the packed %d bytes (err=%v, len=%d)", tc.publicKeySize, err, len(base64Decoded))
			}

			pubForms := hexEncodeForms(publicKey)
			sigForms := hexEncodeForms(signature)
			for form, encoded := range pubForms {
				t.Run(form, func(t *testing.T) {
					if err := verifyPQCSignatureCompat(digest, tc.label, encoded, sigForms[form]); err != nil {
						t.Fatalf("expected %s %s public key/signature to verify, got: %v", tc.label, form, err)
					}
				})
			}
		})
	}
}

// TestVerifyMigrationSignatureBundle_HexMLDSAMaterialRoundTrips exercises hex
// material through the full dual-signature bundle gate (valid ECDSA legacy
// leg) for every parameter set and hex form, including mixed 0x/uppercase
// fields.
func TestVerifyMigrationSignatureBundle_HexMLDSAMaterialRoundTrips(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)
			pubForms := hexEncodeForms(publicKey)
			sigForms := hexEncodeForms(signature)

			cases := []struct {
				name      string
				publicKey string
				signature string
			}{
				{"hex both", pubForms["hex"], sigForms["hex"]},
				{"0x public key", pubForms["hex 0x prefix"], sigForms["hex"]},
				{"uppercase signature", pubForms["hex"], sigForms["hex uppercase"]},
				{"mixed prefixes", pubForms["hex 0x prefix"], sigForms["hex uppercase"]},
			}
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) {
					legacyPub, legacySig := buildLegacyECDSAData(t, digest)
					bundle := MigrationSignatureBundle{
						LegacyAlgorithm: "ecdsa-p256-sha256",
						LegacyPublicKey: legacyPub,
						LegacySignature: legacySig,
						PQCAlgorithm:    tc.label,
						PQCPublicKey:    tt.publicKey,
						PQCSignature:    tt.signature,
					}
					if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
						t.Fatalf("expected %s %s bundle to verify, got: %v", tc.label, tt.name, err)
					}
				})
			}
		})
	}
}

// TestVerifyMigrationSignatureBundle_Base64AndPEMMLDSAMaterialStillVerify
// pins that base64 (standard and unpadded) and PEM still verify through the
// bundle path after the decoder change, for every parameter set.
func TestVerifyMigrationSignatureBundle_Base64AndPEMMLDSAMaterialStillVerify(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	forms := []struct {
		name   string
		encode func([]byte) string
	}{
		{"base64 std", base64.StdEncoding.EncodeToString},
		{"base64 raw", base64.RawStdEncoding.EncodeToString},
		{"pem", func(raw []byte) string {
			return string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA KEY", Bytes: raw}))
		}},
	}
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)
			for _, form := range forms {
				t.Run(form.name, func(t *testing.T) {
					legacyPub, legacySig := buildLegacyECDSAData(t, digest)
					bundle := MigrationSignatureBundle{
						LegacyAlgorithm: "ecdsa-p256-sha256",
						LegacyPublicKey: legacyPub,
						LegacySignature: legacySig,
						PQCAlgorithm:    tc.label,
						PQCPublicKey:    form.encode(publicKey),
						PQCSignature:    form.encode(signature),
					}
					if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
						t.Fatalf("expected %s %s bundle to verify, got: %v", tc.label, form.name, err)
					}
				})
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_Ed25519HexBase64AndPEM pins that the classical
// Ed25519 leg still verifies for hex, base64 (standard and unpadded), and PEM
// encodings, and that hex Ed25519 material under an ML-DSA label is still
// rejected (Ed25519 stays classical-only).
func TestVerifyPQCSignatureCompat_Ed25519HexBase64AndPEM(t *testing.T) {
	digest := []byte("sovereign-mohawk ed25519 hex round trip")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	signature := ed25519.Sign(priv, digest)

	forms := []struct {
		name   string
		encode func([]byte) string
	}{
		{"hex", func(raw []byte) string { return hex.EncodeToString(raw) }},
		{"hex 0x prefix", func(raw []byte) string { return "0x" + hex.EncodeToString(raw) }},
		{"base64 std", base64.StdEncoding.EncodeToString},
		{"base64 raw", base64.RawStdEncoding.EncodeToString},
		{"pem", func(raw []byte) string {
			return string(pem.EncodeToMemory(&pem.Block{Type: "ED25519 PUBLIC KEY", Bytes: raw}))
		}},
	}
	for _, form := range forms {
		t.Run(form.name, func(t *testing.T) {
			if err := verifyPQCSignatureCompat(digest, "ed25519", form.encode(pub), form.encode(signature)); err != nil {
				t.Fatalf("expected Ed25519 %s material to verify, got: %v", form.name, err)
			}
		})
	}

	// Hex Ed25519 material under a concrete ML-DSA label must still be
	// rejected as a real size/verification failure, not satisfied.
	err = verifyPQCSignatureCompat(digest, "ml-dsa-65", hex.EncodeToString(pub), hex.EncodeToString(signature))
	if err == nil {
		t.Fatal("expected Ed25519 hex material under ml-dsa-65 to be rejected")
	}
	if errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected a real ML-DSA size/verification error, got unimplemented: %v", err)
	}
}

// TestVerifyPQCSignatureCompat_HexMaterialGenericLabelStillUnimplemented pins
// that hex encoding does not affect label dispatch: generic ml-dsa/mldsa and
// the deprecated compat alias still return ErrMLDSANotImplemented even when
// the material is hex-encoded ml-dsa-65.
func TestVerifyPQCSignatureCompat_HexMaterialGenericLabelStillUnimplemented(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, []byte("hex generic label"))
	for _, label := range []string{"ml-dsa", "mldsa", "mldsa-ed25519-compat"} {
		t.Run(label, func(t *testing.T) {
			err := verifyPQCSignatureCompat([]byte("hex generic label"), label, hex.EncodeToString(publicKey), hex.EncodeToString(signature))
			if !errors.Is(err, ErrMLDSANotImplemented) {
				t.Fatalf("expected %q to be ErrMLDSANotImplemented with hex material, got: %v", label, err)
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_HexMLDSAWrongKeyRejected pins that hex-encoded
// ML-DSA material with a wrong key is still rejected by the real verifier: the
// fix must not turn hex into an unconditional accept.
func TestVerifyPQCSignatureCompat_HexMLDSAWrongKeyRejected(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa hex wrong-key negative control")
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	_, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)
	wrongPub, _ := tc.newKeyPair(t, 1)

	err := verifyPQCSignatureCompat(digest, tc.label, hex.EncodeToString(wrongPub), hex.EncodeToString(signature))
	if err == nil {
		t.Fatal("expected hex material signed by a different key to be rejected")
	}
	if !strings.Contains(err.Error(), "verification failed") {
		t.Errorf("expected a verification failure, got: %v", err)
	}
}

// TestVerifyMigrationSignatureBundle_HexLegacyECDSAMaterialRoundTrips pins the
// same fix on the legacy ECDSA leg: hex-encoded PKIX public key and ASN.1
// signature must verify alongside hex ML-DSA-65 material, and mixed encodings
// (hex legacy + base64 PQC, base64 legacy + hex PQC) must work.
func TestVerifyMigrationSignatureBundle_HexLegacyECDSAMaterialRoundTrips(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)

	legacyPubB64, legacySigB64 := buildLegacyECDSAData(t, digest)
	legacyPub, err := base64.StdEncoding.DecodeString(legacyPubB64)
	if err != nil {
		t.Fatalf("decode legacy public key: %v", err)
	}
	legacySig, err := base64.StdEncoding.DecodeString(legacySigB64)
	if err != nil {
		t.Fatalf("decode legacy signature: %v", err)
	}

	cases := []struct {
		name            string
		legacyPublicKey string
		legacySignature string
		pqcPublicKey    string
		pqcSignature    string
	}{
		{
			name:            "hex legacy and hex PQC",
			legacyPublicKey: hex.EncodeToString(legacyPub),
			legacySignature: hex.EncodeToString(legacySig),
			pqcPublicKey:    hex.EncodeToString(publicKey),
			pqcSignature:    hex.EncodeToString(signature),
		},
		{
			name:            "hex legacy, base64 PQC",
			legacyPublicKey: hex.EncodeToString(legacyPub),
			legacySignature: hex.EncodeToString(legacySig),
			pqcPublicKey:    base64.StdEncoding.EncodeToString(publicKey),
			pqcSignature:    base64.StdEncoding.EncodeToString(signature),
		},
		{
			name:            "base64 legacy, hex PQC",
			legacyPublicKey: legacyPubB64,
			legacySignature: legacySigB64,
			pqcPublicKey:    hex.EncodeToString(publicKey),
			pqcSignature:    hex.EncodeToString(signature),
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			bundle := MigrationSignatureBundle{
				LegacyAlgorithm: "ecdsa-p256-sha256",
				LegacyPublicKey: tt.legacyPublicKey,
				LegacySignature: tt.legacySignature,
				PQCAlgorithm:    "ml-dsa-65",
				PQCPublicKey:    tt.pqcPublicKey,
				PQCSignature:    tt.pqcSignature,
			}
			if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
				t.Fatalf("expected %s bundle to verify, got: %v", tt.name, err)
			}
		})
	}
}
