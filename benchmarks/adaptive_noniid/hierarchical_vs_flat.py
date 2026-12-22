#!/usr/bin/env python3
"""Hierarchical Multi-Krum vs flat Krum under adaptive non-IID attacks.

Compares, on the same synthetic non-IID workload as
benchmarks/adaptive_noniid/experiment.py:

    fedavg | trimmed_mean | median | flat Krum | hierarchical Multi-Krum

where "hierarchical Multi-Krum" is the two-level composition implemented in
internal/hierarchical_krum.go and exposed through the NEW helper binary
cmd/hierarchical_krum_helper (built to benchmarks/adaptive_noniid/bin/
hierarchical_krum_helper.exe). Multi-Krum runs per tier, then Multi-Krum runs
over the tier results. Flat Krum is the repository's single-tier
internal.MultiKrumAggregate via benchmarks/cifar10_byzantine/multikrum_helper.
All four baselines use the repository's real Go aggregators (experiment.py's
make_aggregators("go")), not numpy re-implementations.

Why this comparison matters
--------------------------
docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md records a machine-checked Lean
counterexample (hierarchical_composition_counterexample) showing that the
*credited-weight* hierarchical guard does not compose: a child that passes its
local majority check is credited its full leaf count, laundering Byzantine
leaves into "honest" weight at the parent. That theorem is about the accounting
rule, not about this runtime composition. What this experiment measures is the
runtime question the Lean result leaves open: does per-tier Krum then root Krum
help, hurt, or break down under an adaptive non-IID attack, and does the answer
depend on how clients are partitioned into tiers and on the per-tier Byzantine
budget?

The binding constraint is structural, and it is visible in the config: with
20 clients and f=6, a tier of 5 supports at most f_group=1 under Krum's
n > 2f+2 precondition (5 > 2*1+2), and 4 tier results support at most
f_root=0 at the root. So "hierarchical" here means one Byzantine per tier,
not six. The harness keeps the same Byzantine clients in every round, so the
per-round tier-Byzantine counts are exactly computable and are reported per
variant (e.g. tier counts [1, 2, 1, 2] for round-robin 4x5: two tiers carry
more Byzantine than f_group=1). That is the mechanism the experiment quantifies
as well as the accuracy it measures.

Config (fixed unless overridden): 20 clients, f=6, 30 rounds, Dirichlet
non-IID alpha=0.5, 3 seeds, 10 classes, dim 64, 1 local epoch. Attacks:
none | negated (fixed) | adaptive (magnitude-aware, defense-aware).
Hierarchical variants: tier size 5 round-robin (f_group=1, f_root=0),
tier size 4 round-robin (f_group=0, f_root=1), and tier size 5 contiguous
(same budgets as the first, but clients are not reshuffled -- the
adversary-ordered case).

This is an EMPIRICAL simulation (synthetic data, single host, numpy), not a
proof and not a deployment-scale result. See the emitted `limitations`.
"""

from __future__ import annotations

import argparse
import json
import os
import subprocess
from datetime import datetime, timezone

import numpy as np

HERE = os.path.dirname(os.path.abspath(__file__))
REPO = os.path.abspath(os.path.join(HERE, "..", ".."))
ARTIFACT_DIR = os.path.join(REPO, "benchmarks", "artifacts", "adaptive_noniid")
HIER_HELPER = os.path.join(HERE, "bin", "hierarchical_krum_helper.exe")
FLAT_HELPER = os.path.join(REPO, "benchmarks", "cifar10_byzantine", "bin", "multikrum_helper.exe")

ALL_DEFENSES = ["fedavg", "trimmed_mean", "median", "flat_krum",
                "hier_g5_rr", "hier_g4_rr", "hier_g5_contig"]
HIER_SUFFIX = {"rr": "round_robin", "contig": "contiguous"}


def load_base_experiment():
    """Load experiment.py read-only: data/training/attack/aggregator plumbing is
    shared, never re-implemented, and experiment.py is never modified."""
    import importlib.util
    path = os.path.join(HERE, "experiment.py")
    spec = importlib.util.spec_from_file_location("_adaptive_noniid_base", path)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def ensure_helper(go: str = "go") -> str:
    """Build the hierarchical helper (and the pre-existing flat helper) if
    missing or older than their sources. Building is not editing."""
    os.makedirs(os.path.dirname(HIER_HELPER), exist_ok=True)
    targets = [
        (HIER_HELPER,
         os.path.join(REPO, "cmd", "hierarchical_krum_helper", "main.go"),
         [go, "build", "-o", HIER_HELPER, "./cmd/hierarchical_krum_helper"]),
        (FLAT_HELPER,
         os.path.join(REPO, "benchmarks", "cifar10_byzantine", "multikrum_helper", "main.go"),
         [go, "build", "-o", FLAT_HELPER, "./benchmarks/cifar10_byzantine/multikrum_helper"]),
    ]
    for out, src, cmd in targets:
        if not os.path.exists(out) or os.path.getmtime(out) < os.path.getmtime(src):
            print(f"  building {os.path.relpath(out, REPO)} ...", flush=True)
            subprocess.run(cmd, cwd=REPO, check=True)
    return HIER_HELPER


# ---------------------------------------------------------------------------
# Partition planning (mirrors internal/hierarchical_krum.go PlanHierarchicalGroups)
# ---------------------------------------------------------------------------

def plan_groups(n: int, group_size: int, partition: str, seed: int):
    """Return (assignment, group_sizes) where assignment[i] is the tier of
    input i. Mirrors the Go implementation exactly, including the shuffled
    order -> contiguous blocks mapping."""
    if n <= 0:
        raise ValueError("n must be positive")
    if group_size < 2:
        raise ValueError("group size must be >= 2")
    if partition not in ("contiguous", "round_robin", "shuffled"):
        raise ValueError(f"unknown partition {partition!r}")
    num_groups = (n + group_size - 1) // group_size
    assignment = [0] * n
    if partition == "round_robin":
        for i in range(n):
            assignment[i] = i % num_groups
    else:
        order = list(range(n))
        if partition == "shuffled":
            order = [int(x) for x in np.random.default_rng(seed).permutation(n)]
        tier_of_pos = [0] * n
        for g in range(num_groups):
            start = g * group_size
            end = min(start + group_size, n)
            for pos in range(start, end):
                tier_of_pos[pos] = g
        for pos, idx in enumerate(order):
            assignment[idx] = tier_of_pos[pos]
    sizes = [0] * num_groups
    for t in assignment:
        sizes[t] += 1
    return assignment, sizes


def max_byzantine_for_krum(n: int) -> int:
    """Largest f with n > 2f+2, i.e. floor((n-3)/2). Same rule as
    internal.MaxByzantineForKrum (not the 5/9 hva profile)."""
    return max(0, (n - 3) // 2)


def resolve_config(n_clients: int, group_size: int, partition: str, seed: int = 0) -> dict:
    """Resolve the largest feasible per-tier/root budgets for a config."""
    _, sizes = plan_groups(n_clients, group_size, partition, seed)
    n_groups = len(sizes)
    f_group = max_byzantine_for_krum(min(sizes))
    f_root = max_byzantine_for_krum(n_groups)
    m_group = max(1, min(sizes) - f_group - 2)
    m_root = max(1, n_groups - f_root - 2)
    return {
        "group_size": group_size,
        "partition": partition,
        "n_groups": n_groups,
        "group_sizes": sizes,
        "f_group": f_group,
        "f_root": f_root,
        "m_group": m_group,
        "m_root": m_root,
    }


def tier_diagnostics(n_clients: int, f: int, cfg: dict, seed: int) -> dict:
    """Exact per-round tier-Byzantine counts for this harness.

    experiment.py keeps the Byzantine slots fixed (the last f clients) in every
    round, and the partition for contiguous/round_robin does not depend on the
    round, so these counts hold for every round of every run. They are the
    runtime analogue of the Lean counterexample's per-tier composition check.
    """
    assignment, sizes = plan_groups(n_clients, cfg["group_size"], cfg["partition"], seed)
    byz_idx = list(range(n_clients - f, n_clients))
    tier_byz = [0] * len(sizes)
    for ci in byz_idx:
        tier_byz[assignment[ci]] += 1
    over = [t for t, c in enumerate(tier_byz) if c > cfg["f_group"]]
    return {
        "assignment": assignment,
        "tier_sizes": sizes,
        "tier_byz_counts": tier_byz,
        "over_budget_tiers": over,
        "n_over_budget_tiers": len(over),
        "rounds_with_over_budget": 1.0,  # byz slots are fixed every round
        "root_byz_tiers": sum(1 for c in tier_byz if c > 0),
        "f_group": cfg["f_group"],
        "f_root": cfg["f_root"],
    }


# ---------------------------------------------------------------------------
# Hierarchical aggregator (delegates to the Go helper)
# ---------------------------------------------------------------------------

def make_hier_agg(cfg: dict, helper: str):
    """Return aggregator(deltas, f, m) that calls the Go hierarchical helper.

    The helper is the repository's implementation (internal/
    hierarchical_krum.go); this wrapper only translates the (n, D) delta matrix
    to its JSON protocol. f/m from the harness are the flat-Krum ones and are
    intentionally ignored: the hierarchical budgets come from cfg."""
    calls = {"n": 0}

    def agg(deltas, f, m):
        req = {
            "updates": np.asarray(deltas, dtype=np.float64).tolist(),
            "group_size": cfg["group_size"],
            "partition": cfg["partition"],
            "seed": 0,
            "f_group": cfg["f_group"],
            "f_root": cfg["f_root"],
            "m_group": cfg["m_group"],
            "m_root": cfg["m_root"],
        }
        proc = subprocess.run(
            [helper], input=json.dumps(req).encode(), stdout=subprocess.PIPE,
            stderr=subprocess.PIPE, check=False,
        )
        if proc.returncode != 0:
            raise RuntimeError(
                f"hierarchical_krum_helper rc={proc.returncode}: "
                f"{proc.stderr.decode()[:300]}"
            )
        resp = json.loads(proc.stdout.decode())
        if not resp.get("ok"):
            raise RuntimeError(f"hierarchical_krum_helper error: {resp.get('error')}")
        calls["n"] += 1
        # The Go and Python partitioners must agree; catch divergence early.
        if resp["group_sizes"] != cfg["group_sizes"]:
            raise RuntimeError(
                f"Go group_sizes {resp['group_sizes']} != expected {cfg['group_sizes']}"
            )
        return np.asarray(resp["mean"], dtype=np.float64)

    agg.calls = calls
    return agg


# ---------------------------------------------------------------------------
# Driver
# ---------------------------------------------------------------------------

def build_aggregators(base, hier_cfgs, helper):
    """Return (aggregators, injected).

    Supports both experiment.py revisions:
      * new: make_aggregators(backend) + run_defense(aggregators=...) -- the
        hierarchical aggregators are injected into the map.
      * old: module-level AGGREGATORS dict -- the hierarchical entries are
        injected by replacing the module attribute (run_defense looks it up
        at call time).
    Neither path edits experiment.py.
    """
    import inspect

    if hasattr(base, "make_aggregators") and hasattr(base, "run_defense"):
        try:
            sig = inspect.signature(base.run_defense)
        except (TypeError, ValueError):
            sig = None
        if sig is not None and "aggregators" in sig.parameters:
            aggs = base.make_aggregators("go")
            for name, cfg in hier_cfgs.items():
                aggs[name] = make_hier_agg(cfg, helper)
            return aggs, True

    aggs = dict(base.AGGREGATORS)
    for name, cfg in hier_cfgs.items():
        aggs[name] = make_hier_agg(cfg, helper)
    base.AGGREGATORS = aggs
    return aggs, False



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
    ap.add_argument("--kappa", type=float, default=2.0)
    ap.add_argument("--clip-frac", type=float, default=2.5)
    ap.add_argument("--gamma", type=float, default=5.0)
    ap.add_argument("--alpha", type=float, default=0.5,
                    help="Dirichlet non-IID alpha (lower = more severe skew)")
    ap.add_argument("--defenses", default=None,
                    help="comma-separated subset of: " + ",".join(ALL_DEFENSES))
    ap.add_argument("--attacks", default="none,negated,adaptive")
    ap.add_argument("--out", default=ARTIFACT_DIR)
    ap.add_argument("--skip-build", action="store_true")
    args = ap.parse_args()

    base = load_base_experiment()
    n_clients = args.clients
    f = int(round(args.byz_frac * n_clients))

    if not args.skip_build:
        ensure_helper()

    names = args.defenses.split(",") if args.defenses else ALL_DEFENSES
    unknown = [n for n in names if n not in ALL_DEFENSES]
    if unknown:
        raise SystemExit(f"unknown defenses: {unknown}; choose from {ALL_DEFENSES}")

    # Aggregators: the repository's Go backends for the baselines, the NEW Go
    # hierarchical helper for the hierarchical variants.
    hier_cfgs = {}
    for name in names:
        if name.startswith("hier_"):
            _, gs, short = name.split("_")
            hier_cfgs[name] = resolve_config(n_clients, int(gs[1:]), HIER_SUFFIX[short])
    aggregators, injected = build_aggregators(base, hier_cfgs, HIER_HELPER)

    # Exact tier-Byzantine diagnostics per hierarchical variant (harness keeps
    # the Byzantine slots fixed, so these hold every round).
    hier_diag = {name: tier_diagnostics(n_clients, f, cfg, seed=0)
                 for name, cfg in hier_cfgs.items()}

    os.makedirs(args.out, exist_ok=True)
    results = []
    for defense in names:
        for attack in args.attacks.split(","):
            for seed in range(args.seeds):
                run_kwargs = dict(
                    defense=defense, attack=attack, dim=args.dim, n_classes=args.classes,
                    n_clients=n_clients, f=f, rounds=args.rounds, epochs=args.epochs,
                    lr=args.lr, batch_size=args.batch_size, seed=seed,
                    kappa=args.kappa, clip_frac=args.clip_frac, gamma=args.gamma,
                    alpha=args.alpha,
                )
                if injected:
                    run_kwargs["aggregators"] = aggregators
                import inspect as _inspect
                supported = _inspect.signature(base.run_defense).parameters
                run_kwargs = {k: v for k, v in run_kwargs.items() if k in supported}
                if "alpha" not in supported and args.alpha != 0.5:
                    raise SystemExit(
                        "this experiment.py has no alpha knob and its hardcoded alpha "
                        f"is not the requested {args.alpha}; refusing to silently change the non-IID severity"
                    )
                r = base.run_defense(**run_kwargs)
                if defense in hier_cfgs:
                    r["hier_config"] = hier_cfgs[defense]
                    r["hier_tier_diagnostics"] = hier_diag[defense]
                    r["hier_helper_calls"] = aggregators[defense].calls["n"]
                results.append(r)
                print(f"  {defense:16s} {attack:9s} seed={seed} "
                      f"final={r['final_accuracy']:.3f} best={r['best_accuracy']:.3f}", flush=True)

    # Summary per (defense, attack) over seeds.
    summary = {}
    for defense in names:
        for attack in args.attacks.split(","):
            rs = [x for x in results if x["defense"] == defense and x["attack"] == attack]
            if not rs:
                continue
            entry = {
                "final_mean": float(np.mean([x["final_accuracy"] for x in rs])),
                "final_std": float(np.std([x["final_accuracy"] for x in rs])),
                "best_mean": float(np.mean([x["best_accuracy"] for x in rs])),
                "n_seeds": len(rs),
                "final_per_seed": [float(x["final_accuracy"]) for x in rs],
            }
            if defense in hier_cfgs:
                d = hier_diag[defense]
                entry["hier"] = {
                    "group_size": hier_cfgs[defense]["group_size"],
                    "partition": hier_cfgs[defense]["partition"],
                    "n_groups": hier_cfgs[defense]["n_groups"],
                    "group_sizes": hier_cfgs[defense]["group_sizes"],
                    "f_group": hier_cfgs[defense]["f_group"],
                    "f_root": hier_cfgs[defense]["f_root"],
                    "m_group": hier_cfgs[defense]["m_group"],
                    "m_root": hier_cfgs[defense]["m_root"],
                    "tier_byz_counts": d["tier_byz_counts"],
                    "over_budget_tiers": d["over_budget_tiers"],
                    "n_over_budget_tiers": d["n_over_budget_tiers"],
                    "rounds_with_over_budget_frac": d["rounds_with_over_budget"],
                    "root_byz_tiers": d["root_byz_tiers"],
                    # Two-stage selection discards data: only m_root tier means
                    # (each itself m_group updates) reach the final mean.
                    "effective_updates_retained": hier_cfgs[defense]["m_root"] * hier_cfgs[defense]["m_group"],
                    "effective_retained_fraction": round(
                        hier_cfgs[defense]["m_root"] * hier_cfgs[defense]["m_group"] / n_clients, 4),
                }
            summary[f"{defense}/{attack}"] = entry

    # Headline deltas: hierarchical minus flat Krum, per attack (final accuracy).
    headline = {}
    for attack in args.attacks.split(","):
        def final(name):
            return summary.get(f"{name}/{attack}", {}).get("final_mean")
        row = {"flat_krum": final("flat_krum"), "fedavg": final("fedavg")}
        for variant in ("hier_g5_rr", "hier_g4_rr", "hier_g5_contig"):
            row[variant] = final(variant)
            if row[variant] is not None and row["flat_krum"] is not None:
                row[f"{variant}_minus_flat_krum"] = round(row[variant] - row["flat_krum"], 4)
        headline[attack] = row

    artifact = {
        "description": "Hierarchical Multi-Krum (per-tier Krum then root Krum, "
                       "internal/hierarchical_krum.go via a NEW helper binary) vs flat "
                       "Krum and classic defenses under adaptive non-IID attacks. "
                       "Synthetic single-host numpy simulation; all aggregators are the "
                       "repository's real Go implementations.",
        "config": {
            "dim": args.dim, "classes": args.classes, "clients": n_clients, "byz": f,
            "byz_frac": args.byz_frac, "rounds": args.rounds, "epochs": args.epochs,
            "lr": args.lr, "batch_size": args.batch_size, "seeds": args.seeds,
            "kappa": args.kappa, "clip_frac": args.clip_frac, "gamma": args.gamma,
            "alpha": args.alpha,
            "partition": f"Dirichlet non-IID (alpha={args.alpha})",
            "hierarchical_rule": "f_group/f_root = largest budgets satisfying n > 2f+2 "
                                 "at each level (floor((n-3)/2)), NOT the 5/9 hva profile",
            "byz_slots_fixed_per_round": True,
            "experiment_api": "aggregators-injection" if injected else "AGGREGATORS-monkeypatch",
            "alpha_configurable": "alpha" in __import__("inspect").signature(base.run_defense).parameters,
        },
        "hierarchical_variants": hier_cfgs,
        "hierarchical_tier_diagnostics": hier_diag,
        "summary": summary,
        "headline_delta_hier_minus_flat_krum": headline,
        "runs": results,
        "limitations": [
            "Synthetic Gaussian-clusters data + linear-softmax model, single host, numpy only (no torch/CIFAR).",
            "Adaptive attack assumes the attacker can estimate the honest update scale (round median norm).",
            "Hierarchical is a 2-level composition with the largest feasible per-level budgets under n > 2f+2; "
            "with n=20, f=6 this is f_group=1/f_root=0 for 4 tiers (or f_group=0/f_root=1 for 5 tiers), "
            "so it does NOT implement a 6-Byzantine-capable composition.",
            "Empirical simulation, not a proof; not a deployment-scale result. Absolute numbers depend on the synthetic setup.",
            "The Lean negative result (docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md) is about the credited-weight "
            "accounting rule; this experiment tests a different runtime composition and does not refute or "
            "confirm that theorem.",
        ],
        "generated_utc": datetime.now(timezone.utc).isoformat(),
    }

    out_json = os.path.join(args.out, "hierarchical_vs_flat.json")
    with open(out_json, "w") as fh:
        json.dump(artifact, fh, indent=2)

    import csv
    out_csv = os.path.join(args.out, "hierarchical_vs_flat.csv")
    with open(out_csv, "w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["defense", "attack", "final_mean", "final_std", "best_mean", "n_seeds",
                    "group_size", "partition", "f_group", "f_root", "n_groups",
                    "tier_byz_counts", "n_over_budget_tiers",
                    "rounds_with_over_budget_frac", "effective_updates_retained"])
        for key, v in summary.items():
            d, a = key.split("/")
            h = v.get("hier", {})
            w.writerow([d, a, round(v["final_mean"], 4), round(v["final_std"], 4),
                        round(v["best_mean"], 4), v["n_seeds"],
                        h.get("group_size", ""), h.get("partition", ""),
                        h.get("f_group", ""), h.get("f_root", ""), h.get("n_groups", ""),
                        ";".join(map(str, h["tier_byz_counts"])) if "tier_byz_counts" in h else "",
                        h.get("n_over_budget_tiers", ""),
                        "" if "rounds_with_over_budget_frac" not in h else h["rounds_with_over_budget_frac"],
                        h.get("effective_updates_retained", "")])

    print("\n=== SUMMARY (mean final accuracy over %d seeds) ===" % args.seeds)
    print(f"{'defense':18s} {'attack':10s} {'final':>8s} {'best':>8s}  notes")
    for key, v in summary.items():
        d, a = key.split("/")
        notes = ""
        if "hier" in v:
            h = v["hier"]
            notes = (f"gs={h['group_size']} {h['partition']} f_g={h['f_group']} f_r={h['f_root']}"
                     f" tier_byz={h['tier_byz_counts']} over_budget_tiers={h['n_over_budget_tiers']}")
        print(f"{d:18s} {a:10s} {v['final_mean']:8.3f} {v['best_mean']:8.3f}  {notes}")
    def fnum(v):
        return "  n/a" if v is None else f"{v:.3f}"

    print("\n=== headline: hierarchical minus flat Krum (final accuracy) ===")
    for attack, row in headline.items():
        parts = []
        for variant in ("hier_g5_rr", "hier_g4_rr", "hier_g5_contig"):
            if f"{variant}_minus_flat_krum" in row:
                parts.append(f"{variant}={row[f'{variant}_minus_flat_krum']:+.3f}")
        print(f"  {attack:10s} flat_krum={fnum(row['flat_krum'])} fedavg={fnum(row['fedavg'])} | "
              + " ".join(parts))
    print(f"\nartifacts: {out_json}\n         {out_csv}")


if __name__ == "__main__":
    main()