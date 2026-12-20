// Copyright 2026 Sovereign-Mohawk Core Team
// Licensed under the Apache License, Version 2.0
//
// Per-node identity binding for committee-bounded federation tiers.
//
// Why this exists
// ---------------
// A committee election selects NodeIDs; aggregation must only consume
// gradients submitted by those NodeIDs, and each NodeID must contribute at
// most one gradient per round. Neither property follows from the election
// alone:
//
//   - SourceNodeID is a claim inside the gradient message, not a proof of key
//     possession. Without a signature, any peer can label a gradient with an
//     elected NodeID it does not control, or submit several gradients under
//     one NodeID, inflating that identity's weight in the tier aggregate.
//   - A candidate pool can also be padded at enrollment. This package does
//     not implement TPM/stake admission: docs/COMMITTEE_SECURITY_ASSUMPTIONS.md
//     §2 records that as an explicit deployment assumption. What this file
//     does is make the transport-side identity binding enforceable and
//     fail-closed: every node has a pinned Ed25519 signing key, no public key
//     may be shared by two NodeIDs, and every gradient is signed over
//     (round, NodeID, gradient ID, dimension and the exact vector bits).
//
// A committee-bounded tier is constructed with a NodeKeyRegistry. Without one
// the constructor fails closed instead of aggregating unauthenticated input.
// A NodeID that is not in the registry, a gradient with no/missing/invalid
// signature, and a NodeID that equivocates (two different vectors in one
// round) are all excluded from the aggregate; if the survivors cannot meet
// quorum the round is skipped. Nothing falls back to an unelected or
// unauthenticated set.

package federation

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math"
	"sort"
	"strings"
)

const gradientSigningDomain = "sovereign-mohawk/federation-gradient/v1"

// NodeKeyRegistry pins the Ed25519 signing key of every federated node.
type NodeKeyRegistry struct {
	keys map[string]ed25519.PublicKey
}

// NewNodeKeyRegistry builds a registry from nodeID -> public key.
//
// It rejects empty IDs, malformed keys, and any public key shared by two
// NodeIDs: a shared key lets one entity vote as several identities (a Sybil
// vector) and lets two parties equivocate under one identity.
func NewNodeKeyRegistry(keys map[string]ed25519.PublicKey) (*NodeKeyRegistry, error) {
	if len(keys) == 0 {
		return nil, errors.New("federation: node key registry is empty")
	}
	out := make(map[string]ed25519.PublicKey, len(keys))
	owner := make(map[string]string, len(keys))
	for nodeID, pub := range keys {
		if strings.TrimSpace(nodeID) == "" {
			return nil, errors.New("federation: node key registry has an empty NodeID")
		}
		if len(pub) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("federation: node %q has %d-byte public key, want %d", nodeID, len(pub), ed25519.PublicKeySize)
		}
		keyID := string(pub)
		if other, exists := owner[keyID]; exists {
			return nil, fmt.Errorf("federation: public key shared by NodeIDs %q and %q; one key per identity is required", other, nodeID)
		}
		owner[keyID] = nodeID
		out[nodeID] = append(ed25519.PublicKey(nil), pub...)
	}
	return &NodeKeyRegistry{keys: out}, nil
}

// Lookup returns the pinned public key for nodeID.
func (r *NodeKeyRegistry) Lookup(nodeID string) (ed25519.PublicKey, bool) {
	if r == nil {
		return nil, false
	}
	pub, ok := r.keys[nodeID]
	return pub, ok
}

// Len returns the number of pinned identities.
func (r *NodeKeyRegistry) Len() int {
	if r == nil {
		return 0
	}
	return len(r.keys)
}

// gradientSigningMessage canonicalizes everything a signature must cover.
// Floats are encoded as raw bit patterns (not decimal text) so -0, NaN
// payloads and precision cannot be reinterpreted between signer and verifier.
func gradientSigningMessage(g *GradientMessage) []byte {
	h := sha256.New()
	h.Write([]byte(gradientSigningDomain))
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], g.AggregationRound)
	h.Write(buf[:])
	writeSigningString(h, g.SourceNodeID)
	writeSigningString(h, g.GradientID)
	var dim [4]byte
	binary.BigEndian.PutUint32(dim[:], uint32(len(g.GradientData)))
	h.Write(dim[:])
	h.Write([]byte{0}) // separator between header and vector
	for _, v := range g.GradientData {
		binary.BigEndian.PutUint64(buf[:], math.Float64bits(v))
		h.Write(buf[:])
	}
	return h.Sum(nil)
}

func writeSigningString(h hash.Hash, s string) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(s)))
	h.Write(lenBuf[:])
	h.Write([]byte(s))
}

// VerifyGradient checks the pinned key, the signature, and dimension
// consistency. A missing signature, an unknown NodeID, or a tampered vector
// is an error; callers must exclude the node (and skip the round when the
// survivors cannot meet quorum) rather than accept the gradient.
func (r *NodeKeyRegistry) VerifyGradient(g *GradientMessage) error {
	if r == nil {
		return errors.New("federation: nil node key registry")
	}
	if g == nil {
		return errors.New("federation: nil gradient")
	}
	if g.SourceNodeID == "" {
		return errors.New("federation: gradient has empty SourceNodeID")
	}
	pub, ok := r.keys[g.SourceNodeID]
	if !ok {
		return fmt.Errorf("federation: no pinned signing key for node %q", g.SourceNodeID)
	}
	if len(g.NodeSignature) != ed25519.SignatureSize {
		return fmt.Errorf("federation: node %q gradient has %d-byte signature, want %d (unsigned gradients are not accepted by committee-bounded tiers)", g.SourceNodeID, len(g.NodeSignature), ed25519.SignatureSize)
	}
	if g.DimensionCount <= 0 || len(g.GradientData) != g.DimensionCount {
		return fmt.Errorf("federation: node %q gradient dimension count %d does not match %d components", g.SourceNodeID, g.DimensionCount, len(g.GradientData))
	}
	if !ed25519.Verify(pub, gradientSigningMessage(g), g.NodeSignature) {
		return fmt.Errorf("federation: invalid signature for node %q", g.SourceNodeID)
	}
	return nil
}

// RoundResolution is the outcome of authenticating one buffered round.
type RoundResolution struct {
	// Participating holds one authenticated gradient per NodeID, ordered by
	// NodeID so the aggregate is deterministic regardless of arrival order.
	Participating []*GradientMessage
	// Excluded maps NodeID to the reason it was dropped (invalid signature,
	// equivocation, unpinned key). Excluded nodes never contribute.
	Excluded map[string]string
	// DuplicateCount counts extra gradients from a NodeID that agreed with
	// the kept one (harmless repeats, e.g. a retransmission).
	DuplicateCount int
}

// ResolveRound authenticates every gradient in a round and reduces it to one
// verified gradient per NodeID. Equivocation (a NodeID submitting two
// different vectors in one round) excludes the whole NodeID: dropping only
// one of the two would let the submitter choose which value counts. A
// byte-identical repeat is deduplicated and counted. If any gradient cannot
// be authenticated, its NodeID is excluded; the caller decides whether the
// remaining set still meets quorum.
func (r *NodeKeyRegistry) ResolveRound(gradients []*GradientMessage) (RoundResolution, error) {
	if r == nil {
		return RoundResolution{}, errors.New("federation: nil node key registry")
	}
	res := RoundResolution{Excluded: make(map[string]string)}
	groupByNode := make(map[string][]*GradientMessage, len(gradients))
	for _, g := range gradients {
		if g == nil {
			continue
		}
		groupByNode[g.SourceNodeID] = append(groupByNode[g.SourceNodeID], g)
	}
	nodes := make([]string, 0, len(groupByNode))
	for id := range groupByNode {
		nodes = append(nodes, id)
	}
	sort.Strings(nodes)

	kept := make([]*GradientMessage, 0, len(nodes))
	for _, id := range nodes {
		group := groupByNode[id]
		verified := make([]*GradientMessage, 0, len(group))
		invalid := false
		for _, g := range group {
			if err := r.VerifyGradient(g); err != nil {
				res.Excluded[id] = err.Error()
				invalid = true
				break
			}
			verified = append(verified, g)
		}
		if invalid {
			continue
		}
		keep := verified[0]
		keepFP := gradientFingerprint(keep)
		conflict := false
		for _, g := range verified[1:] {
			if gradientFingerprint(g) != keepFP {
				conflict = true
				break
			}
		}
		if conflict {
			res.Excluded[id] = "equivocation: node submitted different gradients in one round"
			continue
		}
		res.DuplicateCount += len(verified) - 1
		kept = append(kept, keep)
	}
	sort.SliceStable(kept, func(i, j int) bool { return kept[i].SourceNodeID < kept[j].SourceNodeID })
	res.Participating = kept
	return res, nil
}

// gradientFingerprint identifies a gradient's authenticated content.
func gradientFingerprint(g *GradientMessage) string {
	sum := sha256.Sum256(gradientSigningMessage(g))
	return hex.EncodeToString(sum[:])
}
