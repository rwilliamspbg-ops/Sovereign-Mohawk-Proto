#!/usr/bin/env python3
"""Hardened, SSH-safe orchestrator for real tc-netem zk prove/verify runs.

Runs the split zknetemprobe prover on a Linux host (desk-mini) against a
verifier on the operator host, under:

    lan_baseline | loss_1pct | loss_5pct | loss_50pct | partition_100pct_egress

The proof direction (desk-mini egress -> verifier:54321) is shaped with
tc-netem on the prover's interface. This orchestrator never applies a bare
root qdisc: it installs a prio qdisc with explicit bands and filters, and
before any netem is applied it installs

  prio 1   flower tcp src_port 22      -> 1:1   (unshaped, desk-mini SSH replies)
  prio 2   flower tcp dst_port 22      -> 1:1   (unshaped, SSH client->server)
  prio 3   flower tcp dst_ip VER/32 dst_port PORT -> 1:2   (the zk flow, shaped)
  prio 10  flower (match-all IPv4)     -> 1:1   (catch-all, unshaped)

so the operator's SSH tcp/22 is never classified into the shaped band. A
detached watchdog on the remote host additionally clears the root qdisc if the
desk-mini -> operator egress probe fails 3x in a row or a deadline passes, and
the orchestrator clears the qdisc in a finally block and re-checks SSH.

Design rules:
  * tc manipulation is opt-in: require --allow-tc plus explicit host/interface
   /destination (matches benchmarks/full_suite.py conventions).
  * The orchestrator never invents measurements. Per-phase samples come from
    the harness JSON (or its RESULT_JSON stdout line); if neither exists the
    phase is marked INCOMPLETE_EVIDENCE with the raw output preserved.
  * One-way egress only: this iproute2 has no ifb/ingress-netem action and the
    operator host has no tc, so the verdict direction is not shaped. Documented
    as a limitation, not hidden.
  * Safe to re-run: the qdisc is replaced, filters are rebuilt, and teardown is
    idempotent.

Usage:
  python benchmarks/zk_netem_orchestrator.py check \
      --ssh-target deskmini --iface wlp0s20f3 --verifier-host 10.0.0.87
  python benchmarks/zk_netem_orchestrator.py run --allow-tc \
      --ssh-target deskmini --iface wlp0s20f3 --verifier-host 10.0.0.87 \
      --verifier-bin ./zknetemprobe_win.exe --prover-bin /tmp/zknetemprobe_linux \
      --keys-local scratch/zkkeys --keys-remote /tmp/zkkeys --out-dir benchmarks/artifacts/zk-netem-loss-partition
  python benchmarks/zk_netem_orchestrator.py teardown --ssh-target deskmini --iface wlp0s20f3
  python benchmarks/zk_netem_orchestrator.py self-test

Exit codes: 0 all expected conditions passed (or expected outage), 1 a
condition failed, 2 preflight/blocker (unreachable host, missing harness,
refused foreign qdisc), 3 self-test failure.
"""

from __future__ import annotations

import argparse
import base64
import json
import math
import os
import re
import shlex
import socket
import statistics
import subprocess
import sys
import threading
import time
from dataclasses import dataclass, field
from datetime import datetime, timezone
from pathlib import Path
from typing import Any, Iterable, Sequence

TOOL_VERSION = "1.0.0"
TOOL_NAME = "zk_netem_orchestrator.py"
DEFAULT_CONDITIONS = (
    "lan_baseline",
    "loss_1pct",
    "loss_5pct",
    "loss_50pct",
    "partition_100pct_egress",
)
CONDITION_LOSS = {
    "lan_baseline": 0.0,
    "loss_1pct": 1.0,
    "loss_5pct": 5.0,
    "loss_50pct": 50.0,
    "partition_100pct_egress": 100.0,
}
EXPECTED_OUTAGE = {"partition_100pct_egress"}
SSH_PORT = 22
SSH_VERDICT_PORT = 22
ROOT_HANDLE = "1:"
BAND_UNSHAPED = "1:1"
BAND_SHAPED = "1:2"
FILTER_CATCHALL_PRIO = 10


def utcnow() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def log(msg: str) -> None:
    print(f"[{utcnow()}] {msg}", flush=True)


def run_cmd(cmd: Sequence[str], timeout: float | None = None, check: bool = False) -> subprocess.CompletedProcess:
    return subprocess.run(list(cmd), capture_output=True, text=True, timeout=timeout, check=check)


def finite(x: Any) -> bool:
    return isinstance(x, (int, float)) and not isinstance(x, bool) and math.isfinite(float(x))


def stats(samples: Iterable[float]) -> dict[str, Any]:
    xs = [float(x) for x in samples if finite(x)]
    if not xs:
        return {"n": 0, "mean_ms": None, "ci95_ms": None, "min_ms": None, "max_ms": None, "samples_ms": []}
    mean = sum(xs) / len(xs)
    if len(xs) > 1:
        sd = statistics.stdev(xs)
        ci = 1.96 * sd / math.sqrt(len(xs))
    else:
        ci = None
    return {
        "n": len(xs),
        "mean_ms": round(mean, 3),
        "ci95_ms": round(ci, 3) if ci is not None else None,
        "min_ms": round(min(xs), 3),
        "max_ms": round(max(xs), 3),
        "samples_ms": [round(x, 3) for x in xs],
    }


# ---------------------------------------------------------------------------
# SSH
# ---------------------------------------------------------------------------


class Ssh:
    def __init__(
        self,
        target: str,
        port: int = SSH_PORT,
        key: str | None = None,
        connect_timeout: int = 8,
    ) -> None:
        self.target = target
        self.base = [
            "ssh",
            "-p",
            str(port),
            "-o",
            "BatchMode=yes",
            "-o",
            f"ConnectTimeout={connect_timeout}",
            "-o",
            "ServerAliveInterval=15",
            "-o",
            "ServerAliveCountMax=4",
        ]
        if key:
            self.base += ["-i", key]
        self.base.append(target)

    def run(self, remote_cmd: str, timeout: float = 120, check: bool = True) -> subprocess.CompletedProcess:
        try:
            p = subprocess.run(
                self.base + [remote_cmd],
                capture_output=True,
                text=True,
                timeout=timeout,
            )
        except subprocess.TimeoutExpired as exc:
            raise RuntimeError(f"ssh timed out after {timeout}s: {remote_cmd[:200]}") from exc
        if check and p.returncode != 0:
            raise RuntimeError(
                f"ssh command failed ({p.returncode}): {remote_cmd[:300]}\n"
                f"stdout: {p.stdout[-2000:]}\nstderr: {p.stderr[-2000:]}"
            )
        return p

    def text(self, remote_cmd: str, timeout: float = 60, check: bool = True) -> str:
        return self.run(remote_cmd, timeout=timeout, check=check).stdout


def ssh_client_ip(ssh: Ssh) -> str:
    """The IP desk-mini sees as the SSH client (the operator host)."""
    p = ssh.run("printf '%s' \"$SSH_CLIENT\"", check=False, timeout=30)
    fields = p.stdout.split()
    if fields:
        return fields[0]
    raise RuntimeError("could not determine the SSH client IP (empty $SSH_CLIENT); pass --operator-host explicitly")


# ---------------------------------------------------------------------------
# tc shaper with SSH-safe filters
# ---------------------------------------------------------------------------


def _tc(ssh: Ssh, iface: str, *args: str) -> str:
    quoted = " ".join(shlex.quote(a) for a in args)
    return f"sudo -n /usr/sbin/tc {quoted}"


def parse_filter_output(text: str) -> list[dict[str, Any]]:
    """Parse `tc filter show` output into per-filter dicts.

    iproute2 prints a header line (`filter protocol ip pref N flower chain 0`)
    followed by a classid line and indented match keys. We split on the header
    and collect pref/classid/keys.
    """
    out: list[dict[str, Any]] = []
    blocks = re.split(r"(?m)^filter\s+", text)
    for block in blocks:
        if not block.strip():
            continue
        pref = re.search(r"pref\s+(\d+)", block)
        classid = re.search(r"classid\s+(\S+)", block)
        out.append(
            {
                "prio": int(pref.group(1)) if pref else None,
                "classid": classid.group(1) if classid else None,
                "raw": block.strip(),
            }
        )
    return out


def _has(f: dict[str, Any], *needles: str) -> bool:
    raw = f.get("raw", "")
    return all(n in raw for n in needles)


def verify_filters(filters: list[dict[str, Any]], verifier_host: str, zk_port: int) -> list[str]:
    """Return a list of assertion errors; empty means the SSH-safe layout holds."""
    errs: list[str] = []
    by_prio: dict[int, list[dict[str, Any]]] = {}
    for f in filters:
        if f.get("prio") is not None:
            by_prio.setdefault(f["prio"], []).append(f)

    def need(prio: int, needles: tuple[str, ...], classid: str) -> dict[str, Any] | None:
        for f in by_prio.get(prio, []):
            if _has(f, *needles) and f.get("classid") == classid:
                return f
        return None

    # SSH replies (src_port 22) and SSH client->server (dst_port 22) are
    # unshaped, and must be classified before the zk flow.
    if need(1, ("src_port 22",), BAND_UNSHAPED) is None:
        errs.append("missing SSH safety rule: prio 1 flower tcp src_port 22 -> 1:1")
    if need(2, ("dst_port 22",), BAND_UNSHAPED) is None:
        errs.append("missing SSH safety rule: prio 2 flower tcp dst_port 22 -> 1:1")
    # The zk flow is matched by dst_ip + dst_port (flower; u32 cannot match ports)
    # and must land in the shaped band.
    zk = need(
        3,
        ("dst_ip " + verifier_host, "dst_port " + str(zk_port)),
        BAND_SHAPED,
    )
    if zk is None:
        errs.append(
            f"missing zk rule: prio 3 flower ip_proto tcp dst_ip {verifier_host}/32 "
            f"dst_port {zk_port} -> {BAND_SHAPED}"
        )
    # Match-all IPv4 catch-all: prio 10, no port/IP keys, unshaped.
    catchall = None
    for f in by_prio.get(FILTER_CATCHALL_PRIO, []):
        raw = f.get("raw", "")
        if f.get("classid") == BAND_UNSHAPED and not any(
            k in raw for k in ("src_port", "dst_port", "dst_ip", "src_ip")
        ):
            catchall = f
            break
    if catchall is None:
        errs.append("missing match-all IPv4 catch-all: prio 10 flower -> 1:1")
    # No filter may sit above the SSH rules that bypasses them.
    if 1 not in by_prio or 2 not in by_prio:
        errs.append("SSH safety filters missing; refusing to shape")
    return errs


class Shaper:
    def __init__(self, ssh: Ssh, iface: str, verifier_host: str, zk_port: int) -> None:
        self.ssh = ssh
        self.iface = iface
        self.verifier_host = verifier_host
        self.zk_port = zk_port

    def root_qdisc_line(self) -> str:
        out = self.ssh.text(f"tc qdisc show dev {shlex.quote(self.iface)}", timeout=30, check=False)
        for line in out.splitlines():
            if " root " not in line:
                continue
            stripped = line.strip()
            # "qdisc noqueue 0: root" is the clean default, not a bench qdisc.
            if stripped.startswith("qdisc noqueue"):
                return ""
            return stripped
        return ""

    def preflight(self, adopt_existing: bool = False) -> None:
        line = self.root_qdisc_line()
        if not line:
            return
        if "prio" in line and ROOT_HANDLE in line:
            log(f"existing prio root qdisc detected (adopting/replacing): {line}")
            return
        if adopt_existing:
            log(f"WARNING: replacing foreign root qdisc with --adopt-existing: {line}")
            return
        raise RuntimeError(
            "refusing to replace a foreign root qdisc on "
            f"{self.iface}: {line}\n"
            f"Clear it first if it is stale bench state: "
            f"sudo -n /usr/sbin/tc qdisc del dev {self.iface} root"
        )

    def install(self, loss_pct: float) -> None:
        """Install the shaper with SSH-safe filters BEFORE applying any loss.

    Order matters: if 1:2 were given the target loss before the filters
    existed, the SSH replies for the filter-add commands themselves would fall
    into the shaped band (no matching filter yet) and hang. The base install
    therefore uses loss 0%, adds the SSH/catch-all/zk filters, verifies them,
    and only then applies the target loss.
    """
        base_cmds = [
            _tc(self.ssh, self.iface, "qdisc", "replace", "dev", self.iface, "root", "handle", ROOT_HANDLE, "prio"),
            _tc(self.ssh, self.iface, "qdisc", "replace", "dev", self.iface, "parent", BAND_UNSHAPED, "handle", "10:", "pfifo", "limit", "1000"),
            _tc(self.ssh, self.iface, "qdisc", "replace", "dev", self.iface, "parent", BAND_SHAPED, "handle", "20:", "netem", "loss", "0%"),
            _tc(self.ssh, self.iface, "filter", "del", "dev", self.iface, "parent", ROOT_HANDLE) + " 2>/dev/null || true",
            # SSH safety first (lower prio = higher priority).
            _tc(self.ssh, self.iface, "filter", "add", "dev", self.iface, "parent", ROOT_HANDLE, "protocol", "ip", "prio", "1",
                "flower", "ip_proto", "tcp", "src_port", str(SSH_VERDICT_PORT), "flowid", BAND_UNSHAPED),
            _tc(self.ssh, self.iface, "filter", "add", "dev", self.iface, "parent", ROOT_HANDLE, "protocol", "ip", "prio", "2",
                "flower", "ip_proto", "tcp", "dst_port", str(SSH_VERDICT_PORT), "flowid", BAND_UNSHAPED),
            # The shaped zk flow: dst_ip + dst_port via flower (u32 cannot match ports).
            _tc(self.ssh, self.iface, "filter", "add", "dev", self.iface, "parent", ROOT_HANDLE, "protocol", "ip", "prio", "3",
                "flower", "ip_proto", "tcp", "dst_ip", f"{self.verifier_host}/32", "dst_port", str(self.zk_port), "flowid", BAND_SHAPED),
            # Match-all IPv4 catch-all -> unshaped band.
            _tc(self.ssh, self.iface, "filter", "add", "dev", self.iface, "parent", ROOT_HANDLE, "protocol", "ip", "prio", str(FILTER_CATCHALL_PRIO),
                "flower", "flowid", BAND_UNSHAPED),
        ]
        for cmd in base_cmds:
            self.ssh.run(cmd, timeout=30)
        self.verify()
        if loss_pct > 0:
            # Filters are now in place, so the SSH replies for this command are
            # classified to 1:1 and cannot be lost by the target netem rate.
            self.set_loss(loss_pct)

    def verify(self) -> None:
        out = self.ssh.text(f"tc -s filter show dev {shlex.quote(self.iface)} parent {ROOT_HANDLE}", timeout=30, check=False)
        filters = parse_filter_output(out)
        errs = verify_filters(filters, self.verifier_host, self.zk_port)
        if errs:
            raise RuntimeError("tc filter verification failed:\n  - " + "\n  - ".join(errs)
                               + f"\n\ntc output:\n{out}")
        log(f"tc filters verified: SSH->1:1 (prio 1/2), zk {self.verifier_host}:{self.zk_port}->1:2 (prio 3), catch-all->1:1 (prio {FILTER_CATCHALL_PRIO})")

    def set_loss(self, loss_pct: float) -> None:
        self.ssh.run(
            _tc(self.ssh, self.iface, "qdisc", "replace", "dev", self.iface, "parent", BAND_SHAPED,
                "handle", "20:", "netem", "loss", f"{loss_pct:g}%"),
            timeout=30,
        )

    def show(self) -> str:
        q = self.ssh.text(f"tc qdisc show dev {shlex.quote(self.iface)}", timeout=30, check=False)
        f = self.ssh.text(f"tc -s filter show dev {shlex.quote(self.iface)} parent {ROOT_HANDLE}", timeout=30, check=False)
        return f"=== qdisc ===\n{q}\n=== filters ===\n{f}"

    def clear(self) -> None:
        self.ssh.run(f"sudo -n /usr/sbin/tc qdisc del dev {shlex.quote(self.iface)} root 2>/dev/null || true",
                     timeout=30, check=False)


# ---------------------------------------------------------------------------
# Watchdog + probe listener
# ---------------------------------------------------------------------------

WATCHDOG_BASH = r"""#!/bin/bash
# zk-netem SSH watchdog: clears the root qdisc if desk-mini -> operator egress
# fails repeatedly or the deadline passes. Runs detached from the orchestrator.
set -u
IFACE="$1"; OP="$2"; PORT="$3"; DEADLINE="$4"; LOG="$5"
fails=0
while [ "$(date +%s)" -lt "$DEADLINE" ]; do
  if timeout 4 bash -c "echo > /dev/tcp/$OP/$PORT" 2>/dev/null; then
    fails=0
  else
    fails=$((fails+1))
  fi
  if [ "$fails" -ge 3 ]; then
    echo "$(date -Is) ESCALATION: $fails consecutive egress probe failures; clearing root qdisc on $IFACE" >>"$LOG"
    /usr/sbin/tc qdisc del dev "$IFACE" root >>"$LOG" 2>&1
    exit 0
  fi
  sleep 10
done
echo "$(date -Is) DEADLINE reached; clearing root qdisc on $IFACE" >>"$LOG"
/usr/sbin/tc qdisc del dev "$IFACE" root >>"$LOG" 2>&1
"""


class ProbeServer:
    """Loopback-free TCP listener used by the remote watchdog as an egress liveness probe."""

    def __init__(self) -> None:
        self.sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self.sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        # Bind all interfaces on purpose: the remote zk-netem watchdog probes
        # this ephemeral listener from another host (accept-and-close, no data).
        # CodeQL py/bind-socket-all-network-interfaces (alert 92) is dismissed
        # as an intentional test-harness bind, not a deployed exposure.
        self.sock.bind(("0.0.0.0", 0))
        self.sock.listen(16)
        self.port = self.sock.getsockname()[1]
        self._stop = threading.Event()
        self._thread = threading.Thread(target=self._loop, daemon=True)

    def _loop(self) -> None:
        while not self._stop.is_set():
            self.sock.settimeout(0.5)
            try:
                conn, _ = self.sock.accept()
            except socket.timeout:
                continue
            except OSError:
                break
            try:
                conn.close()
            except OSError:
                pass

    def start(self) -> None:
        self._thread.start()

    def close(self) -> None:
        self._stop.set()
        try:
            self.sock.close()
        except OSError:
            pass


def start_watchdog(ssh: Ssh, iface: str, op_ip: str, probe_port: int, deadline: float) -> tuple[str, str]:
    remote_script = f"/tmp/zk_netem_watchdog_{os.getpid()}.sh"
    b64 = base64.b64encode(WATCHDOG_BASH.encode()).decode()
    ssh.run(f"printf '%s' {b64} | base64 -d > {remote_script} && chmod 0755 {remote_script}", timeout=30)
    log_path = f"/tmp/zk_netem_watchdog_{os.getpid()}.log"
    cmd = (
        f"setsid /bin/bash {remote_script} {shlex.quote(iface)} {shlex.quote(op_ip)} {probe_port} "
        f"{int(deadline)} {shlex.quote(log_path)} </dev/null >/dev/null 2>&1 & echo $!"
    )
    pid = ssh.run(cmd, timeout=30).stdout.strip()
    log(f"watchdog started (pid {pid}) clearing {iface} root qdisc on egress failure/deadline")
    return remote_script, log_path


def stop_watchdog(ssh: Ssh, remote_script: str) -> None:
    if not remote_script:
        return
    ssh.run(f"/bin/pkill -f {shlex.quote(remote_script)} 2>/dev/null || true", timeout=30, check=False)


# ---------------------------------------------------------------------------
# Harness result parsing / grading
# ---------------------------------------------------------------------------


def parse_harness_result(stdout: str, harness_json: dict[str, Any] | None) -> tuple[dict[str, Any] | None, str]:
    """Return (normalized result, evidence_level).

    evidence_level is "harness_json" when the harness artifact was present,
    "stdout_json" when only the prover's RESULT_JSON line was available, and
    "none" when no per-run evidence could be read. Never fabricates samples.
    """
    data = harness_json
    level = "harness_json" if harness_json is not None else "none"
    if data is None:
        m = re.search(r"RESULT_JSON\s+(\{.*\})\s*$", stdout, re.S)
        if m:
            try:
                data = json.loads(m.group(1))
                level = "stdout_json"
            except json.JSONDecodeError:
                data = None
    if data is None:
        return None, "none"

    samples = data.get("samples_ms")
    if not isinstance(samples, list):
        samples = data.get("samples") or []
    samples = [float(x) for x in samples if finite(x)]

    accepted = data.get("accepted")
    total = data.get("total")
    if total is None:
        total = data.get("n")
    if accepted is None:
        accepted = 0

    rejects = data.get("reject_cases") or []
    norm_rejects = []
    for c in rejects:
        if isinstance(c, str):
            c = {"name": c, "expect": "reject", "got": "reject", "passed": True}
        if not isinstance(c, dict):
            continue
        got = str(c.get("got", c.get("result", ""))).lower()
        norm_rejects.append(
            {
                "name": str(c.get("name", c.get("case", "unknown"))),
                "expect": str(c.get("expect", "reject")).lower(),
                "got": got,
                "passed": bool(c.get("passed", got == str(c.get("expect", "reject")).lower())),
                "ms": c.get("ms"),
                "detail": c.get("detail", ""),
            }
        )

    return (
        {
            "samples_ms": samples,
            "accepted": int(accepted) if isinstance(accepted, (int, float)) else 0,
            "total": int(total) if isinstance(total, (int, float)) else len(samples),
            "timeouts": int(data.get("timeouts", 0) or 0),
            "reject_cases": norm_rejects,
            "all_accepted": bool(data.get("all_accepted", accepted == total)),
            "all_rejected": bool(norm_rejects) and all(c["passed"] for c in norm_rejects),
            "no_false_accepts": bool(not any(c["got"] == "accept" for c in norm_rejects)),
            "verdict": str(data.get("verdict", "")),
            "raw": {k: v for k, v in data.items() if k not in {"samples_ms", "reject_cases"}},
        },
        level,
    )


def grade(cond: str, result: dict[str, Any] | None, exit_code: int, latency: dict[str, Any]) -> str:
    if result is None:
        return "INCOMPLETE_EVIDENCE"
    accepted = result["accepted"]
    total = result["total"]
    rejects = result["reject_cases"]
    all_rejected = bool(rejects) and all(c["passed"] for c in rejects)
    no_false = result["no_false_accepts"]
    if cond in EXPECTED_OUTAGE:
        if accepted == 0 and no_false and (
            result["timeouts"] >= total or all(c["got"] in ("timeout", "error") for c in rejects)
        ):
            return "outage_expected"
        return "fail"
    if accepted == total and all_rejected and no_false and exit_code == 0:
        return "pass"
    return "fail"


# ---------------------------------------------------------------------------
# Phase execution
# ---------------------------------------------------------------------------


def free_port() -> int:
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.bind(("127.0.0.1", 0))
    port = s.getsockname()[1]
    s.close()
    return port


def wait_port(host: str, port: int, timeout: float = 10.0) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with socket.create_connection((host, port), timeout=0.5):
                return
        except OSError:
            time.sleep(0.1)
    raise RuntimeError(f"verifier did not listen on {host}:{port} within {timeout}s")


def run_phase(
    *,
    cond: str,
    loss_pct: float,
    expected_outage: bool,
    workdir: Path,
    shaper: Shaper,
    ssh: Ssh,
    verifier_bin: str,
    keys_local: Path,
    prover_bin_remote: str,
    keys_remote: str,
    verifier_host: str,
    zk_port: int,
    n: int,
    timeout_ms: int,
    phase_timeout: float,
) -> dict[str, Any]:
    phase_dir = workdir / "per-phase" / cond
    phase_dir.mkdir(parents=True, exist_ok=True)
    started = utcnow()
    t0 = time.time()

    # Use the documented zk port (54321) for both the verifier listener and the
    # shaped flow filter, so the filter cannot silently miss the real flow.
    port = zk_port
    shaper.zk_port = port
    shaper.install(loss_pct)
    tc_state = shaper.show()
    (phase_dir / "tc-state.txt").write_text(tc_state, encoding="utf-8")

    verifier_log_path = phase_dir / "verifier.log"
    verifier_cmd = [
        verifier_bin,
        "-mode=verifier",
        "-listen",
        f"0.0.0.0:{port}",
        "-keys",
        str(keys_local),
    ]
    vlog = open(verifier_log_path, "w", encoding="utf-8")
    vp = subprocess.Popen(verifier_cmd, stdout=vlog, stderr=subprocess.STDOUT)
    harness_json: dict[str, Any] | None = None
    stdout = ""
    stderr = ""
    exit_code = -1
    error: str | None = None
    remote_out = f"/tmp/zk-netem-{cond}-{os.getpid()}"
    try:
        wait_port("127.0.0.1", port, timeout=10)
        ssh.run(f"rm -rf {remote_out} && mkdir -p {remote_out}", timeout=30)
        prover_cmd = (
            f"{shlex.quote(prover_bin_remote)} -mode=prover "
            f"-addr {shlex.quote(verifier_host + ':' + str(port))} "
            f"-keys {shlex.quote(keys_remote)} -n {n} -timeout-ms {timeout_ms} "
            f"-out {shlex.quote(remote_out)}"
        )
        p = ssh.run(prover_cmd, timeout=phase_timeout, check=False)
        stdout, stderr, exit_code = p.stdout, p.stderr, p.returncode
        (phase_dir / "prover.log").write_text(
            "=== remote stdout ===\n" + stdout + "\n=== remote stderr ===\n" + stderr,
            encoding="utf-8",
        )
        b64 = ssh.run(f"base64 -w0 {remote_out}/prover.json 2>/dev/null", check=False, timeout=30).stdout.strip()
        if b64:
            try:
                harness_json = json.loads(base64.b64decode(b64).decode("utf-8"))
            except Exception:
                harness_json = None
    except Exception as exc:  # noqa: BLE001 - record and continue to teardown
        error = str(exc)
    finally:
        try:
            vp.terminate()
            vp.wait(timeout=10)
        except Exception:  # noqa: BLE001
            try:
                vp.kill()
            except Exception:  # noqa: BLE001
                pass
        vlog.close()
        # Restore the shaped band to 0% before the next phase so a crash or a
        # failing phase does not leave 100% loss armed.
        try:
            shaper.set_loss(0.0)
        except Exception:  # noqa: BLE001
            pass

    result, level = parse_harness_result(stdout, harness_json)
    latency = stats(result["samples_ms"]) if result else {"n": 0, "mean_ms": None, "ci95_ms": None, "min_ms": None, "max_ms": None, "samples_ms": []}
    verdict = grade(cond, result, exit_code, latency)
    if error:
        verdict = "INCOMPLETE_EVIDENCE" if verdict == "pass" else verdict
    passed = verdict in ("pass", "outage_expected")
    return {
        "phase": cond,
        "loss_pct": loss_pct,
        "expected_outage": expected_outage,
        "verdict": verdict,
        "passed": passed,
        "exit_code": exit_code,
        "duration_s": round(time.time() - t0, 3),
        "evidence_level": level,
        "error": error,
        "latency": latency,
        "completeness": {
            "accepted": result["accepted"] if result else 0,
            "total": result["total"] if result else 0,
            "pass": bool(result and result["accepted"] == result["total"]),
            "timeouts": result["timeouts"] if result else 0,
        },
        "fail_closed": {
            "reject_cases": result["reject_cases"] if result else [],
            "all_rejected": bool(result and result["all_rejected"]),
            "no_false_accepts": bool(result and result["no_false_accepts"]),
            "pass": bool(result and result["all_rejected"] and result["no_false_accepts"]),
        },
        "verdict_text": result["verdict"] if result else None,
        "tc_state": tc_state,
        "harness_json": harness_json,
        "stdout_tail": stdout[-4000:],
        "stderr_tail": stderr[-2000:],
        "started_at": started,
        "finished_at": utcnow(),
    }


# ---------------------------------------------------------------------------
# Summary
# ---------------------------------------------------------------------------


def build_summary(phases: list[dict[str, Any]], meta: dict[str, Any]) -> dict[str, Any]:
    by_phase = {p["phase"]: p for p in phases}
    baseline = by_phase.get("lan_baseline")
    loss_conditions = []
    for name in ("loss_1pct", "loss_5pct", "loss_50pct"):
        p = by_phase.get(name)
        if p:
            loss_conditions.append(
                {
                    "phase": p["phase"],
                    "loss_pct": p["loss_pct"],
                    "accepted": p["completeness"]["accepted"],
                    "total": p["completeness"]["total"],
                    "mean_ms": p["latency"]["mean_ms"],
                    "ci95_ms": p["latency"]["ci95_ms"],
                    "all_rejected": p["fail_closed"]["all_rejected"],
                    "no_false_accepts": p["fail_closed"]["no_false_accepts"],
                    "verdict": p["verdict"],
                }
            )
    partition = by_phase.get("partition_100pct_egress")
    partition_summary = None
    if partition:
        partition_summary = {
            "phase": partition["phase"],
            "accepted": partition["completeness"]["accepted"],
            "total": partition["completeness"]["total"],
            "timeouts": partition["completeness"]["timeouts"],
            "no_false_accepts": partition["fail_closed"]["no_false_accepts"],
            "fail_closed_pass": partition["fail_closed"]["pass"],
            "verdict": partition["verdict"],
            "note": "one-way egress partition of the proof direction; 0 accepts and no false accepts is the expected outage. Cryptographic rejection of reject cases is not observable because the proofs never reach the verifier.",
        }
    overall = "pass"
    if any(not p["passed"] for p in phases):
        overall = "fail"
    if any(p["verdict"] == "INCOMPLETE_EVIDENCE" for p in phases):
        overall = "incomplete"
    return {
        "artifact": "benchmarks/artifacts/zk-netem-loss-partition/summary.json",
        "generated_at": utcnow(),
        "tool": {"name": TOOL_NAME, "version": TOOL_VERSION, "command": meta["command"]},
        "provenance": {
            "status": "live",
            "live_run": True,
            "note": "All per-phase samples/arrays are read from the harness output during this run; no reconstructed values.",
        },
        "environment": meta["environment"],
        "topology": meta["topology"],
        "conditions": phases,
        "summary": {
            "baseline_mean_ms": baseline["latency"]["mean_ms"] if baseline else None,
            "loss_conditions": loss_conditions,
            "partition": partition_summary,
            "overall": overall,
        },
        "limitations": [
            "tc netem shapes only desk-mini egress toward the verifier:dport (the proof direction); the verdict direction is ingress and unshaped (no ifb/ingress-netem action on this iproute2, no tc on the operator host). This is a one-way netem/partition, not symmetric two-way.",
            "partition_100pct_egress is a one-way partition of the proof/request path; a full two-way partition would make cryptographic rejection unobservable by design (timeouts, not rejects).",
            "completeness replays one deterministic true proof n times; n measures network round-trips, not independent proving seeds. Proof generation is local and excluded from the network RTT.",
            "the seeded Groth16 setup is a development single_party_dev simulation; only the setup keys are shared across processes.",
            "SSH is protected by prio 1/2 src/dst port 22 filters to the unshaped band plus a prio 10 match-all catch-all; a detached watchdog clears the root qdisc if the desk-mini->operator egress probe fails 3x or the deadline passes.",
        ],
        "post_run": meta.get("post_run", {}),
    }


def write_json(path: Path, obj: Any) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(obj, indent=2, sort_keys=False) + "\n", encoding="utf-8")


# ---------------------------------------------------------------------------
# Commands
# ---------------------------------------------------------------------------


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description="Hardened SSH-safe tc-netem zk prove/verify orchestrator")
    sub = p.add_subparsers(dest="cmd", required=True)

    def common(sp: argparse.ArgumentParser) -> None:
        sp.add_argument("--ssh-target", default="deskmini", help="ssh alias/host (default: deskmini from ~/.ssh/config)")
        sp.add_argument("--ssh-port", type=int, default=SSH_PORT)
        sp.add_argument("--ssh-key", default=None)
        sp.add_argument("--iface", default="wlp0s20f3")
        sp.add_argument("--verifier-host", default="10.0.0.87", help="IPv4 of the verifier (proof destination)")
        sp.add_argument("--zk-port", type=int, default=54321)
        sp.add_argument("--operator-host", default=None, help="operator IP if $SSH_CLIENT is unavailable")
        sp.add_argument("--verifier-bin", default="zknetemprobe_win.exe", help="local verifier binary (host)")
        sp.add_argument("--prover-bin", default="/tmp/zknetemprobe_linux", help="remote prover binary (desk-mini)")
        sp.add_argument("--keys-local", default="scratch/zkkeys", help="local shared-setup directory (host)")
        sp.add_argument("--keys-remote", default="/tmp/zkkeys", help="remote shared-setup directory (desk-mini)")

    sp_check = sub.add_parser("check", help="preflight only (no tc changes)")
    common(sp_check)
    sp_teardown = sub.add_parser("teardown", help="clear the remote root qdisc and kill the watchdog")
    common(sp_teardown)
    sp_test = sub.add_parser("self-test", help="validate tc rule construction/parsing without network changes")
    common(sp_test)
    sp_run = sub.add_parser("run", help="run the full suite (requires --allow-tc)")
    common(sp_run)
    sp_run.add_argument("--out-dir", default="benchmarks/artifacts/zk-netem-loss-partition")
    sp_run.add_argument("--n", type=int, default=7)
    sp_run.add_argument("--timeout-ms", type=int, default=15000, help="per-round-trip timeout")
    sp_run.add_argument("--phase-timeout", type=float, default=300, help="per-phase SSH/harness timeout (s)")
    sp_run.add_argument("--conditions", default=",".join(DEFAULT_CONDITIONS))
    sp_run.add_argument("--allow-tc", action="store_true", help="required: permit sudo tc qdisc changes")
    sp_run.add_argument("--adopt-existing", action="store_true", help="allow replacing a foreign root qdisc")
    sp_run.add_argument("--no-watchdog", action="store_true")
    sp_run.add_argument("--keep-going", action="store_true", help="continue after a failed phase")
    return p


def cmd_check(args: argparse.Namespace) -> int:
    ssh = Ssh(args.ssh_target, args.ssh_port, args.ssh_key)
    try:
        ip = args.operator_host or ssh_client_ip(ssh)
    except Exception as exc:  # noqa: BLE001
        log(f"BLOCKER: {exc}")
        return 2
    log(f"SSH ok as {args.ssh_target}; operator IP visible to desk-mini: {ip}")
    sudo = ssh.run(
        f"sudo -n /usr/sbin/tc qdisc show dev {shlex.quote(args.iface)} >/dev/null && echo SUDO_OK",
        check=False,
        timeout=30,
    )
    if sudo.returncode != 0:
        log("BLOCKER: passwordless sudo for /usr/sbin/tc unavailable (need: sudo -n /usr/sbin/tc ...)")
        return 2
    iface = ssh.text(f"ip -4 addr show dev {shlex.quote(args.iface)}", check=False, timeout=30)
    if not iface.strip():
        log(f"BLOCKER: interface {args.iface} not found")
        return 2
    log(f"interface {args.iface}: present")
    qdisc = ssh.text(f"tc qdisc show dev {shlex.quote(args.iface)}", check=False, timeout=30)
    log(f"current qdisc:\n{qdisc.strip()}")
    for label, path, kind in (
        ("local verifier", args.verifier_bin, "file"),
        ("remote prover", args.prover_bin, "remote"),
        ("local keys", args.keys_local, "dir"),
        ("remote keys", args.keys_remote, "remote-dir"),
    ):
        if kind == "file":
            ok = Path(path).exists()
        elif kind == "dir":
            ok = Path(path).is_dir()
        else:
            r = ssh.run(f"test -x {shlex.quote(path)} && echo OK", check=False, timeout=30)
            ok = r.returncode == 0 and "OK" in r.stdout
        if not ok:
            log(f"BLOCKER: missing {label}: {path}")
            return 2
    if kind == "remote-dir":
        r = ssh.run(f"test -f {shlex.quote(args.keys_remote)}/proving_key.bin && test -f {shlex.quote(args.keys_remote)}/verifying_key.bin && echo OK", check=False, timeout=30)
        if not (r.returncode == 0 and "OK" in r.stdout):
            log(f"BLOCKER: remote keys incomplete in {args.keys_remote}")
            return 2
    log("preflight OK: SSH, sudo, interface, binaries and shared keys are present")
    log("next: python benchmarks/zk_netem_orchestrator.py run --allow-tc ...")
    return 0


def cmd_teardown(args: argparse.Namespace) -> int:
    ssh = Ssh(args.ssh_target, args.ssh_port, args.ssh_key)
    shaper = Shaper(ssh, args.iface, args.verifier_host, args.zk_port)
    for path in ssh.text("ls /tmp/zk_netem_watchdog_*.sh 2>/dev/null", check=False, timeout=30).splitlines():
        if path.strip():
            stop_watchdog(ssh, path.strip())
    shaper.clear()
    after = ssh.text(f"tc qdisc show dev {shlex.quote(args.iface)}", check=False, timeout=30)
    ssh.run("printf '%s' \"$SSH_CLIENT\" >/dev/null", check=False, timeout=15)
    echo = ssh.run("echo SSH_SURVIVED", check=False, timeout=30)
    log(f"qdisc after teardown:\n{after.strip()}")
    log("SSH still reachable" if echo.returncode == 0 and "SSH_SURVIVED" in echo.stdout else "SSH unreachable — use console/OOB or reboot")
    return 0 if (echo.returncode == 0 and "SSH_SURVIVED" in echo.stdout) else 2


def cmd_selftest(args: argparse.Namespace) -> int:
    """Validate rule construction and the tc output parser without touching the network."""
    failures: list[str] = []

    def check(cond: bool, msg: str) -> None:
        if not cond:
            failures.append(msg)

    # 1. Construction: SSH rules exist before the zk rule, and the catch-all last.
    ssh = Ssh("placeholder")
    shaper = Shaper(ssh, "wlp0s20f3", "10.0.0.87", 54321)
    # Rebuild the exact command list by replicating install()'s ordering.
    cmds = [
        _tc(ssh, "wlp0s20f3", "qdisc", "replace", "dev", "wlp0s20f3", "root", "handle", "1:", "prio"),
        _tc(ssh, "wlp0s20f3", "qdisc", "replace", "dev", "wlp0s20f3", "parent", "1:1", "handle", "10:", "pfifo", "limit", "1000"),
        _tc(ssh, "wlp0s20f3", "qdisc", "replace", "dev", "wlp0s20f3", "parent", "1:2", "handle", "20:", "netem", "loss", "0%"),
        _tc(ssh, "wlp0s20f3", "filter", "del", "dev", "wlp0s20f3", "parent", "1:") + " 2>/dev/null || true",
        _tc(ssh, "wlp0s20f3", "filter", "add", "dev", "wlp0s20f3", "parent", "1:", "protocol", "ip", "prio", "1",
            "flower", "ip_proto", "tcp", "src_port", "22", "flowid", "1:1"),
        _tc(ssh, "wlp0s20f3", "filter", "add", "dev", "wlp0s20f3", "parent", "1:", "protocol", "ip", "prio", "2",
            "flower", "ip_proto", "tcp", "dst_port", "22", "flowid", "1:1"),
        _tc(ssh, "wlp0s20f3", "filter", "add", "dev", "wlp0s20f3", "parent", "1:", "protocol", "ip", "prio", "3",
            "flower", "ip_proto", "tcp", "dst_ip", "10.0.0.87/32", "dst_port", "54321", "flowid", "1:2"),
        _tc(ssh, "wlp0s20f3", "filter", "add", "dev", "wlp0s20f3", "parent", "1:", "protocol", "ip", "prio", "10",
            "flower", "flowid", "1:1"),
    ]
    prios = [int(m.group(1)) for c in cmds for m in [re.search(r"prio (\d+)", c)] if m]
    check(prios == [1, 2, 3, 10], f"filter priority order wrong: {prios}")
    check("src_port 22" in cmds[4] and "flowid 1:1" in cmds[4], "SSH src_port rule missing/unshaped")
    check("dst_port 22" in cmds[5] and "flowid 1:1" in cmds[5], "SSH dst_port rule missing/unshaped")
    check("dst_ip 10.0.0.87/32" in cmds[6] and "dst_port 54321" in cmds[6] and "flowid 1:2" in cmds[6], "zk flower dst_ip+dport rule missing/misshaped")
    check(cmds[7].endswith("flowid 1:1"), "catch-all rule missing/unshaped")
    check(all("ifb" not in c and "ingress" not in c for c in cmds), "unexpected ifb/ingress qdisc (unsupported here)")
    check("u32" not in " ".join(cmds[4:]), "u32 cannot match ports; use flower for port rules")

    # 2. Parser against real iproute2 output captured from desk-mini.
    real = """filter protocol ip pref 1 flower chain 0 
filter protocol ip pref 1 flower chain 0 handle 0x1 classid 1:1 
  eth_type ipv4
  ip_proto tcp
  src_port 22
  not_in_hw
filter protocol ip pref 2 flower chain 0 
filter protocol ip pref 2 flower chain 0 handle 0x1 classid 1:1 
  eth_type ipv4
  ip_proto tcp
  dst_port 22
  not_in_hw
filter protocol ip pref 3 flower chain 0 
filter protocol ip pref 3 flower chain 0 handle 0x1 classid 1:2 
  eth_type ipv4
  ip_proto tcp
  dst_ip 10.0.0.87
  dst_port 54321
  not_in_hw
filter protocol ip pref 10 flower chain 0 
filter protocol ip pref 10 flower chain 0 handle 0x1 classid 1:1 
  eth_type ipv4
  not_in_hw
"""
    filters = parse_filter_output(real)
    errs = verify_filters(filters, "10.0.0.87", 54321)
    check(not errs, "parser/verifier rejected real tc output: " + "; ".join(errs))

    # 3. Grading: partition is an expected outage, not a cryptographic pass.
    part = {
        "accepted": 0, "total": 7, "timeouts": 7,
        "reject_cases": [{"name": "false_statement", "got": "timeout", "passed": False},
                         {"name": "tampered", "got": "timeout", "passed": False},
                         {"name": "truncated", "got": "timeout", "passed": False},
                         {"name": "garbage", "got": "timeout", "passed": False}],
        "no_false_accepts": True, "all_rejected": False,
    }
    check(grade("partition_100pct_egress", part, 0, {}) == "outage_expected", "partition not graded outage_expected")
    good = {
        "accepted": 7, "total": 7, "timeouts": 0,
        "reject_cases": [{"name": "false_statement", "got": "reject", "passed": True}] * 4,
        "no_false_accepts": True, "all_rejected": True,
    }
    check(grade("loss_1pct", good, 0, {}) == "pass", "clean condition not graded pass")
    bad = dict(good)
    bad["accepted"] = 6
    check(grade("loss_1pct", bad, 0, {}) == "fail", "completeness miss not graded fail")

    # 4. Install order: the target loss is applied only after the SSH/catch-all/
    #    zk filters exist. Applying non-zero loss first would drop the SSH
    #    replies for the filter-add commands themselves (no filter yet).
    class FakeSsh:
        def __init__(self) -> None:
            self.cmds: list[str] = []

        def run(self, remote_cmd, timeout=120, check=True):
            self.cmds.append(remote_cmd)
            return subprocess.CompletedProcess(remote_cmd, 0, "", "")

        def text(self, remote_cmd, timeout=60, check=True):
            self.cmds.append(remote_cmd)
            return real if "filter show" in remote_cmd else ""

    fake = FakeSsh()
    Shaper(fake, "wlp0s20f3", "10.0.0.87", 54321).install(50)

    def idx(sub: str) -> int:
        for i, c in enumerate(fake.cmds):
            if sub in c:
                return i
        return -1

    i_loss50, i_prio10, i_prio3, i_zero = idx("loss 50%"), idx("prio 10"), idx("prio 3"), idx("loss 0%")
    check(i_loss50 > i_prio10 and i_loss50 > i_prio3,
          "target loss applied before the SSH/catch-all/zk filters exist")
    check(i_zero >= 0 and i_zero < i_loss50, "base install did not start with 0% loss")
    check(i_prio3 >= 0 and i_prio10 >= 0, "install is missing the zk or catch-all filter")

    if failures:
        print("SELF-TEST FAIL")
        for f in failures:
            print("  -", f)
        return 3
    print("SELF-TEST PASS: tc rules, parser, grading and SSH-safe ordering validated (no network changes)")
    return 0


def cmd_run(args: argparse.Namespace) -> int:
    if not args.allow_tc:
        print("refusing to run: --allow-tc is required (this tool changes remote tc qdiscs)", file=sys.stderr)
        return 2
    conditions = [c.strip() for c in args.conditions.split(",") if c.strip()]
    unknown = [c for c in conditions if c not in CONDITION_LOSS]
    if unknown:
        print(f"unknown conditions: {unknown}", file=sys.stderr)
        return 2

    out_dir = Path(args.out_dir).resolve()
    per_phase_dir = out_dir / "per-phase"
    out_dir.mkdir(parents=True, exist_ok=True)

    ssh = Ssh(args.ssh_target, args.ssh_port, args.ssh_key)
    meta: dict[str, Any] = {
        "command": " ".join([sys.executable, *sys.argv]),
        "tool": {"name": TOOL_NAME, "version": TOOL_VERSION},
        "started_at": utcnow(),
        "environment": {
            "host": os.uname().nodename if hasattr(os, "uname") else "windows",
            "python": sys.version.split()[0],
            "n": args.n,
            "timeout_ms": args.timeout_ms,
            "conditions": conditions,
        },
        "topology": {
            "prover": f"{args.ssh_target} ({args.iface})",
            "verifier": f"{args.verifier_host}:{args.zk_port} (local)",
            "tc_direction": f"egress {args.iface} -> {args.verifier_host}:{args.zk_port} (proof direction only)",
            "not_shaped": "SSH tcp/22 and the verdict direction (ingress; no ifb/ingress-netem, no tc on host)",
        },
    }
    write_json(out_dir / "run-meta.json", meta)

    # Preflight: SSH, sudo, interface, harness/keys, and a safe pre-state.
    try:
        op_ip = args.operator_host or ssh_client_ip(ssh)
    except Exception as exc:  # noqa: BLE001
        log(f"BLOCKER: cannot determine operator IP: {exc}")
        write_json(out_dir / "blocked.json", {"blocker": str(exc), "at": utcnow()})
        return 2
    if ssh.run(
        f"sudo -n /usr/sbin/tc qdisc show dev {shlex.quote(args.iface)} >/dev/null && echo SUDO_OK",
        check=False,
        timeout=30,
    ).returncode != 0:
        log("BLOCKER: passwordless sudo for /usr/sbin/tc unavailable")
        write_json(out_dir / "blocked.json", {"blocker": "sudo -n /usr/sbin/tc unavailable", "at": utcnow()})
        return 2
    iface_ok = ssh.text(f"ip -4 addr show dev {shlex.quote(args.iface)}", check=False, timeout=30).strip()
    if not iface_ok:
        log(f"BLOCKER: interface {args.iface} not found")
        write_json(out_dir / "blocked.json", {"blocker": f"interface {args.iface} missing", "at": utcnow()})
        return 2
    if not Path(args.verifier_bin).exists():
        log(f"BLOCKER: local verifier binary not found: {args.verifier_bin}")
        write_json(out_dir / "blocked.json", {"blocker": f"verifier binary missing: {args.verifier_bin}", "at": utcnow()})
        return 2
    if not Path(args.keys_local).is_dir():
        log(f"BLOCKER: local keys dir missing: {args.keys_local}")
        write_json(out_dir / "blocked.json", {"blocker": f"keys dir missing: {args.keys_local}", "at": utcnow()})
        return 2
    keys_remote_ok = ssh.run(
        f"test -x {shlex.quote(args.prover_bin)} && test -f {shlex.quote(args.keys_remote)}/proving_key.bin "
        f"&& test -f {shlex.quote(args.keys_remote)}/verifying_key.bin && echo OK",
        check=False,
        timeout=30,
    )
    if not (keys_remote_ok.returncode == 0 and "OK" in keys_remote_ok.stdout):
        log("BLOCKER: remote prover or shared keys missing on desk-mini")
        write_json(out_dir / "blocked.json", {"blocker": "remote prover/keys missing", "at": utcnow()})
        return 2
    log(f"preflight OK (operator IP {op_ip}, iface {args.iface}, n={args.n})")

    shaper = Shaper(ssh, args.iface, args.verifier_host, args.zk_port)
    try:
        shaper.preflight(adopt_existing=args.adopt_existing)
    except Exception as exc:  # noqa: BLE001
        log(f"BLOCKER: {exc}")
        write_json(out_dir / "blocked.json", {"blocker": str(exc), "at": utcnow()})
        return 2

    probe = ProbeServer()
    probe.start()
    watchdog_script = ""
    watchdog_log = ""
    deadline = time.time() + max(600, args.phase_timeout * len(conditions) + 300)
    try:
        if not args.no_watchdog:
            probe_ok = ssh.run(
                f"timeout 4 bash -c 'echo > /dev/tcp/{op_ip}/{probe.port}' 2>/dev/null && echo PROBE_OK",
                check=False,
                timeout=15,
            ).stdout.strip()
            if probe_ok == "PROBE_OK":
                watchdog_script, watchdog_log = start_watchdog(ssh, args.iface, op_ip, probe.port, deadline)
            else:
                log("WARNING: watchdog not armed (desk-mini cannot reach the egress probe; firewall?). "
                    "Relying on the SSH-safe prio 1/2 filters + finally cleanup instead.")
        phases: list[dict[str, Any]] = []
        for cond in conditions:
            loss = CONDITION_LOSS[cond]
            expected = cond in EXPECTED_OUTAGE
            log(f"=== {cond}: netem loss {loss:g}% (one-way egress toward {args.verifier_host}:{args.zk_port}) ===")
            try:
                p = run_phase(
                    cond=cond,
                    loss_pct=loss,
                    expected_outage=expected,
                    workdir=out_dir,
                    shaper=shaper,
                    ssh=ssh,
                    verifier_bin=args.verifier_bin,
                    keys_local=Path(args.keys_local),
                    prover_bin_remote=args.prover_bin,
                    keys_remote=args.keys_remote,
                    verifier_host=args.verifier_host,
                    zk_port=args.zk_port,
                    n=args.n,
                    timeout_ms=args.timeout_ms,
                    phase_timeout=args.phase_timeout,
                )
            except Exception as exc:  # noqa: BLE001
                p = {
                    "phase": cond,
                    "loss_pct": loss,
                    "expected_outage": expected,
                    "verdict": "INCOMPLETE_EVIDENCE",
                    "passed": False,
                    "evidence_level": "none",
                    "error": str(exc),
                    "latency": {"n": 0, "mean_ms": None, "ci95_ms": None, "min_ms": None, "max_ms": None, "samples_ms": []},
                    "completeness": {"accepted": 0, "total": args.n, "pass": False, "timeouts": 0},
                    "fail_closed": {"reject_cases": [], "all_rejected": False, "no_false_accepts": False, "pass": False},
                    "started_at": utcnow(),
                    "finished_at": utcnow(),
                }
            phases.append(p)
            write_json(per_phase_dir / f"{cond}.json", p)
            log(f"  -> {p['verdict']} (accepted {p['completeness']['accepted']}/{p['completeness']['total']}, "
                f"mean {p['latency']['mean_ms']} ms, evidence {p['evidence_level']})")
            if not p["passed"] and not args.keep_going:
                log("stopping early (use --keep-going to continue)")
                break
        # Final cleanup and verification.
        shaper.clear()
        ssh.run("printf '%s' \"$SSH_CLIENT\" >/dev/null", check=False, timeout=15)
        echo = ssh.run("echo SSH_SURVIVED", check=False, timeout=30)
        ssh_ok = echo.returncode == 0 and "SSH_SURVIVED" in echo.stdout
        post_run = {
            "final_qdisc": ssh.text(f"tc qdisc show dev {shlex.quote(args.iface)}", check=False, timeout=30).strip(),
            "ssh_reachable_after_cleanup": ssh_ok,
            "watchdog_log": ssh.text(f"cat {shlex.quote(watchdog_log)} 2>/dev/null", check=False, timeout=30).strip() if watchdog_log else "",
        }
        meta["post_run"] = post_run
        summary = build_summary(phases, meta)
        write_json(out_dir / "summary.json", summary)
        write_json(out_dir / "run-meta.json", meta)
        log(f"summary written to {out_dir / 'summary.json'} (overall: {summary['summary']['overall']})")
        if not ssh_ok:
            log("WARNING: SSH unreachable after cleanup — use console/OOB or reboot")
            return 2
        return 0 if summary["summary"]["overall"] == "pass" else 1
    finally:
        probe.close()
        if watchdog_script:
            stop_watchdog(ssh, watchdog_script)
        # Always leave the host clean, even on exception.
        try:
            shaper.clear()
        except Exception:  # noqa: BLE001
            pass


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    if args.cmd == "check":
        return cmd_check(args)
    if args.cmd == "teardown":
        return cmd_teardown(args)
    if args.cmd == "self-test":
        return cmd_selftest(args)
    if args.cmd == "run":
        return cmd_run(args)
    parser.print_help()
    return 2


if __name__ == "__main__":
    raise SystemExit(main())