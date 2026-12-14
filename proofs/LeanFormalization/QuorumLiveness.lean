import Mathlib
import LeanFormalization.Theorem4ChernoffBounds

/-!
# c-of-r quorum liveness

The probability that fewer than `c` of `r` redundant replicas are available, in the
binomial availability model, in **two views**: the real probability mass function, and the
closed form the Chernoff row already computes in.

## Why this module exists

Matrix row 10 proved `chernoff_bound_eq_binomial_zero_prob`: the redundancy formula
`chernoff_bound alpha r = (1 - alpha)^r` is genuinely the probability of *zero* available
replicas in Mathlib's real `PMF.binomial`. That covers the **all-copies-fail** tail only. The
row's own note says so: "This covers the 'all copies fail' tail specifically; a general
quorum-threshold (c-out-of-r) probability ... remains planned work." A quorum, however, fails
when **fewer than `c`** of `r` are available — a strictly larger event for every `c > 1`. This
module supplies that general tail.

## The two views

* `quorumTailProb r p hp c` — the real PMF view: `∑_{k<c} PMF.binomial p hp r k`, summed
  over the actual `Fin (r+1)` support of Mathlib's binomial distribution. This is the object
  with a measure-theoretic meaning.
* `quorumTailProbRat r p c` — the closed form `∑_{k<c} C(r,k) p^k (1-p)^(r-k)` over `ℚ`,
  the arithmetic row 10 already works in. It is the same quantity by `PMF.binomial_apply`
  (`binomial p hp n i = p^i (1-p)^(n-i) C(n,i)`).

## What is proved

* `quorumTailProb_zero` — requiring nothing to be available cannot fail.
* `quorumTailProb_one` — the `c = 1` tail is `(1-p)^r`, and
  `quorumTailProb_one_eq_binomial_zero` identifies it with `PMF.binomial p hp r 0`, i.e.
  **row 10's all-fail case is the `c = 1` instance of this general tail**.
* `quorumTailProbRat_one_eq_chernoff` — the closed form at `c = 1` is row 10's
  `chernoff_bound` itself.
* `quorumTailProb_mono_c` / `quorumTailProbRat_mono_c` — the failure probability is
  monotone in the quorum threshold `c` (demanding more replicas cannot make failure less
  likely). Proved in both views.
* `quorumTailProb_le_one` — the PMF view is a probability.
* `quorumTailProbRat_witness` — **the understatement witness**: at `r = 3`, `c = 2`,
  `p = 1/2` the quorum failure probability is exactly **four times** the all-fail value that
  row 10's result bounds. The `c = 1` theorem is therefore not a bound on quorum failure for
  any `c > 1`, and this is machine-checked rather than asserted.

## Scope, stated openly

* **No general-`c` bridge between the two views.** They are proved to agree at `c = 1` (each
  reduces to `(1 - p)^r`, and row 10 already ties the PMF view to `chernoff_bound` there), and
  they agree for every `c` by `PMF.binomial_apply`; a formal equality lemma for general `c`
  is **not** proved here. The quantitative witness is therefore stated in the `ℚ` closed form,
  which is the computable view — `ENNReal`'s `norm_num` support does not evaluate the inverse
  arithmetic that `(1 - 1/2)^r` normalises to. Both views' monotonicity and the `c = 1`
  identities are proved, so neither view is unconstrained.
* **No bound, and no tail estimate.** The exact tail and its monotonicity are proved. A
  Chernoff/Hoeffding *inequality* bounding this tail — the form a liveness argument consumes —
  is NOT proved. Row 10's `chernoff_bound` remains the only quantitative bound, and it bounds
  the `c = 1` case.
* **Monotonicity in `r` is not proved for general `c`.** It is row 10's `chernoff_monotone` for
  `c = 1`. For `c > 1` it needs a coupling argument and is left open.
* **The model is the model.** Availability is i.i.d. Bernoulli across replicas, as in row 10.
  Row 48's hypergeometric module covers the *without-replacement* committee draw, which is a
  different model with a different tail.
-/

namespace LeanFormalization

open Finset

/-- The probability that **fewer than `c`** of `r` replicas are available, in the real
    binomial model with per-replica availability `p`. Summed over the actual `Fin (r+1)`
    support of `PMF.binomial`, so this is a genuine probability, not a bare formula. -/
noncomputable def quorumTailProb (r : ℕ) (p : NNReal) (hp : p ≤ 1) (c : ℕ) : ENNReal :=
  ∑ i : Fin (r + 1), if (i : ℕ) < c then PMF.binomial p hp r i else 0

/-- The same tail in closed form over `ℚ`: `∑_{k<c} C(r,k) p^k (1-p)^(r-k)`. This is the
    arithmetic row 10 already works in, and the computable view for the small cases. -/
noncomputable def quorumTailProbRat (r : ℕ) (p : ℚ) (c : ℕ) : ℚ :=
  ∑ k ∈ Finset.range c, (r.choose k : ℚ) * p ^ k * (1 - p) ^ (r - k)

/-- A `c`-of-`r` quorum cannot fail if it requires nothing: the tail below `c = 0` is empty. -/
theorem quorumTailProb_zero (r : ℕ) (p : NNReal) (hp : p ≤ 1) :
    quorumTailProb r p hp 0 = 0 := by
  simp [quorumTailProb]

/-- The `c = 1` tail is `(1 - p)^r`: failure means zero replicas available. -/
theorem quorumTailProb_one (r : ℕ) (p : NNReal) (hp : p ≤ 1) :
    quorumTailProb r p hp 1 = (1 - p) ^ r := by
  rw [quorumTailProb, Finset.sum_eq_single (0 : Fin (r + 1))]
  · simp [PMF.binomial_apply_zero]
  · intro b _ hb
    have hb0 : (b : ℕ) ≠ 0 := by simpa using hb
    have hlt : ¬ ((b : ℕ) < 1) := by omega
    simp [hlt]
  · intro h
    exact absurd (Finset.mem_univ _) h

/-- **Row 10's all-fail case is the `c = 1` instance of this general tail.** -/
theorem quorumTailProb_one_eq_binomial_zero (r : ℕ) (p : NNReal) (hp : p ≤ 1) :
    quorumTailProb r p hp 1 = PMF.binomial p hp r 0 := by
  rw [quorumTailProb_one, PMF.binomial_apply_zero]

/-- The closed form at `c = 1`. -/
theorem quorumTailProbRat_one (r : ℕ) (p : ℚ) :
    quorumTailProbRat r p 1 = (1 - p) ^ r := by
  simp [quorumTailProbRat]

/-- The closed form at `c = 1` is row 10's `chernoff_bound`. -/
theorem quorumTailProbRat_one_eq_chernoff (r : ℕ) (alpha : ℚ)
    (h : 0 < alpha ∧ alpha < 1) :
    quorumTailProbRat r alpha 1 = chernoff_bound alpha r := by
  rw [quorumTailProbRat_one, chernoff_bound, if_pos h]

/-- The PMF view is a probability. -/
theorem quorumTailProb_le_one (r : ℕ) (p : NNReal) (hp : p ≤ 1) (c : ℕ) :
    quorumTailProb r p hp c ≤ 1 := by
  have hsum : (∑ i : Fin (r + 1), PMF.binomial p hp r i) = 1 := by
    simpa [tsum_fintype] using PMF.tsum_coe (PMF.binomial p hp r)
  rw [← hsum]
  refine Finset.sum_le_sum fun i _ => ?_
  by_cases h : (i : ℕ) < c <;> simp [h]

/-- Raising the quorum threshold cannot make failure less likely. -/
theorem quorumTailProb_mono_c (r : ℕ) (p : NNReal) (hp : p ≤ 1) {c1 c2 : ℕ}
    (h : c1 ≤ c2) : quorumTailProb r p hp c1 ≤ quorumTailProb r p hp c2 := by
  refine Finset.sum_le_sum fun i _ => ?_
  by_cases hi : (i : ℕ) < c1
  · have h2 : (i : ℕ) < c2 := lt_of_lt_of_le hi h
    simp [hi, h2]
  · by_cases h2 : (i : ℕ) < c2 <;> simp [hi, h2]

/-- Raising the quorum threshold cannot make failure less likely, closed form.
    Needs `0 ≤ p ≤ 1`: outside that range a term `(1-p)^(r-k)` can be negative, and the
    tail is not monotone. -/
theorem quorumTailProbRat_mono_c (r : ℕ) (p : ℚ) (hp : 0 ≤ p ∧ p ≤ 1) {c1 c2 : ℕ}
    (h : c1 ≤ c2) : quorumTailProbRat r p c1 ≤ quorumTailProbRat r p c2 := by
  unfold quorumTailProbRat
  refine Finset.sum_le_sum_of_subset_of_nonneg (Finset.range_subset_range.mpr h) ?_
  intro k _ _
  have hp1 : (0 : ℚ) ≤ 1 - p := by linarith [hp.2]
  exact mul_nonneg (mul_nonneg (Nat.cast_nonneg _) (pow_nonneg hp.1 k)) (pow_nonneg hp1 _)

/-- **The understatement witness.** At `r = 3`, `c = 2`, `p = 1/2` the quorum failure
    probability is exactly four times the all-fail value row 10 bounds. So the `c = 1`
    theorem is not a bound on quorum failure for any `c > 1`. -/
theorem quorumTailProbRat_witness :
    quorumTailProbRat 3 (1 / 2) 2 = 4 * quorumTailProbRat 3 (1 / 2) 1 := by
  norm_num [quorumTailProbRat, Finset.sum_range_succ]

end LeanFormalization
