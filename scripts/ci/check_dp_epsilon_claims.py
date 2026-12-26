#!/usr/bin/env python3
"""Fail on exact-epsilon prose and require the DP accounting boundary.

This is a claim-lint, not a DP proof. The r734 ``achieved_epsilon`` value is
a zCDP-derived total budget: the q^2 Poisson-subsampling factor is exact at
q=1 and leading-order for small q, the budget denominator uses the expected
selected count while realized noise uses ``n_used``, and Multi-Krum selection
is data-dependent. It must never be relabeled as an exact ``(epsilon,
delta)`` guarantee.

The lint scans public claim surfaces (root/docs/benchmark markdown plus the
benchmark code that emits the budget), forbids affirmative exact-epsilon
wording (negated boundary wording such as "not an exact guarantee" is
allowed), and requires the boundary markers to stay present in
``docs/DP_ACCOUNTING_BOUNDARY.md``, ``dp_composition.py``, and ``harness.py``.
It is wired into CI through ``check_claim_boundary_enforcement.py``.
"""

from __future__ import annotations

import argparse
import re
from pathlib import Path

DEFAULT_ROOT = Path(__file__).resolve().parents[2]
BOUNDARY_REL = "docs/DP_ACCOUNTING_BOUNDARY.md"
CODE_SURFACES = (
    "benchmarks/cifar10_byzantine/dp_composition.py",
    "benchmarks/cifar10_byzantine/harness.py",
)
SCAN_GLOBS = ("*.md", "docs/**/*.md", "benchmarks/**/*.md")

# Negated boundary wording is the required label, not a violation. Strip it
# before searching so "not an exact (epsilon, delta) guarantee" passes while
# the affirmative form fails.
NEGATED = re.compile(r"(?i)\b(?:not|no|never)\s+(?:an?\s+)?(?:exact|formal)\b")

FORBIDDEN = re.compile(
    r"(?i)(?:exact|strictly exact)\s+(?:the\s+)?(?:achieved\s+)?epsilon\b"
    r"|\bepsilon\s+is\s+exact\b"
    r"|\bachieved[_ ]epsilon\s+is\s+exact\b"
    r"|\bexact\s+\(?\s*(?:epsilon|ε)\s*[,)]\s*(?:delta|δ)?\s*\)?\s+guarantee\b"
    r"|\bexact\s+(?:dp|differential[ -]privacy)\s+guarantee\b"
    r"|\bepsilon\s+guarantee\s+is\s+exact\b"
    r"|[\"']achieved_epsilon_is_exact[\"']\s*[:=]\s*(?:true|True)\b"
)

BOUNDARY_MARKERS = (
    "q^2",
    "n_used",
    "expected",
    "Multi-Krum",
    "FEMNIST",
    "5%",
    "not a formal",
    "derived budget",
)
CODE_MARKERS = {
    "benchmarks/cifar10_byzantine/dp_composition.py": (
        "achieved_epsilon_zcdp_derived",
        '"achieved_epsilon_is_exact": False',
        "expected_n_denominator",
        "Multi-Krum selection is data-dependent",
        "~5%",
        "DP_ACCOUNTING_BOUNDARY",
    ),
    "benchmarks/cifar10_byzantine/harness.py": (
        "not an exact",
        "expected selected count",
        "n_used",
        "Multi-Krum selection is data-dependent",
        "FEMNIST",
        "~5%",
    ),
}


def find_violations(text: str) -> list[tuple[int, str]]:
    """Return (lineno, line) for affirmative exact-epsilon wording."""
    violations: list[tuple[int, str]] = []
    for lineno, line in enumerate(text.splitlines(), 1):
        if FORBIDDEN.search(NEGATED.sub("", line)):
            violations.append((lineno, line.strip()))
    return violations


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo-root", default=str(DEFAULT_ROOT))
    args = parser.parse_args(argv)
    root = Path(args.repo_root).resolve()
    boundary = root / BOUNDARY_REL
    exempt = {boundary, Path(__file__).resolve()}

    if not boundary.is_file():
        print(f"FAIL: missing {BOUNDARY_REL}")
        return 1
    boundary_text = boundary.read_text(encoding="utf-8", errors="replace")
    missing = [token for token in BOUNDARY_MARKERS if token not in boundary_text]
    if missing:
        print(f"FAIL: boundary missing markers: {missing}")
        return 1

    failures: list[str] = []
    for rel, markers in CODE_MARKERS.items():
        path = root / rel
        if not path.is_file():
            failures.append(f"{rel}: missing code claim surface")
            continue
        text = path.read_text(encoding="utf-8", errors="replace")
        for token in markers:
            if token not in text:
                failures.append(f"{rel}: missing required marker {token!r}")

    scanned: set[Path] = set()
    for pattern in SCAN_GLOBS:
        scanned.update(p for p in root.glob(pattern) if p.is_file())
    scanned.update(root / rel for rel in CODE_SURFACES)
    for path in sorted(scanned):
        if path in exempt or not path.is_file():
            continue
        text = path.read_text(encoding="utf-8", errors="replace")
        for lineno, line in find_violations(text):
            failures.append(f"{path.relative_to(root)}:{lineno}: {line}")

    if failures:
        print("FAIL: DP epsilon claim-boundary violations:")
        for failure in failures:
            print(f"  {failure}")
        print(
            "Use 'zCDP-derived total budget' / 'not an exact guarantee' and link "
            "docs/DP_ACCOUNTING_BOUNDARY.md."
        )
        return 1

    print(
        f"PASS: scanned {len(scanned)} claim surfaces; no affirmative "
        "exact-epsilon language; boundary and code markers present "
        f"({', '.join(BOUNDARY_MARKERS)})."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
