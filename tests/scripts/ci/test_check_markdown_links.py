#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_markdown_links.py.

The gate must scan only the git-tracked file set. Before this fix it walked the
filesystem (``ROOT.rglob("*.md")``), so an untracked directory inside the
repository -- a merged-but-not-removed worktree, a vendored checkout, or an
editor's scratch copy -- carrying a broken relative link could turn the required
PR gate red even though ``main`` was clean.

Cases:
  (i)   an untracked directory holding a markdown file with a broken relative
        link is IGNORED (the regression);
  (ii)  a tracked file with a broken relative link still FAILS the gate;
  (iii) the real tree passes and reports the tracked-file count.

The negative controls run the gate as a subprocess with captured stdout/stderr
so the gate's failure text does not contaminate the CI log.
"""

from __future__ import annotations

import importlib.util
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_markdown_links.py"

# Mirror of the gate's exclusion list, kept independent of the implementation so
# the real-tree count assertion is not circular.
IGNORED_DIRS = {
    ".git",
    ".github",
    ".claude",
    ".lake",
    "node_modules",
    "test-results",
    "results",
    "captured_artifacts",
    "runtime-secrets",
    "archive",
}

BROKEN_LINK = "# Broken\n\n[target](does-not-exist.md)\n"
CLEAN = "# Clean\n\nNo local links here.\n"


def load_module():
    spec = importlib.util.spec_from_file_location("check_markdown_links", SCRIPT)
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
    """Copy the gate under ``root`` so its ROOT resolves to that tree."""
    dest = root / "scripts" / "ci" / SCRIPT.name
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(SCRIPT, dest)
    return dest


def _run_gate(script_path: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(script_path)], capture_output=True, text=True, check=False
    )


def _posix(text: str) -> str:
    """Normalize separators so assertions hold on Windows and POSIX."""
    return text.replace("\\", "/")


def _reported_count(proc: subprocess.CompletedProcess[str]) -> int | None:
    match = re.search(r"passed for (\d+) files", proc.stdout)
    return int(match.group(1)) if match else None


def test_select_markdown_files_is_pure() -> None:
    module = load_module()
    selected = module.select_markdown_files(
        [
            "README.md",
            "docs/guide.md",
            "docs/archive/old.md",
            "results/snapshot.md",
            "node_modules/pkg/readme.md",
            ".github/workflows/ci.md",
            "scripts/notes.txt",
            "README.md",
        ]
    )
    check(
        selected == ["README.md", "docs/guide.md"],
        f"pure selector applies the ignore dirs and dedupes (got {selected})",
    )
    check(module.select_markdown_files([]) == [], "pure selector handles no candidates")


def test_untracked_directory_is_ignored() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        _init_repo(root)
        _write(root, "README.md", CLEAN)
        _git(root, "add", "README.md")
        # A stale, untracked copy of a docs surface inside the repository --
        # exactly the merged-but-not-removed worktree that produced the bug.
        _write(root, "stale_worktree/docs/notes.md", BROKEN_LINK)
        gate = _install_gate(root)
        proc = _run_gate(gate)
        check(
            proc.returncode == 0,
            f"untracked broken link is ignored (exit {proc.returncode}; "
            f"stderr: {proc.stderr.strip()})",
        )
        check("Markdown link check passed" in proc.stdout, "gate reports the pass line")
        check("stale_worktree" not in proc.stdout, "untracked path is never named")
        check(
            _reported_count(proc) == 1,
            f"gate counts only the tracked file (got: {proc.stdout.strip()})",
        )


def test_tracked_broken_link_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        _init_repo(root)
        _write(root, "README.md", CLEAN)
        _write(root, "docs/claims.md", BROKEN_LINK)
        _git(root, "add", "README.md", "docs/claims.md")
        gate = _install_gate(root)
        proc = _run_gate(gate)
        check(
            proc.returncode == 1,
            f"tracked broken link fails the gate (exit {proc.returncode})",
        )
        check("Markdown link check failed" in proc.stdout, "gate reports the failure line")
        output = _posix(proc.stdout)
        check(
            "docs/claims.md:3" in output,
            f"failure names the tracked file and line (got: {output.strip()})",
        )


def test_tracked_file_missing_from_worktree_is_skipped() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        _init_repo(root)
        _write(root, "README.md", CLEAN)
        _write(root, "docs/removed.md", BROKEN_LINK)
        _git(root, "add", "README.md", "docs/removed.md")
        _git(root, "commit", "-q", "-m", "add a doc")
        # Deleted from the worktree but still in the index: there is no content
        # to check, and the old filesystem walk never saw it either.
        (root / "docs" / "removed.md").unlink()
        gate = _install_gate(root)
        proc = _run_gate(gate)
        check(
            proc.returncode == 0,
            f"tracked-but-absent file is skipped (exit {proc.returncode}; "
            f"stderr: {proc.stderr.strip()})",
        )
        check(
            _reported_count(proc) == 1,
            f"gate still counts the live tracked file (got: {proc.stdout.strip()})",
        )


def _tracked_markdown_count(root: Path) -> int:
    """Independent count of git-tracked, existing, non-ignored Markdown files."""
    proc = subprocess.run(
        ["git", "-C", str(root), "ls-files", "-z", "--", "*.md"],
        capture_output=True,
        text=True,
        check=True,
    )
    count = 0
    for name in proc.stdout.split("\0"):
        if not name or not name.endswith(".md"):
            continue
        if any(part in IGNORED_DIRS for part in Path(name).parts):
            continue
        if (root / name).is_file():
            count += 1
    return count


def test_real_tree_passes() -> None:
    proc = _run_gate(SCRIPT)
    check(
        proc.returncode == 0,
        f"real tree passes the gate (exit {proc.returncode}; stderr: {proc.stderr.strip()})",
    )
    reported = _reported_count(proc)
    check(reported is not None, f"gate reports the pass line (got: {proc.stdout.strip()!r})")
    if reported is not None:
        expected = _tracked_markdown_count(REPO_ROOT)
        check(
            reported == expected,
            f"gate counts only git-tracked files: reported {reported}, tracked {expected}",
        )


def main() -> int:
    print("markdown link gate regression tests")
    test_select_markdown_files_is_pure()
    test_untracked_directory_is_ignored()
    test_tracked_broken_link_fails()
    test_tracked_file_missing_from_worktree_is_skipped()
    test_real_tree_passes()
    print("markdown link gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
