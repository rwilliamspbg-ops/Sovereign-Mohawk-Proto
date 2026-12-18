import Mathlib
import LeanFormalization.Theorem6MeasureTheoreticConvergence
import LeanFormalization.PerStepSmoothnessBridge
import LeanFormalization.Theorem6StochasticBridge

/-!
# Rational `g²` zero-noise bridge for the descent step

This module targets the remaining arithmetic item of the Theorem 6 line: the `ℚ` descent
step `descentStep` of `LeanFormalization.Theorem6MeasureTheoreticConvergence` at two
*distinguishable* boundary cases.

* **Zero external noise** (`σ² = 0`): the step is the *uncorrected* shape `-η g²`.
* **Variance equal to the squared gradient** (`σ² = g²`): the step is the *corrected*
  smoothness shape `-η (1 - ηL/2) g²`, and at `L = 1` the corrected coefficient
  `-η (1 - η/2)` used by `PerStepSmoothnessBridge.smooth_one_step_corrected`.

The two shapes are **not** interchangeable. Their difference is exactly the correction
`(η²L/2) g² ≥ 0`; at `L = 1` it is `(η²/2) g²`. Hence, with `η > 0` and `g² ≠ 0`, the
zero-noise formula is false when `σ² = g²`, and the corrected formula is false when
`σ² = 0`; the two coincide only in the degenerate case `g² = 0`. The record's `η > 0`
hypothesis excludes the other degeneracy `η = 0`. These facts are stated and proved as
an iff, two negative controls, and a positive control below.

## Why this is `ℚ`-only

`DescentLemmaHypothesis.g2` is a rational standing for `E[‖∇f‖²]` in the arithmetic model.
A rational `g2` cannot be instantiated by a real `deriv f x`: there is no cast from an
arbitrary rational to a derivative, and the `ℝ` shadow of this bridge
(`PerStepSmoothnessBridge`) works directly with `deriv f x`. Accordingly this module proves
**only field identities in `ℚ`**; it does not build a stochastic process, an expectation,
or a derivative instantiation. The `ℝ` statements are not re-proved here.

## What is assumed, not derived

The only inputs are the existing structure and its hypotheses `0 < η`, `0 < L`, `0 ≤ σ²`,
`0 ≤ g²`, which the record carries. The zero-noise and corrected identities use only
`σ² = 0` or `σ² = g²` respectively; the nonnegativity hypotheses are needed for the
sign/control statements (`descentStep_zeroNoise_nonpos`), not for the algebraic identities.

## What is not claimed

* No claim that a real `deriv` equals a rational `g2`, and no claim about expectations.
* No claim that `descentStep` is the negative of a measure-theoretic decrease at `σ² = 0`
  or `σ² = g²`; that connection lives in the stochastic-aggregate module.
* This module builds standalone as
  `lake build LeanFormalization.RationalG2ZeroNoiseBridge`. The aggregator
  `LeanFormalization.lean` imports it in the current working tree (that import line is
  not part of this change), and the root build passes with it in place.

## Axiom hygiene

No `sorry`, no `admit`, no custom `axiom`. The declarations depend only on the standard
axioms (`propext`, `Classical.choice`, `Quot.sound`), as shown by `#print axioms`.
-/

namespace LeanFormalization

/-! ## The two shapes, as first-class `ℚ` expressions -/

/-- The **uncorrected (zero-noise) shape** `-η g²`: what `descentStep` reduces to when
the variance parameter is `0`. -/
def descentStep_zeroNoiseShape (h : DescentLemmaHypothesis) : ℚ :=
  -h.eta * h.g2

/-- The **corrected smoothness shape** `-η (1 - ηL/2) g²`: what `descentStep` reduces to
when the variance parameter equals the squared gradient `σ² = g²`. -/
def descentStep_correctedShape (h : DescentLemmaHypothesis) : ℚ :=
  -h.eta * (1 - h.eta * h.L / 2) * h.g2

/-! ## 1. Zero external noise: `σ² = 0` gives the uncorrected shape -/

variable (h : DescentLemmaHypothesis)

/-- With zero external noise (`h.sigma2 = 0`) the descent step equals the uncorrected
shape `-η g²`: the smoothness correction term `(η²L/2)σ²` vanishes, leaving only
`-η g²`. -/
theorem descentStep_zeroNoise_eq (hσ2 : h.sigma2 = 0) :
    descentStep h = descentStep_zeroNoiseShape h := by
  unfold descentStep descentStep_zeroNoiseShape
  rw [hσ2]
  ring

/-- The same statement in the fully explicit `-η g²` form, with no shape helper. -/
theorem descentStep_zeroNoise_shape (hσ2 : h.sigma2 = 0) :
    descentStep h = -h.eta * h.g2 := by
  rw [descentStep_zeroNoise_eq h hσ2]
  rfl

/-- The zero-noise step is nonpositive: it is the nonpositive multiple `-η g²` of
`g² ≥ 0` with `η > 0`. -/
theorem descentStep_zeroNoise_nonpos (hσ2 : h.sigma2 = 0) :
    descentStep h ≤ 0 := by
  have hηg2 : 0 ≤ h.eta * h.g2 :=
    mul_nonneg (le_of_lt h.h_eta_pos) h.h_g2_nonneg
  rw [descentStep_zeroNoise_shape h hσ2]
  linarith

/-- Under zero external noise the arithmetic decrease `-descentStep h` is exactly
`η g²`, with no correction term. -/
theorem descentStep_zeroNoise_neg (hσ2 : h.sigma2 = 0) :
    -descentStep h = h.eta * h.g2 := by
  rw [descentStep_zeroNoise_shape h hσ2]
  ring

/-! ## 2. Variance equal to the squared gradient: `σ² = g²` gives the corrected shape -/

/-- With `σ² = g²` the descent step equals the corrected smoothness shape
`-η (1 - ηL/2) g²` for any `L`. This is the `ℚ` arithmetic counterpart of
`PerStepSmoothnessBridge.smooth_one_step_corrected` / `descentStep_eq_corrected_coefficient`. -/
theorem descentStep_corrected_of_sigma2_eq_g2 (hg2 : h.sigma2 = h.g2) :
    descentStep h = descentStep_correctedShape h := by
  unfold descentStep_correctedShape
  rw [descentStep_eq_shape_of_eq_sigma2_g2 h hg2]
  ring

/-- **The `L = 1` specialization.** With `σ² = g²` and `L = 1` the step is
`-η (1 - η/2) g²`, i.e. the corrected coefficient `-η (1 - ηL/2)` at `L = 1`. -/
theorem descentStep_corrected_of_L1_sigma2_eq_g2 (hL : h.L = 1) (hg2 : h.sigma2 = h.g2) :
    descentStep h = -h.eta * (1 - h.eta / 2) * h.g2 := by
  rw [descentStep_corrected_of_sigma2_eq_g2 h hg2]
  unfold descentStep_correctedShape
  rw [hL]
  ring

/-- Cross-check: the general-`L` corrected statement has exactly the form of
`PerStepSmoothnessBridge.descentStep_eq_corrected_coefficient`. -/
theorem descentStep_corrected_matches_perStep (hg2 : h.sigma2 = h.g2) :
    descentStep h = -h.eta * (1 - h.eta * h.L / 2) * h.g2 :=
  descentStep_eq_corrected_coefficient h hg2

/-! ## 3. The distinction: the gap between the two shapes -/

/-- The gap between the corrected and zero-noise shapes is the smoothness correction
`(η²L/2) g²`, nonnegative when `L ≥ 0` and `g² ≥ 0`. -/
theorem correctedShape_sub_zeroNoiseShape :
    descentStep_correctedShape h - descentStep_zeroNoiseShape h =
      (h.eta ^ 2 * h.L / 2) * h.g2 := by
  unfold descentStep_correctedShape descentStep_zeroNoiseShape
  ring

/-- At `L = 1` the gap is exactly `(η²/2) g²`. -/
theorem correctedShape_sub_zeroNoiseShape_of_L1 (hL : h.L = 1) :
    descentStep_correctedShape h - descentStep_zeroNoiseShape h =
      (h.eta ^ 2 / 2) * h.g2 := by
  rw [correctedShape_sub_zeroNoiseShape h, hL]
  ring

/-- The gap is nonnegative for the record's data (`L > 0`, `g² ≥ 0`). -/
theorem correctedShape_sub_zeroNoiseShape_nonneg (hL : 0 ≤ h.L) :
    0 ≤ descentStep_correctedShape h - descentStep_zeroNoiseShape h := by
  rw [correctedShape_sub_zeroNoiseShape h]
  exact mul_nonneg
    (div_nonneg (mul_nonneg (sq_nonneg h.eta) hL) (by norm_num))
    h.h_g2_nonneg

/-- At `L = 1` and `σ² = 0`, the zero-noise and corrected shapes coincide exactly when
`g² = 0`. This is the sharp statement that the two boundary shapes are distinct for
`g² ≠ 0`. -/
theorem zeroNoise_eq_corrected_iff_of_L1_sigma2_zero (hL : h.L = 1) (hσ2 : h.sigma2 = 0) :
    descentStep h = descentStep_correctedShape h ↔ h.g2 = 0 := by
  have hgap := correctedShape_sub_zeroNoiseShape_of_L1 h hL
  have hη : h.eta ≠ 0 := ne_of_gt h.h_eta_pos
  have hden : (h.eta ^ 2 / 2) ≠ 0 := by
    apply div_ne_zero
    · exact pow_ne_zero 2 hη
    · norm_num
  constructor
  · intro heq
    have hsub : descentStep_correctedShape h - descentStep h = 0 :=
      sub_eq_zero.mpr heq.symm
    have h1 : descentStep h = descentStep_zeroNoiseShape h :=
      descentStep_zeroNoise_eq h hσ2
    rw [h1, hgap] at hsub
    exact (mul_eq_zero.mp hsub).resolve_left hden
  · intro hg2
    rw [descentStep_zeroNoise_eq h hσ2]
    unfold descentStep_zeroNoiseShape descentStep_correctedShape
    rw [hg2]
    ring

/-- **Negative control (zero-noise scenario).** With `σ² = 0` and `g² ≠ 0`, the corrected
formula `-η (1 - η/2) g²` is false: it differs from the true step by `(η²/2) g²`. -/
theorem zeroNoise_shape_ne_correctedShape_of_g2_ne_zero
    (hL : h.L = 1) (hσ2 : h.sigma2 = 0) (hg2ne : h.g2 ≠ 0) :
    descentStep h ≠ descentStep_correctedShape h := by
  have hiff := zeroNoise_eq_corrected_iff_of_L1_sigma2_zero h hL hσ2
  exact fun heq => hg2ne (hiff.mp heq)

/-- **Negative control (`σ² = g²` scenario).** With `σ² = g² ≠ 0`, the uncorrected
zero-noise shape `-η g²` is false: it differs from the true step by the correction. -/
theorem correctedShape_ne_zeroNoiseShape_of_g2_ne_zero
    (hL : h.L = 1) (hg2 : h.sigma2 = h.g2) (hg2ne : h.g2 ≠ 0) :
    descentStep h ≠ descentStep_zeroNoiseShape h := by
  have hstep : descentStep h = descentStep_correctedShape h :=
    descentStep_corrected_of_sigma2_eq_g2 h hg2
  have hgap := correctedShape_sub_zeroNoiseShape_of_L1 h hL
  have hη : h.eta ≠ 0 := ne_of_gt h.h_eta_pos
  have hden : (h.eta ^ 2 / 2) ≠ 0 := by
    apply div_ne_zero
    · exact pow_ne_zero 2 hη
    · norm_num
  have hcorr : (h.eta ^ 2 / 2) * h.g2 ≠ 0 := by
    exact mul_ne_zero hden hg2ne
  intro heq
  have hsub : descentStep_correctedShape h - descentStep_zeroNoiseShape h = 0 := by
    rw [← hstep, heq]
    ring
  rw [hgap] at hsub
  exact hcorr hsub

/-- **Positive control (degenerate gradient).** When `g² = 0` the two shapes coincide
(`0 = 0`), so the corrected and zero-noise formulas agree in the only case available
under the record's `η > 0` hypothesis. -/
theorem zeroNoise_eq_correctedShape_of_g2_zero
    (hL : h.L = 1) (hσ2 : h.sigma2 = 0) (hg2 : h.g2 = 0) :
    descentStep h = descentStep_correctedShape h :=
  (zeroNoise_eq_corrected_iff_of_L1_sigma2_zero h hL hσ2).mpr hg2

/-! ## 4. Bookkeeping: the decrease identity in the zero-noise case -/

/-- Under zero external noise, the arithmetic decrease `-descentStep h` is the negated
corrected shape plus the correction `(η²L/2) g²`; this is the parent's
`arithmeticDecrease_eq_correctedDecrease_add_correction` with `correctedDecrease h`
specialized to `-descentStep_correctedShape h` because `σ² = 0`. -/
theorem arithmeticDecrease_zeroNoise_eq_correctedShapeAddCorrection (hσ2 : h.sigma2 = 0) :
    -descentStep h = -descentStep_correctedShape h +
      (h.eta ^ 2 * h.L / 2) * h.g2 := by
  have h1 := arithmeticDecrease_eq_correctedDecrease_add_correction h
  have h2 : correctedDecrease h = -descentStep_correctedShape h := by
    unfold correctedDecrease descentStep_correctedShape
    rw [hσ2]
    ring
  calc
    -descentStep h = arithmeticDecrease h := rfl
    _ = correctedDecrease h + (h.eta ^ 2 * h.L / 2) * h.g2 := h1
    _ = -descentStep_correctedShape h +
          (h.eta ^ 2 * h.L / 2) * h.g2 := by rw [h2]

/-- The same bookkeeping at `L = 1`, where the correction is `(η²/2) g²`. -/
theorem arithmeticDecrease_zeroNoise_L1_eq_correctedShapeAddCorrection
    (hL : h.L = 1) (hσ2 : h.sigma2 = 0) :
    -descentStep h = -descentStep_correctedShape h + (h.eta ^ 2 / 2) * h.g2 := by
  rw [arithmeticDecrease_zeroNoise_eq_correctedShapeAddCorrection h hσ2]
  unfold descentStep_correctedShape
  rw [hL]
  ring

end LeanFormalization
