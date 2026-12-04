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
	"crypto/sha256"
	"errors"
	"testing"
)

func TestGuardFlow(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	g := NewGuard(store)

	n1 := nonceByte(0x41)
	tok, err := g.Begin(ctx, "node-a", 7, n1)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	hash1 := sha256.Sum256([]byte("proof-1"))
	if err := tok.Commit(ctx, hash1); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := g.Begin(ctx, "node-a", 7, n1); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay after commit: got %v, want ErrReplay", err)
	}
	if err := tok.Release(ctx, "too late"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("release committed token: got %v, want ErrInvalidState", err)
	}

	n2 := nonceByte(0x42)
	tok2, err := g.Begin(ctx, "node-a", 7, n2)
	if err != nil {
		t.Fatalf("Begin released-key nonce: %v", err)
	}
	if err := tok2.Release(ctx, "invalid proof"); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if _, err := g.Begin(ctx, "node-a", 7, n2); !errors.Is(err, ErrReplay) {
		t.Fatalf("reuse after release: got %v, want ErrReplay", err)
	}

	n3 := nonceByte(0x43)
	tok3, err := g.Begin(ctx, "node-a", 7, n3)
	if err != nil {
		t.Fatalf("Begin fresh nonce: %v", err)
	}
	if err := tok3.Commit(ctx, sha256.Sum256([]byte("proof-3"))); err != nil {
		t.Fatalf("Commit fresh nonce: %v", err)
	}
}

func TestGuardTokenSingleShot(t *testing.T) {
	ctx := context.Background()
	g := NewGuard(NewMemoryStore())
	tok, err := g.Begin(ctx, "node-b", 1, nonceByte(0x51))
	if err != nil {
		t.Fatal(err)
	}
	if err := tok.Commit(ctx, sha256.Sum256([]byte("one"))); err != nil {
		t.Fatal(err)
	}
	if err := tok.Commit(ctx, sha256.Sum256([]byte("two"))); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("double commit: got %v, want ErrInvalidState", err)
	}
	if err := tok.Release(ctx, "after commit"); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("release after commit: got %v, want ErrInvalidState", err)
	}
}

func TestGuardTokenCommitIdempotentSameHash(t *testing.T) {
	ctx := context.Background()
	g := NewGuard(NewMemoryStore())
	tok, err := g.Begin(ctx, "node-b2", 1, nonceByte(0x52))
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256([]byte("same-proof"))
	if err := tok.Commit(ctx, hash); err != nil {
		t.Fatalf("first commit: %v", err)
	}
	if err := tok.Commit(ctx, hash); err != nil {
		t.Fatalf("idempotent same-hash commit: %v", err)
	}
	if err := tok.Commit(ctx, sha256.Sum256([]byte("different"))); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("different-hash commit: got %v, want ErrInvalidState", err)
	}
}

func TestGuardForgottenReservationBlocksReplay(t *testing.T) {
	ctx := context.Background()
	g := NewGuard(NewMemoryStore())
	key := nonceByte(0x61)
	tok, err := g.Begin(ctx, "node-c", 2, key)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Begin(ctx, "node-c", 2, key); !errors.Is(err, ErrReplay) {
		t.Fatalf("forgotten reservation: got %v, want ErrReplay", err)
	}
	// Cleanup so the test does not leave a dangling reservation in a shared
	// store (this test uses a private store, so it is belt-and-braces).
	if err := tok.Release(ctx, "test cleanup"); err != nil {
		t.Fatalf("cleanup release: %v", err)
	}
}

func TestGuardReleaseRequiresReason(t *testing.T) {
	ctx := context.Background()
	g := NewGuard(NewMemoryStore())
	tok, err := g.Begin(ctx, "node-d", 1, nonceByte(0x71))
	if err != nil {
		t.Fatal(err)
	}
	if err := tok.Release(ctx, ""); err == nil {
		t.Fatal("empty release reason accepted")
	}
}

func TestGuardStats(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	g := NewGuard(store)
	tok, err := g.Begin(ctx, "node-e", 1, nonceByte(0x81))
	if err != nil {
		t.Fatal(err)
	}
	if err := tok.Commit(ctx, sha256.Sum256([]byte("proof"))); err != nil {
		t.Fatal(err)
	}
	st := g.Stats()
	if st.Reserved != 1 || st.Committed != 1 || st.Size != 1 {
		t.Fatalf("stats = %+v", st)
	}
}
