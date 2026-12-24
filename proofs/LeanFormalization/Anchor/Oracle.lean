import LeanFormalization.Anchor.Merkle
import LeanFormalization.Anchor.RandomSelection
import LeanFormalization.Anchor.ShardQuorum

/-!
# Anchor executable oracles and versioned conformance vectors (Wave 1 brief 1b)

This module is the **executable-oracle** half of Wave 1 brief 1b.  It defines

1. a versioned conformance-vector schema (`VectorCase`, `ConformanceVector`,
   `schemaVersion`), and
2. pure, deterministic, seed-driven oracle functions for the pure control-flow
   of Paths 1–3, together with the concrete vector suite in
   `LeanFormalization.Anchor.Vectors`.

The oracles exercise the *control flow* that the existing Anchor models already
describe:

* **Path 1 (structural integrity, Merkle inclusion):** a verifier that accepts
  an inclusion proof iff the path reconstructs the committed root, plus
  non-member and tampered-leaf rejection.  The rejection facts are the existing
  `LeanFormalization.Anchor.Merkle.merkle_nonmember_rejected` and
  `merkle_tampered_leaf_rejected`, reused, not re-proved.
* **Path 2 (commit-before-reveal):** the existing `PartyCommitState`,
  `commitParty`, and `revealParty` from `LeanFormalization.Anchor.RandomSelection`,
  wrapped in a Boolean oracle; matching reveals are accepted, mismatched reveals
  are rejected, and the binding theorem `commit_before_reveal_binding` is the
  substantive reason the mismatch case rejects.
* **Path 3 (quorum / timeout exclusion):** the existing `ShardConfig`,
  `IsQuorum`, `Justified`, `LiveQuorum`, `remainingShards`, and `timeoutStep`
  from `LeanFormalization.Anchor.ShardQuorum`.  An under-quorum set is rejected
  even when it justifies a decision (so the quorum hypothesis is shown
  load-bearing), and a timeout exclusion is shown to preserve a live quorum
  inside the surviving shard set via `exclusion_isolates_liveness`.

## Model correspondence, not runtime

Everything here is a **model-level correspondence surface**.  The concrete
instantiations below are rendering instances, not implementations:

* `ToyDigest` is a tiny structural inductive used only to render deterministic
  concrete digest values.  It is **not** a cryptographic hash and makes no
  claim about collision resistance or security.  The abstract `HashFn`
  interface and all soundness statements quantify over an arbitrary `HashFn`;
  `toyHash` is one injective instantiation used to produce stable vector bytes.
* No Go, runtime, socket, scheduler, adversary, or cryptographic-primitive
  model is present.  There is no claim that a deployed implementation agrees
  with these vectors; such a claim would be a separate integration effort.
* The vector suite is an **oracle/table** surface: Lean computes the outcome and
  compares it with a pinned expected token.  This is a differential check between
  the Lean oracle and its pinned expectation, not a Go↔Lean differential test.

## Status surface

The rows that this module supports belong at the least-elevated existing
taxonomy id that accurately describes them: **`model_verified`** (tier 2):
"Verified against an abstract model or a simplified surrogate; the runtime
implementation is not covered."  The models are abstract (`HashFn`,
`PartyCommitState`, `ShardConfig`/`Finset`); the concrete values are a toy
rendering instance; no runtime is exercised.  No id is invented, and no status
is elevated beyond `model_verified`.

## Vector schema (version 1)

A vector is a pinned five-field record:

| field | meaning |
| --- | --- |
| `schemaVersion` | version of this vector format (currently `1`); bump on any breaking format change |
| `seed` | scenario seed; the oracle is a pure function of `(case, seed)` |
| `case` | one of the `VectorCase` constructors (stable case id via `caseId`) |
| `inputs` | canonical input encoding, `key=value` pairs joined by `,` (no spaces) |
| `expected` | pinned oracle outcome token (`accept`, `reject`, `reject:underQuorum`, or the timeout summary) |

The emitted corpus line grammar is

`V <schemaVersion> <seed> <caseId> <inputs> <expected>`

with one line per vector and a `#` comment header.  `Anchor.Vectors.renderCorpus`
renders the table; `Anchor.Vectors.main` (namespaced, deliberately not a root
`main` because `LeanFormalization.lean` already imports
`CommitteeElectionOracle`, which owns a root `main`) prints it.

Determinism: every oracle is a total pure Lean function.  The same
`(case, seed)` yields the same inputs and the same expected token on every
build; there is no randomness, time, environment, or state.

## Scope and residuals

In scope: pure control flow for Merkle inclusion/non-member/tampered leaf,
commit-before-reveal matching/mismatched reveal, quorum under-size rejection,
and timeout exclusion with survivor isolation.  Reused from the existing Anchor
modules: `HashFn`, `DigestInput`, `MerklePath`, `reconstruct`,
`merkle_nonmember_rejected`, `merkle_tampered_leaf_rejected`, `PartyCommitState`,
`revealParty`, `ShardConfig`, `IsQuorum`, `Justified`, `LiveQuorum`,
`remainingShards`, `timeoutStep`, `exclusion_isolates_liveness`.

Out of scope (recorded residuals, not claims): adaptive corruption, grinding,
beacon hardness, VRF unpredictability, network partitions, asynchronous timing,
crash recovery, Byzantine scheduling, and any runtime/Go behavior.  These are
the same residuals recorded by `RandomSelection.lean` and `ShardQuorum.lean`;
this module adds no assumption that closes them.

No `native_decide` is used.  Concrete equalities are kernel-checked with `rfl`
or `decide`; no `sorry`, `admit`, global axiom, constant, or `unsafe` appears in
this or any touched Anchor file.
-/

namespace Anchor.Oracle

open Anchor

/-- Version of the conformance-vector schema recorded here and emitted by
`Anchor.Vectors`.  Bump it only for a breaking format change. -/
def schemaVersion : Nat := 1

/-- The oracle cases covered by the vector suite.  Each case is a pure
control-flow scenario, not a security claim. -/
inductive VectorCase where
  /-- Honest Merkle inclusion: a genuine path for a log leaf accepts. -/
  | merkleHonestInclusion
  /-- Non-member: a path whose bottom is not in the log rejects. -/
  | merkleNonMemberRejected
  /-- Tampered leaf: a path over a different leaf than the committed one rejects. -/
  | merkleTamperedLeafRejected
  /-- Commit-before-reveal: the revealed value equals the commitment. -/
  | commitRevealMatchingAccepted
  /-- Commit-before-reveal: the revealed value differs from the commitment. -/
  | commitRevealMismatchedRejected
  /-- Quorum: a set of exactly half the shards is not a quorum and is rejected. -/
  | quorumUnderQuorumRejected
  /-- Quorum control: a strict majority that justifies the decision is accepted. -/
  | quorumValidAccepts
  /-- Timeout: a stalled shard is excluded and a live quorum survives. -/
  | quorumTimeoutExclusion
  deriving DecidableEq, Repr

/-- Stable, machine-oriented case id for a vector case. -/
def caseId : VectorCase → String
  | .merkleHonestInclusion => "merkle.honest_inclusion"
  | .merkleNonMemberRejected => "merkle.non_member_rejected"
  | .merkleTamperedLeafRejected => "merkle.tampered_leaf_rejected"
  | .commitRevealMatchingAccepted => "commit.reveal_matching_accepted"
  | .commitRevealMismatchedRejected => "commit.reveal_mismatched_rejected"
  | .quorumUnderQuorumRejected => "quorum.under_quorum_rejected"
  | .quorumValidAccepts => "quorum.valid_accepts"
  | .quorumTimeoutExclusion => "quorum.timeout_exclusion"

/-- All cases in suite order; the pinned table covers exactly this list. -/
def allCases : List VectorCase :=
  [ .merkleHonestInclusion
  , .merkleNonMemberRejected
  , .merkleTamperedLeafRejected
  , .commitRevealMatchingAccepted
  , .commitRevealMismatchedRejected
  , .quorumUnderQuorumRejected
  , .quorumValidAccepts
  , .quorumTimeoutExclusion ]

/-- A pinned conformance vector: schema version, scenario seed, case, canonical
inputs, and the expected oracle outcome.  The expected field is a literal, not
a computed value; `Anchor.Vectors.all_vectors_observe` checks that the oracle
reproduces it. -/
structure ConformanceVector where
  /-- Vector format version (see `schemaVersion`). -/
  schemaVersion : Nat
  /-- Reproducible scenario seed. -/
  seed : Nat
  /-- Oracle case. -/
  case : VectorCase
  /-- Canonical input encoding, `key=value` pairs joined by `,` (no spaces). -/
  inputs : String
  /-- Pinned expected outcome token. -/
  expected : String
  deriving DecidableEq, Repr

namespace Toy

/-- A tiny structural digest: an empty marker, a labelled leaf, a wrapper for a
hashed leaf input, and an internal node.  It is a rendering instance only, not
a cryptographic hash. -/
inductive Digest where
  | empty : Digest
  | leaf : Nat → Digest
  | single : Digest → Digest
  | node : Digest → Digest → Digest
  deriving DecidableEq, Repr

/-- Render a digest as a canonical ASCII string for vector inputs. -/
def str : Digest → String
  | .empty => "E"
  | .leaf n => s!"L{n}"
  | .single d => s!"S({str d})"
  | .node a b => s!"N({str a},{str b})"

/-- Leaf binding for the toy instance: a Nat leaf becomes a labelled digest. -/
def leafHash (l : Nat) : Digest := .leaf l

/-- The toy hash on a serialized subtree: it tags the three input shapes with
distinct constructors, so it is injective by construction.  This is **not** a
cryptographic hash. -/
def hashInput (input : DigestInput Digest) : Digest :=
  match input with
  | .empty => .empty
  | .leaf d => .single d
  | .node a b => .node a b

/-- `hashInput` is injective: the three input shapes map to distinct
constructors, and the node constructor is injective structurally. -/
theorem hashInput_injective : Function.Injective hashInput := by
  intro a b h
  cases a with
  | empty =>
      cases b with
      | empty => rfl
      | leaf d => simp [hashInput] at h
      | node a₁ b₁ => simp [hashInput] at h
  | leaf l =>
      cases b with
      | empty => simp [hashInput] at h
      | leaf l' =>
          simp [hashInput] at h
          simp [h]
      | node a₁ b₁ => simp [hashInput] at h
  | node a₁ b₁ =>
      cases b with
      | empty => simp [hashInput] at h
      | leaf l => simp [hashInput] at h
      | node a₂ b₂ =>
          simp [hashInput] at h
          rcases h with ⟨ha, hb⟩
          simp [ha, hb]

/-- The toy `HashFn` instance over `Nat` leaves and `Digest` digests. -/
def hashFn : HashFn Nat Digest where
  leafHash := leafHash
  hash := hashInput
  hashInjective := hashInput_injective
  leafHashInjective := by
    intro a b h
    simp [leafHash] at h
    exact h

end Toy

open Toy

/-- The concrete four-leaf log used by the Merkle vectors. -/
def log4 : List Nat := [0, 1, 2, 3]

/-- The root of `log4` under the toy hash. -/
def root4 : Toy.Digest := merkleRoot Toy.hashFn (treeOf log4)

/-- The single-leaf log used by the tampered-leaf vector. -/
def oneLog (x : Nat) : List Nat := [x]

/-- The root of the one-leaf log `[x]`. -/
def oneRoot (x : Nat) : Toy.Digest := merkleRoot Toy.hashFn (treeOf (oneLog x))

/-- Inclusion verifier: accept iff the path reconstructs the committed root.
This is the pure Path 1 control flow; the hash and leaf binding are the
abstract `HashFn` arguments. -/
def verifyInclusion (h : HashFn leaf Digest) (root : Digest) (p : MerklePath leaf Digest)
    [DecidableEq Digest] : Bool :=
  if reconstruct h p = root then true else false

/-- Replace the bottom leaf of a path with `l`, leaving the sibling structure
intact.  Used to build non-member and tampered-leaf attack paths. -/
def withBottom (l : leaf) (p : MerklePath leaf Digest) : MerklePath leaf Digest :=
  match p with
  | .done _ => .done l
  | .up dir sibling rest => .up dir sibling (withBottom l rest)

/-- `withBottom` puts `l` at the bottom of the path. -/
theorem bottom_withBottom (l : leaf) (p : MerklePath leaf Digest) :
    (withBottom l p).bottom = l := by
  induction p with
  | done l' => rfl
  | up dir sibling rest ih => simpa [withBottom, MerklePath.bottom] using ih

/-- The concrete inclusion paths for the four leaves of `log4`, in the
right-comb `treeOf` construction.  Index 0 is the leftmost leaf; index 3 the
rightmost.  Each path is definitionally the reconstruct-to-root path for its
leaf (see `proof4_reconstruct`). -/
def proof4 : Nat → MerklePath Nat Toy.Digest
  | 0 => .up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 3)))
            (.up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 2)))
              (.up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 1))) (.done 0)))
  | 1 => .up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 3)))
            (.up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 2)))
              (.up .right (Toy.hashFn.hash (inputLeaf (Toy.leafHash 0))) (.done 1)))
  | 2 => .up .left (Toy.hashFn.hash (inputLeaf (Toy.leafHash 3)))
            (.up .right (merkleRoot Toy.hashFn (treeOf [0, 1])) (.done 2))
  | 3 => .up .right (merkleRoot Toy.hashFn (treeOf [0, 1, 2])) (.done 3)
  | _ => .done 0

/-- **Honest inclusion (computational form).**  Every genuine path for a leaf
of `log4` reconstructs the committed root, so the verifier accepts. -/
theorem proof4_reconstruct (i : Fin 4) :
    reconstruct Toy.hashFn (proof4 i.val) = root4 := by
  fin_cases i <;> rfl

/-- The honest-inclusion index selected by a seed, in `0..3`. -/
def honestIndex (seed : Nat) : Fin 4 := ⟨seed % 4, Nat.mod_lt _ (by norm_num)⟩

/-- **Honest inclusion vector oracle.**  For every seed the selected leaf has a
genuine path and the verifier accepts. -/
theorem honest_inclusion_accepts (seed : Nat) :
    verifyInclusion Toy.hashFn root4 (proof4 (honestIndex seed).val) = true := by
  have h := proof4_reconstruct (honestIndex seed)
  simp [verifyInclusion, h]

/-- A non-member label: well outside the `0..3` log, so it is never a leaf of
`log4`. -/
def nonMember (seed : Nat) : Nat := 100 + seed % 7

/-- The non-member is not a leaf of `log4`. -/
theorem nonMember_not_mem_log4 (seed : Nat) : nonMember seed ∉ log4 := by
  have h : 3 < nonMember seed := by
    simp [nonMember]
    omega
  simp [log4]
  omega

/-- **Non-member vector oracle.**  Replacing the bottom of a genuine path with
a non-member and keeping the siblings yields a path that cannot reconstruct the
root; the existing `merkle_nonmember_rejected` theorem supplies the rejection,
and the verifier returns `false`. -/
theorem non_member_rejects (seed : Nat) :
    verifyInclusion Toy.hashFn root4 (withBottom (nonMember seed) (proof4 0)) = false := by
  have hleaves : MerkleTree.leaves (treeOf log4) = log4 := by
    simp [log4, treeOf, treeGo, mkNode, MerkleTree.leaves]
  have hmem : nonMember seed ∉ MerkleTree.leaves (treeOf log4) := by
    rw [hleaves]
    exact nonMember_not_mem_log4 seed
  have hne := merkle_nonmember_rejected Toy.hashFn (treeOf log4) (nonMember seed)
    (withBottom (nonMember seed) (proof4 0)) (bottom_withBottom _ _) hmem
  simp [verifyInclusion, root4, Ne.symm hne]

/-- The original leaf of the tampered-leaf vector, from the seed. -/
def tamperedX (seed : Nat) : Nat := seed % 5

/-- The tampered leaf: a different leaf, used as the bottom of a path that
claims to be the original leaf's proof. -/
def tamperedY (seed : Nat) : Nat := tamperedX seed + 10

/-- The tampered leaf differs from the original leaf. -/
theorem tampered_ne (seed : Nat) : tamperedX seed ≠ tamperedY seed := by
  simp [tamperedX, tamperedY]

/-- **Tampered-leaf vector oracle.**  A path over `tamperedY` with the original
leaf's committed root is rejected by the existing `merkle_tampered_leaf_rejected`
theorem; the verifier returns `false`.  The single-leaf log keeps the case
exactly a done-path substitution, which is the form the existing theorem
covers. -/
theorem tampered_leaf_rejects (seed : Nat) :
    verifyInclusion Toy.hashFn (oneRoot (tamperedX seed))
      (withBottom (tamperedY seed) (.done (tamperedX seed))) = false := by
  have hne := merkle_tampered_leaf_rejected Toy.hashFn (tampered_ne seed)
  have hroot : oneRoot (tamperedX seed) = reconstruct Toy.hashFn (.done (tamperedX seed)) := rfl
  simp [verifyInclusion, hroot, withBottom, Ne.symm hne]

/-- Commit-before-reveal state for a party that has committed to `c` and not yet
revealed.  This is the existing `PartyCommitState` shape, not a new model. -/
def commitState (c : Nat) : PartyCommitState := { committed := some c, revealed := none }

/-- Boolean reveal oracle: `true` iff the reveal transition is admissible. -/
def revealAccepted (p : PartyCommitState) (v : Nat) : Bool :=
  match revealParty p v with
  | some _ => true
  | none => false

/-- **Matching reveal vector oracle.**  Revealing the committed value is
admissible and records that value. -/
theorem reveal_matching_accepts (c : Nat) :
    revealAccepted (commitState c) c = true := by
  simp [revealAccepted, commitState, revealParty]

/-- The committed value is fixed: the reveal state records exactly `c`. -/
theorem reveal_matching_state (c : Nat) :
    revealParty (commitState c) c = some { committed := some c, revealed := some c } := by
  simp [commitState, revealParty]

/-- **Mismatched reveal vector oracle.**  Revealing a value different from the
commitment is rejected; the existing `commit_before_reveal_binding` and
`commit_before_reveal_rejects_mismatched_reveal` theorems supply the reason. -/
theorem reveal_mismatched_rejects (c : Nat) :
    revealAccepted (commitState c) (c + 1) = false := by
  simp [revealAccepted, commitState, revealParty]

/-- The vote assignment for the quorum vectors: shards `0,1,2` vote `true`,
shard `3` votes `false`. -/
def votesQuorum : Fin 4 → Bool
  | 0 => true
  | 1 => true
  | 2 => true
  | 3 => false
  | _ => false

/-- Under-quorum set: exactly half of the four shards.  It justifies `true`
under `votesQuorum` but is not a quorum. -/
def quorumUnder : Finset (Fin 4) := {0, 1}

/-- Valid quorum: a strict majority (`3` of `4` shards). -/
def quorumValid : Finset (Fin 4) := {0, 1, 2}

/-- A set of exactly half the shards is not a quorum.  This is the general
form of the existing `halved_quorum_not_a_quorum`; it makes the under-quorum
vector's residual explicit rather than hard-wired to `{0,1}`. -/
theorem not_isQuorum_of_card_eq_half {S : ℕ} (hS : S = 2 * (S / 2))
    (Q : Finset (Fin S)) (hQ : Q.card = S / 2) : ¬ IsQuorum Q := by
  unfold IsQuorum
  rw [hQ]
  omega

theorem quorumUnder_card : quorumUnder.card = 2 := by
  decide

theorem not_isQuorum_quorumUnder : ¬ IsQuorum quorumUnder := by
  exact not_isQuorum_of_card_eq_half (S := 4) (by norm_num) quorumUnder quorumUnder_card

/-- The under-quorum set does justify `true`: the only reason it is rejected is
the cardinality hypothesis. -/
theorem justified_quorumUnder : Justified votesQuorum quorumUnder true := by
  intro s hs
  fin_cases s <;> simp [votesQuorum, quorumUnder] at hs ⊢

/-- Boolean quorum oracle: admissible iff the set is a quorum and every member
votes for the decision.  The cardinality and membership conditions are written
in decidable form so the oracle can be evaluated concretely; the spec lemma
connects them to the abstract `IsQuorum`/`Justified` predicates. -/
def quorumAdmissible {S : ℕ} {D : Type} [DecidableEq D]
    (votes : Fin S → D) (Q : Finset (Fin S)) (d : D) : Bool :=
  if S < 2 * Q.card then if (∀ s ∈ Q, votes s = d) then true else false else false

/-- Spec: the Boolean quorum oracle accepts exactly when the abstract quorum
and justification predicates both hold. -/
theorem quorumAdmissible_spec {S : ℕ} {D : Type} [DecidableEq D]
    (votes : Fin S → D) (Q : Finset (Fin S)) (d : D) :
    quorumAdmissible votes Q d = true ↔ IsQuorum Q ∧ Justified votes Q d := by
  simp [quorumAdmissible, IsQuorum, Justified]

/-- **Under-quorum vector oracle.**  `{0,1}` justifies `true` but is not a
quorum, so the oracle rejects; the rejection is the cardinality hypothesis,
not a failed vote. -/
theorem quorumUnder_rejects : quorumAdmissible votesQuorum quorumUnder true = false := by
  decide

/-- **Valid-quorum control.**  `{0,1,2}` is a strict majority and justifies
`true`, so the same oracle accepts; this shows the under-quorum rejection is
not a broken oracle. -/
theorem quorum_valid_accepts : quorumAdmissible votesQuorum quorumValid true = true := by
  decide

/-- The live-quorum Boolean oracle: `true` iff every member of `Q` is active.
Spec-linked to the abstract `LiveQuorum` predicate. -/
def liveQuorum {S : ℕ} (c : ShardConfig S) (Q : Finset (Fin S)) : Bool :=
  if ∀ s ∈ Q, c.kind s = .active then true else false

/-- Spec: the Boolean live-quorum oracle matches the abstract `LiveQuorum`
predicate. -/
theorem liveQuorum_spec {S : ℕ} (c : ShardConfig S) (Q : Finset (Fin S)) :
    liveQuorum c Q = true ↔ LiveQuorum c Q := by
  simp [liveQuorum, LiveQuorum]

/-- The minimal 4-shard timeout configuration: shard `0` is stalled, shards
`1,2,3` are active. -/
def cfgTimeout : ShardConfig 4 where
  kind := fun s => match s with
    | 0 => .stalled
    | 1 => .active
    | 2 => .active
    | 3 => .active
    | _ => .active

/-- The quorum that survives the timeout: the three active shards. -/
def quorumSurvivors : Finset (Fin 4) := {1, 2, 3}

/-- The quorum that contains the stalled shard and is therefore not live. -/
def quorumBlocked : Finset (Fin 4) := {0, 1, 2}

/-- **Timeout exclusion.**  The stalled shard becomes excluded; active shards
are untouched. -/
theorem timeout_excludes_stalled : (timeoutStep cfgTimeout).kind 0 = .excluded := rfl

theorem timeout_preserves_active : (timeoutStep cfgTimeout).kind 1 = .active := rfl

/-- The surviving shard set after the timeout is exactly the three non-stalled
shards. -/
theorem timeout_remaining : remainingShards (timeoutStep cfgTimeout) = quorumSurvivors := by
  decide

/-- The survivor quorum is live after the timeout. -/
theorem timeout_survivor_live : liveQuorum (timeoutStep cfgTimeout) quorumSurvivors = true := by
  decide

/-- The blocked quorum (it contains the now-excluded shard) is not live after
the timeout. -/
theorem timeout_blocked_not_live : liveQuorum (timeoutStep cfgTimeout) quorumBlocked = false := by
  decide

/-- **Isolation fact, reused.**  The existing `exclusion_isolates_liveness`
applies to the quorum system `{quorumBlocked, quorumSurvivors}` and the live
survivor quorum, yielding a quorum inside the surviving shard set that is live
after the timeout.  This is the timeout-exclusion vector's substantive
certificate. -/
theorem timeout_isolates_liveness :
    ∃ Q ∈ ({quorumBlocked, quorumSurvivors} : Finset (Finset (Fin 4))),
      Q ⊆ remainingShards (timeoutStep cfgTimeout) ∧
        LiveQuorum (timeoutStep cfgTimeout) Q := by
  have hlive : LiveQuorum cfgTimeout quorumSurvivors := by
    intro s hs
    fin_cases s <;> simp [cfgTimeout, quorumSurvivors] at hs ⊢
  exact exclusion_isolates_liveness ({quorumBlocked, quorumSurvivors} : Finset (Finset (Fin 4)))
    cfgTimeout ⟨quorumSurvivors, by simp, hlive⟩

/-- Render a `Finset (Fin 4)` as a comma-separated list of element indices, e.g.
`1,2,3`; empty renders as the empty string. -/
def fin4Str (R : Finset (Fin 4)) : String :=
  String.intercalate "|" ((List.finRange 4).filter (fun s => s ∈ R) |>.map (fun s => toString s.val))

/-- Render the vote assignment `0,1,2,3` as a pipe-separated string. -/
def votesStr : String :=
  String.intercalate "|" ((List.finRange 4).map (fun s => toString (votesQuorum s)))

/-- Render a path direction as `L` (left) or `R` (right). -/
def dirStr : Dir → String
  | .left => "L"
  | .right => "R"

/-- Render a Merkle path as `done(l)` or `up(dir,sibling,rest)` with ASCII
dir tokens `L`/`R`. -/
def pathStr : MerklePath Nat Toy.Digest → String
  | .done l => s!"done({l})"
  | .up dir sibling rest => s!"up({dirStr dir},{Toy.str sibling},{pathStr rest})"

/-- The committed value selected by a seed for the commit-before-reveal cases. -/
def commitValue (seed : Nat) : Nat := seed % 1000 + 1

/-- The canonical input string for one vector case at a seed.  Encoding is
`key=value` pairs joined by `,`, with no spaces, so the emitted corpus line is
parseable as whitespace-separated fields. -/
def inputsOf (c : VectorCase) (seed : Nat) : String :=
  match c with
  | .merkleHonestInclusion =>
      s!"log=0,1,2,3,root={Toy.str root4},index={(honestIndex seed).val},leaf={(honestIndex seed).val}"
  | .merkleNonMemberRejected =>
      s!"log=0,1,2,3,root={Toy.str root4},proofIndex=0,attacker={nonMember seed}"
  | .merkleTamperedLeafRejected =>
      let x := tamperedX seed
      let y := tamperedY seed
      s!"log={x},root={Toy.str (oneRoot x)},original={x},tampered={y}"
  | .commitRevealMatchingAccepted =>
      s!"committed={commitValue seed},reveal={commitValue seed}"
  | .commitRevealMismatchedRejected =>
      let c := commitValue seed
      s!"committed={c},reveal={c + 1}"
  | .quorumUnderQuorumRejected =>
      s!"S=4,quorum={fin4Str quorumUnder},votes={votesStr},decision=true"
  | .quorumValidAccepts =>
      s!"S=4,quorum={fin4Str quorumValid},votes={votesStr},decision=true"
  | .quorumTimeoutExclusion =>
      s!"S=4,stalled=0,survivorQuorum={fin4Str quorumSurvivors},blockedQuorum={fin4Str quorumBlocked}"

/-- The timeout-case outcome summary: the stalled shard, the surviving shard
set, and the liveness of the survivor and blocked quorums after the timeout. -/
def timeoutSummary : String :=
  s!"stalled=0;remaining={fin4Str (remainingShards (timeoutStep cfgTimeout))};" ++
    s!"liveSurvivors={liveQuorum (timeoutStep cfgTimeout) quorumSurvivors};" ++
    s!"liveBlocked={liveQuorum (timeoutStep cfgTimeout) quorumBlocked}"

/-- The oracle outcome for a case and seed: a pure, total, deterministic
function.  This is the computed side of the differential check; the pinned
expected tokens in `Anchor.Vectors` are literals compared against it. -/
def observe (c : VectorCase) (seed : Nat) : String :=
  match c with
  | .merkleHonestInclusion =>
      if verifyInclusion Toy.hashFn root4 (proof4 (honestIndex seed).val) then "accept" else "reject"
  | .merkleNonMemberRejected =>
      if verifyInclusion Toy.hashFn root4 (withBottom (nonMember seed) (proof4 0)) then "accept" else "reject"
  | .merkleTamperedLeafRejected =>
      let x := tamperedX seed
      let y := tamperedY seed
      if verifyInclusion Toy.hashFn (oneRoot x) (withBottom y (.done x)) then "accept" else "reject"
  | .commitRevealMatchingAccepted =>
      if revealAccepted (commitState (commitValue seed)) (commitValue seed) then "accept" else "reject"
  | .commitRevealMismatchedRejected =>
      let c := commitValue seed
      if revealAccepted (commitState c) (c + 1) then "accept" else "reject"
  | .quorumUnderQuorumRejected =>
      if quorumAdmissible votesQuorum quorumUnder true then "accept" else "reject:underQuorum"
  | .quorumValidAccepts =>
      if quorumAdmissible votesQuorum quorumValid true then "accept" else "reject"
  | .quorumTimeoutExclusion => timeoutSummary

end Anchor.Oracle
