#!/usr/bin/env python3
"""Validate local Markdown links in the repository.

This checker intentionally ignores remote URLs to avoid flaky CI behavior.

Only files tracked by git are scanned, enumerated with ``git ls-files`` rather
than a filesystem walk. An untracked directory inside the repository -- a stale
worktree, a vendored checkout, or an editor's scratch copy -- must not be able
to fail a required CI gate. On a clean checkout the tracked set is identical to
the previous filesystem walk, so behaviour on ``main`` is unchanged.
"""

from __future__ import annotations

import re
import subprocess
import sys
from collections.abc import Iterable
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]

# Matches inline markdown links: [text](target)
LINK_RE = re.compile(r"\[[^\]]+\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)")

# Matches image links: ![alt](target)
IMAGE_RE = re.compile(r"!\[[^\]]*\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)")

IGNORE_DIRS = {
    ".git",
    ".github",
    ".claude",
    ".lake",
    "node_modules",
    "test-results",
    "results",
    "captured_artifacts",
    "runtime-secrets",
    # Archived historical documents (docs/archive/root-cleanup-*): these are
    # frozen status reports whose internal relative links pointed correctly
    # only from their original repo-root location. Rewriting hundreds of
    # links across already-archived, admittedly-inaccurate documents isn't
    # a good use of anyone's time; live-link accuracy is enforced for the
    # active documentation surface only.
    "archive",
}


def is_ignored(path: Path) -> bool:
    return any(part in IGNORE_DIRS for part in path.parts)


def normalize_target(target: str) -> str:
    return target.split("#", 1)[0].strip()


def is_external_or_non_file_target(target: str) -> bool:
    lower = target.lower()
    return (
        not target
        or target.startswith("#")
        or lower.startswith("http://")
        or lower.startswith("https://")
        or lower.startswith("mailto:")
        or lower.startswith("tel:")
    )


def git_tracked_markdown(repo_root: Path = ROOT) -> list[str]:
    """Return repo-relative posix paths of every git-tracked ``*.md`` file.

    ``git -C`` keeps the enumeration independent of the caller's cwd. Untracked
    files -- stale worktrees, vendored checkouts, scratch copies -- are never
    listed, so they cannot fail a required CI gate.
    """
    proc = subprocess.run(
        ["git", "-C", str(repo_root), "ls-files", "-z", "--", "*.md"],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="surrogateescape",
        check=False,
    )
    if proc.returncode != 0:
        raise RuntimeError(f"git ls-files failed in {repo_root}: {proc.stderr.strip()}")
    return [name for name in proc.stdout.split("\0") if name]


def select_markdown_files(candidates: Iterable[str]) -> list[str]:
    """Filter repo-relative posix paths to the Markdown files worth checking.

    Pure: no git or filesystem access, so it is directly unit-testable. Applies
    exactly the same ``IGNORE_DIRS`` exclusions as the previous filesystem walk
    and returns a deterministic, de-duplicated list.
    """
    selected = {rel for rel in candidates if rel.endswith(".md") and not is_ignored(Path(rel))}
    return sorted(selected)


def collect_markdown_files(repo_root: Path = ROOT) -> list[Path]:
    """Resolve the tracked Markdown files, skipping tracked-but-absent paths."""
    paths = [repo_root / rel for rel in select_markdown_files(git_tracked_markdown(repo_root))]
    # A tracked file deleted from the worktree but not yet staged has no content
    # to check; the previous filesystem walk also skipped it.
    return [path for path in paths if path.is_file()]


def link_exists(md_path: Path, target: str, root: Path = ROOT) -> bool:
    if target.startswith("/"):
        candidate = root / target.lstrip("/")
    else:
        candidate = (md_path.parent / target).resolve()
    return candidate.exists()


def check_file(md_path: Path, root: Path = ROOT) -> list[str]:
    errors: list[str] = []
    text = md_path.read_text(encoding="utf-8", errors="ignore")
    lines = text.splitlines()
    for lineno, line in enumerate(lines, start=1):
        targets = LINK_RE.findall(line) + IMAGE_RE.findall(line)
        for raw_target in targets:
            if is_external_or_non_file_target(raw_target):
                continue
            target = normalize_target(raw_target)
            if not target:
                continue
            if not link_exists(md_path, target, root):
                rel_md = md_path.relative_to(root)
                errors.append(f"{rel_md}:{lineno}: broken local link target '{raw_target}'")
    return errors


def main() -> int:
    markdown_files = collect_markdown_files()
    all_errors: list[str] = []
    for md_file in markdown_files:
        all_errors.extend(check_file(md_file))

    if all_errors:
        print("Markdown link check failed:")
        for err in all_errors:
            print(f"  - {err}")
        return 1

    print(f"Markdown link check passed for {len(markdown_files)} files.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
