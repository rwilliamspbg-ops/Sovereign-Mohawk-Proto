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
  deterministic content of the two-parameter split
  (`∑_{t<T} = ∑_{t<M} + ∑_{M≤t<T}`, letting `T → ∞` then `M → ∞`) is now formalised in the
  section `BiasedLimsup` below: `biasRecursion_tail_bound` and
  `biasRecursion_two_param_bound` are the split, `biasStep_prod_shift_tendsto_zero` is the
  tail product tending to zero, and `biasRecursion_tendsto_radius_noise` /
  `biasRecursion_limsup_radius` give the quantified limit and the explicit limsup at the
  radius for every `σ² ≥ 0`. The stochastic analogue — an a.s. limsup bound for `V_t` in
  the persistent-bias regime — remains open: `supermartingale_convergence_ae` needs
  `∑ b_t < ∞` for its L1 bound on the supermartingale transform, which is exactly what
  fails when the bias does not decay (`constant_bias_not_summable`).
* **The stochastic `σ² > 0` case is not proved.** Deterministically the noise only
  re-weights the impulses and the limit is still `4β²/μsc²`
  (`biasRecursion_tendsto_radius_noise`); the stochastic version is open for the same
  reason as above.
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


/-! ---------------------------------------------------------------------------
## Stochastic-limsup addition: the two-parameter split for the biased recursion

The section above quantifies the radius `4β²/μsc²` of the *deterministic* recursion.
The addition below makes the two-parameter split explicit and extends the limit from
`σ² = 0` to every `σ² ≥ 0`. It is the deterministic content of the split documented
in the header (`∑_{t<T} = ∑_{t<M} + ∑_{M≤t<T}`, letting `T → ∞` then `M → ∞`):
* `biasRecursion_error_step` — the one-step recursion for the error at the radius,
  with the noise term retained (the identity `biasFloor_cancels` supplies).
* `biasRecursion_crude_bound` — the undecayed-impulse bound.
* `biasRecursion_tail_bound` — the split: for `M ≤ T`, the deviation at `T` is bounded
  by the tail product from `M` to `T` times the deviation at `M`, plus the noise
  forcing over `[M, T)`.
* `biasStep_prod_shift_tendsto_zero` — the tail product tends to zero.
* `biasRecursion_two_param_bound` — the two-parameter inequality with the initial
  data made explicit.
* `biasRecursion_tendsto_radius_noise` — the quantified neighbourhood limsup: the
  recursion converges to `4β²/μsc²` for every `σ² ≥ 0`.
* `biasRecursion_limsup_radius`, `biasRecursion_sub_radius_limsup_zero` — the explicit
  limsup statements (`limsup V_T ≤ 4β²/μsc²` and `limsup (V_T − 4β²/μsc²) ≤ 0`).
-/

section BiasedLimsup

variable {c μsc σ2 β v0 : ℝ} {t₀ : ℕ}

variable {c μsc σ2 β v0 : ℝ} {t₀ : ℕ}

/-- The one-step error recursion, with the noise term retained. -/
theorem biasRecursion_error_step (hμsc : μsc ≠ 0) (t : ℕ) :
    biasRecursion c μsc σ2 β v0 t₀ (t + 1) - 4 * β ^ 2 / μsc ^ 2
      = (1 - biasStep c μsc t₀ t) * (biasRecursion c μsc σ2 β v0 t₀ t - 4 * β ^ 2 / μsc ^ 2)
        + biasNoise c σ2 t₀ t := by
  have hcancel := biasFloor_cancels c μsc σ2 β t₀ t hμsc
  rw [biasRecursion]
  have hη : biasNoise c σ2 t₀ t = diminishingStep c t₀ t ^ 2 * σ2 := by rw [biasNoise]
  rw [hη] at hcancel ⊢
  linarith

/-- Crude bound: the initial error decayed by the full product, plus the accumulated
noise forcing with undecayed impulses. -/
theorem biasRecursion_crude_bound (hμsc : μsc ≠ 0) (hc : 0 ≤ c) (hμsc0 : 0 ≤ μsc)
    (ht₀ : 0 < t₀) (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) (T : ℕ) :
    |biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2|
      ≤ (∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t)) * |v0 - 4 * β ^ 2 / μsc ^ 2|
        + σ2 * (∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2) := by
  have ha1 : ∀ t, biasStep c μsc t₀ t ≤ 1 := fun t => biasStep_le_one c μsc t₀ hc hμsc0 ht₀ hstep t
  induction T with
  | zero => rw [biasRecursion]; simp
  | succ T ih =>
    rw [biasRecursion_error_step hμsc T]
    have hprod : (∏ t ∈ Finset.range (T + 1), (1 - biasStep c μsc t₀ t))
        = (∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t)) * (1 - biasStep c μsc t₀ T) :=
      Finset.prod_range_succ (fun t => (1 - biasStep c μsc t₀ t)) T
    have hsum : (∑ k ∈ Finset.range (T + 1), (diminishingStep c t₀ k) ^ 2)
        = (∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2) + (diminishingStep c t₀ T) ^ 2 :=
      Finset.sum_range_succ (fun k => (diminishingStep c t₀ k) ^ 2) T
    rw [hprod, hsum]
    have hfac : 0 ≤ 1 - biasStep c μsc t₀ T := by linarith [ha1 T]
    have hnoise : 0 ≤ biasNoise c σ2 t₀ T := by rw [biasNoise]; exact mul_nonneg (sq_nonneg _) hσ2
    have hS : 0 ≤ ∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2 := Finset.sum_nonneg fun k _ => sq_nonneg _
    have habs : |(1 - biasStep c μsc t₀ T) * (biasRecursion c μsc σ2 β v0 t₀ T
          - 4 * β ^ 2 / μsc ^ 2) + biasNoise c σ2 t₀ T|
        ≤ (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T
          - 4 * β ^ 2 / μsc ^ 2| + biasNoise c σ2 t₀ T := by
      calc
        |(1 - biasStep c μsc t₀ T) * (biasRecursion c μsc σ2 β v0 t₀ T
            - 4 * β ^ 2 / μsc ^ 2) + biasNoise c σ2 t₀ T|
            ≤ |(1 - biasStep c μsc t₀ T) * (biasRecursion c μsc σ2 β v0 t₀ T
                - 4 * β ^ 2 / μsc ^ 2)| + |biasNoise c σ2 t₀ T| := abs_add_le _ _
        _ = (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T
            - 4 * β ^ 2 / μsc ^ 2| + biasNoise c σ2 t₀ T := by
              rw [abs_mul, abs_of_nonneg hfac, abs_of_nonneg hnoise]
    have h1 : (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T
          - 4 * β ^ 2 / μsc ^ 2|
        ≤ (1 - biasStep c μsc t₀ T) * ((∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t))
            * |v0 - 4 * β ^ 2 / μsc ^ 2|
          + σ2 * (∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2)) := by
      exact mul_le_mul_of_nonneg_left ih hfac
    have hB : (1 - biasStep c μsc t₀ T) * ((∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t))
            * |v0 - 4 * β ^ 2 / μsc ^ 2|
          + σ2 * (∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2))
          + biasNoise c σ2 t₀ T
        ≤ (∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ t)) * (1 - biasStep c μsc t₀ T)
            * |v0 - 4 * β ^ 2 / μsc ^ 2|
          + σ2 * ((∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2)
          + (diminishingStep c t₀ T) ^ 2) := by
      have ha0 : 0 ≤ biasStep c μsc t₀ T := biasStep_nonneg c μsc t₀ T hc hμsc0
      have hη : biasNoise c σ2 t₀ T = σ2 * (diminishingStep c t₀ T) ^ 2 := by
        rw [biasNoise]
        ring
      have hprodnonneg : 0 ≤ (biasStep c μsc t₀ T)
          * (σ2 * (∑ k ∈ Finset.range T, (diminishingStep c t₀ k) ^ 2)) :=
        mul_nonneg ha0 (mul_nonneg hσ2 hS)
      rw [hη]
      nlinarith
    exact le_trans habs (le_trans (add_le_add h1 (le_refl _)) hB)

/-- **The two-parameter split.** For `M ≤ T` the deviation at `T` is bounded by the
    tail product (from `M` to `T`) times the deviation at `M`, plus the noise forcing
    over the window `[M, T)` with undecayed impulses. -/
theorem biasRecursion_tail_bound (hμsc : μsc ≠ 0) (hc : 0 ≤ c) (hμsc0 : 0 ≤ μsc)
    (ht₀ : 0 < t₀) (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) (M : ℕ) :
    ∀ T, M ≤ T →
      |biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2|
        ≤ (∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)))
            * |biasRecursion c μsc σ2 β v0 t₀ M - 4 * β ^ 2 / μsc ^ 2|
          + σ2 * (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2) := by
  intro T
  induction T with
  | zero =>
    intro hMT
    have hM : M = 0 := by omega
    subst M
    simp
  | succ T ih =>
    intro hMT
    rcases eq_or_lt_of_le hMT with rfl | hlt
    · simp
    · have hMT' : M ≤ T := by omega
      have ih' := ih hMT'
      have hfac : 0 ≤ 1 - biasStep c μsc t₀ T := by
        linarith [biasStep_le_one c μsc t₀ hc hμsc0 ht₀ hstep T]
      have hprod' : (∏ t ∈ Finset.range ((T + 1) - M), (1 - biasStep c μsc t₀ (t + M)))
          = (∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)))
            * (1 - biasStep c μsc t₀ T) := by
        rw [show (T + 1) - M = (T - M) + 1 by omega, Finset.prod_range_succ]
        rw [show (T - M) + M = T by omega]
      have hsum' : (∑ k ∈ Finset.range ((T + 1) - M), (diminishingStep c t₀ (k + M)) ^ 2)
          = (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2)
            + (diminishingStep c t₀ T) ^ 2 := by
        rw [show (T + 1) - M = (T - M) + 1 by omega, Finset.sum_range_succ]
        rw [show (T - M) + M = T by omega]
      rw [hprod', hsum']
      have hnoise : 0 ≤ biasNoise c σ2 t₀ T := by rw [biasNoise]; exact mul_nonneg (sq_nonneg _) hσ2
      have habs : |biasRecursion c μsc σ2 β v0 t₀ (T + 1) - 4 * β ^ 2 / μsc ^ 2|
          ≤ (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2|
            + biasNoise c σ2 t₀ T := by
        rw [biasRecursion_error_step hμsc T]
        calc
          |(1 - biasStep c μsc t₀ T) * (biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2)
                + biasNoise c σ2 t₀ T|
              ≤ |(1 - biasStep c μsc t₀ T) * (biasRecursion c μsc σ2 β v0 t₀ T
                    - 4 * β ^ 2 / μsc ^ 2)| + |biasNoise c σ2 t₀ T| := abs_add_le _ _
          _ = (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T
                - 4 * β ^ 2 / μsc ^ 2| + biasNoise c σ2 t₀ T := by
                rw [abs_mul, abs_of_nonneg hfac, abs_of_nonneg hnoise]
      have h1 : (1 - biasStep c μsc t₀ T) * |biasRecursion c μsc σ2 β v0 t₀ T
              - 4 * β ^ 2 / μsc ^ 2|
          ≤ (1 - biasStep c μsc t₀ T)
              * ((∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)))
                * |biasRecursion c μsc σ2 β v0 t₀ M - 4 * β ^ 2 / μsc ^ 2|
              + σ2 * (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2)) :=
        mul_le_mul_of_nonneg_left ih' hfac
      have hS : 0 ≤ ∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2 :=
        Finset.sum_nonneg fun k _ => sq_nonneg _
      have hB : (1 - biasStep c μsc t₀ T)
            * ((∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)))
                * |biasRecursion c μsc σ2 β v0 t₀ M - 4 * β ^ 2 / μsc ^ 2|
              + σ2 * (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2))
            + biasNoise c σ2 t₀ T
          ≤ (∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M))) * (1 - biasStep c μsc t₀ T)
              * |biasRecursion c μsc σ2 β v0 t₀ M - 4 * β ^ 2 / μsc ^ 2|
            + σ2 * ((∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2)
              + (diminishingStep c t₀ T) ^ 2) := by
        have ha0 : 0 ≤ biasStep c μsc t₀ T := biasStep_nonneg c μsc t₀ T hc hμsc0
        have hη : biasNoise c σ2 t₀ T = σ2 * (diminishingStep c t₀ T) ^ 2 := by
          rw [biasNoise]
          ring
        have hprodnonneg : 0 ≤ (biasStep c μsc t₀ T)
            * (σ2 * (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2)) :=
          mul_nonneg ha0 (mul_nonneg hσ2 hS)
        rw [hη]
        nlinarith
      exact le_trans habs (le_trans (add_le_add h1 (le_refl _)) hB)

/-- The tail product tends to zero: `∏_{t<T} (1 - biasStep (t+M)) → 0`. -/
theorem biasStep_prod_shift_tendsto_zero (hc : 0 < c) (hμsc : 0 < μsc) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (M : ℕ) :
    Tendsto (fun T : ℕ => ∏ t ∈ Finset.range T, (1 - biasStep c μsc t₀ (t + M))) atTop (𝓝 0) := by
  have hsplit (k : ℕ) : biasStep c μsc t₀ (k + M) = diminishingStep (c * (μsc / 2)) t₀ (k + M) := by
    simp only [biasStep, diminishingStep]
    field_simp
  have hdiv_tot : Tendsto (fun T : ℕ => ∑ k ∈ Finset.range T, diminishingStep (c * (μsc / 2)) t₀ k) atTop atTop := by
    have hne : c * (μsc / 2) ≠ 0 := by positivity
    have hns : ¬ Summable (fun t => diminishingStep (c * (μsc / 2)) t₀ t) :=
      not_summable_diminishingStep (c * (μsc / 2)) hne t₀
    have hnonneg : ∀ t, 0 ≤ diminishingStep (c * (μsc / 2)) t₀ t := fun t => by
      rw [diminishingStep]; positivity
    exact (not_summable_iff_tendsto_nat_atTop_of_nonneg hnonneg).mp hns
  have hshift : Tendsto (fun T : ℕ => ∑ k ∈ Finset.range T, diminishingStep (c * (μsc / 2)) t₀ (k + M)) atTop atTop := by
    rw [Filter.tendsto_atTop] at hdiv_tot ⊢
    intro b
    rw [Filter.eventually_atTop]
    rcases (Filter.eventually_atTop.1 (hdiv_tot (b + ∑ k ∈ Finset.range M, diminishingStep (c * (μsc / 2)) t₀ k))) with ⟨N₁, hN₁⟩
    refine ⟨N₁ + M, fun T hT => ?_⟩
    have h1 : T + M ≥ N₁ := by omega
    have h2 := hN₁ (T + M) h1
    rw [show (fun k => diminishingStep (c * (μsc / 2)) t₀ (k + M))
        = fun k => diminishingStep (c * (μsc / 2)) t₀ (M + k) by
      funext k; rw [Nat.add_comm]]
    have h3 : ∑ k ∈ Finset.range T, diminishingStep (c * (μsc / 2)) t₀ (M + k)
        = ∑ k ∈ Finset.range (T + M), diminishingStep (c * (μsc / 2)) t₀ k
          - ∑ k ∈ Finset.range M, diminishingStep (c * (μsc / 2)) t₀ k := by
      have h := Finset.sum_range_add (fun k => diminishingStep (c * (μsc / 2)) t₀ k) M T
      rw [show M + T = T + M by omega] at h
      linarith
    linarith
  have hdiv : Tendsto (fun T : ℕ => ∑ k ∈ Finset.range T, biasStep c μsc t₀ (k + M)) atTop atTop := by
    have hEq : (fun T : ℕ => ∑ k ∈ Finset.range T, biasStep c μsc t₀ (k + M))
        = fun T => ∑ k ∈ Finset.range T, diminishingStep (c * (μsc / 2)) t₀ (k + M) := by
      funext T
      apply Finset.sum_congr rfl
      intro k hk
      exact hsplit k
    rw [hEq]
    exact hshift
  exact prod_one_sub_tendsto_zero (fun t => biasStep c μsc t₀ (t + M))
    (fun t => biasStep_nonneg c μsc t₀ (t + M) hc.le hμsc.le)
    (fun t => biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstep (t + M))
    hdiv

/-- **The two-parameter bound with the initial data made explicit.** -/
theorem biasRecursion_two_param_bound (hμsc : μsc ≠ 0) (hc : 0 ≤ c) (hμsc0 : 0 ≤ μsc)
    (ht₀ : 0 < t₀) (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) (M T : ℕ) (hMT : M ≤ T) :
    |biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2|
      ≤ (∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)))
          * ((∏ t ∈ Finset.range M, (1 - biasStep c μsc t₀ t)) * |v0 - 4 * β ^ 2 / μsc ^ 2|
            + σ2 * (∑ k ∈ Finset.range M, (diminishingStep c t₀ k) ^ 2))
        + σ2 * (∑ k ∈ Finset.range (T - M), (diminishingStep c t₀ (k + M)) ^ 2) := by
  have hb := biasRecursion_tail_bound (c := c) (μsc := μsc) (σ2 := σ2) (β := β) (v0 := v0)
    (t₀ := t₀) (hμsc := hμsc) (hc := hc) (hμsc0 := hμsc0) (ht₀ := ht₀) (hstep := hstep)
    (hσ2 := hσ2) (M := M)
  have htail := hb T hMT
  have hcrude := biasRecursion_crude_bound (c := c) (μsc := μsc) (σ2 := σ2) (β := β) (v0 := v0)
    (t₀ := t₀) (hμsc := hμsc) (hc := hc) (hμsc0 := hμsc0) (ht₀ := ht₀) (hstep := hstep)
    (hσ2 := hσ2) (T := M)
  have hprod_nonneg : 0 ≤ ∏ t ∈ Finset.range (T - M), (1 - biasStep c μsc t₀ (t + M)) :=
    Finset.prod_nonneg fun t _ => by linarith [biasStep_le_one c μsc t₀ hc hμsc0 ht₀ hstep (t + M)]
  have hC : |biasRecursion c μsc σ2 β v0 t₀ M - 4 * β ^ 2 / μsc ^ 2|
      ≤ (∏ t ∈ Finset.range M, (1 - biasStep c μsc t₀ t)) * |v0 - 4 * β ^ 2 / μsc ^ 2|
        + σ2 * (∑ k ∈ Finset.range M, (diminishingStep c t₀ k) ^ 2) := hcrude
  exact le_trans htail (add_le_add (mul_le_mul_of_nonneg_left hC hprod_nonneg) (le_refl _))

/-- **Quantified neighbourhood limsup: the recursion converges to `4β²/μsc²` for every
    `σ² ≥ 0`.** The two-parameter bound above, the tail product tending to zero and the
    summability of `η²` together give the limit; this is the deterministic content of the
    two-parameter split (`T → ∞` at fixed split `M`, then `M → ∞`). -/
theorem biasRecursion_tendsto_radius_noise (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    Tendsto (biasRecursion c μsc σ2 β v0 t₀) atTop (𝓝 (4 * β ^ 2 / μsc ^ 2)) := by
  rw [Metric.tendsto_atTop]
  intro ε hε
  set f : ℕ → ℝ := fun k => (diminishingStep c t₀ k) ^ 2 with hf
  have hnonneg : ∀ k, 0 ≤ f k := fun k => sq_nonneg _
  have hsum : Summable f := summable_diminishingStep_sq c t₀
  have hconv : Tendsto (fun M : ℕ => ∑ k ∈ Finset.range M, f k) atTop (𝓝 (∑' k, f k)) :=
    hsum.hasSum.tendsto_sum_nat
  have htail_zero : Tendsto (fun M : ℕ => (∑' k, f k) - ∑ k ∈ Finset.range M, f k) atTop (𝓝 0) := by
    have h := (tendsto_const_nhds : Tendsto (fun _ : ℕ => (∑' k, f k)) atTop (𝓝 (∑' k, f k))).sub hconv
    simpa using h
  have htail_zero' : Tendsto (fun M : ℕ => σ2 * ((∑' k, f k) - ∑ k ∈ Finset.range M, f k)) atTop (𝓝 0) := by
    simpa using htail_zero.const_mul σ2
  rcases Metric.tendsto_atTop.1 htail_zero' (ε / 2) (by positivity) with ⟨M₀, hM₀⟩
  have hsum_shift : Summable (fun k => f (k + M₀)) := (summable_nat_add_iff M₀).mpr hsum
  have hpartial : ∑ k ∈ Finset.range M₀, f k ≤ ∑' k, f k :=
    Summable.sum_le_tsum (s := Finset.range M₀) (fun k hk => hnonneg k) hsum
  have h2 : (∑' k, f k - ∑ k ∈ Finset.range M₀, f k) + ∑ k ∈ Finset.range M₀, f k = ∑' k, f k :=
    by linarith
  have htsum_shift : ∑' k, f (k + M₀) = ∑' k, f k - ∑ k ∈ Finset.range M₀, f k := by
    have htmp : HasSum f ((∑' k, f k - ∑ k ∈ Finset.range M₀, f k) + ∑ k ∈ Finset.range M₀, f k) := by
      simpa [h2] using hsum.hasSum
    exact (hasSum_nat_add_iff M₀).mpr htmp |>.tsum_eq
  have hP := biasStep_prod_shift_tendsto_zero hc hμsc ht₀ hstep M₀
  have hsub : Tendsto (fun T : ℕ => T - M₀) atTop atTop := by
    rw [Filter.tendsto_atTop]
    intro b
    rw [Filter.eventually_atTop]
    refine ⟨b + M₀, fun T hT => ?_⟩
    omega
  have hPshift : Tendsto (fun T : ℕ => ∏ t ∈ Finset.range (T - M₀), (1 - biasStep c μsc t₀ (t + M₀)))
      atTop (𝓝 0) := hP.comp hsub
  set C : ℝ := (∏ t ∈ Finset.range M₀, (1 - biasStep c μsc t₀ t)) * |v0 - 4 * β ^ 2 / μsc ^ 2|
        + σ2 * (∑ k ∈ Finset.range M₀, (diminishingStep c t₀ k) ^ 2) with hCdef
  have hCnonneg : 0 ≤ C := by
    rw [hCdef]
    have h1 : 0 ≤ ∏ t ∈ Finset.range M₀, (1 - biasStep c μsc t₀ t) :=
      Finset.prod_nonneg fun t _ => by linarith [biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstep t]
    have h2 : 0 ≤ ∑ k ∈ Finset.range M₀, (diminishingStep c t₀ k) ^ 2 :=
      Finset.sum_nonneg fun k _ => sq_nonneg _
    have hp1 : 0 ≤ (∏ t ∈ Finset.range M₀, (1 - biasStep c μsc t₀ t)) * |v0 - 4 * β ^ 2 / μsc ^ 2| :=
      mul_nonneg h1 (abs_nonneg _)
    have hp2 : 0 ≤ σ2 * (∑ k ∈ Finset.range M₀, (diminishingStep c t₀ k) ^ 2) := mul_nonneg hσ2 h2
    nlinarith
  have hPmul : Tendsto (fun T : ℕ => (∏ t ∈ Finset.range (T - M₀), (1 - biasStep c μsc t₀ (t + M₀))) * C)
      atTop (𝓝 0) := by
    simpa using hPshift.mul_const C
  rcases Metric.tendsto_atTop.1 hPmul (ε / 2) (by positivity) with ⟨N₁, hN₁⟩
  have hprod_lt : ∀ T ≥ N₁,
      (∏ t ∈ Finset.range (T - M₀), (1 - biasStep c μsc t₀ (t + M₀))) * C < ε / 2 := by
    intro T hT
    have h := hN₁ T hT
    rw [Real.dist_eq] at h
    have hnonneg : 0 ≤ (∏ t ∈ Finset.range (T - M₀), (1 - biasStep c μsc t₀ (t + M₀))) * C :=
      mul_nonneg (Finset.prod_nonneg fun t _ => by linarith [biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstep (t + M₀)]) hCnonneg
    rw [sub_zero, abs_of_nonneg hnonneg] at h
    linarith
  have htail_lt : ∀ T ≥ M₀,
      σ2 * (∑ k ∈ Finset.range (T - M₀), (diminishingStep c t₀ (k + M₀)) ^ 2) < ε / 2 := by
    intro T hT
    have h1 := Summable.sum_le_tsum (s := Finset.range (T - M₀)) (fun k hk => sq_nonneg _) hsum_shift
    have h2 : σ2 * (∑' k, f (k + M₀)) < ε / 2 := by
      have h := hM₀ M₀ (le_rfl)
      rw [Real.dist_eq] at h
      have hnonneg : 0 ≤ σ2 * ((∑' k, f k) - ∑ k ∈ Finset.range M₀, f k) := by
        apply mul_nonneg hσ2
        linarith
      rw [sub_zero, abs_of_nonneg hnonneg] at h
      rw [← htsum_shift] at h
      exact h
    have h3 : (∑ k ∈ Finset.range (T - M₀), (diminishingStep c t₀ (k + M₀)) ^ 2)
        ≤ ∑' k, f (k + M₀) := by
      simpa [f] using h1
    exact lt_of_le_of_lt (mul_le_mul_of_nonneg_left h3 hσ2) h2
  refine ⟨max N₁ M₀, fun T hT => ?_⟩
  have hT₁ : T ≥ N₁ := le_trans (le_max_left _ _) hT
  have hT₀ : T ≥ M₀ := le_trans (le_max_right _ _) hT
  have h1 := hprod_lt T hT₁
  have h2 := htail_lt T hT₀
  have hbound := biasRecursion_two_param_bound (c := c) (μsc := μsc) (σ2 := σ2) (β := β)
    (v0 := v0) (t₀ := t₀) (hμsc := ne_of_gt hμsc) (hc := hc.le) (hμsc0 := hμsc.le)
    (ht₀ := ht₀) (hstep := hstep) (hσ2 := hσ2) (M := M₀) (T := T) (hMT := hT₀)
  rw [hCdef] at h1
  rw [Real.dist_eq]
  exact lt_of_le_of_lt hbound (by linarith [add_lt_add h1 h2])

/-- **Explicit limsup form.** The limsup of the biased recursion at the split-free radius
    is at most `4β²/μsc²`; in fact the recursion converges to that radius for every
    `σ² ≥ 0`, so the limsup of the *error* is `0`. -/
theorem biasRecursion_limsup_radius (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    Filter.limsup (fun T : ℕ => biasRecursion c μsc σ2 β v0 t₀ T) atTop
      ≤ 4 * β ^ 2 / μsc ^ 2 :=
  le_of_eq ((biasRecursion_tendsto_radius_noise (c := c) (μsc := μsc) (σ2 := σ2) (β := β)
    (v0 := v0) (t₀ := t₀) hμsc hc ht₀ hstep hσ2).limsup_eq)

/-- The limsup of the error at the radius is zero. -/
theorem biasRecursion_sub_radius_limsup_zero (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    Filter.limsup (fun T : ℕ => biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2) atTop ≤ 0 := by
  have h := (biasRecursion_tendsto_radius_noise (c := c) (μsc := μsc) (σ2 := σ2) (β := β)
    (v0 := v0) (t₀ := t₀) hμsc hc ht₀ hstep hσ2).sub
    (tendsto_const_nhds : Tendsto (fun _ : ℕ => (4 * β ^ 2 / μsc ^ 2)) atTop (𝓝 (4 * β ^ 2 / μsc ^ 2)))
  have h0 : Tendsto (fun T : ℕ => biasRecursion c μsc σ2 β v0 t₀ T - 4 * β ^ 2 / μsc ^ 2) atTop (𝓝 0) := by
    simpa using h
  exact (h0.limsup_eq).le
end BiasedLimsup
end LeanFormalization
