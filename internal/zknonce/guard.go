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

package zknonce

import (
	"context"
	"errors"
	"sync"
)

var (
	errEmptyProofHash = errors.New("zknonce: empty proof hash")
	errEmptyReason    = errors.New("zknonce: release reason is required")
)

// Guard owns the reserve/commit/reject lifecycle for one nonce attempt. The
// caller must Begin before verification and either Commit after the proof is
// accepted or Release after a definitive failure. A forgotten reservation stays
// in the ledger and blocks replay; that is deliberate fail-closed behavior.
type Guard struct {
	store Store
}

// NewGuard returns a Guard backed by store.
func NewGuard(store Store) *Guard {
	return &Guard{store: store}
}

// Token is a single reservation. It is safe for sequential use; Commit and
// Release are single-shot per token.
type Token struct {
	guard  *Guard
	key    Key
	record Record
	done   bool
	mu     sync.Mutex
}

// Begin reserves nonce for clientID/epoch. The client ID must come from the
// authenticated session. The returned token must be committed or released;
// retaining it without either leaves a reservation that blocks replay.
func (g *Guard) Begin(ctx context.Context, clientID string, epoch uint64, nonce Nonce) (*Token, error) {
	key := Key{ClientID: clientID, Epoch: epoch, Nonce: nonce}
	if err := key.Valid(); err != nil {
		return nil, err
	}
	rec, err := g.store.Reserve(ctx, key)
	if err != nil {
		return nil, err
	}
	return &Token{guard: g, key: key, record: rec}, nil
}

// Commit marks the nonce as accepted and binds proofHash (typically SHA-256 of
// the encoded proof) to it. It fails if the nonce was already committed with a
// different hash, was released, or the store is unavailable.
func (t *Token) Commit(ctx context.Context, proofHash [32]byte) error {
	if proofHash == ([32]byte{}) {
		return errEmptyProofHash
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.done {
		if t.record.Status == StatusCommitted && t.record.ProofHash == proofHash {
			return nil
		}
		return ErrInvalidState
	}
	rec, err := t.guard.store.Commit(ctx, t.key, proofHash)
	if err != nil {
		return err
	}
	t.record = rec
	t.done = true
	return nil
}

// Release marks the nonce as released after a definitive failure. It is
// idempotent if already released, and invalid after commit. A released nonce is
// not reusable; the caller must mint a fresh nonce for a retry.
func (t *Token) Release(ctx context.Context, reason string) error {
	if reason == "" {
		return errEmptyReason
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.done {
		// A released token is idempotent. Commit takes the same lock and is
		// the only path that can set done with a committed record.
		if t.record.Status == StatusReleased {
			return nil
		}
		return ErrInvalidState
	}
	rec, err := t.guard.store.Release(ctx, t.key, reason)
	if err != nil {
		return err
	}
	t.record = rec
	t.done = true
	return nil
}

// Key returns the reservation key.
func (t *Token) Key() Key { return t.key }

// Record returns a copy of the token's current record.
func (t *Token) Record() Record {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.record.Clone()
}

// Stats delegates to the underlying store.
func (g *Guard) Stats() Stats { return g.store.Stats() }
