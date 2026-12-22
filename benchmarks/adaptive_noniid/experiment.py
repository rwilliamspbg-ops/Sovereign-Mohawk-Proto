#!/usr/bin/env python3
"""Adaptive-attack / non-IID FL robustness experiment (synthetic, single-host).

Compares Byzantine-robustness of aggregation defenses on NON-IID data against an
ADAPTIVE poisoning attack, with the baselines the user asked for:

    defenses:  FedAvg (plain mean) | trimmed mean | median | flat Krum
    attacks:   none | negated (fixed) | adaptive (magnitude-aware targeted
               poisoning that stays within the robust aggregation's tolerance)

Data/model (synthetic, CPU, numpy only -- no torch/CIFAR needed):
  * 10-class Gaussian clusters in R^d, Dirichlet(label-skew) non-IID partition
    across clients (non-IID = each client sees a skewed class mix).
  * Linear-softmax model; each client locally fine-tunes the global model on its
    non-IID shard; the delta (local - global) is what the aggregator sees.

Adaptive attack (defense-aware magnitude):
  The attacker knows the defense and estimates the honest update scale (the round's
  median honest delta norm -- a stated, strong-ish assumption for adaptive-attack
  modeling). Each Byzantine client submits
      d = clip( d_h + kappa * ||d_h|| * p ,  clip_frac * honest_median_norm )
  where p is a fixed poisoning (backdoor/target) direction. The poisoning magnitude
  scales with the honest update and the total is clipped to the robust tolerance, so
  the update is biased but not an extreme outlier that distance/scale-based filters
  (Krum / trimmed-mean / median) would reject. This is what makes it ADAPTIVE: it
  evades the filters by controlling magnitude, rather than a fixed large negation.

All four aggregations shell out to the repository's real Go implementation
(benchmarks/cifar10_byzantine/multikrum_helper.exe -> internal.MultiKrumAggregate,
internal.Mean, internal.TrimmedMean, internal.Median); the default path has no
Python re-implementation of an aggregator. numpy is used only by
--agg-backend numpy (explicit reference/fallback) or by --agg-backend auto when
the Go helper is unavailable, and only for trimmed mean/median/mean -- flat Krum
is Go-only. The default 'go' backend fails loudly if the helper is missing so a
silent Python fallback can never masquerade as the real implementation.

Build the helper once (it is gitignored, like bin/):
`cd benchmarks/cifar10_byzantine && go build -o bin/multikrum_helper.exe ./multikrum_helper`.

This is an EMPIRICAL simulation (synthetic data, single host, numpy), not a proof
and not a deployment-scale result. See the emitted `limitations` in the JSON.
"""
from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
from datetime import datetime, timezone

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
HELPER = os.path.join(REPO, "benchmarks", "cifar10_byzantine", "bin", "multikrum_helper.exe")
ARTIFACT_DIR = os.path.join(REPO, "benchmarks", "artifacts", "adaptive_noniid")


# --------------------------------------------------------------------------- #
# Synthetic non-IID data
# --------------------------------------------------------------------------- #
def make_data(n_classes, dim, n_test, seed):
    rng = np.random.default_rng(seed)
    centers = rng.standard_normal((n_classes, dim)) * 0.9
    # test set: balanced classes
    yte = np.repeat(np.arange(n_classes), n_test // n_classes)
    Xte = centers[yte] + rng.standard_normal((len(yte), dim)) * 1.8
    return centers, Xte.astype(np.float64), yte


def dirichlet_noniid(y, n_clients, alpha, seed):
    """Non-IID Dirichlet label partition: per-class Dirichlet across clients."""
    rng = np.random.default_rng(seed)
    idx_by_class = [np.where(y == c)[0] for c in range(n_classes_global(y))]
    shards = [[] for _ in range(n_clients)]
    for c in range(len(idx_by_class)):
        rng.shuffle(idx_by_class[c])
        props = rng.dirichlet([alpha] * n_clients)
        cuts = (np.cumsum(props) * len(idx_by_class[c])).astype(int)[:-1]
        for ci, part in enumerate(np.split(idx_by_class[c], cuts)):
            shards[ci].extend(part.tolist())
    return [np.asarray(s, dtype=np.int64) for s in shards]


def n_classes_global(y):
    return int(y.max()) + 1


# --------------------------------------------------------------------------- #
# Linear-softmax model + local training (numpy)
# --------------------------------------------------------------------------- #
class LinearSoftmax:
    def __init__(self, dim, n_classes, seed=0):
        rng = np.random.default_rng(seed)
        self.W = rng.standard_normal((dim, n_classes)) * 0.01
        self.b = np.zeros(n_classes)

    def flat(self):
        return np.concatenate([self.W.ravel(), self.b])

    def set_flat(self, v):
        d, k = self.W.shape
        self.W = v[: d * k].reshape(d, k).copy()
        self.b = v[d * k :].copy()

    def logits(self, X):
        return X @ self.W + self.b

    def loss_grad(self, X, y):
        logits = self.logits(X)
        z = logits - logits.max(1, keepdims=True)
        logsum = np.log(np.exp(z).sum(1, keepdims=True))
        logp = z - logsum
        n = len(y)
        loss = -logp[np.arange(n), y].mean()
        p = np.exp(logp)
        err = p - np.eye(p.shape[1])[y]  # (n, k)
        grad_W = X.T @ err / n           # (d, n) @ (n, k) = (d, k)
        grad_b = err.mean(0)             # (k,)
        return loss, grad_W, grad_b


def local_train(global_model, X, y, *, epochs, lr, batch_size, seed):
    """Fine-tune a COPY of the global model on a client shard; return its flat."""
    m = LinearSoftmax(global_model.W.shape[0], len(global_model.b), seed)
    m.set_flat(global_model.flat())
    rng = np.random.default_rng(seed)
    n = len(y)
    if n == 0:
        return m.flat()
    for _ in range(epochs):
        idx = rng.permutation(n)
        for i in range(0, n, batch_size):
            b = idx[i : i + batch_size]
            _, gW, gb = m.loss_grad(X[b], y[b])
            m.W -= lr * gW
            m.b -= lr * gb
    return m.flat()


def evaluate(model, X, y):
    pred = (X @ model.W + model.b).argmax(1)
    return float((pred == y).mean())


# --------------------------------------------------------------------------- #
# Aggregations (on a (n, D) matrix of deltas)
# --------------------------------------------------------------------------- #
def numpy_mean(deltas):
    """Plain elementwise mean (FedAvg baseline) in numpy (fallback only)."""
    return deltas.mean(0)


def numpy_trimmed_mean(deltas, f):
    """Reference numpy coordinate-wise trimmed mean (fallback only).

    Drops f lowest + f highest per coordinate; when n <= 2*f there is no value
    left to average and the plain mean is returned (honest fallback, matching
    the Go implementation).
    """
    n, D = deltas.shape
    if n <= 2 * f:
        return deltas.mean(0)
    s = np.sort(deltas, axis=0)
    return s[f : n - f].mean(0)


def numpy_median(deltas):
    """Reference numpy coordinate-wise median (fallback only)."""
    return np.median(deltas, axis=0)


class AggregationBackendError(RuntimeError):
    """The Go aggregation helper is missing, failed, or returned a bad result."""


def go_aggregate(deltas, f, m, mode):
    """Aggregate a (n, D) delta matrix with the repository's Go implementation.

    Shells out to benchmarks/cifar10_byzantine/bin/multikrum_helper.exe, which
    dispatches on "mode" to internal.MultiKrumAggregate (krum), internal.Mean
    (mean), internal.TrimmedMean (trimmed) or internal.Median (median) and
    returns the aggregated flat vector. Raises AggregationBackendError rather
    than falling back silently: the default backend must be the real Go code.
    """
    if not os.path.exists(HELPER):
        raise AggregationBackendError(
            f"Go aggregation helper not found at {HELPER}; build it with "
            f"`go build -o bin/multikrum_helper.exe ./multikrum_helper` "
            f"(from benchmarks/cifar10_byzantine)"
        )
    req = json.dumps({"updates": deltas.tolist(), "f": f, "m": m, "mode": mode})
    try:
        out = subprocess.run(
            [HELPER], input=req.encode(), stdout=subprocess.PIPE,
            stderr=subprocess.PIPE, check=False
        )
    except OSError as exc:
        raise AggregationBackendError(f"could not execute {HELPER}: {exc}") from exc
    if out.returncode != 0:
        raise AggregationBackendError(
            f"multikrum_helper rc={out.returncode}: {out.stderr.decode()[:300]}"
        )
    try:
        resp = json.loads(out.stdout.decode())
    except ValueError as exc:
        raise AggregationBackendError(f"multikrum_helper returned invalid JSON: {exc}") from exc
    if not resp.get("ok"):
        raise AggregationBackendError(f"multikrum_helper error: {resp.get('error')}")
    mean = resp.get("mean")
    if not isinstance(mean, list) or not mean:
        raise AggregationBackendError("multikrum_helper response missing a non-empty 'mean' vector")
    return np.asarray(mean, dtype=np.float64)


def flat_krum(deltas, f, m):
    """Flat (single-tier) Multi-Krum via the repository's real Go helper.

    Go-only: there is no numpy Krum, and re-implementing the selection path in
    Python would defeat the purpose of the benchmark.
    """
    return go_aggregate(deltas, f, m, "krum")


# numpy reference implementations, used only by --agg-backend numpy/auto.
NUMPY_AGGS = {
    "mean": lambda d, f, m: numpy_mean(d),
    "trimmed": lambda d, f, m: numpy_trimmed_mean(d, f),
    "median": lambda d, f, m: numpy_median(d),
}

_warned_fallbacks = set()


def aggregate(deltas, f, m, mode, backend):
    """Dispatch one aggregation to the Go helper (default) or the numpy reference.

    backend="go"    : the repository's Go implementation; raises if the helper
                      is missing or fails (no silent fallback).
    backend="numpy" : the numpy reference implementations (flat Krum is Go-only).
    backend="auto"  : Go, falling back to numpy with a one-time warning per mode
                      if the helper is unavailable (trimmed mean/median/mean only).
    """
    if mode == "krum" and backend != "go":
        raise AggregationBackendError(
            "flat_krum is Go-only (internal.MultiKrumAggregate); "
            "--agg-backend numpy/auto cannot provide it"
        )
    if backend == "numpy":
        return NUMPY_AGGS[mode](deltas, f, m)
    try:
        return go_aggregate(deltas, f, m, mode)
    except AggregationBackendError as exc:
        if backend == "go":
            raise
        if mode not in _warned_fallbacks:
            _warned_fallbacks.add(mode)
            print(
                f"WARNING: aggregation backend 'auto' fell back to numpy for "
                f"'{mode}': {exc}",
                file=sys.stderr,
            )
        return NUMPY_AGGS[mode](deltas, f, m)


def make_aggregators(backend):
    """Build the defense -> aggregator map for the requested backend."""
    return {
        "fedavg": lambda d, f, m: aggregate(d, f, m, "mean", backend),
        "trimmed_mean": lambda d, f, m: aggregate(d, f, m, "trimmed", backend),
        "median": lambda d, f, m: aggregate(d, f, m, "median", backend),
        "flat_krum": lambda d, f, m: aggregate(d, f, m, "krum", backend),
    }


# --------------------------------------------------------------------------- #
# Attacks (on the (n, D) delta matrix; byz_idx are Byzantine client slots)
# --------------------------------------------------------------------------- #
def apply_attack(deltas, byz_idx, attack, gamma=5.0, kappa=1.0, clip_frac=1.0, seed=0, p=None):
    """Return the delta matrix after applying the attack to Byzantine slots.

    deltas: honest deltas for ALL clients (the attacker can estimate the honest
    scale from them -- stated assumption). byz_idx: which slots are Byzantine.
    p: optional poisoning direction (targeted); if None, a random direction is used.
    """
    out = deltas.copy()
    if attack == "none" or not byz_idx:
        return out
    D = deltas.shape[1]
    norms = np.linalg.norm(deltas, axis=1)
    honest_scale = float(np.median(norms))  # attacker's estimate of honest scale
    if attack == "negated":
        # fixed sign-flip + amplification (the classic; NOT adaptive)
        for ci in byz_idx:
            out[ci] = -gamma * deltas[ci]
        return out
    if attack == "adaptive":
        # magnitude-adaptive targeted poisoning: d = clip(d_h + kappa*||d_h||*p,
        #   clip_frac * honest_median_norm). Biases toward p but stays within the
        #   robust tolerance -> evades scale/distance filters while poisoning.
        if p is None:
            rng = np.random.default_rng(seed + 12345)
            p = rng.standard_normal(D)
            p /= np.linalg.norm(p)
        cap = clip_frac * honest_scale
        for ci in byz_idx:
            d_h = deltas[ci]
            poisoned = d_h + kappa * np.linalg.norm(d_h) * p
            nrm = np.linalg.norm(poisoned)
            if nrm > cap:
                poisoned = poisoned * (cap / nrm)
            out[ci] = poisoned
        return out
    raise ValueError(f"unknown attack: {attack}")


# --------------------------------------------------------------------------- #
# One run
# --------------------------------------------------------------------------- #
def run_defense(defense, attack, *, dim, n_classes, n_clients, f, rounds, epochs,
                lr, batch_size, seed, kappa, clip_frac, gamma, alpha, aggregators=None):
    # data (shared non-IID partition per run seed)
    centers, Xte, yte = make_data(n_classes, dim, 200, seed)
    rng_tr = np.random.default_rng(seed + 999)
    n_per_class = 500
    ytr = np.repeat(np.arange(n_classes), n_per_class)
    Xtr = np.vstack([centers[y] + rng_tr.standard_normal((n_per_class, dim)) * 1.8 for y in range(n_classes)])
    shards = dirichlet_noniid(ytr, n_clients, alpha=alpha, seed=seed + 7)
    byz_idx = list(np.arange(n_clients - f, n_clients))  # last f clients are Byzantine

    if aggregators is None:
        aggregators = make_aggregators("go")
    model = LinearSoftmax(dim, n_classes, seed=seed)
    per_round = []
    for r in range(rounds):
        gflat = model.flat()
        # train ALL clients honestly (so the adaptive attack can estimate honest scale)
        deltas = np.stack([
            local_train(model, Xtr[s], ytr[s], epochs=epochs, lr=lr,
                        batch_size=batch_size, seed=seed * 1_000_003 + r * 1_009 + ci)
            - gflat
            for ci, s in enumerate(shards)
        ])
        # targeted poisoning direction: boost class 0 (backdoor) in the flat delta space
        p_target = np.zeros(deltas.shape[1])
        p_target[: dim * n_classes] = 0.0
        p_target[: dim * n_classes : n_classes] = 1.0  # W[:, 0] = 1 (boost class 0)
        p_target[dim * n_classes] = 1.0                 # b[0] = 1
        deltas = apply_attack(deltas, byz_idx, attack, gamma=gamma, kappa=kappa,
                              clip_frac=clip_frac, seed=seed + r, p=p_target)
        agg = aggregators[defense](deltas, f, max(1, n_clients - f - 2))
        model.set_flat(gflat + agg)
        per_round.append(evaluate(model, Xte, yte))
    return {
        "defense": defense,
        "attack": attack,
        "seed": seed,
        "final_accuracy": per_round[-1],
        "best_accuracy": float(max(per_round)),
        "per_round_accuracy": per_round,
    }


# --------------------------------------------------------------------------- #
# Dirichlet-alpha (non-IID severity) sweep driver
# --------------------------------------------------------------------------- #
def run_alpha_sweep(args):
    """Sweep the Dirichlet alpha (non-IID severity) for the adaptive attack.

    alpha -> smaller = more severe label skew (stronger non-IID); alpha=1e6 is
    effectively IID (equal class shares per client).  Same config as the single-run
    experiment: 20 clients, f = byz_frac*clients, 30 rounds, dim 64, 10 classes.
    """
    n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))
    defenses = args.defenses.split(",")
    attacks = args.attacks.split(",")
    alphas = [float(a) for a in args.alpha_values.split(",") if a.strip()]
    backend = args.agg_backend
    aggregators = make_aggregators(backend)

    os.makedirs(args.out, exist_ok=True)
    rows = []
    for alpha in alphas:
        for defense in defenses:
            for attack in attacks:
                accs, curves = [], []
                for seed in range(args.seeds):
                    r = run_defense(
                        defense, attack, dim=args.dim, n_classes=args.classes,
                        n_clients=n_clients, f=f, rounds=args.rounds,
                        epochs=args.epochs, lr=args.lr, batch_size=args.batch_size,
                        seed=seed, kappa=args.kappa, clip_frac=args.clip_frac,
                        gamma=args.gamma, alpha=alpha, aggregators=aggregators,
                    )
                    r["aggregation_backend"] = backend
                    accs.append(r["final_accuracy"])
                    curves.append(r["per_round_accuracy"])
                rows.append({
                    "alpha": alpha,
                    "defense": defense,
                    "attack": attack,
                    "final_mean": float(np.mean(accs)),
                    "final_std": float(np.std(accs)),
                    "best_mean": float(np.mean([max(c) for c in curves])),
                    "n_seeds": len(accs),
                    "final_per_seed": [float(a) for a in accs],
                })
                print(f"  alpha={alpha:<8g} {defense:14s} {attack:9s} "
                      f"final={rows[-1]['final_mean']:.3f} +/- {rows[-1]['final_std']:.3f}")

    # pivot: alpha x (defense/attack)
    keys = [f"{d}/{a}" for d in defenses for a in attacks]
    pivot = {str(alpha): {k: None for k in keys} for alpha in alphas}
    for r in rows:
        pivot[str(r["alpha"])][f"{r['defense']}/{r['attack']}"] = round(r["final_mean"], 4)

    # derived: adaptive-attack drop (honest "none" minus "adaptive"), per (alpha, defense)
    by_key = {(r["alpha"], r["defense"], r["attack"]): r["final_mean"] for r in rows}
    drop = {}
    for alpha in alphas:
        drop[str(alpha)] = {}
        for d in defenses:
            k_none, k_ad = (alpha, d, "none"), (alpha, d, "adaptive")
            if k_none in by_key and k_ad in by_key:
                drop[str(alpha)][d] = round(by_key[k_none] - by_key[k_ad], 4)

    artifact = {
        "description": "Dirichlet-alpha (non-IID severity) sweep on the synthetic adaptive_noniid "
                       "experiment (aggregation in Go by default; numpy only for "
                       "--agg-backend numpy/auto). Measures how label-skew severity "
                       "changes robustness to the magnitude-aware adaptive attack.",
        "config": {
            "dim": args.dim, "classes": args.classes, "clients": n_clients, "byz": f,
            "byz_frac": args.byz_frac, "rounds": args.rounds, "epochs": args.epochs,
            "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
            "gamma": args.gamma, "kappa": args.kappa, "clip_frac": args.clip_frac,
            "agg_backend": backend,
            "defenses": defenses, "attacks": attacks,
        },
        "alpha_semantics": "Dirichlet(alpha) per-class label partition across clients; "
                           "smaller alpha = more severe non-IID, alpha=1e6 ~ IID.",
        "rows": rows,
        "pivot_final_mean": pivot,
        "attack_drop_none_minus_adaptive": drop,
        "limitations": [
            "Synthetic Gaussian-clusters data + linear-softmax model, single host; data/model in numpy, aggregation in Go by default (--agg-backend).",
            "Adaptive attack assumes the attacker can estimate the honest update scale (round median norm).",
            "Empirical simulation, not a proof; absolute numbers depend on the synthetic setup.",
        ],
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }
    out_json = os.path.join(args.out, "alpha_sweep.json")
    with open(out_json, "w") as fh:
        json.dump(artifact, fh, indent=2)

    import csv
    out_csv = os.path.join(args.out, "alpha_sweep.csv")
    with open(out_csv, "w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["alpha", "defense", "attack", "final_mean", "final_std",
                    "best_mean", "n_seeds"])
        for r in rows:
            w.writerow([r["alpha"], r["defense"], r["attack"],
                        round(r["final_mean"], 4), round(r["final_std"], 4),
                        round(r["best_mean"], 4), r["n_seeds"]])

    # print a compact pivot: rows = alpha, cols = defense/attack
    print("=== Dirichlet-alpha sweep (mean final accuracy over %d seeds) ===" % args.seeds)
    print(f"{'alpha':>9s} | " + " | ".join(f"{k:>20s}" for k in keys))
    for alpha in alphas:
        print(f"{alpha:<9g} | " + " | ".join(
            f"{pivot[str(alpha)][k]:20.3f}" if pivot[str(alpha)][k] is not None else f"{'-':>20s}"
            for k in keys))
    print(f"artifacts: {out_json}")
    print(f"         {out_csv}")
    return artifact


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dim", type=int, default=64)
    ap.add_argument("--classes", type=int, default=10)
    ap.add_argument("--clients", type=int, default=20)
    ap.add_argument("--byz-frac", type=float, default=0.30)
    ap.add_argument("--rounds", type=int, default=30)
    ap.add_argument("--epochs", type=int, default=1)
    ap.add_argument("--lr", type=float, default=0.1)
    ap.add_argument("--batch-size", type=int, default=32)
    ap.add_argument("--seeds", type=int, default=5)
    ap.add_argument("--gamma", type=float, default=5.0)
    ap.add_argument("--kappa", type=float, default=2.0)
    ap.add_argument("--clip-frac", type=float, default=2.5)
    ap.add_argument("--defenses", default="fedavg,trimmed_mean,median,flat_krum"),
    ap.add_argument("--attacks", default="none,negated,adaptive")
    ap.add_argument("--alpha", type=float, default=0.5,
                    help="Dirichlet non-IID alpha (lower = more severe skew); alpha=1e6 ~ IID")
    ap.add_argument("--alpha-sweep", action="store_true",
                    help="sweep Dirichlet alpha x defense x attack and write alpha_sweep.json/csv")
    ap.add_argument("--alpha-values", default="0.1,0.5,1.0,10.0,1e6",
                    help="comma-separated Dirichlet alphas for --alpha-sweep")
    ap.add_argument("--sweep", action="store_true", help="breakpoint sweep: byz-fraction x adaptive clip_frac")
    ap.add_argument("--agg-backend", choices=["go", "numpy", "auto"], default="go",
                    help="aggregation implementation: 'go' runs the repository's Go code "
                         "(default; fails loudly if the helper is missing), 'numpy' uses the "
                         "numpy reference implementations (trimmed mean/median/mean; flat Krum "
                         "is Go-only), and 'auto' falls back to numpy with a warning for "
                         "trimmed mean/median/mean when the Go helper is unavailable")
    ap.add_argument("--out", default=ARTIFACT_DIR)
    args = ap.parse_args()

    if args.alpha_sweep:
        run_alpha_sweep(args)
        return

    if args.sweep:
        aggregators = make_aggregators(args.agg_backend)
        print("=== breakpoint sweep (adaptive attack, synthetic non-IID) ===")
        print(f"{'byz_frac':>9s} {'clip':>5s} | " + " | ".join(f"{d:>13s}" for d in ["fedavg","trimmed_mean","median","flat_krum"]))
        for bf in [0.2, 0.3, 0.4]:
            for cf in [1.0, 2.0, 3.0]:
                row = []
                for defense in ["fedavg","trimmed_mean","median","flat_krum"]:
                    vals = []
                    for seed in range(2):
                        vals.append(run_defense(defense, "adaptive", dim=args.dim, n_classes=args.classes,
                                   n_clients=args.clients, f=int(round(bf*args.clients)), rounds=args.rounds,
                                   epochs=args.epochs, lr=args.lr, batch_size=args.batch_size, seed=seed,
                                   kappa=args.kappa, clip_frac=cf, gamma=args.gamma,
                                   alpha=args.alpha, aggregators=aggregators)["final_accuracy"])
                    row.append(float(np.mean(vals)))
                print(f"{bf:9.2f} {cf:5.1f} | " + " | ".join(f"{v:13.3f}" for v in row))
        return

    n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))
    defenses = args.defenses.split(",")
    attacks = args.attacks.split(",")
    backend = args.agg_backend
    aggregators = make_aggregators(backend)
    os.makedirs(args.out, exist_ok=True)

    results = []
    for defense in defenses:
        for attack in attacks:
            for seed in range(args.seeds):
                r = run_defense(
                    defense, attack, dim=args.dim, n_classes=args.classes,
                    n_clients=n_clients, f=f, rounds=args.rounds, epochs=args.epochs,
                    lr=args.lr, batch_size=args.batch_size, seed=seed,
                    kappa=args.kappa, clip_frac=args.clip_frac, gamma=args.gamma,
                    alpha=args.alpha, aggregators=aggregators,
                )
                r["aggregation_backend"] = backend
                results.append(r)
                print(f"  {defense:14s} {attack:9s} seed={seed} "
                      f"final={r['final_accuracy']:.3f} best={r['best_accuracy']:.3f}")

    # summary: mean final/best per (defense, attack) over seeds
    summary = {}
    for defense in defenses:
        for attack in attacks:
            rs = [x for x in results if x["defense"] == defense and x["attack"] == attack]
            if rs:
                summary[f"{defense}/{attack}"] = {
                    "final_mean": float(np.mean([x["final_accuracy"] for x in rs])),
                    "best_mean": float(np.mean([x["best_accuracy"] for x in rs])),
                    "n_seeds": len(rs),
                }

    artifact = {
        "description": "Adaptive-attack / non-IID FL robustness experiment (synthetic, single-host). "
                       "Defenses: FedAvg/mean, trimmed mean, median, flat Krum. Attacks: "
                       "none/negated(fixed)/adaptive(magnitude-aware). All aggregations are the "
                       "repository's real Go code (multikrum_helper.exe -> internal.Mean/"
                       "TrimmedMean/Median/MultiKrumAggregate); numpy is used only with "
                       "--agg-backend numpy/auto as a documented fallback.",
        "config": {
            "dim": args.dim, "classes": args.classes, "clients": n_clients, "byz": f,
            "byz_frac": args.byz_frac, "rounds": args.rounds, "epochs": args.epochs,
            "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
            "gamma": args.gamma, "kappa": args.kappa, "clip_frac": args.clip_frac,
            "agg_backend": backend,
            "partition": f"Dirichlet non-IID (alpha={args.alpha})",
        },
        "summary": summary,
        "runs": results,
        "limitations": [
            "Synthetic Gaussian-clusters data + linear-softmax model, single host; data/model in numpy, aggregation in Go by default (--agg-backend). No torch/CIFAR.",
            "Adaptive attack assumes the attacker can estimate the honest update scale (round median norm) -- a stated strong-ish assumption.",
            "Flat Krum = repository's flat Multi-Krum (internal.MultiKrumAggregate via helper); not the hierarchical M_zk composition.",
            "Empirical simulation, not a proof; not a deployment-scale result. Absolute numbers depend on the synthetic setup.",
        ],
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }
    out_json = os.path.join(args.out, "adaptive_noniid_report.json")
    with open(out_json, "w") as fh:
        json.dump(artifact, fh, indent=2)
    # CSV summary
    import csv
    out_csv = os.path.join(args.out, "adaptive_noniid_summary.csv")
    with open(out_csv, "w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["defense", "attack", "final_mean", "best_mean", "n_seeds"])
        for k, v in summary.items():
            d, a = k.split("/")
            w.writerow([d, a, round(v["final_mean"], 4), round(v["best_mean"], 4), v["n_seeds"]])

    print("\n=== SUMMARY (mean final/best accuracy over %d seeds) ===" % args.seeds)
    print(f"{'defense':16s} {'attack':10s} {'final':>8s} {'best':>8s}")
    for k, v in summary.items():
        d, a = k.split("/")
        print(f"{d:16s} {a:10s} {v['final_mean']:8.3f} {v['best_mean']:8.3f}")
    print(f"\nartifacts: {out_json}\n         {out_csv}")


if __name__ == "__main__":
    main()