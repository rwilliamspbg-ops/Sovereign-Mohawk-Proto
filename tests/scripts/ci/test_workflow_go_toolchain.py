#!/usr/bin/env python3
"""Regression tests for the Go-toolchain half of scripts/ci/check_workflow_action_pins.py.

Every `actions/setup-go` step must resolve the Go version `go.mod` declares. When
one does not, setup-go installs a toolchain the module rejects and -- because
setup-go sets `GOTOOLCHAIN=local` -- the job dies before a single test runs. The
job is then red regardless of the code, which is what happened to `fuzz.yml` when
go.mod moved to 1.27.5 while the workflow stayed on 1.27.4.

These tests pin the rule against the real workflows and against synthetic ones.
"""

from __future__ import annotations

import importlib.util
import os
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_workflow_action_pins.py"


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


def with_synthetic(go_mod: str, workflow: str):
    """Run check_go_toolchain() against a synthetic go.mod + one workflow."""
    module = load_module()
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "go.mod").write_text(go_mod, encoding="utf-8")
        workflows = root / "workflows"
        workflows.mkdir()
        (workflows / "synthetic.yml").write_text(workflow, encoding="utf-8")
        module.GOMOD = root / "go.mod"
        module.WORKFLOWS_DIR = workflows
        return module.check_go_toolchain()


SETUP_STEP = """      - name: Setup Go
        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5
        with:
{with_block}
"""


def test_real_repo_is_consistent() -> None:
    module = load_module()
    original = os.getcwd()
    os.chdir(REPO_ROOT)
    try:
        violations = module.check_go_toolchain()
        want = module.go_mod_version()
    finally:
        os.chdir(original)
    check(want is not None, f"go.mod declares a Go version (got {want!r})")
    check(
        violations == [],
        f"every setup-go in the real workflows resolves go.mod ({want}); got {violations}",
    )


def test_literal_matching_go_mod_passes() -> None:
    violations = with_synthetic(
        "module example.com/x\n\ngo 1.27.5\n\nrequire foo v0.0.0\n",
        SETUP_STEP.format(with_block='          go-version: "1.27.5"\n'),
    )
    check(violations == [], f"a literal equal to go.mod passes (got {violations})")


def test_go_version_file_passes() -> None:
    for spec in ("'go.mod'", "go.mod", "./go.mod"):
        violations = with_synthetic(
            "module example.com/x\n\ngo 1.27.5\n",
            SETUP_STEP.format(with_block=f"          go-version-file: {spec}\n"),
        )
        check(violations == [], f"go-version-file: {spec} passes (got {violations})")


def test_drifted_literal_is_flagged() -> None:
    violations = with_synthetic(
        "module example.com/x\n\ngo 1.27.5\n",
        SETUP_STEP.format(with_block='          go-version: "1.27.4"\n'),
    )
    check(
        len(violations) == 1 and "1.27.4" in violations[0] and "1.27.5" in violations[0],
        f"a literal below go.mod is flagged with both versions (got {violations})",
    )


def test_major_only_pin_is_flagged() -> None:
    """'1.26' is drift even though it is a prefix: setup-go resolves it to the
    latest 1.26 patch, which go.mod at 1.27.5 rejects."""
    violations = with_synthetic(
        "module example.com/x\n\ngo 1.27.5\n",
        SETUP_STEP.format(with_block="          go-version: '1.26'\n"),
    )
    check(len(violations) == 1, f"a major-only literal is flagged (got {violations})")


def test_missing_version_is_flagged() -> None:
    violations = with_synthetic(
        "module example.com/x\n\ngo 1.27.5\n",
        SETUP_STEP.format(with_block="          cache: true\n"),
    )
    check(
        len(violations) == 1 and "neither" in violations[0],
        f"a setup-go with no version key is flagged (got {violations})",
    )


def test_other_version_file_is_flagged() -> None:
    violations = with_synthetic(
        "module example.com/x\n\ngo 1.27.5\n",
        SETUP_STEP.format(with_block="          go-version-file: 'other.mod'\n"),
    )
    check(
        len(violations) == 1 and "other.mod" in violations[0],
        f"a go-version-file pointing elsewhere is flagged (got {violations})",
    )


def test_scan_is_bounded_to_the_step() -> None:
    """A `go-version` key in a LATER action's `with:` must not be attributed to
    an earlier setup-go step, and must not mask a real violation."""
    workflow = (
        "      - name: Setup Go\n"
        "        uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5\n"
        "        with:\n"
        "          cache: true\n"
        "\n"
        "      - name: Some other action\n"
        "        uses: example/thing@3d3c42e5aac5ba805825da76410c181273ba90b1\n"
        "        with:\n"
        '          go-version: "1.27.5"\n'
    )
    violations = with_synthetic("module example.com/x\n\ngo 1.27.5\n", workflow)
    check(
        len(violations) == 1 and "neither" in violations[0],
        f"a later step's go-version is not attributed to setup-go (got {violations})",
    )


def main() -> int:
    failures: list[str] = []
    tests = [
        test_real_repo_is_consistent,
        test_literal_matching_go_mod_passes,
        test_go_version_file_passes,
        test_drifted_literal_is_flagged,
        test_major_only_pin_is_flagged,
        test_missing_version_is_flagged,
        test_other_version_file_is_flagged,
        test_scan_is_bounded_to_the_step,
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
    print(f"\nall {len(tests)} Go-toolchain pin tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
