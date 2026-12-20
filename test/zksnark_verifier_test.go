package test

import (
	"errors"
	"strings"
	"testing"

	internal "github.com/rwilliamspbg-ops/sovereign-mohawk-proto/internal"
)

func TestVerifyProof_RetiredGenesisRejectedByDefault(t *testing.T) {
	// The deterministic genesis proof: A=G1gen, B=G2gen, C=−G1gen. It satisfies
	// the fixed pairing identity under genesisVK, but that identity is
	// content-free and cannot attest to any data. By default it must be
	// rejected with the typed sentinel, in every non-production configuration.
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "")
	proof := internal.GenesisProofBytes()
	ok, err := internal.VerifyProof(proof, nil)
	if ok {
		t.Fatal("accepted the retired genesis placeholder by default")
	}
	if !errors.Is(err, internal.ErrGenesisPlaceholderRejected) {
		t.Fatalf("want ErrGenesisPlaceholderRejected, got %v", err)
	}
}

func TestVerifyProof_RetiredGenesisDevHatchAllowsPairing(t *testing.T) {
	// The default-OFF development hatch restores the retired pairing check so
	// the parse/pairing paths remain covered. This is a development hatch, not
	// a production mode, and must never be needed by real callers.
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "1")
	proof := internal.GenesisProofBytes()
	ok, err := internal.VerifyProof(proof, nil)
	if err != nil {
		t.Fatalf("development hatch rejected a valid genesis proof: %v", err)
	}
	if !ok {
		t.Fatal("development hatch did not accept the valid genesis proof")
	}
}

func TestVerifyProof_ProductionOverridesDevHatch(t *testing.T) {
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "1")
	t.Setenv("MOHAWK_PRODUCTION_MODE", "1")
	ok, err := internal.VerifyProof(internal.GenesisProofBytes(), nil)
	if ok {
		t.Fatal("production mode accepted the genesis placeholder despite the hatch")
	}
	if err == nil || !strings.Contains(err.Error(), "FAIL CLOSED") {
		t.Fatalf("want the production FAIL CLOSED error, got %v", err)
	}
}

func TestVerifyProof_TooSmall(t *testing.T) {
	// Hatch on so this exercises the size check rather than the policy gate.
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "1")
	// Proof shorter than 128 bytes must be rejected before any curve operations.
	proof := make([]byte, 64)
	ok, err := internal.VerifyProof(proof, nil)
	if err == nil {
		t.Fatal("Expected error for undersized proof, got nil")
	}
	if ok {
		t.Error("Expected false for undersized proof")
	}
}

func TestVerifyProof_InvalidPoint(t *testing.T) {
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "1")
	// 128 bytes of zeros are NOT valid compressed BN254 points (not on the curve).
	proof := make([]byte, 128)
	ok, err := internal.VerifyProof(proof, nil)
	if err == nil {
		t.Fatal("Expected error for all-zero (invalid-point) proof, got nil")
	}
	if ok {
		t.Error("Expected false for all-zero proof")
	}
}

func TestVerifyProof_WrongProof(t *testing.T) {
	t.Setenv(internal.EnvAllowGenesisPlaceholder, "1")
	// Corrupt the genesis proof's C point — pairing check must return false.
	proof := internal.GenesisProofBytes()
	// Flip a bit in the C component (bytes 96–127)
	proof[96] ^= 0x80
	// The modified bytes may fail point parsing or pairing; either is acceptable.
	ok, _ := internal.VerifyProof(proof, nil)
	if ok {
		t.Error("Expected false (or parse error) for corrupted proof, got true")
	}
}
