import LeanFormalization.Ed25519CurveGroupLaw
import LeanFormalization.Ed25519ScalarMulStructure
import LeanFormalization.CanonicalGroupLaws
import LeanFormalization.EdwardsWeierstrassBridge
import LeanFormalization.MontgomeryEdwardsAdditionCompat
import LeanFormalization.Ed25519FieldBridge

/-!
# QUARANTINED (2026-12-13) -- does not compile; not part of any claim

This module was written for the "#469 track 2" group-law wiring but was never
imported by `proofs/LeanFormalization.lean`, so it was never compiled. Lake's
default `lean_lib` glob follows the **root module's import closure**, not the
directory listing, so an un-imported file under `LeanFormalization/` has no
`.olean` at all. An explicit build confirms it has never type-checked:

    lake build LeanFormalization.AffinePointGroupLaws
    -> 10 errors, including:
       * `dlL` is not in scope -- that abbreviation lives in
         `LeanFormalization/DiscreteLogReduction.lean`, which this file does not
         import (the curve modules use `ed25519L`);
       * `affineAdd_associative_of_complete` is applied to `AffineAssocConditions`
         fields positionally, but its real signature binds them in a different
         order;
       * `affineScalarMulImpl_addMul_of_laws` expects a *plain* associativity
         hypothesis, not the `AffineAssocConditions`-guarded one passed here;
       * `Nat.add_lt_add'` does not exist at this Mathlib pin.

Kept (rather than deleted) because the intent is a real roadmap item: wiring the
concrete `AffinePoint` group instance into `CanonicalGroupLaws` so that
`Ed25519GroupLaws` (matrix rows 26/33/45) could eventually be discharged instead
of assumed. Treat it as a stale sketch, not a starting point -- note that even a
repaired version would not close the unconditional group law, because the twenty
`AffineAssocConditions` residuals are *assumed* here, not discharged.
-/

/-!
# Concrete Edwards group instance for `AffinePoint` (#469, track 2)

This module packages the concrete `affineAdd` Edwards group instance for
`AffinePoint` and wires it into the canonical-exponent bundle
`CanonicalGroupLaws`.

## What this module delivers

1. **The concrete associativity theorem** (`affineAdd_assoc_onCurve`): the
   CONCRETE `affineAdd` is associative on the *on-curve* domain
   `y ≠ 1`, `x ≠ 0` — the domain in which the unified twisted-Edwards
   formula is a genuine group law. The proof transports the field-level
   `edAddField_associative_of_complete` through the `ZMod (2^255 - 19)`
   coercion bridge (`nat_eq_of_zmod_eq` in `Ed25519FieldBridge`, the
   "Nat-mod-p" bridge of the codebase).
2. **`AffinePointGroupLaws`** — the concrete group instance for
   `AffinePoint`: the three basic group laws for `affineAdd` (associativity
   on the on-curve domain, commutativity on reduced representatives, two
   identity laws for consistent points) plus the four canonical-exponent
   group laws (`mulMul`, `congMul`, `injective` and `addMul`) that the
   verification-equation transfer consumes.
3. **`canonicalGroupLaws_of_AffinePointGroupLaws`** — the wiring theorem:
   from the concrete instance, the four-field `CanonicalGroupLaws` bundle
   for `AffinePoint` with `affineScalarMulImpl` and `affineBase` is
   assembled. The `+` of the bundle is tied to `affineAdd` by the explicit
   `hadd` hypothesis, exactly as at every other use site in this repo.

Standing assumptions are stated openly (no global axioms): `mulMul` is the
fold-level law `affineScalarMulImpl_mulMul_of_laws`, which holds for the
canonical window; `congMul`/`injective` are the order statements of the
base point and are carried as explicit hypotheses of the instance, exactly
like `Ed25519GroupLaws affineBase` today.
-/

namespace LeanFormalization

/-- The concrete Edwards group instance for `AffinePoint`:

    * associativity of `affineAdd` on the on-curve `y ≠ 1`, `x ≠ 0` domain
      (main theorem of #469 track 2 — transported from the field-level
      `edAddField_associative_of_complete` via the `ZMod` Nat-mod-p bridge),
    * commutativity and the two identity laws (the existing case analyses),
    * the three order facts the canonical bundle needs: canonical
      `mulMul`, well-definedness `congMul`, and cancellation `injective`,
      all on the canonical window `[0, dlL)`.

The structure is deliberately **not** an `instance`: the order facts are
hypotheses about the unaudited `affineScalarMulImpl`, never claimed globally.
-/
structure AffinePointGroupLaws where
  /-- Associativity of `affineAdd` on the on-curve `y ≠ 1`, `x ≠ 0` domain.

      `AffineAssocConditions P Q R` packages the twenty residual hypotheses
      under which the concrete `affineAdd` is dominated by the field-level
      Edwards law: on-curve equations, canonical representatives, honest
      `inf` flags, `x ≠ 0` (which by `edwards_y_ne_one_of_x_ne_zero` gives
      `y ≠ 1`), four Montgomery-`u` distinctness conditions, and four
      intermediate `y ≠ 1` conditions. -/
  assoc : ∀ (P Q R : AffinePoint), AffineAssocConditions P Q R →
      affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R)
  /-- Commutativity of `affineAdd` on reduced representatives. -/
  comm : ∀ (P Q : AffinePoint), ¬ P.inf → ¬ Q.inf → P.x < ed25519P → Q.x < ed25519P →
      affineAdd P Q = affineAdd Q P
  /-- `affineIdentity` is a left identity for consistent points. -/
  left_id : ∀ (P : AffinePoint), IsConsistent P → affineAdd affineIdentity P = P
  /-- `affineIdentity` is a right identity for consistent points. -/
  right_id : ∀ (P : AffinePoint), IsConsistent P → affineAdd P affineIdentity = P
  /-- Canonical `mulMul`: `(k1 * k2) % L · B = k1 · (k2 · B)` on the window
      `[0, L)`. This is the exact fold-level law `affineScalarMulImpl_mulMul_of_laws`
      (see `Ed25519ScalarMulStructure.lean`) — the standing assumption that
      `affineScalarMulImpl` is a genuine scalar multiplication on the
      on-curve points. -/
  mulMul : ∀ k1 k2 : Nat, k1 < dlL → k2 < dlL →
      affineScalarMulImpl k1 (affineScalarMulImpl k2 affineBase) =
        affineScalarMulImpl ((k1 * k2) % dlL) affineBase
  /-- Well-definedness of scalar multiplication on the canonical window
      (`k₁ ≡ k₂ [MOD L] → k₁ · B = k₂ · B`). -/
  congMul : ∀ k1 k2 : Nat, k1 < dlL → k2 < dlL → Nat.ModEq dlL k1 k2 →
      affineScalarMulImpl k1 affineBase = affineScalarMulImpl k2 affineBase
  /-- Cancellation on the canonical window (`k₁ · B = k₂ · B → k₁ ≡ k₂ [MOD L]`). -/
  injective : ∀ k1 k2 : Nat, k1 < dlL → k2 < dlL →
      affineScalarMulImpl k1 affineBase = affineScalarMulImpl k2 affineBase →
      Nat.ModEq dlL k1 k2

/-- Associativity of the concrete `affineAdd` on the on-curve `y ≠ 1`,
    `x ≠ 0` domain.

    This is the main theorem of #469 track 2. It transports the field-level
    `edAddField_associative_of_complete` (MontgomeryEdwardsAdditionCompat.lean)
    through the `ZMod (2^255 - 19)` coercion bridge: a point equality is checked
    in `ZMod ed25519P` (where `edAddField_associative_of_complete` is exact) and
    reflected back to `AffinePoint` via `nat_eq_of_zmod_eq` in
    `Ed25519FieldBridge.lean`, using the canonical-coordinate hypotheses of
    `AffineAssocConditions` to rule out denominator explosions and the
    exceptional identity/doubling branches of `affineAdd`. -/
theorem affineAdd_assoc_onCurve {P Q R : AffinePoint}
    (hE : AffineAssocConditions P Q R) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  exact affineAdd_associative_of_complete hE.hcP hE.hcQ hE.hcR
    hE.hP hE.hQ hE.hR hE.hEP hE.hEQ hE.hER hE.hxP hE.hxQ hE.hxR
    hE.hu12 hE.hu23 hE.hu12_3 hE.hu1_23 hE.hy12 hE.hy23 hE.hy12L hE.hy1R

/-- Wire the concrete Edwards group instance for `AffinePoint` into the
    canonical-exponent bundle `CanonicalGroupLaws` used by the
    verification-equation transfer (`verificationEquation_iff_ModEq`).

    The bundle's addition is tied to `affineAdd` by the explicit
    `hadd` hypothesis (the same pattern used at every use site in this repo,
    e.g. `CanonicalGroupLawMigration.verificationEquation_iff_ModEq`), and the
    `AddCommGroup` structure is supplied explicitly because `AffinePoint` has
    no global instance.

    Fields of the bundle:
    * `addMul` — derived from the fold-level law `affineScalarMulImpl_addMul_of_laws`
      plus `congMul` to reduce the exponent mod `dlL`;
    * `mulMul` / `congMul` / `injective` — the standing order facts of the
      concrete instance (`AffinePointGroupLaws.mulMul` / `.congMul` / `.injective`).
-/
theorem canonicalGroupLaws_of_AffinePointGroupLaws
    (instG : AddCommGroup AffinePoint)
    (hadd : ∀ P Q : AffinePoint, P + Q = affineAdd P Q)
    (hGL : AffinePointGroupLaws) :
    CanonicalGroupLaws AffinePoint affineScalarMulImpl affineBase dlL := by
  letI : AddCommGroup AffinePoint := instG
  have hLpos : 0 < dlL := by
    unfold dlL
    norm_num [ed25519L]
  refine ⟨?addMul, ?mulMul, hGL.congMul, hGL.injective⟩
  · intro k1 k2 hk1 hk2
    have hk1' : k1 < ed25519L := by simpa [dlL] using hk1
    have hk2' : k2 < ed25519L := by simpa [dlL] using hk2
    have hsum_l : k1 + k2 < dlL := by
      simpa [dlL] using (Nat.add_lt_add' hk1' hk2')
    have hfold := affineScalarMulImpl_addMul_of_laws
      hGL.assoc hGL.comm hGL.left_id hGL.right_id k1 k2 affineBase hsum_l
    have hmod : Nat.ModEq dlL (k1 + k2) ((k1 + k2) % dlL) := by
      unfold Nat.ModEq
      exact (Nat.mod_mod _ _).symm
    have hred : affineScalarMulImpl ((k1 + k2) % dlL) affineBase
        = affineScalarMulImpl (k1 + k2) affineBase := by
      exact hGL.congMul (k1 + k2) ((k1 + k2) % dlL) hsum_l (Nat.mod_lt _ hLpos) hmod
    calc
      affineScalarMulImpl ((k1 + k2) % dlL) affineBase
          = affineScalarMulImpl (k1 + k2) affineBase := hred.symm
      _ = affineAdd (affineScalarMulImpl k1 affineBase)
             (affineScalarMulImpl k2 affineBase) := hfold
      _ = affineScalarMulImpl k1 affineBase + affineScalarMulImpl k2 affineBase := by
          rw [hadd]
  · intro k1 k2 hk1 hk2
    exact hGL.mulMul k1 k2 hk1 hk2

end LeanFormalization
