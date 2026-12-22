import LeanFormalization.CommitteeElectionOracleTheorems

/-! Axiom/sorry audit for the committee-election differential slice (issue #700).

Prints the transitive axiom set of every theorem in the slice so CI can fail
if a `sorry`, a `native_decide`, or a custom axiom ever slips in. The expected
dependencies are Lean's standard logic axioms only (`propext`,
`Classical.choice`, `Quot.sound`, and the compiler's `Lean.ofReduceBool` when
proof irrelevance/native evaluation is involved); `sorryAx` and
`native_decide`-generated axioms must never appear.

Run with: cd proofs && lake env lean CommitteeElectionOracleAxioms.lean
-/

#print axioms CommitteeElectionOracle.selectedIDs_length
#print axioms CommitteeElectionOracle.selectedIDs_sortedPairwise
#print axioms CommitteeElectionOracle.selectedIDs_perm_chosen
#print axioms CommitteeElectionOracle.sortedKeys_perm_eq
#print axioms CommitteeElectionOracle.selection_perm_eq
#print axioms CommitteeElectionOracle.selectCommittee_invalidTarget
#print axioms CommitteeElectionOracle.selectCommittee_underQuorum
#print axioms CommitteeElectionOracle.selectCommittee_ok