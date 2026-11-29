# Response to `preliminary-findings.pdf`

Reviewed against current `HEAD` (`d9db9ea17`). The PDF is a preliminary quick
AI analysis against `18b08ff`; every finding was independently re-verified
against the current tree before any change was made. Seven commits landed
between the reviewed revision and `HEAD`; none touched the Lean files at
issue, and only documentation touched Multi-Krum, so the findings were still
present verbatim.

This is a tracking document, not a claim that the unresolved items are benign.
Where a finding is confirmed and not fixed, the theorem that depends on it
must **not** be cited as an unconditional security or convergence result.

## Disposition at a glance

| # | Finding | Verified status | Disposition |
|---|---------|-----------------|-------------|
| 1 | `SchnorrDLHard` is inconsistent / vacuous | Confirmed (counterexample machine-checked in Lean) | **Not fixed** — requires a new adversary/key model; see below |
| 2 | Fixed-width scalar mul contradicts `Ed25519GroupLaws.injective` | Confirmed | **Not fixed** — requires arbitrary-width scalar mul or reduction mod L; see below |
| 3 | `pqcUnforgeable` implies reject-all verifiers | Confirmed | **Not fixed** — requires an oracle-generated query history |
| 4 | `FloatOrderLaws` / Real bridge conflict with IEEE 754 | Confirmed (both parts) | **Not fixed** — requires domain restriction / tie-vs-equality split |
| 5 | Descent conditions imposed on the full information space | Confirmed | **Not fixed** — requires a separate history σ-algebra and a concrete derivation |
| 6 | Invalid privacy costs silently become zero | Confirmed (live Go repro) | **Fixed** — validation at every accountant/config entry point |
| 7 | Aggregation reports ≥ 80 active nodes | Confirmed (live Go repro) | **Fixed** — observed count reported; modeled floor explicit and separate |
| 8 | Correlated-dropout bound understates perfect correlation | Confirmed (~10⁸× at p=0.1, r=10, ρ=1) | **Fixed** — two-regime model in Go and Lean |
| 9 | Allowed Multi-Krum `m` can disable filtering | Confirmed | **Fixed** — cap `m ≤ n-f` in runtime and differential transcription |
| 10 | Placeholder checker explicitly allows `sorry` | Confirmed (live fixture reproduced) | **Fixed** — checker fails on `sorry` and is wired into the required gate |
| 11 | SHA-512 padding uses saturating Nat subtraction | Confirmed (112 B → 129 B, not 256 B) | **Fixed** — formula corrected + regression theorem |
| 12 | Rényi divergence boundary branch disagrees with its limit | Confirmed (α=1 value 0.143841 vs limit 0.130812) | **Not fixed** — low impact; scope documented below |

## Fixed items — what changed and how it was verified

- **F6** — `internal/rdp_accountant.go`, `internal/dp_config.go`: reject
  non-finite/non-positive `sigma`, non-finite or negative computed costs,
  negative rational increments in both ledgers, and invalid `(α, δ)`
  conversion parameters (fail closed). `envFloat` rejects `NaN`/`±Inf` strings.
  Regression: `test/review_findings_regression_test.go::TestReviewF6_*`; the
  shard fuzz test was updated to the new "no refunds" contract.
- **F7** — `internal/aggregator.go`: `BatchProcessingResult.ActiveNodes` is the
  observed participation count. The small-deployment liveness floor is the
  named `DefaultMinLivenessNodes` (overridable via
  `BatchProcessingOptions.MinLivenessNodes`) and is exposed separately as
  `LivenessNodes`. Regression: `TestReviewF7_ActiveNodesAreObserved`.
- **F8** — `internal/straggler_resilience.go`,
  `proofs/LeanFormalization/Theorem4StragglerResilience.lean`,
  `proofs/Refinement/Straggler.lean`: the bound is now
  `ρ·p + (1-ρ)·p^r`. At `ρ=1` it equals the marginal `p`, which is the valid
  upper bound under arbitrary dependence; the old `r·p^r` was an algebraic
  surrogate, not a probability bound. Added Lean theorems
  `correlated_le_marginal` and `correlated_perfect_is_marginal`.
- **F9** — `internal/multikrum.go`: `m` is capped at `n-f`, so a caller cannot
  select every candidate and retain all Byzantine updates. The differential
  transcription and property tests were updated to the new cap.
  Regression: `TestReviewF9_CallerCannotDisableFiltering`.
- **F10** — `scripts/ci/check_no_unsafe_placeholders.py`: `sorry` is now a
  violation (it compiles to `sorryAx`); the checker was added to
  `.github/actions/lean-build-and-lint/action.yml`, which is the shared gate
  used by the required `full-validation-pr-gate.yml`. Regression:
  `tests/scripts/ci/test_no_unsafe_placeholders.py` — a `False := by sorry`
  fixture now exits 1 (previously 0).
- **F11** — `proofs/LeanFormalization/SHA512.lean`: the zero-byte count is
  `(112 + 128 - (msg'.length % 128)) % 128`, so the block allowance is added
  before Nat subtraction. Added `sha512Pad_112_bytes` as a `native_decide`
  regression (112-byte message pads to 256 bytes, not 129).

Verification actually run: `go test ./... -count=1` (all packages pass);
`lake build LeanFormalization Specification Refinement` (8390 jobs, success);
`lint_formal_proof_claims.py --repo-root .` and `check_claim_counts.py`
(both pass); `tests/scripts/ci/test_no_unsafe_placeholders.py` (all pass).
`make verify-formal-proofs` is exactly the Lean build plus the claim lint.

## Confirmed but not fixed — why, and what must not be claimed

These are model-level defects. A small local edit would either hide the
problem or replace one unsound assumption with another, so they are recorded
as open items rather than papered over.

1. **`SchnorrDLHard`** is refuted by `fun x => some x` at `pk = 0`, so every
   conclusion derived from it — including `ed25519_ufcma_security` — is
   vacuous. The combinatorial forking and second-moment algebra remain useful,
   but rows 25/31/32/33 of `proofs/FORMAL_TRACEABILITY_MATRIX.md` must be read
   as results under a *failed* premise, not as an unconditional UF-CMA proof.
   A real fix needs distinct scalar/group representations, sampled keys,
   probabilistic adversaries with bounded resources, and a quantified success
   bound.

2. **`affineScalarMulImpl`** inspects exactly 256 bits, so `0` and `2^256` are
   indistinguishable to it, while `Ed25519GroupLaws.injective` quantifies over
   all naturals modulo `L`. No concrete instance of that bundle exists, so the
   curve-to-exponent bridge has no valid concrete instantiation. The fix is to
   implement arbitrary-width scalar multiplication or to reduce modulo `L`
   and prove correspondence — including for intermediate terms like `r + ha`.

3. **`pqcUnforgeable`** quantifies over all adversary records while ignoring
   the signing oracle; with an empty query list any accepted signature wins.
   It therefore entails that every verifier rejects every signature. The
   migration proof does not establish UF-CMA. The query history must be
   generated by an actual interaction with the signing oracle and the security
   statement made probabilistic.

4. **`FloatOrderLaws.le_antisymm`** treats mutual `≤` as propositional equality,
   which conflates `+0.0` and `-0.0` (their reciprocals are `+∞` and `-∞`); the
   Real-valued `lt_iff` bridge has no coherent image for `NaN`, which would be
   assigned a real equal to both score 5 and score 2. The fix requires a
   restricted, non-NaN domain, a separate notion of numerical tie, and
   explicit nonfinite handling. The testbed only needs order facts for its
   finite test scores, so scoping the hypotheses is the minimal sound path.

5. **The descent hypothesis** conditions on the same full σ-algebra as the
   measure, forcing `g = ∇f(θ)` almost surely; the stated `±1` gradient is a
   counterexample. `multikrum_convergence_ae` remains a valid *abstract*
   almost-sure convergence theorem, but the step from the concrete stochastic
   update to its recurrence is not supplied. `docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`
   already records the related selection-bias gap. The fix requires separating
   the ambient and history σ-algebras and deriving the recurrence at `F_t`.

12. **Rényi divergence at `α = 1`** is assigned `D_KL(p‖q)` while the `α > 1`
    branch uses the opposite orientation and has a different right-hand limit
    (0.143841 vs 0.130812 on the documented example). All principal RDP
    composition results and the runtime (`α = 10`) use `α > 1`, so those
    results are unaffected. Correcting the boundary branch would require
    re-checking the limit theorem and is deferred as low impact.

Items 1–5 are tracked here rather than silently closed: resolving any of them
is a new model-design task, not a patch to an implementation detail.
