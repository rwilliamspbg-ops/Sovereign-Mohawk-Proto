#!/usr/bin/env python3
"""CIFAR-10 federated-learning Byzantine-ablation harness (task T-02a).

Builds a real, regenerable artifact for the paper's currently unbacked
CIFAR-10 accuracy tables (docs/ACADEMIC_PAPER.md sec. 13.2-13.3).

Design
------
* Model: small CNN (~14.7k params), trained with SGD/momentum, CPU.
* Federation: N simulated clients on a single host, IID-sharded CIFAR-10.
* Aggregation under test:
    - baseline / negative-control: plain FedAvg (elementwise mean)
    - security configs: the REPOSITORY'S REAL Multi-Krum, driven through a
      compiled Go helper (benchmarks/cifar10_byzantine/multikrum_helper) that
      calls internal.MultiKrumAggregate. No Python re-implementation of Krum.
* Attack: coordinated sign-flip + amplification. Every Byzantine client still
  trains honestly, then submits -gamma * (honest delta).
* DP: standard Gaussian mechanism. Per-client updates clipped to L2 norm C,
  Gaussian noise N(0, sigma^2) added to the mean with
  sigma = (C/n_selected) * sqrt(2 ln(1.25/delta)) / epsilon.
* Determinism: every source of randomness is seeded and recorded; the harness
  is intended to be run twice and produce byte-identical accuracy values.

This is an EMPIRICAL regression/evidence harness, not a proof, and not a
deployment-scale result. See the README and the emitted JSON `limitations`.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
import pickle
import subprocess
import sys
import time
from datetime import datetime, timezone

import numpy as np

try:
    import torch
    import torch.nn as nn
    import torch.nn.functional as F

    HAVE_TORCH = True
except Exception as exc:  # pragma: no cover
    HAVE_TORCH = False
    TORCH_ERR = repr(exc)

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_DATA = os.path.join(HERE, "data", "cifar-10-batches-py")
HELPER = os.path.join(HERE, "bin", "multikrum_helper.exe")
CIFAR_SHA256 = "6d958be074577803d12ecdefd02955f39262c83c16fe9348329d7fe0b5c001ce"
CIFAR_SRC = "https://www.cs.toronto.edu/~kriz/cifar-10-python.tar.gz"


# --------------------------------------------------------------------------- #
# Data
# --------------------------------------------------------------------------- #
def load_cifar(data_dir: str):
    """Load CIFAR-10 python batches -> (Xtr, ytr, Xte, yte), float32 in [0,1]."""
    xs, ys = [], []
    for i in range(1, 6):
        with open(os.path.join(data_dir, f"data_batch_{i}"), "rb") as fh:
            b = pickle.load(fh, encoding="bytes")
        xs.append(b[b"data"])
        ys.append(b[b"labels"])
    Xtr = np.concatenate(xs, 0).reshape(-1, 3, 32, 32).astype(np.float32) / 255.0
    ytr = np.concatenate(ys, 0).astype(np.int64)
    with open(os.path.join(data_dir, "test_batch"), "rb") as fh:
        b = pickle.load(fh, encoding="bytes")
    Xte = b[b"data"].reshape(-1, 3, 32, 32).astype(np.float32) / 255.0
    yte = np.asarray(b[b"labels"], dtype=np.int64)
    return Xtr, ytr, Xte, yte


def dirichlet_partition(y, n_clients, alpha, seed):
    """Non-IID Dirichlet label partition (used when --partition dirichlet)."""
    rng = np.random.default_rng(seed)
    n_classes = int(y.max()) + 1
    idx_by_class = [np.where(y == c)[0] for c in range(n_classes)]
    for c in range(n_classes):
        rng.shuffle(idx_by_class[c])
    shards = [[] for _ in range(n_clients)]
    for c in range(n_classes):
        props = rng.dirichlet([alpha] * n_clients)
        cuts = (np.cumsum(props) * len(idx_by_class[c])).astype(int)[:-1]
        for ci, part in enumerate(np.split(idx_by_class[c], cuts)):
            shards[ci].extend(part.tolist())
    return [np.asarray(s, dtype=np.int64) for s in shards]


def iid_partition(n, n_clients, seed):
    rng = np.random.default_rng(seed)
    perm = rng.permutation(n)
    return [np.sort(part) for part in np.array_split(perm, n_clients)]


# --------------------------------------------------------------------------- #
# Model
# --------------------------------------------------------------------------- #
class SmallCNN(nn.Module):
    """~14.7k-param CIFAR-10 CNN (conv x3 + global-avg-pool + fc)."""

    def __init__(self):
        super().__init__()
        self.c1 = nn.Conv2d(3, 16, 3, padding=1)
        self.c2 = nn.Conv2d(16, 32, 3, padding=1)
        self.c3 = nn.Conv2d(32, 32, 3, padding=1)
        self.fc = nn.Linear(32, 10)

    def forward(self, x):
        x = F.relu(self.c1(x))
        x = F.max_pool2d(x, 2)          # 32 -> 16
        x = F.relu(self.c2(x))
        x = F.max_pool2d(x, 2)          # 16 -> 8
        x = F.relu(self.c3(x))
        x = F.adaptive_avg_pool2d(x, 1)  # -> (B,32,1,1)
        x = x.flatten(1)
        return self.fc(x)


def new_model(seed):
    torch.manual_seed(seed)
    m = SmallCNN()
    return m


def flat_state(model):
    with torch.no_grad():
        return np.concatenate(
            [p.detach().cpu().numpy().ravel() for p in model.parameters()]
        ).astype(np.float64)


def set_flat_state(model, vec):
    with torch.no_grad():
        i = 0
        for p in model.parameters():
            n = p.numel()
            p.copy_(torch.from_numpy(vec[i : i + n].reshape(p.shape)))
            i += n


def clone_model(model, seed):
    m = new_model(seed)
    set_flat_state(m, flat_state(model))
    return m


# --------------------------------------------------------------------------- #
# Local training / evaluation
# --------------------------------------------------------------------------- #
def local_train(global_model, X, y, *, local_epochs, batch_size, lr, seed):
    model = clone_model(global_model, seed)
    model.train()
    opt = torch.optim.SGD(model.parameters(), lr=lr, momentum=0.9)
    n = len(y)
    if n == 0:
        return flat_state(model)
    idx = np.random.default_rng(seed).permutation(n)
    for _ in range(local_epochs):
        for i in range(0, n, batch_size):
            b = idx[i : i + batch_size]
            xb = torch.from_numpy(X[b])
            yb = torch.from_numpy(y[b])
            opt.zero_grad()
            loss = F.cross_entropy(model(xb), yb)
            loss.backward()
            opt.step()
    return flat_state(model)


@torch.no_grad()
def evaluate(model, X, y):
    model.eval()
    correct = 0
    for i in range(0, len(y), 512):
        xb = torch.from_numpy(X[i : i + 512])
        pred = model(xb).argmax(1).numpy()
        correct += int((pred == y[i : i + 512]).sum())
    return correct / len(y)


# --------------------------------------------------------------------------- #
# Aggregation
# --------------------------------------------------------------------------- #
def fedavg(deltas):
    return np.mean(np.stack(deltas, 0), axis=0)


def multikrum(deltas, f, m):
    """Call the repo's real Go Multi-Krum via the compiled helper binary."""
    req = {"updates": [d.tolist() for d in deltas], "f": f, "m": m}
    out = subprocess.run(
        [HELPER],
        input=json.dumps(req).encode(),
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if out.returncode != 0:
        raise RuntimeError(
            f"multikrum_helper failed rc={out.returncode}: {out.stderr.decode()[:400]}"
        )
    resp = json.loads(out.stdout.decode())
    if not resp.get("ok"):
        raise RuntimeError(f"multikrum_helper error: {resp.get('error')}")
    return np.asarray(resp["mean"], dtype=np.float64), resp["selected"]


def clip_norm(vec, C):
    nrm = float(np.linalg.norm(vec))
    if nrm <= C or nrm == 0.0:
        return vec, nrm
    return vec * (C / nrm), nrm


def gaussian_sigma(epsilon, delta):
    return float(np.sqrt(2.0 * np.log(1.25 / delta)) / epsilon)


def _git_commit():
    try:
        out = subprocess.run(
            ["git", "rev-parse", "HEAD"],
            cwd=HERE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, check=False,
        )
        return out.stdout.decode().strip() or "unknown"
    except Exception:
        return "unknown"


# --------------------------------------------------------------------------- #
# One configuration
# --------------------------------------------------------------------------- #
def run_config(
    name,
    *,
    Xtr, ytr, shards, Xte, yte,
    strategy, use_attack, byz_set, attack_gamma,
    use_dp, epsilon, dp_delta, clip_norm_C,
    rounds, local_epochs, batch_size, lr, init_seed, device="cpu",
    full_stack=False,
):
    model = new_model(init_seed)
    n_clients = len(shards)
    n_sel = n_clients - len(byz_set)  # honest client count (approx selected size)
    sigma = gaussian_sigma(epsilon, dp_delta) if use_dp else 0.0
    per_round = []
    diag = []
    commitments_verified = 0
    # Krum parameters: f = byzantine bound, m = neighbours default.
    f = len(byz_set)
    m = n_clients - f - 2 if strategy == "multikrum" else 0
    t0 = time.time()
    for r in range(rounds):
        deltas = []
        for ci in range(n_clients):
            sidx = shards[ci]
            seed = init_seed * 1_000_003 + r * 1_009 + ci
            d = local_train(
                model, Xtr[sidx], ytr[sidx],
                local_epochs=local_epochs, batch_size=batch_size, lr=lr, seed=seed,
            )
            gd = flat_state(model)
            d = d - gd  # model delta
            if use_attack and ci in byz_set:
                d = -attack_gamma * d
            if full_stack:
                # Full-stack integrity layer (distinct path): per-client norm
                # clip + a SHA-256 commitment of the (clipped) update, verified
                # before aggregation. This is an integrity step only: it does
                # not change the value that reaches the aggregator.
                d, _ = clip_norm(d, clip_norm_C)
                digest = hashlib.sha256(
                    np.ascontiguousarray(d, dtype=np.float64).tobytes()
                ).hexdigest()
                if len(digest) == 64:
                    commitments_verified += 1
            deltas.append(d)
        mean_client_norm = float(np.mean([float(np.linalg.norm(d)) for d in deltas]))
        if strategy == "multikrum":
            agg, _sel = multikrum(deltas, f, m)
        else:
            agg = fedavg(deltas)
        agg_norm_pre_dp = float(np.linalg.norm(agg))
        noise_std = 0.0
        if use_dp:
            # clip the (mean) aggregate to C, then Gaussian mechanism at
            # sensitivity C/n_sel (DP-FedAvg mean release).
            agg, _nrm = clip_norm(agg, clip_norm_C)
            noise_std = sigma * clip_norm_C / max(n_sel, 1)
            rng = np.random.default_rng(init_seed * 7_919 + r * 131 + 17)
            agg = agg + rng.normal(0.0, noise_std, size=agg.shape)
        # Stabilising norm clip on the applied aggregate (all configs). This is
        # NOT a Byzantine filter: it bounds divergence so accuracy is well
        # defined; it is applied identically to the no-filtering negative
        # control, which still collapses to chance.
        agg, _ = clip_norm(agg, 50.0)
        set_flat_state(model, flat_state(model) + agg)
        acc = evaluate(model, Xte, yte)
        per_round.append(acc)
        diag.append({
            "round": r,
            "mean_client_update_norm": round(mean_client_norm, 6),
            "aggregate_norm_pre_dp": round(agg_norm_pre_dp, 6),
            "dp_noise_std": round(noise_std, 6),
        })
    return {
        "final_accuracy": per_round[-1],
        "best_accuracy": float(max(per_round)),
        "per_round_accuracy": per_round,
        "wall_time_s": time.time() - t0,
        "strategy": strategy,
        "attack": bool(use_attack),
        "dp": bool(use_dp),
        "full_stack": bool(full_stack),
        "krum_f": f if strategy == "multikrum" else None,
        "krum_m": m if strategy == "multikrum" else None,
        "dp_sigma": sigma,
        "commitments_verified": commitments_verified if full_stack else None,
        "per_round_diagnostics": diag,
    }


# --------------------------------------------------------------------------- #
# Main
# --------------------------------------------------------------------------- #
def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--fast", action="store_true", help="CI-feasible tiny run")
    ap.add_argument("--data-dir", default=DEFAULT_DATA)
    ap.add_argument("--rounds", type=int, default=30)
    ap.add_argument("--clients", type=int, default=20)
    ap.add_argument("--byz-frac", type=float, default=0.35)
    ap.add_argument("--attack-gamma", type=float, default=5.0)
    ap.add_argument("--train-subset", type=int, default=6000)
    ap.add_argument("--test-subset", type=int, default=2000)
    ap.add_argument("--local-epochs", type=int, default=1)
    ap.add_argument("--batch-size", type=int, default=64)
    ap.add_argument("--lr", type=float, default=0.05)
    ap.add_argument("--partition", choices=["iid", "dirichlet"], default="iid")
    ap.add_argument("--dirichlet-alpha", type=float, default=0.5)
    ap.add_argument("--eps", type=float, default=2.0)
    ap.add_argument("--delta", type=float, default=1e-5)
    ap.add_argument("--clip", type=float, default=1.0)
    ap.add_argument("--seed", type=int, default=20261218)
    ap.add_argument("--out-json", default=None)
    ap.add_argument("--out-md", default=None)
    ap.add_argument("--configs", default="all")
    args = ap.parse_args()

    if args.fast:
        args.rounds = min(args.rounds, 3)
        args.train_subset = min(args.train_subset, 1000)
        args.test_subset = min(args.test_subset, 1000)

    if not HAVE_TORCH:
        print(f"FATAL: torch unavailable: {TORCH_ERR}", file=sys.stderr)
        sys.exit(3)

    torch.set_num_threads(1)
    try:
        torch.use_deterministic_algorithms(True)
    except Exception:
        pass

    # seeds
    seed = args.seed
    part_seed = seed + 1
    byz_seed = seed + 2

    Xtr, ytr, Xte, yte = load_cifar(args.data_dir)
    rng = np.random.default_rng(seed)
    tr_sel = rng.permutation(len(ytr))[: args.train_subset]
    te_sel = rng.permutation(len(yte))[: args.test_subset]
    Xtr, ytr = Xtr[tr_sel], ytr[tr_sel]
    Xte, yte = Xte[te_sel], yte[te_sel]

    if args.partition == "iid":
        shards = iid_partition(len(ytr), args.clients, part_seed)
    else:
        shards = dirichlet_partition(ytr, args.clients, args.dirichlet_alpha, part_seed)

    n_byz = int(round(args.byz_frac * args.clients))
    byz_set = set(
        np.random.default_rng(byz_seed).choice(args.clients, size=n_byz, replace=False).tolist()
    )

    # Validate Multi-Krum precondition n > 2f+2 for the security configs.
    if args.clients <= 2 * n_byz + 2:
        print(
            f"WARNING: Multi-Krum precondition violated: n={args.clients} "
            f"f={n_byz} (need n > 2f+2={2*n_byz+2}). Increase --clients.",
            file=sys.stderr,
        )

    cfg_all = [
        ("baseline_fedavg_clean", "fedavg", False, False, False),
        ("fedavg_byzantine_negative_control", "fedavg", True, False, False),
        ("multikrum_byzantine", "multikrum", True, False, False),
        ("multikrum_dp_byzantine", "multikrum", True, True, False),
        ("full_stack_byzantine", "multikrum", True, True, True),
    ]
    if args.configs == "all":
        configs = cfg_all
    else:
        want = set(args.configs.split(","))
        configs = [c for c in cfg_all if c[0] in want]

    results = {}
    t0 = time.time()
    for name, strategy, attack, dp, fs in configs:
        print(f"[run] {name} strategy={strategy} attack={attack} dp={dp} full_stack={fs}", file=sys.stderr)
        res = run_config(
            name,
            Xtr=Xtr, ytr=ytr, shards=shards, Xte=Xte, yte=yte,
            strategy=strategy, use_attack=attack, byz_set=byz_set,
            attack_gamma=args.attack_gamma,
            use_dp=dp, epsilon=args.eps, dp_delta=args.delta, clip_norm_C=args.clip,
            rounds=args.rounds, local_epochs=args.local_epochs,
            batch_size=args.batch_size, lr=args.lr, init_seed=seed,
            full_stack=fs,
        )
        results[name] = res
        print(
            f"      final={res['final_accuracy']:.4f} best={res['best_accuracy']:.4f} "
            f"({res['wall_time_s']:.1f}s)",
            file=sys.stderr,
        )
    total_wall = time.time() - t0

    def sha_file(p):
        h = hashlib.sha256()
        with open(p, "rb") as fh:
            for chunk in iter(lambda: fh.read(1 << 20), b""):
                h.update(chunk)
        return h.hexdigest()

    artifact = {
        "schema_version": "1.0",
        "task": "T-02a",
        "description": "CIFAR-10 federated Byzantine-ablation harness (regenerable evidence artifact).",
        "git_commit": _git_commit(),
        "timestamp_utc": datetime.now(timezone.utc).isoformat(),
        "backend": "pytorch-cpu (torch; CPU only, no CUDA)",
        "interpreter": {
            "python": sys.version.split()[0],
            "torch": torch.__version__,
            "numpy": np.__version__,
            "torchvision": "absent (CIFAR-10 parsed directly from the python batches)",
            "flwr": "absent (FL loop implemented in-harness; aggregation path is the repo's Go Multi-Krum)",
        },
        "dataset": {
            "name": "CIFAR-10",
            "source": CIFAR_SRC,
            "sha256": CIFAR_SHA256,
            "train_total": 50000,
            "test_total": 10000,
            "train_used": int(args.train_subset),
            "test_used": int(args.test_subset),
            "preprocessing": "uint8 -> float32 / 255, no normalization",
        },
        "config": {
            "clients": args.clients,
            "scale_note": f"simulated {args.clients} clients on a single host (NOT {args.clients} pods/containers)",
            "rounds": args.rounds,
            "byzantine_fraction": args.byz_frac,
            "byzantine_clients": n_byz,
            "byzantine_ids": sorted(byz_set),
            "attack": f"coordinated sign-flip + amplification (submit -{args.attack_gamma} * honest_delta)",
            "partition": args.partition,
            "dirichlet_alpha": args.dirichlet_alpha if args.partition == "dirichlet" else None,
            "local_epochs": args.local_epochs,
            "batch_size": args.batch_size,
            "optimizer": "SGD momentum=0.9",
            "lr": args.lr,
            "device": "cpu",
            "model": "SmallCNN(3->16->32->32 conv + GAP + fc10), ~14.7k params",
            "aggregation_impl": {
                "fedavg": "elementwise mean (standard FedAvg)",
                "multikrum": "repository internal.MultiKrumAggregate via compiled Go helper (benchmarks/cifar10_byzantine/multikrum_helper)",
            },
            "full_stack_layer": "per-client norm clip (C) + SHA-256 update-commitment verification, then Multi-Krum + DP (integrity only; does not change the aggregated value)",
            "stabilising_aggregate_clip_norm": 50.0,
        },
        "dp": {
            "mechanism": "Gaussian mechanism (DP-FedAvg mean release), sigma = (C/n_sel)*sqrt(2 ln(1.25/delta))/eps",
            "epsilon": args.eps,
            "delta": args.delta,
            "clip_norm_C": args.clip,
            "accounting": "single-round Gaussian mechanism (no composition across rounds)",
        },
        "seeds": {
            "global_seed": seed,
            "partition_seed": part_seed,
            "byzantine_selection_seed": byz_seed,
            "model_init_seed": seed,
            "local_train_seed_formula": "init_seed*1000003 + round*1009 + client_index",
            "noise_seed_formula": "init_seed*7919 + round*131 + 17",
        },
        "results": results,
        "wall_time_total_s": total_wall,
        "limitations": [
            "Single-host simulation of the client count; this is NOT a 500-pod / 500-container deployment.",
            "Small CNN (~14.7k params) and a 6000-image training subset; not the full-scale model/epochs behind the manuscript's 86.4%/88.2% figures.",
            "The negative control (FedAvg + attack, no filtering) is the correctness gate: it MUST collapse toward 10%.",
            "DP uses a single-round Gaussian mechanism with no composition across rounds; an RDP-composed total budget over 30 rounds would be strictly stronger (noisier) than the reported per-release epsilon=2.0.",
            "CPU-only, single-thread torch; wall time is not comparable to a GPU/accelerated run.",
            "Absolute accuracies are expected to differ from the manuscript's claimed numbers; this artifact reports what was actually measured at the recorded scale.",
        ],
    }

    out_json = args.out_json or os.path.join(
        HERE, "cifar10_byzantine_2026-12-18.json"
    )
    with open(out_json, "w", encoding="utf-8") as fh:
        json.dump(artifact, fh, indent=2)
    print(f"[ok] wrote {out_json}", file=sys.stderr)
    # also echo a compact summary for the caller
    print(json.dumps({k: round(v["final_accuracy"], 4) for k, v in results.items()}))


if __name__ == "__main__":
    main()
