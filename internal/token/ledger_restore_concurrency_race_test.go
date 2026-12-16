package token

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Regression coverage for the Restore/commit data race fixed in ledger.go.
//
// Before the fix, TransferWithControls/MintWithControls/BurnWithControls
// converted the amount with l.amountToUnits before taking l.mu, reading
// l.asset without synchronization while installStateLocked swapped l.asset
// (and l.minter) under the write lock in Restore. The race detector reported
// a data race between Ledger.installStateLocked and Ledger.amountToUnits, and
// a conversion taken before the lock could be paired with balances installed
// by a concurrent Restore.
//
// These tests drive Restore and commits concurrently and assert:
//   - no data race (run with -race; CI's go-test-race job is authoritative,
//     because this host has CGO_ENABLED=0 and the race detector needs cgo),
//   - ledger invariants hold on every sampled state (a torn or partial install
//     would show a balance sum != total supply or a negative balance),
//   - inconsistent backups are rejected and never mutate the ledger,
//   - consistent restores take effect (including exactly, back to a snapshot),
//   - idempotent retries still return the original transaction and settle once,
//     both while restores run (gated around the retry window) and after one.
//
// The tests are deliberately deterministic in their assertions: restores that
// legitimately replace the idempotency index are not retried across, because a
// restore to an older snapshot correctly drops keys it does not contain.

const (
	rccWorkers            = 6
	rccPerWorker          = 30
	rccRestorerGoroutines = 2
	rccRestoreIters       = 60
	rccMonitorEvery       = 2 * time.Millisecond
)

// rccCheckInvariants snapshots the ledger under its read lock and asserts the
// core invariants on that single consistent state. It never calls Fatalf, so it
// is safe from a monitor goroutine; a violation is reported with Errorf.
func rccCheckInvariants(t *testing.T, l *Ledger, context string) {
	t.Helper()
	snap := l.Snapshot()
	balances, ok := snap["balances_units"].(map[string]int64)
	if !ok {
		t.Errorf("%s: snapshot balances_units has type %T, want map[string]int64", context, snap["balances_units"])
		return
	}
	supply, ok := snap["total_supply_units"].(int64)
	if !ok {
		t.Errorf("%s: snapshot total_supply_units has type %T, want int64", context, snap["total_supply_units"])
		return
	}
	txCount, ok := snap["tx_count"].(int)
	if !ok {
		t.Errorf("%s: snapshot tx_count has type %T, want int", context, snap["tx_count"])
		return
	}
	sum := new(big.Int)
	for account, units := range balances {
		if units < 0 {
			t.Errorf("%s: account %q has negative balance %d (torn or partial install)", context, account, units)
			continue
		}
		sum.Add(sum, big.NewInt(units))
	}
	if !sum.IsInt64() {
		t.Errorf("%s: balance sum %s does not fit in int64", context, sum)
	} else if sum.Int64() != supply {
		t.Errorf("%s: sum of balances = %d but total_supply = %d (torn or partial install)", context, sum.Int64(), supply)
	}
	if txCount < 0 {
		t.Errorf("%s: negative tx_count %d", context, txCount)
	}
}

// rccAssertViewEqual compares the observable state of two snapshots, ignoring
// the raw file bytes (a reload can legitimately reformat nothing but must not
// change semantics).
func rccAssertViewEqual(t *testing.T, want, got ovcRestoreView, context string) {
	t.Helper()
	if got.totalSupply != want.totalSupply {
		t.Errorf("%s: total supply = %d, want %d", context, got.totalSupply, want.totalSupply)
	}
	if got.txCount != want.txCount {
		t.Errorf("%s: tx_count = %d, want %d", context, got.txCount, want.txCount)
	}
	if got.auditPrev != want.auditPrev {
		t.Errorf("%s: audit checkpoint = %s, want %s", context, got.auditPrev, want.auditPrev)
	}
	if got.asset != want.asset {
		t.Errorf("%s: asset = %+v, want %+v", context, got.asset, want.asset)
	}
	if !reflect.DeepEqual(want.balances, got.balances) {
		t.Errorf("%s: balances differ:\n want = %v\n got  = %v", context, want.balances, got.balances)
	}
	if !reflect.DeepEqual(want.idempotency, got.idempotency) {
		t.Errorf("%s: idempotency index differs (want %d entries, got %d)", context, len(want.idempotency), len(got.idempotency))
	}
	if !reflect.DeepEqual(want.nonces, got.nonces) {
		t.Errorf("%s: nonce high-water marks differ:\n want = %v\n got  = %v", context, want.nonces, got.nonces)
	}
}

// ovcShiftBackupUnits writes a copy of srcPath to dstPath with delta units moved
// from `from` to `to`. Total supply and the transaction chain are untouched, so
// the result still satisfies the ledger invariants (sum == supply, no negative
// balances) while carrying different balances, which makes a Restore visibly
// change state instead of re-installing an identical snapshot.
func ovcShiftBackupUnits(t *testing.T, srcPath, dstPath, from, to string, delta int64) {
	t.Helper()
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("read backup %s: %v", srcPath, err)
	}
	var state persistentState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("parse backup %s: %v", srcPath, err)
	}
	if state.BalancesUnits == nil {
		t.Fatalf("backup %s has no balances_units", srcPath)
	}
	if state.BalancesUnits[from] < delta {
		t.Fatalf("backup %s: %s balance %d cannot absorb shift %d", srcPath, from, state.BalancesUnits[from], delta)
	}
	state.BalancesUnits[from] -= delta
	state.BalancesUnits[to] += delta
	out, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal shifted backup: %v", err)
	}
	if err := os.WriteFile(dstPath, out, 0o600); err != nil {
		t.Fatalf("write shifted backup %s: %v", dstPath, err)
	}
}

// TestRestoreConcurrentWithCommits asserts that Restore and commits can run at
// the same time without a data race or a torn observable state. Committers move
// funds with keyed operations (including SettleTaskPayout, which is the same
// keyed transfer path); restorers alternate between inconsistent backups (which
// must be rejected and leave the ledger consistent) and consistent backups (an
// early live snapshot and a rebased but still consistent snapshot). A monitor
// samples the ledger continuously and checks conservation/non-negativity, so a
// partially swapped state would be caught immediately. Afterwards the live
// ledger must match a fresh reload from disk exactly.
func TestRestoreConcurrentWithCommits(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open persistent ledger: %v", err)
	}
	accounts := []string{"alice", "bob", "carol", "dave", "erin", "frank", "gina", "hank"}
	ovcFundAccounts(t, l, accounts, 1_000_000)

	backup0 := filepath.Join(dir, "backup-0.json")
	if err := l.Backup(backup0); err != nil {
		t.Fatalf("backup 0: %v", err)
	}
	view0 := ovcCaptureView(t, l)
	shifted := filepath.Join(dir, "backup-shifted.json")
	ovcShiftBackupUnits(t, backup0, shifted, "alice", "bob", 123_456_789)

	invalid := filepath.Join(dir, "backup-invalid.json")
	// Sum (3) != total supply (999): rejected by validateLedgerState before
	// anything is written, so it must never mutate the live ledger.
	ovcWriteBackup(t, invalid, ovcUnitState(map[string]int64{"alice": 1, "bob": 2}, 999, nil, ""))

	var restoredLive, restoredShifted, rejectedInvalid atomic.Int64
	errCh := make(chan string, 256)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for w := 0; w < rccWorkers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			src := accounts[w]
			for i := 0; i < rccPerWorker; i++ {
				// No nonce control here: a Restore to an earlier snapshot can
				// roll a per-account nonce high-water mark backwards, which
				// would turn a legitimate later operation into a replay
				// rejection. Idempotency keys still deduplicate, and nonce
				// behavior is covered by the dedicated tests.
				dst := accounts[(w+1+i)%len(accounts)]
				if dst == src {
					dst = accounts[(w+3+i)%len(accounts)]
				}
				amount := float64(1 + i%7)
				key := fmt.Sprintf("rcc-w%d-op%d", w, i)
				if _, err := l.TransferWithControls(src, dst, amount, TransferOptions{
					IdempotencyKey: key,
				}); err != nil {
					errCh <- fmt.Sprintf("committer %d op %d transfer: %v", w, i, err)
					return
				}
				// Exercise the settlement path (a keyed transfer with a
				// task/proof-derived key) on a subset of operations.
				if i%11 == 0 {
					if _, err := l.SettleTaskPayout(src, dst, fmt.Sprintf("task-%d-%d", w, i), amount, fmt.Sprintf("proof-%d-%d", w, i), true, 0); err != nil {
						errCh <- fmt.Sprintf("committer %d op %d settle: %v", w, i, err)
						return
					}
				}
			}
		}(w)
	}

	for r := 0; r < rccRestorerGoroutines; r++ {
		wg.Add(1)
		go func(r int) {
			defer wg.Done()
			<-start
			for i := 0; i < rccRestoreIters; i++ {
				switch i % 3 {
				case 0:
					// Inconsistent: must be rejected and leave the ledger
					// consistent (checked immediately after the rejection).
					if err := l.Restore(invalid); err == nil {
						errCh <- fmt.Sprintf("restorer %d iter %d: inconsistent restore unexpectedly succeeded", r, i)
						return
					}
					rejectedInvalid.Add(1)
					rccCheckInvariants(t, l, fmt.Sprintf("after rejected inconsistent restore r%d/i%d", r, i))
				case 1:
					// Consistent restore of an early live snapshot.
					if err := l.Restore(backup0); err != nil {
						errCh <- fmt.Sprintf("restorer %d iter %d: restore backup0: %v", r, i, err)
						return
					}
					restoredLive.Add(1)
					rccCheckInvariants(t, l, fmt.Sprintf("after restore backup0 r%d/i%d", r, i))
				case 2:
					// Consistent restore of a rebased snapshot with different
					// balances (still sum == supply, non-negative).
					if err := l.Restore(shifted); err != nil {
						errCh <- fmt.Sprintf("restorer %d iter %d: restore shifted: %v", r, i, err)
						return
					}
					restoredShifted.Add(1)
					rccCheckInvariants(t, l, fmt.Sprintf("after restore shifted r%d/i%d", r, i))
				}
			}
		}(r)
	}

	stopMonitor := make(chan struct{})
	monitorDone := make(chan struct{})
	go func() {
		defer close(monitorDone)
		tick := time.NewTicker(rccMonitorEvery)
		defer tick.Stop()
		for {
			select {
			case <-stopMonitor:
				return
			case <-tick.C:
				// Snapshot takes the read lock, so this observes one fully
				// installed state; a torn install would fail the invariants.
				rccCheckInvariants(t, l, "concurrent monitor sample")
			}
		}
	}()

	close(start)
	wg.Wait()
	close(errCh)
	close(stopMonitor)
	<-monitorDone

	for msg := range errCh {
		t.Errorf("%s", msg)
	}
	if got := restoredLive.Load(); got == 0 {
		t.Error("no consistent restore of backup0 took effect during the run")
	}
	if got := restoredShifted.Load(); got == 0 {
		t.Error("no consistent restore of the rebased snapshot took effect during the run")
	}
	if got := rejectedInvalid.Load(); got == 0 {
		t.Error("no inconsistent restore was attempted/rejected during the run")
	}

	// The live ledger must equal a fresh reload from disk: every committed
	// transaction and every restore is durable and the audit chain matches.
	reloaded, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload after concurrent storm: %v", err)
	}
	ovcAssertLedgerCoreEqual(t, l, reloaded, "after concurrent Restore/commit storm")
	ovcAssertAuditMatchesTxns(t, l)
	checkLedgerInvariants(t, l, "after concurrent Restore/commit storm")

	// A consistent restore of the early snapshot still takes effect exactly:
	// restoring backup0 must return the ledger to the view captured before the
	// storm (nothing else is running at this point).
	if err := l.Restore(backup0); err != nil {
		t.Fatalf("restore backup0 after storm: %v", err)
	}
	rccAssertViewEqual(t, view0, ovcCaptureView(t, l), "after restoring backup0 following the storm")
	checkLedgerInvariants(t, l, "after restoring backup0 following the storm")
}

// TestRestoreConcurrentIdempotentRetries asserts that a retry still returns the
// original transaction and settles exactly once while Restore is running
// concurrently. Restorers are gated around the retry window so the assertion
// does not depend on whether a restore happened to drop the key (a restore to
// an older snapshot legitimately removes keys it does not contain). After the
// gate opens and the restores finish, a new key is committed and retried to
// show idempotency is intact once restored state is live, and the ledger still
// reloads consistently.
func TestRestoreConcurrentIdempotentRetries(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open persistent ledger: %v", err)
	}
	ovcFundAccounts(t, l, []string{"alice", "bob", "carol"}, 1_000_000)

	backup := filepath.Join(dir, "backup.json")
	if err := l.Backup(backup); err != nil {
		t.Fatalf("backup: %v", err)
	}
	viewBefore := ovcCaptureView(t, l)

	// gate serializes Restore calls with the retry window: restorers hold it
	// across Restore, the committer holds it across the first commit and all
	// retries, so a retry never races a restore that would drop the key.
	var gate sync.Mutex
	errCh := make(chan string, 128)
	var restoreWG sync.WaitGroup
	for r := 0; r < 3; r++ {
		restoreWG.Add(1)
		go func(r int) {
			defer restoreWG.Done()
			for i := 0; i < 40; i++ {
				gate.Lock()
				err := l.Restore(backup)
				gate.Unlock()
				if err != nil {
					errCh <- fmt.Sprintf("restorer %d iter %d: Restore: %v", r, i, err)
					return
				}
			}
		}(r)
	}

	gate.Lock()
	first, err := l.TransferWithControls("alice", "bob", 42.424242, TransferOptions{
		IdempotencyKey: "rcc-idem-key",
		Nonce:          77,
	})
	if err != nil {
		gate.Unlock()
		restoreWG.Wait()
		t.Fatalf("initial keyed transfer: %v", err)
	}
	aliceBefore := l.Balance("alice")
	bobBefore := l.Balance("bob")
	txCountBefore := l.Snapshot()["tx_count"].(int)
	var problems []string
	for i := 0; i < 5; i++ {
		// Retry with a different amount and a higher nonce: the idempotency
		// key must short-circuit before both, returning the original tx and
		// moving no additional value.
		again, err := l.TransferWithControls("alice", "bob", 987654.321, TransferOptions{
			IdempotencyKey: "rcc-idem-key",
			Nonce:          78,
		})
		if err != nil {
			problems = append(problems, fmt.Sprintf("retry %d: %v", i, err))
			break
		}
		if !ovcSameTx(again, first) {
			problems = append(problems, fmt.Sprintf("retry %d returned %+v, want the original transaction %+v", i, again, first))
			break
		}
	}
	if got := l.Balance("alice"); got != aliceBefore {
		problems = append(problems, fmt.Sprintf("alice balance after 5 retries = %v, want %v (no double settle)", got, aliceBefore))
	}
	if got := l.Balance("bob"); got != bobBefore {
		problems = append(problems, fmt.Sprintf("bob balance after 5 retries = %v, want %v (no double settle)", got, bobBefore))
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCountBefore {
		problems = append(problems, fmt.Sprintf("tx_count after 5 retries = %d, want %d (no new settle)", got, txCountBefore))
	}
	if got := len(l.idempotency); got != len(viewBefore.idempotency)+1 {
		problems = append(problems, fmt.Sprintf("idempotency entries = %d, want %d (one new key)", got, len(viewBefore.idempotency)+1))
	}
	rccCheckInvariants(t, l, "after idempotent retry window")
	gate.Unlock()

	restoreWG.Wait()
	close(errCh)
	for msg := range errCh {
		t.Errorf("%s", msg)
	}
	if len(problems) > 0 {
		t.Fatalf("idempotent retry window: %v", problems)
	}

	// After the restores, commit a fresh key and retry it: idempotency must be
	// intact on the restored (live) state, and a reload must still replay it.
	second, err := l.TransferWithControls("alice", "bob", 7.5, TransferOptions{
		IdempotencyKey: "rcc-idem-after-restore",
		Nonce:          5000,
	})
	if err != nil {
		t.Fatalf("post-restore keyed transfer: %v", err)
	}
	for i := 0; i < 3; i++ {
		again, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{
			IdempotencyKey: "rcc-idem-after-restore",
			Nonce:          5001,
		})
		if err != nil {
			t.Fatalf("post-restore retry %d: %v", i, err)
		}
		if !ovcSameTx(again, second) {
			t.Fatalf("post-restore retry %d returned %+v, want %+v", i, again, second)
		}
	}
	checkLedgerInvariants(t, l, "after post-restore retries")

	reloaded, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	ovcAssertLedgerCoreEqual(t, l, reloaded, "after idempotency retries and restores")
	ovcAssertAuditMatchesTxns(t, l)
	checkLedgerInvariants(t, reloaded, "reloaded after idempotency retries")

	// And a consistent restore still takes effect after all of that: restoring
	// the pre-test backup must return the ledger to the pre-test view exactly.
	if err := l.Restore(backup); err != nil {
		t.Fatalf("final consistent restore: %v", err)
	}
	rccAssertViewEqual(t, viewBefore, ovcCaptureView(t, l), "after final consistent restore")
	checkLedgerInvariants(t, l, "after final consistent restore")
}
