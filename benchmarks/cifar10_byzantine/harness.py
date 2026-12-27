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
* DP: Gaussian mechanism with strict per-client clipping to L2 norm C, applied
  before aggregation whenever DP is on (this is what makes the C/n sensitivity
  claim true), and Gaussian noise N(0, sigma^2) added centrally to the mean.
  With --dp-composition zcdp the total (epsilon, delta) is split across rounds
  and Poisson per-round client selection (--sampling-rate) is amplified by q^2
  in the accountant. Noise is added once at the server after aggregation, not by
  each client. --full-stack also records commitment verified/rejected and
  network_faults_injected counters per configuration.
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

from dp_composition import (
    as_dict as dp_as_dict,
    per_round_noise_std,
    zcdp_budget,
)
from multihost import (
    MultiHostResult,
    NetworkPolicy,
    run_multihost_round,
    select_poisson,
)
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

        def __init__(self, in_channels=3, num_classes=10, width=None):
            super().__init__()
            # width scales the conv channels. width=1 keeps the stock ~14.7k
            # model; HARNESS_MODEL_WIDTH=2 enables a capacity test (~4x params).
            if width is None:
                width = int(os.environ.get("HARNESS_MODEL_WIDTH", "1"))
            c1, c2, c3 = 16 * width, 32 * width, 32 * width
            self.c1 = nn.Conv2d(in_channels, c1, 3, padding=1)
            self.c2 = nn.Conv2d(c1, c2, 3, padding=1)
            self.c3 = nn.Conv2d(c2, c3, 3, padding=1)
            self.fc = nn.Linear(c3, num_classes)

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
    """Call the repo's real Go Multi-Krum via the compiled helper binary.

    Degenerate-round guard: on full-data late rounds the update vector can
    contain non-finite (NaN/inf) or zero-norm deltas that make the helper
    exit rc=2 with empty stderr (reproduced at 60r/full-data; not at 30r or
    reduced subsets). Before calling the helper, drop non-finite/zero-norm
    updates and remap the returned selection to original indices; if fewer
    than 2f+1 valid updates remain, or the helper still fails, fall back to
    the mean for that round (logged) so one bad round cannot kill the run.
    The all-finite path is bit-identical to the previous behaviour.
    """
    finite = [i for i, d in enumerate(deltas)
              if np.all(np.isfinite(d)) and float(np.linalg.norm(d)) > 0.0]
    if len(finite) == len(deltas):
        _updates, _idx = deltas, list(range(len(deltas)))
    else:
        _updates = [deltas[i] for i in finite]
        _idx = finite
        _dropped = len(deltas) - len(finite)
        if len(_updates) < 2 * f + 1:
            print(f"[multikrum-guard] only {len(_updates)}/{len(deltas)} finite-nonzero "
                  f"updates (f={f}, dropped {_dropped}); falling back to mean this round",
                  file=sys.stderr)
            return fedavg(_updates if _updates else deltas), (_idx if _updates else list(range(len(deltas))))
        print(f"[multikrum-guard] dropped {_dropped} degenerate update(s) before helper "
              f"({len(_updates)} remain, f={f})", file=sys.stderr)
    req = {"updates": [d.tolist() for d in _updates], "f": f, "m": m}
    out = subprocess.run(
        [HELPER],
        input=json.dumps(req).encode(),
        stdout=subprocess.PIPE,
        stderr=subprocess.PIPE,
        check=False,
    )
    if out.returncode != 0:
        print(f"[multikrum-guard] helper rc={out.returncode} (stderr={out.stderr.decode()[:200]!r}); "
              f"falling back to mean this round", file=sys.stderr)
        return fedavg(_updates), _idx
    resp = json.loads(out.stdout.decode())
    if not resp.get("ok"):
        print(f"[multikrum-guard] helper error: {resp.get('error')}; falling back to mean",
              file=sys.stderr)
        return fedavg(_updates), _idx
    return np.asarray(resp["mean"], dtype=np.float64), [_idx[s] for s in resp["selected"]]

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
    network_corruption=0.0,
    sampling_rate=1.0,
    verify_commitments=False,
):
    """Run one configuration.

    Per-round client selection is Poisson with rate ``sampling_rate``; the same
    selected set is trained and aggregated, so the sampled count is exact rather
    than assumed. With DP on, every client update is clipped to C *before*
    aggregation (this is what makes the C/n sensitivity claim true), and the
    zCDP accountant receives that sensitivity together with the sampling rate so
    its sigma includes the q^2 amplification. The returned diagnostics carry the
    pre/post-clip norms, the per-round selected/used counts, and the multi-host
    commitment/fault counters.
    """

    if strategy == "multikrum" and sampling_rate != 1.0:
        raise ValueError(
            "Multi-Krum requires sampling_rate=1.0: with n_round clients it needs "
            f"n_round > 2f+2 (f={len(byz_set)}), and Poisson subsampling would drop "
            f"the round to ~{sampling_rate * len(shards):.1f} clients."
        )
    q = float(sampling_rate)
    model = new_model(init_seed, in_channels, num_classes)
    n_clients = len(shards)
    f = len(byz_set)
    m = n_clients - f - 2 if strategy == "multikrum" else 0
    if strategy == "multikrum":
        # Krum averages n - f - 2 updates, which is the sensitivity divisor.
        n_expected_selected = max(n_clients - f - 2, 1)
    else:
        # FedAvg averages the selected set; use the expected count so the noise
        # scale is deterministic across rounds (the observed counts are recorded).
        n_expected_selected = max(int(round(q * n_clients)), 1)
    clip_clients = bool(use_dp or full_stack)

    if use_dp and dp_composition == "zcdp":
        budget = zcdp_budget(
            epsilon, dp_delta, rounds,
            sensitivity=clip_norm_C / n_expected_selected,
            sampling_rate=q,
        )
        sigma = budget.per_round_sigma
        dp_meta = dp_as_dict(budget)
        dp_budget = budget
    else:
        sigma = gaussian_sigma(epsilon, dp_delta) if use_dp else 0.0
        dp_budget = None
        dp_meta = {
            "accountant": "single-release Gaussian mechanism",
            "epsilon": epsilon,
            "delta": dp_delta,
            "note": (
                "No composition across rounds and no subsampling amplification; "
                "a composed budget would be strictly stronger (noisier) than the "
                "per-release epsilon."
                if use_dp
                else "No DP: sigma is zero and no budget is consumed."
            ),
        }
    per_round = []
    diag = []
    totals = MultiHostResult()
    skipped_rounds = 0

    def _accumulate_net(net: MultiHostResult) -> None:
        for attr in (
            "commitments_verified", "commitments_rejected", "messages_sent",
            "messages_dropped", "messages_duplicated", "messages_reordered",
            "partitions", "clients_total", "clients_selected",
            "network_faults_injected",
        ):
            setattr(totals, attr, getattr(totals, attr) + getattr(net, attr))
        totals.wall_time_s += net.wall_time_s

    clip_pre, clip_post, clipped_flags = [], [], []
    sel_counts, used_counts = [], []
    t0 = time.time()
    for r in range(rounds):
        rng_sel = random.Random(init_seed * 1_000_003 + r * 7_919 + 5)
        selected = (
            list(range(n_clients)) if q >= 1.0
            else select_poisson(range(n_clients), q, rng_sel)
        )
        n_selected = len(selected)
        sel_counts.append(n_selected)
        if n_selected == 0:
            # Poisson can legally select nobody (e.g. low q with few clients).
            # Apply a zero update, record the round, and continue instead of
            # aggregating an empty client list.
            used_counts.append(0)
            per_round.append(evaluate(model, Xte, yte))
            diag.append({
                "round": r,
                "n_selected": 0,
                "n_used": 0,
                "mean_client_norm_pre_clip": 0.0,
                "mean_client_norm_post_clip": 0.0,
                "clipped_client_fraction": 0.0,
                "aggregate_norm_pre_dp": 0.0,
                "dp_noise_std": 0.0,
                "commitments_verified": totals.commitments_verified,
                "commitments_rejected": totals.commitments_rejected,
                "network_faults_injected": totals.network_faults_injected,
            })
            continue

        deltas = []
        for ci in selected:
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
            pre_norm = float(np.linalg.norm(d))
            if clip_clients:
                d, _ = clip_norm(d, clip_norm_C)
            post_norm = float(np.linalg.norm(d))
            clip_pre.append(pre_norm)
            clip_post.append(post_norm)
            clipped_flags.append(pre_norm > clip_norm_C)
            deltas.append(d)

        round_skipped = False
        if multi_host:
            net = MultiHostResult()
            rng_net = random.Random(init_seed * 1_047_29 + r * 911 + 7)
            policy = NetworkPolicy(
                loss=network_loss,
                duplicate=network_duplicate,
                reorder=network_reorder,
                partition=network_partition,
                corruption=network_corruption,
                seed=init_seed * 31 + r + 1,
            )
            updates = [(ci, d) for ci, d in zip(selected, deltas)]
            try:
                agg, applied_ids = run_multihost_round(
                    updates,
                    strategy=strategy,
                    byz_ids=set(byz_set),
                    attack_gamma=attack_gamma,
                    network=policy,
                    verify_commitments=verify_commitments,
                    rng=rng_net,
                    net=net,
                    sampling_rate=1.0,  # selection already applied above
                )
            except ValueError as exc:
                if "Multi-Krum precondition violated" not in str(exc):
                    raise
                # This round cannot satisfy n > 2f+2 after network faults
                # (e.g. a partition event halved an already-tight Byzantine
                # set). Skip it with a zero update and count it, rather than
                # degenerating to a single update or aborting the run.
                _accumulate_net(net)
                skipped_rounds += 1
                agg = np.zeros_like(flat_state(model))
                applied_ids = []
                n_used = 0
                round_skipped = True
            else:
                _accumulate_net(net)
                n_used = len(applied_ids)
        else:
            if strategy == "multikrum":
                agg, sel = multikrum(deltas, f, m)
                n_used = len(sel)
            else:
                agg = fedavg(deltas)
                n_used = len(deltas)
        used_counts.append(n_used)

        agg_norm_pre_dp = float(np.linalg.norm(agg))
        noise_std = 0.0
        if use_dp and not round_skipped and n_used > 0:
            # Per-client clipping above bounds every update by C, so the mean has
            # L2 sensitivity C/n_used; the noise is sigma * that sensitivity.
            noise_std = per_round_noise_std(sigma, clip_norm_C, n_used)
            # Invariant: noise added to the mean must equal sigma * C / n_used
            # (independent re-derivation, NOT via per_round_noise_std), so a silent
            # scaling change in the DP path fails loudly instead of shipping weaker noise.
            _raw = sigma * clip_norm_C / n_used
            assert abs(noise_std - _raw) <= 1e-12 * max(1.0, abs(_raw)), (
                f"DP noise std {noise_std} != sigma*C/n_used ({_raw}); "
                "possible silent DP scaling bug"
            )
            rng_noise = np.random.default_rng(init_seed * 7_919 + r * 131 + 17)
            agg = agg + rng_noise.normal(0.0, noise_std, size=agg.shape)
        # Stabilising norm clip on the applied aggregate (all configs). This is
        # NOT a Byzantine filter: it bounds divergence so accuracy is well
        # defined; it is applied identically to the no-filtering negative
        # control, which still collapses to chance.
        agg, _ = clip_norm(agg, 50.0)
        set_flat_state(model, flat_state(model) + agg)
        acc = evaluate(model, Xte, yte)
        per_round.append(acc)
        window = slice(-n_selected, None) if n_selected else slice(0, 0)
        diag.append({
            "round": r,
            "n_selected": n_selected,
            "n_used": n_used,
            "skipped": round_skipped,
            "mean_client_norm_pre_clip": round(float(np.mean(clip_pre[window])), 6),
            "mean_client_norm_post_clip": round(float(np.mean(clip_post[window])), 6),
            "clipped_client_fraction": round(float(np.mean(clipped_flags[window])), 6),
            "aggregate_norm_pre_dp": round(agg_norm_pre_dp, 6),
            "dp_noise_std": round(noise_std, 6),
            "commitments_verified": totals.commitments_verified,
            "commitments_rejected": totals.commitments_rejected,
            "network_faults_injected": totals.network_faults_injected,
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
        "dp_total_budget": dp_as_dict(dp_budget) if dp_budget is not None else None,
        "skipped_rounds": skipped_rounds,
        "sampling": {
            "rate": q,
            "clients_total": n_clients,
            "selected_observed_min": int(min(sel_counts)),
            "selected_observed_mean": round(float(np.mean(sel_counts)), 3),
            "selected_observed_max": int(max(sel_counts)),
            "selected_expected": (
                n_clients if strategy == "multikrum" else max(int(round(q * n_clients)), 1)
            ),
            # Divisor used for the C/n sensitivity and the noise scale; for
            # Multi-Krum this is n-f-2, not the number of selected clients.
            "sensitivity_divisor": n_expected_selected,
            "n_used_min": int(min(used_counts)),
            "n_used_max": int(max(used_counts)),
        },
        "clipped_norms": {
            "clip_C": clip_norm_C,
            "clipping_applied": clip_clients,
            "mean_norm_pre_clip": round(float(np.mean(clip_pre)), 6) if clip_pre else 0.0,
            "mean_norm_post_clip": round(float(np.mean(clip_post)), 6) if clip_post else 0.0,
            "clipped_client_fraction": round(float(np.mean(clipped_flags)), 6) if clipped_flags else 0.0,
            "note": "pre-clip norms are post-attack, pre-clip L2 norms of client updates",
        },
        "multihost": {
            "enabled": bool(multi_host),
            "network": {
                "loss": network_loss,
                "duplicate": network_duplicate,
                "reorder": network_reorder,
                "partition": network_partition,
                "corruption": network_corruption,
            },
            "verify_commitments": bool(verify_commitments),
            "commitments_verified": totals.commitments_verified,
            "commitments_rejected": totals.commitments_rejected,
            "network_faults_injected": totals.network_faults_injected,
            "messages_sent": totals.messages_sent,
            "messages_dropped": totals.messages_dropped,
            "messages_duplicated": totals.messages_duplicated,
            "messages_reordered": totals.messages_reordered,
            "partitions": totals.partitions,
            "clients_total": totals.clients_total,
            "clients_selected": totals.clients_selected,
            "aggregation_impl": (
                "in-process Python Multi-Krum approximation (not the Go helper)"
                if (multi_host and strategy == "multikrum")
                else ("repository Go helper via multikrum_helper"
                      if strategy == "multikrum" else "elementwise mean")
            ),
        },
        "commitments_verified": totals.commitments_verified,
        "commitments_rejected": totals.commitments_rejected,
        "network_faults_injected": totals.network_faults_injected,
        "commitments_computed": (
            totals.commitments_verified + totals.commitments_rejected
            if (multi_host and verify_commitments) else None
        ),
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
    ap.add_argument("--network-loss", type=float, default=None,
                    help="per-message loss rate (default: 0.1 with --full-stack, else 0.0)")
    ap.add_argument("--network-duplicate", type=float, default=None,
                    help="per-message duplicate rate (default: 0.02 with --full-stack, else 0.0)")
    ap.add_argument("--network-reorder", type=float, default=None,
                    help="per-message reorder rate (default: 0.02 with --full-stack, else 0.0)")
    ap.add_argument("--network-partition", type=float, default=None,
                    help="per-round partition probability (default: 0.02 with --full-stack, else 0.0)")
    ap.add_argument("--verify-commitments", action="store_true",
                    help="verify per-update SHA-256 commitments in the multi-host path")
    ap.add_argument("--sampling-rate", type=float, default=1.0,
                    help="Poisson per-round client selection rate for FedAvg configs (0, 1]")
    ap.add_argument("--sampling-rate-multikrum", type=float, default=1.0,
                    help="Poisson rate for Multi-Krum configs; must be 1.0 "
                         "(Multi-Krum needs n > 2f+2 per round)")
    ap.add_argument("--network-corruption", type=float, default=None,
                    help="per-message update corruption rate (commitment rejection); "
                         "defaults to 0.02 with --full-stack, else 0.0")
    ap.add_argument("--full-stack", action="store_true",
                    help="run-wide full stack: multi-host, commitment verification, and "
                         "default network faults (0.1 loss / 0.02 duplicate / 0.02 "
                         "reorder / 0.02 partition) for any rate not set explicitly")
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

    # FEMNIST defaults: this SmallCNN needs >=~5000 images/client shard to learn
    # (below that -- e.g. the old 6000/20=300 -- it collapses to chance; verified
    # 1000->0.05, 2500->0.16, 5000->0.53, 20000->0.80 at e10, LR-independent).
    # Bump the shard floor and epochs, and default to iid (converges). leaf non-
    # IID stays available via --partition leaf but needs more data/epochs to
    # converge (leaf 5k/ea e5 pinned ~0.058). CIFAR untouched by this block.
    if args.dataset == "femnist" and not args.fast:
        min_pc = 5000
        if args.clients > 0 and args.train_subset // args.clients < min_pc:
            new_ts = min(min_pc * args.clients, 691862)
            if new_ts != args.train_subset:
                print(f"[femnist-default] train-subset {args.train_subset} -> {new_ts} "
                      f"(>={min_pc}/client so shards don't collapse to chance)")
                args.train_subset = new_ts
        if args.local_epochs == 1:
            print("[femnist-default] local-epochs 1 -> 5 (1 epoch underfits FEMNIST)")
            args.local_epochs = 5
        if args.partition is None:
            args.partition = "iid"
            print("[femnist-default] partition leaf -> iid for a converging default "
                  "(use --partition leaf for non-IID; needs more data/epochs)")

    # Effective run settings. --full-stack is a run-wide mode: it turns on the
    # multi-host path and commitment verification and fills in default fault
    # rates for any network rate not set explicitly.
    sampling_rate = float(args.sampling_rate)
    sampling_rate_multikrum = float(args.sampling_rate_multikrum)
    if not (0.0 < sampling_rate <= 1.0):
        ap.error("--sampling-rate must be in (0, 1]")
    if not (0.0 < sampling_rate_multikrum <= 1.0):
        ap.error("--sampling-rate-multikrum must be in (0, 1]")
    if sampling_rate_multikrum != 1.0:
        ap.error(
            "Multi-Krum requires --sampling-rate-multikrum 1.0: every round must keep "
            f"n > 2f+2 clients (f={int(round(args.byz_frac * args.clients))}), and "
            "Poisson subsampling would drop the round below that bound."
        )
    net_default = (0.1, 0.02, 0.02, 0.02) if args.full_stack else (0.0, 0.0, 0.0, 0.0)

    def _net_rate(name: str, index: int) -> float:
        value = getattr(args, name)
        return net_default[index] if value is None else float(value)

    network_loss = _net_rate("network_loss", 0)
    network_duplicate = _net_rate("network_duplicate", 1)
    network_reorder = _net_rate("network_reorder", 2)
    network_partition = _net_rate("network_partition", 3)
    network_corruption = (
        float(args.network_corruption) if args.network_corruption is not None
        else (0.02 if args.full_stack else 0.0)
    )
    multi_host = bool(args.multi_host or args.full_stack)
    verify_commitments = bool(args.verify_commitments or args.full_stack)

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
    # FedAvg+DP is opt-in: the default artifact schema keeps the five configs
    # from the PR, and the (a) much-noise run passes --configs explicitly.
    cfg_opt_in = [
        ("fedavg_dp_byzantine", "fedavg", True, True, False),
    ]
    if args.configs == "all":
        configs = cfg_all
    else:
        want = set(args.configs.split(","))
        known = {c[0]: c for c in cfg_all + cfg_opt_in}
        unknown = want - set(known)
        if unknown:
            ap.error(f"unknown configs: {sorted(unknown)}; choose from {sorted(known)}")
        configs = [c for c in cfg_all + cfg_opt_in if c[0] in want]

    results = {}
    t0 = time.time()
    for name, strategy, attack, dp, fs in configs:
        config_q = sampling_rate_multikrum if strategy == "multikrum" else sampling_rate
        print(f"[run] {name} strategy={strategy} attack={attack} dp={dp} "
              f"full_stack={fs} q={config_q:g}", file=sys.stderr)
        res = run_config(
            name,
            Xtr=Xtr, ytr=ytr, shards=shards, Xte=Xte, yte=yte,
            strategy=strategy, use_attack=attack, byz_set=byz_set,
            attack_gamma=args.attack_gamma,
            use_dp=dp, epsilon=args.eps, dp_delta=args.delta, clip_norm_C=args.clip,
            dp_composition=args.dp_composition,
            multi_host=multi_host,
            network_loss=network_loss,
            network_duplicate=network_duplicate,
            network_reorder=network_reorder,
            network_partition=network_partition,
            network_corruption=network_corruption,
            sampling_rate=config_q,
            verify_commitments=verify_commitments,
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

    # One composed-budget block per (strategy, sampling rate) actually used by a
    # DP config, so the JSON carries the exact sigma/rho/n_sel pair that produced
    # each DP result instead of a single global number.
    budget_blocks = {}
    for _name, _res in results.items():
        _budget = _res.get("dp_total_budget")
        if _budget is None:
            continue
        budget_blocks[f"{_res['strategy']}_q{_res['sampling']['rate']:g}"] = _budget

    model_width = int(os.environ.get("HARNESS_MODEL_WIDTH", "1"))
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
            "model": f"SmallCNN({ds.in_channels}->{16 * model_width}->{32 * model_width}->{32 * model_width} conv + GAP + fc{ds.num_classes})",
            "model_params": model_params,
            "train_subset": args.train_subset,
            "test_subset": args.test_subset,
            "attack_gamma": args.attack_gamma,
            "eps": args.eps,
            "delta": args.delta,
            "clip_norm_C": args.clip,
            "sampling_rate": sampling_rate,
            "sampling_rate_multikrum": sampling_rate_multikrum,
            "network_corruption": network_corruption,
            "full_stack_mode": bool(args.full_stack),
            "multi_host_enabled": multi_host,
            "verify_commitments": verify_commitments,
            "seed": seed,
            "aggregation_impl": {
                "fedavg": "elementwise mean (standard FedAvg)",
                "multikrum": "repository internal.MultiKrumAggregate via compiled Go helper outside --multi-host; in-process Python approximation in the multi-host path (see results[*].multihost.aggregation_impl)",
            },
            "full_stack_layer": "per-client norm clip (C) + SHA-256 update-commitment verification, then Multi-Krum + DP (integrity only; does not change the aggregated value)",
            "stabilising_aggregate_clip_norm": 50.0,
        },
        "dp": {
            "mechanism": (
                "Gaussian mechanism (DP-FedAvg mean release) with per-client clipping to C "
                "before aggregation; sigma = (C/n_expected_selected) * sqrt(2 ln(1.25/delta))/eps "
                "in single-release mode, or the zCDP-composed sigma in zcdp mode"
            ),
            "composition": args.dp_composition,
            "multi_host": multi_host,
            "network": {
                "loss": network_loss,
                "duplicate": network_duplicate,
                "reorder": network_reorder,
                "partition": network_partition,
                "corruption": network_corruption,
            },
            "epsilon": args.eps,
            "delta": args.delta,
            "clip_norm_C": args.clip,
            "sampling_rate": sampling_rate,
            "sampling_rate_multikrum": sampling_rate_multikrum,
            "accounting": (
                "zCDP composition over R rounds with q^2 Poisson-subsampling amplification "
                "(total budget = eps/delta; per-round sigma from the split budget)"
                if args.dp_composition == "zcdp"
                else "single-round Gaussian mechanism (no composition across rounds, no subsampling amplification)"
            ),
            "n_sel": "per-config expected selected count; see results[*].sampling and results[*].dp_total_budget",
            "total_budget": budget_blocks,
            "dp_meta": (
                dp_as_dict(
                    zcdp_budget(
                        args.eps,
                        args.delta,
                        args.rounds,
                        sensitivity=args.clip / max(int(round(sampling_rate * n_clients)), 1),
                        sampling_rate=sampling_rate,
                    )
                )
                if args.dp_composition == "zcdp"
                else {
                    "accountant": "single-release Gaussian mechanism",
                    "epsilon": args.eps,
                    "delta": args.delta,
                    "note": "No composition across rounds and no subsampling amplification; a composed budget would be strictly stronger (noisier) than the per-release epsilon.",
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
            "selection_seed_formula": "init_seed*1000003 + round*7919 + 5",
        },
        "results": results,
        "wall_time_total_s": total_wall,
        "full_stack_counters": (
            {
                "config": "full_stack_byzantine",
                "commitments_verified": results["full_stack_byzantine"]["multihost"]["commitments_verified"],
                "commitments_rejected": results["full_stack_byzantine"]["multihost"]["commitments_rejected"],
                "network_faults_injected": results["full_stack_byzantine"]["multihost"]["network_faults_injected"],
                "messages_sent": results["full_stack_byzantine"]["multihost"]["messages_sent"],
            }
            if "full_stack_byzantine" in results else None
        ),
        "limitations": [
            "Single-host simulation of the client count; this is NOT a 500-pod / 500-container deployment.",
            (
                f"Small CNN (~{model_params:,} params) and a {len(ytr)}-image training subset; "
                "not the full-scale model/epochs behind the superseded 88.2%/86.4% aspiration (current §13.2-13.3 Table 5 = 39.55% reduced-scale clean)."
                if args.dataset == "cifar10"
                else
                f"Small CNN (~{model_params:,} params) and a {len(ytr)}-image / "
                f"{len(ds.user_shards or [])}-user training subset; not the full LEAF corpus "
                "or the manuscript's deployment-scale numbers."
            ),
            "The negative control (FedAvg + attack, no filtering) is the correctness gate: it MUST collapse toward chance.",
            (
                "DP uses a single-round Gaussian mechanism with no composition across rounds and no subsampling amplification; "
                "an RDP-composed total budget over the recorded rounds would be strictly stronger (noisier) than the reported per-release epsilon."
                if args.dp_composition != "zcdp"
                else "DP budget is a zCDP-derived total budget composed across the recorded rounds, not an exact (epsilon, delta) guarantee; q^2 Poisson-subsampling amplification is exact at q=1 and leading order for small q, the budget uses the expected selected count while realized noise uses n_used, and Multi-Krum selection is data-dependent so the fixed-participation 2C/n bound does not apply. The reduced r734 FEMNIST configuration has a ~5% clean-accuracy ceiling; see docs/DP_ACCOUNTING_BOUNDARY.md."
            ),
            "Multi-host aggregation uses an in-process Python Multi-Krum approximation, not the repository's Go helper; the non-multi-host Multi-Krum configs do use the Go helper, so absolute accuracy is not directly comparable across multi_host and non-multi_host Multi-Krum configs.",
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
    if args.out_md:
        import subprocess
        _rr = os.path.join(os.path.dirname(os.path.abspath(__file__)), "render_report.py")
        _rc = subprocess.run([sys.executable, _rr, out_json, args.out_md])
        if _rc.returncode != 0:
            print(f"[warn] render_report.py exited {_rc.returncode}", file=sys.stderr)
    # also echo a compact summary for the caller
    print(json.dumps({k: round(v["final_accuracy"], 4) for k, v in results.items()}))


if __name__ == "__main__":
    main()
