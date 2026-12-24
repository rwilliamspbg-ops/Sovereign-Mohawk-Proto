/-!
# Anchor Primitives — abstract interface (Path 1: structural integrity)

This module defines the abstract interface shared by the Merkle and shard-log
formalization for Path 1 (structural integrity & non-equivocation).

It deliberately contains

* **no concrete hash implementation** — there is no hash function anywhere in
  this file, only a serialized-input type and a structure carrying the function
  together with its injectivity hypotheses;
* **no network, socket, or VRF models** — those are recorded as residuals in the
  traceability matrix, not formalized here;
* **no global axiom, constant, or low-level escape hatch** — collision resistance
  and leaf binding are explicit hypotheses carried by `HashFn`, so every theorem
  that uses them can be audited with `#print axioms` and shows only `propext`,
  `Classical.choice`, and `Quot.sound`.

`leaf` and `Digest` are abstract parameters; a caller instantiates them with its
own representations. -/

namespace Anchor

/-- Serialized form of a Merkle subtree: an empty marker, a single leaf digest,
or an internal node over two child digests.

The three constructors are distinct by construction, which is what lets the
injectivity hypothesis be turned into structural case analysis: an `empty` input,
a leaf input, and a two-digest internal node cannot collide. -/
inductive DigestInput (Digest : Type) where
  | empty : DigestInput Digest
  | leaf : Digest → DigestInput Digest
  | node : Digest → Digest → DigestInput Digest

/-- A hash function with explicit collision-resistance and leaf-binding
hypotheses.

`hashInjective` is the collision-resistance assumption: distinct serialized
subtree inputs produce distinct digests.  `leafHashInjective` is the separate
requirement that distinct log leaves bind to distinct leaf digests (otherwise a
leaf could be substituted without changing the root).  Both are fields of this
structure, not global axioms, so they are discharged by the caller and never
appear in the `#print axioms` output beyond the standard foundation trio. -/
structure HashFn (leaf : Type) (Digest : Type) where
  /-- Bind a log leaf to the digest used as its Merkle leaf input. -/
  leafHash : leaf → Digest
  /-- Hash a serialized subtree. -/
  hash : DigestInput Digest → Digest
  /-- Collision resistance: distinct serialized inputs have distinct digests. -/
  hashInjective : Function.Injective hash
  /-- Distinct leaves bind to distinct leaf digests. -/
  leafHashInjective : Function.Injective leafHash

/-- A shard log: an ordered list of leaves together with per-height anchors.

`leaves` is the authoritative log in log order; `anchors` holds `(height, root)`
pairs, one per recorded checkpoint.  Anchors are views of the leaf list, not an
independent source of truth — the Merkle theorems in
`LeanFormalization.Anchor.Merkle` make that precise. -/
structure ShardLog (leaf : Type) (Digest : Type) where
  /-- Log entries in order. -/
  leaves : List leaf
  /-- Recorded `(height, root)` checkpoints, oldest first. -/
  anchors : List (Nat × Digest)

namespace ShardLog

/-- The number of leaves in the log (its current height). -/
def height (log : ShardLog leaf Digest) : Nat :=
  log.leaves.length

end ShardLog

/-- An epoch record: the height and the root committed at that height. -/
structure EpochRecord (Digest : Type) where
  /-- Height of the epoch. -/
  height : Nat
  /-- Root committed at that height. -/
  root : Digest

end Anchor
