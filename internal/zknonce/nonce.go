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

// Package zknonce implements per-client nonce lifecycle and replay protection
// for the seeded weight-update proof path.
//
// The circuit proves a statement about a supplied RoundNonce; it does not prove
// that the nonce was unused. This package is the operational control: an
// authoritative, durable reservation ledger that admits each
// (client, epoch, nonce) at most once and binds a committed nonce to the proof
// hash that was accepted.
//
// State machine:
//
//	Reserve -> Commit (accepted)   [terminal]
//	Reserve -> Release (definitive failure) [terminal for this nonce]
//
// A released nonce is not reusable: a retry must mint a fresh nonce and produce
// a fresh proof. That is required by the construction, not just policy: the
// seeded circuit derives its noise from RoundNonce, so reusing the nonce would
// reuse the same noise and proof. See docs/ZK_NONCE_LIFECYCLE_POLICY.md.
//
// Scope and non-goals:
//   - Protects against replay of an already-accepted (client, nonce) pair by a
//     host that shares the ledger's view.
//   - Does not provide uniqueness across hosts that do not share a linearizable
//     ledger. FileStore is single-writer/single-host; production multi-host
//     deployment requires an external linearizable store (see the policy).
//   - Does not protect against a compromised ledger operator or a client that
//     forges its client ID. Client identity must come from authentication.
//   - Does not replace the proof's freshness statement; the nonce remains an
//     input to the seeded noise derivation.
package zknonce

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"
)

const (
	// NonceSize is the nonce width in bytes. 128 bits is sufficient for
	// per-client, per-epoch uniqueness at any realistic round count and keeps
	// the value comfortably below the BN254 scalar modulus.
	NonceSize = 16
)

// Nonce is a 128-bit client round nonce. The zero nonce is invalid: the seeded
// circuit rejects a zero RoundNonce.
type Nonce [NonceSize]byte

// String returns the lowercase hexadecimal encoding, for logs and tests only.
// Never log a nonce that is also a proof bearer outside the authorized audit
// path; the ledger key is not a secret, but minimizing exposure is cheap.
func (n Nonce) String() string {
	return hex.EncodeToString(n[:])
}

// Key identifies a nonce reservation. ClientID must come from the authenticated
// session, not from the proof envelope.
type Key struct {
	ClientID string
	Epoch    uint64
	Nonce    Nonce
}

// Valid reports whether the key is well-formed. It does not check uniqueness;
// the store owns that.
func (k Key) Valid() error {
	if k.ClientID == "" || k.ClientID != strings.TrimSpace(k.ClientID) {
		return errors.New("zknonce: client_id must be non-empty and free of leading/trailing whitespace")
	}
	if len(k.ClientID) > 256 {
		return fmt.Errorf("zknonce: client_id length %d exceeds 256", len(k.ClientID))
	}
	if strings.ContainsAny(k.ClientID, "\x00\r\n\t") {
		return errors.New("zknonce: client_id contains control characters")
	}
	if k.Nonce == (Nonce{}) {
		return errors.New("zknonce: zero nonce is invalid")
	}
	return nil
}

// Status is the lifecycle state of a nonce reservation.
type Status string

const (
	StatusReserved  Status = "reserved"
	StatusCommitted Status = "committed"
	StatusReleased  Status = "released"
)

// Record is the ledger entry for a Key. Callers must treat it as immutable;
// Clone returns a copy safe to retain.
type Record struct {
	Key         Key
	Status      Status
	ReservedAt  time.Time
	CommittedAt time.Time
	ReleasedAt  time.Time
	ProofHash   [32]byte
	Reason      string
}

// Clone returns a deep copy of the record.
func (r Record) Clone() Record {
	c := r
	c.Key.Nonce = r.Key.Nonce
	return c
}

// Stats is a snapshot of store activity. Counters are monotonic; Size is the
// current number of ledger entries.
type Stats struct {
	Reserved  uint64
	Committed uint64
	Released  uint64
	Replays   uint64
	Errors    uint64
	Size      uint64
}

var (
	// ErrReplay means the key already has a ledger entry. It covers reserved,
	// committed, and released nonces: a released nonce is not reusable.
	ErrReplay = errors.New("zknonce: nonce already reserved or committed")
	// ErrNotFound means the key has no ledger entry.
	ErrNotFound = errors.New("zknonce: nonce not found")
	// ErrInvalidState means the requested transition is not allowed, e.g.
	// releasing a committed proof or committing a released nonce.
	ErrInvalidState = errors.New("zknonce: invalid state transition")
	// ErrStore means the store is unavailable, closed, or failed an I/O operation.
	ErrStore = errors.New("zknonce: nonce store error")
	// ErrFull means a bounded store has no free entries.
	ErrFull = errors.New("zknonce: nonce store full")
)

// Generate returns a random nonce read from r. A nil reader uses
// crypto/rand.Reader. It rejects an all-zero result and bounds the retries so a
// broken deterministic source cannot loop forever.
func Generate(r io.Reader) (Nonce, error) {
	if r == nil {
		r = rand.Reader
	}
	for i := 0; i < 256; i++ {
		var n Nonce
		if _, err := io.ReadFull(r, n[:]); err != nil {
			return Nonce{}, fmt.Errorf("zknonce: generate nonce: %w", err)
		}
		if n != (Nonce{}) {
			return n, nil
		}
	}
	return Nonce{}, errors.New("zknonce: nonce generation produced only zero values")
}

// NonceFromField converts a BN254 field element (the seeded RoundNonce) to a
// Nonce. It rejects nil, zero, negative, and values that do not fit in 128
// bits. The circuit accepts any nonzero field element; this package's 128-bit
// nonce is a strict subset, which keeps the ledger key compact and collision
// analysis simple.
func NonceFromField(v *big.Int) (Nonce, error) {
	if v == nil {
		return Nonce{}, errors.New("zknonce: nil nonce field")
	}
	if v.Sign() <= 0 {
		return Nonce{}, errors.New("zknonce: nonce must be positive")
	}
	if v.BitLen() > NonceSize*8 {
		return Nonce{}, fmt.Errorf("zknonce: nonce field has %d bits, want <= %d", v.BitLen(), NonceSize*8)
	}
	var n Nonce
	copy(n[:], v.FillBytes(n[:]))
	return n, nil
}

// FieldFromNonce converts a Nonce to a canonical positive field element for
// the seeded proof envelope.
func FieldFromNonce(n Nonce) *big.Int {
	b := make([]byte, NonceSize)
	copy(b, n[:])
	return new(big.Int).SetBytes(b)
}
