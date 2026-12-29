#!/usr/bin/env python3
"""Regression tests for the Python-floor half of scripts/ci/check_workflow_action_pins.py.

`scripts/` is the reproducibility surface an external reviewer runs first, and
its supported interpreter was undeclared. The 2026-12-28 audit (F4 / issue #795)
ran the claim-hygiene gates on the macOS system `python3` (3.9.6) and hit
`Path.write_text(..., newline=...)` -- a 3.10-only keyword -- with nothing in the
audit scope saying a newer interpreter was required. The floor is now declared
once in docs/EXTERNAL_AUDIT_SCOPE.md and every `actions/setup-python` pin must
install at least it, so a job cannot run below the floor and fail on the
interpreter instead of on the change.

These tests pin the rule against the real workflows and against synthetic ones.
"""

from __future__ import annotations

import importlib.util
import os
import re
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_workflow_action_pins.py"

SETUP_STEP = """      - name: Setup Python
        uses: actions/setup-python@a26af69be951a213d495a4c3e4e4022e16d87065
        with:
{with_block}
"""


def load_module():
    spec = importlib.util.spec_from_file_location("check_workflow_action_pins", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def with_synthetic(scope_doc: str | None, workflow: str) -> list[str]:
    """Run check_python_floor() against a synthetic scope doc + one workflow."""
    module = load_module()
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        workflows = root / "workflows"
        workflows.mkdir()
        (workflows / "synthetic.yml").write_text(workflow, encoding="utf-8")
        if scope_doc is not None:
            doc = root / "EXTERNAL_AUDIT_SCOPE.md"
            doc.write_text(scope_doc, encoding="utf-8")
            module.SCOPE_DOC = doc
        else:
            module.SCOPE_DOC = root / "absent.md"
        module.WORKFLOWS_DIR = workflows
        return module.check_python_floor()


def test_real_repo_is_consistent() -> None:
    module = load_module()
    original = os.getcwd()
    os.chdir(REPO_ROOT)
    try:
        floor = module.python_floor()
        violations = module.check_python_floor()
        pins = re.findall(
            r"^\s*python-version:\s*(.+?)\s*$",
            "\n".join(
                path.read_text(encoding="utf-8")
                for path in sorted((REPO_ROOT / ".github" / "workflows").glob("*.yml"))
            ),
            flags=re.MULTILINE,
        )
    finally:
        os.chdir(original)
    check(floor is not None, f"the scope doc declares a Python floor (got {floor})")
    check(
        floor == (3, 10),
        f"the declared floor is the reviewed one, 3.10 (got {floor})",
    )
    check(violations == [], f"every real setup-python pin is at or above it (got {violations})")
    check(len(pins) >= 20, f"the real workflow set still has setup-python steps ({len(pins)})")


def test_missing_marker_is_flagged() -> None:
    violations = with_synthetic(
        "# Scope\n\nNo floor marker here.\n",
        SETUP_STEP.format(with_block="          python-version: '3.12'\n"),
    )
    check(
        len(violations) == 1 and "marker" in violations[0],
        f"a scope doc without the marker is a violation (got {violations})",
    )


def test_absent_scope_doc_is_flagged() -> None:
    violations = with_synthetic(
        None, SETUP_STEP.format(with_block="          python-version: '3.12'\n")
    )
    check(
        len(violations) == 1 and "marker" in violations[0],
        f"an absent scope doc is a violation (got {violations})",
    )


def test_below_floor_pin_is_flagged() -> None:
    violations = with_synthetic(
        "<!-- python-floor: 3.10 -->\n",
        SETUP_STEP.format(with_block="          python-version: '3.9'\n"),
    )
    check(
        len(violations) == 1 and "below the declared floor 3.10" in violations[0],
        f"a 3.9 pin below the 3.10 floor is a violation (got {violations})",
    )


def test_at_and_above_floor_pass() -> None:
    for spec in ("'3.10'", "'3.12'", '"3.12"', "'3.12.4'", "3.11"):
        violations = with_synthetic(
            "<!-- python-floor: 3.10 -->\n",
            SETUP_STEP.format(with_block=f"          python-version: {spec}\n"),
        )
        check(violations == [], f"python-version {spec} passes (got {violations})")


def test_uncomparable_pin_is_flagged() -> None:
    for spec in ("'3.x'", "'3'", "'>=3.10'", "'3.10 - 3.12'"):
        violations = with_synthetic(
            "<!-- python-floor: 3.10 -->\n",
            SETUP_STEP.format(with_block=f"          python-version: {spec}\n"),
        )
        check(
            len(violations) == 1 and "cannot be compared" in violations[0],
            f"python-version {spec} cannot be ordered against the floor (got {violations})",
        )


def test_missing_version_is_flagged() -> None:
    violations = with_synthetic(
        "<!-- python-floor: 3.10 -->\n",
        "      - name: Setup Python\n"
        "        uses: actions/setup-python@a26af69be951a213d495a4c3e4e4022e16d87065\n"
        "        with:\n"
        "          cache: pip\n",
    )
    check(
        len(violations) == 1 and "sets no python-version" in violations[0],
        f"a setup-python step with no python-version is a violation (got {violations})",
    )


def test_no_setup_python_step_is_a_vacuity_violation() -> None:
    violations = with_synthetic(
        "<!-- python-floor: 3.10 -->\n",
        "      - name: Checkout\n"
        "        uses: actions/checkout@11bd71901bbe5b1630ceea73d27597364c9af683\n",
    )
    check(
        len(violations) == 1 and "vacuous" in violations[0],
        f"a workflow set with no setup-python step is flagged, not silently green "
        f"(got {violations})",
    )


def test_scan_is_bounded_to_the_step() -> None:
    workflow = (
        SETUP_STEP.format(with_block="          cache: pip\n") + "      - name: Later step\n"
        "        uses: example/thing@3d3c42e5aac5ba805825da76410c181273ba90b1\n"
        "        with:\n"
        "          python-version: '3.12'\n"
    )
    violations = with_synthetic("<!-- python-floor: 3.10 -->\n", workflow)
    check(
        len(violations) == 1 and "sets no python-version" in violations[0],
        f"a later step's python-version is not attributed to setup-python (got {violations})",
    )


def test_floor_marker_is_declared_once_in_the_real_repo() -> None:
    """The floor must have a single source, not one copy per document."""
    holders = []
    for path in sorted(REPO_ROOT.rglob("*.md")):
        if ".lake" in path.parts or "node_modules" in path.parts:
            continue
        text = path.read_text(encoding="utf-8", errors="ignore")
        if re.search(r"<!--\s*python-floor:", text):
            holders.append(path.relative_to(REPO_ROOT).as_posix())
    check(
        holders == ["docs/EXTERNAL_AUDIT_SCOPE.md"],
        f"exactly one document declares the floor (got {holders})",
    )


def main() -> int:
    failures: list[str] = []
    tests = [
        test_real_repo_is_consistent,
        test_missing_marker_is_flagged,
        test_absent_scope_doc_is_flagged,
        test_below_floor_pin_is_flagged,
        test_at_and_above_floor_pass,
        test_uncomparable_pin_is_flagged,
        test_missing_version_is_flagged,
        test_no_setup_python_step_is_a_vacuity_violation,
        test_scan_is_bounded_to_the_step,
        test_floor_marker_is_declared_once_in_the_real_repo,
    ]
    for test in tests:
        print(f"{test.__name__}:")
        try:
            test()
        except SystemExit as exc:  # check() raises SystemExit on failure
            failures.append(f"{test.__name__}: {exc}")
    if failures:
        print("\nFAILURES:")
        for failure in failures:
            print(f"- {failure}")
        return 1
    print(f"\nall {len(tests)} Python-floor pin tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
