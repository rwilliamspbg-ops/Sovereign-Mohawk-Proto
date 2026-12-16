package token

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
)

// ACVP status (investigated, not embedded): circl v1.6.3 ships an ML-DSA
// sigVer corpus (45 vectors total: 15 per parameter set, 3 positive and
// 12 negative in each) and sigGen expected signatures. Driving the sigVer corpus through the PUBLIC
// mldsaXX.Verify API fails every positive vector (all 9), while the 36
// negative vectors correctly return false; fresh signatures produced by the
// public API verify, and the checked-in sigGen expected signatures fail the
// same way while a fresh signature by the same key/message verifies. The
// corpus passes only circl's internal unsafeVerifyInternal/unsafeSignInternal
// compatibility path, which is what circl's own acvp_test.go uses. The
// observable cause is that circl v1.6.3's public SignTo/Verify encode the
// message as 0x00 0x00 || M (a two-byte context-length prefix), while the
// corpus and the internal path sign M alone, so the public API and the
// checked-in corpus are not mutually compatible in v1.6.3. The vectors are
// therefore not embedded and the positives above rest on fixed-seed
// round-trips plus the negative controls; if a future circl release makes the
// public API corpus-compatible, an ACVP driver can be added without changing
// the verifier under test.
//
// b64 encodes material for the MigrationSignatureBundle string fields.
func b64(raw []byte) string { return base64.StdEncoding.EncodeToString(raw) }

// tamperByte returns a copy of raw with one byte flipped.
func tamperByte(raw []byte, index int) []byte {
	out := append([]byte(nil), raw...)
	out[index] ^= 0xFF
	return out
}

// buildMLDSABundleWithMaterial builds a complete dual-signature bundle whose
// PQC leg is the supplied ML-DSA public key/signature under label. The legacy
// ECDSA leg is freshly generated and valid, so a failure can only come from
// the PQC leg.
func buildMLDSABundleWithMaterial(t *testing.T, digest []byte, label string, publicKey, signature []byte) MigrationSignatureBundle {
	t.Helper()
	legacyPub, legacySig := buildLegacyECDSAData(t, digest)
	return MigrationSignatureBundle{
		LegacyAlgorithm: "ecdsa-p256-sha256",
		LegacyPublicKey: legacyPub,
		LegacySignature: legacySig,
		PQCAlgorithm:    label,
		PQCPublicKey:    b64(publicKey),
		PQCSignature:    b64(signature),
	}
}

// mlDSASizeCase is one truncated/oversized input for the size-validation test.
type mlDSASizeCase struct {
	name      string
	publicKey []byte
	signature []byte
	wantErr   string // exact "public key is N bytes, want M" / "signature is ..." fragment
}

// TestMLDSAParameterSweepRoundTrips sweeps every supported parameter set over
// multiple keys and message lengths, verifying through both the PQC compat
// entry point and the full dual-signature bundle path. The previous coverage
// was a single fixed-seed round-trip per parameter set; this makes the positive
// path a sweep rather than one sample per set.
func TestMLDSAParameterSweepRoundTrips(t *testing.T) {
	messages := []struct {
		name string
		msg  []byte
	}{
		{"empty", nil},
		{"one-byte", []byte{0x00}},
		{"digest-size", bytes.Repeat([]byte{0x42}, 32)},
		{"just-under-64", bytes.Repeat([]byte{0x11}, 31)},
		{"just-over-64", bytes.Repeat([]byte{0x22}, 33)},
		{"block", bytes.Repeat([]byte{0x33}, 64)},
		{"mid", bytes.Repeat([]byte{0x44}, 128)},
		{"context-max", bytes.Repeat([]byte{0x55}, 255)},
		{"context-plus-one", bytes.Repeat([]byte{0x66}, 256)},
		{"kilobyte", bytes.Repeat([]byte{0x77}, 1024)},
		{"four-kib", bytes.Repeat([]byte{0x88}, 4096)},
		{"non-utf8", []byte{0xff, 0xfe, 0x00, 0x80, 0x7f}},
	}

	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			for _, salt := range []int{0, 1, 2} {
				t.Run(fmt.Sprintf("key/salt-%d", salt), func(t *testing.T) {
					publicKey, privateKey := tc.newKeyPair(t, salt)
					if len(publicKey) != tc.publicKeySize {
						t.Fatalf("public key is %d bytes, want %d", len(publicKey), tc.publicKeySize)
					}
					for _, m := range messages {
						t.Run(m.name, func(t *testing.T) {
							signature := tc.sign(t, privateKey, m.msg)
							if len(signature) != tc.signatureSize {
								t.Fatalf("signature is %d bytes, want %d", len(signature), tc.signatureSize)
							}

							// Compat-level: the exact digest and packed encodings.
							if err := verifyPQCSignatureCompat(m.msg, tc.label, b64(publicKey), b64(signature)); err != nil {
								t.Fatalf("compat verify failed for %s salt %d message %s: %v", tc.label, salt, m.name, err)
							}

							// Bundle-level: the same material through the full
							// dual-signature gate with a valid ECDSA legacy leg.
							// The legacy ECDSA leg cannot sign an empty digest, so
							// the empty-message case signs a non-empty digest for
							// the bundle while still exercising the empty ML-DSA
							// message above.
							digest := m.msg
							bundleSignature := signature
							if len(digest) == 0 {
								digest = []byte("sovereign-mohawk empty-message migration digest")
								bundleSignature = tc.sign(t, privateKey, digest)
							}
							bundle := buildMLDSABundleWithMaterial(t, digest, tc.label, publicKey, bundleSignature)
							if err := verifyMigrationSignatureBundle(digest, bundle); err != nil {
								t.Fatalf("bundle verify failed for %s salt %d message %s: %v", tc.label, salt, m.name, err)
							}

							// Message binding: the signature must not verify over a
							// different message with the same key.
							other := append([]byte("competing message: "), m.msg...)
							if err := verifyPQCSignatureCompat(other, tc.label, b64(publicKey), b64(signature)); err == nil {
								t.Fatalf("signature for %s verified over a different message for %s salt %d", m.name, tc.label, salt)
							}
						})
					}
				})
			}
		})
	}
}

// TestMLDSACrossParameterRejectionAllPairs pins all six ordered
// signer/verifier pairs: a genuine signature from one parameter set must not
// verify under another, both with mismatched public keys and with a
// verifier-sized public key paired with the wrong signature. Each pair also
// runs through the full bundle path with a valid legacy leg.
func TestMLDSACrossParameterRejectionAllPairs(t *testing.T) {
	cases := mlDSATestCases()
	digest := []byte("sovereign-mohawk ml-dsa cross-parameter rejection")

	for _, signer := range cases {
		for _, verifier := range cases {
			if signer.label == verifier.label {
				continue
			}
			t.Run(signer.label+"_under_"+verifier.label, func(t *testing.T) {
				publicKey, privateKey := signer.newKeyPair(t, 0)
				signature := signer.sign(t, privateKey, digest)

				// Control: the same material is valid under the signer's label.
				if err := verifyPQCSignatureCompat(digest, signer.label, b64(publicKey), b64(signature)); err != nil {
					t.Fatalf("control: %s material should verify under its own label, got: %v", signer.label, err)
				}

				// Public-key-size mismatch: the verifier's packed key size
				// differs from the signer's, so this must fail explicitly.
				err := verifyPQCSignatureCompat(digest, verifier.label, b64(publicKey), b64(signature))
				if err == nil {
					t.Fatalf("expected %s signature under %s label to be rejected, got nil", signer.label, verifier.label)
				}
				if errors.Is(err, ErrMLDSANotImplemented) {
					t.Fatalf("expected a real cross-parameter rejection, got unimplemented: %v", err)
				}
				if !strings.Contains(err.Error(), verifier.label) {
					t.Errorf("error should name %q, got: %v", verifier.label, err)
				}
				if want := fmt.Sprintf("public key is %d bytes, want %d", signer.publicKeySize, verifier.publicKeySize); !strings.Contains(err.Error(), want) {
					t.Errorf("expected an explicit packed public-key size mismatch (%q), got: %v", want, err)
				}

				// Bundle-level with a valid legacy leg.
				bundle := buildMLDSABundleWithMaterial(t, digest, verifier.label, publicKey, signature)
				if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
					t.Fatalf("expected bundle-level cross-parameter rejection for %s under %s", signer.label, verifier.label)
				} else if !strings.Contains(err.Error(), verifier.label) {
					t.Errorf("bundle error should name %q, got: %v", verifier.label, err)
				}

				// Signature-only cross: a verifier-sized public key with the
				// signer's signature must fail on the signature size, not the
				// public-key size.
				verifierPub, _ := verifier.newKeyPair(t, 0)
				err = verifyPQCSignatureCompat(digest, verifier.label, b64(verifierPub), b64(signature))
				if err == nil {
					t.Fatalf("expected %s signature with a %s public key to be rejected, got nil", signer.label, verifier.label)
				}
				if want := fmt.Sprintf("signature is %d bytes, want %d", signer.signatureSize, verifier.signatureSize); !strings.Contains(err.Error(), want) {
					t.Errorf("expected an explicit packed signature size mismatch (%q), got: %v", want, err)
				}
				if !strings.Contains(err.Error(), verifier.label) {
					t.Errorf("error should name %q, got: %v", verifier.label, err)
				}
			})
		}
	}
}

// TestMLDSASizeValidationTruncatedAndOversized pins the packed FIPS 204 size
// checks: truncated and oversized public keys/signatures are rejected with an
// explicit size error, including every other parameter set's public key size
// and the Ed25519-sized 32-byte key. Length alone is never sufficient.
func TestMLDSASizeValidationTruncatedAndOversized(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			digest := []byte("sovereign-mohawk ml-dsa size validation")
			publicKey, privateKey := tc.newKeyPair(t, 0)
			signature := tc.sign(t, privateKey, digest)

			// Control: exact packed sizes verify.
			if err := verifyPQCSignatureCompat(digest, tc.label, b64(publicKey), b64(signature)); err != nil {
				t.Fatalf("control: exact-size material should verify, got: %v", err)
			}

			cases := []mlDSASizeCase{
				{
					name:      "public key truncated by one",
					publicKey: publicKey[:len(publicKey)-1], signature: signature,
					wantErr: fmt.Sprintf("public key is %d bytes, want %d", len(publicKey)-1, tc.publicKeySize),
				},
				{
					name:      "public key oversized by one",
					publicKey: append(append([]byte(nil), publicKey...), 0x00), signature: signature,
					wantErr: fmt.Sprintf("public key is %d bytes, want %d", len(publicKey)+1, tc.publicKeySize),
				},
				{
					name:      "signature truncated by one",
					publicKey: publicKey, signature: signature[:len(signature)-1],
					wantErr: fmt.Sprintf("signature is %d bytes, want %d", len(signature)-1, tc.signatureSize),
				},
				{
					name:      "signature oversized by one",
					publicKey: publicKey, signature: append(append([]byte(nil), signature...), 0x00),
					wantErr: fmt.Sprintf("signature is %d bytes, want %d", len(signature)+1, tc.signatureSize),
				},
				{
					name:      "32-byte Ed25519-sized public key",
					publicKey: make([]byte, ed25519.PublicKeySize), signature: signature,
					wantErr: fmt.Sprintf("public key is %d bytes, want %d", ed25519.PublicKeySize, tc.publicKeySize),
				},
			}
			for _, other := range mlDSATestCases() {
				if other.label == tc.label {
					continue
				}
				otherPub, _ := other.newKeyPair(t, 0)
				cases = append(cases, mlDSASizeCase{
					name:      "public key is " + other.label + " size",
					publicKey: otherPub,
					signature: signature,
					wantErr:   fmt.Sprintf("public key is %d bytes, want %d", len(otherPub), tc.publicKeySize),
				})
			}

			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					err := verifyPQCSignatureCompat(digest, tc.label, b64(c.publicKey), b64(c.signature))
					if err == nil {
						t.Fatalf("expected %s to be rejected", c.name)
					}
					if errors.Is(err, ErrMLDSANotImplemented) {
						t.Fatalf("expected a size/verification error, got unimplemented: %v", err)
					}
					if !strings.Contains(err.Error(), tc.label) {
						t.Errorf("error should name %q, got: %v", tc.label, err)
					}
					if !strings.Contains(err.Error(), c.wantErr) {
						t.Errorf("expected %q in error, got: %v", c.wantErr, err)
					}
				})
			}

			// Bundle-level size rejections with a valid legacy leg.
			bundleCases := []struct {
				name      string
				publicKey []byte
				signature []byte
			}{
				{"truncated public key", publicKey[:len(publicKey)-1], signature},
				{"oversized public key", append(append([]byte(nil), publicKey...), 0x00), signature},
				{"truncated signature", publicKey, signature[:len(signature)-1]},
				{"oversized signature", publicKey, append(append([]byte(nil), signature...), 0x00)},
			}
			for _, c := range bundleCases {
				t.Run("bundle/"+c.name, func(t *testing.T) {
					bundle := buildMLDSABundleWithMaterial(t, digest, tc.label, c.publicKey, c.signature)
					err := verifyMigrationSignatureBundle(digest, bundle)
					if err == nil {
						t.Fatalf("expected bundle-level %s to be rejected", c.name)
					}
					if !strings.Contains(err.Error(), tc.label) {
						t.Errorf("bundle error should name %q, got: %v", tc.label, err)
					}
				})
			}

			// Empty encoded material is rejected by the decoder before any
			// parameter-set verification (never silently treated as valid).
			for _, empty := range []struct {
				name      string
				publicKey string
				signature string
			}{
				{"empty public key", "", b64(signature)},
				{"empty signature", b64(publicKey), ""},
			} {
				t.Run("empty/"+empty.name, func(t *testing.T) {
					err := verifyPQCSignatureCompat(digest, tc.label, empty.publicKey, empty.signature)
					if err == nil {
						t.Fatalf("expected empty %s to be rejected", empty.name)
					}
					if errors.Is(err, ErrMLDSANotImplemented) {
						t.Fatalf("empty %s must not be reported as unimplemented ML-DSA", empty.name)
					}
				})
			}
		})
	}
}

// TestMLDSAWrongKeyTamperedAndSwappedMaterialRejected covers the remaining
// negative shapes at both the compat and bundle levels: a different key of the
// same parameter set, tampered keys/signatures at several positions, a valid
// signature over a different message, and truncated/oversized material.
func TestMLDSAWrongKeyTamperedAndSwappedMaterialRejected(t *testing.T) {
	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			digest := []byte("sovereign-mohawk ml-dsa wrong-key/tamper negative control")
			pubA, privA := tc.newKeyPair(t, 0)
			pubB, privB := tc.newKeyPair(t, 1)
			sigA := tc.sign(t, privA, digest)
			sigB := tc.sign(t, privB, digest)

			// Controls: both genuine keys/signatures verify.
			if err := verifyPQCSignatureCompat(digest, tc.label, b64(pubA), b64(sigA)); err != nil {
				t.Fatalf("control: key A should verify, got: %v", err)
			}
			if err := verifyPQCSignatureCompat(digest, tc.label, b64(pubB), b64(sigB)); err != nil {
				t.Fatalf("control: key B should verify, got: %v", err)
			}
			if err := verifyMigrationSignatureBundle(digest, buildMLDSABundleWithMaterial(t, digest, tc.label, pubA, sigA)); err != nil {
				t.Fatalf("control: bundle should verify, got: %v", err)
			}

			otherMessage := append([]byte("not the digest: "), digest...)
			cases := []struct {
				name      string
				publicKey []byte
				signature []byte
			}{
				{"signature by a different key of the same parameter set", pubA, sigB},
				{"public key of a different key of the same parameter set", pubB, sigA},
				{"tampered signature (first byte)", pubA, tamperByte(sigA, 0)},
				{"tampered signature (middle byte)", pubA, tamperByte(sigA, len(sigA)/2)},
				{"tampered signature (last byte)", pubA, tamperByte(sigA, len(sigA)-1)},
				{"tampered public key (last byte)", tamperByte(pubA, len(pubA)-1), sigA},
				{"valid signature over a different message", pubA, tc.sign(t, privA, otherMessage)},
				{"truncated signature", pubA, sigA[:len(sigA)-1]},
				{"oversized signature", pubA, append(append([]byte(nil), sigA...), 0x00)},
				{"truncated public key", pubA[:len(pubA)-1], sigA},
				{"oversized public key", append(append([]byte(nil), pubA...), 0x00), sigA},
			}

			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					err := verifyPQCSignatureCompat(digest, tc.label, b64(c.publicKey), b64(c.signature))
					if err == nil {
						t.Fatalf("expected %s to be rejected", c.name)
					}
					if errors.Is(err, ErrMLDSANotImplemented) {
						t.Fatalf("expected a real verification/size error, got unimplemented: %v", err)
					}
					if !strings.Contains(err.Error(), tc.label) {
						t.Errorf("error should name %q, got: %v", tc.label, err)
					}
					// The bundle gate must reject the same PQC material too.
					bundle := buildMLDSABundleWithMaterial(t, digest, tc.label, c.publicKey, c.signature)
					if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
						t.Fatalf("expected bundle-level rejection for %s", c.name)
					}
				})
			}
		})
	}
}

// TestMLDSAGenericAndEmptyLabelsNeverDefault pins the label policy: generic
// ML-DSA labels and the deprecated compat alias never select a parameter set
// or fall through to Ed25519, empty labels are an explicit error, and concrete
// labels remain case/whitespace tolerant.
func TestMLDSAGenericAndEmptyLabelsNeverDefault(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa label policy")
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)
	pubB64, sigB64 := b64(publicKey), b64(signature)

	// Ed25519 control material: under a generic label it must still be
	// ErrMLDSANotImplemented, never a verification success.
	edSeed := sha256.Sum256([]byte("sovereign-mohawk/ml-dsa/ed25519-label-control"))
	edPriv := ed25519.NewKeyFromSeed(edSeed[:])
	edPub := edPriv.Public().(ed25519.PublicKey)
	edSig := ed25519.Sign(edPriv, digest)

	materials := []struct {
		name string
		pub  string
		sig  string
	}{
		{"genuine ml-dsa-65", pubB64, sigB64},
		{"ed25519", b64(edPub), b64(edSig)},
	}

	for _, label := range []string{
		"ml-dsa", "mldsa", "ML-DSA", " MlDsA ",
		"mldsa-ed25519-compat", "MLDSA-ED25519-COMPAT", " MLDSA-ED25519-COMPAT ",
	} {
		t.Run("generic/"+label, func(t *testing.T) {
			for _, material := range materials {
				err := verifyPQCSignatureCompat(digest, label, material.pub, material.sig)
				if !errors.Is(err, ErrMLDSANotImplemented) {
					t.Fatalf("expected ErrMLDSANotImplemented for %q with %s material, got: %v", label, material.name, err)
				}
				if strings.Contains(err.Error(), "verification failed") {
					t.Fatalf("generic label %q must not run a parameter-set verification: %v", label, err)
				}
			}
		})
	}

	for _, label := range []string{"", "   ", "\t", "\n"} {
		t.Run("empty/"+label, func(t *testing.T) {
			for _, material := range materials {
				err := verifyPQCSignatureCompat(digest, label, material.pub, material.sig)
				if err == nil {
					t.Fatalf("expected an empty label with %s material to be rejected", material.name)
				}
				if errors.Is(err, ErrMLDSANotImplemented) {
					t.Fatalf("empty label must not be reported as unimplemented ML-DSA (%s material)", material.name)
				}
				if !strings.Contains(err.Error(), "required") {
					t.Errorf("expected an explicit 'algorithm is required' error for %s material, got: %v", material.name, err)
				}
			}
		})
	}

	// Concrete labels are case/whitespace tolerant and still verify.
	for _, label := range []string{"ml-dsa-65", "ML-DSA-65", "  ml-dsa-65  ", "Ml-DsA-65"} {
		t.Run("concrete/"+label, func(t *testing.T) {
			if err := verifyPQCSignatureCompat(digest, label, pubB64, sigB64); err != nil {
				t.Fatalf("expected genuine ml-dsa-65 material to verify under %q, got: %v", label, err)
			}
		})
	}

	// Bundle-level generic label with genuine ML-DSA-65 material is rejected.
	bundle := buildMLDSABundleWithMaterial(t, digest, "ml-dsa", publicKey, signature)
	if err := verifyMigrationSignatureBundle(digest, bundle); !errors.Is(err, ErrMLDSANotImplemented) {
		t.Fatalf("expected bundle-level generic label rejection, got: %v", err)
	}
}

// TestMLDSAEd25519MaterialUnderEveryConcreteLabelRejected pins the
// never-confuse-Ed25519-with-ML-DSA rule at the verifier level: Ed25519 key
// material and Ed25519 signatures are rejected under every concrete ML-DSA
// label, including the 32-vs-1952 packed public key size for ml-dsa-65.
// Ed25519 remains accepted only under the explicit classical label.
func TestMLDSAEd25519MaterialUnderEveryConcreteLabelRejected(t *testing.T) {
	digest := []byte("sovereign-mohawk ml-dsa ed25519 confusion negative control")
	edSeed := sha256.Sum256([]byte("sovereign-mohawk/ml-dsa/ed25519-material-control"))
	edPriv := ed25519.NewKeyFromSeed(edSeed[:])
	edPub := edPriv.Public().(ed25519.PublicKey)
	edSig := ed25519.Sign(edPriv, digest)

	for _, tc := range mlDSATestCases() {
		t.Run(tc.label, func(t *testing.T) {
			mlPub, mlPriv := tc.newKeyPair(t, 0)
			mlSig := tc.sign(t, mlPriv, digest)

			// Controls: genuine ML-DSA verifies, Ed25519 verifies classically.
			if err := verifyPQCSignatureCompat(digest, tc.label, b64(mlPub), b64(mlSig)); err != nil {
				t.Fatalf("control: genuine %s should verify, got: %v", tc.label, err)
			}
			if err := verifyPQCSignatureCompat(digest, "ed25519", b64(edPub), b64(edSig)); err != nil {
				t.Fatalf("control: Ed25519 should verify under the explicit classical label, got: %v", err)
			}

			cases := []struct {
				name      string
				publicKey []byte
				signature []byte
			}{
				{"Ed25519 key and signature under the ML-DSA label", edPub, edSig},
				{"valid ML-DSA key with an Ed25519 signature", mlPub, edSig},
				{"Ed25519 key with a valid ML-DSA signature", edPub, mlSig},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					err := verifyPQCSignatureCompat(digest, tc.label, b64(c.publicKey), b64(c.signature))
					if err == nil {
						t.Fatalf("expected %s to be rejected under %s", c.name, tc.label)
					}
					if errors.Is(err, ErrMLDSANotImplemented) {
						t.Fatalf("expected a real ML-DSA verification/size error, got unimplemented: %v", err)
					}
					if !strings.Contains(err.Error(), tc.label) {
						t.Errorf("error should name %q, got: %v", tc.label, err)
					}
					bundle := buildMLDSABundleWithMaterial(t, digest, tc.label, c.publicKey, c.signature)
					if err := verifyMigrationSignatureBundle(digest, bundle); err == nil {
						t.Fatalf("expected bundle-level rejection for %s under %s", c.name, tc.label)
					}
				})
			}
		})
	}

	// Explicit 32-vs-1952 packed public key size for ml-dsa-65.
	t.Run("ml-dsa-65_32_byte_public_key_vs_1952", func(t *testing.T) {
		tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
		_, mlPriv := tc.newKeyPair(t, 0)
		mlSig := tc.sign(t, mlPriv, digest)
		err := verifyPQCSignatureCompat(digest, "ml-dsa-65", b64(make([]byte, ed25519.PublicKeySize)), b64(mlSig))
		if err == nil {
			t.Fatal("expected a 32-byte public key to be rejected under ml-dsa-65")
		}
		if want := "public key is 32 bytes, want 1952"; !strings.Contains(err.Error(), want) {
			t.Errorf("expected the explicit %q packed-size error, got: %v", want, err)
		}
	})
}

// TestMLDSAMaterialEncodingAcceptsBase64RawBase64AndPEM checks the accepted
// encoded forms for the PQC leg: standard base64, unpadded base64, and PEM
// blocks (public key and signature).
func TestMLDSAMaterialEncodingAcceptsBase64RawBase64AndPEM(t *testing.T) {
	tc := mlDSATestCaseByLabel(t, "ml-dsa-65")
	digest := []byte("sovereign-mohawk ml-dsa material encoding")
	publicKey, privateKey := tc.newKeyPair(t, 0)
	signature := tc.sign(t, privateKey, digest)

	pubForms := map[string]string{
		"base64 std": base64.StdEncoding.EncodeToString(publicKey),
		"base64 raw": base64.RawStdEncoding.EncodeToString(publicKey),
		"pem":        string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA PUBLIC KEY", Bytes: publicKey})),
	}
	sigForms := map[string]string{
		"base64 std": base64.StdEncoding.EncodeToString(signature),
		"base64 raw": base64.RawStdEncoding.EncodeToString(signature),
		"pem":        string(pem.EncodeToMemory(&pem.Block{Type: "ML-DSA SIGNATURE", Bytes: signature})),
	}

	for pubName, pub := range pubForms {
		for sigName, sig := range sigForms {
			t.Run(pubName+"_"+sigName, func(t *testing.T) {
				if err := verifyPQCSignatureCompat(digest, "ml-dsa-65", pub, sig); err != nil {
					t.Fatalf("expected %s public key / %s signature to verify, got: %v", pubName, sigName, err)
				}
			})
		}
	}

	// Undecodable material must be rejected rather than defaulted.
	if err := verifyPQCSignatureCompat(digest, "ml-dsa-65", strings.Repeat("z", 40), base64.StdEncoding.EncodeToString(signature)); err == nil {
		t.Fatal("expected an undecodable public key to be rejected")
	}
	if err := verifyPQCSignatureCompat(digest, "ml-dsa-65", base64.StdEncoding.EncodeToString(publicKey), strings.Repeat("z", 40)); err == nil {
		t.Fatal("expected an undecodable signature to be rejected")
	}
}

// FuzzMLDSAVerifyPQCSignatureCompatNoPanic fuzzes the PQC compat verifier with
// arbitrary labels and encoded material, asserting that it never panics, that
// an empty label is always an explicit "required" error rather than an
// unimplemented-ML-DSA or verification error, and that the exact valid
// ml-dsa-65 fixture still verifies.
func FuzzMLDSAVerifyPQCSignatureCompatNoPanic(f *testing.F) {
	f.Add("ml-dsa-65", fuzzMLDSAPubB64, fuzzMLDSASigB64)
	f.Add("ml-dsa", fuzzMLDSAPubB64, fuzzMLDSASigB64)
	f.Add("", fuzzMLDSAPubB64, fuzzMLDSASigB64)
	f.Add("ml-dsa-44", fuzzMLDSAPubB64, fuzzMLDSASigB64)
	f.Fuzz(func(t *testing.T, algorithm, publicKey, signature string) {
		err := verifyPQCSignatureCompat(fuzzMLDSADigest, algorithm, publicKey, signature)
		if algorithm == "" {
			if err == nil {
				t.Fatalf("empty algorithm must be rejected")
			}
			if errors.Is(err, ErrMLDSANotImplemented) {
				t.Fatalf("empty algorithm must not be reported as unimplemented ML-DSA")
			}
			if !strings.Contains(err.Error(), "required") {
				t.Fatalf("empty algorithm must produce an explicit 'required' error, got: %v", err)
			}
		}
		if algorithm == "ml-dsa-65" && publicKey == fuzzMLDSAPubB64 && signature == fuzzMLDSASigB64 {
			if err != nil {
				t.Fatalf("valid ml-dsa-65 fixture failed to verify: %v", err)
			}
		}
	})
}

var (
	fuzzMLDSADigest                  = []byte("sovereign-mohawk ml-dsa fuzz digest")
	fuzzMLDSAPub, fuzzMLDSASig       = mustFixedMLDSA65Fixture(fuzzMLDSADigest)
	fuzzMLDSAPubB64, fuzzMLDSASigB64 = b64(fuzzMLDSAPub), b64(fuzzMLDSASig)
)

// fixedMLDSA65Fixture builds a deterministic ml-dsa-65 key/signature pair
// without a *testing.T, used for fuzz seed corpus entries.
func fixedMLDSA65Fixture(digest []byte) (publicKey, signature []byte, ok bool) {
	seed := sha256.Sum256([]byte("sovereign-mohawk/mldsa/fuzz/seed"))
	pk, sk := mldsa65.NewKeyFromSeed(&seed)
	pubBytes, err := pk.MarshalBinary()
	if err != nil {
		return nil, nil, false
	}
	sig := make([]byte, mldsa65.SignatureSize)
	if err := mldsa65.SignTo(sk, digest, nil, false, sig); err != nil {
		return nil, nil, false
	}
	return pubBytes, sig, true
}

func mustFixedMLDSA65Fixture(digest []byte) (publicKey, signature []byte) {
	publicKey, signature, ok := fixedMLDSA65Fixture(digest)
	if !ok {
		panic("failed to build the ml-dsa-65 fuzz fixture")
	}
	return publicKey, signature
}
