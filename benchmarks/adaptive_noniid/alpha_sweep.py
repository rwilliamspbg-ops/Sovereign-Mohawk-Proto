#!/usr/bin/env python3
"""Dirichlet-alpha (non-IID severity) sweep for the synthetic adaptive_noniid experiment.

Self-contained (numpy only -- no torch, no Go helper, no imports from experiment.py):
copies the data generation, local training and aggregation logic from
benchmarks/adaptive_noniid/experiment.py so this sweep can run while that file is
being edited (trimmed/median aggregation was being ported to Go).

alpha is the Dirichlet concentration of the per-class label partition across
clients: smaller alpha = more severe label skew (stronger non-IID);
alpha=1e6 is effectively IID (equal class shares per client).

Config (standard, matches experiment.py defaults):
  20 clients, f = 6 (30% Byzantine), 30 rounds, dim 64, 10 classes, 1 local epoch,
  lr 0.1, batch 32, 3 seeds, adaptive attack (kappa=2, clip_frac=2.5) plus the
  honest 'none' control.

Outputs (in --out, default benchmarks/artifacts/adaptive_noniid):
  alpha_sweep.json   per-run results, pivot (alpha x defense/attack), attack drops
  alpha_sweep.csv    one row per (alpha, defense, attack)
"""
from __future__ import annotations

import argparse
import csv
import json
import os
from datetime import datetime, timezone

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
DEFAULT_OUT = os.path.join(REPO, "benchmarks", "artifacts", "adaptive_noniid")


# --------------------------------------------------------------------------- #
# Synthetic non-IID data (copied from experiment.py)
# --------------------------------------------------------------------------- #
def make_data(n_classes, dim, n_test, seed):
    rng = np.random.default_rng(seed)
    centers = rng.standard_normal((n_classes, dim)) * 0.9
    yte = np.repeat(np.arange(n_classes), n_test // n_classes)
    Xte = centers[yte] + rng.standard_normal((len(yte), dim)) * 1.8
    return centers, Xte.astype(np.float64), yte


def dirichlet_noniid(y, n_clients, alpha, seed):
    """Per-class Dirichlet partition across clients (label-skew non-IID)."""
    rng = np.random.default_rng(seed)
    idx_by_class = [np.where(y == c)[0] for c in range(int(y.max()) + 1)]
    shards = [[] for _ in range(n_clients)]
    for c in range(len(idx_by_class)):
        rng.shuffle(idx_by_class[c])
        props = rng.dirichlet([alpha] * n_clients)
        cuts = (np.cumsum(props) * len(idx_by_class[c])).astype(int)[:-1]
        for ci, part in enumerate(np.split(idx_by_class[c], cuts)):
            shards[ci].extend(part.tolist())
    return [np.asarray(s, dtype=np.int64) for s in shards]


# --------------------------------------------------------------------------- #
# Linear-softmax model + local training (copied from experiment.py)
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
        logp = z - np.log(np.exp(z).sum(1, keepdims=True))
        n = len(y)
        loss = -logp[np.arange(n), y].mean()
        p = np.exp(logp)
        err = p - np.eye(p.shape[1])[y]
        grad_W = X.T @ err / n
        grad_b = err.mean(0)
        return loss, grad_W, grad_b


def local_train(global_model, X, y, *, epochs, lr, batch_size, seed):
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
    return float(((X @ model.W + model.b).argmax(1) == y).mean())


# --------------------------------------------------------------------------- #
# Aggregations (pure numpy; flat Krum is an in-process Multi-Krum, m = n - 2f)
# --------------------------------------------------------------------------- #
def fedavg(deltas):
    return deltas.mean(0)


def trimmed_mean(deltas, f):
    n, _ = deltas.shape
    if n <= 2 * f:
        return deltas.mean(0)
    s = np.sort(deltas, axis=0)
    return s[f : n - f].mean(0)


def median_agg(deltas):
    return np.median(deltas, axis=0)


def flat_krum(deltas, f, m=None):
    """Multi-Krum: keep the m updates with the smallest sum of m nearest
    squared distances and average them (m = n - 2f by default)."""
    n, _ = deltas.shape
    if m is None:
        m = max(1, n - 2 * f)
    if n <= 2 * f or m >= n:
        return deltas.mean(0)
    sq = (deltas * deltas).sum(1)
    d2 = sq[:, None] + sq[None, :] - 2.0 * (deltas @ deltas.T)
    np.fill_diagonal(d2, np.inf)
    score = np.sort(d2, axis=1)[:, :m].sum(1)
    return deltas[np.argsort(score)[:m]].mean(0)


AGGREGATORS = {
    "fedavg": lambda d, f, m: fedavg(d),
    "trimmed_mean": lambda d, f, m: trimmed_mean(d, f),
    "median": lambda d, f, m: median_agg(d),
    "flat_krum": lambda d, f, m: flat_krum(d, f, m),
}


# --------------------------------------------------------------------------- #
# Adaptive attack (copied from experiment.py: magnitude-aware targeted poisoning)
# --------------------------------------------------------------------------- #
def apply_attack(deltas, byz_idx, attack, gamma=5.0, kappa=1.0, clip_frac=1.0, seed=0, p=None):
    out = deltas.copy()
    if attack == "none" or not byz_idx:
        return out
    D = deltas.shape[1]
    honest_scale = float(np.median(np.linalg.norm(deltas, axis=1)))
    if attack == "negated":
        for ci in byz_idx:
            out[ci] = -gamma * deltas[ci]
        return out
    if attack == "adaptive":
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
def run_defense(defense, attack, *, alpha, dim, n_classes, n_clients, f, rounds,
                epochs, lr, batch_size, seed, kappa, clip_frac, gamma):
    centers, Xte, yte = make_data(n_classes, dim, 200, seed)
    rng_tr = np.random.default_rng(seed + 999)
    n_per_class = 500
    ytr = np.repeat(np.arange(n_classes), n_per_class)
    Xtr = np.vstack([centers[y] + rng_tr.standard_normal((n_per_class, dim)) * 1.8
                     for y in range(n_classes)])
    shards = dirichlet_noniid(ytr, n_clients, alpha=alpha, seed=seed + 7)
    byz_idx = list(np.arange(n_clients - f, n_clients))

    model = LinearSoftmax(dim, n_classes, seed=seed)
    per_round = []
    for r in range(rounds):
        gflat = model.flat()
        deltas = np.stack([
            local_train(model, Xtr[s], ytr[s], epochs=epochs, lr=lr,
                        batch_size=batch_size, seed=seed * 1_000_003 + r * 1_009 + ci)
            - gflat
            for ci, s in enumerate(shards)
        ])
        p_target = np.zeros(deltas.shape[1])
        p_target[: dim * n_classes : n_classes] = 1.0  # boost class 0 (W[:, 0])
        p_target[dim * n_classes] = 1.0                 # b[0] = 1
        deltas = apply_attack(deltas, byz_idx, attack, gamma=gamma, kappa=kappa,
                              clip_frac=clip_frac, seed=seed + r, p=p_target)
        model.set_flat(gflat + AGGREGATORS[defense](deltas, f, max(1, n_clients - f - 2)))
        per_round.append(evaluate(model, Xte, yte))
    return {
        "defense": defense,
        "attack": attack,
        "alpha": alpha,
        "seed": seed,
        "final_accuracy": per_round[-1],
        "best_accuracy": float(max(per_round)),
        "per_round_accuracy": per_round,
    }


# --------------------------------------------------------------------------- #
# Sweep driver
# --------------------------------------------------------------------------- #
def run_alpha_sweep(args):
    n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))
    defenses = args.defenses.split(",")
    attacks = args.attacks.split(",")
    alphas = [float(a) for a in args.alpha_values.split(",") if a.strip()]

    os.makedirs(args.out, exist_ok=True)
    rows = []
    for alpha in alphas:
        for defense in defenses:
            for attack in attacks:
                accs, curves = [], []
                for seed in range(args.seeds):
                    r = run_defense(
                        defense, attack, alpha=alpha, dim=args.dim, n_classes=args.classes,
                        n_clients=n_clients, f=f, rounds=args.rounds, epochs=args.epochs,
                        lr=args.lr, batch_size=args.batch_size, seed=seed,
                        kappa=args.kappa, clip_frac=args.clip_frac, gamma=args.gamma,
                    )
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

    keys = [f"{d}/{a}" for d in defenses for a in attacks]
    akeys = [f"{a:g}" for a in alphas]  # stable artifact keys: 0.1, 0.5, 1, 1e+06
    pivot = {k: {kk: None for kk in keys} for k in akeys}
    for r in rows:
        pivot[f"{r['alpha']:g}"][f"{r['defense']}/{r['attack']}"] = round(r["final_mean"], 4)

    # derived: adaptive-attack drop (honest "none" minus "adaptive")
    by_key = {(r["alpha"], r["defense"], r["attack"]): r["final_mean"] for r in rows}
    drop = {}
    for a, k in zip(alphas, akeys):
        drop[k] = {}
        for d in defenses:
            k_none, k_ad = (a, d, "none"), (a, d, "adaptive")
            if k_none in by_key and k_ad in by_key:
                drop[k][d] = round(by_key[k_none] - by_key[k_ad], 4)

    artifact = {
        "description": "Dirichlet-alpha (non-IID severity) sweep on the synthetic "
                       "adaptive_noniid experiment. Self-contained numpy implementation "
                       "(no torch, no Go helper); flat Krum = in-process Multi-Krum "
                       "(m = n - 2f), not experiment.py's Go helper.",
        "config": {
            "dim": args.dim, "classes": args.classes, "clients": n_clients, "byz": f,
            "byz_frac": args.byz_frac, "rounds": args.rounds, "epochs": args.epochs,
            "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
            "gamma": args.gamma, "kappa": args.kappa, "clip_frac": args.clip_frac,
            "defenses": defenses, "attacks": attacks,
        },
        "alpha_semantics": "Dirichlet(alpha) per-class label partition across clients; "
                           "smaller alpha = more severe non-IID, alpha=1e6 ~ IID.",
        "rows": rows,
        "pivot_final_mean": pivot,
        "attack_drop_none_minus_adaptive": drop,
        "limitations": [
            "Synthetic Gaussian-clusters data + linear-softmax model, single host, numpy only.",
            "Adaptive attack assumes the attacker can estimate the honest update scale (round median norm).",
            "flat Krum is a numpy Multi-Krum (m=n-2f) reimplementation, not the Go helper in experiment.py.",
            "Empirical simulation, not a proof; absolute numbers depend on the synthetic setup.",
        ],
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }
    out_json = os.path.join(args.out, "alpha_sweep.json")
    with open(out_json, "w") as fh:
        json.dump(artifact, fh, indent=2)

    out_csv = os.path.join(args.out, "alpha_sweep.csv")
    with open(out_csv, "w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["alpha", "defense", "attack", "final_mean", "final_std",
                    "best_mean", "n_seeds"])
        for r in rows:
            w.writerow([f"{r['alpha']:g}", r["defense"], r["attack"],
                        round(r["final_mean"], 4), round(r["final_std"], 4),
                        round(r["best_mean"], 4), r["n_seeds"]])

    print(f"\n=== Dirichlet-alpha sweep (mean final accuracy over {args.seeds} seeds) ===")
    print(f"{'alpha':>9s} | " + " | ".join(f"{k:>20s}" for k in keys))
    for k, alpha in zip(akeys, alphas):
        print(f"{alpha:<9g} | " + " | ".join(
            f"{pivot[k][key]:20.3f}" if pivot[k][key] is not None else f"{'-':>20s}"
            for key in keys))
    print("\n=== adaptive-attack drop (none - adaptive), mean accuracy points ===")
    print(f"{'alpha':>9s} | " + " | ".join(f"{d:>16s}" for d in defenses))
    for k, alpha in zip(akeys, alphas):
        print(f"{alpha:<9g} | " + " | ".join(
            f"{drop[k].get(d, float('nan')):16.3f}" for d in defenses))
    print(f"\nartifacts: {out_json}\n         {out_csv}")
    return artifact


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--alpha-values", default="0.1,0.5,1.0,1e6",
                    help="comma-separated Dirichlet alphas (default: 0.1, 0.5, 1.0, ~IID)")
    ap.add_argument("--dim", type=int, default=64)
    ap.add_argument("--classes", type=int, default=10)
    ap.add_argument("--clients", type=int, default=20)
    ap.add_argument("--byz-frac", type=float, default=0.30)
    ap.add_argument("--rounds", type=int, default=30)
    ap.add_argument("--epochs", type=int, default=1)
    ap.add_argument("--lr", type=float, default=0.1)
    ap.add_argument("--batch-size", type=int, default=32)
    ap.add_argument("--seeds", type=int, default=3)
    ap.add_argument("--gamma", type=float, default=5.0)
    ap.add_argument("--kappa", type=float, default=2.0)
    ap.add_argument("--clip-frac", type=float, default=2.5)
    ap.add_argument("--defenses", default="fedavg,trimmed_mean,median,flat_krum")
    ap.add_argument("--attacks", default="none,adaptive")
    ap.add_argument("--out", default=DEFAULT_OUT)
    args = ap.parse_args()
    run_alpha_sweep(args)


if __name__ == "__main__":
    main()