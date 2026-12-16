package token

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/rand"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Checked-arithmetic fuzz targets
// ---------------------------------------------------------------------------

// referenceAddInt64 computes a+b with math/big and reports whether the exact
// result is representable as an int64. It is an independent oracle for
// checkedAddInt64: the production helper uses inline boundary arithmetic, so
// comparing against arbitrary-precision arithmetic catches off-by-one and sign
// errors at both ends of the range that a same-style implementation could
// share. referenceSubInt64 is the subtraction counterpart.
func referenceAddInt64(a, b int64) (int64, bool) {
	z := new(big.Int).Add(big.NewInt(a), big.NewInt(b))
	if !z.IsInt64() {
		return 0, false
	}
	return z.Int64(), true
}

func referenceSubInt64(a, b int64) (int64, bool) {
	z := new(big.Int).Sub(big.NewInt(a), big.NewInt(b))
	if !z.IsInt64() {
		return 0, false
	}
	return z.Int64(), true
}

// checkCheckedArithmetic asserts the full contract of a checked helper:
//
//   - it accepts exactly when the exact big.Int result fits in int64, with no
//     false accepts and no false rejects;
//   - on rejection it returns the zero value, never a wrapped sum/difference;
//   - it is deterministic across repeated calls. The helpers are pure (they
//     take no ledger or global state), so a rejected call cannot mutate
//     anything; the ledger-level fuzz below asserts the same non-mutation
//     property end to end for every rejected operation.
func checkCheckedArithmetic(t *testing.T, name string, a, b int64, call func(int64, int64) (int64, bool), ref func(int64, int64) (int64, bool)) {
	t.Helper()
	got, ok := call(a, b)
	want, wantOK := ref(a, b)
	if ok != wantOK {
		t.Fatalf("%s(%d, %d) accepted = %v, want %v (exact result %d)", name, a, b, ok, wantOK, want)
	}
	if ok {
		if got != want {
			t.Fatalf("%s(%d, %d) = %d, want %d", name, a, b, got, want)
		}
		return
	}
	if got != 0 {
		t.Fatalf("%s(%d, %d) = %d on rejection, want the zero value (no wrapped result)", name, a, b, got)
	}
	got2, ok2 := call(a, b)
	if got2 != got || ok2 != ok {
		t.Fatalf("%s(%d, %d) not deterministic across repeated calls: first (%d,%v), second (%d,%v)", name, a, b, got, ok, got2, ok2)
	}
}

// FuzzCheckedAddInt64 fuzzes the pure adder against a big.Int oracle. Inputs
// include the int64 endpoints, and the seed corpus pins the exact boundary
// pairs from the unit tests so the fuzzer starts at the edges rather than
// sampling near zero.
func FuzzCheckedAddInt64(f *testing.F) {
	f.Add(int64(maxInt64), int64(1))
	f.Add(int64(maxInt64), int64(-1))
	f.Add(int64(minInt64), int64(-1))
	f.Add(int64(minInt64), int64(1))
	f.Add(int64(maxInt64), int64(maxInt64))
	f.Add(int64(minInt64), int64(minInt64))
	f.Add(int64(-1), int64(1))
	f.Fuzz(func(t *testing.T, a, b int64) {
		checkCheckedArithmetic(t, "checkedAddInt64", a, b, checkedAddInt64, referenceAddInt64)
	})
}

// FuzzCheckedSubInt64 is the subtraction twin, including MinInt64-1 and
// MaxInt64-(-1), which the unsigned-looking boundary code gets wrong most
// easily.
func FuzzCheckedSubInt64(f *testing.F) {
	f.Add(int64(minInt64), int64(1))
	f.Add(int64(minInt64), int64(-1))
	f.Add(int64(maxInt64), int64(-1))
	f.Add(int64(maxInt64), int64(1))
	f.Add(int64(minInt64), int64(minInt64))
	f.Add(int64(maxInt64), int64(maxInt64))
	f.Fuzz(func(t *testing.T, a, b int64) {
		checkCheckedArithmetic(t, "checkedSubInt64", a, b, checkedSubInt64, referenceSubInt64)
	})
}

// ---------------------------------------------------------------------------
// Ledger sequence fuzz target
// ---------------------------------------------------------------------------

const (
	seqMint     = "mint"
	seqTransfer = "transfer"
	seqBurn     = "burn"
	seqMigrate  = "migrate"
	seqMinter   = "minter"

	// maxSequenceOps caps the work a single fuzz/property execution performs,
	// keeping fuzzing throughput reasonable while still exercising long
	// sequences.
	maxSequenceOps = 200
)

// sequenceOp is one parsed ledger operation. Amounts are kept as float64 and
// converted by the ledger exactly as a caller would pass them.
type sequenceOp struct {
	kind   string
	from   string
	to     string
	amount float64
	raw    string
}

// sequenceFixture pairs a ledger with a stable name so failure messages
// identify which policy ceiling the violation appeared under.
type sequenceFixture struct {
	name   string
	ledger *Ledger
}

// parseSequenceScript parses a ';' separated script of lines:
//
//	mint FROM TO AMOUNT
//	transfer FROM TO AMOUNT
//	burn FROM AMOUNT
//	migrate FROM TO AMOUNT
//
// Malformed lines are skipped and unparseable amounts become NaN, which the
// ledger rejects; the fuzz target should not fail on a malformed script, it
// should simply exercise fewer valid operations.
//
// Self-transfers (transfer A A amount) are part of the grammar and are
// asserted rejected by the ledger with errSelfTransfer before any state is
// touched, so they cannot create value: the harness requires errSelfTransfer
// whenever the amount itself is valid (an invalid amount is rejected earlier
// by amount validation) and that balances, total supply and the transaction
// count are unchanged. Distinct-account transfers stay positive coverage: an
// accepted transfer moves exactly its units between the two accounts while
// totalSupply stays flat. The old skip existed only because the ledger used to
// mis-account self-transfers (balance grows while supply stays flat) as a
// separate ledger.go regression; PR #566 rejects them instead.
func parseSequenceScript(script string) []sequenceOp {
	normalized := strings.ReplaceAll(script, "\n", ";")
	var ops []sequenceOp
	for _, line := range strings.Split(normalized, ";") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		op := sequenceOp{kind: strings.ToLower(fields[0]), raw: line}
		switch op.kind {
		case seqMint, seqTransfer, seqMigrate:
			if len(fields) < 4 {
				continue
			}
			op.from, op.to = fields[1], fields[2]
			// Self-transfers are kept on purpose: PR #566 rejects them with
			// errSelfTransfer before mutating state, and applySequenceOp asserts
			// that rejection plus the absence of money creation.
			op.amount = parseSequenceAmount(fields[3])
		case seqBurn:
			if len(fields) < 3 {
				continue
			}
			op.from = fields[1]
			op.amount = parseSequenceAmount(fields[2])
		default:
			continue
		}
		ops = append(ops, op)
	}
	return ops
}

func parseSequenceAmount(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

var sequenceAccounts = []string{"minter", "alice", "bob", "carol", "dave", "rich", "legacy", "pqc", "ghost"}

// sequenceAmounts mixes small, large, near-ceiling and non-finite values so a
// single sequence exercises accepted mutations, max-supply rejections,
// insufficient-balance rejections, range rejections and amount validation
// rejections.
var sequenceAmounts = []string{
	"0.000001", "0.001", "0.5", "1", "1.5", "7", "1000", "1e6", "1e9",
	"1e12", "4.6e12", "9e12", "1e13",
	"0", "-1", "-0.5", "NaN", "Inf", "-Inf", "1e300", "1e-9",
}

// generateSequenceScript builds a deterministic script of n operations. The
// same seed always produces the same script, which is what makes the seeded
// property test reproducible and the fuzz target's seed parameter useful.
func generateSequenceScript(rng *rand.Rand, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteString(";")
		}
		switch rng.Intn(4) {
		case 0:
			fmt.Fprintf(&b, "mint %s %s %s",
				sequenceAccounts[rng.Intn(len(sequenceAccounts))], sequenceAccounts[rng.Intn(len(sequenceAccounts))], sequenceAmounts[rng.Intn(len(sequenceAmounts))])
		case 1:
			from := sequenceAccounts[rng.Intn(len(sequenceAccounts))]
			to := sequenceAccounts[rng.Intn(len(sequenceAccounts))]
			// PR #566 rejects self-transfers with errSelfTransfer; keep
			// generating them so the rejection path (and its no-money-creation
			// guarantee) stays covered instead of being skipped.
			if rng.Intn(5) == 0 {
				to = from
			}
			fmt.Fprintf(&b, "transfer %s %s %s", from, to, sequenceAmounts[rng.Intn(len(sequenceAmounts))])
		case 2:
			fmt.Fprintf(&b, "burn %s %s",
				sequenceAccounts[rng.Intn(len(sequenceAccounts))], sequenceAmounts[rng.Intn(len(sequenceAmounts))])
		default:
			from := sequenceAccounts[rng.Intn(len(sequenceAccounts))]
			to := sequenceAccounts[rng.Intn(len(sequenceAccounts))]
			fmt.Fprintf(&b, "migrate %s %s %s", from, to, sequenceAmounts[rng.Intn(len(sequenceAmounts))])
		}
	}
	return b.String()
}

// newSequenceLedger creates an in-memory ledger with the given max-supply cap
// (0 means unbounded) and the PQC migration period enabled so the sequence can
// exercise migrate as well as mint/transfer/burn.
func newSequenceLedger(t *testing.T, maxSupplyUnits int64) *Ledger {
	t.Helper()
	l := NewLedger("FUZZ", seqMinter)
	if maxSupplyUnits != 0 {
		if err := l.SetAssetPolicy(Asset{Symbol: "FUZZ", Decimals: 6, MaxSupplyUnits: maxSupplyUnits}); err != nil {
			t.Fatalf("SetAssetPolicy(max supply %d): %v", maxSupplyUnits, err)
		}
	}
	l.ConfigurePQCMigration(true, time.Time{}, false)
	return l
}

// nearCeilingTokens is a coin amount whose base-unit conversion lands within a
// few thousand units of maxInt64 (float64 cannot represent the last few units
// at that magnitude). The existing overflow boundary test uses the same amount
// to fill the supply exactly; the sequence fixture uses it to place a ledger
// at the ceiling so ordinary-sized operations reject and the atomicity path
// is exercised under real pressure.
const nearCeilingTokens = 9223372036854.775728

// newNearCeilingSequenceLedger funds "rich" to within a few thousand units of
// maxInt64, leaving just enough headroom for small transfers out but not for
// another unit in.
func newNearCeilingSequenceLedger(t *testing.T) *Ledger {
	t.Helper()
	l := newSequenceLedger(t, 0)
	if _, err := l.Mint(seqMinter, "rich", nearCeilingTokens, "near-ceiling fixture"); err != nil {
		t.Fatalf("funding near-ceiling fixture: %v", err)
	}
	remaining := maxInt64 - l.BalanceUnits("rich")
	if remaining <= 0 || remaining > 4096 {
		t.Fatalf("near-ceiling fixture ended %d units below maxInt64, want within 4096", remaining)
	}
	checkLedgerInvariants(t, l, "near-ceiling fixture")
	return l
}

// newHighWaterSequenceLedger funds "rich" with 4.6e18 units: far below the
// int64 ceiling, but close enough that oversized mints/transfers reject while
// ordinary-sized operations still succeed.
func newHighWaterSequenceLedger(t *testing.T) *Ledger {
	t.Helper()
	l := newSequenceLedger(t, 0)
	if _, err := l.Mint(seqMinter, "rich", 4_600_000_000_000, "high-water fixture"); err != nil {
		t.Fatalf("funding high-water fixture: %v", err)
	}
	checkLedgerInvariants(t, l, "high-water fixture")
	return l
}

// sequenceLedgerState is the subset of ledger state that the invariants and
// the rejection atomicity check observe.
type sequenceLedgerState struct {
	balances    map[string]int64
	totalSupply int64
	txCount     int
	maxSupply   int64
}

func snapshotLedger(t *testing.T, l *Ledger) sequenceLedgerState {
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
	asset, ok := snap["asset"].(Asset)
	if !ok {
		t.Fatalf("snapshot asset has type %T, want Asset", snap["asset"])
	}
	return sequenceLedgerState{
		balances:    balances,
		totalSupply: supply,
		txCount:     txCount,
		maxSupply:   asset.MaxSupplyUnits,
	}
}

// checkLedgerInvariants asserts the three ledger invariants after every
// mutation: every balance is non-negative, the balances sum exactly to the
// total supply (with big.Int as an independent accumulator), and the supply
// respects the configured max when one is set.
func checkLedgerInvariants(t *testing.T, l *Ledger, context string) {
	t.Helper()
	state := snapshotLedger(t, l)
	sum := new(big.Int)
	for account, units := range state.balances {
		if units < 0 {
			t.Errorf("%s: account %q has negative balance %d", context, account, units)
		}
		sum.Add(sum, big.NewInt(units))
	}
	if !sum.IsInt64() {
		t.Errorf("%s: balance sum %s does not fit in int64", context, sum)
	} else if sum.Int64() != state.totalSupply {
		t.Errorf("%s: sum of balances = %d but total_supply = %d", context, sum.Int64(), state.totalSupply)
	}
	if state.maxSupply > 0 && state.totalSupply > state.maxSupply {
		t.Errorf("%s: total supply %d exceeds max supply %d", context, state.totalSupply, state.maxSupply)
	}
}

// assertSameLedgerState asserts that a rejected operation changed no observable
// ledger state: balances, total supply, transaction count and max-supply
// policy. Together with the invariant checks this is the "rejected inputs never
// mutate" property at the ledger level.
func assertSameLedgerState(t *testing.T, before, after sequenceLedgerState, context string) {
	t.Helper()
	if after.totalSupply != before.totalSupply {
		t.Errorf("%s: rejected operation changed total supply from %d to %d", context, before.totalSupply, after.totalSupply)
	}
	if after.txCount != before.txCount {
		t.Errorf("%s: rejected operation appended a transaction (tx_count %d -> %d)", context, before.txCount, after.txCount)
	}
	if after.maxSupply != before.maxSupply {
		t.Errorf("%s: rejected operation changed max supply from %d to %d", context, before.maxSupply, after.maxSupply)
	}
	if !reflect.DeepEqual(before.balances, after.balances) {
		for account := range before.balances {
			if before.balances[account] != after.balances[account] {
				t.Errorf("%s: rejected operation changed balance(%q) from %d to %d", context, account, before.balances[account], after.balances[account])
			}
		}
		for account := range after.balances {
			if _, ok := before.balances[account]; !ok {
				t.Errorf("%s: rejected operation added account %q with balance %d", context, account, after.balances[account])
			}
		}
	}
}

// applySequenceOp applies one operation to one ledger and checks the full
// post-condition:
//   - on rejection: no balance, supply, transaction-count or policy change
//     (the operation is atomic);
//   - on acceptance: exactly one transaction is appended, the supply moves by
//     the expected delta (mint +, burn -, transfer/migrate 0), and the
//     affected balances move by exactly the transaction's units.
//
// It reports whether the operation was accepted.
func applySequenceOp(t *testing.T, l *Ledger, op sequenceOp, step int) bool {
	t.Helper()
	before := snapshotLedger(t, l)
	var (
		tx  Tx
		err error
	)
	ctx := fmt.Sprintf("step %d (%s)", step, op.raw)
	switch op.kind {
	case seqMint:
		tx, err = l.Mint(seqMinter, op.to, op.amount, "property")
	case seqTransfer:
		tx, err = l.Transfer(op.from, op.to, op.amount, "property")
	case seqBurn:
		tx, err = l.Burn(op.from, op.amount, "property")
	case seqMigrate:
		tx, err = l.MigrateWithDualSignature(op.from, op.to, op.amount, "property", true, true)
	default:
		t.Fatalf("%s: unknown operation kind %q", ctx, op.kind)
	}
	if err != nil {
		if op.kind == seqTransfer && op.from == op.to {
			// PR #566 rejects self-transfers with errSelfTransfer before any
			// mutation, so the fuzz must require that sentinel and the absence
			// of money creation rather than accepting the rejection as a generic
			// one. An amount that fails validation never reaches the guard, so
			// only require errSelfTransfer when the amount is convertible.
			if _, amtErr := l.amountToUnits(op.amount); amtErr == nil {
				if !errors.Is(err, errSelfTransfer) {
					t.Fatalf("%s: self-transfer with valid amount %v failed with %v, want errSelfTransfer", ctx, op.amount, err)
				}
			}
			assertSameLedgerState(t, before, snapshotLedger(t, l), ctx+": rejected self-transfer")
			return false
		}
		assertSameLedgerState(t, before, snapshotLedger(t, l), ctx+": rejected")
		return false
	}

	after := snapshotLedger(t, l)
	if after.txCount != before.txCount+1 {
		t.Fatalf("%s: accepted operation did not append exactly one transaction (tx_count %d -> %d)", ctx, before.txCount, after.txCount)
	}
	units := tx.AmountUnits
	if units <= 0 {
		t.Fatalf("%s: accepted operation has non-positive units (%d)", ctx, units)
	}

	wantSupply := before.totalSupply
	switch op.kind {
	case seqMint:
		var ok bool
		wantSupply, ok = checkedAddInt64(before.totalSupply, units)
		if !ok {
			t.Fatalf("%s: ledger accepted a mint whose supply delta overflows int64", ctx)
		}
		if tx.To != op.to {
			t.Fatalf("%s: mint tx.To = %q, want %q", ctx, tx.To, op.to)
		}
		wantBalance, ok := checkedAddInt64(before.balances[op.to], units)
		if !ok {
			t.Fatalf("%s: ledger accepted a mint whose balance delta overflows int64", ctx)
		}
		if after.balances[op.to] != wantBalance {
			t.Fatalf("%s: balance(%q) = %d, want %d after mint of %d units", ctx, op.to, after.balances[op.to], wantBalance, units)
		}
	case seqBurn:
		var ok bool
		wantSupply, ok = checkedSubInt64(before.totalSupply, units)
		if !ok {
			t.Fatalf("%s: ledger accepted a burn whose supply delta underflows int64", ctx)
		}
		if tx.From != op.from {
			t.Fatalf("%s: burn tx.From = %q, want %q", ctx, tx.From, op.from)
		}
		wantBalance, ok := checkedSubInt64(before.balances[op.from], units)
		if !ok {
			t.Fatalf("%s: ledger accepted a burn whose balance delta underflows int64", ctx)
		}
		if after.balances[op.from] != wantBalance {
			t.Fatalf("%s: balance(%q) = %d, want %d after burn of %d units", ctx, op.from, after.balances[op.from], wantBalance, units)
		}
	case seqTransfer, seqMigrate:
		if op.kind == seqMigrate {
			if tx.From != op.from || tx.To != op.to {
				t.Fatalf("%s: migrate tx = {%q -> %q}, want {%q -> %q}", ctx, tx.From, tx.To, op.from, op.to)
			}
		}
		if op.from == op.to {
			t.Fatalf("%s: accepted a %s from %q to itself; a transfer/migration must either be rejected or leave the balance unchanged", ctx, op.kind, op.from)
		}
		wantFrom, ok := checkedSubInt64(before.balances[op.from], units)
		if !ok {
			t.Fatalf("%s: ledger accepted a %s whose source delta underflows int64", ctx, op.kind)
		}
		wantTo, ok := checkedAddInt64(before.balances[op.to], units)
		if !ok {
			t.Fatalf("%s: ledger accepted a %s whose destination delta overflows int64", ctx, op.kind)
		}
		if after.balances[op.from] != wantFrom {
			t.Fatalf("%s: balance(%q) = %d, want %d after %s of %d units", ctx, op.from, after.balances[op.from], wantFrom, op.kind, units)
		}
		if after.balances[op.to] != wantTo {
			t.Fatalf("%s: balance(%q) = %d, want %d after %s of %d units", ctx, op.to, after.balances[op.to], wantTo, op.kind, units)
		}
	}

	if after.totalSupply != wantSupply {
		t.Fatalf("%s: total supply = %d, want %d after %s", ctx, after.totalSupply, wantSupply, op.kind)
	}
	return true
}

// runSequenceScript runs a parsed operation script against a set of ledger
// fixtures, checking invariants before and after every operation and asserting
// rejection atomicity inside applySequenceOp. It returns the number of
// accepted and rejected (ledger, operation) pairs.
func runSequenceScript(t *testing.T, script string, maxOps int, fixtures []sequenceFixture) (accepted, rejected int) {
	t.Helper()
	ops := parseSequenceScript(script)
	if len(ops) == 0 {
		t.Fatalf("sequence script contained no parseable operations")
	}
	for i, op := range ops {
		if i >= maxOps {
			break
		}
		for _, fixture := range fixtures {
			context := fmt.Sprintf("%s op %d (%s)", fixture.name, i, op.raw)
			checkLedgerInvariants(t, fixture.ledger, context+" before")
			if applySequenceOp(t, fixture.ledger, op, i) {
				accepted++
			} else {
				rejected++
			}
			checkLedgerInvariants(t, fixture.ledger, context+" after")
		}
	}
	return accepted, rejected
}

// TestLedgerSequenceSelfTransferRejectedAndDistinctTransferPositive is the
// directed assertion behind the fuzz coverage: a self-transfer must be rejected
// with errSelfTransfer and leave balances, total supply and the transaction
// count untouched (no money creation), while a distinct-account transfer still
// moves exactly its units between the two accounts with supply flat.
func TestLedgerSequenceSelfTransferRejectedAndDistinctTransferPositive(t *testing.T) {
	l := newSequenceLedger(t, 0)
	for _, acct := range []string{"alice", "bob"} {
		if _, err := l.Mint(seqMinter, acct, 100, "seed"); err != nil {
			t.Fatalf("mint %s: %v", acct, err)
		}
	}
	checkLedgerInvariants(t, l, "seeded fixture")

	// Negative control: the rejected self-transfer must not spend, mint, burn
	// or otherwise move value, including from the source account.
	before := snapshotLedger(t, l)
	if _, err := l.Transfer("alice", "alice", 7, "self"); !errors.Is(err, errSelfTransfer) {
		t.Fatalf("self-transfer error = %v, want errSelfTransfer", err)
	}
	assertSameLedgerState(t, before, snapshotLedger(t, l), "rejected self-transfer")
	checkLedgerInvariants(t, l, "after rejected self-transfer")
	if got := l.BalanceUnits("alice"); got != before.balances["alice"] {
		t.Fatalf("alice balance = %d after rejected self-transfer, want %d (no money creation)", got, before.balances["alice"])
	}
	if got := l.BalanceUnits("bob"); got != before.balances["bob"] {
		t.Fatalf("bob balance = %d after rejected self-transfer, want %d", got, before.balances["bob"])
	}

	// Positive control: a distinct-account transfer moves exactly its units
	// between the two accounts and leaves totalSupply unchanged.
	before = snapshotLedger(t, l)
	tx, err := l.Transfer("alice", "bob", 30, "distinct")
	if err != nil {
		t.Fatalf("distinct transfer failed: %v", err)
	}
	after := snapshotLedger(t, l)
	if after.totalSupply != before.totalSupply {
		t.Fatalf("total supply = %d after distinct transfer, want %d (flat)", after.totalSupply, before.totalSupply)
	}
	if after.balances["alice"] != before.balances["alice"]-tx.AmountUnits {
		t.Fatalf("alice balance = %d, want %d after sending %d units", after.balances["alice"], before.balances["alice"]-tx.AmountUnits, tx.AmountUnits)
	}
	if after.balances["bob"] != before.balances["bob"]+tx.AmountUnits {
		t.Fatalf("bob balance = %d, want %d after receiving %d units", after.balances["bob"], before.balances["bob"]+tx.AmountUnits, tx.AmountUnits)
	}
	if after.txCount != before.txCount+1 {
		t.Fatalf("tx count = %d after distinct transfer, want %d", after.txCount, before.txCount+1)
	}
	checkLedgerInvariants(t, l, "after distinct transfer")
}

// FuzzLedgerSequence drives a ledger through a fuzz-supplied operation script
// and, after every single step on every fixture, asserts the balance/supply
// invariants, exact supply/balance deltas for accepted operations, and that
// rejected operations mutate nothing. The seed adds a deterministic prologue
// so the seed parameter is exercised even when the script is shrunk away.
func FuzzLedgerSequence(f *testing.F) {
	f.Add(uint64(1), "mint alice bob 1.5;transfer alice bob 0.25;burn bob 0.1;migrate alice pqc 0.5")
	f.Add(uint64(2), "mint rich 4.6e12;transfer rich alice 1e12;burn alice 1;mint bob 0;transfer alice bob NaN")
	f.Add(uint64(3), "mint minter alice 100;transfer alice alice 7;transfer alice bob 30;transfer bob bob 0.5;transfer bob carol 1")
	f.Add(uint64(4), "mint minter rich 1e9;transfer rich rich 1e6;transfer rich alice 1e9;transfer alice alice 1e-9")
	f.Fuzz(func(t *testing.T, seed uint64, script string) {
		prologue := generateSequenceScript(rand.New(rand.NewSource(int64(seed))), 4)
		full := script
		if full != "" {
			full += ";"
		}
		full += prologue
		fixtures := []sequenceFixture{
			{name: "capped-1e18", ledger: newSequenceLedger(t, 1_000_000_000_000_000_000)},
			{name: "uncapped", ledger: newSequenceLedger(t, 0)},
			{name: "near-ceiling", ledger: newNearCeilingSequenceLedger(t)},
		}
		runSequenceScript(t, full, maxSequenceOps, fixtures)
	})
}
