import Mathlib
import LeanFormalization.CanonicalGroupLaws
import LeanFormalization.Ed25519VerificationEquation
import LeanFormalization.Ed25519UF_CMASecurity

namespace LeanFormalization
namespace CanonicalGroupLawMigration

set_option maxRecDepth 100000

/-!
# Migrated Ed25519 verification consumers (issue #469)

This draft replaces the uninhabited `Ed25519GroupLaws` bundle at the
verification-equation bridge with the canonical-exponent bundle
`LeanFormalization.CanonicalGroupLaws` (issue #469, track 1 / #469 consumer
migration B).  `CanonicalGroupLaws G smul B L` restricts every exponent to the
canonical window `[0, L)` and reduces the product/sum argument of `smul` mod
`L`, so the old unrestricted `addMul`/`mulMul`/`congMul` calls are replaced by
their canonical versions with explicit `(k * a) % L` / `(r + ...) % L`
reductions at the call sites.

## Extra hypotheses relative to the legacy statements

`CanonicalGroupLaws` quantifies `congMul`/`injective`/`addMul`/`mulMul` over
canonical exponents only.  Consequently **four canonical-range hypotheses**
are added to each migrated theorem:

* `ha : a < L`, `hr : r < L`, `hh : h < L`, `hs : s < L`

(`s` is the response `S` in the concrete theorem).  Without these there is no
way to feed an arbitrary exponent to the bundle's `congMul`/`mulMul`.  They are
documented here rather than hidden: the deployed 256-bit scalar multiplication
reads exponents mod `2^256`, so canonicalisation at the call site is exactly
what the bundle models.

## The concrete `AffinePoint` bridge

`CanonicalGroupLaws` is parameterised by `(G) [AddCommGroup G] (smul) (B) (L)`.
`AffinePoint` has **no** `AddCommGroup` instance in the repo, so the concrete
bridge cannot assert one.  It is stated with three *explicit* arguments:

* `(instG : AddCommGroup AffinePoint)` — a hypothesis-supplied group structure;
* `(hadd : ∀ P Q, P + Q = affineAdd P Q)` — ties that group's `+` to the curve
  addition actually used by `Ed25519VerificationEquation`;
* `(hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)`
  — the canonical bundle over the unaudited implementation.

No global instance and no `affineBase` instance is fabricated; dropping any of
the three arguments leaves the corresponding theorem unapplicable.

## Scope

Proved here: the abstract transfer, its `AffinePoint` specialisation, the
acceptance equivalence, and the two-equation nonce-reuse bridge.  The remaining
capstone chain (`schnorrAccept_at`, `ed25519Forges_iff_ufcmaForges`,
`ed25519SuccessProbability_eq`, `ed25519_ufcma_security`,
`ed25519_fork_recovers`) is a mechanical threading of the same three explicit
hypotheses plus the four canonical-range bounds; it is **not** included in this
single draft.  The substantive residual is unchanged: proving the group laws
for `affineAdd`/`affineScalarMulImpl` is the separate curve-audit item.
-/

/-- The verification equation at the level of an abstract additive group:
    `s·B = R + h·A`.  The concrete `Ed25519VerificationEquation` is this with
    `+` replaced by `affineAdd`. -/
def VerEq {G : Type*} [AddCommGroup G] (smul : Nat → G → G) (B A R : G)
    (s h : Nat) : Prop :=
  smul s B = R + smul h A

/-- **The abstract transfer.** Under the canonical bundle, the group-level
    verification equation for `A = a·B`, `R = r·B` holds iff the exponents
    satisfy `s ≡ r + h·a (mod L)`.  All four exponents are canonical. -/
theorem verificationEquation_iff_ModEq_abstract {G : Type*} [AddCommGroup G]
    (smul : Nat → G → G) (B : G) (L : Nat)
    (hlaws : CanonicalGroupLaws G smul B L)
    (a r s h : Nat) (ha : a < L) (hr : r < L) (hs : s < L) (hh : h < L)
    (A R : G) (hA : A = smul a B) (hR : R = smul r B) :
    VerEq smul B A R s h ↔ Nat.ModEq L s (r + h * a) := by
  have hLpos : 0 < L := by omega
  have hha : (h * a) % L < L := Nat.mod_lt _ hLpos
  unfold VerEq
  rw [hA, hR]
  constructor
  · intro heq
    rw [hlaws.mulMul h a hh ha] at heq
    rw [← hlaws.addMul r ((h * a) % L) hr hha] at heq
    let t : Nat := (r + (h * a) % L) % L
    have ht : t < L := by
      dsimp [t]
      exact Nat.mod_lt _ hLpos
    have heq' : smul s B = smul t B := by simpa [t] using heq
    have hmod : Nat.ModEq L s t := hlaws.injective s t hs ht heq'
    have httarget : Nat.ModEq L t (r + h * a) := by
      unfold Nat.ModEq
      simp [t, Nat.add_mod, Nat.mul_mod]
    exact hmod.trans httarget
  · intro hmod
    let t : Nat := (r + (h * a) % L) % L
    have ht : t < L := by
      dsimp [t]
      exact Nat.mod_lt _ hLpos
    have hmodst : Nat.ModEq L s t := by
      unfold Nat.ModEq at hmod ⊢
      simpa [t, Nat.add_mod, Nat.mul_mod] using hmod
    have heq' : smul s B = smul t B := hlaws.congMul s t hs ht hmodst
    rw [heq']
    change smul ((r + (h * a) % L) % L) B = smul r B + smul h (smul a B)
    rw [hlaws.mulMul h a hh ha]
    rw [← hlaws.addMul r ((h * a) % L) hr hha]

/-- **The migrated verification-equation bridge** over `AffinePoint`, citing
    `CanonicalGroupLaws` instead of the uninhabited `Ed25519GroupLaws`.
    The three explicit hypotheses and four canonical-range hypotheses are
    documented in the module header. -/
theorem verificationEquation_iff_ModEq
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (a r s h : Nat) (ha : a < dlL) (hr : r < dlL) (hs : s < dlL) (hh : h < dlL)
    (A R : AffinePoint) (hA : A = affineScalarMulImpl a affineBase)
    (hR : R = affineScalarMulImpl r affineBase) :
    Ed25519VerificationEquation affineBase A R s h ↔ Nat.ModEq dlL s (r + h * a) := by
  letI := instG
  rw [show Ed25519VerificationEquation affineBase A R s h ↔
      VerEq affineScalarMulImpl affineBase A R s h from by
    unfold Ed25519VerificationEquation VerEq
    constructor
    · intro heq
      rw [hadd]
      exact heq
    · intro heq
      rw [hadd] at heq
      exact heq]
  exact verificationEquation_iff_ModEq_abstract affineScalarMulImpl affineBase dlL
    hlaws a r s h ha hr hs hh A R hA hR

/-- **The migrated acceptance equivalence.** Curve-level Ed25519 acceptance is
    exactly the exponent-model Schnorr acceptance at the corresponding
    residues.  This is the canonical-bundle replacement of
    `LeanFormalization.ed25519Accept_iff_schnorrAccept`. -/
theorem ed25519Accept_iff_schnorrAccept
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (a r S h : Nat) (ha : a < dlL) (hr : r < dlL) (hs : S < dlL) (hh : h < dlL) :
    ed25519Accept affineBase a r S h ↔
      schnorrAccept dlL ((a % dlL : Nat) : ZMod dlL) ((h % dlL : Nat) : ZMod dlL)
        ((r % dlL : Nat) : ZMod dlL) ((S % dlL : Nat) : ZMod dlL) := by
  unfold ed25519Accept schnorrAccept
  rw [verificationEquation_iff_ModEq instG hadd hlaws a r S h ha hr hs hh
    (affineScalarMulImpl a affineBase) (affineScalarMulImpl r affineBase) rfl rfl]
  have hR : ((r % dlL : Nat) : ZMod dlL) + ((h % dlL : Nat) : ZMod dlL) *
      ((a % dlL : Nat) : ZMod dlL) = (((r + h * a) % dlL : Nat) : ZMod dlL) := by
    rw [ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_mod]
    push_cast
    simp
  rw [hR, ZMod.natCast_mod, ZMod.natCast_mod, ZMod.natCast_eq_natCast_iff]

/-- **Migrated two-equation recovery.** The nonce-reuse bridge now cites the
    canonical bundle.  Canonical-range hypotheses are added for both responses
    and both challenges. -/
theorem ed25519_two_equations_recover (hp : Fact (Nat.Prime dlL))
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hlaws : CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL)
    (a r : Nat) (ha : a < dlL) (hr : r < dlL)
    (A R : AffinePoint) (h h' S S' : Nat)
    (hh : h < dlL) (hh' : h' < dlL) (hS : S < dlL) (hS' : S' < dlL)
    (hA : A = affineScalarMulImpl a affineBase)
    (hR : R = affineScalarMulImpl r affineBase)
    (h1 : Ed25519VerificationEquation affineBase A R S h)
    (h2 : Ed25519VerificationEquation affineBase A R S' h')
    (hdiff : ¬ Nat.ModEq dlL h h') :
    (recoverSecret hp S S' h h') % dlL = a % dlL := by
  have hS1 : S % dlL = (r + h * a) % dlL :=
    (verificationEquation_iff_ModEq instG hadd hlaws a r S h ha hr hS hh A R hA hR).mp h1
  have hS2 : S' % dlL = (r + h' * a) % dlL :=
    (verificationEquation_iff_ModEq instG hadd hlaws a r S' h' ha hr hS' hh' A R hA hR).mp h2
  exact recovery_yields_secret hp r a h h' S S' hS1 hS2 hdiff

/-! ### Axiom audits for the migrated capstones -/

#print axioms LeanFormalization.CanonicalGroupLawMigration.verificationEquation_iff_ModEq_abstract
#print axioms LeanFormalization.CanonicalGroupLawMigration.verificationEquation_iff_ModEq
#print axioms LeanFormalization.CanonicalGroupLawMigration.ed25519Accept_iff_schnorrAccept
#print axioms LeanFormalization.CanonicalGroupLawMigration.ed25519_two_equations_recover

end CanonicalGroupLawMigration
end LeanFormalization
