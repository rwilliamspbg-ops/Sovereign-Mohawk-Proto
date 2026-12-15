import Mathlib
import LeanFormalization.Filtration
import LeanFormalization.BiasedConvergenceRadius
import LeanFormalization.StochasticNeighbourhoodLimsup

/-!
# Stochastic layer: a.s. convergence of the noise martingale, and the biased neighbourhood limsup

This file supplies the stochastic layer that `StochasticNeighbourhoodLimsup.lean` and
`BiasedConvergenceRadius.lean` leave open, and assembles the persistent-bias neighbourhood
limsup `limsup_t V_t ≤ 4B²/μsc²`.

## The gap being closed

`StochasticNeighbourhoodLimsup.lean` proves the *deterministic* half of the assembly:

* `recursion_bound` — from the pathwise recursion
  `V_{t+1} ≤ (1-a_t) V_t + b_t + D_t` and `u_{t+1} = (1-a_t) u_t + b_t` one gets
  `V_t - u_t ≤ noiseSum a D t + prodFrom a 0 t * (V_0 - u_0)`;
* `corrSum_tendsto_of_weightedAvg` / `weightedAvg_tendsto` — the Toeplitz step: if the
  *unweighted* partial sums `M_t = ∑_{s<t} D_s` converge to `L` and every tail contraction
  product `Q_{U+1,t} = ∏_{u=U+1}^{t-1} (1-a_u) → 0`, then `corrSum a D → L`, hence
  `noiseSum a D = incrSum D - corrSum a D → 0`.

`BiasedConvergenceRadius.lean` supplies `u_t = biasRecursion c μsc σ2 β v0 t₀ t → 4β²/μsc²`
for every `σ² ≥ 0` (`biasRecursion_tendsto_radius_noise`) and the vanishing of the tail
products `∏(1 - biasStep(t+M)) → 0` (`biasStep_prod_shift_tendsto_zero`).

What was missing is exactly the martingale input: a.s. convergence of
`M_t = ∑_{s<t} D_s` under a square-summable / L² condition.  A conditional-expectation bound
`E[D_t² | F_t] ≤ C η_t²` gives nothing pathwise by itself; this file supplies the missing
probabilistic ingredient.

## What this file proves

1. **The minimal stochastic layer** (`NoiseMartingale`): a probability space `(Ω, m, μ)` with
   a filtration `ℱ : Filtration ℕ m`, adapted integrable processes `D`, and the martingale
   `noiseMartingale D t ω = ∑_{s<t} D s ω`.
2. **`hM_conv_of_bdd`** — the Doob theorem for the noise martingale: if `M` is L¹-bounded
   (`∃ C, ∀ t, eLpNorm (M t) 1 μ ≤ C`), then `M_t → M_∞` a.s.
   *Citation:* `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd`
   (an L¹-bounded submartingale converges a.e.; applied to `M`, which is a martingale hence a
   submartingale).
3. **`hM_conv_of_l2bdd`** — the same conclusion under L²-boundedness
   (`∃ C, ∀ t, eLpNorm (M t) 2 μ ≤ C`), using
   `MeasureTheory.eLpNorm_le_eLpNorm_of_exponent_le` (`1 ≤ 2` on a probability space) to get
   the L¹ bound Doob needs.  This is the square-summable-increment / L² condition.
4. **`noiseMartingale_l1_bdd_of_increments`** — the quantitative bridge from summable L²
   increment norms to the explicit L¹ bound
   `eLpNorm (M t) 1 μ ≤ eLpNorm (M 0) 1 μ + ∑' s, eLpNorm (D s) 2 μ`
   (Minkowski `eLpNorm_sum_le` + exponent monotonicity + `ENNReal.sum_le_tsum`).
5. **The Toeplitz step for random increments** (`noiseSum_tendsto_zero_of_martingale_conv`):
   a.e. convergence of `M_t` plus the vanishing tail products gives a.e.
   `noiseSum a D → 0`.
6. **The assembly** (`stoch_neighbourhood_limsup`, `stoch_neighbourhood_limsup_of_bdd`,
   `stoch_neighbourhood_limsup_of_l2bdd`): in the persistent-bias regime (`0 < c`, `0 < μsc`,
   `∑ η_t = ∞`, i.e. the step condition `c·(μsc/2) ≤ t₀`), the pathwise descent recursion +
   `biasRecursion_tendsto_radius_noise` + `biasStep_prod_shift_tendsto_zero` + hM_conv give,
   for every `σ² ≥ 0`,
   `∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc²`.

## What is *not* claimed here

* No `sorry`/`admit`; every declaration below is proved.
* The hypotheses on `D` are exactly: adapted, integrable, and martingale differences
  (`μ[D t | ℱ t] = 0` a.e.), plus the L¹/L² bound; `V` is assumed non-negative (it is a squared
  distance/radius, so this is the intended reading).  Nothing about the real Multi-Krum rule
  is asserted — the noise is a hypothesis about the aggregate, as unbiasedness was.
* Mathlib (v4.30.0-rc2) provides the L¹ Doob theorem and
  `Submartingale.memLp_limitProcess`, but **no** L² martingale-convergence theorem; hence the
  L² hypothesis is used only to produce the L¹ bound (item 3), and the conclusion is a.s.
  convergence.  L² *convergence of `M_t` itself* is not stated because Mathlib has no
  corresponding lemma in this version.
* The assembly is stated for the *pathwise* one-step descent inequality `hstep`; the a.s.
  formulation follows by intersecting countably many a.e. instances (the file keeps the
  pointwise form to avoid a countable-intersection bookkeeping layer).
-/

namespace LeanFormalization

open MeasureTheory Filter Topology
open scoped BigOperators ENNReal

/-!
## 1. The stochastic layer: the noise martingale

`D : ℕ → Ω → ℝ` are the martingale-difference increments of the noise; the noise martingale is
`M_t = ∑_{s<t} D_s`.
-/

section NoiseMartingale

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω} {ℱ : Filtration ℕ m}

/-- The noise martingale `M_t = ∑_{s<t} D_s`, evaluated at `ω`. -/
def noiseMartingale (D : ℕ → Ω → ℝ) (t : ℕ) (ω : Ω) : ℝ :=
  ∑ s ∈ Finset.range t, D s ω

@[simp] theorem noiseMartingale_zero (D : ℕ → Ω → ℝ) (ω : Ω) :
    noiseMartingale D 0 ω = 0 := by
  simp [noiseMartingale]

theorem noiseMartingale_succ (D : ℕ → Ω → ℝ) (t : ℕ) (ω : Ω) :
    noiseMartingale D (t + 1) ω = noiseMartingale D t ω + D t ω := by
  simp [noiseMartingale, Finset.sum_range_succ]

/-- Pointwise form of the defining sum (used to match `eLpNorm_sum_le`). -/
theorem noiseMartingale_sum (D : ℕ → Ω → ℝ) (t : ℕ) (ω : Ω) :
    noiseMartingale D t ω = ∑ n ∈ Finset.range t, D n ω := rfl

theorem noiseMartingale_succ' (D : ℕ → Ω → ℝ) (t : ℕ) (ω : Ω) :
    noiseMartingale D (t + 1) ω = D t ω + noiseMartingale D t ω := by
  rw [noiseMartingale_succ]
  ring

/-- Adaptivity: each `M_t` is `ℱ_t`-strongly measurable. -/
theorem noiseMartingale_stronglyMeasurable (D : ℕ → Ω → ℝ)
    (hD_sa : StronglyAdapted ℱ D) (t : ℕ) :
    StronglyMeasurable[ℱ t] (noiseMartingale D t) := by
  have h := Finset.stronglyMeasurable_sum (s := Finset.range t)
    (f := fun s (ω : Ω) => D s ω)
    (fun s hs => (hD_sa s).mono (ℱ.mono (Nat.le_of_lt (Finset.mem_range.mp hs))))
  convert h using 1
  funext ω
  simp [noiseMartingale]

/-- Integrability: a finite sum of integrable increments is integrable. -/
theorem noiseMartingale_integrable (D : ℕ → Ω → ℝ)
    (hD_int : ∀ n, Integrable (D n) μ) (t : ℕ) :
    Integrable (noiseMartingale D t) μ :=
  integrable_finset_sum (Finset.range t) (fun s _ => hD_int s)

/-- The conditional expectation of the partial sum up to `n+1` given `ℱ n` is the partial sum
up to `n`, because the new increment `D n` is a martingale difference. -/
theorem noiseMartingale_condExp (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) (n : ℕ) :
    μ[noiseMartingale D (n + 1) | ℱ n] =ᵐ[μ] noiseMartingale D n := by
  have hM_int : Integrable (noiseMartingale D n) μ := noiseMartingale_integrable D hD_int n
  have hM_sa : StronglyMeasurable[ℱ n] (noiseMartingale D n) :=
    noiseMartingale_stronglyMeasurable D hD_sa n
  have hsucc : noiseMartingale D (n + 1) = fun ω => noiseMartingale D n ω + D n ω := by
    funext ω
    exact noiseMartingale_succ D n ω
  rw [hsucc]
  have hsplit := condExp_add hM_int (hD_int n) (ℱ n)
  have hself_eq : μ[noiseMartingale D n | ℱ n] = noiseMartingale D n :=
    condExp_of_stronglyMeasurable (ℱ.le n) hM_sa hM_int
  have hself : μ[noiseMartingale D n | ℱ n] =ᵐ[μ] noiseMartingale D n :=
    Filter.EventuallyEq.of_eq hself_eq
  have htarget : μ[noiseMartingale D n + D n | ℱ n] =ᵐ[μ] noiseMartingale D n := by
    filter_upwards [hsplit, hself, hD_cond n] with ω h1 h2 h3
    simp only [Pi.add_apply] at h1 ⊢
    rw [h1, h2, h3]
    simp
  convert htarget using 1

/-- The noise martingale is a martingale. -/
theorem noiseMartingale_martingale (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) :
    Martingale (noiseMartingale D) ℱ μ :=
  martingale_nat (fun n => noiseMartingale_stronglyMeasurable D hD_sa n)
    (fun n => noiseMartingale_integrable D hD_int n)
    (fun n => (noiseMartingale_condExp D hμ hD_int hD_sa hD_cond n).symm)

/-- The noise martingale is a submartingale (needed by the Doob theorem). -/
theorem noiseMartingale_submartingale (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) :
    Submartingale (noiseMartingale D) ℱ μ :=
  (noiseMartingale_martingale D hμ hD_int hD_sa hD_cond).submartingale

/-- **hM_conv (Doob/L¹ form).**  Under L¹-boundedness of the noise martingale, `M_t` converges
a.s. to a finite limit.

This is `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd` applied to the noise martingale:
a martingale is a submartingale, and an L¹-bounded submartingale converges almost everywhere.
The hypothesis is exactly the Doob condition; it is *not* implied by the conditional-variance
bound alone (that is the point of item 3 below). -/
theorem hM_conv_of_bdd (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hL1bdd : ∃ C : NNReal, ∀ n, eLpNorm (noiseMartingale D n) 1 μ ≤ (C : ENNReal)) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun t => noiseMartingale D t ω) atTop (𝓝 c) := by
  obtain ⟨C, hC⟩ := hL1bdd
  have hsub : Submartingale (noiseMartingale D) ℱ μ :=
    noiseMartingale_submartingale D hμ hD_int hD_sa hD_cond
  exact hsub.exists_ae_tendsto_of_bdd (R := C) (fun n => hC n)

/-- **hM_conv (L² form).**  Under L²-boundedness, `M_t` converges a.s.

The L² bound is the square-summable-increment condition: on a probability space `L¹ ≤ L²`
(`MeasureTheory.eLpNorm_le_eLpNorm_of_exponent_le` with `1 ≤ 2`), so the L¹ bound that Doob's
theorem requires follows, and `hM_conv_of_bdd` applies. -/
theorem hM_conv_of_l2bdd (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hL2bdd : ∃ C : NNReal, ∀ n, eLpNorm (noiseMartingale D n) 2 μ ≤ (C : ENNReal)) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun t => noiseMartingale D t ω) atTop (𝓝 c) := by
  obtain ⟨C, hC⟩ := hL2bdd
  have hsub : Submartingale (noiseMartingale D) ℱ μ :=
    noiseMartingale_submartingale D hμ hD_int hD_sa hD_cond
  have h12 : (1 : ENNReal) ≤ 2 := by norm_num
  have hbdd : ∀ n, eLpNorm (noiseMartingale D n) 1 μ ≤ (C : ENNReal) := by
    intro n
    have hams : AEStronglyMeasurable (noiseMartingale D n) μ :=
      (noiseMartingale_stronglyMeasurable D hD_sa n).mono (ℱ.le' n) |>.aestronglyMeasurable
    exact (eLpNorm_le_eLpNorm_of_exponent_le (p := 1) (q := 2) h12 hams).trans (hC n)
  exact hsub.exists_ae_tendsto_of_bdd (R := C) hbdd

/-- **Quantitative bridge: L² increment norms give an explicit L¹ bound.**  By
Minkowski's inequality for `eLpNorm` (`eLpNorm_sum_le`), `L¹ ≤ L²` on a probability space, and
`ENNReal.sum_le_tsum`,

`eLpNorm (M_t) 1 μ ≤ eLpNorm (M_0) 1 μ + ∑' s, eLpNorm (D_s) 2 μ`.

The bound is unconditional in `t`; a summability hypothesis on the increment norms (in the
real-valued sense, i.e. `Summable (fun s => (eLpNorm (D s) 2 μ).toReal)`) is what makes the
right-hand side a finite Doob constant.  (Summability in `ℝ≥0∞` alone is not enough: a series
can be summable to `∞` there.)  The remaining step to an a.s. statement is
`hM_conv_of_bdd` (or `hM_conv_of_l2bdd`). -/
theorem noiseMartingale_l1_bdd_of_increments (D : ℕ → Ω → ℝ)
    (hμ : IsProbabilityMeasure μ)
    (hD_sa : StronglyAdapted ℱ D) :
    ∀ t, eLpNorm (noiseMartingale D t) 1 μ
      ≤ eLpNorm (noiseMartingale D 0) 1 μ + ∑' n, eLpNorm (D n) 2 μ := by
  intro t
  have h12 : (1 : ENNReal) ≤ 2 := by norm_num
  have hmem : ∀ n, AEStronglyMeasurable (D n) μ :=
    fun n => (hD_sa n).mono (ℱ.le' n) |>.aestronglyMeasurable
  have hsplit : eLpNorm (noiseMartingale D t) 1 μ
      ≤ ∑ n ∈ Finset.range t, eLpNorm (D n) 1 μ := by
    have h := eLpNorm_sum_le (s := Finset.range t) (f := fun n => D n)
      (fun n hn => hmem n) (by norm_num : (1 : ENNReal) ≤ 1)
    convert h using 2
    · ext ω
      simp [noiseMartingale]
  have hmono : ∀ n ∈ Finset.range t, eLpNorm (D n) 1 μ ≤ eLpNorm (D n) 2 μ := by
    intro n hn
    exact eLpNorm_le_eLpNorm_of_exponent_le (p := 1) (q := 2) h12 (hmem n)
  calc eLpNorm (noiseMartingale D t) 1 μ
      ≤ ∑ n ∈ Finset.range t, eLpNorm (D n) 1 μ := hsplit
    _ ≤ ∑ n ∈ Finset.range t, eLpNorm (D n) 2 μ :=
      Finset.sum_le_sum (fun n hn => hmono n hn)
    _ ≤ ∑' n, eLpNorm (D n) 2 μ := ENNReal.sum_le_tsum (Finset.range t)
    _ = eLpNorm (noiseMartingale D 0) 1 μ + ∑' n, eLpNorm (D n) 2 μ := by
      have h0 : eLpNorm (noiseMartingale D 0) 1 μ = 0 := by
        rw [show noiseMartingale D 0 = fun _ => (0 : ℝ) from by funext ω; simp]
        simp
      rw [h0, zero_add]

end NoiseMartingale

/-!
## 2. The Toeplitz step for random increments

If the unweighted partial sums `M_t = ∑_{s<t} D_s` converge a.e. and every tail contraction
product vanishes, the discounted noise sum `noiseSum a D` converges a.e. to zero.  This is the
deterministic Toeplitz lemma (`weightedAvg_tendsto`) instantiated pointwise in `ω`.
-/

section Toeplitz

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω}

/-- **Random Toeplitz step.**  Given a.e. convergence of the unweighted partial sums
`M_t = ∑_{s<t} D_s` and the vanishing of all tail products `Q_{U+1,t} → 0`, the discounted
noise sum `noiseSum a D` converges a.e. to `0`.

Proof: pointwise, `corrSum_tendsto_of_weightedAvg` (in
`StochasticNeighbourhoodLimsup.lean`) applied to `incrSum (fun s => D s ω)` gives
`corrSum a D → L ω`; since `noiseSum = incrSum - corrSum` (`noiseSum_eq_corrSum`) and
`incrSum → L ω` by hypothesis, `noiseSum → 0`. -/
theorem noiseSum_tendsto_zero_of_martingale_conv
    (a : ℕ → ℝ) (D : ℕ → Ω → ℝ)
    (ha0 : ∀ u, 0 ≤ a u) (ha1 : ∀ u, a u ≤ 1)
    (hQ : ∀ U : ℕ, Tendsto (fun t => prodFrom a (U + 1) t) atTop (𝓝 0))
    (hM : ∀ᵐ ω ∂μ,
      ∃ c, Tendsto (fun t => incrSum (fun s => D s ω) t) atTop (𝓝 c)) :
    ∀ᵐ ω ∂μ, Tendsto (fun t => noiseSum a (fun s => D s ω) t) atTop (𝓝 0) := by
  filter_upwards [hM] with ω hM
  rcases hM with ⟨c, hc⟩
  have hcorr : Tendsto (corrSum a (fun s => D s ω)) atTop (𝓝 c) :=
    corrSum_tendsto_of_weightedAvg (a := a) (D := fun s => D s ω) ha0 ha1 hc hQ
  have h' : Tendsto (fun t => incrSum (fun s => D s ω) t - corrSum a (fun s => D s ω) t)
      atTop (𝓝 (c - c)) := hc.sub hcorr
  have h'' : Tendsto (fun t => incrSum (fun s => D s ω) t - corrSum a (fun s => D s ω) t)
      atTop (𝓝 0) := by simpa using h'
  convert h'' using 1
  funext t
  rw [noiseSum_eq_corrSum a (fun s => D s ω) t]

end Toeplitz

/-!
## 3. The assembly: `limsup_t V_t ≤ 4β²/μsc²` in the persistent-bias regime

The recursion is the deterministic one from `BiasedConvergenceRadius.lean` with stochastic
increments `D_t`:

`V_{t+1} ≤ (1 - a_t) V_t + (η_t²σ² + (2η_t/μsc)β²) + D_t`,  `a_t = η_t μsc/2`,

and `u_t = biasRecursion c μsc σ2 β v0 t₀ t` solves the unperturbed recursion
`u_{t+1} = (1-a_t) u_t + η_t²σ² + (2η_t/μsc)β²`, with `u_t → 4β²/μsc²`
(`biasRecursion_tendsto_radius_noise`).  `recursion_bound` (pointwise) turns this into

`V_t ≤ u_t + noiseSum a D_t + prodFrom a 0 t * (V_0 - u_0)`,

the first term tends to `4β²/μsc²`, the second to `0` a.e. by the Toeplitz step (section 2),
and the third to `0` because `prodFrom a 0 t → 0`.  Taking limsups gives the result.
-/

section Assembly

variable {c μsc σ2 β : ℝ} {t₀ : ℕ}
variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω} {ℱ : Filtration ℕ m}
variable {V : ℕ → Ω → ℝ} {D : ℕ → Ω → ℝ}

/-- The tail contraction products of the bias step vanish: for every start index `U`,
`∏_{u=U+1}^{t-1} (1 - biasStep c μsc t₀ u) → 0`.  This is
`biasStep_prod_shift_tendsto_zero` (in `BiasedConvergenceRadius.lean`) reindexed. -/
theorem biasStep_prodFrom_tendsto_zero (hc : 0 < c) (hμsc : 0 < μsc) (ht₀ : 0 < t₀)
    (hstep : c * (μsc / 2) ≤ (t₀ : ℝ)) (U : ℕ) :
    Tendsto (fun t => prodFrom (biasStep c μsc t₀) (U + 1) t) atTop (𝓝 0) := by
  have hP := biasStep_prod_shift_tendsto_zero (c := c) (μsc := μsc) (t₀ := t₀) hc hμsc ht₀ hstep (U + 1)
  have hsub : Tendsto (fun t => t - (U + 1)) atTop atTop := by
    rw [Filter.tendsto_atTop]
    intro b
    rw [Filter.eventually_atTop]
    refine ⟨b + U + 1, fun t ht => by omega⟩
  simpa [prodFrom] using hP.comp hsub

/-- `prodFrom a 0 t → 0` from `prodFrom a 1 t → 0` (the first factor `1 - a 0` is bounded). -/
theorem prodFrom_zero_tendsto_zero (a : ℕ → ℝ)
    (hQ : Tendsto (fun t => prodFrom a 1 t) atTop (𝓝 0)) :
    Tendsto (fun t => prodFrom a 0 t) atTop (𝓝 0) := by
  have h : Tendsto (fun t => (1 - a 0) * prodFrom a 1 t) atTop (𝓝 0) := by
    have h' := hQ.mul_const (1 - a 0)
    simpa [mul_comm] using h'
  refine h.congr' ?_
  filter_upwards [eventually_atTop.2 ⟨1, fun t ht => by omega⟩] with t ht
  rw [prodFrom_succ_first a ht]

/-- The pathwise recursion bound: `V_t ≤ u_t + noiseSum a D_t + prodFrom a 0 t * (V_0 - u_0)`
with `u = biasRecursion c μsc σ2 β v0 t₀`.  This is `recursion_bound` from
`StochasticNeighbourhoodLimsup.lean`, instantiated at the deterministic bias sequence. -/
theorem stoch_recursion_bound
    (v0 : ℝ) (hc : 0 < c) (hμsc : 0 < μsc) (ht₀ : 0 < t₀)
    (hstepRM : c * (μsc / 2) ≤ (t₀ : ℝ))
    (hstep : ∀ t, ∀ ω,
      V (t + 1) ω ≤ (1 - biasStep c μsc t₀ t) * V t ω
        + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω) :
    ∀ t, ∀ ω,
      V t ω ≤ biasRecursion c μsc σ2 β v0 t₀ t
        + noiseSum (biasStep c μsc t₀) (fun s => D s ω) t
        + prodFrom (biasStep c μsc t₀) 0 t * (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0) := by
  intro t ω
  have ha1 : ∀ u, biasStep c μsc t₀ u ≤ 1 :=
    fun u => biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstepRM u
  have hb := recursion_bound (a := biasStep c μsc t₀) (D := fun s => D s ω)
    (ha1 := ha1)
    (V := fun s => V s ω)
    (u := fun s => biasRecursion c μsc σ2 β v0 t₀ s)
    (b := fun s => biasNoise c σ2 t₀ s + biasTerm c μsc β t₀ s)
    (hrec := fun t => hstep t ω)
    (hu := fun t => by simp [biasRecursion]) t
  have hV : V t ω - biasRecursion c μsc σ2 β v0 t₀ t
      ≤ noiseSum (biasStep c μsc t₀) (fun s => D s ω) t
        + prodFrom (biasStep c μsc t₀) 0 t * (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0) := by
    simpa only [Pi.sub_apply] using hb
  linarith

/-- **The assembly from hM_conv.**  Given the a.s. convergence of the noise martingale, the
pathwise descent recursion, the vanishing tail products and the deterministic radius, one gets
the persistent-bias neighbourhood limsup, for every `σ² ≥ 0`:

`∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc²`.

This is the statement that was open (`hM_conv` in `StochasticNeighbourhoodLimsup.lean`): the
deterministic recursion + `biasRecursion_tendsto_radius_noise` + `biasStep_prod_shift_tendsto_zero`
+ a.s. convergence of `M_t = ∑_{s<t} D_s`. -/
theorem stoch_neighbourhood_limsup
    (v0 : ℝ) (hV_nonneg : ∀ t, ∀ ω, 0 ≤ V t ω)
    (hMconv : ∀ᵐ ω ∂μ,
      ∃ c, Tendsto (fun t => noiseMartingale D t ω) atTop (𝓝 c))
    (hstep : ∀ t, ∀ ω,
      V (t + 1) ω ≤ (1 - biasStep c μsc t₀ t) * V t ω
        + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω)
    (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstepRM : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, Filter.limsup (fun t => V t ω) atTop ≤ 4 * β ^ 2 / μsc ^ 2 := by
  have ha0 : ∀ u, 0 ≤ biasStep c μsc t₀ u :=
    fun u => biasStep_nonneg c μsc t₀ u hc.le hμsc.le
  have ha1 : ∀ u, biasStep c μsc t₀ u ≤ 1 :=
    fun u => biasStep_le_one c μsc t₀ hc.le hμsc.le ht₀ hstepRM u
  have hQ : ∀ U : ℕ, Tendsto (fun t => prodFrom (biasStep c μsc t₀) (U + 1) t) atTop (𝓝 0) :=
    fun U => biasStep_prodFrom_tendsto_zero hc hμsc ht₀ hstepRM U
  have hMtoeplitz : ∀ᵐ ω ∂μ,
      Tendsto (fun t => noiseSum (biasStep c μsc t₀) (fun s => D s ω) t) atTop (𝓝 0) :=
    noiseSum_tendsto_zero_of_martingale_conv (biasStep c μsc t₀) D ha0 ha1 hQ hMconv
  have hpath : ∀ t, ∀ ω,
      V t ω ≤ biasRecursion c μsc σ2 β v0 t₀ t
        + noiseSum (biasStep c μsc t₀) (fun s => D s ω) t
        + prodFrom (biasStep c μsc t₀) 0 t * (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0) :=
    stoch_recursion_bound v0 hc hμsc ht₀ hstepRM hstep
  have hprod0 : Tendsto (fun t => prodFrom (biasStep c μsc t₀) 0 t) atTop (𝓝 0) :=
    prodFrom_zero_tendsto_zero (biasStep c μsc t₀) (hQ 0)
  have hu : Tendsto (fun t => biasRecursion c μsc σ2 β v0 t₀ t) atTop
      (𝓝 (4 * β ^ 2 / μsc ^ 2)) :=
    biasRecursion_tendsto_radius_noise (c := c) (μsc := μsc) (σ2 := σ2) (β := β)
      (v0 := v0) (t₀ := t₀) hμsc hc ht₀ hstepRM hσ2
  filter_upwards [hMtoeplitz] with ω hnoise
  let W : ℕ → ℝ := fun t => biasRecursion c μsc σ2 β v0 t₀ t
    + noiseSum (biasStep c μsc t₀) (fun s => D s ω) t
    + prodFrom (biasStep c μsc t₀) 0 t * (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0)
  have hW : Tendsto W atTop (𝓝 (4 * β ^ 2 / μsc ^ 2)) := by
    have h3 : Tendsto (fun t => prodFrom (biasStep c μsc t₀) 0 t
        * (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0)) atTop (𝓝 0) := by
      have := hprod0.mul_const (V 0 ω - biasRecursion c μsc σ2 β v0 t₀ 0)
      simpa using this
    have h := (hu.add hnoise).add h3
    simpa [W] using h
  have hle : ∀ᶠ t in atTop, V t ω ≤ W t := by
    filter_upwards with t
    exact hpath t ω
  -- limsup side conditions: `V` is eventually bounded above (by `W`, which converges) and
  -- bounded below (by `0`, by `hV_nonneg`).
  have hcov : atTop.IsCoboundedUnder (· ≤ ·) (fun t => V t ω) := by
    refine ⟨0, ?_⟩
    intro a ha
    have hnonneg_ev : ∀ᶠ t in atTop, 0 ≤ V t ω :=
      eventually_atTop.2 ⟨0, fun k _ => hV_nonneg k ω⟩
    have hInt := hnonneg_ev.and ha
    rcases hInt.exists with ⟨t, ht⟩
    exact le_trans ht.1 ht.2
  have hbdW : atTop.IsBoundedUnder (· ≤ ·) W := by
    rcases Metric.tendsto_atTop.1 hW 1 (by positivity) with ⟨N, hN⟩
    have hbounded_ev : ∀ᶠ n in atTop, W n ≤ 4 * β ^ 2 / μsc ^ 2 + 1 := by
      filter_upwards [eventually_atTop.2 ⟨N, fun n hn => by
        have hdist : dist (W n) (4 * β ^ 2 / μsc ^ 2) < 1 := hN n hn
        rw [Real.dist_eq] at hdist
        have hlt : W n < 4 * β ^ 2 / μsc ^ 2 + 1 := by
          have := abs_lt.mp hdist
          linarith
        exact le_of_lt hlt⟩] with n hn
      exact hn
    exact ⟨4 * β ^ 2 / μsc ^ 2 + 1, hbounded_ev⟩
  exact (limsup_le_limsup hle hcov hbdW).trans_eq hW.limsup_eq

/-- The same assembly with the L¹-boundedness hypothesis replaced by its consequence hM_conv:
this is the full chain from an L¹ bound on the noise martingale to the neighbourhood limsup. -/
theorem stoch_neighbourhood_limsup_of_bdd
    (v0 : ℝ) (hV_nonneg : ∀ t, ∀ ω, 0 ≤ V t ω)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hL1bdd : ∃ C : NNReal, ∀ n, eLpNorm (noiseMartingale D n) 1 μ ≤ (C : ENNReal))
    (hstep : ∀ t, ∀ ω,
      V (t + 1) ω ≤ (1 - biasStep c μsc t₀ t) * V t ω
        + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω)
    (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstepRM : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, Filter.limsup (fun t => V t ω) atTop ≤ 4 * β ^ 2 / μsc ^ 2 :=
  stoch_neighbourhood_limsup v0 hV_nonneg
    (hM_conv_of_bdd D hμ hD_int hD_sa hD_cond hL1bdd)
    hstep hμsc hc ht₀ hstepRM hσ2

/-- The same assembly from L²-boundedness (the square-summable-increment condition). -/
theorem stoch_neighbourhood_limsup_of_l2bdd
    (v0 : ℝ) (hV_nonneg : ∀ t, ∀ ω, 0 ≤ V t ω)
    (hμ : IsProbabilityMeasure μ)
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hL2bdd : ∃ C : NNReal, ∀ n, eLpNorm (noiseMartingale D n) 2 μ ≤ (C : ENNReal))
    (hstep : ∀ t, ∀ ω,
      V (t + 1) ω ≤ (1 - biasStep c μsc t₀ t) * V t ω
        + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω)
    (hμsc : 0 < μsc) (hc : 0 < c) (ht₀ : 0 < t₀)
    (hstepRM : c * (μsc / 2) ≤ (t₀ : ℝ)) (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, Filter.limsup (fun t => V t ω) atTop ≤ 4 * β ^ 2 / μsc ^ 2 :=
  stoch_neighbourhood_limsup v0 hV_nonneg
    (hM_conv_of_l2bdd D hμ hD_int hD_sa hD_cond hL2bdd)
    hstep hμsc hc ht₀ hstepRM hσ2

end Assembly

end LeanFormalization