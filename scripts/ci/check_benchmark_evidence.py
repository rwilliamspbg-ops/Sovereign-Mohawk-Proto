#!/usr/bin/env python3
"""CI gate: committed benchmark evidence must be generated, strict-JSON, host-clean.

Issue #701. Three invariants over ``benchmarks/artifacts/``:

  1. Single source of truth — every committed ``summary.csv`` under
     ``benchmarks/artifacts/full_suite/`` must equal
     ``render_summary_rows(report.json)`` from ``benchmarks/full_suite.py``.
     A hand-edited / hand-copied summary fails here.
  2. Strict JSON — every committed ``*.json`` parses with ``allow_nan=False``
     (no ``NaN``/``Infinity``), i.e. is valid strict JSON a third party can load.
  3. Host hygiene — no hostname / LAN identifiers (private IPv4, MAC, ``*.local``,
     ``DESKTOP-*`` hostnames, ``ssid``) in committed evidence. A coarse
     ``host_label`` machine class is allowed; a specific host identity is not.

Run from the repo root:  python3 scripts/ci/check_benchmark_evidence.py
Pass ``--fix`` to regenerate a divergent summary.csv in place.
"""

from __future__ import annotations

import argparse
import csv
import importlib.util
import io
import json
import re
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parents[2]
ART = REPO / "benchmarks" / "artifacts"
FULL_SUITE = REPO / "benchmarks" / "full_suite.py"

# Host / LAN identity patterns. Deliberately specific: these are identifiers, not
# evidence. `host_label` (e.g. "windows+deskmini") is a machine *class* and is fine.
HOST_PATTERNS = [
    (
        "private IPv4",
        re.compile(
            r"\b(?:10\.\d{1,3}\.\d{1,3}\.\d{1,3}"
            r"|192\.168\.\d{1,3}\.\d{1,3}"
            r"|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3})\b"
        ),
    ),
    ("MAC address", re.compile(r"\b(?:[0-9a-fA-F]{2}:){5}[0-9a-fA-F]{2}\b")),
    ("mDNS/.local host", re.compile(r"\b[\w-]+\.local\b")),
    ("DESKTOP-* hostname", re.compile(r"\bDESKTOP-[A-Z0-9]{4,}\b", re.IGNORECASE)),
    ("wifi ssid field", re.compile(r"\bssid\b", re.IGNORECASE)),
    ("host NIC name", re.compile(r"\b(?:wlp|wlan|enp|eno)\d\w*\b")),
]


def _load_full_suite():
    spec = importlib.util.spec_from_file_location("full_suite", FULL_SUITE)
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


def _json_files() -> list[Path]:
    return sorted(p for p in ART.rglob("*.json") if p.is_file())


def _all_files() -> list[Path]:
    return sorted(p for p in ART.rglob("*") if p.is_file())


def check_strict_json(files: list[Path]) -> list[str]:
    bad = []
    for p in files:
        raw = p.read_text(encoding="utf-8", errors="replace")
        try:
            json.loads(
                raw,
                parse_constant=lambda c: (_ for _ in ()).throw(
                    ValueError(f"non-strict constant {c}")
                ),
            )
        except Exception as e:  # noqa: BLE001
            bad.append(f"{p.relative_to(REPO)}: not valid strict JSON: {e}")
    return bad


def check_host_hygiene(files: list[Path]) -> list[str]:
    bad = []
    for p in files:
        text = p.read_text(encoding="utf-8", errors="replace")
        for name, rx in HOST_PATTERNS:
            m = rx.search(text)
            if m:
                bad.append(
                    f"{p.relative_to(REPO)}: {name} identifier {m.group(0)!r} "
                    "leaked into committed evidence"
                )
    return bad


def _summary_pairs() -> list[tuple[Path, Path]]:
    """(report.json, summary.csv) pairs ``full_suite.py`` generates.

    Scoped to ``artifacts/full_suite/``: other artifact dirs (wan_distributed_*,
    adaptive_*, zk-netem-*) are produced by their own drivers with their own
    summary schema and must not be checked against this renderer.
    """
    pairs = []
    for rep in sorted((ART / "full_suite").rglob("report.json")):
        summ = rep.with_name("summary.csv")
        if summ.is_file():
            pairs.append((rep, summ))
    return pairs


def check_single_source(fix: bool) -> list[str]:
    fs = _load_full_suite()
    bad = []
    for rep, summ in _summary_pairs():
        report = json.loads(rep.read_text(encoding="utf-8"))
        expected_rows = fs.render_summary_rows(report)
        buf = io.StringIO()
        csv.writer(buf).writerows(expected_rows)
        committed = open(summ, encoding="utf-8", newline="").read()
        if _rows(committed) == _rows(buf.getvalue()):
            continue
        if fix:
            summ.write_text(buf.getvalue(), encoding="utf-8", newline="")
            continue
        bad.append(
            f"{summ.relative_to(REPO)}: diverges from "
            f"{rep.relative_to(REPO)} (regenerate with --fix); the committed "
            "summary is hand-edited, not generated"
        )
    return bad


def _rows(csv_text: str) -> list[list[str]]:
    return list(csv.reader(io.StringIO(csv_text, newline="")))


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument(
        "--fix", action="store_true", help="regenerate divergent summary.csv from report.json"
    )
    args = ap.parse_args(argv)

    files = _json_files()
    problems = (
        check_strict_json(files) + check_host_hygiene(_all_files()) + check_single_source(args.fix)
    )
    if problems:
        print("Benchmark evidence check FAILED (#701):", file=sys.stderr)
        for p in problems:
            print(f"  - {p}", file=sys.stderr)
        return 1
    print(
        f"Benchmark evidence check OK: {len(files)} JSON strict, {len(_all_files())} files host-clean; "
        f"{len(_summary_pairs())} summary.csv generated from report.json"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
