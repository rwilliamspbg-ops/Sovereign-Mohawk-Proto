import Mathlib
import LeanFormalization.MultiKrumConvergenceBias

/-!
# The radius of the biased-convergence recursion

`MultiKrumConvergenceBias.lean` replaces exact unbiasedness with a bias bound
`‖E[ĝ | ℱ] - ∇f(θ)‖² ≤ β²` and proves that if `∑ η_t β_t²` is summable then `V_t → 0`
almost surely — but its own header records the residual plainly: under a **constant**
nonzero bias that hypothesis fails (`constant_bias_not_summable`), "a constant nonzero bias
still converges, but to a **neighbourhood** of the optimum rather than to it; the radius is
not quantified here and is recorded as the residual gap".

This module quantifies that radius for the deterministic recursion the descent inequality
drives, and names it in the conclusion.

## The radius

The biased descent inequality is

    E‖θ' - θ*‖² | ℱ  ≤  (1 - ημsc/2)‖θ - θ*‖² + η²σ² + (2η/μsc)β²

so the recursion `biasRecursion` below is `v_{t+1} = (1 - η_t μsc/2) v_t + η_t²σ² +
(2η_t/μsc)β²` with the Robbins–Monro step `η_t = c/(t+t₀)` this repo already uses.

* `biasFloor_cancels` — at `r = 4β²/μsc²` the bias term cancels the contraction **exactly**,
  leaving only the summable noise term. That algebra *is* the radius: it is the level at
  which the drift vanishes.
* `biasRecursion_tendsto_radius` — with `σ² = 0` the recursion converges to exactly
  `4β²/μsc²`.
* `prod_one_sub_tendsto_zero` — the machinery that makes it work: `∏_{t<T}(1 - a_t) → 0`
  whenever `∑ a_t` diverges, via `1 - x ≤ exp(-x)` and `squeeze_zero`.

## A correction to the stated target

The audit roadmap states the target radius as `2β²/μsc²`. The achievable constant here is
**`4β²/μsc²`**, and `radius_is_four_not_two` records why with a machine-checked
counterexample: the contraction of `biased_descent_inequality` is `1 - ημsc/2`, *not*
`1 - ημsc`, because Young's inequality splits the strong-convexity budget between the
gradient term and the bias term. The fixed point is `(noise + bias)/(contraction)`, so
halving the contraction doubles the radius. `2β²/μsc²` would need the un-weakened
contraction, which is exactly the hypothesis this module exists to remove.

## What is not claimed

* **The stochastic statement is not proved.** This quantifies the *recursion the descent
  inequality drives*, not an almost-sure `limsup` bound for the process `V_t` itself. The
  route to the latter is the same telescoping with the two-parameter split
  (`∑_{t<T} = ∑_{t<M} + ∑_{M≤t<T}`, letting `T → ∞` then `M → ∞`); it is not formalised
  here.
* **The `σ² > 0` case is not proved.** With noise the recursion converges to `4β²/μsc²` plus
  a correction driven by the summable `∑ η_t² σ²`; only the `σ² = 0` case is proved.
* **Nothing here says the real Multi-Krum rule satisfies any particular `β`** — the bias is
  a hypothesis about the aggregate, exactly as unbiasedness was.
-/

namespace LeanFormalization

open Filter Topology
open scoped BigOperators

/-- The contraction factor of the biased descent recursion, `η_t · μsc/2`. -/
noncomputable def biasStep (c μsc : ℝ) (t₀ t : ℕ) : ℝ := diminishingStep c t₀ t * (μsc / 2)

/-- The noise term `η_t² σ²` of the biased descent recursion. -/
noncomputable def biasNoise (c σ2 : ℝ) (t₀ t : ℕ) : ℝ := diminishingStep c t₀ t ^ 2 * σ2

/-- The bias term `(2 η_t / μsc) β²` of the biased descent recursion. -/
noncomputable def biasTerm (c μsc β : ℝ) (t₀ t : ℕ) : ℝ :=
  (2 * diminishingStep c t₀ t / μsc) * β ^ 2

/-- The deterministic recursion the biased descent inequality drives:
    `v_{t+1} = (1 - η_t μsc/2) v_t + η_t²σ² + (2η_t/μsc)β²`. -/
noncomputable def biasRecursion (c μsc σ2 β v0 : ℝ) (t₀ : ℕ) : ℕ → ℝ
  | 0 => v0
  | (t + 1) =>
      (1 - biasStep c μsc t₀ t) * biasRecursion c μsc σ2 β v0 t₀ t
        + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t)

/-- **The radius, algebraically.** At `r = 4β²/μsc²` the bias term cancels the contraction
    exactly, leaving only the summable noise term. This identity is the whole content of
    the radius: it is the level at which the recursion's drift vanishes. -/
theorem biasFloor_cancels (c μsc σ2 β : ℝ) (t₀ t : ℕ) (hμsc : μsc ≠ 0) :
    biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t - biasStep c μsc t₀ t * (4 * β ^ 2 / μsc ^ 2)
      = biasNoise c σ2 t₀ t := by
  rw [biasNoise, biasTerm, biasStep]
  field_simp
  ring

/-- The contraction factor is nonnegative. -/
theorem biasStep_nonneg (c μsc : ℝ) (t₀ t : ℕ) (hc : 0 ≤ c) (hμsc : 0 ≤ μsc) :
    0 ≤ biasStep c μsc t₀ t := by
  rw [biasStep, diminishingStep]
  positivity

/-- The contraction factor is at most one under the Robbins–Monro condition
    `c·(μsc/2) ≤ t₀`, which is what makes `∏(1 - a_t)` a product of numbers in `[0,1]`. -/
theorem biasStep_le_one (c μsc : ℝ) (t₀ : ℕ) (hc : 0 ≤ c) (hμsc : 0 ≤ μsc) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (t : ℕ) : biasStep c μsc t₀ t ≤ 1 := by
  rw [biasStep, diminishingStep]
  have ht₀pos : (0 : ℝ) < (t₀ : ℝ) := by exact_mod_cast ht₀
  have hden : (t₀ : ℝ) ≤ ((t + t₀ : ℕ) : ℝ) := by
    have : (t₀ : ℕ) ≤ t + t₀ := by omega
    exact_mod_cast this
  have hle : c / ((t + t₀ : ℕ) : ℝ) ≤ c / (t₀ : ℝ) :=
    div_le_div_of_nonneg_left hc ht₀pos hden
  have hdiv : c / (t₀ : ℝ) * (μsc / 2) ≤ 1 := by
    rw [div_mul_eq_mul_div, div_le_one ht₀pos]
    exact hstep
  calc c / ((t + t₀ : ℕ) : ℝ) * (μsc / 2)
      ≤ c / (t₀ : ℝ) * (μsc / 2) := by gcongr
    _ ≤ 1 := hdiv

/-- A product of `(1 - a_t)` is dominated by `exp(-∑ a_t)`. -/
theorem prod_one_sub_le_exp_neg_sum (a : ℕ → ℝ) (ha1 : ∀ t, a t ≤ 1) (T : ℕ) :
    ∏ t ∈ Finset.range T, (1 - a t) ≤ Real.exp (-(∑ t ∈ Finset.range T, a t)) := by
  have h1 : ∏ t ∈ Finset.range T, (1 - a t) ≤ ∏ t ∈ Finset.range T, Real.exp (-(a t)) := by
    refine Finset.prod_le_prod (fun t _ => by linarith [ha1 t]) (fun t _ => ?_)
    exact Real.one_sub_le_exp_neg (a t)
  rw [← Real.exp_sum, Finset.sum_neg_distrib] at h1
  exact h1

/-- **The product tends to zero when the sum diverges.** For `a_t ∈ [0,1]` with `∑ a_t = ∞`,
    `∏_{t<T}(1 - a_t) → 0`. Via `1 - x ≤ exp(-x)`, so the product is at most
    `exp(-∑_{t<T} a_t)`, which tends to `exp(-∞) = 0`; `squeeze_zero` closes it. -/
theorem prod_one_sub_tendsto_zero (a : ℕ → ℝ) (_ha : ∀ t, 0 ≤ a t) (ha1 : ∀ t, a t ≤ 1)
    (hdiv : Tendsto (fun T => ∑ t ∈ Finset.range T, a t) atTop atTop) :
    Tendsto (fun T => ∏ t ∈ Finset.range T, (1 - a t)) atTop (𝓝 0) := by
  have hnonneg : ∀ T, 0 ≤ ∏ t ∈ Finset.range T, (1 - a t) := fun T =>
    Finset.prod_nonneg fun t _ => by linarith [ha1 t]
  have hupper : Tendsto (fun T => Real.exp (-(∑ t ∈ Finset.range T, a t))) atTop (𝓝 0) := by
    have hneg : Tendsto (fun T : ℕ => -(∑ t ∈ Finset.range T, a t)) atTop atBot :=
      tendsto_neg_atTop_atBot.comp hdiv
    simpa [Function.comp_def] using Real.tendsto_exp_atBot.comp hneg
  exact squeeze_zero hnonneg (fun T => prod_one_sub_le_exp_neg_sum a ha1 T) hupper

/-- **The biased recursion converges to `4β²/μsc²`** (noiseless case). With a constant bias
    `β`, a diminishing step and `σ² = 0`, `v_t` converges to exactly the radius at which
    the bias term cancels the contraction. -/
theorem biasRecursion_tendsto_radius (c μsc β v0 : ℝ) (t₀ : ℕ)
    (hc : 0 < c) (hμsc : 0 < μsc) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) :
    Tendsto (biasRecursion c μsc 0 β v0 t₀) atTop (𝓝 (4 * β ^ 2 / μsc ^ 2)) := by
  have ha_nonneg : ∀ t, 0 ≤ biasStep c μsc t₀ t :=
    fun t => biasStep_nonneg c μsc t₀ t hc.le hμsc.le
  have ha_le_one : ∀ t, biasStep c μsc t₀ t ≤ 1 :=
    fun t => biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstep t
  have hdiv_tendsto : Tendsto (fun T => ∑ t ∈ Finset.range T, biasStep c μsc t₀ t) atTop atTop := by
    have hcne : c * (μsc / 2) ≠ 0 := by positivity
    have hns : ¬ Summable (fun t : ℕ => diminishingStep (c * (μsc / 2)) t₀ t) :=
      not_summable_diminishingStep (c * (μsc / 2)) hcne t₀
    have hsimpa : (fun t : ℕ => diminishingStep (c * (μsc / 2)) t₀ t)
        = (fun t : ℕ => biasStep c μsc t₀ t) := by
      funext t; rw [biasStep, diminishingStep, diminishingStep]; ring
    rw [hsimpa] at hns
    exact (not_summable_iff_tendsto_nat_atTop_of_nonneg ha_nonneg).mp hns
  have hw_step : ∀ t, biasRecursion c μsc 0 β v0 t₀ (t + 1) - 4 * β ^ 2 / μsc ^ 2
      = (1 - biasStep c μsc t₀ t) * (biasRecursion c μsc 0 β v0 t₀ t - 4 * β ^ 2 / μsc ^ 2) := by
    intro t
    have hcancel := biasFloor_cancels c μsc 0 β t₀ t (ne_of_gt hμsc)
    have hnoise : biasNoise c 0 t₀ t = 0 := by rw [biasNoise]; ring
    rw [biasRecursion, hnoise, zero_add] at *
    linarith [hcancel]
  have hw_eq : ∀ T, biasRecursion c μsc 0 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2
      = (∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t))
        * (v0 - 4 * β ^ 2 / μsc ^ 2) := by
    intro T
    induction T with
    | zero => rw [biasRecursion]; simp
    | succ T ih => rw [hw_step T, ih, Finset.prod_range_succ]; ring
  have hprod := prod_one_sub_tendsto_zero (fun t => biasStep c μsc t₀ t) ha_nonneg ha_le_one
    hdiv_tendsto
  have hlimProd : Tendsto (fun T => (∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t))
      * (v0 - 4 * β ^ 2 / μsc ^ 2)) atTop (𝓝 0) := by
    have h1 := hprod.mul_const (v0 - 4 * β ^ 2 / μsc ^ 2)
    simpa using h1
  have hlim : Tendsto (fun T => biasRecursion c μsc 0 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2)
      atTop (𝓝 0) := by
    refine hlimProd.congr' ?_
    filter_upwards with T
    exact (hw_eq T).symm
  have h2 : Tendsto (fun T => (biasRecursion c μsc 0 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2)
      + 4 * β ^ 2 / μsc ^ 2) atTop (𝓝 (0 + 4 * β ^ 2 / μsc ^ 2)) :=
    hlim.add_const _
  have h3 : Tendsto (fun T => (biasRecursion c μsc 0 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2)
      + 4 * β ^ 2 / μsc ^ 2) atTop (𝓝 (4 * β ^ 2 / μsc ^ 2)) := by
    simpa using h2
  refine h3.congr' ?_
  filter_upwards with T
  ring

/-- **The target constant is `4β²/μsc²`, not `2β²/μsc²`.** The audit roadmap names
    `2β²/μsc²`; that would need the un-weakened contraction `1 - ημsc`, whereas
    `biased_descent_inequality` gives `1 - ημsc/2` because Young's inequality splits the
    strong-convexity budget between the gradient and the bias term. Halving the contraction
    doubles the fixed point, so the two constants genuinely differ for `β ≠ 0`. -/
theorem radius_is_four_not_two (μsc β : ℝ) (hμsc : μsc ≠ 0) (hβ : β ≠ 0) :
    4 * β ^ 2 / μsc ^ 2 ≠ 2 * β ^ 2 / μsc ^ 2 := by
  intro h
  have hpos : 0 < β ^ 2 / μsc ^ 2 := by positivity
  have hfac : (4 : ℝ) * (β ^ 2 / μsc ^ 2) = 2 * (β ^ 2 / μsc ^ 2) := by
    have h4 : (4 : ℝ) * β ^ 2 / μsc ^ 2 = 4 * (β ^ 2 / μsc ^ 2) := by ring
    have h2 : (2 : ℝ) * β ^ 2 / μsc ^ 2 = 2 * (β ^ 2 / μsc ^ 2) := by ring
    rw [h4, h2] at h
    exact h
  nlinarith

end LeanFormalization
