import Mathlib

/-!!
# Scoped SGD noise: L² limit-in-L² under explicit stronger hypotheses

This file isolates one precisely scoped piece of the SGD convergence story: the *noise*
(increment) partial-sum process

  `sgdNoise D t = ∑_{s<t} D s`,

where `D s` is the stochastic error of the `s`-th SGD update (the difference between the
stochastic gradient and the true gradient, aggregated by the optimizer).  It proves **L²
convergence** of these partial sums to the `L²` limit process under an explicit
uniform-integrability hypothesis that is strictly stronger than the `L²` boundedness used by
the general almost-everywhere theorem.

## Statement

Let `Ω` be a measurable space, `μ` a probability measure, `ℱ : Filtration ℕ m` a filtration,
`D : ℕ → Ω → ℝ` the SGD noise increments, and

* `hD_int : ∀ n, Integrable (D n) μ` (integrable increments),
* `hD_sa : StronglyAdapted ℱ D` (adapted increments),
* `hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0` (zero conditional mean: unbiased noise),
* `h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ C` (uniform `L²` bound on the
  partial sums).

The explicit `hUI : UniformIntegrable (sgdNoise D) 2 μ` is **not** an assumption of the
main theorem: for this martingale it is derived from `h_l2` by
`sgdNoise_uniformIntegrable_of_l2Bdd` (Doob `L²` orthogonality + completeness).

`Tendsto (fun n => eLpNorm (sgdNoise D n - ℱ.limitProcess (sgdNoise D) μ) 2 μ) atTop (𝓝 0)`,

i.e. `sgdNoise D n → ℱ.limitProcess (sgdNoise D) μ` in `L²`, and the limit is the same
process to which the partial sums converge almost everywhere.

## Proof

1. `sgdNoise` is a martingale: the increment `sgdNoise D (n+1) - sgdNoise D n` equals `D n`
   pointwise, which has zero conditional mean, so `martingale_nat` applies.
2. `L² ≤ L¹` on a probability space (`eLpNorm_le_eLpNorm_of_exponent_le` with `1 ≤ 2`) turns
   `h_l2` into the `L¹` bound required by Doob's theorem, giving a.e. convergence to
   `ℱ.limitProcess (sgdNoise D) μ` (`Submartingale.ae_tendsto_limitProcess`).
3. The same `L²` bound gives `MemLp (ℱ.limitProcess (sgdNoise D) μ) 2 μ`
   (`Submartingale.memLp_limitProcess`), and each `sgdNoise D n` is `AEStronglyMeasurable`.
4. `hUI` is derived from `h_l2` by `sgdNoise_uniformIntegrable_of_l2Bdd` (Doob `L²`
   orthogonality and completeness), then used as the uniform-integrability hypothesis
   of the `L²` Vitali convergence theorem (`tendsto_Lp_finite_of_tendsto_ae`), which
   upgrades the a.e. limit to the `L²` limit.

The main theorem is no longer conditional on an extra UI hypothesis: for this martingale,
`h_l2` implies `hUI` via `sgdNoise_uniformIntegrable_of_l2Bdd`.  The general fact that an
arbitrary uniformly `L²`-bounded family need not be uniformly integrable remains true; the
file does not claim that for non-martingales, biased/dependent noise, or non-summable
regimes.

## What is *not* claimed

* No `sorry`, no `admit`, no custom axioms, no `unsafe`: every declaration is proved, and
  `#print axioms` on the main theorems reports only the standard axiom trio
  (`propext`, `Classical.choice`, `Quot.sound`).
* **Real-valued, `L²` only.**  The increments and the partial sums are real-valued and the
  exponent is exactly `2`.  Nothing is claimed for a general normed additive group / Banach
  space `E` (no `Lp E`, no `E`-valued SGD noise), and nothing for `p ≠ 2` or general `p`.
* **No general SGD L² limit for arbitrary L²-bounded families / non-martingales.** For
  this martingale, `h_l2` alone suffices because uniform integrability is derived by
  `sgdNoise_uniformIntegrable_of_l2Bdd`; the file does not claim that for arbitrary
  `L²`-bounded families, biased/dependent noise, or non-summable regimes.
* **No independence hypothesis is used or claimed.**  The hypotheses are conditional
  centering (`μ[D n | ℱ n] = 0` a.e.) and the `L²`/`UniformIntegrable` conditions; independence
  of the increments is not needed for the martingale property and is not assumed.  Conversely,
  the file does not claim that any specific Multi-Krum / distributed-SGD rule produces such a
  noise process, nor any concrete deployment, learning-rate schedule, or bias bound.
* **No stochastic approximation / Robbins–Monro claim.**  The file says nothing about step
  sizes, decreasing gains, or the `∑ η_t² < ∞` regime of SGD; those are not formalized here.
* **No `E`-valued or general `Lp` limit-in-`L²` theorem**, no claim that the limit is
  `⨆ n, ℱ n`-measurable beyond what `Submartingale.memLp_limitProcess` provides, and no
  identification of the limit with a conditional expectation of an initial/terminal gradient.

## Gap

For martingales, the Doob `L²` step is now supplied by
`sgdNoise_uniformIntegrable_of_l2Bdd` (orthogonality gives Cauchy, completeness gives the
limit, and `unifIntegrable_of_tendsto_Lp` gives UI), so the main theorem takes only
`h_l2`.  The remaining gap is the arbitrary-family/non-martingale version and the explicit
`hUI` corollary; `sgdNoise_l2Cauchy_of_summable_l2_norms` still proves Cauchy from an
explicit summability condition by Minkowski only.

## Build

Standalone, from `proofs/`:

```
lake build LeanFormalization.SGDLimitL2
```

-/

namespace LeanFormalization
namespace SGDLimitL2

open MeasureTheory Filter Topology
open scoped BigOperators ENNReal NNReal

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : Measure Ω} {ℱ : Filtration ℕ m}

/-! ## The SGD noise process -/

section NoiseProcess

variable (D : ℕ → Ω → ℝ)

/-- The SGD noise partial-sum process `M_t = ∑_{s<t} D s`, as a function `Ω → ℝ`. -/
def sgdNoise (D : ℕ → Ω → ℝ) (t : ℕ) : Ω → ℝ := fun ω => ∑ s ∈ Finset.range t, D s ω

theorem sgdNoise_apply (t : ℕ) (ω : Ω) :
    sgdNoise D t ω = ∑ s ∈ Finset.range t, D s ω := rfl

@[simp] theorem sgdNoise_zero : sgdNoise D 0 = 0 := by
  funext ω
  simp [sgdNoise]

theorem sgdNoise_succ (t : ℕ) (ω : Ω) :
    sgdNoise D (t + 1) ω = sgdNoise D t ω + D t ω := by
  rw [sgdNoise_apply, sgdNoise_apply, Finset.sum_range_succ]

/-- The `n`-th increment of the noise process is the `n`-th SGD noise increment. -/
theorem sgdNoise_incr (n : ℕ) (ω : Ω) :
    sgdNoise D (n + 1) ω - sgdNoise D n ω = D n ω := by
  rw [sgdNoise_succ D n ω]
  ring

/-- Adaptivity: each `M_t` is `ℱ_t`-strongly measurable (a finite sum of adapted increments). -/
theorem sgdNoise_stronglyMeasurable (hD_sa : StronglyAdapted ℱ D) (t : ℕ) :
    StronglyMeasurable[ℱ t] (sgdNoise D t) := by
  induction t with
  | zero =>
      simpa [sgdNoise] using (stronglyMeasurable_const : StronglyMeasurable[ℱ 0] (0 : Ω → ℝ))
  | succ t ih =>
      rw [show sgdNoise D (t + 1) = fun ω => sgdNoise D t ω + D t ω from
        funext (sgdNoise_succ D t)]
      exact (ih.add (hD_sa t)).mono (ℱ.mono (Nat.le_succ t))

/-- Integrability: a finite sum of integrable increments is integrable. -/
theorem sgdNoise_integrable (hD_int : ∀ n, Integrable (D n) μ) (t : ℕ) :
    Integrable (sgdNoise D t) μ := by
  simpa [sgdNoise] using
    integrable_finset_sum (Finset.range t) (fun s _ => hD_int s)

/-- Conditional expectation of `M_{n+1}` given `ℱ n` is `M_n`, because the new increment is a
martingale difference. -/
theorem sgdNoise_condExp [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) (n : ℕ) :
    μ[sgdNoise D (n + 1) | ℱ n] =ᵐ[μ] sgdNoise D n := by
  have hM_int : Integrable (sgdNoise D n) μ := sgdNoise_integrable D hD_int n
  have hM_sa : StronglyMeasurable[ℱ n] (sgdNoise D n) := sgdNoise_stronglyMeasurable D hD_sa n
  have hsucc : sgdNoise D (n + 1) = fun ω => sgdNoise D n ω + D n ω := by
    funext ω
    exact sgdNoise_succ D n ω
  rw [hsucc]
  have hsplit := condExp_add hM_int (hD_int n) (ℱ n)
  have hself_eq : μ[sgdNoise D n | ℱ n] = sgdNoise D n :=
    condExp_of_stronglyMeasurable (ℱ.le n) hM_sa hM_int
  have hself : μ[sgdNoise D n | ℱ n] =ᵐ[μ] sgdNoise D n :=
    Filter.EventuallyEq.of_eq hself_eq
  have htarget : μ[sgdNoise D n + D n | ℱ n] =ᵐ[μ] sgdNoise D n := by
    filter_upwards [hsplit, hself, hD_cond n] with ω h1 h2 h3
    simp only [Pi.add_apply] at h1 ⊢
    rw [h1, h2, h3]
    simp
  convert htarget using 1

/-- The SGD noise partial sums form a martingale. -/
theorem sgdNoise_martingale [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) :
    Martingale (sgdNoise D) ℱ μ :=
  martingale_nat (fun n => sgdNoise_stronglyMeasurable D hD_sa n)
    (fun n => sgdNoise_integrable D hD_int n)
    (fun n => (sgdNoise_condExp D hD_int hD_sa hD_cond n).symm)

/-- The SGD noise partial sums form a submartingale (needed by Doob's theorem). -/
theorem sgdNoise_submartingale [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0) :
    Submartingale (sgdNoise D) ℱ μ :=
  (sgdNoise_martingale D hD_int hD_sa hD_cond).submartingale

end NoiseProcess

/-! ## L² convergence of the noise partial sums -/

section L2Convergence

variable {D : ℕ → Ω → ℝ}

/-- On a probability space, an `L²` bound is an `L¹` bound with the same constant
(`eLpNorm_le_eLpNorm_of_exponent_le`, `1 ≤ 2`). -/
theorem sgdNoise_l1Bdd_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_sa : StronglyAdapted ℱ D) (C : NNReal)
    (h : ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    ∀ n, eLpNorm (sgdNoise D n) 1 μ ≤ (C : ENNReal) := by
  intro n
  have hams : AEStronglyMeasurable (sgdNoise D n) μ :=
    (sgdNoise_stronglyMeasurable D hD_sa n).mono (ℱ.le n) |>.aestronglyMeasurable
  have h12 : (1 : ENNReal) ≤ 2 := by norm_num
  exact (eLpNorm_le_eLpNorm_of_exponent_le (p := 1) (q := 2) h12 hams).trans (h n)

/-- **What the `L²` bound alone gives: a.e. convergence, not `L²` convergence.**

Under the same martingale hypotheses and the uniform `L²` bound `h_l2` (but *without* any
uniform-integrability hypothesis), the SGD noise partial sums converge almost everywhere to
a finite limit (Doob's `L¹` theorem applied to the submartingale, after `L² ≤ L¹`).

This is the a.e. contrast: the same `L²` hypothesis yields a.e. convergence unconditionally,
while the `L²` limit-in-`L²` theorem is `sgdNoise_tendsto_l2_of_l2Bdd` (no explicit UI
hypothesis).  The explicit-`hUI` formulation is a corollary.  No claim is made that a.e.
convergence implies `L²` convergence in general. -/
theorem sgdNoise_ae_tendsto_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    ∀ᵐ ω ∂μ, ∃ c, Tendsto (fun n => sgdNoise D n ω) atTop (𝓝 c) := by
  obtain ⟨C, hC⟩ := h_l2
  have hsub : Submartingale (sgdNoise D) ℱ μ :=
    sgdNoise_submartingale D hD_int hD_sa hD_cond
  have hbdd1 : ∀ n, eLpNorm (sgdNoise D n) 1 μ ≤ (C : ENNReal) :=
    sgdNoise_l1Bdd_of_l2Bdd hD_sa C hC
  exact hsub.exists_ae_tendsto_of_bdd hbdd1

/-- **Telescoping identity.**  For `m ≤ n`, the difference of the partial sums is the sum of
the increments over the block `m, …, n-1` (shifted index form, so no `Nat` subtraction
appears on the left): `sgdNoise D n - sgdNoise D m = ∑_{j<n-m} D (m+j)`. -/
theorem sgdNoise_sub_eq_sum_shift (m n : ℕ) (hmn : m ≤ n) (ω : Ω) :
    sgdNoise D n ω - sgdNoise D m ω = ∑ j ∈ Finset.range (n - m), D (m + j) ω := by
  revert m hmn
  induction n with
  | zero =>
      intro m hmn
      have : m = 0 := by omega
      subst m
      simp [sgdNoise]
  | succ n ih =>
      intro m hmn
      rcases Nat.eq_or_lt_of_le hmn with rfl | hm_lt
      · simp [sgdNoise]
      · have hmn' : m ≤ n := by omega
        rw [sgdNoise_succ]
        rw [show n + 1 - m = (n - m) + 1 by omega]
        rw [Finset.sum_range_succ]
        rw [Nat.add_sub_of_le hmn']
        rw [← ih m hmn']
        abel

end L2Convergence

section Cauchy

variable {D : ℕ → Ω → ℝ}

/-- **Explicit summability condition on the increment `L²` norms.**  Every block of increment
`L²` norms starting at or after `N` has total `L²` norm at most `ε`; equivalently the series
`∑ k, eLpNorm (D k) 2 μ` has tail at most `ε` from `N`.  This is the explicit
square-summable-increment condition in `L²` form (no independence is assumed). -/
def SummablyL2BoundedIncrements (Ω : Type*) (m : MeasurableSpace Ω) (μ : Measure Ω)
    (D : ℕ → Ω → ℝ) : Prop :=
  ∀ ε : ℝ≥0∞, 0 < ε → ∃ N : ℕ, 1 ≤ N ∧ ∀ i ℓ, N ≤ i →
    ∑ j ∈ Finset.range ℓ, eLpNorm (D (i + j)) 2 μ ≤ ε

/-- **Summable increment `L²` norms give `L²`-Cauchyness** (Minkowski + telescoping only;
no martingale-difference orthogonality is used).  Under the explicit summability condition
`SummablyL2BoundedIncrements Ω m μ D`, the SGD noise partial sums are Cauchy in `L²`:

`∀ ε > 0, ∃ N, ∀ m n, N ≤ m → N ≤ n → m ≤ n → eLpNorm (sgdNoise D n - sgdNoise D m) 2 μ ≤ ε`.

This is the Cauchy half of Doob's `L²` theorem; the limit itself is *not* asserted here
(see the file documentation: Cauchy plus completeness of `Lp`, or plus the uniform-integrability
hypothesis of the main theorem, would give the limit). -/
theorem sgdNoise_l2Cauchy_of_summable_l2_norms (hD_sa : StronglyAdapted ℱ D)
    (hsum : SummablyL2BoundedIncrements Ω m μ D) :
    ∀ ε : ℝ≥0∞, 0 < ε → ∃ N : ℕ, ∀ i j, N ≤ i → N ≤ j → i ≤ j →
      eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ ≤ ε := by
  intro ε hε
  obtain ⟨N, hN1, hN⟩ := hsum ε hε
  refine ⟨N, fun i j hNi hNj hij => ?_⟩
  calc eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ
      = eLpNorm (fun ω => ∑ k ∈ Finset.range (j - i), D (i + k) ω) 2 μ := by
          congr 1
          funext ω
          exact sgdNoise_sub_eq_sum_shift i j hij ω
    _ ≤ ∑ k ∈ Finset.range (j - i), eLpNorm (D (i + k)) 2 μ := by
          have hstep : eLpNorm (∑ k ∈ Finset.range (j - i), (fun ω => D (i + k) ω)) 2 μ
              ≤ ∑ k ∈ Finset.range (j - i), eLpNorm (fun ω => D (i + k) ω) 2 μ :=
            eLpNorm_sum_le (s := Finset.range (j - i))
              (f := fun k => (fun ω => D (i + k) ω))
              (fun k hk => (hD_sa (i + k)).mono (ℱ.le (i + k)) |>.aestronglyMeasurable)
              (by norm_num : (1 : ENNReal) ≤ 2)
          convert hstep using 2
          · funext ω
            rw [Finset.sum_apply]
    _ ≤ ε := hN i (j - i) hNi

end Cauchy

section L2BoundedMartingaleUI

variable {D : ℕ → Ω → ℝ}

/-- The uniform `L²` bound makes every partial sum an `L²` function. -/
theorem sgdNoise_memLp_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_sa : StronglyAdapted ℱ D)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) (n : ℕ) :
    MemLp (sgdNoise D n) 2 μ := by
  obtain ⟨C, hC⟩ := h_l2
  exact ⟨(sgdNoise_stronglyMeasurable D hD_sa n).mono (ℱ.le n) |>.aestronglyMeasurable,
    lt_of_le_of_lt (hC n) ENNReal.coe_lt_top⟩

/-- Conditional expectation of a martingale increment over an earlier sigma-algebra is zero. -/
theorem sgdNoise_condExp_sub_eq_zero [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    {m n : ℕ} (hmn : m ≤ n) :
    μ[sgdNoise D n - sgdNoise D m | ℱ m] =ᵐ[μ] 0 := by
  have hM := sgdNoise_martingale D hD_int hD_sa hD_cond
  have hcond := hM.condExp_ae_eq hmn
  have hself_eq : μ[sgdNoise D m | ℱ m] = sgdNoise D m :=
    condExp_of_stronglyMeasurable (ℱ.le m) (sgdNoise_stronglyMeasurable D hD_sa m)
      (sgdNoise_integrable D hD_int m)
  have hself : μ[sgdNoise D m | ℱ m] =ᵐ[μ] sgdNoise D m := Filter.EventuallyEq.of_eq hself_eq
  calc μ[sgdNoise D n - sgdNoise D m | ℱ m] =ᵐ[μ]
        μ[sgdNoise D n | ℱ m] - μ[sgdNoise D m | ℱ m] :=
      condExp_sub (sgdNoise_integrable D hD_int n) (sgdNoise_integrable D hD_int m) (ℱ m)
    _ =ᵐ[μ] sgdNoise D m - sgdNoise D m := hcond.sub hself
    _ =ᵐ[μ] 0 := by simp

/-- Cross term `∫ M m * (M n - M m)` of the `L²` expansion of a martingale increment is zero. -/
theorem sgdNoise_l2_cross_eq_zero [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal))
    {i j : ℕ} (hij : i ≤ j) :
    ∫ ω, sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω) ∂μ = 0 := by
  have hmemM := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i
  have hmemN := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j
  have hdiff : MemLp (sgdNoise D j - sgdNoise D i) 2 μ := hmemN.sub hmemM
  have hX_int : Integrable (fun ω => sgdNoise D j ω - sgdNoise D i ω) μ :=
    MemLp.integrable (q := 2) (by norm_num) hdiff
  have hprod_int : Integrable
      (fun ω => sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω)) μ :=
    MemLp.integrable_mul (p := 2) (q := 2) hmemM hdiff
  have hpull := condExp_mul_of_stronglyMeasurable_left (m := ℱ i)
    (f := fun ω => sgdNoise D i ω) (g := fun ω => sgdNoise D j ω - sgdNoise D i ω)
    (hf := sgdNoise_stronglyMeasurable D hD_sa i) hprod_int hX_int
  have hzero := sgdNoise_condExp_sub_eq_zero hD_int hD_sa hD_cond hij
  have hzero' : μ[fun ω => sgdNoise D j ω - sgdNoise D i ω | ℱ i] =ᵐ[μ] 0 := by
    simpa [Pi.sub_apply] using hzero
  have hpull' : μ[fun ω => sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω) | ℱ i] =ᵐ[μ]
      (fun ω => sgdNoise D i ω) * μ[fun ω => sgdNoise D j ω - sgdNoise D i ω | ℱ i] := by
    simpa [Pi.mul_apply] using hpull
  have hcross_cond : μ[fun ω => sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω) | ℱ i] =ᵐ[μ] 0 := by
    filter_upwards [hpull', hzero'] with ω h1 h2
    simp only [Pi.mul_apply] at h1 ⊢
    rw [h1, h2]
    simp
  calc ∫ ω, sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω) ∂μ
      = ∫ ω, (μ[fun ω => sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω) | ℱ i] ω) ∂μ :=
        (MeasureTheory.integral_condExp (m := ℱ i) (m₀ := m) (μ := μ)
          (f := fun ω => sgdNoise D i ω * (sgdNoise D j ω - sgdNoise D i ω))
          (hm := ℱ.le i)).symm
    _ = ∫ ω, 0 ∂μ := by simpa using integral_congr_ae hcross_cond
    _ = 0 := by simp

/-- Orthogonality identity: the squared `L²` norm of an increment splits additively into the
squared norms of the endpoints. -/
theorem sgdNoise_l2_energy_add [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal))
    {m n : ℕ} (hmn : m ≤ n) :
    ∫ ω, (sgdNoise D n ω)^2 ∂μ =
      ∫ ω, (sgdNoise D m ω)^2 ∂μ + ∫ ω, (sgdNoise D n ω - sgdNoise D m ω)^2 ∂μ := by
  have hmemM := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m
  have hmemN := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n
  have hdiff : MemLp (sgdNoise D n - sgdNoise D m) 2 μ := hmemN.sub hmemM
  have hsqM_int : Integrable (fun ω => (sgdNoise D m ω)^2) μ := hmemM.integrable_sq
  have hsqX_int : Integrable (fun ω => (sgdNoise D n ω - sgdNoise D m ω)^2) μ :=
    hdiff.integrable_sq
  have hcross_int : Integrable
      (fun ω => sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)) μ :=
    MemLp.integrable_mul (p := 2) (q := 2) hmemM hdiff
  have hexpand : (fun ω => (sgdNoise D n ω)^2) =
      fun ω => (sgdNoise D m ω)^2 + (sgdNoise D n ω - sgdNoise D m ω)^2
        + (sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω))
        + (sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)) := by
    funext ω
    ring
  rw [hexpand]
  rw [show (fun ω => (sgdNoise D m ω)^2 + (sgdNoise D n ω - sgdNoise D m ω)^2
        + sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)
        + sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω))
      = fun ω => (sgdNoise D m ω)^2
        + ((sgdNoise D n ω - sgdNoise D m ω)^2
          + (sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)
            + sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω))) from by
    funext ω
    ring]
  have hCC : Integrable (fun ω => sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)
        + sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)) μ :=
    hcross_int.add hcross_int
  have hBC : Integrable (fun ω => (sgdNoise D n ω - sgdNoise D m ω)^2
        + (sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω)
          + sgdNoise D m ω * (sgdNoise D n ω - sgdNoise D m ω))) μ :=
    hsqX_int.add hCC
  rw [integral_add hsqM_int hBC]
  rw [integral_add hsqX_int hCC]
  rw [integral_add hcross_int hcross_int]
  rw [sgdNoise_l2_cross_eq_zero hD_int hD_sa hD_cond h_l2 hmn]
  ring

/-- The squared `L²` norm of an `L²` function equals the integral of its square. -/
theorem lp_norm_sq_eq_integral {f : Ω → ℝ} (hf : MemLp f 2 μ) :
    ‖hf.toLp f‖ ^ 2 = ∫ ω, (f ω)^2 ∂μ := by
  rw [show ‖hf.toLp f‖ ^ 2 = inner ℝ (hf.toLp f) (hf.toLp f) from (real_inner_self_eq_norm_sq _).symm]
  rw [MeasureTheory.L2.inner_def]
  apply integral_congr_ae
  filter_upwards [MemLp.coeFn_toLp hf] with ω hcoe
  rw [hcoe]
  simp

/-- The same identity with the integral on the left. -/
theorem integral_sq_eq_lp_norm_sq {f : Ω → ℝ} (hf : MemLp f 2 μ) :
    ∫ ω, (f ω)^2 ∂μ = ‖hf.toLp f‖ ^ 2 := (lp_norm_sq_eq_integral hf).symm

/-- Orthogonality identity in `L²` norm form. -/
theorem sgdNoise_lp_norm_sq_add [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal))
    {m n : ℕ} (hmn : m ≤ n) :
    ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n)‖ ^ 2 =
      ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m).toLp (sgdNoise D m)‖ ^ 2 +
        ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n) -
          (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m).toLp (sgdNoise D m)‖ ^ 2 := by
  have h1 := sgdNoise_l2_energy_add hD_int hD_sa hD_cond h_l2 hmn
  have hmemM := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m
  have hmemN := sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n
  have hdiff : MemLp (sgdNoise D n - sgdNoise D m) 2 μ := hmemN.sub hmemM
  rw [integral_sq_eq_lp_norm_sq hmemN, integral_sq_eq_lp_norm_sq hmemM] at h1
  have h3 : (∫ ω, (sgdNoise D n ω - sgdNoise D m ω)^2 ∂μ) =
      ‖hdiff.toLp (sgdNoise D n - sgdNoise D m)‖ ^ 2 := by
    simpa [Pi.sub_apply] using integral_sq_eq_lp_norm_sq hdiff
  rw [h3] at h1
  rwa [MemLp.toLp_sub] at h1

/-- The `L²` norm of a martingale is nondecreasing. -/
theorem sgdNoise_lp_norm_mono [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal))
    {m n : ℕ} (hmn : m ≤ n) :
    ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m).toLp (sgdNoise D m)‖ ≤
      ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n)‖ := by
  have h := sgdNoise_lp_norm_sq_add hD_int hD_sa hD_cond h_l2 hmn
  have hle : ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m).toLp (sgdNoise D m)‖ ^ 2 ≤
      ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n)‖ ^ 2 := by
    rw [h]
    nlinarith [sq_nonneg (‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n) -
      (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 m).toLp (sgdNoise D m)‖)]
  exact le_of_sq_le_sq hle (norm_nonneg _)

/-- The `L²` norm of a partial sum is bounded by the `L²` bound. -/
theorem sgdNoise_lp_norm_bdd [IsProbabilityMeasure μ]
    (hD_sa : StronglyAdapted ℱ D)
    (C : NNReal) (hC : ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) (n : ℕ) :
    ‖(sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ n).toLp (sgdNoise D n)‖ ≤ (C : ℝ) := by
  rw [Lp.norm_toLp (sgdNoise D n) (sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ n)]
  have h1 : ENNReal.toReal (eLpNorm (sgdNoise D n) 2 μ) ≤ (C : ℝ) := by
    rw [← ENNReal.toReal_ofReal (C.coe_nonneg)]
    simpa using
        (ENNReal.toReal_le_toReal
          (ne_of_lt (lt_of_le_of_lt (hC n) (ENNReal.coe_lt_top (r := C))))
          (lt_top_iff_ne_top.mp (ENNReal.coe_lt_top (r := C)))).2 (hC n)
  exact h1

/-- `L²`-bounded martingale increments are `L²`-Cauchy. -/
theorem sgdNoise_lpNorm_cauchy_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    ∀ ε : ℝ, 0 < ε → ∃ N : ℕ, ∀ i j, N ≤ i → N ≤ j → i ≤ j →
      ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j).toLp (sgdNoise D j) -
        (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i).toLp (sgdNoise D i)‖ ≤ ε := by
  intro ε hε
  let a : ℕ → ℝ := fun n =>
    ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n)‖
  have hmono : Monotone a := fun n m hmn => sgdNoise_lp_norm_mono hD_int hD_sa hD_cond h_l2 hmn
  obtain ⟨C, hC⟩ := h_l2
  have hbdd : BddAbove (Set.range a) := by
    refine ⟨(C : ℝ), ?_⟩
    rintro _ ⟨n, rfl⟩
    exact sgdNoise_lp_norm_bdd hD_sa C hC n
  set L : ℝ := ⨆ n, a n
  have hL : Tendsto a atTop (𝓝 L) := by
    simpa [L] using tendsto_atTop_ciSup hmono hbdd
  have hL2 : Tendsto (fun n => a n ^ 2) atTop (𝓝 (L ^ 2)) := hL.pow 2
  have hε2 : 0 < ε ^ 2 := pow_pos hε 2
  have hhalf_pos : 0 < ε ^ 2 / 2 := by positivity
  have h2 : ∀ᶠ n in atTop, |a n ^ 2 - L ^ 2| < ε ^ 2 / 2 := by
    have h := hL2.eventually (Metric.ball_mem_nhds (L ^ 2) hhalf_pos)
    simpa [Metric.mem_ball, dist_eq_norm] using h
  rw [Filter.eventually_atTop] at h2
  obtain ⟨N1, hN1⟩ := h2
  refine ⟨N1, fun i j hNi hNj hij => ?_⟩
  have hni := hN1 i (le_trans hNi (le_refl _))
  have hnj := hN1 j (le_trans hNj (le_refl _))
  have hsq : ‖(sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ j).toLp (sgdNoise D j) -
        (sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ i).toLp (sgdNoise D i)‖ ^ 2 ≤ ε ^ 2 := by
    have hi : 0 ≤ a i := norm_nonneg _
    have hle : a i ^ 2 ≤ a j ^ 2 := by
      nlinarith [hmono hij, hi, sq_nonneg (a j - a i)]
    have habs : |a j ^ 2 - a i ^ 2| < ε ^ 2 := by
      have h1' : |a j ^ 2 - L ^ 2| < ε ^ 2 / 2 := by simpa using hnj
      have h2' : |L ^ 2 - a i ^ 2| < ε ^ 2 / 2 := by simpa [abs_sub_comm] using hni
      calc |a j ^ 2 - a i ^ 2| = |(a j ^ 2 - L ^ 2) + (L ^ 2 - a i ^ 2)| := by
            rw [show a j ^ 2 - a i ^ 2 = (a j ^ 2 - L ^ 2) + (L ^ 2 - a i ^ 2) by ring]
        _ ≤ |a j ^ 2 - L ^ 2| + |L ^ 2 - a i ^ 2| := abs_add_le _ _
        _ < ε ^ 2 / 2 + ε ^ 2 / 2 := add_lt_add h1' h2'
        _ = ε ^ 2 := by ring
    have hlt : a j ^ 2 - a i ^ 2 < ε ^ 2 := by
      rw [abs_of_nonneg (by linarith [hle])] at habs
      linarith
    have hsq' : a j ^ 2 - a i ^ 2 =
        ‖(sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ j).toLp (sgdNoise D j) -
          (sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ i).toLp (sgdNoise D i)‖ ^ 2 := by
      rw [show a j ^ 2 = ‖(sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ j).toLp (sgdNoise D j)‖ ^ 2 from by rfl,
        show a i ^ 2 = ‖(sgdNoise_memLp_of_l2Bdd hD_sa ⟨C, hC⟩ i).toLp (sgdNoise D i)‖ ^ 2 from by rfl,
        sgdNoise_lp_norm_sq_add hD_int hD_sa hD_cond ⟨C, hC⟩ hij]
      ring
    rw [← hsq']
    exact le_of_lt hlt
  exact le_of_sq_le_sq hsq (by positivity)

/-- `L²`-bounded martingale increments are Cauchy in the `L²` seminorm. -/
theorem sgdNoise_l2Cauchy_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    ∀ ε : ℝ≥0∞, 0 < ε → ∃ N : ℕ, ∀ i j, N ≤ i → N ≤ j → i ≤ j →
      eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ ≤ ε := by
  intro ε hε
  by_cases htop : ε = ∞
  · refine ⟨0, fun i j _ _ _ => ?_⟩
    rw [htop]
    exact le_top
  · have hεreal : 0 < ε.toReal := ENNReal.toReal_pos_iff.mpr ⟨hε, lt_top_iff_ne_top.mpr htop⟩
    obtain ⟨N, hN⟩ := sgdNoise_lpNorm_cauchy_of_l2Bdd hD_int hD_sa hD_cond h_l2 ε.toReal hεreal
    refine ⟨N, fun i j hNi hNj hij => ?_⟩
    have hnorm := hN i j hNi hNj hij
    have hmem_diff : MemLp (sgdNoise D j - sgdNoise D i) 2 μ :=
      (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j).sub (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i)
    have hconv : eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ =
        ENNReal.ofReal ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j).toLp (sgdNoise D j) -
          (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i).toLp (sgdNoise D i)‖ := by
      have h1 : eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ =
          ENNReal.ofReal (ENNReal.toReal (eLpNorm (sgdNoise D j - sgdNoise D i) 2 μ)) :=
        (ENNReal.ofReal_toReal (ne_of_lt hmem_diff.2)).symm
      rw [h1, ← Lp.norm_toLp (sgdNoise D j - sgdNoise D i) hmem_diff, MemLp.toLp_sub]
    rw [hconv, ← ENNReal.ofReal_toReal htop]
    exact ENNReal.ofReal_le_ofReal hnorm

/-- An `L²`-bounded martingale is uniformly integrable in `L²`: orthogonality gives Cauchy,
completeness of `L²` gives the limit, and Vitali/UI-of-convergent-sequences gives UI. -/
theorem sgdNoise_uniformIntegrable_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    UniformIntegrable (sgdNoise D) 2 μ := by
  let f : ℕ → Lp ℝ 2 μ := fun n => (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n).toLp (sgdNoise D n)
  have hcau : CauchySeq f := by
    rw [Metric.cauchySeq_iff]
    intro ε hε
    obtain ⟨N, hN⟩ := sgdNoise_lpNorm_cauchy_of_l2Bdd hD_int hD_sa hD_cond h_l2 (ε / 2) (half_pos hε)
    refine ⟨N, fun i hNi j hNj => ?_⟩
    rcases le_total i j with hij | hji
    · have h := hN i j hNi hNj hij
      have hdist : dist (f i) (f j) = ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j).toLp (sgdNoise D j) -
            (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i).toLp (sgdNoise D i)‖ := by
        rw [dist_eq_norm]
        rw [show f i - f j = -(f j - f i) by abel]
        rw [norm_neg]
      rw [hdist]
      exact lt_of_le_of_lt h (by linarith [hε])
    · have h := hN j i hNj hNi hji
      have hdist : dist (f i) (f j) =
          ‖(sgdNoise_memLp_of_l2Bdd hD_sa h_l2 i).toLp (sgdNoise D i) -
            (sgdNoise_memLp_of_l2Bdd hD_sa h_l2 j).toLp (sgdNoise D j)‖ := by
        simp [f, dist_eq_norm]
      rw [hdist]
      exact lt_of_le_of_lt h (by linarith [hε])
  let g : Lp ℝ 2 μ := limUnder atTop f
  have hL : Tendsto f atTop (𝓝 g) := hcau.tendsto_limUnder
  have hmemL : MemLp (g : Ω → ℝ) 2 μ := Lp.memLp g
  have hconv : Tendsto (fun n => eLpNorm (sgdNoise D n - (g : Ω → ℝ)) 2 μ) atTop (𝓝 0) := by
    have h := (MeasureTheory.Lp.tendsto_Lp_iff_tendsto_eLpNorm''
      (f := fun n => sgdNoise D n)
      (f_ℒp := fun n => sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n)
      (f_lim := (g : Ω → ℝ)) (f_lim_ℒp := hmemL)).mp
      (by simpa [f, g, MemLp.coeFn_toLp] using hL)
    simpa [f, g, MemLp.coeFn_toLp] using h
  have hUnif : UnifIntegrable (sgdNoise D) 2 μ :=
    unifIntegrable_of_tendsto_Lp (p := 2) (by norm_num) (by norm_num)
      (fun n => sgdNoise_memLp_of_l2Bdd hD_sa h_l2 n) hmemL hconv
  refine ⟨(fun n => (sgdNoise_stronglyMeasurable D hD_sa n).mono (ℱ.le n) |>.aestronglyMeasurable),
    hUnif, ?_⟩
  obtain ⟨C, hC⟩ := h_l2
  exact ⟨C, fun n => hC n⟩

/-- **Main theorem (scoped SGD L² limit-in-L², no uniform-integrability hypothesis).**

Under the martingale hypotheses (`hD_int` / `hD_sa` / `hD_cond`) and the uniform `L²` bound
`h_l2` alone, the SGD noise partial sums converge in `L²` to the limit process
`ℱ.limitProcess (sgdNoise D) μ`:

`Tendsto (fun n => eLpNorm (sgdNoise D n - ℱ.limitProcess (sgdNoise D) μ) 2 μ) atTop (𝓝 0)`.

The former explicit `hUI` hypothesis is now *derived*: `sgdNoise_uniformIntegrable_of_l2Bdd`
proves that an `L²`-bounded martingale is uniformly integrable in `L²`, using the Doob
`L²` orthogonality identity (the cross term vanishes by the conditional expectation of the
increment) and completeness of `L²`. The proof combines

1. Doob `L¹` a.e. convergence (`Submartingale.ae_tendsto_limitProcess`) and
   `MemLp` of the limit process (`Submartingale.memLp_limitProcess`) from `h_l2`,
2. the derived `UniformIntegrable` from `sgdNoise_uniformIntegrable_of_l2Bdd`,
3. the `L²` Vitali convergence theorem (`tendsto_Lp_finite_of_tendsto_ae`).

So the a.e. contrast `sgdNoise_ae_tendsto_of_l2Bdd` is retained: it shows the same `L²`
bound yields a.e. convergence with no extra hypothesis, and the new theorem shows that for
martingales this already suffices for `L²` convergence. -/
theorem sgdNoise_tendsto_l2_of_l2Bdd [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal)) :
    Tendsto (fun n => eLpNorm (sgdNoise D n - ℱ.limitProcess (sgdNoise D) μ) 2 μ) atTop (𝓝 0) := by
  obtain ⟨C, hC⟩ := h_l2
  have hsub : Submartingale (sgdNoise D) ℱ μ :=
    sgdNoise_submartingale D hD_int hD_sa hD_cond
  have hbdd1 : ∀ n, eLpNorm (sgdNoise D n) 1 μ ≤ (C : ENNReal) :=
    sgdNoise_l1Bdd_of_l2Bdd hD_sa C hC
  have hfg : ∀ᵐ ω ∂μ,
      Tendsto (fun n => sgdNoise D n ω) atTop (𝓝 (ℱ.limitProcess (sgdNoise D) μ ω)) :=
    hsub.ae_tendsto_limitProcess hbdd1
  have hg' : MemLp (ℱ.limitProcess (sgdNoise D) μ) 2 μ :=
    hsub.memLp_limitProcess (p := 2) hC
  have hfa : ∀ n, AEStronglyMeasurable (sgdNoise D n) μ :=
    fun n => (sgdNoise_stronglyMeasurable D hD_sa n).mono (ℱ.le n) |>.aestronglyMeasurable
  have hUI : UniformIntegrable (sgdNoise D) 2 μ :=
    sgdNoise_uniformIntegrable_of_l2Bdd hD_int hD_sa hD_cond ⟨C, hC⟩
  exact tendsto_Lp_finite_of_tendsto_ae (p := 2) (by norm_num) (by norm_num) hfa hg' hUI.2.1 hfg

/-- **Corollary: the explicit-`hUI` formulation.** Under the martingale hypotheses and
`hUI : UniformIntegrable (sgdNoise D) 2 μ`, the SGD noise partial sums converge in `L²`
to the limit process.  This specializes to `sgdNoise_tendsto_l2_of_l2Bdd`, whose
`L²`-bounded main theorem derives `hUI` from `h_l2`. -/
theorem sgdNoise_tendsto_l2_of_uniformIntegrable [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (hUI : UniformIntegrable (sgdNoise D) 2 μ) :
    Tendsto (fun n => eLpNorm (sgdNoise D n - ℱ.limitProcess (sgdNoise D) μ) 2 μ) atTop (𝓝 0) := by
  obtain ⟨C, hC⟩ := hUI.2.2
  exact sgdNoise_tendsto_l2_of_l2Bdd hD_int hD_sa hD_cond ⟨C, hC⟩

end L2BoundedMartingaleUI

#print axioms LeanFormalization.SGDLimitL2.sgdNoise_tendsto_l2_of_l2Bdd
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_uniformIntegrable_of_l2Bdd
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_tendsto_l2_of_uniformIntegrable
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_ae_tendsto_of_l2Bdd
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_l2Cauchy_of_summable_l2_norms
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_sub_eq_sum_shift

end SGDLimitL2
end LeanFormalization