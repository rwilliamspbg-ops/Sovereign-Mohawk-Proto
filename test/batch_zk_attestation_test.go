package test

import (
	"math/big"
	"testing"

	internalpkg "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/batch"
)

// TestBatchAggregator_ZKCircuitAttestation verifies that the aggregator's
// gradient-commitment path verifies a round/tier-bound Groth16 proof and
// rejects tampered proofs, mismatched commitments, and replayed proofs in a
// different round/tier.
func TestBatchAggregator_ZKCircuitAttestation(t *testing.T) {
	cfg := weightAggregatorConfig()
	const round, tier = uint64(42), uint64(1)

	preimage := internalpkg.DataCommitmentDigest([]byte("gradient-round-zk-test"))
	proof, commitment, err := internalpkg.ProveDataCommitmentContext(preimage, big.NewInt(int64(round)), big.NewInt(int64(tier)))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext: %v", err)
	}

	agg := batch.NewAggregator(cfg)
	agg.GradientCommitment = commitment
	agg.GradientProof = proof
	agg.Round = round
	agg.Tier = tier
	if err := agg.ProcessRound(batch.ModeHonest); err != nil {
		t.Fatalf("ProcessRound with valid context-bound ZK proof: %v", err)
	}
	if !agg.Verified {
		t.Fatal("expected Verified=true after successful ZK attestation")
	}

	// Tampered proof must be rejected.
	tampered := make([]byte, len(proof))
	copy(tampered, proof)
	if len(tampered) > 0 {
		tampered[len(tampered)/2] ^= 0xFF
	}
	agg2 := batch.NewAggregator(cfg)
	agg2.GradientCommitment = commitment
	agg2.GradientProof = tampered
	agg2.Round = round
	agg2.Tier = tier
	if err := agg2.ProcessRound(batch.ModeHonest); err == nil {
		t.Fatal("expected tampered proof to be rejected")
	}

	// Wrong commitment must be rejected.
	otherPreimage := internalpkg.DataCommitmentDigest([]byte("other-gradient"))
	_, otherCommitment, err := internalpkg.ProveDataCommitmentContext(otherPreimage, big.NewInt(int64(round)), big.NewInt(int64(tier)))
	if err != nil {
		t.Fatalf("ProveDataCommitmentContext(other): %v", err)
	}
	agg3 := batch.NewAggregator(cfg)
	agg3.GradientCommitment = otherCommitment
	agg3.GradientProof = proof // proof for original commitment
	agg3.Round = round
	agg3.Tier = tier
	if err := agg3.ProcessRound(batch.ModeHonest); err == nil {
		t.Fatal("expected proof/commitment mismatch to be rejected")
	}

	// Replayed proof in a different round/tier must be rejected: the proof
	// is bound to the aggregation context, not just to a commitment.
	agg4 := batch.NewAggregator(cfg)
	agg4.GradientCommitment = commitment
	agg4.GradientProof = proof
	agg4.Round = round + 1
	agg4.Tier = tier
	if err := agg4.ProcessRound(batch.ModeHonest); err == nil {
		t.Fatal("expected replayed proof in a different round to be rejected")
	}

	// Missing context (zero round/tier) must not silently verify a
	// round-42 proof.
	agg5 := batch.NewAggregator(cfg)
	agg5.GradientCommitment = commitment
	agg5.GradientProof = proof
	if err := agg5.ProcessRound(batch.ModeHonest); err == nil {
		t.Fatal("expected proof with missing aggregation context to be rejected")
	}
}
