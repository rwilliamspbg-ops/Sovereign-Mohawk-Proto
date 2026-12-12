#!/usr/bin/env python3
"""Regression tests for the claim-transition PR-link gate.

The gate (`scripts/ci/check_claim_transition_log.py`) rejects placeholder PR
links (#TBD/#TODO/#N/A/#UNKNOWN) and entries with no numeric PR citation.
Entries before 2026-12-02 predate the PR-link convention, so a missing PR
there is a warning, not a failure. The gate only earns its keep if it fails
on new/placeholder inputs and passes on the real log.
"""

from __future__ import annotations

import importlib.util
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_claim_transition_log.py"
TRANSITIONS = REPO_ROOT / "proofs" / "CLAIM_TRANSITIONS.md"


def run(content: str) -> tuple[int, str]:
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "CLAIM_TRANSITIONS.md"
        path.write_text(content, encoding="utf-8")
        proc = subprocess.run(
            [sys.executable, str(SCRIPT), "--transitions", str(path)],
            capture_output=True,
            text=True,
        )
        return proc.returncode, proc.stdout + proc.stderr


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def test_real_log_passes() -> None:
    proc = subprocess.run(
        [sys.executable, str(SCRIPT), "--transitions", str(TRANSITIONS)],
        capture_output=True,
        text=True,
    )
    check(proc.returncode == 0, f"real log passes (rc={proc.returncode})")
    check("numeric PR links" in proc.stdout, "real log summary reflects the cutoff")


def test_valid_entries_pass() -> None:
    content = """# Claim Transition Log

### 2026-12-02 -- Row 49 (test): valid entry

`old` -> `new`

Body text.

- **PR:** #493

### 2026-12-03 -- Row 1 (test): second valid entry

`old` -> `new`

Body text.

- **PR:** #458
"""
    rc, out = run(content)
    check(rc == 0, f"valid entries pass (rc={rc})")
    check("2 entries" in out, "valid entries counted correctly")


def test_historical_missing_pr_passes_with_warning() -> None:
    content = """# Claim Transition Log

### 2026-08-07 -- Row 13 (test): historical entry

`old` -> `new`

Body text.
"""
    rc, out = run(content)
    check(rc == 0, f"historical missing PR passes with warning (rc={rc})")
    check("historical entry" in out, "historical gap is reported as a warning")


def test_new_missing_pr_fails() -> None:
    content = """# Claim Transition Log

### 2026-12-03 -- Row 49 (test): new entry without PR

`old` -> `new`

Body text.
"""
    rc, out = run(content)
    check(rc == 1, f"new missing PR is rejected (rc={rc})")
    check("missing numeric PR link" in out, "new missing PR is named in the failure")


def test_tbd_fails() -> None:
    content = """# Claim Transition Log

### 2026-12-02 -- Row 49 (test): placeholder PR

`old` -> `new`

Body text.

- **PR:** #TBD
"""
    rc, out = run(content)
    check(rc == 1, f"#TBD is rejected (rc={rc})")
    check("TBD" in out, "#TBD is named in the failure")


def test_missing_pr_fails() -> None:
    content = """# Claim Transition Log

### 2026-12-02 -- Row 49 (test): missing PR

`old` -> `new`

Body text.
"""
    rc, out = run(content)
    check(rc == 1, f"missing PR is rejected (rc={rc})")
    check("missing numeric PR link" in out, "missing PR is named in the failure")


def test_non_positive_pr_fails() -> None:
    content = """# Claim Transition Log

### 2026-12-02 -- Row 49 (test): zero PR

`old` -> `new`

Body text.

- **PR:** #0
"""
    rc, out = run(content)
    check(rc == 1, f"#0 is rejected (rc={rc})")
    check("must be positive" in out, "non-positive PR is named in the failure")


def test_historical_entry_with_trailing_context_passes() -> None:
    content = """# Claim Transition Log

### 2026-08-07 -- Row 13 (test): historical entry with context

`old` -> `new`

Body text.

- **PR:** #158 (PR 4 of 6; PR 1: #155, PR 2: #156, PR 3: #157)
"""
    rc, out = run(content)
    check(rc == 0, f"trailing-context historical PR passes (rc={rc})")
    check("historical entry" not in out, "trailing-context PR is parsed, not treated as missing")


def test_multi_pr_line_passes() -> None:
    content = """# Claim Transition Log

### 2026-12-02 -- Row 49 (test): batch PR line

`old` -> `new`

Body text.

- **PR:** #278, #279, #280
"""
    rc, out = run(content)
    check(rc == 0, f"multi-PR line passes (rc={rc})")
    check("1 entries" in out, "multi-PR entry counted once")


def test_landed_pr_uses_last_number() -> None:
    spec = importlib.util.spec_from_file_location("claim_transition_log", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    assert spec.loader is not None
    spec.loader.exec_module(module)
    check(
        module.pr_from_text(
            "#159 (PR 5 of 6) -- #159 was stacked; #160 re-targets the same commit"
            " and is the PR that actually landed this transition."
        )
        == 160,
        "re-target line prefers the PR that actually landed",
    )


def main() -> int:
    print("claim-transition PR-link gate tests")
    test_real_log_passes()
    test_valid_entries_pass()
    test_historical_missing_pr_passes_with_warning()
    test_new_missing_pr_fails()
    test_tbd_fails()
    test_missing_pr_fails()
    test_non_positive_pr_fails()
    test_historical_entry_with_trailing_context_passes()
    test_multi_pr_line_passes()
    test_landed_pr_uses_last_number()
    print("claim-transition PR-link gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
