#!/usr/bin/env python3
"""Negative-control tests for scripts/ci/check_axiom_free_wording.py.

Cases:
  (a) the real repository passes with zero allowlisted files, and the tracked
      manuscript is not on the allowlist
  (b) a seeded unqualified "axiom-free and sorry-free" sentence fails
  (c) a seeded sentence qualified with `native_decide` passes
  (d) a seeded sentence qualified with a Claim Boundary v1 section-4 pointer passes
  (e) the manuscript path is not allowlisted: an unqualified
      docs/ACADEMIC_PAPER.md in a synthetic repo fails
  (f) the allowlist mechanism itself still works, exercised on a synthetic
      allowlisted file rather than on the real paper

The gate's own failure output is captured, never re-emitted, so a passing run
of this test does not contaminate CI logs with the expected failure text; only
the summary lines below are printed.
"""

from __future__ import annotations

import contextlib
import importlib.util
import io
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


def write_paper(root: Path, text: str) -> None:
    (root / "docs" / "ACADEMIC_PAPER.md").write_text(text, encoding="utf-8", newline="\n")


def load_gate_module():
    """Load the gate as a module so a test can drive its allowlist table."""
    spec = importlib.util.spec_from_file_location("axiom_free_wording_gate", CHECKER)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def test_real_repo_passes() -> None:
    result = run_checker(REPO_ROOT)
    check(result.returncode == 0, f"(a) real repo passes (got {result.returncode})")
    check("passed" in result.stdout, "(a) real repo prints a pass summary")
    check("0 allowlisted" in result.stdout, "(a) real repo allowlists 0 files")
    check("docs/ACADEMIC_PAPER.md" not in result.stdout, "(a) the paper is not allowlisted")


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


def test_real_paper_is_not_allowlisted() -> None:
    """(e) the manuscript path is enforced, not exempt."""
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), "# T\n")
        write_paper(root, UNQUALIFIED)
        result = run_checker(root)
    check(result.returncode == 1, "(e) docs/ACADEMIC_PAPER.md is not allowlisted (exit 1)")
    check("docs/ACADEMIC_PAPER.md" in result.stderr, "(e) failure names the paper path")


def test_allowlist_mechanism_synthetic() -> None:
    """(f) the skip logic still works, on a synthetic allowlisted file."""
    with tempfile.TemporaryDirectory(prefix="axiom-wording-") as tmp:
        root = make_repo(Path(tmp), "# T\n")
        write_paper(root, UNQUALIFIED)
        gate = load_gate_module()
        gate.ALLOWED_FILES = {"docs/ACADEMIC_PAPER.md": "synthetic allowlist for this test"}
        argv = sys.argv
        sys.argv = [str(CHECKER), "--repo-root", str(root)]
        buffer = io.StringIO()
        try:
            with contextlib.redirect_stdout(buffer):
                code = gate.main()
        finally:
            sys.argv = argv
    check(code == 0, "(f) a file listed in ALLOWED_FILES is not enforced (exit 0)")
    check("allowlisted" in buffer.getvalue(), "(f) pass summary names the allowlist")


def main() -> int:
    print("(a) real repository")
    test_real_repo_passes()
    print("(b) seeded unqualified sentence")
    test_unqualified_fails()
    print("(c) qualified with native_decide")
    test_qualified_with_native_decide_passes()
    print("(d) qualified with a Claim Boundary v1 section-4 pointer")
    test_qualified_with_boundary_pointer_passes()
    print("(e) the paper path is not allowlisted")
    test_real_paper_is_not_allowlisted()
    print("(f) allowlist mechanism on a synthetic file")
    test_allowlist_mechanism_synthetic()
    print("\nAll axiom-free wording regression tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
