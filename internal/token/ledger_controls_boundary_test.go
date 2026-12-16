package token

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// This file extends the #562 coverage beyond the plain Mint/Transfer/Burn/
// Migrate wrappers to the five control-enabled public entry points
// (MintWithControls, TransferWithControls, BurnWithControls,
// MigrateWithDualSignatureControls and
// MigrateWithDualSignatureCryptographic) at the int64 boundaries.
//
// It is test-only: ledger.go and every pre-existing test file are untouched.
// The helpers here build fixtures that land exactly on maxInt64 by using the
// same near-ceiling bulk mint plus an exact headroom fill that
// TestMintNearMaxInt64_FillThenReject uses, because the float64 amount API
// cannot express an arbitrary unit count within ~500 units of 2^63: the ULP of
// a float64 near 9.2e12 tokens is about 0.00098 tokens, i.e. ~980 base units.
// Exact-ceiling states are therefore constructed as a bulk mint that lands
// within a few thousand units of the ceiling plus one exact fill of the small
// remainder.
//
// Two deliberate asymmetries are documented in the assertions rather than
// hidden:
//   - On a consistent ledger a destination overflow is unreachable: the sum
//     invariant means destination + source <= total supply, so a destination
//     that would overflow int64 implies the supply already overflowed. The
//     destination guard is still pinned with the test-only inconsistent fixture
//     (the same defense-in-depth role TestTransferOverflowRejected plays for
//     the plain wrapper), and the comment says so.
//   - A burn or migration that would underflow the *supply* is likewise
//     unreachable on a consistent ledger, because the source balance is part
//     of the supply. The supply-underflow reject path is pinned with the
//     inconsistent fixture, matching TestBurnUnderflowRejected.

const xov2Minter = "protocol"

// xov2MintExactUnitsOnEmpty mints exactly `units` base units into `to` on an
// otherwise empty ledger, landing exactly on the requested supply. It requires
// the ledger to start empty: the bulk near-ceiling mint assumes no prior supply.
func xov2MintExactUnitsOnEmpty(t *testing.T, l *Ledger, to string, units int64) {
	t.Helper()
	if units <= 0 {
		t.Fatalf("xov2MintExactUnitsOnEmpty: non-positive target %d", units)
	}
	bulk, err := l.AmountToUnits(nearMaxTokens)
	if err != nil {
		t.Fatalf("AmountToUnits(nearMaxTokens): %v", err)
	}
	if units < bulk {
		amount := float64(units) / 1e6
		got, err := l.AmountToUnits(amount)
		if err != nil || got != units {
			t.Fatalf("cannot mint exactly %d units: amount %v converts to %d (err %v)", units, amount, got, err)
		}
		if _, err := l.Mint(xov2Minter, to, amount, "exact seed"); err != nil {
			t.Fatalf("mint %d units: %v", units, err)
		}
		return
	}
	if _, err := l.Mint(xov2Minter, to, nearMaxTokens, "near ceiling"); err != nil {
		t.Fatalf("near-ceiling mint: %v", err)
	}
	if units == bulk {
		if got := l.BalanceUnits(to); got != units {
			t.Fatalf("balance(%q) = %d, want exactly %d", to, got, units)
		}
		return
	}
	headroom := units - bulk
	if headroom > 1_000_000 {
		t.Fatalf("headroom %d is outside the exact-fill window (bulk %d, target %d)", headroom, bulk, units)
	}
	fill := float64(headroom) / 1e6
	if got, err := l.AmountToUnits(fill); err != nil || got != headroom {
		t.Fatalf("headroom amount %v converts to %d, want %d (err %v)", fill, got, headroom, err)
	}
	if _, err := l.Mint(xov2Minter, to, fill, "headroom fill"); err != nil {
		t.Fatalf("headroom mint: %v", err)
	}
	if got := l.BalanceUnits(to); got != units {
		t.Fatalf("balance(%q) = %d, want exactly %d", to, got, units)
	}
	if got := supplyUnitsOf(t, l); got != units {
		t.Fatalf("supply = %d, want exactly %d", got, units)
	}
}

// xov2ControlView is the observable state of a ledger plus its two durable
// indexes, used to prove a rejected control call changed nothing.
type xov2ControlView struct {
	balances    map[string]int64
	totalSupply int64
	txCount     int
	idempotency map[string]Tx
	nonces      map[string]uint64
}

func xov2CaptureControlView(t *testing.T, l *Ledger) xov2ControlView {
	t.Helper()
	snap := l.Snapshot()
	balances, ok := snap["balances_units"].(map[string]int64)
	if !ok {
		t.Fatalf("snapshot balances_units has type %T, want map[string]int64", snap["balances_units"])
	}
	supply, ok := snap["total_supply_units"].(int64)
	if !ok {
		t.Fatalf("snapshot total_supply_units has type %T, want int64", snap["total_supply_units"])
	}
	txCount, ok := snap["tx_count"].(int)
	if !ok {
		t.Fatalf("snapshot tx_count has type %T, want int", snap["tx_count"])
	}
	return xov2ControlView{
		balances:    cloneInt64Map(balances),
		totalSupply: supply,
		txCount:     txCount,
		idempotency: cloneTxMap(l.idempotency),
		nonces:      cloneUint64Map(l.nonces),
	}
}

func xov2AssertControlViewSame(t *testing.T, before, after xov2ControlView, context string) {
	t.Helper()
	if after.totalSupply != before.totalSupply {
		t.Errorf("%s: total supply changed %d -> %d", context, before.totalSupply, after.totalSupply)
	}
	if after.txCount != before.txCount {
		t.Errorf("%s: tx_count changed %d -> %d (a rejected call appended a transaction)", context, before.txCount, after.txCount)
	}
	if !equalInt64Maps(before.balances, after.balances) {
		for account := range before.balances {
			if before.balances[account] != after.balances[account] {
				t.Errorf("%s: balance(%q) changed %d -> %d", context, account, before.balances[account], after.balances[account])
			}
		}
		for account := range after.balances {
			if _, ok := before.balances[account]; !ok {
				t.Errorf("%s: rejected call added account %q with balance %d", context, account, after.balances[account])
			}
		}
	}
	if !equalTxMaps(before.idempotency, after.idempotency) {
		t.Errorf("%s: idempotency index changed (entries %d -> %d)", context, len(before.idempotency), len(after.idempotency))
	}
	if !equalUint64Maps(before.nonces, after.nonces) {
		t.Errorf("%s: nonce high-water marks changed: before=%v after=%v", context, before.nonces, after.nonces)
	}
}

func equalInt64Maps(a, b map[string]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func equalTxMaps(a, b map[string]Tx) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		other, ok := b[k]
		if !ok || other != v {
			return false
		}
	}
	return true
}

func equalUint64Maps(a, b map[string]uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// xov2BundleFor builds a valid cryptographic migration bundle for the exact
// amount the ledger will convert, so the signature covers the same units the
// ledger applies.
func xov2BundleFor(t *testing.T, l *Ledger, legacy, pqc string, amount float64, memo, key string, nonce uint64) MigrationSignatureBundle {
	t.Helper()
	units, err := l.AmountToUnits(amount)
	if err != nil {
		t.Fatalf("AmountToUnits(%v): %v", amount, err)
	}
	digest, err := MigrationSigningDigest(l.asset.Symbol, legacy, pqc, units, memo, key, nonce)
	if err != nil {
		t.Fatalf("MigrationSigningDigest: %v", err)
	}
	return buildValidBundle(t, digest)
}

// xov2FlipSignatureByte flips the final byte of a base64-encoded PQC signature,
// producing a structurally valid but cryptographically wrong signature.
func xov2FlipSignatureByte(t *testing.T, bundle MigrationSignatureBundle) MigrationSignatureBundle {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(bundle.PQCSignature)
	if err != nil {
		t.Fatalf("decode PQC signature: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("PQC signature is empty")
	}
	raw[len(raw)-1] ^= 0xFF
	bundle.PQCSignature = base64.StdEncoding.EncodeToString(raw)
	return bundle
}

// TestControlsMintBoundaryAtSupplyCeiling pins MintWithControls at the exact
// int64 supply ceiling: the last unit below the ceiling is accepted, one more
// unit is rejected by checkedAddInt64 on the total supply with a zero-value Tx
// and no mutation of balances, supply, the idempotency index or the nonce
// high-water mark.
func TestControlsMintBoundaryAtSupplyCeiling(t *testing.T) {
	for _, target := range []int64{maxInt64 - 1, maxInt64} {
		t.Run(fmt.Sprintf("supply_%d", target), func(t *testing.T) {
			l := NewLedger("MHC", xov2Minter)
			xov2MintExactUnitsOnEmpty(t, l, "a", target)
			if got := supplyUnitsOf(t, l); got != target {
				t.Fatalf("fixture supply = %d, want %d", got, target)
			}

			// Positive: when one unit of headroom remains, filling it lands
			// exactly on maxInt64 and the same call shape then rejects.
			if target == maxInt64-1 {
				tx, err := l.MintWithControls(xov2Minter, "b", 0.000001, "fill last unit", "fill-key", 0)
				if err != nil {
					t.Fatalf("mint filling the last unit rejected: %v", err)
				}
				if tx.AmountUnits != 1 {
					t.Fatalf("fill tx units = %d, want 1", tx.AmountUnits)
				}
				if got := supplyUnitsOf(t, l); got != maxInt64 {
					t.Fatalf("supply after fill = %d, want maxInt64", got)
				}
				if got := l.BalanceUnits("b"); got != 1 {
					t.Errorf("balance(b) after fill = %d, want 1", got)
				}
			}

			// Negative: one more unit must be rejected, not wrapped.
			before := xov2CaptureControlView(t, l)
			tx, err := l.MintWithControls(xov2Minter, "b", 0.000001, "past ceiling", "overflow-key", 1)
			if !errors.Is(err, errLedgerOverflow) {
				t.Fatalf("mint past maxInt64 error = %v, want errors.Is(err, errLedgerOverflow)", err)
			}
			if tx != (Tx{}) {
				t.Errorf("rejected mint returned a non-zero Tx: %+v", tx)
			}
			xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint past maxInt64")
			if !strings.Contains(err.Error(), "total supply") {
				t.Errorf("error %q does not identify the total-supply overflow", err)
			}
			// The rejected call must not consume the nonce or persist the key.
			if got := l.nonces[xov2Minter]; got != 0 {
				t.Errorf("nonce high-water = %d after a rejected mint, want 0 (rejected call must not consume nonce 1)", got)
			}
			if _, ok := l.idempotency["overflow-key"]; ok {
				t.Error("rejected mint persisted idempotency key overflow-key")
			}
			// A retry with the same key still fails for the supply reason, not
			// because the key was burned.
			if _, err := l.MintWithControls(xov2Minter, "b", 0.000001, "past ceiling retry", "overflow-key", 2); !errors.Is(err, errLedgerOverflow) {
				t.Errorf("retry with the same key after rejection = %v, want errLedgerOverflow", err)
			}
			checkLedgerInvariants(t, l, "after rejected mint past maxInt64")
		})
	}
}

// TestControlsMintBoundaryAtBalanceCeiling pins the balance-side checked add:
// minting into an account already holding maxInt64 must be rejected by the
// per-account guard (which fires before the supply guard when both would
// overflow), with no wrap and no mutation. The second subtest shows the other
// order: a destination with room but a total supply already at maxInt64 is
// rejected by the supply guard instead.
func TestControlsMintBoundaryAtBalanceCeiling(t *testing.T) {
	t.Run("mint into full account fires balance guard first", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		xov2MintExactUnitsOnEmpty(t, l, "a", maxInt64)
		before := xov2CaptureControlView(t, l)
		_, err := l.MintWithControls(xov2Minter, "a", 0.000001, "overflow balance", "bal-key", 0)
		if !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("mint into maxInt64 account error = %v, want errLedgerOverflow", err)
		}
		if !strings.Contains(err.Error(), "overflow the int64 balance") {
			t.Errorf("error %q does not report the balance overflow (the supply guard must not mask it)", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint into full account")
	})

	t.Run("supply at ceiling with room in destination fires supply guard", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		xov2MintExactUnitsOnEmpty(t, l, "a", maxInt64-1)
		if _, err := l.Mint(xov2Minter, "b", 0.000001, "seed b"); err != nil {
			t.Fatalf("seed b: %v", err)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Fatalf("fixture supply = %d, want maxInt64", got)
		}
		before := xov2CaptureControlView(t, l)
		_, err := l.MintWithControls(xov2Minter, "b", 0.000001, "overflow supply", "sup-key", 0)
		if !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("mint at supply ceiling error = %v, want errLedgerOverflow", err)
		}
		if !strings.Contains(err.Error(), "total supply") {
			t.Errorf("error %q does not identify the total-supply overflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected mint at supply ceiling")
	})
}

// TestControlsTransferBoundaryAtCeiling drives TransferWithControls through a
// consistent maxInt64 supply: a near-ceiling transfer leaves an exact small
// remainder, moving it back lands exactly on the ceiling, and a large transfer
// from a small balance is rejected as insufficient balance (the subtraction is
// representable, so no wrap is possible). The destination-overflow and
// checkedSub-underflow guards are pinned with the test-only inconsistent
// fixture, matching the notes in TestTransferOverflowRejected and
// TestMigrationUnderflowRejected, because a consistent non-negative ledger
// cannot reach either branch.
func TestControlsTransferBoundaryAtCeiling(t *testing.T) {
	t.Run("large transfer leaves an exact remainder and returns", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		xov2MintExactUnitsOnEmpty(t, l, "a", maxInt64)

		bulk, err := l.AmountToUnits(nearMaxTokens)
		if err != nil {
			t.Fatalf("AmountToUnits(nearMaxTokens): %v", err)
		}
		remainder := maxInt64 - bulk
		if remainder <= 0 || remainder > 1_000_000 {
			t.Fatalf("fixture: remainder %d outside the exact-transfer window", remainder)
		}

		if _, err := l.TransferWithControls("a", "b", nearMaxTokens, TransferOptions{Memo: "bulk out", IdempotencyKey: "t-bulk", Nonce: 1}); err != nil {
			t.Fatalf("bulk transfer out of ceiling rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != remainder {
			t.Errorf("balance(a) after bulk transfer = %d, want remainder %d", got, remainder)
		}
		if got := l.BalanceUnits("b"); got != bulk {
			t.Errorf("balance(b) after bulk transfer = %d, want %d", got, bulk)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after bulk transfer = %d, want %d (flat)", got, maxInt64)
		}
		checkLedgerInvariants(t, l, "after bulk transfer out of ceiling")

		// Moving the bulk back returns the source exactly to the ceiling.
		if _, err := l.TransferWithControls("b", "a", nearMaxTokens, TransferOptions{Memo: "bulk back", IdempotencyKey: "t-back", Nonce: 2}); err != nil {
			t.Fatalf("bulk transfer back rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64 {
			t.Errorf("balance(a) after bulk transfer back = %d, want maxInt64", got)
		}
		if got := l.BalanceUnits("b"); got != 0 {
			t.Errorf("balance(b) after bulk transfer back = %d, want 0", got)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("total supply after bulk transfer back = %d, want %d (flat)", got, maxInt64)
		}

		// One unit out and one unit back also lands exactly on the ceiling.
		if _, err := l.TransferWithControls("a", "b", 0.000001, TransferOptions{Memo: "one out", IdempotencyKey: "t-one", Nonce: 3}); err != nil {
			t.Fatalf("one-unit transfer out rejected: %v", err)
		}
		if _, err := l.TransferWithControls("b", "a", 0.000001, TransferOptions{Memo: "one back", IdempotencyKey: "t-one-back", Nonce: 4}); err != nil {
			t.Fatalf("one-unit transfer back rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64 {
			t.Errorf("balance(a) after one-unit round trip = %d, want maxInt64", got)
		}
		if got := l.BalanceUnits("b"); got != 0 {
			t.Errorf("balance(b) after one-unit round trip = %d, want 0", got)
		}
	})

	t.Run("source underflow with a near-ceiling amount is insufficient balance", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		xov2MintExactUnitsOnEmpty(t, l, "a", 1000)
		before := xov2CaptureControlView(t, l)
		// nearMaxTokens converts to bulk units, far above the 1000-unit
		// balance; the subtraction is representable (it just goes negative), so
		// the insufficient-balance guard fires and no wrapped value is produced.
		if _, err := l.TransferWithControls("a", "b", nearMaxTokens, TransferOptions{Memo: "overdraw", IdempotencyKey: "t-over", Nonce: 1}); err == nil {
			t.Fatal("expected transfer of a near-ceiling amount from a 1000-unit balance to be rejected")
		} else if !strings.Contains(err.Error(), "insufficient balance") {
			t.Errorf("error = %v, want insufficient balance (not an overflow, not a wrapped balance)", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected near-ceiling overdraw")
		if got := l.BalanceUnits("a"); got != 1000 {
			t.Errorf("balance(a) after rejected transfer = %d, want 1000", got)
		}
	})

	t.Run("source checkedSub underflow is defense-in-depth on an inconsistent fixture", func(t *testing.T) {
		// With a negative source balance, checkedSubInt64 itself underflows
		// int64 for a near-max subtrahend. A consistent ledger cannot hold a
		// negative balance (load validation refuses it), so this pins the
		// guard with the same fixture style TestBurnUnderflowRejected uses.
		l := inconsistentLedger(map[string]int64{"from": minInt64 + 10, "to": 0}, 0)
		before := xov2CaptureControlView(t, l)
		if _, err := l.TransferWithControls("from", "to", 0.0001, TransferOptions{Memo: "underflow", IdempotencyKey: "t-under", Nonce: 1}); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("transfer with underflowing source error = %v, want errLedgerOverflow", err)
		} else if !strings.Contains(err.Error(), "underflow the int64 balance") {
			t.Errorf("error %q does not report the source balance underflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected source-underflow transfer")
	})

	t.Run("destination overflow is defense-in-depth on an inconsistent fixture", func(t *testing.T) {
		// Unreachable on a consistent ledger: a consistent supply implies
		// from + to <= supply, so a destination that would overflow int64
		// implies the supply already overflowed. This pins the checked add in
		// TransferWithControls with the same fixture style TestTransferOverflowRejected
		// uses for the plain wrapper.
		l := inconsistentLedger(map[string]int64{"from": 2_000_000, "to": maxInt64}, maxInt64)
		before := xov2CaptureControlView(t, l)
		_, err := l.TransferWithControls("from", "to", 2, TransferOptions{Memo: "overflow", IdempotencyKey: "toverflow", Nonce: 1})
		if !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("transfer with overflowing destination error = %v, want errLedgerOverflow", err)
		}
		if !strings.Contains(err.Error(), "overflow the int64 balance") {
			t.Errorf("error %q does not report the destination balance overflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected destination-overflow transfer")
	})
}

// TestControlsBurnBoundaryAtCeiling drives BurnWithControls through a consistent
// maxInt64 supply using the amount API's actual resolution: a bulk burn of
// nearMaxTokens units followed by an exact burn of the small remainder lands
// exactly at zero supply and zero balance. A final one-unit burn must be
// rejected as insufficient balance (the source guard), not as a supply
// underflow, and must not mutate anything. The supply-underflow reject path is
// pinned separately with the inconsistent fixture, since it is unreachable on
// a consistent ledger.
func TestControlsBurnBoundaryAtCeiling(t *testing.T) {
	t.Run("bulk burn then exact remainder lands at zero", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		xov2MintExactUnitsOnEmpty(t, l, "a", maxInt64)

		bulk, err := l.AmountToUnits(nearMaxTokens)
		if err != nil {
			t.Fatalf("AmountToUnits(nearMaxTokens): %v", err)
		}
		if bulk >= maxInt64 {
			t.Fatalf("fixture: bulk burn %d is not below the ceiling", bulk)
		}
		remainder := maxInt64 - bulk
		if remainder <= 0 || remainder > 1_000_000 {
			t.Fatalf("fixture: remainder %d outside the exact-burn window", remainder)
		}

		if _, err := l.BurnWithControls("a", nearMaxTokens, "bulk burn", "burn-bulk", 1); err != nil {
			t.Fatalf("bulk burn rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != remainder {
			t.Errorf("balance(a) after bulk burn = %d, want remainder %d", got, remainder)
		}
		if got := supplyUnitsOf(t, l); got != remainder {
			t.Errorf("supply after bulk burn = %d, want remainder %d", got, remainder)
		}

		exactRemainder := float64(remainder) / 1e6
		if got, err := l.AmountToUnits(exactRemainder); err != nil || got != remainder {
			t.Fatalf("remainder amount %v converts to %d, want %d (err %v)", exactRemainder, got, remainder, err)
		}
		if _, err := l.BurnWithControls("a", exactRemainder, "exact remainder", "burn-tail", 2); err != nil {
			t.Fatalf("exact remainder burn rejected: %v", err)
		}
		if got := l.BalanceUnits("a"); got != 0 {
			t.Errorf("balance(a) after exact burn = %d, want 0", got)
		}
		if got := supplyUnitsOf(t, l); got != 0 {
			t.Errorf("supply after exact burn = %d, want 0", got)
		}
		checkLedgerInvariants(t, l, "after burn to zero")

		// One more unit must be rejected as insufficient balance, with no
		// negative balance and no supply underflow.
		before := xov2CaptureControlView(t, l)
		if _, err := l.BurnWithControls("a", 0.000001, "past zero", "burn-over", 3); err == nil {
			t.Fatal("expected burn from a zero balance to be rejected")
		} else if strings.Contains(err.Error(), "underflow") || strings.Contains(err.Error(), "supply") {
			t.Errorf("burn from zero error = %v, want insufficient balance, not a supply underflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected burn from zero")
	})

	t.Run("supply underflow is defense-in-depth on an inconsistent fixture", func(t *testing.T) {
		// A consistent ledger cannot make the supply underflow: the burner's
		// balance is part of the supply, so a source-sufficient burn keeps the
		// supply non-negative. This pins BurnWithControls' supply subtraction.
		l := inconsistentLedger(map[string]int64{"a": 200_000}, minInt64+10)
		before := xov2CaptureControlView(t, l)
		// 0.0001 tokens at six decimals is 100000 units: larger than the
		// fixture's supply and large enough to underflow the supply subtraction.
		if _, err := l.BurnWithControls("a", 0.0001, "underflow", "burn-under", 1); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("burn with underflowing supply error = %v, want errLedgerOverflow", err)
		} else if !strings.Contains(err.Error(), "total supply") {
			t.Errorf("error %q does not identify the total-supply underflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected supply-underflow burn")
		if got := l.BalanceUnits("a"); got != 200_000 {
			t.Errorf("balance(a) after rejected burn = %d, want 200000", got)
		}
	})
}

// TestControlsMigrateBoundaryAtCeiling drives MigrateWithDualSignatureControls
// through a consistent maxInt64 supply: the large migration and the exact
// remainder migration both succeed and keep supply flat, the destination- and
// source-overflow guards are pinned with the inconsistent fixture (defense in
// depth, unreachable on a consistent ledger), and the control plane (nonce
// high-water, idempotency, disabled period, self-migration, double mapping) is
// covered with reject paths that leave state untouched.
func TestControlsMigrateBoundaryAtCeiling(t *testing.T) {
	newMigrationLedger := func(t *testing.T) *Ledger {
		t.Helper()
		l := NewLedger("MHC", xov2Minter)
		l.ConfigurePQCMigration(true, time.Time{}, false)
		xov2MintExactUnitsOnEmpty(t, l, "legacy", maxInt64)
		return l
	}

	t.Run("large migration and exact remainder keep supply flat", func(t *testing.T) {
		l := newMigrationLedger(t)
		bulk, err := l.AmountToUnits(nearMaxTokens)
		if err != nil {
			t.Fatalf("AmountToUnits(nearMaxTokens): %v", err)
		}
		remainder := maxInt64 - bulk
		if remainder <= 0 || remainder > 1_000_000 {
			t.Fatalf("fixture: remainder %d outside the exact-migration window", remainder)
		}

		tx, err := l.MigrateWithDualSignatureControls("legacy", "pqc", nearMaxTokens, "bulk migrate", true, true, "mig-bulk", 1)
		if err != nil {
			t.Fatalf("bulk migration rejected: %v", err)
		}
		if tx.AmountUnits != bulk {
			t.Fatalf("bulk migration units = %d, want %d", tx.AmountUnits, bulk)
		}
		if got := l.BalanceUnits("legacy"); got != remainder {
			t.Errorf("balance(legacy) after bulk migration = %d, want remainder %d", got, remainder)
		}
		if got := l.BalanceUnits("pqc"); got != bulk {
			t.Errorf("balance(pqc) after bulk migration = %d, want %d", got, bulk)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("supply after bulk migration = %d, want %d (flat)", got, maxInt64)
		}

		exactRemainder := float64(remainder) / 1e6
		if got, err := l.AmountToUnits(exactRemainder); err != nil || got != remainder {
			t.Fatalf("remainder amount %v converts to %d, want %d (err %v)", exactRemainder, got, remainder, err)
		}
		if _, err := l.MigrateWithDualSignatureControls("pqc", "legacy", exactRemainder, "exact remainder", true, true, "mig-tail", 2); err != nil {
			t.Fatalf("exact remainder migration rejected: %v", err)
		}
		// The remainder move adds to the leftover legacy balance and leaves
		// bulk-remainder units on pqc; the supply is unchanged throughout.
		if got, want := l.BalanceUnits("legacy"), 2*remainder; got != want {
			t.Errorf("balance(legacy) after remainder migration = %d, want %d (remainder plus the leftover from the bulk move)", got, want)
		}
		if got, want := l.BalanceUnits("pqc"), bulk-remainder; got != want {
			t.Errorf("balance(pqc) after remainder migration = %d, want %d", got, want)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("supply after remainder migration = %d, want %d (flat)", got, maxInt64)
		}
		// A single unit across the ceiling also succeeds exactly.
		if _, err := l.MigrateWithDualSignatureControls("pqc", "legacy", 0.000001, "one unit", true, true, "mig-one", 3); err != nil {
			t.Fatalf("one-unit migration rejected: %v", err)
		}
		if got, want := l.BalanceUnits("pqc"), bulk-remainder-1; got != want {
			t.Errorf("balance(pqc) after one-unit migration = %d, want %d", got, want)
		}
		if got := l.BalanceUnits("legacy"); got != 2*remainder+1 {
			t.Errorf("balance(legacy) after one-unit migration = %d, want %d", got, 2*remainder+1)
		}
		if got := supplyUnitsOf(t, l); got != maxInt64 {
			t.Errorf("supply after remainder migration = %d, want %d (flat)", got, maxInt64)
		}
		if mapped := l.migrations["legacy"]; mapped != "pqc" {
			t.Errorf("legacy mapping after two migrations = %q, want pqc (the reverse migration mapped pqc, not legacy)", mapped)
		}
		checkLedgerInvariants(t, l, "after boundary migrations")
	})

	t.Run("destination and source guards are defense-in-depth on inconsistent fixtures", func(t *testing.T) {
		// Destination overflow: unreachable on a consistent ledger for the same
		// reason as transfers.
		overflow := inconsistentLedger(map[string]int64{"legacy": 2_000_000, "pqc": maxInt64}, maxInt64)
		overflow.ConfigurePQCMigration(true, time.Time{}, false)
		before := xov2CaptureControlView(t, overflow)
		if _, err := overflow.MigrateWithDualSignatureControls("legacy", "pqc", 2, "overflow", true, true, "mig-overflow", 1); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("migration with overflowing destination error = %v, want errLedgerOverflow", err)
		} else if !strings.Contains(err.Error(), "overflow the int64 balance") {
			t.Errorf("error %q does not report the destination balance overflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, overflow), "after rejected destination-overflow migration")
		if mapped, ok := overflow.migrations["legacy"]; ok {
			t.Errorf("rejected migration marked legacy as mapped to %q", mapped)
		}

		// Source underflow: unreachable on a consistent ledger because the
		// source balance is part of the supply.
		underflow := inconsistentLedger(map[string]int64{"legacy": minInt64 + 10, "pqc": 0}, 0)
		underflow.ConfigurePQCMigration(true, time.Time{}, false)
		before = xov2CaptureControlView(t, underflow)
		if _, err := underflow.MigrateWithDualSignatureControls("legacy", "pqc", 0.0001, "underflow", true, true, "mig-under", 1); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("migration with underflowing source error = %v, want errLedgerOverflow", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, underflow), "after rejected source-underflow migration")
	})
}

// TestControlsMigrateCryptographicBoundaryAtCeiling covers the cryptographic
// dual-signature entry point at the same ceilings, with a freshly signed bundle
// per operation, plus the reject paths: a tampered signature, a bundle bound to
// a different amount, a nonce replay, and a non-positive amount that is
// rejected before any signature is consulted.
func TestControlsMigrateCryptographicBoundaryAtCeiling(t *testing.T) {
	l := NewLedger("MHC", xov2Minter)
	l.ConfigurePQCMigration(true, time.Time{}, false)
	xov2MintExactUnitsOnEmpty(t, l, "legacy", maxInt64)

	bulk, err := l.AmountToUnits(nearMaxTokens)
	if err != nil {
		t.Fatalf("AmountToUnits(nearMaxTokens): %v", err)
	}
	remainder := maxInt64 - bulk
	if remainder <= 0 || remainder > 1_000_000 {
		t.Fatalf("fixture: remainder %d outside the exact-migration window", remainder)
	}

	// Large migration with a valid bundle.
	bundle := xov2BundleFor(t, l, "legacy", "pqc", nearMaxTokens, "crypto bulk", "crypto-bulk", 1)
	tx, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", nearMaxTokens, "crypto bulk", bundle, "crypto-bulk", 1)
	if err != nil {
		t.Fatalf("cryptographic bulk migration rejected: %v", err)
	}
	if tx.AmountUnits != bulk {
		t.Errorf("cryptographic bulk migration units = %d, want %d", tx.AmountUnits, bulk)
	}
	if got := l.BalanceUnits("legacy"); got != remainder {
		t.Errorf("balance(legacy) after bulk crypto migration = %d, want remainder %d", got, remainder)
	}
	if got := supplyUnitsOf(t, l); got != maxInt64 {
		t.Errorf("supply after bulk crypto migration = %d, want %d (flat)", got, maxInt64)
	}

	// Exact remainder with a bundle for the remainder amount.
	exactRemainder := float64(remainder) / 1e6
	tailBundle := xov2BundleFor(t, l, "pqc", "legacy", exactRemainder, "crypto tail", "crypto-tail", 2)
	if _, err := l.MigrateWithDualSignatureCryptographic("pqc", "legacy", exactRemainder, "crypto tail", tailBundle, "crypto-tail", 2); err != nil {
		t.Fatalf("cryptographic exact-remainder migration rejected: %v", err)
	}
	if got := l.BalanceUnits("legacy"); got != 2*remainder {
		t.Errorf("balance(legacy) after remainder crypto migration = %d, want %d", got, 2*remainder)
	}
	if got := l.BalanceUnits("pqc"); got != bulk-remainder {
		t.Errorf("balance(pqc) after remainder crypto migration = %d, want %d", got, bulk-remainder)
	}

	// One-unit moves across the ceiling, then tamper/replay rejects.
	oneUnit := 0.000001
	tampered := xov2BundleFor(t, l, "legacy", "pqc", oneUnit, "tamper", "tamper-key", 3)
	tampered = xov2FlipSignatureByte(t, tampered)
	before := xov2CaptureControlView(t, l)
	if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", oneUnit, "tamper", tampered, "tamper-key", 3); err == nil {
		t.Fatal("expected tampered cryptographic migration to be rejected")
	}
	xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected tampered cryptographic migration")

	// Bundle bound to a different amount: the digest mismatch must reject.
	wrongAmountBundle := xov2BundleFor(t, l, "legacy", "pqc", 2, "wrong amount", "wrong-amount-key", 4)
	before = xov2CaptureControlView(t, l)
	if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", oneUnit, "wrong amount", wrongAmountBundle, "wrong-amount-key", 4); err == nil {
		t.Fatal("expected migration with a bundle for a different amount to be rejected")
	}
	xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected wrong-amount cryptographic migration")

	// Nonce replay with a valid bundle but a fresh idempotency key: the
	// nonce high-water for the legacy account rejects the repeat before any
	// balance work. (Reusing the same key would hit the idempotency index
	// first and return the original transaction, which is a different
	// control path pinned in TestControlsRejectPathsAndIdempotencySemantics.)
	replayBundle := xov2BundleFor(t, l, "legacy", "pqc", oneUnit, "replay", "replay-key-2", 5)
	if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", oneUnit, "replay", replayBundle, "replay-key-2", 5); err != nil {
		t.Fatalf("first replay-key migration rejected: %v", err)
	}
	before = xov2CaptureControlView(t, l)
	replayBundle2 := xov2BundleFor(t, l, "legacy", "pqc", oneUnit, "replay", "replay-key-3", 5)
	if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", oneUnit, "replay", replayBundle2, "replay-key-3", 5); err == nil {
		t.Fatal("expected cryptographic nonce replay to be rejected")
	} else if !strings.Contains(err.Error(), "replay detected") {
		t.Errorf("cryptographic nonce replay error = %v, want replay detected", err)
	}
	xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected cryptographic nonce replay")

	// Non-positive amounts are rejected during conversion, before signature
	// verification; an empty bundle therefore cannot smuggle a negative
	// migration through.
	for _, amount := range []float64{0, -1, -0.000001, math.NaN(), math.Inf(1), math.Inf(-1)} {
		before = xov2CaptureControlView(t, l)
		if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", amount, "bad amount", MigrationSignatureBundle{}, "bad-amount-key", 6); err == nil {
			t.Fatalf("cryptographic migration with amount %v was accepted, want rejection", amount)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), fmt.Sprintf("after rejected cryptographic amount %v", amount))
	}
	checkLedgerInvariants(t, l, "after cryptographic boundary tests")
}

// TestControlsRejectsNonPositiveAndNonFiniteAmounts pins the amount-validation
// reject path for all five control entry points: zero, negative, NaN, +/-Inf
// and values that overflow the int64 unit conversion are all rejected before
// any mutation, and none of them is reported as an int64 overflow (they are
// input-validation errors, not wrap-avoidance errors).
func TestControlsRejectsNonPositiveAndNonFiniteAmounts(t *testing.T) {
	badAmounts := []struct {
		name   string
		amount float64
	}{
		{"zero", 0},
		{"negative_one", -1},
		{"negative_sub_unit", -0.000001},
		{"negative_tiny", -1e-300},
		{"NaN", math.NaN()},
		{"positive_inf", math.Inf(1)},
		{"negative_inf", math.Inf(-1)},
		{"exceeds_int64_units", 1e300},
		{"below_one_unit", 5e-324},
	}

	for _, tc := range badAmounts {
		t.Run(tc.name, func(t *testing.T) {
			l := NewLedger("MHC", xov2Minter)
			if _, err := l.Mint(xov2Minter, "alice", 1000, "seed"); err != nil {
				t.Fatalf("seed mint: %v", err)
			}
			if _, err := l.Mint(xov2Minter, "bob", 1000, "seed"); err != nil {
				t.Fatalf("seed mint: %v", err)
			}
			l.ConfigurePQCMigration(true, time.Time{}, false)

			calls := map[string]func() (Tx, error){
				"MintWithControls": func() (Tx, error) {
					return l.MintWithControls(xov2Minter, "carol", tc.amount, "bad", "bad-key", 1)
				},
				"TransferWithControls": func() (Tx, error) {
					return l.TransferWithControls("alice", "carol", tc.amount, TransferOptions{Memo: "bad", IdempotencyKey: "bad-key", Nonce: 1})
				},
				"BurnWithControls": func() (Tx, error) {
					return l.BurnWithControls("alice", tc.amount, "bad", "bad-key", 1)
				},
				"MigrateWithDualSignatureControls": func() (Tx, error) {
					return l.MigrateWithDualSignatureControls("alice", "carol", tc.amount, "bad", true, true, "bad-key", 1)
				},
				"MigrateWithDualSignatureCryptographic": func() (Tx, error) {
					// The amount is rejected before signature verification, so an
					// empty bundle is sufficient; a valid bundle must not change
					// that the call is rejected.
					return l.MigrateWithDualSignatureCryptographic("alice", "carol", tc.amount, "bad", MigrationSignatureBundle{}, "bad-key", 1)
				},
			}
			for name, call := range calls {
				t.Run(name, func(t *testing.T) {
					before := xov2CaptureControlView(t, l)
					tx, err := call()
					if err == nil {
						t.Fatalf("call with amount %v was accepted, want rejection", tc.amount)
					}
					if tx != (Tx{}) {
						t.Errorf("rejected call returned a non-zero Tx: %+v", tx)
					}
					if errors.Is(err, errLedgerOverflow) {
						t.Errorf("error %v is an int64 overflow; non-positive/non-finite amounts must be input-validation errors", err)
					}
					if !strings.Contains(err.Error(), "amount") {
						t.Errorf("error %q does not identify the amount", err)
					}
					xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected amount")
				})
			}
			checkLedgerInvariants(t, l, "after rejected non-positive/non-finite amounts")
		})
	}
}

// TestControlsRejectPathsAndIdempotencySemantics covers the remaining public
// reject paths and the control plane semantics: missing accounts, self-transfer
// and self-migration, migrations while the PQC period is disabled, an already
// mapped legacy account, idempotency replay returning the original transaction,
// whitespace-padded keys colliding with their trimmed form, nonce replay, and
// the fact that a rejected call neither consumes a nonce nor persists a key.
func TestControlsRejectPathsAndIdempotencySemantics(t *testing.T) {
	newFixture := func(t *testing.T) *Ledger {
		t.Helper()
		l := NewLedger("MHC", xov2Minter)
		if _, err := l.Mint(xov2Minter, "alice", 1000, "seed alice"); err != nil {
			t.Fatalf("seed alice: %v", err)
		}
		if _, err := l.Mint(xov2Minter, "bob", 1000, "seed bob"); err != nil {
			t.Fatalf("seed bob: %v", err)
		}
		l.ConfigurePQCMigration(true, time.Time{}, false)
		return l
	}

	t.Run("missing accounts and self operations", func(t *testing.T) {
		l := newFixture(t)
		before := xov2CaptureControlView(t, l)
		calls := map[string]func() (Tx, error){
			"TransferWithControls empty from": func() (Tx, error) {
				return l.TransferWithControls("", "bob", 1, TransferOptions{})
			},
			"TransferWithControls empty to": func() (Tx, error) {
				return l.TransferWithControls("alice", "", 1, TransferOptions{})
			},
			"BurnWithControls empty from": func() (Tx, error) {
				return l.BurnWithControls("", 1, "bad", "", 0)
			},
			"MigrateWithDualSignatureControls empty legacy": func() (Tx, error) {
				return l.MigrateWithDualSignatureControls("", "pqc", 1, "bad", true, true, "", 0)
			},
			"MigrateWithDualSignatureControls empty pqc": func() (Tx, error) {
				return l.MigrateWithDualSignatureControls("legacy", "", 1, "bad", true, true, "", 0)
			},
			"TransferWithControls self": func() (Tx, error) {
				return l.TransferWithControls("alice", "alice", 1, TransferOptions{})
			},
			"MigrateWithDualSignatureControls self": func() (Tx, error) {
				return l.MigrateWithDualSignatureControls("alice", "alice", 1, "bad", true, true, "", 0)
			},
		}
		for name, call := range calls {
			t.Run(name, func(t *testing.T) {
				tx, err := call()
				if err == nil {
					t.Fatalf("call was accepted, want rejection")
				}
				if tx != (Tx{}) {
					t.Errorf("rejected call returned a non-zero Tx: %+v", tx)
				}
				xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected "+name)
			})
		}
	})

	t.Run("migration rejects while the PQC period is disabled", func(t *testing.T) {
		l := NewLedger("MHC", xov2Minter)
		if _, err := l.Mint(xov2Minter, "legacy", 100, "seed"); err != nil {
			t.Fatalf("seed: %v", err)
		}
		before := xov2CaptureControlView(t, l)
		// The cryptographic path verifies the signature before it checks the
		// period, so a valid bundle is needed to reach the disabled-period
		// rejection; an empty bundle would stop at signature verification.
		validBundle := xov2BundleFor(t, l, "legacy", "pqc", 1, "bad", "disabled-key", 0)
		if _, err := l.MigrateWithDualSignatureControls("legacy", "pqc", 1, "bad", true, true, "disabled-key", 0); err == nil || !strings.Contains(err.Error(), "pqc migration period is not enabled") {
			t.Fatalf("migration with the period disabled error = %v, want the disabled-period error", err)
		}
		if _, err := l.MigrateWithDualSignatureCryptographic("legacy", "pqc", 1, "bad", validBundle, "disabled-key", 0); err == nil || !strings.Contains(err.Error(), "pqc migration period is not enabled") {
			t.Fatalf("cryptographic migration with the period disabled error = %v, want the disabled-period error", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected migrations while disabled")
	})

	t.Run("migration refuses a second target and requires distinct accounts", func(t *testing.T) {
		l := newFixture(t)
		if _, err := l.MigrateWithDualSignatureControls("alice", "pqc1", 5, "first", true, true, "map-1", 1); err != nil {
			t.Fatalf("first migration: %v", err)
		}
		before := xov2CaptureControlView(t, l)
		if _, err := l.MigrateWithDualSignatureControls("alice", "pqc2", 5, "second", true, true, "map-2", 2); err == nil || !strings.Contains(err.Error(), "already mapped") {
			t.Fatalf("second migration error = %v, want already-mapped", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected double-mapping migration")
	})

	t.Run("idempotency replay returns the original tx and does not mutate", func(t *testing.T) {
		l := newFixture(t)
		first, err := l.TransferWithControls("alice", "bob", 25, TransferOptions{Memo: "original", IdempotencyKey: "idem-key", Nonce: 7})
		if err != nil {
			t.Fatalf("original transfer: %v", err)
		}
		before := xov2CaptureControlView(t, l)

		// Same key and same nonce: byte-for-byte the original transaction.
		replayed, err := l.TransferWithControls("alice", "bob", 999, TransferOptions{Memo: "different payload", IdempotencyKey: "idem-key", Nonce: 7})
		if err != nil {
			t.Fatalf("idempotent replay failed: %v", err)
		}
		if replayed != first {
			t.Errorf("idempotent replay = %+v, want the original %+v", replayed, first)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after idempotent replay")

		// Same key with a higher nonce: the idempotency index is checked before
		// the nonce high-water, so the original transaction is still returned
		// and no new nonce is recorded.
		replayed2, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "idem-key", Nonce: 8})
		if err != nil {
			t.Fatalf("idempotent replay with higher nonce failed: %v", err)
		}
		if replayed2 != first {
			t.Errorf("idempotent replay with higher nonce = %+v, want the original %+v", replayed2, first)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after idempotent replay with higher nonce")
		if got := l.nonces["alice"]; got != 7 {
			t.Errorf("nonce high-water = %d after idempotent replay, want 7 (replay must not advance it)", got)
		}

		// Same nonce with a fresh key: the nonce high-water rejects it.
		if _, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "fresh-key", Nonce: 7}); err == nil || !strings.Contains(err.Error(), "replay detected") {
			t.Errorf("replay with same nonce and fresh key error = %v, want replay detected", err)
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected nonce replay")

		// A higher nonce with a fresh key succeeds and advances the high-water.
		next, err := l.TransferWithControls("alice", "bob", 0.000001, TransferOptions{IdempotencyKey: "fresh-key", Nonce: 8})
		if err != nil {
			t.Fatalf("transfer with nonce 8 rejected: %v", err)
		}
		if next.AmountUnits != 1 {
			t.Errorf("nonce-8 transfer units = %d, want 1", next.AmountUnits)
		}
		if got := l.nonces["alice"]; got != 8 {
			t.Errorf("nonce high-water = %d, want 8", got)
		}
	})

	t.Run("whitespace-padded idempotency keys trim to the same key", func(t *testing.T) {
		l := newFixture(t)
		first, err := l.MintWithControls(xov2Minter, "carol", 3, "padded", "  padded-key  ", 0)
		if err != nil {
			t.Fatalf("original mint: %v", err)
		}
		replayed, err := l.MintWithControls(xov2Minter, "dave", 4, "padded replay", "padded-key", 0)
		if err != nil {
			t.Fatalf("replayed mint with trimmed key failed: %v", err)
		}
		if replayed != first {
			t.Errorf("replayed mint = %+v, want the original %+v (keys trim before lookup)", replayed, first)
		}
		if got := l.BalanceUnits("dave"); got != 0 {
			t.Errorf("balance(dave) = %d after a replayed mint, want 0 (no second credit)", got)
		}
	})

	t.Run("rejected calls do not consume nonces or persist keys", func(t *testing.T) {
		l := newFixture(t)
		// Insufficient balance: the nonce check passes but the balance guard
		// rejects; neither the nonce nor the key may be recorded.
		before := xov2CaptureControlView(t, l)
		if _, err := l.TransferWithControls("alice", "bob", 1_000_000, TransferOptions{IdempotencyKey: "never-recorded", Nonce: 42}); err == nil {
			t.Fatal("expected oversized transfer to be rejected")
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), "after rejected oversized transfer")
		if _, ok := l.idempotency["never-recorded"]; ok {
			t.Error("rejected transfer persisted idempotency key never-recorded")
		}
		if got := l.nonces["alice"]; got != 0 {
			t.Errorf("nonce high-water = %d after a rejected transfer, want 0", got)
		}

		// A wrong-actor mint rejects before the nonce bookkeeping too.
		if _, err := l.MintWithControls("someone-else", "bob", 1, "bad actor", "actor-key", 7); err == nil || !strings.Contains(err.Error(), "not authorized minter") {
			t.Errorf("unauthorized mint error = %v, want not-authorized-minter", err)
		}
		if got := l.nonces[xov2Minter]; got != 0 {
			t.Errorf("nonce high-water = %d after an unauthorized mint, want 0", got)
		}
		if _, ok := l.idempotency["actor-key"]; ok {
			t.Error("rejected unauthorized mint persisted idempotency key actor-key")
		}
	})
}
