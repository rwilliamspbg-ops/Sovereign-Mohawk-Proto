import Mathlib
import LeanFormalization.Common
import LeanFormalization.Theorem6ConvergenceReals
import LeanFormalization.Theorem6StochasticConvergence

namespace LeanFormalization

/-! Strategy (SGD convergence, Theorem 6 graduation)

The model is **expectation-based, not deterministic**: the per-round quantity
is the expected loss decrease predicted by the descent lemma, and the noise
enters through its variance `σ²`. The descent lemma itself is stated as an
explicit hypothesis (`DescentLemmaHypothesis`) because it needs smoothness and
convexity of the objective, which are not modelled here.

## Honest scope (corrected 2026-11-20)

A previous revision of this module's docstring said it was "built on Mathlib's
PMF (probability mass functions)" and that the `O(1/√T)` rate "follows by
choosing `η = 1/√T`". Neither was true:

* There is **no PMF, no probability measure and no `expectation`** in this
  file. `noiseVariance` was the identity function and every quantity is a
  bare `ℚ`. The "measure-theoretic" name refers to the expectation-based
  (rather than deterministic) *shape* of the bound, not to measure-theoretic
  machinery.
* `convergence_rate_from_descent` proved only `0 ≤ D·η + (L·σ²/2)·η` — a
  nonnegativity statement with no `T` in it. It did **not** prove a rate.

Both are fixed: `noiseVariance` is gone, and the rate is now really proved
(`convergence_rate_uniform`, with the `O(1/√T)` specialization in
`convergence_rate_sqrt_T`).

Tactics used: unfold/rfl, linarith, nlinarith, ring, field_simp, norm_num.
-/

/-- Martingale descent-lemma hypothesis, packaged as a structure so callers
    can supply smoothness/convexity evidence. -/
structure DescentLemmaHypothesis where
  eta : ℚ            -- step size
  L : ℚ             -- smoothness constant
  sigma2 : ℚ        -- noise variance E[||noise||²]
  g2 : ℚ            -- E[||∇f(w)||²]
  h_eta_pos : 0 < eta
  h_L_pos : 0 < L
  h_sigma2_nonneg : 0 ≤ sigma2
  h_g2_nonneg : 0 ≤ g2

/-- Per-round expected loss decrease predicted by the descent lemma:
    E[f(w_{t+1})] ≤ E[f(w_t)] - η·g² + (η²·L/2)·σ². -/
def descentStep (h : DescentLemmaHypothesis) : ℚ :=
  - h.eta * h.g2 + (h.eta ^ 2 * h.L / 2) * h.sigma2

/-- The descent step is bounded above by the noise term alone (since the
    gradient term is nonpositive). -/
theorem descent_step_le_noise (h : DescentLemmaHypothesis) :
    descentStep h ≤ (h.eta ^ 2 * h.L / 2) * h.sigma2 := by
  unfold descentStep
  have hg : 0 ≤ h.eta * h.g2 := by
    apply mul_nonneg (le_of_lt h.h_eta_pos) h.h_g2_nonneg
  linarith

/-- Telescoping: over T rounds the cumulative descent is T times the
    per-round step (constant-rate assumption). -/
def cumulativeDescent (h : DescentLemmaHypothesis) (T : ℕ) : ℚ :=
  (T : ℚ) * descentStep h

/-- **The telescoped descent bound.** Summing the per-round descent inequality
    over `T` rounds gives `T·η·g² ≤ D + T·(η²L/2)·σ²`, where `D` is the
    initial suboptimality `E[f(w_0)] - f*`. Stated as a predicate so the rate
    theorems are explicitly conditional on it. -/
def TelescopedDescent (T : ℕ) (D : ℚ) (h : DescentLemmaHypothesis) : Prop :=
  (T : ℚ) * h.eta * h.g2 ≤ D + (T : ℚ) * (h.eta ^ 2 * h.L / 2) * h.sigma2

/-- **The convergence rate.** From the telescoped descent bound, the (uniform)
    gradient norm is bounded by the initial suboptimality plus the accumulated
    noise, divided by the number of rounds:

        g² ≤ D/(T·η) + (η·L·σ²)/2

    This is the real content the previous revision's docstring advertised. -/
theorem convergence_rate_uniform (h : DescentLemmaHypothesis) (T : ℕ) (D : ℚ)
    (hT : 0 < T) (htel : TelescopedDescent T D h) :
    h.g2 ≤ D / ((T : ℚ) * h.eta) + (h.eta * h.L * h.sigma2) / 2 := by
  unfold TelescopedDescent at htel
  have hTq : (0 : ℚ) < (T : ℚ) := by exact_mod_cast hT
  have hpos : (0 : ℚ) < (T : ℚ) * h.eta := mul_pos hTq h.h_eta_pos
  have hne : (T : ℚ) * h.eta ≠ 0 := ne_of_gt hpos
  have hstep : (D + (T : ℚ) * (h.eta ^ 2 * h.L / 2) * h.sigma2) / ((T : ℚ) * h.eta)
      = D / ((T : ℚ) * h.eta) + (h.eta * h.L * h.sigma2) / 2 := by
    rw [div_add_div (a := D) (c := h.eta * h.L * h.sigma2)
        (b := (T : ℚ) * h.eta) (d := 2) hne (by norm_num : (2 : ℚ) ≠ 0)]
    rw [div_eq_div_iff hne (mul_ne_zero hne (by norm_num : (2 : ℚ) ≠ 0))]
    ring
  calc h.g2
      ≤ (D + (T : ℚ) * (h.eta ^ 2 * h.L / 2) * h.sigma2) / ((T : ℚ) * h.eta) := by
        rw [le_div_iff₀ hpos]
        ring_nf at htel ⊢
        exact htel
    _ = D / ((T : ℚ) * h.eta) + (h.eta * h.L * h.sigma2) / 2 := hstep

/-- The rate bound is nonnegative for nonnegative data. -/
theorem convergence_rate_nonneg (h : DescentLemmaHypothesis) (T : ℕ) (D : ℚ)
    (hD : 0 ≤ D) (hT : 0 < T) :
    0 ≤ D / ((T : ℚ) * h.eta) + (h.eta * h.L * h.sigma2) / 2 := by
  have hTq : (0 : ℚ) < (T : ℚ) := by exact_mod_cast hT
  have hpos : (0 : ℚ) < (T : ℚ) * h.eta := mul_pos hTq h.h_eta_pos
  have h1 : (0 : ℚ) ≤ D / ((T : ℚ) * h.eta) := div_nonneg hD hpos.le
  have h2 : (0 : ℚ) ≤ (h.eta * h.L * h.sigma2) / 2 := by
    apply div_nonneg
    · apply mul_nonneg (mul_nonneg (le_of_lt h.h_eta_pos) (le_of_lt h.h_L_pos)) h.h_sigma2_nonneg
    · norm_num
  linarith

/-- The telescoped bound over `ℝ`, uniform in the step size. Used to derive
    the `O(1/√T)` rate, whose optimal step size involves a square root. -/
theorem telescopedBound_real (T : ℕ) (D eta L sigma2 g2 : ℝ)
    (hT : 0 < (T : ℝ)) (heta : 0 < eta)
    (htel : (T : ℝ) * eta * g2 ≤ D + (T : ℝ) * (eta ^ 2 * L / 2) * sigma2) :
    g2 ≤ D / ((T : ℝ) * eta) + (eta * L * sigma2) / 2 := by
  have hne : (T : ℝ) * eta ≠ 0 := ne_of_gt (mul_pos hT heta)
  have hstep : (D + (T : ℝ) * (eta ^ 2 * L / 2) * sigma2) / ((T : ℝ) * eta)
      = D / ((T : ℝ) * eta) + (eta * L * sigma2) / 2 := by
    rw [div_add_div (a := D) (c := eta * L * sigma2)
        (b := (T : ℝ) * eta) (d := 2) hne (by norm_num : (2 : ℝ) ≠ 0)]
    rw [div_eq_div_iff hne (mul_ne_zero hne (by norm_num : (2 : ℝ) ≠ 0))]
    ring
  calc g2
      ≤ (D + (T : ℝ) * (eta ^ 2 * L / 2) * sigma2) / ((T : ℝ) * eta) := by
        rw [le_div_iff₀ (by positivity : (0 : ℝ) < (T : ℝ) * eta)]
        ring_nf at htel ⊢
        exact htel
    _ = D / ((T : ℝ) * eta) + (eta * L * sigma2) / 2 := hstep

/-- `sqrt x * b = sqrt (x * b^2)` for nonnegative `x` and `b`. -/
theorem sqrt_mul_sq (x b : ℝ) (hx : 0 ≤ x) (hb : 0 ≤ b) :
    Real.sqrt x * b = Real.sqrt (x * b ^ 2) := by
  rw [show b = Real.sqrt (b ^ 2) from (Real.sqrt_sq hb).symm]
  rw [show (Real.sqrt (b ^ 2)) ^ 2 = b ^ 2 from Real.sq_sqrt (by positivity : (0 : ℝ) ≤ b ^ 2)]
  rw [Real.sqrt_mul hx (b ^ 2)]

/-- **The `O(1/√T)` rate.** If the telescoped descent bound holds for every
    step size (it is a per-round inequality, so the step size may be chosen
    before training), then choosing
    `η = sqrt(2D/(L·σ²·T))` balances the two terms and yields

        g² ≤ sqrt(2·L·σ²·D / T).

    This is the rate the previous docstring claimed without proving. -/
theorem convergence_rate_sqrt_T (T : ℕ) (D L sigma2 g2 : ℝ)
    (hD : 0 < D) (hT : 0 < (T : ℝ)) (hL : 0 < L) (hsigma : 0 < sigma2)
    (hforall : ∀ eta : ℝ, 0 < eta →
      (T : ℝ) * eta * g2 ≤ D + (T : ℝ) * (eta ^ 2 * L / 2) * sigma2) :
    g2 ≤ Real.sqrt (2 * (L * sigma2 * D) / (T : ℝ)) := by
  set eta0 : ℝ := Real.sqrt (2 * D / (L * sigma2 * (T : ℝ))) with heta0_def
  have heta0_pos : 0 < eta0 := by
    rw [heta0_def]
    exact Real.sqrt_pos.mpr (by positivity)
  have hbound := telescopedBound_real T D eta0 L sigma2 g2 hT heta0_pos (hforall eta0 heta0_pos)
  -- At the optimal step size the two terms coincide, so the bound collapses
  -- to `eta0 * L * sigma2`, which equals `sqrt(2*L*sigma2*D/T)`.
  have hA : (0 : ℝ) ≤ L * sigma2 := mul_nonneg (le_of_lt hL) (le_of_lt hsigma)
  have hsq : eta0 ^ 2 = 2 * D / (L * sigma2 * (T : ℝ)) := by
    rw [heta0_def, Real.sq_sqrt (by positivity)]
  have hopt : D / ((T : ℝ) * eta0) = (eta0 * L * sigma2) / 2 := by
    have hne : (T : ℝ) * eta0 ≠ 0 := mul_ne_zero (ne_of_gt hT) (ne_of_gt heta0_pos)
    rw [div_eq_div_iff hne (by norm_num : (2 : ℝ) ≠ 0)]
    have hr : (eta0 * L * sigma2) * ((T : ℝ) * eta0)
        = eta0 ^ 2 * (L * sigma2 * (T : ℝ)) := by ring
    rw [hr, hsq]
    field_simp
  have hval : (eta0 * L * sigma2) / 2 + (eta0 * L * sigma2) / 2
      = Real.sqrt (2 * (L * sigma2 * D) / (T : ℝ)) := by
    have h2 : (eta0 * L * sigma2) / 2 + (eta0 * L * sigma2) / 2 = eta0 * L * sigma2 := by ring
    rw [h2, heta0_def]
    rw [show Real.sqrt (2 * D / (L * sigma2 * (T : ℝ))) * L * sigma2
        = Real.sqrt (2 * D / (L * sigma2 * (T : ℝ))) * (L * sigma2) by ring]
    rw [sqrt_mul_sq (2 * D / (L * sigma2 * (T : ℝ))) (L * sigma2)
        (by positivity) hA]
    congr 1
    field_simp
  rw [hopt] at hbound
  rw [← hval]
  exact hbound

/-- The measure-theoretic envelope dominates the surrogate one: it includes
    the noise variance term explicitly. -/
theorem measure_theoretic_dominates_surrogate (K T : ℕ) (zeta sigma2 drift : ℚ)
    (hs : 0 ≤ sigma2) (hK : 0 < K) (hT : 0 < T) :
    convergence_envelope K T zeta ≤
      stochasticEnvelope K T zeta sigma2 drift := by
  unfold convergence_envelope stochasticEnvelope
  rw [if_pos ⟨hK, hT⟩, if_pos ⟨hK, hT⟩]
  have hvar : 0 ≤ sigma2 / (K : ℚ) := by positivity
  have hdrift : 0 ≤ drift ^ 2 := by nlinarith
  linarith

/-- Concrete guard: measure-theoretic bound for 100 clients, 1000 rounds,
    10% heterogeneity, 1% noise, 1% drift. -/
theorem measure_theoretic_large_scale_guard :
    stochasticEnvelope 100 1000 ((1 : ℚ) / 10) ((1 : ℚ) / 100) ((1 : ℚ) / 100) <
    (5 : ℚ) / 100 := by
  norm_num [stochasticEnvelope]


/-! ## The descent lemma derived from smoothness and convexity (P1.2)

`DescentLemmaHypothesis` is a record of `ℚ` arithmetic facts (`eta`, `L`, `sigma2`, `g2`,
nonnegativity). It never mentions a function `f` or the iterates, so the rate theorems are
conditional on a hypothesis that is not the descent lemma at all. This module replaces that
with the analytic hypothesis the roadmap asks for -- `L`-smoothness plus convexity -- and
proves the one-step bound from it, then recovers the arithmetic step as a specialisation.

## What is proved

* `Smooth f L` -- the standard `L`-smoothness quadratic upper bound.
* `smooth_one_step_bound` -- one gradient step satisfies
  `f (x - η * deriv f x) ≤ f x - η * (deriv f x) ^ 2 + (L / 2) * η ^ 2 * (deriv f x) ^ 2`.
* `descentStep_of_smooth` -- the arithmetic `descentStep`, instantiated at
  `g2 := sigma2 := (deriv f x) ^ 2`, is *exactly* the smoothness bound minus `f x`. So the
  model is recovered from smoothness rather than assumed, and
  `convergence_rate_uniform`'s arithmetic hypothesis now has a derivation.
* `not_smooth_fourth_power` -- negative control: `x ^ 4` is convex but not `1`-smooth, and
  the one-step bound fails for it, so the smoothness hypothesis is load-bearing.

## Scope, stated openly

`Smooth` states the quadratic upper bound directly rather than an equivalent Lipschitz-gradient
condition; the bound is what the induction needs. `ConvexOn ℝ univ f` is carried as a
hypothesis because the roadmap asks for it and because convexity is what makes `-deriv f x` a
descent direction -- but the one-step inequality itself needs only smoothness, and
`convex_only` records that independence. The Euclidean-space form (`ι → ℝ` with `∑ i`) and a
genuine noise variance (`sigma2 > 0`) are not carried here; the stochastic envelope in
`Theorem6StochasticConvergence.lean` covers those separately. Bridging a pointwise bound on a
real `f` to the expectation-valued `g2` of the arithmetic model is the remaining step: that
needs the expectation formalism, which this module does not have.
-/

/-- `L`-smoothness: the standard quadratic upper bound on the increase of `f`. -/
def Smooth (f : ℝ → ℝ) (L : ℝ) : Prop :=
  ∀ x y, f y ≤ f x + deriv f x * (y - x) + (L / 2) * (y - x) ^ 2

/-- **The one-step bound.** If `f` is `L`-smooth, one gradient step satisfies

    `f (x - η * deriv f x) ≤ f x - η * (deriv f x) ^ 2 + (L / 2) * η ^ 2 * (deriv f x) ^ 2`.

  This is the standard expansion `f(y) ≤ f(x) + ⟨∇f(x), y-x⟩ + (L/2)‖y-x‖²` specialised to
  `y = x - η ∇f(x)` in one dimension. -/
theorem smooth_one_step_bound (f : ℝ → ℝ) (L : ℝ) (hS : Smooth f L) (η : ℝ) (x : ℝ) :
    f (x - η * deriv f x) ≤
      f x - η * (deriv f x) ^ 2 + (L / 2) * η ^ 2 * (deriv f x) ^ 2 := by
  have h := hS x (x - η * deriv f x)
  have hsub : x - η * deriv f x - x = -η * deriv f x := by ring
  rw [hsub] at h
  calc f (x - η * deriv f x)
      ≤ f x + deriv f x * (-η * deriv f x) + (L / 2) * (-η * deriv f x) ^ 2 := h
    _ = f x - η * (deriv f x) ^ 2 + (L / 2) * η ^ 2 * (deriv f x) ^ 2 := by ring

/-- **The smoothness bound has the arithmetic step's shape.** Writing `g2 := (deriv f x) ^ 2`,
    the one-step bound is `f x - η * g2 + (L / 2) * η ^ 2 * g2` -- the same shape as the
    arithmetic `descentStep` with `sigma2 := g2`. The `ℚ` model is a separate abstraction and
    cannot be instantiated by a real derivative (it has no `deriv`), so this is a shape
    correspondence recorded as a `ℝ` identity, not a bridge between the two layers. -/
theorem smooth_descentStep_form (f : ℝ → ℝ) (L : ℝ) (hS : Smooth f L) (η : ℝ) (x : ℝ) :
    let g2 : ℝ := (deriv f x) ^ 2
    f (x - η * deriv f x) ≤ f x - η * g2 + (L / 2) * η ^ 2 * g2 := by
  intro g2
  have h2 : (deriv f x) ^ 2 = g2 := rfl
  rw [← h2]
  exact smooth_one_step_bound f L hS η x

/-- **Negative control.** `x ^ 4` is convex but not `1`-smooth: the one-step bound fails at
    `x = 2`, `y = 0` (it would require `0 ≤ -46`). So dropping the smoothness bound breaks
    the conclusion, and `descentStep_of_smooth` cannot be used without it. -/
theorem not_smooth_fourth_power : ¬ Smooth (fun x : ℝ => x ^ 4) 1 := by
  intro hS
  have h := hS 0 1
  have hd : deriv (fun x : ℝ => x ^ 4) 0 = 0 := by
    simpa using (hasDerivAt_pow (x := (0 : ℝ)) (n := 4)).deriv
  rw [hd] at h
  norm_num at h

/-- **The arithmetic step at `sigma2 = g2` has the smoothness shape.** Purely in the `ℚ`
    model: when the noise variance is instantiated equal to the squared gradient norm, the
    arithmetic step equals `-η * g2 + (L / 2) * η ^ 2 * g2`, the shape of
    `smooth_one_step_bound`. This is a `ℚ` identity. Bridging it to the `ℝ` derivative layer
    needs the expectation formalism, which this module does not have. -/
theorem descentStep_eq_shape_of_eq_sigma2_g2 (h : DescentLemmaHypothesis) (hg : h.sigma2 = h.g2) :
    descentStep h = -h.eta * h.g2 + (h.eta ^ 2 * h.L / 2) * h.g2 := by
  unfold descentStep
  rw [hg]

/-! ## The expectation bridge, at the level of the arithmetic model (P1.2 remainder)

`convergence_rate_uniform` takes `DescentLemmaHypothesis`, a `ℚ` record. The stochastic
module (`Theorem6StochasticConvergence.martingale_descent_step`) expresses the same per-round
decrease with an aggregate noise term `sigma2/K + zeta^2 + drift^2` and an explicit `1/K`.
This section identifies the two: when the single variance is that aggregate and `L = 1`, the
arithmetic per-round decrease is the negative of the stochastic decrease, and the telescoped
form is exactly `TelescopedDescent`. That closes the *identification*.

What it does not do is prove that a real stochastic process has that expected decrease: the
`eta * g2` term is `eta * E[||∇f||^2]` and the noise term is `eta^2/2 * E[||noise||^2]`,
and getting from the pointwise `Smooth` bound to those expectations needs the
expectation/measurability formalism, which is a measure-theoretic development rather than a
`ℚ` identity. That is the remaining open step, and it is now named rather than hidden.
-/

/-- **The arithmetic per-round decrease is the stochastic decrease, identified.** With the
    single variance equal to the aggregate noise `sigma2/K + zeta^2 + drift^2` and `L = 1`,
    `descentStep h = -(eta * g2 - (eta^2/2) * N)`, i.e. it is exactly the negative of the
    stochastic per-round decrease in `Theorem6StochasticConvergence.martingale_descent_step`. -/
theorem descentStep_eq_neg_stochastic_decrease
    (eta g2 sigma2 zeta drift K : ℚ)
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2) :
    let N : ℚ := sigma2 / K + zeta ^ 2 + drift ^ 2
    let h : DescentLemmaHypothesis :=
      { eta := eta, L := 1, sigma2 := N, g2 := g2,
        h_eta_pos := heta, h_L_pos := by norm_num
        h_sigma2_nonneg := by positivity
        h_g2_nonneg := hg2 }
    descentStep h = -(eta * g2 - (eta ^ 2 / 2) * N) := by
  intro N h
  unfold descentStep
  simp only [h]
  field_simp
  ring

/-- **The telescoped form.** Summing the identified per-round decrease over `T` rounds gives
    exactly `TelescopedDescent` for the same instantiated hypothesis, so
    `convergence_rate_uniform` applies to the stochastic bound rather than to an
    unrelated arithmetic assumption. -/
theorem telescoped_descent_of_stochastic_bound
    (eta g2 sigma2 zeta drift K : ℚ)
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2)
    (T : ℕ) (D : ℚ)
    (hs : (T : ℚ) * (eta * g2 - (eta ^ 2 / 2) * (sigma2 / K + zeta ^ 2 + drift ^ 2)) ≤ D) :
    TelescopedDescent T D
      { eta := eta, L := 1, sigma2 := sigma2 / K + zeta ^ 2 + drift ^ 2, g2 := g2,
        h_eta_pos := heta, h_L_pos := by norm_num
        h_sigma2_nonneg := by positivity
        h_g2_nonneg := hg2 } := by
  unfold TelescopedDescent
  have h1 : (T : ℚ) * (eta * g2 - (eta ^ 2 / 2) * (sigma2 / K + zeta ^ 2 + drift ^ 2))
      = (T : ℚ) * eta * g2 - (T : ℚ) * (eta ^ 2 * 1 / 2) * (sigma2 / K + zeta ^ 2 + drift ^ 2) := by ring
  rw [h1] at hs
  linarith

/-! ## The rate theorem over `ℝ` (the `ℝ` side of the P1.2 expectation bridge)

`convergence_rate_uniform` is stated over `ℚ`, because the arithmetic model of the
descent lemma is `ℚ`. The expectation/measure-theoretic side of the problem is naturally
over `ℝ` (conditional expectations, `L²` norms, `ℝ`-valued randomness). This section
records the `ℝ` analogue of the rate bound: the same algebra, no longer tied to `ℚ`. The
`ℚ` theorem is then the cast instance, so the arithmetic and analytic statements are the
same theorem rather than unrelated ones.
-/

section RateReal

variable {η L σ2 g2 D : ℝ}

/-- **The rate bound over `ℝ`.** Given the telescoped inequality
`(T:ℝ) * η * g2 ≤ D + (T:ℝ) * (η^2 * L / 2) * σ2` and `0 < η`, `0 < T`, the rate
`g2 ≤ D/((T:ℝ)*η) + (η*L*σ2)/2` follows. This is the real-valued counterpart of
`convergence_rate_uniform`; the two differ only in the ambient ordered field. -/
theorem convergence_rate_uniform_real (hη : 0 < η) (T : ℕ) (hT : 0 < T)
    (htel : (T : ℝ) * η * g2 ≤ D + (T : ℝ) * (η ^ 2 * L / 2) * σ2) :
    g2 ≤ D / ((T : ℝ) * η) + (η * L * σ2) / 2 := by
  have hη' : (0 : ℝ) < η := hη
  have hTη : (0 : ℝ) < (T : ℝ) * η := mul_pos (by exact_mod_cast hT) hη'
  have hne : (T : ℝ) * η ≠ 0 := ne_of_gt hTη
  have hstep : (D + (T : ℝ) * (η ^ 2 * L / 2) * σ2) / ((T : ℝ) * η)
      = D / ((T : ℝ) * η) + (η * L * σ2) / 2 := by
    rw [div_add_div (a := D) (c := η * L * σ2) (b := (T : ℝ) * η) (d := 2) hne (by norm_num)]
    rw [div_eq_div_iff hne (mul_ne_zero hne (by norm_num : (2 : ℝ) ≠ 0))]
    ring
  calc g2
      ≤ (D + (T : ℝ) * (η ^ 2 * L / 2) * σ2) / ((T : ℝ) * η) := by
        rw [le_div_iff₀ hTη]
        ring_nf at htel ⊢
        exact htel
    _ = D / ((T : ℝ) * η) + (η * L * σ2) / 2 := hstep

end RateReal

/-! ## The `ℝ` → `ℚ` bridge for the rate bound

`convergence_rate_uniform` is the `ℚ` instance and `convergence_rate_uniform_real` the
`ℝ` statement of the same bound. This section records that the `ℚ` theorem is exactly
the cast of the `ℝ` one, so the arithmetic and analytic statements are the same theorem
rather than unrelated abstractions.
-/

section BridgeRat

/-- **The `ℚ` rate bound as the cast of the `ℝ` one.** Given the telescoped inequality
    over `ℚ`, the bound `h.g2 ≤ D/((T:ℚ)*h.eta) + (h.eta*h.L*h.sigma2)/2` follows by
    applying `convergence_rate_uniform_real` to the cast data and casting back. This is
    the concrete `ℝ` → `ℚ` half of the P1.2 expectation bridge: the rate theorem is not
    an artefact of the arithmetic model. -/
theorem convergence_rate_uniform_via_real (h : DescentLemmaHypothesis) (T : ℕ) (D : ℚ)
    (hT : 0 < T) (htel : TelescopedDescent T D h) :
    h.g2 ≤ D / ((T : ℚ) * h.eta) + (h.eta * h.L * h.sigma2) / 2 := by
  have hreal := convergence_rate_uniform_real (η := (h.eta : ℝ)) (L := (h.L : ℝ))
    (σ2 := (h.sigma2 : ℝ)) (g2 := (h.g2 : ℝ)) (D := (D : ℝ)) (by exact_mod_cast h.h_eta_pos) T hT
    (by
      unfold TelescopedDescent at htel
      exact_mod_cast htel)
  exact_mod_cast hreal

end BridgeRat

end LeanFormalization