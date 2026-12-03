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
	"bufio"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Store is the authoritative nonce ledger. Implementations must make Reserve
// atomic: exactly one caller can win a given Key, and every other caller must
// observe ErrReplay. Commit and Release are terminal transitions for the
// existing reservation.
//
// Durability contract: a Reserve must not return success unless the reservation
// is durable enough that a process restart cannot silently forget it. Commit
// and Release must be durable before they return. FileStore satisfies this by
// fsyncing each mutation; MemoryStore is for tests and single-process ephemeral
// use only.
type Store interface {
	Reserve(ctx context.Context, key Key) (Record, error)
	Commit(ctx context.Context, key Key, proofHash [32]byte) (Record, error)
	Release(ctx context.Context, key Key, reason string) (Record, error)
	Lookup(ctx context.Context, key Key) (Record, error)
	Stats() Stats
	Close() error
}

// MemoryStore is an in-process, concurrency-safe Store. It is appropriate for
// tests, local development, and single-process ephemeral deployments. It does
// not survive restart and must not be used as the sole replay protection in a
// multi-process or production deployment.
type MemoryStore struct {
	mu         sync.RWMutex
	records    map[Key]Record
	maxEntries int
	now        func() time.Time
	closed     bool
	reserved   atomic.Uint64
	committed  atomic.Uint64
	released   atomic.Uint64
	replays    atomic.Uint64
	errors     atomic.Uint64
}

type MemoryOption func(*MemoryStore)

// WithMaxEntries bounds the number of ledger entries. Zero means unlimited.
// Eviction is intentionally not implemented: dropping an active record would
// reopen a replay window. A full store fails closed with ErrFull.
func WithMaxEntries(n int) MemoryOption {
	return func(s *MemoryStore) {
		if n < 0 {
			n = 0
		}
		s.maxEntries = n
	}
}

// WithClock replaces the clock used for timestamps (tests only).
func WithClock(now func() time.Time) MemoryOption {
	return func(s *MemoryStore) {
		if now != nil {
			s.now = now
		}
	}
}

// NewMemoryStore returns an empty in-memory store.
func NewMemoryStore(opts ...MemoryOption) *MemoryStore {
	s := &MemoryStore{
		records: make(map[Key]Record),
		now:     time.Now,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Reserve atomically inserts a reserved record. An existing record in any
// state causes ErrReplay; released nonces are deliberately not reusable.
func (s *MemoryStore) Reserve(ctx context.Context, key Key) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	if _, exists := s.records[key]; exists {
		s.replays.Add(1)
		return Record{}, ErrReplay
	}
	if s.maxEntries > 0 && uint64(len(s.records)) >= uint64(s.maxEntries) {
		s.errors.Add(1)
		return Record{}, ErrFull
	}

	now := s.now()
	rec := Record{Key: key, Status: StatusReserved, ReservedAt: now}
	s.records[key] = rec
	s.reserved.Add(1)
	return rec.Clone(), nil
}

// Commit transitions a reserved record to committed. Committing the same proof
// hash twice is idempotent; committing a different proof to the same nonce is a
// replay and is rejected. A committed record cannot be released.
func (s *MemoryStore) Commit(ctx context.Context, key Key, proofHash [32]byte) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if proofHash == ([32]byte{}) {
		return Record{}, errors.New("zknonce: empty proof hash")
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		s.errors.Add(1)
		return Record{}, ErrNotFound
	}
	switch rec.Status {
	case StatusCommitted:
		if rec.ProofHash == proofHash {
			return rec.Clone(), nil
		}
		s.replays.Add(1)
		return Record{}, ErrReplay
	case StatusReleased:
		return Record{}, ErrInvalidState
	case StatusReserved:
		rec.Status = StatusCommitted
		rec.CommittedAt = s.now()
		rec.ProofHash = proofHash
		s.records[key] = rec
		s.committed.Add(1)
		return rec.Clone(), nil
	default:
		return Record{}, ErrInvalidState
	}
}

// Release transitions a reserved record to released. Releasing an already
// released record is idempotent; releasing a committed record is invalid
// because the proof was already accepted.
func (s *MemoryStore) Release(ctx context.Context, key Key, reason string) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if reason == "" {
		return Record{}, errors.New("zknonce: release reason is required")
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		s.errors.Add(1)
		return Record{}, ErrNotFound
	}
	switch rec.Status {
	case StatusReleased:
		return rec.Clone(), nil
	case StatusCommitted:
		return Record{}, ErrInvalidState
	case StatusReserved:
		rec.Status = StatusReleased
		rec.ReleasedAt = s.now()
		rec.Reason = reason
		s.records[key] = rec
		s.released.Add(1)
		return rec.Clone(), nil
	default:
		return Record{}, ErrInvalidState
	}
}

// Lookup returns a copy of the record for a key.
func (s *MemoryStore) Lookup(ctx context.Context, key Key) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		return Record{}, ErrNotFound
	}
	return rec.Clone(), nil
}

// Stats returns a snapshot of store counters and size.
func (s *MemoryStore) Stats() Stats {
	s.mu.RLock()
	size := uint64(len(s.records))
	s.mu.RUnlock()
	return Stats{
		Reserved:  s.reserved.Load(),
		Committed: s.committed.Load(),
		Released:  s.released.Load(),
		Replays:   s.replays.Load(),
		Errors:    s.errors.Load(),
		Size:      size,
	}
}

// Close rejects subsequent operations. The in-memory data is discarded.
func (s *MemoryStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return nil
}

// fileRecord is the append-only on-disk representation. Hex keeps the ledger
// portable and avoids JSON array/byte ambiguity.
type fileRecord struct {
	V           int       `json:"v"`
	Key         fileKey   `json:"key"`
	Status      Status    `json:"status"`
	ReservedAt  time.Time `json:"reserved_at"`
	CommittedAt time.Time `json:"committed_at,omitempty"`
	ReleasedAt  time.Time `json:"released_at,omitempty"`
	ProofHash   string    `json:"proof_hash,omitempty"`
	Reason      string    `json:"reason,omitempty"`
}

type fileKey struct {
	ClientID string `json:"client_id"`
	Epoch    uint64 `json:"epoch"`
	Nonce    string `json:"nonce"`
}

// FileStore is a durable, append-only, single-writer Store. Each mutation is
// appended and fsynced before the in-memory view is updated, so a successful
// Reserve/Commit/Release survives a process restart. A malformed or
// out-of-order log fails closed at open rather than guessing.
//
// FileStore is not a multi-host consensus store. It protects one writer process
// on one host. Multi-host deployments must use an external linearizable store
// (see docs/ZK_NONCE_LIFECYCLE_POLICY.md); two FileStore instances with
// different views can both accept the same nonce.
type FileStore struct {
	mu         sync.RWMutex
	path       string
	f          *os.File
	records    map[Key]Record
	now        func() time.Time
	closed     bool
	failed     bool
	maxEntries int
	reserved   atomic.Uint64
	committed  atomic.Uint64
	released   atomic.Uint64
	replays    atomic.Uint64
	errors     atomic.Uint64
}

// FileOption configures a FileStore.
type FileOption func(*FileStore)

// WithFileMaxEntries bounds the number of ledger entries. Zero means unlimited.
// Eviction is not implemented; a full store fails closed with ErrFull.
func WithFileMaxEntries(n int) FileOption {
	return func(s *FileStore) {
		if n < 0 {
			n = 0
		}
		s.maxEntries = n
	}
}

// WithFileClock replaces the clock used for timestamps (tests only).
func WithFileClock(now func() time.Time) FileOption {
	return func(s *FileStore) {
		if now != nil {
			s.now = now
		}
	}
}

// OpenFileStore opens (creating if necessary) the append-only ledger at path.
// The file is created with 0600 permissions. Existing entries are loaded and
// validated; a corrupt log fails closed.
func OpenFileStore(path string, opts ...FileOption) (*FileStore, error) {
	if path == "" {
		return nil, errors.New("zknonce: empty store path")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("zknonce: create store directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("zknonce: open store: %w", err)
	}
	s := &FileStore{
		path:       path,
		f:          f,
		records:    make(map[Key]Record),
		now:        time.Now,
		maxEntries: 0,
	}
	for _, opt := range opts {
		opt(s)
	}
	if err := s.load(); err != nil {
		f.Close()
		return nil, err
	}
	return s, nil
}

func (s *FileStore) load() error {
	if _, err := s.f.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("zknonce: seek store: %w", err)
	}
	scanner := bufio.NewScanner(s.f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	var reserved, committed, released uint64
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var fr fileRecord
		if err := json.Unmarshal(line, &fr); err != nil {
			return fmt.Errorf("zknonce: corrupt store line %d: %w", lineNo, err)
		}
		switch fr.Status {
		case StatusReserved:
			reserved++
		case StatusCommitted:
			committed++
		case StatusReleased:
			released++
		}
		rec, err := fr.toRecord()
		if err != nil {
			return fmt.Errorf("zknonce: corrupt store line %d: %w", lineNo, err)
		}
		if err := s.apply(rec); err != nil {
			return fmt.Errorf("zknonce: invalid store log at line %d: %w", lineNo, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("zknonce: read store: %w", err)
	}
	s.reserved.Store(reserved)
	s.committed.Store(committed)
	s.released.Store(released)
	return nil
}

// apply validates and inserts a log entry in order. It is used both by the
// loader and (after a successful append/sync) by the live store.
func (s *FileStore) apply(rec Record) error {
	existing, ok := s.records[rec.Key]
	if !ok {
		if rec.Status != StatusReserved {
			return fmt.Errorf("entry for %s/%d/%s is not reserved", rec.Key.ClientID, rec.Key.Epoch, rec.Key.Nonce)
		}
		s.records[rec.Key] = rec
		return nil
	}
	switch rec.Status {
	case StatusReserved:
		return fmt.Errorf("duplicate reserve for %s/%d/%s", rec.Key.ClientID, rec.Key.Epoch, rec.Key.Nonce)
	case StatusCommitted:
		if existing.Status != StatusReserved {
			return fmt.Errorf("invalid commit transition for %s/%d/%s", rec.Key.ClientID, rec.Key.Epoch, rec.Key.Nonce)
		}
		rec.ReservedAt = existing.ReservedAt
		s.records[rec.Key] = rec
		return nil
	case StatusReleased:
		if existing.Status != StatusReserved && existing.Status != StatusReleased {
			return fmt.Errorf("invalid release transition for %s/%d/%s", rec.Key.ClientID, rec.Key.Epoch, rec.Key.Nonce)
		}
		rec.ReservedAt = existing.ReservedAt
		s.records[rec.Key] = rec
		return nil
	default:
		return fmt.Errorf("unknown status %q", rec.Status)
	}
}

func (fr *fileRecord) toRecord() (Record, error) {
	rawNonce, err := hex.DecodeString(fr.Key.Nonce)
	if err != nil || len(rawNonce) != NonceSize {
		return Record{}, errors.New("invalid nonce encoding")
	}
	var nonce Nonce
	copy(nonce[:], rawNonce)
	key := Key{ClientID: fr.Key.ClientID, Epoch: fr.Key.Epoch, Nonce: nonce}
	if err := key.Valid(); err != nil {
		return Record{}, err
	}
	rec := Record{
		Key:         key,
		Status:      fr.Status,
		ReservedAt:  fr.ReservedAt,
		CommittedAt: fr.CommittedAt,
		ReleasedAt:  fr.ReleasedAt,
		Reason:      fr.Reason,
	}
	switch fr.Status {
	case StatusReserved:
		if fr.ReservedAt.IsZero() {
			return Record{}, errors.New("missing reserved_at")
		}
		if fr.ProofHash != "" {
			return Record{}, errors.New("reserved entry carries a proof hash")
		}
	case StatusCommitted:
		if fr.CommittedAt.IsZero() {
			return Record{}, errors.New("missing committed_at")
		}
		if fr.ProofHash == "" {
			return Record{}, errors.New("missing proof_hash")
		}
		rawHash, err := hex.DecodeString(fr.ProofHash)
		if err != nil || len(rawHash) != 32 {
			return Record{}, errors.New("invalid proof_hash")
		}
		copy(rec.ProofHash[:], rawHash)
	case StatusReleased:
		if fr.ReleasedAt.IsZero() {
			return Record{}, errors.New("missing released_at")
		}
		if fr.Reason == "" {
			return Record{}, errors.New("missing release reason")
		}
	default:
		return Record{}, fmt.Errorf("unknown status %q", fr.Status)
	}
	return rec, nil
}

func (r Record) marshalFile() (fileRecord, error) {
	fr := fileRecord{
		V:           1,
		Status:      r.Status,
		ReservedAt:  r.ReservedAt,
		CommittedAt: r.CommittedAt,
		ReleasedAt:  r.ReleasedAt,
		Reason:      r.Reason,
	}
	fr.Key.ClientID = r.Key.ClientID
	fr.Key.Epoch = r.Key.Epoch
	fr.Key.Nonce = hex.EncodeToString(r.Key.Nonce[:])
	if r.Status == StatusCommitted {
		fr.ProofHash = hex.EncodeToString(r.ProofHash[:])
	}
	return fr, nil
}

func (s *FileStore) appendLocked(fr fileRecord) error {
	if s.closed || s.failed {
		return ErrStore
	}
	line, err := json.Marshal(fr)
	if err != nil {
		s.failed = true
		s.errors.Add(1)
		return fmt.Errorf("%w: marshal: %v", ErrStore, err)
	}
	line = append(line, '\n')
	if _, err := s.f.Write(line); err != nil {
		s.failed = true
		s.errors.Add(1)
		return fmt.Errorf("%w: write: %v", ErrStore, err)
	}
	if err := s.f.Sync(); err != nil {
		s.failed = true
		s.errors.Add(1)
		return fmt.Errorf("%w: sync: %v", ErrStore, err)
	}
	return nil
}

// Reserve atomically inserts a durable reserved record.
func (s *FileStore) Reserve(ctx context.Context, key Key) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.failed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	if _, exists := s.records[key]; exists {
		s.replays.Add(1)
		return Record{}, ErrReplay
	}
	if s.maxEntries > 0 && uint64(len(s.records)) >= uint64(s.maxEntries) {
		s.errors.Add(1)
		return Record{}, ErrFull
	}

	now := s.now()
	fr := fileRecord{V: 1, Status: StatusReserved, ReservedAt: now}
	fr.Key.ClientID = key.ClientID
	fr.Key.Epoch = key.Epoch
	fr.Key.Nonce = hex.EncodeToString(key.Nonce[:])
	if err := s.appendLocked(fr); err != nil {
		return Record{}, err
	}
	rec := Record{Key: key, Status: StatusReserved, ReservedAt: now}
	s.records[key] = rec
	s.reserved.Add(1)
	return rec.Clone(), nil
}

// Commit durably transitions a reserved record to committed.
func (s *FileStore) Commit(ctx context.Context, key Key, proofHash [32]byte) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if proofHash == ([32]byte{}) {
		return Record{}, errors.New("zknonce: empty proof hash")
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.failed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		s.errors.Add(1)
		return Record{}, ErrNotFound
	}
	switch rec.Status {
	case StatusCommitted:
		if rec.ProofHash == proofHash {
			return rec.Clone(), nil
		}
		s.replays.Add(1)
		return Record{}, ErrReplay
	case StatusReleased:
		return Record{}, ErrInvalidState
	case StatusReserved:
		rec.Status = StatusCommitted
		rec.CommittedAt = s.now()
		rec.ProofHash = proofHash
		fr, err := rec.marshalFile()
		if err != nil {
			s.failed = true
			s.errors.Add(1)
			return Record{}, fmt.Errorf("%w: marshal: %v", ErrStore, err)
		}
		if err := s.appendLocked(fr); err != nil {
			return Record{}, err
		}
		s.records[key] = rec
		s.committed.Add(1)
		return rec.Clone(), nil
	default:
		return Record{}, ErrInvalidState
	}
}

// Release durably transitions a reserved record to released.
func (s *FileStore) Release(ctx context.Context, key Key, reason string) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if reason == "" {
		return Record{}, errors.New("zknonce: release reason is required")
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.failed {
		s.errors.Add(1)
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		s.errors.Add(1)
		return Record{}, ErrNotFound
	}
	switch rec.Status {
	case StatusReleased:
		return rec.Clone(), nil
	case StatusCommitted:
		return Record{}, ErrInvalidState
	case StatusReserved:
		rec.Status = StatusReleased
		rec.ReleasedAt = s.now()
		rec.Reason = reason
		fr, err := rec.marshalFile()
		if err != nil {
			s.failed = true
			s.errors.Add(1)
			return Record{}, fmt.Errorf("%w: marshal: %v", ErrStore, err)
		}
		if err := s.appendLocked(fr); err != nil {
			return Record{}, err
		}
		s.records[key] = rec
		s.released.Add(1)
		return rec.Clone(), nil
	default:
		return Record{}, ErrInvalidState
	}
}

// Lookup returns a copy of the record for a key.
func (s *FileStore) Lookup(ctx context.Context, key Key) (Record, error) {
	if err := key.Valid(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	if err := ctx.Err(); err != nil {
		s.errors.Add(1)
		return Record{}, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed || s.failed {
		return Record{}, ErrStore
	}
	rec, ok := s.records[key]
	if !ok {
		return Record{}, ErrNotFound
	}
	return rec.Clone(), nil
}

// Stats returns a snapshot of store counters and size.
func (s *FileStore) Stats() Stats {
	s.mu.RLock()
	size := uint64(len(s.records))
	s.mu.RUnlock()
	return Stats{
		Reserved:  s.reserved.Load(),
		Committed: s.committed.Load(),
		Released:  s.released.Load(),
		Replays:   s.replays.Load(),
		Errors:    s.errors.Load(),
		Size:      size,
	}
}

// Close closes the log. Subsequent operations fail with ErrStore.
func (s *FileStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	if s.f != nil {
		return s.f.Close()
	}
	return nil
}

// Ensure errors.Is works against the sentinels even when wrapped.
var _ = errors.Is
