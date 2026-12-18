import Mathlib

/-!
# General real-valued L²-bounded martingale convergence

This module proves, from `Mathlib` alone, the general real-valued martingale convergence theorem
under an `L²` bound on a probability space.  It is self-contained: it imports no project file, so
it can be built on its own with

`cd proofs && lake build LeanFormalization.L2MartingaleConvergence`

## Statement

Let `Ω` be a measurable space, `μ` a probability measure, `ℱ : Filtration ℕ m` a filtration, and
`f : ℕ → Ω → ℝ`.  Assume

* `h_int : ∀ n, Integrable (f n) μ` (integrability at every time),
* `h_sa : StronglyAdapted ℱ f` (strong adaptivity),
* `h_mart : ∀ n, μ[f (n + 1) | ℱ n] =ᵐ[μ] f n` (martingale),
* `h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal)` (uniform `L²` boundedness).

Then

`∀ᵐ ω ∂μ, ∃ c, Tendsto (fun n => f n ω) atTop (𝓝 c)`,

i.e. the sample paths converge almost everywhere to a finite limit.

## Proof

The argument is the standard reduction of `L²` to `L¹` followed by Doob's `L¹` theorem:

1. `L² ≤ L¹` on a probability space (`MeasureTheory.eLpNorm_le_eLpNorm_of_exponent_le` with
   `p = 1 ≤ q = 2`), so the `L²` bound gives an `L¹` bound with the same constant `C`.
2. A martingale is a submartingale (`MeasureTheory.Martingale.submartingale`).
3. `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd` (Doob's `L¹` convergence theorem,
   built on upcrossings) gives almost-everywhere convergence of an `L¹`-bounded submartingale.

## Noise increments

`LeanFormalization.StochasticLayer` proves the same theorem for its concrete noise martingale
`noiseMartingale D t = ∑_{s<t} D s` (`hM_conv_of_l2bdd`), and `hM_conv_of_bdd` for the `L¹` form.
This module deliberately does not re-import that file: instead it states the increments form
generically.  If `f (n + 1) = f n + D n` and `μ[D n | ℱ n] =ᵐ 0` for all `n`, then `f` is a
martingale (`MeasureTheory.martingale_of_condExp_sub_eq_zero_nat`), so the main theorem applies.
Taking `f` to be a partial-sum noise martingale with `L²`-bounded partial sums is exactly the
concrete `StochasticLayer` corollary; the partial-sum construction itself is not repeated here.

## What is *not* claimed

* No `sorry`, no `admit`, no custom axioms: every declaration below is proved, and
  `#print axioms` on the main theorem reports only the standard axiom trio
  (`propext`, `Classical.choice`, `Quot.sound`).
* **Real-valued only.**  The theorem is for `f : ℕ → Ω → ℝ`.  It says nothing about martingales in
  a general normed additive group / Banach space `E` (e.g. `Lp E`), and nothing about `Lp`
  martingale convergence for `p ≠ 2` or for general `p`.
* **Almost-everywhere convergence only.**  The conclusion is pathwise convergence to a finite
  real limit.  The module does *not* prove `L²` (or `L¹`) convergence of `f n` to the limit, nor
  `L²`-boundedness of the limit, nor that the limit is `⨆ n, ℱ n`-measurable in this file
  (Mathlib's `Submartingale.memLp_limitProcess` / `Submartingale.ae_tendsto_limitProcess` are not
  invoked).
* **No concrete stochastic process.**  `f`, `ℱ`, `μ` are arbitrary.  No model of Multi-Krum, of a
  concrete noise, or of any specific algorithm is asserted; the `L²` bound is a hypothesis, not a
  consequence derived here.
* **No `L²` limit-in-`L²` theorem.**  In particular the theorem does not produce
  `∃ c, Tendsto (fun n => f n) atTop (𝓝[ℒ²] c)` or identify the limit as an element of `L²`.
-/

namespace LeanFormalization

open MeasureTheory Filter Topology
open scoped BigOperators ENNReal NNReal

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω} {ℱ : Filtration ℕ m}

namespace L2MartingaleConvergence

variable {f : ℕ → Ω → ℝ}

/-- On a probability space, an `L²` bound is an `L¹` bound with the same constant
(`MeasureTheory.eLpNorm_le_eLpNorm_of_exponent_le`, `1 ≤ 2`). -/
theorem l1Bdd_of_l2Bdd [IsProbabilityMeasure μ] (C : NNReal) (h_sa : StronglyAdapted ℱ f)
    (h_l2 : ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal)) :
    ∀ n, eLpNorm (f n) 1 μ ≤ (C : ENNReal) := by
  intro n
  have hams : AEStronglyMeasurable (f n) μ :=
    (h_sa n).mono (ℱ.le n) |>.aestronglyMeasurable
  have h12 : (1 : ENNReal) ≤ 2 := by norm_num
  exact (eLpNorm_le_eLpNorm_of_exponent_le (p := 1) (q := 2) h12 hams).trans (h_l2 n)

/-- **L²-bounded real-valued martingale convergence.**

If `f` is strongly adapted, integrable at every time, a martingale
(`μ[f (n + 1) | ℱ n] =ᵐ[μ] f n`), and uniformly `L²`-bounded with constant `C`, then `f n`
converges almost everywhere to a finite limit.  This is Doob's `L¹` theorem applied after the
`L² ≤ L¹` comparison on the probability space. -/
theorem l2Bdd_martingale_tendsto_ae [IsProbabilityMeasure μ]
    (h_int : ∀ n, Integrable (f n) μ)
    (h_sa : StronglyAdapted ℱ f)
    (h_mart : ∀ n, μ[f (n + 1) | ℱ n] =ᵐ[μ] f n)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal)) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun n => f n ω) atTop (𝓝 c) := by
  obtain ⟨C, hC⟩ := h_l2
  have hM : Martingale f ℱ μ := martingale_nat h_sa h_int (fun n => (h_mart n).symm)
  have hsub : Submartingale f ℱ μ := hM.submartingale
  have hbdd : ∀ n, eLpNorm (f n) 1 μ ≤ (C : ENNReal) := l1Bdd_of_l2Bdd C h_sa hC
  exact hsub.exists_ae_tendsto_of_bdd (R := C) hbdd

/-- **Increments with zero conditional expectation are a martingale.**  If
`μ[f (n + 1) - f n | ℱ n] =ᵐ[μ] 0` for all `n`, then `f` is a martingale, hence (by
`l2Bdd_martingale_tendsto_ae`) converges almost surely under the `L²` bound. -/
theorem l2Bdd_martingale_of_incr_condExp_tendsto_ae [IsProbabilityMeasure μ]
    (h_int : ∀ n, Integrable (f n) μ)
    (h_sa : StronglyAdapted ℱ f)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal))
    (hD : ∀ n, μ[f (n + 1) - f n | ℱ n] =ᵐ[μ] 0) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun n => f n ω) atTop (𝓝 c) := by
  obtain ⟨C, hC⟩ := h_l2
  have hM : Martingale f ℱ μ := martingale_of_condExp_sub_eq_zero_nat h_sa h_int hD
  exact l2Bdd_martingale_tendsto_ae h_int h_sa
    (fun n => hM.condExp_ae_eq (Nat.le_succ n)) ⟨C, hC⟩

/-- **Noise-martingale/increments corollary.**  If `f` is built from martingale differences
`D n`, i.e. `f (n + 1) ω = f n ω + D n ω`, and each increment is conditionally centered
(`μ[D n | ℱ n] =ᵐ[μ] 0`), then the same `L²` convergence conclusion holds.  This is the
increments form used for the noise `M_t = ∑_{s<t} D s`: with `f` a partial-sum process and
`L²`-bounded partial sums, it is exactly the `StochasticLayer.hM_conv_of_l2bdd` situation,
without re-importing that file. -/
theorem l2Bdd_martingale_of_increments_tendsto_ae [IsProbabilityMeasure μ]
    (h_int : ∀ n, Integrable (f n) μ)
    (h_sa : StronglyAdapted ℱ f)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal))
    (D : ℕ → Ω → ℝ)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hD_add : ∀ n ω, f (n + 1) ω = f n ω + D n ω) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun n => f n ω) atTop (𝓝 c) := by
  refine l2Bdd_martingale_of_incr_condExp_tendsto_ae h_int h_sa h_l2 ?_
  intro n
  have hfun : f (n + 1) - f n = D n := by
    funext ω
    simp only [Pi.sub_apply]
    rw [hD_add n ω]
    ring
  rw [hfun]
  exact hD_cond n

/-- **Increments of an L²-bounded process are L²-bounded.**  If `f` is uniformly `L²`-bounded
with constant `C`, then the increments `f (n + 1) - f n` are `L²`-bounded with constant `C + C`
(Minkowski / triangle inequality for `eLpNorm`).  This records the trivial direction needed when
one wants to feed increments into an increment-based `L²` criterion. -/
theorem l2Bdd_incr_of_l2Bdd (C : NNReal) (h_sa : StronglyAdapted ℱ f)
    (h_l2 : ∀ n, eLpNorm (f n) 2 μ ≤ (C : ENNReal)) :
    ∀ n, eLpNorm (f (n + 1) - f n) 2 μ ≤ (C : ENNReal) + (C : ENNReal) := by
  intro n
  have h1 : AEStronglyMeasurable (f (n + 1)) μ :=
    (h_sa (n + 1)).mono (ℱ.le (n + 1)) |>.aestronglyMeasurable
  have h2 : AEStronglyMeasurable (f n) μ := (h_sa n).mono (ℱ.le n) |>.aestronglyMeasurable
  calc eLpNorm (f (n + 1) - f n) 2 μ
      ≤ eLpNorm (f (n + 1)) 2 μ + eLpNorm (f n) 2 μ :=
      eLpNorm_sub_le h1 h2 (by norm_num : (1 : ENNReal) ≤ 2)
    _ ≤ (C : ENNReal) + (C : ENNReal) := add_le_add (h_l2 (n + 1)) (h_l2 n)

end L2MartingaleConvergence

end LeanFormalization