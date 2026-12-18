// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Tests for the RFC 9381 VRF committee election and signed epoch beacons.

package hbft

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tmc/vrf"
)

const (
	testElectionDomain = "test/committee-election/v1"
	testSignerID       = "test-beacon-signing-key"
)

func ed25519TestKey(seed byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
}

func vrfTestKey(seed byte) vrf.PrivateKey {
	return vrf.NewKeyFromSeed(bytes.Repeat([]byte{seed}, 32))
}

func makeTestBeacon(t *testing.T, epoch uint64, randomness [32]byte, signer ed25519.PrivateKey, signerID string) EpochBeacon {
	t.Helper()
	beacon := EpochBeacon{
		EpochID:    epoch,
		Randomness: randomness,
		SignerID:   signerID,
	}
	beacon.Signature = ed25519.Sign(signer, beaconMessage(beacon))
	return beacon
}

func testRandomness(label string) [32]byte {
	var randomness [32]byte
	sum := sha256.Sum256([]byte(label))
	copy(randomness[:], sum[:])
	return randomness
}

func newTestBeaconProvider(t *testing.T, signer ed25519.PrivateKey, signerID string, epochs ...uint64) *StaticBeaconProvider {
	t.Helper()
	trusted := map[string]ed25519.PublicKey{
		signerID: signer.Public().(ed25519.PublicKey),
	}
	beacons := make(map[uint64]EpochBeacon, len(epochs))
	for _, epoch := range epochs {
		beacons[epoch] = makeTestBeacon(t, epoch, testRandomness(fmt.Sprintf("test-beacon-%d", epoch)), signer, signerID)
	}
	return NewStaticBeaconProvider(trusted, beacons)
}

func makeTestCandidates(t *testing.T, epoch uint64, beacon EpochBeacon, priv vrf.PrivateKey, nodeIDs []string) []CandidateProof {
	t.Helper()
	alpha := electionAlpha(epoch, beaconHashBytes(beacon), []byte(testElectionDomain))
	pub := priv.PublicKey()
	candidates := make([]CandidateProof, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		proof, err := priv.Prove(alpha)
		if err != nil {
			t.Fatalf("prove VRF for %s: %v", nodeID, err)
		}
		candidates = append(candidates, CandidateProof{
			NodeID:    nodeID,
			EpochID:   epoch,
			VRFPubKey: pub[:],
			Proof:     proof[:],
		})
	}
	return candidates
}

func testConfig(provider BeaconProvider) ElectionConfig {
	return ElectionConfig{
		DomainTag:      []byte(testElectionDomain),
		BeaconProvider: provider,
	}
}

func TestCommitteeElectionDeterminismAndDistribution(t *testing.T) {
	signer := ed25519TestKey(0x5a)
	vrfPriv := vrfTestKey(0xa5)
	epochs := make([]uint64, 0, 120)
	for epoch := uint64(1); epoch <= 120; epoch++ {
		epochs = append(epochs, epoch)
	}
	provider := newTestBeaconProvider(t, signer, testSignerID, epochs...)
	nodeIDs := make([]string, 0, 20)
	for i := 0; i < 20; i++ {
		nodeIDs = append(nodeIDs, fmt.Sprintf("node-%02d", i))
	}

	counts := make(map[string]int, len(nodeIDs))
	for _, epoch := range epochs {
		beacon, err := provider.GetBeacon(context.Background(), epoch)
		if err != nil {
			t.Fatalf("get beacon %d: %v", epoch, err)
		}
		candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
		cfg := testConfig(provider)
		first, err := ElectCommittee(epoch, beacon, candidates, 5, cfg)
		if err != nil {
			t.Fatalf("elect epoch %d: %v", epoch, err)
		}
		second, err := ElectCommittee(epoch, beacon, candidates, 5, cfg)
		if err != nil {
			t.Fatalf("re-elect epoch %d: %v", epoch, err)
		}
		if first.CommitteeRootHash != second.CommitteeRootHash {
			t.Fatalf("epoch %d: root hash is not deterministic: %s != %s", epoch, first.CommitteeRootHash, second.CommitteeRootHash)
		}
		if len(first.SelectedNodeIDs) != 5 || first.VerifiedCount != 20 {
			t.Fatalf("epoch %d: got %d selected / %d verified, want 5 / 20", epoch, len(first.SelectedNodeIDs), first.VerifiedCount)
		}
		if !reflect.DeepEqual(first.SelectedNodeIDs, sortedCopy(first.SelectedNodeIDs)) {
			t.Fatalf("epoch %d: selected IDs are not canonically sorted: %v", epoch, first.SelectedNodeIDs)
		}
		for _, nodeID := range first.SelectedNodeIDs {
			counts[nodeID]++
		}
	}

	if len(counts) != len(nodeIDs) {
		t.Fatalf("distribution did not cover all candidates: got %d of %d", len(counts), len(nodeIDs))
	}
	for nodeID, count := range counts {
		if count == 0 {
			t.Fatalf("node %s was never selected across 120 epochs", nodeID)
		}
	}
}

func sortedCopy(values []string) []string {
	out := append([]string(nil), values...)
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func TestCommitteeElectionOrderIndependent(t *testing.T) {
	signer := ed25519TestKey(0x5b)
	vrfPriv := vrfTestKey(0xa6)
	epoch := uint64(17)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}
	forward := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
	reverse := append([]CandidateProof(nil), forward...)
	for i, j := 0, len(reverse)-1; i < j; i, j = i+1, j-1 {
		reverse[i], reverse[j] = reverse[j], reverse[i]
	}

	cfg := testConfig(provider)
	first, err := ElectCommittee(epoch, beacon, forward, 4, cfg)
	if err != nil {
		t.Fatalf("forward election: %v", err)
	}
	second, err := ElectCommittee(epoch, beacon, reverse, 4, cfg)
	if err != nil {
		t.Fatalf("reverse election: %v", err)
	}
	if first.CommitteeRootHash != second.CommitteeRootHash || !reflect.DeepEqual(first.SelectedNodeIDs, second.SelectedNodeIDs) {
		t.Fatalf("candidate order affected selection: %v vs %v", first.SelectedNodeIDs, second.SelectedNodeIDs)
	}
}

func TestCommitteeElectionReplayAcrossEpoch(t *testing.T) {
	signer := ed25519TestKey(0x5c)
	vrfPriv := vrfTestKey(0xa7)
	epochOne := uint64(1)
	epochTwo := uint64(2)
	provider := newTestBeaconProvider(t, signer, testSignerID, epochOne, epochTwo)
	beaconOne, err := provider.GetBeacon(context.Background(), epochOne)
	if err != nil {
		t.Fatalf("get epoch 1 beacon: %v", err)
	}
	beaconTwo, err := provider.GetBeacon(context.Background(), epochTwo)
	if err != nil {
		t.Fatalf("get epoch 2 beacon: %v", err)
	}
	nodeIDs := []string{"node-1", "node-2", "node-3", "node-4", "node-5"}
	candidatesOne := makeTestCandidates(t, epochOne, beaconOne, vrfPriv, nodeIDs)

	// Same proof, but the candidate claims epoch 2: the VRF input no longer
	// matches, so verification must fail closed.
	replayed := append([]CandidateProof(nil), candidatesOne...)
	for i := range replayed {
		replayed[i].EpochID = epochTwo
	}
	if _, err := ElectCommittee(epochTwo, beaconTwo, replayed, 5, testConfig(provider)); err == nil {
		t.Fatal("expected replayed epoch-1 proof to be rejected in epoch 2")
	}

	// Candidate epoch claims 1 while the election is for epoch 2: reject before
	// score computation.
	staleEpoch := append([]CandidateProof(nil), candidatesOne...)
	if _, err := ElectCommittee(epochTwo, beaconTwo, staleEpoch, 5, testConfig(provider)); err == nil {
		t.Fatal("expected candidate/election epoch mismatch to be rejected")
	}
}

func TestCommitteeElectionFailClosedCorruption(t *testing.T) {
	signer := ed25519TestKey(0x5d)
	vrfPriv := vrfTestKey(0xa8)
	epoch := uint64(23)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	nodeIDs := []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"}
	candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)
	cfg := testConfig(provider)

	if _, err := ElectCommittee(epoch, beacon, candidates[:5], 6, cfg); err == nil {
		t.Fatal("expected under-quorum rejection")
	}

	duplicated := append(append([]CandidateProof(nil), candidates...), candidates[0])
	if _, err := ElectCommittee(epoch, beacon, duplicated, 5, cfg); err == nil {
		t.Fatal("expected duplicate NodeID rejection")
	}

	emptyID := append([]CandidateProof(nil), candidates...)
	emptyID[0].NodeID = ""
	if _, err := ElectCommittee(epoch, beacon, emptyID, 5, cfg); err == nil {
		t.Fatal("expected empty NodeID rejection")
	}

	badRandomness := beacon
	badRandomness.Randomness[0] ^= 0x01
	if _, err := ElectCommittee(epoch, badRandomness, candidates, 5, cfg); err == nil {
		t.Fatal("expected beacon randomness corruption to be rejected")
	}

	badSignature := beacon
	badSignature.Signature[0] ^= 0x01
	if _, err := ElectCommittee(epoch, badSignature, candidates, 5, cfg); err == nil {
		t.Fatal("expected beacon signature corruption to be rejected")
	}

	badProof := append([]CandidateProof(nil), candidates...)
	badProof[2].Proof[0] ^= 0x01
	if _, err := ElectCommittee(epoch, beacon, badProof, 5, cfg); err == nil {
		t.Fatal("expected VRF proof corruption to be rejected")
	}

	untrustedSigner := ed25519TestKey(0x5e)
	untrustedBeacon := makeTestBeacon(t, epoch, testRandomness("untrusted"), untrustedSigner, "untrusted")
	if _, err := ElectCommittee(epoch, untrustedBeacon, candidates, 5, cfg); err == nil {
		t.Fatal("expected untrusted beacon signer to be rejected")
	}
}

func TestCommitteeCoordinatorFetchesAndVerifiesBeacon(t *testing.T) {
	signer := ed25519TestKey(0x5f)
	vrfPriv := vrfTestKey(0xaa)
	epoch := uint64(31)
	provider := newTestBeaconProvider(t, signer, testSignerID, epoch)
	beacon, err := provider.GetBeacon(context.Background(), epoch)
	if err != nil {
		t.Fatalf("get beacon: %v", err)
	}
	candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"})

	coordinator, err := NewCommitteeCoordinator(provider, nil, []byte(testElectionDomain))
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}
	got, err := coordinator.Elect(context.Background(), epoch, candidates, 5)
	if err != nil {
		t.Fatalf("coordinator elect: %v", err)
	}
	want, err := ElectCommittee(epoch, beacon, candidates, 5, testConfig(provider))
	if err != nil {
		t.Fatalf("direct elect: %v", err)
	}
	if got.CommitteeRootHash != want.CommitteeRootHash || !reflect.DeepEqual(got.SelectedNodeIDs, want.SelectedNodeIDs) {
		t.Fatalf("coordinator result differs from direct election: %+v vs %+v", got, want)
	}
}

// vectorDocument is the on-disk canonical format. Hex/base64 fields keep the
// file stable and reviewable without Go array/base64 surprises.
type vectorDocument struct {
	Version    int               `json:"version"`
	Suite      string            `json:"suite"`
	DomainTag  string            `json:"domain_tag"`
	Beacons    []vectorBeacon    `json:"beacons"`
	Candidates []vectorCandidate `json:"candidates"`
	Expected   vectorExpected    `json:"expected"`
}

type vectorBeacon struct {
	EpochID         uint64 `json:"epoch_id"`
	Randomness      string `json:"randomness_hex"`
	SignerID        string `json:"signer_id"`
	SignerPublicKey string `json:"signer_public_key_b64"`
	Signature       string `json:"signature_b64"`
}

type vectorCandidate struct {
	NodeID    string `json:"node_id"`
	EpochID   uint64 `json:"epoch_id"`
	VRFPubKey string `json:"vrf_public_key_b64"`
	Proof     string `json:"proof_b64"`
}

type vectorExpected struct {
	EpochID           uint64   `json:"epoch_id"`
	TargetSize        int      `json:"target_size"`
	SelectedNodeIDs   []string `json:"selected_node_ids"`
	CommitteeRootHash string   `json:"committee_root_hash"`
	VerifiedCount     int      `json:"verified_count"`
	BeaconHash        string   `json:"beacon_hash"`
}

func decodeVectorBeacon(raw vectorBeacon) (EpochBeacon, ed25519.PublicKey, error) {
	randomness, err := hex.DecodeString(raw.Randomness)
	if err != nil {
		return EpochBeacon{}, nil, fmt.Errorf("decode randomness: %w", err)
	}
	signature, err := base64.StdEncoding.DecodeString(raw.Signature)
	if err != nil {
		return EpochBeacon{}, nil, fmt.Errorf("decode signature: %w", err)
	}
	signerPublicKey, err := base64.StdEncoding.DecodeString(raw.SignerPublicKey)
	if err != nil {
		return EpochBeacon{}, nil, fmt.Errorf("decode signer public key: %w", err)
	}
	if len(randomness) != 32 {
		return EpochBeacon{}, nil, fmt.Errorf("randomness length = %d, want 32", len(randomness))
	}
	if len(signerPublicKey) != ed25519.PublicKeySize {
		return EpochBeacon{}, nil, fmt.Errorf("signer public key length = %d, want %d", len(signerPublicKey), ed25519.PublicKeySize)
	}
	var out [32]byte
	copy(out[:], randomness)
	return EpochBeacon{
		EpochID:    raw.EpochID,
		Randomness: out,
		Signature:  signature,
		SignerID:   raw.SignerID,
	}, ed25519.PublicKey(signerPublicKey), nil
}

func decodeVectorCandidate(raw vectorCandidate) (CandidateProof, error) {
	pubKey, err := base64.StdEncoding.DecodeString(raw.VRFPubKey)
	if err != nil {
		return CandidateProof{}, fmt.Errorf("decode VRF public key: %w", err)
	}
	proof, err := base64.StdEncoding.DecodeString(raw.Proof)
	if err != nil {
		return CandidateProof{}, fmt.Errorf("decode proof: %w", err)
	}
	return CandidateProof{
		NodeID:    raw.NodeID,
		EpochID:   raw.EpochID,
		VRFPubKey: pubKey,
		Proof:     proof,
	}, nil
}

func TestCanonicalVectors(t *testing.T) {
	path := filepath.Join("..", "..", "results", "hbft", "committee_election_vectors.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read canonical vectors: %v", err)
	}
	var doc vectorDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode canonical vectors: %v", err)
	}
	if doc.Version != 1 || doc.Suite != "RFC9381-ECVRF-EDWARDS25519-SHA512-ELL2" {
		t.Fatalf("unexpected vector metadata: version=%d suite=%q", doc.Version, doc.Suite)
	}
	if len(doc.Beacons) != 1 || len(doc.Candidates) == 0 {
		t.Fatalf("unexpected vector fixture sizes: beacons=%d candidates=%d", len(doc.Beacons), len(doc.Candidates))
	}

	beacon, signerPublicKey, err := decodeVectorBeacon(doc.Beacons[0])
	if err != nil {
		t.Fatalf("decode vector beacon: %v", err)
	}
	candidates := make([]CandidateProof, 0, len(doc.Candidates))
	for _, raw := range doc.Candidates {
		candidate, err := decodeVectorCandidate(raw)
		if err != nil {
			t.Fatalf("decode vector candidate %s: %v", raw.NodeID, err)
		}
		candidates = append(candidates, candidate)
	}

	provider := NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{beacon.SignerID: signerPublicKey},
		map[uint64]EpochBeacon{beacon.EpochID: beacon},
	)
	got, err := ElectCommittee(doc.Expected.EpochID, beacon, candidates, doc.Expected.TargetSize, ElectionConfig{
		DomainTag:      []byte(doc.DomainTag),
		BeaconProvider: provider,
	})
	if err != nil {
		t.Fatalf("elect from canonical vectors: %v", err)
	}
	if got.CommitteeRootHash != doc.Expected.CommitteeRootHash {
		t.Fatalf("committee root mismatch: got %s, want %s", got.CommitteeRootHash, doc.Expected.CommitteeRootHash)
	}
	if !reflect.DeepEqual(got.SelectedNodeIDs, doc.Expected.SelectedNodeIDs) {
		t.Fatalf("selected IDs mismatch: got %v, want %v", got.SelectedNodeIDs, doc.Expected.SelectedNodeIDs)
	}
	if got.VerifiedCount != doc.Expected.VerifiedCount || got.EpochID != doc.Expected.EpochID || got.BeaconHash != doc.Expected.BeaconHash {
		t.Fatalf("result metadata mismatch: got %+v, want %+v", got, doc.Expected)
	}
}

func TestWriteCanonicalVectors(t *testing.T) {
	if os.Getenv("SMM_WRITE_COMMITTEE_VECTORS") == "" {
		t.Skip("set SMM_WRITE_COMMITTEE_VECTORS=1 to regenerate results/hbft/committee_election_vectors.json")
	}

	signer := ed25519TestKey(0x5c)
	vrfPriv := vrfTestKey(0xa7)
	epoch := uint64(7)
	beacon := makeTestBeacon(t, epoch, testRandomness("canonical-vector-beacon"), signer, testSignerID)
	nodeIDs := []string{"node-alpha", "node-bravo", "node-charlie", "node-delta", "node-echo", "node-foxtrot", "node-golf"}
	candidates := makeTestCandidates(t, epoch, beacon, vrfPriv, nodeIDs)

	provider := NewStaticBeaconProvider(
		map[string]ed25519.PublicKey{testSignerID: signer.Public().(ed25519.PublicKey)},
		map[uint64]EpochBeacon{epoch: beacon},
	)
	result, err := ElectCommittee(epoch, beacon, candidates, 5, ElectionConfig{
		DomainTag:      []byte(testElectionDomain),
		BeaconProvider: provider,
	})
	if err != nil {
		t.Fatalf("elect for vectors: %v", err)
	}

	doc := vectorDocument{
		Version:   1,
		Suite:     "RFC9381-ECVRF-EDWARDS25519-SHA512-ELL2",
		DomainTag: testElectionDomain,
		Beacons: []vectorBeacon{{
			EpochID:         beacon.EpochID,
			Randomness:      hex.EncodeToString(beacon.Randomness[:]),
			SignerID:        beacon.SignerID,
			SignerPublicKey: base64.StdEncoding.EncodeToString(signer.Public().(ed25519.PublicKey)),
			Signature:       base64.StdEncoding.EncodeToString(beacon.Signature),
		}},
		Candidates: make([]vectorCandidate, 0, len(candidates)),
		Expected: vectorExpected{
			EpochID:           result.EpochID,
			TargetSize:        5,
			SelectedNodeIDs:   result.SelectedNodeIDs,
			CommitteeRootHash: result.CommitteeRootHash,
			VerifiedCount:     result.VerifiedCount,
			BeaconHash:        result.BeaconHash,
		},
	}
	for _, candidate := range candidates {
		doc.Candidates = append(doc.Candidates, vectorCandidate{
			NodeID:    candidate.NodeID,
			EpochID:   candidate.EpochID,
			VRFPubKey: base64.StdEncoding.EncodeToString(candidate.VRFPubKey),
			Proof:     base64.StdEncoding.EncodeToString(candidate.Proof),
		})
	}

	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatalf("marshal vectors: %v", err)
	}
	data = append(data, '\n')
	path := filepath.Join("..", "..", "results", "hbft", "committee_election_vectors.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("create vector directory: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write vectors: %v", err)
	}
}
