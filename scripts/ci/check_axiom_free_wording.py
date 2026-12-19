#!/usr/bin/env python3
"""Fail when an unqualified "axiom-free"/"sorry-free" claim reaches the claim surface.

Claim Boundary v1.3 (docs/CLAIM_BOUNDARY_V1.md) replaced the unqualified
sentence "the Lean development is axiom-free and sorry-free" with a precise
statement: no hand-written `axiom`, no `sorry`/`admit`, and eight
`native_decide`/`Lean.ofReduceBool` declarations that carry toolchain trust
(all negative controls or IEEE-754 testbed lemmas). Any public document that
still asserts the unqualified form -- or repeats the phrase with no adjacent
qualifier -- drifts from the boundary.

This gate scans README.md and the top-level docs/*.md for the phrase and
requires, in the same paragraph, either the `native_decide`/`Lean.ofReduceBool`
toolchain trust or a pointer to Claim Boundary v1 section 4.

Legitimate quotations are handled by qualifying them in place (the quoted old
sentence carries an adjacent `native_decide` pointer); a document owned by a
separate remediation task is listed in ALLOWED_FILES with a written reason, so
two tasks do not concurrently edit the same file.

Usage:
    python3 scripts/ci/check_axiom_free_wording.py [--repo-root .]
"""

from __future__ import annotations

import argparse
import re
import sys
from pathlib import Path

# The two phrases Claim Boundary v1.3 qualifies. Matched case-insensitively so
# a sentence-initial "Axiom-free" is caught too.
PHRASE_RE = re.compile(r"\baxiom-free\b|\bsorry-free\b", re.IGNORECASE)

# A paragraph is *qualified* if it names the native_decide toolchain trust ...
NATIVE_RE = re.compile(r"native_decide|Lean\.ofReduceBool")
# ... or points at Claim Boundary v1 section 4.
BOUNDARY_RE = re.compile(r"claim[ _-]?boundary[ _-]?v1", re.IGNORECASE)
SECTION_RE = re.compile(r"§\s*4|section\s+4|#4", re.IGNORECASE)

# Files this gate does not enforce, each with a written reason. Everything else
# under README.md / docs/*.md must qualify the phrase in place.
ALLOWED_FILES: dict[str, str] = {
    "docs/ACADEMIC_PAPER.md": (
        "Owned by a separate remediation task that applies the same v1.3 "
        "qualification; excluded here so this gate and that task do not "
        "concurrently edit the same file."
    ),
}


def public_surface(repo_root: Path) -> list[Path]:
    """README.md plus the top-level docs/*.md (the surface the grep audits)."""
    files: list[Path] = []
    readme = repo_root / "README.md"
    if readme.is_file():
        files.append(readme)
    docs = repo_root / "docs"
    if docs.is_dir():
        files.extend(sorted(docs.glob("*.md")))
    return files


def paragraphs(text: str) -> list[str]:
    """Split into blank-line-separated blocks so qualification can be judged
    against the whole sentence, not a single wrapped line."""
    blocks: list[str] = []
    current: list[str] = []
    for line in text.splitlines():
        if line.strip():
            current.append(line)
        elif current:
            blocks.append("\n".join(current))
            current = []
    if current:
        blocks.append("\n".join(current))
    return blocks


def is_qualified(block: str) -> bool:
    if NATIVE_RE.search(block):
        return True
    return bool(BOUNDARY_RE.search(block) and SECTION_RE.search(block))


def check_file(path: Path, rel: str) -> list[str]:
    violations: list[str] = []
    for block in paragraphs(path.read_text(encoding="utf-8", errors="ignore")):
        match = PHRASE_RE.search(block)
        if match is None or is_qualified(block):
            continue
        line = next(l for l in block.splitlines() if PHRASE_RE.search(l))
        violations.append(
            f"{rel}: unqualified '{match.group(0)}' with no adjacent "
            f"`native_decide`/`Lean.ofReduceBool` qualifier or Claim Boundary v1 "
            f"section-4 pointer: {line.strip()[:160]}"
        )
    return violations


def main() -> int:
    ap = argparse.ArgumentParser(description="Axiom-free wording gate")
    ap.add_argument("--repo-root", default=None, help="repository root (default: two levels up)")
    args = ap.parse_args()
    root = Path(args.repo_root).resolve() if args.repo_root else Path(__file__).resolve().parents[2]

    files = public_surface(root)
    if not files:
        print(f"axiom-free wording check: no claim surface found under {root}", file=sys.stderr)
        return 2

    violations: list[str] = []
    skipped: list[str] = []
    scanned = 0
    for path in files:
        rel = path.relative_to(root).as_posix()
        if rel in ALLOWED_FILES:
            skipped.append(rel)
            continue
        scanned += 1
        violations.extend(check_file(path, rel))

    if violations:
        print("axiom-free wording check FAILED:", file=sys.stderr)
        for violation in violations:
            print(f"  - {violation}", file=sys.stderr)
        print(
            "  Fix: qualify the phrase with the eight `native_decide`/`Lean.ofReduceBool` "
            "declarations or point at docs/CLAIM_BOUNDARY_V1.md section 4.",
            file=sys.stderr,
        )
        return 1

    print(
        f"axiom-free wording check passed: {scanned} file(s) scanned, "
        f"{len(skipped)} allowlisted ({', '.join(skipped) if skipped else 'none'})."
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
