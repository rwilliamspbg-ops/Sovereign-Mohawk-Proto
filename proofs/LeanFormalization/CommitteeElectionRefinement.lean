import Mathlib

/-!
# Committee election: pure refinement model of selection and verification control flow

This module is a **pure abstraction** of the committee-election control flow.
It models exactly three things:

1. deterministic lowest-score selection with a lexicographic tie-break on the
   node ID, exact target cardinality when enough valid candidates exist,
   lexicographically sorted selected IDs, and fail-closed rejection when the
   valid candidate count is below the target;
2. the verification control flow: rejecting a beacon from the wrong epoch, with
   zero randomness, with a missing/invalid signature, and candidates with empty
   or duplicate IDs, a wrong epoch, or a missing/invalid proof, plus
   under-quorum rejection;
3. functional dependence of the committee root on the epoch, the beacon hash,
   and the selected ID list.

## Explicit scope limits (read before using any theorem)

* **No cryptography is implemented or proved.** Scores, hashes, beacon
  randomness, signer IDs and VRF/Ed25519/SHA-256 values are abstract
  (`Nat`, `String`, `Option String`, `Bool`). `Candidate.proof` and
  `Beacon.signature` are presence placeholders; `proofValid` /
  `signatureValid` are abstract booleans standing in for an external
  verifier. This file contains no VRF, no Ed25519, no SHA-256 and no
  compression function.
* **No Go equivalence is claimed.** The Go runtime in
  `internal/hbft/committee_election.go` is *not* imported, modeled, or
  refined here. This is a separate pure-control-flow model, not a
  refinement of the production implementation. The Go election remains an
  acknowledged open refinement gap and matrix row 51 remains
  `empirically_verified_integration`; this module does not change that.
* **No VRF/beacon security property is claimed.** Unpredictability,
  unbiasedness, sybil resistance, and unforgeability are deployment
  assumptions, not theorems here. The model only says what the control flow
  does with the abstract validity flags it is given.
* The root is represented by its **domain-tagged canonical preimage**
  (`RootField` list), not by a SHA-256 digest. Dependence theorems are proved
  at that preimage level. That the production SHA-256 digest is a pure
  function of this preimage, and that SHA-256 is collision-resistant, are
  not formalized.

No `sorry`, no `axiom`, no `native_decide`.
-/

namespace LeanFormalization

/-! ## Abstract candidates and sort keys -/

/-- A candidate in the pure model. `score` is an abstract sort key (in the
runtime, the SHA-256 of the VRF output bound to the node ID); `proof` and
`proofValid` are the abstract presence/verification result of the VRF proof.
No proof is implemented. -/
structure Candidate where
  nodeId : String
  epoch : Nat
  proof : Option String
  proofValid : Bool
  score : Nat
  deriving DecidableEq, Repr

/-- The sortable projection of a candidate: the abstract score and the node ID.
All election ordering is a total order on this pair; the remaining candidate
fields are not part of the ordering. -/
structure CandidateKey where
  score : Nat
  nodeId : String
  deriving DecidableEq, Repr

namespace CandidateKey

/-- Non-strict lexicographic order: lower score first, equal scores broken by
node ID. This is the order the runtime uses after comparing score bytes. -/
def le (a b : CandidateKey) : Prop :=
  a.score < b.score ∨ (a.score = b.score ∧ a.nodeId ≤ b.nodeId)

/-- Strict lexicographic order. -/
def lt (a b : CandidateKey) : Prop :=
  a.score < b.score ∨ (a.score = b.score ∧ a.nodeId < b.nodeId)

instance : LE CandidateKey := ⟨le⟩
instance : LT CandidateKey := ⟨lt⟩

instance : DecidableRel le := fun a b => by unfold le; infer_instance
instance : DecidableRel lt := fun a b => by unfold lt; infer_instance

theorem key_le_total (a b : CandidateKey) : le a b ∨ le b a := by
  unfold le
  rcases lt_trichotomy a.score b.score with h | h | h
  · exact Or.inl (Or.inl h)
  · rw [h]
    rcases le_total a.nodeId b.nodeId with h | h
    · exact Or.inl (Or.inr ⟨rfl, h⟩)
    · exact Or.inr (Or.inr ⟨rfl, h⟩)
  · exact Or.inr (Or.inl h)

/-- The order is lexicographic on `(score, nodeId)`: a lower score wins, and
equal scores are broken by the node ID. This is the tie-break the runtime
applies after comparing the score. -/
theorem candidateKey_lex (a b : CandidateKey) :
    le a b ↔ a.score < b.score ∨ (a.score = b.score ∧ a.nodeId ≤ b.nodeId) :=
  Iff.rfl

/-- The strict order is lexicographic on `(score, nodeId)` with a strict node
ID tie-break. -/
theorem candidateKey_lex_lt (a b : CandidateKey) :
    lt a b ↔ a.score < b.score ∨ (a.score = b.score ∧ a.nodeId < b.nodeId) :=
  Iff.rfl

theorem key_score_le_of_le {a b : CandidateKey} (h : le a b) : a.score ≤ b.score := by
  unfold le at h
  rcases h with h | h
  · exact le_of_lt h
  · rw [h.1]

theorem key_le_trans (a b c : CandidateKey) (hab : le a b) (hbc : le b c) : le a c := by
  unfold le at hab hbc ⊢
  rcases hab with h | h
  · rcases hbc with hbc | hbc
    · exact Or.inl (lt_trans h hbc)
    · exact Or.inl (lt_of_lt_of_eq h hbc.1)
  · rcases h with ⟨hs, hid⟩
    rw [hs]
    rcases hbc with hbc | hbc
    · exact Or.inl hbc
    · exact Or.inr ⟨hbc.1, le_trans hid hbc.2⟩

theorem key_ext {a b : CandidateKey} (hs : a.score = b.score)
    (hid : a.nodeId = b.nodeId) : a = b := by
  cases a
  cases b
  simp only [CandidateKey.mk.injEq] at hs hid ⊢
  exact ⟨hs, hid⟩

theorem key_le_antisymm (a b : CandidateKey) (hab : le a b) (hba : le b a) : a = b := by
  have hs : a.score = b.score := le_antisymm (key_score_le_of_le hab) (key_score_le_of_le hba)
  have hid : a.nodeId = b.nodeId := by
    apply le_antisymm
    · simpa [le, hs] using hab
    · simpa [le, hs] using hba
  exact key_ext hs hid

theorem key_lt_of_le_of_ne {a b : CandidateKey} (h : le a b) (hne : a ≠ b) : lt a b := by
  unfold le lt at *
  rcases h with h | h
  · exact Or.inl h
  · rcases h with ⟨hs, hid⟩
    right
    exact ⟨hs, lt_of_le_of_ne hid (fun hne' => hne (key_ext hs hne'))⟩

instance : Std.Total CandidateKey.le := ⟨key_le_total⟩

instance : IsTrans CandidateKey le := ⟨key_le_trans⟩

instance : Std.Antisymm CandidateKey.le := ⟨key_le_antisymm⟩

end CandidateKey

namespace Candidate

/-- The sortable projection: score and node ID. -/
def key (c : Candidate) : CandidateKey := ⟨c.score, c.nodeId⟩

end Candidate

/-! ## Deterministic selection -/

/-- Candidates sorted by ascending `(score, nodeId)`. -/
def sortedKeys (candidates : List Candidate) : List CandidateKey :=
  (candidates.map Candidate.key).insertionSort (r := CandidateKey.le)

/-- The score-ordered prefix of length `target`. -/
def chosenKeys (target : Nat) (valid : List Candidate) : List CandidateKey :=
  (sortedKeys valid).take target

/-- Lexicographic sort of node IDs. -/
def sortIDs (ids : List String) : List String :=
  List.insertionSort (r := fun a b : String => a ≤ b) ids

/-- The selected IDs: take the first `target` candidates in score order, map
to node IDs, then sort those IDs lexicographically (the runtime's final
`sort.Strings`). -/
def selectedIDs (target : Nat) (valid : List Candidate) : List String :=
  sortIDs ((chosenKeys target valid).map CandidateKey.nodeId)

theorem sortedKeys_length (candidates : List Candidate) :
    (sortedKeys candidates).length = candidates.length := by
  unfold sortedKeys
  rw [List.length_insertionSort, List.length_map]

theorem selectedIDs_length {valid : List Candidate} (target : Nat) :
    (selectedIDs target valid).length = min target valid.length := by
  simp only [selectedIDs, sortIDs, chosenKeys, sortedKeys, List.length_insertionSort,
    List.length_map, List.length_take]

theorem selectedIDs_length_eq_target {valid : List Candidate} (target : Nat)
    (htarget : target ≤ valid.length) :
    (selectedIDs target valid).length = target := by
  rw [selectedIDs_length, Nat.min_eq_left htarget]

/-- The selected ID list is nondecreasing in the node ID. -/
theorem selectedIDs_sortedPairwise {valid : List Candidate} (target : Nat) :
    (selectedIDs target valid).Pairwise (· ≤ ·) := by
  simp only [selectedIDs, sortIDs, chosenKeys, sortedKeys]
  exact List.pairwise_insertionSort (fun a b : String => a ≤ b)
    ((((sortedKeys valid).take target).map CandidateKey.nodeId))

theorem mem_selectedIDs {valid : List Candidate} {target : Nat} {x : String}
    (h : x ∈ selectedIDs target valid) : x ∈ valid.map Candidate.nodeId := by
  unfold selectedIDs sortIDs chosenKeys at h
  rw [List.mem_insertionSort] at h
  obtain ⟨k, hk, rfl⟩ := List.mem_map.mp h
  have hchosen : k ∈ (sortedKeys valid).take target := hk
  have hsorted : k ∈ sortedKeys valid := (List.take_sublist target (sortedKeys valid)).mem hchosen
  have hmap : k ∈ (valid.map Candidate.key) :=
    (List.mem_insertionSort (r := CandidateKey.le) (l := valid.map Candidate.key) (x := k)).mp
      (by simpa [sortedKeys] using hsorted)
  obtain ⟨c, hc, hkey⟩ := List.mem_map.mp hmap
  have hid : c.nodeId = k.nodeId := by
    simpa [Candidate.key] using congrArg CandidateKey.nodeId hkey
  exact List.mem_map.mpr ⟨c, hc, hid⟩

/-- The selected ID list is a permutation of the ID list of the chosen
score-ordered prefix. -/
theorem selectedIDs_perm_chosen {valid : List Candidate} (target : Nat) :
    (selectedIDs target valid).Perm ((chosenKeys target valid).map CandidateKey.nodeId) := by
  simp only [selectedIDs, sortIDs, chosenKeys]
  exact List.perm_insertionSort (fun a b : String => a ≤ b)
    ((((sortedKeys valid).take target).map CandidateKey.nodeId))

/-- Insertion sort on keys is invariant under permutation of the key input:
the output depends only on the multiset of keys, not their order. -/
theorem sortedKeysKeys_perm_eq (k₁ k₂ : List CandidateKey) (h : k₁.Perm k₂) :
    (k₁.insertionSort (r := CandidateKey.le)) = (k₂.insertionSort (r := CandidateKey.le)) := by
  have hperm : (k₁.insertionSort (r := CandidateKey.le)).Perm
      (k₂.insertionSort (r := CandidateKey.le)) :=
    (List.perm_insertionSort (r := CandidateKey.le) k₁).trans
      (h.trans (List.perm_insertionSort (r := CandidateKey.le) k₂).symm)
  exact hperm.eq_of_pairwise'
    (List.pairwise_insertionSort (r := CandidateKey.le) k₁)
    (List.pairwise_insertionSort (r := CandidateKey.le) k₂)

theorem sortedKeys_perm_eq (l₁ l₂ : List Candidate) (h : l₁.Perm l₂) :
    sortedKeys l₁ = sortedKeys l₂ := by
  unfold sortedKeys
  exact sortedKeysKeys_perm_eq (l₁.map Candidate.key) (l₂.map Candidate.key) (h.map _)

/-- Determinism under candidate order: reordering the valid candidates does
not change the selected ID list. -/
theorem selection_perm_eq (l₁ l₂ : List Candidate) (h : l₁.Perm l₂) (target : Nat) :
    selectedIDs target l₁ = selectedIDs target l₂ := by
  have hrank : sortedKeys l₁ = sortedKeys l₂ := sortedKeys_perm_eq l₁ l₂ h
  unfold selectedIDs sortIDs chosenKeys
  rw [hrank]

/-- Lowest-score property (non-strict): in a score-ordered list, every
element of the first `n` is at most every element of the list that is not in
that prefix. -/
theorem le_of_mem_take_not_mem {l : List CandidateKey} {n : Nat} {x y : CandidateKey}
    (h : List.Pairwise CandidateKey.le l) (hx : x ∈ l.take n) (hy : y ∈ l)
    (hyn : y ∉ l.take n) : CandidateKey.le x y := by
  induction l generalizing n with
  | nil => simp at hx
  | cons a l ih =>
    cases n with
    | zero => simpa using hx
    | succ n =>
      have htake : List.take (n + 1) (a :: l) = a :: List.take n l := rfl
      rw [htake] at hx hyn
      rw [List.mem_cons] at hx hyn
      rcases hx with rfl | hx
      · rcases List.mem_cons.mp hy with rfl | hy
        · exact False.elim (hyn (Or.inl rfl))
        · exact (List.pairwise_cons.mp h).1 y hy
      · rcases List.mem_cons.mp hy with rfl | hy
        · exact False.elim (hyn (Or.inl rfl))
        · exact ih (List.pairwise_cons.mp h).2 hx hy (fun hyt => hyn (Or.inr hyt))

/-- Lowest-score property (strict): when the ordered list has no duplicate
keys, every element of the first `n` is strictly below every element of the
list that is not in that prefix. -/
theorem lt_of_mem_take_not_mem {l : List CandidateKey} {n : Nat} {x y : CandidateKey}
    (h : List.Pairwise CandidateKey.le l) (hnodup : l.Nodup)
    (hx : x ∈ l.take n) (hy : y ∈ l) (hyn : y ∉ l.take n) : CandidateKey.lt x y := by
  have hle := le_of_mem_take_not_mem h hx hy hyn
  have hne : x ≠ y := by
    intro heq
    exact hyn (heq ▸ hx)
  exact CandidateKey.key_lt_of_le_of_ne hle hne

/-- The chosen candidates are exactly the lowest-scoring `target` of the
valid list (when the target fits), and every chosen candidate's key is
strictly below every valid candidate's key outside the prefix. -/
theorem selection_lowest {valid : List Candidate} (target : Nat)
    (hkey : (valid.map Candidate.key).Nodup) :
    ∀ x ∈ (chosenKeys target valid), ∀ y ∈ (sortedKeys valid),
      y ∉ (chosenKeys target valid) → CandidateKey.lt x y :=
  fun x hx y hy hyn =>
    lt_of_mem_take_not_mem
      (List.pairwise_insertionSort (r := CandidateKey.le) (valid.map Candidate.key))
      ((List.perm_insertionSort (r := CandidateKey.le) (valid.map Candidate.key)).symm.nodup hkey)
      hx hy hyn

/-! ## Verification control flow (abstract validity only) -/

/-- An epoch beacon. `randomness`, `signature` and `signatureValid` are
abstract: the model does not implement or verify a VRF, a signature, or a
hash. `signature = none` models a missing signature; `some _` with
`signatureValid = false` models an invalid one. -/
structure Beacon where
  epoch : Nat
  randomness : Nat
  signerID : String
  signature : Option String
  signatureValid : Bool
  deriving DecidableEq, Repr

/-- Rejections produced by the pure control flow. Each constructor names the
exact check that failed; no cryptographic claim is attached to any of them. -/
inductive ElectionError where
  | zeroBeaconEpoch
  | wrongBeaconEpoch (expected actual : Nat)
  | zeroBeaconRandomness
  | emptyBeaconSignerID
  | missingBeaconSignature
  | invalidBeaconSignature
  | emptyNodeID (nodeId : String)
  | wrongCandidateEpoch (expected actual : Nat)
  | duplicateNodeID (nodeId : String)
  | missingCandidateSignature (nodeId : String)
  | invalidCandidateSignature (nodeId : String)
  | underQuorum (valid target : Nat)
  deriving DecidableEq, Repr

/-- Beacon verification control flow. Checks, in order: nonzero beacon epoch,
beacon epoch equals the requested epoch, nonzero randomness, nonempty signer
ID, present signature, and abstract signature validity. Fail-closed: the
first failed check is returned. -/
def verifyBeacon (expectedEpoch : Nat) (b : Beacon) : Except ElectionError Unit :=
  if b.epoch = 0 then .error .zeroBeaconEpoch
  else if b.epoch ≠ expectedEpoch then .error (.wrongBeaconEpoch expectedEpoch b.epoch)
  else if b.randomness = 0 then .error .zeroBeaconRandomness
  else if b.signerID = "" then .error .emptyBeaconSignerID
  else match b.signature with
  | none => .error .missingBeaconSignature
  | some _ => if b.signatureValid then .ok () else .error .invalidBeaconSignature

/-- Auxiliary candidate scan with the set of node IDs seen so far. Order
mirrors the runtime: empty ID, candidate epoch, duplicate ID, then proof
presence and abstract validity. The first failure is returned. -/
def checkCandidatesAux (expectedEpoch : Nat) (seen : List String) :
    List Candidate → Except ElectionError (List Candidate)
  | [] => .ok []
  | c :: cs =>
    if c.nodeId = "" then .error (.emptyNodeID c.nodeId)
    else if c.epoch ≠ expectedEpoch then .error (.wrongCandidateEpoch expectedEpoch c.epoch)
    else if c.nodeId ∈ seen then .error (.duplicateNodeID c.nodeId)
    else match c.proof with
    | none => .error (.missingCandidateSignature c.nodeId)
    | some _ =>
      if c.proofValid then checkCandidatesAux expectedEpoch (c.nodeId :: seen) cs
      else .error (.invalidCandidateSignature c.nodeId)

/-- Candidate verification control flow: rejects empty IDs, wrong candidate
epochs, duplicate IDs, missing proofs, and invalid proofs, returning the
list of candidates that passed all checks. -/
def verifyCandidates (expectedEpoch : Nat) (candidates : List Candidate) :
    Except ElectionError (List Candidate) :=
  checkCandidatesAux expectedEpoch [] candidates

/-- Selection control flow: fail-closed under-quorum rejection when there
fewer valid candidates than the target, otherwise the selected IDs. -/
def selectCommittee (target : Nat) (valid : List Candidate) : Except ElectionError (List String) :=
  if valid.length < target then .error (.underQuorum valid.length target)
  else .ok (selectedIDs target valid)

/-- Full pure control flow: verify the beacon, verify the candidates, then
select. It is a total function into `Except ElectionError`; there is no path
that returns a partial or unverified committee. -/
def runElection (expectedEpoch : Nat) (beacon : Beacon) (candidates : List Candidate)
    (target : Nat) : Except ElectionError (List String) :=
  match verifyBeacon expectedEpoch beacon with
  | .error e => .error e
  | .ok _ =>
    match verifyCandidates expectedEpoch candidates with
    | .error e => .error e
    | .ok valid => selectCommittee target valid

/-! ### Rejection theorems -/

theorem verifyBeacon_wrongEpoch {expected : Nat} {b : Beacon} (h0 : b.epoch ≠ 0)
    (h : b.epoch ≠ expected) :
    verifyBeacon expected b = .error (.wrongBeaconEpoch expected b.epoch) := by
  simp [verifyBeacon, h0, h]

theorem verifyBeacon_zeroRandomness {expected : Nat} {b : Beacon} (h0 : b.epoch ≠ 0)
    (hep : b.epoch = expected) (hz : b.randomness = 0) :
    verifyBeacon expected b = .error .zeroBeaconRandomness := by
  simp [verifyBeacon, ← hep, h0, hz]

theorem verifyBeacon_emptySigner {expected : Nat} {b : Beacon} (h0 : b.epoch ≠ 0)
    (hep : b.epoch = expected) (hz : b.randomness ≠ 0)
    (hsigner : b.signerID = "") :
    verifyBeacon expected b = .error .emptyBeaconSignerID := by
  simp [verifyBeacon, ← hep, h0, hz, hsigner]

theorem verifyBeacon_missingSignature {expected : Nat} {b : Beacon} (h0 : b.epoch ≠ 0)
    (hep : b.epoch = expected) (hz : b.randomness ≠ 0)
    (hsigner : b.signerID ≠ "") (hsig : b.signature = none) :
    verifyBeacon expected b = .error .missingBeaconSignature := by
  simp [verifyBeacon, ← hep, h0, hz, hsigner, hsig]

theorem verifyBeacon_invalidSignature {expected : Nat} {b : Beacon} (h0 : b.epoch ≠ 0)
    (hep : b.epoch = expected) (hz : b.randomness ≠ 0)
    (hsigner : b.signerID ≠ "") (s : String) (hsig : b.signature = some s)
    (hvalid : b.signatureValid = false) :
    verifyBeacon expected b = .error .invalidBeaconSignature := by
  simp [verifyBeacon, ← hep, h0, hz, hsigner, hsig, hvalid]

theorem checkCandidatesAux_emptyID {expected : Nat} {seen : List String} {c : Candidate}
    {cs : List Candidate} (h : c.nodeId = "") :
    checkCandidatesAux expected seen (c :: cs) = .error (.emptyNodeID c.nodeId) := by
  simp [checkCandidatesAux, h]

theorem checkCandidatesAux_wrongEpoch {expected : Nat} {seen : List String} {c : Candidate}
    {cs : List Candidate} (hne : c.nodeId ≠ "") (h : c.epoch ≠ expected) :
    checkCandidatesAux expected seen (c :: cs) =
      .error (.wrongCandidateEpoch expected c.epoch) := by
  simp [checkCandidatesAux, hne, h]

theorem checkCandidatesAux_duplicate {expected : Nat} {seen : List String} {c : Candidate}
    {cs : List Candidate} (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (hdup : c.nodeId ∈ seen) :
    checkCandidatesAux expected seen (c :: cs) = .error (.duplicateNodeID c.nodeId) := by
  simp [checkCandidatesAux, hne, hep, hdup]

theorem checkCandidatesAux_missingSignature {expected : Nat} {seen : List String} {c : Candidate}
    {cs : List Candidate} (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (hnodup : c.nodeId ∉ seen) (hsig : c.proof = none) :
    checkCandidatesAux expected seen (c :: cs) =
      .error (.missingCandidateSignature c.nodeId) := by
  simp [checkCandidatesAux, hne, hep, hnodup, hsig]

theorem checkCandidatesAux_invalidSignature {expected : Nat} {seen : List String} {c : Candidate}
    {cs : List Candidate} (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (hnodup : c.nodeId ∉ seen) (s : String) (hsig : c.proof = some s)
    (hvalid : c.proofValid = false) :
    checkCandidatesAux expected seen (c :: cs) =
      .error (.invalidCandidateSignature c.nodeId) := by
  simp [checkCandidatesAux, hne, hep, hnodup, hsig, hvalid]

theorem verifyCandidates_emptyID {expected : Nat} {c : Candidate} {cs : List Candidate}
    (h : c.nodeId = "") :
    verifyCandidates expected (c :: cs) = .error (.emptyNodeID c.nodeId) :=
  checkCandidatesAux_emptyID (seen := []) h

theorem verifyCandidates_wrongEpoch {expected : Nat} {c : Candidate} {cs : List Candidate}
    (hne : c.nodeId ≠ "") (h : c.epoch ≠ expected) :
    verifyCandidates expected (c :: cs) = .error (.wrongCandidateEpoch expected c.epoch) :=
  checkCandidatesAux_wrongEpoch (seen := []) hne h

theorem verifyCandidates_duplicate {expected : Nat} {c : Candidate} {cs : List Candidate}
    (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (hsig : c.proof = some "") (hvalid : c.proofValid = true) :
    verifyCandidates expected (c :: c :: cs) = .error (.duplicateNodeID c.nodeId) := by
  simp [verifyCandidates, checkCandidatesAux, hne, hep, hsig, hvalid]

theorem verifyCandidates_missingSignature {expected : Nat} {c : Candidate} {cs : List Candidate}
    (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (hsig : c.proof = none) :
    verifyCandidates expected (c :: cs) =
      .error (.missingCandidateSignature c.nodeId) :=
  checkCandidatesAux_missingSignature (seen := []) hne hep (by simp) hsig

theorem verifyCandidates_invalidSignature {expected : Nat} {c : Candidate} {cs : List Candidate}
    (hne : c.nodeId ≠ "") (hep : c.epoch = expected)
    (s : String) (hsig : c.proof = some s) (hvalid : c.proofValid = false) :
    verifyCandidates expected (c :: cs) =
      .error (.invalidCandidateSignature c.nodeId) :=
  checkCandidatesAux_invalidSignature (seen := []) hne hep (by simp) s hsig hvalid

theorem selectCommittee_underQuorum {target : Nat} {valid : List Candidate}
    (h : valid.length < target) :
    selectCommittee target valid = .error (.underQuorum valid.length target) := by
  simp [selectCommittee, h]

theorem selectCommittee_ok {target : Nat} {valid : List Candidate}
    (htarget : target ≤ valid.length) :
    selectCommittee target valid = .ok (selectedIDs target valid) := by
  simp [selectCommittee, not_lt.mpr htarget]

/-! ### Pipeline composition -/

theorem runElection_wrongBeaconEpoch {expected : Nat} {b : Beacon}
    {candidates : List Candidate} {target : Nat} (h0 : b.epoch ≠ 0)
    (h : b.epoch ≠ expected) :
    runElection expected b candidates target = .error (.wrongBeaconEpoch expected b.epoch) := by
  unfold runElection
  rw [verifyBeacon_wrongEpoch (expected := expected) h0 h]

theorem runElection_underQuorum {expected : Nat} {b : Beacon} {candidates : List Candidate}
    {target : Nat} {valid : List Candidate}
    (hbeacon : verifyBeacon expected b = .ok ())
    (hcands : verifyCandidates expected candidates = .ok valid)
    (h : valid.length < target) :
    runElection expected b candidates target = .error (.underQuorum valid.length target) := by
  unfold runElection
  rw [hbeacon, hcands]
  simp [selectCommittee, h]

theorem runElection_ok {expected : Nat} {b : Beacon} {candidates : List Candidate}
    {target : Nat} {valid : List Candidate}
    (hbeacon : verifyBeacon expected b = .ok ())
    (hcands : verifyCandidates expected candidates = .ok valid)
    (htarget : target ≤ valid.length) :
    runElection expected b candidates target = .ok (selectedIDs target valid) := by
  unfold runElection
  rw [hbeacon, hcands]
  simp [selectCommittee, not_lt.mpr htarget]

/-! ## Committee root functional dependence -/

/-- Domain-tagged canonical preimage of the committee root. Each field carries
its own constructor so the encoding is injective; this is the model's
stand-in for the hashed input, not a SHA-256 compression. -/
inductive RootField where
  | epoch (n : Nat)
  | beacon (h : List UInt8)
  | member (nodeId : String)
  deriving DecidableEq, Repr

/-- The canonical preimage: epoch, beacon hash, then the selected IDs in order. -/
def rootFields (epoch : Nat) (beaconHash : List UInt8) (selected : List String) : List RootField :=
  RootField.epoch epoch :: RootField.beacon beaconHash :: selected.map RootField.member

/-- The committee root, modeled by its canonical preimage. -/
structure CommitteeRoot where
  fields : List RootField
  deriving DecidableEq, Repr

/-- Committee root hash function in the model. -/
def committeeRootHash (epoch : Nat) (beaconHash : List UInt8) (selected : List String) : CommitteeRoot :=
  ⟨rootFields epoch beaconHash selected⟩

theorem memberMap_inj {s₁ s₂ : List String}
    (h : s₁.map RootField.member = s₂.map RootField.member) : s₁ = s₂ := by
  induction s₁ generalizing s₂ with
  | nil =>
    cases s₂ with
    | nil => rfl
    | cons y ys => simpa using h
  | cons x xs ih =>
    cases s₂ with
    | nil => simpa using h
    | cons y ys =>
      simp only [List.map_cons] at h
      injection h with hx htail
      have hxy : x = y := by
        injection hx with rfl
      have hxs : xs = ys := ih htail
      rw [hxy, hxs]

theorem rootFields_inj {e₁ e₂ : Nat} {b₁ b₂ : List UInt8} {s₁ s₂ : List String}
    (h : rootFields e₁ b₁ s₁ = rootFields e₂ b₂ s₂) :
    e₁ = e₂ ∧ b₁ = b₂ ∧ s₁ = s₂ := by
  simp [rootFields] at h
  rcases h with ⟨he, hb, hs⟩
  exact ⟨he, hb, memberMap_inj hs⟩

theorem committeeRootHash_injOnInputs {e₁ e₂ : Nat} {b₁ b₂ : List UInt8} {s₁ s₂ : List String}
    (h : committeeRootHash e₁ b₁ s₁ = committeeRootHash e₂ b₂ s₂) :
    e₁ = e₂ ∧ b₁ = b₂ ∧ s₁ = s₂ :=
  rootFields_inj (by simpa [committeeRootHash] using h)

theorem root_ne_of_epoch_ne {e₁ e₂ : Nat} {b : List UInt8} {s : List String}
    (h : e₁ ≠ e₂) :
    committeeRootHash e₁ b s ≠ committeeRootHash e₂ b s :=
  fun heq => h ((committeeRootHash_injOnInputs heq).1)

theorem root_ne_of_beacon_ne {e : Nat} {b₁ b₂ : List UInt8} {s : List String}
    (h : b₁ ≠ b₂) :
    committeeRootHash e b₁ s ≠ committeeRootHash e b₂ s :=
  fun heq => h ((committeeRootHash_injOnInputs heq).2.1)

theorem root_ne_of_selected_ne {e : Nat} {b : List UInt8} {s₁ s₂ : List String}
    (h : s₁ ≠ s₂) :
    committeeRootHash e b s₁ ≠ committeeRootHash e b s₂ :=
  fun heq => h ((committeeRootHash_injOnInputs heq).2.2)

end LeanFormalization