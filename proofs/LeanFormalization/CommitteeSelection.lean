import Mathlib
import LeanFormalization.Theorem1BFT
import LeanFormalization.Theorem4ChernoffBounds
import LeanFormalization.HypergeometricCommittee

/-! Committee-selection model for the probabilistic Byzantine repair.

    Scope and exclusions, stated before any theorem: the classical result in
    `Theorem1BFT.lean` assumes i.i.d. Bernoulli(p) Byzantine labels per
    committee. That is only meaningful when committee assignment is unbiasable,
    unpredictable, and not adaptively corruptible. This module does NOT model
    grinding, adaptive corruption, or a Byzantine orchestrator, and it does NOT
    prove that the Go runtime implements any of its hypotheses. The theorems
    below are arithmetic statements about an explicit per-committee tail
    function; `tail` in `biased_union_bound` is a NAMED INPUT, not something
    derived from a deployed sampler. A bias of zero recovers the classical
    arithmetic bound; a positive bias degrades it. `hypergeometric_biased_union_bound`
    below supplies that tail from the without-replacement committee model
    (`hypergeometricTail`, Gap 4) instead of leaving it free — the per-committee
    bound `hb` is discharged by `hypergeometricTail_le_chernoff`.

    No `sorry`, no `axiom`, no `native_decide`. -/

namespace LeanFormalization

/-- A positive assignment bias degrades the Chernoff bound monotonically:
    computing the bound with the true per-node Byzantine probability `p + eps`
    can only increase it compared with computing it with `p`.

    Hypotheses used: `hz` gives `z > 0` and `z ≥ 1`, `hp0` makes the base
    nonnegative so the power is monotone, and `heps` makes the base increase.
    The interpretation `p + eps ≤ 1` is a probability requirement, but it is
    not needed for this algebraic inequality and is therefore NOT assumed.

    Negative control: with `eps < 0` the direction can reverse — see
    `chernoff_bound_reverse_bias_control` below. -/
theorem chernoffBoundZ_mono_bias (n k : ℕ) (p eps z : ℚ)
    (hz : 1 ≤ z) (hp0 : 0 ≤ p) (heps : 0 ≤ eps) :
    chernoffBoundZ n k p z ≤ chernoffBoundZ n k (p + eps) z := by
  unfold chernoffBoundZ
  have hpz : p ≤ p * z := by nlinarith [mul_nonneg hp0 (sub_nonneg.mpr hz)]
  have hbase0 : 0 ≤ 1 - p + p * z := by linarith
  have hstep : 1 - p + p * z ≤ 1 - (p + eps) + (p + eps) * z := by
    nlinarith [mul_nonneg heps (sub_nonneg.mpr hz)]
  have hpow : (1 - p + p * z) ^ n ≤ (1 - (p + eps) + (p + eps) * z) ^ n :=
    pow_le_pow_left₀ hbase0 hstep n
  have hzpos : 0 < z ^ k := pow_pos (lt_of_lt_of_le zero_lt_one hz) k
  exact div_le_div_of_nonneg_right hpow (le_of_lt hzpos)

/-- Union bound over `T` committees when each committee's failure tail is
    supplied by the model and bounded by the bias-inflated Chernoff bound.

    All hypotheses are load-bearing: `hnn`/`hle` are fed to
    `theorem4_union_bound`, and `hb` is the bias-parameterized bound being
    summed. The conclusion is an arithmetic inequality about the supplied
    tails; no claim is made that a deployed assignment produces such tails. -/
theorem biased_union_bound (T n k : ℕ) (p eps z : ℚ) (tail : ℕ → ℚ)
    (hnn : ∀ i, 0 ≤ tail i) (hle : ∀ i, tail i ≤ 1)
    (hb : ∀ i, tail i ≤ chernoffBoundZ n k (p + eps) z) :
    1 - ∏ i ∈ Finset.range T, (1 - tail i) ≤
      (T : ℚ) * chernoffBoundZ n k (p + eps) z := by
  have hub := theorem4_union_bound T tail (fun i => ⟨hnn i, hle i⟩)
  calc
    1 - ∏ i ∈ Finset.range T, (1 - tail i) ≤ ∑ i ∈ Finset.range T, tail i := hub
    _ ≤ ∑ i ∈ Finset.range T, chernoffBoundZ n k (p + eps) z := by
      exact Finset.sum_le_sum (fun i _ => hb i)
    _ = (T : ℚ) * chernoffBoundZ n k (p + eps) z := by simp

/-- NEGATIVE CONTROL for the bias hypothesis: using the unbiased rate `p`
    when the true rate is `p + eps` can understate the tail. Concretely the
    binomial tail at `3/5` exceeds the Chernoff bound computed at `1/10`.
    This is why the sampler's bias must be an explicit hypothesis. -/
theorem bias_breaks_unbiased_chernoff_bound :
    binomialTail 2 1 (3 / 5 : ℚ) > chernoffBoundZ 2 1 (1 / 10 : ℚ) 2 := by
  unfold binomialTail chernoffBoundZ
  rw [show Finset.Icc 1 2 = ({1, 2} : Finset ℕ) by decide]
  norm_num

/-- NEGATIVE CONTROL for `biased_union_bound`'s per-committee bound: if `hb`
    is dropped, taking every committee tail to be `1` makes the conclusion
    false even though `hnn` and `hle` still hold. -/
theorem biased_union_bound_requires_tail_bound :
    ¬ (1 - ∏ _ ∈ Finset.range 1, (1 - (1 : ℚ)) ≤
        (1 : ℚ) * chernoffBoundZ 1 1 (1 / 10 : ℚ) 2) := by
  norm_num [chernoffBoundZ]

/-- NEGATIVE CONTROL for the nonnegativity of `eps`: reversing the bias
    reverses the monotonicity claim, so `heps` is genuinely load-bearing. -/
theorem chernoff_bound_negative_bias_control :
    chernoffBoundZ 2 1 (3 / 5 : ℚ) 2 > chernoffBoundZ 2 1 (1 / 10 : ℚ) 2 := by
  norm_num [chernoffBoundZ]


/-- **Instantiation of `biased_union_bound` with the hypergeometric tail** (Gap 4).

Where `biased_union_bound` consumed a *named* per-committee tail, here the tail is the
hypergeometric tail `hypergeometricTail N K c k` of a uniformly drawn `c`-committee from an
`N`-population with `K` Byzantine, and the per-committee hypothesis `hb` is *discharged* by
`hypergeometricTail_le_chernoff` (the general Gap 4 Chernoff bound) at the unbiased rate
`p = K/N` (`eps = 0`):

  `1 − ∏_{i<T} (1 − hypergeometricTail N K c k) ≤ T · chernoffBoundZ c k (K/N) z`.

`hnn` is `Finset.sum_nonneg` of the (nonnegative) mass function and `hle` is
`hypergeometricTail_le_one`; `hb` is the derived bound. This removes the free variable from
matrix row 48's union bound for the without-replacement model. -/
theorem hypergeometric_biased_union_bound (T N K c k : ℕ) (z : ℚ)
    (hz : 1 ≤ z) (hK : K ≤ N) (hc : c ≤ N) (hN : 0 < N) :
    1 - ∏ _ ∈ Finset.range T, (1 - hypergeometricTail N K c k) ≤
      (T : ℚ) * chernoffBoundZ c k ((K : ℚ) / N) z := by
  have hnn : ∀ _ : ℕ, 0 ≤ hypergeometricTail N K c k := fun _ => by
    unfold hypergeometricTail
    exact Finset.sum_nonneg (fun i _ => div_nonneg (Nat.cast_nonneg _) (Nat.cast_nonneg _))
  have hb : ∀ _ : ℕ, hypergeometricTail N K c k ≤ chernoffBoundZ c k (((K : ℚ) / N) + 0) z := fun _ => by
    rw [add_zero]
    exact hypergeometricTail_le_chernoff N K c k z hz hK hc hN
  have h := biased_union_bound T c k ((K : ℚ) / N) 0 z (fun _ => hypergeometricTail N K c k)
    hnn (fun _ => hypergeometricTail_le_one N K c k hK hc) hb
  simpa using h

end LeanFormalization
