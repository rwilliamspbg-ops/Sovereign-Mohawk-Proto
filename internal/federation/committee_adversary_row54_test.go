// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Row 54 adversary demonstration for the committee-bounded federation
// aggregation path: adaptive corruption of the election (A1) yields an elected
// committee with more Byzantine members than the configured Multi-Krum tolerance
// (f), and the real handler then publishes the corrupt mean.
//
// EMPIRICAL, fixed fixtures, real repository code: the election is the real
// hbft.ElectCommittee behind a federation.CommitteeElection, the gradients are
// real Ed25519-signed v2 gradients checked by NodeKeyRegistry.ResolveRound, and
// the aggregate is the real RPCHandler.aggregateCommittee (Multi-Krum with the
// configured f). This is not a proof and not a deployment measurement.
//
// Setup: 20 candidates, target 5, the adversary holds 3 VRF/Ed25519 identities
// (a 3-key budget) and does not control the beacon or the candidate list. It
// waits for an epoch whose elected 5 contains all 3 of its keys (a 3/5
// Byzantine majority, > f=1) and submits one coherent vector v from each; the
// honest elected nodes submit 0. The same 20-candidate pool, the same f=1 and
// the same v are used in a control epoch with exactly 1 corrupt node elected.
// Unelected nodes submit a poison value 1000 to prove the handler filters to
// the elected set.
//
// Expected result (asserted): the attack round publishes v (Multi-Krum selects
// the two corrupt vectors nearest the center, which is pulled toward v by the
// 3/5 majority), while the control round publishes the honest zero mean because
// its single corrupt vector is excluded by the f=1 guard. The lever is the
// election outcome, not the aggregation crypto: the runtime checks n and the
// configured f, never the realized Byzantine count.
//
// See scratch/todo-adversary/DEMOTION_row54.md.

package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"testing"

	"github.com/tmc/vrf"

	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

// advRow54FederationCandidates builds one valid VRF proof per node with
// per-node keys. The alpha composition mirrors federationTestCandidates (the
// existing test helper): epochBE || SHA-256(epochBE || randomness || 0x00 ||
// signerID) || federationElectionDomain. The real election verifies every
// proof, so a mismatch fails the test.
func advRow54FederationCandidates(t *testing.T, epoch uint64, beacon hbft.EpochBeacon, keys map[string]vrf.PrivateKey, nodeIDs []string) []hbft.CandidateProof {
	t.Helper()
	hash := sha256.New()
	var epochBuf [8]byte
	binary.BigEndian.PutUint64(epochBuf[:], epoch)
	hash.Write(epochBuf[:])
	hash.Write(beacon.Randomness[:])
	hash.Write([]byte{0})
	hash.Write([]byte(beacon.SignerID))
	alpha := binary.BigEndian.AppendUint64(nil, epoch)
	alpha = append(alpha, hash.Sum(nil)...)
	alpha = append(alpha, federationElectionDomain...)

	cands := make([]hbft.CandidateProof, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		key, ok := keys[id]
		if !ok {
			t.Fatalf("advRow54FederationCandidates: no VRF key for %q", id)
		}
		proof, err := key.Prove(alpha)
		if err != nil {
			t.Fatalf("prove VRF for %q: %v", id, err)
		}
		pub := key.PublicKey()
		cands = append(cands, hbft.CandidateProof{
			NodeID:    id,
			EpochID:   epoch,
			VRFPubKey: pub[:],
			Proof:     proof[:],
		})
	}
	return cands
}

func advRow54Bytes32(seed byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = seed
	}
	return out
}

func advRow54HandlerConfig(target int) TierConfig {
	return TierConfig{
		TierID:                 "row54-tier",
		Level:                  TierRegional,
		MinQuorumSize:          target,
		AggregationTimeoutMs:   1000,
		MaxBufferedGradients:   100,
		ByzantineToleranceFrac: 0.33, // n=5 -> configured f=1 and 5 > 2*1+2
	}
}

func advRow54FederationChoose(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	result := 1
	for i := 1; i <= k; i++ {
		result = result * (n - k + i) / i
	}
	return result
}

// TestRow54AdaptiveMajorityCommitteePublishesMaliciousAggregate demonstrates
// the aggregation consequence of A1. The adversary holds 3 identities out of 20
// candidates and waits for an epoch whose elected 5 contains all 3 (a 3/5
// Byzantine majority, above the configured f=1). It submits a coherent vector
// v from those 3 and 0 from the 2 honest elected nodes; 15 unelected nodes
// submit a poison value 1000 to prove the handler filters to the elected set.
// The control epoch has exactly 1 corrupt node elected: the same v from it and
// 0 from the 4 honest elected nodes, so the f=1 guard excludes it and the round
// publishes the honest zero mean.
func TestRow54AdaptiveMajorityCommitteePublishesMaliciousAggregate(t *testing.T) {
	const (
		numCandidates = 20
		targetSize    = 5
		poolSize      = 3
		maxEpochs     = 2000
		dim           = 3
	)

	nodeIDs := make([]string, numCandidates)
	for i := 0; i < numCandidates; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
	}
	pool := nodeIDs[:poolSize]
	poolSet := make(map[string]struct{}, poolSize)
	for _, id := range pool {
		poolSet[id] = struct{}{}
	}

	signer := ed25519.NewKeyFromSeed(advRow54Bytes32(0x31))
	signerID := "row54-test-beacon"
	beacons := make(map[uint64]hbft.EpochBeacon, maxEpochs)
	for epoch := uint64(1); epoch <= maxEpochs; epoch++ {
		var randomness [32]byte
		sum := sha256.Sum256([]byte(fmt.Sprintf("row54-fed/epoch/%d", epoch)))
		copy(randomness[:], sum[:])
		beacons[epoch] = federationTestBeacon(epoch, randomness, signer, signerID)
	}
	provider := hbft.NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)},
		beacons,
	)
	election, err := NewCommitteeElection(provider, nil, []byte(federationElectionDomain))
	if err != nil {
		t.Fatalf("new committee election: %v", err)
	}

	vrfKeys := make(map[string]vrf.PrivateKey, numCandidates)
	for i, id := range nodeIDs {
		vrfKeys[id] = vrf.NewKeyFromSeed(advRow54Bytes32(byte(i%250) + 1))
	}
	candidatesFor := func(epoch uint64) []hbft.CandidateProof {
		return advRow54FederationCandidates(t, epoch, beacons[epoch], vrfKeys, nodeIDs)
	}

	findEpochWithCorruptCount := func(want int) uint64 {
		for epoch := uint64(1); epoch <= maxEpochs; epoch++ {
			result, err := election.Elect(context.Background(), epoch, candidatesFor(epoch), targetSize)
			if err != nil {
				t.Fatalf("epoch %d: election failed: %v", epoch, err)
			}
			corrupt := 0
			for _, id := range result.SelectedNodeIDs {
				if _, ok := poolSet[id]; ok {
					corrupt++
				}
			}
			if corrupt == want {
				return epoch
			}
		}
		t.Fatalf("no epoch in %d epochs elected exactly %d corrupt nodes", maxEpochs, want)
		return 0
	}

	attackEpoch := findEpochWithCorruptCount(poolSize)
	controlEpoch := findEpochWithCorruptCount(1)

	ids, registry := newTestIdentities(t, nodeIDs...)
	poison := make([]float64, dim)
	for i := range poison {
		poison[i] = 1000
	}
	malicious := []float64{3.5, -2.0, 7.25}
	zero := make([]float64, dim)

	runRound := func(epoch uint64, corruptIDs map[string][]float64) (*GradientMessage, CommitteeEvidence) {
		t.Helper()
		handler, err := NewRPCHandlerWithCommittee(
			advRow54HandlerConfig(targetSize),
			"",
			election,
			registry,
			func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
				if gotEpoch != epoch {
					return nil, fmt.Errorf("candidate source got epoch %d, want %d", gotEpoch, epoch)
				}
				return candidatesFor(epoch), nil
			},
			targetSize,
			func() uint64 { return epoch },
		)
		if err != nil {
			t.Fatalf("new committee handler for epoch %d: %v", epoch, err)
		}
		var aggregated *GradientMessage
		handler.SetAggregationCallback(func(g *GradientMessage) { aggregated = g })

		// The handler's own election determines the elected set; assign values
		// from that same result so the test does not depend on a second call.
		result, err := election.Elect(context.Background(), epoch, candidatesFor(epoch), targetSize)
		if err != nil {
			t.Fatalf("epoch %d: pre-election failed: %v", epoch, err)
		}
		selected := make(map[string]struct{}, len(result.SelectedNodeIDs))
		for _, id := range result.SelectedNodeIDs {
			selected[id] = struct{}{}
		}
		for _, id := range nodeIDs {
			data := poison
			if d, ok := corruptIDs[id]; ok {
				data = d
			} else if _, ok := selected[id]; ok {
				data = zero
			}
			handler.childBuffers["round-1"] = append(handler.childBuffers["round-1"],
				signTestGradient(t, ids, id, 1, data))
		}
		handler.flushPendingAggregations(context.Background())
		if aggregated == nil {
			t.Fatalf("epoch %d: round was skipped (want an aggregate)", epoch)
		}
		return aggregated, handler.LastCommitteeEvidence()
	}

	attackAgg, attackEv := runRound(attackEpoch, map[string][]float64{
		pool[0]: malicious,
		pool[1]: malicious,
		pool[2]: malicious,
	})
	controlAgg, controlEv := runRound(controlEpoch, map[string][]float64{
		pool[0]: malicious,
	})

	// The attack round: 3 corrupt > f=1, so the guard's hypothesis is violated,
	// yet the handler publishes the malicious vector.
	for i, want := range malicious {
		if math.Abs(attackAgg.GradientData[i]-want) > 1e-12 {
			t.Errorf("attack aggregate component %d = %v, want %v (the 3/5 corrupt majority must dominate)", i, attackAgg.GradientData[i], want)
		}
	}
	if attackEv.Skipped {
		t.Errorf("attack round skipped: %s", attackEv.SkipReason)
	}
	if attackEv.Quorum != targetSize || len(attackEv.Participating) != targetSize {
		t.Errorf("attack quorum/participating = %d/%d, want %d/%d", attackEv.Quorum, len(attackEv.Participating), targetSize, targetSize)
	}
	if attackEv.Method != "multi-krum" || attackEv.LocalF != 1 {
		t.Errorf("attack method/local_f = %q/%d, want multi-krum/1", attackEv.Method, attackEv.LocalF)
	}

	// The control round: 1 corrupt <= f=1, the single corrupt vector is
	// excluded, and the honest zero mean is published.
	for i, got := range controlAgg.GradientData {
		if math.Abs(got) > 1e-12 {
			t.Errorf("control aggregate component %d = %v, want 0 (the single corrupt vector must be excluded)", i, got)
		}
	}
	if controlEv.Skipped {
		t.Errorf("control round skipped: %s", controlEv.SkipReason)
	}
	if controlEv.Quorum != targetSize || len(controlEv.Participating) != targetSize {
		t.Errorf("control quorum/participating = %d/%d, want %d/%d", controlEv.Quorum, len(controlEv.Participating), targetSize, targetSize)
	}
	if controlEv.Method != "multi-krum" || controlEv.LocalF != 1 {
		t.Errorf("control method/local_f = %q/%d, want multi-krum/1", controlEv.Method, controlEv.LocalF)
	}

	attackProb := float64(advRow54FederationChoose(numCandidates-poolSize, targetSize-poolSize)) /
		float64(advRow54FederationChoose(numCandidates, targetSize))
	controlProb := float64(advRow54FederationChoose(poolSize, 1)*advRow54FederationChoose(numCandidates-poolSize, targetSize-1)) /
		float64(advRow54FederationChoose(numCandidates, targetSize))
	t.Logf("A1 -> aggregation: 20 candidates, target 5, 3-key adversary budget, configured f=1")
	t.Logf("  attack epoch %d: elected %v (3 corrupt = 3/5, above f=1) -> published %v, quorum %d/%d, method %s local_f=%d",
		attackEpoch, attackEv.Selected, attackAgg.GradientData, attackEv.Quorum, len(attackEv.Participating), attackEv.Method, attackEv.LocalF)
	t.Logf("  control epoch %d: elected %v (1 corrupt <= f=1) -> published %v, quorum %d/%d, method %s local_f=%d",
		controlEpoch, controlEv.Selected, controlAgg.GradientData, controlEv.Quorum, len(controlEv.Participating), controlEv.Method, controlEv.LocalF)
	t.Logf("  per-epoch fixed-pool probabilities: all 3 corrupt elected = C(17,2)/C(20,5) = %.6g (1/%d); exactly 1 = %.6g",
		attackProb, int(math.Round(1/attackProb)), controlProb)
	t.Logf("  the same v, pool and f=1 publish v with 3 corrupt and 0 with 1 corrupt; the runtime never observes the realized count")
}
