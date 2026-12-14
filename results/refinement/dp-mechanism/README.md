# DP mechanism bridge: Lean Gaussian mechanism ↔ Go `dpmechanism` (matrix row 50)

Re-executable evidence package for `proofs/LeanFormalization/GaussianMechanism.lean`
against `internal/dpmechanism`.

**What this package establishes.** The Go Gaussian mechanism
(`dpmechanism.NewGaussian` → `Gaussian.RDP` / `Gaussian.NoiseMultiplier`) is
pinned, on four fixed inputs, to the exact rationals the Lean expression
produces. The Lean expression is `leanRDP Delta sigma alpha = alpha·Delta²/(2·sigma²)`
(the RDP guarantee `D_alpha(M(x) || M(x')) <= alpha·Delta²/(2·sigma²)` for
adjacent inputs) and `leanNoiseMultiplier Delta sigma = sigma/Delta`. The four
pinned rows are:

| sensitivity Δ | sigma σ | alpha α | rdp = αΔ²/(2σ²) | noise multiplier = σ/Δ |
|---|---|---|---|---|
| `1` | `1` | `10` | `5` | `1` |
| `3` | `2` | `2` | `9/4` | `2/3` |
| `2` | `4` | `4` | `1/2` | `2` |
| `1` | `2` | `8` | `1` | `2` |

The comparison is **exact**: every float64 the mechanism returns is converted to
the *exact* rational value of that float with `new(big.Rat).SetFloat64(x)`
(`RatString()`), and the two sides are compared as exact rationals — no
floating-point tolerance. The `rdp` column is a dyadic rational on all four rows
and matches the Lean rational character-for-character. The `sigma/Delta` column
is carried through Go as a float64, so on row `(3,2,2)` it is the exact rational
of the float64 nearest `2/3` (`6004799503160661/9007199254740992`, since `2/3`
is not dyadic); `run.sh` step 4 accepts that as agreement, still by exact
rational equality, not by a tolerance. This is exactly the semantics of
`internal/dpmechanism/lean_correspondence_test.go`.

This is a **PINNED EMPIRICAL CORRESPONDENCE**, and NOT a machine-checked
cross-language equality: Lean cannot invoke Go (and Go cannot invoke Lean), so
the link between the kernel-checked theorem and the running program is a set of
pinned inputs and expected outputs that both sides must reproduce. If either
side's formula drifts, the pins fail. The Lean counterpart is
`LeanFormalization.GaussianMechanism` (`proofs/LeanFormalization/GaussianMechanism.lean`,
traceability-matrix **row 50**); the declarations this corresponds to are
`gaussianMechanism_rdp` (the adjacent-input RDP bound) and
`gaussianRDPBound_measure_general` (the exact divergence of two normals with
equal variance and arbitrary means, from which the bound follows).

**What it does not establish.** No machine-checked cross-language equality — the
correspondence is empirical, as above. And, importantly, only the *mechanism
formula* is pinned: the Go **pipeline** is NOT refined. The L2 clipping, the
Box–Muller sampler over `crypto/rand`, and the concurrency-serialized privacy
budget check are unmodelled, so `internal/dpmechanism` remains an
**acknowledged open gap** in the refinement-coverage manifest
(`scripts/ci/check_refinement_coverage.py`, `ACKNOWLEDGED_OPEN_GAPS["internal/dpmechanism/"]`):
its mechanism layer is formalized (row 50) while its Go pipeline is not. The
mechanism-level pin here does not narrow that gap.

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: `NewGaussian(Δ, σ, 1e-5)`, `RDP(α)`, `NoiseMultiplier()` on the four pinned rows, as exact rationals |
| `expected/go_output.json` | Pinned Go output (sha256 `4d1d0514…8cc3`) |
| `Lean/Bridge.lean` | Lean bridge: `leanRDP`/`leanNoiseMultiplier` over `ℚ`, one line per pinned row |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `858a6d51…164d`) |
| `run.sh` | Re-runs steps 1–4 and diffs against the pins; step 4 cross-checks Go vs Lean |

## Pinned Go results

| row (Δ, σ, α) | rdp | noise_multiplier |
|---|---|---|
| (1, 1, 10) | `5` | `1` |
| (3, 2, 2) | `9/4` | `6004799503160661/9007199254740992` (= float64 `2/3`) |
| (2, 4, 4) | `1/2` | `2` |
| (1, 2, 8) | `1` | `2` |

## Verification (actual, this session)

```
$ go test ./internal/dpmechanism \
    -run 'TestGaussianRDPMatchesLeanMechanismBound|TestGaussianNoiseMultiplierMatchesLeanRows|TestGaussianRDPRejectsVarianceForSigma' -count=1
ok  …/internal/dpmechanism  …

$ go run ./results/refinement/dp-mechanism/cmd | diff -u results/refinement/dp-mechanism/expected/go_output.json -
(no diff)

$ python3 - …/go_output.json …/lean_output.txt   # run.sh step 4
cross-check OK: 4/4 rows agree between go_output.json and lean_output.txt
(rdp exact; noise_multiplier exact up to the float64 transport of sigma/Delta)
```

Step 3 (`cd proofs && lake env lean …/Lean/Bridge.lean`, diffed against
`expected/lean_output.txt`) requires Lean 4 with Mathlib built; it was **not**
re-run in this bare worktree, which has no `proofs/.lake`. That is expected and
is not a failure of the package — the Lean output was pinned by the parent from
the built `proofs/` tree.

## Run it

```
bash results/refinement/dp-mechanism/run.sh
```

Requirements: Go, Python 3 (`fractions`), and Lean 4 with Mathlib built for
step 3. Warm cache: seconds.

## Limits

* **Float64 transport**: `NoiseMultiplier` and `RDP` return `float64`; the pin is
  the exact rational value of that float, not the mathematical real. On the four
  rows the only non-dyadic value is `sigma/Delta = 2/3`, pinned as its nearest
  float64 (`6004799503160661/9007199254740992`). `SetFloat64` returns nil only
  for non-finite inputs, so the pin covers only finite floats; NaN/±Inf are not
  represented in `ℚ` at all.
* **Encoding window**: the pins are four fixed `(Δ, σ, α)` triples; the Lean
  bridge is generic over `ℚ`, but only these four rows are pinned here.
* **Mechanism, not pipeline**: clipping, sampling, and the budget check are out
  of scope, as stated above.
* **Not proved**: any statement about a real DP deployment, the sensitivity of
  any concrete query, or that the float64 formula equals the real-valued
  guarantee.
