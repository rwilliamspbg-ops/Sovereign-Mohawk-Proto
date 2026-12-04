# Evidence Gaps — Broken, Non-Regenerable, and Unverifiable Citations

**Index:** `EVIDENCE_INDEX.md` (32 entries)
**Prepared:** 2026-12-04 (America/Vancouver)
**Commit audited:** `38955441fd5ceebd5cfae10d589fee277f781379` (`audit/readiness-v1`); follow-up `b516ea9a6` integrated P1/P2 and the paper/go-live corrections.
**Scope:** every artifact path and regeneration command cited by `EVIDENCE_INDEX.md`,
plus the key control-document citations that the index relies on.

This file separates three different problems, because they need different fixes:

1. **Broken / mismatched** — a cited path does not exist, or contains different
   numbers than the claim attached to it. These must be corrected at the source.
2. **Non-regenerable** — the path exists, but no script, Makefile target, or
   workflow in this repository can produce it again. That is acceptable for a
   point-in-time capture only if it is labelled as such.
3. **Unverifiable here** — the artifact exists and is real, but the claim
   depends on a host, toolchain, or run that is not recorded and cannot be
   reproduced from the checkout.

No frozen control document was edited. No file outside this report and
`EVIDENCE_INDEX.md` was created or modified by the audit itself. The two
files P1–P2 name were delivered after the audit by the main agent and are
marked delivered in §5; they are the only files created outside this audit
as a result of this review.

## 1. Summary

| Class | Count | IDs |
|---|---:|---|
| Broken / mismatched citations (path missing or numbers differ) | 9 | G1–G9 |
| Non-regenerable citations (exists, no generator) | 9 | N1–N9 |
| Unverifiable from this checkout (real artifact, missing host/run metadata) | 5 | U1–U5 |
| Pending files owned elsewhere (resolved after audit) | 2 | P1–P2 (delivered 2026-12-04) |

The single most consequential problem is **G1**: the control documents cite
`results/zk/weight-proof-latest.json` for the 0.675 ms / 38 ms / 9,569-constraint
figures, but that file contains a different circuit revision (11,165 constraints,
1.703 ms / 55.5 ms). The 0.675/38 numbers are real — they are in
`results/zk/weight-proof-2026-11-18T17-29-20Z.json` and in the
`results/evidence-package/run-20261118T174519Z/zk-bench.log` — but they are not
in the path named by `docs/CLAIM_BOUNDARY_V1.md` and
`docs/AUDIT_ASSURANCE_STATUS.md`.

## 2. Broken or mismatched citations

### G1 — ZK: superseded 9,569/0.675/38 figures were attached to the current artifact — **RESOLVED 2026-12-04**

- **Cited in:** `docs/CLAIM_BOUNDARY_V1.md:47`; `docs/AUDIT_ASSURANCE_STATUS.md:22`;
  `docs/AUDITOR_QUICK_REFERENCE.md:397`; `docs/EXTERNAL_AUDIT_SCOPE.md:65`;
  `docs/MAJOR_WIN_PLAN.md:108`; `docs/WHITE_PAPER.md:101`; `README.md:7,463,1276`;
  `proofs/cryptography.md:16`; `docs/ZK_FINALIZATION_PLAN.md:27`;
  `docs/PROTOCOL_ANALYSIS_THROUGHPUT_LIMITS.md:168,174,293,314`;
  `sdk/python/README.md:24,572`; `sdk/python/tests/test_benchmarks.py:21`.
- **Cited path:** `results/zk/weight-proof-latest.json`.
- **What that file actually contains:** 11,165 constraints; verify 200 iterations,
  total 340.625 ms, mean **1.703125 ms**; prove 20 iterations, total 1,110 ms,
  mean **55.5 ms**; setup 76,811.333 ms; 164-byte proof / 395-byte encoding.
- **What the claim needs:** 9,569 constraints; verify **0.674815 ms**;
  prove **38.00445 ms**; setup **41,289.565 ms**; 363-byte encoding.
- **Where the needed numbers actually are:** `results/zk/weight-proof-2026-11-18T17-29-20Z.json`
  (all fields match) and
  `results/evidence-package/run-20261118T174519Z/zk-bench.log`
  (`constraints=9569 ... setup=42794.8ms prove=37.70ms/op verify=0.670ms/op`).
- **Why it matters:** the path exists, so a link checker passes and the error is
  invisible. Every 0.675/38/41.3 s/9,569 statement resolves to a file that says
  something else. The repository is internally split: `docs/ACADEMIC_PAPER.md`
  Table 7 correctly uses the current 11,165-constraint / 1.703 ms / 587 ops/s
  figure, while the README/white-paper/control-document set uses the superseded
  9,569-constraint figures but points at the current file.
- **Proposed correction (not applied):** point the control docs and quick
  reference at the dated 2026-11-18 artifact and label it historical, and add
  the current-circuit figure (1.703 ms / 55.5 ms / 11,165) alongside it; or add
  `git_sha`/pinned-commit metadata to the bench output so the revision is
  identifiable. Do not silently relabel `weight-proof-latest.json` as 9,569.

**Resolution (2026-12-04):** the control docs, README, quick reference, white paper, protocol analysis, and cryptography notes now distinguish the legacy 11,165-constraint compatibility circuit (1.703 ms / 55.5 ms / 76.8 s) from the optional 18,341-constraint seeded circuit from PR #496 (0.902 ms / 80.19 ms / ~131.7 s development setup), with 2026-12-04 re-runs recorded in `results/zk/`. The 9,569/0.675/38 figures remain only in dated historical notes (CHANGELOG, MAJOR_WIN_PLAN, ZK_FINALIZATION_PLAN) with a supersession marker. The remaining action is to add `git_sha`/pinned-commit metadata to bench output so the revision is identifiable in future.

### G2 — 30.63 µs Multi-Krum has a claim but no committed measurement — **Medium**

- **Cited in:** `README.md:1016`, `sdk/python/README.md:568`, `CHANGELOG.md:1881`,
  `docs/ACADEMIC_PAPER.md:1002,1009`.
- **Cited artifact:** none. There is no `benchmark-results.json` and no committed
  benchmark JSON containing the run.
- **What exists:** `sdk/python/tests/test_benchmarks.py::test_aggregate_nodes_performance`
  (a pytest-benchmark test of `node.aggregate` with one 2-element update) and the
  `performance-gate.yml` threshold (1.0 ms mean / 3.0 ms p99). `test-results/validation_results.json`
  records the four benchmark tests as `passed: 0` with
  `error_reason: "pytest-benchmark plugin not installed"`.
- **Impact:** the number is plausible and gate-consistent, but it is not
  inspectable from the checkout. It is reproducible only by running the CI
  workflow (or installing `pytest-benchmark` and running the pytest target),
  which produces an unarchived artifact.
- **Proposed correction:** archive the last CI `benchmark-results.json` (or the
  benchstat output) with a commit SHA, or demote the figure to "reported by the
  performance gate" until an artifact is attached.

### G3 — TPM per-platform evidence is cited but does not exist — **High**

- **Cited by:** `results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-04-11.json`
  (each of linux/windows/macos has `evidence_count: 2` and lists
  `test-results/tpm-signoff/<platform>/tpm_tests.log` and `go_version.txt`);
  `results/go-live/evidence/tpm_attestation_closure_validation_2026-04-11.json`
  (`all_platforms_have_evidence: true`, `evidence_count: 2` per platform);
  `results/go-live/attestations/tpm_attestation_production_closure.json`.
- **What exists:** the matrix, the closure validation, the closure summary, and
  the attestation. `test-results/tpm-signoff/` does not exist at all.
- **Impact:** the closure reports 3/3 platforms with evidence, but the evidence
  logs are absent. The attestation is `self_attested` and `independent_review:
  false`, and its closure check passes on its own assertions plus a matrix whose
  cited files are missing. A reviewer cannot confirm that any platform ran.
- **Proposed correction:** commit the per-platform logs and Go version files,
  or regenerate the matrix from real runner output and record the runner names
  in the matrix. Do not describe the closure as evidence-backed until the files
  exist.

### G4 — `results/go-live/README.md` claims a strict-gate pass that no file supports — **High**

- **Cited in:** `results/go-live/README.md` ("Latest strict snapshot (2026-04-17):
  `evidence/go_live_gate_strict_2026-04-17.json` — Strict host preflight PASS").
- **What exists:** only
  `results/go-live/evidence/go_live_gate_strict_2026-03-28.json`, which is
  `ok: false` with `host_network_tuning_enforced: true` and failure
  `host UDP/sysctl tuning preflight failed`. The 2026-04-17 file is absent.
- **Impact:** the README asserts a strict pass that no artifact supports, and it
  contradicts both the 2026-03-28 strict failure and the current advisory
  snapshot (which carries two warnings). Anyone following the README would
  believe strict mode passed on an untuned host.
- **Proposed correction:** delete the 2026-04-17 claim or point it at the real
  2026-03-28 strict failure and explain that strict mode currently fails on
  host tuning. If a later strict pass exists, add the dated JSON first.

### G5 — The 1,024-node simulator result points into a missing `phase6/` tree — **High**

- **Cited in:** `docs/lan-multinode-final-report.md:44`:
  "Flower local simulator, 1024 virtual nodes × 3 rounds `--ci` | 3,885.9 nodes/s,
  0.791 s total, mean accuracy 0.94, loss 0.18 | `phase6/flower-local-sim-1k.txt`".
- **What exists:** `make simulate-fl-1k`
  (`cd sdk/python && python examples/flower_integrated/local_simulator.py --virtual-nodes 1024 --rounds 3 --ci`)
  and the simulator source. No output is committed. `phase6/` does not exist,
  and neither does `phase6/flower-local-sim-1k.txt`.
- **Broader damage:** the same table's other rows cite
  `phase6/fedavg-aggregate-bench.{txt,json}`, `phase6/streaming-aggregator-bench.txt`,
  `phase6/multikrum-decisions.txt`, `phase6/accelerator_backend_compare.{md,json}`,
  `phase6/two_level_aggregation.txt`, `phase6/zk/`, `phase6/tpm/`, and
  `phase6/multikrum-live/` — none of which exist in this checkout. Only
  `results/byzantine_10m_validation_report.json` survives as a relocated copy of
  one claimed result.
- **Impact:** the 1,000-node simulator is "regenerable, not captured", and the
  one recorded throughput number is unverifiable. The ACADEMIC_PAPER's
  "1,000-node simulator target" has no artifact either.
- **Proposed correction:** capture the simulator output to a committed JSON with
  a timestamp and host metadata, and either restore the `phase6/` artifacts or
  rewrite the LAN report to cite only what exists. Mark the 3,885.9 nodes/s
  figure as unverified until then.

### G6 — The paper's 373 ms at 1,500 nodes is a modeled table, not a measurement — **High (if used as measured)**

- **Cited in:** `docs/ACADEMIC_PAPER.md:985-994` (Table 6, "Containerized Swarm
  Scale Benchmarks", 500/1,000/1,500 → 145/246/373 ms total round completion)
  and the sentence "Total aggregation latency scales smoothly from 145 ms at 500
  nodes to 373 ms at 1,500 nodes."
- **What exists:** no 373 ms artifact. The measured 1,500-node result is
  5.17 ms/iteration safe and 5.25 ms/iteration edge for in-process profile
  logic (`test-results/swarm-runtime/scaled_swarm_benchmark_report.json`,
  `loaded_1500node_stress_capture_2026-04-13.md`).
- **Impact:** if 373 ms is presented as a measured swarm round time, it overstates
  the measured profile-loop cost by roughly two orders of magnitude and conflates
  a modeled per-tier breakdown (edge ingestion + regional Krum + continental zk)
  with wall-clock round completion. It also implies a scaling trend the artifacts
  do not show.
- **Proposed correction:** relabel Table 6 as a modeled cost breakdown, or add a
  measurement that actually produces 373 ms and describe its topology. Until
  then, keep 373 ms out of any scale claim and use the 5.17/5.25 ms figure with
  its "in-process profile" caveat.

### G7 — The 700-replica ceiling is described two different ways — **Low**

- **Cited in:** `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.md`
  and `.json` (700 replicas unstable, 84% memory, etcd WAL / Docker Desktop disk
  I/O) versus
  `results/go-live/evidence/kind-scale-matrix/scale-evidence-2026-08-16.md`
  (700 not complete, 566 running / 134 pending, `FailedScheduling` for insufficient
  CPU on a 4-core codespace).
- **What exists:** both documents, different hosts and different failure modes.
- **Impact:** low if each is cited with its environment; high if someone treats
  "700" as one repository-wide ceiling. The 84% memory figure and the
  566/134 scheduler figure are not the same experiment.
- **Proposed correction:** add a one-line environment qualifier to each (Docker
  Desktop 13.46 GiB vs 4-core codespace) and avoid aggregating them into a
  single "max replicas" statement.

### G8 — Chaos recovery numbers differ between the summaries and the validation report — **Low**

- **Cited in:** `chaos-reports/{orchestrator,tpm-metrics}-summary.json`
  (orchestrator 19 s / 90 s; tpm-metrics 9 s / 90 s) versus
  `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md`
  (orchestrator 8 s / 120 s; tpm-metrics 9 s / 90 s) and the workflow
  `.github/workflows/mainnet-chaos-gate.yml` (passes
  `RECOVERY_LATENCY_MAX_SECONDS=120` for all four scenarios).
- **What exists:** all files. They are different runs with different thresholds.
- **Impact:** a reader who cites "orchestrator recovered in 8 s" from the
  validation report and "19 s" from the summary is comparing two runs. The
  validation report also mixes 120 s and 90 s thresholds within one table.
- **Proposed correction:** record the threshold and run ID in the validation
  report, or regenerate it from a single consistent set of summaries with one
  threshold. Cite the specific file whenever a number is quoted.

### G9 — Recovery-time and fault-tolerance reports have no generator in the repo — **Medium**

- **Cited in:** `EVIDENCE_INDEX.md` entry L6 (`results/recovery_time_report.json`)
  and C3 (`results/fl/fault_tolerance_report.json` plus the other
  `results/fl/*.json`); those files are listed as artifacts in the index.
- **What exists:** the reports themselves, with model assumptions (50 ms RTT,
  four servers, 84-byte model) and result tables.
- **What does not exist:** any script, Makefile target, or workflow that writes
  them. Searches for `recovery_time_report` and for the `results/fl` report
  names across scripts, Makefile, and workflows return no producer.
- **Impact:** the recovery and fault-tolerance numbers are unrepeatable from the
  checkout and cannot be distinguished from a one-off run. They are still
  useful as commit records if the assumptions are kept with them.
- **Proposed correction:** either add a generator that produces the same report
  from a stated model, or mark them as external/model records in the index and
  in any report that cites them.

## 3. Non-regenerable citations (path exists; no generator in the repo)

| ID | Artifact | Why it is not regenerable | What a reviewer should do |
|---|---|---|---|
| N1 | `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json` / `.md` | No script or workflow emits them. `scripts/run_kind_scale_test.sh` can rebuild a cluster and `make run-kind-scale-evidence` can regenerate the matrix/latency captures, but not this evidence record. | Treat as a dated point-in-time capture; cite the reproducible matrix targets for a new run. |
| N2 | `results/scale/tpm_fl_500node_scaling_commit_record.json`, `results/scale/500node_scale_test_manifest.json`, `captured_artifacts/500node_scale_test_manifest.json` | Commit records captured by an external agent on 2026-02-23; no generator references them. The manifest's `sha256_record` is a truncated 16-hex digest (`46b9f8dc506bd2e4`), so integrity is not verifiable. | Label as an unverifiable commit record; do not present as a reproducible measurement. |
| N3 | The 1,024-node simulator output (`docs/lan-multinode-final-report.md:44`) | `make simulate-fl-1k` runs, but writes only stdout; no output file is committed, and the cited `phase6/flower-local-sim-1k.txt` is absent. | Capture stdout to a committed JSON with host/toolchain metadata, or mark the number unverified. |
| N4 | `results/archive/release-candidate-20260326T002929Z/*` | Archived package; not produced by a current target. | Treat as a historical snapshot. |
| N5 | `results/recovery_time_report.json`, `results/fl/fault_tolerance_report.json`, the other `results/fl/*.json` | No script, Makefile target, or workflow was found that writes them (grep for `recovery_time_report` and the `fl` report names returned no generator). | Mark as model/synthetic commit records; keep the stated assumptions (50 ms RTT, 4 servers, 84-byte model) attached. |
| N6 | The 9,569-constraint ZK run at its pinned revision (`weight-proof-2026-11-18T17-29-20Z.json`) | The current `cmd/zkweightbench` measures the current 11,165-constraint circuit and writes `weight-proof-latest.json` plus a new timestamped file. The old run has no `git_sha` or pinned commit. | Record the circuit revision/commit and re-run if the old numbers must be reproducible; otherwise label historical. |
| N7 | `results/byzantine_10m_validation_report.json` runtime/host | The script exists and can regenerate the report, but the artifact records no runtime or host. This is a metadata gap, not a missing generator. | Add host/toolchain/runtime fields to the report schema. |
| N8 | Lean build outputs behind R2 (`lake build LeanFormalization Specification Refinement`) | The target is real, but it was not executed here and the build outputs are not evidence artifacts in the index. | Run via CI (`verify-formal-proofs.yml`) and archive the build log if a build attestation is needed. |
| N9 | Full kind / 10M / 10k re-runs performed for this audit | Not run; the index cites existing captures. | Re-run the named commands if current numbers are required; do not present the captures as current. |

## 4. Unverifiable from this checkout (real artifact, missing run metadata)

| ID | Artifact | What is missing |
|---|---|---|
| U1 | `results/zk/weight-proof-2026-11-18T17-29-20Z.json` | Host, OS, Go version, and the circuit revision/commit. Only the constraint count identifies the build. |
| U2 | `results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json` | No container image digests, no exact kubectl/kind versions, and no raw pod-level log; only a 20-of-500 sample and 5,544 counter value. |
| U3 | `results/byzantine_10m_validation_report.json` | Host, Python version, runtime, and shard-count assumptions are not recorded (the script hardcodes the model, but the artifact does not state it). |
| U4 | `results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-04-11.json` | The per-platform evidence logs it lists are absent (see G3), so platform pass status is not independently inspectable. |
| U5 | `results/go-live/evidence/go_live_gate_advisory_2026-03-28.json` / `results/go-live/go-live-gate-report.json` | No runner, OS, or toolchain metadata; the committed report is the advisory snapshot, while the script's default mode is strict and would fail on this host. |

## 5. Pending files owned elsewhere (not broken, not created)

| ID | Path | Status |
|---|---|---|
| P1 | `results/refinement/` | Delivered 2026-12-04: four packages (`multikrum`, `rdp-accountant`, `seeded-zk-weight`, `pqc-oracle-trace`), `results/refinement/README.md`, and `reports/refinement_coverage.md`. | Use the index and coverage map; the Lean pins are package-reported, Go entrypoints were re-run. |
| P2 | `reports/refinement_coverage.md` | Delivered 2026-12-04: maps matrix rows 8–9, 12, 13, 49 (21 as context) to the four packages and records the 44 rows without a dedicated package. | Cross-check the coverage map against the packages before treating the refinement row as closed. |

## 6. Path and link check performed

**Method:** extracted every Markdown link target and every backticked token from
`EVIDENCE_INDEX.md`; normalized `path:line` suffixes; expanded brace and glob
patterns; checked each explicit path with `os.path.exists` from the repository
root. 88 explicit path candidates were checked. Eight were missing at candidate
level: four are brace/glob patterns that expand to paths that all exist (not
defects), and four are real gaps below.

**Real missing at candidate level (4):**

1. `evidence/go_live_gate_strict_2026-04-17.json` — G4.
2. `phase6/flower-local-sim-1k.txt` — G5.
3. `reports/refinement_coverage.md` — P2, owned by another agent; still pending.
4. `test-results/simulator-scale-smoke.json` — CI upload path only; not committed
   (not a defect in the index, but it is not a checkout artifact).

**Brace/glob candidates that expanded successfully (not missing):** the
`Refinement/*.lean` list, the `Specification/*.lean` list,
`captured_artifacts/router_metrics_{pre,post}_stress_2026-04-13.prom`, and
`chaos-reports/{tpm-metrics,orchestrator,prometheus,grafana}-summary.json`.

**Targeted check of the TPM evidence paths (6 more missing, all G3):**
`test-results/tpm-signoff/{linux,windows,macos}/{tpm_tests.log,go_version.txt}`.
`test-results/tpm-signoff/` does not exist at all.

**Also absent and recorded as pending, not as index breakage:**
`results/refinement/` (P1) and `reports/refinement_coverage.md` (P2).

**Command check:** every regeneration command in the index was traced to a real
Makefile target, script, or workflow. Targets verified present include
`run-kind-scale-test`, `run-kind-scale-matrix`, `collect-kind-scale-latency`,
`run-kind-scale-evidence`, `simulate-fl-1k`, `benchmarks-reproducibility`,
`go-live-gate`, `go-live-gate-strict`, `go-live-gate-advisory`,
`failure-injection-latency-check`, `tpm-attestation-closure-check`,
`tpm-closure-summary`, `golden-path-e2e`, `mainnet-one-click`,
`verify-formal-proofs`, `refresh-formal-validation`, `validate-formal`,
`package-formal-verification-artifacts`, `audit-ready-check`, and
`evidence-package`. Scripts verified present include
`run_kind_scale_test.sh`, `run_kind_scale_matrix.sh`,
`collect_kind_scale_latency.sh`, `run_kind_scale_evidence.sh`,
`deploy_to_kind.sh`, `collect_transport_metrics.sh`,
`collect_transport_repeatability.sh`, `collect_transport_sprint_evidence.sh`,
`collect_transport_delay_probe.sh`, `collect_transport_congestion_probe.sh`,
`run_partition_probe.sh`, `run_docker_transport_topology.sh`,
`chaos_readiness_drill.sh`, `validate_failure_injection_latency.py`,
`validate_go_live_gates.py`, `validate_tpm_attestation_closure.py`,
`generate_tpm_closure_summary.py`, `build_tpm_signoff_bundle.py`,
`check_refinement.py`, `test_byzantine_validation_10m.py`,
`run_evidence_package.sh`, `scripts/ci/generate_formal_validation_report.py`,
`scripts/ci/generate_formal_claim_boundary.py`, and
`scripts/ci/generate_formal_proof_artifacts.sh`.

**Commands executed during this audit (read-only or regenerating only their own
outputs):**

- `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/ --json`
  → `ok: true`, no missing files; matches the committed
  `results/proofs/refinement_check.json`.
- `python3 scripts/ci/generate_formal_claim_boundary.py --repo-root . --check`
  → "formal claim boundary check passed".
- Path existence checks over the index (above).

**Commands deliberately not executed:** the Lean `lake build` (would compile the
Mathlib-backed tree and mutate `proofs/.lake`), a full 500-pod kind run (no
Docker/kind in this environment and the run is not required to validate the
index), the 10M simulation (long-running, host-unrecorded), and any ZK bench
(rewriting `results/zk/*` would destroy the point-in-time artifacts this index
cites). These remain unverified here; the CI workflows are the authority for
them.

## 7. What this report does not conclude

- It does not conclude that the repository's claims are false. It concludes that
  specific numbers are attached to specific paths, and in G1/G3/G4/G5 that the
  attachment is wrong or the supporting file is absent.
- It does not edit any control document or any file outside this report and
  `EVIDENCE_INDEX.md`.
- It does not resolve the other agents' concurrent work (`results/refinement/`,
  `reports/refinement_coverage.md`); those are recorded as pending.