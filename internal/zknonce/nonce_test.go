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
	"math/big"
	"testing"
)

func TestGenerateNonce(t *testing.T) {
	seen := make(map[Nonce]bool, 100)
	for i := 0; i < 100; i++ {
		n, err := Generate(nil)
		if err != nil {
			t.Fatalf("Generate: %v", err)
		}
		if n == (Nonce{}) {
			t.Fatal("Generate returned the zero nonce")
		}
		if seen[n] {
			t.Fatalf("Generate repeated nonce %s", n)
		}
		seen[n] = true
		if _, err := NonceFromField(FieldFromNonce(n)); err != nil {
			t.Fatalf("round trip for %s: %v", n, err)
		}
	}
}

func TestNonceRoundTrip(t *testing.T) {
	var n Nonce
	for i := range n {
		n[i] = byte(i + 1)
	}
	got, err := NonceFromField(FieldFromNonce(n))
	if err != nil {
		t.Fatalf("NonceFromField: %v", err)
	}
	if got != n {
		t.Fatalf("round trip = %x, want %x", got, n)
	}
}

func TestNonceFromFieldRejects(t *testing.T) {
	bad := []*big.Int{
		nil,
		new(big.Int),
		new(big.Int).Neg(big.NewInt(1)),
		new(big.Int).Lsh(big.NewInt(1), 128),
		new(big.Int).Lsh(big.NewInt(1), 256),
	}
	for i, v := range bad {
		if _, err := NonceFromField(v); err == nil {
			t.Errorf("case %d: accepted invalid nonce field", i)
		}
	}
}

func TestKeyValid(t *testing.T) {
	valid := Key{ClientID: "node-1", Epoch: 1, Nonce: nonceByte(0x2a)}
	if err := valid.Valid(); err != nil {
		t.Fatalf("valid key rejected: %v", err)
	}
	invalid := []Key{
		{},
		{ClientID: "  node-1", Nonce: nonceByte(1)},
		{ClientID: "node-1 ", Nonce: nonceByte(1)},
		{ClientID: "node\n1", Nonce: nonceByte(1)},
		{ClientID: string(make([]byte, 257)), Nonce: nonceByte(1)},
		{ClientID: "node-1", Nonce: Nonce{}},
	}
	for i, k := range invalid {
		if err := k.Valid(); err == nil {
			t.Errorf("case %d: invalid key accepted: %+v", i, k)
		}
	}
}

func nonceByte(b byte) Nonce {
	var n Nonce
	for i := range n {
		n[i] = b
	}
	return n
}
