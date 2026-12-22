import LeanFormalization.CommitteeElectionOracle
import Mathlib.Data.List.Sort

/-! #
Theorems for the committee-election selection oracle (`CommitteeElectionOracle.lean`).

These are kernel-checked properties of the executable oracle used as the Lean
side of the Go ↔ Lean differential slice (issue #700). They pin the
*structural* behaviour of the selection core that the differential harness
compares against Go:

* the selected list has the expected length (`min target valid.length`);
* the selected IDs are lexicographically sorted (the runtime's final sort);
* the selected IDs are a permutation of the ID suffixes of the chosen prefix;
* the result is invariant under reordering the verified candidates
  (determinism — the runtime must not depend on candidate arrival order);
* fail-closed outcomes for zero target and under-quorum.

Scope limits (same as the oracle header): this is the *selection core* only.
No VRF/beacon/signature verification is modelled, no score computation is
modelled, and no aggregation is modelled. The scores are 32-byte big-endian
encodings of a `Nat` and IDs are UTF-8 byte sequences, so the flat-key order
is Go's `(bytes.Compare(score), nodeID)` order.

No `sorry`, no `axiom`, no `native_decide`.
-/

namespace CommitteeElectionOracle

variable {valid : List EKey}

/-- The selected ID list has length `min target valid.length`: the take is
bounded by the candidate count, and a zero target yields the empty list (which
`selectCommittee` instead rejects as `invalidTarget`). -/
theorem selectedIDs_length (target : Nat) :
    (selectedIDs target valid).length = min target valid.length := by
  simp only [selectedIDs, sortedKeys, List.length_insertionSort, List.length_map,
    List.length_take]

/-- The selected IDs are sorted lexicographically — the runtime's final
`sort.Strings` over the chosen node IDs. -/
theorem selectedIDs_sortedPairwise (target : Nat) :
    (selectedIDs target valid).Pairwise (· ≤ ·) := by
  simp only [selectedIDs, sortedKeys]
  exact List.pairwise_insertionSort (fun a b : List Nat => a ≤ b)
    (((sortedKeys valid).take target).map (fun k => k.drop scoreLen))

/-- The selected IDs are a permutation of the ID suffixes of the chosen
score-ordered prefix: selection never invents or drops a candidate. -/
theorem selectedIDs_perm_chosen (target : Nat) :
    (selectedIDs target valid).Perm
      (((sortedKeys valid).take target).map (fun k => k.drop scoreLen)) := by
  simp only [selectedIDs]
  exact List.perm_insertionSort (r := (· ≤ ·))
    (((sortedKeys valid).take target).map (fun k => k.drop scoreLen))

/-- Insertion sort on flat keys is invariant under permutation of the input:
the sorted order depends only on the multiset of keys. -/
theorem sortedKeys_perm_eq (l₁ l₂ : List EKey) (h : l₁.Perm l₂) :
    sortedKeys l₁ = sortedKeys l₂ := by
  unfold sortedKeys
  have hperm : (l₁.insertionSort (r := (· ≤ ·))).Perm
      (l₂.insertionSort (r := (· ≤ ·))) :=
    (List.perm_insertionSort (r := (· ≤ ·)) l₁).trans
      (h.trans (List.perm_insertionSort (r := (· ≤ ·)) l₂).symm)
  exact hperm.eq_of_pairwise'
    (List.pairwise_insertionSort (r := (· ≤ ·)) l₁)
    (List.pairwise_insertionSort (r := (· ≤ ·)) l₂)

/-- Determinism: reordering the verified candidates does not change the
selected IDs. This is the property the Go runtime relies on when candidate
arrival order is not canonical. -/
theorem selection_perm_eq (l₁ l₂ : List EKey) (h : l₁.Perm l₂) (target : Nat) :
    selectedIDs target l₁ = selectedIDs target l₂ := by
  have hrank : sortedKeys l₁ = sortedKeys l₂ := sortedKeys_perm_eq l₁ l₂ h
  unfold selectedIDs
  rw [hrank]

/-- Zero target is rejected before any candidate is considered. -/
theorem selectCommittee_invalidTarget {target : Nat} {valid : List EKey}
    (h : target = 0) :
    selectCommittee target valid = .error .invalidTarget := by
  simp [selectCommittee, h]

/-- Under-quorum rejection: fewer valid candidates than the target. -/
theorem selectCommittee_underQuorum {target : Nat} {valid : List EKey}
    (h0 : target ≠ 0) (h : valid.length < target) :
    selectCommittee target valid = .error (.underQuorum valid.length target) := by
  simp [selectCommittee, h0, h]

/-- Successful selection returns exactly the oracle's selected IDs. -/
theorem selectCommittee_ok {target : Nat} {valid : List EKey}
    (h0 : target ≠ 0) (h' : target ≤ valid.length) :
    selectCommittee target valid = .ok (selectedIDs target valid) := by
  simp [selectCommittee, h0, not_lt.mpr h']

end CommitteeElectionOracle