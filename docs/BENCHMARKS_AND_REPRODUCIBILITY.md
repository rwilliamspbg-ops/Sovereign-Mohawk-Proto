# Benchmarks and Reproducibility

This page is the single entrypoint for performance evidence and reproducible runs.

## Quick Repro (Local)

Run baseline reproducibility artifacts:

```bash
make benchmarks-reproducibility
```

This generates or refreshes:

- `results/metrics/fedavg_benchmark_compare.md`
- `test-results/swarm-runtime/scaled_swarm_benchmark_report.json`
- `test-results/swarm-runtime/scaled_swarm_benchmark_report.md`
- `results/metrics/fedavg_scale_gate_validation.json`
- `results/metrics/fedavg_scale_gate_validation.md`

> **Local-only outputs (2026-12-18).** Outputs under `results/metrics/` are generated locally and are **not committed by default**: `.gitignore` ignores `results/**` (with a curated allowlist), so a fresh clone only sees artifacts that were deliberately curated. Committed/curated today: `results/metrics/fedavg_benchmark_compare.md` and `results/metrics/release_performance_evidence.md` (force-added snapshots), plus the allowlisted `results/metrics/scaling_evidence_spotlight_2026-04-11.md` and `results/metrics/latest_release_performance_badge.json`. **Local-only (ignored, not present in a fresh clone):** `results/metrics/fedavg_scale_gate_validation.json`, `results/metrics/fedavg_scale_gate_validation.md`, and `results/metrics/accelerator_backend_compare.json` / `results/metrics/accelerator_backend_compare.md` (the last two cited by `README.md`). The `test-results/swarm-runtime/` reports are not gitignored and are committed when generated.

## Simulator-First Repro (Laptop)

Run a zero-config local simulation with 1k+ virtual nodes:

```bash
make simulate-fl-1k
```

Or customize:

```bash
cd sdk/python
python examples/flower_integrated/local_simulator.py --virtual-nodes 1500 --rounds 5
```

## FedAvg Compare Against `main`

Run direct benchmark compare with configurable parameters:

```bash
BASE_REF=origin/main BENCH_TIME=300ms BENCH_COUNT=10 BENCH_CPU=2 \
  bash scripts/benchmark_fedavg_compare.sh
```

Output report:

- `results/metrics/fedavg_benchmark_compare.md`

## Swarm Runtime Report Build

Convert matrix JSONL outputs into normalized machine + markdown reports:

```bash
python3 scripts/publish_swarm_runtime_benchmarks.py
```

Output reports:

- `test-results/swarm-runtime/scaled_swarm_benchmark_report.json`
- `test-results/swarm-runtime/scaled_swarm_benchmark_report.md`

## Scale Gate Validation

Validate throughput floor and pre/post metric deltas:

```bash
python3 scripts/validate_fedavg_scale_gates.py
```

## Public Evidence Index

For externally shared evidence and artifacts, see:

- `PUBLIC_ARTIFACTS.md`
- `results/metrics/release_performance_evidence.md`

## Evidence Artifact Policy

Committed benchmark evidence must be **generated**, **strict JSON** and **host-clean**.
`scripts/ci/check_benchmark_evidence.py` (workflow `Benchmark Evidence Check`) enforces all
three on any change under `benchmarks/`.

- **Curated snapshot only.** Keep the generated `report.json` + `summary.csv`. Per-repetition
  and per-condition host artifacts are gitignored (`benchmarks/artifacts/full_suite/.gitignore`)
  or uploaded as CI/release artifacts — never committed.
- **Single source of truth.** `summary.csv` is written by `render_summary_rows()` in
  `benchmarks/full_suite.py` and regenerated from `report.json` by the CI check; a hand-edited
  or hand-copied summary fails the gate. Fix with
  `python3 scripts/ci/check_benchmark_evidence.py --fix`.
- **Strict JSON.** No `NaN`/`Infinity` tokens (they are not valid JSON); non-finite
  measurements are recorded as `null` by `sanitize()`.
- **Host hygiene.** No hostname, private IPv4, MAC, `*.local`, `DESKTOP-*` or host NIC name in
  committed evidence. Use a coarse `host_label` machine class (e.g. `windows+deskmini`) instead
  of a specific host identity.
- **Snapshot labels.** Each snapshot carries `generated_utc` (or `recorded_utc`) and
  `host_label`; full_suite additionally records the committing `commit` SHA + `commit_source`,
  `snapshot_max_age_hours`, and `stale_after_utc` (a `_snapshot` row is added to `summary.csv`
  when the snapshot schema is present). A snapshot older than the code it describes is stale;
  `stale_after_utc` is the expected expiry (default 24h, `--max-age-hours`).

## Reproducibility Runbook

```bash
# Full matrix — assertion-driven status; exits nonzero unless every selected area is ok
python3 benchmarks/full_suite.py --host-label <machine-class>
# Partial runs are explicit and are recorded as partial — never "ok"
python3 benchmarks/full_suite.py --allow-partial
# Regenerate the committed summary from report.json (single source of truth)
python3 scripts/ci/check_benchmark_evidence.py --fix
```

`full_suite` resolves `--commit` > `$SMP_BENCH_COMMIT` > `git rev-parse HEAD` and writes
`commit`, `commit_source`, `snapshot_max_age_hours`, and `stale_after_utc`
(schema `full-suite-snapshot-v2`). `rerun_log.py` records that SHA and never substitutes
`generated_utc` for it.

- **No hardcoded host.** SSH host / NIC / destination come from flags or
  `SMP_BENCH_SSH_HOST` / `SMP_BENCH_TC_INTERFACE` / `SMP_BENCH_TC_DST`; the class label from
  `--host-label` / `SMP_BENCH_HOST_LABEL`.
- **`sudo tc` is opt-in.** Netem/tc phases require `--allow-tc` and a target; a failed `tc`
  apply fails the phase closed (it never reports a shaped run that was not shaped).
- **Status vocabulary.** `ok` = inner assertions passed; `partial` = the driver ran but not
  every assertion/repetition passed; `gap` = not run / no driver; `error` = the area raised.
  Only `ok` counts as ok — driver exit 0 is never success.

## Variance and Flakiness

- Summaries report repetition counts (`n_reps`, `n_ok`, `n_failed`) per area/condition. An
  `ok` without its repetition count and spread is not evidence — record min/median/max (or
  stdev) alongside the mean.
- **Per-rep retention.** A/B conditions keep each `rep-XX.json` and emit `per_rep` plus
  `variance` (min/median/p90/max/stdev/n) from `summarize_variance()`; M/N timing blocks
  retain `samples_ms` and emit `timing_variance`/`variance`. Areas that only produce a single
  run or aggregate counts (C/D/E/F/I/J/L/K) do not claim variance — that is a driver-emission
  gap, not a zero. `summarize_variance([])` is n=0 with null statistics, never fabricated zeros.
- **Flakiness tracking.** Intermittent failures are recorded by test/check name, not silently
  rerun. A gate whose flake rate is unmeasured is reported as **unknown** and must not be made
  a required merge gate until measured (see #699). A gate flaking above the agreed threshold is
  quarantined with a linked fix issue rather than made required.
- **Current flake rate:** unknown for the benchmark evidence checks (no multi-run history
  recorded yet); they are advisory until measured.

- **Rerun log.** `benchmarks/rerun_log.py --record --report <report.json>` appends each
  run to `benchmarks/reruns.jsonl`; `--report` prints per-area flake rate and flags any
  area above `--threshold` (default 20%) for quarantine. The log stores `commit`/`commit_source`
  and `generated_utc` separately and never falls back to the timestamp for `commit`; runs
  logged before #717 without a commit are flagged by a warning. A gate above threshold is not
  made a required merge gate until measured (#699). The evidence workflow prints the
  current flake table.

## Evidence Gate Scope (#717)

`scripts/ci/check_benchmark_evidence.py` cross-checks every tracked per-rep family, not only
`artifacts/full_suite/`:

- **full_suite**: `summary.csv` == `render_summary_rows(report.json)` (single source), strict JSON, host hygiene.
- **wan_distributed_***: `report.json` aggregates (min/median/p90/max/stdev/n) are recomputed from
  `rep-*.json` using `virtual_nodes*rounds/wall_seconds`; `summary.csv` rows are compared
  field-by-field. `combined_tps` is enforced whenever populated (the #725 writer fix); the
  pre-#725 all-empty column is tolerated. The five committed WAN report.json files predate the
  driver's `stdev` field, so this PR adds the derived `stdev` from the committed reps.
- **zk-netem-loss-partition**: `summary.json` conditions exactly match `per-phase/*.json`; latency
  mean/CI95/min/max is recomputed from `samples_ms`; `summary.summary` aggregates/overall are
  recomposed; `run-meta.json` environment conditions match.
- **adaptive_***: report `summary` is recomputed from per-seed `runs` (mean/population stdev/best/n),
  `summary.csv` rows are compared at 4dp rounding, and `adaptive_variants.json`,
  `hierarchical_vs_flat.json`, and `alpha_sweep.json` summaries/rows are validated against their
  per-seed arrays plus their paired CSVs.

Non-evidence files (logs, `tc-state.txt`, README) are not semantically cross-checked; they remain
subject to strict-JSON/host-hygiene only. The gate does not fail on the pre-#725 empty WAN
`combined_tps` column.

## Claim Hygiene (benchmark docs / PRs)

- Label the environment: `loopback`, `emulated-WAN (tc/netem)` or `model-based` — never present
  a loopback or emulated result as a real distributed deployment result.
- Distinguish **formula-derived maxima** (e.g. Chernoff bounds) from **measured** numbers and
  say which is which inline.
- "Drivers completed" is **not** "assertions passed". Report the assertion-derived status
  (`ok`/`partial`/`gap`/`error`), never the exit code.
