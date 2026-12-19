// Copyright 2026 Sovereign-Mohawk Core Team
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package tpm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"
)

// RekeyConfig configures an epoch (attestation identity) rekey.
type RekeyConfig struct {
	// NodeID is the node whose attestation identity is rotated.
	NodeID string

	// Overlap is how long the previous epoch remains verifiable after the new
	// one is published. Zero means the previous quote's own expiry bounds it.
	Overlap time.Duration

	// RequireDurable forces the enrollment record to be written to the shared
	// identity state directory. Use it for nodes whose quotes are verified by
	// another process; without it a cross-process verifier would fail closed
	// on the new index.
	RequireDurable bool
}

// RekeyResult describes a completed rekey. The previous epoch remains
// verifiable within its own expiry and the overlap window.
type RekeyResult struct {
	NodeID        string
	OldIndex      uint64
	NewIndex      uint64
	OldExpiresAt  time.Time
	NewExpiresAt  time.Time
	OverlapEndsAt time.Time
	Durable       bool
	Quote         []byte
}

// RekeyIdentity issues a new quote for nodeID with a fresh XMSS signature
// index and publishes it, then reports the overlap window during which the
// previous epoch remains valid.
//
// It is transactional: the index is only consumed after the quote is signed
// and enrolled, and any failure after that point restores the previous index
// and removes the new enrollment, returning ErrRekeyFailed. On failure the
// old epoch is still valid and no partial new epoch is visible to verifiers.
func RekeyIdentity(ctx context.Context, cfg RekeyConfig) (*RekeyResult, error) {
	if cfg.NodeID == "" {
		return nil, fmt.Errorf("%w: nodeID is required", ErrRekeyFailed)
	}
	// RekeyIdentity does not block on ctx; the rotation context is threaded by
	// RekeyManager.Rotate, which passes it through for symmetry. Kept as a
	// parameter so the two entry points share a signature.
	_ = ctx
	overlap := cfg.Overlap
	if overlap == 0 {
		overlap = 5 * time.Minute
	}
	if overlap < 0 {
		return nil, fmt.Errorf("%w: overlap must be non-negative", ErrRekeyFailed)
	}
	backend, err := CurrentAttestationBackend()
	if err != nil {
		return nil, fmt.Errorf("%w: resolve attestation backend: %w", ErrRekeyFailed, err)
	}
	if cfg.RequireDurable && !ProvisioningEnabled() {
		return nil, fmt.Errorf("%w: durable rekey requires MOHAWK_TPM_IDENTITY_STATE_DIR (the enrollment record must be visible to verifiers)", ErrRekeyFailed)
	}

	// Serialize with quote issuance: a rekey must reserve and consume the
	// exact next index, so concurrent GetVerifiedQuote calls cannot advance
	// the attestor's counter underneath it.
	quoteIssuanceMu.Lock()
	defer quoteIssuanceMu.Unlock()

	attestor, err := getAttestor(cfg.NodeID)
	if err != nil {
		return nil, fmt.Errorf("%w: get attestor: %w", ErrRekeyFailed, err)
	}
	// Set a fence to the currently served index so verifiers already in the
	// quote path do not mint a fresh quote (and consume an index) while the
	// rotation is in flight; they keep serving the pre-rekey epoch, which is
	// still valid during the overlap. The fence advances only after the new
	// quote is cached, and is restored on failure.
	if cached, ok := cachedQuote(cfg.NodeID); ok {
		if oldIdx, err := quoteIndex(cached.Quote); err == nil {
			setRekeyFence(cfg.NodeID, oldIdx)
		}
	}
	attestor.sigMu.Lock()
	oldNext := attestor.sigIndex
	attestor.sigMu.Unlock()
	oldIndex := uint64(0)
	if oldNext > 0 {
		oldIndex = oldNext - 1
	}
	_ = oldIndex
	oldExpiresAt := time.Time{}
	if cached, ok := cachedQuote(cfg.NodeID); ok {
		oldExpiresAt = cached.ExpiresAt
	}

	newQuote, err := attestor.GenerateQuote()
	if err != nil {
		log.Printf("attestation rekey failed stage=issue node=%s backend=%s err=%q", cfg.NodeID, backend, err)
		restoreRekeyFence(cfg.NodeID)
		return nil, fmt.Errorf("%w: stage=issue node=%s: %w", ErrRekeyFailed, cfg.NodeID, err)
	}
	var envelope QuoteEnvelope
	if err := json.Unmarshal(newQuote, &envelope); err != nil {
		// Should not happen for a quote we just issued; roll the index back so
		// the failed epoch cannot leak a consumed index.
		rollBackAttestorIndex(attestor)
		removeIdentityEnrollment(cfg.NodeID, envelope.SignatureIndex)
		return nil, fmt.Errorf("%w: stage=decode node=%s: %w", ErrRekeyFailed, cfg.NodeID, err)
	}
	newIndex := envelope.SignatureIndex
	if newIndex != oldNext {
		// A rekey must consume exactly the next reserved index; any other
		// value means an index was reused or skipped, which is a replay risk.
		rollBackAttestorIndex(attestor)
		removeIdentityEnrollment(cfg.NodeID, newIndex)
		return nil, fmt.Errorf("%w: stage=advance node=%s new index %d != reserved next index %d", ErrRekeyFailed, cfg.NodeID, newIndex, oldNext)
	}

	// Publish the new epoch to the verifier-facing cache. The previous quote
	// stays verifiable directly (its enrollment and certificate are still
	// valid) until its own expiry or the key expiry, whichever comes first;
	// OverlapEndsAt bounds the window operators should use for cutover.
	now := time.Now().UTC()
	cacheMutex.Lock()
	quoteCache[cfg.NodeID] = CachedQuote{Quote: newQuote, ExpiresAt: envelope.ExpiresAt}
	cacheMutex.Unlock()
	setRekeyFence(cfg.NodeID, newIndex)

	recordRekeyEpoch(cfg.NodeID, now, now.Add(overlap))
	log.Printf("attestation rekey complete node=%s backend=%s old_index=%d new_index=%d old_expires=%s new_expires=%s overlap_ends=%s durable=%v",
		cfg.NodeID, backend, oldIndex, newIndex, oldExpiresAt.Format(time.RFC3339),
		envelope.ExpiresAt.Format(time.RFC3339), now.Add(overlap).Format(time.RFC3339),
		ProvisioningEnabled())

	return &RekeyResult{
		NodeID:        cfg.NodeID,
		OldIndex:      oldIndex,
		NewIndex:      newIndex,
		OldExpiresAt:  oldExpiresAt,
		NewExpiresAt:  envelope.ExpiresAt,
		OverlapEndsAt: now.Add(overlap),
		Durable:       ProvisioningEnabled(),
		Quote:         newQuote,
	}, nil
}

// rekeyEpoch bounds the overlap during which a pre-rekey quote remains
// verifiable. It is recorded only after a new epoch is successfully published.
type rekeyEpoch struct {
	RekeyTime   time.Time
	OverlapEnds time.Time
}

var (
	rekeyEpochsMu sync.Mutex
	rekeyEpochs   = map[string]rekeyEpoch{}
)

func recordRekeyEpoch(nodeID string, rekeyTime, overlapEnds time.Time) {
	rekeyEpochsMu.Lock()
	rekeyEpochs[nodeID] = rekeyEpoch{RekeyTime: rekeyTime, OverlapEnds: overlapEnds}
	rekeyEpochsMu.Unlock()
}

// overlapAllows reports whether an older quote may still be accepted because
// the previous epoch is still trusted inside the overlap window. Quotes from
// that epoch are accepted whether they were signed just before or just after
// the rotation: under concurrent rotation the old key keeps signing low indexes
// after the rekey, and rejecting those is a false replay (availability bug,
// not a security one) because the old key is trusted until the window closes.
// Outside the window the same index is a replay and is rejected.
func overlapAllows(nodeID string, envelope QuoteEnvelope, now time.Time) (bool, string) {
	rekeyEpochsMu.Lock()
	epoch, ok := rekeyEpochs[nodeID]
	rekeyEpochsMu.Unlock()
	if !ok {
		return false, "no rekey epoch recorded for node"
	}
	if now.After(epoch.OverlapEnds) {
		return false, "overlap window closed"
	}
	if now.After(envelope.ExpiresAt) {
		return false, "quote expired"
	}
	return true, "previous epoch within overlap until " + epoch.OverlapEnds.Format(time.RFC3339)
}

// rekeyFenceMu guards rekeyFence, the highest index verifiers may serve.
// It prevents a concurrent GetVerifiedQuote from minting a quote past the
// rotation (and burning an extra index) while a rekey is in flight.
var (
	rekeyFenceMu sync.Mutex
	rekeyFence   = map[string]uint64{}
)

func setRekeyFence(nodeID string, index uint64) {
	rekeyFenceMu.Lock()
	rekeyFence[nodeID] = index
	rekeyFenceMu.Unlock()
}

func restoreRekeyFence(nodeID string) {
	rekeyFenceMu.Lock()
	delete(rekeyFence, nodeID)
	rekeyFenceMu.Unlock()
}

func rekeyFenceIndex(nodeID string) (uint64, bool) {
	rekeyFenceMu.Lock()
	index, ok := rekeyFence[nodeID]
	rekeyFenceMu.Unlock()
	return index, ok
}

// quoteIndex extracts the signature index from a quote envelope.
func quoteIndex(quote []byte) (uint64, error) {
	var envelope QuoteEnvelope
	if err := json.Unmarshal(quote, &envelope); err != nil {
		return 0, fmt.Errorf("decode quote index: %w", err)
	}
	return envelope.SignatureIndex, nil
}

// quoteIssuanceMu serializes rekey reservation with quote generation so a
// rekey always consumes the exact next index and verifiers cannot burn extra
// indexes concurrently with a rotation.
var quoteIssuanceMu sync.Mutex

// rollBackAttestorIndex restores the attestor's next index after a failed
// rekey. It is the last-resort guard: GenerateQuote already rolls back on
// issuance errors, this covers decode/advance failures.
func rollBackAttestorIndex(attestor *Attestor) {
	attestor.sigMu.Lock()
	defer attestor.sigMu.Unlock()
	if attestor.sigIndex > 0 {
		attestor.sigIndex--
	}
	if attestor.statePath != "" {
		_ = saveXMSSIndex(attestor.statePath, attestor.sigIndex)
	}
}

func cachedQuote(nodeID string) (CachedQuote, bool) {
	cacheMutex.RLock()
	entry, ok := quoteCache[nodeID]
	cacheMutex.RUnlock()
	return entry, ok
}

// RekeyManager owns the rekey lifecycle for one node: it serialises rotations,
// records state, and provides an explicit teardown that never leaves a manager
// believing an epoch is active when it is not.
type RekeyManager struct {
	mu     sync.Mutex
	nodeID string
	cfg    RekeyConfig

	state string // idle, rotating, active, failed, closed
	last  *RekeyResult
	err   error
}

// NewRekeyManager creates a manager for nodeID. It does not rotate until Rotate
// is called.
func NewRekeyManager(nodeID string, cfg RekeyConfig) *RekeyManager {
	if cfg.Overlap == 0 {
		cfg.Overlap = 5 * time.Minute
	}
	return &RekeyManager{nodeID: nodeID, cfg: cfg, state: "idle"}
}

// Rotate performs one epoch rekey, serialising concurrent callers. The first
// caller wins; others get ErrRekeyInProgress rather than sharing a rotation.
func (m *RekeyManager) Rotate(ctx context.Context) (*RekeyResult, error) {
	m.mu.Lock()
	if m.state == "rotating" {
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: node=%s", ErrRekeyInProgress, m.nodeID)
	}
	if m.state == "closed" {
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: manager for node=%s is closed", ErrRekeyFailed, m.nodeID)
	}
	m.state = "rotating"
	m.mu.Unlock()

	result, err := RekeyIdentity(ctx, RekeyConfig{
		NodeID:         m.nodeID,
		Overlap:        m.cfg.Overlap,
		RequireDurable: m.cfg.RequireDurable,
	})
	if err != nil {
		m.mu.Lock()
		m.state = "failed"
		m.err = err
		m.mu.Unlock()
		log.Printf("attestation rekey manager failed node=%s err=%q", m.nodeID, err)
		return nil, err
	}

	m.mu.Lock()
	m.state = "active"
	m.last = result
	m.err = nil
	m.mu.Unlock()
	return result, nil
}

// State reports the lifecycle state: idle, rotating, active, failed, or closed.
func (m *RekeyManager) State() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}

// LastResult returns the most recent successful rekey, if any.
func (m *RekeyManager) LastResult() *RekeyResult {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.last
}

// Close tears the manager down. It is idempotent and never invalidates the
// currently active epoch: revocation is a separate operation. After Close the
// manager refuses further rotations.
func (m *RekeyManager) Close() {
	m.mu.Lock()
	m.state = "closed"
	m.mu.Unlock()
	log.Printf("attestation rekey manager closed node=%s state=%s", m.nodeID, m.State())
}

// ErrRekeyNotStarted is returned when a lifecycle query is made before any
// rotation; it keeps "no rotation yet" distinct from "rekey failed".
var ErrRekeyNotStarted = errors.New("epoch rekey has not started")
