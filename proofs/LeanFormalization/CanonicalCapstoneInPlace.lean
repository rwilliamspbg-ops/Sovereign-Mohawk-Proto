import Mathlib
import LeanFormalization.CanonicalGroupLaws
import LeanFormalization.CanonicalGroupLawMigration
import LeanFormalization.Ed25519UF_CMASecurity
import LeanFormalization.Ed25519CanonicalCapstone
import LeanFormalization.SchnorrUF_CMAWithOracle

namespace LeanFormalization

open Finset

set_option maxRecDepth 100000

variable {k : ℕ}

/-- Migrated `ed25519Accept_iff_schnorrAccept`.  Generality in the base point
    `B` is preserved; the legacy `Ed25519GroupLaws B` argument is replaced by
    the three explicit bridge arguments and four canonical-range bounds. -/
theorem migrated_ed25519Accept_iff_schnorrAccept (B : AffinePoint)
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl B dlL)
    (a r S h : Nat) (ha : a < dlL) (hr : r < dlL) (hs : S < dlL) (hh : h < dlL) :
    ed25519Accept B a r S h ↔
      schnorrAccept dlL ((a % dlL : Nat) : ZMod dlL) ((h % dlL : Nat) : ZMod dlL)
        ((r % dlL : Nat) : ZMod dlL) ((S % dlL : Nat) : ZMod dlL) := by
  letI := instG
  unfold ed25519Accept schnorrAccept
  rw [show Ed25519VerificationEquation B (affineScalarMulImpl a B) (affineScalarMulImpl r B) S h ↔
      CanonicalGroupLawMigration.VerEq affineScalarMulImpl B (affineScalarMulImpl a B)
        (affineScalarMulImpl r B) S h from by
    unfold Ed25519VerificationEquation CanonicalGroupLawMigration.VerEq
    constructor
    · intro heq
      rw [hadd]
      exact heq
    · intro heq
      rw [hadd] at heq
      exact heq]
  rw [CanonicalGroupLawMigration.verificationEquation_iff_ModEq_abstract
        affineScalarMulImpl B dlL hlaws a r S h ha hr hs hh
        (affineScalarMulImpl a B) (affineScalarMulImpl r B) rfl rfl]
  have hR : ((r % dlL : Nat) : ZMod dlL) + ((h % dlL : Nat) : ZMod dlL) *
      ((a % dlL : Nat) : ZMod dlL) = (((r + h * a) % dlL : Nat) : ZMod dlL) := by
    rw [ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_mod]
    push_cast
    simp
  rw [hR, ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_eq_natCast_iff]

/-- Migrated `schnorrAccept_at`.  The unused `hp` argument of the legacy
    statement is dropped (strictly strengthening the theorem). -/
theorem migrated_schnorrAccept_at
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (a r s : Nat) (ha : a < dlL) (hr : r < dlL) (hs : s < dlL) (c : ZMod dlL) :
    schnorrAccept dlL ((a % dlL : Nat) : ZMod dlL) c ((r % dlL : Nat) : ZMod dlL)
      ((s % dlL : Nat) : ZMod dlL) ↔ ed25519Accept affineBase a r s c.val := by
  rw [migrated_ed25519Accept_iff_schnorrAccept affineBase instG hadd hlaws
        a r s c.val ha hr hs (ZMod.val_lt c)]
  have hc : ((c.val % dlL : Nat) : ZMod dlL) = c := by simp
  rw [hc]

/-- Migrated `ed25519Forges_iff_ufcmaForges`.  Pointwise equivalence of the
    canonical curve-level forgery condition and the exponent-level one. -/
theorem migrated_ed25519Forges_iff_ufcmaForges
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : CanonicalCapstone.Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (tape : ZMod dlL) (sigs : SigningTranscript dlL k) (c : ZMod dlL) :
    CanonicalCapstone.ed25519ForgesC adv a tape sigs c ↔
      ufcmaForges dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) tape sigs c :=
  CanonicalCapstone.migrated_ed25519Forges_iff_ufcmaForges
    instG hadd hlaws hp adv a ha tape sigs c

/-- Migrated `ed25519SuccessProbability_eq`. -/
theorem migrated_ed25519SuccessProbability_eq
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : CanonicalCapstone.Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL) :
    CanonicalCapstone.ed25519SuccessProbabilityC adv a =
      ufcmaSuccessProbability dlL k adv.exponent ((a % dlL : Nat) : ZMod dlL) :=
  CanonicalCapstone.migrated_ed25519SuccessProbability_eq
    instG hadd hlaws hp adv a ha

/-- Migrated `ed25519_ufcma_security`: canonical success probability bounded by
    the forking threshold plus the per-key bounded-hardness parameter. -/
theorem migrated_ed25519_ufcma_security
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (t : ℕ) (adv : CanonicalCapstone.Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (ε : ℚ) (hε : ε < 1)
    (hHard : ∀ (tape : ZMod dlL) (sigs : SigningTranscript dlL k),
      DLPHardBoundAt dlL t ε
        (dlogSolverOfForger dlL t (ufcmaInducedAdversary dlL k adv.exponent tape sigs))
        ⟨((a % dlL : Nat) : ZMod dlL)⟩) :
    CanonicalCapstone.ed25519SuccessProbabilityC adv a ≤
      1 / (Fintype.card (ZMod dlL) : ℚ) + ε :=
  CanonicalCapstone.migrated_ed25519_ufcma_security
    instG hadd hlaws hp t adv a ha ε hε hHard

/-- Migrated `ed25519_fork_recovers`: two canonical curve-level forgeries sharing
    the nonce point and differing in challenge recover the secret key. -/
theorem migrated_ed25519_fork_recovers
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (hp : Fact (Nat.Prime dlL))
    (adv : CanonicalCapstone.Ed25519UFCMAAdversaryC k) (a : Nat) (ha : a < dlL)
    (tape : ZMod dlL) (sigs : SigningTranscript dlL k) (c c' : ZMod dlL)
    (hc : CanonicalCapstone.ed25519ForgesC adv a tape sigs c)
    (hc' : CanonicalCapstone.ed25519ForgesC adv a tape sigs c')
    (hne : c ≠ c') :
    ∃ S S' : Nat, (recoverSecret hp S S' c.val c'.val) % dlL = a % dlL :=
  CanonicalCapstone.migrated_ed25519_fork_recovers
    instG hadd hlaws hp adv a ha tape sigs c c' hc hc' hne

end LeanFormalization

/-! ### Axiom audit for the in-place replacement theorems -/
#print axioms LeanFormalization.migrated_ed25519Accept_iff_schnorrAccept
#print axioms LeanFormalization.migrated_schnorrAccept_at
#print axioms LeanFormalization.migrated_ed25519Forges_iff_ufcmaForges
#print axioms LeanFormalization.migrated_ed25519SuccessProbability_eq
#print axioms LeanFormalization.migrated_ed25519_ufcma_security
#print axioms LeanFormalization.migrated_ed25519_fork_recovers
