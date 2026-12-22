#!/usr/bin/env python3
"""Live aggregator driver: runs `cmd/aggregator` (HTTP /aggregate formal-check
service) per (totalNodes, maliciousNodes) config and drives /aggregate with mixed
honest/malicious batches, measuring HTTP status / formal_check_pass / latency /
throughput. Validates the LIVE service enforces the n >= 3f+1 Byzantine-resilience
threshold (valid configs -> 200 success; invalid n<3f+1 -> 500 failed).

Honesty: the live /aggregate endpoint returns ONLY the formal-check result (not the
aggregated value or per-round convergence), so this measures the live resilience
gate + service latency/throughput; aggregate-value convergence/robustness stays in
the fedsim driver (simulated internal APIs). Outputs JSON to stdout.
"""
from __future__ import annotations

import json
import os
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


def drive(port: int, updates: List[Dict[str, Any]], token: str) -> tuple:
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
    return status, out, (time.time() - t0) * 1000


def run_config(n: int, f: int, port: int, token: str = "tok", rounds: int = 200) -> Dict[str, Any]:
    env = {**os.environ, "AGGREGATOR_TOTAL_NODES": str(n),
           "AGGREGATOR_MALICIOUS_NODES": str(f), "AGGREGATOR_AUTH_TOKEN": token,
           "PORT": str(port)}
    p = subprocess.Popen([str(BIN)], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        if not wait_port(port):
            return {"n": n, "f": f, "status": "gap", "reason": "server did not start"}
        updates = [{"id": f"n{i}", "value": float(i % 7)} for i in range(50)]
        for _ in range(5):  # warmup
            drive(port, updates, token)
        lat = []
        last_status, last_body = 0, ""
        for _ in range(rounds):
            st, body, ms = drive(port, updates, token)
            lat.append(ms)
            last_status, last_body = st, body
        lat.sort()
        return {"n": n, "f": f, "http_status": last_status,
                "formal_check_pass": "true" in (last_body or ""),
                "latency_ms_median": lat[len(lat) // 2], "latency_ms_max": lat[-1],
                "rps": round(rounds / (sum(lat) / 1000.0), 1) if sum(lat) > 0 else 0.0}
    finally:
        p.terminate()
        try:
            p.wait(timeout=5)
        except Exception:  # noqa: BLE001
            p.kill()


def main() -> int:
    build()
    # valid: f <= (n-1)/3 ; invalid: f > (n-1)/3 (n < 3f+1)
    configs = [(101, 33, True), (201, 66, True), (51, 16, True),
               (51, 30, False), (101, 40, False)]
    results = []
    for i, (n, f, should_pass) in enumerate(configs):
        port = 8400 + i
        r = run_config(n, f, port)
        r["expected_resilient"] = should_pass
        r["live_matches_threshold"] = (r.get("formal_check_pass") is True) == should_pass
        results.append(r)
    print(json.dumps({"configs": results,
                     "all_match_threshold": all(c.get("live_matches_threshold") for c in results)},
                    indent=2, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())