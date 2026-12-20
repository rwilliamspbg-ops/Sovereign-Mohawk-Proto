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

// newCommitteeParts builds a signed-beacon election, its VRF key, beacon and
// candidate proofs for nodeIDs in epoch.
func newCommitteeParts(t *testing.T, epoch uint64, label string, nodeIDs []string) (*CommitteeElection, vrf.PrivateKey, hbft.EpochBeacon, []hbft.CandidateProof) {
	t.Helper()
	signer := ed25519.NewKeyFromSeed(bytesRepeat(0x31, 32))
	vrfPriv := vrf.NewKeyFromSeed(bytesRepeat(0x42, 32))
	randomness := federationTestRandomness(label)
	beacon := federationTestBeacon(epoch, randomness, signer, "test-beacon")
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{"test-beacon": signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}
	candidates := federationTestCandidates(epoch, beacon, vrfPriv, nodeIDs)
	return election, vrfPriv, beacon, candidates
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
	epoch := uint64(11)
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
	election, _, _, candidates := newCommitteeParts(t, epoch, "committee-aggregation", nodeIDs)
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

	identities, registry := newTestIdentities(t, nodeIDs...)
	handler, err := NewRPCHandlerWithCommittee(
		federationTestRPCHandlerConfig(),
		"",
		election,
		registry,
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
		handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], signTestGradient(t, identities, id, 1, []float64{1}))
	}
	handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], signTestGradient(t, identities, unselected, 1, []float64{100}))

	handler.flushPendingAggregations(ctx)
	if aggregated == nil {
		t.Fatal("expected an aggregate, got none")
	}
	// Five selected gradients with value 1 aggregate to mean 1, norm 1. A
	// non-elected 100 would dominate the mean and produce a much larger norm.
	if aggregated.Norm != 1 {
		t.Fatalf("committee aggregate norm = %v, want 1 (unelected node leaked in)", aggregated.Norm)
	}
	ev := handler.LastCommitteeEvidence()
	if ev.Skipped {
		t.Fatalf("positive committee round skipped: %+v", ev)
	}
	if len(ev.Participating) != 5 {
		t.Fatalf("participating = %v, want 5 elected nodes", ev.Participating)
	}
}

func TestRPCHandlerCommitteeFailClosedOnUnderQuorum(t *testing.T) {
	ctx := context.Background()
	epoch := uint64(12)
	election, _, _, fullCandidates := newCommitteeParts(t, epoch, "committee-fail-closed", []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"})
	result, err := election.Elect(ctx, epoch, fullCandidates, 5)
	if err != nil {
		t.Fatalf("elect committee: %v", err)
	}
	selectedSet := make(map[string]struct{}, len(result.SelectedNodeIDs))
	for _, id := range result.SelectedNodeIDs {
		selectedSet[id] = struct{}{}
	}
	identities, registry := newTestIdentities(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"}...)

	handler, err := NewRPCHandlerWithCommittee(
		federationTestRPCHandlerConfig(),
		"",
		election,
		registry,
		func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
			if gotEpoch != epoch {
				return nil, errors.New("wrong epoch")
			}
			// Only three valid candidates: the election must fail and the
			// round must be skipped, not aggregated with an unelected set.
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
			handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"], signTestGradient(t, identities, id, 1, []float64{1}))
		}
	}
	handler.flushPendingAggregations(ctx)
	if aggregated != nil {
		t.Fatalf("aggregated under-quorum committee: %+v", aggregated)
	}
	ev := handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "election_failed" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want election_failed", ev.Skipped, ev.SkipReason)
	}
}

func TestNewCoordinatorWithCommitteeElectionSourceUsesBoundedHandler(t *testing.T) {
	epoch := uint64(13)
	election, _, _, candidates := newCommitteeParts(t, epoch, "coordinator-source", []string{"node-a", "node-b", "node-c", "node-d", "node-e"})
	identities, registry := newTestIdentities(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}...)
	_ = identities
	coordinator, err := NewCoordinatorWithCommitteeElectionSource(
		federationTestRPCHandlerConfig(),
		"",
		"",
		election,
		registry,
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
	if handler.identity == nil {
		t.Fatal("coordinator committee handler has no identity registry")
	}
}
