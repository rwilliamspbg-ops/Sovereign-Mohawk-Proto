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

package wasmhost

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"strings"
	"testing"
)

type hexMaterialFixture struct {
	wasm []byte
	sum  []byte
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey
	sig  []byte
}

func newHexMaterialFixture(t *testing.T) hexMaterialFixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen failed: %v", err)
	}
	wasm := []byte{0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00}
	sum := sha256.Sum256(wasm)
	return hexMaterialFixture{
		wasm: wasm,
		sum:  sum[:],
		pub:  pub,
		priv: priv,
		sig:  ed25519.Sign(priv, sum[:]),
	}
}

func hexEncodeMaterial(b []byte) string { return hex.EncodeToString(b) }

func hexEncodeMaterialPrefix(prefix string, b []byte) string {
	return prefix + hex.EncodeToString(b)
}

func hexEncodeMaterialUpper(b []byte) string { return strings.ToUpper(hex.EncodeToString(b)) }

// hexEncodeMaterialMixed alternates case across the hex digits so the test
// exercises case-insensitive hex decoding with a 0x-less prefix.
func hexEncodeMaterialMixed(b []byte) string {
	encoded := hex.EncodeToString(b)
	var out strings.Builder
	for i := 0; i < len(encoded); i++ {
		c := encoded[i]
		if i%2 == 0 && c >= 'a' && c <= 'f' {
			c -= 'a' - 'A'
		}
		out.WriteByte(c)
	}
	return out.String()
}

type materialEncoder struct {
	name string
	enc  func([]byte) string
}

var hexMaterialEncoders = []materialEncoder{
	{"hex", hexEncodeMaterial},
	{"hex 0x", func(b []byte) string { return hexEncodeMaterialPrefix("0x", b) }},
	{"hex 0X", func(b []byte) string { return hexEncodeMaterialPrefix("0X", b) }},
	{"hex uppercase", hexEncodeMaterialUpper},
	{"hex mixed case", hexEncodeMaterialMixed},
}

var base64MaterialEncoders = []materialEncoder{
	{"base64 std", base64.StdEncoding.EncodeToString},
	{"base64 raw", base64.RawStdEncoding.EncodeToString},
}

func pemPublicKeyMaterial(pub ed25519.PublicKey) string {
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		panic(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
}

// TestVerifyHotReloadIntegrityHexEncodedEd25519RoundTrip covers the reported
// bug: hex text is valid base64, so the old base64-first decoder read a 32-byte
// key as 48 bytes and a 64-byte signature as 96 bytes and rejected them.
func TestVerifyHotReloadIntegrityHexEncodedEd25519RoundTrip(t *testing.T) {
	fx := newHexMaterialFixture(t)
	hashHex := hex.EncodeToString(fx.sum)

	for _, enc := range hexMaterialEncoders {
		t.Run("public+"+enc.name, func(t *testing.T) {
			if err := VerifyHotReloadIntegrity(fx.wasm, hashHex, enc.enc(fx.sig), enc.enc(fx.pub)); err != nil {
				t.Fatalf("hex-encoded Ed25519 key/signature rejected: %v", err)
			}
		})
	}
}

// TestVerifyHotReloadIntegrityHexPKIXPublicKey covers hex-encoded PKIX DER
// public keys, including the 44-byte variant that is not the packed 32-byte key.
func TestVerifyHotReloadIntegrityHexPKIXPublicKey(t *testing.T) {
	fx := newHexMaterialFixture(t)
	der, err := x509.MarshalPKIXPublicKey(fx.pub)
	if err != nil {
		t.Fatalf("marshal PKIX public key: %v", err)
	}
	if len(der) != 44 {
		t.Fatalf("PKIX Ed25519 key length = %d, want 44", len(der))
	}
	sigB64 := base64.StdEncoding.EncodeToString(fx.sig)
	hashHex := hex.EncodeToString(fx.sum)

	for _, enc := range hexMaterialEncoders {
		t.Run("hex-"+enc.name, func(t *testing.T) {
			if err := VerifyHotReloadIntegrity(fx.wasm, hashHex, sigB64, enc.enc(der)); err != nil {
				t.Fatalf("hex-encoded PKIX public key rejected: %v", err)
			}
		})
	}
	for _, enc := range base64MaterialEncoders {
		t.Run("base64-"+enc.name, func(t *testing.T) {
			if err := VerifyHotReloadIntegrity(fx.wasm, hashHex, sigB64, enc.enc(der)); err != nil {
				t.Fatalf("base64-encoded PKIX public key rejected: %v", err)
			}
		})
	}
}

// TestVerifyHotReloadIntegrityIndependentEncodings resolves the public key and
// signature independently: every combination of hex/base64/PEM key encodings
// with hex/base64 signature encodings must verify.
func TestVerifyHotReloadIntegrityIndependentEncodings(t *testing.T) {
	fx := newHexMaterialFixture(t)
	hashHex := hex.EncodeToString(fx.sum)

	pubEncoders := append(append([]materialEncoder{}, hexMaterialEncoders...), base64MaterialEncoders...)
	pubEncoders = append(pubEncoders, materialEncoder{"pem", func(b []byte) string { return pemPublicKeyMaterial(ed25519.PublicKey(b)) }})

	sigEncoders := append(append([]materialEncoder{}, hexMaterialEncoders...), base64MaterialEncoders...)

	for _, pubEnc := range pubEncoders {
		for _, sigEnc := range sigEncoders {
			t.Run(pubEnc.name+"-key/"+sigEnc.name+"-sig", func(t *testing.T) {
				if err := VerifyHotReloadIntegrity(fx.wasm, hashHex, sigEnc.enc(fx.sig), pubEnc.enc(fx.pub)); err != nil {
					t.Fatalf("%s key with %s signature rejected: %v", pubEnc.name, sigEnc.name, err)
				}
			})
		}
	}
}

// TestVerifyHotReloadIntegrityHexWrongSizeRejected pins that the size-aware
// resolver rejects truncated/oversized hex material instead of accepting the
// closest-looking reading or silently accepting base64.
func TestVerifyHotReloadIntegrityHexWrongSizeRejected(t *testing.T) {
	fx := newHexMaterialFixture(t)
	hashHex := hex.EncodeToString(fx.sum)

	t.Run("31-byte public key hex", func(t *testing.T) {
		truncated := fx.pub[:31]
		err := VerifyHotReloadIntegrity(fx.wasm, hashHex, base64.StdEncoding.EncodeToString(fx.sig), hexEncodeMaterial(truncated))
		if err == nil {
			t.Fatal("31-byte hex public key was accepted")
		}
		if !strings.Contains(err.Error(), "invalid ed25519 public key") {
			t.Fatalf("expected public key error, got %v", err)
		}
	})

	t.Run("33-byte public key hex", func(t *testing.T) {
		oversized := append(append([]byte{}, fx.pub...), 0x00)
		err := VerifyHotReloadIntegrity(fx.wasm, hashHex, base64.StdEncoding.EncodeToString(fx.sig), hexEncodeMaterial(oversized))
		if err == nil {
			t.Fatal("33-byte hex public key was accepted")
		}
		if !strings.Contains(err.Error(), "invalid ed25519 public key") {
			t.Fatalf("expected public key error, got %v", err)
		}
	})

	t.Run("63-byte signature hex", func(t *testing.T) {
		truncated := fx.sig[:63]
		err := VerifyHotReloadIntegrity(fx.wasm, hashHex, hexEncodeMaterial(truncated), hexEncodeMaterial(fx.pub))
		if err == nil {
			t.Fatal("63-byte hex signature was accepted")
		}
		if !strings.Contains(err.Error(), "signature length 63 != 64") {
			t.Fatalf("expected 63-byte signature error, got %v", err)
		}
	})

	t.Run("65-byte signature hex", func(t *testing.T) {
		oversized := append(append([]byte{}, fx.sig...), 0x00)
		err := VerifyHotReloadIntegrity(fx.wasm, hashHex, hexEncodeMaterial(oversized), hexEncodeMaterial(fx.pub))
		if err == nil {
			t.Fatal("65-byte hex signature was accepted")
		}
		if !strings.Contains(err.Error(), "signature length 65 != 64") {
			t.Fatalf("expected 65-byte signature error, got %v", err)
		}
	})
}

// TestVerifyHotReloadIntegrityHexWrongKeyRejected proves the hex public key
// decodes to a real 32-byte key and is then rejected cryptographically, not
// treated as undecodable material.
func TestVerifyHotReloadIntegrityHexWrongKeyRejected(t *testing.T) {
	fx := newHexMaterialFixture(t)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("keygen failed: %v", err)
	}
	err = VerifyHotReloadIntegrity(
		fx.wasm,
		hex.EncodeToString(fx.sum),
		hexEncodeMaterial(fx.sig),
		hexEncodeMaterial(otherPub),
	)
	if err == nil {
		t.Fatal("hex public key of the wrong key was accepted")
	}
	if !strings.Contains(err.Error(), "signature verification failed") {
		t.Fatalf("expected signature failure, got decode/parse error %v", err)
	}
}

// TestMaterialReadingsResolveHexAndBase64BySize checks the resolver directly:
// hex and base64 of the same key are distinct readings, and each resolves to
// the key at its own size while the hex reading never masquerades as PKIX.
func TestMaterialReadingsResolveHexAndBase64BySize(t *testing.T) {
	fx := newHexMaterialFixture(t)
	hexValue := hexEncodeMaterial(fx.pub)
	b64Value := base64.StdEncoding.EncodeToString(fx.pub)

	readings := materialReadings(hexValue)
	if len(readings) < 2 {
		t.Fatalf("hex material yielded %d readings, want hex plus a base64 reading", len(readings))
	}
	foundHex, foundB64 := false, false
	for _, reading := range readings {
		if len(reading) == ed25519.PublicKeySize && string(reading) == string(fx.pub) {
			foundHex = true
		}
		if len(reading) == 48 {
			foundB64 = true
		}
	}
	if !foundHex || !foundB64 {
		t.Fatalf("readings = %d-byte/%d-byte set, want 32-byte hex and 48-byte base64", len(fx.pub), 48)
	}

	resolvedHex, err := exactMaterialReading(hexValue, ed25519.PublicKeySize)
	if err != nil {
		t.Fatalf("exactMaterialReading(hex, 32): %v", err)
	}
	if string(resolvedHex) != string(fx.pub) {
		t.Fatal("hex reading did not resolve to the 32-byte key")
	}
	resolvedB64, err := exactMaterialReading(b64Value, ed25519.PublicKeySize)
	if err != nil {
		t.Fatalf("exactMaterialReading(base64, 32): %v", err)
	}
	if string(resolvedB64) != string(fx.pub) {
		t.Fatal("base64 reading did not resolve to the 32-byte key")
	}
	if _, err := exactMaterialReading(hexValue, 44); err == nil {
		t.Fatal("hex-encoded 32-byte key was accepted as a 44-byte PKIX key")
	}
}
