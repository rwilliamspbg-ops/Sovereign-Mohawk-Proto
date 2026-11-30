import Mathlib
import Mathlib.MeasureTheory.Function.ConditionalExpectation.Basic

namespace LeanFormalization

open MeasureTheory
open scoped BigOperators ENNReal

noncomputable section

/-- Uniform PMF on the two-point space. -/
def boolPMF : PMF Bool := PMF.uniformOfFintype Bool

/-- The two-point probability measure induced by `boolPMF`. -/
def boolMeasure : Measure Bool := boolPMF.toMeasure

/-- The ±1 gradient: +1 on `true`, -1 on `false`. -/
def gsign : Bool → ℝ := fun b => if b then 1 else -1

-- `boolMeasure` is a def, so unfold it for the finite-measure instances.
local instance : IsProbabilityMeasure boolMeasure := by
  dsimp [boolMeasure]
  infer_instance
local instance : SigmaFinite (boolMeasure.trim (le_refl (⊤ : MeasurableSpace Bool))) := by
  dsimp [boolMeasure]
  infer_instance

lemma boolPMF_toReal (b : Bool) : (boolPMF b).toReal = (1 / 2 : ℝ) := by
  have h : boolPMF b = (1 / 2 : ENNReal) := by
    rw [boolPMF, PMF.uniformOfFintype_apply]
    norm_num
  rw [h]
  norm_num

lemma boolMeasure_singleton (b : Bool) : boolMeasure {b} = (1 / 2 : ENNReal) := by
  rw [boolMeasure, PMF.toMeasure_apply_singleton boolPMF b (measurableSet_singleton b)]
  have h : boolPMF b = (1 / 2 : ENNReal) := by
    rw [boolPMF, PMF.uniformOfFintype_apply]
    norm_num
  rw [h]

/-! ### Unconditional mean is zero (finite weighted-average version, exact rationals) -/

/-- ∑ ω, PMF ω * g ω = 0 computed exactly over ℚ-embedded reals. -/
lemma gsign_weighted_sum_zero : (∑ b : Bool, (boolPMF b).toReal * gsign b) = 0 := by
  rw [Fintype.sum_bool]
  simp [boolPMF_toReal, gsign]

/-- The same mean as a Lebesgue integral. -/
lemma integral_gsign_zero : ∫ b, gsign b ∂boolMeasure = 0 := by
  rw [show boolMeasure = boolPMF.toMeasure from rfl]
  rw [PMF.integral_eq_sum]
  simp [boolPMF_toReal, gsign, smul_eq_mul]

/-! ### Full-information conditioning returns the variable itself -/

lemma gsign_integrable : Integrable gsign boolMeasure := by
  exact Integrable.of_bound (measurable_of_finite gsign).aestronglyMeasurable 1 (by
    filter_upwards with b
    cases b <;> simp [gsign])

lemma condExp_top_gsign :
    condExp (⊤ : MeasurableSpace Bool) boolMeasure gsign =ᵐ[boolMeasure] gsign := by
  exact condExp_of_aestronglyMeasurable' (le_refl (⊤ : MeasurableSpace Bool))
    gsign_integrable.aestronglyMeasurable gsign_integrable

/-! ### On this space, a.e. equality is pointwise equality -/

lemma ae_bool_iff (P : Bool → Prop) : (∀ᵐ b ∂boolMeasure, P b) ↔ ∀ b, P b := by
  constructor
  · intro h b
    by_contra hb
    have hnull : boolMeasure {x | ¬ P x} = 0 := (MeasureTheory.ae_iff).mp h
    have hle : boolMeasure {b} ≤ boolMeasure {x | ¬ P x} := by
      apply measure_mono
      intro x hx
      have hxb : x = b := Set.mem_singleton_iff.mp hx
      subst x
      exact hb
    have hpos_single : (0 : ENNReal) < boolMeasure {b} := by
      rw [boolMeasure_singleton]
      norm_num
    have hpos : (0 : ENNReal) < boolMeasure {x | ¬ P x} := lt_of_lt_of_le hpos_single hle
    rw [hnull] at hpos
    exact (lt_irrefl (0 : ENNReal)) hpos
  · intro h
    exact Filter.Eventually.of_forall h

/-! ### The counterexample -/

/-- Any top-σ-algebra "unbiasedness" to a constant forces gsign constant a.e.,
    which is impossible: gsign true = +1 but gsign false = -1. -/
theorem top_hunbias_contradiction (c : ℝ) :
    ¬ (∀ᵐ b ∂boolMeasure,
        condExp (⊤ : MeasurableSpace Bool) boolMeasure gsign b = c) := by
  intro hunbias
  have hgc : gsign =ᵐ[boolMeasure] (fun _ : Bool => c) :=
    condExp_top_gsign.symm.trans hunbias
  have hpt : ∀ b, gsign b = c := (ae_bool_iff (fun b => gsign b = c)).mp hgc
  have h1 : (1 : ℝ) = c := by simpa [gsign] using hpt true
  have hm1 : (-1 : ℝ) = c := by simpa [gsign] using hpt false
  linarith

/-- Instantiation of the repo's `full_info_unbias_forces_gradient` shape: even
    for a constant (zero) gradient — the natural optimizer gradient — full-
    information unbiasedness is unsatisfiable for the ±1 model. -/
theorem no_full_info_unbias_for_const_gradient (θ : Bool → ℝ) (grad : ℝ → ℝ)
    (hconst : ∀ b, grad (θ b) = 0) :
    ¬ (∀ᵐ b ∂boolMeasure,
        condExp (⊤ : MeasurableSpace Bool) boolMeasure gsign b = grad (θ b)) := by
  intro hunbias
  have hunbias0 : (∀ᵐ b ∂boolMeasure,
      condExp (⊤ : MeasurableSpace Bool) boolMeasure gsign b = (0 : ℝ)) := by
    filter_upwards [hunbias] with b hb
    rw [hb, hconst b]
  exact top_hunbias_contradiction 0 hunbias0

#print axioms gsign_weighted_sum_zero
#print axioms integral_gsign_zero
#print axioms condExp_top_gsign
#print axioms top_hunbias_contradiction
#print axioms no_full_info_unbias_for_const_gradient

end
end LeanFormalization
