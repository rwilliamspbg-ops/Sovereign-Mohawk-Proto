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

**R1 — The per-step inequality is an assumption.** The assembly does not derive
`V_{t+1} ≤ (1-a_t)V_t + b_t + D_t` from smoothness and convexity. In the
rational model, `smooth_one_step_bound` is proved (`Theorem6MeasureTheoreticConvergence.lean`,
#539); the bridge from the pointwise ℝ bound to the expectation-valued `g2` of
the ℚ model remains open (row 30's stated residual). A paper must not say the
stochastic theorem derives the descent lemma.

**R2 — The real Multi-Krum rule is not instantiated.** Nothing here asserts that
`internal/multikrum.go::MultiKrumAggregate` has the required aggregate bias `β`,
that its selected mean satisfies the pathwise inequality, or that `β` is
finite. The theorem is about an abstract noise process `D` satisfying the
recursion. This is the same epistemic status as unbiasedness in the earlier
work, and row 43 says so explicitly.

**R3 — L² convergence of `M` is not stated.** Mathlib v4.30.0-rc2 has no L²
martingale-convergence lemma used here. The L² variant only produces an L¹
bound and then a.s. convergence via Doob. An L² limit statement would need
additional work (or an L² convergence theorem upstream).

**R4 — `Theorem6StochasticConvergence` is a rational envelope, not
measure-theoretic.** Its statements are algebraic inequalities over `ℚ` with
guard parameters. The expectation bridge is open. The stochastic limsup is a
separate pathwise theorem and must not be presented as a theorem about the
`Theorem6` envelope.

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

## 6. What would close the remaining gap (not done in this pass)

1. **Expectation bridge.** Lift the ℚ descent lemma to a measure-theoretic
   conditional-expectation statement, or prove the one-step inequality in `ℝ`
   from smoothness/convexity and integrate it. The repo already has the
   filtration/`condExp` infrastructure (`StochasticLayer.lean`, `Filtration.lean`),
   so the missing piece is the bridge, not the martingale convergence.
2. **Real Multi-Krum `β`.** Requires a model of the aggregate selection and a
   separation/clustering or robustness assumption; explicitly outside this
   plan's formal scope. An empirical study can pin `β` for a fixed workload but
   cannot turn it into a theorem about all workloads.
3. **L² convergence.** Would require an L² martingale-convergence theorem or a
   different argument; the current L² variant intentionally stops at Doob/L¹.

None of these should be described as "the stochastic gap is still open" without
qualification: the pathwise limsup/radius gap is closed; the expectation-level
and real-rule instantiation gaps remain.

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
persistent-bias route is needed. What remains is not the limsup: the per-step
inequality, the real Multi-Krum `β`, and the expectation-level bridge for the
rational `Theorem6` envelope are explicit hypotheses/open items. Use this
framing in the paper; do not claim the theorem derives the descent inequality
or instantiates the real Multi-Krum rule.

## 8. Claim-surface impact

None for the proofs or Status cells. This pass verifies and documents the
existing #552/#536/#539 results. The phase-2 addendum below is documentation
only; the row 43 matrix Notes correction (separate commit) leaves the Status
cell unchanged and adds no theorem.

## 8.1 Phase 2: minimal closure path (one conditional bridge proved)

The three items in §6 are the remaining work; phase 2 proved one conditional
expectation bridge, described below. This subsection makes each actionable
without asserting more than the cited proofs. “Usable today” means a consumer
may apply the existing theorem when it supplies the stated hypotheses; it does
not mean the missing derivation has been supplied.

| Gap | Minimal hypothesis to add | Missing lemma/step | Usable today |
| --- | --- | --- | --- |
| Per-step descent inequality | `L`-smoothness of `f`, `μ`-strong convexity, a step size in the admissible range, a bias bound `‖E[ĝ given ℱ] − ∇f(θ)‖² ≤ β²`, and noise variance/integrability hypotheses | Derive the `ℝ`-valued one-step inequality from those assumptions inside the expectation model; `hstep` is currently a hypothesis, not a theorem of these files | `biased_multikrum_convergence_ae` is usable under its stated `hstep`/`b_t` hypotheses; `biased_descent_inequality` is proved as a conditional bound |
| Expectation bridge for `Theorem6StochasticConvergence` | The a.s. convergence/`supermartingale_convergence_ae` result plus measurability and a uniform upper bound `V t ω ≤ C` (the integrability/regularity needed to pass from a.e. statements to expectations) | A conditional-expectation bridge is now proved as `LeanFormalization.biased_multikrum_convergence_int` under measurability and the uniform bound; dropping the uniform bound (uniform integrability) remains open | The a.s. theorem and the rational envelope are each usable; the conditional bridge is usable under its stated hypotheses |
| Real Multi-Krum `β` | A model of the aggregate selection plus a separation/clustering or robustness assumption; `β` as an upper bound on aggregate bias | Prove/derive the aggregate bias bound for the real rule; the separation model does not imply it (`WS4`, `docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`) | `biased_multikrum_convergence_ae` is usable for any stipulated `β` satisfying the hypothesis; the real-rule `β` is not instantiated |

A “usable partial theorem” statement: the existing theorems are conditional
theorems with explicit hypotheses. A consumer may use them when it supplies
those hypotheses. Phase 2 supplies one conditional expectation bridge
(`biased_multikrum_convergence_int`) under measurability and a uniform bound;
it does not supply the per-step model instantiation, the real-`β` derivation,
or a uniform-integrability hypothesis, and it does not change any Status.
The theta-indexed blocked form remains blocked for the API reason recorded in
§3 and §4; the fixed-v theorem plus `hident` is the honest deliverable.