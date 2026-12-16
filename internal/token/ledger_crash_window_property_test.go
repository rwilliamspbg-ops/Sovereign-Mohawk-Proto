package token

import (
	"fmt"
	"math/rand"
	"testing"
)

// cwRandomOp builds a deterministic random operation for the property test.
// Amounts are whole tokens and the account pool is funded by the harness, so
// every operation is expected to commit unless it is the one being crashed.
func cwRandomOp(rng *rand.Rand) cwOp {
	op := cwOp{amount: int64(1 + rng.Intn(50))}
	switch cwOpKind(rng.Intn(4)) {
	case cwOpMint:
		op.kind = cwOpMint
		op.to = rng.Intn(len(cwAccounts))
	case cwOpTransfer:
		op.kind = cwOpTransfer
		op.from = rng.Intn(len(cwAccounts))
		op.to = rng.Intn(len(cwAccounts))
		if op.from == op.to {
			op.to = (op.from + 1) % len(cwAccounts)
		}
	case cwOpBurn:
		op.kind = cwOpBurn
		op.from = rng.Intn(len(cwAccounts))
	case cwOpSettle:
		op.kind = cwOpSettle
		op.to = 1 + rng.Intn(len(cwAccounts)-1) // never the payer itself
	}
	// Crash mix: 20% no crash, 30% before the rename, 30% after the commit,
	// 20% death during the audit append.
	switch rng.Intn(10) {
	case 0:
		op.crash = 0
	case 1, 2, 3:
		op.crash = 1
	case 4, 5, 6:
		op.crash = 2
	case 7, 8, 9:
		op.crash = 3
	}
	return op
}

// TestCrashWindowPropertyRecoveryMatchesModel drives seeded scenarios of mixed
// mints/transfers/burns/settlements with crash injection at every point of
// the commit sequence (before the rename, after the commit, and during the
// audit append) and junk left on disk. After every crash the harness reloads
// and compares the ledger against an independent model of committed effects:
// balances, supply, tx count, audit checkpoint, the keyed index and nonce
// high-water marks, plus conservation and the on-disk audit == tx chain. Every
// committed key is replayed with a different amount and a higher nonce to
// prove idempotency is not violated and no settlement is lost or doubled.
//
// This is a property test over in-process simulated crashes, not a simulation
// of real power loss: the durable-state combinations are injected, and the
// recovery logic is what is being checked.
func TestCrashWindowPropertyRecoveryMatchesModel(t *testing.T) {
	const iterations = 30
	rng := rand.New(rand.NewSource(0x5EEDC0DE))
	for iter := 0; iter < iterations; iter++ {
		t.Run(fmt.Sprintf("iter-%03d", iter), func(t *testing.T) {
			h := cwNewHarness(t)
			ops := 4 + rng.Intn(4)
			for i := 0; i < ops; i++ {
				op := cwRandomOp(rng)
				h.run(op)
				// Periodic clean reload: live must equal a fresh reload even
				// without a crash.
				if op.crash == 0 && i%5 == 4 {
					h.reloadAssert()
				}
			}
			// Always finish with a crash and recovery so the last state is
			// exercised through a reload, then retry anything left uncommitted
			// and re-check.
			h.run(cwOp{kind: cwOpSettle, to: 2, amount: 3, crash: 1})
			if h.pending != nil {
				h.retryPending()
			}
			h.recover()
			// A final reload with junk still on disk (temps and torn audit
			// fragments from the crashes) must match the model.
			h.reloadAssert()
		})
	}
}

// TestCrashWindowDeterministicMatrix exercises every operation kind at every
// crash point with a fixed scenario, so each combination is named and
// independently diagnosable rather than relying on random generation.
func TestCrashWindowDeterministicMatrix(t *testing.T) {
	kinds := []struct {
		name string
		op   cwOp
	}{
		{"mint", cwOp{kind: cwOpMint, to: 5, amount: 3}},
		{"transfer", cwOp{kind: cwOpTransfer, from: 1, to: 2, amount: 4}},
		{"burn", cwOp{kind: cwOpBurn, from: 3, amount: 2}},
		{"settle", cwOp{kind: cwOpSettle, to: 4, amount: 6}},
	}
	crashPoints := []struct {
		name  string
		crash int
	}{
		{"none", 0},
		{"before_rename", 1},
		{"after_commit", 2},
		{"during_audit_write", 3},
	}
	for _, cp := range crashPoints {
		for _, k := range kinds {
			t.Run(cp.name+"_"+k.name, func(t *testing.T) {
				h := cwNewHarness(t)
				// Baseline so the crash junk has a complete stale temp and
				// the scenario starts from a committed ledger.
				if _, ok := h.run(cwOp{kind: cwOpSettle, to: 1, amount: 5}); !ok {
					t.Fatal("baseline settlement did not commit")
				}
				beforeCount := h.l.Snapshot()["tx_count"].(int)

				op := k.op
				op.crash = cp.crash
				call, ok := h.run(op)
				if cp.crash == 0 {
					if !ok {
						t.Fatalf("%s: operation did not commit", cp.name)
					}
					if after := h.l.Snapshot()["tx_count"].(int); after != beforeCount+1 {
						t.Fatalf("%s: tx_count = %d, want %d", cp.name, after, beforeCount+1)
					}
					h.reloadAssert()
					return
				}
				if cp.crash == 1 || cp.crash == 3 {
					if ok {
						t.Fatalf("%s: operation reported committed after a crash", cp.name)
					}
					if h.pending == nil {
						t.Fatalf("%s: no pending call to retry", cp.name)
					}
					// Recovery dropped the uncommitted tail/partial write; the
					// retry must commit exactly once with the same key/nonce.
					h.retryPending()
					h.reloadAssert()
					if _, ok := h.m.keys[call.key]; !ok {
						t.Fatalf("%s: retried key %q missing from the model/index", cp.name, call.key)
					}
					return
				}
				// after_commit: the commit is durable; a reload must keep it
				// and a replay must not double-settle.
				if !ok {
					t.Fatalf("%s: operation did not commit before the simulated death", cp.name)
				}
				h.recover()
				if _, ok := h.m.keys[call.key]; !ok {
					t.Fatalf("%s: committed key %q missing after reload", cp.name, call.key)
				}
				h.replayKey(call.key, 999, 999_999)
				if after := h.l.Snapshot()["tx_count"].(int); after != beforeCount+1 {
					t.Fatalf("%s: replay appended a transaction (tx_count %d, want %d)", cp.name, after, beforeCount+1)
				}
			})
		}
	}
}
