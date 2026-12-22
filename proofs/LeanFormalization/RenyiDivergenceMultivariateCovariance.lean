import Mathlib
import LeanFormalization.RenyiDivergenceMultivariate

/-!
# The multivariate Gaussian quadratic-form integral (affine change of variables)

`RenyiDivergenceMultivariate.lean` proves the **diagonal** Rényi divergence by
Fubini, and its docstring records that the correlated case "still needs the item-1
density and a packaged general-quadratic-form Gaussian integral". This module
supplies the second half — the packaged integral — and, in the P1.1 extension
below, the `Matrix.PosDef`-explicit density, its `B*B` link, normalization, and
a singular-covariance negative control.

## What is proved

* `gaussian_integral_half_sq_1d` — the one-dimensional normalizing integral
  `∫ exp(-x²/2) dx = √(2π)`, taken from Mathlib's
  `GaussianFourier.integral_rexp_neg_mul_sq_norm`.
* `gaussian_integral_isotropic_sum` — the **isotropic** `n`-dimensional integral
  on `ι → ℝ`,
  `∫ exp(-½ ∑ᵢ xᵢ²) dx = (2π)^(card ι / 2)`.
  This is the `n`-variable Fubini factorisation of the one-dimensional result,
  the same route the diagonal Rényi theorem uses.
* `gaussian_quadratic_integral_matrix` — the **change-of-variables** step: for an
  invertible matrix `B`,
  `∫ exp(-½ ∑ᵢ ((B *ᵥ x)ᵢ)²) dx = (2π)^(card ι / 2) / |det B|`.
  The tool is `Real.map_matrix_volume_pi_eq_smul_volume_pi`, which rescales
  Lebesgue measure on `ι → ℝ` by `|det M|⁻¹`.
* `integral_gaussian_density_covariance` — the immediate corollary that the
  normalized density integrates to `1`.
* `mvGaussianDensity S hS x` — the centred multivariate Gaussian density with
  covariance `S`, written against `S⁻¹` and `S.det`, with `Matrix.PosDef S` as
  an explicit hypothesis. `mvGaussianDensityB B x` is the `B`-form whose
  integral is the packaged integral, and `mvGaussianDensitySq B x` is the
  literal `B*B` form.
* `quadraticForm_inv_mul_eq_sq` — for invertible Hermitian `B`,
  `xᵀ (B*B)⁻¹ x = ∑ i, ((B⁻¹ *ᵥ x) i)^2`.
* `posDef_mul_mul` / `det_inv_ne_zero` — `B*B` is positive definite for
  invertible Hermitian `B`, and an invertible matrix has nonzero inverse determinant.
* `mvGaussianDensity_eq_mul_mul` / `mvGaussianDensity_eq_of_mul_mul` — the link
  `mvGaussianDensity (B*B) ... = mvGaussianDensityB (B⁻¹)`; this is the
  `Σ = B*B` instantiation used for normalization.
* `mvGaussianDensity_integrates_to_one_of_mul_mul` — normalization at an explicit
  `B*B` factorization, reusing `integral_gaussian_density_covariance (B⁻¹)`.
* `mvGaussianDensity_diagonal_normalization` — diagonal specialisation
  `S = diagonal (σ²)` with `B = diagonal σ`.
* `mvGaussianDensityNaive` / `mvGaussianDensityNaive_zero` /
  `integral_mvGaussianDensityNaive_zero` / `not_posDef_zero` /
  `not_probability_density_zero` — negative control at the zero matrix.
* `mvGaussianDensityWithMean S hS mu x` — the shifted (non-centred) Gaussian
  density, defined as the centred density composed with `x ↦ x - mu`, with
  `Matrix.PosDef S` an explicit hypothesis. `mvGaussianDensityWithMean_eq_centred`
  is the translation lemma, `integral_comp_sub_right_volume` /
  `integral_mvGaussianDensityWithMean_eq` prove translation invariance of the
  integral, and `mvGaussianDensityWithMean_integrates_to_one_of_mul_mul` gives
  normalisation of the shifted density.
* `mvGaussianDensityWithMean_diagonal_eq_prodDensityM` — diagonal specialisation:
  at `S = diagonal (σ²)` the shifted density is the product of the scalar shifted
  Gaussians. `gaussianRDPMeasure_diagonal_shifted` and
  `gaussianRDPMeasure_diagonal_recovered` recover `gaussianRDPMeasure_diagonal`
  from it, reusing the scalar `gaussianRDP_integral`.
* Correlated (non-diagonal) Rényi divergence under an explicit `S = B*B`
  factorization with `B` invertible Hermitian — `quadraticForm_shift_eq`,
  `mvGaussianDensityWithMean_ratio_shift`,
  `gaussianRDP_integral_correlated_of_mul_mul`,
  `gaussianRDPMeasure_correlated_of_mul_mul` and
  `gaussianRDPMeasure_correlated_mulMul`. These are collected in the section at
  the end of the file.
* The same correlated result for an **arbitrary** `Matrix.PosDef S`, with no
  supplied `B`: `posDef_sqrt_mul_self` exhibits `B = CFC.sqrt S` (via
  `ContinuousFunctionalCalculus.sq_sqrt`), and
  `gaussianRDPMeasure_correlated_of_posDef` /
  `gaussianRDP_integral_correlated_of_posDef` instantiate the `B*B` theorems at
  it. The same square root supplies the general normalisation
  `mvGaussianDensity_integrates_to_one_of_posDef` and
  `mvGaussianDensityWithMean_integrates_to_one_of_posDef`.
* `integral_mul_mvGaussianDensityWithMean` /
  `integral_mvGaussianDensityWithMean_component` /
  `integral_mvGaussianDensityWithMean` — the shifted-mean first moment
  `∫ x, N(mu,S)(x) * x dx = mu`, in scalar inner-product, component and vector
  form. It is proved by the translation `x = y + mu` from the centred mean-zero
  lemma `integral_dotProduct_mul_mvGaussianDensity` and the normalisation
  `mvGaussianDensity_integrates_to_one_of_posDef`, using
  `integral_comp_sub_right_volume` for translation invariance.

* `integral_mul_log_mul_div_shifted` / `gaussianRDPMeasureKL_of_posDef_shift` —
  the shifted-mean KL identity `KL(N(mu,S) ‖ N(0,S)) = 1/2 * muᵀS⁻¹mu`, obtained
  from the negated log-ratio, the shifted first moment
  `integral_mul_mvGaussianDensityWithMean` and the shifted normalisation, mirroring
  the centred identity `integral_mul_log_mul_div_centred`.

Together these are exactly the missing infrastructure named in
`docs/MAJOR_WIN_PLAN.md` A.3 and the P1.1 density/link/normalization: the
`det` change-of-variables layer, the packaged quadratic-form Gaussian integral,
the `Matrix.PosDef`-explicit density, and its `B*B` normalization.

## Scope, stated openly

* The quadratic form is written as `∑ᵢ ((B *ᵥ x)ᵢ)²`, i.e. the Gram matrix
  `Q = Bᵀ * B`. The rearrangement into `x ⬝ᵥ Q *ᵥ x` is carried out only in the
  `B⁻¹` form, via `quadraticForm_shift_eq` (built on `dotProduct_mulVec_smul`
  and `quadraticForm_sub_eq`); the correlated Rényi divergence is proved for an
  explicit factorization `S = B*B` with `B` invertible Hermitian, and for an
  arbitrary `Matrix.PosDef S` via the continuous-functional-calculus square
  root in the final section.
* The `B*B` link is proved for invertible Hermitian `B`; the general
  `Matrix.PosDef S` case follows by taking `B = CFC.sqrt S`, because
  `ContinuousFunctionalCalculus.sq_sqrt` *does* exist in this build and gives
  `CFC.sqrt S ^ 2 = S` from `0 ≤ S`, while `CFC.sqrt_nonneg` supplies the
  nonnegativity. There is no `Matrix.PosDef.sqrt` or `Matrix.PosSemidef.sqrt`
  *declaration* here, but that is not needed. The matrix order instance is
  scoped (`open scoped MatrixOrder`), which is why the helper lemmas of the
  general section open it locally.
  `Matrix.PosSemidef.det_sqrt` (`(CFC.sqrt S).det = RCLike.sqrt S.det`) is
  stateable in this build, but its right-hand side is the `RCLike.sqrt` square
  root (routed through `ℂ`) rather than `Real.sqrt`, so invertibility of the
  square root below is proved from `det (B * B) = det B * det B` instead.
* No Radon–Nikodym derivative or `Measure.withDensity` presentation of the
  `n`-dimensional Gaussian exists in this Mathlib; only the 1-D
  `rnDeriv_gaussianReal` does. This module therefore works with integrals of
  densities against Lebesgue measure directly.
-/

namespace LeanFormalization

open MeasureTheory
open scoped RealInnerProductSpace Matrix

variable {ι : Type*} [Fintype ι] [DecidableEq ι]

/-- The one-dimensional normalizing integral `∫ exp(-x²/2) dx = √(2π)`, from
    Mathlib's isotropic real Gaussian integral specialised to `ℝ`. -/
theorem gaussian_integral_half_sq_1d :
    ∫ x : ℝ, Real.exp (-(1 / 2) * x ^ 2) = Real.sqrt (2 * Real.pi) := by
  rw [show (∫ x : ℝ, Real.exp (-(1 / 2) * x ^ 2))
      = ∫ v : ℝ, Real.exp (-(1 / 2) * ‖v‖ ^ 2) from by
        congr 1
        ext x
        rw [Real.norm_eq_abs, sq_abs]]
  rw [GaussianFourier.integral_rexp_neg_mul_sq_norm (V := ℝ) (b := (1 / 2 : ℝ))
    (by norm_num)]
  rw [show Real.pi / (1 / 2) = 2 * Real.pi by ring]
  rw [Real.sqrt_eq_rpow, show Module.finrank ℝ ℝ = 1 from Module.finrank_self ℝ]
  norm_num

/-- **Isotropic `n`-dimensional Gaussian integral on `ι → ℝ`:**

    `∫ exp(-½ ∑ᵢ xᵢ²) dx = (2π)^(card ι / 2)`.

    Proof: the integrand factors over the coordinates (`Finset.mul_sum` plus
    `Real.exp_sum`), then `MeasureTheory.integral_fintype_prod_volume_eq_prod`
    turns the joint integral into a product of the one-dimensional
    `gaussian_integral_half_sq_1d`. -/
theorem gaussian_integral_isotropic_sum :
    ∫ (x : ι → ℝ), Real.exp (-(1 / 2) * ∑ i, (x i) ^ 2)
      = (2 * Real.pi) ^ (((Fintype.card ι : ℕ) : ℝ) / 2) := by
  rw [show (fun x : ι → ℝ => Real.exp (-(1 / 2) * ∑ i, (x i) ^ 2))
      = (fun x : ι → ℝ => ∏ i, Real.exp (-(1 / 2) * (x i) ^ 2)) from by
    funext x
    rw [Finset.mul_sum, Real.exp_sum]]
  rw [MeasureTheory.integral_fintype_prod_volume_eq_prod
        (E := fun _ : ι => ℝ)
        (f := fun i (x : ℝ) => Real.exp (-(1 / 2) * x ^ 2))]
  rw [Finset.prod_congr rfl (fun i _ => gaussian_integral_half_sq_1d)]
  rw [Finset.prod_const, Real.sqrt_eq_rpow]
  rw [← Real.rpow_natCast, ← Real.rpow_mul (by positivity)]
  congr 1
  rw [Finset.card_univ]
  ring

/-- **Quadratic-form Gaussian integral under an invertible linear map.** For an
    invertible `B : Matrix ι ι ℝ`,

    `∫ exp(-½ ∑ᵢ ((B *ᵥ x)ᵢ)²) dx = (2π)^(card ι / 2) / |det B|`.

    This is the affine change of variables: `Real.map_matrix_volume_pi_eq_smul_volume_pi`
    gives `map (toLin' B) volume = |det B|⁻¹ • volume`, and the resulting
    isotropic integral is `gaussian_integral_isotropic_sum`.

    Written with `Q = Bᵀ * B`, the exponent is `-½ x ⬝ᵥ Q *ᵥ x`; the
    rearrangement is routine finite-sum algebra and is not carried out here. -/
theorem gaussian_quadratic_integral_matrix (B : Matrix ι ι ℝ) (hB : B.det ≠ 0) :
    ∫ (x : ι → ℝ), Real.exp (-(1 / 2) * ∑ i, (Matrix.mulVec B x) i ^ 2)
      = (2 * Real.pi) ^ (((Fintype.card ι : ℕ) : ℝ) / 2) / |B.det| := by
  have hmap : Measure.map (⇑(Matrix.toLin' B)) (volume : Measure (ι → ℝ))
      = ENNReal.ofReal |B.det⁻¹| • (volume : Measure (ι → ℝ)) :=
    Real.map_matrix_volume_pi_eq_smul_volume_pi hB
  have hmeas : AEStronglyMeasurable (⇑(Matrix.toLin' B))
      (volume : Measure (ι → ℝ)) := by
    fun_prop
  have hgmeas : AEStronglyMeasurable
      (fun y : ι → ℝ => Real.exp (-(1 / 2) * ∑ i, (y i) ^ 2))
      (Measure.map (⇑(Matrix.toLin' B)) (volume : Measure (ι → ℝ))) :=
    (by fun_prop :
      Continuous (fun y : ι → ℝ => Real.exp (-(1 / 2) * ∑ i, (y i) ^ 2))).aestronglyMeasurable
  rw [show (fun x : ι → ℝ => Real.exp (-(1 / 2) * ∑ i, (Matrix.mulVec B x) i ^ 2))
      = (fun x : ι → ℝ =>
          Real.exp (-(1 / 2) * ∑ i, ((⇑(Matrix.toLin' B)) x) i ^ 2)) from by
    funext x
    rw [Matrix.toLin'_apply]]
  rw [← MeasureTheory.integral_map (φ := ⇑(Matrix.toLin' B)) hmeas.aemeasurable hgmeas]
  rw [hmap, MeasureTheory.integral_smul_measure, ENNReal.toReal_ofReal (abs_nonneg _)]
  rw [gaussian_integral_isotropic_sum, smul_eq_mul, div_eq_mul_inv, abs_inv]
  ring

/-- **The normalized density integrates to one.** Corollary of
    `gaussian_quadratic_integral_matrix`: the function
    `x ↦ |det B| / (2π)^(card ι / 2) * exp(-½ ∑ᵢ ((B *ᵥ x)ᵢ)²)`
    is a probability density on `ι → ℝ` with respect to Lebesgue measure. -/
theorem integral_gaussian_density_covariance (B : Matrix ι ι ℝ) (hB : B.det ≠ 0) :
    ∫ (x : ι → ℝ),
      (|B.det| / (2 * Real.pi) ^ (((Fintype.card ι : ℕ) : ℝ) / 2))
        * Real.exp (-(1 / 2) * ∑ i, (Matrix.mulVec B x) i ^ 2) = 1 := by
  rw [MeasureTheory.integral_const_mul, gaussian_quadratic_integral_matrix B hB]
  field_simp

/-!
## Correlated multivariate Gaussian density (P1.1)

`mvGaussianDensity S hS x` is the centred density of `N(0, S)` on `ι → ℝ`,
written against `S⁻¹` and `S.det`, with `Matrix.PosDef S` as an explicit
hypothesis (not an opaque or unfolded predicate). `mvGaussianDensityB B x` is
the `B`-form whose integral is the packaged matrix integral
`integral_gaussian_density_covariance`, and `mvGaussianDensitySq B x` is the
literal `B*B` form.

The link `mvGaussianDensity_eq_mul_mul` says that at `S = B*B` with `B`
invertible Hermitian the general density is the `B⁻¹`-form; its proof uses
`quadraticForm_inv_mul_eq_sq` (`xᵀ (B*B)⁻¹ x = ∑ i, ((B⁻¹ *ᵥ x) i)^2`) and
`Real.sqrt (det (B*B)) = |det B|`. Normalization
`mvGaussianDensity_integrates_to_one_of_mul_mul` then reuses
`integral_gaussian_density_covariance (B⁻¹)`.

The diagonal specialisation `mvGaussianDensity_diagonal_normalization` takes
`S = diagonal (σ²)` with `B = diagonal σ`. The negative control shows that at
the zero matrix — singular, and not `Matrix.PosDef` — the un-hypothesised
formula is identically zero and integrates to `0 ≠ 1`.

**Limits.** The normalization for a general `Matrix.PosDef S` *without* a supplied `B` with `S = B*B` **is** proved (PR #543), via `B := CFC.sqrt S` and `CFC.sq_sqrt` (`CFC.sqrt a ^ 2 = a` for `0 ≤ a`); `posDef_sqrt_mul_self`, `posDef_sqrt_isHermitian` and `posDef_sqrt_det_ne_zero` give the square root, and `mvGaussianDensity_integrates_to_one_of_posDef` / `mvGaussianDensityWithMean_integrates_to_one_of_posDef` are the corresponding normalisations. The diagonal Rényi theorem is exactly recovered as `gaussianRDPMeasure_diagonal_recovered`, and the correlated divergence `D_α = (α/2) μᵀS⁻¹μ` is proved unconditionally for any `Matrix.PosDef S` as `gaussianRDPMeasure_correlated_of_posDef`. What remains is the `α ≠ 1` side condition, which is **necessary, not incidental**: at `α = 1` the existing `RenyiDivergenceMeasure` has prefactor `1/(α−1) = 0` under Lean's total division while the integral is `1`, so the left side is `0` and the right side `½·μᵀS⁻¹μ` is strictly positive for `μ ≠ 0` -- `gaussianRDPMeasure_correlated_of_posDef_alpha_one_refuted` proves the equality false there and `gaussianRDPMeasure_correlated_of_posDef_alpha_one` records the value `0`. The correct `α = 1` statement is the limit: `gaussianRDPMeasure_correlated_of_posDef_tendsto_alpha_one` shows the divergence tends to `½·μᵀS⁻¹μ` as `α → 1` with `α ≠ 1` (on `nhdsWithin 1 {1}ᶜ`; at `𝓝 1` it would be false, the function having a removable discontinuity). A genuine KL special case at `α = 1` would require changing `RenyiDivergenceMeasure` itself, which is deliberately out of scope here.
-/

/-- The centred multivariate Gaussian density with covariance `S`, written
    against `S⁻¹` and `S.det`. The hypothesis `hS : Matrix.PosDef S` is an
    explicit argument; it records that `S` is a valid covariance and that
    `S.det > 0`. -/
noncomputable def mvGaussianDensity (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (x : ι → ℝ) : ℝ :=
  let _hdet_pos : 0 < S.det := Matrix.PosDef.det_pos hS
  (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det)
    * Real.exp (-(1 / 2) * (x ⬝ᵥ S⁻¹ *ᵥ x))

/-- The `B`-form of the Gaussian density: the integrand of
    `integral_gaussian_density_covariance`, i.e. covariance `(B*B)⁻¹` in the
    `B*x` parameterisation. -/
noncomputable def mvGaussianDensityB (B : Matrix ι ι ℝ) (x : ι → ℝ) : ℝ :=
  (|B.det| / (2 * Real.pi) ^ ((Fintype.card ι : ℝ) / 2))
    * Real.exp (-(1 / 2) * ∑ i, (Matrix.mulVec B x) i ^ 2)

/-- The literal `B*B` form: covariance `B*B`, exponent
    `-½ xᵀ (B*B)⁻¹ x`, prefactor `1 / sqrt (det (B*B))`. -/
noncomputable def mvGaussianDensitySq (B : Matrix ι ι ℝ) (x : ι → ℝ) : ℝ :=
  (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt ((B * B).det)
    * Real.exp (-(1 / 2) * (x ⬝ᵥ (B * B)⁻¹ *ᵥ x))

/-- Quadratic-form identity for invertible Hermitian `B`:
    `xᵀ (B*B)⁻¹ x = ∑ i, ((B⁻¹ *ᵥ x) i)^2 = ‖B⁻¹x‖²`.

    Proof: `(B*B)⁻¹ = B⁻¹ * B⁻¹` (`Matrix.mul_inv_rev`), and `B⁻¹` is
    Hermitian (`Matrix.IsHermitian.inv`), so the form is the squared norm of
    `B⁻¹x`. -/
theorem quadraticForm_inv_mul_eq_sq (B : Matrix ι ι ℝ) (hB : B.IsHermitian)
    (x : ι → ℝ) :
    x ⬝ᵥ (B * B)⁻¹ *ᵥ x = ∑ i, ((B⁻¹ *ᵥ x) i) ^ 2 := by
  have hinv : (B * B)⁻¹ = B⁻¹ * B⁻¹ := Matrix.mul_inv_rev B B
  have hBinv : (B⁻¹).IsHermitian := hB.inv
  have hvec : Matrix.vecMul x B⁻¹ = B⁻¹ *ᵥ x := by
    rw [show Matrix.vecMul x B⁻¹ = Matrix.vecMul x (B⁻¹)ᴴ by rw [hBinv.eq]]
    rw [Matrix.vecMul_conjTranspose]
    simp
  rw [hinv]
  calc x ⬝ᵥ (B⁻¹ * B⁻¹) *ᵥ x
      = x ⬝ᵥ B⁻¹ *ᵥ (B⁻¹ *ᵥ x) := by
        rw [← Matrix.mulVec_mulVec]
    _ = (B⁻¹ *ᵥ x) ⬝ᵥ (B⁻¹ *ᵥ x) := by
        rw [Matrix.dotProduct_mulVec, hvec]
    _ = ∑ i, ((B⁻¹ *ᵥ x) i) ^ 2 := by
        rw [show (B⁻¹ *ᵥ x) ⬝ᵥ (B⁻¹ *ᵥ x)
            = ∑ i, (B⁻¹ *ᵥ x) i * (B⁻¹ *ᵥ x) i from rfl]
        apply Finset.sum_congr rfl
        intro i _
        rw [pow_two]

/-- `B*B` is positive definite when `B` is invertible and Hermitian. -/
theorem posDef_mul_mul (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0)
    (hBherm : B.IsHermitian) : (B * B).PosDef := by
  have hunit : IsUnit B.det := isUnit_iff_ne_zero.mpr hBdet
  haveI : Invertible B := Matrix.invertibleOfIsUnitDet B hunit
  have h := Matrix.PosDef.mul_conjTranspose_self B (Matrix.vecMul_injective_of_invertible B)
  rwa [hBherm.eq] at h

/-- The inverse of an invertible matrix has nonzero determinant. -/
theorem det_inv_ne_zero (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) : (B⁻¹).det ≠ 0 := by
  have hunit : IsUnit B.det := isUnit_iff_ne_zero.mpr hBdet
  have hunitBinv : IsUnit (B⁻¹).det := Matrix.isUnit_nonsing_inv_det B hunit
  exact isUnit_iff_ne_zero.mp hunitBinv

/-- Link at `S = B*B` with the canonical positive-definiteness proof:
    for invertible Hermitian `B`, the general density is the `B⁻¹`-form. -/
theorem mvGaussianDensity_eq_mul_mul (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0)
    (hBherm : B.IsHermitian) (x : ι → ℝ) :
    mvGaussianDensity (B * B) (posDef_mul_mul B hBdet hBherm) x
      = mvGaussianDensityB (B⁻¹) x := by
  have hquad : x ⬝ᵥ (B * B)⁻¹ *ᵥ x = ∑ i, ((B⁻¹ *ᵥ x) i) ^ 2 :=
    quadraticForm_inv_mul_eq_sq B hBherm x
  have hdetmul : (B * B).det = B.det * B.det := by rw [Matrix.det_mul]
  have hsqrt : Real.sqrt ((B * B).det) = |B.det| := by
    rw [hdetmul]
    simpa [pow_two] using Real.sqrt_sq_eq_abs B.det
  have hunit : IsUnit B.det := isUnit_iff_ne_zero.mpr hBdet
  haveI : Invertible B := Matrix.invertibleOfIsUnitDet B hunit
  have hBinvdet_eq : (B⁻¹).det = (B.det)⁻¹ := by
    rw [Matrix.det_nonsing_inv, Ring.inverse_eq_inv]
  have habs : |(B⁻¹).det| = |B.det|⁻¹ := by rw [hBinvdet_eq, abs_inv]
  unfold mvGaussianDensity mvGaussianDensityB
  rw [hquad, hsqrt, habs]
  have hrpow : (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2))
      = ((2 * Real.pi) ^ ((Fintype.card ι : ℝ) / 2))⁻¹ :=
    Real.rpow_neg (by positivity : (0 : ℝ) ≤ 2 * Real.pi) ((Fintype.card ι : ℝ) / 2)
  rw [hrpow]
  field_simp

/-- Link at a general `S` with an explicit `B*B` factorization:
    `mvGaussianDensity S hS = mvGaussianDensityB (B⁻¹)` when `S = B*B`,
    `B` is invertible and Hermitian, and `hS : Matrix.PosDef S`. -/
theorem mvGaussianDensity_eq_of_mul_mul (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (hfact : S = B * B) (x : ι → ℝ) :
    mvGaussianDensity S hS x = mvGaussianDensityB (B⁻¹) x := by
  subst S
  exact mvGaussianDensity_eq_mul_mul B hBdet hBherm x

/-- The `B*B` form agrees with the `B⁻¹`-form for invertible Hermitian `B`. -/
theorem mvGaussianDensitySq_eq (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0)
    (hBherm : B.IsHermitian) (x : ι → ℝ) :
    mvGaussianDensitySq B x = mvGaussianDensityB (B⁻¹) x := by
  rw [show mvGaussianDensitySq B x
        = mvGaussianDensity (B * B) (posDef_mul_mul B hBdet hBherm) x from rfl]
  exact mvGaussianDensity_eq_mul_mul B hBdet hBherm x

/-- Nonnegativity of the centred Gaussian density. -/
theorem mvGaussianDensity_nonneg (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (x : ι → ℝ) : 0 ≤ mvGaussianDensity S hS x := by
  unfold mvGaussianDensity
  apply mul_nonneg
  · apply div_nonneg
    · positivity
    · exact Real.sqrt_nonneg _
  · exact Real.exp_nonneg _

/-- **Normalization at an explicit `B*B` factorization.** If `S = B*B` with
    `B` invertible and Hermitian, then the general density integrates to `1`:
    the link rewrites it as `mvGaussianDensityB (B⁻¹)`, and
    `integral_gaussian_density_covariance (B⁻¹)` evaluates that integral.
    The determinant prefactor also matches the CFC square root via
    `Matrix.PosSemidef.det_sqrt`, i.e. `(CFC.sqrt S).det = RCLike.sqrt S.det`;
    that equality is recorded here rather than postulated as a separate
    declaration because this build cannot synthesize the matrix order instance
    for `CFC.sqrt`.
    The general `Matrix.PosDef` case does not need this workaround:
    `mvGaussianDensity_integrates_to_one_of_posDef` below takes
    `B := CFC.sqrt S`. -/
theorem mvGaussianDensity_integrates_to_one_of_mul_mul
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (hfact : S = B * B) :
    ∫ x, mvGaussianDensity S hS x = 1 := by
  rw [show (fun x => mvGaussianDensity S hS x)
        = (fun x => mvGaussianDensityB (B⁻¹) x) from
      funext (fun x => mvGaussianDensity_eq_of_mul_mul S hS B hBdet hBherm hfact x)]
  exact integral_gaussian_density_covariance (B⁻¹) (det_inv_ne_zero B hBdet)

/-- **Diagonal specialisation.** For a diagonal covariance
    `S = diagonal (σ²)` with `σ i ≠ 0`, the density is a probability density.
    Take `B = diagonal σ`, so `S = B*B` and `B` is invertible Hermitian; the
    general normalization applies. -/
theorem mvGaussianDensity_diagonal_normalization (σ : ι → ℝ) (hσ : ∀ i, σ i ≠ 0) :
    ∫ x, mvGaussianDensity (Matrix.diagonal (fun i => (σ i) ^ 2))
      (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) x = 1 :=
  mvGaussianDensity_integrates_to_one_of_mul_mul
    (Matrix.diagonal (fun i => (σ i) ^ 2))
    (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i)))
    (Matrix.diagonal σ) (by
      rw [Matrix.det_diagonal]
      exact Finset.prod_ne_zero_iff.mpr (fun i _ => hσ i))
    (Matrix.isHermitian_diagonal σ)
    (by
      ext i j
      by_cases hij : i = j <;> simp [hij, pow_two])

/-! ### Negative control: singular covariance -/

/-- The un-hypothesised density formula: `det S` in the denominator with no
    positive-definiteness hypothesis. -/
noncomputable def mvGaussianDensityNaive (S : Matrix ι ι ℝ) (x : ι → ℝ) : ℝ :=
  (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det)
    * Real.exp (-(1 / 2) * (x ⬝ᵥ S⁻¹ *ᵥ x))

/-- Negative control: at the zero matrix the un-hypothesised formula is
    identically zero (the normalising constant `1 / sqrt 0` is zero, not `1`),
    so it is not a probability density. -/
theorem mvGaussianDensityNaive_zero [Nonempty ι] (x : ι → ℝ) :
    mvGaussianDensityNaive (0 : Matrix ι ι ℝ) x = 0 := by
  unfold mvGaussianDensityNaive
  have hdet : (0 : Matrix ι ι ℝ).det = 0 :=
    Matrix.det_zero (inferInstance : Nonempty ι)
  rw [hdet]
  simp

/-- Negative control: its integral is `0`, not `1`. -/
theorem integral_mvGaussianDensityNaive_zero [Nonempty ι] :
    (∫ x, mvGaussianDensityNaive (0 : Matrix ι ι ℝ) x) = 0 := by
  simp [mvGaussianDensityNaive_zero]

/-- Negative control: the zero matrix is not positive definite (its determinant
    is zero, while `Matrix.PosDef.det_pos` gives a strictly positive determinant). -/
theorem not_posDef_zero [Nonempty ι] : ¬ (0 : Matrix ι ι ℝ).PosDef := by
  intro h
  have hpos := Matrix.PosDef.det_pos h
  have hdet : (0 : Matrix ι ι ℝ).det = 0 :=
    Matrix.det_zero (inferInstance : Nonempty ι)
  rw [hdet] at hpos
  exact (lt_irrefl 0) hpos

/-- Negative control: the zero-matrix density is not a probability density. -/
theorem not_probability_density_zero [Nonempty ι] :
    (∫ x, mvGaussianDensityNaive (0 : Matrix ι ι ℝ) x) ≠ 1 := by
  rw [integral_mvGaussianDensityNaive_zero]
  norm_num

/-! ### Shifted-mean density and diagonal recovery -/

/-- The shifted (non-centred) multivariate Gaussian density with covariance `S`
    and mean `mu`: the centred density composed with `x ↦ x - mu`. -/
noncomputable def mvGaussianDensityWithMean (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) (x : ι → ℝ) : ℝ :=
  mvGaussianDensity S hS (fun i => x i - mu i)

theorem mvGaussianDensityWithMean_eq_centred (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) (x : ι → ℝ) :
    mvGaussianDensityWithMean S hS mu x = mvGaussianDensity S hS (x - mu) := rfl

theorem mvGaussianDensityWithMean_nonneg (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) (x : ι → ℝ) : 0 ≤ mvGaussianDensityWithMean S hS mu x :=
  mvGaussianDensity_nonneg S hS (fun i => x i - mu i)

omit [DecidableEq ι] in
theorem integral_comp_sub_right_volume (f : (ι → ℝ) → ℝ) (hf : Continuous f)
    (mu : ι → ℝ) : (∫ x, f (x - mu)) = ∫ x, f x := by
  have hmp : MeasurePreserving (fun x : ι → ℝ => x - mu) volume volume :=
    measurePreserving_add_right (μ := volume) (-mu)
  have hmeas : AEStronglyMeasurable f (Measure.map (fun x : ι → ℝ => x - mu) volume) :=
    hf.aestronglyMeasurable
  rw [← MeasureTheory.integral_map (φ := fun x : ι → ℝ => x - mu) hmp.1.aemeasurable hmeas]
  rw [hmp.2]

theorem integral_mvGaussianDensityWithMean_eq (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x = ∫ x, mvGaussianDensity S hS x := by
  rw [show (fun x => mvGaussianDensityWithMean S hS mu x)
        = (fun x => mvGaussianDensity S hS (x - mu)) from funext (fun x => rfl)]
  exact integral_comp_sub_right_volume (fun y => mvGaussianDensity S hS y)
    (by unfold mvGaussianDensity; fun_prop) mu

theorem mvGaussianDensityWithMean_integrates_to_one_of_mul_mul
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (hfact : S = B * B) (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x = 1 := by
  rw [integral_mvGaussianDensityWithMean_eq]
  exact mvGaussianDensity_integrates_to_one_of_mul_mul S hS B hBdet hBherm hfact

theorem mvGaussianDensityB_diagonal_prefactor (σ : ι → ℝ) :
    |(Matrix.diagonal σ)⁻¹.det| / (2 * Real.pi) ^ ((Fintype.card ι : ℝ) / 2)
      = ∏ i, (1 / Real.sqrt (2 * Real.pi * (σ i) ^ 2)) := by
  have hsqrt : ∀ i, Real.sqrt (2 * Real.pi * (σ i) ^ 2) = Real.sqrt (2 * Real.pi) * |σ i| := by
    intro i
    rw [Real.sqrt_mul (by positivity : (0 : ℝ) ≤ 2 * Real.pi), Real.sqrt_sq_eq_abs]
  have hconst : (1 / Real.sqrt (2 * Real.pi)) ^ (Fintype.card ι)
      = (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) := by
    rw [Real.sqrt_eq_rpow, one_div, inv_pow]
    rw [← Real.rpow_natCast]
    rw [← Real.rpow_mul (by positivity : (0 : ℝ) ≤ 2 * Real.pi)]
    rw [Real.rpow_neg (by positivity : (0 : ℝ) ≤ 2 * Real.pi)]
    congr 1
    ring_nf
  have hR : (∏ i, (1 / Real.sqrt (2 * Real.pi * (σ i) ^ 2)))
      = (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) * (∏ i, |σ i|)⁻¹ := by
    rw [show (∏ i, (1 / Real.sqrt (2 * Real.pi * (σ i) ^ 2)))
          = ∏ i, ((1 / Real.sqrt (2 * Real.pi)) * (1 / |σ i|)) from
        Finset.prod_congr rfl (fun i _ => by rw [hsqrt i]; field_simp)]
    rw [Finset.prod_mul_distrib, Finset.prod_const]
    rw [show (∏ x, 1 / |σ x|) = ∏ x, (|σ x|)⁻¹ from
      Finset.prod_congr rfl (fun x _ => by rw [one_div])]
    rw [Finset.prod_inv_distrib]
    rw [show Finset.univ.card = Fintype.card ι from rfl, hconst]
  have hdet : |(Matrix.diagonal σ)⁻¹.det| = (∏ i, |σ i|)⁻¹ := by
    rw [Matrix.det_nonsing_inv, Ring.inverse_eq_inv, Matrix.det_diagonal, abs_inv, Finset.abs_prod]
  rw [div_eq_mul_inv, ← Real.rpow_neg (by positivity : (0 : ℝ) ≤ 2 * Real.pi)]
  rw [hdet, hR]
  rw [mul_comm]

theorem mvGaussianDensityWithMean_diagonal_eq_prodDensityM
    (σ : ι → ℝ) (hσ : ∀ i, σ i ≠ 0) (mu : ι → ℝ) (x : ι → ℝ) :
    mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
      (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) mu x
      = prodDensityM (fun i => gaussianDensity (mu i) (σ i)) x := by
  have hS : Matrix.PosDef (Matrix.diagonal (fun i => (σ i) ^ 2)) :=
    Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))
  have hBdet : (Matrix.diagonal σ).det ≠ 0 := by
    rw [Matrix.det_diagonal]
    exact Finset.prod_ne_zero_iff.mpr (fun i _ => hσ i)
  have hBherm : (Matrix.diagonal σ).IsHermitian := Matrix.isHermitian_diagonal σ
  have hfact : Matrix.diagonal (fun i => (σ i) ^ 2) = Matrix.diagonal σ * Matrix.diagonal σ := by
    ext i j
    simp only [Matrix.diagonal_mul]
    by_cases hij : i = j <;> simp [hij, pow_two]
  rw [mvGaussianDensityWithMean_eq_centred]
  rw [mvGaussianDensity_eq_of_mul_mul _ hS (Matrix.diagonal σ) hBdet hBherm hfact]
  unfold mvGaussianDensityB
  have hexp : (∑ i, (Matrix.mulVec (Matrix.diagonal σ)⁻¹ (x - mu)) i ^ 2)
      = ∑ i, (x i - mu i) ^ 2 / (σ i) ^ 2 := by
    have hdiag_inv : (Matrix.diagonal σ)⁻¹ = Matrix.diagonal (fun i => (σ i)⁻¹) := by
      apply Matrix.inv_eq_right_inv
      ext i j
      by_cases hij : i = j
      · subst j
        simp only [Matrix.mul_apply, Matrix.diagonal_apply]
        simp
        exact mul_inv_cancel₀ (hσ i)
      · simp [Matrix.mul_apply, Matrix.diagonal_apply, hij]
    rw [hdiag_inv]
    simp only [Matrix.mulVec_diagonal]
    apply Finset.sum_congr rfl
    intro i _
    simp only [Pi.sub_apply]
    rw [mul_pow]
    field_simp [hσ i]
  rw [hexp]
  have hsum : -(1 / 2) * ∑ i, (x i - mu i) ^ 2 / (σ i) ^ 2
      = ∑ i, -(x i - mu i) ^ 2 / (2 * (σ i) ^ 2) := by
    rw [show (∑ i, -(x i - mu i) ^ 2 / (2 * (σ i) ^ 2))
          = ∑ i, -((x i - mu i) ^ 2 / (2 * (σ i) ^ 2)) from
        Finset.sum_congr rfl (fun i _ => by ring)]
    rw [Finset.sum_neg_distrib]
    have hdiv : (∑ i, (x i - mu i) ^ 2 / (2 * (σ i) ^ 2))
        = (∑ i, (x i - mu i) ^ 2 / (σ i) ^ 2) / 2 := by
      rw [Finset.sum_div]
      apply Finset.sum_congr rfl
      intro i _
      field_simp [hσ i]
    rw [hdiv]
    ring
  rw [hsum, Real.exp_sum]
  rw [mvGaussianDensityB_diagonal_prefactor]
  unfold prodDensityM gaussianDensity
  rw [Finset.prod_mul_distrib]

/-- **Diagonal Rényi divergence from the shifted multivariate density.** -/
theorem gaussianRDPMeasure_diagonal_shifted (σ Δ : ι → ℝ) (alpha : ℝ)
    (hσ : ∀ i, σ i ≠ 0) (hα : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
        (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) 0)
      (mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
        (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) Δ)
      alpha (volume : Measure (ι → ℝ)) =
      ∑ i, alpha * (Δ i) ^ 2 / (2 * (σ i) ^ 2) := by
  have hne : alpha - 1 ≠ 0 := sub_ne_zero.mpr hα
  unfold RenyiDivergenceMeasure
  have hsplit : (fun x =>
      mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
        (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) Δ x ^ alpha /
        mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
        (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) 0 x ^ (alpha - 1))
      = (fun x => ∏ i,
          gaussianDensity (Δ i) (σ i) (x i) ^ alpha /
            gaussianDensity 0 (σ i) (x i) ^ (alpha - 1)) := by
    funext x
    rw [mvGaussianDensityWithMean_diagonal_eq_prodDensityM σ hσ Δ x,
        mvGaussianDensityWithMean_diagonal_eq_prodDensityM σ hσ 0 x]
    unfold prodDensityM
    dsimp
    rw [finset_prod_rpow_real Finset.univ (fun i => gaussianDensity (Δ i) (σ i) (x i)) alpha
      (by intro i _; exact gaussianDensity_nonneg (Δ i) (σ i) (x i))]
    rw [finset_prod_rpow_real Finset.univ (fun i => gaussianDensity 0 (σ i) (x i)) (alpha - 1)
      (by intro i _; exact gaussianDensity_nonneg 0 (σ i) (x i))]
    rw [← Finset.prod_div_distrib]
  rw [hsplit]
  rw [MeasureTheory.integral_fintype_prod_volume_eq_prod
    (E := fun _ : ι => ℝ)
    (f := fun i (x : ℝ) => gaussianDensity (Δ i) (σ i) x ^ alpha /
      gaussianDensity 0 (σ i) x ^ (alpha - 1))]
  have hfac : (∏ i, ∫ x : ℝ, gaussianDensity (Δ i) (σ i) x ^ alpha /
        gaussianDensity 0 (σ i) x ^ (alpha - 1))
      = ∏ i, Real.exp (alpha * (alpha - 1) * (Δ i) ^ 2 / (2 * (σ i) ^ 2)) := by
    apply Finset.prod_congr rfl
    intro i _
    rw [gaussianRDP_integral (σ i) (Δ i) alpha (hσ i)]
  rw [hfac, Real.log_prod (fun i _ => ne_of_gt (Real.exp_pos _))]
  simp_rw [Real.log_exp]
  rw [Finset.mul_sum]
  apply Finset.sum_congr rfl
  intro i _
  have hi : (σ i) ^ 2 ≠ 0 := pow_ne_zero 2 (hσ i)
  field_simp

/-- **Recovery of `gaussianRDPMeasure_diagonal`.** -/
theorem gaussianRDPMeasure_diagonal_recovered (σ Δ : ι → ℝ) (alpha : ℝ)
    (hσ : ∀ i, σ i ≠ 0) (hα : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (prodDensityM (fun i => gaussianDensity 0 (σ i)))
      (prodDensityM (fun i => gaussianDensity (Δ i) (σ i)))
      alpha (volume : Measure (ι → ℝ)) =
      ∑ i, alpha * (Δ i) ^ 2 / (2 * (σ i) ^ 2) := by
  rw [show prodDensityM (fun i => gaussianDensity 0 (σ i))
        = mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
            (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) (fun _ => 0) from by
      funext x
      exact (mvGaussianDensityWithMean_diagonal_eq_prodDensityM σ hσ 0 x).symm]
  rw [show prodDensityM (fun i => gaussianDensity (Δ i) (σ i))
        = mvGaussianDensityWithMean (Matrix.diagonal (fun i => (σ i) ^ 2))
            (Matrix.PosDef.diagonal (fun i => sq_pos_of_ne_zero (hσ i))) Δ from by
      funext x
      exact (mvGaussianDensityWithMean_diagonal_eq_prodDensityM σ hσ Δ x).symm]
  exact gaussianRDPMeasure_diagonal_shifted σ Δ alpha hσ hα

/-!
## Correlated (non-diagonal) Rényi divergence with an explicit `B*B` factorization

The diagonal theorem above covers independent coordinates. This section proves the
**correlated** case under an explicit factorization `S = B * B` with `B` invertible
and Hermitian. No `Matrix.PosDef.sqrt` or `ContinuousFunctionalCalculus` square root
is used: the factor `B` is carried as a hypothesis, and all Gaussian integrals are
the already-proved `B`-form integrals.

The algebraic key is the completed-square identity `quadraticForm_shift_eq`: for any
matrix `A`, vectors `x y` and scalar `alpha`,
`alpha * Q_A(x-y) - (alpha-1) * Q_A(x) = Q_A(x - alpha*y) - alpha*(alpha-1)*Q_A(y)`,
where `Q_A(z) = z ⬝ᵥ (A *ᵥ z)`. Applied with `A = S⁻¹`, it rewrites the exponent of
the Rényi integrand `(N(mu,S))^alpha / (N(0,S))^(alpha-1)` into a shifted density
`N(alpha*mu, S)` times the constant
`exp (alpha*(alpha-1)/2 * muᵀ S⁻¹ mu)`.

`mvGaussianDensityWithMean_ratio_shift` is that pointwise proportionality;
`gaussianRDP_integral_correlated_of_mul_mul` integrates it (the shifted density
integrates to `1` by `mvGaussianDensityWithMean_integrates_to_one_of_mul_mul`), and
`gaussianRDPMeasure_correlated_of_mul_mul` concludes
`D_alpha(N(mu,S) ‖ N(0,S)) = alpha/2 * muᵀ S⁻¹ mu`.

`gaussianRDPMeasure_correlated_mulMul` is the same statement with `S = B*B` written
out; its right-hand side is `alpha/2 * ∑ i, ((B⁻¹ *ᵥ mu) i)^2` by the existing
`quadraticForm_inv_mul_eq_sq`.

The `B*B` factorization is the explicit hypothesis under which the correlated
case is proved in this section. The general `Matrix.PosDef S` case — no supplied
`B` — is proved in the following section, where `B` is taken to be the continuous
functional calculus square root `CFC.sqrt S` via
`ContinuousFunctionalCalculus.sq_sqrt`.
-/

omit [DecidableEq ι] in
/-- Bilinearity of `(u, v) ↦ u ⬝ᵥ (A *ᵥ v)` in the second slot for scalar multiples:
`u ⬝ᵥ (A *ᵥ (c • v)) = c * (u ⬝ᵥ (A *ᵥ v))`. -/
theorem dotProduct_mulVec_smul (A : Matrix ι ι ℝ) (x : ι → ℝ) (c : ℝ) (y : ι → ℝ) :
    x ⬝ᵥ (A *ᵥ (c • y)) = c * (x ⬝ᵥ (A *ᵥ y)) := by
  rw [Matrix.mulVec_smul, dotProduct_smul]
  ring

omit [DecidableEq ι] in
/-- Polarization identity for the quadratic form `Q_A z = z ⬝ᵥ (A *ᵥ z)`, for an
arbitrary matrix `A` (no symmetry needed):
`Q_A (x - y) = Q_A x - x ⬝ᵥ (A *ᵥ y) - y ⬝ᵥ (A *ᵥ x) + Q_A y`. -/
theorem quadraticForm_sub_eq (A : Matrix ι ι ℝ) (x y : ι → ℝ) :
    (x - y) ⬝ᵥ (A *ᵥ (x - y)) =
      (x ⬝ᵥ (A *ᵥ x)) - (x ⬝ᵥ (A *ᵥ y)) - (y ⬝ᵥ (A *ᵥ x)) + (y ⬝ᵥ (A *ᵥ y)) := by
  have hneg1 : ∀ (u v : ι → ℝ), (-u) ⬝ᵥ v = -(u ⬝ᵥ v) := by
    intro u v
    simp [dotProduct, Finset.sum_neg_distrib]
  have hneg2 : ∀ (u v : ι → ℝ), u ⬝ᵥ (-v) = -(u ⬝ᵥ v) := dotProduct_neg
  calc (x - y) ⬝ᵥ (A *ᵥ (x - y))
      = (x + -y) ⬝ᵥ (A *ᵥ (x + -y)) := by rw [sub_eq_add_neg]
    _ = (x + -y) ⬝ᵥ (A *ᵥ x + -(A *ᵥ y)) := by rw [Matrix.mulVec_add, Matrix.mulVec_neg]
    _ = (x + -y) ⬝ᵥ (A *ᵥ x) + (x + -y) ⬝ᵥ -(A *ᵥ y) := by rw [dotProduct_add]
    _ = (x ⬝ᵥ (A *ᵥ x) + (-y) ⬝ᵥ (A *ᵥ x)) + (x + -y) ⬝ᵥ -(A *ᵥ y) := by
        rw [add_dotProduct]
    _ = (x ⬝ᵥ (A *ᵥ x) + (-y) ⬝ᵥ (A *ᵥ x))
        + (x ⬝ᵥ -(A *ᵥ y) + (-y) ⬝ᵥ -(A *ᵥ y)) := by
        rw [add_dotProduct]
    _ = _ := by
        simp only [hneg1, hneg2]
        ring

omit [DecidableEq ι] in
/-- Completed-square shift identity: for any matrix `A`, vectors `x y` and scalar
`alpha`,
`alpha * Q_A(x-y) - (alpha-1) * Q_A(x) = Q_A(x - alpha*y) - alpha*(alpha-1)*Q_A(y)`.
This is the identity that turns the Rényi integrand into a shifted Gaussian density. -/
theorem quadraticForm_shift_eq (A : Matrix ι ι ℝ) (x y : ι → ℝ) (alpha : ℝ) :
    alpha * ((x - y) ⬝ᵥ (A *ᵥ (x - y))) - (alpha - 1) * (x ⬝ᵥ (A *ᵥ x)) =
      (x - alpha • y) ⬝ᵥ (A *ᵥ (x - alpha • y))
        - alpha * (alpha - 1) * (y ⬝ᵥ (A *ᵥ y)) := by
  have h1 := quadraticForm_sub_eq A x y
  have h2 := quadraticForm_sub_eq A x (alpha • y)
  have hbx : x ⬝ᵥ (A *ᵥ (alpha • y)) = alpha * (x ⬝ᵥ (A *ᵥ y)) := by
    rw [dotProduct_mulVec_smul]
  have hby : (alpha • y) ⬝ᵥ (A *ᵥ x) = alpha * (y ⬝ᵥ (A *ᵥ x)) := by
    rw [smul_dotProduct]
    ring
  have hqalpha : (alpha • y) ⬝ᵥ (A *ᵥ (alpha • y))
      = alpha ^ 2 * (y ⬝ᵥ (A *ᵥ y)) := by
    rw [show (alpha • y) ⬝ᵥ (A *ᵥ (alpha • y))
        = alpha * (y ⬝ᵥ (A *ᵥ (alpha • y))) by rw [smul_dotProduct]; ring]
    rw [dotProduct_mulVec_smul]
    ring
  rw [h1, h2, hbx, hby, hqalpha]
  ring

/-- The `1/2`-scaled form of `quadraticForm_shift_eq` at `A = S⁻¹`, i.e. the exact
exponent rearrangement used for the Gaussian Rényi integrand. -/
theorem quad_shift_exponent (S : Matrix ι ι ℝ) (x mu : ι → ℝ) (alpha : ℝ) :
    -(1 / 2) * alpha * ((x - mu) ⬝ᵥ S⁻¹ *ᵥ (x - mu))
      + (1 / 2) * (alpha - 1) * (x ⬝ᵥ S⁻¹ *ᵥ x)
    = -(1 / 2) * ((x - alpha • mu) ⬝ᵥ S⁻¹ *ᵥ (x - alpha • mu))
      + (1 / 2) * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  have h := quadraticForm_shift_eq S⁻¹ x mu alpha
  linarith

/-- The shifted Gaussian density is strictly positive: its normalizing constant is
positive (`Matrix.PosDef.det_pos`) and the exponential factor is positive. -/
theorem mvGaussianDensityWithMean_pos (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu x : ι → ℝ) : 0 < mvGaussianDensityWithMean S hS mu x := by
  unfold mvGaussianDensityWithMean mvGaussianDensity
  have hdet : 0 < S.det := Matrix.PosDef.det_pos hS
  apply mul_pos
  · exact div_pos (by positivity) (Real.sqrt_pos.2 hdet)
  · positivity

/-- Expansion of the shifted density as the centred density evaluated at `x - mu`,
written out against `S⁻¹` and `S.det`. -/
theorem mvGaussianDensityWithMean_eq (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu x : ι → ℝ) :
    mvGaussianDensityWithMean S hS mu x
      = (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det)
        * Real.exp (-(1 / 2) * ((x - mu) ⬝ᵥ S⁻¹ *ᵥ (x - mu))) := by
  rfl

/-- **Pointwise proportionality of the Rényi integrand.** For a covariance `S` with
`Matrix.PosDef S`, the shifted-versus-centred Rényi integrand at `x` equals the
density with mean `alpha • mu` at `x` times the completed-square constant
`exp (alpha*(alpha-1)/2 * muᵀ S⁻¹ mu)`. This is the correlated analogue of the
scalar `gaussianRDP_integrand`. -/
theorem mvGaussianDensityWithMean_ratio_shift
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu x : ι → ℝ) (alpha : ℝ) :
    mvGaussianDensityWithMean S hS mu x ^ alpha
        / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1)
      = mvGaussianDensityWithMean S hS (alpha • mu) x
        * Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
  set pref : ℝ := (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det)
    with hprefdef
  have hpref : 0 < pref := by
    rw [hprefdef]
    have hdet : 0 < S.det := Matrix.PosDef.det_pos hS
    exact div_pos (by positivity) (Real.sqrt_pos.2 hdet)
  have h1 := mvGaussianDensityWithMean_eq S hS mu x
  have h2 := mvGaussianDensityWithMean_eq S hS 0 x
  have h3 := mvGaussianDensityWithMean_eq S hS (alpha • mu) x
  have hnum : (pref * Real.exp (-(1 / 2) * ((x - mu) ⬝ᵥ S⁻¹ *ᵥ (x - mu)))) ^ alpha
      = pref ^ alpha
        * Real.exp (-(1 / 2) * alpha * ((x - mu) ⬝ᵥ S⁻¹ *ᵥ (x - mu))) := by
    rw [Real.mul_rpow hpref.le (Real.exp_pos _).le, ← Real.exp_mul]
    congr 1
    ring
  have hden : (pref * Real.exp (-(1 / 2) * (x ⬝ᵥ S⁻¹ *ᵥ x))) ^ (alpha - 1)
      = pref ^ (alpha - 1)
        * Real.exp (-(1 / 2) * (alpha - 1) * (x ⬝ᵥ S⁻¹ *ᵥ x)) := by
    rw [Real.mul_rpow hpref.le (Real.exp_pos _).le, ← Real.exp_mul]
    congr 1
    ring
  have hpref_div : pref ^ alpha / pref ^ (alpha - 1) = pref := by
    rw [← Real.rpow_sub hpref]
    have hsub : alpha - (alpha - 1) = 1 := by ring
    rw [hsub, Real.rpow_one]
  have hexp : Real.exp (-(1 / 2) * alpha * ((x - mu) ⬝ᵥ S⁻¹ *ᵥ (x - mu)))
        / Real.exp (-(1 / 2) * (alpha - 1) * (x ⬝ᵥ S⁻¹ *ᵥ x))
      = Real.exp (-(1 / 2) * ((x - alpha • mu) ⬝ᵥ S⁻¹ *ᵥ (x - alpha • mu))
          + (1 / 2) * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
    rw [← Real.exp_sub]
    congr 1
    linarith [quad_shift_exponent S x mu alpha]
  rw [h1, h2, h3]
  simp only [sub_zero]
  rw [hnum, hden]
  rw [← div_mul_div_comm]
  rw [hpref_div, hexp]
  conv_rhs => rw [mul_assoc]
  rw [← Real.exp_add]

/-- **The correlated Gaussian Rényi integral.** Under `S = B*B` with `B` invertible
Hermitian,
`∫ x, N(mu,S)(x)^alpha / N(0,S)(x)^(alpha-1) dx
  = exp (alpha*(alpha-1)/2 * muᵀ S⁻¹ mu)`,
by the pointwise proportionality `mvGaussianDensityWithMean_ratio_shift` and the
normalization of the shifted density `N(alpha*mu, S)`. -/
theorem gaussianRDP_integral_correlated_of_mul_mul
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (hfact : S = B * B) (mu : ι → ℝ) (alpha : ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x ^ alpha
        / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1) ∂volume
      = Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
  have hmain : ∀ x, mvGaussianDensityWithMean S hS mu x ^ alpha
        / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1)
      = mvGaussianDensityWithMean S hS (alpha • mu) x
        * Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := fun x =>
      mvGaussianDensityWithMean_ratio_shift S hS mu x alpha
  calc ∫ x, mvGaussianDensityWithMean S hS mu x ^ alpha
        / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1) ∂volume
      = ∫ x, Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
          * mvGaussianDensityWithMean S hS (alpha • mu) x ∂volume := by
        rw [show (fun x => mvGaussianDensityWithMean S hS mu x ^ alpha
              / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1))
            = (fun x => Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
                * mvGaussianDensityWithMean S hS (alpha • mu) x) from
          funext fun x => by rw [hmain x]; ring]
    _ = Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
          * ∫ x, mvGaussianDensityWithMean S hS (alpha • mu) x ∂volume := by
        rw [MeasureTheory.integral_const_mul]
    _ = Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) * 1 := by
        rw [mvGaussianDensityWithMean_integrates_to_one_of_mul_mul S hS B hBdet hBherm hfact (alpha • mu)]
    _ = _ := by ring

/-- **Correlated Rényi divergence with an explicit `B*B` factorization.** If
`S = B*B` with `B` invertible Hermitian, then
`D_alpha(N(mu,S) ‖ N(0,S)) = alpha/2 * muᵀ S⁻¹ mu`,
i.e. `alpha/2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)`. This is the non-diagonal case: the coordinates
are coupled through `S`, and the proof uses the completed-square identity rather
than a product structure. -/
theorem gaussianRDPMeasure_correlated_of_mul_mul
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (hfact : S = B * B) (mu : ι → ℝ) (alpha : ℝ) (halpha : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean S hS 0)
      (mvGaussianDensityWithMean S hS mu)
      alpha (volume : Measure (ι → ℝ))
      = alpha / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  unfold RenyiDivergenceMeasure
  rw [gaussianRDP_integral_correlated_of_mul_mul S hS B hBdet hBherm hfact mu alpha]
  rw [Real.log_exp]
  have hsplit : (1 / (alpha - 1)) * (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
      = alpha / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
    have hne : alpha - 1 ≠ 0 := sub_ne_zero.mpr halpha
    field_simp [hne]
  exact hsplit

/-- The same correlated result in the explicit `B*B` coordinates: with `S = B*B`,
the right-hand side is `alpha/2 * ∑ i, ((B⁻¹ *ᵥ mu) i)^2` by the existing
`quadraticForm_inv_mul_eq_sq`. -/
theorem gaussianRDPMeasure_correlated_mulMul
    (B : Matrix ι ι ℝ) (hBdet : B.det ≠ 0) (hBherm : B.IsHermitian)
    (mu : ι → ℝ) (alpha : ℝ) (halpha : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean (B * B) (posDef_mul_mul B hBdet hBherm) 0)
      (mvGaussianDensityWithMean (B * B) (posDef_mul_mul B hBdet hBherm) mu)
      alpha (volume : Measure (ι → ℝ))
      = alpha / 2 * ∑ i, ((B⁻¹ *ᵥ mu) i) ^ 2 := by
  rw [gaussianRDPMeasure_correlated_of_mul_mul (B * B) (posDef_mul_mul B hBdet hBherm)
        B hBdet hBherm rfl mu alpha halpha]
  rw [quadraticForm_inv_mul_eq_sq B hBherm mu]

/-!
## General `Matrix.PosDef` case: the square-root factorization

The `B*B` hypotheses of the previous section are a convenience, not a limitation:
for any `Matrix.PosDef S` the continuous functional calculus supplies the square
root, so the previous section's theorems apply with `B := CFC.sqrt S`.

This is the only place in the file where `ContinuousFunctionalCalculus` is used
directly. The needed lemma is `ContinuousFunctionalCalculus.sq_sqrt`, which *does*
exist in this build (unlike `Matrix.PosDef.sqrt` or `Matrix.PosSemidef.sqrt`,
which are not declarations): for a `StarOrderedRing` with `0 ≤ a`, it gives
`CFC.sqrt a ^ 2 = a`. For matrices the order is the scoped `MatrixOrder` one
(`A ≤ B ↔ (B - A).PosSemidef`), so this section opens it locally.

`posDef_sqrt_mul_self` is the factorization `S = (CFC.sqrt S) * (CFC.sqrt S)`;
`posDef_sqrt_isHermitian` and `posDef_sqrt_det_ne_zero` supply the remaining
hypotheses (invertible Hermitian `B`) of `gaussianRDPMeasure_correlated_of_mul_mul`.
The determinant is obtained from `det (B * B) = det B * det B` rather than from
`Matrix.PosSemidef.det_sqrt`, whose right-hand side is the `RCLike.sqrt` square
root (routed through `ℂ`) rather than `Real.sqrt`.
-/

section PosDefSquareRoot
open scoped MatrixOrder

/-- For a positive definite real matrix `S`, the continuous-functional-calculus
square root satisfies `CFC.sqrt S * CFC.sqrt S = S`. This is the factorization
`S = B * B` with `B := CFC.sqrt S` that the previous section's theorems require;
it is `ContinuousFunctionalCalculus.sq_sqrt` together with the scoped matrix
order (`0 ≤ S ↔ S.PosSemidef`). -/
theorem posDef_sqrt_mul_self (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) :
    (CFC.sqrt S) * (CFC.sqrt S) = S := by
  have hnonneg : (0 : Matrix ι ι ℝ) ≤ S := by
    rw [Matrix.le_iff]
    simpa using hS.posSemidef
  have h := CFC.sq_sqrt S hnonneg
  simpa [pow_two] using h

/-- The continuous-functional-calculus square root of a real matrix is positive
semidefinite, hence Hermitian. This holds for every `S` in this build, since
`CFC.sqrt_nonneg` is unconditional for matrices. -/
theorem posDef_sqrt_isHermitian (S : Matrix ι ι ℝ) :
    (CFC.sqrt S).IsHermitian := by
  have h : (0 : Matrix ι ι ℝ) ≤ CFC.sqrt S := CFC.sqrt_nonneg S
  have hpsd : (CFC.sqrt S).PosSemidef := by
    rw [Matrix.le_iff] at h
    simpa using h
  simpa using hpsd.isHermitian

/-- The square root of a positive definite real matrix is invertible. -/
theorem posDef_sqrt_det_ne_zero (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) :
    (CFC.sqrt S).det ≠ 0 := by
  have hBB : CFC.sqrt S * CFC.sqrt S = S := posDef_sqrt_mul_self S hS
  intro hzero
  have hdet : S.det = 0 := by
    rw [← hBB, Matrix.det_mul, hzero, mul_zero]
  exact (ne_of_gt (Matrix.PosDef.det_pos hS)) hdet

/-- **The correlated Gaussian Rényi integral for an arbitrary covariance.**
Under `Matrix.PosDef S` alone — no `B` and no `S = B * B` hypothesis — the
integral of the shifted-over-centred Rényi integrand is the completed-square
constant `exp (alpha * (alpha - 1) / 2 * muᵀ S⁻¹ mu)`, by instantiating
`gaussianRDP_integral_correlated_of_mul_mul` at `B := CFC.sqrt S`. -/
theorem gaussianRDP_integral_correlated_of_posDef
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) (alpha : ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x ^ alpha
        / mvGaussianDensityWithMean S hS 0 x ^ (alpha - 1) ∂volume
      = Real.exp (1 / 2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
  have hBdet : (CFC.sqrt S).det ≠ 0 := posDef_sqrt_det_ne_zero S hS
  have hBherm : (CFC.sqrt S).IsHermitian := posDef_sqrt_isHermitian S
  have hfact : S = CFC.sqrt S * CFC.sqrt S := (posDef_sqrt_mul_self S hS).symm
  exact gaussianRDP_integral_correlated_of_mul_mul S hS (CFC.sqrt S) hBdet hBherm hfact mu alpha

/-- **Correlated Rényi divergence for an arbitrary covariance.** If `S` is positive
definite — with no supplied `B` and no `S = B * B` hypothesis — then
`D_alpha(N(mu, S) ‖ N(0, S)) = alpha / 2 * muᵀ S⁻¹ mu`. This is the unconditional
form of `gaussianRDPMeasure_correlated_of_mul_mul`, obtained by taking
`B := CFC.sqrt S`; it removes the only remaining hypothesis of P1.1. -/
theorem gaussianRDPMeasure_correlated_of_posDef
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) (alpha : ℝ) (halpha : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean S hS 0)
      (mvGaussianDensityWithMean S hS mu)
      alpha (volume : Measure (ι → ℝ))
      = alpha / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  have hBdet : (CFC.sqrt S).det ≠ 0 := posDef_sqrt_det_ne_zero S hS
  have hBherm : (CFC.sqrt S).IsHermitian := posDef_sqrt_isHermitian S
  have hfact : S = CFC.sqrt S * CFC.sqrt S := (posDef_sqrt_mul_self S hS).symm
  exact gaussianRDPMeasure_correlated_of_mul_mul S hS (CFC.sqrt S) hBdet hBherm hfact mu alpha halpha

/-- **Normalization for an arbitrary covariance.** If `S` is positive definite,
the centred density `mvGaussianDensity S hS` integrates to `1`, with no `B*B`
hypothesis: take `B := CFC.sqrt S` in
`mvGaussianDensity_integrates_to_one_of_mul_mul`. -/
theorem mvGaussianDensity_integrates_to_one_of_posDef
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) :
    ∫ x, mvGaussianDensity S hS x = 1 := by
  have hBdet : (CFC.sqrt S).det ≠ 0 := posDef_sqrt_det_ne_zero S hS
  have hBherm : (CFC.sqrt S).IsHermitian := posDef_sqrt_isHermitian S
  have hfact : S = CFC.sqrt S * CFC.sqrt S := (posDef_sqrt_mul_self S hS).symm
  exact mvGaussianDensity_integrates_to_one_of_mul_mul S hS (CFC.sqrt S) hBdet hBherm hfact

/-- **Shifted normalization for an arbitrary covariance.** If `S` is positive
definite, the density with mean `mu` integrates to `1`, again with no `B*B`
hypothesis: take `B := CFC.sqrt S` in
`mvGaussianDensityWithMean_integrates_to_one_of_mul_mul`. -/
theorem mvGaussianDensityWithMean_integrates_to_one_of_posDef
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x = 1 := by
  have hBdet : (CFC.sqrt S).det ≠ 0 := posDef_sqrt_det_ne_zero S hS
  have hBherm : (CFC.sqrt S).IsHermitian := posDef_sqrt_isHermitian S
  have hfact : S = CFC.sqrt S * CFC.sqrt S := (posDef_sqrt_mul_self S hS).symm
  exact mvGaussianDensityWithMean_integrates_to_one_of_mul_mul S hS
    (CFC.sqrt S) hBdet hBherm hfact mu

end PosDefSquareRoot


/-!
### The `alpha = 1` case: the hypothesis is definitional, not removable

`RenyiDivergenceMeasure` is defined as
`(1 / (order - 1)) * Real.log ∫ x, q x ^ order / p x ^ (order - 1) ∂μ`.
At `order = 1` the prefactor is `1 / 0 = 0` in Lean's total division, and the integral
is `∫ x, N(mu, S) x = 1` with `log 1 = 0`; the divergence is therefore `0`, not
`1 / 2 * muᵀ S⁻¹ mu`.  The equality stated by `gaussianRDPMeasure_correlated_of_posDef`
is *false* at `alpha = 1` for `mu ≠ 0` (theorems
`gaussianRDPMeasure_correlated_of_posDef_alpha_one` and
`..._alpha_one_refuted` below), so `halpha : alpha ≠ 1` is not a removable technicality:
it is forced by the definition.  What is true without any hypothesis on `alpha` is the
punctured limit `alpha → 1` (`..._tendsto_alpha_one` below), which equals the closed
form.  A pointwise statement at `alpha = 1` would require changing the definition of
`RenyiDivergenceMeasure` to include a KL special case at order `1`.
-/

open Filter

/-- At `order = 1` the Rényi divergence of the pair
`(N(0, S), N(mu, S))` is `0`, by the definition alone: the prefactor `1 / (1 - 1)`
is `0` in Lean's total division, so the whole product vanishes.  (The integral itself
is `∫ N(mu, S) = 1` and `log 1 = 0`, so the value is `0 * 0 = 0`.) -/
theorem gaussianRDPMeasure_correlated_of_posDef_alpha_one
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean S hS 0)
      (mvGaussianDensityWithMean S hS mu)
      1 (volume : Measure (ι → ℝ)) = 0 := by
  unfold RenyiDivergenceMeasure
  have hpref : (1 / (1 - 1) : ℝ) = 0 := by norm_num
  rw [hpref, zero_mul]

/-- The unconditional form of `gaussianRDPMeasure_correlated_of_posDef` is refuted at
`alpha = 1`: its left side is `0` (previous theorem) while its right side is
`1 / 2 * muᵀ S⁻¹ mu`, which is strictly positive when `mu ≠ 0` and `S` is positive
definite (`S⁻¹` is positive definite, so the quadratic form is positive on `mu ≠ 0`).
Hence no proof of the unconditional statement can exist; the hypothesis
`alpha ≠ 1` is essential, not a removable side condition. -/
theorem gaussianRDPMeasure_correlated_of_posDef_alpha_one_refuted
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) (hmu : mu ≠ 0) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean S hS 0)
      (mvGaussianDensityWithMean S hS mu)
      1 (volume : Measure (ι → ℝ)) ≠ 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  have h0 := gaussianRDPMeasure_correlated_of_posDef_alpha_one S hS mu
  have hpos : 0 < mu ⬝ᵥ S⁻¹ *ᵥ mu := by
    simpa using Matrix.PosDef.dotProduct_mulVec_pos (Matrix.PosDef.inv hS) hmu
  have hne : 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) ≠ 0 :=
    mul_ne_zero (by norm_num) (ne_of_gt hpos)
  intro h
  rw [h0] at h
  exact hne h.symm

/-- The correct `alpha = 1` statement is the punctured limit: as `alpha → 1` with
`alpha ≠ 1`, the divergence tends to `1 / 2 * muᵀ S⁻¹ mu`, by
`gaussianRDPMeasure_correlated_of_posDef` at every `alpha ≠ 1` and continuity of
`alpha / 2 * muᵀ S⁻¹ mu`.  This is a `Tendsto` on `nhdsWithin 1 {1}ᶜ`, not on `nhds 1`:
the value at `1` is `0` (previous theorem), so the function is not continuous at `1`
unless `muᵀ S⁻¹ mu = 0`. -/
theorem gaussianRDPMeasure_correlated_of_posDef_tendsto_alpha_one
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    Tendsto (fun alpha : ℝ =>
        RenyiDivergenceMeasure
          (mvGaussianDensityWithMean S hS 0)
          (mvGaussianDensityWithMean S hS mu)
          alpha (volume : Measure (ι → ℝ)))
      (nhdsWithin 1 ({1}ᶜ : Set ℝ)) (nhds (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
  have hpoly : Tendsto (fun a : ℝ => a / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
      (nhds (1 : ℝ)) (nhds (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    have h1 : Tendsto (fun a : ℝ => (1 / 2 : ℝ) * a) (nhds (1 : ℝ))
        (nhds ((1 / 2 : ℝ) * 1)) :=
      (show Tendsto (fun a : ℝ => a) (nhds (1 : ℝ)) (nhds (1 : ℝ)) from tendsto_id).const_mul (1 / 2 : ℝ)
    simpa [div_eq_mul_inv, mul_comm, mul_left_comm, mul_assoc]
      using h1.mul_const (mu ⬝ᵥ S⁻¹ *ᵥ mu)
  have hp : Tendsto (fun a : ℝ => a / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
      (nhdsWithin 1 ({1}ᶜ : Set ℝ)) (nhds (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) :=
    hpoly.mono_left (show nhdsWithin 1 ({1}ᶜ : Set ℝ) ≤ nhds 1 from inf_le_left)
  refine hp.congr' ?_
  have hmem : ({1}ᶜ : Set ℝ) ∈ nhdsWithin 1 ({1}ᶜ : Set ℝ) := by
    simpa only [Set.univ_inter] using
      (mem_nhdsWithin_inter_self (s := (Set.univ : Set ℝ))
        (t := ({1}ᶜ : Set ℝ)) (x := (1 : ℝ)))
  filter_upwards [hmem] with a ha
  exact (gaussianRDPMeasure_correlated_of_posDef S hS mu a (by simpa using ha)).symm
/-! 
## The KL-aware divergence at order 1 (partial: centred mean zero and log-ratio)

`RenyiDivergenceMeasure` has the prefactor `1 / (order - 1)`, so at `order = 1`
it is definitionally `0` and cannot express the KL.  The wrapper below is a
definitional KL special case; it does not modify `RenyiDivergenceMeasure`.

The two analytic facts needed for the KL identity `KL(N(0,S) ‖ N(mu,S)) =
1/2 * muᵀS⁻¹mu` are collected here:

* `integral_dotProduct_mul_mvGaussianDensity` — the centred Gaussian has mean
  zero: `∫ x, N(0,S)(x) * (x ⬝ᵥ c) dx = 0`, proved by the symmetry
  `x ↦ -x` (no integrability hypothesis is needed: the argument uses only
  `integral_map` and `integral_neg`).
* `log_div_mvGaussianDensityWithMean` — the pointwise log-ratio
  `log (N(0,S)(x) / N(mu,S)(x)) = ½(-(xᵀS⁻¹mu) - (muᵀS⁻¹x) + (muᵀS⁻¹mu))`,
  from `quadraticForm_sub_eq`.

What is still missing for the full identity is an `Integrable` lemma for the
Gaussian density times a linear functional, i.e.
`Integrable (fun x => mvGaussianDensity S hS x * (x ⬝ᵥ c))`; this is needed
for the `integral_add` split that turns the log-ratio expansion into the
closed form.  Mathlib in this build has no such polynomial-Gaussian
integrability lemma (in particular no `Integrable.mul` for a linear factor),
so the unconditional KL theorem is intentionally not stated here.
-/

/-- KL-aware divergence: the KL at order `1`, the Rényi divergence otherwise. -/
noncomputable def renyiDivergenceMeasureKL (p q : (ι → ℝ) → ℝ) (order : ℝ)
    (μ : Measure (ι → ℝ)) : ℝ :=
  if order = 1 then ∫ x, p x * Real.log (p x / q x) ∂μ
  else RenyiDivergenceMeasure p q order μ

/-- Centred Gaussian mean zero: `∫ x, N(0,S)(x) * (x ⬝ᵥ c) dx = 0`.

    Proved by the symmetry `x ↦ -x` of the centred density and of Lebesgue
    measure: the integral equals its own negative.  No integrability hypothesis
    is needed, because the symmetry argument uses only `integral_map` and
    `integral_neg`, which hold for arbitrary functions under the Bochner
    convention (a non-integrable function has integral `0` by convention). -/
theorem integral_dotProduct_mul_mvGaussianDensity
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (c : ι → ℝ) :
    ∫ x, mvGaussianDensity S hS x * (x ⬝ᵥ c) ∂volume = 0 := by
  let f : (ι → ℝ) → ℝ := fun x => mvGaussianDensity S hS x * (x ⬝ᵥ c)
  have hcont : Continuous f := by
    unfold f mvGaussianDensity
    fun_prop
  have hmeas : AEStronglyMeasurable f volume := hcont.aestronglyMeasurable
  have hneg : MeasurePreserving (fun x : ι → ℝ => -x) volume volume :=
    Measure.measurePreserving_neg volume
  have hmap : Measure.map (fun x : ι → ℝ => -x) volume = volume := hneg.2
  have hmeas' : AEStronglyMeasurable f (Measure.map (fun x : ι → ℝ => -x) volume) := by
    rwa [hmap]
  have hsym : (∫ x, f x ∂volume) = ∫ x, f (-x) ∂volume := by
    rw [← MeasureTheory.integral_map (φ := fun x : ι → ℝ => -x)
      (measurable_neg.aemeasurable) hmeas']
    rw [hmap]
  have hfneg : (fun x => f (-x)) = (fun x => -f x) := by
    funext x
    unfold f mvGaussianDensity
    have hexp : (-x) ⬝ᵥ S⁻¹ *ᵥ (-x) = x ⬝ᵥ S⁻¹ *ᵥ x := by
      rw [neg_dotProduct, Matrix.mulVec_neg, dotProduct_neg, neg_neg]
    rw [hexp]
    rw [neg_dotProduct]
    ring
  rw [hfneg] at hsym
  rw [integral_neg] at hsym
  linarith

omit [DecidableEq ι] in
/-- Dot-product transposition identity: `μ ⬝ᵥ (S *ᵥ x) = x ⬝ᵥ (Sᵀ *ᵥ mu)`. -/
theorem dotProduct_mulVec_transpose (S : Matrix ι ι ℝ) (x mu : ι → ℝ) :
    mu ⬝ᵥ (S *ᵥ x) = x ⬝ᵥ (Sᵀ *ᵥ mu) := by
  simp only [dotProduct, Matrix.mulVec, Finset.mul_sum]
  rw [Finset.sum_comm]
  apply Finset.sum_congr rfl
  intro x_1 _
  rw [Finset.sum_congr rfl]
  intro x_2 _
  rw [Matrix.transpose_apply]
  ring

section RayleighMechanismWrapper
open scoped MatrixOrder

/-- **Rayleigh-quotient bound for the Mahalanobis form (Gap 1b).** If `S` is positive
    definite and `S ⪰ λ·1` in the quadratic-form sense `λ‖v‖² ≤ vᵀSv`, then the Mahalanobis
    form is bounded by `‖μ‖²/λ`:  `μ ⬝ᵥ (S⁻¹ *ᵥ μ) ≤ (μ ⬝ᵥ μ)/λ`.

    Proof via the CFC square root `C := √S` (`C * C = S`, `C` Hermitian, invertible): with
    `v := C⁻¹ *ᵥ μ` we have `μ = C *ᵥ v`, `S⁻¹ *ᵥ μ = C⁻¹ *ᵥ v`, hence `μᵀS⁻¹μ = vᵀv` and
    `μᵀμ = vᵀSv ≥ λ·(vᵀv)`. This is the matrix analogue of the Rayleigh quotient. -/
theorem dotProduct_inv_mulVec_le_of_quadraticForm (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (lam : ℝ) (hlam : 0 < lam)
    (hbound : ∀ v : ι → ℝ, lam * (v ⬝ᵥ v) ≤ v ⬝ᵥ (S *ᵥ v)) (mu : ι → ℝ) :
    mu ⬝ᵥ (S⁻¹ *ᵥ mu) ≤ (mu ⬝ᵥ mu) / lam := by
  set C := CFC.sqrt S with hCdef
  have hCdet : C.det ≠ 0 := posDef_sqrt_det_ne_zero S hS
  have hCunit : IsUnit C.det := isUnit_iff_ne_zero.mpr hCdet
  have hCherm : C.IsHermitian := posDef_sqrt_isHermitian S
  have hCC : C * C = S := posDef_sqrt_mul_self S hS
  have hCT : Cᵀ = C := by
    rw [← Matrix.conjTranspose_eq_transpose_of_trivial C]; exact hCherm.eq
  have hCinvT : (C⁻¹)ᵀ = C⁻¹ := by rw [Matrix.transpose_nonsing_inv, hCT]
  set v := C⁻¹ *ᵥ mu with hvdef
  have hCv : C *ᵥ v = mu := by
    rw [hvdef, Matrix.mulVec_mulVec, Matrix.mul_nonsing_inv (A := C) hCunit, Matrix.one_mulVec]
  have hSinv : S⁻¹ *ᵥ mu = C⁻¹ *ᵥ v := by
    rw [← hCC, Matrix.mul_inv_rev, ← Matrix.mulVec_mulVec, ← hvdef]
  have hkey : mu ⬝ᵥ (S⁻¹ *ᵥ mu) = v ⬝ᵥ v := by
    rw [hSinv, ← hCv, dotProduct_mulVec_transpose, hCinvT, Matrix.mulVec_mulVec,
      Matrix.nonsing_inv_mul (A := C) hCunit, Matrix.one_mulVec]
  have hkey2 : mu ⬝ᵥ mu = v ⬝ᵥ (S *ᵥ v) := by
    rw [← hCv, dotProduct_mulVec_transpose, hCT, Matrix.mulVec_mulVec, hCC]
  rw [hkey, hkey2]
  exact (le_div_iff₀ hlam).mpr (by rw [mul_comm (v ⬝ᵥ v) lam]; exact hbound v)

/-- **Gap 1(b): the Gaussian-mechanism wrapper.** For the multivariate Gaussian mechanism
    with positive-definite covariance `S ⪰ λ·1`, the Rényi divergence between `N(μ, S)` and
    `N(0, S)` is bounded by `(α/2)·‖μ‖²/λ` — the matrix-sensitivity form, obtained from the
    proved Mahalanobis divergence `gaussianRDPMeasure_correlated_of_posDef` and the
    Rayleigh-quotient bound above. -/
theorem gaussianRDPMeasure_mechanism_le (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ)
    (alpha : ℝ) (halpha : alpha ≠ 1) (halpha0 : 0 ≤ alpha)
    (lam : ℝ) (hlam : 0 < lam)
    (hbound : ∀ v : ι → ℝ, lam * (v ⬝ᵥ v) ≤ v ⬝ᵥ (S *ᵥ v)) :
    RenyiDivergenceMeasure (mvGaussianDensityWithMean S hS 0)
        (mvGaussianDensityWithMean S hS mu) alpha (volume : Measure (ι → ℝ))
      ≤ alpha / 2 * ((mu ⬝ᵥ mu) / lam) := by
  rw [gaussianRDPMeasure_correlated_of_posDef S hS mu alpha halpha]
  exact mul_le_mul_of_nonneg_left
    (dotProduct_inv_mulVec_le_of_quadraticForm S hS lam hlam hbound mu) (by linarith)

end RayleighMechanismWrapper

/-- Pointwise log-ratio of the shifted-versus-centred Gaussian densities:
`log (N(0,S)(x) / N(mu,S)(x)) = ½(-(xᵀS⁻¹mu) - (muᵀS⁻¹x) + (muᵀS⁻¹mu))`.

    This is the expansion `log(p/q) = ½((x-mu)ᵀS⁻¹(x-mu) - xᵀS⁻¹x)` with
    `quadraticForm_sub_eq`; no symmetry of `S⁻¹` is used, so the two linear
    terms stay distinct and are handled separately in the integral. -/
theorem log_div_mvGaussianDensityWithMean
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu x : ι → ℝ) :
    Real.log (mvGaussianDensityWithMean S hS 0 x / mvGaussianDensityWithMean S hS mu x)
      = 1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
  have hpos0 : 0 < mvGaussianDensityWithMean S hS 0 x := mvGaussianDensityWithMean_pos S hS 0 x
  have hposmu : 0 < mvGaussianDensityWithMean S hS mu x := mvGaussianDensityWithMean_pos S hS mu x
  have hpref_pos : 0 < (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det) := by
    have hdet : 0 < S.det := Matrix.PosDef.det_pos hS
    positivity
  rw [Real.log_div (ne_of_gt hpos0) (ne_of_gt hposmu)]
  unfold mvGaussianDensityWithMean mvGaussianDensity
  rw [Real.log_mul (ne_of_gt hpref_pos) (Real.exp_pos _).ne',
    Real.log_mul (ne_of_gt hpref_pos) (Real.exp_pos _).ne',
    Real.log_exp, Real.log_exp]
  have hquad := quadraticForm_sub_eq S⁻¹ x mu
  have h0 : (fun i => x i - (0 : ι → ℝ) i) = x := by funext i; simp
  have hmu : (fun i => x i - mu i) = x - mu := by funext i; rfl
  rw [h0, hmu, hquad]
  ring



open scoped RealInnerProductSpace Matrix MatrixOrder

/-!
## Integrability of the Gaussian density times a linear form, and the centred KL identity

The analytic facts needed for the KL identity
`KL(N(0,S) ‖ N(mu,S)) = 1/2 * muᵀS⁻¹mu` are:

* `integrable_gaussian_mul_lin_isotropic` — the isotropic Gaussian density
  `exp(-½ ∑ᵢ yᵢ²)` times a linear form is integrable, from Mathlib's
  one-dimensional Gaussian lemmas (`integrable_mul_exp_neg_mul_sq`,
  `integrable_exp_neg_mul_sq`) and `Integrable.fintype_prod`.
* `integrable_mvGaussianDensity_mul_lin` — the general positive-definite case,
  obtained from the isotropic one by the linear change of variables
  `x ↦ (CFC.sqrt S)⁻¹ x` (the determinant factor carried by
  `Real.map_matrix_volume_pi_eq_smul_volume_pi` and `integrable_smul_measure`).
* `integrable_mvGaussianDensity` — the density itself is integrable (from
  `mvGaussianDensity_integrates_to_one_of_posDef` and nonnegativity).
* `integral_mul_mvGaussianDensityWithMean` /
  `integral_mvGaussianDensityWithMean_component` /
  `integral_mvGaussianDensityWithMean` — the shifted-mean first moment
  `∫ x, N(mu,S)(x) * x dx = mu`, in scalar inner-product, component and vector
  form, proved by translation from `integral_dotProduct_mul_mvGaussianDensity`
  and the normalisation.
* `integral_mul_log_mul_div_centred` — the centred KL identity
  `∫ N(0,S) log(N(0,S)/N(mu,S)) = 1/2 * muᵀS⁻¹mu`, splitting the log-ratio into
  its linear and constant parts via `integral_add` and `integral_const_mul`, using
  `log_div_mvGaussianDensityWithMean`, the mean-zero theorem
  `integral_dotProduct_mul_mvGaussianDensity`, and normalization.
* `gaussianRDPMeasureKL_of_posDef` — the unconditional KL-aware divergence at
  order 1, with no hypothesis on `alpha`.
* `log_div_mvGaussianDensityWithMean_neg` — the same pointwise log-ratio in the
  reversed direction, `log (N(mu,S)/N(0,S))`, i.e. the negation of
  `log_div_mvGaussianDensityWithMean`.
* `integrable_mvGaussianDensityWithMean` / `integrable_mvGaussianDensityWithMean_mul_lin`
  — integrability of the shifted density and of the shifted density times a linear
  functional, by translation from the centred integrability lemmas.
* `integral_mul_log_mul_div_shifted` / `gaussianRDPMeasureKL_of_posDef_shift` —
  the shifted-mean KL identity and its KL-aware wrapper, proved from the negated
  log-ratio, the shifted first moments and the shifted normalisation.
-/

/-- Pointwise log-ratio in the reversed direction:
`log (N(mu,S)(x) / N(0,S)(x)) = ½((xᵀS⁻¹mu) + (muᵀS⁻¹x) - (muᵀS⁻¹mu))`.

This is the negation of `log_div_mvGaussianDensityWithMean`, obtained from
`Real.log_div` applied to both ratios and the positivity of both densities; the
two linear terms stay distinct and no symmetry of `S⁻¹` is used here. -/
theorem log_div_mvGaussianDensityWithMean_neg
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu x : ι → ℝ) :
    Real.log (mvGaussianDensityWithMean S hS mu x / mvGaussianDensityWithMean S hS 0 x)
      = 1 / 2 * ((x ⬝ᵥ (S⁻¹ *ᵥ mu)) + (mu ⬝ᵥ (S⁻¹ *ᵥ x)) - (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
  have hposmu : 0 < mvGaussianDensityWithMean S hS mu x := mvGaussianDensityWithMean_pos S hS mu x
  have hpos0 : 0 < mvGaussianDensityWithMean S hS 0 x := mvGaussianDensityWithMean_pos S hS 0 x
  have hpq : Real.log (mvGaussianDensityWithMean S hS mu x / mvGaussianDensityWithMean S hS 0 x)
      = Real.log (mvGaussianDensityWithMean S hS mu x) - Real.log (mvGaussianDensityWithMean S hS 0 x) :=
    Real.log_div (ne_of_gt hposmu) (ne_of_gt hpos0)
  have hqp : Real.log (mvGaussianDensityWithMean S hS 0 x / mvGaussianDensityWithMean S hS mu x)
      = Real.log (mvGaussianDensityWithMean S hS 0 x) - Real.log (mvGaussianDensityWithMean S hS mu x) :=
    Real.log_div (ne_of_gt hpos0) (ne_of_gt hposmu)
  rw [hpq]
  have hneg : Real.log (mvGaussianDensityWithMean S hS mu x)
        - Real.log (mvGaussianDensityWithMean S hS 0 x)
      = -(Real.log (mvGaussianDensityWithMean S hS 0 x)
          - Real.log (mvGaussianDensityWithMean S hS mu x)) := by
    ring
  rw [hneg, ← hqp, log_div_mvGaussianDensityWithMean S hS mu x]
  ring

theorem integrable_gaussian_mul_lin_isotropic (d : ι → ℝ) :
    Integrable (fun y : ι → ℝ => Real.exp (-(1/2:ℝ) * ∑ i, (y i)^2) * (y ⬝ᵥ d)) volume := by
  have hexp : ∀ y : ι → ℝ, Real.exp (-(1/2:ℝ) * ∑ i, (y i)^2)
      = ∏ j, Real.exp (-(1/2:ℝ) * (y j)^2) := by
    intro y
    rw [show (-(1/2:ℝ) * ∑ i, (y i)^2) = ∑ i, (-(1/2:ℝ) * (y i)^2) by rw [Finset.mul_sum]]
    rw [Real.exp_sum]
  have hsplit : ∀ y : ι → ℝ, Real.exp (-(1/2:ℝ) * ∑ i, (y i)^2) * (y ⬝ᵥ d)
      = ∑ i, d i * (y i * ∏ j, Real.exp (-(1/2:ℝ) * (y j)^2)) := by
    intro y
    rw [hexp y]
    rw [show y ⬝ᵥ d = ∑ i, y i * d i by simp [dotProduct]]
    rw [Finset.mul_sum]
    apply Finset.sum_congr rfl
    intro i _
    ring
  have hfun : (fun y : ι → ℝ => Real.exp (-(1/2:ℝ) * ∑ i, (y i)^2) * (y ⬝ᵥ d))
      = (fun y : ι → ℝ => ∑ i, d i * (y i * ∏ j, Real.exp (-(1/2:ℝ) * (y j)^2))) := by
    funext y
    exact hsplit y
  rw [hfun]
  exact integrable_finset_sum Finset.univ (fun i _ => by
    have hprod : Integrable (fun y : ι → ℝ => y i * ∏ j, Real.exp (-(1/2:ℝ) * (y j)^2)) volume := by
      have hf : Integrable (fun y : ι → ℝ => ∏ j, (if j = i then y j * Real.exp (-(1/2:ℝ) * (y j)^2)
          else Real.exp (-(1/2:ℝ) * (y j)^2))) (Measure.pi (fun _ : ι => volume)) :=
        MeasureTheory.Integrable.fintype_prod (f := fun j (x : ℝ) => if j = i then x * Real.exp (-(1/2:ℝ) * x^2)
          else Real.exp (-(1/2:ℝ) * x^2))
        (fun j => by
          by_cases hji : j = i
          · subst j
            simpa using integrable_mul_exp_neg_mul_sq (b := (1/2:ℝ)) (by norm_num)
          · simpa [hji, one_div] using integrable_exp_neg_mul_sq (b := (1/2:ℝ)) (by norm_num))
      have hprod_eq : ∀ x : ι → ℝ, x i * ∏ j, Real.exp (-(1/2:ℝ) * (x j)^2)
          = ∏ j, (if j = i then x j * Real.exp (-(1/2:ℝ) * (x j)^2)
              else Real.exp (-(1/2:ℝ) * (x j)^2)) := by
        intro x
        have hidx : (∏ j, (if j = i then x j else 1)) = x i := by simp
        rw [← hidx, ← Finset.prod_mul_distrib]
        apply Finset.prod_congr rfl
        intro j _
        by_cases hji : j = i <;> simp [hji]
      convert hf using 2
      rename_i x
      exact hprod_eq x
    exact hprod.const_mul (d i))

theorem integrable_mvGaussianDensity_mul_lin
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (c : ι → ℝ) :
    Integrable (fun x => mvGaussianDensity S hS x * (x ⬝ᵥ c)) volume := by
  let T : Matrix ι ι ℝ := CFC.sqrt S
  have hTmul : T * T = S := by simpa [T] using posDef_sqrt_mul_self S hS
  have hTdet : T.det ≠ 0 := by simpa [T] using posDef_sqrt_det_ne_zero S hS
  have hTherm : T.IsHermitian := by simpa [T] using posDef_sqrt_isHermitian S
  have hTtrans : Tᵀ = T := by simpa [hTherm.eq]
  let C : ℝ := (2 * Real.pi) ^ (-((Fintype.card ι : ℝ) / 2)) / Real.sqrt (S.det)
  have hdens : ∀ x, mvGaussianDensity S hS x
      = C * Real.exp (-(1/2) * ∑ i, ((T⁻¹ *ᵥ x) i)^2) := by
    intro x
    unfold mvGaussianDensity C
    rw [show x ⬝ᵥ S⁻¹ *ᵥ x = ∑ i, ((T⁻¹ *ᵥ x) i)^2 by
      rw [← hTmul]
      exact quadraticForm_inv_mul_eq_sq T hTherm x]
  let g : (ι → ℝ) → ℝ := fun y => C * Real.exp (-(1/2) * ∑ i, (y i)^2) * (y ⬝ᵥ (T *ᵥ c))
  have hg_cont : Continuous g := by unfold g; fun_prop
  have hg : Integrable g volume := by
    have h := integrable_gaussian_mul_lin_isotropic (T *ᵥ c)
    convert h.const_mul C using 1
    ext y
    ring
  have hTcont : Continuous (Matrix.toLin' T⁻¹) := LinearMap.continuous_of_finiteDimensional _
  have hmeasT : Measurable (Matrix.toLin' T⁻¹) := hTcont.measurable
  have hmeasG : Measurable (fun y : ι → ℝ => ‖g y‖ₑ) := by fun_prop
  have htransfer : Integrable (fun x => g ((T⁻¹ *ᵥ x))) volume
      ↔ Integrable g (Measure.map (Matrix.toLin' T⁻¹) volume) := by
    constructor
    · intro h
      refine ⟨hg_cont.aestronglyMeasurable, ?_⟩
      rw [MeasureTheory.HasFiniteIntegral]
      rw [MeasureTheory.lintegral_map hmeasG hmeasT]
      simpa [Matrix.toLin'_apply] using h.2
    · intro h
      refine ⟨(hg_cont.comp hTcont).aestronglyMeasurable, ?_⟩
      rw [MeasureTheory.HasFiniteIntegral]
      rw [show (∫⁻ (a : ι → ℝ), ‖g (T⁻¹ *ᵥ a)‖ₑ ∂volume)
          = ∫⁻ (a : ι → ℝ), ‖g (Matrix.toLin' T⁻¹ a)‖ₑ ∂volume by
        apply lintegral_congr
        intro a
        rw [Matrix.toLin'_apply]]
      change (∫⁻ (a : ι → ℝ), ((fun y : ι → ℝ => ‖g y‖ₑ) ∘ Matrix.toLin' T⁻¹) a < ⊤)
      rw [MeasureTheory.lintegral_comp hmeasG hmeasT]
      exact h.2
  have hdetTinv : T⁻¹.det ≠ 0 := det_inv_ne_zero T hTdet
  have hpush : Measure.map (Matrix.toLin' T⁻¹) volume
      = ENNReal.ofReal |T⁻¹.det⁻¹| • volume :=
    Real.map_matrix_volume_pi_eq_smul_volume_pi (M := T⁻¹) hdetTinv
  have hsmul : Integrable g (Measure.map (Matrix.toLin' T⁻¹) volume) ↔ Integrable g volume := by
    rw [hpush]
    exact integrable_smul_measure
      (ne_of_gt (ENNReal.ofReal_pos.mpr (abs_pos.mpr (inv_ne_zero hdetTinv))))
      ENNReal.ofReal_ne_top
  have hg' : Integrable (fun x => g ((T⁻¹ *ᵥ x))) volume :=
    htransfer.mpr (hsmul.mpr hg)
  have hdot : ∀ x, (T⁻¹ *ᵥ x) ⬝ᵥ (T *ᵥ c) = x ⬝ᵥ c := by
    intro x
    rw [dotProduct_mulVec_transpose T c (T⁻¹ *ᵥ x), hTtrans]
    rw [Matrix.mulVec_mulVec]
    haveI : Invertible T := Matrix.invertibleOfIsUnitDet T (isUnit_iff_ne_zero.mpr hTdet)
    simp
    exact dotProduct_comm c x
  have hfun : (fun x => mvGaussianDensity S hS x * (x ⬝ᵥ c))
      = (fun x => g ((T⁻¹ *ᵥ x))) := by
    funext x
    rw [hdens x]
    dsimp [g]
    rw [hdot x]
  rwa [hfun]

theorem integrable_mvGaussianDensity (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) :
    Integrable (fun x => mvGaussianDensity S hS x) volume := by
  have hcont : Continuous (mvGaussianDensity S hS) := by unfold mvGaussianDensity; fun_prop
  refine ⟨hcont.aestronglyMeasurable, ?_⟩
  rw [MeasureTheory.HasFiniteIntegral]
  have hnonneg : 0 ≤ᵐ[volume] mvGaussianDensity S hS :=
    ae_of_all _ (mvGaussianDensity_nonneg S hS)
  have hmeas : AEStronglyMeasurable (mvGaussianDensity S hS) volume := hcont.aestronglyMeasurable
  have hint := MeasureTheory.integral_eq_lintegral_of_nonneg_ae hnonneg hmeas
  have htoreal : (∫⁻ x, ENNReal.ofReal (mvGaussianDensity S hS x) ∂volume).toReal = 1 := by
    rw [← hint, mvGaussianDensity_integrates_to_one_of_posDef S hS]
  have hne : (∫⁻ x, ENNReal.ofReal (mvGaussianDensity S hS x) ∂volume) ≠ ⊤ := by
    intro h
    rw [h] at htoreal
    simp at htoreal
  have hne' : (∫⁻ x, ‖mvGaussianDensity S hS x‖ₑ ∂volume) ≠ ⊤ := by
    rw [show (∫⁻ x, ‖mvGaussianDensity S hS x‖ₑ ∂volume)
        = ∫⁻ x, ENNReal.ofReal (mvGaussianDensity S hS x) ∂volume by
      apply lintegral_congr
      intro x
      rw [Real.enorm_eq_ofReal_abs, abs_of_nonneg (mvGaussianDensity_nonneg S hS x)]]
    exact hne
  exact lt_of_le_of_ne le_top hne'

/-- The shifted Gaussian density itself is integrable: `Integrable` is preserved by
the measure-preserving translation `x ↦ x - mu`, from the centred density
`integrable_mvGaussianDensity`. -/
theorem integrable_mvGaussianDensityWithMean (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu : ι → ℝ) :
    Integrable (fun x => mvGaussianDensityWithMean S hS mu x) volume := by
  have hmp : MeasurePreserving (fun x : ι → ℝ => x - mu) volume volume :=
    measurePreserving_add_right (μ := volume) (-mu)
  have h := hmp.integrable_comp_of_integrable (integrable_mvGaussianDensity S hS)
  change Integrable (fun x => mvGaussianDensity S hS (x - mu)) volume
  exact h

/-- Integrability of the shifted Gaussian density times a linear functional:
`Integrable (fun x => N(mu,S)(x) * (x ⬝ᵥ c))`.

The translation `x = y + mu` turns the integrand into the centred density times a
linear functional plus a constant, both integrable by
`integrable_mvGaussianDensity_mul_lin` and `integrable_mvGaussianDensity`. -/
theorem integrable_mvGaussianDensityWithMean_mul_lin (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S)
    (mu c : ι → ℝ) :
    Integrable (fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ c)) volume := by
  have hmp : MeasurePreserving (fun x : ι → ℝ => x - mu) volume volume :=
    measurePreserving_add_right (μ := volume) (-mu)
  have h : Integrable (fun y => mvGaussianDensity S hS y * ((y + mu) ⬝ᵥ c)) volume := by
    have h1 : Integrable (fun y => mvGaussianDensity S hS y * (y ⬝ᵥ c)) volume :=
      integrable_mvGaussianDensity_mul_lin S hS c
    have h2 : Integrable (fun y => mvGaussianDensity S hS y * (mu ⬝ᵥ c)) volume := by
      simpa [mul_comm] using (integrable_mvGaussianDensity S hS).const_mul (mu ⬝ᵥ c)
    have hfun : (fun y => mvGaussianDensity S hS y * ((y + mu) ⬝ᵥ c))
        = (fun y => mvGaussianDensity S hS y * (y ⬝ᵥ c)
            + mvGaussianDensity S hS y * (mu ⬝ᵥ c)) := by
      funext y
      simp only [dotProduct, Pi.add_apply, add_mul, Finset.sum_add_distrib]
      ring
    rw [hfun]
    exact Integrable.add h1 h2
  have h' := hmp.integrable_comp_of_integrable h
  have hEq : (fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ c))
      = (fun x => mvGaussianDensity S hS (x - mu) * ((x - mu + mu) ⬝ᵥ c)) := by
    funext x
    simp only [mvGaussianDensityWithMean]
    rw [show ((x - mu) + mu) ⬝ᵥ c = x ⬝ᵥ c by simp]
    rfl
  rw [hEq]
  exact h'

theorem integral_mul_log_mul_div_centred
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS 0 x
        * Real.log (mvGaussianDensityWithMean S hS 0 x / mvGaussianDensityWithMean S hS mu x)
        ∂volume
      = 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  have hlog : ∀ x, mvGaussianDensityWithMean S hS 0 x
        * Real.log (mvGaussianDensityWithMean S hS 0 x / mvGaussianDensityWithMean S hS mu x)
      = mvGaussianDensityWithMean S hS 0 x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    intro x
    rw [log_div_mvGaussianDensityWithMean S hS mu x]
  have hcongr : (∫ x, mvGaussianDensityWithMean S hS 0 x
        * Real.log (mvGaussianDensityWithMean S hS 0 x / mvGaussianDensityWithMean S hS mu x))
      = ∫ x, mvGaussianDensityWithMean S hS 0 x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    apply MeasureTheory.integral_congr_ae
    filter_upwards with x
    exact hlog x
  rw [hcongr]
  have hdens_congr : (∫ x, mvGaussianDensityWithMean S hS 0 x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu))))
      = ∫ x, mvGaussianDensity S hS x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    apply MeasureTheory.integral_congr_ae
    filter_upwards with x
    rw [show mvGaussianDensityWithMean S hS 0 x = mvGaussianDensity S hS x by simp [mvGaussianDensityWithMean]]
  rw [hdens_congr]
  have hSinv_herm : (S⁻¹).IsHermitian := hS.isHermitian.inv
  have hSinv_trans : (S⁻¹)ᵀ = S⁻¹ := by simpa using hSinv_herm.eq
  have hsym : ∀ x, (x ⬝ᵥ (S⁻¹ *ᵥ mu)) = (mu ⬝ᵥ (S⁻¹ *ᵥ x)) := by
    intro x
    rw [dotProduct_mulVec_transpose (S⁻¹) x mu, hSinv_trans]
  have hsplit : ∀ x, mvGaussianDensity S hS x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu)))
      = mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)))
        + mvGaussianDensity S hS x * (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
    intro x
    rw [hsym x]
    ring
  have hfun : (fun x => mvGaussianDensity S hS x
        * (1 / 2 * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)) - (mu ⬝ᵥ (S⁻¹ *ᵥ x)) + (mu ⬝ᵥ S⁻¹ *ᵥ mu))))
      = (fun x => mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)))
          + mvGaussianDensity S hS x * (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    funext x
    exact hsplit x
  rw [hfun]
  have h1 : Integrable (fun x => mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu)))) volume := by
    have h := integrable_mvGaussianDensity_mul_lin S hS (S⁻¹ *ᵥ mu)
    have hfun1 : (fun x => mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu))))
        = (fun x => -(mvGaussianDensity S hS x * (x ⬝ᵥ (S⁻¹ *ᵥ mu)))) := by
      funext x
      rw [mul_neg]
    rw [hfun1]
    exact h.neg
  have h2 : Integrable (fun x => mvGaussianDensity S hS x * (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) volume := by
    simpa [mul_comm] using (integrable_mvGaussianDensity S hS).const_mul (1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))
  rw [MeasureTheory.integral_add h1 h2]
  have hfirst : (∫ x, mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu))) ∂volume) = 0 := by
    rw [show (∫ x, mvGaussianDensity S hS x * (-(x ⬝ᵥ (S⁻¹ *ᵥ mu))) ∂volume)
        = ∫ x, -(mvGaussianDensity S hS x * (x ⬝ᵥ (S⁻¹ *ᵥ mu))) ∂volume by
      apply MeasureTheory.integral_congr_ae
      filter_upwards with x
      rw [mul_neg]]
    rw [MeasureTheory.integral_neg, integral_dotProduct_mul_mvGaussianDensity S hS (S⁻¹ *ᵥ mu)]
    simp
  rw [hfirst]
  rw [MeasureTheory.integral_mul_const]
  rw [mvGaussianDensity_integrates_to_one_of_posDef S hS]
  ring

theorem gaussianRDPMeasureKL_of_posDef
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    renyiDivergenceMeasureKL
      (mvGaussianDensityWithMean S hS 0)
      (mvGaussianDensityWithMean S hS mu)
      1 (volume : Measure (ι → ℝ))
      = 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  unfold renyiDivergenceMeasureKL
  rw [if_pos rfl]
  exact integral_mul_log_mul_div_centred S hS mu


/-! ### Shifted-mean first moment -/

/-- Component identity: the dot product with a standard basis vector picks out the
corresponding coordinate, `x ⬝ᵥ Pi.single j 1 = x j`. -/
private lemma dotProduct_pi_single (x : ι → ℝ) (j : ι) : x ⬝ᵥ Pi.single j 1 = x j := by
  rw [dotProduct]
  rw [Finset.sum_eq_single j]
  · simp
  · intro b _ hb
    simp [Pi.single, hb]
  · intro hn
    exact False.elim (hn (Finset.mem_univ j))

/-- First moment of the shifted Gaussian, scalar inner-product form:
`∫ x, N(mu,S)(x) * (x ⬝ᵥ c) dx = mu ⬝ᵥ c`.

Proved by the translation `x = y + mu`: `mvGaussianDensityWithMean S hS mu (y + mu) =
mvGaussianDensity S hS y`, so the integral splits into the centred mean-zero
`integral_dotProduct_mul_mvGaussianDensity` plus `mu ⬝ᵥ c` times the normalisation
`mvGaussianDensity_integrates_to_one_of_posDef`, with translation invariance supplied
by `integral_comp_sub_right_volume`. -/
theorem integral_mul_mvGaussianDensityWithMean
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu c : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ c) ∂volume = mu ⬝ᵥ c := by
  let f : (ι → ℝ) → ℝ := fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ c)
  have hf : Continuous f := by
    unfold f mvGaussianDensityWithMean mvGaussianDensity
    fun_prop
  have htrans : (∫ x, f (x + mu)) = ∫ x, f x := by
    have h := integral_comp_sub_right_volume f hf (-mu)
    have hfun : (fun x => f (x - -mu)) = (fun x => f (x + mu)) := by
      funext x
      simp
    rw [hfun] at h
    exact h
  have hf' : ∀ x, f (x + mu) = mvGaussianDensity S hS x * ((x + mu) ⬝ᵥ c) := by
    intro x
    unfold f mvGaussianDensityWithMean
    have hsub : (fun i => (x + mu) i - mu i) = x := by
      funext i
      simp
    rw [hsub]
  have hdot : ∀ x, (x + mu) ⬝ᵥ c = (x ⬝ᵥ c) + (mu ⬝ᵥ c) := by
    intro x
    simp only [dotProduct, Pi.add_apply, add_mul]
    rw [Finset.sum_add_distrib]
  have hsplit : ∀ x, mvGaussianDensity S hS x * ((x + mu) ⬝ᵥ c)
      = mvGaussianDensity S hS x * (x ⬝ᵥ c) + mvGaussianDensity S hS x * (mu ⬝ᵥ c) := by
    intro x
    rw [hdot x]
    ring
  rw [← htrans]
  rw [show (fun x => f (x + mu)) = (fun x => mvGaussianDensity S hS x * ((x + mu) ⬝ᵥ c)) from funext hf']
  rw [show (fun x => mvGaussianDensity S hS x * ((x + mu) ⬝ᵥ c))
        = (fun x => mvGaussianDensity S hS x * (x ⬝ᵥ c) + mvGaussianDensity S hS x * (mu ⬝ᵥ c)) from funext hsplit]
  rw [MeasureTheory.integral_add]
  · rw [integral_dotProduct_mul_mvGaussianDensity S hS c]
    rw [MeasureTheory.integral_mul_const]
    rw [mvGaussianDensity_integrates_to_one_of_posDef S hS]
    ring
  · exact integrable_mvGaussianDensity_mul_lin S hS c
  · convert (integrable_mvGaussianDensity S hS).const_mul (mu ⬝ᵥ c) using 1
    ext x
    ring

/-- Component form of the shifted-mean first moment:
`∫ x, N(mu,S)(x) * x j dx = mu j`. -/
theorem integral_mvGaussianDensityWithMean_component
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) (j : ι) :
    ∫ x, mvGaussianDensityWithMean S hS mu x * x j ∂volume = mu j := by
  have h := integral_mul_mvGaussianDensityWithMean S hS mu (Pi.single j 1)
  rw [show (fun x => mvGaussianDensityWithMean S hS mu x * x j)
        = (fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ Pi.single j 1)) from
      funext (fun x => by rw [dotProduct_pi_single])]
  rw [h]
  rw [dotProduct_pi_single]

/-- Vector form of the shifted-mean first moment:
`∫ x, N(mu,S)(x) • x dx = mu`.

The Bochner integral is taken componentwise via `MeasureTheory.eval_integral`; the
integrability of the vector-valued integrand follows from the centred linear-form
integrability `integrable_mvGaussianDensity_mul_lin`, additivity `Integrable.add`,
and measure preservation of the translation
`MeasurePreserving.integrable_comp_of_integrable`. -/
theorem integral_mvGaussianDensityWithMean
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x • x ∂volume = mu := by
  have hφ : Integrable (fun x => mvGaussianDensityWithMean S hS mu x • x) volume := by
    have htrans_mp : MeasurePreserving (fun x : ι → ℝ => x - mu) volume volume :=
      measurePreserving_add_right (μ := volume) (-mu)
    have hg : Integrable (fun y => mvGaussianDensity S hS y • (y + mu)) volume := by
      rw [integrable_pi_iff]
      intro j
      have h1 : Integrable (fun y => mvGaussianDensity S hS y * (y ⬝ᵥ Pi.single j 1)) volume :=
        integrable_mvGaussianDensity_mul_lin S hS (Pi.single j 1)
      have h2 : Integrable (fun y => mvGaussianDensity S hS y * mu j) volume := by
        convert (integrable_mvGaussianDensity S hS).const_mul (mu j) using 1
        ext y
        ring
      have hfun : (fun y => (mvGaussianDensity S hS y • (y + mu)) j)
          = (fun y => mvGaussianDensity S hS y * (y ⬝ᵥ Pi.single j 1))
            + (fun y => mvGaussianDensity S hS y * mu j) := by
        funext y
        simp only [Pi.smul_apply, Pi.add_apply]
        rw [dotProduct_pi_single]
        ring
      rw [hfun]
      exact Integrable.add h1 h2
    have hshift : Integrable (fun x => mvGaussianDensity S hS (x - mu) • (x - mu + mu)) volume :=
      htrans_mp.integrable_comp_of_integrable hg
    have hfun_eq : (fun x => mvGaussianDensityWithMean S hS mu x • x)
        = (fun x => mvGaussianDensity S hS (x - mu) • (x - mu + mu)) := by
      funext x
      simp only [mvGaussianDensityWithMean]
      congr 1
      funext i
      simp
    rwa [hfun_eq]
  ext j
  rw [MeasureTheory.eval_integral (integrable_pi_iff.mp hφ) j]
  simp only [Pi.smul_apply]
  exact integral_mvGaussianDensityWithMean_component S hS mu j






/-! ### The shifted-mean KL identity -/

/-- The shifted-mean KL identity:
`∫ x, N(mu,S)(x) * log (N(mu,S)(x) / N(0,S)(x)) dx = 1/2 * muᵀS⁻¹mu`.

This is `KL(N(mu,S) ‖ N(0,S))`, the reverse of the centred identity
`integral_mul_log_mul_div_centred` (which computes `KL(N(0,S) ‖ N(mu,S))`).  The
proof negates the pointwise log-ratio `log_div_mvGaussianDensityWithMean_neg`, then
integrates against `N(mu,S)`: the two linear terms are the shifted first moments
`integral_mul_mvGaussianDensityWithMean` (each equal to `muᵀS⁻¹mu`) and the
constant term is the normalisation
`mvGaussianDensityWithMean_integrates_to_one_of_posDef`, giving
`1/2*(muᵀS⁻¹mu + muᵀS⁻¹mu - muᵀS⁻¹mu) = 1/2*(muᵀS⁻¹mu)`. -/
theorem integral_mul_log_mul_div_shifted
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    ∫ x, mvGaussianDensityWithMean S hS mu x
        * Real.log (mvGaussianDensityWithMean S hS mu x / mvGaussianDensityWithMean S hS 0 x)
        ∂volume
      = 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  have hlog : ∀ x, mvGaussianDensityWithMean S hS mu x
        * Real.log (mvGaussianDensityWithMean S hS mu x / mvGaussianDensityWithMean S hS 0 x)
      = mvGaussianDensityWithMean S hS mu x
        * (1 / 2 * ((x ⬝ᵥ (S⁻¹ *ᵥ mu)) + (mu ⬝ᵥ (S⁻¹ *ᵥ x)) - (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    intro x
    rw [log_div_mvGaussianDensityWithMean_neg S hS mu x]
  have hcongr : (∫ x, mvGaussianDensityWithMean S hS mu x
        * Real.log (mvGaussianDensityWithMean S hS mu x / mvGaussianDensityWithMean S hS 0 x))
      = ∫ x, mvGaussianDensityWithMean S hS mu x
        * (1 / 2 * ((x ⬝ᵥ (S⁻¹ *ᵥ mu)) + (mu ⬝ᵥ (S⁻¹ *ᵥ x)) - (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    apply MeasureTheory.integral_congr_ae
    filter_upwards with x
    exact hlog x
  rw [hcongr]
  have hSinv_herm : (S⁻¹).IsHermitian := hS.isHermitian.inv
  have hSinv_trans : (S⁻¹)ᵀ = S⁻¹ := by simpa using hSinv_herm.eq
  have hsym : ∀ x, (x ⬝ᵥ (S⁻¹ *ᵥ mu)) = (mu ⬝ᵥ (S⁻¹ *ᵥ x)) := by
    intro x
    rw [dotProduct_mulVec_transpose (S⁻¹) x mu, hSinv_trans]
  have hsplit : ∀ x, mvGaussianDensityWithMean S hS mu x
        * (1 / 2 * ((x ⬝ᵥ (S⁻¹ *ᵥ mu)) + (mu ⬝ᵥ (S⁻¹ *ᵥ x)) - (mu ⬝ᵥ S⁻¹ *ᵥ mu)))
      = mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ (S⁻¹ *ᵥ mu))
        + mvGaussianDensityWithMean S hS mu x * (-(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) := by
    intro x
    rw [hsym x]
    ring
  have hfun : (fun x => mvGaussianDensityWithMean S hS mu x
        * (1 / 2 * ((x ⬝ᵥ (S⁻¹ *ᵥ mu)) + (mu ⬝ᵥ (S⁻¹ *ᵥ x)) - (mu ⬝ᵥ S⁻¹ *ᵥ mu))))
      = (fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ (S⁻¹ *ᵥ mu))
          + mvGaussianDensityWithMean S hS mu x * (-(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)))) := by
    funext x
    exact hsplit x
  rw [hfun]
  have h1 : Integrable (fun x => mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ (S⁻¹ *ᵥ mu))) volume :=
    integrable_mvGaussianDensityWithMean_mul_lin S hS mu (S⁻¹ *ᵥ mu)
  have h2 : Integrable (fun x => mvGaussianDensityWithMean S hS mu x
        * (-(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)))) volume := by
    simpa [mul_comm] using
      (integrable_mvGaussianDensityWithMean S hS mu).const_mul (-(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)))
  rw [MeasureTheory.integral_add h1 h2]
  have hfirst : (∫ x, mvGaussianDensityWithMean S hS mu x * (x ⬝ᵥ (S⁻¹ *ᵥ mu)) ∂volume)
      = mu ⬝ᵥ (S⁻¹ *ᵥ mu) :=
    integral_mul_mvGaussianDensityWithMean S hS mu (S⁻¹ *ᵥ mu)
  have hconst : (∫ x, mvGaussianDensityWithMean S hS mu x
        * (-(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu))) ∂volume)
      = -(1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)) := by
    rw [MeasureTheory.integral_mul_const]
    rw [mvGaussianDensityWithMean_integrates_to_one_of_posDef S hS mu]
    ring
  rw [hfirst, hconst]
  ring

/-- The KL-aware divergence at order 1 from the shifted Gaussian to the centred one,
with no hypothesis on `alpha`: `KL(N(mu,S) ‖ N(0,S)) = 1/2 * muᵀS⁻¹mu`. -/
theorem gaussianRDPMeasureKL_of_posDef_shift
    (S : Matrix ι ι ℝ) (hS : Matrix.PosDef S) (mu : ι → ℝ) :
    renyiDivergenceMeasureKL
      (mvGaussianDensityWithMean S hS mu)
      (mvGaussianDensityWithMean S hS 0)
      1 (volume : Measure (ι → ℝ))
      = 1 / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu) := by
  unfold renyiDivergenceMeasureKL
  rw [if_pos rfl]
  exact integral_mul_log_mul_div_shifted S hS mu


/-- Inner product self-positivity (real): `star v ⬝ᵥ v > 0` when `v ≠ 0`. -/
theorem star_dotProduct_self_pos {ι : Type*} [Fintype ι] (v : ι → ℝ) (hv : v ≠ 0) :
    0 < star v ⬝ᵥ v := by
  rw [dotProduct]
  change 0 < ∑ i, v i * v i
  rw [show (∑ i, v i * v i) = ∑ i, (v i) ^ 2 from by
    apply Finset.sum_congr rfl; intro j _; rw [pow_two]]
  obtain ⟨i, hi⟩ : ∃ i, v i ≠ 0 := by
    by_contra h
    apply hv
    funext i
    by_contra hi'
    exact h ⟨i, hi'⟩
  exact lt_of_lt_of_le (sq_pos_of_ne_zero hi)
    (Finset.single_le_sum (fun j _ => sq_nonneg (v j)) (Finset.mem_univ i))

/-- The identity matrix is positive definite. -/
theorem posDef_one {ι : Type*} [Fintype ι] [DecidableEq ι] :
    Matrix.PosDef (1 : Matrix ι ι ℝ) := by
  refine Matrix.PosDef.of_dotProduct_mulVec_pos Matrix.isHermitian_one ?_
  intro v hv
  simpa [Matrix.one_mulVec] using star_dotProduct_self_pos v hv

/-- `σ² • 1` is positive definite for `σ ≠ 0`. -/
theorem posDef_smul_one {ι : Type*} [Fintype ι] [DecidableEq ι]
    (σ : ℝ) (hσ : σ ≠ 0) : Matrix.PosDef (σ ^ 2 • (1 : Matrix ι ι ℝ)) :=
  Matrix.PosDef.smul (posDef_one) (by positivity : 0 < σ ^ 2)

/-- **Isotropic specialization of the correlated Gaussian RDP** (Gap 1).

From `gaussianRDPMeasure_correlated_of_posDef` with `S = σ² • 1`,
`D_α(N(μ, σ²I) ‖ N(0, σ²I)) = α/2 · μᵀ(σ²I)⁻¹μ = α‖μ‖₂² / (2σ²)` — the
multivariate isotropic case of Bun–Steinke (TCC 2016) Lemma 17, and the base case
for the vector/matrix-valued mechanism wrapper (where `λ_min(σ²I) = σ²`).
-/
theorem gaussianRDPMeasure_isotropic
    {ι : Type*} [Fintype ι] [DecidableEq ι]
    (σ : ℝ) (hσ : σ ≠ 0) (mu : ι → ℝ) (alpha : ℝ) (halpha : alpha ≠ 1) :
    RenyiDivergenceMeasure
      (mvGaussianDensityWithMean (σ ^ 2 • (1 : Matrix ι ι ℝ)) (posDef_smul_one σ hσ) 0)
      (mvGaussianDensityWithMean (σ ^ 2 • (1 : Matrix ι ι ℝ)) (posDef_smul_one σ hσ) mu)
      alpha (volume : Measure (ι → ℝ))
    = alpha * (∑ i, mu i ^ 2) / (2 * σ ^ 2) := by
  have hmain := gaussianRDPMeasure_correlated_of_posDef
      (σ ^ 2 • (1 : Matrix ι ι ℝ)) (posDef_smul_one σ hσ) mu alpha halpha
  haveI hinvK : Invertible (σ ^ 2) := ⟨(σ ^ 2)⁻¹, by field_simp [pow_ne_zero 2 hσ], by field_simp [pow_ne_zero 2 hσ]⟩
  have hunit : IsUnit (1 : Matrix ι ι ℝ).det := by simp [Matrix.det_one]
  have hinv : (σ ^ 2 • (1 : Matrix ι ι ℝ))⁻¹ = (σ ^ 2)⁻¹ • (1 : Matrix ι ι ℝ) := by
    rw [Matrix.inv_smul (A := (1 : Matrix ι ι ℝ)) (σ ^ 2) hunit]
    simp
  rw [hinv] at hmain
  have hquad : mu ⬝ᵥ ((σ ^ 2)⁻¹ • (1 : Matrix ι ι ℝ)) *ᵥ mu = (σ ^ 2)⁻¹ * (mu ⬝ᵥ mu) := by
    simp [Matrix.smul_mulVec, Matrix.one_mulVec, dotProduct, Finset.mul_sum,
      mul_assoc, mul_comm, mul_left_comm]
  rw [hquad] at hmain
  have hmu : mu ⬝ᵥ mu = ∑ i, mu i ^ 2 := by
    simp [dotProduct, pow_two]
  rw [hmu] at hmain
  have hσ2inv : (σ ^ 2)⁻¹ = 1 / σ ^ 2 := by rw [one_div]
  rw [hσ2inv] at hmain
  rw [hmain]
  field_simp [hσ]

end LeanFormalization
