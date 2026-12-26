# Evidence-gap remediation plan

Date: 2026-12-25
Source: `reports/evidence_gaps_review_2026-12-25.md` (audited 2026-12-04)
Base: `main` `5a9823e72` (PR #761 merge)
Status: plan issued; first pass (G2/G1/P2) in PR `evidence/remediation-first-pass` (pending merge); plan/stale-note PR merged; next pass R10/R7/R8 in `evidence/remediation-r10-r7-r8`

## Re-verification rule

The review is a snapshot from 2026-12-04. This plan re-checks each row against the
current revision before inheriting its status. Items may have moved; the old status
is not treated as fact. The review's "2 partial" / "16 open" counts are not copied
blind; each row is re-checked and reclassified only with a current-tree observation.

## Classification

* **Tractable now** — a script, artifact, or documentation edit can close the item
  with a current run and a committed record.
* **Heavy / blocked** — a rerun, tool install, or full build is required; start only
  when the runtime/dependency is available, otherwise document the gap and keep the
  historical record labeled.
* **Redesign / external** — the fix is a design or third-party/audit item, not a
  local evidence edit; document the response and track it.

## Open and partial items

| ID | Item | Current re-check | Classification | Fix design | Acceptance criteria | Work order |
|---|---|---|---|---|---|---|
| G1 | ZK benchmark artifact lacks host/OS/Go/circuit metadata | `cmd/zkweightbench` has `git_sha`/`generated_at`; `results/zk/weight-proof-latest.json` and older seeded files lack host/OS/Go/circuit revision. Current code can emit `git_sha` but not host/OS/Go/circuit revision. | Tractable | Add `host`, `os`, `go_version`, `circuit_revision` to the artifact; populate from `os.Hostname`, `runtime.GOOS/GOARCH`, `runtime.Version()`, and the circuit constraint count/source revision. Regenerate a new artifact; keep historical files labeled historical. | New artifact has the four fields plus `git_sha`; historical files remain labeled; report/review updated; benchmark still passes budget/violations. | R6 (first pass) |
| G2 | 30.63 µs benchmark claim not measured; plugin absent | `sdk/python/tests/test_benchmarks.py::test_aggregate_nodes_performance` exists and is not skipped; `pytest-benchmark` is absent; `test-results/validation_results.json` predates it. The proof test is skipped. | Tractable | Install `pytest-benchmark`; run the aggregate benchmark with `--benchmark-json`; archive JSON with commit SHA/host/toolchain; compare to 30.63 µs. If workload differs, add a matching benchmark; never present the skipped test as a measurement. | New JSON contains measured aggregate nodes; host/toolchain/commit; result compared to 30.63 µs; report/review updated. | R2 (first pass) |
| G5 | 1,024-node simulation missing `phase6/` | Flower not installed; `make simulate-fl-1k` not run. The 1,024 figure is model/synthetic, not a measured deployment. | Heavy / blocked | Install/activate Flower and the SDK; run the 1,024×3 scenario; capture JSON; update the LAN report or retract the 1,024 figure. If the tool cannot be installed, document the exact missing dependency and keep the figure labeled model. | Measured JSON for 1,024×3, or an explicit blocked/retracted record with the missing dependency; no unlabeled 1,024 claim. | R3 (later) |
| G8 | Failure-injection report mixes thresholds/run IDs | `chaos-reports/orchestrator-summary.json` and the validation report exist; the report mixes thresholds. | Tractable | Regenerate the report from the current chaos summaries with one threshold per scenario/run ID; add a consistency check; keep historical runs labeled. | Report regenerated from current summaries; each scenario has one threshold/run ID; consistency check passes; historical runs labeled. | R4 (later) |
| G9 | Recovery/fault-tolerance reports have no generator | Recovery/fault reports exist with assumptions; no generator. | Tractable / redesign | Add a generator if in scope; otherwise mark the reports model/synthetic commit records with explicit assumptions; do not present them as measured deployments. | Generator exists and reproduces, or the records are explicitly labeled model/synthetic with assumptions; no unlabeled claim. | R5 (later) |
| N1 | Non-regenerable 1,024-node experiment | Historical; 1,024 figure not reproducible. | Heavy / blocked | Re-run with the simulator or label model/synthetic; do not inherit the historical claim. | Re-run JSON or a labeled model/synthetic record; historical marked; no unlabeled claim. | R13 (later) |
| N2 | 500-node manifest has truncated SHA-256 | Manifest has `sha256_record: "46b9f8dc506bd2e4"` (16 hex). | Tractable | Add the full SHA-256 or a new manifest with a full digest; if the full digest is unavailable, document that and rename the record as truncated. | Full 64-hex digest or explicit truncated-label; manifest self-consistent; historical record not silently relabeled. | R8 (later) |
| N3 | 1,024-node partial/inconclusive | Historical; not reproducible. | Heavy / blocked | Same as G5/N1: re-run or label model/synthetic. | Re-run JSON or labeled model/synthetic; historical marked. | R3/R13 (later) |
| N5 | Recovery/fault-tolerance report assumptions | Report exists; no generator; assumptions documented. | Tractable / redesign | Same as G9: generator or explicit model/synthetic record. | Generator or labeled model/synthetic; assumptions explicit. | R5 (later) |
| N6 | ZK artifact metadata | Same as G1. | Tractable | Same as G1. | New artifact metadata; historical labeled. | R6 (first pass) |
| N7 | 10M-scale report lacks host/runtime/toolchain/shard assumptions | Report exists with execution time/network scale/aggregators/shards/results; lacks host/Python/runtime/shard assumptions. | Tractable | Add metadata/generator; if unavailable, add an explicit model/synthetic and assumption block; keep the results labeled. | New record or explicit assumption block; generator if in scope; results labeled; no unlabeled claim. | R7 (later) |
| N9 | Non-regenerable 10M-scale experiment | Historical; not reproducible. | Heavy / blocked | Re-run or label model/synthetic; do not inherit the historical claim. | Re-run JSON or labeled model/synthetic; historical marked. | R13 (later) |
| U1 | Unverifiable host/toolchain metadata | Metadata missing; host/toolchain not recorded. | Tractable | Same as G1; add to new artifacts. | New artifacts have host/toolchain; historical labeled. | R6 (first pass) |
| U2 | Unverifiable Kind matrix | Kind rerun not done; historical matrix. | Heavy / blocked | Rerun the Kind matrix with metadata or document the historical gap. | Rerun JSON or explicit historical-gap note; no unlabeled current claim. | R9 (later) |
| U3 | Unverifiable 10M-scale metadata | Same as N7. | Tractable | Same as N7. | New record or explicit assumption block; historical labeled. | R7 (later) |
| U5 | Unverifiable live-gate metadata | `scripts/validate_go_live_gates.py` lacks runner/OS/toolchain/commit metadata; strict output fails. | Tractable | Modify validator to emit runner/OS/toolchain/commit; regenerate strict and advisory outputs; keep the strict failure honest. | New metadata fields; strict failure remains a failure; advisory separate; reports updated. | R10 (later) |
| P1 | Refinement checker passes but not in a clean build | `scripts/ci/check_refinement_coverage.py` passes; clean build not run. | Heavy / blocked | Use the CI/clean-build workflow; if not available, document the clean-build gap. | Clean-build run or explicit documented gap; no clean-build claim without a run. | R12 (later) |
| P2 | Refinement coverage map cross-check pending | `reports/refinement_coverage.md` maps rows 8–9, 12, 13, 49; packages exist; cross-check pending. | Tractable | Run the four package `run.sh`; verify the row/package mapping and pinned outputs; update the coverage map/review. | Four packages pass; mapping rows 8–9/12/13/49 verified; review/plan updated with the run. | R11 (first pass) |
| N8 | Incremental Lean passes; clean build not run | Incremental passes; clean build not run. | Heavy / blocked | Clean Lean build in CI or a disposable workspace; if Mathlib rebuild is prohibitive, document the gap. | Clean-build run or explicit documented gap; no clean-build claim without a run. | R12 (later) |

## First pass

The first pass is **R2 (G2)**, **R6 (G1/N6/U1)**, and **R11 (P2)**. The work is
committed in `evidence/remediation-first-pass` and `docs/evidence-gap-plan-and-stale-note`.
Each item must have a current run and a committed record before it is marked closed.
The remaining items stay in the plan with their classification; heavy/external items
are not closed by editing the report.

## Stale note

The offline full-spectrum report's §15.1/§15.3 still says the report is uncommitted.
It was integrated in PR #761 (merge `5a9823e72`). The stale note is corrected in the
plan/stale-note PR; the report's scope/commit note now points at that revision.

## Exit criteria

The plan is complete only when every open/partial item is either (a) closed with a
current run/artifact, (b) explicitly blocked with the missing dependency/tool, or
(c) explicitly reclassified as model/synthetic/redesign with no unlabeled claim.
A report that says a file was not created while it exists is a new false record.