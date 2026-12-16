package token

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// TestLedgerSequenceInvariants_Seeded is the seeded property test: for each
// seed it builds a deterministic operation script and replays it against five
// ledger fixtures — a large max-supply cap, a tiny max-supply cap (so cap
// rejections are common), an unbounded ledger, a high-water ledger pre-funded
// to 4.6e18 units, and a near-ceiling ledger pre-funded to within a few
// thousand units of maxInt64. After every single operation it asserts that
// every balance is non-negative, that the balances sum exactly to the total
// supply, and that the supply respects the cap; accepted operations must move
// supply and the affected balances by exactly their units, and rejected
// operations must not mutate any observable ledger state. Self-transfers are
// excluded by the script parser (see the note there) because the current
// ledger mis-accounts them as a separate regression.
func TestLedgerSequenceInvariants_Seeded(t *testing.T) {
	seeds := []uint64{1, 2, 3, 7, 42, 99, 12345, 0x5eed, 0xdeadbeef}
	const steps = 300

	for _, seed := range seeds {
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			script := generateSequenceScript(rand.New(rand.NewSource(int64(seed))), steps)
			accepted, rejected := runSequenceScript(t, script, maxSequenceOps, extendedSequenceFixtures(t))
			if accepted == 0 {
				t.Fatalf("seeded sequence accepted no operations on any fixture; the property is not exercising mutations")
			}
			if rejected == 0 {
				t.Fatalf("seeded sequence rejected no operations on any fixture; rejection atomicity was not exercised")
			}
		})
	}
}

// extendedSequenceFixtures adds a tiny-cap and a high-water ledger to the
// three fuzz fixtures so the property test covers both frequent cap rejections
// and large-balance overflow pressure.
func extendedSequenceFixtures(t *testing.T) []sequenceFixture {
	t.Helper()
	fixtures := []sequenceFixture{
		{name: "capped-1e18", ledger: newSequenceLedger(t, 1_000_000_000_000_000_000)},
		{name: "capped-1e3", ledger: newSequenceLedger(t, 1_000)},
		{name: "uncapped", ledger: newSequenceLedger(t, 0)},
		{name: "high-water", ledger: newHighWaterSequenceLedger(t)},
		{name: "near-ceiling", ledger: newNearCeilingSequenceLedger(t)},
	}
	return fixtures
}

// TestLedgerSequenceMaxSupplyCapBoundary checks the cap at its exact edges:
// minting exactly the cap succeeds, minting one unit more is rejected without
// mutation, burning half and refilling the other half lands back exactly on
// the cap, and a transfer across the cap leaves supply untouched. It runs at
// both a large and a tiny scale so the boundary is not an artifact of one
// magnitude.
func TestLedgerSequenceMaxSupplyCapBoundary(t *testing.T) {
	cases := []struct {
		name     string
		capUnits int64
		capCoins float64
		oneUnit  float64
	}{
		{name: "one-trillion-coins", capUnits: 1_000_000_000_000_000_000, capCoins: 1_000_000_000_000, oneUnit: 0.000001},
		{name: "one-thousand-units", capUnits: 1_000, capCoins: 0.001, oneUnit: 0.000001},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newSequenceLedger(t, tc.capUnits)

			// Positive: minting exactly the cap succeeds and lands exactly.
			if _, err := l.Mint(seqMinter, "alice", tc.capCoins, "fill cap"); err != nil {
				t.Fatalf("mint of exactly the cap (%d units) rejected: %v", tc.capUnits, err)
			}
			after := snapshotLedger(t, l)
			if after.totalSupply != tc.capUnits {
				t.Fatalf("total supply after exact cap mint = %d, want %d", after.totalSupply, tc.capUnits)
			}
			if after.balances["alice"] != tc.capUnits {
				t.Fatalf("balance(alice) after exact cap mint = %d, want %d", after.balances["alice"], tc.capUnits)
			}
			checkLedgerInvariants(t, l, "after exact cap mint")

			// Negative: one more unit is rejected by the cap and changes
			// nothing, rather than wrapping or silently exceeding the cap.
			before := snapshotLedger(t, l)
			if _, err := l.Mint(seqMinter, "bob", tc.oneUnit, "past cap"); err == nil {
				t.Fatalf("mint of one unit past the cap (%d units) was accepted", tc.capUnits)
			} else if !strings.Contains(err.Error(), "max supply") {
				t.Errorf("mint past cap error = %v, want a max-supply rejection", err)
			}
			assertSameLedgerState(t, before, snapshotLedger(t, l), "rejected mint past cap")
			checkLedgerInvariants(t, l, "after rejected mint past cap")

			// Burn half, then refill exactly the other half: supply returns
			// to the cap without exceeding it.
			half := tc.capUnits / 2
			halfCoins := float64(half) / 1e6
			if _, err := l.Burn("alice", halfCoins, "burn half"); err != nil {
				t.Fatalf("burn of half the cap (%d units) rejected: %v", half, err)
			}
			if got := snapshotLedger(t, l).totalSupply; got != half {
				t.Fatalf("total supply after burning half = %d, want %d", got, half)
			}
			if _, err := l.Mint(seqMinter, "bob", halfCoins, "refill to cap"); err != nil {
				t.Fatalf("mint refilling the cap (%d units) rejected: %v", half, err)
			}
			after = snapshotLedger(t, l)
			if after.totalSupply != tc.capUnits {
				t.Fatalf("total supply after refilling to cap = %d, want %d", after.totalSupply, tc.capUnits)
			}
			checkLedgerInvariants(t, l, "after refilling to cap")

			// A transfer across the cap moves balances but not supply.
			if _, err := l.Transfer("bob", "carol", tc.oneUnit, "one unit across cap"); err != nil {
				t.Fatalf("transfer of one unit across the cap rejected: %v", err)
			}
			after = snapshotLedger(t, l)
			if after.totalSupply != tc.capUnits {
				t.Errorf("total supply after transfer = %d, want cap %d", after.totalSupply, tc.capUnits)
			}
			if after.balances["bob"] != half-1 {
				t.Errorf("balance(bob) after one-unit transfer = %d, want %d", after.balances["bob"], half-1)
			}
			if after.balances["carol"] != 1 {
				t.Errorf("balance(carol) after one-unit transfer = %d, want 1", after.balances["carol"])
			}
			checkLedgerInvariants(t, l, "after transfer at cap")
		})
	}
}

// TestLedgerSequenceSupplyOverflowRejectedWithoutMutation pins the supply
// ceiling at the int64 boundary with a consistent ledger: two large mints fill
// it to just under maxInt64, and a third mint whose destination balance would
// fit is still rejected because the total supply would overflow. The rejection
// must leave every balance, the supply and the transaction count untouched.
func TestLedgerSequenceSupplyOverflowRejectedWithoutMutation(t *testing.T) {
	l := NewLedger("MHC", seqMinter)
	const (
		largeMint = 4_600_000_000_000.0 // 4.6e18 units each
		extraMint = 1_000_000_000_000.0 // 1e18 units: fits account c, not the supply
	)
	if _, err := l.Mint(seqMinter, "a", largeMint, "seed a"); err != nil {
		t.Fatalf("mint a: %v", err)
	}
	if _, err := l.Mint(seqMinter, "b", largeMint, "seed b"); err != nil {
		t.Fatalf("mint b: %v", err)
	}
	before := snapshotLedger(t, l)
	largeUnits, err := l.AmountToUnits(largeMint)
	if err != nil {
		t.Fatalf("AmountToUnits(%v): %v", largeMint, err)
	}
	if before.totalSupply != 2*largeUnits {
		// Guard against a fixture that silently landed somewhere else.
		t.Fatalf("fixture supply = %d, want %d (two large mints)", before.totalSupply, 2*largeUnits)
	}
	if _, err := l.Mint(seqMinter, "c", extraMint, "past supply ceiling"); !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("mint past int64 supply ceiling error = %v, want errLedgerOverflow", err)
	}
	assertSameLedgerState(t, before, snapshotLedger(t, l), "rejected supply-overflow mint")
	checkLedgerInvariants(t, l, "after rejected supply-overflow mint")
}
