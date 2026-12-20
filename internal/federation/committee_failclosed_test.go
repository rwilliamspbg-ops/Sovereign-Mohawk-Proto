// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Negative and positive controls for committee-bounded aggregation:
// fail-closed election/identity/quorum handling, no silent fallback to an
// unelected or unauthenticated set, and structured skip evidence.

package federation

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"fmt"
	"math"
	"testing"
	"time"

	hbft "github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/hbft"
)

type testIdentity struct {
	id   string
	priv ed25519.PrivateKey
	pub  ed25519.PublicKey
}

// newTestIdentities builds one Ed25519 signing key per NodeID and a registry
// that pins them. The registry rejects shared keys by construction.
func newTestIdentities(t *testing.T, ids ...string) (map[string]*testIdentity, *NodeKeyRegistry) {
	t.Helper()
	identities := make(map[string]*testIdentity, len(ids))
	keys := make(map[string]ed25519.PublicKey, len(ids))
	for _, id := range ids {
		seed := sha256.Sum256([]byte("federation-test-key/" + id))
		priv := ed25519.NewKeyFromSeed(seed[:])
		pub, ok := priv.Public().(ed25519.PublicKey)
		if !ok {
			t.Fatalf("ed25519 public key for %q", id)
		}
		identities[id] = &testIdentity{id: id, priv: priv, pub: pub}
		keys[id] = pub
	}
	registry, err := NewNodeKeyRegistry(keys)
	if err != nil {
		t.Fatalf("new node key registry: %v", err)
	}
	return identities, registry
}

// signTestGradient builds a gradient signed by nodeID for the canonical
// (round, node, vector) message.
func signTestGradient(t *testing.T, identities map[string]*testIdentity, nodeID string, round uint64, data []float64) *GradientMessage {
	t.Helper()
	id, ok := identities[nodeID]
	if !ok {
		t.Fatalf("unknown test identity %q", nodeID)
	}
	g := &GradientMessage{
		GradientID:       fmt.Sprintf("grad-%s-%d", nodeID, round),
		SourceNodeID:     nodeID,
		AggregationRound: round,
		DimensionCount:   len(data),
		GradientData:     append([]float64(nil), data...),
		Timestamp:        time.Unix(1_700_000_000, int64(round)),
	}
	for _, v := range data {
		g.Norm += v * v
	}
	g.NodeSignature = ed25519.Sign(id.priv, gradientSigningMessage(g))
	return g
}

// unsignedTestGradient builds a well-formed gradient with no signature, as an
// old or non-cooperating producer would send.
func unsignedTestGradient(nodeID string, round uint64, data []float64) *GradientMessage {
	g := &GradientMessage{
		GradientID:       fmt.Sprintf("grad-%s-%d", nodeID, round),
		SourceNodeID:     nodeID,
		AggregationRound: round,
		DimensionCount:   len(data),
		GradientData:     append([]float64(nil), data...),
		Timestamp:        time.Unix(1_700_000_000, int64(round)),
	}
	for _, v := range data {
		g.Norm += v * v
	}
	return g
}

type committeeFixture struct {
	handler       *RPCHandler
	ids           map[string]*testIdentity
	election      *CommitteeElection
	candidates    []hbft.CandidateProof
	epoch         uint64
	lastAggregate *GradientMessage
}

// newCommitteeFixture wires a committee-bounded handler with a registry and a
// deterministic beacon/VRF setup for the given epoch and candidate set.
func newCommitteeFixture(t *testing.T, nodeIDs []string, targetSize int, cfg TierConfig, epoch uint64) *committeeFixture {
	t.Helper()
	if cfg.TierID == "" {
		cfg = federationTestRPCHandlerConfig()
	}
	election, _, _, candidates := newCommitteeParts(t, epoch, fmt.Sprintf("committee-failclosed-%d", epoch), nodeIDs)
	ids, registry := newTestIdentities(t, nodeIDs...)

	f := &committeeFixture{ids: ids, election: election, candidates: candidates, epoch: epoch}
	var err error
	f.handler, err = NewRPCHandlerWithCommittee(cfg, "", election, registry,
		func(_ context.Context, gotEpoch uint64) ([]hbft.CandidateProof, error) {
			if gotEpoch != epoch {
				return nil, fmt.Errorf("candidate source got epoch %d, want %d", gotEpoch, epoch)
			}
			return f.candidates, nil
		},
		targetSize,
		func() uint64 { return epoch },
	)
	if err != nil {
		t.Fatalf("new committee handler: %v", err)
	}
	f.handler.SetAggregationCallback(func(g *GradientMessage) { f.lastAggregate = g })
	return f
}

// bufferRound replaces the round-1 buffer with the given gradients.
func (f *committeeFixture) bufferRound(gradients ...*GradientMessage) {
	f.handler.childBuffers["round-1"] = append(f.handler.childBuffers["round-1"], gradients...)
}

// aggregate buffers round 1, flushes it, and returns the published aggregate
// (nil when the round was skipped).
func (f *committeeFixture) aggregate(gradients ...*GradientMessage) *GradientMessage {
	f.handler.childBuffers["round-1"] = append(f.handler.childBuffers["round-1"], gradients...)
	f.handler.flushPendingAggregations(context.Background())
	return f.lastAggregate
}

func TestNodeKeyRegistryRejectsSharedKey(t *testing.T) {
	priv := ed25519.NewKeyFromSeed(bytesRepeat(0x51, 32))
	pub := priv.Public().(ed25519.PublicKey)
	_, err := NewNodeKeyRegistry(map[string]ed25519.PublicKey{
		"node-a": pub,
		"node-b": pub,
	})
	if err == nil {
		t.Fatal("registry accepted a public key shared by two NodeIDs; that is a Sybil/equivocation vector")
	}
}

func TestNodeKeyRegistryRejectsMalformedEntries(t *testing.T) {
	if _, err := NewNodeKeyRegistry(map[string]ed25519.PublicKey{}); err == nil {
		t.Fatal("empty registry accepted")
	}
	if _, err := NewNodeKeyRegistry(map[string]ed25519.PublicKey{"": bytesRepeat(1, 32)}); err == nil {
		t.Fatal("registry accepted an empty NodeID")
	}
	if _, err := NewNodeKeyRegistry(map[string]ed25519.PublicKey{"node-a": bytesRepeat(2, 16)}); err == nil {
		t.Fatal("registry accepted a malformed public key")
	}
}

func TestResolveRoundAuthenticatesDeduplicatesAndOrders(t *testing.T) {
	ids, registry := newTestIdentities(t, "node-a", "node-b", "node-c")
	g1 := signTestGradient(t, ids, "node-b", 1, []float64{1})
	g2 := signTestGradient(t, ids, "node-a", 1, []float64{2})
	// Byte-identical retransmission of node-b must deduplicate, not double-count.
	res, err := registry.ResolveRound([]*GradientMessage{g2, g1, g1})
	if err != nil {
		t.Fatalf("resolve round: %v", err)
	}
	if len(res.Participating) != 2 {
		t.Fatalf("participating = %d, want 2 (duplicate not deduplicated)", len(res.Participating))
	}
	if res.DuplicateCount != 1 {
		t.Fatalf("duplicateCount = %d, want 1", res.DuplicateCount)
	}
	if got := res.Participating[0].SourceNodeID; got != "node-a" {
		t.Fatalf("first participating = %q, want deterministic NodeID order (node-a)", got)
	}
	if len(res.Excluded) != 0 {
		t.Fatalf("unexpected exclusions: %v", res.Excluded)
	}
}

func TestResolveRoundExcludesEquivocation(t *testing.T) {
	ids, registry := newTestIdentities(t, "node-a", "node-b")
	first := signTestGradient(t, ids, "node-a", 1, []float64{1})
	second := signTestGradient(t, ids, "node-a", 1, []float64{2})
	res, err := registry.ResolveRound([]*GradientMessage{first, second})
	if err != nil {
		t.Fatalf("resolve round: %v", err)
	}
	if len(res.Participating) != 0 {
		t.Fatalf("participating = %d, want 0 (equivocating node must be excluded entirely)", len(res.Participating))
	}
	if reason, ok := res.Excluded["node-a"]; !ok || reason == "" {
		t.Fatalf("node-a not excluded with a reason: %v", res.Excluded)
	}
}

func TestResolveRoundExcludesUnsignedAndForeignSignatures(t *testing.T) {
	ids, registry := newTestIdentities(t, "node-a", "node-b")
	foreignPriv := ed25519.NewKeyFromSeed(bytesRepeat(0x77, 32))
	forged := signTestGradient(t, ids, "node-a", 1, []float64{1})
	forged.NodeSignature = ed25519.Sign(foreignPriv, gradientSigningMessage(forged))
	legacy := unsignedTestGradient("node-b", 1, []float64{3})
	res, err := registry.ResolveRound([]*GradientMessage{forged, legacy})
	if err != nil {
		t.Fatalf("resolve round: %v", err)
	}
	if len(res.Participating) != 0 {
		t.Fatalf("participating = %d, want 0", len(res.Participating))
	}
	if _, ok := res.Excluded["node-a"]; !ok {
		t.Fatal("forged signature was not excluded")
	}
	if _, ok := res.Excluded["node-b"]; !ok {
		t.Fatal("unsigned gradient was not excluded")
	}
}

func TestCommitteePathSkipsUnderQuorumAfterIdentityExclusion(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}, 5, federationTestRPCHandlerConfig(), 201)

	// Three elected nodes submit valid gradients; two submitted gradients are
	// unsigned. The unsigned ones must be excluded, not counted, and the round
	// must be skipped rather than aggregated from 3 < quorum gradients.
	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
		unsignedTestGradient("node-d", 1, []float64{1}),
		unsignedTestGradient("node-e", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated under-authenticated quorum: %+v", got)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "under_quorum" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want under_quorum", ev.Skipped, ev.SkipReason)
	}
	if ev.CommitteeRoot == "" || ev.Epoch != 201 {
		t.Fatalf("skip evidence missing committee root/epoch: %+v", ev)
	}
	if len(ev.Excluded) != 2 {
		t.Fatalf("excluded = %v, want 2 unsigned nodes", ev.Excluded)
	}
	if len(ev.Participating) != 3 {
		t.Fatalf("participating = %v, want the 3 authenticated elected nodes", ev.Participating)
	}
	if f.handler.Stats()["committee_skips"] == nil {
		t.Fatal("stats do not expose committee skip counters")
	}
}

func TestCommitteePathSkipsWhenLocalGuardUnavailable(t *testing.T) {
	cfg := federationTestRPCHandlerConfig()
	cfg.ByzantineToleranceFrac = 0.5 // f=2 at n=5, which violates n > 2f+2
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, cfg, 202)

	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-d", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-e", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated without a valid local Multi-Krum guard: %+v", got)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "aggregation_rejected" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want aggregation_rejected", ev.Skipped, ev.SkipReason)
	}
	if ev.LocalF != 1 {
		t.Fatalf("evidence local_f = %d, want the reduced 1 recorded for diagnosis", ev.LocalF)
	}
}

func TestCommitteePathRejectsDimensionMismatch(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, federationTestRPCHandlerConfig(), 203)

	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1, 1, 1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1, 1, 1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1, 1, 1}),
		signTestGradient(t, f.ids, "node-d", 1, []float64{1, 1, 1}),
		signTestGradient(t, f.ids, "node-e", 1, []float64{1, 2}), // inconsistent dimension
	)
	if got != nil {
		t.Fatalf("aggregated heterogeneous dimensions: %+v", got)
	}
	if ev := f.handler.LastCommitteeEvidence(); !ev.Skipped || ev.SkipReason != "aggregation_rejected" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want aggregation_rejected", ev.Skipped, ev.SkipReason)
	}
}

func TestCommitteePathRejectsNonFiniteGradient(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, federationTestRPCHandlerConfig(), 204)

	nan := signTestGradient(t, f.ids, "node-a", 1, []float64{1})
	nan.GradientData[0] = math.NaN()
	nan.Norm = nan.GradientData[0] * nan.GradientData[0]
	// Re-sign so the non-finite value is authentic; the round must be
	// rejected by Multi-Krum, not by identity verification.
	nan.NodeSignature = ed25519.Sign(f.ids["node-a"].priv, gradientSigningMessage(nan))
	got := f.aggregate(
		nan,
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-d", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-e", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated non-finite input: %+v", got)
	}
	if ev := f.handler.LastCommitteeEvidence(); !ev.Skipped || ev.SkipReason != "aggregation_rejected" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want aggregation_rejected", ev.Skipped, ev.SkipReason)
	}
}

func TestCommitteePathSkipsOnMissingBeacon(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, federationTestRPCHandlerConfig(), 205)
	f.handler.committeeEpoch = func() uint64 { return f.epoch + 1 } // no beacon for this epoch

	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-d", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-e", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated without a beacon: %+v", got)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "election_failed" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want election_failed", ev.Skipped, ev.SkipReason)
	}
	if ev.CommitteeRoot != "" || len(ev.Selected) != 0 {
		t.Fatalf("skip evidence must not carry a committee: %+v", ev)
	}
}

func TestCommitteePathSkipsOnBadVrfProof(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"}, 5, federationTestRPCHandlerConfig(), 206)
	// Corrupt one candidate proof so the election must fail.
	f.candidates[0].Proof[0] ^= 0xff

	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-d", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-e", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated with an invalid VRF proof in the pool: %+v", got)
	}
	if ev := f.handler.LastCommitteeEvidence(); !ev.Skipped || ev.SkipReason != "election_failed" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want election_failed", ev.Skipped, ev.SkipReason)
	}
}

func TestCommitteePathSkipsOnUnderSizedCandidateSet(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c"}, 5, federationTestRPCHandlerConfig(), 207)

	got := f.aggregate(
		signTestGradient(t, f.ids, "node-a", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-b", 1, []float64{1}),
		signTestGradient(t, f.ids, "node-c", 1, []float64{1}),
	)
	if got != nil {
		t.Fatalf("aggregated with an under-sized candidate set: %+v", got)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "election_failed" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want election_failed", ev.Skipped, ev.SkipReason)
	}
	if ev.CommitteeRoot != "" {
		t.Fatalf("skip evidence carries a committee root from an under-sized pool: %s", ev.CommitteeRoot)
	}
}

func TestCommitteePathAggregatesOnlyElectedSignedWithEvidence(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g"}, 5, federationTestRPCHandlerConfig(), 208)

	result, err := f.election.Elect(context.Background(), f.epoch, f.candidates, 5)
	if err != nil {
		t.Fatalf("elect: %v", err)
	}
	selected := make(map[string]struct{}, len(result.SelectedNodeIDs))
	for _, id := range result.SelectedNodeIDs {
		selected[id] = struct{}{}
	}
	if len(result.SelectedNodeIDs) != 5 {
		t.Fatalf("elected %d, want 5", len(result.SelectedNodeIDs))
	}

	// All elected nodes submit; the two unelected nodes submit large values
	// that must not leak; one elected node retransmits a byte-identical copy.
	var buffered []*GradientMessage
	for _, id := range result.SelectedNodeIDs {
		buffered = append(buffered, signTestGradient(t, f.ids, id, 1, []float64{1}))
	}
	buffered = append(buffered, buffered[0]) // identical retransmission
	buffered = append(buffered,
		signTestGradient(t, f.ids, "node-f", 1, []float64{100}),
		signTestGradient(t, f.ids, "node-g", 1, []float64{100}),
	)

	got := f.aggregate(buffered...)
	if got == nil {
		t.Fatal("expected a committee aggregate, got nil (round skipped)")
	}
	if got.Norm != 1 {
		t.Fatalf("aggregate norm = %v, want 1 (unelected or duplicated gradient leaked)", got.Norm)
	}
	ev := f.handler.LastCommitteeEvidence()
	if ev.Skipped {
		t.Fatalf("unexpected skip: %+v", ev)
	}
	if ev.Method != "multi-krum" || ev.LocalF != 0 {
		t.Fatalf("evidence method/local_f = %q/%d, want multi-krum/0", ev.Method, ev.LocalF)
	}
	if ev.CommitteeRoot != result.CommitteeRootHash {
		t.Fatalf("evidence committee root = %s, want %s", ev.CommitteeRoot, result.CommitteeRootHash)
	}
	if ev.BeaconHash == "" || ev.Epoch != f.epoch || ev.VerifiedCount != len(f.candidates) {
		t.Fatalf("evidence missing beacon/epoch/verified count: %+v", ev)
	}
	if len(ev.Participating) != 5 {
		t.Fatalf("participating = %v, want exactly the 5 elected nodes", ev.Participating)
	}
	if ev.DuplicateCount != 1 {
		t.Fatalf("duplicate count = %d, want 1", ev.DuplicateCount)
	}
	if len(ev.Excluded) != 0 {
		t.Fatalf("unexpected exclusions: %v", ev.Excluded)
	}
	for _, id := range ev.Participating {
		if _, ok := selected[id]; !ok {
			t.Fatalf("participating node %q is not in the elected committee", id)
		}
	}
}

func TestNewRPCHandlerWithCommitteeRequiresIdentityRegistry(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, federationTestRPCHandlerConfig(), 209)
	if _, err := NewRPCHandlerWithCommittee(federationTestRPCHandlerConfig(), "", f.election, nil, func(context.Context, uint64) ([]hbft.CandidateProof, error) {
		return f.candidates, nil
	}, 5, func() uint64 { return f.epoch }); err == nil {
		t.Fatal("constructor accepted a committee handler without an identity registry; it must fail closed")
	}
}

func TestCommitteePathSkipsWhenEpochSourceReturnsZero(t *testing.T) {
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e"}, 5, federationTestRPCHandlerConfig(), 210)
	f.handler.committeeEpoch = func() uint64 { return 0 }

	got := f.aggregate(signTestGradient(t, f.ids, "node-a", 1, []float64{1}))
	if got != nil {
		t.Fatalf("aggregated with a zero epoch: %+v", got)
	}
	if ev := f.handler.LastCommitteeEvidence(); !ev.Skipped || ev.SkipReason != "election_failed" {
		t.Fatalf("skip evidence = skipped=%v reason=%q, want election_failed", ev.Skipped, ev.SkipReason)
	}
}

func TestCommitteeAsyncPathSkipsUnderQuorumWithoutFallback(t *testing.T) {
	cfg := federationTestRPCHandlerConfig()
	cfg.AsyncMode = true
	cfg.StalenessWindow = 3
	cfg.MinQuorumSize = 5
	f := newCommitteeFixture(t, []string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"}, 5, cfg, 211)

	// Async window collects 2 authenticated gradients for a 5-member quorum
	// (the third is unsigned and excluded): it must skip, never aggregate the
	// partial set.
	f.handler.bufferGradient(signTestGradient(t, f.ids, "node-a", 1, []float64{1}))
	f.handler.bufferGradient(signTestGradient(t, f.ids, "node-b", 1, []float64{1}))
	f.handler.bufferGradient(unsignedTestGradient("node-c", 1, []float64{1}))
	f.handler.flushAsync(context.Background())

	if f.lastAggregate != nil {
		t.Fatalf("async path aggregated under-quorum committee set: %+v", f.lastAggregate)
	}
	ev := f.handler.LastCommitteeEvidence()
	if !ev.Skipped || ev.SkipReason != "under_quorum" {
		t.Fatalf("async skip evidence = skipped=%v reason=%q, want under_quorum", ev.Skipped, ev.SkipReason)
	}
}
