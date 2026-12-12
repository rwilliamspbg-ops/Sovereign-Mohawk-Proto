#!/usr/bin/env python3
"""Require scope caveats whenever deployment-scale committee bounds are cited.

The repository has a machine-checked Chernoff repair for an idealized i.i.d.
Bernoulli committee-assignment model. That theorem is easy to quote out of
context, which would turn a model result into a false deployment guarantee.
This gate scans public Markdown for citations of the deployment-scale theorem
(or its numeric bound) and fails when the document carries no explicit scope
caveat.

Historical period records are excluded: docs/archive/**, CHANGELOG.md, and
results/** snapshots. The live public claim surfaces are README.md, SCOPE.md,
SECURITY.md, docs/**, proofs/*.md, and the blog/paper pages that are not
archived.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]

DEPLOYMENT_SCALE_THEOREMS = (
    "chernoff_hierarchical_bound_deployment_scale",
    "multikrum_guard_failure_deployment_scale",
)

DEPLOYMENT_SCALE_NUMBERS = (
    re.compile(r"200\s*[×x]\s*10\s*\^?\s*-?1000"),
    re.compile(r"400\s*[×x]\s*10\s*\^?\s*-?1000"),
)

CAVEAT_PATTERNS = (
    re.compile(r"i\.d\.d?", re.IGNORECASE),
    re.compile(
        r"not (?:a |an )?(?:runtime |deployment |production |empirical )?"
        r"(?:guarantee|guarantees|liveness guarantee)",
        re.IGNORECASE,
    ),
    re.compile(r"not (?:a )?(?:deployment|production|runtime)", re.IGNORECASE),
    re.compile(r"not the deployed path", re.IGNORECASE),
    re.compile(r"under the explicit .*model", re.IGNORECASE | re.DOTALL),
    re.compile(r"\bidealized\b", re.IGNORECASE),
    re.compile(r"\bscope of the result\b", re.IGNORECASE),
    re.compile(r"\bnot a guarantee\b", re.IGNORECASE),
    re.compile(r"\bno runtime\b", re.IGNORECASE),
)

EXCLUDED_PREFIXES = (
    "docs/archive/",
    "results/",
    "tmp/",
    "artifacts/",
    "node_modules/",
    ".git/",
    ".lake/",
    "build/",
    "dist/",
    "target/",
)
EXCLUDED_FILES = {
    "CHANGELOG.md",
    "package-lock.json",
    # Internal engineering plan, not a public claim surface.
    "docs/LEAN_AXIOM_AUDIT_AND_REMOVAL_PLAN.md",
}


def iter_public_markdown() -> list[Path]:
    files: list[Path] = []
    roots = [REPO_ROOT / "docs", REPO_ROOT / "proofs", REPO_ROOT]
    for root in roots:
        if not root.exists():
            continue
        for path in root.rglob("*.md"):
            rel = path.relative_to(REPO_ROOT).as_posix()
            if rel in EXCLUDED_FILES:
                continue
            if any(rel.startswith(prefix) for prefix in EXCLUDED_PREFIXES):
                continue
            if any(
                part in {".lake", "node_modules", ".git", "build", "dist", "target"}
                for part in path.relative_to(REPO_ROOT).parts
            ):
                continue
            files.append(path)
    # De-duplicate while preserving a deterministic order.
    return sorted({path.relative_to(REPO_ROOT).as_posix(): path for path in files}.values())


def citation_lines(text: str) -> list[tuple[int, str]]:
    lines: list[tuple[int, str]] = []
    for number, line in enumerate(text.splitlines(), start=1):
        stripped = line.lstrip()
        # Tool output and Lean declarations are not prose claims; a #print
        # axioms line names a theorem without asserting a deployment result.
        if stripped.startswith(("#print", "def ", "theorem ", "lemma ", "example ")):
            continue
        if any(theorem in line for theorem in DEPLOYMENT_SCALE_THEOREMS):
            lines.append((number, line))
            continue
        if any(pattern.search(line) for pattern in DEPLOYMENT_SCALE_NUMBERS):
            lines.append((number, line))
    return lines


def has_caveat(text: str) -> bool:
    return any(pattern.search(text) for pattern in CAVEAT_PATTERNS)


def check_text(rel: str, text: str) -> list[dict[str, object]]:
    hits = citation_lines(text)
    if not hits or has_caveat(text):
        return []
    return [
        {
            "file": rel,
            "line": number,
            "text": line.strip(),
            "reason": "deployment-scale bound cited without a scope caveat",
        }
        for number, line in hits
    ]


def collect_violations() -> tuple[list[dict[str, object]], int, int]:
    violations: list[dict[str, object]] = []
    checked = 0
    files = iter_public_markdown()
    for rel in files:
        text = (REPO_ROOT / rel).read_text(encoding="utf-8")
        if not citation_lines(text):
            continue
        checked += 1
        violations.extend(check_text(rel, text))
    return violations, checked, len(files)


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--json", action="store_true", help="Emit a JSON report.")
    args = parser.parse_args()

    violations, checked, file_count = collect_violations()

    if args.json:
        print(
            json.dumps(
                {
                    "ok": not violations,
                    "public_markdown_files_checked": file_count,
                    "files_with_citations": checked,
                    "violations": violations,
                },
                indent=2,
                sort_keys=True,
            )
        )
    else:
        if not violations:
            print(
                f"claim scope citation check passed: "
                f"{file_count} public markdown files, "
                f"{checked} with deployment-scale citations, all caveated"
            )
        else:
            print("claim scope citation check failed")
            for violation in violations:
                print(f"  - {violation['file']}:{violation['line']}: " f"{violation['reason']}")
                print(f"    {violation['text']}")

    return 0 if not violations else 1


if __name__ == "__main__":
    raise SystemExit(main())
