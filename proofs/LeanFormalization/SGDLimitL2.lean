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
  partial sums),
* `hUI : UniformIntegrable (sgdNoise D) 2 μ` (**explicit** `L²` uniform-integrability
  hypothesis on the partial sums),

then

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
4. `hUI` is exactly the uniform-integrability hypothesis of the `L²` Vitali convergence
   theorem (`tendsto_Lp_finite_of_tendsto_ae` in
   `Mathlib/MeasureTheory/Function/UniformIntegrable.lean`), which upgrades the a.e. limit to
   the `L²` limit.

The theorem is deliberately *conditional*: `hUI` is an extra hypothesis, not a consequence of
`h_l2` proved here.  Deriving it from the `L²` bound alone is false in general (a uniformly
`L²`-bounded family need not be uniformly integrable), and for martingales the missing step is
Doob's `L²` convergence theorem, which requires the martingale-difference orthogonality
identity `E|Δ_k|²` additivity; Mathlib v4.30.0-rc2 provides only the `L¹` Doob theorem and
the `Lᵖ` limit-process/memLp lemmas, not the `L²` convergence theorem.  See "Gap" below.

## What is *not* claimed

* No `sorry`, no `admit`, no custom axioms, no `unsafe`: every declaration is proved, and
  `#print axioms` on the main theorems reports only the standard axiom trio
  (`propext`, `Classical.choice`, `Quot.sound`).
* **Real-valued, `L²` only.**  The increments and the partial sums are real-valued and the
  exponent is exactly `2`.  Nothing is claimed for a general normed additive group / Banach
  space `E` (no `Lp E`, no `E`-valued SGD noise), and nothing for `p ≠ 2` or general `p`.
* **No general SGD L² limit-in-L² from the `L²` bound alone.**  The `L²` bound by itself
  yields only a.e. convergence (via Doob's `L¹` theorem); the `L²` convergence needs the
  explicit `hUI` hypothesis.  The file does not assert that `h_l2` implies `hUI`, nor that a
  general (possibly biased, dependent, or non-summable) SGD noise converges in `L²`.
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

The honest gap is the step from "uniformly `L²`-bounded martingale differences" to
"`L²`-convergent martingale": the missing input is Doob's `L²` convergence theorem, i.e.
the orthogonality identity that makes `E|∑_{k=m}^{n-1} Δ_k|²` equal to the sum of the
`E|Δ_k|²`, hence Cauchy once `∑_k E|Δ_k|² < ∞`.  `sgdNoise_l2Cauchy_of_summable_l2_norms`
below proves the Cauchy half from an explicit summability condition on the increment `L²`
norms by Minkowski only (no orthogonality needed), but it deliberately stops at Cauchy: the
limit itself needs completeness of `Lp` or the uniform-integrability hypothesis of the main
theorem.  Both are stated explicitly so the gap is visible rather than papered over.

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

/-- **Main theorem (scoped SGD L² limit-in-L²).**

Under the hypotheses

* `hD_int` / `hD_sa` / `hD_cond`: integrable, adapted, zero-conditional-mean SGD noise
  increments (so the partial sums are a martingale),
* `h_l2`: a uniform `L²` bound on the partial sums (gives a.e. convergence by Doob and
  `MemLp` of the limit process),
* `hUI`: **explicit uniform integrability in `L²`** of the partial sums (the strengthening
  beyond the a.s. theorem),

the SGD noise partial sums converge in `L²` to the limit process:

`Tendsto (fun n => eLpNorm (sgdNoise D n - ℱ.limitProcess (sgdNoise D) μ) 2 μ) atTop (𝓝 0)`.

The proof is Doob a.e. convergence (`Submartingale.ae_tendsto_limitProcess`, from the `L¹`
bound obtained from `h_l2`) plus the `L²` Vitali convergence theorem
(`tendsto_Lp_finite_of_tendsto_ae`, from `hUI` and `MemLp` of the limit process via
`Submartingale.memLp_limitProcess`).

`hUI` is *not* derived here: it is the explicit extra hypothesis.  The `L²` bound alone gives
only a.e. convergence, and uniform `L²` boundedness does not in general imply uniform
integrability; the missing martingale-specific step is Doob's `L²` theorem (see the file
documentation). -/
theorem sgdNoise_tendsto_l2_of_uniformIntegrable [IsProbabilityMeasure μ]
    (hD_int : ∀ n, Integrable (D n) μ)
    (hD_sa : StronglyAdapted ℱ D)
    (hD_cond : ∀ n, μ[D n | ℱ n] =ᵐ[μ] 0)
    (h_l2 : ∃ C : NNReal, ∀ n, eLpNorm (sgdNoise D n) 2 μ ≤ (C : ENNReal))
    (hUI : UniformIntegrable (sgdNoise D) 2 μ) :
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
  exact tendsto_Lp_finite_of_tendsto_ae (p := 2) (by norm_num) (by norm_num) hfa hg' hUI.2.1 hfg

/-- **What the `L²` bound alone gives: a.e. convergence, not `L²` convergence.**

Under the same martingale hypotheses and the uniform `L²` bound `h_l2` (but *without* any
uniform-integrability hypothesis), the SGD noise partial sums converge almost everywhere to
a finite limit (Doob's `L¹` theorem applied to the submartingale, after `L² ≤ L¹`).

This is precisely the gap closed by `sgdNoise_tendsto_l2_of_uniformIntegrable`: the same
`L²` hypothesis yields a.e. convergence unconditionally, while the `L²` limit-in-`L²`
statement needs the additional `hUI` hypothesis.  No claim is made here that a.e. convergence
implies `L²` convergence, which is false in general. -/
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

#print axioms LeanFormalization.SGDLimitL2.sgdNoise_tendsto_l2_of_uniformIntegrable
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_ae_tendsto_of_l2Bdd
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_l2Cauchy_of_summable_l2_norms
#print axioms LeanFormalization.SGDLimitL2.sgdNoise_sub_eq_sum_shift

end SGDLimitL2
end LeanFormalization