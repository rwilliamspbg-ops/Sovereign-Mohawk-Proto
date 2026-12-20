//go:build cgo

// Tests here exercise the plain-Go decision logic behind VerifyZKProof and
// BatchVerifyProofs (parseCommitmentHex, extractCommitment,
// verifyProofPayload) rather than the //export functions themselves — the
// same convention already used for AggregateUpdates/aggregateUpdatesCore in
// this package, since a `package main` intended for `-buildmode=c-shared`
// cannot build cgo (*C.char-crossing) code in a test binary.
package main

import (
	"errors"
	"math/big"
	"testing"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
)

func uint64Ptr(v uint64) *uint64 { return &v }

func TestVerifyProofPayload_CommitmentBound_ValidProof(t *testing.T) {
	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-42"))
	proofBytes, commitment, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}

	valid, err := verifyProofPayload(proofBytes, commitment, uint64Ptr(42), uint64Ptr(1))
	if err != nil {
		t.Fatalf("verifyProofPayload: %v", err)
	}
	if !valid {
		t.Fatalf("expected a genuine context-bound proof to verify true")
	}
}

func TestVerifyProofPayload_CommitmentBound_MismatchedCommitment(t *testing.T) {
	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-42"))
	proofBytes, _, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}

	wrongPreimage := internalpkg.DataCommitmentDigest([]byte("a-completely-different-payload"))
	_, wrongCommitment, err := internalpkg.ProveDataCommitmentContext(wrongPreimage, big.NewInt(43), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext (wrong): %v", err)
	}

	valid, err := verifyProofPayload(proofBytes, wrongCommitment, uint64Ptr(42), uint64Ptr(1))
	if err != nil {
		t.Fatalf("verifyProofPayload: %v", err)
	}
	if valid {
		t.Fatalf("expected a proof/commitment mismatch to fail verification, got valid=true")
	}
}

func TestVerifyProofPayload_WrongContext_Rejected(t *testing.T) {
	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-42"))
	proofBytes, commitment, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}

	valid, err := verifyProofPayload(proofBytes, commitment, uint64Ptr(43), uint64Ptr(1))
	if err != nil {
		t.Fatalf("verifyProofPayload: %v", err)
	}
	if valid {
		t.Fatalf("expected a proof verified in the wrong round to be rejected, got valid=true")
	}
}

func TestVerifyProofPayload_CommitmentAbsent_Required(t *testing.T) {
	// Regression: with no commitment, the payload must NOT fall back to the
	// retired content-free genesis identity. It must fail closed with an
	// explicit commitment-required error.
	valid, err := verifyProofPayload(internalpkg.GenesisProofBytes(), nil, uint64Ptr(1), uint64Ptr(1))
	if valid {
		t.Fatal("verifyProofPayload accepted a genesis proof without a commitment")
	}
	if !errors.Is(err, internalpkg.ErrProofCommitmentRequired) {
		t.Fatalf("expected ErrProofCommitmentRequired, got %v", err)
	}
}

func TestVerifyProofPayload_MissingContext_Required(t *testing.T) {
	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-42"))
	proofBytes, commitment, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}

	if valid, err := verifyProofPayload(proofBytes, commitment, nil, uint64Ptr(1)); valid || !errors.Is(err, internalpkg.ErrProofContextRequired) {
		t.Fatalf("expected rejection with ErrProofContextRequired for missing round, got valid=%v err=%v", valid, err)
	}
	if valid, err := verifyProofPayload(proofBytes, commitment, uint64Ptr(42), nil); valid || !errors.Is(err, internalpkg.ErrProofContextRequired) {
		t.Fatalf("expected rejection with ErrProofContextRequired for missing tier, got valid=%v err=%v", valid, err)
	}
}

func TestVerifyProofPayload_TamperedProof_Rejected(t *testing.T) {
	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-42"))
	proofBytes, commitment, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}
	tampered := append([]byte(nil), proofBytes...)
	if len(tampered) > 0 {
		tampered[len(tampered)/2] ^= 0xFF
	}
	valid, err := verifyProofPayload(tampered, commitment, uint64Ptr(42), uint64Ptr(1))
	if err == nil && valid {
		t.Fatal("expected a tampered proof to be rejected")
	}
}

func TestVerifyProofPayload_MissingAttestation_Rejected(t *testing.T) {
	// Empty proof with a valid-looking commitment/context must not verify.
	commitment := new(big.Int).SetBytes([]byte("not-a-real-commitment"))
	valid, err := verifyProofPayload(nil, commitment, uint64Ptr(1), uint64Ptr(1))
	if err == nil && valid {
		t.Fatal("expected an empty proof to be rejected")
	}
}
