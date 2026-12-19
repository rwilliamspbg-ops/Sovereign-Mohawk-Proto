#!/usr/bin/env python3
"""Negative-control tests for scripts/ci/check_axiom_free_wording.py.

Cases:
  (a) the real repository passes
  (b) a seeded unqualified "axiom-free and sorry-free" sentence fails
  (c) a seeded sentence qualified with `native_decide` passes
  (d) a seeded sentence qualified with a Claim Boundary v1 section-4 pointer passes
  (e) an allowlisted file is not enforced

The gate's own failure output is captured, never re-emitted, so a passing run
of this test does not contaminate CI logs with the expected failure text; only
the summary lines below are printed.
"""

from __future__ import annotations

import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_axiom_free_wording.py"

UNQUALIFIED = (
    "# T\n\n"
    "This is a research prototype: the Lean development is axiom-free and "
    "sorry-free, but its theorems hold for stated models.\n"
)


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def run_checker(repo_root: Path) -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, str(CHECKER), "--repo-root", str(repo_root)],
        capture_output=True,
        text=True,
    )


def make_repo(root: Path, readme: str) -> Path:
    root.mkdir(parents=True, exist_ok=True)
    (root / "docs").mkdir(exist_ok=True)
    (root / "README.md").write_text(readme, encoding="utf-8", newline="\n")
    return root


def test_real_repo_passes() -> None:
    result = run_checker(REPO_ROOT)
    check(result.returncode == 0, f"(a) real repo passes (got {result.returncode})")
    check("passed" in result.stdout, "(a) real repo prints a pass summary")


def test_unqualified_fails() -> None:
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), UNQUALIFIED)
        result = run_checker(root)
    check(result.returncode == 1, "(b) seeded unqualified sentence exits 1")
    check("FAILED" in result.stderr, "(b) failure is reported on stderr")
    check("axiom-free" in result.stderr, "(b) failure names the offending phrase")
    check("README.md" in result.stderr, "(b) failure names the offending file")
    check(result.stdout == "", "(b) nothing is written to stdout on failure")


def test_qualified_with_native_decide_passes() -> None:
    text = UNQUALIFIED.replace(
        "is axiom-free and sorry-free,",
        "is axiom-free and sorry-free apart from eight `native_decide` declarations,",
    )
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), text)
        result = run_checker(root)
    check(result.returncode == 0, "(c) `native_decide`-qualified sentence passes")
    check("passed" in result.stdout, "(c) prints a pass summary")


def test_qualified_with_boundary_pointer_passes() -> None:
    text = UNQUALIFIED.replace("sorry-free,", "sorry-free (see Claim Boundary v1 §4),")
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), text)
        result = run_checker(root)
    check(result.returncode == 0, "(d) Claim Boundary v1 §4 pointer passes")


def test_allowlisted_file_is_skipped() -> None:
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), "# T\n")
        (root / "docs" / "ACADEMIC_PAPER.md").write_text(
            UNQUALIFIED, encoding="utf-8", newline="\n"
        )
        result = run_checker(root)
    check(result.returncode == 0, "(e) allowlisted docs/ACADEMIC_PAPER.md is not enforced")
    check("allowlisted" in result.stdout, "(e) pass summary names the allowlist")


def main() -> int:
    print("(a) real repository")
    test_real_repo_passes()
    print("(b) seeded unqualified sentence")
    test_unqualified_fails()
    print("(c) qualified with native_decide")
    test_qualified_with_native_decide_passes()
    print("(d) qualified with a Claim Boundary v1 section-4 pointer")
    test_qualified_with_boundary_pointer_passes()
    print("(e) allowlisted file")
    test_allowlisted_file_is_skipped()
    print("\nAll axiom-free wording regression tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
