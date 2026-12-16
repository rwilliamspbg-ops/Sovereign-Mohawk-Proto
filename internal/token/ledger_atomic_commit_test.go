package token

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// atomicTestPaths returns the state/audit paths for a fresh ledger directory.
func atomicTestPaths(t *testing.T) (statePath, auditPath string) {
	t.Helper()
	tmp := t.TempDir()
	return filepath.Join(tmp, "state.json"), filepath.Join(tmp, "audit.jsonl")
}

// clearAtomicTestHooks resets the production-nil test seams on l.
func clearAtomicTestHooks(l *Ledger) {
	l.commitHook = nil
	l.stateWriteHook = nil
}

// auditLineCount returns the number of newline-terminated audit records.
func auditLineCount(t *testing.T, auditPath string) int {
	t.Helper()
	return len(splitNonEmptyLines(mustReadFile(t, auditPath)))
}

// TestStateWriteIsAtomicReplace proves the state file is replaced by a
// write-temp-fsync-rename rather than an in-place write: while the new bytes
// are staged in a temp file, the final path still holds the complete prior
// state, and after the rename the final path holds the new state with no temp
// left behind.
func TestStateWriteIsAtomicReplace(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, funded := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if funded != 1000 {
		t.Fatalf("unexpected seed balance %v", funded)
	}
	oldState := mustReadFile(t, statePath)
	oldAudit := mustReadFile(t, auditPath)

	observedNewTemp := false
	l.stateWriteHook = func(stage, tmpPath, finalPath string) error {
		if stage != "before-rename" {
			t.Errorf("stateWriteHook stage = %q, want before-rename", stage)
		}
		// The final path must still be the complete prior state while the new
		// bytes are staged: no partial or torn state is observable at the path
		// the ledger loads from.
		current, err := os.ReadFile(finalPath)
		if err != nil {
			t.Fatalf("read state before rename: %v", err)
		}
		if !bytes.Equal(current, oldState) {
			t.Fatalf("state final path changed before rename: got %d bytes, want the prior %d", len(current), len(oldState))
		}
		staged, err := os.ReadFile(tmpPath)
		if err != nil {
			t.Fatalf("read staged temp: %v", err)
		}
		if bytes.Equal(staged, oldState) {
			t.Fatal("staged temp equals the prior state; the new state was not written")
		}
		// The temp must be on the same directory as the final so the rename is
		// atomic within one filesystem.
		if filepath.Dir(tmpPath) != filepath.Dir(finalPath) {
			t.Fatalf("temp %q is not in the state directory %q", tmpPath, filepath.Dir(finalPath))
		}
		// Ordering: the audit append (and its fsync) precedes the state rename,
		// so by the pre-rename hook the audit already carries the new record
		// while the state still carries the prior checkpoint.
		if got := auditLineCount(t, auditPath); got != 2 {
			t.Fatalf("audit did not append before the state rename: got %d lines, want 2 (seed + settlement)", got)
		}
		observedNewTemp = true
		return nil
	}
	defer clearAtomicTestHooks(l)

	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("settlement failed: %v", err)
	}
	if !observedNewTemp {
		t.Fatal("pre-rename hook did not fire; the atomic replace path was not exercised")
	}

	newState := mustReadFile(t, statePath)
	if bytes.Equal(newState, oldState) {
		t.Fatal("state file was not replaced by the settlement")
	}
	var state persistentState
	if err := json.Unmarshal(newState, &state); err != nil {
		t.Fatalf("replaced state is not valid JSON: %v", err)
	}
	if _, ok := state.Idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("replaced state is missing the idempotency entry for the settled task")
	}
	if len(state.Txns) != 2 {
		t.Fatalf("replaced state has %d transactions, want 2 (seed + settlement)", len(state.Txns))
	}
	if got := len(splitNonEmptyLines(mustReadFile(t, auditPath))); got != 2 {
		t.Fatalf("audit has %d records after atomic commit, want 2", got)
	}
	// No temp file may survive a successful commit.
	entries, err := os.ReadDir(filepath.Dir(statePath))
	if err != nil {
		t.Fatalf("read state dir: %v", err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".state.json.tmp-") {
			t.Fatalf("leftover temp state file after commit: %s", entry.Name())
		}
	}
	// The prior audit bytes must be a strict prefix of the new audit: the
	// committed append is the only difference, and the chain still links.
	if !bytes.HasPrefix(mustReadFile(t, auditPath), oldAudit) {
		t.Fatal("new audit does not start with the prior audit bytes")
	}
	if funded != 1000 {
		t.Fatalf("unexpected funded balance %v", funded)
	}
}

// TestFailedStateWriteBeforeCommitKeepsPriorState injects a write failure after
// the new state is staged but before the rename, and asserts the prior state,
// audit tail, in-memory balances and index are all intact; a retry then settles
// exactly once.
func TestFailedStateWriteBeforeCommitKeepsPriorState(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, _ := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	first, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1)
	if err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}
	oldState := mustReadFile(t, statePath)
	oldAudit := mustReadFile(t, auditPath)
	payerBefore := l.BalanceUnits("payer")
	workerBefore := l.BalanceUnits("worker-1")

	l.stateWriteHook = func(stage, tmpPath, finalPath string) error {
		return errors.New("injected state write failure before rename")
	}
	defer clearAtomicTestHooks(l)

	if _, err := l.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2); err == nil {
		t.Fatal("expected the settlement to fail when the state rename is blocked")
	}
	// The final state is byte-identical to the prior state: the rename never
	// happened, so no partial or new state is observable.
	if !bytes.Equal(mustReadFile(t, statePath), oldState) {
		t.Fatal("state file changed on a failed commit before rename")
	}
	// The audit tail written before the failed rename was rolled back.
	if !bytes.Equal(mustReadFile(t, auditPath), oldAudit) {
		t.Fatal("audit tail was not rolled back on a failed commit before rename")
	}
	// In-memory ledger is untouched: no balance movement, no index entry, no
	// nonce consumption.
	if got := l.BalanceUnits("payer"); got != payerBefore {
		t.Fatalf("payer balance moved on a failed commit: got %d, want %d", got, payerBefore)
	}
	if got := l.BalanceUnits("worker-1"); got != workerBefore {
		t.Fatalf("worker-1 balance moved on a failed commit: got %d, want %d", got, workerBefore)
	}
	if _, ok := l.idempotency["task:task-2:proof-2"]; ok {
		t.Fatal("failed commit added an idempotency entry to memory")
	}
	if l.nonces["payer"] != 1 {
		t.Fatalf("failed commit consumed nonce 2 in memory: got %d, want 1", l.nonces["payer"])
	}

	// Retrying with the same nonce must settle exactly once from the prior
	// state; the failed attempt must not have advanced the nonce. Clear the
	// fault injection before the retry so it exercises the real commit path.
	clearAtomicTestHooks(l)
	retry, err := l.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2)
	if err != nil {
		t.Fatalf("retry with the same nonce after a failed commit failed: %v", err)
	}
	if retry.AmountUnits != 7_000_000 {
		t.Fatalf("retry amount = %d units, want 7000000", retry.AmountUnits)
	}
	if got := l.BalanceUnits("payer"); got != payerBefore-7_000_000 {
		t.Fatalf("payer balance after retry = %d, want %d (exactly one settlement)", got, payerBefore-7_000_000)
	}
	if got := l.BalanceUnits("worker-2"); got != 7_000_000 {
		t.Fatalf("worker-2 balance after retry = %d, want 7000000", got)
	}
	if _, ok := l.idempotency["task:task-2:proof-2"]; !ok {
		t.Fatal("retry did not record the idempotency key")
	}

	// A restart from disk must see the committed retry, not the failed attempt
	// double-applied, and the first key must still be idempotent.
	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload after failed commit: %v", err)
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore-7_000_000 {
		t.Fatalf("reloaded payer balance = %d, want %d", got, payerBefore-7_000_000)
	}
	if _, ok := l2.idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("prior idempotency index missing after reload")
	}
	txCount := l2.Snapshot()["tx_count"].(int)
	auditLines := auditLineCount(t, auditPath)
	retry2, err := l2.SettleTaskPayout("payer", "worker-2", "task-2", 999, "proof-2", true, 99)
	if err != nil {
		t.Fatalf("retry of the retried task after reload failed: %v", err)
	}
	if retry2.AmountUnits != retry.AmountUnits || !retry2.Timestamp.Equal(retry.Timestamp) {
		t.Fatal("reload retry returned a different transaction than the committed one")
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore-7_000_000 {
		t.Fatalf("reload retry double-settled: payer balance = %d, want %d", got, payerBefore-7_000_000)
	}
	if l2.Snapshot()["tx_count"].(int) != txCount {
		t.Fatal("reload retry appended a transaction")
	}
	if auditLineCount(t, auditPath) != auditLines {
		t.Fatal("reload retry appended an audit record")
	}
	if first.AmountUnits != 12_500_000 {
		t.Fatalf("first settlement amount = %d, want 12500000", first.AmountUnits)
	}
}

// TestCrashAfterAuditBeforeStateRecoversPriorState simulates a process death
// after the audit append but before the state rename (the commit window). The
// disk keeps the prior state and an uncommitted audit tail; reloading must drop
// the tail, recover the prior state and index, and a retry must settle exactly
// once rather than double-settle.
func TestCrashAfterAuditBeforeStateRecoversPriorState(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, funded := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}
	oldState := mustReadFile(t, statePath)
	oldAudit := mustReadFile(t, auditPath)
	priorAuditLines := len(splitNonEmptyLines(oldAudit))
	payerBefore := l.BalanceUnits("payer")

	l.commitHook = func(stage string) error {
		if stage == "after-audit" {
			// Simulate the process dying between the fsynced audit append and
			// the state rename: no rollback, no memory swap.
			return errSimulatedCrash
		}
		return nil
	}
	defer clearAtomicTestHooks(l)

	if _, err := l.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2); !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("expected the simulated crash after the audit append, got %v", err)
	}
	// The state was not renamed; the audit has exactly one uncommitted tail.
	if !bytes.Equal(mustReadFile(t, statePath), oldState) {
		t.Fatal("state file changed before the commit point")
	}
	if got := auditLineCount(t, auditPath); got != priorAuditLines+1 {
		t.Fatalf("audit tail count = %d, want prior + 1 uncommitted record", got)
	}
	if funded != 1000 {
		t.Fatalf("unexpected seed balance %v", funded)
	}

	// Restart: the load must treat the uncommitted audit tail as not part of
	// the committed state, recover the prior state/index, and drop the tail.
	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload after crash before commit: %v", err)
	}
	if got := auditLineCount(t, auditPath); got != priorAuditLines {
		t.Fatalf("uncommitted audit tail not dropped on recovery: got %d lines, want %d", got, priorAuditLines)
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore {
		t.Fatalf("reloaded payer balance = %d, want prior %d (uncommitted tx must not apply)", got, payerBefore)
	}
	if _, ok := l2.idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("prior idempotency index missing after crash recovery")
	}
	if _, ok := l2.idempotency["task:task-2:proof-2"]; ok {
		t.Fatal("uncommitted transaction leaked into the reloaded idempotency index")
	}

	// The retry must settle exactly once from the prior state, not twice and
	// not from the uncommitted tail.
	retry, err := l2.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2)
	if err != nil {
		t.Fatalf("retry after crash-before-commit failed: %v", err)
	}
	if retry.AmountUnits != 7_000_000 {
		t.Fatalf("retry amount = %d units, want 7000000", retry.AmountUnits)
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore-7_000_000 {
		t.Fatalf("payer balance after retry = %d, want %d (exactly one settlement)", got, payerBefore-7_000_000)
	}
	if got := l2.BalanceUnits("worker-2"); got != 7_000_000 {
		t.Fatalf("worker-2 balance after retry = %d, want 7000000", got)
	}
	if got := auditLineCount(t, auditPath); got != priorAuditLines+1 {
		t.Fatalf("audit after retry = %d lines, want prior + 1", got)
	}
}

// TestCrashAfterCommitKeepsNewStateAndIndex simulates a process death after the
// state rename and memory swap (the commit is durable). A restart must see the
// new state and index, and a retry must return the original transaction without
// moving funds again.
func TestCrashAfterCommitKeepsNewStateAndIndex(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, funded := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}
	fundedUnits := int64(funded * 1e6)
	first2, err := l.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2)
	if err != nil {
		t.Fatalf("second settlement failed: %v", err)
	}

	l.commitHook = func(stage string) error {
		if stage == "after-commit" {
			// The state rename and memory swap already happened; simulate the
			// process dying immediately after the commit.
			return errSimulatedCrash
		}
		return nil
	}
	defer clearAtomicTestHooks(l)
	if _, err := l.SettleTaskPayout("payer", "worker-3", "task-3", 3, "proof-3", true, 3); !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("expected the simulated crash after commit, got %v", err)
	}

	// Restart from disk: the committed task-2 and task-3 must both be present.
	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload after crash after commit: %v", err)
	}
	if got := l2.BalanceUnits("payer"); got != fundedUnits-12_500_000-7_000_000-3_000_000 {
		t.Fatalf("reloaded payer balance = %d, want %d", got, fundedUnits-12_500_000-7_000_000-3_000_000)
	}
	if got := l2.BalanceUnits("worker-3"); got != 3_000_000 {
		t.Fatalf("worker-3 balance after restart = %d, want 3000000", got)
	}
	for _, key := range []string{"task:task-1:proof-1", "task:task-2:proof-2", "task:task-3:proof-3"} {
		if _, ok := l2.idempotency[key]; !ok {
			t.Fatalf("post-commit idempotency index missing %q after restart", key)
		}
	}

	// Retry task-2 with a different amount/nonce: it must return the original
	// transaction and move nothing.
	txCount := l2.Snapshot()["tx_count"].(int)
	auditLines := auditLineCount(t, auditPath)
	retry, err := l2.SettleTaskPayout("payer", "worker-2", "task-2", 999, "proof-2", true, 99)
	if err != nil {
		t.Fatalf("retry after crash-after-commit failed: %v", err)
	}
	if retry.AmountUnits != first2.AmountUnits || !retry.Timestamp.Equal(first2.Timestamp) {
		t.Fatal("retry returned a different transaction than the committed one")
	}
	if got := l2.BalanceUnits("payer"); got != fundedUnits-12_500_000-7_000_000-3_000_000 {
		t.Fatalf("retry double-settled after commit: payer balance = %d", got)
	}
	if l2.Snapshot()["tx_count"].(int) != txCount {
		t.Fatal("retry appended a transaction after commit")
	}
	if auditLineCount(t, auditPath) != auditLines {
		t.Fatal("retry appended an audit record after commit")
	}
}

// TestReloadRebuildsAuditFromState covers the recovery path where the audit log
// is missing or shorter than the committed state (for example after restoring a
// state into a fresh ledger): the audit must be rebuilt from the state and the
// idempotency index must survive.
func TestReloadRebuildsAuditFromState(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, funded := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("settlement failed: %v", err)
	}
	if err := os.Remove(auditPath); err != nil {
		t.Fatalf("remove audit: %v", err)
	}

	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload with missing audit: %v", err)
	}
	if got := auditLineCount(t, auditPath); got != 2 {
		t.Fatalf("audit was not rebuilt from state: got %d records, want 2", got)
	}
	if _, ok := l2.idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("idempotency index missing after audit rebuild")
	}
	txCount := l2.Snapshot()["tx_count"].(int)
	retry, err := l2.SettleTaskPayout("payer", "worker-1", "task-1", 5, "proof-1", true, 50)
	if err != nil {
		t.Fatalf("retry after audit rebuild failed: %v", err)
	}
	if retry.AmountUnits != 12_500_000 {
		t.Fatalf("retry amount = %d, want the original 12500000", retry.AmountUnits)
	}
	if l2.Snapshot()["tx_count"].(int) != txCount {
		t.Fatal("retry appended a transaction after audit rebuild")
	}
	if funded != 1000 {
		t.Fatalf("unexpected funded balance %v", funded)
	}
}

// TestReloadLeavesInSyncAuditUntouched pins that reconciliation is a no-op
// when the audit already matches the committed state: a plain reload must not
// rewrite the audit or the state file.
func TestReloadLeavesInSyncAuditUntouched(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, _ := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("settlement failed: %v", err)
	}
	oldState := mustReadFile(t, statePath)
	oldAudit := mustReadFile(t, auditPath)

	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !bytes.Equal(mustReadFile(t, statePath), oldState) {
		t.Fatal("reload rewrote the state file although it was already current")
	}
	if !bytes.Equal(mustReadFile(t, auditPath), oldAudit) {
		t.Fatal("reload rewrote the audit file although it already matched the state")
	}
	if _, ok := l2.idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("idempotency index missing after plain reload")
	}
}

// TestCrashMidAuditAppendTruncatesPartialLine simulates a process death while
// the audit append was being written: the final line is a fragment without a
// newline. Reloading must drop the fragment and recover the prior committed
// state/index, and a retry must settle exactly once.
func TestCrashMidAuditAppendTruncatesPartialLine(t *testing.T) {
	statePath, auditPath := atomicTestPaths(t)
	l, _ := newFundedPersistentLedger(t, filepath.Dir(statePath), "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}
	oldState := mustReadFile(t, statePath)
	oldAudit := mustReadFile(t, auditPath)
	priorAuditLines := len(splitNonEmptyLines(oldAudit))
	payerBefore := l.BalanceUnits("payer")

	// Append a torn final line: valid JSON is not required for a fragment.
	f, err := os.OpenFile(auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open audit for partial append: %v", err)
	}
	if _, err := f.Write([]byte(`{"hash":"torn,`)); err != nil {
		f.Close()
		t.Fatalf("append partial audit line: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close audit: %v", err)
	}

	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload with partial audit tail: %v", err)
	}
	if got := auditLineCount(t, auditPath); got != priorAuditLines {
		t.Fatalf("partial audit line not truncated: got %d lines, want %d", got, priorAuditLines)
	}
	if !bytes.Equal(mustReadFile(t, statePath), oldState) {
		t.Fatal("state changed while recovering a partial audit tail")
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore {
		t.Fatalf("payer balance after partial-tail recovery = %d, want prior %d", got, payerBefore)
	}
	if _, ok := l2.idempotency["task:task-1:proof-1"]; !ok {
		t.Fatal("prior idempotency index missing after partial-tail recovery")
	}
	retry, err := l2.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 2)
	if err != nil {
		t.Fatalf("retry after partial-tail recovery failed: %v", err)
	}
	if retry.AmountUnits != 7_000_000 {
		t.Fatalf("retry amount = %d, want 7000000", retry.AmountUnits)
	}
	if got := l2.BalanceUnits("payer"); got != payerBefore-7_000_000 {
		t.Fatalf("payer balance after retry = %d, want %d (exactly one settlement)", got, payerBefore-7_000_000)
	}
}
