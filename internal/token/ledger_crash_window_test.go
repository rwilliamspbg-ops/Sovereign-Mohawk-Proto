package token

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// This file simulates the #563 commit write-ordering window: the audit append
// and fsync, the state temp write and fsync, the atomic rename, the directory
// fsync and the in-memory swap, with a process death injected at the points
// where the commit sequence can leave durable state behind.
//
// Crash points covered (see cwCrashHook and the tests below):
//
//	A. after the audit fsync, before the state temp/rename  -> old state +
//	   an uncommitted audit tail (the rename never happened).
//	B. after the temp fsync, before/around the rename       -> the rename is
//	   atomic, so the observable disk is either (A) or the new state with a
//	   matching audit; both are exercised, including a full valid stale temp
//	   and a torn temp left beside them.
//	C. after the rename, before the directory fsync          -> a lost rename
//	   leaves the same observable disk as (A): old state + new audit tail.
//	   Recovery must treat the settlement as not committed and a retry must
//	   settle exactly once (at-least-once, never a double settle).
//	D. after the rename and memory swap                      -> new state +
//	   new audit; a retry must return the original tx through the idempotency
//	   key and move nothing, and the nonce high-water must survive reload.
//	E. during the audit append, before the audit fsync       -> a torn audit
//	   tail and no complete record; recovery drops the fragment and keeps the
//	   prior state/index (TestCrashBeforeAuditFsync...).
//
// What this simulation is: an in-process injection of the durable-state
// combinations the commit sequence can produce, followed by a reload that
// exercises loadState/reconcileAuditLocked and the idempotency path.
//
// What it is NOT: it does not simulate real hardware power loss, filesystem
// crash recovery, journal replay, or the atomicity/durability guarantees of
// the underlying rename(2)/fsync. Those are not unit-testable in-process. The
// tests prove the recovery logic and the on-disk invariants for every state
// combination the code path can leave; they do not prove the OS or device
// behaves as the code assumes. In particular, the seams live in the same
// process, so a "crash" here does not reclaim memory or close file descriptors
// the way a process death would; recovery is therefore always exercised by
// constructing a fresh ledger from disk, never by trusting the dying object.

const (
	cwAsset  = ovcMHC
	cwMinter = ovcMinter
	// cwTokens is the per-account funding used by the harness, in whole
	// tokens; operation amounts are whole tokens so the float64/units round
	// trip through the ledger is exact. Funding is deliberately far above
	// any single scenario's outflow so fuzz-generated sequences cannot fail
	// on an incidental balance shortage (which would be a test artifact, not
	// a ledger behavior).
	cwTokens = int64(100_000)
	cwUnits  = int64(1_000_000)
)

var cwAccounts = []string{
	"payer", "worker-1", "worker-2", "worker-3",
	"worker-4", "worker-5", "worker-6", "worker-7",
}

func cwAccount(i int) string { return cwAccounts[i%len(cwAccounts)] }

// cwOpKind identifies the public operation an exercise performs. All of them
// funnel through commitSettlementLocked, so the crash window is the same.
type cwOpKind int

const (
	cwOpMint cwOpKind = iota
	cwOpTransfer
	cwOpBurn
	cwOpSettle
	cwOpReplay
)

// cwOp is one exercise step. amount is in whole tokens; crash is 0 (none), 1
// (die after the audit fsync, before the state rename) or 2 (die after the
// rename and memory swap).
type cwOp struct {
	kind   cwOpKind
	from   int // account index for transfer/burn; unused for mint/settle
	to     int // recipient index for mint/transfer/settle
	amount int64
	crash  int
}

// cwCall is the concrete request behind an op, including the idempotency key
// and nonce so a crashed call can be retried byte-for-byte.
type cwCall struct {
	kind        cwOpKind
	from        string
	to          string
	amountUnits int64
	key         string
	taskID      string // settlement task id; the key is task:<taskID>:proof
	actor       string // minter for mint, payer for settle, sender otherwise
	nonce       uint64
}

func (c cwCall) execute(l *Ledger) (Tx, error) {
	amount := float64(c.amountUnits) / float64(cwUnits)
	switch c.kind {
	case cwOpMint:
		return l.MintWithControls(cwMinter, c.to, amount, "crash-window mint", c.key, c.nonce)
	case cwOpTransfer:
		return l.TransferWithControls(c.from, c.to, amount, TransferOptions{
			IdempotencyKey: c.key,
			Nonce:          c.nonce,
		})
	case cwOpBurn:
		return l.BurnWithControls(c.from, amount, "crash-window burn", c.key, c.nonce)
	case cwOpSettle:
		return l.SettleTaskPayout("payer", c.to, c.taskID, amount, "proof", true, c.nonce)
	}
	return Tx{}, fmt.Errorf("cwCall: unsupported kind %d", c.kind)
}

// cwReplayCallFor builds the replay call for a committed entry. Settlement
// keys encode the task id, so the replay goes through SettleTaskPayout with
// the same task id and a different amount/nonce.
func cwReplayCallFor(entry cwEntry, amountUnits int64, nonce uint64) cwCall {
	call := cwCall{
		kind:        entry.kind,
		from:        entry.actor,
		to:          entry.tx.To,
		amountUnits: amountUnits,
		key:         entry.call.key,
		actor:       entry.actor,
		nonce:       nonce,
	}
	if entry.kind == cwOpSettle {
		call.taskID = strings.TrimSuffix(strings.TrimPrefix(entry.call.key, "task:"), ":proof")
		call.from = "payer"
	}
	return call
}

// cwEntry is one committed, keyed transaction in the independent model.
type cwEntry struct {
	call  cwCall
	tx    Tx
	kind  cwOpKind
	actor string
	nonce uint64
}

// cwModel is an independent ledger of committed effects: balances, supply, the
// transaction chain and the keyed index. It is built only from transactions
// the harness observed commit, never from the ledger's own maps, so a
// discrepancy between the two is a real bug rather than a shared assumption.
type cwModel struct {
	balances map[string]int64
	supply   int64
	txs      []Tx
	keys     map[string]cwEntry
	nonces   map[string]uint64
}

func newCwModel() *cwModel {
	return &cwModel{
		balances: map[string]int64{},
		keys:     map[string]cwEntry{},
		nonces:   map[string]uint64{},
	}
}

// apply folds a committed transaction into the model.
func (m *cwModel) apply(call cwCall, tx Tx) {
	switch tx.Type {
	case TxMint:
		m.balances[tx.To] += tx.AmountUnits
		m.supply += tx.AmountUnits
	case TxTransfer, TxMigrate:
		m.balances[tx.From] -= tx.AmountUnits
		m.balances[tx.To] += tx.AmountUnits
	case TxBurn:
		m.balances[tx.From] -= tx.AmountUnits
		m.supply -= tx.AmountUnits
	default:
		panic(fmt.Sprintf("cwModel: unsupported tx type %q", tx.Type))
	}
	m.txs = append(m.txs, tx)
	if call.key != "" {
		m.keys[call.key] = cwEntry{call: call, tx: tx, kind: call.kind, actor: call.actor, nonce: call.nonce}
	}
	if call.nonce > 0 {
		if call.nonce > m.nonces[call.actor] {
			m.nonces[call.actor] = call.nonce
		}
	}
}

// cwView is the observable state of a ledger used for comparisons.
type cwView struct {
	balances  map[string]int64
	supply    int64
	txCount   int
	auditPrev string
	keys      map[string]Tx
	nonces    map[string]uint64
}

func cwCaptureView(t *testing.T, l *Ledger) cwView {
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
	auditPrev, _ := snap["audit_prev"].(string)
	keys := make(map[string]Tx, len(l.idempotency))
	for key, tx := range l.idempotency {
		keys[key] = tx
	}
	nonces := make(map[string]uint64, len(l.nonces))
	for account, nonce := range l.nonces {
		nonces[account] = nonce
	}
	return cwView{
		balances:  balances,
		supply:    supply,
		txCount:   txCount,
		auditPrev: auditPrev,
		keys:      keys,
		nonces:    nonces,
	}
}

// cwAssertModelMatches asserts the live ledger equals the independent model:
// balances, supply, tx count, audit checkpoint, the full keyed index and the
// nonce high-water marks, plus the on-disk audit == tx chain and conservation.
func cwAssertModelMatches(t *testing.T, l *Ledger, m *cwModel, context string) {
	t.Helper()
	got := cwCaptureView(t, l)
	if got.txCount != len(m.txs) {
		t.Errorf("%s: tx_count = %d, want %d (model)", context, got.txCount, len(m.txs))
	}
	if got.supply != m.supply {
		t.Errorf("%s: total_supply = %d, want %d (model)", context, got.supply, m.supply)
	}
	if !reflect.DeepEqual(got.balances, m.balances) {
		t.Errorf("%s: balances differ from the model:\n got = %v\nwant = %v", context, got.balances, m.balances)
	}
	wantHead := ""
	if len(m.txs) > 0 {
		rebuilt, err := rebuildAuditRecords(m.txs)
		if err != nil {
			t.Fatalf("%s: rebuild model audit: %v", context, err)
		}
		wantHead = rebuilt[len(rebuilt)-1].Hash
	}
	if got.auditPrev != wantHead {
		t.Errorf("%s: audit checkpoint = %q, want %q (model head)", context, got.auditPrev, wantHead)
	}
	if !reflect.DeepEqual(got.nonces, m.nonces) {
		t.Errorf("%s: nonce high-water marks differ from the model:\n got = %v\nwant = %v", context, got.nonces, m.nonces)
	}
	if len(got.keys) != len(m.keys) {
		t.Errorf("%s: idempotency index has %d entries, want %d (model)", context, len(got.keys), len(m.keys))
	}
	for key, entry := range m.keys {
		have, ok := got.keys[key]
		if !ok {
			t.Errorf("%s: committed key %q missing from the idempotency index", context, key)
			continue
		}
		if !ovcSameTx(entry.tx, have) {
			t.Errorf("%s: idempotency[%q] = %+v, want the committed %+v", context, key, have, entry.tx)
		}
	}
	for key := range got.keys {
		if _, ok := m.keys[key]; !ok {
			t.Errorf("%s: idempotency index has uncommitted/extra key %q", context, key)
		}
	}
	checkLedgerInvariants(t, l, context)
	ovcAssertAuditMatchesTxns(t, l)
}

// cwAssertIdempotentIndex replays every committed key with a different amount
// and a strictly higher nonce and asserts the key short-circuits before both
// checks, returning the stored transaction with no ledger movement. This is
// the "no double-settle, no lost idempotent settlement" assertion.
func cwAssertIdempotentIndex(t *testing.T, l *Ledger, m *cwModel, context string) {
	t.Helper()
	before := cwCaptureView(t, l)
	keys := make([]string, 0, len(m.keys))
	for key := range m.keys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entry := m.keys[key]
		nonce := entry.nonce
		if high := l.nonces[entry.actor]; high > nonce {
			nonce = high
		}
		nonce++                                                   // strictly greater than every nonce this account has used
		call := cwReplayCallFor(entry, 10_000_000*cwUnits, nonce) // absurd if the key misses
		got, err := call.execute(l)
		if err != nil {
			t.Errorf("%s: replay of committed key %q failed: %v", context, key, err)
			continue
		}
		if !ovcSameTx(got, entry.tx) {
			t.Errorf("%s: replay of %q returned a different transaction:\n got = %+v\nwant = %+v", context, key, got, entry.tx)
			continue
		}
		if after := cwCaptureView(t, l); !reflect.DeepEqual(before, after) {
			t.Errorf("%s: replay of %q mutated the ledger:\n before = %+v\n after  = %+v", context, key, before, after)
		}
	}
}

// cwHarness drives a sequence of operations through a real persistent ledger
// while tracking the independent model, reloading after every simulated crash
// and asserting the recovery invariants.
type cwHarness struct {
	t           *testing.T
	statePath   string
	auditPath   string
	l           *Ledger
	m           *cwModel
	opSeq       int
	pending     *cwCall // an op that crashed before the rename; retryPending re-runs it
	lastSettled *cwCall // most recent committed settlement, for replayLast
	statePrev   []byte  // state before the last committed op
	statePrev2  []byte  // state before that op (stale temp material)
}

func cwMustOpenLedger(t *testing.T, statePath, auditPath string) *Ledger {
	t.Helper()
	l, err := NewPersistentLedger(cwAsset, cwMinter, statePath, auditPath)
	if err != nil {
		t.Fatalf("open persistent ledger: %v", err)
	}
	return l
}

func cwNewHarness(t *testing.T) *cwHarness {
	t.Helper()
	dir := t.TempDir()
	h := &cwHarness{
		t:         t,
		statePath: filepath.Join(dir, "state.json"),
		auditPath: filepath.Join(dir, "audit.jsonl"),
		m:         newCwModel(),
	}
	h.l = cwMustOpenLedger(t, h.statePath, h.auditPath)
	for i := range cwAccounts {
		tx, err := h.l.Mint(cwMinter, cwAccount(i), float64(cwTokens), "seed")
		if err != nil {
			t.Fatalf("seed mint %s: %v", cwAccount(i), err)
		}
		h.m.apply(cwCall{kind: cwOpMint, to: cwAccount(i), amountUnits: cwTokens * cwUnits, actor: cwMinter}, tx)
	}
	return h
}

// newCall builds the concrete request for op. Sequence numbers double as
// nonces, so every account's nonce is strictly increasing and every key is
// unique except when a test explicitly replays one.
func (h *cwHarness) newCall(op cwOp, seq int) cwCall {
	amountUnits := op.amount * cwUnits
	switch op.kind {
	case cwOpMint:
		return cwCall{kind: op.kind, to: cwAccount(op.to), amountUnits: amountUnits, key: fmt.Sprintf("cw-key-%d", seq), actor: cwMinter, nonce: uint64(seq)}
	case cwOpTransfer:
		from := cwAccount(op.from)
		return cwCall{kind: op.kind, from: from, to: cwAccount(op.to), amountUnits: amountUnits, key: fmt.Sprintf("cw-key-%d", seq), actor: from, nonce: uint64(seq)}
	case cwOpBurn:
		from := cwAccount(op.from)
		return cwCall{kind: op.kind, from: from, amountUnits: amountUnits, key: fmt.Sprintf("cw-key-%d", seq), actor: from, nonce: uint64(seq)}
	case cwOpSettle:
		taskID := fmt.Sprintf("task-%d", seq)
		return cwCall{
			kind:        op.kind,
			from:        "payer",
			to:          cwAccount(op.to),
			amountUnits: amountUnits,
			key:         "task:" + taskID + ":proof",
			taskID:      taskID,
			actor:       "payer",
			nonce:       uint64(seq),
		}
	}
	h.t.Fatalf("cwHarness.newCall: unsupported op kind %d", op.kind)
	return cwCall{}
}

// cwCrashHook returns a commitHook that simulates a process death at stage.
func cwCrashHook(stage string) func(string) error {
	return func(got string) error {
		if got == stage {
			return errSimulatedCrash
		}
		return nil
	}
}

// run executes op, injecting the requested crash, planting the junk a real
// death would leave (torn audit fragment, torn temp, stale valid temp), and
// reloading before returning. It reports the call and whether it committed.
func (h *cwHarness) run(op cwOp) (cwCall, bool) {
	h.t.Helper()
	h.opSeq++
	if op.kind == cwOpReplay {
		if h.lastSettled == nil {
			h.t.Fatalf("replay with no prior settlement")
		}
		h.replayKey(h.lastSettled.key, 10_000_000, uint64(h.opSeq)+1)
		return *h.lastSettled, false
	}
	call := h.newCall(op, h.opSeq)

	beforeView := cwCaptureView(h.t, h.l)
	beforeState := append([]byte{}, mustReadFile(h.t, h.statePath)...)

	if op.crash == 3 {
		// Point "before audit fsync": the process died while appending the
		// audit line, so the audit has a torn tail and the state is untouched.
		// The call was never committed; keep it pending so the retry uses the
		// same key/nonce.
		h.pending = &call
		h.plantTornOnly()
		h.recover()
		return call, false
	}

	switch op.crash {
	case 1:
		h.l.commitHook = cwCrashHook("after-audit")
	case 2:
		h.l.commitHook = cwCrashHook("after-commit")
	case 0:
		h.l.commitHook = nil
	default:
		h.t.Fatalf("invalid crash point %d", op.crash)
	}

	tx, err := call.execute(h.l)
	h.l.commitHook = nil

	if err != nil {
		if !errors.Is(err, errSimulatedCrash) {
			h.t.Fatalf("op %d (%s) failed unexpectedly: %v", h.opSeq, call.key, err)
		}
		if op.crash == 1 {
			// Point A: the rename never happened. Nothing may have moved in
			// memory and the key must not be recorded.
			if _, ok := h.l.idempotency[call.key]; ok {
				h.t.Fatalf("uncommitted %q leaked into the in-memory index after a before-rename crash", call.key)
			}
			if after := cwCaptureView(h.t, h.l); !reflect.DeepEqual(after, beforeView) {
				h.t.Errorf("in-memory ledger changed for an op that never reached the rename:\n before = %+v\n after  = %+v", beforeView, after)
			}
			h.pending = &call
			h.plantCrashJunk(beforeState)
			h.recover()
			return call, false
		}
		if op.crash != 2 {
			h.t.Fatalf("op %d: simulated crash at %d, want 1 (before rename) or 2 (after commit)", h.opSeq, op.crash)
		}
		// Point D: the rename and memory swap happened before the death, so
		// the committed tx is in the index and memory; recover it from there.
		stored, ok := h.l.idempotency[call.key]
		if !ok {
			h.t.Fatalf("after-commit crash: %q missing from the idempotency index", call.key)
		}
		if stored.AmountUnits != call.amountUnits || stored.To != call.to ||
			(call.kind != cwOpMint && call.kind != cwOpBurn && stored.From != call.actor) {
			h.t.Fatalf("after-commit crash index entry %q = %+v, want kind %d %s->%s for %d units", call.key, stored, call.kind, call.actor, call.to, call.amountUnits)
		}
		tx = stored
	}
	h.m.apply(call, tx)
	if call.kind == cwOpSettle {
		h.lastSettled = &call
	}
	h.statePrev2 = h.statePrev
	h.statePrev = beforeState

	if op.crash == 2 {
		// Point D: the commit is durable; junk must not displace it.
		h.plantCrashJunk(beforeState)
		h.recover()
	} else if h.opSeq%7 == 0 {
		// Periodic durability check with no crash: live == fresh reload.
		h.reloadAssert()
	}
	return call, true
}

// retryPending re-runs the call that crashed before the rename with the same
// key, nonce and amount, and must commit exactly once.
func (h *cwHarness) retryPending() cwCall {
	h.t.Helper()
	if h.pending == nil {
		h.t.Fatalf("retryPending: no pending uncommitted call")
	}
	call := *h.pending
	h.pending = nil
	beforeState := append([]byte{}, mustReadFile(h.t, h.statePath)...)
	// A client retry carries the original nonce, but if a newer transaction
	// from the same account committed while the original was uncommitted, the
	// ledger correctly rejects the old nonce as a replay. Bump to the current
	// high-water (same idempotency key) so the retry still settles exactly
	// once; when nothing newer exists the nonce is unchanged.
	if high := h.l.nonces[call.actor]; high >= call.nonce {
		call.nonce = high + 1
	}
	tx, err := call.execute(h.l)
	if err != nil {
		h.t.Fatalf("retry of %q failed: %v", call.key, err)
	}
	h.m.apply(call, tx)
	if call.kind == cwOpSettle {
		h.lastSettled = &call
	}
	h.statePrev2 = h.statePrev
	h.statePrev = beforeState
	h.recover()
	return call
}

// replayKey replays a committed key with a different amount and a higher nonce
// and asserts the idempotency key returns the original tx with no movement.
func (h *cwHarness) replayKey(key string, amountTokens int64, nonce uint64) Tx {
	h.t.Helper()
	entry, ok := h.m.keys[key]
	if !ok {
		h.t.Fatalf("replayKey: %q is not a committed key in the model", key)
	}
	call := cwReplayCallFor(entry, amountTokens*cwUnits, nonce)
	before := cwCaptureView(h.t, h.l)
	got, err := call.execute(h.l)
	if err != nil {
		h.t.Fatalf("replay of %q failed: %v", key, err)
	}
	if !ovcSameTx(got, entry.tx) {
		h.t.Fatalf("replay of %q returned a different transaction:\n got = %+v\nwant = %+v", key, got, entry.tx)
	}
	if after := cwCaptureView(h.t, h.l); !reflect.DeepEqual(before, after) {
		h.t.Fatalf("replay of %q mutated the ledger:\n before = %+v\n after  = %+v", key, before, after)
	}
	return got
}

// reloadAssert replaces the live ledger with a fresh reload and asserts the
// model and the idempotent replay behaviour on the reloaded ledger.
func (h *cwHarness) reloadAssert() {
	h.t.Helper()
	h.l = cwMustOpenLedger(h.t, h.statePath, h.auditPath)
	cwAssertModelMatches(h.t, h.l, h.m, "after reload")
	cwAssertIdempotentIndex(h.t, h.l, h.m, "after reload")
}

// recover reloads from disk (the process-death equivalent) and asserts the
// recovered ledger equals the model and that every committed key still
// replays to its original transaction without movement.
func (h *cwHarness) recover() {
	h.t.Helper()
	h.reloadAssert()
}

// plantCrashJunk leaves the residues of a death around the commit point: a
// torn audit fragment (partial line, no newline), a torn temp, and a stale
// valid temp. None of these may be adopted by recovery.
func (h *cwHarness) plantCrashJunk(preCrashState []byte) {
	h.t.Helper()
	// Torn audit tail: a truncated JSON object with no newline, exactly what
	// a death mid-write leaves after the last complete record.
	f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		h.t.Fatalf("open audit for torn fragment: %v", err)
	}
	if _, err := f.WriteString(`{"hash":"torn,`); err != nil {
		f.Close()
		h.t.Fatalf("append torn audit fragment: %v", err)
	}
	if err := f.Close(); err != nil {
		h.t.Fatalf("close audit: %v", err)
	}

	// Torn temp: a prefix of the current state plus trailing garbage, named
	// like the atomic-write temp so it is the residual a death during the
	// temp write could leave. It is not valid JSON.
	current := mustReadFile(h.t, h.statePath)
	torn := append(append([]byte{}, current[:len(current)*2/3]...), []byte("\nGARBAGE")...)
	if err := cwWriteStateTemp(h.t, h.statePath, torn); err != nil {
		h.t.Fatalf("plant torn temp: %v", err)
	}

	// Complete but stale temp: a valid state from two commits ago. If a
	// loader adopted temps instead of the committed state file, this would
	// resurrect old balances and drop committed transactions.
	if len(h.statePrev2) > 0 {
		if err := cwWriteStateTemp(h.t, h.statePath, h.statePrev2); err != nil {
			h.t.Fatalf("plant stale temp: %v", err)
		}
	}
}

// plantTornOnly leaves a torn audit tail and a torn temp (no stale temp), the
// residue of a death during the audit append itself.
func (h *cwHarness) plantTornOnly() {
	h.t.Helper()
	f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		h.t.Fatalf("open audit for torn fragment: %v", err)
	}
	if _, err := f.WriteString(`{"hash":"torn,`); err != nil {
		f.Close()
		h.t.Fatalf("append torn audit fragment: %v", err)
	}
	if err := f.Close(); err != nil {
		h.t.Fatalf("close audit: %v", err)
	}
	current := mustReadFile(h.t, h.statePath)
	torn := append(append([]byte{}, current[:len(current)*2/3]...), append([]byte{'\n'}, []byte("GARBAGE")...)...)
	if err := cwWriteStateTemp(h.t, h.statePath, torn); err != nil {
		h.t.Fatalf("plant torn temp: %v", err)
	}
}

// cwWriteStateTemp writes data to a temp file using the naming convention of
// the atomic state write so recovery sees a realistic residual directory.
var cwTempSeq int

func cwWriteStateTemp(t *testing.T, statePath string, data []byte) error {
	t.Helper()
	cwTempSeq++
	tmp := filepath.Join(filepath.Dir(statePath), fmt.Sprintf(".state.json.tmp-%016d", cwTempSeq))
	return os.WriteFile(tmp, data, 0o600)
}

// cwAssertEconomicStateEqual compares two views by effect rather than by
// bytes: balances, supply, tx count, and the per-key type/accounts/amount
// (timestamps differ between independently running ledgers, so they are not
// part of the economic state).
func cwAssertEconomicStateEqual(t *testing.T, a, b cwView, context string) {
	t.Helper()
	if a.supply != b.supply {
		t.Errorf("%s: supply %d != %d", context, a.supply, b.supply)
	}
	if a.txCount != b.txCount {
		t.Errorf("%s: tx_count %d != %d", context, a.txCount, b.txCount)
	}
	if !reflect.DeepEqual(a.balances, b.balances) {
		t.Errorf("%s: balances differ:\n A = %v\n B = %v", context, a.balances, b.balances)
	}
	if len(a.keys) != len(b.keys) {
		t.Errorf("%s: key sets differ in size: %d != %d", context, len(a.keys), len(b.keys))
	}
	for key, atx := range a.keys {
		btx, ok := b.keys[key]
		if !ok {
			t.Errorf("%s: key %q present in A but not B", context, key)
			continue
		}
		if atx.Type != btx.Type || atx.From != btx.From || atx.To != btx.To || atx.AmountUnits != btx.AmountUnits || atx.Memo != btx.Memo {
			t.Errorf("%s: key %q settles differ: A = %+v, B = %+v", context, key, atx, btx)
		}
	}
}

// TestCrashMidRenameBothResolutionsRecoverConsistently runs the same settlement
// sequence twice: once with the death before the state rename (point A, with a
// full valid stale temp, a torn temp and a torn audit fragment on disk) and
// once with the death after the rename and memory swap (point D, same junk).
// Both reloads must be consistent; the before-rename scenario must then retry
// the same key and settle exactly once, after which both ledgers hold the same
// economic state for the same transaction sequence.
func TestCrashMidRenameBothResolutionsRecoverConsistently(t *testing.T) {
	newScenario := func(t *testing.T) *cwHarness {
		t.Helper()
		h := cwNewHarness(t)
		if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
			t.Fatalf("baseline settlement did not commit")
		}
		return h
	}

	t.Run("rename_does_not_land", func(t *testing.T) {
		h := newScenario(t)
		preState := mustReadFile(t, h.statePath)
		preAudit := mustReadFile(t, h.auditPath)
		preAuditLines := len(splitNonEmptyLines(preAudit))

		call, ok := h.run(cwOp{kind: cwOpSettle, to: 2, amount: 7, crash: 1})
		if ok {
			t.Fatalf("settlement %q reported committed after a before-rename crash", call.key)
		}
		// The in-memory ledger is still the pre-crash ledger: no memory swap.
		cwAssertModelMatches(t, h.l, h.m, "in-memory ledger after before-rename crash")
		if _, ok := h.l.idempotency[call.key]; ok {
			t.Fatalf("uncommitted %q present in memory after a before-rename crash", call.key)
		}

		h.recover()

		// The state file was not rewritten; the audit lost exactly the
		// uncommitted record and the torn fragment.
		if !bytes.Equal(mustReadFile(t, h.statePath), preState) {
			t.Error("state file changed on recovery from a before-rename crash")
		}
		if got := len(splitNonEmptyLines(mustReadFile(t, h.auditPath))); got != preAuditLines {
			t.Errorf("audit not truncated to the committed prefix after recovery: got %d lines, want %d", got, preAuditLines)
		}
		if !bytes.Equal(mustReadFile(t, h.auditPath), preAudit) {
			t.Error("audit bytes differ from the committed prefix after recovery")
		}
		if _, ok := h.l.idempotency[call.key]; ok {
			t.Fatalf("uncommitted %q leaked into the reloaded index", call.key)
		}
		if got := h.l.BalanceUnits(cwAccount(2)); got != cwTokens*cwUnits {
			t.Errorf("reloaded balance for the unpaid worker = %d, want the seed %d (uncommitted settlement applied)", got, cwTokens*cwUnits)
		}
		// The junk is still on disk (torn temp, stale valid temp, torn audit
		// fragment) and was ignored; the retry must still commit exactly once.
		if outcome := h.retryPending(); outcome.key != call.key {
			t.Errorf("retry key = %q, want %q", outcome.key, call.key)
		}
		h.recover()
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Errorf("worker balance after retry = %d, want %d (exactly one settlement)", got, (cwTokens+7)*cwUnits)
		}
		if got := h.l.BalanceUnits("payer"); got != cwTokens*cwUnits-5*cwUnits-7*cwUnits {
			t.Errorf("payer balance after retry = %d, want %d", got, cwTokens*cwUnits-12*cwUnits)
		}
		if _, ok := h.l.idempotency[call.key]; !ok {
			t.Errorf("retried key %q missing from the index", call.key)
		}
		// A second replay with a different amount must still return the
		// original and move nothing.
		h.replayKey(call.key, 999, 999_999)
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Errorf("replay after retry double-settled: worker balance = %d, want %d", got, (cwTokens+7)*cwUnits)
		}
	})

	t.Run("rename_lands", func(t *testing.T) {
		h := newScenario(t)
		call, ok := h.run(cwOp{kind: cwOpSettle, to: 2, amount: 7, crash: 2})
		if !ok {
			t.Fatalf("settlement %q did not commit after an after-commit crash", call.key)
		}
		// The rename and memory swap happened before the simulated death.
		cwAssertModelMatches(t, h.l, h.m, "in-memory ledger after after-commit crash")
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Fatalf("in-memory worker balance = %d, want %d", got, (cwTokens+7)*cwUnits)
		}

		h.recover()

		// The reload keeps the committed settlement exactly once despite the
		// stale valid temp, the torn temp and the torn audit fragment.
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Errorf("reloaded worker balance = %d, want %d", got, (cwTokens+7)*cwUnits)
		}
		if _, ok := h.l.idempotency[call.key]; !ok {
			t.Fatalf("committed %q missing from the reloaded index", call.key)
		}
		if got := len(splitNonEmptyLines(mustReadFile(t, h.auditPath))); got != 2+len(cwAccounts) {
			t.Errorf("audit lines = %d, want %d (8 seeds + 2 settlements)", got, 2+len(cwAccounts))
		}
		// A replay with a different amount and nonce returns the original tx
		// and moves nothing.
		before := cwCaptureView(t, h.l)
		h.replayKey(call.key, 999, 999_999)
		if after := cwCaptureView(t, h.l); !reflect.DeepEqual(before, after) {
			t.Error("after-commit replay moved funds")
		}
		// A new settlement with a higher nonce still works (continuity).
		if _, ok := h.run(cwOp{kind: cwOpSettle, to: 3, amount: 2}); !ok {
			t.Fatal("post-crash settlement did not commit")
		}
		h.recover()
	})

	t.Run("rename_lost_after_dir_sync", func(t *testing.T) {
		// Point C: the rename happened but the directory fsync did not, so a
		// power loss can leave the old state file while the audit already
		// contains the new record. Simulate exactly that observable: restore
		// the pre-commit state bytes over the new state, keep the audit, then
		// reload. The settlement must be treated as not committed.
		h := newScenario(t)
		preState := mustReadFile(t, h.statePath)
		preAudit := mustReadFile(t, h.auditPath)
		preAuditLines := len(splitNonEmptyLines(preAudit))
		preWorker2 := h.l.BalanceUnits(cwAccount(2))

		// Commit the target normally (without touching the model: this call
		// is about to be rolled back on disk).
		committed, err := h.l.SettleTaskPayout("payer", cwAccount(2), "task-2", 7, "proof", true, 2)
		if err != nil {
			t.Fatalf("commit before the simulated rename loss failed: %v", err)
		}
		if committed.AmountUnits != 7*cwUnits {
			t.Fatalf("commit amount = %d, want %d", committed.AmountUnits, 7*cwUnits)
		}
		// The commit is durable in memory and on disk...
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Fatalf("worker-2 balance before the simulated rename loss = %d, want %d", got, (cwTokens+7)*cwUnits)
		}
		// ...now simulate the lost rename/directory fsync: the state file
		// reverts while the audit keeps the new record.
		if err := os.WriteFile(h.statePath, preState, 0o600); err != nil {
			t.Fatalf("restore pre-commit state: %v", err)
		}
		h.recover()

		if !bytes.Equal(mustReadFile(t, h.statePath), preState) {
			t.Error("recovery rewrote the state file after a lost rename")
		}
		if got := len(splitNonEmptyLines(mustReadFile(t, h.auditPath))); got != preAuditLines {
			t.Errorf("audit not truncated after a lost rename: got %d lines, want %d", got, preAuditLines)
		}
		if !bytes.Equal(mustReadFile(t, h.auditPath), preAudit) {
			t.Error("audit bytes differ from the committed prefix after a lost rename")
		}
		if got := h.l.BalanceUnits(cwAccount(2)); got != preWorker2 {
			t.Errorf("worker-2 balance = %d, want %d (lost rename was applied)", got, preWorker2)
		}
		if _, ok := h.l.idempotency["task:task-2:proof"]; ok {
			t.Error("lost-rename settlement present in the reloaded index")
		}
		// Retry with the same key/nonce: exactly one application.
		retry, err := h.l.SettleTaskPayout("payer", cwAccount(2), "task-2", 7, "proof", true, 2)
		if err != nil {
			t.Fatalf("retry after lost rename failed: %v", err)
		}
		if retry.AmountUnits != 7*cwUnits || retry.To != cwAccount(2) {
			t.Errorf("retry settled the wrong tx: %+v", retry)
		}
		if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
			t.Errorf("worker-2 balance after retry = %d, want %d (exactly one settlement)", got, (cwTokens+7)*cwUnits)
		}
		// Fold the retried settlement into the model and re-check from disk.
		h.m.apply(cwCall{kind: cwOpSettle, from: "payer", to: cwAccount(2), amountUnits: 7 * cwUnits, key: "task:task-2:proof", taskID: "task-2", actor: "payer", nonce: 2}, retry)
		h.reloadAssert()
	})

	t.Run("resolutions_converge", func(t *testing.T) {
		// Re-run both resolutions in fresh ledgers and compare the economic
		// state after the before-rename scenario has retried and the
		// after-commit scenario has settled. Tx timestamps differ between
		// runs, so compare effects, not bytes.
		converge := func(t *testing.T, mode string) (*cwHarness, cwCall) {
			t.Helper()
			h := newScenario(t)
			switch mode {
			case "before_rename":
				call, _ := h.run(cwOp{kind: cwOpSettle, to: 2, amount: 7, crash: 1})
				h.retryPending()
				return h, call
			case "after_commit":
				call, _ := h.run(cwOp{kind: cwOpSettle, to: 2, amount: 7, crash: 2})
				return h, call
			case "lost_rename":
				preState := mustReadFile(t, h.statePath)
				if _, err := h.l.SettleTaskPayout("payer", cwAccount(2), "task-2", 7, "proof", true, 2); err != nil {
					t.Fatalf("lost-rename scenario commit failed: %v", err)
				}
				if err := os.WriteFile(h.statePath, preState, 0o600); err != nil {
					t.Fatalf("restore pre-commit state: %v", err)
				}
				h.recover()
				// The rollback must have dropped the settlement and its index
				// entry; otherwise the "retry" would be an idempotent replay,
				// not a second resolution of the same commit.
				if _, ok := h.l.idempotency["task:task-2:proof"]; ok {
					t.Fatalf("lost-rename settlement still in the index after recovery")
				}
				if got := h.l.BalanceUnits(cwAccount(2)); got != cwTokens*cwUnits {
					t.Fatalf("worker-2 balance = %d, want the seed %d after recovery", got, cwTokens*cwUnits)
				}
				beforeCount := h.l.Snapshot()["tx_count"].(int)
				retry, err := h.l.SettleTaskPayout("payer", cwAccount(2), "task-2", 7, "proof", true, 2)
				if err != nil {
					t.Fatalf("lost-rename retry failed: %v", err)
				}
				if after := h.l.Snapshot()["tx_count"].(int); after != beforeCount+1 {
					t.Fatalf("lost-rename retry appended %d txs, want 1", after-beforeCount)
				}
				call := cwCall{kind: cwOpSettle, from: "payer", to: cwAccount(2), amountUnits: 7 * cwUnits, key: "task:task-2:proof", taskID: "task-2", actor: "payer", nonce: 2}
				h.m.apply(call, retry)
				h.recover()
				return h, call
			}
			t.Fatalf("unknown convergence mode %q", mode)
			return nil, cwCall{}
		}
		hA, callA := converge(t, "before_rename")
		hB, callB := converge(t, "after_commit")
		hC, callC := converge(t, "lost_rename")
		if callA.key != callB.key || callA.key != callC.key {
			t.Fatalf("keys differ across resolutions: %q, %q, %q", callA.key, callB.key, callC.key)
		}
		cwAssertEconomicStateEqual(t, cwCaptureView(t, hA.l), cwCaptureView(t, hB.l), "before-rename+retry vs after-commit")
		cwAssertEconomicStateEqual(t, cwCaptureView(t, hA.l), cwCaptureView(t, hC.l), "before-rename+retry vs lost-rename+retry")
	})
}

// TestCrashBeforeRenameWithCompleteTempNeverAdoptsTemp plants a complete but
// stale state temp (older balances), a torn temp and a torn audit fragment,
// then kills the commit before the rename. Recovery must use the committed
// state file, drop the uncommitted audit tail and ignore every temp, and the
// retry must settle exactly once.
func TestCrashBeforeRenameWithCompleteTempNeverAdoptsTemp(t *testing.T) {
	h := cwNewHarness(t)
	// Two committed settlements/transfers so the stale temp is a complete
	// valid state with balances different from the pre-crash state.
	if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
		t.Fatal("baseline settlement did not commit")
	}
	if _, ok := h.run(cwOp{kind: cwOpTransfer, from: 1, to: 2, amount: 3}); !ok {
		t.Fatal("transfer did not commit")
	}
	preState := mustReadFile(t, h.statePath)
	preAudit := mustReadFile(t, h.auditPath)
	preLines := len(splitNonEmptyLines(preAudit))
	preWorker2 := h.l.BalanceUnits(cwAccount(2))

	// Kill the next commit before the rename.
	h.l.commitHook = cwCrashHook("after-audit")
	if _, err := h.l.SettleTaskPayout("payer", cwAccount(3), "task-crash", 4, "proof", true, uint64(h.opSeq+1)); !errors.Is(err, errSimulatedCrash) {
		t.Fatalf("expected the before-rename simulated crash, got %v", err)
	}
	h.l.commitHook = nil

	// Now leave the residues a death would have produced: a complete valid
	// temp holding an older state (before the transfer), a torn temp and a
	// torn audit fragment. They must not be adopted.
	if err := cwWriteStateTemp(t, h.statePath, h.statePrev2); err != nil {
		t.Fatalf("plant stale complete temp: %v", err)
	}
	current := mustReadFile(t, h.statePath)
	torn := append(append([]byte{}, current[:len(current)*3/4]...), []byte("]{torn")...)
	if err := cwWriteStateTemp(t, h.statePath, torn); err != nil {
		t.Fatalf("plant torn temp: %v", err)
	}
	f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open audit for torn fragment: %v", err)
	}
	if _, err := f.WriteString(`{"hash":"torn,`); err != nil {
		f.Close()
		t.Fatalf("append torn audit fragment: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close audit: %v", err)
	}

	// The uncommitted settlement must not be applied and the temp files must
	// not have been adopted.
	if got := h.l.BalanceUnits(cwAccount(2)); got != preWorker2 {
		t.Errorf("live balance moved on a commit that never renamed: %d, want %d", got, preWorker2)
	}
	h.recover()

	if !bytes.Equal(mustReadFile(t, h.statePath), preState) {
		t.Error("recovery rewrote the committed state file")
	}
	if got := len(splitNonEmptyLines(mustReadFile(t, h.auditPath))); got != preLines {
		t.Errorf("audit not truncated to the committed prefix: got %d lines, want %d", got, preLines)
	}
	if !bytes.Equal(mustReadFile(t, h.auditPath), preAudit) {
		t.Error("audit bytes differ from the committed prefix after recovery")
	}
	if got := h.l.BalanceUnits(cwAccount(2)); got != preWorker2 {
		t.Errorf("reloaded balance(worker-2) = %d, want the pre-crash %d (stale temp not adopted)", got, preWorker2)
	}
	if got := h.l.BalanceUnits(cwAccount(3)); got != cwTokens*cwUnits {
		t.Errorf("reloaded balance(worker-3) = %d, want the seed %d (crashed settlement applied)", got, cwTokens*cwUnits)
	}
	if _, ok := h.l.idempotency["task:task-crash:proof"]; ok {
		t.Error("crashed settlement present in the reloaded index")
	}

	// Retry the same settlement with the same key/nonce: exactly one
	// application, with the junk still on disk.
	retryNonce := uint64(h.opSeq + 1)
	retryTx, err := h.l.SettleTaskPayout("payer", cwAccount(3), "task-crash", 4, "proof", true, retryNonce)
	if err != nil {
		t.Fatalf("retry after before-rename crash with temps on disk failed: %v", err)
	}
	h.m.apply(cwCall{kind: cwOpSettle, from: "payer", to: cwAccount(3), amountUnits: 4 * cwUnits, key: "task:task-crash:proof", taskID: "task-crash", actor: "payer", nonce: retryNonce}, retryTx)
	if got := h.l.BalanceUnits(cwAccount(3)); got != (cwTokens+4)*cwUnits {
		t.Errorf("worker-3 balance after retry = %d, want %d", got, (cwTokens+4)*cwUnits)
	}
	if got := h.l.BalanceUnits(cwAccount(2)); got != preWorker2 {
		t.Errorf("worker-2 balance after retry = %d, want %d (transfer applied twice)", got, preWorker2)
	}
	h.reloadAssert()
	if got := h.l.BalanceUnits(cwAccount(3)); got != (cwTokens+4)*cwUnits {
		t.Errorf("reloaded worker-3 balance = %d, want %d after the retry", got, (cwTokens+4)*cwUnits)
	}
}

// TestCrashTornTempWithMissingStateIsNotAdopted is the negative control for
// temp adoption: with the committed state file missing or torn, a complete
// valid temp and a torn temp must not be used to reconstruct state. The ledger
// must refuse to start over a non-empty audit rather than silently fall back
// to a temp or an empty ledger.
func TestCrashTornTempWithMissingStateIsNotAdopted(t *testing.T) {
	h := cwNewHarness(t)
	if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
		t.Fatal("settlement did not commit")
	}
	if _, ok := h.run(cwOp{kind: cwOpTransfer, from: 1, to: 2, amount: 3}); !ok {
		t.Fatal("transfer did not commit")
	}
	goodState := append([]byte{}, mustReadFile(t, h.statePath)...)
	goodAudit := append([]byte{}, mustReadFile(t, h.auditPath)...)

	// Complete valid temp (the last committed state) plus a torn temp, and
	// the committed state file removed.
	if err := cwWriteStateTemp(t, h.statePath, goodState); err != nil {
		t.Fatalf("plant valid temp: %v", err)
	}
	torn := append([]byte{}, goodState[:len(goodState)/2]...)
	torn = append(torn, []byte("{\"broken\":")...)
	if err := cwWriteStateTemp(t, h.statePath, torn); err != nil {
		t.Fatalf("plant torn temp: %v", err)
	}
	if err := os.Remove(h.statePath); err != nil {
		t.Fatalf("remove state: %v", err)
	}

	// The loader must refuse: it does not read temps and does not start an
	// empty ledger over a non-empty audit.
	if _, err := NewPersistentLedger(cwAsset, cwMinter, h.statePath, h.auditPath); err == nil {
		t.Fatal("loaded a ledger with no committed state file but a non-empty audit and temps present; want refusal")
	} else if !strings.Contains(err.Error(), "state file") && !strings.Contains(err.Error(), "audit log") {
		t.Errorf("error = %v, want a refusal that names the missing state/audit, not a temp parse error", err)
	}
	if _, err := os.Stat(h.statePath); !os.IsNotExist(err) {
		t.Errorf("loader recreated the state file from a temp (stat err = %v), want no state file", err)
	}
	if got := mustReadFile(t, h.auditPath); !bytes.Equal(got, goodAudit) {
		t.Error("failed load modified the audit log")
	}

	// Restore the real committed state and reload: the temps must be ignored
	// and the committed transactions recovered.
	if err := os.WriteFile(h.statePath, goodState, 0o600); err != nil {
		t.Fatalf("restore state: %v", err)
	}
	h.l = cwMustOpenLedger(t, h.statePath, h.auditPath)
	cwAssertModelMatches(t, h.l, h.m, "after restoring the committed state with temps on disk")
	if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+3)*cwUnits {
		t.Errorf("balance(worker-2) = %d, want %d", got, (cwTokens+3)*cwUnits)
	}
	// A torn final state (zero-length) is likewise rejected, not repaired from
	// a temp.
	if err := os.WriteFile(h.statePath, nil, 0o600); err != nil {
		t.Fatalf("truncate state: %v", err)
	}
	if _, err := NewPersistentLedger(cwAsset, cwMinter, h.statePath, h.auditPath); err == nil {
		t.Error("loaded a ledger from a zero-length state file; want rejection")
	}
	if err := os.WriteFile(h.statePath, goodState, 0o600); err != nil {
		t.Fatalf("restore state: %v", err)
	}
	h.l = cwMustOpenLedger(t, h.statePath, h.auditPath)
	cwAssertModelMatches(t, h.l, h.m, "after restoring a torn-state replacement")
}

// TestCrashAfterCommitKeepsCommittedStateAndReplayProtectsNonces covers the
// post-commit death (point D): the settlement is in the state and audit, the
// nonce high-water survives reload, a replay with a different amount/nonce
// returns the original tx and moves nothing, a stale nonce is rejected, and a
// fresh higher nonce commits normally.
func TestCrashAfterCommitKeepsCommittedStateAndReplayProtectsNonces(t *testing.T) {
	h := cwNewHarness(t)
	if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
		t.Fatal("baseline settlement did not commit")
	}
	call, ok := h.run(cwOp{kind: cwOpSettle, to: 2, amount: 7, crash: 2})
	if !ok {
		t.Fatalf("settlement %q did not commit before the simulated death", call.key)
	}
	h.recover()

	last := h.m.keys[call.key]
	if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
		t.Errorf("reloaded balance(worker-2) = %d, want %d (commit lost)", got, (cwTokens+7)*cwUnits)
	}
	if got, want := h.l.nonces["payer"], last.nonce; got != want {
		t.Errorf("payer nonce after reload = %d, want %d (nonce high-water not persisted)", got, want)
	}
	// A replay with a different amount and nonce returns the original tx and
	// moves nothing.
	before := cwCaptureView(t, h.l)
	retry, err := h.l.SettleTaskPayout("payer", cwAccount(2), call.taskID, 999, "proof", true, last.nonce+999)
	if err != nil {
		t.Fatalf("replay after commit failed: %v", err)
	}
	if !ovcSameTx(retry, h.m.keys[call.key].tx) {
		t.Errorf("replay returned %+v, want the original %+v", retry, h.m.keys[call.key].tx)
	}
	if after := cwCaptureView(t, h.l); !reflect.DeepEqual(before, after) {
		t.Error("replay after commit moved funds or appended a transaction")
	}
	// A new key with the old nonce must be rejected as a replay: the nonce
	// high-water survived the restart.
	if _, err := h.l.TransferWithControls("payer", cwAccount(3), 1, TransferOptions{
		IdempotencyKey: "stale-nonce",
		Nonce:          last.nonce,
	}); err == nil {
		t.Error("transfer with the pre-crash nonce succeeded after restart; replay protection did not survive")
	}
	// A fresh key with a higher nonce commits normally.
	nextNonce := last.nonce + 1
	tx, err := h.l.SettleTaskPayout("payer", cwAccount(3), "task-11", 2, "proof", true, nextNonce)
	if err != nil {
		t.Fatalf("post-crash settlement with a higher nonce failed: %v", err)
	}
	h.m.apply(cwCall{kind: cwOpSettle, from: "payer", to: cwAccount(3), amountUnits: 2 * cwUnits, key: "task:task-11:proof", taskID: "task-11", actor: "payer", nonce: nextNonce}, tx)
	cwAssertModelMatches(t, h.l, h.m, "after post-crash settlement")
	if got := h.l.BalanceUnits(cwAccount(3)); got != (cwTokens+2)*cwUnits {
		t.Errorf("balance(worker-3) = %d, want %d", got, (cwTokens+2)*cwUnits)
	}
	// The audit still equals the tx chain after the post-crash commit.
	ovcAssertAuditMatchesTxns(t, h.l)
}

// TestCrashForeignAuditRecordIsNotApplied pins the recovery rule when the
// audit and the committed state disagree: the state is authoritative, so a
// well-formed but uncommitted (or foreign) audit record is dropped and never
// applied. The commit path cannot produce this state (it appends and renames
// together), so this models external corruption or a rolled-back append.
func TestCrashForeignAuditRecordIsNotApplied(t *testing.T) {
	h := cwNewHarness(t)
	if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
		t.Fatal("settlement did not commit")
	}
	if _, ok := h.run(cwOp{kind: cwOpTransfer, from: 1, to: 2, amount: 3}); !ok {
		t.Fatal("transfer did not commit")
	}

	read, err := readAuditRecords(h.auditPath)
	if err != nil {
		t.Fatalf("read audit: %v", err)
	}
	if len(read.records) == 0 {
		t.Fatal("audit is empty before appending the foreign record")
	}
	forged := Tx{
		Type:        TxTransfer,
		From:        "payer",
		To:          "worker-7",
		Amount:      123,
		AmountUnits: 123 * cwUnits,
		Memo:        "foreign",
		Timestamp:   time.Now().UTC(),
	}
	rec, _, err := auditRecordFor(read.records[len(read.records)-1].Hash, forged)
	if err != nil {
		t.Fatalf("build forged audit record: %v", err)
	}
	line, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("marshal forged record: %v", err)
	}
	f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open audit for foreign record: %v", err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		t.Fatalf("append forged record: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close audit: %v", err)
	}

	// A reload must rebuild the audit from the state and drop the foreign
	// record; the forged transfer must not move value or appear in the index.
	h.reloadAssert()
	if got := h.l.BalanceUnits("worker-7"); got != cwTokens*cwUnits {
		t.Errorf("balance(worker-7) = %d, want the seed %d (foreign audit record applied)", got, cwTokens*cwUnits)
	}
	if got := h.l.BalanceUnits("payer"); got != cwTokens*cwUnits-5*cwUnits {
		t.Errorf("balance(payer) = %d, want %d (foreign record applied)", got, cwTokens*cwUnits-5*cwUnits)
	}
	if _, ok := h.l.idempotency["foreign"]; ok {
		t.Error("foreign audit record present in the idempotency index")
	}
	rebuilt, err := rebuildAuditRecords(h.m.txs)
	if err != nil {
		t.Fatalf("rebuild model audit: %v", err)
	}
	now, err := readAuditRecords(h.auditPath)
	if err != nil {
		t.Fatalf("read audit after recovery: %v", err)
	}
	if !auditRecordsEqual(now.records, rebuilt) {
		t.Errorf("audit was not rebuilt from the committed state: got %d records, want %d", len(now.records), len(rebuilt))
	}
	if now.partial {
		t.Error("audit still has a partial tail after recovery")
	}
}

// TestCrashBeforeAuditFsyncTornAuditTailRecoversPriorState simulates a death
// during the audit append itself (before the audit fsync, point "before audit
// fsync"): the audit ends in a torn fragment, the state is the previous
// commit, and no complete record for the attempt exists. Recovery must drop
// the fragment, keep the prior state/index, and a retry must commit exactly
// once. Unlike a crash after the audit fsync, there is no complete uncommitted
// record to drop - only the torn tail.
func TestCrashBeforeAuditFsyncTornAuditTailRecoversPriorState(t *testing.T) {
	h := cwNewHarness(t)
	if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
		t.Fatal("baseline settlement did not commit")
	}
	preState := mustReadFile(t, h.statePath)
	preAudit := mustReadFile(t, h.auditPath)
	preLines := len(splitNonEmptyLines(preAudit))
	preWorker2 := h.l.BalanceUnits(cwAccount(2))
	payerNonce := h.l.nonces["payer"]

	// Simulate the torn write: a partial audit line with no newline, plus a
	// torn temp from the same window. No complete record for the attempt.
	f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open audit for torn fragment: %v", err)
	}
	if _, err := f.WriteString(`{"hash":"torn,`); err != nil {
		f.Close()
		t.Fatalf("append torn audit fragment: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close audit: %v", err)
	}
	current := mustReadFile(t, h.statePath)
	torn := append(append([]byte{}, current[:len(current)*2/3]...), append([]byte{'\n'}, []byte("GARBAGE")...)...)
	if err := cwWriteStateTemp(t, h.statePath, torn); err != nil {
		t.Fatalf("plant torn temp: %v", err)
	}

	h.recover()

	if !bytes.Equal(mustReadFile(t, h.statePath), preState) {
		t.Error("state changed on recovery from a torn audit tail")
	}
	if got := len(splitNonEmptyLines(mustReadFile(t, h.auditPath))); got != preLines {
		t.Errorf("audit not truncated to the committed prefix: got %d lines, want %d", got, preLines)
	}
	if !bytes.Equal(mustReadFile(t, h.auditPath), preAudit) {
		t.Error("audit bytes differ from the committed prefix after recovery")
	}
	if got := h.l.BalanceUnits(cwAccount(2)); got != preWorker2 {
		t.Errorf("balance(worker-2) = %d, want the pre-crash %d (torn attempt applied)", got, preWorker2)
	}
	if _, ok := h.l.idempotency["task:task-before-fsync:proof"]; ok {
		t.Error("attempt from the torn audit write leaked into the index")
	}

	// Retry the same settlement with the same key/nonce: exactly once.
	retryNonce := payerNonce + 1
	retry, err := h.l.SettleTaskPayout("payer", cwAccount(2), "task-before-fsync", 7, "proof", true, retryNonce)
	if err != nil {
		t.Fatalf("retry after torn audit tail failed: %v", err)
	}
	if retry.AmountUnits != 7*cwUnits || retry.To != cwAccount(2) {
		t.Errorf("retry settled the wrong tx: %+v", retry)
	}
	h.m.apply(cwCall{kind: cwOpSettle, from: "payer", to: cwAccount(2), amountUnits: 7 * cwUnits, key: "task:task-before-fsync:proof", taskID: "task-before-fsync", actor: "payer", nonce: retryNonce}, retry)
	h.reloadAssert()
	if got := h.l.BalanceUnits(cwAccount(2)); got != (cwTokens+7)*cwUnits {
		t.Errorf("balance(worker-2) after retry = %d, want %d", got, (cwTokens+7)*cwUnits)
	}
	if got := h.l.BalanceUnits("payer"); got != cwTokens*cwUnits-5*cwUnits-7*cwUnits {
		t.Errorf("balance(payer) after retry = %d, want %d", got, cwTokens*cwUnits-12*cwUnits)
	}
}
