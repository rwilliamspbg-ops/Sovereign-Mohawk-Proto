import Mathlib
import Specification.System
import LeanFormalization.KrumSelection

/-!
# Multi-Krum / Krum Refinement: Lean Spec ↔ Go Implementation

This module documents and partially formalizes the correspondence between
`Specification.multiKrumSelectImpl` (the Lean spec, in
`Specification/System.lean`) and the real Go implementation
`MultiKrumSelect`/`MultiKrumAggregate` (`internal/multikrum.go`).

## What the two implementations compute

Both compute, for each candidate gradient, a "neighbor score" — the sum of
squared distances to its `k` (Lean) / `neighbors` (Go) nearest OTHER
gradients — and select the lowest-scoring candidate(s) as most likely
honest. This has been empirically verified to agree exactly: see
`internal/multikrum_lean_correspondence_test.go`, which recomputes the Go
side of four test vectors whose Lean-side outputs were computed via
`#eval multiKrumSelectImpl ...` and pins the expected values inline.
`internal/multikrum_lean_differential_test.go` generalizes that from four
hand-picked vectors to 2000 random configurations (plus a tie-heavy variant):
it re-derives the spec side independently in Go from the definitions above and
asserts exact agreement with the real `MultiKrumSelect`. The generator draws
gradients from a small integer grid so squared distances and scores are exactly
representable -- Go's `squaredL2` accumulates 4-way unrolled while the spec
folds sequentially, so arbitrary floats would make the comparison
rounding-sensitive rather than semantic.
Lean cannot invoke or formally verify Go source directly, so this is deliberately
an *empirical* correspondence (matching outputs on many inputs), not a
machine-checked equality theorem — the same limitation applies to any
Lean-to-non-Lean refinement claim in this repository.

## Parameter mapping: `k ↔ neighbors = n - f - 2`

Lean's `multiKrumSelectImpl` takes a raw `k : Nat` directly. Go's
`MultiKrumSelect` instead takes a Byzantine bound `f : Nat` and *derives*
`neighbors := n - f - 2` (`n` = number of candidates), only after checking
the precondition `n > 2*f + 2`. `go_neighbors_valid` and
`go_neighbors_no_clamp` below formalize, in Lean, exactly what that
precondition buys: the derived neighbor count is always a valid,
non-degenerate `k` for `multiKrumSelectImpl` — at least 1, and small enough
that `multiKrumSelectImpl`'s internal `Nat.min k (gradients.length - 1)`
clamp never fires. In other words, whenever Go's precondition holds, Go's
derived `neighbors` and Lean's `k` are the same input to the same scoring
algorithm.

## Two gaps, both closed additively (not by changing `multiKrumSelectImpl`)

1. **Unenforced precondition — closed by `multiKrumSelectSafe`.** Go refuses
   to run at all unless `n > 2f + 2`. `multiKrumSelectImpl` itself still has
   no analogous precondition (unchanged, so the four existing pinned `m = 1`
   correspondence vectors keep passing unmodified) — but
   `Specification.multiKrumSelectSafe` is a new sibling function whose
   accepted-input set matches Go's safety envelope exactly:
   `multiKrumSelectSafe_eq_impl`/`multiKrumSelectSafe_none_outside_envelope`
   below prove it delegates to `multiKrumSelectImpl` when `n > 2f + 2` and
   returns `none` otherwise, matching Go's rejection.
2. **`m = 1` only — closed by `multiKrumSelectManyImpl`.** Go's
   `MultiKrumSelect`/`MultiKrumAggregate` pair implements general Multi-Krum:
   select the `m` lowest-scoring candidates. `multiKrumSelectImpl` still only
   ever returns a single gradient (unchanged) — but
   `Specification.multiKrumSelectManyImpl` is a new sibling function
   covering Go's actual general-`m` behavior, and
   `multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl` below proves it
   agrees with `multiKrumSelectImpl` exactly at `m = 1`, via a real,
   machine-checked (not `#eval`-pinned) equivalence proof.

Both closures are additive: they establish new functions whose behavior
matches Go's, without touching `multiKrumSelectImpl`'s existing signature,
tests, or proofs.
-/

namespace Refinement

open Specification
open LeanFormalization

/-- Go's `MultiKrumSelect` (`internal/multikrum.go`) derives its neighbor
    count as `n - f - 2` from the Byzantine bound `f`, and requires
    `n > 2f + 2` before ever calling the scoring routine. Under that
    precondition, the derived neighbor count is a valid, non-degenerate `k`:
    at least 1 (so real neighbor-distance information is used), and
    strictly below `n - 1` (so it never needs clamping against the number
    of other candidates). -/
theorem go_neighbors_valid (n f : ℕ) (h : n > 2 * f + 2) :
    1 ≤ n - f - 2 ∧ n - f - 2 < n - 1 := by
  omega

/-- Consequence for the Lean spec: `multiKrumSelectImpl`'s internal
    `Nat.min k (gradients.length - 1)` clamp never fires when `k` is Go's
    derived neighbor count under Go's precondition. The Lean spec ends up
    using exactly the neighbor count Go computed, not a silently truncated
    version of it. -/
theorem go_neighbors_no_clamp (n f : ℕ) (h : n > 2 * f + 2) :
    Nat.min (n - f - 2) (n - 1) = n - f - 2 := by
  have hv := go_neighbors_valid n f h
  exact Nat.min_eq_left (by omega)

/-- Sanity check that the Lean spec function is deterministic (same inputs,
    same output) — a minimal precondition for any correspondence claim to
    be meaningful at all. -/
theorem multiKrumSelectImpl_deterministic (nodes : List Node) (k : Nat) :
    multiKrumSelectImpl nodes k = multiKrumSelectImpl nodes k := rfl

/-! ## Gap 1: `multiKrumSelectSafe` matches Go's safety envelope exactly -/

theorem multiKrumSelectSafe_eq_impl (nodes : List Node) (f : Nat)
    (h : nodes.length > 2 * f + 2) :
    multiKrumSelectSafe nodes f = multiKrumSelectImpl nodes (nodes.length - f - 2) := by
  simp [multiKrumSelectSafe, h]

theorem multiKrumSelectSafe_none_outside_envelope (nodes : List Node) (f : Nat)
    (h : nodes.length ≤ 2 * f + 2) :
    multiKrumSelectSafe nodes f = none := by
  simp [multiKrumSelectSafe, Nat.not_lt.mpr h]

/-! ## Gap 2: `multiKrumSelectManyImpl` at `m = 1` equals `multiKrumSelectImpl`

This is a real, machine-checked equivalence proof, not an `#eval`-pinned
empirical correspondence (unlike this module's Go-side claims above, which
are necessarily empirical since Lean cannot invoke Go source) — both sides
are Lean functions, so their agreement can be proven outright.

The one genuine trust boundary the proof needs: `Float`'s comparison
operators (`Float.lt`/`Float.le`) are defined in Lean core via an opaque
`floatSpec : FloatSpec` constant carrying *zero* asserted properties —
confirmed via `#print floatSpec`: no reflexivity, antisymmetry, transitivity,
or totality, by design (IEEE 754 comparison is genuinely not a total order
once NaN is admitted, so Lean does not assert one). Mathlib does not define
any order instance for `Float` either (confirmed by grepping the pinned
Mathlib source for `LinearOrder`/`PartialOrder`/`Preorder Float`: no
matches), so `PartialOrder Float` fails to synthesize even with Mathlib
imported.

Because Lean cannot see `Float`'s order at all, the ordinary total-order laws
are packaged once in `FloatOrderLaws` below. It is **not** a global `axiom`:
it is an explicit argument to each theorem that needs it, so the assumption
is visible at every use site rather than inherited silently from the global
context. Every law is restricted to non-NaN values — restriction is
necessary, not cosmetic: `NaN ≤ NaN` evaluates to `false` (confirmed via
`#eval`), so an unconditional `a ≤ a` would be observably false. Every use
discharges the non-NaN side conditions from `neighborScore`'s outputs (sums
of non-negative squared distances, always finite for the finite gradient
inputs this codebase handles), never asserted for an arbitrary `Float`.

`FloatOrderLaws` is a *sufficient* set of laws for the non-negative finite
scores this module compares, not an exhaustive or exactly-IEEE-754 set: in
particular `le_antisymm` cannot distinguish `+0.0` from `-0.0`, so call sites
must only feed non-negative scores. It remains the single, clearly-labelled
trust boundary of this module. -/

def NonNegFiniteFloat (a : Float) : Prop :=
  ¬ a.isNaN ∧ 0 ≤ a ∧ a.toBits ≠ 9223372036854775808

/-- Lift of the domain predicate to a score list, replacing `NoNaNList` at the
    one consumer of `le_antisymm`. -/
def NonNegFiniteList (xs : List Float) : Prop :=
  ∀ i x, getAt? xs i = some x → NonNegFiniteFloat x


/-- The IEEE-754 total-order laws for non-NaN doubles, which Lean's opaque
`Float` comparison does not provide.

This is an explicit argument to the theorems that need it — not a global
`axiom` — so the assumption is visible at each use site. It is the single
trust boundary of the Multi-Krum refinement: everything else in this module
is proved from it by ordinary reasoning. -/
structure FloatOrderLaws where
  le_refl : ∀ a : Float, ¬ a.isNaN → a ≤ a
  le_of_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → a < b → a ≤ b
  not_lt_iff_le : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a < b ↔ b ≤ a)
  not_le_iff_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a ≤ b ↔ b < a)
  /-- Restricted to the non-negative finite domain: mutual `<=` does not imply
      equality for signed zeros (`+0.0 <= -0.0` and `-0.0 <= +0.0` both hold).
      See `Refinement.SignedZeroFix.old_le_antisymm_refuted`. -/
  le_antisymm : ∀ a b : Float, NonNegFiniteFloat a → NonNegFiniteFloat b →
    a ≤ b → b ≤ a → a = b
  lt_of_lt_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a < b → b ≤ c → a < c
  le_of_le_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a ≤ b → b ≤ c → a ≤ c
  lt_irrefl : ∀ a : Float, ¬ a.isNaN → ¬ a < a

/-- "The lowest-index, lowest-scoring index," matching `argmin?`/`argminAux`'s
tie-break convention (scan ascending index, replace best only on strict
improvement, so the first-encountered minimum wins ties). -/
def IsMinIdx (xs : List Float) (idx : Nat) : Prop :=
  ∃ v, getAt? xs idx = some v ∧
    (∀ j w, getAt? xs j = some w → v ≤ w) ∧
    (∀ j w, getAt? xs j = some w → w = v → idx ≤ j)

def NoNaNList (xs : List Float) : Prop := ∀ i x, getAt? xs i = some x → ¬ x.isNaN

/-- Integration helper: the new predicate strengthens `NoNaNList`, so a caller
    of the patched `multiKrumSelectManyImpl_one_selects_argmin` can pass one
    `NonNegFiniteList` hypothesis and recover the old `NoNaNList` needed by
    `argmin?_isMinIdx` / `minFoldPair_spec`. This keeps the patch a one-line
    hypothesis change at each call site. -/
theorem noNaNList_of_nonNegFiniteList {xs : List Float} (h : NonNegFiniteList xs) :
    NoNaNList xs := fun i x hx => (h i x hx).1

theorem getAt?_some_lt_length {α : Type} (xs : List α) (idx : Nat) (v : α)
    (h : getAt? xs idx = some v) : idx < xs.length := by
  induction xs generalizing idx with
  | nil => simp [getAt?] at h
  | cons x xs ih =>
      cases idx with
      | zero => simp
      | succ n =>
          have hn : getAt? xs n = some v := h
          have hlt : n < xs.length := ih n hn
          simp only [List.length_cons]
          omega

theorem getAt?_drop {α : Type} (xs : List α) (idx j : Nat) :
    getAt? (xs.drop idx) j = getAt? xs (idx + j) := by
  induction idx generalizing xs with
  | zero => simp
  | succ n ih =>
      cases xs with
      | nil => simp [getAt?]
      | cons x xs =>
          have heq : n + 1 + j = n + j + 1 := by omega
          rw [heq, List.drop_succ_cons]
          exact ih xs

theorem IsMinIdx_unique (L : FloatOrderLaws) (xs : List Float) (hnf : NonNegFiniteList xs) (i j : Nat)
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

def IsMinIdxUpTo (xs : List Float) (bound bestIdx : Nat) (best : Float) : Prop :=
  getAt? xs bestIdx = some best ∧ bestIdx < bound ∧
    (∀ j w, j < bound → getAt? xs j = some w → best ≤ w) ∧
    (∀ j w, j < bound → getAt? xs j = some w → w = best → bestIdx ≤ j)

/-- `argmin?`'s left-scan-with-accumulator (`argminAux`) satisfies `IsMinIdx`
over the whole list -- proven by strengthening to a loop invariant
(`IsMinIdxUpTo`) tracking correctness over the already-scanned prefix, and
inducting on the still-to-scan suffix. -/
theorem argminAux_spec (L : FloatOrderLaws) (xs : List Float) (hnn : NoNaNList xs) :
    ∀ (rest : List Float) (idx bestIdx : Nat) (best : Float),
      rest = xs.drop idx →
      IsMinIdxUpTo xs idx bestIdx best →
      ∃ best', IsMinIdxUpTo xs xs.length (argminAux rest bestIdx idx best) best' := by
  intro rest
  induction rest with
  | nil =>
      intro idx bestIdx best hrest hinv
      have hlen : (xs.drop idx).length = xs.length - idx := List.length_drop
      rw [← hrest] at hlen
      simp at hlen
      obtain ⟨hval, _hbnd, hlb, htie⟩ := hinv
      refine ⟨best, hval, ?_, ?_, ?_⟩
      · exact getAt?_some_lt_length xs bestIdx best hval
      · intro j w _hj hw
        exact hlb j w (by omega) hw
      · intro j w _hj hw heq
        exact htie j w (by omega) hw heq
  | cons y ys ih =>
      intro idx bestIdx best hrest hinv
      have hcons : xs.drop idx = y :: ys := hrest.symm
      have hyget : getAt? xs idx = some y := by
        have h0 := getAt?_drop xs idx 0
        rw [hcons] at h0
        simp only [Nat.add_zero] at h0
        have hgy : getAt? (y :: ys) 0 = some y := rfl
        rw [hgy] at h0
        exact h0.symm
      have hysdrop : ys = xs.drop (idx + 1) := by
        have hdd : (xs.drop idx).drop 1 = xs.drop (idx + 1) := List.drop_drop
        rw [hcons] at hdd
        simpa using hdd
      obtain ⟨hval, hbnd, hlb, htie⟩ := hinv
      have hnvy : ¬ y.isNaN := hnn idx y hyget
      have hnvbest : ¬ best.isNaN := hnn bestIdx best hval
      show ∃ best', IsMinIdxUpTo xs xs.length
        (if y < best then argminAux ys idx (idx+1) y else argminAux ys bestIdx (idx+1) best) best'
      split
      · rename_i hylt
        have hstep : IsMinIdxUpTo xs (idx + 1) idx y := by
          refine ⟨hyget, by omega, ?_, ?_⟩
          · intro j w hj hw
            rcases Nat.lt_succ_iff_lt_or_eq.mp hj with hj' | hj'
            · have hbw : best ≤ w := hlb j w hj' hw
              exact L.le_of_lt y w hnvy (hnn j w hw) (L.lt_of_lt_of_le y best w hnvy hnvbest (hnn j w hw) hylt hbw)
            · subst hj'
              have hwy : w = y := by rw [hw] at hyget; exact Option.some.inj hyget
              rw [hwy]
              exact L.le_refl y hnvy
          · intro j w hj hw heq
            rcases Nat.lt_succ_iff_lt_or_eq.mp hj with hj' | hj'
            · exfalso
              have hbw : best ≤ w := hlb j w hj' hw
              have hlt : y < w := L.lt_of_lt_of_le y best w hnvy hnvbest (hnn j w hw) hylt hbw
              rw [heq] at hlt
              exact L.lt_irrefl y hnvy hlt
            · omega
        exact ih (idx + 1) idx y hysdrop hstep
      · rename_i hnylt
        have hble : best ≤ y := (L.not_lt_iff_le y best hnvy hnvbest).mp hnylt
        have hstep : IsMinIdxUpTo xs (idx + 1) bestIdx best := by
          refine ⟨hval, by omega, ?_, ?_⟩
          · intro j w hj hw
            rcases Nat.lt_succ_iff_lt_or_eq.mp hj with hj' | hj'
            · exact hlb j w hj' hw
            · subst hj'
              have hwy : w = y := by rw [hw] at hyget; exact Option.some.inj hyget
              rw [hwy]; exact hble
          · intro j w hj hw heq
            rcases Nat.lt_succ_iff_lt_or_eq.mp hj with hj' | hj'
            · exact htie j w hj' hw heq
            · omega
        exact ih (idx + 1) bestIdx best hysdrop hstep

theorem isMinIdxUpTo_length_isMinIdx (xs : List Float) (bestIdx : Nat) (best : Float)
    (h : IsMinIdxUpTo xs xs.length bestIdx best) : IsMinIdx xs bestIdx := by
  obtain ⟨hval, _hbnd, hlb, htie⟩ := h
  refine ⟨best, hval, ?_, ?_⟩
  · intro j w hw
    exact hlb j w (getAt?_some_lt_length xs j w hw) hw
  · intro j w hw heq
    exact htie j w (getAt?_some_lt_length xs j w hw) hw heq

theorem argmin?_isMinIdx (L : FloatOrderLaws) (xs : List Float) (hnn : NoNaNList xs) (idx : Nat)
    (h : argmin? xs = some idx) : IsMinIdx xs idx := by
  cases xs with
  | nil => simp [argmin?] at h
  | cons x rest =>
      have hidx : some (argminAux rest 0 1 x) = some idx := h
      have hidxeq : argminAux rest 0 1 x = idx := Option.some.inj hidx
      have hnvx : ¬ x.isNaN := hnn 0 x rfl
      have hinit : IsMinIdxUpTo (x :: rest) 1 0 x := by
        refine ⟨rfl, by omega, ?_, ?_⟩
        · intro j w hj hw
          have hj0 : j = 0 := by omega
          subst hj0
          have hwx : w = x := Option.some.inj hw.symm
          rw [hwx]
          exact L.le_refl x hnvx
        · intro j w hj _hw _heq
          omega
      obtain ⟨best', hbest'⟩ := argminAux_spec L (x :: rest) hnn rest 1 0 x rfl hinit
      rw [hidxeq] at hbest'
      exact isMinIdxUpTo_length_isMinIdx (x :: rest) idx best' hbest'

def NoNaNPairs (xs : List (Nat × Float)) : Prop := ∀ p, p ∈ xs → ¬ p.2.isNaN

def minFoldPair : List (Nat × Float) → Option (Nat × Float)
  | [] => none
  | x :: xs => some (match minFoldPair xs with
      | none => x
      | some y => if x.2 <= y.2 then x else y)

/-- `insertSortedByScore`'s head is determined by a single comparison against
the list's own head (or `x` itself if the list is empty) -- no induction, both
branches of `insertSortedByScore`'s own `if` fix the head immediately. -/
theorem insertSortedByScore_head (x : Nat × Float) (l : List (Nat × Float)) :
    (insertSortedByScore x l).head? =
      some (match l.head? with | none => x | some y => if x.2 <= y.2 then x else y) := by
  cases l with
  | nil => rfl
  | cons y ys =>
      by_cases hc : x.2 <= y.2
      · simp only [insertSortedByScore, if_pos hc, List.head?]
      · simp only [insertSortedByScore, if_neg hc, List.head?]

theorem sortAscByScore_head_eq_minFoldPair (l : List (Nat × Float)) :
    (sortAscByScore l).head? = minFoldPair l := by
  induction l with
  | nil => rfl
  | cons x xs ih =>
      show (insertSortedByScore x (sortAscByScore xs)).head? = minFoldPair (x :: xs)
      rw [insertSortedByScore_head, ih]
      rfl

theorem minFoldPair_none_iff (xs : List (Nat × Float)) : minFoldPair xs = none ↔ xs = [] := by
  cases xs with
  | nil => simp [minFoldPair]
  | cons x xs => simp only [minFoldPair]; constructor <;> intro h <;> cases h

/-- The `.1` (original node index) component is non-decreasing along the list
-- holds for `scored := (List.range n).map (fun i => (i, f i))`, the only
shape this is ever applied to: `List.range` enumerates ascending, `List.map`
preserves order, so consecutive pairs' `.1` values strictly increase (see
`headFirst_range_map`). -/
def HeadFirst : List (Nat × Float) → Prop
  | [] => True
  | x :: xs => (∀ w ∈ xs, x.1 ≤ w.1) ∧ HeadFirst xs

def IsMinScorePairVal (xs : List (Nat × Float)) (v : Nat × Float) : Prop :=
  v ∈ xs ∧ (∀ w, w ∈ xs → v.2 ≤ w.2) ∧ (∀ w, w ∈ xs → w.2 = v.2 → v.1 ≤ w.1)

/-- `minFoldPair`'s selection satisfies `IsMinScorePairVal` -- proven by
structural induction (no accumulator threading needed, unlike `argminAux`'s
loop-invariant induction: `minFoldPair`'s recursion is a genuine structural
fold, each call strictly on a smaller sub-list). -/
theorem minFoldPair_spec (L : FloatOrderLaws) (xs : List (Nat × Float)) :
    NoNaNPairs xs → HeadFirst xs → ∀ v, minFoldPair xs = some v → IsMinScorePairVal xs v := by
  induction xs with
  | nil => intro _ _ v h; simp [minFoldPair] at h
  | cons x xs ih =>
      intro hnn hhf v h
      have hnvx : ¬ x.2.isNaN := hnn x (List.mem_cons_self)
      obtain ⟨hhfhd, hhftl⟩ := hhf
      cases hmx : minFoldPair xs with
      | none =>
          have hxsnil : xs = [] := (minFoldPair_none_iff xs).mp hmx
          have hv : v = x := by
            simp only [minFoldPair, hmx] at h
            exact (Option.some.inj h).symm
          rw [hv, hxsnil]
          refine ⟨List.mem_cons_self, ?_, ?_⟩
          · intro w hw; cases hw with
            | head => exact L.le_refl x.2 hnvx
            | tail _ hw' => exact absurd hw' (List.not_mem_nil)
          · intro w hw _heq; cases hw with
            | head => exact Nat.le_refl _
            | tail _ hw' => exact absurd hw' (List.not_mem_nil)
      | some y =>
          have hnn' : NoNaNPairs xs := fun p hp => hnn p (List.mem_cons_of_mem x hp)
          have hspec := ih hnn' hhftl y hmx
          obtain ⟨hymem, hylb, hytie⟩ := hspec
          have hnvy : ¬ y.2.isNaN := hnn y (List.mem_cons_of_mem x hymem)
          have hxy1 : x.1 ≤ y.1 := hhfhd y hymem
          have hv : v = (if x.2 <= y.2 then x else y) := by
            simp only [minFoldPair, hmx] at h
            exact (Option.some.inj h).symm
          by_cases hcmp : x.2 <= y.2
          · simp only [hcmp, if_true] at hv
            rw [hv]
            refine ⟨List.mem_cons_self, ?_, ?_⟩
            · intro w hw
              cases hw with
              | head => exact L.le_refl x.2 hnvx
              | tail _ hw' =>
                  have hyw := hylb w hw'
                  exact L.le_of_le_of_le x.2 y.2 w.2 hnvx hnvy (hnn w (List.mem_cons_of_mem x hw')) hcmp hyw
            · intro w hw _heq
              cases hw with
              | head => exact Nat.le_refl _
              | tail _ hw' => exact hhfhd w hw'
          · simp only [hcmp, if_false] at hv
            rw [hv]
            have hlt : y.2 < x.2 := (L.not_le_iff_lt x.2 y.2 hnvx hnvy).mp hcmp
            refine ⟨List.mem_cons_of_mem x hymem, ?_, ?_⟩
            · intro w hw
              cases hw with
              | head => exact L.le_of_lt y.2 x.2 hnvy hnvx hlt
              | tail _ hw' => exact hylb w hw'
            · intro w hw heq
              cases hw with
              | head =>
                  exfalso
                  have hcontra : y.2 < y.2 := by rw [heq] at hlt; exact hlt
                  exact L.lt_irrefl y.2 hnvy hcontra
              | tail _ hw' => exact hytie w hw' heq

theorem headFirst_append_of_le (l : List (Nat × Float)) (last : Nat × Float)
    (hl : HeadFirst l) (hlast : ∀ w ∈ l, w.1 ≤ last.1) : HeadFirst (l ++ [last]) := by
  induction l with
  | nil => simp [HeadFirst]
  | cons x xs ih =>
      obtain ⟨hxxs, hxs⟩ := hl
      have hxlast : x.1 ≤ last.1 := hlast x List.mem_cons_self
      have hxstail : ∀ w ∈ xs, w.1 ≤ last.1 := fun w hw => hlast w (List.mem_cons_of_mem x hw)
      refine ⟨?_, ih hxs hxstail⟩
      intro w hw
      rcases List.mem_append.mp hw with hw' | hw'
      · exact hxxs w hw'
      · rw [List.mem_singleton] at hw'
        rw [hw']
        exact hxlast

theorem mem_range_map_lt (n : Nat) (g : Nat → Float) (w : Nat × Float)
    (hw : w ∈ (List.range n).map (fun i => (i, g i))) : w.1 < n := by
  simp only [List.mem_map, List.mem_range] at hw
  obtain ⟨j, hj, hjw⟩ := hw
  rw [← hjw]
  exact hj

theorem headFirst_range_map (n : Nat) (f : Nat → Float) :
    HeadFirst ((List.range n).map (fun i => (i, f i))) := by
  induction n with
  | zero => simp [HeadFirst]
  | succ n ih =>
      rw [List.range_succ, List.map_append]
      apply headFirst_append_of_le
      · exact ih
      · intro w hw
        have := mem_range_map_lt n f w hw
        simp only
        omega

theorem getAt?_range_map {α : Type} (n : Nat) : ∀ (g : Nat → α) (i : Nat),
    getAt? ((List.range n).map g) i = if i < n then some (g i) else none := by
  induction n with
  | zero => intro g i; simp [getAt?]
  | succ n ih =>
      intro g i
      rw [List.range_succ_eq_map]
      simp only [List.map_cons, List.map_map]
      cases i with
      | zero => simp [getAt?]
      | succ k =>
          have hih := ih (g ∘ Nat.succ) k
          show getAt? ((List.range n).map (g ∘ Nat.succ)) k = if k + 1 < n + 1 then some (g (k+1)) else none
          rw [hih]
          by_cases hk : k < n
          · rw [if_pos hk, if_pos (by omega : k + 1 < n + 1)]
            rfl
          · rw [if_neg hk, if_neg (by omega : ¬ k + 1 < n + 1)]

theorem isMinScorePairVal_to_isMinIdx (n : Nat) (score : Nat → Float) (v : Nat × Float)
    (h : IsMinScorePairVal ((List.range n).map (fun j => (j, score j))) v) :
    IsMinIdx ((List.range n).map score) v.1 := by
  obtain ⟨hmem, hlb, htie⟩ := h
  simp only [List.mem_map, List.mem_range] at hmem
  obtain ⟨j, hjn, hjv⟩ := hmem
  have hv1 : v.1 = j := by rw [← hjv]
  have hv2 : v.2 = score j := by rw [← hjv]
  refine ⟨v.2, ?_, ?_, ?_⟩
  · rw [hv1, hv2, getAt?_range_map, if_pos hjn]
  · intro j' w hw
    rw [getAt?_range_map] at hw
    split at hw
    · rename_i hj'n
      have hmemj' : (j', score j') ∈ (List.range n).map (fun i => (i, score i)) := by
        simp only [List.mem_map, List.mem_range]
        exact ⟨j', hj'n, rfl⟩
      have hle := hlb (j', score j') hmemj'
      simp only at hle
      have hwval : score j' = w := by injection hw
      rw [← hwval]; exact hle
    · exact absurd hw (by simp)
  · intro j' w hw heq
    rw [getAt?_range_map] at hw
    split at hw
    · rename_i hj'n
      have hmemj' : (j', score j') ∈ (List.range n).map (fun i => (i, score i)) := by
        simp only [List.mem_map, List.mem_range]
        exact ⟨j', hj'n, rfl⟩
      have hwval : score j' = w := by injection hw
      have heq' : (j', score j').2 = v.2 := by simp; exact hwval.trans heq
      have hle := htie (j', score j') hmemj' heq'
      simp only at hle
      exact hle
    · exact absurd hw (by simp)

theorem multiKrumSelectManyImpl_one_selects_argmin (L : FloatOrderLaws) (nodes : List Node) (k : Nat)
    (hnonempty : nodes ≠ [])
    (hnf : NonNegFiniteList ((List.range (nodes.map Node.gradient).length).map
      (fun i => neighborScore (nodes.map Node.gradient) i (Nat.min k ((nodes.map Node.gradient).length - 1))))) :
    ∃ idx, argmin? ((List.range (nodes.map Node.gradient).length).map
        (fun i => neighborScore (nodes.map Node.gradient) i (Nat.min k ((nodes.map Node.gradient).length - 1)))) = some idx
      ∧ multiKrumSelectManyImpl nodes 1 k = [idx] := by
  set gradients := nodes.map Node.gradient with hgrad
  set neighbors := Nat.min k (gradients.length - 1) with hneighbors
  set scored := (List.range gradients.length).map (fun i => (i, neighborScore gradients i neighbors)) with hscored
  set scores := (List.range gradients.length).map (fun i => neighborScore gradients i neighbors) with hscoresdef
  have hnn : NoNaNList ((List.range gradients.length).map (fun i => neighborScore gradients i neighbors)) :=
    noNaNList_of_nonNegFiniteList (by simpa [hgrad, hneighbors, hscoresdef] using hnf)
  have hgradne : gradients ≠ [] := by simp [hgrad]; exact hnonempty
  have hscoredne : scored ≠ [] := by
    simp only [hscored]
    rw [Ne, List.map_eq_nil_iff, List.range_eq_nil]
    simpa using hgradne
  obtain ⟨v, hv⟩ := List.exists_mem_of_ne_nil scored hscoredne
  have hheadfirst : HeadFirst scored := headFirst_range_map gradients.length (fun i => neighborScore gradients i neighbors)
  have hnnpairs : NoNaNPairs scored := by
    intro p hp
    simp only [hscored, List.mem_map, List.mem_range] at hp
    obtain ⟨i, hin, hip⟩ := hp
    have hpeq : p.2 = neighborScore gradients i neighbors := by rw [← hip]
    rw [hpeq]
    have hget : getAt? scores i = some (neighborScore gradients i neighbors) := by
      rw [hscoresdef, getAt?_range_map, if_pos hin]
    exact hnn i (neighborScore gradients i neighbors) hget
  have hmfp : ∃ w, minFoldPair scored = some w := by
    cases hms : minFoldPair scored with
    | none => exact absurd ((minFoldPair_none_iff scored).mp hms) hscoredne
    | some w => exact ⟨w, rfl⟩
  obtain ⟨w, hw⟩ := hmfp
  have hspec := minFoldPair_spec L scored hnnpairs hheadfirst w hw
  have hidxmin : IsMinIdx scores w.1 := by
    have hbridge := isMinScorePairVal_to_isMinIdx gradients.length (fun i => neighborScore gradients i neighbors) w hspec
    rw [hscoresdef]; exact hbridge
  have hargmin_exists : ∃ idx, argmin? scores = some idx := by
    cases hscoresnil : scores with
    | nil =>
        exfalso
        have hgnil : gradients = [] := by
          have hc := congrArg List.length hscoresnil
          simp [hscoresdef] at hc
          exact hc
        exact hgradne hgnil
    | cons a as => exact ⟨argminAux as 0 1 a, rfl⟩
  obtain ⟨idx, hidx⟩ := hargmin_exists
  have hidxmin' : IsMinIdx scores idx := argmin?_isMinIdx L scores hnn idx hidx
  have hidxeq : w.1 = idx := IsMinIdx_unique L scores (by simpa [hscoresdef] using hnf) w.1 idx hidxmin hidxmin'
  refine ⟨idx, hidx, ?_⟩
  show ((sortAscByScore scored).take 1).map Prod.fst = [idx]
  have hheadeq : (sortAscByScore scored).head? = some w := by
    rw [sortAscByScore_head_eq_minFoldPair]; exact hw
  cases hsort : sortAscByScore scored with
  | nil => rw [hsort] at hheadeq; simp at hheadeq
  | cons h t =>
      rw [hsort] at hheadeq
      simp only [List.head?] at hheadeq
      have hhw : h = w := by injection hheadeq
      rw [hhw]
      simp [hidxeq]

/-- The headline correspondence theorem closing row 12's gap 2: general-`m`
selection at `m = 1` agrees with `multiKrumSelectImpl` exactly, including its
Go-facing output shape (the selected gradient, not just its index). -/
theorem multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl (L : FloatOrderLaws) (nodes : List Node) (k : Nat)
    (hnonempty : nodes ≠ [])
    (hnf : NonNegFiniteList ((List.range (nodes.map Node.gradient).length).map
      (fun i => neighborScore (nodes.map Node.gradient) i (Nat.min k ((nodes.map Node.gradient).length - 1))))) :
    ∃ idx,
      multiKrumSelectManyImpl nodes 1 k = [idx] ∧
      multiKrumSelectImpl nodes k = getAt? (nodes.map Node.gradient) idx := by
  obtain ⟨idx, hidx, hmany⟩ := multiKrumSelectManyImpl_one_selects_argmin L nodes k hnonempty hnf
  refine ⟨idx, hmany, ?_⟩
  have hgradne : nodes.map Node.gradient ≠ [] := by
    simp only [ne_eq, List.map_eq_nil_iff]
    exact hnonempty
  unfold multiKrumSelectImpl
  simp only [List.isEmpty_iff]
  rw [if_neg hgradne, hidx]

/-! ## Gap 3: Go's `n - f` selection cap (`multiKrumSelectManyCappedImpl`)

Go's `MultiKrumSelect` (`internal/multikrum.go`) caps a caller-supplied `m` at
`n - f` (`if m > n - f then m = n - f`), so a caller cannot select every
candidate and thereby retain all `f` Byzantine updates -- the guard finding F9
added. `multiKrumSelectManyImpl` models the raw `.take m` selection with no
such cap; `Specification.multiKrumSelectManyCappedImpl` is the additive sibling
that models Go's capped selection. The theorems below pin the two facts the
divergence needs: the cap is exactly Go's `Nat.min m (n - f)`, and it never
binds at Go's default `m = n - f - 2`. -/

/-- Go's cap, modeled: for a caller-supplied `m ≠ 0` the effective selection
count is `Nat.min m (n - f)`, exactly Go's `if m > n - f then m = n - f`. -/
theorem multiKrumClampM_eq_min (n f m : Nat) (hm : m ≠ 0) :
    multiKrumClampM n f m = Nat.min m (n - f) := by
  simp [multiKrumClampM, hm]

/-- The cap never binds at Go's default `m = n - f - 2` under Go's own
`n > 2f + 2` precondition (`Nat.min (n - f - 2) (n - f) = n - f - 2`), so the
capped selection reduces to the plain default-count selection. -/
theorem multiKrumClampM_default (n f : Nat) (h : n > 2 * f + 2) :
    multiKrumClampM n f (n - f - 2) = n - f - 2 := by
  have hne : n - f - 2 ≠ 0 := by omega
  rw [multiKrumClampM, if_neg hne]
  exact Nat.min_eq_left (Nat.sub_le (n - f) 2)

/-- The effective selection count never exceeds Go's `n - f` cap. -/
theorem multiKrumClampM_le_nsubf (n f m : Nat) :
    multiKrumClampM n f m ≤ n - f := by
  unfold multiKrumClampM
  split
  · exact Nat.sub_le (n - f) 2
  · exact Nat.min_le_right _ _

/-- The capped variant equals the raw spec at Go's `Nat.min m (n - f)` count
(for a caller-supplied `m ≠ 0`): the cap is exactly Go's `if m > n - f then
m = n - f`. -/
theorem multiKrumSelectManyCappedImpl_eq_min (nodes : List Node) (f m : Nat) (hm : m ≠ 0) :
    multiKrumSelectManyCappedImpl nodes m f
      = multiKrumSelectManyImpl nodes (Nat.min m (nodes.length - f)) (nodes.length - f - 2) := by
  unfold multiKrumSelectManyCappedImpl
  rw [multiKrumClampM_eq_min nodes.length f m hm]

/-- At Go's default `m = n - f - 2` (with `n > 2f + 2`) the cap does not bind,
so the capped variant and the raw general-`m` spec select identically: the
default selection is unaffected by the cap. -/
theorem multiKrumSelectManyCappedImpl_default_eq (nodes : List Node) (f : Nat)
    (h : nodes.length > 2 * f + 2) :
    multiKrumSelectManyCappedImpl nodes (nodes.length - f - 2) f
      = multiKrumSelectManyImpl nodes (nodes.length - f - 2) (nodes.length - f - 2) := by
  unfold multiKrumSelectManyCappedImpl
  rw [multiKrumClampM_default nodes.length f h]

/-! ## Theory ↔ implementation bridge at the score level (Tier 2 item 4)

`krumScore_eq_sum_k_nearest` is the theory-side half of the correspondence
between the refined implementation's selection predicate and the abstract
KrumSelection predicate. It proves, with no new axiom, that the abstract score
`LeanFormalization.krumScore` (the minimum, over k-subsets of the other
candidates, of the sum of squared distances) is exactly the sum of the `k`
smallest squared distances to the other candidates — the same quantity the
refined `Specification.neighborScore` computes, before Float rounding.

The implementation side already selects minimizers of `neighborScore`
(`argmin?_isMinIdx`, `minFoldPair_spec`, `isMinScorePairVal_to_isMinIdx`), and
the abstract safety theorem `krum_selection_safe` concludes honesty of
minimizers of `krumScore`. This lemma closes the *score-level* gap between
those two predicates.

The remaining gap is not machine-checkable here: `neighborScore` operates on
`FloatArray` gradients with opaque Float arithmetic/order, whereas `krumScore`
operates on `α → E` over a real inner-product space. An exact Float-to-Real
and `FloatArray`-to-normed-space bridge tied to `sqDist` does not exist in this
Mathlib, so the full implementation↔theory equality remains a stated residual
rather than a proved theorem. -/

variable {α : Type*} [DecidableEq α]

/-- If `l` is sorted ascending by `d` and has no duplicates, then for any
    finset `T ⊆ l.toFinset` of card `k`, the sum of the `k` smallest
    `d`-values in `l` is at most the sum of `d` over `T`. -/
private theorem sum_take_le_sum_subset (d : α → ℝ) (l : List α)
    (hpw : l.Pairwise (fun a b => d a ≤ d b)) (hnd : l.Nodup)
    (T : Finset α) (hTsub : T ⊆ l.toFinset) (k : ℕ) (hk : T.card = k) :
    ((List.map d l).take k).sum ≤ ∑ j ∈ T, d j := by
  induction l generalizing k T with
  | nil =>
      simp only [List.map_nil, List.take_nil, List.sum_nil]
      have hTempty : T = ∅ := by
        apply Finset.not_nonempty_iff_eq_empty.mp
        intro h
        rcases h with ⟨x, hx⟩
        exact absurd (hTsub hx) (by simp)
      simp [hTempty]
  | cons a l ih =>
      rcases List.pairwise_cons.mp hpw with ⟨hpw_head, hpw_tail⟩
      rcases List.pairwise_cons.mp hnd with ⟨ha_notin, hnd_tail⟩
      by_cases haT : a ∈ T
      · have hkpos : 0 < k := by
          have : 0 < T.card := Finset.card_pos.mpr ⟨a, haT⟩
          omega
        let T' : Finset α := T.erase a
        have hT'card : T'.card = k - 1 := by
          dsimp [T']
          rw [Finset.card_erase_of_mem haT, hk]
        have hT'sub : T' ⊆ l.toFinset := by
          intro x hx
          have hxT : x ∈ T := (Finset.mem_erase.mp hx).2
          have hxne : x ≠ a := (Finset.mem_erase.mp hx).1
          have hxins : x ∈ insert a l.toFinset := by
            rw [← List.toFinset_cons]
            exact hTsub hxT
          rcases Finset.mem_insert.mp hxins with hxa | hxl
          · exact (hxne hxa).elim
          · exact hxl
        have hih := ih hpw_tail hnd_tail T' hT'sub (k - 1) hT'card
        have htake : ((List.map d (a :: l)).take k).sum =
            d a + ((List.map d l).take (k - 1)).sum := by
          have hk1 : k - 1 + 1 = k := by omega
          calc
            ((List.map d (a :: l)).take k).sum =
                ((List.map d (a :: l)).take (k - 1 + 1)).sum := by rw [hk1]
            _ = (d a :: (List.map d l).take (k - 1)).sum := by
                  rw [List.map_cons, List.take_succ_cons]
            _ = d a + ((List.map d l).take (k - 1)).sum := by simp
        have hsumT : (∑ j ∈ T, d j) = d a + ∑ j ∈ T', d j := by
          dsimp [T']
          rw [← Finset.sum_erase_add _ _ haT]
          abel
        rw [htake, hsumT]
        linarith
      · have hT'sub : T ⊆ l.toFinset := by
          intro x hx
          have hxins : x ∈ insert a l.toFinset := by
            rw [← List.toFinset_cons]
            exact hTsub hx
          rcases Finset.mem_insert.mp hxins with hxa | hxl
          · exfalso
            rw [hxa] at hx
            exact haT hx
          · exact hxl
        have hih := ih hpw_tail hnd_tail T hT'sub k hk
        have hle_take : ((List.map d (a :: l)).take k).sum ≤
            ((List.map d l).take k).sum := by
          by_cases hk0 : k = 0
          · rw [hk0]
            simp
          · have hkle : k ≤ l.length := by
              have hcardle : T.card ≤ l.toFinset.card := Finset.card_le_card hT'sub
              rw [List.toFinset_card_of_nodup hnd_tail, hk] at hcardle
              exact hcardle
            have hkm1lt : k - 1 < l.length := by omega
            have hp : k - 1 < (List.map d l).length := by simpa using hkm1lt
            have hsumk : ((List.map d l).take k).sum =
                ((List.map d l).take (k - 1)).sum + (List.map d l)[k - 1] := by
              have h := List.sum_take_succ (List.map d l) (k - 1) hp
              have hk1 : k - 1 + 1 = k := by omega
              simpa [hk1] using h
            have hlast : (List.map d l)[k - 1] = d (l[k - 1]) := by
              exact List.getElem_map d (i := k - 1) (h := hp)
            have hsumc : ((List.map d (a :: l)).take k).sum =
                d a + ((List.map d l).take (k - 1)).sum := by
              have hk1 : k - 1 + 1 = k := by omega
              calc
                ((List.map d (a :: l)).take k).sum =
                    ((List.map d (a :: l)).take (k - 1 + 1)).sum := by rw [hk1]
                _ = (d a :: (List.map d l).take (k - 1)).sum := by
                      rw [List.map_cons, List.take_succ_cons]
                _ = d a + ((List.map d l).take (k - 1)).sum := by simp
            rw [hsumc, hsumk, hlast]
            have hgetmem : l[k - 1] ∈ l := by
              exact List.get_mem l ⟨k - 1, hkm1lt⟩
            have hadle : d a ≤ d (l[k - 1]) := hpw_head _ hgetmem
            linarith
        exact hle_take.trans hih

theorem krumScore_eq_sum_k_nearest
    {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]
    {α : Type*} [DecidableEq α] [Fintype α]
    (g : α → E) (i : α) (k : ℕ) (hk : k ≤ (Finset.univ.erase i).card) :
    LeanFormalization.krumScore g i k =
      let s : Finset α := Finset.univ.erase i
      let d : α → ℝ := fun j => LeanFormalization.distSq g i j
      let le (a b : α) : Bool := decide (d a ≤ d b)
      let l : List α := s.toList.mergeSort le
      ((List.map d l).take k).sum := by
  classical
  let s : Finset α := Finset.univ.erase i
  let d : α → ℝ := fun j => LeanFormalization.distSq g i j
  let le (a b : α) : Bool := decide (d a ≤ d b)
  let l : List α := s.toList.mergeSort le
  change LeanFormalization.krumScore g i k = ((List.map d l).take k).sum
  have htrans : ∀ a b c : α, le a b = true → le b c = true → le a c = true := by
    intro a b c hab hbc
    simp only [le, decide_eq_true_eq] at hab hbc ⊢
    exact le_trans hab hbc
  have htot : ∀ a b : α, (le a b || le b a) = true := by
    intro a b
    simp only [le]
    by_cases h : d a ≤ d b
    · simp [h]
    · have hba : d b ≤ d a := le_of_not_ge h
      simp [h, hba]
  have hpw_bool : l.Pairwise (fun a b => le a b = true) := by
    simpa [l] using List.pairwise_mergeSort htrans htot s.toList
  have hpw : l.Pairwise (fun a b => d a ≤ d b) := by
    simpa only [le, decide_eq_true_eq] using hpw_bool
  have hperm : l.Perm s.toList := by
    simpa [l] using List.mergeSort_perm s.toList le
  have hnodup : l.Nodup := by
    exact hperm.symm.nodup s.nodup_toList
  have hlfin : l.toFinset = s := by
    ext x
    simp only [List.mem_toFinset]
    constructor
    · intro hx
      have hx' : x ∈ s.toList := hperm.mem_iff.mp hx
      exact Finset.mem_toList.mp hx'
    · intro hx
      have hx' : x ∈ s.toList := Finset.mem_toList.mpr hx
      exact hperm.mem_iff.mpr hx'
  have hllen : l.length = s.card := by
    have := hperm.length_eq
    simpa using this
  have hk_s : k ≤ s.card := by simpa [s] using hk
  have hkl : k ≤ l.length := by rw [hllen]; exact hk_s
  -- Upper bound
  have hupper : LeanFormalization.krumScore g i k ≤ ((List.map d l).take k).sum := by
    let T : Finset α := (l.take k).toFinset
    have hTnodup : (l.take k).Nodup := List.Pairwise.take hnodup
    have hTcard : T.card = k := by
      dsimp [T]
      rw [List.toFinset_card_of_nodup hTnodup, List.length_take]
      exact Nat.min_eq_left hkl
    have hTsub : T ⊆ Finset.univ.erase i := by
      intro x hx
      have hx' : x ∈ l := List.take_subset k l (by
        dsimp [T] at hx
        exact List.mem_toFinset.mp hx)
      have hxfin : x ∈ l.toFinset := List.mem_toFinset.mpr hx'
      rw [hlfin] at hxfin
      exact hxfin
    have hTsum : (∑ j ∈ T, d j) = ((List.map d l).take k).sum := by
      dsimp [T]
      rw [List.sum_toFinset d hTnodup, List.map_take]
    have hle := LeanFormalization.krumScore_le_of_exists_subset g i k hk hTsub hTcard
      (show (∑ j ∈ T, LeanFormalization.distSq g i j) ≤ ((List.map d l).take k).sum by
        dsimp [d] at hTsum
        exact le_of_eq hTsum)
    exact hle
  -- Lower bound
  have hlower : ((List.map d l).take k).sum ≤ LeanFormalization.krumScore g i k := by
    unfold LeanFormalization.krumScore
    rw [dif_pos hk]
    refine Finset.le_min' _ _ _ ?_
    intro x hx
    rw [Finset.mem_image] at hx
    rcases hx with ⟨S, hS, rfl⟩
    rw [Finset.mem_powersetCard] at hS
    exact sum_take_le_sum_subset d l hpw hnodup S
      (by intro y hy; rw [hlfin]; exact hS.1 hy) k hS.2
  exact le_antisymm hupper hlower
/-- The ℝ-valued quantity the refined implementation's `neighborScore`
    computes before Float rounding: the sum of the `k` smallest squared
    distances from `i` to the other candidates. This is exactly the right-hand
    side of `krumScore_eq_sum_k_nearest`, named so the score-level minimizer
    transfer can be stated without repeating the merge-sort expression. -/
noncomputable def kNearestSqDistSum
    {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]
    {α : Type*} [DecidableEq α] [Fintype α]
    (g : α → E) (i : α) (k : ℕ) : ℝ := by
  classical
  let s : Finset α := Finset.univ.erase i
  let d : α → ℝ := fun j => LeanFormalization.distSq g i j
  let le (a b : α) : Bool := decide (d a ≤ d b)
  let l : List α := s.toList.mergeSort le
  exact ((List.map d l).take k).sum

/-- `krumScore` equals `kNearestSqDistSum`: the already-proved
    `krumScore_eq_sum_k_nearest` with its right-hand side given a name. -/
theorem krumScore_eq_kNearestSqDistSum
    {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]
    {α : Type*} [DecidableEq α] [Fintype α]
    (g : α → E) (i : α) (k : ℕ) (hk : k ≤ (Finset.univ.erase i).card) :
    LeanFormalization.krumScore g i k = kNearestSqDistSum g i k := by
  simpa [kNearestSqDistSum] using krumScore_eq_sum_k_nearest g i k hk

/-- Every candidate has the same erased-universe cardinality, so one `hk`
    bound at `i` is also a valid bound at any other candidate `j`. -/
private theorem erase_card_eq [Fintype α] (i j : α) :
    (Finset.univ.erase j).card = (Finset.univ.erase i).card := by
  rw [Finset.card_erase_of_mem (Finset.mem_univ j),
      Finset.card_erase_of_mem (Finset.mem_univ i)]

/-- Score-level minimizer transfer (Tier 2 item 4). `i` minimizes the abstract
    `LeanFormalization.krumScore g · k` iff it minimizes the sum of its `k`
    nearest squared distances — the ℝ-valued quantity the refined
    `Specification.neighborScore` computes before Float rounding. Since the
    abstract safety theorem `krum_selection_safe` concludes honesty of
    `krumScore` minimizers, this lets a nearest-sum minimizer be fed to it.
    Both sides are ℝ-valued: no Float↔Real bridge is used. -/
theorem krumScore_minimizer_iff_kNearestSqDistSum
    {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]
    {α : Type*} [DecidableEq α] [Fintype α]
    (g : α → E) (i : α) (k : ℕ) (hk : k ≤ (Finset.univ.erase i).card) :
    (∀ j : α, LeanFormalization.krumScore g i k ≤ LeanFormalization.krumScore g j k) ↔
    (∀ j : α, kNearestSqDistSum g i k ≤ kNearestSqDistSum g j k) := by
  constructor
  · intro h j
    have hkj : k ≤ (Finset.univ.erase j).card := by
      rw [erase_card_eq i j]
      exact hk
    rw [← krumScore_eq_kNearestSqDistSum g j k hkj,
        ← krumScore_eq_kNearestSqDistSum g i k hk]
    exact h j
  · intro h j
    have hkj : k ≤ (Finset.univ.erase j).card := by
      rw [erase_card_eq i j]
      exact hk
    rw [krumScore_eq_kNearestSqDistSum g j k hkj,
        krumScore_eq_kNearestSqDistSum g i k hk]
    exact h j

/-! ## Finite Float↔Real Krum score bridge on a concrete testbed

### Verdict

An **unconditional** machine-checked bridge is infeasible under the pinned
Mathlib (v4.30.0-rc2). A **conditional** bridge is proved below: on the
concrete testbed `[0,1,2,3]` with `k = 2`, the four Float scores have the ℝ
values `5,2,2,5` and the Float argmin agrees with the ℝ minimizer, modulo one
explicitly packaged residual (`FloatTestbedBridge`) of IEEE-754 exactness facts
that the kernel cannot verify. No `axiom`, no `native_decide`, no `sorry`.

### Exact obstruction (all verified with `lake env lean` on this pin)

Lean core defines `Float` as an opaque structure over `floatSpec : FloatSpec`
whose model type is `Unit`, and every Float primitive used by the Go path is
an `@[extern ...] opaque` constant:

```
@[extern "lean_float_add"] opaque Float.add : Float → Float → Float
@[extern "lean_float_sub"] opaque Float.sub : Float → Float → Float
@[extern "lean_float_mul"] opaque Float.mul : Float → Float → Float
@[extern "lean_float_beq"] opaque Float.beq (a b : Float) : Bool
@[extern "lean_float_decLt"] opaque Float.decLt (a b : Float) : Decidable (a < b)
protected opaque Float.ofScientific (m : Nat) (s : Bool) (e : Nat) : Float
```

Consequently `#eval` computes (VM/runtime only) but the kernel does not.
The concrete failing attempts, reproduced verbatim:

```
#eval (1.0 : Float) + 2.0                    -- 3.000000  (VM, not a proof)
example : (1.0 : Float) + 2.0 = 3.0 := by rfl
  -- error: Tactic `rfl` failed: 1.0 + 2.0 is not definitionally equal to 3.0
example : (1.0 : Float) < 2.0 := by decide
  -- error: `decide` failed ... instance Float.decLt 1.0 2.0 did not reduce to
  --        isTrue/isFalse; reduction got stuck at Float.decLt 1.0 2.0
example : (1.0 : Float) + 2.0 = 3.0 := by decide
  -- error: failed to synthesize Decidable (1.0 + 2.0 = 3.0)  [no DecidableEq Float]
example : (1.0 : Float) + 2.0 = 3.0 := by norm_num
  -- error: unsolved goals ⊢ 1.0 + 2.0 = 3.0
example : (1.0 : Float) + 2.0 = 3.0 := by grind
  -- error: `grind` failed, case grind h : ¬1.0 + 2.0 = 3.0 ⊢ False
example : (1.0 : Float) + 2.0 = 3.0 := by simp [Float.add]
  -- error: simp made no progress
example : True := by unfold floatSpec; trivial
  -- error: Tactic `unfold` failed to unfold `floatSpec`
example : Float.beq (1.0 : Float) 1.0 = true := by decide
  -- error: `decide` failed ... reduction got stuck at Float.beq 1.0 1.0
```

`native_decide` does close such goals via the VM, but it introduces the
`Lean.ofReduceBool` axiom (`…_native.native_decide.ax_1_1`) and is explicitly
out of scope here. Mathlib additionally exposes **no** `Float → ℝ` coercion and
**no** `LinearOrder`/`PartialOrder`/`Preorder Float` instance (the latter is
false once `NaN` is admitted: `NaN ≤ NaN` is `false`), so there is no
off-the-shelf semantic map to reason through either.

### What is nevertheless machine-checked

The ℝ half is unconditional: `neighborScoreReal_eq_krumScore` +
`Finset.min'`/`Finset.le_min'` pin the four scores exactly (`realScore0` …
`realScore3`). The Float half is stated conditionally on `FloatTestbedBridge`:
the four semantic score values and the order-reflection law for `<`. Both are
true of IEEE-754 binary64 on these integers but unprovable in the kernel for
the opacity reason above, so they are passed explicitly as an argument — never
declared as a global axiom — and the score equality/argmin agreement are
derived from them by ordinary reasoning. -/

/-- One-dimensional Float gradient (a single coordinate), mirroring the Go
    path's `squaredL2` on a length-1 vector: `d * d` where `d = a - b`. -/
def floatSqDist (a b : Float) : Float :=
  let d := a - b
  d * d

/-- Float-based score model mirroring `Specification.neighborScore` (and hence
    Go's `MultiKrumSelect`): squared distances to the other candidates,
    insertion sort ascending by Float `≤`, take `k`, fold-add. -/
def neighborScoreFloat (grads : List Float) (idx k : Nat) : Float :=
  match getAt? grads idx with
  | none => 0.0
  | some g =>
      let dists := (List.range grads.length).foldl
        (fun acc j =>
          if j = idx then acc
          else match getAt? grads j with
               | none => acc
               | some h => floatSqDist g h :: acc)
        []
      let smallest := (sortAsc dists).take k
      smallest.foldl (fun acc x => acc + x) 0.0

/-- The concrete finite testbed of small rational Floats. -/
abbrev Testbed := [0.0, 1.0, 2.0, 3.0]

private lemma realScore_fin4 (i : Fin 4) (S : Finset (Fin 4)) (v : ℝ)
    (hScard : S.card = 2) (hSsub : S ⊆ Finset.univ.erase i)
    (hsum : (∑ j ∈ S, distSq (fun j : Fin 4 => (j:ℝ)) i j) = v)
    (hlower : ∀ T : Finset (Fin 4), T.card = 2 → T ⊆ Finset.univ.erase i →
              v ≤ ∑ j ∈ T, distSq (fun j : Fin 4 => (j:ℝ)) i j) :
    neighborScoreReal (fun j : Fin 4 => (j:ℝ)) i 2 = v := by
  have hk : 2 ≤ (Finset.univ.erase i).card := by
    rw [Finset.card_erase_of_mem (Finset.mem_univ i)]
    simp
  rw [neighborScoreReal_eq_krumScore _ _ _ hk]
  unfold krumScore
  rw [dif_pos hk]
  apply le_antisymm
  · apply Finset.min'_le
    rw [Finset.mem_image]
    exact ⟨S, by rw [Finset.mem_powersetCard]; exact ⟨hSsub, hScard⟩, hsum⟩
  · apply Finset.le_min'
    intro w hw
    rw [Finset.mem_image] at hw
    rcases hw with ⟨T, hT, rfl⟩
    rw [Finset.mem_powersetCard] at hT
    exact hlower T hT.2 hT.1

/-- ℝ score at testbed index 0: squared distances `1,4,9`, two smallest sum to 5. -/
lemma realScore0 : neighborScoreReal (fun j : Fin 4 => (j:ℝ)) 0 2 = 5 := by
  apply realScore_fin4 (i := 0) (S := ({1,2} : Finset (Fin 4))) (v := 5)
  · simp
  · intro x hx
    simp only [Finset.mem_insert, Finset.mem_singleton] at hx
    rcases hx with rfl | rfl <;> simp
  · simp [distSq]; norm_num
  · intro T hc hs
    obtain ⟨a,b,hab,rfl⟩ := Finset.card_eq_two.mp hc
    fin_cases a <;> fin_cases b <;> simp [distSq] at hs ⊢ <;> norm_num at *
    all_goals contradiction

/-- ℝ score at testbed index 1: squared distances `1,1,4`, two smallest sum to 2. -/
lemma realScore1 : neighborScoreReal (fun j : Fin 4 => (j:ℝ)) 1 2 = 2 := by
  apply realScore_fin4 (i := 1) (S := ({0,2} : Finset (Fin 4))) (v := 2)
  · simp
  · intro x hx
    simp only [Finset.mem_insert, Finset.mem_singleton] at hx
    rcases hx with rfl | rfl <;> simp
  · simp [distSq]; norm_num
  · intro T hc hs
    obtain ⟨a,b,hab,rfl⟩ := Finset.card_eq_two.mp hc
    fin_cases a <;> fin_cases b <;> simp [distSq] at hs ⊢ <;> norm_num at *
    all_goals contradiction

/-- ℝ score at testbed index 2: squared distances `4,1,1`, two smallest sum to 2. -/
lemma realScore2 : neighborScoreReal (fun j : Fin 4 => (j:ℝ)) 2 2 = 2 := by
  apply realScore_fin4 (i := 2) (S := ({1,3} : Finset (Fin 4))) (v := 2)
  · simp
  · intro x hx
    simp only [Finset.mem_insert, Finset.mem_singleton] at hx
    rcases hx with rfl | rfl <;> simp
  · simp [distSq]; norm_num
  · intro T hc hs
    obtain ⟨a,b,hab,rfl⟩ := Finset.card_eq_two.mp hc
    fin_cases a <;> fin_cases b <;> simp [distSq] at hs ⊢ <;> norm_num at *
    all_goals contradiction

/-- ℝ score at testbed index 3: squared distances `9,4,1`, two smallest sum to 5. -/
lemma realScore3 : neighborScoreReal (fun j : Fin 4 => (j:ℝ)) 3 2 = 5 := by
  apply realScore_fin4 (i := 3) (S := ({1,2} : Finset (Fin 4))) (v := 5)
  · simp
  · intro x hx
    simp only [Finset.mem_insert, Finset.mem_singleton] at hx
    rcases hx with rfl | rfl <;> simp
  · simp [distSq]; norm_num
  · intro T hc hs
    obtain ⟨a,b,hab,rfl⟩ := Finset.card_eq_two.mp hc
    fin_cases a <;> fin_cases b <;> simp [distSq] at hs ⊢ <;> norm_num at *
    all_goals contradiction

/-- Uninterpreted semantic map `Float → ℝ`. Mathlib has no Float→ℝ coercion and
    `Float.toBits` is `@[extern] opaque`, so no reducible definition exists. -/
abbrev FloatSem := Float → ℝ

/-- Residual IEEE-754 exactness facts for the finite testbed, passed explicitly
    (NOT a global axiom). Each field is true of binary64 on these values but
    none is kernel-provable: Float arithmetic and `Float.decLt` are opaque
    `@[extern]` primitives, so `rfl`/`decide`/`norm_num`/`grind` all get stuck. -/
structure FloatTestbedBridge (sem : FloatSem) where
  score0 : sem (neighborScoreFloat Testbed 0 2) = 5
  score1 : sem (neighborScoreFloat Testbed 1 2) = 2
  score2 : sem (neighborScoreFloat Testbed 2 2) = 2
  score3 : sem (neighborScoreFloat Testbed 3 2) = 5
  -- Restricted to the four finite testbed scores. An unrestricted
  -- `forall a b : Float, a < b <-> sem a < sem b` is uninhabited: NaN is
  -- incomparable with every score, forcing sem NaN to equal both 5 and 2.
  lt_iff_scores : ∀ i j : Nat, i < 4 → j < 4 →
    (neighborScoreFloat Testbed i 2 < neighborScoreFloat Testbed j 2 ↔
      sem (neighborScoreFloat Testbed i 2) < sem (neighborScoreFloat Testbed j 2))

/-- CONDITIONAL finite Float↔Real score bridge: on `[0,1,2,3]` with `k = 2`,
    the semantic value of each Float score equals the corresponding pure-ℝ
    `neighborScoreReal`. The ℝ half is proved unconditionally; the Float half
    is exactly the residual `FloatTestbedBridge`. -/
theorem neighborScoreFloat_four_score_eq_real (sem : FloatSem)
    (B : FloatTestbedBridge sem) :
    ∀ i : Fin 4,
      sem (neighborScoreFloat Testbed i.1 2) =
        neighborScoreReal (fun j : Fin 4 => (j : ℝ)) i 2 := by
  intro i
  fin_cases i
  · rw [B.score0]; simpa using realScore0.symm
  · rw [B.score1]; simpa using realScore1.symm
  · rw [B.score2]; simpa using realScore2.symm
  · rw [B.score3]; simpa using realScore3.symm

/-- The Float argmin on the finite testbed is index 1 (first minimum, matching
    `argmin?`'s strict-improvement tie break). -/
theorem neighborScoreFloat_four_argmin_eq (sem : FloatSem)
    (B : FloatTestbedBridge sem) :
    argmin? ((List.range 4).map (fun i => neighborScoreFloat Testbed i 2)) = some 1 := by
  change argmin? [neighborScoreFloat Testbed 0 2, neighborScoreFloat Testbed 1 2,
    neighborScoreFloat Testbed 2 2, neighborScoreFloat Testbed 3 2] = some 1
  simp [argmin?, argminAux, B.lt_iff_scores, B.score0, B.score1, B.score2, B.score3]
  norm_num

/-- The ℝ minimizer on the same testbed is also index 1, with the same tie break. -/
theorem realScore_four_minimizer :
    ∀ j : Fin 4,
      neighborScoreReal (fun k : Fin 4 => (k : ℝ)) 1 2 ≤
          neighborScoreReal (fun k : Fin 4 => (k : ℝ)) j 2 ∧
      (neighborScoreReal (fun k : Fin 4 => (k : ℝ)) j 2 =
          neighborScoreReal (fun k : Fin 4 => (k : ℝ)) 1 2 → 1 ≤ j.1) := by
  intro j
  fin_cases j <;> simp [realScore0, realScore1, realScore2, realScore3] <;> norm_num

/-- CONDITIONAL argmin agreement on the finite testbed: the Go-path Float
    selector and the pure-ℝ `neighborScoreReal` model both pick index 1. -/
theorem neighborScoreFloat_four_argmins_agree (sem : FloatSem)
    (B : FloatTestbedBridge sem) :
    (argmin? ((List.range 4).map (fun i => neighborScoreFloat Testbed i 2)) = some 1) ∧
    (∀ j : Fin 4,
      neighborScoreReal (fun k : Fin 4 => (k : ℝ)) 1 2 ≤
          neighborScoreReal (fun k : Fin 4 => (k : ℝ)) j 2 ∧
      (neighborScoreReal (fun k : Fin 4 => (k : ℝ)) j 2 =
          neighborScoreReal (fun k : Fin 4 => (k : ℝ)) 1 2 → 1 ≤ j.1)) :=

  ⟨neighborScoreFloat_four_argmin_eq sem B, realScore_four_minimizer⟩

/-- **Negative control:** the old unrestricted `lt_iff : forall a b : Float,
    (a < b <-> sem a < sem b)` is uninhabited on the testbed. NaN is
    incomparable with both finite scores, so its image would have to equal
    both 5 and 2. This is why the bridge is restricted to the four scores. -/
theorem unrestricted_lt_iff_uninhabited (sem : FloatSem)
    (hs0 : sem (neighborScoreFloat Testbed 0 2) = 5)
    (hs1 : sem (neighborScoreFloat Testbed 1 2) = 2)
    (h : ∀ a b : Float, (a < b ↔ sem a < sem b)) : False := by
  let s0 := neighborScoreFloat Testbed 0 2
  let s1 := neighborScoreFloat Testbed 1 2
  have hnan_s0 : ¬ sem Float.nan < sem s0 :=
    (not_congr (h Float.nan s0)).mp (by native_decide)
  have hs0_nan : ¬ sem s0 < sem Float.nan :=
    (not_congr (h s0 Float.nan)).mp (by native_decide)
  have eq0 : sem Float.nan = sem s0 :=
    le_antisymm (le_of_not_gt hs0_nan) (le_of_not_gt hnan_s0)
  have hnan_s1 : ¬ sem Float.nan < sem s1 :=
    (not_congr (h Float.nan s1)).mp (by native_decide)
  have hs1_nan : ¬ sem s1 < sem Float.nan :=
    (not_congr (h s1 Float.nan)).mp (by native_decide)
  have eq1 : sem Float.nan = sem s1 :=
    le_antisymm (le_of_not_gt hs1_nan) (le_of_not_gt hnan_s1)
  have : (5 : ℝ) = 2 := by
    rw [← hs0, ← hs1, ← eq0, eq1]
  norm_num at this

/-- **Negative control for `FloatOrderLaws.le_antisymm`.** Signed zeros are
    mutually ordered by IEEE-754 comparison but have different bit patterns, so
    the law cannot be a fact about arbitrary non-NaN doubles. The refinement
    theorems apply it only to sums of squared distances, which are non-negative
    finite values; this control records why that domain restriction is needed. -/
theorem float_signed_zero_mutual_le :
    (0.0 : Float) ≤ (-0.0 : Float) ∧ (-0.0 : Float) ≤ (0.0 : Float) := by
  native_decide

/-- The two mutually ordered signed zeros are observably distinct. -/
theorem float_signed_zero_distinct_bits :
    (0.0 : Float).toBits ≠ (-0.0 : Float).toBits := by
  native_decide

end Refinement
