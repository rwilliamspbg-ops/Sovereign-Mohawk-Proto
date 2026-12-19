#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_claim_scope_citations.py.

The gate must scan only the git-tracked file set. Before this fix it walked the
filesystem, so an untracked directory inside the repository -- a merged-but-not-
removed worktree, a vendored checkout, or an editor's scratch copy -- carrying a
stale, uncaveated deployment-scale citation could turn the required PR gate red
even though ``main`` was clean.

Cases:
  (i)   an untracked directory holding a bad, uncaveated deployment-scale
        citation is IGNORED (the regression);
  (ii)  a tracked file with an uncaveated citation still FAILS the gate;
  (iii) the real tree passes.

The negative controls run the gate as a subprocess with captured stdout/stderr
so the gate's failure text does not contaminate the CI log.
"""

from __future__ import annotations

import importlib.util
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_claim_scope_citations.py"

# An uncaveated citation of the deployment-scale numeric bound: no caveat
# pattern matches it, so it is a genuine violation.
UNCAVEATED = "The hierarchical failure probability is bounded by 200 x 10^-1000."
CLEAN = "# Clean\n\nNo deployment-scale numbers here.\n"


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


def _git(root: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["git", *args], cwd=str(root), capture_output=True, text=True, check=False
    )


def _init_repo(root: Path) -> None:
    _git(root, "init", "-q")
    _git(root, "config", "user.email", "gate-test@example.com")
    _git(root, "config", "user.name", "gate-test")


def _write(root: Path, rel: str, text: str) -> Path:
    path = root / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


def _install_gate(root: Path) -> Path:
    """Copy the gate under ``root`` so its REPO_ROOT resolves to that tree."""
    dest = root / "scripts" / "ci" / SCRIPT.name
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(SCRIPT, dest)
    return dest


def _run_gate(script_path: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(script_path)], capture_output=True, text=True, check=False
    )


def test_select_public_markdown_is_pure() -> None:
    module = load_module()
    selected = module.select_public_markdown(
        [
            "README.md",
            "docs/guide.md",
            "docs/archive/old.md",
            "results/snapshot.md",
            "node_modules/pkg/readme.md",
            "CHANGELOG.md",
            "docs/LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md",
            "scripts/notes.txt",
        ]
    )
    check(
        selected == ["README.md", "docs/guide.md"],
        f"pure selector applies extension and exclusions (got {selected})",
    )


def test_untracked_directory_is_ignored() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        _init_repo(root)
        _write(root, "README.md", CLEAN)
        _git(root, "add", "README.md")
        # A stale, untracked copy of a claim surface inside the repository --
        # exactly the merged-but-not-removed worktree that produced the bug.
        _write(root, "stale_worktree/docs/notes.md", UNCAVEATED)
        gate = _install_gate(root)
        proc = _run_gate(gate)
        check(
            proc.returncode == 0,
            f"untracked bad citation is ignored (exit {proc.returncode}; stderr: {proc.stderr.strip()})",
        )
        check(
            "claim scope citation check passed" in proc.stdout,
            "gate reports the pass line",
        )
        check("stale_worktree" not in proc.stdout, "untracked path is never named")


def test_tracked_uncaveated_citation_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        _init_repo(root)
        _write(root, "README.md", CLEAN)
        _write(root, "docs/claims.md", UNCAVEATED)
        _git(root, "add", "README.md", "docs/claims.md")
        gate = _install_gate(root)
        proc = _run_gate(gate)
        check(
            proc.returncode == 1,
            f"tracked uncaveated citation fails the gate (exit {proc.returncode})",
        )
        check(
            "claim scope citation check failed" in proc.stdout,
            "gate reports the failure line",
        )
        check(
            "docs/claims.md:1" in proc.stdout,
            "failure names the tracked file and line",
        )


def test_real_tree_passes() -> None:
    module = load_module()
    violations, checked, files = module.collect_violations()
    check(violations == [], f"real public docs have no uncaveated citations (got {violations})")
    check(checked >= 8, f"real repo has deployment-scale citations (got {checked})")
    check(files > 0, f"public markdown files were scanned (got {files})")


def main() -> int:
    print("claim scope citation gate regression tests")
    test_select_public_markdown_is_pure()
    test_untracked_directory_is_ignored()
    test_tracked_uncaveated_citation_fails()
    test_real_tree_passes()
    print("claim scope citation gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
