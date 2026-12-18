// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Federation wiring test for the committee election coordinator.

package federation

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"reflect"
	"testing"

	"github.com/tmc/vrf"

	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

const federationElectionDomain = "test/federation/committee/v1"

func federationTestBeacon(epoch uint64, randomness [32]byte, signer ed25519.PrivateKey, signerID string) hbft.EpochBeacon {
	msg := []byte("sovereign-mohawk/epoch-beacon/v1")
	msg = binary.BigEndian.AppendUint64(msg, epoch)
	msg = append(msg, randomness[:]...)
	msg = append(msg, 0)
	msg = append(msg, signerID...)
	return hbft.EpochBeacon{
		EpochID:    epoch,
		Randomness: randomness,
		SignerID:   signerID,
		Signature:  ed25519.Sign(signer, msg),
	}
}

func federationTestCandidates(epoch uint64, beacon hbft.EpochBeacon, priv vrf.PrivateKey, nodeIDs []string) []hbft.CandidateProof {
	hash := sha256.New()
	var epochBuf [8]byte
	binary.BigEndian.PutUint64(epochBuf[:], epoch)
	hash.Write(epochBuf[:])
	hash.Write(beacon.Randomness[:])
	hash.Write([]byte{0})
	hash.Write([]byte(beacon.SignerID))
	alpha := make([]byte, 0, 8+32+len(federationElectionDomain))
	alpha = binary.BigEndian.AppendUint64(alpha, epoch)
	alpha = append(alpha, hash.Sum(nil)...)
	alpha = append(alpha, federationElectionDomain...)

	pub := priv.PublicKey()
	candidates := make([]hbft.CandidateProof, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		proof, err := priv.Prove(alpha)
		if err != nil {
			panic(err)
		}
		candidates = append(candidates, hbft.CandidateProof{
			NodeID:    nodeID,
			EpochID:   epoch,
			VRFPubKey: pub[:],
			Proof:     proof[:],
		})
	}
	return candidates
}

func TestCoordinatorCommitteeElectionWiring(t *testing.T) {
	signer := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{0x31}, 32))
	vrfPriv := vrf.NewKeyFromSeed(bytes.Repeat([]byte{0x42}, 32))
	epoch := uint64(9)
	var randomness [32]byte
	sum := sha256.Sum256([]byte("federation-test-beacon"))
	copy(randomness[:], sum[:])

	beacon := federationTestBeacon(epoch, randomness, signer, "test-beacon")
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{"test-beacon": signer.Public().(ed25519.PublicKey)},
		map[uint64]hbft.EpochBeacon{epoch: beacon},
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}
	candidates := federationTestCandidates(epoch, beacon, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"})

	coordinator, err := NewCoordinatorWithCommitteeElection(TierConfig{
		TierID:               "test-tier",
		Level:                TierRegional,
		MinQuorumSize:        1,
		AggregationTimeoutMs: 1000,
		MaxBufferedGradients: 100,
	}, "", "", election)
	if err != nil {
		t.Fatalf("new coordinator with election: %v", err)
	}
	got, err := coordinator.ElectCommittee(context.Background(), epoch, candidates, 5)
	if err != nil {
		t.Fatalf("coordinator elect: %v", err)
	}
	want, err := hbft.ElectCommittee(epoch, beacon, candidates, 5, hbft.ElectionConfig{
		DomainTag:      []byte(federationElectionDomain),
		BeaconProvider: provider,
	})
	if err != nil {
		t.Fatalf("direct hbft elect: %v", err)
	}
	if got.CommitteeRootHash != want.CommitteeRootHash || !reflect.DeepEqual(got.SelectedNodeIDs, want.SelectedNodeIDs) {
		t.Fatalf("federation coordinator result differs: %+v vs %+v", got, want)
	}
}
