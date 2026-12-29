#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_limits_visibility.py.

The gate exists because #786 asks an outside reviewer to confirm, by eye, that
four limits are stated plainly — and that is the one checklist step with no
machine support. It failed: the 2026-12-28 audit (F3 / #794) found AG-01 and
AG-05 absent from README entirely.

Each rule is exercised against a synthetic tree as well as the real one, so a
check that stops biting is caught rather than trusted. In particular the
qualifier matters: naming a flag is not the same as saying it is off, and the
test below pins that difference.
"""

from __future__ import annotations

import importlib.util
import os
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_limits_visibility.py"

README_OK = """# Project

> **Scope.** This is research software. It is not certified, independently audited, or production-hardened.

- **AG-01 coherent-bias guard: default OFF** (`MOHAWK_LIVE_COHERENT_BIAS_GUARD=false`).
- **AG-05 orchestrator aggregate output binding: default OFF** (`MOHAWK_AGGREGATE_OUTPUT_BINDING`).
- `epsilon=2.0` configures the RDP accountant. No production path is a DP release path.
"""

CLAIM_OK = """# Claim boundary

| RDP / privacy algebra | model | The conversion is a rational bracket, **not** an exact-equality proof. |

## Explicit non-claims

4. Groth16/q-SDH knowledge soundness, a real trusted-setup ceremony, or
"""


def load_module():
    spec = importlib.util.spec_from_file_location("check_limits_visibility", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def with_synthetic(readme: str | None, claim_boundary: str | None):
    """Run check() against a synthetic README + claim boundary."""
    module = load_module()
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        (root / "docs").mkdir()
        if readme is not None:
            (root / "README.md").write_text(readme, encoding="utf-8")
        if claim_boundary is not None:
            (root / "docs" / "CLAIM_BOUNDARY_V1.md").write_text(claim_boundary, encoding="utf-8")
        module.ROOT = root
        return module.check(), module


def test_real_repo_passes() -> None:
    module = load_module()
    original = os.getcwd()
    os.chdir(REPO_ROOT)
    try:
        problems = module.check()
        limits = dict(module.LIMITS)
    finally:
        os.chdir(original)
    check(problems == [], f"the real tree states every limit (got {problems})")
    check(len(limits) == 4, f"all four #786 limits are listed (got {sorted(limits)})")
    check(
        all(why.strip() for why, _ in limits.values()),
        "every limit carries a rationale for its failure message",
    )
    check(
        sum(len(reqs) for _, reqs in limits.values()) == 7,
        "the requirement count is the reviewed one",
    )


def test_required_surfaces_are_the_reviewed_ones() -> None:
    """The gate must read README.md and docs/CLAIM_BOUNDARY_V1.md, nothing else."""
    module = load_module()
    surfaces = {rel for _, reqs in module.LIMITS.values() for rel, _ in reqs}
    check(
        surfaces == {"README.md", "docs/CLAIM_BOUNDARY_V1.md"},
        f"the required surfaces are exactly the two a reader opens (got {sorted(surfaces)})",
    )


def test_missing_flag_is_flagged() -> None:
    readme = "\n".join(
        line for line in README_OK.splitlines() if "MOHAWK_LIVE_COHERENT_BIAS_GUARD" not in line
    )
    problems, _ = with_synthetic(readme, CLAIM_OK)
    check(
        len(problems) == 1 and "AG-01" in problems[0] and "README.md" in problems[0],
        f"dropping the AG-01 line is the F3 defect and is caught (got {problems})",
    )


def test_flag_without_off_qualifier_is_flagged() -> None:
    readme = README_OK.replace(
        "- **AG-01 coherent-bias guard: default OFF** (`MOHAWK_LIVE_COHERENT_BIAS_GUARD=false`).",
        "- The coherent-bias guard is configured by `MOHAWK_LIVE_COHERENT_BIAS_GUARD`.",
    )
    problems, _ = with_synthetic(readme, CLAIM_OK)
    check(
        len(problems) == 1 and "AG-01" in problems[0],
        f"naming the flag without saying it is off is not enough (got {problems})",
    )


def test_accepted_phrasings_pass() -> None:
    for phrasing in (
        "`MOHAWK_LIVE_COHERENT_BIAS_GUARD` defaults to false.",
        "- AG-01: `MOHAWK_LIVE_COHERENT_BIAS_GUARD`=false by default.",
        "- **AG-01 coherent-bias guard: default OFF** (`MOHAWK_LIVE_COHERENT_BIAS_GUARD`).",
    ):
        readme = README_OK.replace(
            "- **AG-01 coherent-bias guard: default OFF** (`MOHAWK_LIVE_COHERENT_BIAS_GUARD=false`).",
            phrasing,
        )
        problems, _ = with_synthetic(readme, CLAIM_OK)
        check(problems == [], f"{phrasing!r} is accepted (got {problems})")


def test_missing_claim_boundary_surface_is_flagged() -> None:
    claim = CLAIM_OK.replace(
        "The conversion is a rational bracket, **not** an exact-equality proof.", ""
    )
    problems, _ = with_synthetic(README_OK, claim)
    # Both claim-boundary needles are lost, so both are reported; what matters is
    # that every problem names the limit, not the count.
    check(
        problems and all("DP accounting" in p for p in problems),
        f"losing the RDP bracket wording is caught (got {problems})",
    )


def test_absent_file_is_flagged() -> None:
    problems, _ = with_synthetic(None, CLAIM_OK)
    check(
        any("does not exist" in p for p in problems),
        f"an absent required document is a problem, not a pass (got {problems})",
    )


def test_limit_with_no_requirements_is_vacuous() -> None:
    module = load_module()
    module.LIMITS = {"a limit with no requirement": ("nothing to check", ())}
    problems = module.check()
    check(
        any("vacuous" in p for p in problems),
        f"a requirement-less limit is flagged (got {problems})",
    )


def test_empty_limits_table_is_vacuous() -> None:
    module = load_module()
    module.LIMITS = {}
    problems = module.check()
    check(
        any("vacuous" in p for p in problems),
        f"an empty limits table is flagged (got {problems})",
    )


def main() -> int:
    failures: list[str] = []
    tests = [
        test_real_repo_passes,
        test_required_surfaces_are_the_reviewed_ones,
        test_missing_flag_is_flagged,
        test_flag_without_off_qualifier_is_flagged,
        test_accepted_phrasings_pass,
        test_missing_claim_boundary_surface_is_flagged,
        test_absent_file_is_flagged,
        test_limit_with_no_requirements_is_vacuous,
        test_empty_limits_table_is_vacuous,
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
    print(f"\nall {len(tests)} limit-visibility tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
