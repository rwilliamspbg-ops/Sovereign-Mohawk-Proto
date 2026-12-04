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
| 1 | `SchnorrDLHard` is inconsistent / vacuous | Confirmed (counterexample machine-checked in Lean) | **Fixed** — the claim is now the probability-bounded model `ProbabilityBoundedDLHardness`; #485 migrated the capstone theorems; legacy `SchnorrDLHard` remains only as a machine-checked unsatisfiable control. |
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

1. **`SchnorrDLHard`** is refuted by `fun x => some x` at `pk = 0`; the
   refutation was machine-checked with the pinned Lean compiler. It makes
   `success_card_le_of_dl_hard`, `successProbability_le_of_dl_hard`,
   `ufcma_security_of_dl_hard`, and the capstone `ed25519_ufcma_security`
   vacuous; all four have since been migrated to the probability-bounded model,
   and `SchnorrDLHard` remains only as a machine-checked unsatisfiable control. The combinatorial forking/pigeonhole result (`fork_recovers_key`)
   is genuine; only the hardness wrapper collapses. Rows 25/31/32/33 of
   `proofs/FORMAL_TRACEABILITY_MATRIX.md` must be read as results under a
   *failed* premise, not as an unconditional UF-CMA proof. **Changing `def` to
   `axiom` is not a fix** — it hides the contradiction while leaving the
   security claim just as unsupported. Follow-up (issue #468) adds
   `schnorrDLHard_unsat` as a machine-checked negative control so the vacuity
   cannot be overlooked. A real fix needs distinct scalar/group
   representations, sampled keys, resource-bounded adversaries, and a
   quantified success bound. A replacement model exists in
   `proofs/LeanFormalization/ProbabilityBoundedDLHardness.lean`, with a proved
   `1/N + ε` reduction and a non-vacuity witness; the legacy four consumers
   have been migrated (#485), so `SchnorrDLHard` remains only as a
   machine-checked unsatisfiable control.

2. **`affineScalarMulImpl`** inspects exactly 256 bits, so `0` and `2^256` are
   indistinguishable to it, while `Ed25519GroupLaws.injective` quantifies over
   all naturals modulo `L`. Since `L` is odd it cannot divide `2^256`; a
   machine-checked probe establishes `IsEmpty (Ed25519GroupLaws affineBase)`.
   The bundle is *uninhabited*, not merely unproved, so every theorem taking
   `hlaws : Ed25519GroupLaws ...` has an impossible premise. The repo docs
   partly disclose this (the group law is marked open), but the conditional
   security claims still have no satisfiable premise. A moderate consistency
   patch restricts `injective` to canonical exponents in `[0, L)`; the single
   call site now reduces both exponents mod `L` via `congMul` first. That patch
   is applied in the follow-up to this review (issue #469). A further model
   (`proofs/LeanFormalization/CanonicalGroupLaws.lean`) restates all four laws on
   canonical exponents and proves them for a concrete finite model, so the
   assumptions are not vacuous. That discharge is the substance of
   track 2 of issue #469 and is now closed by
   `proofs/LeanFormalization/AffinePointGroupLaws.lean` (concrete
   `affineAdd` proved associative on the on-curve domain by transporting
   field-level `edAddField_associative_of_complete`). Both tracks of issue #469
   have machine-checked resolution.

3. **`pqcUnforgeable`** quantifies over all adversary records while ignoring
   the signing oracle (`ufCmaWins` binds it as `_oracle`); with `queries := []`
   any accepted signature wins. Machine-checked consequence:
   `pqcUnforgeable pqc oracle h` implies `forall m s, pqc.verify m s = false`
   — the predicate is satisfiable only by reject-all verifiers. Consumers that
   genuinely use the hypothesis degenerate:
   `pqc_unforgeable_no_valid_sig_for_unqueried`,
   `pqc_hardness_blocks_unwitnessed_acceptance`,
   `pqc_hardness_blocks_unwitnessed_post_epoch_accept`,
   `pqc_hardness_blocks_unwitnessed_hijack_safety`, and the plug-in
   `Ed25519_uf_cma`. Follow-up (issue #470) adds
   `pqcUnforgeable_forces_reject_all` as a machine-checked negative control.
   A replacement model exists in `proofs/LeanFormalization/UFCMAGame.lean`:
   the trace is generated by the oracle, completeness is explicit, and UFCMA
   bounds an exact rational forgery probability over adversary tapes. The
   legacy Theorem7/8 consumers have not been migrated, so the original
   predicate remains unchanged.

4. **`FloatOrderLaws.le_antisymm`** treats mutual `≤` as propositional equality,
   which conflates `+0.0` and `-0.0` (their reciprocals are `+∞` and `-∞`), so
   the docstring's claim that these are "exactly the facts" of IEEE-754 is
   false. More seriously, a machine-checked probe shows `FloatTestbedBridge`
   is **uninhabited**: its `lt_iff : ∀ a b : Float, a < b ↔ sem a < sem b`
   and `score0 = 5` / `score1 = 2` force `sem NaN` to equal both scores, hence
   `5 = 2`. The three conditional Float↔Real theorems
   (`neighborScoreFloat_four_score_eq_real`, `..._argmin_eq`,
   `..._argmins_agree`) are therefore vacuous. The fix requires restricting
   `lt_iff` to the four finite test scores (or dropping the bridge), excluding
   signed zeros from `le_antisymm`, and scoping the docstring to non-negative
   finite scores. Follow-up (issue #471) restricts `lt_iff` to the four scores,
   adds a machine-checked uninhabitedness negative control for the old
   unrestricted bridge, and corrects the overclaiming docstring. `le_antisymm`
   is still stated for all non-NaN values: call sites only feed non-negative
   squared-distance scores (so `+0.0`, never `-0.0`), which limits concrete
   exploit but does not make the law a valid IEEE-754 fact; that part remains
   open. `float_signed_zero_mutual_le` and `float_signed_zero_distinct_bits`
   now machine-check why the domain restriction is load-bearing. A further
   control (`old_le_antisymm_refuted` in
   `proofs/Refinement/SignedZeroFix.lean`) proves the original
   `FloatOrderLaws` bundle is uninhabited, so theorems citing it are vacuous;
   a restricted bundle with a migrated `IsMinIdx_unique` is supplied.
   `MultiKrum.lean` now uses the restricted law in place, with
   `NonNegFiniteFloat`/`NonNegFiniteList` threaded through `IsMinIdx_unique`
   and the two top-level Multi-Krum theorems.

5. **The descent hypothesis** conditions on the same full σ-algebra as the
   measure, forcing `g = ∇f(θ)` almost surely; the stated `±1` gradient is a
   counterexample. `multikrum_convergence_ae` remains a valid *abstract*
   almost-sure convergence theorem, but the step from the concrete stochastic
   update to its recurrence is not supplied. `docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`
   already records the related selection-bias gap. The fix requires separating
   the ambient and history σ-algebras and deriving the recurrence at `F_t`. The
   theorem's docstring now states this scope explicitly, and
   `full_info_unbias_forces_gradient` machine-checks that ambient conditioning
   plus `hunbias` forces `g = grad(θ)` a.e. **RESOLVED (issue #472):**
   `descent_inequality_derived` was restated over a filtration `f : Filtration n m`
   with `condExp (f t) μ` in place of `condExp m μ` (see
   `LeanFormalization/DescentInequalityFiltered.lean`), requiring `f t ≤ m` and
   reusing `ConditionalGradientModel.condExp`. The restated theorem forwards to
   the ambient `descent_inequality_derived_ambient` (specialization, `m := f t`).
   Deliverable 2 supplies the concrete noise-model derivation
   (`descent_inequality_concrete_noise`: `ConcreteNoiseModel` with
   unbiased-under-`f t` + bounded conditional second moment, deriving the
   one-step recurrence). Deliverable 3 keeps the negative control
   (`full_info_unbias_forces_gradient`). `MultiKrumConvergence.lean` now
   forwards to the ambient theorem (`descent_inequality_derived_ambient`).

12. **Rényi divergence at `α = 1`** used `D_KL(p‖q)` while the `α > 1` branch
    tends to `D_KL(q‖p)` (0.143841 vs 0.130812 on the documented example), and
    the `α < 1` branch could be negative for normalized distributions. Fixed
    in the follow-up (issue #473): one formula now serves every `α ≠ 1`, the
    `α = 1` branch is `∑ q log(q/p)` matching the proven right-hand limit, and
    `RenyiDivergence_at_one_eq_kl` pins it. `data_processing_inequality_KL` now
    assumes both distributions normalized and uses direct (unswapped) limits.
    Closed: `RenyiDivergence_limit_KL_left` mirrors the derivative argument for
    `α → 1⁻` and `RenyiDivergence_continuousAt_one` combines both sides with the
    branch value, so continuity at 1 is machine-checked.

Items 1–5 are tracked here rather than silently closed: resolving any of them
is a new model-design task, not a patch to an implementation detail.
