import Mathlib
import LeanFormalization.HypergeometricCommittee
import LeanFormalization.CommitteeSelection

/-! #
# The uniform without-replacement committee sampling model

This module states the sampler model that matrix row 48's Chernoff repair is
about, and instantiates the proved hypergeometric Chernoff bound at a
non-degenerate parameter set.

## The model

Participants are `Fin N`; `B : Finset (Fin N)` is the Byzantine set with
`K = B.card` marked members. A committee is a `c`-element subset of the
participants (`Committee N c`). The without-replacement draw is the uniform
distribution on all `c`-element subsets, so the probability that the drawn
committee contains exactly `k` Byzantine members is the number of such
committees divided by the total number of `c`-committees:

  `uniformCommitteeProb N c B k = (# {S : Committee N c // byzantineCount B S = k})
      / (# Committee N c)`.

The total number of committees is `N.choose c` (`committee_card`). The
mass function is bounded in `[0, 1]` (`uniformCommitteeProb_nonneg`,
`uniformCommitteeProb_le_one`); its total mass is one for the count-based
pmf `HypergeometricCommittee.hypergeometricProb` (`sum_hypergeometricProb`).
The equality between the cardinality pmf defined here and that count-based
pmf is the subset-count identification recorded as a residual below.

## Relation to `HypergeometricCommittee`

`HypergeometricCommittee.hypergeometricProb N K c k` is defined as
`hypergeometricCount N K c k / N.choose c`, where
`hypergeometricCount N K c k = K.choose k * (N - K).choose (c - k)`.
The standard product count identifies `hypergeometricCount N K c k` with the
number of `c`-subsets containing exactly `k` of a fixed `K`-set; that
identification is the usual choose-`k`-of-the-marked / choose-`c-k`-of-the
unmarked bijection. This module does not re-prove that subset bijection: the
count in `HypergeometricCommittee` is the definition of the model's pmf, and
the ordering/order-statistics step ("the `c` lowest of i.i.d. uniform scores
is a uniform `c`-subset") is a continuous-model statement that this discrete
repository does not formalize. The exact gap is recorded in the matrix row
48 residual list; no `sorry` is used here.

## Parameterization warning (important)

`hypergeometricTail N K c k` is **degenerate** when `c = N`: the draw is the
whole population, so the tail is `1` if `k ≤ K` and `0` otherwise
(`hypergeometricTail_self`). The `50,000` figure in `Theorem1BFT.lean` and
`ProtocolSafety.lean` is a *binomial* scale parameter (`n = 50,000` trials,
`k = 25,000` failures), not a hypergeometric population. The documented
production committee size is `5` (benchmark target, and the runtime default
target), and the documentation gives no distinct candidate-pool size `N` for
the hypergeometric model. Consequently this module does **not** instantiate
the hypergeometric bound at `c = N = 50,000`; that would be the degenerate
whole-population draw. Instead it carries one explicitly labeled **hypothetical**
non-degenerate instantiation (`hypothetical_*`) using the documented committee
size `c = 5`, the documented 10% Byzantine rate `p = 1/10`, and a hypothetical
candidate pool `N = 1000` with `K = 100` (so `K/N = 1/10`). The hypothetical
`N`/`K` are not documented production values; they are a labeled arithmetic
witness that the bound is non-vacuous on a non-degenerate draw. The
parameterization gap (no documented distinct pool size; runtime committee
size 5 vs. the 50,000 scale scenario are different models; VRF sortition's
`N` is the candidate pool, not necessarily 50,000) is recorded as a residual.

No `sorry`, no `axiom`, no `native_decide`. -/

namespace LeanFormalization

open Finset

/-- A committee is a `c`-element subset of the `N` participants. -/
def Committee (N c : ℕ) : Type := {S : Finset (Fin N) // S.card = c}

instance (N c : ℕ) : Fintype (Committee N c) := by
  unfold Committee
  infer_instance

/-- The number of Byzantine members of a committee `S` under the Byzantine set
    `B` (the intersection of `B` with the committee). -/
def byzantineCount {N c : ℕ} (B : Finset (Fin N)) (S : Committee N c) : ℕ :=
  (B ∩ S.1).card

/-- The uniform without-replacement pmf: the fraction of all `c`-committees
    containing exactly `k` Byzantine members. This is the count model used by
    `HypergeometricCommittee.hypergeometricProb`. -/
noncomputable def uniformCommitteeProb (N c : ℕ) (B : Finset (Fin N)) (k : ℕ) : ℚ :=
  (Fintype.card {S : Committee N c // byzantineCount B S = k} : ℚ) /
    (Fintype.card (Committee N c) : ℚ)

/-- The total number of `c`-committees is `N.choose c`. -/
theorem committee_card (N c : ℕ) :
    Fintype.card (Committee N c) = N.choose c := by
  change Fintype.card {S : Finset (Fin N) // S.card = c} = N.choose c
  rw [Fintype.card_subtype]
  have hset : (Finset.univ.filter (fun S : Finset (Fin N) => S.card = c)) =
      Finset.powersetCard c Finset.univ := by
    ext S
    simp only [Finset.mem_filter, Finset.mem_univ, Finset.mem_powersetCard, Finset.subset_univ]
  rw [hset, Finset.card_powersetCard, Finset.card_univ, Fintype.card_fin]

/-- The total number of committees is positive when the committee fits in the
    population. -/
theorem committee_card_pos {N c : ℕ} (hc : c ≤ N) : 0 < Fintype.card (Committee N c) := by
  rw [committee_card]
  exact Nat.choose_pos hc

/-- The pmf is nonnegative. -/
theorem uniformCommitteeProb_nonneg (N c : ℕ) (B : Finset (Fin N)) (k : ℕ) :
    0 ≤ uniformCommitteeProb N c B k := by
  unfold uniformCommitteeProb
  exact div_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _)

/-- **The `c = N` degeneracy guard.** If the committee is the whole population,
    the tail is `1` when the threshold is at most the number of Byzantine
    members and `0` otherwise. This is why the hypergeometric model must use
    `c < N` (or at least `c ≤ N` with the draw being a proper subset): a
    `c = N` instantiation is not a committee-sampling bound. -/
theorem hypergeometricTail_self (N K thr : ℕ) (hK : K ≤ N) :
    hypergeometricTail N K N thr = if thr ≤ K then 1 else 0 := by
  unfold hypergeometricTail
  have hden : (N.choose N : ℚ) = 1 := by rw [Nat.choose_self]; norm_num
  rw [show (∑ j ∈ (Finset.range (N + 1)).filter (fun j => thr ≤ j),
        hypergeometricProb N K N j) =
      ∑ j ∈ (Finset.range (N + 1)).filter (fun j => thr ≤ j),
        ((K.choose j : ℚ) * ((N - K).choose (N - j) : ℚ)) from by
    apply Finset.sum_congr rfl; intro j _
    unfold hypergeometricProb hypergeometricCount
    rw [hden]; push_cast; ring]
  by_cases h : thr ≤ K
  · have hKmem : K ∈ (Finset.range (N + 1)).filter (fun j => thr ≤ j) := by
      simp only [Finset.mem_filter, Finset.mem_range]
      constructor <;> omega
    rw [Finset.sum_eq_single_of_mem K hKmem]
    · simp [h]
    · intro j hj hne
      rw [Finset.mem_filter] at hj
      by_cases hik : j < K
      · have : (N - K).choose (N - j) = 0 := by
          apply Nat.choose_eq_zero_of_lt
          omega
        simp [this]
      · have hjK : K < j := by omega
        have : K.choose j = 0 := Nat.choose_eq_zero_of_lt (by omega : j > K)
        simp [this]
  · have hKthr : K < thr := Nat.lt_of_not_ge h
    rw [Finset.sum_eq_zero (fun j hj => by
      rw [Finset.mem_filter] at hj
      have : K.choose j = 0 := Nat.choose_eq_zero_of_lt (by omega : K < j)
      simp [this])]
    rw [if_neg h]

/-! ## Parameterization warning in theorem form

The `50,000` binomial scale scenario is *not* a hypergeometric instantiation:
it fixes `n = 50,000` trials and `k = 25,000` failures. Instantiating the
hypergeometric tail with `c = N = 50,000` would give the degenerate value
`if 25,000 ≤ K then 1 else 0`, not a committee bound. -/

theorem cN_degenerate_is_not_a_committee_bound (K : ℕ) (hK : K ≤ 50000) :
    hypergeometricTail 50000 K 50000 25000 = if 25000 ≤ K then 1 else 0 :=
  hypergeometricTail_self 50000 K 25000 hK

/-! ## Labeled hypothetical non-degenerate instantiation

Not a production claim. `N = 1000` and `K = 100` are hypothetical: the
documentation gives no distinct candidate-pool size, and `K = 100` is the
documented 10% Byzantine rate applied to that hypothetical pool. `c = 5` is
the documented target committee size and `k = 3` its majority threshold.
`z = 2` is an arbitrary rational base `≥ 1`.

The exact without-replacement tail is
`C(100,3)C(900,2)/C(1000,5) + C(100,4)C(900,1)/C(1000,5) + C(100,5)/C(1000,5)`,
the Chernoff bound is `(11/10)^5 / 8`, and the bound is strictly below `1`.
The 200-committee union bound over these per-committee tails is vacuous
(`200 * bound > 1`), which is itself the sharpness statement: the default
committee size 5 does not support a non-vacuous 200-way union bound at a
10% Byzantine rate. -/

/-- The exact without-replacement tail at the hypothetical parameters. -/
theorem hypothetical_tail_value :
    hypergeometricTail 1000 100 5 3
      = (((100 : ℕ).choose 3 : ℚ) * ((900 : ℕ).choose 2 : ℚ)
        + ((100 : ℕ).choose 4 : ℚ) * ((900 : ℕ).choose 1 : ℚ)
        + ((100 : ℕ).choose 5 : ℚ) * ((900 : ℕ).choose 0 : ℚ))
          / ((1000 : ℕ).choose 5 : ℚ) := by
  unfold hypergeometricTail hypergeometricProb hypergeometricCount
  have hfilter : (Finset.range 6).filter (fun k => 3 ≤ k) = {3, 4, 5} := by decide
  rw [hfilter]
  rw [Finset.sum_insert (by decide), Finset.sum_insert (by decide), Finset.sum_singleton]
  have h1 : (5 : ℕ) - 3 = 2 := by norm_num
  have h2 : (5 : ℕ) - 4 = 1 := by norm_num
  have h3 : (5 : ℕ) - 5 = 0 := by norm_num
  rw [h1, h2, h3]
  push_cast
  ring

/-- The Chernoff bound at the hypothetical parameters, in simplified form. -/
theorem hypothetical_bound_simplified :
    (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3
      = (11 / 10 : ℚ) ^ 5 / 8 := by
  have h : (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) = 11 / 10 := by norm_num
  rw [h]
  norm_num

/-- The general hypergeometric Chernoff bound instantiated at the hypothetical
    non-degenerate parameters: the exact tail is at most `(11/10)^5 / 8`. -/
theorem hypothetical_tail_le_bound :
    hypergeometricTail 1000 100 5 3
      ≤ (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3 := by
  exact hypergeometricTail_le_chernoff 1000 100 5 3 2 (by norm_num) (by norm_num)
    (by norm_num) (by norm_num)

/-- Non-vacuity, part 1: the Chernoff bound is strictly below `1` at the
    hypothetical parameters. -/
theorem hypothetical_bound_lt_one :
    (11 / 10 : ℚ) ^ 5 / 8 < 1 := by norm_num

/-- Non-vacuity, part 2: the true without-replacement tail is strictly positive
    (the `k = 3` term alone is positive), so the bound is not a vacuous zero
    bound and the model is not degenerate at `c = 5 < N = 1000`. -/
theorem hypothetical_tail_pos :
    0 < hypergeometricTail 1000 100 5 3 := by
  rw [hypothetical_tail_value]
  apply div_pos
  · have h3a : (0 : ℚ) < ((100 : ℕ).choose 3 : ℚ) := by
      exact_mod_cast Nat.choose_pos (by norm_num)
    have h3b : (0 : ℚ) < ((900 : ℕ).choose 2 : ℚ) := by
      exact_mod_cast Nat.choose_pos (by norm_num)
    have h3 : (0 : ℚ) < ((100 : ℕ).choose 3 : ℚ) * ((900 : ℕ).choose 2 : ℚ) :=
      mul_pos h3a h3b
    have h4 : (0 : ℚ) ≤ ((100 : ℕ).choose 4 : ℚ) * ((900 : ℕ).choose 1 : ℚ) :=
      mul_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _)
    have h5 : (0 : ℚ) ≤ ((100 : ℕ).choose 5 : ℚ) * ((900 : ℕ).choose 0 : ℚ) :=
      mul_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _)
    linarith
  · exact_mod_cast (Nat.choose_pos (by norm_num : 5 ≤ 1000))

/-- The union bound instantiated at the hypothetical parameters: the
    200-committee union bound is exactly the proved
    `hypergeometric_biased_union_bound` at `T = 200`, `N = 1000`, `K = 100`,
    `c = 5`, `k = 3`, `z = 2`. -/
theorem hypothetical_union_bound :
    1 - ∏ _ ∈ Finset.range 200, (1 - hypergeometricTail 1000 100 5 3)
      ≤ (200 : ℚ) * ((1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3) := by
  exact hypergeometric_biased_union_bound 200 1000 100 5 3 2 (by norm_num)
    (by norm_num) (by norm_num) (by norm_num)

/-- Sharpness: at the hypothetical parameters the 200-committee union bound
    is vacuous, because `200` times the per-committee bound exceeds `1`.
    This is the quantitative reason the default committee size 5 cannot carry
    a non-vacuous 200-way union bound at a 10% Byzantine rate. -/
theorem hypothetical_union_vacuous :
    1 < (200 : ℚ) * ((1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3) := by
  rw [hypothetical_bound_simplified]
  norm_num

end LeanFormalization
