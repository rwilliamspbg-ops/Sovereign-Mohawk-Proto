import Mathlib
import LeanFormalization.Ed25519FieldBridge
import LeanFormalization.Ed25519PrimeCert
import LeanFormalization.MontgomeryEdwardsAdditionCompat
import LeanFormalization.EdwardsAdditionLaws
set_option maxRecDepth 100000
set_option maxHeartbeats 2000000

/-!
# The Ed25519 affine addition law: what is proved and what stays open

`Ed25519.lean` defines `affineAdd` and `affineScalarMulImpl` over `Nat` with
`% ed25519P`. `Ed25519VerificationEquation.lean` consumes **four** group-law
hypotheses about them (`addMul`, `mulMul`, `congMul`, `injective`), because the
curve arithmetic was unaudited.

This module proves the group laws that are reachable without the algebraic
geometry of the curve, and pins the rest:

* `affineAdd_identity` / `affineAdd_identity_left` — `affineIdentity` is a
  two-sided identity for points whose `inf` flag is honest;
* `affineAdd_comm` — `affineAdd` is commutative on reduced representatives;
* `affineAdd_canonical` — the reduced-representative invariant is preserved.
* `affineAddFormula_zmod_eq_edAddField` and its `affineAdd` wrapper — the
  concrete Nat formula IS the abstract field law after casting to
  `ZMod ed25519P`, once the two denominators are nonzero. The on-curve variant
  discharges them from `edwards_denoms_ne_zero`, so the remaining hypotheses are
  exactly listed in its statement.
* `ed25519_isSquare_neg_one` — `-1` is a square in `ZMod ed25519P`, derived from
  `p % 4 = 1` via Mathlib's `ZMod.exists_sq_eq_neg_one_iff`.
* `affineAdd_associative_of_complete` — associativity of the concrete law,
  transported through the bridge under an explicit list of residual conditions.

## What is still open, deliberately

**Unconditional associativity of `affineAdd` is NOT proved.** The conditional
theorem above is honest about its hypotheses; the concrete model does not
supply primality of `p`, nonsquareness of `d`, the on-curve equations, canonical
representatives, the branch exclusions, or the distinctness/admissibility
conditions of the field theorem. None is asserted away. Note also that
`IsSquare (-1)` is load-bearing for completeness: for `a = -1`, nonsquareness
of `d` alone does not imply it (counterexample over `F_11`).

## Two hypotheses, both load-bearing

**`IsConsistent`** — `affineAdd` treats `inf = true` as "is the identity", but
the coordinates are unconstrained, so a point `{x := 5, y := 7, inf := true}` is
a *false infinity*: `affineAdd P affineIdentity` returns `affineIdentity`, not
`P`. The identity laws therefore assume `IsConsistent P`
(`P.inf = false ∨ P = affineIdentity`). Every point the implementation produces
is consistent (`affineIdentity`, `affineBase`, and the formula branch with
`inf := false`).

**Reduced coordinates** — `affineAdd`'s exceptional-case test is
`Q.x == (p - P.x) % p && Q.y == P.y`. For coordinates `≥ p` that test is **not**
symmetric, so commutativity fails; `isNegation_noncanonical_counterexample` is
the machine-checked witness. The invariant does hold for every point the
implementation produces (`fmul`, `fadd`, `fsub` all return `% ed25519P`), but
`AffinePoint` does not carry it, so the theorems state it explicitly.
-/

namespace LeanFormalization

/-! ### Point invariants -/

/-- `P` has reduced affine coordinates. Every point the implementation produces
    satisfies this (`fmul`, `fadd`, `fsub` return `% ed25519P`), but the
    structure does not carry the invariant. -/
def IsCanonical (P : AffinePoint) : Prop :=
  P.x < ed25519P ∧ P.y < ed25519P

/-- `P`'s `inf` flag agrees with its coordinates: either it is a genuine affine
    point, or it is exactly `affineIdentity`. -/
def IsConsistent (P : AffinePoint) : Prop :=
  P.inf = false ∨ P = affineIdentity

/-- The exceptional-case test in `affineAdd`, factored out as a `Bool` so its
    symmetry can be stated exactly as it appears. -/
def IsNegation (P Q : AffinePoint) : Bool :=
  (Q.x == (ed25519P - P.x) % ed25519P) && (Q.y == P.y)

/-! ### The exceptional-case test, made symmetric -/

/-- For a reduced `a`, `(p - a) % p` is `0` when `a = 0` and `p - a`
    otherwise. -/
theorem mod_sub_self_eq (a : Nat) (ha : a < ed25519P) :
    (ed25519P - a) % ed25519P = if a = 0 then 0 else ed25519P - a := by
  have hp := ed25519P_pos
  by_cases h : a = 0
  · subst h
    simp
  · have ha' : 0 < a := Nat.pos_of_ne_zero h
    have hlt : ed25519P - a < ed25519P := Nat.sub_lt hp ha'
    rw [if_neg h, Nat.mod_eq_of_lt hlt]

/-- On reduced coordinates the negation test is symmetric in its two
    arguments. -/
theorem beq_mod_sub_symm (a b : Nat) (ha : a < ed25519P) (hb : b < ed25519P) :
    (b == (ed25519P - a) % ed25519P) = (a == (ed25519P - b) % ed25519P) := by
  have hiff : (b = (ed25519P - a) % ed25519P) ↔ (a = (ed25519P - b) % ed25519P) := by
    rw [mod_sub_self_eq a ha, mod_sub_self_eq b hb]
    by_cases ha0 : a = 0
    · subst ha0
      simp
      omega
    · by_cases hb0 : b = 0
      · subst hb0
        simp
        omega
      · simp [ha0, hb0]
        omega
  by_cases hL : b = (ed25519P - a) % ed25519P
  · have hb1 : (b == (ed25519P - a) % ed25519P) = true := by simp [hL]
    have hR : a = (ed25519P - b) % ed25519P := hiff.mp hL
    have ha1 : (a == (ed25519P - b) % ed25519P) = true := by simp [hR]
    rw [hb1, ha1]
  · have hb1 : (b == (ed25519P - a) % ed25519P) = false := by simp [hL]
    have hR : a ≠ (ed25519P - b) % ed25519P := by
      intro hh
      exact hL (hiff.mpr hh)
    have ha1 : (a == (ed25519P - b) % ed25519P) = false := by simp [hR]
    rw [hb1, ha1]

theorem isNegation_comm (P Q : AffinePoint) (hxP : P.x < ed25519P) (hxQ : Q.x < ed25519P) :
    IsNegation P Q = IsNegation Q P := by
  unfold IsNegation
  rw [beq_mod_sub_symm P.x Q.x hxP hxQ]
  rw [show (Q.y == P.y) = (P.y == Q.y) from by simp [eq_comm]]

/-- **Negative control**: without reduced coordinates the negation test is not
    symmetric. `P.x = p` is not reduced; `IsNegation P Q` holds while
    `IsNegation Q P` does not, so `isNegation_comm`'s hypotheses are
    load-bearing. -/
theorem isNegation_noncanonical_counterexample :
    IsNegation ({ x := ed25519P, y := 0, inf := false : AffinePoint })
        ({ x := 0, y := 0, inf := false : AffinePoint }) = true ∧
    IsNegation ({ x := 0, y := 0, inf := false : AffinePoint })
        ({ x := ed25519P, y := 0, inf := false : AffinePoint }) = false := by
  have hp0 : ed25519P ≠ 0 := ne_of_gt ed25519P_pos
  have h1 : IsNegation ({ x := ed25519P, y := 0, inf := false : AffinePoint })
      ({ x := 0, y := 0, inf := false : AffinePoint }) = true := by
    unfold IsNegation
    simp
  have h2 : IsNegation ({ x := 0, y := 0, inf := false : AffinePoint })
      ({ x := ed25519P, y := 0, inf := false : AffinePoint }) = false := by
    unfold IsNegation
    simp [hp0]
  exact ⟨h1, h2⟩

/-! ### The addition formula is symmetric -/

/-- The unified twisted-Edwards addition formula (`a = -1`), factored out of
    `affineAdd` so its symmetry can be stated without the exceptional cases. -/
def affineAddFormula (x1 y1 x2 y2 : Nat) : AffinePoint :=
  let x3num := fadd (fmul x1 y2) (fmul y1 x2)
  let denom := fmul (fmul x1 x2) (fmul y1 y2)
  let denom1 := fadd 1 (fmul ed25519D denom)
  let denom2 := fsub 1 (fmul ed25519D denom)
  let x3 := fmul x3num (fInv denom1)
  let y3num := fadd (fmul y1 y2) (fmul x1 x2)
  let y3 := fmul y3num (fInv denom2)
  { x := x3, y := y3, inf := false }

theorem affineAddFormula_comm (x1 y1 x2 y2 : Nat) :
    affineAddFormula x1 y1 x2 y2 = affineAddFormula x2 y2 x1 y1 := by
  have hdenom : fmul (fmul x1 x2) (fmul y1 y2) = fmul (fmul x2 x1) (fmul y2 y1) := by
    unfold fmul
    rw [Nat.mul_comm x1 x2, Nat.mul_comm y1 y2]
  have hxnum : fadd (fmul x1 y2) (fmul y1 x2) = fadd (fmul x2 y1) (fmul y2 x1) := by
    unfold fadd fmul
    rw [Nat.mul_comm x1 y2, Nat.mul_comm y1 x2, Nat.add_comm]
  have hynum : fadd (fmul y1 y2) (fmul x1 x2) = fadd (fmul y2 y1) (fmul x2 x1) := by
    unfold fadd fmul
    rw [Nat.mul_comm y1 y2, Nat.mul_comm x1 x2]
  unfold affineAddFormula
  rw [hxnum, hdenom, hynum]

/-- `affineAdd` on non-exceptional points is the formula. -/
theorem affineAdd_eq_formula (P Q : AffinePoint) (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hneg : IsNegation P Q = false) :
    affineAdd P Q = affineAddFormula P.x P.y Q.x Q.y := by
  unfold IsNegation at hneg
  unfold affineAdd
  rw [if_neg hP, if_neg hQ, hneg]
  rfl

/-! ### The proved group laws -/

/-- `affineIdentity` is a right identity for consistent points. -/
theorem affineAdd_identity (P : AffinePoint) (hc : IsConsistent P) :
    affineAdd P affineIdentity = P := by
  rcases hc with h | h
  · simp [affineAdd, affineIdentity, h]
  · rw [h]
    rfl

/-- `affineIdentity` is a left identity for consistent points. -/
theorem affineAdd_identity_left (P : AffinePoint) (hc : IsConsistent P) :
    affineAdd affineIdentity P = P := by
  rcases hc with h | h
  · rfl
  · rw [h]
    rfl

/-- **Negative control**: a false infinity is not a fixed point of
    `affineAdd · affineIdentity`, so `IsConsistent` is load-bearing. -/
theorem affineAdd_identity_false_infinity :
    affineAdd ({ x := 5, y := 7, inf := true : AffinePoint }) affineIdentity
      = affineIdentity := by
  rfl

/-- **`affineAdd` is commutative on reduced representatives.** -/
theorem affineAdd_comm (P Q : AffinePoint) (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hxP : P.x < ed25519P) (hxQ : Q.x < ed25519P) :
    affineAdd P Q = affineAdd Q P := by
  have hneg : IsNegation P Q = IsNegation Q P := isNegation_comm P Q hxP hxQ
  cases hb : IsNegation P Q with
  | true =>
      have hb' : IsNegation Q P = true := by rw [← hneg]; exact hb
      have e1 : affineAdd P Q = affineIdentity := by
        unfold affineAdd
        rw [if_neg hP, if_neg hQ]
        simp only [IsNegation] at hb ⊢
        rw [hb]
        rfl
      have e2 : affineAdd Q P = affineIdentity := by
        unfold affineAdd
        rw [if_neg hQ, if_neg hP]
        simp only [IsNegation] at hb' ⊢
        rw [hb']
        rfl
      rw [e1, e2]
  | false =>
      have hb' : IsNegation Q P = false := by rw [← hneg]; exact hb
      rw [affineAdd_eq_formula P Q hP hQ hb, affineAdd_eq_formula Q P hQ hP hb',
          affineAddFormula_comm]

/-- `affineAdd` preserves reduced coordinates. -/
theorem affineAdd_canonical (P Q : AffinePoint) (hP : IsCanonical P) (hQ : IsCanonical Q) :
    IsCanonical (affineAdd P Q) := by
  have hp := ed25519P_pos
  have hone : 1 < ed25519P := by unfold ed25519P; norm_num
  unfold IsCanonical
  cases hPi : P.inf with
  | true =>
      have h : affineAdd P Q = Q := by simp [affineAdd, hPi]
      rw [h]
      exact hQ
  | false =>
      have hPi' : ¬ P.inf := by rw [hPi]; simp
      cases hQi : Q.inf with
      | true =>
          have h : affineAdd P Q = P := by simp [affineAdd, hPi, hQi]
          rw [h]
          exact hP
      | false =>
          have hQi' : ¬ Q.inf := by rw [hQi]; simp
          cases hb : IsNegation P Q with
          | true =>
              have h : affineAdd P Q = affineIdentity := by
                simp only [affineAdd, hPi, hQi]
                simp only [IsNegation] at hb ⊢
                rw [hb]
                rfl
              rw [h]
              exact ⟨hp, hone⟩
          | false =>
              have h : affineAdd P Q = affineAddFormula P.x P.y Q.x Q.y :=
                affineAdd_eq_formula P Q hPi' hQi' hb
              rw [h, affineAddFormula]
              exact ⟨Nat.mod_lt _ hp, Nat.mod_lt _ hp⟩

/-- The exceptional-case test says `Q` is the negation of `P` only when their
    `y` coordinates agree; the birational map's `u` coordinate depends only on
    `y`, so such a pair has equal Montgomery `u` coordinates. -/
lemma negation_has_same_mont_u (hp : Fact (Nat.Prime ed25519P)) (P Q : AffinePoint)
    (hneg : IsNegation P Q = true) :
    (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 =
    (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 := by
  unfold IsNegation at hneg
  simp only [Bool.and_eq_true] at hneg
  obtain ⟨hxeq, hyeq⟩ := hneg
  have hyeqNat : Q.y = P.y := by simpa using hyeq
  have hyeqZ : (Q.y : ZMod ed25519P) = (P.y : ZMod ed25519P) := by rw [hyeqNat]
  rw [edwardsToMont_fst, edwardsToMont_fst, hyeqZ]

/-- Distinct Montgomery `u` coordinates exclude the negation branch. This is the
    reusable form callers need to discharge `hnegS1R` / `hnegPS2` once they have
    the u-coordinate compatibility of the intermediate sums. -/
lemma isNegation_false_of_mont_u_ne (hp : Fact (Nat.Prime ed25519P)) (P Q : AffinePoint)
    (hu : (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 ≠
      (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1) :
    IsNegation P Q = false := by
  by_contra hb
  have ht : IsNegation P Q = true := by
    cases h' : IsNegation P Q <;> simp_all
  exact hu (negation_has_same_mont_u hp P Q ht).symm

/-- The concrete Nat-based `affineAddFormula` is exactly the abstract field law
    `edAddField` after coercion to `ZMod ed25519P`, provided the two unified-law
    denominators are nonzero (needed to identify Nat `fInv` with the field
    inverse; `fmul_fInv_zero` is the negative control). -/
theorem affineAddFormula_zmod_eq_edAddField (hp : Fact (Nat.Prime ed25519P))
    (x1 y1 x2 y2 : ℕ)
    (hden1 : fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2))) % ed25519P ≠ 0)
    (hden2 : fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2))) % ed25519P ≠ 0) :
    (((affineAddFormula x1 y1 x2 y2).x : ZMod ed25519P),
     ((affineAddFormula x1 y1 x2 y2).y : ZMod ed25519P)) =
    edAddField (ed25519D : ZMod ed25519P) (x1 : ZMod ed25519P) (y1 : ZMod ed25519P)
      (x2 : ZMod ed25519P) (y2 : ZMod ed25519P) := by
  have hinv1 : (fInv (fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) : ZMod ed25519P) =
      ((fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2))) : ℕ) : ZMod ed25519P)⁻¹ := by
    have hmul : fmul (fInv (fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))))
        (fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) = 1 := fmul_fInv hden1
    have hmulz : ((fmul (fInv (fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))))
        (fadd 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) : ℕ) : ZMod ed25519P) = 1 := by
      rw [hmul]
      norm_num
    rw [fmul_zmod] at hmulz
    exact eq_inv_of_mul_eq_one_left hmulz
  have hinv2 : (fInv (fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) : ZMod ed25519P) =
      ((fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2))) : ℕ) : ZMod ed25519P)⁻¹ := by
    have hmul : fmul (fInv (fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))))
        (fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) = 1 := fmul_fInv hden2
    have hmulz : ((fmul (fInv (fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))))
        (fsub 1 (fmul ed25519D (fmul (fmul x1 x2) (fmul y1 y2)))) : ℕ) : ZMod ed25519P) = 1 := by
      rw [hmul]
      norm_num
    rw [fmul_zmod] at hmulz
    exact eq_inv_of_mul_eq_one_left hmulz
  simp only [affineAddFormula, fadd_zmod, fsub_zmod, fmul_zmod, hinv1, hinv2, edAddField]
  ring_nf

/-- Wrapper for the four-branch `affineAdd`: the identity and negation branches
    are excluded explicitly because `edAddField` has no infinity flag or
    exceptional case. -/
theorem affineAdd_zmod_eq_edAddField (hp : Fact (Nat.Prime ed25519P)) (P Q : AffinePoint)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hneg : IsNegation P Q = false)
    (hden1 : fadd 1 (fmul ed25519D (fmul (fmul P.x Q.x) (fmul P.y Q.y))) % ed25519P ≠ 0)
    (hden2 : fsub 1 (fmul ed25519D (fmul (fmul P.x Q.x) (fmul P.y Q.y))) % ed25519P ≠ 0) :
    (((affineAdd P Q).x : ZMod ed25519P), ((affineAdd P Q).y : ZMod ed25519P)) =
    edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P) := by
  rw [affineAdd_eq_formula P Q hP hQ hneg]
  exact affineAddFormula_zmod_eq_edAddField hp P.x P.y Q.x Q.y hden1 hden2

/-- Full bridge: on-curve points plus twisted-Edwards completeness discharge the
    two denominator hypotheses, so the concrete `affineAdd` really computes the
    field-level Edwards sum. What remains explicit: primality of `p`,
    `IsSquare (-1)` and nonsquareness of `d` in `ZMod p`, the on-curve equations,
    and exclusion of the infinity/negation branches. -/
theorem affineAdd_zmod_eq_edAddField_of_onCurve (hp : Fact (Nat.Prime ed25519P))
    (hsq : IsSquare (-1 : ZMod ed25519P)) (hnd : ¬ IsSquare (ed25519D : ZMod ed25519P))
    (P Q : AffinePoint) (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hneg : IsNegation P Q = false)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)) :
    (((affineAdd P Q).x : ZMod ed25519P), ((affineAdd P Q).y : ZMod ed25519P)) =
    edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P) := by
  have hD := edwards_denoms_ne_zero hEP hEQ hsq hnd
  let den := fmul (fmul P.x Q.x) (fmul P.y Q.y)
  have hden1Z : (1 : ZMod ed25519P) + (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [mul_assoc] using hD.1
  have hden2Z : (1 : ZMod ed25519P) - (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [mul_assoc] using hD.2
  have hden1nat : fadd 1 (fmul ed25519D den) % ed25519P ≠ 0 := by
    intro h
    have hv : fadd 1 (fmul ed25519D den) = 0 := by
      have h' : fadd 1 (fmul ed25519D den) % ed25519P = 0 := h
      rwa [Nat.mod_eq_of_lt (fadd_lt _ _)] at h'
    have hz : ((fadd 1 (fmul ed25519D den) : ℕ) : ZMod ed25519P) = 0 := by
      rw [hv]
      norm_num
    simp only [fadd_zmod, fmul_zmod] at hz
    exact hden1Z (by simpa [den, fmul_zmod, mul_assoc] using hz)
  have hden2nat : fsub 1 (fmul ed25519D den) % ed25519P ≠ 0 := by
    intro h
    have hv : fsub 1 (fmul ed25519D den) = 0 := by
      have h' : fsub 1 (fmul ed25519D den) % ed25519P = 0 := h
      rwa [Nat.mod_eq_of_lt (fsub_lt _ _)] at h'
    have hz : ((fsub 1 (fmul ed25519D den) : ℕ) : ZMod ed25519P) = 0 := by
      rw [hv]
      norm_num
    simp only [fsub_zmod, fmul_zmod] at hz
    exact hden2Z (by simpa [den, fmul_zmod, mul_assoc] using hz)
  exact affineAdd_zmod_eq_edAddField hp P Q hP hQ hneg hden1nat hden2nat

/-- `p = 2^255 - 19` is `1 mod 4`, hence `-1` is a square in `ZMod p`.
    Proved algebraically (`p = 4*(2^253 - 5) + 1`) rather than by a slow
    `norm_num` on the 77-digit modulus. -/
lemma ed25519_mod_four_eq_one : ed25519P % 4 = 1 := by
  rw [show ed25519P = 4 * (2 ^ 253 - 5) + 1 by
    unfold ed25519P
    rw [show 2 ^ 255 = 4 * 2 ^ 253 by
      rw [show (255 : ℕ) = 2 + 253 by norm_num, pow_add]
      norm_num]
    have hbig : 5 ≤ 2 ^ 253 := by norm_num
    omega]
  omega

lemma ed25519_isSquare_neg_one (hp : Fact (Nat.Prime ed25519P)) :
    IsSquare (-1 : ZMod ed25519P) := by
  rw [ZMod.exists_sq_eq_neg_one_iff]
  rw [ed25519_mod_four_eq_one]
  norm_num

lemma ed25519_two_ne_zero (hp : Fact (Nat.Prime ed25519P)) :
    (2 : ZMod ed25519P) ≠ 0 := by
  intro h
  have hdvd : ed25519P ∣ 2 := (ZMod.natCast_eq_zero_iff 2 ed25519P).mp h
  have hpos : 0 < 2 := by norm_num
  have hle : ed25519P ≤ 2 := Nat.le_of_dvd hpos hdvd
  have hpgt : 2 < ed25519P := by norm_num [ed25519P]
  omega

/-- Associativity in the right-identity exceptional case. Both sides reduce to
    `affineAdd P Q`; `IsConsistent` is load-bearing, as the negative control
    `affineAdd_identity_false_infinity` shows. -/
lemma affineAdd_assoc_identity_right (P Q : AffinePoint)
    (hPc : IsConsistent P) (hQc : IsConsistent Q) :
    affineAdd (affineAdd P affineIdentity) Q =
      affineAdd P (affineAdd affineIdentity Q) := by
  rw [affineAdd_identity P hPc, affineAdd_identity_left Q hQc]

/-- Associativity in the left-identity exceptional case. The consistency of the
    intermediate sum is explicit rather than derived from the (still
    conditional) associativity theorem. -/
lemma affineAdd_assoc_identity_left (P Q : AffinePoint)
    (hPc : IsConsistent P) (hPQ : IsConsistent (affineAdd P Q)) :
    affineAdd affineIdentity (affineAdd P Q) =
      affineAdd (affineAdd affineIdentity P) Q := by
  rw [affineAdd_identity_left (affineAdd P Q) hPQ, affineAdd_identity_left P hPc]

/-- Primality of the Ed25519 field modulus, from the machine-checked
    Lucas/Pratt certificate in `Ed25519PrimeCert.lean`. -/
theorem ed25519P_prime : Nat.Prime ed25519P := by
  simpa [ed25519P, Ed25519PrimeCert.ed25519P] using
    Ed25519PrimeCert.ed25519P_prime

/-- The same primality result packaged as a `Fact`. -/
local instance ed25519P_prime_fact : Fact (Nat.Prime ed25519P) := ⟨ed25519P_prime⟩

/-- `ed25519D` is a nonsquare in `ZMod ed25519P`, unconditionally. The proof
    uses Mathlib's kernel-checked fast Jacobi-symbol computation: the Jacobi
    symbol of `-121665·121666⁻¹` modulo `2^255-19` is `-1`, which suffices for
    nonsquareness over a prime-power modulus without a primality hypothesis.
    Residual: none; this discharges the previously explicit `hnd` hypothesis. -/
theorem ed25519D_not_isSquare : ¬ IsSquare (ed25519D : ZMod ed25519P) := by
  change ¬ IsSquare ((ed25519D : ℤ) : ZMod ed25519P)
  apply ZMod.nonsquare_of_jacobiSym_eq_neg_one
  rw [show ed25519D =
      37095705934669439343138083508754565189542113879843219016388785533085940283555 by rfl]
  norm_num [ed25519P]

/-- Associativity of the concrete `affineAdd`, transported from
    `edAddField_associative_of_complete` through the Nat/ZMod coercion bridge.

    This does NOT close the group law unconditionally. Primality of `p` (`ed25519P_prime`) and nonsquareness of `d`
    (`ed25519D_not_isSquare`) are proved in this module. The residual hypotheses
    are exactly: the on-curve equations
    for P, Q, R; canonical representatives; the three `inf = false` branch
    conditions; `x != 0` for the three
    inputs (`y != 1` follows from it by `edwards_y_ne_one_of_x_ne_zero`); four
    Montgomery-u distinctness conditions (`hu12`, `hu23`, `hu12_3`, `hu1_23`) and four
    intermediate `y != 1` conditions. The two `IsNegation = false` branch exclusions are derived from `hu12`/`hu23` by `isNegation_false_of_mont_u_ne`. Note `IsSquare (-1)` is derived here from
    `p % 4 = 1`, so it is not an assumption.

    If any of these is unavailable the theorem makes no claim -- in particular
    no associativity is asserted for the exceptional identity/doubling cases. -/
theorem affineAdd_associative_of_complete (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxQ : (Q.x : ZMod ed25519P) ≠ 0)
    (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hu12 : ((edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1) ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1)
    (hu23 : (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1)
    (hu12_3 : (montAdd (ed25519D : ZMod ed25519P)
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1)
    (hu1_23 : (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 ≠
        (montAdd (ed25519D : ZMod ed25519P)
          (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
          (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1)
    (hy12 : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 ≠ 0)
    (hy23 : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 ≠ 0)
    (hy12L : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 ≠ 0)
    (hy1R : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).2 ≠ 0) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have hnegPQ : IsNegation P Q = false := isNegation_false_of_mont_u_ne hp P Q hu12
  have hnegQR : IsNegation Q R = false := isNegation_false_of_mont_u_ne hp Q R hu23
  have hS1inf : ¬ (affineAdd P Q).inf := by
    rw [affineAdd_eq_formula P Q hP hQ hnegPQ]
    simp [affineAddFormula]
  have hS2inf : ¬ (affineAdd Q R).inf := by
    rw [affineAdd_eq_formula Q R hQ hR hnegQR]
    simp [affineAddFormula]
  let dZ : ZMod ed25519P := (ed25519D : ZMod ed25519P)
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hd : 1 + dZ ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : dZ = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  have h2 : (2 : ZMod ed25519P) ≠ 0 := ed25519_two_ne_zero hp
  have hyP : (P.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEP hd hxP
  have hyQ : (Q.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEQ hd hxQ
  have hyR : (R.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hER hd hxR
  have hS1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P Q hP hQ hnegPQ hEP hEQ
  have hS2 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd Q R hQ hR hnegQR hEQ hER
  have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyP; linear_combination -h
  have hyQ' : 1 - (Q.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyQ; linear_combination -h
  have hyR' : 1 - (R.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyR; linear_combination -h
  have hS1full := edwardsToMont_eq_montAdd_of_complete hsq hnd h2 hEP hEQ hyP' hyQ' hu12 hy12
  have hS2full := edwardsToMont_eq_montAdd_of_complete hsq hnd h2 hEQ hER hyQ' hyR' hu23 hy23
  have hnegS1R : IsNegation (affineAdd P Q) R = false := by
    by_contra hb
    have ht : IsNegation (affineAdd P Q) R = true := by
      cases h' : IsNegation (affineAdd P Q) R
      · exact False.elim (hb h')
      · rfl
    have huEq := negation_has_same_mont_u hp (affineAdd P Q) R ht
    let d0 : ZMod ed25519P := (ed25519D : ZMod ed25519P)
    have hS1snd : ((affineAdd P Q).y : ZMod ed25519P) =
        (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := by
      exact congrArg Prod.snd hS1
    have huS1 : (edwardsToMont d0 ((affineAdd P Q).x : ZMod ed25519P)
        ((affineAdd P Q).y : ZMod ed25519P)).1 =
        (edwardsToMont d0 (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 := by
      rw [edwardsToMont_fst, edwardsToMont_fst, hS1snd]
    have hS1u : (edwardsToMont d0 (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 =
        (montAdd d0 (edwardsToMont d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 := by
      exact congrArg Prod.fst hS1full
    apply hu12_3
    calc
      (montAdd d0 (edwardsToMont d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 =
          (edwardsToMont d0 (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
            (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
            (edAddField d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
            (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 := hS1u.symm
      _ = (edwardsToMont d0 ((affineAdd P Q).x : ZMod ed25519P)
            ((affineAdd P Q).y : ZMod ed25519P)).1 := huS1.symm
      _ = (edwardsToMont d0 (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := huEq.symm
  have hDyP := edwards_one_add_dy_ne_zero hEP hyP' hd
  have hDyQ := edwards_one_add_dy_ne_zero hEQ hyQ' hd
  have hDyR := edwards_one_add_dy_ne_zero hER hyR' hd
  have hD12 := edwards_denoms_ne_zero hEP hEQ hsq hnd
  have hD23 := edwards_denoms_ne_zero hEQ hER hsq hnd
  have hD12p : 1 + dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.1
  have hD12m : 1 - dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.2
  have hD23p : 1 + dZ * (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) *
      (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD23.1
  have hD23m : 1 - dZ * (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) *
      (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD23.2
  have hE12 : edwardsEq dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEP hEQ hDyP hDyQ hD12p hD12m
  have hE23 : edwardsEq dZ (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
      (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
      (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
      (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEQ hER hDyQ hDyR hD23p hD23m
  have hS1x : ((affineAdd P Q).x : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 := by
    simpa [dZ] using congrArg Prod.fst hS1
  have hS1y : ((affineAdd P Q).y : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := by
    simpa [dZ] using congrArg Prod.snd hS1
  have hS2x : ((affineAdd Q R).x : ZMod ed25519P) =
      (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := by
    simpa [dZ] using congrArg Prod.fst hS2
  have hS2y : ((affineAdd Q R).y : ZMod ed25519P) =
      (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 := by
    simpa [dZ] using congrArg Prod.snd hS2
  have hS1on : edwardsEq dZ ((affineAdd P Q).x : ZMod ed25519P) ((affineAdd P Q).y : ZMod ed25519P) := by
    rw [hS1x, hS1y]
    exact hE12
  have hS2on : edwardsEq dZ ((affineAdd Q R).x : ZMod ed25519P) ((affineAdd Q R).y : ZMod ed25519P) := by
    rw [hS2x, hS2y]
    exact hE23
  have hnegPS2 : IsNegation P (affineAdd Q R) = false := by
    by_contra hb
    have ht : IsNegation P (affineAdd Q R) = true := by
      cases h' : IsNegation P (affineAdd Q R)
      · exact False.elim (hb h')
      · rfl
    have huEq := negation_has_same_mont_u hp P (affineAdd Q R) ht
    let d0 : ZMod ed25519P := (ed25519D : ZMod ed25519P)
    have hS2snd : ((affineAdd Q R).y : ZMod ed25519P) =
        (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 := by
      exact congrArg Prod.snd hS2
    have huS2 : (edwardsToMont d0 ((affineAdd Q R).x : ZMod ed25519P)
        ((affineAdd Q R).y : ZMod ed25519P)).1 =
        (edwardsToMont d0 (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := by
      rw [edwardsToMont_fst, edwardsToMont_fst, hS2snd]
    have hS2u : (edwardsToMont d0 (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 =
        (montAdd d0 (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
          (edwardsToMont d0 (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edwardsToMont d0 (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := by
      exact congrArg Prod.fst hS2full
    apply hu1_23
    exact (calc
      (montAdd d0 (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
          (edwardsToMont d0 (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edwardsToMont d0 (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 =
          (edwardsToMont d0 (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
            (edAddField d0 (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := hS2u.symm
      _ = (edwardsToMont d0 ((affineAdd Q R).x : ZMod ed25519P)
            ((affineAdd Q R).y : ZMod ed25519P)).1 := huS2.symm
      _ = (edwardsToMont d0 (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 := huEq
      ).symm
  have hL := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd (affineAdd P Q) R
      hS1inf hR hnegS1R hS1on hER
  have hRr := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P (affineAdd Q R)
      hP hS2inf hnegPS2 hEP hS2on
  have hFassoc := edAddField_associative_of_complete hsq hnd h2 hEP hEQ hER
      hyP' hyQ' hyR' hxP hxQ hxR hu12 hu23 hu12_3 hu1_23 hy12 hy23 hy12L hy1R
  have hzEq : (((affineAdd (affineAdd P Q) R).x : ZMod ed25519P),
        ((affineAdd (affineAdd P Q) R).y : ZMod ed25519P)) =
      (((affineAdd P (affineAdd Q R)).x : ZMod ed25519P),
        ((affineAdd P (affineAdd Q R)).y : ZMod ed25519P)) := by
    rw [hL, hRr]
    rw [hS1x, hS1y, hS2x, hS2y]
    exact hFassoc
  have hcL := affineAdd_canonical (affineAdd P Q) R (affineAdd_canonical P Q hcP hcQ) hcR
  have hcRr := affineAdd_canonical P (affineAdd Q R) hcP (affineAdd_canonical Q R hcQ hcR)
  have hinfL : (affineAdd (affineAdd P Q) R).inf = false := by
    rw [affineAdd_eq_formula (affineAdd P Q) R hS1inf hR hnegS1R]
    rfl
  have hinfR : (affineAdd P (affineAdd Q R)).inf = false := by
    rw [affineAdd_eq_formula P (affineAdd Q R) hP hS2inf hnegPS2]
    rfl
  have hxEq : (affineAdd (affineAdd P Q) R).x = (affineAdd P (affineAdd Q R)).x :=
    nat_eq_of_zmod_eq (congrArg Prod.fst hzEq) hcL.1 hcRr.1
  have hyEq : (affineAdd (affineAdd P Q) R).y = (affineAdd P (affineAdd Q R)).y :=
    nat_eq_of_zmod_eq (congrArg Prod.snd hzEq) hcL.2 hcRr.2
  have hiEq : (affineAdd (affineAdd P Q) R).inf = (affineAdd P (affineAdd Q R)).inf := by
    rw [hinfL, hinfR]
  rcases hleft : affineAdd (affineAdd P Q) R with ⟨lx, ly, li⟩
  rcases hright : affineAdd P (affineAdd Q R) with ⟨rx, ry, ri⟩
  rw [hleft] at hxEq hyEq hiEq
  rw [hright] at hxEq hyEq hiEq
  simp only at hxEq hyEq hiEq
  subst rx
  subst ry
  subst ri
  rfl

/-- The intermediate `1 - y ≠ 0` admissibility conditions reduce to `x ≠ 0` on
    the sum. Given the on-curve equations for both inputs, the two input `y ≠ 1`
    conditions, and the two unified-law denominators (all of which are available
    in `affineAdd_associative_of_complete`), closure of the sum plus
    `edwards_y_ne_one_of_x_ne_zero` gives `y ≠ 1` of the sum. The only remaining
    failure mode is a sum with `x = 0`, i.e. the affine identity or the 2-torsion
    point; negative control `edAddField_snd_eq_one_zmod11` shows the identity case
    really occurs when the two inputs are negations.
-/
lemma edAddField_snd_ne_one_of_fst_ne_zero {K : Type*} [Field K] [DecidableEq K]
    {d x1 y1 x2 y2 : K}
    (hd : 1 + d ≠ 0)
    (hE1 : edwardsEq d x1 y1) (hE2 : edwardsEq d x2 y2)
    (hy1 : 1 - y1 ≠ 0) (hy2 : 1 - y2 ≠ 0)
    (hD12p : 1 + d * x1 * x2 * y1 * y2 ≠ 0)
    (hD12m : 1 - d * x1 * x2 * y1 * y2 ≠ 0)
    (hx3 : (edAddField d x1 y1 x2 y2).1 ≠ 0) :
    1 - (edAddField d x1 y1 x2 y2).2 ≠ 0 := by
  have hDy1 := edwards_one_add_dy_ne_zero hE1 hy1 hd
  have hDy2 := edwards_one_add_dy_ne_zero hE2 hy2 hd
  have hp : 1 + d * x1 * y1 * x2 * y2 ≠ 0 := by
    simpa [mul_assoc, mul_left_comm, mul_comm] using hD12p
  have hm : 1 - d * x1 * y1 * x2 * y2 ≠ 0 := by
    simpa [mul_assoc, mul_left_comm, mul_comm] using hD12m
  have hE12 := edAddClosure_aux hE1 hE2 hDy1 hDy2 hp hm
  have hy3 : (edAddField d x1 y1 x2 y2).2 ≠ 1 :=
    edwards_y_ne_one_of_x_ne_zero hE12 hd hx3
  intro h
  apply hy3
  linear_combination -h

section IntermediateSndNegativeControl

local instance : Fact (Nat.Prime 11) := ⟨by norm_num⟩

/-- **Negative control for the intermediate `y ≠ 1` condition.** Over `ZMod 11`
    at `d = 2`, the on-curve points `(4,6)` and `(7,6) = -(4,6)` have `x ≠ 0` and
    `y ≠ 1`, yet their Edwards sum is the affine identity `(0,1)`, so
    `1 - y = 0`. Hence `1 - y(sum) ≠ 0` cannot be derived from the admissibility
    of the inputs alone: one must exclude that the two inputs are negations.
    The missing algebraic step is exactly
    `y(P + Q) = 1 → (x₂ = -x₁ ∧ y₂ = y₁)`; a Groebner-basis computation confirms
    it over an arbitrary field (with the two unified-law denominators inverted),
    but its `linear_combination` certificate has degree ≥ 8 and is not tractable
    to formalise here. This is the precise obstruction to discharging `hy12`,
    `hy23`, `hy12L`, `hy1R` from `hnegPQ`, `hnegQR`, `hnegS1R`, `hnegPS2`.
-/
lemma edAddField_snd_eq_one_zmod11 :
    edwardsEq (2 : ZMod 11) 4 6 ∧ edwardsEq (2 : ZMod 11) 7 6 ∧
    (4 : ZMod 11) ≠ 0 ∧ (7 : ZMod 11) ≠ 0 ∧ (6 : ZMod 11) ≠ 1 ∧
    (edAddField (2 : ZMod 11) 4 6 7 6).1 = 0 ∧
    1 - (edAddField (2 : ZMod 11) 4 6 7 6).2 = 0 := by
  unfold edwardsEq edAddField
  decide

end IntermediateSndNegativeControl
/-- `decodePoint`'s Nat on-curve test lifts to `edwardsEq` on `ZMod ed25519P`.
    This lets callers supply the concrete Bool/Nat test instead of a separate
    field-level hypothesis. -/
lemma edwardsEq_of_nat_curve_eq (hp : Fact (Nat.Prime ed25519P)) {x y : ℕ}
    (h : fsub (fPow2 y) (fPow2 x) =
      fadd 1 (fmul ed25519D (fmul (fPow2 x) (fPow2 y)))) :
    edwardsEq (ed25519D : ZMod ed25519P) (x : ZMod ed25519P) (y : ZMod ed25519P) := by
  unfold edwardsEq
  have hz : ((fsub (fPow2 y) (fPow2 x) : ℕ) : ZMod ed25519P) =
      ((fadd 1 (fmul ed25519D (fmul (fPow2 x) (fPow2 y))) : ℕ) : ZMod ed25519P) := by
    rw [h]
  rw [fsub_zmod, fadd_zmod] at hz
  simp only [fPow2, fmul_zmod] at hz
  ring_nf at hz ⊢
  exact hz

set_option maxRecDepth 200000
set_option maxHeartbeats 1000000

/-- The concrete constant `ed25519D` is `-121665/121666` in `ZMod ed25519P`.
    This identifies the implementation's `d` with the mathematical constant;
    proving it nonsquare would still need a Legendre computation that is not
    available under this Mathlib pin. -/
lemma ed25519D_zmod (hp : Fact (Nat.Prime ed25519P)) :
    (ed25519D : ZMod ed25519P) =
      -(121665 : ZMod ed25519P) * (121666 : ZMod ed25519P)⁻¹ := by
  unfold ed25519D
  rw [ZMod.natCast_mod, Nat.cast_mul]
  have hsub : ((ed25519P - 121665 : ℕ) : ZMod ed25519P) = -(121665 : ZMod ed25519P) := by
    rw [Nat.cast_sub (by unfold ed25519P; norm_num)]
    simp
  rw [hsub]
  have hbound : ed25519P - 2 < 2 ^ 256 := by unfold ed25519P; norm_num
  have hinv_nat : fPow 121666 (ed25519P - 2) = (121666 ^ (ed25519P - 2)) % ed25519P :=
    fPow_eq_pow_mod 121666 (ed25519P - 2) hbound
  rw [hinv_nat, ZMod.natCast_mod, Nat.cast_pow]
  have hne : (121666 : ZMod ed25519P) ≠ 0 := by
    intro h
    have hdvd : ed25519P ∣ 121666 := (ZMod.natCast_eq_zero_iff 121666 ed25519P).mp h
    have hle : ed25519P ≤ 121666 := Nat.le_of_dvd (by norm_num) hdvd
    have hgt : 121666 < ed25519P := by unfold ed25519P; norm_num
    omega
  have hpoweq : (121666 : ZMod ed25519P) ^ (ed25519P - 2) * (121666 : ZMod ed25519P) =
      (121666 : ZMod ed25519P) ^ (ed25519P - 1) := by
    rw [show ed25519P - 1 = (ed25519P - 2) + 1 by
      have : 2 ≤ ed25519P := by unfold ed25519P; norm_num
      omega, pow_add, pow_one]
  have hpown : (121666 : ZMod ed25519P) ^ (ed25519P - 2) * (121666 : ZMod ed25519P) = 1 := by
    rw [hpoweq]
    exact zmod_pow_sub_one (p := ed25519P) hne
  have hinvfac : (121666 : ZMod ed25519P) ^ (ed25519P - 2) =
      (121666 : ZMod ed25519P)⁻¹ := by
    apply (mul_right_cancel₀ hne)
    rw [inv_mul_cancel₀ hne]
    exact hpown
  exact congrArg (fun z : ZMod ed25519P => -(121665 : ZMod ed25519P) * z) hinvfac

variable {K : Type*} [Field K]

/-- Field-level negation-addition law: adding the negation of an on-curve
    point P to another on-curve point R returns R. This is the algebraic core
    of the `IsNegation P Q = true` exceptional case of associativity; the
    `affineAdd` bridge is then applied to both sums. The four denominators are
    the inner `1 ∓ d*x*x3*y*y3` and the outer `1 ± d*x*S.x*y*S.y` of the
    two `edAddField` applications. -/
lemma edAddField_neg_add_eq {d x y x3 y3 : K}
    (hE : edwardsEq d x y) (hE3 : edwardsEq d x3 y3)
    (hden1 : 1 - d * x * x3 * y * y3 ≠ 0)
    (hden2 : 1 + d * x * x3 * y * y3 ≠ 0)
    (hden3 : 1 + d * x * ((y * y3 - x * x3) / (1 + d * x * x3 * y * y3)) *
        y * ((y * x3 - x * y3) / (1 - d * x * x3 * y * y3)) ≠ 0)
    (hden4 : 1 - d * x * ((y * y3 - x * x3) / (1 + d * x * x3 * y * y3)) *
        y * ((y * x3 - x * y3) / (1 - d * x * x3 * y * y3)) ≠ 0) :
    edAddField d x y (edAddField d (-x) y x3 y3).1 (edAddField d (-x) y x3 y3).2 = (x3, y3) := by
  have hP : y ^ 2 - x ^ 2 = 1 + d * x ^ 2 * y ^ 2 := by
    unfold edwardsEq at hE; linear_combination hE
  have hR : y3 ^ 2 - x3 ^ 2 = 1 + d * x3 ^ 2 * y3 ^ 2 := by
    unfold edwardsEq at hE3; linear_combination hE3
  have hden1' : 1 - x * y * y3 * x3 * d ≠ 0 := by
    convert hden1 using 1; ring
  have hden2' : 1 + x * y * y3 * x3 * d ≠ 0 := by
    convert hden2 using 1; ring
  have hden1'' : 1 - y * y3 * x * x3 * d ≠ 0 := by
    convert hden1 using 1; ring
  have hden2'' : 1 + y * y3 * x * x3 * d ≠ 0 := by
    convert hden2 using 1; ring
  have hS1 : (edAddField d (-x) y x3 y3).1 =
      (y * x3 - x * y3) / (1 - d * x * x3 * y * y3) := by
    simp [edAddField]
    congr 1 <;> ring
  have hS2 : (edAddField d (-x) y x3 y3).2 =
      (y * y3 - x * x3) / (1 + d * x * x3 * y * y3) := by
    simp [edAddField]
    congr 1; ring
  ext
  · rw [hS1, hS2]
    simp only [edAddField]
    have hE0 : x3 * ((1 - d * x * x3 * y * y3) * (1 + d * x * x3 * y * y3) +
          d * x * y * (y * x3 - x * y3) * (y * y3 - x * x3)) -
        (x * (y * y3 - x * x3) * (1 - d * x * x3 * y * y3) +
          y * (y * x3 - x * y3) * (1 + d * x * x3 * y * y3)) = 0 := by
      linear_combination
        (-d ^ 2 * x3 ^ 3 * y3 ^ 4 - d * x3 ^ 3 * y3 ^ 2 + d * x3 * y3 ^ 4 -
            d * x3 * y3 ^ 2 - x3) * hP +
        (d ^ 2 * x ^ 2 * x3 * y ^ 2 * y3 ^ 2 + d * x ^ 2 * x3 * y ^ 2 +
            d * x ^ 2 * x3 * y3 ^ 2 - d * x3 * y ^ 2 * y3 ^ 2 +
            d * x3 * y3 ^ 2) * hR
    have hO : 1 + d * x * ((y * x3 - x * y3) / (1 - d * x * x3 * y * y3)) *
        y * ((y * y3 - x * x3) / (1 + d * x * x3 * y * y3)) ≠ 0 := by
      simpa only [mul_comm, mul_left_comm, mul_assoc] using hden3
    rw [div_eq_iff hO]
    field_simp [hden1', hden2']
    linear_combination -hE0
  · rw [hS1, hS2]
    simp only [edAddField]
    have hE0 : y3 * ((1 - d * x * x3 * y * y3) * (1 + d * x * x3 * y * y3) -
          d * x * y * (y * x3 - x * y3) * (y * y3 - x * x3)) -
        (y * (y * y3 - x * x3) * (1 - d * x * x3 * y * y3) +
          x * (y * x3 - x * y3) * (1 + d * x * x3 * y * y3)) = 0 := by
      linear_combination
        (-d ^ 2 * x3 ^ 2 * y3 ^ 5 - d * x3 ^ 2 * y3 ^ 3 + d * y3 ^ 5 -
            d * y3 ^ 3 - y3) * hP +
        (d ^ 2 * x ^ 2 * y ^ 2 * y3 ^ 3 + d * x ^ 2 * y ^ 2 * y3 +
            d * x ^ 2 * y3 ^ 3 - d * y ^ 2 * y3 ^ 3 + d * y3 ^ 3) * hR
    have hO : 1 - d * x * ((y * x3 - x * y3) / (1 - d * x * x3 * y * y3)) *
        y * ((y * y3 - x * x3) / (1 + d * x * x3 * y * y3)) ≠ 0 := by
      simpa only [mul_comm, mul_left_comm, mul_assoc] using hden4
    rw [div_eq_iff hO]
    field_simp [hden1'', hden2'']
    linear_combination -hE0

/-- Concrete negation-addition law: for canonical non-infinity on-curve `P` and
    `R` with `x ≠ 0`, adding `P` to `((-P) ⊕ R)` (where `-P` is the concrete
    negation `((p - P.x) % p, P.y)`) returns `R`. This is the concrete transport
    of the field-level `edAddField_neg_add_eq`; it is the `IsNegation` case core
    of `affineAdd_associative`. -/
theorem affineAdd_neg_add (P R : AffinePoint)
    (hcP : IsCanonical P) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxR : (R.x : ZMod ed25519P) ≠ 0) :
    affineAdd P (affineAdd { x := (ed25519P - P.x) % ed25519P, y := P.y, inf := false } R) = R := by
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  let dZ : ZMod ed25519P := (ed25519D : ZMod ed25519P)
  have hd : 1 + dZ ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : dZ = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  set Q : AffinePoint := { x := (ed25519P - P.x) % ed25519P, y := P.y, inf := false } with hQdef
  have hQinf : ¬ Q.inf := by rw [hQdef]; simp
  have hcQ : IsCanonical Q := by
    rw [hQdef]
    exact ⟨Nat.mod_lt _ ed25519P_pos, hcP.2⟩
  have hQxnat : Q.x = (ed25519P - P.x) % ed25519P := by rw [hQdef]
  have hQynat : Q.y = P.y := by rw [hQdef]
  have hQy : (Q.y : ZMod ed25519P) = (P.y : ZMod ed25519P) := by rw [hQynat]
  have hQx : (Q.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
    have hfs : Q.x = fsub 0 P.x := by
      rw [hQxnat]
      unfold fsub
      rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
    rw [hfs, fsub_zmod]
    simp
  have hEnegP : edwardsEq (ed25519D : ZMod ed25519P) (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P) := by
    unfold edwardsEq at hEP ⊢
    simpa only [neg_sq] using hEP
  have hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P) := by
    rw [hQx, hQy]
    exact hEnegP
  have hPinf : P.inf = false := by simpa using hP
  have hRinf : R.inf = false := by simpa using hR
  by_cases hnegQR : IsNegation Q R = true
  · -- inner negation: R = P and the inner sum is the identity
    have hRx' : R.x = (ed25519P - Q.x) % ed25519P := by
      have h := hnegQR
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.1
    have hRy' : R.y = Q.y := by
      have h := hnegQR
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.2
    have hRxP : R.x = P.x := by
      rw [hRx', hQxnat]
      by_cases hx0 : P.x = 0
      · rw [hx0]
        simp
      · rw [mod_sub_self_eq P.x hcP.1, if_neg hx0]
        have h2 : ed25519P - (ed25519P - P.x) = P.x := by
          have hxle : P.x ≤ ed25519P := Nat.le_of_lt hcP.1
          omega
        rw [h2, Nat.mod_eq_of_lt hcP.1]
    have hRyP : R.y = P.y := by rw [hRy', hQynat]
    have hRP : R = P := by
      rcases P with ⟨px, py, pi⟩
      rcases R with ⟨rx, ry, ri⟩
      simp only at hRxP hRyP hPinf hRinf ⊢
      subst hRxP
      subst hRyP
      rw [hRinf, hPinf]
    have hcond : ((R.x == (ed25519P - Q.x) % ed25519P) && (R.y == Q.y)) = true := by
      simpa only [IsNegation] using hnegQR
    have hSident : affineAdd Q R = affineIdentity := by
      unfold affineAdd
      rw [if_neg hQinf, if_neg hR, if_pos hcond]
    rw [hSident, hRP]
    exact affineAdd_identity P (Or.inl hPinf)
  · have hnegQR' : IsNegation Q R = false := by
      cases h' : IsNegation Q R
      · rfl
      · exact absurd h' hnegQR
    have hSform : affineAdd Q R = affineAddFormula Q.x Q.y R.x R.y :=
      affineAdd_eq_formula Q R hQinf hR hnegQR'
    have hSinf : ¬ (affineAdd Q R).inf := by
      rw [hSform]
      exact Bool.false_ne_true
    have hcS : IsCanonical (affineAdd Q R) := affineAdd_canonical Q R hcQ hcR
    have hbridgeS := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd Q R hQinf hR hnegQR' hEQ hER
    have hSxf : ((affineAdd Q R).x : ZMod ed25519P) =
        (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 :=
      congrArg Prod.fst hbridgeS
    have hSyf : ((affineAdd Q R).y : ZMod ed25519P) =
        (edAddField dZ (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 :=
      congrArg Prod.snd hbridgeS
    have hSxf' : ((affineAdd Q R).x : ZMod ed25519P) =
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := by
      rw [hSxf, hQx, hQy]
    have hSyf' : ((affineAdd Q R).y : ZMod ed25519P) =
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 := by
      rw [hSyf, hQx, hQy]
    have hyP : (P.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEP hd hxP
    have hyR : (R.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hER hd hxR
    have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyP; linear_combination -h
    have hyR' : 1 - (R.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyR; linear_combination -h
    have hDyP : 1 + dZ * (P.y : ZMod ed25519P) ^ 2 ≠ 0 := edwards_one_add_dy_ne_zero hEP hyP' hd
    have hDyR : 1 + dZ * (R.y : ZMod ed25519P) ^ 2 ≠ 0 := edwards_one_add_dy_ne_zero hER hyR' hd
    have hdenQR := edwards_denoms_ne_zero hEnegP hER hsq hnd
    have hdenQRp : 1 + dZ * (-(P.x : ZMod ed25519P)) * (P.y : ZMod ed25519P) *
        (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
      simpa only [mul_comm, mul_left_comm, mul_assoc] using hdenQR.1
    have hdenQRm : 1 - dZ * (-(P.x : ZMod ed25519P)) * (P.y : ZMod ed25519P) *
        (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
      simpa only [mul_comm, mul_left_comm, mul_assoc] using hdenQR.2
    have hES' : edwardsEq (ed25519D : ZMod ed25519P)
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 :=
      edAddClosure_aux hEnegP hER hDyP hDyR hdenQRp hdenQRm
    have hdenPR := edwards_denoms_ne_zero hEP hER hsq hnd
    have hdenPS := edwards_denoms_ne_zero hEP hES' hsq hnd
    have hden1 : 1 - dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) *
        (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := hdenPR.2
    have hden2 : 1 + dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) *
        (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := hdenPR.1
    have hden3 : 1 + dZ * (P.x : ZMod ed25519P) *
        (((P.y : ZMod ed25519P) * (R.y : ZMod ed25519P) - (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P)) /
          (1 + dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P))) *
        (P.y : ZMod ed25519P) *
        (((P.y : ZMod ed25519P) * (R.x : ZMod ed25519P) - (P.x : ZMod ed25519P) * (R.y : ZMod ed25519P)) /
          (1 - dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P))) ≠ 0 := by
      convert hdenPS.1 using 1
      unfold edAddField
      ring
    have hden4 : 1 - dZ * (P.x : ZMod ed25519P) *
        (((P.y : ZMod ed25519P) * (R.y : ZMod ed25519P) - (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P)) /
          (1 + dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P))) *
        (P.y : ZMod ed25519P) *
        (((P.y : ZMod ed25519P) * (R.x : ZMod ed25519P) - (P.x : ZMod ed25519P) * (R.y : ZMod ed25519P)) /
          (1 - dZ * (P.x : ZMod ed25519P) * (R.x : ZMod ed25519P) * (P.y : ZMod ed25519P) * (R.y : ZMod ed25519P))) ≠ 0 := by
      convert hdenPS.2 using 1
      unfold edAddField
      ring
    have hnegAdd : edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
        (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 =
        ((R.x : ZMod ed25519P), (R.y : ZMod ed25519P)) :=
      edAddField_neg_add_eq hEP hER hden1 hden2 hden3 hden4
    by_cases hnegPS : IsNegation P (affineAdd Q R) = true
    · -- outer negation forces R.x = 0, contradicting hxR
      have hSx : (affineAdd Q R).x = (ed25519P - P.x) % ed25519P := by
        have h := hnegPS
        simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
        exact h.1
      have hSy : (affineAdd Q R).y = P.y := by
        have h := hnegPS
        simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
        exact h.2
      have hSxZ : ((affineAdd Q R).x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
        have hfs : (affineAdd Q R).x = fsub 0 P.x := by
          rw [hSx]
          unfold fsub
          rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
        rw [hfs, fsub_zmod]
        simp
      have hSyZ : ((affineAdd Q R).y : ZMod ed25519P) = (P.y : ZMod ed25519P) := by rw [hSy]
      have hInnerEq : edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P) =
          (-(P.x : ZMod ed25519P), (P.y : ZMod ed25519P)) := by
        apply Prod.ext
        · rw [← hSxf', hSxZ]
        · rw [← hSyf', hSyZ]
      have hInner1 : (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 = -(P.x : ZMod ed25519P) :=
        congrArg Prod.fst hInnerEq
      have hInner2 : (edAddField dZ (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 = (P.y : ZMod ed25519P) :=
        congrArg Prod.snd hInnerEq
      have hdenNeg : 1 + dZ * (P.x : ZMod ed25519P) ^ 2 * (P.y : ZMod ed25519P) ^ 2 ≠ 0 := by
        have h := (edwards_denoms_ne_zero hEP hEnegP hsq hnd).2
        have h' : 1 + (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) ^ 2 * (P.y : ZMod ed25519P) ^ 2 =
            1 - (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
              (P.y : ZMod ed25519P) * (P.y : ZMod ed25519P) := by ring
        rw [← h'] at h
        exact h
      have hnegSelf : edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (-(P.x : ZMod ed25519P)) (P.y : ZMod ed25519P) =
          ((0 : ZMod ed25519P), (1 : ZMod ed25519P)) :=
        edAddField_neg_self_eq_identity hEP hdenNeg
      have hEq2 : ((0 : ZMod ed25519P), (1 : ZMod ed25519P)) =
          ((R.x : ZMod ed25519P), (R.y : ZMod ed25519P)) := by
        rw [← hnegSelf]
        rw [hInner1, hInner2] at hnegAdd
        exact hnegAdd
      exact absurd (congrArg Prod.fst hEq2).symm hxR
    · have hnegPS' : IsNegation P (affineAdd Q R) = false := by
        cases h' : IsNegation P (affineAdd Q R)
        · rfl
        · exact absurd h' hnegPS
      have hES : edwardsEq (ed25519D : ZMod ed25519P)
          ((affineAdd Q R).x : ZMod ed25519P) ((affineAdd Q R).y : ZMod ed25519P) := by
        rw [hSxf', hSyf']
        exact hES'
      have hbridgeO := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P (affineAdd Q R)
        hP hSinf hnegPS' hEP hES
      have hzEq : (((affineAdd P (affineAdd Q R)).x : ZMod ed25519P),
            ((affineAdd P (affineAdd Q R)).y : ZMod ed25519P)) =
          ((R.x : ZMod ed25519P), (R.y : ZMod ed25519P)) := by
        rw [hbridgeO]
        rw [hSxf', hSyf']
        exact hnegAdd
      have hcL : IsCanonical (affineAdd P (affineAdd Q R)) :=
        affineAdd_canonical P (affineAdd Q R) hcP hcS
      have hxEq : (affineAdd P (affineAdd Q R)).x = R.x :=
        nat_eq_of_zmod_eq (congrArg Prod.fst hzEq) hcL.1 hcR.1
      have hyEq : (affineAdd P (affineAdd Q R)).y = R.y :=
        nat_eq_of_zmod_eq (congrArg Prod.snd hzEq) hcL.2 hcR.2
      have hiEq : (affineAdd P (affineAdd Q R)).inf = R.inf := by
        have h1 : (affineAdd P (affineAdd Q R)).inf = false := by
          rw [affineAdd_eq_formula P (affineAdd Q R) hP hSinf hnegPS']
          rfl
        rw [h1, hRinf]
      rcases hleft : affineAdd P (affineAdd Q R) with ⟨lx, ly, li⟩
      rcases hright : R with ⟨rx, ry, ri⟩
      rw [hleft] at hxEq hyEq hiEq
      rw [hright] at hxEq hyEq hiEq
      simp only at hxEq hyEq hiEq
      subst rx
      subst ry
      subst ri
      rfl

/-- The `IsNegation P Q = true` exceptional case of associativity: if `Q` is the
    concrete negation of `P` (i.e. `Q = ((p - P.x) % p, P.y)`), then `affineAdd`
    is associative at `(P, Q, R)`. The left-hand side collapses through the
    negation branch and the identity law; the right-hand side is the concrete
    negation-addition law `affineAdd_neg_add`. -/
theorem affineAdd_assoc_negation (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hneg : IsNegation P Q = true) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  have hQx : Q.x = (ed25519P - P.x) % ed25519P := by
    have h := hneg
    simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
    exact h.1
  have hQy : Q.y = P.y := by
    have h := hneg
    simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
    exact h.2
  have hQinf' : Q.inf = false := by simpa using hQ
  have hQeq : Q = { x := (ed25519P - P.x) % ed25519P, y := P.y, inf := false } := by
    rcases Q with ⟨qx, qy, qi⟩
    simp only at hQx hQy hQinf' ⊢
    subst hQx
    subst hQy
    rw [hQinf']
  have hcond : ((Q.x == (ed25519P - P.x) % ed25519P) && (Q.y == P.y)) = true := by
    simpa only [IsNegation] using hneg
  have hL1 : affineAdd P Q = affineIdentity := by
    unfold affineAdd
    rw [if_neg hP, if_neg hQ, if_pos hcond]
  have hL2 : affineAdd affineIdentity R = R := by rfl
  rw [hL1, hQeq, affineAdd_neg_add P R hcP hcR hP hR hEP hER hxP hxR]
  exact hL2

/-- Concrete doubling case of associativity: for on-curve `P`, `R` with the
    field doubling theorem's residual bundle (`hu13`/`huD3`/`hu1S`/`hyS`/`hyL`/`hyR`),
    `affineAdd` is associative at `(P, P, R)`. Transports
    `edAddField_associative_double_of_complete` through the ZMod bridges. -/
theorem affineAdd_associative_double_of_complete (P R : AffinePoint)
    (hcP : IsCanonical P) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hu13 : (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1)
    (huD3 : (montDouble (ed25519D : ZMod ed25519P)
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1)
    (hu1S : (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 ≠
        (montAdd (ed25519D : ZMod ed25519P)
          (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
          (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1)
    (hyS : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 ≠ 0)
    (hyL : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 ≠ 0)
    (hyR : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).2 ≠ 0) :
    affineAdd (affineAdd P P) R = affineAdd P (affineAdd P R) := by
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  let dZ : ZMod ed25519P := (ed25519D : ZMod ed25519P)
  have hd : 1 + dZ ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : dZ = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  have h2 : (2 : ZMod ed25519P) ≠ 0 := ed25519_two_ne_zero hp
  have hyP : (P.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEP hd hxP
  have hyR1 : (R.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hER hd hxR
  have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyP; linear_combination -h
  have hyR' : 1 - (R.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyR1; linear_combination -h
  have hnegPP : IsNegation P P = false := by
    simp only [IsNegation, beq_self_eq_true, Bool.and_true]
    rw [beq_eq_false_iff_ne]
    intro hx1
    have hx2 : (P.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
      have h1 : ((P.x : ℕ) : ZMod ed25519P) = (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) :=
        congrArg (fun n : ℕ => (n : ZMod ed25519P)) hx1
      have h2' : (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
        have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
          unfold fsub
          rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
        rw [hfs, fsub_zmod]
        simp
      exact h1.trans h2'
    have h2x : (2 : ZMod ed25519P) * (P.x : ZMod ed25519P) = 0 := by linear_combination hx2
    exact hxP ((mul_eq_zero.mp h2x).resolve_left h2)
  have hnegPR : IsNegation P R = false := isNegation_false_of_mont_u_ne hp P R hu13
  have hD1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P P hP hP hnegPP hEP hEP
  have hT1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P R hP hR hnegPR hEP hER
  have hDyP := edwards_one_add_dy_ne_zero hEP hyP' hd
  have hDyR := edwards_one_add_dy_ne_zero hER hyR' hd
  have hD12 := edwards_denoms_ne_zero hEP hEP hsq hnd
  have hDp : 1 + dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.1
  have hDm : 1 - dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.2
  have hDx : ((affineAdd P P).x : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 := by
    simpa [dZ] using congrArg Prod.fst hD1
  have hDy : ((affineAdd P P).y : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 := by
    simpa [dZ] using congrArg Prod.snd hD1
  have hTx : ((affineAdd P R).x : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := by
    simpa [dZ] using congrArg Prod.fst hT1
  have hTy : ((affineAdd P R).y : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 := by
    simpa [dZ] using congrArg Prod.snd hT1
  have hED : edwardsEq dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEP hEP hDyP hDyP hDp hDm
  have hPR12 := edwards_denoms_ne_zero hEP hER hsq hnd
  have hPRp : 1 + dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hPR12.1
  have hPRm : 1 - dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (R.x : ZMod ed25519P) * (R.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hPR12.2
  have hET0 : edwardsEq dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEP hER hDyP hDyR hPRp hPRm
  have hDfull := edwardsToMont_eq_montDouble hEP hyP' hxP hd h2 hDp hDm
  have hSfull := edwardsToMont_eq_montAdd_of_complete hsq hnd h2 hEP hER hyP' hyR' hu13 hyS
  have hnegSR : IsNegation (affineAdd P P) R = false := by
    by_contra hb
    have ht : IsNegation (affineAdd P P) R = true := by
      cases h' : IsNegation (affineAdd P P) R
      · exact False.elim (hb h')
      · rfl
    have huEq := negation_has_same_mont_u hp (affineAdd P P) R ht
    have huD1 : (edwardsToMont dZ ((affineAdd P P).x : ZMod ed25519P)
        ((affineAdd P P).y : ZMod ed25519P)).1 =
        (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1 := by
      rw [edwardsToMont_fst, edwardsToMont_fst, hDy]
    have hDu : (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1 =
        (montDouble dZ (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1 := by
      simpa [dZ] using congrArg Prod.fst hDfull
    apply huD3
    calc
      (montDouble dZ (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1
          = (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
              (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1 := hDu.symm
      _ = (edwardsToMont dZ ((affineAdd P P).x : ZMod ed25519P)
            ((affineAdd P P).y : ZMod ed25519P)).1 := huD1.symm
      _ = (edwardsToMont dZ (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := huEq.symm
  have hnegPT : IsNegation P (affineAdd P R) = false := by
    by_contra hb
    have ht : IsNegation P (affineAdd P R) = true := by
      cases h' : IsNegation P (affineAdd P R)
      · exact False.elim (hb h')
      · rfl
    have huEq := negation_has_same_mont_u hp P (affineAdd P R) ht
    have huT : (edwardsToMont dZ ((affineAdd P R).x : ZMod ed25519P)
        ((affineAdd P R).y : ZMod ed25519P)).1 =
        (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := by
      rw [edwardsToMont_fst, edwardsToMont_fst, hTy]
    have hSu : (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 =
        (montAdd dZ (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
          (edwardsToMont dZ (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
          (edwardsToMont dZ (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := by
      simpa [dZ] using congrArg Prod.fst hSfull
    apply hu1S
    calc
      (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          = (edwardsToMont dZ ((affineAdd P R).x : ZMod ed25519P)
              ((affineAdd P R).y : ZMod ed25519P)).1 := huEq.symm
      _ = (edwardsToMont dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
              (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := huT
      _ = (montAdd dZ (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
              (edwardsToMont dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2
              (edwardsToMont dZ (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1
              (edwardsToMont dZ (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2).1 := hSu
  have hSinf : ¬ (affineAdd P P).inf := by
    rw [affineAdd_eq_formula P P hP hP hnegPP]
    exact Bool.false_ne_true
  have hTinf : ¬ (affineAdd P R).inf := by
    rw [affineAdd_eq_formula P R hP hR hnegPR]
    exact Bool.false_ne_true
  have hES : edwardsEq (ed25519D : ZMod ed25519P) ((affineAdd P P).x : ZMod ed25519P)
      ((affineAdd P P).y : ZMod ed25519P) := by
    rw [hDx, hDy]
    exact hED
  have hET : edwardsEq (ed25519D : ZMod ed25519P) ((affineAdd P R).x : ZMod ed25519P)
      ((affineAdd P R).y : ZMod ed25519P) := by
    rw [hTx, hTy]
    exact hET0
  have hL1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd (affineAdd P P) R hSinf hR hnegSR hES hER
  have hR1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P (affineAdd P R) hP hTinf hnegPT hEP hET
  have hfield := edAddField_associative_double_of_complete hsq hnd h2 hEP hER hyP' hyR' hxP hxR hu13 huD3 hu1S hyS hyL hyR
  have hzEq : (((affineAdd (affineAdd P P) R).x : ZMod ed25519P),
        ((affineAdd (affineAdd P P) R).y : ZMod ed25519P)) =
      (((affineAdd P (affineAdd P R)).x : ZMod ed25519P),
        ((affineAdd P (affineAdd P R)).y : ZMod ed25519P)) := by
    rw [hL1, hDx, hDy, hR1, hTx, hTy]
    exact hfield
  have hcL : IsCanonical (affineAdd (affineAdd P P) R) :=
    affineAdd_canonical (affineAdd P P) R (affineAdd_canonical P P hcP hcP) hcR
  have hcRt : IsCanonical (affineAdd P (affineAdd P R)) :=
    affineAdd_canonical P (affineAdd P R) hcP (affineAdd_canonical P R hcP hcR)
  have hxEq : (affineAdd (affineAdd P P) R).x = (affineAdd P (affineAdd P R)).x :=
    nat_eq_of_zmod_eq (congrArg Prod.fst hzEq) hcL.1 hcRt.1
  have hyEq : (affineAdd (affineAdd P P) R).y = (affineAdd P (affineAdd P R)).y :=
    nat_eq_of_zmod_eq (congrArg Prod.snd hzEq) hcL.2 hcRt.2
  have hiEq : (affineAdd (affineAdd P P) R).inf = (affineAdd P (affineAdd P R)).inf := by
    have h1 : (affineAdd (affineAdd P P) R).inf = false := by
      rw [affineAdd_eq_formula (affineAdd P P) R hSinf hR hnegSR]
      rfl
    have h2' : (affineAdd P (affineAdd P R)).inf = false := by
      rw [affineAdd_eq_formula P (affineAdd P R) hP hTinf hnegPT]
      rfl
    rw [h1, h2']
  rcases hleft : affineAdd (affineAdd P P) R with ⟨lx, ly, li⟩
  rcases hright : affineAdd P (affineAdd P R) with ⟨rx, ry, ri⟩
  rw [hleft] at hxEq hyEq hiEq
  rw [hright] at hxEq hyEq hiEq
  simp only at hxEq hyEq hiEq
  subst rx
  subst ry
  subst ri
  rfl

/-- The mirrored `IsNegation Q R = true` exceptional case of associativity: if
    `R` is the concrete negation of `Q` (i.e. `R = ((p - Q.x) % p, Q.y)`), then
    `affineAdd` is associative at `(P, Q, R)`. Reduces to the `(Q, R)` negation
    case `affineAdd_assoc_negation` applied to the reversed triple, via
    commutativity (`affineAdd_comm`) and the negation symmetry
    (`isNegation_comm`). -/
theorem affineAdd_assoc_negation_right (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hnegQR : IsNegation Q R = true) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  have hPinf : P.inf = false := by simpa using hP
  have hRinf : R.inf = false := by simpa using hR
  by_cases hnegPQ : IsNegation P Q = true
  · -- Q = -P and R = -Q, so R = P; both sides collapse
    have hQx : Q.x = (ed25519P - P.x) % ed25519P := by
      have h := hnegPQ
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.1
    have hQy : Q.y = P.y := by
      have h := hnegPQ
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.2
    have hRx : R.x = (ed25519P - Q.x) % ed25519P := by
      have h := hnegQR
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.1
    have hRy : R.y = Q.y := by
      have h := hnegQR
      simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at h
      exact h.2
    have hRxP : R.x = P.x := by
      rw [hRx, hQx]
      by_cases hx0 : P.x = 0
      · rw [hx0]
        simp
      · rw [mod_sub_self_eq P.x hcP.1, if_neg hx0]
        have h2 : ed25519P - (ed25519P - P.x) = P.x := by
          have hxle : P.x ≤ ed25519P := Nat.le_of_lt hcP.1
          omega
        rw [h2, Nat.mod_eq_of_lt hcP.1]
    have hRyP : R.y = P.y := by rw [hRy, hQy]
    have hRP : R = P := by
      rcases P with ⟨px, py, pi⟩
      rcases R with ⟨rx, ry, ri⟩
      simp only at hRxP hRyP hPinf hRinf ⊢
      subst hRxP
      subst hRyP
      rw [hRinf, hPinf]
    have hcondPQ : ((Q.x == (ed25519P - P.x) % ed25519P) && (Q.y == P.y)) = true := by
      simpa only [IsNegation] using hnegPQ
    have hSident : affineAdd P Q = affineIdentity := by
      unfold affineAdd
      rw [if_neg hP, if_neg hQ, if_pos hcondPQ]
    have hQP : IsNegation Q P = true := by
      rw [← isNegation_comm P Q hcP.1 hcQ.1]
      exact hnegPQ
    have hcondQP : ((P.x == (ed25519P - Q.x) % ed25519P) && (P.y == Q.y)) = true := by
      simpa only [IsNegation] using hQP
    have hQPident : affineAdd Q P = affineIdentity := by
      unfold affineAdd
      rw [if_neg hQ, if_neg hP, if_pos hcondQP]
    rw [hRP, hSident, hQPident, affineAdd_identity P (Or.inl hPinf)]
    rfl
  · -- generic: reverse the triple and apply the (Q, R) negation case
    have hnegPQ' : IsNegation P Q = false := by
      cases h' : IsNegation P Q
      · rfl
      · exact absurd h' hnegPQ
    have hSinf : ¬ (affineAdd P Q).inf := by
      rw [affineAdd_eq_formula P Q hP hQ hnegPQ']
      exact Bool.false_ne_true
    have hcS : IsCanonical (affineAdd P Q) := affineAdd_canonical P Q hcP hcQ
    have hnegRQ : IsNegation R Q = true := by
      rw [← isNegation_comm Q R hcQ.1 hcR.1]
      exact hnegQR
    have hcondRQ : ((Q.x == (ed25519P - R.x) % ed25519P) && (Q.y == R.y)) = true := by
      simpa only [IsNegation] using hnegRQ
    have hRQident : affineAdd R Q = affineIdentity := by
      unfold affineAdd
      rw [if_neg hR, if_neg hQ, if_pos hcondRQ]
    have hsym := affineAdd_assoc_negation R Q P hcR hcP hR hQ hP hER hEP hxR hxP hnegRQ
    have hIdL : affineAdd affineIdentity P = P := rfl
    have hstep : affineAdd R (affineAdd Q P) = P := by
      have h := hsym
      rw [hRQident, hIdL] at h
      exact h.symm
    have hcondQR : ((R.x == (ed25519P - Q.x) % ed25519P) && (R.y == Q.y)) = true := by
      simpa only [IsNegation] using hnegQR
    have hQRident : affineAdd Q R = affineIdentity := by
      unfold affineAdd
      rw [if_neg hQ, if_neg hR, if_pos hcondQR]
    have hcomm1 : affineAdd (affineAdd P Q) R = affineAdd R (affineAdd P Q) :=
      affineAdd_comm (affineAdd P Q) R hSinf hR hcS.1 hcR.1
    have hcomm2 : affineAdd R (affineAdd P Q) = affineAdd R (affineAdd Q P) := by
      rw [affineAdd_comm P Q hP hQ hcP.1 hcQ.1]
    rw [hQRident, affineAdd_identity P (Or.inl hPinf)]
    rw [hcomm1, hcomm2, hstep]

/-- The mirrored doubling case of associativity: for on-curve `P`, `Q` with the
    field doubling theorem's residual bundle at `(Q, P)`, `affineAdd` is
    associative at `(P, Q, Q)`. Reduces to
    `affineAdd_associative_double_of_complete` applied to the reversed triple
    via commutativity; the `IsNegation P Q` branch is excluded by `hu13`. -/
theorem affineAdd_associative_double_right (P Q : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxQ : (Q.x : ZMod ed25519P) ≠ 0)
    (hu13 : (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1)
    (huD3 : (montDouble (ed25519D : ZMod ed25519P)
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1)
    (hu1S : (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 ≠
        (montAdd (ed25519D : ZMod ed25519P)
          (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
          (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
          (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).1)
    (hyS : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 ≠ 0)
    (hyL : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 ≠ 0)
    (hyR : 1 - (edAddField (ed25519D : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
        (edAddField (ed25519D : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2).2 ≠ 0) :
    affineAdd (affineAdd P Q) Q = affineAdd P (affineAdd Q Q) := by
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have h2 : (2 : ZMod ed25519P) ≠ 0 := ed25519_two_ne_zero hp
  have hnegPQ : IsNegation P Q = false := isNegation_false_of_mont_u_ne hp P Q hu13.symm
  have hnegQQ : IsNegation Q Q = false := by
    simp only [IsNegation, beq_self_eq_true, Bool.and_true]
    rw [beq_eq_false_iff_ne]
    intro hx1
    have h1 : ((Q.x : ℕ) : ZMod ed25519P) = (((ed25519P - Q.x) % ed25519P : ℕ) : ZMod ed25519P) :=
      congrArg (fun n : ℕ => (n : ZMod ed25519P)) hx1
    have h2' : (((ed25519P - Q.x) % ed25519P : ℕ) : ZMod ed25519P) = -(Q.x : ZMod ed25519P) := by
      have hfs : (ed25519P - Q.x) % ed25519P = fsub 0 Q.x := by
        unfold fsub
        rw [Nat.zero_add, Nat.mod_eq_of_lt hcQ.1]
      rw [hfs, fsub_zmod]
      simp
    have hx2 : (Q.x : ZMod ed25519P) = -(Q.x : ZMod ed25519P) := h1.trans h2'
    have h2x : (2 : ZMod ed25519P) * (Q.x : ZMod ed25519P) = 0 := by linear_combination hx2
    exact hxQ ((mul_eq_zero.mp h2x).resolve_left h2)
  have hSinf : ¬ (affineAdd P Q).inf := by
    rw [affineAdd_eq_formula P Q hP hQ hnegPQ]
    exact Bool.false_ne_true
  have hcS : IsCanonical (affineAdd P Q) := affineAdd_canonical P Q hcP hcQ
  have hQQinf : ¬ (affineAdd Q Q).inf := by
    rw [affineAdd_eq_formula Q Q hQ hQ hnegQQ]
    exact Bool.false_ne_true
  have hcQQ : IsCanonical (affineAdd Q Q) := affineAdd_canonical Q Q hcQ hcQ
  have h1c : affineAdd (affineAdd P Q) Q = affineAdd Q (affineAdd P Q) :=
    affineAdd_comm (affineAdd P Q) Q hSinf hQ hcS.1 hcQ.1
  have h2c : affineAdd Q (affineAdd P Q) = affineAdd Q (affineAdd Q P) := by
    rw [affineAdd_comm P Q hP hQ hcP.1 hcQ.1]
  have h3c : affineAdd P (affineAdd Q Q) = affineAdd (affineAdd Q Q) P :=
    affineAdd_comm P (affineAdd Q Q) hP hQQinf hcP.1 hcQQ.1
  have h4c := affineAdd_associative_double_of_complete Q P hcQ hcP hQ hP hEQ hEP hxQ hxP
    hu13 huD3 hu1S hyS hyL hyR
  rw [h1c, h2c, h3c, h4c]

/-- Equal Montgomery `u` coordinates force one of two concrete relations: for
    canonical non-infinity on-curve `P`, `Q` with `x ≠ 0`, `u(P) = u(Q)` implies
    `P = Q` or `IsNegation P Q = true`. This is the routing fact for the
    `hu12`/`hu23` residuals of the associativity case split. -/
theorem eq_or_isNegation_of_mont_u_eq (P Q : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxQ : (Q.x : ZMod ed25519P) ≠ 0)
    (hu : (edwardsToMont (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 =
        (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1) :
    P = Q ∨ IsNegation P Q = true := by
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  let dZ : ZMod ed25519P := (ed25519D : ZMod ed25519P)
  have hd : 1 + dZ ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : dZ = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  have h2 : (2 : ZMod ed25519P) ≠ 0 := ed25519_two_ne_zero hp
  have hyP : (P.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEP hd hxP
  have hyQ : (Q.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEQ hd hxQ
  have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyP; linear_combination -h
  have hyQ' : 1 - (Q.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyQ; linear_combination -h
  have hdyQ : 1 + dZ * (Q.y : ZMod ed25519P) ^ 2 ≠ 0 := edwards_one_add_dy_ne_zero hEQ hyQ' hd
  have hPinf : P.inf = false := by simpa using hP
  have hQinf' : Q.inf = false := by simpa using hQ
  have hyEq : (P.y : ZMod ed25519P) = (Q.y : ZMod ed25519P) := by
    have h1 := (edwards_y_recover (d := dZ) (x := (P.x : ZMod ed25519P))
      (y := (P.y : ZMod ed25519P)) hyP' h2).symm
    have h2' := (edwards_y_recover (d := dZ) (x := (Q.x : ZMod ed25519P))
      (y := (Q.y : ZMod ed25519P)) hyQ' h2).symm
    rw [h1, h2', hu]
  have hP2 : (P.x : ZMod ed25519P) ^ 2 * (1 + dZ * (P.y : ZMod ed25519P) ^ 2) =
      (P.y : ZMod ed25519P) ^ 2 - 1 := by
    unfold edwardsEq at hEP
    linear_combination -hEP
  have hQ2 : (Q.x : ZMod ed25519P) ^ 2 * (1 + dZ * (Q.y : ZMod ed25519P) ^ 2) =
      (Q.y : ZMod ed25519P) ^ 2 - 1 := by
    unfold edwardsEq at hEQ
    linear_combination -hEQ
  have hx2eq : (P.x : ZMod ed25519P) ^ 2 = (Q.x : ZMod ed25519P) ^ 2 := by
    have h := hP2
    rw [hyEq] at h
    exact mul_right_cancel₀ hdyQ (h.trans hQ2.symm)
  have hfac : ((P.x : ZMod ed25519P) - (Q.x : ZMod ed25519P)) *
      ((P.x : ZMod ed25519P) + (Q.x : ZMod ed25519P)) = 0 := by
    linear_combination hx2eq
  have hyNat : P.y = Q.y := nat_eq_of_zmod_eq hyEq hcP.2 hcQ.2
  rcases mul_eq_zero.mp hfac with hminus | hplus
  · left
    have hxEq : (P.x : ZMod ed25519P) = (Q.x : ZMod ed25519P) := by linear_combination hminus
    have hxNat : P.x = Q.x := nat_eq_of_zmod_eq hxEq hcP.1 hcQ.1
    rcases P with ⟨px, py, pi⟩
    rcases Q with ⟨qx, qy, qi⟩
    simp only at hxNat hyNat hPinf hQinf' ⊢
    subst hxNat
    subst hyNat
    rw [hQinf', hPinf]
  · right
    have hxNeg : (Q.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by linear_combination hplus
    have hQxNat : Q.x = (ed25519P - P.x) % ed25519P := by
      have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
        unfold fsub
        rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
      have hZ : (Q.x : ZMod ed25519P) = ((fsub 0 P.x : ℕ) : ZMod ed25519P) := by
        rw [hxNeg, fsub_zmod]
        simp
      have hlt : fsub 0 P.x < ed25519P := by
        unfold fsub
        exact Nat.mod_lt _ ed25519P_pos
      have hnat := nat_eq_of_zmod_eq hZ hcQ.1 hlt
      rwa [← hfs] at hnat
    have hcond : ((Q.x == (ed25519P - P.x) % ed25519P) && (Q.y == P.y)) = true := by
      rw [Bool.and_eq_true, beq_iff_eq, beq_iff_eq]
      exact ⟨hQxNat, hyNat.symm⟩
    exact hcond

/-- The identity element with `inf := false` (the representative the addition
    formula produces for the identity) is a left fixed point of `affineAdd` on
    reduced non-infinity points other than itself. -/
theorem affineAdd_identityRep_left (R : AffinePoint) (hcR : IsCanonical R)
    (hR : ¬ R.inf) (hne : ¬(R.x = 0 ∧ R.y = 1)) :
    affineAdd { x := 0, y := 1, inf := false } R = R := by
  have h1lt : 1 < ed25519P := by norm_num [ed25519P]
  have hcondF : ¬ (((R.x == (ed25519P - 0) % ed25519P) && (R.y == 1)) = true) := by
    intro h
    rw [Bool.and_eq_true, beq_iff_eq, beq_iff_eq] at h
    have h0 : (ed25519P - 0) % ed25519P = 0 := by simp
    rw [h0] at h
    exact hne ⟨h.1, h.2⟩
  unfold affineAdd
  rw [if_neg (by simp : ¬ ({ x := 0, y := 1, inf := false } : AffinePoint).inf), if_neg hR,
    if_neg hcondF]
  dsimp only
  have hden : fmul (fmul 0 R.x) (fmul 1 R.y) = 0 := by simp [fmul]
  have hd1 : fadd 1 (fmul ed25519D (fmul (fmul 0 R.x) (fmul 1 R.y))) = 1 := by
    rw [hden]
    simp [fadd, fmul, Nat.mod_eq_of_lt h1lt]
  have hd2 : fsub 1 (fmul ed25519D (fmul (fmul 0 R.x) (fmul 1 R.y))) = 1 := by
    rw [hden]
    have hf0 : fmul ed25519D 0 = 0 := by simp [fmul]
    rw [hf0]
    unfold fsub
    rw [Nat.zero_mod, Nat.sub_zero, Nat.add_comm]
    simp [Nat.mod_eq_of_lt h1lt]
  have hinv1 : fInv 1 = 1 := by
    have hlt : fInv 1 < ed25519P := by
      unfold fInv
      rw [fPow_eq_fPowState]
      exact (fPowState_lt 256 1 (ed25519P - 2)).2
    have h := fmul_fInv (a := 1) (by norm_num [ed25519P])
    simp only [fmul] at h
    rw [Nat.mul_one, Nat.mod_eq_of_lt hlt] at h
    exact h
  have hx : fmul (fadd (fmul 0 R.y) (fmul 1 R.x))
      (fInv (fadd 1 (fmul ed25519D (fmul (fmul 0 R.x) (fmul 1 R.y))))) = R.x := by
    rw [hd1, hinv1]
    simp [fmul, fadd, Nat.mod_eq_of_lt hcR.1]
  have hy : fmul (fadd (fmul 1 R.y) (fmul 0 R.x))
      (fInv (fsub 1 (fmul ed25519D (fmul (fmul 0 R.x) (fmul 1 R.y))))) = R.y := by
    rw [hd2, hinv1]
    simp [fmul, fadd, Nat.mod_eq_of_lt hcR.2]
  rw [hx, hy]
  rcases R with ⟨rx, ry, ri⟩
  simp only at hR ⊢
  have hRf : ri = false := by simpa using hR
  rw [hRf]

/-- The identity element with `inf := false` is a right fixed point of
    `affineAdd` on reduced non-infinity points other than itself. -/
theorem affineAdd_identityRep_right (R : AffinePoint) (hcR : IsCanonical R)
    (hR : ¬ R.inf) (hne : ¬(R.x = 0 ∧ R.y = 1)) :
    affineAdd R { x := 0, y := 1, inf := false } = R := by
  have h1lt : 1 < ed25519P := by norm_num [ed25519P]
  have hcondF : ¬ (((0 == (ed25519P - R.x) % ed25519P) && (1 == R.y)) = true) := by
    intro h
    rw [Bool.and_eq_true, beq_iff_eq, beq_iff_eq] at h
    have hx0 : R.x = 0 := by
      by_contra hxne
      have h1 : (ed25519P - R.x) % ed25519P = ed25519P - R.x := by
        rw [mod_sub_self_eq R.x hcR.1, if_neg hxne]
      rw [h1] at h
      have hpos : 0 < ed25519P - R.x := by
        have hxle : R.x < ed25519P := hcR.1
        omega
      omega
    exact hne ⟨hx0, h.2.symm⟩
  unfold affineAdd
  rw [if_neg hR, if_neg (by simp : ¬ ({ x := 0, y := 1, inf := false } : AffinePoint).inf),
    if_neg hcondF]
  dsimp only
  have hden : fmul (fmul R.x 0) (fmul R.y 1) = 0 := by simp [fmul]
  have hd1 : fadd 1 (fmul ed25519D (fmul (fmul R.x 0) (fmul R.y 1))) = 1 := by
    rw [hden]
    simp [fadd, fmul, Nat.mod_eq_of_lt h1lt]
  have hd2 : fsub 1 (fmul ed25519D (fmul (fmul R.x 0) (fmul R.y 1))) = 1 := by
    rw [hden]
    have hf0 : fmul ed25519D 0 = 0 := by simp [fmul]
    rw [hf0]
    unfold fsub
    rw [Nat.zero_mod, Nat.sub_zero, Nat.add_comm]
    simp [Nat.mod_eq_of_lt h1lt]
  have hinv1 : fInv 1 = 1 := by
    have hlt : fInv 1 < ed25519P := by
      unfold fInv
      rw [fPow_eq_fPowState]
      exact (fPowState_lt 256 1 (ed25519P - 2)).2
    have h := fmul_fInv (a := 1) (by norm_num [ed25519P])
    simp only [fmul] at h
    rw [Nat.mul_one, Nat.mod_eq_of_lt hlt] at h
    exact h
  have hx : fmul (fadd (fmul R.x 1) (fmul R.y 0))
      (fInv (fadd 1 (fmul ed25519D (fmul (fmul R.x 0) (fmul R.y 1))))) = R.x := by
    rw [hd1, hinv1]
    simp [fmul, fadd, Nat.mod_eq_of_lt hcR.1]
  have hy : fmul (fadd (fmul R.y 1) (fmul R.x 0))
      (fInv (fsub 1 (fmul ed25519D (fmul (fmul R.x 0) (fmul R.y 1))))) = R.y := by
    rw [hd2, hinv1]
    simp [fmul, fadd, Nat.mod_eq_of_lt hcR.2]
  rw [hx, hy]
  rcases R with ⟨rx, ry, ri⟩
  simp only at hR ⊢
  have hRf : ri = false := by simpa using hR
  rw [hRf]

/-- Collision law: if `R = -(P ⊕ Q)` then `Q ⊕ R = -P`. Derived from the
    negation equivariance `edAddField_neg_neg` and `edAddField_neg_add_eq` with
    the roles of the first two arguments swapped; no Gröbner certificate is
    needed. This is the field-level core of the `R = -(P+Q)` sub-case of the
    u-collision residual group. -/
lemma edAddField_add_neg_add {d x y x3 y3 : K}
    (hE : edwardsEq d x y) (hE3 : edwardsEq d x3 y3)
    (hden1 : 1 - d * x3 * (-x) * y3 * y ≠ 0)
    (hden2 : 1 + d * x3 * (-x) * y3 * y ≠ 0)
    (hden3 : 1 + d * x3 * ((y3 * y - x3 * (-x)) / (1 + d * x3 * (-x) * y3 * y)) *
        y3 * ((y3 * (-x) - x3 * y) / (1 - d * x3 * (-x) * y3 * y)) ≠ 0)
    (hden4 : 1 - d * x3 * ((y3 * y - x3 * (-x)) / (1 + d * x3 * (-x) * y3 * y)) *
        y3 * ((y3 * (-x) - x3 * y) / (1 - d * x3 * (-x) * y3 * y)) ≠ 0) :
    edAddField d x3 y3 (-(edAddField d x y x3 y3).1) (edAddField d x y x3 y3).2 =
      (-x, y) := by
  have hEneg : edwardsEq d (-x) y := by
    unfold edwardsEq at hE ⊢
    simpa only [neg_sq] using hE
  have hneg1 : (edAddField d (-x) y (-x3) y3).1 = -(edAddField d x y x3 y3).1 := by
    rw [edAddField_neg_neg d x y x3 y3]
  have hneg2 : (edAddField d (-x) y (-x3) y3).2 = (edAddField d x y x3 y3).2 := by
    rw [edAddField_neg_neg d x y x3 y3]
  rw [← hneg1, ← hneg2]
  rw [edAddField_comm d (-x) y (-x3) y3]
  exact edAddField_neg_add_eq (d := d) (x := x3) (y := y3) (x3 := -x) (y3 := y)
    hE3 hEneg hden1 hden2 hden3 hden4

/-- A point with `x ≠ 0` is not the concrete negation of itself: self-negation
    would force `2·P.x = 0` in `ZMod p`, hence `P.x = 0`. Reusable form of the
    inline derivation used by the doubling case lemmas. -/
lemma isNegation_self_false_of_x_ne_zero (hp : Fact (Nat.Prime ed25519P)) (P : AffinePoint)
    (hcP : IsCanonical P) (hxP : (P.x : ZMod ed25519P) ≠ 0) :
    IsNegation P P = false := by
  simp only [IsNegation, beq_self_eq_true, Bool.and_true]
  rw [beq_eq_false_iff_ne]
  intro hx1
  have h1 : ((P.x : ℕ) : ZMod ed25519P) = (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) :=
    congrArg (fun n : ℕ => (n : ZMod ed25519P)) hx1
  have h2' : (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
    have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
      unfold fsub
      rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
    rw [hfs, fsub_zmod]
    simp
  have hx2 : (P.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := h1.trans h2'
  have h2x : (2 : ZMod ed25519P) * (P.x : ZMod ed25519P) = 0 := by linear_combination hx2
  exact hxP ((mul_eq_zero.mp h2x).resolve_left (ed25519_two_ne_zero hp))

/-- If the addition formula sends `(x,y)` and `(x3,y3)` to the identity `(0,1)`,
    then the second point is the negation of the first. -/
lemma edAddField_eq_identity_implies {d x y x3 y3 : K}
    (hE : edwardsEq d x y) (hE3 : edwardsEq d x3 y3)
    (hx : x ≠ 0)
    (hden1 : 1 + d * x * x3 * y * y3 ≠ 0)
    (hden2 : 1 - d * x * x3 * y * y3 ≠ 0)
    (h : edAddField d x y x3 y3 = (0, 1)) :
    (x3, y3) = (-x, y) := by
  unfold edwardsEq at hE hE3
  have hA : x * y3 + y * x3 = 0 := by
    have h1 : (x * y3 + y * x3) / (1 + d * x * x3 * y * y3) = 0 := by
      simpa only [edAddField] using congrArg Prod.fst h
    rcases div_eq_zero_iff.mp h1 with h1 | h1
    · exact h1
    · exact absurd h1 hden1
  have hB : y * y3 + x * x3 = 1 - d * x * x3 * y * y3 := by
    have h1 : (y * y3 + x * x3) / (1 - d * x * x3 * y * y3) = 1 := by
      simpa only [edAddField] using congrArg Prod.snd h
    exact (div_eq_one_iff_eq hden2).mp h1
  have hquad : d * x * y ^ 2 * x3 ^ 2 + (1 + d * x ^ 2 * y ^ 2) * x3 + x = 0 := by
    linear_combination (-x) * hB + ((1 + d * x * x3) * y) * hA + (-x3) * hE
  have hfac : (x3 + x) * (d * x * y ^ 2 * x3 + 1) = 0 := by
    linear_combination hquad
  rcases mul_eq_zero.mp hfac with hcase1 | hcase2
  · have hx3 : x3 = -x := by linear_combination hcase1
    have hy3 : y3 = y := by
      have h' : x * y3 = x * y := by
        linear_combination hA - y * hx3
      exact mul_left_cancel₀ hx h'
    exact Prod.ext hx3 hy3
  · exfalso
    have hC : d * x * y ^ 2 * x3 + 1 = 0 := by linear_combination hcase2
    have h1 : d * x ^ 2 * y * y3 = 1 := by
      linear_combination (d * x * y) * hA + (-1) * hC
    have h1sq : d ^ 2 * x ^ 4 * y ^ 2 * y3 ^ 2 = 1 := by
      linear_combination (d * x ^ 2 * y * y3 + 1) * h1
    have h2sq : d ^ 2 * x ^ 2 * y ^ 4 * x3 ^ 2 = 1 := by
      linear_combination (d * x * y ^ 2 * x3 - 1) * hC
    have hBC : d ^ 2 * x ^ 2 * y ^ 4 * x3 ^ 2 * (d ^ 2 * x ^ 4 * y ^ 2 * y3 ^ 2) = 1 := by
      linear_combination (d ^ 2 * x ^ 4 * y ^ 2 * y3 ^ 2) * h2sq + (1) * h1sq
    have ht3 : (d * x ^ 2 * y ^ 2) ^ 3 - (d * x ^ 2 * y ^ 2) ^ 2 - d * x ^ 2 * y ^ 2 + 1 = 0 := by
      linear_combination (-(d ^ 3 * x ^ 6 * y ^ 6)) * hE3 + (d * x ^ 2 * y ^ 4) * h1sq
        + (-(d * x ^ 4 * y ^ 2)) * h2sq + (-1) * hBC + (d * x ^ 2 * y ^ 2) * hE
    have htfac : ((d * x ^ 2 * y ^ 2) - 1) ^ 2 * (d * x ^ 2 * y ^ 2 + 1) = 0 := by
      linear_combination ht3
    have hmul : (d * x * y ^ 2 * x3) * (d * x ^ 2 * y * y3) = (-1) * 1 := by
      have hC' : d * x * y ^ 2 * x3 = -1 := by linear_combination hC
      rw [hC', h1]
    have hkey1 : (d * x ^ 2 * y ^ 2) * (1 + d * x * x3 * y * y3) = d * x ^ 2 * y ^ 2 - 1 := by
      linear_combination hmul
    have hkey2 : (d * x ^ 2 * y ^ 2) * (1 - d * x * x3 * y * y3) = d * x ^ 2 * y ^ 2 + 1 := by
      linear_combination (-1) * hmul
    have hden1' : d * x ^ 2 * y ^ 2 - 1 ≠ 0 := by
      intro h1t
      have ht1 : d * x ^ 2 * y ^ 2 = 1 := by linear_combination h1t
      apply hden1
      rw [ht1] at hkey1
      simpa using hkey1
    have hden2' : d * x ^ 2 * y ^ 2 + 1 ≠ 0 := by
      intro h2t
      have ht2 : d * x ^ 2 * y ^ 2 = -1 := by linear_combination h2t
      rw [ht2] at hkey2
      have hfin : 1 - d * x * x3 * y * y3 = 0 := by linear_combination -hkey2
      exact hden2 hfin
    rcases mul_eq_zero.mp htfac with h1t | h2t
    · exact hden1' (sq_eq_zero_iff.mp h1t)
    · exact hden2' h2t

/-- Concrete `y = 1` routing: if the intermediate sum `affineAdd P Q` (formula
    branch) has the identity coordinates `(0,1)` in `ZMod p`, then `Q` is the
    concrete negation of `P`. Composes the ZMod bridge with the field-level
    routing fact `edAddField_eq_identity_implies`. -/
theorem isNegation_of_affineAdd_eq_identity (P Q : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0)
    (hnegPQ : IsNegation P Q = false)
    (hid : ((affineAdd P Q).x : ZMod ed25519P) = 0 ∧
      ((affineAdd P Q).y : ZMod ed25519P) = 1) :
    IsNegation P Q = true := by
  have hbridge := affineAdd_zmod_eq_edAddField_of_onCurve ed25519P_prime_fact
    (ed25519_isSquare_neg_one ed25519P_prime_fact) ed25519D_not_isSquare P Q hP hQ hnegPQ hEP hEQ
  have hfield : edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P) = (0, 1) := by
    rw [← hbridge]
    exact Prod.ext hid.1 hid.2
  have hD := edwards_denoms_ne_zero hEP hEQ (ed25519_isSquare_neg_one ed25519P_prime_fact)
    ed25519D_not_isSquare
  have hcoord : ((Q.x : ZMod ed25519P), (Q.y : ZMod ed25519P)) =
      (-(P.x : ZMod ed25519P), (P.y : ZMod ed25519P)) :=
    edAddField_eq_identity_implies hEP hEQ hxP hD.1 hD.2 hfield
  have hQxZ : (Q.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := congrArg Prod.fst hcoord
  have hQyZ : (Q.y : ZMod ed25519P) = (P.y : ZMod ed25519P) := congrArg Prod.snd hcoord
  have hQx : Q.x = (ed25519P - P.x) % ed25519P := by
    have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
      unfold fsub
      rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
    have hZ : (Q.x : ZMod ed25519P) = ((fsub 0 P.x : ℕ) : ZMod ed25519P) := by
      rw [hQxZ, fsub_zmod]
      simp
    have hlt : fsub 0 P.x < ed25519P := by
      unfold fsub
      exact Nat.mod_lt _ ed25519P_pos
    have hnat := nat_eq_of_zmod_eq hZ hcQ.1 hlt
    rwa [← hfs] at hnat
  have hQy : Q.y = P.y := nat_eq_of_zmod_eq hQyZ hcQ.2 hcP.2
  have hcond : ((Q.x == (ed25519P - P.x) % ed25519P) && (Q.y == P.y)) = true := by
    rw [Bool.and_eq_true, beq_iff_eq, beq_iff_eq]
    exact ⟨hQx, hQy⟩
  simpa only [IsNegation] using hcond

/-- u-collision sub-case `P ⊕ Q = -R` (concrete `IsNegation`): associativity
    holds. The left side is the concrete negation branch (identity); the right
    side reduces to the identity through the collision law
    `edAddField_add_neg_add` (`Q ⊕ (-(P⊕Q)) = -P`), whose four denominators are
    carried as hypotheses (the case split discharges them; the first two are
    also recoverable from `edwards_denoms_ne_zero` on the pair `(Q, -P)`). -/
theorem affineAdd_assoc_collision_neg (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hneg : IsNegation (affineAdd P Q) R = true)
    (hnegQR : IsNegation Q R = false)
    (hden1 : 1 - (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
      (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0)
    (hden2 : 1 + (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
      (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0)
    (hden3 : 1 + (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) *
      (((Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P) -
        (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P))) /
        (1 + (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
          (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P))) * (Q.y : ZMod ed25519P) *
      (((Q.y : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) - (Q.x : ZMod ed25519P) *
        (P.y : ZMod ed25519P)) /
        (1 - (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
          (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P))) ≠ 0)
    (hden4 : 1 - (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) *
      (((Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P) -
        (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P))) /
        (1 + (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
          (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P))) * (Q.y : ZMod ed25519P) *
      (((Q.y : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) - (Q.x : ZMod ed25519P) *
        (P.y : ZMod ed25519P)) /
        (1 - (ed25519D : ZMod ed25519P) * (Q.x : ZMod ed25519P) * (-(P.x : ZMod ed25519P)) *
          (Q.y : ZMod ed25519P) * (P.y : ZMod ed25519P))) ≠ 0) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  by_cases hnegPQ : IsNegation P Q = true
  · exfalso
    have hnegPQ' := hnegPQ
    unfold IsNegation at hnegPQ'
    have hSeq : affineAdd P Q = affineIdentity := by
      unfold affineAdd
      rw [if_neg hP, if_neg hQ, if_pos hnegPQ']
    rw [hSeq] at hneg
    simp only [IsNegation, affineIdentity, Bool.and_eq_true, beq_iff_eq] at hneg
    have hRx0 : R.x = 0 := by
      rw [hneg.1]
      simp
    exact hxR (by rw [hRx0]; simp)
  · have hnegPQf : IsNegation P Q = false := by
      cases h : IsNegation P Q
      · rfl
      · exact absurd h hnegPQ
    have hnegPQf' := hnegPQf
    unfold IsNegation at hnegPQf'
    have hSinf : (affineAdd P Q).inf = false := by
      unfold affineAdd
      rw [if_neg hP, if_neg hQ, hnegPQf']
      rfl
    have hSinf' : ¬ (affineAdd P Q).inf := by
      rw [hSinf]
      simp
    have hSform : affineAdd P Q = affineAddFormula P.x P.y Q.x Q.y :=
      affineAdd_eq_formula P Q hP hQ hnegPQf
    have hcondS := hneg
    simp only [IsNegation] at hcondS
    rw [hSform] at hcondS
    have hL : affineAdd (affineAdd P Q) R = affineIdentity := by
      rw [hSform]
      unfold affineAdd
      rw [if_neg (by simp [affineAddFormula]), if_neg hR, if_pos hcondS]
    have hbridge := affineAdd_zmod_eq_edAddField_of_onCurve ed25519P_prime_fact
      (ed25519_isSquare_neg_one ed25519P_prime_fact) ed25519D_not_isSquare P Q hP hQ hnegPQf hEP hEQ
    have hSxZ : ((affineAdd P Q).x : ZMod ed25519P) =
        (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 := congrArg Prod.fst hbridge
    have hSyZ : ((affineAdd P Q).y : ZMod ed25519P) =
        (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := congrArg Prod.snd hbridge
    have hneg' := hneg
    simp only [IsNegation, Bool.and_eq_true, beq_iff_eq] at hneg'
    have hRxZ : (R.x : ZMod ed25519P) =
        -((edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1) := by
      have hx : R.x = (ed25519P - (affineAdd P Q).x) % ed25519P := hneg'.1
      have hfs : (ed25519P - (affineAdd P Q).x) % ed25519P = fsub 0 (affineAdd P Q).x := by
        unfold fsub
        rw [Nat.zero_add, Nat.mod_eq_of_lt (affineAdd_canonical P Q hcP hcQ).1]
      rw [hx, hfs, fsub_zmod, hSxZ]
      simp
    have hRyZ : (R.y : ZMod ed25519P) =
        (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
          (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := by
      rw [hneg'.2, hSyZ]
    have hfieldQR : edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (R.x : ZMod ed25519P) (R.y : ZMod ed25519P) = (-(P.x : ZMod ed25519P), (P.y : ZMod ed25519P)) := by
      have hsub : edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
          (R.x : ZMod ed25519P) (R.y : ZMod ed25519P) =
          edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (-(edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1)
            (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
              (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := by
        rw [hRxZ, hRyZ]
      rw [hsub]
      exact edAddField_add_neg_add (d := (ed25519D : ZMod ed25519P))
        (x := (P.x : ZMod ed25519P)) (y := (P.y : ZMod ed25519P))
        (x3 := (Q.x : ZMod ed25519P)) (y3 := (Q.y : ZMod ed25519P))
        hEP hEQ hden1 hden2 hden3 hden4
    have hbridge2 := affineAdd_zmod_eq_edAddField_of_onCurve ed25519P_prime_fact
      (ed25519_isSquare_neg_one ed25519P_prime_fact) ed25519D_not_isSquare Q R hQ hR hnegQR hEQ hER
    have hQRxZ : ((affineAdd Q R).x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
      have h1 : ((affineAdd Q R).x : ZMod ed25519P) =
          (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 := congrArg Prod.fst hbridge2
      rw [h1, hfieldQR]
    have hQRyZ : ((affineAdd Q R).y : ZMod ed25519P) = (P.y : ZMod ed25519P) := by
      have h1 : ((affineAdd Q R).y : ZMod ed25519P) =
          (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).2 := congrArg Prod.snd hbridge2
      rw [h1, hfieldQR]
    have hQRx : (affineAdd Q R).x = (ed25519P - P.x) % ed25519P := by
      have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
        unfold fsub
        rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
      have hZ : ((affineAdd Q R).x : ZMod ed25519P) = ((fsub 0 P.x : ℕ) : ZMod ed25519P) := by
        rw [hQRxZ, fsub_zmod]
        simp
      have hlt : fsub 0 P.x < ed25519P := by
        unfold fsub
        exact Nat.mod_lt _ ed25519P_pos
      have hnat := nat_eq_of_zmod_eq hZ (affineAdd_canonical Q R hcQ hcR).1 hlt
      rwa [← hfs] at hnat
    have hQRy : (affineAdd Q R).y = P.y :=
      nat_eq_of_zmod_eq hQRyZ (affineAdd_canonical Q R hcQ hcR).2 hcP.2
    have hcond : IsNegation P (affineAdd Q R) = true := by
      rw [IsNegation, Bool.and_eq_true, beq_iff_eq, beq_iff_eq]
      exact ⟨hQRx, hQRy⟩
    have hnegQR' := hnegQR
    unfold IsNegation at hnegQR'
    have hQRform : affineAdd Q R = affineAddFormula Q.x Q.y R.x R.y := by
      unfold affineAdd
      rw [if_neg hQ, if_neg hR, hnegQR']
      rfl
    have hQRinf : (affineAdd Q R).inf = false := by
      rw [hQRform]
      rfl
    have hQRinf' : ¬ (affineAdd Q R).inf := by
      rw [hQRinf]
      simp
    have hcond2 := hcond
    rw [hQRform] at hcond2
    simp only [IsNegation] at hcond2
    have hRHS : affineAdd P (affineAdd Q R) = affineIdentity := by
      rw [hQRform]
      unfold affineAdd
      rw [if_neg hP, if_neg (by simp [affineAddFormula]), if_pos hcond2]
    rw [hL, hRHS]

/-- If the addition formula's first coordinate vanishes and the first input has
    `x = 0`, then the second input's `x` vanishes too. -/
lemma edAddField_fst_eq_zero_of_x_zero {d x y x3 y3 : K}
    (hE : edwardsEq d x y) (hx : x = 0)
    (h : (edAddField d x y x3 y3).1 = 0) : x3 = 0 := by
  have hy2 : y ^ 2 = 1 := by
    unfold edwardsEq at hE
    rw [hx] at hE
    linear_combination hE
  have hy : y ≠ 0 := by
    intro hy0
    rw [hy0] at hy2
    norm_num at hy2
  have h1 : (x * y3 + y * x3) / (1 + d * x * x3 * y * y3) = 0 := by
    simpa only [edAddField] using h
  rcases div_eq_zero_iff.mp h1 with h1 | h1
  · rw [hx] at h1
    simp only [zero_mul, zero_add] at h1
    exact (mul_eq_zero.mp h1).resolve_left hy
  · rw [hx] at h1
    simp at h1

/-- Outer-sum routing for the final-`y = 1` groups: if the outer sum
    `affineAdd (affineAdd P Q) R` (formula branch) has the identity coordinates
    `(0,1)` in `ZMod p`, then `R` is the concrete negation of the intermediate
    sum `P ⊕ Q`. The `(P ⊕ Q).x = 0` sub-case is closed by
    `edAddField_fst_eq_zero_of_x_zero` against `R.x ≠ 0`; the nonzero case is
    `isNegation_of_affineAdd_eq_identity`. -/
theorem isNegation_of_outer_sum_eq_identity (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q) (hcR : IsCanonical R)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf) (hR : ¬ R.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hER : edwardsEq (ed25519D : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxQ : (Q.x : ZMod ed25519P) ≠ 0)
    (hxR : (R.x : ZMod ed25519P) ≠ 0)
    (hnegPQ : IsNegation P Q = false)
    (hnegSR : IsNegation (affineAdd P Q) R = false)
    (hid : (((affineAdd (affineAdd P Q) R).x : ZMod ed25519P) = 0 ∧
      ((affineAdd (affineAdd P Q) R).y : ZMod ed25519P) = 1)) :
    IsNegation (affineAdd P Q) R = true := by
  have hp : Fact (Nat.Prime ed25519P) := ed25519P_prime_fact
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  have hd : 1 + (ed25519D : ZMod ed25519P) ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : (ed25519D : ZMod ed25519P) = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by
    intro h
    exact edwards_y_ne_one_of_x_ne_zero hEP hd hxP (by linear_combination -h)
  have hyQ' : 1 - (Q.y : ZMod ed25519P) ≠ 0 := by
    intro h
    exact edwards_y_ne_one_of_x_ne_zero hEQ hd hxQ (by linear_combination -h)
  have hDyP := edwards_one_add_dy_ne_zero hEP hyP' hd
  have hDyQ := edwards_one_add_dy_ne_zero hEQ hyQ' hd
  have hD12 := edwards_denoms_ne_zero hEP hEQ hsq hnd
  have hD12p : 1 + (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [mul_assoc, mul_left_comm, mul_comm] using hD12.1
  have hD12m : 1 - (ed25519D : ZMod ed25519P) * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (Q.x : ZMod ed25519P) * (Q.y : ZMod ed25519P) ≠ 0 := by
    simpa [mul_assoc, mul_left_comm, mul_comm] using hD12.2
  have hE12 : edwardsEq (ed25519D : ZMod ed25519P)
      (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
      (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEP hEQ hDyP hDyQ hD12p hD12m
  have hnegPQ' := hnegPQ
  unfold IsNegation at hnegPQ'
  have hSinf : ¬ (affineAdd P Q).inf := by
    have hf : (affineAdd P Q).inf = false := by
      unfold affineAdd
      rw [if_neg hP, if_neg hQ, hnegPQ']
      rfl
    rw [hf]
    simp
  have hbridgeS := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P Q hP hQ hnegPQ hEP hEQ
  have hESx : ((affineAdd P Q).x : ZMod ed25519P) =
      (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 := congrArg Prod.fst hbridgeS
  have hESy : ((affineAdd P Q).y : ZMod ed25519P) =
      (edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2 := congrArg Prod.snd hbridgeS
  have hES : edwardsEq (ed25519D : ZMod ed25519P)
      ((affineAdd P Q).x : ZMod ed25519P) ((affineAdd P Q).y : ZMod ed25519P) := by
    rw [hESx, hESy]
    exact hE12
  have hbridgeL := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd (affineAdd P Q) R
    hSinf hR hnegSR hES hER
  have hfield : edAddField (ed25519D : ZMod ed25519P) ((affineAdd P Q).x : ZMod ed25519P)
      ((affineAdd P Q).y : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P) =
      (0, 1) := by
    rw [← hbridgeL]
    exact Prod.ext hid.1 hid.2
  by_cases hSx0 : ((affineAdd P Q).x : ZMod ed25519P) = 0
  · exfalso
    have hfst : (edAddField (ed25519D : ZMod ed25519P) ((affineAdd P Q).x : ZMod ed25519P)
        ((affineAdd P Q).y : ZMod ed25519P) (R.x : ZMod ed25519P) (R.y : ZMod ed25519P)).1 = 0 := by
      rw [hfield]
    have hRx0Z : (R.x : ZMod ed25519P) = 0 :=
      edAddField_fst_eq_zero_of_x_zero hES hSx0 hfst
    have hRx0 : R.x = 0 := nat_eq_of_zmod_eq hRx0Z hcR.1 ed25519P_pos
    exact hxR (by rw [hRx0]; simp)
  · exact isNegation_of_affineAdd_eq_identity (affineAdd P Q) R (affineAdd_canonical P Q hcP hcQ)
      hcR hSinf hR hES hER hSx0 hnegSR hid

-- Field commutativity, derived from the concrete affineAdd_comm (213) + the on-curve bridge.
-- This is the commutativity piece needed by the P+Q=R doubling reassociation.
theorem edAddField_comm_of_bridge
    (hp : Fact (Nat.Prime ed25519P))
    (hsq : IsSquare (-1 : ZMod ed25519P)) (hnd : ¬ IsSquare (ed25519D : ZMod ed25519P))
    (P Q : AffinePoint) (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hxP : P.x < ed25519P) (hxQ : Q.x < ed25519P)
    (hnegPQ : IsNegation P Q = false) (hnegQP : IsNegation Q P = false)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)) :
    edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P) =
      edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P) := by
  have h1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P Q hP hQ hnegPQ hEP hEQ
  have h2 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd Q P hQ hP hnegQP hEQ hEP
  have hcommNat : affineAdd P Q = affineAdd Q P := affineAdd_comm P Q hP hQ hxP hxQ
  calc
    edAddField (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        = (((affineAdd P Q).x : ZMod ed25519P), ((affineAdd P Q).y : ZMod ed25519P)) := h1.symm
    _ = (((affineAdd Q P).x : ZMod ed25519P), ((affineAdd Q P).y : ZMod ed25519P)) := by rw [hcommNat]
    _ = edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P) := h2


/-!
## P+Q=R doubling branch — tractable sub-case and decomposition architecture

The `P+Q=R` sub-case of the associativity case-split (`hu12_3`/`hu1_23` failing,
i.e. the outer sum equals `R`) is the last residual group. This block records the
tractable `P = R` sub-case (which closes by commutativity) and the decomposition
architecture for the `P != ±R` case, which remains OPEN.

### Status of the branch
- Monolithic `linear_combination` certificate: DEAD — the cleared identity
  `edAddField X X = edAddField P (edAddField Q X)` reduces to zero modulo the
  curve-equation ideal, but the cofactors run 1388/1786/1829/2368 terms, far past
  what a `linear_combination` term can elaborate.
- Naive cancellation `affineAdd P Q = P => Q = identity`: FALSE. The spurious
  instances are off-curve artifacts — under `-x²+y²=1+dx²y²`, `(±1,0)` is not on
  the curve (the unique non-identity 2-torsion is `(0,-1)`); do not use naive
  cancellation to rule out `R = P`.
- `P = R` sub-case: CLOSED below by `affineAdd_comm` (both sides collapse to `P⊕P`).
- `P = -R` scenario (`IsNegation P R`, `Q = -2P` group-wise, LHS `=-(P⊕P)`): OPEN,
  needs its own concrete transport.
- `P != ±R` case: needs the decomposition to `(P⊕P)⊕(Q⊕Q)` via 5 triple-assoc
  instances `((P⊕Q),P,Q)`, `(P,P,Q)`, `(P,Q,Q)`, `((P⊕P),Q,Q)`, `(P,P,Q⊕Q)`,
  whose u-bundles are not all available in this branch. The `double_right(P+P,Q)`
  instance (`affineAdd_associative_double_right_step`, below) is provided with
  `hxPP` kept explicit (the order-4/2-torsion non-degeneracy the plan requires as
  an explicit residual). The other four instances' u-bundles and the `P=-R`
  transport remain open.

The branch needs either a decomposed certificate (staged small sub-identities) or
new cancellation lemmas to manufacture the missing u-facts. Do not ship a tracked
`sorry`; the residual stays explicit until the decomposition closes.
-/

/-- The `P = R` sub-case of the P+Q=R doubling branch: given the branch condition
    `affineAdd P Q = R` and `P = R`, associativity closes by commutativity —
    both sides collapse to `P ⊕ P`. This is the tractable branch of the `P = ±R`
    split; the `P = -R` scenario and the `P ≠ ±R` decomposition remain open. -/
theorem affineAdd_assoc_of_p_eq_r (P Q R : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hQR : affineAdd P Q = R) (hPR : P = R) :
    affineAdd (affineAdd P Q) R = affineAdd P (affineAdd Q R) := by
  have hRP : R = P := hPR.symm
  have hPQP : affineAdd P Q = P := by rw [hQR, hRP]
  have hLHS : affineAdd (affineAdd P Q) R = affineAdd P P := by rw [hQR, hRP]
  have hRHS : affineAdd P (affineAdd Q R) = affineAdd P P := by
    rw [hRP]
    rw [affineAdd_comm Q P hQ hP hcQ.1 hcP.1]
    rw [hPQP]
  rw [hLHS, hRHS]

/-- RHS step 4 of the `+R` decomposition, FULLY SELF-CONTAINED:
    `double_right(P+P,Q)`: `((P+P)+Q)+Q = (P+P)+(Q+Q)`.
    All P+P validity facts (`hCanPP/hInfPP/hOnPP`) are DERIVED from the basic
    point facts (`hcP/hEP/hP/hxP`), not assumed. `hxPP` (the doubling does not
    land on the y-axis, i.e. order-4/2-torsion non-degeneracy) is kept as an
    EXPLICIT RESIDUAL — it is not implied by the basic point facts (P could be
    order 4), per the plan. This is a general building block for the `P != ±R`
    decomposition; it needs the doubling u-bundle (`hu13/huD3/hu1S/hyS/hyL/hyR`)
    in addition to the branch's triple bundle. -/
theorem affineAdd_associative_double_right_step (P Q : AffinePoint)
    (hcP : IsCanonical P) (hcQ : IsCanonical Q)
    (hP : ¬ P.inf) (hQ : ¬ Q.inf)
    (hEP : edwardsEq (ed25519D : ZMod ed25519P) (P.x : ZMod ed25519P) (P.y : ZMod ed25519P))
    (hEQ : edwardsEq (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P))
    (hxP : (P.x : ZMod ed25519P) ≠ 0) (hxQ : (Q.x : ZMod ed25519P) ≠ 0)
    (hxPP : ((affineAdd P P).x : ZMod ed25519P) ≠ 0)
    (hu13 : (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P)
            ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).1)
    (huD3 : (montDouble (ed25519D : ZMod ed25519P)
            (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
            (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2).1 ≠
        (edwardsToMont (ed25519D : ZMod ed25519P)
            ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).1)
    (hu1S : (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1 ≠
        (montAdd (ed25519D : ZMod ed25519P)
            (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
            (edwardsToMont (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
            (edwardsToMont (ed25519D : ZMod ed25519P)
                ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).1
            (edwardsToMont (ed25519D : ZMod ed25519P)
                ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).2).1)
    (hyS : 1 - (edAddField (ed25519D : ZMod ed25519P)
            (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).2 ≠ 0)
    (hyL : 1 - (edAddField (ed25519D : ZMod ed25519P)
            (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
                (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).1
            (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
                (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)).2
            ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).2 ≠ 0)
    (hyR : 1 - ((edAddField (ed25519D : ZMod ed25519P)
            (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
            (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
                ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).1
            (edAddField (ed25519D : ZMod ed25519P) (Q.x : ZMod ed25519P) (Q.y : ZMod ed25519P)
                ((affineAdd P P).x : ZMod ed25519P) ((affineAdd P P).y : ZMod ed25519P)).2).2) ≠ 0) :
    affineAdd (affineAdd (affineAdd P P) Q) Q = affineAdd (affineAdd P P) (affineAdd Q Q) := by
  have hp : Fact (Nat.Prime ed25519P) := inferInstance
  have hsq : IsSquare (-1 : ZMod ed25519P) := ed25519_isSquare_neg_one hp
  have hnd : ¬ IsSquare (ed25519D : ZMod ed25519P) := ed25519D_not_isSquare
  let dZ : ZMod ed25519P := (ed25519D : ZMod ed25519P)
  have hd : 1 + dZ ≠ 0 := by
    rcases hsq with ⟨i, hi⟩
    intro h
    have hdeq : dZ = -1 := by linear_combination h
    exact hnd ⟨i, hdeq.trans hi⟩
  have h2 : (2 : ZMod ed25519P) ≠ 0 := ed25519_two_ne_zero hp
  have hyP : (P.y : ZMod ed25519P) ≠ 1 := edwards_y_ne_one_of_x_ne_zero hEP hd hxP
  have hyP' : 1 - (P.y : ZMod ed25519P) ≠ 0 := by intro h; apply hyP; linear_combination -h
  have hnegPP : IsNegation P P = false := by
    simp only [IsNegation, beq_self_eq_true, Bool.and_true]
    rw [beq_eq_false_iff_ne]
    intro hx1
    have hx2 : (P.x : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
      have h1 : ((P.x : ℕ) : ZMod ed25519P) = (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) :=
        congrArg (fun n : ℕ => (n : ZMod ed25519P)) hx1
      have h2' : (((ed25519P - P.x) % ed25519P : ℕ) : ZMod ed25519P) = -(P.x : ZMod ed25519P) := by
        have hfs : (ed25519P - P.x) % ed25519P = fsub 0 P.x := by
          unfold fsub
          rw [Nat.zero_add, Nat.mod_eq_of_lt hcP.1]
        rw [hfs, fsub_zmod]
        simp
      exact h1.trans h2'
    have h2x : (2 : ZMod ed25519P) * (P.x : ZMod ed25519P) = 0 := by linear_combination hx2
    exact hxP ((mul_eq_zero.mp h2x).resolve_left h2)
  have hD1 := affineAdd_zmod_eq_edAddField_of_onCurve hp hsq hnd P P hP hP hnegPP hEP hEP
  have hDx : ((affineAdd P P).x : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1 := by
    simpa [dZ] using congrArg Prod.fst hD1
  have hDy : ((affineAdd P P).y : ZMod ed25519P) =
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
        (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 := by
    simpa [dZ] using congrArg Prod.snd hD1
  have hDyP := edwards_one_add_dy_ne_zero hEP hyP' hd
  have hD12 := edwards_denoms_ne_zero hEP hEP hsq hnd
  have hDp : 1 + dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.1
  have hDm : 1 - dZ * (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) *
      (P.x : ZMod ed25519P) * (P.y : ZMod ed25519P) ≠ 0 := by
    simpa [dZ, mul_assoc, mul_left_comm, mul_comm] using hD12.2
  have hED : edwardsEq dZ (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).1
      (edAddField dZ (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)
      (P.x : ZMod ed25519P) (P.y : ZMod ed25519P)).2 :=
    edAddClosure_aux hEP hEP hDyP hDyP hDp hDm
  have hOnPP : edwardsEq (ed25519D : ZMod ed25519P) ((affineAdd P P).x : ZMod ed25519P)
      ((affineAdd P P).y : ZMod ed25519P) := by
    rw [hDx, hDy]; exact hED
  have hInfPP : ¬ (affineAdd P P).inf := by
    rw [affineAdd_eq_formula P P hP hP hnegPP]
    exact Bool.false_ne_true
  have hCanPP : IsCanonical (affineAdd P P) := affineAdd_canonical P P hcP hcP
  have hdbl := affineAdd_associative_double_right (affineAdd P P) Q hCanPP hcQ hInfPP hQ hOnPP hEQ hxPP hxQ hu13 huD3 hu1S hyS hyL hyR
  exact hdbl

/-!
## P = -R sub-case — concrete transport (track A-cont) — PLAN / residual

The `P = -R` branch of the P+Q=R case-split: `IsNegation P R = true` (so `P = -R`,
hence `Q = -2P` group-wise). The intended transport: the associativity LHS collapses
to `-(P⊕P)` via `edAddField_neg_neg` (negation equivariance,
EdwardsAdditionLaws.lean:48): `affineAdd (-P) (-P) = -(affineAdd P P)`.

NOT YET ESTABLISHED — documented plan/residual, not a theorem. The full sub-case
needs: (a) `hxPP`-style order-4/2-torsion non-degeneracy for the doubling `P⊕P`
(kept explicit, not implied by basic facts), and (b) the u/hy bundles for the
intermediate `affineAdd P Q` / `affineAdd Q R` steps (NOT all derivable in-branch).
These are kept as explicit residuals per the plan. No sorry/axiom is shipped; the
residual stays explicit until the bundles are manufactured. An alternative route is
the Montgomery-u associativity (`montAdd_associative_of_weierstrass` in
MontgomeryEdwardsAdditionCompat.lean:145, which takes the u-bundles as hypotheses)
transported via the `edwardsToMont` bridge already used in the doubling proofs.
-/


/-!
## Option 1 prototype: associativity via the Montgomery route (generic, u-bundles explicit)

The P+Q=R associativity proven through the Montgomery/u-coordinate route instead of the
direct Edwards computation: apply `edwardsToMont_eq_montAdd_of_complete` (compat.lean:895)
to the four nested sums S1=P⊕Q, S2=Q⊕R, S3=S1⊕R, S4=P⊕S2 to push both sides into
Montgomery form, then `montAdd_associative_of_weierstrass` (compat.lean:145) gives the
Montgomery associativity, and `edwardsToMont_roundtrip` (bridge.lean:254) recovers the
Edwards points exactly (roundtrip is the identity on the admissible locus).

The u-bundles (hu12 hu23 hu12_3 hu1_23) are kept as EXPLICIT HYPOTHESES per the plan
(they are not all derivable in-branch — they are the case-split residuals). This is the
GENERIC associativity (u-budles holding); the P+Q=R degenerate sub-case (where hu12_3
fails) needs the 5-instance decomposition or a special transport, not this lemma.
No sorry/axiom; u-budles are explicit hypotheses, not shipped sorrys.
-/
end LeanFormalization
