package token

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Negative MaxSupplyUnits is invalid policy, not an "unlimited" sentinel: both
// the load path and the write path treat a non-positive cap as unbounded, so a
// state or policy carrying a negative cap would silently disable the ceiling.
// These tests pin the rejection at every entry point that installs an asset
// policy (NewPersistentLedger/loadState, Restore, SetAssetPolicy) while pinning
// that zero (the documented unbounded sentinel) and every valid positive cap
// still load, including the int64 extremes.
//
// The rejection fires in validateLedgerState, which normalizePersistentState
// runs for both loadState and Restore, so a rejected state leaves the live
// ledger, the state file and the audit log untouched.

func TestLoadRejectsNegativeMaxSupplyUnits(t *testing.T) {
	for _, maxSupply := range []int64{-1, -1_000_000, minInt64} {
		t.Run(fmt.Sprintf("cap_%d", maxSupply), func(t *testing.T) {
			state := xov2StateWithMaxSupply(map[string]int64{"a": 1000, "b": 0}, 1000, maxSupply)
			if !ovcUnitsVerdict(state.BalancesUnits, state.TotalSupplyUnits) {
				t.Fatalf("fixture violates its own invariants")
			}
			path := writeStateFile(t, t.TempDir(), "state.json", state)
			l, err := NewPersistentLedger("MHC", "protocol", path, "")
			if err == nil {
				t.Fatalf("loading a state with negative max supply %d succeeded; want rejection", maxSupply)
			}
			if l != nil {
				t.Errorf("NewPersistentLedger returned a non-nil ledger with a load error: %+v", l)
			}
			if !strings.Contains(err.Error(), "negative max supply") {
				t.Errorf("error %q does not report the negative max supply policy", err)
			}
			if strings.Contains(err.Error(), "exceeds max supply") {
				t.Errorf("error %q reports a cap-exceeded violation instead of the negative-cap policy error", err)
			}
			// A rejected load must not rewrite the state file.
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
	}
}

func TestRestoreRejectsNegativeMaxSupplyUnitsAndPreservesLiveLedger(t *testing.T) {
	l, before, backupPath := ovcNewRestoreFixture(t)
	// Internally consistent snapshot (balances sum to the total) whose cap is
	// negative: it must be refused before any install, leaving the live ledger
	// and both raw files byte-identical and the pre-restore keyed tx replayable.
	state := xov2StateWithMaxSupply(
		map[string]int64{"seed": 987_500_000, "alice": 12_500_000},
		1_000_000_000,
		-1,
	)
	ovcWriteBackup(t, backupPath, state)
	ovcAssertRestoreRejected(t, l, before, backupPath, "negative max supply")
}

func TestSetAssetPolicyRejectsNegativeMaxSupplyUnits(t *testing.T) {
	t.Run("in-memory ledger keeps its previous policy", func(t *testing.T) {
		l := NewLedger("MHC", "protocol")
		if err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: 1_000_000_000}); err != nil {
			t.Fatalf("set positive cap: %v", err)
		}
		if _, err := l.MintWithControls("protocol", "a", 100, "seed", "seed-key", 0); err != nil {
			t.Fatalf("seed mint: %v", err)
		}
		before := l.Snapshot()

		err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: -1})
		if err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Fatalf("SetAssetPolicy(negative cap) error = %v, want a max-supply policy rejection", err)
		}

		after := l.Snapshot()
		if got := after["asset"].(Asset); got.MaxSupplyUnits != 1_000_000_000 {
			t.Errorf("asset max supply after rejected policy = %d, want the previous 1000000000", got.MaxSupplyUnits)
		}
		if !reflect.DeepEqual(after["balances_units"], before["balances_units"]) {
			t.Error("a rejected SetAssetPolicy changed balances")
		}
		if after["total_supply_units"] != before["total_supply_units"] {
			t.Errorf("total supply after rejected policy = %v, want %v", after["total_supply_units"], before["total_supply_units"])
		}

		// The retained cap still applies: the next mint past it is rejected by
		// the cap, not by the (now absent) negative-cap acceptance.
		if _, err := l.MintWithControls("protocol", "b", 2000, "past cap", "cap-overflow", 0); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Errorf("mint past the retained cap error = %v, want a max-supply rejection", err)
		}
	})

	t.Run("persistent ledger leaves the state file and policy untouched", func(t *testing.T) {
		dir := t.TempDir()
		l, err := NewPersistentLedger("MHC", "protocol", filepath.Join(dir, "state.json"), filepath.Join(dir, "audit.jsonl"))
		if err != nil {
			t.Fatalf("open persistent ledger: %v", err)
		}
		if err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: 1_000_000_000}); err != nil {
			t.Fatalf("set positive cap: %v", err)
		}
		if _, err := l.MintWithControls("protocol", "a", 100, "seed", "seed-key", 0); err != nil {
			t.Fatalf("seed mint: %v", err)
		}
		before := l.Snapshot()
		raw, readErr := os.ReadFile(l.statePath)
		if readErr != nil {
			t.Fatalf("read state file: %v", readErr)
		}

		if err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: -1}); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Fatalf("SetAssetPolicy(negative cap) error = %v, want a max-supply policy rejection", err)
		}

		after := l.Snapshot()
		if got := after["asset"].(Asset); got.MaxSupplyUnits != 1_000_000_000 {
			t.Errorf("asset max supply after rejected policy = %d, want the previous 1000000000", got.MaxSupplyUnits)
		}
		if !reflect.DeepEqual(after["balances_units"], before["balances_units"]) {
			t.Error("a rejected SetAssetPolicy changed balances")
		}
		rawAfter, readErr := os.ReadFile(l.statePath)
		if readErr != nil {
			t.Fatalf("re-read state file: %v", readErr)
		}
		if string(raw) != string(rawAfter) {
			t.Error("a rejected SetAssetPolicy rewrote the state file")
		}
	})

	t.Run("positive cap below total is still rejected", func(t *testing.T) {
		l := NewLedger("MHC", "protocol")
		if err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: 1_000_000_000}); err != nil {
			t.Fatalf("set positive cap: %v", err)
		}
		if _, err := l.MintWithControls("protocol", "a", 1000, "seed", "seed-key", 0); err != nil {
			t.Fatalf("seed mint: %v", err)
		}
		err := l.SetAssetPolicy(Asset{Symbol: "MHC", Decimals: 6, MaxSupplyUnits: 999})
		if err == nil || !strings.Contains(err.Error(), "max supply below current total supply") {
			t.Errorf("SetAssetPolicy(cap below total) error = %v, want the max-supply-below-total rejection", err)
		}
	})
}

// TestLoadAcceptsZeroCapAndExtremeValidStates pins that the negative-cap
// rejection does not disturb valid policies: zero (unbounded), maxInt64 caps
// and maxInt64 totals all still load, with the next mint rejected exactly as
// before (by the positive cap when one is set, by the int64 ceiling otherwise).
func TestLoadAcceptsZeroCapAndExtremeValidStates(t *testing.T) {
	t.Run("zero cap is unbounded and loads", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": 1000}, 1000, 0)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading a zero-cap state failed: %v", err)
		}
		if got := l.Asset().MaxSupplyUnits; got != 0 {
			t.Errorf("asset max supply = %d, want 0 (unbounded sentinel)", got)
		}
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "unbounded mint", "zero-cap-mint", 0); err != nil {
			t.Errorf("mint with a zero cap rejected: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != 1001 {
			t.Errorf("total supply after mint = %d, want 1001", got)
		}
	})

	t.Run("maxInt64 supply with zero cap loads and the ceiling rejects the next mint", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": maxInt64}, maxInt64, 0)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading an uncapped maxInt64 state failed: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply = %d, want maxInt64", got)
		}
		before := xov2CaptureControlView(t, l)
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "past ceiling", "ceil-overflow", 0); !errors.Is(err, errLedgerOverflow) {
			t.Errorf("mint past maxInt64 error = %v, want errLedgerOverflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint at maxInt64")
	})

	t.Run("maxInt64 supply at a maxInt64 cap loads and the cap rejects the next mint", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": maxInt64}, maxInt64, maxInt64)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		l, err := NewPersistentLedger("MHC", "protocol", path, "")
		if err != nil {
			t.Fatalf("loading a maxInt64-capped maxInt64 state failed: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply = %d, want maxInt64", got)
		}
		if _, err := l.MintWithControls("protocol", "b", 0.000001, "past cap", "cap-overflow", 0); err == nil || !strings.Contains(err.Error(), "max supply") {
			t.Errorf("mint past the maxInt64 cap error = %v, want a max-supply rejection", err)
		}
	})

	t.Run("positive cap below the total still reports the cap-exceeded error", func(t *testing.T) {
		state := xov2StateWithMaxSupply(map[string]int64{"a": maxInt64}, maxInt64, maxInt64-1)
		path := writeStateFile(t, t.TempDir(), "state.json", state)
		if _, err := NewPersistentLedger("MHC", "protocol", path, ""); err == nil || !strings.Contains(err.Error(), "exceeds max supply") {
			t.Errorf("loading a state above a positive cap error = %v, want the cap-exceeded rejection", err)
		}
	})
}