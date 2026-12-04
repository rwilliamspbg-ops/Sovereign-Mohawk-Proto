# Multi-Krum selection: Lean refinement ↔ Go `MultiKrumSelect` (matrix row 12)

Re-executable evidence package for the Multi-Krum refinement:
`proofs/Refinement/MultiKrum.lean` (with `Specification/System.lean` and
`LeanFormalization/KrumSelection.lean`) against `internal/multikrum.go`.

**What this package establishes.** On a finite testbed, the Lean ℝ-valued
Krum score equals the sum of the `k` smallest squared distances
(`krumScore_eq_sum_k_nearest`), the `m = 1` general-selection path agrees
with the single-candidate selector exactly under an explicit `FloatOrderLaws`
assumption, and Go's derived neighbor count `n - f - 2` satisfies Go's
`n > 2f + 2` precondition without tripping Lean's clamp. Go's *selection
indices and gradients* on six pinned inputs match the values the repo's own
tests hardcode from the Lean `#eval`.

**What it does not establish.** It is not a machine-checked cross-language
equality: Lean cannot invoke Go. Float comparison and arithmetic are opaque
`@[extern]` primitives with no `Float → ℝ` coercion in this Mathlib, so the
selection agreement on `Float` inputs is exercised, not proved. The only
trust boundary in the Lean half is the explicit `FloatOrderLaws` structure
(non-NaN order laws; `le_antisymm` restricted to non-negative values because
`+0.0`/`-0.0` are distinct bits).

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: runs the real `MultiKrumSelect` on 7 pinned vectors + 3 envelope cases, prints JSON |
| `expected/go_output.json` | Pinned Go output (sha256 `103404bc…e5b8`) |
| `Lean/Bridge.lean` | Lean theorem references, kernel-checked ℝ testbed facts, axiom provenance |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `45dfe155…c516`) |
| `run.sh` | Re-runs everything and diffs against the pins |

## Pinned Go results

| # | n, f, m | selected | note |
|---|---|---|---|
| 1 | 5, 1, 1 | `[0]` | honest cluster vs. two far Byzantine |
| 2 | 7, 2, 1 | `[0]` | 4 honest, 3 outliers |
| 3 | 4, 0, 1 | `[3]` | all honest |
| 4 | 3, 0, 1 | `[0]` | exact 3-way score tie (1,1,1) → lowest index wins |
| 5 | 7, 1, 2 | `[0, 3]` | general m |
| 6 | 6, 1, 3 | `[0, 3, 1]` | general m |
| 7 | 6, 0, 4 | `[2, 3, 1, 4]` | all honest, general m |

Envelope cases: `n=4, f=1` is rejected with
`multi-krum requires n > 2f+2 (n=4 f=1)`; `m=99` on n=7, f=1 returns
**6** entries (the `m ≤ n-f` safety cap, not 7); `m=0` defaults to
`n-f-2 = 4`.

## Verification (actual, this session)

```
$ go test ./internal -run 'TestMultiKrumLeanCorrespondence' -count=1
ok   …/internal  0.174s
$ go test ./internal -run 'TestMultiKrumSelect_Differential' -count=1
ok   …/internal  0.194s          # 2000 randomized configs + tie-heavy
$ bash results/refinement/multikrum/run.sh
… go_output.json matches (sha256 103404bc…e5b8)
… Build completed successfully (N jobs).
… lean_output.txt matches
PASS: Multi-Krum bridge reproducible
```

`Lean/Bridge.lean` adds one packaged theorem (`pinned_testbed_scores`: the
ℝ scores on `[0,1,2,3]`, `k=2`, are `5,2,2,5`) and `#print`s axiom
provenance for 8 declarations; every one depends only on
`[propext, Classical.choice, Quot.sound]` — no `sorryAx`, no
`Lean.ofReduceBool`.

## Run it

```
bash results/refinement/multikrum/run.sh
```

Requirements: Go (module toolchain, `go.mod` at repo root), Lean 4.30.0-rc2
with Mathlib built (`proofs/.lake` present; a cold Mathlib build is ~minutes,
the repo ships built oleans). Runtime with a warm Lean cache: seconds.

## Limits

* **Encoding window**: finite integer-grid gradients, `n` up to 7 in the
  pins; the differential test uses 2000 configs at integer-grid values so
  squared distances are exactly representable (float association would
  otherwise make comparison rounding-sensitive).
* **Non-NaN**: `FloatOrderLaws` is stated for non-NaN values and applied
  only to sums of squared distances; `NaN` is excluded by hypothesis, not
  handled. Signed zeros are handled by restricting `le_antisymm` to
  non-negative values (see `SignedZeroFix`).
* **Model assumptions**: `FloatOrderLaws` (explicit argument), the
  clustering/separation model for the *safety* theorems (row 19/42), and
  the stated `k = n - f - 2` mapping. Nothing here assumes the runtime
  cluster actually satisfies the separation model.
* **Not proved**: any statement about the deployed binary, arbitrary
  Byzantine placement, non-IID data, or the `m > 1` path at `m > n-f`
  beyond the cap that is pinned in Go. The `m>1` Lean theorem is an `m=1`
  statement; the general-`m` Lean selection is the repo's
  `multiKrumSelectManyImpl`, whose `m=1` agreement is the proved fact.