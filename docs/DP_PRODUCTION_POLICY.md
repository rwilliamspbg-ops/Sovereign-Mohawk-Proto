# DP Production Policy (Draft)

**Status:** draft for review. This policy governs any release that may carry a differential-privacy claim in Sovereign-Mohawk. It is written for the `internal/dpwire` fixed-participation path and is intentionally stricter than the current production code, which has no path that satisfies all of its requirements. Nothing here authorizes a DP claim for the existing RPC, streaming, batch, pyapi, FL-submit, or ZK paths; see `docs/DP_RELEASE_BOUNDARY.md`.

**Owner:** Privacy/aggregation owner (TBD). **Reviewers:** cryptography, platform, and the auditor named in the PR that adopts this policy. **Effective date:** upon approval, not before.

---

## 1. Purpose and scope

This policy defines what may be released, what sensitivity and mechanism may be used, how the run-level budget is enforced, and how failures are handled. It applies to every code path that derives a value from client updates and sends it outside the aggregator/coordinator boundary, including model updates, norms, per-client data, selection indices, and logs/metrics containing such values.

It does not apply to values that contain no client-update information (for example, a liveness counter or a proof of a deterministic transition that binds no update), but those determinations must be documented per path. The ZK circuit is a deterministic integrity proof and is not a DP mechanism; this policy does not change that boundary.

---

## 2. Definitions

- **Release:** any value derived from client updates that leaves the aggregator/coordinator boundary, directly or indirectly (including a model update, a noisy statistic, a norm, a selection index, or a log/metric containing them).
- **Roster (`n`):** the fixed set of client slots and the fixed denominator used by the release. The roster and the slot-to-client mapping must be fixed by protocol, not chosen from the update values.
- **Clip bound (`C`):** the published per-update L2 bound. Every update entering the query is clipped to `C`.
- **Sensitivity:** the L2 maximum change in the released query from one neighboring dataset under the declared adjacency (replace-one or add/remove).
- **Mechanism:** the Gaussian or Poisson-sampled-Gaussian mechanism that adds noise calibrated to the sensitivity.
- **Ledger:** the single authority for the run-level privacy budget and the append-only audit record of each released step.
- **Run:** the logical training/aggregation run or tenant partition for which one budget is enforced. The run boundary must be fixed before the first release.

---

## 3. Permitted released statistic

The v1 permitted release is one of:

1. **Fixed-participation mean:** `(1/n) * sum_i clip(g_i) + noise`, where `n` is the fixed roster size and missing slots contribute zero.
2. **Fixed-participation sum:** `sum_i clip(g_i) + noise`, with no data-dependent denominator. Use this when a fixed roster cannot be pinned; the sensitivity is `2C` (replace-one) or `C` (add/remove), independent of `n`.

The following are **not** permitted on a DP path without a separate sensitivity analysis and approval:

- dividing by the observed count or any data-dependent denominator;
- Multi-Krum, top-utility, norm trimming, adaptive quorum, or any other selection whose membership depends on update values;
- mixing gradients from multiple rounds or participation windows unless the combined query and its sensitivity are analyzed and the ledger records it as one step;
- releasing per-client updates, per-client norms, selection indices, or selection scores;
- releasing the same underlying data twice under different statistics without accounting for the composition.

The released value must be the only value derived from the same data in that round. If the product needs a norm or a diagnostics value, it must be either non-responsive to the data (for example, a bound, not an observed norm) or a separately accounted release.

---

## 4. Sensitivity and mechanism

### 4.1 Sensitivity table

| Release | Replace-one | Add/remove |
|---|---|---|
| Fixed mean, roster `n` | `2C/n` | `C/n` |
| Fixed sum | `2C` | `C` |

The integrator must use the exact sensitivity of the query actually released. The `internal/dpwire` helper derives the table values when `Sensitivity` is zero; an explicit override is trusted and must be justified in the change proposal. The following are not acceptable: using the observed count as `n`; using a sensitivity derived for a different aggregation rule (weighted mean, hierarchical grouping, trimmed mean); or using `C` instead of `2C` under replace-one adjacency without a proof.

### 4.2 Mechanism parameters

- **Distribution:** Gaussian or Poisson-sampled-Gaussian. The seeded 16-bit PRF noise in the ZK circuit is not a DP mechanism and may not be used as DP noise.
- **Noise multiplier:** `sigma / sensitivity`, where `sigma` is the absolute standard deviation per coordinate. The mechanism must sample independently per coordinate and per release.
- **RDP order (`alpha`):** the ledger fixes it (default 10). The accountant evaluates the mechanism at one consistent order and converts once. Non-integer or `alpha > 1024` uses the documented loose unamplified Gaussian fallback; production should use integer alpha where the exact sampled-Gaussian formula applies.
- **Delta:** fixed per ledger, strictly between 0 and 1. The converted epsilon includes `log(1/delta)/(alpha-1)` even at zero steps; the budget is checked against the converted total including this floor.
- **Sampling rate (`rate`):** allowed only when the roster is fixed and the subsampling is independent of the update values (for example, a curator-chosen random subset of slots). The denominator remains `n`; missing slots contribute zero. Data-dependent sampling is not permitted. The releaser does not perform or verify this sampling; the curator must enforce it before the updates reach the DP endpoint.
- **Composition:** one ledger step per released query. Sequential composition is the accountant's job; do not release multiple statistics for one step and count them as one.

---

## 5. Run-level budget and ledger

1. **One budget per run.** The ledger's `MaxEpsilon` is authoritative for the run. The run boundary, budget, delta, alpha, and roster `n` must be fixed and recorded before the first release.
2. **Fail-closed pre-check and commit.** The release path must use an atomic `Record` (precheck + commit + audit append). A non-mutating `Precheck` is advisory only; treating it as a reservation is a time-of-check/time-of-use bug. If the step would exceed the budget, the release must not happen, must return an error, and must not consume budget.
3. **One record per release.** The ledger appends exactly one audit record per committed step, containing at least: sequence, sensitivity, noise multiplier, rate, participation, input count, clipped count, adjacency, selection, RDP, cumulative epsilon, and alpha/delta. A release without a record is not allowed.
4. **No double counting.** The ledger is the only budget authority for releases routed through it. Do not also call `internal/dpmechanism.Mechanism.Step`, `internal/federation.DPTierTracker.RecordAggregation`, or `internal.Aggregator.ProcessUpdates` for the same release. The per-tier sub-ledger in `dp_tier_tracking.go` is reporting-only; the global ledger is authoritative, and a tier-cap breach must not silently accept a step the global ledger rejected (or vice versa).
5. **Durability and single writer.** Production must use a durable, append-only, single-writer ledger (for example, an fsynced log) with a defined recovery rule. If the ledger is unavailable, the release must fail closed. The in-memory `AccountantLedger` in the spike is a reference implementation, not a production durability guarantee.
6. **Budget exhaustion.** Once the budget is exhausted, the run must stop releasing (or the operator must start a new, explicitly bounded run with a new ledger and a documented policy). Silent restart with an empty ledger is prohibited unless the new run is a genuinely independent data set and the composition is analyzed.

---

## 6. Fail-closed behavior

The release path must return an error and no vector when any of the following occurs:

- invalid configuration (non-positive dimension, clip, participation, or noise multiplier; delta outside (0,1); alpha <= 1; rate outside (0,1]; unknown mode/selection);
- more updates than the fixed roster for the mean mode;
- an update with the wrong dimension or a non-finite component;
- noise sampling failure or an unavailable CSPRNG;
- ledger rejection (budget exhausted, ledger full, internal error);
- a canceled/deadline context before the release.

The caller must not use a partial result, must not cache a rejected vector, and must not retry a failed release without ensuring no step was committed. With the built-in ledger, a returned error means the step was not committed and no budget was consumed; a custom ledger must preserve that contract. Retry policy should distinguish deterministic validation errors (fix the input) from transient ledger failures (retry only if the ledger's atomicity guarantees no partial commit).

---

## 7. Non-claims and prohibited statements

Until the conditions in this policy are met and independently reviewed, the following statements are prohibited:

- "the aggregation is differentially private" for any path that does not implement Sections 3–6;
- "the ZK circuit proves DP" or "the seeded noise is DP noise";
- "Multi-Krum is DP because updates are clipped";
- "the accounting ledger proves the release was DP" when no mechanism was applied to the released value;
- any per-tier epsilon presented as the authoritative budget (the global ledger is authoritative);
- any claim that the coordinator defaults (`noise 0.001`, `sensitivity 1.0`, target epsilon 2.0) are production-safe; they are placeholders.

The circuit, the seeded noise, the RPC/streaming/batch/pyapi/FL-submit paths, the per-tier reporting sub-ledger, and the in-memory spike ledger are each outside the DP claim until separately wired and approved.

---

## 8. Residual risks

1. **Integrator trust in sensitivity and the roster.** The helper cannot verify that `n` is fixed, that the slot mapping is stable, or that the explicit sensitivity matches the query. A misconfigured roster or an explicit wrong sensitivity voids the guarantee. Operational controls and review are required.
2. **Other releases.** The guarantee covers only the values the ledger records. Any unaccounted release of the same data (logs, metrics, selection counts, diagnostics, a second tier, a debugging endpoint) breaks the end-to-end claim. The release-boundary inventory must be kept current and the perimeter enforced by code review and, where possible, architecture.
3. **Ledger durability and composition across restarts.** The spike ledger is in-memory. A durable ledger must define crash recovery, ordering, and whether a partially written record can be replayed. A lost ledger loses both the audit trail and the budget state; fail-closed on ambiguity.
4. **Mechanism and accountant assumptions.** The guarantee assumes the noise is sampled from the stated distribution by a trusted CSPRNG, the accountant's sensitivity/delta/alpha/rate match the query, and the RDP-to-DP conversion is used consistently. The accountant's conversion floor and the sampled-Gaussian fallback are documented but not independently proven here.
5. **Curator/RNG compromise.** DP protects against inference from the released statistic under a trusted curator assumption. A compromised curator, a compromised RNG, or an adversary with access to the ledger/noise can break it. Side channels, timing, and memory access are out of scope.
6. **Data-dependent participation outside the helper.** If the roster is not actually fixed (open federation, dynamic membership, or a filter that changes the slot set), the fixed-denominator bound does not apply. Use the sum or an analyzed alternative; do not divide by the observed count.
7. **Byzantine robustness vs privacy.** The fixed mean has no Byzantine robustness. The analyzed median-of-means alternative trades noise (a factor of `k`) for tolerance to `< k/2` Byzantine groups. Multi-Krum remains non-DP under the simple bound. The product must choose which property it is claiming per path.
8. **No independent audit or production calibration.** The spike is unit-tested. Production requires an independent review of the mechanism, the ledger, the deployment configuration, and at least one end-to-end calibration run; the policy is not a substitute for that audit.

---

## 9. Rollout

1. **Design review.** Adopt this policy and the release-boundary inventory; identify every path that will carry a DP claim and every path that must be excluded or separately accounted.
2. **Ledger implementation.** Replace the in-memory ledger with a durable, single-writer, append-only implementation; test crash recovery, ordering, and fail-closed behavior.
3. **Shadow mode.** Run the dpwire path in shadow (compute and record, but do not release the noisy vector to consumers) or with a separate non-production budget, and compare the emitted sensitivity/noise parameters to the intended query. Do not use shadow accounting to consume the production budget without a policy decision.
4. **Pilot.** Fixed roster, fixed `C`, one release per round, a small run-level budget, and a kill switch that stops releases on ledger or budget errors. Monitor steps, epsilon, clipped fraction, roster deviation, ledger lag, and rejected releases.
5. **Production.** Enable only after the pilot shows the observed participation matches the pinned roster, the ledger is durable, and no unaccounted release path is in the perimeter. Re-review on any change to the aggregation rule, the roster, the clip bound, the mechanism, or the ledger.
6. **Retirement.** When a path is removed or changed, update this policy, the release-boundary inventory, and the DP claims in documentation; do not leave a stale "DP" badge or comment.

---

## 10. Approval

This policy is a draft. Approval requires: a named owner; reviewers from cryptography and platform; a linked implementation and test plan; confirmation of the run boundary, roster, `C`, delta, alpha, and budget; and an explicit list of excluded paths. Until then, no DP claim may be made for any production aggregation path.