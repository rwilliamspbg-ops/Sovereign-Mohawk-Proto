package token

import (
	"errors"
	"testing"
)

// newSelfTransferTestLedger seeds a ledger with 100 units at "alice" and a total
// supply of 100 units.
func newSelfTransferTestLedger(t *testing.T) *Ledger {
	t.Helper()
	l := NewLedger("MHC", "protocol")
	if _, err := l.Mint("protocol", "alice", 100, "seed"); err != nil {
		t.Fatalf("seed mint failed: %v", err)
	}
	return l
}

// snapshotSelfTransferUnits captures balances (in base units), total supply (in base
// units) and the number of committed transactions, so a rejected operation can
// be checked for full state neutrality rather than just its balance effects.
func snapshotSelfTransferUnits(t *testing.T, l *Ledger) (map[string]int64, int64, int) {
	t.Helper()
	snap := l.Snapshot()
	balances, ok := snap["balances_units"].(map[string]int64)
	if !ok {
		t.Fatalf("Snapshot missing balances_units map: %T", snap["balances_units"])
	}
	supply, ok := snap["total_supply_units"].(int64)
	if !ok {
		t.Fatalf("Snapshot missing total_supply_units int64: %T", snap["total_supply_units"])
	}
	txCount, ok := snap["tx_count"].(int)
	if !ok {
		t.Fatalf("Snapshot missing tx_count int: %T", snap["tx_count"])
	}
	return balances, supply, txCount
}

// TestTransferRejectsSelfTransfer is a regression test for a money-creation
// bug: transferring from an account to itself computed both the decremented
// source balance and the incremented destination balance and then wrote both,
// so the second assignment won and the balance grew by the amount while
// totalSupply stayed flat. Self-transfers must be rejected before any state is
// touched, with the same account required to differ (as migrations already do
// for legacy == pqc).
func TestTransferRejectsSelfTransfer(t *testing.T) {
	cases := []struct {
		name     string
		transfer func(l *Ledger) error
	}{
		{
			name: "TransferWithControls",
			transfer: func(l *Ledger) error {
				_, err := l.TransferWithControls("alice", "alice", 7, TransferOptions{Memo: "self"})
				return err
			},
		},
		{
			name: "Transfer",
			transfer: func(l *Ledger) error {
				_, err := l.Transfer("alice", "alice", 7, "self")
				return err
			},
		},
		{
			name: "padded account names",
			transfer: func(l *Ledger) error {
				_, err := l.Transfer(" alice ", "alice", 7, "self")
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newSelfTransferTestLedger(t)
			balances, supply, txCount := snapshotSelfTransferUnits(t, l)

			err := tc.transfer(l)
			if !errors.Is(err, errSelfTransfer) {
				t.Fatalf("self-transfer error = %v, want errSelfTransfer", err)
			}

			afterBalances, afterSupply, afterTxCount := snapshotSelfTransferUnits(t, l)
			if afterSupply != supply {
				t.Fatalf("rejected self-transfer changed total supply: %d -> %d", supply, afterSupply)
			}
			for account, before := range balances {
				if after := afterBalances[account]; after != before {
					t.Fatalf("rejected self-transfer changed balance(%q): %d -> %d", account, before, after)
				}
			}
			if afterTxCount != txCount {
				t.Fatalf("rejected self-transfer appended a transaction: %d -> %d", txCount, afterTxCount)
			}
		})
	}
}

// TestRejectedSelfTransferDoesNotConsumeNonceOrIdempotency checks that the
// rejection happens before replay/idempotency state is advanced, so a retry
// with a fresh nonce or key is not blocked by the rejected attempt.
func TestRejectedSelfTransferDoesNotConsumeNonceOrIdempotency(t *testing.T) {
	l := newSelfTransferTestLedger(t)
	if _, err := l.TransferWithControls("alice", "alice", 5, TransferOptions{
		Memo:           "self",
		IdempotencyKey: "self-key",
		Nonce:          1,
	}); !errors.Is(err, errSelfTransfer) {
		t.Fatalf("self-transfer error = %v, want errSelfTransfer", err)
	}

	if _, err := l.TransferWithControls("alice", "bob", 5, TransferOptions{
		Memo:           "after rejection",
		IdempotencyKey: "self-key",
		Nonce:          1,
	}); err != nil {
		t.Fatalf("distinct transfer rejected the retry nonce/key: %v", err)
	}
	if got := l.BalanceUnits("alice"); got != 95*unitScale(l.Asset().Decimals) {
		t.Fatalf("alice balance = %d, want %d", got, 95*unitScale(l.Asset().Decimals))
	}
	if got := l.BalanceUnits("bob"); got != 5*unitScale(l.Asset().Decimals) {
		t.Fatalf("bob balance = %d, want %d", got, 5*unitScale(l.Asset().Decimals))
	}
	if got := l.Snapshot()["total_supply_units"]; got != int64(100*unitScale(l.Asset().Decimals)) {
		t.Fatalf("total supply = %v, want 100 units", got)
	}
}

// TestTransferDistinctAccountsMovesFundsWithoutCreatingSupply is the positive
// control: a transfer between distinct accounts must still move funds and leave
// totalSupply unchanged, so the rejection is not a blanket no-op.
func TestTransferDistinctAccountsMovesFundsWithoutCreatingSupply(t *testing.T) {
	l := newSelfTransferTestLedger(t)
	units, err := l.amountToUnits(30)
	if err != nil {
		t.Fatalf("amountToUnits(30) failed: %v", err)
	}

	tx, err := l.TransferWithControls("alice", "bob", 30, TransferOptions{
		Memo:           "payment",
		IdempotencyKey: "pay-1",
		Nonce:          1,
	})
	if err != nil {
		t.Fatalf("distinct transfer failed: %v", err)
	}
	if tx.From != "alice" || tx.To != "bob" || tx.AmountUnits != units {
		t.Fatalf("transfer tx = {%q -> %q, %d units}, want {%q -> %q, %d units}",
			tx.From, tx.To, tx.AmountUnits, "alice", "bob", units)
	}

	balances, supply, txCount := snapshotSelfTransferUnits(t, l)
	if got := balances["alice"]; got != 100*unitScale(l.Asset().Decimals)-units {
		t.Fatalf("alice balance = %d, want %d", got, 100*unitScale(l.Asset().Decimals)-units)
	}
	if got := balances["bob"]; got != units {
		t.Fatalf("bob balance = %d, want %d", got, units)
	}
	if supply != 100*unitScale(l.Asset().Decimals) {
		t.Fatalf("total supply = %d, want %d (transfer must not create or destroy value)",
			supply, 100*unitScale(l.Asset().Decimals))
	}
	if txCount != 2 {
		t.Fatalf("tx count = %d, want 2 (mint + transfer)", txCount)
	}

	// An idempotent replay returns the original transaction and moves nothing.
	dup, err := l.TransferWithControls("alice", "bob", 30, TransferOptions{
		Memo:           "payment-again",
		IdempotencyKey: "pay-1",
		Nonce:          1,
	})
	if err != nil {
		t.Fatalf("idempotent replay failed: %v", err)
	}
	if dup.AmountUnits != tx.AmountUnits || dup.Timestamp != tx.Timestamp {
		t.Fatalf("idempotent replay returned a different tx: %+v vs %+v", dup, tx)
	}
	if _, supply, txCount := snapshotSelfTransferUnits(t, l); supply != 100*unitScale(l.Asset().Decimals) || txCount != 2 {
		t.Fatalf("replay changed state: supply=%d tx_count=%d", supply, txCount)
	}

	// The plain Transfer entry point moves funds on a fresh ledger too.
	l2 := newSelfTransferTestLedger(t)
	if _, err := l2.Transfer("alice", "bob", 5, "plain"); err != nil {
		t.Fatalf("plain Transfer failed: %v", err)
	}
	if got := l2.BalanceUnits("alice"); got != 95*unitScale(l2.Asset().Decimals) {
		t.Fatalf("alice balance after plain transfer = %d, want %d", got, 95*unitScale(l2.Asset().Decimals))
	}
	if got := l2.BalanceUnits("bob"); got != 5*unitScale(l2.Asset().Decimals) {
		t.Fatalf("bob balance after plain transfer = %d, want %d", got, 5*unitScale(l2.Asset().Decimals))
	}
	if got := l2.Snapshot()["total_supply_units"]; got != int64(100*unitScale(l2.Asset().Decimals)) {
		t.Fatalf("total supply after plain transfer = %v, want 100 units", got)
	}
}
