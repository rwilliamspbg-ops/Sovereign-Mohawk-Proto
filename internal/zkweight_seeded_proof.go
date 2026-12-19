package internal

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/big"

	"github.com/consensys/gnark-crypto/ecc/bn254/fr"
)

var weightSeededProofMagic = [4]byte{'S', 'M', 'S', 'D'}

// weightSeededProofVersion is the current seeded envelope version.
//
// Version 1 used the pre-domain-separation derivation
// (SecretCommit = MiMC(ClientSecret), NoiseSeed = MiMC(ClientSecret,
// RoundNonce)). That derivation was structurally broken: the public
// SecretCommit was exactly the MiMC chaining state of the private seed
// derivation, so any holder of the public proof envelope could length-extend
// it and reproduce the private NoiseSeed. Version 2 uses the domain-separated,
// secret-last derivation in zkweight_seeded_derivation.go.
//
// Version 1 envelopes are rejected explicitly: they are not silently
// reinterpreted under the new derivation, because the two derivations produce
// different statements for the same inputs.
const weightSeededProofVersion = byte(2)

// weightSeededProofVersionLegacy is the rejected pre-domain-separation
// version. It is recognised only so the decoder can refuse it with a precise
// reason instead of a generic "unsupported version" error.
const weightSeededProofVersionLegacy = byte(1)

const weightSeededProofHeader = 4 + 1 + 2 + 9*fr.Bytes

// EncodeWeightSeededProof frames a seeded proof with its public statement.
func EncodeWeightSeededProof(proof []byte, st WeightSeededStatement) ([]byte, error) {
	out := make([]byte, 0, weightSeededProofHeader+len(proof))
	out = append(out, weightSeededProofMagic[:]...)
	out = append(out, weightSeededProofVersion)
	var arity [2]byte
	binary.BigEndian.PutUint16(arity[:], WeightGradientCount)
	out = append(out, arity[:]...)
	for i, value := range []*big.Int{
		st.ModelHashBefore, st.ModelHashAfter, st.DatasetCommitment,
		st.GradNormBound, st.DPEpsilon, st.NoiseNormBound,
		st.UpdateHash, st.SecretCommit, st.RoundNonce,
	} {
		if value == nil {
			return nil, fmt.Errorf("seeded public input %d is nil", i)
		}
		var field [fr.Bytes]byte
		fieldElement(value).FillBytes(field[:])
		out = append(out, field[:]...)
	}
	return append(out, proof...), nil
}

// DecodeWeightSeededProof decodes a seeded proof and its public statement.
// Every rejection is wrapped in ErrWeightMalformedProof so callers can test
// it with errors.Is and never need string matching.
func DecodeWeightSeededProof(raw []byte) ([]byte, WeightSeededStatement, error) {
	var st WeightSeededStatement
	malformed := func(format string, args ...any) ([]byte, WeightSeededStatement, error) {
		return nil, st, fmt.Errorf("%w: %s", ErrWeightMalformedProof, fmt.Sprintf(format, args...))
	}
	if len(raw) < weightSeededProofHeader {
		return malformed("seeded proof too short: %d bytes (header is %d)", len(raw), weightSeededProofHeader)
	}
	if !bytes.Equal(raw[:4], weightSeededProofMagic[:]) {
		return malformed("seeded proof has wrong magic")
	}
	switch raw[4] {
	case weightSeededProofVersion:
	case weightSeededProofVersionLegacy:
		return nil, st, fmt.Errorf("%w: seeded proof version 1 uses the vulnerable pre-domain-separation derivation and is rejected; regenerate the proof with version %d", ErrWeightMalformedProof, weightSeededProofVersion)
	default:
		return malformed("unsupported seeded proof version %d", raw[4])
	}
	if n := binary.BigEndian.Uint16(raw[5:7]); int(n) != WeightGradientCount {
		return malformed("seeded proof arity %d, expected %d", n, WeightGradientCount)
	}
	off := 7
	values := make([]*big.Int, 9)
	for i := range values {
		values[i] = new(big.Int).SetBytes(raw[off : off+fr.Bytes])
		if values[i].Cmp(fr.Modulus()) >= 0 {
			return nil, st, fmt.Errorf("%w: seeded public input %d is not a canonical field element", ErrWeightMalformedProof, i)
		}
		off += fr.Bytes
	}
	st = WeightSeededStatement{
		ModelHashBefore: values[0], ModelHashAfter: values[1],
		DatasetCommitment: values[2], GradNormBound: values[3],
		DPEpsilon: values[4], NoiseNormBound: values[5],
		UpdateHash: values[6], SecretCommit: values[7], RoundNonce: values[8],
	}
	return raw[off:], st, nil
}

func weightStatementFromSeeded(st WeightSeededStatement) WeightStatement {
	return WeightStatement(st)
}

func weightSeededStatementFromLegacy(st WeightStatement) WeightSeededStatement {
	return WeightSeededStatement(st)
}

// VerifyWeightSeededProof verifies the embedded seeded public statement.
func VerifyWeightSeededProof(raw []byte) (bool, error) {
	proof, st, err := DecodeWeightSeededProof(raw)
	if err != nil {
		return false, err
	}
	return VerifyWeightUpdateSeeded(proof, st)
}

// VerifyWeightSeededProofStrict is the typed-error core for the seeded
// (production) mode: malformed envelopes return ErrWeightMalformedProof, a
// well-formed proof under a different statement returns
// ErrWeightStatementMismatch, and a matching statement that fails the pairing
// returns ErrWeightProofRejected. VerifyWeightSeededProofAgainst delegates
// here so every caller gets the same discrimination.
func VerifyWeightSeededProofStrict(raw []byte, expected WeightStatement) (bool, error) {
	proof, actual, err := DecodeWeightSeededProof(raw)
	if err != nil {
		return false, err
	}
	want := weightSeededStatementFromLegacy(expected)
	if !equalWeightSeededStatements(actual, want) {
		return false, fmt.Errorf("%w: seeded statement mismatch (secret_commit/%x round_nonce/%x vs %x/%x)",
			ErrWeightStatementMismatch,
			actual.SecretCommit, actual.RoundNonce,
			want.SecretCommit, want.RoundNonce)
	}
	ok, err := VerifyWeightUpdateSeeded(proof, actual)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, fmt.Errorf("%w: seeded proof failed pairing verification", ErrWeightProofRejected)
	}
	return true, nil
}

// VerifyWeightSeededProofAgainst verifies a seeded proof against an expected
// public statement. The private client secret and derived seed are not framed.
// A mismatch is reported as ErrWeightStatementMismatch rather than a silent
// (false, nil), so a caller cannot treat "wrong statement" as success or
// confuse it with a malformed envelope.
func VerifyWeightSeededProofAgainst(raw []byte, expected WeightStatement) (bool, error) {
	return VerifyWeightSeededProofStrict(raw, expected)
}

func equalWeightSeededStatements(a, b WeightSeededStatement) bool {
	left := []*big.Int{a.ModelHashBefore, a.ModelHashAfter, a.DatasetCommitment, a.GradNormBound, a.DPEpsilon, a.NoiseNormBound, a.UpdateHash, a.SecretCommit, a.RoundNonce}
	right := []*big.Int{b.ModelHashBefore, b.ModelHashAfter, b.DatasetCommitment, b.GradNormBound, b.DPEpsilon, b.NoiseNormBound, b.UpdateHash, b.SecretCommit, b.RoundNonce}
	for i := range left {
		if left[i] == nil || right[i] == nil || fieldElement(left[i]).Cmp(fieldElement(right[i])) != 0 {
			return false
		}
	}
	return true
}
