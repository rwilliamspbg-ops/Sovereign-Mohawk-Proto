#!/usr/bin/env python3
"""Fail on exact-epsilon prose and require the DP accounting boundary.

This is a claim-lint, not a DP proof. It scans tracked documentation for
absolute "exact epsilon" language and requires the r734 accounting boundary
page to state the q^2, n_used, Multi-Krum, and FEMNIST caveats.
"""
from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
BOUNDARY = ROOT / "docs/DP_ACCOUNTING_BOUNDARY.md"

FORBIDDEN = re.compile(
    r"(?i)(?:exact|strictly exact)\s+(?:the\s+)?(?:achieved\s+)?epsilon\b"
    r"|\bepsilon\s+is\s+exact\b"
    r"|\bachieved\s+epsilon\s+is\s+exact\b"
)
EXEMPT = {
    BOUNDARY,
    Path(__file__).resolve(),
}
SCAN_GLOBS = ("README.md", "docs/*.md", "benchmarks/cifar10_byzantine/*.md")


def main() -> int:
    if not BOUNDARY.is_file():
        print(f"FAIL: missing {BOUNDARY.relative_to(ROOT)}")
        return 1
    boundary = BOUNDARY.read_text(encoding="utf-8", errors="replace")
    required = ("q^2", "n_used", "Multi-Krum", "FEMNIST", "5%", "not a formal")
    missing = [token for token in required if token not in boundary]
    if missing:
        print(f"FAIL: boundary missing markers: {missing}")
        return 1

    failures: list[str] = []
    scanned = 0
    for pattern in SCAN_GLOBS:
        for path in ROOT.glob(pattern):
            if path in EXEMPT or not path.is_file():
                continue
            scanned += 1
            for lineno, line in enumerate(
                path.read_text(encoding="utf-8", errors="replace").splitlines(), 1
            ):
                if FORBIDDEN.search(line):
                    failures.append(f"{path.relative_to(ROOT)}:{lineno}: {line.strip()}")

    if failures:
        print("FAIL: exact-epsilon claim language found:")
        for failure in failures:
            print(f"  {failure}")
        print(
            "Use 'zCDP-derived total budget' / 'not an exact guarantee' and link "
            "docs/DP_ACCOUNTING_BOUNDARY.md."
        )
        return 1

    print(
        f"PASS: scanned {scanned} docs; no exact-epsilon claim language; "
        f"boundary markers present ({', '.join(required)})."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
