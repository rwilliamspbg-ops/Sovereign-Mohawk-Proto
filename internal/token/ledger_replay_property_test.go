package token

import (
	"fmt"
	"math/rand"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// This file adds fuzz/property coverage for idempotency/nonce replay and
// persistent reload, which PR #562's sequence fuzz (ledger operations without
// keys) does not exercise:
//
//   - the same key replayed after a reload must return the original
//     transaction and move no value, even when the retry carries a much higher
//     nonce and a different payload (the key is checked before the nonce, so a
//     client retry with a bumped nonce cannot double-apply);
//   - a new key with a nonce at or below the account's high-water mark must be
//     rejected as a replay without mutation, and that high-water mark must
//     survive a reload;
//   - a full model-based fuzz drives keyed mints/transfers/burns/settlements,
//     random reloads and duplicate/stale nonces, and checks the ledger against
//     an independent model after every operation and reload: balances, supply,
//     tx count, the durable idempotency index and the nonce map must match
//     exactly, and the audit log must equal the transaction chain.
//
// Ledger.go and the pre-existing test files are not modified.

const (
	ovcReplayAccounts = 5
	ovcReplayOps      = 40
)

type ovcReplayKind int

const (
	ovcReplayMint ovcReplayKind = iota
	ovcReplayTransfer
	ovcReplayBurn
	ovcReplaySettlement
)

// ovcReplayOp is one keyed ledger operation in the replay fuzz/model.
type ovcReplayOp struct {
	kind   ovcReplayKind
	from   string
	to     string
	amount float64
	key    string
	nonce  uint64
	task   string
	proof  string
}

func (op ovcReplayOp) describe() string {
	switch op.kind {
	case ovcReplayMint:
		return fmt.Sprintf("mint %s (key %q nonce %d)", op.to, op.key, op.nonce)
	case ovcReplayTransfer:
		return fmt.Sprintf("transfer %s->%s %v (key %q nonce %d)", op.from, op.to, op.amount, op.key, op.nonce)
	case ovcReplayBurn:
		return fmt.Sprintf("burn %s %v (key %q nonce %d)", op.from, op.amount, op.key, op.nonce)
	case ovcReplaySettlement:
		return fmt.Sprintf("settle %s->%s task %s proof %s %v (key %q nonce %d)",
			op.from, op.to, op.task, op.proof, op.amount, ovcSettlementKey(op.task, op.proof), op.nonce)
	}
	return fmt.Sprintf("op(kind=%d)", op.kind)
}

// ovcSettlementKey mirrors the key SettleTaskPayout derives. The replay model
// needs it to recognise settlement retries as duplicates; the assertion is
// behavioural (no second transfer) and does not depend on the key string.
func ovcSettlementKey(taskID, proofID string) string {
	return "task:" + taskID + ":" + proofID
}

type ovcReplayEntry struct {
	tx      Tx
	nonce   uint64
	account string
	op      ovcReplayOp
}

// ovcReplayModel is an independent model of the ledger's observable state and
// durable indexes. It is updated only by operations the ledger accepted as new,
// so any divergence after an operation, rejection or reload is a failure.
type ovcReplayModel struct {
	balances  map[string]int64
	supply    int64
	txCount   int
	lastNonce map[string]uint64
	applied   map[string]ovcReplayEntry
}

func ovcNewReplayModel(t *testing.T, l *Ledger) *ovcReplayModel {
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
	m := &ovcReplayModel{
		balances:  cloneInt64Map(balances),
		supply:    supply,
		txCount:   txCount,
		lastNonce: map[string]uint64{},
		applied:   map[string]ovcReplayEntry{},
	}
	for account, nonce := range l.nonces {
		m.lastNonce[account] = nonce
	}
	return m
}

func (m *ovcReplayModel) keyFor(op ovcReplayOp) string {
	if op.kind == ovcReplaySettlement {
		return ovcSettlementKey(op.task, op.proof)
	}
	return op.key
}

func (m *ovcReplayModel) nonceAccount(op ovcReplayOp) string {
	if op.kind == ovcReplayMint {
		return ovcMinter
	}
	return op.from
}

func (m *ovcReplayModel) call(t *testing.T, l *Ledger, op ovcReplayOp) (Tx, error) {
	t.Helper()
	switch op.kind {
	case ovcReplayMint:
		return l.MintWithControls(ovcMinter, op.to, op.amount, "fuzz", op.key, op.nonce)
	case ovcReplayTransfer:
		return l.TransferWithControls(op.from, op.to, op.amount, TransferOptions{IdempotencyKey: op.key, Nonce: op.nonce})
	case ovcReplayBurn:
		return l.BurnWithControls(op.from, op.amount, "fuzz", op.key, op.nonce)
	case ovcReplaySettlement:
		return l.SettleTaskPayout(op.from, op.to, op.task, op.amount, op.proof, true, op.nonce)
	}
	t.Fatalf("unknown replay op kind %d", op.kind)
	return Tx{}, nil
}

func (m *ovcReplayModel) units(t *testing.T, l *Ledger, amount float64) int64 {
	t.Helper()
	units, err := l.AmountToUnits(amount)
	if err != nil {
		t.Fatalf("convert replay amount %v: %v", amount, err)
	}
	return units
}

func ovcSameTx(a, b Tx) bool {
	return a.Type == b.Type &&
		a.From == b.From &&
		a.To == b.To &&
		a.AmountUnits == b.AmountUnits &&
		a.Amount == b.Amount &&
		a.Memo == b.Memo &&
		a.Timestamp.Equal(b.Timestamp)
}

func ovcSameView(a, b sequenceLedgerState) bool {
	return a.totalSupply == b.totalSupply &&
		a.txCount == b.txCount &&
		reflect.DeepEqual(a.balances, b.balances)
}

func ovcDiffView(a, b sequenceLedgerState) string {
	var parts []string
	if a.totalSupply != b.totalSupply {
		parts = append(parts, fmt.Sprintf("supply %d->%d", a.totalSupply, b.totalSupply))
	}
	if a.txCount != b.txCount {
		parts = append(parts, fmt.Sprintf("tx_count %d->%d", a.txCount, b.txCount))
	}
	for account, units := range a.balances {
		if b.balances[account] != units {
			parts = append(parts, fmt.Sprintf("balance(%s) %d->%d", account, units, b.balances[account]))
		}
	}
	for account, units := range b.balances {
		if _, ok := a.balances[account]; !ok && units != 0 {
			parts = append(parts, fmt.Sprintf("new account %s=%d", account, units))
		}
	}
	if len(parts) == 0 {
		return "no observable difference"
	}
	return strings.Join(parts, ", ")
}

// apply applies one operation, updating the model only when the ledger accepts
// it as a new application. Duplicates must return the original transaction
// with no mutation; predicted rejections must leave the ledger untouched.
func (m *ovcReplayModel) apply(t *testing.T, l *Ledger, op ovcReplayOp) {
	t.Helper()
	before := snapshotLedger(t, l)
	units := m.units(t, l, op.amount)
	key := m.keyFor(op)
	account := m.nonceAccount(op)
	entry, duplicate := m.applied[key]

	// Predict insufficient-balance rejections from the model. The nonce check
	// runs before the balance check, so a stale nonce is still a replay.
	insufficient := false
	switch op.kind {
	case ovcReplayTransfer, ovcReplaySettlement:
		insufficient = m.balances[op.from] < units
	case ovcReplayBurn:
		insufficient = m.balances[op.from] < units || m.supply < units
	}

	if duplicate {
		tx, err := m.call(t, l, op)
		if err != nil {
			t.Fatalf("duplicate key %q (%s) returned error %v, want the original transaction", key, op.describe(), err)
		}
		if !ovcSameTx(tx, entry.tx) {
			t.Fatalf("duplicate key %q (%s) returned %+v, want original %+v", key, op.describe(), tx, entry.tx)
		}
		after := snapshotLedger(t, l)
		if !ovcSameView(before, after) {
			t.Fatalf("duplicate key %q (%s) mutated the ledger: %s", key, op.describe(), ovcDiffView(before, after))
		}
		return
	}

	if insufficient {
		_, err := m.call(t, l, op)
		if err == nil {
			t.Fatalf("new key %q (%s) accepted but the model says insufficient balance (have %d, need %d)",
				key, op.describe(), m.balances[op.from], units)
		}
		after := snapshotLedger(t, l)
		if !ovcSameView(before, after) {
			t.Fatalf("rejected insufficient-balance key %q mutated the ledger: %s", key, ovcDiffView(before, after))
		}
		if op.nonce > 0 && op.nonce <= m.lastNonce[account] && !strings.Contains(err.Error(), "replay detected") {
			t.Fatalf("key %q with stale nonce %d <= %d failed with %v, want a replay rejection",
				key, op.nonce, m.lastNonce[account], err)
		}
		return
	}

	tx, err := m.call(t, l, op)
	if err != nil {
		if op.nonce > 0 && op.nonce <= m.lastNonce[account] {
			if !strings.Contains(err.Error(), "replay detected") {
				t.Fatalf("key %q with stale nonce %d <= %d failed with %v, want a replay rejection",
					key, op.nonce, m.lastNonce[account], err)
			}
			after := snapshotLedger(t, l)
			if !ovcSameView(before, after) {
				t.Fatalf("rejected stale nonce for key %q mutated the ledger: %s", key, ovcDiffView(before, after))
			}
			return
		}
		t.Fatalf("new key %q (%s) was rejected: %v", key, op.describe(), err)
	}

	// Commit the model deltas for a genuinely new application.
	switch op.kind {
	case ovcReplayMint:
		m.balances[op.to] += units
		m.supply += units
	case ovcReplayTransfer:
		m.balances[op.from] -= units
		m.balances[op.to] += units
	case ovcReplayBurn:
		m.balances[op.from] -= units
		m.supply -= units
	case ovcReplaySettlement:
		m.balances[op.from] -= units
		m.balances[op.to] += units
	}
	m.txCount++
	if op.nonce > 0 {
		if op.nonce <= m.lastNonce[account] {
			t.Fatalf("key %q: model accepted nonce %d <= high-water %d for %q", key, op.nonce, m.lastNonce[account], account)
		}
		m.lastNonce[account] = op.nonce
	}
	m.applied[key] = ovcReplayEntry{tx: tx, nonce: op.nonce, account: account, op: op}

	if stored, ok := l.idempotency[key]; !ok || !ovcSameTx(stored, tx) {
		t.Errorf("key %q missing or different in the idempotency index: stored=%+v want=%+v", key, stored, tx)
	}
	if op.nonce > 0 && l.nonces[account] != op.nonce {
		t.Errorf("nonce high-water for %q = %d, want %d", account, l.nonces[account], op.nonce)
	}
	if tx.AmountUnits != units {
		t.Errorf("key %q: tx units = %d, want %d", key, tx.AmountUnits, units)
	}
	switch op.kind {
	case ovcReplayMint:
		if tx.Type != TxMint || tx.To != op.to {
			t.Errorf("key %q: mint tx = {%s %s->%s %d}, want mint to %s", key, tx.Type, tx.From, tx.To, tx.AmountUnits, op.to)
		}
	case ovcReplayBurn:
		if tx.Type != TxBurn || tx.From != op.from {
			t.Errorf("key %q: burn tx = {%s %s->%s %d}, want burn from %s", key, tx.Type, tx.From, tx.To, tx.AmountUnits, op.from)
		}
	case ovcReplayTransfer, ovcReplaySettlement:
		if tx.Type != TxTransfer || tx.From != op.from || tx.To != op.to {
			t.Errorf("key %q: transfer tx = {%s %s->%s %d}, want %s->%s", key, tx.Type, tx.From, tx.To, tx.AmountUnits, op.from, op.to)
		}
	}
	m.assertMatches(t, l, "after op "+op.describe())
}

// assertMatches compares the live ledger (including its durable idempotency
// index and nonce map) against the model and verifies the audit log equals the
// transaction chain.
func (m *ovcReplayModel) assertMatches(t *testing.T, l *Ledger, context string) {
	t.Helper()
	got := snapshotLedger(t, l)
	if !reflect.DeepEqual(got.balances, m.balances) {
		t.Errorf("%s: balances differ from model:\n ledger=%v\n model  =%v", context, got.balances, m.balances)
	}
	if got.totalSupply != m.supply {
		t.Errorf("%s: total supply = %d, model %d", context, got.totalSupply, m.supply)
	}
	if got.txCount != m.txCount {
		t.Errorf("%s: tx_count = %d, model %d", context, got.txCount, m.txCount)
	}
	if len(l.idempotency) != len(m.applied) {
		t.Errorf("%s: idempotency index has %d entries, model %d", context, len(l.idempotency), len(m.applied))
	}
	for key, entry := range m.applied {
		stored, ok := l.idempotency[key]
		if !ok {
			t.Errorf("%s: idempotency index missing key %q", context, key)
			continue
		}
		if !ovcSameTx(stored, entry.tx) {
			t.Errorf("%s: idempotency[%q] = %+v, want %+v", context, key, stored, entry.tx)
		}
	}
	wantNonces := map[string]uint64{}
	for account, nonce := range m.lastNonce {
		if nonce > 0 {
			wantNonces[account] = nonce
		}
	}
	if !reflect.DeepEqual(l.nonces, wantNonces) {
		t.Errorf("%s: nonce map = %v, want %v", context, l.nonces, wantNonces)
	}
	checkLedgerInvariants(t, l, context)

	read, err := readAuditRecords(l.auditPath)
	if err != nil {
		t.Fatalf("%s: read audit log: %v", context, err)
	}
	rebuilt, err := rebuildAuditRecords(l.txns)
	if err != nil {
		t.Fatalf("%s: rebuild audit from txns: %v", context, err)
	}
	if !auditRecordsEqual(read.records, rebuilt) {
		t.Errorf("%s: audit log has %d records but the transaction chain rebuilds to %d", context, len(read.records), len(rebuilt))
	}
}

func ovcReloadReplay(t *testing.T, statePath, auditPath string) *Ledger {
	t.Helper()
	reloaded, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload ledger: %v", err)
	}
	return reloaded
}

// FuzzKeyedReplayAcrossReloads drives keyed operations with random reloads,
// duplicate keys (including higher nonces and changed payloads) and stale
// nonces, checking the ledger against a model after every step. Seed 1
// includes a deterministic prologue of duplicates and reloads so the seed
// corpus exercises the interesting paths even if the fuzz input is shrunk.
func FuzzKeyedReplayAcrossReloads(f *testing.F) {
	f.Add(uint64(1))
	f.Add(uint64(2))
	f.Fuzz(func(t *testing.T, seed uint64) {
		rng := rand.New(rand.NewSource(int64(seed)))
		dir := t.TempDir()
		statePath := filepath.Join(dir, "state.json")
		auditPath := filepath.Join(dir, "audit.jsonl")
		l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
		if err != nil {
			t.Fatalf("open persistent ledger: %v", err)
		}
		accounts := make([]string, ovcReplayAccounts)
		for i := range accounts {
			accounts[i] = fmt.Sprintf("acct-%d", i)
			if _, err := l.Mint(ovcMinter, accounts[i], 1_000_000, "seed"); err != nil {
				t.Fatalf("seed mint %s: %v", accounts[i], err)
			}
		}
		m := ovcNewReplayModel(t, l)

		reload := func() *Ledger {
			t.Helper()
			reloaded := ovcReloadReplay(t, statePath, auditPath)
			m.assertMatches(t, reloaded, "after reload")
			return reloaded
		}

		// Deterministic prologue: duplicate key with a higher nonce, stale
		// nonce with a new key, and a reload, so the seed corpus covers the
		// replay paths even if the fuzz input shrinks away. The model applies
		// each step so duplicates/rejections are asserted through the same
		// path as the fuzz-generated operations.
		m.apply(t, l, ovcReplayOp{kind: ovcReplayTransfer, from: accounts[0], to: accounts[1], amount: 10, key: "prologue-dup", nonce: 1})
		m.apply(t, l, ovcReplayOp{kind: ovcReplayTransfer, from: accounts[0], to: accounts[2], amount: 999, key: "prologue-dup", nonce: 1_000})
		m.apply(t, l, ovcReplayOp{kind: ovcReplayTransfer, from: accounts[0], to: accounts[3], amount: 1, key: "prologue-stale", nonce: 1})
		l = reload()

		for i := 0; i < ovcReplayOps; i++ {
			if rng.Float64() < 0.12 {
				l = reload()
				continue
			}
			op := ovcReplayOp{
				kind:   ovcReplayKind(rng.Intn(4)),
				from:   accounts[rng.Intn(len(accounts))],
				to:     accounts[rng.Intn(len(accounts))],
				amount: float64(1 + rng.Intn(50)),
				key:    fmt.Sprintf("k-%d", rng.Intn(6)),
				nonce:  uint64(rng.Intn(8)),
			}
			switch op.kind {
			case ovcReplayMint:
				op.from = ""
			case ovcReplayBurn:
				op.to = ""
			case ovcReplayTransfer, ovcReplaySettlement:
				for op.from == op.to {
					op.to = accounts[rng.Intn(len(accounts))]
				}
			}
			if op.kind == ovcReplaySettlement {
				op.task = fmt.Sprintf("task-%d", rng.Intn(5))
				op.proof = fmt.Sprintf("proof-%d", rng.Intn(3))
			}
			m.apply(t, l, op)
		}

		// Targeted post-reload replays: take up to five recorded keys and
		// resubmit each with a much higher nonce and a changed payload. The
		// key must short-circuit before the nonce and no value may move.
		l = reload()
		keys := make([]string, 0, len(m.applied))
		for key := range m.applied {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for i, key := range keys {
			if i >= 5 {
				break
			}
			entry := m.applied[key]
			replay := entry.op
			replay.nonce = entry.nonce + 1000
			switch replay.kind {
			case ovcReplayMint:
				replay.to = accounts[0]
				replay.amount += 1000
			case ovcReplayTransfer, ovcReplaySettlement:
				// Keep the payload valid for the ledger's self-transfer guard:
				// the key is only consulted after from/to are validated.
				replay.to = accounts[0]
				if replay.to == replay.from {
					replay.to = accounts[1]
				}
				replay.amount += 1000
			case ovcReplayBurn:
				replay.amount += 1000
			}
			before := snapshotLedger(t, l)
			tx, err := m.call(t, l, replay)
			if err != nil {
				t.Fatalf("replay key %q with higher nonce after reload: %v", key, err)
			}
			if !ovcSameTx(tx, entry.tx) {
				t.Fatalf("replay key %q with higher nonce returned %+v, want original %+v", key, tx, entry.tx)
			}
			after := snapshotLedger(t, l)
			if !ovcSameView(before, after) {
				t.Fatalf("replay key %q with higher nonce after reload mutated the ledger: %s", key, ovcDiffView(before, after))
			}
		}

		// A new key carrying the account's high-water nonce must be rejected
		// as a replay and must not mutate, after a reload.
		nonces := make([]string, 0, len(m.lastNonce))
		for account, nonce := range m.lastNonce {
			if nonce > 0 {
				nonces = append(nonces, account)
			}
		}
		sort.Strings(nonces)
		for i, account := range nonces {
			if i >= 3 {
				break
			}
			before := snapshotLedger(t, l)
			key := fmt.Sprintf("stale-%s-%d", account, m.lastNonce[account])
			dest := accounts[0]
			if dest == account {
				dest = accounts[1]
			}
			if _, err := l.TransferWithControls(account, dest, 1, TransferOptions{IdempotencyKey: key, Nonce: m.lastNonce[account]}); err == nil {
				t.Fatalf("stale nonce %d for %q with new key %q was accepted after reload", m.lastNonce[account], account, key)
			} else if !strings.Contains(err.Error(), "replay detected") {
				t.Errorf("stale nonce error = %v, want replay", err)
			}
			after := snapshotLedger(t, l)
			if !ovcSameView(before, after) {
				t.Fatalf("rejected stale nonce after reload mutated the ledger: %s", ovcDiffView(before, after))
			}
		}

		m.assertMatches(t, l, "final")
		l = reload()
		m.assertMatches(t, l, "final reload")
	})
}

// TestKeyedSettlementReplayAcrossReloadsDoesNotDoubleApply is the deterministic
// scenario required for #562-style settlement retries: each task is settled,
// retried with the same key after a reload (higher nonce, different amount and
// recipient), and followed by a genuinely new task. Balances, supply and the
// transaction count must reflect exactly one application per task, and a final
// sweep of every key with a higher nonce must return the original transactions.
func TestKeyedSettlementReplayAcrossReloadsDoesNotDoubleApply(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "state.json")
	auditPath := filepath.Join(dir, "audit.jsonl")

	l, err := NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	const funding = 100_000.0
	if _, err := l.Mint(ovcMinter, "payer", funding, "seed"); err != nil {
		t.Fatalf("seed mint: %v", err)
	}
	supply0 := l.Snapshot()["total_supply_units"].(int64)

	const tasks = 25
	var payer, worker1, worker2 float64
	payer, worker1, worker2 = funding, 0, 0
	txCount0 := l.Snapshot()["tx_count"].(int)
	payerNonce := uint64(0)
	lastPayerNonce := uint64(0)

	type recorded struct {
		task, proof string
		amount      float64
		nonce       uint64
		tx          Tx
	}
	recordedTasks := make([]recorded, 0, tasks)

	for i := 0; i < tasks; i++ {
		task := fmt.Sprintf("task-%d", i)
		proof := fmt.Sprintf("proof-%d", i)
		amount := float64(1 + i%50)
		payerNonce++
		nonce := payerNonce

		first, err := l.SettleTaskPayout("payer", "worker-1", task, amount, proof, true, nonce)
		if err != nil {
			t.Fatalf("settle %s: %v", task, err)
		}
		payer -= amount
		worker1 += amount

		// Same key, same process, higher nonce and different amount/recipient:
		// must return the original tx and move nothing.
		sameProcess, err := l.SettleTaskPayout("payer", "worker-2", task, amount*100, proof, true, nonce+500)
		if err != nil {
			t.Fatalf("same-key retry of %s in process: %v", task, err)
		}
		if !ovcSameTx(first, sameProcess) {
			t.Fatalf("same-key retry of %s in process = %+v, want %+v", task, sameProcess, first)
		}
		if got := l.Balance("payer"); got != payer {
			t.Fatalf("payer balance after in-process retry of %s = %v, want %v", task, got, payer)
		}
		if got := l.Balance("worker-2"); got != worker2 {
			t.Fatalf("worker-2 balance after in-process retry of %s = %v, want %v (retry must not pay twice)", task, got, worker2)
		}

		// Reload: only the state file and audit log survive, including the
		// idempotency index and the payer's nonce high-water mark.
		l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
		if err != nil {
			t.Fatalf("reload after %s: %v", task, err)
		}
		if got := l.Balance("payer"); got != payer {
			t.Fatalf("payer balance after reload following %s = %v, want %v", task, got, payer)
		}
		if got := l.Snapshot()["total_supply_units"].(int64); got != supply0 {
			t.Fatalf("total supply after reload following %s = %d, want %d", task, got, supply0)
		}

		// Same key after reload with a higher nonce, a different amount and a
		// different recipient: still the original tx, no second transfer.
		afterReload, err := l.SettleTaskPayout("payer", "worker-2", task, amount*1000, proof, true, nonce+1000)
		if err != nil {
			t.Fatalf("retry of %s after reload: %v", task, err)
		}
		if !ovcSameTx(first, afterReload) {
			t.Fatalf("retry of %s after reload = %+v, want original %+v", task, afterReload, first)
		}
		if got := l.Balance("payer"); got != payer {
			t.Fatalf("payer balance changed on post-reload retry of %s: %v, want %v", task, got, payer)
		}
		if got := l.Balance("worker-2"); got != worker2 {
			t.Fatalf("worker-2 balance changed on post-reload retry of %s: %v, want %v", task, got, worker2)
		}
		if got := l.Snapshot()["tx_count"].(int); got != txCount0+1 {
			t.Fatalf("tx_count after the first settlement of %s = %d, want %d", task, got, txCount0+1)
		}

		// A genuinely new task with a higher nonce must still settle after the
		// reload, proving idempotency did not freeze the ledger.
		newTask := fmt.Sprintf("task-new-%d", i)
		newProof := fmt.Sprintf("proof-new-%d", i)
		payerNonce++
		newNonce := payerNonce
		newTx, err := l.SettleTaskPayout("payer", "worker-1", newTask, 3, newProof, true, newNonce)
		if err != nil {
			t.Fatalf("new settlement %s after reload: %v", newTask, err)
		}
		payer -= 3
		worker1 += 3
		lastPayerNonce = newNonce
		recordedTasks = append(recordedTasks, recorded{task: task, proof: proof, amount: amount, nonce: nonce, tx: first})
		_ = newTx
		txCount0 = l.Snapshot()["tx_count"].(int)
	}

	// Final sweep: reload once more and retry every recorded task with a much
	// higher nonce, a different amount and recipient. Every retry must return
	// the original tx and change no balance, supply or transaction count.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("final reload: %v", err)
	}
	before := ovcCaptureView(t, l)
	for _, rec := range recordedTasks {
		retry, err := l.SettleTaskPayout("payer", "worker-2", rec.task, rec.amount*1e6, rec.proof, true, rec.nonce+99999)
		if err != nil {
			t.Fatalf("final replay of %s: %v", rec.task, err)
		}
		if !ovcSameTx(rec.tx, retry) {
			t.Fatalf("final replay of %s = %+v, want original %+v", rec.task, retry, rec.tx)
		}
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after final replay sweep")

	if got := l.Balance("payer"); got != payer {
		t.Errorf("final payer balance = %v, want %v", got, payer)
	}
	if got := l.Balance("worker-1"); got != worker1 {
		t.Errorf("final worker-1 balance = %v, want %v", got, worker1)
	}
	if got := l.Balance("worker-2"); got != worker2 {
		t.Errorf("final worker-2 balance = %v, want %v (no retry may pay worker-2)", got, worker2)
	}
	if got := l.Snapshot()["total_supply_units"].(int64); got != supply0 {
		t.Errorf("final total supply = %d, want %d (unchanged)", got, supply0)
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCount0 {
		t.Errorf("final tx_count = %d, want %d", got, txCount0)
	}
	if got := len(l.idempotency); got != 2*tasks {
		t.Errorf("idempotency index has %d entries, want %d (one per first settlement and one per new task)", got, 2*tasks)
	}

	// A new task carrying the payer's current high-water nonce must be rejected
	// as a replay after the reload, and must not move value.
	before = ovcCaptureView(t, l)
	if _, err := l.SettleTaskPayout("payer", "worker-1", "task-stale", 1, "proof-stale", true, lastPayerNonce); err == nil {
		t.Fatalf("settlement with the payer's high-water nonce and a new key was accepted")
	} else if !strings.Contains(err.Error(), "replay detected") {
		t.Errorf("stale settlement error = %v, want replay", err)
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after rejected stale settlement")

	// A strictly higher nonce with a new key must still settle.
	next, err := l.SettleTaskPayout("payer", "worker-1", "task-after-stale", 4, "proof-after-stale", true, lastPayerNonce+1)
	if err != nil {
		t.Fatalf("settlement with a higher nonce after the stale rejection: %v", err)
	}
	if next.AmountUnits != 4_000_000 {
		t.Errorf("new settlement units = %d, want 4000000", next.AmountUnits)
	}
	if got := l.Balance("payer"); got != payer-4 {
		t.Errorf("payer balance after new settlement = %v, want %v", got, payer-4)
	}
}

// TestTransferKeyHigherNonceAfterReloadReturnsOriginal pins the transfer-level
// semantics the fuzz also checks: the same key wins over a higher nonce, a new
// key with a stale nonce is rejected, and a new key with a higher nonce works,
// across an in-process retry and a reload.
func TestTransferKeyHigherNonceAfterReloadReturnsOriginal(t *testing.T) {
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

	first, err := l.TransferWithControls("alice", "bob", 12.5, TransferOptions{IdempotencyKey: "k1", Nonce: 5})
	if err != nil {
		t.Fatalf("first transfer: %v", err)
	}
	// Same key with a higher nonce and a different payload in process.
	dup, err := l.TransferWithControls("alice", "carol", 777, TransferOptions{IdempotencyKey: "k1", Nonce: 999})
	if err != nil {
		t.Fatalf("in-process same-key retry: %v", err)
	}
	if !ovcSameTx(first, dup) {
		t.Fatalf("in-process same-key retry = %+v, want original %+v", dup, first)
	}
	if got := l.Balance("alice"); got != 987.5 {
		t.Errorf("alice balance after in-process retry = %v, want 987.5", got)
	}

	// Reload, then retry the same key with a still higher nonce and a different
	// payload: the durable index must return the original transaction.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	afterReload, err := l.TransferWithControls("alice", "dave", 555, TransferOptions{IdempotencyKey: "k1", Nonce: 1000})
	if err != nil {
		t.Fatalf("post-reload same-key retry: %v", err)
	}
	if !ovcSameTx(first, afterReload) {
		t.Fatalf("post-reload same-key retry = %+v, want original %+v", afterReload, first)
	}
	if got := l.Balance("alice"); got != 987.5 {
		t.Errorf("alice balance after post-reload retry = %v, want 987.5", got)
	}
	if got := l.Balance("bob"); got != 12.5 {
		t.Errorf("bob balance after post-reload retry = %v, want 12.5", got)
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCount0+1 {
		t.Errorf("tx_count after post-reload retry = %d, want %d", got, txCount0+1)
	}

	// New key with a nonce above the high-water mark succeeds.
	second, err := l.TransferWithControls("alice", "bob", 3, TransferOptions{IdempotencyKey: "k2", Nonce: 1000})
	if err != nil {
		t.Fatalf("new-key transfer after reload: %v", err)
	}
	if second.AmountUnits != 3_000_000 {
		t.Errorf("new transfer units = %d, want 3000000", second.AmountUnits)
	}
	// New key with the old high-water nonce (999) must be a replay.
	if _, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k3", Nonce: 999}); err == nil {
		t.Fatalf("new key with stale nonce 999 was accepted")
	} else if !strings.Contains(err.Error(), "replay detected") {
		t.Errorf("stale nonce error = %v, want replay", err)
	}
	if got := l.Balance("alice"); got != 984.5 {
		t.Errorf("alice balance after stale attempt = %v, want 984.5", got)
	}

	// Reload again: both keys still replay to their originals, and a new key
	// with nonce 1003 settles.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("second reload: %v", err)
	}
	if got, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k1", Nonce: 1001}); err != nil || !ovcSameTx(first, got) {
		t.Errorf("k1 replay after second reload = %+v, %v; want original %+v", got, err, first)
	}
	if got, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k2", Nonce: 1002}); err != nil || !ovcSameTx(second, got) {
		t.Errorf("k2 replay after second reload = %+v, %v; want original %+v", got, err, second)
	}
	third, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{IdempotencyKey: "k4", Nonce: 1003})
	if err != nil {
		t.Fatalf("new transfer after second reload: %v", err)
	}
	if third.AmountUnits != 1_000_000 {
		t.Errorf("third transfer units = %d, want 1000000", third.AmountUnits)
	}

	if got := l.Balance("alice"); got != 983.5 {
		t.Errorf("final alice balance = %v, want 983.5 (1000 - 12.5 - 3 - 1)", got)
	}
	if got := l.Balance("bob"); got != 16.5 {
		t.Errorf("final bob balance = %v, want 16.5 (12.5 + 3 + 1)", got)
	}
	if got := l.Snapshot()["total_supply_units"].(int64); got != supply0 {
		t.Errorf("final total supply = %d, want %d (flat)", got, supply0)
	}
	if got := l.Snapshot()["tx_count"].(int); got != txCount0+3 {
		t.Errorf("final tx_count = %d, want %d (one per distinct key)", got, txCount0+3)
	}
	if got := len(l.idempotency); got != 3 {
		t.Errorf("final idempotency entries = %d, want 3", got)
	}
	checkLedgerInvariants(t, l, "final transfer-key state")
}

// TestNonceHighWaterPersistsAcrossReloadWithoutKey checks the nonce map alone
// (no idempotency key): a stale nonce stays rejected after a reload even when
// the retry carries a brand-new key, and a higher nonce still works.
func TestNonceHighWaterPersistsAcrossReloadWithoutKey(t *testing.T) {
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
	if _, err := l.TransferWithControls("alice", "bob", 1, TransferOptions{Nonce: 5}); err != nil {
		t.Fatalf("keyless nonce-5 transfer: %v", err)
	}
	if got := l.Balance("alice"); got != 999 {
		t.Fatalf("alice balance after nonce-5 transfer = %v, want 999", got)
	}

	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	// Same nonce, new key: replay, no movement.
	before := ovcCaptureView(t, l)
	if _, err := l.TransferWithControls("alice", "bob", 2, TransferOptions{IdempotencyKey: "after-reload-stale", Nonce: 5}); err == nil {
		t.Fatalf("stale nonce 5 with a new key after reload was accepted")
	} else if !strings.Contains(err.Error(), "replay detected") {
		t.Errorf("stale nonce error = %v, want replay", err)
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after rejected stale nonce after reload")

	// Higher nonce with a new key succeeds.
	if _, err := l.TransferWithControls("alice", "bob", 3, TransferOptions{IdempotencyKey: "after-reload-new", Nonce: 6}); err != nil {
		t.Fatalf("nonce-6 transfer after reload: %v", err)
	}
	if got := l.Balance("alice"); got != 996 {
		t.Errorf("alice balance after nonce-6 transfer = %v, want 996", got)
	}

	// Reload again: nonce 6 is now the high-water mark, so a new key at nonce
	// 6 is still rejected and nonce 7 settles.
	l, err = NewPersistentLedger(ovcMHC, ovcMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("second reload: %v", err)
	}
	before = ovcCaptureView(t, l)
	if _, err := l.TransferWithControls("alice", "bob", 4, TransferOptions{IdempotencyKey: "after-reload2-stale", Nonce: 6}); err == nil {
		t.Fatalf("stale nonce 6 with a new key after second reload was accepted")
	} else if !strings.Contains(err.Error(), "replay detected") {
		t.Errorf("stale nonce error = %v, want replay", err)
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after rejected stale nonce after second reload")
	if _, err := l.TransferWithControls("alice", "bob", 4, TransferOptions{IdempotencyKey: "after-reload2-new", Nonce: 7}); err != nil {
		t.Fatalf("nonce-7 transfer after second reload: %v", err)
	}
	if got := l.Balance("alice"); got != 992 {
		t.Errorf("final alice balance = %v, want 992 (1000 - 1 - 3 - 4)", got)
	}
	checkLedgerInvariants(t, l, "final nonce-only state")
}
