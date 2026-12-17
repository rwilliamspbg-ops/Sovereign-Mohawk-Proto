package wasmhost

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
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

// TestMaterialReadingsHexWhitespaceAnd0X pins that hex with embedded whitespace
// or an 0X prefix still yields the 32-byte hex reading, that it is not
// mistaken for the 44-byte PKIX size, and that base64 and PEM still resolve.
func TestMaterialReadingsHexWhitespaceAnd0X(t *testing.T) {
	fx := newHexMaterialFixture(t)
	forms := nonCanonicalHexEncodings(fx.pub)

	for _, name := range hexFormNames {
		t.Run(name, func(t *testing.T) {
			input := forms[name]
			readings := materialReadings(input)
			found := false
			for _, reading := range readings {
				if len(reading) == ed25519.PublicKeySize && bytes.Equal(reading, fx.pub) {
					found = true
				}
			}
			if !found {
				t.Fatalf("materialReadings(%q) is missing the 32-byte hex reading", input)
			}
			resolved, err := exactMaterialReading(input, ed25519.PublicKeySize)
			if err != nil {
				t.Fatalf("exactMaterialReading(..., %d): %v", ed25519.PublicKeySize, err)
			}
			if !bytes.Equal(resolved, fx.pub) {
				t.Fatalf("resolved %d bytes, want the 32-byte hex key", len(resolved))
			}
			// The hex reading must not be mistaken for the 44-byte PKIX size.
			if _, err := exactMaterialReading(input, 44); err == nil {
				t.Errorf("accepted %s as a 44-byte PKIX key", name)
			}
		})
	}

	// base64 and PEM still resolve to the packed key at 32 bytes.
	if got, err := exactMaterialReading(base64.StdEncoding.EncodeToString(fx.pub), ed25519.PublicKeySize); err != nil || !bytes.Equal(got, fx.pub) {
		t.Fatalf("base64 key did not resolve at 32 bytes: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(fx.pub)
	if err != nil {
		t.Fatalf("marshal PKIX public key: %v", err)
	}
	// PEM of the PKIX DER resolves at its own 44-byte size.
	pemMaterial := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	if got, err := exactMaterialReading(pemMaterial, len(der)); err != nil || !bytes.Equal(got, der) {
		t.Fatalf("PEM key did not resolve at %d bytes: %v", len(der), err)
	}
}

// TestDecodeEd25519PublicKeyHexWhitespaceAnd0X pins the Ed25519 public-key
// resolver: non-canonical hex (0X, uppercase/mixed digits, embedded LF/CRLF/
// tab/space) must resolve to the same key for the packed 32-byte form and for
// PKIX DER, while truncated, oversized, odd-length, and wrong-key material is
// still rejected (wrong keys fail cryptographically at the verify boundary).
func TestDecodeEd25519PublicKeyHexWhitespaceAnd0X(t *testing.T) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("marshal PKIX public key: %v", err)
	}
	if len(der) != 44 {
		t.Fatalf("PKIX Ed25519 key length = %d, want 44", len(der))
	}

	materials := []struct {
		name string
		raw  []byte
	}{
		{"packed 32-byte key", pub},
		{"PKIX DER", der},
	}
	for _, material := range materials {
		t.Run(material.name, func(t *testing.T) {
			for _, name := range hexFormNames {
				t.Run(name, func(t *testing.T) {
					got, err := decodeEd25519PublicKey(nonCanonicalHexForm(t, material.raw, name))
					if err != nil {
						t.Fatalf("decodeEd25519PublicKey(%s): %v", name, err)
					}
					if !bytes.Equal(got, pub) {
						t.Fatalf("%s decoded to a different Ed25519 key", name)
					}
				})
			}
		})
	}

	t.Run("truncated packed key with 0X and CRLF rejected", func(t *testing.T) {
		truncated := pub[:31]
		_, err := decodeEd25519PublicKey("0X" + insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16))
		if err == nil || !strings.Contains(err.Error(), "invalid ed25519 public key") {
			t.Fatalf("expected truncated key rejection, got: %v", err)
		}
	})

	t.Run("oversized packed key with whitespace rejected", func(t *testing.T) {
		oversized := append(append([]byte{}, pub...), 0x00)
		_, err := decodeEd25519PublicKey(insertHexWhitespace(hex.EncodeToString(oversized), "\t", 8))
		if err == nil || !strings.Contains(err.Error(), "invalid ed25519 public key") {
			t.Fatalf("expected oversized key rejection, got: %v", err)
		}
	})

	t.Run("odd-length hex with whitespace rejected", func(t *testing.T) {
		odd := hex.EncodeToString(pub)[:ed25519.PublicKeySize*2-1] // 63 digits, not a whole number of bytes
		if _, err := decodeEd25519PublicKey("0X" + insertHexWhitespace(odd, "\n", 8)); err == nil {
			t.Fatal("expected odd-length hex with whitespace to be rejected")
		}
	})

	t.Run("wrong key with non-canonical hex fails verification", func(t *testing.T) {
		fx := newHexMaterialFixture(t)
		otherPub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("ed25519 keygen: %v", err)
		}
		err = VerifyHotReloadIntegrity(
			fx.wasm,
			hex.EncodeToString(fx.sum),
			hexEncodeMaterial(fx.sig),
			nonCanonicalHexForm(t, otherPub, "0X + CRLF"),
		)
		if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
			t.Fatalf("expected wrong-key rejection, got: %v", err)
		}
	})
}

// TestDecodeEd25519SignatureMaterialHexWhitespaceAnd0X pins the Ed25519
// signature resolver: non-canonical hex must decode to the exact 64-byte
// signature, while 63/65-byte hex with 0X and whitespace is rejected with the
// true length, and odd-length hex with whitespace is rejected.
func TestDecodeEd25519SignatureMaterialHexWhitespaceAnd0X(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("ed25519 keygen: %v", err)
	}
	signature := ed25519.Sign(priv, []byte("wasmhost non-canonical hex signature"))

	for _, name := range hexFormNames {
		t.Run(name, func(t *testing.T) {
			got, err := decodeEd25519SignatureMaterial(nonCanonicalHexForm(t, signature, name))
			if err != nil {
				t.Fatalf("decodeEd25519SignatureMaterial(%s): %v", name, err)
			}
			if !bytes.Equal(got, signature) {
				t.Fatalf("%s decoded to the wrong %d-byte signature", name, len(signature))
			}
		})
	}

	if got, err := decodeEd25519SignatureMaterial(base64.StdEncoding.EncodeToString(signature)); err != nil || !bytes.Equal(got, signature) {
		t.Fatalf("base64 signature did not decode: %v", err)
	}

	for _, tc := range []struct {
		name string
		sig  []byte
		want string
	}{
		{"63-byte", signature[:63], "signature length 63 != 64"},
		{"65-byte", append(append([]byte{}, signature...), 0x00), "signature length 65 != 64"},
	} {
		t.Run(tc.name+" with 0X and CRLF", func(t *testing.T) {
			raw := "0X" + insertHexWhitespace(hex.EncodeToString(tc.sig), "\r\n", 16)
			_, err := decodeEd25519SignatureMaterial(raw)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}

	t.Run("odd-length hex with whitespace rejected", func(t *testing.T) {
		odd := hex.EncodeToString(signature)[:ed25519.SignatureSize*2-1] // 127 digits
		if _, err := decodeEd25519SignatureMaterial("0x" + insertHexWhitespace(odd, "\t", 8)); err == nil {
			t.Fatal("expected odd-length hex with whitespace to be rejected")
		}
	})
}

// TestVerifyHotReloadIntegrityHexWhitespaceAnd0X verifies hot-reload integrity
// end to end with non-canonical hex on the Ed25519 key and signature (including
// mixed combinations and a base64 signature), while wrong-size and wrong-key
// negative controls still fail with accurate text.
func TestVerifyHotReloadIntegrityHexWhitespaceAnd0X(t *testing.T) {
	fx := newHexMaterialFixture(t)
	hashHex := hex.EncodeToString(fx.sum)

	combos := [][2]string{
		{"hex", "hex"},
		{"0X prefix", "0X prefix"},
		{"uppercase", "uppercase"},
		{"LF every 8", "CRLF every 16"},
		{"0X + CRLF", "0x + LF every 8"},
		{"tabs and spaces", "0X uppercase + tabs"},
		{"mixed case", "0X + CRLF"},
	}
	for _, combo := range combos {
		t.Run(combo[0]+"-key/"+combo[1]+"-sig", func(t *testing.T) {
			err := VerifyHotReloadIntegrity(
				fx.wasm,
				hashHex,
				nonCanonicalHexForm(t, fx.sig, combo[1]),
				nonCanonicalHexForm(t, fx.pub, combo[0]),
			)
			if err != nil {
				t.Fatalf("expected %s key/%s signature to verify, got: %v", combo[0], combo[1], err)
			}
		})
	}

	t.Run("0X hash prefix still accepted", func(t *testing.T) {
		if err := VerifyHotReloadIntegrity(fx.wasm, "0X"+hashHex, hexEncodeMaterial(fx.sig), hexEncodeMaterial(fx.pub)); err != nil {
			t.Fatalf("0X hash prefix rejected: %v", err)
		}
	})

	t.Run("base64 signature with 0X hex key", func(t *testing.T) {
		err := VerifyHotReloadIntegrity(
			fx.wasm,
			hashHex,
			base64.StdEncoding.EncodeToString(fx.sig),
			nonCanonicalHexForm(t, fx.pub, "0X + CRLF"),
		)
		if err != nil {
			t.Fatalf("base64 signature with 0X hex key rejected: %v", err)
		}
	})

	t.Run("truncated signature with 0X and CRLF rejected", func(t *testing.T) {
		truncated := fx.sig[:63]
		err := VerifyHotReloadIntegrity(
			fx.wasm,
			hashHex,
			"0X"+insertHexWhitespace(hex.EncodeToString(truncated), "\r\n", 16),
			nonCanonicalHexForm(t, fx.pub, "0X + CRLF"),
		)
		if err == nil || !strings.Contains(err.Error(), "signature length 63 != 64") {
			t.Fatalf("expected truncated signature rejection, got: %v", err)
		}
	})

	t.Run("wrong key with non-canonical hex rejected", func(t *testing.T) {
		otherPub, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatalf("ed25519 keygen: %v", err)
		}
		err = VerifyHotReloadIntegrity(
			fx.wasm,
			hashHex,
			nonCanonicalHexForm(t, fx.sig, "CRLF every 16"),
			nonCanonicalHexForm(t, otherPub, "uppercase"),
		)
		if err == nil || !strings.Contains(err.Error(), "signature verification failed") {
			t.Fatalf("expected wrong-key rejection, got: %v", err)
		}
	})
}
