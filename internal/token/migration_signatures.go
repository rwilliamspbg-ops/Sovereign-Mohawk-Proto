package token

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"github.com/cloudflare/circl/sign/mldsa/mldsa87"
)

// ErrMLDSANotImplemented reports that a bundle requests an ML-DSA label this
// repository cannot verify: a generic label that names no concrete FIPS 204
// parameter set ("ml-dsa"/"mldsa"), or the deprecated
// "mldsa-ed25519-compat" alias. Concrete ml-dsa-44/65/87 signatures are
// verified for real with github.com/cloudflare/circl and never take this
// path. The error is returned instead of falling through to any other
// verifier, so no ML-DSA label can be satisfied by an Ed25519 or other
// non-ML-DSA signature.
var ErrMLDSANotImplemented = errors.New("ML-DSA signature verification is not implemented")

// migrationMLDSALabels are the algorithm labels that name ML-DSA without a
// concrete parameter set, plus the deprecated "ML-DSA label backed by an
// Ed25519 compat verifier" alias. They cannot be verified without guessing a
// parameter set, and the alias must never be satisfied by an Ed25519
// signature, so all are rejected with ErrMLDSANotImplemented. The concrete
// ml-dsa-44/65/87 labels are verified for real and are deliberately absent.
var migrationMLDSALabels = map[string]struct{}{
	"ml-dsa":               {},
	"mldsa":                {},
	"mldsa-ed25519-compat": {},
}

const migrationSigningDomain = "smp:pqc-migration:v2"

type MigrationSignatureBundle struct {
	LegacyAlgorithm string
	LegacyPublicKey string
	LegacySignature string
	PQCAlgorithm    string
	PQCPublicKey    string
	PQCSignature    string
}

func (b MigrationSignatureBundle) Enabled() bool {
	return strings.TrimSpace(b.LegacySignature) != "" || strings.TrimSpace(b.PQCSignature) != ""
}

func (b MigrationSignatureBundle) Complete() bool {
	return strings.TrimSpace(b.LegacyAlgorithm) != "" &&
		strings.TrimSpace(b.LegacyPublicKey) != "" &&
		strings.TrimSpace(b.LegacySignature) != "" &&
		strings.TrimSpace(b.PQCAlgorithm) != "" &&
		strings.TrimSpace(b.PQCPublicKey) != "" &&
		strings.TrimSpace(b.PQCSignature) != ""
}

// MigrationSigningDigest returns the canonical digest signed by both legacy and PQC keys.
func MigrationSigningDigest(symbol string, legacyAccount string, pqcAccount string, amountUnits int64, memo string, idempotencyKey string, nonce uint64) ([]byte, error) {
	payload := struct {
		Domain        string `json:"domain"`
		SchemaVersion int    `json:"schema_version"`
		Symbol        string `json:"symbol"`
		LegacyAccount string `json:"legacy_account"`
		PQCAccount    string `json:"pqc_account"`
		AmountUnits   int64  `json:"amount_units"`
		Memo          string `json:"memo,omitempty"`
		Idempotency   string `json:"idempotency_key,omitempty"`
		Nonce         uint64 `json:"nonce,omitempty"`
	}{
		Domain:        migrationSigningDomain,
		SchemaVersion: 2,
		Symbol:        strings.ToUpper(strings.TrimSpace(symbol)),
		LegacyAccount: strings.TrimSpace(legacyAccount),
		PQCAccount:    strings.TrimSpace(pqcAccount),
		AmountUnits:   amountUnits,
		Memo:          memo,
		Idempotency:   strings.TrimSpace(idempotencyKey),
		Nonce:         nonce,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal migration payload: %w", err)
	}
	digest := sha256.Sum256(encoded)
	return digest[:], nil
}

func verifyMigrationSignatureBundle(digest []byte, bundle MigrationSignatureBundle) error {
	if !bundle.Enabled() {
		return fmt.Errorf("cryptographic migration signatures were not provided")
	}
	if !bundle.Complete() {
		return fmt.Errorf("cryptographic migration signatures are incomplete")
	}
	if err := verifyLegacyECDSA(digest, bundle.LegacyAlgorithm, bundle.LegacyPublicKey, bundle.LegacySignature); err != nil {
		return err
	}
	if err := verifyPQCSignatureCompat(digest, bundle.PQCAlgorithm, bundle.PQCPublicKey, bundle.PQCSignature); err != nil {
		return err
	}
	return nil
}

func verifyLegacyECDSA(digest []byte, algorithm string, publicKey string, signature string) error {
	algo := strings.ToLower(strings.TrimSpace(algorithm))
	if algo == "" {
		algo = "ecdsa-p256-sha256"
	}
	if algo != "ecdsa-p256-sha256" && algo != "ecdsa" {
		return fmt.Errorf("unsupported legacy signature algorithm %q", algorithm)
	}
	pubRaw, err := decodeMaterial(publicKey)
	if err != nil {
		return fmt.Errorf("decode legacy public key: %w", err)
	}
	pub, err := parseECDSAP256PublicKey(pubRaw)
	if err != nil {
		return fmt.Errorf("parse legacy public key: %w", err)
	}
	sigRaw, err := decodeMaterial(signature)
	if err != nil {
		return fmt.Errorf("decode legacy signature: %w", err)
	}
	if verifyECDSASignature(pub, digest, sigRaw) {
		return nil
	}
	return fmt.Errorf("legacy signature verification failed")
}

// mlDSAParams binds one FIPS 204 parameter set label to circl's audited
// implementation. Public keys and signatures use the packed FIPS 204
// encodings emitted by circl's MarshalBinary (see mldsaXX.PublicKeySize and
// mldsaXX.SignatureSize); digest is the exact signed message.
type mlDSAParams struct {
	publicKeySize int
	signatureSize int
	verify        func(publicKey, message, signature []byte) bool
}

type mlDSA44Params struct{}

func (mlDSA44Params) verify(publicKey, message, signature []byte) bool {
	var pk mldsa44.PublicKey
	if err := pk.UnmarshalBinary(publicKey); err != nil {
		return false
	}
	return mldsa44.Verify(&pk, message, nil, signature)
}

type mlDSA65Params struct{}

func (mlDSA65Params) verify(publicKey, message, signature []byte) bool {
	var pk mldsa65.PublicKey
	if err := pk.UnmarshalBinary(publicKey); err != nil {
		return false
	}
	return mldsa65.Verify(&pk, message, nil, signature)
}

type mlDSA87Params struct{}

func (mlDSA87Params) verify(publicKey, message, signature []byte) bool {
	var pk mldsa87.PublicKey
	if err := pk.UnmarshalBinary(publicKey); err != nil {
		return false
	}
	return mldsa87.Verify(&pk, message, nil, signature)
}

// mlDSAParamsByLabel maps each supported ML-DSA label to its parameter set.
// There is no default and no fallback: an unknown or generic label is
// rejected by the caller rather than mapped to a neighbouring set.
var mlDSAParamsByLabel = map[string]mlDSAParams{
	"ml-dsa-44": {
		publicKeySize: mldsa44.PublicKeySize,
		signatureSize: mldsa44.SignatureSize,
		verify:        mlDSA44Params{}.verify,
	},
	"ml-dsa-65": {
		publicKeySize: mldsa65.PublicKeySize,
		signatureSize: mldsa65.SignatureSize,
		verify:        mlDSA65Params{}.verify,
	},
	"ml-dsa-87": {
		publicKeySize: mldsa87.PublicKeySize,
		signatureSize: mldsa87.SignatureSize,
		verify:        mlDSA87Params{}.verify,
	},
}

// verifyMLDSAParams verifies a packed FIPS 204 ML-DSA signature with the
// given parameter set. Wrong key sizes, a wrong key, and invalid signatures
// are all rejected; the length checks produce a clear error before circl's
// verifier is called, and a structurally valid but incorrect signature is
// rejected by circl itself.
func verifyMLDSAParams(digest []byte, algorithm string, params mlDSAParams, publicKey string, signature string) error {
	pubRaw, err := decodeMaterial(publicKey)
	if err != nil {
		return fmt.Errorf("decode ml-dsa %q public key: %w", algorithm, err)
	}
	if len(pubRaw) != params.publicKeySize {
		return fmt.Errorf("ml-dsa %q public key is %d bytes, want %d (packed FIPS 204 public key)", algorithm, len(pubRaw), params.publicKeySize)
	}
	sigRaw, err := decodeMaterial(signature)
	if err != nil {
		return fmt.Errorf("decode ml-dsa %q signature: %w", algorithm, err)
	}
	if len(sigRaw) != params.signatureSize {
		return fmt.Errorf("ml-dsa %q signature is %d bytes, want %d (packed FIPS 204 signature)", algorithm, len(sigRaw), params.signatureSize)
	}
	if !params.verify(pubRaw, digest, sigRaw) {
		return fmt.Errorf("ml-dsa %q signature verification failed", algorithm)
	}
	return nil
}

// verifyPQCSignatureCompat verifies the PQC leg of a dual-signature migration
// bundle.
//
// ML-DSA-44/65/87 are verified for real with github.com/cloudflare/circl
// v1.6.3 (sign/mldsa/mldsa44, mldsa65, mldsa87) against the exact digest and
// the packed FIPS 204 public key/signature encodings. Ed25519 is the only
// other implemented algorithm and is accepted exclusively under the explicit
// classical label "ed25519"; an Ed25519 key/signature never reaches an
// ML-DSA label. Labels that name ML-DSA without a concrete parameter set
// ("ml-dsa", "mldsa") and the deprecated "mldsa-ed25519-compat" alias are
// rejected with ErrMLDSANotImplemented rather than defaulting to a parameter
// set or to Ed25519.
//
// The algorithm is never defaulted: an empty label is an error rather than a
// silent selection of the ML-DSA path.
func verifyPQCSignatureCompat(digest []byte, algorithm string, publicKey string, signature string) error {
	algo := strings.ToLower(strings.TrimSpace(algorithm))
	if algo == "" {
		return fmt.Errorf("pqc signature algorithm is required; refusing to default")
	}
	if algo == "ed25519" {
		// The only classical verifier wired into this function: Ed25519 under
		// the explicit classical label. It is not a PQC implementation and is
		// not reachable under any ML-DSA label.
		return verifyEd25519Signature(digest, publicKey, signature)
	}
	if params, ok := mlDSAParamsByLabel[algo]; ok {
		return verifyMLDSAParams(digest, algo, params, publicKey, signature)
	}
	if _, unsupported := migrationMLDSALabels[algo]; unsupported {
		return fmt.Errorf("%w for algorithm %q: no concrete ML-DSA parameter set or deprecated Ed25519-compat alias is available; name ml-dsa-44/65/87 explicitly, and never accept an Ed25519 signature under an ML-DSA label", ErrMLDSANotImplemented, algorithm)
	}
	return fmt.Errorf("unsupported pqc signature algorithm %q", algorithm)
}

// verifyEd25519Signature is the classical Ed25519 verification used by the
// PQC leg when the bundle explicitly labels the algorithm "ed25519".
func verifyEd25519Signature(digest []byte, publicKey string, signature string) error {
	pubRaw, err := decodeMaterial(publicKey)
	if err != nil {
		return fmt.Errorf("decode pqc public key: %w", err)
	}
	pub, err := parseEd25519PublicKey(pubRaw)
	if err != nil {
		return fmt.Errorf("parse pqc public key: %w", err)
	}
	sigRaw, err := decodeMaterial(signature)
	if err != nil {
		return fmt.Errorf("decode pqc signature: %w", err)
	}
	if len(sigRaw) != ed25519.SignatureSize {
		return fmt.Errorf("pqc signature length %d != %d", len(sigRaw), ed25519.SignatureSize)
	}
	if !ed25519.Verify(pub, digest, sigRaw) {
		return fmt.Errorf("pqc signature verification failed")
	}
	return nil
}

func decodeMaterial(raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty value")
	}
	if strings.Contains(trimmed, "-----BEGIN") {
		block, _ := pem.Decode([]byte(trimmed))
		if block == nil {
			return nil, fmt.Errorf("invalid pem block")
		}
		return block.Bytes, nil
	}
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
		return decoded, nil
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(trimmed); err == nil {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(strings.TrimPrefix(trimmed, "0x")); err == nil {
		return decoded, nil
	}
	return nil, fmt.Errorf("value is neither PEM, base64, nor hex")
}

func parseECDSAP256PublicKey(raw []byte) (*ecdsa.PublicKey, error) {
	if pubAny, err := x509.ParsePKIXPublicKey(raw); err == nil {
		if pub, ok := pubAny.(*ecdsa.PublicKey); ok {
			if pub.Curve != elliptic.P256() {
				return nil, fmt.Errorf("expected P-256 ECDSA public key")
			}
			return pub, nil
		}
	}
	if len(raw) != 65 || raw[0] != 0x04 {
		return nil, fmt.Errorf("invalid uncompressed P-256 public key")
	}
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		return nil, fmt.Errorf("invalid uncompressed P-256 public key")
	}
	return pub, nil
}

func parseEd25519PublicKey(raw []byte) (ed25519.PublicKey, error) {
	if len(raw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(raw), nil
	}
	if pubAny, err := x509.ParsePKIXPublicKey(raw); err == nil {
		if pub, ok := pubAny.(ed25519.PublicKey); ok {
			return pub, nil
		}
	}
	return nil, fmt.Errorf("invalid ed25519 public key")
}

func verifyECDSASignature(pub *ecdsa.PublicKey, digest []byte, sig []byte) bool {
	if ecdsa.VerifyASN1(pub, digest, sig) {
		return true
	}
	if len(sig) != 64 {
		return false
	}
	r := new(big.Int).SetBytes(sig[:32])
	s := new(big.Int).SetBytes(sig[32:])
	return ecdsa.Verify(pub, digest, r, s)
}
