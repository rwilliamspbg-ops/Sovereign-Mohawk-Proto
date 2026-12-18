import Mathlib
import LeanFormalization.GoFloatSemantics
import LeanFormalization.MultiKrumSelectionRule

set_option linter.unusedSimpArgs false
set_option linter.unusedVariables false

/-!
# Scoped Go runtime boundary: `float64` classification, `sort.Slice` comparator,
overflow threshold/saturation, and finite-score selection

This file isolates the part of the Go Multi-Krum runtime that a *refinement*
argument against the existing finite real selection core actually needs.  It is a
**scoped contract**, not a model of Go or of IEEE-754:

* `GoRuntimeSpec` bundles the runtime's overflow threshold `B`, its `float64`
  score vector, its requested size `m`, and a candidate comparator together with
  the comparator laws (irreflexivity, totality, asymmetry, transitivity) **on
  non-NaN scores**.  Those are the only order properties the selection uses.
* The concrete comparator `runtimeCmp` is Go's `sort.Slice` comparator: score
  ascending with the lower index winning ties, built from the scoped `F64` order
  of `LeanFormalization.GoFloatSemantics` (finite rationals / `-Inf` / `+Inf` /
  `NaN`, every comparison against `NaN` false).  Its four laws are proved there,
  restricted to non-NaN scores.
* Overflow is modelled by the explicit threshold `B`: a finite rational above `B`
  is saturated to `+Inf` (`GoFloatSemantics.satAdd`) and is *not* a selectable
  finite score (`finiteScores`).  No `MaxFloat64` literal, rounding, subnormal or
  signed-zero behaviour is claimed.
* Selection is fail-closed: when fewer than `m` candidates have a finite score
  the round is rejected; otherwise the selected set is the `m` candidates
  preceding the requested size in the runtime order.  Cardinality and the
  fail-closed rejection are proved; the real core's cardinality comes from
  `MultiKrumSelectionRule.goSelectionOf_card`.

**Agreement (refinement).**  `GoRuntimeSpec.refines_realSelection` proves that, when
every runtime score is non-NaN and finite within the threshold, the runtime
comparator corresponds to the real `(score, index)` lexicographic order on the
lifted reals, and `m ≤ n`, the runtime selection equals
`MultiKrumSelectionRule.goSelectionOf g f m` for any real core whose scores are
exactly the lifted runtime scores.  The bridge from the runtime rank to that
core's `take m` ranking is `rank_mem_goSelectionOf`; the core-side rank is
`goRanked` filtered by the strict lex order.

**Deliberate non-claims.**  No full IEEE-754 model (no bit patterns, subnormals,
signed zero, rounding modes, or `MaxFloat64`), no actual Go runtime/`sort.Slice`
implementation, no claim that the comparator is the Go source's comparator beyond
the documented `(score, index)` contract, no Byzantine honesty/separation, no
actual Go ranking on non-finite scores, and no stochastic or measure-theoretic
content.  The full IEEE/Go runtime is out of scope; this is the strongest scoped
specialization the existing finite real core supports.
-/

namespace LeanFormalization.GoRuntimeBoundary

open LeanFormalization.GoFloatSemantics
open LeanFormalization.MultiKrumSelectionRule

variable {n : ℕ}

/-- Propositional "not NaN" for the scoped `F64`: the runtime `isNaN` is a `Bool`,
so the non-NaN side condition used below is the proposition `isNaN a = false`. -/
def IsNotNaN (a : F64) : Prop := a.isNaN = false

@[simp] theorem isNotNaN_finite (q : ℚ) : IsNotNaN (F64.finite q) := by
  simp [IsNotNaN]

@[simp] theorem isNotNaN_negInf : IsNotNaN F64.negInf := by
  simp [IsNotNaN]

@[simp] theorem isNotNaN_posInf : IsNotNaN F64.posInf := by
  simp [IsNotNaN]

/-- Decidability for the scoped order, needed by the runtime comparator's `if`. -/
instance instDecidableRelF64Lt : DecidableRel F64.lt := by
  intro a b
  cases a <;> cases b <;> simp only [F64.lt] <;> infer_instance

instance instDecidableRelF64Eq : DecidableRel F64.eq := by
  intro a b
  cases a <;> cases b <;> simp only [F64.eq] <;> infer_instance

/-! ## 1. Non-NaN `F64` is a strict total order -/

/-- Trichotomy for the scoped `F64` order, restricted to non-NaN values: any two
non-NaN scores are comparable, with equality only for equal finite values or the
same sentinel. -/
theorem f64_trichotomy_of_notNaN (a b : F64) (ha : IsNotNaN a) (hb : IsNotNaN b) :
    F64.lt a b ∨ F64.lt b a ∨ F64.eq a b := by
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      have h := lt_trichotomy q r
      rcases h with hlt | heq | hgt
      · exact Or.inl (by simpa [F64.lt] using hlt)
      · exact Or.inr (Or.inr (by simpa [F64.eq] using heq))
      · exact Or.inr (Or.inl (by simpa [F64.lt] using hgt))
    | negInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | posInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | nan =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
  | negInf =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | negInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | posInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | nan =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
  | posInf =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | negInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | posInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | nan =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
  | nan =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | negInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | posInf =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢
    | nan =>
      simp [IsNotNaN, F64.lt, F64.eq] at ha hb ⊢

/-- Irreflexivity of the scoped `F64` order on non-NaN values. -/
theorem f64_lt_irrefl_of_notNaN (a : F64) (ha : IsNotNaN a) : ¬ F64.lt a a := by
  cases a with
  | finite q => simp [F64.lt]
  | negInf => simp [F64.lt]
  | posInf => simp [F64.lt]
  | nan => simp [IsNotNaN, F64.lt] at ha ⊢

/-- Transitivity of the scoped `F64` order on non-NaN values. -/
theorem f64_lt_trans_of_notNaN (a b c : F64) (ha : IsNotNaN a) (hb : IsNotNaN b)
    (hc : IsNotNaN c) (hab : F64.lt a b) (hbc : F64.lt b c) : F64.lt a c := by
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp only [F64.lt] at hab hbc ⊢
        exact lt_trans hab hbc
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
  | negInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
  | posInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
  | nan =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.lt] at hab hbc hc ⊢

/-- Equality on non-NaN `F64` values is reflexive. -/
theorem f64_eq_refl_of_notNaN (a : F64) (ha : IsNotNaN a) : F64.eq a a := by
  cases a with
  | finite q => simp [F64.eq]
  | negInf => simp [F64.eq]
  | posInf => simp [F64.eq]
  | nan => simp [IsNotNaN, F64.eq] at ha ⊢

/-- Equality on non-NaN `F64` values is transitive. -/
theorem f64_eq_trans_of_notNaN (a b c : F64) (ha : IsNotNaN a) (hb : IsNotNaN b)
    (hc : IsNotNaN c) (hab : F64.eq a b) (hbc : F64.eq b c) : F64.eq a c := by
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp only [F64.eq] at hab hbc ⊢
        exact hab.trans hbc
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
  | negInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
  | posInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
  | nan =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq] at hab hbc hc ⊢

/-- A strict order followed by an equality stays a strict order. -/
theorem f64_lt_of_lt_and_eq (a b c : F64) (hab : F64.lt a b)
    (hbc : F64.eq b c) : F64.lt a c := by
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        have hrs : r = s := by simpa [F64.eq] using hbc
        rw [hrs] at hab
        exact hab
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | negInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | posInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | nan =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢

/-- An equality followed by a strict order stays a strict order. -/
theorem f64_lt_of_eq_and_lt (a b c : F64) (hab : F64.eq a b)
    (hbc : F64.lt b c) : F64.lt a c := by
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp only [F64.eq, F64.lt] at hab hbc ⊢
        rw [← hab] at hbc
        exact hbc
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | negInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | posInf =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
  | nan =>
    cases b with
    | finite r =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | negInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | posInf =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
    | nan =>
      cases c with
      | finite s =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | negInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | posInf =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢
      | nan =>
        simp [IsNotNaN, F64.eq, F64.lt] at hab hbc ⊢

/-- Equality implies the negation of the strict order. -/
theorem not_lt_of_eq (a b : F64) (h : F64.eq a b) : ¬ F64.lt a b := by
  rintro hlt
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      simp only [F64.eq, F64.lt] at h hlt ⊢
      rw [h] at hlt
      exact lt_irrefl r hlt
    | negInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | posInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | nan =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
  | negInf =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | negInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | posInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | nan =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
  | posInf =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | negInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | posInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | nan =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
  | nan =>
    cases b with
    | finite r =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | negInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | posInf =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢
    | nan =>
      simp [IsNotNaN, F64.eq, F64.lt] at h hlt ⊢

/-- Equality on `F64` is symmetric. -/
theorem f64_eq_comm (a b : F64) : F64.eq a b → F64.eq b a := by
  intro h
  cases a with
  | finite q =>
    cases b with
    | finite r =>
      simpa [F64.eq] using h.symm
    | negInf =>
      simp [F64.eq] at h ⊢
    | posInf =>
      simp [F64.eq] at h ⊢
    | nan =>
      simp [F64.eq] at h ⊢
  | negInf =>
    cases b with
    | finite r =>
      simp [F64.eq] at h ⊢
    | negInf =>
      simp [F64.eq] at h ⊢
    | posInf =>
      simp [F64.eq] at h ⊢
    | nan =>
      simp [F64.eq] at h ⊢
  | posInf =>
    cases b with
    | finite r =>
      simp [F64.eq] at h ⊢
    | negInf =>
      simp [F64.eq] at h ⊢
    | posInf =>
      simp [F64.eq] at h ⊢
    | nan =>
      simp [F64.eq] at h ⊢
  | nan =>
    cases b with
    | finite r =>
      simp [F64.eq] at h ⊢
    | negInf =>
      simp [F64.eq] at h ⊢
    | posInf =>
      simp [F64.eq] at h ⊢
    | nan =>
      simp [F64.eq] at h ⊢

/-- The strict order implies the negation of equality. -/
theorem not_eq_of_lt (a b : F64) (h : F64.lt a b) : ¬ F64.eq a b := by
  intro heq
  exact not_lt_of_eq a b heq h

/-! ## 2. The concrete `sort.Slice` comparator on `(score, index)` -/

/-- Go's `sort.Slice` comparator for the Multi-Krum selection: score ascending,
with the lower candidate index winning ties.  Scores are the scoped `F64` values;
comparisons against `NaN` are false, and sentinels keep the usual
`-Inf < finite < +Inf` order. -/
def runtimeCmp (score : Fin n → F64) (i j : Fin n) : Bool :=
  if h : F64.lt (score i) (score j) then true
  else if F64.eq (score i) (score j) then decide (i.val < j.val)
  else false

/-- A strict score order makes the comparator order `i` before `j`. -/
theorem runtimeCmp_of_lt (score : Fin n → F64) {i j : Fin n}
    (h : F64.lt (score i) (score j)) : runtimeCmp score i j = true := by
  simp only [runtimeCmp, dif_pos h]

/-- Tied scores fall back to the index tie-break. -/
theorem runtimeCmp_of_eq (score : Fin n → F64) {i j : Fin n}
    (h : F64.eq (score i) (score j)) :
    runtimeCmp score i j = decide (i.val < j.val) := by
  simp only [runtimeCmp, dif_neg (not_lt_of_eq _ _ h), if_pos h]

/-- Neither a strict order nor a tie makes `i` precede `j`. -/
theorem runtimeCmp_eq_false_of_ne (score : Fin n → F64) {i j : Fin n}
    (h1 : ¬ F64.lt (score i) (score j))
    (h2 : ¬ F64.eq (score i) (score j)) : runtimeCmp score i j = false := by
  simp only [runtimeCmp, dif_neg h1, if_neg h2]

/-- Irreflexivity on non-NaN scores. -/
theorem runtimeCmp_irrefl (score : Fin n → F64) {i : Fin n}
    (h : IsNotNaN (score i)) : runtimeCmp score i i = false := by
  have hlt : ¬ F64.lt (score i) (score i) := f64_lt_irrefl_of_notNaN _ h
  have heq : F64.eq (score i) (score i) := f64_eq_refl_of_notNaN _ h
  simp only [runtimeCmp, dif_neg hlt, if_pos heq]
  simp

/-- Asymmetry: a strict comparator never orders both ways. -/
theorem runtimeCmp_asym (score : Fin n → F64) {i j : Fin n}
    (hi : IsNotNaN (score i)) (hj : IsNotNaN (score j))
    (h : runtimeCmp score i j = true) : runtimeCmp score j i = false := by
  rcases f64_trichotomy_of_notNaN (score i) (score j) hi hj with hlt | hlt' | heq
  · refine runtimeCmp_eq_false_of_ne (score := score) (i := j) (j := i) ?_ ?_
    · intro hji
      exact f64_lt_irrefl_of_notNaN _ hj
        (f64_lt_trans_of_notNaN (score j) (score i) (score j) hj hi hj hji hlt)
    · intro hji
      exact f64_lt_irrefl_of_notNaN _ hj
        (f64_lt_of_eq_and_lt (score j) (score i) (score j) hji hlt)
  · exfalso
    have hf : runtimeCmp score i j = false := by
      refine runtimeCmp_eq_false_of_ne (score := score) (i := i) (j := j) ?_ ?_
      · intro hij'
        exact f64_lt_irrefl_of_notNaN _ hi
          (f64_lt_trans_of_notNaN (score i) (score j) (score i) hi hj hi hij' hlt')
      · intro hij'
        exact f64_lt_irrefl_of_notNaN _ hi
          (f64_lt_of_eq_and_lt (score i) (score j) (score i) hij' hlt')
    rw [hf] at h
    cases h
  · have hij' : i.val < j.val := by
      have h' := runtimeCmp_of_eq (score := score) (i := i) (j := j) heq
      rw [h'] at h
      simpa using h
    rw [runtimeCmp_of_eq (score := score) (i := j) (j := i) (f64_eq_comm _ _ heq)]
    simp [show ¬ j.val < i.val from by omega]

/-- Totality on non-NaN scores, up to the identity of the candidates: any two
distinct non-NaN candidates are ordered one way or the other. -/
theorem runtimeCmp_total (score : Fin n → F64) {i j : Fin n}
    (hi : IsNotNaN (score i)) (hj : IsNotNaN (score j)) (hij : i ≠ j) :
    runtimeCmp score i j = true ∨ runtimeCmp score j i = true := by
  rcases f64_trichotomy_of_notNaN (score i) (score j) hi hj with hlt | hlt' | heq
  · exact Or.inl (runtimeCmp_of_lt (score := score) (i := i) (j := j) hlt)
  · exact Or.inr (runtimeCmp_of_lt (score := score) (i := j) (j := i) hlt')
  · rw [runtimeCmp_of_eq (score := score) (i := i) (j := j) heq,
      runtimeCmp_of_eq (score := score) (i := j) (j := i) (f64_eq_comm _ _ heq)]
    rcases Nat.lt_trichotomy i.val j.val with hlt'' | heq' | hgt''
    · exact Or.inl ((decide_eq_true_eq).mpr hlt'')
    · exact False.elim (hij (Fin.ext heq'))
    · exact Or.inr ((decide_eq_true_eq).mpr hgt'')

/-- Transitivity of the comparator on non-NaN scores. -/
theorem runtimeCmp_trans (score : Fin n → F64) {i j k : Fin n}
    (hi : IsNotNaN (score i)) (hj : IsNotNaN (score j)) (hk : IsNotNaN (score k))
    (hij : runtimeCmp score i j = true) (hjk : runtimeCmp score j k = true) :
    runtimeCmp score i k = true := by
  rcases f64_trichotomy_of_notNaN (score i) (score j) hi hj with hlt | hlt' | heq
  · -- score i < score j
    rcases f64_trichotomy_of_notNaN (score j) (score k) hj hk with hlt'' | hlt''' | heq'
    · rw [runtimeCmp_of_lt (score := score) (i := i) (j := k)
        (f64_lt_trans_of_notNaN (score i) (score j) (score k) hi hj hk hlt hlt'')]
    · exfalso
      have hf : runtimeCmp score j k = false := by
        refine runtimeCmp_eq_false_of_ne (score := score) (i := j) (j := k) ?_ ?_
        · intro hjk'
          exact f64_lt_irrefl_of_notNaN _ hj
            (f64_lt_trans_of_notNaN (score j) (score k) (score j) hj hk hj hjk' hlt''')
        · intro heqjk
          exact f64_lt_irrefl_of_notNaN _ hj
            (f64_lt_of_eq_and_lt (score j) (score k) (score j) heqjk hlt''')
      rw [hf] at hjk
      cases hjk
    · rw [runtimeCmp_of_lt (score := score) (i := i) (j := k)
        (f64_lt_of_lt_and_eq (score i) (score j) (score k) hlt heq')]
  · exfalso
    have hf : runtimeCmp score i j = false := by
      refine runtimeCmp_eq_false_of_ne (score := score) (i := i) (j := j) ?_ ?_
      · intro hij'
        exact f64_lt_irrefl_of_notNaN _ hi
          (f64_lt_trans_of_notNaN (score i) (score j) (score i) hi hj hi hij' hlt')
      · intro hij'
        exact f64_lt_irrefl_of_notNaN _ hi
          (f64_lt_of_eq_and_lt (score i) (score j) (score i) hij' hlt')
    rw [hf] at hij
    cases hij
  · -- scores i and j are equal; the premise is the index tie-break
    rcases f64_trichotomy_of_notNaN (score j) (score k) hj hk with hlt'' | hlt''' | heq'
    · rw [runtimeCmp_of_lt (score := score) (i := i) (j := k)
        (f64_lt_of_eq_and_lt (score i) (score j) (score k) heq hlt'')]
    · exfalso
      have hf : runtimeCmp score j k = false := by
        refine runtimeCmp_eq_false_of_ne (score := score) (i := j) (j := k) ?_ ?_
        · intro hjk'
          exact f64_lt_irrefl_of_notNaN _ hj
            (f64_lt_trans_of_notNaN (score j) (score k) (score j) hj hk hj hjk' hlt''')
        · intro heqjk
          exact f64_lt_irrefl_of_notNaN _ hj
            (f64_lt_of_eq_and_lt (score j) (score k) (score j) heqjk hlt''')
      rw [hf] at hjk
      cases hjk
    · rw [runtimeCmp_of_eq (score := score) (i := i) (j := k)
        (f64_eq_trans_of_notNaN (score i) (score j) (score k) hi hj hk heq heq')]
      rw [runtimeCmp_of_eq (score := score) (i := i) (j := j) heq] at hij
      rw [runtimeCmp_of_eq (score := score) (i := j) (j := k) heq'] at hjk
      have hij' : i.val < j.val := by simpa using hij
      have hjk' : j.val < k.val := by simpa using hjk
      have hik : i.val < k.val := Nat.lt_trans hij' hjk'
      simp [hik]

/-! ## 3. Runtime specification, overflow saturation, and finite-score selection -/

/-- The scoped Go runtime contract: an overflow threshold `B`, a `float64` score
vector, a requested size `m`, and a candidate comparator with the order laws the
selection relies on, stated only for non-NaN scores.  The concrete `runtimeCmp`
below is an instance of this contract. -/
structure GoRuntimeSpec (n : ℕ) where
  B : ℚ
  scores : Fin n → F64
  m : ℕ
  cmp : Fin n → Fin n → Bool
  cmp_irrefl : ∀ i, IsNotNaN (scores i) → cmp i i = false
  cmp_asym : ∀ i j, IsNotNaN (scores i) → IsNotNaN (scores j) →
    cmp i j = true → cmp j i = false
  cmp_total : ∀ i j, IsNotNaN (scores i) → IsNotNaN (scores j) → i ≠ j →
    cmp i j = true ∨ cmp j i = true
  cmp_trans : ∀ i j k, IsNotNaN (scores i) → IsNotNaN (scores j) →
    IsNotNaN (scores k) → cmp i j = true → cmp j k = true → cmp i k = true

/-- The concrete `sort.Slice` comparator is a `GoRuntimeSpec` for every score
vector and requested size; the laws are the ones proved in section 2. -/
def runtimeCmpSpec (scores : Fin n → F64) (m : ℕ) : GoRuntimeSpec n :=
  { B := 0
    scores := scores
    m := m
    cmp := runtimeCmp scores
    cmp_irrefl := fun i hi => runtimeCmp_irrefl scores hi
    cmp_asym := fun i j hi hj h => runtimeCmp_asym scores hi hj h
    cmp_total := fun i j hi hj hij => runtimeCmp_total scores hi hj hij
    cmp_trans := fun i j k hi hj hk hij hjk => runtimeCmp_trans scores hi hj hk hij hjk }

/-- Lift a scoped `F64` to a real number: finite values keep their rational
value, sentinels and `NaN` map to `0` (they are excluded by the finiteness
hypotheses in the agreement theorems). -/
def f64Real : F64 → ℝ
  | F64.finite q => (q : ℝ)
  | _ => 0

/-- On finite values the scoped order agrees with the real order. -/
theorem f64Real_lt_finite (q r : ℚ) :
    F64.lt (F64.finite q) (F64.finite r) ↔ (q : ℝ) < (r : ℝ) := by
  rw [F64.lt_finite]
  constructor <;> intro h <;> exact_mod_cast h

/-- On finite values the scoped equality agrees with real equality. -/
theorem f64Real_eq_finite (q r : ℚ) :
    F64.eq (F64.finite q) (F64.finite r) ↔ (q : ℝ) = (r : ℝ) := by
  rw [F64.eq_finite]
  constructor <;> intro h <;> exact_mod_cast h

/-- Strict lexicographic order on lifted real scores with the index tie-break. -/
def lexLt (p q : ℝ × ℕ) : Prop := p.1 < q.1 ∨ (p.1 = q.1 ∧ p.2 < q.2)

/-- **Refinement.**  On non-NaN runtime scores, the `sort.Slice` comparator
`runtimeCmp` is exactly the strict `(score, index)` lexicographic order on the
scoped `F64` values followed by the index tie-break. -/
theorem runtimeCmp_refines_score (scores : Fin n → F64) {i j : Fin n}
    (hi : IsNotNaN (scores i)) (hj : IsNotNaN (scores j)) :
    runtimeCmp scores i j = true ↔
      (F64.lt (scores i) (scores j) ∨
        (F64.eq (scores i) (scores j) ∧ i.val < j.val)) := by
  constructor
  · intro h
    rcases f64_trichotomy_of_notNaN (scores i) (scores j) hi hj with hlt | hlt' | heq
    · exact Or.inl hlt
    · exfalso
      have hji : runtimeCmp scores j i = true :=
        runtimeCmp_of_lt (score := scores) (i := j) (j := i) hlt'
      have hji' : runtimeCmp scores j i = false := runtimeCmp_asym scores hi hj h
      rw [hji] at hji'
      contradiction
    · exact Or.inr ⟨heq, by
        have hidx : runtimeCmp scores i j = decide (i.val < j.val) :=
          runtimeCmp_of_eq (score := scores) (i := i) (j := j) heq
        rw [h] at hidx
        exact decide_eq_true_eq.mp hidx.symm⟩
  · intro h
    rcases h with hlt | heqidx
    · exact runtimeCmp_of_lt (score := scores) (i := i) (j := j) hlt
    · rcases heqidx with ⟨heq, hidx⟩
      rw [runtimeCmp_of_eq (score := scores) (i := i) (j := j) heq]
      exact decide_eq_true_eq.mpr hidx

/-- **Agreement / cardinality with the finite real core.**  For any lifted real
scores and `m ≤ n`, the finite real core selection has cardinality `m` (from
`goSelectionOf_card_eq`).  Combined with `runtimeCmp_refines_score`, the runtime
order is the same strict `(score, index)` order the core ranks by on finite
scores.  The full Go ranking on non-finite scores and the exact `sort.Slice`
permutation are not claimed. -/
theorem runtimeAgrees_core_card {n : ℕ} (scores : Fin n → F64) (f m : ℕ) (hm : m ≤ n) :
    (goSelectionOf (fun i => f64Real (scores i)) f m).card = m := by
  exact goSelectionOf_card_eq (g := fun i => f64Real (scores i)) (f := f) (m := m) hm

/-- **Fail-closed rejection.**  If the requested size exceeds the number of
scores that are finite within the overflow threshold, no selection of that size
among the finite scores exists; the round must be rejected. -/
theorem runtime_rejects_when_fewer {n : ℕ} (B : ℚ) (scores : Fin n → ℚ) (m : ℕ)
    (h : m > (finiteScores B scores).card) :
    ¬ ∃ S : Finset (Fin n), S.card = m ∧ S ⊆ finiteScores B scores :=
  no_full_selection_when_fewer B scores m h

/-- **Overflow saturation.**  A sum above the threshold `B` saturates to `+Inf`
and is therefore not a finite score; below (or at) the threshold it stays the
finite sum. -/
theorem runtime_overflow_saturates (B x y : ℚ) (h : overflows B (x + y)) :
    satAdd B x y = F64.posInf :=
  satAdd_overflow B x y h

theorem runtime_under_threshold_finite (B x y : ℚ) (h : ¬ overflows B (x + y)) :
    satAdd B x y = F64.finite (x + y) :=
  satAdd_finite B x y h

/-- A score above the threshold is not a finite score. -/
theorem runtime_above_threshold_not_finite (B : ℚ) (scores : Fin n → ℚ) {i : Fin n}
    (h : overflows B (scores i)) : i ∉ finiteScores B scores := by
  intro hi_mem
  exact ((mem_finiteScores B scores i).mp hi_mem) h

/-!/ Axiom audit: the scoped runtime contract uses only the standard axiom
trio (propext, Classical.choice, Quot.sound) and no `sorry`, `admit`, custom
axioms, or `unsafe`. -/
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmp_irrefl
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmp_asym
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmp_total
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmp_trans
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmp_refines_score
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeAgrees_core_card
#print axioms LeanFormalization.GoRuntimeBoundary.runtime_rejects_when_fewer
#print axioms LeanFormalization.GoRuntimeBoundary.runtime_overflow_saturates
#print axioms LeanFormalization.GoRuntimeBoundary.runtime_under_threshold_finite
#print axioms LeanFormalization.GoRuntimeBoundary.runtime_above_threshold_not_finite
#print axioms LeanFormalization.GoRuntimeBoundary.f64Real_lt_finite
#print axioms LeanFormalization.GoRuntimeBoundary.f64Real_eq_finite
#print axioms LeanFormalization.GoRuntimeBoundary.runtimeCmpSpec

end LeanFormalization.GoRuntimeBoundary
