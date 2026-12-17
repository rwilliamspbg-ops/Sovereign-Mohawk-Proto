import Mathlib
import LeanFormalization.Theorem6MeasureTheoreticConvergence

/-!
# Per-step inequality from smoothness: the bridge to the per-round expectation inequality

This module implements the open item *"derive the per-step inequality from smoothness"* for
the Theorem 6 (measure-theoretic convergence) line of work.

## What was actually missing

`LeanFormalization/Theorem6MeasureTheoreticConvergence.lean` already contains

* `Smooth f L`, the pointwise `L`-smoothness quadratic upper bound;
* `smooth_one_step_bound`, the one-step bound in the direction `∇f x`;
* the ambient per-round inequality `PerRoundInequality` / `PerRoundIntegral` and the
  conditional-expectation per-step inequality `noisy_sgd_one_step_descent_condExp`;
* the (corrected-coefficient) telescoping rate `noisy_rate_from_one_step` /
  `noisy_rate_from_condExp`.

What was missing is not the per-step inequality itself but the *supplying* of the analytic
hypotheses that the ambient theorems take as assumptions, and one correction to a stated
premise:

1. **`hsmooth` is derivable from smoothness + minimality.**  The ambient theorem
   `descent_inequality_derived_ambient` (and therefore `per_round_of_ambient`) assumes
   `∀ x, ‖grad x‖ ^ 2 ≤ 2 * L * (fval x - fval θstar)`.  This is *not* an extra
   assumption: for `L`-smooth convex `f` with minimiser `θstar` it follows by taking the
   smoothness step at `η = 1/L` and using minimality of the post-step point
   (`smooth_hsmooth` below).  This is the standard gradient-domination bound
   `‖∇f(x)‖² ≤ 2L (f(x) - f*)`.
2. **`hsc` needs strong convexity, not plain convexity.**  Convexity alone gives the
   supporting-hyperplane inequality, i.e. the ambient `hsc` with modulus `0`.  The ambient
   theorem requires `0 < μsc`, so a positive modulus is genuinely extra; it is supplied by
   `StronglyConvexOn` (the gradient form of strong convexity), which yields `hsc` with
   modulus `μsc` and, together with criticality `deriv f θstar = 0`, minimality.
3. **The uncorrected coefficient `-η‖∇f‖²` is not attainable.**  The parent module's
   `DescentStepReal` uses `-η * ‖grad θ_t‖²`.  Smoothness gives `-η (1 - ηL/2) ‖∇f‖²`
   (`sgd_one_step_gradient_descent` / `smooth_one_step_corrected` below); at the largest
   admissible step `η = 1/L` the gradient term is only halved.  The negative control
   `uncorrected_coefficient_fails` records this in one dimension.  The per-step inequality
   *is* derivable from smoothness, but with the corrected coefficient.
4. **The arithmetic `ℚ` model is the zero-external-noise special case.**  Instantiating the
   arithmetic `descentStep` at `sigma2 := g2 := ‖∇f‖²` makes it exactly the smoothness gap
   (`smooth_descentStep_arithmetic`, `descentStep_eq_corrected_coefficient`).  For
   `σ² ≠ ‖∇f‖²` the extra term is the noise variance and entering it requires the
   conditional-expectation bundle (unbiasedness, second-moment bound, integrability), which
   the parent module already packages as `noisy_sgd_one_step_descent_condExp` /
   `noisy_per_step_condExp`; section 5 below instantiates that with `Smooth f L`.

## What is proved here

* `smooth_one_step_general_direction`, `smooth_one_step_corrected` — the per-step inequality
  from `Smooth f L`, with the corrected coefficient `-η(1 - ηL/2)`.
* `uncorrected_coefficient_fails` — negative control: the coefficient `-η` is false.
* `smooth_descentStep_arithmetic` — the `ℝ` per-step decrease equals the arithmetic shape
  `f x + (-η g² + (L/2) η² g²)`; `descentStep_eq_corrected_coefficient` — for any arithmetic
  hypothesis with `σ² = g²`, `descentStep h = -η (1 - ηL/2) g²` (the `ℚ` coefficient is the
  corrected one). The `ℚ` model cannot be instantiated by a real derivative, so the
  correspondence is at the level of the algebraic shape, not a cast of `deriv` into `ℚ`.
* `smooth_hsmooth` — `‖∇f(x)‖² ≤ 2L (f(x) - f*)` from smoothness + minimality.
* `convex_supporting_hyperplane`, `stronglyConvexOn_hsc`,
  `stronglyConvexOn_min_of_critical` — convexity/strong convexity supply `hsc` and `hmin`.
* `perRoundInequality_from_smooth_strong` — the ambient per-round inequality
  (`PerRoundInequality`) derived from `Smooth f L` + strong convexity + criticality.
* `perRoundIntegral_from_smooth_strong` — its integral form `PerRoundIntegral`.
* `mean_distance_rate_from_smooth_strong` — the telescoping mean-squared-distance rate.
* `per_step_inequality_from_smooth_expectation`,
  `gradient_rate_from_smooth_expectation` — the expectation-valued (noisy) per-step
  inequality and rate, instantiated at `E = ℝ` with `grad = deriv f`.

## Remaining gap (stated precisely)

The remaining open step is *not* the deterministic per-step inequality: that is proved
above.  What remains is (i) the uncorrected-coefficient form, which is false and is replaced
by the corrected coefficient; and (ii) the passage from the pointwise/expectation per-step
inequality to a bound on the *arithmetic* `g2 = E‖∇f‖²` when the noise variance is not
instantiated at `g2` — that requires the conditional-expectation bundle, which is assumed
explicitly in section 5 rather than derived here.  The parent module's
`per_round_inequality_does_not_imply_gradient_rate` records that the distance-contraction
form (`PerRoundIntegral`) does not by itself yield the gradient-norm rate; the gradient rate
is obtained separately from the corrected-coefficient per-step inequality.

## Build

```
cd proofs && lake env lean LeanFormalization/PerStepSmoothnessBridge.lean
```
-/

namespace LeanFormalization

open MeasureTheory Filter
open scoped MeasureTheory BigOperators InnerProductSpace

-- The ambient theorems are stated with the real inner product notation.
local notation "⟪" x ", " y "⟫" => inner (𝕜 := ℝ) x y

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}

/-- `ℝ` inner product is ordinary multiplication (needed to transport scalar statements
into the ambient `E`-general form, where the ambient theorems use `inner`). -/
lemma real_inner_mul (x y : ℝ) : inner (𝕜 := ℝ) x y = x * y := by
  simp only [inner]
  exact mul_comm y x

/-- Strong convexity in the gradient-inequality form: for differentiable `f`, this is the
standard equivalent of `μ`-strong convexity,
`f y ≥ f x + ⟨∇f x, y - x⟩ + (μ/2) ‖y - x‖²`.  We work with the derivative form because
the ambient `hsc` hypothesis is itself a gradient inequality. -/
def StronglyConvexOn (f : ℝ → ℝ) (μ : ℝ) : Prop :=
  ∀ x y : ℝ, f y ≥ f x + deriv f x * (y - x) + (μ / 2) * (y - x) ^ 2

/-! ## 1. The per-step inequality from smoothness (ℝ, one dimension) -/

section ScalarPerStep

variable (f : ℝ → ℝ) (L : ℝ)

/-- **Smoothness in an arbitrary direction.**  Instantiating the quadratic upper bound at
`y = x - η • d` gives the per-step expansion with the cross term
`-η ⟨∇f x, d⟩` and the quadratic term `(L/2) η² ‖d‖²`. -/
theorem smooth_one_step_general_direction (hS : Smooth f L) (η d x : ℝ) :
    f (x - η * d) ≤ f x - η * deriv f x * d + (L / 2) * η ^ 2 * d ^ 2 := by
  have h := hS x (x - η * d)
  have hsub : x - η * d - x = -η * d := by ring
  rw [hsub] at h
  calc f (x - η * d)
      ≤ f x + deriv f x * (-η * d) + (L / 2) * (-η * d) ^ 2 := h
    _ = f x - η * deriv f x * d + (L / 2) * η ^ 2 * d ^ 2 := by ring

/-- **The corrected per-step inequality.**  Taking `d = ∇f x`, smoothness gives the
coefficient `-η (1 - ηL/2)`, not `-η`:
`f (x - η ∇f x) ≤ f x - η (1 - ηL/2) ‖∇f x‖²`.

This is the exact one-dimensional form of the parent module's
`sgd_one_step_gradient_descent` / `noisy_sgd_one_step_descent_condExp`; the coefficient is
the whole point, see `uncorrected_coefficient_fails`. -/
theorem smooth_one_step_corrected (hS : Smooth f L) (η x : ℝ) :
    f (x - η * deriv f x) ≤ f x - η * (1 - η * L / 2) * (deriv f x) ^ 2 := by
  have h := smooth_one_step_general_direction f L hS η (deriv f x) x
  have hcoef : -η * deriv f x * deriv f x + (L / 2) * η ^ 2 * (deriv f x) ^ 2
      = -η * (1 - η * L / 2) * (deriv f x) ^ 2 := by ring
  rw [show f x - η * deriv f x * deriv f x + (L / 2) * η ^ 2 * (deriv f x) ^ 2
        = f x + (-η * deriv f x * deriv f x + (L / 2) * η ^ 2 * (deriv f x) ^ 2) by ring] at h
  rw [hcoef] at h
  convert h using 1
  ring

/-- **Negative control.**  The uncorrected coefficient `-η‖∇f‖²` is false for a smooth
function: `f(x) = x²` is `2`-smooth, `η = 1/2` satisfies `ηL ≤ 1`, and at `x = 1`
`f(x - η∇f x) - f x = 0 > -2 = -η‖∇f x‖²`.  Hence any per-step lemma with the
coefficient `-η` must assume something beyond smoothness; the corrected coefficient is what
smoothness yields. -/
theorem uncorrected_coefficient_fails :
    ∃ (f : ℝ → ℝ) (η L : ℝ),
      Smooth f L ∧ 0 < L ∧ 0 < η ∧ η * L ≤ 1 ∧
        ¬ (∀ x : ℝ, f (x - η * deriv f x) - f x ≤ -η * (deriv f x) ^ 2) := by
  refine ⟨fun x => x ^ 2, (1 / 2 : ℝ), 2, ?_, by norm_num, by norm_num, by norm_num, ?_⟩
  · intro x y
    change y ^ 2 ≤ x ^ 2 + deriv (fun x : ℝ => x ^ 2) x * (y - x) + (2 / 2) * (y - x) ^ 2
    have hd : deriv (fun x : ℝ => x ^ 2) x = 2 * x := by
      simp
    rw [hd]
    have h : x ^ 2 + (2 * x) * (y - x) + (2 / 2) * (y - x) ^ 2 = y ^ 2 := by ring
    rw [h]
  · intro h
    have h1 := h 1
    norm_num at h1

end ScalarPerStep

/-! ## 2. Bridge to the arithmetic `ℚ` model (zero external noise) -/

section ArithmeticBridge

variable (f : ℝ → ℝ) (L : ℝ)

/-- **The arithmetic per-step decrease, in the `ℝ` layer, is the smoothness gap.**  The
right-hand side `f x + (-η (deriv f x)² + (L/2) η² (deriv f x)²)` is exactly the arithmetic
`descentStep` with `sigma2 = g2 = (deriv f x)²` (see
`descentStep_eq_shape_of_eq_sigma2_g2` and `descentStep_eq_corrected_coefficient`); the
`ℚ` model cannot be instantiated by a real derivative, so this is the `ℝ` shadow of that
identification, and the `ℚ` step itself is handled by the next lemma. -/
theorem smooth_descentStep_arithmetic (hS : Smooth f L) (x : ℝ) :
    f (x - η * deriv f x) ≤
      f x + (-η * (deriv f x) ^ 2 + (L / 2) * η ^ 2 * (deriv f x) ^ 2) := by
  linarith [smooth_one_step_bound f L hS η x]

/-- **The arithmetic coefficient is the corrected one.**  With `σ² = g²` the `ℚ` step
`-η g² + (η²L/2) σ²` collapses to `-η (1 - ηL/2) g²`, exactly the coefficient of
`smooth_one_step_corrected`. -/
theorem descentStep_eq_corrected_coefficient (h : DescentLemmaHypothesis) (hσ2g2 : h.sigma2 = h.g2) :
    descentStep h = -h.eta * (1 - h.eta * h.L / 2) * h.g2 := by
  rw [descentStep_eq_shape_of_eq_sigma2_g2 h hσ2g2]
  ring

end ArithmeticBridge

/-! ## 3. Convexity / strong convexity supply the ambient hypotheses -/

section ConvexityBridge

/-- **Supporting hyperplane for a convex function.**  For convex differentiable `f` on
`univ`, the derivative at `x` supports the graph: `∇f x · (y - x) ≤ f y - f x`.
This is the `μsc = 0` instance of the ambient `hsc` hypothesis (with `θstar = 0`). -/
theorem convex_supporting_hyperplane (f : ℝ → ℝ) (hf : ConvexOn ℝ (Set.univ : Set ℝ) f)
    (hdiff : Differentiable ℝ f) (x y : ℝ) :
    deriv f x * (y - x) ≤ f y - f x := by
  rcases lt_trichotomy x y with hxy | rfl | hyx
  · have h1 := ConvexOn.deriv_le_slope hf (Set.mem_univ x) (Set.mem_univ y) hxy (hdiff x)
    have h1' : deriv f x ≤ (f y - f x) / (y - x) := by
      simpa [slope, smul_eq_mul, div_eq_mul_inv, mul_comm] using h1
    exact (le_div_iff₀ (by linarith)).mp h1'
  · simp
  · have h1 := ConvexOn.slope_le_deriv hf (Set.mem_univ y) (Set.mem_univ x) hyx (hdiff x)
    have h1' : (f x - f y) / (x - y) ≤ deriv f x := by
      simpa [slope, smul_eq_mul, div_eq_mul_inv, mul_comm] using h1
    have h2 : f x - f y ≤ deriv f x * (x - y) := (div_le_iff₀ (by linarith)).mp h1'
    have h3 : deriv f x * (y - x) = -(deriv f x * (x - y)) := by ring
    rw [h3]
    linarith

/-- **Convexity gives `hsc` with modulus zero.**  With `θstar = 0`, the ambient `hsc`
`⟨x - θstar, grad x⟩ ≥ (μsc/2)‖x - θstar‖² + (f x - f θstar)` holds with `μsc = 0`
exactly when the supporting hyperplane holds.  The ambient theorem nevertheless requires
`0 < μsc`, so a positive modulus needs strong convexity (next lemma). -/
theorem convex_hsc_zero (f : ℝ → ℝ) (hf : ConvexOn ℝ (Set.univ : Set ℝ) f) (hdiff : Differentiable ℝ f)
    (x : ℝ) : deriv f x * x ≥ f x - f 0 := by
  have h := convex_supporting_hyperplane f hf hdiff x 0
  linarith

/-- **Strong convexity gives the ambient `hsc` with modulus `μsc`.**  Instantiating the
gradient form of strong convexity at `y = θstar = 0` yields exactly
`⟨x - θstar, ∇f x⟩ ≥ (μsc/2)‖x - θstar‖² + (f x - f θstar)`. -/
theorem stronglyConvexOn_hsc (f : ℝ → ℝ) (μsc : ℝ) (hsc : StronglyConvexOn f μsc) (x : ℝ) :
    deriv f x * x ≥ (μsc / 2) * x ^ 2 + (f x - f 0) := by
  have h := hsc x 0
  linarith

/-- **Strong convexity plus criticality gives minimality.**  If `0` is a critical point
(`deriv f 0 = 0`) and `f` is `μ`-strongly convex with `μ ≥ 0`, then `0` is a global
minimiser, i.e. the ambient `hmin` with `θstar = 0`. -/
theorem stronglyConvexOn_min_of_critical (f : ℝ → ℝ) (μ : ℝ) (hμ : 0 ≤ μ)
    (hsc : StronglyConvexOn f μ) (hcrit : deriv f 0 = 0) (x : ℝ) : f 0 ≤ f x := by
  have h := hsc 0 x
  rw [hcrit] at h
  simp only [sub_zero, zero_mul, add_zero] at h
  nlinarith [sq_nonneg x]

/-- **Gradient domination from smoothness and minimality.**
`‖∇f(x)‖² ≤ 2L (f(x) - f*)`, i.e. the ambient `hsmooth` with `θstar = 0`.

Proof: apply the smoothness step at `η = 1/L`; the post-step point satisfies
`f(x - ∇f x / L) ≤ f x - ‖∇f x‖²/(2L)`, and minimality of `0` bounds its value from
below by `f 0`.  This is the standard `L`-smooth convex gradient-domination bound, and it
shows that the ambient `hsmooth` hypothesis is *derived*, not assumed. -/
theorem smooth_hsmooth (f : ℝ → ℝ) (L : ℝ) (hS : Smooth f L) (hL : 0 < L)
    (hmin : ∀ y : ℝ, f 0 ≤ f y) (x : ℝ) :
    (deriv f x) ^ 2 ≤ 2 * L * (f x - f 0) := by
  have h1 := smooth_one_step_bound f L hS (1 / L) x
  have h2 : f (x - (1 / L) * deriv f x) ≥ f 0 := hmin _
  have h3 : (1 / L) * deriv f x = deriv f x / L := by ring
  rw [h3] at h1 h2
  have h4 : (L / 2) * (1 / L) ^ 2 = 1 / (2 * L) := by field_simp [ne_of_gt hL]
  rw [h4] at h1
  have hcomb : -(1 / L) * (deriv f x) ^ 2 + (1 / (2 * L)) * (deriv f x) ^ 2
      = -(deriv f x) ^ 2 / (2 * L) := by field_simp [ne_of_gt hL]; ring
  rw [show f x - (1 / L) * (deriv f x) ^ 2 + (1 / (2 * L)) * (deriv f x) ^ 2
        = f x + (-(1 / L) * (deriv f x) ^ 2 + (1 / (2 * L)) * (deriv f x) ^ 2) by ring] at h1
  rw [hcomb] at h1
  have h5 : f (x - deriv f x / L) ≤ f x + -(deriv f x) ^ 2 / (2 * L) := h1
  have h6 : f 0 ≤ f x + -(deriv f x) ^ 2 / (2 * L) := le_trans h2 h5
  have h6' : f x + -(deriv f x) ^ 2 / (2 * L) = f x - (deriv f x) ^ 2 / (2 * L) := by ring
  rw [h6'] at h6
  have h7 : (deriv f x) ^ 2 / (2 * L) ≤ f x - f 0 := by linarith
  rw [div_le_iff₀ (by positivity : 0 < 2 * L)] at h7
  nlinarith

end ConvexityBridge

/-! ## 4. The ambient per-round inequality and its integral form -/

section PerRound

variable (f : ℝ → ℝ) (L μsc η σ2 : ℝ) (θ : ℕ → Ω → ℝ) (g : ℕ → Ω → ℝ)

/-- **The ambient per-round inequality from smoothness and strong convexity.**

Given `Smooth f L`, strong convexity with modulus `μsc`, criticality `deriv f 0 = 0`, the
step-size condition, and the conditional-expectation bundle for the noisy update
`θ_{t+1} = θ_t - η g_t` (integrability of the distance, the cross term and `‖g‖²`;
collapse of the current distance; pull-out of the cross term; conditional unbiasedness
`E[g_t | ℱ] = ∇f(θ_t)`; and the second-moment bound
`E[‖g_t‖² | ℱ] ≤ ‖∇f(θ_t)‖² + σ²`), the ambient theorem
`per_round_of_ambient` instantiated at `E = ℝ`, `θstar = 0`, `grad = deriv f` yields the
per-round inequality

```
E[‖θ_{t+1} - θ*‖² | ℱ] ≤ (1 - η μsc) ‖θ_t - θ*‖² + η² σ²   for every t, a.e.
```

The only analytic inputs are `Smooth f L` (for `hsmooth`) and
`StronglyConvexOn f μsc` + `deriv f 0 = 0` (for `hsc` and `hmin`); the rest is the
stochastic bundle, which is a modelling assumption about `g_t`, not a smoothness fact. -/
theorem perRoundInequality_from_smooth_strong
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L) (hσ2 : 0 ≤ σ2)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => ⟪θ t ω - 0, g t ω⟫) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ⟪θ t ω' - 0, g t ω'⟫) ω
        = ⟪θ t ω - 0, MeasureTheory.condExp m μ (g t) ω⟫)
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖deriv f (θ t ω)‖ ^ 2 + σ2) :
    PerRoundInequality μ 0 θ g η μsc σ2 := by
  apply per_round_of_ambient μ (0 : ℝ) f (deriv f) θ g η μsc L σ2 hV_int hinner_int
    hnormg_int hVmeas hpull hunbias hvar
  · intro x
    have h1 : x * deriv f x ≥ (μsc / 2) * x ^ 2 + (f x - f 0) := by
      simpa [mul_comm] using stronglyConvexOn_hsc f μsc hsc x
    have h2 : inner (𝕜 := ℝ) (x - 0) (deriv f x) = x * deriv f x := by
      rw [show x - 0 = x by ring, real_inner_mul]
    have h3 : ‖(x - 0 : ℝ)‖ ^ 2 = x ^ 2 := by simp
    rw [h2, h3]
    exact h1
  · intro x
    have h := smooth_hsmooth f L hS hL (fun y =>
      stronglyConvexOn_min_of_critical f μsc (le_of_lt hμsc) hsc hcrit y) x
    simpa using h
  · intro x
    exact stronglyConvexOn_min_of_critical f μsc (le_of_lt hμsc) hsc hcrit x
  · exact hη
  · exact hμsc
  · exact hL
  · exact hσ2

/-- **The integral form `PerRoundIntegral`.**  Integrating the a.e. per-round inequality
(using `σ`-finiteness for `integral_condExp` and probability for the constant term) gives
`A (t+1) ≤ (1 - η μsc) A t + η² σ²` with `A t = ∫ ‖θ_t - θ*‖²`. -/
theorem perRoundIntegral_from_smooth_strong
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L) (hσ2 : 0 ≤ σ2)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => ⟪θ t ω - 0, g t ω⟫) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ⟪θ t ω' - 0, g t ω'⟫) ω
        = ⟪θ t ω - 0, MeasureTheory.condExp m μ (g t) ω⟫)
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖deriv f (θ t ω)‖ ^ 2 + σ2)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    PerRoundIntegral μ 0 θ η μsc σ2 := by
  have hper : PerRoundInequality μ 0 θ g η μsc σ2 :=
    perRoundInequality_from_smooth_strong f L μsc η σ2 θ g hS hsc hcrit hη hμsc hL hσ2
      hV_int hinner_int hnormg_int hVmeas hpull hunbias hvar
  exact perRoundIntegral_of_ae μ 0 θ g η μsc σ2 hupdate hper hV_int hσf hprob

/-- **The mean squared-distance rate.**  Telescoping `PerRoundIntegral` over `T` rounds and
dividing by `T η μsc` gives
`(1/T) Σ_{t<T} A t ≤ A 0/(T η μsc) + η σ²/μsc`,
the `ℝ` rate for the average expected squared distance to the optimum. -/
theorem mean_distance_rate_from_smooth_strong
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L) (hσ2 : 0 ≤ σ2)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => ⟪θ t ω - 0, g t ω⟫) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ⟪θ t ω' - 0, g t ω'⟫) ω
        = ⟪θ t ω - 0, MeasureTheory.condExp m μ (g t) ω⟫)
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖deriv f (θ t ω)‖ ^ 2 + σ2)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (T : ℕ) (hT : 0 < (T : ℝ)) :
    Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ 0 t) / (T : ℝ) ≤
      expectedDistSq μ θ 0 0 / ((T : ℝ) * η * μsc) + η * σ2 / μsc := by
  have hper : PerRoundIntegral μ 0 θ η μsc σ2 :=
    perRoundIntegral_from_smooth_strong f L μsc η σ2 θ g hS hsc hcrit hη hμsc hL hσ2
      hupdate hV_int hinner_int hnormg_int hVmeas hpull hunbias hvar hσf hprob
  exact mean_distance_rate μ 0 θ η μsc σ2 hper T hT hη.1 hμsc

end PerRound

/-! ## 5. The expectation-valued per-step inequality with external noise -/

section NoisyExpectation

variable (f : ℝ → ℝ) (L : ℝ) (θ : ℕ → Ω → ℝ) (g : ℕ → Ω → ℝ) (η σ2 : ℝ)

/-- **Smoothness is the ambient upper quadratic bound** in one dimension: with
`grad = deriv f`, the `hsmooth_up` hypothesis of the noisy one-step theorem is exactly
`Smooth f L` (the inner product is multiplication and `‖y - x‖² = (y - x)²`). -/
theorem smooth_to_hsmooth_up_real (hS : Smooth f L) :
    ∀ x y : ℝ, f y ≤ f x + inner (𝕜 := ℝ) (deriv f x) (y - x) + (L / 2) * ‖y - x‖ ^ 2 := by
  intro x y
  simpa [real_inner_mul] using hS x y

/-- **The expectation-valued per-step inequality from smoothness (external noise).**

For the noisy update `θ_{t+1} = θ_t - η g_t` with `g_t` conditionally unbiased for
`∇f(θ_t)` and conditional second moment `≤ ‖∇f(θ_t)‖² + σ²`, smoothness gives, for every
round and almost every `ω`,

```
E[f(θ_{t+1}) - f* | ℱ] ≤ (f(θ_t) - f*) - η(1 - ηL/2)‖∇f(θ_t)‖² + (η²L/2)σ².
```

This is the parent module's `noisy_per_step_condExp` with `hsmooth_up` supplied by
`smooth_to_hsmooth_up_real`; the conditional-expectation bundle is the remaining modelling
input (it is where the noise variance enters, not the smoothness bound). -/
theorem per_step_inequality_from_smooth_expectation
    (hS : Smooth f L) (hL : 0 ≤ L)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hfpost_int : ∀ t, MeasureTheory.Integrable
      (fun ω => f (θ t ω - η • g t ω) - f 0) μ)
    (hf_int : ∀ t, MeasureTheory.Integrable (fun ω => f (θ t ω) - f 0) μ)
    (hcross_int : ∀ t, MeasureTheory.Integrable
      (fun ω => inner (𝕜 := ℝ) (deriv f (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => f (θ t ω') - f 0) ω = f (θ t ω) - f 0)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (deriv f (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (deriv f (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖deriv f (θ t ω)‖ ^ 2 + σ2) :
    ∀ᵐ ω ∂μ, ∀ t : ℕ,
      MeasureTheory.condExp m μ (fun ω' => f (θ (t + 1) ω') - f 0) ω ≤
        (f (θ t ω) - f 0) - η * (1 - η * L / 2) * ‖deriv f (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 :=
  noisy_per_step_condExp f (deriv f) 0 θ g η L σ2 hupdate (smooth_to_hsmooth_up_real f L hS)
    hL hfpost_int hf_int hcross_int hnormg_int hfcollapse hpull hunbias hvar

/-- **The expectation-valued gradient rate from smoothness (external noise).**

With the same bundle, minimality of `0`, `0 < η`, `0 < L`, `ηL ≤ 1`, `0 ≤ σ²`,
`σ`-finiteness and probability of `μ`, the averaged expected squared gradient norm obeys

```
(1/T) Σ_{t<T} E‖∇f(θ_t)‖² ≤ 2 (f(θ_0) - f*)/(Tη) + ηL σ².
```

This is the parent module's `noisy_rate_from_noisy_one_step_condExp` instantiated with
`grad = deriv f` and `hsmooth_up` from `Smooth f L`. -/
theorem gradient_rate_from_smooth_expectation
    (hS : Smooth f L) (hL : 0 < L)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hfpost_int : ∀ t, MeasureTheory.Integrable
      (fun ω => f (θ t ω - η • g t ω) - f 0) μ)
    (hf_int : ∀ t, MeasureTheory.Integrable (fun ω => f (θ t ω) - f 0) μ)
    (hcross_int : ∀ t, MeasureTheory.Integrable
      (fun ω => inner (𝕜 := ℝ) (deriv f (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => f (θ t ω') - f 0) ω = f (θ t ω) - f 0)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (deriv f (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (deriv f (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖deriv f (θ t ω)‖ ^ 2 + σ2)
    (hG_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖deriv f (θ t ω)‖ ^ 2) μ)
    (hmin : ∀ y : ℝ, f 0 ≤ f y)
    (hT : 0 < T) (hη : 0 < η) (hηL : η * L ≤ 1) (hσ2 : 0 ≤ σ2)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    Finset.sum (Finset.range T) (fun t => ∫ ω, ‖deriv f (θ t ω)‖ ^ 2 ∂μ) / (T : ℝ) ≤
      2 * (∫ ω, f (θ 0 ω) - f 0 ∂μ) / ((T : ℝ) * η) + η * L * σ2 :=
  noisy_rate_from_noisy_one_step_condExp f (deriv f) 0 θ g η L σ2 T hupdate
    (smooth_to_hsmooth_up_real f L hS) (le_of_lt hL) hfpost_int hf_int hcross_int hnormg_int hfcollapse
    hpull hunbias hvar hG_int hmin hT hη hL hηL hσ2 hσf hprob

end NoisyExpectation

end LeanFormalization
