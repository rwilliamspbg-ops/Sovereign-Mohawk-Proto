#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_claim_scope_citations.py.

The gate exists because the deployment-scale Chernoff bound is easy to quote
out of context. These tests pin the positive and negative cases against the
real public docs and synthetic citation text.
"""

from __future__ import annotations

import importlib.util
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_claim_scope_citations.py"


def load_module():
    spec = importlib.util.spec_from_file_location("check_claim_scope_citations", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def test_real_repo_passes() -> None:
    module = load_module()
    violations, checked, files = module.collect_violations()
    check(violations == [], f"real public docs have no uncaveated citations (got {violations})")
    check(checked >= 8, f"real repo has deployment-scale citations (got {checked})")
    check(files > 0, f"public markdown files were scanned (got {files})")


def test_citation_with_caveat_passes() -> None:
    module = load_module()
    text = (
        "Under the explicit i.i.d. Bernoulli committee model, the bound is "
        "200 x 10^-1000; this is not a deployment guarantee."
    )
    check(module.check_text("test.md", text) == [], "cited bound with caveat passes")


def test_citation_without_caveat_fails() -> None:
    module = load_module()
    text = "The hierarchical failure probability is bounded by 200 x 10^-1000."
    violations = module.check_text("test.md", text)
    check(len(violations) == 1, "cited bound without a caveat fails")
    check(violations[0]["file"] == "test.md", "violation names the file")


def test_print_axiom_line_is_ignored() -> None:
    module = load_module()
    text = "#print axioms LeanFormalization.chernoff_hierarchical_bound_deployment_scale"
    check(module.check_text("test.md", text) == [], "#print output is not a prose claim")


def test_archive_and_build_trees_are_excluded() -> None:
    module = load_module()
    paths = [path.relative_to(REPO_ROOT).as_posix() for path in module.iter_public_markdown()]
    check(
        not any(path.startswith("docs/archive/") for path in paths),
        "archived period records are excluded",
    )
    check(
        not any(".lake/" in path or "node_modules/" in path for path in paths),
        "dependency/build trees are excluded",
    )


def main() -> int:
    print("claim scope citation gate regression tests")
    test_real_repo_passes()
    test_citation_with_caveat_passes()
    test_citation_without_caveat_fails()
    test_print_axiom_line_is_ignored()
    test_archive_and_build_trees_are_excluded()
    print("claim scope citation gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
