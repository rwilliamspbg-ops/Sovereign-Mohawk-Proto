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

package test

import (
	"context"
	"crypto/sha256"
	"errors"
	"math/big"
	"testing"

	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal"
	"github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/internal/zknonce"
)

// TestNonceLedgerIntegrationWithSeededEnvelope checks that the ledger sees the
// nonce from the real seeded envelope wire format, not a parallel representation.
// It deliberately uses a dummy proof body: the focus is envelope decoding plus
// reserve/commit/replay behavior, not ZK proving.
func TestNonceLedgerIntegrationWithSeededEnvelope(t *testing.T) {
	var nonce zknonce.Nonce
	for i := range nonce {
		nonce[i] = byte(i + 1)
	}
	nonceField := zknonce.FieldFromNonce(nonce)

	stmt := internal.WeightSeededStatement{
		ModelHashBefore:   big.NewInt(1),
		ModelHashAfter:    big.NewInt(2),
		DatasetCommitment: big.NewInt(3),
		GradNormBound:     big.NewInt(4),
		DPEpsilon:         big.NewInt(5),
		NoiseNormBound:    big.NewInt(6),
		UpdateHash:        big.NewInt(7),
		SecretCommit:      big.NewInt(8),
		RoundNonce:        nonceField,
	}
	encoded, err := internal.EncodeWeightSeededProof([]byte("dummy-seeded-proof"), stmt)
	if err != nil {
		t.Fatalf("EncodeWeightSeededProof: %v", err)
	}
	raw, decoded, err := internal.DecodeWeightSeededProof(encoded)
	if err != nil {
		t.Fatalf("DecodeWeightSeededProof: %v", err)
	}
	if string(raw) != string([]byte("dummy-seeded-proof")) {
		t.Fatalf("decoded proof body = %q", raw)
	}
	gotNonce, err := zknonce.NonceFromField(decoded.RoundNonce)
	if err != nil {
		t.Fatalf("NonceFromField: %v", err)
	}
	if gotNonce != nonce {
		t.Fatalf("nonce = %x, want %x", gotNonce, nonce)
	}

	key := zknonce.Key{ClientID: "node-a", Epoch: 7, Nonce: gotNonce}
	store := zknonce.NewMemoryStore()
	guard := zknonce.NewGuard(store)
	ctx := context.Background()

	tok, err := guard.Begin(ctx, key.ClientID, key.Epoch, key.Nonce)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	hash := sha256.Sum256(encoded)
	if err := tok.Commit(ctx, hash); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if _, err := guard.Begin(ctx, key.ClientID, key.Epoch, key.Nonce); !errors.Is(err, zknonce.ErrReplay) {
		t.Fatalf("duplicate nonce: got %v, want ErrReplay", err)
	}

	// A different nonce is a different key and must be accepted.
	alt := nonce
	alt[0] ^= 0xff
	altStmt := stmt
	altStmt.RoundNonce = zknonce.FieldFromNonce(alt)
	altEncoded, err := internal.EncodeWeightSeededProof([]byte("dummy-seeded-proof-2"), altStmt)
	if err != nil {
		t.Fatalf("Encode alt: %v", err)
	}
	_, altDecoded, err := internal.DecodeWeightSeededProof(altEncoded)
	if err != nil {
		t.Fatalf("Decode alt: %v", err)
	}
	altNonce, err := zknonce.NonceFromField(altDecoded.RoundNonce)
	if err != nil {
		t.Fatalf("NonceFromField alt: %v", err)
	}
	tok2, err := guard.Begin(ctx, key.ClientID, key.Epoch, altNonce)
	if err != nil {
		t.Fatalf("Begin alt nonce: %v", err)
	}
	if err := tok2.Commit(ctx, sha256.Sum256(altEncoded)); err != nil {
		t.Fatalf("Commit alt nonce: %v", err)
	}
}
