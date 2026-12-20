package internal

import (
	"errors"
	"math/big"
	"testing"
)

func proveContext(t *testing.T, label string, round, tier uint64) ([]byte, *big.Int) {
	t.Helper()
	preimage := DataCommitmentDigest([]byte("gradient-" + label))
	proof, commitment, err := ProveDataCommitmentContext(preimage, big.NewInt(int64(round)), big.NewInt(int64(tier)))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext(%s): %v", label, err)
	}
	return proof, commitment
}

func uint64Ptr(v uint64) *uint64 { return &v }

func TestDataCommitmentContext_Valid(t *testing.T) {
	proof, commitment := proveContext(t, "valid", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, big.NewInt(42), big.NewInt(1))
	if err != nil {
		t.Fatalf("VerifyDataCommitmentProofContext: %v", err)
	}
	if !ok {
		t.Fatal("expected a genuine context-bound proof to verify")
	}
}

func TestDataCommitmentContext_WrongRound_Rejected(t *testing.T) {
	proof, commitment := proveContext(t, "wrong-round", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, big.NewInt(43), big.NewInt(1))
	if err != nil {
		t.Fatalf("VerifyDataCommitmentProofContext: %v", err)
	}
	if ok {
		t.Fatal("expected a proof verified in the wrong round to be rejected")
	}
}

func TestDataCommitmentContext_WrongTier_Rejected(t *testing.T) {
	proof, commitment := proveContext(t, "wrong-tier", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, big.NewInt(42), big.NewInt(2))
	if err != nil {
		t.Fatalf("VerifyDataCommitmentProofContext: %v", err)
	}
	if ok {
		t.Fatal("expected a proof verified in the wrong tier to be rejected")
	}
}

func TestDataCommitmentContext_MissingCommitment_Required(t *testing.T) {
	proof, _ := proveContext(t, "missing-commitment", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, nil, big.NewInt(42), big.NewInt(1))
	if !errors.Is(err, ErrProofCommitmentRequired) {
		t.Fatalf("expected ErrProofCommitmentRequired, got %v", err)
	}
	if ok {
		t.Fatal("expected verification with no commitment to fail closed")
	}
}

func TestDataCommitmentContext_MissingRound_Required(t *testing.T) {
	proof, commitment := proveContext(t, "missing-round", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, nil, big.NewInt(1))
	if !errors.Is(err, ErrProofContextRequired) {
		t.Fatalf("expected ErrProofContextRequired, got %v", err)
	}
	if ok {
		t.Fatal("expected verification with missing round to fail closed")
	}
}

func TestDataCommitmentContext_MissingTier_Required(t *testing.T) {
	proof, commitment := proveContext(t, "missing-tier", 42, 1)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, big.NewInt(42), nil)
	if !errors.Is(err, ErrProofContextRequired) {
		t.Fatalf("expected ErrProofContextRequired, got %v", err)
	}
	if ok {
		t.Fatal("expected verification with missing tier to fail closed")
	}
}

func TestDataCommitmentContext_TamperedProof_Rejected(t *testing.T) {
	proof, commitment := proveContext(t, "tampered", 42, 1)
	tampered := append([]byte(nil), proof...)
	if len(tampered) > 0 {
		tampered[len(tampered)/2] ^= 0xFF
	}
	ok, err := VerifyDataCommitmentProofContext(tampered, commitment, big.NewInt(42), big.NewInt(1))
	if err == nil && ok {
		t.Fatal("expected a tampered proof to be rejected")
	}
}

func TestDataCommitmentContext_ReplayedDifferentContext_Rejected(t *testing.T) {
	proof, commitment := proveContext(t, "replay", 7, 3)
	ok, err := VerifyDataCommitmentProofContext(proof, commitment, big.NewInt(8), big.NewInt(3))
	if err != nil {
		t.Fatalf("VerifyDataCommitmentProofContext: %v", err)
	}
	if ok {
		t.Fatal("expected a replayed proof in a different round to be rejected")
	}
}

func TestDataCommitmentRequest_FailClosed(t *testing.T) {
	proof, commitment := proveContext(t, "request", 5, 2)

	if ok, err := VerifyDataCommitmentRequest(proof, nil, uint64Ptr(5), uint64Ptr(2)); !errors.Is(err, ErrProofCommitmentRequired) {
		t.Fatalf("expected ErrProofCommitmentRequired, got %v", err)
	} else if ok {
		t.Fatal("expected no-commitment request to fail closed")
	}
	if ok, err := VerifyDataCommitmentRequest(proof, commitment, nil, uint64Ptr(2)); !errors.Is(err, ErrProofContextRequired) {
		t.Fatalf("expected ErrProofContextRequired for missing round, got %v", err)
	} else if ok {
		t.Fatal("expected missing-round request to fail closed")
	}
	if ok, err := VerifyDataCommitmentRequest(proof, commitment, uint64Ptr(5), nil); !errors.Is(err, ErrProofContextRequired) {
		t.Fatalf("expected ErrProofContextRequired for missing tier, got %v", err)
	} else if ok {
		t.Fatal("expected missing-tier request to fail closed")
	}
	ok, err := VerifyDataCommitmentRequest(proof, commitment, uint64Ptr(5), uint64Ptr(2))
	if err != nil {
		t.Fatalf("VerifyDataCommitmentRequest valid: %v", err)
	}
	if !ok {
		t.Fatal("expected a valid context-bound request to verify")
	}
}
