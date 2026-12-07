# EVIDENCE INDEX — Sovereign Mohawk Proto

**Status:** working audit index, prepared 2026-12-04 (America/Vancouver)
**Commit:** `38955441fd5ceebd5cfae10d589fee277f781379` (`audit/readiness-v1`)
**Companion control documents (read first, not edited):** `docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`
**Broken or unverifiable citations:** `reports/evidence_gaps.md` (this index points there rather than quietly dropping them)

This index is a **map of evidence, not a claim surface**. It does not upgrade any
row of `docs/AUDIT_ASSURANCE_STATUS.md` and does not restate the claim boundary
more strongly than it is written. Every entry carries: artifact path, what it
shows, the exact regeneration command (or an explicit "not regenerable from
repo"), the environment, and what it does **not** prove.

**Verification performed for this index (2026-12-04):** every repository path
below was checked to exist; every command was traced to a real target in
`Makefile`, a real script under `scripts/`, or a real workflow under
`.github/workflows/`. Commands that were executed or dry-run are marked
**executed** / **not executed**. No claim here was re-run at full scale; the
environment for full kind/Lean runs is not the one this index was written in.

## 1. How to read this index

- **Status vocabulary** follows `docs/AUDIT_ASSURANCE_STATUS.md`: *Established*
  = a named artifact exists and says this; *Partial* = evidence exists but does
  not cover the stated scope; *None* = no evidence of the stated kind;
  *Not claimed* = the repository explicitly does not assert it.
- **"Largest" is a statement about the artifact class, not about quality.** A
  single-host deployment test with real containers and real mTLS is larger
  *deployment-like* than 1,500 in-process profile iterations, even if the
  profile test has a larger configured node count.
- **Self-attested ≠ independently reviewed.** `results/go-live/attestations/*.json`
  all carry `status: self_attested` and `independent_review: false`.
- **Dated point-in-time captures are not current measurements.** Re-running a
  regeneration command generally produces different numbers; the artifact's
  `generated_at` is the claim's date.
- **CI green is not assurance.** A workflow that succeeds is evidence that the
  named job ran, not that a scope was validated.

## 2. The scale ladder (canonical ranking)

The repository contains several different kinds of "500", "1,500", "10,000" and
"10M" numbers. They are not a graduated scale ladder. This is the ranking the
rest of the index uses.

| Rank | What it is | Key artifact | Why it sits here |
|---:|---|---|---|
| 1 | **500-pod single-host Kind cluster**, real orchestrator/node-agent/IPFS containers, real per-replica mTLS certs, real TPM verification | `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json` | The only artifact describing actual Kubernetes pods on a real control plane. Single host, flat topology, laptop-class disk I/O. |
| 2 | **500-node TPM-gated FL scale test**, 2026-02-23, 100/250/500 tiers × 5 rounds, 15% Byzantine injection | `results/scale/tpm_fl_500node_scaling_commit_record.json` | Large simulated/parallel FL run (thread-pool fan-out, 425 participants/round at 500). Not a Kubernetes deployment and not a multi-host federation. |
| 3 | **1,500-node CI swarm** (profile matrix) | `test-results/swarm-runtime/scaled_swarm_benchmark_report.json` | In-process profile validation; 200 iterations in ~1 s; router soak is a local loopback. Not a distributed deployment. |
| 4 | **10,000-node synthetic smoke** | `test-results/swarm-runtime/runtime_10000_safe_count200.jsonl` | Same profile logic at a configured 10,000-node value. Explicitly not a distributed soak. |
| 5 | **1,000-node (1024) local simulator** | `make simulate-fl-1k` (no committed artifact) | Local virtual-node Python loop. Regenerable, but no output is committed; the one recorded number points to a missing file. |
| 6 | **10M-node Byzantine simulation** | `results/byzantine_10m_validation_report.json` | A Python simulation of a 10M-node *configuration*, not 10M participants on hardware. |

**Explicit non-ranking:** `docs/ACADEMIC_PAPER.md` Table 6 lists 500/1,000/1,500
with 145/246/373 ms total round completion. That table is a modeled
per-tier breakdown, not a measurement: there is no 373 ms artifact in the
repository. The actual 1,500-node measurement is 5.17–5.25 ms per iteration of
in-process profile logic (entry S3). Do not place 373 ms on the same axis as
the 500-pod artifact.

## 3. Scale

### S1 — 500-pod single-host Kind cluster (largest real deployment-like evidence)

- **Artifacts:** `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json`
  (machine record) and `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.md`
  (narrative + reproduction steps). Supporting manifests:
  `deploy/kubernetes/scale-test/{kind-config.yaml,01-orchestrator.yaml,02-ipfs.yaml,03-node-agent.yaml,generate-cert-pool.sh,README.md}`.
- **What it shows:** 500/500 `node-agent` replicas Ready across two independent
  runs, 65.7–68.9% of a 13.46 GiB Docker Desktop VM, ~8.6 MiB RSS per
  `node-agent`, 5,544 orchestrator TPM verifications with 0 failures, and 421
  observed gradient submissions across 20 sampled pods at ~31 ms mean submit
  latency. It also records the fail-closed WASM verifier stub producing
  `proof_verification_failure_rate = 1.0` by design. At 700 replicas the
  control plane destabilizes (84% memory, etcd WAL/Docker Desktop disk I/O
  root cause), not memory or disk exhaustion.
- **Regenerate:** the 2026-08-10 capture is **not regenerable from repo** — no
  script emits `k8s_scale_deployment_test_2026-08-10.{json,md}`. Equivalent
  reruns are:
  - `REPLICAS=500 make run-kind-scale-test` (runs `scripts/run_kind_scale_test.sh`:
    builds `local/node-agent`/`local/orchestrator` images, creates the kind
    cluster from `deploy/kubernetes/scale-test/kind-config.yaml`, generates the
    cert pool, scales the StatefulSet, waits for the requested ready count). It
    does not write the JSON/MD evidence record.
  - `make run-kind-scale-evidence` (runs
    `scripts/run_kind_scale_matrix.sh` with default `REPLICAS_LIST=100,300,500`,
    then `scripts/collect_kind_scale_latency.sh`). This **is**
    regenerable and writes
    `results/go-live/evidence/kind-scale-matrix/summary.csv`,
    `pods_<n>.txt`, `statefulset_<n>.yaml`, `latency_capture.md`,
    `pod_timestamps.txt`, and per-pod logs.
  - `make collect-kind-scale-latency` for the latency capture alone.
- **Environment:** single-node `kind` on Docker Desktop, 16 vCPU / 13.46 GiB
  for the 2026-08-10 run; kubelet max pods 2000 and `/20` pod CIDR in the kind
  config (defaults cap one node at 254 pod IPs); local/manual tool, **not wired
  into CI** (per `deploy/kubernetes/scale-test/README.md`). A separate
  2026-08-16 codespace run (4 allocatable cores) reached 500/500 and hit
  `FailedScheduling` at 700 with 566 running / 134 pending — a different
  environment, not the same ceiling.
- **Does not prove:** multi-host, WAN, multi-tier/hierarchical aggregation, or
  anything at 10K/100K/1M/10M. The artifact's own `scope_disclaimer` says so.
  The 700-replica failure is a single-node etcd I/O ceiling, not an application
  defect, and says nothing about where a real multi-node ceiling would sit.
- **Citation status:** both JSON and MD exist. No generator exists for them.

### S2 — 500-node TPM-gated FL scale test (2026-02-23)

- **Artifacts:** `results/scale/tpm_fl_500node_scaling_commit_record.json`
  (full inline comments + quantitative summary) and
  `results/scale/500node_scale_test_manifest.json` (commit record only).
  Mirrored as `captured_artifacts/500node_scale_test_manifest.json`.
- **What it shows:** 100/250/500 tiers × 5 rounds, 15% Byzantine injection,
  10,000 samples / 20 features, IID partition. At 500: average round 217.044 ms
  (per-round 158.4 / 318.0 / 172.0 / 165.1 / 271.8 ms), attestation 141.5 ms
  (63.92% of round time), ~2,501 nodes/s throughput plateau, FedAvg
  aggregation 0.76 ms, final test accuracy 0.944 (from 0.832), 375/500 cumulative
  quarantines (rotating Byzantine cohort), 0 false positives / 0 false negatives,
  5/5 rounds. Attestation adds +179.9% over ungated time at 500.
- **Regenerate:** **not regenerable from repo.** No script, test, or workflow
  references this block; it is a commit record captured by an external agent on
  2026-02-23. The `sha256_record` in the manifest is a truncated
  (`46b9f8dc506bd2e4`) digest, so record integrity is not independently
  verifiable.
- **Environment:** as recorded in the commit message/comments — ThreadPoolExecutor
  fan-out (`max_workers=min(64,n_nodes)`), single-host-style parallel execution,
  30-participant-scale baseline of 20 nodes. The artifact does not record the
  host CPU/RAM/GPU, Go version, or dataset code.
- **Does not prove:** a production deployment, a WAN, or a general scaling law.
  The 20→500 factors (8.86× round, 11.6× attestation) are fitted observations,
  not a law. `CLAIM_BOUNDARY_V1` itself calls this a "large single-host-style
  scale test".
- **Citation status:** all three paths exist. No generator exists.

### S3 — 1,500-node CI swarm (runtime profile matrix + router soak)

- **Artifacts:** `test-results/swarm-runtime/scaled_swarm_benchmark_report.json`
  and `.md`; `captured_artifacts/scaled_swarm_benchmark_report_1500_2026-04-13.md`;
  `captured_artifacts/loaded_1500node_stress_capture_2026-04-13.md`;
  `captured_artifacts/router_metrics_{pre,post}_stress_2026-04-13.prom`;
  `results/metrics/fedavg_scale_gate_validation.json`.
- **What it shows:** 1500 safe and 1500 edge profile runs pass 200 iterations each;
  5.17 ms/iteration (safe, 1.034 s wall) and 5.25 ms/iteration (edge, 1.050 s
  wall) for the in-process profile path. A separate 40-cycle + 200-cycle router
  soak produced 1,000 requests at ~33.3 req/s with +0.53 s CPU and +2.8 MB RSS.
  The scale gate reports all profiles passed, throughput floor met (100 iter/s
  floor), but the FedAvg counters are all zero in the captured snapshots —
  the gate checks presence/floor, not traffic.
- **Regenerate:**
  - CI: `gh workflow run swarm-runtime-matrix.yml --ref main` (workflow_dispatch;
    default `node_counts=500,1000,1500`; also scheduled every 12 h). It writes
    `test-results/swarm-runtime/<n>_{safe,edge}.jsonl` and rebuilds the report
    via `python3 scripts/publish_swarm_runtime_benchmarks.py`.
  - Locally, the matrix commands are the two `MOHAWK_SWARM_NODE_COUNT=1500 ...
    go test -json ./test -run '^TestSwarmRuntimeProfileFromEnv$'` invocations
    (safe ratio 0.44/expect-failure false, edge 0.56/true), then
    `python3 scripts/publish_swarm_runtime_benchmarks.py`.
  - `make benchmarks-reproducibility` runs
    `scripts/benchmark_fedavg_compare.sh`, `publish_swarm_runtime_benchmarks.py`,
    and `scripts/validate_fedavg_scale_gates.py`.
- **Environment:** `ubuntu-latest` GitHub runner for CI; a local Windows host for
  the captured runs. In-process aggregator math plus a local router on
  `:8087`/`:8088`. No network partition, no WAN, no long-lived stragglers.
- **Does not prove:** real distributed scale, throughput under load, or the
  paper's 373 ms. The artifact itself says elapsed 0.000 s in the matrix and
  labels the path "profile-validation logic, not a long-running distributed
  soak test".
- **Citation status:** all listed paths exist. `results/metrics/fedavg_scale_gate_validation.json`
  exists and is internally consistent (ok true, zero counter deltas).

### S4 — 10,000-node synthetic smoke

- **Artifacts:** `test-results/swarm-runtime/runtime_10000_safe_count200.jsonl`,
  `runtime_10000_edge_count200.jsonl`, their `.time` files
  (`real=1.171` / `real=1.099`), and
  `test-results/swarm-runtime/scaled_swarm_benchmark_report.json` (10,000 rows
  present). Narrative: `captured_artifacts/fedavg_10k_node_runtime_evaluation_2026-04-13.md`.
- **What it shows:** 10,000 safe and edge profile runs pass 200 iterations;
  5.855 ms/iteration (safe, 1.171 s wall) and 5.495 ms/iteration (edge, 1.099 s).
  Per the narrative, this is "profile-validation logic over in-process aggregator
  math", not a distributed soak with network, router, queueing, or straggler
  dynamics.
- **Regenerate:** the exact captured commands are in the narrative:
  `MOHAWK_SWARM_NODE_COUNT=10000 MOHAWK_SWARM_MALICIOUS_RATIO=0.44 MOHAWK_SWARM_EXPECT_FAILURE=false ./scripts/go_with_toolchain.sh go test ./test -run '^TestSwarmRuntimeProfileFromEnv$' -count 200 -json > test-results/swarm-runtime/runtime_10000_safe_count200.jsonl`
  (and the `0.56`/`true` edge variant). Rebuild the report with
  `python3 scripts/publish_swarm_runtime_benchmarks.py`.
- **Environment:** local Windows host (the `.time` files record real/user/sys);
  in-process; 200 iterations per scenario.
- **Does not prove:** 10,000 live participants, network behaviour, or scaling
  from 1,500 to 10,000. The measured per-iteration time barely moves, which is
  what one expects from a profile/aggregation-math test, not evidence of
  horizontal scale.
- **Citation status:** JSONL, `.time`, report and narrative all exist.

### S5 — 1,000-node (1024 virtual-node) local simulator

- **Artifacts:** there is **no committed output**. The command is
  `make simulate-fl-1k`, which runs
  `cd sdk/python && python examples/flower_integrated/local_simulator.py --virtual-nodes 1024 --rounds 3 --ci`
  and prints one JSON line to stdout. The only recorded result is in
  `docs/lan-multinode-final-report.md:44`: 3,885.9 nodes/s, 0.791 s total, mean
  accuracy 0.94, loss 0.18, attributed to `phase6/flower-local-sim-1k.txt`.
  `phase6/` does not exist in this repository.
- **What it shows (at most):** that the Python simulator runs a 1,024-virtual-node
  × 3-round loop and emits throughput/mean-loss/mean-accuracy. It is a
  virtual-node loop with no orchestrator, no network, and no Byzantine
  participants.
- **Regenerate:** `make simulate-fl-1k` (real target, real script, real
  dependency: the Python SDK plus Flower). CI smoke is different and smaller:
  `.github/workflows/simulator-scale-smoke.yml` runs
  `--virtual-nodes 256 --rounds 2 --ci` and uploads
  `test-results/simulator-scale-smoke.json` (a CI artifact path; that file is
  not in this checkout).
  The 1,024-node run is **not captured anywhere**; rerunning it is the only way
  to reproduce a number, and it will not reproduce the recorded one without the
  missing log.
- **Environment:** local laptop, Python SDK, Flower simulator; the LAN report
  notes `make` was unavailable so recipes were run as underlying commands, in an
  isolated `uv` venv.
- **Does not prove:** a 1,000-node federation, Byzantine behaviour, or any
  distributed property. The ACADEMIC_PAPER's "1,000-node simulator target" is
  this kind of loop, not a deployment.
- **Citation status:** command target and script exist; the cited
  `phase6/flower-local-sim-1k.txt` and the `phase6/` directory do not.
  See `reports/evidence_gaps.md` G5.

### S6 — 10M-node Byzantine simulation

- **Artifacts:** `results/byzantine_10m_validation_report.json`; generator
  `scripts/test_byzantine_validation_10m.py`.
- **What it shows:** a configured `network_scale` of 10,000,000 with 2,000
  aggregators, 400 regional shards, 3 rounds, across four attack profiles
  (control plus poisoning/forgery/leakage variants). It records
  `proof_verification_rate: 1.0`, rejection/forgery/leakage detection rates,
  and — importantly — `privacy_budget_respected: false` in the control profile
  at RDP ε = 2.0. This is a resilience/accounting model check, not a 10M-node
  deployment.
- **Regenerate:** `python3 scripts/test_byzantine_validation_10m.py`
  (writes `results/byzantine_10m_validation_report.json`).
- **Environment:** Python simulation with a thread pool and a shard model; no
  network, no containers, no real proof system. Runtime is not recorded in the
  artifact.
- **Does not prove:** 10M-node operation, real Byzantine behaviour, or DP
  compliance. The control profile's `privacy_budget_respected: false` is a
  negative result and should be quoted as such.
- **Citation status:** report and script exist.

## 4. Latency and transport

### L1 — Multi-Krum aggregation 30.63 µs mean / 25.20 µs median / 32,648 ops/s

- **Artifacts:** the figures appear in `README.md:1016`,
  `sdk/python/README.md:568`, `CHANGELOG.md:1881`, and
  `docs/ACADEMIC_PAPER.md:1002` (Table 7). There is **no committed
  `benchmark-results.json`** and no committed benchmark JSON containing the run.
  `test-results/validation_results.json` lists `test_aggregate_nodes_performance`
  under benchmarks with `passed: 0` and
  `error_reason: "pytest-benchmark plugin not installed"`.
- **What it shows (only as much as the citations support):** a CI benchmark of
  `test_aggregate_nodes_performance` in `sdk/python/tests/test_benchmarks.py`,
  which benchmarks `node.aggregate(updates)` with one 2-element update. The
  workflow threshold is 1.0 ms mean / 3.0 ms p99 (`performance-gate.yml`), so
  30.63 µs is consistent with the gate, but the measured run itself is not in
  the repository.
- **Regenerate:** `.github/workflows/performance-gate.yml` runs
  `pytest sdk/python/tests/test_benchmarks.py --benchmark-only --benchmark-json=benchmark-results.json`
  on `ubuntu-latest` with `pytest-benchmark` installed. Locally, the equivalent
  is `cd sdk/python && python -m pytest tests/test_benchmarks.py --benchmark-only --benchmark-json=benchmark-results.json`
  (requires `pytest-benchmark` and a built Python shared library). The result
  is a CI artifact, not a committed one.
- **Environment:** GitHub-hosted runner for CI; the bundled run used
  Windows 11 / Python 3.13.13 / pytest 9.0.3 per `validation_results.json`.
- **Does not prove:** production aggregation cost, throughput at scale, or
  anything about the Go `internal` Multi-Krum implementation (the benchmark is
  the Python SDK client path). The 30.63 µs figure is also not the same
  measurement as the `BenchmarkAggregateParallel` ms-scale numbers in
  `docs/lan-multinode-final-report.md`.
- **Citation status:** all text references exist; no measurement artifact does.
  See `reports/evidence_gaps.md` G5.

### L2 — 500-pod gradient-submission latency and pod footprint

- **Artifacts:** `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json`
  (`performance_sample`: 20 nodes sampled, 421 submissions, mean 31 ms,
  `per_pod_memory_mb_observed: 8.6`) and the matching `.md`.
- **What it shows:** ~31 ms mean gradient-submission latency under 500 concurrent
  pods on 16 physical cores, and ~8.6 MiB RSS per pod idle-plus-light-load.
- **Regenerate:** not separately regenerable; it is a sampled field of the S1
  capture. An equivalent rerun is `REPLICAS=500 make run-kind-scale-test`
  plus manual `kubectl`/`crictl` sampling; `make run-kind-scale-evidence` writes
  the matrix and latency captures but not this JSON.
- **Environment:** as S1 (single-node kind, Docker Desktop, 16 vCPU / 13.46 GiB).
- **Does not prove:** tail latency, p95/p99, sustained load, or multi-host
  behaviour. 20 of 500 pods were sampled.

### L3 — Local libp2p transport benchmark (34.03 ms/op, 29.38 ops/s)

- **Artifacts:** `results/go-live/evidence/transport_performance_metrics_2026-08-10.json`,
  `transport_repeatability_2026-08-10.json`,
  `transport_benchmark_sweep_2026-08-10.json`, and the generators in
  `scripts/collect_transport_metrics.sh`, `collect_transport_repeatability.sh`,
  `collect_transport_sprint_evidence.sh`.
- **What it shows:** `BenchmarkProbeLocalEcho` at 34,034,750 ns/op
  (29.38 ops/s, 36,124 allocs/op, 3,674,378 B/op) on Windows 11 / Go 1.26.5;
  a 5-run repeatability sweep with median 33,584,173 ns/op (29.78 ops/s); and a
  3-pass congestion/delay/impairment sweep. These are local listener/dialer
  path measurements, explicitly not WAN or production throughput.
- **Regenerate:** `bash scripts/collect_transport_metrics.sh` (overwrites the
  JSON and writes `transport_bench.json`), then
  `bash scripts/collect_transport_repeatability.sh`, then
  `bash scripts/collect_transport_sprint_evidence.sh`. All require Go and the
  `cmd/transport-probe` package.
- **Environment:** Windows 11, Go 1.26.5, single host, loopback/private IP
  (`10.0.0.87`) for the local probes. The scripts hardcode the output filename
  and, for the metrics script, a fixed `generated_at_utc` of
  `2026-08-10T16:55:00Z` and a hardcoded `go1.26.5` environment string —
  reruns will look timestamped the same as the original.
- **Does not prove:** WAN latency, real network impairment, or attacker
  resistance. `CLAIM_BOUNDARY_V1` limits transport probes to "single-host
  impairment simulation shows the probe paths work".
- **Citation status:** JSONs and scripts exist.

### L4 — Partition/impairment/delay/topology probes

- **Artifacts:** `results/go-live/evidence/partition_probe_2026-08-10.json`,
  `transport_delay_probe_2026-08-10.json`,
  `transport_congestion_probe_2026-08-10.json`,
  `transport_impairment_probe_2026-08-10.json`,
  `docker_transport_topology_2026-08-10.json`; generators
  `scripts/run_partition_probe.sh`, `collect_transport_delay_probe.sh`,
  `collect_transport_congestion_probe.sh`, `collect_transport_sprint_evidence.sh`,
  `run_docker_transport_topology.sh`.
- **What they show:** that the listener/dialer path accepts a local dial
  (`partition_probe` records `dial_result.succeeded: 1`); delay/dial and
  congestion probes run and return their observed accept/reject outcomes; and a
  Docker bridge topology exposes the listener on both loopback and the bridge IP.
  The congestion/impairment probes record failed dials with `connectex ... actively
  refused`, which is an expected negative result, not a measured delay.
- **Regenerate:** `bash scripts/run_partition_probe.sh`,
  `bash scripts/collect_transport_delay_probe.sh`,
  `bash scripts/collect_transport_congestion_probe.sh`,
  `bash scripts/collect_transport_sprint_evidence.sh`,
  `bash scripts/run_docker_transport_topology.sh`.
- **Environment:** Windows 11, local libp2p probe binaries, Docker Desktop for
  the topology run.
- **Does not prove:** real partition behaviour, WAN latency, or congestion
  control under load. These are single-host impairment simulations; the
  repository does not claim otherwise.
- **Citation status:** all JSONs exist and their generators exist.

### L5 — Failure-injection latency validation (readiness gate, not a chaos run)

- **Artifacts:** `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.json`
  and `.md`; generator `scripts/validate_failure_injection_latency.py`
  (Makefile target `failure-injection-latency-check`).
- **What it shows:** four recorded chaos summaries (grafana 4 s, orchestrator 8 s,
  prometheus 21 s, tpm-metrics 9 s) against thresholds 120/120/120/90 s, plus
  `readiness_gate_ok`, `chaos_scenarios_found`, and
  `all_scenarios_within_threshold` all true, with no failures. This is a
  **gate over previously captured summaries**, not a new fault injection.
- **Regenerate:** `make failure-injection-latency-check`
  (`python3 scripts/validate_failure_injection_latency.py`, defaults
  `--readiness-report results/readiness/readiness-report.json`,
  `--chaos-dir chaos-reports`,
  `--slo-baseline results/go-live/evidence/slo_sli_baseline_2026-03-28.json`,
  and the two output paths above). Re-running rewrites both files.
- **Environment:** repository contents only; it re-reads readiness and chaos
  summaries, so it inherits whatever those runs used. It does not start
  containers.
- **Does not prove:** that a recovery actually happened at those latencies in a
  live stack, or that the chaos scenarios were executed against the current
  commit. It proves the recorded summaries pass the thresholds.
- **Citation status:** JSON and MD exist; generator and Makefile target exist.

### L6 — Recovery-time model (12/12 SLA, 85.1–85.4 ms)

- **Artifacts:** `results/recovery_time_report.json` (12 scenarios, 12 pass,
  worst case 85.3861 ms, best 85.1172 ms, SLA budget 100 ms, normal round 50 ms);
  related `results/fl/fault_tolerance_report.json` (4 servers, dropout 0/25%,
  re-sharding reconstruction error ~3.5e-17, recovery latency 100–200 ms).
- **What it shows:** a parameterized recovery model over 12 scenarios passes a
  100 ms SLA. The assumptions are explicit: 50 ms RTT, 4 servers, 84-byte model,
  1.0 GB/s memory, 1.0 GFLOP/s CPU, 1.25 GB/s network.
- **Regenerate:** **not regenerable from repo** — no generator was found that
  writes `results/recovery_time_report.json`. `fault_tolerance_report.json`
  likewise has no located generator in the repo (grep found none).
- **Environment:** model arithmetic only; no cluster, no process kill, no
  network partition.
- **Does not prove:** real recovery time, real failover, or behaviour under
  actual faults. It is a model with stated assumptions and should be labelled
  as such wherever quoted.
- **Citation status:** JSONs exist; no generator. See G9.

## 5. ZK costs

### Z1 — WeightUpdateCircuit, 9,569 constraints: 0.674815 ms verify / 38.00445 ms prove / 41.29 s setup

- **Artifact:** `results/zk/weight-proof-2026-11-18T17-29-20Z.json`
  (200 verify iterations: total 134.963 ms, mean 0.674815 ms; 20 prove
  iterations: total 760.089 ms, mean 38.00445 ms; one-time setup
  41,289.565 ms; 164-byte proof, 363-byte encoding; budgets 15/5,000/120,000 ms;
  `violations: []`). Corroborated by
  `results/evidence-package/run-20261118T174519Z/zk-bench.log`:
  `arity=8 constraints=9569 proof=164B encoded=363B`, `setup=42794.8ms prove=37.70ms/op verify=0.670ms/op`.
- **What it shows:** a point-in-time measurement of the compiled
  `WeightUpdateCircuit` on the machine/toolchain of 2026-11-18. Two independent
  captures the same day agree to ~1% (0.6748 vs 0.670 verify; 38.00 vs 37.70
  prove).
- **Regenerate:** `go run ./cmd/zkweightbench -out results/zk` (the exact CI
  step in `.github/workflows/zk-circuit-gate.yml`) **does not reproduce this
  file**: it regenerates `weight-proof-latest.json` and a new timestamped file
  for the *current* circuit, which is 11,165 constraints (entry Z2). The
  9,569-constraint run is **not regenerable from repo at the pinned revision**
  (the JSON has no `git_sha`, and no commit is recorded). The evidence-package
  log is likewise a historical capture; `make evidence-package` rebuilds the
  package from the current tree, which will measure the current circuit.
- **Environment:** host Go bench of the real gnark Groth16 prover/verifier,
  200/20 iterations, one simulated in-process 3-party MPC setup
  (`single_party_dev`, not a real ceremony). Machine and OS are not recorded
  in the JSON.
- **Does not prove:** Groth16/q-SDH knowledge soundness, a real trusted setup,
  production verifier latency, or hardware-independent cost. `CLAIM_BOUNDARY_V1`
  says exactly this: point-in-time measurements on the stated circuit and
  machine, no 10 ms verifier claimed.
- **Citation status:** file exists and matches the numbers the control docs
  quote — **except that the control docs cite `weight-proof-latest.json` rather
  than this dated file** (see G1).

### Z2 — `results/zk/weight-proof-latest.json` (legacy compatibility circuit: 11,165 constraints, 1.703125 ms / 55.5 ms / 76.81 s)

- **Artifact:** `results/zk/weight-proof-latest.json`
  (and the identical `results/zk/weight-proof-2026-12-01T01-37-34Z.json`):
  11,165 constraints, 200 verify iterations (total 340.625 ms, mean
  1.703125 ms), 20 prove iterations (total 1,110 ms, mean 55.5 ms), setup
  76,811.333 ms, 164-byte proof, 395-byte encoding, budgets 15/5,000/120,000 ms,
  no violations. The 2026-12-04 re-run
  `results/zk/weight-proof-2026-12-04T16-20-43Z.json` records the same
  constraints/proof/encoding/budgets with 20 prove iterations (total 789.461 ms,
  mean 39.47305 ms), 200 verify iterations (total 144.651 ms, mean 0.723255 ms),
  setup 44,642.571 ms, no violations.
- **What it shows:** the measured cost of the legacy compatibility circuit revision. This is the correct artifact for that circuit's cost, not for the optional seeded circuit (see Z3), and it is what `docs/ACADEMIC_PAPER.md` Table 7 uses (1.703 ms, 587 ops/s).
- **Regenerate:** `go run ./cmd/zkweightbench -out results/zk` (CI:
  `.github/workflows/zk-circuit-gate.yml`, path filter on
  `internal/zkweight_circuit.go`, `cmd/zkweightbench/**`, and tests). It writes
  `weight-proof-latest.json` plus `weight-proof-<UTC stamp>.json` and exits
  non-zero on budget violation. No `git_sha` is recorded unless `GITHUB_SHA` is
  set.
- **Environment:** host bench; the JSON records arity 8 and constraints but not
  the host, OS, Go version, or circuit source revision.
- **Does not prove:** knowledge soundness, a real trusted setup, or production latency. The legacy compatibility circuit is 11,165 constraints, not the 9,569 in the older capture; the optional seeded circuit is 18,341 (Z3). Mixing the legacy and seeded figures is the error to avoid; the 9,569/0.675/38 capture is historical.
- **Citation status:** file exists. It supports the legacy compatibility circuit, not the 9,569/0.675/38 historical capture or the 18,341 seeded circuit.

### Z3 — Seeded circuit (optional mode, development setup): 18,341 constraints, 0.90236 ms verify / 80.19333 ms prove / 131.746 s setup

- **Artifact:** `results/zk/weight-proof-seeded-latest.json`
  (and `weight-proof-seeded-2026-12-03T20-23-12Z.json`, plus the independent
  2026-12-04 re-run `weight-proof-seeded-2026-12-04T16-15-58Z.json`):
  the 2026-12-03 file records 18,341 constraints, 50 verify iterations
  (total 45.118 ms, mean 0.90236 ms), 3 prove iterations (total 240.58 ms,
  mean 80.19333 ms), setup 131,746.089 ms, 164-byte proof / 459-byte
  envelope, budgets 15/5,000/600,000 ms, no violations. The 2026-12-04
  re-run records the same constraints/proof/envelope/budgets with 3 prove
  iterations (total 197.449 ms, mean 65.816333 ms), 50 verify iterations
  (total 36.958 ms, mean 0.73916 ms), setup 95,418.322 ms, no violations.
- **What it shows:** the development-mode seeded circuit (`WeightUpdateCircuitSeeded`, deterministic centered 16-bit truncated PRF noise) at a larger constraint count. It is explicitly a development setup, not a production ceremony. It is the production private-seed path (`production_path_tested`), but not production-proven: the Lean relation is over a surrogate hash, Groth16/q-SDH soundness is not formalized, and there is no DP guarantee.
- **Regenerate:** `go run ./cmd/zkweightseededbench -out results/zk` (CI:
  `.github/workflows/zk-seeded-circuit-gate.yml`, which also runs the
  seeded/production-path Go tests and enforces the budget fields). It writes
  `weight-proof-seeded-latest.json` plus timestamped files.
- **Environment:** host bench, simulated development setup; 3 prove iterations
  is a small sample.
- **Does not prove:** production soundness or a real setup. The seeded noise is
  a deterministic PRF construction for development.
- **Citation status:** files exist.

### Z4 — Goal-B sampled consistency check: 4,110 ns/op, 1,808 B/op, 72 allocs/op

- **Artifact:** `results/zk/goal_b_benchmark.md` (measured 2026-12-01 on branch
  `research/optional-zk-modes`, AMD Ryzen AI 7 350 / Radeon 860M, Windows, Go
  1.27.4; 505,400 iterations).
- **What it shows:** a Freivalds-style sampled Make/Verify round-trip at
  4,110 ns/op (~1.03 µs/sample, s=4). It is a Go microbenchmark of a sampled
  check, not a SNARK proof system cost.
- **Regenerate:** `go test ./internal/optional/sampledcheck/ -bench=BenchmarkRoundTripPerSample -benchmem -run=^$`
  on branch `research/optional-zk-modes` (the branch exists locally). The
  branch is not `main`; a clone from `main` will not contain the package.
- **Environment:** the recorded host above; the benchmark file is in the
  research branch, not in the default checkout.
- **Does not prove:** SNARK proving/verifying cost, knowledge soundness, or
  production verifier latency.
- **Citation status:** markdown artifact and branch exist; the benchmark source
  is branch-only.

### Z5 — Lean constant-cost verifier model (three operations, not a latency)

- **Artifacts:** `proofs/LeanFormalization/Theorem5Cryptography.lean`
  (`theorem5_verifyops_constant`, `theorem5_constant_ops`, etc.),
  `proofs/cryptography.md` (efficiency paragraph), and the generated
  `docs/FORMAL_CLAIM_BOUNDARY.md` row 21.
- **What it shows:** a formal model in which verification is a constant number
  of operations (three), and a circuit relation for `WeightUpdateCircuit`.
  This is an abstract cost model, explicitly not a latency measurement.
- **Regenerate:** `cd proofs && lake build LeanFormalization` (or
  `make verify-formal-proofs`, which adds
  `scripts/ci/lint_formal_proof_claims.py`). Requires the Lean toolchain and
  Mathlib (`proofs/lake-manifest.json`); the build is gated by
  `.github/workflows/verify-formal-proofs.yml`. **Not executed in this
  environment.**
- **Environment:** Lean 4 / Mathlib, Ubuntu CI. The model has no notion of
  milliseconds.
- **Does not prove:** Groth16/q-SDH soundness, the real 110-round MiMC cipher's
  constants, a real trusted setup, or runtime cost. It does not measure the
  0.675/38 ms figures; those come from Z1/Z2.
- **Citation status:** source files exist. The build was not run here.

## 6. Attestation and go-live gates

### A1 — Advisory go-live gate (pass with two warnings)

- **Artifacts:** `results/go-live/go-live-gate-report.json`
  (`ok: true`, `host_preflight_mode: "advisory"`, warnings: host UDP/sysctl
  tuning preflight failed; host attack surface preflight failed — unexpected
  public TCP listeners), plus
  `results/go-live/evidence/go_live_gate_advisory_2026-03-28.json` (the same
  checks, no attack-surface block, one warning).
- **What it shows:** the go-live validator accepts the advisory mode with 10
  required attestations present and self-attested, readiness report ok, chaos
  summary ok, and records two host-preflight failures as warnings. It does
  **not** show production kernel tuning or a clean host attack surface.
- **Regenerate:** `make go-live-gate-advisory`
  (`python3 scripts/validate_go_live_gates.py --host-preflight-mode advisory`),
  which writes `results/go-live/go-live-gate-report.json`.
  **Note:** `make go-live-gate` has no mode flag and the script's default mode
  is `strict`; it would fail on this host (see A2).
- **Environment:** repository plus the host preflight scripts
  (`scripts/validate_host_network_tuning.sh`,
  `scripts/validate_host_attack_surface.sh`). No cluster is required.
- **Does not prove:** independent review, production tuning, or a clean attack
  surface. The two warnings are exactly the properties that strict mode would
  fail on.
- **Citation status:** report exists; generator and Makefile targets exist.
  The committed report is the advisory snapshot, not the default-mode output.

### A2 — Strict go-live gate (fails on host tuning; correctly)

- **Artifacts:** `results/go-live/evidence/go_live_gate_strict_2026-03-28.json`
  (`ok: false`, `host_preflight_mode: "strict"`,
  `host_network_tuning_enforced: true`,
  `failures: ["host UDP/sysctl tuning preflight failed"]`), and
  `results/go-live/strict-host-evidence.md`.
- **What it shows:** strict mode enforces the UDP/sysctl preflight and this
  development container does not meet production `net.core.rmem_*`/`wmem_*`
  thresholds. That is the gate working, not a release approval.
- **Regenerate:** `make go-live-gate-strict`
  (`python3 scripts/validate_go_live_gates.py --host-preflight-mode strict`).
  It writes `results/go-live/go-live-gate-report.json` (overwriting the advisory
  snapshot) and prints the report path; the dated evidence file is a historical
  capture.
- **Environment:** this host, unmodified kernel tunables. The required sysctl
  commands are in `results/go-live/strict-host-evidence.md`.
- **Does not prove:** that a production host would pass, or that the strict run
  was executed on the same host as the advisory run. It proves the strict gate
  refuses an untuned host.
- **Citation status:** JSON and MD exist; generator exists.
  **`results/go-live/README.md` also claims a 2026-04-17 strict pass file
  (`evidence/go_live_gate_strict_2026-04-17.json`) that does not exist** — see
  G4.

### A3 — Ten go-live attestations (all self-attested)

- **Artifacts:** the nine package attestations in
  `results/go-live/attestations/` — `security_audit.json`,
  `penetration_test.json`, `threat_model_refresh.json`,
  `dependency_sla_baseline.json`, `fips_evidence_bundle.json`,
  `backup_restore_drill.json`, `soak_scale_rehearsal.json`,
  `incident_escalation_drill.json`, `runbook_published.json` — plus
  `results/go-live/attestations/tpm_attestation_production_closure.json`
  (ten files total). Each has `status: self_attested`, `independent_review: false`,
  an owner, a date, and a list of evidence paths.
- **What it shows:** the named owners have recorded that the corresponding
  package exists and is complete for the release candidate. It does not show
  that any external party reviewed it. `SECURITY.md` and
  `results/security-audit/*` say the same: internal review, not an
  independent audit.
- **Regenerate:** the nine package attestations are hand-maintained JSON; there
  is no generator. `make go-live-gate` only validates presence and
  self-attestation. The TPM closure attestation is generated by
  `python3 scripts/build_tpm_signoff_bundle.py` from per-platform rows
  (`--rows-dir test-results/tpm-signoff/rows` by default).
- **Environment:** repository contents; the validator reads the attestations
  and the readiness/chaos artifacts.
- **Does not prove:** audit completion, penetration-test execution, FIPS
  validation, or backup/restore success. The attestation notes say so in most
  cases. `docs/CLAIM_BOUNDARY_V1` §3.1 makes the CertiK handoff and PENDING
  remediation explicit.
- **Citation status:** all eleven files exist. **However**, the TPM closure
  attestation's evidence paths
  (`test-results/tpm-signoff/{linux,windows,macos}/tpm_tests.log` and
  `go_version.txt`) do not exist — see G3.

### A4 — TPM production closure (self-attested, 3/3 platforms, ga_ready false)

- **Artifacts:** `results/go-live/evidence/tpm_closure_summary_2026-04-11.json`,
  `.../tpm_closure_summary_2026-04-11.md`,
  `.../tpm_attestation_closure_validation_2026-04-11.json`,
  `.../tpm_attestation_cross_platform_matrix_2026-04-11.json` and `.md`,
  `results/go-live/attestations/tpm_attestation_production_closure.json`;
  generators `scripts/validate_tpm_attestation_closure.py`,
  `scripts/generate_tpm_closure_summary.py`,
  `scripts/build_tpm_signoff_bundle.py`; Makefile targets
  `tpm-attestation-closure-check` and `tpm-closure-summary`.
- **What it shows:** the closure validator reports all three platforms present,
  passing, and with evidence; `closure_ok: true`, `attestation_approved: true`,
  but `ga_ready: false` and `go_live_strict_ok: false`. The matrix records
  Go 1.25.9 on linux/amd64, windows/amd64, and darwin/arm64.
- **Regenerate:** `make tpm-attestation-closure-check` writes the validation
  JSON/MD; `make tpm-closure-summary` writes the summary JSON/MD (it selects
  the latest matrix/validation/strict/advisory/attestation files by glob). The
  underlying matrix is produced by `build_tpm_signoff_bundle.py` from
  `test-results/tpm-signoff/rows/**/row.json` (or per-platform `row.json`
  files). **Those row files are not in the repo**, so the matrix cannot be
  regenerated here; see G3.
- **Environment:** Windows/Linux/macOS runners per the matrix; the closure
  check itself is repository-only.
- **Does not prove:** hardware TPM attestation independence, production TPM
  provisioning, or GA readiness. The attestation is `self_attested` and
  `ga_ready: false`.
- **Citation status:** JSON/MD/validation exist. The per-platform evidence
  logs they cite do not.

### A5 — Release-candidate archive (2026-03-26)

- **Artifacts:** `results/archive/release-candidate-20260326T002929Z/`
  (`go-live-gate-report.json`, `readiness-report.json`, `readiness-digest.md`,
  `FINAL_RELEASE_NOTE.md`, `RELEASE_PACKAGE_MANIFEST.json`,
  `release-candidate-20260326T002929Z-package.tar.gz`).
- **What it shows:** a frozen snapshot of the go-live/readiness bundle for the
  2026-03-26 release candidate, with a package manifest. It is a historical
  archive, not the current gate.
- **Regenerate:** **not regenerable from repo** — it is an archived package.
  The tarball and manifest are the artifact.
- **Environment:** as recorded in the archived reports (2026-03-26, Go
  1.25.8 per the one-click pipeline report).
- **Does not prove:** a GA release was cut or approved. `CLAIM_BOUNDARY_V1`
  §3.2 is explicit: GA closure means the evidence bundle and gate artifacts are
  complete, not that a release was approved or cut.
- **Citation status:** all paths exist.

### A6 — Golden-path E2E and one-click pipeline

- **Artifacts:** `results/go-live/golden-path-report.json` and `.md`
  (`ok: true`), `results/readiness/one-click-pipeline-report.json`/`.md`
  (PASS, 9 steps, 2026-03-28), `results/readiness/readiness-report.json`
  (`ok: true`, 22 checks), and the full-validation bundle
  `results/test-bundles/full-validation-final-20260329T121007Z/`
  (`SUMMARY.md`, `commands.txt`, `status.tsv`, `artifacts/`).
- **What it shows:** the golden-path E2E and a nine-step one-click pipeline
  passed on 2026-03-28; a five-command full-validation bundle (make lint,
  make verify, make test-python-sdk, forensics-rehearsal, golden-path-e2e)
  completed with exit code 0 on 2026-03-29.
- **Regenerate:** `make golden-path-e2e` (writes the golden-path report);
  `make one-click` is not a target — the pipeline is
  `scripts/mainnet_one_click.sh` (Makefile `mainnet-one-click`); the full
  validation bundle is produced by the CI workflows
  `.github/workflows/full-validation-pr-gate.yml` and
  `full-validation-scheduled-deep.yml` (check the workflow for the exact
  command list; the bundle's `commands.txt` records `make lint`, `make verify`,
  `make test-python-sdk`, `make forensics-rehearsal`,
  `make golden-path-e2e`).
- **Environment:** the bundled runs used the repository's pinned Go toolchain
  and a local Docker/Prometheus/Grafana stack (per the one-click report and
  readiness checks). Exact runner OS is not recorded in the bundle.
- **Does not prove:** production readiness. CI/`make verify` green is not
  assurance; the readiness report checks metric presence and health, not
  correctness under load.
- **Citation status:** reports and bundle exist. The bundle is a directory plus
  tarball; the tarball for the `final` run is present.

## 7. Chaos and failure

### C1 — Chaos readiness drills (four scenarios, recovery 4–21 s)

- **Artifacts:** `chaos-reports/{tpm-metrics,orchestrator,prometheus,grafana}-summary.json`,
  the corresponding `-baseline.json`, `-failure.json`, and `-recovery.json`;
  `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.{json,md}`.
  Summary values: grafana 4 s / 120 s threshold; orchestrator 19 s / 90 s;
  prometheus 21 s / 120 s; tpm-metrics 9 s / 90 s; all `recovery_latency_ok: true`.
  The `-failure.json` files show the gate correctly failing during the outage
  (grafana: connection refused; orchestrator: `targets_up: false`,
  `failures: ["target not healthy: orchestrator:9091"]`).
- **What it shows:** the compose monitoring stack can be stopped and restarted
  and the readiness gate transitions fail during the outage and pass after
  recovery, within the thresholds. The failure captures are the important
  half: they demonstrate the gate detects the outage rather than passing it.
- **Regenerate:** `RECOVERY_LATENCY_MAX_SECONDS=120 bash scripts/chaos_readiness_drill.sh tpm-metrics chaos-reports`
  (per scenario: `tpm-metrics|orchestrator|prometheus|grafana`), or
  `gh workflow run mainnet-chaos-gate.yml --ref main` (matrix over all four,
  `RECOVERY_LATENCY_MAX_SECONDS=120`). The script requires the full compose
  stack (`docker-compose-wrapper.sh`) with Prometheus on `:9090`, Grafana on
  `:3000`, and the four targets up; it is not a unit test.
- **Environment:** Docker Compose stack (orchestrator, prometheus,
  tpm-metrics, pyapi-metrics-exporter, grafana) on a Linux CI runner per the
  workflow; the captured summaries are from an earlier local run with
  scenario-specific thresholds (90 s for orchestrator/tpm, 120 s for the
  others). Re-running rewrites the same filenames.
- **Does not prove:** fault injection into the FL protocol itself (node loss,
  Byzantine participation, network partition between agents), multi-host
  behaviour, or recovery under load. The scenarios stop a monitoring target,
  not the federation.
- **Citation status:** summaries, baseline/failure/recovery files, generator
  script, and workflow all exist.

### C2 — 10M Byzantine validation (failure/forgery/leakage profiles)

- **Artifact:** `results/byzantine_10m_validation_report.json`;
  generator `scripts/test_byzantine_validation_10m.py`.
- **What it shows:** four profiles at 10M configured nodes/2,000 aggregators/400
  shards/3 rounds, recording proof-verification rate, rejection, forgery
  detection, leakage detection, and `privacy_budget_respected`. The control
  profile records `privacy_budget_respected: false` at ε = 2.0.
- **Regenerate:** `python3 scripts/test_byzantine_validation_10m.py`
  (overwrites the report). Runtime and host are not recorded.
- **Environment:** Python simulation with a thread pool and shard model; no
  network or real proofs.
- **Does not prove:** 10M-node operation, real Byzantine detection, or DP
  compliance. It is a model check, and the control profile's privacy result is
  a negative finding.
- **Citation status:** report and script exist.

### C3 — Recovery-time and fault-tolerance models

- **Artifacts:** `results/recovery_time_report.json`,
  `results/fl/fault_tolerance_report.json`, `results/fl/manifest.json`,
  `results/fl/fedavg_scaling_report.json`, `results/fl/fl_latency_model_report.json`.
- **What it shows:** a 12-scenario recovery model with 12/12 SLA passes at
  ~85 ms, and a 4-server fault-tolerance report with dropout 0/25% and
  re-sharding reconstruction error ~3.5e-17. These are models/synthetic runs,
  not live failover.
- **Regenerate:** **not regenerable from repo** — no generator was found for
  `recovery_time_report.json` or `fault_tolerance_report.json`.
  The `results/fl/*.json` files are commit-style reports with no located
  generator either.
- **Environment:** parameter arithmetic and in-process simulation; 4 servers,
  50 ms RTT, 84-byte model, 1.0 GB/s memory, 1.0 GFLOP/s CPU.
- **Does not prove:** real recovery latency, real failover, or behaviour under
  actual faults. See G9.
- **Citation status:** files exist; no generator.

## 8. Refinement bridges (Go ↔ Lean)

### R1 — Refinement alignment check (current, passing)

- **Artifact:** `results/proofs/refinement_check.json`
  (`ok: true`, 12 Lean files, 4 Go files, `lean_missing: {}`,
  `go_missing: {}`). Checked files: `Refinement/{BFT,Convergence,DLP,Ledger,MultiKrum,RDPAccountant,Straggler,Transport,ZKCircuit}.lean`,
  `Specification/{Communication,Privacy,System}.lean`; Go
  `internal/multikrum.go`, `internal/network/transport.go`,
  `internal/rdp_accountant.go`, `internal/token/ledger.go`.
- **What it shows:** the checked-in Go symbols and Lean declarations exist and
  the refinement-specification alignment script finds no missing files. It is a
  **symbol/structural alignment check**, not a proof that the Go implementation
  refines the Lean semantics; the Lean side is the theorem, the Go side is a
  bridge predicate.
- **Regenerate:** `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/ --json > results/proofs/refinement_check.json`
  — this is the exact step in `.github/workflows/verify-formal-proofs.yml`.
  **Executed 2026-12-04**: it reproduced the committed JSON exactly (`ok: true`,
  no missing files).
- **Environment:** Python 3 stdlib only, repository checkout; no Lean build,
  no network.
- **Does not prove:** cross-language semantic equality. Lean cannot invoke Go;
  the correspondence is exercised, not proved (`CLAIM_BOUNDARY_V1` §2).
- **Citation status:** JSON exists; generator and workflow step exist; command
  re-run and matched.

### R2 — Lean build of Specification/Refinement/LeanFormalization

- **Artifacts:** the Lean sources themselves — `proofs/Refinement/*.lean` (12
  files, including `MultiKrum.lean`, `Straggler.lean`, `ZKCircuit.lean`,
  `RDPAccountant.lean`, `Transport.lean`, `Convergence.lean`, `DLP.lean`,
  `Ledger.lean`, `BFT.lean`, `AsyncConvergence.lean`, `GaussianApproxDP.lean`,
  `SignedZeroFix.lean`), `proofs/Specification/*.lean`, and
  `proofs/LeanFormalization/*.lean`.
- **What it shows (by construction):** the build target that CI runs. It is
  the formal side of the refinement bridges; the Go side is R1's alignment
  check.
- **Regenerate:** `cd proofs && lake build LeanFormalization Specification Refinement`
  (the `verify-formal-proofs` Makefile target), plus
  `python3 scripts/ci/lint_formal_proof_claims.py --repo-root .`.
  **Not executed in this environment** (would compile the full Mathlib-backed
  build; CI is the authority). `lake`/`lean` are present in the sandbox but
  the build was deliberately not run to avoid mutating `proofs/.lake`.
- **Environment:** Lean toolchain pinned in `proofs/lean-toolchain`, Mathlib
  from `proofs/lake-manifest.json`, Ubuntu CI with a mathlib cache.
- **Does not prove:** anything about the Go binary at runtime; and the
  refinement theorems are conditional on the stated hypotheses (e.g. the
  `FloatOrderLaws`, `Fact (Nat.Prime q)`, `SchnorrDLHard`,
  `Ed25519GroupLaws` standing assumptions).
- **Citation status:** sources exist; build not run.

### R3 — Formal validation report and theorem index

- **Artifacts:** `results/proofs/formal_validation_report.json`
  (7 claims; status counts 2 `fully_formalized`, 1 `gaussian_rdp_derived`,
  2 `model_verified`, 1 `surrogate_verified`,
  1 `surrogate_verified_with_cast_bridge`; 71 input hashes and a Merkle root),
  `results/proofs/formal_theorem_index.txt` (66 lines, 62 module file names),
  `results/proofs/formal_traceability_matrix_snapshot.md`, and the packaged
  `results/proofs/formal-verification-bundle/` (75 files, Merkle root
  `93c1ec50...`) plus `results/proofs/formal-verification-bundle.tar.gz`.
- **What it shows:** a generated, self-checked summary of the formal validation
  run and a snapshot of the traceability matrix. It is a report over inputs,
  not an independent proof.
- **Regenerate:** `make refresh-formal-validation`
  (`python3 scripts/ci/generate_formal_validation_report.py --repo-root .`);
  check mode `make validate-formal`
  (`... --check`). Packaging:
  `make package-formal-verification-artifacts`
  (`scripts/ci/generate_formal_proof_artifacts.sh`).
  **Not executed here** (would rewrite the validated artifact and its hashes).
- **Environment:** Python stdlib + the Lean toolchain for the underlying build;
  CI on Ubuntu.
- **Does not prove:** that the report's input hashes match the current tree
  after unrelated edits, or that the formal claims cover the Go runtime. The
  report is a snapshot with a recorded Merkle root.
- **Citation status:** report, index, snapshot, bundle and tarball exist.

### R4 — Generated one-page formal claim boundary

- **Artifact:** `docs/FORMAL_CLAIM_BOUNDARY.md` (121 lines; header says generated
  from `proofs/FORMAL_TRACEABILITY_MATRIX.md` (49 rows) and
  `proofs/theorem_claims.json` (7 records); "40 of 49 rows carry a
  machine-checked core").
- **What it shows:** a mechanical classification of the 49 matrix rows into
  proved / assumed / only-tested, plus a static reviewer-evidence index. It is
  generated, not hand-written, and its counts are derived.
- **Regenerate:** `python3 scripts/ci/generate_formal_claim_boundary.py --repo-root .`
  (default output `docs/FORMAL_CLAIM_BOUNDARY.md`); check mode
  `python3 scripts/ci/generate_formal_claim_boundary.py --repo-root . --check`.
  **Executed 2026-12-04:** `--check` passed ("formal claim boundary check
  passed"), so the checked-in doc is in sync with the matrix.
- **Environment:** Python 3 stdlib only.
- **Does not prove:** that the matrix's statuses are correct; it reports what
  the matrix says. It is a projection, not an independent audit.
- **Citation status:** doc exists; generator and `--check` verified.

### R5 — `results/refinement/` (the promised Go↔Lean evidence index)

- **Status: PENDING / does not exist.** `docs/AUDIT_ASSURANCE_STATUS.md` row
  "Go↔Lean correspondence" says the index is to follow in `EVIDENCE_INDEX.md`,
  and the assurance table names `results/refinement/` as the location of
  pinned vectors and replayed traces. That directory is **not present**; another
  agent owns `results/refinement/` and `reports/refinement_coverage.md` in this
  review. This index references it as pending and does not create it.
- **What would belong there:** the pinned-vector and replayed-trace artifacts
  that make the Go↔Lean correspondence empirical rather than asserted.
- **Regenerate:** not applicable (not created by this index; owned elsewhere).
- **Does not prove:** anything by its absence; it is a coverage gap, not a
  negative result. See `reports/evidence_gaps.md` P1.

### R6 — Formal verification bundle and evidence package

- **Artifacts:** `results/proofs/formal-verification-bundle/` (75 files,
  Merkle root `93c1ec507f020c70573c30394e15a836b48cdad69b6074a86a33c81833a3bae3`),
  `results/proofs/formal-verification-bundle.tar.gz`,
  `results/evidence-package/run-20261118T174519Z/manifest.json` (50 files,
  Merkle root `83f1bdf081931fe8e9fc11561234c722ed078c4bc4cd12ca5703785f7759fc7a`),
  and the package's `formal/bundle.log`, `zk/`, `dp-accounting.log`,
  `zk-bench.log`.
- **What it shows:** a packaged, hash-listed snapshot of the formal build
  inputs and an evidence-package run that includes the ZK measurement log
  (9,569 constraints, 42.795 s setup, 37.70 ms/op prove, 0.670 ms/op verify).
  The manifest lets a third party verify file membership and hashes.
- **Regenerate:** `make package-formal-verification-artifacts` and
  `make evidence-package` (`scripts/run_evidence_package.sh`). Both rebuild
  from the current tree and will produce new timestamps/hashes, not the
  archived ones.
- **Environment:** containerized/Lean build per the scripts; the archived
  package is from 2026-11-18.
- **Does not prove:** that the bundle's hashes match the current `proofs/` tree
  (they are a snapshot), or that the evidence package run is reproducible
  bit-for-bit.
- **Citation status:** bundle, manifest, tarball and evidence package exist.

## 9. Coverage and what this index does not do

**Entry count:** 32 entries — S1–S6 (6), L1–L6 (6), Z1–Z5 (5), A1–A6 (6),
C1–C3 (3), R1–R6 (6).

**Crosswalk:** every entry maps to at least one row of
`docs/AUDIT_ASSURANCE_STATUS.md`:

| Assurance row | Entries |
|---|---|
| Lean formal verification | Z5, R2, R3, R4, R6 |
| Go↔Lean correspondence | R1, R5 (pending) |
| Largest reproducible scale | S1–S6 |
| Multi-host / WAN | none (explicitly **None**) |
| Performance (ZK / aggregation) | L1, L2, L3, L4, Z1–Z4 |
| Security controls in code | A1–A4, C1–C2 |
| Supply-chain / release provenance | A5, R6 |
| Compliance (EU AI Act) | none (**Not claimed**) |
| Attestation integrity | A1–A4 |
| Documentation consistency | R4 |

**What this index does not do:**

- It does not prove any claim, upgrade any assurance row, or substitute for
  the Lean build, the go-live gate, or an independent review.
- It does not re-run full-scale experiments. Full kind runs, the Lean build,
  and the 10M/10M simulations were not executed here.
- It does not make `results/refinement/` (pending) or any file outside
  `EVIDENCE_INDEX.md` and `reports/evidence_gaps.md`.
- It does not edit frozen control documents
  (`docs/CLAIM_BOUNDARY_V1.md`, `docs/AUDIT_ASSURANCE_STATUS.md`).

**Remaining unverifiable from this checkout:** the 9,569-constraint ZK run at
its pinned revision (no git_sha/commit recorded); the 1,024-node simulator
output (not captured; cited `phase6/` file missing); the TPM per-platform
evidence logs (paths in the matrix do not exist); the 2026-04-17 strict gate
(file cited by `results/go-live/README.md` is absent); the recovery-time and
fault-tolerance reports (no generators); the 30.63 µs benchmark run (no
committed benchmark JSON); the 10M simulation's runtime/host; and
`results/refinement/` (owned elsewhere, not yet present).