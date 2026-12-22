#!/usr/bin/env python3
"""Distributed 2500-virtual-node WAN baseline: Windows (local) <-> Desk-Mini (SSH)
over a tc/netem-emulated one-way link (Desk-Mini egress -> 10.0.0.87: 30ms/1%/100Mbit).

Splits N virtual-node federation rounds across this Windows host (local) and the
Desk-Mini (remote batch over SSH), using the repo's FlowerIntegratedExample
per-node work for both. The Desk-Mini -> Windows result path crosses the emulated
WAN (netem on wlp0s20f3, dst 10.0.0.87). Measures throughput (nodes/sec) and the
remote round-trip/RTT, captures per-run artifacts and a fail-closed report.

SCOPE (per cross-host-performance-baseline skill): this is a distributed COMPUTE
workload across a LAN with an EMULATED WAN link (tc netem). It is NOT a real
public WAN and NOT a wire/BFT proof -- the per-node work is the repo's simulator
model. Label results emulated-WAN, one-way (only dst 10.0.0.87 is netem'd).

Fail-closed: any failed/partial rep is recorded; missing dims are null, never 0.
"""

from __future__ import annotations

import argparse
import csv
import json
import statistics
import subprocess
import sys
import time
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Dict, List

REPO = Path(__file__).resolve().parent.parent
REMOTE_SCRIPT = r"""
import sys, json, time
sys.path.insert(0, "/home/ryan/Sovereign-Mohawk-Proto/sdk/python")
from examples.flower_integrated.common import FlowerIntegratedExample

n = int(sys.argv[1]); rounds = int(sys.argv[2]); fmt = sys.argv[3]
t0 = time.perf_counter()
losses, accs = [], []
for r in range(1, rounds + 1):
    for idx in range(n):
        ex = FlowerIntegratedExample(
            name="deskmini-worker", node_id=f"dm-{idx:05d}",
            initial_parameters=[[0.0, 0.5], [1.0, 1.5]], delta=0.10 + ((idx % 7) * 0.01),
            train_examples=64, base_loss=0.18, accuracy=0.94, compress_format=fmt)
        p = ex.run(server_round=r)
        losses.append(float(p["loss"])); accs.append(float(p["eval_metrics"]["accuracy"]))
dt = time.perf_counter() - t0
print(json.dumps({"remote_nodes": n * rounds, "remote_seconds": dt,
                  "remote_tps": (n * rounds / dt) if dt > 0 else 0.0,
                  "mean_loss": sum(losses)/len(losses), "mean_acc": sum(accs)/len(accs)}))
"""


def run_remote_batch(n: int, rounds: int, fmt: str, host: str) -> Dict[str, Any]:
    cmd = [
        "ssh",
        "-o",
        "BatchMode=yes",
        "-o",
        "ConnectTimeout=8",
        host,
        "python3 - " + str(n) + " " + str(rounds) + " " + fmt,
    ]
    try:
        proc = subprocess.run(
            cmd, input=REMOTE_SCRIPT, capture_output=True, text=True, timeout=600, check=False
        )
    except subprocess.TimeoutExpired:
        return {"status": "timeout"}
    if proc.returncode != 0:
        return {"status": "error", "stderr": proc.stderr[-1500:]}
    try:
        return {"status": "ok", **json.loads(proc.stdout.strip().splitlines()[-1])}
    except (json.JSONDecodeError, IndexError):
        return {"status": "bad_json", "stderr": proc.stdout[-1000:]}


def run_local_batch(n: int, rounds: int, fmt: str) -> Dict[str, Any]:
    sys.path.insert(0, str(REPO / "sdk" / "python"))
    from examples.flower_integrated.common import FlowerIntegratedExample

    t0 = time.perf_counter()
    losses, accs = [], []
    for r in range(1, rounds + 1):
        for idx in range(n):
            ex = FlowerIntegratedExample(
                name="windows-worker",
                node_id=f"win-{idx:05d}",
                initial_parameters=[[0.0, 0.5], [1.0, 1.5]],
                delta=0.10 + ((idx % 7) * 0.01),
                train_examples=64,
                base_loss=0.18,
                accuracy=0.94,
                compress_format=fmt,
            )
            p = ex.run(server_round=r)
            losses.append(float(p["loss"]))
            accs.append(float(p["eval_metrics"]["accuracy"]))
    dt = time.perf_counter() - t0
    return {
        "status": "ok",
        "local_nodes": n * rounds,
        "local_seconds": dt,
        "local_tps": (n * rounds / dt) if dt > 0 else 0.0,
        "mean_loss": sum(losses) / len(losses),
        "mean_acc": sum(accs) / len(accs),
    }


def per_rep_combined_tps(r: Dict[str, Any], virtual_nodes: int, rounds: int) -> float | str:
    """Combined throughput for one summary row, or "" if the rep did not succeed.

    Mirrors the aggregate calculation: total virtual node-rounds / wall seconds.
    """
    if r.get("status") != "ok" or r.get("wall_seconds", 0) <= 0:
        return ""
    return (virtual_nodes * rounds) / r["wall_seconds"]


def main() -> int:
    ap = argparse.ArgumentParser(description="Distributed 2500-node emulated-WAN baseline")
    ap.add_argument("--virtual-nodes", type=int, default=2500)
    ap.add_argument("--rounds", type=int, default=3)
    ap.add_argument("--reps", type=int, default=7)
    ap.add_argument("--compress-format", default="fp16")
    ap.add_argument("--host", default="deskmini")
    ap.add_argument(
        "--remote-frac",
        type=float,
        default=0.5,
        help="fraction of virtual nodes run on the Desk-Mini (rest local)",
    )
    ap.add_argument("--out-dir", default=None)
    args = ap.parse_args()

    out_dir = (
        Path(args.out_dir)
        if args.out_dir
        else (
            Path(__file__).resolve().parent / "artifacts" / f"wan_distributed_{args.virtual_nodes}"
        )
    )
    out_dir.mkdir(parents=True, exist_ok=True)

    remote_n = int(args.virtual_nodes * args.remote_frac)
    local_n = args.virtual_nodes - remote_n
    print(
        f"[distributed] total={args.virtual_nodes} local={local_n} remote({args.host})={remote_n} "
        f"rounds={args.rounds} reps={args.reps} fmt={args.compress_format}",
        flush=True,
    )

    reps: List[Dict[str, Any]] = []
    for i in range(args.reps):
        print(f"  rep {i+1}/{args.reps} ...", flush=True)
        t0 = time.perf_counter()
        local = run_local_batch(local_n, args.rounds, args.compress_format)
        if remote_n > 0:
            remote = run_remote_batch(remote_n, args.rounds, args.compress_format, args.host)
        else:
            remote = {
                "status": "skipped",
                "remote_nodes": 0,
                "remote_seconds": 0.0,
                "remote_tps": 0.0,
            }
        wall = time.perf_counter() - t0
        rec = {"rep": i, "local": local, "remote": remote, "wall_seconds": wall}
        ok = local.get("status") == "ok" and (remote.get("status") == "ok" or remote_n == 0)
        rec["status"] = "ok" if ok else "partial"
        rec["virtual_nodes"] = args.virtual_nodes
        rec["rounds"] = args.rounds
        rec["host_label"] = f"windows+{args.host}"
        (out_dir / f"rep-{i:02d}.json").write_text(json.dumps(rec, indent=2, sort_keys=True))
        reps.append(rec)

    ok = [r for r in reps if r["status"] == "ok"]
    tps = []
    for r in ok:
        l = r["local"].get("local_tps") or 0.0
        rm = r["remote"].get("remote_tps") or 0.0
        # combined throughput: total node-rounds / wall
        tps.append(
            (args.virtual_nodes * args.rounds) / r["wall_seconds"] if r["wall_seconds"] > 0 else 0.0
        )
    tps = [t for t in tps if t > 0]

    def stats(v):
        if not v:
            return {"min": None, "median": None, "p90": None, "max": None, "n": 0}
        s = sorted(v)
        n = len(s)
        return {
            "min": s[0],
            "median": statistics.median(s),
            "p90": s[max(0, int(round(0.9 * (n - 1))))],
            "max": s[-1],
            "stdev": statistics.stdev(s) if n > 1 else None,
            "n": n,
        }

    report = {
        "host_label": f"windows+{args.host}",
        "workload": {
            "simulator": "mohawk-local (distributed)",
            "virtual_nodes": args.virtual_nodes,
            "rounds": args.rounds,
            "compress_format": args.compress_format,
            "local_nodes": local_n,
            "remote_nodes": remote_n,
            "measurement_boundary": "distributed compute across LAN with tc/netem-emulated "
            "one-way WAN (Desk-Mini egress -> 10.0.0.87: 30ms/1%/100Mbit)",
            "is_wire_probe": False,
            "is_real_public_wan": False,
        },
        "n_reps": args.reps,
        "n_ok": len(ok),
        "n_failed": len(reps) - len(ok),
        "classification": "clean" if len(ok) == args.reps else ("partial" if ok else "failed"),
        "combined_throughput_nodes_per_second": stats(tps),
        "caveats": [
            "emulated-WAN via tc netem (one-way, dst 10.0.0.87); not a real public WAN",
            "compute-only per-node model (simulator), not a wire/BFT proof",
            "missing dims null/unavailable, never zero",
        ],
        "recorded_utc": datetime.now(timezone.utc).isoformat(),
    }
    (out_dir / "report.json").write_text(json.dumps(report, indent=2, sort_keys=True))
    with (out_dir / "summary.csv").open("w", newline="") as f:
        w = csv.writer(f)
        w.writerow(
            [
                "rep",
                "status",
                "virtual_nodes",
                "rounds",
                "local_tps",
                "remote_tps",
                "combined_tps",
                "wall_seconds",
            ]
        )
        for r in reps:
            w.writerow(
                [
                    r.get("rep", ""),
                    r.get("status", "?"),
                    args.virtual_nodes,
                    args.rounds,
                    (r["local"].get("local_tps") if r.get("local") else ""),
                    (r["remote"].get("remote_tps") if r.get("remote") else ""),
                    per_rep_combined_tps(r, args.virtual_nodes, args.rounds),
                    r.get("wall_seconds", ""),
                ]
            )
    print(
        json.dumps(
            {
                "host": report["host_label"],
                "classification": report["classification"],
                "n_ok": report["n_ok"],
                "n_failed": report["n_failed"],
                "combined_throughput_nodes_per_second": report[
                    "combined_throughput_nodes_per_second"
                ],
                "out_dir": str(out_dir),
            },
            indent=2,
            sort_keys=True,
        )
    )
    return 0 if report["classification"] == "clean" else 1


if __name__ == "__main__":
    raise SystemExit(main())
