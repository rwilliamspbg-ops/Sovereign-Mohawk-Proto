import LeanFormalization.AggregationOracle

/-! Axiom/sorry audit for the aggregation differential slice (issue #700).

Prints the transitive axiom set of every theorem in the slice so CI can fail
if a `sorry`, a `native_decide`, or a custom axiom ever slips in. The expected
dependencies are Lean's standard logic axioms only (`propext`,
`Classical.choice`, `Quot.sound`); `sorryAx`, `native_decide`, and custom
`ax_` axioms must never appear.

The theorems are chosen to be kernel-checkable without evaluating `Float`
arithmetic (Lean's kernel does not reduce native float operations), so they
exercise the oracle's control flow and structural contracts rather than
numerical results — the numerical agreement is the job of the Go ↔ Lean
differential test.

Run with: cd proofs && lake env lean AggregationOracleAxioms.lean
-/

/-- The mean core rejects an empty update set before touching any float. -/
theorem runMean_empty_is_error : AggregationOracle.runMean [] = .error .emptyInput := rfl

/-- The Multi-Krum core short-circuits to `precondition` when `n ≤ 2f+2`,
before any distance or score is computed. -/
theorem runMdkrum_precondition_shortcircuit :
    AggregationOracle.runMdkrum [ [1.0, 2.0], [1.0, 2.0], [1.0] ] 1 0 =
      .error (.precondition 3 1) := rfl

/-- A ragged row is reported as `dimensionMismatch` (checked before any float
is inspected). -/
theorem runMdkrum_dimension_mismatch :
    AggregationOracle.runMdkrum
      [ [1.0, 2.0], [1.0, 2.0], [1.0, 2.0], [1.0, 2.0], [1.0, 2.0], [1.0] ] 1 0 =
      .error .dimensionMismatch := rfl

/-- The mean core reports a ragged row as `dimensionMismatch`. -/
theorem runMean_dimension_mismatch :
    AggregationOracle.runMean [ [1.0, 2.0], [1.0] ] = .error .dimensionMismatch := rfl

/-- Rendering the fail-closed tags is total and exact. -/
theorem renderError_tags :
    AggregationOracle.renderError .nonFiniteInput = "ERR nonFiniteInput" ∧
    AggregationOracle.renderError .dimensionMismatch = "ERR dimensionMismatch" ∧
    AggregationOracle.renderError .emptyInput = "ERR emptyInput" ∧
    AggregationOracle.renderError .distanceOverflow = "ERR distanceOverflow" ∧
    AggregationOracle.renderError .nonFiniteMean = "ERR nonFiniteMean" := by
  simp [AggregationOracle.renderError]

/-- `Spec.updates` decodes one update per input row (length preserving). -/
theorem spec_updates_length (s : AggregationOracle.Spec) :
    s.updates.length = s.rows.length := by
  simp [AggregationOracle.Spec.updates]

#print axioms runMean_empty_is_error
#print axioms runMdkrum_precondition_shortcircuit
#print axioms runMdkrum_dimension_mismatch
#print axioms runMean_dimension_mismatch
#print axioms renderError_tags
#print axioms spec_updates_length