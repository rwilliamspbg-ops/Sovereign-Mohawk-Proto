# Evidence gaps review — 2026-12-25

**Source reviewed:** `reports/evidence_gaps.md` (prepared 2026-12-04, commit
`38955441fd5`; follow-up `b516ea9a6`), covering 25 items: G1–G9 (broken or
mismatched), N1–N9 (non-regenerable), U1–U5 (unverifiable), P1–P2 (pending
files).

**Review date:** 2026-12-25. This is a status review, not a claim that the
repository is GA-ready. It checks each item against the current checkout and
records what was actually executed. The 2026-12-25 evidence suite and the
TPM Production Sign-Off workflow run `51803324679` are the newest inputs.

**Summary of current status**

| Status | Count | Items |
|---|---:|---|
| Closed / no action (historical or already corrected) | 7 | G3, G4, G6, G7, N4, P1, U4 (G3/U4 for the missing-evidence part; software-only caveat) |
| Partial | 2 | N8 (incremental Lean passes; clean build not run), P2 (coverage map delivered; cross-check pending) |
| Open | 16 | G1, G2, G5, G8, G9, N1, N2, N3, N5, N6, N7, N9, U1, U2, U3, U5 |

G3 and U4 are closed for the original complaint — the per-platform logs now
exist and the matrix/closure validation passes — but the logs are software-only:
they state `MOHAWK_ATTESTATION_BACKEND=software` and
`hasHardwareTPMBuild()=false`. That does not test hardware TPM attestation.
This review treats that as a separate limitation, not as a closure of the
hardware-TPM claim.

## Item-by-item status

### G1 — ZK superseded figures attached to the current artifact — OPEN (metadata gap)

The 2026-12-04 fix distinguishes the legacy 9,569-constraint circuit
(0.675 ms / 38.0 ms / 41.3 s) from the current 11,165-constraint circuit
(1.703 ms / 55.5 ms / 76.8 s), and the optional 18,341-constraint seeded
circuit. The remaining action from the gap is to add `git_sha`/pinned-commit
metadata to bench output so the revision is identifiable.

Current `results/zk/weight-proof-latest.json` and
`results/zk/weight-proof-2026-11-18T17-29-20Z.json` contain
`generated_at`, `arity`, `constraints`, timings, sizes, budgets, and violations,
but no host, OS, Go version, or commit. U1 and N6 are the same metadata gap.

**Next:** modify `cmd/zkweightbench` to emit `git_sha`, host, OS, Go version,
circuit revision/constraints, and toolchain; regenerate a new timestamped
artifact; keep the 2026-11-18 file labeled historical. Do not relabel the
current artifact as 9,569.

### G2 — 30.63 µs Multi-Krum claim has no committed measurement — OPEN

`test-results/validation_results.json` records the four benchmark tests as
`passed: 0` with `error_reason: "pytest-benchmark plugin not installed"`.
`test-results/FULL_VALIDATION_REPORT.md` likewise says the benchmarks are
skipped. There is no committed benchmark JSON for the 30.63 µs figure.

The relevant test is `sdk/python/tests/test_benchmarks.py::test_aggregate_nodes_performance`
(one 2-element update, `node.aggregate`). Confirm that this workload is the one
behind the 30.63 µs claim; if not, add a benchmark for the exact workload.

**Next:** install `pytest-benchmark`, run the test with `--benchmark-json`,
archive the JSON with commit SHA/host/toolchain, and compare the measured value
to 30.63 µs. If the workload differs, add a benchmark that matches the claim.
Do not present the skipped test as a measurement.

### G3 — TPM per-platform evidence logs missing — CLOSED for evidence, software-only caveat

The 2026-12-25 matrix cited `test-results/tpm-signoff/{linux,windows,macos}/
tpm_tests.log` and `go_version.txt`, but `test-results/tpm-signoff/` did not
exist. The TPM Production Sign-Off workflow run `51803324679` produced logs and
row artifacts for all three platforms; they were downloaded and committed.
`validate_tpm_attestation_closure.py` now returns `status=PASS`, and
`scripts/test_tpm_pcr_policy_gate.sh` returns `ALL_TPM_GATE_TESTS_PASS`.

The logs are explicit: the attestation backend is software and
`hasHardwareTPMBuild()=false`. The two tests pass quote/verify and replay
protection with the software fallback. This is not hardware TPM attestation.
The old 2026-03-28 matrix still has Windows/macOS pending; the 2026-12-25
matrix now has evidence paths and passes.

**Next:** either run a hardware-TPM build/test on a host with `MOHAWK_ATTESTATION_BACKEND=hardware`
and a real TPM device, or label the closure explicitly as software-only in the
GA readiness text. Do not describe the current pass as hardware TPM.

### G4 — README claims a strict-gate pass no file supports — CLOSED

The current `results/go-live/README.md` says the 2026-04-17 strict file is
absent, that this is not a strict pass, and that the latest consolidated report
is a NO-GO assessment with the strict gate failing. The 2026-03-28 strict file
is `ok: false` with the host UDP/sysctl and public-listener failures. The
GA Tag Safety section still lists “strict go-live gate artifact is passing” as
a tag condition; that is a requirement, not a claim that it currently passes.
Keep that distinction in the final text.

### G5 — 1,024-node simulator result points into missing `phase6/` — OPEN

`docs/lan-multinode-final-report.md:44` cites `phase6/flower-local-sim-1k.txt`
for 3,885.9 nodes/s, 0.791 s, accuracy 0.94, loss 0.18. `phase6/` does not
exist, and no replacement capture was found under `results/`. The simulator
target is `make simulate-fl-1k` (not installed on this host); direct command:
`cd sdk/python && python examples/flower_integrated/local_simulator.py
--virtual-nodes 1024 --rounds 3 --ci`. Flower is not installed in the current
environment.

**Next:** create/activate the Python environment, install the SDK/simulation
dependencies, run the 1,024×3 simulator, capture stdout/stderr with host,
Python version, and toolchain metadata into a committed JSON, and either update
the LAN report or mark the old 3,885.9 figure unverified. Do not treat the
simulator as a federation or Byzantine result.

### G6 — The paper’s 373 ms at 1,500 nodes is modeled — CLOSED

`docs/ACADEMIC_PAPER.md:1246` already states that the 145/246/373 ms table is a
modeled per-tier cost breakdown, not a measured round completion, and that the
repository contains no 373 ms artifact. The measured 1,500-node profile is
5.17–5.25 ms per iteration of in-process profile logic. The table remains but
is labeled. No further action except keeping the label.

### G7 — 700-replica ceiling described two ways — CLOSED

The two documents now carry environment qualifiers: the 2026-08-10 Docker
Desktop run (16 vCPU / 13.46 GiB, 84% memory, etcd WAL/disk I/O) and the
2026-08-16 codespace run (4 allocatable cores, 566 running / 134 pending,
`FailedScheduling` for CPU). They are different experiments; the gap’s
one-line environment qualifier requirement is satisfied. Do not aggregate them
into a single “max replicas” statement.

### G8 — Chaos recovery numbers differ — OPEN

`chaos-reports/orchestrator-summary.json` says 19 s against a 90 s threshold;
`results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md`
says orchestrator 8 s against 120 s. Prometheus (21/120), Grafana (4/120), and
TPM metrics (9/90) match their summaries. The validation report also mixes
120 s and 90 s thresholds in one table.

**Next:** regenerate the validation report from the current chaos summaries
with one threshold per scenario and the run IDs; or update the report to the
current 19 s/90 s and document that it is a different run. Add a consistency
check that fails if summary latency/threshold differs from the report.

### G9 — Recovery/fault-tolerance reports have no generator — OPEN

`results/recovery_time_report.json` and `results/fl/fault_tolerance_report.json`
exist with assumptions and scenarios, but no script, Makefile target, or
workflow writes them. Searches for those report names in `scripts/`, `Makefile`,
and `.github/` return no generator.

**Next:** add `scripts/generate_recovery_fault_reports.py` (or a Makefile target)
that regenerates both reports from their stated assumptions (50 ms RTT, four
servers, 84-byte model, dropout rates/strategies), run it, and either match the
committed numbers or replace them with a new run ID. If a generator is out of
scope, mark both as model/synthetic commit records and keep the assumptions
with them.

### N1 — 500-pod Kind record is not regenerable — OPEN / historical

`results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.{json,md}` exists,
but no script emits that record. `make run-kind-scale-test` and
`make run-kind-scale-evidence` can rebuild a cluster/regenerate the matrix and
latency captures, not this exact evidence record.

**Next:** treat the 2026-08-10 file as a dated point-in-time capture. If a
current record is required, rerun the Kind matrix and commit the new matrix,
image digests, versions, and raw logs (see U2). Do not imply the old record is
regenerated.

### N2 — 500-node TPM FL commit record has a truncated hash — OPEN

`results/scale/500node_scale_test_manifest.json` has
`sha256_record: "46b9f8dc506bd2e4"` (16 hex), so record integrity is not
independently verifiable.

**Next:** add a full 64-hex SHA-256 or a new manifest with the full hash and a
note that the old value is truncated. Do not present the truncated value as a
full digest.

### N3 — 1,024-node simulator output is missing — OPEN (same as G5)

Same gap as G5: no committed output for the 1,024-virtual-node × 3-round run,
and the cited `phase6/` path is absent.

### N4 — Archived release package — CLOSED / historical

`results/archive/release-candidate-20260326T002929Z/*` is a historical archive
not produced by a current target. Treat as historical; no regeneration claim.

### N5 — Recovery/fault-tolerance reports have no generator — OPEN (same as G9)

Same gap as G9.

### N6 — 9,569-constraint ZK historical run has no `git_sha` — OPEN (same as G1/U1)

The 2026-11-18 artifact is a real historical capture, but it lacks commit/host
metadata. Keep it labeled historical; add metadata to future ZK bench outputs.

### N7 — 10M Byzantine report lacks runtime/host metadata — OPEN

`results/byzantine_10m_validation_report.json` has `execution_time`,
`network_scale`, `total_aggregators`, `regional_shards`, and validation results,
but no host, Python version, runtime, or shard-count assumptions. The script
hardcodes the model, but the artifact does not state it.

**Next:** add host/toolchain/runtime/shard-assumption fields or a generator;
label the artifact as a 10M-configuration simulation, not 10M participants.

### N8 — Lean build outputs behind R2 were not executed — PARTIAL

The incremental `lake build LeanFormalization Specification Refinement` passed
(8443 jobs), and the claim/placeholder/native_decide checks pass. A clean build
from an empty `.lake` was not run (Mathlib rebuild prohibitive).

**Next:** run a clean build in CI with cached Mathlib, or in a disposable
workspace with `lake clean` and a long timeout; archive the build log. The
incremental pass does not prove a clean build.

### N9 — Full kind / 10M / 10k reruns were not run — OPEN / expensive

The index cites existing captures; the named reruns were not executed. These
are environment- and cost-dependent (Kind/Docker, long simulations).

**Next:** schedule as a separate batch with explicit environment and budget;
do not present the old captures as current.

### U1 — ZK JSON lacks host/OS/Go/circuit revision — OPEN (same as G1/N6)

**Next:** add the metadata fields to new ZK bench output; keep the historical
file labeled.

### U2 — K8s evidence lacks image digests/versions/raw pod logs — OPEN

`results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.json` has cluster
type, host CPUs, Docker Desktop memory, 500/700 scale results, per-pod memory,
security tests, TPM counters, a 20-pod performance sample, and a scope
disclaimer. It lacks container image digests, exact kubectl/kind versions, and
raw pod-level logs.

**Next:** rerun the Kind matrix with metadata capture (image digests,
kubectl/kind versions, raw pod logs) or document the historical metadata gap.
Do not retroactively claim the 2026-08-10 run recorded them.

### U3 — 10M report lacks host/Python/runtime/shard assumptions — OPEN (same as N7)

**Next:** add the metadata or generator; label the model.

### U4 — TPM matrix per-platform logs absent — CLOSED (same as G3), software-only caveat

The 2026-12-25 matrix now cites existing logs; the closure validator passes.
The logs are software-only; hardware TPM is not tested.

### U5 — Go-live gate JSON lacks runner/OS/toolchain metadata — OPEN

`results/go-live/go-live-gate-report.json` has checks, failures,
`host_preflight_mode`, `ok`, and warnings, but no runner, OS, or toolchain.
The strict run fails on host UDP/sysctl tuning and unexpected public TCP
listeners; the advisory snapshot is separate.

**Next:** modify `scripts/validate_go_live_gates.py` to emit runner/OS/toolchain
and commit SHA, regenerate strict/advisory outputs, and keep the strict failure
honest. Do not relabel the failure as a pass.

### P1 — Refinement packages delivered — CLOSED / delivered

`results/refinement/` contains the four packages and README; the audit ran
`python3 scripts/check_refinement.py --lean proofs/Specification/System.lean
--go internal/ --json` and got `ok: true`, no missing files. Use the index and
coverage map; the Lean pins are package-reported and the Go entrypoints were
re-run.

### P2 — Refinement coverage map delivered — PARTIAL (cross-check pending)

`reports/refinement_coverage.md` exists (2026-12-16) and maps matrix rows
8–9, 12, 13, and 49 (21 as context) to the four packages, recording the 44
rows without a dedicated package. The gap asks for a cross-check against the
packages before treating the refinement row as closed.

**Next:** run the refinement checker and verify the row mapping/package
coverage; if accurate, mark P2 closed. If not, correct the map and record the
discrepancy.

## What this review does not conclude

- It does not make the repository GA-ready. The strict go-live gate still fails
  on this host, and the 1M scale criterion remains open.
- G3/U4 closure is about missing log files, not hardware TPM. The TPM pass is
  software-backed.
- The 10M/recovery/fault-tolerance/K8s/500-node artifacts remain model,
  historical, or metadata-incomplete records unless their next-round rows are
  executed.
- The 30.63 µs claim remains unmeasured until the benchmark is run and archived.
- The 1,024-node simulator number remains unverified until a fresh capture is
  committed.

## Recommended next sequence

1. **R1 (done):** TPM per-platform logs/matrix/closure; software-only caveat
   recorded.
2. **R2:** G2 benchmark — install `pytest-benchmark`, run the aggregation
   benchmark, archive JSON with commit/host/toolchain; verify the workload
   matches the 30.63 µs claim.
3. **R3:** G5/N3 simulator — install/activate the SDK environment, run
   1,024×3, capture JSON with metadata; update or retract the old figure.
4. **R4:** G8 — regenerate the failure-injection validation report from current
   chaos summaries with consistent thresholds/run IDs.
5. **R5:** G9/N5 — add the recovery/fault-tolerance generator (or mark model
   records) and verify regeneration.
6. **R6:** G1/N6/U1 — add ZK bench metadata (`git_sha`/host/OS/Go/circuit
   revision) and regenerate a new artifact; label historical ones.
7. **R7:** N7/U3 — add 10M report metadata/generator.
8. **R8:** N2 — add full SHA-256 or a new manifest; label the old truncated hash.
9. **R9:** U2 — rerun Kind matrix with image digests/versions/raw logs, or
   document the historical gap.
10. **R10:** U5 — add runner/OS/toolchain/commit to the gate validator and
    regenerate strict/advisory outputs.
11. **R11:** P1/P2 — run the refinement checker and cross-check the coverage
    map.
12. **R12:** N8 — clean Lean build in CI/disposable workspace.
13. **R13:** N1/N9 — current Kind/10M/10k reruns in a separate scheduled batch.
14. **R14:** adversarial/full BFT/WAN/real scale/hardware TPM/external pentest
    — the suite report’s larger evidence gaps; requires infrastructure and is
    not attempted by this review.
