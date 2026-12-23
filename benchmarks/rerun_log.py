#!/usr/bin/env python3
"""Rerun/flake logging for benchmark evidence (issue #701 slice two).

Records every benchmark run as one append-only JSONL line, so reruns accumulate
and a per-area flake rate can be computed. A gate that flakes above
``--threshold`` is reported and must NOT be made a required merge gate until the
flake is measured (see #699); it is quarantined with a linked fix issue instead.

Commands:
  python3 benchmarks/rerun_log.py --record --report benchmarks/artifacts/full_suite/report.json
      record the current run, then print the flake table
  python3 benchmarks/rerun_log.py --report
      just print the current flake table

Log: benchmarks/reruns.jsonl (one line per run: ts, commit + commit_source,
generated_utc, host_label, counts, per-area status). `commit` is the full_suite
snapshot SHA from git rev-parse HEAD (or --commit/$SMP_BENCH_COMMIT); it is
never replaced by generated_utc, because a timestamp is not a commit (#717).
Flake rate per area = runs where it was not ok / runs.
"""

from __future__ import annotations

import argparse
import json
import sys
from collections import Counter, defaultdict
from datetime import datetime, timezone
from pathlib import Path

REPO = Path(__file__).resolve().parents[1]
LOG = REPO / "benchmarks" / "reruns.jsonl"
DEFAULT_THRESHOLD = 0.20


def _load() -> list[dict]:
    if not LOG.exists():
        return []
    out = []
    for line in LOG.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if line:
            try:
                out.append(json.loads(line))
            except json.JSONDecodeError:
                continue
    return out


def _record(report: dict) -> None:
    matrix = report.get("matrix", {})
    counts: Counter = Counter()
    per_area = {}
    for area, v in matrix.items():
        s = v.get("status", "gap") if isinstance(v, dict) else "gap"
        counts[s] += 1
        per_area[area] = s
    commit = report.get("commit") or ""
    rec = {
        "ts": datetime.now(timezone.utc).isoformat(),
        # The committing SHA is the provenance field. Do NOT fall back to
        # generated_utc: a timestamp is not a commit and would misattribute
        # a run to a code state that never produced it (#717).
        "commit": commit,
        "commit_source": report.get("commit_source") or ("missing" if not commit else "unknown"),
        "generated_utc": report.get("generated_utc", ""),
        "snapshot_max_age_hours": report.get("snapshot_max_age_hours"),
        "stale_after_utc": report.get("stale_after_utc"),
        "host_label": report.get("host_label", "unspecified"),
        "counts": dict(counts),
        "areas": per_area,
    }
    LOG.parent.mkdir(parents=True, exist_ok=True)
    with LOG.open("a", encoding="utf-8") as fh:
        fh.write(json.dumps(rec, sort_keys=True) + "\n")


def _report(threshold: float) -> int:
    runs = _load()
    if not runs:
        print("No rerun data yet (run full_suite with --record). Flake rate: unknown.")
        return 0
    missing_commit = sum(1 for r in runs if not r.get("commit"))
    if missing_commit:
        print(f"WARNING: {missing_commit}/{len(runs)} logged run(s) have no commit "
              "(older records); provenance is incomplete for those runs.")
    per_area = defaultdict(lambda: [0, 0])
    for r in runs:
        for area, st in r.get("areas", {}).items():
            per_area[area][0] += 1
            if st != "ok":
                per_area[area][1] += 1
    print(f"Reruns logged: {len(runs)}")
    print(f"{'area':<34}{'runs':>5}{'not-ok':>8}{'flake':>8}  flag")
    flagged = False
    for area in sorted(per_area, key=lambda a: -(per_area[a][1] / max(1, per_area[a][0]))):
        n, bad = per_area[area]
        rate = bad / n
        flag = "QUARANTINE" if (n >= 2 and rate > threshold) else ""
        if flag:
            flagged = True
        print(f"{area:<34}{n:>5}{bad:>8}{rate:>8.1%}  {flag}")
    print(f"\nThreshold: {threshold:.0%} (above -> quarantine, do not make required; #699)")
    if flagged:
        print("\nQuarantined areas need a linked fix issue before they can be a required gate.")
        return 1
    return 0


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--record", action="store_true", help="append a run from --report to the log")
    ap.add_argument(
        "--report",
        action="store_true",
        help="print the flake table; also the report input for --record",
    )
    ap.add_argument("--threshold", type=float, default=DEFAULT_THRESHOLD)
    ap.add_argument("path", nargs="?", help="full_suite report.json to record (with --record)")
    args = ap.parse_args(argv)

    if args.record:
        if not args.path:
            ap.error("--record needs a report path")
        report = json.loads(Path(args.path).read_text(encoding="utf-8"))
        _record(report)
        print(f"recorded run -> {LOG.relative_to(REPO)}")
    if args.report or args.record:
        return _report(args.threshold)
    ap.print_help()
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
