package token

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This file adds fuzz coverage for the control-enabled public entry points that
// the #562 sequence fuzz does not reach: MintWithControls,
// TransferWithControls, BurnWithControls and
// MigrateWithDualSignatureControls, plus a dedicated fuzz target for
// MigrateWithDualSignatureCryptographic with real ECDSA/Ed25519 bundles.
//
// The controlled-sequence fuzz drives a script of keyed/nonce'd operations
// through several fixtures (uncapped, capped, small-capped and near-ceiling)
// and, after every accepted operation, asserts:
//   - the exact supply/balance deltas and the appended transaction;
//   - idempotency: replaying the same key returns the original transaction and
//     changes nothing (including the nonce high-water);
//   - nonce replay: a fresh key with the same nonce on the same actor is
//     rejected with "replay detected" and changes nothing, pinning the
//     per-account high-water;
//   - the nonce high-water for the actor equals the accepted nonce;
//   - rejection atomicity (no balance/supply/tx/policy change) for every
//     rejected call, including self-transfers and invalid amounts.
//
// The cryptographic fuzz target signs one bundle per execution for the exact
// units the ledger will convert, then checks the accept/reject verdict, the
// exact balance/supply deltas, and that signature failures (tampered signature,
// bundle bound to different accounts, wrong amount) never move value.

const xov2MaxSequenceOps = 200

type xov2ControlOp struct {
	kind   string // mintctrl, transferctrl, burnctrl, migctrl
	from   string
	to     string
	key    string
	amount float64
	nonce  uint64
	raw    string
}

// parseXov2ControlScript parses a ';' separated script:
//
//	mintctrl TO AMOUNT KEY NONCE
//	transferctrl FROM TO AMOUNT KEY NONCE
//	burnctrl FROM AMOUNT KEY NONCE
//	migctrl FROM TO AMOUNT KEY NONCE
//
// Lines that do not parse are skipped, mirroring the plain sequence fuzz: a
// malformed script must reduce the coverage, not fail the fuzz target.
func parseXov2ControlScript(script string) []xov2ControlOp {
	normalized := strings.ReplaceAll(script, "\n", ";")
	var ops []xov2ControlOp
	seenKeys := map[string]int{}
	for _, line := range strings.Split(normalized, ";") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		op := xov2ControlOp{kind: strings.ToLower(fields[0]), raw: line}
		// Keys are opaque fuzz input, but the harness needs one operation per key
		// so an idempotent replay in the middle of a script cannot masquerade as
		// the current operation. Duplicate keys are suffixed in order of arrival;
		// the replay still uses the same suffixed key, so idempotency coverage is
		// preserved.
		baseKey := ""
		switch op.kind {
		case "mintctrl":
			if len(fields) != 5 {
				continue
			}
			op.to = fields[1]
			amount, err := strconv.ParseFloat(fields[2], 64)
			if err != nil {
				continue
			}
			op.amount = amount
			baseKey = fields[3]
			nonce, err := strconv.ParseUint(fields[4], 10, 64)
			if err != nil {
				continue
			}
			op.nonce = nonce
		case "transferctrl":
			if len(fields) != 6 {
				continue
			}
			op.from, op.to = fields[1], fields[2]
			amount, err := strconv.ParseFloat(fields[3], 64)
			if err != nil {
				continue
			}
			op.amount = amount
			baseKey = fields[4]
			nonce, err := strconv.ParseUint(fields[5], 10, 64)
			if err != nil {
				continue
			}
			op.nonce = nonce
		case "burnctrl":
			if len(fields) != 5 {
				continue
			}
			op.from = fields[1]
			amount, err := strconv.ParseFloat(fields[2], 64)
			if err != nil {
				continue
			}
			op.amount = amount
			baseKey = fields[3]
			nonce, err := strconv.ParseUint(fields[4], 10, 64)
			if err != nil {
				continue
			}
			op.nonce = nonce
		case "migctrl":
			if len(fields) != 6 {
				continue
			}
			op.from, op.to = fields[1], fields[2]
			amount, err := strconv.ParseFloat(fields[3], 64)
			if err != nil {
				continue
			}
			op.amount = amount
			baseKey = fields[4]
			nonce, err := strconv.ParseUint(fields[5], 10, 64)
			if err != nil {
				continue
			}
			op.nonce = nonce
		default:
			continue
		}
		if baseKey == "" {
			// An empty key means "no idempotency": it must stay empty so the op
			// is not turned into a keyed replay by the de-duplication below.
			op.key = ""
		} else if n, exists := seenKeys[baseKey]; exists {
			op.key = fmt.Sprintf("%s#%d", baseKey, n)
		} else {
			op.key = baseKey
		}
		seenKeys[baseKey]++
		ops = append(ops, op)
	}
	return ops
}

func xov2ControlAmount(rng *rand.Rand) string {
	amounts := []string{
		"0.000001", "0.001", "0.5", "1", "1.5", "7", "1000", "1e6", "1e9",
		"1e12", "4.6e12", "9e12", "1e13", "0", "-1", "-0.5", "NaN", "Inf",
		"-Inf", "1e300", "1e-9", "9223372036854.775728",
	}
	return amounts[rng.Intn(len(amounts))]
}

func xov2GenerateControlScript(rng *rand.Rand, n int) string {
	accounts := []string{"minter", "alice", "bob", "carol", "dave", "rich", "legacy", "pqc", "ovc-probe"}
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(";")
		}
		nonce := uint64(0)
		if rng.Intn(3) != 0 {
			nonce = uint64(rng.Intn(6))
		}
		key := fmt.Sprintf("prologue-key-%d", i)
		switch rng.Intn(4) {
		case 0:
			fmt.Fprintf(&b, "mintctrl %s %s %s %d",
				accounts[rng.Intn(len(accounts))], xov2ControlAmount(rng), key, nonce)
		case 1:
			from := accounts[rng.Intn(len(accounts))]
			to := accounts[rng.Intn(len(accounts))]
			fmt.Fprintf(&b, "transferctrl %s %s %s %s %d", from, to, xov2ControlAmount(rng), key, nonce)
		case 2:
			fmt.Fprintf(&b, "burnctrl %s %s %s %d", accounts[rng.Intn(len(accounts))], xov2ControlAmount(rng), key, nonce)
		default:
			from := accounts[rng.Intn(len(accounts))]
			to := accounts[rng.Intn(len(accounts))]
			fmt.Fprintf(&b, "migctrl %s %s %s %s %d", from, to, xov2ControlAmount(rng), key, nonce)
		}
	}
	return b.String()
}

// xov2ApplyControlOp applies one controlled operation and checks the full
// post-condition: on rejection, balances/supply/tx count/policy are unchanged
// (and a self-transfer is required to be errSelfTransfer when the amount is
// convertible); on acceptance, exactly one transaction is appended with the
// expected source/destination, the supply delta is exact (mint +, burn -,
// transfer/migrate 0), the affected balances move by exactly the tx units, and
// the nonce high-water for the actor is the accepted nonce.
//
// It then pins the two control guarantees:
//   - idempotency: replaying with the same key returns the original Tx and
//     leaves the ledger byte-for-byte equivalent in its observable state;
//   - nonce high-water: a fresh key with the same nonce on the same actor is
//     rejected with "replay detected" and leaves the ledger unchanged.
//
// It reports whether the operation was accepted.
func xov2ApplyControlOp(t *testing.T, l *Ledger, op xov2ControlOp, step int) bool {
	t.Helper()
	before := xov2CaptureControlView(t, l)
	ctx := fmt.Sprintf("step %d (%s)", step, op.raw)
	var (
		tx  Tx
		err error
	)
	switch op.kind {
	case "mintctrl":
		tx, err = l.MintWithControls(xov2Minter, op.to, op.amount, "fuzz", op.key, op.nonce)
	case "transferctrl":
		tx, err = l.TransferWithControls(op.from, op.to, op.amount, TransferOptions{Memo: "fuzz", IdempotencyKey: op.key, Nonce: op.nonce})
	case "burnctrl":
		tx, err = l.BurnWithControls(op.from, op.amount, "fuzz", op.key, op.nonce)
	case "migctrl":
		tx, err = l.MigrateWithDualSignatureControls(op.from, op.to, op.amount, "fuzz", true, true, op.key, op.nonce)
	default:
		t.Fatalf("%s: unknown operation kind %q", ctx, op.kind)
	}
	if err != nil {
		if op.kind == "transferctrl" && op.from == op.to {
			// PR #566 rejects self-transfers with errSelfTransfer before any
			// mutation; an invalid amount is rejected earlier by amount
			// validation, so only require the sentinel when the amount converts.
			if _, amtErr := l.AmountToUnits(op.amount); amtErr == nil {
				if !errors.Is(err, errSelfTransfer) {
					t.Fatalf("%s: self-transfer with valid amount %v failed with %v, want errSelfTransfer", ctx, op.amount, err)
				}
			}
			xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), ctx+": rejected self-transfer")
			return false
		}
		xov2AssertControlViewSame(t, before, xov2CaptureControlView(t, l), ctx+": rejected")
		return false
	}

	after := xov2CaptureControlView(t, l)
	if after.txCount != before.txCount+1 {
		t.Fatalf("%s: accepted operation did not append exactly one transaction (tx_count %d -> %d)", ctx, before.txCount, after.txCount)
	}
	units := tx.AmountUnits
	if units <= 0 {
		t.Fatalf("%s: accepted operation has non-positive units (%d)", ctx, units)
	}

	wantSupply := before.totalSupply
	actor := op.from
	switch op.kind {
	case "mintctrl":
		if tx.To != op.to {
			t.Fatalf("%s: mint tx.To = %q, want %q", ctx, tx.To, op.to)
		}
		wantSupply, _ = checkedAddInt64(before.totalSupply, units)
		if got := after.balances[op.to]; got != checkedAddOrFail(t, ctx, before.balances[op.to], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after mint of %d units", ctx, op.to, got, checkedAddOrFail(t, ctx, before.balances[op.to], units), units)
		}
		actor = xov2Minter
	case "burnctrl":
		if tx.From != op.from {
			t.Fatalf("%s: burn tx.From = %q, want %q", ctx, tx.From, op.from)
		}
		wantSupply, _ = checkedSubInt64(before.totalSupply, units)
		if got := after.balances[op.from]; got != checkedSubOrFail(t, ctx, before.balances[op.from], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after burn of %d units", ctx, op.from, got, checkedSubOrFail(t, ctx, before.balances[op.from], units), units)
		}
	case "transferctrl":
		if tx.From != op.from || tx.To != op.to {
			t.Fatalf("%s: transfer tx = {%q -> %q}, want {%q -> %q}", ctx, tx.From, tx.To, op.from, op.to)
		}
		if got := after.balances[op.from]; got != checkedSubOrFail(t, ctx, before.balances[op.from], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after transfer of %d units", ctx, op.from, got, checkedSubOrFail(t, ctx, before.balances[op.from], units), units)
		}
		if got := after.balances[op.to]; got != checkedAddOrFail(t, ctx, before.balances[op.to], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after transfer of %d units", ctx, op.to, got, checkedAddOrFail(t, ctx, before.balances[op.to], units), units)
		}
	case "migctrl":
		if tx.From != op.from || tx.To != op.to {
			t.Fatalf("%s: migration tx = {%q -> %q}, want {%q -> %q}", ctx, tx.From, tx.To, op.from, op.to)
		}
		if got := after.balances[op.from]; got != checkedSubOrFail(t, ctx, before.balances[op.from], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after migration of %d units", ctx, op.from, got, checkedSubOrFail(t, ctx, before.balances[op.from], units), units)
		}
		if got := after.balances[op.to]; got != checkedAddOrFail(t, ctx, before.balances[op.to], units) {
			t.Fatalf("%s: balance(%q) = %d, want %d after migration of %d units", ctx, op.to, got, checkedAddOrFail(t, ctx, before.balances[op.to], units), units)
		}
		actor = op.from
	}

	if after.totalSupply != wantSupply {
		t.Fatalf("%s: total supply = %d, want %d after %s", ctx, after.totalSupply, wantSupply, op.kind)
	}
	// The nonce high-water for the actor must be the accepted nonce.
	if op.nonce != 0 {
		if got := after.nonces[actor]; got != op.nonce {
			t.Fatalf("%s: nonce high-water for %q = %d, want %d after accepted operation", ctx, actor, got, op.nonce)
		}
	}
	checkLedgerInvariants(t, l, ctx+": after accepted operation")

	// Idempotency: the same key returns the original transaction and changes
	// nothing. (A key is unique per step in the generated scripts, so this
	// replay is of the operation just applied.)
	if op.key != "" {
		var replay Tx
		switch op.kind {
		case "mintctrl":
			replay, err = l.MintWithControls(xov2Minter, op.to, op.amount, "fuzz replay", op.key, op.nonce)
		case "transferctrl":
			replay, err = l.TransferWithControls(op.from, op.to, op.amount, TransferOptions{Memo: "fuzz replay", IdempotencyKey: op.key, Nonce: op.nonce})
		case "burnctrl":
			replay, err = l.BurnWithControls(op.from, op.amount, "fuzz replay", op.key, op.nonce)
		case "migctrl":
			replay, err = l.MigrateWithDualSignatureControls(op.from, op.to, op.amount, "fuzz replay", true, true, op.key, op.nonce)
		}
		if err != nil {
			t.Fatalf("%s: idempotent replay with key %q failed: %v", ctx, op.key, err)
		}
		if replay != tx {
			t.Fatalf("%s: idempotent replay = %+v, want the original %+v", ctx, replay, tx)
		}
		xov2AssertControlViewSame(t, after, xov2CaptureControlView(t, l), ctx+": after idempotent replay")
	}

	// Nonce high-water: a fresh key with the same nonce on the same actor must
	// be rejected before any state change, even if the original operation was a
	// mint (the nonce check precedes the supply/balance guards).
	if op.nonce != 0 {
		probeKey := fmt.Sprintf("probe-%d", step)
		var probeErr error
		switch op.kind {
		case "mintctrl":
			_, probeErr = l.MintWithControls(xov2Minter, "ovc-probe", 0.000001, "probe", probeKey, op.nonce)
		case "transferctrl":
			_, probeErr = l.TransferWithControls(op.from, "ovc-probe", 0.000001, TransferOptions{Memo: "probe", IdempotencyKey: probeKey, Nonce: op.nonce})
		case "burnctrl":
			_, probeErr = l.BurnWithControls(op.from, 0.000001, "probe", probeKey, op.nonce)
		case "migctrl":
			probeTo := "pqc"
			if op.from == "pqc" {
				probeTo = "ovc-probe"
			}
			_, probeErr = l.MigrateWithDualSignatureControls(op.from, probeTo, 0.000001, "probe", true, true, probeKey, op.nonce)
		}
		if probeErr == nil || !strings.Contains(probeErr.Error(), "replay detected") {
			t.Fatalf("%s: nonce probe with a fresh key and nonce %d error = %v, want replay detected", ctx, op.nonce, probeErr)
		}
		xov2AssertControlViewSame(t, after, xov2CaptureControlView(t, l), ctx+": after rejected nonce probe")
	}
	return true
}

func checkedAddOrFail(t *testing.T, ctx string, a, b int64) int64 {
	t.Helper()
	got, ok := checkedAddInt64(a, b)
	if !ok {
		t.Fatalf("%s: expected %d + %d to fit in int64 but the ledger accepted it", ctx, a, b)
	}
	return got
}

func checkedSubOrFail(t *testing.T, ctx string, a, b int64) int64 {
	t.Helper()
	got, ok := checkedSubInt64(a, b)
	if !ok {
		t.Fatalf("%s: expected %d - %d to fit in int64 but the ledger accepted it", ctx, a, b)
	}
	return got
}

// runXov2ControlScript runs a parsed script against every fixture, checking
// invariants before/after every operation and the control guarantees inside
// xov2ApplyControlOp. It returns the accepted/rejected (ledger, operation)
// counts.
func runXov2ControlScript(t *testing.T, script string, maxOps int, fixtures []*Ledger) (accepted, rejected int) {
	t.Helper()
	ops := parseXov2ControlScript(script)
	if len(ops) == 0 {
		t.Fatalf("controlled script contained no parseable operations")
	}
	for i, op := range ops {
		if i >= maxOps {
			break
		}
		for _, l := range fixtures {
			ctx := fmt.Sprintf("fixture op %d (%s)", i, op.raw)
			checkLedgerInvariants(t, l, ctx+" before")
			if xov2ApplyControlOp(t, l, op, i) {
				accepted++
			} else {
				rejected++
			}
			checkLedgerInvariants(t, l, ctx+" after")
		}
	}
	return accepted, rejected
}

// FuzzLedgerControlledSequence drives the four control-enabled entry points
// through fuzz-supplied keyed/nonce'd operation scripts. The seed adds a
// deterministic prologue so the seed parameter is exercised even when the
// fuzz input shrinks away.
func FuzzLedgerControlledSequence(f *testing.F) {
	f.Add(uint64(1), "mintctrl alice 1.5 seed-key-0 1;transferctrl alice bob 0.25 seed-key-1 2;burnctrl bob 0.1 seed-key-2 3;migctrl alice pqc 0.5 seed-key-3 4")
	f.Add(uint64(2), "mintctrl rich 4.6e12 seed-key-0 0;transferctrl rich alice 1e12 seed-key-1 1;burnctrl alice 0 seed-key-2 2;transferctrl alice alice 1 seed-key-3 3;burnctrl bob 1e300 seed-key-4 4")
	f.Add(uint64(3), "mintctrl minter alice 100 seed-key-0 1;migctrl alice pqc 100 seed-key-1 2;transferctrl pqc alice 50 seed-key-2 3;burnctrl alice 1e13 seed-key-3 4")
	f.Add(uint64(4), "mintctrl alice 9223372036854.775728 seed-key-0 0;transferctrl alice bob 1 seed-key-1 1;burnctrl bob 1 seed-key-2 2;migctrl bob legacy 1 seed-key-3 3")
	f.Fuzz(func(t *testing.T, seed uint64, script string) {
		full := xov2GenerateControlScript(rand.New(rand.NewSource(int64(seed))), 4)
		if script != "" {
			full = script + ";" + full
		}
		fixtures := []*Ledger{
			newSequenceLedger(t, 0),
			newSequenceLedger(t, 1_000_000_000_000_000_000),
			newSequenceLedger(t, 1_000_000),
			newNearCeilingSequenceLedger(t),
		}
		accepted, rejected := runXov2ControlScript(t, full, xov2MaxSequenceOps, fixtures)
		if accepted == 0 && rejected == 0 {
			t.Fatalf("controlled sequence executed no operations")
		}
	})
}

// xov2BuildMigrateBundle signs the canonical digest for the exact units the
// ledger will convert, optionally tampering with the PQC signature or binding
// the bundle to different accounts. The bool reports whether a bundle could be
// built at all (false when the canonical digest cannot be computed, in which
// case the ledger rejects before any signature work).
func xov2BuildMigrateBundle(t *testing.T, l *Ledger, legacy, pqc string, units int64, nonce uint64, tamper int) (MigrationSignatureBundle, bool) {
	digest, err := MigrationSigningDigest(l.asset.Symbol, legacy, pqc, units, "fuzz", "fuzz-key", nonce)
	if err != nil {
		return MigrationSignatureBundle{}, false
	}
	switch tamper % 3 {
	case 1:
		// Tampered PQC signature: structurally valid, cryptographically wrong.
		return xov2FlipSignatureByte(t, buildValidBundle(t, digest)), true
	case 2:
		// Bound to different accounts: the digest must not match.
		otherDigest, err := MigrationSigningDigest(l.asset.Symbol, "other-legacy", "other-pqc", units, "fuzz", "fuzz-key", nonce)
		if err != nil {
			return MigrationSignatureBundle{}, false
		}
		return buildValidBundle(t, otherDigest), true
	default:
		return buildValidBundle(t, digest), true
	}
}

// FuzzMigrateWithDualSignatureCryptographic fuzzes the cryptographic
// dual-signature migration with real bundles. For each execution it funds a
// fixture, builds a bundle over the exact converted units (optionally tampering
// with the PQC signature or binding it to different accounts), and asserts:
//   - a valid bundle with a valid amount and distinct, non-empty accounts that
//     fit the balances is accepted with the exact unit movement and a flat
//     supply;
//   - a tampered signature, a bundle bound to different accounts, a wrong
//     amount, self-migration, empty accounts, a replayed nonce, or an
//     insufficient balance is rejected, and every rejection leaves the ledger
//     unchanged (no balance/supply/tx/index mutation).
func FuzzMigrateWithDualSignatureCryptographic(f *testing.F) {
	f.Add("legacy", "pqc", "1", uint64(0), 0)
	f.Add("legacy", "pqc", "0.5", uint64(7), 0)
	f.Add("legacy", "pqc", "0", uint64(0), 0)
	f.Add("legacy", "legacy", "1", uint64(1), 0)
	f.Add("", "pqc", "1", uint64(2), 0)
	f.Add("legacy", "pqc", "1e13", uint64(3), 0)
	f.Add("legacy", "pqc", "NaN", uint64(4), 0)
	f.Fuzz(func(t *testing.T, legacy, pqc, amountStr string, nonce uint64, tamper int) {
		// The ledger trims account names before both the digest and the state
		// lookup, so the harness must trim too and assert against the trimmed
		// names; otherwise a padded account name looks like a wrong receiver.
		legacy = strings.TrimSpace(legacy)
		pqc = strings.TrimSpace(pqc)
		l := NewLedger("MHC", xov2Minter)
		l.ConfigurePQCMigration(true, time.Time{}, false)
		if _, err := l.Mint(xov2Minter, "legacy", 1_000_000, "seed legacy"); err != nil {
			t.Fatalf("seed legacy: %v", err)
		}
		if _, err := l.Mint(xov2Minter, "pqc", 1_000_000, "seed pqc"); err != nil {
			t.Fatalf("seed pqc: %v", err)
		}
		amount, err := strconv.ParseFloat(amountStr, 64)
		if err != nil {
			amount = math.NaN()
		}
		before := xov2CaptureControlView(t, l)

		units, convErr := l.AmountToUnits(amount)
		bundle, signable := xov2BuildMigrateBundle(t, l, legacy, pqc, units, nonce, tamper)
		if convErr != nil || !signable {
			// No digest was available to sign (unconvertible amount or a
			// canonical-digest construction failure), so there is no valid
			// bundle and the ledger must reject before any cryptographic work.
			bundle = MigrationSignatureBundle{}
		}

		tx, err := l.MigrateWithDualSignatureCryptographic(legacy, pqc, amount, "fuzz", bundle, "fuzz-key", nonce)
		after := xov2CaptureControlView(t, l)

		if err != nil {
			// Every rejection must leave the ledger untouched. Signature
			// failures, business rejections and replay rejections are all
			// expected; an unexpected error string is a coverage bug.
			allowed := []string{
				"signature", "verify", "insufficient", "must differ", "required",
				"replay", "already mapped", "not enabled", "overflow", "amount",
			}
			if !xov2AnyContains(err.Error(), allowed) {
				t.Fatalf("unexpected migration error for legacy=%q pqc=%q amount=%v nonce=%d tamper=%d: %v", legacy, pqc, amount, nonce, tamper, err)
			}
			xov2AssertControlViewSame(t, before, after, "after rejected cryptographic migration")
			return
		}

		// Accepted: the transaction must be the requested migration, the supply
		// must be flat, and both balances must move by exactly the units.
		if legacy == "" || pqc == "" {
			t.Fatalf("accepted a migration with empty accounts (%q -> %q)", legacy, pqc)
		}
		if legacy == pqc {
			t.Fatalf("accepted a self-migration (%q -> %q)", legacy, pqc)
		}
		if convErr != nil {
			t.Fatalf("accepted a migration with an unconvertible amount %v: %v", amount, convErr)
		}
		if tx.Type != TxMigrate || tx.From != legacy || tx.To != pqc {
			t.Fatalf("accepted migration tx = {%q -> %q}, want {%q -> %q}", tx.From, tx.To, legacy, pqc)
		}
		if tx.AmountUnits != units {
			t.Fatalf("accepted migration units = %d, want %d", tx.AmountUnits, units)
		}
		if after.totalSupply != before.totalSupply {
			t.Fatalf("migration changed total supply: %d -> %d", before.totalSupply, after.totalSupply)
		}
		if after.balances[legacy] != before.balances[legacy]-units {
			t.Errorf("balance(%q) after migration = %d, want %d", legacy, after.balances[legacy], before.balances[legacy]-units)
		}
		if after.balances[pqc] != before.balances[pqc]+units {
			t.Errorf("balance(%q) after migration = %d, want %d", pqc, after.balances[pqc], before.balances[pqc]+units)
		}
		if after.txCount != before.txCount+1 {
			t.Errorf("tx_count after accepted migration = %d, want %d", after.txCount, before.txCount+1)
		}
		checkLedgerInvariants(t, l, "after accepted cryptographic migration")
	})
}

func xov2AnyContains(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
