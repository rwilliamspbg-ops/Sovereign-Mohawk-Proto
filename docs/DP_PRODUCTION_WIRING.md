# DP Production Release Wiring (v1 Authoritative Path)

**Status:** implemented on `feat/dp-release-wiring`, wired into the existing
`cmd/fl-aggregator` service behind `FL_DP_ENABLED=1`. This document describes
what is actually wired, what is deliberately not wired, and the durability and
budget guarantees. It is an implementation note, not a design document; the
authoritative design remains `docs/DP_RELEASE_BOUNDARY.md`,
`docs/DP_PRODUCTION_POLICY.md`, and `docs/DP_SENSITIVITY_MULTIKRUM.md` from
PR #502 (draft, `feat/dp-wiring-spike`, `b6cab731a`). Those design documents
are not modified by this wiring.

---

## 1. What is wired

`cmd/fl-aggregator` now exposes one opt-in DP release endpoint:

```
POST /fl/dp/release
Authorization: Bearer $FL_AGGREGATOR_AUTH_TOKEN   (same gate as /fl/submit)
Content-Type: application/json
```

Request:

```json
{
  "release_id": "round-123",
  "updates": [
    {"node_id": "c1", "grads": [0.1, -0.2, ...]},
    {"node_id": "c2", "grads": [0.0, 0.3, ...]}
  ]
}
```

The roster is fixed at startup by `FL_DP_ROSTER` (for example
`c1,c2,c3,c4`). The service:

1. Authenticates with the existing FL aggregator token gate.
2. Validates that every update names a roster member, that no member appears
   twice, that the count is at most the roster size, that every vector has the
   configured dimension, and that every component is finite.
3. Clips each update to the configured per-update L2 bound `C`
   (`FL_DP_CLIP`).
4. Forms the fixed-denominator mean `(1/n) * sum_i clip(g_i)` over the full
   roster. Missing roster slots contribute zero; the denominator is always
   `n`, never the observed count.
5. Adds one independent Gaussian draw with absolute standard deviation
   `sigma = noise_multiplier * sensitivity`, where the default sensitivity is
   `2C/n` for replace-one adjacency (`FL_DP_ADJACENCY=replace-one`, the
   default) or `C/n` for add-remove.
6. Commits exactly one step to the durable ledger **before** returning the
   vector. If the budget is exhausted or the ledger rejects the step, the
   endpoint returns an error and no vector.
7. Records the released vector only as the HTTP response; it never logs the
   vector, the gradients, or per-client norms.

The response contains the released vector plus audit metadata:
`record_seq`, `steps`, `epsilon`, `sensitivity`, `noise_multiplier`, `rate`,
`participation`, `input_count`, `clipped_count`, `alpha`, `delta`,
`selection`, and `release_id`.

The endpoint supports the fixed-roster mean only. The library also exposes
`ReleaseSum` (no denominator, sensitivity `2C`/`C`) for operators who cannot
pin a roster; the production endpoint deliberately does not expose a
data-dependent selection or a data-dependent denominator.

The endpoint does not enforce round boundaries or one-release-per-round: it
commits whatever batch it receives. The coordinator must ensure one logical
release per round per data set. A second request containing the same data is
a new composed release (the ledger will account it, not prevent it); if the
operator needs exact-once semantics, that requires an idempotency store
outside this wiring.

### Environment variables

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `FL_DP_ENABLED` | yes (to enable) | `0` | Set to `1` to mount `/fl/dp/release` and `/metrics`. |
| `FL_DP_LEDGER` | yes | — | Durable append-only ledger path (JSONL). |
| `FL_DP_ROSTER` | yes | — | Comma-separated fixed client roster, e.g. `c1,c2,c3,c4`. |
| `FL_DP_DIM` | yes | — | Gradient dimension. |
| `FL_DP_CLIP` | yes | — | Per-update L2 clip bound `C`. |
| `FL_DP_NOISE_MULTIPLIER` | yes | — | `sigma / sensitivity`. |
| `FL_DP_BUDGET` | yes | — | Run-level total epsilon budget (`MaxEpsilon`). |
| `FL_DP_DELTA` | no | `1e-5` | Target delta, strictly in `(0,1)`. |
| `FL_DP_ALPHA` | no | `10` | RDP order, `> 1`. |
| `FL_DP_ADJACENCY` | no | `replace-one` | `replace-one` or `add-remove`. |
| `FL_DP_RATE` | no | `1` | Poisson subsampling rate in `[0,1]`; `0` means `1`. |
| `FL_DP_SENSITIVITY` | no | derived | Explicit sensitivity override; trusted and logged as a warning. |
| `FL_DP_MAX_RECORDS` | no | `1000000` | Audit-record cap; when reached, releases fail closed. |
| `FL_DP_MAX_BODY_BYTES` | no | `8 MiB` | Maximum HTTP request body. |
| `FL_DP_LEDGER_CREATE` | no | `0` | Create the ledger when absent; with the default, an absent ledger path is a startup failure. |

`FL_DP_ENABLED=1` also requires a non-empty `FL_AGGREGATOR_AUTH_TOKEN`;
`startDPWiring` fails closed otherwise. `FL_DP_LEDGER_CREATE=1` (default
`0`) permits the ledger path to be created at startup; with the default,
an absent path is a startup failure, preventing an accidental new ledger
from being used for an existing run.

`FL_DP_ENABLED=0` (the default) leaves the binary behavior unchanged:
`/fl/dp/release` is not mounted and `/fl/submit` is untouched. A malformed
configuration with `FL_DP_ENABLED=1` is a startup failure (`log.Fatalf`), not
a silent fallback.

Example startup:

```bash
FL_DP_ENABLED=1 \
FL_DP_LEDGER=/var/lib/mohawk/dp-ledger.jsonl \
FL_DP_ROSTER=c1,c2,c3,c4 \
FL_DP_DIM=1024 \
FL_DP_CLIP=1.0 \
FL_DP_NOISE_MULTIPLIER=1.2 \
FL_DP_BUDGET=8.0 \
./fl-aggregator
```

---

## 2. Query, sensitivity, and one step

The released query is the fixed-participation mean from
`docs/DP_SENSITIVITY_MULTIKRUM.md` section 2:

```
Q(D) = (1/n) * sum_{i=1..n} clip(g_i),   ||clip(g_i)|| <= C
```

with `n` fixed by the roster and missing slots contributing zero. Under
replace-one adjacency the L2 sensitivity is exactly `2C/n`; under add/remove
it is `C/n`. The service defaults to replace-one. The mechanism is one
Gaussian step with
`sigma = noise_multiplier * sensitivity`, sampled independently per coordinate
from `crypto/rand`, with the sampled-Gaussian accountant applied when the
curator has pre-sampled a subset at `FL_DP_RATE < 1`. The releaser does not
perform or verify the Poisson subsampling itself: the coordinator must have
selected a subset of roster slots independently of the update values and pass
only those updates. The denominator remains the fixed roster `n` and missing
slots contribute zero. Passing the full roster with `Rate < 1` makes the
recorded sampled-Gaussian RDP understate the cost; the service cannot detect
that from the batch. The ledger records exactly one RDP step at the configured
`alpha` and converts once to `(epsilon, delta)`. The conversion floor
`log(1/delta)/(alpha-1)` is included in the budget at all times, including a
fresh ledger.

No Multi-Krum, top-utility, norm trimming, adaptive quorum, buffered-window
truncation, staleness decay, hierarchical grouping, or async round mixing is
available on this endpoint. A request whose `selection` field is
`"multi-krum"` (or any value other than empty/`"none"`) is rejected with
`400 data_dependent_selection` and consumes no budget. Constructing the
service with a data-dependent selection also fails closed.

If Byzantine robustness is required, this endpoint does not provide it. The
design's analyzed fixed-partition median-of-means alternative is not
implemented here. A data-selected mean could only be bounded by treating
the whole selected set as one query with sensitivity `2C`, but that is not
implemented or claimed on this endpoint, and it must not be described as
`2C/n` for a data-selected set.

---

## 3. Durable single-writer/single-host ledger

`internal/dpwire/ledger_file.go` implements the production `Ledger` as an
append-only, fsynced JSONL file with a single-writer OS lock. The in-memory
`AccountantLedger` remains the spike/reference implementation and is **not**
used by this wiring.

### 3.1 On-disk format

```
{"type":"header","version":1,"max_epsilon":8,"delta":1e-05,"alpha":10,"max_records":1000000,"run_hash":"<sha256 of the fixed roster/dimension/clip/noise/sensitivity/adjacency/rate>"}
{"type":"record","seq":1,"rdp":5,"epsilon":6.279...,"alpha":10,"delta":1e-05,"step":{"sensitivity":0.5,"noise_multiplier":1.2,"rate":1,"participation":4,"input_count":4,"clipped_count":2,"adjacency":"replace-one","selection":"none"}}
{"type":"record","seq":2,...}
```

The header binds the budget, delta, alpha, and record cap. Reopening with
different values fails closed; the budget state must match the audit records.
The wiring creates the ledger with `NewFileLedgerWithRun`, which additionally
stores an opaque `run_hash` derived from the roster, dimension, clip bound,
noise multiplier, sensitivity, adjacency, and rate. Reusing the ledger with
any of those changed fails at startup instead of silently changing the query
under the old budget. (The hash is derived by `dpRunHash` in
`cmd/fl-aggregator/dp_wiring.go`; the ledger treats it as an opaque binding.
The plain `NewFileLedger` constructor leaves the binding off for back-compat.)
Each record stores the full step plus the recomputed RDP and cumulative
epsilon. The Step JSON uses the field names shown above (the durable audit
schema; this required adding JSON tags to `internal/dpwire.Step`, the only
change to the spike file).

### 3.2 Durability and recovery

- Every record is written with a single write and `fsync`ed before the
  ledger returns success. A release returns success only after its record is
  durable.
- The writer holds an exclusive OS lock on `<ledger>.lock` for the life of
  the process (`flock` on Unix, an exclusive-share handle on Windows). A
  second process or a second ledger handle fails to open; the lock is
  released by the OS on crash, so a stale lock does not persist.
- On open, the ledger replays the header and every complete record,
  recomputing each RDP and epsilon and rejecting the ledger on any mismatch,
  non-sequential sequence number, configuration mismatch, or invalid step.
- A trailing line without the newline that every append writes is treated as
  a crash-truncated partial append and truncated. A **valid JSON** object
  without a trailing newline is rejected as ambiguous, and any complete
  corrupt record is rejected. The recovery rule is: truncate only a
  trailing non-JSON partial append; fail closed on every other anomaly.
- The ledger file is created with mode `0600` and should live on a local
  filesystem with reliable `fsync`.

**Scope and limits.** This is a single-writer, single-host ledger. The OS
lock does not coordinate multiple hosts, network filesystems with
inconsistent locking semantics, or a compromised host. The ledger is
append-only but not tamper-evident (no MAC/signature): an attacker with write
access to the file can rewrite or forge records. Protect the file with file
permissions and host access controls; the run-level budget is only as strong
as the integrity of the ledger file. Do not restore an older ledger snapshot
over a newer one: that would under-count the budget. Back up the ledger for
continuity, but treat a rollback as a policy incident requiring budget
reconciliation.

The ledger is read and its records kept in memory to serve `Records()` and
`Snapshot()`. `FL_DP_MAX_RECORDS` bounds growth; when the cap is reached,
`Record` fails closed and releases stop. The operator must end the run or
start a new, explicitly bounded run with a new ledger and a documented
composition analysis (policy sections 5.6 and 9). Silent truncation is not
supported.

### 3.3 Budget semantics and no double counting

- One ledger step per committed release. A rejected release commits nothing
  and consumes no budget.
- Two successful releases compose sequentially: the second epsilon is
  `2*RDP + conversion`, not twice the first epsilon and not one step.
- The endpoint is not idempotent. A retry of a request that already
  committed is a new release of the same data and is accounted as a new
  composed step; the caller must not retry after a `2xx` without an
  idempotency decision at a higher layer. A retry after a non-`2xx` that
  committed before the response was lost is similarly a new release and is
  accounted; the ledger never silently drops a committed step. If the
  operator needs exact-once retries, that requires an idempotency store
  outside the scope of this wiring.
- The existing `internal/aggregator` accounting call, the per-tier
  `DPTierTracker`, and `internal/dpmechanism.Mechanism.Step` are **not**
  called by this path. No double counting between mechanisms is possible by
  construction, but any other release of the same data is a separate release
  and must be composed by the operator.

---

## 4. Fail-closed behavior and validation

The endpoint returns an error and no vector when:

- the request is not `POST`, is malformed, exceeds the body limit, has a
  missing/invalid `release_id` (control characters are rejected), or uses a
  selection other than `none`;
- an update names a node outside the fixed roster, repeats a node, has the
  wrong dimension, or contains a non-finite component;
- more updates are supplied than the fixed roster;
- the budget would be exceeded (`409 budget_exhausted`), the record cap is
  reached (`503 ledger_full`), or the ledger fails any internal/serialization
  error (`503`);
- the context is canceled before the release.

Validation errors are `400`; budget exhaustion is `409`; ledger/full/internal
failures are `503`. In every error case the response has no `vector` field.
The ledger is the only budget authority: there is no non-mutating precheck
that a caller can mistake for a reservation. `FileLedger.Precheck` exists
for planning/monitoring but `Record` performs the atomic check-and-commit;
the service uses `Record`.

---

## 5. Metrics and logs

Metrics are exposed at `/metrics` when `FL_DP_ENABLED=1`, using the
`internal/dpwire` Prometheus collectors:

- `mohawk_dp_wire_releases_total{result}` — `success`,
  `budget_exhausted`, `ledger_full`, `data_dependent_selection`,
  `invalid_request`, `internal_error`.
- `mohawk_dp_wire_release_duration_seconds` — end-to-end attempt duration.
- `mohawk_dp_wire_epsilon_composed`, `mohawk_dp_wire_epsilon_budget`,
  `mohawk_dp_wire_steps`, `mohawk_dp_wire_ledger_records` — authoritative
  ledger state (after each attempt).

Labels are fixed strings; release IDs and client identifiers are never
metric labels (unbounded cardinality). Rejection and validation responses do
not echo client identifiers or node IDs. Logs are emitted per attempt with
`release_id`, result, `record_seq`, `steps`, `epsilon`, `sensitivity`,
`noise_multiplier`, `rate`, `participation`, `input_count`,
`clipped_count`, and duration. They do **not** include gradients, norms,
released vectors, or per-client data. The release ID is caller-supplied
metadata; do not use it as a raw client identifier if that would be
sensitive. Startup logs the roster size, dimension, clip, budget, and ledger
path; an explicit sensitivity override logs a warning.

---

## 6. What is not wired and is not DP

This wiring does not change, claim, or repair any of the following. They
remain outside the DP perimeter unless separately wired, reviewed, and
approved:

- `internal/federation/rpc_handler.go` (sync and async Multi-Krum/async
  aggregation): no clipping, no calibrated noise, no accounting on the
  released value. Async mode mixes rounds and is excluded.
- `internal/streaming_aggregator.go`: no observable aggregate; not a
  release path.
- `internal/aggregator.go` and `internal/pyapi/api.go`: metadata-only,
  accounting-only paths. They consume budget without applying a mechanism to
  a released vector and return no vector; they are not DP releases. The
  Multi-Krum result carries no DP metadata or epsilon (see
  `internal/dp_nonclaim_test.go`).
- `cmd/fl-aggregator` `/fl/submit`: unchanged, single-client, discards the
  vector, hardcodes a non-DP clip of 10.0, and has no DP ledger. It is not
  part of the DP perimeter.
- `cmd/orchestrator/aggregator.go` (buffer stub) and the ZK/batch weight
  verification path: deterministic integrity proofs; the seeded 16-bit noise
  is not Gaussian DP noise. The circuit is not DP.
- The nonce ledger and verifier semantics: unchanged by this wiring.
- The in-memory `AccountantLedger`: reference/spike only, not durable, not
  used in production wiring.

A test asserts that a data-dependent top-k-by-norm selector changes its
selected set under a one-client replacement, that the selected-mean
difference exceeds `2C/n`, and that the DP releaser rejects
`SelectionMultiKrum` without consuming a record. Another test exercises the
existing Multi-Krum batch pipeline and asserts its result is not labeled DP
and carries no vector. These document the boundary in executable form.

---

## 7. Tests

The wiring adds production-harness coverage:

- `internal/dpwire/ledger_file_test.go` — durable replay across reopen,
  one record per release, sequential composition (no double counting),
  budget fail-closed with and without restart, single-writer lock,
  config-mismatch fail-closed, run-hash binding, trailing
  partial-append truncation, corrupt complete-record rejection, record cap,
  data-dependent/invalid step rejection, and complete audit metadata.
- `internal/dpwire/service_test.go` — real HTTP end-to-end release with the
  durable ledger, exact fixed-mean arithmetic with a deterministic RNG,
  budget exhaustion (409, no vector, no record), persistence across a new
  service/ledger on the same file, no double counting over two releases,
  invalid inputs (unknown/duplicate/oversized/wrong-dimension/malformed/
  control-character release ID) with no records, Multi-Krum selection
  rejection at the HTTP and construction boundaries, and metric increments.
- `internal/dpwire/multikrum_boundary_test.go` — the executable
  top-k-by-norm counterexample: the selected set changes under a
  one-client replacement, the selected-mean difference exceeds `2C/n`, the
  safe `2C` wrapper covers it, and the releaser rejects the data-dependent
  configuration.
- `internal/dp_nonclaim_test.go` — the existing Multi-Krum batch pipeline
  is not labeled DP and returns no vector.
- `cmd/fl-aggregator/dp_wiring_test.go` — the actual production wiring:
  env -> durable ledger -> service -> HTTP, bearer auth, metrics route,
  budget exhaustion, restart/replay, run-config change fail closed,
  Multi-Krum rejection, corrupt-ledger fail closed, disabled-feature
  behavior, missing-config fail closed, missing-ledger fail closed with and
  without `FL_DP_LEDGER_CREATE`, and the required-auth-token startup
  guard.

Run with:

```bash
go test ./internal/dpwire/ ./internal/ ./cmd/fl-aggregator/
```

---

## 8. Operational rollout

1. **Shadow/pilot with a separate budget.** Run the endpoint with a small,
   explicitly bounded budget and compare the emitted sensitivity/noise
   parameters to the intended query. Do not consume the production budget
   with shadow calls without a policy decision.
2. **Pilot.** Pin the roster and `C`, release once per round, monitor
   `mohawk_dp_wire_releases_total`, epsilon/remaining budget, steps, ledger
   lag, clipped fraction, and rejected releases. Alert on budget exhaustion,
   ledger-open failures, and any `data_dependent_selection`/`invalid_request`
   spike.
3. **Production.** Enable only when the observed participation matches the
   pinned roster, the ledger is on a durable local disk, and no unaccounted
   release of the same data is in the perimeter. Re-review on any change to
   the aggregation rule, roster, clip, mechanism, ledger, or budget.
4. **Kill switch.** Stop releases by disabling `FL_DP_ENABLED` or stopping
   the service; the ledger is not advanced when the endpoint is down. A
   budget-exhausted run must stop releasing (or start a new, explicitly
   bounded run with a new ledger and analyzed composition). Silent restart
   with an empty ledger for the same data is prohibited.
5. **Rotation.** There is no silent log rotation: the ledger is append-only
   and bounded by `FL_DP_MAX_RECORDS`. Ending a run and starting a new one
   requires a new ledger, a new run boundary, and a composition analysis
   if the same data set continues. Do not truncate or rewrite the ledger to
   regain budget.

---

## 9. Residual risks and non-claims

- The integrator trusts the roster, the slot-to-client mapping, the clip
  bound, and any explicit sensitivity. A wrong roster or an explicit wrong
  sensitivity voids the guarantee. The service cannot verify that the roster
  is protocol-fixed or that no other release of the same data occurs.
- The guarantee covers only values routed through this endpoint. Logs,
  metrics, diagnostics, a second tier, or a second release of the same data
  break the end-to-end claim unless separately accounted. The release
  boundary inventory must be kept current.
- The ledger is durable against process crash after `fsync`, not against host
  loss, disk corruption, or a compromised host. There is no replication and
  no tamper evidence. A lost ledger loses budget state and the audit trail;
  fail closed on ambiguity rather than restarting with an empty ledger.
- The releaser does not perform or verify Poisson subsampling. When
  `FL_DP_RATE < 1`, the curator must have selected a subset of roster slots
  independently of the update values and pass only that subset; the
  denominator remains the fixed roster `n`. The service cannot distinguish a
  correctly pre-sampled batch from a full-roster batch that is merely
  labeled with a lower rate, so a misconfigured client can understate the
  privacy cost. Sampling is therefore an operational precondition, not
  something this wiring enforces.
- The mechanism/accountant assumptions are those of the spike: trusted
  CSPRNG, the declared sensitivity/delta/alpha/rate, and the RDP-to-DP
  conversion. The sampled-Gaussian non-integer/large-alpha fallback is the
  documented loose unamplified Gaussian bound; this wiring defaults to
  integer alpha 10.
- The fixed mean has no Byzantine robustness. Multi-Krum remains non-DP.
  No independent audit or production calibration has been performed; this
  is unit/HTTP-tested wiring, not a field-validated production deployment.
- The ZK circuit, seeded noise, nonce semantics, and all pre-existing
  aggregation paths are unchanged and remain outside this claim.

---

## 10. Batch facade and BFT bounds harness

- `internal/dpbatch` is a reusable fixed-participation facade over
  `internal/dpwire`. It rejects data-dependent selection, requires a ledger,
  and returns no vector when the ledger rejects a step. See
  `docs/DP_BATCH_AGGREGATOR.md`.
- `cmd/bftbench` plus `scripts/bench_bft_bounds.sh` measures BFT simulation
  rounds and reports modeled bytes per round and measured Joules when a Linux
  RAPL counter is available. Without a counter the report explicitly says
  `energy_source=unavailable`; it never fabricates zero joules. See
  `docs/BFT_BOUNDS_BENCHMARK.md`.
- The batch facade and benchmark are additive; they do not change the
  accounting-only aggregator, the ZK seeded-noise path, or any existing
  production aggregation route.