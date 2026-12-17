package wasmhost

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"strings"
	"unicode"
)

// VerifyHotReloadIntegrity enforces integrity and provenance checks for inline
// WASM hot-reload payloads prior to module load.
func VerifyHotReloadIntegrity(wasmBin []byte, requiredHashHex string, signature string, publicKey string) error {
	if len(wasmBin) == 0 {
		return fmt.Errorf("empty wasm module")
	}

	requiredHashHex = strings.TrimSpace(requiredHashHex)
	signature = strings.TrimSpace(signature)
	publicKey = strings.TrimSpace(publicKey)
	if requiredHashHex == "" {
		return fmt.Errorf("module_sha256 is required for hot-reload")
	}
	if signature == "" {
		return fmt.Errorf("module_signature is required for hot-reload")
	}
	if publicKey == "" {
		return fmt.Errorf("module_public_key is required for hot-reload")
	}

	sum := sha256.Sum256(wasmBin)
	actual := hex.EncodeToString(sum[:])
	want := strings.TrimPrefix(strings.ToLower(requiredHashHex), "0x")
	if len(want) != sha256.Size*2 {
		return fmt.Errorf("module_sha256 length must be %d hex chars", sha256.Size*2)
	}
	if subtle.ConstantTimeCompare([]byte(actual), []byte(want)) != 1 {
		return fmt.Errorf("module_sha256 mismatch")
	}

	sigRaw, err := decodeEd25519SignatureMaterial(signature)
	if err != nil {
		return fmt.Errorf("decode module_signature: %w", err)
	}
	if len(sigRaw) != ed25519.SignatureSize {
		return fmt.Errorf("module_signature length %d != %d", len(sigRaw), ed25519.SignatureSize)
	}

	pub, err := decodeEd25519PublicKey(publicKey)
	if err != nil {
		return fmt.Errorf("parse module_public_key: %w", err)
	}
	if !ed25519.Verify(pub, sum[:], sigRaw) {
		return fmt.Errorf("module signature verification failed")
	}

	return nil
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

// nearestMaterialReading returns the reading of raw whose length is closest to
// want, for error messages only. Hex and base64 of the same text differ by
// about 50% in length, so the closest reading is the intended encoding in both
// directions: a hex signature reports its own length rather than the 1.5x
// length the base64 reading would produce. It never accepts material.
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

// decodeEd25519SignatureMaterial returns the 64-byte Ed25519 signature reading.
// Hex-encoded signatures are accepted: the hex reading of a 64-byte signature
// is 128 characters while the base64 reading of that string is 96 bytes, so
// the exact-length reading is the hex one. Base64 and PEM are unchanged.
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
		return nil, fmt.Errorf("value is neither PEM, base64, nor hex")
	}
	return nil, fmt.Errorf("signature length %d != %d", len(decoded), ed25519.SignatureSize)
}

// decodeEd25519PublicKey resolves the Ed25519 public key field. The packed key
// is 32 bytes and a PKIX-encoded key is 44, so the readings are resolved by
// which one parses as an Ed25519 key rather than by a fixed length; a
// hex-encoded 32-byte key still resolves to the hex reading because its base64
// reading is 48 bytes and does not parse. Two readings that parse to different
// keys are rejected instead of guessed.
func decodeEd25519PublicKey(publicKey string) (ed25519.PublicKey, error) {
	readings := materialReadings(publicKey)
	var matched ed25519.PublicKey
	found := false
	for _, reading := range readings {
		pub, err := parseEd25519PublicKeyBytes(reading)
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
			return nil, fmt.Errorf("value is neither PEM, base64, nor hex")
		}
		return nil, fmt.Errorf("invalid ed25519 public key (want 32 bytes raw or PKIX DER; got a reading of %d bytes)", len(readings[0]))
	}
	return matched, nil
}

// parseEd25519PublicKeyBytes decodes an already-decoded Ed25519 public key: a
// 32-byte raw key or a 44-byte PKIX DER-encoded key. It is used by
// decodeEd25519PublicKey to select the reading that actually parses.
func parseEd25519PublicKeyBytes(pubRaw []byte) (ed25519.PublicKey, error) {
	if len(pubRaw) == ed25519.PublicKeySize {
		return ed25519.PublicKey(pubRaw), nil
	}
	pubAny, err := x509.ParsePKIXPublicKey(pubRaw)
	if err != nil {
		return nil, fmt.Errorf("invalid ed25519 public key")
	}
	pub, ok := pubAny.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("invalid ed25519 public key")
	}
	return pub, nil
}
