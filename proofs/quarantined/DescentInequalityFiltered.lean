import Mathlib
import Mathlib.Probability.Process.Filtration
import Mathlib.MeasureTheory.Function.ConditionalExpectation.Basic
import LeanFormalization.Common
import LeanFormalization.Filtration
import LeanFormalization.ConditionalExpectationGradient
import LeanFormalization.DescentInequalityFull

/-!
# QUARANTINED (2026-12-13) -- does not compile (unterminated comment)

Never imported by `proofs/LeanFormalization.lean`, so never compiled by
`lake build`. An explicit build fails immediately:

    lake build LeanFormalization.DescentInequalityFiltered
    -> error: LeanFormalization/DescentInequalityFiltered.lean:123:21: unterminated comment

This file is also the *only* definition site of the name
`descent_inequality_derived`. Three other artifacts cite that name as living in
`DescentInequalityFull.lean`, which declares `descent_inequality_derived_ambient`
instead; those citations are corrected in the same change that moved this file
here.

Kept for the roadmap item it sketches: restating the ambient descent inequality
over the round-`t` history sigma-algebra `f t` rather than the full sigma-algebra
`m`, because the ambient form's `hunbias` hypothesis collapses to `g = grad f`
almost surely, which `FullInfoCounterexample.lean` refutes. A future attempt
should start from the mathematical statement, not from this draft.
-/

namespace LeanFormalization

section FilteredDescent

open scoped MeasureTheory

variable {Ω : Type*} {m : MeasurableSpace Ω} {μ : MeasureTheory.Measure Ω}
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]

/-! # Filtration restatement of the descent inequality

The ambient descent inequality `descent_inequality_derived_ambient`
conditions the one-step recurrence on the full σ-algebra `m`, so its
`hunbias` hypothesis (`E[g | m] = ∇f(θ)`) collapses to `g = ∇f(θ)` a.s.
— the `±1` noise model of `FullInfoCounterexample.lean` is a counterexample.
The restatement below moves the conditioning σ-algebra from the ambient
`m` to the round-`t` history sub-σ-algebra `f t` of a filtration
`f : Filtration n m`, and reuses `ConditionalGradientModel.condExp`
(`ConditionalExpectationGradient.lean`) as the model's conditional
expectation.  The `f t ≤ m` hypothesis is the sub-σ-algebra condition
(given automatically by `Filtration.le' t`, but stated explicitly).

## Deliverable 1 — restated theorem

`descent_inequality_derived` is proved by specializing the ambient
theorem to the conditioning σ-algebra `m := f t`: the one-step bound
`E[‖θ' - θ*‖² | ℱ_t] ≤ (1 - ημ)‖θ - θ*‖² + η²σ²` holds for the
`f t`-conditional expectation.

/-- Restate `descent_inequality_derived_ambient` over a filtration `f : Filtration n m`,
    with `condExp (f t) μ` in place of `condExp m μ`.

    The conditioning σ-algebra is now the history sub-σ-algebra `f t` at round
    `t` (a sub-σ-algebra of the ambient `m`, via `hf : f t ≤ m`).  The
    `hunbias` hypothesis `E[g | ℱ_t] = ∇f(θ)` is the meaningful "unbiased under
    the history" condition rather than the degenerate ambient one.  The
    statement reuses `ConditionalGradientModel.condExp` from
    `ConditionalExpectationGradient.lean` as the model's conditional expectation.

    This is a specialization of the ambient theorem: it is proved by
    instantiating `descent_inequality_derived_ambient` with `m := f t`. -/
theorem descent_inequality_derived
    {n : Type*} [Preorder n] (f : MeasureTheory.Filtration n m) (t : n) (hf : f t ≤ m)
    (θstar : E) (fval : E → ℝ) (grad : E → E)
    (θ : Ω → E) (g : Ω → E)
    (η μsc L σ2 : ℝ)
    (hV_int : MeasureTheory.Integrable (fun ω => ‖θ ω - θstar‖ ^ 2) μ)
    (hinner_int : MeasureTheory.Integrable (fun ω => ⟪θ ω - θstar, g ω⟫) μ)
    (hnormg_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ)
    (hVmeas : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖θ ω' - θstar‖ ^ 2) ω = ‖θ ω - θstar‖ ^ 2)
    (hpull : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ⟪θ ω' - θstar, g ω'⟫) ω = ⟪θ ω - θstar, MeasureTheory.condExp (f t) μ g ω⟧)
    (hunbias : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ g ω = grad (θ ω))
    (hvar : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖grad (θ ω)‖ ^ 2 + σ2)
    (hsc : ∀ x : E, ⟪x - θstar, grad x⟫ ≥ (μsc / 2) * ‖x - θstar‖ ^ 2 + (fval x - fval θstar))
    (hsmooth : ∀ x : E, ‖grad x‖ ^ 2 ≤ 2 * L * (fval x - fval θstar))
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hη : 0 < η ∧ η ≤ 1 / L)
    (hμsc : 0 < μsc)
    (hL : 0 < L)
    (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖θ ω' - η • g ω' - θstar‖ ^ 2) ω ≤ (1 - η * μsc) * ‖θ ω - θstar‖ ^ 2 + η ^ 2 * σ2 := by
  exact DescentInequalityFull.descent_inequality_derived_ambient (m := f t) (θstar := θstar) (fval := fval) (grad := grad)
    (θ := θ) (g := g) (η := η) (μsc := μsc) (L := L) (σ2 := σ2)
    hV_int hinner_int hnormg_int hVmeas hpull hunbias hvar hsc hsmooth hmin hη hμsc hL hσ2

/-- A concrete stochastic-gradient noise model relative to the filtration `f` at
    round `t`: the per-round gradient `g` is integrable, unbiased under the
    history σ-algebra `ℱ_t` (`E[g | ℱ_t] = ∇f(θ)` a.e.), and has bounded
    conditional second moment (`E[‖g‖² | ℱ_t] ≤ ‖∇f(θ)‖² + σ²` a.e.). -/
structure ConcreteNoiseModel (μ : MeasureTheory.Measure Ω) (f : MeasureTheory.Filtration n m) (t : n) (E : Type*) [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E] where
  g : Ω → E
  θ : Ω → E
  θstar : E
  grad : E → E
  fval : E → ℝ
  σ2 : ℝ
  integrable : MeasureTheory.Integrable g μ
  hV_int : MeasureTheory.Integrable (fun ω => ‖θ ω - θstar‖ ^ 2) μ
  hinner_int : MeasureTheory.Integrable (fun ω => ⟪θ ω - θstar, g ω⟫) μ
  hnormg_int : MeasureTheory.Integrable (fun ω => ‖g ω‖ ^ 2) μ
  unbiased : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ g ω = grad (θ ω)
  bounded_var : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖g ω'‖ ^ 2) ω ≤ ‖grad (θ ω)‖ ^ 2 + σ2

/-- Deliverable 2 — concrete noise-model derivation.

    Given a concrete noise model (unbiased under `ℱ_t`, bounded conditional
    second moment) plus the ambient regularity hypotheses, the one-step descent
    recurrence
    `E[‖θ' - θ*‖² | ℱ_t] ≤ (1 - ημ)‖θ - θ*‖² + η²σ²` (a.e.) holds. This
    instantiates the restated theorem (`descent_inequality_derived`) with
    `m := f t`, so the recurrence is derived from an explicit noise model rather
    than assumed. -/
theorem descent_inequality_concrete_noise
    {n : Type*} [Preorder n] (f : MeasureTheory.Filtration n m) (t : n) (hf : f t ≤ m)
    {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E] [CompleteSpace E]
    (θstar : E) (fval : E → ℝ) (grad : E → E) (θ : Ω → E) (η μsc L σ2 : ℝ)
    (H : ConcreteNoiseModel μ f t E)
    (hVmeas : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖θ ω' - θstar‖ ^ 2) ω = ‖θ ω - θstar‖ ^ 2)
    (hpull : ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ⟪θ ω' - θstar, g ω'⟫) ω = ⟪θ ω - θstar, MeasureTheory.condExp (f t) μ g ω⟧)
    (hsc : ∀ x : E, ⟪x - θstar, grad x⟫ ≥ (μsc / 2) * ‖x - θstar‖ ^ 2 + (fval x - fval θstar))
    (hsmooth : ∀ x : E, ‖grad x‖ ^ 2 ≤ 2 * L * (fval x - fval θstar))
    (hmin : ∀ x : E, fval θstar ≤ fval x)
    (hη : 0 < η ∧ η ≤ 1 / L)
    (hμsc : 0 < μsc)
    (hL : 0 < L)
    (hσ2 : 0 ≤ σ2) :
    ∀ᵐ ω ∂μ, MeasureTheory.condExp (f t) μ (fun ω' => ‖θ ω' - η • H.g ω' - θstar‖ ^ 2) ω ≤ (1 - η * μsc) * ‖θ ω - θstar‖ ^ 2 + η ^ 2 * σ2 := by
  apply descent_inequality_derived (f := f) (t := t) (hf := hf)
    (θstar := θstar) (fval := fval) (grad := grad) (θ := θ) (g := H.g) (η := η) (μsc := μsc) (L := L) (σ2 := σ2)
    H.hV_int H.hinner_int H.hnormg_int hVmeas hpull H.unbiased H.bounded_var
    hsc hsmooth hmin hη hμsc hL hσ2

end FilteredDescent

end LeanFormalization