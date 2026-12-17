import Mathlib
import LeanFormalization.MultiKrumConvergenceBias
import LeanFormalization.SupermartingaleConvergence

/-!
# Expectation convergence under uniform integrability (dropping the uniform bound)

`MultiKrumConvergenceBias.biased_multikrum_convergence_ae` gives, under the capstone
hypotheses, the almost-sure statement `V t → 0`.  The conditional expectation bridge
`biased_multikrum_convergence_int` (commit `a930fcc80`) upgraded that to convergence of
expectations, but only under a **uniform bound** `∃ C, ∀ t ω, V t ω ≤ C`, by dominated
convergence (`tendsto_integral_filter_of_norm_le_const`).  This module records the
uniform-integrability replacement for that bound, and proves something stronger: the
bound was not needed for the expectation conclusion at all.

## What is new

* `biased_multikrum_integral_converges_zero_of_uniform_integrable` — the target theorem.
  Under exactly the capstone hypotheses of `biased_multikrum_convergence_ae`, plus
  per-term measurability and **full uniform integrability** `UniformIntegrable V 1 μ`,
  the conclusion is
  `Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0)`.
* `biased_multikrum_integral_converges_zero` — the same conclusion with **no**
  uniform-integrability and no measurability hypothesis at all, from the capstone
  hypotheses alone.  The `L¹` Robbins–Siegmund theorem
  (`SupermartingaleConvergence.supermartingale_convergence_L1`) turns the conditional
  expectation inequality into a deterministic inequality for
  `e t = ∫ V t`, and that inequality already forces `e t → 0`.  So the uniform bound
  `C` (and, a fortiori, UI) is superfluous for this particular conclusion.

## How the UI theorem is proved

Mathlib has no single theorem from uniform integrability directly to convergence of
integrals; it has the two standard steps, which this module composes:

1. `MeasureTheory.tendsto_Lp_finite_of_tendsto_ae`: a.e. convergence together with
   `UnifIntegrable` gives `L¹` convergence, i.e.
   `Tendsto (fun t => eLpNorm (V t - 0) 1 μ) atTop (𝓝 0)`.
   (`MeasureTheory.tendstoInMeasure_iff_tendsto_Lp_finite` is the iff form of the same
   Vitali statement; it is not needed here because the a.e. hypothesis is already available.)
2. `MeasureTheory.tendsto_integral_of_L1'`: `L¹` convergence gives convergence of the
   Bochner integrals, `∫ V t → ∫ 0 = 0`.

`UniformIntegrable V 1 μ` is by definition `AEStronglyMeasurable` per term, plus
`UnifIntegrable V 1 μ`, plus a uniform `L¹` bound; the hypothesis `hV_meas` is
therefore redundant (it mirrors the hypothesis list of `biased_multikrum_convergence_int`
so that the two statements line up), but it is kept explicit.

## Honest scope

* This is full uniform integrability, not a weaker dominating-function condition: the
  hypothesis is `UniformIntegrable V 1 μ`, and the proof uses only the `UnifIntegrable`
  and `AEStronglyMeasurable` components together with the a.e. convergence.
* The second theorem is strictly stronger in hypotheses (no UI, no measurability) and
  gives the same conclusion.  It does **not** weaken anything: it says the `L¹` conclusion
  is a consequence of the per-step conditional-expectation inequality and per-term
  integrability, which is why the old proof's uniform bound was an artifact of using
  dominated convergence from a.e. convergence.
* Neither theorem says the real Multi-Krum rule satisfies UI, nor that the bias sequence
  `∑ η_t β_t²` is summable; both remain hypotheses.  The stochastic-neighbourhood limsup
  in the persistent-bias regime is untouched and remains open.
* No `sorry`, no `admit`, no new axioms.
-/

namespace LeanFormalization

open MeasureTheory Filter Topology
open scoped MeasureTheory BigOperators

section UniformIntegrabilityBridge

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω}
variable {ℱ : Filtration ℕ m}

/-- **Capstone expectation bridge with full uniform integrability.**

Under exactly the hypotheses of `biased_multikrum_convergence_ae`, plus per-term
measurability and uniform integrability of `V` in `L¹`, the almost-sure convergence
`V t → 0` upgrades to convergence of the expectations:

`Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0)`.

This replaces the uniform bound `∃ C, ∀ t ω, V t ω ≤ C` used by
`biased_multikrum_convergence_int` (commit `a930fcc80`), which obtained the same
conclusion from dominated convergence.  The proof is the two-step Vitali route:

1. a.e. convergence + `UnifIntegrable V 1 μ` gives `L¹` convergence
   (`tendsto_Lp_finite_of_tendsto_ae`);
2. `L¹` convergence gives convergence of the Bochner integrals
   (`tendsto_integral_of_L1'`).

The `UniformIntegrable` hypothesis already contains the measurability condition, so
`hV_meas` is redundant; it is stated separately to mirror `biased_multikrum_convergence_int`.
-/
theorem biased_multikrum_integral_converges_zero_of_uniform_integrable
    (hμ : IsProbabilityMeasure μ)
    (V : ℕ → Ω → ℝ) (c : ℝ) {t₀ : ℕ} (ht₀ : 0 < t₀)
    (β : ℕ → ℝ)
    (hV_meas : ∀ t, AEStronglyMeasurable (V t) μ)
    (hUI : UniformIntegrable V 1 μ)
    (hV_nonneg : ∀ t ω, 0 ≤ V t ω)
    (hV_sa : StronglyAdapted ℱ V)
    (hV_int : ∀ t, Integrable (V t) μ)
    (hμc : 0 < c) (hμsc : 0 < μsc) (hsigmaAgg : 0 ≤ sigmaAgg)
    (hstep_size : c * μsc ≤ (t₀ : ℝ))
    (hbias_summable : Summable (fun t : ℕ => diminishingStep c t₀ t * β t ^ 2))
    (hstep : ∀ t, ∀ᵐ ω ∂μ,
      μ[V (t + 1) | ℱ t] ω
        ≤ (1 - diminishingStep c t₀ t * (μsc / 2)) * V t ω
          + (diminishingStep c t₀ t ^ 2 * sigmaAgg
            + (2 * diminishingStep c t₀ t / μsc) * β t ^ 2)) :
    Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0) := by
  haveI : IsFiniteMeasure μ := ⟨by simp [hμ.measure_univ]⟩
  have h_lim := biased_multikrum_convergence_ae hμ V c ht₀ β hV_nonneg hV_sa hV_int
    hμc hμsc hsigmaAgg hstep_size hbias_summable hstep
  have hLp : Tendsto (fun t => eLpNorm (V t - 0) 1 μ) atTop (𝓝 0) :=
    tendsto_Lp_finite_of_tendsto_ae (p := 1) (by norm_num) (by norm_num)
      (fun t => hV_meas t) (memLp_const (μ := μ) (c := 0)) hUI.2.1 h_lim
  have h_int := tendsto_integral_of_L1' (f := 0) (F := V) (l := atTop)
    (integrable_zero (α := Ω) (ε' := ℝ) μ)
    (Filter.Eventually.of_forall hV_int) hLp
  simpa using h_int

/-- **The uniform-integrability hypothesis is not needed for the `L¹` conclusion.**

Under exactly the capstone hypotheses of `biased_multikrum_convergence_ae` — no uniform
bound, no uniform integrability, and no measurability hypothesis beyond `StronglyAdapted`
(which already gives strong measurability of every `V t`) — the expectations still
converge to zero:

`Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0)`.

The proof applies `supermartingale_convergence_L1` to
`a t = η_t μsc / 2` and `b t = η_t² σ_agg + (2 η_t / μsc) β_t²`, obtaining the
deterministic inequality `e (t+1) ≤ (1 - a t) e t + b t` for `e t = ∫ V t`; the
Robbins–Siegmund deterministic lemma then gives `e t → 0` because `∑ b t < ∞` and
`∑ a t = ∞`.

This is the honest strongest result for the open item: the uniform bound `C` used by
`biased_multikrum_convergence_int` was only needed to turn a.e. convergence into
integral convergence via dominated convergence.  The `L¹` route never passes through
a.e. convergence, so neither `C` nor UI is required.  The first theorem in this module
is kept because it is the requested uniform-integrability statement and shows the
Vitali route is available; this theorem shows it is not necessary.
-/
theorem biased_multikrum_integral_converges_zero
    (hμ : IsProbabilityMeasure μ)
    (V : ℕ → Ω → ℝ) (c : ℝ) {t₀ : ℕ} (ht₀ : 0 < t₀)
    (β : ℕ → ℝ)
    (hV_nonneg : ∀ t ω, 0 ≤ V t ω)
    (hV_sa : StronglyAdapted ℱ V)
    (hV_int : ∀ t, Integrable (V t) μ)
    (hμc : 0 < c) (hμsc : 0 < μsc) (hsigmaAgg : 0 ≤ sigmaAgg)
    (hstep_size : c * μsc ≤ (t₀ : ℝ))
    (hbias_summable : Summable (fun t : ℕ => diminishingStep c t₀ t * β t ^ 2))
    (hstep : ∀ t, ∀ᵐ ω ∂μ,
      μ[V (t + 1) | ℱ t] ω
        ≤ (1 - diminishingStep c t₀ t * (μsc / 2)) * V t ω
          + (diminishingStep c t₀ t ^ 2 * sigmaAgg
            + (2 * diminishingStep c t₀ t / μsc) * β t ^ 2)) :
    Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0) := by
  have hη_pos : ∀ t, 0 ≤ diminishingStep c t₀ t := by
    intro t
    rw [diminishingStep]
    positivity
  have ht₀pos : (0 : ℝ) < (t₀ : ℝ) := by exact_mod_cast ht₀
  have hη_le_one : ∀ t, diminishingStep c t₀ t * (μsc / 2) ≤ 1 := by
    intro t
    have hden : (t₀ : ℝ) ≤ ((t + t₀ : ℕ) : ℝ) := by
      have : (t₀ : ℕ) ≤ t + t₀ := by omega
      exact_mod_cast this
    have hstep_le : diminishingStep c t₀ t ≤ c / (t₀ : ℝ) := by
      rw [diminishingStep]
      gcongr
    have ht₀pos' : (0 : ℝ) < (t₀ : ℝ) := ht₀pos
    have hdiv : c / (t₀ : ℝ) * μsc ≤ 1 := by
      rw [div_mul_eq_mul_div, div_le_one ht₀pos']
      exact hstep_size
    calc diminishingStep c t₀ t * (μsc / 2) ≤ (c / (t₀ : ℝ)) * (μsc / 2) := by gcongr
      _ = (c / (t₀ : ℝ) * μsc) / 2 := by ring
      _ ≤ 1 / 2 := by linarith [hdiv]
      _ ≤ 1 := by norm_num
  have hsummable_step : Summable (fun t : ℕ => diminishingStep c t₀ t ^ 2 * sigmaAgg) := by
    have h := summable_diminishingStep_sq c t₀
    have hsimpa : (fun t : ℕ => diminishingStep c t₀ t ^ 2 * sigmaAgg)
        = (fun t : ℕ => sigmaAgg * diminishingStep c t₀ t ^ 2) := by
      funext t; ring
    rw [hsimpa]
    exact Summable.mul_left sigmaAgg h
  have hsummable_bias : Summable (fun t : ℕ => (2 * diminishingStep c t₀ t / μsc) * β t ^ 2) := by
    have h : Summable (fun t : ℕ => (2 / μsc) * (diminishingStep c t₀ t * β t ^ 2)) :=
      Summable.mul_left (2 / μsc) hbias_summable
    have hsimpa : (fun t : ℕ => (2 / μsc) * (diminishingStep c t₀ t * β t ^ 2))
        = (fun t : ℕ => (2 * diminishingStep c t₀ t / μsc) * β t ^ 2) := by
      funext t; ring
    rw [hsimpa] at h
    exact h
  have hsummable : Summable (fun t : ℕ =>
      diminishingStep c t₀ t ^ 2 * sigmaAgg
        + (2 * diminishingStep c t₀ t / μsc) * β t ^ 2) :=
    hsummable_step.add hsummable_bias
  have hdivergent : ¬ Summable (fun t : ℕ => diminishingStep c t₀ t * (μsc / 2)) := by
    have hcne : c * (μsc / 2) ≠ 0 := by positivity
    have h := not_summable_diminishingStep (c * (μsc / 2)) hcne t₀
    have hsimpa : (fun t : ℕ => diminishingStep (c * (μsc / 2)) t₀ t)
        = (fun t : ℕ => diminishingStep c t₀ t * (μsc / 2)) := by
      funext t
      rw [diminishingStep, diminishingStep]
      ring
    rw [hsimpa] at h
    exact h
  exact supermartingale_convergence_L1 hμ V
    (fun t => diminishingStep c t₀ t * (μsc / 2))
    (fun t => diminishingStep c t₀ t ^ 2 * sigmaAgg
      + (2 * diminishingStep c t₀ t / μsc) * β t ^ 2)
    hV_nonneg hV_sa hV_int hstep
    (fun t => ⟨mul_nonneg (hη_pos t) (by positivity), hη_le_one t⟩)
    (fun t => by
      have h1 : 0 ≤ diminishingStep c t₀ t ^ 2 * sigmaAgg :=
        mul_nonneg (sq_nonneg _) hsigmaAgg
      have h2 : 0 ≤ (2 * diminishingStep c t₀ t / μsc) * β t ^ 2 :=
        mul_nonneg (div_nonneg (mul_nonneg (by norm_num) (hη_pos t)) hμsc.le) (sq_nonneg _)
      linarith)
    hsummable hdivergent

end UniformIntegrabilityBridge

end LeanFormalization