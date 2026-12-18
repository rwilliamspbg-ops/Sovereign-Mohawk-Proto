// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0

package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/tmc/vrf"

	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

func federationTestRPCHandlerConfig() TierConfig {
	return TierConfig{
		TierID:                 "test-tier",
		Level:                  TierRegional,
		MinQuorumSize:          5,
		AggregationTimeoutMs:   1000,
		MaxBufferedGradients:   100,
		ByzantineToleranceFrac: 0,
	}
}

func federationTestSelectedGradient(id string, value float64) *GradientMessage {
	return &GradientMessage{
		GradientID:       "grad-" + id,
		SourceNodeID:     id,
		AggregationRound: 1,
		DimensionCount:   1,
		GradientData:     []float64{value},
		Norm:             value,
		PathHops:         []string{"test"},
	}
}

func TestRPCHandlerCommitteeAggregatesOnlyElectedNodes(t *testing.T) {
	ctx := context.Background()
	signer := ed25519.NewKeyFromSeed(bytesRepeat(0x31, 32))
	vrfPriv := vrf.NewKeyFromSeed(bytesRepeat(0x42, 32))
	epoch := uint64(11)
	randomness := federationTestRandomness("committee-aggregation")

	beacon := federationTestBeacon(epoch, randomness, signer, "test-beacon")
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{"test-beacon": signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
	candidates := federationTestCandidates(epoch, beacon, vrfPriv, nodeIDs)
	result, err := election.Elect(ctx, epoch, candidates, 5)
	if err != nil {
		t.Fatalf("elect committee: %v", err)
	}
	if len(result.SelectedNodeIDs) != 5 {
		t.Fatalf("selected %d nodes, want 5", len(result.SelectedNodeIDs))
	}

	selectedSet := make(map[string]struct{}, len(result.SelectedNodeIDs))
	for _, id := range result.SelectedNodeIDs {
		selectedSet[id] = struct{}{}
	}
	unselected := ""
	for _, id := range nodeIDs {
		if _, ok := selectedSet[id]; !ok {
			unselected = id
			break
		}
	}
	if unselected == "" {
		t.Fatal("expected an unselected candidate")
	}

	handler, err := NewRPCHandlerWithCommittee(
		federationTestRPCHandlerConfig(),
		"",
		election,
		func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
			if gotEpoch != epoch {
				return nil, errors.New("wrong epoch")
			}
			return candidates, nil
		},
		5,
		func() uint64 { return epoch },
	)
	if err != nil {
		t.Fatalf("new committee handler: %v", err)
	}
	var aggregated *GradientMessage
	handler.SetAggregationCallback(func(g *GradientMessage) { aggregated = g })

	for _, id := range result.SelectedNodeIDs {
		handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], federationTestSelectedGradient(id, 1))
	}
	handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], federationTestSelectedGradient(unselected, 100))

	handler.flushPendingAggregations(ctx)
	if aggregated == nil {
		t.Fatal("expected an aggregate, got none")
	}
	// Five selected gradients with value 1 aggregate to mean 1, norm 1. A
	// non-elected 100 would dominate the mean and produce a much larger norm.
	if aggregated.Norm != 1 {
		t.Fatalf("committee aggregate norm = %v, want 1 (unelected node leaked in)", aggregated.Norm)
	}
}

func TestRPCHandlerCommitteeFailClosedOnUnderQuorum(t *testing.T) {
	ctx := context.Background()
	signer := ed25519.NewKeyFromSeed(bytesRepeat(0x31, 32))
	vrfPriv := vrf.NewKeyFromSeed(bytesRepeat(0x42, 32))
	epoch := uint64(12)
	randomness := federationTestRandomness("committee-fail-closed")

	beacon := federationTestBeacon(epoch, randomness, signer, "test-beacon")
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{"test-beacon": signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}
	fullCandidates := federationTestCandidates(epoch, beacon, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"})
	result, err := election.Elect(ctx, epoch, fullCandidates, 5)
	if err != nil {
		t.Fatalf("elect committee: %v", err)
	}
	selectedSet := make(map[string]struct{}, len(result.SelectedNodeIDs))
	for _, id := range result.SelectedNodeIDs {
		selectedSet[id] = struct{}{}
	}

	handler, err := NewRPCHandlerWithCommittee(
		federationTestRPCHandlerConfig(),
		"",
		election,
		func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
			if gotEpoch != epoch {
				return nil, errors.New("wrong epoch")
			}
			return fullCandidates[:3], nil
		},
		5,
		func() uint64 { return epoch },
	)
	if err != nil {
		t.Fatalf("new committee handler: %v", err)
	}
	var aggregated *GradientMessage
	handler.SetAggregationCallback(func(g *GradientMessage) { aggregated = g })

	for _, id := range result.SelectedNodeIDs {
		if _, ok := selectedSet[id]; ok {
			handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], federationTestSelectedGradient(id, 1))
		}
	}
	// Three valid candidates cannot satisfy a 5-member committee: the round
	// must be skipped, not aggregated with an unelected set.
	handler.flushPendingAggregations(ctx)
	if aggregated != nil {
		t.Fatalf("aggregated under-quorum committee: %+v", aggregated)
	}
}

func TestNewCoordinatorWithCommitteeElectionSourceUsesBoundedHandler(t *testing.T) {
	signer := ed25519.NewKeyFromSeed(bytesRepeat(0x31, 32))
	vrfPriv := vrf.NewKeyFromSeed(bytesRepeat(0x42, 32))
	epoch := uint64(13)
	randomness := federationTestRandomness("coordinator-source")
	beacon := federationTestBeacon(epoch, randomness, signer, "test-beacon")
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{"test-beacon": signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}
	candidates := federationTestCandidates(epoch, beacon, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e"})
	coordinator, err := NewCoordinatorWithCommitteeElectionSource(
		federationTestRPCHandlerConfig(),
		"",
		"",
		election,
		func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
			if gotEpoch != epoch {
				return nil, errors.New("wrong epoch")
			}
			return candidates, nil
		},
		5,
		func() uint64 { return epoch },
	)
	if err != nil {
		t.Fatalf("new coordinator with committee source: %v", err)
	}
	handler := coordinator.rpcServer
	if handler.committeeElection == nil {
		t.Fatal("coordinator RPC handler does not carry the committee election")
	}
	if handler.committeeTargetSize != 5 || handler.committeeEpoch == nil || handler.committeeCandidates == nil {
		t.Fatal("coordinator committee handler is not fully configured")
	}
}

func bytesRepeat(b byte, n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func federationTestRandomness(label string) [32]byte {
	var out [32]byte
	sum := sha256.Sum256([]byte(label))
	copy(out[:], sum[:])
	return out
}
