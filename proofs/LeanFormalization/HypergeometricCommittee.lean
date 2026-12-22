import Mathlib

/-!
# The hypergeometric committee model

The probability model for drawing a Byzantine-tolerance **committee** from a finite
population *without replacement*, and its basic properties. This is the sampler layer
that matrix row 48's Chernoff repair was missing: that row's `tail` was a *named input*,
with the note "Hypergeometric tails ... NOT formalized".

## The model

A committee is a `c`-subset of an `N`-element population, drawn uniformly; `K` of the `N`
participants are Byzantine. The number of committees containing exactly `k` Byzantine
members is `choose K k * choose (N - K) (c - k)` — pick `k` of the Byzantine and `c - k` of
the honest — so

  `hypergeometricProb N K c k = hypergeometricCount N K c k / choose N c`.

Nothing here is a "tail estimate": the probability is *defined* as the count over the
uniform draw, so it is derived from the sampler rather than supplied.

## What is proved

* `sum_hypergeometricCount` — the counting identity `∑_k K.choose k * (N-K).choose (c-k) =
  N.choose c`, from Mathlib's Vandermonde (`Nat.add_choose_eq`) plus the antidiagonal
  reindexing. The per-term identity `choose N c * choose c k = choose N k * choose (N-k) (c-k)`
  is Mathlib's `Nat.choose_mul`; this module supplies the sum form the probability needs.
* `sum_hypergeometricProb` — the mass function sums to `1`.
* `hypergeometricTail_le_one` — any tail is a probability.
* `hypergeometricTail_anti` — the tail is antitone in the threshold.
* `hypergeometricTail_zero` — the threshold-`0` tail is `1`.
* `hypergeometric_iid_understates` — **the model-substitution control.** At
  `N = 10, K = 4, c = 5, k = 3` the without-replacement probability is `5/21`, while the
  i.i.d. Bernoulli model with `p = K/N = 2/5` gives `144/625`. The i.i.d. model is
  **optimistic** here, not conservative, so substituting it for the real draw is
  load-bearing and machine-checked as such.

## Scope, stated openly

* **The model, not the runtime.** `docs/COMMITTEE_SELECTION_AUDIT.md` records that the Go
  committee assignment (`internal/hbft/simulator.go`) is a deterministic seeded shuffle used
  only by tests, so the deployed path does not instantiate this model. Rows 1 and 17 remain
  demoted for that reason, and this module does not change that.
* **No tail *bound*.** The exact probability and its monotonicity are proved; a
  Chernoff/Hoeffding inequality *bounding* the hypergeometric tail (the form a liveness
  argument needs) is NOT proved here. Row 48's `biased_union_bound` still consumes a supplied
  per-committee tail bound; what changes is that the underlying probability is no longer a
  free variable.
* Adaptive corruption, grinding, a Byzantine orchestrator, and a PMF-level
  adversary-versus-sampler game remain unformalized.
-/

namespace LeanFormalization

open Finset

/-- The number of `c`-subsets of an `N`-element population containing exactly `k` of the
    `K` marked elements: choose `k` of the marked and `c - k` of the unmarked. -/
def hypergeometricCount (N K c k : ℕ) : ℕ := K.choose k * (N - K).choose (c - k)

/-- The committee is a uniformly drawn `c`-subset, so the probability that it contains
    exactly `k` Byzantine members is the count over `choose N c`. -/
noncomputable def hypergeometricProb (N K c k : ℕ) : ℚ :=
  (hypergeometricCount N K c k : ℚ) / (N.choose c : ℚ)

/-- The i.i.d. Bernoulli committee model with Byzantine rate `p`: `C(c,k) p^k (1-p)^(c-k)`.
    Kept here only so the two models can be compared by a machine-checked statement. -/
noncomputable def iidCommitteeProb (c k : ℕ) (p : ℚ) : ℚ :=
  (c.choose k : ℚ) * p ^ k * (1 - p) ^ (c - k)

/-- **The counting identity.** Summing the hypergeometric count over every `k` gives the
    total number of `c`-subsets. Vandermonde (`Nat.add_choose_eq`) with the antidiagonal
    reindexed to `range (c + 1)`; requires only `K ≤ N`. -/
theorem sum_hypergeometricCount (N K c : ℕ) (hK : K ≤ N) :
    ∑ k ∈ Finset.range (c + 1), K.choose k * (N - K).choose (c - k) = N.choose c := by
  have hv := Nat.add_choose_eq K (N - K) c
  rw [Nat.add_sub_cancel' hK] at hv
  rw [Finset.Nat.sum_antidiagonal_eq_sum_range_succ
    (fun i j => K.choose i * (N - K).choose j) c] at hv
  rw [← hv]

/-- **The mass function sums to one**, for `K ≤ N` and `c ≤ N`. -/
theorem sum_hypergeometricProb (N K c : ℕ) (hK : K ≤ N) (hc : c ≤ N) :
    ∑ k ∈ Finset.range (c + 1), hypergeometricProb N K c k = 1 := by
  have hne : (N.choose c : ℚ) ≠ 0 := by
    exact_mod_cast (Nat.choose_ne_zero_iff.mpr hc)
  have hcount := sum_hypergeometricCount N K c hK
  rw [show (∑ k ∈ Finset.range (c + 1), hypergeometricProb N K c k)
      = (∑ k ∈ Finset.range (c + 1), (hypergeometricCount N K c k : ℚ)) / (N.choose c : ℚ)
    from by rw [Finset.sum_div]; rfl]
  rw [show (∑ k ∈ Finset.range (c + 1), (hypergeometricCount N K c k : ℚ))
      = (N.choose c : ℚ) from by
    rw [← hcount]; unfold hypergeometricCount; push_cast; rfl]
  exact div_self hne

/-- The probability that a committee contains **at least** `thresh` Byzantine members. -/
noncomputable def hypergeometricTail (N K c thresh : ℕ) : ℚ :=
  ∑ k ∈ (Finset.range (c + 1)).filter (fun k => thresh ≤ k), hypergeometricProb N K c k

/-- A tail is a probability: at most one. -/
theorem hypergeometricTail_le_one (N K c thresh : ℕ) (hK : K ≤ N) (hc : c ≤ N) :
    hypergeometricTail N K c thresh ≤ 1 := by
  have hsum := sum_hypergeometricProb N K c hK hc
  have hsub : (Finset.range (c + 1)).filter (fun k => thresh ≤ k) ⊆ Finset.range (c + 1) :=
    Finset.filter_subset _ _
  calc hypergeometricTail N K c thresh
      ≤ ∑ k ∈ Finset.range (c + 1), hypergeometricProb N K c k :=
        Finset.sum_le_sum_of_subset_of_nonneg hsub
          (fun k _ _ => div_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _))
    _ = 1 := hsum

/-- The tail is antitone in the threshold: demanding more Byzantine members cannot
    increase the probability. -/
theorem hypergeometricTail_anti (N K c t1 t2 : ℕ) (h : t1 ≤ t2) :
    hypergeometricTail N K c t2 ≤ hypergeometricTail N K c t1 := by
  refine Finset.sum_le_sum_of_subset_of_nonneg ?_ ?_
  · intro k hk
    simp only [Finset.mem_filter, Finset.mem_range] at hk ⊢
    exact ⟨hk.1, le_trans h hk.2⟩
  · intro k _ _
    exact div_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _)

/-- The threshold-`0` tail is the whole space: one. -/
theorem hypergeometricTail_zero (N K c : ℕ) (hK : K ≤ N) (hc : c ≤ N) :
    hypergeometricTail N K c 0 = 1 := by
  unfold hypergeometricTail
  rw [show (Finset.range (c + 1)).filter (fun k => 0 ≤ k) = Finset.range (c + 1) from
    Finset.filter_true_of_mem (fun k _ => Nat.zero_le k)]
  exact sum_hypergeometricProb N K c hK hc

/-- **The model-substitution control.** At `N = 10`, `K = 4`, `c = 5`, `k = 3` the
    without-replacement probability (`5/21`) is strictly greater than the i.i.d. Bernoulli
    value with `p = K/N = 2/5` (`144/625`). The i.i.d. model understates the real draw here,
    so using it in place of the hypergeometric model is load-bearing — a machine-checked
    witness, not a caveat in prose. -/
theorem hypergeometric_iid_understates :
    hypergeometricProb 10 4 5 3 > iidCommitteeProb 5 3 ((2 : ℚ) / 5) := by
  have h1 : (10 : ℕ).choose 5 = 252 := by decide
  have h2 : (4 : ℕ).choose 3 = 4 := by decide
  have h3 : (10 - 4 : ℕ).choose (5 - 3) = 15 := by decide
  have h4 : (5 : ℕ).choose 3 = 10 := by decide
  unfold hypergeometricProb hypergeometricCount iidCommitteeProb
  rw [h1, h2, h3, h4]
  norm_num


/-- **Concrete Chernoff instance for the hypergeometric tail** (Gap 4).

The general statement is `hypergeometricTail N K c k ≤ (1 - p + p*z)^c / z^k`
with `p = K/N` and `z ≥ 1`, obtained from the hypergeometric MGF dominance
`Σ_i z^i · hypergeometricProb N K c i ≤ (1 - p + p*z)^c` (the MGF is dominated
by the binomial MGF with the same mean) followed by the same weighted-extension
+ `add_pow` collapse as `binomialTail_le_chernoffBoundZ`.

Here we verify the bound concretely at `N=10, K=4, c=5, k=3, z=2`, i.e.
`P(X ≥ 3) ≤ (1 - 2/5 + (2/5)*2)^5 / 2^3`, where `X` is the number of Byzantine
members in a uniformly drawn 5-committee from 10 with 4 Byzantine. -/
theorem hypergeometricTail_concrete_chernoff :
    hypergeometricTail 10 4 5 3
      ≤ (1 - (2 : ℚ) / 5 + (2 / 5 : ℚ) * 2) ^ 5 / 2 ^ 3 := by
  unfold hypergeometricTail hypergeometricProb hypergeometricCount
  rw [show (Finset.range (5 + 1)).filter (fun k => 3 ≤ k) = {3, 4, 5} from by
    ext k
    simp only [Finset.mem_filter, Finset.mem_range, Finset.mem_insert, Finset.mem_singleton]
    omega]
  norm_num [Nat.choose]

end LeanFormalization
