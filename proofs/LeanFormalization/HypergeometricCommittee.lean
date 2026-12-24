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
* `hypergeometricTail_le_chernoff` — the **general Chernoff bound** for the hypergeometric tail
  (Gap 4): `hypergeometricTail N K c k ≤ (1 − p + p·z)^c / z^k` for `p = K/N`, `z ≥ 1`. It is
  *derived* from the hypergeometric MGF dominance `hypergeometricMGF_le`
  (`∑_i z^i·hypergeometricProb N K c i ≤ (1 − p + p·z)^c`) by weighted extension (`z^k ≤ z^i`) and
  division by `z^k` — mirroring `binomialTail_le_chernoffBoundZ` but with the MGF *dominated*, not
  collapsed. The dominance is proved in the `t = z − 1` basis: a Vandermonde reindex
  (`sum_choose_mul_choose`, `hypergeometric_mgf_expand`) plus the falling-factorial inequality
  (`descFactorial_mul_pow_le`, `choose_term_le`), compared term-wise. All kernel-checked, no
  `native_decide`.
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
* **Tail bound: proved.** The Chernoff bound `hypergeometricTail_le_chernoff` bounding the
  hypergeometric tail (the form a liveness argument needs) is now proved in-repo, derived from the
  MGF dominance `hypergeometricMGF_le`. Row 48's `biased_union_bound` is now instantiated with it
  (`CommitteeSelection.hypergeometric_biased_union_bound`), so the union bound no longer consumes a
  *named* per-committee tail.
* `iidCommitteeTail` and the two threshold comparisons
  `hypergeometricTail_iid_overstates_tail_3` / `hypergeometricTail_iid_understates_tail_2`
  — the **non-degenerate tail** comparison at `N = 10 > c = 5`: the exact tail
  `P(X ≥ 3) = 11/42` is strictly below the i.i.d. tail `992/3125` at `p = 2/5`, while
  at threshold `2` the exact tail `31/42` is strictly above the i.i.d. tail `2072/3125`.
  The i.i.d. substitution is therefore **threshold-dependent**, not uniformly
  conservative: this is a machine-checked falsification of any global claim that the
  i.i.d. model is optimistic (or pessimistic). The point-mass control
  `hypergeometric_iid_understates` remains as the `P(X = 3)` witness only.
* `hypergeometricTail_concrete_chernoff_simplified` — the same Chernoff bound in
  simplified form `(7/5)^5 / 8 ≈ 0.67228`, which is below `1` and above the exact
  tail `11/42`.
* A post-hoc adversary that sees the drawn committee and then chooses the Byzantine
  set is formalized in `CommitteeSamplingModel.lean`
  (`exists_byzantine_set_after_draw`,
  `posthoc_adversary_failure_probability_one`): the failure probability becomes `1`,
  so the pre-draw tail bounds below do not cover that adversary. Adaptive corruption
  during the draw, grinding, and a Byzantine orchestrator remain unformalized. -/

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


/-! ### Gap 4: the general hypergeometric MGF dominance (Vandermonde reindex)

The binomial proof collapses its MGF sum *exactly* with `add_pow`. The
hypergeometric MGF does not: it is only *dominated* by the binomial MGF with the
same mean. We prove it in the `t = z - 1` basis (`z ≥ 1`), where the MGF is a
polynomial in `t` with non-negative coefficients and the two sides compare
**term-wise**.

* `descFactorial_mul_pow_le` — the core falling-factorial inequality
  `K.descFactorial j * N^j ≤ K^j * N.descFactorial j` (each factor of
  `∏_{m<j} (K-m)·N` is `≤` the corresponding `K·(N-m)`, since `m(N-K) ≥ 0`).
* `choose_mul_pow_le` — its binomial form `C(K,j)·N^j ≤ K^j·C(N,j)`.
* `choose_term_le` — the cleared term-wise bound
  `C(K,j)·C(N-j,c-j)·N^j ≤ C(c,j)·K^j·C(N,c)`. -/

/-- Core falling-factorial inequality (Gap 4). -/
theorem descFactorial_mul_pow_le (K N j : ℕ) (hKN : K ≤ N) (hj : j ≤ N) :
    K.descFactorial j * N ^ j ≤ K ^ j * N.descFactorial j := by
  have hN : N ^ j = ∏ m ∈ Finset.range j, N := by rw [Finset.prod_const, Finset.card_range]
  have hK : K ^ j = ∏ m ∈ Finset.range j, K := by rw [Finset.prod_const, Finset.card_range]
  rw [Nat.descFactorial_eq_prod_range, Nat.descFactorial_eq_prod_range, hN, hK,
      ← Finset.prod_mul_distrib, ← Finset.prod_mul_distrib]
  refine Finset.prod_le_prod (fun _ _ => Nat.zero_le _) (fun m hm => ?_)
  rw [Finset.mem_range] at hm
  have hmN : m ≤ N := le_trans (Nat.le_of_lt hm) hj
  calc (K - m) * N = K * N - m * N := Nat.sub_mul K m N
    _ ≤ K * N - K * m :=
        Nat.sub_le_sub_left (by rw [Nat.mul_comm K m]; exact Nat.mul_le_mul_left m hKN) (K * N)
    _ = K * (N - m) := (Nat.mul_sub_left_distrib K N m).symm

/-- Binomial form of the core inequality: `C(K,j)·N^j ≤ K^j·C(N,j)`. -/
theorem choose_mul_pow_le (K N j : ℕ) (hKN : K ≤ N) (hj : j ≤ N) :
    K.choose j * N ^ j ≤ K ^ j * N.choose j := by
  have hA := descFactorial_mul_pow_le K N j hKN hj
  rw [Nat.descFactorial_eq_factorial_mul_choose, Nat.descFactorial_eq_factorial_mul_choose] at hA
  have hA' : j.factorial * (K.choose j * N ^ j) ≤ j.factorial * (K ^ j * N.choose j) := by
    calc j.factorial * (K.choose j * N ^ j) = j.factorial * K.choose j * N ^ j := by ring
      _ ≤ K ^ j * (j.factorial * N.choose j) := hA
      _ = j.factorial * (K ^ j * N.choose j) := by ring
  exact Nat.le_of_mul_le_mul_left hA' (Nat.factorial_pos j)

/-- Cleared term-wise bound: `C(K,j)·C(N-j,c-j)·N^j ≤ C(c,j)·K^j·C(N,c)`. -/
theorem choose_term_le (N K c j : ℕ) (hKN : K ≤ N) (hc : c ≤ N) (hj : j ≤ c) :
    K.choose j * (N - j).choose (c - j) * N ^ j ≤ c.choose j * K ^ j * N.choose c := by
  have hjN : j ≤ N := le_trans hj hc
  calc K.choose j * (N - j).choose (c - j) * N ^ j
      = K.choose j * N ^ j * (N - j).choose (c - j) := by ring
    _ ≤ K ^ j * N.choose j * (N - j).choose (c - j) :=
        Nat.mul_le_mul_right _ (choose_mul_pow_le K N j hKN hjN)
    _ = K ^ j * (N.choose j * (N - j).choose (c - j)) := by ring
    _ = K ^ j * (N.choose c * c.choose j) := by rw [← Nat.choose_mul (n := N) (k := c) (s := j) hj]
    _ = c.choose j * K ^ j * N.choose c := by ring


/-- **Vandermonde reindex (Gap 4).** The weighted count sum collapses:
    `∑_i C(i,j)·C(K,i)·C(N-K,c-i) = C(K,j)·C(N-j,c-j)`.
    For `j ≤ K`: split off `i < j` (where `C(i,j) = 0`), apply `Nat.choose_mul`
    (`C(K,i)·C(i,j) = C(K,j)·C(K-j,i-j)`) and Vandermonde. For `j > K` both sides
    are `0` (`C(K,j) = 0`, and every term has `C(i,j) = 0` or `C(K,i) = 0`). -/
theorem sum_choose_mul_choose (N K c j : ℕ) (hK : K ≤ N) (hj : j ≤ c) :
    ∑ i ∈ Finset.range (c + 1), (i.choose j) * (K.choose i) * ((N - K).choose (c - i))
      = (K.choose j) * ((N - j).choose (c - j)) := by
  by_cases hjK : j ≤ K
  · have hjc : j + (c + 1 - j) = c + 1 := by omega
    rw [← hjc, Finset.sum_range_add]
    have hzero : ∑ i ∈ Finset.range j,
        (i.choose j) * (K.choose i) * ((N - K).choose (c - i)) = 0 := by
      apply Finset.sum_eq_zero
      intro i hi
      rw [Finset.mem_range] at hi
      rw [Nat.choose_eq_zero_of_lt hi, Nat.zero_mul, Nat.zero_mul]
    rw [hzero, Nat.zero_add]
    have hstep : ∀ m ∈ Finset.range (c + 1 - j),
        ((j + m).choose j) * (K.choose (j + m)) * ((N - K).choose (c - (j + m)))
          = (K.choose j) * ((K - j).choose m * ((N - K).choose ((c - j) - m))) := by
      intro m _
      have h1 : K.choose (j + m) * (j + m).choose j = K.choose j * (K - j).choose m := by
        have hcm := Nat.choose_mul (n := K) (k := j + m) (s := j) (Nat.le_add_right j m)
        rwa [Nat.add_sub_cancel_left] at hcm
      have h2 : c - (j + m) = (c - j) - m := by omega
      rw [h2, mul_comm ((j + m).choose j) (K.choose (j + m)), h1, Nat.mul_assoc]
    rw [Finset.sum_congr rfl hstep, ← Finset.mul_sum]
    congr 1
    have hv := Nat.add_choose_eq (K - j) (N - K) (c - j)
    have hsum : K - j + (N - K) = N - j := by omega
    rw [hsum] at hv
    rw [Finset.Nat.sum_antidiagonal_eq_sum_range_succ
        (fun a b => (K - j).choose a * (N - K).choose b) (c - j)] at hv
    have hrange : c + 1 - j = (c - j).succ := by omega
    rw [hrange, ← hv]
  · have hjK' : K < j := Nat.not_le.mp hjK
    rw [Nat.choose_eq_zero_of_lt hjK', Nat.zero_mul]
    apply Finset.sum_eq_zero
    intro i hi
    rw [Finset.mem_range] at hi
    by_cases hiK : i ≤ K
    · rw [Nat.choose_eq_zero_of_lt (lt_of_le_of_lt hiK hjK'), Nat.zero_mul, Nat.zero_mul]
    · rw [Nat.choose_eq_zero_of_lt (Nat.not_le.mp hiK), Nat.mul_zero, Nat.zero_mul]


/-- **MGF reindex (Gap 4).** With `z = 1 + t`, the hypergeometric MGF numerator is a
    polynomial in `t` with coefficients `C(K,j)·C(N-j,c-j)`:
    `∑_i (1+t)^i·C(K,i)·C(N-K,c-i) = ∑_j t^j·C(K,j)·C(N-j,c-j)`.
    Expand `(1+t)^i` by the binomial theorem (extending `range (i+1)` to `range (c+1)`,
    the extra terms being `0`), swap the two sums, and apply `sum_choose_mul_choose`. -/
theorem hypergeometric_mgf_expand (N K c : ℕ) (t : ℚ) (hK : K ≤ N) :
    (∑ i ∈ Finset.range (c + 1),
        (1 + t) ^ i * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)))
      = ∑ j ∈ Finset.range (c + 1),
          t ^ j * ((K.choose j : ℚ) * ((N - j).choose (c - j) : ℚ)) := by
  have hpow : ∀ i ∈ Finset.range (c + 1),
      (1 + t : ℚ) ^ i = ∑ j ∈ Finset.range (c + 1), t ^ j * (i.choose j : ℚ) := by
    intro i hi
    have hi' : i ≤ c := Nat.lt_succ_iff.mp (Finset.mem_range.mp hi)
    have h1 : (1 + t : ℚ) ^ i = ∑ j ∈ Finset.range (i + 1), t ^ j * (i.choose j : ℚ) := by
      rw [add_comm (1 : ℚ) t, add_pow]
      apply Finset.sum_congr rfl; intro j _; rw [one_pow, mul_one]
    have h2 : ∑ j ∈ Finset.range (i + 1), t ^ j * (i.choose j : ℚ)
        = ∑ j ∈ Finset.range (c + 1), t ^ j * (i.choose j : ℚ) := by
      refine Finset.sum_subset (Finset.range_subset_range.mpr (Nat.succ_le_succ hi'))
        (fun j hj hj' => ?_)
      rw [Finset.mem_range] at hj hj'
      have hij : i < j := by omega
      rw [Nat.choose_eq_zero_of_lt hij]
      simp
    rw [h1, h2]
  have hinner : ∀ j ∈ Finset.range (c + 1),
      (∑ i ∈ Finset.range (c + 1),
        (i.choose j : ℚ) * (K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ))
      = (K.choose j : ℚ) * ((N - j).choose (c - j) : ℚ) := by
    intro j hj
    have hj' : j ≤ c := Nat.lt_succ_iff.mp (Finset.mem_range.mp hj)
    have hcast := congrArg (Nat.cast : ℕ → ℚ) (sum_choose_mul_choose N K c j hK hj')
    push_cast at hcast
    rw [hcast]
  calc ∑ i ∈ Finset.range (c + 1),
        (1 + t) ^ i * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ))
      = ∑ i ∈ Finset.range (c + 1),
          (∑ j ∈ Finset.range (c + 1), t ^ j * (i.choose j : ℚ))
            * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)) :=
          Finset.sum_congr rfl (fun i hi => by rw [hpow i hi])
    _ = ∑ i ∈ Finset.range (c + 1), ∑ j ∈ Finset.range (c + 1),
          t ^ j * (i.choose j : ℚ) * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)) :=
          Finset.sum_congr rfl (fun i _ => by rw [Finset.sum_mul])
    _ = ∑ j ∈ Finset.range (c + 1), ∑ i ∈ Finset.range (c + 1),
          t ^ j * (i.choose j : ℚ) * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)) :=
          Finset.sum_comm
    _ = ∑ j ∈ Finset.range (c + 1),
          t ^ j * (∑ i ∈ Finset.range (c + 1),
            (i.choose j : ℚ) * (K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)) := by
          apply Finset.sum_congr rfl; intro j _
          rw [Finset.mul_sum]
          apply Finset.sum_congr rfl; intro i _; ring
    _ = ∑ j ∈ Finset.range (c + 1),
          t ^ j * ((K.choose j : ℚ) * ((N - j).choose (c - j) : ℚ)) := by
          apply Finset.sum_congr rfl; intro j hj; rw [hinner j hj]


/-- **Hypergeometric MGF is dominated by the binomial MGF with the same mean** (Gap 4,
    general). For `z ≥ 1` and `K ≤ N`, `c ≤ N`:
    `∑_i z^i·hypergeometricProb N K c i ≤ (1 − K/N + (K/N)·z)^c`.
    Substituting `z = 1 + t` puts both sides in the `t`-basis
    (`hypergeometric_mgf_expand` for the LHS, `add_pow` for the RHS); the two sides
    then compare term-wise by `choose_term_le`. -/
theorem hypergeometricMGF_le (N K c : ℕ) (z : ℚ) (hz : 1 ≤ z) (hK : K ≤ N) (hc : c ≤ N)
    (hN : 0 < N) :
    (∑ i ∈ Finset.range (c + 1), z ^ i * hypergeometricProb N K c i)
      ≤ (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c := by
  set t : ℚ := z - 1 with ht
  have ht0 : 0 ≤ t := by rw [ht]; linarith
  have hz1 : z = 1 + t := by rw [ht]; ring
  have hNc : (0 : ℚ) < (N.choose c : ℚ) := by exact_mod_cast Nat.choose_pos hc
  have hNq : (0 : ℚ) < (N : ℚ) := by exact_mod_cast hN
  have hLHS : (∑ i ∈ Finset.range (c + 1), z ^ i * hypergeometricProb N K c i)
      = ∑ j ∈ Finset.range (c + 1),
          t ^ j * ((K.choose j : ℚ) * ((N - j).choose (c - j) : ℚ) / (N.choose c : ℚ)) := by
    rw [hz1]
    rw [show (∑ i ∈ Finset.range (c + 1), (1 + t) ^ i * hypergeometricProb N K c i)
        = ∑ i ∈ Finset.range (c + 1),
            ((1 + t) ^ i * ((K.choose i : ℚ) * ((N - K).choose (c - i) : ℚ)))
              / (N.choose c : ℚ) from by
      apply Finset.sum_congr rfl; intro i _
      unfold hypergeometricProb hypergeometricCount
      push_cast; ring]
    rw [← Finset.sum_div, hypergeometric_mgf_expand N K c t hK, Finset.sum_div]
    apply Finset.sum_congr rfl; intro j _; rw [mul_div_assoc]
  have hRHS : (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c
      = ∑ j ∈ Finset.range (c + 1),
          t ^ j * ((c.choose j : ℚ) * (K : ℚ) ^ j / (N : ℚ) ^ j) := by
    rw [hz1]
    rw [show (1 - (K : ℚ) / N + (K : ℚ) / N * (1 + t)) = (K : ℚ) / N * t + 1 from by ring,
        add_pow]
    apply Finset.sum_congr rfl; intro j _
    rw [one_pow, mul_one, mul_pow, div_pow]
    ring
  rw [hLHS, hRHS]
  apply Finset.sum_le_sum
  intro j hj
  have hj' : j ≤ c := Nat.lt_succ_iff.mp (Finset.mem_range.mp hj)
  have hterm : (K.choose j : ℚ) * ((N - j).choose (c - j) : ℚ) / (N.choose c : ℚ)
      ≤ (c.choose j : ℚ) * (K : ℚ) ^ j / (N : ℚ) ^ j := by
    rw [div_le_div_iff₀ hNc (pow_pos hNq j)]
    exact_mod_cast choose_term_le N K c j hK hc hj'
  exact mul_le_mul_of_nonneg_left hterm (pow_nonneg ht0 j)


/-- **General Chernoff bound for the hypergeometric tail** (Gap 4, the goal).

For `z ≥ 1`, `K ≤ N`, `c ≤ N`, the probability that a uniformly drawn `c`-committee
contains at least `k` Byzantine members is bounded by the binomial Chernoff bound
with the same mean `p = K/N`:

  `hypergeometricTail N K c k ≤ (1 − p + p·z)^c / z^k`.

Weighted extension (`z^k ≤ z^i` for `i ≥ k`, `z ≥ 1`) followed by `hypergeometricMGF_le`,
then divide by `z^k`. This discharges the "supplied per-committee tail bound" of matrix
row 48: the bound is now *derived*, not a free variable. -/
theorem hypergeometricTail_le_chernoff (N K c k : ℕ) (z : ℚ) (hz : 1 ≤ z) (hK : K ≤ N)
    (hc : c ≤ N) (hN : 0 < N) :
    hypergeometricTail N K c k
      ≤ (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c / z ^ k := by
  have hzpos : (0 : ℚ) < z := lt_of_lt_of_le zero_lt_one hz
  have hpmf : ∀ i, 0 ≤ hypergeometricProb N K c i := fun i => by
    unfold hypergeometricProb
    exact div_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _)
  rw [le_div_iff₀ (pow_pos hzpos k)]
  unfold hypergeometricTail
  rw [Finset.sum_mul]
  calc ∑ i ∈ (Finset.range (c + 1)).filter (fun i => k ≤ i),
          hypergeometricProb N K c i * z ^ k
      ≤ ∑ i ∈ (Finset.range (c + 1)).filter (fun i => k ≤ i),
          z ^ i * hypergeometricProb N K c i := by
        apply Finset.sum_le_sum
        intro i hi
        rw [Finset.mem_filter] at hi
        rw [mul_comm (hypergeometricProb N K c i) (z ^ k)]
        exact mul_le_mul_of_nonneg_right (pow_le_pow_right₀ hz hi.2) (hpmf i)
    _ ≤ ∑ i ∈ Finset.range (c + 1), z ^ i * hypergeometricProb N K c i := by
        apply Finset.sum_le_sum_of_subset_of_nonneg (Finset.filter_subset _ _)
        intro i _ _
        exact mul_nonneg (pow_nonneg (le_of_lt hzpos) i) (hpmf i)
    _ ≤ (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c :=
        hypergeometricMGF_le N K c z hz hK hc hN

/-- **The i.i.d. Bernoulli committee tail**: `P(X ≥ k)` for `X ~ Binomial(c, p)`.
    This is the quantity a substitution of the i.i.d. model for the without-replacement
    draw actually has to beat; the existing `hypergeometric_iid_understates` control
    compares only the point mass `P(X = k)` at `k = 3`, which is not enough to decide
    the direction for tails. -/
noncomputable def iidCommitteeTail (c k : ℕ) (p : ℚ) : ℚ :=
  ∑ j ∈ (Finset.range (c + 1)).filter (fun j => k ≤ j), iidCommitteeProb c j p

/-- **Exact tail value at the control triple** `N = 10, K = 4, c = 5, k = 3`:
    `P(X ≥ 3) = 5/21 + 1/42 = 11/42` (the `k = 5` term is `0` because `K = 4 < 5`). -/
theorem hypergeometricTail_10_4_5_3_value : hypergeometricTail 10 4 5 3 = 11 / 42 := by
  unfold hypergeometricTail hypergeometricProb hypergeometricCount
  rw [show (Finset.range 6).filter (fun k => 3 ≤ k) = {3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **Exact tail value at the same triple, threshold `2`**: `P(X ≥ 2) = 31/42`. -/
theorem hypergeometricTail_10_4_5_2_value : hypergeometricTail 10 4 5 2 = 31 / 42 := by
  unfold hypergeometricTail hypergeometricProb hypergeometricCount
  rw [show (Finset.range 6).filter (fun k => 2 ≤ k) = {2, 3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **Exact i.i.d. tail at `k = 3`, `p = 2/5`, `c = 5`**: `992/3125`. -/
theorem iidCommitteeTail_5_3_value :
    iidCommitteeTail 5 3 ((2 : ℚ) / 5) = 992 / 3125 := by
  unfold iidCommitteeTail iidCommitteeProb
  rw [show (Finset.range 6).filter (fun j => 3 ≤ j) = {3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **Exact i.i.d. tail at `k = 2`, `p = 2/5`, `c = 5`**: `2072/3125`. -/
theorem iidCommitteeTail_5_2_value :
    iidCommitteeTail 5 2 ((2 : ℚ) / 5) = 2072 / 3125 := by
  unfold iidCommitteeTail iidCommitteeProb
  rw [show (Finset.range 6).filter (fun j => 2 ≤ j) = {2, 3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **Non-degenerate tail instantiation at the control triple** (`N = 10 > c = 5`, so
    the draw is a proper subset and the tail is not the `c = N` point mass of
    `hypergeometricTail_self`): the exact tail `11/42` is strictly below the i.i.d.
    Bernoulli tail `992/3125` at the same `p = K/N = 2/5`. The i.i.d. substitution
    **overstates** the tail here, the opposite of the direction of the point-mass
    control `hypergeometric_iid_understates`. -/
theorem hypergeometricTail_iid_overstates_tail_3 :
    hypergeometricTail 10 4 5 3 < iidCommitteeTail 5 3 ((2 : ℚ) / 5) := by
  unfold hypergeometricTail iidCommitteeTail iidCommitteeProb hypergeometricProb hypergeometricCount
  rw [show (Finset.range 6).filter (fun k => 3 ≤ k) = {3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **Falsification test: the i.i.d. substitution is not uniformly conservative.**
    At the *same* triple and the same `p = 2/5`, the tail at threshold `2` goes the
    other way: the exact without-replacement tail `31/42` strictly exceeds the i.i.d.
    tail `2072/3125`. So the direction of the model substitution depends on the
    threshold, and a single global claim "the i.i.d. model is optimistic" (or
    "pessimistic") is false; any use of the i.i.d. Chernoff bound must be justified
    threshold by threshold. -/
theorem hypergeometricTail_iid_understates_tail_2 :
    iidCommitteeTail 5 2 ((2 : ℚ) / 5) < hypergeometricTail 10 4 5 2 := by
  unfold hypergeometricTail iidCommitteeTail iidCommitteeProb hypergeometricProb hypergeometricCount
  rw [show (Finset.range 6).filter (fun k => 2 ≤ k) = {2, 3, 4, 5} from by decide]
  norm_num [Nat.choose]

/-- **The concrete Chernoff bound at the control triple, in simplified form**:
    `(1 - 2/5 + (2/5)*2)^5 / 2^3 = (7/5)^5 / 8 ≈ 0.67228`, which is strictly below
    `1` and above the exact tail `11/42 ≈ 0.26190`. -/
theorem hypergeometricTail_concrete_chernoff_simplified :
    hypergeometricTail 10 4 5 3 ≤ (7 / 5 : ℚ) ^ 5 / 8 := by
  calc hypergeometricTail 10 4 5 3
      ≤ (1 - (2 : ℚ) / 5 + (2 / 5 : ℚ) * 2) ^ 5 / 2 ^ 3 :=
        hypergeometricTail_concrete_chernoff
    _ = (7 / 5 : ℚ) ^ 5 / 8 := by norm_num

end LeanFormalization
