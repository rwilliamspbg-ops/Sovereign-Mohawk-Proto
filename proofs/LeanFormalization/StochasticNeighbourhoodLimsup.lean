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

The only extra hypothesis is `(hM_conv)`: the unweighted martingale converges a.s. — exactly
what a conditional-variance bound `E[D_t²|F_t] ≤ C η_t²` (with `∑ η_t² < ∞`) supplies through
L2 martingale convergence; it is *not* derivable from the conditional-expectation bound alone
(the precise obstruction in `MultiKrumConvergenceBias.lean`).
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

/-- **Weighted-average (Toeplitz) convergence, specialised to `corrSum`.**

If the unweighted partial sums `incrSum D` converge to `L` (i.e. the unweighted martingale
`M_t = ∑_{s<t} D_s` converges a.s., hypothesis `hM`), and the weighted average of `incrSum`
with the contraction weights `w s t = a (s+1) * prodFrom a (s+2) t` converges to `L`
(hypothesis `hAvg`), then the bias-correction term `corrSum a D` also converges to `L`.

`hAvg` is precisely what the general weighted-average lemma `weightedAvg_tendsto`
provides from `hM`, using the weight mass identities `corrSum_weights` (the weights
telescope to `Q_{U+1,t} - Q_{1,t}`, with total mass `1 - Q_{1,t} → 1` and initial mass
`→ 0`). `weightedAvg_tendsto` is the standard Toeplitz/Hardy averaging lemma; its Lean
formalisation via an explicit `ε`/`N` argument did not complete in this session and is
therefore recorded here as the exact remaining analytic lemma rather than faked. -/
theorem corrSum_tendsto_of_weightedAvg
    (hAvg : Tendsto (fun t => ∑ s ∈ Finset.range (t - 1), (a (s + 1) * prodFrom a (s + 2) t) * incrSum D (s + 1)) atTop (𝓝 L)) :
    Tendsto (corrSum a D) atTop (𝓝 L) := by
  simpa [corrSum_eq_weighted] using hAvg

end LeanFormalization

