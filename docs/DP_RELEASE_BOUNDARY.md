# DP Release Boundary Inventory

**Status:** design inventory, updated 2026-12-04. The recommended v1 path (`internal/dpwire`) is wired into `cmd/fl-aggregator` behind `FL_DP_ENABLED=1` (PR #503, `a95b26bb7`). This document inventories aggregation/release paths and identifies which can support a DP claim; it does not modify any production aggregation path.

**Scope:** `internal/federation/rpc_handler.go`, `internal/streaming_aggregator.go`, `internal/aggregator.go`, `internal/pyapi/api.go`, `cmd/fl-aggregator/main.go`, `cmd/orchestrator/aggregator.go`, `internal/batch/aggregator.go`, plus the accounting helpers `internal/federation/dp_tier_tracking.go`, `internal/rdp_accountant.go`, `internal/dp_config.go`, and the mechanism library `internal/dpmechanism`.

**DP accounting boundary (2026-12-25).** Any `achieved_epsilon` emitted by the r734 harness is a zCDP-derived total budget, not an exact `(epsilon, delta)` guarantee; q^2 is exact at q=1 and leading-order for small q, the budget uses an expected-n denominator while realized noise uses `n_used`, and Multi-Krum selection is data-dependent (the `2C/n` bound does not apply). See `docs/DP_ACCOUNTING_BOUNDARY.md`.

**Non-claims.** Nothing in this document asserts that the existing aggregation paths are differentially private. The ZK circuit proves a deterministic relation and is not a DP mechanism; the seeded 16-bit noise is a deterministic PRF output, not Gaussian DP noise. No production path currently combines (a) per-update clipping to a configured bound, (b) calibrated Gaussian/sampled-Gaussian noise, and (c) an accounting record tied to the same released statistic. The recommended v1 path is the new `internal/dpwire` fixed-participation helper, which is wired into `cmd/fl-aggregator`'s `POST /fl/dp/release` endpoint behind `FL_DP_ENABLED=1` since PR #503 (2026-12-04) — the single authoritative v1 DP release path.

---

## 1. Definition of a release

A **release** is any value that leaves the aggregator/coordinator boundary and is derived from one or more clients' updates, including the model update itself, a noisy update, a norm, a per-client update, a selection index, or a statistic computed from them. Logs and metrics are releases when they contain such values; this inventory flags the observable outputs of each path.

A path is a **DP release path** only if it satisfies all three:

1. every input to the released query is clipped to a published bound `C` (or the query's sensitivity is otherwise bounded);
2. the released query is a fixed function of the clipped inputs with a data-independent denominator and averaging set, plus noise from a known distribution calibrated to that query's L2 sensitivity;
3. one accounting step is recorded for the actual released query, before the release, with a fail-closed budget check.

A path that only records accounting, or only adds noise that is never released, is not a DP release path.

---

## 2. Path inventory

### 2.1 `internal/federation/rpc_handler.go` — child-to-parent RPC aggregation

| Field | Value |
|---|---|
| Entry | `AggregateLoop` → `bufferGradient` (key `round-<N>`) → ticker `aggregationTimeout` (default 5 s) → `flushPendingAggregations` |
| Modes | sync: one aggregate per round with `>= MinQuorumSize` gradients. async (`AsyncMode`): `flushAsync` collects every round within `stalenessWindow` (default 3) of the latest round and aggregates them together, then deletes those rounds. |
| Inputs | `GradientMessage.GradientData` from child nodes, keyed by round. `bufferGradient` drops the oldest round when `maxBufferSize` is exceeded. |
| Output | `GradientMessage{GradientData: mean, Norm}` passed to `aggregationCallback` (the comment says a coordinator forwards it to the parent tier; no callback caller is present in this tree). `simpleAggregate` returns the plain mean; `multiKrumAggregate` returns the mean of the Multi-Krum-selected subset. |
| Clip | **None.** No per-update norm bound is applied. |
| Noise | **None.** |
| Accounting | **None.** No accountant is constructed or read in this file. |
| Participation | `len(gradients)` in sync mode; `len(collected)` across all rounds in the staleness window in async mode. Both are data-dependent (which children responded, buffer overflow drops rounds, async mixes rounds). |
| Selection | Multi-Krum with `f = floor(ByzantineToleranceFrac * n)`, decremented while `n <= 2f+2`; if the constraint still fails, a plain mean fallback. Multi-Krum selection is data-dependent. |
| DP status | **Not DP.** No clipping, no noise, no accounting. The mean's sensitivity is unbounded without clipping; the selected-set mean has data-dependent sensitivity (see `docs/DP_SENSITIVITY_MULTIKRUM.md`). |

### 2.2 `internal/streaming_aggregator.go` — chunked streaming aggregation

| Field | Value |
|---|---|
| Entry | `RunAggregationLoop` → `IngestChunk` (buffers by node ID) → ticker `batchTimeout` → `flushPartialAggregation` |
| Inputs | `transport.GradientChunk` payloads, reassembled by `assembleGradientFromChunks`; incomplete assemblies are evicted after `TensorTimeoutSec`. |
| Output | **None observable as an aggregate.** `flushPartialAggregation` logs the selected count, scores, and epsilon, increments `totalGradients`, and deletes the processed assemblies. It never calls `aggregateGradients` (dead code) and never returns or emits a mean. |
| Clip | **None.** |
| Noise | **None.** |
| Accounting | **None.** The constructor creates an `RDPAccountant`, but `flushPartialAggregation` only reads `GetCurrentEpsilon()`; it never calls `RecordGaussianStep...` or any `Record`. The reported epsilon is the initial/zero ledger, not a cost of this flush. |
| Participation | `len(assemblies)` per flush, subject to `quorumSize` (`getTierQuorum`); data-dependent. |
| Selection | `applyMultiKrumFiltering(gradients, len/3)`: `MultiKrumSelect` when `n > 2f+2`, otherwise all updates. Data-dependent. |
| DP status | **Not DP, and not currently a release at all.** Even if the discarded mean were returned, it would have no clipping, no noise, and no accounting. Do not build a DP claim on this path. |

### 2.3 `internal/aggregator.go` — batch aggregation and accounting

| Field | Value |
|---|---|
| Entry | `ProcessGradientBatch(updates, totalNodes, opts)` (also `ProcessUpdates(activeNodes, totalNodes, gradNorm)`) |
| Inputs | Raw update vectors plus `BatchProcessingOptions`: `ByzantineF`, `MultiKrumM`, `SemiAsyncQuorum`, `HierarchicalGroupSize`, `WeightedTrimFraction`, `StalenessHalfLifeSec`, `BufferedWindowSize`, `UtilityTopFraction`, `EnableAsyncFallback`, `MinLivenessNodes`, and per-update ages/weights/utility scores. |
| Pipeline | Optional top-utility selection (`UtilityTopFraction`), buffered-window truncation (last N by input order), staleness decay weighting, per-update weight scaling, norm-based trimming (`WeightedTrimFraction`, keeps the smallest norms), hierarchical averaging (mean per group), then Multi-Krum (`ByzantineF`) with an optional norm-trim fallback, then `ProcessUpdates`. |
| Output | `BatchProcessingResult{InputCount, SelectedCount, ActiveNodes, LivenessNodes, MaxGradNorm, UsedMultiKrum, UsedFallback, EffectiveQuorum}`. **The aggregate vector is not returned.** The mean computed inside `MultiKrumAggregate` is discarded. This path is metrics/accounting-only; it does not release a model update. |
| Clip | **None.** No update is clipped to a configured `C`. `MaxGradNorm` is reported, not enforced. |
| Noise | **None.** No mechanism output is produced. |
| Accounting | `ProcessUpdates` calls `Accountant.RecordGaussianStepRDPWithSensitivity(a.DPSigma*a.Sensitivity, a.Sensitivity)` and then `CheckBudget`. With `NewAggregator`, `DPSigma` defaults to 0.5 and `Sensitivity` to `DPConfig.Sensitivity` (default 1.0). This records a Gaussian step with absolute sigma `DPSigma*Sensitivity` and sensitivity `Sensitivity`, but **no noise is added to any released value** and no clipping bounds the sensitivity. The recorded step is therefore not tied to the statistic this path computes. |
| Participation | `len(selected)` after top-utility, trimming, hierarchical grouping, and Multi-Krum; `ActiveNodes` is further capped by `EffectiveQuorum`. Data-dependent. The liveness guard passes `livenessNodes`, which is `max(activeNodes, MinLivenessNodes)`, and the recorded sensitivity does not depend on the observed count at all. |
| Selection | Top-utility by `ReliabilityScore/(1+LatencyMS/1000)`, norm trimming, hierarchical grouping, Multi-Krum, async fallback — all data-dependent. |
| DP status | **Accounting-only, not a DP release.** It consumes budget (if the accountant is wired to a budget) without applying a mechanism to the value it reports, and it does not release a vector. The `internal/aggregator_dp_test.go` test pins that sensitivity is passed into accounting; it does not establish a DP claim. |

### 2.4 `internal/pyapi/api.go` — Python API aggregation

| Field | Value |
|---|---|
| Entry | `AggregateUpdates(C.char)` → `aggregateUpdatesCore` → `internal.Aggregator.ProcessGradientBatch` |
| Inputs | JSON array of `{gradient, age_sec, reliability_score, latency_ms}` (or the wrapper object with `ByzantineF`, `MultiKrumM`, `SemiAsyncQuorum`, `HierarchicalGroupSize`, `WeightedTrimFraction`, `StalenessHalfLifeSec`, adaptive quorum fields, `BufferedWindowSize`, `UtilityTopFraction`, `EnableAsyncFallback`). |
| Admission | `MOHAWK_AGGREGATE_MAX_UPDATES` drops the oldest updates (keeps the last N). `MOHAWK_AGGREGATE_MAX_AGE_SEC` drops updates older than the threshold. These change the effective participant set before aggregation. |
| Output | A JSON map with `count`, `selected_count`, `active_nodes`, `effective_quorum`, `max_grad_norm`, `multi_krum`, `used_fallback`. **No aggregate vector is returned.** |
| Clip | **None** in this path (inherited from 2.3). |
| Noise | **None.** |
| Accounting | **One Gaussian step per call** via `ProcessGradientBatch` → `ProcessUpdates`, with the same unbacked parameters as 2.3. A call that returns only statistics still consumes budget. |
| Participation | `len(vectors)` after admission and after every selection in 2.3; data-dependent. The `totalNodes` argument is `max(len(vectors), 80)`, so the liveness/accounting context is also derived from the input count. |
| Selection | All of the options above; Multi-Krum and norm trimming are data-dependent. |
| DP status | **Not DP.** It returns metadata, not a model update, but it records accounting without a mechanism. It is both a non-DP path and a budget-leak path if callers treat it as aggregation. |

### 2.5 `cmd/fl-aggregator/main.go` — FL submit endpoint

| Field | Value |
|---|---|
| Entry | `POST /fl/submit` with `{node_id, grads}`; optional `Authorization: Bearer $FL_AGGREGATOR_AUTH_TOKEN` (if the token env var is unset, all requests are authorized). |
| Inputs | One client's gradient vector, bounded by `maxRequestBodyBytes` (1 MiB). |
| Processing | `verifyFormalByzantineCheck` requires both `FL_AGGREGATOR_TOTAL_NODES` and `FL_AGGREGATOR_MALICIOUS_NODES` and calls `tpm.VerifyByzantineResilience`. The vector is clipped to a **hardcoded `maxNorm = 10.0`**. |
| Output | HTTP 200 `{"status":"success","formal_check_pass":true}`. The clipped vector is discarded; nothing is stored, aggregated, or returned. |
| Clip | Hardcoded 10.0, per request, not tied to a configured `C` or accountant. |
| Noise | **None.** |
| Accounting | **None.** |
| Participation / selection | Single client per request; no cross-client aggregation. |
| DP status | **Not DP.** The clip is real but the release does not exist; the hardcoded bound is not a DP calibration. The missing-token default is an authentication risk, not a DP issue. |

> **2.5a DP release path (added 2026-12-04):** `POST /fl/dp/release` in `cmd/fl-aggregator/dp_wiring.go` mounts the `dpwire` fixed-participation helper behind `FL_DP_ENABLED=1` with a durable ledger. This is the one path that applies calibrated noise and records accounting; all other rows remain non-DP.

### 2.6 `cmd/orchestrator/aggregator.go` — regional shard buffer

| Field | Value |
|---|---|
| Entry | `NewRegionalAggregator`, `PushResult(data)` |
| Inputs | Opaque `[]byte` results from nodes. |
| Output | None; appends to an in-memory slice under a mutex. No aggregation, no export. |
| Clip / noise / accounting | None. |
| DP status | **Not a release path.** No production callers were found; it is a buffer stub. |

### 2.7 `internal/batch/aggregator.go` — ZK weight-update verification (simulation)

| Field | Value |
|---|---|
| Entry | `ProcessRound(mode)` from `cmd/simulate/main.go` and tests. |
| Inputs | `Config{TotalNodes, HonestNodes, MaliciousNodes, RedundancyFactor}`, optional `WeightProof`/`WeightStatement`, `GradientCommitment`/`GradientProof`, or the legacy empty-proof baseline (requires `MOHAWK_ALLOW_LEGACY_ATTESTATION=1`). |
| Processing | Verifies TPM BFT resilience, builds an HVA plan, and verifies a Groth16 weight-update proof (or the legacy data-commitment/empty-proof baselines). The circuit proves a deterministic relation: the model hash chain over gradients, `sum(gradients^2) <= GradNormBound^2`, `sum(noise^2) <= NoiseNormBound^2`, and the update hash over `gradients + noise` plus the dataset commitment. |
| Output | `Verified`/`FilteredCount` and metrics. No model update is released here. |
| Clip / noise | The circuit has norm bounds and a noise-norm bound, but the noise is the deterministic seeded PRF, not sampled DP noise; there is no clipping of client updates by this code and no calibrated Gaussian noise. |
| Accounting | **None.** No accountant, no epsilon ledger. `DPEpsilon` and `NoiseNormBound` are public inputs/metadata, not a DP proof. |
| DP status | **No DP.** The circuit is a deterministic integrity/binding proof; the seeded noise is not Gaussian. This is the circuit-side perimeter documented in `docs/ZK_CLARITY_DP_BOUNDARY.md`. |

### 2.8 Accounting-only helpers (not release paths)

- **`internal/federation/dp_tier_tracking.go` — `DPTierTracker.RecordAggregation` / `CoordinatorWithDP.RecordAggregation`:** takes `gradientCount`, `samplingRate`, `noiseMagnitude`, and `sensitivity`, builds a `SampledGaussian`, and records one step in the global accountant (authoritative) plus a per-tier sub-ledger with a 100-epsilon cap. It does **not** clip or add noise. The tier sub-ledger is reporting-only: a tier-cap breach is logged and does not roll back the global record, so the two ledgers can diverge. Constructor defaults (`noiseMagnitude = 0.001`, `sensitivity = 1.0`) are placeholders. This is an accounting API, not a mechanism; nothing in-tree calls it after an actual release.
- **`internal/rdp_accountant.go`:** the RDP ledger primitive (`RecordStep`, `RecordGaussianStepRDPWithSensitivity`, `CanRecordRDP`, `GetCurrentEpsilon`). Not a release path.
- **`internal/dpmechanism`:** Gaussian/sampled-Gaussian mechanisms, calibration, and the accountant. Not wired to any production release path as of this spike.
- **`internal/dp_config.go`:** environment configuration. `TargetEpsilon` is hardcoded to 2.0 (`MOHAWK_DP_TARGET_EPSILON` is not read); `Sensitivity` defaults to 1.0; `Min/MaxEpsilon` are loaded but the aggregator uses `TargetEpsilon` as the ledger max. These are configuration hazards, not mechanisms.

---

## 3. Cross-cutting findings

1. **No production path has clipping + noise + accounting on the same released value.** The only per-update clip is the hardcoded 10.0 in `cmd/fl-aggregator/main.go`, and that vector is discarded. The only accounting steps are in `internal/aggregator.go` (unbacked by a mechanism) and `dp_tier_tracking.go` (parameter-driven, not tied to a mechanism).
2. **No production path has a fixed participation denominator.** `internal/aggregator.go` and the RPC/streaming paths all use observed counts or data-dependent selections. `internal/pyapi/api.go` additionally truncates the oldest updates and applies an age filter before counting.
3. **The only noise in the repository outside `internal/dpmechanism` is the deterministic seeded PRF noise in the ZK circuit.** It is not sampled DP noise and does not compose with the accountant.
4. **The accountant's reported epsilon includes the conversion term at all times**, even with zero steps: `epsilon = RDP_total + log(1/delta)/(alpha-1)`. A fresh ledger therefore reports `log(1/delta)/(alpha-1)` (1.2792 for delta=1e-5, alpha=10), not 0. Budget checks are against the converted total including this floor. This is consistent with `internal/dpmechanism` and `Plan`, but it means "epsilon budget" is not "additional epsilon per step"; the policy docs must state it.
5. **Multi-Krum and the other selections are data-dependent.** They are appropriate as non-DP robustness tools but cannot be combined with the 2C/n fixed-participation bound. See `docs/DP_SENSITIVITY_MULTIKRUM.md`.
6. **The Python API consumes budget without returning a model update.** Any deployment that calls `AggregateUpdates` for diagnostics will burn RDP budget on a call that releases nothing; conversely, a deployment that also aggregates elsewhere may double-count the same data. This needs an explicit policy decision before wiring.

---

## 4. Recommended v1 authoritative DP path

Use the new `internal/dpwire` fixed-participation release as the only path that may carry a DP claim:

- Fixed roster size `n` (protocol constant), per-update L2 clip `C`, and a released statistic that is either the fixed-denominator mean `(1/n)Σ clip(g_i)` or, when a roster cannot be pinned, the sum `Σ clip(g_i)` with no data-dependent denominator.
- One Gaussian or Poisson-sampled-Gaussian step with sensitivity `2C/n` (mean, replace-one), `C/n` (mean, add-remove), `2C` (sum, replace-one), or `C` (sum, add-remove); the helper derives these and the ledger computes the RDP and records exactly one step.
- One append-only ledger record per release, checked and committed atomically; budget exhaustion, ledger-full, invalid input, non-finite input, or RNG failure returns an error and no vector.
- No data-dependent selection: Multi-Krum, top-utility, norm trimming, adaptive quorum, and async round mixing are excluded from the DP path by `SelectionMultiKrum`/validation. If Byzantine robustness is required, use the analyzed fixed-partition median-of-means alternative or the conservative `2C` wrapper documented in `docs/DP_SENSITIVITY_MULTIKRUM.md`; do not claim the `2C/n` bound.
- One release per round per data set. If the same client updates are released more than once (retries, diagnostics, multiple tiers), each release is a separate composition step and must be accounted; retries after a failed release must not silently double-count because the failed call committed nothing.

Migration notes per path:

- **RPC/streaming:** replace the mean with the dpwire helper only after pinning the roster, adding a configured `C`, adding noise, and routing the ledger; the current Multi-Krum path should be labeled non-DP until then. Async mode mixes rounds and must be excluded from a per-round DP claim (or modeled as its own query with a documented sensitivity).
- **`internal/aggregator.go` / pyapi:** these currently return metadata, not vectors. If they are to become DP release paths, they must return the vector, clip it, add noise, and record one step; the existing accounting call must be removed or replaced by the dpwire ledger to avoid double counting. The admission filters (`maxUpdates`, `maxAgeSec`) must be pinned or accounted as part of the query.
- **FL submit:** the hardcoded 10.0 clip is not a DP `C`; either configure it as `C` with the dpwire helper and a ledger, or leave the endpoint non-DP and label it.
- **ZK/batch:** keep the "circuit is not DP" boundary. If a DP claim is wanted for a weight update, the DP mechanism must be the producer of the noise and the ledger must record the release; the circuit's `DPEpsilon`/`NoiseNormBound` remain metadata and a norm cap, not proof.

---

## 5. Residual risks

- The dpwire helper trusts the integrator's `Sensitivity` override and the operational pinning of `n` and `C`; it does not verify the roster, the client identity mapping, or that no other release of the same data occurs.
- The in-memory `AccountantLedger` is not durable; production should implement `Ledger` with a single-writer, append-only, fsynced log. A lost ledger loses the audit trail and the budget state.
- The sampled-Gaussian accountant's non-integer/large-alpha fallback is the unamplified Gaussian RDP (a valid but loose bound); the spike uses alpha=10.
- No independent audit, multi-host ledger test, or production calibration has been performed. The mechanism is unit-tested, not field-validated.
- The dpmelemetry/privacy claim is only as strong as the exclusion of all other releases (logs, metrics, selection counts, norms, per-client data). This inventory identifies the existing paths that must be kept out of the DP perimeter or accounted.