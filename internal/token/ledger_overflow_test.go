package token

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// nearMaxTokens is 2^63 / 10^6: with the default 6 decimals, minting it
// lands within a few thousand units of the int64 supply ceiling (float64
// precision at 9.2e12 tokens is ~0.001 tokens, i.e. ~1000 units).
const nearMaxTokens = 9223372036854.775728

// supplyUnitsOf returns the ledger's total supply in base units.
func supplyUnitsOf(t *testing.T, l *Ledger) int64 {
	t.Helper()
	supply, ok := l.Snapshot()["total_supply_units"].(int64)
	if !ok {
		t.Fatalf("snapshot total_supply_units has type %T, want int64", l.Snapshot()["total_supply_units"])
	}
	return supply
}

// inconsistentLedger builds a ledger whose balances deliberately do not sum to
// totalSupply. No checked mutation and no load path produces such a state, but
// it reaches the per-operation guards that a consistent ledger makes
// unreachable: adding into an account whose result would overflow while the
// running total stays in range, or subtracting from a total already below
// minInt64+amount.
func inconsistentLedger(balances map[string]int64, totalSupply int64) *Ledger {
	return &Ledger{
		asset:       defaultAsset("MHC"),
		minter:      "protocol",
		balances:    balances,
		totalSupply: totalSupply,
		txns:        make([]Tx, 0),
		idempotency: map[string]Tx{},
		nonces:      map[string]uint64{},
		migrations:  map[string]string{},
	}
}

// TestMintNearMaxInt64_FillThenReject is the primary mint boundary test: it
// mints a large amount, fills the remaining headroom so the total supply lands
// exactly on maxInt64 (a valid, large-but-exact state), then shows one more
// unit is rejected as an overflow and leaves the ledger untouched.
func TestMintNearMaxInt64_FillThenReject(t *testing.T) {
	l := NewLedger("MHC", "protocol")

	bigUnits, err := l.AmountToUnits(nearMaxTokens)
	if err != nil {
		t.Fatalf("AmountToUnits(%v): %v", nearMaxTokens, err)
	}
	if remaining := maxInt64 - bigUnits; remaining > 1_000_000 {
		t.Fatalf("near-max amount converted to %d units, %d below the int64 ceiling; the test needs a tighter boundary", bigUnits, remaining)
	}

	// Positive: a large mint succeeds and the exact units land.
	if _, err := l.Mint("protocol", "a", nearMaxTokens, "near max"); err != nil {
		t.Fatalf("mint of %d units rejected: %v", bigUnits, err)
	}
	if got := l.BalanceUnits("a"); got != bigUnits {
		t.Fatalf("balance(a) = %d, want %d", got, bigUnits)
	}
	if got := supplyUnitsOf(t, l); got != bigUnits {
		t.Fatalf("total supply = %d, want %d", got, bigUnits)
	}

	// Positive: filling the last units lands exactly on maxInt64.
	headroom := maxInt64 - bigUnits
	if headroom == 0 {
		t.Fatalf("near-max amount converted to exactly maxInt64; the fill step needs headroom")
	}
	fillAmount := float64(headroom) / 1e6
	if _, err := l.Mint("protocol", "b", fillAmount, "fill to ceiling"); err != nil {
		t.Fatalf("mint filling the last %d units was rejected: %v", headroom, err)
	}
	if got := supplyUnitsOf(t, l); got != maxInt64 {
		t.Fatalf("total supply = %d, want exactly maxInt64 (%d)", got, maxInt64)
	}
	if got := l.BalanceUnits("b"); got != headroom {
		t.Fatalf("balance(b) = %d, want the headroom %d", got, headroom)
	}

	// Negative: one more unit must be rejected as an overflow, not wrapped.
	beforeB, beforeC := l.BalanceUnits("b"), l.BalanceUnits("c")
	beforeSupply := supplyUnitsOf(t, l)
	_, err = l.Mint("protocol", "c", 0.000001, "past ceiling")
	if !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("mint past maxInt64 error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
	if !strings.Contains(err.Error(), "total supply") {
		t.Errorf("error %q does not identify the total-supply overflow", err)
	}
	if got := l.BalanceUnits("b"); got != beforeB {
		t.Errorf("rejected mint changed balance(b) from %d to %d", beforeB, got)
	}
	if got := l.BalanceUnits("c"); got != beforeC {
		t.Errorf("rejected mint credited account c with %d (was %d)", got, beforeC)
	}
	if got := supplyUnitsOf(t, l); got != beforeSupply {
		t.Errorf("rejected mint changed total supply from %d to %d", beforeSupply, got)
	}
}

// TestMintTransferBurnLargeButValid is the positive boundary test: operations
// with balances around 4.5e18 units (each well below maxInt64, together near
// it) must still mint, transfer and burn exactly, preserving the invariant that
// a transfer leaves the total supply alone and a burn lowers it by the amount.
func TestMintTransferBurnLargeButValid(t *testing.T) {
	l := NewLedger("MHC", "protocol")
	const (
		large        = 4_500_000_000_000.5  // 4.5e12 tokens, exactly representable
		half         = 2_250_000_000_000.25 // half of large
		burnAmount   = 1_000_000_000_000.5  // a large burn
		tooLargeBurn = 9_000_000_000_000.5  // far more than either balance
	)

	largeUnits, err := l.AmountToUnits(large)
	if err != nil {
		t.Fatalf("AmountToUnits(large): %v", err)
	}
	halfUnits, err := l.AmountToUnits(half)
	if err != nil {
		t.Fatalf("AmountToUnits(half): %v", err)
	}
	burnUnits, err := l.AmountToUnits(burnAmount)
	if err != nil {
		t.Fatalf("AmountToUnits(burnAmount): %v", err)
	}
	if 2*largeUnits >= maxInt64 {
		t.Fatalf("fixture: two large mints (%d units) reach the int64 ceiling", 2*largeUnits)
	}

	if _, err := l.Mint("protocol", "a", large, "seed a"); err != nil {
		t.Fatalf("mint a: %v", err)
	}
	if _, err := l.Mint("protocol", "b", large, "seed b"); err != nil {
		t.Fatalf("mint b: %v", err)
	}
	if got := supplyUnitsOf(t, l); got != 2*largeUnits {
		t.Fatalf("total supply = %d, want %d", got, 2*largeUnits)
	}

	// Transfer half of a to b: supply must be unchanged and both balances valid.
	if _, err := l.Transfer("a", "b", half, "large transfer"); err != nil {
		t.Fatalf("large transfer rejected: %v", err)
	}
	if got, want := l.BalanceUnits("a"), largeUnits-halfUnits; got != want {
		t.Errorf("balance(a) after transfer = %d, want %d", got, want)
	}
	if got, want := l.BalanceUnits("b"), largeUnits+halfUnits; got != want {
		t.Errorf("balance(b) after transfer = %d, want %d", got, want)
	}
	if got := supplyUnitsOf(t, l); got != 2*largeUnits {
		t.Errorf("transfer changed total supply: %d, want %d", got, 2*largeUnits)
	}

	// Burn a large amount from b: supply must drop by exactly that amount and
	// the balance must not underflow.
	if _, err := l.Burn("b", burnAmount, "large burn"); err != nil {
		t.Fatalf("large burn rejected: %v", err)
	}
	if got, want := l.BalanceUnits("b"), largeUnits+halfUnits-burnUnits; got != want {
		t.Errorf("balance(b) after burn = %d, want %d", got, want)
	}
	if got, want := supplyUnitsOf(t, l), 2*largeUnits-burnUnits; got != want {
		t.Errorf("total supply after burn = %d, want %d", got, want)
	}

	// Negative control: burning more than the held balance is still rejected
	// as insufficient balance, not wrapped into a positive balance.
	before := l.BalanceUnits("b")
	if _, err := l.Burn("b", tooLargeBurn, "oversized burn"); err == nil {
		t.Fatal("expected burn above the balance to be rejected")
	} else if !strings.Contains(err.Error(), "insufficient balance") {
		t.Errorf("burn above balance error = %v, want insufficient balance", err)
	}
	if got := l.BalanceUnits("b"); got != before {
		t.Errorf("rejected burn changed balance(b) from %d to %d", before, got)
	}
	if got := supplyUnitsOf(t, l); got != 2*largeUnits-burnUnits {
		t.Errorf("rejected burn changed total supply to %d, want %d", supplyUnitsOf(t, l), 2*largeUnits-burnUnits)
	}
}

// TestBurnUnderflowRejected uses a fixture whose total supply is below minInt64
// plus the burn amount, so the supply subtraction itself wraps. A consistent
// ledger cannot reach this (its supply includes the burner's balance), which is
// exactly why the load-time validation matters; the test pins that the guard
// rejects instead of wrapping the supply.
func TestBurnUnderflowRejected(t *testing.T) {
	l := inconsistentLedger(map[string]int64{"a": 200_000}, minInt64+10)
	// 0.0001 tokens at 6 decimals is 100000 units: larger than the fixture's
	// total supply, and large enough that the subtraction underflows int64.
	if _, err := l.Burn("a", 0.0001, "underflow"); !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("burn with underflowing total supply error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
	if got := l.BalanceUnits("a"); got != 200_000 {
		t.Errorf("rejected burn changed balance(a) to %d, want 200000", got)
	}
	if got := supplyUnitsOf(t, l); got != minInt64+10 {
		t.Errorf("rejected burn changed total supply to %d, want %d", got, minInt64+10)
	}
}

// TestTransferOverflowRejected uses a fixture whose balances sum past total
// supply so that adding into "to" overflows while the running total stays in
// range. The rejection must leave both balances and the supply untouched.
func TestTransferOverflowRejected(t *testing.T) {
	l := inconsistentLedger(map[string]int64{"from": 2_000_000, "to": maxInt64}, maxInt64)
	if _, err := l.Transfer("from", "to", 2, "overflow"); !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("transfer with overflowing destination error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
	if got := l.BalanceUnits("from"); got != 2_000_000 {
		t.Errorf("rejected transfer changed balance(from) to %d, want it untouched at 2000000", got)
	}
	if got := l.BalanceUnits("to"); got != maxInt64 {
		t.Errorf("rejected transfer changed balance(to) to %d, want maxInt64", got)
	}
	if got := supplyUnitsOf(t, l); got != maxInt64 {
		t.Errorf("rejected transfer changed total supply to %d, want %d", got, maxInt64)
	}
}

// TestMigrationOverflowRejected is the migration twin of the transfer guard:
// moving into an account that would overflow must be rejected without marking
// the legacy account as migrated or mutating either balance.
func TestMigrationOverflowRejected(t *testing.T) {
	l := inconsistentLedger(map[string]int64{"legacy": 2_000_000, "pqc": maxInt64}, maxInt64)
	l.ConfigurePQCMigration(true, time.Time{}, false)
	if _, err := l.MigrateWithDualSignature("legacy", "pqc", 2, "overflow", true, true); !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("migration with overflowing destination error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
	if got := l.BalanceUnits("legacy"); got != 2_000_000 {
		t.Errorf("rejected migration changed balance(legacy) to %d, want 2000000", got)
	}
	if got := l.BalanceUnits("pqc"); got != maxInt64 {
		t.Errorf("rejected migration changed balance(pqc) to %d, want maxInt64", got)
	}
	if mapped, ok := l.migrations["legacy"]; ok {
		t.Errorf("rejected migration marked legacy as mapped to %q", mapped)
	}
}

// TestMigrationUnderflowRejected covers the legacy-side checked subtraction.
// A non-negative legacy balance cannot underflow (the pre-existing
// insufficient-balance check rejects those first), so the fixture is negative
// on purpose to exercise the guard itself; it is defense-in-depth, since load
// validation now refuses negative balances and every checked mutation keeps
// balances non-negative. The old code rejected this input as insufficient
// balance rather than wrapping, which is why this branch is not reachable by
// any ledger the new code can produce or load.
func TestMigrationUnderflowRejected(t *testing.T) {
	l := inconsistentLedger(map[string]int64{"legacy": minInt64 + 10, "pqc": 0}, 0)
	l.ConfigurePQCMigration(true, time.Time{}, false)
	if _, err := l.MigrateWithDualSignature("legacy", "pqc", 0.0001, "underflow", true, true); !errors.Is(err, errLedgerOverflow) {
		t.Fatalf("migration with underflowing source error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
	if got := l.BalanceUnits("legacy"); got != minInt64+10 {
		t.Errorf("rejected migration changed balance(legacy) to %d, want minInt64+10", got)
	}
	if got := l.BalanceUnits("pqc"); got != 0 {
		t.Errorf("rejected migration credited pqc with %d, want 0", got)
	}
}

// TestMigrationLargeButValid moves a large balance between accounts without
// changing the total supply and without tripping either guard.
func TestMigrationLargeButValid(t *testing.T) {
	l := NewLedger("MHC", "protocol")
	l.ConfigurePQCMigration(true, time.Time{}, false)
	const amount = 4_500_000_000_000.5 // 4.5e12 tokens
	units, err := l.AmountToUnits(amount)
	if err != nil {
		t.Fatalf("AmountToUnits: %v", err)
	}
	if _, err := l.Mint("protocol", "legacy", amount, "seed legacy"); err != nil {
		t.Fatalf("mint legacy: %v", err)
	}
	if _, err := l.Mint("protocol", "pqc", amount, "seed pqc"); err != nil {
		t.Fatalf("mint pqc: %v", err)
	}
	before := supplyUnitsOf(t, l)
	if _, err := l.MigrateWithDualSignature("legacy", "pqc", amount, "move", true, true); err != nil {
		t.Fatalf("large migration rejected: %v", err)
	}
	if got := l.BalanceUnits("legacy"); got != 0 {
		t.Errorf("balance(legacy) after migration = %d, want 0", got)
	}
	if got, want := l.BalanceUnits("pqc"), 2*units; got != want {
		t.Errorf("balance(pqc) after migration = %d, want %d", got, want)
	}
	if got := supplyUnitsOf(t, l); got != before {
		t.Errorf("migration changed total supply: %d, want %d", got, before)
	}
}

// --- load-time invariant validation -----------------------------------------

func writeStateFile(t *testing.T, dir, name string, state persistentState) string {
	t.Helper()
	path := filepath.Join(dir, name)
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal state: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write state: %v", err)
	}
	return path
}

func TestLoadStateRejectsNegativeBalance(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion:    2,
		Asset:            Asset{Symbol: "MHC", Decimals: 6},
		Minter:           "protocol",
		BalancesUnits:    map[string]int64{"a": -1},
		TotalSupplyUnits: -1,
	})
	_, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err == nil {
		t.Fatal("expected loading a state with a negative balance to fail")
	}
	if !strings.Contains(err.Error(), "negative") {
		t.Errorf("error %q does not mention the negative balance", err)
	}
}

func TestLoadStateRejectsSupplyBalanceMismatch(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion: 2,
		Asset:         Asset{Symbol: "MHC", Decimals: 6},
		Minter:        "protocol",
		BalancesUnits: map[string]int64{"a": 100, "b": 50},
		// Sum of balances is 150, not 200.
		TotalSupplyUnits: 200,
	})
	_, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err == nil {
		t.Fatal("expected loading a state whose balances do not sum to total supply to fail")
	}
	if !strings.Contains(err.Error(), "sum of balances is 150 but total_supply is 200") {
		t.Errorf("error %q does not report the 150/200 mismatch", err)
	}
}

func TestLoadStateRejectsNegativeTotalSupply(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion:    2,
		Asset:            Asset{Symbol: "MHC", Decimals: 6},
		Minter:           "protocol",
		BalancesUnits:    map[string]int64{"a": 100},
		TotalSupplyUnits: -5,
	})
	_, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err == nil {
		t.Fatal("expected loading a state with a negative total supply to fail")
	}
	if !strings.Contains(err.Error(), "sum of balances is 100 but total_supply is -5") {
		t.Errorf("error %q does not report the negative total supply", err)
	}
}

// TestLoadStateRejectsBalanceSumOverflow pins the checked sum: two positive
// balances cannot be represented together in int64, so the state must be
// refused rather than wrapped into a small positive total.
func TestLoadStateRejectsBalanceSumOverflow(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion:    2,
		Asset:            Asset{Symbol: "MHC", Decimals: 6},
		Minter:           "protocol",
		BalancesUnits:    map[string]int64{"a": maxInt64, "b": 1},
		TotalSupplyUnits: maxInt64,
	})
	_, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err == nil {
		t.Fatal("expected loading balances whose sum overflows int64 to fail")
	}
	if !strings.Contains(err.Error(), "overflows the int64 total when summed") {
		t.Errorf("error %q does not report the sum overflow", err)
	}
}

// TestLoadStateAcceptsConsistentMaxInt64State is the positive load boundary: a
// valid state sitting exactly on maxInt64 must load, and the next mint must
// still be refused by the overflow guard rather than wrapping.
func TestLoadStateAcceptsConsistentMaxInt64State(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion:    2,
		Asset:            Asset{Symbol: "MHC", Decimals: 6},
		Minter:           "protocol",
		BalancesUnits:    map[string]int64{"a": maxInt64},
		TotalSupplyUnits: maxInt64,
	})
	l, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err != nil {
		t.Fatalf("loading a consistent maxInt64 state failed: %v", err)
	}
	if got := l.BalanceUnits("a"); got != maxInt64 {
		t.Errorf("balance(a) = %d, want maxInt64", got)
	}
	if got := supplyUnitsOf(t, l); got != maxInt64 {
		t.Errorf("total supply = %d, want maxInt64", got)
	}
	if _, err := l.Mint("protocol", "b", 0.000001, "past ceiling"); !errors.Is(err, errLedgerOverflow) {
		t.Errorf("mint past maxInt64 on loaded state error = %v, want errors.Is(err, errLedgerOverflow)", err)
	}
}

// TestLoadStateAcceptsConsistentLegacyFloatState pins that the legacy
// float-balance conversion still happens and still satisfies the invariants
// (7.5 + 2.25 = 9.75 at six decimals).
func TestLoadStateAcceptsConsistentLegacyFloatState(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion: 1,
		Asset:         Asset{Symbol: "MHC", Decimals: 6},
		Minter:        "protocol",
		Balances:      map[string]float64{"a": 7.5, "b": 2.25},
		TotalSupply:   9.75,
	})
	l, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err != nil {
		t.Fatalf("loading a consistent legacy state failed: %v", err)
	}
	if got := l.BalanceUnits("a"); got != 7_500_000 {
		t.Errorf("balance(a) = %d, want 7500000", got)
	}
	if got := l.BalanceUnits("b"); got != 2_250_000 {
		t.Errorf("balance(b) = %d, want 2250000", got)
	}
	if got := supplyUnitsOf(t, l); got != 9_750_000 {
		t.Errorf("total supply = %d, want 9750000", got)
	}
}

// TestLoadStateRejectsLegacyBalanceBelowOneUnit pins that a legacy float
// balance too small to represent in integer units is refused instead of being
// silently dropped (the old apply path skipped unconvertible accounts, which
// would leave the balances and total supply inconsistent).
func TestLoadStateRejectsLegacyBalanceBelowOneUnit(t *testing.T) {
	path := writeStateFile(t, t.TempDir(), "state.json", persistentState{
		SchemaVersion: 2,
		Asset:         Asset{Symbol: "MHC", Decimals: 6},
		Minter:        "protocol",
		Balances:      map[string]float64{"dust": 0.0000001},
		TotalSupply:   0.0000001,
	})
	_, err := NewPersistentLedger("MHC", "protocol", path, "")
	if err == nil {
		t.Fatal("expected loading an unrepresentable legacy balance to fail instead of dropping it")
	}
	if !strings.Contains(err.Error(), "cannot be represented") {
		t.Errorf("error %q does not explain the unrepresentable balance", err)
	}
}

// TestRestoreRejectsInconsistentStateAndKeepsPreviousState pins that Restore
// rejects a corrupt backup and leaves the live ledger untouched (the old code
// applied and re-saved whatever it read).
func TestRestoreRejectsInconsistentStateAndKeepsPreviousState(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	auditPath := filepath.Join(tmp, "audit.jsonl")
	l, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("create persistent ledger: %v", err)
	}
	if _, err := l.Mint("protocol", "a", 10, "seed"); err != nil {
		t.Fatalf("seed mint: %v", err)
	}
	before := l.BalanceUnits("a")

	badPath := filepath.Join(tmp, "bad.json")
	if err := os.WriteFile(badPath, []byte(`{
		"schema_version": 2,
		"asset": {"symbol": "MHC", "decimals": 6},
		"minter": "protocol",
		"balances_units": {"a": -5},
		"total_supply_units": -5
	}`), 0o600); err != nil {
		t.Fatalf("write bad backup: %v", err)
	}
	if err := l.Restore(badPath); err == nil {
		t.Fatal("expected Restore of an inconsistent backup to fail")
	}
	if got := l.BalanceUnits("a"); got != before {
		t.Errorf("failed Restore changed the live balance: got %d, want %d", got, before)
	}
}
