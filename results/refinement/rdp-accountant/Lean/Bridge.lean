import Refinement.RDPAccountant

/-!
# RDP accountant bridge: Lean theorem reference and pinned rational values

Lean half of `results/refinement/rdp-accountant/`. Go's additive ledger is
exact rational arithmetic (`*big.Rat`); Lean's `composeRDP`/`rdpAccountant`
is a left fold over `List ℚ`. Because both sides are exact rationals, the
pinned vectors below are *kernel-checkable in Lean*, not merely `#eval`-copied.

Checked here:

* the flat 4-step ledger equals `13/25` (Go pins the same value);
* the two-shard grouping yields `1/4` and `27/100` and the same total
  (Go pins the same shard values);
* the Gaussian step at `alpha = 10, sigma = 2` equals `5/4`
  (Go's `RecordGaussianStepRDP` pins the same value);
* the append/monotonicity/budget-shift theorems and their axiom provenance.

What is NOT re-derived here: the `(ε, δ)` conversion uses `Real.log`, which is
noncomputable, so Lean states `rdp_budget_conversion_shift` (an equivalence,
proved by `linarith` after unfolding) and does not numerically evaluate the
conversion. Go's converted epsilon is printed at float64 precision and is not
part of the exact rational pin.
-/

open Refinement

/-- Flat 4-step ledger: Go `flat_ledger.total_epsilon = "13/25"`. -/
example : Specification.composeRDP [1/10, 3/20, 7/100, 1/5] = 13/25 := by
  norm_num [Specification.composeRDP]

/-- Shard grouping: shard-a `1/4`, shard-b `27/100`, total still `13/25`.
    Matches Go `shard_split.shards = {"shard-a": "1/4", "shard-b": "27/100"}`. -/
example : Specification.composeRDP [1/10, 3/20] = 1/4 := by
  norm_num [Specification.composeRDP]

example : Specification.composeRDP [7/100, 1/5] = 27/100 := by
  norm_num [Specification.composeRDP]

example : Specification.composeRDP ([1/10, 3/20] ++ [7/100, 1/5]) = 13/25 := by
  norm_num [Specification.composeRDP]

/-- Gaussian step at the production order alpha = 10 and sigma = 2:
    `10 / (2 * 2^2) = 5/4`. Matches Go `gaussian_step.total_epsilon = "5/4"`. -/
example : (10 : ℚ) / (2 * (2 : ℚ) ^ 2) = 5/4 := by norm_num

/-- Grouping does not change the total (`accountant_impl_append`). -/
example : accountantImpl ([1/10, 3/20] ++ [7/100, 1/5])
    = accountantImpl [1/10, 3/20] + accountantImpl [7/100, 1/5] := by
  rw [accountant_impl_append]

/- Bounding the converted quantity is equivalent to bounding the raw ledger
   by `budget - log(1/delta)/(alpha-1)`, not by `budget`. -/
#check rdp_budget_conversion_shift
#print axioms rdp_budget_conversion_shift

#check rdpToApproxDP_mono
#print axioms rdpToApproxDP_mono

#check accountant_impl_append
#print axioms accountant_impl_append

#check accountant_impl_monotone_append
#print axioms accountant_impl_monotone_append

#check accountant_impl_preserves_budget
#print axioms accountant_impl_preserves_budget

/- The packaged flat-ledger pin, stated once. -/
example : Specification.composeRDP [1/10, 3/20, 7/100, 1/5] = 13/25 := by
  norm_num [Specification.composeRDP]
