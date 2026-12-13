import Mathlib
import LeanFormalization.RenyiDivergenceMeasure

/-!
# The Gaussian mechanism, formalized

The additive-noise Gaussian mechanism for a **real-valued query with a stated L2
sensitivity**, and its Rényi-divergence guarantee, derived from the measure-theoretic
Gaussian divergence already proved in `RenyiDivergenceMeasure.lean` (matrix row 34).

## What this closes

Before this module the Lean development contained the Gaussian mechanism's *algebra* — the
completed-square integral, the scalar divergence `D_α = α·Δ²/(2σ²)`, the diagonal
multivariate extension, and the `(ε,δ)` conversion bracket — but **no mechanism**: nothing
modelled "release `q x + Z` with `Z ~ N(0, σ²)`", and nothing connected a *query sensitivity*
to the divergence at all. `internal/dpmechanism` implements exactly that pipeline in Go
(Box–Muller over `crypto/rand`, clipping, accounting), and `docs/DP_RELEASE_BOUNDARY.md`
records that no production path combines it end to end. The mechanism layer is what the
formal side was missing.

## What is established

* `gaussianRDP_integral_general` / `gaussianRDPBound_measure_general` — the divergence of two
  normals with the **same variance and arbitrary means** is exactly `α·(m₂−m₁)²/(2σ²)`. The
  existing `gaussianRDPBound_measure` is the special case `m₁ = 0`.
* `gaussianMechanism_rdp` — for a query `q` with `|q x − q x′| ≤ Δ`, the mechanism's output
  distributions on adjacent inputs satisfy `D_α(M(x) ‖ M(x′)) ≤ α·Δ²/(2σ²)`.
* `gaussianMechanism_calibrated` — the calibration form: `α·Δ² ≤ 2·ε·σ²` gives the
  `(α, ε)`-RDP step, i.e. the noise scale that buys a target divergence.
* `gaussianMechanism_rdp_attained` — the bound is **attained** at `Δ = |q x − q x′|`, so it is
  not a loose-only estimate.
* `gaussianMechanism_sensitivity_load_bearing` — a machine-checked negative control: two
  inputs two apart, with the bound claimed for `Δ = 1`, violate it (`α·4/2 = 4 > 1`). The
  sensitivity hypothesis is load-bearing, not decoration.

## Scope, stated openly

* **The model, not the binary.** This is the distributional mechanism over `ℝ` with a scalar
  query. `internal/dpmechanism`'s Go implementation — the clipping, the Box–Muller sampler,
  the concurrency-serialized budget check — is **not** refined here; that correspondence is
  empirical (`internal/dpmechanism/*_test.go`) and is tracked as an acknowledged open gap.
* **`(ε,δ)`, not just RDP.** The conversion from this RDP step to `(ε,δ)` is the explicit
  rational bracket of `Refinement/GaussianApproxDP.lean` (matrix row 39); it is not restated
  or strengthened here, and no exact `(ε,δ)` theorem is claimed.
* **Composition.** Multi-round composition is the product-measure result of
  `RenyiDivergenceCompose.lean` (matrix row 35), not reproved here.
* **Sensitivity is an input.** As in the Go package, the sensitivity is supplied by the
  integrator and must match the clipping and aggregation rule actually used; nothing here
  derives it from a clipping norm.
* The multivariate (vector-valued) mechanism is the diagonal-`Σ` result of
  `RenyiDivergenceMultivariate.lean` (matrix row 37); the correlated case remains open.
-/

namespace LeanFormalization

open MeasureTheory

/-- **The Gaussian RDP integrand for arbitrary means.** The ratio `q^α / p^(α-1)` of two
    normal densities with the same variance is a *shifted* normal density times the
    completed-square constant, with the shift `m₁ + α(m₂ − m₁)`. -/
theorem gaussianRDP_integrand_general (sigma m1 m2 alpha x : ℝ) (hsigma : sigma ≠ 0) :
    (gaussianDensity m2 sigma x) ^ alpha / (gaussianDensity m1 sigma x) ^ (alpha - 1) =
      (1 / Real.sqrt (2 * Real.pi * sigma ^ 2)) *
        Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2)) *
        Real.exp (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)) := by
  have hs2 : (0 : ℝ) < sigma ^ 2 := sq_pos_of_ne_zero hsigma
  have hA : (0 : ℝ) < 2 * Real.pi * sigma ^ 2 := by nlinarith [Real.pi_pos]
  have hinv : (0 : ℝ) < 1 / Real.sqrt (2 * Real.pi * sigma ^ 2) := by positivity
  unfold gaussianDensity
  rw [Real.mul_rpow (by positivity) (by positivity),
    Real.mul_rpow (by positivity) (by positivity)]
  rw [← Real.exp_mul, ← Real.exp_mul]
  rw [← div_mul_div_comm]
  rw [← Real.rpow_sub hinv]
  have hsub : alpha - (alpha - 1) = 1 := by ring
  rw [hsub, Real.rpow_one]
  rw [← Real.exp_sub]
  rw [show -(x - m2) ^ 2 / (2 * sigma ^ 2) * alpha -
          (-(x - m1) ^ 2 / (2 * sigma ^ 2) * (alpha - 1)) =
        alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2) +
          (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)) by ring]
  rw [Real.exp_add]
  ring

/-- **The general-mean completed-square integral.** For `p = N(m₁, σ²)` and `q = N(m₂, σ²)`,

      ∫ q^α / p^(α−1) dx = exp(α(α−1)·(m₂−m₁)² / (2σ²)),

    the mean difference playing the role `delta` plays in `gaussianRDP_integral`. -/
theorem gaussianRDP_integral_general (sigma m1 m2 alpha : ℝ) (hsigma : sigma ≠ 0) :
    (∫ x : ℝ, (gaussianDensity m2 sigma x) ^ alpha /
        (gaussianDensity m1 sigma x) ^ (alpha - 1) ∂volume) =
      Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2)) := by
  rw [show (fun x : ℝ => (gaussianDensity m2 sigma x) ^ alpha /
        (gaussianDensity m1 sigma x) ^ (alpha - 1))
      = (fun x : ℝ => (1 / Real.sqrt (2 * Real.pi * sigma ^ 2)) *
        Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2)) *
        Real.exp (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)))
    from funext (gaussianRDP_integrand_general sigma m1 m2 alpha · hsigma)]
  rw [show (fun x : ℝ => (1 / Real.sqrt (2 * Real.pi * sigma ^ 2)) *
        Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2)) *
        Real.exp (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)))
      = (fun x : ℝ => ((1 / Real.sqrt (2 * Real.pi * sigma ^ 2)) *
        Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2))) *
        Real.exp (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)))
    from funext (fun x => by ring)]
  rw [MeasureTheory.integral_const_mul (μ := volume)
    (r := (1 / Real.sqrt (2 * Real.pi * sigma ^ 2)) *
      Real.exp (alpha * (alpha - 1) * (m2 - m1) ^ 2 / (2 * sigma ^ 2)))
    (f := fun x : ℝ => Real.exp (-(x - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)))]
  rw [show (fun a : ℝ => Real.exp (-(a - (m1 + alpha * (m2 - m1))) ^ 2 / (2 * sigma ^ 2)))
      = (fun a : ℝ => Real.exp (-(1 / (2 * sigma ^ 2)) * (a - (m1 + alpha * (m2 - m1))) ^ 2))
    from funext (fun a => by congr 1; ring)]
  rw [gaussianIntegral_shift (1 / (2 * sigma ^ 2)) (m1 + alpha * (m2 - m1))]
  have hsqrt : Real.sqrt (Real.pi / (1 / (2 * sigma ^ 2))) =
      Real.sqrt (2 * Real.pi * sigma ^ 2) := by congr 1; field_simp
  rw [hsqrt]
  have hA : (0 : ℝ) < 2 * Real.pi * sigma ^ 2 := by
    have : (0 : ℝ) < sigma ^ 2 := sq_pos_of_ne_zero hsigma
    nlinarith [Real.pi_pos]
  have hne : Real.sqrt (2 * Real.pi * sigma ^ 2) ≠ 0 := ne_of_gt (Real.sqrt_pos.mpr hA)
  field_simp

/-- **The Gaussian RDP bound for arbitrary means.** `D_α(N(m₁,σ²) ‖ N(m₂,σ²))` is exactly
    `α·(m₂−m₁)²/(2σ²)`. `gaussianRDPBound_measure` is the `m₁ = 0` case. -/
theorem gaussianRDPBound_measure_general (sigma m1 m2 alpha : ℝ)
    (hsigma : sigma ≠ 0) (halpha : alpha ≠ 1) :
    RenyiDivergenceMeasure (gaussianDensity m1 sigma) (gaussianDensity m2 sigma) alpha volume
      = alpha * (m2 - m1) ^ 2 / (2 * sigma ^ 2) := by
  unfold RenyiDivergenceMeasure
  rw [gaussianRDP_integral_general sigma m1 m2 alpha hsigma, Real.log_exp]
  have hne : alpha - 1 ≠ 0 := sub_ne_zero.mpr halpha
  field_simp

/-- The output density of the Gaussian mechanism on input `x`: the release is `q x + Z`
    with `Z ~ N(0, σ²)`, so its law has density `gaussianDensity (q x) σ`. -/
noncomputable def gaussianMechanismRelease {ι : Type*} (q : ι → ℝ) (sigma : ℝ) (x : ι) :
    ℝ → ℝ :=
  gaussianDensity (q x) sigma

/-- A Gaussian mechanism: a real-valued query, its L2 sensitivity, and the noise scale.

    `sensitivity` is an input, exactly as in `internal/dpmechanism`: the integrator owns its
    correctness against the clipping and aggregation rule actually used. -/
structure GaussianMechanism (ι : Type*) where
  /-- The query whose value is released (after noise). -/
  query : ι → ℝ
  /-- The L2 sensitivity of `query` under the adjacency relation in force. -/
  sensitivity : ℝ
  /-- The standard deviation of the additive Gaussian noise. -/
  sigma : ℝ

/-- **The mechanism guarantee.** For adjacent inputs whose query values differ by at most the
    sensitivity, the mechanism's Rényi divergence of order `α` is at most
    `α·Δ²/(2σ²)` — the `(α, α·Δ²/(2σ²))`-RDP step the accountant consumes. -/
theorem gaussianMechanism_rdp {ι : Type*} (q : ι → ℝ) (sigma delta alpha : ℝ) (x x' : ι)
    (hsigma : sigma ≠ 0) (halpha : alpha ≠ 1) (halpha0 : 0 ≤ alpha)
    (hsen : |q x - q x'| ≤ delta) :
    RenyiDivergenceMeasure (gaussianMechanismRelease q sigma x)
        (gaussianMechanismRelease q sigma x') alpha volume
      ≤ alpha * delta ^ 2 / (2 * sigma ^ 2) := by
  have hd0 : 0 ≤ delta := le_trans (abs_nonneg _) hsen
  have hsq : (q x - q x') ^ 2 ≤ delta ^ 2 := by
    have h1 : (q x - q x') ^ 2 = |q x - q x'| ^ 2 := (sq_abs _).symm
    nlinarith [abs_nonneg (q x - q x'), sq_nonneg (delta - |q x - q x'|), h1]
  have hden : 0 < 2 * sigma ^ 2 := by
    have : 0 < sigma ^ 2 := sq_pos_of_ne_zero hsigma
    linarith
  unfold gaussianMechanismRelease
  rw [gaussianRDPBound_measure_general sigma (q x) (q x') alpha hsigma halpha]
  rw [show (q x' - q x) ^ 2 = (q x - q x') ^ 2 by ring]
  rw [div_le_div_iff_of_pos_right hden]
  nlinarith [hsq, halpha0]

/-- **Calibration.** The noise scale that buys a target RDP: if `α·Δ² ≤ 2·ε·σ²` then the
    mechanism's divergence is at most `ε`. Reading it as a design rule, the scale
    `σ² ≥ α·Δ²/(2ε)` suffices. -/
theorem gaussianMechanism_calibrated {ι : Type*} (q : ι → ℝ) (sigma delta eps alpha : ℝ)
    (x x' : ι) (hsigma : sigma ≠ 0) (halpha : alpha ≠ 1) (halpha0 : 0 ≤ alpha)
    (hsen : |q x - q x'| ≤ delta) (hcal : alpha * delta ^ 2 ≤ 2 * eps * sigma ^ 2) :
    RenyiDivergenceMeasure (gaussianMechanismRelease q sigma x)
        (gaussianMechanismRelease q sigma x') alpha volume ≤ eps := by
  refine le_trans (gaussianMechanism_rdp q sigma delta alpha x x' hsigma halpha halpha0 hsen) ?_
  have hden : 0 < 2 * sigma ^ 2 := by
    have : 0 < sigma ^ 2 := sq_pos_of_ne_zero hsigma
    linarith
  rw [div_le_iff₀ hden]
  nlinarith [hcal]

/-- **The bound is attained, not merely an upper estimate.** Two inputs one apart, sensitivity
    `Δ = 1`, `σ = 1`, `α = 2`: the divergence is exactly `2·1/(2·1) = 1`, the value the bound
    predicts. -/
theorem gaussianMechanism_rdp_attained :
    RenyiDivergenceMeasure
        (gaussianMechanismRelease (![0, 1] : Fin 2 → ℝ) 1 0)
        (gaussianMechanismRelease (![0, 1] : Fin 2 → ℝ) 1 1) 2 volume
      = 2 * (1 : ℝ) ^ 2 / (2 * (1 : ℝ) ^ 2) := by
  rw [gaussianMechanismRelease, gaussianMechanismRelease,
    gaussianRDPBound_measure_general 1 (![0, 1] 0) (![0, 1] 1) 2 (by norm_num) (by norm_num)]
  norm_num

/-- **Sensitivity is load-bearing.** Two inputs two apart, with the bound claimed for
    `Δ = 1`: the true divergence is `α·4/(2σ²)`, which exceeds `α·1/(2σ²)`. A machine-checked
    witness that the sensitivity hypothesis in `gaussianMechanism_rdp` cannot be dropped. -/
theorem gaussianMechanism_sensitivity_load_bearing :
    ∃ (q : Fin 2 → ℝ) (sigma delta alpha : ℝ) (x x' : Fin 2),
      sigma ≠ 0 ∧ alpha ≠ 1 ∧ 0 ≤ alpha ∧
        ¬ (RenyiDivergenceMeasure (gaussianMechanismRelease q sigma x)
            (gaussianMechanismRelease q sigma x') alpha volume
          ≤ alpha * delta ^ 2 / (2 * sigma ^ 2)) := by
  refine ⟨![0, 2], 1, 1, 2, 0, 1, by norm_num, by norm_num, by norm_num, ?_⟩
  rw [gaussianMechanismRelease, gaussianMechanismRelease,
    gaussianRDPBound_measure_general 1 (![0, 2] 0) (![0, 2] 1) 2 (by norm_num) (by norm_num)]
  norm_num

/-- The structure form of the guarantee: for a `GaussianMechanism` whose query respects its
    stated sensitivity, the RDP step is bounded by `α·Δ²/(2σ²)`. -/
theorem GaussianMechanism.rdp_step {ι : Type*} (M : GaussianMechanism ι) (alpha : ℝ)
    (x x' : ι) (hsigma : M.sigma ≠ 0) (halpha : alpha ≠ 1) (halpha0 : 0 ≤ alpha)
    (hsen : |M.query x - M.query x'| ≤ M.sensitivity) :
    RenyiDivergenceMeasure (gaussianMechanismRelease M.query M.sigma x)
        (gaussianMechanismRelease M.query M.sigma x') alpha volume
      ≤ alpha * M.sensitivity ^ 2 / (2 * M.sigma ^ 2) :=
  gaussianMechanism_rdp M.query M.sigma M.sensitivity alpha x x' hsigma halpha halpha0 hsen

end LeanFormalization
