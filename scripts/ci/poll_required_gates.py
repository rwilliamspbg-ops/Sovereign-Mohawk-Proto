#!/usr/bin/env python3
"""Poll GitHub check runs for the gates applicable to a PR head.

The required-gates aggregator is one check, but branch protection cannot
express "only run this for proof paths".  This script turns the applicable
gate list into a pass/fail verdict by inspecting the check runs for the same
head SHA:

* every applicable gate must have a completed check run with conclusion
  ``success``;
* a gate that is missing, skipped, failed, cancelled, or timed out is a
  failure (a missing gate is treated as failure, never as a pass);
* pending gates are polled until the deadline.

It exits non-zero on any failure, so the aggregator job -- and therefore the
required check -- goes red.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
import time
from pathlib import Path
from typing import Any

SKIPPED_CONCLUSIONS = {"skipped", "cancelled", "timed_out", "action_required", "stale"}
FAILURE_CONCLUSIONS = {
    "failure",
    "skipped",
    "cancelled",
    "timed_out",
    "action_required",
    "stale",
}


def fetch_check_runs(repo: str, sha: str) -> dict[str, dict[str, Any]]:
    """Return the latest GitHub-Actions check run per check name for ``sha``."""
    cmd = [
        "gh",
        "api",
        f"repos/{repo}/commits/{sha}/check-runs",
        "--paginate",
        "--slurp",
    ]
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if proc.returncode != 0:
        raise RuntimeError(f"gh api failed: {proc.stderr.strip()}")

    pages = json.loads(proc.stdout)
    runs: list[dict[str, Any]] = []
    for page in pages:
        runs.extend(page.get("check_runs", []))

    latest: dict[str, tuple[tuple[str, str, int], dict[str, Any]]] = {}
    for run in runs:
        if run.get("app", {}).get("slug") != "github-actions":
            continue
        name = run.get("name") or ""
        if not name or name == "required-gates":
            continue
        key = (
            run.get("started_at") or "",
            run.get("completed_at") or "",
            int(run.get("id") or 0),
        )
        if name not in latest or key > latest[name][0]:
            latest[name] = (key, run)
    return {name: value[1] for name, value in latest.items()}


def evaluate(
    gates: list[str], runs: dict[str, dict[str, Any]]
) -> tuple[list[str], list[str], list[str]]:
    """Return (failed, pending, missing) for the applicable gates."""
    failed: list[str] = []
    pending: list[str] = []
    missing: list[str] = []
    for gate in gates:
        run = runs.get(gate)
        if run is None:
            missing.append(gate)
            continue
        status = (run.get("status") or "").lower()
        conclusion = (run.get("conclusion") or "").lower()
        if status != "completed":
            pending.append(gate)
        elif conclusion != "success":
            failed.append(gate)
    return failed, pending, missing


def load_plan(path: str) -> dict[str, Any]:
    return json.loads(Path(path).read_text(encoding="utf-8"))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--plan",
        required=True,
        help="JSON file with an object containing a 'gates' array",
    )
    parser.add_argument("--repo", required=True, help="OWNER/REPO")
    parser.add_argument("--sha", required=True, help="Head SHA to inspect")
    parser.add_argument(
        "--interval", type=int, default=30, help="Poll interval in seconds"
    )
    parser.add_argument(
        "--timeout-seconds", type=int, default=7200, help="Overall poll deadline"
    )
    parser.add_argument(
        "--summary-file",
        help="Append a human-readable summary to this file (e.g. $GITHUB_STEP_SUMMARY)",
    )
    args = parser.parse_args(argv)

    plan = load_plan(args.plan)
    gates = [str(gate) for gate in plan.get("gates", [])]
    if not gates:
        print("No applicable gates; nothing to poll.")
        return 0

    deadline = time.monotonic() + max(args.timeout_seconds, 1)
    attempt = 0
    while True:
        attempt += 1
        try:
            runs = fetch_check_runs(args.repo, args.sha)
        except RuntimeError as exc:
            print(f"::error::Could not read check runs: {exc}")
            return 1

        failed, pending, missing = evaluate(gates, runs)
        if failed:
            print(f"::error::Applicable gate(s) not green: {', '.join(failed)}")
            for gate in failed:
                run = runs[gate]
                print(
                    f"  - {gate}: {run.get('conclusion')} "
                    f"({run.get('started_at') or 'unknown start'})"
                )
            _summary(args.summary_file, gates, runs, failed, pending, missing)
            return 1

        if not pending and not missing:
            print("All applicable gates are green for this head SHA:")
            for gate in gates:
                print(f"  - {gate}: success")
            _summary(args.summary_file, gates, runs, failed, pending, missing)
            return 0

        remaining = int(deadline - time.monotonic())
        if remaining <= 0:
            print("::error::Timed out waiting for applicable gates.")
            if missing:
                print(
                    f"  Missing check runs (workflow did not run?): {', '.join(missing)}"
                )
            if pending:
                print(f"  Still pending: {', '.join(pending)}")
            _summary(args.summary_file, gates, runs, failed, pending, missing)
            return 1

        print(
            f"attempt {attempt}: {len(gates) - len(pending) - len(missing)}/"
            f"{len(gates)} gates green; {len(pending)} pending, {len(missing)} missing; "
            f"{remaining}s left"
        )
        time.sleep(args.interval)


def _summary(
    path: str | None,
    gates: list[str],
    runs: dict[str, dict[str, Any]],
    failed: list[str],
    pending: list[str],
    missing: list[str],
) -> None:
    if not path:
        return
    lines = [
        "",
        "### Required-gates aggregator",
        "",
        "| gate | result |",
        "| --- | --- |",
    ]
    for gate in gates:
        run = runs.get(gate)
        if run is None:
            result = "MISSING (treated as failure)"
        elif (run.get("status") or "").lower() != "completed":
            result = f"pending ({run.get('status')})"
        elif (run.get("conclusion") or "").lower() == "success":
            result = "success"
        else:
            result = f"FAILED ({run.get('conclusion')})"
        if gate in failed:
            result = "**failed**"
        elif gate in pending:
            result = "pending"
        elif gate in missing:
            result = "missing"
        lines.append(f"| `{gate}` | {result} |")
    lines.append("")
    lines.append(f"Failed: {', '.join(failed) or 'none'}  ")
    lines.append(f"Pending: {', '.join(pending) or 'none'}  ")
    lines.append(f"Missing: {', '.join(missing) or 'none'}")
    with open(path, "a", encoding="utf-8") as fh:
        fh.write("\n".join(lines) + "\n")


if __name__ == "__main__":
    sys.exit(main())
