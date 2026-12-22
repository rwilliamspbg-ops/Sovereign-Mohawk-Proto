import Mathlib

open MeasureTheory

/-
! Gap 1(a) multivariate — Phase 1 prototype: the standard-Gaussian density.

Goal (Phase 1): for a finite-dimensional real normed space `E`
(`[NormedAddCommGroup E] [NormedSpace ℝ E] [FiniteDimensional ℝ E]
 [MeasurableSpace E] [BorelSpace E]`), prove

  `stdGaussian E = (volume : Measure E).withDensity standardGaussianDensity`

where `standardGaussianDensity (y : E) = (2 * Real.pi) ^ (-(finrank ℝ E : ℝ) / 2)
  * Real.exp (-‖y‖ ^ 2 / 2)`.

This lets the project's density-vs-volume Rényi divergence talk directly to
Mathlib's `stdGaussian` / `multivariateGaussian` measures (Phase 2 extends to
`multivariateGaussian μ S` with positive-definite `S` via the affine map
`x ↦ μ + √S x`).

Verified against this Mathlib pin (mathlib in `proofs/.lake/packages/mathlib`):

  * `stdGaussian E` is DEFINED as
      `(Measure.pi (fun _ : Fin (finrank ℝ E) => gaussianReal 0 1)).map
        (fun x => ∑ i, x i • stdOrthonormalBasis ℝ E i)`
    (Multivariate.lean:66) — i.e. the product of 1-D standard Gaussians pushed
    forward by the orthonormal-basis linear isometry.
  * `gaussianReal μ v = volume.withDensity (gaussianPDF μ v)` (Real.lean:204) —
    the 1-D density is the definition, so the pi-density step has a base case.
  * Change of variables is available in integral form:
    `map_withDensity_abs_det_fderiv_eq_addHaar` and
    `integral_image_eq_integral_abs_det_fderiv_smul` (Jacobian.lean).

First blocker (verified): there is NO existing `Measure.pi`-of-withDensity
(density-of-a-product) lemma in Mathlib (`volume_pi` covers `volume` only), and no
direct "push a density under a linear map" lemma — the Jacobian theorems are
integral forms. So the plan must BUILD, not invoke, the following three pieces:

  (P1) pi-density: `Measure.pi (fun _ => volume.withDensity (gaussianPDF 0 1))
       = volume.withDensity (fun x => ∏ i, gaussianPDF 0 1 (x i))`.
  (P2) linear-isometry density transform: for the orthonormal-basis isometry `e`,
       `map e (volume.withDensity f) = volume.withDensity (f ∘ e.symm)`
       (`|det| = 1`), derived from the integral CoV (agree on measurable sets).
  (P3) radial identity: `∏ i, gaussianPDF 0 1 (e.symm y i)
       = (2π)^(-n/2) · exp(-‖y‖²/2)` (orthonormal sum-of-squares + exp-product).

Phase 1 = P1 + P2 + P3 ⇒ `stdGaussian_eq_volume_withDensity`. Phase 2 adds the
affine/`CFC.sqrt` determinant step for `multivariateGaussian μ S` (positive
definite). Degenerate (PSD, singular-density) case is a separate, harder follow-up.

This file is a scoping/prototype document (no unproven theorems — nothing here uses
unsound-placeholder tactics or `native_decide`). The proofs of P1–P3 are the remaining work.

P1 proof plan (recorded, not proven): the two measures agree on every product box
`pi univ s` (`Measure.pi_pi_aux` for the LHS, `withDensity_apply'` + the finite-product
integral factorization for the RHS), and product boxes form a generating pi-system
(so `Measure.ext` via a generating pi-system applies). **The crux sub-lemma is the
finite-product integral factorization** `∫ x in pi univ s, ∏ i, f i (x i) ∂volume =
∏ i, ∫ x i in s i, f i (x i) ∂volume`, which is NOT a ready Mathlib lemma and must be
built before P1 can be completed.
-/

/-!
**P1 factorization — key finding (this session).**

The binary Fubini lemma is available: `integral_prod` at
`Mathlib/MeasureTheory/Integral/Prod.lean:494`,
`∫ z, f z ∂μ.prod ν = ∫ x, ∫ y, f (x, y) ∂ν ∂μ`.

So the finite-product integral factorization
`∫ x in pi univ s, ∏ i, f i (x i) ∂volume = ∏ i, ∫ x i in s i, f i (x i) ∂volume`
is provable by induction on the finite index type, splitting off one coordinate at a time
(`∀ i : ι ∪ {a}, α i ≃ (∀ i : ι, α i) × α a` via `Pi.cons`), using `volume_pi` (volume on
the product = `Measure.pi volume`) and `Measure.pi_pi_aux` for the box form. The box form
follows from the general integral form via indicators `∏ i, indicator (s i) (x i)`.

This is a scoping note; the induction proof itself is the remaining work.
-/

/-! **P1 factorization - binary case via `integral_prod` (two spaces).** -/

theorem integral_prod_factorization {α β : Type} [MeasurableSpace α] [MeasurableSpace β]
    (μ : Measure α) [SFinite μ] (ν : Measure β) [SFinite ν]
    (f0 : α → ℝ) (f1 : β → ℝ)
    (hf : Integrable (fun z : α × β => f0 z.1 * f1 z.2) (μ.prod ν)) :
    (∫ z : α × β, (f0 z.1 * f1 z.2) ∂(μ.prod ν))
      = (∫ x, f0 x ∂μ) * (∫ y, f1 y ∂ν) := by
  rw [integral_prod (μ := μ) (ν := ν) (fun z : α × β => f0 z.1 * f1 z.2) hf]
  have hinner : (∫ x, (∫ y, f0 x * f1 y ∂ν) ∂μ)
      = ∫ x, f0 x * (∫ y, f1 y ∂ν) ∂μ := by
    apply integral_congr_ae
    filter_upwards
    intro x
    rw [integral_const_mul]
  rw [hinner]
  have houter : (∫ x, f0 x * (∫ y, f1 y ∂ν) ∂μ)
      = (∫ y, f1 y ∂ν) * ∫ x, f0 x ∂μ := by
    calc (∫ x, f0 x * (∫ y, f1 y ∂ν) ∂μ)
        = ∫ x, (∫ y, f1 y ∂ν) * f0 x ∂μ := by
          apply integral_congr_ae
          filter_upwards
          intro x
          rw [mul_comm]
      _ = (∫ y, f1 y ∂ν) * ∫ x, f0 x ∂μ := integral_const_mul _ _
  rw [houter, mul_comm]

/-! **P1 factorization - Fin n by induction (lemmas pinned, step proof scoped).**

Pinned sub-lemmas (located this session):
  * `measurePreserving_piFinSuccAbove` (MeasureTheory/Constructions/Pi.lean:815):
    for `μ : Fin (n+1) → Measure _`, `MeasurePreserving (MeasurableEquiv.piFinSuccAbove α i)
    (Measure.pi μ) ((μ i).prod (Measure.pi fun j => μ (i.succAbove j)))` — splits the
    product measure at coordinate `i` (take `i = last n`, constant `μ`).
  * `snocEquiv` (Data/Fin/Tuple/Basic.lean:706): `α (last n) × (∀ i, α (castSucc i)) ≃ ∀ i, α i`
    — the `Fin (n+1) → α ≃ (Fin n → α) × α` equivalence (with `Equiv.swap`/reindex for order).

Induction structure (step `n → n+1`, `i = last n`):
  1. rewrite `Measure.pi (fun _ : Fin (n+1) => μ)` to `μ.prod (Measure.pi (fun _ : Fin n => μ))`
     via `measurePreserving_piFinSuccAbove` (+ `pi_map_piCongrLeft` for the succAbove reindex);
  2. move the integral across `MeasurableEquiv.piFinSuccAbove` (integral commutation for a
     measurable equivalence — exact lemma name to pin: `MeasurePreserving.integral_map`/`integral_map`);
  3. integrand becomes `f last z.1 * (∏ j : Fin n, f (last.succAbove j) z.2 j)`;
  4. apply the generalized binary lemma to `μ.prod (Measure.pi (Fin n → μ))` with
     `f0 = f last` and `f1 = (fun g : Fin n → α => ∏ j, f (last.succAbove j) (g j))`;
  5. apply the induction hypothesis to the `Fin n` product (with `f' j = f (last.succAbove j)`);
  6. reindex the `Fin n` products back via `last.succAbove`/`snocEquiv` to `∏ i : Fin (n+1), ...`
     and `∏ i : Fin n, ...`.
Base `n = 0`: empty product / singleton (simp).

This is a scoping note; the step proof (steps 2/4/5/6) is the remaining work.
-/
