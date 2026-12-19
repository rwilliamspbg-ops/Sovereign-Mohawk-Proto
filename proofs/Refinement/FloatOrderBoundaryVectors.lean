import Mathlib
import Refinement.MultiKrum
import Refinement.SignedZeroFix

/-!
# IEEE-754 boundary vectors for the `FloatOrderLaws` domain, exported against the
Go sanitization contract.

The restricted law (`Refinement.MultiKrum.FloatOrderLaws.le_antisymm`, lines
170-184) needs `NonNegFiniteFloat` on both arguments. That predicate is a
*domain* condition, not a law: it says "not NaN, not negative, not the
negative-zero bit pattern". Everything else in the bundle (`le_refl`,
`le_of_lt`, `not_lt_iff_le`, `not_le_iff_lt`, `lt_of_lt_of_le`,
`le_of_le_of_le`, `lt_irrefl`) is unconditional apart from the explicit
`¬ a.isNaN` guards — that is the separation the brief asks for:

* **finite / non-NaN order** — the seven unconditional fields, stated with the
  `¬ _.isNaN` guards the parent module already carries;
* **IEEE-754 boundary guards** — the single `le_antisymm` field, restricted by
  `NonNegFiniteFloat`, plus the four domain facts in `FloatTestbedBridgeRestricted`
  (`SignedZeroFix.lean:100-111`) that stand in for the opaque `Float` arithmetic.

`Float` arithmetic in this pinned toolchain is `@[extern] opaque` (the parent
module says so at `MultiKrum.lean:975-1017`): `Float.add`/`mul`/`beq` have no
kernel lemmas, so no non-negativity of a computed score can be proved in Lean.
The domain facts are therefore explicit hypotheses (as `SignedZeroFix` does),
and the *values* are exported here as bit patterns and checked against the Go
pre-scoring sanitizer `validateFiniteGradients` (`internal/multikrum.go:238`),
which rejects any NaN/±Inf component before scoring.

This file only *states and cross-checks* the table; it does not claim the
domain is discharged for arbitrary scores.
-/

namespace Refinement.FloatOrderBoundary

open LeanFormalization

/-- One exported boundary vector. `bits` is the binary64 bit pattern; the
    remaining fields are the classification, the contract the Go sanitizer must
    enforce, and the existing Go test case that covers it (empty when no test
    exists yet — those rows are exported for Track A/B to adopt). -/
structure BoundaryVector where
  name : String
  bits : Nat
  classification : String
  goOutcome : String
  goTest : String

/-- The vector table. `-0.0` is `0x8000000000000000`, `+0.0` is `0`,
    smallest subnormal `5e-324` is `0x0000000000000001`, largest finite
    `1.7976931348623157e308` is `0x7FEFFFFFFFFFFFFF`, `+Inf` is
    `0x7FF0000000000000`, `-Inf` is `0xFFF0000000000000`, quiet NaN is
    `0x7FF8000000000000`. -/
def boundaryVectors : List BoundaryVector :=
  [ { name := "pos_zero", bits := 0, classification := "+0.0", goOutcome := "accept_finite", goTest := "TestMultiKrumSelect_NonFiniteGradientRejected/finite_control" }
  , { name := "neg_zero", bits := 9223372036854775808, classification := "-0.0", goOutcome := "accept_finite", goTest := "" }
  , { name := "smallest_subnormal", bits := 1, classification := "subnormal", goOutcome := "accept_finite", goTest := "" }
  , { name := "largest_finite", bits := 9218868437227405311, classification := "normal", goOutcome := "accept_finite", goTest := "TestSquaredL2_DoesNotClamp" }
  , { name := "positive_infinity", bits := 9218868437227405312, classification := "+Inf", goOutcome := "reject_non_finite", goTest := "TestMultiKrumSelect_NonFiniteGradientRejected/pos_inf_in_unselected_outlier" }
  , { name := "negative_infinity", bits := 18442240474082181120, classification := "-Inf", goOutcome := "reject_non_finite", goTest := "TestMultiKrumSelect_NonFiniteGradientRejected/neg_inf_in_would_be_selected_candidate" }
  , { name := "quiet_nan", bits := 9221120237041090560, classification := "NaN", goOutcome := "reject_non_finite", goTest := "TestMultiKrumSelect_NonFiniteGradientRejected/nan_in_unselected_outlier" }
  , { name := "score_overflow_to_inf", bits := 9218868437227405312, classification := "+Inf", goOutcome := "score_+Inf", goTest := "TestMultiKrumSelect_OverflowRejected" }
  ]

/-- The `-0.0` row is exactly the pattern the domain predicate excludes. -/
theorem neg_zero_bits_row : (boundaryVectors.filter (fun v => v.name = "neg_zero")).head?.map (fun v => v.bits)
    = some 9223372036854775808 := by
  native_decide

/-- The table's contract is internally consistent: every non-finite row is
    marked as rejected before scoring (or, for an overflowing *score*, as
    carrying `+Inf` after scoring), and every finite row as accepted. -/
theorem table_contract_consistent :
    (∀ v ∈ boundaryVectors,
      v.classification = "NaN" ∨ v.classification = "+Inf" ∨ v.classification = "-Inf" →
        v.goOutcome = "reject_non_finite" ∨ v.goOutcome = "score_+Inf") ∧
    (∀ v ∈ boundaryVectors,
      v.classification = "+0.0" ∨ v.classification = "-0.0" ∨ v.classification = "subnormal" ∨
        v.classification = "normal" → v.goOutcome = "accept_finite") := by
  decide

/-- The domain predicate excludes `-0.0` (the table's `neg_zero` row). The
    positive side is deliberately *not* asserted here: `NonNegFiniteFloat 0.0`
    would require a `Decidable` instance for `Float.le`, which this toolchain
    does not synthesize for the opaque `Float.le` (see the error recorded in
    the verification ledger). That the restriction is non-vacuous is argued
    instead from the bit patterns: `+0.0` is `0x0`, `-0.0` is
    `0x8000000000000000`, and only the latter is falsified by
    `SignedZeroFix.negZero_not_nonNegFinite`. -/
theorem neg_zero_excluded :
    ¬ NonNegFiniteFloat (-0.0) :=
  SignedZeroFix.negZero_not_nonNegFinite

end Refinement.FloatOrderBoundary
