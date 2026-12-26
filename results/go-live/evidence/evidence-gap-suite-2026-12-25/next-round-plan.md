# Evidence-gap round 2 — next-round test plan

**Companion:** `reports/evidence_gaps_review_2026-12-25.md`
**Scope:** the 25 items in `reports/evidence_gaps.md` (G1–G9, N1–N9, U1–U5,
P1–P2), plus the larger suite gaps from the 2026-12-25 evidence report (WAN,
adaptive Byzantine, full BFT/consensus, real scale, hardware TPM, external
pentest).
**Status legend:** `DONE` = executed and committed/verified; `PLAN` = prepared,
not run; `BLOCKED` = needs infrastructure/privileges/secret not present;
`NOT RUN` = explicitly out of scope for this round.

**Environment for local work:** Host A Windows 11, Host B `deskmini`
(10.0.0.29), Go 1.27.5, Python 3.12/3.13 depending on the test, no `make`,
no passwordless sudo on Host B, no hardware TPM attestation build, no 1M
deployment. Commands that need a different host/environment are marked.

---

## R1 — TPM per-platform signoff (DONE)

**Why:** G3/U4 were closed only by missing log files; the 2026-12-25 matrix
cited logs that did not exist.

**Executed:** TPM Production Sign-Off workflow `51803324679` on
`ubuntu-latest`/`macos-latest`/`windows-latest`. Downloaded
`tpm-signoff-row-{linux,macos,windows}` and
`tpm-production-signoff-artifacts`; copied the logs/rows to
`test-results/tpm-signoff/<platform>/` and replaced the 2026-12-25 matrix,
closure validation, summary, and bundle in
`results/go-live/evidence/`.

**Verified:**
- 3/3 platform rows `status=pass`; each log has `--- PASS` for
  `TestGenerateAndVerifyQuoteRSA` and
  `TestGenerateAndVerifyQuoteXMSSReplayProtection`.
- `validate_tpm_attestation_closure.py` -> `status=PASS`.
- `scripts/test_tpm_pcr_policy_gate.sh` -> `ALL_TPM_GATE_TESTS_PASS`.
- Commit `453b752dc` adds the logs/rows and the software-only caveat.

**Caveat:** every log says
`MOHAWK_ATTESTATION_BACKEND=software` and
`hasHardwareTPMBuild()=false`. This is software-backed quote/verify/replay, not
hardware TPM attestation. The 2026-03-28 matrix still has Windows/macOS
pending; use the 2026-12-25 matrix with logs.

**Done criteria:** logs present, validator PASS, PCR gate PASS, suite T9 and
`suite-summary.json` updated, commit pushed. Satisfied.

---

## R2 — G2: 30.63 µs Multi-Krum/aggregation benchmark (PLAN)

**Gap:** no committed measurement; `test-results/validation_results.json` shows
the four benchmarks skipped because `pytest-benchmark` is not installed.

**Prereqs:** `sdk/python` environment with the `mohawk` package installed;
`pytest-benchmark`; confirmation that `test_aggregate_nodes_performance`
(one 2-element update, `node.aggregate`) is the workload behind the 30.63 µs
claim. If it is not, add a benchmark for the exact workload before claiming
the number.

**Commands (illustrative):**
```bash
cd sdk/python
python3 -m pip install pytest-benchmark
pytest tests/test_benchmarks.py::test_aggregate_nodes_performance \
  --benchmark-json=../../results/go-live/evidence/round2/g2_benchmark_aggregate.json
```
Record commit SHA, host, OS, Python/pytest/pytest-benchmark versions, and the
benchmark’s mean/median/p99/min/max. If the package is not installed, use the
project’s documented environment/venv rather than installing into the system
Python.

**Pass:** benchmark completes without the “plugin not installed” error; JSON
contains per-sample timing and metadata; the measured value is compared to
30.63 µs. If the workload differs, the claim remains unmeasured.

**What it proves:** SDK aggregation latency for that exact workload in that
environment. It does not prove production throughput, 30.63 µs unless measured,
or the Go Multi-Krum path (this is the Python `node.aggregate` test).

**Output:** `results/go-live/evidence/round2/g2_benchmark_aggregate.json` plus
a short `.md` with the comparison and caveats.

---

## R3 — G5/N3: 1,024-node simulator capture (PLAN)

**Gap:** `docs/lan-multinode-final-report.md:44` cites
`phase6/flower-local-sim-1k.txt` (3,885.9 nodes/s, 0.791 s, accuracy 0.94,
loss 0.18), but `phase6/` and the output do not exist.

**Prereqs:** `sdk/python` environment with Flower/the integrated simulator
dependencies. `make` is not installed; use the underlying Python command.

**Command (illustrative):**
```bash
cd sdk/python
python3 -m venv .venv-round2
. .venv-round2/bin/activate
pip install -e .          # or the project’s simulation extra
python examples/flower_integrated/local_simulator.py \
  --virtual-nodes 1024 --rounds 3 --ci \
  2>&1 | tee ../../results/go-live/evidence/round2/g5_simulator_1024.log
```
Capture the simulator’s JSON/structured output, plus host, OS, Python version,
dependency versions, and the exact command. If the simulator only prints a
summary, wrap it in a small collector that writes JSON; do not invent fields.

**Pass:** 1,024 virtual nodes × 3 rounds completes; output contains throughput,
accuracy/loss (or the simulator’s documented metrics), and metadata; the old
3,885.9 figure is either replaced by the new run with a run ID or marked
unverified.

**What it proves:** the simulator loop runs at 1,024 virtual nodes for 3 rounds
in that environment. It does not prove a federation, network, Byzantine behavior,
or real scale.

**Output:** `results/go-live/evidence/round2/g5_simulator_1024.{json,md}` and
the updated LAN report text.

---

## R4 — G8: chaos recovery report consistency (PLAN)

**Gap:** `chaos-reports/orchestrator-summary.json` is 19 s / 90 s; the
validation report says orchestrator 8 s / 120 s. Prometheus/Grafana/TPM rows
match their summaries. The validation table mixes thresholds.

**Plan:** write/regenerate `results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md`
(or a new dated report) from the current `chaos-reports/*summary.json`, with one
threshold per scenario and run IDs. Add a consistency check that fails if a
summary latency/threshold differs from the report.

**Commands:** inspect/parse the four summaries; run the existing
`scripts/validate_failure_injection_latency.py` if its inputs match; otherwise
generate the table from the summaries and diff it.

**Pass:** every scenario’s latency/threshold equals its summary; one consistent
threshold policy or explicit per-scenario thresholds; run IDs recorded.

**What it proves:** the validation report matches the current chaos summaries.
It does not perform a new fault injection or prove real recovery.

**Output:** updated validation report and a small consistency-check script/test
if one is added.

---

## R5 — G9/N5: recovery/fault-tolerance generator (PLAN)

**Gap:** `results/recovery_time_report.json` and
`results/fl/fault_tolerance_report.json` exist with assumptions, but no script/
Makefile/workflow writes them.

**Plan:** add `scripts/generate_recovery_fault_reports.py` (or a Makefile
target) that regenerates both reports from their stated assumptions: 50 ms RTT,
four servers, 84-byte model, dropout rates/strategies, and the report-specific
scenario definitions. Run it twice to check determinism; diff against the
committed reports. If exact reproduction is not possible, replace the reports
with a new run and record the model/version.

**Pass:** generator runs; output is valid JSON; regeneration matches or
supersedes the committed reports with a run ID; assumptions are embedded in
the output.

**What it proves:** the model is reproducible from stated assumptions. It does
not prove real recovery, real failover, or production behavior.

**Output:** generator script, regenerated JSONs, and a short note on any
numeric changes.

---

## R6 — G1/N6/U1: ZK bench metadata (PLAN)

**Gap:** the ZK JSONs lack `git_sha`, host, OS, Go version, and circuit
revision/commit metadata.

**Plan:** modify `cmd/zkweightbench` to emit those fields (and the circuit
constraints/revision) in its JSON output; regenerate a new timestamped
artifact; keep the 2026-11-18 and current artifacts labeled historical/current
as appropriate. Do not relabel the current 11,165-constraint artifact as
9,569.

**Pass:** new JSON includes the metadata fields and the measured constraints;
the historical files remain unchanged/labeled; the static/claim checks still
pass.

**What it proves:** provenance for new ZK bench runs. It does not change the
measured performance or prove the old runs’ hardware.

**Output:** modified writer, new timestamped JSON, and a metadata schema note.

---

## R7 — N7/U3: 10M report metadata (PLAN)

**Gap:** `results/byzantine_10m_validation_report.json` lacks host, Python
version, runtime, and shard-count assumptions; the script hardcodes the model.

**Plan:** add metadata fields or a generator that records them; label the
artifact as a 10M-configuration simulation, not 10M participants. If the report
is regenerated, include the model constants and run ID.

**Pass:** metadata present; the 10M label is explicit; no claim of real 10M
participants.

**What it proves:** the model run’s environment/assumptions. It does not prove
10M-node operation or real Byzantine detection.

**Output:** updated JSON/report and a schema/metadata note.

---

## R8 — N2: full SHA-256 or new manifest (PLAN)

**Gap:** `results/scale/500node_scale_test_manifest.json` has a 16-hex
`sha256_record`.

**Plan:** add a full 64-hex SHA-256 (or a new manifest with the full hash and
an explicit note that the old value is truncated). Do not present the truncated
value as a full digest.

**Pass:** new/updated manifest has a full 64-hex digest or an explicit
`truncated: true`/label; the old record remains identifiable.

**What it proves:** record integrity for the new manifest. It does not
retroactively verify the old truncated value.

**Output:** updated manifest/JSON and a one-line note.

---

## R9 — U2: K8s metadata / current Kind matrix (PLAN)

**Gap:** the 2026-08-10 K8s record lacks image digests, kubectl/kind versions,
and raw pod logs; it has a 20-pod sample and aggregate counters.

**Plan:** if Docker/kind are available, rerun the Kind matrix
(`make run-kind-scale-evidence` or `scripts/run_kind_scale_matrix.sh` plus the
latency collector) and capture image digests, kubectl/kind versions, raw pod
logs, and the 500/700 results. If not available, document the historical
metadata gap and do not claim the old record was enriched.

**Pass:** current matrix includes image digests/versions/raw logs; the old
2026-08-10 file is labeled historical. If rerun, the new summary reports the
actual environment and any failures (e.g., 700 scheduling/memory).

**What it proves:** the current Kind matrix. It does not prove multi-host,
WAN, or 10K/1M scale.

**Output:** new matrix/summary/logs under `results/go-live/evidence/`, or a
documented gap.

---

## R10 — U5: go-live gate metadata (PLAN)

**Gap:** `results/go-live/go-live-gate-report.json` lacks runner/OS/toolchain
and commit metadata; strict fails on host UDP/sysctl and public listeners.

**Plan:** modify `scripts/validate_go_live_gates.py` to emit runner/OS/toolchain
/commit and the exact preflight inputs; regenerate strict/advisory outputs.
Keep the strict failure honest; do not relabel it as a pass.

**Pass:** new JSON includes metadata; strict still fails on the same host
conditions (or documents a waiver); advisory result is consistent.

**What it proves:** the gate run’s environment and result. It does not fix the
host preflight or prove GA readiness.

**Output:** modified validator, new gate JSON/MD, and a metadata schema note.

---

## R11 — P1/P2: refinement cross-check (PLAN)

**Gap:** P1 packages delivered; P2 coverage map delivered but the gap asks for
a cross-check against the packages.

**Plan:** run `python3 scripts/check_refinement.py --lean
proofs/Specification/System.lean --go internal/ --json`; verify the coverage
map rows 8–9, 12, 13, and 49 (21 as context) and the 44 rows without a
dedicated package. Correct the map if the mapping is inaccurate.

**Pass:** checker `ok: true`, no missing files; coverage map matches packages;
any discrepancies recorded.

**What it proves:** documentation/package coverage. It does not add new
runtime evidence.

**Output:** checker output, updated coverage map if needed, and a short note.

---

## R12 — N8: clean Lean build (PLAN)

**Gap:** incremental `lake build` passed (8443 jobs); clean build from empty
`.lake` was not run.

**Plan:** run a clean build in CI with cached Mathlib, or in a disposable
workspace with `lake clean` and a long timeout. Archive the build log. The
incremental pass does not prove a clean build.

**Pass:** build completes with 0 errors; log archived; 0 `sorry`/`admit`/new
axioms; native_decide stays within allowlists.

**What it proves:** a clean Lean build succeeds. It does not prove theorem
content beyond the existing checks.

**Output:** build log, clean-build note, and updated T7 status.

---

## R13 — N1/N9: current Kind/10M/10k reruns (PLAN / scheduled batch)

**Gap:** the index cites historical captures; full reruns were not run.

**Plan:** separate scheduled batch with explicit environment/budget:
- Kind matrix/latency rerun if Docker/kind available.
- 10M Byzantine simulation rerun with host/runtime metadata (if the script
  supports it; otherwise document the model).
- 10k swarm profile rerun (in-process; not a distributed soak).

**Pass:** scripts complete; outputs have environment/run IDs; historical files
remain labeled. Do not present reruns as regeneration of the old records unless
the command actually reproduces them.

**What it proves:** current reruns in the stated environment. It does not prove
historical reproducibility or 1M production scale.

**Output:** new run dirs/summaries and a batch report.

---

## R14 — Larger suite gaps: adversarial/full BFT/WAN/scale/hardware TPM/pentest (BLOCKED / separate phase)

These are the suite report’s remaining evidence gaps, not in the 25-item list:

1. **WAN/latency/loss:** toxiproxy or privileged `tc netem` on a path with real
   impairment; 2 Byzantine, m=6, repeated seeds; compare filtering/latency to
   the LAN baseline. Host B has no passwordless sudo; Host A is Windows with no
   `tc`. A loopback run is not a WAN run.
2. **Adaptive/colluding Byzantine:** gradients that mimic the honest
   distribution, not one fixed outlier; f=2, including the boundary where
   Multi-Krum’s assumptions fail. **Unit boundary + large-bias live LAN pass
   are done** (`adaptive-large-m6`, `colluding-large-m6`: 10/10 complete
   batches, honest 0–5 selected, 6–7 filtered, `ok=true`). The low-bias live
   run completed 10/10 `ok=false`: both Byzantine selected every round; the
   live boundary failure is confirmed. The unit test shows bias 0/0.01 selects
   both Byzantine in 64/64 seeds and 0.05+ filters 0/192. Live 0.05+ was then
   run: 10/10 complete but `ok=false`, Byzantine selected in 9/10 rounds; the
   0.05+ unit result does not reproduce live. The low-bias live boundary is
   lower/intermittent, and a robust aggregation/full BFT change is required.
   Full BFT/consensus is still blocked.
3. **Full BFT/consensus:** multi-round consensus/finality under Byzantine
   messages, partition/recovery, and liveness — not just aggregation filtering.
4. **Real scale:** 100+ node swarm or a 1M deployment; a model is not a
   deployment. The bftbench model (486 nodes, 62,336 bytes/round, Chernoff
   0.0288) is not a 1M run.
5. **Hardware TPM:** a build with `MOHAWK_ATTESTATION_BACKEND=hardware` and a
   real TPM device; the current logs are software-only.
6. **External pentest:** a scoped external assessment; not run.

**Pass:** each test has a pre-registered metric, run ID, environment, and a
“what this does not prove” line. **Blocked** here by infrastructure/privileges;
do not claim results without them.

---

## Round 2 definition of done

- R1 committed and verified (done).
- R2–R11 either executed with artifacts/metadata and validators, or explicitly
  marked blocked with the missing dependency named.
- Every new artifact has commit SHA/host/OS/toolchain/run ID where applicable.
- The review doc is updated with actual results; no “expected” values are left
  as results.
- The GA readiness text does not claim hardware TPM, full BFT, WAN, 1M, clean
  Lean, or external audit from these runs.
- The PR/branch is pushed and CI is green or every remaining failure is
  classified as infrastructure/host-specific.
