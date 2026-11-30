import Mathlib
import Refinement.MultiKrum

/-!
FINAL #471 — signed-zero restriction of `FloatOrderLaws.le_antisymm`.

DELIVERABLE VARIANT: **Option B — a concrete patch-shaped set of declarations
that integrates into `Refinement/MultiKrum.lean`.** This is NOT the alternate
"self-contained small model" option. The declarations below live in the sibling
namespace `Refinement.SignedZeroFix`, import the real `Refinement.MultiKrum` module,
and are written so they can be spliced into that file verbatim (drop the
`Patch471` namespace, rename `FloatOrderLawsRestricted` -> `FloatOrderLaws`,
`IsMinIdx_unique_restricted` -> `IsMinIdx_unique`, add the two bridge fields,
and change the two `IsMinIdx_unique` call sites to pass
`NonNegFiniteList` instead of `NoNaNList`). No repo file was edited.

The bug: `FloatOrderLaws.le_antisymm` at MultiKrum.lean:166 concludes `a = b`
from mutual `<=` for all non-NaN doubles. IEEE-754 satisfies
`+0.0 <= -0.0` and `-0.0 <= +0.0` while `(+0.0).toBits <> (-0.0).toBits`, so
the field is unsatisfiable over real binary64. Fix: restrict the law to a
domain that excludes negative zero, and discharge that domain for the four
`neighborScoreFloat` scores used by the sole formal consumer
`IsMinIdx_unique` (MultiKrum.lean:216).

Kernel-fact discipline: Float comparison/arithmetic/opaque `@[extern]` cannot
be decided by the kernel here. As the parent module already does, the restricted
law and the four domain facts are carried as EXPLICIT hypotheses/fields — never
as a global `axiom`, `sorry`, or `admit`. `native_decide` appears only in the
two clearly-labelled negative controls, matching the parent file's existing
`float_signed_zero_*` controls.
-/

namespace Refinement.SignedZeroFix

open Specification
open LeanFormalization

/-- Domain on which IEEE-754 `<=` is antisymmetric: not NaN, non-negative,
    and not negative zero. `0 <= a` alone does NOT exclude `-0.0` (IEEE-754
    makes the two signed zeros numerically equal), hence the explicit bit test.
    `9223372036854775808 = 0x8000000000000000` is the binary64 bit pattern of
    `-0.0`. -/
def NonNegFiniteFloat (a : Float) : Prop :=
  ¬ a.isNaN ∧ 0 ≤ a ∧ a.toBits ≠ 9223372036854775808

/-- Lift of the domain predicate to a score list, replacing `NoNaNList` at the
    one consumer of `le_antisymm`. -/
def NonNegFiniteList (xs : List Float) : Prop :=
  ∀ i x, getAt? xs i = some x → NonNegFiniteFloat x

/-- Integration helper: the new predicate strengthens `NoNaNList`, so a caller
    of the patched `multiKrumSelectManyImpl_one_selects_argmin` can pass one
    `NonNegFiniteList` hypothesis and recover the old `NoNaNList` needed by
    `argmin?_isMinIdx` / `minFoldPair_spec`. This keeps the patch a one-line
    hypothesis change at each call site. -/
theorem noNaNList_of_nonNegFiniteList {xs : List Float} (h : NonNegFiniteList xs) :
    NoNaNList xs := fun i x hx => (h i x hx).1

/-- Patched law bundle: identical to `Refinement.FloatOrderLaws` except the
    single field `le_antisymm`, which now demands the domain predicate on both
    arguments. Every other field is unchanged, so the rest of the module's
    proofs are untouched by the change. -/
structure FloatOrderLawsRestricted where
  le_refl : ∀ a : Float, ¬ a.isNaN → a ≤ a
  le_of_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → a < b → a ≤ b
  not_lt_iff_le : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a < b ↔ b ≤ a)
  not_le_iff_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a ≤ b ↔ b < a)
  le_antisymm : ∀ a b : Float, NonNegFiniteFloat a → NonNegFiniteFloat b →
    a ≤ b → b ≤ a → a = b
  lt_of_lt_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a < b → b ≤ c → a < c
  le_of_le_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a ≤ b → b ≤ c → a ≤ c
  lt_irrefl : ∀ a : Float, ¬ a.isNaN → ¬ a < a

/-- Patched `IsMinIdx_unique`: the proof is the parent file's verbatim, with
    `NonNegFiniteList` in place of `NoNaNList` and the two domain witnesses fed
    to the restricted `le_antisymm`. This is the sole formal consumer of the
    law, so this theorem is the capstone of the fix. -/
theorem IsMinIdx_unique_restricted (L : FloatOrderLawsRestricted) (xs : List Float)
    (hnf : NonNegFiniteList xs) (i j : Nat)
    (hi : IsMinIdx xs i) (hj : IsMinIdx xs j) : i = j := by
  obtain ⟨vi, hvi, hile, himin⟩ := hi
  obtain ⟨vj, hvj, hjle, hjmin⟩ := hj
  have hnfvi : NonNegFiniteFloat vi := hnf i vi hvi
  have hnfvj : NonNegFiniteFloat vj := hnf j vj hvj
  have h1 : vi ≤ vj := hile j vj hvj
  have h2 : vj ≤ vi := hjle i vi hvi
  have heq : vi = vj := L.le_antisymm vi vj hnfvi hnfvj h1 h2
  have hij : i ≤ j := himin j vj hvj heq.symm
  have hji : j ≤ i := hjmin i vi hvi heq
  omega

/-- Bridge residual extended by exactly four domain facts — one per testbed
    score. These are IEEE-754 facts about opaque Float arithmetic that the
    kernel cannot decide, so (like `score0` .. `score3` and `lt_iff_scores` in
    the parent) they are explicit fields, not proved assertions. Their truth on
    this testbed: each score is a sum of squared distances, hence a finite,
    non-negative binary64 value with a non-negative-zero bit pattern. -/
structure FloatTestbedBridgeRestricted (sem : FloatSem) where
  score0 : sem (neighborScoreFloat Testbed 0 2) = 5
  score1 : sem (neighborScoreFloat Testbed 1 2) = 2
  score2 : sem (neighborScoreFloat Testbed 2 2) = 2
  score3 : sem (neighborScoreFloat Testbed 3 2) = 5
  lt_iff_scores : ∀ i j : Nat, i < 4 → j < 4 →
    (neighborScoreFloat Testbed i 2 < neighborScoreFloat Testbed j 2 ↔
      sem (neighborScoreFloat Testbed i 2) < sem (neighborScoreFloat Testbed j 2))
  nonneg0 : NonNegFiniteFloat (neighborScoreFloat Testbed 0 2)
  nonneg1 : NonNegFiniteFloat (neighborScoreFloat Testbed 1 2)
  nonneg2 : NonNegFiniteFloat (neighborScoreFloat Testbed 2 2)
  nonneg3 : NonNegFiniteFloat (neighborScoreFloat Testbed 3 2)

/-- Domain discharge for ALL scores produced by `neighborScoreFloat` on the
    `[0,1,2,3]`, `k = 2` testbed: lift the four explicit facts to the whole
    score list using the parent's `getAt?_range_map`. -/
theorem scoreList_nonNegFinite (sem : FloatSem)
    (B : FloatTestbedBridgeRestricted sem) :
    NonNegFiniteList ((List.range 4).map (fun i => neighborScoreFloat Testbed i 2)) := by
  intro i x hx
  rw [getAt?_range_map] at hx
  split at hx
  · rename_i hi
    have hxv : x = neighborScoreFloat Testbed i 2 := (Option.some.inj hx).symm
    rw [hxv]
    interval_cases i
    · exact B.nonneg0
    · exact B.nonneg1
    · exact B.nonneg2
    · exact B.nonneg3
  · simp at hx

/-- Downstream consumer still compiles: on the testbed, two `IsMinIdx` proofs
    give the same index, with the domain predicate discharged from the bridge.
    This is the exact shape of the `IsMinIdx_unique` call at
    MultiKrum.lean:587 in `multiKrumSelectManyImpl_one_selects_argmin`. -/
theorem testbed_unique_min_restricted (L : FloatOrderLawsRestricted) (sem : FloatSem)
    (B : FloatTestbedBridgeRestricted sem) (i j : Nat)
    (hi : IsMinIdx ((List.range 4).map (fun k => neighborScoreFloat Testbed k 2)) i)
    (hj : IsMinIdx ((List.range 4).map (fun k => neighborScoreFloat Testbed k 2)) j) :
    i = j :=
  IsMinIdx_unique_restricted L _ (scoreList_nonNegFinite sem B) i j hi hj

/-- Domain exclusion is purely logical once the bit pattern is given: any
    float whose bits are the negative-zero pattern fails `NonNegFiniteFloat`
    by its third conjunct. No IEEE-754 computation is required here. -/
theorem negZero_excluded_of_bits (a : Float)
    (hbits : a.toBits = 9223372036854775808) : ¬ NonNegFiniteFloat a := by
  intro h
  exact h.2.2 hbits

/-- NEGATIVE CONTROL (VM-evaluated like the parent's `float_signed_zero_*`):
    binary64 negative zero has exactly the excluded bit pattern. `native_decide`
    is used only here and in the control below, never in a capstone. -/
theorem negZero_bits : (-0.0 : Float).toBits = 9223372036854775808 := by
  native_decide

theorem negZero_not_nonNegFinite : ¬ NonNegFiniteFloat (-0.0) :=
  negZero_excluded_of_bits (-0.0) negZero_bits

/-- NEGATIVE CONTROL: the OLD unrestricted law is unsatisfiable over IEEE-754
    doubles — the two signed zeros are mutually ordered yet distinct, so
    `le_antisymm` forces `+0.0 = -0.0`, contradicting their distinct bits. This
    is exactly the defect the restricted law removes: `-0.0` is outside the
    domain, so the restricted law's premise cannot be applied to it. -/
theorem old_le_antisymm_refuted (L : Refinement.FloatOrderLaws) : False := by
  have hle := Refinement.float_signed_zero_mutual_le
  have hne := Refinement.float_signed_zero_distinct_bits
  have h0 : ¬ (0.0 : Float).isNaN := by native_decide
  have hn0 : ¬ (-0.0 : Float).isNaN := by native_decide
  have heq : (0.0 : Float) = (-0.0 : Float) :=
    L.le_antisymm 0.0 (-0.0) h0 hn0 hle.1 hle.2
  exact hne (congrArg Float.toBits heq)

/-- The restricted bundle is strictly weaker than the old one: an old law
    witness trivially yields a restricted one (the extra premises are simply
    ignored). This confirms the patch loses no expressive power; the gain is
    that the restricted law is now satisfiable by real IEEE-754 semantics. -/
def restrictedOfOld (L : Refinement.FloatOrderLaws) : FloatOrderLawsRestricted where
  le_refl := L.le_refl
  le_of_lt := L.le_of_lt
  not_lt_iff_le := L.not_lt_iff_le
  not_le_iff_lt := L.not_le_iff_lt
  le_antisymm := fun a b ha hb => L.le_antisymm a b ha.1 hb.1
  lt_of_lt_of_le := L.lt_of_lt_of_le
  le_of_le_of_le := L.le_of_le_of_le
  lt_irrefl := L.lt_irrefl

end Refinement.SignedZeroFix

-- Axiom audit: the five new capstones plus the two negative controls.
#print axioms Refinement.SignedZeroFix.IsMinIdx_unique_restricted
#print axioms Refinement.SignedZeroFix.noNaNList_of_nonNegFiniteList
#print axioms Refinement.SignedZeroFix.scoreList_nonNegFinite
#print axioms Refinement.SignedZeroFix.testbed_unique_min_restricted
#print axioms Refinement.SignedZeroFix.negZero_excluded_of_bits
#print axioms Refinement.SignedZeroFix.negZero_bits
#print axioms Refinement.SignedZeroFix.old_le_antisymm_refuted
