package token

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// newFundedPersistentLedger opens a ledger on fresh on-disk state and funds
// the payer account so a settlement has funds to move.
func newFundedPersistentLedger(t *testing.T, dir, stateName, auditName string) (*Ledger, float64) {
	t.Helper()
	l, err := NewPersistentLedger("MHC", "protocol", filepath.Join(dir, stateName), filepath.Join(dir, auditName))
	if err != nil {
		t.Fatalf("open persistent ledger: %v", err)
	}
	const funded = 1000.0
	if _, err := l.Mint("protocol", "payer", funded, "seed"); err != nil {
		t.Fatalf("seed mint failed: %v", err)
	}
	return l, funded
}

// TestSettleTaskPayoutIdempotentAcrossRestartReload is the required scenario:
// settle a task, drop the in-memory ledger, reload from disk, then retry the
// same settlement with a higher nonce. The retry must return the original
// transaction and must not move funds a second time.
func TestSettleTaskPayoutIdempotentAcrossRestartReload(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	auditPath := filepath.Join(tmp, "audit.jsonl")

	l1, funded := newFundedPersistentLedger(t, tmp, "state.json", "audit.jsonl")
	fundedUnits := int64(funded * 1e6)
	first, err := l1.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1)
	if err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}

	// Full restart: the ledger (and its in-memory idempotency map) is gone;
	// only the state file and audit log survive.
	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload ledger after restart: %v", err)
	}
	if got := l2.Balance("payer"); got != funded-12.5 {
		t.Fatalf("payer balance after reload = %v, want %v", got, funded-12.5)
	}
	if got := l2.Balance("worker-1"); got != 12.5 {
		t.Fatalf("worker balance after reload = %v, want 12.5", got)
	}
	txCountBefore := l2.Snapshot()["tx_count"].(int)
	auditLinesBefore := len(splitNonEmptyLines(mustReadFile(t, auditPath)))

	// Retry the same task/proof with a higher nonce and a different amount.
	// The idempotency key (task:<task_id>:<proof_id>) must short-circuit
	// before any balance movement or nonce check.
	retry, err := l2.SettleTaskPayout("payer", "worker-1", "task-1", 999, "proof-1", true, 99)
	if err != nil {
		t.Fatalf("retry of settled task after reload failed: %v", err)
	}
	if retry.Type != first.Type || retry.From != first.From || retry.To != first.To ||
		retry.AmountUnits != first.AmountUnits || retry.Memo != first.Memo ||
		!retry.Timestamp.Equal(first.Timestamp) {
		t.Fatalf("retry returned a different transaction: first=%+v retry=%+v", first, retry)
	}
	if got := l2.Balance("payer"); got != funded-12.5 {
		t.Fatalf("payer balance changed on retry after reload: %v, want %v", got, funded-12.5)
	}
	if got := l2.Balance("worker-1"); got != 12.5 {
		t.Fatalf("worker balance changed on retry after reload: %v, want 12.5", got)
	}
	if got := l2.Snapshot()["tx_count"].(int); got != txCountBefore {
		t.Fatalf("retry appended a transaction: tx_count %d -> %d", txCountBefore, got)
	}
	if got := l2.Snapshot()["total_supply_units"].(int64); got != fundedUnits {
		t.Fatalf("total supply changed on retry after reload: %v", got)
	}
	if got := len(splitNonEmptyLines(mustReadFile(t, auditPath))); got != auditLinesBefore {
		t.Fatalf("retry appended an audit record: %d -> %d", auditLinesBefore, got)
	}
}

// TestNewSettlementStillSucceedsAfterReload proves the reload fix does not
// turn idempotency into a global freeze: a genuinely new task/proof pair,
// presented with a higher nonce, must still settle on the reloaded ledger.
func TestNewSettlementStillSucceedsAfterReload(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	auditPath := filepath.Join(tmp, "audit.jsonl")

	l1, funded := newFundedPersistentLedger(t, tmp, "state.json", "audit.jsonl")
	first, err := l1.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1)
	if err != nil {
		t.Fatalf("first settlement failed: %v", err)
	}

	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload ledger after restart: %v", err)
	}
	txCountBefore := l2.Snapshot()["tx_count"].(int)

	second, err := l2.SettleTaskPayout("payer", "worker-2", "task-2", 7, "proof-2", true, 100)
	if err != nil {
		t.Fatalf("new settlement after reload failed: %v", err)
	}
	if second.AmountUnits != 7_000_000 {
		t.Fatalf("new settlement amount = %v units, want 7000000", second.AmountUnits)
	}
	if got := l2.Balance("payer"); got != funded-12.5-7 {
		t.Fatalf("payer balance after new settlement = %v, want %v", got, funded-12.5-7)
	}
	if got := l2.Balance("worker-2"); got != 7 {
		t.Fatalf("worker-2 balance after new settlement = %v, want 7", got)
	}
	if got := l2.Snapshot()["tx_count"].(int); got != txCountBefore+1 {
		t.Fatalf("tx_count = %d, want %d (one new transaction)", got, txCountBefore+1)
	}

	// The earlier key must remain idempotent even after the new settlement.
	retry, err := l2.SettleTaskPayout("payer", "worker-1", "task-1", 1, "proof-1", true, 101)
	if err != nil {
		t.Fatalf("retry of earlier task after new settlement failed: %v", err)
	}
	if retry.AmountUnits != first.AmountUnits {
		t.Fatalf("retry returned %v units, want the original settlement", retry.AmountUnits)
	}
	if got := l2.Balance("payer"); got != funded-12.5-7 {
		t.Fatalf("payer balance changed on late retry: %v, want %v", got, funded-12.5-7)
	}
	if got := l2.Snapshot()["tx_count"].(int); got != txCountBefore+1 {
		t.Fatalf("late retry appended a transaction: tx_count = %d, want %d", got, txCountBefore+1)
	}
}

// TestSettleTaskPayoutIdempotentAfterBackupRestore exercises the second
// persistence path (Backup/Restore used by operations): the index must be
// captured in the backup and restored with the balances.
func TestSettleTaskPayoutIdempotentAfterBackupRestore(t *testing.T) {
	tmp := t.TempDir()
	l1, funded := newFundedPersistentLedger(t, tmp, "state.json", "audit.jsonl")
	first, err := l1.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1)
	if err != nil {
		t.Fatalf("settlement failed: %v", err)
	}

	backupPath := filepath.Join(tmp, "backup.json")
	if err := l1.Backup(backupPath); err != nil {
		t.Fatalf("backup failed: %v", err)
	}

	restoreDir := t.TempDir()
	restored, err := NewPersistentLedger("MHC", "protocol", filepath.Join(restoreDir, "state.json"), filepath.Join(restoreDir, "audit.jsonl"))
	if err != nil {
		t.Fatalf("open restore target: %v", err)
	}
	// Seed the restore target so Restore demonstrably replaces its state.
	if _, err := restored.Mint("protocol", "other", 5, "to be wiped"); err != nil {
		t.Fatalf("seed mint on restore target failed: %v", err)
	}
	if err := restored.Restore(backupPath); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	if got := restored.Balance("other"); got != 0 {
		t.Fatalf("restore did not replace prior state: other balance = %v, want 0", got)
	}
	if got := restored.Balance("payer"); got != funded-12.5 {
		t.Fatalf("payer balance after restore = %v, want %v", got, funded-12.5)
	}
	txCountBefore := restored.Snapshot()["tx_count"].(int)

	retry, err := restored.SettleTaskPayout("payer", "worker-1", "task-1", 1, "proof-1", true, 50)
	if err != nil {
		t.Fatalf("retry after restore failed: %v", err)
	}
	if retry.AmountUnits != first.AmountUnits || !retry.Timestamp.Equal(first.Timestamp) {
		t.Fatalf("retry after restore returned a different transaction: first=%+v retry=%+v", first, retry)
	}
	if got := restored.Balance("payer"); got != funded-12.5 {
		t.Fatalf("payer balance changed on retry after restore: %v, want %v", got, funded-12.5)
	}
	if got := restored.Balance("worker-1"); got != 12.5 {
		t.Fatalf("worker balance changed on retry after restore: %v, want 12.5", got)
	}
	if got := restored.Snapshot()["tx_count"].(int); got != txCountBefore {
		t.Fatalf("retry after restore appended a transaction: tx_count = %d, want %d", got, txCountBefore)
	}
}

// TestLoadStateWithoutIdempotencyKeyStillAllowsNewSettlement covers backward
// compatibility: state files written before the index existed have no
// "idempotency" key. Loading must yield a usable, non-nil index so the next
// settlement neither panics on map assignment nor loses the new key.
func TestLoadStateWithoutIdempotencyKeyStillAllowsNewSettlement(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	// Pre-fix format: no "idempotency" member at all.
	if err := os.WriteFile(statePath, []byte(`{
  "schema_version": 2,
  "symbol": "MHC",
  "asset": {"symbol": "MHC", "decimals": 6},
  "minter": "protocol",
  "balances_units": {"payer": 1000000000},
  "balances": {"payer": 1000},
  "txns": [],
  "total_supply_units": 1000000000,
  "total_supply": 1000,
  "nonces": {}
}`), 0o600); err != nil {
		t.Fatalf("write legacy state: %v", err)
	}

	l, err := NewPersistentLedger("MHC", "protocol", statePath, "")
	if err != nil {
		t.Fatalf("load legacy state: %v", err)
	}
	if l.idempotency == nil {
		t.Fatal("loaded ledger has a nil idempotency index; assigning to it would panic")
	}
	if got := l.Balance("payer"); got != 1000 {
		t.Fatalf("payer balance after legacy load = %v, want 1000", got)
	}

	// First settlement on the reloaded ledger must work and persist its key.
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 5, "proof-1", true, 1); err != nil {
		t.Fatalf("settlement on legacy-loaded ledger failed: %v", err)
	}
	if got := l.Balance("payer"); got != 995 {
		t.Fatalf("payer balance = %v, want 995", got)
	}

	// The new key must have been persisted, so a later reload still
	// recognises it as a retry.
	l2, err := NewPersistentLedger("MHC", "protocol", statePath, "")
	if err != nil {
		t.Fatalf("reload after legacy load: %v", err)
	}
	retry, err := l2.SettleTaskPayout("payer", "worker-1", "task-1", 5, "proof-1", true, 2)
	if err != nil {
		t.Fatalf("retry after reload from legacy state failed: %v", err)
	}
	if retry.AmountUnits != 5_000_000 {
		t.Fatalf("retry amount = %v units, want 5000000", retry.AmountUnits)
	}
	if got := l2.Balance("payer"); got != 995 {
		t.Fatalf("payer balance changed on retry from legacy state: %v, want 995", got)
	}
}

// TestStateFilePersistsIdempotencyIndex pins the serialization boundary: the
// durable index must be present in the state document itself, not only in
// memory, so a reload cannot lose it.
func TestStateFilePersistsIdempotencyIndex(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	l, funded := newFundedPersistentLedger(t, tmp, "state.json", "audit.jsonl")
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-1", 12.5, "proof-1", true, 1); err != nil {
		t.Fatalf("settlement failed: %v", err)
	}

	raw := mustReadFile(t, statePath)
	var state persistentState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("parse state file: %v", err)
	}
	tx, ok := state.Idempotency["task:task-1:proof-1"]
	if !ok {
		t.Fatalf("state file has no idempotency entry for task:task-1:proof-1; keys=%v", mapKeys(state.Idempotency))
	}
	if tx.AmountUnits != 12_500_000 || tx.To != "worker-1" || tx.Type != TxTransfer {
		t.Fatalf("idempotency entry = %+v, want 12.5 transfer to worker-1", tx)
	}
	if len(state.Idempotency) != 1 {
		t.Fatalf("idempotency index has %d entries, want 1", len(state.Idempotency))
	}
	if funded != 1000 {
		t.Fatalf("unexpected funded balance %v", funded)
	}
}

func mapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

// TestCloneIdempotencyNeverNil pins the pure helper contract: cloning a nil
// (legacy/empty) index must yield a usable non-nil map, and the copy must not
// alias the source.
func TestCloneIdempotencyNeverNil(t *testing.T) {
	if got := cloneIdempotencyLocked(nil); got == nil {
		t.Fatal("cloneIdempotencyLocked(nil) = nil, want non-nil empty map")
	}
	if got := cloneIdempotencyLocked(map[string]Tx{}); got == nil {
		t.Fatal("cloneIdempotencyLocked(empty) = nil, want non-nil empty map")
	}

	src := map[string]Tx{"k": {Type: TxTransfer, To: "worker", AmountUnits: 7}}
	got := cloneIdempotencyLocked(src)
	if len(got) != 1 || got["k"].AmountUnits != 7 {
		t.Fatalf("clone = %+v, want one entry with 7 units", got)
	}
	got["k"] = Tx{Type: TxMint, AmountUnits: 99}
	if src["k"].AmountUnits != 7 {
		t.Fatal("clone aliases the source map; mutating the clone changed the original")
	}
}

// TestMintIdempotentAcrossRestartReload shows the fix is not settlement-only:
// any entry point that records an idempotency key keeps it across reload.
func TestMintIdempotentAcrossRestartReload(t *testing.T) {
	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "state.json")
	auditPath := filepath.Join(tmp, "audit.jsonl")

	l1, funded := newFundedPersistentLedger(t, tmp, "state.json", "audit.jsonl")
	fundedUnits := int64(funded * 1e6)
	first, err := l1.MintWithControls("protocol", "minted", 25, "keyed mint", "mint-key-1", 5)
	if err != nil {
		t.Fatalf("keyed mint failed: %v", err)
	}
	if first.AmountUnits != 25_000_000 {
		t.Fatalf("keyed mint amount = %v units, want 25000000", first.AmountUnits)
	}

	l2, err := NewPersistentLedger("MHC", "protocol", statePath, auditPath)
	if err != nil {
		t.Fatalf("reload ledger after restart: %v", err)
	}
	if got := l2.Balance("minted"); got != 25 {
		t.Fatalf("minted balance after reload = %v, want 25", got)
	}
	txCountBefore := l2.Snapshot()["tx_count"].(int)

	retry, err := l2.MintWithControls("protocol", "minted", 25, "keyed mint", "mint-key-1", 77)
	if err != nil {
		t.Fatalf("keyed mint retry after reload failed: %v", err)
	}
	if retry.AmountUnits != first.AmountUnits || !retry.Timestamp.Equal(first.Timestamp) {
		t.Fatalf("retry returned a different mint: first=%+v retry=%+v", first, retry)
	}
	if got := l2.Balance("minted"); got != 25 {
		t.Fatalf("minted balance changed on retry after reload: %v, want 25", got)
	}
	if got := l2.Snapshot()["total_supply_units"].(int64); got != fundedUnits+25_000_000 {
		t.Fatalf("total supply after retry = %v, want %v", got, fundedUnits+25_000_000)
	}
	if got := l2.Snapshot()["tx_count"].(int); got != txCountBefore {
		t.Fatalf("retry appended a transaction: tx_count = %d, want %d", got, txCountBefore)
	}
}
