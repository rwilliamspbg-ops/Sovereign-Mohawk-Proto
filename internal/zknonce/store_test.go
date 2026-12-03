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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func testKey(client string, epoch uint64, b byte) Key {
	return Key{ClientID: client, Epoch: epoch, Nonce: nonceByte(b)}
}

func TestMemoryStoreLifecycle(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	key := testKey("node-1", 1, 0x11)

	rec, err := s.Reserve(ctx, key)
	if err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if rec.Status != StatusReserved {
		t.Fatalf("status = %s, want reserved", rec.Status)
	}
	got, err := s.Lookup(ctx, key)
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if got.Status != StatusReserved {
		t.Fatalf("lookup status = %s", got.Status)
	}

	hash := sha256.Sum256([]byte("proof-1"))
	committed, err := s.Commit(ctx, key, hash)
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if committed.Status != StatusCommitted || committed.ProofHash != hash {
		t.Fatalf("commit record = %+v", committed)
	}
	again, err := s.Commit(ctx, key, hash)
	if err != nil {
		t.Fatalf("idempotent Commit: %v", err)
	}
	if again.ProofHash != hash {
		t.Fatalf("idempotent commit changed proof hash")
	}
	if _, err := s.Commit(ctx, key, sha256.Sum256([]byte("proof-2"))); !errors.Is(err, ErrReplay) {
		t.Fatalf("different proof hash: got %v, want ErrReplay", err)
	}
	if _, err := s.Release(ctx, key, "too late"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("release committed: got %v, want ErrInvalidState", err)
	}
}

func TestMemoryStoreReleaseIsTerminalForNonce(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	key := testKey("node-2", 2, 0x22)

	if _, err := s.Reserve(ctx, key); err != nil {
		t.Fatalf("Reserve: %v", err)
	}
	if _, err := s.Release(ctx, key, "invalid proof"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := s.Reserve(ctx, key); !errors.Is(err, ErrReplay) {
		t.Fatalf("reuse after release: got %v, want ErrReplay", err)
	}
	if _, err := s.Release(ctx, key, "again"); err != nil {
		t.Fatalf("idempotent Release: %v", err)
	}
}

func TestMemoryStoreReplayConcurrent(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	key := testKey("node-3", 3, 0x33)

	const goroutines = 100
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := s.Reserve(ctx, key)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)

	ok, replay := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrReplay):
			replay++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if ok != 1 || replay != goroutines-1 {
		t.Fatalf("winners=%d replays=%d, want 1/%d", ok, replay, goroutines-1)
	}
	if st := s.Stats(); st.Reserved != 1 || st.Replays != goroutines-1 {
		t.Fatalf("stats = %+v", st)
	}
}

func TestMemoryStoreMaxEntries(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore(WithMaxEntries(2))
	for _, b := range []byte{1, 2} {
		if _, err := s.Reserve(ctx, testKey("c", 1, b)); err != nil {
			t.Fatalf("Reserve %d: %v", b, err)
		}
	}
	if _, err := s.Reserve(ctx, testKey("c", 1, 3)); !errors.Is(err, ErrFull) {
		t.Fatalf("third reserve: got %v, want ErrFull", err)
	}
}

func TestMemoryStoreRejectsInvalid(t *testing.T) {
	ctx := context.Background()
	s := NewMemoryStore()
	if _, err := s.Reserve(ctx, Key{ClientID: "c", Epoch: 1}); err == nil {
		t.Fatal("zero nonce accepted")
	}
	if _, err := s.Reserve(ctx, Key{Epoch: 1, Nonce: nonceByte(1)}); err == nil {
		t.Fatal("empty client accepted")
	}
	key := testKey("c", 1, 4)
	if _, err := s.Reserve(ctx, key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Commit(ctx, key, [32]byte{}); err == nil {
		t.Fatal("empty proof hash accepted")
	}
	if _, err := s.Release(ctx, key, ""); err == nil {
		t.Fatal("empty release reason accepted")
	}
}

func TestFileStorePersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nonce.log")
	ctx := context.Background()

	s, err := OpenFileStore(path)
	if err != nil {
		t.Fatalf("OpenFileStore: %v", err)
	}
	committedKey := testKey("node-a", 1, 0xaa)
	releasedKey := testKey("node-b", 1, 0xbb)
	if _, err := s.Reserve(ctx, committedKey); err != nil {
		t.Fatalf("Reserve committed: %v", err)
	}
	hash := sha256.Sum256([]byte("seeded-proof"))
	if _, err := s.Commit(ctx, committedKey, hash); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := s.Reserve(ctx, releasedKey); err != nil {
		t.Fatalf("Reserve released: %v", err)
	}
	if _, err := s.Release(ctx, releasedKey, "invalid proof"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	s2, err := OpenFileStore(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()

	got, err := s2.Lookup(ctx, committedKey)
	if err != nil {
		t.Fatalf("lookup committed: %v", err)
	}
	if got.Status != StatusCommitted || got.ProofHash != hash {
		t.Fatalf("committed record after restart = %+v", got)
	}
	if _, err := s2.Reserve(ctx, committedKey); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay committed after restart: %v", err)
	}
	if _, err := s2.Release(ctx, committedKey, "too late"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("release committed after restart: %v", err)
	}
	got, err = s2.Lookup(ctx, releasedKey)
	if err != nil {
		t.Fatalf("lookup released: %v", err)
	}
	if got.Status != StatusReleased {
		t.Fatalf("released status after restart = %s", got.Status)
	}
	if _, err := s2.Reserve(ctx, releasedKey); !errors.Is(err, ErrReplay) {
		t.Fatalf("reuse released after restart: %v", err)
	}
	if st := s2.Stats(); st.Size != 2 || st.Committed != 1 || st.Released != 1 {
		t.Fatalf("stats after restart = %+v", st)
	}
}

func TestFileStoreCloseFailsClosed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonce.log")
	s, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve(context.Background(), testKey("c", 1, 1)); !errors.Is(err, ErrStore) {
		t.Fatalf("reserve after close: got %v, want ErrStore", err)
	}
}

func TestFileStoreRejectsCorruptLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonce.log")
	// A commit with no preceding reserve is an invalid log.
	fr := fileRecord{
		V:           1,
		Status:      StatusCommitted,
		ReservedAt:  time.Now(),
		CommittedAt: time.Now(),
		ProofHash:   hex.EncodeToString(bytes.Repeat([]byte{1}, 32)),
	}
	fr.Key.ClientID = "c"
	fr.Key.Epoch = 1
	fr.Key.Nonce = hex.EncodeToString(bytes.Repeat([]byte{2}, NonceSize))
	line, err := json.Marshal(fr)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(line, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileStore(path); err == nil {
		t.Fatal("accepted a commit-without-reserve log")
	}
}

func TestFileStoreRejectsMalformedLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonce.log")
	s, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reserve(context.Background(), testKey("c", 1, 3)); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("not-json\n"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenFileStore(path); err == nil {
		t.Fatal("accepted a malformed trailing log line")
	}
}

func TestFileStoreIdempotentCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nonce.log")
	s, err := OpenFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	key := testKey("c", 1, 5)
	if _, err := s.Reserve(ctx, key); err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte("proof"))
	if _, err := s.Commit(ctx, key, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Commit(ctx, key, hash); err != nil {
		t.Fatalf("idempotent commit: %v", err)
	}
	if _, err := s.Commit(ctx, key, sha256.Sum256([]byte("other"))); !errors.Is(err, ErrReplay) {
		t.Fatalf("different hash: got %v, want ErrReplay", err)
	}
}
