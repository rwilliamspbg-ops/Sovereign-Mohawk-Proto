import Mathlib
import LeanFormalization.Common
import LeanFormalization.Ed25519
import LeanFormalization.TheoremUF_CMA_Ed25519
import LeanFormalization.UFCMAGame
import LeanFormalization.UFCMAMigrationSecurity

/-!
Migrated `LeanFormalization.Ed25519_uf_cma`, with the vacuous `Common.pqcUnforgeable` input replaced by the oracle-trace `UFCMA s e` hypothesis and an explicit encoding-faithfulness condition.

The legacy theorem concluded the vacuous `Common.pqcUnforgeable` predicate
(`pqcUnforgeable_forces_reject_all`).  This draft restates the capstone against
the oracle-trace notion `UFCMA` with a non-trivial bound `ε < 1` and an explicit
encoding-faithfulness hypothesis, plus the reject-all exclusion.

The proofs below are transcribed from the already machine-checked module
`LeanFormalization.Ed25519BridgeC`.  They are inlined here on purpose: importing
that module would create an import cycle (it imports `TheoremUF_CMA_Ed25519`,
the file this draft is meant to replace), so the in-place replacement must carry
the proof body itself.  No new trusted constants, no placeholders, and no
fabricated instances.
-/

namespace LeanFormalization

/-- Decode an `m`-bit signature tape as a little-endian natural. -/
def bridgeDecodeSig {m : Nat} (sv : UFCMA.Sig m) : Nat :=
  Nat.ofBits sv

/-- Decode a message tape as a byte list (each bit becomes 0/1). -/
def bridgeDecodeMsg {n : Nat} (mv : UFCMA.Msg n) : List UInt8 :=
  List.ofFn (fun i : Fin n => if mv i then (1 : UInt8) else 0)

/-- Encode a natural as an `m`-bit signature tape (low `m` bits). -/
def bridgeEncodeSig (m : Nat) (n : Nat) : UFCMA.Sig m :=
  fun i => n.testBit (i : Nat)

lemma bridgeDecodeSig_encodeSig (m n : Nat) (hn : n < 2 ^ m) :
    bridgeDecodeSig (bridgeEncodeSig m n) = n := by
  unfold bridgeDecodeSig bridgeEncodeSig
  rw [Nat.ofBits_testBit]
  exact Nat.mod_eq_of_lt hn

/-- The window of legacy signatures representable by an `m`-bit tape. -/
def SigInRange (m : Nat) (sig : Nat) : Prop := sig < 2 ^ m

/-- A legacy query list is representable iff it is the decode-image of a
    bit-tape query list. -/
def RepresentableQueries (n : Nat) (queries : List (List UInt8)) : Prop :=
  ∃ encQ : List (UFCMA.Msg n), encQ.map bridgeDecodeMsg = queries

/-- Faithfulness: the bit-tape scheme's public verifier agrees with the genuine
    Ed25519 verifier on the whole encoded window.  This is an explicit
    hypothesis, not a global assumption. -/
def Faithful (s : Ed25519Sig) {n m k : Nat} (scheme : UFCMA.SigScheme n m k) : Prop :=
  ∀ (mv : UFCMA.Msg n) (sv : UFCMA.Sig m),
    scheme.verify mv sv = ed25519VerifyBytes (bridgeDecodeSig sv) s.pk (bridgeDecodeMsg mv)

/-- Freshness transport: a tape absent from the decoded query list is absent
    from the tape list itself. -/
lemma tape_not_mem_of_decoded_not_mem {n : Nat} (mv : UFCMA.Msg n)
    (encQ : List (UFCMA.Msg n))
    (h : bridgeDecodeMsg mv ∉ encQ.map bridgeDecodeMsg) : mv ∉ encQ := by
  intro hmem
  exact h (List.mem_map.mpr ⟨mv, hmem, rfl⟩)

/-- Migrated `Ed25519_uf_cma`.  The security input is the oracle-trace
    hypothesis `UFCMA scheme ε` with `ε < 1`, together with the explicit
    encoding-faithfulness condition. -/
theorem migrated_Ed25519_uf_cma (s : Ed25519Sig) (_oracle : SignOracle)
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k)
    (ε : ℚ) (h_secure : UFCMA.UFCMA scheme ε) (hε : ε < 1)
    (hfaith : Faithful s scheme) :
    ∀ (queries : List (UFCMA.Msg n)) (mv : UFCMA.Msg n) (sv : UFCMA.Sig m),
      mv ∉ queries →
      (Ed25519ToPQC s).verify (bridgeDecodeMsg mv) (bridgeDecodeSig sv) = false := by
  intro queries mv sv hfresh
  cases hver : (Ed25519ToPQC s).verify (bridgeDecodeMsg mv) (bridgeDecodeSig sv) with
  | false => rfl
  | true =>
      exfalso
      let adv := UFCMA.constForgeryAdversary n m k queries (mv, sv)
      have hle := h_secure.2 (UFCMA.defaultKey k) 0 adv
      have hsv : scheme.verify mv sv = true := by
        rw [hfaith]
        simpa [Ed25519ToPQC] using hver
      have hp : UFCMA.winProb scheme (UFCMA.defaultKey k) adv = 1 := by
        rw [UFCMA.constForgeryAdversary_winProb]
        simp [hsv, hfresh]
      rw [hp] at hle
      linarith

/-- Legacy-shaped corollary on the encoded window, with `SigInRange` supplied
    explicitly.  The migrated capstone yields the original
    `¬ ufCmaWins (Ed25519ToPQC s) oracle adv` conclusion for every adversary
    whose queries, forgery message and forgery signature lie in the encoded
    window.  Outside that window no total injective bridge exists (`Msg n` and
    `Sig m` are finite, `List UInt8` and `Nat` infinite). -/
theorem migrated_Ed25519_uf_cma_legacy (s : Ed25519Sig) (oracle : SignOracle)
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k)
    (ε : ℚ) (h_secure : UFCMA.UFCMA scheme ε) (hε : ε < 1)
    (hfaith : Faithful s scheme) :
    ∀ adv : Adversary,
      RepresentableQueries n adv.queries →
      SigInRange m adv.forgerySig →
      (∃ mv : UFCMA.Msg n, bridgeDecodeMsg mv = adv.forgeryMsg) →
      ¬ ufCmaWins (Ed25519ToPQC s) oracle adv := by
  intro adv hqueries hsig hm
  rcases hqueries with ⟨encQ, hencQ⟩
  have hs : ∃ sv : UFCMA.Sig m, bridgeDecodeSig sv = adv.forgerySig :=
    ⟨bridgeEncodeSig m adv.forgerySig, bridgeDecodeSig_encodeSig m adv.forgerySig hsig⟩
  rcases hs with ⟨sv, hsvEq⟩
  rcases hm with ⟨mv, hmvEq⟩
  intro hwin
  have hfreshDec : bridgeDecodeMsg mv ∉ encQ.map bridgeDecodeMsg := by
    intro hmemb
    apply hwin.2
    rw [← hencQ]
    rw [← hmvEq]
    exact hmemb
  have hfresh : mv ∉ encQ := tape_not_mem_of_decoded_not_mem mv encQ hfreshDec
  have hfalse := migrated_Ed25519_uf_cma s oracle n m k scheme ε h_secure hε hfaith
    encQ mv sv hfresh
  have hwin1 := hwin.1
  rw [← hmvEq, ← hsvEq] at hwin1
  rw [hfalse] at hwin1
  simp at hwin1

/-- The reject-all verifier is excluded: completeness inside `UFCMA scheme ε`
    is incompatible with rejecting every tape.  The legacy vacuity isolated by
    `pqcUnforgeable_forces_reject_all` is therefore not recoverable. -/
theorem migrated_Ed25519_uf_cma_reject_all_excluded
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k) (ε : ℚ)
    (h_secure : UFCMA.UFCMA scheme ε) :
    ∀ (sign : UFCMA.Key k → UFCMA.Msg n → UFCMA.Sig m),
      scheme ≠ UFCMA.rejectAll n m k sign := by
  intro sign heq
  have hc := h_secure.1
  rw [heq] at hc
  exact UFCMA.reject_all_not_complete n m k sign hc

#print axioms migrated_Ed25519_uf_cma
#print axioms migrated_Ed25519_uf_cma_legacy
#print axioms migrated_Ed25519_uf_cma_reject_all_excluded

end LeanFormalization
