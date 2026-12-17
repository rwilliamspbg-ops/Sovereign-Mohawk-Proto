package token

import (
	"bytes"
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
	"unicode"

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
	pub, err := decodeECDSAP256PublicKeyField(publicKey)
	if err != nil {
		return err
	}
	return verifyLegacyECDSASignatureField(pub, digest, signature)
}

// decodeECDSAP256PublicKeyField resolves the legacy ECDSA public key field. A
// P-256 public key may be a 65-byte uncompressed point or a PKIX DER encoding
// whose length varies, so the encoding cannot be fixed by a single length: every
// reading of the field is tried and the one that parses as a P-256 key is used.
// If two distinct readings both parse to different keys the field is ambiguous
// and is rejected rather than guessed.
func decodeECDSAP256PublicKeyField(publicKey string) (*ecdsa.PublicKey, error) {
	readings := materialReadings(publicKey)
	var matched *ecdsa.PublicKey
	for _, reading := range readings {
		pub, err := parseECDSAP256PublicKey(reading)
		if err != nil {
			continue
		}
		if matched == nil {
			matched = pub
			continue
		}
		if !matched.Equal(pub) {
			return nil, fmt.Errorf("public key is ambiguous: multiple encodings decode to different P-256 keys")
		}
	}
	if matched == nil {
		if len(readings) == 0 {
			return nil, fmt.Errorf("decode legacy public key: value is neither PEM, base64, nor hex")
		}
		return nil, fmt.Errorf("parse legacy public key: not a valid P-256 public key (want a 65-byte uncompressed point or PKIX DER; got a reading of %d bytes)", len(readings[0]))
	}
	return matched, nil
}

// verifyLegacyECDSASignatureField verifies the legacy signature field against
// pub. A P-256 signature may be a 64-byte raw r||s or a DER-encoded
// ECDSA-Sig-Value of varying length, so every reading of the field is tried; a
// reading that does not decode cannot verify, and a reading that verifies is
// authoritative. If no reading verifies, the field is rejected.
func verifyLegacyECDSASignatureField(pub *ecdsa.PublicKey, digest []byte, signature string) error {
	readings := materialReadings(signature)
	if len(readings) == 0 {
		return fmt.Errorf("decode legacy signature: value is neither PEM, base64, nor hex")
	}
	for _, reading := range readings {
		if verifyECDSASignature(pub, digest, reading) {
			return nil
		}
	}
	return fmt.Errorf("legacy signature verification failed")
}

// materialReadings returns every distinct byte sequence that raw can denote: a
// PEM payload, hex (with or without a 0x/0X prefix, tolerating embedded
// whitespace/newlines), standard base64, and unpadded base64. Hex and base64
// overlap on most inputs (a hex string is usually valid base64), so the
// readings carry no preference and callers must resolve them with a length or
// a successful parse rather than trusting the first decoding. Empty input, or
// input that is not decodable in any encoding, yields no readings.
func materialReadings(raw string) [][]byte {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	readings := make([][]byte, 0, 4)
	add := func(decoded []byte) {
		if len(decoded) == 0 {
			// Empty material is never valid, and a bare "0x" would otherwise
			// decode to an empty reading and look like accepted empty input.
			return
		}
		for _, existing := range readings {
			if bytes.Equal(existing, decoded) {
				return
			}
		}
		readings = append(readings, decoded)
	}
	if strings.Contains(trimmed, "-----BEGIN") {
		if block, _ := pem.Decode([]byte(trimmed)); block != nil {
			add(block.Bytes)
		}
		return readings
	}
	if decoded, ok := decodeHexMaterial(trimmed); ok {
		add(decoded)
	}
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil {
		add(decoded)
	}
	if decoded, err := base64.RawStdEncoding.DecodeString(trimmed); err == nil {
		add(decoded)
	}
	return readings
}

// decodeHexMaterial decodes hex text, tolerating an optional 0x/0X prefix
// and embedded whitespace (spaces, tabs, CR/LF and other Unicode whitespace).
// The prefix must be adjacent to the hex digits; whitespace inside the value
// is ignored so that a key or signature copied across lines still decodes.
// Whitespace is stripped from the hex reading only: base64 readings keep Go's
// own decoder rules, so the reading set -- and therefore the packed-size
// disambiguation used by exactMaterialReading -- is unchanged for base64
// input. It reports false when the value is not hex, including the empty
// remainder of a bare "0x"/"0X" prefix.
func decodeHexMaterial(raw string) ([]byte, bool) {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "0x") {
		value = value[2:]
	} else if strings.HasPrefix(value, "0X") {
		value = value[2:]
	}
	value = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, value)
	if value == "" {
		return nil, false
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil, false
	}
	return decoded, true
}

// exactMaterialReading returns the unique reading of raw that is exactly want
// bytes. Hex and base64 cannot both produce the same length for a non-empty
// value: hex uses two characters per byte while base64 uses about 1.33, and
// base64 padding can only shorten a reading by at most two bytes. The length
// is therefore a disambiguator rather than a guess: a hex string that is also
// valid base64 resolves to the hex reading, and a base64 string resolves to
// base64 even when every character happens to be a hex digit.
func exactMaterialReading(raw string, want int) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty value")
	}
	for _, reading := range materialReadings(trimmed) {
		if len(reading) == want {
			return reading, nil
		}
	}
	return nil, fmt.Errorf("no encoding of the value is exactly %d bytes", want)
}

// decodeMLDSAMaterial decodes one ML-DSA field (public key or signature) whose
// packed FIPS 204 length is known, returning the reading of exactly that many
// bytes. Hex-encoded material is therefore accepted without a special case: a
// hex encoding of want bytes is 2*want characters, while the base64 reading of
// that same string is about 1.5*want bytes, so the exact-length reading is the
// hex one. base64 and PEM are unchanged.
func decodeMLDSAMaterial(raw, label, field string, want int) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty value")
	}
	if decoded, err := exactMaterialReading(trimmed, want); err == nil {
		return decoded, nil
	}
	// Diagnose with the reading closest to the packed size so the reported
	// length is the real one for hex as well as base64 input; this path never
	// accepts.
	decoded, diagErr := nearestMaterialReading(trimmed, want)
	if diagErr != nil {
		return nil, fmt.Errorf("decode ml-dsa %q %s: %w", label, field, diagErr)
	}
	return nil, fmt.Errorf("ml-dsa %q %s is %d bytes, want %d (packed FIPS 204 %s)", label, field, len(decoded), want, field)
}

// nearestMaterialReading returns the reading of raw whose length is closest to
// want, for error messages only. Hex and base64 of the same text differ by
// about 50% in length, so the closest reading is the intended encoding in both
// directions: a hex key reports its own length rather than the 1.5x length the
// base64 reading would produce. It never accepts material.
func nearestMaterialReading(raw string, want int) ([]byte, error) {
	readings := materialReadings(raw)
	if len(readings) == 0 {
		return nil, fmt.Errorf("value is neither PEM, base64, nor hex")
	}
	best := readings[0]
	bestDistance := absInt(len(best) - want)
	for _, reading := range readings[1:] {
		if d := absInt(len(reading) - want); d < bestDistance {
			best, bestDistance = reading, d
		}
	}
	return best, nil
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// decodeEd25519PublicKey resolves the Ed25519 public key field. The packed key
// is 32 bytes and a PKIX-encoded key is 44, so the readings are resolved by
// which one parses as an Ed25519 key rather than by a fixed length; a
// hex-encoded 32-byte key still resolves to the hex reading because its base64
// reading is 48 bytes and does not parse.
func decodeEd25519PublicKey(publicKey string) (ed25519.PublicKey, error) {
	readings := materialReadings(publicKey)
	var matched ed25519.PublicKey
	found := false
	for _, reading := range readings {
		pub, err := parseEd25519PublicKey(reading)
		if err != nil {
			continue
		}
		if !found {
			matched, found = pub, true
			continue
		}
		if !matched.Equal(pub) {
			return nil, fmt.Errorf("public key is ambiguous: multiple encodings decode to different Ed25519 keys")
		}
	}
	if !found {
		if len(readings) == 0 {
			return nil, fmt.Errorf("decode pqc public key: value is neither PEM, base64, nor hex")
		}
		return nil, fmt.Errorf("parse pqc public key: invalid ed25519 public key (want 32 bytes raw or PKIX DER; got a reading of %d bytes)", len(readings[0]))
	}
	return matched, nil
}

// decodeEd25519SignatureMaterial returns the 64-byte Ed25519 signature reading.
// Hex-encoded signatures are accepted: the hex reading of a 64-byte signature
// is 128 characters while the base64 reading of that string is 96 bytes, so the
// exact-length reading is unambiguous.
func decodeEd25519SignatureMaterial(signature string) ([]byte, error) {
	trimmed := strings.TrimSpace(signature)
	if trimmed == "" {
		return nil, fmt.Errorf("empty value")
	}
	if decoded, err := exactMaterialReading(trimmed, ed25519.SignatureSize); err == nil {
		return decoded, nil
	}
	decoded, diagErr := nearestMaterialReading(trimmed, ed25519.SignatureSize)
	if diagErr != nil {
		return nil, fmt.Errorf("decode pqc signature: value is neither PEM, base64, nor hex")
	}
	return nil, fmt.Errorf("pqc signature length %d != %d", len(decoded), ed25519.SignatureSize)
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
	pubRaw, err := decodeMLDSAMaterial(publicKey, algorithm, "public key", params.publicKeySize)
	if err != nil {
		return err
	}
	sigRaw, err := decodeMLDSAMaterial(signature, algorithm, "signature", params.signatureSize)
	if err != nil {
		return err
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
	pub, err := decodeEd25519PublicKey(publicKey)
	if err != nil {
		return err
	}
	sigRaw, err := decodeEd25519SignatureMaterial(signature)
	if err != nil {
		return err
	}
	if !ed25519.Verify(pub, digest, sigRaw) {
		return fmt.Errorf("pqc signature verification failed")
	}
	return nil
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
