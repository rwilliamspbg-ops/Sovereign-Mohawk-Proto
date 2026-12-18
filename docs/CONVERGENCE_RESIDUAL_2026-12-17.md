# Stochastic convergence gap: status, machine-checked partial results, and residual

Date: 2026-12-17
Scope: the `hM_conv` / neighbourhood-limsup item for matrix row 43
(Multi-Krum convergence without exact unbiasedness), and the related
`Theorem6StochasticConvergence` envelope.

**This document is a status and residual record. It does not change the claim
boundary.** Row 43 keeps its current Status cell
(`measure_theoretic_verified`), `proofs/status_manifest.json` is unchanged, and
no new claim is introduced. The only code change in this pass is zero: the
assembly already existed from #552 and was re-verified. If a reviewer or the
coordinator later decides the matrix note should be corrected, that is a
documentation change with Status unchanged, and should be handled as a separate,
reviewed edit (see §6).

## 1. Bottom line

The stochastic convergence gap named in the plan — the missing `hM_conv` input
and the assembly of the persistent-bias neighbourhood limsup — is **closed at
the pathwise/assembly level** and is axiom-clean:

* `LeanFormalization.StochasticLayer.stoch_neighbourhood_limsup` proves,
  for every `σ² ≥ 0`,
  `∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc²`,
  in the persistent-bias regime, from the pathwise one-step descent inequality
  plus a.s. convergence of the unweighted noise martingale.
* `stoch_neighbourhood_limsup_of_bdd` and `_of_l2bdd` discharge the martingale
  input from L¹- or L²-boundedness of `M_t = ∑_{s<t} D_s` via Doob's
  L¹-bounded-submartingale theorem.
* The summable-bias regime is separately covered by
  `biased_multikrum_convergence_ae` (`V_t → 0` a.s. when `∑ b_t < ∞`).
* The deterministic half — recursion, Toeplitz averaging, and the radius
  `4β²/μsc²` — is proved in `StochasticNeighbourhoodLimsup.lean` and
  `BiasedConvergenceRadius.lean`.

What remains is **not** the limsup. It is (i) deriving the per-step descent
inequality from ambient smoothness/convexity inside the expectation model,
(ii) an expectation-level bridge for the rational `Theorem6StochasticConvergence`
envelope, and (iii) instantiating the aggregate bias `β` for the real
Multi-Krum rule. Items (i)–(iii) are explicit hypotheses or separate open
items, not consequences of the proved assembly.

## 2. What is proved, with exact locations

All declarations below are in `proofs/LeanFormalization/` and were re-verified
on 2026-12-17 with `lake build LeanFormalization` (8388 jobs, exit 0) and
`#print axioms` probes. Every probed declaration depends only on
`[propext, Classical.choice, Quot.sound]`; there is no `sorryAx`.

| Declaration | File | Content |
| --- | --- | --- |
| `recursion_bound` | `StochasticNeighbourhoodLimsup.lean` | From `V_{t+1} ≤ (1-a_t)V_t + b_t + D_t` and `u_{t+1} = (1-a_t)u_t + b_t`, obtains `V_t - u_t ≤ noiseSum a D t + prodFrom a 0 t * (V_0 - u_0)`. |
| `weightedAvg_tendsto` | `StochasticNeighbourhoodLimsup.lean` | Toeplitz step: `incrSum D → L` plus vanishing tail contraction products gives `corrSum a D → L`. Full ε/3 argument; the `∀ U` tail family is the hypothesis. |
| `corrSum_tendsto_of_weightedAvg` | `StochasticNeighbourhoodLimsup.lean` | Unconditional (the old `hAvg`-taking form is retained as `..._avg`); body is `weightedAvg_tendsto`. |
| `biasRecursion_tendsto_radius_noise` | `BiasedConvergenceRadius.lean` | The deterministic recursion converges to exactly `4β²/μsc²` for every `σ² ≥ 0`; `radius_is_four_not_two` is the machine-checked witness that the constant is 4, not 2. |
| `biasStep_prodFrom_tendsto_zero` | `BiasedConvergenceRadius.lean` | Tail contraction products `∏_{u=U+1}^{t-1}(1-a_u) → 0` under the step condition `c·μsc/2 ≤ t₀`. |
| `noiseMartingale_martingale` / `_submartingale` | `StochasticLayer.lean` | `M_t = ∑_{s<t} D_s` is a martingale, hence a submartingale, under adapted integrable martingale-difference `D`. |
| `hM_conv_of_bdd` | `StochasticLayer.lean` | Doob/L¹ form: L¹-bounded `M` converges a.s. via `Submartingale.exists_ae_tendsto_of_bdd`. |
| `hM_conv_of_l2bdd` | `StochasticLayer.lean` | L² form: L²-bounded `M` gives an L¹ bound by `eLpNorm_le_eLpNorm_of_exponent_le`, then the same Doob conclusion. |
| `noiseMartingale_l1_bdd_of_increments` | `StochasticLayer.lean` | Quantitative bridge: `‖M_t‖₁ ≤ ‖M_0‖₁ + ∑' ‖D_n‖₂`; needs real summability of the increment norms for a finite Doob constant. |
| `noiseSum_tendsto_zero_of_martingale_conv` | `StochasticLayer.lean` | Random Toeplitz step: a.e. convergence of `M_t` plus vanishing tail products gives a.e. `noiseSum a D → 0`. |
| `stoch_recursion_bound` | `StochasticLayer.lean` | Pathwise assembly bound: `V_t ≤ u_t + noiseSum + prodFrom 0 t * (V_0 - u_0)`. |
| `stoch_neighbourhood_limsup` | `StochasticLayer.lean` | Main theorem: `∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc²` for every `σ² ≥ 0`, persistent bias. |
| `stoch_neighbourhood_limsup_of_bdd` / `_of_l2bdd` | `StochasticLayer.lean` | Same assembly with the martingale input replaced by an explicit L¹/L² bound and the probability/adapted/integrability/martingale-difference hypotheses. |
| `biased_multikrum_convergence_ae` | `MultiKrumConvergenceBias.lean` | Summable-bias regime: `∑ b_t < ∞` gives `V_t → 0` a.s.; exact unbiasedness is the `β_t = 0` special case. |
| `constant_bias_not_summable` | `MultiKrumConvergenceBias.lean` | Negative control: a constant `B > 0` makes `∑ η_t B²` diverge, so the summable-bias hypothesis genuinely fails. |
| `not_smooth_fourth_power` | `Theorem6MeasureTheoreticConvergence.lean` (per row 30 / #539) | Negative control: `x⁴` is convex but not 1-smooth; the one-step bound fails at `x=0, y=1`, so smoothness is load-bearing. |
| `stochastic_envelope_nonneg`, `stochastic_dominates_deterministic`, `stochastic_large_scale_guard` | `Theorem6StochasticConvergence.lean` | Rational envelope algebra: nonnegativity, dominance over the deterministic envelope, and a concrete 100/1000 guard. These are rational/model statements, not measure-theoretic ones. |

The negative controls are not decorations: `constant_bias_not_summable`
shows the persistent-bias route is needed exactly when the summable-bias
hypothesis fails, and `not_smooth_fourth_power` shows the descent inequality
is not available without smoothness.

## 3. Exact hypotheses of the main theorem

From `proofs/LeanFormalization/StochasticLayer.lean`,
`theorem stoch_neighbourhood_limsup`:

```
(v0 : ℝ) (hV_nonneg : ∀ t, ∀ ω, 0 ≤ V t ω)
(hMconv : ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun t => noiseMartingale D t ω) atTop (𝓝 c))
(hstep : ∀ t, ∀ ω,
  V (t + 1) ω ≤ (1 - biasStep c μsc t₀ t) * V t ω
    + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω)
(hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
(hstepRM : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
∀ᵐ ω ∂μ, Filter.limsup (fun t => V t ω) atTop ≤ 4 * β ^ 2 / μsc ^ 2
```

The variants replace `hMconv` by:

* `hμ : IsProbabilityMeasure μ`, `hD_int : ∀ n, Integrable (D n) μ`,
  `hD_sa : StronglyAdapted ℱ D`, `hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0`, and
  `hL1bdd : ∃ C : NNReal, ∀ n, eLpNorm (noiseMartingale D n) 1 μ ≤ C`
  (or the L² analogue), then apply `hM_conv_of_bdd` / `hM_conv_of_l2bdd`.

`biasStep`, `biasNoise`, and `biasTerm` are the repository's parameterized
step/noise/bias terms; they are not redefined here. The essential point is
that `hstep` is a **pathwise one-step inequality assumed as a hypothesis**, not
a theorem derived from smoothness in this file.

## 4. What is not claimed (residuals)

**R1 — The clean per-step inequality is now derived; the noisy/rational bridge remains open.** `PerStepSmoothnessBridge.lean` proves the corrected deterministic one-step inequality `f(x - η∇f x) ≤ f x - η(1 - ηL/2)‖∇f x‖²` from `Smooth f L`, and, with `StronglyConvexOn f μsc` plus `deriv f 0 = 0`, the strong-convexity/minimum hypotheses needed by `perRoundInequality_from_smooth_strong` / `perRoundIntegral_from_smooth_strong`. The uncorrected `−η` coefficient is false and is recorded as `uncorrected_coefficient_fails`; the earlier task phrasing with `−η‖∇f‖²` was a premise error, not a proof gap. The expectation-valued per-round/integral theorem is proved only with an explicit conditional-expectation bundle (unbiasedness, second-moment bound, integrability, collapse, pull-out); that bundle is a modelling assumption about `g_t`, not a smoothness fact. The noisy/external-`σ²` per-step inequality and gradient rate are proved under the same explicit bundle. The bridge from the pointwise ℝ bound to the expectation-valued `g2` of the rational `ℚ` model remains open for the zero-external-noise arithmetic case; the `ℚ` model cannot be instantiated by a real `deriv`. The 1D aggregate-`N` measure-theoretic bridge is proved separately in R4; the rational `ℚ g2`/zero-noise arithmetic bridge remains open. A paper must not say the stochastic theorem derives the rational envelope.

**R2 — Aggregate bias and the finite selection core are instantiated; the full Float/overflow/honesty rule and a stochastic process are not.** `MultiKrumRealBeta.lean` proves, for any `S` of cardinality `n-f-2`, `‖mkAggregate g S - mkAggregate g univ‖ ≤ ((f+2)/n) R` under a diameter bound `R`, and `≤ 2((f+2)/n) ρ` under a ball radius `ρ`; the obstruction theorem shows separation alone cannot bound the bias. `MultiKrumSelectionRule.lean` adds a finite `ℝ` model of the Go deterministic core: `goSelection`/`goSelectionOf` have cardinality `m` (default `n-f-2`), the default complement has `f+2`, the score equals the abstract Krum score under the guard, and the default selection inherits the aggregate bounds (`betaDiameter`/`betaRadius`). It also proves conditional `hbias_summable` results for `stochasticBeta n f R t = betaDiameter n f (R t)` from a summable `R t²`, and a machine-checked non-summability negative control for constant nonzero `β`. This is not the Float64/NaN/±Inf/rounding/`sort.Slice`/overflow-rejection behavior, not Byzantine honesty/separation, and not an actual stochastic process (no probability space, filtration, conditional expectation, integrability, or adaptedness); `β_t` is a real sequence with an explicit `R : ℕ → ℝ`. Row 43 still says the real rule does not supply `β`.

**R3 — L² convergence of `M` is not stated.** Mathlib v4.30.0-rc2 has no L²
martingale-convergence lemma used here. The L² variant only produces an L¹
bound and then a.s. convergence via Doob. An L² limit statement would need
additional work (or an L² convergence theorem upstream).

**R4 — `Theorem6StochasticConvergence` is a rational envelope, not measure-theoretic.** Its statements are algebraic inequalities over `ℚ` with guard parameters. The measure-theoretic capstone has full-UI and bound-free expectation bridges (`ExpectationBridgeUI.lean`), and `Theorem6StochasticBridge.lean` proves a 1D aggregate bridge: with `N = σ²/K + ζ² + δ²`, `L=1`, and the explicit conditional-expectation bundle, `PerRoundInequality`/`PerRoundIntegral` hold with `σ2=N`, and the rational `descentStep` equals the negative arithmetic decrease. Remaining: a general-`E`/Hilbert-space instance, the literal equality to the corrected `−η(1−ηL/2)` real decrease (the arithmetic model omits the `(η²L/2)g2` correction), and the gradient-norm rate (distance contraction does not imply it). The stochastic limsup is a separate pathwise theorem and must not be presented as a theorem about the `Theorem6` envelope.

**R5 — No deployment, performance, or scale claim.** No simulation of the real
Multi-Krum rule, no WAN/10M-node claim, no production certification. The theorem
is a mathematical statement under stated hypotheses.

**R6 — Matrix note staleness (documentation, not a status change).** Row 43's
Notes contain two sentences that were accurate on 2026-12-13 but are superseded
by #552 (2026-12-15):

* "the stochastic `limsup` bound for `V_t` itself ... not formalised here";
* "the `σ² > 0` case, where only the `σ² = 0` recursion is proved".

`StochasticLayer.lean` now proves the limsup for every `σ² ≥ 0`, and
`biasRecursion_tendsto_radius_noise` covers every `σ² ≥ 0`. The Status cell
remains `measure_theoretic_verified`; the "real `β` remains a hypothesis"
sentence remains correct. Recommended minimal correction, if applied in a
separate reviewed change: replace those two sentences with a citation to
`StochasticLayer.lean` / #552 and add "#552" to the evidence list, leaving the
Status cell and the real-`β` caveat intact. This pass deliberately does **not**
edit `FORMAL_TRACEABILITY_MATRIX.md`, regenerate
`FORMAL_CLAIM_BOUNDARY.md`, or add a `CLAIM_TRANSITIONS.md` entry, because the
Status column does not change and the mission's freeze rule is to touch the
matrix only when status truly changes. If a change is made later, run
`scripts/ci/check_claim_transitions.py` and the matrix/boundary consistency
checks before pushing.

## 5. Reproduction

From `proofs/`:

```bash
lake build LeanFormalization          # green: 8388 jobs, exit 0
```

Axiom probe (temporary file, not committed; the declarations are the ones in
§2):

```lean
import LeanFormalization.StochasticLayer
import LeanFormalization.MultiKrumConvergenceBias
import LeanFormalization.BiasedConvergenceRadius
import LeanFormalization.StochasticNeighbourhoodLimsup
import LeanFormalization.Theorem6StochasticConvergence

#print axioms LeanFormalization.stoch_neighbourhood_limsup
#print axioms LeanFormalization.stoch_neighbourhood_limsup_of_bdd
#print axioms LeanFormalization.stoch_neighbourhood_limsup_of_l2bdd
#print axioms LeanFormalization.hM_conv_of_bdd
#print axioms LeanFormalization.hM_conv_of_l2bdd
#print axioms LeanFormalization.noiseMartingale_l1_bdd_of_increments
#print axioms LeanFormalization.biased_multikrum_convergence_ae
#print axioms LeanFormalization.biasRecursion_tendsto_radius_noise
#print axioms LeanFormalization.stoch_recursion_bound
#print axioms LeanFormalization.noiseSum_tendsto_zero_of_martingale_conv
#print axioms LeanFormalization.biasStep_prodFrom_tendsto_zero
#print axioms LeanFormalization.stochastic_envelope_nonneg
#print axioms LeanFormalization.stochastic_dominates_deterministic
#print axioms LeanFormalization.stochastic_large_scale_guard
#print axioms LeanFormalization.weightedAvg_tendsto
#print axioms LeanFormalization.corrSum_tendsto_of_weightedAvg
#print axioms LeanFormalization.recursion_bound
```

Observed: every line reports
`depends on axioms: [propext, Classical.choice, Quot.sound]`.

`sorry`/`admit` scan:

```bash
grep -nE '\b(sorry|admit)\b' \
  LeanFormalization/StochasticLayer.lean \
  LeanFormalization/StochasticNeighbourhoodLimsup.lean \
  LeanFormalization/MultiKrumConvergenceBias.lean \
  LeanFormalization/BiasedConvergenceRadius.lean \
  LeanFormalization/Theorem6StochasticConvergence.lean
```

Observed: one hit, a docstring bullet ("No `sorry`/`admit`"); no command or
proof hole. The repository gate `scripts/ci/check_no_unsafe_placeholders.py`
is the authoritative scan and should be run in CI.

## 6. Remaining gap after Phase 2.2

1. **Expectation bridge.** The measure-theoretic capstone is closed by
   `ExpectationBridgeUI.lean` (full UI; and a stronger no-UI/no-measurability
   `L¹` Robbins–Siegmund theorem). `Theorem6StochasticBridge.lean` proves the
   1D aggregate-`N` bridge: with `N = σ²/K + ζ² + δ²`, `L=1`, and the explicit
   conditional-expectation bundle, `PerRoundInequality`/`PerRoundIntegral`
   hold with `σ2=N`, and the rational `descentStep` equals the negative
   arithmetic decrease. Remaining: a general-`E`/Hilbert-space instance, the
   literal equality to the corrected `−η(1−ηL/2)` real decrease (the arithmetic
   model omits the `(η²L/2)g2` correction), and the gradient-norm rate (distance
   contraction does not imply it); the rational `ℚ g2`/zero-noise arithmetic
   bridge remains open. The repo has the filtration/`condExp` infrastructure
   (`StochasticLayer.lean`, `Filtration.lean`), so the missing pieces are the
   general-E/literal-equality formalization and the gradient rate, not the
   martingale convergence.
2. **Real Multi-Krum `β`.** The aggregate bias is instantiated for an arbitrary
   `S` of size `n-f-2` under a diameter/ball bound, and `MultiKrumSelectionRule`
   adds the finite `ℝ` Go core: default selection cardinality `n-f-2`, complement
   `f+2`, score equality under the guard, default aggregate bounds, and
   conditional `hbias_summable` from summable `R t²`, plus a constant-`β`
   non-summability negative control. Remaining: Float64/NaN/±Inf/rounding/
   `sort.Slice`/overflow-rejection semantics, Byzantine honesty/separation, and
   an actual stochastic process (probability space, filtration, conditional
   expectation, integrability, adaptedness); `β_t` is a real sequence with an
   explicit `R : ℕ → ℝ`. An empirical study can pin `β` for a fixed workload but
   cannot turn it into a theorem about all workloads.
3. **L² convergence.** Would require an L² martingale-convergence theorem or a
   different argument; the current L² variant intentionally stops at Doob/L¹.

None of these should be described as "the stochastic gap is still open" without
qualification: the pathwise limsup/radius gap, the measure-theoretic
expectation-level gap, the 1D rational aggregate bridge, and the finite selection
core are closed; the general-E/literal-equality, Float/overflow/honesty, and
stochastic-process gaps remain.

## 7. Handoff to Stream B (one paragraph)

The persistent-bias neighbourhood limsup is proved and axiom-clean:
`StochNeighbourhoodLimsup` supplies the deterministic recursion and Toeplitz
step, `BiasedConvergenceRadius` supplies the `4β²/μsc²` radius for every
`σ² ≥ 0`, and `StochasticLayer` supplies Doob/L¹ and Doob/L² forms of
`hM_conv` and the assembly `stoch_neighbourhood_limsup` (plus `_of_bdd` and
`_of_l2bdd`), under an explicit pathwise one-step inequality, nonnegativity of
`V`, `0 < μsc`, `0 < c`, `0 < t₀`, `c·μsc/2 ≤ t₀`, and `0 ≤ σ²`. The
summable-bias regime is covered separately by `biased_multikrum_convergence_ae`,
with `constant_bias_not_summable` as the negative control showing why the
persistent-bias route is needed. What remains is not the limsup: the clean per-step inequality, the measure-theoretic expectation bridge, the 1D rational aggregate bridge, and the finite selection core are now closed (corrected coefficient; full UI and bound-free; explicit bundle; finite `ℝ` model), while the general-E/literal-equality, Float/overflow/honesty, stochastic-process, noise-bundle, and L² items remain open. Use this
framing in the paper; do not claim the theorem derives the descent inequality
or instantiates the full real selection rule.

## 8. Claim-surface impact

None for the proofs or Status cells. This pass verifies and documents the
existing #552/#536/#539 results. The phase-2 addendum below is documentation
only; the row 43 matrix Notes correction (separate commit) leaves the Status
cell unchanged and adds no theorem.

## 8.1 Phase 2 / 2.1 / 2.2: minimal closure path (one uniform-bound bridge, then five modules)

Phase 2 proved one uniform-bound conditional expectation bridge; Phase 2.1
adds the UI/bound-free bridges, the clean per-step/per-round theorems, and
aggregate `β` bounds; Phase 2.2 adds the 1D rational aggregate bridge and the
finite Go selection core. This subsection makes each actionable without
asserting more than the cited proofs. “Usable today” means a consumer may apply
the existing theorem when it supplies the stated hypotheses; it does not mean
the missing derivation has been supplied.

| Gap | Minimal hypothesis to add | Missing lemma/step | Usable today |
| --- | --- | --- | --- |
| Per-step descent inequality | `L`-smoothness of `f`, `μ`-strong convexity, `deriv f 0 = 0`, a step size in the admissible range, and an explicit conditional-expectation bundle (unbiasedness, second-moment bound, integrability, collapse, pull-out) | Deterministic `smooth_one_step_corrected`; `perRoundInequality_from_smooth_strong` / `perRoundIntegral_from_smooth_strong`; noisy `per_step_inequality_from_smooth_expectation` / `gradient_rate_from_smooth_expectation`; the 1D aggregate-`N` bridge is in Phase 2.2; the rational `ℚ g2`/zero-noise bridge remains | Clean ℝ per-step/per-round/integral with the bundle; noisy expectation under the bundle; 1D aggregate-`N` bridge; not the rational `ℚ g2` bridge |
| Expectation bridge for the measure-theoretic capstone | Capstone hypotheses + `StronglyAdapted`/`Integrable` (bound-free) or full `UniformIntegrable`; for the 1D aggregate bridge, `Smooth`/`StronglyConvexOn`/critical point + the same bundle | `ExpectationBridgeUI` proves the full-UI and bound-free capstone theorems; `Theorem6StochasticBridge` proves the 1D aggregate-`N` `PerRoundInequality`/`PerRoundIntegral`/telescope | Measure-theoretic capstone and 1D aggregate-`N` expectation convergence; general-`E`/literal-equality/rational `ℚ g2` bridge remains |
| Real Multi-Krum `β` | `n > 2f+2`, `S.card = n-f-2`, diameter `R` or ball `ρ`; for the finite core, `m ≤ n`, `0 < m ≤ n-f`, and the guard `n > 2f+2` | `mkAggregate_bias_of_diameter`/`_of_ball`, `separation_does_not_bound_bias`, and `MultiKrumSelectionRule` cardinality/score/default-bias/`hbias_summable` theorems are proved; Float64/overflow/honesty and an actual stochastic process remain | Aggregate bias bound for any such `S`; finite `ℝ` Go-core cardinality/default bounds; conditional `β_t` summability; not Float64/overflow/honesty/stochastic process |

A “usable partial theorem” statement: the existing theorems are conditional
theorems with explicit hypotheses. A consumer may use them when it supplies
those hypotheses. Phase 2 supplied the uniform-bound conditional bridge
(`biased_multikrum_convergence_int`); Phase 2.1 adds the UI/bound-free bridges,
the clean per-step/per-round theorems under an explicit noise bundle, and
aggregate `β` bounds for arbitrary `S`; Phase 2.2 adds the 1D rational aggregate
bridge and the finite `ℝ` Go selection core. It still does not supply the
general-`E`/literal-equality/rational-`ℚ g2` bridge, the Float64/overflow/
honesty rule, an actual stochastic process, the noise-bundle derivation, or a
Status change. The theta-indexed blocked form remains blocked for the API reason
recorded in §3 and §4; the fixed-v theorem plus `hident` is the honest deliverable.

## 8.2 Phase 2.1 — open-item integration (2026-12-17)

Three new modules were added and wired into `LeanFormalization.lean`; all three
standalone builds pass and the root `lake build LeanFormalization` passes
(8391 jobs). None changes a Status cell or the matrix; they are additive
conditional/aggregate results.

| Module | Result | Build / axioms | Deliberately not claimed |
| --- | --- | --- | --- |
| `ExpectationBridgeUI.lean` | `biased_multikrum_integral_converges_zero_of_uniform_integrable` (full `UniformIntegrable V 1 μ`) and `biased_multikrum_integral_converges_zero` (no UI/no separate measurability; stronger) | `lake build LeanFormalization.ExpectationBridgeUI` succeeds; axioms `[propext, Classical.choice, Quot.sound]` | Real Multi-Krum UI/summability; stochastic-neighbourhood limsup; the rational envelope bridge |
| `PerStepSmoothnessBridge.lean` | `smooth_one_step_corrected`, `smooth_hsmooth`, `stronglyConvexOn_hsc`, `perRoundInequality_from_smooth_strong`, `perRoundIntegral_from_smooth_strong`, `mean_distance_rate_from_smooth_strong`, `per_step_inequality_from_smooth_expectation`, `gradient_rate_from_smooth_expectation`, `uncorrected_coefficient_fails` | Standalone build succeeds; all main theorems depend only on the standard axiom trio | Rational `ℚ` instantiation by real `deriv`; deriving the noise bundle; distance-rate-to-gradient-rate implication |
| `MultiKrumRealBeta.lean` | `mkAggregate_bias_of_diameter` (`((f+2)/n)R`), `mkAggregate_bias_of_ball` (`2((f+2)/n)ρ`), `separation_does_not_bound_bias` (5-candidate, `D=1`, bias `t/5`) | Standalone build succeeds; standard axiom trio | Full real selection statistic/honesty; stochastic `β_t`; empirical pins; deriving `β` from separation alone |

The per-step module also corrects a premise error: the uncorrected `−η‖∇f‖²`
form is false (`uncorrected_coefficient_fails`), and `hsmooth` is derived from
`Smooth` + minimality rather than assumed; positive strong convexity is genuinely
extra beyond convexity. The `ℚ` bridge is the zero-external-noise case only.
The real-`β` module is an aggregate/selected-subset bound, not a model of the
Go selection statistic; `separation_does_not_bound_bias` is a machine-checked
obstruction to any separation-only bound.

## 8.3 Phase 2.2 — rational aggregate bridge and finite selection core (2026-12-17)

Two new modules were added and wired into `LeanFormalization.lean`; both
standalone builds pass, the root build passes (8393 jobs), and the claim lint
passes after removing a vacuous `FiniteScore` placeholder from the selection
module. None changes a Status cell or the matrix.

| Module | Result | Build / axioms | Deliberately not claimed |
| --- | --- | --- | --- |
| `Theorem6StochasticBridge.lean` | `aggregateNoise`/`aggregateNoise_nonneg`/`stochasticEnvelope_eq_rate_add_aggregate`; `descentStep_eq_neg_aggregate_decrease`; `telescoped_descent_of_aggregate_bound`; `convergence_rate_uniform_of_aggregate`; coefficient bookkeeping (`arithmeticDecrease_eq_correctedDecrease_add_correction`, `one_mul_correction`); `stochasticBridge_perRoundInequality` / `_perRoundIntegral` / `_telescope` (1D, explicit bundle) | Standalone build succeeds; standard axiom trio | General-`E`/Hilbert instance; literal equality to the corrected `−η(1−ηL/2)` decrease (the arithmetic model omits `(η²L/2)g2`); gradient-norm rate; rational `ℚ g2`/zero-noise arithmetic bridge |
| `MultiKrumSelectionRule.lean` | Finite `ℝ` Go core: `goScore`/`goRanked`/`goSelectionOf`/`goSelection`, cardinality `m` and default `n-f-2`, complement `f+2`, `goEffectiveM` cap/default, score equality under the guard, `goSelectionOf_bias_of_diameter`/`_of_ball`, default `betaDiameter`/`betaRadius`, `stochasticBeta`, `hbias_summable_stochastic`, `not_summable_const_beta` | Standalone build succeeds; standard axiom trio | Float64/NaN/±Inf/rounding/`sort.Slice`/overflow rejection; Byzantine honesty/separation; an actual stochastic process; empirical pins |