/-
Migrated Ed25519 capstone chain (issue #469)

The legacy theorems in `Ed25519UF_CMASecurity.lean` remain; these are the
migrated versions citing `CanonicalGroupLaws` and bounded hardness.
-/
import Mathlib
import LeanFormalization.CanonicalGroupLaws
import LeanFormalization.CanonicalGroupLawMigration
import LeanFormalization.Ed25519UF_CMASecurity
import LeanFormalization.SchnorrUF_CMAWithOracle
import LeanFormalization.ProbabilityBoundedDLHardness
import Refinement.DLP

namespace LeanFormalization
namespace CanonicalCapstone

open Finset

set_option maxRecDepth 100000

variable {k : ℕ}

/- 
## Explicit bridge hypotheses

Every theorem below takes the same three explicit arguments used by the already
merged `LeanFormalization.CanonicalGroupLawMigration`:
  (instG : AddCommGroup AffinePoint)          -- no global instance is fabricated
  (hadd  : ∀ P Q, P + Q = affineAdd P Q)      -- ties that + to the curve addition
  (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
plus canonical-range bounds on every exponent fed to the bundle.  `ZMod.val_lt`
supplies the bounds on challenges for free.
--------------------------------------------------------------------------------/

/-- Migrated `schnorrAccept_at`.  The three explicit bridge arguments and the
    canonical bounds `ha, hr, hs` replace the old `Ed25519GroupLaws` argument.
    The bound on `c.val` is automatic (`ZMod.val_lt`). -/
theorem migrated_schnorrAccept_at
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (a r s : Nat) (ha : a < dlL) (hr : r < dlL) (hs : s < dlL) (c : ZMod dlL) :
    schnorrAccept dlL ((a % dlL : Nat) : ZMod dlL) c ((r % dlL : Nat) : ZMod dlL)
      ((s % dlL : Nat) : ZMod dlL) ↔
      ed25519Accept affineBase a r s c.val := by
  rw [CanonicalGroupLawMigration.ed25519Accept_iff_schnorrAccept instG hadd hlaws
        a r s c.val ha hr hs (ZMod.val_lt c)]
  have hc : ((c.val % dlL : Nat) : ZMod dlL) = c := by simp
  rw [hc]

/-- A curve-level UF-CMA adversary whose nonce exponent is canonical.  The
    `hnonce` field is the old nonce pin; `hnonce_canon` is the extra canonical
    bound the migrated transfer needs at every prefix. -/
structure Ed25519UFCMAAdversaryC k where
  exponent : UFCMAAdversary dlL k
  nonceExponent : ZMod dlL → SigningTranscript dlL k → Nat
  hnonce : ∀ (pk : ZMod dlL) (tape : ZMod dlL) (sigs : SigningTranscript dlL k),
    exponent.noncePoint pk tape sigs = ((nonceExponent tape sigs % dlL : Nat) : ZMod dlL)
  hnonce_canon : ∀ (tape : ZMod dlL) (sigs : SigningTranscript dlL k),
    nonceExponent tape sigs < dlL

/-- Curve-level forgery with canonical exponents: the response `S` carries its
    own `[0, L)` bound, so the migrated transfer applies pointwise.  The public
    key bound `ha` is an explicit argument of the equivalence theorem. -/
def ed25519ForgesC (adv : Ed25519UFCMAAdversaryC k) (a : Nat)
    (tape : ZMod dlL) (sigs : SigningTranscript dlL k) (c : ZMod dlL) : Prop :=
  ∃ S : Nat, S < dlL ∧
    adv.exponent.respond ((a % dlL : Nat) : ZMod dlL) tape sigs c =
      some ((S % dlL : Nat) : ZMod dlL) ∧
    ed25519Accept affineBase a (adv.nonceExponent tape sigs) S c.val ∧
    ∀ i, (sigs i).message ≠ adv.exponent.message ((a % dlL : Nat) : ZMod dlL) tape sigs

/-- Migrated `ed25519Forges_iff_ufcmaForges`.  Pointwise equivalence of the
    canonical curve-level forgery condition and the exponent-level one. -/
theorem migrated_ed25519Forges_iff_ufcmaForges
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (tape : ZMod dlL) (sigs : SigningTranscript dlL k) (c : ZMod dlL) :
    ed25519ForgesC adv a tape sigs c ↔
      ufcmaForges dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) tape sigs c := by
  unfold ed25519ForgesC ufcmaForges
  constructor
  · rintro ⟨S, hS, hs, haccept, hfresh⟩
    refine ⟨((S % dlL : Nat) : ZMod dlL), hs, ?_, hfresh⟩
    rw [adv.hnonce ((a % dlL : Nat) : ZMod dlL) tape sigs]
    exact (migrated_schnorrAccept_at instG hadd hlaws hp a
      (adv.nonceExponent tape sigs) S ha (adv.hnonce_canon tape sigs) hS c).mpr haccept
  · rintro ⟨s, hs, haccept, hfresh⟩
    refine ⟨s.val, ZMod.val_lt s, ?_, ?_, hfresh⟩
    · have hconv : ((s.val % dlL : Nat) : ZMod dlL) = s := by simp
      rw [hconv]
      exact hs
    · refine (migrated_schnorrAccept_at instG hadd hlaws hp a
        (adv.nonceExponent tape sigs) s.val ha (adv.hnonce_canon tape sigs)
        (ZMod.val_lt s) c).mp ?_
      unfold schnorrAccept at haccept ⊢
      rw [adv.hnonce ((a % dlL : Nat) : ZMod dlL) tape sigs] at haccept
      rw [show ((s.val % dlL : Nat) : ZMod dlL) = s from by simp]
      exact haccept

/-- The challenges making a fixed canonical curve-level prefix forge. -/
noncomputable def ed25519AcceptingChallengesC (adv : Ed25519UFCMAAdversaryC k)
    (a : Nat) (tape : ZMod dlL) (sigs : SigningTranscript dlL k) :
    Finset (ZMod dlL) := by
  classical
  exact Finset.univ.filter (fun c => ed25519ForgesC adv a tape sigs c)

/-- The canonical curve-level UF-CMA success probability. -/
noncomputable def ed25519SuccessProbabilityC (adv : Ed25519UFCMAAdversaryC k)
    (a : Nat) : ℚ :=
  (∑ p ∈ (Finset.univ : Finset (UFCMAPrefix dlL k)),
      (ed25519AcceptingChallengesC adv a p.1 p.2).card) /
    ((Fintype.card (UFCMAPrefix dlL k) : ℚ) * (Fintype.card (ZMod dlL) : ℚ))

/-- Migrated `ed25519SuccessProbability_eq`: equality holds because the
    acceptance sets correspond pointwise. -/
theorem migrated_ed25519SuccessProbability_eq
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL) :
    ed25519SuccessProbabilityC adv a =
      ufcmaSuccessProbability dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) := by
  have hset : ∀ p : UFCMAPrefix dlL k,
      ed25519AcceptingChallengesC adv a p.1 p.2 =
        ufcmaAcceptingChallenges dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) p.1 p.2 := by
    intro p
    classical
    ext c
    change c ∈ Finset.univ.filter (fun c => ed25519ForgesC adv a p.1 p.2 c) ↔
      c ∈ Finset.univ.filter
        (fun c => ufcmaForges dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) p.1 p.2 c)
    simp only [Finset.mem_filter, Finset.mem_univ, true_and]
    exact migrated_ed25519Forges_iff_ufcmaForges instG hadd hlaws hp adv a ha p.1 p.2 c
  unfold ed25519SuccessProbabilityC ufcmaSuccessProbability
  rw [Finset.sum_congr rfl (fun p _ => by rw [hset p])]

/- 
## Per-key bounded hardness for the UF-CMA reduction

The legacy capstone cites the unsatisfiable `SchnorrDLHard`.  Here it is
replaced by the *per-key* probability-bounded model from
`LeanFormalization.SchnorrHardnessMigration`: for every prefix the DLP solver
derived from the induced Schnorr adversary obeys a bound `ε < 1` on that key.
The forking algebra is the repo's already-proved `ufcma_*` layer.
--------------------------------------------------------------------------------/

/-- UF-CMA security under per-key bounded hardness.  This is the UF-CMA
    analogue of `successProbability_le_forking_plus_hardness_at`; the proof is
    the same second-moment/forking argument, with the final universal-hardness
    application replaced by a contradiction against the per-key bound. -/
theorem ufcma_security_of_prefix_hard (q : ℕ) [Fact (Nat.Prime q)] (k t : ℕ)
    (adv : UFCMAAdversary q k) (pk : ZMod q) (ε : ℚ) (hε : ε < 1)
    (hHard : ∀ (tape : ZMod q) (sigs : SigningTranscript q k),
      DLPHardBoundAt q t ε
        (dlogSolverOfForger q t (ufcmaInducedAdversary q k adv tape sigs)) ⟨pk⟩) :
    ufcmaSuccessProbability q k adv pk ≤ 1 / (Fintype.card (ZMod q) : ℚ) + ε := by
  classical
  by_contra hgt
  rw [not_le] at hgt
  have hN : (0 : ℚ) < (Fintype.card (ZMod q) : ℚ) := by
    have := card_zmod_pos q; exact_mod_cast this
  have hTpos : (0 : ℚ) < (Fintype.card (RandomTape t) : ℚ) := by
    have hpos : 0 < Fintype.card (RandomTape t) :=
      Fintype.card_pos_iff.mpr ⟨(fun _ => false : RandomTape t)⟩
    exact_mod_cast hpos
  let sigs0 : SigningTranscript q k := fun _ => (0, 0, 0)
  have hprob_nonneg : 0 ≤ dlpSuccessProbAt q t
      (dlogSolverOfForger q t (ufcmaInducedAdversary q k adv 0 sigs0)) ⟨pk⟩ := by
    unfold dlpSuccessProbAt dlpSuccessCountAt
    exact div_nonneg (by positivity) hTpos.le
  have hHard0 := hHard 0 sigs0
  unfold DLPHardBoundAt at hHard0
  have hε0 : 0 ≤ ε := by linarith
  have heps : 0 < ufcmaSuccessProbability q k adv pk := by
    have hinv : (0 : ℚ) < 1 / (Fintype.card (ZMod q) : ℚ) := by positivity
    linarith
  have hquad : 0 < ufcmaSuccessProbability q k adv pk ^ 2 -
      ufcmaSuccessProbability q k adv pk / (Fintype.card (ZMod q) : ℚ) := by
    have h1 : (0 : ℚ) < ufcmaSuccessProbability q k adv pk - 1 / (Fintype.card (ZMod q) : ℚ) := by
      linarith
    have h2 : ufcmaSuccessProbability q k adv pk ^ 2 -
        ufcmaSuccessProbability q k adv pk / (Fintype.card (ZMod q) : ℚ) =
        ufcmaSuccessProbability q k adv pk *
          (ufcmaSuccessProbability q k adv pk - 1 / (Fintype.card (ZMod q) : ℚ)) := by
      field_simp
    rw [h2]
    exact mul_pos heps h1
  have hge := ufcma_forkProbability_ge q k adv pk
  have hfork : 0 < ufcmaForkProbability q k adv pk := by linarith
  have hden : (0 : ℚ) < (Fintype.card (UFCMAPrefix q k) : ℚ) * (Fintype.card (ZMod q) : ℚ) ^ 2 := by
    have := card_zmod_pos q
    have hpre : 0 < Fintype.card (UFCMAPrefix q k) := by
      rw [← Finset.card_univ]
      exact Finset.card_pos.mpr (Finset.univ_nonempty (α := UFCMAPrefix q k))
    positivity
  have hnum : 0 < (∑ p ∈ (Finset.univ : Finset (UFCMAPrefix q k)),
      (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
      ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1)) := by
    have hpos : (0 : ℚ) < (↑(∑ p ∈ (Finset.univ : Finset (UFCMAPrefix q k)),
      (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
        ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1)) : ℚ) := by
      have hx : (↑(∑ p ∈ (Finset.univ : Finset (UFCMAPrefix q k)),
      (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
          ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1)) : ℚ) =
          (↑(∑ p ∈ (Finset.univ : Finset (UFCMAPrefix q k)),
      (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
            ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1)) : ℚ) /
            ((Fintype.card (UFCMAPrefix q k) : ℚ) * (Fintype.card (ZMod q) : ℚ) ^ 2) *
            ((Fintype.card (UFCMAPrefix q k) : ℚ) * (Fintype.card (ZMod q) : ℚ) ^ 2) := by
        field_simp
      rw [hx]
      exact mul_pos hfork hden
    exact_mod_cast hpos
  have hpref : ∃ p : UFCMAPrefix q k,
      0 < (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
        ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1) := by
    by_contra hcon
    have hnot : ∀ p : UFCMAPrefix q k, ¬ 0 < (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
        ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1) := fun p hp => hcon ⟨p, hp⟩
    have hzero : (∑ p ∈ (Finset.univ : Finset (UFCMAPrefix q k)),
      (ufcmaAcceptingChallenges q k adv pk p.1 p.2).card *
        ((ufcmaAcceptingChallenges q k adv pk p.1 p.2).card - 1)) = 0 := by
      exact Finset.sum_eq_zero (fun t _ => by have := hnot t; omega)
    omega
  obtain ⟨p, hp⟩ := hpref
  obtain ⟨tape, sigs⟩ := p
  have hk2 : 2 ≤ (ufcmaAcceptingChallenges q k adv pk tape sigs).card := by
    rcases Nat.eq_zero_or_pos (ufcmaAcceptingChallenges q k adv pk tape sigs).card with h0 | hpos
    · rw [h0] at hp; simp at hp
    · have hz : (0 : ℤ) < ((ufcmaAcceptingChallenges q k adv pk tape sigs).card : ℤ) *
        (((ufcmaAcceptingChallenges q k adv pk tape sigs).card : ℤ) - 1) := by
        have hcast : (((ufcmaAcceptingChallenges q k adv pk tape sigs).card *
            ((ufcmaAcceptingChallenges q k adv pk tape sigs).card - 1) : ℕ) : ℤ) =
            ((ufcmaAcceptingChallenges q k adv pk tape sigs).card : ℤ) *
              (((ufcmaAcceptingChallenges q k adv pk tape sigs).card : ℤ) - 1) := by
          rw [Nat.mul_sub, mul_one]
          have hle : (ufcmaAcceptingChallenges q k adv pk tape sigs).card ≤
              (ufcmaAcceptingChallenges q k adv pk tape sigs).card *
                (ufcmaAcceptingChallenges q k adv pk tape sigs).card := by nlinarith
          rw [Nat.cast_sub hle]
          push_cast
          ring
        rw [← hcast]
        exact_mod_cast hp
      nlinarith
  have hmem : ∃ a : ZMod q, a ∈ ufcmaAcceptingChallenges q k adv pk tape sigs := by
    by_contra hcon
    have hempty : ufcmaAcceptingChallenges q k adv pk tape sigs = ∅ :=
      Finset.eq_empty_iff_forall_notMem.mpr (fun x hx => hcon ⟨x, hx⟩)
    rw [hempty, Finset.card_empty] at hk2
    omega
  obtain ⟨a, ha⟩ := hmem
  have hcard_erase : 1 ≤ ((ufcmaAcceptingChallenges q k adv pk tape sigs).erase a).card := by
    rw [Finset.card_erase_of_mem ha]
    omega
  have hmem' : ∃ b : ZMod q, b ∈ (ufcmaAcceptingChallenges q k adv pk tape sigs).erase a := by
    by_contra hcon
    have hempty : (ufcmaAcceptingChallenges q k adv pk tape sigs).erase a = ∅ :=
      Finset.eq_empty_iff_forall_notMem.mpr (fun x hx => hcon ⟨x, hx⟩)
    rw [hempty, Finset.card_empty] at hcard_erase
    omega
  obtain ⟨b, hb⟩ := hmem'
  have hEX : Extracts q (ufcmaInducedAdversary q k adv tape sigs) pk :=
    ufcma_fork_extraction q k adv pk tape sigs a b ha (Finset.mem_erase.mp hb).2
      (by
        intro hab
        rw [hab] at hb
        exact (Finset.mem_erase.mp hb).1 rfl)
  have hH := hHard tape sigs
  unfold DLPHardBoundAt at hH
  have hp1 : dlpSuccessProbAt q t
      (dlogSolverOfForger q t (ufcmaInducedAdversary q k adv tape sigs)) ⟨pk⟩ = 1 :=
    dlpSuccessProbAt_forger_eq_one_of_extracts q t
      (ufcmaInducedAdversary q k adv tape sigs) ⟨pk⟩ hEX
  rw [hp1] at hH
  linarith

/-- Migrated `ed25519_ufcma_security`: canonical success probability bounded by
    the forking threshold plus the per-key hardness parameter. -/
theorem migrated_ed25519_ufcma_security
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (t : ℕ) (adv : Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (ε : ℚ) (hε : ε < 1)
    (hHard : ∀ (tape : ZMod dlL) (sigs : SigningTranscript dlL k),
      DLPHardBoundAt dlL t ε
        (dlogSolverOfForger dlL t (ufcmaInducedAdversary dlL k adv.exponent tape sigs))
        ⟨((a % dlL : Nat) : ZMod dlL)⟩) :
    ed25519SuccessProbabilityC adv a ≤ 1 / (Fintype.card (ZMod dlL) : ℚ) + ε := by
  rw [migrated_ed25519SuccessProbability_eq instG hadd hlaws hp adv a ha]
  exact ufcma_security_of_prefix_hard dlL k t adv.exponent
    ((a % dlL : Nat) : ZMod dlL) ε hε hHard

/-- Migrated `ed25519_fork_recovers`: two canonical curve-level forgeries sharing
    the nonce point and differing in challenge recover the secret key. -/
theorem migrated_ed25519_fork_recovers
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (tape : ZMod dlL) (sigs : SigningTranscript dlL k) (c c' : ZMod dlL)
    (hc : ed25519ForgesC adv a tape sigs c)
    (hc' : ed25519ForgesC adv a tape sigs c')
    (hne : c ≠ c') :
    ∃ S S' : Nat, (recoverSecret hp S S' c.val c'.val) % dlL = a % dlL := by
  obtain ⟨S, hS, hSres, haccept, hfresh⟩ := hc
  obtain ⟨S', hS', hSres', haccept', hfresh'⟩ := hc'
  refine ⟨S, S', ?_⟩
  have hne' : ¬ Nat.ModEq dlL c.val c'.val := by
    intro hmod
    apply hne
    have h : (c.val : ZMod dlL) = (c'.val : ZMod dlL) :=
      (ZMod.natCast_eq_natCast_iff c.val c'.val dlL).mpr hmod
    rw [ZMod.natCast_zmod_val, ZMod.natCast_zmod_val] at h
    exact h
  exact CanonicalGroupLawMigration.ed25519_two_equations_recover hp instG hadd hlaws
    a (adv.nonceExponent tape sigs) ha (adv.hnonce_canon tape sigs)
    (affineScalarMulImpl a affineBase)
    (affineScalarMulImpl (adv.nonceExponent tape sigs) affineBase)
    c.val c'.val S S' (ZMod.val_lt c) (ZMod.val_lt c') hS hS' rfl rfl
    (by simpa [ed25519Accept] using haccept)
    (by simpa [ed25519Accept] using haccept') hne'

end CanonicalCapstone
end LeanFormalization

namespace Refinement
namespace CanonicalCapstone

open LeanFormalization

/-- Migrated `dlp_nonce_reuse_recovers` (the `Refinement/DLP.lean` consumer).
    `Ed25519GroupLaws` is replaced by the three explicit canonical bridge
    arguments and canonical bounds on the secret, nonce, responses and
    challenges; the proved two-equation extractor is reused unchanged. -/
theorem migrated_dlp_nonce_reuse_recovers
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (spec : DLPSpec) (r : Nat) (w w' : DLPWitness)
    (hr : r < dlL) (hsk : w.sk < dlL)
    (hresp : w.response < dlL) (hresp' : w'.response < dlL)
    (hchal : w.challenge < dlL) (hchal' : w'.challenge < dlL)
    (hkey : spec.keyPoint = affineScalarMulImpl w.sk affineBase)
    (hnonce : spec.noncePoint = affineScalarMulImpl r affineBase)
    (h1 : dlpSpecVerify spec w) (h2 : dlpSpecVerify spec w')
    (hdiff : ¬ Nat.ModEq dlL w.challenge w'.challenge) :
    (recoverSecret hp w.response w'.response w.challenge w'.challenge) % dlL
      = w.sk % dlL :=
  LeanFormalization.CanonicalGroupLawMigration.ed25519_two_equations_recover
    hp instG hadd hlaws w.sk r hsk hr spec.keyPoint spec.noncePoint
    w.challenge w'.challenge w.response w'.response hchal hchal' hresp hresp'
    hkey hnonce (by simpa [dlpSpecVerify] using h1)
    (by simpa [dlpSpecVerify] using h2) hdiff

end CanonicalCapstone
end Refinement

/-! ### Axiom audits -/
#print axioms LeanFormalization.CanonicalCapstone.migrated_schnorrAccept_at
#print axioms LeanFormalization.CanonicalCapstone.migrated_ed25519Forges_iff_ufcmaForges
#print axioms LeanFormalization.CanonicalCapstone.migrated_ed25519SuccessProbability_eq
#print axioms LeanFormalization.CanonicalCapstone.ufcma_security_of_prefix_hard
#print axioms LeanFormalization.CanonicalCapstone.migrated_ed25519_ufcma_security
#print axioms LeanFormalization.CanonicalCapstone.migrated_ed25519_fork_recovers
#print axioms Refinement.CanonicalCapstone.migrated_dlp_nonce_reuse_recovers
