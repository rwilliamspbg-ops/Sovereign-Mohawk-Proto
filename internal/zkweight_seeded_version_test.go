package internal

import (
	"encoding/binary"
	"math/big"
	"strings"
	"testing"

	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
)

// This file pins the seeded envelope version gate.
//
// The seeded envelope version byte was bumped from 1 to 2 alongside the
// domain-separation fix for the length-extension break (see
// docs/ZK_SEEDED_PRIVACY_ADVISORY.md). Version 1 encoded the *old* public
// SecretCommit = MiMC(ClientSecret), which no longer corresponds to the value
// the circuit constrains.
//
// The requirement is that version-1 envelopes are REJECTED EXPLICITLY. They
// must not be silently reinterpreted under the new derivation: the two
// derivations produce different statements for the same (ClientSecret,
// RoundNonce) pair, so reinterpreting a version-1 envelope would either fail
// with an unrelated error or, worse, verify against a statement the prover
// never committed to.

// seededEnvelopeVersion1 builds a syntactically valid seeded envelope whose
// version byte is 1. It is a frame only: the proof bytes are filler, because
// the version gate must reject the frame before any Groth16 work happens.
func seededEnvelopeVersion1(t *testing.T) []byte {
	t.Helper()
	out := make([]byte, 0, weightSeededProofHeader+8)
	out = append(out, weightSeededProofMagic[:]...)
	out = append(out, weightSeededProofVersionLegacy)
	var arity [2]byte
	binary.BigEndian.PutUint16(arity[:], WeightGradientCount)
	out = append(out, arity[:]...)
	for i := 0; i < 9; i++ {
		var field [fr.Bytes]byte
		big.NewInt(int64(i + 1)).FillBytes(field[:])
		out = append(out, field[:]...)
	}
	return append(out, make([]byte, 8)...)
}

// TestSeededVersion1EnvelopeIsRejected asserts that a version-1 seeded
// envelope is refused, with an error that names the reason rather than
// reporting a generic decoding failure.
func TestSeededVersion1EnvelopeIsRejected(t *testing.T) {
	raw := seededEnvelopeVersion1(t)

	_, _, err := DecodeWeightSeededProof(raw)
	if err == nil {
		t.Fatal("DecodeWeightSeededProof accepted a version-1 seeded envelope; expected an explicit rejection")
	}
	msg := err.Error()
	if !strings.Contains(msg, "version 1") {
		t.Errorf("error = %q, want it to name the rejected version", msg)
	}
	if !strings.Contains(msg, "rejected") {
		t.Errorf("error = %q, want it to state that version 1 is rejected", msg)
	}
	if !strings.Contains(msg, "regenerate") {
		t.Errorf("error = %q, want it to tell the caller to regenerate the proof", msg)
	}
}

// TestSeededVersion2EnvelopeIsAccepted pins the other side of the gate: the
// current version must decode normally, so the version check is not a blanket
// refusal of the envelope format.
func TestSeededVersion2EnvelopeIsAccepted(t *testing.T) {
	st := WeightSeededStatement{
		ModelHashBefore: big.NewInt(1), ModelHashAfter: big.NewInt(2),
		DatasetCommitment: big.NewInt(3), GradNormBound: big.NewInt(4),
		DPEpsilon: big.NewInt(5), NoiseNormBound: big.NewInt(6),
		UpdateHash: big.NewInt(7), SecretCommit: big.NewInt(8),
		RoundNonce: big.NewInt(9),
	}
	raw, err := EncodeWeightSeededProof([]byte("proof-bytes"), st)
	if err != nil {
		t.Fatalf("EncodeWeightSeededProof: %v", err)
	}
	if raw[4] != weightSeededProofVersion {
		t.Fatalf("encoded version byte = %d, want %d", raw[4], weightSeededProofVersion)
	}

	proofBytes, decoded, err := DecodeWeightSeededProof(raw)
	if err != nil {
		t.Fatalf("DecodeWeightSeededProof on a current-version envelope: %v", err)
	}
	if string(proofBytes) != "proof-bytes" {
		t.Errorf("decoded proof bytes = %q, want %q", proofBytes, "proof-bytes")
	}
	if !equalWeightSeededStatements(decoded, st) {
		t.Errorf("decoded statement does not round-trip:\n got %+v\nwant %+v", decoded, st)
	}
}

// TestSeededUnknownVersionIsRejected covers a future/unknown version: it must
// be refused with its own message and must NOT be given the version-1
// explanation, which would be misleading.
func TestSeededUnknownVersionIsRejected(t *testing.T) {
	raw := seededEnvelopeVersion1(t)
	raw[4] = 7

	_, _, err := DecodeWeightSeededProof(raw)
	if err == nil {
		t.Fatal("DecodeWeightSeededProof accepted an unknown seeded version; expected a rejection")
	}
	msg := err.Error()
	if !strings.Contains(msg, "unsupported seeded proof version 7") {
		t.Errorf("error = %q, want the unsupported-version message", msg)
	}
	if strings.Contains(msg, "version 1") {
		t.Errorf("error = %q, want it not to reuse the version-1 explanation", msg)
	}
}

// TestSeededVersion1RejectedThroughPublicVerifyPaths asserts that the version
// gate is not bypassed by the higher-level verification entry points: a
// version-1 envelope must fail there too, not only in the raw decoder.
func TestSeededVersion1RejectedThroughPublicVerifyPaths(t *testing.T) {
	raw := seededEnvelopeVersion1(t)

	if ok, err := VerifyWeightSeededProof(raw); err == nil || ok {
		t.Errorf("VerifyWeightSeededProof accepted a version-1 envelope: ok=%v err=%v", ok, err)
	}
	if ok, err := VerifyWeightProof(raw); err == nil || ok {
		t.Errorf("VerifyWeightProof accepted a version-1 envelope: ok=%v err=%v", ok, err)
	}
	expected := WeightStatement{
		ModelHashBefore: big.NewInt(1), ModelHashAfter: big.NewInt(2),
		DatasetCommitment: big.NewInt(3), GradNormBound: big.NewInt(4),
		DPEpsilon: big.NewInt(5), NoiseNormBound: big.NewInt(6),
		UpdateHash: big.NewInt(7), SecretCommit: big.NewInt(8),
		RoundNonce: big.NewInt(9),
	}
	if ok, err := VerifyWeightSeededProofAgainst(raw, expected); err == nil || ok {
		t.Errorf("VerifyWeightSeededProofAgainst accepted a version-1 envelope: ok=%v err=%v", ok, err)
	}
}
