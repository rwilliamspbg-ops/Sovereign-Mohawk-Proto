# Formal-Verification Gap Audit and Roadmap to Full Coverage

**Date:** 2026-12-17
**Tree audited:** `main` @ `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27` (HEAD)
**Scope:** every formal-verification claim surface in the repository — the Lean development
under `proofs/`, the traceability matrix, the generated claim boundary, the CI gates that
enforce them, and the Go runtime surfaces the claims are about.
**Method:** the tree was built, every formal gate was run, an independent `#print axioms`
audit was executed against the compiled `.olean` cache, and every matrix row's Status was
read against the declaration it cites. Findings marked **[verified]** were produced by a
command whose output is quoted; findings marked **[read]** come from reading the artifact
without executing it. Nothing here is inferred from the repo's own prose.

This document is a working artifact, not a claim surface. It is tracked in git on
`main` at commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27`; its status updates are
historical records of what changed when, not a claim surface, and nothing in it
should be read as current.

**Committed:** `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27` (recorded 2026-12-17)

> **Status update (2026-12-13, same day).** The Phase 0 batch from §6 was executed on branch
> `phase0-formal-gate-integrity`. Findings closed by that change:
>
> | ID | Finding | Resolution |
> |---|---|---|
> | G-1 | `native_decide`/`Lean.ofReduceBool` trust invisible to every gate | `scripts/ci/check_native_decide_trust.py` added, wired into the shared `lean-build-and-lint` composite action and both Makefile aggregate targets. It rejects `native_decide` outside a per-file allowlist **and** runs `#print axioms` over all 612 symbols the matrix cites: 542 resolve, 0 un-allowlisted declarations carry the trust. |
> | G-2 | (refuted — the `sorry` gate exists and fails on `sorry`; see §8) | no change needed; the stale skill note was corrected |
> | G-3 | three Lean sources outside every gate | `AffinePointGroupLaws.lean` and `DescentInequalityFiltered.lean` quarantined (both **fail to compile**: ten API-mismatch errors; an unterminated comment). `Ed25519Test.lean` converted to an assertion-bearing `main` runner with a negative control. |
> | G-4 | dangling `DescentInequalityFull.descent_inequality_derived` citations | three docstrings, the matrix Notes and the gap-closure plan now name `descent_inequality_derived_ambient` |
> | G-5 | 54 in-source `#print axioms` lines | removed; replaced by the generated probe in G-1 |
> | G-6 | row 7 Status outside the taxonomy | `Verified` -> `empirically_verified_integration`, with a `CLAIM_TRANSITIONS.md` entry |
> | G-7 | the generated boundary doc is unchecked | `generate_formal_claim_boundary.py --check` wired into the required `full-validation-fast` job and the Makefile |
> | new | `--check` **failed on unmodified `main`** (the doc was hand-edited; the generator kept pre-#496 ZK figures) | generator's `EVIDENCE_ARTIFACTS` updated to the current artifacts, so the check passes and the seeded-circuit evidence is preserved with its measured figures |
> | new | matrix row 15 cited two "machine-checked" counterexamples that do not exist | replaced with four real `decide` witnesses of the guards (`transferSpec_absent_receiver_creates_account`, `..._conserves`, `transferSpec_insufficient_balance_guard`, `transferSpec_insufficient_balance_noop`) |
> | new | `naiveQ3`, cited by row 36, was `private` and therefore unprobeable | made public |
>
> Still open from this audit: the whole of §3.2 (cryptography: Groth16/AGM adoption and the
> QAP encoding, the Ed25519 curve group law, the full random-oracle UF-CMA loss), §3.3
> (measure-theoretic: the gradient-rate identification behind `convergence_rate_uniform` —
> #549 delivered the `ℝ` per-round → expectation → telescope → distance-rate bridge, #550
> refuted the descent-step identification (`DescentStepReal` as stated is false) and supplied a
> premise-free deterministic rate — the stochastic `limsup` for `V_t`); the `σ² > 0` case is not open —
> `biased_descent_inequality` and `biased_multikrum_convergence_ae` carry general
> `0 ≤ σ²` / `0 ≤ sigmaAgg` hypotheses — and the `P1.1` Gaussian KL pair was closed by #548 after this audit. §3.4 (the Float error-bounded
> embedding), §3.5 X-1..X-5 (cross-language correspondence and the production DP/ZK paths),
> and both `None` rows of Phase 6. The Phase 0 batch closes the claim-surface and
> gate-integrity findings only; it proves no new theorem.

>
> **Status update (2026-12-15, PR #549; basis `main` @ `765c3ee4f`).** The P1.2
> expectation bridge is now in `Theorem6MeasureTheoreticConvergence.lean` (363 insertions,
> 0 deletions): `PerRoundInequality` / `PerRoundIntegral` (the ambient a.s. per-round
> inequality and its expectation form, for all `t`), `per_round_of_ambient`,
> `perRoundIntegral_of_ae`, the derived `telescope_per_round_integral`
> (`ημsc·∑_{t<T} A t ≤ A0 − AT + T·η²·σ²`), `mean_distance_rate` and `expectation_bridge`.
> `DescentStepReal` + `rate_from_descent_step` give the gradient-norm rate at the averaged
> gradient norm, still with `DescentStepReal` as a premise. The negative result
> `per_round_inequality_does_not_imply_gradient_rate` shows the per-round inequality — with
> strong convexity, smoothness, minimality and step-size all holding with equality — does
> **not** imply that rate; the missing premise is the corrected step, not algebra — and #550
> refuted the premise itself (`DescentStepReal` with coefficient `-η‖∇f‖²` is false;
> `descent_step_real_coefficient_gap`). Still open: the noisy corrected-coefficient step with
> the variance term, the pointwise gradient-norm expectation `g2 = E‖∇f‖²` vs the averaged
> norm, and the stochastic `limsup` for `V_t` (M-3) in the persistent-bias regime. The
> `σ² > 0` biased case remains proved (`biased_multikrum_convergence_ae`, general `sigmaAgg`).

>
> **Status update (2026-12-15, PR #550; basis `main` @ `5b0b72801`).** The premise in the
> P1.2 chain was refuted, not merely unproved. `DescentStepReal` as originally stated —
> `f (θ (t+1)) - f* ≤ (f (θ t) - f*) - η‖∇f(θ t)‖² + (η²L/2)σ²`, coefficient `-η` — is
> **false** under the ambient hypotheses: `descent_step_real_coefficient_gap` gives the
> machine-checked witness `f = x²`, `∇f = 2x`, `θ* = 0`, `θ_0 = 1`, `η = 1/L = 1/2`,
> `L = 2`, `σ² = 0`, which satisfies every analytic hypothesis of
> `descent_inequality_derived_ambient` (smoothness, strong convexity, minimality,
> step-size, nonnegativity) but fails the `t = 0` inequality `0 > -1`, since
> `f(θ_1) - f* = 0` while `f(θ_0) - f* - η‖∇f(θ_0)‖² + (η²L/2)σ² = -1`.
> The correct coefficient is `-η(1 - ηL/2)`: `sgd_one_step_smoothness_expansion` and
> `sgd_one_step_gradient_descent` derive the corrected one-step step,
> `rate_from_corrected_descent_step` turns it into
> `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`, and
> `rate_from_deterministic_smoothness` is **unconditional** — smoothness + minimality + the
> update law alone, no `DescentStepReal`, no variance term, constant
> `2(f(θ_0)-f*)/(Tη)` for `ηL ≤ 1`. So the last premise of `rate_from_descent_step` does
> not exist and must not be derived; the ℚ `convergence_rate_uniform` still takes
> `DescentLemmaHypothesis`, a separate and still-open hypothesis.
>
> `BiasedConvergenceRadius.lean` gains section `BiasedLimsup`, formalising the documented
> two-parameter split (`biasRecursion_error_step`, `_crude_bound`, `_tail_bound`,
> `biasStep_prod_shift_tendsto_zero`, `biasRecursion_two_param_bound`) and
> `biasRecursion_tendsto_radius_noise`: the deterministic recursion tends to `4β²/μsc²` for
> **every** `σ² ≥ 0`, upgrading the old `σ² = 0` result (kept), with the explicit
> `biasRecursion_limsup_radius` and `biasRecursion_sub_radius_limsup_zero`.
> `MultiKrumConvergenceBias.lean` adds `biased_multikrum_limsup_ae`, an explicit limsup form
> that is only the trivial implication of `V_t → 0` a.s. and still assumes
> `Summable (fun t => diminishingStep c t₀ t * β t ^ 2)`, so it does not reach the
> persistent-bias regime (`∑ η_t β_t² = ∞`).
>
> Still open, restated: (i) the noisy corrected-coefficient one-step step with the variance
> term is **not** formalised (it needs measurability/integrability of `fval (θ - η•g)` plus
> `condExp`/integral-monotonicity plumbing); (ii) the pointwise gradient-norm expectation
> `g2 = E‖∇f‖²` vs the averaged gradient norm; (iii) the stochastic neighbourhood `limsup` in
> the persistent-bias regime, where the supermartingale route needs `∑ b_t < ∞` and fails and
> a direct a.s. route is open; (iv) upper smoothness is a separate hypothesis, not derivable
> from `hsmooth`. The `σ² > 0` biased case remains proved (`biased_multikrum_convergence_ae`,
> general `sigmaAgg`); only the deterministic radius's `σ² = 0` restriction was lifted.

>
> **Status update (2026-12-15, PR #551, merged as `90a8425c8`).** The analytic core of the stochastic neighbourhood `limsup` is now proved as deterministic theorems; the assembly is not. `StochasticNeighbourhoodLimsup.lean` gains:
>
> - `weightedAvg_tendsto` — a real Toeplitz theorem: from `0 ≤ a u ≤ 1`, `Tendsto (fun s => incrSum D s) atTop (𝓝 L)` (the unweighted partial sums `M_t = ∑_{s<t} D_s`), and the full tail family `∀ U, Tendsto (fun t => prodFrom a (U + 1) t) atTop (𝓝 0)`, `corrSum a D → L`. The proof is a complete ε/3 argument: `mass_head` / `mass_total` split the weight sum at a fixed `U`, the head is bounded by `C · (Q_{U+1,t} − Q_{1,t}) → 0`, the tail by `(ε/3) · (1 − Q_{1,t})`, and the leftover `L · Q_{1,t} → 0`. It takes `hQ = ∀ U, …`, i.e. **all** tail products vanish, which is stronger than the single `Q_{1,t} → 0` used in the application; that follows in the application from the full product vanishing plus strict positivity of the fixed finite factor, but is not itself formalised.
> - `corrSum_tendsto_of_weightedAvg` is now **unconditional** — its body is `weightedAvg_tendsto` — and the old `hAvg`-taking version is kept verbatim as `corrSum_tendsto_of_weightedAvg_avg`, so nothing was deleted or weakened.
> - `recursion_bound` — the pathwise induction: from `V (t+1) ≤ (1 - a t) * V t + b t + D t` and `u (t+1) = (1 - a t) * u t + b t`, with `Z_t := V_t - u_t`, one gets `Z_t ≤ noiseSum a D t + prodFrom a 0 t * Z_0` for every `t`.
>
> `Theorem6MeasureTheoreticConvergence.lean` gains section `CenteredVariance`: `condExp_centered_sq_id` (the cross-term identity `condExp ‖g - v‖² = condExp ‖g‖² - 2⟨v, condExp g⟩ + ‖v‖²` for a fixed `v`, from `‖x - v‖² = ‖x‖² - 2⟨v, x⟩ + ‖v‖²` together with `condExp_add` / `_sub` / `_smul` / `_const` and the pull-out `condExp (inner v g) = inner v (condExp g)`; needs `Integrable g`, `Integrable ‖g‖²` and `IsFiniteMeasure μ`, and no measurability condition on the fixed `v`) and `noisy_sgd_centered_variance_le` (the bound `condExp ‖g - v‖² ≤ σ²` from `hunbias_v` + `hvar_v`, the fixed-`v` form). These are the fixed-centering statements.
>
> **Status update (2026-12-15, PR #552; basis `feat/stochastic-layer` @ `3337da7d7`).** This supersedes the closing "Still open" paragraph of the #551 entry above: the stochastic neighbourhood `limsup` is now **assembled and proved**, not merely half-assembled. New `proofs/LeanFormalization/StochasticLayer.lean` (499 lines, no `sorry`/`admit`, axiom-clean) introduces the minimal stochastic layer — a probability space, a filtration, adapted integrable martingale differences `D`, and `noiseMartingale M_t = ∑_{s<t} D_s` with strong measurability / integrability / `condExp` / martingale / submartingale — and proves `hM_conv_of_bdd` / `hM_conv_of_l2bdd`: a.s. convergence of the noise martingale under L¹- or L²-boundedness, via Mathlib `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd` (an L¹-bounded submartingale converges a.e.; `M` is a martingale, hence a submartingale). Mathlib v4.30.0-rc2 has no L² martingale-convergence lemma, so L² feeds L¹ through `eLpNorm` monotonicity. It also proves `noiseMartingale_l1_bdd_of_increments` (`‖M_t‖₁ ≤ ‖M_0‖₁ + ∑_n ‖D_n‖₂`, which needs **real** summability of the increment norms, not only `ENNReal` summability), `noiseSum_tendsto_zero_of_martingale_conv` (the Toeplitz step) and the assembly `stoch_neighbourhood_limsup`:
>
> ```
> ∀ᵐ ω ∂μ, limsup_t V_t ω ≤ 4 * β ^ 2 / μsc ^ 2
> ```
>
> from `stoch_recursion_bound` + `biasRecursion_tendsto_radius_noise` + `biasStep_prodFrom_tendsto_zero` + `hMconv`, with `stoch_neighbourhood_limsup_of_bdd` / `_of_l2bdd` variants replacing the explicit `hMconv` by the L¹-/L²-boundedness hypotheses. The root import `import LeanFormalization.StochasticLayer` was added to `proofs/LeanFormalization.lean`, so `lake build LeanFormalization` builds it. Caveats, recorded rather than hidden: (i) the assembly is stated for the pathwise one-step descent `hstep` plus `V >= 0` (`hV_nonneg`), which supplies the coboundedness/lower bound needed for the limsup comparison; countable-intersection bookkeeping to a fully `forallᵐ`-scoped recursion is not layered, so the hypothesis bundle is the pathwise recursion, not a pointwise family of a.e. inequalities; (ii) `noiseMartingale_l1_bdd_of_increments` needs **real** summability of `‖D_n‖₂`, not only `ENNReal` summability; (iii) `weightedAvg_tendsto` still takes the stronger `∀ U` tail family, and the derivation of `hQ` from the application's `Q_{1,t} → 0` is not itself formalised; (iv) the persistent-bias regime (`∑ η_t β_t² = ∞`) is now covered by this route, which goes through martingale convergence rather than a supermartingale bound, so the old `∑ b_t < ∞` requirement is no longer the obstruction. `StochasticNeighbourhoodLimsup.lean`'s header comment still names `hM_conv` as the missing input; it is superseded by this file, and its deterministic theorems are unchanged.
>
> The θ-indexed centered-variance form remains **BLOCKED** and is not upgraded by #552: `MeasureTheory.condExp_bilin_of_stronglyMeasurable_left` does give the pull-out for a fixed strongly-measurable `f` (with `innerSL`), but the final identity step expanding `‖g - F ω‖²` with `ω`-dependent summands still hits `ω`-indexed null sets, and no `v`-independent null-set lemma (uniform continuity) was found. The structural reason is that Mathlib's `condExp_add/sub/smul/comp_condExp_comm` produce null sets depending on the inner function, so `forall v, forallᵐ omega, Q omega v` does not imply `forallᵐ omega, Q omega (grad (theta omega))`. Honest options to close: state `hpull`/`hident` as explicit hypotheses (as `per_round_of_ambient` does), a countable-indexed theorem, or `[SeparableSpace E]` plus a proven uniform-continuity lemma for `v ↦ condExp ‖g - v‖²`. Nothing here upgrades the θ-indexed form; the fixed-`v` pair from #551 (`condExp_centered_sq_id`, `noisy_sgd_centered_variance_le`) stands as the substantive result. #553 (below) then delivers the θ-indexed form **only conditionally on `hident`**; the unconditional `hident`-free form remains OPEN/BLOCKED.

> **Status update (2026-12-15, PR #553, merged as `ce9a398ac`; branch `feat/p122-closeout`).** Two new sections are appended to `Theorem6MeasureTheoreticConvergence.lean` (673 insertions, 1 deletion — the root file's closing `end LeanFormalization` re-emitted after the new sections; no theorem or declaration modified or deleted), all axiom-clean with 0 `sorry`/`admit`.

> - **Section `ThetaIndexedCenteredVariance` — the θ-indexed form is delivered CONDITIONAL on `hident`; the unconditional form remains OPEN/BLOCKED.** `centered_variance_bound_of_ident (F g sigma2)` proves `∀ᵐ ω ∂μ, condExp (fun ω' => ‖g ω' - F ω‖²) ω ≤ σ²` from `hunbias_F` (`condExp g ω = F ω`), `hvar_F` (`condExp ‖g‖² ω ≤ ‖F ω‖² + σ²`) and `hident`, the uniform centered identity for the varying centering `condExp (fun ω' => ‖g ω' - F ω‖²) ω = condExp ‖g‖² ω - 2⟨F ω, condExp g ω⟩ + ‖F ω‖²`. `noisy_sgd_centered_variance_theta_indexed` instantiates `F := fun ω => grad (θ ω)` and gives `condExp ‖g - grad (θ ω)‖² ≤ σ²` under the same three hypotheses. `hident` is precisely the uniformity the fixed-`v` route cannot supply: `condExp_centered_sq_id` is per-`v` and its null set depends on `v`, so instantiating at `v := F ω` yields a null set that may depend on `ω` (and may contain the evaluation point), which cannot be assembled with `hunbias_F`/`hvar_F` at the same `ω`. `MeasureTheory.condExp_bilin_of_stronglyMeasurable_left` does give the pull-out for a fixed strongly-measurable `f` (with `innerSL`), but the improved `condExp_bilin` + `F`-measurability route was attempted and does **not** close general-`ω` uniformity (the freezed-`F` / parameter-dependent-null-set issue persists). The **unconditional, `hident`-free θ-indexed form is not delivered and remains OPEN/BLOCKED**: it needs a Mathlib lemma with a `v`-independent null set, or a separability/continuity argument carrying its own uniformity gap. No unconditional theorem was added (no faking), and no existing statement was weakened.

> - **Section `NoisyTelescope` (with `NoisyTelescopeMeasure` / `NoisyTelescopeSummed` / `NoisyTelescopeEndToEnd`) — the noisy telescoping rate, 12 declarations.** `noisy_rate_general_seq`, `noisy_rate_general` and `noisy_rate_from_one_step` carry the corrected coefficient `c = 1 - ηL/2` and yield `(1/T) Σ_{t<T} ‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`, the exact noisy mirror of the deterministic `rate_from_corrected_descent_step`. `noisy_rate_unhalved` states the literal `(f(θ_0)-f*)/(Tη) + ηLσ²/2` only under the additional hypothesis that the per-step coefficient is exactly `1`; that coefficient is unattainable (`descent_step_real_coefficient_gap` — the corrected `η(1-ηL/2)` only yields `η/2`, hence the factor 2), so the unhalved form is not derivable from smoothness. `noisy_halved_bound` and `noisy_telescope_summed` supply the algebra and the assembly. The measure-theoretic layer is `noisy_per_step_condExp` / `noisy_per_step_pointwise` (per-round inequality; the pointwise form needs the post-step measurability hypothesis `hpostcollapse`, the `_condExp` route avoids it and needs only `hfcollapse` for the current iterate), `noisy_per_step_integral_of_condExp` (`σ`-finiteness + `IsProbabilityMeasure`), `noisy_rate_from_condExp` (expectation-form telescoping), and `noisy_rate_from_noisy_one_step` / `noisy_rate_from_noisy_one_step_condExp` (end-to-end from the one-step theorem). Caveats carried, not hidden: the unhalved form needs the unattainable coefficient-`1` hypothesis; the pointwise end-to-end theorem needs `hpostcollapse` while the `_condExp` route does not; and the per-step/one-step theorems still take their smoothness, integrability and collapse bundle as hypotheses — #553 delivers the telescoping layer conditional on the per-step inequality, not the derivation of that inequality from `Smooth` + convexity + a variance bound alone.

> - The `σ² > 0` biased case remains proved (`biased_multikrum_convergence_ae`, general `sigmaAgg`); the stochastic layer and `stoch_neighbourhood_limsup` from #552 stand; the Toeplitz/`corrSum`/`recursion_bound` results from #551 are unchanged. This narrows open item (i) of the #550 restatement — the per-round, integral and expectation assemblies are delivered conditional on the per-step inequality — but (i) is not closed: deriving the one-step inequality from the ambient smoothness/convexity/variance bundle remains open. No table row is upgraded: the Lean formal verification row stands as **Established, conditional**.

---

## 0. Executive summary

The formal development is in substantially better shape than a "research prototype with Lean
models" usually is, and the repository's own claim discipline is unusually honest — the
matrix, the frozen claim boundary, and the assurance table already name most of the real
gaps. The audit found **no vacuous capstone, no `sorry`, no hand-written `axiom`, and no red
gate**. What it did find is a set of *structural* gaps: trust that no gate detects, Lean
sources that no gate compiles, cross-language evidence cited by eight matrix rows that is
never executed and could not fail, correspondence that is empirical where it reads as
settled, and four or five genuinely open mathematical obligations whose difficulty is real
but which the repository currently describes as blocked by Mathlib in cases where an external
Lean library already exists.

| Class | Count | Status |
|---|---|---|
| Rows with a machine-checked core | 40 / 49 | **[read]** `docs/FORMAL_CLAIM_BOUNDARY.md` |
| Rows resting on an explicit, named hypothesis | 32 / 49 | **[read]** same |
| Rows whose cross-language claim is empirical only | 7 / 49 | **[read]** same |
| Rows with a re-executable refinement package | 4 / 49 | **[read]** `reports/refinement_coverage.md` |
| Declarations carrying `native_decide` toolchain trust | 8 (of 40 probed) | **[verified]** probe output |
| Lean sources outside every gate (no importer, no `.olean`) | 3 files, 301 lines | **[verified]** import-graph + `.olean` scan |
| In-source `#print axioms` scaffolding lines in shipped modules | 54 (13 files) | **[verified]** source scan |
| Matrix rows citing an artifact that is never compiled or run | 8 (all cite `Ed25519Test.lean`) | **[verified]** |

The single highest-leverage finding is **not** a missing theorem. It is that
`proofs/CLAIM_BOUNDARY`-level text says *"The Lean development is axiom-free and sorry-free"* -- a claim the eight `native_decide`/`Lean.ofReduceBool` declarations
disclosed in `docs/CLAIM_BOUNDARY_V1.md` §4 falsify as written -- while eight declarations
in the checked build transitively depend on `Lean.ofReduceBool` through `native_decide`, and
the CI gate that is supposed to detect axioms is a grep that structurally cannot see them.
The claim is true about the capstones and false as an unqualified sentence, and no gate
reconciles the two.

---

## 1. Verified baseline

All commands run on the audited tree, Windows host, toolchain `leanprover/lean4:v4.30.0-rc2`.

### 1.1 Build

```
cd proofs && lake build LeanFormalization Specification Refinement
→ Build completed successfully (8404 jobs).   EXIT=0
```

**[verified]** The root library, the specification library and the refinement library all
type-check. No warnings were surfaced in the tail of the build output other than the
in-source `#print axioms` readouts (see §4.3).

### 1.2 Formal gates

| Gate | Result | Evidence |
|---|---|---|
| `scripts/ci/check_no_unsafe_placeholders.py` | pass | `sorry placeholders detected: 0`; `no admit, no sorry, no un-allowlisted axiom (0 allowlisted)` |
| `scripts/ci/lint_formal_proof_claims.py` | pass | `89 lean files checked; 7 protected docs checked` |
| `scripts/ci/check_claim_counts.py` | pass | `49 matrix rows; 4 standing assumptions` |
| `scripts/ci/check_theorem_runtime_consistency.py` | pass | `14 regex checks` |
| `scripts/ci/validate_formal_traceability.sh` | pass (3m04s) | `46 Lean modules imported and present; 610 theorem symbols validated; 59 runtime test references validated` |
| `scripts/ci/check_refinement_coverage.py --audit` | pass | `all internal Go files classified; evidence present` |

All six **[verified]**. Note the contrast with the skill-documented expectation that the
traceability validator's summary count is not coverage: the module filter is
`LeanFormalization/[A-Za-z0-9_]+\.lean` and rows naming no project module are skipped, so
the 610-symbol figure is a summary over *admitted* rows, not a proof that every cited symbol
is reachable from the root.

### 1.3 Scale of the development

**[verified]** by directory scan:

- 92 `.lean` files across `LeanFormalization/`, `Refinement/`, `Specification/`, `TraceValidator/`
- 36,142 lines total
- 1,346 declarations: 710 `theorem`, 388 `def`, 149 `lemma`, 70 `structure`, 20 `abbrev`, 6 `inductive`, 3 `instance`
- 65 modules imported by `proofs/LeanFormalization.lean`
- **67 of 70** `LeanFormalization/` sources have a built `.olean` (see G-3); `Refinement/` 13/13 and `Specification/` 6/6 are complete; `TraceValidator/` has no `.olean` directory because its three files are run interpreted
- 49 traceability-matrix rows; 7 records in `proofs/theorem_claims.json`
- 4 re-executable correspondence packages (`multikrum`, `rdp-accountant`, `pqc-oracle-trace`, `seeded-zk-weight`)

### 1.4 Independent axiom audit

A probe importing the root (`LeanFormalization`) and `Refinement` was written, 40
declarations covering every matrix-cited capstone plus every declaration known to contain
`native_decide`, and `#print axioms` was run on each against the warm `.olean` cache.

```
40 declarations resolved.
32 → [propext, Classical.choice, Quot.sound]  (or a subset)
 8 → transitively depend on <decl>._native.native_decide.ax_1_N   (Lean.ofReduceBool)
```

**[verified]** The eight trust-carrying declarations:

| Declaration | Module | Kind |
|---|---|---|
| `LeanFormalization.fixedWidth_addMul_false` | `CanonicalGroupLaws.lean` | negative control |
| `LeanFormalization.fixedWidth_mulMul_false` | `CanonicalGroupLaws.lean` | negative control |
| `LeanFormalization.sha512Pad_112_bytes` | `SHA512.lean` | padding-arithmetic lemma |
| `Refinement.unrestricted_lt_iff_uninhabited` | `Refinement/MultiKrum.lean` | IEEE-754 order control (4 generated axioms) |
| `Refinement.float_signed_zero_mutual_le` | `Refinement/MultiKrum.lean` | Float testbed lemma |
| `Refinement.float_signed_zero_distinct_bits` | `Refinement/MultiKrum.lean` | Float testbed lemma |
| `Refinement.SignedZeroFix.negZero_bits` | `Refinement/SignedZeroFix.lean` | negative control |
| `Refinement.SignedZeroFix.old_le_antisymm_refuted` | `Refinement/SignedZeroFix.lean` | negative control (2 generated axioms) |

Every matrix-cited capstone probed is **clean**: `ed25519_ufcma_security`,
`affineAdd_associative_of_complete`, `multikrum_guard_failure_deployment_scale`,
`chernoff_hierarchical_bound`, `mimcEncrypt_bijective`, `ed25519P_prime`,
`gaussianRDPBound_measure`, `multikrum_convergence_ae`, `biased_multikrum_convergence_ae`,
`krum_selection_safe`, `roForkProb_ge`, `adaptive_roForkProb_ge`, `ufcma_security_of_dl_hard`,
`renyiDivergenceMeasure_prod`, `gaussianRDPMeasure_diagonal`,
`gaussian_quadratic_integral_matrix`, `theorem_weight_binding`, `seededWeight_completeness`,
`theorem5_mimc_soundness`, `verificationEquation_iff_ModEq`, `dlp_impl_refines_spec`,
`bft_impl_refines_spec`, `transferSum_conserves`, `accountant_impl_append`,
`convergence_impl_refines_spec`, `theorem1_ten_million_corollary`,
`edwards_denoms_ne_zero`, `chernoffBoundZ_mono_bias` — all report only the three standard
axioms. The in-source comment *"`native_decide` is used only here and in the control below,
never in a capstone"* is **[verified]** correct.

---

## 2. What is actually established, and at what level

Using the repository's own evidence ladder (independent engagement > machine-checked Lean
about a stated model > empirical pinned correspondence > point-in-time benchmark >
self-attestation > CI green), the 49 rows distribute as follows **[read]** from the generated
boundary plus the matrix:

**Level 2 — machine-checked about a stated model (40 rows).** Includes the ones that are
genuinely strong: the Gaussian completed-square integral and the derived `D_α = αΔ²/(2σ²)`
(row 34, unconditional apart from `σ ≠ 0`, `α ≠ 1`); the second-moment forking reduction and
the UF-CMA game with a signing oracle (rows 31, 32); the pigeonhole forking lemma replacing
an opaque hypothesis (row 25); the measure-theoretic a.s. convergence via
`supermartingale_convergence_ae` (rows 16, 43); `Nat.Prime ed25519P` proved by a generated
Lucas/Pratt certificate rather than assumed (row 47/`Ed25519PrimeCert.lean`); the MiMC block
cipher proved a permutation at the real BN254 modulus (row 24); the Edwards↔Montgomery
change of variables with both round trips (row 46).

**Level 3 — empirical correspondence (7 rows).** Rows 12, 13, 14, 16, 19, 20, 42. The
strongest of these, rows 12 and 13, are exact-equality pins using exact rational arithmetic
on both sides (`#eval` on the Lean side, `big.Rat` on the Go side), which is about as good
as an empirical cross-language check gets. Row 14 is formula-level only because no single Go
function computes a full round's byte count (the serialization happens across a cgo
`//export` boundary). Row 16 and 42 are correspondence *by inspection of the definition*.

**Level 1 — point-in-time benchmark (the ZK cost figures).** Rows 21/49 cite
`results/zk/weight-proof-latest.json` (11,165 constraints; 1.703 ms verify / 55.5 ms prove)
and `weight-proof-seeded-latest.json` (18,341 constraints; 0.902 ms verify / 80.19 ms prove).
Dated captures, not re-measured by CI.

**Level 0 — none.** Independent external security audit: **None**. Independent formal
review: **None** (`docs/AUDIT_ASSURANCE_STATUS.md`). These two are the only assurance rows
that no amount of work in this repository can close.

---

## 3. Gap register

Findings are grouped by class. Each carries an ID used by the roadmap in §6.

### 3.1 Class G — gate and claim-surface integrity

**G-1 · Undetected `native_decide` trust.** **[verified]** Eight declarations in the checked
build depend on `Lean.ofReduceBool`; `scripts/ci/check_no_unsafe_placeholders.py` prints
`no un-allowlisted axiom (0 allowlisted)` and passes. The gate is a source grep for
`^\s*axiom\s`, which cannot see an axiom the compiler *generates*. Consequences:
(a) the assurance row *"Lean formal verification — Established, conditional"* and the claim
boundary sentence *"The Lean development is axiom-free and sorry-free"* (falsified by the eight `native_decide`/`Lean.ofReduceBool` declarations, §4) are both
unqualified statements that the artifact contradicts; (b) a future PR could introduce
`native_decide` into a capstone and nothing would notice; (c) the in-source docstrings that
say "no `native_decide`" (e.g. `CommitteeSelection.lean:18`, `Ed25519PrimeCert.lean:9`,
`SchnorrUF_CMA.lean:73`) are correct for *their* module but are not checked either.

**G-2 · The `sorry` gate exists and is stricter than the surrounding documentation says.**
**[verified]** `scripts/ci/check_no_unsafe_placeholders.py` strips comments and then fails on
any `\bsorry\b` in code (`violations.append("… `sorry` is not allowed …")`), in addition to
failing on `admit` and on axioms outside `ALLOWED_AXIOMS`. The current tree reports
`sorry placeholders detected: 0` and passes. So the zero-`sorry` property **is** a maintained
invariant, not a property of this revision — this audit's initial expectation (carried over
from the repo skill's note that the gate "deliberately allows `sorry`") was wrong, and the
skill note should be corrected. What the gate still cannot see is `native_decide` (G-1),
which is a compiler-generated axiom rather than a source keyword.

**G-3 · Three Lean sources are outside every gate: no importer, and no `.olean`.** **[verified]**
`proofs/lakefile.lean` declares `lean_lib LeanFormalization` with no explicit `globs`, so Lake
resolves the default `.submodules` glob through the **import closure of the root module**.
A file the root does not import is therefore not merely invisible to the traceability
validator and the claim boundary — it is **never type-checked by `lake build` at all**.
Comparing the built artifacts against the sources confirms it: `LeanFormalization/` holds 70
`.lean` sources and 67 `.olean`s under `.lake/build/lib/lean/LeanFormalization/`.

| File | Lines | Importers | `.olean` | In matrix |
|---|---|---|---|---|
| `LeanFormalization/AffinePointGroupLaws.lean` | 160 | **0** | **absent** | no |
| `LeanFormalization/DescentInequalityFiltered.lean` | 122 | **0** | **absent** | no |
| `LeanFormalization/Ed25519Test.lean` | 19 | **0** | **absent** | **yes — 8 rows** |

`AffinePointGroupLaws.lean` is a #469-track-2 deliverable: it declares
`affineAdd_assoc_onCurve` and `canonicalGroupLaws_of_AffinePointGroupLaws`, the wiring
theorem that would assemble the four-field `CanonicalGroupLaws` bundle for `AffinePoint`.
Reading it **[read]**, `affineAdd_assoc_onCurve` is a five-line wrapper that applies
`affineAdd_associative_of_complete` to the twenty fields of `AffineAssocConditions` — it does
**not** discharge those conditions, and `AffinePointGroupLaws.mulMul`/`.congMul`/`.injective`
are themselves structure fields, so the four assumed laws are relocated, not proved. The
module is un-wired glue that makes the group-law gap harder to see, because nothing reads its
symbols and nothing compiles it. (It would also fail a root build if wired in naively: its
declarations would need checking against the existing `LeanFormalization` namespace.)

`Ed25519Test.lean` is the more serious of the three. It contains five bare `#eval`
invocations of `ed25519VerifyBytes` on the RFC 8032 test vectors. It is cited in
`proofs/FORMAL_TRACEABILITY_MATRIX.md` as *Runtime Test Evidence* by **rows 25, 26, 28, 31,
32, 33, 38 and 40** — i.e. every Ed25519/Schnorr row. It is:
- never compiled (no `.olean`);
- never run by any workflow, script or Makefile target **[verified]** by grep over
  `.github/workflows/`, `scripts/` and `Makefile`;
- assertion-free — `#eval` prints a value, so even if it were run, a `false` would not fail
  anything.

So eight matrix rows cite as their runtime evidence a file that no gate executes and that
could not fail if it were executed. The matrix's own description of those rows
("RFC 8032 vectors, which exercise … through the verifier") is true of the *content* and
false of the *mechanism*.

The repository's own `Quarantined Modules` section in the matrix states the opposite
mechanism — that the two quarantined files "were still compiled by `lake build
LeanFormalization` (Lake's default `lean_lib` glob covers every `.lean` file under the
directory regardless of the import graph)". The `.olean` inventory refutes that: the default
glob resolves through the root module's import closure. The quarantine move still achieved
what it intended (the files are not built), but the stated reason is wrong, and believing it
is what allowed three files to sit outside every gate without anyone noticing.

**G-4 · Dangling declaration references.** **[verified]** The name `descent_inequality_derived`
exists in exactly one place, the orphaned `DescentInequalityFiltered.lean`. Three artifacts
cite it as living in `DescentInequalityFull.lean`, which declares
`descent_inequality_derived_ambient` instead:
- `LeanFormalization/MultiKrumConvergenceBias.lean` lines 20, 68, 178 (docstrings),
- `proofs/FORMAL_TRACEABILITY_MATRIX.md` row 43 Notes,
- `docs/FORMALIZATION_GAP_CLOSURE_PLAN.md` (records that PR #281 added it to
  `DescentInequalityFull.lean`).

A reviewer following the citation lands on a module that does not contain the theorem.

**G-5 · 54 `#print axioms` lines inside shipped modules.** **[verified]** Audit scaffolding is
committed in 13 library files (`Ed25519BridgeC.lean` 7, `Ed25519CanonicalCapstone.lean` 7,
`Refinement/SignedZeroFix.lean` 7, `CanonicalCapstoneInPlace.lean` 6,
`UFCMAMigrationSecurity.lean` 6, `FullInfoCounterexample.lean` 5, `CanonicalGroupLawMigration.lean`
4, `Ed25519UFCMAMigration.lean` 3, `PQCOracleMigration.lean` 3,
`ProbabilityBoundedDLHardness.lean` 2, `Refinement/MultiKrum.lean` 2, `KrumSelection.lean` 1,
`SchnorrHardnessMigration.lean` 1). These pollute the build log, are not a gate (nothing
fails if one is deleted or if its output is ignored), and duplicate what G-1's fix should
generate.

**G-6 · A Status string outside the taxonomy.** **[read]** Row 7 carries `Status: Verified`.
Every other row uses a taxonomy string (`fully_formalized`, `model_verified`,
`structural_refinement`, `empirically_verified_*`, …). `lint_formal_proof_claims.py`
*allowlists* status strings, so an out-of-taxonomy label passes both the lint and the
claim-transition gate as long as no transition is logged. A label that is not in the
taxonomy cannot be compared against anything.

**G-7 · Counts that are summaries, not coverage.** **[read]** `docs/AUDIT_ASSURANCE_STATUS.md`
says *"49 rows; 40 with a machine-checked core per the generated document"*. The generated
document derives that 40 by keyword-matching the Status/Notes cells. It is a good proxy and
a bad invariant: a row whose Notes mention "proved" while its Status is `model_verified`
counts, and a row that is genuinely machine-checked but whose Status keyword is unusual does
not. The repository already documents this class of problem for the traceability validator;
the boundary generator has the same shape.

### 3.2 Class C — cryptographic obligations

**C-1 · Groth16 / q-SDH knowledge soundness is not formalized (rows 21, 22, 49).**
**[read]** `proofs/theorem_claims.json` (`theorem5_cryptography`) records the feasibility
finding: the pinned Mathlib has real elliptic-curve group law but *"zero pairing/Tate–Weil
machinery and zero computational-hardness formalization"*, so the extension was assessed and
rejected. `Refinement/ZKCircuit.lean` deliberately proves the *structural* characterization
(`weight_impl_accept_iff`) and states openly that the fourth property an auditor would ask
for — accepted proof implies a witness — is not claimed. The refusal to substitute an
identity hash is exactly right.

What the audit adds: the "not formalized" verdict is correct **as a statement about
Mathlib**, and the repository sometimes reads it as a statement about feasibility. It is not.
Groth16's soundness *has* been mechanized in Lean 4 in the algebraic group model
(Bailey & Miller, USENIX Security 2024, `github.com/BoltonBailey/formal-snarks-project`), and
the surrounding ecosystem now includes `Verified-zkEVM/VCVio` (oracle computations,
probability semantics, cryptographic games) and `Verified-zkEVM/ArkLib` (arguments of
knowledge with composition/lifting theorems). The gap should be re-classified from
*"intractable without upstream Mathlib work"* to *"requires adopting an external Lean
dependency and restating the circuit relation inside its framework"*.

**Follow-up assessment (2026-12-13).** `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` checks that
re-classification against the actual repositories. It confirms the framework exists —
`BoltonBailey/formal-snarks-project` proves Groth16 knowledge soundness in the AGM for both
pairing types, with no `sorry`/`axiom` found in the soundness sources — so Groth16 soundness
*is* proved somewhere, for the scheme, generically in the QAP. But it adds a third clause the
re-classification above omits: **adoption requires a Mathlib migration, not just a dependency
line.** This repo pins `v4.30.0-rc2`, a pre-release, while every candidate pins a released
Mathlib of `v4.33.0` or later (`formal-snarks-project` `v4.33.0`; `VCVio` and `ArkLib`
`v4.36.0`; `agm-lean` `v4.34.0`), and Lake resolves a single Mathlib — so the framework cannot
be required into this tree without migrating the whole 102-file, ~38k-line development, and
`formal-snarks-project` additionally needs `CompPoly`, `smt` and `cvc5`. It also records that
`is_sound` is generic in the QAP, so closing *this repo's* obligation still requires encoding
`WeightUpdateCircuit` as a QAP and instantiating it. Its recommendation: take the
explicit-structure fallback (state `Groth16KnowledgeSound` at the theorem, the repo's own
`Ed25519GroupLaws` pattern, ~days) as the honest cheap closure, and stand up a separate
`v4.33.0` project only if an in-repo Groth16 theorem is actually wanted.

**C-2 · Ed25519 curve group law: four laws assumed (rows 26, 33, 45).** **[read]** The
`Ed25519GroupLaws` structure packages `addMul`, `mulMul`, `congMul`, `injective` as an
explicit argument at every use site. The audit confirms the honest scoping: each surviving
law has a concrete violator, `zeroMul`/`oneMul` were deleted when they were found to have
zero dependents, and `affineAdd_associative_of_complete` is conditional on
`AffineAssocConditions` (20 residuals) — **[verified]** clean axioms, and not an
unconditional group law.

The structural observation is that the *field* layer beneath the group law is fully bridged
(row 38, all five operations including `fInv`), so the remaining work is genuinely a curve
statement, not an arithmetic one. Two routes exist and both are real work:
(a) discharge the twenty residuals from on-curve + canonical + `x ≠ 0`;
(b) prove `affineAdd` is the transported image of `WeierstrassCurve.Affine.Point.instAddCommGroup`
under a map that is a **group homomorphism**, not merely a birational point map. Route (b) is
the one the skill warns about: a change of variables plus a point map does not transfer the
group law, which is why row 47's field-level addition-law compatibility is necessary but not
sufficient. Route (b) needs the compatibility *plus* an isomorphism statement on the
admissible loci.

**C-3 · UF-CMA in the full random-oracle model is not reached (rows 31, 32, 33, 36, 41).**
**[read]** The bound proved is `φ ≥ ε² − ε/N` with `N` the challenge-space size, in a
uniform-challenge abstraction. The Pointcheval–Stern `ε²/q_H` loss is explicitly not
recovered; the residual is the simulator guessing which query is the forgery's own hash
query, plus a bad-event bound. Row 41 proves that *adaptivity* does not change the bound, so
the missing ingredient is precisely the function-space random oracle and the rewind at the
forgery's own query. This is what `VCVio`'s oracle-computation semantics exists to provide.

**C-4 · MiMC collision resistance (row 24, MAJOR_WIN A.1).** **[read]** The permutation
property is proved; collision resistance of the Miyaguchi–Preneel chain is not, and the plan
correctly says it needs a permutation-security game. The staged plan (pin the compression
against gnark-crypto with *randomized* differential vectors; carry collision resistance as a
named `Prop`) is sound and unimplemented.

**C-5 · Round constants are a parameter (row 24).** **[read]** `mimcModelConstants` is a
documented deterministic stand-in; gnark-crypto derives the 110 constants from a sha3 seed
procedure Mathlib cannot reproduce. Every MiMC theorem is generic in the constants, which is
the right scoping — but it means no theorem in the tree is about the *deployed* MiMC.

### 3.3 Class M — measure-theoretic and probabilistic obligations

**M-1 · No multivariate Gaussian density (MAJOR_WIN A.3 item 1, rows 37/44).** **[read]** CLOSED. The density exists with the PosDef hypothesis explicit (`mvGaussianDensity`), the `Σ ↦ B` link is in (`mvGaussianDensity_eq_mul_mul` / `eq_of_mul_mul`), normalisation is proved given a supplied `B * B` (`mvGaussianDensity_integrates_to_one_of_mul_mul`, reusing row 44's integral on `B⁻¹`) and, since #543, for arbitrary `Matrix.PosDef S` (`mvGaussianDensity_integrates_to_one_of_posDef`, `mvGaussianDensityWithMean_integrates_to_one_of_posDef`) via `B := CFC.sqrt S`. The diagonal Rényi theorem is exactly recovered as `gaussianRDPMeasure_diagonal_recovered` (#541), and the **general non-diagonal correlated divergence is unconditional**: `gaussianRDPMeasure_correlated_of_posDef` states `D_α = α/2·(μ ⬝ᵥ S⁻¹ *ᵥ μ)` for any `Matrix.PosDef S` (#543), with the explicit-`B` routes `gaussianRDPMeasure_correlated_of_mul_mul` / `_correlated_mulMul` kept as the factorisation-specialised form.

Correction to two earlier docstrings, both of which were wrong: `CFC.sq_sqrt` **does** exist (`CFC.sqrt a ^ 2 = a` for `0 ≤ a`) -- it lives in a `sqrtDeprecated` section at `Mathlib/Analysis/Matrix/Order.lean:130-132`, which uses it to prove `inv_sqrt` -- and `Matrix.PosSemidef.det_sqrt` **is** stateable once `open scoped MatrixOrder` supplies the order instance; the earlier `failed to synthesize PartialOrder (Matrix ι ι ℝ)` was that missing scoped instance, not a missing lemma. So `S = (CFC.sqrt S)·(CFC.sqrt S)` is closed and the `S = B*B` hypothesis is no longer load-bearing. #548 then completed the shifted-mean side: `integral_mul_log_mul_div_shifted` (the shifted KL identity) and `gaussianRDPMeasureKL_of_posDef_shift` (the shifted `α = 1` theorem), both unconditional for `Matrix.PosDef S`. Remaining scope limits: the `α ≠ 1` side condition, which is necessary (#544) rather than a gap, and no `ℂ`-scalar or direct spectral-route development.

**M-2 · The descent lemma is a hypothesis (row 30).** **[read]** Partly closed (PR #539). The one-step inequality is no longer consumed as a bare hypothesis: `Smooth f L` (the L-smoothness quadratic upper bound) and `smooth_one_step_bound` derive `f (x - η·deriv f x) ≤ f x - η·(deriv f x)² + (L/2)·η²·(deriv f x)²`, `descentStep_eq_shape_of_eq_sigma2_g2` shows the arithmetic step has that shape when `σ² = g²`, and `not_smooth_fourth_power` is the load-bearing negative control. The pointwise `ℝ` bound and the `ℚ` arithmetic `g²`/`σ²` are different layers, and `convergence_rate_uniform` still takes the arithmetic hypothesis. #548 adds the `ℝ` → `ℚ` cast `convergence_rate_uniform_via_real`, which shows the `ℚ` rate is the cast of the `ℝ` one given the telescoped inequality (`TelescopedDescent`); it does not supply the inequality itself. #549 supplies the expectation bridge itself: `PerRoundInequality` / `PerRoundIntegral` (the ambient a.s. per-round inequality and its expectation form, for all `t`), `per_round_of_ambient` (the bridge), `perRoundIntegral_of_ae` (integration), `telescope_per_round_integral` (derived, not assumed: `ημsc·∑_{t<T} A t ≤ A0 − AT + T·η²·σ²`) and `mean_distance_rate` (`(1/T)∑_{t<T} A t ≤ A0/(Tημsc) + ησ²/μsc`), with `expectation_bridge` stating the full chain; and `DescentStepReal` + `rate_from_descent_step` give the gradient-norm rate at the averaged gradient norm, (`(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ (f(θ_0)−f*)/(Tη) + ηLσ²/2`), with `DescentStepReal` as a premise — but #550 refuted that premise. `DescentStepReal` as originally stated (coefficient `-η‖∇f‖²`) is **false**, and `descent_step_real_coefficient_gap` is the machine-checked refutation (`f = x²`, `∇f = 2x`, `θ* = 0`, `θ_0 = 1`, `η = 1/L = 1/2`, `L = 2`, `σ² = 0`, satisfying every analytic hypothesis of `descent_inequality_derived_ambient`, yet the `t = 0` inequality fails: `0 > -1`, because `f(θ_1) - f* = 0` while `f(θ_0) - f* - η‖∇f(θ_0)‖² + (η²L/2)σ² = -1`). The correct coefficient is `-η(1 - ηL/2)`, proved by `sgd_one_step_smoothness_expansion` + `sgd_one_step_gradient_descent`, and `rate_from_corrected_descent_step` gives `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ 2(f(θ_0)−f*)/(Tη) + ηLσ²` from that corrected step. The false statement is not needed at all: `rate_from_deterministic_smoothness` is **unconditional**, deriving the one-step step from smoothness + minimality + the update law alone and giving `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ 2(f(θ_0)−f*)/(Tη)` with no `DescentStepReal` and no variance term. The negative result `per_round_inequality_does_not_imply_gradient_rate` shows the per-round inequality does not imply that rate: in a deterministic one-round ℝ witness (`f = 2x²`, `∇f = 4x`, `θ* = 0`, `θ_0 = 1`, `η = 1/4`, `L = μsc = 4`, `σ² = 0`, `T = 1`) the per-round inequality holds with equality and all of strong convexity, smoothness, minimality and the step-size condition hold with equality, yet the rate bound gives `8 < 16` — so the missing premise is the corrected step, not algebra. Still open, restated: (i) the noisy corrected-coefficient one-step step with the variance term is **narrowed, not closed**: #553 delivers the per-round/integral/expectation telescoping (`noisy_per_step_condExp`/`_pointwise`, `noisy_per_step_integral_of_condExp`, `noisy_rate_from_condExp`, `noisy_rate_from_noisy_one_step(_condExp)`) conditional on the per-step inequality, but deriving that inequality from the ambient smoothness/convexity/variance bundle remains open (it still needs measurability/integrability of `fval (θ - η•g)` plus `condExp`/integral-monotonicity plumbing); (ii) the pointwise gradient-norm expectation `g2 = E‖∇f‖²` as opposed to the averaged gradient norm; (iii) is closed in its pathwise form by #552 — see M-3 — for the persistent-bias regime (`∑ η_t β_t² = ∞`), via the martingale-convergence route rather than a supermartingale bound, with the caveats recorded there (pathwise `hstep` plus `V ≥ 0`; countable-intersection bookkeeping not layered; real summability of increment norms for the L¹ variant); (iv) upper smoothness is a separate hypothesis, not derivable from `hsmooth`. The deterministic radius is no longer a `σ² = 0` result — `BiasedLimsup` gives the two-parameter split and the `4β²/μsc²` limit for every `σ² ≥ 0` — and the *stochastic* neighbourhood limsup is now assembled and proved by #552 (`StochasticLayer.lean`, `stoch_neighbourhood_limsup`), not still open. The `σ² > 0` biased case remains proved (`biased_multikrum_convergence_ae`, general `sigmaAgg`). #551 adds the fixed-centering centered-variance pair in a new section `CenteredVariance`: `condExp_centered_sq_id` (the identity `condExp ‖g - v‖² = condExp ‖g‖² - 2⟨v, condExp g⟩ + ‖v‖²`, no measurability hypothesis on the fixed `v`) and `noisy_sgd_centered_variance_le` (`condExp ‖g - v‖² ≤ σ²` from `hunbias_v` + `hvar_v`); the θ-indexed instance with centering `grad (θ ω)` is delivered **conditionally on `hident`** by #553 (`centered_variance_bound_of_ident` with `F := fun ω => grad (θ ω)`, plus `noisy_sgd_centered_variance_theta_indexed`) but remains **unconditionally blocked/open**, because Mathlib's a.e. lemmas carry null sets depending on `v`, the `hident`-free step needs a `v`-independent-null-set lemma or `[SeparableSpace E]` plus a uniform-continuity lemma, and the improved `condExp_bilin` route was attempted and does not close general-`ω` uniformity — an API uniformity limitation rather than a mathematical gap.

**M-3 · Biased convergence: the residual radius is now quantified (row 43).** **[read]** With
`∑ η_t β_t² < ∞` convergence to zero is proved; a *constant* nonzero bias makes the sum
diverge, and what survives is convergence to a quantified neighbourhood rather than to zero.
`BiasedConvergenceRadius.lean` names that radius for the deterministic recursion the biased
descent inequality drives, `v_{t+1} = (1 - η_t μsc/2) v_t + η_t²σ² + (2η_t/μsc)β²`:
`biasFloor_cancels` shows that at r = 4β²/μsc² the bias term cancels the contraction exactly,
leaving only the summable noise term (that algebra *is* the radius — the level at which the
drift vanishes), and `biasRecursion_tendsto_radius` proves the noiseless recursion converges
to exactly `4β²/μsc²`, using `prod_one_sub_tendsto_zero` (`∏ (1 - a_t) → 0` whenever
`∑ a_t` diverges, via `1 - x ≤ exp(-x)` and `squeeze_zero`). `radius_is_four_not_two` records
why the constant is 4 and not the `2β²/μsc²` used in earlier audit text: the contraction is
`1 - ημsc/2`, not `1 - ημsc`, because Young's inequality splits the strong-convexity budget
between the gradient term and the bias term, so halving the contraction doubles the fixed
point. The deterministic split is formalised in section `BiasedLimsup`
(`biasRecursion_error_step` / `_crude_bound` / `_tail_bound`,
`biasStep_prod_shift_tendsto_zero`, `biasRecursion_two_param_bound`,
`biasRecursion_tendsto_radius_noise`, tending to `4β²/μsc²` for **every** `σ² ≥ 0`, with
the old `σ² = 0` theorem kept). #551 supplies the deterministic half of the assembly —
`weightedAvg_tendsto`, the now-unconditional `corrSum_tendsto_of_weightedAvg`, and
`recursion_bound`. #552 supplies the stochastic half: `StochasticLayer.lean` proves
`hM_conv_of_bdd` / `hM_conv_of_l2bdd` (a.s. convergence of `M_t = ∑_{s<t} D_s` via Mathlib's
L¹ submartingale convergence, with L² feeding L¹ through `eLpNorm` monotonicity) and
`stoch_neighbourhood_limsup` — `∀ᵐ ω ∂μ, limsup_t V_t ω ≤ 4β²/μsc²` — from
`stoch_recursion_bound` + `biasRecursion_tendsto_radius_noise` +
`biasStep_prodFrom_tendsto_zero` + `hMconv`, with `_of_bdd` / `_of_l2bdd` variants. This
covers the persistent-bias regime (`∑ η_t β_t² = ∞`) without a supermartingale bound, so
the old `∑ b_t < ∞` requirement is no longer the obstruction. Caveats carried with the
result: the assembly is stated for the pathwise one-step descent `hstep` plus `V ≥ 0`, and
countable-intersection bookkeeping to a fully `forallᵐ`-scoped recursion is not layered;
`noiseMartingale_l1_bdd_of_increments` needs **real** summability of the increment norms;
`weightedAvg_tendsto` takes the stronger `∀ U` tail family. The θ-indexed centered-variance form is delivered conditionally on `hident` by #553 but remains unconditionally blocked/open (M-2); see the #553 status update. And any statement that
the real Multi-Krum rule satisfies a particular `β` — the bias is a hypothesis about the
aggregate, exactly as unbiasedness was. The `σ² > 0` case is not open: `biased_descent_inequality`
takes general `(hσ2 : 0 ≤ σ2)` and its bound includes `η^2 · σ2` (MultiKrumConvergenceBias.lean
lines 184–202), `biased_multikrum_convergence_ae` takes general
`(hsigmaAgg : 0 ≤ sigmaAgg)` with `diminishingStep^2 * sigmaAgg` in its step bound and
concludes `V → 0` a.s. (lines 297–312), and `biasNoise` carries general `σ2` with
`biasFloor_cancels` showing the noise cancels in the fixed point (BiasedConvergenceRadius.lean
lines 66–83). No `sigma2 = 0` restriction appears in those files.

**M-4 · The committee-assignment model is i.i.d. Bernoulli, and no production sampler exists
(rows 1, 17, 48).** **[read]** The Chernoff repair assumes independent Bernoulli committee
assignment; `docs/COMMITTEE_SELECTION_AUDIT.md` records that the Go assignment
(`internal/hbft/simulator.go`) is a deterministic seeded shuffle used only by tests, so rows
1 and 17 are demoted accordingly. Row 48 adds the arithmetic bias-monotonicity and the union
bound, with a machine-checked control showing an unbiased estimate can understate the tail.
The missing piece is a **without-replacement (hypergeometric) formulation**, which is the
model a real committee draw actually has, and which is provable from finite cardinalities
without any PMF infrastructure (see §4.7).

**Status (2026-12-23): the without-replacement formulation is now delivered.**
`HypergeometricCommittee.lean` and `CommitteeSamplingModel.lean` formalize the
c-subset model, the exact cardinality ratio, the Chernoff bound, the biased union
bound, and the `c=N` degeneracy; the only instantiation is a labeled hypothetical
N=1000/K=100/c=5/k=3 because no distinct production candidate-pool N is documented.
This section is retained as the design record; the delivered formulation supersedes the earlier M-4 record (see #711/#712). Remaining: adaptive corruption,
grinding, a Byzantine orchestrator, the computational VRF bridge, and a documented
non-degenerate parameter set.

**M-5 · Quorum-threshold (c-out-of-r) liveness: the general tail is now proved (row 10).** **[read]**
`QuorumLiveness.lean` supplies the c-out-of-r failure probability in two views: `quorumTailProb`
sums Mathlib's `PMF.binomial` over the actual `Fin (r+1)` support for "fewer than `c` of `r`
replicas are available" (a genuine probability, not a bare formula), and `quorumTailProbRat`
is the closed form over `ℚ` that row 10 already computes in. `quorumTailProb_zero` (c = 0
cannot fail), `quorumTailProb_one` (the c = 1 tail is `(1 - p)^r`) and
`quorumTailProb_one_eq_binomial_zero` identify row 10's all-fail case as the c = 1 instance
of this general tail, and `quorumTailProbRat_one_eq_chernoff` ties the closed form at c = 1
to row 10's `chernoff_bound`; `quorumTailProb_le_one` is the probability side, and
`quorumTailProb_mono_c` / `quorumTailProbRat_mono_c` prove failure monotone in the threshold
in both views. `quorumTailProbRat_witness` is the machine-checked understatement witness: at
r = 3, c = 2, p = 1/2 the quorum failure probability is exactly four times the all-fail value
row 10 bounds, so the c = 1 result is not a bound on quorum failure for any c > 1. Still not
claimed: no general-c equality lemma between the two views (proved at c = 1; equal for all c
by `PMF.binomial_apply`), no Chernoff/Hoeffding *bound* on the tail (row 10's
`chernoff_bound` remains the only quantitative bound, and it bounds c = 1), and monotonicity
in `r` only for c = 1 — general `c` needs a coupling argument.

### 3.4 Class F — float / real-number bridge

**F-1 · The Float↔ℝ bridge is conditional on a testbed (row 12).** **[verified]/[read]**
`Refinement/MultiKrum.lean` carries `FloatTestbedBridge` / `FloatTestbedBridgeRestricted` as
explicit structures, with `FloatOrderLaws` naming the non-NaN total-order laws. The audit
confirms the trust is confined to negative controls and testbed lemmas, not to
`krumScore_minimizer_iff_kNearestSqDistSum` or any other matrix-cited capstone.

The formulation issue is that the current framing asks for **exactness** and **order
reflection**, which cannot hold as unconditional facts about IEEE-754 (and `LinearOrder Float`
is outright *false*, not merely missing, because `NaN ≤ NaN` evaluates to `false`). The
correct formulation is an **error-bounded embedding**: a map `toReal : Float → ℝ` defined by
`toBits` decomposition, with theorems of the form
`|toReal (a + b) − (toReal a + toReal b)| ≤ ε · (|toReal a| + |toReal b|)` and a monotonicity
statement restricted to the non-NaN, non-subnormal domain. That is a provable statement, and
it is what the Krum score's argument actually needs.

**F-2 · `native_decide` is the only available route for closed Float goals at this pin.**
**[verified]** Lean core defines `Float.add`/`sub`/`mul`/`beq`/`decLt` as `@[extern] opaque`,
so `rfl`, `decide`, `norm_num` and `simp` cannot close `(1.0 : Float) + 2.0 = 3.0`. The
module documents this accurately. The remedy is F-1's formulation (prove on `ℝ`, keep the
embedding's error bound as the bridge) rather than more `native_decide`.

### 3.5 Class X — cross-language correspondence

**X-1 · Seven rows justify a Go↔Lean claim empirically (rows 12, 13, 14, 16, 19, 20, 42).**
**[read]** Lean cannot invoke Go, so the correspondence is exercised, not proved. The
strongest instances (12, 13) are exact-equality pins over exact arithmetic with six and four
pinned vectors respectively, plus a 2,000-case differential run for row 12. The weakest
(row 14) is formula-level because the runtime computes round bytes across a cgo boundary.
Row 16 and row 42 remain correspondence *by inspection of the definition*; the matrix says so
plainly. Go regression tests now pin the row 16 aggregate mean and the row 42 separation
negative/positive controls (P2.0), so the Go-facing behavior is tested, but the Lean↔Go
equality is still empirical, not a machine-checked cross-language proof.

**X-2 · Four rows out of 49 have a re-executable package.** **[read]**
`reports/refinement_coverage.md` maps all 49 rows to the four packages built this cycle
(`multikrum`, `rdp-accountant`, `pqc-oracle-trace`, `seeded-zk-weight`); 45 rows are marked
"Not re-executed here". This is the clearest measure of how much of the cross-language
surface is *currently re-checkable on demand* versus *asserted in prose*.

**X-3 · The byte-level decode layer of Ed25519 is not refined (row 28).** **[read]**
`dlpImplVerify` is the coordinate comparison performed once decoding succeeds; `decodePoint`,
the 64-byte layout and `sha512` are outside the refinement. So the runtime path
`crypto/ed25519.Verify` → coordinate check is only bridged from the coordinate check onward.

**X-4 · The production DP pipeline has no Lean model at all.** **[verified]/[read]**
`internal/dpmechanism` (mechanism, accountant, clipping, config, gaussian, noise, plan,
sampled — 15 files) and `internal/dpwire` (dpwire, ledger_file, observe, service, lock —
11 files) contain **zero** references in the traceability matrix (`grep -c 'dpwire\|dpmechanism'
proofs/FORMAL_TRACEABILITY_MATRIX.md` → 0). The Lean DP work (rows 2, 13, 34, 35, 37, 39, 44)
is about the RDP *algebra* and the accountant *ledger surrogate*; nothing in Lean models
`clip → calibrate → noise → account → release`. `docs/DP_RELEASE_BOUNDARY.md` correctly
states this is a design spike and that no production path is DP — so this is a documented
non-claim rather than an over-claim, but it is the largest un-modeled production surface in
the repository.

**X-5 · `internal/dpwire` is not wired into any path.** **[read]** Same document: the
recommended v1 path "is additive and is not wired into any path in this spike". A model of an
unwired component would be valuable as a *specification* for the wiring, but it cannot be a
refinement of a live path until the wiring lands.

---

## 4. Proper formulations for the empirical→Lean work

This section is the research answer: for each class of gap, the *formulation* that makes the
claim machine-checkable or honestly bounded, with the state of the art it comes from. The
guiding rule from the repository's own skill is applied throughout: a hypothesis stated as an
opaque `Prop` that nothing references is a place where a proof is hiding; and a plan item
whose scope is wrong must be named as not deliverable, not shipped under the requested name.

### 4.1 Refinement and data refinement (already the repo's pattern — keep it)

The repo's `Refinement/` modules are the right shape: an independently defined spec function,
an impl predicate that mirrors the Go source, and a theorem relating them. The formulation
discipline that must be enforced mechanically:

- the spec must **not** be the impl expression (else the theorem closes by `rfl` and refines
  nothing) — this defect has already been found and fixed twice in this tree (rows 14, 27, 28);
- the theorem's conclusion must not be its own hypothesis (`exact hh` is a valid proof of
  nothing);
- the conclusion must not be satisfiable without the hypotheses (`∃ a, pk = a` is discharged
  by `a := pk`).

**Acceptance test for every refinement row:** the spec's definition site is a different file
from the impl's, and the theorem's conclusion mentions at least one quantity the hypotheses
do not.

### 4.2 Cross-language correspondence — three escalating formulations

The honest menu, cheapest first:

**(a) Differential / model-based testing with shrinking and mutation analysis.**
This is the correct formalization of what the repo does today by hand. The published
framework is *Diffo* (arXiv 2612.15219), which audits a formalization against an original
implementation by pairing every executable Lean definition with its counterpart, validating
harnesses against silent agreement, running property-based differential testing, and
classifying discrepancies against proved theorems; *Aqueduct* (arXiv 2610.30188) does the
same for C/C++/Go/Rust→Lean migrations with coverage-guided fuzzing and mutation analysis.
The formulation to adopt:

- one *correspondence record* per row: `(lean_def, go_symbol, generator, corpus, shrinker, mutation_score)`;
- a differential harness that runs both sides on the same generated input and **shrinks** each
  divergence to a minimal counterexample (the repo's current pinned vectors cannot shrink);
- mutation analysis over proof-stripped Lean copies to measure whether the corpus actually
  exercises the branches the theorem claims.

This does **not** produce a machine-checked equality. Its value is that it converts "seven
pinned vectors passed" into "the model and the runtime agree on a corpus that kills N of M
mutants", which is an auditable, bounded, regenerable claim — and it is a gate that can fail.

**(b) Trace-semantics refinement.**
The repo already owns the embryo of this: `TraceValidator/HierarchicalBFT.lean` and
`TraceValidator/RDPAccountant.lean` are interpreted Lean programs that replay Go-produced
JSONL traces and print per-event `OK` counts. The formal upgrade is:

- define the model as a predicate on traces, not as a function on single inputs:
  `TraceOk : List Event → Prop`;
- prove the Go state machine's transition relation preserves `TraceOk` (a safety-invariant
  proof over the transition system);
- make the validator a *conformance check* against that predicate, so a trace that violates
  `TraceOk` fails CI.

This is the only route that yields a genuinely machine-checked statement about the runtime's
observable behaviour without translating the source. The framework to copy is *Veil*
(Lean-embedded transition-system verification with bounded model checking and SMT discharge,
evaluated on Paxos and Stellar).

**(c) Verified translation or direct Go verification.**
Two published patterns:
- **Gobra** (ETH Zürich; separation logic → Viper → Z3) verifies annotated Go directly:
  memory safety, crash safety, data-race freedom and user-supplied contracts, applied to
  WireGuard and the SCION border router. The combined pattern — Gobra proves the Go code,
  Lean proves the arithmetic lemmas out of Gobra's scope — is exactly what
  arXiv 2606.05796 does.
- **Go→Lean translation validation** via the Go SSA form (the `formal.land` Go→Coq effort
  targets SSA for the same reason), or the *Aqueduct* migration pattern. Note the framing:
  translation validation checks each translation, not the translator; and a translator leaves
  the translation↔spec bridge unproved unless you also prove refinement.

For this repository the highest-value target for (c) is not the whole runtime but the four
functions whose contracts are already written in Lean: `MultiKrumSelect`/`MultiKrumAggregate`,
the RDP accountant ledger, `Ledger.TransferWithControls`, and the verifier dispatch. Gobra
contracts for those, with the Krum-score inequality and the RDP conversion imported from Lean
as axioms in the Viper encoding, would turn rows 12, 13 and 15 from empirical into
machine-checked.

### 4.3 Cryptography — adopt game-based Lean libraries instead of re-deriving

The formulation change is to stop treating "Mathlib has no X" as the boundary and start
treating *external Lean cryptography libraries* as dependencies:

- **VCVio** (`Verified-zkEVM/VCVio`) — oracle computations, probability semantics, program
  logic and cryptographic games, built on Mathlib. This is the formulation that fixes C-3:
  the uniform-challenge abstraction becomes a real function-space random oracle, and the
  Pointcheval–Stern rewind-at-the-forgery-query argument becomes expressible, recovering the
  `ε²/q_H` loss. It also gives a game-hopping framework in which `SchnorrUF_CMA*` and
  `Ed25519UF_CMASecurity` can be restated rather than re-proved.
- **ArkLib** (`Verified-zkEVM/ArkLib`) — formally verified arguments of knowledge with
  generic composition/lifting theorems. The `WeightUpdateCircuit` relation becomes an ArkLib
  reduction, so the composition from circuit relation to argument-of-knowledge is inherited
  rather than restated.
- **Bailey–Miller linear-PCP SNARK framework** (`github.com/BoltonBailey/formal-snarks-project`)
  — mechanized soundness for Groth16 and five other linear-PCP SNARKs in the **algebraic
  group model**. The formulation for C-1: express `WeightUpdateCircuit` as a linear PCP, take
  the AGM as the model assumption, and obtain knowledge soundness from the framework's
  decision procedure. If the dependency cannot be adopted, the honest fallback is to state
  the AGM as an explicit **structure** passed at the theorem (the same move that made
  `Ed25519GroupLaws` honest) rather than leaving the row's Notes saying "not formalized".

**What must not happen** (the repo already gets this right, keep it): substituting an
identity hash for MiMC to make the preimage existential trivially true, or shipping a
differently-scoped theorem under the requested name.

### 4.4 Float — an error-bounded embedding, not an exact homomorphism

Formulation to adopt for F-1/F-2:

```
def toReal : Float → ℝ          -- by toBits decomposition: sign · mantissa · 2^exp
theorem toReal_add_error (a b : Float) (ha : ¬a.isNaN) (hb : ¬b.isNaN) :
    |toReal (a + b) − (toReal a + toReal b)| ≤ 2^-52 * (|toReal a| + |toReal b|)
theorem toReal_le_of_le (a b : Float) (h : a ≤ b) (hn : ¬a.isNaN) (hn' : ¬b.isNaN) :
    toReal a ≤ toReal b
```

Every finite binary64 is exactly `m · 2^e` with `|m| < 2^53`, so `toReal` is exact and the
only inexactness is in the operations — which is precisely what an error bound expresses. The
existing `FloatTestbedBridge` hypotheses then become *theorems for the operations the Krum
score uses*, and the Krum bound composes as
`|krumScore_go − krumScore_real| ≤ ε·(n·C²)`, which is the statement the row actually needs.

If a library port is preferred over a bespoke development, the Lean 4 ports of Flocq are
`FloatSpec` (Beneficial-AI-Foundation, Lean 4 + Mathlib), `FloatLib` (arXiv 2609.19352) and
`FLoPS` (arXiv 2602.15965, P3109). Lean's own reference notes are explicit about the correct
discipline: the built-in `Float` model "is not intended to serve as the basis for a more
extensive floating-point library… implement a suitable model, prove the equivalence of its
operations to this model, and then transfer lemmas using the equivalence."

### 4.5 Probabilistic distributed protocols — transition systems plus martingale rules

Formulations for M-2/M-3/M-4 and the BFT rows:

- **Almost-sure termination / convergence** — the supermartingale route the repo already uses
  (`supermartingale_convergence_ae`) is the right one and is backed by published proof rules:
  *Caesar* / *HeyVL* weakest-preexpectation calculus, and the POPL '26 rule for **fair
  almost-sure termination of distributed systems** (martingale-based termination combined
  with weak fairness), evaluated on Ben-Or's protocol and graded binary consensus under crash
  and Byzantine faults. Adopting that rule shape is the formulation for quantifying M-3's
  biased-convergence radius: the rule's premises are exactly the `a_t`/`b_t` summability
  conditions the repo already bundles. (#552 instead assembles the limsup via the unweighted
  martingale's a.s. convergence plus the deterministic recursion, so the summability-based rule
  is not required for that statement; it remains the natural route for the expectation and
  supermartingale variants.)
- **Protocol safety** — *Veil*'s transition-system-in-Lean formulation (specify the system and
  its spec in a small imperative language, model-check bounded instances with Lean tactics,
  discharge VCs with SMT). This is the formulation for the hierarchical-BFT composition and
  the guard/precondition rows (1, 17, 29), where the current work is a hand-built counting
  argument.
- **Randomized composition** — *pointed probabilistic forward simulations* (FSTTCS 2026)
  nest a weak simulation inside a probabilistic forward simulation so that safety and
  almost-sure termination are proved compositionally; the paper's case study is an
  asynchronous Byzantine agreement protocol. The formulation matters because the repo's
  hierarchical composition is exactly a compositional claim, and the current disproof
  (`hierarchical_composition_counterexample`) plus the `fractionSafe` repair
  (`fractionSafe_node_of_forall`) are the two halves of a simulation argument.

### 4.6 Sampling with a real committee draw — the hypergeometric formulation

**Status (2026-12-23): delivered, not planned.** The hypergeometric formulation is now
proved in `HypergeometricCommittee.lean`/`CommitteeSamplingModel.lean` (exact cardinality
ratio, Chernoff bound, biased union bound); this section is retained as the design record; it is superseded by the delivered formulation in #711/#712.
The remaining work is the adversarial/computational bridge, not the basic cardinality formulation.

For M-4, the i.i.d. Bernoulli model is the wrong model for a without-replacement draw and is
*optimistic*. The correct formulation needs no PMF machinery:

```
/-- A committee is a c-subset of the N participants; k of the K Byzantine participants land in it. -/
def committeeIsBad (N K c k : ℕ) : Prop := k * 2 ≥ c        -- any threshold you like
theorem hypergeometric_tail (N K c k) :
    {S ∈ (Finset.univ.powersetCard c) | byzIn S = k}.card * Nat.choose N c
      = Nat.choose K k * Nat.choose (N - k) (c - k)
```

i.e. state the tail as an explicit **cardinality ratio**, prove it by counting injections
(`Finset.card_le_card_of_injOn`, the technique already used for the forking lemma), and then
take a union bound over committees. Precedent: the Lean formalization of Graham's
rearrangement conjecture derives hypergeometric tail bounds from Hoeffding's inequality for
sampling without replacement, with the tails stated over `Finset.powersetCard`. Mathlib at
this pin has no packaged hypergeometric PMF, and it does not need one for this formulation.
A negative control is available for free: exhibit a population where the i.i.d. model's bound
is *below* the true without-replacement probability, so the model substitution is
machine-checked as load-bearing (row 48's `bias_breaks_unbiased_chernoff_bound` is the
prototype).

### 4.7 DP mechanism pipeline — model the release, not just the accountant

For X-4, the formulation is a release predicate, not an arithmetic ledger:

```
structure DPRelease where
  clip      : Vector → Vector            -- norm ≤ C
  query     : Vector → ℝ                 -- fixed, data-independent denominator
  noise     : ℝ                          -- calibrated to query sensitivity
  released  : ℝ
structure ReleaseModel where
  sensitivity_bound : ...
  calibration       : ...                -- noise scale ≥ sensitivity·√(2 ln(1.25/δ))/ε
theorem release_is_dp (M : ReleaseModel) (hclip : ...) (hcal : ...) :
    MechanismIsDP M ε δ
theorem release_fails_closed (M : ReleaseModel) (hbudget : ¬ M.withinBudget) :
    ¬ M.releases
```

The value of this is that it turns `docs/DP_RELEASE_BOUNDARY.md`'s three-part definition of a
DP release path (clipped input, calibrated noise, accounting recorded *before* the release)
into a machine-checkable predicate, and it makes the "the ZK circuit is not the DP mechanism"
boundary a *theorem* rather than a paragraph. `SampCert` (Lean, verified implementations for
DP: discrete Laplace/Gaussian, RDP/zCDP) is the reference for the sampling side.

---

## 5. What "full formal verification" can and cannot mean here

Worth stating before the roadmap, because the phrase is doing a lot of work:

**Achievable:**
1. A Lean development with **zero unaccounted trust** — every assumption an explicit
   structure or `Prop` at its use site, every toolchain trust listed and justified, and a gate
   that fails when either changes.
2. **Machine-checked models** of every protocol component, with the model↔runtime boundary
   stated per row.
3. **Machine-checked cross-language correspondence for the security-critical paths** — via
   trace-semantics refinement, verified translation, or Gobra contracts with Lean lemmas.
   This is achievable for a bounded set of functions, not for the whole binary.
4. **Independent formal review** of the above, which is a procurement problem, not a proof
   problem.

**Not achievable by this repository alone, and must stay explicit non-claims:**
1. A proof about the *deployed Go binary* end to end. Lean models are about models; the
   runtime gap is closed per-function by (3), never globally.
2. Groth16 knowledge soundness without an AGM/SRS model — that is a cryptographic assumption
   even in the mechanized literature.
3. Collision resistance of a concrete hash, or discrete-log hardness. These are assumptions,
   not theorems, and the repo already treats them as such.
4. Anything about the production curve/library stack (Go's `crypto/ed25519`, gnark) by virtue
   of the Lean models.

---

## 6. Roadmap to full coverage

Sequenced so that each phase is independently reviewable, closes the cheapest gaps first, and
never lets a phase's residual block another phase. Per phase: deliverables, the formulation,
the acceptance test, the risk, and what it does not establish.

### Phase 0 — Gate and claim-surface integrity (1–2 days; no new mathematics)

| ID | Deliverable | Acceptance test |
|---|---|---|
| P0.1 | A **trust gate**: generate a probe from the matrix's 610 cited symbols, `#print axioms` each against the built library, and fail if any reports `*_native.native_decide.ax_*` outside an explicit allowlist carrying a justification string. | Gate fails when `native_decide` is added to a capstone; passes on the current tree with the 8 entries from §1.4 listed. |
| P0.2 | A versioned amendment to `docs/CLAIM_BOUNDARY_V1.md`: replace the unqualified "axiom-free and sorry-free" with the precise statement (no `sorry`, no hand-written `axiom`; eight declarations carry the `native_decide`/`Lean.ofReduceBool` toolchain trust, all negative controls or testbed lemmas, enumerated). Amend the `AUDIT_ASSURANCE_STATUS.md` formal-verification row in the same pass. | `grep` of the boundary doc reconciles with the P0.1 allowlist; no doc claims zero trust. |
| P0.3 | Resolve **G-3**: for `AffinePointGroupLaws` and `DescentInequalityFiltered`, either import them from the root (after a name-clash check against the existing `LeanFormalization` namespace) and give them matrix rows, or move them to `proofs/quarantined/` with a README rationale. | Every file under `LeanFormalization/` has a `.olean` and is either root-reachable or quarantined; a gate asserts it. |
| P0.4 | Strip the 54 in-source `#print axioms` lines (G-5) and let P0.1's generated probe replace them. | Source scan for `^#print axioms` in library modules returns 0. |
| P0.5 | Make the RFC 8032 evidence real: convert `Ed25519Test.lean` from assertion-free `#eval` into a checked artifact — a `lake env lean --run` script that exits non-zero on a `false` vector, or a Go-side test over the same vectors — and wire it into CI. Failing that, remove the citation from the eight rows that name it. | CI fails when a vector is tampered with; the eight rows cite a runnable artifact or none. |
| P0.6 | Fix **G-4**: correct the three dangling `DescentInequalityFull.descent_inequality_derived` citations, or rename the theorem to match. | No citation names a declaration absent from the cited module. |
| P0.7 | Fix **G-6**: replace row 7's `Verified` with a taxonomy status and add the `CLAIM_TRANSITIONS.md` entry. Extend `lint_formal_proof_claims.py` to *reject* out-of-taxonomy labels rather than allowlisting them. | Row 7 parses against the taxonomy; a seeded novel label fails the lint. |
| P0.8 | Record the boundary generator's keyword-matching limitation (G-7) in the generated doc's own header, so the derived count is not read as coverage. | Header states the derivation method and its failure mode. |

Phase 0 changes no theorem. It makes the claim surface equal to the artifact, which is the
precondition for everything else being trustworthy.

### Phase 1 — Close the Mathlib-reachable mathematical gaps (4–8 weeks)

| ID | Deliverable | Formulation | Acceptance test |
|---|---|---|---|
| P1.1 | Correlated multivariate Gaussian RDP (M-1, MAJOR_WIN A.3 item 1 + packaging). | Define `mvGaussianDensity μ Σ x` with `Matrix.PosDef Σ` as an explicit hypothesis (not opaque); factor `Σ = B * B` via the continuous functional calculus (`Matrix.PosSemidef.det_sqrt` gives `(CFC.sqrt A).det = RCLike.sqrt A.det`; `CFC.exists_sqrt_of_isSelfAdjoint_of_quasispectrumRestricts` supplies existence). **Correction (2026-12-14, superseded by #543):** the roadmap originally cited `CFC.sqrt_mul_sqrt_self` and `Matrix.PosDef.sqrt`; those do not exist in this Mathlib (v4.30.0-rc2), but `CFC.sq_sqrt` (`CFC.sqrt a ^ 2 = a` for `0 ≤ a`) does -- it sits in a `sqrtDeprecated` section at `Mathlib/Analysis/Matrix/Order.lean:130-132`, which uses it to prove `inv_sqrt` -- and `Matrix.PosSemidef.det_sqrt` is stateable once `open scoped MatrixOrder` is opened. With `CFC.sq_sqrt`, `S = (CFC.sqrt S)·(CFC.sqrt S)` is closed for arbitrary `Matrix.PosDef S`, so that instantiation is no longer the open part (see #543). Prove `∫ exp(-½ ∑ᵢ((B *ᵥ x)ᵢ)²) dx = (2π)^(n/2)/|det B|` (row 44 already does this) and compose to `D_α = (α/2)·μᵀΣ⁻¹μ`. **Delivered (#540–#546):** `mvGaussianDensity` with the explicit `Matrix.PosDef` hypothesis and the `B*B` forms (#540), the shifted-mean diagonal recovery `gaussianRDPMeasure_diagonal_recovered` (#541), the correlated identity `gaussianRDPMeasure_correlated_of_mul_mul` / `_correlated_mulMul` (#542), the arbitrary-`Matrix.PosDef S` instantiation via `B := CFC.sqrt S` and `CFC.sq_sqrt` (#543), plus -- #545 -- the KL wrapper `renyiDivergenceMeasureKL`, the centred mean-zero integral `integral_dotProduct_mul_mvGaussianDensity` (proved by the `x ↦ -x` symmetry, no `Integrable` hypothesis), the pointwise log-ratio `log_div_mvGaussianDensityWithMean` and `dotProduct_mulVec_transpose` are all in. **Proved (#546):** the `α = 1` KL identity and hence the unconditional `α = 1` theorem `gaussianRDPMeasureKL_of_posDef`, the previously missing `Integrable` lemma being supplied by `integrable_gaussian_mul_lin_isotropic` / `integrable_mvGaussianDensity_mul_lin` (the latter via the `x ↦ (CFC.sqrt S)⁻¹ x` change of variables), with `integral_mul_log_mul_div_centred` giving `renyiDivergenceMeasureKL (N(0,S)) (N(mu,S)) 1 volume = 1/2·(mu ⬝ᵥ S⁻¹ *ᵥ mu)`. The shifted-mean variant `∫ x, N(mu,S)(x) * x dx = mu` is proved by #547
(`integral_mul_mvGaussianDensityWithMean`, via the translation and the centred
mean-zero lemma). **#548:** the shifted-mean KL identity `integral_mul_log_mul_div_shifted` (`∫ x, N(mu,S)(x) * log (N(mu,S)(x) / N(0,S)(x)) dx = 1/2·(mu ⬝ᵥ S⁻¹ *ᵥ mu)`), its negated log-ratio `log_div_mvGaussianDensityWithMean_neg`, the shifted-density integrability lemmas (`integrable_mvGaussianDensityWithMean`, `_mul_lin`), and the unconditional KL-aware shifted `α = 1` theorem `gaussianRDPMeasureKL_of_posDef_shift`. | `#print axioms` standard-only; a negative control at singular `Σ`; the diagonal case recovered as a specialisation of the general theorem. |
| P1.2 | Derive the descent lemma (M-2) from smoothness + convexity instead of hypothesising it. **(Mostly done, #539):** `Smooth`, `smooth_one_step_bound`, `smooth_descentStep_form`, `descentStep_eq_shape_of_eq_sigma2_g2` and the `not_smooth_fourth_power` negative control are in `Theorem6MeasureTheoreticConvergence.lean`; the expectation bridge between the pointwise `ℝ` bound and the `ℚ` arithmetic `g2` was the remaining piece until #549. #548 adds the cast `convergence_rate_uniform_via_real`, which shows the `ℚ` rate bound is the cast of the `ℝ` one given the telescoped inequality (`TelescopedDescent`); it does not supply the inequality itself. #549 supplies the expectation bridge itself: `PerRoundInequality` / `PerRoundIntegral` (the ambient a.s. per-round inequality and its expectation form, for all `t`), `per_round_of_ambient`, `perRoundIntegral_of_ae`, the derived `telescope_per_round_integral` (`ημsc·∑_{t<T} A t ≤ A0 − AT + T·η²·σ²`), `mean_distance_rate` and `expectation_bridge`; `DescentStepReal` + `rate_from_descent_step` give the gradient-norm rate at the averaged gradient norm, still with `DescentStepReal` as a premise. The negative result `per_round_inequality_does_not_imply_gradient_rate` shows the per-round inequality does not imply it (`8 < 16` on a deterministic one-round ℝ witness with all structural hypotheses holding with equality), so the missing premise is the corrected step, not algebra — and #550 showed that premise is itself false: `DescentStepReal` with coefficient `-η‖∇f‖²` fails (`descent_step_real_coefficient_gap`, the `f = x²` witness), the correct coefficient is `-η(1 - ηL/2)` (`sgd_one_step_gradient_descent`), `rate_from_corrected_descent_step` gives `2D/(Tη) + ηLσ²`, and `rate_from_deterministic_smoothness` is unconditional with constant `2D/(Tη)`. #553 adds the noisy telescoping rate (12 declarations): the corrected-coefficient form `2(f(θ_0)-f*)/(Tη) + ηLσ²` mirroring `rate_from_corrected_descent_step`, the per-round/integral/expectation assemblies (`noisy_per_step_condExp`/`_pointwise`, `noisy_per_step_integral_of_condExp`, `noisy_rate_from_condExp`, `noisy_rate_from_noisy_one_step(_condExp)`), and `noisy_rate_unhalved` only under the unattainable coefficient-`1` hypothesis; it also adds the conditional θ-indexed centered-variance pair (`centered_variance_bound_of_ident` / `noisy_sgd_centered_variance_theta_indexed` on `hident`), while the unconditional θ-indexed form remains open. | Replace the hypothesis with `SmoothLipschitz f L` + `ConvexOn ℝ univ f` + the variance bound; prove the one-step bound by the standard `f(y) ≤ f(x) + ⟨∇f x, y-x⟩ + (L/2)‖y-x‖²` expansion. | `rate_from_descent_step` still takes the corrected step as a premise (the false `-η` form is refuted, not discharged), and the ℚ `convergence_rate_uniform` still takes `DescentLemmaHypothesis`; the negative controls are `not_smooth_fourth_power`, `per_round_inequality_does_not_imply_gradient_rate` and `descent_step_real_coefficient_gap`. |
| P1.3 | Quantify the biased-convergence radius or prove divergence for constant bias (M-3). **Done, #536.** | Either `∃ r, V_t → r` with `r ≤ (4β²)/(μsc²)` or the negative result; state which. (The original formulation said `2β²/μsc²`; corrected — `4β²/μsc²` is the machine-checked fixed point, `radius_is_four_not_two`.) | The theorem's conclusion names the radius; the constant-bias case is either bounded or refuted, not merely "unquantified". |
| P1.4 | Quorum-threshold (c-out-of-r) liveness (M-5). **Done, #535.** | `PMF.binomial` tail sum over `Finset.Icc c r`, using `PMF.binomial_apply`; prove monotonicity in `r`. | The c-out-of-r probability is proved, not just the all-fail case; `chernoff_bound_eq_binomial_zero_prob` becomes a corollary. |
| P1.5 | Hypergeometric committee model (M-4, §4.6). | Cardinality-ratio formulation over `Finset.powersetCard`; union bound over committees. | The tail is proved; a machine-checked witness where the i.i.d. model's bound is below the without-replacement probability. |

Risk: P1.1 is the only item with a genuine search cost, but the shape of it changed
with #543/#545/#546/#547/#548 -- the density, normalisation and correlated cases are delivered,
the missing Mathlib integrability lemma (Gaussian times a linear form) was supplied by
#546, the `α = 1` side is closed, the shifted first moments are #547 and the shifted-mean
KL identity and shifted `α = 1` theorem are #548, so P1.1 is complete. P1.2's
expectation bridge is now in (#549): the `ℚ` theorem, the `ℝ` analogue, the `ℝ` → `ℚ`
cast (`convergence_rate_uniform_via_real`), the ambient per-round inequality, its
expectation form, the derived telescope and the mean-distance rate are all delivered.
What remains is not the telescoping and not the identification: #550 refuted the identification
(`DescentStepReal` as stated is false, with a machine-checked witness) and supplied the
premise-free deterministic rate `rate_from_deterministic_smoothness`. The remaining items are
(i) the noisy corrected-coefficient one-step step with the variance term is **narrowed, not closed**: #553 delivers the per-round/integral/expectation telescoping (`noisy_per_step_condExp`/`_pointwise`, `noisy_per_step_integral_of_condExp`, `noisy_rate_from_condExp`, `noisy_rate_from_noisy_one_step(_condExp)`) conditional on the per-step inequality, but deriving that inequality from the ambient smoothness/convexity/variance bundle remains open; (ii) the pointwise
gradient-norm expectation `g2 = E‖∇f‖²` against the averaged gradient norm, (iii) the stochastic
neighbourhood `limsup` in the persistent-bias regime (`∑ η_t β_t² = ∞`) — #551 supplies the
deterministic half (`weightedAvg_tendsto`, the unconditional `corrSum_tendsto_of_weightedAvg`,
`recursion_bound`) and #552 supplies the stochastic half (`StochasticLayer.lean`: `hM_conv_of_bdd` /
`hM_conv_of_l2bdd` and the assembly `stoch_neighbourhood_limsup`, with the pathwise-`hstep`+`V≥0`
and countable-intersection caveats) — and (iv) upper smoothness as a separate hypothesis rather than
something derivable from `hsmooth`; (v) the θ-indexed centered-variance form (`condExp ‖g - grad (θ ω)‖²`)
is delivered **conditionally on `hident`** by #553 (`centered_variance_bound_of_ident` with `F := fun ω => grad (θ ω)`, plus `noisy_sgd_centered_variance_theta_indexed`), but the **unconditional `hident`-free form remains OPEN/BLOCKED**, not by mathematics but by Mathlib's null-set uniformity when the centering
varies with the outer variable — `condExp_bilin_of_stronglyMeasurable_left` gives the pull-out, the
improved `condExp_bilin` route was attempted and does not close general-`ω` uniformity, and the unconditional step still needs a `v`-independent-null-set lemma or `SeparableSpace` + uniform continuity. P1.2 is
no longer routine convex analysis at its original statement: that statement is false.

### Phase 2 — Ed25519 curve group law (6–10 weeks)

| ID | Deliverable | Formulation | Acceptance test |
|---|---|---|---|
| P2.1 | Unconditional associativity of `affineAdd` on the on-curve domain. | Route (a): discharge the 20 `AffineAssocConditions` from `y ≠ 1`, `x ≠ 0`, on-curve equations and canonical coordinates, using the already-proved `edwards_y_ne_one_of_x_ne_zero` and `edwards_denoms_ne_zero`. Route (b): prove `edwardsToMont`/`montgomeryToEdwards` are mutually inverse **and** addition-compatible (`edwardsToMont_eq_montAdd_of_complete` is already proved at field level), then transport `WeierstrassCurve.Affine.Point.instAddCommGroup` through a homomorphism — note that a birational point map alone does not transfer the group law. | `affineAdd_associative_of_complete` becomes `affineAdd_associative` with no `AffineAssocConditions` argument; `#print axioms` standard; the existing violator controls retained. |
| P2.2 | Discharge `congMul` and `injective` for `affineScalarMulImpl`. | Both follow from `[L]B = O` with `L` prime and scalar multiplication being a bijection on `⟨B⟩`; needs P2.1 plus the fold-level laws in `Ed25519ScalarMulStructure.lean`. | The two laws are theorems, not structure fields; a control at a composite modulus where injectivity fails. |
| P2.3 | Migrate rows 26/33 from the refuted unrestricted `Ed25519GroupLaws affineBase` to the canonical mod-L bundle (`CanonicalGroupLaws` with `instG`/`hadd`) and restate the capstone. | Compose P2.1/P2.2 with the existing `verificationEquation_iff_ModEq` bridge. The unrestricted bundle is refuted (`ed25519GroupLaws_unrestricted_false`), so merely deleting it is not enough: the non-vacuous capstone must use canonical exponents in `[0,L)`. The remaining hardness hypothesis is the per-key bound `DLPHardBoundAt dlL t ε` with `ε < 1`; `SchnorrDLHard` is unsatisfiable and is not a hypothesis. | The canonical-capstone theorem takes no unrestricted group-law argument; rows 26/33 record the applicable status with a `CLAIM_TRANSITIONS.md` entry, and a false vector still fails `Ed25519Test.lean` via the required CI gate. |

Risk: high — this is the single largest proof-engineering item in the repo and the one most
likely to require a new lemma about `affineScalarMulImpl`'s fold. The payoff is that two rows
lose their most-cited assumption.

### Phase 3 — Cryptography with external Lean libraries (8–16 weeks)

| ID | Deliverable | Formulation | Acceptance test |
|---|---|---|---|
| P3.1 | Adopt `VCVio` as a Lake dependency; restate the Schnorr/Ed25519 games in its oracle/probability semantics. | Replace the uniform-challenge abstraction with VCVio's function-space random oracle; express the rewind at the forgery's own query; recover the Pointcheval–Stern `ε²/q_H` loss. | A UF-CMA theorem whose RO model is a function space, with the `q_H` loss present; the uniform-challenge versions retained as corollaries. |
| P3.2 | Adopt `ArkLib` for argument-of-knowledge composition. | Express `WeightUpdateCircuit` as an ArkLib reduction so composition/lifting is inherited. | The circuit relation composes inside ArkLib's framework; rows 21/22 restated. |
| P3.3 | Groth16 knowledge soundness. | Express the circuit as a linear PCP and adopt the Bailey–Miller AGM framework; if adoption fails, state the AGM as an explicit structure at the theorem. | Either a knowledge-soundness theorem in the AGM, or a row whose Notes say "AGM is an explicit structure, listed as a standing assumption" — never "not formalized" while the framework exists. |
| P3.4 | MiMC collision resistance (C-4). | Named `Prop` + written reduction sketch (MAJOR_WIN A.1 step 3) + randomized differential pinning against gnark-crypto (step 2). | The `Prop` is a hypothesis at the theorems that need it; randomized vectors replace fixed literals in the correspondence package. |

Risk: dependency integration (toolchain pins, Mathlib version alignment) is the main cost;
`VCVio`/`ArkLib` pin their own Mathlib revisions, which may conflict with `v4.30.0-rc2`.
Budget a version-negotiation spike before committing to P3.1/P3.2.

### Phase 4 — Cross-language correspondence: from empirical to machine-checked (6–12 weeks)

| ID | Deliverable | Formulation | Acceptance test |
|---|---|---|---|
| P4.1 | A machine-readable **correspondence ledger**: one record per row (`lean_def`, `go_symbol`, generator, corpus hash, shrinker, mutation score, last-run date). | §4.2(a). | Every row with a Go-facing claim has a ledger record; a stale record (code changed, ledger not) fails a gate. |
| P4.2 | Differential harness with **shrinking** and **mutation analysis** for the executable Lean defs. | Diffo/Aqueduct pattern. | Each of rows 12, 13, 14, 16, 19, 42 reports a mutation score, not a vector count. |
| P4.3 | **Trace-semantics refinement** for the two protocols that already emit traces. | §4.2(b): `TraceOk : List Event → Prop`, a preservation proof over the Go transition relation, and the existing `TraceValidator/*` re-run as a conformance check. | `lake env lean --run TraceValidator/<Name>.lean <trace.jsonl>` fails on a trace violating `TraceOk`; the preservation theorem is machine-checked. |
| P4.4 | **Gobra contracts** on the four security-critical Go functions. | §4.2(c): Gobra for memory safety, data-race freedom and functional contracts; Lean lemmas (Krum-score inequality, RDP conversion) imported into the Viper encoding. | `gobra` verifies the annotated functions in CI; rows 12, 13, 15 move from `empirically_verified_*` to a machine-checked refinement status. |
| P4.5 | Float error-bounded embedding (F-1/F-2). | §4.4: `toReal : Float → ℝ` by `toBits`; error bounds and domain-restricted monotonicity; compose into the Krum bound. | The `FloatTestbedBridge` hypotheses become theorems for the operations the score uses; the two `native_decide` Float controls are replaced by kernel proofs where the error bound suffices. |

Risk: P4.4 requires a JVM/Scala toolchain (Gobra ships as a jar) and is the first non-Lean,
non-Go dependency in the repo. Scope it to four functions; do not attempt the runtime.
P4.3 is the highest value-per-effort item in this phase because the validator infrastructure
already exists.

### Phase 5 — Production paths (6–10 weeks)

| ID | Deliverable | Formulation | Acceptance test |
|---|---|---|---|
| P5.1 | Model the DP release pipeline (X-4). | §4.7: a `DPRelease`/`ReleaseModel` pair with clipping, calibration, accounting and a fail-closed budget check; a `MechanismIsDP` theorem and a `release_fails_closed` theorem. | The Lean model is the specification for `internal/dpmechanism` + `internal/dpwire`; the three-part definition in `docs/DP_RELEASE_BOUNDARY.md` becomes a predicate; the "ZK is not DP" boundary is a theorem. |
| P5.2 | Refine the Ed25519 decode layer (X-3). | State the decode spec (`decodePoint`, 64-byte layout, `sha512` length) and prove injectivity; then extend `Refinement/DLP.lean` from the coordinate check backward to the byte input. | `dlp_impl_refines_spec` consumes bytes, not decoded coordinates; the decode is proved injective. |
| P5.3 | Prove the seeded PRF is not a DP mechanism. | A negative theorem: there exists a pair of adjacent datasets whose seeded-noise outputs are identical, so the mechanism is not `(ε,δ)`-DP for any finite `ε`. | The non-claim in `docs/ZK_SEEDED_PRIVACY_ADVISORY.md` becomes machine-checked. |

### Phase 6 — Assurance (external; not closable by this repository)

The two `None` rows in `docs/AUDIT_ASSURANCE_STATUS.md` — independent external security audit
and independent formal review — move only when a named engagement completes. The deliverable
that makes that engagement cheap is a **formal-review packet**: the Phase 0 gates' output, the
Phase 4 correspondence ledger, the `#print axioms` table for every capstone, and a
one-command reproduction. The repository already has `docs/REVIEW_KIT.md` and
`docs/EXTERNAL_AUDIT_SCOPE.md` as the starting shape; they should be regenerated from the
Phase 0/4 artifacts rather than hand-maintained.

---

## 7. Concrete next five PRs

1. **`ci: add native_decide trust gate; correct the axiom-free claim`** — P0.1 + P0.2 + P0.4.
   Self-contained, no Lean edits, closes the audit's headline finding.
2. **`lean: quarantine the un-gated sources; fix dangling declaration citations`** — P0.3 + P0.6.
   Three files, 301 lines, currently outside every gate.
3. **`test: make the RFC 8032 Ed25519 vectors a real, failing gate`** — P0.5. Eight matrix
   rows depend on it and today it cannot fail.
4. **`ci: reject out-of-taxonomy matrix statuses`** — P0.7 + P0.8.
5. **`lean: noisy corrected-coefficient one-step step`** — P1.2's remaining piece: derive the
   one-step bound with the variance term (`fval (θ - η•g)` measurability/integrability plus
   `condExp` and integral-monotonicity plumbing) from the ambient
   smoothness/convexity/variance hypotheses. Note `DescentStepReal` itself is **false** and is
   not the item; the corrected deterministic case is already in (#550) via
   `sgd_one_step_gradient_descent` and `rate_from_deterministic_smoothness`. #553 delivers the telescoping layer conditional on the per-step inequality (`noisy_rate_from_one_step`, `noisy_rate_from_condExp`, `noisy_rate_from_noisy_one_step(_condExp)`), so this item is now only the ambient-to-per-step derivation, which remains open.

Then P4.3 (trace-semantics conformance) as the first cross-language upgrade, because the
validator infrastructure already exists.

---

### 2026-12-23 -- VRF-to-Go refinement (row 52): delivered, not a Go-binary proof

Status: row 52 is `structural_refinement`. `proofs/Refinement/CommitteeElectionPath.lean` adds 24 declarations: byte/list injectivity, root/beacon/alpha preimage injectivity and domain separation, score preimage/oracle equality under `scoresAre32`, selection permutation/exact-target/under-quorum/invalid-target behavior, `goPath`, and `goPath_correspondence`. The conditional theorem says that if the production digest equals `h` and the production root equals `h` applied to the Lean root preimage, the composed path equals `goElectPath`; it does not prove the production digest/root or Go-byte equality.

The Go differential test exercises the full `ElectCommittee` path with 22 fixed vectors, 300 seeded random cases, a coordinator case, and a tie case (326 subtests, 0 failures); sensitivity overlays catch a removed root separator, reversed tie-break, omitted domain tag, and swapped score input order. Residuals: SHA-256 compression/security/length, RFC 9381 VRF/Ed25519, Go↔Lean byte equality, Lean String↔UTF-8, length hypotheses, stub-beacon permissiveness, and adaptive/grinding/Byzantine-orchestrator models. Next increment: verified extraction/checked correspondence for the production hash/root plus an execution harness, then the VRF/Ed25519 layer and the adaptive adversary model. The `N>c` hypergeometric instantiation remains a separate gap (row 48).

### 2026-12-23b -- runtime preimage byte harness (row 52 evidence; status unchanged)

The Lean probe and `TestElectCommittee_PathBytes` agree on six fixed-vector
preimages (beacon include/exclude, beacon hash, alpha, root, score);
`scripts/check_committee_path.py` passes. Row 52 remains `structural_refinement`;
this is runtime agreement, not a SHA-256/VRF proof or a Go-binary proof. Next:
checked correspondence for SHA-256/VRF, then the VRF/Ed25519 layer and the
adaptive adversary model. The `N>c` hypergeometric instantiation remains a
separate gap (row 48).

## 8. Residual uncertainty in this audit

**Corrections made during the audit, recorded for the next reader.** Two initial expectations
were refuted by the evidence and are corrected above rather than silently dropped:
(1) `check_no_unsafe_placeholders.py` *does* fail on `sorry` in code — the note in the
`sovereign-mohawk-proto` skill saying it "deliberately allows `sorry`" is stale for this
revision; (2) the un-imported Lean sources are not merely invisible to the traceability
validator, they are **not compiled at all** — `lake build`'s default `.submodules` glob
follows the root import closure, which the `.olean` inventory confirms. Both corrections made
the findings stronger, not weaker.

- **Not verified:** the CI workflows themselves were not executed (no `gh` runs were
  triggered); only the local gate scripts were run. The claim that `full-validation-fast` is a
  *required* check is **[read]** from the matrix's own CI section, not observed.
- **Not verified:** the Go test suites were not run, so the matrix's "Runtime Test Evidence"
  columns were not checked for liveness — only that the cited test symbols exist (the
  traceability validator's 59 references) and that the cited files are present. The G-3
  finding shows why that check is weaker than it reads.
- **Not verified:** `results/proofs/formal_validation_report.json` and the
  `formal-verification-bundle` were not regenerated; on a raw Windows CRLF checkout
  `--check` is expected to fail by design, so no conclusion is drawn from it either way.
- **Read, not verified:** the four correspondence packages under `results/refinement/` were
  not re-executed; their `expected/lean_output.txt` and `expected/go_output.json` were not
  compared.
- **Read, not verified:** the claim that importing `AffinePointGroupLaws.lean` from the root
  would clash with existing declarations was not tested — it is a caution based on the
  duplicate-name scan (32 repeated declaration names across project modules, mostly
  namespaced migration copies), not a demonstrated failure.
- **Scope note:** the audit covers formal-verification claims. It does not audit the Go code's
  correctness, the benchmark artifacts' accuracy, or the security controls.
