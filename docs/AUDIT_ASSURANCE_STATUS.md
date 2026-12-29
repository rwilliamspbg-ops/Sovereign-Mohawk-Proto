# Assurance Status

> **Frozen 2026-12-04; formal-verification row amended 2026-12-13 (v1.3 toolchain-trust disclosure); assurance row amended 2026-12-15 (#537–#553); performance row amended 2026-12-18 (withdrawn unbacked 30.63 µs SDK figure, per EVIDENCE_INDEX.md entry L1); security-controls row amended 2026-12-19 (the legacy `genesisVK` path is default-deny, not a working commitment-less fallback — see this amendment); formal-verification row amended 2026-12-29 (toolchain-trust count refreshed from the v1.3 figure of 8 to the v1.4 inventory of 11 declarations / 15 syntactic occurrences / 6 files).** Companion to [Claim Boundary v1](CLAIM_BOUNDARY_V1.md). <!-- native-decide-declarations: 11 -->
> Basis: `main` at `ce1bb7c2b` (#617, 2026-12-18; superseding #553 `ce9a398ac`, which merged #551 `90a8425c8` and #552 `933eb6930`); the branches `feat/weighted-avg-limsup`, `feat/stochastic-layer`, and `feat/p122-closeout` are merged. Every row is
> a status, not a score. A row moves only when a named artifact is added or a
> named engagement completes; CI green is not evidence of the row.

**Legend.** **Established** = a named artifact exists and says this. **Partial** =
some evidence exists but does not cover the stated scope. **None** = no evidence
of the stated kind. **Not claimed** = the repository explicitly does not assert it.

## Status as of 2026-12-15

The table's dimension verdicts are unchanged. The entries below record what the
merged items since the last revision established (#537–#553), and name precisely what is
still open. The #552 entry supersedes the "stochastic neighbourhood limsup is still not
proved" phrasing in the #550/#551 entries: that gap is closed in its pathwise form, while
the θ-indexed centered-variance form is delivered only **conditionally on `hident`** by #553 (the unconditional `hident`-free form remains open/blocked):

- **#537 — Groth16/q-SDH re-classified.** `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md`
  records that Groth16 knowledge soundness *is* mechanised in Lean 4 in the algebraic
  group model (Bailey and Miller, USENIX Security 2024), so the gap is adoption, not
  the absence of a proof. Adoption needs a Mathlib migration — this tree pins
  `v4.30.0-rc2`, every candidate pins `v4.33.0`+ and Lake resolves one Mathlib — and
  `is_sound` is generic in the QAP, so `WeightUpdateCircuit` still has to be encoded
  and instantiated here.
- **#538 — Fifth standing assumption.** `Groth16KnowledgeSound` is an explicit
  `structure` in `proofs/Refinement/ZKCircuit.lean`, never an axiom;
  `weight_impl_knowledge_sound` is conditional on it, and
  `weight_impl_accepts_without_relation` is the load-bearing negative control.
  Matrix rows 21/22/49 now read "explicit AGM structure, mechanised externally,
  NOT re-formalised here". README and `docs/EXTERNAL_AUDIT_SCOPE.md` carry
  marker 5; `scripts/ci/check_claim_counts.py` keys off that marker rather than
  the literal "Four".
- **#539 — P1.2 partial, derived not hypothesised.** `Smooth`,
  `smooth_one_step_bound`, `smooth_descentStep_form`,
  `descentStep_eq_shape_of_eq_sigma2_g2` and `not_smooth_fourth_power` are in
  `Theorem6MeasureTheoreticConvergence.lean`; the one-step bound is now derived at
  each layer's own level. Open: the expectation bridge from the pointwise `R`
  bound to the Q arithmetic `g2`, so `convergence_rate_uniform` still takes the
  arithmetic hypothesis.
- **#540 — P1.1 partial.** `mvGaussianDensity` with an explicit `Matrix.PosDef`,
  the `B*B` forms, the `Sigma -> B` link, nonnegativity, normalisation given a
  supplied `B*B`, the diagonal specialisation and the `mvGaussianDensityNaive`
  zero-matrix negative control are in `RenyiDivergenceMultivariateCovariance.lean`.
  Closed: (i) by #543, (ii) by #541 and (iii) by #543 -- via `B := CFC.sqrt S`
  and `CFC.sq_sqrt`, the diagonal recovery `gaussianRDPMeasure_diagonal_recovered`,
  and `gaussianRDPMeasure_correlated_of_posDef`. The `α ≠ 1` side condition is
  **necessary, not incidental**: at `α = 1` the existing `RenyiDivergenceMeasure`
  has prefactor `1/(α−1) = 0` under total division while the RHS is
  `½·muᵀΣ⁻¹mu > 0`, so `..._alpha_one_refuted` refutes the equality and
  `..._tendsto_alpha_one` gives the punctured limit. The `α = 1` special case is
  supplied separately by the KL-aware divergence `renyiDivergenceMeasureKL` and
  `gaussianRDPMeasureKL_of_posDef` (#546), without modifying `RenyiDivergenceMeasure`
  itself.

- **#541 — P1.1, the diagonal Rényi theorem is exactly recovered.**
  `gaussianRDPMeasure_diagonal_recovered` has the same type as the pre-existing
  `gaussianRDPMeasure_diagonal`, so the diagonal RDP bound
  `∑ᵢ α·Δᵢ²/(2σᵢ²)` is proved through the shifted-mean density, closing (ii) above.
  The route is `mvGaussianDensityWithMean` (shifted density, `Matrix.PosDef` explicit),
  `integral_comp_sub_right_volume` (translation invariance of volume on `iota → ℝ`),
  `mvGaussianDensityWithMean_diagonal_eq_prodDensityM` (at `S = diagonal (σ²)` the
  density is the product of the scalar `gaussianDensity`),
  `integral_fintype_prod_volume_eq_prod` (Fubini to per-coordinate scalar integrals)
  and the scalar `gaussianRDP_integral`; `gaussianRDPMeasure_diagonal_shifted` carries
  the mean-`0` vs mean-`Delta` comparison. `#print axioms` on the key declarations is
  standard-only (`propext`, `Classical.choice`, `Quot.sound`); 0 `sorry`. The
  zero-matrix negative control `mvGaussianDensityNaive` is untouched. The
  `S = B*B`-free shifted-mean normalisation is closed by #543 via `B := CFC.sqrt S`,
  so nothing here is open on that account. What remains in row 44 is only the
  `α ≠ 1` side condition, which is necessary (recorded under #542 and #544) and
  not a gap to close; the `α = 1` KL identity was closed by #546 (see below).
  The shifted-mean variant `∫ x, N(mu,S)(x) * x dx = mu` is proved by #547
  (`integral_mul_mvGaussianDensityWithMean`, via the translation `x = y + mu`, the
  centred mean-zero lemma, and normalization).

- **#542 — P1.1, the correlated Rényi divergence, proved given a factorisation.**
  The general non-diagonal `D_alpha = (alpha/2) * mu^T Sigma^-1 mu` is now proved,
  conditional on an explicit `S = B*B` with `B` invertible Hermitian:
  `gaussianRDPMeasure_correlated_of_mul_mul` states exactly
  `alpha / 2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu)` for `N(mu, S)` against `N(0, S)` (hypotheses
  `hS : Matrix.PosDef S`, `hBdet : B.det ≠ 0`, `hBherm : B.IsHermitian`,
  `hfact : S = B * B`, `halpha : alpha ≠ 1`), and
  `gaussianRDPMeasure_correlated_mulMul` gives the same bound in `B⁻¹`-sum form,
  `alpha / 2 * ∑ i, ((B⁻¹ *ᵥ mu) i) ^ 2`. The route is
  `gaussianRDP_integral_correlated_of_mul_mul` (the alpha-power integral equals
  `exp (1/2 * alpha * (alpha - 1) * (mu ⬝ᵥ S⁻¹ *ᵥ mu))`) via the completed square
  (`quad_shift_exponent`, `quadraticForm_shift_eq`, `quadraticForm_sub_eq`), the
  pointwise ratio `mvGaussianDensityWithMean_ratio_shift` and the shifted-density
  normalisation. This is the general non-diagonal case, not a diagonal or rotated
  restriction; the x-quadratic form is kept in the Gram form `∑ᵢ ((B *ᵥ x)ᵢ)²` and
  rewritten only in the `B⁻¹` form. The arbitrary-`Matrix.PosDef S` case without a
  supplied `B` is CLOSED by #543 (`gaussianRDPMeasure_correlated_of_posDef`, via
  `B := CFC.sqrt S` and `CFC.sq_sqrt`); the earlier claim that this Mathlib has no
  `Matrix.PosDef.sqrt`/`sq_sqrt` and that `Matrix.PosSemidef.det_sqrt` cannot be
  stated was wrong. Remaining: the `α ≠ 1` side condition, which is necessary -- at
  `α = 1` the existing `RenyiDivergenceMeasure` has prefactor `1/(α−1) = 0` while
  the RHS is `½·muᵀΣ⁻¹mu > 0`, so the equality is refuted
  (`..._alpha_one_refuted`) and the correct statement is the punctured limit
  (`..._tendsto_alpha_one`). `#print axioms` on the new declarations is
  standard-only; 0 `sorry`; the only edits are additions and docstring corrections.

- **#545 — P1.1, the `α = 1` side is set up and closed by #546.** Four additions to
  `RenyiDivergenceMultivariateCovariance.lean` (110 insertions, 0 deletions; no
  existing theorem modified). `renyiDivergenceMeasureKL` is a definitional KL wrapper
  (`if order = 1 then ∫ x, p x * log (p x / q x) else RenyiDivergenceMeasure p q order μ`)
  that does not modify `RenyiDivergenceMeasure`. `integral_dotProduct_mul_mvGaussianDensity`
  proves the centred Gaussian has mean zero,
  `∫ x, N(0,S)(x) * (x ⬝ᵥ c) dx = 0`, by the `x ↦ -x` symmetry (`integral_map` /
  `integral_neg`) and needs **no** `Integrable` hypothesis (Bochner convention: a
  non-integrable function has integral 0 by convention). `log_div_mvGaussianDensityWithMean`
  gives the pointwise log-ratio
  `log (N(0,S)(x) / N(mu,S)(x)) = ½ (-(xᵀS⁻¹mu) - (muᵀS⁻¹x) + (muᵀS⁻¹mu))`,
  from `quadraticForm_sub_eq`, keeping the two linear terms separate. `dotProduct_mulVec_transpose`
  gives `mu ⬝ᵥ (S *ᵥ x) = x ⬝ᵥ (Sᵀ *ᵥ mu)`.
  **Proved (#546):** the KL identity
  `∫ x, N(0,S)(x) * log (N(0,S)(x) / N(mu,S)(x)) dx = ½ · (mu ⬝ᵥ S⁻¹ *ᵥ mu)`
  and therefore the unconditional `α = 1` theorem `gaussianRDPMeasureKL_of_posDef`
  (the KL-aware divergence at order 1, no `alpha` hypothesis). The previously missing
  `Integrable` lemma is now supplied: `integrable_gaussian_mul_lin_isotropic` (1-D, from
  `integrable_mul_exp_neg_mul_sq` + `Integrable.fintype_prod`) and
  `integrable_mvGaussianDensity_mul_lin` (general PosDef, via the
  `x ↦ (CFC.sqrt S)⁻¹ x` change of variables), plus `integrable_mvGaussianDensity` for
  the density itself; `integral_mul_log_mul_div_centred` then splits the log-ratio into
  linear and constant parts. The shifted-mean variant `∫ x, N(mu,S)(x) * x dx = mu`
  was supplied by #547 (the same translation change of variables on top of the same lemma),
  and #548 supplied the shifted-mean KL identity. The `α ≠ 1`
  case is unaffected: its side condition is necessary (#544), not a gap to close.
  `#print axioms` on the five new declarations is standard-only; 0 `sorry`/admit.

- **#548 — P1.1 complete: the shifted-mean KL identity and the `ℝ` → `ℚ` rate cast.**
  Adds to `RenyiDivergenceMultivariateCovariance.lean` (177 insertions, 0 deletions; no
  existing theorem modified):
  - `log_div_mvGaussianDensityWithMean_neg`: `log (N(mu,S)(x) / N(0,S)(x)) = 1/2 · ((x ⬝ᵥ S⁻¹ *ᵥ mu) + (mu ⬝ᵥ S⁻¹ *ᵥ x) - (mu ⬝ᵥ S⁻¹ *ᵥ mu))` — the negated form of #545's log-ratio, so the two linear terms stay distinct and no symmetry of `S⁻¹` is used.
  - `integrable_mvGaussianDensityWithMean` and `integrable_mvGaussianDensityWithMean_mul_lin`: integrability of the shifted density and of density times a linear form, via the measure-preserving translation `x → x - mu`.
  - `integral_mul_log_mul_div_shifted`: the shifted KL identity
    `∫ x, N(mu,S)(x) * log (N(mu,S)(x) / N(0,S)(x)) dx = 1/2 · (mu ⬝ᵥ S⁻¹ *ᵥ mu)`,
    using the negated log-ratio, #547's shifted first-moment lemma
    (`integral_mul_mvGaussianDensityWithMean`) and normalization.
  - `gaussianRDPMeasureKL_of_posDef_shift`: the KL-aware shifted `α = 1` theorem,
    unconditional (no `alpha` hypothesis).
  With #546 (centred KL), #547 (shifted first moments) and #548 (this identity) the
  Gaussian KL pair is complete in both directions: centred vs shifted at order 1,
  each unconditional for arbitrary `Matrix.PosDef S`.
  Also adds `convergence_rate_uniform_via_real` in
  `Theorem6MeasureTheoreticConvergence.lean`: given the telescoped inequality
  (`TelescopedDescent`), the `ℚ` rate bound is the cast of the `ℝ` one
  (`convergence_rate_uniform_real`), so the `ℚ` and `ℝ` rate theorems are the same
  statement. That is the `ℝ` → `ℚ` half of the P1.2 expectation bridge; it does not
  supply the telescoped inequality itself, so the full expectation bridge remains open.
  `#print axioms` on the new declarations is standard-only; 0 `sorry`/admit.

- **#549 — P1.2 expectation bridge: the ℝ per-round inequality telescoped to the distance rate.**
  Adds to `Theorem6MeasureTheoreticConvergence.lean` (363 insertions, 0 deletions; imports
  `DescentInequalityFull`, which is imported and not modified):
  - `PerRoundInequality` / `PerRoundIntegral`: the ambient a.s. per-round inequality and its
    expectation form, for all `t` simultaneously.
  - `per_round_of_ambient`: the bridge (the ambient theorem applied per round, merged with
    `ae_all_iff`); `perRoundIntegral_of_ae` integrates it (`SigmaFinite`, `IsProbabilityMeasure`,
    integrability).
  - `telescope_per_round_integral` (derived, not assumed):
    `η·μsc·∑_{t<T} A t ≤ A0 − AT + T·η²·σ²`, and `mean_distance_rate`:
    `(1/T)∑_{t<T} A t ≤ A0/(T·η·μsc) + η·σ²/μsc`; `expectation_bridge` states the full chain.
  - `DescentStepReal` + `rate_from_descent_step`: the ℝ descent-step → gradient-norm rate at the
    **averaged** gradient norm, `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ (f(θ_0)−f*)/(Tη) + ηLσ²/2`,
    with `DescentStepReal` still a premise (the ℚ `convergence_rate_uniform` still takes
    `DescentLemmaHypothesis`).
  - `per_round_inequality_does_not_imply_gradient_rate` (negative result): a deterministic
    one-round ℝ witness (`f = 2x²`, `∇f = 4x`, `θ* = 0`, `θ_0 = 1`, `η = 1/4`,
    `L = μsc = 4`, `σ² = 0`, `T = 1`) in which the per-round inequality holds with equality
    and all of strong convexity, smoothness, minimality and the step-size condition hold with
    equality, yet the rate bound fails (`8 < 16`). The missing premise is exactly
    `DescentStepReal`, not algebra.
  This narrows #548's caveat, which was true only for the ℝ distance-rate leg. The
  `DescentStepReal` item recorded here was refuted by #550, not left open: as originally stated
  (coefficient `-η‖∇f‖²`) it is **false** (`descent_step_real_coefficient_gap`, the `f = x²`
  witness), the correct coefficient is `-η(1 - ηL/2)` (`sgd_one_step_gradient_descent`), and
  `rate_from_deterministic_smoothness` is an unconditional deterministic rate with no
  `DescentStepReal` and no variance term. The remaining open items are restated as (i)–(iv) in
  the #550 entry below.
  `#print axioms` on the new declarations is standard-only; 0 `sorry`/admit.

  - **#550 — P1.2: `DescentStepReal` refuted; corrected coefficient and a premise-free rate.** Adds to
    `Theorem6MeasureTheoreticConvergence.lean` (`SGDOneStep` section; no existing declaration
    modified or deleted):
    - `sgd_one_step_smoothness_expansion`: the L-smoothness quadratic upper bound with `y = grad x`
      gives `fval (x - η•y) ≤ fval x - η⟨grad x, y⟩ + (η²L/2)‖y‖²`.
    - `sgd_one_step_gradient_descent`: substituting `y = grad x` gives the corrected deterministic
      step `fval (x - η•grad x) ≤ fval x - η(1 - ηL/2)‖grad x‖²`.
    - `descent_step_real_coefficient_gap`: the refutation. `f = x²`, `∇f = 2x`, `θ* = 0`,
      `θ_0 = 1`, `η = 1/L = 1/2`, `L = 2`, `σ² = 0` satisfies every analytic hypothesis of
      `descent_inequality_derived_ambient` (smoothness, strong convexity, minimality, step-size,
      nonnegativity) but the `t = 0` inequality fails: `f(θ_1) - f* = 0` while
      `f(θ_0) - f* - η‖∇f(θ_0)‖² + (η²L/2)σ² = -1`. The originally stated coefficient `-η‖∇f‖²`
      is unattainable; the correct one is `-η(1 - ηL/2)`.
    - `rate_from_corrected_descent_step`: from the corrected one-step step,
      `(1/T)∑_{t<T}‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`.
    - `rate_from_deterministic_smoothness`: **unconditional** deterministic GD rate from
      smoothness + minimality + the update law alone — no `DescentStepReal`, no variance term,
      constant `2(f(θ_0)-f*)/(Tη)` for `ηL ≤ 1`.
    `BiasedConvergenceRadius.lean` gains a `BiasedLimsup` section: the two-parameter split
    (`biasRecursion_error_step`, `_crude_bound`, `_tail_bound`, `biasStep_prod_shift_tendsto_zero`,
    `biasRecursion_two_param_bound`) and `biasRecursion_tendsto_radius_noise`, which tends to
    `4β²/μsc²` for **every** `σ² ≥ 0` (the old `σ² = 0` theorem is kept), plus the explicit
    `biasRecursion_limsup_radius` / `biasRecursion_sub_radius_limsup_zero`.
    `MultiKrumConvergenceBias.lean` adds `biased_multikrum_limsup_ae`, an explicit limsup form of
    the capstone — but only the trivial implication of `V_t → 0` a.s., and it still assumes
    `Summable (fun t => diminishingStep c t₀ t * β t ^ 2)`, so it does **not** cover the
    persistent-bias regime (`∑ η_t β_t² = ∞`).
    Still open, restated as (i)–(iv) (with (v) added by #551 below): (i) the noisy corrected-coefficient one-step step with the
    variance term is **not** formalised (it needs measurability/integrability of `fval (θ - η•g)`
    plus `condExp`/integral-monotonicity plumbing); (ii) the **pointwise gradient-norm expectation**
    `g2 = E‖∇f‖²` vs the averaged gradient norm; (iii) the **stochastic neighbourhood `limsup`**
    in the persistent-bias regime, where `∑ η_t β_t² = ∞` and the supermartingale route needs
    `∑ b_t < ∞`, which fails — a direct a.s. route is open; (iv) **upper smoothness** is a
    separate hypothesis, not derivable from `hsmooth`. The deterministic radius is no longer a
    `σ² = 0` result, but the *stochastic* neighbourhood limsup is still not proved. `σ² > 0`
    remains proved (`biased_multikrum_convergence_ae`, general `sigmaAgg`).
    `#print axioms` on the new declarations is standard-only; 0 `sorry`/admit.

  - **#551 — P1.2 / M-3: the Toeplitz weighted-average theorem and the centered-variance pair.** Adds to `StochasticNeighbourhoodLimsup.lean`: `weightedAvg_tendsto`, a real Toeplitz theorem (`0 ≤ a u ≤ 1`, `incrSum D → L`, and the full tail family `∀ U, prodFrom a (U+1) t → 0` give `corrSum a D → L`), proved by a complete ε/3 argument; `corrSum_tendsto_of_weightedAvg`, now **unconditional** (body = `weightedAvg_tendsto`), with the previous `hAvg`-taking form kept verbatim as `corrSum_tendsto_of_weightedAvg_avg`; and `recursion_bound`, the pathwise induction `Z_t ≤ noiseSum a D t + prodFrom a 0 t * Z_0` from `V_{t+1} ≤ (1 - a t) * V_t + b_t + D_t` and `u_{t+1} = (1 - a t) * u_t + b_t`. Adds to `Theorem6MeasureTheoreticConvergence.lean`, section `CenteredVariance`: `condExp_centered_sq_id` (the cross-term identity for a fixed `v`, from `‖x - v‖² = ‖x‖² - 2⟨v, x⟩ + ‖v‖²` plus the `condExp` linearity/pull-out lemmas; needs `Integrable g`, `Integrable ‖g‖²`, `IsFiniteMeasure μ`) and `noisy_sgd_centered_variance_le` (`condExp ‖g - v‖² ≤ σ²` from `hunbias_v` + `hvar_v`, fixed `v`).
    This refines item (iii) of the #550 restatement rather than reopening it: the deterministic half of the limsup assembly is now in, so (iii) reduces to the stochastic layer plus `hM_conv` (a.s. convergence of `M_t = ∑_{s<t} D_s`), which is **not** derivable from the conditional-expectation bound alone (the supermartingale route needs `∑ b_t < ∞`; positive-part contraction needs `∑ D⁺`, diverging since `∑ η_t = ∞`). Note `weightedAvg_tendsto` takes the stronger `∀ U` tail family, not just `Q_{1,t} → 0`. A new (v) is also open: the θ-indexed centered-variance form with centering `grad (θ ω)` does not typecheck inside `filter_upwards` because Mathlib's a.e. lemmas produce null sets depending on `v` — a Mathlib API uniformity limitation, not a mathematical gap; the fixed-`v` theorem is the substantive result. No row is upgraded: the stochastic limsup remains not proved and the #550 items (i)–(iv) stand.

- **#552 — M-3: the stochastic neighbourhood `limsup` is assembled and proved.** New
    `proofs/LeanFormalization/StochasticLayer.lean` (499 lines, no `sorry`/`admit`) supplies the
    missing probability/filtration layer: a probability space, filtration, adapted integrable
    martingale differences `D`, and `noiseMartingale M_t = ∑_{s<t} D_s` with strong measurability /
    integrability / `condExp` / martingale / submartingale. It proves `hM_conv_of_bdd` /
    `hM_conv_of_l2bdd` — a.s. convergence of `M_t` under L¹- or L²-boundedness, via Mathlib
    `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd` (an L¹-bounded submartingale converges
    a.e.; `M` is a martingale hence a submartingale); Mathlib v4.30.0-rc2 has no L²
    martingale-convergence lemma, so L² feeds L¹ through `eLpNorm` monotonicity. It also proves
    `noiseMartingale_l1_bdd_of_increments` (`‖M_t‖₁ ≤ ‖M_0‖₁ + ∑_n ‖D_n‖₂`, needing **real**
    summability of the increment norms, not only `ENNReal` summability),
    `noiseSum_tendsto_zero_of_martingale_conv` (the Toeplitz step) and `stoch_neighbourhood_limsup`:
    `∀ᵐ ω ∂μ, limsup_t V_t ω ≤ 4 * β ^ 2 / μsc ^ 2`, from `stoch_recursion_bound` +
    `biasRecursion_tendsto_radius_noise` + `biasStep_prodFrom_tendsto_zero` + `hMconv`, with
    `stoch_neighbourhood_limsup_of_bdd` / `_of_l2bdd` variants. The root import
    `import LeanFormalization.StochasticLayer` was added to `proofs/LeanFormalization.lean`, so
    `lake build LeanFormalization` builds it.
    This supersedes the "stochastic neighbourhood limsup is still not proved" phrasing above: item
    (iii) of the #550 restatement is closed in its pathwise form for the persistent-bias regime
    (`∑ η_t β_t² = ∞`), by a martingale-convergence route rather than a supermartingale bound, so
    the old `∑ b_t < ∞` requirement is no longer the obstruction. Caveats carried with the result,
    not hidden: (i) the assembly is stated for the pathwise one-step descent `hstep` plus `V ≥ 0`
    (`hV_nonneg`), and countable-intersection bookkeeping to a fully `forallᵐ`-scoped recursion is
    not layered, so the hypothesis bundle is the pathwise recursion, not a pointwise family of a.e.
    inequalities; (ii) `noiseMartingale_l1_bdd_of_increments` needs real summability of `‖D_n‖₂`;
    (iii) `weightedAvg_tendsto` takes the stronger `∀ U` tail family. The θ-indexed
    centered-variance form remains **blocked** and is not upgraded: the
    `condExp_bilin_of_stronglyMeasurable_left` pull-out for a fixed strongly-measurable `f` is in
    hand, but the final `ω`-dependent identity step needs `hident`/explicit hypotheses or
    `[SeparableSpace E]` plus a uniform-continuity lemma. No table row is upgraded; the Lean formal
    verification row stands as **Established, conditional**, whose scope is the stated models, not
    this limsup.

  - **#553 — Theta-indexed centered variance CONDITIONAL on `hident`; noisy telescoping rate (12 declarations).** Two new sections are appended to `Theorem6MeasureTheoreticConvergence.lean` (673 insertions, 1 deletion — the root file's closing `end LeanFormalization` re-emitted after the new sections; no theorem or declaration modified or deleted), all axiom-clean with 0 `sorry`/`admit`.

    - **Section `ThetaIndexedCenteredVariance` — the θ-indexed form is delivered CONDITIONAL on `hident`; the unconditional form remains OPEN/BLOCKED.** `centered_variance_bound_of_ident (F g sigma2)` proves `∀ᵐ ω ∂μ, condExp (fun ω' => ‖g ω' - F ω‖²) ω ≤ σ²` from `hunbias_F` (`condExp g ω = F ω`), `hvar_F` (`condExp ‖g‖² ω ≤ ‖F ω‖² + σ²`) and `hident`, the uniform centered identity for the varying centering `condExp (fun ω' => ‖g ω' - F ω‖²) ω = condExp ‖g‖² ω - 2⟨F ω, condExp g ω⟩ + ‖F ω‖²`. `noisy_sgd_centered_variance_theta_indexed` instantiates `F := fun ω => grad (θ ω)` and gives `condExp ‖g - grad (θ ω)‖² ≤ σ²` under the same three hypotheses. `hident` is precisely the uniformity the fixed-`v` route cannot supply: `condExp_centered_sq_id` is per-`v` and its null set depends on `v`, so instantiating at `v := F ω` yields a null set that may depend on `ω` (and may contain the evaluation point), which cannot be assembled with `hunbias_F`/`hvar_F` at the same `ω`. `MeasureTheory.condExp_bilin_of_stronglyMeasurable_left` does give the pull-out for a fixed strongly-measurable `f` (with `innerSL`), but the improved `condExp_bilin` + `F`-measurability route was attempted and does **not** close general-`ω` uniformity (the freezed-`F` / parameter-dependent-null-set issue persists). The **unconditional, `hident`-free θ-indexed form is not delivered and remains OPEN/BLOCKED**: it needs a Mathlib lemma with a `v`-independent null set, or a separability/continuity argument carrying its own uniformity gap. No unconditional theorem was added (no faking), and no existing statement was weakened.

    - **Section `NoisyTelescope` (with `NoisyTelescopeMeasure` / `NoisyTelescopeSummed` / `NoisyTelescopeEndToEnd`) — the noisy telescoping rate, 12 declarations.** `noisy_rate_general_seq`, `noisy_rate_general` and `noisy_rate_from_one_step` carry the corrected coefficient `c = 1 - ηL/2` and yield `(1/T) Σ_{t<T} ‖∇f(θ_t)‖² ≤ 2(f(θ_0)-f*)/(Tη) + ηLσ²`, the exact noisy mirror of the deterministic `rate_from_corrected_descent_step`. `noisy_rate_unhalved` states the literal `(f(θ_0)-f*)/(Tη) + ηLσ²/2` only under the additional hypothesis that the per-step coefficient is exactly `1`; that coefficient is unattainable (`descent_step_real_coefficient_gap` — the corrected `η(1-ηL/2)` only yields `η/2`, hence the factor 2), so the unhalved form is not derivable from smoothness. `noisy_halved_bound` and `noisy_telescope_summed` supply the algebra and the assembly. The measure-theoretic layer is `noisy_per_step_condExp` / `noisy_per_step_pointwise` (per-round inequality; the pointwise form needs the post-step measurability hypothesis `hpostcollapse`, the `_condExp` route avoids it and needs only `hfcollapse` for the current iterate), `noisy_per_step_integral_of_condExp` (`σ`-finiteness + `IsProbabilityMeasure`), `noisy_rate_from_condExp` (expectation-form telescoping), and `noisy_rate_from_noisy_one_step` / `noisy_rate_from_noisy_one_step_condExp` (end-to-end from the one-step theorem). Caveats carried, not hidden: the unhalved form needs the unattainable coefficient-`1` hypothesis; the pointwise end-to-end theorem needs `hpostcollapse` while the `_condExp` route does not; and the per-step/one-step theorems still take their smoothness, integrability and collapse bundle as hypotheses — #553 delivers the telescoping layer conditional on the per-step inequality, not the derivation of that inequality from `Smooth` + convexity + a variance bound alone.

    - The `σ² > 0` biased case remains proved (`biased_multikrum_convergence_ae`, general `sigmaAgg`); the stochastic layer and `stoch_neighbourhood_limsup` from #552 stand; the Toeplitz/`corrSum`/`recursion_bound` results from #551 are unchanged. This narrows open item (i) of the #550 restatement — the per-round, integral and expectation assemblies are delivered conditional on the per-step inequality — but (i) is not closed: deriving the one-step inequality from the ambient smoothness/convexity/variance bundle remains open. No table row is upgraded: the Lean formal verification row stands as **Established, conditional**.

- **#614–#617 — basis advanced to `ce1bb7c2b` (2026-12-18).** #614 committee security assumptions; #615 beacon-backed committee-election production wiring; #616 Lean committee-election refinement; #617 cross-host BFT baseline and fixed-participation DP facade. No table row verdict changed; the #537–#553 entries above remain the record.

## Table

| Dimension | Status | Best evidence | What it does **not** establish |
|---|---|---|---|
| Independent external security audit | **None** | `AUDITS.md` (no reviewers); `docs/CERTIK_AUDIT_SUMMARY.md` — CertiK is a **handoff**; final findings and remediation sign-off are **PENDING** as of 2026-03-31. | That any external party reviewed, found, or cleared the code. A handoff package is not an audit. |
| Independent formal review | **None** | `README.md:40-54` — actively seeking reviewers; `AUDITS.md` has no credited reviewer. | That the Lean development has been independently checked. |
| Lean formal verification | **Established, conditional** | `docs/FORMAL_CLAIM_BOUNDARY.md` (62 rows; 51 with a machine-checked core per the regenerated document) and `results/proofs/formal_validation_report.json` (7 top-level claims; no-`sorry`/no-`axiom` scan). Eleven declarations additionally carry the `native_decide`/`Lean.ofReduceBool` toolchain trust (all negative controls or IEEE-754 testbed lemmas; enumerated in `CLAIM_BOUNDARY_V1.md` §4 and enforced by `scripts/ci/check_native_decide_trust.py`); no matrix-cited capstone carries it. Four explicit standing hypotheses: `FloatOrderLaws`, `Fact (Nat.Prime q)`, `DLPHardBoundAt` (per-key, ε<1) and `Ed25519GroupLaws`. The fifth, `Groth16KnowledgeSound` (an explicit `structure` in `proofs/Refinement/ZKCircuit.lean`, never an axiom), was **refuted for the model's implementation predicate** by the external audit of 2026-12-28 (F1 / #792): `groth16KnowledgeSound_uninhabited` is machine-checked, the vacuous consumer `weight_impl_knowledge_sound` is removed, and the refinement is restated as an honest-locus composition whose hypothesis bundle is witnessed satisfiable. Rows 21/49 still record the AGM as mechanised externally and not re-formalised here; row 22 records the refutation. `SchnorrDLHard` is unsatisfiable and is not a hypothesis anywhere; row 33's capstone is vacuous at `affineBase` (matrix status `bridge_partial`, not `fully_formalized`) because `Ed25519GroupLaws affineBase` is refuted. | A proof of the Go binary, of the production ZK/Ed25519 libraries, of Groth16/q-SDH knowledge soundness in this tree (the AGM structure formerly named for it is refuted, and the refinement now rests on an explicit external-verifier soundness argument), or of any claim outside the stated models. |
| Go↔Lean correspondence | **Partial / empirical** | Pinned vectors and replayed traces in `proofs/` and `results/refinement/` (index: `results/refinement/README.md`; coverage: `reports/refinement_coverage.md`). | A machine-checked cross-language equality. Lean cannot invoke Go; correspondence is exercised, not proved. |
| Largest reproducible scale | **Partial** | 500-node TPM-gated FL scale test (2026-02-23; 100/250/500 tiers, 5 rounds, 15% Byzantine, 217 ms/round at 500) and a 500-pod **single-host** Kind cluster. The 1,500-node figure is a CI swarm profile; 10k is a synthetic smoke. | Production operation, WAN, 10k/10M deployment, or a general scaling law. The 500-pod cluster is single-host. |
| Multi-host / WAN evidence | **None** | `docs/LAN_MULTIHOST_READINESS_2026-11-28.md` records bidirectional reachability and TCP timing only; it explicitly states no stack was launched, no agents registered, no gradients submitted. | Any multi-host federation, cross-site latency, or WAN behaviour. |
| Performance (ZK / aggregation) | **Partial / point-in-time** | Two ZK artifacts: `results/zk/weight-proof-latest.json` (legacy compatibility `WeightUpdateCircuit`: 1.703 ms verify / 55.5 ms prove; 11,165 constraints; 2026-12-01) and `results/zk/weight-proof-seeded-latest.json` (optional seeded `WeightUpdateCircuitSeeded`, PR #496: 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup; 18,341 constraints; 2026-12-03). `captured_artifacts/...`: 373 ms at 1,500 CI swarm; 217 ms at 500 in the scale test. | Production hardware, sustained load, a real trusted setup, or a production-grade setup. The seeded mode is optional, not default. No 10 ms verifier is claimed. |
| Security controls in code | **Partial** | Fail-closed verifier boot by default; PQC transport/epoch defaults; TPM attestation and utility-ledger controls in `SECURITY.md` and `docs/`. TPM is stubbed/abstracted on some platforms; the legacy `genesisVK` path is a deprecated commitment-less fallback. | Absence of vulnerabilities, hardware attestation independence, or security of the production Ed25519/ZK libraries. No external red team. |
| Supply-chain / release provenance | **Partial** | CI uses mostly SHA-pinned actions, SBOM generation, Trivy/govulncheck, CodeQL, and a SLSA provenance/signing workflow (`release-assets.yml`, `slsa-provenance-and-signing.yml`). No reviewed, signed GA release artifact exists in this pass. | That a released artifact was independently built, signed, or attested. Release posture is not the same as a completed release audit. |
| Compliance (EU AI Act) | **Not claimed** | `COMPLIANCE.md` is an engineering control matrix and states it is not legal advice and asserts no conformity or CE marking. | Legal conformity, notified-body review, or certification. |
| Attestation integrity | **Partial** | Go-live attestations are `self_attested` with `independent_review: false`; the latest go-live gate runs in `advisory` host-preflight mode with warnings for UDP/sysctl tuning and unexpected public TCP listeners. | That attestations were independently verified or that the host was production-tuned. |
| Documentation consistency | **In progress** | `docs/CLAIM_BOUNDARY_V1.md` and this table are the control documents; README/SECURITY/website/paper consistency pass is the output of the claim-surface and assurance work. | That every public surface has been reconciled yet. |

## Rules for changing this table

1. Do not upgrade a row from **None** or **Partial** on the basis of a workflow,
   a badge, a self-attestation, or a plan.
2. An upgrade requires: named engagement/artifact, scope, date, and a link that a
   third party can open.
3. If evidence is weaker than the row text, narrow the row. Do not add caveats
   elsewhere to compensate.
4. This table is frozen with v1. Changes are versioned and applied with the
   consistency pass; subagents may propose rows, not edit this file.