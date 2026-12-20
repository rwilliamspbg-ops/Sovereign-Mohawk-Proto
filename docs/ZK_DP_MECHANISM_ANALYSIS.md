# ZK Differential-Privacy Mechanism Analysis

> **Status:** the mechanism layer is implemented and validated locally; production wiring shipped 2026-12-04 (PR #503). Independent audit and multi-host evidence remain open. This document is a mechanism analysis, not a formal security proof and not an empirical privacy audit.
>
> **Last updated:** 2026-12-03
>
> **Scope:** `internal/dpmechanism` (Gaussian and Poisson-sampled-Gaussian mechanisms, RDP accountant, calibration) and its integration in `internal/federation` (per-tier/global accountant and coordinator DP wrapper) and `internal/aggregator` (sensitivity-aware accounting).
>
> **Non-goals:** the ZK circuit, Groth16 setup, witness generation, and the seeded-noise model are outside this document. They are covered by `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` and `docs/ZK_CLARITY_DP_BOUNDARY.md`.

## 1. Why a separate mechanism analysis

The production `zkprover.GnarkProver` proves a deterministic relation. It does not sample Gaussian or Laplace noise, so it cannot be a differential-privacy (DP) mechanism. Any DP claim must come from a separate mechanism that:

- defines an adjacency relation and the L2 sensitivity of the released query;
- adds noise from a known distribution at a calibrated scale;
- accounts the actual released queries with a composable accountant;
- fails closed when the budget would be exceeded.

This document specifies that layer. It does not change the circuit, the witness, or the proof statement. The circuit remains a deterministic proof of the model transition; the mechanism remains a separate component.

## 2. Threat model and trust assumptions

### 2.1 What the mechanism is meant to protect

The mechanism is intended to reduce what can be inferred about an individual client's update from a released noisy aggregate: membership inference, simple gradient-inversion attempts, and linkage across rounds, to the extent the DP guarantee and the accounting cover the actual release.

### 2.2 Trust assumptions

The mechanism assumes:

- a trusted curator/aggregator that releases the noisy aggregate and does not release other raw statistics;
- clients' updates are clipped according to the documented rule before the released query is formed;
- the noise is sampled from the stated distribution (Gaussian or Poisson-sampled Gaussian) and is independent across steps;
- the accountant's sensitivity, delta, alpha, sampling rate, and budget are configured correctly and match the actual released query;
- the curator's RNG and state are not compromised;
- the ZK circuit's proof is sound for the transition it proves (a separate assumption, not established by this mechanism).

### 2.3 What the mechanism does not cover

- Compromised clients that send malformed data or exploit the aggregator's validation; the mechanism clips the vector it receives, but it does not repair a malformed aggregation.
- Side channels, timing, memory access, and metadata leakage.
- Differential privacy of the circuit itself. The seeded 16-bit noise is deterministic given the seed and is not DP noise.
- Collusion between the curator and a client, or a compromised curator that can choose the released statistic.
- Any statistic other than the noisy aggregate released through the configured mechanism.

A DP claim is about the released noisy aggregate. If the system releases gradients, norms, per-client updates, or intermediate values outside the mechanism, those releases are not covered.

## 3. Mechanism

### 3.1 Clipping and sensitivity

The mechanism clips each released update to an L2 bound `C`:

```
clip(g) = g * min(1, C / ||g||)
```

The L2 sensitivity depends on the adjacency relation:

| Relation | Sum over clients | Average over a fixed `n` |
|---|---|---|
| Replace-one (one client's update replaced by another) | `2C` | `2C/n` |
| Add/remove (one client added or removed) | `C` | `C/n` |

The average sensitivity assumes a fixed denominator. If `n` is data-dependent (for example, the number of clients that participate in a round), the average's sensitivity is not `C/n`; use the sum, a fixed denominator, or a sensitivity analysis that accounts for the data-dependent denominator.

The integrator owns the sensitivity value. `dpmechanism.Config` derives it from `ClipNorm` and `Adjacency` when `Sensitivity` is zero: `2*ClipNorm` for replace-one and `ClipNorm` for add-remove. `Config.Sensitivity` overrides the derivation, and the integrator must set it to the exact sensitivity of the query it actually releases. The same rule applies to `DPConfig.Sensitivity` in `internal/aggregator`; its default of `1.0` preserves the historical unit-sensitivity behavior, so integrators must set `MOHAWK_DP_SENSITIVITY` for production. The mechanism does not inspect the data to verify the sensitivity.

### 3.2 Gaussian mechanism and RDP

The mechanism adds independent Gaussian noise with absolute standard deviation `sigma = noiseMultiplier * sensitivity` to each coordinate of the released update.

For the Gaussian mechanism with L2 sensitivity `Delta` and absolute noise `sigma`, the Rényi divergence of order `alpha > 1` is:

```
RDP_alpha = alpha * Delta^2 / (2 * sigma^2)
```

The accountant converts a cumulative RDP ledger to `(epsilon, delta)` at the configured order:

```
epsilon = RDP_total + log(1/delta) / (alpha - 1)
```

The implementation accumulates RDP, not epsilon, so the conversion is applied once at the end rather than after every step. Composition is additive in RDP; the final conversion is a single fixed term at the configured alpha.

The simple Gaussian-mechanism calibration `sigma = Delta * sqrt(2 ln(1.25/delta)) / epsilon` is a sufficient condition under its own assumptions. This implementation uses the RDP accountant and the sampled-Gaussian formulas below; it does not use the simple calibration as the accounting bound. The two are related but not interchangeable, and the code comments should be read with that distinction.

Calibration (`Plan.Sigma`) searches for the smallest `sigma` such that:

```
steps * RDP_alpha(sigma) + log(1/delta) / (alpha - 1) <= targetEpsilon
```

The plan and the runtime accountant must use the same sensitivity, delta, alpha, sampling rate, and step count; the prototype asserts this equality.

### 3.3 Poisson-sampled Gaussian

For a Poisson subsampling rate `q` (each client/update included independently with probability `q`), the sampled Gaussian mechanism's RDP uses the Mironov et al. formula. For integer `alpha >= 2`, the implementation evaluates:

```
RDP_alpha = 1/(alpha-1) * log( sum_{k=0}^{alpha} C(alpha,k) q^k (1-q)^(alpha-k)
                                  exp( k(k-1) * Delta^2 / (2 sigma^2) ) )
```

in the log domain with `lgamma` for numerical stability. The `alpha = 2` closed form is:

```
RDP_2 = log( 1 + q^2 * (exp(Delta^2 / sigma^2) - 1) )
```

The test `TestSampledGaussianAlpha2MatchesClosedForm` pins the implementation to that closed form. `Rate == 1` reduces to the Gaussian mechanism.

For non-integer `alpha` or integer `alpha > 1024`, the implementation falls back to the unamplified Gaussian RDP. Subsampling cannot increase RDP, so the unamplified bound is a valid (loose) upper bound. The fallback is documented and tested (`TestSampledGaussianNonIntegerUsesUnamplifiedBound`, `TestSampledGaussianLargeAlphaFallsBack`). The production configuration uses `alpha = 10`, which is inside the exact integer range.

If the actual sampling is not Poisson with the configured rate (for example, without-replacement sampling or a client-level join), the accountant's rate may not match the actual mechanism. The integrator must use the sampling model that matches the implementation.

### 3.4 Accountant and budget

`dpmechanism.Accountant` wraps the existing `internal.RDPAccountant`:

- `Record(mechanism)` evaluates the mechanism's RDP at the accountant's alpha, pre-checks with `CanRecordRDP`, and records only if the projected converted epsilon is within the budget. A failed step consumes no budget.
- `RecordGaussian(sensitivity, noiseMultiplier)` is a fast path with the same pre-check; it computes `RDP = alpha * sensitivity^2 / (2 * sigma^2)` where `sigma = sensitivity * noiseMultiplier`, and delegates to `internal.RDPAccountant.RecordGaussianStepRDPWithSensitivity`.
- `Epsilon`, `Check`, `Steps`, `MaxEpsilon`, and `Inner` provide diagnostics and the existing trace sink.
- The accountant is safe for concurrent use; the wrapper's step counter is guarded by a mutex.

`internal.RDPAccountant` gained:

- `RecordGaussianStepRDPWithSensitivity(sigma, sensitivity)`, which computes `alpha * sensitivity^2 / (2 sigma^2)` and records it. The existing unit-sensitivity `RecordGaussianStepRDP(sigma)` remains as a thin wrapper with sensitivity 1.0, preserving callers.
- `CanRecordRDP(stepRDP)`, which reports whether adding the step would keep the converted total within the budget without mutating the ledger. This is the pre-check used by the new wrapper and by the tier tracker.
- `epsilonForRDP`, extracting the conversion used by `GetCurrentEpsilon` so the pre-check and the reported value use the same formula.

`internal/federation.DPTierTracker` records each aggregation in:

- a per-tier accountant (a 100 epsilon reporting sub-ledger), and
- a global accountant with the configured global budget.

The global ledger is authoritative. If a per-tier cap is breached, the step is not rolled back and the breach is logged as reporting-only. This is a deliberate design choice: per-tier caps are diagnostic, not an additional privacy boundary. `GetGlobalStats` exposes `total_aggregations`, `global_epsilon`, `tier_epsilon`, `budget_exhausted`, and `num_tiers`; `GetTierStats` exposes per-tier aggregation count and epsilon.

`CoordinatorWithDP` wraps a `Coordinator`, records `RecordAggregation(gradientCount)` with the configured tier ID, sampling rate, noise magnitude, and sensitivity, and exposes `GetDPStats` and `MonitorDPBudget`. `SetDPSensitivity` rejects non-positive values; `SetDPParameters` rejects rates outside `(0,1]` and non-positive noise. The constructor defaults (`noiseMagnitude = 0.001`, `sensitivity = 1.0`) are placeholders; production must configure both before recording.

`internal/aggregator.Aggregator` now records its Gaussian step with the configured sensitivity:

```
a.Accountant.RecordGaussianStepRDPWithSensitivity(a.DPSigma*a.Sensitivity, a.Sensitivity)
```

`DPConfig.Sensitivity` defaults to `1.0`, so existing integrators see the old unit-sensitivity accounting unless they set `MOHAWK_DP_SENSITIVITY`.

## 4. Implementation map

| File | Responsibility |
|---|---|
| `internal/dpmechanism/noise.go` | Gaussian sampler, distribution validation, noise generation |
| `internal/dpmechanism/gaussian.go` | Gaussian mechanism, RDP closed form, epsilon conversion |
| `internal/dpmechanism/sampled.go` | Sampled Gaussian, exact integer-alpha formula, documented fallbacks |
| `internal/dpmechanism/accountant.go` | Accountant wrapper, step count, budget pre-check, Gaussian fast path |
| `internal/dpmechanism/plan.go` | Calibration plan, binary-search sigma, plan epsilon/mechanism |
| `internal/dpmechanism/mechanism.go` | Operational `Step`: clip, noise, account, fail closed |
| `internal/dpmechanism/clipping.go` | `ClipVector` |
| `internal/dpmechanism/config.go` | Config validation, adjacency, sensitivity derivation |
| `internal/dpmechanism/doc.go` | Package documentation |
| `internal/rdp_accountant.go` | Existing accountant; sensitivity-aware recording, `CanRecordRDP`, conversion extraction |
| `internal/aggregator.go` | Sensitivity-aware Gaussian recording using `DPConfig.Sensitivity` |
| `internal/federation/dp_tier_tracking.go` | Per-tier/global accountants, `CoordinatorWithDP`, budget monitor |
| `internal/dpmechanism/*_test.go` | Mechanism, Gaussian, sampled-Gaussian, plan, accountant, prototype tests |
| `internal/federation/dp_tier_tracking_test.go` | Tier tracker, coordinator, monitor, DP stats tests |
| `internal/aggregator_dp_test.go` | Aggregator sensitivity-accounting test |
| `docs/ZK_DP_MECHANISM_ANALYSIS.md` | This document |

## 5. Invariants and fail-closed behavior

- A step is recorded only after the mechanism's RDP is finite and non-negative and the projected converted epsilon is within the budget.
- A failed step returns a nil output and an error; it does not increment the accountant's step count or consume budget.
- Invalid configuration (non-positive or non-finite sensitivity/noise/rate/budget, delta outside `(0,1)`, alpha `<= 1`, unknown adjacency) is rejected at construction.
- The accountant requires `alpha > 1` and `delta` strictly between 0 and 1; the conversion divides by `alpha - 1`.
- The accountant and `Mechanism.Step` are safe for concurrent use; `Step` serializes the budget check, clipping, noise sampling, and accounting so a failed step cannot race ahead of the ledger.
- The global ledger is authoritative. Per-tier cap breaches are logged, not rolled back and not used to reject a global-accepted step.
- The plan and the accountant must agree on sensitivity, delta, alpha, rate, and step count. The prototype asserts this to `1e-9`.
- The mechanism does not infer sensitivity from the data, does not verify that the integrator's aggregation matches the stated rule, and does not prove that the circuit's seeded noise is DP. Those are integrator and design responsibilities.

## 6. Validation and evidence

### 6.1 Test matrix

| Area | Tests |
|---|---|
| Gaussian mechanism | `TestGaussianRDPMatchesClosedForm`, `TestGaussianEpsilonConversion`, `TestGaussianNoiseMultiplier`, `TestGaussianRejectsInvalidParams`, `TestGaussianRejectsInvalidAlpha` |
| Sampled Gaussian | `TestSampledGaussianAlpha2MatchesClosedForm`, `TestSampledGaussianRateOneEqualsGaussian`, `TestSampledGaussianNonIntegerUsesUnamplifiedBound`, `TestSampledGaussianLargeAlphaFallsBack`, `TestSampledGaussianRejectsInvalidRate`, `TestSampledGaussianRejectsInvalidAlpha` |
| Calibration | `TestPlanPlainGaussianMatchesClosedForm`, `TestPlanSampledAmplifies`, `TestPlanTightTargetRequiresMoreNoise`, `TestPlanRejectsInvalidPlans`, `TestPlanRejectsTargetBelowConversion` |
| Accountant | `TestAccountantRecordsAndChecksBudget`, `TestAccountantMatchesExistingAccountant`, `TestAccountantRejectsInvalidMechanisms`, `TestAccountantConcurrentRecords`, `TestAccountantConcurrentDoesNotOverbook` |
| Mechanism | `TestMechanismStepClipsAddsNoiseAndAccounts`, `TestMechanismRejectsDimensionMismatch`, `TestMechanismBudgetFailClosed`, `TestMechanismRejectsInvalidConfig`, `TestMechanismSensitivityDerivationAndOverride`, `TestMechanismConcurrentSteps` |
| Tier tracker | `TestNewDPTierTrackerStartsAtZero`, `TestRecordAggregationEnforcesConfiguredGlobalBudget`, `TestRecordAggregationAccumulatesEpsilon`, `TestRecordAggregationPerTierIsolation`, `TestRecordAggregationRejectsInvalidParameters`, `TestGetTierStatsReflectsRecordings`, `TestRecordAggregationEpsilonDependsOnNoiseAndSampling`, `TestCoordinatorWithDPRecordsThroughTracker`, `TestGetDPStatsAfterRecordings`, `TestGetDPStatsAfterRejectedAggregation`, `TestMonitorDPBudgetHonorsContextCancellation`, `TestMonitorDPBudgetRunsTicksWithoutPanic`, `TestRecordAggregationWithoutTracker` |
| Coordinator config | `TestSetDPParametersValidatesInput`, `TestSetDPSensitivityValidatesInput` |
| Aggregator | `TestAggregatorUsesSensitivityInAccounting` |

All tests in the DP packages pass locally. The full `go test ./internal/...` run passes, as does the RDP/DP selection in `./test`. The results are in this worktree's test output; the PR CI run is the authoritative result for the pushed commit.

### 6.2 Prototype accounting check

`TestPrototypeEndToEndAccounting` is the central-DP-SGD prototype called for by the boundary document:

- dimension 8, per-client clip `C = 1`, 100 clients, 50 rounds, Poisson rate `q = 0.2`, `delta = 1e-5`, target `epsilon = 2`, RDP order `alpha = 10`;
- replace-one sensitivity of the average: `2C/n = 0.02`;
- calibrated absolute noise `sigma = 0.07916837629092013`;
- plan epsilon `1.999999999997224`, accountant epsilon `1.999999999997224`, 50 steps, equality within `1e-9`.

The prototype simulates per-client clipping, averaging, and Gaussian noise calibrated for the sampled Gaussian mechanism. It is an accounting check: it does not estimate empirical privacy loss, does not run an attack, and does not turn the ZK circuit into a DP mechanism. The test uses a deterministic non-cryptographic reader only to make the run reproducible; production uses `crypto/rand`.

### 6.3 Reproduction

```bash
go test ./internal/dpmechanism -count=1
go test ./internal/federation -count=1
go test ./internal -run 'TestAggregatorUsesSensitivityInAccounting' -count=1
go test ./internal/... -count=1
go test ./test -run 'RDP|Accountant|DP' -count=1
```

### 6.4 What the tests do not prove

- No formal proof of the RDP formula or the accountant arithmetic in Lean/Coq. The formulas are tested against closed forms and properties; the existing `internal.RDPAccountant` has its own audit status, which this change does not re-audit.
- No empirical privacy attack or membership-inference evaluation.
- No multi-host/WAN evidence; the prototype is single-host and synthetic.
- No production calibration for a specific model, dataset, or aggregation rule.
- No end-to-end FL training integration; the prototype is a central-DP-SGD accounting simulation. The production training/aggregation path must call the mechanism with the true sensitivity and sampling model.
- No claim that the ZK circuit or its seeded noise is DP. It is not.

## 7. Residual risks and non-claims

- **Sensitivity misconfiguration is the main practical risk.** The mechanism trusts the integrator's `Sensitivity`/`DPConfig.Sensitivity`; a wrong value changes the noise scale and the accounting silently. The doc and tests pin the derivation for the supported cases but cannot verify a production integrator's rule.
- **Per-tier caps are reporting-only.** The global ledger is authoritative. If a per-tier cap is meant to be enforced, it is not implemented.
- **Coordinator defaults are placeholders.** `noiseMagnitude = 0.001` and `sensitivity = 1.0` are not production-safe by themselves; production must call `SetDPParameters` and `SetDPSensitivity`.
- **The monitor is advisory.** `MonitorDPBudget` logs and warns at a hardcoded 1.5 of a 2.0 default; it does not block or own the budget.
- **`DPConfig.TargetEpsilon` is hardcoded to 2.0** and is not environment-configurable, while `Sigma`, `Sensitivity`, `Delta`, `MinEpsilon`, `MaxEpsilon`, and `Adaptive` are. This is a deployment constraint for deployments that need a different target.
- **The sampled-Gaussian exact formula is implemented for integer alpha up to 1024.** Outside that range the unamplified bound is used. Production uses `alpha = 10`, inside the exact range.
- **The existing accountant is reused.** The new code adds sensitivity-aware recording and a pre-check; it does not re-audit the existing `internal.RDPAccountant` arithmetic or its trace sink.
- **The circuit is unchanged.** The seeded 16-bit noise remains deterministic given the seed. It is not Gaussian/Laplace noise and is not DP. The mechanism layer is separate and is not wired into the ZK proving path.
- **No independent audit or WAN evidence.** Local unit tests and a synthetic prototype are not an audit or a deployment evaluation.
- **No formal proof of the mechanism's RDP implementation beyond tests.** The formulas are standard, but the implementation is not machine-checked in this change.

## 8. Traceability and relationship to the circuit and boundary document

| Surface | Role | DP claim |
|---|---|---|
| `ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` | Groth16/seeded circuit; deterministic transition proof | None. The circuit does not sample DP noise. |
| `ZK_CLARITY_DP_BOUNDARY.md` | Decision criteria for separating the circuit from the mechanism | The circuit remains non-DP; the mechanism is separate. |
| `ZK_DP_MECHANISM_ANALYSIS.md` | This document | The mechanism layer's design, accounting, and limits. |
| `internal/dpmechanism` | Gaussian/sampled-Gaussian mechanisms and calibration | Mechanism-level RDP accounting; not a circuit proof. |
| `internal/rdp_accountant.go` | Existing accountant; sensitivity-aware recording and pre-check | Existing accountant behavior plus the new API. |
| `internal/federation/dp_tier_tracking.go` | Per-tier/global accountant and coordinator wrapper | Per-tier reporting plus an authoritative global ledger. |
| `internal/aggregator.go` | Aggregation accounting | Sensitivity-aware Gaussian recording. |

The boundary document's criteria are about not letting the circuit's deterministic noise be described as DP. This analysis does not change that boundary; it implements the mechanism layer that the boundary document leaves separate.

## 9. Change log and next steps

Included in this change:

- sensitivity-aware RDP recording (`RecordGaussianStepRDPWithSensitivity`) and a non-mutating budget pre-check (`CanRecordRDP`);
- `internal/dpmechanism` with Gaussian, Poisson-sampled Gaussian, calibration, accountant, operational step, clipping, and configuration;
- tier-level accounting with a global ledger and reporting sub-ledgers;
- `CoordinatorWithDP`, `SetDPParameters`, `SetDPSensitivity`, and `MonitorDPBudget`;
- sensitivity-aware `Aggregator` accounting driven by `DPConfig.Sensitivity`;
- tests and this analysis document.

Remaining before the mechanism can be called production DP:

1. Wire the mechanism into the actual training/aggregation loop with the true per-client clipping, averaging, and sampling model; add an end-to-end integration test with a real training loop. (The fl-aggregator `POST /fl/dp/release` endpoint shipped 2026-12-04 via PR #503; this item now covers real training-loop integration, independent audit, and multi-host evidence.)
2. Calibrate production noise and document the released statistic, the sensitivity, the sampling model, and the per-round/global budget in a DP policy.
3. Independent audit of the mechanism, the accountant integration, and the production wiring.
4. Multi-host/WAN evidence and a deployment-specific calibration.
5. If the project requires machine-checked accounting, develop the accountant/formula in Lean or an equivalent proof assistant; the current validation is tests plus closed-form checks.
6. Revisit the circuit-side boundary only if the circuit's noise model changes; it does not inherit the mechanism's guarantee.