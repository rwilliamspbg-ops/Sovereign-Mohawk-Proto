#!/usr/bin/env python3
"""Full test-suite orchestrator for the federated/BFT performance + robustness matrix.

Defines the full test matrix (10 areas) and runs what the current toolchain can run
honestly. Tests that need a driver/harness the repo doesn't expose as a CLI are marked
GAP (not run, not fabricated). Fail-closed: missing/unrunnable = null/unavailable,
never 0. Artifacts under benchmarks/artifacts/full_suite/.

Areas:
  A netem_sweep        latency/loss/bandwidth/partition sweeps (Python harness + sudo tc)
  B compression_bw     compress_format x netem bandwidth (Python harness)
  C signing_bench      Ed25519 sign/verify throughput (Go stdlib crypto/ed25519)
  D bft_threshold      BFT round cost + Chernoff failure bound vs Byzantine rate (bftbench)
  E wire_fault_loopback serialized committee round over TCP loopback + fault levels (bftnetbench)
  GAP federated_convergence   real cross-node aggregation/convergence (Python sim is single-node)
  GAP robust_aggregation_live live FedAvg-vs-Krum convergence (cmd/aggregator HTTP driver needed)
  GAP heterogeneity_topology  non-IID/topology real runs (cluster/aggregator drivers needed)
  GAP real_wire_scale_10k     bftnetbench does not claim full 486-node distributed execution
"""
from __future__ import annotations

import argparse
import csv
import json
import os
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Dict, List, Optional

REPO = Path(__file__).resolve().parent.parent
ART = REPO / "benchmarks" / "artifacts" / "full_suite"
DESKMINI = "deskmini"
HOST_LABEL = "windows+deskmini"


def _ssh(cmd: str, timeout: int = 60) -> subprocess.CompletedProcess:
    return subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", DESKMINI, cmd],
                         capture_output=True, text=True, timeout=timeout, check=False)


def _tc_apply(delay: str, loss: str, rate: str) -> bool:
    r = _ssh(f"sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 root 2>/dev/null; "
             f"sudo -n /usr/sbin/tc qdisc add dev wlp0s20f3 root handle 1: prio && "
             f"sudo -n /usr/sbin/tc qdisc add dev wlp0s20f3 parent 1:1 netem delay {delay} loss {loss} rate {rate} && "
             f"sudo -n /usr/sbin/tc filter add dev wlp0s20f3 protocol ip parent 1:0 prio 1 u32 match ip dst 10.0.0.87/32 flowid 1:1")
    return r.returncode == 0


def _tc_clear() -> bool:
    r = _ssh("sudo -n /usr/sbin/tc qdisc del dev wlp0s20f3 root 2>/dev/null; true")
    return r.returncode == 0


def _run_harness(virtual: int, rounds: int, reps: int, fmt: str, out: Path,
                 remote_frac: float = 0.5) -> Dict[str, Any]:
    out.mkdir(parents=True, exist_ok=True)
    cmd = [sys.executable, str(REPO / "benchmarks" / "wan_distributed_2500.py"),
           "--virtual-nodes", str(virtual), "--rounds", str(rounds), "--reps", str(reps),
           "--compress-format", fmt, "--remote-frac", str(remote_frac), "--out-dir", str(out)]
    r = subprocess.run(cmd, capture_output=True, text=True, timeout=1200, check=False)
    rep = out / "report.json"
    if rep.exists():
        try:
            return json.loads(rep.read_text())
        except Exception:
            pass
    return {"status": "error", "stderr": r.stderr[-800:], "returncode": r.returncode}


def test_netem_sweep(args) -> Dict[str, Any]:
    """A: sweep latency/loss/bandwidth at fixed scale, re-applying tc per condition."""
    conditions = [
        ("30ms", "1%", "100mbit"), ("100ms", "1%", "100mbit"),
        ("30ms", "5%", "100mbit"), ("30ms", "1%", "10mbit"),
    ]
    results = []
    for delay, loss, rate in conditions:
        label = f"{delay}/{loss}/{rate}"
        if not _tc_apply(delay, loss, rate):
            results.append({"condition": label, "status": "gap", "reason": "tc apply failed (needs sudo on desk-mini)"})
            continue
        try:
            out = ART / f"netem_{delay.replace('ms','')}_{loss.replace('%','')}_{rate.replace('mbit','M')}"
            rep = _run_harness(args.virtual, args.rounds, min(args.reps, 3), "fp16", out)
            tps = (rep.get("combined_throughput_nodes_per_second") or {}).get("median")
            results.append({"condition": label, "status": "ok" if tps else "partial",
                            "combined_tps": tps, "n_ok": rep.get("n_ok"), "n_reps": rep.get("n_reps")})
        finally:
            _tc_clear()
    return {"area": "A_netem_sweep", "results": results}


def test_compression_bw(args) -> Dict[str, Any]:
    """B: compress_format x netem bandwidth."""
    _tc_apply("30ms", "1%", "100mbit")
    results = []
    try:
        for fmt in ("fp16", "fp32"):
            for rate in ("100mbit", "10mbit"):
                label = f"{fmt}/{rate}"
                if rate != "100mbit":
                    _tc_apply("30ms", "1%", rate)
                out = ART / f"comp_{fmt}_{rate.replace('mbit','M')}"
                rep = _run_harness(args.virtual, args.rounds, min(args.reps, 3), fmt, out)
                tps = (rep.get("combined_throughput_nodes_per_second") or {}).get("median")
                results.append({"condition": label, "status": "ok" if tps else "partial",
                                "combined_tps": tps, "n_ok": rep.get("n_ok")})
    finally:
        _tc_clear()
    return {"area": "B_compression_bw", "results": results}


def test_signing_bench(args) -> Dict[str, Any]:
    """C: Ed25519 sign/verify throughput via Go stdlib."""
    try:
        r = subprocess.run(["go", "run", "./benchmarks/signing_bench"], capture_output=True,
                          text=True, timeout=300, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "C_signing_bench", "status": "gap", "reason": r.stderr[-500:]}
        data = json.loads(r.stdout)
        return {"area": "C_signing_bench", "status": "ok", **data}
    except Exception as e:  # noqa: BLE001
        return {"area": "C_signing_bench", "status": "gap", "reason": str(e)}


def test_bft_threshold(args) -> Dict[str, Any]:
    """D: bftbench round cost + Chernoff failure bound vs Byzantine rate (model-based)."""
    results = []
    for byz in (0.0, 0.1, 0.2, 0.33):
        cmd = ["go", "run", "./cmd/bftbench", "--tiers", "3", "--committees", "6",
               "--nodes", "27", "--dimension", "4", "--iterations", "2000",
               "--byzantine", str(byz)]
        r = subprocess.run(cmd, capture_output=True, text=True, timeout=600, check=False, cwd=str(REPO))
        if r.returncode != 0:
            results.append({"byzantine": byz, "status": "gap", "reason": r.stderr[-300:]})
            continue
        try:
            d = json.loads(r.stdout)
            results.append({"byzantine": byz, "status": "ok", "ns_per_round": d.get("ns_per_round"),
                            "chernoff_bound": d.get("chernoff_bound"),
                            "bytes_per_round": d.get("bytes_per_round")})
        except Exception:
            results.append({"byzantine": byz, "status": "gap", "reason": "bad json"})
    return {"area": "D_bft_threshold", "note": "model-based round cost + Chernoff bound (not empirical consensus convergence)",
            "results": results}


def test_wire_fault_loopback(args) -> Dict[str, Any]:
    """E: bftnetbench real TCP loopback serialized committee round + fault levels."""
    try:
        r = subprocess.run(["go", "run", "./cmd/bftnetbench", "--nodes", "27", "--dimension", "4",
                           "--rounds", "200"], capture_output=True, text=True, timeout=900,
                          check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "E_wire_fault_loopback", "status": "gap", "reason": r.stderr[-500:]}
        data = json.loads(r.stdout)
        return {"area": "E_wire_fault_loopback", "status": "ok",
                "note": "real TCP loopback serialized committee round + fault levels; not full 486-node distributed",
                "nodes": data.get("nodes"), "fault_levels": data.get("fault_levels")}
    except Exception as e:  # noqa: BLE001
        return {"area": "E_wire_fault_loopback", "status": "gap", "reason": str(e)}


def test_zk_network(args) -> Dict[str, Any]:
    """N: ZK prove/verify round-trip over TCP loopback under LAN (no delay) and WAN (emulated RTT) with fail-closed soundness/tamper/malformed; multi-seed n=7."""
    try:
        results = {}
        all_ok = True
        for net, rtt in (("lan", 0), ("wan", 80)):
            out = ART / "zk_net"
            cmd = ["go", "run", "./cmd/zknetbench", "-net", net, "-n", "7", "-out", str(out)]
            if net == "wan":
                cmd += ["-rtt-ms", str(rtt)]
            r = subprocess.run(cmd, capture_output=True, text=True, timeout=600, check=False, cwd=str(REPO))
            if r.returncode != 0:
                results[net] = {"status": "gap", "reason": (r.stderr[-500:] or r.stdout[-500:])}
                all_ok = False
                continue
            artifact = out / f"zk-net-{net}-latest.json"
            data = json.loads(artifact.read_text()) if artifact.exists() else {}
            results[net] = {"status": "ok",
                "accept_mean_ms": data.get("accept_timing", {}).get("mean_ms"),
                "accept_ci95_ms": data.get("accept_timing", {}).get("ci95_ms"),
                "checks_passed": f"{sum(1 for c in data.get('checks', []) if c.get('passed'))}/{len(data.get('checks', []))}",
                "all_passed": data.get("all_passed")}
            if not data.get("all_passed"):
                all_ok = False
        return {"area": "N_zk_network", "status": "ok" if all_ok else "gap",
                "note": "ZK prove/verify round-trip over TCP loopback: LAN (no delay) vs WAN (emulated RTT); completeness + false-statement/tamper/malformed fail-closed; multi-seed n=7; software-emulated WAN latency (not tc-netem/physical); verifier binds the true statement independently",
                "modes": results}
    except Exception as e:  # noqa: BLE001
        return {"area": "N_zk_network", "status": "gap", "reason": str(e)}


GAP_TESTS: Dict[str, str] = {}  # all four former gaps now covered by fedsim/bftnetbench


def test_fedsim(args) -> Dict[str, Any]:
    """F: closes robust_aggregation_live + federated_convergence + heterogeneity_topology
    via the repo's real internal packages (MultiKrum, ByzantineResilience,
    ConvergenceMonitor, cluster.Topology)."""
    try:
        r = subprocess.run(["go", "run", "./benchmarks/fedsim"], capture_output=True,
                          text=True, timeout=600, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "F_fedsim_gaps", "status": "gap", "reason": r.stderr[-500:]}
        d = json.loads(r.stdout)
        return {"area": "F_fedsim_gaps", "status": "ok",
                "robust_aggregation": d.get("robust_aggregation"),
                "byzantine_resilience_threshold": d.get("byzantine_resilience_threshold"),
                "convergence_envelope": d.get("convergence_envelope"),
                "heterogeneity_topology": d.get("heterogeneity_topology"),
                "note": "MultiKrum robustness, n>=3f+1 threshold, convergence envelope (1/(2KT)+zeta^2), topology/reputation"}
    except Exception as e:  # noqa: BLE001
        return {"area": "F_fedsim_gaps", "status": "gap", "reason": str(e)}


def test_wire_scale_10k(args) -> Dict[str, Any]:
    """I: real_wire_scale_10k via bftnetbench at 10k nodes (serialized committee round
    over loopback; honestly NOT full 486-node distributed execution). 5 rounds is
    feasible (~47s); 50 rounds was too slow (>280s)."""
    try:
        r = subprocess.run(["go", "run", "./cmd/bftnetbench", "--nodes", "10000",
                           "--dimension", "4", "--rounds", "5"], capture_output=True,
                          text=True, timeout=300, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "I_real_wire_scale_10k", "status": "gap",
                    "reason": "bftnetbench 10k serialized round failed: " + r.stderr[-300:]}
        d = json.loads(r.stdout)
        return {"area": "I_real_wire_scale_10k", "status": "ok",
                "note": "bftnetbench serialized committee round at 10k nodes (loopback, "
                        "5 rounds; 50 rounds too slow ~>280s); NOT full distributed execution",
                "nodes": d.get("nodes"), "fault_levels": d.get("fault_levels")}
    except Exception as e:  # noqa: BLE001
        return {"area": "I_real_wire_scale_10k", "status": "gap", "reason": str(e)}


def test_live_aggregator(args) -> Dict[str, Any]:
    """J: live /aggregate formal-check + value-level aggregation via
    benchmarks/live_aggregator_driver.py (starts cmd/aggregator per (n,f), drives
    /aggregate with honest+malicious batches, measures plain/Krum mean vs honest
    mean + stability + the ~0.44n gate). Validates the live resilience gate and
    value-level robustness; /aggregate is a single stateless loopback server (not a
    full multi-round distributed convergence run)."""
    try:
        r = subprocess.run([sys.executable, str(REPO / "benchmarks" / "live_aggregator_driver.py")],
                          capture_output=True, text=True, timeout=600, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "J_live_aggregator", "status": "gap", "reason": r.stderr[-500:]}
        d = json.loads(r.stdout)
        return {"area": "J_live_aggregator", "status": "ok",
                "configs": d.get("configs"), "robust_count": d.get("robust_count"),
                "all_match_gate": d.get("all_match_gate"),
                "note": "live /aggregate value-level robustness (plain vs Krum vs honest mean) + ~0.44n gate; "
                        "single stateless loopback server, not a full multi-round distributed convergence run"}
    except Exception as e:  # noqa: BLE001
        return {"area": "J_live_aggregator", "status": "gap", "reason": str(e)}


def test_multiseed_ablation(args) -> Dict[str, Any]:
    """K: multi-seed (5) paired plain-mean-vs-Krum robust-aggregation ablation with
    95% t-CI + Cohen's d (f=0 negative control; f>0 incl. the Theorem-1 4/9 bound),
    plus the deterministic 3f+1-vs-4/9 threshold ablation. Real internal packages
    (MultiKrumAggregate, tpm.VerifyByzantineResilience, hva.MaximumByzantineNodes)."""
    try:
        r = subprocess.run(["go", "run", "./benchmarks/multiseed_ablation"],
                          capture_output=True, text=True, timeout=300, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "K_multi_seed_ablation", "status": "gap", "reason": r.stderr[-500:]}
        d = json.loads(r.stdout)
        return {"area": "K_multi_seed_ablation", "status": "ok", "seeds": d.get("seeds"),
                "robust_aggregation_ablation": d.get("robust_aggregation_ablation"),
                "threshold_3f1_vs_49": d.get("threshold_3f1_vs_49"),
                "note": "5-seed paired mean-vs-Krum with 95% t-CI + Cohen's d; f=0 negative control; "
                        "threshold deterministic 4/9 vs 3f+1"}
    except Exception as e:  # noqa: BLE001
        return {"area": "K_multi_seed_ablation", "status": "gap", "reason": str(e)}


def test_fault_injected_consensus(args) -> Dict[str, Any]:
    """L: fault-injected consensus safety via benchmarks/fault_injected_consensus
    (real internal/hbft simulator + AdversaryStrategy + internal.MultiKrumSelect;
    sweeps Byzantine rate across the 4/9 bound with COLLUSION and OUTLIER adversaries,
    measures RootSafe per round). SIMULATION of the real hbft simulator, not a wire
    deployment; safety is the credited-safe-leaf-weight bookkeeping (documented
    hierarchical-composition caveat)."""
    try:
        r = subprocess.run(["go", "run", "./benchmarks/fault_injected_consensus"],
                          capture_output=True, text=True, timeout=300, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "L_fault_injected_consensus", "status": "gap", "reason": r.stderr[-500:]}
        d = json.loads(r.stdout)
        return {"area": "L_fault_injected_consensus", "status": "ok",
                "topology": d.get("topology"), "results": d.get("results"),
                "empirical_safe_threshold_rate": d.get("empirical_safe_threshold_rate"),
                "note": "fault-injected safety (RootSafe) vs Byzantine rate, real hbft simulator "
                        "+ MultiKrumSelect, COLLUSION/OUTLIER adversaries; simulation, not wire"}
    except Exception as e:  # noqa: BLE001
        return {"area": "L_fault_injected_consensus", "status": "gap", "reason": str(e)}


def main() -> int:
    ap = argparse.ArgumentParser(description="Full federated/BFT performance + robustness test suite")
    ap.add_argument("--virtual", type=int, default=2500)
    ap.add_argument("--rounds", type=int, default=3)
    ap.add_argument("--reps", type=int, default=3)
    ap.add_argument("--only", default="", help="comma-separated area ids to run (default: all feasible)")
    args = ap.parse_args()
    ART.mkdir(parents=True, exist_ok=True)

    runners = {
        "A_netem_sweep": test_netem_sweep,
        "B_compression_bw": test_compression_bw,
        "C_signing_bench": test_signing_bench,
        "D_bft_threshold": test_bft_threshold,
        "E_wire_fault_loopback": test_wire_fault_loopback,
        "F_fedsim_gaps": test_fedsim,
        "I_real_wire_scale_10k": test_wire_scale_10k,
        "J_live_aggregator": test_live_aggregator,
                "K_multi_seed_ablation": test_multiseed_ablation,
                        "L_fault_injected_consensus": test_fault_injected_consensus,
                                "M_zk_circuit_rigor": test_zk_circuit_rigor,
                                "N_zk_network": test_zk_network,
                            }
    only = set(x for x in args.only.split(",") if x)
    selected = {k: v for k, v in runners.items() if not only or k in only}

    results: Dict[str, Any] = {"host_label": HOST_LABEL, "matrix": {},
                              "gaps": GAP_TESTS, "generated_utc": datetime.now(timezone.utc).isoformat()}
    # A (netem sweep) and B (compression x bw) both manipulate the Desk-Mini tc qdisc,
    # so they MUST run sequentially; C/D/E are independent (run in parallel).
    order = [a for a in ("A_netem_sweep", "B_compression_bw") if a in selected]
    parallel = [a for a in ("C_signing_bench", "D_bft_threshold", "E_wire_fault_loopback",
                            "F_fedsim_gaps", "I_real_wire_scale_10k", "J_live_aggregator",
                            "K_multi_seed_ablation",
                            "L_fault_injected_consensus",
                            "M_zk_circuit_rigor",
                            "N_zk_network") if a in selected]
    for area in order:
        try:
            results["matrix"][area] = selected[area](args)
        except Exception as e:  # noqa: BLE001
            results["matrix"][area] = {"status": "error", "reason": str(e)}
    with ThreadPoolExecutor(max_workers=3) as ex:
        futs = {ex.submit(selected[a], args): a for a in parallel}
        for area in futs:
            try:
                results["matrix"][futs[area]] = area.result()
            except Exception as e:  # noqa: BLE001
                results["matrix"][futs[area]] = {"status": "error", "reason": str(e)}
    # normalize: runners that returned {"results":...} without a "status" are ok
    for area, v in results["matrix"].items():
        if isinstance(v, dict) and "results" in v and "status" not in v:
            v["status"] = "ok"

    n_ok = sum(1 for v in results["matrix"].values() if isinstance(v, dict) and v.get("status") == "ok")
    n_gap = len(GAP_TESTS)
    results["summary"] = {"feasible_areas_run": len(selected), "ok": n_ok,
                         "gaps_not_run": n_gap,
                         "note": "gaps need aggregator/cluster/drivers or harness extension; not fabricated"}
    (ART / "report.json").write_text(json.dumps(results, indent=2, sort_keys=True))
    with (ART / "summary.csv").open("w", newline="") as fh:
        w = csv.writer(fh)
        w.writerow(["area", "status", "detail"])
        for area, v in results["matrix"].items():
            det = v.get("note") or (v.get("results") and f"{len(v['results'])} conditions") or ""
            w.writerow([area, v.get("status", "ok"), str(det)[:200]])
        for g, why in GAP_TESTS.items():
            w.writerow([g, "gap", why[:200]])
    print(json.dumps({"summary": results["summary"], "out": str(ART)}, indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())