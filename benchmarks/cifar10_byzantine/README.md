# CIFAR-10 Byzantine-Ablation Harness (`benchmarks/cifar10_byzantine`)

Seeded, deterministic federated-learning harness that reproduces the paper's
four CIFAR-10 configurations (no-security baseline, Multi-Krum under a 35 %
coordinated Byzantine attack, Multi-Krum + DP noise at ε = 2.0, full stack)
and emits a regenerable evidence artifact.

It exists because the manuscript's CIFAR-10 accuracy tables
(`docs/ACADEMIC_PAPER.md` §13.2–13.3, `docs/sovereign_mohawk_ieee.tex`) had **no
artifact anywhere in the repository** (`grep -rl '86\.4|88\.2' results/
captured_artifacts/ test-results/` returns zero hits), violating the repo's own
rule in `docs/CLAIM_BOUNDARY_V1.md` §5.1 that every public number must point to
a regenerable artifact.

## What it exercises

* **Aggregation under test = the repository's real code.** The security path
  calls `internal.MultiKrumAggregate` (Go) through a small compiled helper
  (`multikrum_helper/`), not a Python re-implementation of Krum. The same helper
  also exposes `internal.Mean` (FedAvg), `internal.TrimmedMean` and
  `internal.Median` through its `mode` field, so trimmed mean/median are the real
  Go implementations too. The baseline / negative control use a plain elementwise
  mean (standard FedAvg).
* **Attack.** Every Byzantine client trains honestly, then submits
  `-gamma * (honest model delta)` (coordinated sign-flip + amplification,
  default `gamma = 5`).
* **DP.** Standard Gaussian mechanism: per-client mean released with noise
  `N(0, (C/n_sel)^2 * sigma^2)`, `sigma = sqrt(2 ln(1.25/delta))/eps`.
* **Determinism.** Every source of randomness is seeded and recorded in the
  JSON; two runs with the same `--seed` produce identical accuracy values.

This is an **empirical evidence harness** at a reduced scale — a single-host
simulation, a ~14.7 k-parameter CNN and a 6 000-image training subset. It is
**not** a proof, not a deployment-scale result, and not the full configuration
behind the manuscript's numbers. See the `limitations` array in the JSON.

## Requirements

* Python with `torch` (CPU) and `numpy` — this host has `torch 2.14.1+cpu` and
  `numpy 2.5.3` under `python3.12`. `torchvision` and `flwr` are **not**
  required (CIFAR-10 is parsed directly from the official python batches; the
  FL loop is implemented in-harness).
* Go (to build the helper once). No Lean build is required.

## One-time setup

```bash
# from the repo root
cd benchmarks/cifar10_byzantine

# 1. build the real Multi-Krum Go helper
mkdir -p bin
go build -o bin/multikrum_helper.exe ./multikrum_helper

# 2. fetch CIFAR-10 (sha256 6d958be074577803d12ecdefd02955f39262c83c16fe9348329d7fe0b5c001ce)
mkdir -p data && cd data
curl -sL -o cifar-10-python.tar.gz https://www.cs.toronto.edu/~kriz/cifar-10-python.tar.gz
tar xzf cifar-10-python.tar.gz && cd ..
```

## Reproduce (full ablation, ~20–30 min on one CPU)

```bash
python3.12 harness.py \
  --clients 20 --rounds 30 --train-subset 6000 --test-subset 2000 \
  --local-epochs 3 --lr 0.1 \
  --byz-frac 0.35 --attack-gamma 5 \
  --eps 2.0 --delta 1e-5 --clip 1.0 \
  --seed 20261218 \
  --out-json ../../captured_artifacts/cifar10_byzantine_2026-12-18.json
```

## CI-feasible mode (`--fast`, ~30 s)

```bash
python3.12 harness.py --fast --out-json /tmp/cifar_fast.json
```

`--fast` caps rounds at 3 and the data subsets at 1 000. It exercises the whole
pipeline (data → federation → real Go Multi-Krum → DP → JSON) but the model
does not converge, so its accuracies are near chance by design. Use it as a
smoke/regression test, not as evidence.

## Determinism check

```bash
python3.12 harness.py <same args> --out-json /tmp/run_a.json
python3.12 harness.py <same args> --out-json /tmp/run_b.json
python3.12 - <<'PY'
import json
a = json.load(open("/tmp/run_a.json"))["results"]
b = json.load(open("/tmp/run_b.json"))["results"]
assert {k: v["per_round_accuracy"] for k, v in a.items()} == \
       {k: v["per_round_accuracy"] for k, v in b.items()}
print("determinism OK")
PY
```

## Negative control

`fedavg_byzantine_negative_control` runs FedAvg under the attack with **no
filtering**. Its accuracy must collapse toward chance (~10 %). If it does not,
the attack or harness is wrong and the positive results are not evidence.

## Outputs

* `captured_artifacts/cifar10_byzantine_2026-12-18.json` — self-describing
  result (schema version, git commit, interpreter/backend versions, dataset +
  hash, all hyperparameters and seeds, per-config accuracy, per-round series,
  wall time, `limitations`).
* `captured_artifacts/cifar10_byzantine_2026-12-18.md` — human-readable report.

## Files

| Path | Purpose |
| --- | --- |
| `harness.py` | The harness (data, model, federation, attack, DP, aggregation, JSON emit). |
| `multikrum_helper/main.go` | stdin/stdout JSON bridge to the internal aggregations (`MultiKrumAggregate` by default; `mean`/`trimmed`/`median` via `mode`). |
| `multikrum_helper/main_test.go` | Dispatches each `mode` to the internal implementation (default = krum). |
| `bin/multikrum_helper.exe` | Compiled helper (build artifact). |
| `data/` | CIFAR-10 (gitignored, re-downloadable). |
