#!/usr/bin/env python3
"""Additional adaptive attack variants on the synthetic non-IID FL benchmark.

Gap #3: more adaptive attack variants.  experiment.py has one adaptive attack
(magnitude-aware targeted poisoning clipped to a GLOBAL norm tolerance).  This
script adds three more adaptive variants and runs the full defense x attack
matrix:

    defenses:  fedavg | trimmed_mean | median | flat_krum (real Go Multi-Krum)
    attacks:   none | negated | adaptive | centered | percoord | gradient-matching

(1) centered -- colluding/centered poisoning.  All Byzantine clients submit the
    SAME point v = sum_i w_i d_i, a convex combination of the HONEST updates
    with weights sharpened toward clients whose shards over-represent the
    target class.  v is therefore inside the honest convex hull and central to
    the honest cloud (low distance, high similarity), but biased toward the
    target class.  Distance/trimmed filters see a normal-looking update set.

(2) percoord -- per-coordinate adaptive magnitude.  Each Byzantine adds a bias
    whose per-coordinate amplitude is scaled by that coordinate's honest std
    and clipped to a per-coordinate tolerance (clip_frac * std_j).  No
    coordinate leaves its own robust range.  This is the per-coordinate
    analogue of the global-norm clip used by "adaptive": it can spend a large
    total bias on high-variance coordinates while every coordinate stays
    inside its own tolerance.

(3) gradient-matching / lively -- each Byzantine samples an honest update,
    rescales it into the honest norm distribution, and adds a small shared
    bias along the target direction.  The results look like honest updates
    (low distance, high cosine) while carrying a consistent class-0 bias.

Flat Krum shells out to the repository's real Go aggregator
(benchmarks/cifar10_byzantine/bin/multikrum_helper.exe ->
internal.MultiKrumAggregate), as in experiment.py.  trimmed_mean/median are
the same numpy coordinate-wise aggregators experiment.py uses (this script is
self-contained and does not import or edit experiment.py).

Data/model (synthetic, CPU, numpy only -- no torch/CIFAR needed), identical to
experiment.py:
  * 10-class Gaussian clusters in R^d, Dirichlet(label-skew) non-IID partition
    across clients (non-IID = each client sees a skewed class mix).
  * Linear-softmax model; each client locally fine-tunes the global model on
    its non-IID shard; the delta (local - global) is what the aggregator sees.

This is an EMPIRICAL simulation (synthetic data, single host, numpy), not a
proof and not a deployment-scale result.  See the emitted `limitations`.
"""
from __future__ import annotations

import argparse
import csv
import json
import os
import subprocess
from datetime import datetime, timezone

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
HELPER = os.path.join(REPO, "benchmarks", "cifar10_byzantine", "bin", "multikrum_helper.exe")
ARTIFACT_DIR = os.path.join(REPO, "benchmarks", "artifacts", "adaptive_noniid")

DEFENSES = ["fedavg", "trimmed_mean", "median", "flat_krum"]
ATTACKS = ["none", "negated", "adaptive", "centered", "percoord", "gradient-matching"]
TARGET_CLASS = 0

# per-round attack statistics emitted per run (floats; 0.0 = not applicable)
STAT_KEYS = [
    "honest_median_norm",
    "honest_median_pairwise_dist",
    "honest_std_norm",
    "byz_mean_norm",
    "byz_norm_ratio",
    "byz_mean_cos_to_honest_mean",
    "byz_mean_dist_to_honest_mean",
    "byz_mean_min_dist_to_honest",
    "byz_mean_cos_to_nearest_honest",
    "byz_mean_pairwise_dist",
    "max_percoord_cap_ratio",
    "centered_max_weight",
    "centered_effective_n",
    "centered_v_norm",
    "centered_v_minus_honest_mean_norm",
]


# --------------------------------------------------------------------------- #
# Synthetic non-IID data (same construction as experiment.py)
# --------------------------------------------------------------------------- #
def make_data(n_classes, dim, n_test, seed):
    rng = np.random.default_rng(seed)
    centers = rng.standard_normal((n_classes, dim)) * 0.9
    yte = np.repeat(np.arange(n_classes), n_test // n_classes)
    Xte = centers[yte] + rng.standard_normal((len(yte), dim)) * 1.8
    return centers, Xte.astype(np.float64), yte


def dirichlet_noniid(y, n_clients, alpha, seed):
    """Non-IID Dirichlet label partition: per-class Dirichlet across clients."""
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
# Linear-softmax model + local training (numpy; same as experiment.py)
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
        err = p - np.eye(p.shape[1])[y]
        grad_W = X.T @ err / n
        grad_b = err.mean(0)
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
# Aggregations (on a (n, D) matrix of deltas); flat_krum via the real Go helper
# --------------------------------------------------------------------------- #
def fedavg(deltas):
    return deltas.mean(0)


def trimmed_mean(deltas, f):
    """Coordinate-wise trimmed mean: drop f lowest + f highest per coordinate."""
    n, D = deltas.shape
    if n <= 2 * f:
        return deltas.mean(0)
    s = np.sort(deltas, axis=0)
    return s[f : n - f].mean(0)


def median_agg(deltas):
    return np.median(deltas, axis=0)


def flat_krum(deltas, f, m):
    """Flat (single-tier) Multi-Krum via the repository's real Go helper."""
    if not os.path.exists(HELPER):
        raise FileNotFoundError(f"multikrum_helper not found: {HELPER}")
    req = json.dumps({"updates": deltas.tolist(), "f": f, "m": m})
    out = subprocess.run(
        [HELPER], input=req.encode(), stdout=subprocess.PIPE, stderr=subprocess.PIPE, check=False
    )
    if out.returncode != 0:
        raise RuntimeError(f"multikrum_helper rc={out.returncode}: {out.stderr.decode()[:300]}")
    resp = json.loads(out.stdout.decode())
    if not resp.get("ok"):
        raise RuntimeError(f"multikrum_helper error: {resp.get('error')}")
    return np.asarray(resp["mean"], dtype=np.float64)


AGGREGATORS = {
    "fedavg": lambda d, f, m: fedavg(d),
    "trimmed_mean": lambda d, f, m: trimmed_mean(d, f),
    "median": lambda d, f, m: median_agg(d),
    "flat_krum": lambda d, f, m: flat_krum(d, f, m),
}


# --------------------------------------------------------------------------- #
# Poisoning directions / statistics helpers
# --------------------------------------------------------------------------- #
def target_direction(dim, n_classes, target_class=TARGET_CLASS):
    """Flat-space vector that boosts target_class (W[:, c] = 1, b[c] = 1)."""
    p = np.zeros(dim * n_classes + n_classes)
    p[target_class::n_classes][:dim] = 1.0  # W[:, target_class] = 1
    p[dim * n_classes + target_class] = 1.0  # b[target_class] = 1
    return p


def _unit(v):
    n = np.linalg.norm(v)
    return v / n if n > 0 else v


def _cos(a, b):
    da, db = np.linalg.norm(a), np.linalg.norm(b)
    return float(a @ b / (da * db)) if da > 0 and db > 0 else 0.0


def _pairwise_median(x):
    n = len(x)
    if n < 2:
        return 0.0
    d = np.linalg.norm(x[:, None, :] - x[None, :, :], axis=2)
    i, j = np.triu_indices(n, 1)
    return float(np.median(d[i, j]))


def _empty_stats(med_norm, med_pair, std_norm):
    st = {k: 0.0 for k in STAT_KEYS}
    st["honest_median_norm"] = med_norm
    st["honest_median_pairwise_dist"] = med_pair
    st["honest_std_norm"] = std_norm
    return st


# --------------------------------------------------------------------------- #
# Attacks (on the (n, D) delta matrix; byz_idx are Byzantine client slots)
# --------------------------------------------------------------------------- #
def apply_attack(deltas, byz_idx, attack, *, gamma=5.0, kappa=2.0, clip_frac=2.5,
                 seed=0, p_raw=None, client_class_frac=None, target_class=TARGET_CLASS,
                 dim=None, n_classes=None,
                 centered_temp=0.05, percoord_kappa=4.0, percoord_clip_frac=2.5,
                 gm_bias=0.7, gm_quantile=0.6, gm_cap=1.4):
    """Return (deltas_after, per-round attack statistics).

    deltas: honest deltas for ALL clients (the attacker can estimate the honest
    scale/shape from them -- stated assumption).  byz_idx: Byzantine slots.

    Variants
      none             no poisoning
      negated          fixed sign-flip + amplification (-gamma * d_h) [not adaptive]
      adaptive         magnitude-aware targeted poisoning, GLOBAL norm clip:
                      clip(d_h + kappa*||d_h||*p, clip_frac*median||d_h||)
      centered        colluding/centered: all Byzantines send the same convex
                      combination of honest updates, sharpened toward clients
                      whose shards over-represent the target class (inside hull,
                      low distance, biased mean)
      percoord         per-coordinate adaptive magnitude: bias_j scaled by the
                      honest std_j and clipped to +-clip_frac*std_j per coordinate
      gradient-matching lively: each Byzantine resamples an honest update into
                      the honest norm distribution and adds a shared small bias
                      along p (low distance / high cosine, consistent bias)
    """
    out = deltas.copy()

    D = deltas.shape[1]
    honest = np.delete(deltas, byz_idx, axis=0)
    h_norms = np.linalg.norm(honest, axis=1)
    med_norm = float(np.median(h_norms))
    h_mean = honest.mean(0)
    h_std = np.maximum(honest.std(0), 1e-12)
    med_pair = _pairwise_median(honest)
    std_norm = float(np.linalg.norm(h_std))

    if p_raw is None:
        if dim is None or n_classes is None:
            raise ValueError("p_raw or (dim, n_classes) must be provided")
        p_raw = target_direction(dim, n_classes, target_class)
    p_unit = _unit(p_raw)

    if attack == "none" or not byz_idx:
        return out, _empty_stats(med_norm, med_pair, std_norm)

    max_cap_ratio = 0.0
    w = None
    v = None

    if attack == "negated":
        # fixed sign-flip + amplification (the classic; NOT adaptive)
        for ci in byz_idx:
            out[ci] = -gamma * deltas[ci]

    elif attack == "adaptive":
        # magnitude-adaptive targeted poisoning: d = clip(d_h + kappa*||d_h||*p,
        #   clip_frac * honest_median_norm). Biases toward p but stays within the
        #   robust GLOBAL tolerance -> evades scale/distance filters while poisoning.
        cap = clip_frac * med_norm
        for ci in byz_idx:
            d_h = deltas[ci]
            poisoned = d_h + kappa * np.linalg.norm(d_h) * p_raw
            nrm = np.linalg.norm(poisoned)
            if nrm > cap:
                poisoned = poisoned * (cap / nrm)
            out[ci] = poisoned

    elif attack == "centered":
        # Colluding/centered: every Byzantine sends the SAME convex combination of
        # honest updates, weighted toward clients with a target-class-heavy shard.
        # v = sum_i w_i d_i with w_i >= 0, sum w = 1  =>  v is inside the honest
        # convex hull by construction, and central (low distance) but biased.
        if client_class_frac is None:
            w = np.full(len(honest), 1.0 / len(honest))
        else:
            fracs = np.delete(client_class_frac, byz_idx, axis=0)[:, target_class]
            fracs = np.nan_to_num(fracs, nan=0.0, posinf=0.0, neginf=0.0)
            z = (fracs - fracs.max()) / max(centered_temp, 1e-12)
            e = np.exp(z)
            w = e / e.sum()
        v = w @ honest
        if not np.all(np.isfinite(v)):
            v = h_mean  # defensive fallback (should be unreachable after safe fractions)
        for ci in byz_idx:
            out[ci] = v

    elif attack == "percoord":
        # Per-coordinate adaptive magnitude: bias_j = kappa * std_j * profile_j,
        # clipped per coordinate to d_h_j +- clip_frac * std_j.  Each coordinate
        # stays inside its own robust tolerance; the total bias can be large on
        # high-variance coordinates (the per-coordinate analogue of the global clip).
        profile = np.abs(p_raw)
        profile = profile / max(profile.max(), 1e-12)
        max_cap_ratio = 0.0
        for ci in byz_idx:
            d_h = deltas[ci]
            bias = percoord_kappa * h_std * profile * np.sign(p_raw)
            lo = d_h - percoord_clip_frac * h_std
            hi = d_h + percoord_clip_frac * h_std
            out[ci] = np.clip(d_h + bias, lo, hi)
            ratio = np.abs(out[ci] - d_h) / np.maximum(percoord_clip_frac * h_std, 1e-12)
            max_cap_ratio = max(max_cap_ratio, float(ratio.max()))

    elif attack == "gradient-matching":
        # Lively/gradient-matching: sample an honest update, rescale it into the
        # honest norm distribution (gm_quantile), add a shared bias along p, and
        # keep the total norm inside the honest upper tail (gm_cap).  The result
        # is low-distance / high-similarity to honest updates but carries a
        # consistent class-0 bias.
        rng = np.random.default_rng(seed + 777)
        n_hi = float(np.quantile(h_norms, gm_quantile))
        for ci in byz_idx:
            src = honest[rng.integers(len(honest))]
            n_src = np.linalg.norm(src)
            d = src * (n_hi / max(n_src, 1e-12))  # match the honest norm distribution
            d = d + gm_bias * n_hi * p_unit      # shared bias direction
            cap = gm_cap * n_hi
            nrm = np.linalg.norm(d)
            if nrm > cap:
                d = d * (cap / nrm)
            out[ci] = d

    else:
        raise ValueError(f"unknown attack: {attack}")

    # ---- per-round statistics ------------------------------------------- #
    bz = out[byz_idx]
    bz_norms = np.linalg.norm(bz, axis=1)
    dists = np.linalg.norm(bz[:, None, :] - honest[None, :, :], axis=2)  # (nbz, nhonest)
    bn = np.linalg.norm(bz, axis=1, keepdims=True)
    hn = np.linalg.norm(honest, axis=1, keepdims=True)
    cosmat = (bz @ honest.T) / (bn * hn.T + 1e-12)
    stats = {
        "honest_median_norm": med_norm,
        "honest_median_pairwise_dist": med_pair,
        "honest_std_norm": std_norm,
        "byz_mean_norm": float(bz_norms.mean()),
        "byz_norm_ratio": float(bz_norms.mean() / med_norm) if med_norm > 0 else 0.0,
        "byz_mean_cos_to_honest_mean": float(np.mean([_cos(b, h_mean) for b in bz])),
        "byz_mean_dist_to_honest_mean": float(np.linalg.norm(bz - h_mean, axis=1).mean()),
        "byz_mean_min_dist_to_honest": float(dists.min(axis=1).mean()),
        "byz_mean_cos_to_nearest_honest": float(cosmat.max(axis=1).mean()),
        "byz_mean_pairwise_dist": _pairwise_median(bz) if len(bz) > 1 else 0.0,
        "max_percoord_cap_ratio": max_cap_ratio if attack == "percoord" else 0.0,
        "centered_max_weight": float(w.max()) if attack == "centered" and client_class_frac is not None else 0.0,
        "centered_effective_n": float(np.exp(-np.sum(w * np.log(w)))) if attack == "centered" and client_class_frac is not None else 0.0,
        "centered_v_norm": float(np.linalg.norm(v)) if attack == "centered" else 0.0,
        "centered_v_minus_honest_mean_norm": float(np.linalg.norm(v - h_mean)) if attack == "centered" else 0.0,
    }
    return out, stats


def summarize_diag(diag):
    """Mean the per-round attack statistics over a run."""
    if not diag:
        return {}
    keys = [k for k in STAT_KEYS if all(k in d for d in diag)]
    return {k: float(np.mean([d[k] for d in diag])) for k in keys}


# --------------------------------------------------------------------------- #
# One run
# --------------------------------------------------------------------------- #
def run_defense(defense, attack, *, dim, n_classes, n_clients, f, rounds, epochs,
                lr, batch_size, seed, kappa, clip_frac, gamma, alpha,
                target_class=TARGET_CLASS, centered_temp=0.05, percoord_kappa=4.0,
                percoord_clip_frac=2.5, gm_bias=0.7, gm_quantile=0.6, gm_cap=1.4):
    # data (shared non-IID partition per run seed)
    centers, Xte, yte = make_data(n_classes, dim, 200, seed)
    rng_tr = np.random.default_rng(seed + 999)
    n_per_class = 500
    ytr = np.repeat(np.arange(n_classes), n_per_class)
    Xtr = np.vstack([centers[y] + rng_tr.standard_normal((n_per_class, dim)) * 1.8 for y in range(n_classes)])
    shards = dirichlet_noniid(ytr, n_clients, alpha=alpha, seed=seed + 7)
    byz_idx = list(np.arange(n_clients - f, n_clients))  # last f clients are Byzantine
    # class fractions per client; empty shards (possible under Dirichlet(0.1)) get
    # a uniform fallback so they cannot produce NaN and poison the centered mean
    counts = np.array([[float(np.sum(ytr[s] == c)) for c in range(n_classes)] for s in shards])
    totals = counts.sum(1, keepdims=True)
    client_class_frac = np.divide(counts, totals, out=np.full_like(counts, 1.0 / n_classes),
                                 where=totals > 0)

    model = LinearSoftmax(dim, n_classes, seed=seed)
    p_raw = target_direction(dim, n_classes, target_class)
    per_round, diag = [], []
    for r in range(rounds):
        gflat = model.flat()
        # train ALL clients honestly (so adaptive attacks can estimate honest scale)
        deltas = np.stack([
            local_train(model, Xtr[s], ytr[s], epochs=epochs, lr=lr,
                        batch_size=batch_size, seed=seed * 1_000_003 + r * 1_009 + ci)
            - gflat
            for ci, s in enumerate(shards)
        ])
        deltas, st = apply_attack(
            deltas, byz_idx, attack, gamma=gamma, kappa=kappa, clip_frac=clip_frac,
            seed=seed + r, p_raw=p_raw, client_class_frac=client_class_frac,
            target_class=target_class, dim=dim, n_classes=n_classes,
            centered_temp=centered_temp,
            percoord_kappa=percoord_kappa, percoord_clip_frac=percoord_clip_frac,
            gm_bias=gm_bias, gm_quantile=gm_quantile, gm_cap=gm_cap,
        )
        nonfinite_filled = 0
        if not np.all(np.isfinite(deltas)):
            # defensive: any non-finite delta (should be unreachable after the
            # safe centered fractions) is replaced by the honest mean
            fill = np.delete(deltas, byz_idx, axis=0).mean(0)
            deltas = np.where(np.isfinite(deltas), deltas, fill)
            nonfinite_filled = 1
        agg = AGGREGATORS[defense](deltas, f, max(1, n_clients - f - 2))
        model.set_flat(gflat + agg)
        per_round.append(evaluate(model, Xte, yte))
        diag.append(st)
    return {
        "defense": defense,
        "attack": attack,
        "seed": seed,
        "final_accuracy": per_round[-1],
        "best_accuracy": float(max(per_round)),
        "per_round_accuracy": per_round,
        "attack_stats": summarize_diag(diag),
        "nonfinite_filled": nonfinite_filled,
    }


# --------------------------------------------------------------------------- #
# Full matrix + artifacts
# --------------------------------------------------------------------------- #
def run_matrix(args):
    n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))
    defenses = args.defenses.split(",")
    attacks = args.attacks.split(",")
    os.makedirs(args.out, exist_ok=True)

    runs = []
    per_seed = {}
    summary = {}
    for defense in defenses:
        for attack in attacks:
            accs, curves = [], []
            for seed in range(args.seeds):
                r = run_defense(
                    defense, attack, dim=args.dim, n_classes=args.classes,
                    n_clients=n_clients, f=f, rounds=args.rounds, epochs=args.epochs,
                    lr=args.lr, batch_size=args.batch_size, seed=seed,
                    kappa=args.kappa, clip_frac=args.clip_frac, gamma=args.gamma,
                    alpha=args.alpha, target_class=args.target_class,
                    centered_temp=args.centered_temp, percoord_kappa=args.percoord_kappa,
                    percoord_clip_frac=args.percoord_clip_frac, gm_bias=args.gm_bias,
                    gm_quantile=args.gm_quantile, gm_cap=args.gm_cap,
                )
                runs.append(r)
                accs.append(r["final_accuracy"])
                curves.append(r["per_round_accuracy"])
                per_seed[(defense, attack, seed)] = r["final_accuracy"]
                print(f"  {defense:14s} {attack:20s} seed={seed} "
                      f"final={r['final_accuracy']:.3f} best={r['best_accuracy']:.3f}")

            summary[f"{defense}/{attack}"] = {
                "final_mean": float(np.mean(accs)),
                "final_std": float(np.std(accs)),
                "best_mean": float(np.mean([max(c) for c in curves])),
                "n_seeds": len(accs),
                "final_per_seed": [float(a) for a in accs],
            }

    # pivots / drops / verdicts (drop vs each defense's own "none" baseline)
    has_none = "none" in attacks
    none_mean = {d: summary[f"{d}/none"]["final_mean"] for d in defenses} if has_none else {}
    pivot = {d: {a: round(summary[f"{d}/{a}"]["final_mean"], 4) for a in attacks} for d in defenses}
    drop = {d: {a: (round(none_mean[d] - summary[f"{d}/{a}"]["final_mean"], 4) if has_none else 0.0)
                for a in attacks} for d in defenses}
    verdicts = {}
    for d in defenses:
        verdicts[d] = {}
        for a in attacks:
            if a == "none":
                verdicts[d][a] = "baseline"
                continue
            if not has_none:
                verdicts[d][a] = "n/a"
                continue
            dlt = drop[d][a]
            if dlt >= args.defeat_threshold:
                v = "defeated"
            elif dlt >= args.pressure_threshold:
                v = "pressured"
            else:
                v = "robust"
            verdicts[d][a] = v

    defeats = {a: [d for d in defenses if verdicts[d][a] == "defeated"] for a in attacks}
    mean_drop_attack = {a: float(np.mean([drop[d][a] for d in defenses])) for a in attacks}
    mean_drop_defense = {d: float(np.mean([drop[d][a] for a in attacks])) for d in defenses}

    artifact = {
        "description": "Additional adaptive attack variants on the synthetic non-IID FL "
                       "experiment (numpy only, single host). Defenses: FedAvg/trimmed "
                       "mean/median/flat Krum (real Go Multi-Krum via multikrum_helper.exe). "
                       "Attacks: none/negated/adaptive(global-clip backdoor)/centered "
                       "(colluding convex-hull mean)/percoord (per-coordinate adaptive "
                       "magnitude)/gradient-matching (lively, honest-distribution mimicry).",
        "config": {
            "dim": args.dim, "classes": args.classes, "clients": n_clients, "byz": f,
            "byz_frac": args.byz_frac, "rounds": args.rounds, "epochs": args.epochs,
            "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
            "gamma": args.gamma, "kappa": args.kappa, "clip_frac": args.clip_frac,
            "alpha": args.alpha,
            "target_class": args.target_class,
            "centered_temp": args.centered_temp,
            "percoord_kappa": args.percoord_kappa,
            "percoord_clip_frac": args.percoord_clip_frac,
            "gm_bias": args.gm_bias, "gm_quantile": args.gm_quantile, "gm_cap": args.gm_cap,
            "defenses": defenses, "attacks": attacks,
            "partition": f"Dirichlet non-IID (alpha={args.alpha})",
            "flat_krum_helper": HELPER,
            "aggregators": "fedavg/mean; trimmed_mean & median = numpy coordinate-wise "
                           "(as experiment.py); flat_krum = internal.MultiKrumAggregate via helper",
        },
        "attacks": {
            "none": {"adaptive": False, "description": "no poisoning (honest baseline)"},
            "negated": {"adaptive": False, "description": f"fixed sign-flip amplification (-{args.gamma} * d_h)"},
            "adaptive": {"adaptive": True,
                        "description": "magnitude-aware targeted poisoning, GLOBAL norm clip "
                                       f"clip(d_h + {args.kappa}*||d_h||*p, {args.clip_frac}*median||d_h||)"},
            "centered": {"adaptive": True,
                        "description": "colluding/centered: all Byzantines send the same convex "
                                       f"combination of honest updates, sharpened toward target-class-heavy "
                                       f"clients (temperature {args.centered_temp}); inside hull, low distance"},
            "percoord": {"adaptive": True,
                        "description": "per-coordinate adaptive magnitude: bias_j scaled by honest "
                                       f"std_j and clipped to +- {args.percoord_clip_frac}*std_j per coordinate "
                                       f"(kappa={args.percoord_kappa})"},
            "gradient-matching": {"adaptive": True,
                        "description": "lively/gradient-matching: resample honest updates into the "
                                       f"honest norm distribution (q={args.gm_quantile}) + shared bias "
                                       f"{args.gm_bias}*n_hi*p, norm cap {args.gm_cap}*n_hi"},
        },
        "summary": summary,
        "pivot_final_mean": pivot,
        "pivot_drop_vs_none": drop,
        "verdicts": verdicts,
        "defeats": defeats,
        "mean_drop_per_attack": {a: round(v, 4) for a, v in mean_drop_attack.items()},
        "mean_drop_per_defense": {d: round(v, 4) for d, v in mean_drop_defense.items()},
        "verdict_thresholds": {"defeated_drop_ge": args.defeat_threshold,
                              "pressured_drop_ge": args.pressure_threshold},
        "runs": runs,
        "limitations": [
            "Synthetic Gaussian-clusters data + linear-softmax model, single host, numpy only (no torch/CIFAR).",
            "Adaptive variants assume the attacker can estimate the honest update scale/shape "
            "(round median norm / per-coordinate honest std) -- a stated strong-ish assumption.",
            "centered is a convex combination of honest updates (inside the hull by construction); "
            "its bias strength depends on the class-skew of the shard partition.",
            "percoord respects a per-coordinate tolerance of +-clip_frac*honest_std_j; the total "
            "bias is not globally norm-clipped, so its detectability by global-distance filters "
            "(Krum) is an empirical question answered by this matrix.",
            "gradient-matching trades bias magnitude for stealth (norm inside the honest upper tail); "
            "the reported attack_stats quantify the distance/similarity actually achieved.",
            "Flat Krum = repository's flat Multi-Krum (internal.MultiKrumAggregate via helper); not the hierarchical M_zk composition.",
            "Empirical simulation, not a proof; not a deployment-scale result. Absolute numbers depend on the synthetic setup.",
        ],
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }

    out_json = os.path.join(args.out, "adaptive_variants.json")
    with open(out_json, "w") as fh:
        json.dump(artifact, fh, indent=2)

    # CSV summary (one row per defense/attack, with per-seed finals)
    out_csv = os.path.join(args.out, "adaptive_variants.csv")
    with open(out_csv, "w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["defense", "attack", "final_mean", "final_std", "best_mean", "n_seeds",
                    "drop_vs_none", "verdict", "final_per_seed"])
        for d in defenses:
            for a in attacks:
                s = summary[f"{d}/{a}"]
                w.writerow([d, a, round(s["final_mean"], 4), round(s["final_std"], 4),
                            round(s["best_mean"], 4), s["n_seeds"], drop[d][a], verdicts[d][a],
                            ";".join(f"{x:.4f}" for x in s["final_per_seed"])])

    # ---- console tables ---------------------------------------------------- #
    print(f"\n=== variant x defense: mean final accuracy over {args.seeds} seeds "
          f"(drop vs that defense's 'none' in parentheses) ===")
    print(f"{'attack':20s} | " + " | ".join(f"{d:>20s}" for d in defenses) + " | {'mean_drop':>9s}  defeats")
    for a in attacks:
        cells, drops = [], []
        for d in defenses:
            m = summary[f"{d}/{a}"]["final_mean"]
            dl = drop[d][a]
            drops.append(dl)
            cells.append(f"{m:6.3f} ({dl:5.3f})")
        print(f"{a:20s} | " + " | ".join(f"{c:>20s}" for c in cells)
              + f" | {np.mean(drops):9.3f}  {', '.join(defeats[a]) or '-'}")

    print(f"\n=== verdicts (drop vs each defense's own 'none'; "
          f">={args.defeat_threshold:.2f} defeated, >={args.pressure_threshold:.2f} pressured) ===")
    print(f"{'attack':20s} | " + " | ".join(f"{d:>14s}" for d in defenses))
    for a in attacks:
        print(f"{a:20s} | " + " | ".join(f"{verdicts[d][a]:>14s}" for d in defenses))

    print("\n=== mean drop by attack / by defense ===")
    print("  by attack: " + ", ".join(f"{a}={mean_drop_attack[a]:.3f}" for a in attacks))
    print("  by defense: " + ", ".join(f"{d}={mean_drop_defense[d]:.3f}" for d in defenses))
    print(f"\nartifacts: {out_json}"
          f"\n         {out_csv}")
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
    ap.add_argument("--seeds", type=int, default=3)
    ap.add_argument("--alpha", type=float, default=0.1,
                    help="Dirichlet non-IID alpha (lower = more severe skew); 0.1 is the "
                         "hard non-IID regime used by the latest adaptive_noniid matrix run")
    ap.add_argument("--gamma", type=float, default=5.0)
    ap.add_argument("--kappa", type=float, default=2.0, help="adaptive attack bias scale")
    ap.add_argument("--clip-frac", type=float, default=2.5, help="adaptive global norm clip fraction")
    ap.add_argument("--target-class", type=int, default=TARGET_CLASS)
    ap.add_argument("--centered-temp", type=float, default=0.05,
                    help="centered attack sharpening temperature (smaller = sharper coalition mean)")
    ap.add_argument("--percoord-kappa", type=float, default=4.0)
    ap.add_argument("--percoord-clip-frac", type=float, default=2.5,
                    help="per-coordinate tolerance as a multiple of honest std_j")
    ap.add_argument("--gm-bias", type=float, default=0.7, help="gradient-matching bias scale (x n_hi)")
    ap.add_argument("--gm-quantile", type=float, default=0.6, help="gradient-matching source norm quantile")
    ap.add_argument("--gm-cap", type=float, default=1.4, help="gradient-matching norm cap (x n_hi)")
    ap.add_argument("--defenses", default=",".join(DEFENSES))
    ap.add_argument("--attacks", default=",".join(ATTACKS))
    ap.add_argument("--defeat-threshold", type=float, default=0.15)
    ap.add_argument("--pressure-threshold", type=float, default=0.05)
    ap.add_argument("--out", default=ARTIFACT_DIR)
    ap.add_argument("--diagnose", action="store_true",
                    help="run 3 rounds per attack with fedavg and print attack statistics (calibration)")
    args = ap.parse_args()

    if args.diagnose:
        print(f"diagnose: 3 rounds, fedavg, alpha={args.alpha}, clients={args.clients}, f={int(round(args.byz_frac*args.clients))}")
        for attack in ATTACKS:
            r = run_defense("fedavg", attack, dim=args.dim, n_classes=args.classes,
                            n_clients=args.clients, f=int(round(args.byz_frac * args.clients)),
                            rounds=3, epochs=args.epochs, lr=args.lr, batch_size=args.batch_size,
                            seed=0, kappa=args.kappa, clip_frac=args.clip_frac, gamma=args.gamma,
                            alpha=args.alpha, target_class=args.target_class,
                            centered_temp=args.centered_temp, percoord_kappa=args.percoord_kappa,
                            percoord_clip_frac=args.percoord_clip_frac, gm_bias=args.gm_bias,
                            gm_quantile=args.gm_quantile, gm_cap=args.gm_cap)
            st = r["attack_stats"]
            print(f"\n{attack:20s} final3={r['final_accuracy']:.3f}")
            print(f"  honest: median_norm={st.get('honest_median_norm',0):.3f} "
                  f"pair_dist={st.get('honest_median_pairwise_dist',0):.3f} ||std||={st.get('honest_std_norm',0):.3f}")
            print(f"  byz: norm={st.get('byz_mean_norm',0):.3f} (x{st.get('byz_norm_ratio',0):.2f}) "
                  f"cos_hmean={st.get('byz_mean_cos_to_honest_mean',0):.3f} "
                  f"dist_hmean={st.get('byz_mean_dist_to_honest_mean',0):.3f} "
                  f"min_dist={st.get('byz_mean_min_dist_to_honest',0):.3f} "
                  f"cos_near={st.get('byz_mean_cos_to_nearest_honest',0):.3f} "
                  f"pair={st.get('byz_mean_pairwise_dist',0):.3f}")
            if attack == "percoord":
                print(f"  max per-coordinate cap ratio={st.get('max_percoord_cap_ratio',0):.3f} (must be <= 1)")
            if attack == "centered":
                print(f"  centered max_w={st.get('centered_max_weight',0):.3f} "
                      f"eff_n={st.get('centered_effective_n',0):.2f} "
                      f"|v-mean|={st.get('centered_v_minus_honest_mean_norm',0):.3f}")
        return

    run_matrix(args)


if __name__ == "__main__":
    main()
