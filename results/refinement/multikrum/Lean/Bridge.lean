import Refinement.MultiKrum

/-!
# Multi-Krum bridge: Lean theorem reference and pinned value re-checks

This file is the Lean half of `results/refinement/multikrum/`. It does not
prove anything new about the Go binary (Lean cannot invoke Go). It

1. pins the Lean theorem statements this package relies on (`#check`),
2. records their axiom provenance (`#print axioms`), and
3. re-checks, in the kernel, the concrete ℝ-valued facts that the Go-side
   pinned vectors exercise: the four Krum scores of the testbed
   `[0,1,2,3]` at `k = 2` are `5, 2, 2, 5`, and the `n > 2f+2` guard
   arithmetic behind Go's `neighbors = n - f - 2`.

The Go side pins the selected indices and gradients for the same inputs; the
repo's own tests `internal/multikrum_lean_correspondence_test.go` and
`internal/multikrum_lean_differential_test.go` carry the hardcoded Lean-derived
expected values (four `m=1` vectors plus two `m>1` vectors) and a 2000-case
differential run. See `expected/lean_output.txt` and the runner output.

Scope reminder: the Float half of the Go↔Lean relation is *not* decided in the
kernel (Lean's `Float` comparisons are opaque `@[extern]` primitives and Mathlib
has no `Float → ℝ` coercion). The unconditional part here is the ℝ score model
and the parameter-guard arithmetic; the Float selection agreement is empirical.
-/

open Refinement

/-- The four ℝ scores on `[0,1,2,3]` with `k = 2`, packaged as one statement
    whose components are the proved lemmas `realScore0`..`realScore3`. -/
theorem pinned_testbed_scores :
    LeanFormalization.neighborScoreReal (fun j : Fin 4 => (j : ℝ)) 0 2 = 5 ∧
    LeanFormalization.neighborScoreReal (fun j : Fin 4 => (j : ℝ)) 1 2 = 2 ∧
    LeanFormalization.neighborScoreReal (fun j : Fin 4 => (j : ℝ)) 2 2 = 2 ∧
    LeanFormalization.neighborScoreReal (fun j : Fin 4 => (j : ℝ)) 3 2 = 5 :=
  ⟨realScore0, realScore1, realScore2, realScore3⟩

/-- Go's `neighbors = n - f - 2` under `n > 2f + 2` is at least 1 and below
    `n - 1`, so Lean's internal `min k (len-1)` clamp never fires. Checked
    concretely at `n = 7, f = 1` (`k = 4`) and `n = 4, f = 0` (`k = 2`). -/
example : 1 ≤ 7 - 1 - 2 ∧ 7 - 1 - 2 < 7 - 1 := by omega
example : 1 ≤ 4 - 0 - 2 ∧ 4 - 0 - 2 < 4 - 1 := by omega

/- The `m = 1` general-selection theorem, stated exactly as proved. -/
#check multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl
#print axioms multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl

/- `multiKrumSelectSafe` matches Go's accept/reject envelope. -/
#check multiKrumSelectSafe_eq_impl
#print axioms multiKrumSelectSafe_eq_impl
#check multiKrumSelectSafe_none_outside_envelope
#print axioms multiKrumSelectSafe_none_outside_envelope

/- The derived-neighbor-count lemmas and the score-level bridge. -/
#check go_neighbors_valid
#print axioms go_neighbors_valid
#check go_neighbors_no_clamp
#print axioms go_neighbors_no_clamp
#check krumScore_eq_sum_k_nearest
#print axioms krumScore_eq_sum_k_nearest
#check krumScore_minimizer_iff_kNearestSqDistSum
#print axioms krumScore_minimizer_iff_kNearestSqDistSum

/- Axiom provenance of the packaged pinned-value theorem. -/
#print axioms pinned_testbed_scores