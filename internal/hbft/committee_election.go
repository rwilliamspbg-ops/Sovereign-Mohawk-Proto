// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Committee election with an RFC 9381 ECVRF and a signed epoch beacon.
//
// This package deliberately delegates all VRF mathematics to
// github.com/tmc/vrf (ECVRF-EDWARDS25519-SHA512-ELL2, suite 0x04). It does not
// implement curve arithmetic or treat Ed25519 signatures as VRFs.

package hbft

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"

	"github.com/tmc/vrf"
)

const (
	// DefaultElectionDomainTag separates committee-election VRF inputs from
	// other protocols that may use the same beacon or VRF keys.
	DefaultElectionDomainTag = "sovereign-mohawk/committee-election/v1"

	beaconDomainPrefix = "sovereign-mohawk/epoch-beacon/v1"
)

// VRFVerifier is the narrow verifier boundary used by committee election. The
// production implementation wraps the vetted RFC 9381 package.
type VRFVerifier interface {
	Verify(pubKey []byte, alpha []byte, proof []byte) (beta []byte, err error)
}

type rfc9381Verifier struct{}

func (rfc9381Verifier) Verify(pubKey []byte, alpha []byte, proof []byte) ([]byte, error) {
	pub, err := vrf.ParsePublicKey(pubKey)
	if err != nil {
		return nil, fmt.Errorf("parse VRF public key: %w", err)
	}
	proofBytes, err := vrf.ParseProof(proof)
	if err != nil {
		return nil, fmt.Errorf("parse VRF proof: %w", err)
	}
	beta, err := vrf.Verify(pub, alpha, proofBytes)
	if err != nil {
		return nil, fmt.Errorf("verify VRF proof: %w", err)
	}
	return beta[:], nil
}

// EpochBeacon is a signed epoch randomness output. Randomness is the SHA-256
// of the beacon output; Signature is over the canonical beacon message.
type EpochBeacon struct {
	EpochID      uint64
	Randomness   [32]byte
	Signature    []byte
	SignerID     string
	IssuedAtUnix int64
}

// BeaconProvider supplies and verifies epoch beacons. Implementations must be
// fail-closed: a missing, malformed, stale, or invalid beacon is an error.
type BeaconProvider interface {
	GetBeacon(ctx context.Context, epochID uint64) (EpochBeacon, error)
	VerifyBeacon(beacon EpochBeacon) error
}

// CandidateProof is one node's VRF proof for the committee-election input.
type CandidateProof struct {
	NodeID    string
	EpochID   uint64
	VRFPubKey []byte
	Proof     []byte
}

// ElectionResult contains the audit metadata required for replay and review.
type ElectionResult struct {
	EpochID           uint64
	BeaconHash        string
	SelectedNodeIDs   []string
	CommitteeRootHash string
	VerifiedCount     int
}

// ElectionConfig configures ElectCommittee. BeaconProvider and VRFVerifier may
// be nil for the latter, which defaults to the bundled RFC 9381 verifier; a nil
// BeaconProvider is always rejected.
type ElectionConfig struct {
	DomainTag      []byte
	BeaconProvider BeaconProvider
	VRFVerifier    VRFVerifier
}

// CommitteeCoordinator is the non-test runtime entry point. It fetches the
// epoch beacon, verifies it, and runs the deterministic VRF sortition.
type CommitteeCoordinator struct {
	beacons   BeaconProvider
	vrf       VRFVerifier
	domainTag []byte
}

// NewCommitteeCoordinator constructs a coordinator. A nil BeaconProvider is
// rejected; a nil VRFVerifier selects the RFC 9381 verifier; an empty domain
// tag uses DefaultElectionDomainTag.
func NewCommitteeCoordinator(beacons BeaconProvider, vrf VRFVerifier, domainTag []byte) (*CommitteeCoordinator, error) {
	if beacons == nil {
		return nil, errors.New("committee election: BeaconProvider is required")
	}
	if vrf == nil {
		vrf = rfc9381Verifier{}
	}
	if len(domainTag) == 0 {
		domainTag = []byte(DefaultElectionDomainTag)
	}
	return &CommitteeCoordinator{
		beacons:   beacons,
		vrf:       vrf,
		domainTag: append([]byte(nil), domainTag...),
	}, nil
}

// Elect fetches the epoch beacon and elects a committee.
func (c *CommitteeCoordinator) Elect(ctx context.Context, epoch uint64, candidates []CandidateProof, targetSize int) (ElectionResult, error) {
	if c == nil {
		return ElectionResult{}, errors.New("committee election: nil coordinator")
	}
	beacon, err := c.beacons.GetBeacon(ctx, epoch)
	if err != nil {
		return ElectionResult{}, fmt.Errorf("get epoch %d beacon: %w", epoch, err)
	}
	cfg := ElectionConfig{
		DomainTag:      c.domainTag,
		BeaconProvider: c.beacons,
		VRFVerifier:    c.vrf,
	}
	return ElectCommittee(epoch, beacon, candidates, targetSize, cfg)
}

// ElectCommittee verifies the beacon, domain-separates every VRF input as
// epoch_id || beacon_hash || domain_tag, verifies every candidate proof, and
// selects the lowest targetSize scores. It is fail-closed: any malformed,
// duplicated, stale, or invalid input is an error rather than a skipped vote.
func ElectCommittee(epoch uint64, beacon EpochBeacon, candidates []CandidateProof, targetSize int, cfg ElectionConfig) (ElectionResult, error) {
	if cfg.BeaconProvider == nil {
		return ElectionResult{}, errors.New("committee election: ElectionConfig.BeaconProvider is required")
	}
	if targetSize <= 0 {
		return ElectionResult{}, fmt.Errorf("committee election: targetSize must be positive (got %d)", targetSize)
	}
	if err := cfg.BeaconProvider.VerifyBeacon(beacon); err != nil {
		return ElectionResult{}, fmt.Errorf("verify epoch %d beacon: %w", epoch, err)
	}
	if beacon.EpochID != epoch {
		return ElectionResult{}, fmt.Errorf("committee election: beacon epoch %d != election epoch %d", beacon.EpochID, epoch)
	}
	if cfg.VRFVerifier == nil {
		cfg.VRFVerifier = rfc9381Verifier{}
	}
	domainTag := cfg.DomainTag
	if len(domainTag) == 0 {
		domainTag = []byte(DefaultElectionDomainTag)
	}

	hash := beaconHashBytes(beacon)
	alpha := electionAlpha(epoch, hash, domainTag)

	seen := make(map[string]struct{}, len(candidates))
	scores := make([]scoredCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.NodeID == "" {
			return ElectionResult{}, errors.New("committee election: candidate has empty NodeID")
		}
		if candidate.EpochID != epoch {
			return ElectionResult{}, fmt.Errorf("committee election: candidate %q epoch %d != election epoch %d", candidate.NodeID, candidate.EpochID, epoch)
		}
		if _, exists := seen[candidate.NodeID]; exists {
			return ElectionResult{}, fmt.Errorf("committee election: duplicate NodeID %q", candidate.NodeID)
		}
		seen[candidate.NodeID] = struct{}{}

		beta, err := cfg.VRFVerifier.Verify(candidate.VRFPubKey, alpha, candidate.Proof)
		if err != nil {
			return ElectionResult{}, fmt.Errorf("committee election: verify candidate %q: %w", candidate.NodeID, err)
		}
		scoreInput := make([]byte, 0, len(beta)+len(candidate.NodeID))
		scoreInput = append(scoreInput, beta...)
		scoreInput = append(scoreInput, []byte(candidate.NodeID)...)
		score := sha256.Sum256(scoreInput)
		scores = append(scores, scoredCandidate{nodeID: candidate.NodeID, score: score})
	}

	selected, err := selectCommitteeByScores(scores, targetSize)
		if err != nil {
			return ElectionResult{}, err
		}

	return ElectionResult{
		EpochID:           epoch,
		BeaconHash:        hex.EncodeToString(hash[:]),
		SelectedNodeIDs:   selected,
		CommitteeRootHash: committeeRootHash(epoch, hash, selected),
		VerifiedCount:     len(scores),
	}, nil
}

// StaticBeaconProvider is an in-process beacon provider for a configured,
// operator-supplied trusted signer set. It is not a mock beacon: it serves
// explicit beacons and rejects untrusted signers, zero randomness, and bad
// signatures. Production deployments should replace it with a beacon transport
// that supplies the same verified EpochBeacon values.
type StaticBeaconProvider struct {
	trusted map[string]ed25519.PublicKey
	beacons map[uint64]EpochBeacon
}

// NewStaticBeaconProvider constructs a provider from a signerID -> public key
// map and an epoch -> beacon map.
func NewStaticBeaconProvider(trusted map[string]ed25519.PublicKey, beacons map[uint64]EpochBeacon) *StaticBeaconProvider {
	return &StaticBeaconProvider{
		trusted: trusted,
		beacons: beacons,
	}
}

// GetBeacon returns the configured beacon for epochID.
func (p *StaticBeaconProvider) GetBeacon(ctx context.Context, epochID uint64) (EpochBeacon, error) {
	if p == nil {
		return EpochBeacon{}, errors.New("committee election: nil StaticBeaconProvider")
	}
	if err := ctx.Err(); err != nil {
		return EpochBeacon{}, err
	}
	beacon, ok := p.beacons[epochID]
	if !ok {
		return EpochBeacon{}, fmt.Errorf("committee election: no beacon for epoch %d", epochID)
	}
	return beacon, nil
}

// VerifyBeacon enforces a nonzero epoch, nonzero randomness, a trusted signer,
// and a valid Ed25519 signature over the canonical beacon message. Beacons
// with IssuedAtUnix set use the timestamp-bound message format; older beacons
// with zero IssuedAtUnix use the original message format.
func (p *StaticBeaconProvider) VerifyBeacon(beacon EpochBeacon) error {
	if p == nil {
		return errors.New("committee election: nil StaticBeaconProvider")
	}
	return verifySignedBeacon(beacon, p.trusted)
}

// verifySignedBeacon checks the fields and Ed25519 signature shared by the
// static and HTTP beacon providers. Freshness is provider-specific: GetBeacon
// must apply its max-age/future-skew policy before returning a beacon.
func verifySignedBeacon(beacon EpochBeacon, trusted map[string]ed25519.PublicKey) error {
	if beacon.EpochID == 0 {
		return errors.New("committee election: beacon epoch must be nonzero")
	}
	if beacon.SignerID == "" {
		return errors.New("committee election: beacon signer ID is empty")
	}
	pub, ok := trusted[beacon.SignerID]
	if !ok {
		return fmt.Errorf("committee election: untrusted beacon signer %q", beacon.SignerID)
	}
	if len(beacon.Signature) != ed25519.SignatureSize {
		return fmt.Errorf("committee election: beacon signature has length %d, want %d", len(beacon.Signature), ed25519.SignatureSize)
	}
	if isZero32(beacon.Randomness) {
		return errors.New("committee election: beacon randomness is zero")
	}
	msg := beaconMessage(beacon)
	if beacon.IssuedAtUnix != 0 {
		msg = beaconMessageWithTime(beacon)
	}
	if !ed25519.Verify(pub, msg, beacon.Signature) {
		return errors.New("committee election: beacon signature verification failed")
	}
	return nil
}

func beaconMessageWithTime(beacon EpochBeacon) []byte {
	msg := beaconMessage(beacon)
	var issuedAt [8]byte
	binary.BigEndian.PutUint64(issuedAt[:], uint64(beacon.IssuedAtUnix))
	return append(msg, issuedAt[:]...)
}

func beaconHashBytes(beacon EpochBeacon) [32]byte {
	var hash [32]byte
	h := sha256.New()
	var epochBuf [8]byte
	binary.BigEndian.PutUint64(epochBuf[:], beacon.EpochID)
	h.Write(epochBuf[:])
	h.Write(beacon.Randomness[:])
	h.Write([]byte{0})
	h.Write([]byte(beacon.SignerID))
	if beacon.IssuedAtUnix != 0 {
		var issuedAt [8]byte
		binary.BigEndian.PutUint64(issuedAt[:], uint64(beacon.IssuedAtUnix))
		h.Write(issuedAt[:])
	}
	copy(hash[:], h.Sum(nil))
	return hash
}

func electionAlpha(epoch uint64, beaconHash [32]byte, domainTag []byte) []byte {
	alpha := make([]byte, 0, 8+len(beaconHash)+len(domainTag))
	alpha = binary.BigEndian.AppendUint64(alpha, epoch)
	alpha = append(alpha, beaconHash[:]...)
	alpha = append(alpha, domainTag...)
	return alpha
}

func beaconMessage(beacon EpochBeacon) []byte {
	msg := make([]byte, 0, len(beaconDomainPrefix)+8+32+1+len(beacon.SignerID))
	msg = append(msg, beaconDomainPrefix...)
	msg = binary.BigEndian.AppendUint64(msg, beacon.EpochID)
	msg = append(msg, beacon.Randomness[:]...)
	msg = append(msg, 0)
	msg = append(msg, beacon.SignerID...)
	return msg
}

func committeeRootHash(epoch uint64, beaconHash [32]byte, selected []string) string {
	h := sha256.New()
	var epochBuf [8]byte
	binary.BigEndian.PutUint64(epochBuf[:], epoch)
	h.Write(epochBuf[:])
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

func isZero32(value [32]byte) bool {
	for _, b := range value {
		if b != 0 {
			return false
		}
	}
	return true
}

// scoredCandidate is a verified candidate with its 32-byte score (SHA-256 of
// beta || nodeID) and node ID. The selection core operates on these after all
// per-candidate verification has passed.
type scoredCandidate struct {
	nodeID string
	score  [32]byte
}

// selectCommitteeByScores is the pure selection core of ElectCommittee: rank
// the verified candidates by score (bytes.Compare, i.e. the SHA-256 digest as a
// big-endian byte string), break ties by ascending nodeID, take the lowest
// target, and return those IDs re-sorted lexicographically (the runtime's
// final sort.Strings).
//
// It fails closed when target is not positive or when there are fewer valid
// candidates than the target, matching ElectCommittee's pre-checks. The Lean
// oracle in proofs/LeanFormalization/CommitteeElectionOracle.lean models this
// exact order on the flat key scoreBytes ++ idBytes; the differential test
// (internal/hbft/committee_election_lean_differential_test.go, build tag
// lean_diff) compares the two on checked-in vectors and fuzzed cases.
func selectCommitteeByScores(candidates []scoredCandidate, target int) ([]string, error) {
	if target <= 0 {
		return nil, errors.New("committee election: targetSize must be positive")
	}
	if len(candidates) < target {
		return nil, fmt.Errorf("committee election: %d valid candidates for target size %d", len(candidates), target)
	}
	sorted := make([]scoredCandidate, len(candidates))
	copy(sorted, candidates)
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
