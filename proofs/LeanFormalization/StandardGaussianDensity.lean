import Mathlib

open MeasureTheory
open scoped ENNReal
open scoped BigOperators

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

/-! **P1 factorization - Fin n by induction (lemmas pinned; step proof scoped).**

Pinned sub-lemmas (located this session):
  * `measurePreserving_piFinSuccAbove` (MeasureTheory/Constructions/Pi.lean:815):
    `MeasurePreserving (MeasurableEquiv.piFinSuccAbove α i) (Measure.pi μ)
    ((μ i).prod (Measure.pi fun j => μ (i.succAbove j)))` — splits the product measure.
  * `snocEquiv` (Data/Fin/Tuple/Basic.lean:706) — the `Fin (n+1)→α ≃ (Fin n→α)×α` equivalence.
  * `integral_map` (MeasureTheory/Integral/Bochner/Basic.lean:1084):
    `∫ b, f b ∂(map φ μ) = ∫ a, f (φ a) ∂μ` for `AEMeasurable φ μ` — the integral
    commutation through the measurable equivalence (`piFinSuccAbove`).

Induction structure (step `n → n+1`, `i = last n`): split Measure.pi (step 1), move the
integral across piFinSuccAbove via integral_map (step 2), integrand becomes
`f last z.1 * (∏ j : Fin n, f (last.succAbove j) z.2 j)`, apply the generalized binary
lemma to `μ.prod (Measure.pi (Fin n → μ))` with `f0 = f last`, `f1 = ∏ j, f (last.succAbove j)`,
apply IH to the Fin n product (`f' j = f (last.succAbove j)`), then reindex the `Fin n`
products via `last.succAbove`/`snocEquiv` and derive the combined Integrable from `hf`.
Base `n = 0`: empty product / singleton (simp).

This is a scoping note (no unproven theorem, no placeholders). The step proof (steps 1-6,
with the reindexing and the Integrable derivation) is the remaining work.
-/
/-! **P1 factorization - Fin n (and general finite type).** Mathlib already has this
induction proven — `integral_fin_nat_prod_eq_prod` (MeasureTheory/Integral/Pi.lean:79),
and the general-finite-type `integral_fintype_prod_eq_prod` (Pi.lean:104) — via the
`measurePreserving_piFinSuccAbove μ 0` + `integral_comp'` + `Fin.prod_univ_succ`/
`Fin.insertNth_zero` route. Our Fin n theorem is a direct corollary (constant measure). -/

theorem integral_prod_factorization_fin {α : Type} [MeasurableSpace α]
    (μ : Measure α) [SigmaFinite μ] (n : ℕ) (f : Fin n → α → ℝ) :
    (∫ z : Fin n → α, (∏ i, f i (z i)) ∂(Measure.pi (fun _ : Fin n => μ)))
      = ∏ i, ∫ x, f i x ∂μ :=
  integral_fin_nat_prod_eq_prod (μ := fun _ : Fin n => μ) (f := f)

/-- General finite type `ι` version (Mathlib's `integral_fintype_prod_eq_prod`). -/
theorem integral_prod_factorization_fintype {ι : Type*} [Fintype ι] [DecidableEq ι]
    {α : Type} [MeasurableSpace α] (μ : Measure α) [SigmaFinite μ] (f : ι → α → ℝ) :
    (∫ z : ι → α, (∏ i, f i (z i)) ∂(Measure.pi (fun _ : ι => μ)))
      = ∏ i, ∫ x, f i x ∂μ :=
  integral_fintype_prod_eq_prod (μ := fun _ : ι => μ) (f := f)

/-! **P1 — ENNReal (ℝ≥0∞) binary lintegral factorization** (Tonelli + const pull-out). -/

theorem lintegral_prod_factorization {α β : Type*} [MeasurableSpace α] [MeasurableSpace β]
    (μ : Measure α) (ν : Measure β) [SigmaFinite μ] [SigmaFinite ν]
    (f0 : α → ℝ≥0∞) (f1 : β → ℝ≥0∞) (hf0 : Measurable f0) (hf1 : Measurable f1) :
    (∫⁻ z : α × β, (f0 z.1 * f1 z.2) ∂(μ.prod ν))
      = (∫⁻ x, f0 x ∂μ) * (∫⁻ y, f1 y ∂ν) := by
  have hf : AEMeasurable (fun z : α × β => f0 z.1 * f1 z.2) (μ.prod ν) :=
    (Measurable.mul (hf0.comp measurable_fst) (hf1.comp measurable_snd)).aemeasurable
  rw [lintegral_prod (fun z : α × β => f0 z.1 * f1 z.2) hf]
  have hinner : (∫⁻ x, ∫⁻ y, f0 x * f1 y ∂ν ∂μ)
      = ∫⁻ x, f0 x * (∫⁻ y, f1 y ∂ν) ∂μ := by
    apply lintegral_congr_ae
    filter_upwards
    intro x
    rw [lintegral_const_mul _ hf1]
  rw [hinner]
  have houter : (∫⁻ x, f0 x * (∫⁻ y, f1 y ∂ν) ∂μ)
      = (∫⁻ y, f1 y ∂ν) * ∫⁻ x, f0 x ∂μ := by
    calc (∫⁻ x, f0 x * (∫⁻ y, f1 y ∂ν) ∂μ)
        = ∫⁻ x, (∫⁻ y, f1 y ∂ν) * f0 x ∂μ := by
          apply lintegral_congr_ae
          filter_upwards
          intro x
          rw [mul_comm]
      _ = (∫⁻ y, f1 y ∂ν) * ∫⁻ x, f0 x ∂μ := lintegral_const_mul _ hf0
  rw [houter, mul_comm]

/-! **P1 helper — measurability of a Finset/Fin product of measurable functions.** -/

theorem measurable_finset_prod {n : ℕ} {E : Fin n → Type*} [∀ i, MeasurableSpace (E i)]
    {f : (i : Fin n) → E i → ℝ≥0∞} (hf : ∀ i, Measurable (f i))
    (s : Finset (Fin n)) :
    Measurable (fun (x : (i : Fin n) → E i) => Finset.prod s (fun i => f i (x i))) := by
  induction s using Finset.induction_on with
  | empty => simp
  | insert k s hk ih =>
      simp only [Finset.prod_insert hk]
      exact Measurable.mul ((hf k).comp (measurable_pi_apply k)) ih

theorem measurable_fin_prod {n : ℕ} {E : Fin n → Type*} [∀ i, MeasurableSpace (E i)]
    {f : (i : Fin n) → E i → ℝ≥0∞} (hf : ∀ i, Measurable (f i)) :
    Measurable (fun (x : (i : Fin n) → E i) => Finset.prod Finset.univ (fun i => f i (x i))) :=
  measurable_finset_prod hf Finset.univ

/-! **P1 — ENNReal Fin n lintegral factorization** (mirrors Mathlib's ℝ proof,
Integral/Pi.lean:79-97, with `lintegral`, the binary lemma, and `measurable_fin_prod`
for tail measurability). -/

theorem lintegral_fin_nat_prod_eq_prod {n : ℕ} {E : Fin n → Type*}
    [∀ i, MeasurableSpace (E i)] (μ : (i : Fin n) → Measure (E i)) [∀ i, SigmaFinite (μ i)]
    (f : (i : Fin n) → E i → ℝ≥0∞) (hf : ∀ i, Measurable (f i)) :
    ∫⁻ x : (i : Fin n) → E i, ∏ i, f i (x i) ∂(Measure.pi μ)
      = ∏ i, ∫⁻ x, f i x ∂(μ i) := by
  induction n with
  | zero => simp
  | succ n n_ih =>
      have tail_meas : Measurable (fun x : (j : Fin n) → E ((0 : Fin (n + 1)).succAbove j) =>
          ∏ j : Fin n, f ((0 : Fin (n + 1)).succAbove j) (x j)) :=
        measurable_fin_prod (fun j => hf ((0 : Fin (n + 1)).succAbove j))
      calc
        _ = ∫⁻ x : E 0 × ((j : Fin n) → E ((0 : Fin (n + 1)).succAbove j)),
              f 0 x.1 * ∏ j : Fin n, f ((0 : Fin (n + 1)).succAbove j) (x.2 j)
                ∂((μ 0).prod (Measure.pi (fun j => μ ((0 : Fin (n + 1)).succAbove j)))) := by
          rw [MeasurePreserving.lintegral_map_equiv
              (fun w : E 0 × ((j : Fin n) → E ((0 : Fin (n + 1)).succAbove j)) =>
                f 0 w.1 * ∏ j : Fin n, f ((0 : Fin (n + 1)).succAbove j) (w.2 j))
              (MeasurableEquiv.piFinSuccAbove (fun i : Fin (n + 1) => E i) 0)
              (measurePreserving_piFinSuccAbove μ 0)]
          rw [MeasurableEquiv.piFinSuccAway_apply]
          congr 1
          funext x
          have h : (Fin.consEquiv (fun i => E i)).symm x =
              (x 0, fun j : Fin n => x j.succ) := by
            ext i <;> simp [Fin.consEquiv_apply, Fin.cons, Fin.snoc, Fin.tail]
          simp [h, Fin.prod_univ_succ, Fin.succAbove_zero_apply,
            Fin.consEquiv_apply, Fin.cons, Fin.snoc]
        _ = (∫⁻ x, f 0 x ∂μ 0)
              * ∏ j : Fin n, ∫⁻ (x : E ((0 : Fin (n + 1)).succAbove j)), f ((0 : Fin (n + 1)).succAbove j) x ∂(μ ((0 : Fin (n + 1)).succAbove j)) := by
          rw [lintegral_prod_factorization (μ := μ 0)
                (ν := Measure.pi (fun j => μ ((0 : Fin (n + 1)).succAbove j)))
                (f0 := f 0)
                (f1 := fun y : ((j : Fin n) → E ((0 : Fin (n + 1)).succAbove j)) =>
                  ∏ j, f ((0 : Fin (n + 1)).succAbove j) (y j))
                (hf0 := hf 0) (hf1 := tail_meas)]
          rw [← n_ih (E := fun j : Fin n => E ((0 : Fin (n + 1)).succAbove j))
                (μ := fun j => μ ((0 : Fin (n + 1)).succAbove j))
                (f := fun j x => f ((0 : Fin (n + 1)).succAbove j) x)
                (hf := fun j => hf ((0 : Fin (n + 1)).succAbove j))]
        _ = ∏ i, ∫⁻ x, f i x ∂(μ i) := by simp [Fin.prod_univ_succ]
