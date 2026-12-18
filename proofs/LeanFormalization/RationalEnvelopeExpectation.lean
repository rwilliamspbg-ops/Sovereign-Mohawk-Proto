import Mathlib
import LeanFormalization.Theorem6ConvergenceReals
import LeanFormalization.Theorem6StochasticBridge

/-!
# Rational envelope → expectation bridge (scoped)

This module builds the scoped rational-envelope-to-expectation bridge for the Theorem 6
line. The rational object is the convergence envelope
`LeanFormalization.Theorem6ConvergenceReals.convergence_envelope K T zeta : ℚ`
(the `1/(2KT) + ζ²` rational bound). The expectation object is a real random variable
`X : Ω → ℝ`.

The bridge has exactly two logical steps.

1. **Instantiation (canonical cast, not an empirical identification).** The rational
   envelope `C : ℚ` is cast to `ℝ` as a *constant real* `(C : ℚ) : ℝ`. This is the
   canonical `Rat.cast`. No rational `g2` or `σ2` of `DescentLemmaHypothesis` is
   identified with a real derivative or a real noise variance anywhere in this file, and
   no such identification is assumed.
2. **Expectation bound.** If `X` is integrable and `X ≤ C` almost everywhere, then
   `∫ X ≤ (C : ℝ)` (`integral_envelope_bound`). If instead `X` is only known to be
   measurable with `0 ≤ X` and `X ≤ C` almost everywhere, integrability is *derived*
   (`integrable_envelope_of_bounds`) and the same bound follows
   (`integral_envelope_bound_of_bounds`). If in addition `X = C` almost everywhere — an
   explicit *version* hypothesis — then `∫ X = (C : ℝ)`
   (`integral_envelope_eq_of_ae_eq_const`). That equality is the tightness/equality case
   of the domination bound, not a claim that any stochastic-process variable has that
   expectation.

## What is proved

* `rational_envelope_nonneg`, `rational_envelope_real_nonneg`: the envelope is a
  nonnegative rational and its real cast is nonnegative.
* `rational_envelope_real_cast_eq`: for positive `K, T`, the real cast of the rational
  envelope equals the real envelope expression `1/(2KT) + ζ²` — the explicit
  rational-to-real instantiation used by the rest of the module.
* `rational_envelope_concrete_eq`, `rational_envelope_concrete_lt`,
  `rational_envelope_concrete_real_lt`, `rational_envelope_concrete_real_eq`: the profile
  `K = 100`, `T = 1000`, `ζ = 1/10` has rational envelope exactly `2001/200000`, hence
  `< 1/50` rationally and after the real cast, whose real value is also `2001/200000`.
* `integral_const_rational`: the constant random variable `(C : ℚ) : ℝ` has expectation
  exactly `(C : ℝ)` over a probability measure.
* `integral_envelope_bound`: the main one-sided bridge — integrable `X` bounded a.e. by
  the real cast of a rational `C` has expectation at most `(C : ℝ)`. (Measurability is
  implicit in integrability; the explicit-measurability variant is below.)
* `integrable_envelope_of_bounds`, `integral_envelope_bound_of_bounds`: measurability
  plus the two a.e. bounds (`0 ≤ X`, `X ≤ C`) *derive* integrability, and the same bound
  follows with only measurability and bounds as real-variable hypotheses.
* `integral_envelope_eq_of_ae_eq_const`: the equality case, conditional on `X` being a
  version of the constant envelope.
* `rational_envelope_average_bound`: the arithmetic mean of `T` real numbers each bounded
  by the real cast of `C` is itself bounded by `(C : ℝ)` (`T > 0`).
* `rational_envelope_variance_telescope`,
  `rational_envelope_variance_mean_rate`: the real cast of the rational envelope may be
  substituted for the variance parameter `σ2` in the existing measure-theoretic
  `PerRoundIntegral` telescope and mean-rate, *under the explicit hypothesis*
  `PerRoundIntegral μ θstar θ η μsc (C : ℝ)`.
* `rational_envelope_average_expectedDistSq`: from measurability of the iterates and a.e.
  pointwise bounds on `‖θ t - θstar‖²`, the average expected squared distance to the
  optimum is at most the real cast of the envelope (integrability derived).
* `rational_envelope_expectation_bound_concrete`,
  `rational_envelope_expectation_bound_concrete_of_integrable`,
  `integral_rational_envelope_concrete_eq_of_version`,
  `rational_envelope_concrete_expectation_lt_of_version`: the concrete `1/50` corollary
  along both the bounds route and the integrability route, plus the conditional equality
  (version hypothesis) and its strict consequence.

## What is not claimed

* **No rational `g2`/deriv instantiation.** We do not claim that a rational `g2`
  standing for `E[‖∇f‖²]` equals `‖deriv f x‖²` for any `f`, nor that a rational `σ2`
  equals a real conditional variance. The `ℚ`-only arithmetic of
  `RationalG2ZeroNoiseBridge` is not upgraded to a derivative statement here, and no
  canonical map `ℚ → ℝ` with that property is constructed or assumed.
* **No actual envelope expectation from the process.** We do not compute
  `E[envelope]` for any stochastic process. The only equality proved is conditional on
  the explicit version hypothesis `X = C` a.e.; without it, only the one-sided
  domination bound holds. No learning trajectory, iterate, or gradient-square average is
  shown to have expectation equal to the envelope.
* **No derived `PerRoundIntegral`.** The measure-theoretic section takes
  `PerRoundIntegral μ θstar θ η μsc (C : ℝ)` as a hypothesis; it does not derive that
  per-round inequality from the rational descent lemma, and it does not instantiate the
  rational `σ2` of `DescentLemmaHypothesis` by a real noise variance.
* **No sharpness/attainability claim.** The envelope is a sufficient bound, not shown
  to be the exact expectation of any object.

## Remaining instantiation gap

The gap is exactly the one noted in the context: a rational `g2` cannot be instantiated
by a real `deriv f x` (there is no cast from an arbitrary rational to a derivative), and
the rational envelope is not produced by any stochastic-process expectation in this
file. Consequently this module proves only the conditional/real-instantiated statements
above: the rational number is used through its canonical real cast as a constant bound,
and every real random-variable property (measurability, integrability, a.e. bounds) is
an explicit hypothesis or is derived from the stated bounds. Closing the gap would
require a real-valued instantiation of the rational descent data (a genuine
`E[‖∇f‖²]` and noise variance), which is out of scope here.

## Build and axiom hygiene

Builds standalone with `cd proofs && lake build LeanFormalization.RationalEnvelopeExpectation`.
No `sorry`, no `admit`, no custom `axiom`, no `unsafe`. The key declarations depend only
on the standard axiom trio (`propext`, `Classical.choice`, `Quot.sound`), as shown by
the `#print axioms` commands at the end.
-/

namespace LeanFormalization

section RationalEnvelope

/-- The rational convergence envelope is nonnegative. -/
theorem rational_envelope_nonneg (K T : ℕ) (zeta : ℚ) :
    0 ≤ convergence_envelope K T zeta := by
  unfold convergence_envelope
  split_ifs with h
  · have hK : (0 : ℚ) < (K : ℚ) := by exact_mod_cast h.1
    have hT : (0 : ℚ) < (T : ℚ) := by exact_mod_cast h.2
    have h1 : (0 : ℚ) ≤ 1 / (2 * (K : ℚ) * (T : ℚ)) :=
      div_nonneg zero_le_one (le_of_lt (mul_pos (mul_pos (by norm_num) hK) hT))
    exact add_nonneg h1 (sq_nonneg zeta)
  · norm_num

/-- The real cast of the rational convergence envelope is nonnegative. -/
theorem rational_envelope_real_nonneg (K T : ℕ) (zeta : ℚ) :
    (0 : ℝ) ≤ ((convergence_envelope K T zeta : ℚ) : ℝ) := by
  exact_mod_cast rational_envelope_nonneg K T zeta

/-- **Real instantiation of the rational envelope.** For positive `K` and `T`, the real
cast of the rational envelope is exactly the real envelope expression
`1/(2KT) + ζ²`. This is the explicit rational-to-real instantiation used throughout the
module: only this canonical cast (and its arithmetic) is needed, never an identification
with a derivative or a process expectation. -/
theorem rational_envelope_real_cast_eq (K T : ℕ) (zeta : ℚ) (hK : 0 < K) (hT : 0 < T) :
    ((convergence_envelope K T zeta : ℚ) : ℝ) =
      (1 : ℝ) / (2 * (K : ℝ) * (T : ℝ)) + (zeta : ℝ) ^ 2 := by
  rw [convergence_envelope, if_pos ⟨by exact_mod_cast hK, by exact_mod_cast hT⟩]
  push_cast
  ring

/-- Concrete profile `K = 100`, `T = 1000`, `ζ = 1/10`: the rational envelope is
`1/200000 + 1/100 = 2001/200000`. -/
theorem rational_envelope_concrete_eq :
    convergence_envelope 100 1000 (1 / 10 : ℚ) = 2001 / 200000 := by
  norm_num [convergence_envelope]

/-- The same concrete envelope is strictly below `1/50`. -/
theorem rational_envelope_concrete_lt :
    convergence_envelope 100 1000 (1 / 10 : ℚ) < (1 / 50 : ℚ) := by
  norm_num [convergence_envelope]

/-- The real cast of the concrete envelope is strictly below `1/50`. -/
theorem rational_envelope_concrete_real_lt :
    (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) < (1 / 50 : ℝ) := by
  norm_num [convergence_envelope]

/-- The real cast of the concrete envelope equals the computed rational value
`2001/200000`, i.e. the explicit real instantiation carries the same numeric content. -/
theorem rational_envelope_concrete_real_eq :
    (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) = (2001 / 200000 : ℝ) := by
  norm_num [convergence_envelope]

end RationalEnvelope

section EnvelopeExpectation

variable {Ω : Type*} [MeasurableSpace Ω]

/-- A constant real function is integrable over a probability measure. -/
theorem integrable_const_of_probability (C : ℝ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    MeasureTheory.Integrable (fun _ : Ω => C) μ := by
  haveI := hprob
  rw [MeasureTheory.integrable_const_iff]
  exact Or.inr inferInstance

/-- **The envelope expectation (constant random variable).** Over a probability measure,
the expectation of the constant real `(C : ℚ) : ℝ` is exactly `(C : ℝ)`. This is the
canonical instantiation of the rational envelope as a constant real; it is not a claim
about any stochastic-process variable. -/
theorem integral_const_rational (C : ℚ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ) :
    ∫ _ : Ω, ((C : ℚ) : ℝ) ∂μ = (C : ℝ) := by
  haveI := hprob
  rw [MeasureTheory.integral_const]
  simp

/-- **Main one-sided bridge (rational envelope domination, integrable form).** If
`X : Ω → ℝ` is integrable and `X ω ≤ C` for almost every `ω`, where `C : ℚ` is a rational
envelope, then the expectation of `X` is at most the real cast of `C`. No
rational-to-real instantiation of any descent datum is used: `C` enters only through its
canonical real cast as a constant bound. Measurability is implicit in integrability. -/
theorem integral_envelope_bound (X : Ω → ℝ) (C : ℚ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hXint : MeasureTheory.Integrable X μ)
    (hXle : ∀ᵐ ω ∂μ, X ω ≤ (C : ℝ)) :
    ∫ ω, X ω ∂μ ≤ (C : ℝ) := by
  have hconst : MeasureTheory.Integrable (fun _ : Ω => (C : ℝ)) μ :=
    integrable_const_of_probability (C := (C : ℝ)) μ hprob
  calc
    ∫ ω, X ω ∂μ ≤ ∫ _ : Ω, (C : ℝ) ∂μ :=
      MeasureTheory.integral_mono_ae hXint hconst hXle
    _ = (C : ℝ) := by
      rw [MeasureTheory.integral_const]
      simp

/-- **Measurability plus a.e. bounds gives integrability.** If `0 ≤ X` and `X ≤ C` almost
everywhere, then `X` is integrable over a probability measure. -/
theorem integrable_envelope_of_bounds (X : Ω → ℝ) (C : ℚ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ) (hXm : Measurable X)
    (hXnonneg : ∀ᵐ ω ∂μ, 0 ≤ X ω)
    (hXle : ∀ᵐ ω ∂μ, X ω ≤ (C : ℝ)) :
    MeasureTheory.Integrable X μ := by
  have hbound : ∀ᵐ ω ∂μ, ‖X ω‖ ≤ (C : ℝ) := by
    filter_upwards [hXnonneg, hXle] with ω h1 h2
    rw [Real.norm_of_nonneg h1]
    exact h2
  have hconst : MeasureTheory.Integrable (fun _ : Ω => (C : ℝ)) μ :=
    integrable_const_of_probability (C := (C : ℝ)) μ hprob
  exact MeasureTheory.Integrable.mono' hconst hXm.aestronglyMeasurable hbound

/-- **Domination bound with integrability derived from the bounds.** The version of
`integral_envelope_bound` whose only real-random-variable hypotheses are measurability and
the two a.e. bounds; integrability is derived in `integrable_envelope_of_bounds`. -/
theorem integral_envelope_bound_of_bounds (X : Ω → ℝ) (C : ℚ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ) (hXm : Measurable X)
    (hXnonneg : ∀ᵐ ω ∂μ, 0 ≤ X ω)
    (hXle : ∀ᵐ ω ∂μ, X ω ≤ (C : ℝ)) :
    ∫ ω, X ω ∂μ ≤ (C : ℝ) :=
  integral_envelope_bound X C μ hprob
    (integrable_envelope_of_bounds X C μ hprob hXm hXnonneg hXle) hXle

/-- **Equality case (conditional version hypothesis).** If `X` is a version of the
constant envelope, i.e. `X = C` almost everywhere, then its expectation is exactly the
real cast of the rational envelope. This is conditional: the version hypothesis is an
explicit instantiation assumption, not something derived here, and no stochastic-process
variable is asserted to satisfy it. -/
theorem integral_envelope_eq_of_ae_eq_const (X : Ω → ℝ) (C : ℚ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hX : X =ᵐ[μ] fun _ : Ω => (C : ℝ)) :
    ∫ ω, X ω ∂μ = (C : ℝ) := by
  haveI := hprob
  rw [MeasureTheory.integral_congr_ae hX]
  rw [MeasureTheory.integral_const]
  simp

end EnvelopeExpectation

section AverageBound

variable {Ω : Type*}

/-- **Discrete average bound.** If `T > 0` and every one of `T` real numbers is at most
the real cast of a rational envelope `C`, then their arithmetic mean is at most `(C : ℝ)`.
This is the finite analogue of the integral domination bound. -/
theorem rational_envelope_average_bound (T : ℕ) (hT : 0 < T) (X : ℕ → ℝ) (C : ℚ)
    (hX : ∀ t, X t ≤ (C : ℝ)) :
    (Finset.sum (Finset.range T) (fun t => X t)) / (T : ℝ) ≤ (C : ℝ) := by
  have hsum : Finset.sum (Finset.range T) (fun t => X t) ≤
      Finset.sum (Finset.range T) (fun _ : ℕ => (C : ℝ)) :=
    Finset.sum_le_sum (fun t _ => hX t)
  have hconst : Finset.sum (Finset.range T) (fun _ : ℕ => (C : ℝ)) = (T : ℝ) * (C : ℝ) := by
    rw [Finset.sum_const, Finset.card_range, nsmul_eq_mul]
  rw [hconst] at hsum
  calc
    (Finset.sum (Finset.range T) (fun t => X t)) / (T : ℝ) ≤
        ((T : ℝ) * (C : ℝ)) / (T : ℝ) :=
      div_le_div_of_nonneg_right hsum (le_of_lt (by exact_mod_cast hT))
    _ = (C : ℝ) := by
      have hTne : (T : ℝ) ≠ 0 := ne_of_gt (by exact_mod_cast hT)
      field_simp [hTne]

end AverageBound

section MeasureTheoreticVariance

variable {Ω : Type*} [MeasurableSpace Ω]
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-- **Rational envelope as variance parameter (telescope).** Given the explicit
measure-theoretic per-round integral inequality with variance parameter `(C : ℝ)`, the
rational envelope's real cast may be substituted for `σ2` in the existing telescope,
yielding `ημsc ∑_{t<T} A t ≤ A 0 - A T + T η² (C : ℝ)`. This is conditional on
`PerRoundIntegral`; the rational descent lemma is not used to derive it. -/
theorem rational_envelope_variance_telescope
    (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E) (η μsc : ℝ) (C : ℚ)
    (hper : PerRoundIntegral μ θstar θ η μsc (C : ℝ)) (T : ℕ) :
    η * μsc * Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t) ≤
      expectedDistSq μ θ θstar 0 - expectedDistSq μ θ θstar T +
        (T : ℝ) * η ^ 2 * (C : ℝ) :=
  telescope_per_round_integral μ θstar θ η μsc (C : ℝ) hper T

/-- **Rational envelope as variance parameter (mean rate).** Under the same explicit
`PerRoundIntegral` hypothesis and `T > 0`, `η > 0`, `μsc > 0`, the mean squared distance
is bounded by the initial distance plus the envelope-driven noise term
`η (C : ℝ) / μsc`. -/
theorem rational_envelope_variance_mean_rate
    (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E) (η μsc : ℝ) (C : ℚ)
    (hper : PerRoundIntegral μ θstar θ η μsc (C : ℝ)) (T : ℕ)
    (hT : 0 < (T : ℝ)) (hη : 0 < η) (hμsc : 0 < μsc) :
    (Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t)) / (T : ℝ) ≤
      expectedDistSq μ θ θstar 0 / ((T : ℝ) * η * μsc) + η * (C : ℝ) / μsc :=
  mean_distance_rate μ θstar θ η μsc (C : ℝ) hper T hT hη hμsc

/-- **Average expected squared distance bounded by the rational envelope.** If each
instantaneous squared distance `‖θ t - θstar‖²` is a.e. bounded by the real cast of the
rational envelope `C`, and each squared-distance random variable is measurable, then the
average over `t < T` of the expected squared distances `expectedDistSq μ θ θstar t` is at
most `(C : ℝ)`. This is the bridge from the rational envelope to the Theorem 6
measure-theoretic quantities: it needs measurability of the squared-distance random
variables and the a.e. pointwise bounds (integrability is derived), and then applies the
discrete average bound to the sequence `t ↦ expectedDistSq μ θ θstar t`. -/
theorem rational_envelope_average_expectedDistSq
    (μ : MeasureTheory.Measure Ω) (θstar : E) (θ : ℕ → Ω → E) (C : ℚ) (T : ℕ)
    (hT : 0 < T) (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hθm : ∀ t, Measurable (fun ω => ‖θ t ω - θstar‖ ^ 2))
    (h : ∀ t, ∀ᵐ ω ∂μ, ‖θ t ω - θstar‖ ^ 2 ≤ (C : ℝ)) :
    (Finset.sum (Finset.range T) (fun t => expectedDistSq μ θ θstar t)) / (T : ℝ) ≤ (C : ℝ) := by
  have hper : ∀ t, expectedDistSq μ θ θstar t ≤ (C : ℝ) := by
    intro t
    have hXm : Measurable (fun ω => ‖θ t ω - θstar‖ ^ 2) := hθm t
    have hnonneg : ∀ᵐ ω ∂μ, 0 ≤ ‖θ t ω - θstar‖ ^ 2 := by
      filter_upwards with ω
      exact sq_nonneg _
    have hint :=
      integrable_envelope_of_bounds (fun ω => ‖θ t ω - θstar‖ ^ 2) C μ hprob hXm hnonneg (h t)
    have hexpr : expectedDistSq μ θ θstar t = ∫ ω, ‖θ t ω - θstar‖ ^ 2 ∂μ := rfl
    rw [hexpr]
    exact integral_envelope_bound (fun ω => ‖θ t ω - θstar‖ ^ 2) C μ hprob hint (h t)
  exact rational_envelope_average_bound T hT (fun t => expectedDistSq μ θ θstar t) C hper

end MeasureTheoreticVariance

section ConcreteCorollary

variable {Ω : Type*} [MeasurableSpace Ω]

/-- **Concrete corollary (bounds route): the envelope `< 1/50` bounds every dominated
variable.** For the profile `K = 100`, `T = 1000`, `ζ = 1/10`, any measurable `X` with
`0 ≤ X` and `X ω ≤ envelope` almost everywhere has expectation strictly below `1/50`. -/
theorem rational_envelope_expectation_bound_concrete
    (X : Ω → ℝ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ) (hXm : Measurable X)
    (hXnonneg : ∀ᵐ ω ∂μ, 0 ≤ X ω)
    (hXle : ∀ᵐ ω ∂μ,
      X ω ≤ (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ))) :
    ∫ ω, X ω ∂μ < (1 / 50 : ℝ) := by
  have h := integral_envelope_bound_of_bounds X
    (convergence_envelope 100 1000 (1 / 10 : ℚ)) μ hprob hXm hXnonneg hXle
  have hlt : (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) < (1 / 50 : ℝ) :=
    rational_envelope_concrete_real_lt
  linarith

/-- **Concrete corollary (integrability route).** The same strict bound when `X` is given
as integrable and merely dominated above by the concrete envelope. -/
theorem rational_envelope_expectation_bound_concrete_of_integrable
    (X : Ω → ℝ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hXint : MeasureTheory.Integrable X μ)
    (hXle : ∀ᵐ ω ∂μ,
      X ω ≤ (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ))) :
    ∫ ω, X ω ∂μ < (1 / 50 : ℝ) := by
  have h := integral_envelope_bound X
    (convergence_envelope 100 1000 (1 / 10 : ℚ)) μ hprob hXint hXle
  have hlt : (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) < (1 / 50 : ℝ) :=
    rational_envelope_concrete_real_lt
  linarith

/-- **Concrete equality (conditional version hypothesis).** If `X` is a version of the
concrete rational envelope, its expectation is exactly that envelope (the version
hypothesis is the explicit instantiation; no measurability/integrability side condition
is needed for the equality, since Lean's Bochner integral is total), hence strictly below
`1/50`. -/
theorem integral_rational_envelope_concrete_eq_of_version
    (X : Ω → ℝ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hX : X =ᵐ[μ] fun _ : Ω =>
      (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ))) :
    ∫ ω, X ω ∂μ = (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) :=
  integral_envelope_eq_of_ae_eq_const X _ μ hprob hX

/-- **Concrete strict equality corollary.** Conditional on `X` being a version of the
concrete envelope, its expectation is exactly that envelope and is therefore strictly
below `1/50`. -/
theorem rational_envelope_concrete_expectation_lt_of_version
    (X : Ω → ℝ) (μ : MeasureTheory.Measure Ω)
    (hprob : MeasureTheory.IsProbabilityMeasure μ)
    (hX : X =ᵐ[μ] fun _ : Ω =>
      (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ))) :
    ∫ ω, X ω ∂μ < (1 / 50 : ℝ) := by
  have h := integral_rational_envelope_concrete_eq_of_version X μ hprob hX
  have hlt : (((convergence_envelope 100 1000 (1 / 10 : ℚ) : ℚ) : ℝ)) < (1 / 50 : ℝ) :=
    rational_envelope_concrete_real_lt
  linarith

end ConcreteCorollary

#print axioms rational_envelope_nonneg
#print axioms rational_envelope_real_nonneg
#print axioms rational_envelope_real_cast_eq
#print axioms rational_envelope_concrete_eq
#print axioms rational_envelope_concrete_lt
#print axioms rational_envelope_concrete_real_lt
#print axioms rational_envelope_concrete_real_eq
#print axioms integrable_const_of_probability
#print axioms integral_const_rational
#print axioms integral_envelope_bound
#print axioms integral_envelope_bound_of_bounds
#print axioms integrable_envelope_of_bounds
#print axioms integral_envelope_eq_of_ae_eq_const
#print axioms rational_envelope_average_bound
#print axioms rational_envelope_variance_telescope
#print axioms rational_envelope_variance_mean_rate
#print axioms rational_envelope_average_expectedDistSq
#print axioms rational_envelope_expectation_bound_concrete
#print axioms rational_envelope_expectation_bound_concrete_of_integrable
#print axioms integral_rational_envelope_concrete_eq_of_version
#print axioms rational_envelope_concrete_expectation_lt_of_version

end LeanFormalization
