import Mathlib
import LeanFormalization.MultiKrumConvergence
import LeanFormalization.KrumSelection

/-!
# Instantiating the Multi-Krum bias bound `β` for an explicit selected subset

`MultiKrumConvergenceBias.lean` makes the convergence theorem conditional on a
bias sequence `β_t` with

`‖E[ĝ_t | ℱ_t] − ∇f(θ_t)‖ ≤ β_t` and on the summability of `∑ η_t β_t²`.

`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md` explains why the real selection
rule does not by itself supply any particular `β`: selection is a function of
the realized gradient values, so `E[ξ_S | ℱ_t]` is not generally zero and the
separation model bounds distances, not the conditional expectation of a
selection indicator.  This module does not repair that gap.  It does something
narrower and honest: it instantiates `β` as a **deterministic bound on the
aggregate bias of an explicitly selected subset**, and proves that the bound is
*uniform in the selection* — it holds for every subset of the relevant
cardinality, hence a priori for whatever subset the real rule returns.

## The bound

Write `mean g S` for the arithmetic mean of the candidate gradients over `S`;
this is the simplified Multi-Krum mean and, when `α = Fin n`, exactly the
aggregate `mkAggregate g S` of `MultiKrumConvergence.lean`
(`mean_eq_mkAggregate`).  For `S ⊆ univ` with `k = S.card`, `m = (univ \ S).card`
and `n = univ.card`, the full mean is the convex combination

`mean g univ = (k/n) • mean g S + (m/n) • mean g (univ \ S)`,

so the selection bias is *exactly* the complement-weighted distance between the
two means (`mean_sub_mean_univ`):

`mean g S − mean g univ = (m/n) • (mean g S − mean g (univ \ S))`.

Two consequences are proved:

* if every pair of candidate gradients is at distance at most `R`, then
  `‖mean g S − mean g univ‖ ≤ (m/n) · R` (`mean_bias_of_diameter`), because a
  mean is a convex combination and the distance between two convex
  combinations of points with diameter `R` is at most `R`;
* if every candidate lies in a ball of radius `ρ` about `c`, then
  `‖mean g S − mean g univ‖ ≤ (m/n) · 2ρ` (`mean_bias_of_ball`).

With the runtime's neighbour count `k = n − f − 2` (so `m = f + 2`) the first
bound is the instantiated Multi-Krum bias

`β = ((f+2)/n) · R` (`betaDiameter`, `mkAggregate_bias_of_diameter`),

and the second is `β = 2 · ((f+2)/n) · ρ` (`betaRadius`,
`mkAggregate_bias_of_ball`).  These are bounds on the *realized* aggregate
bias.  They are uniform in the selection: no hypothesis is placed on how `S`
was chosen, only on `S.card` and on the geometry of the candidate gradients.

## What is deliberately not claimed

* **Not the full real selection rule.**  No claim about which subset
  Multi-Krum returns, none that it is honest, and none about the Go runtime's
  `Float` arithmetic.  Here `mkAggregate` is the abstract `ℝ` aggregate of
  `MultiKrumConvergence.lean`, whose `Float` ↔ `ℝ` correspondence is explicitly
  not machine-checked there.
* **Not `β_t` for the stochastic process.**  No conditional expectation,
  measurability, integrability or adaptedness statement is proved, so this
  does not instantiate `∑ η_t β_t² < ∞`; the hypothesis
  `hbias_summable` of `biased_multikrum_convergence_ae` remains a hypothesis.
* **Not a bound from separation alone.**  The Krum separation margin is a
  *lower* bound on honest–Byzantine distance (`D² ≤ distSq`), while a bias
  bound needs an *upper* bound on distances.  `separation_does_not_bound_bias`
  makes this failure machine-checked: with the honest cluster collapsed at `0`,
  one Byzantine candidate at distance `t`, and the separation/guard/margin
  hypotheses of `KrumSelection.lean` satisfied, the bias is `t/5` and grows
  without bound while `D = 1` is fixed.
* **No empirical constant.**  `R`, `ρ`, `r` and `U` are explicit hypotheses;
  nothing here measures them or asserts they hold in deployment.
-/

namespace LeanFormalization

open scoped BigOperators

variable {α : Type*} [Fintype α] [DecidableEq α]
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

section Mean

variable {n : ℕ}

/-- The arithmetic mean of the candidate gradients indexed by `S`: the
simplified Multi-Krum mean.  It is exactly `mkAggregate g S` when the index
type is `Fin n`.  On `S = ∅` the definition gives `0`, which is why every
statement below assumes `0 < S.card` when a mean is used as a mean. -/
noncomputable def mean (g : α → E) (S : Finset α) : E :=
  (S.card : ℝ)⁻¹ • ∑ i ∈ S, g i

/-- `mean` is the same object as the aggregate `mkAggregate` of
`MultiKrumConvergence.lean`, for indices `Fin n`. -/
lemma mean_eq_mkAggregate (g : Fin n → E) (S : Finset (Fin n)) :
    mean g S = mkAggregate g S := rfl

omit [Fintype α] [DecidableEq α] in
/-- The sum over `S` is `S.card` times the mean. -/
lemma sum_eq_smul_mean (g : α → E) (S : Finset α) :
    ∑ i ∈ S, g i = (S.card : ℝ) • mean g S := by
  rw [mean, smul_smul]
  by_cases h : S.card = 0
  · have hS : S = ∅ := Finset.card_eq_zero.mp h
    simp [hS]
  · rw [mul_inv_cancel₀ (by exact_mod_cast (Nat.ne_of_gt (Nat.pos_of_ne_zero h))), one_smul]

omit [Fintype α] [DecidableEq α] in
/-- The mean minus a reference point is the mean of the centered gradients. -/
lemma mean_sub (g : α → E) (S : Finset α) (hS : 0 < S.card) (x : E) :
    mean g S - x = (S.card : ℝ)⁻¹ • ∑ i ∈ S, (g i - x) := by
  rw [mean]
  have hne : (S.card : ℝ) ≠ 0 := by exact_mod_cast (Nat.ne_of_gt hS)
  have hsplit : ∑ i ∈ S, g i = ∑ i ∈ S, (g i - x) + (S.card : ℝ) • x := by
    have h1 : ∑ i ∈ S, (g i - x) + ∑ i ∈ S, (fun _ : α => x) i = ∑ i ∈ S, g i := by
      rw [← Finset.sum_add_distrib]
      refine Finset.sum_congr rfl ?_
      intro i _
      abel
    have hconst : ∑ i ∈ S, (fun _ : α => x) i = (S.card : ℝ) • x := by
      rw [Finset.sum_const, Nat.cast_smul_eq_nsmul ℝ]
    rw [hconst] at h1
    exact h1.symm
  rw [hsplit, smul_add]
  have hcancel : (S.card : ℝ)⁻¹ • ((S.card : ℝ) • x) = x := by
    rw [smul_smul, inv_mul_cancel₀ hne, one_smul]
  rw [hcancel]
  abel

omit [Fintype α] [DecidableEq α] in
/-- The mirror of `mean_sub`: the reference point minus the mean. -/
lemma sub_mean (g : α → E) (S : Finset α) (hS : 0 < S.card) (x : E) :
    x - mean g S = (S.card : ℝ)⁻¹ • ∑ i ∈ S, (x - g i) := by
  rw [mean]
  have hne : (S.card : ℝ) ≠ 0 := by exact_mod_cast (Nat.ne_of_gt hS)
  have h1 : x - (S.card : ℝ)⁻¹ • ∑ i ∈ S, g i =
      (S.card : ℝ)⁻¹ • ((S.card : ℝ) • x - ∑ i ∈ S, g i) := by
    rw [smul_sub, smul_smul, inv_mul_cancel₀ hne, one_smul]
  rw [h1, Finset.sum_sub_distrib]
  rw [Finset.sum_const, Nat.cast_smul_eq_nsmul ℝ]

/-- The full mean is the convex combination of the selected mean and the mean
of the complement: `mean g univ = (k/n) • mean g S + (m/n) • mean g (univ \ S)`
with `k = S.card` and `m = (univ \ S).card`. -/
lemma mean_univ_eq_mix (g : α → E) (S : Finset α) (hS : S ⊆ Finset.univ)
    (hn : ((Finset.univ : Finset α).card : ℝ) ≠ 0) :
    mean g (Finset.univ : Finset α) =
      ((S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S +
        (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
          mean g ((Finset.univ : Finset α) \ S) := by
  change (Finset.univ.card : ℝ)⁻¹ • ∑ i ∈ (Finset.univ : Finset α), g i =
    ((S.card : ℝ) / (Finset.univ.card : ℝ)) • mean g S +
      (((Finset.univ \ S).card : ℝ) / (Finset.univ.card : ℝ)) •
        mean g ((Finset.univ : Finset α) \ S)
  rw [← Finset.sum_sdiff hS]
  rw [sum_eq_smul_mean, sum_eq_smul_mean]
  have h1 : ((Finset.univ : Finset α).card : ℝ)⁻¹ * (S.card : ℝ)
      = (S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ) := by
    field_simp [hn]
  have h2 : ((Finset.univ : Finset α).card : ℝ)⁻¹ * (((Finset.univ \ S).card : ℕ) : ℝ)
      = (((Finset.univ \ S).card : ℕ) : ℝ) / ((Finset.univ : Finset α).card : ℝ) := by
    field_simp [hn]
  simp only [smul_add, smul_smul]
  rw [h1, h2]
  abel

/-- The cardinality of the complement of `S` in the universal finset. -/
lemma card_sdiff_univ (S : Finset α) :
    (Finset.univ \ S).card = (Finset.univ : Finset α).card - S.card := by
  rw [Finset.card_sdiff]
  simp

/-- **Exact identity for the selection bias.**  The selected mean minus the full
mean is the complement-weighted difference of the two means:

`mean g S − mean g univ = (m/n) • (mean g S − mean g (univ \ S))`,

where `m = (univ \ S).card` and `n = univ.card`.  This is the algebraic core
of every bound below: the bias carries the fraction of candidates left out,
and the two means must differ for the bias to be nonzero. -/
lemma mean_sub_mean_univ (g : α → E) (S : Finset α)
    (hn : ((Finset.univ : Finset α).card : ℝ) ≠ 0) :
    mean g S - mean g (Finset.univ : Finset α) =
      (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
        (mean g S - mean g ((Finset.univ : Finset α) \ S)) := by
  have hS : S ⊆ Finset.univ := Finset.subset_univ S
  have hcard : ((Finset.univ \ S).card : ℝ) = ((Finset.univ : Finset α).card : ℝ) - (S.card : ℝ) := by
    rw [card_sdiff_univ S, Nat.cast_sub (Finset.card_le_card hS)]
  have hmix := mean_univ_eq_mix g S hS hn
  calc mean g S - mean g Finset.univ
      = mean g S - ((S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S
            - (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
                mean g (Finset.univ \ S) := by
          rw [hmix]
          abel
    _ = (1 - (S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S
            - (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
                mean g (Finset.univ \ S) := by
          rw [show mean g S - ((S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S =
                        (1 - (S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S by
                      rw [sub_smul]
                      simp]
    _ = (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) • mean g S
            - (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
                mean g ((Finset.univ : Finset α) \ S) := by
          rw [show (1 : ℝ) - (S.card : ℝ) / ((Finset.univ : Finset α).card : ℝ) =
              (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) by
            rw [hcard]
            field_simp [hn]]

    _ = (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
          (mean g S - mean g ((Finset.univ : Finset α) \ S)) := by
          rw [smul_sub]

end Mean

section BiasBounds

variable {n : ℕ}

/-- The instantiated Multi-Krum diameter bias bound: with `n` candidates, `f`
Byzantine candidates and an explicit diameter bound `R` on all pairwise
candidate distances, `β = ((f+2)/n) · R`. -/
noncomputable def betaDiameter (n f : ℕ) (R : ℝ) : ℝ :=
  ((f + 2 : ℕ) : ℝ) / (n : ℝ) * R

/-- The instantiated Multi-Krum ball bias bound: with `n` candidates, `f`
Byzantine candidates and a common ball radius `ρ`, `β = 2 · ((f+2)/n) · ρ`. -/
noncomputable def betaRadius (n f : ℕ) (ρ : ℝ) : ℝ :=
  2 * ((f + 2 : ℕ) : ℝ) / (n : ℝ) * ρ

omit [Fintype α] [DecidableEq α] in
/-- Distance between two means is at most the diameter of the candidate set:
a mean is a convex combination, and the distance between two convex
combinations of points with pairwise distance at most `R` is at most `R`. -/
lemma norm_mean_sub_mean_le_diameter (g : α → E) (S T : Finset α) (R : ℝ)
    (hR : ∀ i j, ‖g i - g j‖ ≤ R) (hS : S.Nonempty) (hT : T.Nonempty) :
    ‖mean g S - mean g T‖ ≤ R := by
  have hScard : 0 < S.card := Finset.card_pos.mpr hS
  have hTcard : 0 < T.card := Finset.card_pos.mpr hT
  rw [mean_sub g S hScard (mean g T)]
  calc ‖(S.card : ℝ)⁻¹ • ∑ i ∈ S, (g i - mean g T)‖
      = (S.card : ℝ)⁻¹ * ‖∑ i ∈ S, (g i - mean g T)‖ := by
        rw [norm_smul, Real.norm_eq_abs, abs_of_pos (inv_pos.mpr (by exact_mod_cast hScard))]
    _ ≤ (S.card : ℝ)⁻¹ * ∑ i ∈ S, ‖g i - mean g T‖ := by
        gcongr
        exact norm_sum_le S _
    _ ≤ R := by
        have h1 : ∀ i ∈ S, ‖g i - mean g T‖ ≤ R := by
          intro i _
          rw [show g i - mean g T = -(mean g T - g i) by abel, mean_sub g T hTcard (g i)]
          rw [norm_neg, norm_smul, Real.norm_eq_abs,
            abs_of_pos (inv_pos.mpr (by exact_mod_cast hTcard))]
          calc (T.card : ℝ)⁻¹ * ‖∑ j ∈ T, (g j - g i)‖
              ≤ (T.card : ℝ)⁻¹ * ∑ j ∈ T, ‖g j - g i‖ := by
                gcongr
                exact norm_sum_le T _
              _ ≤ R := by
                have hsum := Finset.sum_le_card_nsmul T (fun j => ‖g j - g i‖) R
                  (fun j _ => hR j i)
                have h2 : (T.card : ℝ)⁻¹ * (∑ j ∈ T, ‖g j - g i‖) ≤
                    (T.card : ℝ)⁻¹ * ((T.card : ℝ) * R) := by
                  gcongr
                  simpa [nsmul_eq_mul, mul_comm, mul_left_comm, mul_assoc] using hsum
                rw [show (T.card : ℝ)⁻¹ * ((T.card : ℝ) * R) = R by field_simp] at h2
                exact h2
        have hsum := Finset.sum_le_card_nsmul S (fun i => ‖g i - mean g T‖) R h1
        have h2 : (S.card : ℝ)⁻¹ * (∑ i ∈ S, ‖g i - mean g T‖) ≤
            (S.card : ℝ)⁻¹ * ((S.card : ℝ) * R) := by
          gcongr
          simpa [nsmul_eq_mul, mul_comm, mul_left_comm, mul_assoc] using hsum
        rw [show (S.card : ℝ)⁻¹ * ((S.card : ℝ) * R) = R by field_simp] at h2
        exact h2

/-- Diameter bias bound: if every pair of candidate gradients is at distance at
most `R`, then for every nonempty selected `S` and nonempty complement,

`‖mean g S − mean g univ‖ ≤ ((univ \ S).card / univ.card) · R`.

The prefactor is exactly the fraction of candidates left out of the selected
mean, so with the runtime's `k = n − f − 2` it is `(f+2)/n`. -/
theorem mean_bias_of_diameter (g : α → E) (S : Finset α) (R : ℝ)
    (hR : ∀ i j, ‖g i - g j‖ ≤ R)
    (hS : 0 < S.card) (hT : 0 < (Finset.univ \ S).card) :
    ‖mean g S - mean g Finset.univ‖ ≤
      (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) * R := by
  have hn : ((Finset.univ : Finset α).card : ℝ) ≠ 0 := by
    exact_mod_cast (Nat.ne_of_gt
      (lt_of_lt_of_le hS (Finset.card_le_card (Finset.subset_univ S))))
  have hnpos : (0 : ℝ) < ((Finset.univ : Finset α).card : ℝ) := by
    exact_mod_cast (lt_of_lt_of_le hS (Finset.card_le_card (Finset.subset_univ S)))
  have hc : 0 ≤ (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) :=
    div_nonneg (Nat.cast_nonneg _) (le_of_lt hnpos)
  calc ‖mean g S - mean g Finset.univ‖
      = ‖(((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
          (mean g S - mean g (Finset.univ \ S))‖ := by
          rw [mean_sub_mean_univ g S hn]
    _ = (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) *
          ‖mean g S - mean g (Finset.univ \ S)‖ := by
          rw [norm_smul, Real.norm_eq_abs, abs_of_nonneg hc]
    _ ≤ (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) * R :=
          mul_le_mul_of_nonneg_left
            (norm_mean_sub_mean_le_diameter g S (Finset.univ \ S) R hR
              (Finset.card_pos.mp hS) (Finset.card_pos.mp hT)) hc

omit [Fintype α] [DecidableEq α] in
/-- Distance between two means is at most twice the radius of a common ball:
both means lie in that ball. -/
lemma norm_mean_sub_mean_le_ball (g : α → E) (S T : Finset α) (c : E) (ρ : ℝ)
    (hball : ∀ i, ‖g i - c‖ ≤ ρ) (hS : S.Nonempty) (hT : T.Nonempty) :
    ‖mean g S - mean g T‖ ≤ 2 * ρ := by
  have hScard : 0 < S.card := Finset.card_pos.mpr hS
  have hTcard : 0 < T.card := Finset.card_pos.mpr hT
  have h1 : ‖mean g S - c‖ ≤ ρ := by
    rw [mean_sub g S hScard c]
    calc ‖(S.card : ℝ)⁻¹ • ∑ i ∈ S, (g i - c)‖
        = (S.card : ℝ)⁻¹ * ‖∑ i ∈ S, (g i - c)‖ := by
          rw [norm_smul, Real.norm_eq_abs, abs_of_pos (inv_pos.mpr (by exact_mod_cast hScard))]
      _ ≤ (S.card : ℝ)⁻¹ * ∑ i ∈ S, ‖g i - c‖ := by
          gcongr
          exact norm_sum_le S _
      _ ≤ ρ := by
        have hsum := Finset.sum_le_card_nsmul S (fun i => ‖g i - c‖) ρ
          (fun i _ => hball i)
        have h2 : (S.card : ℝ)⁻¹ * (∑ i ∈ S, ‖g i - c‖) ≤
            (S.card : ℝ)⁻¹ * ((S.card : ℝ) * ρ) := by
          gcongr
          simpa [nsmul_eq_mul, mul_comm, mul_left_comm, mul_assoc] using hsum
        rw [show (S.card : ℝ)⁻¹ * ((S.card : ℝ) * ρ) = ρ by field_simp] at h2
        exact h2
  have h2 : ‖mean g T - c‖ ≤ ρ := by
    rw [mean_sub g T hTcard c]
    calc ‖(T.card : ℝ)⁻¹ • ∑ i ∈ T, (g i - c)‖
        = (T.card : ℝ)⁻¹ * ‖∑ i ∈ T, (g i - c)‖ := by
          rw [norm_smul, Real.norm_eq_abs, abs_of_pos (inv_pos.mpr (by exact_mod_cast hTcard))]
      _ ≤ (T.card : ℝ)⁻¹ * ∑ i ∈ T, ‖g i - c‖ := by
          gcongr
          exact norm_sum_le T _
      _ ≤ ρ := by
        have hsum := Finset.sum_le_card_nsmul T (fun i => ‖g i - c‖) ρ
          (fun i _ => hball i)
        have h2 : (T.card : ℝ)⁻¹ * (∑ i ∈ T, ‖g i - c‖) ≤
            (T.card : ℝ)⁻¹ * ((T.card : ℝ) * ρ) := by
          gcongr
          simpa [nsmul_eq_mul, mul_comm, mul_left_comm, mul_assoc] using hsum
        rw [show (T.card : ℝ)⁻¹ * ((T.card : ℝ) * ρ) = ρ by field_simp] at h2
        exact h2
  calc ‖mean g S - mean g T‖ = ‖(mean g S - c) + (c - mean g T)‖ := by abel_nf
      _ ≤ ‖mean g S - c‖ + ‖c - mean g T‖ := norm_add_le _ _
      _ ≤ ρ + ρ := add_le_add h1 (by
        rw [show c - mean g T = -(mean g T - c) by abel, norm_neg]
        exact h2)
      _ = 2 * ρ := by ring

/-- Ball bias bound: if every candidate lies in a ball of radius `ρ` about `c`,
then for every nonempty selected `S` and nonempty complement,

`‖mean g S − mean g univ‖ ≤ ((univ \ S).card / univ.card) · (2ρ)`.

This is the radius form used when the honest cluster and the Byzantine
candidates are each described by a ball around a common center. -/
theorem mean_bias_of_ball (g : α → E) (S : Finset α) (c : E) (ρ : ℝ)
    (hball : ∀ i, ‖g i - c‖ ≤ ρ)
    (hS : 0 < S.card) (hT : 0 < (Finset.univ \ S).card) :
    ‖mean g S - mean g Finset.univ‖ ≤
      (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) * (2 * ρ) := by
  have hn : ((Finset.univ : Finset α).card : ℝ) ≠ 0 := by
    exact_mod_cast (Nat.ne_of_gt
      (lt_of_lt_of_le hS (Finset.card_le_card (Finset.subset_univ S))))
  have hnpos : (0 : ℝ) < ((Finset.univ : Finset α).card : ℝ) := by
    exact_mod_cast (lt_of_lt_of_le hS (Finset.card_le_card (Finset.subset_univ S)))
  have hc : 0 ≤ (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) :=
    div_nonneg (Nat.cast_nonneg _) (le_of_lt hnpos)
  calc ‖mean g S - mean g Finset.univ‖
      = ‖(((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) •
          (mean g S - mean g (Finset.univ \ S))‖ := by
          rw [mean_sub_mean_univ g S hn]
    _ = (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) *
          ‖mean g S - mean g (Finset.univ \ S)‖ := by
          rw [norm_smul, Real.norm_eq_abs, abs_of_nonneg hc]
    _ ≤ (((Finset.univ \ S).card : ℝ) / ((Finset.univ : Finset α).card : ℝ)) * (2 * ρ) :=
          mul_le_mul_of_nonneg_left
            (norm_mean_sub_mean_le_ball g S (Finset.univ \ S) c ρ hball
                          (Finset.card_pos.mp hS) (Finset.card_pos.mp hT)) hc

end BiasBounds

section Runtime

variable {n : ℕ}

/-- **Instantiated Multi-Krum β (diameter form).**  With `n` candidates, `f`
Byzantine candidates, the runtime neighbour count `k = n − f − 2`, an explicit
selected subset `S` of that cardinality, and an explicit diameter bound `R` on
all pairwise candidate gradients, the realized Multi-Krum aggregate bias is at
most

`β = ((f+2)/n) · R = betaDiameter n f R`.

This holds for *every* such `S`, so it holds a priori for the subset the real
Multi-Krum rule returns, with no assumption on how that subset is chosen.  It
does not assume the selection is honest, nor that the aggregate is
unbiased, nor any bound on the selection statistic. -/
theorem mkAggregate_bias_of_diameter (g : Fin n → E) (S : Finset (Fin n)) (R : ℝ) (f : ℕ)
    (hguard : n > 2 * f + 2) (hS : S.card = n - f - 2)
    (hR : ∀ i j : Fin n, ‖g i - g j‖ ≤ R) :
    ‖mkAggregate g S - mkAggregate g Finset.univ‖ ≤ betaDiameter n f R := by
  have hScard : 0 < S.card := by
    rw [hS]
    omega
  have hSlt : S.card < n := by
    rw [hS]
    omega
  have hTcard : 0 < (Finset.univ \ S).card := by
    rw [card_sdiff_univ S, Finset.card_univ, Fintype.card_fin]
    exact Nat.sub_pos_of_lt hSlt
  have hbias := mean_bias_of_diameter (g := g) S R hR hScard hTcard
  have hpref : (((Finset.univ \ S).card : ℝ) / (n : ℝ))
      = ((f + 2 : ℕ) : ℝ) / (n : ℝ) := by
    have hcard_nat : (Finset.univ \ S).card = f + 2 := by
      rw [card_sdiff_univ S, Finset.card_univ, Fintype.card_fin, hS]
      omega
    rw [hcard_nat]
  have hbias' : ‖mean g S - mean g Finset.univ‖ ≤ betaDiameter n f R := by
    simpa [betaDiameter, hpref] using hbias
  simpa [mean_eq_mkAggregate] using hbias'

/-- **Instantiated Multi-Krum β (ball form).**  Same setting, but the candidate
gradients are bounded by a common ball radius `ρ` about `c` instead of a
diameter `R`: the realized bias is at most
`β = 2 · ((f+2)/n) · ρ = betaRadius n f ρ`. -/
theorem mkAggregate_bias_of_ball (g : Fin n → E) (S : Finset (Fin n)) (c : E) (ρ : ℝ) (f : ℕ)
    (hguard : n > 2 * f + 2) (hS : S.card = n - f - 2)
    (hball : ∀ i : Fin n, ‖g i - c‖ ≤ ρ) :
    ‖mkAggregate g S - mkAggregate g Finset.univ‖ ≤ betaRadius n f ρ := by
  have hScard : 0 < S.card := by
    rw [hS]
    omega
  have hSlt : S.card < n := by
    rw [hS]
    omega
  have hTcard : 0 < (Finset.univ \ S).card := by
    rw [card_sdiff_univ S, Finset.card_univ, Fintype.card_fin]
    exact Nat.sub_pos_of_lt hSlt
  have hbias := mean_bias_of_ball (g := g) S c ρ hball hScard hTcard
  have hpref : (((Finset.univ \ S).card : ℝ) / (n : ℝ))
      = ((f + 2 : ℕ) : ℝ) / (n : ℝ) := by
    have hcard_nat : (Finset.univ \ S).card = f + 2 := by
      rw [card_sdiff_univ S, Finset.card_univ, Fintype.card_fin, hS]
      omega
    rw [hcard_nat]
  have huniv : ((Finset.univ : Finset (Fin n)).card : ℝ) = (n : ℝ) := by
    rw [Finset.card_univ, Fintype.card_fin]
  rw [huniv] at hbias
  have hbias' : ‖mean g S - mean g Finset.univ‖ ≤ betaRadius n f ρ := by
    have hstep : (((Finset.univ \ S).card : ℝ) / (n : ℝ)) * (2 * ρ) ≤ betaRadius n f ρ := by
      rw [hpref]
      have heq : ((f + 2 : ℕ) : ℝ) / (n : ℝ) * (2 * ρ) = betaRadius n f ρ := by
        simp [betaRadius]
        ring
      rw [heq]
    exact hbias.trans hstep
  simpa [mean_eq_mkAggregate] using hbias'


/-- **Separation alone does not bound the bias (machine-checked obstruction).**

The Krum separation hypotheses are *lower* bounds on honest–Byzantine
distance, so they cannot bound a bias that depends on how far the Byzantine
candidate actually sits.  In the concrete five-candidate model `n = 5`,
`f = 1`, honest set `H = univ \ {4}` collapsed at `0`, Byzantine candidate `4`
at `t`, selected set `S = {0,1}` (the runtime's neighbour count
`k = n - f - 2 = 2`), and separation margin `D = 1`, every separation, cluster,
guard and margin hypothesis of `KrumSelection.lean` holds for every `t`, yet
the realized aggregate bias is exactly `t / 5`.  Hence no bound depending only
on `D` (or on the separation margin) can exist: for every `M` there is such a
configuration whose bias exceeds `M`.  This is the finite instance behind the
obstruction recorded in `docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`. -/
theorem separation_does_not_bound_bias (M : ℝ) :
    ∃ (t : ℝ) (g : Fin 5 → ℝ) (S : Finset (Fin 5)),
      M < t / 5 ∧
      S.card = 5 - 1 - 2 ∧
      ((Finset.univ : Finset (Fin 5)).erase 4).card = 4 ∧
      (((Finset.univ : Finset (Fin 5)).erase 4) ∪ ({4} : Finset (Fin 5))) = Finset.univ ∧
      (∀ i ∈ ((Finset.univ : Finset (Fin 5)).erase 4), ∀ j ∈ ((Finset.univ : Finset (Fin 5)).erase 4),
        distSq g i j ≤ 4 * (0 : ℝ) ^ 2) ∧
      (((5 - 1 - 2 : ℕ) : ℝ) * (4 * (0 : ℝ) ^ 2) <
        ((5 - 2 * 1 - 1 : ℕ) : ℝ) * (1 : ℝ) ^ 2) ∧
      (∀ i ∈ ((Finset.univ : Finset (Fin 5)).erase 4), ∀ j ∈ ({4} : Finset (Fin 5)),
        (1 : ℝ) ^ 2 ≤ distSq g i j) ∧
      M < ‖mkAggregate g S - mkAggregate g Finset.univ‖ := by
  let t : ℝ := max (5 * M) 0 + 5
  let g : Fin 5 → ℝ := fun i => if i = 4 then t else 0
  let S : Finset (Fin 5) := {0, 1}
  refine ⟨t, g, S, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_⟩
  · rw [lt_div_iff₀ (by norm_num : (0 : ℝ) < 5)]
    dsimp [t]
    nlinarith [le_max_left (5 * M) 0]
  · simp [S]
  · simp
  · ext x; fin_cases x <;> simp
  · intro i hi j hj
    simp only [Finset.mem_erase, Finset.mem_univ] at hi hj
    simp [g, distSq, hi, hj]
  · norm_num
  · intro i hi j hj
    simp only [Finset.mem_erase, Finset.mem_univ] at hi
    simp only [Finset.mem_singleton] at hj
    subst hj
    have hdist : distSq g i 4 = t ^ 2 := by simp [g, distSq, hi]
    rw [hdist]
    have ht1 : 1 < t := by dsimp [t]; nlinarith [le_max_right (5 * M) 0]
    nlinarith [sq_nonneg (t - 1), ht1]
  · have hSsum : ∑ i ∈ S, g i = 0 := by
      simp [S, g]
    have huniv : ∑ i : Fin 5, g i = t := by
      have hsplit : ∑ i : Fin 5, g i =
          ∑ i ∈ ({4} : Finset (Fin 5)), g i +
            ∑ i ∈ (Finset.univ : Finset (Fin 5)) \ {4}, g i := by
        rw [← Finset.sum_sdiff (by simp : ({4} : Finset (Fin 5)) ⊆ Finset.univ)]
        exact add_comm _ _
      rw [hsplit]
      have h1 : ∑ i ∈ ({4} : Finset (Fin 5)), g i = t := by simp [g]
      have h2 : ∑ i ∈ (Finset.univ : Finset (Fin 5)) \ {4}, g i = 0 := by
        apply Finset.sum_eq_zero
        intro i hi
        simp only [Finset.mem_sdiff, Finset.mem_univ, true_and, Finset.mem_singleton] at hi
        simp [g, hi]
      rw [h1, h2]
      simp
    have hSagg : mkAggregate g S = 0 := by simp [mkAggregate, hSsum]
    have hunivagg : mkAggregate g Finset.univ = (5 : ℝ)⁻¹ • t := by
      simp [mkAggregate, huniv]
    rw [hSagg, hunivagg]
    have htpos : 0 < t := by dsimp [t]; positivity
    have hnorm : ‖(0 : ℝ) - (5 : ℝ)⁻¹ • t‖ = (5 : ℝ)⁻¹ * t := by
      rw [show (0 : ℝ) - (5 : ℝ)⁻¹ • t = -((5 : ℝ)⁻¹ • t) by abel, norm_neg, norm_smul]
      rw [Real.norm_eq_abs, Real.norm_eq_abs,
        abs_of_pos (by positivity : (0 : ℝ) < (5 : ℝ)⁻¹), abs_of_pos htpos]
    rw [hnorm]
    have ht' : (5 : ℝ)⁻¹ * t = t / 5 := by ring
    rw [ht']
    rw [lt_div_iff₀ (by norm_num : (0 : ℝ) < 5)]
    dsimp [t]
    nlinarith [le_max_left (5 * M) 0]

end Runtime

end LeanFormalization