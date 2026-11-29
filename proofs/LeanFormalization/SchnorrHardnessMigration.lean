import Mathlib
import LeanFormalization.SchnorrForking
import LeanFormalization.SchnorrUF_CMA
import LeanFormalization.ProbabilityBoundedDLHardness

/-!
# Per-key migration of the Schnorr security theorem (issue #468)

The legacy `successProbability_le_of_dl_hard` cites the unsatisfiable
`SchnorrDLHard`. This module restates it against a per-key instance of the
merged probability-bounded hardness model. `DLPHardBoundAt` bounds the derived
solver's success probability over the adversary's random tape **for one public
key**; when the bound is below one, that key cannot admit a fork, so the forger
obeys the `1/N` forking bound. The conclusion keeps the additive `1/N + ε` shape.
-/

namespace LeanFormalization

variable (q : ℕ) [Fact (Nat.Prime q)] (t : ℕ)

/-- The number of tapes on which `A` recovers the exponent of `pk`. -/
noncomputable def dlpSuccessCountAt (A : DLPAdversary q t) (pk : PublicKey q) : ℕ := by
  classical
  exact (Finset.univ.filter
    (fun tape : RandomTape t => DLPSolver.succeeds q t A pk tape)).card

/-- Per-key success probability over the finite random tape. -/
noncomputable def dlpSuccessProbAt (A : DLPAdversary q t) (pk : PublicKey q) : ℚ :=
  (dlpSuccessCountAt q t A pk : ℚ) / (Fintype.card (RandomTape t) : ℚ)

/-- Per-key hardness assumption: a rational bound on solver success for this
    public key. This is the instance of the merged model the legacy theorem
    actually needs. -/
def DLPHardBoundAt (ε : ℚ) (A : DLPAdversary q t) (pk : PublicKey q) : Prop :=
  dlpSuccessProbAt q t A pk ≤ ε

/-- The tape-ignoring derived solver succeeds on every tape exactly when the
    key admits a fork. -/
lemma dlpSuccessProbAt_forger_eq_one_of_extracts (f : SchnorrAdversary q)
    (pk : PublicKey q) (hE : Extracts q f pk.val) :
    dlpSuccessProbAt q t (dlogSolverOfForger q t f) pk = 1 := by
  classical
  unfold dlpSuccessProbAt dlpSuccessCountAt
  have hfilter : (Finset.univ.filter (fun tape : RandomTape t =>
      DLPSolver.succeeds q t (dlogSolverOfForger q t f) pk tape)) =
      (Finset.univ : Finset (RandomTape t)) := by
    refine Finset.filter_eq_self.mpr ?_
    intro tape _
    exact (dlogSolver_succeeds_iff q t f pk tape).2 hE
  rw [hfilter]
  simp

/-- **Migrated security theorem.** Under a per-key hardness bound below one,
    no forger for that key exceeds the forking threshold `1/N` (hence also
    `1/N + ε`). All forking algebra is the repo's existing proved result. -/
theorem successProbability_le_forking_plus_hardness_at (f : SchnorrAdversary q)
    (pk : ZMod q) (ε : ℚ) (hε : ε < 1)
    (hHard : DLPHardBoundAt q t ε (dlogSolverOfForger q t f) ⟨pk⟩) :
    successProbability q f pk ≤ 1 / (Fintype.card (ZMod q) : ℚ) + ε := by
  classical
  have hbase : successProbability q f pk ≤ 1 / (Fintype.card (ZMod q) : ℚ) := by
    by_contra hgt
    rw [not_le] at hgt
    have hge := forkProbability_ge q f pk
    have hfork : 0 < forkProbability q f pk := by
      have hN : (0 : ℚ) < (Fintype.card (ZMod q) : ℚ) := by
        have := card_zmod_pos q; exact_mod_cast this
      have hinv : (0 : ℚ) < 1 / (Fintype.card (ZMod q) : ℚ) := by positivity
      have heps : 0 < successProbability q f pk := by linarith
      have hquad : 0 < successProbability q f pk ^ 2 -
          successProbability q f pk / (Fintype.card (ZMod q) : ℚ) := by
        have h1 : (0 : ℚ) < successProbability q f pk - 1 / (Fintype.card (ZMod q) : ℚ) := by
          linarith
        have h2 : successProbability q f pk ^ 2 -
            successProbability q f pk / (Fintype.card (ZMod q) : ℚ) =
            successProbability q f pk *
              (successProbability q f pk - 1 / (Fintype.card (ZMod q) : ℚ)) := by
          field_simp
        rw [h2]
        exact mul_pos heps h1
      linarith
    obtain ⟨tape, c, c', hc, hc', hne⟩ := forkEvent_of_forkProbability_pos q f pk hfork
    have hEX : Extracts q f pk := fork_extraction q f pk tape c c' hc hc' hne
    have hp1 : dlpSuccessProbAt q t (dlogSolverOfForger q t f) ⟨pk⟩ = 1 :=
      dlpSuccessProbAt_forger_eq_one_of_extracts q t f ⟨pk⟩ hEX
    unfold DLPHardBoundAt at hHard
    rw [hp1] at hHard
    linarith
  have hTpos : (0 : ℚ) < (Fintype.card (RandomTape t) : ℚ) := by
    have hpos : 0 < Fintype.card (RandomTape t) :=
      Fintype.card_pos_iff.mpr ⟨(fun _ => false : RandomTape t)⟩
    exact_mod_cast hpos
  have hprob_nonneg : 0 ≤ dlpSuccessProbAt q t (dlogSolverOfForger q t f) ⟨pk⟩ := by
    unfold dlpSuccessProbAt dlpSuccessCountAt
    exact div_nonneg (by positivity) hTpos.le
  have heps_nonneg : 0 ≤ ε := by
    unfold DLPHardBoundAt at hHard
    linarith
  linarith

#print axioms successProbability_le_forking_plus_hardness_at

end LeanFormalization
