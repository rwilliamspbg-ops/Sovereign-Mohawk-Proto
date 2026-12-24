import LeanFormalization.Anchor.Merkle

/-!
# Anchor Merkle — balanced (O(log n)) construction and its soundness

This module adds a **balanced** binary Merkle tree alongside the skewed
append-stable tree of `LeanFormalization.Anchor.Merkle`.  The new construction is
`treeBal`: it splits the log at the largest power of two strictly below the length,
so every root-to-leaf path has logarithmic length (see `treeBal_depth` and
`treeBal_pathLen_bound`).  It is *not* append-stable for arbitrary appends: at any
non-power-of-two length the next append changes the split, so the old root is not a
node of the new tree.  What is proved is boundary append-stability — when the log
length is a power of two and the appended block is shorter, the old tree is exactly
the left child of the new root (`treeBal_append_of_pow2_left`).

Soundness is stated for the balanced tree directly: a valid path reconstructs the
root only for a leaf that is in the log (`treeBal_inclusion_sound_log`), and the
negative controls (tampered leaf, tampered sibling, non-member) hold.  The
underlying engine is the tree-parametric soundness theorem `merkle_inclusion_sound`
from `Merkle.lean`; this module supplies the balanced tree and its depth bound.

All results are kernel-checked from the abstract `HashFn` interface.  No axioms,
no `sorry`, no `native_decide`, and no concrete hash implementation are used.
-/

namespace Anchor

variable {leaf : Type} {Digest : Type}

/-- Largest power of two strictly below `n` (for `n ≥ 2`).  This is the split
point of the balanced tree: the left child gets the first `balSplit n` leaves and
the right child the rest. -/
def balSplit (n : Nat) : Nat := 2 ^ (n - 1).log2

/-- `Nat.log2_lt` with named arguments, for readability. -/
theorem log2_lt_iff (n k : Nat) (hn : n ≠ 0) : (n.log2 < k ↔ n < 2 ^ k) :=
  Nat.log2_lt hn

theorem log2_lt_of_lt_pow (n k : Nat) (hn : n ≠ 0) (h : n < 2 ^ k) : n.log2 < k :=
  (log2_lt_iff n k hn).mpr h

theorem lt_pow_of_log2_lt (n k : Nat) (hn : n ≠ 0) (h : n.log2 < k) : n < 2 ^ k :=
  (log2_lt_iff n k hn).mp h

theorem self_le_pow_log2 (n : Nat) (hn : n ≠ 0) : 2 ^ n.log2 ≤ n := by
  exact Nat.le_of_not_gt (fun h => by
    have : n.log2 < n.log2 := log2_lt_of_lt_pow n (n.log2) hn h
    exact Nat.lt_irrefl _ this)

theorem log2_le {a b : Nat} (h : a ≤ b) : a.log2 ≤ b.log2 := by
  rcases Nat.eq_zero_or_pos a with rfl | ha
  · simp
  · exact Nat.le_of_not_gt (fun hlt => by
      have hb0 : b ≠ 0 := by omega
      have hb' : b < 2 ^ a.log2 := lt_pow_of_log2_lt b a.log2 (by omega) hlt
      have ha' : 2 ^ a.log2 ≤ a := self_le_pow_log2 a (by omega)
      omega)

theorem le_log2_of_pow_le {n k : Nat} (h : 2 ^ k ≤ n) : k ≤ n.log2 := by
  apply Nat.le_of_not_gt
  intro hlt
  have hpos : 0 < 2 ^ k := Nat.pow_pos (by decide)
  have hn : n ≠ 0 := by omega
  have hn' : n < 2 ^ k := lt_pow_of_log2_lt n k hn hlt
  exact Nat.not_lt_of_ge h hn'

theorem two_pow_sub_one_le (k : Nat) (hk : 1 ≤ k) : 2 ^ (k - 1) ≤ 2 ^ k - 1 := by
  cases k with
  | zero => omega
  | succ k' =>
      have h : 2 ^ (k' + 1) = 2 ^ k' + 2 ^ k' := by
        rw [Nat.pow_succ, Nat.mul_comm, Nat.two_mul]
      rw [show k' + 1 - 1 = k' by omega, h]
      have hp : 1 ≤ 2 ^ k' := Nat.one_le_pow k' 2 (by decide)
      omega

theorem log2_two_pow_sub_one (k : Nat) (hk : 1 ≤ k) : (2 ^ k - 1).log2 = k - 1 := by
  apply Nat.le_antisymm
  · have hpos : 0 < 2 ^ k := Nat.pow_pos (by decide)
    have h2k : 2 ≤ 2 ^ k := by
      cases k with
      | zero => omega
      | succ k' =>
          rw [Nat.pow_succ]
          have hp : 1 ≤ 2 ^ k' := Nat.one_le_pow k' 2 (by decide)
          omega
    have hlt : (2 ^ k - 1).log2 < k :=
      log2_lt_of_lt_pow (2 ^ k - 1) k (by omega) (by omega)
    exact Nat.le_sub_one_of_lt hlt
  · exact le_log2_of_pow_le (two_pow_sub_one_le k hk)

theorem balSplit_pos (n : Nat) : 0 < balSplit n := by
  unfold balSplit
  exact Nat.pow_pos (by decide)

theorem balSplit_lt {n : Nat} (hn : 2 ≤ n) : balSplit n < n := by
  unfold balSplit
  have h : 2 ^ (n - 1).log2 ≤ n - 1 := self_le_pow_log2 (n - 1) (by omega)
  omega

theorem balSplit_pow_two (k : Nat) (hk : 1 ≤ k) : balSplit (2 ^ k) = 2 ^ (k - 1) := by
  unfold balSplit
  rw [log2_two_pow_sub_one k hk]

theorem two_pow_le_two_pow_succ (k : Nat) : 2 ^ k ≤ 2 ^ (k + 1) := by
  rw [Nat.pow_succ]
  have hp : 0 < 2 ^ k := Nat.pow_pos (by decide)
  omega

theorem two_le_pow_two {k : Nat} (hk : 1 ≤ k) : 2 ≤ 2 ^ k := by
  cases k with
  | zero => omega
  | succ k' =>
      rw [Nat.pow_succ]
      have hp : 1 ≤ 2 ^ k' := Nat.one_le_pow k' 2 (by decide)
      omega

/-- The right child of the split at `n` is strictly below `2 ^ n.log2`, i.e. its
length has strictly smaller binary logarithm.  This is what makes the general depth
induction close. -/
theorem sub_balSplit_lt_two_pow_log2 {n : Nat} (hn : 2 ≤ n) :
    n - balSplit n < 2 ^ n.log2 := by
  by_cases hpow : n = 2 ^ n.log2
  · have hk : 1 ≤ n.log2 := by
      have h2 : 2 ≤ 2 ^ n.log2 := by rw [← hpow]; exact hn
      rcases Nat.eq_zero_or_pos n.log2 with h0 | hpos
      · rw [h0] at h2; simp at h2
      · omega
    have hsplit' : balSplit n = 2 ^ (n.log2 - 1) := by
      conv =>
        lhs
        rw [hpow]
      exact balSplit_pow_two (n.log2) hk
    rw [hsplit']
    have hpos : 0 < 2 ^ (n.log2 - 1) := Nat.pow_pos (by decide)
    omega
  · have hlog : (n - 1).log2 = n.log2 := by
      apply Nat.le_antisymm
      · exact log2_le (Nat.sub_le _ _)
      · apply le_log2_of_pow_le
        have hle : 2 ^ n.log2 ≤ n - 1 := by
          have hle' : 2 ^ n.log2 ≤ n := self_le_pow_log2 n (by omega)
          omega
        exact hle
    unfold balSplit
    rw [hlog]
    have h : n < 2 ^ (n.log2 + 1) :=
      lt_pow_of_log2_lt n (n.log2 + 1) (by omega) (Nat.lt_succ_self _)
    omega

/-- Balanced Merkle tree: split at the largest power of two strictly below the
length.  Leaves, in left-to-right order, are the log entries. -/
def treeBal : List leaf → MerkleTree leaf
  | [] => .empty
  | [l] => .leaf l
  | l :: l' :: rest =>
      let m := balSplit (l :: l' :: rest).length
      .node (treeBal ((l :: l' :: rest).take m)) (treeBal ((l :: l' :: rest).drop m))
  termination_by xs => xs.length
  decreasing_by
    · rw [List.length_take]
      have hlen : 2 ≤ (l :: l' :: rest).length := by simp
      have hlt : balSplit (l :: l' :: rest).length < (l :: l' :: rest).length :=
        balSplit_lt hlen
      rw [Nat.min_eq_left (Nat.le_of_lt hlt)]
      omega
    · rw [List.length_drop]
      have hlen : 2 ≤ (l :: l' :: rest).length := by simp
      have hpos : 0 < balSplit (l :: l' :: rest).length := balSplit_pos _
      omega

/-- Unfolding of `treeBal` when the list has at least two entries. -/
theorem treeBal_eq (xs : List leaf) (h : 2 ≤ xs.length) :
    treeBal xs = .node (treeBal (xs.take (balSplit xs.length)))
      (treeBal (xs.drop (balSplit xs.length))) := by
  cases xs with
  | nil => simp at h
  | cons l rest =>
      cases rest with
      | nil => simp at h
      | cons l' rest' =>
          rw [treeBal.eq_3 l l' rest']

/-- Height of a Merkle tree: leaves have height 1. -/
def merkleDepth : MerkleTree leaf → Nat
  | .empty => 0
  | .leaf _ => 1
  | .node a b => max (merkleDepth a) (merkleDepth b) + 1

/-- Depth of a balanced tree whose length is a power of two: at most `k + 1`. -/
theorem treeBal_depth_pow2 (k : Nat) (xs : List leaf) (h : xs.length = 2 ^ k) :
    merkleDepth (treeBal xs) ≤ k + 1 := by
  induction k generalizing xs with
  | zero =>
      have h1 : xs.length = 1 := by simpa using h
      cases xs with
      | nil => simp at h1
      | cons l rest =>
          cases rest with
          | nil => simp [treeBal, merkleDepth]
          | cons l' rest' => simp at h1
  | succ k ih =>
      have hk : 1 ≤ k + 1 := by omega
      have hsplit : balSplit (2 ^ (k + 1)) = 2 ^ k := balSplit_pow_two (k + 1) hk
      have hn2 : 2 ≤ xs.length := by
        rw [h]
        exact two_le_pow_two (by omega)
      rw [treeBal_eq xs hn2]
      simp only [merkleDepth]
      have htake : (xs.take (balSplit xs.length)).length = 2 ^ k := by
        rw [List.length_take, h, hsplit]
        exact Nat.min_eq_left (two_pow_le_two_pow_succ k)
      have hdrop : (xs.drop (balSplit xs.length)).length = 2 ^ k := by
        rw [List.length_drop, h, hsplit, Nat.pow_succ]
        have hp : 0 < 2 ^ k := Nat.pow_pos (by decide)
        omega
      have h1 := ih (xs.take (balSplit xs.length)) htake
      have h2 := ih (xs.drop (balSplit xs.length)) hdrop
      omega

/-- Depth of a balanced tree is at most `log2 n + 2`, where `n` is the number of
leaves.  This is the concrete path-length bound for the balanced construction. -/
theorem treeBal_depth_aux (n : Nat) (xs : List leaf) (h : xs.length = n) :
    merkleDepth (treeBal xs) ≤ n.log2 + 2 := by
  revert xs
  exact Nat.strongRecOn (motive := fun n => ∀ xs : List leaf, xs.length = n →
    merkleDepth (treeBal xs) ≤ n.log2 + 2) n (fun n ih xs h => by
    cases xs with
    | nil => simp [treeBal, merkleDepth]
    | cons l rest =>
        cases rest with
        | nil => simp [treeBal, merkleDepth]
        | cons l' rest' =>
            let xs : List leaf := l :: l' :: rest'
            have hn : xs.length = n := by simpa [xs] using h
            have hn2 : 2 ≤ xs.length := by simp [xs]
            change merkleDepth (treeBal xs) ≤ n.log2 + 2
            rw [treeBal_eq xs hn2, hn]
            simp only [merkleDepth]
            have hlt : balSplit n < n := balSplit_lt (by omega)
            have hpos : 0 < balSplit n := balSplit_pos n
            have htake : (xs.take (balSplit n)).length = balSplit n := by
              rw [List.length_take, hn]
              exact Nat.min_eq_left (Nat.le_of_lt hlt)
            have hdrop : (xs.drop (balSplit n)).length = n - balSplit n := by
              rw [List.length_drop, hn]
            have hleft : merkleDepth (treeBal (xs.take (balSplit n))) ≤ (n - 1).log2 + 1 := by
              rw [show balSplit n = 2 ^ (n - 1).log2 from rfl]
              exact treeBal_depth_pow2 ((n - 1).log2) (xs.take (balSplit n)) (by
                rw [htake, balSplit])
            have hright0 := ih (n - balSplit n) (by omega) (xs.drop (balSplit n)) hdrop
            have hright : merkleDepth (treeBal (xs.drop (balSplit n))) ≤ n.log2 + 1 := by
              have hltpow : n - balSplit n < 2 ^ n.log2 :=
                sub_balSplit_lt_two_pow_log2 (by omega)
              have hlog : (n - balSplit n).log2 < n.log2 :=
                log2_lt_of_lt_pow (n - balSplit n) n.log2 (by omega) hltpow
              omega
            have hleft' : merkleDepth (treeBal (xs.take (balSplit n))) ≤ n.log2 + 1 := by
              have := hleft
              have hlog : (n - 1).log2 ≤ n.log2 := log2_le (Nat.sub_le _ _)
              omega
            have hmax : max (merkleDepth (treeBal (xs.take (balSplit n))))
                (merkleDepth (treeBal (xs.drop (balSplit n)))) ≤ n.log2 + 1 :=
              (Nat.max_le).mpr ⟨hleft', hright⟩
            exact Nat.succ_le_succ hmax)

/-- Depth of a balanced tree is at most `log2 n + 2`, where `n` is the number of
leaves.  Restated without the auxiliary length equation. -/
theorem treeBal_depth (xs : List leaf) : merkleDepth (treeBal xs) ≤ xs.length.log2 + 2 :=
  treeBal_depth_aux xs.length xs rfl

/-- Length of an inclusion path: the leaf counts as one node, each `up` step adds
one. -/
def pathLen : MerklePath leaf Digest → Nat
  | .done _ => 1
  | .up _ _ rest => pathLen rest + 1

/-- Any path validating in a tree is no longer than the tree height. -/
theorem pathLen_le_depth (h : HashFn leaf Digest) {t : MerkleTree leaf} {l : leaf}
    {p : MerklePath leaf Digest} (hp : pathIn h t l p) :
    pathLen p ≤ merkleDepth t := by
  refine pathIn.rec (motive := fun t l p _ => pathLen p ≤ merkleDepth t) ?done ?left ?right hp
  · intro l
    simp [pathLen, merkleDepth]
  · intro l p t r _ ih
    simp only [pathLen, merkleDepth]
    exact Nat.le_trans (Nat.succ_le_succ ih)
      (Nat.add_le_add_right (Nat.le_max_left _ _) 1)
  · intro l p t r _ ih
    simp only [pathLen, merkleDepth]
    exact Nat.le_trans (Nat.succ_le_succ ih)
      (Nat.add_le_add_right (Nat.le_max_right _ _) 1)

/-- **Concrete path-length bound.**  Any inclusion path for a leaf of the balanced
tree of `n` leaves has length at most `log2 n + 2`. -/
theorem treeBal_pathLen_bound (h : HashFn leaf Digest) (xs : List leaf) (l : leaf)
    (p : MerklePath leaf Digest) (hp : pathIn h (treeBal xs) l p) :
    pathLen p ≤ xs.length.log2 + 2 :=
  Nat.le_trans (pathLen_le_depth (h := h) (t := treeBal xs) (l := l) (p := p) hp) (treeBal_depth xs)

/-- The leaves of the balanced tree are exactly the log, in order. -/
theorem treeBal_leaves_aux (n : Nat) (xs : List leaf) (h : xs.length = n) :
    MerkleTree.leaves (treeBal xs) = xs := by
  revert xs
  exact Nat.strongRecOn (motive := fun n => ∀ xs : List leaf, xs.length = n →
    MerkleTree.leaves (treeBal xs) = xs) n (fun n ih xs h => by
    cases xs with
    | nil => rw [treeBal.eq_1]; rfl
    | cons l rest =>
        cases rest with
        | nil => rw [treeBal.eq_2]; rfl
        | cons l' rest' =>
            let xs : List leaf := l :: l' :: rest'
            have hn : xs.length = n := by simpa [xs] using h
            have hn2 : 2 ≤ xs.length := by simp [xs]
            change MerkleTree.leaves (treeBal xs) = xs
            rw [treeBal_eq xs hn2, hn]
            simp only [MerkleTree.leaves]
            have hlt : balSplit n < n := balSplit_lt (by omega)
            have hpos : 0 < balSplit n := balSplit_pos n
            have htake : (xs.take (balSplit n)).length = balSplit n := by
              rw [List.length_take, hn]
              exact Nat.min_eq_left (Nat.le_of_lt hlt)
            have hdrop : (xs.drop (balSplit n)).length = n - balSplit n := by
              rw [List.length_drop, hn]
            have h1 := ih (balSplit n) (by omega) (xs.take (balSplit n)) htake
            have h2 := ih (n - balSplit n) (by omega) (xs.drop (balSplit n)) hdrop
            rw [h1, h2, List.take_append_drop])

/-- The leaves of the balanced tree are exactly the log, in order. -/
theorem treeBal_leaves (xs : List leaf) : MerkleTree.leaves (treeBal xs) = xs :=
  treeBal_leaves_aux xs.length xs rfl

/-- **Boundary append-stability.**  If the log length is a power of two at least
2 and the appended block is nonempty and shorter than the current log, the old
tree is exactly the left child of the new root: `treeBal (xs ++ ys)` is the node
of `treeBal xs` and `treeBal ys`. -/
theorem treeBal_append_of_pow2_left (xs ys : List leaf)
    (hk : ∃ k, 1 ≤ k ∧ xs.length = 2 ^ k)
    (hys : 0 < ys.length) (hsmall : ys.length < xs.length) :
    treeBal (xs ++ ys) = .node (treeBal xs) (treeBal ys) := by
  obtain ⟨k, hk1, hk⟩ := hk
  have hn2 : 2 ≤ (xs ++ ys).length := by
    have h2k : 2 ≤ 2 ^ k := two_le_pow_two hk1
    have hxs : 2 ≤ xs.length := by rw [hk]; exact h2k
    have hys0 : 0 ≤ ys.length := Nat.zero_le _
    have htotal : (xs ++ ys).length = xs.length + ys.length := List.length_append
    omega
  have hsplit : balSplit (xs ++ ys).length = xs.length := by
    rw [balSplit, hk]
    congr 1
    show ((xs ++ ys).length - 1).log2 = k
    have htotal : (xs ++ ys).length = 2 ^ k + ys.length := by
      rw [List.length_append, hk]
    have hpow : 2 ^ (k + 1) = 2 ^ k + 2 ^ k := by
      rw [Nat.pow_succ, Nat.mul_comm, Nat.two_mul]
    have hlow : 2 ^ k ≤ (xs ++ ys).length - 1 := by
      rw [htotal]
      omega
    have hhigh : (xs ++ ys).length - 1 < 2 ^ (k + 1) := by
      rw [htotal, hpow]
      omega
    have hle : k ≤ ((xs ++ ys).length - 1).log2 := le_log2_of_pow_le hlow
    have hlt : ((xs ++ ys).length - 1).log2 < k + 1 :=
      log2_lt_of_lt_pow _ _ (by omega) hhigh
    exact Nat.le_antisymm (by omega) hle
  rw [treeBal_eq (xs ++ ys) hn2, hsplit, List.take_append, List.drop_append]
  simp

/-- Single-leaf corollary of `treeBal_append_of_pow2_left`: appending one block to
a power-of-two log keeps the old tree as the left child. -/
theorem treeBal_append_single_of_pow2 (xs : List leaf) (l : leaf)
    (hk : ∃ k, 1 ≤ k ∧ xs.length = 2 ^ k) :
    treeBal (xs ++ [l]) = .node (treeBal xs) (treeBal [l]) := by
  obtain ⟨k, hk1, hk⟩ := hk
  have hsmall : (1 : Nat) < xs.length := by
    have h2k : 2 ≤ 2 ^ k := two_le_pow_two hk1
    omega
  exact treeBal_append_of_pow2_left xs [l] ⟨k, hk1, hk⟩ (by simp) hsmall

/-- **Soundness for the balanced tree.**  A path reconstructing the root of
`treeBal xs` names a leaf of that tree. -/
theorem treeBal_inclusion_sound (h : HashFn leaf Digest) (xs : List leaf) (l : leaf)
    (p : MerklePath leaf Digest) (hbottom : p.bottom = l)
    (hroot : merkleRoot h (treeBal xs) = reconstruct h p) :
    l ∈ MerkleTree.leaves (treeBal xs) :=
  merkle_inclusion_sound h (treeBal xs) l p hbottom hroot

/-- **Soundness for the balanced tree, log form.**  The named leaf is in the log. -/
theorem treeBal_inclusion_sound_log (h : HashFn leaf Digest) (xs : List leaf) (l : leaf)
    (p : MerklePath leaf Digest) (hbottom : p.bottom = l)
    (hroot : merkleRoot h (treeBal xs) = reconstruct h p) :
    l ∈ xs := by
  have hmem := treeBal_inclusion_sound h xs l p hbottom hroot
  rwa [treeBal_leaves] at hmem

/-- **Negative control (non-member).**  A leaf that is not in the log cannot
verify against the root of the balanced tree built from that log. -/
theorem treeBal_nonmember_rejected (h : HashFn leaf Digest) (xs : List leaf) (l : leaf)
    (p : MerklePath leaf Digest) (hbottom : p.bottom = l)
    (hnot : l ∉ xs) :
    merkleRoot h (treeBal xs) ≠ reconstruct h p := by
  intro heq
  exact hnot (treeBal_inclusion_sound_log h xs l p hbottom heq)

/-- **Negative control (tampered leaf).**  Changing the bottom leaf changes the
reconstructed root, so a proof over a different leaf is rejected. -/
theorem treeBal_tampered_leaf_rejected (h : HashFn leaf Digest) {l l' : leaf}
    (hne : l ≠ l') :
    reconstruct h (MerklePath.done l) ≠ reconstruct h (MerklePath.done l') :=
  merkle_tampered_leaf_rejected h hne

/-- **Negative control (tampered sibling).**  Replacing a sibling digest with a
different one changes the reconstructed root, so a tampered proof is rejected. -/
theorem treeBal_tampered_sibling_rejected (h : HashFn leaf Digest) {dir : Dir} {sib sib' : Digest}
    {rest : MerklePath leaf Digest} (hsib : sib ≠ sib') :
    reconstruct h (MerklePath.up dir sib rest) ≠
      reconstruct h (MerklePath.up dir sib' rest) :=
  merkle_tampered_sibling_rejected h hsib

end Anchor