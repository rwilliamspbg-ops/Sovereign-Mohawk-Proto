#!/usr/bin/env python3
"""Adaptive-attack / non-IID FL robustness on REAL CIFAR-10 (torch CNN).

Real-data counterpart to benchmarks/adaptive_noniid/experiment.py (synthetic).
Reuses the repository harness's building blocks (benchmarks/cifar10_byzantine/
harness.py: SmallCNN, local_train, evaluate, dirichlet_partition, fedavg, and
the real Go Multi-Krum via multikrum_helper.exe) and adds:

  defenses: fedavg (plain mean) | trimmed_mean | median | flat_krum (real Go)
  attacks:  none | negated (fixed sign-flip) | adaptive (magnitude-aware
            targeted backdoor poisoning clipped to the robust tolerance)

Non-IID: Dirichlet(label-skew) partition (--alpha). The adaptive attack knows
the defense and estimates the honest update scale (round median norm -- stated
assumption); each Byzantine client submits
    d = clip( d_h + kappa*||d_h||*p , clip_frac * honest_median_norm )
where p is a targeted poisoning direction (boosts a target class in the final
fc layer). This biases the model but stays within the robust tolerance, so it
evades scale/distance filters while poisoning.

Empirical simulation on real CIFAR-10, single host, CPU. Not a proof, not
deployment-scale. See the emitted `limitations`.
"""
from __future__ import annotations

import argparse
import csv
import json
import os
from datetime import datetime, timezone

import numpy as np

import harness as H  # reuses the repo harness building blocks (model/train/eval/partition/multikrum helper)

HERE = os.path.dirname(os.path.abspath(__file__))
ARTIFACT_DIR = os.path.join(os.path.dirname(HERE), "artifacts", "adaptive_real")


# --------------------------------------------------------------------------- #
# Aggregations on the (n, D) flat-delta matrix (numpy; flat_krum via Go helper)
# --------------------------------------------------------------------------- #
def fedavg(deltas):
    return deltas.mean(0)


def trimmed_mean(deltas, f):
    n, D = deltas.shape
    if n <= 2 * f:
        return deltas.mean(0)
    s = np.sort(deltas, axis=0)
    return s[f : n - f].mean(0)


def median_agg(deltas):
    return np.median(deltas, axis=0)


AGGREGATORS = {
    "fedavg": lambda d, f, m: fedavg(d),
    "trimmed_mean": lambda d, f, m: trimmed_mean(d, f),
    "median": lambda d, f, m: median_agg(d),
    "flat_krum": lambda d, f, m: H.multikrum(d, f, m)[0],
}


# --------------------------------------------------------------------------- #
# Targeted poisoning direction (boosts target_class in the final fc layer)
# --------------------------------------------------------------------------- #
def targeted_p(model, target_class=0):
    """Flat-space vector that boosts target_class in the final fc layer."""
    flat = H.flat_state(model)
    D = len(flat)
    p = np.zeros(D)
    # locate the final fc layer (last two params: fc.weight, fc.bias)
    params = list(model.parameters())
    fc_w, fc_b = params[-2], params[-1]
    # offsets in the flat vector (parameters are stored in order)
    off_w = sum(q.numel() for q in params[:-2])
    off_b = off_w + fc_w.numel()
    d_out, d_in = fc_w.shape  # (out=d_out classes, in=d_in)
    for i in range(d_in):
        p[off_w + i * d_out + target_class] = 1.0  # fc.weight[i, target_class]
    p[off_b + target_class] = 1.0                   # fc.bias[target_class]
    nrm = np.linalg.norm(p)
    return p / nrm if nrm > 0 else p


# --------------------------------------------------------------------------- #
# Adaptive attack (magnitude-aware, clipped to the robust tolerance)
# --------------------------------------------------------------------------- #
def apply_attack(deltas, byz_idx, attack, gamma=5.0, kappa=1.5, clip_frac=2.5, p=None):
    out = deltas.copy()
    if attack == "none" or not byz_idx:
        return out
    norms = np.linalg.norm(deltas, axis=1)
    honest_scale = float(np.median(norms))  # attacker's estimate of honest scale
    if attack == "negated":
        for ci in byz_idx:
            out[ci] = -gamma * deltas[ci]
        return out
    if attack == "adaptive":
        if p is None:
            rng = np.random.default_rng(0)
            p = rng.standard_normal(deltas.shape[1])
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
def run_defense(defense, attack, *, Xtr, ytr, Xte, yte, shards, n_classes, f,
                rounds, epochs, lr, batch_size, seed, kappa, clip_frac, gamma,
                target_class=0, in_channels=3, num_classes=10):
    model = H.new_model(seed, in_channels, num_classes)
    n_clients = len(shards)
    byz_idx = list(np.arange(n_clients - f, n_clients))
    per_round = []
    for r in range(rounds):
        gflat = H.flat_state(model)
        # train all clients honestly (so the adaptive attack can estimate honest scale)
        deltas = np.stack([
            H.local_train(model, Xtr[s], ytr[s], local_epochs=epochs, batch_size=batch_size,
                          lr=lr, seed=seed * 1_000_003 + r * 1_009 + ci) - gflat
            for ci, s in enumerate(shards)
        ])
        p = targeted_p(model, target_class) if attack == "adaptive" else None
        deltas = apply_attack(deltas, byz_idx, attack, gamma=gamma, kappa=kappa,
                              clip_frac=clip_frac, p=p)
        agg = AGGREGATORS[defense](deltas, f, max(1, n_clients - f - 2))
        H.set_flat_state(model, gflat + agg)
        per_round.append(H.evaluate(model, Xte, yte))
    return {"defense": defense, "attack": attack, "seed": seed,
            "final_accuracy": per_round[-1], "best_accuracy": float(max(per_round)),
            "per_round_accuracy": per_round}


# --------------------------------------------------------------------------- #
def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--dataset", choices=["cifar10", "femnist"], default="cifar10",
                    help="cifar10 (default) or LEAF femnist")
    ap.add_argument("--data-dir", default=None)
    ap.add_argument("--partition", choices=["iid", "dirichlet", "leaf"], default=None,
                    help="iid/dirichlet (CIFAR) or leaf (FEMNIST writer shards)")
    ap.add_argument("--train-subset", type=int, default=0)
    ap.add_argument("--test-subset", type=int, default=0)
    ap.add_argument("--clients", type=int, default=20)
    ap.add_argument("--byz-frac", type=float, default=0.30)
    ap.add_argument("--rounds", type=int, default=30)
    ap.add_argument("--epochs", type=int, default=1)
    ap.add_argument("--lr", type=float, default=0.1)
    ap.add_argument("--batch-size", type=int, default=32)
    ap.add_argument("--seeds", type=int, default=3)
    ap.add_argument("--alpha", type=float, default=0.5, help="Dirichlet non-IID alpha (lower = more non-IID)")
    ap.add_argument("--gamma", type=float, default=5.0)
    ap.add_argument("--kappa", type=float, default=1.5)
    ap.add_argument("--clip-frac", type=float, default=2.5)
    ap.add_argument("--target-class", type=int, default=0)
    ap.add_argument("--defenses", default="fedavg,trimmed_mean,median,flat_krum")
    ap.add_argument("--attacks", default="none,negated,adaptive")
    ap.add_argument("--out", default=ARTIFACT_DIR)
    args = ap.parse_args()

    if args.dataset == "cifar10" and args.partition == "leaf":
        raise SystemExit("--partition leaf requires --dataset femnist (LEAF writer shards)")
    data_dir = args.data_dir or (
        H.DEFAULT_FEMNIST_DATA if args.dataset == "femnist" else H.DEFAULT_DATA
    )
    if args.partition is None:
        args.partition = "leaf" if args.dataset == "femnist" else "dirichlet"
    if args.dataset == "femnist":
        # Keep the default adaptive run bounded; 0 means "all" for CIFAR-10.
        if args.train_subset == 0:
            args.train_subset = 10000
        if args.test_subset == 0:
            args.test_subset = 2500

    ds = H.load_dataset(
        args.dataset,
        data_dir,
        train_limit=args.train_subset or None,
        test_limit=args.test_subset or None,
        seed=0,
    )
    Xtr, ytr, Xte, yte = ds.Xtr, ds.ytr, ds.Xte, ds.yte
    in_channels, num_classes = ds.in_channels, ds.num_classes
    n_classes = ds.num_classes
    if args.partition == "leaf":
        if ds.user_shards is None:
            raise SystemExit("--partition leaf requires --dataset femnist (LEAF writer shards)")
        leaf_shards = list(ds.user_shards)
        if args.clients and len(leaf_shards) > args.clients:
            keep = np.sort(
                np.random.default_rng(1234).choice(
                    len(leaf_shards), size=args.clients, replace=False
                )
            )
            leaf_shards = [leaf_shards[i] for i in keep]
        n_clients = len(leaf_shards)
    else:
        n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))
    if n_clients <= 2 * f + 2:
        raise SystemExit(
            f"ERROR: Multi-Krum precondition violated: n={n_clients} "
            f"f={f} (need n > 2f+2={2*f+2}). Increase --clients or lower --byz-frac."
        )
    defenses = args.defenses.split(",")
    attacks = args.attacks.split(",")
    os.makedirs(args.out, exist_ok=True)

    results = []
    for defense in defenses:
        for attack in attacks:
            for seed in range(args.seeds):
                if args.partition == "leaf":
                    shards = leaf_shards
                elif args.partition == "iid":
                    shards = H.iid_partition(len(ytr), n_clients, seed=seed + 7)
                else:
                    shards = H.dirichlet_partition(ytr, n_clients, args.alpha, seed=seed + 7)
                r = run_defense(defense, attack, Xtr=Xtr, ytr=ytr, Xte=Xte, yte=yte,
                                shards=shards, n_classes=n_classes,
                                f=(0 if attack == "none" else f),  # no attackers on the none baseline -> no trimming
                                rounds=args.rounds,
                                epochs=args.epochs, lr=args.lr, batch_size=args.batch_size,
                                seed=seed, kappa=args.kappa, clip_frac=args.clip_frac,
                                gamma=args.gamma, target_class=args.target_class,
                                in_channels=in_channels, num_classes=num_classes)
                results.append(r)
                print(f"  {defense:14s} {attack:9s} seed={seed} final={r['final_accuracy']:.4f}")

    summary = {}
    for defense in defenses:
        for attack in attacks:
            rs = [x for x in results if x["defense"] == defense and x["attack"] == attack]
            if rs:
                summary[f"{defense}/{attack}"] = {
                    "final_mean": float(np.mean([x["final_accuracy"] for x in rs])),
                    "best_mean": float(np.mean([x["best_accuracy"] for x in rs])),
                    "n_seeds": len(rs)}

    artifact = {
        "description": (
            "Adaptive-attack / non-IID FL robustness on LEAF FEMNIST (torch CNN, repo harness building blocks). "
            "Defenses: FedAvg/trimmed mean/median/flat Krum (real Go). Attacks: none/negated(fixed)/adaptive(magnitude-aware targeted)."
            if args.dataset == "femnist" else
            "Adaptive-attack / non-IID FL robustness on REAL CIFAR-10 (torch CNN, repo harness building blocks). "
            "Defenses: FedAvg/trimmed mean/median/flat Krum (real Go). Attacks: none/negated(fixed)/adaptive(magnitude-aware targeted)."
        ),
        "config": {"clients": n_clients, "byz": f, "byz_frac": args.byz_frac, "rounds": args.rounds,
                  "epochs": args.epochs, "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
                  "alpha": args.alpha, "gamma": args.gamma, "kappa": args.kappa, "clip_frac": args.clip_frac,
                  "target_class": args.target_class,
                  "partition": ("LEAF writer shards (natural non-IID)" if args.partition == "leaf"
                                else f"Dirichlet non-IID alpha={args.alpha}"),
                  "requested_clients": args.clients,
                  "dataset": {
                      "name": ds.name,
                      "source": ds.source,
                      "sha256": ds.sha256,
                      "channels": in_channels,
                      "image_size": [ds.height, ds.width],
                      "classes": num_classes,
                      "train_total": ds.train_total,
                      "test_total": ds.test_total,
                      "train_used": len(ytr),
                      "test_used": len(yte),
                      "users": len(ds.user_shards or []),
                      "partition": args.partition,
                      "hash_scope": "input_json_manifest" if args.dataset == "femnist" else "archive_sha256",
                      "data_dir": data_dir,
                  }},
        "summary": summary, "runs": results,
        "limitations": (
            [f"LEAF FEMNIST (28x28x1, {num_classes} classes) + small torch CNN, single host, CPU; "
             f"{len(ytr)} train / {len(yte)} test images from {len(ds.user_shards or [])} LEAF users.",
             "The run uses a subset of the full LEAF corpus and a small CNN; not full-scale/deployment-scale.",
             "Adaptive attack assumes the attacker estimates the honest update scale (round median norm).",
             "trimmed_mean/median are numpy re-implementations here (flat Krum is the repo's real Go via helper).",
             "Empirical simulation, not a proof; absolute numbers depend on setup."]
            if args.dataset == "femnist" else
            ["Real CIFAR-10 + small torch CNN, single host, CPU.",
             "Adaptive attack assumes the attacker estimates the honest update scale (round median norm).",
             "trimmed_mean/median are numpy re-implementations here (flat Krum is the repo's real Go via helper).",
             "Empirical simulation, not a proof; not deployment-scale. Absolute numbers depend on setup."]
        ),
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }
    out_json = os.path.join(args.out, "adaptive_real_report.json")
    json.dump(artifact, open(out_json, "w"), indent=2)
    import csv as _csv
    with open(os.path.join(args.out, "adaptive_real_summary.csv"), "w", newline="") as fh:
        w = _csv.writer(fh); w.writerow(["defense", "attack", "final_mean", "best_mean", "n_seeds"])
        for k, v in summary.items():
            d, a = k.split("/"); w.writerow([d, a, round(v["final_mean"], 4), round(v["best_mean"], 4), v["n_seeds"]])

    print("\n=== SUMMARY (real %s, mean final over %d seeds) ===" % (ds.name, args.seeds))
    print(f"{'defense':16s} {'attack':10s} {'final':>8s} {'best':>8s}")
    for k, v in summary.items():
        d, a = k.split("/"); print(f"{d:16s} {a:10s} {v['final_mean']:8.3f} {v['best_mean']:8.3f}")
    print(f"\nartifacts: {out_json}")


if __name__ == "__main__":
    main()