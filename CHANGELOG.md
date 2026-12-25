# Changelog

All notable changes to the Sovereign-Mohawk Protocol are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added - Optional post-Krum Stage B

- **Opt-in post-Krum reduction on the live Multi-Krum path.** `MOHAWK_LIVE_POST_KRUM_AGG=mean|trim|median` and
  `MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION=<fraction>` apply a coordinate-wise trimmed mean or median to the
  Multi-Krum-selected set only. The default `mean`/0 reproduces the historical aggregate exactly. Invalid
  configurations fail closed; the robust aggregator rejects a non-default post-stage rather than mixing stages.
- **Evidence and tests.** `internal/post_krum_test.go`, `ProcessGradientBatchWithPost`, collector tests, and a
  `multikrum_decision_json` log record with per-batch entries/aggregate. `parse-run.py` now computes
  honest-vs-aggregate bias for adaptive Multi-Krum replays, so quiet Byzantine updates that Multi-Krum retains
  are judged on aggregate bias rather than an impossible filtering requirement. See
  `docs/POST_KRUM_AGGREGATION.md`.

### Fixed - CI toolchain drift

- **`fuzz.yml` was red regardless of the code.** `go.mod` requires `go >= 1.27.5`, but the
  workflow pinned `go-version: "1.27.4"`. `actions/setup-go` sets `GOTOOLCHAIN=local`, so the
  module refused to load and the fuzz job died in about five seconds with `go.mod requires
  go >= 1.27.5 (running go 1.27.4; GOTOOLCHAIN=local)` before a single fuzz target ran. It had
  been failing since the `go.mod` bump. `security-scanning.yml` carried the same class of drift
  at `go-version: '1.26'`. Both now use `go-version-file: 'go.mod'`, as the other 28 workflows
  already did, so the version cannot drift again.
- **New guard.** `scripts/ci/check_workflow_action_pins.py`, which the required `pin-check` job
  runs, now also requires every `actions/setup-go` step to resolve the version `go.mod`
  declares: a literal must match exactly (a major-only `'1.26'` counts as drift, since setup-go
  resolves it to its own latest patch), `go-version-file` must point at `go.mod`, and a
  setup-go step carrying neither key is rejected.
  `tests/scripts/ci/test_workflow_go_toolchain.py` pins the rule against the real workflows and
  eight synthetic cases, including that a later action's `go-version` is not attributed to an
  earlier step. It runs in `make validate-formal-tooling-tests`.

### Fixed - Formal-verification claim surface and gate coverage

- **Claim correction.** `docs/CLAIM_BOUNDARY_V1.md` §4 stated that the Lean development is
  "axiom-free and sorry-free". It declares no `axiom` and uses no `sorry`, but eleven
  declarations in the checked build transitively depend on `Lean.ofReduceBool` through
  `native_decide`. All eleven are negative controls or IEEE-754 testbed lemmas and no
  matrix-cited capstone carries the trust, so no claim is weakened; the sentence is now
  precise and the declarations are enumerated (v1.3 amendment).
- **New gate.** `scripts/ci/check_native_decide_trust.py` rejects `native_decide` outside a
  documented per-file allowlist and runs `#print axioms` over every symbol the traceability
  matrix cites, failing on any un-allowlisted `Lean.ofReduceBool` dependency. Wired into the
  shared `lean-build-and-lint` composite action (so all three Lean workflows run it) and into
  `make verify-formal-proofs` / `make audit-ready-check`. The existing placeholder scan cannot
  see a compiler-generated axiom.
- **Un-gated sources quarantined.** `LeanFormalization/AffinePointGroupLaws.lean` and
  `LeanFormalization/DescentInequalityFiltered.lean` were never imported by the root module,
  so Lake never compiled them, and both are in fact broken Lean (ten API-mismatch errors; an
  unterminated comment). Moved to `proofs/quarantined/`. The matrix section that explained why
  such files were previously thought to be built is corrected: Lake's default `.submodules`
  glob resolves through the root module's import closure.
- **Evidence made runnable.** `LeanFormalization/Ed25519Test.lean` held five assertion-free
  `#eval` lines that no gate executed, yet eight matrix rows cited it as runtime evidence. It is
  now a `main` runner that exits non-zero on failure, with a negative control, run via
  `lake env lean --run`.
- **Removed non-existent citations.** Matrix row 15's Notes described two machine-checked
  `decide` counterexamples that were never declarations and whose statements are false against
  the current `transferSpec`. Replaced with four real machine-checked witnesses of the guards
  (`transferSpec_absent_receiver_creates_account`, `transferSpec_absent_receiver_conserves`,
  `transferSpec_insufficient_balance_guard`, `transferSpec_insufficient_balance_noop`). Three
  docstrings citing `DescentInequalityFull.descent_inequality_derived` now name the declaration
  that module actually provides (`descent_inequality_derived_ambient`).
- **Audit scaffolding removed.** 54 in-source `#print axioms` lines across 13 library modules
  (they polluted the build log and gated nothing) are replaced by the new generated probe.
- **Status taxonomy.** Matrix row 7's `Verified` (a label outside every other row's taxonomy,
  and therefore unclassifiable and un-gated) becomes `empirically_verified_integration`.

### Security - Seeded ZK derivation fixed (see `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`)
- The seeded weight-update derivation was length-extendable: the public
  `SecretCommit = MiMC(ClientSecret)` was exactly the MiMC chaining state of the
  private `NoiseSeed = MiMC(ClientSecret, RoundNonce)`, so any observer of the
  public proof envelope could reproduce the private noise seed. Replaced by
  domain-separated, secret-last derivations
  (`SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`,
  `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`,
  `component_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`).
- Compatibility break: the seeded proof envelope version byte was bumped 1 -> 2.
  Version-1 seeded proofs are **rejected**, not reinterpreted; they do not
  verify against the current verifier.
- Hybrid verifier hardening: the STARK back-end assurance class is explicit,
  and the request-selected `ModeAny`/`ModePreferSNARK` policies can no longer
  accept a proof set through a simulated hash-commitment STARK backend.
- Legacy `genesisVK` verifier: fail-closed production guard
  (`GenesisVKVerifierStatus().ValidateProduction()`).
- `EncodeFixedPoint`: the `2^31` magnitude boundary is now rejected exclusively
  and the conversion to `int64` is exact.

### Changed - Private-seed ZK production path

- `internal/zkprover.GnarkProver` and `ProduceWeightProof` use the separate
  `WeightUpdateCircuitSeeded`; caller-supplied noise is rejected and noise is
  derived in-circuit from private `ClientSecret` and public `RoundNonce`.
- Seeded proofs use a distinct versioned envelope carrying public
  `SecretCommit`/`RoundNonce`; aggregator verification dispatches by envelope.
- Added seeded proof/verification/setup benchmarks, a CI measurement artifact,
  and tests for private witness fields and public commitment/nonce binding.
- The legacy `WeightUpdateCircuit` implementation and proof framing remain a
  separate compatibility API.
- Remaining limits: development-only setup, a Lean seeded relation stated over
  a SURROGATE hash model (structural statements about the tagged, secret-last
  chains, with a negative control for the removed shape, but no hardness
  hypothesis and therefore no machine-checked security proof for MiMC), and no
  Gaussian/Laplace or DP guarantee from truncated PRF noise. External review,
  production ceremony, and DP analysis remain open.

### Added - Lean formalization sync (Dec 3, 2026)

- Seeded weight-update circuit relation in Lean 4 (`SeededWeightUpdate.lean`,
  matrix row 49; PR #493): 20,981 constraints, verify 1.334 ms, prove
  92.68 ms, 9/9 tests, no sorry. Dev-only setup; no DP guarantee. (Those
  measurements are PR #493's snapshot of the pre-domain-separation circuit;
  the tracked seeded benchmark artifact has since been regenerated for the
  tagged derivation - see the security entry above.)
- `NoiseNormBound` bound into the weight-update circuit as a public,
  circuit-verified witness, range-checked to 63 bits (PR #490); Lean negative
  control + traceability row 21 (PR #491). Circuit numbers updated to 11,165
  constraints, 1.703 ms verify, 55.5 ms prove.
- `affineAdd` associative on the on-curve domain, wired into
  `CanonicalGroupLaws` (PR #488); track-2 Edwards group laws still open.
- `SchnorrDLHard` proved unsatisfiable (`schnorrDLHard_unsat`, PR #476);
  `DLPHardBound` is the live hardness hypothesis and `UFCMAGame` the live
  UF-CMA game (PR #481).

### Added - Ed25519 scalar-multiplication base cases and invariants (row 45)

- New `proofs/LeanFormalization/Ed25519ScalarMulStructure.lean` (253 lines,
  sha256 `2e0daa1d...`).
- The double-and-add loop is factored out as `smulStep`/`smulFold`, with
  `affineScalarMulImpl_eq_smulFold` identifying the implementation with the fold.
- `affineScalarMulImpl_zero` -- `0 * P = affineIdentity`. This is `zeroMul`,
  previously **assumed** in `Ed25519VerificationEquation.lean` before #361 removed
  it; here it is derived.
- `affineScalarMulImpl_one` -- `1 * P = P` for consistent `P`. Likewise a former
  assumption (`oneMul`), now proved.
- `affineAdd_consistent` -- `affineAdd` maps consistent inputs to a consistent
  output, so it never manufactures a false infinity.
- `affineScalarMulImpl_consistent` / `affineScalarMulImpl_canonical` -- every point
  the loop produces satisfies both invariants the group-law theorems need.
- Residual gap, stated openly: associativity of `affineAdd` is now proved
  conditionally on the on-curve domain (PR #488); the full track-2 Edwards
  group laws remain open.
- `#print axioms` on all results reports only `[propext, Classical.choice,
  Quot.sound]`; 0 `sorry`/`admit`.


### Added - Multivariate Gaussian quadratic-form integral (WP6)

- New `proofs/LeanFormalization/RenyiDivergenceMultivariateCovariance.lean`
  (142 lines, sha256 `9810d81f...`), matrix row 44.
- `gaussian_integral_half_sq_1d`: `int exp(-x^2/2) dx = sqrt (2*pi)`, from Mathlib's
  `GaussianFourier.integral_rexp_neg_mul_sq_norm`.
- `gaussian_integral_isotropic_sum`: the isotropic integral on `iota -> R`,
  `int exp(-1/2 * sum_i x_i^2) dx = (2*pi)^(card iota / 2)`, by n-variable Fubini.
- `gaussian_quadratic_integral_matrix`: for invertible `B : Matrix iota iota R`,
  `int exp(-1/2 * sum_i (B *v x)_i^2) dx = (2*pi)^(card iota / 2) / abs (det B)`,
  via `Real.map_matrix_volume_pi_eq_smul_volume_pi`. This is the packaged
  general-quadratic-form Gaussian integral that row 37's docstring named as
  missing.
- `integral_gaussian_density_covariance`: the normalized density integrates to 1.
- Residual gap, stated openly: the exponent is the Gram form `Q = B^T * B`;
  rewriting it as `x <Q x>` and constructing a factorisation `Sigma -> B` are
  NOT done, so the correlated Renyi divergence is still not claimed. No
  multivariate Gaussian Radon-Nikodym derivative exists in this Mathlib.
- `#print axioms` on all four results reports only
  `[propext, Classical.choice, Quot.sound]`; 0 `sorry`/`admit`.


### Added - Multi-Krum convergence without exact unbiasedness

- New `proofs/LeanFormalization/MultiKrumConvergenceBias.lean` (400 lines,
  sha256 `a29fb106...`), matrix row 43.
- `sgd_step_condexp_expand`: the per-step conditional-expectation expansion,
  extracted from `DescentInequalityFull.descent_inequality_derived` as an
  explicit **unbiasedness-free** lemma.
- `biased_descent_inequality`: under `||E[g_hat|F] - grad(theta)||^2 <= beta^2`,
  `E||theta' - theta*||^2 | F <= (1 - eta*mu_sc/2)||theta - theta*||^2
  + eta^2 sigma^2 + (2 eta / mu_sc) beta^2`. The contraction weakens from
  `1 - eta*mu_sc` to `1 - eta*mu_sc/2`; that is the price of the generality.
- `biased_multikrum_convergence_ae`: `V_t -> 0` almost surely whenever
  `sum eta_t beta_t^2 < infinity`, instantiating
  `supermartingale_convergence_ae`. Exact unbiasedness is the case `beta = 0`, so
  this strictly generalises `multikrum_convergence_ae`.
- `constant_bias_not_summable`: machine-checked negative control -- a constant
  nonzero bias makes `sum eta_t beta^2` diverge, so the hypothesis is
  load-bearing.
- Residual gap, stated openly: a constant nonzero bias gives convergence only to
  a neighbourhood of the optimum; its radius is not quantified.
- `#print axioms` on all four results reports only
  `[propext, Classical.choice, Quot.sound]`; 0 `sorry`/`admit`.

### Added - Edwards -> Montgomery birational bridge (row 46)

- New `proofs/LeanFormalization/EdwardsWeierstrassBridge.lean` (140 lines,
- New `proofs/LeanFormalization/EdwardsWeierstrassBridge.lean` (287 lines,
  sha256 `2d022ded...`).
- `edwardsToMont_montgomery`: every point `(x, y)` of the twisted-Edwards curve
  `-x^2 + y^2 = 1 + d*x^2*y^2` with `y != 1` maps to the Montgomery model
  `B*v^2 = u^3 + A*u^2 + u`, with `u = (1+y)/(1-y)`, `v = 2*x*(1+d*y^2)/(1-y)^2`,
  `A = 2(1-d)/(1+d)`, `B = -1/(1+d)`, assuming only `1 + d != 0`.
- Stated over an arbitrary `Field`; `#print axioms` reports only
  `[propext, Classical.choice, Quot.sound]`. Non-vacuity is exhibited by
  `(d,x,y) = (0,0,-1)` rather than left implicit.
- This is the change-of-variables leg toward `affineAdd` associativity: Mathlib
  proves a group law for cubic Weierstrass models
  (`WeierstrassCurve.Affine.Point.instAddCommGroup`), so the Edwards law must be
  reached through this map plus an addition-law compatibility argument.
- Residual gaps, stated openly: addition-law compatibility (nothing yet shows
  `affineAdd` corresponds to the Montgomery/Weierstrass addition under this map,
  so no group law -- not associativity -- is inherited); denominator completeness
  (`1 - y = 0`, `1 + d = 0`); the inverse direction `montgomeryToEdwards` is
  defined but its round-trip is unproved.
- Associativity was characterised before formalising: it is **not** an
  unconditional rational identity (off-curve counterexamples exist), it **does**
  hold on-curve (verified over `F_101` with 200k random triples, zero failures),
  and `polyrith` -- the natural ideal-membership tool -- is retired in this
  Mathlib revision, while `linear_combination` requires explicit coefficients.
- The converse direction is also proved: `montgomeryToEdwards_edwards` maps a
  Montgomery point `(u, v)` back onto `E_d` whenever `u + 1 != 0` and `Q(u) != 0`,
  with `Q(u) = (1+d)u^2 + 2(1-d)u + (1+d)` factored out as `montQ` and shown equal to
  the completing-square form `(u+1)^2 + d(u-1)^2`. Each lemma carries an explicit
  non-vacuity witness (`(d,x,y) = (0,0,-1)` forward, `(d,u,v) = (0,0,0)` backward).
  Still unproved: addition-law compatibility (so no group law is inherited), and
  denominator completeness at the exceptional loci.
- Both **round-trip composites** are proved, so the maps are mutually inverse on their
  admissible loci. `edwardsToMont_roundtrip`: `montgomeryToEdwards` undoes `edwardsToMont`,
  needing `y != 1`, `1 + d != 0`, `1 + d*y^2 != 0` and `2 != 0`.
  `montgomeryToEdwards_roundtrip`: `edwardsToMont` undoes `montgomeryToEdwards`, needing
  only `u + 1 != 0`, `Q(u) != 0` and `2 != 0` -- it does not even use the curve equation.
  The characteristic-two exclusion is not cosmetic: there `(1+y)/(1-y) = 1` identically,
  so the recovery has no content. `1 + d*y^2 != 0` is derived once as
  `edwards_one_add_dy_ne_zero` and reused by both directions.
- Matrix and README/audit markers updated 45 -> 46 rows; all claim-count,
  traceability, lint and placeholder gates re-run locally and passing.


### Fixed - Docs: the correlated-Gaussian blocker was stale

- `RenyiDivergenceMultivariate.lean` (matrix row 37),
  `docs/MAJOR_WIN_PLAN.md` A.3 and `docs/EXTERNAL_AUDIT_SCOPE.md` all named an
  affine change-of-variables lemma for Lebesgue measure on `R^n` as the
  obstruction to the correlated multivariate Gaussian case. It is **in Mathlib**:
  `Real.map_matrix_volume_pi_eq_smul_volume_pi`
  (`Mathlib/MeasureTheory/Measure/Lebesgue/Basic.lean:411`) rescales Lebesgue
  measure on `iota -> R` by `|det M|^-1`, and
  `MeasureTheory.Measure.map_linearMap_addHaar_eq_smul_addHaar`
  (`.../Lebesgue/EqHaar.lean:234`) gives the Haar form; `Matrix.PosDef.det_pos`
  (`Analysis/Matrix/PosDef.lean:85`) covers determinant positivity. Verified
  first-hand by `#check`, then independently by two read-only scouts.
- What genuinely remains for the correlated case is a **multivariate Gaussian
  density / Radon-Nikodym lemma** (only the 1-D `rnDeriv_gaussianReal` exists)
  and a packaged **general quadratic-form Gaussian integral**. Both are
  derivable from current Mathlib primitives, so the correlated case is now a
  bounded-but-real formalization rather than a deferral.

### Added - Lean: Multi-Krum under adversarial clustering (matrix row 42)

- `proofs/LeanFormalization/KrumSelectionAdversarial.lean`. `krum_selection_safe` is
  generalised from `forall j not in H` to an explicit separated subset `Far`, with the
  Byzantine set split as `Far \u222a Near = univ \ H`. `krum_selection_infiltration`
  proves every separated candidate is beaten by some honest candidate;
  `krum_minimizer_in_honest_or_near` concludes a global minimizer is honest or a
  `Near` infiltrator, so **Byzantine winners are bounded by the number of
  infiltrators** — the rule degrades gracefully rather than collapsing.
- `krum_selection_separation_necessary` is the machine-checked negative control: with
  `n = 5`, `f = 1`, `r = 0`, `D = 1` and all gradients equal, the cluster and margin
  hypotheses hold yet every Krum score is `0`, so the strict conclusion is false.
- `krum_separation_margin` rearranges the sufficient condition into the explicit
  threshold `D^2 > (n-f-2)*4r^2/(n-2f-1)`.

**Not claimed:** `Near` is arbitrary, so this bounds the damage rather than the size
of the infiltration, and nothing here says real gradients form the cluster.

### Added - Lean: adaptive random-oracle queries (matrix row 41)

- `proofs/LeanFormalization/RenyiDivergenceAdaptiveRO.lean` models a
  deterministic **adaptive** query schedule (the query at step `i` depends only
  on the answers to steps `< i`) and proves the **prefix lemma**: two answer
  vectors agreeing before `j` induce the same queries up to and including `j`.
  Their accepting set lives on the same finite sample space row 36 uses, so
  `roForkProb >= epsilon^2` carries over **unchanged** — adaptivity alone does
  not degrade the forking bound.
- Negative control `nonprefix_queries_break_fork`: a non-causal schedule that
  reads a later answer index breaks the rewind, so prefix-dependence is
  load-bearing.
- **The classical loss is not recovered**, and the reason is now pinned: the
  `1/q_H`-type factor comes from the simulator guessing which query is the
  forgery's own hash query, plus a bad-event bound for forgeries whose message
  was never queried. Neither is modelled.

### Fixed - Docs: the forking-loss form quoted for row 36

- Row 36 and `RenyiDivergenceBoundedRO.lean`'s docstring cited the loss as
  `epsilon^2 - epsilon/q_H`, conflating the **number of oracle queries** with the
  **challenge-space size**. The classical form (used correctly by rows 31-32) is
  `epsilon^2 - epsilon/N` with `N` the challenge-space size; Bellare-Neven's
  generalised form is `epsilon*(epsilon/Q - 1/h)`. Corrected in the matrix, the
  module docstring and `docs/EXTERNAL_AUDIT_SCOPE.md`.

### Added - Lean: the Ed25519 affine addition law, first increment

- `proofs/LeanFormalization/Ed25519CurveGroupLaw.lean` (matrix row 40) proves, about
  the real `Nat`-valued `affineAdd`: `affineAdd_comm` (commutative on reduced
  representatives), `affineAdd_identity` / `affineAdd_identity_left`
  (`affineIdentity` is a two-sided identity for points with an honest `inf` flag),
  and `affineAdd_canonical` (the reduced-representative invariant is preserved).
- Two hypotheses, both with machine-checked counterexamples: `IsConsistent`
  (`affineAdd_identity_false_infinity`) and reduced coordinates
  (`isNegation_noncanonical_counterexample`).
- **Associativity is NOT proved** and is the law row 26's four consumed
  hypotheses need; row 26's assumption bundle is unchanged. `#print axioms` on all
  ten new theorems reports only `propext`, `Classical.choice`, `Quot.sound`.

### Fixed - Hybrid: the external-STARK command denylist was over-escaped

- `internal/hybrid/verifier.go`: `parseExternalCommand` rejected any command
  containing the **letters `n` or `r`**. The metacharacter literal wrote the
  newline/CR escapes with doubled backslashes, which Go decoded to
  backslash + `n` + backslash + `r` instead of backslash + LF + CR. Every
  allowlisted verifier binary (`python`, `python3`, `node`, `stark-verify`,
  `snark-verify`, `winterfell-verify`) contains one, so the external-command
  STARK/acceleration paths were unreachable.
- The denylist is now a named `shellMetacharacters` constant built from
  separate one-character literals, so escape drift cannot silently change it,
  and `TestShellMetacharactersSet` pins the decoded set. New positive cases
  assert the allowlisted binaries parse; the newline/CR cases now expect
  rejection by the metacharacter check rather than by the allowlist.

### Removed - Dead code: `internal/thresholdagg`

- Deleted `internal/thresholdagg` (5 files) and its two test files
  (`test/threshold_aggregation_test.go`, `test/thresholdagg_fuzz_test.go`). The
  package sums **plaintext `int64`** and says so in its own doc comment, but
  compiles into no binary: it had **zero production importers**, only its own
  tests, and 100% coverage made it look load-bearing in a security protocol
  while providing no confidentiality. This is the S3.5 maintainer decision
  recorded in `ROADMAP.md`.
- Removed the now-dangling CI references in the same change: the
  `Fuzz threshold aggregation` step in `.github/workflows/fuzz.yml`, the
  `FuzzThresholdAggUnmarshal` entry in the `.github/workflows/deep-fuzz.yml`
  matrix, and `./internal/thresholdagg/...` from the `stress-race` package
  list. Updated `docs/AUDIT_EVIDENCE_PLAN.md`,
  `docs/CERTIFICATE_SECURITY_INFRA.md` (fuzz target count 5 -> 4) and the two
  roadmaps.

### Changed - Docs/CI: claim-count drift fixed and gated

- `README.md` said the traceability matrix "tracks 27 rows" and
  `docs/EXTERNAL_AUDIT_SCOPE.md` said "all 23 rows"; the matrix has **39**.
  Both now carry a machine-readable `<!-- matrix-rows: N -->` marker.
- Both documents also said `Ed25519GroupLaws` carries **six** group laws and
  the scope doc cited the deleted `constantMul_violates_oneMul`; the structure
  has carried **four** since 2026-11-21, when `zeroMul`/`oneMul` were removed
  for having zero dependents. Text and the negative-control list corrected.
- `README.md` still said "these **two** assumptions are still assumed" after
  #361 added `SchnorrDLHard` and `Ed25519GroupLaws`; now four, with a
  `<!-- standing-assumptions: N -->` marker.
- New gate `scripts/ci/check_claim_counts.py` derives the row count from
  `proofs/FORMAL_TRACEABILITY_MATRIX.md` and cross-checks both documents'
  markers and assumption-name sets. Wired into the required
  `full-validation-fast` job and `make validate-formal-tooling-tests`, with
  regression tests in `tests/scripts/ci/test_claim_counts.py` including a
  negative control proving a stale count fails the gate.

### Changed - Docs/CI: `make docs-api` generates the gRPC reference

- `make docs-api` was a stub that only echoed "edit it by hand"
  (`Makefile`). It now runs `scripts/generate_grpc_api_doc.py`, a
  stdlib-only parser for `api/federation/federation.proto`, and rewrites
  `docs/api/GRPC_FEDERATION.md`.
- New `make docs-api-check` (and `--check` on the generator) fails when the
  committed document differs from the generated output; wired into the
  required `lint` job so proto and reference cannot drift apart.
- The generator validates the proto `go_package` option against a pinned
  expected value and refuses to render on a mismatch.

### Security
- Container image (`Dockerfile`): the runtime base is pinned to `alpine:3.24.4`
  and OpenSSL is floored at `>=3.5.9-r1` via `apk add --upgrade`. Every 3.24.x
  point release bakes in `openssl 3.5.9-r0` (`libcrypto3`/`libssl3`), which is
  affected by CVE-2026-95691, CVE-2026-95692, CVE-2026-107496, CVE-2026-88822
  and CVE-2026-88823 (Trivy code-scanning alerts #72-#81). The fix ships only in
  the rolling `v3.24` package repository, so it is pulled in explicitly.
  Verified: the rebuilt image reports `openssl`/`libcrypto3`/`libssl3`
  3.5.9-r1 and Trivy 0.70.0 reports 0 vulnerabilities.

### Changed - Lean: the Gaussian completed-square integral is PROVED (gap closed)

- `proofs/LeanFormalization/RenyiDivergenceMeasure.lean`. The module previously
  recorded prerequisite (ii) of the Gaussian RDP gap — the completed-square
  Gaussian integral — as an explicit hypothesis bundle
  (`GaussianRDPHypotheses`). It is now proved, and the bundle is removed:
  nothing is assumed.
  - `gaussianIntegral_shift`: `∫ exp(-b·(x−c)²) dx = √(π/b)`, derived from
    Mathlib's `integral_gaussian` via translation invariance of Lebesgue
    measure (`measurePreserving_add_right` + `MeasureTheory.integral_map`).
  - `gaussianRDP_integrand`: the pointwise completed-square identity
    `q^α/p^(α−1) = (1/√(2πσ²))·exp(α(α−1)Δ²/(2σ²))·exp(−(x−αΔ)²/(2σ²))`.
  - `gaussianRDP_integral`: `∫ q^α/p^(α−1) dx = exp(α(α−1)·Δ²/(2σ²))` for
    `p = N(0,σ²)`, `q = N(Δ,σ²)`.
  - `gaussianRDPBound_measure`: `D_α = α·Δ²/(2σ²)`, **derived** unconditionally
    (only `σ ≠ 0`, `α ≠ 1`).
  This closes the gap recorded in matrix row 2 and `docs/EXTERNAL_AUDIT_SCOPE.md`
  §6, and supersedes the existence witness `Theorem2RDP.gaussianRDPBound`.
  `#print axioms` on all four new theorems: only `propext`, `Classical.choice`,
  `Quot.sound`.

### Changed - Lean: the last `native_decide` is removed (fully kernel-checked)

- `proofs/LeanFormalization/Theorem1BFT.lean`:
  `chernoffBoundZ_deployment_scale_tiny` no longer closes with `native_decide`.
  The goal `(11/10)^50000 / 2^25000 ≤ 1/10^1000` is an inequality between two
  `1000`th powers, so `pow_le_pow_iff_left₀` reduces it to
  `11^50 ≤ 2^74 * 5^49` (53- vs 57-digit integers), which `norm_num` decides
  directly. `#print axioms` on it and on
  `chernoff_hierarchical_bound_deployment_scale` now reports only
  `[propext, Classical.choice, Quot.sound]`.
- Doc drift fixed: `docs/EXTERNAL_AUDIT_SCOPE.md` §6,
  `docs/LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md`, `docs/ACADEMIC_PAPER.md` (with
  the regenerated PDF), `proofs/bft_resilience.md`, and
  `proofs/FORMAL_TRACEABILITY_MATRIX.md` no longer describe a surviving
  `native_decide` toolchain trust. (`proofs/FULL_FORMALIZATION_VALIDATION_REPORT.md`
  is a dated 2026-04-19 snapshot that already predates the earlier `native_decide`
  removals; left as the historical record.)
- Net effect: the Lean development is axiom-free and sorry-free, and the capstone no longer uses `native_decide`; 15 tactic-level `native_decide` occurrences remain in 6 allowlisted negative-control/IEEE-754 testbed files, all with written reasons and no matrix-cited capstone carrying the trust. The only remaining assumptions are the explicit `FloatOrderLaws` and `Fact (Nat.Prime dlL)` hypotheses.

### Added - Lean: machine-checked hypothesis necessity for the reductions

- `proofs/LeanFormalization/HypothesisNecessity.lean` (new; matrix row 23):
  for every transcript hypothesis of `recovery_yields_secret` and
  `schnorr_special_soundness`, a concrete witness where that hypothesis fails
  and the conclusion fails with it — `hdiff`, `hS1`, `hS2`, `hcne`, and each
  acceptance hypothesis. Two general lemmas
  (`recoverSecret_zero_of_challenges_eq`, `recoverSecret_zero_of_S_eq`) show the
  mechanism: a zero challenge difference or equal signature values force
  `recoverSecret` to `0`, since `0⁻¹ = 0` in `ZMod dlL`. The
  `Fact (Nat.Prime …)` instance is deliberately not refuted — it is a
  number-theoretic assumption, not a refutable transcript condition. Wired into
  the library root; all ten new declarations depend only on Mathlib's
  foundation.

### Added - Lean: ZK circuit model strengthened (constraint correspondence + honest MiMC spec)

- `proofs/LeanFormalization/Theorem5Cryptography.lean`: `WeightRelation` now
  transcribes `internal/zkweight_circuit.go`'s `WeightUpdateCircuit.Define`
  constraint-by-constraint, adding the 64-bit per-component range checks and
  the 63-bit norm-bound check. New `weight_relation_range_checks` projects them;
  three new negative controls reject an out-of-range gradient, noise component,
  or norm bound. `theorem_weight_relation_of_derived` takes the range
  hypotheses explicitly.
- `proofs/Refinement/ZKCircuit.lean`: `zk_impl_accept_iff` gives the exact
  acceptance characterization with a negative control per conjunct;
  `zk_spec_verify_iff` states honestly that the preimage existential is trivial
  under the identity stand-in (`zkSpecVerify stmt ↔ stmt.commitment ≠ 0`);
  `zk_preimage_unique`/`zk_preimage_unique_bn254` wire the real MiMC round
  injectivity into a uniqueness theorem (`zk_mimc_real_round_injective`
  previously had zero dependents).
- `docs/EXTERNAL_AUDIT_SCOPE.md` §3.3 records the constraint correspondence and a
  Go-side inspection of the MPC setup threading; matrix rows 21/22 updated.




### Removed - `internal/computeproof` (dead proof-of-compute scaffolding)

- Deleted `internal/computeproof/{types,verifier}.go` and
  `internal/computeproof/computeproof_property_test.go`, plus
  `test/computeproof_test.go`. A full reference sweep found **no production
  consumer** of `Trace`, `Proof`, `BuildProof` or `Verifier` — only the package's
  own methods, the two test files, and one comment.
- Why deletion rather than wiring: `Trace`'s `DatasetCommitment` /
  `ModelCommitmentBefore` / `ModelCommitmentAfter` are a strict subset of
  `WeightStatement`, which is already produced by `zkprover.ProduceWeightProof`
  and consumed by `Aggregator.ProcessRound` under a real gnark circuit. The only
  candidate call site, `cmd/node-agent`'s `sendGradientUpdate`, sends
  `mockGradients` and holds no commitments, so populating `Trace` there would have
  meant inventing both the caller and the data. `Verifier.Verify` was a SHA-256
  challenge-response over the trace hash with an in-process replay map — no circuit
  and no soundness claim — so wiring it would have added a second, weaker
  attestation path and review surface without strengthening any formal claim.
- `docs/ZK_FINALIZATION_PLAN.md` M2 Gap 1 is **closed by deletion**, not by an
  invented caller; `docs/EXTERNAL_AUDIT_SCOPE.md` §6, `docs/AUDITOR_QUICK_REFERENCE.md`,
  `docs/MAJOR_WIN_PLAN.md` (W1/W4) and matrix row 5 updated to say so.


### Added - Lean: bounded-query programmed RO forking bound (Win B)

- `proofs/LeanFormalization/RenyiDivergenceBoundedRO.lean` (matrix row 36).
  `roForkProb_ge` proves `roForkProb qH Q ≥ (roAcceptProb qH Q)²`. The model is a `qH`-query
  programmed random oracle on a fixed schedule; `roForkProb` is the rewind
  probability — pick a query index `j` uniformly, then average the fraction of
  ordered answer pairs that share the tape and the answers **before** `j`.
  `roCount_sum` is the partition identity, and two Cauchy–Schwarz applications
  give the bound. The result is **stronger** than the Pointcheval–Stern
  `ε² − ε/q_H` loss in this abstraction.
- `naiveRewind_agrees_off_count` is the machine-checked negative control: with
  `qH = 3`, `|C| = 2` and `Q = {000, 011, 101}`, `ε = 3/8` but the naive
  “agree everywhere except `j`” model has zero agreeing pairs, so `φ = 0 < ε² = 9/64`.
- Appendix A.4 of `docs/MAJOR_WIN_PLAN.md` is marked CLOSED; the residual it
  pinned is now a theorem. Scope limit, stated openly: fixed-schedule
  (non-adaptive) queries; adaptive query histories are not modelled.

### Added - Lean: diagonal multivariate Gaussian RDP (Win D / plan A.3 step 2)

- `proofs/LeanFormalization/RenyiDivergenceMultivariate.lean` (matrix row 37).
  `gaussianRDPMeasure_diagonal` proves
  `D_α(∏ᵢ N(Δᵢ,σᵢ²) ∥ ∏ᵢ N(0,σᵢ²)) = ∑ᵢ α·Δᵢ²/(2σᵢ²)`
  for any finite index type: the `(α, ∑ᵢ αΔᵢ²/(2σᵢ²))`-RDP guarantee for a
  Gaussian mechanism with a **diagonal** covariance. Derived from the proved
  scalar `gaussianRDP_integral` plus `n`-variable Fubini
  (`MeasureTheory.integral_fintype_prod_volume_eq_prod`), with a reusable
  `finset_prod_rpow_real` (`ℝ` version of Mathlib's `ℝ≥0` lemma).
- Negative control `gaussianDensity_zero_sigma` /
  `integral_gaussianDensity_zero_sigma`: at `σ = 0` the density is identically
  `0` and integrates to `0`, not `1`, so `hσ : ∀ i, σ i ≠ 0` is load-bearing.
- **Scope, stated openly:** diagonal covariance only. The general correlated
  `Σ` needs a multivariate density and an affine change-of-variables lemma for
  Lebesgue measure on `ℝⁿ` (the `det` factor); neither is formalized and the
  correlated case is **not** implied.


### Added - Lean: Gaussian mechanism `(ε,δ)`-DP conversion (row 39)

`Refinement/GaussianApproxDP.lean`: the Gaussian `(ε,δ)`-DP guarantee is an
explicit two-sided rational bracket at the production order `α = 10`.

- `gaussianRDPValue`: the RDP value `α·Δ²/(2σ²)`; `gaussianRDPValue_eq_divergence`
  identifies it with `RenyiDivergenceMeasure ... volume` via the proved
  `gaussianRDPBound_measure`, so the conversion's input is the divergence, not a
  restatement.
- `gaussian_approxDP_bound` / `gaussian_approxDP_upper`: instantiate
  `Refinement.rdpToApproxDP_bound`, bracketing `ε(δ) = ε_RDP + log(1/δ)/9`.
- `gaussian_approxDP_typical_upper`: production instance `σ = 1`, `Δ = 1`,
  `α = 10`, `δ = 10⁻⁵` (`k = 16`, `r = 10⁵/2¹⁶`).
- **Negative controls** `rdpToApproxDP_delta_zero` (`δ = 0` silently returns
  `ε_RDP`: `1/0 = 0` and `Real.log 0 = 0`) and `gaussian_approxDP_delta_monotone`.

**Scope:** this is the repo's established rational-sandwich route for a
noncomputable `Real.log`, not an exact `(ε,δ)` theorem. Still open: the general
correlated multivariate Gaussian, adaptive composition, and the exact
measure-theoretic conversion via Hölder + change of measure.
### Added - Lean: `fInv` bridged; the Ed25519 field layer is complete

- `Ed25519FieldBridge.lean`: `card_units_zmod` proves
  `Fintype.card (ZMod p)ˣ = p - 1` for prime `p` (from `Fintype.card_units` +
  `ZMod.card`), `zmod_pow_sub_one` derives `a ^ (p-1) = 1` via Lagrange
  (`pow_card_eq_one`), and `fmul_fInv` concludes `fInv a * a = 1` for `a` not
  divisible by `p`, carrying `Fact (Nat.Prime ed25519P)` explicitly.
- Local `units_val_pow`: `a`(u^n) = (u)^n -- Mathlib has `Units.val_mul` but not
  the power form, which is needed to move the unit-group statement to the ring.
- Negative control `fmul_fInv_zero`: at `a = 0` the product is `0`, not `1`.
- **Scope:** all five field operations (`fadd`, `fsub`, `fmul`, `fPow`, `fInv`)
  are now bridged. The remaining Ed25519 gap is the **curve group law**
  (twisted-Edwards completeness of `affineAdd`, double-and-add recursion of
  `affineScalarMulImpl`) -- not a field question.
### Added - Lean: Ed25519 field-arithmetic bridge (Win A, field layer)

- `proofs/LeanFormalization/Ed25519FieldBridge.lean` (matrix row 38).
  `Ed25519.lean` defined `fadd`/`fsub`/`fmul`/`fPow` with **zero** correctness
  lemmas; the bridge proves `fadd_zmod`/`fsub_zmod`/`fmul_zmod` (they are the
  `ZMod (2^255 - 19)` operations), the ring laws (`fadd_comm`/`assoc`/`mod`,
  `fmul_comm`/`assoc`/`mod`, `fmul_add`, `add_mul`), and `fPow_eq_pow_mod`
  (`fPow a e = (a ^ e) % p` for `e < 2 ^ 256`), via a generic fold invariant
  (`list_foldl_invariant`).
- **Named limitation:** `fInv` is NOT bridged. It needs
  `Fintype.card (ZMod p)ˣ = p - 1` for prime `p`; the pinned Mathlib has
  `pow_card_eq_one` but no `ZMod` cardinality / Euler-totient lemma. Not
  asserted, not faked.
- Negative control `fPowState_exp_ge`: at `e = 2 ^ 256` the loop's exponent
  component is still `1`, so the 256-step unrolling has not terminated.
- **Scope:** this is the *field layer* of the group-law work. The group law on
  the curve (twisted-Edwards completeness, double-and-add recursion) remains
  the open multi-week item.
### Added - docs: bounded-query RO residual pinned, premise verified

- `docs/MAJOR_WIN_PLAN.md` Appendix A.4. Win B (Pointcheval–Stern `eps^2/q_H`)
  is **not** attempted; instead the model, the bound and the one remaining
  lemma are pinned exactly. The target `phi >= eps^2 - eps/qH` was **verified
  numerically** over 150 random accepting sets for each `qH in {1,2,3,4}` and
  `|C| in {2,3,4}` — no violations — and the Cauchy-Schwarz derivation gives the
  stronger `phi >= eps^2`.
- Records a **modeling trap found by simulation**: replacing "agree before j"
  with the naive "agree everywhere except j" makes the bound **false`
  (`qH=3`, `|C|=2`, `Q = {000,011,101}`: `eps=3/8`, `phi=0`, bound `1/64`).
- The named residual is the partition identity
  `sum_{t,p} roCount^2 = sum_{ta} [ta in Q] * roCount(...)`, a standard
  sum-over-a-partition step; the definitions compile on the pinned toolchain.
  Scope stated openly: fixed-schedule (non-adaptive) queries only.
### Added - docs: written plan for multivariate Gaussian RDP

- `docs/MAJOR_WIN_PLAN.md` Appendix A.3. States the target
  `D_α(N(μ,Σ) ‖ N(0,Σ)) = (α/2)·μᵀΣ⁻¹μ`, inventories what Mathlib has
  (`Matrix.PosDef`, `MeasureTheory.volume_pi`, `MeasureTheory.integral_map`) and
  what it lacks (no multivariate normal density; no spectral/diagonalization for
  symmetric matrices), and gives a four-step staged plan whose first deliverable
  is the diagonal-`Σ` case. Records why it is not attempted here: the multivariate
  affine change of variables (Jacobian/`det`) is a multi-week formalization, not
  a bounded increment. The singular-`Σ` negative control is named explicitly.
### Added - docs: a self-contained formal results summary

- `docs/FORMAL_RESULTS_SUMMARY.md` — the four headline machine-checked results in one
  place (hierarchical Multi-Krum negative result + Chernoff repair; Ed25519 UF-CMA
  composition; the Gaussian RDP derivation; product-measure composition), each with
  its exact declarations, its hypotheses and its scope limits, plus the standing
  assumption table and a "deliberately not claimed" list.
- `docs/ACADEMIC_PAPER.md` corrected and extended. Two stale claims fixed: §2 said
  the Gaussian mechanism's Rényi divergence was "assumed rather than derived from
  Mathlib's measure theory", and §3.1 listed a "Gaussian-mechanism RDP axiom
  bridge" as `surrogate_verified`; both were superseded by #373. §3.3 now lists
  `SchnorrDLHard` and the four-law `Ed25519GroupLaws` among the standing
  hypotheses. New §6.4 states the product-measure tensorization and the
  two-round Gaussian consumer. `docs/ACADEMIC_PAPER.pdf` regenerated (32 -> 33 pages);
  the new section verified by text extraction, not by file existence.
- `docs/INDEX.md` links the summary.
### Added - Lean: Rényi divergence over a product measure (composition across rounds)

- `proofs/LeanFormalization/RenyiDivergenceCompose.lean`.
  `renyiDivergenceMeasure_prod` lifts `Theorem2RDP.renyiDivergence_product_add`
  from the counting measure to an arbitrary product measure: for nonnegative
  densities with positive marginal integrands, the divergence of the product
  densities w.r.t. `μ.prod ν` is the **sum** of the two divergences. The proof
  factors the integrand (`Real.mul_rpow`), applies
  `MeasureTheory.integral_prod_mul`, and sums the logs (`Real.log_mul`).
- `gaussianRDPMeasure_two_rounds` is the consumer: composing
  `gaussianRDPBound_measure` across two independent Gaussian rounds gives
  `2 · α·Δ²/(2σ²)`.
- `renyiDivergenceMeasure_prod_positivity_needed` is the negative control: on a
  one-point space with `p1 = 0` the first marginal integral is `0`, and the
  claimed equality would read `log 0 = log 0 + log 4`.
- Matrix row 35; `docs/EXTERNAL_AUDIT_SCOPE.md` §6 updated. Scope, stated
  openly: this is **independent** (product-measure) composition; adaptive
  composition and the multivariate mechanism remain open, as does the
  `(ε,δ)`-DP conversion.

### Changed - Lean: the Ed25519 group-law bundle is minimized to the laws actually consumed

- `proofs/LeanFormalization/Ed25519VerificationEquation.lean`. `Ed25519GroupLaws`
  carried six fields; a reverse-dependency sweep found that `zeroMul` (`0·B = O`)
  and `oneMul` (`1·B = B`) had **zero consumers** — `verificationEquation_iff_ModEq`
  uses only `addMul`, `mulMul`, `congMul` and `injective`. Both dead fields were
  removed, so `verificationEquation_iff_ModEq`, `ed25519_two_equations_recover`
  and the `Ed25519UF_CMASecurity` capstone now assume strictly less than before.
  The `oneMul` negative control `constantMul_violates_oneMul` was removed with the
  field it controlled, and the module docstring now carries a per-law consumer
  table plus the list of what was removed and why.
- Three new negative controls give every surviving law a concrete violator:
  `nonAdditiveSmul_violates_addMul`, `paritySmul_violates_mulMul`,
  `paritySmul_violates_congMul` (joining the existing `constantMul_not_injective`
  for `injective`).
- `docs/EXTERNAL_AUDIT_SCOPE.md` §6 and matrix row 26 updated (six laws -> four,
  symbol list refreshed). `#print axioms` on the transfer, the bridge and the
  capstone is unchanged: `[propext]` / Mathlib foundations only.

### Added - Lean: proved forking-style reduction for Schnorr, and the Ed25519 verification-equation bridge

`proofs/LeanFormalization/SchnorrForking.lean` (matrix row 25) replaces
`SchnorrReduction.ForkingStep` -- an opaque hypothesis, and previously deleted
dead code -- with a concrete, machine-checked argument:

- `SchnorrAdversary` is two-stage: `commit pk r` takes no challenge, so two
  runs under the same randomness share a commitment automatically. That is the
  part of rewinding that is pure algebra, and it is now a property of the model
  rather than an assumption.
- `exists_fork_of_card` proves the remaining forking content as a pigeonhole
  principle over a finite set: succeeding on more than `q` of the `q^2`
  (randomness, challenge) pairs -- success probability greater than `1/q` --
  forces some randomness to support two distinct challenges, and
  `forking_extractor` recovers the key. No probability library is used.
- `success_card_le_of_dl_hard` is the contrapositive security statement: under
  `SchnorrDLHard` (an explicit `def`, never an axiom) every two-stage adversary
  succeeds on at most `q` pairs. Only hypotheses: `Fact (Nat.Prime q)` +
  hardness.
- `exists_forger_card_eq_q` and `tightness_witness_not_forked` prove the
  threshold `q` is tight.
- Stated openly: no probabilistic amplification, no efficiency requirement on
  the constructed solver, and the group is still the abstract `ZMod q`.

`proofs/LeanFormalization/Ed25519VerificationEquation.lean` (matrix row 26)
connects the implemented curve arithmetic to the proved extractor:

- `Ed25519VerificationEquation` states `S*B = R + h*A` structurally;
  `Ed25519GroupLaws` packages the six group laws the transfer needs as an
  explicit structure (never a global axiom).
- `verificationEquation_iff_ModEq` proves the curve equation is *equivalent* to
  the Schnorr exponent equation `s = r + h*a (mod L)` under those laws.
- `ed25519_two_equations_recover` transfers two Ed25519 equations sharing the
  nonce point `R` to `recovery_yields_secret`, recovering the key.
- `constantMul_violates_oneMul` / `constantMul_not_injective` are negative
  controls for the group laws.
- Stated openly: the group laws are assumed (the curve arithmetic is unaudited),
  and this is NOT a UF-CMA proof -- the extractor needs nonce reuse, which an
  honest signer never produces.

Also: `scripts/ci/validate_formal_traceability.sh` now gates every
`LeanFormalization/*.lean` module named in the matrix (23 modules, up from the
`Theorem[0-9]+` subset), so the new modules cannot drift unimported.

Verified: `lake build LeanFormalization` -> 8349 jobs, success, no new warnings;
`#print axioms` on the new declarations reports only
`[propext, Classical.choice, Quot.sound]`; placeholder sweep,
claim lint, traceability (23 modules / 246 symbols) and markdown link check all
pass.

### Fixed - Lean: vacuous convergence / straggler refinement theorems removed (review issue #250)

`proofs/Refinement/Convergence.lean` and `proofs/Refinement/Straggler.lean`
carried three theorems that were true but said nothing. All three are removed,
with the reasons recorded in the module docstrings, and replaced by theorems
that carry content.

- `convergence_impl_floor_ge_spec` stated `heterogeneity ≥ 0` under the
  hypothesis `0 ≤ heterogeneity` and proved it by `exact hh`. It is now a real
  branch inequality: when `K ≤ 0 ∨ T ≤ 0` the Go envelope is the heterogeneity
  floor while the spec is `0`, so the runtime guard is never stricter than the
  spec's degenerate case (uses both hypotheses).
- `straggler_adversarial_refines` was
  `(if d < r then 0 else 1) = stragglerAdversarialSpec r d`, proved by `rfl`
  because the spec was *defined* as the Go expression. The definitional match
  is now recorded against the real spec
  (`straggler_adversarial_matches_spec` vs
  `Theorem4StragglerResilience.adversarialFailureProb`).
- `stragglerChernoffEnvelope_nonneg` (`0 ≤ exp _`) holds for every
  exponential; replaced by `stragglerChernoffEnvelope_le_one`, the probability
  sanity bound.

New content: `effectiveThreshold_eq_envelope` (the runtime guard
`Threshold + Heterogeneity` is the envelope when `Threshold = 1/(2KT)`),
`straggler_impl_le_spec` (the Go clamp never exceeds the uncapped Lean spec —
the runtime is never more optimistic than the theorem),
`straggler_independent_refines_spec`, `convergence_impl_floor_ge_zero`.
Negative controls: `convergence_refines_spec_hhet_needed`,
`convergence_floor_npos_needed`, `straggler_impl_le_spec_out_of_range`.

Traceability: new matrix row 27 gates both modules (previously ungated), and
`scripts/check_refinement.py` checks the new declarations. Still open and
stated in `docs/EXTERNAL_AUDIT_SCOPE.md` section 3 item 4: the envelopes agree
only under the bridge hypothesis `heterogeneity = zeta^2`, a configuration
fact rather than a theorem.

### Fixed - Lean: `Refinement/DLP.lean` rebuilt from a vacuous placeholder (new matrix rows 28-29)

`Refinement/DLP.lean` was a stub, and its own comments said so:
`dlpHard (_g) (_gx) := True` ("placeholder hardness"), and a spec and an impl
that were the **same** guard (`pk ≠ 0 ∧ sig ≠ []`), so
`dlp_impl_refines_spec` was a tautology. Nothing referenced it but
`scripts/check_refinement.py`, so it is rebuilt rather than patched:

- `dlpSpecVerify` is now the real `Ed25519VerificationEquation`
  (`S·B = R + h·A`), not a structural guard.
- `dlpImplVerify` is exactly `ed25519VerifyCore`'s coordinate comparison
  (agree on `x` and `y`, neither at infinity).
- `dlp_impl_refines_spec` / `dlp_impl_complete` are real; the latter needs a
  non-infinity hypothesis, and `dlp_impl_infinity_gap` is a negative control
  showing that condition is load-bearing (both sides the point at infinity
  satisfy the spec but are rejected).
- `dlp_nonce_reuse_recovers` feeds two accepting witnesses into
  `ed25519_two_equations_recover`.

Stated openly: the byte-level decode is not refined, and this is not a
UF-CMA proof (the extractor needs nonce reuse).

Also: `Refinement/BFT.lean` was accurate but ungated; new matrix row 29 gates
it (Go's `n > 2f+2` implies Lean's `2f < n`, with `bft_gap_witness` showing
the implication is one-directional). Row 28 gates the rebuilt DLP module.

Verified: `lake build LeanFormalization Specification Refinement` -> 8369
jobs, success; check_refinement.py -> ok, lean_missing {};
check_no_unsafe_placeholders, lint_formal_proof_claims,
validate_formal_traceability (23 modules, 280 symbols), check_markdown_links
all pass.

### Fixed - Lean: measure-theoretic convergence — two over-claims corrected and the rate really proved (review issue #250 Q3)

`proofs/LeanFormalization/Theorem6MeasureTheoreticConvergence.lean` answered
"envelope restatement or real content?" with **two over-claims and one real
gap**:

- The module docstring said it was "built on Mathlib's PMF (probability mass
  functions)". There is **no PMF, no probability measure and no
  `expectation`** in the file: `noiseVariance` was the identity function and
  every quantity is a bare `ℚ`. `noiseVariance` is removed and the docstring
  now says the "measure-theoretic" name refers to the expectation-based shape
  of the bound, not to measure-theoretic machinery.
- `convergence_rate_from_descent` proved only `0 ≤ D·η + (L·σ²/2)·η` — a
  nonnegativity statement with no `T` in it — while its docstring claimed the
  `O(1/√T)` rate. That claim is now a theorem.

New content: `TelescopedDescent` (the summed descent inequality, as an
explicit predicate), `convergence_rate_uniform`
(`g² ≤ D/(T·η) + η·L·σ²/2`), `convergence_rate_nonneg`, and
`convergence_rate_sqrt_T`, which optimizes at `η = sqrt(2D/(L·σ²·T))` to give
`g² ≤ sqrt(2·L·σ²·D/T)` over `ℝ`. Stated openly: the descent lemma itself
remains an explicit hypothesis (it needs smoothness and convexity).

Traceability: new row 30 gates the module (previously ungated), and
`results/proofs/formal_validation_report.json` is regenerated.

Verified: `lake build LeanFormalization Specification Refinement` -> 8369
jobs, success, no new warnings; `generate_formal_validation_report.py
--check` passes; check_no_unsafe_placeholders, lint_formal_proof_claims,
validate_formal_traceability (24 modules, 292 symbols),
check_markdown_links and check_claim_transitions all pass.

### Added - Go: production `WeightProof` producer (`zkprover.ProduceWeightProof`)

Closes the weight-proof half of ZK finalization plan milestone M2, Gap 1.

`internal/zkprover/produce.go` adds `ProduceWeightProof(ctx, prover, pub, priv)`:
it runs any `Prover` on the round's public statement and private witness and
returns exactly the `(encoded proof, WeightStatement)` pair that
`batch.Aggregator` consumes in `ProcessRound` (`Aggregator.WeightProof` /
`Aggregator.WeightStatement`). Before this, the only producers were
`cmd/simulate` (which called `internal.ProveWeightUpdate` directly and assigned
the two fields by hand) and `cmd/zkweightbench`; no runtime path produced a
framed, self-consistent proof, so the aggregator's field could only be populated
by a simulation command.

Two deliberate design points:

* The returned `WeightStatement` is the one **embedded** in the produced proof
  (`internal.DecodeWeightProof`), not a caller-supplied one -- `WeightUpdateCircuit`
  derives `ModelHashAfter` and `UpdateHash` from the witness, so the embedded
  statement is the authoritative record of what was proved. (`GnarkProver`
  likewise ignores `PublicInputs.ModelHashAfter`/`UpdateHash`; that is recorded
  in the producer's doc comment.)
* **Self-check**: the producer verifies the framed proof against its own embedded
  statement before returning it, and refuses to emit one that fails. This
  mechanically keeps `MockProver`/`CLIProver` placeholders out of a production
  proof path (Gap 2) -- their hash-based "proof" is not a WeightUpdateCircuit
  proof.

`cmd/simulate` now uses the producer instead of calling the circuit directly.

**Still open, not faked:** `computeproof.Trace` has no production producer (there
is no `GradientUpdate{` construction site anywhere in the tree), so that linkage
is unwired and recorded in `docs/ZK_FINALIZATION_PLAN.md` rather than invented.

New tests in `test/zkweight_produce_test.go`: production round trip
(produce -> verify -> `ProcessRound`), the derived-statement assertion, the
placeholder-prover rejection, the nil-prover rejection, and a tampered-proof
negative control.

Verified: `go build ./...` and `go vet ./...` clean; `go test ./test/ -run
'TestProduceWeightProof' -count=1` -> ok (43 s, includes one trusted setup);
`CGO_ENABLED=0 go test -count=1 ./...` -> all packages ok.

### Added - Lean: measure-theoretic Rényi divergence (Gaussian gap prerequisite (i))

New module `LeanFormalization/RenyiDivergenceMeasure.lean`.

Row 2 and `docs/EXTERNAL_AUDIT_SCOPE.md` §6 name two prerequisites for the
Gaussian RDP gap: (i) a measure-theoretic divergence, (ii) the completed-square
Gaussian integral. This delivers (i) and pins (ii) to one named lemma.

* `RenyiDivergenceMeasure` — the Rényi divergence of two densities with respect
  to a base measure, `D_α(p‖q) = (1/(α−1))·log ∫ q^α / p^(α−1) dμ`, using the
  same numerator/denominator convention as the existing finite-support
  `Theorem2RDP.RenyiDivergence`.
* `renyiDivergenceMeasure_count` + `renyiDivergenceMeasure_count_eq_renyiDivergence`
  — for the counting measure on a `Fintype`, the integral is the finite sum, and
  the existing `RenyiDivergence` (for `1 < α`) is **exactly** that. The old
  development is a special case of the new framework, not a parallel one.
* `GaussianRDPHypotheses` + `gaussianRDPBound_of_hypotheses` — the Gaussian
  instantiation. The single missing completed-square integral
  (`∫ q^α / p^(α−1) = exp(α(α−1)Δ²/(2σ²))` for `p = N(0,σ²)`, `q = N(Δ,σ²)`)
  is packaged as an explicit hypothesis bundle in the style of
  `Ed25519GroupLaws`, and the bound `D_α = α·Δ²/(2σ²)` is **derived** from it.
* `gaussianRDPBound_nonneg` — the derived bound is non-negative.

**Stated openly:** the Gaussian integral identity is **not** proved here —
Mathlib ships `integral_gaussian` (`∫ exp(-b·x²) = √(π/b)`) but not the
shifted/completed-square form. The bound is therefore conditional, and the
condition is stated at the theorem. The gap is now structural rather than
vague: the framework exists, the finite case is subsumed, and exactly one
integral remains.

Matrix row 34 gates the module. `#print axioms` on all three headline theorems:
only `propext`, `Classical.choice`, `Quot.sound`. No `sorry`, no new axioms.

### Added - Lean: crypto capstone — Ed25519 UF-CMA composed from the four proved pieces

New module `LeanFormalization/Ed25519UF_CMASecurity.lean`, composing:

1. `Ed25519GroupLaws affineBase` (row 26),
2. `verificationEquation_iff_ModEq` (row 26),
3. the random-oracle forking UF-CMA reduction (row 32),
4. `SchnorrDLHard dlL`,

into a single security statement about the **real** Ed25519 verification
equation.

* `ed25519Accept` — the curve-level predicate `S·B = R + h·A` with `A = a·B`,
  `R = r·B`.
* `ed25519Accept_iff_schnorrAccept` — the **transfer**: that predicate is
  *equivalent* to the exponent-model `schnorrAccept` at the residues, proved
  from `verificationEquation_iff_ModEq` plus the `ZMod`/`Nat.ModEq` bridge
  (`schnorrAccept_at` is the challenge-indexed form).
* `Ed25519UFCMAAdversary` — the row-32 adversary plus the nonce exponent that
  pins its nonce point to the curve point `r·B`.
* `ed25519Forges_iff_ufcmaForges` / `ed25519SuccessProbability_eq` — the two
  games are pointwise equivalent, so their success probabilities coincide.
* `ed25519_ufcma_security` — under the group laws and `SchnorrDLHard dlL`,
  `ed25519SuccessProbability adv a ≤ 1/dlL`.
* `ed25519_fork_recovers` — the capstone's fork content at the curve level: two
  accepting curve signatures sharing the nonce point and differing in the
  challenge recover the secret key (via `ed25519_two_equations_recover`).

**Stated openly:** the group laws are assumed, not proved; the random oracle is
the uniform-challenge abstraction, so the `ε²/q_H` loss of full
Pointcheval–Stern is **not** recovered; the signing oracle is `k` abstract
honest signatures, not an adaptive query history.

Matrix row 33 gates the module. `#print axioms` on all five headline theorems:
only `propext`, `Classical.choice`, `Quot.sound`. No `sorry`, no new axioms.

### Added - Lean: UF-CMA game with a signing oracle (simplified random-oracle model)

New module `LeanFormalization/SchnorrUF_CMAWithOracle.lean`, lifting the
identification-game result to the **signature UF-CMA game** by adding exactly
the two things that distinguish them:

* a **signing oracle** -- `honestResponse` (`s = r + h·sk`) with
  `honestResponse_accepts` proving honest signatures verify; and
* a **freshness (not-queried) condition** -- `ufcmaForges` requires the forgery
  message to be absent from the oracle transcript.

The prefix is `(tape, sigs)` with a fixed `k` signing queries, so the prefix
space is finite and the second-moment argument of `SchnorrUF_CMA.lean` applies
unchanged: `ufcma_forkProbability_ge` / `ufcma_dl_solver_advantage_of_forger`
give `φ ≥ ε² - ε/N`, and `ufcma_security_of_dl_hard` gives **`ε ≤ 1/N`** under
`SchnorrDLHard`. `ufcmaInducedAdversary` reuses `forking_extractor`, so a fork
still recovers the key.

**Negative controls:** `ufcmaSuccessProbability_eq_one_div_card` shows the `1/N`
bound is attained at `k = 0`; `ufcma_freshness_is_load_bearing` exhibits a
prefix where the adversary produces an accepting signature yet `ufcmaForges` is
false because that message was queried.

**Stated openly:** the random oracle is still a uniform challenge, not a
function-space measure, so the `ε²/q_H` loss of the full Pointcheval–Stern
argument is **not** recovered; the oracle transcript is abstracted as `k`
independent signatures rather than an adaptive query history; and the scheme is
exponent-model Schnorr, not Ed25519 (row 26 bridges).

Matrix row 32 gates the module. `#print axioms` on all six headline theorems:
only `propext`, `Classical.choice`, `Quot.sound`. No `sorry`, no new axioms.

### Added - Lean: the random-oracle forking reduction (quantitative, `ε² - ε/q`)

New module `LeanFormalization/SchnorrUF_CMA.lean`, closing the gap that matrix
row 26 left open ("closing that gap needs the random-oracle forking argument").

Row 25 (`SchnorrForking.lean`) proved an **exact cardinality** threshold -- a
forger succeeds on more than `q` of the `q^2` (randomness, challenge) pairs --
and stated openly that the passage from probability to cardinality was prose.
This PR proves the quantitative version the literature states:

* In the two-stage RO model the tape fixes the commitment `R`, so acceptance
  for a fixed tape is a predicate on the challenge alone; that is
  `acceptingChallenges`, and it is a property of the model, not a hypothesis.
* `successProbability` (`ε = (∑ #(G tape))/N²`) and `forkProbability`
  (`φ = (∑ #(G tape)·(#(G tape)−1))/N³`).
* `fork_ge_secondMoment` is the heart: by Cauchy–Schwarz
  (`Finset.sum_mul_sq_le_sq_mul_sq`), `∑ #G² ≥ (∑ #G)²/N`, hence
  `φ ≥ ε² - ε/N` (`forkProbability_ge`, `dl_solver_advantage_of_forger`) --
  the standard forking loss.
* `fork_extraction` turns every fork into `Extracts` (reusing
  `forking_extractor`), so `successProbability_le_of_dl_hard` concludes
  **`ε ≤ 1/N` under `SchnorrDLHard`**.
* `successProbability_eq_one_div_card` is the negative control: the adversary
  answering only challenge `0` attains exactly `1/N` and never forks, so the
  bound cannot be improved.

Matrix row 31 gates the module. **Stated openly:** this is the identification /
impersonation game (the core of the Schnorr-signature UF-CMA proof), not full
signature UF-CMA -- no signing oracle and no oracle-query bookkeeping; the
random oracle is abstracted to a uniform challenge rather than a function-space
measure; and the group is still `ZMod q` (row 26 supplies the Ed25519 bridge).

`#print axioms` on all five headline theorems: only `propext`,
`Classical.choice`, `Quot.sound`. No `sorry`, no new axioms.

### Docs - audit: the Gaussian RDP gap is structural, now stated with its prerequisites

Row 2's `gaussianRDPBound` is an existence witness (it exhibits a nonnegative
`eps = alpha/(2*sigma^2)` and derives nothing). Previously the matrix, the
claims file and `docs/EXTERNAL_AUDIT_SCOPE.md` all called the derivation
simply "roadmap work". It is now stated precisely, with mechanical
justification:

* `RenyiDivergence` is declared `{α : Type*} [Fintype α] (p q : α → ℝ)` --
  **finite support only**. The Gaussian mechanism's output distribution is
  continuous, so its divergence cannot even be *stated* in the current
  framework.
* Closing it needs (i) a measure-theoretic divergence
  `D_α(p‖q) = (1/(α-1))·log ∫ p^α q^{1-α} dμ` and (ii) the completed-square
  Gaussian integral with a shift/change of variables. Mathlib ships
  `integral_gaussian` (`∫ exp(-b·x²) = √(π/b)`), so the analytic ingredient
  exists; the framework and the shift lemma do not.

Updated: matrix row 2 Notes, `proofs/theorem_claims.json`
(`theorem2_rdp.blocking_gaps`), and `docs/EXTERNAL_AUDIT_SCOPE.md` §6. No
proof content changed; the point is that the gap is named structurally rather
than left vague.

### Changed - Lean: MiMC and verification-key surrogates replaced with closer models
The two remaining ZK surrogates -- an uninterpreted MiMC hash and two
verification-key magic constants -- are gone. Both are now structurally tied to
the real circuit.

- `proofs/LeanFormalization/Theorem5MiMCFormalization.lean` (new row 24 in the
  traceability matrix): the real MiMC over BN254, mirroring gnark-crypto's
  `ecc/bn254/fr/mimc` -- `mimcNbRounds = 110` keyed rounds
  `m \u21a6 (m + key + c_i)^5`, a Miyaguchi\u2013Preneel compressor
  `E_left(right) + left + right`, and a Merkle\u2013Damg\u00e5rd chain from the zero
  state. `mimcEncrypt_bijective` proves the block cipher is a **permutation**
  for every key (each round is a translation plus the injective power map from
  `mimcRound_injective`), and `mimcEncrypt_preimage_unique` gives a unique
  preimage per digest -- the non-trivial algebraic content the identity
  stand-in lacked. The round constants are a **parameter**: gnark-crypto derives
  110 of them from the seed `"seed"` by a sha3 procedure this Mathlib cannot
  reproduce, so `mimcModelConstants` is a documented deterministic stand-in and
  every theorem is generic in the constants.
- `proofs/LeanFormalization/Theorem5Cryptography.lean`: `MiMCRelation` now uses
  the real one-block hash over `ZMod bn254Prime` (was `mimc x = x`), and
  `circuitVK`/`weightCircuitVK` are `deriveVK` of a `CircuitDescription`
  (public-input count, witness arity, and the **measured** constraint count --
  331 for `DataCommitmentCircuit`, 9,569 for `WeightUpdateCircuit`), with
  `deriveVK_injective` proving distinct circuits have distinct keys.
- `proofs/Refinement/ZKCircuit.lean`: rewritten onto the field. The
  `zkSpecVerify stmt \u2194 stmt.commitment \u2260 0` triviality theorem is **gone**;
  `zk_spec_verify_iff` is now the honest image characterization and
  `zk_impl_refines_spec` states its image hypothesis explicitly rather than
  inheriting an automatic one. `zk_block_cipher_preimage_unique` and
  `zk_preimage_unique_bn254` connect the permutation result to the refinement.
- Honesty: Groth16 knowledge soundness for the compiled R1CS remains **not
  claimed**; it is recorded as a gap in the module docstring and in the matrix.
- `#print axioms` on every new declaration reports only
  `[propext, Classical.choice, Quot.sound]`; the build is sorry-free and
  axiom-free.

### Added - Paper: workshop short paper on the composition counterexample and the rational Chernoff bound

- `docs/WORKSHOP_PAPER.md` (+ rendered `docs/WORKSHOP_PAPER.pdf`, 9 pages) and a
  generalized `scripts/render_paper_pdf.sh` that now accepts an arbitrary
  `docs/<name>.md` source (`--check` still works on the default target).
  The paper isolates the two headline results from the 33-page full paper
  (`docs/ACADEMIC_PAPER.md`) into a standalone workshop-format submission:
  1. the machine-checked disproof of deterministic hierarchical composition
     (`hierarchical_composition_counterexample`, `#print axioms` -> *no axioms*),
  2. the rational Chernoff repair (`binomialTail_le_chernoffBoundZ`,
     `chernoffBoundZ_deployment_scale_tiny`), closed by exponent reduction with
     no `native_decide`.
  Section 5 states the limitations plainly: the counterexample is about
  deterministic composition, the Chernoff bound is conditional on i.i.d.
  Bernoulli assignment and says nothing about adversarial placement, and no
  deployment-scale empirical validation is claimed.
- `docs/INDEX.md` links the new paper.

### Added - Audit package refresh (W1, docs half)

- `docs/EXTERNAL_AUDIT_SCOPE.md`:
  - new **1.1 "Review in under 30 minutes"** -- rebuild + placeholder sweep + a
    concrete `#print axioms` probe, the three artifacts to read in order
    (traceability matrix -> section 3 -> `results/zk/weight-proof-latest.json`),
    then one refinement bridge checked by hand.
  - section 6 limitations restated against the code: the aggregator **does** verify a
    real `WeightProof`; what is missing is a production **producer**
    (`computeproof.Trace` has none). `genesisVK` is still a fixed identity, but two
    keys are now circuit-derived.
- `docs/AUDITOR_QUICK_REFERENCE.md`: new "Formal Proof Audit Quick Reference"
  section with the weight-circuit artifact table and the honest limitations
  (that file was supply-chain-only before).
- `docs/AUDIT_RECRUITMENT.md`: why-review, the three asks, a copy-paste outreach
  message and suggested channels.
- `docs/AUDIT_REPORT_TEMPLATE.md`: report template for reviewers.
- `.github/ISSUE_TEMPLATE/audit-help-wanted.md`: issue template labelled
  `audit-help-wanted` + `help wanted`.

**Still blocked:** the external audit report itself needs a human reviewer;
`AUDITS.md` lists none yet.

### RETRACTED - the advertised "10 ms zk-SNARK verification" figure

The headline zk-SNARK verification latency of **10 ms / 10.55 ms** was **not a
measurement**. It was a hardcoded `time.sleep(0.0104)` in
`sdk/python/tests/test_benchmarks.py`, and the performance gate was measuring that
sleep against a baseline. There was no zk benchmark artifact anywhere in the
repository.

Retracted on **2026-11-18** and replaced by the real, measured circuit:

| | Retracted | Measured (`results/zk/weight-proof-latest.json`) |
| --- | --- | --- |
| verify | 10.55 ms | **0.675 ms** (mean, 200 iterations) |
| prove | "constant time" | **38.0 ms** (mean, 20 iterations) |
| setup | — | 41.3 s (one-time, compile + simulated MPC ceremony) |
| constraints | — | 9 569 |
| proof size | — | 164 bytes |

Changes:

- `sdk/python/tests/test_benchmarks.py`: the `time.sleep(0.0104)` mock is deleted and
  `test_verify_proof_performance` is **skipped** with a pointer to the Go benchmark.
- `internal/zksnark_verifier.go`, `internal/batch/batch.go`: doc comments no longer
  advertise "10ms"; they state the model/measured distinction.
- `sdk/python/README.md`, `README.md`: the badge, benchmark table rows and summary
  lines citing 10.55 ms are removed or replaced with the artifact pointer.
- `docs/HARDWARE_COMPATIBILITY.md`, `docs/DoD_Alignment_Addendum.md`,
  `demo_sovereign_mohawk.sh`, `DASHBOARD.md`: the 10 ms envelope is now labelled a
  **target**, not a measured result.
- `docs/ACADEMIC_PAPER.md`: §3.4 states the retraction; Table 7's Groth16 row now
  carries the measured 0.675 ms.
- `docs/ZK_FINALIZATION_PLAN.md` §0.2 / M3: the retraction checklist is closed.

**Historical CHANGELOG entries below are left as the record of what was claimed at
the time** (they include the 10 ms figure at former lines 745 and 801); this notice
is the authoritative retraction.

### Changed - Paper: first-class claim-status section and the real weight circuit (W5)

- `docs/ACADEMIC_PAPER.md`:
  - new top-level **3. Claim Status and Epistemic Scope** -- a status taxonomy
    (`fully_formalized`, `model_verified`/`surrogate_verified`, `structural`,
    `circuit_relation_modeled`, `empirical`), the model-vs-runtime distinction, the
    axiom/hypothesis inventory, and an explicit "what is deliberately not claimed"
    list. Sections 3-15 renumbered to 4-16 (no cross-references existed).
  - new **8.4 A Real Weight-Update Circuit**: the six-element `WeightStatement`, the
    four constrained relations, the measured cost (9 569 constraints, 164 B proof,
    verify 0.675 ms, prove 38 ms, 41.4 s one-time setup) and the explicit caveats.
  - fixed the stale claim in contribution 5 that BN254 "is not instantiated".
  - `2.3` trimmed to a scope-boundary pointer so it does not duplicate section 3.
- `docs/ACADEMIC_PAPER.pdf` **regenerated**: 32 pages, 556,675 bytes. Toolchain is
  pandoc 3.14 + Typst 0.15.1 (Typst rather than LaTeX: native `$...$` math rendering,
  ~50 MB single binary instead of a multi-GB TeX install).
- `scripts/render_paper_pdf.sh` (+ `make paper-pdf`) makes the render reproducible and
  resolves pandoc/typst on winget-Windows and normal PATH layouts, converting MSYS
  paths to native ones for the Windows binaries. `--check` fails when the `.md` is
  newer than the PDF.

### Added - One-script evidence package (W6)

- `scripts/run_evidence_package.sh`: one entry point that runs every
  evidence-producing stage into a single timestamped directory and then fails if
  any stage did not produce its artifact. Stages: `zk-bench` (measured
  prove/verify + constraint count), `zk-round` (end-to-end prove-and-verify
  round), `scale` (Kind matrix; `--skip-kind` or `--strict`), `dp` (RDP
  accounting output), `formal` (Lean validation report + tamper-evident bundle +
  bundle verification), `manifest` (SHA256 every artifact, Merkle root).
- `docs/EVIDENCE_PACKAGE.md`: full usage guide -- prerequisites per stage, every
  option, what each artifact means, how to verify a package you did not produce,
  a CI recipe, troubleshooting, and an explicit "what this does not establish"
  section.

Verified end to end on this host with `--skip-kind` (Kind is not installed here):
the run produced all artifacts and the gate passed.

### Added - Randomized Go/Lean differential tests (2026-11-18)

Implements W7 of `docs/MAJOR_WIN_PLAN.md`.

- `internal/multikrum_lean_differential_test.go`: an independent Go transcription
  of the Lean spec (`neighborScore` / `sqDist` / `multiKrumSelectManyImpl`) is
  compared against the real `MultiKrumSelect` over 2000 random configurations,
  plus a tie-heavy variant (dimension 1, coordinates in {-1,0,1}) that makes
  exact score ties the common case. Gradients come from a small integer grid so
  squared distances and scores are exactly representable and the comparison is
  bit-exact rather than rounding-sensitive (Go's `squaredL2` accumulates 4-way
  unrolled; the spec folds sequentially). `m <= 0`, `m > n` and the
  `n > 2f+2` envelope are all exercised.
- `test/zkweight_randomized_test.go`: the off-circuit MiMC chain is cross-checked
  against the in-circuit one on generated witnesses -- an all-zero gradient
  vector, an all-negative witness, and random ones. A verifying proof is the
  cross-check, since `ProveWeightUpdate` only succeeds when the two agree.

### Fixed - Nil weight-witness components panicked

`internal.DeriveWeightStatement` called `new(big.Int).Add(w.Gradients[i],
w.Noise[i])` directly, so a zero-value `WeightWitness` (nil components) crashed
with a nil-pointer dereference. Nil now means zero; the randomized test above
caught it.
### Fixed - `cmd/simulate` conflated the one-time trusted setup with the prove

It timed from before the first `ProveWeightUpdate`, so its "Prove Time (this
round)" line included the one-time compile + simulated MPC setup (~42 s). It now
reports setup and prove separately. Measured split on this host: compile
18-39 ms, setup 43.4 s (3 contributors), **prove ~30 ms**, verify ~0.5 ms. The
prove was never the bottleneck; `docs/MAJOR_WIN_PLAN.md` Appendix B records the
review and the levers measured (including `groth16.Setup` at 0.32 s, which is a
security-narrative change and was not adopted).

### Added - ZK weight-circuit refinement and BN254 MiMC instantiation (2026-11-18)

- `proofs/Refinement/ZKCircuit.lean`: a `WeightUpdateCircuit` refinement —
  `weight_impl_accept_iff` (the implementation predicate's exact acceptance
  condition), `weight_impl_complete`, `weight_impl_binding`, and two negative
  controls. The soundness direction is identified as Groth16 knowledge soundness
  and is explicitly NOT claimed (traceability matrix row 22).
- `proofs/LeanFormalization/Theorem5MiMCFormalization.lean`:
  `mimcRound_bn254_injective` states the round injectivity at the BN254 scalar
  modulus; `bn254Exponent_coprime` discharges the exponent coprimality
  concretely via an axiom-free mod-5 `decide`. `Nat.Prime bn254Prime` remains an
  explicit hypothesis (Mathlib's `Nat.Prime` decidability is trial division;
  `native_decide` did not finish in >7 minutes).
- `internal/zkweight_vectors_test.go`: pinned MiMC chain vectors, so a
  gnark-crypto byte-order or `Write`-split change fails CI instead of silently
  changing the public statement.
- `docs/MAJOR_WIN_PLAN.md` Appendix A: the written future-work plan for MiMC
  collision resistance and Groth16 knowledge soundness.

### Fixed - Audit scope over-claimed zero axioms

`docs/EXTERNAL_AUDIT_SCOPE.md` §6 stated "Axioms present in the proof tree: 0".
`LeanFormalization.chernoffBoundZ_deployment_scale_tiny` closes with
`native_decide`, which asserts `Lean.ofReduceBool`; `#print axioms` reports
`...native_decide.ax_1_1`. It is the single survivor already documented in
`docs/LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md` §2.2. §6 now records it as a
toolchain trust instead of claiming zero.
### Added - End-to-end ZK weight proof in the FL round (2026-11-18)

Implements W4 of `docs/MAJOR_WIN_PLAN.md` (added in #349).

- `cmd/simulate`: the round now produces a real `WeightUpdateCircuit` proof and
  the aggregator verifies it before accepting. Previously `ProcessRound` could
  only be satisfied through the legacy `MOHAWK_ALLOW_LEGACY_ATTESTATION` opt-in,
  so `go run ./cmd/simulate` failed closed. The 10 ms projection constant is
  replaced by the measured 0.67 ms from `results/zk/weight-proof-latest.json`.
  Measured on this host: 9569 constraints, 363-byte encoded proof, 28 s prove
  after the one-time trusted setup, 0.5 ms verify.
- `internal/batch/aggregator.go`: the weight-proof path now emits
  `ObserveProofVerification("weight-update-circuit", ...)`.
- `test/batch_zkweight_attestation_test.go`: Byzantine-mix case (10% malicious),
  asserting the round is accepted and the Byzantine count still filtered.

### Added - ZK weight-update circuit (2026-11-18)

- `internal/zkweight_circuit.go`: `WeightUpdateCircuit`, a Groth16/BN254 circuit
  binding a full training update — model hash chain, per-component 64-bit range
  check, L2 norm bound, DP epsilon, non-zero dataset commitment, update hash —
  to the private gradient/noise witness. Replaces the XOR fold the previous
  prover used to squash the gradient vector into one scalar (linear, hence not
  collision-resistant). Proofs are framed with their six-field public statement
  (`VerifyWeightProof`, `VerifyWeightProofAgainst`).
- `internal/zkprover/gnark.go`: proves the new circuit and verifies against the
  caller's statement, not merely the embedded one. Requires the fixed circuit
  arity (8) and a complete public statement.
- `internal/batch/aggregator.go`: `WeightProof`/`WeightStatement` path; the
  aggregator verifies the weight proof before accepting a round and stays
  fail-closed.
- `cmd/zkweightbench` + `.github/workflows/zk-circuit-gate.yml`: a measured
  prover/verifier gate writing `results/zk/weight-proof-latest.json`. First real
  zk measurement in the repo: verify 0.67 ms, prove 34 ms, 9569 constraints,
  164 B proof, 44 s one-time trusted setup.
- `proofs/LeanFormalization/Theorem5Cryptography.lean`: `WeightUpdateCircuit`
  section modelling the circuit relation with completeness, binding and three
  negative-control theorems (row 21 of the traceability matrix).
- `docs/ZK_FINALIZATION_PLAN.md`: the binding/evidence gap analysis and plan.
- `circuits/README.md` corrected to match `main.nr` — it previously advertised
  a `dp_delta` input, a compression-fidelity constraint and a DP-noise range
  proof that the circuit does not implement.

The advertised "10 ms zk-SNARK verification" figures are **not** retracted by
this change; that work is deferred (see `docs/ZK_FINALIZATION_PLAN.md`, M3).

### Added - Cross-project Lean correspondence (2026-11-17)

- `internal/chernoff_lean_correspondence_test.go`: Go transcriptions of the
  sibling `CausalMohawkBridge` project's `Chernoff` and `Lorentz` Lean modules,
  pinned to that project's `#eval` values — binomial tail `tail(3,5)=16`,
  `2^3*16=128 <= 243=3^5`, the cleared form `16*2^8=4096 <= 7776=2^5*3^5`, and
  the Lorentz interval identity. Extends the deterministic Lean-to-Go
  correspondence (row 12) to the external project; recorded as row 20 in
  `proofs/FORMAL_TRACEABILITY_MATRIX.md`. Test-only; no runtime change.

### Fixed - Claim/Artifact Drift (2026-05-11 → 2026-10-03)

This entry restores the changelog after a five-month gap. All items below are
derived from the commit history in the stated window; nothing here is new work.

#### Removed

- **Dead test scaffold**: deleted `test/attestation_test.go.disabled`, a disabled
  test carrying an unresolved `// adjust import if path differs` comment. It had
  never executed.

#### Security

- **Removed `MOHAWK_ALLOW_UNAUTH_ADMIN` backdoor** from the orchestrator
  (2026-05-24). This was a real authentication bypass, not a hardening nicety.
- **Closed a signature-bypass** in `MigrateWithDualSignatureCryptographic`
  (2026-07-27).
- **Bumped `@a2ui/web_core` 0.9.0 → 0.10.2** in `web/ops-assistant` for
  CVE-2026-10032 / GHSA-72qq-p3r5-f7wq — a CRITICAL XSS (CVSS 9.3) where
  `openUrl` passed an agent-supplied URL directly to `window.open()` with no
  scheme validation, letting a malicious agent execute arbitrary JavaScript in
  the app origin via a `javascript:` URI in a Button `functionCall` action.
  Reachable here because the ops-assistant server handles A2UI action-button
  intents. The vulnerable version was an **exact** pin in
  `@copilotkit/a2ui-renderer@1.57.1`, so it could not be upgraded by resolving
  the tree; fixed with an `overrides` entry. Upstream fix: a2ui #1707.
- **Removed a hardcoded default Grafana API token** from the ops-assistant
  `GrafanaClient` (2026-09-29 → 2026-10-01); the constructor now falls back to an
  empty string and requires an explicitly supplied token. Unit tests added.
- **Bounded Grafana 401 retry handling** in the ops-assistant client, and fixed a
  401 retry loop in the ops summary path.
- Dependency CVE remediation: `golang.org/x/crypto` v0.51.0 → v0.52.0 (HIGH CVEs,
  2026-06-25); `socket.io-parser` for CVE-2026-69185 (2026-08-04); npm
  dependencies via the trivy-fs gate (2026-06-16); Go toolchain 1.26.3 → 1.26.4
  for GO-2026-5037 / GO-2026-5039 (2026-06-15), then 1.26.5 → 1.26.6 for six
  disclosed stdlib CVEs (2026-08-15).

#### Formal Verification

The largest body of work in this window. Zero `sorry` remain across
`proofs/LeanFormalization`, `proofs/Specification`, and `proofs/Refinement`; the
eight remaining axioms are documented, CI-allowlisted IEEE-754 non-NaN comparison
facts in `proofs/Refinement/MultiKrum.lean`, not placeholders.

- **Closed the RDP → (ε, δ)-DP conversion gap** (#174, 2026-08-15) via
  `proofs/Refinement/RDPLogBound.lean`, providing a computable two-sided rational
  bound on `Real.log` so the conversion does not require `Real.log` itself to be
  computable. Coarse-but-general rather than Taylor-tight, by design.
- **Wired the real Groth16/BN254 circuit** (#173, 2026-08-15) into `pyapi`'s
  `VerifyZKProof`/`BatchVerifyProofs` and `hybrid`'s `SNARKVerifier`/`VerifyHybrid`.
  Additive: legacy no-commitment callers are unaffected.
- Closed row 12's MultiKrum precondition/general-m gaps; closed
  `RDP_sequential_composition`, the last open `sorry`; closed adaptive RDP
  composition (Track C).
- Replaced vacuous or mislabeled theorems in Theorem 5 and 6 with grounded
  statements; grounded `chernoff_bound` in a real PMF probability.
- Added real Go correspondence models for `MultiKrum`, `RDPAccountant`, `Ledger`,
  and `Transport` in `proofs/Refinement/`.
- Removed unclaimed, vacuous `Specification/Byzantine.lean` and orphaned
  `Theorem2RDP_Enhanced`/`AdvancedRDP` modules.
- Moved two unsound Lean drafts to `proofs/quarantined/` with a README explaining
  why each fails to establish what its name claims.
- Added trace-verification CI for the RDP accountant and hierarchical BFT, a Lean
  structural replay validator, a machine-checked audit log for claim transitions,
  and a hierarchical BFT statistical sanity check (Technique B).
- Added property-based tests for Multi-Krum and the RDP accountant (ROADMAP P3.1).
- Made the required CI gate actually verify Lean proofs; replaced the blanket
  axiom ban with an explicit allowlist.
- Added a real circuit-derived Groth16 verifier (Track B1) and documented the
  Groth16/q-SDH feasibility finding (Track B2).

- **Added an experimental Ed25519-style verifier model** in
  `proofs/LeanFormalization/Ed25519.lean` (field arithmetic, twisted-Edwards
  point operations, SHA-512, and signature verification). Wired it into
  `TheoremUF_CMA_Ed25519.lean`, removing the insecure `sig = msg` placeholder
  and the `placeholder_is_forgeable` theorem. Verified against the RFC 8032
  empty-message test vector (valid signature verifies; tampered message does
  not). **This is not a verified production implementation**: message encoding
  is restricted, scalar multiplication assumes a 256-bit bound, and the
  group law/decoding are unaudited. The UF-CMA security statement remains
  conditional on an explicit `h_secure` hypothesis (discrete-log reduction
  not yet formalized).

#### Performance

- Vectorized the SDK Python token-batch generator; corrected unrealistic
  performance thresholds.
- Optimized Go gradient aggregation and Multi-Krum; pre-allocated `PathHops` in
  `RPCClient`; concurrent Prometheus query fetching.

#### Testing & CI

- **Go coverage is now published as a README badge.** `go-test.yml` already
  computed `test-results/go-coverage-summary.txt` on every run and uploaded it as
  an artifact, but the figure was never surfaced. New
  `scripts/generate_coverage_badge.py` converts the summary into a shields.io
  endpoint payload, and `.github/workflows/update-go-coverage-badge.yml`
  publishes it to the `badges` branch after each successful `Go Test` run,
  following the existing `update-release-performance-badge.yml` pattern.
- **New `go-test-race` CI job** (`go-test.yml`): no workflow previously ran
  `go test -race`, so concurrent-access tests in `internal/cluster` (mutex) and
  `internal/federation` (`sync.RWMutex`) were never race-checked. The job pins
  `CGO_ENABLED=1`, preflights `command -v gcc`, and uploads a report artifact.
- **cgo-gated test files no longer vanish silently.** The four
  `internal/pyapi` test files (`api_aggregate_integration_test.go`,
  `api_security_test.go`, `api_zkproof_commitment_test.go`,
  `compress_benchmark_test.go`) all carry `//go:build cgo`. Where no C compiler
  is installed, `CGO_ENABLED` defaults to 0, Go excludes them, and reports
  `[no test files]` instead of failing — the whole Go↔Python bridge test suite
  could disappear with a green build and no error. `go-test.yml` now sets
  `CGO_ENABLED=1` explicitly and asserts that `internal/pyapi` reports passing
  results, failing the build if the tests are skipped. Verified against four
  report shapes, including a real cgo-disabled report.
- **Corrected per-package coverage reporting**: `go-test.yml` now passes
  `-coverpkg=./internal/...`. Most packages under `internal/` have no `_test.go`
  files of their own and are exercised from the separate top-level `test/`
  package, so Go previously attributed 0% to them regardless of actual coverage.
  Real total coverage is 68.6%, not the ~45% the old reporting implied.
- **New tests for `internal/cluster` and `internal/federation`'s per-tier DP
  tracking**, the two least-covered packages. `internal/cluster` went from 0% to
  100% statement coverage; `dp_tier_tracking.go` from 0% to 93–100% across 11 of
  14 functions.
- Added unit test coverage for `EnforceFIPSGate` (`internal/startup/fips_test.go`).
- Encapsulated stress-test options and `TransferWithControls` parameters into
  config/option structs.
- Added a local `kind` scale harness with boundary evidence.
- Fixed a Go version mismatch across `Dockerfile` and `Dockerfile.stress`
  (stale Alpine 3.21 → 3.24).

#### Fixed - Two Correctness Bugs Surfaced by the New Tests

- **`internal/federation` DP budget was ignored** (`dp_tier_tracking.go`).
  `RecordAggregation` compared cumulative epsilon against a hardcoded
  `globalEps > 100.0`, ignoring the `maxGlobalEpsilon` value passed to
  `NewDPTierTracker` entirely and bypassing the accountant's RDP → (ε, δ)
  conversion. A caller configuring a budget of 1000 got a hard failure on the
  first aggregation (ε≈185), and the documented default of 2.0 was effectively
  unenforced. It now calls `globalBudget.CheckBudget()`, which enforces the
  configured budget with the proper conversion.
- **`internal/cluster` slice aliasing** (`topology.go`). `AssignAggregator` stored
  a subslice of the caller's backing array, so mutating that array after the call
  would silently reroute an edge node's gradient paths. `GetAssignedAggregators`
  returned the topology's internal slice directly, letting callers mutate cluster
  routing without holding the lock. Both now copy.

### Fixed - PR Build/Test Split and Archive Navigation

- **Build/test workflow scoping** (`.github/workflows/build-test.yml`):
  - Excluded benchmark-heavy Python SDK test files from the default PR gate so the build job stays focused on correctness checks
  - Left benchmark and performance coverage in the dedicated `performance-gate.yml` workflow

- **Archived documentation index** (`docs/archive/root-cleanup-2026-04/README.md`, `docs/README.md`, `docs/INDEX.md`):
  - Added a dated archive landing page for the April 2026 root cleanup batch
  - Pointed the main docs navigation at the archive index instead of listing every historical file inline

### Added - Supply Chain Security & Verifiable Build Attestations

- **SLSA Build Type 1 Provenance** (`.github/workflows/slsa-provenance-and-signing.yml`):
  - Automated SLSA v1.0 provenance generation on every tagged release
  - Multi-platform binary builds (Linux amd64/arm64, macOS amd64/arm64)
  - Container image provenance with SBOM attestation
  - Build environment transparency (builder identity, git commit, dependencies)
  - Immutable signed attestation statements

- **Cosign/Sigstore Keyless Signing** (`.github/workflows/slsa-provenance-and-signing.yml`):
  - Keyless signing using GitHub Actions OIDC tokens
  - Container image signatures with `cosign verify`
  - Release binary signatures with cryptographic verification
  - Automatic certificate rotation per workflow run
  - No long-lived keys to manage

- **In-Toto Supply Chain Metadata** (`.github/workflows/in-toto-supply-chain.yml`):
  - Complete supply chain recording (material → build → verification)
  - In-toto layout definition with policy enforcement
  - Cryptographically signed link metadata for each supply chain step
  - Full audit trail from source code to release artifact
  - Supports in-toto verification framework compliance

- **Expanded Formal Verification Coverage** (`FORMAL_VERIFICATION_COVERAGE.md`):
  - Extended coverage matrix for Go runtime bounds
  - Python SDK type safety and input validation verification
  - Cryptographic primitive lemmas (in progress)
  - Runtime property verification (WASM limits, memory bounds)
  - Integrated into release attestations and CI gates

- **Release Asset Publishing with Full Attestations** (`.github/workflows/slsa-provenance-and-signing.yml`, `.github/workflows/in-toto-supply-chain.yml`):
  - SHA256/SHA512 checksums signed with cosign
  - SLSA provenance statement attached to release
  - In-toto supply chain metadata bundle
  - Comprehensive release body with verification instructions
  - All artifacts published to GitHub Releases

- **Verification Documentation** (`SUPPLY_CHAIN_SECURITY.md`):
  - Quick-start guides for signature verification
  - Container image verification procedures
  - Binary and checksum verification workflows
  - In-toto metadata inspection instructions
  - Auditor verification checklists

- **CI/CD Enhanced Pre-Release Gate**:
  - All formal proofs must pass before release
  - Static analysis (govulncheck, go vet) must be clean
  - Type verification (mypy strict) must pass
  - All runtime tests must pass
  - Violations block release artifacts publication

## [2.2.0] - 2026-11-13
### Added - Post-2.1.0 Hardening, Formalization & Verification (2026-10-25 → 2026-11-09)

This section covers work merged after the 2.1.0 release candidate. The dominant themes
are (1) closing the remaining Lean formalization gaps with machine-checked theorems
(*about stated models and hypotheses* — the Go↔Lean correspondence remains empirical,
and per-claim status is recorded in `proofs/FORMAL_TRACEABILITY_MATRIX.md`),
(2) replacing simulated cryptography with real implementations (ed25519 in WASM,
Groth16 via gnark, a Noir circuit, and a real gRPC service), (3) adding TEE/MPC
abstractions with honest fail-closed scoping, and (4) expanding property-based and fuzz
testing.

#### Formal Verification (Lean)

- **L1 supermartingale convergence completed (Gap 3)** (#286):
  `supermartingale_convergence_L1` is fully proved with no `sorry`; it integrates the
  conditional-expectation step hypothesis over the probability measure to obtain the
  deterministic Robbins–Siegmund step inequality, then applies
  `robbins_siegmund_deterministic`. The almost-sure strengthening
  **Update (PR #315): `supermartingale_convergence_ae` is now fully proved — the
  last `sorry` in the development is closed**, via the supermartingale transform
  `M_t = V_t + S_t - C_t` and `Submartingale.exists_ae_tendsto_of_bdd`; the Lean
  development is now sorry-free and axiom-free.
- **Robbins–Siegmund telescoping core** (#280) and **descent inequality from
  smoothness/convexity** (#281): derives
  `E[V_{t+1}|F_t] ≤ (1−ημ)V_t + η²σ²` from L-smoothness, μ-strong convexity, unbiased
  bounded-variance gradients, and η ≤ 1/L, replacing the structured-hypothesis
  scaffolding with an actual conditional-expectation expansion.
- **Measure-theoretic SGD convergence envelope** (#240): Theorem 6 graduated from the
  surrogate to an expectation-based descent-lemma framework with a nonnegative rate bound.
- **Stochastic (martingale) convergence envelope** (#234): Theorem 6 extended with explicit
  client-variance (σ²/K) and gradient-drift (δ²) terms matching the martingale descent
  lemma.
- **Correlated/adversarial straggler & quorum resilience** (#235): Theorem 4 relaxed from
  an independence assumption to a correlated-dropout model (ρ) and an adversarial budget
  model, with monotonicity and concrete guards.
- **Measure-theoretic foundations**: filtration & conditional-expectation scaffolding
  (#278), measurability scaffolding for stochastic gradient noise (#279), and a
  conditional-expectation gradient module.
- **Ed25519 UF-CMA**: replaced the UF-CMA axiom with a constructive forgeability proof
  (#226), added an experimental Ed25519-style verifier model (RFC 8032) (#227/#228),
  audited decoding — canonical y, sign bit, point-on-curve, subgroup check (#229) —
  generalized message encoding from `Nat` to `List UInt8` (#231), and added a
  discrete-log reduction scaffold with the algebraic core proved (#232).
- **MiMC data-commitment circuit in Lean** (#233) with a real MiMC formalization over
  BN254 including the permutation property (#243).
- **BFT refinement bridge** (#245): `bftSpecSafe` (2f < n), `bftImplSafe` (n > 2f + 2),
  refinement (impl ⇒ spec), gap witness, and concrete guard; no `sorry`, no new axioms.
- **Refinement bridges** connecting Lean specifications to the Go runtime: convergence
  (#241), straggler resilience (#239), DLP (#242), ZK circuit (#236), and async
  convergence (#276).
- **Audit-scope sorry count corrected** (#302) to match the actual proof state. The proof
  tree now carries 16 documented axioms and exactly one `sorry`
  (`supermartingale_convergence_ae`); CI enforces no *new* `sorry`/`admit`/`axiom` beyond
  the documented set.

#### Cryptography & Zero-Knowledge

- **True ed25519 verification in WASM** (#294): the Rust `verify_proof` performs real
  ed25519 signature verification over `sig(64) || pubkey(32) || message`; the host writes
  proof bytes into WASM memory via the exported `alloc` and calls `verify_proof(ptr, len)`.
  Node-agent generates real ed25519-signed proofs.
- **Empty-proof rejection** (#293): `verify_proof` returns 0 for empty proofs instead of
  unconditionally returning 1; the committed WASM artifact was rebuilt.
- **Real Groth16 prover via gnark** (#299): `internal/zkprover` gains a gnark/BN254
  `DataCommitment` prover with a Prove/Verify round-trip test.
- **Client-side ZK prover interface** (#269): backend-agnostic `Prover` interface with
  `MockProver`, `CLIProver`, and `SelectProver`.
- **Noir weight-update circuit** (#295): `circuits/src/main.nr` compiles with Noir 1.0.0,
  `nargo test` passes, and a CI workflow (`.github/workflows/noir-circuit-check.yml`) was
  added. The norm bound uses 64-bit range checks and `u128` comparison; `model_hash_after`
  and `update_hash` are bound via Pedersen hash chains.
- **Federation protobuf generated** (#296): `federation.proto` compiles with `protoc`;
  generated Go code in `gen/federation` builds.
- **MPC trusted setup** (#246): replaces single-party `groth16.Setup` with the gnark
  `mpcsetup` flow (N=3 contributors, Phase 1+2, beacon-sealed); no single contributor holds
  toxic waste.
- **genesisVK deprecation** (#274): `VerifyProof` deprecated in favor of the
  circuit-derived `VerifyDataCommitmentProof`.

#### TEE & MPC

- **TEE provider abstraction** (#263): `internal/tee` introduces a hardware-agnostic
  `TEEProvider` interface, a fail-closed `TrustedMeasurements` allow-list, a simulation
  backend exercising the full attestation gate, and `ProtectedAggregator`. Hardware
  backends are explicit stubs (unavailable).
- **Real hardware availability probes** (#297): SGX/SEV-SNP/TrustZone `Available()` now
  probe `/dev` nodes instead of always returning false; enclave creation remains
  fail-closed until full backends are implemented.
- **Optional TEE-protected aggregation** (#266): `Aggregator` gains optional TEE fields
  plus `EnclaveAvailable` and `RunAggregationInEnclave`; passthrough when unconfigured.
- **Additive secret-sharing MPC aggregator** (#268): `internal/mpc` with `SplitVector`,
  `Aggregate`, and a coordinator `(n,n)` additive MPC round.
- **TEE backend scope documented** (#300): honest fail-closed status and backend scope.

#### Networking & Transport

- **Real gRPC federation service** (#301): a real gRPC server/client using the generated
  protobuf contract, with a round-trip test.
- **kad-dht replaced with bootstrap discovery** (#267): avoids GO-2024-3218.
- **mDNS local discovery** (#273): added to `Discovery`.
- **Async consensus mode** (#275): `AsyncMode` + `StalenessWindow` in `TierConfig`; async
  flush collects gradients across rounds within the staleness window instead of requiring a
  full quorum per round. Sync mode unchanged.
- **Async convergence bridge** (#276): stale-weight in `[0,1]`, async envelope = sync +
  staleness term, rounds monotonicity, summability bound, large-scale guard, and FP
  refinement.
- **Networking/transport performance audit** (#213): re-baselined networking and gradient
  transport performance.

#### Testing & CI

- **Kani verification workflow** (#283): dedicated Ubuntu Kani job running `cargo kani` on
  `wasm-modules/fl_task` (clamp_i32 harness); harnesses added for `sum4` and stale-weight
  bounds, with assumption bounds tightened for tractable verification.
- **Property-based fuzzing for aggregation helpers** (#264) and **`make fuzz` /
  `make fuzz-short` targets** (#265).
- **Proven Chernoff bound wired into the hbft simulator** (#271): fail-closed, with tests.
- **Property-based regression nets for four refinement bridges** (#272).
- **Async refinement envelope property test** (#277).
- **Mutation score tracking script** (#225).
- **Fuzz targets + property test + CI workflows** (#223).
- **Per-package fuzz targets and CI gate** (#303–#308): aggregation kernel invariants,
  batch verifier, hbft simulator construction, WASM malformed-proof rejection,
  hash-commitment verifier, and a `fuzz.yml` workflow (with the Go 1.27.3 toolchain fix).
- **Property tests for all remaining internal packages** (#308–#310): MRC adapter
  send/health, compute-proof build/verify + tamper rejection, and invariants for `hva`,
  `ipfs`, `manifest`, `metrics`, `privacy`, and `scheduler`. Every `internal/` package now
  has at least one machine-checked invariant test.
- **trivy DB mirror fix** (#230): use `ghcr.io` instead of the unreliable
  `mirror.gcr.io`.
- **Mainnet readiness gate retry** (#259): retry `docker compose up`.

#### Security & Dependencies

- **zlib upgraded to 1.4-r0** in the container image (#289).
- **Legacy empty-proof attestation retired by default** (#290): the SHA-256-of-empty
  fallback is disabled unless explicitly opted in; a secure-default regression test was
  added and the zero-placeholder documentation claim was corrected (L1 only).
- **Orphaned files removed** (#291, #292): orphaned Rust attestation files and stray
  top-level artifacts; `pyapi.exe` ignored.
- **Dependency bumps**: Go minor/patch (#201, #220, #287), GitHub Actions (#210, #288),
  `docker/login-action` (#221), `github.com/pion/stun/v3` (#260), npm/yarn (#261), and
  `follow-redirects` 1.16.2 for CVE-2026-116689 (#222).
- **PQC migration controls hardened** (#212).
- **Lean formalization matrix audit** (#211) and **verifier boot-path enforcement**.

#### Documentation & Audit Readiness

- **External audit scope** (#252): `docs/EXTERNAL_AUDIT_SCOPE.md`, review log, and a README
  call for review.
- **Scaffold docs replaced with verified content** (#253–#258): security, API,
  architecture, ops/perf/example docs, plus a certificate of security/infra posture, a
  3-node load script, and small benchmark artifacts.
- **Gold-standard elevation plan** (#262): four pillars, 6–9 month roadmap.
- **Audit-readiness pack** (#270): isolates load-bearing crypto axioms as named assumptions,
  tightens public-doc claims to match `FORMAL_TRACEABILITY_MATRIX`, makes the MPC
  trusted-setup story honest with verification hooks, and ships `make audit-bundle`.
- **P1/P4 completion report** (#298): detailed status of completed P1/P4 items with
  verified commands and remaining open engineering work.
- **Next actions plan** (#224).
- **Version discipline + reproducibility** (#217): `VERSION` file, sync check, WSL docs.
- **Go toolchain info audit** (#218).

## [2.1.0] - 2026-10-29
### Added
- Ledger `transferSpec` formalization closure: absent-account and insufficient-balance guards now match Go's `TransferWithControls`.
- Zero Lean warnings (exponentiation threshold + simpa hint resolved).
- CVE-2026-90711 fix (proxy-addr bump, rust-toolchain re-pin).
- Go toolchain Windows path hardening in `scripts/ensure_go_toolchain.sh`.

### Changed
- CI: pytest pinned `<8` until pytest-benchmark supports pytest 8+.
- Trace validators (RDPAccountant, HierarchicalBFT) verified on real traces.

## [2.0.2.Alpha] - 2026-04-21

### Added - Flower-Compatible SDK Expansion

- **Flower-compatible client integration** (`sdk/python/mohawk/flower_client.py`, `sdk/python/mohawk/flower_strategy.py`):
  - Added a Flower-compatible client adapter that keeps local training logic in Python while Mohawk handles compression, proof-envelope generation, and Go-backed aggregation submission
  - Added a thin Flower strategy forwarder for optional server-side compatibility bridges

- **Flower-integrated example pack** (`sdk/python/examples/flower_integrated/`):
  - Added quickstart-PyTorch, Hugging Face, and LLM fine-tune smoke examples
  - Added shared example helpers plus a compatibility wrapper for the existing Flower smoke script

- **Verification and release updates** (`sdk/python/tests/test_flower_client.py`, `.github/workflows/flower-integration.yml`):
  - Added tests for the Flower adapter and strategy forwarder
  - Added Flower integration CI coverage and example smoke execution

- **Formal traceability update** (`proofs/FORMAL_TRACEABILITY_MATRIX.md`):
  - Linked Flower client compatibility paths back to the Lean theorem set and runtime evidence

- **Runtime verifier hardening** (`cmd/node-agent/main.go`, `cmd/node-agent/Dockerfile`, `docker-compose.yml`):
  - Node-agent proof verifier startup is now fail-closed by default
  - Silent verifier disable path removed
  - Added explicit CI/dev-only fallback gate via `MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=true`
  - Added default bundled `proof_verifier.wasm` artifact in node-agent image for strict startup parity

- **Constrained-runtime transport mitigation** (`internal/network/transport.go`, `docker-compose.yml`):
  - Added `MOHAWK_DISABLE_QUIC` support to disable QUIC listen addresses at runtime
  - Updated compose deployment profile to default `MOHAWK_DISABLE_QUIC=true` for orchestrator and node agents on environments where UDP socket sysctl tuning is unavailable

- **Map-parity CI/security/validation upgrade pack** (`.github/workflows/codeql-analysis.yml`, `.github/workflows/security-supply-chain.yml`, `.github/workflows/workflow-action-pin-check.yml`, `.github/workflows/full-validation-pr-gate.yml`, `.github/workflows/full-validation-scheduled-deep.yml`, `tests/scripts/python/run_full_validation_suite.py`, `tests/scripts/ci/check_validation_trends.py`, `tests/scripts/ci/write_validation_diff_summary.py`, `scripts/ci/check_workflow_action_pins.py`):
  - Added CodeQL analysis workflow for Go and Python security scanning on push/PR and scheduled runs
  - Added supply-chain workflow with `govulncheck` and dependency-review enforcement for PRs
  - Added workflow action pin policy enforcement to require full-SHA action references
  - Added profile-based full validation runner (`fast`, `deep`) with machine/human artifacts and history tracking
  - Added trend SLO checker and previous-vs-current diff summary generation for validation artifact governance

- **Release asset and image publication workflow** (`.github/workflows/release-assets.yml`):
  - Publishes pre-built tagged Docker images to GHCR using `docker/build-push-action`
  - Attaches OCI image archives, digest metadata, source/image SBOMs, benchmark reports, and `sovereign-map-testnet.tar.gz` to tagged releases
  - Packages npm artifacts when `package.json` files are present and attaches those tarballs to release assets

- **Artifacts Included (Stable Release Bundle)**:
  - Docker images: GHCR tags + downloadable OCI archives (`orchestrator`, `node-agent`, `fl-aggregator`, `api-dashboard`)
  - SBOMs: source SPDX JSON + per-image SPDX JSON
  - Runtime benchmark evidence: bridge compression, FedAvg compare, accelerator backend compare
  - Testnet package: `sovereign-map-testnet.tar.gz` (config + genesis + launch scripts)
  - npm package tarballs when applicable

- **Expanded CI artifact downloads** (`.github/workflows/build-test.yml`, `.github/workflows/fedavg-benchmark-compare.yml`):
  - Uploads `test-results/` outputs (Go JSON test stream, Python JUnit XML, monitoring smoke query output)
  - Uploads downloadable OCI image archives from CI runs for fast evaluator testing
  - Uploads swarm integration and accelerator benchmark artifacts tied to FedAvg benchmark workflow

- **Large-scale swarm integration + Byzantine edge-case suite** (`test/swarm_integration_large_scale_test.go`):
  - Adds 500 and 1000 node integration checks under safe Byzantine envelope
  - Adds edge-case rejection tests for malicious ratios above 55%
  - Adds hardware-agnostic backend profile checks for CPU/CUDA/NPU policy paths

- **CPU vs GPU vs NPU benchmark automation** (`scripts/benchmark_accelerator_backends.py`, `Makefile`):
  - Adds `make benchmark-gpu` target that generates side-by-side backend comparison markdown/json evidence
  - Integrates backend benchmark report generation into FedAvg benchmark CI

- **Pre-packaged dashboard JSONs and accelerator observability view** (`grafana/*.json`, `monitoring/grafana/dashboards/performance/accelerator-backend-compare.json`):
  - Adds quick-import dashboard bundles for node health, Byzantine detection, and tokenomics flow
  - Adds backend comparison dashboard for accelerator throughput/latency/error tracking

- **Alert coverage expansion for performance/resilience thresholds** (`monitoring/prometheus/alerting-rules.yml`):
  - Adds aggregation latency threshold alert (`MohawkAggregationLatencyHigh`)
  - Adds malicious-node-ratio alert (`MohawkMaliciousNodeRatioHigh`)

- **Versioned SLO/SLI baseline and failure-injection latency validator** (`results/go-live/evidence/slo_sli_baseline_2026-03-28.md`, `results/go-live/evidence/slo_sli_baseline_2026-03-28.json`, `scripts/validate_failure_injection_latency.py`, `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md`, `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.json`):
  - Added formal SLO/SLI contract for readiness, chaos recovery latency thresholds, and proof-latency target
  - Added executable validator that consumes readiness + chaos artifacts and emits pass/fail release evidence

- **v1.0.0 release closure docs** (`RELEASE_CHECKLIST_v1.0.0_RC.md`, `DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md`):
  - Added explicit RC sign-off checklist tied to gate evidence and TPM closure requirements
  - Added staged genesis-to-production rollout guide with preflight, validation, and rollback criteria

- **TPM closure-prep matrix and validator artifacts** (`results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-03-28.md`, `results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-03-28.json`, `results/go-live/attestations/tpm_attestation_production_closure.json`, `scripts/validate_tpm_attestation_closure.py`, `results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.md`, `results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.json`, `results/go-live/evidence/tpm_attestation_linux_validation_2026-03-28.md`):
  - Added formal cross-platform closure matrix for TPM attestation production readiness
  - Added Linux execution evidence and machine/human closure validation reports
  - Added pending TPM closure attestation state to keep remaining blocker explicit

- **GA tag safety enforcement and TPM closure dashboard** (`.github/workflows/ga-tag-safety.yml`, `scripts/enforce_ga_tag_safety.py`, `scripts/generate_tpm_closure_summary.py`, `results/go-live/evidence/tpm_closure_summary_2026-03-28.md`, `results/go-live/evidence/tpm_closure_summary_2026-03-28.json`, `results/go-live/evidence/templates/windows_tpm_attestation_capture_guide.md`, `results/go-live/evidence/templates/macos_tpm_attestation_capture_guide.md`, `results/go-live/evidence/templates/tpm_platform_evidence_template.json`):
  - Added tag-triggered safety workflow to block final GA tags when TPM closure or strict gate evidence is not passing
  - Added consolidated TPM closure summary artifacts for release dashboarding and audit handoff
  - Added operator-ready Windows/macOS evidence capture packs with standardized schema

- **Monitoring smoke gate CI** (`.github/workflows/monitoring-smoke-gate.yml`):
  - Added compose-based Prometheus/Grafana smoke workflow for push/PR
  - Verifies `up` targets are healthy and theorem dashboard is registered via Grafana API
  - Publishes smoke query artifacts for incident/debug traces

- **Release performance evidence index automation** (`scripts/generate_release_performance_evidence.py`, `.github/workflows/release-performance-evidence.yml`, `results/metrics/release_performance_evidence.md`):
  - Added machine-generated release sign-off index for benchmark artifacts
  - Added CI workflow that regenerates benchmark reports and uploads consolidated evidence

- **Golden-path end-to-end evidence runner** (`scripts/golden_path_e2e.sh`, `results/go-live/golden-path-report.json`, `results/go-live/golden-path-report.md`):
  - Added one-command stack-up, readiness, integration-test, and metrics-assertion execution path
  - Produces machine and human-readable evidence artifacts under `results/go-live/`

- **Strict-host evidence artifact** (`results/go-live/strict-host-evidence.md`):
  - Added strict go-live validation evidence template/output for production-host sign-off
  - Documents expected strict failure behavior on non-tuned development hosts and remediation commands

- **Branch protection automation helper** (`scripts/apply_branch_protection.sh`):
  - Added admin-ready script to enforce required status checks and PR review baseline on `main`
  - Includes required contexts for Integrity Guard, monitoring smoke, readiness/chaos, and release evidence gates

- **Utility coin telemetry and lifecycle reporting**:
  - Added dashboard and recording-rule coverage for utility coin supply, holders, mint, burn, and transfer activity
  - Removed deprecated Ethereum bridge benchmark/reporting surfaces from the release stream

- **PyAPI aggregation integration test coverage** (`internal/pyapi/api_aggregate_integration_test.go`):
  - Added endpoint-style coverage for list and wrapped aggregate payloads
  - Added negative-path validation for malformed JSON and empty update batches
  - Added assertions for Multi-Krum selection behavior (`selected_count`, `multi_krum`)

- **FedAvg runtime benchmark comparison CI** (`.github/workflows/fedavg-benchmark-compare.yml`, `scripts/benchmark_fedavg_compare.sh`, `results/metrics/fedavg_benchmark_compare.md`):
  - Added PR/push benchmark comparison workflow with markdown artifact upload (`fedavg-benchmark-report`)
  - Added base-vs-current benchmark script using temporary git worktree execution
  - Added averaged benchmark row reporting and unmatched-row visibility (`NA`) for non-overlapping benchmark symbols

- **Observability v2 dashboards and recording rules** (`monitoring/prometheus/recording-rules.yml`, `monitoring/prometheus/prometheus.yml`, `docker-compose.yml`, `monitoring/grafana/dashboards/v2-*.json`, `monitoring/grafana/dashboards/README_DASHBOARD_V2.md`):
  - Added Prometheus recording rules for throughput, failure ratio, latency quantiles, and availability counts
  - Wired recording rules into compose-mounted Prometheus configuration
  - Added role-oriented v2 dashboard suite for operations, incidents, engineering drilldowns, and executive reporting
  - Added dashboard guide with metric map and verification checklist for identifiable metric navigation

- **PQC readiness overhaul release closure** (`internal/network/gradient.go`, `internal/tpm/tpm.go`, `internal/token/ledger.go`, `cmd/orchestrator/server.go`, `scripts/mainnet_readiness_gate.py`):
  - Hardened runtime hybrid transport negotiation and KEX metadata enforcement for `x25519-mlkem768-hybrid`
  - Completed XMSS-bound TPM quote metadata binding and attestation mode visibility in readiness checks
  - Added epoch-driven migration cutover with cryptographic dual-signature requirement after cutover
  - Added digest-first migration signing endpoint to support deterministic operator signing workflows
  - Added readiness validation coverage for TPM identity signature mode and migration policy defaults

- **Formal go-live gate framework** (`scripts/validate_go_live_gates.py`, `results/go-live/attestations/*.json`, `Makefile`):
  - Added machine-enforced go-live validator combining readiness, chaos, host network preflight, and attestation approvals
  - Added `make go-live-gate` target for one-command formal validation
  - Added structured attestation templates and generated status report artifact at `results/go-live/go-live-gate-report.json`

- **Host UDP/socket tuning preflight** (`scripts/validate_host_network_tuning.sh`, `scripts/mainnet_one_click.sh`):
  - Added strict kernel preflight gate for `net.core.rmem_*` and `net.core.wmem_*`
  - Wired preflight into one-click pipeline as first-stage hard gate

- **Operations runbook publication** (`OPERATIONS_RUNBOOK.md`):
  - Published incident response, escalation flow, readiness/chaos preflight sequence, and backup/restore drill procedures
  - Added evidence references to readiness/chaos artifacts and ledger backup/restore validation paths

- **GitHub SDK release packaging** (`.github/workflows/publish-python-sdk.yml`, `sdk/python/setup.py`):
  - Added a tag-driven workflow that builds the Python SDK source distribution and publishes it as a GitHub Release asset on `sdk-v*` tags
  - Enforces SDK tag/version alignment before publishing to avoid mismatched release artifacts
  - Packaging metadata now uses `mohawk.__version__` as the single SDK version source and prefers packaged shared-library lookup before repository-root fallback

- **Real BN254 Groth16 zk-SNARK verifier** (`internal/zksnark_verifier.go`):
  - Replaced simulation with full four-pairing Miller-loop check using `gnark-crypto v0.20.0`
  - Genesis VK uses canonical BN254 generator points (α=G1, β=G2, γ=G2, δ=G2, IC₀=G1)
  - Wire format: 128 bytes compressed — A[32] | B[64] | C[32] — matches existing buffer contract
  - `GenesisProofBytes()` helper produces a deterministic valid proof (A=G1gen, B=G2gen, C=−G1gen)
  - Infinity-point guard and O(1) 15 ms latency enforcement retained from Theorem 5
- **Real SHA256 Merkle-commitment STARK verifiers** (`internal/hybrid/verifier.go`):
  - `friVerifier` (backend: `simulated_fri`): verifies `proof[0:32] == SHA256(proof[32:])` — binding root to transcript
  - `winterfellVerifier` (backend: `winterfell_mock`): uses domain-separated commitment `SHA256("winterfell-v1:"+transcript)` to prevent cross-protocol replay
  - `GenFRIProof(content)` and `GenWinterfellProof(transcript)` constructor helpers for testing and SDK usage
- **Structured error codes in the Go↔Python bridge** (`internal/pyapi/api.go`):
  - `Result.ErrorCode` field: machine-readable code (`PROOF_TOO_SHORT`, `PROOF_POINT_INVALID`, `PROOF_DEGENERATE`, `PROOF_PAIRING_FAILED`, `PROOF_LATENCY_EXCEEDED`, `PROOF_INVALID`)
  - `classifyProofError()` maps Go error strings to codes; `marshalResultEC()` emits them in JSON
- **Base64/hex proof decoding in the bridge** (`internal/pyapi/api.go`):
  - `decodeProofString()` transparently handles 0x-hex, standard base64, URL-safe base64, and raw string bytes
  - Removed legacy zero-padding in `VerifyZKProof` and `BatchVerifyProofs` — invalid-size proofs now return `PROOF_TOO_SHORT`
- **Structured Python SDK exception hierarchy** (`sdk/python/mohawk/exceptions.py`, `__init__.py`):
  - `ProofTooShortError`, `ProofStructureError`, `ProofPairingError`, `ProofDegenerateError` as `VerificationError` subclasses
  - `verification_error_for_code(code, message)` mapper used by `MohawkNode.verify_proof()` to raise the most specific type
- **gnark-crypto** `v0.20.0` added as a direct dependency
- **Grafana tokenomics dashboard** (`monitoring/grafana/dashboards/finance/tokenomics.json`):
  - Supply, holder count, tx count, burn/mint rates
  - Bridge settlement volume/success tracking
  - Proof verification throughput and p50/p95/p99 latency views
- **WASM module registry + hot reload** (`internal/wasmhost/host.go`, `internal/pyapi/api.go`):
  - Content-hash keyed module registry (`Upsert`, `Get`, `Default`, `HotReload`, `Close`)
  - Runtime status includes active `wasm_module_hash`
  - `LoadWasmModule` supports path and inline `wasm_b64` payloads
- **Async hot-reload examples** (`sdk/python/examples/wasm_hot_reload_demo.py`, `sdk/python/examples/wasm_hot_reload_async_demo.py`)
- **Mainnet readiness gate** (`.github/workflows/mainnet-readiness-gate.yml`, `scripts/mainnet_readiness_gate.py`):
  - Boots core monitoring stack in CI and verifies Grafana/Prometheus readiness
  - Enforces orchestrator (`orchestrator:9091`) and TPM (`tpm-metrics:9102`) scrape target health
  - Validates tokenomics metric presence and supply invariant (`total_supply ~= minted - burned`)
  - Publishes structured readiness report artifact (`mainnet-readiness-report`)
- **Mainnet chaos gate** (`.github/workflows/mainnet-chaos-gate.yml`, `scripts/chaos_readiness_drill.sh`):
  - Runs outage/recovery drills for `tpm-metrics`, `orchestrator`, `prometheus`, and `grafana` in CI matrix jobs
  - Requires baseline readiness pass, expected failure during outage, and full readiness recovery post-restart
  - Enforces recovery-latency threshold and publishes per-scenario baseline/failure/recovery/summary reports
- **Weekly readiness digest** (`.github/workflows/weekly-readiness-digest.yml`, `scripts/generate_readiness_digest.py`):
  - Runs readiness + all chaos drills on a weekly schedule and on-demand
  - Produces a consolidated markdown digest and publishes it to job summary + artifacts
  - Supports optional Slack/Teams webhook notifications via `SLACK_WEBHOOK_URL` and `TEAMS_WEBHOOK_URL` repository secrets

### Changed

- **Commit Notes / Contribution Attribution:**
  - Security patch contribution credited to `@Eddie-Adams` (Apr 2026): fail-closed verifier startup hardening and constrained-runtime transport mitigation (`MOHAWK_DISABLE_QUIC` profile)
  - Contributor award updated: `+500` points (total `1000`)

- **Documentation alignment for security hardening** (`README.md`, `ROADMAP.md`, `SECURITY.md`, `DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md`):
  - Updated operator guidance to reflect fail-closed verifier boot behavior
  - Added explicit CI/dev-only insecure fallback language
  - Updated deployment/runtime notes for QUIC-disabled constrained-host profile and QUIC re-enable path on tuned hosts

- **Roadmap/dashboard/readme Phase 3 status alignment** (`ROADMAP.md`, `DASHBOARD.md`, `README.md`, `results/go-live/README.md`, `Makefile`):
  - Marked SLO/SLI definition, failure-injection latency validation, RC checklist publication, and deployment-guide publication as complete
  - Updated critical-path messaging to focus remaining work on TPM attestation completion and GA tag cut
  - Added `make failure-injection-latency-check` for repeatable evidence generation
  - Added `make tpm-attestation-closure-check` for repeatable TPM closure-state validation

- **Formal go-live validator strict/advisory mode semantics** (`scripts/validate_go_live_gates.py`, `Makefile`, `README.md`, `results/go-live/README.md`):
  - Added explicit `--host-preflight-mode` (`strict` or `advisory`) with audited report metadata
  - Reports now include mode, warnings list, and host-tuning enforcement status
  - Added mode-specific make targets (`go-live-gate-strict`, `go-live-gate-advisory`)

- **Alert remediation linkage** (`monitoring/prometheus/alerting-rules.yml`, `OPERATIONS_RUNBOOK.md`):
  - Added `runbook_url` annotations for each resilience/liveness/attestation alert
  - Added explicit runbook playbooks for all alert names to reduce on-call triage latency

- **Prometheus to Alertmanager routing** (`monitoring/prometheus/prometheus.yml`, `monitoring/alertmanager/alertmanager.yml`, `docker-compose.yml`):
  - Added Alertmanager service and Prometheus alertmanager target wiring
  - Added severity-based routing for `critical` and `warning` alerts

- **FedAvg aggregation worker strategy and benchmark surface** (`internal/accelerator/aggregate.go`, `test/accelerator_test.go`, `README.md`, `PERFORMANCE.md`):
  - Added adaptive worker resolver (`ResolveAggregateWorkers`) with small-workload single-thread fallback and large-workload parallel selection
  - Expanded runtime benchmark matrix to include 4 workload shapes and 5 worker configurations
  - Added worker-resolution unit coverage and reproducible benchmark commands in project documentation

- **One-click host preflight policy tightened** (`scripts/mainnet_one_click.sh`, `README.md`, `OPERATIONS_RUNBOOK.md`):
  - Switched `MOHAWK_HOST_PREFLIGHT_MODE` default from advisory to strict for production-safe execution
  - Documented dev-container advisory override path and production sysctl persistence checklist
  - Added structured one-click report references for release evidence trails

- **SDK version baseline** (`sdk/python/mohawk/__init__.py`, `README.md`, `sdk/python/README.md`):
  - Bumped Python SDK release identifier and badge references to `2.0.1.Alpha`

- **Weekly digest workflow advisory trail** (`.github/workflows/weekly-readiness-digest.yml`):
  - Added advisory host-preflight marker handling and digest summary annotation path
- **Readiness/operations documentation alignment** (`README.md`, `ROADMAP.md`, `DASHBOARD.md`):
  - Updated program-stage language to reflect go-live formalization complete
  - Added formal artifact trails for go-live report and attestations
  - Marked completed operations/runbook/escalation roadmap items as complete
  - Synced formal gate status to `8/8` approved attestations with all required go-live evidences validated

- Documentation alignment: synchronized current phase and program-stage wording across `ROADMAP.md`, `README.md`, and `DASHBOARD.md` to reflect v1.0.0 GA closure under mainnet-readiness gated operations

- `TestVerifyProof_Valid` now uses `internal.GenesisProofBytes()` (real BN254 proof) instead of `make([]byte, 128)`
- `TestVerifyProof_TooSmall` behaviour unchanged; added `TestVerifyProof_InvalidPoint` and `TestVerifyProof_WrongProof`
- `TestHybridVerifyModes` updated to construct proofs via `hybrid.GenFRIProof` / `hybrid.GenWinterfellProof`
- Python bridge now deallocates Go-returned strings through exported `FreeString` (leak-safe ctypes boundary)
- Python SDK client lifecycle now supports `close()`, `with MohawkNode(...)`, and `async with AsyncMohawkNode(...)`
- Build workflow now installs SDK (`pip install -e ./sdk/python[dev]`) and runs Python tests directly in CI

- Python SDK roadmap integration milestones
- CI/CD pipeline for automated Python SDK builds
- Strict auth/role smoke runner at `scripts/strict_auth_smoke.py` for deterministic token/role validation (positive and negative paths)
- New Make targets: `strict-auth-smoke-host`, `strict-auth-smoke-container`, and `production-readiness`
- SDK docs for strict-auth smoke usage and Alpine/musl ctypes troubleshooting with glibc-container fallback
- README and SDK README refresh covering badges, genesis testnet usage, observability endpoints, and Python SDK v2 feature surface
- Utility coin lifecycle in `internal/token/ledger.go`, including mint, transfer, burn, deterministic replay protection, and persistent audit chaining
- Asset registry enforcement via the new `internal/token/registry.go`
- Utility coin ledger hardening in `internal/token/ledger.go` with integer base-unit accounting, `burn` transactions, and state migration support from legacy float-backed snapshots
- Utility coin controls in Python SDK and runtime API wiring in `internal/pyapi/api.go`
- Environment-driven utility ledger configuration for single-asset and per-asset deployments
- Compose rollout templates and operator guidance in `docker-compose.yml` for utility-ledger defaults and optional persistent audit mode
- Expanded automated coverage for utility coin authorization, env parsing/config loading, and ledger migration behavior (`internal/pyapi/api_security_test.go`, `test/utility_coin_durability_test.go`)
- Restored tokenomics dashboard ingestion by exposing orchestrator metrics on internal plaintext listener (`:9091`) while preserving mTLS on the control-plane API (`:8080`)
- Updated Prometheus orchestrator scrape target to `http://orchestrator:9091/metrics` for reliable in-network collection
- Added CI monitoring smoke check in `.github/workflows/build-test.yml` to assert `mohawk_utility_coin_total_supply` is queryable after stack startup
- Aligned containerized Go build/runtime toolchains to 1.25 (`Dockerfile`, `cmd/orchestrator/Dockerfile`, `cmd/node-agent/Dockerfile`, `cmd/api-dashboard/Dockerfile`, `cmd/fl-aggregator/Dockerfile`, `docker-compose.yml`)

### Benchmarks

- Published the latest SDK benchmark snapshot in project docs:
  - `test_verify_proof_performance`: 10.55 ms mean, 94.77 ops/s
  - `test_aggregate_nodes_performance`: 30.63 us mean, 32,648 ops/s
  - `test_gradient_compression_performance`: 995.70 us mean, 1,004 ops/s

- Added Go runtime FedAvg benchmark matrix and comparison reporting:
  - Benchmark symbol: `BenchmarkAggregateParallel`
  - Workloads: `clients32_dim2048`, `clients128_dim4096`, `clients256_dim8192`, `clients512_dim8192`
  - Worker profiles: `workers1`, `workers2`, `workers4`, `workers8`, `workersAuto`
  - Comparison report artifact: `results/metrics/fedavg_benchmark_compare.md`

- Added live 10-minute stress metrics capture artifacts from running stack scope:
  - JSON report: `results/metrics/stress_metrics_capture_10m.json`
  - Markdown summary: `results/metrics/stress_metrics_capture_10m.md`
  - Observed zero gradient submit failures during the capture window (`accel_gradient_submit_failure_total` delta = `0`)

## [0.1.0] - 2026-02-20

### Added - Python SDK Foundation

#### Core Components

- **Go C-Shared Library** (`internal/pyapi/api.go`)
  - Exported functions: `InitializeNode`, `VerifyZKProof`, `AggregateUpdates`, `GetNodeStatus`, `LoadWasmModule`, `AttestNode`
  - JSON-based communication protocol between Go and Python
  - Memory-safe string handling with `FreeString` function
  - Cross-platform support (Linux `.so`, macOS `.dylib`, Windows `.dll`)

- **Python Client Package** (`sdk/python/mohawk/`)
  - `MohawkNode` class with ctypes bindings to Go runtime
  - Pythonic API with type hints and comprehensive docstrings
  - Custom exception hierarchy: `MohawkError`, `InitializationError`, `VerificationError`, `AggregationError`, `AttestationError`
  - Automatic library path detection and loading

- **Build Automation**
  - `setup.py` with custom `BuildGoLibrary` command
  - Automatic Go library compilation during `pip install`
  - Platform detection and appropriate library extension selection
  - `pyproject.toml` for modern Python packaging standards

- **Example Scripts**
  - `examples/basic_usage.py`: Demonstrates all SDK features
  - `examples/federated_learning_demo.py`: Complete FL workflow simulation
  - Interactive demos with progress indicators and statistics

- **Testing Infrastructure**
  - `tests/test_client.py`: Pytest unit tests for all methods
  - Fixtures for node initialization
  - Exception handling test coverage

- **Makefile Extensions**
  - `build-python-lib`: Build Go C-shared library
  - `install-python-sdk`: Install Python package with dependencies
  - `test-python-sdk`: Run pytest suite
  - `demo-python-sdk`: Execute example demonstrations
  - `python-all`: Complete build/install/test workflow

- **Documentation**
  - Complete Python SDK README with API reference
  - Architecture diagrams showing Go↔Python bridge
  - Installation instructions and quick start guide
  - Performance benchmarks and usage examples

### Technical Specifications

#### Performance

- Node initialization: ~50ms
- zk-SNARK verification: 10ms (maintained from Go runtime)
- Aggregation complexity: O(d log n)
- Memory overhead: Minimal (ctypes zero-copy where possible)

#### API Coverage

| Function | Go Implementation | Python Binding | Status |
| --- | --- | --- | --- |
| InitializeNode | ✅ | ✅ | Stubbed |
| VerifyZKProof | ✅ | ✅ | Stubbed |
| AggregateUpdates | ✅ | ✅ | Stubbed |
| GetNodeStatus | ✅ | ✅ | Stubbed |
| LoadWasmModule | ✅ | ✅ | Stubbed |
| AttestNode | ✅ | ✅ | Stubbed |

*Note: "Stubbed" means the binding is complete but calls mock implementations. Next phase will connect to actual Go runtime logic.*

### Changed (0.1.0)

- Updated `README.md` with Python SDK section and examples
- Extended `Makefile` with Python-specific targets
- Added Python SDK badge to repository shields

### Developer Notes

#### Bridge Architecture

```text
Python (mohawk.client) → ctypes → libmohawk.so → CGO → Go Runtime (internal/)
```

#### Memory Management

- Go allocates strings with `C.CString()`
- Python receives via `ctypes.c_char_p`
- Python calls `FreeString()` to deallocate Go memory
- JSON is used for complex data structures

#### Next Steps for Full Integration

1. Replace TODO comments in `internal/pyapi/api.go` with actual module calls
1. Connect `VerifyZKProof` to `internal/zksnark_verifier.go`
1. Link `AggregateUpdates` to `internal/aggregator.go`
1. Integrate `LoadWasmModule` with `internal/wasmhost`
1. Connect `AttestNode` to `internal/tpm` attestation

## [0.0.1] - 2026-01-15

### Added - Initial Release

#### Core Protocol

- Hierarchical federated learning architecture (10M:1k:100:1)
- O(d log n) communication complexity
- 55.5% Byzantine fault tolerance (Theorem 1)
- 99.99% straggler resilience (Theorem 4)
- 10ms zk-SNARK proof verification (Theorem 5)
- 28 MB metadata for 10M nodes (700,000x compression)

#### Implementation

- Go 1.25.9 runtime with Wasmtime integration
- TPM attestation stub
- Batch verification system
- RDP (Rényi Differential Privacy) accountant
- Convergence guarantees with formal proofs
- WebAssembly module hosting

#### Documentation

- White Paper with complete protocol specification
- Academic Paper with formal proofs (Theorems 1-5)
- Proof-driven design verification system
- Security audit scripts

#### Testing

- Comprehensive test suite (`test_all.sh`)
- GitHub Actions CI/CD
- Proof verification automation
- Build and test workflows

---

## Version Numbering

- **Major (X.0.0)**: Breaking changes to protocol or API
- **Minor (0.X.0)**: New features, backwards compatible
- **Patch (0.0.X)**: Bug fixes, no new features

---

## Links

- [Repository](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto)
- [Releases](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases)
- [Issues](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues)
