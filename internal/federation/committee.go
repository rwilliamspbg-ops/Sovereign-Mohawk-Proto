// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Federation wiring for the verifiable committee election.

package federation

import (
	"context"
	"errors"

	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

// CommitteeElection exposes the hbft committee coordinator as a federation
// component. It is deliberately thin: all cryptographic verification stays in
// internal/hbft.
type CommitteeElection struct {
	coordinator *hbft.CommitteeCoordinator
}

// NewCommitteeElection constructs a federation committee election from a beacon
// provider and VRF verifier. A nil beacon provider or VRF verifier is rejected
// by the hbft constructor.
func NewCommitteeElection(beacons hbft.BeaconProvider, vrf hbft.VRFVerifier, domainTag []byte) (*CommitteeElection, error) {
	coordinator, err := hbft.NewCommitteeCoordinator(beacons, vrf, domainTag)
	if err != nil {
		return nil, err
	}
	return &CommitteeElection{coordinator: coordinator}, nil
}

// Elect elects a committee for epoch, fetching and verifying the beacon first.
func (c *CommitteeElection) Elect(ctx context.Context, epoch uint64, candidates []hbft.CandidateProof, targetSize int) (hbft.ElectionResult, error) {
	if c == nil || c.coordinator == nil {
		return hbft.ElectionResult{}, errors.New("federation: nil committee election")
	}
	return c.coordinator.Elect(ctx, epoch, candidates, targetSize)
}

// NewCoordinatorWithCommitteeElection builds a federation coordinator with an
// attached committee election. Use NewCoordinator for the existing no-election
// behavior.
func NewCoordinatorWithCommitteeElection(config TierConfig, serverAddr, parentAddr string, election *CommitteeElection) (*Coordinator, error) {
	coordinator, err := NewCoordinator(config, serverAddr, parentAddr)
	if err != nil {
		return nil, err
	}
	coordinator.committeeElection = election
	return coordinator, nil
}

// NewCoordinatorWithCommitteeElectionSource builds a coordinator whose RPC
// aggregation path uses the election. candidates returns candidate proofs for
// an epoch, targetSize is the committee size, and epochFunc supplies the
// current epoch. identity pins each node's signing key and is required: without
// it a SourceNodeID is an unauthenticated claim. Election/candidate/quorum/
// identity failures skip the round instead of aggregating an unelected set.
// The older NewCoordinatorWithCommitteeElection attaches the election for
// explicit ElectCommittee calls only; use this constructor when the RPC
// aggregation path must be committee-bounded.
func NewCoordinatorWithCommitteeElectionSource(
	config TierConfig,
	serverAddr, parentAddr string,
	election *CommitteeElection,
	identity *NodeKeyRegistry,
	candidates func(context.Context, uint64) ([]hbft.CandidateProof, error),
	targetSize int,
	epochFunc func() uint64,
) (*Coordinator, error) {
	handler, err := NewRPCHandlerWithCommittee(config, serverAddr, election, identity, candidates, targetSize, epochFunc)
	if err != nil {
		return nil, err
	}
	coordinator, err := newCoordinatorWithHandler(config, handler, parentAddr)
	if err != nil {
		return nil, err
	}
	coordinator.committeeElection = election
	return coordinator, nil
}

// ElectCommittee elects a committee using the coordinator's attached election.
func (c *Coordinator) ElectCommittee(ctx context.Context, epoch uint64, candidates []hbft.CandidateProof, targetSize int) (hbft.ElectionResult, error) {
	if c == nil || c.committeeElection == nil {
		return hbft.ElectionResult{}, errors.New("federation: coordinator has no committee election")
	}
	return c.committeeElection.Elect(ctx, epoch, candidates, targetSize)
}
