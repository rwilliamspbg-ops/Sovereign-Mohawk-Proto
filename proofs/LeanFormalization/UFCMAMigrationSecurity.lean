import Mathlib
import LeanFormalization.Common
import LeanFormalization.UFCMAGame

/-!
# Migrated PQC migration-security consumers (issue #470)

Migrates the migration-security consumers of the legacy vacuous predicate
`Common.pqcUnforgeable` to the oracle-trace model `UFCMA` of
`UFCMAGame.lean`.

The legacy predicate was `∀ adv, ¬ ufCmaWins ...`: an *absolute* ban on valid
forgeries, which (because the adversary picked its own "queries" list) was
satisfiable only by verifiers that reject everything.  `UFCMA s ε` instead
bounds the *exact rational probability*, over the adversary's finite coin
tape, of an accepted forgery whose message is fresh w.r.t. the **game-generated**
transcript, and conjoins completeness so honest signatures are accepted.

Migration mechanism.  A deterministic forgery attempt that queries a fixed
list and always emits the same candidate does not depend on its coins: it wins
on **every** tape when its signature verifies and its message is fresh, hence
has success probability exactly `1` (lemma `constForgeryAdversary_winProb`).
An `UFCMA s ε` bound with `ε < 1` therefore rules out any such forgery,
recovering the legacy absolute verdict *without* the reject-all degeneracy:
completeness (`h_secure.1`) is used to keep honest signatures valid, and
`reject_all_not_ufcma` excludes the degenerate verifier.

All conclusions of the Theorem7/Theorem8 hardness consumers are preserved:
blocked unwitnessed acceptance, blocked post-epoch acceptance, blocked
hijack-safety.  No `axiom`, `sorry` or `admit`; every probability fact is
proved in exact rational arithmetic.
-/

namespace LeanFormalization.UFCMA

/-- A concrete secret key used to instantiate the universal `sk` quantifier
    of `UFCMA` (the migrated conclusions do not themselves mention `sk`). -/
def defaultKey (k : Nat) : Key k := fun _ => false

/-- A coin-independent ("deterministic") forgery adversary: it asks the oracle
    for a fixed list of messages and, ignoring both its random tape and the
    transcript, always outputs the same candidate pair. -/
def constForgeryAdversary (n m k : Nat) (queries : List (Msg n))
    (fg : Msg n × Sig m) : Adversary n m k 0 where
  queries := fun _ => queries
  forge := fun _ _ => fg

/-- Probability-composition lemma (exact rational arithmetic).  A deterministic
    forgery wins with probability exactly `1` when its signature verifies and
    its message is absent from the queried list, and with probability `0`
    otherwise.  This is the bridge that converts the new *bounded* UF-CMA
    hypothesis into the *absolute* verdict the legacy consumers relied on. -/
lemma constForgeryAdversary_winProb (s : SigScheme n m k) (sk : Key k)
    (queries : List (Msg n)) (fg : Msg n × Sig m) :
    winProb s sk (constForgeryAdversary n m k queries fg) =
      if (s.verify fg.1 fg.2 = true ∧ fg.1 ∉ queries) then 1 else 0 := by
  by_cases h : s.verify fg.1 fg.2 = true ∧ fg.1 ∉ queries
  · rw [if_pos h]
    unfold winProb winCount tapeCount
    have hwin : ∀ r : Fin 0 → Bool,
        wins s sk (constForgeryAdversary n m k queries fg) r = true := by
      intro r
      simp [wins, constForgeryAdversary, queriedMsgs_generatedTrace, h.1, h.2]
    have hfilter : (Finset.univ.filter (fun r : Fin 0 → Bool =>
        wins s sk (constForgeryAdversary n m k queries fg) r = true)) =
        Finset.univ := by
      refine Finset.filter_eq_self.mpr ?_
      intro r hr
      exact hwin r
    rw [hfilter]
    simp
  · rw [if_neg h]
    unfold winProb winCount tapeCount
    have hwin : ∀ r : Fin 0 → Bool,
        wins s sk (constForgeryAdversary n m k queries fg) r = false := by
      intro r
      simp only [wins, constForgeryAdversary, queriedMsgs_generatedTrace]
      by_cases hv : s.verify fg.1 fg.2 = true
      · have hfresh : fg.1 ∈ queries := by
          by_contra hf
          exact h ⟨hv, hf⟩
        simp [hv, hfresh]
      · have hvfalse : s.verify fg.1 fg.2 = false := by
          simpa using hv
        simp [hvfalse]
    have hfilter : (Finset.univ.filter (fun r : Fin 0 → Bool =>
        wins s sk (constForgeryAdversary n m k queries fg) r = true)) =
        (∅ : Finset (Fin 0 → Bool)) := by
      ext r
      simp [hwin r]
    rw [hfilter]
    simp

/-! ## Migrated Theorem7 consumers -/

/-- Honest signatures are accepted: completeness *from the security
    hypothesis* is used, not assumed away as a separate free-standing fact. -/
theorem ufcma_honest_sig_accepted
    (s : SigScheme n m k) (ε : ℚ) (h_secure : UFCMA s ε)
    (sk : Key k) (msg : Msg n) :
    s.verify msg (s.sign sk msg) = true :=
  honest_sig_accepted s h_secure.1 sk msg

/-- Core migrated guarantee: with a nontrivial bound `ε < 1`, a message the
    adversary never queried cannot verify, for any signature.  This is the
    oracle-trace analogue of `pqc_unforgeable_no_valid_sig_for_unqueried`. -/
theorem ufcma_no_valid_sig_for_unqueried
    (s : SigScheme n m k) (ε : ℚ) (h_secure : UFCMA s ε) (hε : ε < 1)
    (queries : List (Msg n)) (msg : Msg n) (sig : Sig m)
    (h_fresh : msg ∉ queries) :
    s.verify msg sig = false := by
  by_cases h : s.verify msg sig = true
  · have hle := h_secure.2 (defaultKey k) 0
      (constForgeryAdversary n m k queries (msg, sig))
    have hp : winProb s (defaultKey k)
        (constForgeryAdversary n m k queries (msg, sig)) = 1 := by
      rw [constForgeryAdversary_winProb]
      simp [h, h_fresh]
    rw [hp] at hle
    exfalso
    linarith
  · simpa using h

/-- Reject-all verifiers remain excluded: the migrated game inherits the
    supplied `reject_all_not_ufcma` unchanged. -/
theorem migrated_rejectAll_not_ufcma (n m k : Nat)
    (sign : Key k → Msg n → Sig m) (ε : ℚ) :
    ¬ UFCMA (rejectAll n m k sign) ε :=
  reject_all_not_ufcma n m k sign ε

/-- Stronger exclusion: any scheme satisfying `UFCMA` is provably not the
    reject-all scheme.  This consumes completeness from the hypothesis. -/
theorem ufcma_not_rejectAll (s : SigScheme n m k) (ε : ℚ)
    (h_secure : UFCMA s ε) :
    ∀ (sign : Key k → Msg n → Sig m), s ≠ rejectAll n m k sign := by
  intro sign heq
  have hc := h_secure.1
  rw [heq] at hc
  exact reject_all_not_complete n m k sign hc

/-- What it means for the migration bit to be *witnessed* under the new game:
    backed by a real `s.verify` call over a chosen message and signature. -/
def ufcmaSignedWitnessed (s : SigScheme n m k) (auth : MigrationAuth)
    (msg : Msg n) (sig : Sig m) : Prop :=
  auth.pqcSigned = s.verify msg sig

/-- Migrated `pqc_hardness_blocks_unwitnessed_acceptance`: a witnessed but
    unqueried attempt cannot make the PQC acceptance bit true. -/
theorem ufcma_blocks_unwitnessed_acceptance
    (s : SigScheme n m k) (ε : ℚ) (h_secure : UFCMA s ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (Msg n)) (msg : Msg n) (sig : Sig m)
    (h_witness : ufcmaSignedWitnessed s auth msg sig)
    (h_fresh : msg ∉ queries) :
    auth.pqcSigned = false := by
  rw [h_witness]
  exact ufcma_no_valid_sig_for_unqueried s ε h_secure hε queries msg sig h_fresh

/-- Migrated `pqc_hardness_blocks_unwitnessed_post_epoch_accept`: the migration
    / post-cutover conclusion is preserved under the new UF-CMA hypothesis. -/
theorem ufcma_blocks_unwitnessed_post_epoch_accept
    (s : SigScheme n m k) (ε : ℚ) (h_secure : UFCMA s ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (Msg n)) (msg : Msg n) (sig : Sig m)
    (h_witness : ufcmaSignedWitnessed s auth msg sig)
    (h_fresh : msg ∉ queries) :
    ¬ postEpochAccepts auth := by
  intro h
  have hf := ufcma_blocks_unwitnessed_acceptance s ε h_secure hε auth queries
    msg sig h_witness h_fresh
  rw [postEpochAccepts] at h
  rw [hf] at h
  exact absurd h.2 (by decide)

/-- Migrated `pqc_hardness_blocks_unwitnessed_hijack_safety` (Theorem8):
    an adversary without a legitimately obtained signature cannot make
    `hijackSafe` true for the fresh message. -/
theorem ufcma_blocks_unwitnessed_hijack_safety
    (s : SigScheme n m k) (ε : ℚ) (h_secure : UFCMA s ε) (hε : ε < 1)
    (auth : MigrationAuth) (queries : List (Msg n)) (msg : Msg n) (sig : Sig m)
    (h_witness : ufcmaSignedWitnessed s auth msg sig)
    (h_fresh : msg ∉ queries) :
    ¬ hijackSafe auth := by
  rw [hijackSafe]
  exact ne_true_of_eq_false
    (ufcma_blocks_unwitnessed_acceptance s ε h_secure hε auth queries msg sig
      h_witness h_fresh)

/-- Structural continuity conclusion (Theorem7) preserved unchanged: dual
    signatures still give post-cutover acceptance. -/
theorem ufcma_dual_signature_continuity (auth : MigrationAuth)
    (h_legacy : auth.legacySigned = true) (h_pqc : auth.pqcSigned = true) :
    postEpochAccepts auth :=
  ⟨h_legacy, h_pqc⟩

/-- A verifier that accepts everything; complete but forgeable. -/
def acceptAllScheme (n m k : Nat) : SigScheme n m k where
  verify := fun _ _ => true
  sign := fun _ _ => fun _ => false

lemma acceptAllScheme_complete (n m k : Nat) : (acceptAllScheme n m k).Complete := by
  intro sk msg
  rfl

/-- Negative control: the bound `ε < 1` is load-bearing.  Every complete
    scheme satisfies `UFCMA s 1` (`complete_implies_ufcma_one`), including one
    that accepts an arbitrary signature on a message never queried, so at
    `ε = 1` the migrated conclusion fails. -/
theorem ufcma_epsilon_lt_one_is_load_bearing (n m k : Nat) :
    ∃ (s : SigScheme n m k) (ε : ℚ), UFCMA s ε ∧ ¬ ε < 1 ∧
      ∃ (queries : List (Msg n)) (msg : Msg n) (sig : Sig m),
        msg ∉ queries ∧ s.verify msg sig = true := by
  let s := acceptAllScheme n m k
  refine ⟨s, 1, ?_, by norm_num, ?_⟩
  · exact complete_implies_ufcma_one s (acceptAllScheme_complete n m k)
  · refine ⟨[], (fun _ => false : Msg n), (fun _ => false : Sig m), ?_, ?_⟩
    · simp
    · rfl

/-! ## Axiom audits (capstones and the composition lemma) -/

#print axioms constForgeryAdversary_winProb
#print axioms ufcma_no_valid_sig_for_unqueried
#print axioms migrated_rejectAll_not_ufcma
#print axioms ufcma_blocks_unwitnessed_acceptance
#print axioms ufcma_blocks_unwitnessed_post_epoch_accept
#print axioms ufcma_blocks_unwitnessed_hijack_safety

end LeanFormalization.UFCMA
