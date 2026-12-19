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
