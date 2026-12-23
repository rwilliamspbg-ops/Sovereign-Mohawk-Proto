// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Row 54 adversary demonstrations for the committee election path: adaptive
// corruption (A1) and beacon grinding / Byzantine beacon authority (A2+A3).
//
// These are EMPIRICAL demonstrations on fixed fixtures. They call the real
// ElectCommittee / CommitteeCoordinator with real RFC 9381 VRF proofs and real
// Ed25519-signed beacons; they are not proofs, not a formal adversary model,
// and not deployment measurements. They pin the trust-boundary behavior that
// docs/COMMITTEE_SECURITY_ASSUMPTIONS.md §3.2-§3.4 and §4 record as unformalized.
//
// A1 (adaptive corruption): the adversary holds a fixed pool of VRF keys and
// waits for an epoch whose elected committee is inside its pool, then corrupts
// exactly that committee. It does not control the beacon or the candidate list,
// and it does not forge any proof. The static i.i.d./hypergeometric models bound
// a per-epoch, unconditional probability; they do not bound an adversary that
// conditions on the elected committee and skips unfavorable epochs.
//
// A2+A3 (grinding / Byzantine orchestrator): the adversary controls the beacon
// provider (the trusted signer key behind StaticBeaconProvider) and grinds
// candidate randomness values, re-proving all candidates per trial, until it
// obtains an exact target committee. VRF uniqueness/verifiability/domain
// separation do not prevent this: they make each trial verifiable, not
// unpredictable. The mitigation would be protocol-level (commit-reveal, a
// unbiasable public beacon, an epoch lock before the beacon is known), none of
// which is in the election path.
//
// See scratch/todo-adversary/DEMOTION_row54.md for the written demotion and the
// proposed matrix row 54 fields.

package hbft

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"math"
	"sort"
	"testing"

	"github.com/tmc/vrf"
)

const (
	advRow54Domain   = "test/committee-adversary-row54/v1"
	advRow54SignerID = "adv-row54-beacon-signing-key"
)

func advRow54Ed25519(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytesRepeat32(seed))
}

func advRow54VRF(seed byte) vrf.PrivateKey {
	return vrf.NewKeyFromSeed(bytesRepeat32(seed))
}

func bytesRepeat32(seed byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = seed
	}
	return out
}

// advRow54Beacon builds a canonically signed epoch beacon using the production
// message layout (beaconMessage). The provider verifies that layout, so a
// mismatch fails the test rather than silently passing.
func advRow54Beacon(t *testing.T, epoch uint64, randomness [32]byte, signer ed25519.PrivateKey, signerID string) EpochBeacon {
	t.Helper()
	b := EpochBeacon{EpochID: epoch, Randomness: randomness, SignerID: signerID}
	b.Signature = ed25519.Sign(signer, beaconMessage(b))
	return b
}

// advRow54Candidates builds one valid VRF proof per node with per-node keys.
func advRow54Candidates(t *testing.T, epoch uint64, beacon EpochBeacon, keys map[string]vrf.PrivateKey, nodeIDs []string) []CandidateProof {
	t.Helper()
	alpha := electionAlpha(epoch, beaconHashBytes(beacon), []byte(advRow54Domain))
	cands := make([]CandidateProof, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		key, ok := keys[id]
		if !ok {
			t.Fatalf("advRow54Candidates: no VRF key for %q", id)
		}
		proof, err := key.Prove(alpha)
		if err != nil {
			t.Fatalf("prove VRF for %q: %v", id, err)
		}
		pub := key.PublicKey()
		cands = append(cands, CandidateProof{
			NodeID:    id,
			EpochID:   epoch,
			VRFPubKey: pub[:],
			Proof:     proof[:],
		})
	}
	return cands
}

func advRow54Provider(t *testing.T, signer ed25519.PrivateKey, signerID string, beacons map[uint64]EpochBeacon) *StaticBeaconProvider {
	t.Helper()
	return NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{signerID: signer.Public().(ed25519.PublicKey)},
		beacons,
	)
}

func advRow54Choose(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	result := 1
	for i := 1; i <= k; i++ {
		result = result * (n - k + i) / i
	}
	return result
}

func advRow54Subset(haystack, needle []string) bool {
	set := make(map[string]struct{}, len(haystack))
	for _, s := range haystack {
		set[s] = struct{}{}
	}
	for _, s := range needle {
		if _, ok := set[s]; !ok {
			return false
		}
	}
	return true
}

func advRow54Equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	aa := append([]string(nil), a...)
	bb := append([]string(nil), b...)
	sort.Strings(aa)
	sort.Strings(bb)
	for i := range aa {
		if aa[i] != bb[i] {
			return false
		}
	}
	return true
}

// TestRow54AdaptiveCommitteeTargetedCorruption demonstrates A1 with no beacon
// or candidate-list control: a fixed 3-key pool out of 20 candidates, target 5.
// The adversary waits for an epoch whose elected committee contains all 3 pool
// keys (a 3/5 Byzantine majority) and then corrupts exactly those 3. The
// fixed-pool per-epoch probability is C(17,2)/C(20,5) = 1/114; the i.i.d.
// Bernoulli(p=3/20) approximation is computed and logged for comparison. The
// measured wait is the number of epochs the adversary must observe before the
// elected committee is one it can corrupt; the realized Byzantine fraction in
// that epoch is 3/5, not the per-epoch tail probability.
func TestRow54AdaptiveCommitteeTargetedCorruption(t *testing.T) {
	const (
		numCandidates = 20
		targetSize    = 5
		poolSize      = 3
		maxEpochs     = 5000
	)

	nodeIDs := make([]string, numCandidates)
	keys := make(map[string]vrf.PrivateKey, numCandidates)
	for i := 0; i < numCandidates; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
		keys[nodeIDs[i]] = advRow54VRF(byte(i%250) + 1)
	}
	pool := nodeIDs[:poolSize]

	signer := advRow54Ed25519(0x51)
	beacons := make(map[uint64]EpochBeacon, maxEpochs)
	for epoch := uint64(1); epoch <= maxEpochs; epoch++ {
		var randomness [32]byte
		sum := sha256.Sum256([]byte(fmt.Sprintf("row54-adaptive/epoch/%d", epoch)))
		copy(randomness[:], sum[:])
		beacons[epoch] = advRow54Beacon(t, epoch, randomness, signer, advRow54SignerID)
	}
	cfg := ElectionConfig{
		DomainTag:      []byte(advRow54Domain),
		BeaconProvider: advRow54Provider(t, signer, advRow54SignerID, beacons),
	}

	electedEpoch := uint64(0)
	var selected []string
	for epoch := uint64(1); epoch <= maxEpochs; epoch++ {
		cands := advRow54Candidates(t, epoch, beacons[epoch], keys, nodeIDs)
		result, err := ElectCommittee(epoch, beacons[epoch], cands, targetSize, cfg)
		if err != nil {
			t.Fatalf("epoch %d: election failed: %v", epoch, err)
		}
		if result.VerifiedCount != numCandidates {
			t.Fatalf("epoch %d: verified %d candidates, want %d (the adversary forged nothing)",
				epoch, result.VerifiedCount, numCandidates)
		}
		if advRow54Subset(result.SelectedNodeIDs, pool) {
			electedEpoch = epoch
			selected = result.SelectedNodeIDs
			break
		}
	}
	if electedEpoch == 0 {
		t.Fatalf("no epoch in %d epochs elected the full %d-key pool", maxEpochs, poolSize)
	}
	if len(selected) != targetSize {
		t.Fatalf("selected %d nodes, want %d", len(selected), targetSize)
	}
	poolInCommittee := 0
	for _, id := range selected {
		if advRow54Subset(pool, []string{id}) {
			poolInCommittee++
		}
	}
	if poolInCommittee != poolSize {
		t.Fatalf("elected committee contains %d pool nodes, want %d: %v", poolInCommittee, poolSize, selected)
	}

	hypergeom := float64(advRow54Choose(numCandidates-poolSize, targetSize-poolSize)) /
		float64(advRow54Choose(numCandidates, targetSize))
	p := float64(poolSize) / float64(numCandidates)
	var iid float64
	for k := poolSize; k <= targetSize; k++ {
		iid += float64(advRow54Choose(targetSize, k)) *
			math.Pow(p, float64(k)) * math.Pow(1-p, float64(targetSize-k))
	}
	t.Logf("A1 adaptive committee-targeted corruption (fixed pool, no beacon/list control)")
	t.Logf("  waited %d epochs; elected committee = %v", electedEpoch, selected)
	t.Logf("  fixed-pool per-epoch P(all %d pool nodes in the elected %d) = C(%d,%d)/C(%d,%d) = %.6g (1/%d)",
		poolSize, targetSize, numCandidates-poolSize, targetSize-poolSize, numCandidates, targetSize,
		hypergeom, int(math.Round(1/hypergeom)))
	t.Logf("  i.i.d. Bernoulli(p=%.2f) per-epoch P(>=%d of %d Byzantine) = %.6g",
		p, poolSize, targetSize, iid)
	t.Logf("  realized Byzantine fraction in the epoch the adversary participates in: %d/%d (100%%)",
		poolSize, targetSize)
	t.Logf("  the static per-epoch tail does not bound this wait/conditional outcome; the adversary only needs its 3 keys and public visibility of the committee")
}

// TestRow54BeaconGrindingForcesTargetCommittee demonstrates A2+A3: the adversary
// controls the trusted beacon signer (a single-key StaticBeaconProvider, exactly
// the operator-configured trust anchor recorded in
// docs/COMMITTEE_SECURITY_ASSUMPTIONS.md §4.2) and grinds candidate randomness.
// Each trial signs a new beacon, re-proves all 10 candidates, and runs the real
// election; it stops when the selected 3 are exactly its 3 nodes. Per-trial
// success under a uniform beacon is 1/C(10,3) = 1/120. The test then replays
// the winning beacon through the full CommitteeCoordinator path (GetBeacon and
// Elect) to show the runtime entry point yields the same committee.
func TestRow54BeaconGrindingForcesTargetCommittee(t *testing.T) {
	const (
		numCandidates = 10
		targetSize    = 3
		maxTrials     = 5000
	)

	nodeIDs := make([]string, numCandidates)
	keys := make(map[string]vrf.PrivateKey, numCandidates)
	for i := 0; i < numCandidates; i++ {
		nodeIDs[i] = fmt.Sprintf("node-%02d", i)
		keys[nodeIDs[i]] = advRow54VRF(byte(i%250) + 1)
	}
	advNodes := []string{nodeIDs[0], nodeIDs[1], nodeIDs[2]}

	signer := advRow54Ed25519(0x51)
	cfg := ElectionConfig{DomainTag: []byte(advRow54Domain)}

	trials := 0
	found := false
	var foundBeacon EpochBeacon
	var foundResult ElectionResult
	var foundCands []CandidateProof
	firstSelection := []string(nil)
	for trial := 0; trial < maxTrials; trial++ {
		var randomness [32]byte
		sum := sha256.Sum256([]byte(fmt.Sprintf("row54-grind/trial/%d", trial)))
		copy(randomness[:], sum[:])
		beacon := advRow54Beacon(t, 1, randomness, signer, advRow54SignerID)
		cands := advRow54Candidates(t, 1, beacon, keys, nodeIDs)
		provider := advRow54Provider(t, signer, advRow54SignerID, map[uint64]EpochBeacon{1: beacon})
		cfg.BeaconProvider = provider
		result, err := ElectCommittee(1, beacon, cands, targetSize, cfg)
		if err != nil {
			t.Fatalf("trial %d: election failed: %v", trial, err)
		}
		if result.VerifiedCount != numCandidates {
			t.Fatalf("trial %d: verified %d candidates, want %d", trial, result.VerifiedCount, numCandidates)
		}
		if trials == 0 {
			firstSelection = append([]string(nil), result.SelectedNodeIDs...)
		}
		trials++
		if advRow54Equal(result.SelectedNodeIDs, advNodes) {
			found = true
			foundBeacon = beacon
			foundResult = result
			foundCands = cands
			break
		}
	}
	if !found {
		t.Fatalf("grinding did not reach the target committee in %d trials", maxTrials)
	}
	if !advRow54Equal(foundResult.SelectedNodeIDs, advNodes) {
		t.Fatalf("found committee %v, want %v", foundResult.SelectedNodeIDs, advNodes)
	}

	// Replay the winning beacon through the full runtime entry point.
	finalProvider := advRow54Provider(t, signer, advRow54SignerID, map[uint64]EpochBeacon{1: foundBeacon})
	coordinator, err := NewCommitteeCoordinator(finalProvider, nil, []byte(advRow54Domain))
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}
	got, err := coordinator.Elect(context.Background(), 1, foundCands, targetSize)
	if err != nil {
		t.Fatalf("coordinator.Elect with the ground beacon: %v", err)
	}
	if !advRow54Equal(got.SelectedNodeIDs, advNodes) {
		t.Fatalf("coordinator selected %v, want the ground %v", got.SelectedNodeIDs, advNodes)
	}
	if got.CommitteeRootHash != foundResult.CommitteeRootHash {
		t.Fatalf("coordinator root %s != direct root %s", got.CommitteeRootHash, foundResult.CommitteeRootHash)
	}

	t.Logf("A2+A3 beacon grinding (trusted signer control, no proof forgery)")
	t.Logf("  trials to force exactly %v: %d (per-trial uniform-beacon probability 1/C(%d,%d) = 1/%d, expected trials %d)",
		advNodes, trials, numCandidates, targetSize, advRow54Choose(numCandidates, targetSize), advRow54Choose(numCandidates, targetSize))
	t.Logf("  initial trial selected %v; ground beacon selects %v and the coordinator reproduces the same root",
		firstSelection, foundResult.SelectedNodeIDs)
	t.Logf("  all %d candidates verified on the winning trial; the beacon is accepted by the trusted-signer check",
		numCandidates)
	t.Logf("  this requires the beacon signer/provider key (A3); VRF verification, domain separation and the tie-break are all satisfied")
}
