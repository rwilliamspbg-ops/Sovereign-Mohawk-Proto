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

// insertHexWhitespace inserts sep every every-th byte of encoded. Hex text is
// ASCII, so byte indexing preserves the hex digits and only adds separators.
func insertHexWhitespace(encoded, sep string, every int) string {
	if every <= 0 {
		every = 1
	}
	var b strings.Builder
	for i := 0; i < len(encoded); i++ {
		if i > 0 && i%every == 0 {
			b.WriteString(sep)
		}
		b.WriteByte(encoded[i])
	}
	return b.String()
}

// mixHexCase alternates the case of the hex digits so the value is neither
// fully uppercase nor fully lowercase.
func mixHexCase(encoded string) string {
	var b strings.Builder
	for i := 0; i < len(encoded); i++ {
		c := encoded[i]
		if i%2 == 0 && c >= 'a' && c <= 'f' {
			c -= 'a' - 'A'
		} else if i%2 == 1 && c >= 'A' && c <= 'F' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// nonCanonicalHexEncodings returns every hex encoding of raw that the new
// tolerance must accept: 0x/0X prefixes, uppercase and mixed-case digits, and
// embedded LF, CRLF, tab, and space separators, plus plain hex so mixed
// canonical/non-canonical combinations can be tested. The keys are stable names
// used both to build cases and to look an encoding up.
func nonCanonicalHexEncodings(raw []byte) map[string]string {
	encoded := hex.EncodeToString(raw)
	return map[string]string{
		"hex":                 encoded,
		"0x prefix":           "0x" + encoded,
		"0X prefix":           "0X" + encoded,
		"uppercase":           strings.ToUpper(encoded),
		"mixed case":          mixHexCase(encoded),
		"LF every 8":          insertHexWhitespace(encoded, "\n", 8),
		"CRLF every 16":       insertHexWhitespace(encoded, "\r\n", 16),
		"tabs and spaces":     insertHexWhitespace(insertHexWhitespace(encoded, "\t", 4), " ", 128),
		"0X + CRLF":           "0X" + insertHexWhitespace(encoded, "\r\n", 16),
		"0x + LF every 8":     "0x" + insertHexWhitespace(encoded, "\n", 8),
		"0X uppercase + tabs": "0X" + strings.ToUpper(insertHexWhitespace(encoded, "\t", 8)),
	}
}

// hexFormNames is the stable ordering of nonCanonicalHexEncodings' keys, so
// table tests are deterministic.
var hexFormNames = []string{
	"hex",
	"0x prefix",
	"0X prefix",
	"uppercase",
	"mixed case",
	"LF every 8",
	"CRLF every 16",
	"tabs and spaces",
	"0X + CRLF",
	"0x + LF every 8",
	"0X uppercase + tabs",
}

// nonCanonicalHexForm returns the named encoding of raw, failing the test when
// the name is unknown.
func nonCanonicalHexForm(t *testing.T, raw []byte, name string) string {
	t.Helper()
	encoded, ok := nonCanonicalHexEncodings(raw)[name]
	if !ok {
		t.Fatalf("unknown hex form %q", name)
	}
	return encoded
}

// TestMaterialReadingsHexWhitespaceAnd0XPrefix pins that hex with embedded
// whitespace or an 0X prefix still yields the hex reading at its own size and
// that the overlapping base64 reading never wins the size lookup. A hex string
// is usually valid base64, so this is the misrouting guard for the new
// tolerance.
func TestMaterialReadingsHexWhitespaceAnd0XPrefix(t *testing.T) {
	raw := bytes.Repeat([]byte{0xA5, 0x5A}, 100) // hex digits only, so the hex text is also valid base64
	hexValue := hex.EncodeToString(raw)
	if _, err := base64.StdEncoding.DecodeString(hexValue); err != nil {
		t.Fatalf("precondition: hex value should be valid base64: %v", err)
	}

	forms := map[string]string{
		"plain":           hexValue,
		"0X prefix":       "0X" + hexValue,
		"uppercase":       strings.ToUpper(hexValue),
		"LF every 8":      insertHexWhitespace(hexValue, "\n", 8),
		"CRLF every 16":   insertHexWhitespace(hexValue, "\r\n", 16),
		"tabs and spaces": insertHexWhitespace(insertHexWhitespace(hexValue, "\t", 4), " ", 128),
		"0X + CRLF":       "0X" + insertHexWhitespace(hexValue, "\r\n", 16),
		"0x + LF every 8": "0x" + insertHexWhitespace(hexValue, "\n", 8),
	}
	for name, input := range forms {
		t.Run(name, func(t *testing.T) {
			readings := materialReadings(input)
			if len(readings) == 0 || !bytes.Equal(readings[0], raw) {
				t.Fatalf("materialReadings(%q) does not start with the %d-byte hex reading", input, len(raw))
			}
			got, err := exactMaterialReading(input, len(raw))
			if err != nil {
				t.Fatalf("exactMaterialReading(..., %d): %v", len(raw), err)
			}
			if !bytes.Equal(got, raw) {
				t.Fatalf("exactMaterialReading picked %d bytes, want the %d-byte hex reading", len(got), len(raw))
			}
		})
	}

	// Uppercase digits, 0X prefix, and a trailing CRLF.
	if got, err := exactMaterialReading("0X"+strings.ToUpper(hexValue)+"\r\n", len(raw)); err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("0X uppercase with trailing CRLF: %v", err)
	}
	// A bare 0X prefix must not decode as empty hex; it may still be valid
	// base64 (one byte), which must not satisfy a real key length.
	for _, reading := range materialReadings("0X") {
		if len(reading) == 0 {
			t.Fatalf(`materialReadings("0X") contained an empty reading`)
		}
	}
	if _, err := exactMaterialReading("0X", 32); err == nil {
		t.Fatal(`exactMaterialReading("0X", 32) succeeded, want error`)
	}
}

// TestExactMaterialReadingHexWhitespaceAnd0X pins the size disambiguator with
// non-canonical hex: for a 1952-byte ml-dsa-65 key and a 32-byte Ed25519 key,
// the unique reading of the packed size is the key, and no other size resolves.
// It also re-asserts that base64 and PEM still resolve at their own sizes.
func TestExactMaterialReadingHexWhitespaceAnd0X(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, _ := tc.newKeyPair(t, 0)
	if len(publicKey) != tc.publicKeySize {
		t.Fatalf("public key is %d bytes, want %d", len(publicKey), tc.publicKeySize)
	}
	edPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}

	cases := []struct {
		name string
		raw  string
		want []byte
		size int
	}{
		{"ml-dsa-65 hex", hex.EncodeToString(publicKey), publicKey, tc.publicKeySize},
		{"ml-dsa-65 0X prefix", "0X" + hex.EncodeToString(publicKey), publicKey, tc.publicKeySize},
		{"ml-dsa-65 uppercase 0X", "0X" + strings.ToUpper(hex.EncodeToString(publicKey)), publicKey, tc.publicKeySize},
		{"ml-dsa-65 mixed case", mixHexCase(hex.EncodeToString(publicKey)), publicKey, tc.publicKeySize},
		{"ml-dsa-65 LF every 8", insertHexWhitespace(hex.EncodeToString(publicKey), "\n", 8), publicKey, tc.publicKeySize},
		{"ml-dsa-65 CRLF every 16", insertHexWhitespace(hex.EncodeToString(publicKey), "\r\n", 16), publicKey, tc.publicKeySize},
		{"ml-dsa-65 tabs and spaces", insertHexWhitespace(insertHexWhitespace(hex.EncodeToString(publicKey), "\t", 4), " ", 128), publicKey, tc.publicKeySize},
		{"ml-dsa-65 0X + CRLF", "0X" + insertHexWhitespace(hex.EncodeToString(publicKey), "\r\n", 16), publicKey, tc.publicKeySize},
		{"ml-dsa-65 0x + LF every 8", "0x" + insertHexWhitespace(hex.EncodeToString(publicKey), "\n", 8), publicKey, tc.publicKeySize},
		{"ml-dsa-65 base64 std", base64.StdEncoding.EncodeToString(publicKey), publicKey, tc.publicKeySize},
		{"ml-dsa-65 base64 raw", base64.RawStdEncoding.EncodeToString(publicKey), publicKey, tc.publicKeySize},
		{"ml-dsa-65 pem", string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA PUBLIC KEY", Bytes: publicKey})), publicKey, tc.publicKeySize},
		{"ed25519 hex", hex.EncodeToString(edPub), edPub, ed25519.PublicKeySize},
		{"ed25519 0X + LF", "0X" + insertHexWhitespace(hex.EncodeToString(edPub), "\n", 16), edPub, ed25519.PublicKeySize},
		{"ed25519 tabs and spaces", insertHexWhitespace(insertHexWhitespace(hex.EncodeToString(edPub), "\t", 4), " ", 64), edPub, ed25519.PublicKeySize},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, err := exactMaterialReading(tt.raw, tt.size)
			if err != nil {
				t.Fatalf("exactMaterialReading(%s, %d): %v", tt.name, tt.size, err)
			}
			if !bytes.Equal(got, tt.want) {
				t.Fatalf("%s resolved to the wrong %d bytes", tt.name, len(tt.want))
			}
			// The packed size must not resolve under a different size, even
			// when the value is non-canonical hex.
			if _, err := exactMaterialReading(tt.raw, tt.size-1); err == nil {
				t.Errorf("accepted %s at %d bytes, want rejection", tt.name, tt.size-1)
			}
		})
	}
}

// TestDecodeMLDSAMaterialHexWhitespaceAnd0X pins the field-level decoder for
// every parameter set: all non-canonical hex forms of a packed public key and
// signature decode to the exact bytes, and truncated hex with 0X/newlines is
// rejected with the real hex length in the message (not the 1.5x base64
// length).
func TestDecodeMLDSAMaterialHexWhitespaceAnd0X(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, []byte("decode ml-dsa non-canonical hex"))

			for _, name := range hexFormNames {
				t.Run("public key "+name, func(t *testing.T) {
					got, err := decodeMLDSAMaterial(nonCanonicalHexForm(t, publicKey, name), tc.label, "public key", tc.publicKeySize)
					if err != nil {
						t.Fatalf("decodeMLDSAMaterial(public key %s): %v", name, err)
					}
					if !bytes.Equal(got, publicKey) {
						t.Fatalf("public key %s decoded to the wrong %d bytes", name, len(publicKey))
					}
				})
				t.Run("signature "+name, func(t *testing.T) {
					got, err := decodeMLDSAMaterial(nonCanonicalHexForm(t, signature, name), tc.label, "signature", tc.signatureSize)
					if err != nil {
						t.Fatalf("decodeMLDSAMaterial(signature %s): %v", name, err)
					}
					if !bytes.Equal(got, signature) {
						t.Fatalf("signature %s decoded to the wrong %d bytes", name, len(signature))
					}
				})
			}

			t.Run("truncated public key with 0X and CRLF reports hex length", func(t *testing.T) {
				truncated := publicKey[:len(publicKey)-1]
				raw := "0X" + insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16)
				_, err := decodeMLDSAMaterial(raw, tc.label, "public key", tc.publicKeySize)
				if err == nil {
					t.Fatal("expected truncated public key to be rejected")
				}
				want := fmt.Sprintf("public key is %d bytes, want %d", len(publicKey)-1, tc.publicKeySize)
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			})

			t.Run("truncated signature with 0x and LF reports hex length", func(t *testing.T) {
				truncated := signature[:len(signature)-1]
				raw := "0x" + insertHexWhitespace(hex.EncodeToString(truncated), "\n", 8)
				_, err := decodeMLDSAMaterial(raw, tc.label, "signature", tc.signatureSize)
				if err == nil {
					t.Fatal("expected truncated signature to be rejected")
				}
				want := fmt.Sprintf("signature is %d bytes, want %d", len(signature)-1, tc.signatureSize)
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			})
		})
	}
}

// TestVerifyPQCSignatureCompat_HexWhitespaceAnd0XRoundTrips verifies real
// ml-dsa-44/65/87 signatures through the compat path with every non-canonical
// hex form on the key, the signature, and mixed combinations, so the tolerance
// is exercised end to end rather than only at the decoding layer.
func TestVerifyPQCSignatureCompat_HexWhitespaceAnd0XRoundTrips(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa non-canonical hex round trip")
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)

			combos := [][2]string{
				{"hex", "hex"},
				{"0X prefix", "0X prefix"},
				{"uppercase", "uppercase"},
				{"LF every 8", "CRLF every 16"},
				{"0X + CRLF", "0x + LF every 8"},
				{"tabs and spaces", "0X uppercase + tabs"},
				{"mixed case", "0X + CRLF"},
				{"0x + LF every 8", "tabs and spaces"},
			}
			for _, combo := range combos {
				t.Run(combo[0]+"-key/"+combo[1]+"-sig", func(t *testing.T) {
					pub := nonCanonicalHexForm(t, publicKey, combo[0])
					sig := nonCanonicalHexForm(t, signature, combo[1])
					if err := verifyPQCSignatureCompat(digest, tc.label, pub, sig); err != nil {
						t.Fatalf("expected %s %s key/%s signature to verify, got: %v", tc.label, combo[0], combo[1], err)
					}
				})
			}
		})
	}
}

// TestVerifyPQCSignatureCompat_Ed25519HexWhitespaceAnd0X pins that the
// classical Ed25519 leg accepts non-canonical hex for both the key and the
// signature, still rejects a wrong key cryptographically, and still rejects
// hex Ed25519 material under a concrete ML-DSA label (no misrouting into a
// satisfied verification).
func TestVerifyPQCSignatureCompat_Ed25519HexWhitespaceAnd0X(t *testing.T) {
	digest := []byte("sovereign-mohawk ed25519 non-canonical hex")
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	signature := ed25519.Sign(priv, digest)

	for _, name := range hexFormNames {
		t.Run("key "+name, func(t *testing.T) {
			if err := verifyPQCSignatureCompat(digest, "ed25519", nonCanonicalHexForm(t, pub, name), nonCanonicalHexForm(t, signature, "hex")); err != nil {
				t.Fatalf("Ed25519 with %s public key: %v", name, err)
			}
		})
		t.Run("signature "+name, func(t *testing.T) {
			if err := verifyPQCSignatureCompat(digest, "ed25519", nonCanonicalHexForm(t, pub, "hex"), nonCanonicalHexForm(t, signature, name)); err != nil {
				t.Fatalf("Ed25519 with %s signature: %v", name, err)
			}
		})
	}

	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	err = verifyPQCSignatureCompat(digest, "ed25519",
		nonCanonicalHexForm(t, otherPub, "0X + CRLF"),
		nonCanonicalHexForm(t, signature, "0x + LF every 8"))
	if err == nil || !strings.Contains(err.Error(), "verification failed") {
		t.Fatalf("expected wrong-key Ed25519 with non-canonical hex to be rejected, got: %v", err)
	}

	// Hex Ed25519 material under a concrete ML-DSA label must still be
	// rejected as a real size/verification failure, not satisfied.
	err = verifyPQCSignatureCompat(digest, "ml-dsa-65",
		nonCanonicalHexForm(t, pub, "0X + CRLF"),
		nonCanonicalHexForm(t, signature, "CRLF every 16"))
	if err == nil {
		t.Fatal("expected Ed25519 hex material under ml-dsa-65 to be rejected")
	}
	if errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected a real ML-DSA size/verification error, got unimplemented: %v", err)
	}
}

// TestVerifyPQCSignatureCompat_HexWhitespaceGenericLabelStillUnimplemented pins
// that non-canonical hex does not affect label dispatch: generic ml-dsa/mldsa
// and the deprecated compat alias still return ErrMLDSANotImplemented even when
// the material is whitespace-wrapped 0X hex of ml-dsa-65.
func TestVerifyPQCSignatureCompat_HexWhitespaceGenericLabelStillUnimplemented(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, []byte("hex non-canonical generic label"))
	pub := nonCanonicalHexForm(t, publicKey, "0X + CRLF")
	sig := nonCanonicalHexForm(t, signature, "tabs and spaces")
	for _, label := range []string{"ml-dsa", "mldsa", "mldsa-ed25519-compat"} {
		t.Run(label, func(t *testing.T) {
			err := verifyPQCSignatureCompat([]byte("hex non-canonical generic label"), label, pub, sig)
			if !errors.Is(err, ErrMLDSANotImplemented) {
				t.Fatalf("expected %q to be ErrMLDSANotImplemented with non-canonical hex material, got: %v", label, err)
			}
		})
	}
}

// TestVerifyMigrationSignatureBundle_HexWhitespaceAnd0XRoundTrips exercises the
// full dual-signature bundle gate with non-canonical hex on the legacy ECDSA
// leg (PKIX public key and ASN.1 signature) and the ML-DSA-65 PQC leg, including
// mixed encodings per field, plus wrong-key and wrong-size negative controls.
func TestVerifyMigrationSignatureBundle_HexWhitespaceAnd0XRoundTrips(t *testing.T) {
	digest, err := MigrationSigningDigest("MHC", "legacy", "pqc", 100, "memo", "", 0)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	legacyPubB64, legacySigB64 := buildLegacyECDSAData(t, digest)
	legacyPub, err := base64.StdEncoding.DecodeString(legacyPubB64)
	if err != nil {
		t.Fatalf("decode legacy public key: %v", err)
	}
	legacySig, err := base64.StdEncoding.DecodeString(legacySigB64)
	if err != nil {
		t.Fatalf("decode legacy signature: %v", err)
	}

	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)

	legacyPubForms := nonCanonicalHexEncodings(legacyPub)
	legacySigForms := nonCanonicalHexEncodings(legacySig)
	pubForms := nonCanonicalHexEncodings(publicKey)
	sigForms := nonCanonicalHexEncodings(signature)

	cases := []struct {
		name            string
		legacyPublicKey string
		legacySignature string
		pqcPublicKey    string
		pqcSignature    string
	}{
		{
			name:            "hex both",
			legacyPublicKey: legacyPubForms["hex"],
			legacySignature: legacySigForms["hex"],
			pqcPublicKey:    pubForms["hex"],
			pqcSignature:    sigForms["hex"],
		},
		{
			name:            "0X legacy, CRLF PQC",
			legacyPublicKey: legacyPubForms["0X + CRLF"],
			legacySignature: legacySigForms["0x + LF every 8"],
			pqcPublicKey:    pubForms["uppercase"],
			pqcSignature:    sigForms["0X uppercase + tabs"],
		},
		{
			name:            "whitespace both",
			legacyPublicKey: legacyPubForms["tabs and spaces"],
			legacySignature: legacySigForms["CRLF every 16"],
			pqcPublicKey:    pubForms["0X + CRLF"],
			pqcSignature:    sigForms["LF every 8"],
		},
		{
			name:            "mixed case",
			legacyPublicKey: legacyPubForms["mixed case"],
			legacySignature: legacySigForms["mixed case"],
			pqcPublicKey:    pubForms["0x prefix"],
			pqcSignature:    sigForms["0X prefix"],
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

	t.Run("wrong PQC key with non-canonical hex rejected", func(t *testing.T) {
		wrongPub, _ := tc.newKeyPair(t, 1)
		bundle := MigrationSignatureBundle{
			LegacyAlgorithm: "ecdsa-p256-sha256",
			LegacyPublicKey: nonCanonicalHexForm(t, legacyPub, "0X + CRLF"),
			LegacySignature: nonCanonicalHexForm(t, legacySig, "tabs and spaces"),
			PQCAlgorithm:    "ml-dsa-65",
			PQCPublicKey:    nonCanonicalHexForm(t, wrongPub, "uppercase"),
			PQCSignature:    nonCanonicalHexForm(t, signature, "CRLF every 16"),
		}
		if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
			t.Fatal("expected bundle with the wrong PQC key to be rejected")
		} else if !strings.Contains(err.Error(), "verification failed") {
			t.Fatalf("expected a verification failure, got: %v", err)
		}
	})

	t.Run("truncated legacy public key with 0X and CRLF rejected", func(t *testing.T) {
		truncated := legacyPub[:len(legacyPub)-1]
		bundle := MigrationSignatureBundle{
			LegacyAlgorithm: "ecdsa-p256-sha256",
			LegacyPublicKey: "0X" + insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16),
			LegacySignature: legacySigForms["hex"],
			PQCAlgorithm:    "ml-dsa-65",
			PQCPublicKey:    pubForms["hex"],
			PQCSignature:    sigForms["hex"],
		}
		if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
			t.Fatal("expected truncated legacy public key to be rejected")
		}
	})
}

// TestDecodeECDSAPublicKeyHexWhitespaceAnd0X pins the legacy ECDSA public-key
// resolver: hex with 0X, uppercase/mixed digits, and embedded whitespace must
// resolve to the same P-256 key for both PKIX DER and the legacy 65-byte
// uncompressed point, while truncated or junk material is still rejected.
func TestDecodeECDSAPublicKeyHexWhitespaceAnd0X(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal P-256 public key: %v", err)
	}
	rawPoint := elliptic.Marshal(elliptic.P256(), priv.PublicKey.X, priv.PublicKey.Y) //nolint:staticcheck // exercising the legacy uncompressed-point path

	materials := []struct {
		name string
		raw  []byte
	}{
		{"PKIX DER", der},
		{"uncompressed point", rawPoint},
	}
	for _, material := range materials {
		t.Run(material.name, func(t *testing.T) {
			for _, name := range hexFormNames {
				t.Run(name, func(t *testing.T) {
					pub, err := decodeECDSAP256PublicKeyField(nonCanonicalHexForm(t, material.raw, name))
					if err != nil {
						t.Fatalf("decodeECDSAP256PublicKeyField(%s): %v", name, err)
					}
					if !pub.Equal(&priv.PublicKey) {
						t.Fatalf("%s decoded to a different P-256 key", name)
					}
				})
			}
		})
	}

	t.Run("truncated PKIX with 0X and CRLF rejected", func(t *testing.T) {
		truncated := der[:len(der)-1]
		if _, err := decodeECDSAP256PublicKeyField("0X" + insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16)); err == nil {
			t.Fatal("expected truncated PKIX public key to be rejected")
		}
	})

	t.Run("junk with 0X and whitespace rejected", func(t *testing.T) {
		junk := "0X" + insertHexWhitespace(strings.Repeat("z", 40), "\n", 8)
		if _, err := decodeECDSAP256PublicKeyField(junk); err == nil {
			t.Fatal("expected junk public key material to be rejected")
		}
	})
}

// TestVerifyLegacyECDSASignatureHexWhitespaceAnd0X pins the legacy ECDSA
// signature resolver: non-canonical hex for the public key and for the DER
// signature must verify over the same digest, while a truncated signature or a
// wrong key with non-canonical hex is still rejected with the verification
// failure text.
func TestVerifyLegacyECDSASignatureHexWhitespaceAnd0X(t *testing.T) {
	digest := []byte("sovereign-mohawk legacy ecdsa non-canonical hex")
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("ecdsa keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal P-256 public key: %v", err)
	}
	signature, err := ecdsa.SignASN1(rand.Reader, priv, digest)
	if err != nil {
		t.Fatalf("sign digest: %v", err)
	}

	pubForms := nonCanonicalHexEncodings(der)
	sigForms := nonCanonicalHexEncodings(signature)

	for _, name := range hexFormNames {
		t.Run("public key "+name, func(t *testing.T) {
			if err := verifyLegacyECDSA(digest, "ecdsa-p256-sha256", nonCanonicalHexForm(t, der, name), sigForms["hex"]); err != nil {
				t.Fatalf("legacy ECDSA with %s public key: %v", name, err)
			}
		})
		t.Run("signature "+name, func(t *testing.T) {
			if err := verifyLegacyECDSA(digest, "ecdsa", pubForms["hex"], nonCanonicalHexForm(t, signature, name)); err != nil {
				t.Fatalf("legacy ECDSA with %s signature: %v", name, err)
			}
		})
	}

	t.Run("truncated signature with 0X and CRLF rejected", func(t *testing.T) {
		truncated := signature[:len(signature)-1]
		err := verifyLegacyECDSA(digest, "ecdsa-p256-sha256",
			nonCanonicalHexForm(t, der, "0X + CRLF"),
			"0X"+insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16))
		if err == nil || !strings.Contains(err.Error(), "legacy signature verification failed") {
			t.Fatalf("expected truncated legacy signature to be rejected, got: %v", err)
		}
	})

	t.Run("wrong key with non-canonical hex rejected", func(t *testing.T) {
		otherPriv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatalf("ecdsa keygen: %v", err)
		}
		otherDER, err := x509.MarshalPKIXPublicKey(&otherPriv.PublicKey)
		if err != nil {
			t.Fatalf("marshal P-256 public key: %v", err)
		}
		err = verifyLegacyECDSA(digest, "ecdsa-p256-sha256",
			nonCanonicalHexForm(t, otherDER, "0X + CRLF"),
			nonCanonicalHexForm(t, signature, "CRLF every 16"))
		if err == nil || !strings.Contains(err.Error(), "legacy signature verification failed") {
			t.Fatalf("expected wrong-key legacy signature to be rejected, got: %v", err)
		}
	})
}
