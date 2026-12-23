// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Election edge cases not covered by the main corpus: zero beacon randomness,
// a beacon whose epoch differs from the election epoch (including through the
// coordinator path), targetSize edges through the full ElectCommittee path
// (0/negative/under-quorum/exact), and root/selection determinism under
// candidate permutations and repeats.

package hbft

import (
	"context"
	"crypto/ed25519"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// zeroRandomnessBeacon builds a correctly signed beacon whose randomness is
// all zero, i.e. the exact input verifySignedBeacon must reject as a sentinel
// rather than accepting as a valid (if degenerate) beacon.
func zeroRandomnessBeacon(t *testing.T, epoch uint64, signer ed25519.PrivateKey, signerID string) EpochBeacon {
	t.Helper()
	return makeTestBeacon(t, epoch, [32]byte{}, signer, signerID)
}

func TestElectionEdgeZeroBeaconRandomnessRejected(t *testing.T) {
	signer := ed25519TestKey(0x61)
	vrfPriv := vrfTestKey(0x62)
	epoch := uint64(41)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)

	// Replace the epoch's beacon with a validly signed but zero-randomness one.
	zero := zeroRandomnessBeacon(t, epoch, signer, testSignerID)
	provider.beacons[epoch] = zero

	candidates := makeTestCandidates(t, epoch, zero, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e"})
	cfg := testConfig(provider)

	if err := provider.VerifyBeacon(zero); err == nil || !strings.Contains(err.Error(), "beacon randomness is zero") {
		t.Fatalf("VerifyBeacon(zero randomness) = %v, want the zero-randomness rejection", err)
	}
	if _, err := ElectCommittee(epoch, zero, candidates, 3, cfg); err == nil {
		t.Fatal("ElectCommittee accepted a beacon with zero randomness")
	} else if !strings.Contains(err.Error(), "beacon randomness is zero") {
		t.Fatalf("ElectCommittee error = %v, want the zero-randomness rejection", err)
	}

	// The coordinator path must reject the same beacon (it fetches and
	// verifies before sorting).
	coordinator, err := NewCommitteeCoordinator(provider, nil, []byte(testElectionDomain))
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}
	if _, err := coordinator.Elect(context.Background(), epoch, candidates, 3); err == nil {
		t.Fatal("coordinator accepted a beacon with zero randomness")
	} else if !strings.Contains(err.Error(), "beacon randomness is zero") {
		t.Fatalf("coordinator error = %v, want the zero-randomness rejection", err)
	}

	// Control: a nonzero-randomness beacon for the same epoch elects normally.
	good := makeTestBeacon(t, epoch, testRandomness("control-nonzero"), signer, testSignerID)
	provider.beacons[epoch] = good
	goodCandidates := makeTestCandidates(t, epoch, good, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e"})
	if _, err := ElectCommittee(epoch, good, goodCandidates, 3, cfg); err != nil {
		t.Fatalf("control nonzero-randomness beacon rejected: %v", err)
	}
}

func TestElectionEdgeBeaconEpochMismatchRejected(t *testing.T) {
	signer := ed25519TestKey(0x63)
	vrfPriv := vrfTestKey(0x64)
	epochOne, epochTwo := uint64(1), uint64(2)
	provider := newTestBeaconProvider(t, signer, testSignerID, epochOne, epochTwo)
	beaconOne, err := provider.GetBeacon(context.Background(), epochOne)
	if err != nil {
		t.Fatalf("get epoch 1 beacon: %v", err)
	}
	beaconTwo, err := provider.GetBeacon(context.Background(), epochTwo)
	if err != nil {
		t.Fatalf("get epoch 2 beacon: %v", err)
	}
	candidatesOne := makeTestCandidates(t, epochOne, beaconOne, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e"})

	// A validly signed beacon for epoch 2 presented to an epoch-1 election
	// must be rejected on the beacon epoch, not silently used.
	if _, err := ElectCommittee(epochOne, beaconTwo, candidatesOne, 3, testConfig(provider)); err == nil {
		t.Fatal("ElectCommittee accepted a beacon with a mismatched epoch")
	} else if !strings.Contains(err.Error(), "beacon epoch 2 != election epoch 1") {
		t.Fatalf("error = %v, want the beacon/election epoch mismatch", err)
	}
	if _, err := ElectCommittee(epochTwo, beaconOne, candidatesOne, 3, testConfig(provider)); err == nil {
		t.Fatal("ElectCommittee accepted an epoch-1 beacon for an epoch-2 election")
	} else if !strings.Contains(err.Error(), "beacon epoch 1 != election epoch 2") {
		t.Fatalf("error = %v, want the beacon/election epoch mismatch", err)
	}

	// Coordinator path: serve the epoch-2 beacon under the epoch-1 key so
	// GetBeacon returns it, and verify the same rejection before any VRF work.
	badProvider := NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{testSignerID: signer.Public().(ed25519.PublicKey)},
		map[uint64]EpochBeacon{epochOne: beaconTwo},
	)
	coordinator, err := NewCommitteeCoordinator(badProvider, nil, []byte(testElectionDomain))
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}
	if _, err := coordinator.Elect(context.Background(), epochOne, candidatesOne, 3); err == nil {
		t.Fatal("coordinator accepted a beacon with a mismatched epoch")
	} else if !strings.Contains(err.Error(), "beacon epoch 2 != election epoch 1") {
		t.Fatalf("coordinator error = %v, want the beacon/election epoch mismatch", err)
	}

	// Control: the matching epoch-2 beacon with epoch-2 candidates works.
	candidatesTwo := makeTestCandidates(t, epochTwo, beaconTwo, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e"})
	if _, err := ElectCommittee(epochTwo, beaconTwo, candidatesTwo, 3, testConfig(provider)); err != nil {
		t.Fatalf("control matching-epoch election rejected: %v", err)
	}
}

func TestElectionEdgeTargetSizesThroughFullPath(t *testing.T) {
	signer := ed25519TestKey(0x65)
	vrfPriv := vrfTestKey(0x66)
	epoch := uint64(51)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
	candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
	cfg := testConfig(provider)

	t.Run("target zero and negative rejected before any VRF work", func(t *testing.T) {
		for _, target := range []int{0, -1, -100} {
			got, err := ElectCommittee(epoch, beacon, candidates, target, cfg)
			if err == nil {
				t.Fatalf("target %d accepted (selected %v, root %s); targetSize must be positive", target, got.SelectedNodeIDs, got.CommitteeRootHash)
			}
			if !strings.Contains(err.Error(), "targetSize must be positive") {
				t.Errorf("target %d error = %v, want the targetSize must be positive rejection", target, err)
			}
			if got.EpochID != 0 || got.CommitteeRootHash != "" || got.SelectedNodeIDs != nil {
				t.Errorf("target %d returned partial result %+v; want the zero ElectionResult", target, got)
			}
		}
	})

	t.Run("target equal to candidate count succeeds", func(t *testing.T) {
		got, err := ElectCommittee(epoch, beacon, candidates, len(nodeIDs), cfg)
		if err != nil {
			t.Fatalf("target == len(candidates) (%d) failed: %v", len(nodeIDs), err)
		}
		if !reflect.DeepEqual(got.SelectedNodeIDs, append([]string(nil), nodeIDs...)) {
			// The runtime sorts the selected IDs lexicographically; nodeIDs is
			// already sorted, so this must be identical.
			t.Errorf("selected = %v, want all %d candidates %v", got.SelectedNodeIDs, len(nodeIDs), nodeIDs)
		}
		if got.VerifiedCount != len(nodeIDs) {
			t.Errorf("VerifiedCount = %d, want %d", got.VerifiedCount, len(nodeIDs))
		}
		if len(got.SelectedNodeIDs) != len(nodeIDs) {
			t.Errorf("len(selected) = %d, want %d", len(got.SelectedNodeIDs), len(nodeIDs))
		}
	})

	t.Run("target one greater than candidates fails closed", func(t *testing.T) {
		got, err := ElectCommittee(epoch, beacon, candidates, len(nodeIDs)+1, cfg)
		if err == nil {
			t.Fatalf("target %d accepted with only %d verified candidates (selected %v); must fail closed",
				len(nodeIDs)+1, len(nodeIDs), got.SelectedNodeIDs)
		}
		if !strings.Contains(err.Error(), "valid candidates for target size") {
			t.Errorf("error = %v, want the under-quorum rejection", err)
		}
		if got.SelectedNodeIDs != nil || got.CommitteeRootHash != "" {
			t.Errorf("under-quorum returned partial result %+v; want the zero ElectionResult", got)
		}
	})

	t.Run("empty candidate list fails closed", func(t *testing.T) {
		if _, err := ElectCommittee(epoch, beacon, nil, 1, cfg); err == nil {
			t.Fatal("ElectCommittee accepted an empty candidate list for target 1")
		} else if !strings.Contains(err.Error(), "valid candidates for target size") {
			t.Errorf("error = %v, want the under-quorum rejection", err)
		}
	})
}

// TestElectionEdgeRootDeterminismAndOrderIndependence pins root determinism:
// repeated calls and every permutation of an identical candidate set produce
// the same selected set (lexicographically sorted) and the same committee
// root hash, while a different beacon produces a different root.
func TestElectionEdgeRootDeterminismAndOrderIndependence(t *testing.T) {
	signer := ed25519TestKey(0x67)
	vrfPriv := vrfTestKey(0x68)
	epoch := uint64(61)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	nodeIDs := []string{"node-m", "node-a", "node-z", "node-k", "node-b", "node-y", "node-c", "node-q"}
	base := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
	cfg := testConfig(provider)

	permutations := [][]string{
		nodeIDs,
		reverseStrings(nodeIDs),
		append(append([]string(nil), nodeIDs[4:]...), nodeIDs[:4]...),
		{"node-q", "node-y", "node-c", "node-k", "node-a", "node-m", "node-b", "node-z"},
	}
	firstRoot, firstSelected, firstBeaconHash := "", []string(nil), ""
	for permIdx, perm := range permutations {
		list := make([]CandidateProof, 0, len(perm))
		for _, id := range perm {
			for _, c := range base {
				if c.NodeID == id {
					list = append(list, c)
					break
				}
			}
		}
		got, err := ElectCommittee(epoch, beacon, list, 4, cfg)
		if err != nil {
			t.Fatalf("permutation %d (%v): %v", permIdx, perm, err)
		}
		if permIdx == 0 {
			firstRoot, firstSelected, firstBeaconHash = got.CommitteeRootHash, append([]string(nil), got.SelectedNodeIDs...), got.BeaconHash
			continue
		}
		if got.CommitteeRootHash != firstRoot {
			t.Errorf("permutation %d changed the committee root:\n got %s\nwant %s", permIdx, got.CommitteeRootHash, firstRoot)
		}
		if !reflect.DeepEqual(got.SelectedNodeIDs, firstSelected) {
			t.Errorf("permutation %d changed the selection: %v vs %v", permIdx, got.SelectedNodeIDs, firstSelected)
		}
	}

	// The runtime returns the selected IDs sorted lexicographically (the final
	// sort.Strings), independent of the order they were selected in.
	if !sort.StringsAreSorted(firstSelected) {
		t.Errorf("selected IDs %v are not lexicographically sorted", firstSelected)
	}
	if len(firstSelected) != 4 {
		t.Errorf("len(selected) = %d, want 4", len(firstSelected))
	}

	// Repeated calls with the same inputs are stable.
	for i := 0; i < 5; i++ {
		got, err := ElectCommittee(epoch, beacon, base, 4, cfg)
		if err != nil {
			t.Fatalf("repeat %d: %v", i, err)
		}
		if got.CommitteeRootHash != firstRoot || !reflect.DeepEqual(got.SelectedNodeIDs, firstSelected) {
			t.Fatalf("repeat %d was not deterministic: %s %v", i, got.CommitteeRootHash, got.SelectedNodeIDs)
		}
	}

	// A different beacon (different epoch randomness) must produce a different
	// root: the root is bound to the beacon, not a constant.
	beacon2 := makeTestBeacon(t, epoch, testRandomness("different-beacon"), signer, testSignerID)
	candidates2 := makeTestCandidates(t, epoch, beacon2, vrfPriv, nodeIDs)
	other, err := ElectCommittee(epoch, beacon2, candidates2, 4, cfg)
	if err != nil {
		t.Fatalf("different-beacon election: %v", err)
	}
	if other.CommitteeRootHash == firstRoot {
		t.Error("committee root did not change when the beacon randomness changed; the root must be beacon-bound")
	}
	if other.BeaconHash == firstBeaconHash {
		t.Errorf("beacon hash did not change when the beacon randomness changed: %s", other.BeaconHash)
	}
}

func reverseStrings(values []string) []string {
	out := append([]string(nil), values...)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// TestElectionEdgeDuplicateAndEmptyNodeIDRejected pins the full-path duplicate
// and empty-NodeID rejections with their error messages, including a duplicate
// that carries a valid proof for the same NodeID.
func TestElectionEdgeDuplicateAndEmptyNodeIDRejected(t *testing.T) {
	signer := ed25519TestKey(0x69)
	vrfPriv := vrfTestKey(0x6a)
	epoch := uint64(71)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e"}
	candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
	cfg := testConfig(provider)

	t.Run("duplicate NodeID rejected", func(t *testing.T) {
		duplicated := append(append([]CandidateProof(nil), candidates...), candidates[2])
		if _, err := ElectCommittee(epoch, beacon, duplicated, 3, cfg); err == nil {
			t.Fatal("ElectCommittee accepted a duplicate NodeID")
		} else if !strings.Contains(err.Error(), `duplicate NodeID "node-c"`) {
			t.Errorf("error = %v, want the duplicate NodeID rejection naming node-c", err)
		}
	})

	t.Run("empty NodeID rejected", func(t *testing.T) {
		empty := append([]CandidateProof(nil), candidates...)
		empty[1].NodeID = ""
		if _, err := ElectCommittee(epoch, beacon, empty, 3, cfg); err == nil {
			t.Fatal("ElectCommittee accepted an empty NodeID")
		} else if !strings.Contains(err.Error(), "candidate has empty NodeID") {
			t.Errorf("error = %v, want the empty-NodeID rejection", err)
		}
	})

	t.Run("wrong candidate epoch rejected", func(t *testing.T) {
		wrong := append([]CandidateProof(nil), candidates...)
		wrong[0].EpochID = epoch + 1
		if _, err := ElectCommittee(epoch, beacon, wrong, 3, cfg); err == nil {
			t.Fatal("ElectCommittee accepted a candidate with the wrong epoch")
		} else if !strings.Contains(err.Error(), "epoch") {
			t.Errorf("error = %v, want the candidate/election epoch rejection", err)
		}
	})
}

// TestElectionEdgeTieBreakUsesNodeIDBytes pins the lexicographic tie-break on
// equal 32-byte scores through the selection core: IDs that share a prefix must
// order by the shorter prefix first, and byte order (not length or numeric
// order) decides. Equal scores are constructible here only at the selection-core
// level; the full ElectCommittee path derives scores from SHA-256, where an
// artificial tie is not constructible.
func TestElectionEdgeTieBreakUsesNodeIDBytes(t *testing.T) {
	var score [32]byte // all five candidates share one score
	candidates := []scoredCandidate{
		{nodeID: "b", score: score},
		{nodeID: "a", score: score},
		{nodeID: "a0", score: score},
		{nodeID: "aa", score: score},
		{nodeID: "A", score: score},
	}
	got, err := selectCommitteeByScores(candidates, 3)
	if err != nil {
		t.Fatalf("selectCommitteeByScores: %v", err)
	}
	want := []string{"A", "a", "a0"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tie-broken selection = %v, want %v (byte-lexicographic node ID order, prefix before extension)", got, want)
	}
	// The full result is sorted lexicographically as well.
	if !sort.StringsAreSorted(got) {
		t.Errorf("selected IDs %v are not sorted", got)
	}
	// A target of 5 must return every ID in sorted order.
	all, err := selectCommitteeByScores(candidates, 5)
	if err != nil {
		t.Fatalf("target 5: %v", err)
	}
	wantAll := []string{"A", "a", "a0", "aa", "b"}
	if !reflect.DeepEqual(all, wantAll) {
		t.Errorf("target 5 = %v, want %v", all, wantAll)
	}
	// Reversing the input order must not change the result.
	reversed := append([]scoredCandidate(nil), candidates...)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	again, err := selectCommitteeByScores(reversed, 3)
	if err != nil {
		t.Fatalf("reversed input: %v", err)
	}
	if !reflect.DeepEqual(again, want) {
		t.Errorf("reversed input gave %v, want %v", again, want)
	}
}
