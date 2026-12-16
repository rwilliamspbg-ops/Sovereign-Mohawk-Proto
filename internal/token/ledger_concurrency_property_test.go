package token

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// This file adds concurrency and sequential-stress coverage. The Ledger is
// documented concurrency-safe and every mutation takes the same write lock
// across the idempotency/nonce check, the balance checks and the durable
// commit, so concurrent operations are safely testable without an external
// harness. The properties asserted are:
//   - atomicity: a rejected operation never mutates balances/supply/tx count;
//   - single application: concurrent duplicates of one idempotency key produce
//     exactly one transfer and all callers receive the original tx;
//   - one winner per (account, nonce): concurrent same-nonce distinct keys
//     serialize under the write lock, so exactly one succeeds and the losers
//     are replay rejections with no index entries;
//   - conservation: balances are non-negative and sum to supply, supply equals
//     initial minus burned units, tx count equals accepted operations;
//   - durability: sequential Restore/commit interleavings leave on-disk state
//     identical to a fresh reload, with the audit log equal to the tx chain.
//     Concurrent Restore with commits is covered by
//     TestRestoreConcurrentWithCommits and TestRestoreConcurrentIdempotentRetries
//     (internal/token/ledger_restore_concurrency_race_test.go): Restore and commits
//     are serialized under the write lock, so the installStateLocked/amountToUnits
//     data race is fixed and consistent and inconsistent restores are exercised
//     concurrently.
//
// A sequential stress with periodic reloads complements the concurrency tests:
// it runs over a thousand keyed operations and checks the same invariants plus
// cross-reload replay/nonce behaviour, where goroutine scheduling would hide
// the interleaving.

const (
	ovcConcurrentWorkers   = 24
	ovcConcurrentPerWorker = 120
	ovcStressOps           = 1000
)

func ovcFundAccounts(t *testing.T, l *Ledger, accounts []string, amount float64) {
	t.Helper()
	for _, account := range accounts {
		if _, err := l.Mint(ovcMinter, account, amount, "seed"); err != nil {
			t.Fatalf("seed mint %s: %v", account, err)
		}
	}
}

// ovcAssertLedgerCoreEqual compares the observable core of two ledgers: unit
// balances, supply, tx count, audit checkpoint, the full idempotency index and
// the nonce map.
func ovcAssertLedgerCoreEqual(t *testing.T, live, reloaded *Ledger, context string) {
	t.Helper()
	liveSnap := live.Snapshot()
	reloadSnap := reloaded.Snapshot()
	if liveSnap["total_supply_units"] != reloadSnap["total_supply_units"] {
		t.Errorf("%s: total supply %v != %v", context, liveSnap["total_supply_units"], reloadSnap["total_supply_units"])
	}
	if liveSnap["tx_count"] != reloadSnap["tx_count"] {
		t.Errorf("%s: tx_count %v != %v", context, liveSnap["tx_count"], reloadSnap["tx_count"])
	}
	if liveSnap["audit_prev"] != reloadSnap["audit_prev"] {
		t.Errorf("%s: audit checkpoint %v != %v", context, liveSnap["audit_prev"], reloadSnap["audit_prev"])
	}
	if !reflect.DeepEqual(liveSnap["balances_units"], reloadSnap["balances_units"]) {
		t.Errorf("%s: balances differ:\n live =%v\n reload=%v", context, liveSnap["balances_units"], reloadSnap["balances_units"])
	}
	if len(live.idempotency) != len(reloaded.idempotency) {
		t.Errorf("%s: idempotency entries %d != %d", context, len(live.idempotency), len(reloaded.idempotency))
	}
	for key, tx := range live.idempotency {
		other, ok := reloaded.idempotency[key]
		if !ok {
			t.Errorf("%s: reloaded idempotency missing key %q", context, key)
			continue
		}
		if !ovcSameTx(tx, other) {
			t.Errorf("%s: idempotency[%q] differs: live=%+v reload=%+v", context, key, tx, other)
		}
	}
	if !reflect.DeepEqual(live.nonces, reloaded.nonces) {
		t.Errorf("%s: nonce maps differ: live=%v reload=%v", context, live.nonces, reloaded.nonces)
	}
	checkLedgerInvariants(t, live, context+" (live)")
	ovcAssertAuditMatchesTxns(t, live)
}

// TestConcurrentKeyedOpsMaintainInvariants hammers the ledger with many
// concurrent keyed transfers and burns, each from a private account with a
// strictly increasing nonce and a unique key. It asserts every operation is
// accepted (the fixture has ample funds), the transaction count equals the
// number of accepted operations, supply equals the initial supply minus burned
// units, every balance is non-negative and sums to supply, every key is stored
// exactly once, and each source account's nonce high-water mark is the last
// nonce it used.
func TestConcurrentKeyedOpsMaintainInvariants(t *testing.T) {
	l := NewLedger(ovcMHC, ovcMinter)
	accounts := make([]string, ovcConcurrentWorkers)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("acct-%d", i)
	}
	ovcFundAccounts(t, l, accounts, 1_000_000)
	base := snapshotLedger(t, l)

	var accepted atomic.Int64
	var burnedUnits atomic.Int64
	errs := make(chan string, ovcConcurrentWorkers*ovcConcurrentPerWorker)
	start := make(chan struct{})
	var wg sync.WaitGroup

	for w := 0; w < ovcConcurrentWorkers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			<-start
			src := accounts[w]
			for i := 0; i < ovcConcurrentPerWorker; i++ {
				nonce := uint64(i + 1)
				amount := float64(1 + i%5)
				units := int64(amount * 1e6) // integer coin amounts: exact
				key := fmt.Sprintf("w%d-op%d", w, i)
				if i%17 == 0 {
					if _, err := l.BurnWithControls(src, amount, "concurrent burn", key, nonce); err != nil {
						errs <- fmt.Sprintf("worker %d op %d burn: %v", w, i, err)
						return
					}
					burnedUnits.Add(units)
				} else {
					dst := accounts[(w+1+i%(ovcConcurrentWorkers-1))%ovcConcurrentWorkers]
					if _, err := l.TransferWithControls(src, dst, amount, TransferOptions{IdempotencyKey: key, Nonce: nonce}); err != nil {
						errs <- fmt.Sprintf("worker %d op %d transfer: %v", w, i, err)
						return
					}
				}
				accepted.Add(1)
			}
		}(w)
	}
	close(start)
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Errorf("%s", msg)
	}

	if got := accepted.Load(); got != ovcConcurrentWorkers*ovcConcurrentPerWorker {
		t.Fatalf("accepted %d operations, want %d (fixture has ample funds and unique per-account nonces)", got, ovcConcurrentWorkers*ovcConcurrentPerWorker)
	}

	after := snapshotLedger(t, l)
	if after.txCount != base.txCount+int(accepted.Load()) {
		t.Errorf("tx_count = %d, want %d (base %d + accepted %d)", after.txCount, base.txCount+int(accepted.Load()), base.txCount, accepted.Load())
	}
	if want := base.totalSupply - burnedUnits.Load(); after.totalSupply != want {
		t.Errorf("total supply = %d, want %d (initial %d - burned %d)", after.totalSupply, want, base.totalSupply, burnedUnits.Load())
	}
	checkLedgerInvariants(t, l, "after concurrent keyed ops")
	if len(l.idempotency) != int(accepted.Load()) {
		t.Errorf("idempotency index has %d entries, want %d (one per accepted keyed op)", len(l.idempotency), accepted.Load())
	}
	for _, account := range accounts {
		if got := l.nonces[account]; got != ovcConcurrentPerWorker {
			t.Errorf("nonce high-water for %s = %d, want %d", account, got, ovcConcurrentPerWorker)
		}
		if got := after.balances[account]; got < 0 {
			t.Errorf("balance(%s) = %d, want non-negative", account, got)
		}
	}
	// Spot-check that representative keys are present exactly once.
	for _, key := range []string{"w0-op0", "w0-op16", "w23-op119"} {
		if _, ok := l.idempotency[key]; !ok {
			t.Errorf("idempotency index missing expected key %q", key)
		}
	}
}

// TestConcurrentIdempotentSubmissionsApplyOnce submits the same keyed transfer
// from many goroutines before and after a reload. Every caller must receive the
// original transaction and exactly one transfer may be applied; a new key with
// a higher nonce then settles normally, and replays after a second reload must
// still return the originals without movement.
func TestConcurrentIdempotentSubmissionsApplyOnce(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	if _, err := l.Mint(ovcMinter, "alice", 1000, "seed"); err != nil {
		t.Fatalf("seed mint: %v", err)
	}
	txCount0 := l.Snapshot()["tx_count"].(int)
	supply0 := l.Snapshot()["total_supply_units"].(int64)

	const submitters = 32
	results := make([]Tx, submitters)
	errs := make([]error, submitters)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < submitters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			tx, err := l.TransferWithControls("alice", "bob", 12.5, TransferOptions{IdempotencyKey: "dup-key", Nonce: 7})
			results[i], errs[i] = tx, err
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("subscriber %d got error %v, want the original transaction", i, err)
		}
		if !ovcSameTx(results[i], results[0]) {
			t.Fatalf("subscriber %d received %+v, want the same original tx %+v", i, results[i], results[0])
		}
	}
	if got := l.Balance("alice"); got != 987.5 {
		t.Errorf("alice balance after %d concurrent duplicates = %v, want 987.5", submitters, got)
	}
	if got := l.Balance("bob"); got != 12.5 {
		t.Errorf("bob balance after %d concurrent duplicates = %v, want 12.5", submitters, got)
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCount0+1 {
		t.Errorf("tx_count after %d concurrent duplicates = %d, want %d", submitters, got, txCount0+1)
	}
	if got := l.Snapshot()["total_supply_units"].(int64); got != supply0 {
		t.Errorf("total supply after concurrent duplicates = %d, want %d", got, supply0)
	}
	if got := len(l.idempotency); got != 1 {
		t.Errorf("idempotency entries after concurrent duplicates = %d, want 1", got)
	}
	checkLedgerInvariants(t, l, "after concurrent duplicates")

	// Reload, then resubmit the same key with a much higher nonce and a
	// different payload: the durable index must still win, once.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	before := ovcCaptureView(t, l)
	after := make([]Tx, submitters)
	errs = make([]error, submitters)
	start2 := make(chan struct{})
	for i := 0; i < submitters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start2
			tx, err := l.TransferWithControls("alice", "carol", 777, TransferOptions{IdempotencyKey: "dup-key", Nonce: 999})
			after[i], errs[i] = tx, err
		}(i)
	}
	close(start2)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("post-reload subscriber %d got error %v, want the original transaction", i, err)
		}
		if !ovcSameTx(after[i], results[0]) {
			t.Fatalf("post-reload subscriber %d received %+v, want original %+v", i, after[i], results[0])
		}
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after post-reload duplicate submissions")

	// A new key with a higher nonce settles exactly once.
	newTx, err := l.TransferWithControls("alice", "bob", 3, TransferOptions{IdempotencyKey: "k2", Nonce: 1000})
	if err != nil {
		t.Fatalf("new-key transfer after reload: %v", err)
	}
	if newTx.AmountUnits != 3_000_000 {
		t.Errorf("new transfer units = %d, want 3000000", newTx.AmountUnits)
	}
	if got := l.Balance("alice"); got != 984.5 {
		t.Errorf("alice balance after new transfer = %v, want 984.5", got)
	}

	// Second reload: both keys replay to their originals and a new key settles.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("second reload: %v", err)
	}
	if got, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "dup-key", Nonce: 1001}); err != nil || !ovcSameTx(results[0], got) {
		t.Errorf("dup-key replay after second reload = %+v, %v; want %+v", got, err, results[0])
	}
	if got, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k2", Nonce: 1002}); err != nil || !ovcSameTx(newTx, got) {
		t.Errorf("k2 replay after second reload = %+v, %v; want %+v", got, err, newTx)
	}
	if _, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k3", Nonce: 1003}); err != nil {
		t.Fatalf("new transfer after second reload: %v", err)
	}

	if got := l.Balance("alice"); got != 983.5 {
		t.Errorf("final alice balance = %v, want 983.5 (1000 - 12.5 - 3 - 1)", got)
	}
	if got := l.Balance("bob"); got != 16.5 {
		t.Errorf("final bob balance = %v, want 16.5 (12.5 + 3 + 1)", got)
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCount0+3 {
		t.Errorf("final tx_count = %d, want %d (one per distinct key)", got, txCount0+3)
	}
	if got := len(l.idempotency); got != 3 {
		t.Errorf("final idempotency entries = %d, want 3", got)
	}
	checkLedgerInvariants(t, l, "final concurrent-duplicate state")
}

// TestConcurrentSameNonceDifferentKeysSingleWinner fires many keyed transfers
// with the same account nonce but distinct keys. The ledger must serialize the
// check-and-commit under one write lock, so exactly one submission succeeds,
// the rest are rejected as replays without mutation, and the winner is the
// only key present in the idempotency index.
func TestConcurrentSameNonceDifferentKeysSingleWinner(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	if _, err := l.Mint(ovcMinter, "alice", 1_000_000, "seed"); err != nil {
		t.Fatalf("seed mint: %v", err)
	}
	const submitters = 24
	const nonce = uint64(5)
	errs := make([]error, submitters)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < submitters; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := l.TransferWithControls("alice", "bob", float64(i+1), TransferOptions{
				IdempotencyKey: fmt.Sprintf("race-%d", i),
				Nonce:          nonce,
			})
			errs[i] = err
		}(i)
	}
	close(start)
	wg.Wait()

	successes := 0
	winner := -1
	for i, err := range errs {
		if err == nil {
			successes++
			winner = i
			continue
		}
		if !strings.Contains(err.Error(), "replay detected") {
			t.Errorf("loser %d error = %v, want replay detected", i, err)
		}
	}
	if successes != 1 || winner < 0 {
		t.Fatalf("successes = %d (winner %d), want exactly 1 for one (account, nonce)", successes, winner)
	}
	winnerAmount := float64(winner + 1)
	if got := l.Balance("alice"); got != 1_000_000-winnerAmount {
		t.Errorf("alice balance = %v, want %v (only the winner may spend)", got, 1_000_000-winnerAmount)
	}
	if got := l.Balance("bob"); got != winnerAmount {
		t.Errorf("bob balance = %v, want %v (only the winner may credit)", got, winnerAmount)
	}
	if got := l.Snapshot()["total_supply_units"].(int64); got != 1_000_000_000_000 {
		t.Errorf("total supply = %d, want 1000000000000 (flat)", got)
	}
	if got := l.Snapshot()["tx_count"].(int); got != 2 { // seed mint + winner
		t.Errorf("tx_count = %d, want 2 (seed mint + one winner)", got)
	}
	if got := l.nonces["alice"]; got != nonce {
		t.Errorf("nonce high-water for alice = %d, want %d", got, nonce)
	}
	if _, ok := l.idempotency[fmt.Sprintf("race-%d", winner)]; !ok {
		t.Errorf("idempotency index missing the winner key race-%d", winner)
	}
	for i := 0; i < submitters; i++ {
		if i == winner {
			continue
		}
		if _, ok := l.idempotency[fmt.Sprintf("race-%d", i)]; ok {
			t.Errorf("loser key race-%d present in the idempotency index despite being rejected", i)
		}
	}
	checkLedgerInvariants(t, l, "after same-nonce race")
}

// TestSequentialRestoreCommitInterleavingsKeepAtomicity exercises Restore and
// commits in a single goroutine: it alternates fresh-keyed commits with valid
// restores of two snapshots, periodic invalid restores (which must be atomic),
// and post-restore replays of the most recent key with a much higher nonce and
// a different payload. Every phase reloads from disk and requires the live
// ledger to match exactly, with conservation and an audit log equal to the tx
// chain. Failed restores must leave balances, supply, tx count, audit head,
// idempotency index, nonce high-water marks and both files untouched.
//
// Concurrent Restore with commits is covered separately by
// TestRestoreConcurrentWithCommits and TestRestoreConcurrentIdempotentRetries
// (internal/token/ledger_restore_concurrency_race_test.go), where Restore and
// commits are serialized under the write lock. Concurrent commits alone are
// covered by TestConcurrentKeyedOpsMaintainInvariants and the
// duplicate/same-nonce tests.
func TestSequentialRestoreCommitInterleavingsKeepAtomicity(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	accounts := []string{"alice", "bob", "carol", "dave", "erin", "frank"}
	ovcFundAccounts(t, l, accounts, 1_000_000)

	backupA := filepath.Join(dir, "backup-a.json")
	if err := l.Backup(backupA); err != nil {
		t.Fatalf("backup A: %v", err)
	}
	for i := 0; i < 50; i++ {
		src := accounts[i%len(accounts)]
		dst := "alice"
		if src == dst {
			dst = "bob"
		}
		if _, err := l.TransferWithControls(src, dst, float64(i+1), TransferOptions{IdempotencyKey: fmt.Sprintf("seed-%d", i), Nonce: uint64(i + 1)}); err != nil {
			t.Fatalf("seed transfer %d: %v", i, err)
		}
	}
	backupB := filepath.Join(dir, "backup-b.json")
	if err := l.Backup(backupB); err != nil {
		t.Fatalf("backup B: %v", err)
	}
	invalidBackup := filepath.Join(dir, "invalid.json")
	ovcWriteBackup(t, invalidBackup, ovcUnitState(map[string]int64{"x": -1}, -1, nil, ""))

	commitBatch := func(n int, nonceBase uint64) {
		for i := 0; i < n; i++ {
			src := accounts[i%len(accounts)]
			dst := accounts[(i+1)%len(accounts)]
			if _, err := l.TransferWithControls(src, dst, float64(1+i%5), TransferOptions{
				IdempotencyKey: fmt.Sprintf("seq-%d-%d", nonceBase, i),
				Nonce:          nonceBase + uint64(i) + 1,
			}); err != nil {
				t.Fatalf("commit batch nonce %d op %d: %v", nonceBase, i, err)
			}
		}
	}

	replayLatest := func(tag string, nonceBase uint64) {
		before := ovcCaptureView(t, l)
		key := fmt.Sprintf("seq-%d-%d", nonceBase, 29)
		// The last key of the most recent batch, with a much higher nonce and
		// a different amount. The key short-circuits before the nonce/value
		// checks, so this must return the original tx and change nothing.
		orig, err := l.TransferWithControls("alice", "bob", 987654.321, TransferOptions{
			IdempotencyKey: key,
			Nonce:          nonceBase + 1000,
		})
		if err != nil {
			t.Fatalf("%s replay: %v", tag, err)
		}
		stored, ok := l.idempotency[key]
		if !ok {
			t.Fatalf("%s replay: key %q missing from the idempotency index", tag, key)
		}
		if !reflect.DeepEqual(orig, stored) {
			t.Fatalf("%s replay returned a different tx: %+v != %+v", tag, orig, stored)
		}
		after := ovcCaptureView(t, l)
		ovcAssertSameView(t, before, after, tag+" replay")
	}

	for phase := 0; phase < 8; phase++ {
		backup := backupA
		if phase%2 == 1 {
			backup = backupB
		}
		if err := l.Restore(backup); err != nil {
			t.Fatalf("phase %d restore %s: %v", phase, filepath.Base(backup), err)
		}

		// Start above the seed transfers' high-water marks (50).
		batchBase := uint64(phase*1000 + 1001)
		commitBatch(30, batchBase)
		replayLatest(fmt.Sprintf("phase %d", phase), batchBase)

		if phase%3 == 0 {
			before := ovcCaptureView(t, l)
			if err := l.Restore(invalidBackup); err == nil {
				t.Fatalf("phase %d: invalid restore unexpectedly succeeded", phase)
			}
			after := ovcCaptureView(t, l)
			ovcAssertSameView(t, before, after, fmt.Sprintf("phase %d invalid restore", phase))
		}

		// Commit with a nonce base above both backups' high-water marks so the
		// restored nonces cannot turn these keys into replays.
		commitBatch(20, uint64(10_000+phase*1000))

		reloaded := ovcReloadReplay(t, statePath, auditPath)
		ovcAssertLedgerCoreEqual(t, l, reloaded, fmt.Sprintf("after phase %d restore/commit", phase))
		checkLedgerInvariants(t, reloaded, fmt.Sprintf("phase %d", phase))
		ovcAssertAuditMatchesTxns(t, reloaded)
	}

	// Final restore to the later snapshot, commit, and exact reload comparison.
	if err := l.Restore(backupB); err != nil {
		t.Fatalf("final restore B: %v", err)
	}
	commitBatch(10, uint64(90_000))
	reloaded := ovcReloadReplay(t, statePath, auditPath)
	ovcAssertLedgerCoreEqual(t, l, reloaded, "after final restore B/commit")
	checkLedgerInvariants(t, reloaded, "final")
	ovcAssertAuditMatchesTxns(t, reloaded)
}

// TestSequentialStressInvariantsAndReloads runs a long deterministic sequence
// of keyed mints/transfers/burns with periodic full reloads. It tracks expected
// supply and transaction count, verifies conservation and non-negative balances
// every 50 operations, replays the most recent key across each reload to
// confirm single application, and confirms a stale nonce with a new key is
// rejected after reload. All operations are expected to succeed (funds and
// monotonic per-account nonces), so the final counts are exact.
func TestSequentialStressInvariantsAndReloads(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	accounts := make([]string, 8)
	for i := range accounts {
		accounts[i] = fmt.Sprintf("acct-%d", i)
	}
	ovcFundAccounts(t, l, accounts, 1_000_000)
	base := snapshotLedger(t, l)

	rng := rand.New(rand.NewSource(7))
	var accepted, mintedUnits, burnedUnits int64
	lastNonce := map[string]uint64{}
	lastOp := ovcReplayOp{}
	lastTx := Tx{}

	apply := func(op ovcReplayOp) Tx {
		t.Helper()
		units, err := l.AmountToUnits(op.amount)
		if err != nil {
			t.Fatalf("stress amount %v: %v", op.amount, err)
		}
		var tx Tx
		switch op.kind {
		case ovcReplayMint:
			tx, err = l.MintWithControls(ovcMinter, op.to, op.amount, "stress", op.key, op.nonce)
			mintedUnits += units
			if op.nonce > lastNonce[ovcMinter] {
				lastNonce[ovcMinter] = op.nonce
			}
		case ovcReplayTransfer:
			tx, err = l.TransferWithControls(op.from, op.to, op.amount, TransferOptions{IdempotencyKey: op.key, Nonce: op.nonce})
			lastNonce[op.from] = op.nonce
		case ovcReplayBurn:
			tx, err = l.BurnWithControls(op.from, op.amount, "stress", op.key, op.nonce)
			burnedUnits += units
			lastNonce[op.from] = op.nonce
		}
		if err != nil {
			t.Fatalf("stress op %s (key %s nonce %d): %v", op.describe(), op.key, op.nonce, err)
		}
		accepted++
		lastOp = op
		lastTx = tx
		return tx
	}

	for i := 0; i < ovcStressOps; i++ {
		op := ovcReplayOp{
			kind:   ovcReplayKind(rng.Intn(3)), // mint/transfer/burn
			from:   accounts[rng.Intn(len(accounts))],
			to:     accounts[rng.Intn(len(accounts))],
			amount: float64(1 + rng.Intn(7)),
			key:    fmt.Sprintf("stress-%d", i),
			nonce:  uint64(i + 1),
		}
		switch op.kind {
		case ovcReplayMint:
			op.from = ""
			if op.to == "" {
				op.to = accounts[0]
			}
		case ovcReplayBurn:
			op.to = ""
		case ovcReplayTransfer:
			for op.from == op.to {
				op.to = accounts[rng.Intn(len(accounts))]
			}
		}
		apply(op)

		if i%50 == 49 {
			snap := snapshotLedger(t, l)
			if want := base.totalSupply + mintedUnits - burnedUnits; snap.totalSupply != want {
				t.Fatalf("step %d: total supply = %d, want %d (base %d + minted %d - burned %d)", i, snap.totalSupply, want, base.totalSupply, mintedUnits, burnedUnits)
			}
			if snap.txCount != base.txCount+int(accepted) {
				t.Fatalf("step %d: tx_count = %d, want %d", i, snap.txCount, base.txCount+int(accepted))
			}
			checkLedgerInvariants(t, l, fmt.Sprintf("stress step %d", i))
		}

		if i > 0 && i%150 == 0 {
			// Reload, then prove the last key still replayed to its original
			// tx and that a stale nonce with a new key is rejected.
			l = ovcReloadReplay(t, statePath, auditPath)
			replay := lastOp
			replay.nonce = lastOp.nonce + 100_000
			switch replay.kind {
			case ovcReplayMint:
				replay.to = accounts[0]
				replay.amount += 1000
			case ovcReplayTransfer:
				replay.to = accounts[0]
				if replay.to == replay.from {
					replay.to = accounts[1]
				}
				replay.amount += 1000
			case ovcReplayBurn:
				replay.amount += 1000
			}
			var replayTx Tx
			switch replay.kind {
			case ovcReplayMint:
				replayTx, err = l.MintWithControls(ovcMinter, replay.to, replay.amount, "stress replay", replay.key, replay.nonce)
			case ovcReplayTransfer:
				replayTx, err = l.TransferWithControls(replay.from, replay.to, replay.amount, TransferOptions{IdempotencyKey: replay.key, Nonce: replay.nonce})
			case ovcReplayBurn:
				replayTx, err = l.BurnWithControls(replay.from, replay.amount, "stress replay", replay.key, replay.nonce)
			}
			if err != nil {
				t.Fatalf("step %d: replay of key %s after reload: %v", i, replay.key, err)
			}
			if !ovcSameTx(replayTx, lastTx) {
				t.Fatalf("step %d: replay of key %s after reload = %+v, want original %+v", i, replay.key, replayTx, lastTx)
			}

			// Stale nonce with a brand-new key must be rejected after reload.
			acct := ""
			for _, candidate := range accounts {
				if lastNonce[candidate] > 0 {
					acct = candidate
					break
				}
			}
			if acct == "" {
				t.Fatalf("step %d: no account has a nonce high-water mark to replay stale", i)
			}
			dest := accounts[(i+1)%len(accounts)]
			if dest == acct {
				dest = accounts[(i+2)%len(accounts)]
			}
			before := snapshotLedger(t, l)
			if _, err := l.TransferWithControls(acct, dest, 1, TransferOptions{
				IdempotencyKey: fmt.Sprintf("stress-stale-%d", i),
				Nonce:          lastNonce[acct],
			}); err == nil {
				t.Fatalf("step %d: stale nonce %d for %s with a new key after reload was accepted", i, lastNonce[acct], acct)
			} else if !strings.Contains(err.Error(), "replay detected") {
				t.Fatalf("step %d: stale nonce error = %v, want replay", i, err)
			}
			if after := snapshotLedger(t, l); !ovcSameView(before, after) {
				t.Fatalf("step %d: rejected stale nonce mutated the ledger: %s", i, ovcDiffView(before, after))
			}
		}
	}

	// Final reload and exact count/supply checks.
	l = ovcReloadReplay(t, statePath, auditPath)
	final := snapshotLedger(t, l)
	if want := base.totalSupply + mintedUnits - burnedUnits; final.totalSupply != want {
		t.Errorf("final total supply = %d, want %d", final.totalSupply, want)
	}
	if want := base.txCount + int(accepted); final.txCount != want {
		t.Errorf("final tx_count = %d, want %d (base %d + accepted %d)", final.txCount, want, base.txCount, accepted)
	}
	if accepted != ovcStressOps {
		t.Errorf("accepted %d operations, want %d", accepted, ovcStressOps)
	}
	if got := len(l.idempotency); got != int(accepted) {
		t.Errorf("final idempotency entries = %d, want %d (one per keyed op)", got, accepted)
	}
	checkLedgerInvariants(t, l, "final sequential stress")
	ovcAssertAuditMatchesTxns(t, l)
	ovcAssertLedgerCoreEqual(t, l, ovcReloadReplay(t, statePath, auditPath), "final sequential stress reload")
}
