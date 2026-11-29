import Mathlib

/-!
# Canonical-exponent group-law consistency (issue #469, track 1)

`LeanFormalization.Ed25519VerificationEquation.Ed25519GroupLaws` assumes four
laws about the unaudited `affineScalarMulImpl` with `addMul`/`mulMul`/`congMul`
quantifying over all `Nat`. Those unrestricted statements are false for a
fixed-width (256-bit) implementation: it reads only the low `2^256` bits of the
exponent, so e.g. `k1 = k2 = 2^255` makes the left side wrap to `[0]B` while the
right side is `[2^256]B`.

This module implements the *consistency* track of
`docs/REMAINING_FINDINGS_PLAN.md` item 6:

* `CanonicalGroupLaws` keeps all four fields but restricts every exponent to
  the canonical window `[0, L)` and reduces intermediate sums/products mod `L`
  (the domain on which the transfer theorem actually uses them).
* `zmod_canonical_group_laws` is a concrete finite witness: the additive group
  `ZMod 7`, base point `1`, and scalar multiplication `k • P = (k : ZMod 7) * P`
  (the identity-on-residues map). It proves the bundle is **not** empty — the
  assumptions are satisfiable. This corresponds to the real setting because a
  cyclic group of prime order `L` with generator `B` is isomorphic to
  `(ZMod L, +)` with `B ↦ 1`, and `k • B` is exactly `(k mod L)`.
* `fixedWidth_addMul_false` / `fixedWidth_mulMul_false` are machine-checked
  negative controls: a fixed-width scalar multiplication that truncates the
  exponent mod `2^4` violates the *unrestricted* `addMul`/`mulMul` over
  `ZMod 7`, mirroring the `2^256` wrap in the deployed implementation.

This does **not** discharge the substance track (twisted-Edwards completeness
and associativity of `affineAdd`), which remains the documented multi-week item.
-/

namespace LeanFormalization

/-- The four group laws, restated on canonical exponents.

The only changes from the unrestricted bundle are:
  * every quantified exponent is confined to `[0, L)`;
  * the argument of `smul` in `addMul`/`mulMul` is reduced mod `L` before use.

`congMul`/`injective` are stated on the same window; note that on `[0, L)` a
`Nat.ModEq L` is equality of representatives, so these two fields express that
`k ↦ smul k B` is respectively well-defined on and injective over the window.
-/
structure CanonicalGroupLaws (G : Type*) [AddCommGroup G] (smul : Nat → G → G)
    (B : G) (L : Nat) where
  addMul : ∀ k1 k2 : Nat, k1 < L → k2 < L →
    smul ((k1 + k2) % L) B = smul k1 B + smul k2 B
  mulMul : ∀ k1 k2 : Nat, k1 < L → k2 < L →
    smul k1 (smul k2 B) = smul ((k1 * k2) % L) B
  congMul : ∀ k1 k2 : Nat, k1 < L → k2 < L → Nat.ModEq L k1 k2 →
    smul k1 B = smul k2 B
  injective : ∀ k1 k2 : Nat, k1 < L → k2 < L →
    smul k1 B = smul k2 B → Nat.ModEq L k1 k2

/-- The witness's scalar multiplication: multiplication by the natural cast in
    `ZMod L`. On the generator `1` this is the residue map `k ↦ (k mod L)`. -/
def zmodSmul (L : Nat) (k : Nat) (P : ZMod L) : ZMod L := (k : ZMod L) * P

/-- **Non-vacuity.** The additive group `ZMod 7` with generator `1` and the
    residue-map scalar multiplication satisfies all four canonical laws. Hence
    `CanonicalGroupLaws` is inhabited: the assumptions are consistent. -/
theorem zmod_canonical_group_laws :
    CanonicalGroupLaws (ZMod 7) (zmodSmul 7) (1 : ZMod 7) 7 := by
  constructor
  · intro k1 k2 _ _
    simp [zmodSmul, ZMod.natCast_mod, Nat.cast_add]
  · intro k1 k2 _ _
    simp [zmodSmul, ZMod.natCast_mod, Nat.cast_mul]
  · intro k1 k2 _ _ hmod
    simpa [zmodSmul] using (ZMod.natCast_eq_natCast_iff k1 k2 7).2 hmod
  · intro k1 k2 _ _ heq
    have hcast : (k1 : ZMod 7) = (k2 : ZMod 7) := by
      simpa [zmodSmul] using heq
    exact (ZMod.natCast_eq_natCast_iff k1 k2 7).1 hcast

/-- The structure is not provably empty: there is a concrete finite model. -/
theorem canonical_group_laws_nonempty :
    Nonempty (CanonicalGroupLaws (ZMod 7) (zmodSmul 7) (1 : ZMod 7) 7) :=
  ⟨zmod_canonical_group_laws⟩

/-! ### Negative controls for the unrestricted laws

`fixedWidthSmul` truncates the exponent to its low `2^4` bits (width 4) before
acting on `ZMod 7`. This is the same defect as the real 256-bit implementation,
scaled down so it is decidable: exponent arithmetic wraps at `2^W`, while the
group order `7` does not divide `2^W` (7 is odd). -/

/-- Fixed-width scalar multiplication: exponent mod `2^4`. -/
def fixedWidthSmul (k : Nat) (P : ZMod 7) : ZMod 7 := ((k % 16 : Nat) : ZMod 7) * P

/-- **Negative control (`addMul`).** With `k1 = k2 = 8 = 2^3`, the sum wraps:
    `[8+8]` reads as `[0]B`, but `[8]B + [8]B = [16]B`, and `0 ≠ 16 (mod 7)`.
    This is the small analogue of `2^255 + 2^255 = 2^256 ≡ 0 (mod 2^256)`
    while `[2^255]B + [2^255]B = [2^256]B`. -/
theorem fixedWidth_addMul_false :
    fixedWidthSmul (8 + 8) (1 : ZMod 7) ≠
      fixedWidthSmul 8 (1 : ZMod 7) + fixedWidthSmul 8 (1 : ZMod 7) := by
  native_decide

/-- **Negative control (`mulMul`).** With `k1 = k2 = 8`, truncation makes
    `[8]•([8]B) = [8 mod 7]•([8 mod 7]B) = [1]•[1]B = [1]B`, but
    `[8*8]B` reads as `[64 mod 16]B = [0]B`. -/
theorem fixedWidth_mulMul_false :
    fixedWidthSmul 8 (fixedWidthSmul 8 (1 : ZMod 7)) ≠
      fixedWidthSmul (8 * 8) (1 : ZMod 7) := by
  native_decide

end LeanFormalization
