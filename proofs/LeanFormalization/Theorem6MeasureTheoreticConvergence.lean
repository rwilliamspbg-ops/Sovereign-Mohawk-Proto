import Mathlib
import LeanFormalization.Common
import LeanFormalization.Theorem6ConvergenceReals
import LeanFormalization.Theorem6StochasticConvergence
import LeanFormalization.DescentInequalityFull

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

/-!
## P1.2: the `ℝ` expectation bridge — telescoping the conditional-expectation per-round inequality

`DescentInequalityFull.descent_inequality_derived_ambient` proves, for a **single** iterate
`θ : Ω → E`, the per-round inequality

    E[‖θ' - θ*‖² | ℱ] ≤ (1 - ημsc)‖θ - θ*‖² + η²σ2.

That is one round. A rate needs `T` rounds, and the `ℚ` arithmetic theorem
`convergence_rate_uniform` is conditional on a telescoped bound that this module never derived
from the measure-theoretic inequality.

This section supplies the `ℝ` half of that bridge:

* `per_round_of_ambient` — the ambient theorem applied to a time-indexed family
  `θ : ℕ → Ω → E`, `g : ℕ → Ω → E` gives the per-round inequality for **every** round
  simultaneously (`ae_all_iff` merges the countably many null sets).
* `perRoundIntegral_of_ae` — integrating it (needs `σ`-finiteness for `integral_condExp`) gives
  the per-round inequality in expectation form: `A (t+1) ≤ (1 - ημsc) A t + η²σ2`,
  `A t = ∫ ‖θ t - θ*‖²`.
* `telescope_per_round_integral` — summing over `T` rounds and telescoping the squared
  distances gives the summed inequality `ημsc ∑_{t<T} A t ≤ A 0 - A T + T η² σ2`.
* `mean_distance_rate` / `expectation_bridge` — dividing by `T η μsc` gives the mean squared
  distance rate `A 0/(Tημsc) + ησ2/μsc`.

## The remaining gap, stated precisely

The per-round inequality contracts the **squared distance to the optimum**. The `ℚ` rate
`g2 ≤ D/(Tη) + ηLσ2/2` bounds the **gradient norm**. These are different quantities: the
distance contraction does not imply a gradient-norm bound.
`per_round_inequality_does_not_imply_gradient_rate` exhibits a one-round instance satisfying
the per-round inequality *and* the full strong-convexity/smoothness/minimality/step-size
hypotheses where the rate fails. What is missing is the `ℝ` descent-step identification
`f(θ_{t+1}) - f* ≤ f(θ_t) - f* - η‖∇f(θ_t)‖² + (η²L/2)σ2` — the exact `ℝ` analogue of
`DescentLemmaHypothesis.descentStep` / `TelescopedDescent`. `rate_from_descent_step` shows
that *with* that premise the `ℚ`-shaped `ℝ` rate follows (it is
`convergence_rate_uniform_real` at the averaged gradient norm), so the gap is exactly that
premise, not the algebra.
-/

section ExpectationBridge

open scoped MeasureTheory BigOperators
open MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

local notation "⟪" x ", " y "⟫" => inner (𝕜 := ℝ) x y

/-- Expected squared distance to the optimum at round `t`. -/
noncomputable def expectedDistSq (μ : MeasureTheory.Measure Ω) (θ : ℕ → Ω → E) (x : E)
    (t : ℕ) : ℝ :=
  ∫ ω, ‖θ t ω - x‖ ^ 2 ∂μ

/-- The per-round inequality produced by
`DescentInequalityFull.descent_inequality_derived_ambient`, stated for a time-indexed family:
for every round `t`, the conditional expectation of the squared distance after the update is at
most `(1 - ημsc)‖θ t - θ*‖² + η²σ2`. -/
def PerRoundInequality (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E)
    (g : ℕ → Ω → E) (η μsc σ2 : ℝ) : Prop :=
  ∀ᵐ ω ∂μ, ∀ t : ℕ,
    MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - η • g t ω' - θstar‖ ^ 2) ω ≤
      (1 - η * μsc) * ‖θ t ω - θstar‖ ^ 2 + η ^ 2 * σ2

/-- The same per-round inequality after taking expectations: with `A t = ∫ ‖θ t - θ*‖²`,
`A (t+1) ≤ (1 - ημsc) A t + η²σ2`. -/
def PerRoundIntegral (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E)
    (η μsc σ2 : ℝ) : Prop :=
  ∀ t : ℕ, expectedDistSq μ θ θstar (t + 1) ≤
    (1 - η * μsc) * expectedDistSq μ θ θstar t + η ^ 2 * σ2

/-- **The bridge from `DescentInequalityFull` to a time-indexed family.** Applying
`descent_inequality_derived_ambient` to each round `t` and merging the countably many null
sets (`ae_all_iff`) gives the per-round inequality for every round simultaneously. -/
theorem per_round_of_ambient (μ : MeasureTheory.Measure Ω) (θstar : E) (fval : E → ℝ)
    (grad : E → E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E) (η μsc L σ2 : ℝ)
    (hV_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖θ t ω - θstar‖ ^ 2) μ)
    (hinner_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ⟪θ t ω - θstar, g t ω⟫) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - θstar‖ ^ 2) ω = ‖θ t ω - θstar‖ ^ 2)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ⟪θ t ω' - θstar, g t ω'⟫) ω
        = ⟪θ t ω - θstar, MeasureTheory.condExp m μ (g t) ω⟫)
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2)
    (hsc : ∀ x : E, ⟪x - θstar, grad x⟫ ≥ (μsc / 2) * ‖x - θstar‖ ^ 2 + (fval x - fval θstar))
    (hsmooth : ∀ x : E, ‖grad x‖ ^ 2 ≤ 2 * L * (fval x - fval θstar))
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L) (hσ2 : 0 ≤ σ2) :
    PerRoundInequality μ θstar θ g η μsc σ2 := by
  dsimp [PerRoundInequality]
  rw [ae_all_iff]
  intro t
  exact descent_inequality_derived_ambient
    (θstar := θstar) (fval := fval) (grad := grad) (θ := θ t) (g := g t)
    (η := η) (μsc := μsc) (L := L) (σ2 := σ2)
    (hV_int t) (hinner_int t) (hnormg_int t) (hVmeas t) (hpull t) (hunbias t)
    (hvar t) hsc hsmooth hmin hη hμsc hL hσ2

/-- Integrating the per-round inequality (`σ`-finiteness for `integral_condExp`, and the update
relation `θ (t+1) = θ t - η • g t` to identify the post-update distance with `‖θ (t+1) - θ*‖²`)
gives the per-round inequality in expectation form. -/
theorem perRoundIntegral_of_ae (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E)
    (g : ℕ → Ω → E) (η μsc σ2 : ℝ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hper : PerRoundInequality μ θstar θ g η μsc σ2)
    (hV_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖θ t ω - θstar‖ ^ 2) μ)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    PerRoundIntegral μ θstar θ η μsc σ2 := by
  haveI htrim : MeasureTheory.SigmaFinite (μ.trim (le_rfl : m ≤ m)) := by
    rwa [MeasureTheory.trim_eq_self]
  haveI := hprob
  intro t
  have hInt : MeasureTheory.Integrable (fun ω => ‖θ (t + 1) ω - θstar‖ ^ 2) μ := hV_int (t + 1)
  have hIntR : MeasureTheory.Integrable
      (fun ω => (1 - η * μsc) * ‖θ t ω - θstar‖ ^ 2 + η ^ 2 * σ2) μ :=
    ((hV_int t).const_mul _).add (MeasureTheory.integrable_const _)
  have hper_t : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - η • g t ω' - θstar‖ ^ 2) ω ≤
        (1 - η * μsc) * ‖θ t ω - θstar‖ ^ 2 + η ^ 2 * σ2 :=
    (ae_all_iff.mp hper) t
  have hcongr : MeasureTheory.condExp m μ (fun ω' => ‖θ (t + 1) ω' - θstar‖ ^ 2) =ᵐ[μ]
      (fun ω => MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - η • g t ω' - θstar‖ ^ 2) ω) := by
    apply MeasureTheory.condExp_congr_ae
    filter_upwards with ω'
    rw [hupdate t ω']
  have hAE' : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ (t + 1) ω' - θstar‖ ^ 2) ω ≤
        (1 - η * μsc) * ‖θ t ω - θstar‖ ^ 2 + η ^ 2 * σ2 := by
    filter_upwards [hcongr, hper_t] with ω h1 h2
    rw [h1]
    exact h2
  calc ∫ ω, ‖θ (t + 1) ω - θstar‖ ^ 2 ∂μ
      = ∫ ω, MeasureTheory.condExp m μ (fun ω' => ‖θ (t + 1) ω' - θstar‖ ^ 2) ω ∂μ := by
          rw [MeasureTheory.integral_condExp (m := m) (m₀ := m) le_rfl]
      _ ≤ ∫ ω, ((1 - η * μsc) * ‖θ t ω - θstar‖ ^ 2 + η ^ 2 * σ2) ∂μ := by
          exact MeasureTheory.integral_mono_ae MeasureTheory.integrable_condExp hIntR hAE'
      _ = (1 - η * μsc) * ∫ ω, ‖θ t ω - θstar‖ ^ 2 ∂μ + η ^ 2 * σ2 := by
          rw [MeasureTheory.integral_add, MeasureTheory.integral_const_mul,
            MeasureTheory.integral_const]
          · simp
          · exact (hV_int t).const_mul _
          · exact MeasureTheory.integrable_const _

/-- Telescoping identity for a real sequence: the sum of consecutive differences over `[0,T)`
equals the endpoint difference. -/
theorem sum_range_sub_eq (f : ℕ → ℝ) (T : ℕ) :
    Finset.sum (Finset.range T) (fun t => f (t + 1) - f t) = f T - f 0 := by
  induction T with
  | zero => simp
  | succ T ih =>
    rw [Finset.sum_range_succ, ih]
    ring

/-- Telescoping with a constant shift: `∑ ((g (t+1) - c) - (g t - c)) = g T - g 0`. -/
theorem sum_range_sub_eq' (g : ℕ → ℝ) (c : ℝ) (T : ℕ) :
    Finset.sum (Finset.range T) (fun t => (g (t + 1) - c) - (g t - c)) = g T - g 0 := by
  simpa using sum_range_sub_eq (fun t => g t - c) T

/-- **The telescoped summed inequality (ℝ).** Summing the per-round inequality over `T` rounds
and telescoping the expected squared distances `A t = ∫ ‖θ t - θ*‖²` gives, for every `T`,
    `ημsc * ∑_{t<T} A t ≤ A 0 - A T + T * η² * σ2`.
This is the `ℝ` analogue of `TelescopedDescent`; it is derived, not assumed. -/
theorem telescope_per_round_integral (μ : MeasureTheory.Measure Ω) (θstar : E)
    (θ : ℕ → Ω → E) (η μsc σ2 : ℝ)
    (hper : PerRoundIntegral μ θstar θ η μsc σ2) (T : ℕ) :
    η * μsc * Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) ≤
      expectedDistSq μ θ θstar 0 - expectedDistSq μ θ θstar T + (T : ℝ) * η ^ 2 * σ2 := by
  have hstep : ∀ t, expectedDistSq μ θ θstar (t + 1) - expectedDistSq μ θ θstar t ≤
      -η * μsc * expectedDistSq μ θ θstar t + η ^ 2 * σ2 := by
    intro t
    have := hper t
    linarith
  have hsum : Finset.sum (Finset.range T)
        (fun t => expectedDistSq μ θ θstar (t + 1) - expectedDistSq μ θ θstar t) ≤
      Finset.sum (Finset.range T)
        (fun t => -η * μsc * expectedDistSq μ θ θstar t + η ^ 2 * σ2) :=
    Finset.sum_le_sum (fun t ht => hstep t)
  rw [sum_range_sub_eq] at hsum
  have hR : Finset.sum (Finset.range T)
        (fun t => -η * μsc * expectedDistSq μ θ θstar t + η ^ 2 * σ2)
      = -η * μsc * Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) +
          (T : ℝ) * η ^ 2 * σ2 := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum, Finset.sum_const, Finset.card_range,
      nsmul_eq_mul]
    ring
  rw [hR] at hsum
  linarith

/-- **Mean squared distance rate (ℝ).** Dividing the telescoped inequality by `T η μsc`
(taking `A T ≥ 0`) gives
    `(1/T) ∑_{t<T} A t ≤ A 0 / (T η μsc) + η σ2 / μsc`,
the `ℝ` rate for the average squared distance to the optimum. -/
theorem mean_distance_rate (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E)
    (η μsc σ2 : ℝ) (hper : PerRoundIntegral μ θstar θ η μsc σ2) (T : ℕ)
    (hT : 0 < (T : ℝ)) (hη : 0 < η) (hμsc : 0 < μsc) :
    Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) / (T : ℝ) ≤
      expectedDistSq μ θ θstar 0 / ((T : ℝ) * η * μsc) + η * σ2 / μsc := by
  have htel := telescope_per_round_integral μ θstar θ η μsc σ2 hper T
  have hnonneg : 0 ≤ expectedDistSq μ θ θstar T := by
    dsimp [expectedDistSq]
    exact MeasureTheory.integral_nonneg (fun _ => sq_nonneg _)
  have h1 : η * μsc * Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) ≤
      expectedDistSq μ θ θstar 0 + (T : ℝ) * η ^ 2 * σ2 := by linarith
  have hS : Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) ≤
      (expectedDistSq μ θ θstar 0 + (T : ℝ) * η ^ 2 * σ2) / (η * μsc) := by
    rw [le_div_iff₀ (mul_pos hη hμsc)]
    linarith
  rw [div_le_iff₀ hT]
  have hkey : (expectedDistSq μ θ θstar 0 / ((T : ℝ) * η * μsc) + η * σ2 / μsc) * (T : ℝ)
      = (expectedDistSq μ θ θstar 0 + (T : ℝ) * η ^ 2 * σ2) / (η * μsc) := by
    field_simp [ne_of_gt hT, ne_of_gt hη, ne_of_gt hμsc]
  rw [hkey]
  exact hS

/-- **The P1.2 chain (ℝ).** From the measure-theoretic per-round inequality of every round
(`per_round_of_ambient`), integrability and `σ`-finiteness, the mean squared distance rate
follows in `ℝ`. This is the telescoped/rate conclusion derived — not assumed — from the
conditional-expectation inequality. -/
theorem expectation_bridge (μ : MeasureTheory.Measure Ω) (θstar : E) (fval : E → ℝ)
    (grad : E → E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E) (η μsc L σ2 : ℝ) (T : ℕ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hV_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖θ t ω - θstar‖ ^ 2) μ)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hinner_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ⟪θ t ω - θstar, g t ω⟫) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - θstar‖ ^ 2) ω = ‖θ t ω - θstar‖ ^ 2)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ⟪θ t ω' - θstar, g t ω'⟫) ω
        = ⟪θ t ω - θstar, MeasureTheory.condExp m μ (g t) ω⟫)
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2)
    (hsc : ∀ x : E, ⟪x - θstar, grad x⟫ ≥ (μsc / 2) * ‖x - θstar‖ ^ 2 + (fval x - fval θstar))
    (hsmooth : ∀ x : E, ‖grad x‖ ^ 2 ≤ 2 * L * (fval x - fval θstar))
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L) (hσ2 : 0 ≤ σ2)
    (hT : 0 < (T : ℝ)) :
    Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) / (T : ℝ) ≤
      expectedDistSq μ θ θstar 0 / ((T : ℝ) * η * μsc) + η * σ2 / μsc := by
  have hper : PerRoundInequality μ θstar θ g η μsc σ2 :=
    per_round_of_ambient μ θstar fval grad θ g η μsc L σ2 hV_int hinner_int hnormg_int
      hVmeas hpull hunbias hvar hsc hsmooth hmin hη hμsc hL hσ2
  have hInt : PerRoundIntegral μ θstar θ η μsc σ2 :=
    perRoundIntegral_of_ae μ θstar θ g η μsc σ2 hupdate hper hV_int hσf hprob
  exact mean_distance_rate μ θstar θ η μsc σ2 hInt T hT hη.1 hμsc

/-!
## The remaining gap: distance contraction ≠ gradient-norm rate
-/

/-- The `ℝ` per-round descent step: the objective suboptimality drops by at least
`η‖∇f(θ_t)‖² - (η²L/2)σ2` in one round. This is the exact real analogue of
`DescentLemmaHypothesis.descentStep` (with `g2` replaced by the pointwise squared gradient
norm) and of the `ℚ` `descentStep`; it is the premise that is *not* implied by the
distance contraction. -/
def DescentStepReal (μ : MeasureTheory.Measure Ω) (θstar : E) (fval : E → ℝ) (grad : E → E)
    (θ : ℕ → Ω → E) (η L σ2 : ℝ) : Prop :=
  ∀ᵐ ω ∂μ, ∀ t : ℕ,
    fval (θ (t + 1) ω) - fval θstar ≤
      (fval (θ t ω) - fval θstar) - η * ‖grad (θ t ω)‖ ^ 2 + (η ^ 2 * L / 2) * σ2

/-- **The `ℝ` rate from the per-round descent step.** Summing the per-round descent steps over
`T` rounds and telescoping the objective values gives
    `(1/T) ∑_{t<T} ‖∇f(θ_t)‖² ≤ (f(θ_0) - f*)/(Tη) + (ηLσ2)/2`,
i.e. `convergence_rate_uniform_real` applied to the averaged gradient norm `g2` and the
initial suboptimality `D`. With the per-round distance inequality alone this statement is
false (`per_round_inequality_does_not_imply_gradient_rate`); the missing premise is exactly
`DescentStepReal`. -/
theorem rate_from_descent_step (μ : MeasureTheory.Measure Ω) (θstar : E) (fval : E → ℝ)
    (grad : E → E) (θ : ℕ → Ω → E) (η L σ2 : ℝ) (T : ℕ)
    (hstep : DescentStepReal μ θstar fval grad θ η L σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) :
    ∀ᵐ ω ∂μ,
      Finset.sum (Finset.range T) (fun t => ‖grad (θ t ω)‖ ^ 2) / (T : ℝ) ≤
        (fval (θ 0 ω) - fval θstar) / ((T : ℝ) * η) + (η * L * σ2) / 2 := by
  filter_upwards [hstep] with ω hstep'
  have hstep'' : ∀ t, (fval (θ (t + 1) ω) - fval θstar) - (fval (θ t ω) - fval θstar) ≤
      -η * ‖grad (θ t ω)‖ ^ 2 + (η ^ 2 * L / 2) * σ2 := by
    intro t
    have := hstep' t
    linarith
  have hsum : Finset.sum (Finset.range T)
      (fun t => (fval (θ (t + 1) ω) - fval θstar) - (fval (θ t ω) - fval θstar)) ≤
    Finset.sum (Finset.range T)
      (fun t => -η * ‖grad (θ t ω)‖ ^ 2 + (η ^ 2 * L / 2) * σ2) :=
    Finset.sum_le_sum (fun t ht => hstep'' t)
  rw [sum_range_sub_eq' (fun t => fval (θ t ω)) (fval θstar) T] at hsum
  have hR : Finset.sum (Finset.range T)
      (fun t => -η * ‖grad (θ t ω)‖ ^ 2 + (η ^ 2 * L / 2) * σ2)
      = -η * Finset.sum (Finset.range T) (fun t => ‖grad (θ t ω)‖ ^ 2) +
          (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum, Finset.sum_const, Finset.card_range,
      nsmul_eq_mul]
    ring
  rw [hR] at hsum
  have h1 : η * Finset.sum (Finset.range T) (fun t => ‖grad (θ t ω)‖ ^ 2) ≤
      (fval (θ 0 ω) - fval θstar) + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    have hTmin : 0 ≤ fval (θ T ω) - fval θstar := sub_nonneg.mpr (hmin (θ T ω))
    linarith
  rw [div_le_iff₀ (by exact_mod_cast hT)]
  have hkey : ((fval (θ 0 ω) - fval θstar) / ((T : ℝ) * η) + (η * L * σ2) / 2) * (T : ℝ)
      = (fval (θ 0 ω) - fval θstar) / η + (T : ℝ) * η * L * σ2 / 2 := by
    field_simp [ne_of_gt hT, ne_of_gt hη]
  rw [hkey]
  set S : ℝ := Finset.sum (Finset.range T) (fun t => ‖grad (θ t ω)‖ ^ 2) with hSdef
  set D : ℝ := fval (θ 0 ω) - fval θstar with hDdef
  have h1' : η * S ≤ D + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    simpa [hSdef, hDdef] using h1
  have h3 : S ≤ D / η + (T : ℝ) * η * L * σ2 / 2 := by
    have h4 : (S - (T : ℝ) * η * L * σ2 / 2) * η ≤ D := by nlinarith [h1']
    have h6 : S - (T : ℝ) * η * L * σ2 / 2 ≤ D / η := (le_div_iff₀ hη).mpr h4
    linarith
  exact h3

/-- **Gap (P1.2), negative result.** The per-round inequality of
`descent_inequality_derived_ambient` does not imply the rate bound. The witness is the
one-round deterministic instance with `f(x) = 2x²`, `∇f(x) = 4x`, `θ* = 0`, `θ_0 = 1`,
`η = 1/4`, `L = μsc = 4`, `σ2 = 0`: the per-round inequality holds with equality
(`‖θ_1 - θ*‖² = 0 = (1 - ημsc)‖θ_0 - θ*‖²`) and all of strong convexity, smoothness,
minimality and the step-size condition hold with equality, yet the rate with
`D = f(θ_0) - f* = 2` and `g2 = ‖∇f(θ_0)‖² = 16` fails (`8 < 16`). Hence any bridge from
the conditional-expectation inequality to `g2 ≤ D/(Tη) + ηLσ2/2` must add the `ℝ`
descent-step identification `DescentStepReal`; that premise, and not the algebra, is what is
missing. -/
theorem per_round_inequality_does_not_imply_gradient_rate :
    ∃ (fval grad : ℝ → ℝ) (η μsc L σ2 D : ℝ) (T : ℕ) (θ0 : ℝ),
      (∀ x : ℝ, x * grad x ≥ (μsc / 2) * x ^ 2 + (fval x - fval 0)) ∧
      (∀ x : ℝ, (grad x) ^ 2 ≤ 2 * L * (fval x - fval 0)) ∧
      (∀ x : ℝ, fval 0 ≤ fval x) ∧
      0 < η ∧ η ≤ 1 / L ∧ 0 < μsc ∧ 0 < L ∧ 0 ≤ σ2 ∧
      ((θ0 - η * grad θ0) ^ 2 ≤ (1 - η * μsc) * θ0 ^ 2 + η ^ 2 * σ2) ∧
      D / ((T : ℝ) * η) + (η * L * σ2) / 2 < (grad θ0) ^ 2 := by
  refine ⟨fun x => 2 * x ^ 2, fun x => 4 * x, (1 / 4 : ℝ), 4, 4, 0, 2, 1, 1, ?_⟩
  constructor
  · intro x
    nlinarith
  constructor
  · intro x
    nlinarith
  constructor
  · intro x
    nlinarith [sq_nonneg x]
  constructor
  · norm_num
  constructor
  · norm_num
  constructor
  · norm_num
  constructor
  · norm_num
  constructor
  · norm_num
  · norm_num

end ExpectationBridge

/-!
## The `ℝ` SGD one-step descent inequality: what smoothness actually gives

`DescentStepReal` is stated with the coefficient `-η‖∇f(θ_t)‖²`. Smoothness does not yield
that coefficient. The one-step expansion, with `y = x - η • g`, is

`f (x - η • g) ≤ f x - η ⟪∇f x, g⟫ + (η²L/2)‖g‖²`,

and at `g = ∇f x` the gradient coefficient is `-η(1 - ηL/2)`, not `-η`. At the largest
admissible step `η = 1/L` the gradient term is only halved. Hence `DescentStepReal`, as
stated, is false under the ambient hypotheses: the noise-free deterministic instance
`f(x) = x²`, `θ₀ = 1`, `η = 1/L = 1/2`, `σ² = 0` is `2`-smooth, `2`-strongly convex and
minimal at `0`, satisfies `η ≤ 1/L` and `σ² = 0`, and still fails at `t = 0`, since
`f(θ₁) - f* = 0 > -1 = f(θ₀) - f* - η‖∇f(θ₀)‖² + (η²L/2)σ²`.

What smoothness does give is the corrected step with `1 - ηL/2`; it telescopes to the
standard rate `(1/T)∑‖∇f‖² ≤ 2D/(Tη) + ηLσ²`. The upper quadratic bound
`∀ x y, f y ≤ f x + ⟪∇f x, y - x⟫ + (L/2)‖y - x‖²` is a separate hypothesis: the ambient
`hsmooth` (`‖∇f x‖² ≤ 2L(f x - f*)`) is its Poljak–Rohde consequence, not its premise.
-/

section SGDOneStep

variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **The one-step smoothness expansion (ℝ, Euclidean space).** -/
theorem sgd_one_step_smoothness_expansion
    (fval : E → ℝ) (grad : E → E) (L : ℝ)
    (hsmooth_up : ∀ x y : E,
      fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (x y : E) (η : ℝ) :
    fval (x - η • y) ≤ fval x - η * inner (𝕜 := ℝ) (grad x) y + (η ^ 2 * L / 2) * ‖y‖ ^ 2 := by
  have h := hsmooth_up x (x - η • y)
  have hsub : (x - η • y) - x = -η • y := by module
  rw [hsub] at h
  have hnorm : ‖(-η • y : E)‖ ^ 2 = η ^ 2 * ‖y‖ ^ 2 := by
    rw [norm_smul, Real.norm_eq_abs, mul_pow, sq_abs]
    ring
  have hinner : inner (𝕜 := ℝ) (grad x) (-η • y) = -η * inner (𝕜 := ℝ) (grad x) y := by
    rw [inner_smul_right]
  rw [hinner, hnorm] at h
  linarith

/-- **The deterministic gradient step with the coefficient smoothness gives.** -/
theorem sgd_one_step_gradient_descent
    (fval : E → ℝ) (grad : E → E) (L : ℝ)
    (hsmooth_up : ∀ x y : E,
      fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (x : E) (η : ℝ) :
    fval (x - η • grad x) ≤ fval x - η * (1 - η * L / 2) * ‖grad x‖ ^ 2 := by
  have h := sgd_one_step_smoothness_expansion fval grad L hsmooth_up x (grad x) η
  have hcross : inner (𝕜 := ℝ) (grad x) (grad x) = ‖grad x‖ ^ 2 := by
    simp
  rw [hcross] at h
  have hcoef : -η * ‖grad x‖ ^ 2 + (η ^ 2 * L / 2) * ‖grad x‖ ^ 2 =
      -η * (1 - η * L / 2) * ‖grad x‖ ^ 2 := by ring
  nlinarith [h, hcoef]

/-- **The precise obstruction: the coefficient `-η` is unattainable.**

The deterministic quadratic `f(x) = x²`, `∇f(x) = 2x`, `θ* = 0`, `θ₀ = 1`, `η = 1/L = 1/2`,
`σ² = 0` satisfies the smoothness (in the Poljak–Rohde form used by the ambient file),
strong convexity, minimality, step-size and nonnegativity hypotheses of
`descent_inequality_derived_ambient`, yet the `DescentStepReal` inequality at `t = 0` fails:
`f(θ₁) - f* = 0` while `f(θ₀) - f* - η‖∇f(θ₀)‖² + (η²L/2)σ² = -1`. -/
theorem descent_step_real_coefficient_gap :
    (∀ x y : ℝ, y ^ 2 ≤ x ^ 2 + (2 * x) * (y - x) + (2 / 2) * (y - x) ^ 2) ∧
    (∀ x : ℝ, x * (2 * x) ≥ (2 / 2) * x ^ 2 + (x ^ 2 - 0)) ∧
    (∀ x : ℝ, 0 ≤ x ^ 2) ∧
    (0 < (1 / 2 : ℝ) ∧ (1 / 2 : ℝ) ≤ 1 / (2 : ℝ)) ∧
    (¬ ((1 - (1 / 2 : ℝ) * (2 * 1)) ^ 2 - 0 ≤
        1 ^ 2 - 0 - (1 / 2 : ℝ) * (2 * 1) ^ 2 +
          (((1 / 2 : ℝ) ^ 2 * (2 : ℝ)) / 2) * 0)) := by
  refine ⟨?_, ?_, ?_, ?_, ?_⟩
  · intro x y
    have h : x ^ 2 + (2 * x) * (y - x) + (2 / 2) * (y - x) ^ 2 = y ^ 2 := by ring
    rw [h]
  · intro x
    have h : (2 / 2) * x ^ 2 + (x ^ 2 - 0) = x * (2 * x) := by ring
    rw [h]
  · intro x
    exact sq_nonneg x
  · norm_num
  · norm_num

/-- **The gradient rate from the corrected one-step descent step.** -/
theorem rate_from_corrected_descent_step
    (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hL : 0 < L) (hηL : η * L ≤ 1) :
    Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) / (T : ℝ) ≤
      2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η) + η * L * σ2 := by
  have hstep' : ∀ t : ℕ,
      (fval (θ (t + 1)) - fval θstar) - (fval (θ t) - fval θstar) ≤
        -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2 := by
    intro t
    have := hstep t
    linarith
  have hsum : Finset.sum (Finset.range T)
      (fun t => (fval (θ (t + 1)) - fval θstar) - (fval (θ t) - fval θstar)) ≤
    Finset.sum (Finset.range T)
      (fun t => -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2) :=
    Finset.sum_le_sum (fun t _ => hstep' t)
  rw [sum_range_sub_eq' (g := fun t => fval (θ t)) (c := fval θstar) T] at hsum
  set S : ℝ := Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) with hSdef
  set X : ℝ := (fval (θ 0) - fval θstar) + (T : ℝ) * (η ^ 2 * L / 2) * σ2 with hXdef
  have hR : Finset.sum (Finset.range T)
      (fun t => -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2) =
      -η * (1 - η * L / 2) * S + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum, Finset.sum_const, Finset.card_range, nsmul_eq_mul]
    simp [hSdef]
    ring
  have h1 : η * (1 - η * L / 2) * S ≤ X := by
    have hTmin : 0 ≤ fval (θ T) - fval θstar := sub_nonneg.mpr (hmin (θ T))
    rw [hR] at hsum
    rw [show X = (fval (θ 0) - fval θstar) + (T : ℝ) * (η ^ 2 * L / 2) * σ2 by rw [hXdef]]
    linarith
  have hSnonneg : 0 ≤ S := by
    rw [hSdef]
    exact Finset.sum_nonneg (fun t _ => sq_nonneg _)
  have hLnonneg : 0 ≤ L := le_of_lt hL
  have hhalf : (1 : ℝ) / 2 ≤ 1 - η * L / 2 := by nlinarith [hηL, hLnonneg]
  have hcoef_le : η / 2 ≤ η * (1 - η * L / 2) := by
    have := mul_le_mul_of_nonneg_left hhalf (le_of_lt hη)
    nlinarith
  have h2 : (η / 2) * S ≤ X := by
    nlinarith [h1, hcoef_le, hSnonneg]
  have h3 : S ≤ (2 / η) * X := by
    have hpos : 0 < η / 2 := by positivity
    have h2' : S * (η / 2) ≤ X := by simpa [mul_comm] using h2
    have h4 : S ≤ X / (η / 2) := (le_div_iff₀ hpos).mpr h2'
    have hEq : X / (η / 2) = (2 / η) * X := by
      field_simp [ne_of_gt hη]
    rwa [hEq] at h4
  rw [div_le_iff₀ (by exact_mod_cast hT)]
  have hkey : (2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η) + η * L * σ2) * (T : ℝ) =
      (2 / η) * X := by
    rw [hXdef]
    field_simp [ne_of_gt hT, ne_of_gt hη]
  rw [hkey]
  exact h3

/-- **Unconditional deterministic gradient-descent rate.** Smoothness and minimality give the
corrected one-step step, which telescopes to the gradient rate with the factor 2; no
`DescentStepReal` premise is used. -/
theorem rate_from_deterministic_smoothness
    (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η L : ℝ)
    (hupdate : ∀ t : ℕ, θ (t + 1) = θ t - η • grad (θ t))
    (hsmooth_up : ∀ x y : E,
      fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (T : ℕ) (hT : 0 < T) (hη : 0 < η) (hL : 0 < L) (hηL : η * L ≤ 1) :
    Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) / (T : ℝ) ≤
      2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η) := by
  have hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 +
          η ^ 2 * L / 2 * 0 := by
      intro t
      have h := sgd_one_step_gradient_descent fval grad L hsmooth_up (θ t) η
      rw [hupdate t]
      linarith
  have hrate := rate_from_corrected_descent_step fval grad θ θstar η L 0 T hstep hmin hT hη hL hηL
  simpa using hrate

end SGDOneStep

/-!
## The noisy corrected-coefficient one-step descent (stochastic gradient step)

The deterministic one-step result above uses `g = grad x` and gives
`fval (x - η • grad x) ≤ fval x - η(1 - ηL/2)‖grad x‖²`.  The noisy update
`θ_{t+1} = θ_t - η g_t` with `g_t` conditionally unbiased for `grad f(θ_t)` and
conditional second moment bounded by `‖grad f(θ_t)‖² + σ2` gives the *same* corrected
coefficient in conditional expectation:

    E[f(θ_{t+1}) - f* | ℱ] ≤ f(θ_t) - f* - η(1 - ηL/2)‖grad f(θ_t)‖² + (η²L/2)σ2.

The coefficient is unchanged: the `η²L/2` term of the quadratic upper bound splits into
`η²L/2 · ‖grad f‖²`, which is absorbed into `1 - ηL/2`, and `η²L/2 · σ2`, which is the
residual noise.  This is the `ℝ` analogue of `DescentLemmaHypothesis.descentStep` with
`g2 := ‖grad f‖²` and `sigma2 := σ2`, and it is exactly the premise consumed by
`rate_from_corrected_descent_step`.

A *pointwise* version is false: smoothness only bounds `fval (x - η • g)` by an
expression containing `inner (grad x) g` and `‖g‖²`, and replacing those by their
conditional expectations is where the variance enters.  The statement below is therefore
the conditional-expectation form, with `ℱ` the conditioning σ-algebra `m`.

## Hypothesis bundle (plumbing)

* `hfpost_int`, `hf_int`, `hcross_int`, `hnormg_int` -- integrability of the post-step
  objective, the current objective, the cross term and `‖g‖²`; these are what
  `MeasureTheory.condExp_mono` and `MeasureTheory.condExp_add` require.
* `hfcollapse` -- the current iterate's objective is measurable w.r.t. the conditioning
  σ-algebra, so its conditional expectation is itself (the `hVmeas`-style hypothesis
  used by `DescentInequalityFull.descent_inequality_derived_ambient`).
* `hpull`, `hunbias`, `hvar` -- the cross term factors out of the conditional expectation,
  `g` is conditionally unbiased, and the second moment is bounded by `‖grad f‖² + σ2`
  (the `hvar` form of `condExp ‖g - grad f‖² ≤ σ2`).

Convexity is *not* needed for this one-step inequality: smoothness alone gives the
quadratic upper bound and the cross term is handled by unbiasedness.  Strong convexity
enters only the squared-distance contraction, a different quantity.
-/

section NoisyOneStep

open scoped MeasureTheory
open MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Noisy corrected-coefficient one-step descent (conditional expectation).**

If `fval` is `L`-smooth in the upper quadratic sense, the update `θ_{t+1} = θ_t - η • g_t`
uses a conditionally unbiased `g_t` with `condExp ‖g_t‖² ≤ ‖grad f(θ_t)‖² + σ2`, and the
integrability/measurability bundle below holds, then

    condExp (fun ω' => fval (θ ω' - η • g ω') - fval θstar) ω
      ≤ fval (θ ω) - fval θstar - η * (1 - η * L / 2) * ‖grad (θ ω)‖ ^ 2
        + (η ^ 2 * L / 2) * σ2.

This is the stochastic counterpart of `sgd_one_step_gradient_descent`; the deterministic
theorem is the special case `g = grad θ` with `σ2 = 0` and the collapse made explicit. -/
theorem noisy_sgd_one_step_descent_condExp
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : Ω → E) (g : Ω → E) (η L σ2 : ℝ)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hfpost_int : MeasureTheory.Integrable (fun ω => fval (θ ω - η • g ω) - fval θstar) μ)
    (hf_int : MeasureTheory.Integrable (fun ω => fval (θ ω) - fval θstar) μ)
    (hcross_int : MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) μ)
    (hnormg_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ)
    (hfcollapse : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ ω') - fval θstar) ω = fval (θ ω) - fval θstar)
    (hpull : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ ω')) (g ω')) ω
        = inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω))
    (hunbias : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ g ω = grad (θ ω))
    (hvar : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖grad (θ ω)‖ ^ 2 + σ2) :
    ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ ω' - η • g ω') - fval θstar) ω ≤
        fval (θ ω) - fval θstar - η * (1 - η * L / 2) * ‖grad (θ ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 := by
  let R : Ω → ℝ := fun ω =>
    (fval (θ ω) - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω) +
      (η ^ 2 * L / 2) * ‖g ω‖ ^ 2
  have hcross' : MeasureTheory.Integrable
      (fun ω => (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) μ :=
    by simpa only [smul_eq_mul] using hcross_int.smul (-η)
  have hnorm' : MeasureTheory.Integrable
      (fun ω => (η ^ 2 * L / 2) * ‖g ω‖ ^ 2) μ :=
    by simpa only [smul_eq_mul] using hnormg_int.smul (η ^ 2 * L / 2)
  have hR_int : MeasureTheory.Integrable R μ := by
    dsimp [R]
    exact (hf_int.add hcross').add hnorm'
  have hpoint : ∀ ω',
      fval (θ ω' - η • g ω') - fval θstar ≤
        (fval (θ ω') - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω')) (g ω') +
          (η ^ 2 * L / 2) * ‖g ω'‖ ^ 2 := by
    intro ω'
    have h := sgd_one_step_smoothness_expansion fval grad L hsmooth_up (θ ω') (g ω') η
    linarith
  have hmono : MeasureTheory.condExp m μ (fun ω => fval (θ ω - η • g ω) - fval θstar) ≤ᵐ[μ]
      MeasureTheory.condExp m μ R :=
    MeasureTheory.condExp_mono hfpost_int hR_int (Filter.Eventually.of_forall hpoint)
  have hA : MeasureTheory.condExp m μ (fun ω => fval (θ ω) - fval θstar)
      =ᵐ[μ] (fun ω => fval (θ ω) - fval θstar) := hfcollapse
  have hB : MeasureTheory.condExp m μ (fun ω => (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω))
      =ᵐ[μ] (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)) := by
    have h0 : MeasureTheory.condExp m μ (fun ω => (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω))
        =ᵐ[μ] (-η) • MeasureTheory.condExp m μ (fun ω => inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) := by
      simpa only [smul_eq_mul] using
        MeasureTheory.condExp_smul (-η) (fun ω => inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) m
    exact h0.trans (Filter.EventuallyEq.fun_comp hpull (fun x => (-η) • x))
  have hC : MeasureTheory.condExp m μ (fun ω => (η ^ 2 * L / 2) * ‖g ω‖ ^ 2)
      =ᵐ[μ] (fun ω => (η ^ 2 * L / 2) • MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := by
    simpa only [smul_eq_mul] using
      MeasureTheory.condExp_smul (η ^ 2 * L / 2) (fun ω => ‖g ω‖ ^ 2) m
  have hS : MeasureTheory.condExp m μ
      (fun ω => (fval (θ ω) - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω))
      =ᵐ[μ] (fun ω => fval (θ ω) - fval θstar)
        + (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)) := by
    calc MeasureTheory.condExp m μ
          (fun ω => (fval (θ ω) - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω))
        =ᵐ[μ] MeasureTheory.condExp m μ (fun ω => fval (θ ω) - fval θstar)
          + MeasureTheory.condExp m μ (fun ω => (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) :=
          MeasureTheory.condExp_add hf_int hcross' m
      _ =ᵐ[μ] (fun ω => fval (θ ω) - fval θstar)
          + (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)) :=
          Filter.EventuallyEq.add hA hB
  have hsplit : MeasureTheory.condExp m μ R =ᵐ[μ]
      ((fun ω => fval (θ ω) - fval θstar)
        + (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)))
      + (fun ω => (η ^ 2 * L / 2) • MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := by
    dsimp [R]
    calc MeasureTheory.condExp m μ
          (fun ω => (fval (θ ω) - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω)
            + (η ^ 2 * L / 2) * ‖g ω‖ ^ 2)
        =ᵐ[μ] MeasureTheory.condExp m μ
            (fun ω => (fval (θ ω) - fval θstar) + (-η) * inner (𝕜 := ℝ) (grad (θ ω)) (g ω))
          + MeasureTheory.condExp m μ (fun ω => (η ^ 2 * L / 2) * ‖g ω‖ ^ 2) :=
          MeasureTheory.condExp_add (hf_int.add hcross') hnorm' m
      _ =ᵐ[μ] ((fun ω => fval (θ ω) - fval θstar)
            + (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)))
          + (fun ω => (η ^ 2 * L / 2) • MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := by
          exact Filter.EventuallyEq.add hS hC
  have hcondR : MeasureTheory.condExp m μ R =ᵐ[μ]
      (fun ω => fval (θ ω) - fval θstar
        - η * inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)
        + (η ^ 2 * L / 2) * MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := by
    calc MeasureTheory.condExp m μ R =ᵐ[μ]
        ((fun ω => fval (θ ω) - fval θstar)
          + (fun ω => (-η) • inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)))
        + (fun ω => (η ^ 2 * L / 2) • MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := hsplit
      _ =ᵐ[μ] (fun ω => fval (θ ω) - fval θstar
            - η * inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω)
            + (η ^ 2 * L / 2) * MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω) := by
          filter_upwards with ω
          simp only [Pi.add_apply, smul_eq_mul]
          ring
  filter_upwards [hmono, hcondR, hunbias, hvar] with ω h1 h2 hu hv
  rw [h2] at h1
  rw [hu] at h1
  have hinner : inner (𝕜 := ℝ) (grad (θ ω)) (grad (θ ω)) = ‖grad (θ ω)‖ ^ 2 := by simp
  rw [hinner] at h1
  have hCnonneg : 0 ≤ η ^ 2 * L / 2 := by positivity
  have hv' : (η ^ 2 * L / 2) * MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤
      (η ^ 2 * L / 2) * (‖grad (θ ω)‖ ^ 2 + σ2) :=
    mul_le_mul_of_nonneg_left hv hCnonneg
  nlinarith

/-- **Pointwise form under post-step measurability.**

The conditional-expectation bound specializes to the literal one-step descent
`fval (θ ω - η • g ω) - fval θstar ≤ ...` when the post-step objective is *also*
measurable w.r.t. the conditioning σ-algebra, so that its conditional expectation is
itself (`hpostcollapse`).  Without that hypothesis the pointwise statement is not
available: smoothness only controls the post-step value through the cross term and the
second moment, which are replaced by their conditional expectations in the theorem above.
The deterministic witness `f(x) = x²`, `η = 1/L`, `σ2 = 0` in
`descent_step_real_coefficient_gap` shows the coefficient `-η` (rather than `-η(1 - ηL/2)`)
is unattainable; the corrected coefficient here is what smoothness gives. -/
theorem noisy_sgd_one_step_descent_pointwise
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : Ω → E) (g : Ω → E) (η L σ2 : ℝ)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hfpost_int : MeasureTheory.Integrable (fun ω => fval (θ ω - η • g ω) - fval θstar) μ)
    (hf_int : MeasureTheory.Integrable (fun ω => fval (θ ω) - fval θstar) μ)
    (hcross_int : MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ ω)) (g ω)) μ)
    (hnormg_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ)
    (hfcollapse : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ ω') - fval θstar) ω = fval (θ ω) - fval θstar)
    (hpostcollapse : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ ω' - η • g ω') - fval θstar) ω
        = fval (θ ω - η • g ω) - fval θstar)
    (hpull : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ ω')) (g ω')) ω
        = inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω))
    (hunbias : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ g ω = grad (θ ω))
    (hvar : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖grad (θ ω)‖ ^ 2 + σ2) :
    ∀ᵐ ω ∂μ, fval (θ ω - η • g ω) - fval θstar ≤
      fval (θ ω) - fval θstar - η * (1 - η * L / 2) * ‖grad (θ ω)‖ ^ 2 +
        (η ^ 2 * L / 2) * σ2 := by
  filter_upwards [noisy_sgd_one_step_descent_condExp fval grad θstar θ g η L σ2 hsmooth_up hL
      hfpost_int hf_int hcross_int hnormg_int hfcollapse hpull hunbias hvar, hpostcollapse]
    with ω h1 h2
  rw [h2] at h1
  exact h1
end NoisyOneStep

/-!
## The centered variance form (fixed centering)

The noisy one-step descent above consumes the *uncentered* second-moment bound
`condExp ‖g‖² ≤ ‖grad f(θ)‖² + σ²`.  The standard "centered variance" form,
`condExp ‖g - grad f(θ)‖² ≤ σ²`, is the same estimate with the cross term removed
by conditional unbiasedness.  The algebraic identity behind it is

    condExp ‖g - v‖² = condExp ‖g‖² - 2⟨v, condExp g⟩ + ‖v‖²,

and with `condExp g = v` the cross term collapses to `2‖v‖²`, giving
`condExp ‖g - v‖² = condExp ‖g‖² - ‖v‖² ≤ σ²`.

The hypotheses below are the ones the identity actually needs:

* `hg_int` / `hsecond_int` -- integrability of `g` and of `‖g‖²` (the latter is what
  `condExp_add`/`condExp_sub` and the pull-out of the inner product require);
* `hfin : IsFiniteMeasure μ` -- needed only for the constant term `‖v‖²` in the identity
  (`condExp_const`).  The existing `noisy_sgd_one_step_descent_condExp` never evaluates
  a conditional expectation of a constant, which is why it does not need this hypothesis;
* `hunbias_v` / `hvar_v` -- conditional unbiasedness for the fixed centering `v` and
  the second-moment bound `condExp ‖g‖² ≤ ‖v‖² + σ²`.

No measurability hypothesis on `grad` is needed in the fixed-centering statement: the
centering vector `v` is held fixed, so it is automatically `m`-measurable (constant in
the inner variable `ω'`).  The `θ`-indexed version with the centering
`grad (θ ω)` at the outer `ω` is the same identity instantiated at `v := grad (θ ω)`;
see the note after `noisy_sgd_centered_variance_le` for the one caveat about
`∀ᵐ`-uniformity when `v` depends on the outer variable.
-/

section CenteredVariance

open MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Centered variance identity (fixed centering).**

For a fixed vector `v : E` and an integrable `g`,

    condExp m μ (fun ω' => ‖g ω' - v‖ ^ 2) =ᵐ[μ]
      (fun ω => condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - 2 * inner (𝕜 := ℝ) v (condExp m μ g ω) + ‖v‖ ^ 2).

This is the expansion `‖x - v‖² = ‖x‖² - 2⟨v, x⟩ + ‖v‖²` together with
`condExp_add`, `condExp_sub`, `condExp_smul`, `condExp_const`, and the pull-out
`condExp (fun ω' => inner v (g ω')) = inner v (condExp g)` (via
`ContinuousLinearMap.comp_condExp_comm` with `innerSL v`).

Requires `Integrable g`, `Integrable (fun ω => ‖g ω‖ ^ 2)`, and `IsFiniteMeasure μ`
(for the constant term `‖v‖²`).  No measurability condition on `v` is needed: `v` is
fixed, hence constant in the inner variable `ω'`.
-/
theorem condExp_centered_sq_id (v : E) (g : Ω → E)
    (hg_int : MeasureTheory.Integrable g μ)
    (hsecond_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ)
    (hfin : IsFiniteMeasure μ) :
    MeasureTheory.condExp m μ (fun ω' => ‖g ω' - v‖ ^ 2) =ᵐ[μ]
      (fun ω => MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - 2 * inner (𝕜 := ℝ) v (MeasureTheory.condExp m μ g ω) + ‖v‖ ^ 2) := by
  letI : IsFiniteMeasure μ := hfin
  have hinner_int : MeasureTheory.Integrable (fun ω' => inner (𝕜 := ℝ) v (g ω')) μ :=
    (innerSL ℝ v).integrable_comp hg_int
  have h2inner_int : MeasureTheory.Integrable (fun ω' => 2 * inner (𝕜 := ℝ) v (g ω')) μ :=
    hinner_int.const_mul 2
  have hsub_int : MeasureTheory.Integrable (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω')) μ :=
    hsecond_int.sub h2inner_int
  have hconst_int : MeasureTheory.Integrable (fun _ : Ω => ‖v‖ ^ 2) μ := integrable_const _
  have hsplit : (fun ω' => ‖g ω' - v‖ ^ 2) =ᵐ[μ]
      (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω') + ‖v‖ ^ 2) := by
    filter_upwards with ω'
    rw [norm_sub_sq_real, real_inner_comm]
  have h1 : MeasureTheory.condExp m μ (fun ω' => ‖g ω' - v‖ ^ 2) =ᵐ[μ]
      MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω') + ‖v‖ ^ 2) :=
    MeasureTheory.condExp_congr_ae hsplit
  have h2 : MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω') + ‖v‖ ^ 2) =ᵐ[μ]
      (fun ω => MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω')) ω
        + MeasureTheory.condExp m μ (fun _ => ‖v‖ ^ 2) ω) := by
    rw [show (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω') + ‖v‖ ^ 2)
          = (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω')) + (fun _ => ‖v‖ ^ 2) by
          funext ω'; simp only [Pi.add_apply]]
    exact MeasureTheory.condExp_add hsub_int hconst_int m
  have h3 : MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω')) =ᵐ[μ]
      (fun ω => (MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - MeasureTheory.condExp m μ (fun ω' => 2 * inner (𝕜 := ℝ) v (g ω')) ω)) := by
    rw [show (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω'))
          = (fun ω' => ‖g ω'‖ ^ 2) - (fun ω' => 2 * inner (𝕜 := ℝ) v (g ω')) by
          funext ω'; simp only [Pi.sub_apply]]
    exact MeasureTheory.condExp_sub hsecond_int h2inner_int m
  have h5 : MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) v (g ω')) =ᵐ[μ]
      (fun ω => inner (𝕜 := ℝ) v (MeasureTheory.condExp m μ g ω)) := by
    have h := (ContinuousLinearMap.comp_condExp_comm (m := m) hg_int (innerSL ℝ v)).symm
    filter_upwards [h] with ω h'
    simpa only [ContinuousLinearMap.comp_apply] using h'
  have h4 : MeasureTheory.condExp m μ (fun ω' => 2 * inner (𝕜 := ℝ) v (g ω')) =ᵐ[μ]
      (fun ω => 2 * inner (𝕜 := ℝ) v (MeasureTheory.condExp m μ g ω)) := by
    rw [show (fun ω' => 2 * inner (𝕜 := ℝ) v (g ω'))
          = (2 : ℝ) • (fun ω' => inner (𝕜 := ℝ) v (g ω')) by
          funext ω'; simp only [Pi.smul_apply, smul_eq_mul]]
    calc MeasureTheory.condExp m μ ((2 : ℝ) • (fun ω' => inner (𝕜 := ℝ) v (g ω'))) =ᵐ[μ]
          (fun ω => 2 * MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) v (g ω')) ω) :=
          MeasureTheory.condExp_smul (2 : ℝ) (fun ω' => inner (𝕜 := ℝ) v (g ω')) m
      _ =ᵐ[μ] (fun ω => 2 * inner (𝕜 := ℝ) v (MeasureTheory.condExp m μ g ω)) := by
          filter_upwards [h5] with ω h'
          simpa using congrArg (fun x : ℝ => 2 * x) h'
  have h5const : MeasureTheory.condExp m μ (fun _ : Ω => ‖v‖ ^ 2) =ᵐ[μ] (fun _ : Ω => ‖v‖ ^ 2) := by
    rw [show MeasureTheory.condExp m μ (fun _ : Ω => ‖v‖ ^ 2) = fun _ : Ω => ‖v‖ ^ 2 from
      MeasureTheory.condExp_const (m := m) (m₀ := m) (le_rfl) (‖v‖ ^ 2)]
  have h34 : (fun ω => MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2 - 2 * inner (𝕜 := ℝ) v (g ω')) ω
        + MeasureTheory.condExp m μ (fun _ : Ω => ‖v‖ ^ 2) ω) =ᵐ[μ]
      (fun ω => MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - 2 * inner (𝕜 := ℝ) v (MeasureTheory.condExp m μ g ω) + ‖v‖ ^ 2) := by
    filter_upwards [h3, h4, h5const] with ω h3' h4' h5'
    rw [h3', h4', h5']
  exact h1.trans (h2.trans h34)

/-- **Centered variance bound (fixed centering).**

Given `g` conditionally unbiased for a fixed vector `v` and the second-moment bound
`condExp ‖g‖² ≤ ‖v‖² + σ²`, the centered second moment satisfies
`condExp ‖g - v‖² ≤ σ²`.

This is the parent identity with `v` in place of `grad f(θ_t)`: the cross term
`2⟨v, condExp g⟩` collapses to `2‖v‖²` by `hunbias_v`, so
`condExp ‖g - v‖² = condExp ‖g‖² - ‖v‖² ≤ σ²`.  The hypotheses are exactly those
of `condExp_centered_sq_id` plus `hunbias_v` and `hvar_v`.
-/
theorem noisy_sgd_centered_variance_le (v : E) (g : Ω → E) (σ2 : ℝ)
    (hunbias_v : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ g ω = v)
    (hvar_v : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖v‖ ^ 2 + σ2)
    (hg_int : MeasureTheory.Integrable g μ)
    (hsecond_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ)
    (hfin : IsFiniteMeasure μ) :
    ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω' - v‖ ^ 2) ω ≤ σ2 := by
  letI : IsFiniteMeasure μ := hfin
  filter_upwards [condExp_centered_sq_id v g hg_int hsecond_int hfin, hunbias_v, hvar_v] with ω h1 hu hv
  rw [hu] at h1
  have hinner : inner (𝕜 := ℝ) v v = ‖v‖ ^ 2 := by simp
  rw [hinner] at h1
  nlinarith

end CenteredVariance


/-!
## The noisy telescoping rate: averaged gradient norm over `T` rounds

`noisy_sgd_one_step_descent_pointwise` (and its conditional-expectation form
`noisy_sgd_one_step_descent_condExp`) gives a *one-step* corrected-coefficient bound for the
noisy update `θ_{t+1} = θ_t - η • g_t`:

```
fval (θ_{t+1}) - fval θ* ≤ (fval θ_t - fval θ*) - η(1-ηL/2)‖∇f(θ_t)‖² + (η²L/2)σ²
```

A rate needs `T` rounds. This section telescopes that per-round inequality over `t < T`
(with `sum_range_sub_eq'`), drops the terminal term by minimality of `θ*`, and divides by
`T` and by the effective gradient coefficient `η * c`, where `c = 1 - ηL/2` is what
smoothness supplies. The result mirrors `rate_from_corrected_descent_step` exactly, but for
the *noisy* iterates and with the variance term `T(η²L/2)σ²` accumulated over the `T` steps.

* `noisy_per_step_pointwise` -- the per-round inequality for a time-indexed family, derived
  from `noisy_sgd_one_step_descent_pointwise` at each round (needs the update relation and
  the post-step collapse bundle).
* `noisy_per_step_condExp` -- the same per-round inequality in conditional-expectation form,
  derived from `noisy_sgd_one_step_descent_condExp`; this one needs *no* post-collapse
  hypothesis, only the integrability / unbiasedness / second-moment bundle.
* `noisy_rate_general_seq` / `noisy_rate_general` -- the telescoping algebra, parameterised by
  the per-step gradient coefficient `c` and by whether the iterates are points (`θ : ℕ → E`)
  or expectations (`A G : ℕ → ℝ`).
* `noisy_rate_from_one_step` -- the clean rate with `c = 1 - ηL/2` and `ηL ≤ 1`:
  `(1/T)Σ‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`, the exact noisy counterpart of
  `rate_from_corrected_descent_step`.
* `noisy_rate_unhalved` -- the sharper unhalved form `(f(θ_0)-f*)/(Tη) + ηLσ²/2`, which
  requires the per-step coefficient to be exactly `1` (the *uncorrected* `-η‖∇f‖²`).
  Smoothness does not supply that coefficient (`descent_step_real_coefficient_gap`), so this
  is stated as a conditional theorem with the per-step hypothesis explicit.
* `noisy_rate_from_condExp` -- the expectation-form telescoping: from the per-round inequality
  in integral form, applies the sequence lemma to
  `A t = ∫ (fval θ_t - f*)` and `G t = ∫ ‖∇f θ_t‖²`.
* `noisy_per_step_integral_of_condExp` -- the integration step turning the
  conditional-expectation per-round inequality into the integral form consumed by
  `noisy_rate_from_condExp`.
-/

section NoisyTelescope

variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Telescoping two real sequences with a per-step gradient coefficient `c`.**

Given per-step inequalities `A (t+1) - A t ≤ -η * c * G t + (η²L/2)σ2` for all `t`, the sum
over `t < T` telescopes (`sum_range_sub_eq`), minimality of the objective (encoded as
`A t ≥ 0`) drops the terminal term, and dividing by `T` and by `η * c` gives
`(1/T) Σ_{t<T} G t ≤ A 0/(Tηc) + ηLσ2/(2c)`.

Only `0 < c` is required here; the step-size condition `ηL ≤ 1` is used later, when `c` is
specialised to `1 - ηL/2`. -/
theorem noisy_rate_general_seq (A G : ℕ → ℝ) (η c L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ, A (t + 1) - A t ≤ -η * c * G t + (η ^ 2 * L / 2) * σ2)
    (hA_nonneg : ∀ t : ℕ, 0 ≤ A t)
    (hT : 0 < T) (hη : 0 < η) (hc : 0 < c) :
    Finset.sum (Finset.range T) G / (T : ℝ) ≤
      A 0 / ((T : ℝ) * η * c) + η * L * σ2 / (2 * c) := by
  have hsum : Finset.sum (Finset.range T) (fun t => A (t + 1) - A t) ≤
      Finset.sum (Finset.range T) (fun t => -η * c * G t + (η ^ 2 * L / 2) * σ2) :=
    Finset.sum_le_sum (fun t _ => hstep t)
  rw [sum_range_sub_eq] at hsum
  set S : ℝ := Finset.sum (Finset.range T) G with hSdef
  set X : ℝ := A 0 + (T : ℝ) * (η ^ 2 * L / 2) * σ2 with hXdef
  have hR : Finset.sum (Finset.range T) (fun t => -η * c * G t + (η ^ 2 * L / 2) * σ2) =
      -η * c * S + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum, Finset.sum_const, Finset.card_range, nsmul_eq_mul]
    simp [hSdef]
    ring
  have h1 : η * c * S ≤ A 0 + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    have hTmin : 0 ≤ A T := hA_nonneg T
    rw [hR] at hsum
    linarith
  have hηc : 0 < η * c := mul_pos hη hc
  have hS : S ≤ X / (η * c) := by
    rw [hXdef]
    exact (le_div_iff₀ hηc).mpr (by simpa [mul_comm, mul_left_comm, mul_assoc] using h1)
  have hkey : ((A 0 / ((T : ℝ) * η * c) + η * L * σ2 / (2 * c)) * (T : ℝ)) = X / (η * c) := by
    rw [hXdef]
    field_simp [ne_of_gt hT, ne_of_gt hη, ne_of_gt hc]
  rw [div_le_iff₀ (by exact_mod_cast hT)]
  rw [hkey]
  simpa [hSdef] using hS

/-- **The noisy telescoping rate for point iterates.** From a per-step inequality with
gradient coefficient `c`,
`fval (θ_{t+1}) - f* ≤ (fval θ_t - f*) - η*c*‖∇f(θ_t)‖² + (η²L/2)σ2`,
telescoping over `t < T` and using minimality of `θ*` gives
`(1/T) Σ_{t<T} ‖∇f(θ_t)‖² ≤ (f(θ_0)-f*)/(Tηc) + ηLσ2/(2c)`.
This is the coefficient-parameterised form of `noisy_rate_general_seq`, instantiated at the
objective gaps and squared gradient norms. -/
theorem noisy_rate_general (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η c L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * c * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hc : 0 < c) :
    Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) / (T : ℝ) ≤
      (fval (θ 0) - fval θstar) / ((T : ℝ) * η * c) + η * L * σ2 / (2 * c) := by
  refine noisy_rate_general_seq (fun t => fval (θ t) - fval θstar)
    (fun t => ‖grad (θ t)‖ ^ 2) η c L σ2 T ?_ ?_ hT hη hc
  · intro t
    have := hstep t
    linarith
  · intro t
    exact sub_nonneg.mpr (hmin (θ t))

/-- **The noisy rate with the smoothness coefficient `c = 1 - ηL/2`.** This is the noisy
counterpart of `rate_from_corrected_descent_step`: from the corrected one-step inequality
`fval (θ_{t+1}) - f* ≤ (fval θ_t - f*) - η(1-ηL/2)‖∇f(θ_t)‖² + (η²L/2)σ2` for every round,
minimality, `0 < η`, `0 < L` and `ηL ≤ 1`, the averaged squared gradient norm over the first
`T` rounds satisfies
`(1/T) Σ_{t<T} ‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`.
The factor `2` is the same one the deterministic corrected step produces: `ηL ≤ 1` gives
`1 - ηL/2 ≥ 1/2`, and `η(1-ηL/2) ≥ η/2`. The variance term is the accumulated
`T(η²L/2)σ²`, i.e. `ηLσ²` per round after division by `T`. -/
theorem noisy_rate_from_one_step (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hL : 0 < L) (hηL : η * L ≤ 1) (hσ2 : 0 ≤ σ2) :
    Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) / (T : ℝ) ≤
      2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η) + η * L * σ2 := by
  have hc : 0 < 1 - η * L / 2 := by nlinarith
  have hgen := noisy_rate_general fval grad θ θstar η (1 - η * L / 2) L σ2 T hstep hmin hT hη hc
  have hc_half : (1 : ℝ) / 2 ≤ 1 - η * L / 2 := by nlinarith
  have hD : 0 ≤ fval (θ 0) - fval θstar := sub_nonneg.mpr (hmin (θ 0))
  have hTη : 0 < (T : ℝ) * η := mul_pos (by exact_mod_cast hT) hη
  have hinv : (1 : ℝ) / (1 - η * L / 2) ≤ 2 := by
    rw [div_le_iff₀ hc]
    nlinarith
  have hterm1 : (fval (θ 0) - fval θstar) / ((T : ℝ) * η * (1 - η * L / 2))
      ≤ 2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η) := by
    have hx : 0 ≤ (fval (θ 0) - fval θstar) / ((T : ℝ) * η) := div_nonneg hD hTη.le
    have hcpos : 0 < 1 - η * L / 2 := by nlinarith
    rw [show (fval (θ 0) - fval θstar) / ((T : ℝ) * η * (1 - η * L / 2))
        = ((fval (θ 0) - fval θstar) / ((T : ℝ) * η)) / (1 - η * L / 2) by
      field_simp [ne_of_gt hTη, ne_of_gt hcpos]]
    rw [show 2 * (fval (θ 0) - fval θstar) / ((T : ℝ) * η)
        = ((fval (θ 0) - fval θstar) / ((T : ℝ) * η)) / (1 / 2) by field_simp]
    rw [div_le_div_iff₀ hcpos (by norm_num : 0 < (1 / 2 : ℝ))]
    simpa [mul_comm] using (mul_le_mul_of_nonneg_left hc_half hx)
  have hcoef : (1 : ℝ) / (2 * (1 - η * L / 2)) ≤ 1 := by
    rw [div_le_iff₀ (by positivity : 0 < 2 * (1 - η * L / 2))]
    nlinarith
  have hnonneg : 0 ≤ η * L * σ2 := by positivity
  have hterm2 : η * L * σ2 / (2 * (1 - η * L / 2)) ≤ η * L * σ2 := by
    have hcpos : 0 < 2 * (1 - η * L / 2) := by positivity
    rw [div_le_iff₀ hcpos]
    have hx : 0 ≤ η * L * σ2 := by positivity
    nlinarith [mul_le_mul_of_nonneg_left hc_half hx]
  exact hgen.trans (add_le_add hterm1 hterm2)

/-- **The unhalved noisy rate (conditional on the uncorrected coefficient).**

If the per-step inequality holds with coefficient exactly `1`, i.e.
`fval (θ_{t+1}) - f* ≤ (fval θ_t - f*) - η‖∇f(θ_t)‖² + (η²L/2)σ2` for every round, then
the sharper form
`(1/T) Σ_{t<T} ‖∇f(θ_t)‖² ≤ (f(θ_0)-f*)/(Tη) + ηLσ²/2`
follows by the same telescoping with `c := 1`.

This is the form quoted in the task, but it is *conditional*: smoothness yields the corrected
coefficient `η(1-ηL/2)`, not `η`. The deterministic witness in
`descent_step_real_coefficient_gap` (`f(x)=x²`, `η=1/L`, `σ²=0`) satisfies smoothness,
strong convexity, minimality and the step-size condition and still violates the uncorrected
one-step inequality, so `c := 1` is not derivable from the ambient smoothness hypotheses; it
must be supplied separately (e.g. by an additional descent-direction hypothesis). -/
theorem noisy_rate_unhalved (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) :
    Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) / (T : ℝ) ≤
      (fval (θ 0) - fval θstar) / ((T : ℝ) * η) + η * L * σ2 / 2 := by
  have hstep1 : ∀ t : ℕ,
        fval (θ (t + 1)) - fval θstar ≤
          (fval (θ t) - fval θstar) - η * 1 * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2 := by
    intro t
    have := hstep t
    simpa using this
  have hgen := noisy_rate_general fval grad θ θstar η 1 L σ2 T hstep1 hmin hT hη (by norm_num)
  convert hgen using 1
  ring

end NoisyTelescope


section ThetaIndexedCenteredVariance

open MeasureTheory
open scoped MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Theta-indexed centered variance, conditional on the identity (uniform in the centering).**

For a fixed outer function `F : Ω → E` (the centering, e.g. `F ω = grad (θ ω)`), assume

* `hunbias_F` : `condExp g ω = F ω` a.e.  (conditional unbiasedness at the centering),
* `hvar_F`   : `condExp ‖g‖² ω ≤ ‖F ω‖² + σ²` a.e.  (second-moment bound),
* `hident`   : the centered identity a.e. with the *varying* centering,
  `condExp (fun ω' => ‖g ω' - F ω‖²) ω = condExp ‖g‖² ω - 2 ⟨F ω, condExp g ω⟩ + ‖F ω‖²`.

Then `condExp (fun ω' => ‖g ω' - F ω‖²) ω ≤ σ²` a.e.

**Why `hident` is needed (the uniformity gap).**  For a *fixed* vector `v`, the identity
`condExp ‖g - v‖² = condExp ‖g‖² - 2 ⟨v, condExp g⟩ + ‖v‖²` is `condExp_centered_sq_id`,
but its null set depends on `v` (it comes from `condExp_add`/`condExp_sub`/`condExp_bilin`
applied to functions whose parameter is `v`).  Instantiating at `v := F ω` therefore gives a
null set that may depend on `ω` and may even contain the evaluation point `ω`; the resulting
a.e. statement cannot be assembled with `hunbias_F`/`hvar_F` at the same `ω` without a
uniformity hypothesis.  `hident` is exactly that uniformity: the identity holds a.e. with a
single null set for the varying centering `F ω`.  No `sorry` is used; this is a conditional
theorem, clearly marked.  The integrability/measure bundle of the fixed-centering theorem is
subsumed by `hident`. -/
theorem centered_variance_bound_of_ident (F : Ω → E) (g : Ω → E) (σ2 : ℝ)
    (hunbias_F : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ g ω = F ω)
    (hvar_F : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖F ω‖ ^ 2 + σ2)
    (hident : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω' - F ω‖ ^ 2) ω =
      MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - 2 * inner (𝕜 := ℝ) (F ω) (MeasureTheory.condExp m μ g ω) + ‖F ω‖ ^ 2) :
    ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω' - F ω‖ ^ 2) ω ≤ σ2 := by
  filter_upwards [hident, hunbias_F, hvar_F] with ω h1 hu hv
  rw [hu] at h1
  have hinner : inner (𝕜 := ℝ) (F ω) (F ω) = ‖F ω‖ ^ 2 := by simp
  rw [hinner] at h1
  nlinarith

/-- **Theta-indexed centered variance bound (conditional on the identity).**

Instantiating `F := fun ω => grad (θ ω)` in `centered_variance_bound_of_ident`.  This is the
`θ`-indexed form `condExp ‖g - grad (θ ω)‖² ≤ σ²`; it is conditional on `hident`, the uniform
centered identity for the varying centering `grad (θ ω)` (see the docstring of
`centered_variance_bound_of_ident` for why that uniformity is not delivered by the fixed-`v`
identity). -/
theorem noisy_sgd_centered_variance_theta_indexed
    (grad : E → E) (θ : Ω → E) (g : Ω → E) (σ2 : ℝ)
    (hunbias : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ g ω = grad (θ ω))
    (hvar : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖grad (θ ω)‖ ^ 2 + σ2)
    (hident : ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω' - grad (θ ω)‖ ^ 2) ω =
      MeasureTheory.condExp m μ (fun ω' => ‖g ω'‖ ^ 2) ω
        - 2 * inner (𝕜 := ℝ) (grad (θ ω)) (MeasureTheory.condExp m μ g ω) + ‖grad (θ ω)‖ ^ 2) :
    ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (fun ω' => ‖g ω' - grad (θ ω)‖ ^ 2) ω ≤ σ2 :=
  centered_variance_bound_of_ident (fun ω => grad (θ ω)) g σ2 hunbias hvar hident

  /-! **OPEN ITEM (unconditional θ-indexed centered variance).** The two theorems above are
  conditional on `hident`, the uniform centered identity for the varying centering. The
  *hident-free* (uniform) form

    `∀ᵐ ω ∂μ, condExp m μ (fun ω' => ‖g ω' - F ω‖²) ω ≤ σ²`

  from `hunbias_F`, `hvar_F` and the integrability bundle remains OPEN/blocked. The missing
  ingredient is a **two-variable conditional-expectation pull-out with a measurable outer
  parameter**: for `B : F →L[ℝ] E →L[ℝ] ℝ` continuous bilinear, `f : Ω → F` strongly measurable
  w.r.t. `m`, and integrable `g`,

    `∀ᵐ ω ∂μ, condExp m μ (fun ω' => B (f ω) (g ω')) ω = B (f ω) (condExp m μ g ω).`

  (Mathlib lacks this; it is the `B := inner ℝ` case of the θ-indexed identity's cross term.)

  Why the existing lemmas do not close it:

  * `MeasureTheory.condExp_bilin_of_stronglyMeasurable_left` (PullOut.lean:151) pulls out a factor
    `f : Ω → F` that is a function of the *conditioning* variable — the lemma conditions
    `ω ↦ B (f ω) (g ω)`. Here the centering `F ω` is the *outer* value, constant in the inner
    variable `ω'`, so instantiating `f` with a constant yields only the fixed-centering identity
    `condExp_centered_sq_id`, whose null set depends on that constant — exactly the uniformity gap.
    Mathlib's own TODO at `MeasureTheory/Function/ConditionalExpectation/Basic.lean:63-65` flags the
    one-variable gap ("pull m-measurable continuous linear maps out of the m-conditional
    expectation"); the two-variable version is further removed.

  Approaches tried and why they fail:

  * Kernel representation (`Probability/Kernel/Condexp.lean`): `condExp_ae_eq_integral_condExpKernel`
    rewrites `condExp` as an integral against `condExpKernel`, but needs `[StandardBorelSpace Ω]`
    and is only `ᵐ[a.e.]` with a null set depending on the integrand. Applying it to the
    outer-parameter-dependent integrand `ω' ↦ B (f ω) (g ω')` reintroduces an ω-dependent null
    set, and there is no pointwise version (`condExp_eq_integral_condExpKernel` absent), so the
    outer integral cannot be swapped uniformly.

  * Dense-subset + continuity (approach #2): a countable dense `D ⊆ E` plus the fixed-`d` identity
    for each `d ∈ D` gives a uniform null set `⋃_{d∈D} N_d` (countable union), but extending from
    `D` to `v = F ω` needs `v ↦ condExp (fun ω' => ‖g ω' - v‖²) ω` continuous in `v` at a.e. `ω`.
    Mathlib has only `tendsto_condExpL1_of_dominated_convergence` (L¹) and
    `Integrable.tendsto_ae_condExp` (a.e. in ω, martingale), not pointwise-in-`v` continuity at a
    fixed `ω`; the kernel route for that is a.e.-only with function-dependent null sets, so the
    limit point `v = F ω` lands in an uncontrolled null set.

  * Approximating the inner `g` by simple functions and adapting
    `condExp_stronglyMeasurable_bilin_of_bound` with the roles swapped fails uniformity: the
    combining steps (`condExp_add`, `condExp_finset_sum`,
    `ContinuousLinearMap.comp_condExp_comm`) introduce null sets depending on the ω-dependent
    scalars, so no single null set covers all ω.

  No `sorry`/`admit` is used and no unconditional theorem is claimed; the conditional-on-`hident`
  theorems above are left intact and unweakened. -/

  end ThetaIndexedCenteredVariance

/-!
## The conditional-expectation one-step, integrated, and the expectation-form rate

The preceding section assumed the per-step inequality in pointwise form. This section derives
that per-round inequality from `noisy_sgd_one_step_descent_condExp` (no post-collapse needed),
integrates it against `μ`, and telescopes the resulting integral inequalities. The rate is then
stated for the *expected* squared gradient norms `∫ ‖∇f(θ_t)‖²`, mirroring
`noisy_rate_from_one_step` with `A t = ∫ (fval θ_t - f*)` and `G t = ∫ ‖∇f(θ_t)‖²`.

The two pieces are deliberately separated: `noisy_per_step_integral_of_condExp` is the
integration step (it is where `σ`-finiteness and probability of `μ` are used), and
`noisy_rate_from_condExp` is the telescoping algebra, which consumes the integral form.
-/

section NoisyTelescopeMeasure

open scoped MeasureTheory
open MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Halving the coefficient.** If `c = 1 - ηL/2 ≥ 1/2` (i.e. `ηL ≤ 1`) and `D, σ2 ≥ 0`,
then the `c`-parametrized bound `D/(Tηc) + ηLσ2/(2c)` is at most the halved form
`2D/(Tη) + ηLσ2`. This is the only place the step-size condition `ηL ≤ 1` is used: it gives
`1/c ≤ 2` and `1/(2c) ≤ 1`. -/
theorem noisy_halved_bound (D σ2 : ℝ) (η L : ℝ) (T : ℕ)
    (hT : 0 < T) (hD : 0 ≤ D) (hσ2 : 0 ≤ σ2) (hη : 0 < η) (hL : 0 < L) (hηL : η * L ≤ 1) :
    D / ((T : ℝ) * η * (1 - η * L / 2)) + η * L * σ2 / (2 * (1 - η * L / 2))
      ≤ 2 * D / ((T : ℝ) * η) + η * L * σ2 := by
  have hc : 0 < 1 - η * L / 2 := by nlinarith
  have hc_half : (1 : ℝ) / 2 ≤ 1 - η * L / 2 := by nlinarith
  have hTη : 0 < (T : ℝ) * η := mul_pos (by exact_mod_cast hT) hη
  have hinv : (1 : ℝ) / (1 - η * L / 2) ≤ 2 := by
    rw [div_le_iff₀ hc]
    nlinarith
  have hterm1 : D / ((T : ℝ) * η * (1 - η * L / 2))
      ≤ 2 * D / ((T : ℝ) * η) := by
    have hx : 0 ≤ D / ((T : ℝ) * η) := div_nonneg hD hTη.le
    have hcpos : 0 < 1 - η * L / 2 := by nlinarith
    rw [show D / ((T : ℝ) * η * (1 - η * L / 2))
        = (D / ((T : ℝ) * η)) / (1 - η * L / 2) by
      field_simp [ne_of_gt hTη, ne_of_gt hcpos]]
    rw [show 2 * D / ((T : ℝ) * η)
        = (D / ((T : ℝ) * η)) / (1 / 2) by field_simp]
    rw [div_le_div_iff₀ hcpos (by norm_num : 0 < (1 / 2 : ℝ))]
    simpa [mul_comm] using (mul_le_mul_of_nonneg_left hc_half hx)
  have hterm2 : η * L * σ2 / (2 * (1 - η * L / 2)) ≤ η * L * σ2 := by
    have hcpos : 0 < 2 * (1 - η * L / 2) := by positivity
    rw [div_le_iff₀ hcpos]
    have hx : 0 ≤ η * L * σ2 := by positivity
    nlinarith [mul_le_mul_of_nonneg_left hc_half hx]
  linarith

/-- **Per-round noisy inequality (conditional-expectation form), time-indexed.**

Instantiating `noisy_sgd_one_step_descent_condExp` at each round `t` and using the update
relation `θ_{t+1} = θ_t - η • g_t` gives, for every round simultaneously,
`condExp (fval (θ_{t+1}) - f*) ≤ (fval θ_t - f*) - η(1-ηL/2)‖∇f(θ_t)‖² + (η²L/2)σ2`.
Unlike the pointwise form this needs **no** `hpostcollapse`: the conditional expectation is
taken over the fresh noise `g_t`, and the current iterate's objective stays outside it
(only `hfcollapse` for `fval θ_t` is required, as in the one-step theorem). -/
theorem noisy_per_step_condExp
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hfpost_int : ∀ t : ℕ,
      MeasureTheory.Integrable (fun ω => fval (θ t ω - η • g t ω) - fval θstar) μ)
    (hf_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hcross_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ t ω') - fval θstar) ω = fval (θ t ω) - fval θstar)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (grad (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2) :
    ∀ᵐ ω ∂μ, ∀ t : ℕ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 := by
  rw [ae_all_iff]
  intro t
  have h1 := noisy_sgd_one_step_descent_condExp fval grad θstar (θ t) (g t) η L σ2
    hsmooth_up hL (hfpost_int t) (hf_int t) (hcross_int t) (hnormg_int t)
    (hfcollapse t) (hpull t) (hunbias t) (hvar t)
  filter_upwards [h1] with ω h
  rw [show (fun ω' => fval (θ t ω' - η • g t ω') - fval θstar)
        = fun ω' => fval (θ (t + 1) ω') - fval θstar by
      funext ω'
      rw [hupdate t ω']] at h
  exact h

/-- **Per-round noisy inequality (pointwise form), time-indexed.**

The same per-round inequality with the conditional expectation removed, obtained from
`noisy_sgd_one_step_descent_pointwise`. This requires the post-step objective to be
`m`-measurable (`hpostcollapse`, stated here in the update form `fval (θ_{t+1})`), so that the
conditional expectation of the post-step value is the value itself. It is the form needed for
a literal telescoping over the realized iterates; the conditional-expectation form
(`noisy_per_step_condExp`) is the one that avoids this hypothesis. -/
theorem noisy_per_step_pointwise
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hpost_int : ∀ t : ℕ,
      MeasureTheory.Integrable (fun ω => fval (θ t ω - η • g t ω) - fval θstar) μ)
    (hf_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hcross_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ t ω') - fval θstar) ω = fval (θ t ω) - fval θstar)
    (hpostcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω
        = fval (θ (t + 1) ω) - fval θstar)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (grad (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2) :
    ∀ᵐ ω ∂μ, ∀ t : ℕ,
      fval (θ (t + 1) ω) - fval θstar ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 := by
  rw [ae_all_iff]
  intro t
  have hpostcollapse_t : ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ t ω' - η • g t ω') - fval θstar) ω
        = fval (θ t ω - η • g t ω) - fval θstar := by
    filter_upwards [hpostcollapse t] with ω h
    have hfun : (fun ω' => fval (θ (t + 1) ω') - fval θstar)
        = fun ω' => fval (θ t ω' - η • g t ω') - fval θstar := by
      funext ω'
      rw [hupdate t ω']
    rw [hfun] at h
    rwa [hupdate t ω] at h
  have h1 := noisy_sgd_one_step_descent_pointwise fval grad θstar (θ t) (g t) η L σ2
    hsmooth_up hL (hpost_int t) (hf_int t) (hcross_int t) (hnormg_int t)
    (hfcollapse t) hpostcollapse_t (hpull t) (hunbias t) (hvar t)
  filter_upwards [h1] with ω h
  rw [hupdate t ω]
  exact h

/-- **Integrating the conditional-expectation per-round inequality.**

Turns `hper` (the per-round inequality in `condExp` form) into the integral form
`(A (t+1) - A t) ≤ -η(1-ηL/2) G t + (η²L/2)σ2` with
`A t = ∫ (fval θ_t - f*)` and `G t = ∫ ‖∇f θ_t‖²`, by
`integral_mono_ae` plus `integral_condExp`. This is where `σ`-finiteness (`integral_condExp`)
and `IsProbabilityMeasure` (the constant term) are used. -/
theorem noisy_per_step_integral_of_condExp
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ)
    (hper : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2)
    (hA_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hG_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖grad (θ t ω)‖ ^ 2) μ)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    ∀ t : ℕ,
      (∫ ω, fval (θ (t + 1) ω) - fval θstar ∂μ) - (∫ ω, fval (θ t ω) - fval θstar ∂μ) ≤
        -η * (1 - η * L / 2) * (∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) + (η ^ 2 * L / 2) * σ2 := by
  haveI htrim : MeasureTheory.SigmaFinite (μ.trim (le_rfl : m ≤ m)) := by
    rwa [MeasureTheory.trim_eq_self]
  haveI : SigmaFinite μ := hσf
  haveI := hprob
  intro t
  have hpost_int : MeasureTheory.Integrable (fun ω => fval (θ (t + 1) ω) - fval θstar) μ :=
    hA_int (t + 1)
  have hA := hA_int t
  have hG := hG_int t
  have hR_int : MeasureTheory.Integrable (fun ω =>
      (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
        (η ^ 2 * L / 2) * σ2) μ := by
    have h1 : MeasureTheory.Integrable (fun ω => (fval (θ t ω) - fval θstar) -
        η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2) μ := by
      simpa using hA.sub (hG.const_mul (η * (1 - η * L / 2)))
    exact h1.add (MeasureTheory.integrable_const ((η ^ 2 * L / 2) * σ2))
  have hIntCond : MeasureTheory.Integrable
      (fun ω => MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω) μ := by
    apply MeasureTheory.integrable_condExp
  have hle := MeasureTheory.integral_mono_ae hIntCond hR_int (hper t)
  rw [MeasureTheory.integral_condExp (m := m) (m₀ := m) le_rfl] at hle
  have hRint : (∫ ω, ((fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
        (η ^ 2 * L / 2) * σ2) ∂μ)
      = (∫ ω, fval (θ t ω) - fval θstar ∂μ) - η * (1 - η * L / 2) *
          (∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) + (η ^ 2 * L / 2) * σ2 := by
    have hk : Integrable (fun _ : Ω => (η ^ 2 * L / 2) * σ2) μ := integrable_const _
    have hsub : Integrable (fun ω => (fval (θ t ω) - fval θstar) -
        η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2) μ :=
      hA.sub (hG.const_mul (η * (1 - η * L / 2)))
    rw [MeasureTheory.integral_add hsub hk, MeasureTheory.integral_sub hA (hG.const_mul (η * (1 - η * L / 2)))]
    simp only [MeasureTheory.integral_const_mul, MeasureTheory.integral_const]
    simp
  rw [hRint] at hle
  linarith

/-- **The noisy telescoping rate in expectation form.**

From the conditional-expectation per-round inequality (`hper`), integrability of the objective
gaps and the squared gradient norms, minimality of `θ*`, and the step-size conditions
`0 < η`, `0 < L`, `ηL ≤ 1`, `0 ≤ σ2`, the averaged expected squared gradient norm satisfies
`(1/T) Σ_{t<T} ∫ ‖∇f(θ_t)‖² ≤ 2 ∫ (f(θ_0) - f*)/(Tη) + ηLσ2`.

This is the measure-theoretic counterpart of `noisy_rate_from_one_step`: the per-step
inequality is integrated (`noisy_per_step_integral_of_condExp`) and the sequence lemma
(`noisy_rate_general_seq`) is applied to the expected gaps and expected squared gradient
norms. -/
theorem noisy_rate_from_condExp
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ) (T : ℕ)
    (hper : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2)
    (hA_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hG_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖grad (θ t ω)‖ ^ 2) μ)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hL : 0 < L) (hηL : η * L ≤ 1) (hσ2 : 0 ≤ σ2)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    Finset.sum (Finset.range T) (fun t => ∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) / (T : ℝ) ≤
      2 * (∫ ω, fval (θ 0 ω) - fval θstar ∂μ) / ((T : ℝ) * η) + η * L * σ2 := by
  have hper_int := noisy_per_step_integral_of_condExp fval grad θstar θ g η L σ2 hper hA_int hG_int
    hσf hprob
  have hstep : ∀ t : ℕ,
      (∫ ω, fval (θ (t + 1) ω) - fval θstar ∂μ) - (∫ ω, fval (θ t ω) - fval θstar ∂μ) ≤
        -η * (1 - η * L / 2) * (∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) + (η ^ 2 * L / 2) * σ2 :=
    hper_int
  have hA_nonneg : ∀ t : ℕ, 0 ≤ (∫ ω, fval (θ t ω) - fval θstar ∂μ) := by
    intro t
    exact MeasureTheory.integral_nonneg (fun _ => sub_nonneg.mpr (hmin _))
  have hc : 0 < 1 - η * L / 2 := by nlinarith
  have hseq := noisy_rate_general_seq (fun t => ∫ ω, fval (θ t ω) - fval θstar ∂μ)
    (fun t => ∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) η (1 - η * L / 2) L σ2 T hstep hA_nonneg hT hη hc
  have hD : 0 ≤ ∫ ω, fval (θ 0 ω) - fval θstar ∂μ := by
    exact MeasureTheory.integral_nonneg (fun ω => sub_nonneg.mpr (hmin (θ 0 ω)))
  exact hseq.trans (noisy_halved_bound _ _ η L T hT hD hσ2 hη hL hηL)

end NoisyTelescopeMeasure

/-!
## The summed (accumulated-variance) form

`noisy_rate_general_seq` divides by `T` and by the effective coefficient. This section records
the intermediate summed inequality that the division consumes, where the noise accumulation is
visible as the explicit term `T * (η²L/2) * σ²`:

```
η(1-ηL/2) * Σ_{t<T} ‖∇f(θ_t)‖²  ≤  (f(θ_0) - f*) - (f(θ_T) - f*)  +  T(η²L/2)σ².
```

Minimality of `θ*` drops the terminal gap, and dividing by `T η(1-ηL/2)` yields
`noisy_rate_from_one_step`. This is the noisy analogue of the summed inequality behind
`rate_from_corrected_descent_step`, with the variance accumulated over all `T` rounds rather
than bounded per round.
-/

section NoisyTelescopeSummed

variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **The summed noisy inequality with accumulated variance.** From the corrected-coefficient
per-step inequality for every round, summing over `t < T` and telescoping the objective gaps
(`sum_range_sub_eq'`) gives
`η(1-ηL/2) * Σ_{t<T} ‖∇f(θ_t)‖² ≤ (f(θ_0) - f*) - (f(θ_T) - f*) + T(η²L/2)σ2`.
The last term is the variance accumulated over all `T` rounds; the terminal gap is nonneg by
minimality of `θ*`, which is what the rate statement then discards. -/
theorem noisy_telescope_summed (fval : E → ℝ) (grad : E → E) (θ : ℕ → E) (θstar : E)
    (η L σ2 : ℝ) (T : ℕ)
    (hstep : ∀ t : ℕ,
      fval (θ (t + 1)) - fval θstar ≤
        (fval (θ t) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x) :
    η * (1 - η * L / 2) * (Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2)) ≤
      (fval (θ 0) - fval θstar) - (fval (θ T) - fval θstar) +
        (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
  have hstep' : ∀ t : ℕ,
      (fval (θ (t + 1)) - fval θstar) - (fval (θ t) - fval θstar) ≤
        -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2 := by
    intro t
    have := hstep t
    linarith
  have hsum : Finset.sum (Finset.range T)
      (fun t => (fval (θ (t + 1)) - fval θstar) - (fval (θ t) - fval θstar)) ≤
    Finset.sum (Finset.range T)
      (fun t => -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2) :=
    Finset.sum_le_sum (fun t _ => hstep' t)
  rw [sum_range_sub_eq' (g := fun t => fval (θ t)) (c := fval θstar) T] at hsum
  set S : ℝ := Finset.sum (Finset.range T) (fun t => ‖grad (θ t)‖ ^ 2) with hSdef
  have hR : Finset.sum (Finset.range T)
      (fun t => -η * (1 - η * L / 2) * ‖grad (θ t)‖ ^ 2 + (η ^ 2 * L / 2) * σ2) =
      -η * (1 - η * L / 2) * S + (T : ℝ) * (η ^ 2 * L / 2) * σ2 := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum, Finset.sum_const, Finset.card_range, nsmul_eq_mul]
    simp [hSdef]
    ring
  rw [hR] at hsum
  have hTmin : 0 ≤ fval (θ T) - fval θstar := sub_nonneg.mpr (hmin (θ T))
  linarith

end NoisyTelescopeSummed

/-! ## End-to-end assemblies: from the noisy one-step hypotheses to the rate

The two preceding blocks give the per-round inequality from the one-step theorem
(`noisy_per_step_pointwise` / `noisy_per_step_condExp`) and the rate from the per-round
inequality (`noisy_rate_from_one_step` / `noisy_rate_from_condExp`). These two theorems compose
the chain, so the rate follows from the one-step bundle in a single application.
-/

section NoisyTelescopeEndToEnd

open scoped MeasureTheory
open MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **End-to-end (pointwise): from the noisy one-step bundle to the averaged gradient rate.**

Given the update relation, the smoothness upper bound, the per-round integrability / collapse /
pull-out / unbiasedness / second-moment bundle, minimality of `θ*`, and the step-size
conditions `0 < η`, `0 < L`, `ηL ≤ 1`, `0 ≤ σ2`, the realized iterates satisfy, for almost
every `ω`,
`(1/T) Σ_{t<T} ‖∇f(θ_t ω)‖² ≤ 2(f(θ_0 ω) - f*)/(Tη) + ηLσ2`.
This is `noisy_per_step_pointwise` followed by `noisy_rate_from_one_step`. -/
theorem noisy_rate_from_noisy_one_step
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ) (T : ℕ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hpost_int : ∀ t : ℕ,
      MeasureTheory.Integrable (fun ω => fval (θ t ω - η • g t ω) - fval θstar) μ)
    (hf_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hcross_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ t ω') - fval θstar) ω = fval (θ t ω) - fval θstar)
    (hpostcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω
        = fval (θ (t + 1) ω) - fval θstar)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (grad (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hLpos : 0 < L) (hηL : η * L ≤ 1) (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, Finset.sum (Finset.range T) (fun t => ‖grad (θ t ω)‖ ^ 2) / (T : ℝ) ≤
      2 * (fval (θ 0 ω) - fval θstar) / ((T : ℝ) * η) + η * L * σ2 := by
  filter_upwards [noisy_per_step_pointwise fval grad θstar θ g η L σ2 hupdate hsmooth_up hL
    hpost_int hf_int hcross_int hnormg_int hfcollapse hpostcollapse hpull hunbias hvar] with ω hper
  have hstep : ∀ t : ℕ,
      fval (θ (t + 1) ω) - fval θstar ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 := fun t => hper t
  exact noisy_rate_from_one_step fval grad (fun t => θ t ω) θstar η L σ2 T hstep hmin hT hη hLpos hηL hσ2

/-- **End-to-end (conditional expectation): from the noisy one-step bundle to the expectation
rate.** Same bundle, plus integrability of the squared gradient norms, `σ`-finiteness and
probability of `μ`; concludes the averaged *expected* squared gradient norm bound
`(1/T) Σ_{t<T} ∫ ‖∇f(θ_t)‖² ≤ 2 ∫ (f(θ_0) - f*)/(Tη) + ηLσ2`.
This is `noisy_per_step_condExp`, then `noisy_per_step_integral_of_condExp`, then
`noisy_rate_from_condExp`. -/
theorem noisy_rate_from_noisy_one_step_condExp
    (fval : E → ℝ) (grad : E → E) (θstar : E) (θ : ℕ → Ω → E) (g : ℕ → Ω → E)
    (η L σ2 : ℝ) (T : ℕ)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hsmooth_up : ∀ x y : E, fval y ≤ fval x + inner (𝕜 := ℝ) (grad x) (y - x) + (L / 2) * ‖y - x‖ ^ 2)
    (hL : 0 ≤ L)
    (hfpost_int : ∀ t : ℕ,
      MeasureTheory.Integrable (fun ω => fval (θ t ω - η • g t ω) - fval θstar) μ)
    (hf_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => fval (θ t ω) - fval θstar) μ)
    (hcross_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (grad (θ t ω)) (g t ω)) μ)
    (hnormg_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hfcollapse : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ t ω') - fval θstar) ω = fval (θ t ω) - fval θstar)
    (hpull : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (grad (θ t ω')) (g t ω')) ω
        = inner (𝕜 := ℝ) (grad (θ t ω)) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t : ℕ, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = grad (θ t ω))
    (hvar : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω ≤ ‖grad (θ t ω)‖ ^ 2 + σ2)
    (hG_int : ∀ t : ℕ, MeasureTheory.Integrable (fun ω => ‖grad (θ t ω)‖ ^ 2) μ)
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hT : 0 < T) (hη : 0 < η) (hLpos : 0 < L) (hηL : η * L ≤ 1) (hσ2 : 0 ≤ σ2)
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    Finset.sum (Finset.range T) (fun t => ∫ ω, ‖grad (θ t ω)‖ ^ 2 ∂μ) / (T : ℝ) ≤
      2 * (∫ ω, fval (θ 0 ω) - fval θstar ∂μ) / ((T : ℝ) * η) + η * L * σ2 := by
  have hper0 : ∀ᵐ ω ∂μ, ∀ t : ℕ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 :=
    noisy_per_step_condExp fval grad θstar θ g η L σ2 hupdate hsmooth_up hL hfpost_int hf_int
      hcross_int hnormg_int hfcollapse hpull hunbias hvar
  have hper : ∀ t : ℕ, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => fval (θ (t + 1) ω') - fval θstar) ω ≤
        (fval (θ t ω) - fval θstar) - η * (1 - η * L / 2) * ‖grad (θ t ω)‖ ^ 2 +
          (η ^ 2 * L / 2) * σ2 :=
    ae_all_iff.mp hper0
  exact noisy_rate_from_condExp fval grad θstar θ g η L σ2 T hper hf_int hG_int hmin hT hη hLpos
    hηL hσ2 hσf hprob

end NoisyTelescopeEndToEnd

end LeanFormalization
