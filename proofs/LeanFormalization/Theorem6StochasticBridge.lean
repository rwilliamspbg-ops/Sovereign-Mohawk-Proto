import Mathlib
import LeanFormalization.PerStepSmoothnessBridge

/-!
# Theorem 6: the rational stochastic aggregate `N` ↔ the measure-theoretic per-round inequality

This module is the bridge item left open by `Theorem6MeasureTheoreticConvergence` /
`PerStepSmoothnessBridge`: it connects the *arithmetic* `ℚ` stochastic aggregate

  `N = σ²/K + ζ² + δ²`

(client variance `σ²/K`, heterogeneity `ζ²`, gradient drift `δ²`) with the
*measure-theoretic* per-round / per-round-integral inequality of
`LeanFormalization.Theorem6MeasureTheoreticConvergence`, under the explicit
conditional-expectation bundle (integrability, collapse, pull-out, conditional
unbiasedness, second-moment bound) and `Smooth` + `StronglyConvexOn` + criticality.

## What is proved here

1. `aggregateNoise` — the aggregate `N` as a first-class `ℚ` parameter, equal to
   `σ²/K + ζ² + δ²`, nonnegative when `σ² ≥ 0` and `K > 0`, and equal to
   `clientVarianceTerm K σ² + ζ² + δ²`, the decomposition already used in
   `Theorem6StochasticConvergence`. Also `stochasticEnvelope_eq_rate_add_aggregate`:
   the stochastic envelope of that module is exactly the SGD rate term plus `N`.
2. The exact `ℚ` identification with `L = 1` and `σ2 := N`:
   `descentStep (aggregateDescentHypothesis …) = -(η * g2 - (η²/2) * N)`,
   obtained by applying the parent module's `descentStep_eq_neg_stochastic_decrease`;
   plus its telescoped form (`telescoped_descent_of_aggregate_bound`) and the
   resulting rate `g2 ≤ D/(Tη) + ηN/2` (`convergence_rate_uniform`).
3. The `ℝ` measure-theoretic bridge, specialised to `σ2 := (N : ℝ)`:
   `PerRoundInequality` / `PerRoundIntegral` with the aggregate variance, from
   `PerStepSmoothnessBridge.perRoundInequality_from_smooth_strong` /
   `perRoundIntegral_from_smooth_strong`. Minimality is *derived* from
   `StronglyConvexOn` + criticality (`stronglyConvexOn_min_of_critical`), not assumed.
4. The honest coefficient bookkeeping: the arithmetic `descentStep` uses the
   uncorrected coefficient `-η g2`, whereas smoothness yields the corrected
   `-η(1-ηL/2) g2`. The two differ by exactly `(η²L/2) g2`
   (`arithmeticDecrease_eq_correctedDecrease_add_correction`), which is the
   `uncorrected_coefficient_fails` gap recorded in `PerStepSmoothnessBridge`.
   With `L = 1` (the instantiation used here) the correction is `(η²/2) g2`.

## What is assumed, not derived

* The stochastic bundle itself: `hupdate`, the three integrability hypotheses,
  `hVmeas` (collapse of the current squared distance), `hpull` (pull-out of the
  cross term), `hunbias` (conditional unbiasedness `E[g_t | ℱ] = ∇f(θ_t)`) and
  `hvar` (conditional second moment `E[‖g_t‖² | ℱ] ≤ ‖∇f(θ_t)‖² + σ²`). These
  are modelling assumptions about `g_t`; this module neither proves nor weakens
  them. In particular `hvar` must be stated with the *cast* aggregate
  `(N : ℝ)`, and that is exactly where the `ℚ` aggregate enters the measure
  theory.
* `Smooth f L`, `StronglyConvexOn f μsc`, `deriv f 0 = 0`, `0 < μsc`, `0 < L`,
  `0 < η ∧ η ≤ 1/L` — analytic hypotheses.

## Remaining gap (stated precisely)

* The arithmetic `ℚ` step and the smoothness-derived `ℝ` inequality are not the
  same statement: the former has the uncorrected coefficient `-η`, the latter the
  corrected one. Item 4 quantifies the difference. A literal equality
  `descentStep = -(negative ℝ per-round decrease)` is false in general — it is
  exactly `uncorrected_coefficient_fails` — and is *not* claimed here.
* The per-round *distance* contraction (`PerRoundIntegral`) does not by itself
  yield the gradient-norm rate; that needs the separate `DescentStepReal`
  identification (`rate_from_descent_step`, and the negative result
  `per_round_inequality_does_not_imply_gradient_rate`). Not claimed here.
* The general-`E` (finite-dimensional Hilbert space) instance is not stated:
  this is the honest 1D specialization that `PerStepSmoothnessBridge` already
  supports (`f : ℝ → ℝ`, `θ g : ℕ → Ω → ℝ`).
-/

namespace LeanFormalization

section AggregateNoise

/-- The aggregate stochastic variance `N = σ²/K + ζ² + δ²`: client variance
`σ²/K`, heterogeneity `ζ²`, gradient drift `δ²`. This is the parameter that the
arithmetic descent-lemma hypothesis takes as its `sigma2` when `L = 1`, and the
variance parameter of the measure-theoretic per-round inequality. -/
def aggregateNoise (K : ℕ) (sigma2 zeta drift : ℚ) : ℚ :=
  sigma2 / (K : ℚ) + zeta ^ 2 + drift ^ 2

/-- Nonnegativity of the aggregate: it is a sum of a nonnegative quotient
(`σ² ≥ 0`, `K > 0`) and two squares. -/
theorem aggregateNoise_nonneg (K : ℕ) (sigma2 zeta drift : ℚ)
    (hK : 0 < K) (hs : 0 ≤ sigma2) :
    0 ≤ aggregateNoise K sigma2 zeta drift := by
  unfold aggregateNoise
  have h1 : 0 ≤ sigma2 / (K : ℚ) := by
    exact div_nonneg hs (le_of_lt (by exact_mod_cast hK))
  have h2 : 0 ≤ zeta ^ 2 := sq_nonneg zeta
  have h3 : 0 ≤ drift ^ 2 := sq_nonneg drift
  linarith

/-- The aggregate decomposes into the client-variance term used by
`Theorem6StochasticConvergence` plus the heterogeneity and drift squares. -/
theorem aggregateNoise_eq_clientVariance_add (K : ℕ) (sigma2 zeta drift : ℚ)
    (hK : 0 < K) :
    aggregateNoise K sigma2 zeta drift =
      clientVarianceTerm K sigma2 + zeta ^ 2 + drift ^ 2 := by
  unfold aggregateNoise clientVarianceTerm
  rw [if_pos hK]

/-- The stochastic envelope of `Theorem6StochasticConvergence` is the SGD rate
term `1/(2KT)` plus the aggregate noise `N`. -/
theorem stochasticEnvelope_eq_rate_add_aggregate (K T : ℕ) (zeta sigma2 drift : ℚ)
    (hK : 0 < K) (hT : 0 < T) :
    stochasticEnvelope K T zeta sigma2 drift =
      1 / (2 * (K : ℚ) * (T : ℚ)) + aggregateNoise K sigma2 zeta drift := by
  unfold stochasticEnvelope aggregateNoise
  rw [if_pos ⟨hK, hT⟩]
  ring

/-- Concrete aggregate for the 100-client / 1% client-variance / 10% heterogeneity /
1% drift profile: `N = 1/10000 + 1/100 + 1/10000 = 51/5000`. -/
theorem aggregateNoise_concrete :
    aggregateNoise 100 (1 / 100 : ℚ) (1 / 10 : ℚ) (1 / 100 : ℚ) = 51 / 5000 := by
  norm_num [aggregateNoise]

end AggregateNoise

section ArithmeticBridge

variable (eta g2 : ℚ) (K : ℕ) (sigma2 zeta drift : ℚ)

/-- The arithmetic descent-lemma hypothesis instantiated at `L = 1` and at the
aggregate noise `N = σ²/K + ζ² + δ²`, with `g2` carried separately. This is the
`ℚ` object whose per-round decrease is compared with the measure-theoretic one. -/
def aggregateDescentHypothesis
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2) :
    DescentLemmaHypothesis :=
  { eta := eta, L := 1, sigma2 := aggregateNoise K sigma2 zeta drift, g2 := g2,
    h_eta_pos := heta, h_L_pos := by norm_num,
    h_sigma2_nonneg := aggregateNoise_nonneg K sigma2 zeta drift hK hsigma,
    h_g2_nonneg := hg2 }

/-- **The exact `ℚ` identification.** With `L = 1` and `σ2 := N`, the arithmetic
per-round decrease is the negative of the stochastic per-round decrease
`η * g2 - (η²/2) * N`; equivalently `descentStep` equals the negative of the
amount subtracted in `martingale_descent_step`. This is the parent module's
`descentStep_eq_neg_stochastic_decrease` applied with `K := (K : ℚ)`. -/
theorem descentStep_eq_neg_aggregate_decrease
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2) :
    descentStep (aggregateDescentHypothesis eta g2 K sigma2 zeta drift hK heta hsigma hg2)
      = -(eta * g2 - (eta ^ 2 / 2) * aggregateNoise K sigma2 zeta drift) := by
  have hKq : (0 : ℚ) < (K : ℚ) := by exact_mod_cast hK
  have h := descentStep_eq_neg_stochastic_decrease (eta := eta) (g2 := g2)
    (sigma2 := sigma2) (zeta := zeta) (drift := drift) (K := (K : ℚ))
    hKq heta hsigma hg2
  simpa [aggregateDescentHypothesis, aggregateNoise] using h

/-- **The telescoped form.** Summing the identified per-round decrease over `T`
rounds gives exactly `TelescopedDescent` for the aggregate hypothesis, so the
parent module's rate theorem applies to the stochastic bound rather than to an
unrelated arithmetic assumption. -/
theorem telescoped_descent_of_aggregate_bound
    (D : ℚ) (T : ℕ)
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2)
    (hs : (T : ℚ) * (eta * g2 - (eta ^ 2 / 2) * aggregateNoise K sigma2 zeta drift) ≤ D) :
    TelescopedDescent T D (aggregateDescentHypothesis eta g2 K sigma2 zeta drift
      hK heta hsigma hg2) := by
  have hKq : (0 : ℚ) < (K : ℚ) := by exact_mod_cast hK
  have h := telescoped_descent_of_stochastic_bound (eta := eta) (g2 := g2)
    (sigma2 := sigma2) (zeta := zeta) (drift := drift) (K := (K : ℚ))
    hKq heta hsigma hg2 T D (by simpa [aggregateNoise] using hs)
  simpa [aggregateDescentHypothesis, aggregateNoise] using h

/-- **The rate with the aggregate noise.** Instantiating the parent module's
`convergence_rate_uniform` at `L = 1`, `σ2 := N` gives
`g2 ≤ D/(Tη) + ηN/2`, i.e. the arithmetic rate with the aggregate variance. -/
theorem convergence_rate_uniform_of_aggregate
    (D : ℚ) (T : ℕ) (hT : 0 < T)
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2)
    (htel : TelescopedDescent T D (aggregateDescentHypothesis eta g2 K sigma2 zeta drift
      hK heta hsigma hg2)) :
    g2 ≤ D / ((T : ℚ) * eta) + (eta * aggregateNoise K sigma2 zeta drift) / 2 := by
  have h := convergence_rate_uniform
    (aggregateDescentHypothesis eta g2 K sigma2 zeta drift hK heta hsigma hg2)
    T D hT htel
  simpa [aggregateDescentHypothesis] using h

end ArithmeticBridge

section CoefficientGap

/-- The smoothness-corrected per-round decrease: the amount by which the objective
gap is guaranteed to drop using the corrected coefficient `-η(1-ηL/2)`, as in
`PerStepSmoothnessBridge.smooth_one_step_corrected`. -/
def correctedDecrease (h : DescentLemmaHypothesis) : ℚ :=
  h.eta * (1 - h.eta * h.L / 2) * h.g2 - (h.eta ^ 2 * h.L / 2) * h.sigma2

/-- The arithmetic (uncorrected) per-round decrease: `-descentStep h`. -/
def arithmeticDecrease (h : DescentLemmaHypothesis) : ℚ :=
  -descentStep h

/-- **The exact relation between the arithmetic and smoothness-corrected decreases.**
The arithmetic decrease `-descentStep h = η g2 - (η²L/2) σ2` equals the corrected
smoothness decrease `η(1-ηL/2) g2 - (η²L/2) σ2` plus the correction `(η²L/2) g2`.
This is the precise form of the `uncorrected_coefficient_fails` gap: the arithmetic
model is the corrected bound plus a nonnegative correction, and the uncorrected
coefficient alone is not attainable from smoothness. -/
theorem arithmeticDecrease_eq_correctedDecrease_add_correction
    (h : DescentLemmaHypothesis) :
    arithmeticDecrease h = correctedDecrease h + (h.eta ^ 2 * h.L / 2) * h.g2 := by
  unfold arithmeticDecrease correctedDecrease descentStep
  ring

/-- With `L = 1` the correction is exactly `(η²/2) g2`. -/
theorem one_mul_correction (h : DescentLemmaHypothesis) (hL : h.L = 1) :
    (h.eta ^ 2 * h.L / 2) * h.g2 = (h.eta ^ 2 / 2) * h.g2 := by
  rw [hL]
  ring

/-- The aggregate instantiation at `L = 1`: the arithmetic decrease equals the
corrected decrease plus `(η²/2) g2`. -/
theorem aggregateArithmeticDecrease_eq_corrected_add_correction
    (eta g2 : ℚ) (K : ℕ) (sigma2 zeta drift : ℚ)
    (hK : 0 < K) (heta : 0 < eta) (hsigma : 0 ≤ sigma2) (hg2 : 0 ≤ g2) :
    arithmeticDecrease (aggregateDescentHypothesis eta g2 K sigma2 zeta drift hK heta hsigma hg2)
      = correctedDecrease (aggregateDescentHypothesis eta g2 K sigma2 zeta drift hK heta hsigma hg2)
        + (eta ^ 2 / 2) * g2 := by
  have h := arithmeticDecrease_eq_correctedDecrease_add_correction
    (aggregateDescentHypothesis eta g2 K sigma2 zeta drift hK heta hsigma hg2)
  rw [one_mul_correction _ rfl] at h
  exact h

end CoefficientGap

section MeasureBridge

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}

/-- **The measure-theoretic bridge, per-round (`a.e.`) form.** Under the explicit
conditional-expectation bundle and `Smooth f L` + `StronglyConvexOn f μsc` +
criticality, the per-round inequality of `PerStepSmoothnessBridge` holds with the
variance parameter set to the cast aggregate `(N : ℝ)`:

```
condExp (‖θ_{t+1} - θ*‖² | ℱ) ≤ (1 - ημsc) ‖θ_t - θ*‖² + η² (N : ℝ)
```

Minimality of `θ*` is derived from `StronglyConvexOn` + criticality, not assumed.
The aggregate `N` enters only through its cast `(N : ℝ)` in the second-moment
hypothesis `hvar`, and the conclusion uses exactly that parameter. -/
theorem stochasticBridge_perRoundInequality
    (f : ℝ → ℝ) (L μsc η : ℝ) (θ : ℕ → Ω → ℝ) (g : ℕ → Ω → ℝ)
    (K : ℕ) (sigma2 zeta drift : ℚ) (hK : 0 < K) (hsigma : 0 ≤ sigma2)
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (θ t ω - 0) (g t ω)) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (θ t ω' - 0) (g t ω')) ω
        = inner (𝕜 := ℝ) (θ t ω - 0) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω
        ≤ ‖deriv f (θ t ω)‖ ^ 2 + (aggregateNoise K sigma2 zeta drift : ℝ)) :
    PerRoundInequality μ 0 θ g η μsc (aggregateNoise K sigma2 zeta drift : ℝ) :=
  perRoundInequality_from_smooth_strong f L μsc η (aggregateNoise K sigma2 zeta drift : ℝ) θ g
    hS hsc hcrit hη hμsc hL (by exact_mod_cast aggregateNoise_nonneg K sigma2 zeta drift hK hsigma)
    hV_int hinner_int hnormg_int hVmeas hpull hunbias hvar

/-- **The measure-theoretic bridge, integral form.** Integrating the per-round
inequality (using `σ`-finiteness and probability of `μ`) gives, for every round,
`A (t+1) ≤ (1 - ημsc) A t + η² (N : ℝ)` with `A t = ∫ ‖θ_t - θ*‖²`. -/
theorem stochasticBridge_perRoundIntegral
    (f : ℝ → ℝ) (L μsc η : ℝ) (θ : ℕ → Ω → ℝ) (g : ℕ → Ω → ℝ)
    (K : ℕ) (sigma2 zeta drift : ℚ) (hK : 0 < K) (hsigma : 0 ≤ sigma2)
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (θ t ω - 0) (g t ω)) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (θ t ω' - 0) (g t ω')) ω
        = inner (𝕜 := ℝ) (θ t ω - 0) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω
        ≤ ‖deriv f (θ t ω)‖ ^ 2 + (aggregateNoise K sigma2 zeta drift : ℝ))
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    PerRoundIntegral μ 0 θ η μsc (aggregateNoise K sigma2 zeta drift : ℝ) :=
  perRoundIntegral_from_smooth_strong f L μsc η (aggregateNoise K sigma2 zeta drift : ℝ) θ g
    hS hsc hcrit hη hμsc hL (by exact_mod_cast aggregateNoise_nonneg K sigma2 zeta drift hK hsigma)
    hupdate hV_int hinner_int hnormg_int hVmeas hpull hunbias hvar hσf hprob

/-- **The telescoped integral form.** Summing the per-round integral inequality over
`T` rounds gives the explicit variance accumulation
`ημsc ∑_{t<T} A t ≤ A 0 - A T + T η² (N : ℝ)`. -/
theorem stochasticBridge_telescope
    (f : ℝ → ℝ) (L μsc η : ℝ) (θ : ℕ → Ω → ℝ) (g : ℕ → Ω → ℝ)
    (K : ℕ) (sigma2 zeta drift : ℚ) (hK : 0 < K) (hsigma : 0 ≤ sigma2)
    (hS : Smooth f L) (hsc : StronglyConvexOn f μsc) (hcrit : deriv f 0 = 0)
    (hη : 0 < η ∧ η ≤ 1 / L) (hμsc : 0 < μsc) (hL : 0 < L)
    (hupdate : ∀ (t : ℕ) (ω : Ω), θ (t + 1) ω = θ t ω - η • g t ω)
    (hV_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖θ t ω - 0‖ ^ 2) μ)
    (hinner_int : ∀ t, MeasureTheory.Integrable (fun ω => inner (𝕜 := ℝ) (θ t ω - 0) (g t ω)) μ)
    (hnormg_int : ∀ t, MeasureTheory.Integrable (fun ω => ‖g t ω‖ ^ 2) μ)
    (hVmeas : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖θ t ω' - 0‖ ^ 2) ω = ‖θ t ω - 0‖ ^ 2)
    (hpull : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => inner (𝕜 := ℝ) (θ t ω' - 0) (g t ω')) ω
        = inner (𝕜 := ℝ) (θ t ω - 0) (MeasureTheory.condExp m μ (g t) ω))
    (hunbias : ∀ t, ∀ᵐ ω ∂μ, MeasureTheory.condExp m μ (g t) ω = deriv f (θ t ω))
    (hvar : ∀ t, ∀ᵐ ω ∂μ,
      MeasureTheory.condExp m μ (fun ω' => ‖g t ω'‖ ^ 2) ω
        ≤ ‖deriv f (θ t ω)‖ ^ 2 + (aggregateNoise K sigma2 zeta drift : ℝ))
    (hσf : MeasureTheory.SigmaFinite μ) (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (T : ℕ) :
    η * μsc * Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ 0 t) ≤
      expectedDistSq μ θ 0 0 - expectedDistSq μ θ 0 T
        + (T : ℝ) * η ^ 2 * (aggregateNoise K sigma2 zeta drift : ℝ) := by
  have hper : PerRoundIntegral μ 0 θ η μsc (aggregateNoise K sigma2 zeta drift : ℝ) :=
    stochasticBridge_perRoundIntegral f L μsc η θ g
      K sigma2 zeta drift hK hsigma
      hS hsc hcrit hη hμsc hL hupdate hV_int hinner_int hnormg_int hVmeas hpull hunbias
      hvar hσf hprob
  exact telescope_per_round_integral μ 0 θ η μsc (aggregateNoise K sigma2 zeta drift : ℝ) hper T

end MeasureBridge

end LeanFormalization
