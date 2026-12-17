# Overflow/coverage notes: control entry points, load extremes, legacy sub-unit snapshots

Test-only extension of the #560/#562 overflow work. `ledger.go` and every
pre-existing test file are untouched; the new coverage lives in
`internal/token/ledger_controls_boundary_test.go`,
`internal/token/ledger_controls_fuzz_test.go` and
`internal/token/ledger_restore_extremes_test.go`. No production logic changed,
so no Lean/Go correspondence claim was strengthened or weakened and
`proofs/FORMAL_TRACEABILITY_MATRIX.md` row 15 was not modified (its statement
that the Lean `transferSpec` uses unbounded `Int`/`Nat` and therefore does not
model int64 width remains exactly as written).

## 1. What the new tests cover

- `ledger_controls_boundary_test.go` — table tests for the five control-enabled
  public entry points (`MintWithControls`, `TransferWithControls`,
  `BurnWithControls`, `MigrateWithDualSignatureControls`,
  `MigrateWithDualSignatureCryptographic`) at `maxInt64`/`maxInt64-1`:
  exact ceiling fills and the rejection of the next unit, the balance-add guard firing before the supply-add guard when both would overflow, the source-underflow vs insufficient-balance distinction, the destination/supply underflow
  guards pinned with the test-only inconsistent fixture (defense in depth,
  unreachable on a consistent ledger), negative/zero/NaN/±Inf/`1e300`/`5e-324`
  rejection with no mutation of balances, supply, tx count, idempotency index
  or nonce high-water, idempotency replay returning the original transaction,
  whitespace-padded keys trimming to the same key, nonce high-water per actor,
  rejected calls not consuming nonces or persisting keys, migration disabled /
  self-migration / already-mapped rejects, and cryptographic tamper,
  wrong-amount-digest and nonce-replay rejects.
- `ledger_controls_fuzz_test.go` — `FuzzLedgerControlledSequence` drives the
  four non-cryptographic control entry points through four fixtures (uncapped,
  capped at 1e18, capped at 1e6, near-ceiling) and, after every accepted
  operation, checks exact supply/balance deltas, idempotency replay returning
  the original `Tx` with no observable change, nonce high-water per actor, a
  fresh-key/same-nonce probe rejected with `replay detected`, and rejection
  atomicity. `FuzzMigrateWithDualSignatureCryptographic` builds real ECDSA
  P-256 + Ed25519 bundles over the exact converted units and checks accepted
  moves, tampered signatures, bundles bound to different accounts, amount
  binding, zero/negative/NaN/overflow amounts, self-migration, empty accounts,
  nonce replay and insufficient-balance rejects, all with no-mutation
  assertions.
- `ledger_restore_extremes_test.go` — `Restore`/load extremes: a single
  `maxInt64` balance with zero peers, two balances summing to `maxInt64`,
  `total == cap == maxInt64`, `cap < total` refused on load and on `Restore`
  with the live ledger and both raw files preserved, and negative caps
  rejected as invalid policy on load/Restore/SetAssetPolicy while zero
  remains unbounded (pinned). Legacy sub-unit boundary:
  `1e-6` loads as exactly one unit, `1e-7` refuses the whole snapshot, and a
  last-digit legacy fraction is quantized (documented current behavior).
  `FuzzLoadMaxSupplyInvariants` checks the load verdict against an independent
  `math/big` oracle and pins the write-side ceiling (a one-unit mint is
  rejected exactly at `maxInt64` or a positive cap).

## 2. Max-supply on load: finding — enforced on load

`normalizePersistentState` → `validateLedgerState` rejects a state whose total
supply exceeds the asset's `MaxSupplyUnits` when that cap is positive:

```
state violates ledger invariants: total supply %d exceeds max supply %d for %s
```

This applies to `NewPersistentLedger`/`loadState` and to `Restore` (both normalize
before installing or rewriting), and the rejection is atomic: the live ledger,
state file and audit log are unchanged, and a retry of a pre-restore keyed
transaction still returns the original transaction. `FuzzLoadMaxSupplyInvariants`
pins this against an independent oracle.

Related, pinned behavior:

- `total == cap` is valid and loads. The next mint is rejected by the write-side
  cap (`mint exceeds max supply for %s`) because `remaining = cap - total = 0`;
  the cap check precedes the int64 supply add, so when `cap == total == maxInt64`
  the error is the max-supply error, not `errLedgerOverflow`.
- Transfers and burns do not change total supply and are not capped by it. A
  burn lowers the supply, so after burning below the cap a mint is allowed
  again: the cap is a ceiling on the current total supply, not a lifetime
  issuance limit. That is observed current behavior, asserted by a test; if
  lifetime issuance was intended, that is a separate policy decision.
- The cap applies to the total supply, not to individual balances. A consistent
  state with one balance `== maxInt64` and `cap == maxInt64` is a valid ceiling,
  not an overflow.

Residuals / limitations (documented, not changed):

1. `MaxSupplyUnits == 0` (or omitted from the state) means unbounded. A
   negative value is rejected as invalid policy on `NewPersistentLedger`/
   `loadState`, `Restore`, and `SetAssetPolicy` (no install/state rewrite);
   zero remains the unbounded sentinel. A state file that omits
   `max_supply_units` cannot retroactively acquire a cap, so an old snapshot
   can load unbounded even though the current policy would cap it.
2. Load-time enforcement depends on the snapshot's asset declaration. Restoring
   a legacy/schema-1 snapshot without a cap cannot enforce a cap the operator
   later wants; operators should restore units-based snapshots that carry the
   intended cap.
3. The load-time cap does not make inconsistent states valid in other ways:
   negative balances, a balance sum that overflows int64, and a balance sum
   that does not equal `total_supply` are still refused independently.
4. In-memory ledgers built with inconsistent balances/supply (test-only
   fixtures such as `inconsistentLedger`) bypass load validation. That is why
   the checkedAdd/checkedSub overflow/underflow branches that a consistent
   ledger cannot reach are pinned with those fixtures and documented as
   unreachable from any state the ledger can produce or load.

## 3. Legacy sub-unit load behavior (#560 change) and the consistent-snapshot requirement

Since #560, `loadState`/`Restore` convert legacy float balances to integer units
and refuse the whole snapshot when a balance is negative, non-finite, or
quantizes to zero (below half a base unit at the asset's decimals). The refusal
is all-or-nothing: a dust account beside a valid balance rejects the entire
state rather than dropping the dust account, which would break
`sum(balances) == total_supply`. `Restore` leaves the live ledger and both raw
files byte-identical on rejection, including the idempotency index and nonce
high-water, and a retry of a pre-restore keyed transaction still returns the
original transaction without moving value.

Operator requirement: use a consistent Backup/Restore snapshot — a backup from
the same ledger build and asset configuration, with balances summing exactly to
`total_supply`, ideally schema-2 units-based. A snapshot with different
precision, mixed legacy/units fields, or a different asset can quantize (last
digit) or refuse (sub-unit dust). Legacy float balances are quantized to the
asset's decimals at load; for example `1.0000004` loads as exactly `1000000`
units and the `4e-7` fraction is dropped. That is current behavior, captured by
a test and documented here as such, not a recommendation; units-based snapshots
remove this quantization class.

The six-decimal boundary is pinned: `1e-6` is exactly one base unit and loads;
`1e-7` quantizes to zero and refuses with
`balance for account %q cannot be represented in %s units` wrapping the
conversion error.

## 4. Residual gaps / what is not covered

- The controls fuzz does not combine controls with concurrent `Restore`/commit
  races; the existing concurrency and restore-atomicity tests (#574) cover that
  surface separately.
- The cryptographic fuzz uses ECDSA P-256 + Ed25519 fixtures (the classical
  labels the ledger accepts). ML-DSA parameter-set coverage lives in
  `migration_signatures_mldsa_coverage_test.go` and is not re-run here.
- The float64 amount API cannot express arbitrary unit counts within roughly
  500–1000 units of 2^63 (the ULP near 9.2e12 tokens is about 0.00098 tokens,
  i.e. ~980 base units). Exact-ceiling cases are therefore built as a
  near-ceiling bulk mint/transfer/migrate plus an exact remainder fill, as the
  existing #560 test does; a single exact-`maxInt64`-unit burn or migration
  through the amount API is not expressible.
- Max-supply-on-load depends on the snapshot declaring the cap (section 2,
  residual 2); there is no retroactive enforcement.
- Negative `MaxSupplyUnits` is rejected as invalid policy on
  load/Restore/SetAssetPolicy; zero remains the unbounded sentinel.

## 5. Running the new coverage

```bash
go test ./internal/token/ -run 'TestControls|FuzzLedgerControlledSequence|FuzzMigrateWithDualSignatureCryptographic|FuzzLoadMaxSupplyInvariants' -count=1
go test ./internal/token/ -run '^FuzzLedgerControlledSequence$' -fuzz '^FuzzLedgerControlledSequence$' -fuzztime 60s
go test ./internal/token/ -run '^FuzzMigrateWithDualSignatureCryptographic$' -fuzz '^FuzzMigrateWithDualSignatureCryptographic$' -fuzztime 60s
go test ./internal/token/ -run '^FuzzLoadMaxSupplyInvariants$' -fuzz '^FuzzLoadMaxSupplyInvariants$' -fuzztime 60s
gofmt -l internal/token/ && go vet ./internal/token/
```

All three fuzz targets were also run for 60 seconds each with no failures.