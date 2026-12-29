#!/usr/bin/env python3
"""Pin the hand-written claim counts on the public surfaces to the tree.

README and docs/EXTERNAL_AUDIT_SCOPE state how many traceability-matrix rows
exist and how many standing assumptions remain. Both numbers were written by
hand and no gate compared them to the tree, so both drifted silently: the row
count went 15 -> 27 -> 39 while README and the scope doc still said 27 and 23,
and the standing-assumption count went two -> four while README still said two.

The same failure then repeated for the toolchain-trust declaration count: the
external audit of 2026-12-28 (F3 / issue #794) found README, Claim Boundary v1
and the formal-verification row quoting 11 while docs/AUDIT_ASSURANCE_STATUS and
docs/AUDIT_RECRUITMENT still quoted v1.3's figure of 8. Those three surfaces now
carry a marker pinned to the frozen boundary's inventory.

This script derives the row count from proofs/FORMAL_TRACEABILITY_MATRIX.md
and cross-checks the documents' machine-readable markers and their
assumption-name sets. Markers are HTML comments, so they render invisibly:

    <!-- matrix-rows: N -->
    <!-- standing-assumptions: N -->
    <!-- native-decide-declarations: N -->
"""

from __future__ import annotations

import importlib.util
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
MATRIX = ROOT / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
README = ROOT / "README.md"
SCOPE = ROOT / "docs" / "EXTERNAL_AUDIT_SCOPE.md"
ASSURANCE = ROOT / "docs" / "AUDIT_ASSURANCE_STATUS.md"
RECRUITMENT = ROOT / "docs" / "AUDIT_RECRUITMENT.md"

MARKER = re.compile(r"<!--\s*(matrix-rows|standing-assumptions):\s*(\d+)\s*-->")
ROW = re.compile(r"^\|\s*(\d+)\s*\|", re.MULTILINE)
# The public surfaces that quote the toolchain-trust declaration count.
TRUST_DOCS = (README, ASSURANCE, RECRUITMENT)
TRUST_MARKER = re.compile(r"<!--\s*native-decide-declarations:\s*(\d+)\s*-->")


def matrix_row_count() -> int:
    """Count the main traceability table's rows (the Workstream 4 table has no
    leading row-number column, so it is not matched)."""
    return len(ROW.findall(MATRIX.read_text(encoding="utf-8")))


def markers(path: Path) -> dict[str, int]:
    return {m.group(1): int(m.group(2)) for m in MARKER.finditer(path.read_text(encoding="utf-8"))}


def _head(name: str) -> str:
    """`Ed25519GroupLaws affineBase` and `Ed25519GroupLaws` name the same
    assumption; compare the leading identifier so prose arguments do not matter."""
    m = re.match(r"[A-Za-z_][A-Za-z0-9_']*", name)
    return m.group(0) if m else name


def readme_assumptions() -> set[str]:
    text = README.read_text(encoding="utf-8")
    # Key off the machine-readable marker rather than a literal word, so the
    # count can move without editing this anchor.
    m = re.search(r"<!--\s*standing-assumptions:\s*\d+\s*-->", text)
    if m is None:
        raise SystemExit("check_claim_counts: README is missing the standing-assumptions marker")
    start = m.end()
    end = text.index('"Axiom-free" is therefore')
    return {_head(n) for n in re.findall(r"^- `([^`]+)`", text[start:end], flags=re.MULTILINE)}


def scope_assumptions() -> set[str]:
    text = SCOPE.read_text(encoding="utf-8")
    m = re.search(
        r"So the full set of standing assumptions is (.+?)\. None is an", text, flags=re.DOTALL
    )
    if m is None:
        raise SystemExit("check_claim_counts: could not find the scope doc's assumption sentence")
    return {_head(n) for n in re.findall(r"`([^`]+)`", m.group(1))}


def _rel(path: Path) -> str:
    try:
        return str(path.relative_to(ROOT))
    except ValueError:
        return path.name


def expected_trust_declarations() -> int:
    """The authoritative toolchain-trust inventory.

    It is owned by ``check_claim_boundary_enforcement.py``, which pins the count
    against the Lean sources and the frozen boundary's own sentence; this module
    only has to stop the other public surfaces quoting a different figure.
    """
    path = Path(__file__).resolve().parent / "check_claim_boundary_enforcement.py"
    spec = importlib.util.spec_from_file_location("check_claim_boundary_enforcement", path)
    if spec is None or spec.loader is None:
        raise SystemExit(f"check_claim_counts: could not load {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return int(module.V1_EXPECTED_TRUST_DECLARATIONS)


def trust_markers(docs: tuple[Path, ...] | None = None) -> dict[str, int | None]:
    """The ``native-decide-declarations`` marker in each public trust surface."""
    if docs is None:
        docs = TRUST_DOCS
    out: dict[str, int | None] = {}
    for path in docs:
        try:
            text = path.read_text(encoding="utf-8")
        except OSError:
            out[_rel(path)] = None
            continue
        match = TRUST_MARKER.search(text)
        out[_rel(path)] = int(match.group(1)) if match else None
    return out


def trust_marker_problems(markers: dict[str, int | None], expected: int) -> list[str]:
    """One problem per missing or stale marker (pure, so tests can drive it)."""
    problems: list[str] = []
    for rel, got in markers.items():
        if got is None:
            problems.append(
                f"{rel}: missing the native-decide-declarations marker "
                f"(the toolchain-trust declaration count must be pinned, not hand-written)"
            )
        elif got != expected:
            problems.append(
                f"{rel}: native-decide-declarations marker is {got}, expected {expected} "
                f"(the frozen boundary's inventory)"
            )
    return problems


def main() -> int:
    failures: list[str] = []
    actual_rows = matrix_row_count()

    for path in (README, SCOPE):
        got = markers(path).get("matrix-rows")
        if got != actual_rows:
            failures.append(
                f"{_rel(path)}: matrix-rows marker is {got}, " f"matrix has {actual_rows} rows"
            )

    readme_m = markers(README)
    scope_m = markers(SCOPE)
    if readme_m.get("standing-assumptions") != scope_m.get("standing-assumptions"):
        failures.append(
            "standing-assumptions marker disagrees: "
            f"README={readme_m.get('standing-assumptions')} "
            f"scope={scope_m.get('standing-assumptions')}"
        )

    readme_set = readme_assumptions()
    scope_set = scope_assumptions()
    if readme_set != scope_set:
        failures.append(
            "assumption name sets disagree: "
            f"README-only={sorted(readme_set - scope_set)} "
            f"scope-only={sorted(scope_set - readme_set)}"
        )

    failures.extend(trust_marker_problems(trust_markers(), expected_trust_declarations()))

    if failures:
        print("claim count check FAILED", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
        return 1

    print(
        f"claim count check passed: {actual_rows} matrix rows; "
        f"{len(readme_set)} standing assumptions; "
        f"{expected_trust_declarations()} native_decide declarations"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
