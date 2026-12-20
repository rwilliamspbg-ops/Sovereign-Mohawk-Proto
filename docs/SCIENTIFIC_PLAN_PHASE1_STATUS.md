# Scientific Execution Plan — Phase 1 status (2026-12-17)

Base: `main` @ `4fe2ca2fd1d37cd10d8ed2f4564c163017571c4c`.
Scope: the first execution pass of the four workstreams in the 90-day plan.
This is not a 90-day completion report; the 90-day success criteria remain
open. All four streams were started in parallel.

**Claim-surface impact: none.** No matrix row or Status cell changed, no new
Lean theorem was added, no `theorem_claims.json` entry was added, and no
marketing/WAN/10M-node language was introduced. The one known documentation
defect — row 43's stale Notes relative to #552 — is recorded and a correction
is proposed, but was not applied (Status unchanged, per the freeze rule).

## Stream A — Formal: Stochastic Convergence

**Done**
- Re-verified the #552 assembly and its dependencies: `lake build
  LeanFormalization Specification Refinement` succeeded (8410 jobs, exit 0).
- Axiom probes on the key declarations (`stoch_neighbourhood_limsup`,
  `_of_bdd`, `_of_l2bdd`, `hM_conv_of_bdd`, `hM_conv_of_l2bdd`,
  `noiseMartingale_l1_bdd_of_increments`, `biased_multikrum_convergence_ae`,
  `biasRecursion_tendsto_radius_noise`, `stoch_recursion_bound`,
  `noiseSum_tendsto_zero_of_martingale_conv`, `biasStep_prodFrom_tendsto_zero`,
  `stochastic_envelope_nonneg`, `stochastic_dominates_deterministic`,
  `stochastic_large_scale_guard`, `weightedAvg_tendsto`,
  `corrSum_tendsto_of_weightedAvg`, `recursion_bound`) all report only
  `[propext, Classical.choice, Quot.sound]`.
- `sorry`/`admit` scan: no command or proof hole; the single grep hit is a
  docstring bullet.
- Wrote a precise residual record: what is proved, the exact hypotheses of the
  main theorem, what is not claimed (per-step inequality as an assumption,
  real Multi-Krum `β` not instantiated, L² convergence not stated,
  `Theorem6StochasticConvergence` remains a rational envelope), and what would
  close the remaining gap.
- Documented the row 43 Notes staleness (#552 proves the limsup and the
  `σ² > 0` case, which the Notes still say are not formalised) and a proposed
  minimal correction that leaves the Status cell at
  `measure_theoretic_verified`. The matrix, generated boundary, manifest, and
  transition log were deliberately not edited.

**In progress:** none.

**Blockers:** none.

**Artifacts:** `docs/CONVERGENCE_RESIDUAL_2026-12-17.md`.

**Claim-surface impact:** none (status-only clarification recommended, not
applied).

## Stream B — Paper: Methodology + Results

**Done**
- Wrote `docs/research/claim_boundary_paper_outline.md`: abstract, introduction,
  methods (matrix, taxonomy, #592 gates, transition log), three result
  clusters (RDP/Gaussian/product composition; biased Multi-Krum radius plus the
  #552 limsup assembly; AGM-as-structure and the gate layer), limitations,
  reproducibility, a 26-row claim ledger, and seven open questions for
  external review.
- The outline treats row 43 as "tree-present, not row-certified" and row 44's
  Status line as the change-of-variables layer only; it does not present
  correlated multivariate RDP as proved. It explicitly flags the row 43/44
  status-lag as review questions.
- No Lean, matrix, manifest, or generated-file edits. Independently re-ran the
  audit gate suite described below; all passed.

**In progress:** none.

**Blockers:** none.

**Artifacts:** `docs/research/claim_boundary_paper_outline.md` (250 lines).

**Claim-surface impact:** none (narrative only, claim-aligned).

## Stream C — Correspondence: One Critical Path

**Done**
- Selected the default XMSS enrollment/verify path (unset or `xmss` mode),
  because it is the default and the cross-host enrollment evidence (#595) is
  the freshest.
- Verified the scope fact: 0 Lean files mention XMSS, 0 matrix rows mention
  XMSS, and no manifest/theorem-claims entry covers it. The correspondence is
  therefore Go-only and empirical; no Lean statement was invented.
- Added `internal/tpm/xsms_correspondence_test.go` (10 tests) covering:
  enrollment record/quote binding; replay and stale-index rejection (including
  expired-but-validly-signed); substituted key+signature in-process and
  three-process cross-process; RSA/XMSS label confusion in both directions;
  per-index public-key binding and index relabel; persistence across
  attestor restart; single-use advance; and the read-only nature of the
  enrollment gate.
- Added `internal/tpm/xmss_reset_test.go` with `resetXMSSStateForTest` and
  called it at the start of every XMSS test. This fixes the `-count>1` leak:
  fixed node IDs plus package-level `xmssSeenIndex`/attestor caches made
  iteration 2 reject index 0 as a replay and hit the 10m default test timeout
  under `-race`. Verified `go test ./internal/tpm/ -count=50` passes (452s).
  The race job is now `-count=10 -timeout 25m` with a 45m job timeout.
- Added `CORRESPONDENCE_XMSS.md` with the issuer/boundary/verifier path, test
  inventory, exact rejection strings, guard-sensitivity evidence (temporary
  patch, reverted), negative controls, non-claims/ceilings, remaining empirical
  work, and reproduction commands.
- Verified: `go build ./...` exit 0; `go vet ./internal/tpm/...` clean;
  `go test ./internal/tpm/...` passes (14.196s); 11 XMSS/XSMS/Verifier tests pass
  and 1 helper skips by design, and the full package's 30 executing tests all
  pass; `git diff internal/tpm/tpm.go` is
  empty, so the guard-sensitivity patch was fully reverted.
- Recorded findings as residuals, not failures: the replay watermark is
  last-verified rather than max-verified (a genuine lower index is rejected
  after a higher one, fail-closed but limits out-of-order verification); the
  in-memory enrollment bound is 64 per node with oldest-first eviction; the
  enrollment record is unsigned JSON, so issuer trust is a residual; race
  detection was unavailable (CGO disabled); no cross-host/network or
  standard-conformance test was run.

**In progress:** none.

**Blockers:** none. The watermark/eviction/issuer-trust items are documented
open questions and behavior changes, not test failures.

**Artifacts:** `CORRESPONDENCE_XMSS.md`, `internal/tpm/xsms_correspondence_test.go`.

**Claim-surface impact:** none (test-only/empirical evidence; no Lean or matrix
change).

## Stream D — External Review Prep

**Done**
- Added `docs/REVIEW_BRIEF.md` (376 lines), `docs/REVIEW_CHECKLIST.md` (347
  lines), and `scripts/review_repro.sh` (253 lines).
- The brief states scope in/out, the claim boundary, how to read the 50-row
  matrix, known residuals (row 43 staleness, row 14 fixed stub, row 28 decode
  gap, row 30 expectation bridge, row 37 diagonal-only, partial group-law
  rows), exact SHAs (#592 `d7638d336`, #552 `933eb6930`, #551 `90a8425c8`,
  #595 `4fe2ca2`, #536 `4b30ddb7b`, #538 `6d536e243`, #539 `d80a079a0`),
  entry modules, reproduction commands, and a proposed (not applied) row 43
  note correction. It asks reviewers to stress-test status accuracy and gate
  soundness, not to certify the project or confirm over-claims.
- The checklist opens with "Not a certification" and records what a reviewer
  did and did not check; it includes the row 43 staleness check, axiom probe
  sampling, reproduction steps, and a findings section.
- The script is idempotent and non-modifying: it requires a clean tracked tree at
  start (exit 4 otherwise), snapshots untracked content, exits 3 on a change during
  the run, prints tool versions/HEAD, runs the cheap gates, and labels
  clean-build/CI/network/probe steps as not run.

**In progress:** none.

**Blockers:** none.

**Artifacts:** `docs/REVIEW_BRIEF.md`, `docs/REVIEW_CHECKLIST.md`,
`scripts/review_repro.sh`.

**Claim-surface impact:** none (diligence package only).

## Verification ledger (coordinator-run, 2026-12-17)

| Check | Command | Result |
| --- | --- | --- |
| Lean build (all libs) | `cd proofs && lake build LeanFormalization Specification Refinement` | PASS — 8410 jobs, exit 0 |
| Component gates | `make audit-ready-check` equivalent (see below) | PASS — all 14 component checks exit 0 |
| Review reproduction script | `bash scripts/review_repro.sh` | PASS — exit 0 on a clean tracked tree, 9 steps (preflight + 7 gates + build), build 8388 jobs; exits 4 on pre-existing tracked modifications |
| Review script syntax | `bash -n scripts/review_repro.sh` | PASS |
| Go build | `go build ./...` | PASS, exit 0 |
| TPM tests | `go test ./internal/tpm/... -count=1` | PASS, `ok ... 14.196s` |
| TPM vet | `go vet ./internal/tpm/...` | PASS, no output |
| XMSS-family tests | `go test ./internal/tpm/ -run 'Test(XMSS|XSMS|Verifier)' -count=1 -v` | PASS — 11 pass and 1 helper skips by design (`TestXSMSCrossProcessHelper`); the package has 32 top-level tests, 30 executing with 2 helpers skipping, all 30 passing |
| Tracked diff before integration | `git diff --stat` | empty (no production code changes) |

The `make` binary is not on the bash `PATH` on this host, so the
`audit-ready-check` components were run directly: `lake build` of all three
libs; `scripts/check_refinement.py`; `lint_formal_proof_claims.py`;
`check_compile_coverage.py`; `check_native_decide_trust.py`;
`check_status_trust.py`; `check_doc_provenance.py`;
`generate_formal_claim_boundary.py --check`;
`check_theorem_runtime_consistency.py`; `check_claim_transition_log.py`;
`check_refinement_coverage.py --base-ref HEAD --fail-on-unmapped`;
`check_claim_scope_citations.py`; `check_claim_counts.py`; and the audit-bundle
verifier tests. All exited 0.

Notes: the Lean build was incremental (existing `.lake` cache). A clean build
from an empty `proofs/.lake` was not run. The full `go test ./...` suite was
not run; only `go build ./...` and `./internal/tpm/...` were exercised.

## What was not verified

- The 90-day horizon itself, external review send-out, or any production
  certification.
- A clean Lean build from an empty `.lake` (package fetch/network) and GitHub
  Actions/CI on the new PR (pending).
- Race detection for the XMSS tests (CGO/`-race` unavailable).
- Cross-host/network XMSS behavior, certificate rotation, and the 64-entry
  eviction boundary (documented as untested).
- The full Float64/overflow/honesty Multi-Krum rule, an actual stochastic
  process, the rational `ℚ` literal/zero-noise bridge, deriving the
  conditional-expectation noise bundle, and L² convergence (explicit residuals,
  not closed).
- The row 43 matrix correction was not applied; the matrix still contains the
  stale Notes sentence. This is a known documentation defect, not a tested
  claim.
- Stream B's outline states that a full Lean build was not re-run for the
  outline; the coordinator did re-run it (8410 jobs, exit 0), which supersedes
  that caveat for the current tree.

## Decisions / next actions

1. **Row 43 correction:** applied in the stacked phase-2 branch/PR #597
   (`2cde59059`): only the stale Notes sentences were replaced, with the #552
   citation and the row's remaining limits; the Status cell remains
   `measure_theoretic_verified`, and no transition entry was added (the gate
   is Status-only). The phase-1 recommendation is resolved; reviewers should
   verify the new text against `StochasticLayer.lean`.
2. **External send-out:** not done. Owner decision after reviewing
   `docs/REVIEW_BRIEF.md`; the brief is scoped to status/gate accuracy, not
   project certification.
3. **Lean XMSS model:** out of scope for this phase. Adding one would expand
   the claim surface and require a new matrix row/transition; the current
   correspondence is explicitly empirical/Go-only.
4. **Replay watermark:** last-verified vs max-verified is a behavior change.
   Documented, not patched; decide separately with the concurrency/ordering
   requirements.
5. **Remaining 90-day work:** Stream A residual items (rational `ℚ`
   literal/zero-noise bridge, Float64/overflow/honesty and stochastic-process
   model, noise-bundle derivation, L²), Stream B review cycle and revision,
   Stream C cross-host /race/conformance work, Stream D reviewer logistics and
   response tracking.

## Phase 2 (2026-12-17)

PR #597 (stacked on #596) applies the row 43 Notes correction
(`2cde59059`: stale sentence replaced, Status unchanged, no transition entry)
and adds the Stream A §8.1 minimal closure path, Stream B outline updates,
Stream D brief/checklist updates, and the conditional Lean expectation bridge
`LeanFormalization.biased_multikrum_convergence_int` (`a930fcc80`): under the
capstone hypotheses plus measurability and a uniform bound, a.s. convergence
upgrades to expectation convergence; uniform integrability remains open. No
Status changes or claim strengthening; the matrix row 43 Status remains
`measure_theoretic_verified`.

Local verification at `296269065`: boundary `--check`, claim-transitions (no
Status changes), status trust (51 rows / 26 probe-required OK), claim counts
(50/5), claim lint (93 Lean / 7 protected docs), placeholder scan (0),
provenance, and markdown links (216 files) all pass. `lake build LeanFormalization`
passes (8388 jobs); the new theorem's `#print axioms` is
`[propext, Classical.choice, Quot.sound]`. The PR's remote check suite at last
look was Snyk-only; the full-validation workflow should be confirmed after the push.

## Phase 2.1 — open-item integration (2026-12-17, PR #600)

PR #600 adds three Lean modules and updates the residual/status records:

- `ExpectationBridgeUI.lean`: full-UI theorem and a stronger no-UI/no-measurability
  `L¹` Robbins–Siegmund theorem; root build 8391 jobs; standard axiom trio.
- `PerStepSmoothnessBridge.lean`: corrected `−η(1−ηL/2)` deterministic step,
  `smooth_hsmooth`, strong-convexity `hsc`, `perRoundInequality/Integral...`,
  distance rate, noisy expectation per-step/gradient rate under an explicit
  bundle, and `uncorrected_coefficient_fails`; standard axiom trio.
- `MultiKrumRealBeta.lean`: aggregate bias bounds for any `S` of size `n-f-2`
  under diameter/ball, plus the 5-candidate separation obstruction; standard
  axiom trio.

No Status changes; the matrix row 43 remains `measure_theoretic_verified`.
Phase 2.1 remaining (superseded in part by Phase 2.2): rational-envelope
bridge, full real selection rule/stochastic `β_t`, deriving the noise bundle,
and L² convergence.

## Phase 2.2 — rational aggregate bridge and finite selection core (2026-12-17, PR #601)

PR #601 adds two Lean modules and updates the residual/status records:

- `Theorem6StochasticBridge.lean`: `aggregateNoise`, the rational `L=1`,
  `σ2=N` descentStep/telescoped/rate identifications, coefficient bookkeeping
  (`arithmeticDecrease_eq_correctedDecrease_add_correction`, `one_mul_correction`),
  and the 1D aggregate-`N` `PerRoundInequality`/`PerRoundIntegral`/telescope
  under the explicit bundle; root build 8393 jobs; standard axiom trio.
- `MultiKrumSelectionRule.lean`: finite `ℝ` Go core (`goScore`/`goRanked`/
  `goSelectionOf`/`goSelection`), cardinality/complement/score/default-bias
  theorems, `stochasticBeta` with conditional `hbias_summable`, and
  `not_summable_const_beta`; removed the vacuous `FiniteScore` placeholder so
  the claim lint passes; standard axiom trio.

No Status changes; the matrix row 43 remains `measure_theoretic_verified`.
Remaining: general-`E`/literal-equality/rational-`ℚ g2` bridge, Float64/
overflow/honesty and stochastic-process model, noise-bundle derivation, and
L² convergence.

## Phase 2.3 — rational ℚ g2 zero-noise bridge (2026-12-18)

`RationalG2ZeroNoiseBridge.lean` proves the rational boundary shapes:

* zero external noise (`σ² = 0`): `descentStep h = -η g2`, with nonpositivity,
  the negated decrease `η g2`, and the `arithmeticDecrease` correction
  bookkeeping;
* `σ² = g²` (and `L = 1`): `descentStep h = -η (1 - η/2) g2`, the corrected
  smoothness shape, with the `L`-general form and a cross-check against
  `PerStepSmoothnessBridge.descentStep_eq_corrected_coefficient`;
* the gap is exactly `(η²L/2) g2` (and `(η²/2) g2` at `L=1`), with negative
  controls for `g² ≠ 0` and the degenerate `g² = 0` positive control.

Standalone build succeeds; root build 8394; `#print axioms` on the key
declarations reports only `[propext, Classical.choice, Quot.sound]`; no
`sorry`/`admit`/custom axiom. No Status changes; the matrix is unchanged.
Remaining: a real `deriv`/expectation/stochastic-process instantiation is
deliberately not claimed; the module is ℚ-only.

## Phase 2.4 — general real-valued L²-bounded martingale convergence (2026-12-18)

`L2MartingaleConvergence.lean` proves the general real-valued theorem: on a
probability space, a strongly adapted, integrable, real-valued martingale with a
uniform `L²` bound converges almost everywhere to a finite limit. It includes
the `L² → L¹` comparison, the main theorem, the zero-conditional-expectation
increment form, the increment form, and the trivial increment bound. Build:
standalone 8313, root 8395; `#print axioms` standard trio; no `sorry`/`admit`.

No Status changes; the matrix is unchanged. Deliberately not claimed:
`E`-valued/Banach or general `Lp`/p ≠ 2 martingale convergence; `L²`/`L¹`
limit-in-norm or limit-measurability identification; `L²` limit-in-`L²`; a
concrete stochastic process or Multi-Krum model. The `L²` bound is a hypothesis.
This is a general martingale input, not an SGD `L²`-limit theorem.

## Phase 2.5 — scoped Go float64/overflow/selection model (2026-12-18)

`GoFloatSemantics.lean` adds a scoped model: `F64` finite/`-Inf`/`+Inf`/`NaN`
with NaN-unordered comparisons, threshold overflow saturation, finite-score
cardinality/fail-closed selection, `sort_not_stable`, score-only selection, and
`separation_does_not_determine_selection`. Standalone build 8313; root 8396;
`#print axioms` standard trio (some use only `propext`/`Quot.sound`); no
`sorry`/`admit`.

No Status changes; the matrix is unchanged. Deliberately not claimed: full
IEEE-754/Go runtime, bit-exact `MaxFloat64`/rounding/subnormals/signed zero,
the actual Go ranking/`sort.Slice`, a Byzantine honesty/separation guarantee,
or a stochastic process. `B` is an explicit threshold, not a binary64 literal;
the real-valued core remains `MultiKrumSelectionRule` over `ℝ`.

## Phase 2.6 — scoped partials for the open runtime/process/expectation/L² items (2026-12-18)

Six additive modules were integrated into the aggregator:

- `GoRuntimeBoundary.lean` (1220 lines; 31 top-level declarations): scoped Go runtime contract and refinement/agreement with the finite real selection core under explicit comparator/threshold/cardinality hypotheses.
- `SelectionHonestySeparation.lean` (612 lines; 35 declarations): explicit honest/separated predicates, conditional row 19/42 selection-safety/minimizer/aggregate-bias theorems, and a separation-only obstruction.
- `SelectionStochasticProcess.lean` (354 lines; 24 declarations): scoped probability/filtration/selection process with adaptedness/integrability/conditional-expectation and martingale/a.e. corollaries.
- `NoiseBundleDerivation.lean` (418 lines; 18 declarations): explicit additive independent/bounded noise model and derived conditional-expectation bundle, plus additive-gradient packaging.
- `RationalEnvelopeExpectation.lean` (420 lines; 21 declarations): rational envelope arithmetic, canonical real cast, integral/average/variance bounds, and concrete `1/50` routes.
- `SGDLimitL2.lean` (696 lines; 28 declarations): `sgdNoise` martingale, L¹-from-L², `sgdNoise_tendsto_l2_of_l2Bdd` taking only `h_l2` with `UniformIntegrable` derived via `sgdNoise_uniformIntegrable_of_l2Bdd` (Doob `L²` orthogonality + completeness), the explicit-`hUI` corollary, an a.e. contrast, and L² Cauchy results.

Standalone builds pass (8313–8327 jobs); root build **8402 jobs**. `#print axioms` on 16 key declarations reports only the standard trio; no `sorry`/`admit`/custom axiom. No Status or matrix changes. Deliberately not claimed: full IEEE/Go runtime, actual Byzantine/runtime honesty, the actual Multi-Krum stochastic process, a full noise-bundle derivation, a rational-to-real instantiation, or an arbitrary-family/non-martingale SGD L² limit; for the martingale `sgdNoise` process the main theorem is `h_l2`-only via derived UI, with `hUI` retained only on the explicit corollary.

## Phase 2.7 — hypothesis reduction and runtime pin (2026-12-18)

- `SGDLimitL2.lean` (696 lines; 28 declarations): `sgdNoise_tendsto_l2_of_l2Bdd` takes only `h_l2`; `sgdNoise_uniformIntegrable_of_l2Bdd` derives `UniformIntegrable` for this martingale via Doob `L²` orthogonality + completeness; `sgdNoise_tendsto_l2_of_uniformIntegrable` is the explicit-`hUI` corollary; a.e. and L²-Cauchy results retained. Root build 8402; standard axiom trio; no `sorry`/`admit`/custom axiom.
- `internal/multikrum_runtime_pin_test.go` (282 lines): five fixed-vector Go tests pin finite ordering/index tie-break, strict order, `+Inf` score with six finite candidates selecting finite top-m, `<m` finite rejection, and squared-distance overflow rejection. `go test ./internal` passes. This is an empirical pin, not a machine-checked cross-language equality or a full IEEE/Go runtime claim; no production behavior changed.

No Status or matrix changes. Remaining: arbitrary-family/non-martingale SGD L² limit, full IEEE/Go runtime, actual Byzantine/runtime honesty, actual Multi-Krum process, full noise-bundle derivation, and rational-to-real instantiation.

## Phase 2.8 — L² (second-moment) noise-bundle reduction (2026-12-18)

- `NoiseBundleL2.lean` (381 lines; 18 top-level declarations): `L2NoiseModel` (`ξ`, measurability, `zeroMean`, `MemLp ξ 2 μ`, `∫ ξ² ≤ B²`, `indep`, `cond_le_ambient`) derives `integrable_of_L2`, `integrable_sq_of_L2`, `condExp_zero_of_indep`, `condExp_sq_le_bound_sq` via `condExp_indep_eq` on `ξ²`, `condExp_collapse`, `condExp_mul_eq_zero`; `additiveGradientL2`, `_integrable`, `_condExp_eq`, `_condExp_mul`; and `ConditionalExpectationBundleL2` + `ofL2NoiseModel`.
- Wired into `proofs/LeanFormalization.lean` after `NoiseBundleDerivation`. Standalone build 8313; root build **8403 jobs** (one more than 8402); 9 `#print axioms` key entries report only `[propext, Classical.choice, Quot.sound]`; no `sorry`/`admit`/custom axiom/unsafe.
- Reduction: the pointwise `|ξ| ≤ B` hypothesis is replaced by `MemLp ξ 2 μ` plus the integral bound `∫ξ² ≤ B²`; `0 ≤ B` is not needed because only `B²` appears. `MemLp` is explicit alongside the integral bound; deriving it solely from the integral inequality is left as a remaining API-side condition. Cross-term integrability, `gradF∘θ` integrability/measurability, `𝓕`-only collapse/pull-out, and no time-inhomogeneous `ℱ_t` remain explicit.
- No Status or matrix changes. Remaining: actual Multi-Krum `β`/process, full first-principles/actual noise bundle, time-inhomogeneous adaptation, objective integrability, and rational-to-real instantiation. This is a hypothesis reduction, not a closure of the full noise-bundle or deployment claims.

## Artifacts added in this phase

- `docs/CONVERGENCE_RESIDUAL_2026-12-17.md` (Stream A)
- `docs/research/claim_boundary_paper_outline.md` (Stream B)
- `CORRESPONDENCE_XMSS.md`, `internal/tpm/xsms_correspondence_test.go`,
  `internal/tpm/xmss_reset_test.go` (Stream C)
- `docs/REVIEW_BRIEF.md`, `docs/REVIEW_CHECKLIST.md`, `scripts/review_repro.sh` (Stream D)
- `docs/SCIENTIFIC_PLAN_PHASE1_STATUS.md` (this coordination record)

## CI follow-up (race job)

The `race` check initially failed: `-count=50` reused fixed node IDs and
package-level XMSS state across iterations (iteration 2 rejected index 0 as a
replay) and hit the 10m default test timeout under RSA-3072 keygen. Fixed with
the reset helper (`go test ./internal/tpm/ -count=50` passes, 452s) and changed
the job to `-count=10 -timeout 25m` with a 45m job timeout. CI on `c66d232a3`
was green at the final check: 34 success, 2 skipped, 0 failures, 0 pending
(`build-and-test` included). This docs-only follow-up does not change code or
tests.