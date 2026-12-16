package token

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This file adds fuzz/property coverage for the Restore and load paths that
// PR #562's sequence fuzz does not reach: crafted inconsistent state
// documents (negative balance, balance/sum mismatch, negative total supply,
// int64 sum overflow, unrepresentable legacy dust) must be rejected cleanly
// with the live ledger, its state file and its audit log byte-for-byte
// unchanged, while consistent states (including exact maxInt64 and legacy
// float documents) must load and remain live.
//
// The fuzz oracle is intentionally independent of the production helpers: it
// re-derives the documented invariants (non-negative balances, an int64 sum
// that fits and equals total supply) and converts legacy floats with its own
// six-decimal quantization, instead of calling resolveStateUnits or
// validateLedgerState. Ledger.go and the pre-existing test files are not
// modified; every assertion here is about observable behaviour.

const (
	ovcMHC    = "MHC"
	ovcMinter = "protocol"
)

// ovcBogusAuditPrev is a well-formed hash that is not the head of any chain the
// fixtures can produce, so a state that otherwise satisfies the balance
// invariants fails reconcileAuditLocked and must exercise Restore's rollback
// path rather than being rejected during normalization.
func ovcBogusAuditPrev() string {
	sum := sha256.Sum256([]byte("ovc-bogus-audit-checkpoint"))
	return hex.EncodeToString(sum[:])
}

func ovcMintTx(units int64, to string) Tx {
	return Tx{
		Type:        TxMint,
		To:          to,
		Amount:      unitsToAmountForUnits(units, Asset{Symbol: ovcMHC, Decimals: 6}),
		AmountUnits: units,
		Timestamp:   time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
}

func ovcUnitState(balances map[string]int64, total int64, txns []Tx, auditPrev string) persistentState {
	return persistentState{
		SchemaVersion:    currentSchemaVersion,
		Asset:            Asset{Symbol: ovcMHC, Decimals: 6},
		Minter:           ovcMinter,
		BalancesUnits:    balances,
		TotalSupplyUnits: total,
		Txns:             txns,
		AuditPrev:        auditPrev,
	}
}

func ovcLegacyState(balances map[string]float64, total float64, txns []Tx, auditPrev string) persistentState {
	return persistentState{
		SchemaVersion: 1,
		Asset:         Asset{Symbol: ovcMHC, Decimals: 6},
		Minter:        ovcMinter,
		Balances:      balances,
		TotalSupply:   total,
		Txns:          txns,
		AuditPrev:     auditPrev,
	}
}

// ovcLegacyUnits converts a legacy float amount to base units with an
// independent six-decimal implementation. It reports false for negative,
// non-finite, or zero-after-quantization values (the dust case the ledger
// refuses instead of dropping the account).
func ovcLegacyUnits(v float64) (int64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v < 0 {
		return 0, false
	}
	if v == 0 {
		return 0, true
	}
	formatted := strconv.FormatFloat(v, 'f', 6, 64)
	whole, frac, ok := strings.Cut(formatted, ".")
	if !ok {
		whole, frac = formatted, ""
	}
	units, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil || units <= 0 {
		return 0, false
	}
	return units, true
}

// ovcUnitsVerdict is the oracle for the integer-unit invariant: every balance
// non-negative, the big.Int sum representable in int64, and equal to total.
func ovcUnitsVerdict(balances map[string]int64, total int64) bool {
	sum := new(big.Int)
	for _, amount := range balances {
		if amount < 0 {
			return false
		}
		sum.Add(sum, big.NewInt(amount))
	}
	if !sum.IsInt64() {
		return false
	}
	return sum.Int64() == total
}

type ovcRestoreCase struct {
	state      persistentState
	wantReject bool
	reason     string
}

// ovcMakeRestoreCase builds one crafted state and the verdict the documented
// invariants imply. Modes 1-8 are integer-unit states; mode 9 has valid
// balances but a bogus audit checkpoint so normalization passes and the
// restore must fail (and roll back) in reconcileAuditLocked. When legacy is
// set the same mode numbering builds schema-1 float states.
func ovcMakeRestoreCase(mode int, a, b, total int64, legacy bool) ovcRestoreCase {
	if legacy {
		return ovcMakeLegacyRestoreCase(mode, a, b)
	}
	balances := map[string]int64{}
	switch mode {
	case 1: // consistent units
		if a < 0 || b < 0 {
			a, b = 1_000_000, 2_000_000
		}
		sum, ok := checkedAddInt64(a, b)
		if !ok {
			balances["a"], balances["b"] = maxInt64, 1
			return ovcRestoreCase{state: ovcUnitState(balances, maxInt64, nil, ""), wantReject: true, reason: "balance sum overflow"}
		}
		balances["a"], balances["b"] = a, b
		return ovcRestoreCase{state: ovcUnitState(balances, sum, nil, "")}
	case 2: // balance/sum mismatch
		x, y := a, b
		if x < 0 {
			x = -x
		}
		if y < 0 {
			y = -y
		}
		x %= 1_000_000
		y %= 1_000_000
		balances["a"], balances["b"] = x, y
		want := total
		if want == x+y {
			want = x + y + 1
		}
		return ovcRestoreCase{state: ovcUnitState(balances, want, nil, ""), wantReject: true, reason: "balance sum mismatch"}
	case 3: // negative balance
		balances["a"], balances["b"] = -1, 5
		return ovcRestoreCase{state: ovcUnitState(balances, 4, nil, ""), wantReject: true, reason: "negative balance"}
	case 4: // balance sum overflows int64
		balances["a"], balances["b"] = maxInt64, 1
		return ovcRestoreCase{state: ovcUnitState(balances, maxInt64, nil, ""), wantReject: true, reason: "balance sum overflow"}
	case 5: // negative total supply with non-negative balances
		balances["a"], balances["b"] = 100, 50
		return ovcRestoreCase{state: ovcUnitState(balances, -5, nil, ""), wantReject: true, reason: "negative total supply"}
	case 6: // empty state
		return ovcRestoreCase{state: ovcUnitState(map[string]int64{}, 0, nil, "")}
	case 7: // exact maxInt64 single account (consistent boundary)
		balances["a"] = maxInt64
		return ovcRestoreCase{state: ovcUnitState(balances, maxInt64, nil, "")}
	case 8: // zero balances
		balances["a"], balances["b"] = 0, 0
		return ovcRestoreCase{state: ovcUnitState(balances, 0, nil, "")}
	case 9: // consistent balances, bogus audit checkpoint -> rollback path
		balances["a"] = 1_000_000
		txns := []Tx{ovcMintTx(1_000_000, "a")}
		return ovcRestoreCase{state: ovcUnitState(balances, 1_000_000, txns, ovcBogusAuditPrev()), wantReject: true, reason: "audit checkpoint"}
	}
	return ovcRestoreCase{state: ovcUnitState(map[string]int64{"a": 1}, 1, nil, "")}
}

func ovcMakeLegacyRestoreCase(mode int, a, b int64) ovcRestoreCase {
	units := func(v int64) int64 {
		if v < 0 {
			v = -v
		}
		return v % 1_000_000_000
	}
	ua, ub := units(a), units(b)
	switch mode {
	case 1: // consistent legacy floats
		balances := map[string]float64{"a": float64(ua) / 1e6, "b": float64(ub) / 1e6}
		return ovcRestoreCase{state: ovcLegacyState(balances, float64(ua+ub)/1e6, nil, "")}
	case 2: // legacy balance/sum mismatch
		balances := map[string]float64{"a": float64(ua) / 1e6, "b": float64(ub) / 1e6}
		return ovcRestoreCase{state: ovcLegacyState(balances, float64(ua+ub+1_000_000)/1e6, nil, ""), wantReject: true, reason: "balance sum mismatch"}
	case 3: // unrepresentable legacy dust (below one base unit, rounds to zero)
		balances := map[string]float64{"a": 1, "dust": 0.0000001}
		return ovcRestoreCase{state: ovcLegacyState(balances, 1.0000001, nil, ""), wantReject: true, reason: "unrepresentable legacy dust"}
	case 4: // negative legacy balance
		balances := map[string]float64{"a": -1.5}
		return ovcRestoreCase{state: ovcLegacyState(balances, -1.5, nil, ""), wantReject: true, reason: "negative balance"}
	case 5: // empty legacy state
		return ovcRestoreCase{state: ovcLegacyState(map[string]float64{}, 0, nil, "")}
	case 6: // large but representable legacy floats (just under 1e9 units each)
		balances := map[string]float64{"a": float64(999_999_999) / 1e6, "b": float64(999_999_999) / 1e6}
		return ovcRestoreCase{state: ovcLegacyState(balances, float64(1_999_999_998)/1e6, nil, "")}
	case 7: // consistent balances with history, bogus audit checkpoint -> rollback
		balances := map[string]float64{"a": 2.5}
		txns := []Tx{ovcMintTx(2_500_000, "a")}
		return ovcRestoreCase{state: ovcLegacyState(balances, 2.5, txns, ovcBogusAuditPrev()), wantReject: true, reason: "audit checkpoint"}
	case 8: // zero balances
		balances := map[string]float64{"a": 0, "b": 0}
		return ovcRestoreCase{state: ovcLegacyState(balances, 0, nil, "")}
	case 9: // legacy mismatch by half a unit
		balances := map[string]float64{"a": float64(ua) / 1e6, "b": float64(ub) / 1e6}
		return ovcRestoreCase{state: ovcLegacyState(balances, float64(ua+ub+500_000)/1e6, nil, ""), wantReject: true, reason: "balance sum mismatch"}
	}
	return ovcRestoreCase{state: ovcLegacyState(map[string]float64{"a": 1}, 1, nil, "")}
}

// ovcExpectedUnits independently derives the unit balances and total a valid
// fixture must load as. Integer fixtures use their units map directly; legacy
// fixtures are quantized with ovcLegacyUnits.
func ovcExpectedUnits(t *testing.T, state persistentState) (map[string]int64, int64) {
	t.Helper()
	if state.BalancesUnits != nil {
		return cloneInt64Map(state.BalancesUnits), state.TotalSupplyUnits
	}
	balances := make(map[string]int64, len(state.Balances))
	for account, amount := range state.Balances {
		units, ok := ovcLegacyUnits(amount)
		if !ok {
			t.Fatalf("fixture balance %q=%v is not representable, but the case was built as valid", account, amount)
		}
		balances[account] = units
	}
	total, ok := ovcLegacyUnits(state.TotalSupply)
	if !ok {
		t.Fatalf("fixture total supply %v is not representable, but the case was built as valid", state.TotalSupply)
	}
	return balances, total
}

// ovcExpectedAuditHead returns the hash head of the audit chain rebuilt from
// the fixture transactions, or "" when there are none.
func ovcExpectedAuditHead(t *testing.T, state persistentState) string {
	t.Helper()
	rebuilt, err := rebuildAuditRecords(state.Txns)
	if err != nil {
		t.Fatalf("rebuild audit for fixture: %v", err)
	}
	if len(rebuilt) == 0 {
		return ""
	}
	return rebuilt[len(rebuilt)-1].Hash
}

func ovcReadFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

// ovcRestoreView is the observable state plus the exact on-disk bytes needed
// to prove a rejected restore left nothing touched.
type ovcRestoreView struct {
	balances    map[string]int64
	totalSupply int64
	txCount     int
	auditPrev   string
	idempotency map[string]Tx
	nonces      map[string]uint64
	asset       Asset
	stateBytes  []byte
	auditBytes  []byte
}

func ovcCaptureView(t *testing.T, l *Ledger) ovcRestoreView {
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
	auditPrev, ok := snap["audit_prev"].(string)
	if !ok {
		t.Fatalf("snapshot audit_prev has type %T, want string", snap["audit_prev"])
	}
	return ovcRestoreView{
		balances:    cloneInt64Map(balances),
		totalSupply: supply,
		txCount:     txCount,
		auditPrev:   auditPrev,
		idempotency: cloneTxMap(l.idempotency),
		nonces:      cloneUint64Map(l.nonces),
		asset:       l.asset,
		stateBytes:  ovcReadFile(t, l.statePath),
		auditBytes:  ovcReadFile(t, l.auditPath),
	}
}

// ovcAssertSameView asserts a rejected restore changed nothing observable:
// balances, supply, tx count, audit head, idempotency index, nonce high-water
// marks, asset policy, and the raw state/audit bytes on disk.
func ovcAssertSameView(t *testing.T, before, after ovcRestoreView, context string) {
	t.Helper()
	if after.totalSupply != before.totalSupply {
		t.Errorf("%s: total supply changed %d -> %d", context, before.totalSupply, after.totalSupply)
	}
	if after.txCount != before.txCount {
		t.Errorf("%s: tx_count changed %d -> %d", context, before.txCount, after.txCount)
	}
	if after.auditPrev != before.auditPrev {
		t.Errorf("%s: audit head changed %s -> %s", context, before.auditPrev, after.auditPrev)
	}
	if !reflect.DeepEqual(before.balances, after.balances) {
		t.Errorf("%s: balances changed:\n before=%v\n after =%v", context, before.balances, after.balances)
	}
	if !reflect.DeepEqual(before.idempotency, after.idempotency) {
		t.Errorf("%s: idempotency index changed (entries %d -> %d)", context, len(before.idempotency), len(after.idempotency))
	}
	if !reflect.DeepEqual(before.nonces, after.nonces) {
		t.Errorf("%s: nonce high-water marks changed: before=%v after=%v", context, before.nonces, after.nonces)
	}
	if after.asset != before.asset {
		t.Errorf("%s: asset policy changed: %+v -> %+v", context, before.asset, after.asset)
	}
	if !bytes.Equal(before.stateBytes, after.stateBytes) {
		t.Errorf("%s: state file was modified by a rejected restore", context)
	}
	if !bytes.Equal(before.auditBytes, after.auditBytes) {
		t.Errorf("%s: audit log was modified by a rejected restore", context)
	}
}

// ovcAssertAuditMatchesTxns verifies the durable audit log is exactly the
// hash chain of the ledger's committed transactions and that the checkpoint
// head matches.
func ovcAssertAuditMatchesTxns(t *testing.T, l *Ledger) {
	t.Helper()
	read, err := readAuditRecords(l.auditPath)
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	rebuilt, err := rebuildAuditRecords(l.txns)
	if err != nil {
		t.Fatalf("rebuild audit from txns: %v", err)
	}
	if !auditRecordsEqual(read.records, rebuilt) {
		t.Fatalf("audit log does not match transaction history: log has %d records, rebuilt chain has %d", len(read.records), len(rebuilt))
	}
	head := ""
	if len(rebuilt) > 0 {
		head = rebuilt[len(rebuilt)-1].Hash
	}
	if got := l.Snapshot()["audit_prev"].(string); got != head {
		t.Fatalf("audit checkpoint = %q, want %q", got, head)
	}
}

// ovcAssertRestoreRejected asserts Restore failed, the live ledger and both
// files are untouched, and a retry of the pre-restore keyed transaction still
// returns the original tx without moving value (the durable idempotency index
// survived).
func ovcAssertRestoreRejected(t *testing.T, l *Ledger, before ovcRestoreView, backupPath, reason string) {
	t.Helper()
	err := l.Restore(backupPath)
	if err == nil {
		t.Fatalf("Restore of an inconsistent state (%s) succeeded, want rejection", reason)
	}
	if reason == "audit checkpoint" && !strings.Contains(err.Error(), "audit checkpoint") {
		t.Errorf("Restore error = %v, want it to report the audit checkpoint mismatch", err)
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after rejected Restore ("+reason+")")

	retry, err := l.TransferWithControls("seed", "alice", 999, TransferOptions{IdempotencyKey: "keep-key", Nonce: 2})
	if err != nil {
		t.Fatalf("retry of pre-restore keyed tx after rejected Restore (%s) failed: %v", reason, err)
	}
	if retry.AmountUnits != 12_500_000 || retry.From != "seed" || retry.To != "alice" {
		t.Fatalf("retry after rejected Restore (%s) returned %+v, want the original 12.5 seed->alice tx", reason, retry)
	}
	ovcAssertSameView(t, before, ovcCaptureView(t, l), "after retry following rejected Restore ("+reason+")")
}

func ovcNewRestoreFixture(t *testing.T) (*Ledger, ovcRestoreView, string) {
	t.Helper()
	dir := t.TempDir()
	l, err := NewPersistentLedger(ovcMHC, ovcMinter, filepath.Join(dir, "state.json"), filepath.Join(dir, "audit.jsonl"))
	if err != nil {
		t.Fatalf("open persistent ledger: %v", err)
	}
	if _, err := l.Mint(ovcMinter, "seed", 1000, "seed"); err != nil {
		t.Fatalf("seed mint: %v", err)
	}
	if _, err := l.TransferWithControls("seed", "alice", 12.5, TransferOptions{IdempotencyKey: "keep-key", Nonce: 1}); err != nil {
		t.Fatalf("seeded keyed transfer: %v", err)
	}
	return l, ovcCaptureView(t, l), filepath.Join(dir, "backup.json")
}

func ovcWriteBackup(t *testing.T, path string, state persistentState) {
	t.Helper()
	raw, err := json.Marshal(state)
	if err != nil {
		t.Fatalf("marshal fixture state: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write fixture backup: %v", err)
	}
}

// FuzzRestoreCraftedStates drives Restore and the load path over crafted
// consistent/inconsistent state documents. For every case it asserts:
//   - rejected: Restore errors, the live balances/supply/tx count/audit
//     head/idempotency/nonces and both raw files are byte-exact unchanged, and
//     a retry of the pre-restore keyed tx still returns the original without
//     moving value; the same document rejected by NewPersistentLedger leaves
//     the state file unwritten;
//   - accepted: Restore loads exactly the normalized balances/supply/tx list,
//     the audit log matches the transaction chain, the ledger is live (a
//     following 1-unit mint or transfer moves supply/balances correctly), and
//     reloading from disk reproduces the same state.
func FuzzRestoreCraftedStates(f *testing.F) {
	f.Add(int64(1), int64(1_000_000), int64(2_000_000), int64(3_000_000), false)
	f.Add(int64(2), int64(100), int64(50), int64(999), false)
	f.Add(int64(3), int64(0), int64(0), int64(0), false)
	f.Add(int64(4), int64(0), int64(0), int64(0), false)
	f.Add(int64(5), int64(0), int64(0), int64(0), false)
	f.Add(int64(6), int64(0), int64(0), int64(0), false)
	f.Add(int64(7), int64(0), int64(0), int64(0), false)
	f.Add(int64(8), int64(0), int64(0), int64(0), false)
	f.Add(int64(9), int64(0), int64(0), int64(0), false)
	f.Add(int64(1), int64(7_500_000), int64(2_250_000), int64(9_750_000), true)
	f.Add(int64(2), int64(1_000_000), int64(2_000_000), int64(4_000_000), true)
	f.Add(int64(3), int64(0), int64(0), int64(0), true)
	f.Add(int64(4), int64(0), int64(0), int64(0), true)
	f.Add(int64(9), int64(0), int64(0), int64(0), true)

	f.Fuzz(func(t *testing.T, mode64, a, b, total int64, legacy bool) {
		mode := int(mode64%9) + 1
		if mode == 0 {
			mode = 1
		}
		tc := ovcMakeRestoreCase(mode, a, b, total, legacy)
		dir := t.TempDir()
		backupPath := filepath.Join(dir, "backup.json")
		ovcWriteBackup(t, backupPath, tc.state)

		// Restore path: live ledger with history plus a durable idempotency
		// entry, so a bad restore must not clobber either.
		l, before, _ := ovcNewRestoreFixture(t)
		if tc.wantReject {
			ovcAssertRestoreRejected(t, l, before, backupPath, tc.reason)
			return
		}

		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("mode %d (%s): Restore rejected a valid state: %v", mode, tc.reason, err)
		}
		after := ovcCaptureView(t, l)
		wantBalances, wantSupply := ovcExpectedUnits(t, tc.state)
		if !reflect.DeepEqual(after.balances, wantBalances) {
			t.Errorf("mode %d (%s): restored balances = %v, want %v", mode, tc.reason, after.balances, wantBalances)
		}
		if after.totalSupply != wantSupply {
			t.Errorf("mode %d (%s): restored total supply = %d, want %d", mode, tc.reason, after.totalSupply, wantSupply)
		}
		if after.txCount != len(tc.state.Txns) {
			t.Errorf("mode %d (%s): restored tx_count = %d, want %d", mode, tc.reason, after.txCount, len(tc.state.Txns))
		}
		if wantHead := ovcExpectedAuditHead(t, tc.state); after.auditPrev != wantHead {
			t.Errorf("mode %d (%s): restored audit head = %q, want %q", mode, tc.reason, after.auditPrev, wantHead)
		}
		checkLedgerInvariants(t, l, fmt.Sprintf("after accepted Restore mode %d (%s)", mode, tc.reason))
		ovcAssertAuditMatchesTxns(t, l)

		// The restored ledger must be live: one 1-unit operation that cannot
		// overflow (mint unless the state is already at maxInt64, then a
		// 1-unit transfer out) and must move exactly the expected deltas.
		if wantSupply == maxInt64 {
			if _, err := l.Transfer("a", "ovc-new", 0.000001, "post-restore boundary"); err != nil {
				t.Fatalf("mode %d: post-restore boundary transfer failed: %v", mode, err)
			}
			afterOp := ovcCaptureView(t, l)
			if afterOp.totalSupply != maxInt64 {
				t.Errorf("mode %d: supply changed on a transfer: %d, want %d", mode, afterOp.totalSupply, maxInt64)
			}
			if got := afterOp.balances["a"]; got != maxInt64-1 {
				t.Errorf("mode %d: balance(a) after 1-unit transfer = %d, want %d", mode, got, maxInt64-1)
			}
			if got := afterOp.balances["ovc-new"]; got != 1 {
				t.Errorf("mode %d: balance(ovc-new) after 1-unit transfer = %d, want 1", mode, got)
			}
			if afterOp.txCount != after.txCount+1 {
				t.Errorf("mode %d: post-restore transfer tx_count = %d, want %d", mode, afterOp.txCount, after.txCount+1)
			}
		} else {
			beforeSupply := after.totalSupply
			beforeBalances := cloneInt64Map(after.balances)
			if _, err := l.Mint(ovcMinter, "ovc-new", 0.000001, "post-restore"); err != nil {
				t.Fatalf("mode %d: post-restore mint failed: %v", mode, err)
			}
			post := ovcCaptureView(t, l)
			if post.totalSupply != beforeSupply+1 {
				t.Errorf("mode %d: post-restore mint supply = %d, want %d", mode, post.totalSupply, beforeSupply+1)
			}
			if post.txCount != after.txCount+1 {
				t.Errorf("mode %d: post-restore mint tx_count = %d, want %d", mode, post.txCount, after.txCount+1)
			}
			for account, units := range beforeBalances {
				if post.balances[account] != units {
					t.Errorf("mode %d: post-restore mint changed balance(%q) from %d to %d", mode, account, units, post.balances[account])
				}
			}
			if post.balances["ovc-new"] != 1 {
				t.Errorf("mode %d: balance(ovc-new) after mint = %d, want 1", mode, post.balances["ovc-new"])
			}
		}
		checkLedgerInvariants(t, l, fmt.Sprintf("after post-restore operation mode %d (%s)", mode, tc.reason))
		ovcAssertAuditMatchesTxns(t, l)

		// Load path: the same document, fresh files, same verdict; a valid
		// document must load, stay stable across a second load, and keep the
		// audit chain equal to its transaction list.
		loadDir := t.TempDir()
		loadStatePath := filepath.Join(loadDir, "state.json")
		raw, err := json.Marshal(tc.state)
		if err != nil {
			t.Fatalf("marshal fixture for load: %v", err)
		}
		if err := os.WriteFile(loadStatePath, raw, 0o600); err != nil {
			t.Fatalf("write fixture state: %v", err)
		}
		loaded, err := NewPersistentLedger(ovcMHC, ovcMinter, loadStatePath, filepath.Join(loadDir, "audit.jsonl"))
		if tc.wantReject {
			if err == nil {
				t.Fatalf("mode %d (%s): load accepted an invalid state", mode, tc.reason)
			}
			if loaded != nil {
				t.Errorf("load returned a non-nil ledger alongside error %v", err)
			}
			if got := ovcReadFile(t, loadStatePath); !bytes.Equal(got, raw) {
				t.Errorf("load rewrote the rejected state file")
			}
			return
		}
		if err != nil {
			t.Fatalf("mode %d (%s): load rejected a valid state: %v", mode, tc.reason, err)
		}
		loadedSnap := loaded.Snapshot()
		loadedBalances, ok := loadedSnap["balances_units"].(map[string]int64)
		if !ok {
			t.Fatalf("loaded snapshot balances_units has type %T", loadedSnap["balances_units"])
		}
		if !reflect.DeepEqual(loadedBalances, wantBalances) {
			t.Errorf("mode %d (%s): loaded balances = %v, want %v", mode, tc.reason, loadedBalances, wantBalances)
		}
		if got := loadedSnap["total_supply_units"].(int64); got != wantSupply {
			t.Errorf("mode %d (%s): loaded total supply = %d, want %d", mode, tc.reason, got, wantSupply)
		}
		if got := loadedSnap["tx_count"].(int); got != len(tc.state.Txns) {
			t.Errorf("mode %d (%s): loaded tx_count = %d, want %d", mode, tc.reason, got, len(tc.state.Txns))
		}
		ovcAssertAuditMatchesTxns(t, loaded)
		checkLedgerInvariants(t, loaded, fmt.Sprintf("after load mode %d (%s)", mode, tc.reason))

		reload, err := NewPersistentLedger(ovcMHC, ovcMinter, loadStatePath, filepath.Join(loadDir, "audit.jsonl"))
		if err != nil {
			t.Fatalf("mode %d (%s): reload of a valid state failed: %v", mode, tc.reason, err)
		}
		reloadSnap := reload.Snapshot()
		if !reflect.DeepEqual(reloadSnap["balances_units"], loadedBalances) {
			t.Errorf("mode %d (%s): reload balances = %v, want %v", mode, tc.reason, reloadSnap["balances_units"], wantBalances)
		}
		if got := reloadSnap["total_supply_units"].(int64); got != wantSupply {
			t.Errorf("mode %d (%s): reload total supply = %d, want %d", mode, tc.reason, got, wantSupply)
		}
		if got := reloadSnap["tx_count"].(int); got != len(tc.state.Txns) {
			t.Errorf("mode %d (%s): reload tx_count = %d, want %d", mode, tc.reason, got, len(tc.state.Txns))
		}
		ovcAssertAuditMatchesTxns(t, reload)
	})
}

// TestRestoreRejectsCraftedInconsistentStatesKeepsLiveState is the
// deterministic table behind the fuzz: every named inconsistency class is
// rejected with the live ledger, its state file and its audit log unchanged,
// and the durable idempotency index still serves the original transaction.
func TestRestoreRejectsCraftedInconsistentStatesKeepsLiveState(t *testing.T) {
	cases := []struct {
		name   string
		state  persistentState
		reason string
	}{
		{
			name:  "negative balance",
			state: ovcUnitState(map[string]int64{"seed": -1, "alice": 5}, 4, nil, ""),
		},
		{
			name:  "balance sum mismatch",
			state: ovcUnitState(map[string]int64{"seed": 100, "alice": 50}, 200, nil, ""),
		},
		{
			name:  "negative total supply",
			state: ovcUnitState(map[string]int64{"seed": 100, "alice": 50}, -5, nil, ""),
		},
		{
			name:  "balance sum overflow",
			state: ovcUnitState(map[string]int64{"seed": maxInt64, "alice": 1}, maxInt64, nil, ""),
		},
		{
			name:  "unrepresentable legacy dust",
			state: ovcLegacyState(map[string]float64{"dust": 0.0000001}, 0.0000001, nil, ""),
		},
		{
			name: "bogus audit checkpoint rollback",
			state: func() persistentState {
				return ovcUnitState(map[string]int64{"seed": 1_000_000}, 1_000_000, []Tx{ovcMintTx(1_000_000, "seed")}, ovcBogusAuditPrev())
			}(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l, before, backupPath := ovcNewRestoreFixture(t)
			ovcWriteBackup(t, backupPath, tc.state)
			ovcAssertRestoreRejected(t, l, before, backupPath, tc.reason)
		})
	}
}

// TestRestoreAcceptsConsistentMaxInt64AndLegacyFloatStates covers the positive
// boundary through Restore: an exact maxInt64 state with a real audit chain
// loads, stays at the ceiling, rejects the next mint with errLedgerOverflow
// without mutation, and a consistent legacy float state with history loads
// and can be reloaded again.
func TestRestoreAcceptsConsistentMaxInt64AndLegacyFloatStates(t *testing.T) {
	t.Run("max-int64 with audit chain", func(t *testing.T) {
		txns := []Tx{ovcMintTx(maxInt64, "a")}
		head := ovcExpectedAuditHead(t, ovcUnitState(map[string]int64{"a": maxInt64}, maxInt64, txns, ""))
		state := ovcUnitState(map[string]int64{"a": maxInt64}, maxInt64, txns, head)
		if !ovcUnitsVerdict(state.BalancesUnits, state.TotalSupplyUnits) {
			t.Fatalf("maxInt64 fixture violates its own invariants")
		}

		l, _, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, state)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a consistent maxInt64 state failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != maxInt64 {
			t.Fatalf("balance(a) after maxInt64 restore = %d, want %d", got, maxInt64)
		}
		if got := l.Snapshot()["total_supply_units"].(int64); got != maxInt64 {
			t.Fatalf("total supply after maxInt64 restore = %d, want %d", got, maxInt64)
		}
		if got := l.Snapshot()["tx_count"].(int); got != 1 {
			t.Fatalf("tx_count after maxInt64 restore = %d, want 1", got)
		}
		checkLedgerInvariants(t, l, "after maxInt64 restore")
		ovcAssertAuditMatchesTxns(t, l)

		// One unit moves out of the ceiling without exceeding it.
		tx, err := l.Transfer("a", "ovc-new", 0.000001, "one unit below ceiling")
		if err != nil {
			t.Fatalf("transfer below maxInt64 ceiling failed: %v", err)
		}
		if tx.AmountUnits != 1 {
			t.Fatalf("transfer amount units = %d, want 1", tx.AmountUnits)
		}
		if got := l.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("balance(a) after transfer = %d, want %d", got, maxInt64-1)
		}
		if got := l.BalanceUnits("ovc-new"); got != 1 {
			t.Errorf("balance(ovc-new) after transfer = %d, want 1", got)
		}
		if got := l.Snapshot()["total_supply_units"].(int64); got != maxInt64 {
			t.Errorf("total supply after transfer = %d, want %d (flat)", got, maxInt64)
		}
		checkLedgerInvariants(t, l, "after below-ceiling transfer")

		// One more unit of supply would overflow int64 and must be rejected
		// without mutating balances, supply or tx count.
		before := ovcCaptureView(t, l)
		if _, err := l.Mint(ovcMinter, "ovc-new", 0.000001, "past ceiling"); !errors.Is(err, errLedgerOverflow) {
			t.Fatalf("mint past maxInt64 error = %v, want errLedgerOverflow", err)
		}
		ovcAssertSameView(t, before, ovcCaptureView(t, l), "after rejected mint past maxInt64")

		// The restored state must survive a reload unchanged.
		reloaded, err := NewPersistentLedger(ovcMHC, ovcMinter, l.statePath, l.auditPath)
		if err != nil {
			t.Fatalf("reload after maxInt64 restore: %v", err)
		}
		if got := reloaded.BalanceUnits("a"); got != maxInt64-1 {
			t.Errorf("reloaded balance(a) = %d, want %d", got, maxInt64-1)
		}
		if got := reloaded.Snapshot()["total_supply_units"].(int64); got != maxInt64 {
			t.Errorf("reloaded total supply = %d, want %d", got, maxInt64)
		}
		if got := reloaded.Snapshot()["tx_count"].(int); got != 2 {
			t.Errorf("reloaded tx_count = %d, want 2", got)
		}
		ovcAssertAuditMatchesTxns(t, reloaded)
	})

	t.Run("legacy float with audit chain", func(t *testing.T) {
		// History: mint 9.75 to a, then move 2.25 from a to b, leaving
		// a=7.5, b=2.25 and total 9.75 in legacy float form.
		txns := []Tx{
			{Type: TxMint, To: "a", Amount: 9.75, AmountUnits: 9_750_000, Timestamp: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
			{Type: TxTransfer, From: "a", To: "b", Amount: 2.25, AmountUnits: 2_250_000, Timestamp: time.Date(2026, 1, 1, 0, 0, 1, 0, time.UTC)},
		}
		state := ovcLegacyState(map[string]float64{"a": 7.5, "b": 2.25}, 9.75, txns, "")
		head := ovcExpectedAuditHead(t, state)
		state.AuditPrev = head

		l, before, backupPath := ovcNewRestoreFixture(t)
		ovcWriteBackup(t, backupPath, state)
		if err := l.Restore(backupPath); err != nil {
			t.Fatalf("Restore of a consistent legacy float state failed: %v", err)
		}
		if got := l.BalanceUnits("a"); got != 7_500_000 {
			t.Errorf("balance(a) after legacy restore = %d, want 7500000", got)
		}
		if got := l.BalanceUnits("b"); got != 2_250_000 {
			t.Errorf("balance(b) after legacy restore = %d, want 2250000", got)
		}
		if got := l.Snapshot()["total_supply_units"].(int64); got != 9_750_000 {
			t.Errorf("total supply after legacy restore = %d, want 9750000", got)
		}
		if got := l.Snapshot()["tx_count"].(int); got != 2 {
			t.Errorf("tx_count after legacy restore = %d, want 2", got)
		}
		checkLedgerInvariants(t, l, "after legacy restore")
		ovcAssertAuditMatchesTxns(t, l)

		// A normal transfer after the legacy restore must not disturb the
		// reconstructed balances/supply.
		before = ovcCaptureView(t, l)
		if _, err := l.Transfer("b", "ovc-new", 0.5, "legacy transfer"); err != nil {
			t.Fatalf("transfer after legacy restore failed: %v", err)
		}
		after := ovcCaptureView(t, l)
		if after.totalSupply != before.totalSupply {
			t.Errorf("total supply changed after transfer: %d -> %d", before.totalSupply, after.totalSupply)
		}
		if after.balances["b"] != before.balances["b"]-500_000 || after.balances["ovc-new"] != 500_000 {
			t.Errorf("transfer moved the wrong units: b=%d new=%d", after.balances["b"], after.balances["ovc-new"])
		}
		ovcAssertAuditMatchesTxns(t, l)

		reloaded, err := NewPersistentLedger(ovcMHC, ovcMinter, l.statePath, l.auditPath)
		if err != nil {
			t.Fatalf("reload after legacy restore: %v", err)
		}
		if got := reloaded.BalanceUnits("a"); got != 7_500_000 {
			t.Errorf("reloaded balance(a) = %d, want 7500000", got)
		}
		if got := reloaded.BalanceUnits("b"); got != before.balances["b"]-500_000 {
			t.Errorf("reloaded balance(b) = %d, want %d", got, before.balances["b"]-500_000)
		}
		ovcAssertAuditMatchesTxns(t, reloaded)
	})
}
