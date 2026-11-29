#!/usr/bin/env python3
"""Regression tests for the unsafe-placeholder gate.

`scripts/ci/check_no_unsafe_placeholders.py` is the enforcement point for the
documented claim that CI rejects unproven `sorry` placeholders as well as
`admit` and un-allowlisted `axiom`s. A checker that merely counts `sorry` and
still exits 0 makes that claim false, so these tests pin both the negative
controls (bad fixture -> exit 1) and the positive control (clean tree -> 0).
"""

from __future__ import annotations

import importlib.util
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_no_unsafe_placeholders.py"


def load_module():
    spec = importlib.util.spec_from_file_location("check_no_unsafe_placeholders", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def run_on_source(module, source: str) -> int:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        target = root / "LeanFormalization" / "Bad.lean"
        target.parent.mkdir(parents=True)
        target.write_text(source, encoding="utf-8")
        return module.main(root)


def test_current_tree_passes() -> None:
    module = load_module()
    check(module.main(REPO_ROOT / "proofs") == 0, "gate exits 0 on the current tree")


def test_sorry_fixture_fails() -> None:
    """Negative control: `sorry` compiles to sorryAx and must fail the gate."""
    module = load_module()
    rc = run_on_source(module, "theorem false_of_sorry : False := by\n  sorry\n")
    check(rc == 1, "gate exits 1 on a `sorry` fixture")


def test_admit_fixture_fails() -> None:
    module = load_module()
    rc = run_on_source(module, "theorem false_of_admit : False := by\n  admit\n")
    check(rc == 1, "gate exits 1 on an `admit` fixture")


def test_axiom_fixture_fails() -> None:
    module = load_module()
    rc = run_on_source(module, "axiom badAxiom : False\n")
    check(rc == 1, "gate exits 1 on an un-allowlisted `axiom` fixture")


def test_sorry_in_comment_is_ignored() -> None:
    """Comments discussing `sorry` are prose, not declarations."""
    module = load_module()
    rc = run_on_source(
        module,
        "-- this proof does not use sorry\n"
        "theorem harmless : True := by\n  trivial\n",
    )
    check(rc == 0, "gate ignores `sorry` mentioned only in a comment")


if __name__ == "__main__":
    test_current_tree_passes()
    test_sorry_fixture_fails()
    test_admit_fixture_fails()
    test_axiom_fixture_fails()
    test_sorry_in_comment_is_ignored()
    print("unsafe-placeholder gate tests passed")
