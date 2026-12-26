# Byzantine-Ablation Harness: CIFAR-10 and LEAF FEMNIST (`benchmarks/cifar10_byzantine`)

Seeded, deterministic federated-learning harness that reproduces the paper's
four configurations for **CIFAR-10** (T-02a: no-security baseline, Multi-Krum
under a 35 % coordinated Byzantine attack, Multi-Krum + DP noise at ε = 2.0,
full stack) and adds a **LEAF FEMNIST** real-world non-i.i.d. configuration
(T-02b) using the dataset's natural per-writer shards. It emits a regenerable
evidence artifact for each.

The CIFAR artifact backs the manuscript's CIFAR-10 accuracy tables
(`docs/ACADEMIC_PAPER.md` §13.2–13.3, `docs/sovereign_mohawk_ieee.tex`), which
previously had **no artifact anywhere in the repository**
(`grep -rl '86\.4|88\.2' results/ captured_artifacts/ test-results/` returned
zero hits), violating the repo's own rule in `docs/CLAIM_BOUNDARY_V1.md` §5.1
that every public number must point to a regenerable artifact.

The FEMNIST artifact is a separate check on larger, real-world, non-i.i.d.
data (LEAF/Flower FEMNIST: 28×28 grayscale, 62 classes, 3,597 writers). It is
**not** a claim about the CIFAR-10 manuscript numbers; the two datasets have
different input shapes, class counts, writer counts and shard structure.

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
* **Full stack.** Per-client clipping plus a SHA-256 digest computed locally
  before aggregation (`commitments_computed` in the JSON). This is an integrity
  simulation, not a network trust boundary: the digest is not verified against a
  remote signer, and the per-client clip does change the aggregated value.
* **Determinism.** Every source of randomness is seeded and recorded in the
  JSON; two runs with the same `--seed` produce identical accuracy values.

Datasets are handled by a small abstraction:

| Dataset | Input | Classes | Clients / partition | Notes |
| --- | --- | ---: | --- | --- |
| CIFAR-10 | 3×32×32 | 10 | 20, IID (or Dirichlet) | official python batches; `data/cifar-10-batches-py` |
| LEAF FEMNIST | 1×28×28 | 62 | 50, `--partition leaf` | LEAF/Flower writer shards; `data/femnist/{train,test}/*.json` |

This is an **empirical evidence harness** at a reduced scale — a single-host
simulation, a ~14.7 k-parameter CNN (CIFAR) / ~16.1 k (FEMNIST), and a
training subset. It is **not** a proof, not a deployment-scale result, and not
the full configuration behind the manuscript's numbers. See the `limitations`
array in the JSON.

## Requirements

* Python with `torch` (CPU) and `numpy` — this host has `torch 2.14.1+cpu` and
  `numpy 2.5.3` under `python3.12`. `torchvision` and `flwr` are **not**
  required (CIFAR-10 is parsed from the official python batches; LEAF JSON is
  parsed directly; the FL loop is implemented in-harness).
* Go (to build the helper once). No Lean build is required.
* For the FEMNIST conversion tool only: `pyarrow`, `pillow`, `huggingface_hub`
  (see `requirements-femnist-data.txt`). The benchmark runtime itself does not
  need them once `data/femnist` exists.

## One-time setup

```bash
# from the repo root
cd benchmarks/cifar10_byzantine

# 1. build the real Multi-Krum Go helper
mkdir -p bin
go build -o bin/multikrum_helper.exe ./multikrum_helper
```

### CIFAR-10 data

```bash
mkdir -p data && cd data
curl -sL -o cifar-10-python.tar.gz https://www.cs.toronto.edu/~kriz/cifar-10-python.tar.gz
tar xzf cifar-10-python.tar.gz && cd ..
```

The archive sha256 is
`6d958be074577803d12ecdefd02955f39262c83c16fe9348329d7fe0b5c001ce`.

### LEAF FEMNIST data

The benchmark consumes LEAF-style `train/` and `test/` JSON objects. The
`flwrlabs/femnist` Hugging Face release is the LEAF FEMNIST data (814,277
images, 3,597 writers, 62 classes) but ships a single train split, so the
conversion tool creates a deterministic **writer-disjoint** test split: distinct
writers are taken in parquet order and every `--test-every` (default 10, i.e.
~10 %) writer goes to test. Train and test writers never overlap. This derived
split is documented in `conversion_meta.json`; it is not the original LEAF
train/test split.

```bash
python3.12 -m pip install -r requirements-femnist-data.txt
python3.12 femnist_from_hf.py --out-dir data/femnist --test-every 10
```

The tool downloads the pinned Hugging Face snapshot
(`df739a2b09df2b5cc1ec93107659b9a9a8566487`), writes one JSON object per
writer under `data/femnist/train/` and `data/femnist/test/`, and writes
`conversion_meta.json` with the source revision, parquet SHA-256, split rule,
image/writer totals and the JSON manifests. The full conversion is ~2.4 GB and
~3,600 files; `data/` is gitignored. Re-running with a different `--test-every`
or caps rewrites the split (old JSON files are removed first).

## Reproduce (CIFAR-10 full ablation, ~20–30 min on one CPU)

```bash
python3.12 harness.py \
  --dataset cifar10 --partition iid \
  --clients 20 --rounds 30 --train-subset 6000 --test-subset 2000 \
  --local-epochs 3 --lr 0.1 \
  --byz-frac 0.35 --attack-gamma 5 \
  --eps 2.0 --delta 1e-5 --clip 1.0 \
  --seed 20261218 \
  --out-json ../../captured_artifacts/cifar10_byzantine_2026-12-18.json
```

## Reproduce (LEAF FEMNIST real run)

Use a client count that satisfies the Multi-Krum precondition `n > 2f+2`
(`f = round(byz_frac * n)`). With 50 clients and `--byz-frac 0.35`, `f = 18`
and `2f+2 = 38 < 50`, so the security configs are valid. The full converted
corpus is 3,597 writers / 814,277 images; this run uses a 200k-image train /
50k-image test subset and the real writer shards for the 50 simulated clients.

```bash
python3.12 harness.py \
  --dataset femnist --partition leaf \
  --data-dir data/femnist \
  --clients 50 --rounds 20 \
  --train-subset 200000 --test-subset 50000 \
  --local-epochs 1 --lr 0.05 \
  --byz-frac 0.35 --attack-gamma 5 \
  --eps 2.0 --delta 1e-5 --clip 1.0 \
  --seed 20261218 \
  --configs all \
  --out-json ../../captured_artifacts/femnist_byzantine_2026-12-18.json
```

The test split is held-out writers, so evaluation is writer-disjoint. The
committed evidence artifact uses a bounded CPU run (100k train / 20k test, 20
clients, 10 rounds, 1 local epoch) to keep the single-host runtime manageable;
the command above is the fuller 50/20/200k/50k configuration. The negative
control must collapse toward chance (~1/62 ≈ 1.6 %); Multi-Krum under the
attack should recover substantially. The DP configurations may collapse if
the Gaussian noise dominates the per-coordinate signal at this model scale —
that is an empirical outcome, recorded with the measured noise/signal in the
JSON, not a harness error. A full CPU run is minutes to tens of minutes depending
on the subset and host; it is intentionally heavier than `--fast`.

## CI-feasible mode (`--fast`, ~30 s)

```bash
# CIFAR-10 (default data/partition)
python3.12 harness.py --fast --out-json /tmp/cifar_fast.json

# FEMNIST (requires data/femnist; caps rounds/data, near chance by design)
python3.12 harness.py --fast --dataset femnist --data-dir data/femnist \
  --out-json /tmp/femnist_fast.json
```

`--fast` caps rounds at 3 and the data subsets at 1 000. It exercises the whole
pipeline (data → federation → real Go Multi-Krum → DP → JSON) but the model
does not converge, so its accuracies are near chance by design. Use it as a
smoke/regression test, not as evidence.

## Adaptive / non-IID attack experiment (`adaptive_real.py`)

The optional adaptive-attack script supports both datasets:

```bash
python3.12 adaptive_real.py \
  --dataset femnist --data-dir data/femnist --partition leaf \
  --clients 50 --byz-frac 0.3 --rounds 10 --epochs 1 --seeds 3 \
  --defenses fedavg,trimmed_mean,median,flat_krum \
  --attacks none,negated,adaptive \
  --out ../../captured_artifacts/femnist_adaptive
```

For FEMNIST the default train/test subsets are 10,000/2,500 when
`--train-subset`/`--test-subset` are 0; pass larger values for a fuller run.
`trimmed_mean`/`median` are numpy re-implementations in this script; `flat_krum`
uses the real Go helper. The script checks the same `n > 2f+2` precondition.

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
filtering**. Its accuracy must collapse toward chance (~10 % CIFAR-10, ~1.6 %
FEMNIST). If it does not, the attack or harness is wrong and the positive
results are not evidence. The renderer uses a dataset-aware chance threshold
(`min(0.15, max(0.02, 1.5/classes))`). The harness exits with an error if the
Multi-Krum precondition `n > 2f+2` is violated rather than calling the Go helper
with an invalid `f`/`m`.

## Outputs

* `captured_artifacts/cifar10_byzantine_2026-12-18.json` / `.md` — the CIFAR-10
  T-02a artifact and report.
* `captured_artifacts/femnist_byzantine_2026-12-18.json` / `.md` — the LEAF
  FEMNIST T-02b artifact and report, with the dataset block recording
  `name/source/sha256/train_total/test_total/train_used/test_used/preprocessing`,
  `channels`/`image_size`/`classes`, `users`, `partition`, `hash_scope`
  (`input_json_manifest` for LEAF JSON) and `data_dir`.

The JSON is self-describing: schema version, git commit, interpreter/backend
versions, dataset + hash, all hyperparameters/seeds, per-config accuracy,
per-round series/diagnostics, wall time, `model_params`, `limitations`, and the
DP metadata. Reports are generated by `render_report.py`; the full-stack line
reports the number of computed per-client clip/SHA-256 digests and notes that
this is a local simulation, not a network trust boundary. Newer artifacts
use `commitments_computed`; the committed CIFAR-10 artifact uses the earlier
`commitments_verified` key, and the renderer accepts both.

## Tests and CI

```bash
python3.12 -m unittest benchmarks.test_femnist_harness -v
```

The suite covers: LEAF loading (shapes, per-writer shards, deterministic limits,
normalization to [0,1]; the real 62-class corpus is exercised by the full
conversion/run), IID/Dirichlet partition coverage, the end-to-end FEMNIST harness
artifact + report (skips without torch or the compiled helper), and the
parquet→LEAF conversion on a tiny parquet (skips without pyarrow/Pillow). The `benchmark-evidence-check` CI job runs this
test module; the pure loader/partition tests run without torch, and the smoke/
conversion tests skip when their optional dependencies are missing. The full
FEMNIST run is CPU-heavy and is not part of the advisory evidence job.

## Files

| Path | Purpose |
| --- | --- |
| `harness.py` | The harness (data, model, federation, attack, DP, aggregation, JSON emit). CIFAR-10 and LEAF FEMNIST. |
| `adaptive_real.py` | Optional adaptive-attack/non-IID experiment; CIFAR-10 and LEAF FEMNIST. |
| `render_report.py` | Renders the JSON artifact to the human-readable markdown report; dataset-aware chance threshold/reproduce command. |
| `femnist_from_hf.py` | One-time HF parquet → LEAF-style per-writer JSON converter (writer-disjoint test split). |
| `requirements-femnist-data.txt` | Dependencies for the conversion tool only. |
| `benchmarks/test_femnist_harness.py` | Loader/partition/unit/end-to-end/conversion tests. |
| `multikrum_helper/main.go` | stdin/stdout JSON bridge to the internal aggregations (`MultiKrumAggregate` by default; `mean`/`trimmed`/`median` via `mode`). |
| `multikrum_helper/main_test.go` | Dispatches each `mode` to the internal implementation (default = krum). |
| `bin/multikrum_helper.exe` | Compiled helper (build artifact, gitignored). |
| `data/cifar-10-batches-py/` | CIFAR-10 (gitignored, re-downloadable). |
| `data/femnist/{train,test}/` | Converted LEAF JSON (gitignored, re-convertable). |
| `data/femnist/conversion_meta.json` | Conversion provenance (source revision, split rule, manifests). |

## DP accounting claim boundary

`achieved_epsilon` is a zCDP-derived total budget, not an exact `(epsilon, delta)` guarantee. See [docs/DP_ACCOUNTING_BOUNDARY.md](../../docs/DP_ACCOUNTING_BOUNDARY.md). The q^2 Poisson-subsampling factor is exact at q=1 and leading-order for small q; the budget uses the expected selected count while realized noise uses `n_used`; Multi-Krum selection is data-dependent and the fixed-participation `2C/n` bound does not apply. The reduced r734 FEMNIST configuration has a ~5% clean-accuracy ceiling, so read DP utility claims next to that limit.

Run the claim lint from the repository root: `python3 scripts/ci/check_dp_epsilon_claims.py`.

## Honest limitations

* Single-host simulation of the client count; this is not a 500-pod /
  500-container deployment. The documented 50-writer/full-corpus run simulates
  50 writers on one host; the committed evidence run uses 20 clients /
  100k train / 20k test to bound the single-host CPU time.
* Small CNN and a training subset (CIFAR 6k/2k by default; FEMNIST 200k/50k in
  the documented real run, or the full converted corpus if you pass larger
  limits); not the full-scale model/epochs behind the manuscript's numbers.
* DP uses a single-round Gaussian mechanism with no composition across rounds;
  an RDP-composed total budget over the recorded rounds would be strictly
  stronger (noisier) than the reported per-release epsilon.
* The LEAF FEMNIST test split is a derived writer-disjoint 10 % split from the
  HF single-split release, not the original LEAF train/test JSON. The data is
  real LEAF/Flower FEMNIST; the split is a benchmark construction.
* The full-stack integrity layer computes per-client clip/SHA-256 digests
  locally; it is not a network trust boundary or a remote signature verification.
* CPU-only, single-thread torch; wall time is not comparable to a GPU/accelerated
  run. Absolute accuracies depend on the subset, rounds, local epochs and seed;
  the FEMNIST artifact does not validate the CIFAR-10 manuscript tables.
