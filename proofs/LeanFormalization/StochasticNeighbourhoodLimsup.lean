import Mathlib
import LeanFormalization.BiasedConvergenceRadius

/-!
# Stochastic neighbourhood limsup in the persistent-bias regime

`MultiKrumConvergenceBias.lean` proves `V_t -> 0` a.s. when `sum eta_t beta_t^2 < infinity`,
and `BiasedConvergenceRadius.lean` quantifies the deterministic radius `4B^2/μsc^2`. Neither
proves the *stochastic* neighbourhood limsup `limsup_t V_t ≤ 4B²/μsc²` in the persistent-bias
regime `sum eta_t beta_t^2 = infinity` with constant bias `B > 0`.

## Why the existing routes do not apply

* `supermartingale_convergence_ae` needs `sum b_t < infinity` for the L1 bound on
  `M_t = V_t + S_t - C_t`; a constant bias makes `b_t = (2η_t/μsc)B²` non-summable
  (`constant_bias_not_summable`).
* "Contract the positive part" would need `sum (D_t)⁺ < infinity`, but
  `E[D_t²|F_t] = O(η_t²)` and `sum η_t = infinity`, so `sum (D_t)⁺` diverges a.s.

## Route: direct a.s. comparison with a convergent martingale

`a_t = η_t μsc/2`, `b_t = η_t²σ² + (2η_t/μsc)B² = a_t·R + η_t²σ²`, `R = 4B²/μsc²`.
With `D_t = V_{t+1} - E[V_{t+1}|F_t]`, the per-step bound gives the pathwise recursion
`V_{t+1} ≤ (1-a_t)V_t + b_t + D_t`, and the deterministic `u` with the same `b` satisfies
`u_{t+1} = (1-a_t)u_t + b_t`. So `Z_t := V_t - u_t` obeys `Z_{t+1} ≤ (1-a_t)Z_t + D_t`,
whose homogeneous solution is `S_t = ∑_{s<t} Q_{s+1,t} D_s`, `Q_{s,t} = ∏_{u=s}^{t-1}(1-a_u)`.

`S_t -> 0` a.s. follows from **a.s. convergence of the unweighted martingale**
`M_t = ∑_{s<t} D_s` (no summability of `b`, no L1 bound):
`S_t = M_t - A_t`, `A_t := ∑_{s<t-1} a_{s+1} Q_{s+2,t} M_{s+1}`, a weighted average of the
`M_{s+1}` with weights summing to `1 - Q_{1,t} -> 1`, hence `A_t -> lim M` and `S_t -> 0`.
Then `V_t ≤ u_t + S_t + Q_{0,t} Z_0`, `u_t -> R`, `S_t -> 0`, `Q_{0,t} -> 0`.

The Toeplitz step is now closed: `weightedAvg_tendsto` proves that the weighted average
`corrSum a D` converges to `L` from `incrSum D → L` together with the vanishing contraction
products `prodFrom a (U+1) · → 0`, so `corrSum_tendsto_of_weightedAvg` is an unconditional
theorem — it no longer assumes the weighted-average convergence.

What remains for the *stochastic* statement is the martingale input `(hM_conv)`: the
unweighted martingale converges a.s. — exactly what a conditional-variance bound
`E[D_t²|F_t] ≤ C η_t²` (with `∑ η_t² < ∞`) supplies through L2 martingale convergence; it is
*not* derivable from the conditional-expectation bound alone
(the precise obstruction in `MultiKrumConvergenceBias.lean`), and the pathwise assembly
`V_t ≤ u_t + S_t + Q_{0,t} Z_0` with `biasRecursion_tendsto_radius_noise` needs that input
plus the probability/filtration layer, which this deterministic file does not contain.
-/

namespace LeanFormalization

open Filter Topology
open scoped BigOperators

section Prod

variable (a : ℕ → ℝ)

/-- Product of the contraction factors from step `s` up to (excluding) step `t`. -/
def prodFrom (s t : ℕ) : ℝ :=
  Finset.prod (Finset.range (t - s)) (fun u => 1 - a (u + s))

@[simp] theorem prodFrom_self (s : ℕ) : prodFrom a s s = 1 := by
  simp [prodFrom]

theorem prodFrom_succ_last {s t : ℕ} (h : s ≤ t) :
    prodFrom a s (t + 1) = prodFrom a s t * (1 - a t) := by
  have hsub : t + 1 - s = (t - s) + 1 := by omega
  rw [prodFrom, hsub, Finset.prod_range_succ]
  rw [show (t - s) + s = t by omega]
  rfl

theorem prodFrom_succ_first {s t : ℕ} (h : s < t) :
    prodFrom a s t = (1 - a s) * prodFrom a (s + 1) t := by
  have hsub : t - s = (t - s - 1) + 1 := by omega
  rw [prodFrom, hsub, Finset.prod_range_succ']
  rw [prodFrom]
  rw [show t - (s + 1) = t - s - 1 by omega]
  rw [show (0 + s) = s by omega]
  conv_lhs => rw [mul_comm]
  congr 1
  · apply Finset.prod_congr rfl
    intro k hk
    rw [show k + 1 + s = k + (s + 1) by omega]

theorem prodFrom_nonneg {s t : ℕ} (_ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1) :
    0 ≤ prodFrom a s t := by
  unfold prodFrom
  exact Finset.prod_nonneg fun u _ => by linarith [_ha0 (u + s), ha1 (u + s)]

end Prod

section Noise

variable (a : ℕ → ℝ) (D : ℕ → ℝ)

/-- The homogeneous solution of `S_{t+1} = (1-a_t)S_t + D_t`: `∑_{s<t} Q_{s+1,t} D_s`. -/
def noiseSum (t : ℕ) : ℝ :=
  ∑ s ∈ Finset.range t, prodFrom a (s + 1) t * D s

/-- Partial sums of the increments. -/
def incrSum (t : ℕ) : ℝ := ∑ s ∈ Finset.range t, D s

/-- Weighted-average correction: `∑_{s<t-1} a_{s+1} Q_{s+2,t} M_{s+1}`. -/
def corrSum (t : ℕ) : ℝ :=
  ∑ s ∈ Finset.range (t - 1), a (s + 1) * prodFrom a (s + 2) t * incrSum D (s + 1)

/-- The weight of step `s` in `corrSum`, as a difference of two consecutive products. -/
theorem corrSum_weight (s t : ℕ) (h : s + 1 < t) :
    a (s + 1) * prodFrom a (s + 2) t = prodFrom a (s + 2) t - prodFrom a (s + 1) t := by
  rw [prodFrom_succ_first a h]
  ring

/-- Partial weights telescope: `∑_{s<U} w_s = Q_{U+1,t} - Q_{1,t}`. -/
theorem corrSum_weights (t U : ℕ) (hU : U < t) :
    (∑ s ∈ Finset.range U, a (s + 1) * prodFrom a (s + 2) t)
      = prodFrom a (U + 1) t - prodFrom a 1 t := by
  induction U with
  | zero => simp
  | succ U ih =>
    rw [Finset.sum_range_succ, ih (by omega)]
    have h := prodFrom_succ_first a (by omega : U + 1 < t)
    rw [show a (U + 1) * prodFrom a (U + 2) t = prodFrom a (U + 2) t - prodFrom a (U + 1) t by
      rw [h]; ring]
    ring

theorem noiseSum_succ (t : ℕ) :
    noiseSum a D (t + 1) = (1 - a t) * noiseSum a D t + D t := by
  rw [noiseSum, Finset.sum_range_succ]
  have hsum : (∑ s ∈ Finset.range t, prodFrom a (s + 1) (t + 1) * D s)
      = (1 - a t) * noiseSum a D t := by
    rw [noiseSum, Finset.mul_sum]
    refine Finset.sum_congr rfl fun s hs => ?_
    have hs' : s < t := Finset.mem_range.mp hs
    rw [prodFrom_succ_last a (by omega : s + 1 ≤ t)]
    ring
  rw [hsum, prodFrom_self a (t + 1)]
  ring

theorem corrSum_succ (t : ℕ) :
    corrSum a D (t + 1) = (1 - a t) * corrSum a D t + a t * incrSum D t := by
  by_cases h : 0 < t
  · rw [corrSum, corrSum]
    conv_lhs =>
      rw [show (t + 1) - 1 = (t - 1) + 1 by omega, Finset.sum_range_succ]
    have hlast : a ((t - 1) + 1) * prodFrom a ((t - 1) + 2) (t + 1) * incrSum D ((t - 1) + 1)
        = a t * incrSum D t := by
      rw [show (t - 1) + 1 = t by omega, show (t - 1) + 2 = t + 1 by omega, prodFrom_self]
      ring
    rw [hlast]
    have hsum : (∑ s ∈ Finset.range (t - 1), a (s + 1) * prodFrom a (s + 2) (t + 1) * incrSum D (s + 1))
        = (1 - a t) * (∑ s ∈ Finset.range (t - 1), a (s + 1) * prodFrom a (s + 2) t * incrSum D (s + 1)) := by
      rw [Finset.mul_sum]
      refine Finset.sum_congr rfl fun s hs => ?_
      have hs' : s < t - 1 := Finset.mem_range.mp hs
      rw [prodFrom_succ_last a (by omega : s + 2 ≤ t)]
      ring
    rw [hsum]
  · have ht0 : t = 0 := by omega
    subst t
    simp [corrSum, incrSum]

theorem noiseSum_eq_corrSum (t : ℕ) :
    noiseSum a D t = incrSum D t - corrSum a D t := by
  induction t with
  | zero => simp [noiseSum, incrSum, corrSum]
  | succ t ih =>
    rw [noiseSum_succ a D t, ih, corrSum_succ a D t]
    have hincr : incrSum D (t + 1) = incrSum D t + D t := by
      simp [incrSum, Finset.sum_range_succ, add_comm]
    rw [hincr]
    ring

end Noise

end LeanFormalization


namespace LeanFormalization

open Filter Topology




/-- `corrSum` is exactly the weighted average of the unweighted partial sums `incrSum`,
with contraction weights `w s t = a (s+1) * prodFrom a (s+2) t`. -/
theorem corrSum_eq_weighted (t : ℕ) :
    corrSum a D t = ∑ s ∈ Finset.range (t - 1), (a (s + 1) * prodFrom a (s + 2) t) * incrSum D (s + 1) :=
  rfl

variable {a : ℕ → ℝ} {D : ℕ → ℝ}

/-- The contraction weight of step `s` in `corrSum` at horizon `t`: `w s t = a (s+1) * Q_{s+2,t}`. -/
def wgt (a : ℕ → ℝ) (s t : ℕ) : ℝ := a (s + 1) * prodFrom a (s + 2) t

lemma wgt_nonneg (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1) (s t : ℕ) :
    0 ≤ wgt a s t := by
  unfold wgt
  exact mul_nonneg (ha0 (s + 1)) (prodFrom_nonneg a (s := s + 2) (t := t) ha0 ha1)

lemma prodFrom_nonneg' (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1) (k t : ℕ) :
    0 ≤ prodFrom a k t := prodFrom_nonneg a ha0 ha1

lemma prodFrom_le_one (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1) (k t : ℕ) :
    prodFrom a k t ≤ 1 := by
  unfold prodFrom
  refine Finset.prod_le_one (fun u _ => by linarith [ha1 (u + k)]) (fun u _ => by linarith [ha0 (u + k)])

lemma corrSum_eq_weighted' (t : ℕ) :
    corrSum a D t = ∑ s ∈ Finset.range (t - 1), wgt a s t * incrSum D (s + 1) := by
  rw [corrSum_eq_weighted]
  rfl

/-- Head mass: `∑_{s<U} w s t = Q_{U+1,t} - Q_{1,t}`. -/
lemma mass_head (t U : ℕ) (hU : U < t) :
    (∑ s ∈ Finset.range U, wgt a s t) = prodFrom a (U + 1) t - prodFrom a 1 t := by
  unfold wgt
  exact corrSum_weights a t U hU

/-- Total mass: `∑_{s<t-1} w s t = 1 - Q_{1,t}`. -/
lemma mass_total (t : ℕ) :
    (∑ s ∈ Finset.range (t - 1), wgt a s t) = 1 - prodFrom a 1 t := by
  rcases Nat.eq_zero_or_pos t with rfl | ht
  · simp [prodFrom]
  · calc
      (∑ s ∈ Finset.range (t - 1), wgt a s t)
          = prodFrom a (t - 1 + 1) t - prodFrom a 1 t := mass_head t (t - 1) (by omega)
      _ = 1 - prodFrom a 1 t := by rw [show t - 1 + 1 = t by omega, prodFrom_self]

/-- Splitting a sum over `range (t-1)` at the interior index `U`. -/
lemma sum_split (f : ℕ → ℝ) (t U : ℕ) (hU : U < t) :
    (∑ s ∈ Finset.range (t - 1), f s)
      = (∑ s ∈ Finset.range U, f s) + ∑ s ∈ Finset.range (t - 1 - U), f (U + s) := by
  have h := Finset.sum_range_add f U (t - 1 - U)
  rw [show U + (t - 1 - U) = t - 1 by omega] at h
  exact h

lemma mass_split (t U : ℕ) (hU : U < t) :
    (∑ s ∈ Finset.range (t - 1), wgt a s t)
      = (∑ s ∈ Finset.range U, wgt a s t)
        + ∑ s ∈ Finset.range (t - 1 - U), wgt a (U + s) t :=
  sum_split (fun s => wgt a s t) t U hU

/-- **Toeplitz weighted-average convergence** (the lemma that was missing).

`corrSum a D t = ∑_{s<t-1} w s t * incrSum D (s+1)` is the weighted average of the
unweighted partial sums `incrSum D` with the contraction weights `w s t = a (s+1) * Q_{s+2,t}`.
Assuming

* `0 ≤ a u ≤ 1` (so all weights and products `Q_k t = prodFrom a k t` are non-negative and
  at most `1`),
* `incrSum D → L` (the unweighted partial sums `M_t = ∑_{s<t} D_s` converge), and
* every tail contraction product `Q_{U+1,t} → 0` for each fixed `U` (the "initial mass
  vanishes at every start index"),

one gets `corrSum a D → L`.

Proof (`ε/3` argument).  The mass identities `mass_head` / `mass_total` give, for fixed `U`,
`∑_{s<U} w s t = Q_{U+1,t} - Q_{1,t} → 0` and `∑_{s<t-1} w s t = 1 - Q_{1,t} → 1`.
Choose `U` with `incrSum D` within `ε/3` of `L` on `[U, ∞)`, and split the sum at `U`.
The head is bounded by
`(∑_{s<U} |incrSum D (s+1) - L|) * (Q_{U+1,t} - Q_{1,t}) → 0`; the tail is bounded by
`(ε/3) * (1 - Q_{1,t}) ≤ ε/3`, since its weights are non-negative and their total is at most
the total mass `1 - Q_{1,t}`; and the leftover `L * Q_{1,t} → 0`.  Hence
`|corrSum a D t - L| < ε` for all large `t`. -/
theorem weightedAvg_tendsto
    (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1)
    (hM : Tendsto (fun s => incrSum D s) atTop (𝓝 L))
    (hQ : ∀ U : ℕ, Tendsto (fun t => prodFrom a (U + 1) t) atTop (𝓝 0)) :
    Tendsto (corrSum a D) atTop (𝓝 L) := by
  rw [Metric.tendsto_atTop]
  intro ε hε
  have hε3 : 0 < ε / 3 := by positivity
  obtain ⟨U, hU⟩ := Metric.tendsto_atTop.1 hM (ε / 3) hε3
  set C : ℝ := ∑ s ∈ Finset.range U, |incrSum D (s + 1) - L| with hC
  have hCnonneg : 0 ≤ C := by
    rw [hC]
    exact Finset.sum_nonneg (fun s _ => abs_nonneg _)
  have hx_bound : ∀ s ∈ Finset.range U, |incrSum D (s + 1) - L| ≤ C := by
    intro s hs
    rw [hC]
    exact Finset.single_le_sum (f := fun s => |incrSum D (s + 1) - L|) (fun s _ => abs_nonneg _) hs
  have hhead_mass : Tendsto (fun t => ∑ s ∈ Finset.range U, wgt a s t) atTop (𝓝 0) := by
    have hEq : ∀ᶠ t in atTop,
        (∑ s ∈ Finset.range U, wgt a s t) = prodFrom a (U + 1) t - prodFrom a 1 t := by
      filter_upwards [eventually_atTop.2 ⟨U + 1, fun t ht => by omega⟩] with t ht
      exact mass_head t U (by omega)
    have hEq' : (fun t => ∑ s ∈ Finset.range U, wgt a s t) =ᶠ[atTop]
        (fun t => prodFrom a (U + 1) t - prodFrom a 1 t) := hEq
    have hsub : Tendsto (fun t => prodFrom a (U + 1) t - prodFrom a 1 t) atTop (𝓝 0) := by
      simpa using (hQ U).sub (hQ 0)
    exact hsub.congr' hEq'.symm
  obtain ⟨N₁, hN₁⟩ := Metric.tendsto_atTop.1 hhead_mass (ε / (3 * (C + 1))) (by positivity)
  have hQ0 : Tendsto (fun t => prodFrom a 1 t) atTop (𝓝 0) := hQ 0
  obtain ⟨N₂, hN₂⟩ := Metric.tendsto_atTop.1 hQ0 (ε / (3 * (|L| + 1))) (by positivity)
  refine ⟨max (U + 1) (max N₁ N₂), fun t ht => ?_⟩
  have hN₁t : N₁ ≤ t :=
    le_trans (le_trans (le_max_left N₁ N₂) (le_max_right (U + 1) (max N₁ N₂))) ht
  have hN₂t : N₂ ≤ t :=
    le_trans (le_trans (le_max_right N₁ N₂) (le_max_right (U + 1) (max N₁ N₂))) ht
  have hUt : U < t := by omega
  have hhead_nonneg : 0 ≤ ∑ s ∈ Finset.range U, wgt a s t :=
    Finset.sum_nonneg (fun s _ => wgt_nonneg ha0 ha1 s t)
  have hhead_mass_lt : (∑ s ∈ Finset.range U, wgt a s t) < ε / (3 * (C + 1)) := by
    have h := hN₁ t hN₁t
    rwa [Real.dist_eq, sub_zero, abs_of_nonneg hhead_nonneg] at h
  have hQt_nonneg' : 0 ≤ prodFrom a 1 t := prodFrom_nonneg' ha0 ha1 1 t
  have hQt_lt : prodFrom a 1 t < ε / (3 * (|L| + 1)) := by
    have h := hN₂ t hN₂t
    rwa [Real.dist_eq, sub_zero, abs_of_nonneg hQt_nonneg'] at h
  have hQt_nonneg : 0 ≤ prodFrom a 1 t := hQt_nonneg'
  have hdecomp : (∑ s ∈ Finset.range (t - 1), wgt a s t * incrSum D (s + 1)) - L
      = (∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L))
          - L * prodFrom a 1 t := by
    have h1 : (∑ s ∈ Finset.range (t - 1), wgt a s t * incrSum D (s + 1))
        = (∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L))
            + (∑ s ∈ Finset.range (t - 1), wgt a s t) * L := by
      rw [show (∑ s ∈ Finset.range (t - 1), wgt a s t) * L
            = ∑ s ∈ Finset.range (t - 1), wgt a s t * L by
          rw [mul_comm, Finset.mul_sum]
          exact Finset.sum_congr rfl (fun s _ => by ring)]
      rw [← Finset.sum_add_distrib]
      refine Finset.sum_congr rfl fun s hs => ?_
      ring
    rw [h1, mass_total t]
    ring
  have habs1 : |∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L)|
      ≤ ∑ s ∈ Finset.range (t - 1), wgt a s t * |incrSum D (s + 1) - L| := by
    calc |∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L)|
        ≤ ∑ s ∈ Finset.range (t - 1), |wgt a s t * (incrSum D (s + 1) - L)| :=
          Finset.abs_sum_le_sum_abs _ _
      _ = ∑ s ∈ Finset.range (t - 1), wgt a s t * |incrSum D (s + 1) - L| := by
          refine Finset.sum_congr rfl fun s hs => ?_
          rw [abs_mul, abs_of_nonneg (wgt_nonneg ha0 ha1 s t)]
  have hhead_bound : (∑ s ∈ Finset.range U, wgt a s t * |incrSum D (s + 1) - L|)
      ≤ C * (∑ s ∈ Finset.range U, wgt a s t) := by
    calc ∑ s ∈ Finset.range U, wgt a s t * |incrSum D (s + 1) - L|
        ≤ ∑ s ∈ Finset.range U, wgt a s t * C := by
          refine Finset.sum_le_sum fun s hs => ?_
          exact mul_le_mul_of_nonneg_left (hx_bound s hs) (wgt_nonneg ha0 ha1 s t)
      _ = C * ∑ s ∈ Finset.range U, wgt a s t := by
          rw [Finset.mul_sum]
          exact Finset.sum_congr rfl (fun s _ => by ring)
  have htail_bound : (∑ s ∈ Finset.range (t - 1 - U),
        wgt a (U + s) t * |incrSum D (U + s + 1) - L|)
      ≤ (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t) := by
    calc ∑ s ∈ Finset.range (t - 1 - U), wgt a (U + s) t * |incrSum D (U + s + 1) - L|
        ≤ ∑ s ∈ Finset.range (t - 1 - U), wgt a (U + s) t * (ε / 3) := by
          refine Finset.sum_le_sum fun s hs => ?_
          have hx : |incrSum D (U + s + 1) - L| ≤ ε / 3 := by
            have h := hU (U + s + 1) (by omega)
            exact le_of_lt (by rwa [Real.dist_eq] at h)
          exact mul_le_mul_of_nonneg_left hx (wgt_nonneg ha0 ha1 (U + s) t)
      _ = (ε / 3) * ∑ s ∈ Finset.range (t - 1 - U), wgt a (U + s) t := by
          rw [Finset.mul_sum]
          exact Finset.sum_congr rfl (fun s _ => by ring)
      _ ≤ (ε / 3) * ∑ s ∈ Finset.range (t - 1), wgt a s t := by
          apply mul_le_mul_of_nonneg_left _ (by positivity)
          have hsplit := mass_split (a := a) t U hUt
          have hhead_nonneg : 0 ≤ ∑ s ∈ Finset.range U, wgt a s t :=
            Finset.sum_nonneg (fun s _ => wgt_nonneg ha0 ha1 s t)
          linarith
  have hsum_bound : (∑ s ∈ Finset.range (t - 1), wgt a s t * |incrSum D (s + 1) - L|)
      ≤ C * (∑ s ∈ Finset.range U, wgt a s t) + (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t) := by
    rw [sum_split (fun s => wgt a s t * |incrSum D (s + 1) - L|) t U hUt]
    exact add_le_add hhead_bound htail_bound
  have hmain : |corrSum a D t - L|
      ≤ C * (∑ s ∈ Finset.range U, wgt a s t) + (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t)
        + |L| * prodFrom a 1 t := by
    calc |corrSum a D t - L|
        = |(∑ s ∈ Finset.range (t - 1), wgt a s t * incrSum D (s + 1)) - L| := by
            rw [corrSum_eq_weighted' t]
      _ = |(∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L))
            - L * prodFrom a 1 t| := by rw [hdecomp]
      _ ≤ |∑ s ∈ Finset.range (t - 1), wgt a s t * (incrSum D (s + 1) - L)|
            + |L * prodFrom a 1 t| := abs_sub _ _
      _ ≤ (∑ s ∈ Finset.range (t - 1), wgt a s t * |incrSum D (s + 1) - L|)
            + |L * prodFrom a 1 t| := add_le_add habs1 (le_refl _)
      _ ≤ (∑ s ∈ Finset.range (t - 1), wgt a s t * |incrSum D (s + 1) - L|)
            + |L| * prodFrom a 1 t := by
          rw [abs_mul, abs_of_nonneg hQt_nonneg]
      _ ≤ C * (∑ s ∈ Finset.range U, wgt a s t) + (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t)
            + |L| * prodFrom a 1 t := add_le_add hsum_bound (le_refl _)
  have h1 : C * (∑ s ∈ Finset.range U, wgt a s t) < ε / 3 := by
    rcases lt_or_eq_of_le hCnonneg with hCpos | hC0
    · have hmul : C * (∑ s ∈ Finset.range U, wgt a s t) < C * (ε / (3 * (C + 1))) := by
        gcongr
      have hfrac : C * (ε / (3 * (C + 1))) ≤ ε / 3 := by
        have hC1 : 0 < C + 1 := by positivity
        have hratio : C / (C + 1) ≤ 1 := by
          rw [div_le_one hC1]
          nlinarith [hCnonneg]
        calc C * (ε / (3 * (C + 1))) = (C / (C + 1)) * (ε / 3) := by
                field_simp
          _ ≤ 1 * (ε / 3) := mul_le_mul_of_nonneg_right hratio (by positivity)
          _ = ε / 3 := by ring
      linarith
    · have hC0' : C = 0 := hC0.symm
      rw [hC0', zero_mul]
      positivity
  have h2 : (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t) ≤ ε / 3 := by
    rw [mass_total t]
    have hle : 1 - prodFrom a 1 t ≤ 1 := by linarith
    calc (ε / 3) * (1 - prodFrom a 1 t) = (1 - prodFrom a 1 t) * (ε / 3) := by ring
      _ ≤ 1 * (ε / 3) := mul_le_mul_of_nonneg_right hle (by positivity)
      _ = ε / 3 := by ring
  have h3 : |L| * prodFrom a 1 t < ε / 3 := by
    rcases lt_or_eq_of_le (abs_nonneg L) with hLpos | hL0
    · have hmul : |L| * prodFrom a 1 t < |L| * (ε / (3 * (|L| + 1))) := by
        gcongr
      have hfrac : |L| * (ε / (3 * (|L| + 1))) ≤ ε / 3 := by
        have hL1 : 0 < |L| + 1 := by positivity
        have hratio : |L| / (|L| + 1) ≤ 1 := by
          rw [div_le_one hL1]
          nlinarith [abs_nonneg L]
        calc |L| * (ε / (3 * (|L| + 1))) = (|L| / (|L| + 1)) * (ε / 3) := by
                field_simp
          _ ≤ 1 * (ε / 3) := mul_le_mul_of_nonneg_right hratio (by positivity)
          _ = ε / 3 := by ring
      linarith
    · have hL0' : |L| = 0 := hL0.symm
      rw [hL0', zero_mul]
      positivity
  have hlt : C * (∑ s ∈ Finset.range U, wgt a s t) + (ε / 3) * (∑ s ∈ Finset.range (t - 1), wgt a s t)
        + |L| * prodFrom a 1 t < ε := by linarith
  rw [Real.dist_eq]
  exact lt_of_le_of_lt hmain hlt

/-- **The bias-correction term converges to `L`** — `weightedAvg_tendsto` applied to `corrSum`,
so the weighted-average convergence is no longer an assumption.

Given `0 ≤ a u ≤ 1`, `incrSum D → L` (the unweighted partial sums `M_t = ∑_{s<t} D_s`
converge), and every tail contraction product `Q_{U+1,t} = prodFrom a (U+1) t → 0` for fixed
`U`, the bias-correction term `corrSum a D` also converges to `L`.  This is the deterministic
input behind `S_t = M_t - corrSum a D → 0`: with `M_t → L` and `corrSum a D → L`, the
weighted-average correction in the pathwise recursion vanishes, which is one of the two
ingredients needed for the stochastic neighbourhood limsup. -/
theorem corrSum_tendsto_of_weightedAvg
    (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1)
    (hM : Tendsto (fun s => incrSum D s) atTop (𝓝 L))
    (hQ : ∀ U : ℕ, Tendsto (fun t => prodFrom a (U + 1) t) atTop (𝓝 0)) :
    Tendsto (corrSum a D) atTop (𝓝 L) :=
  weightedAvg_tendsto ha0 ha1 hM hQ

/-- The previous hypothesis-only form of the same statement, kept for compatibility: if the
weighted average `corrSum a D` is *assumed* to converge to `L`, then so does `corrSum a D`
(the two are definitionally equal by `corrSum_eq_weighted`). -/
theorem corrSum_tendsto_of_weightedAvg_avg
    (hAvg : Tendsto (fun t => ∑ s ∈ Finset.range (t - 1), (a (s + 1) * prodFrom a (s + 2) t) * incrSum D (s + 1)) atTop (𝓝 L)) :
    Tendsto (corrSum a D) atTop (𝓝 L) := by
  simpa [corrSum_eq_weighted] using hAvg

/-- **Deterministic comparison behind the stochastic neighbourhood limsup** (the pathwise
recursion induction `Z_t ≤ noiseSum t + Q_{0,t} Z_0`).

If `V` obeys the perturbed recursion `V_{t+1} ≤ (1-a_t) V_t + b_t + D_t` and `u` obeys the
homogeneous recursion `u_{t+1} = (1-a_t) u_t + b_t`, then with `Z_t := V_t - u_t` one has
`Z_t ≤ noiseSum a D t + prodFrom a 0 t * Z_0` for every `t`: the deviation of `V` from `u`
is bounded by the accumulated (discounted) noise `noiseSum a D` plus the initial deviation
discounted by the contraction product `Q_{0,t} = prodFrom a 0 t`.

This is the deterministic half of the assembly used in the file header: together with
`corrSum_tendsto_of_weightedAvg` (which gives `noiseSum = incrSum - corrSum → L - L = 0`
when the unweighted partial sums converge) and `biasRecursion_tendsto_radius_noise`
(the deterministic radius `4B²/μsc²`), these are the deterministic inputs to the final
limsup step `limsup_t V_t ≤ 4B²/μsc²`.
The *stochastic* statement additionally needs the a.s. convergence of the unweighted
martingale `M_t = ∑_{s<t} D_s` (hypothesis `hM_conv`, not derivable from the
conditional-expectation bound alone) and the probability/filtration layer, which this
deterministic file does not contain.
-/
theorem recursion_bound
    (ha1 : ∀ u, a u ≤ 1)
    (V u b : ℕ → ℝ)
    (hrec : ∀ t, V (t + 1) ≤ (1 - a t) * V t + b t + D t)
    (hu : ∀ t, u (t + 1) = (1 - a t) * u t + b t) :
    ∀ t, (V - u) t ≤ noiseSum a D t + prodFrom a 0 t * (V - u) 0 := by
  intro t
  induction t with
  | zero =>
      simp [noiseSum, prodFrom]
  | succ t ih =>
      have hZ : V (t + 1) - u (t + 1) ≤ (1 - a t) * (V t - u t) + D t := by
        have h1 := hrec t
        have h2 := hu t
        calc V (t + 1) - u (t + 1)
            ≤ ((1 - a t) * V t + b t + D t) - u (t + 1) := by linarith
          _ = (1 - a t) * V t + b t + D t - ((1 - a t) * u t + b t) := by rw [h2]
          _ = (1 - a t) * (V t - u t) + D t := by ring
      have hZ' : (V - u) (t + 1) ≤ (1 - a t) * (V - u) t + D t := by
        simpa only [Pi.sub_apply] using hZ
      have hstep : (1 - a t) * (noiseSum a D t + prodFrom a 0 t * (V - u) 0) + D t
          = noiseSum a D (t + 1) + prodFrom a 0 (t + 1) * (V - u) 0 := by
        rw [noiseSum_succ a D t, prodFrom_succ_last a (by omega : 0 ≤ t)]
        ring
      calc (V - u) (t + 1)
          ≤ (1 - a t) * (V - u) t + D t := hZ'
        _ ≤ (1 - a t) * (noiseSum a D t + prodFrom a 0 t * (V - u) 0) + D t := by
          exact add_le_add (mul_le_mul_of_nonneg_left ih (sub_nonneg.mpr (ha1 t))) (le_refl (D t))
        _ = noiseSum a D (t + 1) + prodFrom a 0 (t + 1) * (V - u) 0 := hstep

end LeanFormalization

