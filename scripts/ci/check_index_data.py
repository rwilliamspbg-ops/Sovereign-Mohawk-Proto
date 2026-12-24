#!/usr/bin/env python3
"""Verify index.html's published numbers against the repository's own artifacts.

This is intentionally a static guard, not a proof checker: it recomputes the
counts that the page prints and fails CI when the page drifts. The GigaLean
numbers are a frozen 2026-12-24 review snapshot; refresh them when the review
queue changes (see the README listing for the full 19-row table).
"""

from __future__ import annotations

import json
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
INDEX = ROOT / "index.html"


def fail(message: str) -> None:
    print(f"FAIL: {message}", file=sys.stderr)
    raise SystemExit(1)


def git_ls(*args: str) -> list[str]:
    result = subprocess.run(
        ["git", "-C", str(ROOT), "ls-files", *args],
        check=True,
        capture_output=True,
        text=True,
    )
    return [line for line in result.stdout.splitlines() if line]


def strip_lean(source: str) -> str:
    """Remove comments and string literals so keyword counts are honest."""
    out: list[str] = []
    i = 0
    n = len(source)
    while i < n:
        if source.startswith("/-", i):
            depth = 1
            i += 2
            while i < n and depth:
                if source.startswith("/-", i):
                    depth += 1
                    i += 2
                elif source.startswith("-/", i):
                    depth -= 1
                    i += 2
                else:
                    i += 1
        elif source.startswith("--", i):
            j = source.find("\n", i)
            i = n if j < 0 else j + 1
        elif source[i] == '"':
            i += 1
            while i < n:
                if source[i] == "\\":
                    i += 2
                elif source[i] == '"':
                    i += 1
                    break
                else:
                    i += 1
        else:
            out.append(source[i])
            i += 1
    return "".join(out)


def lean_stats() -> dict[str, int | list[str]]:
    files = git_ls("*.lean")
    formal = [f for f in files if f.startswith("proofs/LeanFormalization/")]
    lines = sum(
        len((ROOT / f).read_text(encoding="utf-8", errors="replace").splitlines()) for f in files
    )

    keys = [
        "theorem",
        "lemma",
        "def",
        "structure",
        "inductive",
        "abbrev",
        "instance",
        "example",
        "opaque",
    ]
    counts = {k: 0 for k in keys + ["sorry", "admit", "axiom", "native_decide"]}
    for f in files:
        stripped = strip_lean((ROOT / f).read_text(encoding="utf-8", errors="replace"))
        for key in counts:
            counts[key] += len(re.findall(r"\b" + key + r"\b", stripped))

    return {
        "files": len(files),
        "formal": len(formal),
        "lines": lines,
        "declarations": sum(counts[k] for k in keys),
        "sorry": counts["sorry"],
        "admit": counts["admit"],
        "axiom": counts["axiom"],
        "native_decide": counts["native_decide"],
    }


def trace_rows() -> int:
    text = (ROOT / "proofs/FORMAL_TRACEABILITY_MATRIX.md").read_text(encoding="utf-8")
    return len(re.findall(r"^\|\s*\d+\s*\|", text, re.MULTILINE))


def go_test_count() -> int:
    result = subprocess.run(
        ["git", "-C", str(ROOT), "grep", "-hE", "^func Test", "--", "*.go"],
        check=True,
        capture_output=True,
        text=True,
    )
    return len(result.stdout.splitlines())


def attestation_count() -> int:
    return len(list((ROOT / "results/go-live/attestations").glob("*.json")))


def validation_bundle() -> tuple[int, int]:
    report = json.loads(
        (ROOT / "results/proofs/formal_validation_report.json").read_text(encoding="utf-8")
    )
    return len(report["lean_modules"]), int(report["summary"]["theorem_symbol_count"])


def page_contains(needle: str, label: str) -> None:
    text = INDEX.read_text(encoding="utf-8")
    if needle not in text:
        fail(f"index.html is missing {label}: {needle!r}")


def main() -> None:
    stats = lean_stats()
    rows = trace_rows()
    claims = len(json.loads((ROOT / "proofs/theorem_claims.json").read_text())["claims"])
    go_tests = go_test_count()
    attestations = attestation_count()
    modules, theorem_symbols = validation_bundle()

    expectations = {
        "lean files": (stats["files"], 151),
        "LeanFormalization files": (stats["formal"], 103),
        "Lean lines": (stats["lines"], 59_624),
        "declaration keyword occurrences": (stats["declarations"], 2_698),
        "sorry": (stats["sorry"], 0),
        "admit": (stats["admit"], 0),
        "new axiom": (stats["axiom"], 0),
        "native_decide": (stats["native_decide"], 15),
        "traceability rows": (rows, 62),
        "theorem claims": (claims, 7),
        "Go test functions": (go_tests, 1_372),
        "go-live attestations": (attestations, 10),
        "validation bundle modules": (modules, 98),
        "validation bundle theorem symbols": (theorem_symbols, 1_771),
    }
    for label, (actual, expected) in expectations.items():
        if actual != expected:
            fail(f"{label}: repository has {actual}, page/CI expects {expected}")

    page = INDEX.read_text(encoding="utf-8")
    for needle, label in [
        ("151 tracked", "lean file count"),
                ("103 under", "LeanFormalization count"),
                ("59,624 lines", "Lean line count"),
                ("2,698 declaration keyword occurrences", "declaration count"),
                ("128/151", "build surface"),
                ("23 files are outside the three roots", "out-of-root count"),
                ("62 matrix rows across 7 claims", "traceability status"),
                ("62-row traceability matrix across 7 claims", "abstract matrix count"),
        ("1372", "Go test metric"),
        ("10/10", "attestation metric"),
        ("34 proof snippets are pending review", "GigaLean pending count"),
        ("15 legacy submissions plus 19 new", "GigaLean split"),
        ("0 leaderboard entries", "leaderboard count"),
        ("197 / 178", "external target counts"),
        ("2026-12-24", "GigaLean snapshot date"),
        ("8768061f64362c62ed16eb4eb305fa8a41d0dc9a", "submission commit"),
    ]:
        page_contains(needle, label)

    stale = [
        (re.compile(r">\s*745\s*<"), "stale 745 test count"),
        (re.compile(r">\s*9/9\s*<"), "stale 9/9 attestation count"),
        ("19 claim rows", "stale 19 claim rows"),
        ("2,316", "stale 2,316 declaration count"),
        ('<base target="_blank">', "base target"),
        ("Round 45", "removed Round 45 history"),
        ("83.57", "removed 83.57 history"),
    ]
    for pattern, label in stale:
        if isinstance(pattern, re.Pattern):
            if pattern.search(page):
                fail(f"index.html still contains {label}")
        elif pattern in page:
            fail(f"index.html still contains {label}")

    print("OK: index.html data matches repository artifacts")
    print(
        f"  Lean: {stats['files']} files / {stats['formal']} LeanFormalization / "
        f"{stats['lines']} lines / {stats['declarations']} keyword occurrences / "
        f"{stats['native_decide']} native_decide"
    )
    print(f"  Traceability: {rows} rows / {claims} claims")
    print(f"  Go tests: {go_tests}; go-live attestations: {attestations}")
    print(f"  Validation bundle: {modules} modules / {theorem_symbols} theorem symbols")


if __name__ == "__main__":
    main()
