import Mathlib
import Mathlib.Probability.Process.Filtration
import Mathlib.Probability.Process.Adapted
import Mathlib.MeasureTheory.Function.ConditionalExpectation.Basic
import LeanFormalization.L2MartingaleConvergence

/-!
# Selection/noise process: adaptedness, integrability, conditional expectation

This file supplies the *measure-theoretic process model* that was missing for the
selection/noise part of the Multi-Krum convergence story: an explicit probability space
`(Ω, m, μ)`, an increasing filtration `ℱ : Filtration ℕ m`, a real score process, and a
per-candidate selection rule.  It then proves the standard corollaries that make the
selection process usable inside the existing `L²`-martingale machinery in
`LeanFormalization.L2MartingaleConvergence`:

1. **Selection measurability.**  If the score vector at round `t` is strongly measurable
   and the rule for candidate `i` is measurable, then the Boolean selected indicator and
   the real selected value (`1` selected, `0` otherwise) are strongly measurable.  If the
   score process is strongly adapted, the selected value is strongly adapted.
2. **Integrability.**  On a probability space the bounded selected value (`|·| ≤ 1`) is
   integrable, and integrability is inherited from adapted/integrable scores.
3. **Conditional expectation.**  An adapted, integrable selected value is a fixed point of
   conditional expectation: `μ[selectedValue | ℱ t] = selectedValue`.
4. **Increments and cumulative selection noise.**  The round-to-round change
   `selectionIncrement t = selectedValue (t+1) - selectedValue t` is strongly measurable
   (at time `t+1`) and integrable when the endpoints are; the cumulative sum
   `selectionNoise t = ∑_{s<t} selectionIncrement s` is strongly measurable/integrable
   from the increments, is a martingale when the increments are martingale differences
   (`μ[increment | ℱ s] = 0` a.e.), and — under an explicit `L²` bound on the cumulative
   noise — converges almost everywhere by `L2MartingaleConvergence.l2Bdd_martingale_of_increments_tendsto_ae`.

## Model

* `SelectionProcess n μ ℱ` bundles the probability measure `μ`, the filtration `ℱ`, the
  score process `score : ℕ → Ω → Fin n → ℝ` (one real score per candidate at each round),
  and a measurable per-candidate selection rule `rule i : (Fin n → ℝ) → Bool` deciding
  whether candidate `i` is selected from the current score vector.
* `selectedBool t i ω` is the Boolean selection of candidate `i` at round `t`; its real
  lift is `selectedValue t i ω ∈ {0, 1}`.
* `selectionIncrement t` is the change of the selected value from round `t` to `t + 1`;
  `selectionNoise t` is its cumulative sum through round `t`.

## What is *not* claimed

* **No actual Multi-Krum stochastic process, no deployed runtime, and no concrete
  selection statistic.**  The score process, the rules, and the `L²` bound are arbitrary
  explicit hypotheses.  Nothing here asserts that Multi-Krum's real-valued scores,
  its `k`-of-`n` subset selection, its Byzantine-robust guarantee, or any runtime
  behaviour is modelled or verified; the finite real selection core lives in
  `LeanFormalization.MultiKrumSelectionRule` and is deliberately not imported here.
* **No claim that the selection rule is optimal, consistent, or Byzantine-robust.**  Only
  measurability/adaptedness/integrability/conditional-expectation properties are proved.
* **Almost-everywhere convergence only.**  The `L²` corollary gives a.s. convergence of
  the cumulative selection noise to a finite limit.  It does not give `L²` (or `L¹`)
  convergence in norm, `L²`-boundedness of the limit, or identification of the limit.
* The `L²` bound on the cumulative noise is a hypothesis, not a consequence; no
  square-summability of increments is derived here.

## Proof obligations

No `sorry`, no `admit`, no custom axioms, no `unsafe`.  Every declaration below is proved
from `Mathlib` (v4.30.0-rc2) and `LeanFormalization.L2MartingaleConvergence`.
`#print axioms` on the key theorems at the end reports only the standard axiom trio
(`propext`, `Classical.choice`, `Quot.sound`).
-/

namespace LeanFormalization

open MeasureTheory Filter Topology
open scoped BigOperators ENNReal NNReal

-- The probability-space instance is used implicitly by `Measurable`, `StronglyMeasurable`
-- and `Integrable`; the linter only looks for syntactic mentions in each statement.
set_option linter.unusedSectionVars false

section Model

variable {Ω : Type*} [MeasurableSpace Ω] {m : MeasurableSpace Ω} {μ : Measure Ω}
variable {ℱ : Filtration ℕ m}

/-- The real value of a Boolean selection indicator: `1` if selected, `0` otherwise. -/
lemma measurable_selectionValueBool : Measurable (fun b : Bool => if b then (1 : ℝ) else 0) := by
  fun_prop

/-- A per-candidate selection rule: from the score vector of `n` candidates, decide
    whether candidate `i` is selected. -/
def SelectionRule (n : ℕ) (_i : Fin n) : Type := (Fin n → ℝ) → Bool

/-- A scoped selection/noise process model: a probability space `(Ω, m, μ)` with a
    filtration `ℱ : Filtration ℕ m`, a real score process `score : ℕ → Ω → Fin n → ℝ`
    (one score per candidate at each round), and a measurable per-candidate selection
    rule deciding, for each candidate, whether it is selected from the score vector. -/
structure SelectionProcess (n : ℕ) (μ : Measure Ω) (ℱ : Filtration ℕ m) where
  score : ℕ → Ω → Fin n → ℝ
  rule : (i : Fin n) → SelectionRule n i
  rule_measurable : ∀ i, Measurable (rule i)

namespace SelectionProcess

variable (P : SelectionProcess n μ ℱ)

/-- The selected indicator for candidate `i` at round `t`, as a Boolean. -/
def selectedBool (t : ℕ) (i : Fin n) (ω : Ω) : Bool :=
  P.rule i (P.score t ω)

/-- The selected indicator for candidate `i` at round `t`, as a real value (`1` if
    selected, `0` otherwise). -/
def selectedValue (t : ℕ) (i : Fin n) (ω : Ω) : ℝ :=
  if P.selectedBool t i ω then 1 else 0

/-- The Boolean selection indicator of candidate `i` is strongly measurable when the
    score vector at round `t` is strongly measurable and the rule for `i` is measurable. -/
theorem selectedBool_stronglyMeasurable {t : ℕ} (i : Fin n)
    (hvec : StronglyMeasurable (fun ω => P.score t ω)) :
    StronglyMeasurable (fun ω => P.selectedBool t i ω) := by
  have hrule : StronglyMeasurable (P.rule i) := (P.rule_measurable i).stronglyMeasurable
  exact hrule.comp_measurable hvec.measurable

/-- Relative (to `ℱ t`) version of `selectedBool_stronglyMeasurable`. -/
theorem selectedBool_stronglyMeasurable_within {t : ℕ} (i : Fin n)
    (hvec : StronglyMeasurable[ℱ t] (fun ω => P.score t ω)) :
    StronglyMeasurable[ℱ t] (fun ω => P.selectedBool t i ω) := by
  have hrule : StronglyMeasurable (P.rule i) := (P.rule_measurable i).stronglyMeasurable
  exact hrule.comp_measurable hvec.measurable

/-- The real-valued selected indicator is strongly measurable. -/
theorem selectedValue_stronglyMeasurable {t : ℕ} (i : Fin n)
    (hvec : StronglyMeasurable (fun ω => P.score t ω)) :
    StronglyMeasurable (fun ω => P.selectedValue t i ω) := by
  have h := P.selectedBool_stronglyMeasurable (t := t) (i := i) hvec
  exact (measurable_selectionValueBool.stronglyMeasurable).comp_measurable h.measurable

/-- Relative (to `ℱ t`) version of `selectedValue_stronglyMeasurable`. -/
theorem selectedValue_stronglyMeasurable_within {t : ℕ} (i : Fin n)
    (hvec : StronglyMeasurable[ℱ t] (fun ω => P.score t ω)) :
    StronglyMeasurable[ℱ t] (fun ω => P.selectedValue t i ω) := by
  have h := P.selectedBool_stronglyMeasurable_within (t := t) (i := i) hvec
  exact (measurable_selectionValueBool.stronglyMeasurable).comp_measurable h.measurable

/-- **Adaptedness of the selection function from adapted scores.**  If the score process
    is strongly adapted, the selected value of every candidate is strongly adapted. -/
theorem selectedValue_adapted (i : Fin n)
    (hscore : StronglyAdapted ℱ P.score) :
    StronglyAdapted ℱ (fun t ω => P.selectedValue t i ω) := by
  intro t
  exact P.selectedValue_stronglyMeasurable_within (t := t) (i := i) (hscore t)

end SelectionProcess

end Model

section IntegrabilityAndCondExp

variable {Ω : Type*} [MeasurableSpace Ω] {m : MeasurableSpace Ω} {μ : Measure Ω}
variable {ℱ : Filtration ℕ m}
variable [IsProbabilityMeasure μ]

namespace SelectionProcess

variable (P : SelectionProcess n μ ℱ)

/-- **Integrability of the bounded selection indicator.**  On a probability space the
    selected value (`0` or `1`) is integrable as soon as it is strongly measurable. -/
theorem selectedValue_integrable {t : ℕ} (i : Fin n)
    (hmeas : StronglyMeasurable[ℱ t] (fun ω => P.selectedValue t i ω)) :
    Integrable (fun ω => P.selectedValue t i ω) μ := by
  have hams : AEStronglyMeasurable (fun ω => P.selectedValue t i ω) μ :=
    (hmeas.mono (ℱ.le t)).aestronglyMeasurable
  refine Integrable.of_bound hams 1 ?_
  filter_upwards with ω
  change ‖(if P.selectedBool t i ω then (1 : ℝ) else 0)‖ ≤ 1
  split <;> simp

/-- **Integrability of the selection function from adapted scores.**  If the score
    process is strongly adapted, the selected value of every candidate is integrable. -/
theorem selectedValue_integrable_of_adapted (i : Fin n) (t : ℕ)
    (hscore : StronglyAdapted ℱ P.score) :
    Integrable (fun ω => P.selectedValue t i ω) μ :=
  have hmeas : StronglyMeasurable[ℱ t] (fun ω => P.selectedValue t i ω) :=
    selectedValue_stronglyMeasurable_within P (t := t) (i := i) (hscore t)
  selectedValue_integrable P (i := i) hmeas

/-- **Conditional expectation of an adapted, integrable selection indicator is itself.** -/
theorem condExp_selectedValue_self {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hmeas : StronglyMeasurable[ℱ t] (fun ω => P.selectedValue t i ω))
    (hint : Integrable (fun ω => P.selectedValue t i ω) μ) :
    μ[P.selectedValue t i | ℱ t] = P.selectedValue t i :=
  condExp_of_stronglyMeasurable (ℱ.le t) hmeas hint

end SelectionProcess

end IntegrabilityAndCondExp

section NoiseProcess

variable {Ω : Type*} [MeasurableSpace Ω] {m : MeasurableSpace Ω} {μ : Measure Ω}
variable {ℱ : Filtration ℕ m}
variable [IsProbabilityMeasure μ]
variable {n : ℕ}

/-- The selection increment at round `t`: the change in the selected value of candidate
    `i` from round `t` to round `t + 1`. -/
def selectionIncrement (P : SelectionProcess n μ ℱ) (t : ℕ) (i : Fin n) (ω : Ω) : ℝ :=
  P.selectedValue (t + 1) i ω - P.selectedValue t i ω

/-- The cumulative selection noise through round `t`: the sum of the selection increments
    up to (but excluding) `t`. -/
def selectionNoise (P : SelectionProcess n μ ℱ) (t : ℕ) (i : Fin n) (ω : Ω) : ℝ :=
  ∑ s ∈ Finset.range t, selectionIncrement P s i ω

@[simp] theorem selectionNoise_zero (P : SelectionProcess n μ ℱ) (i : Fin n) (ω : Ω) :
    selectionNoise P 0 i ω = 0 := by
  simp [selectionNoise]

theorem selectionNoise_succ (P : SelectionProcess n μ ℱ) (t : ℕ) (i : Fin n) (ω : Ω) :
    selectionNoise P (t + 1) i ω = selectionNoise P t i ω + selectionIncrement P t i ω := by
  simp [selectionNoise, Finset.sum_range_succ]

/-- The selection increment is strongly measurable at time `t + 1` from the strongly
    measurable selected values at rounds `t + 1` and `t`. -/
theorem selectionIncrement_stronglyMeasurable {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (h1 : StronglyMeasurable[ℱ (t + 1)] (fun ω => P.selectedValue (t + 1) i ω))
    (h2 : StronglyMeasurable[ℱ t] (fun ω => P.selectedValue t i ω)) :
    StronglyMeasurable[ℱ (t + 1)] (fun ω => selectionIncrement P t i ω) := by
  have h2' : StronglyMeasurable[ℱ (t + 1)] (fun ω => P.selectedValue t i ω) :=
    h2.mono (ℱ.mono (Nat.le_succ t))
  exact h1.sub h2'

/-- The selection increment is integrable from the integrability of the endpoint values. -/
theorem selectionIncrement_integrable {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (h1 : Integrable (fun ω => P.selectedValue (t + 1) i ω) μ)
    (h2 : Integrable (fun ω => P.selectedValue t i ω) μ) :
    Integrable (fun ω => selectionIncrement P t i ω) μ :=
  h1.sub h2

/-- **Adaptedness/integrability of the cumulative selection noise.**  The cumulative sum
    of strongly measurable (resp. integrable) increments is strongly measurable (resp.
    integrable) at every time. -/
theorem selectionNoise_stronglyMeasurable {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hinc : ∀ k, StronglyMeasurable[ℱ (k + 1)] (fun ω => selectionIncrement P k i ω)) :
    StronglyMeasurable[ℱ t] (fun ω => selectionNoise P t i ω) := by
  have h := Finset.stronglyMeasurable_sum (s := Finset.range t)
    (f := fun k (ω : Ω) => selectionIncrement P k i ω)
    (fun k hk => (hinc k).mono (ℱ.mono (Nat.succ_le_of_lt (Finset.mem_range.mp hk))))
  convert h using 1
  funext ω
  simp [selectionNoise]

theorem selectionNoise_integrable {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hinc : ∀ k, Integrable (fun ω => selectionIncrement P k i ω) μ) :
    Integrable (fun ω => selectionNoise P t i ω) μ :=
  integrable_finset_sum (Finset.range t) (fun k _ => hinc k)

/-- **Conditional expectation of the cumulative noise.**  If the increments are
    integrable and martingale differences (`μ[increment k | ℱ k] = 0` a.e.), then the
    conditional expectation of the noise through `t + 1` given `ℱ t` is the noise
    through `t`. -/
theorem selectionNoise_condExp {t : ℕ} (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hinc_int : ∀ k, Integrable (fun ω => selectionIncrement P k i ω) μ)
    (hinc_sa : ∀ k, StronglyMeasurable[ℱ (k + 1)] (fun ω => selectionIncrement P k i ω))
    (hcond : ∀ k, μ[selectionIncrement P k i | ℱ k] =ᵐ[μ] 0) :
    μ[selectionNoise P (t + 1) i | ℱ t] =ᵐ[μ] selectionNoise P t i := by
  have hM_int : Integrable (fun ω => selectionNoise P t i ω) μ :=
    selectionNoise_integrable (t := t) (i := i) P hinc_int
  have hM_sa : StronglyMeasurable[ℱ t] (fun ω => selectionNoise P t i ω) :=
    selectionNoise_stronglyMeasurable (t := t) (i := i) P hinc_sa
  have hsucc : selectionNoise P (t + 1) i = fun ω => selectionNoise P t i ω + selectionIncrement P t i ω := by
    funext ω
    exact selectionNoise_succ P t i ω
  rw [hsucc]
  have hsplit := condExp_add hM_int (hinc_int t) (ℱ t)
  have hself_eq : μ[selectionNoise P t i | ℱ t] = selectionNoise P t i :=
    condExp_of_stronglyMeasurable (ℱ.le t) hM_sa hM_int
  have hself : μ[selectionNoise P t i | ℱ t] =ᵐ[μ] selectionNoise P t i :=
    Filter.EventuallyEq.of_eq hself_eq
  have htarget : μ[selectionNoise P t i + selectionIncrement P t i | ℱ t] =ᵐ[μ] selectionNoise P t i := by
    filter_upwards [hsplit, hself, hcond t] with ω h1 h2 h3
    simp only [Pi.add_apply] at h1 ⊢
    rw [h1, h2, h3]
    simp
  convert htarget using 1

/-- **The cumulative selection noise is a martingale** when the increments are adapted,
    integrable, and conditionally centered. -/
theorem selectionNoise_martingale (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hinc_int : ∀ k, Integrable (fun ω => selectionIncrement P k i ω) μ)
    (hinc_sa : ∀ k, StronglyMeasurable[ℱ (k + 1)] (fun ω => selectionIncrement P k i ω))
    (hcond : ∀ k, μ[selectionIncrement P k i | ℱ k] =ᵐ[μ] 0) :
    Martingale (fun t ω => selectionNoise P t i ω) ℱ μ :=
  martingale_nat (fun t => selectionNoise_stronglyMeasurable (t := t) (i := i) P hinc_sa)
    (fun t => selectionNoise_integrable (t := t) (i := i) P hinc_int)
    (fun t => (selectionNoise_condExp (t := t) (i := i) P hinc_int hinc_sa hcond).symm)

/-- **Almost-everywhere convergence of the cumulative selection noise under an `L²` bound.**

    Given integrable and adapted increments, conditionally centered increments, and an
    explicit `L²` bound on the cumulative noise, the cumulative selection noise converges
    almost everywhere to a finite limit.  This is
    `L2MartingaleConvergence.l2Bdd_martingale_of_increments_tendsto_ae` applied to the
    selection-noise process; the `L²` bound is a hypothesis, not a derived consequence. -/
theorem selectionNoise_tendsto_ae_of_l2bdd (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (h_int : ∀ n, Integrable (fun ω => selectionNoise P n i ω) μ)
    (h_sa : StronglyAdapted ℱ (fun t ω => selectionNoise P t i ω))
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (fun ω => selectionNoise P n i ω) 2 μ ≤ (C : ENNReal))
    (hcond : ∀ n, μ[selectionIncrement P n i | ℱ n] =ᵐ[μ] 0) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun t => selectionNoise P t i ω) atTop (𝓝 c) :=
  L2MartingaleConvergence.l2Bdd_martingale_of_increments_tendsto_ae
    h_int h_sa h_l2 (fun n ω => selectionIncrement P n i ω) hcond
    (fun n ω => by rw [selectionNoise_succ P n i ω])

/-- **The same convergence corollary from increment hypotheses.**  Integrability and
    strong adaptivity of the increments (plus the `L²` bound on the cumulative noise and
    conditional centering) imply a.e. convergence of the cumulative selection noise. -/
theorem selectionNoise_tendsto_ae_of_increment_l2bdd (i : Fin n)
    (P : SelectionProcess n μ ℱ)
    (hinc_int : ∀ k, Integrable (fun ω => selectionIncrement P k i ω) μ)
    (hinc_sa : ∀ k, StronglyMeasurable[ℱ (k + 1)] (fun ω => selectionIncrement P k i ω))
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (fun ω => selectionNoise P n i ω) 2 μ ≤ (C : ENNReal))
    (hcond : ∀ k, μ[selectionIncrement P k i | ℱ k] =ᵐ[μ] 0) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun t => selectionNoise P t i ω) atTop (𝓝 c) :=
  selectionNoise_tendsto_ae_of_l2bdd (i := i) P
    (fun t => selectionNoise_integrable (t := t) (i := i) P hinc_int)
    (fun t => selectionNoise_stronglyMeasurable (t := t) (i := i) P hinc_sa)
    h_l2 hcond

end NoiseProcess

/-!
## Axiom audit

The key theorems below depend only on Mathlib's standard axioms; no `sorry`, `admit`,
custom axiom, or `unsafe` declaration is used.
-/

#print axioms LeanFormalization.SelectionProcess.selectedValue_adapted
#print axioms LeanFormalization.SelectionProcess.selectedValue_integrable_of_adapted
#print axioms LeanFormalization.SelectionProcess.condExp_selectedValue_self
#print axioms LeanFormalization.selectionNoise_stronglyMeasurable
#print axioms LeanFormalization.selectionNoise_integrable
#print axioms LeanFormalization.selectionNoise_condExp
#print axioms LeanFormalization.selectionNoise_martingale
#print axioms LeanFormalization.selectionNoise_tendsto_ae_of_l2bdd
#print axioms LeanFormalization.selectionNoise_tendsto_ae_of_increment_l2bdd

end LeanFormalization
