#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_refinement_coverage.py.

The gate has two jobs: keep every non-test internal Go file classified (covered
by a refinement surface or explicitly non-refinement), and keep the evidence
for covered surfaces present. These tests pin both behaviors against the real
manifest and against synthetic change lists.
"""

from __future__ import annotations

import importlib.util
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_refinement_coverage.py"


def load_module():
    spec = importlib.util.spec_from_file_location("check_refinement_coverage", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def test_manifest_paths_exist() -> None:
    module = load_module()
    check(bool(module.REFINEMENT_SURFACES), "manifest is non-empty")
    for impl, evidence in module.REFINEMENT_SURFACES.items():
        check(
            (REPO_ROOT / impl).exists(),
            f"covered implementation exists: {impl}",
        )
        for ev in evidence:
            check(
                (REPO_ROOT / ev).exists(),
                f"evidence exists for {impl}: {ev}",
            )


def test_all_internal_go_files_are_classified() -> None:
    module = load_module()
    unmapped, missing_evidence, open_gap_files, non_refinement_files = module.audit_tree()
    check(unmapped == [], f"no unclassified internal Go files (got {unmapped})")
    check(
        missing_evidence == [],
        f"all declared evidence exists (got {missing_evidence})",
    )
    # `audit_tree` reports the acknowledged open-gap surface separately from
    # non-refinement infrastructure. These assertions pin the distinction so a
    # future edit cannot fold the gaps back into the non-refinement bucket and
    # restore the "all internal Go files classified" all-clear that hid them.
    check(
        set(open_gap_files).isdisjoint(non_refinement_files),
        "open-gap and non-refinement files are disjoint",
    )
    check(
        any(rel.startswith("internal/dpmechanism/") for rel in open_gap_files),
        f"the DP mechanism surface is reported as open gaps (got {open_gap_files})",
    )


def test_covered_change_passes_without_strict() -> None:
    module = load_module()
    unmapped, missing_evidence, evidence_not_updated = module.check_changed(
        ["internal/multikrum.go"]
    )
    check(unmapped == [], "covered implementation is not unmapped")
    check(missing_evidence == [], "covered evidence is present")
    check(
        evidence_not_updated == [],
        "non-strict mode does not require an evidence edit",
    )


def test_strict_requires_an_evidence_change() -> None:
    module = load_module()
    _, _, evidence_not_updated = module.check_changed(["internal/multikrum.go"], strict=True)
    check(
        evidence_not_updated == ["internal/multikrum.go"],
        "strict mode flags a covered implementation change with no evidence edit",
    )


def test_non_go_and_test_changes_are_ignored() -> None:
    module = load_module()
    unmapped, missing_evidence, evidence_not_updated = module.check_changed(
        ["README.md", "internal/multikrum_test.go", "docs/CLAIM_HYGIENE_METHOD.md"]
    )
    check(unmapped == [], "non-implementation changes are ignored")
    check(missing_evidence == [], "no evidence is required for non-implementation changes")
    check(
        evidence_not_updated == [],
        "strict mode ignores non-implementation changes",
    )


def test_uncovered_internal_file_is_unmapped() -> None:
    module = load_module()
    unmapped, _, _ = module.check_changed(["internal/definitely_not_in_manifest.go"])
    check(
        unmapped == ["internal/definitely_not_in_manifest.go"],
        "an unmapped internal Go file is reported",
    )


def main() -> int:
    print("refinement coverage gate regression tests")
    test_manifest_paths_exist()
    test_all_internal_go_files_are_classified()
    test_covered_change_passes_without_strict()
    test_strict_requires_an_evidence_change()
    test_non_go_and_test_changes_are_ignored()
    test_uncovered_internal_file_is_unmapped()
    print("refinement coverage gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
