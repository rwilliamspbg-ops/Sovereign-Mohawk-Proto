package token

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This file extends the Restore/load coverage with the int64 extremes and the
// max-supply-on-load question that PR #562's restore fuzz leaves open:
//
//   - a single balance of exactly maxInt64 with other accounts at zero,
//   - multiple balances whose sum is exactly maxInt64,
//   - total_supply == maxInt64 with a max-supply policy equal to the supply
//     (valid ceiling hit) and below it (refused on load),
//   - max-supply enforcement on LOAD: a state whose total exceeds the asset's
//     MaxSupplyUnits is rejected by NewPersistentLedger/Restore, and a state at
//     exactly the cap loads with the next mint rejected by the cap on write,
//   - legacy float sub-unit boundaries: 1e-6 is exactly one base unit and
//     loads, 1e-7 is below one unit and refuses the whole snapshot, and a
//     last-digit fraction is quantized by the legacy float conversion (documented
//     current behavior, not a recommendation),
//   - every rejected crafted extreme preserves the live ledger and both raw
//     files byte-for-byte (balances, supply, tx count, audit head, idempotency,
//     nonces, asset policy, state/audit bytes), including a retry of a
//     pre-restore keyed transaction.
//
// The fuzz oracle is independent of the production validators: it re-derives
// the accept verdict with math/big and a separate max-supply comparison instead
// of calling validateLedgerState, and it treats a negative cap as a rejection
// (invalid policy) rather than as unbounded. ledger.go carries the negative-cap
// rejection; the pre-existing coverage in this file is otherwise unchanged.

// xov2StateWithMaxSupply builds a schema-2 unit state with the given balances,
// total supply and per-asset max-supply cap.
func xov2StateWithMaxSupply(balances map[string]int64, total, maxSupply int64) persistentState {
	state := ovcUnitState(balances, total, nil, "")
	state.Asset.MaxSupplyUnits = maxSupply
	return state
}

// xov2StateWithTxns builds a schema-2 unit state with an audit chain matching
// the supplied transactions, so Restore exercises the positive audit path
// rather than the rebuild-from-legacy path.
func xov2StateWithTxns(t *testing.T, balances map[string]int64, total int64, txns []Tx, maxSupply int64) persistentState {
	state := ovcUnitState(balances, total, txns, "")
	state.Asset.MaxSupplyUnits = maxSupply
	state.AuditPrev = ovcExpectedAuditHead(t, state)
	return state
}

// TestLoadAcceptsConsistentExtremeStatesAndEnforcesMaxSupplyOnLoad pins the
// load-side behavior at the int64 ceiling and the max-supply policy. It
// documents that max-supply IS enforced on load (validateLedgerState rejects a
// total above the asset cap) while a total exactly equal to the cap is valid
// and the next mint is rejected by the same cap on write. The residual is
// explicit: a cap of zero (or a state file that omits max_supply_units) means
// unbounded, so an old snapshot cannot retroactively acquire a new cap. A
// negative cap is not an unbounded choice but invalid policy, so it is rejected
// on load and Restore (see ledger_maxsupply_negative_test.go); zero remains the
// unbounded sentinel and is unchanged.
func TestLoadAcceptsConsistentExtremeStatesAndEnforcesMaxSupplyOnLoad(t *testing.T) {
	t.Run("single maxInt64 balance with zero peers capped at maxInt64", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": maxInt64, "b": 0}, maxInt64, maxInt64)
		if !ovcUnitsVerdict(state.BalancesUnits, state.TotalSupplyUnits) {
			t.Fatalf("fixture violates its own invariants")
		}
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading a consistent maxInt64 state capped at maxInt64 failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64 {
			t.Errorf("balance(a) = %d, want maxInt64", got)
		}
		if got := l.BalanceUnits("b"); got != 0 {
			t.Errorf("balance(b) = %d, want 0", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply = %d, want maxInt64", got)
		}
		if got := l.Asset().MaxSupplyUnits; got != maxInt64 {
			t.Errorf("asset max supply = %d, want maxInt64", got)
		}
		checkLedgerInvariants(t, l, "after maxInt64 capped load")

		// The cap is hit exactly: a mint is rejected by the max-supply guard
		// (not by int64 overflow), and the ledger is unchanged.
		before := xov2CaptureControlView(t, l)
		if _, err := l.MintWithControls("protocol", "c", 0.000001, "past cap", "cap-overflow", 0); err == nil {
			t.Fatal("expected a mint past the max-supply cap to be rejected")
		} else if !strings.Contains(err.Error(), "max supply") {
			t.Errorf("error = %v, want a max-supply rejection", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint at cap")

		// Transfers do not change supply, so a one-unit move out of the single
		// maxInt64 balance is allowed and leaves the cap intact.
		if _, err := l.TransferWithControls("a", "d", 0.000001, TransferOptions{IdempotencyKey: "cap-move", Nonce: 1}); err != nil {
			t.Fatalf("transfer out of the capped maxInt64 balance rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("balance(a) after transfer = %d, want maxInt64-1", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after transfer = %d, want maxInt64 (flat)", got)
		}
		checkLedgerInvariants(t, l, "after capped transfer")

		// The capped state survives a reload.
		reloaded, err := NewPersistentLedger("MHC", "protocol", l.statePath, "")
		if err != nil {
			t.Fatalf("reload after capped maxInt64 load: %v", err)
		}
		if got := reloaded.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("reloaded balance(a) = %d, want maxInt64-1", got)
		}
		if _, err := reloaded.MintWithControls("protocol", "c", 0.000001, "past cap", "cap-overflow-2", 0); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Errorf("reloaded mint past cap error = %v, want a max-supply rejection", err)
		}
	})

	t.Run("two balances summing to maxInt64 uncapped", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": maxInt64 - 1, "b": 1}, maxInt64, 0)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading a maxInt64-sum state with an uncapped asset failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("balance(a) = %d, want maxInt64-1", got)
		}
		if got := l.BalanceUnits("b"); got != 1 {
			t.Errorf("balance(b) = %d, want 1", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply = %d, want maxInt64", got)
		}
		checkLedgerInvariants(t, l, "after maxInt64-sum uncapped load")

		// The int64 ceiling, not a policy cap, rejects the next unit.
		before := xov2CaptureControlView(t, l)
		if _, err := l.MintWithControls("protocol", "c", 0.000001, "past ceiling", "ceil-overflow", 0); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("mint past maxInt64 error = %v, want errLedgerOverflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint past maxInt64")

		// A one-unit transfer out of the maxInt64-1 account is valid.
		if _, err := l.TransferWithControls("a", "c", 0.000001, TransferOptions{IdempotencyKey: "ceil-move", Nonce: 1}); err != nil {
			t.Fatalf("transfer from maxInt64-1 account rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-2 {
			t.Errorf("balance(a) after transfer = %d, want maxInt64-2", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after transfer = %d, want maxInt64 (flat)", got)
		}
	})

	t.Run("total exactly at a smaller cap loads and the cap rejects the next mint", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": 1000}, 1000, 1000)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading a state exactly at its max-supply cap failed: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != 1000 {
			t.Errorf("total supply = %d, want 1000", got)
		}
		before := xov2CaptureControlView(t, l)
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "past cap", "small-cap-overflow", 0); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Fatalf("mint past the smaller cap error = %v, want a max-supply rejection", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint at smaller cap")

		// A burn lowers the supply, so the cap is a ceiling on the current
		// supply, not a lifetime issuance limit: after burning to zero the cap
		// no longer blocks a new mint. This is observed current behavior, pinned
		// here so a future policy change is a deliberate test edit.
		if _, err := l.BurnWithControls("a", 1000/1e6, "burn to zero", "small-cap-burn", 0); err != nil {
			t.Fatalf("burn to zero rejected: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != 0 {
			t.Errorf("total supply after burn = %d, want 0", got)
		}
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "mint after burn", "small-cap-mint", 0); err != nil {
			t.Fatalf("mint after burning the supply below the cap rejected: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != 1 {
			t.Errorf("total supply after post-burn mint = %d, want 1", got)
		}
	})

	t.Run("max supply below the total is refused on load", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": 1000}, 1000, 999)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err == nil {
			t.Fatal("expected loading a state whose total exceeds max supply to fail")
		}
		if l != nil {
			t.Errorf("NewPersistentLedger returned a non-nil ledger with a load error: %+v", l)
		}
		if !strings.Contains(err.Error(), "exceeds max supply") {
			t.Errorf("error %q does not report the max-supply violation", err)
		}
		// The failed load must not rewrite the state file.
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read state file after rejected load: %v", readErr)
		}
		want, marshalErr := json.Marshal(state)
		if marshalErr != nil {
			t.Fatalf("marshal fixture state: %v", marshalErr)
		}
		if string(raw) != string(want) {
			t.Error("a rejected load modified the state file")
		}
	})

	t.Run("max supply below the total is refused on Restore and keeps the live ledger", func(t *testing.T) {
		l, before, backupPath := ovcNewRestoreFixture(t)
		// The live fixture has 1,000,000,000 units supply (seed 987.5 plus
		// alice 12.5); this state is internally consistent but its cap is one
		// unit below the total, so it must be refused before any install.
		state := xov2StateWithMaxSupply(
			map[string]int64{"seed": 987_500_000, "alice": 12_500_000},
			1_000_000_000,
			999_999_999,
		)
		ovcWriteBackup(t, backupPath, state)
		ovcAssertRestoreRejected(t, l, before, backupPath, "max supply below total")
	})

	t.Run("zero max supply is unbounded on load (current behavior)", func(t *testing.T) {
		// Zero (and an omitted max_supply_units) is the documented unbounded
		// sentinel: the state loads and mints freely. A negative cap is not
		// unbounded-by-choice but invalid policy, so it is rejected on load
		// instead; see TestLoadRejectsNegativeMaxSupplyUnits and
		// TestSetAssetPolicyRejectsNegativeMaxSupplyUnits.
		state := xov2StateWithMaxSupply(map[string]int64{"a": 1000}, 1000, 0)
		path := writeStateFile(t, t.TempDir(), "state_0.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading with max supply 0 failed (zero should be unbounded): %v", err)
		}
		if got := l.Asset().MaxSupplyUnits; got != 0 {
			t.Errorf("asset max supply = %d, want 0", got)
		}
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "past unbounded cap", "unbounded-mint", 0); err != nil {
			t.Errorf("mint with zero max supply was rejected: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != 1001 {
			t.Errorf("total supply after mint = %d, want 1001", got)
		}
	})
}

// TestRestoreExtremeCraftedStatesPreservePriorState is the reject-side matrix
// for crafted extreme states: every case must be refused cleanly and leave the
// live ledger and both raw files unchanged, while a retry of the pre-restore
// keyed transaction still returns the original tx without moving value.
func TestRestoreExtremeCraftedStatesPreservePriorState(t *testing.T) {
	cases := []struct {
		name   string
		state  persistentState
		reason string
	}{
		{
			name:  "max supply below total with two balances",
			state: xov2StateWithMaxSupply(map[string]int64{"a": maxInt64 - 1, "b": 1}, maxInt64, maxInt64-1),
		},
		{
			name:  "max supply zero with total maxInt64 and a peer that makes the sum overflow",
			state: xov2StateWithMaxSupply(map[string]int64{"a": maxInt64 - 5, "b": 6}, maxInt64, 0),
		},
		{
			name:  "single maxInt64 balance plus a peer would overflow the sum",
			state: xov2StateWithMaxSupply(map[string]int64{"a": maxInt64, "b": 1}, maxInt64, 0),
		},
		{
			name:   "legacy unrepresentable dust beside a whole balance",
			state:  ovcLegacyState(map[string]float64{"a": 1, "dust": 0.0000001}, 1.0000001, nil, ""),
			reason: "unrepresentable legacy dust",
		},
		{
			name:   "legacy negative balance with a matching total",
			state:  ovcLegacyState(map[string]float64{"a": -1, "b": 100}, 99, nil, ""),
			reason: "negative balance",
		},
		{
			name:  "maxInt64 total with a peer balance is a sum overflow",
			state: xov2StateWithMaxSupply(map[string]int64{"a": maxInt64, "b": 1}, maxInt64, maxInt64),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, before, backupPath := ovcNewRestoreFixture(t)
			ovcWriteBackup(t, backupPath, tc.state)
			ovcAssertRestoreRejected(t, l, before, backupPath, tc.reason)
		})
	}
}

// TestRestoreAcceptsConsistentExtremeStatesWithAuditChains pins the positive
// Restore path at the extremes: exact maxInt64 states with real audit chains
// load, stay live (one-unit moves work, the next mint is rejected by the cap
// or the int64 ceiling), and reload identically. It also pins the legacy float
// sub-unit boundary: exactly one unit (1e-6) loads, below one unit (1e-7)
// refuses the snapshot, and a last-digit fraction is quantized.
func TestRestoreAcceptsConsistentExtremeStatesWithAuditChains(t *testing.T) {
	t.Run("maxInt64 single balance with audit chain and max supply", func(t *testing.T) {
		txns := []Tx{ovcMintTx(maxInt64, "a")}
		state := xov2StateWithTxns(t, map[string]int64{"a": maxInt64, "b": 0}, maxInt64, txns, maxInt64)
		if !ovcUnitsVerdict(state.BalancesUnits, state.TotalSupplyUnits) {
			t.Fatalf("fixture violates its own invariants")
		}
		l, _, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, state)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a consistent maxInt64 capped state failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64 {
			t.Errorf("balance(a) after restore = %d, want maxInt64", got)
		}
		if got := l.BalanceUnits("b"); got != 0 {
			t.Errorf("balance(b) after restore = %d, want 0", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after restore = %d, want maxInt64", got)
		}
		if got := l.Snapshot()["tx_count"].(int); got != 1 {
			t.Errorf("tx_count after restore = %d, want 1", got)
		}
		checkLedgerInvariants(t, l, "after maxInt64 capped restore")
		ovcAssertAuditMatchesTxns(t, l)

		// The cap is hit: a mint is rejected by max supply, a transfer out is
		// allowed, and the restored state reloads unchanged.
		if _, err := l.MintWithControls("protocol", "c", 0.000001, "past cap", "restore-cap-overflow", 0); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Errorf("mint past cap after restore error = %v, want a max-supply rejection", err)
		}
		if _, err := l.TransferWithControls("a", "c", 0.000001, TransferOptions{IdempotencyKey: "restore-move", Nonce: 1}); err != nil {
			t.Fatalf("transfer after maxInt64 restore rejected: %v", err)
		}
		reloaded, err := NewPersistentLedger("MHC", "protocol", l.statePath, l.auditPath)
		if err != nil {
			t.Fatalf("reload after maxInt64 restore: %v", err)
		}
		if got := reloaded.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("reloaded balance(a) = %d, want maxInt64-1", got)
		}
		if got := reloaded.Snapshot()["tx_count"].(int); got != 2 {
			t.Errorf("reloaded tx_count = %d, want 2", got)
		}
		ovcAssertAuditMatchesTxns(t, reloaded)
	})

	t.Run("two balances summing to maxInt64 with audit chain", func(t *testing.T) {
		txns := []Tx{
			ovcMintTx(maxInt64-1, "a"),
			ovcMintTx(1, "b"),
		}
		state := xov2StateWithTxns(t, map[string]int64{"a": maxInt64 - 1, "b": 1}, maxInt64, txns, 0)
		l, _, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, state)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a maxInt64-sum state failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("balance(a) after restore = %d, want maxInt64-1", got)
		}
		if got := l.BalanceUnits("b"); got != 1 {
			t.Errorf("balance(b) after restore = %d, want 1", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after restore = %d, want maxInt64", got)
		}
		checkLedgerInvariants(t, l, "after maxInt64-sum restore")
		ovcAssertAuditMatchesTxns(t, l)

		// The next mint is rejected by the int64 ceiling, and a transfer works.
		if _, err := l.MintWithControls("protocol", "c", 0.000001, "past ceiling", "restore-ceil-overflow", 0); !errors.Is(err, errLedgerOverflow) {
			t.Errorf("mint past maxInt64 after restore error = %v, want errLedgerOverflow", err)
		}
		if _, err := l.TransferWithControls("a", "c", 0.000001, TransferOptions{IdempotencyKey: "restore-ceil-move", Nonce: 1}); err != nil {
			t.Fatalf("transfer after maxInt64-sum restore rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-2 {
			t.Errorf("balance(a) after transfer = %d, want maxInt64-2", got)
		}
	})

	t.Run("legacy one-unit sub-token loads and below-one-unit dust refuses", func(t *testing.T) {
		// 1e-6 tokens is exactly one base unit at six decimals: a "sub-token"
		// legacy balance that is representable must load.
		okState := ovcLegacyState(map[string]float64{"a": 1, "dust": 0.000001}, 1.000001, nil, "")
		l, _, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, okState)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a representable legacy sub-unit balance failed: %v", err)
		}
		if got := l.BalanceUnits("dust"); got != 1 {
			t.Errorf("balance(dust) after restore = %d, want 1 unit", got)
		}
		if got := l.BalanceUnits("a"); got != 1_000_000 {
			t.Errorf("balance(a) after restore = %d, want 1000000", got)
		}
		if got := supplyUnitsOf(t, l); got != 1_000_001 {
			t.Errorf("total supply after restore = %d, want 1000001", got)
		}
		checkLedgerInvariants(t, l, "after representable legacy sub-unit restore")

		// 1e-7 is below one base unit: the whole snapshot is refused, not just
		// the dust account dropped, and the live ledger is preserved.
		l2, before2, backupPath2 := ovcNewRestoreFixture(t)
		badState := ovcLegacyState(map[string]float64{"a": 1, "dust": 0.0000001}, 1.0000001, nil, "")
		ovcWriteBackup(t, backupPath2, badState)
		ovcAssertRestoreRejected(t, l2, before2, backupPath2, "unrepresentable legacy dust")
	})

	t.Run("legacy last-digit fraction is quantized to the asset precision", func(t *testing.T) {
		// Current behavior, documented rather than recommended: a legacy float
		// balance is quantized to six decimals, so 1.0000004 loads as exactly
		// one unit and the 4e-7 fraction is dropped. Operators should use
		// units-based snapshots (or a consistent Backup/Restore from the same
		// asset precision) to avoid relying on this rounding.
		state := ovcLegacyState(map[string]float64{"a": 1.0000004}, 1.0000004, nil, "")
		l, _, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, state)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a legacy last-digit fraction failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != 1_000_000 {
			t.Errorf("balance(a) after quantized legacy restore = %d, want 1000000 (4e-7 rounded away)", got)
		}
		if got := supplyUnitsOf(t, l); got != 1_000_000 {
			t.Errorf("total supply after quantized legacy restore = %d, want 1000000", got)
		}
		checkLedgerInvariants(t, l, "after quantized legacy restore")
	})
}

// TestFuzzLoadMaxSupplyInvariants fuzzes the load verdict against an independent
// oracle: a state is loadable iff every balance is non-negative, the big.Int
// sum fits in int64 and equals total_supply, and either the cap is
// non-positive or the total does not exceed it. On accept it also pins the
// write-side ceiling: a one-unit mint is rejected exactly when the supply is at
// maxInt64 or at a positive cap, and accepted otherwise. On reject it requires
// an invariant-specific error and a nil ledger, and it never reports a false
// accept for an inconsistent state.
func FuzzLoadMaxSupplyInvariants(f *testing.F) {
	f.Add(int64(1000), int64(2000), int64(3000), int64(0))
	f.Add(int64(0), int64(0), int64(0), int64(0))
	f.Add(maxInt64, int64(0), maxInt64, maxInt64)
	f.Add(maxInt64-1, int64(1), maxInt64, int64(0))
	f.Add(maxInt64-1, int64(1), maxInt64, int64(999))
	f.Add(int64(1000), int64(0), int64(1000), int64(1000))
	f.Add(int64(1000), int64(0), int64(1000), int64(999))
	f.Add(int64(1000), int64(0), int64(1000), int64(-1))
	f.Add(int64(1000), int64(0), int64(1000), minInt64)
	f.Add(minInt64, int64(0), minInt64, int64(0))
	f.Fuzz(func(t *testing.T, a, b, total, maxSupply int64) {
		balances := map[string]int64{"a": a, "b": b}
		state := xov2StateWithMaxSupply(balances, total, maxSupply)
		capActive := maxSupply > 0
		negativeCap := maxSupply < 0
		// A negative cap is invalid policy, not unbounded: it must be rejected
		// even when the balances are consistent with the total.
		wantAccept := ovcUnitsVerdict(balances, total) && !negativeCap && (!capActive || total <= maxSupply)

		dir := t.TempDir()
		path := filepath.Join(dir, "state.json")
		writeStateFile(t, dir, "state.json", state)

		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if wantAccept {
			if err != nil {
				t.Fatalf("loading a consistent state (a=%d b=%d total=%d maxSupply=%d) failed: %v", a, b, total, maxSupply, err)
			}
			if got := l.BalanceUnits("a"); got != a {
				t.Errorf("balance(a) = %d, want %d", got, a)
			}
			if got := l.BalanceUnits("b"); got != b {
				t.Errorf("balance(b) = %d, want %d", got, b)
			}
			if got := supplyUnitsOf(t, l); got != total {
				t.Errorf("total supply = %d, want %d", got, total)
			}
			checkLedgerInvariants(t, l, "after fuzz load")

			atCeiling := total == maxInt64 || (capActive && total == maxSupply)
			before := xov2CaptureControlView(t, l)
			_, err := l.MintWithControls("protocol", "c", 0.000001, "one unit", "fuzz-mint", 0)
			if atCeiling {
				if err == nil {
					t.Fatalf("mint of 1 unit succeeded at the ceiling (total=%d maxSupply=%d), want rejection", total, maxSupply)
				}
				xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint at ceiling")
			} else {
				if err != nil {
					t.Fatalf("mint of 1 unit below the ceiling (total=%d maxSupply=%d) was rejected: %v", total, maxSupply, err)
				}
				if got := supplyUnitsOf(t, l); got != total+1 {
					t.Errorf("total supply after mint = %d, want %d", got, total+1)
				}
			}
			return
		}

		if err == nil {
			t.Fatalf("accepted an inconsistent state (a=%d b=%d total=%d maxSupply=%d)", a, b, total, maxSupply)
		}
		if l != nil {
			t.Errorf("NewPersistentLedger returned a non-nil ledger with a load error for a=%d b=%d total=%d maxSupply=%d: %v", a, b, total, maxSupply, err)
		}
		msg := err.Error()
		negative := a < 0 || b < 0
		switch {
		case negative:
			if !strings.Contains(msg, "negative") {
				t.Errorf("error %q does not report the negative balance", msg)
			}
		case !ovcUnitsVerdict(balances, total):
			if !strings.Contains(msg, "sum of balances") && !strings.Contains(msg, "exceeds max supply") && !strings.Contains(msg, "overflows the int64 total") {
				t.Errorf("error %q does not report the balance-sum or max-supply invariant", msg)
			}
		case negativeCap && ovcUnitsVerdict(balances, total):
			if !strings.Contains(msg, "negative max supply") {
				t.Errorf("error %q does not report the negative max supply policy", msg)
			}
		case capActive && total > maxSupply:
			if !strings.Contains(msg, "exceeds max supply") {
				t.Errorf("error %q does not report the max-supply violation for a consistent state", msg)
			}
		default:
			t.Errorf("state was inconsistent but the error %q matches no documented invariant", msg)
		}
	})
}
