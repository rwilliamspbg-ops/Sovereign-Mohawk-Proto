package token

import (
	"encoding/binary"
	"os"
	"reflect"
	"testing"
)

// FuzzLedgerCrashWindowRecovery decodes a compact script of operations, each
// with a crash-injection point, and runs it through the persistent ledger with
// the independent model. After every operation (and every reload) the ledger
// must equal the model of committed effects: conservation, audit == tx chain,
// the keyed index and nonce high-water marks, and idempotency under replay.
//
// Encoding: byte 0 is the operation count (1..32); each following 8-byte
// record is:
//
//	byte 0: kind (0 mint, 1 transfer, 2 burn, 3 settle, 4 replay last)
//	byte 1: from account index (ignored for mint/settle)
//	byte 2: to account index
//	bytes 3-6: amount in whole tokens, little-endian uint32 (0 -> 1, capped 1000)
//	byte 7: crash point (0 none, 1 before rename, 2 after commit, 3 during audit write)
//
// Malformed/truncated input stops the scenario without failing: the fuzzer
// explores the well-formed prefixes, and the invariants only run on scenarios
// the decoder understood.
func FuzzLedgerCrashWindowRecovery(f *testing.F) {
	f.Add(cwEncodeFuzzOps([]cwOp{
		{kind: cwOpSettle, to: 1, amount: 5},
		{kind: cwOpSettle, to: 2, amount: 7, crash: 1},
		{kind: cwOpTransfer, from: 1, to: 3, amount: 2},
		{kind: cwOpBurn, from: 4, amount: 1, crash: 2},
		{kind: cwOpMint, to: 6, amount: 3, crash: 3},
	}))
	f.Add(cwEncodeFuzzOps([]cwOp{
		{kind: cwOpMint, to: 2, amount: 10},
		{kind: cwOpTransfer, from: 2, to: 3, amount: 4, crash: 2},
		{kind: cwOpSettle, to: 4, amount: 3, crash: 3},
		{kind: cwOpBurn, from: 5, amount: 2},
		{kind: cwOpTransfer, from: 6, to: 7, amount: 1, crash: 1},
	}))
	f.Fuzz(func(t *testing.T, data []byte) {
		ops, ok := decodeCrashWindowOps(data)
		if !ok {
			return
		}
		h := cwNewHarness(t)
		for i, op := range ops {
			if op.kind == cwOpReplay && h.lastSettled == nil {
				continue
			}
			if op.kind == cwOpSettle && op.to == 0 {
				// The payer is account 0; settling to the payer is a
				// self-transfer and is rejected by design.
				op.to = 1
			}
			if (op.kind == cwOpTransfer || op.kind == cwOpBurn) && op.from == op.to {
				// Self-transfers are rejected by design; skip that account
				// pair so the fuzzer explores committed operations instead.
				op.to = (op.from + 1) % len(cwAccounts)
			}
			h.run(op)
			if op.crash == 0 && i%4 == 3 {
				// Periodic clean reload: live == fresh reload.
				h.reloadAssert()
			}
		}
		if h.pending != nil {
			h.retryPending()
		}
		h.recover()
	})
}

// FuzzLedgerCrashWindowTornFiles fuzzes the residual directory around a
// committed ledger: arbitrary bytes are placed as temp-file contents and as a
// trailing (newline-free) audit fragment. The committed state must be
// unchanged and the reload must succeed and equal the pre-junk ledger. This
// targets the "partial/corrupt temp or torn audit tail" recovery path, not
// the commit ordering itself.
func FuzzLedgerCrashWindowTornFiles(f *testing.F) {
	f.Add([]byte{0x00})
	f.Add([]byte("not json at all"))
	f.Add([]byte("{\"hash\":\"torn,"))
	f.Add([]byte("line one\nline two\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		h := cwNewHarness(t)
		if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
			t.Fatalf("baseline settlement did not commit")
		}
		if _, ok := h.run(cwOp{kind: cwOpTransfer, from: 1, to: 2, amount: 3}); !ok {
			t.Fatalf("transfer did not commit")
		}
		before := cwCaptureView(t, h.l)

		// Newline-free junk so it can only ever be a torn trailing fragment,
		// never a complete malformed audit line (which would be a different,
		// correctly-reported corruption scenario).
		junk := data
		for i, b := range junk {
			if b == '\n' {
				junk[i] = ' '
			}
		}
		if len(junk) > 0 {
			f, err := os.OpenFile(h.auditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatalf("open audit for fuzzed fragment: %v", err)
			}
			if _, err := f.Write(junk); err != nil {
				f.Close()
				t.Fatalf("append fuzzed audit fragment: %v", err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close audit: %v", err)
			}
		}
		// Arbitrary temp contents: a torn temp, a "valid but unrelated" temp,
		// and a truncated copy of the current state with the fuzz bytes appended.
		if err := cwWriteStateTemp(t, h.statePath, junk); err != nil {
			t.Fatalf("plant fuzzed temp: %v", err)
		}
		current := mustReadFile(t, h.statePath)
		cut := len(current) / 2
		if len(junk) > 0 {
			cut += len(junk) % len(current)
		}
		if cut > len(current) {
			cut = len(current)
		}
		truncated := append(append([]byte{}, current[:cut]...), junk...)
		if err := cwWriteStateTemp(t, h.statePath, truncated); err != nil {
			t.Fatalf("plant truncated temp: %v", err)
		}
		if len(h.statePrev2) > 0 {
			if err := cwWriteStateTemp(t, h.statePath, h.statePrev2); err != nil {
				t.Fatalf("plant stale temp: %v", err)
			}
		}

		// The reload must recover the committed state and ignore every byte of
		// fuzz input in temps/audit-tail.
		h.l = cwMustOpenLedger(t, h.statePath, h.auditPath)
		cwAssertModelMatches(t, h.l, h.m, "after fuzzed junk")
		after := cwCaptureView(t, h.l)
		if after.txCount != before.txCount || after.supply != before.supply {
			t.Errorf("fuzzed junk changed the committed state: tx_count %d->%d, supply %d->%d",
				before.txCount, after.txCount, before.supply, after.supply)
		}
		if !reflect.DeepEqual(after.balances, before.balances) {
			t.Errorf("fuzzed junk changed balances:\n before = %v\n after  = %v", before.balances, after.balances)
		}
	})
}

// cwEncodeFuzzOps encodes ops for FuzzLedgerCrashWindowRecovery.
func cwEncodeFuzzOps(ops []cwOp) []byte {
	if len(ops) > 32 {
		ops = ops[:32]
	}
	out := make([]byte, 1+8*len(ops))
	out[0] = byte(len(ops))
	for i, op := range ops {
		off := 1 + 8*i
		kind := byte(op.kind)
		if kind > 4 {
			kind = 0
		}
		out[off] = kind
		out[off+1] = byte(op.from % len(cwAccounts))
		out[off+2] = byte(op.to % len(cwAccounts))
		amount := op.amount
		if amount <= 0 {
			amount = 1
		}
		if amount > 1000 {
			amount = 1000
		}
		binary.LittleEndian.PutUint32(out[off+3:off+7], uint32(amount))
		crash := op.crash
		if crash > 3 {
			crash = 0
		}
		out[off+7] = byte(crash)
	}
	return out
}

// decodeCrashWindowOps parses the fuzz encoding, clamping values into the
// ranges the ledger accepts. It reports false when the input is too short or
// the count is out of range, in which case the fuzz target does nothing.
func decodeCrashWindowOps(data []byte) ([]cwOp, bool) {
	if len(data) < 1 {
		return nil, false
	}
	n := int(data[0])
	if n == 0 || n > 32 {
		return nil, false
	}
	if len(data) < 1+8*n {
		return nil, false
	}
	ops := make([]cwOp, 0, n)
	for i := 0; i < n; i++ {
		off := 1 + 8*i
		op := cwOp{
			kind:   cwOpKind(data[off]),
			from:   int(data[off+1]),
			to:     int(data[off+2]),
			amount: int64(binary.LittleEndian.Uint32(data[off+3 : off+7])),
			crash:  int(data[off+7]),
		}
		if op.kind > cwOpReplay {
			op.kind = cwOpMint
		}
		// Account indexes are bytes; normalize into the funded pool so an
		// out-of-range index cannot silently alias the payer (account 0).
		op.from %= len(cwAccounts)
		op.to %= len(cwAccounts)
		if op.amount <= 0 {
			op.amount = 1
		}
		if op.amount > 1000 {
			op.amount = 1000
		}
		if op.crash > 3 {
			op.crash = 0
		}
		ops = append(ops, op)
	}
	return ops, true
}
