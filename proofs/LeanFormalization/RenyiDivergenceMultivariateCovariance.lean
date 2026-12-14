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

Together these are exactly the missing infrastructure named in
`docs/MAJOR_WIN_PLAN.md` A.3 and the P1.1 density/link/normalization: the
`det` change-of-variables layer, the packaged quadratic-form Gaussian integral,
the `Matrix.PosDef`-explicit density, and its `B*B` normalization.

## Scope, stated openly

* The quadratic form is written as `∑ᵢ ((B *ᵥ x)ᵢ)²`, i.e. the Gram matrix
  `Q = Bᵀ * B`. Re-expressing it as `x ⬝ᵥ Q *ᵥ x` is a finite-sum
  rearrangement that is **not** carried out here; nothing in this file states
  the correlated Rényi divergence.
* The `B*B` link is proved for invertible Hermitian `B`. For a general
  `Matrix.PosDef S` *without* a supplied `B` with `S = B*B`, the normalization
  is not proved: this Mathlib has
  `CFC.exists_sqrt_of_isSelfAdjoint_of_quasispectrumRestricts` (existence) and
  `Matrix.PosSemidef.det_sqrt`, but no `Matrix.PosDef.sqrt`,
  `ContinuousFunctionalCalculus.sqrt_mul_sqrt_self`, `sq_sqrt`, or `mul_self`
  lemma for `CFC.sqrt`, so `S = (CFC.sqrt S) * (CFC.sqrt S)` is not closed.
  The determinant link `(CFC.sqrt S).det = RCLike.sqrt S.det` exists in
  Mathlib via `Matrix.PosSemidef.det_sqrt`, but this build fails to synthesize
  the matrix order instance needed to state it as a declaration, so it is
  recorded here rather than postulated.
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

**Limits.** The normalization for a general `Matrix.PosDef S` *without* a
supplied `B` with `S = B*B` is not proved: this Mathlib has
`CFC.exists_sqrt_of_isSelfAdjoint_of_quasispectrumRestricts` (existence) and
`Matrix.PosSemidef.det_sqrt`, but no `Matrix.PosDef.sqrt`,
`ContinuousFunctionalCalculus.sqrt_mul_sqrt_self`, `sq_sqrt`, or `mul_self`
lemma for `CFC.sqrt`, so the instantiation `S = (CFC.sqrt S) * (CFC.sqrt S)`
is not closed. The shifted density and its translation-invariance lemma are proved below, and
`mvGaussianDensityWithMean_diagonal_eq_prodDensityM` plus
`gaussianRDPMeasure_diagonal_recovered` recover `gaussianRDPMeasure_diagonal`
from them by reusing the scalar `gaussianRDP_integral`. The correlated
Rényi divergence `D_α = (α/2) μᵀS⁻¹μ` is **not** proved here: the diagonal
factorisation used above is specific to a diagonal covariance, and the general
correlated case still needs a `Matrix.PosDef S` without a supplied `B*B`
factorization (see the first bullet under "Scope, stated openly").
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
    for `CFC.sqrt`. -/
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

end LeanFormalization
