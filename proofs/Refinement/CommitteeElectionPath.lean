import Mathlib
import LeanFormalization.CommitteeElectionOracle
import LeanFormalization.CommitteeElectionOracleTheorems

/-!
# Committee election path: VRF input, score, selection and committee root at the
preimage / domain-separation level

This module is the first small increment of the VRF-to-Go refinement. It covers
the **byte composition** of the full production path in
`internal/hbft/committee_election.go`, at the level of the preimages that the
SHA-256 hashes are computed over, and proves small compositional lemmas about
them:

1. **Beacon hash preimage** — `epochBE (8 bytes) || randomness (32) || 0x00 ||
   signerID UTF-8 bytes || (issuedAtBE (8) if IssuedAtUnix ≠ 0)`.
2. **VRF input (alpha)** — `epochBE (8) || beaconHash || domainTag` (this is the
   raw VRF input, *not* a digest).
3. **Score preimage** — `beta || nodeID UTF-8 bytes`, where `beta` is the verified
   VRF output and the score is `SHA-256` of that concatenation.
4. **Committee root preimage** — `epochBE (8) || beaconHash || 0x00 ||` for each
   selected member in order, `uint32BE (4) || nodeID UTF-8 bytes`; the root is
   `SHA-256` of this.
5. **Selection** — reuses the executable oracle
   `LeanFormalization.CommitteeElectionOracle` on the flat keys
   `scoreBytes ++ nodeIDBytes`, which is exactly Go's
   `bytes.Compare(score) then nodeID` order, `take target`, final
   `sort.Strings`.

The module proves:

* injectivity of the big-endian encoders (`be64`, `be32`) on their uint widths,
  hence the root preimage determines `(epoch, beaconHash, selected)` whenever the
  beacon hash is 32 bytes and every node ID is shorter than `2^32`;
* injectivity of the length-prefixed member encoding and of the concatenated
  root preimage, so a different selected list (or epoch, or beacon hash) yields a
  different root **preimage**;
* domain separation of the VRF input: distinct domain tags (with the same epoch
  and beacon hash) give distinct alpha preimages, and alpha determines
  `(epoch, beaconHash, domainTag)` when the beacon hash is 32 bytes;
* the full path's composition: the selected IDs are the oracle's selection, the
  root is the digest of the root preimage over those IDs, zero target and
  under-quorum are rejected, and reordering the candidates does not change the
  result;
* the root preimage **omits the domain tag**, matching Go's
  `committeeRootHash(epoch, beaconHash, selected)` (which takes no tag). Domain
  separation of the root therefore comes from the epoch and the beacon hash, not
  from the tag.

## Explicit scope limits (read before using any theorem)

* **SHA-256 is not implemented and no hash property is assumed.** The digest
  function is a parameter `h : Bytes → Bytes`. The file proves only that the
  digest is a function of its preimage (equal preimages, equal digests) and all
  preimage-level injectivity/domain-separation facts. SHA-256's compression,
  collision resistance, preimage resistance and its fixed 32-byte output length
  are **not** formalized. The 32-byte score-prefix hypothesis used when calling
  the executable oracle is stated explicitly (`scoresAre32`) and is true of
  SHA-256 by the digest specification, not proved here.
* **The VRF is not implemented.** `VettedCandidate.beta` is the output of a
  *successful* RFC 9381 verification of `alpha`; the curve/proof relation,
  verification control flow and unforgeability are out of scope. The file
  models what the election does with a verified `beta`.
* **No Go equivalence is claimed for the production Go code.** The selection
  core is *reused* from the executable Lean oracle (kernel-checked), and the
  preimages mirror the Go byte composition by construction. The file does not
  import or execute `internal/hbft/committee_election.go`, and it does not
  prove that Go's `beaconHashBytes`/`electionAlpha`/`committeeRootHash`
  evaluate to these preimages on all inputs (no untrusted code execution from
  Lean). This is the preimage/domain-separation layer, not a runtime
  cross-language equality proof.
* **String IDs are modelled as UTF-8 byte sequences** (`Bytes`), which is what
  Go hashes (`[]byte(candidate.NodeID)`). The correspondence Lean
  `String` → UTF-8 bytes is the oracle's `idBytes`; its injectivity and the
  agreement of Lean's `String` order with UTF-8 byte order are **not** proved
  here (Lean's `String` order is character/code-point order, and UTF-8 byte
  order equality with it is a separate formalization). Consequently this module
  does not claim equality with the abstract `String`-based
  `CommitteeElectionRefinement.selectedIDs`; see the residual list below.
* No `sorry`, no `axiom`, no `native_decide`.

## Residual list (deliberately not in this increment)

1. SHA-256 compression/security and the fixed 32-byte digest length (only the
   explicit `scoresAre32` hypothesis is used).
2. RFC 9381 VRF evaluation/verification, beta unforgeability, and the beacon
   signature/Ed25519 checks (the path takes verified `beta`/a verified beacon).
3. Runtime Go ↔ Lean byte equality for `beaconHashBytes`/`electionAlpha`/
   `committeeRootHash` (requires executing or extracting the Go code; this file
   only fixes the preimages).
4. Lean `String` ↔ UTF-8 byte encoding injectivity and `String` order =
   UTF-8 byte order, hence a bridge to
   `LeanFormalization.CommitteeElectionRefinement.selectedIDs` (String IDs).
5. Beacon-hash length being exactly 32 in a concrete beacon (used as a
   hypothesis `hb.length = 32`; it is the SHA-256 output length, not proved).
6. Node-ID length < `2^32` (used as a hypothesis; Go uses `uint32` length
   prefixes, so this is the format bound, not a theorem about `String`).
7. The 32-byte length of the beacon randomness (used as the hypothesis
   `hrand : randomness.length = 32` in `beaconPreimage_prefix`); it is the Go
   wire format, not proved here.
-/

namespace Refinement.CommitteeElectionPath

/-- Wire bytes: the representation of Go `[]byte` values in this layer. Bytes
are `Nat`s in `0..255`; the encoders below only produce bytes in range. -/
abbrev Bytes := List Nat

/-! ## Big-endian encodings -/

/-- Big-endian, zero-padded `len`-byte encoding of `n`. The first byte is the
most significant one; this is the `binary.BigEndian.PutUint*` encoding. -/
def beBytes (n : Nat) : Nat → Bytes
  | 0 => []
  | k + 1 => (n / 256 ^ k) % 256 :: beBytes (n % 256 ^ k) k

@[simp] theorem beBytes_zero (n : Nat) : beBytes n 0 = [] := rfl

theorem beBytes_cons (n k : Nat) :
    beBytes n (k + 1) = (n / 256 ^ k) % 256 :: beBytes (n % 256 ^ k) k := rfl

theorem beBytes_length (n k : Nat) : (beBytes n k).length = k := by
  induction k generalizing n with
  | zero => rfl
  | succ k ih => simp [beBytes, ih]

/-- 8-byte big-endian epoch/timestamp encoding. -/
def be64 (n : Nat) : Bytes := beBytes n 8

/-- 4-byte big-endian length-prefix encoding. -/
def be32 (n : Nat) : Bytes := beBytes n 4

@[simp] theorem be64_length (n : Nat) : (be64 n).length = 8 := by
  simp [be64, beBytes_length]

@[simp] theorem be32_length (n : Nat) : (be32 n).length = 4 := by
  simp [be32, beBytes_length]

theorem be32_drop (n : Nat) : (be32 n).drop 4 = [] := by
  simp [be32_length]

theorem be32_take (n : Nat) : (be32 n).take 4 = be32 n := by
  simp [be32_length]

/-- The big-endian encoder is injective on `len`-byte values, i.e. on `n < 256^len`. -/
theorem beBytes_inj : ∀ (k n m : Nat), 0 < k → n < 256 ^ k → m < 256 ^ k →
    beBytes n k = beBytes m k → n = m
  | 0, n, m, hk, hn, hm, h => by omega
  | k + 1, n, m, hk, hn, hm, h => by
      cases k with
      | zero =>
          simp [beBytes] at h
          have hn' : n % 256 = n := Nat.mod_eq_of_lt (by simpa using hn)
          have hm' : m % 256 = m := Nat.mod_eq_of_lt (by simpa using hm)
          rwa [hn', hm'] at h
      | succ k =>
          rw [beBytes_cons, beBytes_cons] at h
          obtain ⟨ha, hb⟩ := List.cons.inj h
          have hkn : n / 256 ^ (k + 1) < 256 := by
            apply Nat.div_lt_of_lt_mul
            simpa [pow_succ] using hn
          have hkm : m / 256 ^ (k + 1) < 256 := by
            apply Nat.div_lt_of_lt_mul
            simpa [pow_succ] using hm
          have ha' : n / 256 ^ (k + 1) = m / 256 ^ (k + 1) := by
            rwa [Nat.mod_eq_of_lt hkn, Nat.mod_eq_of_lt hkm] at ha
          have hn' : n % 256 ^ (k + 1) < 256 ^ (k + 1) := Nat.mod_lt _ (by positivity)
          have hm' : m % 256 ^ (k + 1) < 256 ^ (k + 1) := Nat.mod_lt _ (by positivity)
          have hmod : n % 256 ^ (k + 1) = m % 256 ^ (k + 1) :=
            beBytes_inj (k + 1) (n % 256 ^ (k + 1)) (m % 256 ^ (k + 1))
              (by omega) hn' hm' hb
          rw [← Nat.div_add_mod n (256 ^ (k + 1)),
              ← Nat.div_add_mod m (256 ^ (k + 1)), ha', hmod]

/-- 64-bit big-endian encoding is injective on `uint64` values. -/
theorem be64_inj {n m : Nat} (hn : n < 2 ^ 64) (hm : m < 2 ^ 64)
    (h : be64 n = be64 m) : n = m := by
  have hpow : (256 : Nat) ^ 8 = 2 ^ 64 := by norm_num
  apply beBytes_inj 8 n m (by decide) (by simpa [be64, hpow] using hn)
    (by simpa [be64, hpow] using hm) h

/-- 32-bit big-endian encoding is injective on `uint32` values. -/
theorem be32_inj {n m : Nat} (hn : n < 2 ^ 32) (hm : m < 2 ^ 32)
    (h : be32 n = be32 m) : n = m := by
  have hpow : (256 : Nat) ^ 4 = 2 ^ 32 := by norm_num
  apply beBytes_inj 4 n m (by decide) (by simpa [be32, hpow] using hn)
    (by simpa [be32, hpow] using hm) h

/-! ## Length-prefixed member encoding -/

/-- The per-member encoding of the Go committee root: `uint32BE (len id)` followed
by the ID bytes. -/
def lp (id : Bytes) : Bytes := be32 id.length ++ id

/-- The length-prefixed member encoding is injective: dropping the 4-byte prefix
recovers the ID exactly. -/
theorem lp_inj {id₁ id₂ : Bytes} (h : lp id₁ = lp id₂) : id₁ = id₂ := by
  have hdrop := congrArg (fun bs => bs.drop 4) h
  simpa [lp, List.drop_append, be32_drop] using hdrop

/-- `flatMap lp` is injective on lists of IDs whose lengths fit in `uint32`: the
4-byte length prefixes let the concatenated stream be split back into members. -/
theorem flatMap_lp_inj (s₁ s₂ : List Bytes)
    (hl₁ : ∀ id ∈ s₁, id.length < 2 ^ 32) (hl₂ : ∀ id ∈ s₂, id.length < 2 ^ 32)
    (h : s₁.flatMap lp = s₂.flatMap lp) : s₁ = s₂ := by
  have hpos_cons (b : Bytes) (t : List Bytes) : 0 < ((b :: t).flatMap lp).length := by
    rw [List.flatMap_cons]
    have h4 : 4 ≤ (lp b).length := by simp [lp, be32_length]
    have : (lp b).length + (t.flatMap lp).length > 0 := by omega
    simpa [List.length_append] using this
  induction s₁ generalizing s₂ with
  | nil =>
      cases s₂ with
      | nil => rfl
      | cons b t =>
          have hpos' : 0 < ((b :: t).flatMap lp).length := hpos_cons b t
          have hempty : ((b :: t).flatMap lp).length = 0 := by
            rw [← h]
            simp
          have hfalse : False := by omega
          exact False.elim hfalse
  | cons a s ih =>
      cases s₂ with
      | nil =>
          have hpos' : 0 < ((a :: s).flatMap lp).length := hpos_cons a s
          have hempty : ((a :: s).flatMap lp).length = 0 := by
            rw [h]
            simp
          have hfalse : False := by omega
          exact False.elim hfalse
      | cons b t =>
          rw [List.flatMap_cons, List.flatMap_cons] at h
          have htake := congrArg (fun bs => bs.take 4) h
          have hdrop := congrArg (fun bs => bs.drop 4) h
          have hlen : a.length = b.length := by
            apply be32_inj
            · exact hl₁ a (by simp)
            · exact hl₂ b (by simp)
            · simpa [lp, List.take_append, be32_take] using htake
          have hdrop' : a ++ s.flatMap lp = b ++ t.flatMap lp := by
            simpa [lp, List.drop_append, be32_drop] using hdrop
          have hab : a = b := List.append_inj_left hdrop' hlen
          have hrest : s.flatMap lp = t.flatMap lp :=
            List.append_inj_right hdrop' (by rw [hab])
          have hs : s = t :=
            ih t (fun id hm => hl₁ id (by simp [hm]))
              (fun id hm => hl₂ id (by simp [hm])) hrest
          rw [hab, hs]

/-! ## Committee root preimage -/

/-- The canonical committee-root preimage: `epochBE (8) || beaconHash || 0x00 ||
|| (uint32BE (len id) || id)` for each selected ID in order. This is the exact
byte string SHA-256 is fed by Go's `committeeRootHash`; the model uses the
preimage, not the digest. -/
def rootPreimage (epoch : Nat) (beaconHash : Bytes) (selected : List Bytes) : Bytes :=
  be64 epoch ++ beaconHash ++ [0] ++ selected.flatMap lp

/-- `List.take` is the identity once the length bound is reached. -/
theorem take_of_ge_length {α : Type} (l : List α) (n : Nat) (h : l.length ≤ n) :
    l.take n = l := by
  induction l generalizing n with
  | nil => simp
  | cons a t ih =>
      cases n with
      | zero => simp at h
      | succ n =>
          have hlen : (a :: t).length = t.length + 1 := by simp
          rw [List.take_cons (Nat.succ_pos n), show n + 1 - 1 = n by omega]
          rw [ih n (by omega)]

/-- The first 41 bytes of the root preimage are the epoch (8), the beacon hash
(32) and the separator `0x00`. -/
theorem rootPreimage_prefix (epoch : Nat) (beaconHash : Bytes) (selected : List Bytes)
    (hhb : beaconHash.length = 32) :
    (rootPreimage epoch beaconHash selected).take 41 =
      be64 epoch ++ beaconHash ++ [0] := by
  have h1 : (be64 epoch).take 41 = be64 epoch :=
    take_of_ge_length _ _ (by simp [be64_length])
  have h2 : beaconHash.take 33 = beaconHash := take_of_ge_length _ _ (by omega)
  simp [rootPreimage, List.take_append, h1, h2, hhb]

/-- After the 41-byte epoch/beacon/separator prefix, the root preimage is exactly
the concatenated length-prefixed member list. -/
theorem rootPreimage_suffix (epoch : Nat) (beaconHash : Bytes) (selected : List Bytes)
    (hhb : beaconHash.length = 32) :
    (rootPreimage epoch beaconHash selected).drop 41 = selected.flatMap lp := by
  have h1 : (be64 epoch).drop 41 = [] :=
    List.drop_of_length_le (l := be64 epoch) (i := 41) (by simp [be64_length])
  have h2 : beaconHash.drop 33 = [] :=
    List.drop_of_length_le (l := beaconHash) (i := 33) (by omega)
  simp [rootPreimage, List.drop_append, h1, h2, hhb]

/-- **Root preimage injectivity.** Given a 32-byte beacon hash, a `uint64` epoch
and IDs whose lengths fit in `uint32`, the root preimage determines the epoch,
the beacon hash and the selected list. This is the preimage-level statement that
the root input is unambiguous; it does *not* claim SHA-256 collision resistance. -/
theorem rootPreimage_inj (e₁ e₂ : Nat) (hb₁ hb₂ : Bytes) (s₁ s₂ : List Bytes)
    (he₁ : e₁ < 2 ^ 64) (he₂ : e₂ < 2 ^ 64)
    (hhb₁ : hb₁.length = 32) (hhb₂ : hb₂.length = 32)
    (hl₁ : ∀ id ∈ s₁, id.length < 2 ^ 32) (hl₂ : ∀ id ∈ s₂, id.length < 2 ^ 32)
    (h : rootPreimage e₁ hb₁ s₁ = rootPreimage e₂ hb₂ s₂) :
    e₁ = e₂ ∧ hb₁ = hb₂ ∧ s₁ = s₂ := by
  have htake := congrArg (fun bs => bs.take 41) h
  have hdrop := congrArg (fun bs => bs.drop 41) h
  have hpre₁ := rootPreimage_prefix e₁ hb₁ s₁ hhb₁
  have hpre₂ := rootPreimage_prefix e₂ hb₂ s₂ hhb₂
  have hsplit : be64 e₁ ++ hb₁ ++ [0] = be64 e₂ ++ hb₂ ++ [0] := by
    simpa [hpre₁, hpre₂] using htake
  have hflat : s₁.flatMap lp = s₂.flatMap lp := by
    simpa [rootPreimage_suffix e₁ hb₁ s₁ hhb₁, rootPreimage_suffix e₂ hb₂ s₂ hhb₂] using hdrop
  have htake8 := congrArg (fun bs => bs.take 8) hsplit
  have he_eq : e₁ = e₂ := by
    apply be64_inj he₁ he₂
    simpa [List.take_append, be64_length] using htake8
  have hdrop8 := congrArg (fun bs => bs.drop 8) hsplit
  have h33 : hb₁ ++ [0] = hb₂ ++ [0] := by
    simpa [List.drop_append, be64_length] using hdrop8
  have hhb_eq : hb₁ = hb₂ := List.append_inj_left h33 (by omega)
  exact ⟨he_eq, hhb_eq, flatMap_lp_inj s₁ s₂ hl₁ hl₂ hflat⟩

/-- Appending selected IDs appends their length-prefixed bytes to the root
preimage; the epoch/beacon/separator prefix is unchanged. -/
theorem rootPreimage_append (e : Nat) (hb : Bytes) (s₁ s₂ : List Bytes) :
    rootPreimage e hb (s₁ ++ s₂) = rootPreimage e hb s₁ ++ s₂.flatMap lp := by
  simp [rootPreimage, List.flatMap_append, List.append_assoc]

/-- The root preimage in the full-path context, with the domain tag available but
**not** consumed: this mirrors Go's `committeeRootHash(epoch, beaconHash, selected)`,
which takes no tag. -/
def rootPreimageWithTag (epoch : Nat) (beaconHash : Bytes) (_domainTag : Bytes)
    (selected : List Bytes) : Bytes :=
  rootPreimage epoch beaconHash selected

/-- The root preimage ignores the domain tag (the tag is not part of Go's root
input). -/
theorem rootPreimageWithTag_ignored_tag (e : Nat) (hb : Bytes) (t₁ t₂ : Bytes)
    (selected : List Bytes) :
    rootPreimageWithTag e hb t₁ selected = rootPreimageWithTag e hb t₂ selected := rfl

/-! ## Beacon hash preimage -/

/-- The Go `beaconHashBytes` preimage, before SHA-256:
`epochBE (8) || randomness (32) || 0x00 || signerID UTF-8 bytes ||
(issuedAtBE (8) if IssuedAtUnix ≠ 0)`. The optional field is modeled by the
`includeIssuedAt` flag; Go omits it exactly when `IssuedAtUnix = 0`. -/
def beaconPreimage (epoch : Nat) (randomness signerId issuedAt : Bytes)
    (includeIssuedAt : Bool) : Bytes :=
  be64 epoch ++ randomness ++ [0] ++ signerId ++
    (if includeIssuedAt then issuedAt else [])

/-- Splitting the beacon preimage into the fixed prefix and the optional
issued-at suffix. -/
theorem beaconPreimage_split (epoch : Nat) (randomness signerId issuedAt : Bytes)
    (includeIssuedAt : Bool) :
    beaconPreimage epoch randomness signerId issuedAt includeIssuedAt =
      (be64 epoch ++ randomness ++ [0] ++ signerId) ++
        (if includeIssuedAt then issuedAt else []) := by
  simp [beaconPreimage, List.append_assoc]

/-- The fixed prefix of the beacon preimage: epoch (8), randomness (32), the
separator `0x00`, and the signer ID. -/
theorem beaconPreimage_prefix (epoch : Nat) (randomness signerId : Bytes)
    (issuedAt : Bytes) (includeIssuedAt : Bool) (hrand : randomness.length = 32) :
    (beaconPreimage epoch randomness signerId issuedAt includeIssuedAt).take
        (8 + 32 + 1 + signerId.length) =
      be64 epoch ++ randomness ++ [0] ++ signerId := by
  rw [beaconPreimage_split, List.take_append]
  rw [show (8 + 32 + 1 + signerId.length) =
      (be64 epoch ++ randomness ++ [0] ++ signerId).length by
    simp [be64_length, hrand, Nat.add_assoc, Nat.add_comm, Nat.add_left_comm]]
  simp

/-- Including a nonempty issued-at field changes the beacon preimage: the
optional field is a genuine suffix, so the two variants differ. -/
theorem beaconPreimage_incl_ne (epoch : Nat) (randomness signerId issuedAt : Bytes)
    (h : issuedAt ≠ []) :
    beaconPreimage epoch randomness signerId issuedAt true ≠
      beaconPreimage epoch randomness signerId issuedAt false := by
  intro heq
  have h1 := beaconPreimage_split epoch randomness signerId issuedAt true
  have h2 := beaconPreimage_split epoch randomness signerId issuedAt false
  rw [h1, h2] at heq
  simp at heq
  have hlen : (be64 epoch ++ randomness ++ [0] ++ signerId ++ issuedAt).length =
      (be64 epoch ++ randomness ++ [0] ++ signerId ++ []).length := by
    rw [heq]
  rw [List.length_append, List.length_append] at hlen
  simp at hlen
  have hlen0 : issuedAt.length = 0 := by omega
  exact h (List.eq_nil_of_length_eq_zero hlen0)

/-! ## VRF input (alpha) and domain separation -/

/-- The VRF input `alpha` for an epoch: `epochBE (8) || beaconHash || domainTag`.
This is the raw input to the VRF (not a digest). -/
def alpha (epoch : Nat) (beaconHash : Bytes) (domainTag : Bytes) : Bytes :=
  be64 epoch ++ beaconHash ++ domainTag

/-- Alpha determines `(epoch, beaconHash, domainTag)` when the beacon hash is
32 bytes and the epoch fits in `uint64`: the domain tag is recovered as the
remaining suffix. This is the preimage-level domain-separation/uniqueness
statement. -/
theorem alpha_inj_of_hash32 (e₁ e₂ : Nat) (hb₁ hb₂ : Bytes) (t₁ t₂ : Bytes)
    (he₁ : e₁ < 2 ^ 64) (he₂ : e₂ < 2 ^ 64)
    (hhb₁ : hb₁.length = 32) (hhb₂ : hb₂.length = 32)
    (h : alpha e₁ hb₁ t₁ = alpha e₂ hb₂ t₂) :
    e₁ = e₂ ∧ hb₁ = hb₂ ∧ t₁ = t₂ := by
  have htake8 := congrArg (fun bs => bs.take 8) h
  have he_eq : e₁ = e₂ := by
    apply be64_inj he₁ he₂
    simpa [alpha, List.take_append, be64_length] using htake8
  have hdrop8 := congrArg (fun bs => bs.drop 8) h
  have hrest : hb₁ ++ t₁ = hb₂ ++ t₂ := by
    simpa [alpha, List.drop_append, be64_length] using hdrop8
  have hhb_eq : hb₁ = hb₂ := List.append_inj_left hrest (by omega)
  have ht_eq : t₁ = t₂ := List.append_inj_right hrest (by rw [hhb_eq])
  exact ⟨he_eq, hhb_eq, ht_eq⟩

/-- **Domain separation of the VRF input.** Distinct domain tags with the same
epoch and beacon hash give distinct alpha preimages (unconditionally: the tag is
a suffix, so equal alpha would force equal tags). -/
theorem alpha_tag_ne (e : Nat) (hb : Bytes) {t₁ t₂ : Bytes} (h : t₁ ≠ t₂) :
    alpha e hb t₁ ≠ alpha e hb t₂ := by
  intro heq
  apply h
  have := List.append_right_injective (be64 e ++ hb) heq
  simpa [alpha, List.append_assoc] using this

/-! ## Scores and the Go selection core -/

/-- A verified candidate: the node ID as UTF-8 bytes and the verified VRF output
`beta` for this epoch's `alpha`. The VRF verification itself is out of scope. -/
structure VettedCandidate where
  nodeId : Bytes
  beta : Bytes
  deriving DecidableEq, Repr

/-- The score preimage: `beta || nodeIDUTF8` (Go: `append(beta, []byte(NodeID))`). -/
def scorePreimage (c : VettedCandidate) : Bytes := c.beta ++ c.nodeId

/-- The score digest, parameterized by an abstract digest function `h`. -/
def score (h : Bytes → Bytes) (c : VettedCandidate) : Bytes := h (scorePreimage c)

/-- The flat key fed to the executable oracle: the score bytes followed by the ID
bytes (Go: `scoreBytes ++ nodeIDBytes`). -/
def scoreKeys (h : Bytes → Bytes) (cands : List VettedCandidate) : List Bytes :=
  (cands.map (fun c => score h c ++ c.nodeId))

theorem scoreKeys_length (h : Bytes → Bytes) (cands : List VettedCandidate) :
    (scoreKeys h cands).length = cands.length := by
  simp [scoreKeys, List.length_map]

/-- The Go selection core on vetted candidates, via the executable oracle. The
oracle treats the first 32 bytes of each key as the score; `scoresAre32` records
when the digest has that length (true of SHA-256 by specification, not proved). -/
def goSelected (h : Bytes → Bytes) (target : Nat) (cands : List VettedCandidate) :
    Except CommitteeElectionOracle.OracleError (List Bytes) :=
  CommitteeElectionOracle.selectCommittee target (scoreKeys h cands)

/-- All candidate scores are 32 bytes. -/
def scoresAre32 (h : Bytes → Bytes) (cands : List VettedCandidate) : Prop :=
  ∀ c ∈ cands, (score h c).length = 32

theorem score_take32 (h : Bytes → Bytes) (c : VettedCandidate)
    (h32 : (score h c).length = 32) : (score h c).take 32 = score h c := by
  simp [h32]

/-- Under the 32-byte digest hypothesis, the untruncated keys are exactly the
canonical `scoreBytes ++ nodeIDBytes` keys. -/
theorem scoreKeys_eq_32 (h : Bytes → Bytes) (cands : List VettedCandidate)
    (h32 : scoresAre32 h cands) :
    scoreKeys h cands = cands.map (fun c => (score h c).take 32 ++ c.nodeId) := by
  unfold scoreKeys
  apply List.map_congr_left
  intro c hc
  rw [score_take32 h c (h32 c hc)]

/-- The oracle's selection on the canonical 32-byte keys. -/
theorem goSelected_eq_oracle_of_32 (h : Bytes → Bytes) (target : Nat)
    (cands : List VettedCandidate) (h32 : scoresAre32 h cands) :
    goSelected h target cands =
      CommitteeElectionOracle.selectCommittee target
        (cands.map (fun c => (score h c).take 32 ++ c.nodeId)) := by
  unfold goSelected scoreKeys
  congr 1
  apply List.map_congr_left
  intro c hc
  rw [score_take32 h c (h32 c hc)]

/-- The path's selection length is the oracle's `min target valid.length`. -/
theorem goSelected_ok_length (h : Bytes → Bytes) (target : Nat)
    (cands : List VettedCandidate) :
    (CommitteeElectionOracle.selectedIDs target (scoreKeys h cands)).length =
      min target cands.length := by
  rw [CommitteeElectionOracle.selectedIDs_length]
  simp only [scoreKeys, List.length_map]

/-! ## The full path -/

/-- Fail-closed path errors. -/
inductive PathError where
  | invalidTarget
  | underQuorum (valid target : Nat)
  deriving DecidableEq, Repr

/-- Map the oracle's selection error onto the path error. -/
def pathError (e : CommitteeElectionOracle.OracleError) : PathError :=
  match e with
  | .invalidTarget => .invalidTarget
  | .underQuorum v t => .underQuorum v t

/-- The full deterministic path: select the lowest `target` scores, then hash the
committee root preimage over the selected IDs. Zero target and under-quorum are
rejected; the digest function `h` is parameterized (SHA-256 not implemented). -/
def goElectPath (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands : List VettedCandidate) (target : Nat) :
    Except PathError (List Bytes × Bytes) :=
  if target = 0 then .error .invalidTarget
  else match goSelected h target cands with
    | .error e => .error (pathError e)
    | .ok selected => .ok (selected, h (rootPreimage epoch beaconHash selected))

theorem goElectPath_invalidTarget (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands : List VettedCandidate) (target : Nat) (h0 : target = 0) :
    goElectPath h epoch beaconHash cands target = .error .invalidTarget := by
  simp [goElectPath, h0]

theorem goElectPath_underQuorum (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands : List VettedCandidate) (target : Nat)
    (h0 : target ≠ 0) (hlen : cands.length < target) :
    goElectPath h epoch beaconHash cands target = .error (.underQuorum cands.length target) := by
  unfold goElectPath
  rw [if_neg h0]
  rw [show goSelected h target cands =
      CommitteeElectionOracle.selectCommittee target (scoreKeys h cands) from rfl]
  simp only [CommitteeElectionOracle.selectCommittee]
  rw [if_neg h0, if_pos (by simpa [scoreKeys_length] using hlen)]
  simp [pathError, scoreKeys_length]

/-- When the selection succeeds, the path returns the oracle's selected IDs and
the digest of the root preimage over exactly those IDs. -/
theorem goElectPath_ok (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands : List VettedCandidate) (target : Nat)
    (ht : target ≠ 0) (hlen : target ≤ cands.length) :
    goElectPath h epoch beaconHash cands target =
      .ok (CommitteeElectionOracle.selectedIDs target (scoreKeys h cands),
        h (rootPreimage epoch beaconHash
            (CommitteeElectionOracle.selectedIDs target (scoreKeys h cands)))) := by
  unfold goElectPath
  rw [if_neg ht]
  rw [show goSelected h target cands =
      CommitteeElectionOracle.selectCommittee target (scoreKeys h cands) from rfl]
  simp only [CommitteeElectionOracle.selectCommittee]
  rw [if_neg ht, if_neg (by simp [scoreKeys_length, hlen])]

/-- Under the 32-byte digest hypothesis, the path's selection is the selection on
the canonical `scoreBytes ++ nodeIDBytes` keys. -/
theorem goElectPath_ok_32 (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands : List VettedCandidate) (target : Nat)
    (ht : target ≠ 0) (hlen : target ≤ cands.length)
    (h32 : scoresAre32 h cands) :
    goElectPath h epoch beaconHash cands target =
      .ok (CommitteeElectionOracle.selectedIDs target
            (cands.map (fun c => (score h c).take 32 ++ c.nodeId)),
        h (rootPreimage epoch beaconHash
            (CommitteeElectionOracle.selectedIDs target
              (cands.map (fun c => (score h c).take 32 ++ c.nodeId))))) := by
  rw [goElectPath_ok h epoch beaconHash cands target ht hlen, scoreKeys_eq_32 h cands h32]

/-- The oracle's selection (including fail-closed outcomes) is invariant under
permutation of the verified candidate keys. -/
theorem selectCommittee_perm_eq (target : Nat) (keys₁ keys₂ : List Bytes)
    (h : keys₁.Perm keys₂) :
    CommitteeElectionOracle.selectCommittee target keys₁ =
      CommitteeElectionOracle.selectCommittee target keys₂ := by
  by_cases ht : target = 0
  · simp [CommitteeElectionOracle.selectCommittee, ht]
  · have hlen : keys₁.length = keys₂.length := h.length_eq
    by_cases hlt : keys₁.length < target
    · have hlt₂ : keys₂.length < target := by omega
      rw [CommitteeElectionOracle.selectCommittee_underQuorum ht hlt,
        CommitteeElectionOracle.selectCommittee_underQuorum ht hlt₂, hlen]
    · have hle₁ : target ≤ keys₁.length := by omega
      rw [CommitteeElectionOracle.selectCommittee_ok ht hle₁,
        CommitteeElectionOracle.selectCommittee_ok ht (by omega)]
      rw [CommitteeElectionOracle.selection_perm_eq keys₁ keys₂ h target]

/-- Reordering the vetted candidates does not change the selection (the oracle's
selection is permutation-invariant). -/
theorem goSelected_perm_eq (h : Bytes → Bytes) (target : Nat)
    (cands₁ cands₂ : List VettedCandidate) (hperm : cands₁.Perm cands₂) :
    goSelected h target cands₁ = goSelected h target cands₂ := by
  unfold goSelected
  apply selectCommittee_perm_eq
  unfold scoreKeys
  exact List.Perm.map _ hperm

/-- Reordering the vetted candidates does not change the path: the selection is
permutation-invariant and the root is a function of the selected list. -/
theorem goElectPath_perm_eq (h : Bytes → Bytes) (epoch : Nat) (beaconHash : Bytes)
    (cands₁ cands₂ : List VettedCandidate) (target : Nat)
    (hperm : cands₁.Perm cands₂) :
    goElectPath h epoch beaconHash cands₁ target =
      goElectPath h epoch beaconHash cands₂ target := by
  unfold goElectPath
  by_cases h0 : target = 0
  · simp [h0]
  · rw [if_neg h0, if_neg h0]
    rw [goSelected_perm_eq h target cands₁ cands₂ hperm]

/-- The composed production path: an arbitrary production digest and root
composition applied to the Lean selection. This is the left-hand side of the
conditional correspondence theorem; it is deliberately not tied to a specific
hash or root implementation. -/
def goPath (goHash : Bytes → Bytes) (goRoot : List Bytes → Bytes)
    (cands : List VettedCandidate) (target : Nat) :
    Except PathError (List Bytes × Bytes) :=
  match goSelected goHash target cands with
  | .error e => .error (pathError e)
  | .ok selected => .ok (selected, goRoot selected)

/-- Conditional VRF-to-Go correspondence. If the production digest equals the
parameterized Lean digest `h` and the production root composition equals `h`
applied to the Lean root preimage, then the composed production path equals
`goElectPath` for every epoch, beacon hash, vetted candidate list, and target.
A deviation in either component falsifies its hypothesis and makes the paths
differ. The theorem is conditional by construction: it does not implement or
prove SHA-256, RFC 9381 VRF verification, or byte-level Go equality. -/
theorem goPath_correspondence
    (h goHash : Bytes → Bytes) (goRoot : List Bytes → Bytes)
    (hHash : goHash = h)
    (hRoot : ∀ epoch beaconHash selected,
      goRoot selected = h (rootPreimage epoch beaconHash selected))
    (epoch : Nat) (beaconHash : Bytes) (cands : List VettedCandidate) (target : Nat) :
    goPath goHash goRoot cands target =
      goElectPath h epoch beaconHash cands target := by
  rw [hHash]
  unfold goPath goElectPath
  by_cases ht : target = 0
  · unfold goSelected CommitteeElectionOracle.selectCommittee pathError
    simp [ht]
  · rw [if_neg ht]
    cases hg : goSelected h target cands with
    | error e => rfl
    | ok selected =>
      simp
      exact hRoot epoch beaconHash selected

end Refinement.CommitteeElectionPath
