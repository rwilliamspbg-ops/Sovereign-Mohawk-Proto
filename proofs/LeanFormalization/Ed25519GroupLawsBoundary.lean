import Mathlib
import LeanFormalization.Ed25519
import LeanFormalization.Ed25519VerificationEquation
import LeanFormalization.Ed25519ScalarMulStructure

/-!
# `Ed25519GroupLaws`: declaration form, refutation of the unrestricted bundle, and the named residual

This module is the **boundary module** for the `Ed25519GroupLaws` hypothesis.
It does three things, in order of increasing strength:

1. **Records the declaration form.** `Ed25519GroupLaws` (in
   `LeanFormalization/Ed25519VerificationEquation.lean:73`) is a `structure`
   with four fields — `addMul`, `mulMul`, `congMul`, `injective` — each a
   `∀`-quantified proposition about the unaudited `affineScalarMulImpl` /
   `affineAdd`. It is *not* an `axiom`, a `variable`, a `parameter`, or a
   structure field of anything else: it is an explicit argument to every
   consumer, so the assumption is visible in every theorem statement that needs
   it. `#print axioms` on the consumers reports no extra axiom (the bundle is
   a hypothesis, not a trust anchor).

2. **Refutes the unrestricted bundle at the real base point.** The
   implementation reads exactly 256 bits, so exponents are reduced mod `2^256`,
   not mod the group order `L`. Since `L` is odd and `2^256` is a power of two,
   `L ∤ 2^256`, and the law `addMul` at `(k1, k2) = (2^255, 2^255)` demands
   `(2^255 + 2^255)·B = 2^255·B + 2^255·B`. The left side is `0·B = O` (the
   point at infinity, because `2^256` truncates to zero bits); the right side
   is a finite point. The two are unequal, so the bundle cannot hold for
   `affineBase`. This is a machine-checked refutation, not a remark.

3. **Isolates the residual in a named, visible form.**
   `Ed25519GroupLawsResidual` states the three *substantive* laws with the
   domain conditions the implementation actually supports (`k1, k2, k1+k2 < 2^256`
   for `addMul`; the same for `mulMul`; canonical exponents for `injective`),
   and is documented as **not proved here**. It is the **2^256-window bundle**,
   not the canonical mod-L bundle: the canonical-exponent migration
   (`CanonicalGroupLawMigration`) consumes `CanonicalGroupLaws` with
   `instG`/`hadd`, whose exponents live in `[0, L)` and whose `addMul`/`mulMul`
   reduce the argument mod `L`. The residual is a different, weaker scoped
   bundle and is not what the migration needs. The one field that is *not* an
   assumption — `congMul` restricted to canonical exponents — is proved below
   in full: on `[0, L)` congruence mod `L` is equality, so that field is
   vacuous.

### Honest status

* Proved here: the refutation of the unrestricted bundle, the vacuity of
  canonical `congMul`, and the fact that the residual bundle is a strict
  weakening of the unrestricted one (so nothing is gained by pretending the
  unrestricted form holds).
* **Not proved:** the residual bundle itself. The missing ingredient is
  associativity of `affineAdd` on the curve (in-tree as
  `affineAdd_associative_of_complete`, conditional on sixteen completeness
  hypotheses) combined with the double-and-add fold recurrence
  (`smulFold`). Neither is discharged here; see the comment on
  `Ed25519GroupLawsResidual` for the exact gap.
* `native_decide` is used only in the two closed IEEE/Nat computations that
  exhibit the wraparound and the finite sum — both negative controls, never in
  a capstone. It is listed in
  `scripts/ci/check_native_decide_trust.py` with this reason.
-/

namespace LeanFormalization

/-! ### 1. The wraparound: `2^256 · B` is the point at infinity -/

/-- The implementation reads 256 bits, so `2^256 · B = 0·B = O`. -/
theorem smul_two_pow_256_isInfinity :
    (affineScalarMulImpl (2 ^ 256) affineBase).inf = true := by
  native_decide

/-- `2^255·B + 2^255·B` is a *finite* point: the two halves do not cancel to
    the identity, so the two sides of `addMul` at this pair genuinely differ. -/
theorem smul_two_pow_255_add_self_isFinite :
    (affineAdd (affineScalarMulImpl (2 ^ 255) affineBase)
      (affineScalarMulImpl (2 ^ 255) affineBase)).inf = false := by
  native_decide

/-- **NEGATIVE CONTROL / REFUTATION.** `Ed25519GroupLaws affineBase` is
    uninhabited: the unrestricted `addMul` law fails at `(2^255, 2^255)` because
    the implementation truncates exponents mod `2^256` while the law expects
    them mod `L`. This is why the unrestricted bundle cannot be discharged by
    any amount of curve arithmetic — the obstruction is semantic, not missing
    Mathlib facilities. -/
theorem ed25519GroupLaws_unrestricted_false : ¬ Ed25519GroupLaws affineBase := by
  intro h
  have hEq := h.addMul (2 ^ 255) (2 ^ 255)
  have hL : (affineScalarMulImpl (2 ^ 256) affineBase).inf = true := smul_two_pow_256_isInfinity
  have hR : (affineAdd (affineScalarMulImpl (2 ^ 255) affineBase)
      (affineScalarMulImpl (2 ^ 255) affineBase)).inf = false :=
    smul_two_pow_255_add_self_isFinite
  have hEq' : affineScalarMulImpl (2 ^ 255 + 2 ^ 255) affineBase =
      affineAdd (affineScalarMulImpl (2 ^ 255) affineBase)
        (affineScalarMulImpl (2 ^ 255) affineBase) := hEq
  rw [show 2 ^ 255 + 2 ^ 255 = 2 ^ 256 by norm_num] at hEq'
  have hL' : (affineAdd (affineScalarMulImpl (2 ^ 255) affineBase)
      (affineScalarMulImpl (2 ^ 255) affineBase)).inf = true := by
    rw [← hEq']
    exact hL
  exact absurd hL' (by rw [hR]; norm_num)

/-! ### 2. Canonical `congMul` is vacuous (no assumption) -/

/-- For exponents in `[0, L)`, congruence mod `L` *is* equality, so the
    `congMul` field adds no assumption in the canonical window. This is the
    one part of the bundle that is proved, not assumed. -/
theorem congMul_canonical (k1 k2 : Nat) (hk1 : k1 < ed25519L) (hk2 : k2 < ed25519L)
    (h : Nat.ModEq ed25519L k1 k2) :
    affineScalarMulImpl k1 affineBase = affineScalarMulImpl k2 affineBase := by
  have hk : k1 = k2 := by
    simp only [Nat.ModEq] at h
    rw [Nat.mod_eq_of_lt hk1, Nat.mod_eq_of_lt hk2] at h
    exact h
  rw [hk]

/-! ### 3. The named residual -/

/-- **The residual, stated explicitly and named.**

The unrestricted `Ed25519GroupLaws` is refuted (see above). What the curve
audit actually has to produce is the following scoped bundle, whose domain
conditions mirror the implementation's 256-bit fixed width:

* `addMul_scoped` / `mulMul_scoped` hold only when the exponent arithmetic does
  not leave the 256-bit window (`k1, k2, k1*k2 < 2^256`, and `k1+k2 < 2^256`
  for `addMul`);
* `injective_canonical` is the existing cancellation law on `[0, L)`.

**This structure is not inhabited by anything proved in this repository**, and
this module does not claim it is. The gap is precisely: associativity of
`affineAdd` on the curve (in-tree as `affineAdd_associative_of_complete`,
conditional on sixteen completeness hypotheses: on-curve equations for `P, Q, R`,
`inf`-false, `x ≠ 0`, four Montgomery-`u` distinctness conditions, four
`y ≠ 1` conditions, plus the derived `IsSquare (-1)` and `d` nonsquareness)
combined with the double-and-add fold recurrence `smulFold`. The fold recurrence
is not an independent axiom — it follows from associativity plus the definition
of `smulStep` — but proving that implication is the curve-audit item and is
not attempted here.

`congMul` is *not* a field of this residual: on canonical exponents it is
vacuous (`congMul_canonical`), and the unrestricted form is refuted by
`ed25519GroupLaws_unrestricted_false` together with the fact that the
implementation's period is `2^256`, not `L`. -/
structure Ed25519GroupLawsResidual (B : AffinePoint) where
  /-- `(k1+k2)·B = k1·B + k2·B` inside the 256-bit window. -/
  addMul_scoped : ∀ k1 k2 : Nat, k1 < 2 ^ 256 → k2 < 2 ^ 256 → k1 + k2 < 2 ^ 256 →
    affineScalarMulImpl (k1 + k2) B =
      affineAdd (affineScalarMulImpl k1 B) (affineScalarMulImpl k2 B)
  /-- `k1·(k2·B) = (k1*k2)·B` inside the 256-bit window. -/
  mulMul_scoped : ∀ k1 k2 : Nat, k1 < 2 ^ 256 → k2 < 2 ^ 256 → k1 * k2 < 2 ^ 256 →
    affineScalarMulImpl k1 (affineScalarMulImpl k2 B) =
      affineScalarMulImpl (k1 * k2) B
  /-- Cancellation on canonical exponents `[0, L)`. -/
  injective_canonical : ∀ k1 k2 : Nat, k1 < ed25519L → k2 < ed25519L →
    affineScalarMulImpl k1 B = affineScalarMulImpl k2 B →
    Nat.ModEq ed25519L k1 k2

/-- Scoping is a weakening, not an upgrade: the unrestricted bundle implies the
    residual bundle by projection. Recorded so the direction of the patch is
    explicit — the patch cannot make a false assumption true, it only asks for
    less. -/
theorem residual_of_unrestricted (B : AffinePoint) (h : Ed25519GroupLaws B) :
    Ed25519GroupLawsResidual B where
  addMul_scoped := fun k1 k2 _ _ _ => h.addMul k1 k2
  mulMul_scoped := fun k1 k2 _ _ _ => h.mulMul k1 k2
  injective_canonical := h.injective

end LeanFormalization
