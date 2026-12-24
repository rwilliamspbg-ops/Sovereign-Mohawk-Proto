# Anchor Merkle — Balanced O(log n) Construction: Design and Feasibility Note

Status: Phase 0 design gate completed and implementation proved (Wave 1 brief 1a,
  leaf sub-agent). Module: `proofs/LeanFormalization/Anchor/MerkleBalanced.lean`
  (new, namespace `Anchor`), wired into `LeanFormalization.lean` by one import so
  `lake build` type-checks it. Base: `f7c00cdf5`. No existing theorem/definition
  is modified; `Primitives.lean` is not edited.

## 1. Balanced construction (precise)

For a log `xs : List leaf`, define the split point

```
balSplit n := 2 ^ (n - 1).log2        -- largest power of two strictly below n (n ≥ 2)
```

and the tree recursively:

```
treeBal []        = .empty
treeBal [l]       = .leaf l
treeBal xs        = .node (treeBal (xs.take (balSplit xs.length)))
                         (treeBal (xs.drop (balSplit xs.length)))     if 2 ≤ xs.length
```

So `treeBal xs` is the Merkle tree whose leaves, left to right, are exactly `xs`,
split at the largest power of two strictly below the length (the RFC 6962-style
"largest power of two" split, with the strict inequality so that a power-of-two
length splits evenly). The root is `merkleRoot h (treeBal xs)` with the abstract
`HashFn` from `Primitives`.

Balance facts (proved):
* `balSplit_lt : 2 ≤ n → balSplit n < n` and `balSplit_pos : 0 < balSplit n`;
* `sub_balSplit_lt_two_pow_log2 : 2 ≤ n → n - balSplit n < 2 ^ n.log2`, i.e. the
  right child's length has strictly smaller binary logarithm (the slack used for
  the `+1` in the depth recurrence);
* `balSplit_pow_two : 1 ≤ k → balSplit (2 ^ k) = 2 ^ (k - 1)`, so a
  power-of-two length splits evenly into two halves.
(The explanatory "sizes within a factor of 2" phrasing is not a separate theorem;
the two formally used facts are the strict-inequality and the
strictly-smaller-logarithm ones above.)
* Depth: `merkleDepth (treeBal xs) ≤ xs.length.log2 + 2`, and for a power-of-two
  length `2^k`, `merkleDepth (treeBal xs) ≤ k + 1` (the tree is perfect at those
  sizes). Both are kernel-checked; the general bound is proved by strong induction
  on the length, using the power-of-two lemma for the left child and the `< n/2`
  slack of the right child for the `+1` accumulation.

Concrete path-length bound: for any path `p` with `pathIn h (treeBal xs) l p`,
`pathLen p ≤ merkleDepth (treeBal xs) ≤ xs.length.log2 + 2`, where `pathLen`
counts the leaf as one node plus one per `up` step. (The depth lemma's `+2` is the
proved constant; a sharper `+1` for non-powers of two is not claimed.)

## 2. "Prefix-stable" — operational definitions

Three distinct notions are in play; they must not be conflated.

1. **Strong prefix-stability (the row-56 notion).** For every append,
   `treeBal (xs ++ ys)` has the old tree as a subterm: `treeBal xs` occurs as a
   node of `treeBal (xs ++ ys)` (equivalently, the old root is the root of some
   subtree of the new tree, and for one new leaf the old root is the left child).
2. **Weak prefix-stability (root derivability).** The old root is computable from
   the new root together with sibling digests. This is not a stability property in
   the useful sense: for the skewed construction it holds by construction
   (`rootExtendList`), and for a balanced tree the old root is generally *not*
   recoverable from the new root alone (hashing is one-way).
3. **Boundary append-stability (what is actually proved).** If `xs.length = 2^k`
   with `k ≥ 1`, `0 < ys.length`, and `ys.length < xs.length`, then
   `treeBal (xs ++ ys) = .node (treeBal xs) (treeBal ys)`: the old tree is exactly
   the left child of the new root. This is the row-56 property, restricted to
   power-of-two log lengths.

## 3. Feasibility verdict

**Strong prefix-stability is not achievable for a balanced, length-dependent tree.**
Proof argument: let `n = xs.length` not be a power of two, so `2^k < n < 2^(k+1)`
with `2^k = balSplit n < n`. Append one leaf, giving `n+1 ≤ 2^(k+1)`. The new
split is `balSplit (n+1) = 2^k` (still the largest power of two below `n+1`, and
`2^k < n`). The new root's children cover `[0, 2^k)` and `[2^k, n+1)`, neither of
which is `[0, n)`; hence the old root, which covers all `n` leaves, is not a node
of the new tree. The same obstruction appears at `n = 2^k - 1 → 2^k`, where the
new tree is perfect and splits at `2^(k-1) ≠ n`. Therefore strong
prefix-stability for *every* append holds only when the old length is a power of
two (and the appended block is shorter than it). This is a mathematical argument
recorded here; it is not formalized as a negative Lean theorem (doing so would
require a "is a node of" predicate and a quantifier over all subtrees).

Consequence: the balanced construction **trades full append-stability for
O(log n) paths**. The existing skewed `Merkle.lean` construction is prefix-stable
for every append but has O(n) paths. The two properties are not simultaneously
attainable by a length-dependent balanced split, so the matrix must not claim both
for one construction. The honest deliverable is:

* balanced O(log n) depth/path bound (proved);
* inclusion soundness and the three negative controls for the balanced tree
  (proved, by instantiating the generic tree-parametric results of `Merkle.lean`);
* boundary append-stability at power-of-two lengths (proved).

**Not achieved / residuals:** (a) strong prefix-stability for non-power-of-two
lengths (argued above, not formalized); (b) completeness — existence and
indexation of a length-bounded inclusion proof for every log position is not
formalized (only "any valid path is short" and "no non-member verifies"); (c) any
Go/runtime or concrete-hash correspondence; (d) no new axioms, no `sorry`,
no `native_decide`.

## 4. Proof plan (Lean)

* `balSplit` arithmetic: `2^(n-1).log2 ≤ n-1`, positivity, strict inequality;
  `(2^k - 1).log2 = k - 1` for `k ≥ 1`; hence `balSplit (2^k) = 2^(k-1)`.
* `treeBal` with `termination_by xs.length`; unfolding lemma for length ≥ 2.
* `treeBal_leaves : MerkleTree.leaves (treeBal xs) = xs` (strong induction on
  length; `List.take_append_drop`).
* `merkleDepth`; `treeBal_depth_pow2`; `treeBal_depth` (`≤ log2 n + 2`).
* `pathLen`; `pathLen_le_depth` (proved with the `pathIn.rec` recursor and an
  explicit motive, since plain `induction hp` does not feed the property as the
  recursive hypothesis); `treeBal_pathLen_bound`
  (`pathLen p ≤ xs.length.log2 + 2` under `pathIn`).
* `treeBal_append_of_pow2_left` (power-of-two prefix ⇒ old tree is the left child).
* Negative controls: new wrappers around the generic
  `merkle_inclusion_sound`, `merkle_nonmember_rejected`,
  `merkle_tampered_leaf_rejected`, `merkle_tampered_sibling_rejected`
  (all tree-parametric in `Merkle.lean`), instantiated at `treeBal xs`, plus
  `treeBal_leaves` to connect tree membership to log membership.

No new axioms; `#print axioms` expected to show only `propext`,
`Classical.choice`, `Quot.sound`.

## 5. Delivered results and verification

Proved in `MerkleBalanced.lean` (all new; no edits to `Merkle.lean`,
`RandomSelection.lean`, `ShardQuorum.lean`, or `Primitives.lean`):

* Arithmetic: `balSplit_pos`, `balSplit_lt`, `balSplit_pow_two`,
  `self_le_pow_log2`, `log2_le`, `le_log2_of_pow_le`, `two_pow_sub_one_le`,
  `log2_two_pow_sub_one`, `sub_balSplit_lt_two_pow_log2`.
* Construction: `treeBal` (well-founded, `termination_by xs.length`),
  `treeBal_eq` (unfolding for length ≥ 2), `treeBal_leaves`
  (`(treeBal xs).leaves = xs`).
* Depth: `treeBal_depth_pow2` (`≤ k+1` at length `2^k`),
  `treeBal_depth_aux`/`treeBal_depth` (`≤ xs.length.log2 + 2`).
* Paths: `pathLen`, `pathLen_le_depth` (via `pathIn.rec`),
  `treeBal_pathLen_bound` (`pathLen p ≤ xs.length.log2 + 2` under `pathIn`).
* Boundary append-stability: `treeBal_append_of_pow2_left`
  (`treeBal (xs ++ ys) = node (treeBal xs) (treeBal ys)` when
  `xs.length = 2^k`, `k ≥ 1`, `0 < ys.length < xs.length`) and its
  single-leaf corollary `treeBal_append_single_of_pow2`.
* Soundness: `treeBal_inclusion_sound`, `treeBal_inclusion_sound_log`
  (`l ∈ xs`), via the generic `merkle_inclusion_sound` plus `treeBal_leaves`.
* Negative controls: `treeBal_nonmember_rejected` (non-member),
  `treeBal_tampered_leaf_rejected`, `treeBal_tampered_sibling_rejected`
  (generic hash-injectivity controls, instantiated at the balanced tree).

Verification: `cd proofs && lake build` succeeds (8441 jobs) with the new module
imported in `LeanFormalization.lean`. `#print axioms` on all 33 top-level
declarations shows only `propext`, `Classical.choice`, `Quot.sound` (some
declarations are axiom-free). The new file contains no `sorry`, `admit`,
`axiom`, `constant`, or `unsafe` (the word appears only in the module docstring's
statement that none are used). No `native_decide`, no concrete hash, no Go/runtime
model.

**Proposed matrix row (draft, row id placeholder 60; append, do not renumber):**

> | 60 | Anchor Merkle — balanced O(log n) construction | `LeanFormalization/Anchor/MerkleBalanced.lean` (new) | `fully_formalized` | Proved: `merkleDepth (treeBal xs) ≤ xs.length.log2 + 2`; `pathLen p ≤ xs.length.log2 + 2` for any `pathIn h (treeBal xs) l p`; inclusion soundness `treeBal_inclusion_sound_log`; boundary append-stability `treeBal_append_of_pow2_left` at power-of-two lengths; negative controls (non-member, tampered leaf/sibling). Residuals: strong prefix-stability for non-power-of-two lengths and general (arbitrary-append) stability are NOT achieved (argued in §3, not formalized); completeness/existence of a length-bounded proof for every position is not formalized; no Go/runtime or concrete-hash correspondence. The skewed `Merkle.lean` construction retains full append-stability with O(n) paths. |

The row is scoped to the balanced construction's proved properties; it must not be
read as claiming full append-stability or completeness. If the parent prefers a
single anchor row, this text can replace the open balanced-construction clause in
row 56 rather than adding a row.