// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Full-path differential test for ElectCommittee against an independent
// reference implementation.
//
// Production path under test:
//
//	VerifyBeacon -> beacon epoch check -> electionAlpha(epoch, beaconHash,
//	domainTag) -> per candidate: empty NodeID / candidate epoch / duplicate
//	NodeID / VRF Verify -> score = SHA256(beta || nodeID) ->
//	selectCommitteeByScores -> committeeRootHash(epoch, beaconHash, selected)
//
// The VRF and beacon are test doubles so the test stays fast, deterministic,
// and independent of the production RFC 9381 verifier and an Ed25519 beacon
// signer. The stub VRF is a pure SHA-256 function of (pubKey, alpha, proof):
// it returns beta = H(betaDomain || pubKey || alpha || proof) only when
// proof == H(proofDomain || pubKey || alpha), and returns an error otherwise.
// That keeps alpha binding and proof rejection end to end while avoiding curve
// operations.
//
// The reference implementation below reimplements the beacon hash, alpha
// composition, score composition, selection order/tie-break, and root
// composition from the specification. It deliberately does not call
// electionAlpha, beaconHashBytes, selectCommitteeByScores, or committeeRootHash.
// The only code it shares with the stub is the stub's beta model
// (pathRefBeta), which is the test double's definition of a valid VRF output;
// the reference computes every production-facing byte composition itself.
//
// Scope notes:
//   - The beacon stub's VerifyBeacon accepts any beacon. Ed25519 signature
//     checking, zero-randomness rejection, and freshness are covered by the
//     existing beacon/edge tests, not here; this test isolates the
//     ElectCommittee composition and selection path.
//   - Score ties cannot arise through ElectCommittee with distinct non-empty
//     nodeIDs: the score is SHA256(beta || nodeID), so a tie would require a
//     SHA-256 collision. The tie-break is therefore pinned at the selection
//     boundary with constructed equal scores (subtest
//     "score_tie_at_selection_boundary"), the same boundary the Lean oracle
//     models. Every other listed case goes through the full ElectCommittee
//     path.
//   - This test proves agreement on the tested inputs only. It is not a Lean
//     theorem, not a proof of VRF/SHA-256 security, and says nothing about
//     adaptive/Sybil corruption, orchestrator behavior, or production beacon
//     trust.

package hbft

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

const (
	pathRefDomain      = "test/committee-election/path-reference/v1"
	pathRefProofDomain = "sovereign-mohawk/path-reference/vrf-proof/v1"
	pathRefBetaDomain  = "sovereign-mohawk/path-reference/vrf-beta/v1"
)

// ---------------------------------------------------------------------------
// Stub VRF and beacon
// ---------------------------------------------------------------------------

// pathRefConcat joins non-nil parts into one allocation.
func pathRefConcat(parts ...[]byte) []byte {
	total := 0
	for _, part := range parts {
		total += len(part)
	}
	out := make([]byte, 0, total)
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// pathRefProof is the stub proof: SHA256(proofDomain || pubKey || alpha).
func pathRefProof(pubKey, alpha []byte) []byte {
	sum := sha256.Sum256(pathRefConcat([]byte(pathRefProofDomain), pubKey, alpha))
	return sum[:]
}

// pathRefBeta is the stub VRF output. It rejects a proof that is not the
// expected proof for the supplied alpha, so a wrong alpha (for example, a
// production alpha-composition bug) fails closed instead of returning a beta.
func pathRefBeta(pubKey, alpha, proof []byte) ([32]byte, error) {
	if !bytes.Equal(proof, pathRefProof(pubKey, alpha)) {
		return [32]byte{}, errors.New("stub VRF: proof does not match the expected proof for this alpha")
	}
	sum := sha256.Sum256(pathRefConcat([]byte(pathRefBetaDomain), pubKey, alpha, proof))
	return sum, nil
}

type stubVRFVerifier struct{}

func (stubVRFVerifier) Verify(pubKey, alpha, proof []byte) ([]byte, error) {
	beta, err := pathRefBeta(pubKey, alpha, proof)
	if err != nil {
		return nil, err
	}
	return beta[:], nil
}

// stubBeaconProvider serves one fixed beacon. VerifyBeacon is deliberately
// permissive: signature/freshness verification is covered by the beacon and
// edge tests, and this double isolates the ElectCommittee composition path.
type stubBeaconProvider struct {
	beacon EpochBeacon
}

func (p *stubBeaconProvider) GetBeacon(_ context.Context, epochID uint64) (EpochBeacon, error) {
	if epochID != p.beacon.EpochID {
		return EpochBeacon{}, fmt.Errorf("stub beacon: no beacon for epoch %d", epochID)
	}
	return p.beacon, nil
}

func (p *stubBeaconProvider) VerifyBeacon(EpochBeacon) error { return nil }

// ---------------------------------------------------------------------------
// Independent reference implementation
// ---------------------------------------------------------------------------

type referenceResult struct {
	ok         bool
	selected   []string
	root       string
	beaconHash string
	verified   int
	err        error
}

// referenceBeaconHash recomputes the beacon digest independently:
// SHA256(uint64BE(EpochID) || randomness || 0x00 || SignerID ||
// [uint64BE(IssuedAtUnix) if nonzero]).
func referenceBeaconHash(beacon EpochBeacon) [32]byte {
	h := sha256.New()
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], beacon.EpochID)
	h.Write(buf[:])
	h.Write(beacon.Randomness[:])
	h.Write([]byte{0})
	h.Write([]byte(beacon.SignerID))
	if beacon.IssuedAtUnix != 0 {
		binary.BigEndian.PutUint64(buf[:], uint64(beacon.IssuedAtUnix))
		h.Write(buf[:])
	}
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// referenceAlpha recomputes epoch_id || beacon_hash || domain_tag independently.
func referenceAlpha(epoch uint64, beaconHash [32]byte, domainTag []byte) []byte {
	alpha := make([]byte, 0, 8+len(beaconHash)+len(domainTag))
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], epoch)
	alpha = append(alpha, buf[:]...)
	alpha = append(alpha, beaconHash[:]...)
	alpha = append(alpha, domainTag...)
	return alpha
}

// referenceCommitteeRoot recomputes
// SHA256(uint64BE(epoch) || beaconHash || 0x00 || for each selected:
// uint32BE(len(nodeID)) || nodeID) independently. len(nodeID) is the byte
// length, matching Go string bytes.
func referenceCommitteeRoot(epoch uint64, beaconHash [32]byte, selected []string) string {
	h := sha256.New()
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], epoch)
	h.Write(buf[:])
	h.Write(beaconHash[:])
	h.Write([]byte{0})
	for _, nodeID := range selected {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(nodeID)))
		h.Write(lenBuf[:])
		h.Write([]byte(nodeID))
	}
	return hex.EncodeToString(h.Sum(nil))
}

type referenceScore struct {
	nodeID string
	score  [32]byte
}

// referenceSelect re-implements the selection order: ascending 32-byte score,
// ties by ascending node ID, take target, then re-sort the selected IDs
// lexicographically. It fails closed on a non-positive target or an
// under-quorum candidate set.
func referenceSelect(scores []referenceScore, target int) ([]string, error) {
	if target <= 0 {
		return nil, errors.New("target must be positive")
	}
	if len(scores) < target {
		return nil, fmt.Errorf("under quorum: %d valid candidates for target %d", len(scores), target)
	}
	sorted := append([]referenceScore(nil), scores...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].score != sorted[j].score {
			return bytes.Compare(sorted[i].score[:], sorted[j].score[:]) < 0
		}
		return sorted[i].nodeID < sorted[j].nodeID
	})
	selected := make([]string, 0, target)
	for i := 0; i < target; i++ {
		selected = append(selected, sorted[i].nodeID)
	}
	sort.Strings(selected)
	return selected, nil
}

// referenceElect is the independent full-path model. It validates in the
// fail-closed order documented for ElectCommittee (target, beacon epoch,
// per-candidate ID/epoch/duplicate, VRF, quorum) and computes every byte
// composition itself.
func referenceElect(epoch uint64, beacon EpochBeacon, candidates []CandidateProof, target int, domainTag []byte) referenceResult {
	if target <= 0 {
		return referenceResult{err: errors.New("target must be positive")}
	}
	beaconHash := referenceBeaconHash(beacon)
	if beacon.EpochID != epoch {
		return referenceResult{err: fmt.Errorf("beacon epoch %d != election epoch %d", beacon.EpochID, epoch)}
	}
	alpha := referenceAlpha(epoch, beaconHash, domainTag)

	scores := make([]referenceScore, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if candidate.NodeID == "" {
			return referenceResult{err: errors.New("candidate has empty NodeID")}
		}
		if candidate.EpochID != epoch {
			return referenceResult{err: fmt.Errorf("candidate %q epoch %d != election epoch %d", candidate.NodeID, candidate.EpochID, epoch)}
		}
		if _, exists := seen[candidate.NodeID]; exists {
			return referenceResult{err: fmt.Errorf("duplicate NodeID %q", candidate.NodeID)}
		}
		seen[candidate.NodeID] = struct{}{}

		beta, err := pathRefBeta(candidate.VRFPubKey, alpha, candidate.Proof)
		if err != nil {
			return referenceResult{err: fmt.Errorf("verify candidate %q: %w", candidate.NodeID, err)}
		}
		scoreInput := make([]byte, 0, len(beta)+len(candidate.NodeID))
		scoreInput = append(scoreInput, beta[:]...)
		scoreInput = append(scoreInput, []byte(candidate.NodeID)...)
		score := sha256.Sum256(scoreInput)
		scores = append(scores, referenceScore{nodeID: candidate.NodeID, score: score})
	}

	selected, err := referenceSelect(scores, target)
	if err != nil {
		return referenceResult{err: err}
	}
	return referenceResult{
		ok:         true,
		selected:   selected,
		root:       referenceCommitteeRoot(epoch, beaconHash, selected),
		beaconHash: hex.EncodeToString(beaconHash[:]),
		verified:   len(scores),
	}
}

// ---------------------------------------------------------------------------
// Fixed vectors
// ---------------------------------------------------------------------------

type pathRefTestCase struct {
	name       string
	epoch      uint64
	beacon     EpochBeacon
	candidates []CandidateProof
	target     int
	domain     string
	wantOK     bool
	mutate     func([]CandidateProof) []CandidateProof
}

func pathRefBaseCase(name string, epoch uint64, label string, issuedAt int64, nodeIDs []string, target int, wantOK bool) pathRefTestCase {
	beacon, candidates := newPathRefFixture(epoch, label, issuedAt, nodeIDs, pathRefDomain)
	return pathRefTestCase{
		name:       name,
		epoch:      epoch,
		beacon:     beacon,
		candidates: candidates,
		target:     target,
		domain:     pathRefDomain,
		wantOK:     wantOK,
	}
}

func pathRefFaulted(base pathRefTestCase, name string, wantOK bool, mutate func([]CandidateProof) []CandidateProof) pathRefTestCase {
	base.name = name
	base.wantOK = wantOK
	base.candidates = mutate(base.candidates)
	return base
}

// pathRefBeacon builds a deterministic beacon. The stub never verifies the
// signature, so the signature is left nil; the beacon hash includes the
// timestamp only when IssuedAtUnix is nonzero.
func pathRefBeacon(epoch uint64, label string, issuedAt int64) EpochBeacon {
	var randomness [32]byte
	sum := sha256.Sum256(pathRefConcat([]byte("sovereign-mohawk/path-reference/beacon/v1\x00"), []byte(label)))
	copy(randomness[:], sum[:])
	return EpochBeacon{
		EpochID:      epoch,
		Randomness:   randomness,
		SignerID:     "path-reference-beacon-signer",
		IssuedAtUnix: issuedAt,
	}
}

func pathRefPubKey(nodeID string) []byte {
	sum := sha256.Sum256(pathRefConcat([]byte("sovereign-mohawk/path-reference/vrf-pubkey/v1\x00"), []byte(nodeID)))
	return sum[:]
}

// pathRefCandidates builds candidates whose stub proofs are valid for the
// harness's independent alpha composition. If production's alpha composition
// differed, the stub would reject these proofs and the differential would fail.
func pathRefCandidates(epoch uint64, beacon EpochBeacon, nodeIDs []string, domain string) []CandidateProof {
	alpha := referenceAlpha(epoch, referenceBeaconHash(beacon), []byte(domain))
	candidates := make([]CandidateProof, 0, len(nodeIDs))
	for _, nodeID := range nodeIDs {
		pubKey := pathRefPubKey(nodeID)
		candidates = append(candidates, CandidateProof{
			NodeID:    nodeID,
			EpochID:   epoch,
			VRFPubKey: pubKey,
			Proof:     pathRefProof(pubKey, alpha),
		})
	}
	return candidates
}

func newPathRefFixture(epoch uint64, label string, issuedAt int64, nodeIDs []string, domain string) (EpochBeacon, []CandidateProof) {
	beacon := pathRefBeacon(epoch, label, issuedAt)
	return beacon, pathRefCandidates(epoch, beacon, nodeIDs, domain)
}

// Mutation helpers return a new candidate slice; the input is never mutated.
func pathRefDuplicateCandidate(index int) func([]CandidateProof) []CandidateProof {
	return func(candidates []CandidateProof) []CandidateProof {
		if index < 0 || index >= len(candidates) {
			panic("pathRefDuplicateCandidate: index out of range")
		}
		out := append([]CandidateProof(nil), candidates...)
		return append(out, candidates[index])
	}
}

func pathRefSetNodeID(index int, nodeID string) func([]CandidateProof) []CandidateProof {
	return func(candidates []CandidateProof) []CandidateProof {
		if index < 0 || index >= len(candidates) {
			panic("pathRefSetNodeID: index out of range")
		}
		out := append([]CandidateProof(nil), candidates...)
		out[index].NodeID = nodeID
		return out
	}
}

func pathRefSetCandidateEpoch(index int, epoch uint64) func([]CandidateProof) []CandidateProof {
	return func(candidates []CandidateProof) []CandidateProof {
		if index < 0 || index >= len(candidates) {
			panic("pathRefSetCandidateEpoch: index out of range")
		}
		out := append([]CandidateProof(nil), candidates...)
		out[index].EpochID = epoch
		return out
	}
}

func pathRefFlipProofBit(index int) func([]CandidateProof) []CandidateProof {
	return func(candidates []CandidateProof) []CandidateProof {
		if index < 0 || index >= len(candidates) {
			panic("pathRefFlipProofBit: index out of range")
		}
		out := append([]CandidateProof(nil), candidates...)
		if len(out[index].Proof) == 0 {
			panic("pathRefFlipProofBit: empty proof")
		}
		out[index].Proof = append([]byte(nil), out[index].Proof...)
		out[index].Proof[len(out[index].Proof)/2] ^= 0x01
		return out
	}
}

func fixedPathRefCases() []pathRefTestCase {
	cases := make([]pathRefTestCase, 0, 32)

	// Normal selections, including a timestamp-bound beacon hash and UTF-8 /
	// space-containing IDs that exercise byte lengths.
	cases = append(cases,
		pathRefBaseCase("normal_8_target3", 7, "normal-zero-issued", 0,
			[]string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f", "node-g", "node-h"}, 3, true),
		pathRefBaseCase("normal_6_target2_issued_at", 8, "normal-issued-at", 1_700_000_123,
			[]string{"node-a", "node-b", "node-c", "node-d", "node-e", "node-f"}, 2, true),
		pathRefBaseCase("normal_utf8_and_space_ids", 9, "normal-utf8", 0,
			[]string{"node-α", "node-b", "node with space", "A", "a0", "aa", "nøde-✓"}, 4, true),
		pathRefBaseCase("single_candidate_target1", 10, "single", 0, []string{"only"}, 1, true),
	)

	// Under-quorum: control at exactly the candidate count, reject one more.
	// The empty candidate list has its own control above (single candidate).
	cases = append(cases,
		pathRefBaseCase("under_quorum_control", 11, "under-control", 0, []string{"a", "b", "c", "d"}, 4, true),
		pathRefBaseCase("under_quorum_reject", 11, "under-reject", 0, []string{"a", "b", "c", "d"}, 5, false),
		pathRefBaseCase("empty_candidates_reject", 11, "empty-candidates", 0, nil, 1, false),
	)

	// target > len(candidates): control at exact fit, reject one more.
	cases = append(cases,
		pathRefBaseCase("target_eq_len_control", 12, "gt-control", 0, []string{"a", "b", "c"}, 3, true),
		pathRefBaseCase("target_gt_len_reject", 12, "gt-reject", 0, []string{"a", "b", "c"}, 4, false),
	)

	// target <= 0: control valid, reject zero and negative.
	cases = append(cases,
		pathRefBaseCase("target_positive_control", 13, "target-control", 0, []string{"a", "b", "c"}, 2, true),
		pathRefBaseCase("target_zero_reject", 13, "target-zero-reject", 0, []string{"a", "b", "c"}, 0, false),
		pathRefBaseCase("target_negative_reject", 13, "target-negative-reject", 0, []string{"a", "b", "c"}, -3, false),
	)

	// Duplicate NodeID: control unique, reject an exact duplicate.
	dupBase := pathRefBaseCase("duplicate_control", 14, "dup-control", 0, []string{"a", "b", "c", "d"}, 2, true)
	cases = append(cases, dupBase)
	cases = append(cases, pathRefFaulted(dupBase, "duplicate_reject", false, pathRefDuplicateCandidate(1)))

	// Empty NodeID: control, reject one empty ID.
	emptyBase := pathRefBaseCase("empty_id_control", 15, "empty-control", 0, []string{"a", "b", "c", "d"}, 3, true)
	cases = append(cases, emptyBase)
	cases = append(cases, pathRefFaulted(emptyBase, "empty_id_reject", false, pathRefSetNodeID(2, "")))

	// Wrong candidate epoch: control, reject one candidate claiming another epoch.
	epochBase := pathRefBaseCase("wrong_candidate_epoch_control", 16, "wrong-epoch-control", 0, []string{"a", "b", "c", "d"}, 2, true)
	cases = append(cases, epochBase)
	cases = append(cases, pathRefFaulted(epochBase, "wrong_candidate_epoch_reject", false, pathRefSetCandidateEpoch(0, 17)))

	// Invalid VRF proof (stub returns error): control, reject one corrupted proof.
	proofBase := pathRefBaseCase("invalid_proof_control", 17, "bad-proof-control", 0, []string{"a", "b", "c", "d"}, 2, true)
	cases = append(cases, proofBase)
	cases = append(cases, pathRefFaulted(proofBase, "invalid_proof_reject", false, pathRefFlipProofBit(3)))

	// Beacon epoch mismatch: election epoch 18, beacon and candidates for 19.
	// Both must reject before scoring; the control uses the matching epoch.
	beacon19, candidates19 := newPathRefFixture(19, "beacon-epoch", 0, []string{"a", "b", "c", "d"}, pathRefDomain)
	cases = append(cases, pathRefTestCase{
		name:       "beacon_epoch_mismatch_control",
		epoch:      19,
		beacon:     beacon19,
		candidates: candidates19,
		target:     2,
		domain:     pathRefDomain,
		wantOK:     true,
	})
	cases = append(cases, pathRefTestCase{
		name:       "beacon_epoch_mismatch_reject",
		epoch:      18,
		beacon:     beacon19,
		candidates: candidates19,
		target:     2,
		domain:     pathRefDomain,
		wantOK:     false,
	})

	return cases
}

// ---------------------------------------------------------------------------
// Randomized small cases
// ---------------------------------------------------------------------------

var pathRefIDPool = []string{
	"a", "b", "c", "d", "e", "f", "g", "h",
	"n00", "n01", "n02", "n03", "n04", "n05", "n06", "n07",
	"node-1", "node-2", "node-10", "N1", "x_y", "a0", "aa", "A",
	"node with space", "node-α", "nøde-✓",
}

func pathRefSampleIDs(rng *rand.Rand, n int) []string {
	perm := rng.Perm(len(pathRefIDPool))
	ids := make([]string, n)
	for i := range ids {
		ids[i] = pathRefIDPool[perm[i]]
	}
	return ids
}

func pathRefMin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// randomPathRefCase builds a small case with at most one fault. The valid
// branch keeps the target in 1..n; the rejection branches move the target past
// the candidate count, make it non-positive, or inject exactly one ID/proof
// fault. Faults are adjusted so under-quorum does not mask the intended fault.
func randomPathRefCase(rng *rand.Rand, idx int) pathRefTestCase {
	n := 1 + rng.Intn(8) // 1..8 candidates
	ids := pathRefSampleIDs(rng, n)
	epoch := uint64(1000 + idx%97)
	issuedAt := int64(0)
	if rng.Intn(4) == 0 {
		issuedAt = 1_700_000_000 + int64(idx)
	}
	beacon := pathRefBeacon(epoch, fmt.Sprintf("rand-%04d", idx), issuedAt)
	candidates := pathRefCandidates(epoch, beacon, ids, pathRefDomain)
	target := 1 + rng.Intn(n) // valid starting target

	fault := rng.Intn(100)
	switch {
	case fault < 55:
		// Valid normal selection; target stays in 1..n.
	case fault < 68:
		// Under-quorum: one or two more than the candidate count.
		target = n + 1 + rng.Intn(2)
	case fault < 78:
		// Target greater than len(candidates).
		target = n + 1 + rng.Intn(3)
	case fault < 84:
		// Non-positive target.
		if rng.Intn(2) == 0 {
			target = 0
		} else {
			target = -rng.Intn(5)
		}
	case fault < 91:
		// Duplicate NodeID: append an exact copy.
		candidates = append(candidates, candidates[rng.Intn(n)])
		target = pathRefMin(target, n+1)
	case fault < 95:
		// Empty NodeID.
		candidates[rng.Intn(n)].NodeID = ""
		target = pathRefMin(target, n)
	case fault < 98:
		// Wrong candidate epoch.
		candidates[rng.Intn(n)].EpochID = epoch + 1
		target = pathRefMin(target, n)
	default:
		// Invalid VRF proof: flip a bit in the middle of one proof.
		index := rng.Intn(n)
		candidates[index].Proof = append([]byte(nil), candidates[index].Proof...)
		candidates[index].Proof[len(candidates[index].Proof)/2] ^= 0x01
		target = pathRefMin(target, n)
	}

	return pathRefTestCase{
		name:       fmt.Sprintf("fuzz_%04d", idx),
		epoch:      epoch,
		beacon:     beacon,
		candidates: candidates,
		target:     target,
		domain:     pathRefDomain,
		wantOK:     fault < 55,
	}
}

// ---------------------------------------------------------------------------
// Runner
// ---------------------------------------------------------------------------

func pathRefContainsID(candidates []CandidateProof, nodeID string) bool {
	for _, candidate := range candidates {
		if candidate.NodeID == nodeID {
			return true
		}
	}
	return false
}

func pathRefDescribeCandidates(candidates []CandidateProof) string {
	parts := make([]string, len(candidates))
	for i, candidate := range candidates {
		parts[i] = fmt.Sprintf("{id:%q epoch:%d pub:%x proof:%x}", candidate.NodeID, candidate.EpochID, candidate.VRFPubKey, candidate.Proof)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// pathRefRunCase compares ElectCommittee against referenceElect for one fixed
// or randomized case. On success it compares every reported field and the
// selected order; on rejection it requires both sides to reject and Go to
// return the zero ElectionResult (the production fail-closed contract).
func pathRefRunCase(t *testing.T, tc pathRefTestCase) {
	t.Helper()

	candidates := tc.candidates
	if tc.mutate != nil {
		candidates = tc.mutate(candidates)
	}
	cfg := ElectionConfig{
		DomainTag:      []byte(tc.domain),
		BeaconProvider: &stubBeaconProvider{beacon: tc.beacon},
		VRFVerifier:    stubVRFVerifier{},
	}

	got, gotErr := ElectCommittee(tc.epoch, tc.beacon, candidates, tc.target, cfg)
	want := referenceElect(tc.epoch, tc.beacon, candidates, tc.target, []byte(tc.domain))

	if tc.wantOK {
		if gotErr != nil {
			t.Fatalf("%s: ElectCommittee rejected a valid case: %v (reference accepted); a valid stub proof was rejected, which suggests the production alpha/score composition differs from the reference", tc.name, gotErr)
		}
		if want.err != nil {
			t.Fatalf("%s: reference rejected a valid case: %v (Go accepted)", tc.name, want.err)
		}
		if !equalStrings(got.SelectedNodeIDs, want.selected) {
			t.Fatalf("%s: SelectedNodeIDs = %v, reference = %v\ncandidates: %s\ntarget: %d", tc.name, got.SelectedNodeIDs, want.selected, pathRefDescribeCandidates(candidates), tc.target)
		}
		if got.CommitteeRootHash != want.root {
			t.Fatalf("%s: CommitteeRootHash = %s, reference = %s", tc.name, got.CommitteeRootHash, want.root)
		}
		if got.VerifiedCount != want.verified {
			t.Fatalf("%s: VerifiedCount = %d, reference = %d", tc.name, got.VerifiedCount, want.verified)
		}
		if got.EpochID != tc.epoch {
			t.Fatalf("%s: EpochID = %d, want %d", tc.name, got.EpochID, tc.epoch)
		}
		if got.BeaconHash != want.beaconHash {
			t.Fatalf("%s: BeaconHash = %s, reference = %s", tc.name, got.BeaconHash, want.beaconHash)
		}
		if len(got.SelectedNodeIDs) != tc.target {
			t.Fatalf("%s: len(SelectedNodeIDs) = %d, want target %d", tc.name, len(got.SelectedNodeIDs), tc.target)
		}
		if !sort.StringsAreSorted(got.SelectedNodeIDs) {
			t.Fatalf("%s: SelectedNodeIDs %v are not lexicographically sorted", tc.name, got.SelectedNodeIDs)
		}
		for _, nodeID := range got.SelectedNodeIDs {
			if !pathRefContainsID(candidates, nodeID) {
				t.Fatalf("%s: selected ID %q is not a candidate", tc.name, nodeID)
			}
		}
		t.Logf("%s: ok selected=%v root=%s verified=%d", tc.name, got.SelectedNodeIDs, got.CommitteeRootHash, got.VerifiedCount)
		return
	}

	// Rejection: both must reject, and Go must return the zero ElectionResult.
	if gotErr == nil {
		t.Fatalf("%s: ElectCommittee accepted a case the reference rejects: selected=%v root=%s verified=%d (reference error: %v)", tc.name, got.SelectedNodeIDs, got.CommitteeRootHash, got.VerifiedCount, want.err)
	}
	if want.err == nil {
		t.Fatalf("%s: reference accepted a case Go rejects with %v", tc.name, gotErr)
	}
	if got.SelectedNodeIDs != nil || got.CommitteeRootHash != "" || got.VerifiedCount != 0 || got.EpochID != 0 || got.BeaconHash != "" {
		t.Fatalf("%s: rejection returned non-zero result %+v; want the zero ElectionResult", tc.name, got)
	}
	t.Logf("%s: rejected as expected (Go: %v; reference: %v)", tc.name, gotErr, want.err)
}

// ---------------------------------------------------------------------------
// Score tie at the selection boundary
// ---------------------------------------------------------------------------

type pathRefScorePair struct {
	id string
	n  uint64
}

// pathRefScoreFromUint builds the big-endian 32-byte encoding of n (zero
// extended), matching the digest byte order used by the comparator.
func pathRefScoreFromUint(n uint64) [32]byte {
	var score [32]byte
	for i := uint64(0); i < 8; i++ {
		score[32-8+i] = byte(n >> (8 * (7 - i)))
	}
	return score
}

func pathRefReferenceScores(pairs ...pathRefScorePair) []referenceScore {
	scores := make([]referenceScore, len(pairs))
	for i, pair := range pairs {
		scores[i] = referenceScore{nodeID: pair.id, score: pathRefScoreFromUint(pair.n)}
	}
	return scores
}

func pathRefProductionScores(pairs ...pathRefScorePair) []scoredCandidate {
	candidates := make([]scoredCandidate, len(pairs))
	for i, pair := range pairs {
		candidates[i] = scoredCandidate{nodeID: pair.id, score: pathRefScoreFromUint(pair.n)}
	}
	return candidates
}

// TestElectCommittee_PathReference is the full-path differential test for
// ElectCommittee: fixed vectors plus seeded randomized small cases, comparing
// SelectedNodeIDs, CommitteeRootHash, VerifiedCount, and error behavior against
// the independent reference. It also covers the coordinator plumbing and pins
// the score tie-break at the selection boundary (see the scope note in the file
// header: a true full-path tie is not constructible without a SHA-256
// collision).
func TestElectCommittee_PathReference(t *testing.T) {
	t.Run("fixed_vectors", func(t *testing.T) {
		for _, tc := range fixedPathRefCases() {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				pathRefRunCase(t, tc)
			})
		}
	})

	t.Run("randomized_small_cases", func(t *testing.T) {
		const iterations = 300
		const seed int64 = 0x5EED
		rng := rand.New(rand.NewSource(seed))
		for i := 0; i < iterations; i++ {
			tc := randomPathRefCase(rng, i)
			t.Run(tc.name, func(t *testing.T) {
				pathRefRunCase(t, tc)
			})
		}
	})

	t.Run("coordinator_path", func(t *testing.T) {
		beacon, candidates := newPathRefFixture(21, "coordinator", 0,
			[]string{"node-a", "node-b", "node-c", "node-d", "node-e"}, pathRefDomain)
		coordinator, err := NewCommitteeCoordinator(
			&stubBeaconProvider{beacon: beacon},
			stubVRFVerifier{},
			[]byte(pathRefDomain),
		)
		if err != nil {
			t.Fatalf("NewCommitteeCoordinator: %v", err)
		}

		got, err := coordinator.Elect(context.Background(), 21, candidates, 3)
		if err != nil {
			t.Fatalf("coordinator.Elect: %v", err)
		}
		want := referenceElect(21, beacon, candidates, 3, []byte(pathRefDomain))
		if want.err != nil {
			t.Fatalf("reference: %v", want.err)
		}
		if !equalStrings(got.SelectedNodeIDs, want.selected) {
			t.Fatalf("coordinator SelectedNodeIDs = %v, reference = %v", got.SelectedNodeIDs, want.selected)
		}
		if got.CommitteeRootHash != want.root {
			t.Fatalf("coordinator CommitteeRootHash = %s, reference = %s", got.CommitteeRootHash, want.root)
		}
		if got.VerifiedCount != want.verified {
			t.Fatalf("coordinator VerifiedCount = %d, reference = %d", got.VerifiedCount, want.verified)
		}
		t.Logf("coordinator: ok selected=%v root=%s verified=%d", got.SelectedNodeIDs, got.CommitteeRootHash, got.VerifiedCount)

		// The coordinator must propagate a rejection from ElectCommittee: one
		// corrupted proof is the only fault, and the stub verifier rejects it.
		badCandidates := append([]CandidateProof(nil), candidates...)
		badCandidates[0].Proof = append([]byte(nil), badCandidates[0].Proof...)
		badCandidates[0].Proof[len(badCandidates[0].Proof)/2] ^= 0x01
		if _, err := coordinator.Elect(context.Background(), 21, badCandidates, 3); err == nil {
			t.Fatalf("coordinator.Elect accepted an invalid VRF proof")
		}
	})

	t.Run("score_tie_at_selection_boundary", func(t *testing.T) {
		// Score ties are not constructible through ElectCommittee: score =
		// SHA256(beta || nodeID) and distinct non-empty nodeIDs give distinct
		// SHA-256 inputs, so a tie would require a SHA-256 collision. This
		// subtest pins the tie-break at the selection boundary -- the same
		// boundary the Lean oracle models -- with constructed equal scores,
		// comparing the production selector to the independent reference
		// selector.
		t.Run("partial_tie_lowest_two_equal", func(t *testing.T) {
			pairs := []pathRefScorePair{
				{id: "n09", n: 1},
				{id: "n02", n: 1},
				{id: "n05", n: 9},
				{id: "n07", n: 0},
			}
			got, err := selectCommitteeByScores(pathRefProductionScores(pairs...), 3)
			if err != nil {
				t.Fatalf("selectCommitteeByScores: %v", err)
			}
			want, err := referenceSelect(pathRefReferenceScores(pairs...), 3)
			if err != nil {
				t.Fatalf("referenceSelect: %v", err)
			}
			if !equalStrings(got, want) {
				t.Fatalf("partial tie: got %v, reference %v", got, want)
			}
			if !equalStrings(got, []string{"n02", "n07", "n09"}) {
				t.Fatalf("partial tie: got %v, want [n02 n07 n09] (score 0 first, then score 1 by node ID)", got)
			}
		})

		t.Run("full_tie_first_two_by_node_id", func(t *testing.T) {
			pairs := []pathRefScorePair{
				{id: "n03", n: 8},
				{id: "n01", n: 8},
				{id: "n02", n: 8},
				{id: "n04", n: 8},
			}
			got, err := selectCommitteeByScores(pathRefProductionScores(pairs...), 2)
			if err != nil {
				t.Fatalf("selectCommitteeByScores: %v", err)
			}
			want, err := referenceSelect(pathRefReferenceScores(pairs...), 2)
			if err != nil {
				t.Fatalf("referenceSelect: %v", err)
			}
			if !equalStrings(got, want) {
				t.Fatalf("full tie: got %v, reference %v", got, want)
			}
			if !equalStrings(got, []string{"n01", "n02"}) {
				t.Fatalf("full tie: got %v, want [n01 n02] (all scores equal, node ID order)", got)
			}
		})

		t.Run("tie_prefix_ids_byte_order", func(t *testing.T) {
			pairs := []pathRefScorePair{
				{id: "a0", n: 4},
				{id: "a", n: 4},
				{id: "aa", n: 4},
				{id: "b", n: 4},
			}
			got, err := selectCommitteeByScores(pathRefProductionScores(pairs...), 3)
			if err != nil {
				t.Fatalf("selectCommitteeByScores: %v", err)
			}
			want, err := referenceSelect(pathRefReferenceScores(pairs...), 3)
			if err != nil {
				t.Fatalf("referenceSelect: %v", err)
			}
			if !equalStrings(got, want) {
				t.Fatalf("prefix tie: got %v, reference %v", got, want)
			}
			if !equalStrings(got, []string{"a", "a0", "aa"}) {
				t.Fatalf("prefix tie: got %v, want [a a0 aa] (prefix before extension, byte order)", got)
			}
		})
	})
}

// ---------------------------------------------------------------------------
// Runtime preimage byte harness
// ---------------------------------------------------------------------------

// referenceBeaconPreimage recomputes the beacon hash preimage (before SHA-256):
// uint64BE(EpochID) || randomness || 0x00 || SignerID ||
// [uint64BE(IssuedAtUnix) if includeIssuedAt].
func referenceBeaconPreimage(epoch uint64, randomness []byte, signerID string, issuedAt uint64, includeIssuedAt bool) []byte {
	out := make([]byte, 0, 8+len(randomness)+1+len(signerID)+8)
	out = binary.BigEndian.AppendUint64(out, epoch)
	out = append(out, randomness...)
	out = append(out, 0)
	out = append(out, []byte(signerID)...)
	if includeIssuedAt {
		out = binary.BigEndian.AppendUint64(out, issuedAt)
	}
	return out
}

// referenceRootPreimage recomputes the committee-root preimage (before SHA-256):
// uint64BE(epoch) || beaconHash || 0x00 || for each selected:
// uint32BE(len(nodeID)) || nodeID.
func referenceRootPreimage(epoch uint64, beaconHash [32]byte, selected []string) []byte {
	out := make([]byte, 0, 8+32+1)
	out = binary.BigEndian.AppendUint64(out, epoch)
	out = append(out, beaconHash[:]...)
	out = append(out, 0)
	for _, nodeID := range selected {
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], uint32(len(nodeID)))
		out = append(out, lenBuf[:]...)
		out = append(out, []byte(nodeID)...)
	}
	return out
}

// decimalBytes renders a byte slice as comma-separated decimals, the format the
// Lean probe and the path-gate comparison both use.
func decimalBytes(b []byte) string {
	parts := make([]string, len(b))
	for i, x := range b {
		parts[i] = fmt.Sprintf("%d", x)
	}
	return strings.Join(parts, ",")
}

// TestElectCommittee_PathBytes is the runtime preimage byte harness for the
// VRF-to-Go refinement. It recomputes the beacon (with and without the optional
// issued-at field), the beacon hash, alpha, the root preimage, and the score
// preimage for fixed vectors, and prints BYTES <name> <csv> lines that
// scripts/check_committee_path.py compares against the Lean probe. This is
// runtime agreement on fixed vectors, not a proof of SHA-256/VRF or Go-binary
// equivalence; the hash outputs are covered by the full-path differential test.
func TestElectCommittee_PathBytes(t *testing.T) {
	epoch := uint64(0x0102030405060708)
	var randomness [32]byte
	for i := range randomness {
		randomness[i] = byte(i)
	}
	signer := "node-signer"
	issuedAt := int64(42)
	beacon := EpochBeacon{
		EpochID:      epoch,
		Randomness:   randomness,
		SignerID:     signer,
		IssuedAtUnix: issuedAt,
	}
	beaconHash := referenceBeaconHash(beacon)
	domain := []byte("sovereign-mohawk/v1")
	selected := []string{"alpha", "beta", "gamma"}
	beta := make([]byte, 32)
	for i := range beta {
		beta[i] = byte(i*11 + 5)
	}
	nodeID := "candidate-1"

	emit := func(name string, b []byte) {
		fmt.Printf("BYTES %s %s\n", name, decimalBytes(b))
	}
	emit("beacon_preinclude", referenceBeaconPreimage(epoch, randomness[:], signer, uint64(issuedAt), true))
	emit("beacon_exinclude", referenceBeaconPreimage(epoch, randomness[:], signer, uint64(issuedAt), false))
	emit("beacon_hash", beaconHash[:])
	emit("alpha", referenceAlpha(epoch, beaconHash, domain))
	emit("root", referenceRootPreimage(epoch, beaconHash, selected))
	emit("score", append(append([]byte{}, beta...), []byte(nodeID)...))
}
