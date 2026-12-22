#!/usr/bin/env python3
"""Live aggregator driver (value-level): runs `cmd/aggregator` (HTTP /aggregate,
which now returns plain_mean + krum_mean via internal.MultiKrumAggregate) per
(totalNodes, maliciousNodes) config, drives /aggregate with honest+malicious
batches, and measures VALUE-LEVEL robustness (plain vs Krum mean vs the known
honest mean) and stability across rounds, plus the formal-check gate.

Validates: the live service returns a robust aggregate that resists malicious
outliers (krum_error < plain_error) up to the Theorem-1 4/9 formal gate (max f = floor(4n/9); a 55.5%-honest boundary, distinct from classic 3f+1), and blocks
(fail) configs above it (424, no aggregate). Outputs JSON to stdout.

Honesty: this is a live single-server /aggregate formal-check + aggregation endpoint
(loopback, one process); it is NOT a full multi-round distributed convergence run
(the endpoint is stateless per request; stability is measured by re-sending the
same batch). Aggregate-value robustness uses the real internal.MultiKrumAggregate.
"""
from __future__ import annotations

import json
import os
import random
import socket
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path
from typing import Any, Dict, List

REPO = Path(__file__).resolve().parent.parent
BIN = Path("/tmp/aggregator_live")


def build() -> None:
    subprocess.run(["go", "build", "-o", str(BIN), "./cmd/aggregator"], cwd=REPO, check=True)


def wait_port(port: int, timeout: float = 10.0) -> bool:
    t0 = time.time()
    while time.time() - t0 < timeout:
        with socket.socket() as s:
            s.settimeout(0.5)
            if s.connect_ex(("127.0.0.1", port)) == 0:
                return True
        time.sleep(0.1)
    return False


def drive(port: int, updates: List[Dict[str, float]], token: str) -> tuple:
    body = json.dumps(updates).encode()
    req = urllib.request.Request(
        f"http://127.0.0.1:{port}/aggregate", data=body,
        headers={"Content-Type": "application/json", "Authorization": f"Bearer {token}"},
        method="POST")
    t0 = time.time()
    try:
        with urllib.request.urlopen(req, timeout=5) as r:
            out = r.read().decode()
            status = r.status
    except urllib.error.HTTPError as e:
        out = e.read().decode()
        status = e.code
    except Exception as e:  # noqa: BLE001
        out = str(e)
        status = 0
    try:
        j = json.loads(out)
    except Exception:  # noqa: BLE001
        j = {}
    return status, j, (time.time() - t0) * 1000


def run_config(n: int, f: int, port: int, token: str = "tok", rounds: int = 30) -> Dict[str, Any]:
    rng = random.Random(n * 1000 + f)
    true_val = 5.0
    # honest gradients around true_val, f malicious far outliers (last f)
    vals = [true_val + rng.gauss(0, 0.05) for _ in range(n - f)]
    vals += [true_val + 1000.0 * rng.gauss(1, 0.5) for _ in range(f)]  # malicious outliers
    honest_mean = sum(vals[: n - f]) / max(1, n - f)
    updates = [{"id": f"n{i}", "value": v} for i, v in enumerate(vals)]

    env = {**os.environ, "AGGREGATOR_TOTAL_NODES": str(n),
           "AGGREGATOR_MALICIOUS_NODES": str(f), "AGGREGATOR_AUTH_TOKEN": token,
           "PORT": str(port), "AGGREGATOR_EXPOSE_PLAIN_MEAN": "1"}
    p = subprocess.Popen([str(BIN)], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        if not wait_port(port):
            return {"n": n, "f": f, "status": "gap", "reason": "server did not start"}
        # warmup + collect per-round aggregates for stability
        plain_means, krum_means = [], []
        last = {"http_status": 0, "formal_check_pass": False}
        for _ in range(rounds):
            st, j, ms = drive(port, updates, token)
            last = {"http_status": st, "formal_check_pass": bool(j.get("formal_check_pass")),
                    "latency_ms": ms}
            if "plain_mean" in j:
                plain_means.append(j["plain_mean"])
            if j.get("krum_available") and "krum_mean" in j:
                krum_means.append(j["krum_mean"])
        # Missing aggregate = null, never NaN (strict JSON downstream).
        plain_err = abs(sum(plain_means) / len(plain_means) - honest_mean) if plain_means else None
        krum_err = abs(sum(krum_means) / len(krum_means) - honest_mean) if krum_means else None
        krum_std = (sum((x - sum(krum_means) / len(krum_means)) ** 2 for x in krum_means) / len(krum_means)) ** 0.5 if krum_means else None
        return {
            "n": n, "f": f, "honest_mean": round(honest_mean, 4),
            "plain_error_vs_honest": round(plain_err, 4) if plain_err is not None else None,
            "krum_error_vs_honest": round(krum_err, 4) if krum_err is not None else None,
            "krum_stability_std": round(krum_std, 6) if krum_std is not None else None,
            "robust": bool(krum_means and plain_means and krum_err < plain_err and f > 0),
            **last,
        }
    finally:
        p.terminate()
        try:
            p.wait(timeout=5)
        except Exception:  # noqa: BLE001
            p.kill()


def main() -> int:
    build()
    # value-level robustness sweep (valid f up to ~0.4n, within the live gate),
    # plus invalid configs above the gate (expected 424 / no aggregate)
    configs = []
    for n in (101, 201):
        for frac in (0.0, 0.1, 0.2, 0.3, 0.4):
            f = int(round(frac * n))
            configs.append((n, f))
    configs += [(51, 30), (101, 50)]  # above the Theorem-1 4/9 gate (max f 22 / 44) -> expect 424; (101,40) is within gate and must not be duplicated here
    results = []
    for i, (n, f) in enumerate(configs):
        r = run_config(n, f, 8600 + i)
        r["expected_blocks_above_gate"] = f > (4 * n) // 9  # Theorem-1 bound, formula-derived
        r["matches_gate"] = (r.get("http_status") == 424) == r["expected_blocks_above_gate"]
        results.append(r)
    robust_count = sum(1 for r in results if r.get("robust"))
    print(json.dumps({"configs": results,
                     "robust_count": robust_count,
                     "all_match_gate": all(r.get("matches_gate") for r in results),
                     "note": "value-level: Krum robust vs plain when f>0 within gate; "
                             "above-gate configs blocked (424) no aggregate; "
                             "stability = std of krum_mean across rounds (stateless endpoint)"},
                    indent=2, sort_keys=True, allow_nan=False))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())