# RDP accountant ledger: Lean refinement ↔ Go `RDPAccountant` (matrix row 13)

Re-executable evidence package for `proofs/Refinement/RDPAccountant.lean`
(+ `RDPLogBound.lean`) against `internal/rdp_accountant.go`.

**What this package establishes.** Go's additive ledger (`RecordStepRat` /
`RecordShardStepRat`, `*big.Rat`) is the same exact-rational left fold as
Lean's `composeRDP`/`rdpAccountant` (`ℚ`). Four pinned vectors — the flat
4-step list, the same list split across two shards, a Gaussian step at
`alpha = 10, sigma = 2`, and the empty ledger — are equal *exactly*, not
approximately. The shard split is an empirical check of the fact
`accountant_impl_append` proves: grouping does not change the total.

The package also pins the gap the Lean file documents: Go's `CheckBudget`
does **not** compare the raw ledger to `MaxBudget`. It compares the
converted value `ε_rdp + log(1/δ)/(α-1)`. With raw `13/25 = 0.52` and a
`0.6` budget, the raw ledger is under budget but `CheckBudget` fails, because
the conversion term is `log(100000)/9 ≈ 1.279214`. `rdp_budget_conversion_shift`
formalizes exactly that equivalence (bounded converted ⟺ bounded raw by
`budget - log(1/δ)/(α-1)`).

**What it does not establish.** No machine-checked cross-language equality:
Lean cannot invoke Go. The `(ε, δ)` conversion uses `Real.log`, which is
noncomputable, so Lean states the shift theorem and does **not** numerically
evaluate the conversion; Go's converted epsilon is printed at float64
precision and is not part of the exact rational pin. The integer/rational
additive ledger is a surrogate for a measure-theoretic accountant (row 2 of
the traceability matrix); adaptive composition is out of scope here.

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: flat, shard-split, Gaussian, empty, and budget-gap ledgers |
| `expected/go_output.json` | Pinned Go output (sha256 `3fa758a7…f558`) |
| `Lean/Bridge.lean` | Kernel-checked rational pins + theorem references + axiom provenance |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `c891043a…d3f8`) |
| `run.sh` | Re-runs everything and diffs against the pins |

## Pinned Go results

| case | total | shards | converted ε | CheckBudget |
|---|---|---|---|---|
| flat 4 steps | `13/25` | — | 1.799214 | ok |
| shard split | `13/25` | a=`1/4`, b=`27/100` | 1.799214 | ok |
| Gaussian σ=2 | `5/4` | — | 2.529214 | ok |
| empty | `0` | — | 0 | ok |
| budget 0.6 | `13/25` | — | 1.799214 | **exceeded** (raw 0.52 < 0.6) |
| `CanRecordRDP(0.0)` on the 0.6-budget account | — | — | projected 1.799214 | not allowed |

## Verification (actual, this session)

```
$ go test ./test -run 'TestRDPAccountantLeanCorrespondence' -count=1
ok   …/test  0.169s
$ bash results/refinement/rdp-accountant/run.sh
… go_output.json matches (sha256 3fa758a7…f558)
… Build completed successfully (N jobs).
… lean_output.txt matches
PASS: RDP accountant bridge reproducible
```

`Lean/Bridge.lean` re-derives the pinned rationals **in the kernel** with
`norm_num` (`composeRDP [1/10,3/20,7/100,1/5] = 13/25`, shard values
`1/4` and `27/100`, the appended total, and `10/(2·2²) = 5/4`) and prints
axiom provenance for 5 declarations, all
`[propext, Classical.choice, Quot.sound]`.

## Run it

```
bash results/refinement/rdp-accountant/run.sh
```

Requirements: Go, Lean 4.30.0-rc2 with Mathlib built. Warm cache: seconds.

## Limits

* **Encoding window**: the pins are small rational lists (≤ 4 steps) and one
  Gaussian step; the Lean statements are generic over `List ℚ` but only these
  concrete lists are kernel-checked here.
* **Non-NaN**: Go rejects non-finite/negative increments before they reach
  the ledger; the Lean theorems assume `0 ≤ e` for the monotonicity
  statement (`h_nonneg`). NaN/Inf are not represented in `ℚ` at all, so the
  correspondence covers only finite inputs.
* **Model assumptions**: the additive ledger is a surrogate for
  measure-theoretic RDP composition; `(α, δ)` conversion is a rational
  bracket/formula, not an exact-equality proof; `Real.log` is noncomputable.
* **Not proved**: that Go's `CheckBudget` is sound as a DP guarantee, that
  the float64 conversion is the exact mathematical conversion (it is
  `ratFromFloat64` of a float64 `log`), adaptive composition, or any
  statement about a real DP deployment.