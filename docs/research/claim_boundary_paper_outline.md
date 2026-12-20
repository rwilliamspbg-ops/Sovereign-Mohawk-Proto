# Claim Boundaries, Not Claim Inflation

### A formal-methods paper outline and drafted sections for Sovereign-Mohawk

**Status:** draft outline plus drafted sections. Not for submission. Narrative only; no code, no new theorems, no Lean edits.

**Claim-surface impact:** none (narrative only, claim-aligned).

**Base:** `main` @ `4fe2ca2fd1d37cd10d8ed2f4564c163017571c4c`; the gate layer is PR `d7638d336` (#592, 2026-12-17).

**Scope rule used throughout:** every assertion below carries a matrix row, a status tier, named evidence, a repository path, and a PR anchor where one exists. Where a claim has no matrix row, the text says so instead of inferring one. Nothing below is stronger than `proofs/FORMAL_TRACEABILITY_MATRIX.md`, `proofs/status_manifest.json`, or the generated `docs/FORMAL_CLAIM_BOUNDARY.md`. `docs/ACADEMIC_PAPER.md` was read, not rewritten; this outline does not adopt its deployment-scale or performance narrative.

---

## Abstract (~150 words)

Sovereign-Mohawk pairs a Lean 4 formal development with a Go federated-learning runtime; its claims are recorded in a 50-row traceability matrix and a machine-readable status taxonomy. This outline proposes a paper form in which every assertion inherits a matrix row, a status tier, named evidence, a repository path, and a pull-request anchor, and in which status changes are reviewed through an append-only transition log. Three result clusters are presented with their residuals: a measure-theoretic Rényi divergence with a derived Gaussian bound and independent product-measure composition; biased Multi-Krum convergence with a quantified radius and a stochastic neighbourhood limsup assembly; and a Groth16 circuit relation with a proved structural refinement, while knowledge soundness stays an explicit AGM assumption. Correlated multivariate RDP, a real-rule bias, and deployed-binary claims remain open. CI gates on status/trust, provenance, compile coverage, and claim transitions make the published surface checkable.

---

## 1. Introduction

### 1.1 Claim inflation is a status problem, not only a theorem problem

In federated learning and cryptography, the common failure is not usually a fabricated theorem. It is a retelling: a result about a surrogate model is described as a result about the deployed system; an integer ledger is called a measure-theoretic accountant; a constant verifier-operation count is called a soundness proof; a `model_verified` bound is quoted without its tier. The traceability matrix already encodes this distinction, but prose does not have to obey it. `docs/ACADEMIC_PAPER.md` is read here as an example of the risk, not as a target: it is a narrative document, and the matrix does not certify its deployment-scale or performance narrative.

The matrix records the failure mode concretely. Row 14 is classified `fixed_vacuous_stub` (tier 1): a name proved a trivial goal and established nothing about its claim. Rows 4, 5, and 30 are `model_verified` (tier 2): verified against an abstract model or a simplified surrogate, with the runtime implementation not covered. Row 30 is the clearest caution: its filename says `Theorem6MeasureTheoreticConvergence`, but its status cell reads `model_verified` with an expectation-shaped rational model and an expectation bridge still open. A filename is not a status.

### 1.2 Why an enforceable claim surface

Status is a semantic claim, not metadata. A status cell can be edited from `fully_formalized` to `model_verified` without any Lean change, and a row can gain a status prefix while its claim, evidence, and notes remain unchanged. The repository's response is to make the status surface machine-readable and reviewed: a 50-row manifest keyed to the matrix, a taxonomy with trust tiers, an axiom probe for symbols whose proofs carry a trust obligation, a compile-coverage gate for unimported Lean files, a provenance gate for audited documents, and an append-only claim-transition log that must explain every Status change in a pull request.

This outline argues for a paper form that inherits that discipline: each assertion gets a row, a tier, named evidence, a path, and a PR anchor; each result states its hypotheses and its residual; and anything outside the matrix is labelled as narrative, empirical, or open.

### 1.3 What this outline covers

Sections 2–5 give the methods, three result clusters, limitations, and a reproducibility account. Section 6 is a one-page claim ledger. Section 7 lists open questions for external review. The outline deliberately does not introduce new theorems or Lean code; its contribution is the claim surface and the drafting discipline around it.

---

## 2. Methods

### 2.1 The matrix as the claim surface

`proofs/FORMAL_TRACEABILITY_MATRIX.md` has 50 numbered rows. Each row carries a short claim, a claim source, Lean modules, theorem names, runtime test evidence, a status, and notes. Rows are not a partition by assurance: the generated boundary reports 41 of 50 rows with a machine-checked core and 8 rows justified only by testing or by a by-definition/by-inspection correspondence, and states explicitly that sections may overlap because a machine-checked core can be conditional on an assumption while a proved Lean side can have an empirical-only Go bridge. Row 20 is an external project (`CausalMohawkBridge`) and adds no claim to this repository.

The boundary generator (`scripts/ci/generate_formal_claim_boundary.py`, run with `--check`) classifies rows mechanically from their Status/Notes/Evidence cells. It passes on this tree: `formal claim boundary check passed`. `scripts/ci/check_claim_counts.py` also passes: `50 matrix rows; 5 standing assumptions`. Its per-row summaries are keyword-derived and should not be read as exhaustive; for example, row 44's Status line certifies the change-of-variables layer, while its Notes record later updates that the status line does not carry.

### 2.2 Status taxonomy

`proofs/status_taxonomy.json` defines the ids and trust tiers used by the matrix. The relevant tiers, at a glance:

- Tier 5, `fully_formalized`: machine-checked in Lean with no trust beyond `propext`, `Classical.choice`, `Quot.sound`.
- Tier 4, `measure_theoretic_verified`: proved inside a measure-theoretic framework, still kernel-trust-probeable.
- Tier 4, `gaussian_rdp_derived`: the scalar Gaussian bound is derived from a proved integral, not asserted as an existence witness.
- Tier 3, `bridge_fully_formalized`, `structural_refinement`, `hypothesis_necessity_proved`, `mass_conservation_proved`, `group_law_partially_formalized`, `bridge_partial`, `refinement_rebuilt_from_vacuous_stub`, `arithmetic_bias_bounds_proved`: structural, conditional, or partial results, each with a specific limit.
- Tier 2, `model_verified`, `circuit_relation_modeled`, `empirically_verified_integration`, `empirically_verified_general_m`, `empirically_verified_ledger`, `empirical_pinned_external`, `phase_model`: model-, surrogate-, or empirical-level results.
- Tier 1, `fixed_vacuous_stub`: a fixed or vacuous stub that establishes nothing about the claim.

The #592 status/trust gate reported, on the current tree: tier counts 17/7/12/13/1 for tiers 5/4/3/2/1; 27 probe-required rows, 27 ok, 0 fail, 0 skipped; 0 unreviewed or invalid statuses; 50 total rows. That is a classification and trust-probe result, not a statement that every theorem is unconditional.

Two taxonomy facts matter for drafting. First, tier measures kernel trust, not applicability: a tier-5 theorem can rest on an explicit hypothesis such as `SchnorrDLHard`. Second, a row can be probe-free and still be a real refinement: rows 21 and 22 are `circuit_relation_modeled` (tier 2) and `structural_refinement` (tier 3) and do not carry an axiom probe, because their trust obligation is the external AGM structure, stated separately.

### 2.3 The #592 gates: status/trust, provenance, compile coverage, and the rest

PR `d7638d336` (#592, 2026-12-17) added four machine-checked gates and manifests, wired into `Makefile audit-ready-check` and `.github/workflows/full-validation-pr-gate.yml`:

1. **`check_status_trust.py`** — checks the 50-row status manifest against the taxonomy and the matrix Status cells, and in strict mode requires every probe-required row's symbols to resolve in `results/proofs/axiom_probe.json` with only `propext`/`Classical.choice`/`Quot.sound`.
2. **`check_compile_coverage.py`** — every `.lean` under `proofs/LeanFormalization`, `proofs/Specification`, and `proofs/Refinement` must be reachable from an entry module or listed in `proofs/quarantined/manifest.json` with a non-empty reason and kind (`quarantined` or `runner`).
3. **`check_doc_provenance.py`** — the audited document must carry a full 40-hex `Tree audited:` sha that exists and is an ancestor of HEAD, must not self-describe as uncommitted (or must carry a `Committed:` marker); an older audited commit is accepted only when the document declares itself historical (otherwise the gate fails); and the 2026-04-19 completion report must carry a `SUPERSEDED` banner. `--require-head` is the strict mode.
4. **`check_native_decide_trust.py`** — unchanged policy, now with a JSON emitter and fixed name matching; native-decide results are allowlisted rather than treated as axioms.

The same workflow runs `check_claim_transitions.py` (Status diffs against `origin/main` require a new, dated `Row <id>` entry and a numeric PR link), `check_claim_transition_log.py` (no placeholder or missing PR links), `check_claim_counts.py` (hand-written counts must match the tree), `check_refinement.py`, `check_refinement_coverage.py`, `check_claim_scope_citations.py`, and `generate_formal_claim_boundary.py --check`.

Verified on the current checkout (all exit 0):

- Status/trust: the 50-row table above, with `27/27 probe-required rows OK` and `0 fail`.
- Compile coverage: `93` files under the roots, `92` reachable, `4` quarantined, `1` runner; the one unreachable file is `proofs/LeanFormalization/Ed25519Test.lean`, designated the runner.
- Provenance: audited commit `e6f6ce6eb0af893ea01ef33ec2cb21da08fd1c27`, a historical checkpoint behind HEAD (not a current audit), SUPERSEDED banner present, no uncommitted self-description.
- Claim transitions: `No claim Status transitions in this diff.` (exit 0).
- Claim counts: `50 matrix rows; 5 standing assumptions` (exit 0).
- Boundary: `formal claim boundary check passed` (exit 0).

The axiom probe itself contains 657 entries: 650 resolve, and 7 unresolved are external `CausalMohawkBridge` symbols on row 20 (`Chernoff.binomial`, `Chernoff.tailNat_bound`, `Chernoff.tail_bound`, `Composition.chernoff_probability_bound`, `Lorentz.Q_apply_sub`, `Lorentz.lorentz_interval_aux`, `Lorentz.sq_sub_eq_one`), non-gating. The #592 commit reports 588/657 at commit time; the probe is regenerated by the native-decide gate, and the Makefile order (probe, then status/trust) is enforced by `audit-ready-check`.

#592 also changed only the Status-cell prefixes of rows 30, 34, and 45 to carry explicit taxonomy ids (`model_verified`, `gaussian_rdp_derived`, `group_law_partially_formalized`). Their claims, evidence, and notes are unchanged; three 2026-12-17 entries in `proofs/CLAIM_TRANSITIONS.md` record the classification changes. This is the correct shape of a status edit: a label moves, the claim does not.

### 2.4 Claim-transition log

`proofs/CLAIM_TRANSITIONS.md` is append-only. `scripts/ci/check_claim_transitions.py` diffs every row's Status column between `origin/main` and the PR working tree; any row whose Status changed must have a matching new heading in this file in the same PR. A generic pre-seeded entry cannot be reused. The entry format records the date, row id, old/new status, a 1–3 sentence reason, and the PR. The parser was fixed in #375 to rejoin wrapped table rows, after which a Status change on row 2 had previously been invisible to the gate.

The log is the audit/sign-off mechanism for the distinction between a good transition (a `sorry` closed, a vacuous theorem replaced, a gap honestly demoted) and a bad one (quiet inflation or quiet weakening). It is also why this outline does not propose editing generated files: the matrix is the input, the boundary is generated, and any matrix Status change must come with a transition entry and a regeneration check.

### 2.5 How this outline uses the ledger

Each section below names its matrix row, status, evidence, and path. The ledger in Section 6 is the authoritative crosswalk; if a sentence in the draft and the ledger disagree, the ledger and the matrix win, and the sentence is wrong.

---

## 3. Results

### 3.1 (a) Measure-theoretic RDP, composition, and the mechanism layer

**Row 34 — scalar Gaussian RDP, derived (`gaussian_rdp_derived`, tier 4; probe ok, 9 symbols).** `proofs/LeanFormalization/RenyiDivergenceMeasure.lean` defines the measure-theoretic Rényi divergence and proves the finite-support `RenyiDivergence` is its counting-measure special case (`renyiDivergenceMeasure_count_eq_renyiDivergence`). `gaussianIntegral_shift` derives `∫ exp(-b·(x-c)²) dx = √(π/b)` from Mathlib's `integral_gaussian` via translation invariance. `gaussianRDP_integrand` and `gaussianRDP_integral` prove `∫ q^α/p^(α-1) dx = exp(α(α-1)Δ²/(2σ²))` for `p = N(0,σ²)`, `q = N(Δ,σ²)`. `gaussianRDPBound_measure` derives `D_α = α·Δ²/(2σ²)`, with only `σ ≠ 0` and `α ≠ 1`. This supersedes the earlier existence witness `Theorem2RDP.gaussianRDPBound`; the matrix row 2 records the #373 transition. Not included here: the multivariate mechanism, composition across rounds in the measure-theoretic framework, and the `(ε,δ)` conversion (row 39 is an explicit rational bracket, not an exact equality).

**Row 35 — product-measure composition (`fully_formalized`, tier 5; probe ok, 4 symbols).** `proofs/LeanFormalization/RenyiDivergenceCompose.lean` proves `renyiDivergenceMeasure_prod`: for nonnegative densities with positive marginal integrands, `D_α(p1⊗p2 ‖ q1⊗q2)` with respect to `μ.prod ν` equals `D_α(p1‖q1) + D_α(p2‖q2)`. The factorization uses `Real.mul_rpow` (hence nonnegativity) and `MeasureTheory.integral_prod_mul`; the sum uses `Real.log_mul` (hence the marginal-integral positivity). `gaussianRDPMeasure_two_rounds` is the consumer: two independent Gaussian rounds compose to `2·α·Δ²/(2σ²)`. The negative control `renyiDivergenceMeasure_prod_positivity_needed` shows a one-point space with `p1 = 0` making the claimed equality read `log 0 = log 0 + log 4`. Scope: independent/product-measure composition only. Adaptive composition is not covered here; row 2's `RDP_adaptive_composition` covers the finite-support worst-case bound (#145). The correlated multivariate case is not covered (row 37 is diagonal only; row 44's status line is the infrastructure layer, see 3.3(c) and the open questions).

**Row 50 — Gaussian mechanism layer (`fully_formalized`, tier 5; probe ok, 10 symbols).** `proofs/LeanFormalization/GaussianMechanism.lean` proves the general-mean divergence for arbitrary means, recovering row 34 as the zero-mean case. It supplies `gaussianMechanismRelease`, `gaussianMechanism_rdp` for adjacent inputs with a stated L2 sensitivity, `gaussianMechanism_calibrated`, `gaussianMechanism_rdp_attained` (equality at `Δ = 1`, `σ = 1`, `α = 2`, so the bound is not loose-only), and `gaussianMechanism_sensitivity_load_bearing` as a negative control. Status: the mechanism layer is proved; the Go pipeline is not refined. The mechanism is a distributional model over the reals with a scalar query; sensitivity is an integrator input, not derived from a clipping norm; no DP guarantee is claimed for the seeded circuit (row 49). Cross-language evidence (#532, #534) pins `internal/dpmechanism` to exact rational values on four fixed inputs and to the noise multiplier `sigma/Delta`, with a negative control rejecting the sigma-as-variance reading, and provides a re-executable package under `results/refinement/dp-mechanism/` whose `run.sh` rebuilds and diffs Go JSON against `Lean/Bridge.lean`. Those are evidence and reproducibility artifacts, not claim upgrades: the refinement-coverage manifest remains partial/empirical.

**What (a) does not say.** It does not prove correlated multivariate RDP. Row 37 is `fully_formalized for diagonal Σ (independent coordinates); the general correlated case is NOT covered` (tier 5, probe ok). Row 44's Status is `measure_theoretic_verified` for the change-of-variables layer, not a correlated closure. Row 44's Notes record later work (#541–#547): diagonal recovery, a correlated result under an explicit `S = B*B` with invertible Hermitian `B`, a necessary `α ≠ 1` side condition with a refutation at `α = 1` and a punctured limit, and an unconditional `α = 1` KL identity. The status cell does not carry a correlated-closure claim, and this outline therefore treats correlated multivariate RDP as open at the claim-surface level. Any stronger reading would require a Status update, a transition entry, and a regenerated boundary.

### 3.2 (b) Biased Multi-Krum, the quantified radius, and the #552 neighbourhood limsup

**Row 43 — convergence without exact unbiasedness (`measure_theoretic_verified`, tier 4; probe ok, 16 symbols).** `proofs/LeanFormalization/MultiKrumConvergenceBias.lean` supplies `sgd_step_condexp_expand`, an unbiasedness-free conditional-expectation expansion; `biased_descent_inequality`, which replaces exact unbiasedness by `‖E[ĝ given ℱ] − ∇f(θ)‖² ≤ β²` and gives `E‖θ′−θ*‖² given ℱ ≤ (1 − ημsc/2)‖θ−θ*‖² + η²σ² + (2η/μsc)β²`; and `biased_multikrum_convergence_ae`, where with `a_t = η_t μsc/2` and `b_t = η_t²σ² + (2η_t/μsc)β_t²`, `∑ b_t < ∞` gives `V_t = ‖θ_t − θ*‖² → 0` a.s. via `supermartingale_convergence_ae`. Exact unbiasedness is the special case `β_t = 0`. The negative control `constant_bias_not_summable` shows a constant `B > 0` makes `∑ η_t B²` diverge, so the hypothesis genuinely fails.

**The radius.** `proofs/LeanFormalization/BiasedConvergenceRadius.lean` quantifies what survives a constant nonzero bias. `biasFloor_cancels` shows that at `r = 4β²/μsc²` the bias term cancels the contraction exactly, leaving only the summable noise term; `biasRecursion_tendsto_radius` proves the noiseless recursion converges to exactly that value via `prod_one_sub_tendsto_zero`; `radius_is_four_not_two` is the machine-checked witness. The roadmap's `2β²/μsc²` is corrected to `4β²/μsc²` because the contraction of `biased_descent_inequality` is `1 − ημsc/2`, not `1 − ημsc`; halving the contraction doubles the fixed point.

**The #552 assembly.** `proofs/LeanFormalization/StochasticLayer.lean` contains `stoch_neighbourhood_limsup`: for every `σ² ≥ 0`, under a nonnegativity hypothesis on `V`, a pathwise one-step descent inequality `hstep`, a.s. convergence of the noise martingale `hMconv`, `μsc > 0`, `c > 0`, `t₀ > 0`, `c·μsc/2 ≤ t₀`, it proves `∀ᵐ ω, limsup_t V_t ω ≤ 4β²/μsc²`. Variants `stoch_neighbourhood_limsup_of_bdd` (L1-bounded increments) and `_of_l2bdd` (L2-bounded) feed in `hM_conv_of_bdd` / `hM_conv_of_l2bdd`, which use `MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd`; `noiseMartingale_l1_bdd_of_increments` needs real summability of increment norms. `proofs/LeanFormalization/StochasticNeighbourhoodLimsup.lean` supplies the Toeplitz step (`weightedAvg_tendsto`), `corrSum_tendsto_of_weightedAvg`, and `recursion_bound`. The assembly is a real decomposition of the persistent-bias regime; it is not the trivial `Tendsto V → 0` implication.

**Honest caveats for (b).** Row 43's Status cell still reads: `measure_theoretic_verified` (real a.s. convergence via `supermartingale_convergence_ae`); the biased radius is now quantified for the descent recursion; **not** a statement about the deployed binary. The Status cell still does not mention #552. The row's Notes were corrected on 2026-12-17 (phase-2 correction commit) to record that `StochasticLayer.lean` proves `stoch_neighbourhood_limsup` for every `σ² ≥ 0` under explicit hypotheses, and that the limsup and `σ² > 0` cases are closed as statements about a stipulated recursion; the Status cell is unchanged, so this outline reports the assembly as tree-present and not Status-certified. The Notes correction is a documentation update, not a Status transition.

The per-step descent inequality in `stoch_neighbourhood_limsup` is an explicit hypothesis (`hstep`), not a theorem of these files; the nonnegativity of `V` is also a hypothesis. The real Multi-Krum rule is not asserted to satisfy any particular `β`; selection-induced bias is not derivable from the separation model (`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`). The theta-indexed centered-variance form is blocked, not proved: Mathlib's conditional-expectation lemmas produce null sets depending on the centering function, so `forall v, forallᵐ omega, Q omega v` does not yield `forallᵐ omega, Q omega (grad (theta omega))`; the fixed-v theorem is the substantive result (#553, #586). The uncorrected `DescentStepReal` (coefficient `-η`) is false; the corrected one-step coefficient is `-η(1 − ηL/2)`, and the noisy conditional-expectation step was proved under upper smoothness, unbiasedness, variance, and integrability (#550, #551). The unhalved rate `D/(Tη) + ηLσ²/2` is not derivable from smoothness alone; the noisy telescoping rate mirrors the corrected deterministic rate. Nothing here describes the deployed binary.

### 3.3 (c) AGM as structure, structural refinement, and the gate layer

**Rows 21–22 — circuit relation and structural refinement (`circuit_relation_modeled`, tier 2; `structural_refinement`, tier 3; neither probe-required).** Row 21 (`LeanFormalization/Theorem5Cryptography.lean`) models the Groth16/BN254 `WeightUpdateCircuit` with a seven-field `WeightStatement` carrying `NoiseNormBound`, the norm guard `Sum(Noise[i]²) ≤ NoiseNormBound²`, and a 63-bit range check. It proves completeness and binding for derived statements and carries negative controls for zero dataset, length mismatch, out-of-range gradient/noise/norm bound, and acceptance without witness (`theorem_weight_acceptance_no_witness`). Row 22 (`Refinement/ZKCircuit.lean`) proves the spec-vs-implementation refinement: `weight_impl_accept_iff` says the implementation predicate asserts nothing beyond hash equality, the circuit VK, and a non-zero dataset commitment; `weight_impl_complete` and `weight_impl_binding` give the honest directions; `zk_impl_accept_iff`, `zk_spec_verify_iff`, and `zk_preimage_unique(_bn254)` support the preimage uniqueness; and the `*_rejects_*` theorems are negative controls. The fourth property an audit would ask for — `weightImplVerify stmt p = true → exists w, WeightRelation stmt w` — is Groth16 knowledge soundness for the compiled R1CS. It is now stated, conditional on an explicit `Groth16KnowledgeSound` structure supplied at each use site and never an axiom; `weight_impl_knowledge_sound` is conditional, and `weight_impl_accepts_without_relation` is the load-bearing negative control. Nothing is proved unconditionally, and the model-to-deployed circuit correspondence remains a gap. Mathlib has no pairing or computational-hardness machinery; `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` records that the external `formal-snarks-project` framework pins Mathlib v4.33.0 against this repository's v4.30.0-rc2, so it cannot be adopted with a single Lake Mathlib. #538 made the AGM structure explicit and load-bearing for rows 21/22/49.

**The gate layer as part of (c).** The #592 gates are the enforcement mechanism for rows 21–22 and for the rest of the matrix: a status edit without a taxonomy id fails the status/trust gate; a missing manifest entry or a probe-required symbol that does not resolve with foundation-only axioms fails; an unimported Lean file fails compile coverage; an unaudited or uncommitted self-description fails provenance. Rows 21–22 are tier 2/3 and are not probe-required, but their external AGM obligation is recorded in the matrix notes and in `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md`. The gate layer does not convert an external assumption into a theorem; it prevents an unrecorded assumption from becoming an unlabelled status.

---

## 4. Limitations and threats to validity

### 4.1 Named standing assumptions

The boundary generator reports 34 of 50 rows resting on an explicit hypothesis or model assumption. The named assumptions visible in the matrix and taxonomy are:

| Assumption | Rows | What it is | Drafting note |
| --- | --- | --- | --- |
| `FloatOrderLaws` | 12 | Explicit structure for IEEE 754 double comparison, restricted to non-NaN; Lean `Float` carries no order axioms and Mathlib defines none | Not an axiom; passed as a hypothesis. The non-NaN restriction is load-bearing: an unconditional reflexivity law would be false because `NaN <= NaN` evaluates to false |
| `Fact (Nat.Prime q)` | 23, 25, 38 | Number-theoretic prime hypothesis for the arithmetic/group layer | Not a security assumption; a `Fact`, discharged or carried as stated |
| `SchnorrDLHard` | 25, 31, 32, 33 | Explicit hardness premise, defined rather than axiomatised | The reduction is conditional on it; no hardness proof is claimed |
| `Ed25519GroupLaws` | 22, 26, 33, 45 | Four facts consumed by the transfer: distributivity `addMul`, composition `mulMul`, well-definedness `congMul`, cancellation `injective`; supplied as an explicit structure, never an axiom | Earlier `zeroMul`/`oneMul` had zero dependents and were removed; each surviving law has a concrete violator |
| `Groth16KnowledgeSound` | 21, 22, 49 | Explicit AGM knowledge-soundness structure supplied at the use site | External AGM; not re-formalised; Mathlib cannot host it with the pinned version |

Model assumptions are separate: clustering/separation (rows 19, 42), the bias hypothesis `β` in place of unbiasedness (row 43), sensitivity as an integrator input (row 50), density nonnegativity and `δ > 0` / `α ≠ 1` side conditions (rows 37, 39, 44), and the idealized i.i.d. Bernoulli committee-assignment model (rows 1, 17, 48). Row 48 also carries a hypergeometric sampler model that the runtime does not instantiate.

### 4.2 Model/deployed and cross-language gaps

Lean cannot invoke Go. Cross-language correspondence is therefore either by definition (same quantity transcribed into Lean) or by empirical pinned test. Rows 12 and 13 use exact rational correspondence in some places and empirical pins in others; row 50's Go pipeline is explicitly not refined; the `#532` pin compares `big.Rat` values with a negative control, which is a discriminating test, not a machine-checked cross-language equality. The refinement-coverage manifest records partial/empirical status where the Go side is not covered.

### 4.3 Taxonomy and status-cell limits

Tier measures kernel trust, not applicability or deployment coverage. A tier-5 theorem can be conditional on `SchnorrDLHard` or `Ed25519GroupLaws`; a tier-2 row can be a real refinement with an empirical-only Go bridge; sections overlap by design. The generated boundary is keyword-derived and passes `--check`, but its per-row summaries are not exhaustive (row 44 is the example: the Status line is the change-of-variables layer, while the Notes carry #541–#547). Matrix Status cells can lag tree work: row 43 does not mention #552, and row 44's Status cell does not carry the correlated/KL developments in its Notes. Any attempt to cite those developments as results should first update the Status cell, add a transition entry, and regenerate the boundary.

### 4.4 Narrative drift

Hand-written prose is not machine-checked. `docs/ACADEMIC_PAPER.md` contains deployment-scale and performance narrative that the matrix does not certify; this outline deliberately does not adopt it. Probe artifacts are point-in-time captures from 2026-08-10 and are not re-measured by CI. The boundary generator's counts and the audit assurance document can drift; `check_claim_counts.py` now keys off a standing-assumption marker, which reduces but does not eliminate the risk.

### 4.5 Reproducibility limits

The formal verifier container and `make validate-formal` are the supported paths. The guide says not to build on Windows-mounted paths and recommends WSL with native storage. Kani is Unix-only and was blocked on the Windows host per the transition log. The Lean build is large (the #592 commit reports 8,410 jobs); a full rebuild was not re-run for this outline. CI checks internal consistency, compiles, and runs gates; it does not re-measure empirical probes or certify the Go runtime's numerical behaviour.

---

## 5. Reproducibility

### 5.1 Toolchain and commands

Pinned: Lean `v4.30.0-rc2` (`proofs/lean-toolchain`), the Mathlib ref in `proofs/lakefile.lean`, Go `1.27.5` (`go.mod`), and the gnark-crypto version pin. From the repository root:

```bash
make validate-formal                 # fails closed on matrix/test/report/bundle drift
make validate-formal-tooling-tests   # end-to-end tooling tests
python3 scripts/ci/verify_formal_verification_bundle.py \
  --bundle-dir results/proofs/formal-verification-bundle
make validate-formal-container       # pinned formal-verifier image
```

Clean-room container verification uses `docker/formal-verifier/Dockerfile` (Ubuntu 24.04, Lean via Elan, Go 1.27.5). For WSL, copy `proofs` to native storage and run `lake exe cache get` then `lake build LeanFormalization Specification Refinement`; do not build on `/mnt/c`.

The #592 gates can be run directly:

```bash
python3 scripts/ci/check_status_trust.py
python3 scripts/ci/check_compile_coverage.py
python3 scripts/ci/check_doc_provenance.py
python3 scripts/ci/check_claim_transitions.py
python3 scripts/ci/check_claim_counts.py
python3 scripts/ci/generate_formal_claim_boundary.py --check
```

All six were run on the current checkout and exited 0; the outputs quoted in Section 2.3 are from those runs.

### 5.2 What was verified, and what was not

Verified: the four #592 gates, the claim-count and boundary checks, the transition check, the status/trust table and tier counts, the compile-coverage counts, the provenance commit/behind count, and the axiom-probe resolution counts (650/657, with 7 non-gating external symbols).

Not verified here: a full `lake build LeanFormalization` (the #592 commit reports 8,410 jobs and exit 0; it was not re-executed for this outline); Go test suites; regeneration or freshness of `results/proofs/axiom_probe.json`; the accuracy of the `ACADEMIC_PAPER.md` claims; and any re-measurement of the 2026-08-10 probes. The #592 commit's own validation (build, gates, regression suites) is reported in its message, not independently repeated here.

---

## 6. Claim ledger (one page)

Every row maps a paper assertion to matrix row, status/tier, evidence, path, and PR. “—” means no PR anchor is claimed for that assertion (typically a static artifact or a gate run on the current tree).

| # | Paper assertion | Row | Status (tier) | Evidence | Path | PR |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | Matrix has 50 rows; taxonomy and manifest agree; 27/27 probe rows ok | — (manifest) | status/trust gate | 50-row table; 27 ok | `proofs/status_manifest.json`, `proofs/FORMAL_TRACEABILITY_MATRIX.md`, `scripts/ci/check_status_trust.py` | #592 |
| 2 | Tier counts 17/7/12/13/1; 50 total; 0 invalid | — (manifest) | status/trust gate | tier summary | same as #1 | #592 |
| 3 | Compile coverage 93/92/4/1; runner is `Ed25519Test.lean` | — (manifest) | compile-coverage gate | file counts | `scripts/ci/check_compile_coverage.py`, `proofs/quarantined/manifest.json` | #592 |
| 4 | Provenance: audited `e6f6ce6eb`, historical checkpoint behind HEAD (not a current audit), SUPERSEDED banner | — (manifest) | provenance gate | check output | `scripts/ci/check_doc_provenance.py` | #592 |
| 5 | Claim transitions require new dated entry + PR; no transitions in current diff | — (process) | transition gate | “No claim Status transitions in this diff.” | `proofs/CLAIM_TRANSITIONS.md`, `scripts/ci/check_claim_transitions.py` | #375 (parser), #592 (entries) |
| 6 | Generated boundary matches generator; 50 rows / 5 assumptions | — (generated) | boundary + counts checks | `--check` passed | `docs/FORMAL_CLAIM_BOUNDARY.md`, `scripts/ci/generate_formal_claim_boundary.py`, `scripts/ci/check_claim_counts.py` | #592 |
| 7 | Scalar Gaussian RDP derived: `D_α = αΔ²/(2σ²)`, only `σ≠0`, `α≠1` | 34 | `gaussian_rdp_derived` (4) | `gaussianRDP_integral`, `gaussianRDPBound_measure`, `renyiDivergenceMeasure_count_eq_renyiDivergence` | `proofs/LeanFormalization/RenyiDivergenceMeasure.lean`; matrix row 34 | #373 (row 2 transition) |
| 8 | Product-measure divergence adds; two Gaussian rounds give `2αΔ²/(2σ²)`; adaptive not covered | 35 | `fully_formalized` (5) | `renyiDivergenceMeasure_prod`, `gaussianRDPMeasure_two_rounds`, negative control `renyiDivergenceMeasure_prod_positivity_needed` | `proofs/LeanFormalization/RenyiDivergenceCompose.lean`; matrix row 35 | matrix row 35 (baseline) |
| 9 | Gaussian mechanism layer: guarantee, calibration, attained bound, sensitivity control; Go pipeline not refined | 50 | `fully_formalized` (5) | `gaussianMechanism_rdp`, `gaussianMechanism_calibrated`, `gaussianMechanism_rdp_attained`, `gaussianMechanism_sensitivity_load_bearing` | `proofs/LeanFormalization/GaussianMechanism.lean`; matrix row 50 | #529 |
| 10 | Go↔Lean mechanism pins are empirical evidence, not claim upgrades | 50 | `fully_formalized` (mechanism layer) | `internal/dpmechanism/lean_correspondence_test.go`; `results/refinement/dp-mechanism/run.sh` | `internal/dpmechanism/`, `results/refinement/dp-mechanism/` | #532, #534 |
| 11 | Biased descent: contraction `1−ημsc/2`, `(2η/μsc)β²`; `∑b<∞ ⇒ V→0` a.s.; constant bias not summable | 43 | `measure_theoretic_verified` (4) | `sgd_step_condexp_expand`, `biased_descent_inequality`, `biased_multikrum_convergence_ae`, `constant_bias_not_summable` | `proofs/LeanFormalization/MultiKrumConvergenceBias.lean`; matrix row 43 | #536 (radius), #550/#551 (noisy steps) |
| 12 | Radius is `4β²/μsc²`, not roadmap `2β²/μsc²` | 43 | `measure_theoretic_verified` (4) | `biasFloor_cancels`, `biasRecursion_tendsto_radius`, `radius_is_four_not_two` | `proofs/LeanFormalization/BiasedConvergenceRadius.lean`; matrix row 43 notes | #536 |
| 13 | #552 neighbourhood limsup `limsup V_t ≤ 4β²/μsc²` under `hstep` + `hMconv`; L1/L2 variants | 43 (Notes corrected 2026-12-17; Status cell still does not mention #552) | tree-present, not Status-certified | `stoch_neighbourhood_limsup`, `_of_bdd`, `_of_l2bdd`, `hM_conv_of_bdd/_of_l2bdd` | `proofs/LeanFormalization/StochasticLayer.lean`; `StochasticNeighbourhoodLimsup.lean`; matrix row 43 | #552; row 43 correction in phase-2 PR |
| 14 | Per-step descent inequality and `V ≥ 0` are hypotheses; theta-indexed form blocked; real-rule `β` not asserted; not deployed binary | 43 | `measure_theoretic_verified` (4) | `hstep`/`hV_nonneg` arguments; #553 theta-indexed gap; `docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md` | matrix row 43 notes; `StochasticLayer.lean`; docs | #550–#553, #586 |
| 15 | WeightUpdateCircuit relation; completeness/binding; negative controls; seven-field statement with `NoiseNormBound` | 21 | `circuit_relation_modeled` (2) | `WeightStatement`, `theorem_weight_completeness`, `theorem_weight_binding`, `theorem_weight_*_rejected`, `theorem_weight_acceptance_no_witness` | `proofs/LeanFormalization/Theorem5Cryptography.lean`; matrix row 21 | #538 (AGM structure) |
| 16 | Spec-vs-implementation refinement; `weight_impl_accept_iff`; completeness/binding; preimage uniqueness; negative controls | 22 | `structural_refinement` (3) | `weight_impl_accept_iff`, `weight_impl_complete`, `weight_impl_binding`, `zk_impl_accept_iff`, `zk_spec_verify_iff`, `zk_preimage_unique(_bn254)` | `proofs/Refinement/ZKCircuit.lean`; matrix row 22 | #538 |
| 17 | Groth16 knowledge soundness stated conditional on explicit AGM structure; not claimed unconditionally; model-to-deployed gap | 21–22 | `circuit_relation_modeled` / `structural_refinement` | `Groth16KnowledgeSound`, `weight_impl_knowledge_sound`, `weight_impl_accepts_without_relation` | `proofs/Refinement/ZKCircuit.lean`; `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md`; matrix rows 21–22 | #537, #538 |
| 18 | Row 30 status prefix only; claim/notes unchanged | 30 | `model_verified` (2) | status cell; transition entry | matrix row 30; `proofs/CLAIM_TRANSITIONS.md` | #592 |
| 19 | Row 44 status line is the change-of-variables layer; correlated not status-certified | 44 | `measure_theoretic_verified` (4) | status cell; Notes #541–#547; `gaussianRDPMeasure_correlated_*`, `gaussianRDPMeasureKL_of_posDef` | matrix row 44; `proofs/LeanFormalization/RenyiDivergenceMultivariateCovariance.lean` | #541–#547 |
| 20 | Row 37 diagonal only; general correlated not covered | 37 | `fully_formalized` (5) | `gaussianRDPMeasure_diagonal`, negative controls `gaussianDensity_zero_sigma`/`integral_gaussianDensity_zero_sigma` | `proofs/LeanFormalization/RenyiDivergenceMultivariate.lean`; matrix row 37 | matrix row 37 (baseline) |
| 21 | Idealized i.i.d. Bernoulli committee model; no production assignment; row 48 sampler not instantiated | 1, 17, 48 | row 1 `fully_formalized` (5); row 17 `fully_formalized` + `model_verified` (5/2); row 48 `arithmetic_bias_bounds_proved` + `hypergeometric_sampler_model_proved` (3) | matrix notes; `docs/COMMITTEE_SELECTION_AUDIT.md`; `HypergeometricCommittee.lean` | matrix rows 1, 17, 48; docs | #458, #531 |
| 22 | `FloatOrderLaws` explicit non-NaN hypothesis; `NaN <= NaN` false; not an axiom | 12 | `empirically_verified_general_m` (2) | `FloatOrderLaws` structure; transition entry #316 | `proofs/Refinement/MultiKrum.lean`; `proofs/CLAIM_TRANSITIONS.md` | #162, #316 |
| 23 | Cross-language correspondence is by definition or empirical pin, not machine-checked equality | 12, 13, 50 | mixed | matrix notes; `#532`/`#534` pins; refinement-coverage manifest | matrix rows 12, 13, 50; `results/refinement/dp-mechanism/` | #532, #534 |
| 24 | Probe artifacts are point-in-time 2026-08-10 captures, not re-measured by CI | — (evidence policy) | — | boundary “Reviewer evidence index” | `docs/FORMAL_CLAIM_BOUNDARY.md`, `docs/EVIDENCE_PACKAGE.md` | — |
| 25 | Hand-written narrative (e.g. `ACADEMIC_PAPER.md`) is not certified by the matrix; this outline does not adopt its scale/performance narrative | — (scope) | — | matrix scope; boundary read-order | `docs/ACADEMIC_PAPER.md`, `docs/FORMAL_CLAIM_BOUNDARY.md` | — |
| 26 | Correlated multivariate RDP is open at the claim-surface level; row 44 status carries the infrastructure layer only | 37, 44 | row 37 tier 5; row 44 tier 4 | status cells; Notes #541–#547 | matrix rows 37, 44 | open (see Q2) |

---

## 7. Open questions for external review

1. **Row 43 Status lag (Notes corrected 2026-12-17; Status unchanged).** The row's Notes now record the #552 `stoch_neighbourhood_limsup` assembly and close the limsup/`σ² > 0` wording, but the Status cell still does not mention #552. Should row 43's Status cell be updated to record the assembly, or should the row remain at the `supermartingale_convergence_ae` result plus the quantified radius because the assembly depends on an explicit pathwise descent hypothesis and a row-certified a.s. martingale convergence statement? If updated, what is the correct status id, and does it remain tier 4?
2. **Row 44 status vs Notes.** Row 44's Status line certifies the change-of-variables layer, while its Notes record #541–#547 (diagonal recovery, an explicit-factorisation correlated case, the necessary `α ≠ 1` condition with refutation and punctured limit, and an unconditional `α = 1` KL identity). What single status id and tier should carry that cluster, and should the correlated case remain outside a certified status until the CFC.sqrt/`Matrix.PosDef.sqrt` route and the `α = 1` convention are fully reconciled?
3. **AGM adoption.** Should the explicit `Groth16KnowledgeSound` structure remain hand-supplied, or is there a pinned path to adopt `formal-snarks-project` despite the Mathlib v4.33.0 vs v4.30.0-rc2 conflict? If not, how should the audit record the external trust boundary so it is not read as a local proof?
4. **Real-rule `β` and selection bias.** Can the real Multi-Krum rule be shown to satisfy any particular `β` under the clustering/separation model, or is the selection-induced bias obstruction (`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`) a permanent gap for this paper? What would an external reviewer need to see to accept the biased convergence result as a statement about the deployed rule rather than about an abstract aggregate?
5. **Theta-indexed variance.** Is the blocked theta-indexed centered-variance form closable with a Mathlib API that supplies a v-independent null set, or should the paper state the fixed-v theorem plus `hident` as the honest deliverable? Does the #583/#586-style documentation of the API limitation belong in the paper's limitations section?
6. **Go pipeline certification.** What is the minimal evidence that would upgrade row 50's Go pipeline from an empirical pin and a re-executable package to a machine-checked refinement? Would a new refinement surface plus a differential test suffice, or is the refinement-coverage manifest's partial status the binding constraint?
7. **Status-surface governance.** Should the generated boundary's keyword-derived per-row summaries be replaced by a generated narrative field, so that Status-line summaries cannot lag Notes (as row 44 suggests)? And should `check_claim_counts.py` also verify the boundary's 41/8 overlap language rather than only the 50-row and 5-assumption counts?

---

*Prepared as a narrative draft only; it introduces no new theorems. The phase-2 PR also carries the row 43 matrix Notes correction and the Stream A/D document updates; this outline does not modify generated files or Lean source.*
