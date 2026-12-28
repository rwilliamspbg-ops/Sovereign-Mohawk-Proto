// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// AG-05: bind a published aggregate to the input set that produced it.
//
// Why this exists
// ---------------
// A Byzantine aggregator can select, drop, or forge gradients and still
// publish a plausible-looking aggregate. Per-input identity binding
// (committee_identity.go) proves who submitted each gradient, but nothing
// on the aggregation path proves that the published output was computed
// from that input set. This file closes that gap behind an opt-in flag:
//
//   - InputDigest   commits to the exact input gradients (sorted, raw float
//                   bits) that the aggregator consumed.
//   - OutputDigest  commits to the exact aggregate that will be applied.
//   - SignBinding   is an Ed25519 signature over (round, InputDigest,
//                   OutputDigest) by the aggregator's signing key.
//
// The binding is attached to the GradientMessage the federation aggregation
// produces and is verified before the consumer applies it. Any failure,
// including an invalid configuration, is fail-closed: the round is skipped
// and the aggregate is not published or applied.
//
// Invariant (flag OFF)
// --------------------
// With MOHAWK_AGGREGATE_OUTPUT_BINDING unset/false the handler never computes
// a digest, never signs, and leaves GradientMessage.OutputBinding nil. The
// aggregate payload and its wire encoding (versions 1/2) are byte-identical to
// the pre-AG-05 behavior; the Multi-Krum math and n_used are untouched.
//
// Privacy: this file never logs gradient values. Logs carry digests, key
// fingerprints, round ids, and decisions only.

package federation

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"math"
	"os"
	"sort"
	"strings"
)

const (
	// aggregateBindingDomain separates this attestation from every other
	// signature in the protocol (per-input gradients, committee proofs).
	aggregateBindingDomain = "sovereign-mohawk/federation-aggregate-binding/v1"

	// EnvAggregateOutputBinding is the master switch. It defaults to off:
	// unset, empty, "0", or "false" preserve the current behavior exactly.
	EnvAggregateOutputBinding = "MOHAWK_AGGREGATE_OUTPUT_BINDING"
	// EnvAggregateBindingKeyFile carries the aggregator's Ed25519 signing key
	// (a 32-byte seed or a 64-byte private key) in hex or base64.
	EnvAggregateBindingKeyFile = "MOHAWK_AGGREGATE_OUTPUT_BINDING_KEY_FILE"
	// EnvAggregateBindingVerifierKeyFile carries the verifier's Ed25519
	// public key. When unset the handler derives it from the signing key,
	// which is correct for a single-process deployment; cross-tier setups
	// should point it at the aggregator that produced the aggregate.
	EnvAggregateBindingVerifierKeyFile = "MOHAWK_AGGREGATE_OUTPUT_BINDING_VERIFIER_KEY_FILE"
)

// AggregateBinding is the AG-05 attestation attached to an aggregate.
// Signature is over the canonical message built by SignBinding; it never
// covers the gradient values directly, so the binding itself is safe to log
// as an opaque identifier plus digests.
type AggregateBinding struct {
	Round        uint64 `json:"round"`
	InputDigest  string `json:"input_digest"`
	OutputDigest string `json:"output_digest"`
	KeyID        string `json:"key_id"`
	Signature    []byte `json:"signature"`
}

// keyID returns a short, non-sensitive fingerprint of the signing public key
// (first 8 bytes of SHA-256). It lets logs distinguish which aggregator
// signed a round without carrying node identities.
func keyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// AggregateBindingConfig is the validated ON configuration. A nil config in
// an RPCHandler means the flag is off and the pre-AG-05 path is used.
type AggregateBindingConfig struct {
	SigningKey  ed25519.PrivateKey
	VerifierKey ed25519.PublicKey
}

// LoadAggregateBindingConfig reads the flag and keys from the environment.
//
// It returns (nil, nil) when the flag is unset/false, which is the default
// and the bit-compat path. It returns an error when the flag is enabled but
// the configuration is missing or invalid, and when the flag itself carries
// an unknown value: callers must fail closed rather than silently disabling
// the guard.
func LoadAggregateBindingConfig() (*AggregateBindingConfig, error) {
	raw := strings.TrimSpace(os.Getenv(EnvAggregateOutputBinding))
	if raw == "" {
		return nil, nil
	}
	switch strings.ToLower(raw) {
	case "0", "false":
		return nil, nil
	case "1", "true":
		// enabled, continue below
	default:
		return nil, fmt.Errorf("%s=%q is not a valid boolean (want true/false/1/0); refusing to run with an ambiguous binding configuration", EnvAggregateOutputBinding, raw)
	}

	keyFile := strings.TrimSpace(os.Getenv(EnvAggregateBindingKeyFile))
	if keyFile == "" {
		return nil, fmt.Errorf("%s is enabled but %s is not set; refusing to sign aggregates without a configured aggregator key", EnvAggregateOutputBinding, EnvAggregateBindingKeyFile)
	}
	signingKey, err := LoadEd25519PrivateKeyFile(keyFile)
	if err != nil {
		return nil, fmt.Errorf("load aggregator signing key from %s: %w", keyFile, err)
	}
	verifierKey, err := loadVerifierKey()
	if err != nil {
		return nil, err
	}
	if verifierKey == nil {
		pub, ok := signingKey.Public().(ed25519.PublicKey)
		if !ok {
			return nil, errors.New("aggregate binding: signing key has no Ed25519 public key")
		}
		verifierKey = append(ed25519.PublicKey(nil), pub...)
	}
	return &AggregateBindingConfig{SigningKey: signingKey, VerifierKey: verifierKey}, nil
}

func loadVerifierKey() (ed25519.PublicKey, error) {
	file := strings.TrimSpace(os.Getenv(EnvAggregateBindingVerifierKeyFile))
	if file == "" {
		return nil, nil
	}
	pub, err := LoadEd25519PublicKeyFile(file)
	if err != nil {
		return nil, fmt.Errorf("load aggregate binding verifier key from %s: %w", file, err)
	}
	return pub, nil
}

// LoadEd25519PrivateKeyFile reads a 32-byte seed or 64-byte private key from
// a file containing hex, base64, or raw bytes. No plaintext key material is
// ever logged; errors describe the file and the shape, not the contents.
func LoadEd25519PrivateKeyFile(path string) (ed25519.PrivateKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key file: %w", err)
	}
	decoded, err := decodeKeyMaterial(raw)
	if err != nil {
		return nil, err
	}
	switch len(decoded) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(decoded), nil
	case ed25519.PrivateKeySize:
		key := ed25519.PrivateKey(decoded)
		if len(key.Public().(ed25519.PublicKey)) != ed25519.PublicKeySize {
			return nil, errors.New("aggregate binding: private key has an invalid public-key half")
		}
		return key, nil
	default:
		return nil, fmt.Errorf("aggregate binding: key material is %d bytes, want 32 (seed) or 64 (private key)", len(decoded))
	}
}

// LoadEd25519PublicKeyFile reads a 32-byte public key from a file containing
// hex, base64, or raw bytes.
func LoadEd25519PublicKeyFile(path string) (ed25519.PublicKey, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key file: %w", err)
	}
	decoded, err := decodeKeyMaterial(raw)
	if err != nil {
		return nil, err
	}
	if len(decoded) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("aggregate binding: public key is %d bytes, want 32", len(decoded))
	}
	return append(ed25519.PublicKey(nil), decoded...), nil
}

// decodeKeyMaterial accepts hex, base64, or raw bytes. Hex/base64 are
// tried first so a text file with trailing newline still works; raw 32/64
// byte files are detected by length after trimming a single trailing newline.
func decodeKeyMaterial(raw []byte) ([]byte, error) {
	candidate := bytes.TrimSpace(raw)
	if decoded, err := hex.DecodeString(string(candidate)); err == nil && len(decoded) > 0 {
		return decoded, nil
	}
	if decoded, err := base64.StdEncoding.DecodeString(string(candidate)); err == nil && len(decoded) > 0 {
		return decoded, nil
	}
	if len(candidate) == ed25519.SeedSize || len(candidate) == ed25519.PrivateKeySize {
		return append([]byte(nil), candidate...), nil
	}
	return nil, fmt.Errorf("key material is not valid hex or base64 and is not %d/%d raw bytes", ed25519.SeedSize, ed25519.PrivateKeySize)
}

func bytesTrimNewline(raw []byte) []byte {
	return []byte(strings.TrimSpace(string(raw)))
}

// ComputeInputDigest commits to the exact input gradients the aggregator
// consumed. Gradients are ordered by (round, source, gradient id, vector
// fingerprint) so the digest is independent of arrival order while still
// covering multiplicity: dropping or adding any input changes it. Values are
// encoded as raw float64 bit patterns, so no text conversion can reinterpret
// -0, NaN payloads, or precision between producer and verifier.
func ComputeInputDigest(inputs []*GradientMessage) (string, error) {
	canonical, err := canonicalInputs(inputs)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// ComputeOutputDigest commits to the aggregate that will be applied: its
// round, identity, dimension, exact vector bits, norm, and timestamp. Path
// hops and the byzantine proof are provenance, not applied content, so they
// are excluded and may be extended by a forwarding tier without invalidating
// the binding over the values the consumer applies.
func ComputeOutputDigest(aggregate *GradientMessage) (string, error) {
	if aggregate == nil {
		return "", errors.New("aggregate binding: nil aggregate")
	}
	if aggregate.DimensionCount <= 0 || len(aggregate.GradientData) != aggregate.DimensionCount {
		return "", fmt.Errorf("aggregate binding: dimension count %d does not match %d components", aggregate.DimensionCount, len(aggregate.GradientData))
	}
	h := sha256.New()
	h.Write([]byte(aggregateBindingDomain + "/output"))
	var buf [8]byte
	writeHashUint64(h, aggregate.AggregationRound)
	writeSigningString(h, aggregate.GradientID)
	var dim [4]byte
	binaryBigEndianPutUint32(dim[:], uint32(aggregate.DimensionCount))
	h.Write(dim[:])
	for _, v := range aggregate.GradientData {
		binaryBigEndianPutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}
	binaryBigEndianPutUint64(buf[:], math.Float64bits(aggregate.Norm))
	h.Write(buf[:])
	binaryBigEndianPutUint64(buf[:], uint64(aggregate.Timestamp.UnixNano()))
	h.Write(buf[:])
	sum := sha256.Sum256(h.Sum(nil))
	return hex.EncodeToString(sum[:]), nil
}

// canonicalInputs returns the deterministic byte encoding of the input set.
func canonicalInputs(inputs []*GradientMessage) ([]byte, error) {
	if inputs == nil {
		return nil, errors.New("aggregate binding: nil input set")
	}
	type entry struct {
		g  *GradientMessage
		fp string
	}
	entries := make([]entry, 0, len(inputs))
	for _, g := range inputs {
		if g == nil {
			return nil, errors.New("aggregate binding: nil input gradient")
		}
		if g.DimensionCount <= 0 || len(g.GradientData) != g.DimensionCount {
			return nil, fmt.Errorf("aggregate binding: input %q has dimension count %d but %d components", g.GradientID, g.DimensionCount, len(g.GradientData))
		}
		fp, err := gradientVectorFingerprint(g)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry{g: g, fp: fp})
	}
	// Deterministic ordering; multiplicity is preserved so a duplicated input
	// still changes the digest in the way the aggregator saw it.
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.g.AggregationRound != b.g.AggregationRound {
			return a.g.AggregationRound < b.g.AggregationRound
		}
		if a.g.SourceNodeID != b.g.SourceNodeID {
			return a.g.SourceNodeID < b.g.SourceNodeID
		}
		if a.g.GradientID != b.g.GradientID {
			return a.g.GradientID < b.g.GradientID
		}
		return a.fp < b.fp
	})

	h := sha256.New()
	h.Write([]byte(aggregateBindingDomain + "/input"))
	var buf [8]byte
	var dim [4]byte
	binaryBigEndianPutUint32(dim[:], uint32(len(entries)))
	h.Write(dim[:])
	for _, e := range entries {
		g := e.g
		binaryBigEndianPutUint64(buf[:], g.AggregationRound)
		h.Write(buf[:])
		writeSigningString(h, g.SourceNodeID)
		writeSigningString(h, g.GradientID)
		binaryBigEndianPutUint32(dim[:], uint32(g.DimensionCount))
		h.Write(dim[:])
		for _, v := range g.GradientData {
			binaryBigEndianPutUint64(buf[:], math.Float64bits(v))
			h.Write(buf[:])
		}
	}
	return h.Sum(nil), nil
}

// gradientVectorFingerprint identifies a gradient's authenticated content
// without exposing it: SHA-256 over the domain, round, ids, dimension and
// raw bits.
func gradientVectorFingerprint(g *GradientMessage) (string, error) {
	if g.DimensionCount <= 0 || len(g.GradientData) != g.DimensionCount {
		return "", fmt.Errorf("aggregate binding: input %q has dimension count %d but %d components", g.GradientID, g.DimensionCount, len(g.GradientData))
	}
	h := sha256.New()
	h.Write([]byte(aggregateBindingDomain + "/input-fp"))
	var buf [8]byte
	var dim [4]byte
	binaryBigEndianPutUint64(buf[:], g.AggregationRound)
	h.Write(buf[:])
	writeSigningString(h, g.SourceNodeID)
	writeSigningString(h, g.GradientID)
	binaryBigEndianPutUint32(dim[:], uint32(g.DimensionCount))
	h.Write(dim[:])
	for _, v := range g.GradientData {
		binaryBigEndianPutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}

// SignBinding builds the AG-05 attestation over the given digests. Digests
// must be non-empty hex strings; empty digests are rejected so a binding can
// never be created over an empty commitment.
func SignBinding(signingKey ed25519.PrivateKey, round uint64, inputDigest, outputDigest string) (*AggregateBinding, error) {
	if len(signingKey) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("aggregate binding: signing key is %d bytes, want %d", len(signingKey), ed25519.PrivateKeySize)
	}
	if strings.TrimSpace(inputDigest) == "" || strings.TrimSpace(outputDigest) == "" {
		return nil, errors.New("aggregate binding: refusing to sign empty input/output digest")
	}
	if !isHexDigest(inputDigest) || !isHexDigest(outputDigest) {
		return nil, errors.New("aggregate binding: digests must be lowercase hex SHA-256 strings")
	}
	pub, ok := signingKey.Public().(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("aggregate binding: signing key has no Ed25519 public key")
	}
	msg := bindingSigningMessage(round, inputDigest, outputDigest)
	return &AggregateBinding{
		Round:        round,
		InputDigest:  inputDigest,
		OutputDigest: outputDigest,
		KeyID:        keyID(pub),
		Signature:    ed25519.Sign(signingKey, msg),
	}, nil
}

// VerifyBinding checks the signature and that the binding commits to the
// supplied round and digests. It does not check that the digests match any
// actual gradients; use VerifyAggregate when the producer/inputs are available.
func VerifyBinding(binding *AggregateBinding, verifierKey ed25519.PublicKey, round uint64, inputDigest, outputDigest string) error {
	if binding == nil {
		return errors.New("aggregate binding: nil binding")
	}
	if verifierKey == nil {
		return errors.New("aggregate binding: nil verifier key")
	}
	if len(binding.Signature) != ed25519.SignatureSize {
		return fmt.Errorf("aggregate binding: signature is %d bytes, want %d", len(binding.Signature), ed25519.SignatureSize)
	}
	if binding.Round != round {
		return fmt.Errorf("aggregate binding: round mismatch: binding %d, message %d", binding.Round, round)
	}
	if binding.InputDigest != inputDigest || binding.OutputDigest != outputDigest {
		return errors.New("aggregate binding: digest mismatch (binding does not commit to the actual inputs/outputs)")
	}
	if !ed25519.Verify(verifierKey, bindingSigningMessage(binding.Round, binding.InputDigest, binding.OutputDigest), binding.Signature) {
		return errors.New("aggregate binding: invalid signature")
	}
	return nil
}

// VerifyAggregate verifies a bound aggregate against its inputs and, when
// inputs are non-nil, against the recomputed input digest. Passing nil inputs
// checks only the signature and the output digest; the input digest remains
// a commitment that the producer made and the verifier cannot recompute
// without the original input set.
func VerifyAggregate(aggregate *GradientMessage, verifierKey ed25519.PublicKey, inputs []*GradientMessage) error {
	if aggregate == nil {
		return errors.New("aggregate binding: nil aggregate")
	}
	if aggregate.OutputBinding == nil {
		return errors.New("aggregate binding: aggregate carries no binding; refusing to apply unverified output")
	}
	outputDigest, err := ComputeOutputDigest(aggregate)
	if err != nil {
		return fmt.Errorf("aggregate binding: %w", err)
	}
	if inputs == nil {
		// Without the input set we can still check the signature over the
		// producer's committed input digest and the recomputed output digest;
		// the input commitment itself is not recomputable here.
		return VerifyBinding(aggregate.OutputBinding, verifierKey, aggregate.AggregationRound, aggregate.OutputBinding.InputDigest, outputDigest)
	}
	inputDigest, err := ComputeInputDigest(inputs)
	if err != nil {
		return fmt.Errorf("aggregate binding: %w", err)
	}
	return VerifyBinding(aggregate.OutputBinding, verifierKey, aggregate.AggregationRound, inputDigest, outputDigest)
}

func bindingSigningMessage(round uint64, inputDigest, outputDigest string) []byte {
	h := sha256.New()
	h.Write([]byte(aggregateBindingDomain + "/signature"))
	var buf [8]byte
	binaryBigEndianPutUint64(buf[:], round)
	h.Write(buf[:])
	writeSigningString(h, inputDigest)
	writeSigningString(h, outputDigest)
	return h.Sum(nil)
}

func isHexDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func binaryBigEndianPutUint32(dst []byte, v uint32) {
	dst[0] = byte(v >> 24)
	dst[1] = byte(v >> 16)
	dst[2] = byte(v >> 8)
	dst[3] = byte(v)
}

func binaryBigEndianPutUint64(dst []byte, v uint64) {
	dst[0] = byte(v >> 56)
	dst[1] = byte(v >> 48)
	dst[2] = byte(v >> 40)
	dst[3] = byte(v >> 32)
	dst[4] = byte(v >> 24)
	dst[5] = byte(v >> 16)
	dst[6] = byte(v >> 8)
	dst[7] = byte(v)
}

// writeHashUint64 appends a big-endian uint64 to a hash. (wire.go already
// provides writeUint64 for bytes.Buffer.)
func writeHashUint64(h hash.Hash, v uint64) {
	var buf [8]byte
	binaryBigEndianPutUint64(buf[:], v)
	_, _ = h.Write(buf[:])
}

// AggregateBindingJSON returns a log-safe rendering of a binding: digests,
// key fingerprint and round, never gradient values.
func (b *AggregateBinding) AggregateBindingJSON() (string, error) {
	if b == nil {
		return "{}", nil
	}
	encoded, err := json.Marshal(struct {
		Round        uint64 `json:"round"`
		InputDigest  string `json:"input_digest"`
		OutputDigest string `json:"output_digest"`
		KeyID        string `json:"key_id"`
	}{b.Round, b.InputDigest, b.OutputDigest, b.KeyID})
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}
