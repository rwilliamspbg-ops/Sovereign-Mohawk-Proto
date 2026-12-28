# Optional post-Krum Stage B

**Status: opt-in, default zero behavior change. Runtime policy, empirical only; not a Lean theorem.**

## Design

The live aggregation path remains:

```
updates -> optional prefilters (clip/norm/history) -> Multi-Krum (unchanged)
        -> optional post-Krum reduction on the Krum-selected set -> mean of selected
```

Multi-Krum keeps its current scores, selected indices, and semantics for loud
outliers. The new stage runs only on the set Multi-Krum already selected; it
does not re-rank the batch. `MultiKrumAggregate` and the default mean are
unchanged.

Stage B options:

| `PostKrumAgg` | Behavior |
|---|---|
| `mean` (default) | Mean of the Krum-selected set; bit-for-bit the historical result. |
| `trim` | Coordinate-wise trimmed mean; drops `ceil(n * PostKrumTrimFraction)` values from each tail and averages the rest. Fails closed if the window is empty (`2f >= n`). |
| `median` | Coordinate-wise median (average of the two middle values for even n). Requires trim fraction 0. |

`PostKrumTrimFraction` is the fraction of the selected set trimmed from each
tail. `0` is a valid trim and equals the mean. The count is `ceil(n*f)`, not
`floor`; a fraction too large for the selected count fails the batch rather
than silently falling back to mean. Unknown mode names fail closed. The robust
aggregator does not accept a non-default post-stage; use `multikrum` with the
post-stage, because Stage B is defined on Multi-Krum's selected set.

## Configuration

Live orchestrator (environment variables):

- `MOHAWK_LIVE_POST_KRUM_AGG=mean|trim|median` (default `mean`)
- `MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION=0.1` (default `0`; valid `[0,0.5)` for trim)
- `MOHAWK_LIVE_AGGREGATOR=multikrum|robust` (default `multikrum`; post-stage is
  rejected with `robust` plus a non-default post-stage)

The orchestrator refuses to start on an invalid combination. The batch collector
also rejects a batch if post-aggregation fails, so no unaggregated or
fallback-mean update is published.

## Coherent-bias guard (opt-in, default off)

The static post-stage above can be auto-selected at runtime when the update cloud
is coherent (low dispersion). A per-coordinate robust z-score (median + MAD, floored at a pooled scale; `coherentBiasMaxRobustZ` default 10.0) flags the cloud coherent when every coordinate's robust z is within the threshold. When coherent, Stage-B replaces the configured reduction with a robust one **on the Multi-Krum-selected set only**; when not coherent it keeps the configured reduction unchanged. Multi-Krum math, the selected indices, `n_used`, and the default mean are bit-identical when the guard is off.

Live orchestrator (environment variables):

- `MOHAWK_LIVE_COHERENT_BIAS_GUARD=true|false` (default `false`) — enable the
  coherent-bias auto-selection. Requires the `multikrum` aggregator (the robust
  aggregator applies its own robust reduction to its selected set).
- `MOHAWK_LIVE_ROBUST_BIAS_MAX=10` (default `10`) — the robust-Z threshold
  (`MOHAWK_LIVE_ROBUST_BIAS_MAX` maps to the robust z limit). Must be a finite
  positive number; the orchestrator refuses to start otherwise (fail closed).
- `MOHAWK_LIVE_POST_KRUM_AGG=mean|trim|median` and
  `MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION` keep their meaning: when the guard fires,
  the reduction becomes `median` (or stays `trim` with its valid fraction if the
  static reduction was already trim); when it does not fire, the static reduction
  is used.

Fail-closed: an unknown boolean/float flag, a non-finite or non-positive
`MOHAWK_LIVE_ROBUST_BIAS_MAX`, or an invalid static post-stage combination causes
the orchestrator to refuse to start (no fallback). The live collector logs a
`coherent_bias_decision` line per batch (counts, coherent verdict, dispersion,
selected reduction, override) without identity-bearing labels (AG-06 allowlist).

The guard is empirical runtime policy, not a Lean theorem and not a claim of
quiet-adversary immunity; it lowers the bias a mean suffers on a coherent cloud
by using a robust reduction, and it does not re-rank the batch.

## AG-05 aggregate output binding (opt-in, default off)

The federation aggregation path (`internal/federation` RPCHandler ->
`aggregationCallback` -> tier-to-tier forwarding) previously published an
aggregate with no check binding it to the gradients that produced it. AG-05
adds that binding behind a flag:

- `MOHAWK_AGGREGATE_OUTPUT_BINDING=true|false` (default **false**; `0`/`false`/
  unset are equivalent). When OFF the handler never computes a digest, never
  signs, and leaves `GradientMessage.OutputBinding` nil: the aggregate payload
  and the wire versions 1/2 are byte-identical to the pre-AG-05 behavior,
  Multi-Krum math and `n_used` are untouched, and the callback receives the
  same aggregate.
- When ON, the handler computes `InputDigest` (SHA-256 over the exact input
  gradients: round, source, gradient id, dimension, raw float64 bits; order
  independent, multiplicity preserving) and `OutputDigest` (SHA-256 over the
  aggregate's round, gradient id, dimension, vector bits, norm and timestamp),
  signs `(round, InputDigest, OutputDigest)` with the aggregator's Ed25519 key,
  and attaches the `SignBinding` to the aggregate before the callback runs. It
  re-verifies the binding before publishing and skips the round (no aggregate,
  no callback, no forward) if anything fails.
- Keys: `MOHAWK_AGGREGATE_OUTPUT_BINDING_KEY_FILE` (required when ON; a
  32-byte seed or 64-byte private key in hex, base64, or raw) and optionally
  `MOHAWK_AGGREGATE_OUTPUT_BINDING_VERIFIER_KEY_FILE` (public key; defaults to
  the signing key's public half, correct for a single-process deployment).
  An unknown flag value, a missing/invalid key, or an enabled flag with no key
  fails closed at construction (the process refuses to start / the round is
  skipped) rather than silently disabling the guard.
- Wire: a bound aggregate is encoded as version 3 (unsigned) or 4
  (node-signed) with the binding appended; versions 1/2 are unchanged, so a
  build with the flag off emits byte-identical traffic. The binding survives
  tier-to-tier forwarding, and a receiving tier verifies any inbound bound
  aggregate against its output before accepting it.
- Consumer contract: a node applying an aggregate must call
  `VerifyAggregate(aggregate, verifierKey, inputs)` before applying it. With
  `inputs != nil` both digests are recomputed and checked; with `inputs == nil`
  only the signature and the output digest are checkable (the input
  commitment is not recomputable without the original input set). Any error
  means "do not apply" — an unbound or tampered aggregate is rejected, never
  applied.

Fail-closed summary: tampered `InputDigest`/`OutputDigest`/vector/signature,
signer/verifier mismatch, missing binding when the flag is on, and invalid
configuration all reject or skip; there is no fallback to an unbound aggregate.
The guard is empirical runtime policy, not a Lean theorem, and the live
two-host confirmation is still pending (needs the `mohawk/orchestrator:main-certs`
image / second host with LAN certs = AG-08). It covers the federation
`GradientMessage` aggregation path; the orchestrator's in-process collector
(AG-01) is a separate code path and is not bound by this flag.

## Library/API (`BatchProcessingOptions`):

- `PostKrumAgg string` (`"mean"`, `"trim"`, `"median"`; empty means mean)
- `PostKrumTrimFraction float64`
- `Aggregator.ProcessGradientBatchWithPost(...)` returns the post-stage aggregate.
  `Aggregator.ProcessGradientBatch(...)` remains the historical metadata-only
  entry point and returns the same result for default options.

## DP and accounting

The post-stage does not change `n_used`: it reduces the already-selected set, so
the DP noise denominator remains the selected count used by the existing
accountant. If a future change also changes `n_used`, recompute the noise
denominator and re-run the DP boundary checks. The post-stage is a runtime
robust-mean policy; it is not a DP mechanism and does not create a formal
privacy guarantee.

## Lean

The Lean Multi-Krum models are unchanged. The post-stage is new runtime policy
and is documented as empirical; it is not claimed as a Lean theorem or as a
proof that a particular quiet adversary is detected.

## Why this targets quiet adversaries

Multi-Krum ranks by distance. An update near the honest cloud can score like an
honest peer and survive. Once Multi-Krum's selected set is mostly honest, a few
near-honest Byzantine updates still bias a mean. Coordinate-wise median/trim
limits that bias without re-ranking the whole batch. This raises the bias needed
to hurt the model; it is not perfect detection against an arbitrarily small
bias with colluding peers that match the honest distribution.

## Tests

- `internal/post_krum_test.go`: default mean equals `Mean`; median/trim reduce a
  synthetic quiet bias; trim fraction 0 equals mean; invalid mode/trim/mean+
  trim fails closed; over-large trim fails closed; non-finite inputs rejected.
- `cmd/orchestrator/coherent_bias_live_test.go` (new): the live collector wiring
  — guard ON selects median for a coherent low-bias cloud (aggregate == median of
  the Multi-Krum-selected set, log `coherent=true/override=true/reduction=median`),
  guard OFF equals the plain mean of the same selected set (bit-compatible),
  clear-outlier clouds are not coherent (static mean, no override), an all-honest
  cloud records the coherent median override with no honest quarantine, an invalid
  `robustBiasMax` fails closed in the constructor, and
  `coherentBiasEffectivePost` picks median/trim/static per the coherent verdict.
- `internal/aggregator_test.go` / existing `ProcessGradientBatch` tests: the
  historical metadata path still passes; `ProcessGradientBatchWithPost` returns
  the expected median/trim.
- `cmd/orchestrator/gradient_filter_test.go`: logged default mean is unchanged;
  median/trim aggregation and fail-closed invalid configurations; robust rejects
  a non-default post-stage.

## Live replay

Use the evidence-gap runner with the new orchestrator image and explicit post
settings, for example:

```bash
POST_KRUM_AGG=mean \
  results/go-live/evidence/evidence-gap-suite-2026-12-25/run-config.sh \
  postkrum-mean-005-m6 2 6 6,7 10 adaptive 0.05

POST_KRUM_AGG=median \
  results/go-live/evidence/evidence-gap-suite-2026-12-25/run-config.sh \
  postkrum-median-005-m6 2 6 6,7 10 adaptive 0.05
```

`run-config.sh` records `post_krum_agg`, `post_krum_trim_fraction`, and
`post_krum_bias_threshold` in `meta.json`; `parse-run.py` parses the new
`multikrum_decision_json` records and computes per-batch honest-vs-aggregate
bias. Adaptive low-bias runs pass on the median bias threshold rather than
requiring Multi-Krum to filter quiet updates. Clean and loud-Byzantine runs keep
the filtering requirement.

The orchestrator must be built from the branch that contains this code; the
historical `main-certs` image predates it.

Observed 2026-12-25 replays (10 batches, `f=2`, `m=6`, Byzantine 6,7,
adaptive bias label 0.05):

- `median`: `mean_max=0.151190`, `median_max=0.163054`, `max_batch=0.537280`;
  the 0.01 gate is red. The selected set was 6 with 2 filtered every round.
- `mean`: `mean_max=0.099094`, `median_max=0.127023`; the 0.05 gate is also
  red on the median bias, but the mean post-stage was lower than median on
  this sample.
- clean (0 Byzantine, `clean` mode): 10/10 batches, `ok=true`, no failures.
- loud Byzantine (6,7, `byzantine` mode): 10/10 batches, `ok=true`, both
  Byzantine nodes filtered every round, `filter_required=true`.

These are separate runs, not a paired A/B; the median did not improve the 0.05
replay. The adaptive value sits near the honest median in this non-IID/
initial-gradient batch, so median/trim cannot separate it. This is the review's
honest limit, not a quiet-adversary immunity claim; the low-bias gate remains
red until a stronger stage or trusted reference is available. Clean and loud
Byzantine suites pass with the default mean/0 path.
