import LeanFormalization.Anchor.Primitives

/-!
# Anchor Merkle primitives and the Path 1 soundness / monotonicity results

All theorems live in `Anchor` and are proved from the abstract `HashFn` interface
in `LeanFormalization.Anchor.Primitives`.  Every theorem below is kernel-checked:
no placeholders, no axioms, no constants, no low-level escape hatches, and no `native_decide`
are used, and `#print axioms` shows only `propext`, `Classical.choice`, and
`Quot.sound`.

Construction notes
------------------
`treeOf` builds the log's Merkle tree by seeding the accumulator with the first
leaf and attaching every later leaf as a right child (`treeGo`).  This is the
append-stable construction: appending a block `extra` extends the root by `extra`
in order, so the previous root remains derivable as a subpath of the new root
(see `anchor_monotonicity`).  The price is that inclusion paths are O(n) rather
than O(log n); a balanced construction with log-depth paths is explicitly left
open in the traceability matrix (row 56).

Soundness is proved for the abstract hash interface: a path that reconstructs the
root of a tree forces the leaf at the bottom of that path to be a leaf of the
tree, and a leaf that is not in the tree cannot verify under any path
(`merkle_inclusion_sound`, `merkle_nonmember_rejected`).
-/

namespace Anchor

variable {leaf : Type} {Digest : Type}
/-- Serialized input for the empty subtree. -/
def inputEmpty : DigestInput Digest := @DigestInput.empty Digest

/-- Serialized input for a single leaf digest. -/
def inputLeaf (d : Digest) : DigestInput Digest := @DigestInput.leaf Digest d

/-- Serialized input for an internal node over two child digests. -/
def inputNode (d₁ d₂ : Digest) : DigestInput Digest := @DigestInput.node Digest d₁ d₂


/-- A binary Merkle tree whose leaves, in left-to-right order, are the log
entries. -/
inductive MerkleTree (leaf : Type) where
  | empty : MerkleTree leaf
  | leaf : leaf → MerkleTree leaf
  | node : MerkleTree leaf → MerkleTree leaf → MerkleTree leaf

namespace MerkleTree

/-- The leaves of a tree, in left-to-right order. -/
def leaves : MerkleTree leaf → List leaf
  | .empty => []
  | .leaf l => [l]
  | .node a b => leaves a ++ leaves b

/-- Membership in a node is membership in one of its children. -/
theorem mem_leaves {a b : MerkleTree leaf} {l : leaf} :
    l ∈ leaves (node a b) ↔ l ∈ leaves a ∨ l ∈ leaves b := by
  simp [leaves]

end MerkleTree

/-- Smart node constructor that drops an empty child.  This makes the
append-stable construction total at the empty list. -/
def mkNode (a b : MerkleTree leaf) : MerkleTree leaf :=
  match a, b with
  | .empty, b => b
  | a, .empty => a
  | a, b => .node a b

/-- Accumulate a list of leaves onto an existing tree, attaching each new leaf as
a right child. -/
def treeGo (acc : MerkleTree leaf) : List leaf → MerkleTree leaf
  | [] => acc
  | l :: rest => treeGo (mkNode acc (MerkleTree.leaf l)) rest

/-- The tree of a log: the first leaf seeds the accumulator and every later leaf
is appended to its right.  Consequently appending a block `ys` extends the root
by `ys` in order, so the previous root stays a subpath of the new root. -/
def treeOf : List leaf → MerkleTree leaf
  | [] => .empty
  | l :: rest => treeGo (MerkleTree.leaf l) rest

/-- Root hash of a tree. -/
def merkleRoot (h : HashFn leaf Digest) : MerkleTree leaf → Digest
  | .empty => h.hash inputEmpty
  | .leaf l => h.hash (inputLeaf (h.leafHash l))
  | .node a b => h.hash (inputNode (merkleRoot h a) (merkleRoot h b))

/-- Direction of the path side at one level of an inclusion proof. -/
inductive Dir where
  | left
  | right

/-- An inclusion proof: the bottom entry is the leaf, and each `up` step records
the direction of the path side and the sibling digest. -/
inductive MerklePath (leaf : Type) (Digest : Type) where
  | done (l : leaf) : MerklePath leaf Digest
  | up (dir : Dir) (sibling : Digest) (rest : MerklePath leaf Digest) : MerklePath leaf Digest

namespace MerklePath

/-- The leaf at the bottom of a path. -/
def bottom : MerklePath leaf Digest → leaf
  | .done l => l
  | .up _ _ rest => bottom rest

end MerklePath

/-- Recompute the root from a leaf and its inclusion path. -/
def reconstruct (h : HashFn leaf Digest) : MerklePath leaf Digest → Digest
  | .done l => h.hash (inputLeaf (h.leafHash l))
  | .up dir sibling rest =>
      let below := reconstruct h rest
      let (d₁, d₂) : Digest × Digest := match dir with
        | .left => (below, sibling)
        | .right => (sibling, below)
      h.hash (inputNode d₁ d₂)

/-- Extend a root by one leaf: the new leaf's root becomes the right child. -/
def rootExtend (h : HashFn leaf Digest) (r : Digest) (l : leaf) : Digest :=
  h.hash (inputNode r (merkleRoot h (MerkleTree.leaf l)))

/-- Extend a root by a list of leaves, in order. -/
def rootExtendList (h : HashFn leaf Digest) (r : Digest) : List leaf → Digest
  | [] => r
  | l :: rest => rootExtendList h (rootExtend h r l) rest

/-- `treeGo` is a fold: folding `xs` and then `ys` equals folding `xs ++ ys`. -/
theorem treeGo_append (acc : MerkleTree leaf) (xs ys : List leaf) :
    treeGo acc (xs ++ ys) = treeGo (treeGo acc xs) ys := by
  induction xs generalizing acc with
  | nil => simp [treeGo]
  | cons l rest ih =>
      simp only [List.cons_append, treeGo]
      rw [ih (acc := mkNode acc (MerkleTree.leaf l))]

/-- A smart node with a nonempty second child is never empty. -/
theorem mkNode_ne_empty (a b : MerkleTree leaf) (hb : b ≠ .empty) : mkNode a b ≠ .empty := by
  intro h
  cases a with
  | empty => simpa [mkNode] using hb h
  | leaf l => simp [mkNode] at h
  | node a₁ a₂ => simp [mkNode] at h

/-- Folding a nonempty accumulator never yields the empty tree. -/
theorem treeGo_ne_empty (acc : MerkleTree leaf) (h : acc ≠ .empty) (xs : List leaf) :
    treeGo acc xs ≠ .empty := by
  induction xs generalizing acc with
  | nil => exact h
  | cons l rest ih =>
      intro he
      exact (ih (mkNode acc (MerkleTree.leaf l)) (mkNode_ne_empty acc (MerkleTree.leaf l) (by simp))) he

/-- `merkleRoot` of a smart node whose left child is empty. -/
theorem merkleRoot_mkNode_empty_left (h : HashFn leaf Digest) (b : MerkleTree leaf) :
    merkleRoot h (mkNode .empty b) = merkleRoot h b := by
  simp [mkNode]

/-- `merkleRoot` of a smart node whose right child is empty. -/
theorem merkleRoot_mkNode_empty_right (h : HashFn leaf Digest) (a : MerkleTree leaf) :
    merkleRoot h (mkNode a .empty) = merkleRoot h a := by
  cases a <;> simp [mkNode]

/-- `merkleRoot` of a smart node with two nonempty children: the hash of their
ordered digests. -/
theorem merkleRoot_mkNode_both (h : HashFn leaf Digest) (a b : MerkleTree leaf) (ha : a ≠ .empty) (hb : b ≠ .empty) :
    merkleRoot h (mkNode a b) = h.hash (inputNode (merkleRoot h a) (merkleRoot h b)) := by
  cases a with
  | empty => exact False.elim (ha rfl)
  | leaf l =>
      cases b with
      | empty => exact False.elim (hb rfl)
      | leaf l' => rfl
      | node a₁ a₂ => rfl
  | node a₁ a₂ =>
      cases b with
      | empty => exact False.elim (hb rfl)
      | leaf l' => rfl
      | node b₁ b₂ => rfl

/-- Root of `mkNode acc (leaf l)` for a nonempty accumulator: the old root as the
left child and the new leaf's root as the right child. -/
theorem merkleRoot_mkNode_succ (h : HashFn leaf Digest) (a : MerkleTree leaf) (ha : a ≠ .empty) (l : leaf) :
    merkleRoot h (mkNode a (MerkleTree.leaf l)) = rootExtend h (merkleRoot h a) l := by
  rw [merkleRoot_mkNode_both h a (MerkleTree.leaf l) ha (by simp)]
  rfl

/-- Folding a list of leaves onto a nonempty accumulator: the root of the extended
tree is the old root extended by the new leaves in order. -/
theorem merkleRoot_treeGo (h : HashFn leaf Digest) (acc : MerkleTree leaf) (hacc : acc ≠ .empty) (xs : List leaf) :
    merkleRoot h (treeGo acc xs) = rootExtendList h (merkleRoot h acc) xs := by
  induction xs generalizing acc with
  | nil => simp [treeGo, rootExtendList]
  | cons l rest ih =>
      simp only [treeGo]
      rw [ih (mkNode acc (MerkleTree.leaf l)) (mkNode_ne_empty acc (MerkleTree.leaf l) (by simp))]
      rw [merkleRoot_mkNode_succ h acc hacc l]
      rfl

/-- Appending a block to a nonempty log extends the root by that block in order:
the previous root is the base of the new root's derivation and remains derivable
as a subpath of the new root. -/
theorem merkleRoot_append (h : HashFn leaf Digest) (xs ys : List leaf) (hxs : xs ≠ []) :
    merkleRoot h (treeOf (xs ++ ys)) = rootExtendList h (merkleRoot h (treeOf xs)) ys := by
  have htree : treeOf (xs ++ ys) = treeGo (treeOf xs) ys := by
    cases xs with
    | nil => exact False.elim (hxs rfl)
    | cons l rest =>
        simp only [List.cons_append, treeOf]
        rw [treeGo_append]
  rw [htree]
  exact merkleRoot_treeGo h (treeOf xs) (by
    intro h
    cases xs with
    | nil => exact hxs rfl
    | cons l rest =>
        have h' : treeGo (MerkleTree.leaf l) rest = .empty := by simpa [treeOf] using h
        exact treeGo_ne_empty (MerkleTree.leaf l) (by simp) rest h') ys

/-- Single-leaf corollary of `merkleRoot_append`: the previous root is the left
child of the new root, i.e. it is still derivable as a subpath of the new root. -/
theorem merkleRoot_append_single (h : HashFn leaf Digest) (xs : List leaf) (l : leaf) (hxs : xs ≠ []) :
    merkleRoot h (treeOf (xs ++ [l])) = rootExtend h (merkleRoot h (treeOf xs)) l := by
  rw [merkleRoot_append h xs [l] hxs]
  rfl

namespace ShardLog

/-- The root committed by a log at a given height: the Merkle root of the first
`height` leaves. -/
def anchorAt (h : HashFn leaf Digest) (log : ShardLog leaf Digest) (height : Nat) : Digest :=
  merkleRoot h (treeOf (log.leaves.take height))

end ShardLog

/-- **Anchor monotonicity (append).**  Extending a shard log by a block `extra`
of new leaves preserves the previous anchor in the strong sense that the previous
root remains derivable as a subpath of the new root: the new root is the old root
extended by the new leaves in order.  For a single new leaf the old root is the
left child of the new root (`anchor_monotonicity_single`). -/
theorem anchor_monotonicity (h : HashFn leaf Digest) (log : ShardLog leaf Digest) (extra : List leaf)
    (hnonempty : log.leaves ≠ []) :
    merkleRoot h (treeOf (log.leaves ++ extra)) =
      rootExtendList h (merkleRoot h (treeOf log.leaves)) extra :=
  merkleRoot_append h log.leaves extra hnonempty

/-- Single-leaf form of `anchor_monotonicity`: the old root is the left child of
the new root. -/
theorem anchor_monotonicity_single (h : HashFn leaf Digest) (log : ShardLog leaf Digest) (l : leaf)
    (hnonempty : log.leaves ≠ []) :
    merkleRoot h (treeOf (log.leaves ++ [l])) =
      rootExtend h (merkleRoot h (treeOf log.leaves)) l :=
  merkleRoot_append_single h log.leaves l hnonempty

/-- A path from a leaf up to the root: `p` is the inclusion path of `l` in the
tree `t`, with sibling digests taken from `h`. -/
inductive pathIn (h : HashFn leaf Digest) : MerkleTree leaf → leaf → MerklePath leaf Digest → Prop where
  | done (l : leaf) : pathIn h (MerkleTree.leaf l) l (MerklePath.done l)
  | left {l : leaf} {p : MerklePath leaf Digest} {t r : MerkleTree leaf} :
      pathIn h t l p → pathIn h (MerkleTree.node t r) l (MerklePath.up .left (merkleRoot h r) p)
  | right {l : leaf} {p : MerklePath leaf Digest} {t r : MerkleTree leaf} :
      pathIn h r l p → pathIn h (MerkleTree.node t r) l (MerklePath.up .right (merkleRoot h t) p)

/-- **Completeness.**  If `p` is the inclusion path of `l` in `t`, then `p`
reconstructs `t`'s root. -/
theorem merkleRoot_pathIn (h) {t : MerkleTree leaf} {l : leaf} {p : MerklePath leaf Digest}
    (hp : pathIn h t l p) : merkleRoot h t = reconstruct h p := by
  induction hp with
  | done l => rfl
  | left hp_ih hp_eq => simp only [merkleRoot, reconstruct, hp_eq]
  | right hp_ih hp_eq => simp only [merkleRoot, reconstruct, hp_eq]

/-- **Soundness.**  If a path reconstructs the root of a tree and the bottom of
that path is `l`, then `l` is a leaf of the tree.  This is inclusion soundness:
a verified proof cannot name a leaf that is not in the log. -/
theorem merkle_inclusion_sound (h : HashFn leaf Digest) (t : MerkleTree leaf) (l : leaf) (p : MerklePath leaf Digest)
    (hbottom : p.bottom = l) (hroot : merkleRoot h t = reconstruct h p) :
    l ∈ MerkleTree.leaves t := by
  induction t generalizing l p with
  | empty =>
      cases p with
      | done l' =>
          exfalso
          have h₁ : inputEmpty = inputLeaf (h.leafHash l') := h.hashInjective hroot
          cases h₁
      | up dir sib rest =>
          exfalso
          cases dir
          · have h₁ : inputEmpty = inputNode (reconstruct h rest) sib := by
              simpa [reconstruct] using h.hashInjective hroot
            cases h₁
          · have h₁ : inputEmpty = inputNode sib (reconstruct h rest) := by
              simpa [reconstruct] using h.hashInjective hroot
            cases h₁
  | leaf l' =>
      cases p with
      | done l'' =>
          have h₁ : inputLeaf (h.leafHash l') = inputLeaf (h.leafHash l'') := h.hashInjective hroot
          have h₂ : h.leafHash l' = h.leafHash l'' := by
            injection h₁ with hEq
          have h₃ : l' = l'' := h.leafHashInjective h₂
          have hl : l = l' := by
            change l'' = l at hbottom
            rw [← hbottom]
            exact h₃.symm
          simpa [MerkleTree.leaves, hl]
      | up dir sib rest =>
          exfalso
          cases dir
          · have h₁ : inputLeaf (h.leafHash l') = inputNode (reconstruct h rest) sib := by
              simpa [reconstruct] using h.hashInjective hroot
            cases h₁
          · have h₁ : inputLeaf (h.leafHash l') = inputNode sib (reconstruct h rest) := by
              simpa [reconstruct] using h.hashInjective hroot
            cases h₁
  | node a b ih_a ih_b =>
      cases p with
      | done l' =>
          exfalso
          have h₁ : inputNode (merkleRoot h a) (merkleRoot h b) = inputLeaf (h.leafHash l') :=
            h.hashInjective hroot
          cases h₁
      | up dir sib rest =>
          cases dir
          · have hbottom' : rest.bottom = l := by
              simpa [MerklePath.bottom] using hbottom
            have hinj := h.hashInjective hroot
            injection hinj with hA hB
            have hm := ih_a rest.bottom rest rfl hA
            simp only [MerkleTree.leaves, hbottom'.symm, List.mem_append]
            exact Or.inl hm
          · have hbottom' : rest.bottom = l := by
              simpa [MerklePath.bottom] using hbottom
            have hinj := h.hashInjective hroot
            injection hinj with hA hB
            have hm := ih_b rest.bottom rest rfl hB
            simp only [MerkleTree.leaves, hbottom'.symm, List.mem_append]
            exact Or.inr hm

/-- **Soundness (path-form).**  A verified proof for the root of a tree implies
that the leaf named at the bottom of the proof is in the tree. -/
theorem merkle_inclusion_sound_path (h : HashFn leaf Digest) (t : MerkleTree leaf) (p : MerklePath leaf Digest)
    (hroot : reconstruct h p = merkleRoot h t) :
    p.bottom ∈ MerkleTree.leaves t :=
  merkle_inclusion_sound h t p.bottom p rfl hroot.symm

/-- **Negative control.**  A leaf that is not in the tree cannot verify against
the tree's root under any path: the verifier rejects non-members. -/
theorem merkle_nonmember_rejected (h : HashFn leaf Digest) (t : MerkleTree leaf) (l : leaf) (p : MerklePath leaf Digest)
    (hbottom : p.bottom = l) (hnot : l ∉ MerkleTree.leaves t) :
    merkleRoot h t ≠ reconstruct h p := by
  intro heq
  exact hnot (merkle_inclusion_sound h t l p hbottom heq)

/-- **Negative control (tampered leaf).**  Changing the bottom leaf changes the
reconstructed root, so a proof over a different leaf is rejected under the
injectivity hypothesis. -/
theorem merkle_tampered_leaf_rejected (h : HashFn leaf Digest) {l l' : leaf} (hne : l ≠ l') :
    reconstruct h (MerklePath.done l) ≠ reconstruct h (MerklePath.done l') := by
  intro heq
  apply hne
  have h₁ := h.hashInjective heq
  injection h₁ with hEq
  exact h.leafHashInjective hEq

/-- The sibling digest of a path step is determined by the reconstructed root: a
tampered sibling changes the root. -/
theorem reconstruct_up_injective (h : HashFn leaf Digest) {dir : Dir} {sib sib' : Digest} {rest : MerklePath leaf Digest}
    (heq : reconstruct h (MerklePath.up dir sib rest) =
      reconstruct h (MerklePath.up dir sib' rest)) :
    sib = sib' := by
  have h₁ := h.hashInjective heq
  injection h₁ with hA hB
  cases dir
  · exact hB
  · exact hA

/-- **Negative control (tampered sibling).**  Replacing a sibling digest with a
different one changes the reconstructed root, so a tampered proof is rejected. -/
theorem merkle_tampered_sibling_rejected (h : HashFn leaf Digest) {dir : Dir} {sib sib' : Digest}
    {rest : MerklePath leaf Digest} (hsib : sib ≠ sib') :
    reconstruct h (MerklePath.up dir sib rest) ≠
      reconstruct h (MerklePath.up dir sib' rest) :=
  fun heq => hsib (reconstruct_up_injective h heq)

/-- An anchor set: `(height, root)` checkpoints. -/
abbrev AnchorSet (Digest : Type) := List (Nat × Digest)

/-- A log is consistent with an anchor set when every recorded anchor equals the
Merkle root of the first `height` leaves. -/
def ConsistentAnchors (h : HashFn leaf Digest) (leaves : List leaf)
    (anchors : AnchorSet Digest) : Prop :=
  ∀ height root, (height, root) ∈ anchors → root = merkleRoot h (treeOf (leaves.take height))

/-- The anchors derived from a log and a list of heights. -/
def derivedAnchors (h : HashFn leaf Digest) (leaves : List leaf)
    (heights : List Nat) : AnchorSet Digest :=
  heights.map (fun height => (height, merkleRoot h (treeOf (leaves.take height))))

/-- The anchors derived from a log are consistent with it. -/
theorem derivedAnchors_consistent (h : HashFn leaf Digest) (leaves : List leaf) (heights : List Nat) :
    ConsistentAnchors h leaves (derivedAnchors h leaves heights) := by
  intro height root hmem
  simp only [derivedAnchors, ConsistentAnchors, List.mem_map] at hmem
  obtain ⟨height', -, heq⟩ := hmem
  injection heq with hheight hroot_eq
  rw [← hheight]
  exact hroot_eq.symm

/-- **Split-view detection.**  A log that records two different roots for the same
height cannot be the anchor set of any single leaf list: `merkleRoot` is a
function of the leaf list, so two distinct roots at one height are
non-equivocation-detectable. -/
theorem split_view_detection (h : HashFn leaf Digest) (leaves : List leaf) (anchors : AnchorSet Digest)
    (height : Nat) (r₁ r₂ : Digest) (h₁ : (height, r₁) ∈ anchors) (h₂ : (height, r₂) ∈ anchors)
    (hr : r₁ ≠ r₂) :
    ¬ ConsistentAnchors h leaves anchors := by
  intro hcons
  have e₁ := hcons height r₁ h₁
  have e₂ := hcons height r₂ h₂
  exact hr (e₁.trans e₂.symm)

/-- **Negative control (no false positive).**  Two equal roots at the same height
are consistent: duplicate equal anchors do not trigger the detector. -/
theorem split_view_equal_roots_consistent (h : HashFn leaf Digest) (leaves : List leaf) (heights : List Nat)
    (height : Nat) :
    ConsistentAnchors h leaves (derivedAnchors h leaves (height :: height :: heights)) := by
  simpa using derivedAnchors_consistent h leaves (height :: height :: heights)

end Anchor
