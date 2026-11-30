import Mathlib
import LeanFormalization.Common
import LeanFormalization.Ed25519
import LeanFormalization.TheoremUF_CMA_Ed25519
import LeanFormalization.UFCMAGame
import LeanFormalization.UFCMAMigrationSecurity

/-!
# In-place migration C: `Ed25519_uf_cma` -> oracle-trace UFCMA with a bit-tape bridge

The legacy `Ed25519_uf_cma` took as its only security input the *absolute*
predicate `∀ adv, ¬ ufCmaWins (Ed25519ToPQC s) oracle adv` (definitionally
`pqcUnforgeable`) and returned that same predicate.  That predicate is known
to force a reject-all verifier (`pqcUnforgeable_forces_reject_all`), which is
exactly the degeneracy the oracle-trace model `UFCMA` removes
(`reject_all_not_ufcma`).

Migration blocker and its resolution.  `Ed25519ToPQC s` is **Nat-keyed**:
`verify : List UInt8 -> Nat -> Bool`, implemented by `ed25519VerifyBytes`.
`UFCMA.SigScheme` is **bit-tape keyed**: `Msg n = Fin n -> Bool` and
`Sig m = Fin m -> Bool`.  A *total* injective bridge is impossible: `Msg n`
and `Sig m` have `2^n` and `2^m` elements, while `List UInt8` and `Nat` are
infinite, so no map from the finite bit tapes can be surjective onto all
legacy messages/signatures.  We therefore prove the closest sound variant:

* an injective binary decode `bridgeDecodeSig : Sig m -> Nat` via `Nat.ofBits`,
  with a left inverse on signatures `< 2^m` (`Nat.ofBits_testBit`);
* an injective message decode `bridgeDecodeMsg : Msg n -> List UInt8` via
  `List.ofFn_inj`;
* a *faithfulness* hypothesis tying an abstract `UFCMA.SigScheme`'s verifier to
  `ed25519VerifyBytes` on the encoded window.  No concrete signer is asserted:
  completeness is supplied as part of `UFCMA scheme ε`, so the security
  hypothesis is not replaced by a stub that would make it vacuous;
* a migrated `Ed25519_uf_cma` concluding that an unqueried (in the oracle-trace
  sense) message has no valid signature, plus a legacy-shaped corollary for
  adversaries whose queries/messages/signatures all lie in the encoded window;
* the reject-all verifier is excluded for the migrated theorem, inheriting
  `UFCMA.reject_all_not_complete`.

No `axiom`, `sorry` or `admit`; probabilities are exact rational arithmetic.
-/

namespace LeanFormalization.Ed25519BridgeC

/-- Decode an `m`-bit signature tape as a little-endian natural. -/
def bridgeDecodeSig {m : Nat} (sv : UFCMA.Sig m) : Nat :=
  Nat.ofBits sv

/-- Encode a natural as an `m`-bit signature tape (low `m` bits). -/
def bridgeEncodeSig (m : Nat) (n : Nat) : UFCMA.Sig m :=
  fun i => n.testBit (i : Nat)

/-- `bridgeDecodeSig` is injective: binary representation is unique. -/
lemma bridgeDecodeSig_injective (m : Nat) :
    Function.Injective (bridgeDecodeSig (m := m)) := by
  intro v w h
  funext i
  have hi := congrArg (fun t : Nat => t.testBit (i : Nat)) h
  simpa [bridgeDecodeSig, Nat.testBit_ofBits] using hi

/-- `bridgeEncodeSig` is a left inverse of `bridgeDecodeSig` below `2^m`. -/
lemma bridgeDecodeSig_encodeSig (m n : Nat) (hn : n < 2 ^ m) :
    bridgeDecodeSig (bridgeEncodeSig m n) = n := by
  unfold bridgeDecodeSig bridgeEncodeSig
  rw [Nat.ofBits_testBit]
  exact Nat.mod_eq_of_lt hn

/-- Decode a message tape as a byte list (each bit becomes 0/1). -/
def bridgeDecodeMsg {n : Nat} (mv : UFCMA.Msg n) : List UInt8 :=
  List.ofFn (fun i : Fin n => if mv i then (1 : UInt8) else 0)

/-- `bridgeDecodeMsg` is injective: `List.ofFn` is injective and so is the
    bool-to-byte embedding. -/
lemma bridgeDecodeMsg_injective (n : Nat) :
    Function.Injective (bridgeDecodeMsg (n := n)) := by
  intro v w h
  have hfun : (fun i : Fin n => if v i then (1 : UInt8) else 0) =
      (fun i : Fin n => if w i then (1 : UInt8) else 0) := by
    exact List.ofFn_inj.mp h
  funext i
  have hi := congrFun hfun i
  cases hv : v i <;> cases hw : w i <;> simp [hv, hw] at hi ⊢

/-- The window of legacy messages representable by an `n`-bit tape. -/
def MsgInRange (n : Nat) (msg : List UInt8) : Prop :=
  ∃ mv : UFCMA.Msg n, bridgeDecodeMsg mv = msg

/-- The window of legacy signatures representable by an `m`-bit tape. -/
def SigInRange (m : Nat) (sig : Nat) : Prop := sig < 2 ^ m

/-- A legacy query list is representable iff it is the decode-image of a bit-tape
    query list.  This is the exact condition needed to transport oracle-trace
    freshness. -/
def RepresentableQueries (n : Nat) (queries : List (List UInt8)) : Prop :=
  ∃ encQ : List (UFCMA.Msg n), encQ.map bridgeDecodeMsg = queries

/-- Pointwise representability implies `RepresentableQueries` (classical
    choice of one tape per query). -/
noncomputable def bridgePickMsg (n : Nat) (q : List UInt8) : UFCMA.Msg n := by
  classical
  exact if h : MsgInRange n q then Classical.choose h else (fun _ => false)

lemma bridgePickMsg_spec (n : Nat) (q : List UInt8) (h : MsgInRange n q) :
    bridgeDecodeMsg (bridgePickMsg n q) = q := by
  unfold bridgePickMsg
  rw [dif_pos h]
  exact Classical.choose_spec h

lemma representableQueries_of_forall (n : Nat) (queries : List (List UInt8))
    (h : ∀ q ∈ queries, MsgInRange n q) : RepresentableQueries n queries := by
  classical
  refine ⟨queries.map (bridgePickMsg n), ?_⟩
  induction queries with
  | nil => rfl
  | cons q qs ih =>
      simp only [List.map_cons]
      rw [bridgePickMsg_spec n q (h q (by simp))]
      rw [ih (fun q' hq' => h q' (by simp [hq']))]

/-- Faithfulness: the bit-tape scheme's public verifier agrees with the genuine
    Ed25519 verifier on the whole encoded window.  This is the precise bridge
    assumption; it is an explicit hypothesis, not a global axiom. -/
def Faithful (s : Ed25519Sig) {n m k : Nat} (scheme : UFCMA.SigScheme n m k) : Prop :=
  ∀ (mv : UFCMA.Msg n) (sv : UFCMA.Sig m),
    scheme.verify mv sv = ed25519VerifyBytes (bridgeDecodeSig sv) s.pk (bridgeDecodeMsg mv)

/-- Freshness transport: if a legacy message is absent from a representable
    query list, its tape is absent from the corresponding tape list. -/
lemma tape_not_mem_of_decoded_not_mem {n : Nat} (mv : UFCMA.Msg n)
    (encQ : List (UFCMA.Msg n))
    (h : bridgeDecodeMsg mv ∉ encQ.map bridgeDecodeMsg) : mv ∉ encQ := by
  intro hmem
  exact h (List.mem_map.mpr ⟨mv, hmem, rfl⟩)

/-! ## Migrated capstone -/

/-- Migrated `Ed25519_uf_cma`.  The security input is now the oracle-trace
    hypothesis `UFCMA scheme ε` with a nontrivial bound `ε < 1`, together with
    the encoding-faithfulness condition.  The original unforgeability
    conclusion is preserved on the encoded window: a message absent from the
    game-generated query trace has no valid signature. -/
theorem Ed25519_uf_cma (s : Ed25519Sig) (_oracle : SignOracle)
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

/-- Legacy-shaped corollary, preserving the original theorem's conclusion
    `¬ ufCmaWins (Ed25519ToPQC s) oracle adv`, for every adversary whose
    forgery message/signature and query list lie in the encoded window.
    Outside that window a bit-tape scheme cannot speak, because the window is
    finite and the legacy domains are infinite -- this is the stated blocker. -/
theorem Ed25519_uf_cma_legacy (s : Ed25519Sig) (oracle : SignOracle)
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k)
    (ε : ℚ) (h_secure : UFCMA.UFCMA scheme ε) (hε : ε < 1)
    (hfaith : Faithful s scheme) :
    ∀ adv : Adversary,
      RepresentableQueries n adv.queries →
      (∃ sv : UFCMA.Sig m, bridgeDecodeSig sv = adv.forgerySig) →
      (∃ mv : UFCMA.Msg n, bridgeDecodeMsg mv = adv.forgeryMsg) →
      ¬ ufCmaWins (Ed25519ToPQC s) oracle adv := by
  intro adv hqueries hs hm
  rcases hqueries with ⟨encQ, hencQ⟩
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
  have hfalse := Ed25519_uf_cma s oracle n m k scheme ε h_secure hε hfaith
    encQ mv sv hfresh
  have hwin1 := hwin.1
  rw [← hmvEq, ← hsvEq] at hwin1
  rw [hfalse] at hwin1
  simp at hwin1

/-- The literal original conclusion, recovered on the encoded window: if every
    legacy adversary's queries, forgery message and forgery signature are
    representable by the bit tapes, the migrated theorem yields
    `pqcUnforgeable (Ed25519ToPQC s) oracle` unchanged.  Outside that window
    the conclusion is not derivable -- `List UInt8` and `Nat` are infinite while
    `Msg n` and `Sig m` are finite, so no total injective bridge exists. -/
theorem Ed25519_uf_cma_pqcUnforgeable (s : Ed25519Sig) (oracle : SignOracle)
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k)
    (ε : ℚ) (h_secure : UFCMA.UFCMA scheme ε) (hε : ε < 1)
    (hfaith : Faithful s scheme)
    (hall : ∀ adv : Adversary,
      RepresentableQueries n adv.queries ∧ MsgInRange n adv.forgeryMsg ∧
        SigInRange m adv.forgerySig) :
    pqcUnforgeable (Ed25519ToPQC s) oracle := by
  intro adv
  rcases hall adv with ⟨hq, hmsg, hsig⟩
  rcases hmsg with ⟨mv, hmv⟩
  refine Ed25519_uf_cma_legacy s oracle n m k scheme ε h_secure hε hfaith
    adv hq ⟨bridgeEncodeSig m adv.forgerySig,
      bridgeDecodeSig_encodeSig m adv.forgerySig hsig⟩ ⟨mv, hmv⟩

/-- The reject-all verifier is excluded for the migrated theorem: completeness
    inside `UFCMA scheme ε` is incompatible with rejecting every tape. -/
theorem Ed25519_uf_cma_reject_all_excluded
    (n m k : Nat) (scheme : UFCMA.SigScheme n m k) (ε : ℚ)
    (h_secure : UFCMA.UFCMA scheme ε) :
    ∀ (sign : UFCMA.Key k → UFCMA.Msg n → UFCMA.Sig m),
      scheme ≠ UFCMA.rejectAll n m k sign := by
  intro sign heq
  have hc := h_secure.1
  rw [heq] at hc
  exact UFCMA.reject_all_not_complete n m k sign hc

/-- A faithful reject-all scheme would force the genuine Ed25519 verifier to
    reject on the whole encoded window -- the legacy vacuity, now isolated as
    the degenerate case the migrated theorem rules out. -/
lemma faithful_rejectAll_forces_reject (s : Ed25519Sig)
    (n m k : Nat) (sign : UFCMA.Key k → UFCMA.Msg n → UFCMA.Sig m)
    (hfaith : Faithful s (UFCMA.rejectAll n m k sign)) :
    ∀ (mv : UFCMA.Msg n) (sv : UFCMA.Sig m),
      ed25519VerifyBytes (bridgeDecodeSig sv) s.pk (bridgeDecodeMsg mv) = false := by
  intro mv sv
  rw [← hfaith mv sv]
  rfl

/-! ## Axiom audits -/

#print axioms bridgeDecodeSig_injective
#print axioms bridgeDecodeMsg_injective
#print axioms Ed25519_uf_cma
#print axioms Ed25519_uf_cma_legacy
#print axioms Ed25519_uf_cma_pqcUnforgeable
#print axioms Ed25519_uf_cma_reject_all_excluded
#print axioms faithful_rejectAll_forces_reject

end LeanFormalization.Ed25519BridgeC
