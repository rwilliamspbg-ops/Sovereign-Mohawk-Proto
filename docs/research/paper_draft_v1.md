# Claim Boundaries, Not Claim Inflation

### A formal-methods case study of a federated-learning formalization

**Status.** First draft, narrative only, not for submission. This draft introduces no theorem; it references the companion PR #606 L² module (added outside this document) and makes no matrix/status edit, outline, review brief, checklist, or phase-status edit. Claim-aligned to `proofs/FORMAL_TRACEABILITY_MATRIX.md`, `proofs/status_manifest.json`, and the generated `docs/FORMAL_CLAIM_BOUNDARY.md`.

**Date.** 2026-12-18 · **Scope.** Follow-up PRs #600–#606, building on merged #605, base `main` @ `be8f17861` (#605).

## Abstract

Formalization in federated learning and cryptography often fails not by inventing a theorem but by retelling one: a surrogate model is described as the deployed system, an integer ledger as a measure-theoretic accountant, a constant verifier-operation count as a soundness proof, or a `model_verified` row is quoted without its tier. Sovereign-Mohawk keeps a 50-row traceability matrix, a machine-readable status manifest, a taxonomy with trust tiers, an axiom probe, compile-coverage and provenance gates, and an append-only claim-transition log. This draft reports three already-closed pieces from the biased Multi-Krum cluster — a descent inequality under a quantitative bias bound, almost-sure convergence when the weighted bias is summable, and a conditional expectation bridge under measurability and a uniform bound — plus the row 43 limsup correction and its `4β²/μsc²` radius. Phase 2.1 adds a full-UI and a stronger bound-free expectation bridge, a corrected per-step/per-round bridge under an explicit noise bundle, and aggregate Multi-Krum `β` bounds for arbitrary selected subsets with a separation obstruction; Phase 2.2 adds a 1D rational aggregate bridge (under an explicit bundle) and a finite `ℝ` selection core with conditional `β_t` summability. Phase 2.3 closes the scoped rational `ℚ g2`/zero-noise boundary shapes (`σ²=0` → `−ηg2`; `σ²=g²` with `L=1` → `−η(1−η/2)g2`), with the exact gap and gap/negative/positive/zero controls, but not a full rational-to-real instantiation; Phase 2.4 closes general real-valued `L²`-bounded martingale a.e. convergence via `L² ≤ L¹` and Doob's `L¹` theorem; Phase 2.5 adds a scoped float64/overflow/selection-cardinality/`sort.Slice`/identity model; Phase 2.6 adds six scoped partial modules; Phase 2.7 derives `UniformIntegrable` from the `h_l2`-only SGD `L²` theorem and adds five fixed-vector Go runtime pins; and Phase 2.8 derives the same conditional-expectation noise bundle from an L²/second-moment model (`MemLp ξ 2 μ` plus `∫ξ² ≤ B²`) instead of a pointwise a.e. bound, with cross-term integrability and `𝓕`-only scope explicit. The full Float64/overflow/honesty rule, actual Byzantine/runtime honesty, an actual stochastic process, a full first-principles/actual noise bundle, the full rational-to-real instantiation, `E`-valued/general-`Lp` convergence, and any deployed-binary claim remain explicitly not made. The RDP and Groth16 clusters are not re-reported and are not strengthened here. No claim is stronger than the matrix or status manifest.

## 1. Introduction

### 1.1 Claim inflation is a status problem, not only a theorem problem

In federated learning and cryptography, the common failure is rarely a fabricated theorem. It is a retelling. A result about a surrogate model is described as a result about the deployed system. An integer ledger is called a measure-theoretic accountant. A constant verifier-operation count is called a soundness proof. A `model_verified` row is quoted as `fully_formalized`, or a tier is dropped. The matrix encodes these distinctions, but prose does not have to obey them.

Three rows make the failure mode concrete. Row 14 is `fixed_vacuous_stub` (tier 1): a name proved a trivial goal and established nothing about its claim. Row 30 is `model_verified` (tier 2): its filename, `Theorem6MeasureTheoreticConvergence`, suggests measure-theoretic machinery, while its Status cell records an expectation-shaped rational model with the expectation bridge still open; the "measure-theoretic" name refers to the bound's expectation-based shape, not to measure-theoretic tooling. A filename is not a status. Row 50 is `fully_formalized` for the mechanism layer only: the additive-noise Gaussian mechanism, calibration, attained bound, and sensitivity control are proved, while the Go pipeline is explicitly not refined. The same word, "proved," covers different objects.

`docs/ACADEMIC_PAPER.md` is read as an example of the risk, not a target. It was synced in #593, but its deployment-scale and performance narrative is not certified by the matrix, and this draft does not adopt it.

### 1.2 Why an enforceable claim surface

Status is a semantic claim, not metadata. A Status cell can be edited from `fully_formalized` to `model_verified` without any Lean change, and a row can gain a status prefix while its claim, evidence, and notes remain unchanged. A status prefix is a classification, not a proof; the proof obligation is whatever the row's theorem names and hypotheses actually are.

The repository's response is to make the claim surface machine-readable and reviewed: a 50-row matrix, a machine-readable status manifest keyed to it, a taxonomy with trust tiers, an axiom probe for symbols whose proofs carry a trust obligation, a compile-coverage gate for unimported Lean files, a provenance gate for audited documents, and an append-only claim-transition log that must explain every Status change in a pull request. The gate layer does not convert an external assumption into a theorem; it prevents an unrecorded assumption from becoming an unlabelled status.

### 1.3 Scope and evidence rule

This draft reports three already-closed pieces from the biased Multi-Krum cluster — `biased_descent_inequality`, `biased_multikrum_convergence_ae`, and `biased_multikrum_convergence_int` — plus the row 43 limsup correction and its `4β²/μsc²` radius. It does not re-report the RDP or Groth16 clusters, and it strengthens nothing there.

Every assertion carries a matrix row, a status tier, named evidence, a repository path, and a PR or commit anchor where one exists. Where a claim has no matrix row, the text says so instead of inferring one. Where the tree contains a theorem that a Status cell does not mention, the draft says "tree-present, not Status-certified." If a sentence and the ledger disagree, the ledger and the matrix win, and the sentence is wrong.

## 2. Methods

### 2.1 The matrix as the claim surface

`proofs/FORMAL_TRACEABILITY_MATRIX.md` has 50 numbered rows, each carrying a claim, claim source, Lean modules and theorem names, runtime test evidence, a status, and notes. The rows are not a partition by assurance: the generated boundary reports 41 of 50 rows with a machine-checked core and 8 rows whose cross-language claim is justified by empirical testing or by a by-definition/by-inspection correspondence rather than a machine-checked equality against the Go runtime. Row 20 is an external project (`CausalMohawkBridge`) and adds no claim. Sections overlap: a machine-checked core can be conditional on an assumption, and a proved Lean side can have an empirical-only Go bridge.

The boundary generator (`scripts/ci/generate_formal_claim_boundary.py --check`) classifies rows mechanically from Status/Notes/Evidence and passes: `formal claim boundary check passed`. `scripts/ci/check_claim_counts.py` also passes: `50 matrix rows; 5 standing assumptions`. The per-row summaries are keyword-derived and not exhaustive; row 44 is the example, where the Status line certifies the change-of-variables layer while its Notes record later work the status line does not carry.

Row 43 is `measure_theoretic_verified` (tier 4), with 16 probe symbols and a clean probe. Its Notes were corrected on 2026-12-17 in commit `83863f094` (included in #597, merged `bc648bf56`) to record the #552 assembly; its Status cell is unchanged. Its evidence lists `MultiKrumConvergenceBias.lean` and `BiasedConvergenceRadius.lean`. The matrix is the input; the boundary is generated; hand-editing the generated boundary is not the workflow.

### 2.2 Status taxonomy and trust probes

`proofs/status_taxonomy.json` defines the ids and trust tiers. Tier 5, `fully_formalized`, is machine-checked in Lean with no trust beyond `propext`, `Classical.choice`, and `Quot.sound`. Tier 4 includes `measure_theoretic_verified` (proved inside a measure-theoretic framework, still kernel-trust-probeable) and `gaussian_rdp_derived` (derived from a proved integral, not asserted as an existence witness). Tier 3 covers structural, conditional, or partial results — `bridge_fully_formalized`, `structural_refinement`, `hypothesis_necessity_proved`, `mass_conservation_proved`, `group_law_partially_formalized`, `bridge_partial`, `refinement_rebuilt_from_vacuous_stub`, `arithmetic_bias_bounds_proved` — each with a specific limit. Tier 2 covers model-, surrogate-, or empirical-level results: `model_verified`, `circuit_relation_modeled`, `empirically_verified_integration`, `empirically_verified_general_m`, `empirically_verified_ledger`, `empirical_pinned_external`, `phase_model`. Tier 1, `fixed_vacuous_stub`, establishes nothing about the claim.

The #592 status/trust gate reported tier counts 17/7/12/13/1 for tiers 5/4/3/2/1, 27 probe-required rows with 27 ok, 0 fail, 0 skipped, and 0 unreviewed or invalid statuses across 50 rows. That is a classification and trust-probe result, not a statement that every theorem is unconditional. Tier measures kernel trust, not applicability: a tier-5 theorem can rest on `SchnorrDLHard`. Two drafting facts follow. Rows 21 and 22 are `circuit_relation_modeled` (tier 2) and `structural_refinement` (tier 3) and carry no axiom probe, because their trust obligation is the external AGM structure, stated separately. The axiom probe has 657 entries: 650 resolve and 7 unresolved are external `CausalMohawkBridge` symbols on row 20, non-gating; #592 reported 588/657 at commit time, and the probe is regenerated by the native-decide gate.

### 2.3 CI/status gates and provenance

PR `d7638d336` (#592, 2026-12-17) added four machine-checked gates and manifests, wired into `Makefile audit-ready-check` and `.github/workflows/full-validation-pr-gate.yml`:

1. `check_status_trust.py` checks the 50-row manifest against the taxonomy and matrix Status cells; in strict mode every probe-required row's symbols must resolve in `results/proofs/axiom_probe.json` with only `propext`/`Classical.choice`/`Quot.sound`.
2. `check_compile_coverage.py` requires every `.lean` under `proofs/LeanFormalization`, `proofs/Specification`, and `proofs/Refinement` to be reachable from an entry module or listed in `proofs/quarantined/manifest.json` with a non-empty reason and kind (`quarantined` or `runner`).
3. `check_doc_provenance.py` requires a full 40-hex `Tree audited:` sha that exists and is an ancestor of HEAD, forbids uncommitted self-description (or requires `Committed:`), accepts an older audited commit only when the document declares itself historical (otherwise the gate fails; `--require-head` is strict), and requires the 2026-04-19 completion report to carry `SUPERSEDED`.
4. `check_native_decide_trust.py` keeps its policy, adds a JSON emitter and fixed name matching, and allowlists native-decide results rather than treating them as axioms.

The same workflow runs `check_claim_transitions.py` (Status diffs against `origin/main` require a new, dated `Row <id>` entry and a numeric PR link), `check_claim_transition_log.py`, `check_claim_counts.py`, `check_refinement.py`, `check_refinement_coverage.py`, `check_claim_scope_citations.py`, and `generate_formal_claim_boundary.py --check`.

Verified on the current checkout, all exiting 0: status/trust 27/27 probe-required rows ok, 0 fail; compile coverage 93 files, 92 reachable, 4 quarantined, 1 runner (`proofs/LeanFormalization/Ed25519Test.lean` is the runner); provenance audited commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27`, a historical checkpoint behind HEAD (not a current audit), SUPERSEDED banner present, no uncommitted self-description; claim transitions `No claim Status transitions in this diff.`; claim counts `50 matrix rows; 5 standing assumptions`; boundary `formal claim boundary check passed`.

The gate layer is enforcement, not assurance: it checks that a status is recorded, classified, probed, covered, and provenance-backed; it does not re-prove mathematics or certify the Go runtime. The provenance gate accepts an ancestor of HEAD, so the audited artifact may lag by design; the SUPERSEDED banner makes that lag legible.

### 2.4 Claim-transition log and draft discipline

`proofs/CLAIM_TRANSITIONS.md` is append-only. `check_claim_transitions.py` diffs every row's Status column between `origin/main` and the PR working tree; any Status change must have a matching new heading in this file in the same PR. A generic pre-seeded entry cannot be reused. Entries record date, row id, old/new status, a 1–3 sentence reason, and the PR. The parser was fixed in #375 to rejoin wrapped table rows, after which a Status change on row 2 had previously been invisible to the gate.

The log is the audit/sign-off mechanism for distinguishing a good transition (a `sorry` closed, a vacuous theorem replaced, a gap honestly demoted) from a bad one (quiet inflation or quiet weakening). It is also why this draft does not propose editing generated files: the matrix is the input, the boundary is generated, and any matrix Status change needs a transition entry and a regeneration check. Notes-only corrections, such as the row 43 correction in `83863f094` (#597, merged `bc648bf56`), need no entry because the Status column does not change; the gate is Status-only.

Each results subsection names its row, status, evidence, and path. If a sentence and the ledger disagree, the ledger and the matrix win.

## 3. Results

**Anchor:** matrix row 43, `measure_theoretic_verified` (tier 4; 16 probe symbols, clean probe); `MultiKrumConvergenceBias.lean`, `BiasedConvergenceRadius.lean`, `StochasticLayer.lean`; PR #597; base #596.

Row 43 strictly generalizes `multikrum_convergence_ae` by replacing conditional-mean-equals-gradient with the quantitative `∑ η_t β_t² < ∞`. Its Status cell reads: real a.s. convergence via `supermartingale_convergence_ae`; the biased radius is quantified for the descent recursion; **not** a statement about the deployed binary. It does not mention #552. The row's limits remain: the hypotheses are not derived from the Multi-Krum selection rule, `β` is a hypothesis about the aggregate, and the real-`β`/per-step model is not instantiated.

### 3.1 Biased descent inequality

`biased_descent_inequality` replaces exact unbiasedness by a bias bound. Given integrability of the squared distance, the inner product, and `‖g‖²`; conditional-expectation invariance for the distance and inner product; the bias bound `‖E[ĝ | ℱ] − ∇f(θ)‖² ≤ β²`; the variance bound `E[‖g‖² | ℱ] ≤ ‖∇f(θ)‖² + σ²`; a strong-convexity condition with coefficient `μsc/2`; upper smoothness `‖∇x‖² ≤ 2L(f(x) − f(θ*))`; minimality of `θ*`; `0 < η ≤ 1/L`; `0 < μsc`; `0 < L`; and `0 ≤ σ²`, it proves, for almost every `ω`,

```
E[‖θ' − θ*‖² | ℱ] ≤ (1 − ημsc/2)‖θ − θ*‖² + η²σ² + (2η/μsc)β².
```

The mechanism is an unbiasedness-free conditional-expectation expansion (`sgd_step_condexp_expand`, extracted from `DescentInequalityFull.descent_inequality_derived`), then Young's inequality splitting the strong-convexity budget between the gradient and bias terms. The contraction is therefore `1 − ημsc/2`, not `1 − ημsc`: the price of not assuming zero bias is a weaker contraction. Exact unbiasedness is the special case `β = 0`. The inequality is a conditional bound; it does not assert that the real Multi-Krum rule supplies `β`, nor that the step is the deployed step.

### 3.2 Almost-sure convergence under summable bias

`biased_multikrum_convergence_ae` is the capstone of the summable-bias regime. With `a_t = η_t μsc/2`, `b_t = η_t²σ² + (2η_t/μsc)β_t²`, and `∑ b_t < ∞`, it proves `∀ᵐ ω, Tendsto (fun t => V t ω) atTop (𝓝 0)`, where `V t = ‖θ_t − θ*‖²`. The hypotheses are the probability measure, nonnegativity of `V`, strong adaptation, integrability of each `V t`, `0 < c`, `0 < μsc`, `0 ≤ σ_agg`, `c·μsc ≤ t₀`, summability of `η_t β_t²`, and a one-step conditional-expectation inequality of the form `E[V_{t+1} | ℱ_t] ≤ (1 − a_t)V_t + b_t` (a.e.).

The proof instantiates `supermartingale_convergence_ae`. Exact unbiasedness is the special case `β_t = 0`, so this strictly generalizes `multikrum_convergence_ae`. The negative control `constant_bias_not_summable` shows that a constant `B > 0` makes `∑ η_t B²` diverge, so the summable-bias hypothesis genuinely fails: a persistent bias cannot be averaged away by a diminishing step size. The theorem is conditional on the stated one-step inequality and on `β` being a hypothesis about the aggregate; it does not instantiate the real Multi-Krum selection rule.

### 3.3 Conditional expectation bridge

`biased_multikrum_convergence_int` (commit `a930fcc80`, `feat(lean): add conditional expectation bridge for biased Multi-Krum convergence`) upgrades the almost-sure conclusion to convergence of expectations under two additional regularity hypotheses: measurability, `∀ t, AEStronglyMeasurable (V t) μ`, and a uniform upper bound, `∃ C, 0 ≤ C ∧ ∀ t ω, V t ω ≤ C`. Keeping the capstone hypotheses, it proves `Tendsto (fun t => ∫ ω, V t ω ∂μ) atTop (𝓝 0)`.

The proof is dominated convergence: it extracts the capstone's a.s. convergence, uses the eventual uniform norm bound to control `‖V n ω‖`, and applies `tendsto_integral_filter_of_norm_le_const`. The uniform bound is a hypothesis, not a conclusion. The theorem itself does not claim the UI/bound-free variants; those are added by `ExpectationBridgeUI.lean` and summarized below. It also does not supply the per-step model, the real `β`, or any deployed-binary statement. It is a usable conditional theorem for a consumer who supplies its hypotheses, not a new claim about the algorithm.

`ExpectationBridgeUI.lean` (PR #600) adds two further capstone results:
`biased_multikrum_integral_converges_zero_of_uniform_integrable`, under full
`UniformIntegrable V 1 μ`, and the stronger
`biased_multikrum_integral_converges_zero`, with no UI and no separate
measurability hypothesis. The latter uses the `L¹` Robbins–Siegmund route
(`SupermartingaleConvergence.supermartingale_convergence_L1` plus the deterministic
Robbins–Siegmund lemma) and shows the uniform bound was superfluous for this
particular expectation conclusion. `Theorem6StochasticBridge.lean` (PR #601) adds the rational aggregate bridge: `aggregateNoise`, `descentStep_eq_neg_aggregate_decrease`, `telescoped_descent_of_aggregate_bound`, `convergence_rate_uniform_of_aggregate`, and 1D `stochasticBridge_perRoundInequality` / `_perRoundIntegral` / `_telescope` under the explicit bundle. It is a 1D specialization; the real general-`E`/literal corrected-coefficient/gradient-norm rate is closed in `Theorem6MeasureTheoreticConvergence.lean`, while the scoped rational `ℚ g2`/zero-noise boundary shapes are closed by `RationalG2ZeroNoiseBridge.lean` (PR #602) and the full rational-to-real instantiation remains open.

### 3.4 The row 43 limsup correction and the radius

The row's Notes were stale before #552: they said the stochastic limsup for `V_t` itself was not formalized and that only the `σ² = 0` recursion was proved. #552 (`933eb6930`) added `proofs/LeanFormalization/StochasticLayer.lean` (499 lines), which proves `stoch_neighbourhood_limsup`: for every `σ² ≥ 0`, under nonnegativity of `V`, a pathwise one-step inequality `hstep`, a.s. convergence of the noise martingale `M_t = ∑_{s<t} D_s` to a finite constant, `μsc > 0`, `c > 0`, `t₀ > 0`, and `c·(μsc/2) ≤ t₀`, it proves

```
∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc².
```

The explicit hypotheses are `hV_nonneg : ∀ t ω, 0 ≤ V t ω`; `hMconv : ∀ᵐ ω, ∃ c, Tendsto (fun t => noiseMartingale D t ω) atTop (𝓝 c)`; `hstep : ∀ t, ∀ ω, V (t+1) ω ≤ (1 − biasStep c μsc t₀ t)V t ω + (biasNoise c σ2 t₀ t + biasTerm c μsc β t₀ t) + D t ω`; `hμsc : 0 < μsc`; `hc : 0 < c`; `ht₀ : 0 < t₀`; `hstepRM : c·(μsc/2) ≤ (t₀ : ℝ)`; and `hσ2 : 0 ≤ σ2`. The variants `stoch_neighbourhood_limsup_of_bdd` and `_of_l2bdd` replace `hMconv` by L¹- or L²-boundedness of the increments and apply Doob's submartingale convergence theorem; `noiseMartingale_l1_bdd_of_increments` needs real summability of the increment norms for a finite Doob constant.

The deterministic half — recursion, Toeplitz step, and radius — is in `StochasticNeighbourhoodLimsup.lean` (`recursion_bound`, `weightedAvg_tendsto`, `corrSum_tendsto_of_weightedAvg`) and `BiasedConvergenceRadius.lean` (`biasRecursion_tendsto_radius_noise`, `biasStep_prodFrom_tendsto_zero`). #536 (`4b30ddb7b`) corrects the radius: `biasFloor_cancels` shows that at `r = 4β²/μsc²` the bias term cancels the contraction exactly, leaving only the summable noise term; `biasRecursion_tendsto_radius` proves the noiseless recursion converges to exactly that value; `radius_is_four_not_two` is the machine-checked witness. The roadmap's `2β²/μsc²` was wrong because the contraction is `1 − ημsc/2`, not `1 − ημsc`; halving the contraction doubles the fixed point.

The Status cell certifies the a.s. theorem and the quantified radius; it does not mention the #552 assembly. The draft therefore reports the assembly as tree-present, not Status-certified. The Notes correction in `83863f094` (#597, merged `bc648bf56`) records the assembly and the row's limits without changing Status; no `CLAIM_TRANSITIONS.md` entry is required because the gate is Status-only. The module docstring in `MultiKrumConvergenceBias.lean` predates #552 and still describes the stochastic limsup as open; the matrix Notes and `StochasticLayer.lean` take precedence.

Two qualifications keep the assembly from becoming a broader claim. In the capstone, `hstep` is a hypothesis; the clean deterministic per-step inequality is now derived separately in `PerStepSmoothnessBridge.lean` with the corrected coefficient, while the expectation-valued bundle and the rational bridge remain assumptions. Nonnegativity of `V` is also a hypothesis. The real Multi-Krum rule is not asserted to satisfy any particular `β`, and selection-induced bias is not derivable from the separation model (`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`). The theta-indexed centered-variance form remains blocked, not proved: Mathlib's conditional-expectation lemmas produce null sets depending on the centering function, so `∀ᵐ ω, Q ω v` does not yield `∀ᵐ ω, Q ω (grad (θ ω))`; the fixed-v theorem is the substantive result (#553, #586). The rational `Theorem6StochasticConvergence` envelope is a separate model; its expectation bridge is open, and the stochastic limsup is not a theorem about that envelope.

## 4. Limitations

### 4.1 Uniform bound and uniform integrability

The proved bridge in §3.3 assumes a uniform upper bound `∃ C, 0 ≤ C ∧ ∀ t ω, V t ω ≤ C`, plus measurability and integrability. That is stronger than uniform integrability in general. `ExpectationBridgeUI.lean` now proves the full-UI version and a stronger bound-free/no-UI version for the measure-theoretic capstone, so the uniform bound is shown to be superfluous for that conclusion; `Theorem6StochasticBridge.lean` adds the 1D aggregate-`N` bridge, while the rational `ℚ g2`/zero-noise boundary shapes are closed by `RationalG2ZeroNoiseBridge.lean` and the real general-`E`/literal/gradient rate is closed in `Theorem6MeasureTheoreticConvergence.lean`. The remaining rational-envelope expectation/deriv instantiation is open, as is the full rational-to-real instantiation and any expectation/deriv bridge at those boundaries. The general real-valued `L²`-bounded martingale a.e. theorem of `L2MartingaleConvergence.lean` (Phase 2.4) is a separate martingale input, not an SGD `L²` limit or an expectation bridge. The bound is not claimed to be necessary in general. It also does not claim the a.s. theorem needs a uniform bound: it needs `∑ b_t < ∞`. The limsup theorem needs a.s. convergence of the noise martingale to a finite constant, not a uniform bound on `V`. These are different hypotheses and are kept separate.

### 4.2 Real `β` and the Multi-Krum model

Nothing here asserts that `internal/multikrum.go::MultiKrumAggregate` has the required aggregate bias `β`, that its selected mean satisfies the pathwise one-step inequality, or that `β` is finite. The theorem is about an abstract noise process `D` and a stipulated recursion. `MultiKrumRealBeta.lean` instantiates `β` as an aggregate-bias bound for any `S` of size `n-f-2` under a diameter `R` or ball radius `ρ`, and machine-checks that separation alone cannot bound the bias (a five-candidate construction with `D=1` and bias `t/5`). `MultiKrumSelectionRule.lean` adds the finite `ℝ` Go core: default selection cardinality `n-f-2`, complement `f+2`, score equality under the guard, default aggregate bounds, and conditional `β_t` summability from summable `R t²`. `GoFloatSemantics.lean` adds a scoped float64/overflow/selection-cardinality/`sort.Slice`/identity-separation model. The full Float64/overflow/honesty rule and an actual stochastic process remain open. The Multi-Krum selection rule depends on gradient values; selection-induced bias is not derivable from the separation model (`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`). `β` is a hypothesis about the aggregate, exactly as unbiasedness was. An empirical study can pin `β` for a fixed workload, but it cannot turn that pin into a theorem about all workloads. The row 12 Lean/Go correspondence is a spec/implementation correspondence or empirical pin; it is not a derivation of `β`.

### 4.3 Per-step model

The deterministic per-step inequality is now derived from `Smooth f L` with the corrected coefficient `−η(1 − ηL/2)` (`PerStepSmoothnessBridge.lean`); the expectation-valued per-round/integral and noisy per-step/gradient-rate results follow under an explicit conditional-expectation bundle, and `uncorrected_coefficient_fails` records that the old `−η` form is false. The rational model has `smooth_one_step_bound` (#539), but the bridge from the pointwise real-valued bound to the expectation-valued `g2` of the rational model remains open; `RationalG2ZeroNoiseBridge.lean` (PR #602) proves the scoped rational `ℚ` boundary shapes and their distinction — `σ²=0` gives `−ηg2`, and `σ²=g²` with `L=1` gives `−η(1−η/2)g2` — plus the exact gap `(η²L/2)g2` (`(η²/2)g2` at `L=1`), nonnegativity for `L≥0`, distinction for `g2≠0`, and gap/negative/positive/zero controls; a full rational-to-real instantiation remains open. `Theorem6StochasticBridge.lean` proves the separate 1D aggregate-`N` bridge under the explicit bundle. The real general-`E`/literal corrected-coefficient/gradient-norm rate is closed in `Theorem6MeasureTheoreticConvergence.lean`. That is row 30's stated residual for the rational bridge. A paper must not say the stochastic theorem derives the rational envelope. The theta-indexed centered-variance form is blocked for the API reason recorded in the residual and in #553/#586: Mathlib's conditional-expectation lemmas produce null sets depending on the centering function, so the fixed-v theorem does not lift to a theta-indexed statement. The uncorrected `DescentStepReal` with coefficient `−η` is false; the corrected coefficient is `−η(1 − ηL/2)`, and the noisy conditional-expectation step was proved under upper smoothness, unbiasedness, variance, and integrability (#550, #551). L² convergence of the general stochastic object `M` is not stated; the scoped `sgdNoise` result is separate. `SGDLimitL2.lean` (Phase 2.7) proves `sgdNoise_tendsto_l2_of_l2Bdd` from `h_l2` alone for the martingale process, deriving `UniformIntegrable` via `sgdNoise_uniformIntegrable_of_l2Bdd` (Doob `L²` orthogonality plus completeness) and applying the `L²` Vitali theorem; the explicit-`hUI` theorem `sgdNoise_tendsto_l2_of_uniformIntegrable` is a corollary, and the a.e. and L²-Cauchy results are retained. It is not a general non-martingale/arbitrary-family L² limit. As a separate general martingale input, `L2MartingaleConvergence.lean` (Phase 2.4) proves a real-valued `L²`-bounded martingale converges a.e. via `L² ≤ L¹` and Doob's `L¹` theorem; it does not give an SGD `L²` limit-in-`L²`, `E`-valued/general-`Lp` convergence, or a concrete stochastic process.

### 4.4 Deployed-binary non-claim

Row 43 explicitly says it is **not** a statement about the deployed binary. There is no simulation of the real Multi-Krum rule, no WAN/10M-node claim, no production certification, and no performance or scale claim. The theorem is a mathematical statement under stated hypotheses. `docs/ACADEMIC_PAPER.md` contains deployment-scale and performance narrative the matrix does not certify; this draft does not adopt it. The same discipline applies elsewhere: row 50's Go pipeline is not refined; rows 12/13 mix exact rational correspondence and empirical pins; the #532 pin is a discriminating test, not a machine-checked cross-language equality; and the refinement-coverage manifest remains partial/empirical where the Go side is not covered.

### 4.5 Further scope limits

The matrix's other clusters are not re-reported and are not strengthened. Correlated multivariate RDP is not proved (row 37 diagonal only; row 44's Status line is the infrastructure layer); adaptive composition in the measure-theoretic framework is not covered (row 2 is a finite-support worst-case bound); exact `(ε,δ)` equality is not claimed by row 39, which is an explicit rational bracket; Groth16 knowledge soundness is an external AGM assumption in rows 21/22/49; and the rational `Theorem6StochasticConvergence` envelope is not measure-theoretic. Status cells can lag tree work: row 43 does not mention #552, and row 44's Status line does not carry its Notes' later work. The boundary's per-row summaries are keyword-derived and not exhaustive; tier measures kernel trust, not applicability or deployment coverage.

### 4.6 Phases 2.1–2.5: scoped closures and records

The Phase 2.1–2.5 modules close scoped items; none changes a matrix Status cell, and each leaves its instantiation open.

- **Phase 2.1 (#600)** adds `ExpectationBridgeUI.lean` (full-UI `biased_multikrum_integral_converges_zero_of_uniform_integrable` and the stronger no-UI/no-measurability `biased_multikrum_integral_converges_zero`), `PerStepSmoothnessBridge.lean` (the corrected deterministic per-step inequality, per-round/integral and noisy expectation results under an explicit bundle, and the `uncorrected_coefficient_fails` counterexample), and `MultiKrumRealBeta.lean` (aggregate bias bounds for any `S` of size `n-f-2` under diameter `R` or ball radius `ρ`, plus a five-candidate separation obstruction). Open: the real `β`, the actual Multi-Krum selection rule, and the deployment step.
- **Phase 2.2 (#601)** adds `Theorem6StochasticBridge.lean` (the rational aggregate-`N` 1D bridge: `aggregateNoise`, `descentStep_eq_neg_aggregate_decrease`, `telescoped_descent_of_aggregate_bound`, `convergence_rate_uniform_of_aggregate`, and `stochasticBridge_perRoundInequality`/`_perRoundIntegral`/`_telescope` under the explicit bundle) and `MultiKrumSelectionRule.lean` (the finite `ℝ` Go core: default cardinality `n-f-2`, complement `f+2`, score equality under the guard, default aggregate bounds, and conditional `β_t` summability from summable `R t²`). The real general-`E`/literal corrected-coefficient/gradient-norm rate is closed separately in `Theorem6MeasureTheoreticConvergence.lean`.
- **Phase 2.3 (#602)** adds `RationalG2ZeroNoiseBridge.lean` (249 lines; 18 declarations), ℚ-only: `σ²=0` gives `−ηg2` (the uncorrected shape), and `σ²=g²` with `L=1` gives `−η(1−η/2)g2` (the corrected shape), plus the exact gap `(η²L/2)g2` (`(η²/2)g2` at `L=1`), nonnegativity for `L≥0`, distinction for `g2≠0`, and gap/negative/positive/zero controls and arithmetic-decrease bookkeeping. A real `deriv` equating to the rational `g2`, and any expectation/stochastic/measure-theoretic instantiation at those boundaries, are not claimed.
- **Phase 2.4 (#602)** adds `L2MartingaleConvergence.lean` (163 lines; 5 declarations), real-valued only: on a probability space, a strongly adapted, integrable martingale `f : ℕ → Ω → ℝ` with a uniform `L²` bound converges almost everywhere to a finite limit, via `L² ≤ L¹` and Doob's `L¹` submartingale theorem; the zero-conditional-expectation and increment forms are included. It is a.e. only, with no `L²`/`L¹` limit-in-norm, no limit-measurability identification, no `E`-valued/Banach or general-`Lp` (p≠2) convergence, and no concrete process; the `L²` bound is a hypothesis, not derived.
- **Phase 2.5 (#602)** adds `GoFloatSemantics.lean` (240 lines), a scoped model of float64 value classification (`finite`/`±Inf`/`NaN`, NaN-unordered comparisons, sentinel bounds, failure of totality), explicit-threshold saturation (`satAdd_overflow`/`satAdd_finite`, saturation to `+Inf`, not capping), fail-closed cardinality (`finiteScores`, `no_full_selection_when_fewer`), non-stability (`sort_not_stable`), and a score-only selector plus a separation-only obstruction (`selection_eq_of_scores_eq`, `separation_does_not_determine_selection`). It is not full IEEE-754/Go, not bit-exact `MaxFloat64`/rounding/subnormals/signed zero, not the actual Go `sort.Slice` ranking, and not a Byzantine honesty guarantee.

### 4.7 Scoped partials for runtime/process/expectation/L² items (Phase 2.6)

Phase 2.6 adds six additive modules, but they are partial or conditional
specializations, not closures of the full open items. `GoRuntimeBoundary.lean`
(1220 lines) defines a scoped Go runtime contract (`GoRuntimeSpec`,
`runtimeCmp` with comparator laws) and proves refinement/agreement with the
finite real selection core under explicit comparator totality/asymmetry/
transitivity on non-NaN, threshold `B`, and `m ≤ n`; it does not model full
IEEE-754/Go, bit patterns/rounding/subnormals/signed zero, or actual `sort.Slice`
ranking. `SelectionHonestySeparation.lean` (612 lines) adds explicit
`honestIdentity`/`Honest`/`SeparatedByz` predicates and conditional row 19/42
selection-safety/minimizer/aggregate-bias theorems under those explicit
assumptions, plus a machine-checked separation-only obstruction; actual
Go/Byzantine honesty and the Float↔Real bridge remain open. The honest-cluster
hypothesis is independently load-bearing, and the existing separation-necessary
theorem shows separation is load-bearing once the cluster holds.

`SelectionStochasticProcess.lean` (354 lines) builds a scoped probability-space/
filtration/selection-process model with strong measurability/adaptedness/
integrability, `condExp_selectedValue_self`, an increment/noise process, and
martingale/a.e. convergence corollaries under explicit L² bounds; it is not the
actual Multi-Krum process, and only a.e. convergence (no L²/L¹ norm convergence
or limit identification) is proved. `NoiseBundleDerivation.lean` (418 lines)
derives a conditional-expectation bundle from an explicit additive independent/
bounded noise model (`condExp_zero_of_indep`, second-moment bound, collapse,
pull-out, additive-gradient packaging), with objective/cross-term integrability
left as explicit hypotheses and no actual Multi-Krum `β`.

`RationalEnvelopeExpectation.lean` (420 lines) proves rational envelope
arithmetic, the canonical real cast, integral/average/variance bounds, and
concrete `1/50` routes; it does not instantiate a rational `g2`/`σ2` by a real
`deriv`/noise and its equality theorem is conditional on an explicit version
hypothesis. `SGDLimitL2.lean` (696 lines; 21 declarations) proves a scoped SGD noise-process L² limit under the explicit `UniformIntegrable` hypothesis together with the `L²` bound, with an a.e. contrast and L² Cauchy from summable increment L² norms; the explicit-`hUI` theorem is `sgdNoise_tendsto_l2_of_uniformIntegrable`. It is not a general non-martingale/arbitrary-family L² limit, and no `E`-valued/general-`Lp` or concrete deployment claim is made. Phase 2.7 (§4.8) then narrows the hypothesis to `h_l2` alone by deriving UI inside the main theorem.

All six modules are additive; no matrix Status cell or row changes, and the full items remain open.

### 4.8 Hypothesis reduction and runtime pin (Phase 2.7)

Phase 2.7 narrows one hypothesis — from explicit `hUI` plus the `L²` bound
to `h_l2` alone — and pins one runtime behavior, without adding parallel
scaffolds. `SGDLimitL2.lean` (696 lines; 28 top-level declarations) now has
`sgdNoise_tendsto_l2_of_l2Bdd` taking only the uniform `L²` bound
`h_l2`; `sgdNoise_uniformIntegrable_of_l2Bdd` derives
`UniformIntegrable (sgdNoise D) 2 μ` for this martingale from Doob `L²`
orthogonality (the cross term vanishes by conditional expectation) and
completeness of `L²`, after which the `L²` Vitali theorem gives the limit.
The explicit-`hUI` theorem `sgdNoise_tendsto_l2_of_uniformIntegrable` is
retained as a corollary; `sgdNoise_ae_tendsto_of_l2Bdd` and the L²-Cauchy
results remain. The remaining non-claim is the arbitrary-family/non-martingale
SGD L² limit, not the martingale case.

`internal/multikrum_runtime_pin_test.go` (282 lines) adds five fixed-vector
tests: finite ordering/index tie-break at the cutoff, strict order, `+Inf`
score with six finite candidates selecting the three finite top-m, rejection
when fewer than `m` scores are finite, and rejection of a finite pair whose
squared distance overflows float64. All pass under `go test ./internal`; this
is an empirical pin of the real Go runtime, not a machine-checked
cross-language equality with the Lean scoped models and not a full IEEE-754/Go
runtime claim. No production behavior changed.

No matrix Status or row changes; the full runtime/honesty/process/noise-bundle/
rational-instantiation items, the non-martingale SGD L² limit, and `E`-valued/general-`Lp` convergence remain open.

### 4.9 Hypothesis reduction to an L² noise model (Phase 2.8)

Phase 2.8 removes the pointwise a.e. bound from the noise-bundle derivation,
replacing it with a second-moment/L² hypothesis. `NoiseBundleL2.lean`
(381 lines; 18 top-level declarations) adds `L2NoiseModel` (`ξ`,
measurability, `zeroMean`, `MemLp ξ 2 μ`, `∫ ξ² ≤ B²`, `indep`,
`cond_le_ambient`) and derives `integrable_of_L2`, `integrable_sq_of_L2`,
`condExp_zero_of_indep`, `condExp_sq_le_bound_sq` via `condExp_indep_eq` on
`ξ²`, `condExp_collapse`, `condExp_mul_eq_zero`, the L² additive-gradient
`additiveGradientL2`/integrable/unbiased/pull-out lemmas, and
`ConditionalExpectationBundleL2` + `ofL2NoiseModel`.

The reduction is pointwise bound → L² bound, not a full first-principles
derivation: `MemLp` is explicit alongside the integral bound (deriving it
solely from the inequality remains an API-side condition), cross-term
integrability and `gradF∘θ` integrability/measurability remain explicit, and
scope is `𝓕`-only, not time-inhomogeneous `ℱ_t`. `0 ≤ B` is omitted because
only `B²` appears. `condExp ξ² ≤ B²` uses independence (`condExp_indep_eq` on
`ξ²`) rather than monotonicity, because the integral bound alone does not
imply an a.e. bound. The module is wired into `LeanFormalization.lean`;
standalone build 8313, root build 8403; 9 `#print axioms` key entries report
the standard trio; no `sorry`/`admit`/custom axiom/unsafe.

No matrix Status or row changes. Remaining: actual Multi-Krum `β`/process,
a full first-principles/actual noise bundle, time-inhomogeneous adaptation,
objective integrability, and rational-to-real instantiation. This is a
hypothesis reduction, not a closure of the full noise-bundle or deployment
claims.

## 5. Threats to validity

**Construct validity.** The matrix is a claim surface, not a proof of the runtime. A Status cell can be edited, a row can gain a prefix without a Lean change, and the generated boundary is keyword-derived. Row 43's Status cell lags the #552 assembly: the assembly is tree-present but not Status-certified. A reader who treats the Status cell as an exhaustive index of tree work will over-read it. The 41/8/34 counts are derived classifications, not independent audits.

**Internal validity.** The Lean proofs depend on the pinned toolchain: Lean v4.30.0-rc2 (`proofs/lean-toolchain`), the Mathlib ref in `proofs/lakefile.lean`, and the Go/gnark pins in `go.mod`. External frameworks can pin a different Mathlib: the Groth16 assessment records that `formal-snarks-project` pins v4.33.0 against this repository's v4.30.0-rc2, so it cannot be adopted with a single Lake Mathlib. Mathlib has no pairing or computational-hardness machinery, so Groth16 knowledge soundness remains external. Tier 5 can be conditional on `SchnorrDLHard` or `Ed25519GroupLaws`; the probe and taxonomy record trust, not unconditional validity. Build/probe results are recorded in the 2026-12-17 residual and #592 gate reports, not re-run here.

**External validity.** Model-level results do not automatically transfer to deployed systems, real data, heterogeneous workloads, or the real Multi-Krum rule. The rational envelopes, diagonal RDP, finite-support composition, and abstract recursion results are models with explicit hypotheses. The paper makes no claim about numerical behavior, real-workload convergence rates, or production behavior. The absence of a deployment claim is a scope limit, not a finding that deployment is safe or unsafe.

**Cross-language validity.** Lean cannot invoke Go. Correspondence is therefore by definition (same quantity transcribed) or by empirical pinned test. Rows 12/13 mix exact rational correspondence and empirical pins; row 50's Go pipeline is not refined; the #532 pin compares values with a negative control, a discriminating test, not a machine-checked equality. The refinement-coverage manifest records partial/empirical status where the Go side is not covered.

**Reproducibility.** The formal verifier container and `make validate-formal` are the supported paths. The guide says not to build on Windows-mounted paths and recommends WSL with native storage. Kani is Unix-only and was blocked on the Windows host per the transition log. The Lean build is large (the #592 commit reports 8,410 jobs; the 2026-12-17 residual reports 8,388; the Phase 2.1 integration reports 8,391 and the Phase 2.2 integration reports 8,393 for `lake build LeanFormalization`; the Phase 2.3/2.4/2.5 integrations report 8,394–8,396 and the Phase 2.6/2.7 integrations report 8,402, with Phase 2.8 reporting 8,403 for `lake build LeanFormalization` and 8,313 for `lake build LeanFormalization.NoiseBundleL2`); the root build was re-run for the integrations. CI checks internal consistency, compiles, and runs gates; it does not re-measure empirical probes or certify Go numerics. Probe artifacts are point-in-time captures from 2026-08-10 and are not re-measured by CI.

**Status and provenance validity.** The provenance gate accepts an audited commit that is an ancestor of HEAD only when the audit document declares itself historical. The audited commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27` is behind HEAD, and the 2026-04-19 completion report carries a SUPERSEDED banner. The gate prevents an unaudited or uncommitted self-description, but it does not guarantee that the audited artifact is the current tree; a claim citing it inherits that lag. It also fails an older audited commit that does not declare itself historical; only an explicitly marked historical checkpoint is tolerated.

## 6. What is not claimed

Exhaustive for the claims made in this draft; not a claim that the matrix contains no other results.

- **No deployed-binary claim.** Nothing says the real Multi-Krum rule, the deployed update step, or the production runtime satisfies the descent inequality, the summable-bias regime, the limsup, or any particular `β`.
- **No full real-`β` derivation.** `β` is a hypothesis about the aggregate; this draft does not derive a stochastic `β_t` or model the Float64/overflow/honesty selection rule, though it records aggregate bounds for arbitrary `S`, a finite `ℝ` Go core, a machine-checked separation obstruction, and conditional `β_t` summability.
- **No rational-`ℚ g2`/zero-noise or general-`ℚ` per-step instantiation.** The clean ℝ per-step/per-round, the real general-`E`/literal corrected-coefficient/gradient-norm rate, and the 1D aggregate-`N` results are derived under an explicit noise bundle; the scoped `ℚ g2`/zero-noise boundary shapes are proved in `RationalG2ZeroNoiseBridge.lean`, but the rational-to-real bridge is not claimed complete; the L² second-moment reduction is covered separately.
- **No general-`E`/literal-equality or rational-`ℚ g2` uniform-bound-free/UI-only bridge.** The real general-`E` results are conditional on the explicit bundle; the measure-theoretic capstone has full-UI and bound-free bridges; the rational envelope's bridge remains open for those scopes, and the full rational-to-real instantiation is not made. The Phase 2.4 `L2MartingaleConvergence.lean` result is a real-valued `L²`-bounded martingale a.e. theorem, not an expectation bridge or an SGD `L²` limit.
- **No theta-indexed or general L²-limit claim.** The fixed-v theorem is the substantive result; the theta-indexed form is blocked. For the martingale `sgdNoise` process, `SGDLimitL2.lean` proves `sgdNoise_tendsto_l2_of_l2Bdd` from `h_l2` alone by deriving `UniformIntegrable` via `sgdNoise_uniformIntegrable_of_l2Bdd` (Doob `L²` orthogonality + completeness); the explicit-`hUI` theorem is a corollary. The arbitrary-family/non-martingale L² limit remains open, and no `E`-valued/general-`Lp` or concrete deployment claim is made.
- **No general-`E`/literal-equality or rational-`ℚ g2` expectation bridge.** The real general-`E` noisy rate is closed under the explicit bundle, and the 1D aggregate-`N` bridge is proved by `Theorem6StochasticBridge.lean`; the stochastic limsup is not a theorem about the rational `Theorem6StochasticConvergence` envelope, and the full rational-to-real instantiation and any expectation/deriv bridge remain open.
- **No closure of the full runtime/process/expectation/L² items.** Phase 2.6 adds scoped partial modules for full IEEE/Go runtime, honesty/separation, a concrete selection process, a first-principles noise bundle, a rational-envelope expectation bridge, and an SGD L² limit; Phase 2.7 narrows the martingale SGD L² theorem to `h_l2`-only via derived UI and adds an empirical Go runtime pin. Full IEEE/Go, actual Byzantine/runtime honesty, the actual Multi-Krum process, a full first-principles/actual noise bundle (the L² second-moment reduction is closed in Phase 2.8), a rational-to-real instantiation, the arbitrary-family/non-martingale SGD L² limit, and `E`-valued/general-`Lp` convergence remain open; the general real-valued `L²`-bounded martingale a.e. case is closed by `L2MartingaleConvergence.lean`. The modules carry explicit hypotheses or derived conditions (`hUI` on the corollary, honest/separation predicates, `B`, L² bounds, `PerRoundIntegral`, a version hypothesis) and do not change matrix Status cells.
- **No new matrix claim or Status change.** This draft itself introduces no Lean declaration; Phases 2.1–2.8's modules are additive and do not change any Status cell or row. The row 43 Notes correction is documentation-only.
- **No correlated RDP, adaptive composition, exact `(ε,δ)` equality, or Groth16 knowledge-soundness claim.** Those rows are outside this draft's results and are not upgraded by it.
- **No performance, scale, WAN, 10M-node, simulation, or production-certification claim.**
- **No claim that the matrix, boundary, or status manifest is exhaustive or that every Status cell is current.** Row 43's Status cell does not mention #552; row 44's Status line does not carry its Notes' later work.
- **No claim that the audited commit is HEAD.** The provenance gate accepts an ancestor; the audited commit is behind HEAD and the report is SUPERSEDED.

## 7. Artifact and anchor index

A companion `docs/research/paper_correspondence.md` ledger records the Phase 2.1–2.8 declaration/runtime/PR pins row by row. It is documentation-only, introduces no theorem, changes no Status cell, and is not a machine-checked cross-language equality.

| Anchor | What it establishes | Status / evidence |
| --- | --- | --- |
| Matrix row 43 | Multi-Krum convergence without exact unbiasedness; three results; radius; limsup correction; deployed-binary non-claim | `measure_theoretic_verified`, tier 4, 16 probe symbols; Notes corrected 2026-12-17 in `83863f094` (included in #597, merged `bc648bf56`); Status unchanged |
| `biased_descent_inequality` | Bias-bounded conditional descent; contraction `1 − ημsc/2` | `MultiKrumConvergenceBias.lean`; tier 4 row; probe ok |
| `biased_multikrum_convergence_ae` | `V_t → 0` a.s. when `∑ η_t β_t² < ∞` | `MultiKrumConvergenceBias.lean`; negative control `constant_bias_not_summable` |
| `biased_multikrum_convergence_int` | Expectations converge to 0 under measurability and a uniform bound | `MultiKrumConvergenceBias.lean`; commit `a930fcc80`; PR #598 (merged `ee9c34e0`) |
| `biased_multikrum_integral_converges_zero_of_uniform_integrable` / `_zero` | Full-UI expectation convergence, and the stronger no-UI/no-measurability bound-free result | `ExpectationBridgeUI.lean`; PR #600 |
| `smooth_one_step_corrected` / `perRoundInequality_from_smooth_strong` / `per_round_inequality_from_smooth_expectation` | Corrected deterministic per-step inequality; per-round/integral and noisy expectation results under an explicit bundle; uncorrected-coefficient counterexample | `PerStepSmoothnessBridge.lean`; PR #600 |
| `mkAggregate_bias_of_diameter` / `_of_ball` / `separation_does_not_bound_bias` | Aggregate bias bounds for any `S` of size `n-f-2`; separation-only obstruction | `MultiKrumRealBeta.lean`; PR #600 |
| `aggregateNoise` / `descentStep_eq_neg_aggregate_decrease` / `stochasticBridge_perRoundInequality` / `_perRoundIntegral` / `_telescope` | Rational aggregate-N identification and the 1D per-round/integral/telescope bridge under the explicit bundle | `Theorem6StochasticBridge.lean`; PR #601 |
| `goSelectionOf_card` / `goSelection_default_compl_card` / `goScore_eq_krumScore_of_guard` / `goSelectionOf_bias_of_diameter` / `hbias_summable_stochastic` / `not_summable_const_beta` | Finite `ℝ` Go-core cardinality/score/default-bias and conditional `β_t` summability, with a constant-`β` non-summability control | `MultiKrumSelectionRule.lean`; PR #601 |
| `descentStep_zeroNoise_eq` / `descentStep_corrected_of_L1_sigma2_eq_g2` / `correctedShape_sub_zeroNoiseShape` / `zeroNoise_eq_corrected_iff_of_L1_sigma2_zero` / `zeroNoise_shape_ne_correctedShape_of_g2_ne_zero` / `arithmeticDecrease_zeroNoise_*` | Rational `ℚ` zero-noise (`σ²=0` → `−ηg2`) and corrected (`σ²=g²`, `L=1` → `−η(1−η/2)g2`) boundary shapes, gap/negative/positive/zero controls, and decrease bookkeeping | `RationalG2ZeroNoiseBridge.lean`; PR #602 |
| `l2Bdd_martingale_tendsto_ae` / `l1Bdd_of_l2Bdd` / `l2Bdd_martingale_of_increments_tendsto_ae` / `l2Bdd_incr_of_l2Bdd` | General real-valued `L²`-bounded martingale convergence (a.e. finite limit) via `L² ≤ L¹` and Doob's `L¹` theorem, with increment/zero-condExp corollaries | `L2MartingaleConvergence.lean`; PR #602 |
| `sgdNoise_tendsto_l2_of_l2Bdd` / `sgdNoise_uniformIntegrable_of_l2Bdd` / `sgdNoise_tendsto_l2_of_uniformIntegrable` / `sgdNoise_ae_tendsto_of_l2Bdd` / `sgdNoise_l2Cauchy_of_l2Bdd` | SGD noise-process L² limit from `h_l2` alone with UI derived via Doob `L²` orthogonality + completeness; explicit-`hUI` corollary; a.e. and L²-Cauchy results retained | `SGDLimitL2.lean`; PR #604 |
| `L2NoiseModel.integrable_of_L2` / `_integrable_sq_of_L2` / `_condExp_zero_of_indep` / `_condExp_sq_le_bound_sq` / `_condExp_collapse` / `_condExp_mul_eq_zero` / `additiveGradientL2`/integrable/unbiased/pull-out / `ConditionalExpectationBundleL2` + `ofL2NoiseModel` | L² second-moment noise bundle: from `MemLp ξ 2 μ` and `∫ξ² ≤ B²`, derives integrability, zero condExp, `condExp ξ² ≤ B²` via independence on `ξ²`, collapse, pull-out, L² additive-gradient integrability/unbiasedness/pull-out, and L² bundle packaging | `NoiseBundleL2.lean`; PR #606; standalone 8313, root 8403; hypothesis reduction, not full/actual noise bundle |
| `LeanFormalization.lean` aggregator import | Phase 2.8 root integration | `LeanFormalization.lean`; PR #606; root 8403 |
| `satAdd_overflow` / `satAdd_finite` / `finiteScores` / `no_full_selection_when_fewer` / `sort_not_stable` / `selection_eq_of_scores_eq` / `separation_does_not_determine_selection` | Scoped Go float64/overflow/selection-cardinality/`sort.Slice`/identity-separation model; fail-closed cardinality and non-stability controls | `GoFloatSemantics.lean`; PR #602 |
| `internal/multikrum_runtime_pin_test.go` (five fixed-vector tests) | Empirical Go pins: tie-break at cutoff, strict order, `+Inf` finite top-m, `<m` finite rejection, squared-distance overflow rejection | `internal/multikrum_runtime_pin_test.go`; PR #604; `go test ./internal` passes; empirical pin, not a machine-checked cross-language equality |
| `stoch_neighbourhood_limsup` and `_of_bdd`/`_of_l2bdd` | Pathwise limsup `≤ 4β²/μsc²` for every `σ² ≥ 0` under `hstep` + `hMconv` | `StochasticLayer.lean`; PR #552 (`933eb6930`); tree-present, not Status-certified |
| `biasFloor_cancels`, `biasRecursion_tendsto_radius`, `radius_is_four_not_two` | Radius `4β²/μsc²`, not roadmap `2β²/μsc²` | `BiasedConvergenceRadius.lean`; PR #536 (`4b30ddb7b`) |
| `recursion_bound`, `weightedAvg_tendsto`, `corrSum_tendsto_of_weightedAvg` | Deterministic recursion and Toeplitz step | `StochasticNeighbourhoodLimsup.lean`; PR #552 |
| `hM_conv_of_bdd` / `_of_l2bdd`, `noiseMartingale_l1_bdd_of_increments` | Doob/L¹ and Doob/L² forms of the noise martingale | `StochasticLayer.lean`; PR #552 |
| PR #592 (`d7638d336`) | Status/trust, compile-coverage, provenance, and native-decide gates | `Makefile audit-ready-check`; `.github/workflows/full-validation-pr-gate.yml`; all gates exit 0 |
| PR #596 (`5080a79c5`) | Base commit for this draft | `main` @ `5080a79c5` |
| PR #597 (`bc648bf56`) | Merged matrix correction / continuation docs | `phase2/row43-correction-and-continuation` (merged) |
| PR #598 (`a930fcc80`) | Conditional expectation bridge + status record | `phase2/expectation-bridge` (merged as `ee9c34e0`) |
| PR #600 | Open-item integration: three Lean modules + residual/status/paper updates | `phase2/open-items-integration` |
| PR #601 | Rational aggregate bridge + finite selection core + residual/status/paper updates | `phase2/open-items-phase22` |
| `docs/CONVERGENCE_RESIDUAL_2026-12-17.md` | Status/residual record; explicit hypotheses; R1–R6; reproduction | Status-only; no claim-boundary change |
| `docs/FORMAL_CLAIM_BOUNDARY.md` | Generated reviewer map; 41/8/34 counts | Generated by `generate_formal_claim_boundary.py`; `--check` passes |
| `proofs/status_manifest.json` | 50-row machine-readable status manifest | Row 43: `measure_theoretic_verified` |
| `proofs/CLAIM_TRANSITIONS.md` | Append-only Status-change log | No entry required for the Notes-only row 43 correction |
