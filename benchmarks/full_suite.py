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

Status is assertion-driven, never exit-code-driven: an area is "ok" only when
its inner assertions pass (e.g. fault level "none" completes every round,
every A/B condition has all reps ok, J matches the gate with the expected
robust count). A driver that merely ran is "partial"/"gap", and main() exits
nonzero unless every selected area is ok (or --allow-partial is passed).

Per-rep retention/variance: A/B conditions keep each harness rep-XX.json and
emit per_rep + variance (min/median/p90/max/stdev/n) via summarize_variance();
M/N timing blocks retain samples_ms and emit timing_variance/variance. Areas
that only produce a single run or aggregate counts (C/D/E/F/I/J/L/K) do not
claim variance (driver-emission gap, not zero).

Snapshot metadata: report.json and summary.csv carry the committing commit SHA,
commit_source, snapshot_max_age_hours and stale_after_utc (schema
full-suite-snapshot-v2); summary.csv gets a _snapshot row when that schema is
present. Commit resolution is --commit > $SMP_BENCH_COMMIT > git rev-parse HEAD.
"""
from __future__ import annotations

import argparse
import csv
import json
import math
import os
import re
import shlex
import shutil
import statistics
import subprocess
import sys
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from pathlib import Path
from typing import Any, Dict, Iterable, List, Optional

REPO = Path(__file__).resolve().parent.parent
ART = REPO / "benchmarks" / "artifacts" / "full_suite"
# LAN/tc targeting is operator-supplied, never hardcoded: areas A/B refuse to
# run (status "gap") unless --allow-tc plus host/interface/destination are set
# via flags or SMP_BENCH_SSH_HOST / SMP_BENCH_TC_INTERFACE / SMP_BENCH_TC_DST.
_TC_PARAM = re.compile(r"^[0-9]+(ms|%|mbit)$")


def _ssh(host: str, cmd: str, timeout: int = 60) -> subprocess.CompletedProcess:
    return subprocess.run(["ssh", "-o", "BatchMode=yes", "-o", "ConnectTimeout=8", host, cmd],
                         capture_output=True, text=True, timeout=timeout, check=False)


def _tc_configured(args) -> bool:
    """sudo tc is opt-in only: explicit --allow-tc plus a named target."""
    return bool(getattr(args, "allow_tc", False) and args.ssh_host
                and args.tc_interface and args.tc_dst)


def _tc_apply(args, delay: str, loss: str, rate: str) -> bool:
    if not _tc_configured(args):
        return False
    if not all(_TC_PARAM.match(x) for x in (delay, loss, rate)):
        return False
    dev, dst = shlex.quote(args.tc_interface), shlex.quote(args.tc_dst)
    r = _ssh(args.ssh_host,
             f"sudo -n /usr/sbin/tc qdisc del dev {dev} root 2>/dev/null; "
             f"sudo -n /usr/sbin/tc qdisc add dev {dev} root handle 1: prio && "
             f"sudo -n /usr/sbin/tc qdisc add dev {dev} parent 1:1 netem delay {delay} loss {loss} rate {rate} && "
             f"sudo -n /usr/sbin/tc filter add dev {dev} protocol ip parent 1:0 prio 1 u32 match ip dst {dst} flowid 1:1")
    return r.returncode == 0


def _tc_clear(args) -> bool:
    if not _tc_configured(args):
        return False
    dev = shlex.quote(args.tc_interface)
    r = _ssh(args.ssh_host, f"sudo -n /usr/sbin/tc qdisc del dev {dev} root 2>/dev/null; true")
    return r.returncode == 0


def sanitize(obj: Any) -> Any:
    """Strict-JSON-safe copy: NaN/Inf -> None, hostname fields dropped."""
    if isinstance(obj, dict):
        return {k: sanitize(v) for k, v in obj.items() if k != "hostname"}
    if isinstance(obj, list):
        return [sanitize(v) for v in obj]
    if isinstance(obj, float) and not math.isfinite(obj):
        return None
    return obj


def render_summary_rows(results: Dict[str, Any]) -> list[list[str]]:
    """Single source of truth for the committed ``summary.csv``.

    The harness writes ``summary.csv`` from this function, and
    ``scripts/ci/check_benchmark_evidence.py`` regenerates the same rows from
    ``report.json`` to prove the committed summary was generated, not hand-copied.
    Change the summary format here and only here.
    """
    rows: list[list[str]] = [["area", "status", "detail"]]
    if results.get("snapshot_schema"):
        # Commit SHA + staleness expectation ride along in summary.csv so the
        # curated snapshot is traceable without opening report.json.
        rows.append([
            "_snapshot",
            f"commit={results.get('commit') or '<unknown>'} "
            f"({results.get('commit_source', 'unknown')})",
            f"generated_utc={results.get('generated_utc', '')} "
            f"max_age_hours={results.get('snapshot_max_age_hours', '')} "
            f"stale_after_utc={results.get('stale_after_utc', '')}",
        ])
    for area, v in results.get("matrix", {}).items():
        det = v.get("note") or (v.get("results") and f"{len(v['results'])} conditions") or ""
        rows.append([area, v.get("status", "gap"), str(det)[:200]])
    for g, why in GAP_TESTS.items():
        rows.append([g, "gap", why[:200]])
    return rows


def _finite(x: Any) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool) and math.isfinite(x)


DEFAULT_SNAPSHOT_MAX_AGE_HOURS = 24.0
SNAPSHOT_SCHEMA = "full-suite-snapshot-v2"


def summarize_variance(values: Iterable[float]) -> Dict[str, Optional[float]]:
    """min/median/p90/max/stdev/n for repeated measurements.

    Empty input -> n=0 with every statistic None (never fabricate 0). A single
    value has an undefined stdev -> None. p90 uses the same nearest-rank index
    as the WAN driver: ``sorted[int(round(0.9 * (n - 1)))]``.
    """
    xs = sorted(float(x) for x in values if _finite(x))
    if not xs:
        return {"n": 0, "min": None, "median": None, "p90": None,
                "max": None, "stdev": None}
    n = len(xs)
    return {
        "n": n,
        "min": xs[0],
        "median": statistics.median(xs),
        "p90": xs[max(0, int(round(0.9 * (n - 1))))],
        "max": xs[-1],
        "stdev": statistics.stdev(xs) if n > 1 else None,
    }


def assess_conditions(results: List[Dict[str, Any]], expected_reps: int) -> str:
    """A/B: ok only if every condition is ok with all reps present."""
    if not results:
        return "gap"
    if all(r.get("status") == "ok" and r.get("n_ok") == expected_reps
           and _finite(r.get("combined_tps")) and r["combined_tps"] > 0
           for r in results):
        return "ok"
    return "partial"


def assess_fault_levels(levels: Any) -> str:
    """E/I: ok only if fault level 'none' completes every round."""
    if not isinstance(levels, list) or not levels:
        return "gap"
    none = [x for x in levels if isinstance(x, dict) and x.get("fault") == "none"]
    if len(none) != 1:
        return "gap"
    x = none[0]
    rounds, ok_rounds = x.get("rounds"), x.get("successful_rounds")
    if isinstance(rounds, int) and rounds > 0 and ok_rounds == rounds \
            and x.get("failed_rounds") == 0:
        return "ok"
    return "partial"


def assess_robust_rows(rows: Any) -> str:
    """F/K: every f>0 row robust (f=0 is the negative control)."""
    if not isinstance(rows, list) or not rows:
        return "gap"
    pos = [r for r in rows if isinstance(r, dict) and (r.get("f") or 0) > 0]
    if pos and all(r.get("robust") is True
                   and r.get("krum_selected_malicious", 0) == 0 for r in pos):
        return "ok"
    return "partial"


def assess_live_aggregator(d: Dict[str, Any]) -> str:
    """J: gate matches everywhere and robust count is exactly the f>0,
    within-gate configs (no duplicate/inflated count)."""
    configs = d.get("configs")
    if not isinstance(configs, list) or not configs:
        return "gap"
    expected = [c for c in configs if (c.get("f") or 0) > 0
                and not c.get("expected_blocks_above_gate")]
    if (d.get("all_match_gate") is True
            and d.get("robust_count") == len(expected)
            and all(c.get("robust") is True for c in expected)
            and all(c.get("matches_gate") is True for c in configs)):
        return "ok"
    return "partial"


ZK_NET_EXPECTED_CHECKS = {
    "completeness_true_accepts",
    "soundness_false_statement_over_wire",
    "soundness_tampered_over_wire",
    "fail_closed_truncated_over_wire",
    "fail_closed_garbage_over_wire",
    "fail_closed_oversized_length_prefix",
}


def _as_dict(x: Any) -> Dict[str, Any]:
    return x if isinstance(x, dict) else {}


def _variance_from_samples(data: Dict[str, Any], key: str) -> Dict[str, Optional[float]]:
    """summarize_variance() over a timing block's samples_ms, if present."""
    return summarize_variance(_as_dict(data.get(key)).get("samples_ms") or [])


def _checks_ok(checks: Any, expected: set) -> bool:
    """All expected checks present by name and every entry a passed dict.
    Malformed entries (non-dict, missing name) fail, never raise."""
    if not isinstance(checks, list) or not checks:
        return False
    if not all(isinstance(c, dict) for c in checks):
        return False
    names = {c.get("name") for c in checks}
    return expected <= names and all(c.get("passed") is True for c in checks)


def _timing_ok(t: Any, expected_n: int) -> bool:
    t = _as_dict(t)
    return (t.get("n") == expected_n and _finite(t.get("mean_ms"))
            and t["mean_ms"] >= 0)


def assess_zk_network_mode(data: Any, net: str, rtt_ms: float,
                           expected_n: int = 7) -> str:
    """N per-mode: ok only if the artifact matches the requested mode and
    every inner assertion passed. Exit code 0 alone is never ok (#696:
    a missing artifact / all_passed=false / 0/0 checks still showed ok).
    Malformed shapes are partial/gap, never an exception."""
    if not isinstance(data, dict) or not data:
        return "gap"
    if (data.get("net") == net
            and data.get("rtt_ms") == rtt_ms
            and data.get("all_passed") is True
            and _checks_ok(data.get("checks"), ZK_NET_EXPECTED_CHECKS)
            and _timing_ok(data.get("accept_timing"), expected_n)
            and _timing_ok(data.get("prove_timing"), expected_n)
            and _timing_ok(data.get("end_to_end_timing"), expected_n)
            and bool(data.get("timing_scope"))):
        return "ok"
    return "partial"


ZK_RIGOR_EXPECTED_CHECKS = {
    "completeness_valid_proof_true_statement",
    "soundness_false_statement_ModelHashAfter",
    "soundness_false_statement_GradNormBound",
    "soundness_false_statement_DPEpsilon",
    "soundness_tampered_proof",
    "fail_closed_truncated_proof",
    "fail_closed_wrong_magic",
    "fail_closed_wrong_version",
    "fail_closed_empty",
}


def assess_zk_rigor(data: Any, expected_n: int = 7) -> str:
    """M: same assertion-driven rule as N — every expected soundness check
    present and passed (a dropped check cannot hide behind all_passed),
    prove/verify timings at the expected repetition count. Malformed
    shapes are partial/gap, never an exception."""
    if not isinstance(data, dict) or not data:
        return "gap"
    if (data.get("all_passed") is True
            and _checks_ok(data.get("soundness"), ZK_RIGOR_EXPECTED_CHECKS)
            and _timing_ok(data.get("prove"), expected_n)
            and _timing_ok(data.get("verify"), expected_n)):
        return "ok"
    return "partial"


def _fresh_artifact(path: Path) -> None:
    """Delete any pre-existing artifact before running its bench, so a
    run that exits 0 without writing (or fails to write) can never be
    assessed against a stale file (stale-artifact hole left by #706)."""
    try:
        path.unlink()
    except FileNotFoundError:
        pass


def _run_harness(virtual: int, rounds: int, reps: int, fmt: str, out: Path,
                 remote_frac: float = 0.5) -> Dict[str, Any]:
    # Remove any previous per-rep files so a shorter/newer run cannot be
    # assessed against stale rep-XX.json (same stale-artifact rule as #706).
    if out.exists():
        shutil.rmtree(out, ignore_errors=True)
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


def _rep_combined_tps(rec: Dict[str, Any], virtual_nodes: int,
                       rounds: int) -> Optional[float]:
    """Per-rep combined throughput (virtual node-rounds / wall seconds).

    Mirrors the WAN driver's aggregate formula. Non-ok reps and non-positive
    walls yield None (never a fabricated 0), so variance is over valid reps only.
    """
    if rec.get("status") != "ok":
        return None
    wall = rec.get("wall_seconds")
    if not _finite(wall) or wall <= 0:
        return None
    return (virtual_nodes * rounds) / wall


def _load_rep_records(out: Path) -> List[Dict[str, Any]]:
    """Load the harness's per-rep JSON records in rep order."""
    reps: List[Dict[str, Any]] = []
    for p in sorted(out.glob("rep-*.json")):
        try:
            reps.append(json.loads(p.read_text(encoding="utf-8")))
        except Exception:  # noqa: BLE001
            continue
    return reps


def _ab_condition(out: Path, report: Dict[str, Any], args: Any, label: str,
                  expected_reps: int) -> Dict[str, Any]:
    """Build one A/B condition with per-rep retention and variance.

    The harness writes ``report.json`` (aggregates) plus one ``rep-XX.json``
    per repetition. Emitting only the aggregate hides a slow tail or one bad
    rep, so the full-suite matrix keeps the individual reps and
    min/median/p90/max/stdev.
    """
    reps = _load_rep_records(out)
    per_rep: List[Dict[str, Any]] = []
    values: List[float] = []
    for r in reps:
        tps = _rep_combined_tps(r, args.virtual, args.rounds)
        per_rep.append({"rep": r.get("rep"), "status": r.get("status"),
                        "combined_tps": tps, "wall_seconds": r.get("wall_seconds")})
        if tps is not None:
            values.append(tps)
    stats = report.get("combined_throughput_nodes_per_second") or {}
    median = stats.get("median")
    ok = (_finite(median) and median > 0
          and len(reps) == expected_reps
          and all(r.get("status") == "ok" for r in reps))
    return {
        "condition": label,
        "status": "ok" if ok else "partial",
        "combined_tps": median,
        "n_ok": report.get("n_ok"),
        "n_reps": report.get("n_reps"),
        "per_rep": per_rep,
        "variance": summarize_variance(values),
    }


def test_netem_sweep(args) -> Dict[str, Any]:
    """A: sweep latency/loss/bandwidth at fixed scale, re-applying tc per condition."""
    conditions = [
        ("30ms", "1%", "100mbit"), ("100ms", "1%", "100mbit"),
        ("30ms", "5%", "100mbit"), ("30ms", "1%", "10mbit"),
    ]
    results = []
    for delay, loss, rate in conditions:
        label = f"{delay}/{loss}/{rate}"
        if not _tc_apply(args, delay, loss, rate):
            results.append({"condition": label, "status": "gap", "reason": "tc not applied: pass --allow-tc with --ssh-host/--tc-interface/--tc-dst (sudo tc is opt-in, never hardcoded)"})
            continue
        try:
            out = ART / f"netem_{delay.replace('ms','')}_{loss.replace('%','')}_{rate.replace('mbit','M')}"
            rep = _run_harness(args.virtual, args.rounds, min(args.reps, 3), "fp16", out)
            results.append(_ab_condition(out, rep, args, label, min(args.reps, 3)))
        finally:
            _tc_clear(args)
    return {"area": "A_netem_sweep",
            "status": assess_conditions(results, min(args.reps, 3)),
            "results": results}


def test_compression_bw(args) -> Dict[str, Any]:
    """B: compress_format x netem bandwidth. Fail-closed: if a tc condition
    cannot be applied, that condition is a gap and the harness is NOT run,
    so bandwidth numbers are never reported for conditions never applied."""
    results = []
    try:
        for fmt in ("fp16", "fp32"):
            for rate in ("100mbit", "10mbit"):
                label = f"{fmt}/{rate}"
                if not _tc_apply(args, "30ms", "1%", rate):
                    results.append({"condition": label, "status": "gap",
                                    "reason": "tc not applied: pass --allow-tc with --ssh-host/--tc-interface/--tc-dst"})
                    continue
                out = ART / f"comp_{fmt}_{rate.replace('mbit','M')}"
                rep = _run_harness(args.virtual, args.rounds, min(args.reps, 3), fmt, out)
                results.append(_ab_condition(out, rep, args, label, min(args.reps, 3)))
    finally:
        _tc_clear(args)
    return {"area": "B_compression_bw",
            "status": assess_conditions(results, min(args.reps, 3)),
            "results": results}


def test_signing_bench(args) -> Dict[str, Any]:
    """C: Ed25519 sign/verify throughput via Go stdlib."""
    try:
        r = subprocess.run(["go", "run", "./benchmarks/signing_bench"], capture_output=True,
                          text=True, timeout=300, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "C_signing_bench", "status": "gap", "reason": r.stderr[-500:]}
        data = sanitize(json.loads(r.stdout))
        ok = (data.get("message_len") == 38 and data.get("signature_len") == 64
              and _finite(data.get("sign_ops_per_sec")) and data["sign_ops_per_sec"] > 0
              and _finite(data.get("verify_ops_per_sec")) and data["verify_ops_per_sec"] > 0)
        return {"area": "C_signing_bench", "status": "ok" if ok else "partial",
                "note": "38-byte message; 64 is the Ed25519 signature length, not the message",
                **data}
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
    ok = bool(results) and all(r.get("status") == "ok" and _finite(r.get("ns_per_round"))
                               and _finite(r.get("chernoff_bound")) for r in results)
    return {"area": "D_bft_threshold", "status": "ok" if ok else "partial",
            "note": "model-based round cost + Chernoff bound (not empirical consensus convergence)",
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
        return {"area": "E_wire_fault_loopback", "status": assess_fault_levels(data.get("fault_levels")),
                "note": "real TCP loopback serialized committee round + fault levels; not full 486-node distributed",
                "nodes": data.get("nodes"), "fault_levels": data.get("fault_levels")}
    except Exception as e:  # noqa: BLE001
        return {"area": "E_wire_fault_loopback", "status": "gap", "reason": str(e)}


def test_zk_circuit_rigor(args) -> Dict[str, Any]:
    """M: ZK circuit soundness/fail-closed + gaussation (DP Gaussian) mechanism rigor test (in-process Groth16 seeded, multi-seed n=7)."""
    try:
        out = ART / "zk_rigor"
        artifact = out / "zk-circuit-rigor-latest.json"
        _fresh_artifact(artifact)
        r = subprocess.run(["go", "run", "./cmd/zkcircuitrigor", "-out", str(out)],
                           capture_output=True, text=True, timeout=600, check=False, cwd=str(REPO))
        if r.returncode != 0:
            return {"area": "M_zk_circuit_rigor", "status": "gap",
                    "reason": (r.stderr[-500:] or r.stdout[-500:])}
        data = json.loads(artifact.read_text()) if artifact.exists() else {}
        if not isinstance(data, dict):
            data = {}
        sound = data.get("soundness") if isinstance(data.get("soundness"), list) else []
        passed = sum(1 for c in sound if isinstance(c, dict) and c.get("passed"))
        return {"area": "M_zk_circuit_rigor", "status": assess_zk_rigor(data),
                "note": "in-process Groth16 seeded circuit: soundness (false-statement/tamper) + fail-closed (malformed) + gaussation DP mechanism; multi-seed n=7; not a machine-checked security proof (surrogate hash, no hardness assumption)",
                "soundness_passed": f"{passed}/{len(sound)}",
                "prove_mean_ms": _as_dict(data.get("prove")).get("mean_ms"),
                "verify_mean_ms": _as_dict(data.get("verify")).get("mean_ms"),
                "timing_variance": {k: _variance_from_samples(data, k)
                                    for k in ("prove", "verify")},
                "all_passed": data.get("all_passed")}
    except Exception as e:  # noqa: BLE001
        return {"area": "M_zk_circuit_rigor", "status": "gap", "reason": str(e)}


def test_zk_network(args) -> Dict[str, Any]:
    """N: ZK prove/verify over TCP loopback, LAN (no delay) and WAN (emulated
    80ms RTT = 40ms one-way per direction, one Write per message) with
    fail-closed soundness/tamper/malformed/oversized-header; n=7 repetitions
    of one deterministic statement (no seed varies). accept_timing is
    transport+verify only; proving is timed separately."""
    try:
        results = {}
        for net, rtt in (("lan", 0), ("wan", 80)):
            out = ART / "zk_net"
            artifact = out / f"zk-net-{net}-latest.json"
            _fresh_artifact(artifact)
            cmd = ["go", "run", "./cmd/zknetbench", "-net", net, "-n", "7", "-out", str(out)]
            if net == "wan":
                cmd += ["-rtt-ms", str(rtt)]
            r = subprocess.run(cmd, capture_output=True, text=True, timeout=600, check=False, cwd=str(REPO))
            if r.returncode != 0:
                results[net] = {"status": "gap", "reason": (r.stderr[-500:] or r.stdout[-500:])}
                continue
            data = json.loads(artifact.read_text()) if artifact.exists() else {}
            if not isinstance(data, dict):
                data = {}
            checks = data.get("checks") if isinstance(data.get("checks"), list) else []
            results[net] = {"status": assess_zk_network_mode(data, net, rtt),
                "transport_verify_mean_ms": _as_dict(data.get("accept_timing")).get("mean_ms"),
                "transport_verify_ci95_ms": _as_dict(data.get("accept_timing")).get("ci95_ms"),
                "prove_mean_ms": _as_dict(data.get("prove_timing")).get("mean_ms"),
                "end_to_end_mean_ms": _as_dict(data.get("end_to_end_timing")).get("mean_ms"),
                "timing_scope": data.get("timing_scope"),
                "variance": {k: _variance_from_samples(data, k)
                             for k in ("accept_timing", "prove_timing", "end_to_end_timing")},
                "checks_passed": f"{sum(1 for c in checks if isinstance(c, dict) and c.get('passed'))}/{len(checks)}",
                "all_passed": data.get("all_passed")}
        statuses = [m["status"] for m in results.values()]
        area = "ok" if all(x == "ok" for x in statuses) else (
            "gap" if all(x == "gap" for x in statuses) else "partial")
        return {"area": "N_zk_network", "status": area,
                "note": "ZK prove/verify over TCP loopback: LAN (no delay) vs WAN (emulated 80ms RTT, 40ms one-way per direction); completeness + false-statement/tamper/malformed/oversized-header fail-closed; n=7 repetitions of one deterministic statement (no seed varies); accept_timing is transport+verify only, proving timed separately; software-emulated WAN latency (not tc-netem/physical); verifier binds the true statement independently",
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
        return {"area": "F_fedsim_gaps", "status": assess_robust_rows(d.get("robust_aggregation")),
                "robust_aggregation": d.get("robust_aggregation"),
                "byzantine_resilience_threshold": d.get("byzantine_resilience_threshold"),
                "convergence_envelope": d.get("convergence_envelope"),
                "heterogeneity_topology": d.get("heterogeneity_topology"),
                "note": "MultiKrum robustness; resilience threshold is the Theorem-1 4/9 (55.5%-honest) boundary, not classic 3f+1, and maxima beyond the probed f range are formula-derived, not measured; convergence envelope (1/(2KT)+zeta^2), topology/reputation"}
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
        return {"area": "I_real_wire_scale_10k", "status": assess_fault_levels(d.get("fault_levels")),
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
        return {"area": "J_live_aggregator", "status": assess_live_aggregator(d),
                "configs": d.get("configs"), "robust_count": d.get("robust_count"),
                "all_match_gate": d.get("all_match_gate"),
                "note": "live /aggregate value-level robustness (plain vs Krum vs honest mean) + Theorem-1 4/9 gate (max f = floor(4n/9), formula-derived boundary vs classic 3f+1); "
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
        return {"area": "K_multi_seed_ablation", "status": assess_robust_rows(d.get("robust_aggregation_ablation")), "seeds": d.get("seeds"),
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
        rows = d.get("results") or []
        zero = [r for r in rows if isinstance(r, dict) and not r.get("byzantine_rate")]
        l_ok = bool(zero) and all(r.get("safe_rounds") == r.get("rounds") for r in zero)
        return {"area": "L_fault_injected_consensus", "status": "ok" if l_ok else "partial",
                "topology": d.get("topology"), "results": d.get("results"),
                "empirical_safe_threshold_rate": d.get("empirical_safe_threshold_rate"),
                "note": "fault-injected safety (RootSafe) vs Byzantine rate, real hbft simulator "
                        "+ MultiKrumSelect, COLLUSION/OUTLIER adversaries; simulation, not wire"}
    except Exception as e:  # noqa: BLE001
        return {"area": "L_fault_injected_consensus", "status": "gap", "reason": str(e)}


def _git_commit(repo: Path) -> str:
    """Current HEAD SHA, or "" if not a git checkout (never a timestamp)."""
    try:
        r = subprocess.run(["git", "-C", str(repo), "rev-parse", "HEAD"],
                           capture_output=True, text=True, timeout=10, check=False)
        if r.returncode == 0:
            return r.stdout.strip()
    except Exception:  # noqa: BLE001
        pass
    return ""


def _resolve_commit(args: argparse.Namespace) -> tuple[str, str]:
    """Commit SHA + provenance: --commit > $SMP_BENCH_COMMIT > git HEAD."""
    if getattr(args, "commit", ""):
        return args.commit.strip(), "arg"
    env = os.environ.get("SMP_BENCH_COMMIT", "").strip()
    if env:
        return env, "env"
    sha = _git_commit(REPO)
    return (sha, "git") if sha else ("", "unknown")


def _snapshot_fields(commit: str, commit_source: str, generated_utc: str,
                     max_age_hours: float) -> Dict[str, Any]:
    """Commit SHA + staleness expectation for a full_suite snapshot.

    A timestamp alone cannot tell whether an artifact predates the code it
    describes; recording HEAD (and when the snapshot expires) makes the
    snapshot stale-checkable without rerunning the matrix.
    """
    try:
        generated = datetime.fromisoformat(generated_utc)
    except ValueError:
        generated = datetime.now(timezone.utc)
    return {
        "commit": commit,
        "commit_source": commit_source,
        "snapshot_schema": SNAPSHOT_SCHEMA,
        "snapshot_max_age_hours": max_age_hours,
        "stale_after_utc": (generated + timedelta(hours=max_age_hours)).isoformat(),
    }


def main() -> int:
    ap = argparse.ArgumentParser(description="Full federated/BFT performance + robustness test suite")
    ap.add_argument("--virtual", type=int, default=2500)
    ap.add_argument("--rounds", type=int, default=3)
    ap.add_argument("--reps", type=int, default=3)
    ap.add_argument("--only", default="", help="comma-separated area ids to run (default: all feasible)")
    ap.add_argument("--ssh-host", default=os.environ.get("SMP_BENCH_SSH_HOST", ""),
                    help="ssh host for tc areas A/B (no default; LAN target is operator-supplied)")
    ap.add_argument("--tc-interface", default=os.environ.get("SMP_BENCH_TC_INTERFACE", ""))
    ap.add_argument("--tc-dst", default=os.environ.get("SMP_BENCH_TC_DST", ""),
                    help="destination CIDR the tc filter matches, e.g. 192.0.2.10/32")
    ap.add_argument("--allow-tc", action="store_true",
                    help="explicitly allow sudo tc qdisc manipulation on --ssh-host")
    ap.add_argument("--host-label", default=os.environ.get("SMP_BENCH_HOST_LABEL", "unspecified"),
                    help="coarse machine class (never a hostname)")
    ap.add_argument("--commit", default="",
                    help="git SHA to record (default: $SMP_BENCH_COMMIT or git rev-parse HEAD)")
    ap.add_argument("--max-age-hours", type=float, default=DEFAULT_SNAPSHOT_MAX_AGE_HOURS,
                    help=f"snapshot staleness expectation in hours (default: {DEFAULT_SNAPSHOT_MAX_AGE_HOURS:g})")
    ap.add_argument("--allow-partial", action="store_true",
                    help="exit 0 even if a selected area is partial/gap (default: nonzero)")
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

    results: Dict[str, Any] = {"host_label": args.host_label, "matrix": {},
                              "gaps": GAP_TESTS}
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
    # No normalization: a runner without an assertion-derived status is a gap,
    # never silently "ok" because it produced results / exited 0.
    for v in results["matrix"].values():
        if isinstance(v, dict):
            v.setdefault("status", "gap")
    # Snapshot provenance: commit SHA + staleness expectation (see #717).
    generated_utc = datetime.now(timezone.utc).isoformat()
    commit, commit_source = _resolve_commit(args)
    results.update(_snapshot_fields(commit, commit_source, generated_utc,
                                   args.max_age_hours))
    results["generated_utc"] = generated_utc
    results = sanitize(results)
    counts: Dict[str, int] = {}
    for v in results["matrix"].values():
        s = v.get("status", "gap") if isinstance(v, dict) else "gap"
        counts[s] = counts.get(s, 0) + 1
    results["summary"] = {"feasible_areas_run": len(selected),
                          "ok": counts.get("ok", 0),
                          "partial": counts.get("partial", 0),
                          "gap": counts.get("gap", 0),
                          "error": counts.get("error", 0),
                          "gaps_not_run": len(GAP_TESTS),
                          "note": "ok = inner assertions passed, not merely driver exit 0; "
                                  "partial/gap areas are not counted as ok"}
    (ART / "report.json").write_text(
        json.dumps(results, indent=2, sort_keys=True, allow_nan=False))
    with (ART / "summary.csv").open("w", newline="") as fh:
        csv.writer(fh).writerows(render_summary_rows(results))
    print(json.dumps({"summary": results["summary"], "out": str(ART)},
                     indent=2, sort_keys=True, allow_nan=False))
    if counts.get("ok", 0) != len(selected) and not args.allow_partial:
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())