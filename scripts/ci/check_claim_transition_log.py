#!/usr/bin/env python3
"""Require a numeric PR link on every claim-transition entry.

proofs/CLAIM_TRANSITIONS.md is the append-only audit record for claim Status
changes. An entry that says #TBD (or has no PR link at all) cannot be traced
to the change that produced it, which is exactly the failure mode this log
exists to prevent. This gate rejects placeholders everywhere and requires a
numeric PR on entries dated on/after REQUIRED_FROM. Entries before that date
predate the PR-link convention; their missing links are warnings, not
failures, so the gate does not block on historical debt.

Usage:
    python3 scripts/ci/check_claim_transition_log.py
    python3 scripts/ci/check_claim_transition_log.py --transitions <path>
"""

from __future__ import annotations

import argparse
import re
import sys
from datetime import date
from pathlib import Path

DEFAULT_TRANSITIONS = Path("proofs/CLAIM_TRANSITIONS.md")
REQUIRED_FROM = date(2026, 12, 2)

# Real entry headings: "### YYYY-MM-DD -- Row <id> (...): <description>".
# The template's literal "<YYYY-MM-DD>" and "<id>" are not real dates, so they
# do not match and are not mistaken for entries.
HEADING_RE = re.compile(r"^#{1,6}\s+(\d{4}-\d{2}-\d{2})\s+--\s+Row\s+(\S+)", re.MULTILINE)
# The required citation line, e.g. "- **PR:** #493".
PR_RE = re.compile(r"^\s*-\s*\*\*PR:\*\*\s*#(\d+)\s*$", re.MULTILINE)
# Any placeholder PR token anywhere in the log is a defect, including prose.
PLACEHOLDER_RE = re.compile(r"#(?:TBD|TODO|N/?A|UNKNOWN)\b", re.IGNORECASE)


def parse_entries(text: str) -> list[dict[str, object]]:
    """Split the log into entries keyed by their real-date heading."""
    entries: list[dict[str, object]] = []
    current: dict[str, object] | None = None

    for line_no, line in enumerate(text.splitlines(), 1):
        heading = HEADING_RE.match(line)
        if heading:
            if current is not None:
                entries.append(current)
            current = {
                "heading": line,
                "line": line_no,
                "date": heading.group(1),
                "row": heading.group(2),
                "pr": None,
                "pr_line": None,
            }
        elif current is not None:
            pr = PR_RE.match(line)
            if pr:
                current["pr"] = int(pr.group(1))
                current["pr_line"] = line_no

    if current is not None:
        entries.append(current)
    return entries


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--transitions",
        type=Path,
        default=DEFAULT_TRANSITIONS,
        help="Path to proofs/CLAIM_TRANSITIONS.md (default: repo default)",
    )
    args = parser.parse_args()

    path = args.transitions
    if not path.exists():
        print(f"claim transition log check failed: missing {path}", file=sys.stderr)
        return 1

    text = path.read_text(encoding="utf-8")
    failures: list[str] = []
    warnings: list[str] = []

    for match in PLACEHOLDER_RE.finditer(text):
        line_no = text.count("\n", 0, match.start()) + 1
        failures.append(f"line {line_no}: placeholder PR link {match.group(0)!r}")

    entries = parse_entries(text)
    if not entries:
        failures.append("no transition entries found")

    for entry in entries:
        if entry["pr"] is None:
            entry_date = date.fromisoformat(str(entry["date"]))
            if entry_date >= REQUIRED_FROM:
                failures.append(
                    f"line {entry['line']} (Row {entry['row']}): missing numeric PR link"
                )
            else:
                warnings.append(
                    f"line {entry['line']} (Row {entry['row']}): historical entry "
                    f"without a PR link (pre-{REQUIRED_FROM.isoformat()})"
                )
        elif int(entry["pr"]) <= 0:
            failures.append(
                f"line {entry['pr_line']} (Row {entry['row']}): PR number must be positive"
            )

    for warning in warnings:
        print(f"warning: {warning}", file=sys.stderr)

    if failures:
        print("claim transition log check failed", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
        return 1

    print(
        "claim transition log check passed: "
        f"{len(entries)} entries; all entries dated on/after "
        f"{REQUIRED_FROM.isoformat()} have numeric PR links"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
