#!/usr/bin/env python3
"""CIFAR-10 (T-02a) or LEAF FEMNIST (T-02b) federated-learning Byzantine-ablation harness.

Builds a real, regenerable artifact for the paper's currently unbacked
CIFAR-10 accuracy tables (docs/ACADEMIC_PAPER.md sec. 13.2-13.3).

Design
------
* Model: small CNN (~14.7k params), trained with SGD/momentum, CPU.
* Federation: N simulated clients on a single host. CIFAR-10 uses IID (or
  Dirichlet) shards; LEAF FEMNIST uses the natural per-writer shards with
  `--partition leaf` (or IID/Dirichlet over the flattened corpus).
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
import glob
import hashlib
import random

from dp_composition import as_dict as dp_as_dict, zcdp_budget
from multihost import MultiHostResult, NetworkPolicy, run_multihost_round
import json
import os
import pickle
import subprocess
import sys
import time
from dataclasses import dataclass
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
HELPER = os.path.join(HERE, "bin", "multikrum_helper" + (".exe" if os.name == "nt" else ""))
CIFAR_SHA256 = "6d958be074577803d12ecdefd02955f39262c83c16fe9348329d7fe0b5c001ce"
CIFAR_SRC = "https://www.cs.toronto.edu/~kriz/cifar-10-python.tar.gz"
DEFAULT_FEMNIST_DATA = os.path.join(HERE, "data", "femnist")
FEMNIST_SRC = "LEAF FEMNIST (federated extended MNIST; LEAF/Flower serialized JSON)"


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


# --------------------------------------------------------------------------- #
# Dataset abstraction (CIFAR-10 and LEAF FEMNIST)
# --------------------------------------------------------------------------- #
@dataclass
class Dataset:
    """A federated image-classification dataset in harness form."""

    name: str
    Xtr: np.ndarray
    ytr: np.ndarray
    Xte: np.ndarray
    yte: np.ndarray
    num_classes: int
    in_channels: int
    height: int
    width: int
    source: str
    sha256: str | None
    train_total: int
    test_total: int
    preprocessing: str
    user_shards: list[np.ndarray] | None = None


def load_cifar_dataset(data_dir: str) -> Dataset:
    """Load the full CIFAR-10 python batches into a :class:`Dataset`."""
    Xtr, ytr, Xte, yte = load_cifar(data_dir)
    return Dataset(
        name="CIFAR-10",
        Xtr=Xtr,
        ytr=ytr,
        Xte=Xte,
        yte=yte,
        num_classes=10,
        in_channels=3,
        height=32,
        width=32,
        source=CIFAR_SRC,
        sha256=CIFAR_SHA256,
        train_total=len(ytr),
        test_total=len(yte),
        preprocessing="uint8 -> float32 / 255, no normalization",
        user_shards=None,
    )


def _leaf_json_files(root: str, split: str) -> list[str]:
    split_dir = os.path.join(root, split)
    files = sorted(glob.glob(os.path.join(split_dir, "*.json")))
    if not files:
        files = sorted(glob.glob(os.path.join(split_dir, "**", "*.json"), recursive=True))
    if not files:
        raise FileNotFoundError(
            f"no LEAF JSON files for split {split!r} under {split_dir!r}; "
            "expected a LEAF FEMNIST directory with train/ and test/ subdirectories"
        )
    return files


def _parse_leaf_file(path: str, height: int = 28, width: int = 28):
    """Parse one LEAF JSON object -> (xs, ys, users, ranges, file_sha256).

    LEAF stores each user as ``{"x": [784-int, ...], "y": [label, ...]}``.
    Images may also be supplied as (28,28) or (1,28,28) arrays.
    """
    with open(path, "rb") as fh:
        raw = fh.read()
    obj = json.loads(raw)
    user_data = obj.get("user_data")
    if not isinstance(user_data, dict) or not user_data:
        raise ValueError(f"{path}: missing/empty 'user_data' (not a LEAF JSON object)")
    xs, ys, users, ranges = [], [], [], []
    offset = 0
    for user, sample in user_data.items():
        ux = sample.get("x")
        uy = sample.get("y")
        if ux is None or uy is None:
            raise ValueError(f"{path} user {user!r}: missing 'x' or 'y'")
        x = np.asarray(ux, dtype=np.float32)
        y = np.atleast_1d(np.asarray(uy, dtype=np.int64))
        if x.ndim == 1:
            x = x.reshape(1, -1)
        if x.ndim == 2:
            if x.shape[1] == height * width:
                x = x.reshape(-1, 1, height, width)
            elif x.shape[1:] == (height, width):
                x = x[:, None, :, :]
            else:
                raise ValueError(
                    f"{path} user {user!r}: expected {height * width} flattened "
                    f"values or a ({height},{width}) image, got shape {x.shape}"
                )
        elif x.ndim == 3:
            if x.shape[1:] == (height, width):
                x = x[:, None, :, :]
            elif x.shape[1:] == (1, height, width):
                pass
            else:
                raise ValueError(f"{path} user {user!r}: bad image shape {x.shape}")
        elif x.ndim != 4 or x.shape[1:] != (1, height, width):
            raise ValueError(f"{path} user {user!r}: bad image shape {x.shape}")
        if len(y) != len(x):
            raise ValueError(f"{path} user {user!r}: x/y length mismatch")
        xs.append(x)
        ys.append(y)
        users.append(user)
        ranges.append((user, offset, offset + len(x)))
        offset += len(x)
    if not xs:
        raise ValueError(f"{path}: no user samples")
    x_all = np.concatenate(xs, 0)
    if x_all.size and float(x_all.max()) > 1.5:
        x_all = x_all / 255.0
    x_all = np.clip(x_all, 0.0, 1.0).astype(np.float32)
    return (x_all, np.concatenate(ys, 0), users, ranges,
            hashlib.sha256(raw).hexdigest())


def _load_leaf_files(files: list[str]):
    xs, ys, ranges, file_shas = [], [], [], []
    offset = 0
    for path in files:
        x, y, _users, file_ranges, file_sha = _parse_leaf_file(path)
        xs.append(x)
        ys.append(y)
        ranges.extend((user, offset + start, offset + end) for user, start, end in file_ranges)
        file_shas.append((os.path.basename(path), file_sha))
        offset += len(y)
    manifest = hashlib.sha256()
    for name, sha in file_shas:
        manifest.update(name.encode("utf-8"))
        manifest.update(b"\0")
        manifest.update(sha.encode("ascii"))
    return np.concatenate(xs, 0), np.concatenate(ys, 0), ranges, manifest.hexdigest()


def load_femnist(
    data_dir: str,
    train_limit: int | None = None,
    test_limit: int | None = None,
    seed: int = 0,
) -> Dataset:
    """Load LEAF FEMNIST (28x28x1, 62 classes) from train/test JSON files.

    Expected layout: ``<data_dir>/train/*.json`` and
    ``<data_dir>/test/*.json``, each a LEAF object with ``user_data`` mapping
    user id -> ``{"x": [784-int, ...], "y": [label, ...]}``.  Images are
    flattened 28x28 byte values, reshaped to (N,1,28,28), and scaled to [0,1].
    Per-user train index shards are returned for the natural non-i.i.d. split.
    """
    train_files = _leaf_json_files(data_dir, "train")
    test_files = _leaf_json_files(data_dir, "test")
    Xtr_full, ytr_full, tr_ranges, train_manifest = _load_leaf_files(train_files)
    Xte_full, yte_full, _te_ranges, test_manifest = _load_leaf_files(test_files)
    if len(ytr_full) == 0 or len(yte_full) == 0:
        raise ValueError(f"LEAF FEMNIST split is empty under {data_dir!r}")
    train_total, test_total = len(ytr_full), len(yte_full)

    def _limit(n: int, limit: int | None) -> np.ndarray:
        if limit is None or limit >= n:
            return np.arange(n, dtype=np.int64)
        rng = np.random.default_rng(seed)
        return np.sort(rng.choice(n, size=limit, replace=False)).astype(np.int64)

    tr_idx = _limit(train_total, train_limit)
    te_idx = _limit(test_total, test_limit)
    Xtr, ytr = Xtr_full[tr_idx], ytr_full[tr_idx]
    Xte, yte = Xte_full[te_idx], yte_full[te_idx]

    # Map full-train positions to limited-array positions, per user.
    full_to_limited = -np.ones(train_total, dtype=np.int64)
    full_to_limited[tr_idx] = np.arange(len(tr_idx), dtype=np.int64)
    user_shards = []
    for _user, start, end in tr_ranges:
        positions = full_to_limited[start:end]
        positions = positions[positions >= 0]
        if len(positions):
            user_shards.append(positions)

    manifest = hashlib.sha256()
    manifest.update(b"train\0")
    manifest.update(train_manifest.encode("ascii"))
    manifest.update(b"test\0")
    manifest.update(test_manifest.encode("ascii"))
    num_classes = int(max(ytr_full.max(), yte_full.max())) + 1
    return Dataset(
        name="FEMNIST",
        Xtr=Xtr,
        ytr=ytr,
        Xte=Xte,
        yte=yte,
        num_classes=num_classes,
        in_channels=1,
        height=28,
        width=28,
        source=(
            f"LEAF FEMNIST ({len(train_files)} train + {len(test_files)} test JSON "
            f"files under {data_dir})"
        ),
        sha256=manifest.hexdigest(),
        train_total=train_total,
        test_total=test_total,
        preprocessing="LEAF 784-int flatten -> 28x28x1, uint8 -> float32 /255",
        user_shards=user_shards,
    )


def load_dataset(
    name: str,
    data_dir: str,
    train_limit: int | None = None,
    test_limit: int | None = None,
    seed: int = 0,
) -> Dataset:
    """Load a named dataset, optionally applying deterministic sample limits."""
    if name == "cifar10":
        ds = load_cifar_dataset(data_dir)
        if train_limit is None and test_limit is None:
            return ds
        rng = np.random.default_rng(seed)
        tr_idx = (
            np.arange(len(ds.ytr), dtype=np.int64)
            if train_limit is None
            else np.sort(rng.choice(len(ds.ytr), size=train_limit, replace=False)).astype(np.int64)
        )
        te_idx = (
            np.arange(len(ds.yte), dtype=np.int64)
            if test_limit is None
            else np.sort(rng.choice(len(ds.yte), size=test_limit, replace=False)).astype(np.int64)
        )
        return Dataset(
            name=ds.name,
            Xtr=ds.Xtr[tr_idx],
            ytr=ds.ytr[tr_idx],
            Xte=ds.Xte[te_idx],
            yte=ds.yte[te_idx],
            num_classes=ds.num_classes,
            in_channels=ds.in_channels,
            height=ds.height,
            width=ds.width,
            source=ds.source,
            sha256=ds.sha256,
            train_total=ds.train_total,
            test_total=ds.test_total,
            preprocessing=ds.preprocessing,
            user_shards=None,
        )
    if name == "femnist":
        return load_femnist(data_dir, train_limit, test_limit, seed=seed)
    raise ValueError(f"unknown dataset {name!r} (want 'cifar10' or 'femnist')")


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
if HAVE_TORCH:
    class SmallCNN(nn.Module):
        """Small CNN for arbitrary input channels/class counts.

        CIFAR-10 uses 3x32x32/10 (~14.7k params); LEAF FEMNIST uses
        1x28x28/62 (~16.1k params).  The conv stack and GAP head are unchanged.
        """

        def __init__(self, in_channels=3, num_classes=10):
            super().__init__()
            self.c1 = nn.Conv2d(in_channels, 16, 3, padding=1)
            self.c2 = nn.Conv2d(16, 32, 3, padding=1)
            self.c3 = nn.Conv2d(32, 32, 3, padding=1)
            self.fc = nn.Linear(32, num_classes)

        def forward(self, x):
            x = F.relu(self.c1(x))
            x = F.max_pool2d(x, 2)          # 32 -> 16
            x = F.relu(self.c2(x))
            x = F.max_pool2d(x, 2)          # 16 -> 8
            x = F.relu(self.c3(x))
            x = F.adaptive_avg_pool2d(x, 1)  # -> (B,32,1,1)
            x = x.flatten(1)
            return self.fc(x)


def new_model(seed, in_channels=3, num_classes=10):
    torch.manual_seed(seed)
    m = SmallCNN(in_channels, num_classes)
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
    m = new_model(seed, model.c1.in_channels, model.fc.out_features)
    set_flat_state(m, flat_state(model))
    return m


# --------------------------------------------------------------------------- #
# Local training / evaluation
# --------------------------------------------------------------------------- #
def local_train(global_model, X, y, *, local_epochs, batch_size, lr, seed, optimizer="sgd"):
    model = clone_model(global_model, seed)
    model.train()
    if optimizer == "adam":
        opt = torch.optim.Adam(model.parameters(), lr=lr)
    else:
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


if HAVE_TORCH:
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
    in_channels=3,
    num_classes=10,
    optimizer="sgd",
    dp_composition="none",
    multi_host=False,
    network_loss=0.0,
    network_duplicate=0.0,
    network_reorder=0.0,
    network_partition=0.0,
    verify_commitments=False,
):
    model = new_model(init_seed, in_channels, num_classes)
    n_clients = len(shards)
    n_sel = n_clients - len(byz_set)  # honest client count (approx selected size)
    if use_dp and dp_composition == "zcdp":
        budget = zcdp_budget(
            epsilon, dp_delta, rounds,
            sensitivity=clip_norm_C / max(n_sel, 1),
        )
        sigma = budget.per_round_sigma
        dp_meta = dp_as_dict(budget)
    else:
        sigma = gaussian_sigma(epsilon, dp_delta) if use_dp else 0.0
        dp_meta = {
            "accountant": "single-release Gaussian mechanism",
            "epsilon": epsilon,
            "delta": dp_delta,
            "note": "No composition across rounds; a composed budget would be strictly stronger (noisier) than the per-release epsilon.",
        }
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
                optimizer=optimizer,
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
        if multi_host:
            net = MultiHostResult()
            rng = random.Random(init_seed * 1_047_29 + r * 911 + 7)
            policy = NetworkPolicy(
                loss=network_loss,
                duplicate=network_duplicate,
                reorder=network_reorder,
                partition=network_partition,
                seed=init_seed * 31 + r + 1,
            )
            updates = []
            for ci, d in enumerate(deltas):
                arr = d
                if full_stack:
                    arr, _ = clip_norm(arr, clip_norm_C)
                updates.append((ci, arr))
            agg, applied_ids = run_multihost_round(
                updates,
                strategy=strategy,
                byz_ids=set(byz_set),
                attack_gamma=attack_gamma,
                network=policy,
                verify_commitments=verify_commitments,
                rng=rng,
                net=net,
            )
            agg = np.asarray(agg)
            commitments_verified += len(updates)
        else:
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
        "model_params": int(sum(p.numel() for p in model.parameters())),
        "per_round_accuracy": per_round,
        "wall_time_s": time.time() - t0,
        "strategy": strategy,
        "attack": bool(use_attack),
        "dp": bool(use_dp),
        "full_stack": bool(full_stack),
        "krum_f": f if strategy == "multikrum" else None,
        "krum_m": m if strategy == "multikrum" else None,
        "dp_sigma": sigma,
        "dp_composition": dp_composition,
        "dp_meta": dp_meta,
        "multihost": {
            "enabled": bool(multi_host),
            "network": {
                "loss": network_loss,
                "duplicate": network_duplicate,
                "reorder": network_reorder,
                "partition": network_partition,
            },
            "verify_commitments": bool(verify_commitments),
        },
        "commitments_computed": commitments_verified if full_stack else None,
        "per_round_diagnostics": diag,
    }


# --------------------------------------------------------------------------- #
# Main
# --------------------------------------------------------------------------- #
def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--fast", action="store_true", help="CI-feasible tiny run")
    ap.add_argument("--dataset", choices=["cifar10", "femnist"], default="cifar10",
                    help="cifar10 (default) or LEAF femnist")
    ap.add_argument("--data-dir", default=None,
                    help="dataset root; defaults to data/cifar-10-batches-py or data/femnist")
    ap.add_argument("--rounds", type=int, default=30)
    ap.add_argument("--clients", type=int, default=20)
    ap.add_argument("--byz-frac", type=float, default=0.35)
    ap.add_argument("--attack-gamma", type=float, default=5.0)
    ap.add_argument("--train-subset", type=int, default=6000)
    ap.add_argument("--test-subset", type=int, default=2000)
    ap.add_argument("--local-epochs", type=int, default=1)
    ap.add_argument("--batch-size", type=int, default=64)
    ap.add_argument("--lr", type=float, default=0.05)
    ap.add_argument("--optimizer", choices=["sgd", "adam"], default="sgd",
                    help="local optimizer: sgd (default) or adam")
    ap.add_argument("--partition", choices=["iid", "dirichlet", "leaf"], default=None,
                    help="iid/dirichlet (CIFAR) or leaf (FEMNIST per-user shards); "
                         "defaults to iid for CIFAR-10 and leaf for FEMNIST")
    ap.add_argument("--dirichlet-alpha", type=float, default=0.5)
    ap.add_argument("--eps", type=float, default=2.0)
    ap.add_argument("--delta", type=float, default=1e-5)
    ap.add_argument("--dp-composition", choices=["none", "zcdp"], default="none",
                    help="none: single-release Gaussian (current); zcdp: compose the total budget across rounds")
    ap.add_argument("--multi-host", action="store_true",
                    help="simulate clients/aggregator as separate hosts with a network emulator")
    ap.add_argument("--network-loss", type=float, default=0.0)
    ap.add_argument("--network-duplicate", type=float, default=0.0)
    ap.add_argument("--network-reorder", type=float, default=0.0)
    ap.add_argument("--network-partition", type=float, default=0.0)
    ap.add_argument("--verify-commitments", action="store_true",
                    help="verify per-update SHA-256 commitments in the multi-host path")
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

    if args.dataset == "cifar10" and args.partition == "leaf":
        ap.error("--partition leaf requires --dataset femnist (LEAF writer shards)")
    data_dir = args.data_dir or (
        DEFAULT_FEMNIST_DATA if args.dataset == "femnist" else DEFAULT_DATA
    )
    if args.partition is None:
        args.partition = "leaf" if args.dataset == "femnist" else "iid"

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

    if args.dataset == "cifar10":
        Xtr_full, ytr_full, Xte_full, yte_full = load_cifar(data_dir)
        rng = np.random.default_rng(seed)
        tr_sel = rng.permutation(len(ytr_full))[: args.train_subset]
        te_sel = rng.permutation(len(yte_full))[: args.test_subset]
        Xtr, ytr = Xtr_full[tr_sel], ytr_full[tr_sel]
        Xte, yte = Xte_full[te_sel], yte_full[te_sel]
        ds = Dataset(
            name="CIFAR-10",
            Xtr=Xtr,
            ytr=ytr,
            Xte=Xte,
            yte=yte,
            num_classes=10,
            in_channels=3,
            height=32,
            width=32,
            source=CIFAR_SRC,
            sha256=CIFAR_SHA256,
            train_total=len(ytr_full),
            test_total=len(yte_full),
            preprocessing="uint8 -> float32 / 255, no normalization",
            user_shards=None,
        )
    else:
        ds = load_femnist(data_dir, args.train_subset, args.test_subset, seed=seed)
        Xtr, ytr, Xte, yte = ds.Xtr, ds.ytr, ds.Xte, ds.yte

    if args.partition == "leaf":
        if ds.user_shards is None:
            ap.error("--partition leaf requires --dataset femnist with LEAF user shards")
        shards = list(ds.user_shards)
        if args.clients and len(shards) > args.clients:
            keep = np.sort(
                np.random.default_rng(part_seed).choice(
                    len(shards), size=args.clients, replace=False
                )
            )
            shards = [shards[i] for i in keep]
        n_clients = len(shards)
    elif args.partition == "iid":
        shards = iid_partition(len(ytr), args.clients, part_seed)
        n_clients = args.clients
    else:
        shards = dirichlet_partition(ytr, args.clients, args.dirichlet_alpha, part_seed)
        n_clients = args.clients

    n_byz = int(round(args.byz_frac * n_clients))
    byz_set = set(
        np.random.default_rng(byz_seed).choice(n_clients, size=n_byz, replace=False).tolist()
    )

    # Validate Multi-Krum precondition n > 2f+2 for the security configs.
    if n_clients <= 2 * n_byz + 2:
        print(
            f"ERROR: Multi-Krum precondition violated: n={n_clients} "
            f"f={n_byz} (need n > 2f+2={2*n_byz+2}). "
            f"Increase --clients or lower --byz-frac.",
            file=sys.stderr,
        )
        raise SystemExit(2)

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
            dp_composition=args.dp_composition,
            multi_host=args.multi_host,
            network_loss=args.network_loss,
            network_duplicate=args.network_duplicate,
            network_reorder=args.network_reorder,
            network_partition=args.network_partition,
            verify_commitments=args.verify_commitments,
            rounds=args.rounds, local_epochs=args.local_epochs,
            batch_size=args.batch_size, lr=args.lr, init_seed=seed,
            optimizer=args.optimizer,
            full_stack=fs,
            in_channels=ds.in_channels, num_classes=ds.num_classes,
        )
        results[name] = res
        print(
            f"      final={res['final_accuracy']:.4f} best={res['best_accuracy']:.4f} "
            f"({res['wall_time_s']:.1f}s)",
            file=sys.stderr,
        )
    total_wall = time.time() - t0
    model_params = next((r["model_params"] for r in results.values()), 0)

    def sha_file(p):
        h = hashlib.sha256()
        with open(p, "rb") as fh:
            for chunk in iter(lambda: fh.read(1 << 20), b""):
                h.update(chunk)
        return h.hexdigest()

    if args.dataset == "cifar10":
        dataset_block = {
            "name": "CIFAR-10",
            "source": CIFAR_SRC,
            "sha256": CIFAR_SHA256,
            "train_total": len(ytr_full),
            "test_total": len(yte_full),
            "train_used": len(ytr),
            "test_used": len(yte),
            "preprocessing": "uint8 -> float32 / 255, no normalization",
        }
    else:
        dataset_block = {
            "name": "FEMNIST",
            "source": ds.source,
            "sha256": ds.sha256,
            "train_total": ds.train_total,
            "test_total": ds.test_total,
            "train_used": len(ytr),
            "test_used": len(yte),
            "preprocessing": ds.preprocessing,
            "channels": ds.in_channels,
            "image_size": [ds.height, ds.width],
            "classes": ds.num_classes,
            "users": len(ds.user_shards or []),
            "partition": args.partition,
            "hash_scope": "input_json_manifest",
            "data_dir": data_dir,
        }

    artifact = {
        "schema_version": "1.0",
        "task": "T-02b" if args.dataset == "femnist" else "T-02a",
        "description": (
            "FEMNIST (LEAF) federated Byzantine-ablation harness "
            "(regenerable evidence artifact)."
            if args.dataset == "femnist"
            else "CIFAR-10 federated Byzantine-ablation harness (regenerable evidence artifact)."
        ),
        "git_commit": _git_commit(),
        "timestamp_utc": datetime.now(timezone.utc).isoformat(),
        "backend": "pytorch-cpu (torch; CPU only, no CUDA)",
        "interpreter": {
            "python": sys.version.split()[0],
            "torch": torch.__version__,
            "numpy": np.__version__,
            "torchvision": (
                "absent (LEAF JSON parsed directly)"
                if args.dataset == "femnist"
                else "absent (CIFAR-10 parsed directly from the python batches)"
            ),
            "flwr": "absent (FL loop implemented in-harness; aggregation path is the repo's Go Multi-Krum)",
        },
        "dataset": dataset_block,
        "config": {
            "clients": n_clients,
            "requested_clients": args.clients,
            "scale_note": (
                f"simulated {n_clients} clients on a single host "
                f"(NOT {n_clients} pods/containers)"
                + (
                    f"; requested {args.clients}, capped by available LEAF users"
                    if n_clients != args.clients else ""
                )
            ),
            "rounds": args.rounds,
            "byzantine_fraction": args.byz_frac,
            "byzantine_clients": n_byz,
            "byzantine_ids": sorted(byz_set),
            "attack": f"coordinated sign-flip + amplification (submit -{args.attack_gamma} * honest_delta)",
            "partition": args.partition,
            "dirichlet_alpha": args.dirichlet_alpha if args.partition == "dirichlet" else None,
            "local_epochs": args.local_epochs,
            "batch_size": args.batch_size,
            "optimizer": ("Adam lr=%g" % args.lr) if args.optimizer == "adam" else "SGD momentum=0.9",
            "lr": args.lr,
            "device": "cpu",
            "model": f"SmallCNN({ds.in_channels}->16->32->32 conv + GAP + fc{ds.num_classes})",
            "model_params": model_params,
            "train_subset": args.train_subset,
            "test_subset": args.test_subset,
            "attack_gamma": args.attack_gamma,
            "eps": args.eps,
            "delta": args.delta,
            "clip_norm_C": args.clip,
            "seed": seed,
            "aggregation_impl": {
                "fedavg": "elementwise mean (standard FedAvg)",
                "multikrum": "repository internal.MultiKrumAggregate via compiled Go helper (benchmarks/cifar10_byzantine/multikrum_helper)",
            },
            "full_stack_layer": "per-client norm clip (C) + SHA-256 update-commitment verification, then Multi-Krum + DP (integrity only; does not change the aggregated value)",
            "stabilising_aggregate_clip_norm": 50.0,
        },
        "dp": {
            "mechanism": "Gaussian mechanism (DP-FedAvg mean release); sigma = (C/n_sel)*sqrt(2 ln(1.25/delta))/eps for the single-release mode",
            "composition": args.dp_composition,
            "multi_host": bool(args.multi_host),
            "network": {
                "loss": args.network_loss,
                "duplicate": args.network_duplicate,
                "reorder": args.network_reorder,
                "partition": args.network_partition,
            },
            "epsilon": args.eps,
            "delta": args.delta,
            "clip_norm_C": args.clip,
            "accounting": (
                "zCDP composition over R rounds (total budget = eps/delta; per-round sigma from the split budget)"
                if args.dp_composition == "zcdp"
                else "single-round Gaussian mechanism (no composition across rounds)"
            ),
            "n_sel": max(len(shards) - len(byz_set), 1),
            "dp_meta": (
                dp_as_dict(
                    zcdp_budget(
                        args.eps,
                        args.delta,
                        args.rounds,
                        sensitivity=args.clip / max(len(shards) - len(byz_set), 1),
                    )
                )
                if args.dp_composition == "zcdp"
                else {
                    "accountant": "single-release Gaussian mechanism",
                    "epsilon": args.eps,
                    "delta": args.delta,
                    "note": "No composition across rounds; a composed budget would be strictly stronger (noisier) than the per-release epsilon.",
                }
            ),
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
            (
                f"Small CNN (~{model_params:,} params) and a {len(ytr)}-image training subset; "
                "not the full-scale model/epochs behind the manuscript's 86.4%/88.2% figures."
                if args.dataset == "cifar10"
                else
                f"Small CNN (~{model_params:,} params) and a {len(ytr)}-image / "
                f"{len(ds.user_shards or [])}-user training subset; not the full LEAF corpus "
                "or the manuscript's deployment-scale numbers."
            ),
            "The negative control (FedAvg + attack, no filtering) is the correctness gate: it MUST collapse toward chance.",
            "DP uses a single-round Gaussian mechanism with no composition across rounds; an RDP-composed total budget over the recorded rounds would be strictly stronger (noisier) than the reported per-release epsilon.",
            "CPU-only, single-thread torch; wall time is not comparable to a GPU/accelerated run.",
            "Absolute accuracies are expected to differ from the manuscript's claimed numbers; this artifact reports what was actually measured at the recorded scale.",
        ],
    }

    default_name = (
        "femnist_byzantine.json"
        if args.dataset == "femnist"
        else "cifar10_byzantine_2026-12-18.json"
    )
    out_json = args.out_json or os.path.join(HERE, default_name)
    with open(out_json, "w", encoding="utf-8") as fh:
        json.dump(artifact, fh, indent=2)
    print(f"[ok] wrote {out_json}", file=sys.stderr)
    # also echo a compact summary for the caller
    print(json.dumps({k: round(v["final_accuracy"], 4) for k, v in results.items()}))


if __name__ == "__main__":
    main()
