import Mathlib
import LeanFormalization.SchnorrForking
import LeanFormalization.SchnorrUF_CMA
import LeanFormalization.ProbabilityBoundedDLHardness

/-!
# Per-key migration of the Schnorr security theorem (issue #468)

The migrated `successProbability_le_of_dl_hard` now lives in `SchnorrUF_CMA`.
This module keeps a descriptively named alias against a per-key instance of
the merged probability-bounded hardness model. `DLPHardBoundAt` bounds the derived
solver's success probability over the adversary's random tape **for one public
key**; when the bound is below one, that key cannot admit a fork, so the forger
obeys the `1/N` forking bound. The conclusion keeps the additive `1/N + ε` shape.
-/

namespace LeanFormalization

variable (q : ℕ) [Fact (Nat.Prime q)] (t : ℕ)

/-- **Migrated security theorem.** Under a per-key hardness bound below one,
    no forger for that key exceeds the forking threshold `1/N` (hence also
    `1/N + ε`). All forking algebra is the repo's existing proved result. -/
theorem successProbability_le_forking_plus_hardness_at (f : SchnorrAdversary q)
    (pk : ZMod q) (ε : ℚ) (hε : ε < 1)
    (hHard : DLPHardBoundAt q t ε (dlogSolverOfForger q t f) ⟨pk⟩) :
    successProbability q f pk ≤ 1 / (Fintype.card (ZMod q) : ℚ) + ε := by
  -- The theorem now lives in `SchnorrUF_CMA.lean` in place of the legacy
  -- `successProbability_le_of_dl_hard`; this alias keeps the descriptive name.
  exact successProbability_le_of_dl_hard q t f pk ε hε hHard

#print axioms successProbability_le_forking_plus_hardness_at

end LeanFormalization
