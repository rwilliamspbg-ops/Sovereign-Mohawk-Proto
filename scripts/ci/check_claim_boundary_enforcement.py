#!/usr/bin/env python3
"""Enforce the frozen Claim Boundary v1 against the matrix and generated boundary.

Why
---
``docs/CLAIM_BOUNDARY_V1.md`` is the authoritative public claim surface.  It is
frozen: a public document that asserts something unsupported by it is out of
scope, and amendments require a new version with an explicit diff.  The matrix
and ``docs/FORMAL_CLAIM_BOUNDARY.md`` are derived from that surface, so v1 is frozen at 51 rows and the live matrix and generated boundary may be
ahead of it (currently 62 rows) without amending v1; the gate checks v1's
frozen content and frozen row count, not the live row count.  It also catches
a v1 number that no longer matches its own frozen baseline or the artifacts, a
hand-edited generated boundary, a stale count marker, or a citation that lost
its scope caveat.

This gate is the composition guard and checks:

* frozen conformance -- v1's matrix row count, its toolchain-trust inventory
  (11 declarations, 15 syntactic ``native_decide`` occurrences, 6 files) and
  its matrix amendments (row 7's demoted status, row 15's retired witnesses)
  still hold against the current tree;
* generated freshness -- ``docs/FORMAL_CLAIM_BOUNDARY.md`` equals a fresh
  generation from the matrix and ``proofs/theorem_claims.json``;
* composition -- ``check_theorem_claims.py``, ``check_claim_counts.py``,
  ``check_claim_scope_citations.py`` and ``check_dp_epsilon_claims.py``
  (r734 achieved_epsilon stays a zCDP-derived budget, never exact) still pass, so a claimed theorem/symbol
  target, a hand-written count marker, or a deployment-scale citation cannot
  silently exceed the matrix/boundary;
* artifact fidelity -- the ZK point-in-time figures and the 8-row float boundary
  table v1 quotes still match the checked-in artifacts they cite.

Stdlib-only, no Lean/Go toolchain, deterministic, and takes ``--repo-root`` so
tests can run it against a fixture.  Exit 0 iff every check passes.

Usage:
    python3 scripts/ci/check_claim_boundary_enforcement.py [--repo-root .] [--json]
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
from collections.abc import Iterable
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import check_native_decide_trust as native
import check_status_trust as trust
import generate_formal_claim_boundary as generator

V1_REL = "docs/CLAIM_BOUNDARY_V1.md"
BOUNDARY_REL = "docs/FORMAL_CLAIM_BOUNDARY.md"
MATRIX_REL = "proofs/FORMAL_TRACEABILITY_MATRIX.md"
CLAIMS_REL = "proofs/theorem_claims.json"
TAXONOMY_REL = "proofs/status_taxonomy.json"
FLOAT_VECTORS_REL = "proofs/float_order_boundary_vectors.json"
ZK_ARTIFACTS = (
    "results/zk/weight-proof-latest.json",
    "results/zk/weight-proof-seeded-latest.json",
)

# v1.3 replaced two row-15 witnesses that do not exist and are false against the
# current transferSpec.  They may survive only inside an explicit correction /
# retirement note; the Status cell and bare Notes use are a reintroduction.
RETIRED_ROW15_WITNESSES = (
    "transferSpec_absent_account_drops_value",
    "transferSpec_permits_insufficient_balance",
)
RETIREMENT_RE = re.compile(
    r"correction|supersed|does not exist|not provable|retired|replaced", re.IGNORECASE
)

V1_ROW_COUNT_RE = re.compile(r"FORMAL_TRACEABILITY_MATRIX\.md`[^)\n]*?(\d+)\s+rows")
V1_TRUST_COUNT_RE = re.compile(
    r"\*\*(\d+)\*\* syntactic `native_decide` occurrences across \*\*(\d+)\*\* files"
)
V1_TRUST_DECLARATIONS_RE = re.compile(r"\beleven\b")
V1_TRUST_SENTENCE_MARKER = "transitively depend on `Lean.ofReduceBool`"
V1_TRUST_SENTENCE_STOP = ". "
# v1.4's frozen inventory.  A v1 amendment that changes this count must
# update this constant and the v1 text together.
V1_EXPECTED_TRUST_DECLARATIONS = 11
# v1 is frozen at this many matrix rows; the live matrix/boundary may be
# ahead (currently 62) without a v1 amendment.  The gate checks this frozen
# baseline, not the live row count.
FROZEN_V1_ROW_COUNT = 51

LEAN_FILE_RE = re.compile(
    r"`((?:\.\./)?(?:LeanFormalization|Specification|Refinement)/[A-Za-z0-9_]+\.lean)`"
)
DECL_RE = re.compile(r"`([A-Za-z_][A-Za-z0-9_.']*)`")
DECL_KINDS = r"(?:theorem|lemma|def|inductive|structure|axiom|abbrev)"
FLOAT_ROW_RE = re.compile(
    r"^\|\s*\d+\s*\|\s*`([^`]+)`\s*\|\s*(\d+)(?:\s*\([^)]*\))?\s*\|\s*([^|]+?)\s*"
    r"\|\s*([^|]+?)\s*\|\s*([^|]+?)\s*\|",
    re.MULTILINE,
)
NUMBER_RE = re.compile(r"\d[\d,]*(?:\.\d+)?")


def _read(root: Path, rel: str) -> str | None:
    """Read a repo file with universal newlines (a CRLF checkout must not drift)."""
    try:
        return (root / rel).read_text(encoding="utf-8")
    except OSError:
        return None


def _declared_in_allowlist(name: str, proofs_root: Path, allowlisted: Iterable[str]) -> str | None:
    """Return the allowlisted Lean file declaring ``name`` (or None)."""
    short = name.split(".")[-1]
    pattern = re.compile(rf"^\s*{DECL_KINDS}\s+{re.escape(short)}\b", re.MULTILINE)
    for rel in sorted(allowlisted):
        text = _read(proofs_root, rel)
        if text and pattern.search(text):
            return rel
    return None


def _numbers(text: str) -> list[float]:
    return [float(match.replace(",", "")) for match in NUMBER_RE.findall(text)]


def _close(actual: float, claimed: float, *, rel_tol: float = 5e-4, abs_tol: float = 5e-3) -> bool:
    return abs(actual - claimed) <= max(abs_tol, abs(claimed) * rel_tol)


class Report:
    def __init__(self) -> None:
        self.failures: list[tuple[str, str]] = []

    def add(self, check: str, message: str) -> None:
        self.failures.append((check, message))


def check_frozen_boundary(
    root: Path,
    rows: list[dict],
    taxonomy_ids: set[str],
    proofs_root: Path,
    report: Report,
) -> None:
    """v1's counts, trust inventory and matrix amendments must still hold."""
    v1 = _read(root, V1_REL)
    if v1 is None:
        report.add(V1_REL, f"missing frozen boundary {V1_REL}")
        return

    row_match = V1_ROW_COUNT_RE.search(v1)
    if row_match is None:
        report.add(
            V1_REL,
            "cannot parse the matrix row count from the frozen boundary's "
            "'How to use' paragraph",
        )
    elif int(row_match.group(1)) != FROZEN_V1_ROW_COUNT:
        report.add(
            V1_REL,
            f"frozen boundary says {row_match.group(1)} matrix rows but v1 is frozen "
            f"at {FROZEN_V1_ROW_COUNT}; the live matrix may be ahead "
            f"({len(rows)} rows) without amending v1, but if v1 was altered restore "
            f"it to its frozen text",
        )

    # Toolchain-trust inventory: the declaration count, the syntactic occurrence
    # count, and the file set must all match the Lean sources and the gate's
    # allowlist.  A new native_decide in an allowlisted file changes the count
    # and therefore requires a v1 amendment.
    allowlisted = set(native.ALLOWED_FILES)
    count_match = V1_TRUST_COUNT_RE.search(v1)
    if count_match is None:
        report.add(
            V1_REL,
            "cannot parse the native_decide occurrence/file counts from the frozen " "boundary",
        )
    else:
        occurrences, files = int(count_match.group(1)), int(count_match.group(2))
        violations, counts = native.scan_sources(proofs_root)
        if violations:
            report.add(
                "native_decide_trust",
                "source scan found un-allowlisted native_decide: " + "; ".join(violations[:3]),
            )
        total = sum(counts.values())
        if total != occurrences:
            report.add(
                V1_REL,
                f"frozen boundary says {occurrences} native_decide occurrences but "
                f"the Lean source scan finds {total}",
            )
        if len(counts) != files:
            report.add(
                V1_REL,
                f"frozen boundary says {files} files carry native_decide but the "
                f"source scan finds {len(counts)}",
            )
        named_files = {
            match[3:] if match.startswith("proofs/") else match
            for match in LEAN_FILE_RE.findall(v1)
        }
        if named_files != allowlisted:
            report.add(
                V1_REL,
                f"frozen boundary names {sorted(named_files)} but the native_decide "
                f"allowlist is {sorted(allowlisted)}",
            )

    marker = v1.find(V1_TRUST_SENTENCE_MARKER)
    if marker < 0:
        report.add(V1_REL, "cannot locate the toolchain-trust sentence in the frozen boundary")
    else:
        window_start = max(0, marker - 400)
        segment = v1[marker : marker + 2000].split(V1_TRUST_SENTENCE_STOP)[0]
        declarations = {
            name
            for name in DECL_RE.findall(segment)
            if _declared_in_allowlist(name, proofs_root, allowlisted)
        }
        if not V1_TRUST_DECLARATIONS_RE.search(v1[window_start : marker + len(segment)]):
            report.add(
                V1_REL,
                "the toolchain-trust sentence no longer says 'eleven declarations'",
            )
        if len(declarations) != V1_EXPECTED_TRUST_DECLARATIONS:
            report.add(
                V1_REL,
                f"frozen boundary names {len(declarations)} trust-carrying declarations; "
                f"expected {V1_EXPECTED_TRUST_DECLARATIONS}: {sorted(declarations)}",
            )

    # v1.3 matrix amendments: row 7's demoted status and row 15's retired
    # witnesses must not be silently reverted or re-presented as current.
    by_id = {row["id"]: row for row in rows}
    row7 = by_id.get(7)
    if row7 is None:
        report.add(MATRIX_REL, "matrix has no row 7; v1's v1.3 amendment cannot be verified")
    else:
        status_id = trust.status_id_from_cell(row7["status"], taxonomy_ids)
        if status_id != "empirically_verified_integration":
            report.add(
                MATRIX_REL,
                f"row 7 status {row7['status'][:80]!r} does not resolve to "
                f"empirically_verified_integration (v1.3 amendment)",
            )

    row15 = by_id.get(15)
    if row15 is None:
        report.add(MATRIX_REL, "matrix has no row 15; v1's v1.3 amendment cannot be verified")
    else:
        if "mass_conservation_proved" not in row15["status"]:
            report.add(
                MATRIX_REL,
                "row 15 Status no longer contains mass_conservation_proved " "(v1.3 amendment)",
            )
        for name in RETIRED_ROW15_WITNESSES:
            if name in row15["status"]:
                report.add(
                    MATRIX_REL,
                    f"row 15 Status still names retired witness {name!r}",
                )
            elif name in row15["notes"] and not RETIREMENT_RE.search(row15["notes"]):
                report.add(
                    MATRIX_REL,
                    f"row 15 Notes name retired witness {name!r} without a "
                    f"correction/retirement marker",
                )


def check_generated_boundary(
    root: Path, rows: list[dict], claims_count: int, report: Report
) -> None:
    """The generated boundary must equal a fresh generation and quote the right counts."""
    try:
        fresh = generator.compute(root)
    except (OSError, ValueError, json.JSONDecodeError) as exc:
        report.add(BOUNDARY_REL, f"cannot regenerate the boundary: {exc}")
        return

    current = _read(root, BOUNDARY_REL)
    if current is None:
        report.add(BOUNDARY_REL, f"missing generated boundary {BOUNDARY_REL}")
    elif current != fresh:
        report.add(
            BOUNDARY_REL,
            f"{BOUNDARY_REL} is out of date; regenerate with "
            f"`python3 scripts/ci/generate_formal_claim_boundary.py` and review the "
            f"diff (do not hand-edit)",
        )

    header_rows = re.search(r"\((\d+) rows\)", fresh)
    header_records = re.search(r"\((\d+) records\)", fresh)
    if header_rows is None or int(header_rows.group(1)) != len(rows):
        report.add(
            BOUNDARY_REL,
            f"generated boundary header row count is "
            f"{header_rows.group(1) if header_rows else 'missing'}, expected {len(rows)}",
        )
    if header_records is None or int(header_records.group(1)) != claims_count:
        report.add(
            BOUNDARY_REL,
            f"generated boundary header claim count is "
            f"{header_records.group(1) if header_records else 'missing'}, "
            f"expected {claims_count}",
        )


def load_claim_count(root: Path) -> tuple[int | None, str | None]:
    text = _read(root, CLAIMS_REL)
    if text is None:
        return None, f"missing {CLAIMS_REL}"
    try:
        data = json.loads(text)
    except json.JSONDecodeError as exc:
        return None, f"{CLAIMS_REL} is not valid JSON: {exc}"
    records = data.get("claims")
    if not isinstance(records, list):
        return None, f"{CLAIMS_REL} has no 'claims' list"
    return len(records), None


def check_zk_artifacts(root: Path, v1: str | None, report: Report) -> None:
    """The point-in-time ZK figures quoted by v1 must match their artifacts."""
    if v1 is None:
        return
    claimed = _numbers(v1)
    for rel in ZK_ARTIFACTS:
        raw = _read(root, rel)
        if raw is None:
            report.add(rel, f"missing ZK artifact {rel} cited by the frozen boundary")
            continue
        try:
            data = json.loads(raw)
        except json.JSONDecodeError as exc:
            report.add(rel, f"invalid JSON: {exc}")
            continue
        expected = []
        try:
            expected.append((int(data["constraints"]), False))
            expected.append((float(data["verify"]["mean_ms"]), True))
            expected.append((float(data["prove"]["mean_ms"]), True))
            if "seeded" in Path(rel).name and "setup" in data:
                # v1 quotes the seeded development-setup time, not the legacy one.
                expected.append((float(data["setup"]["mean_ms"]) / 1000.0, True))
        except (KeyError, TypeError, ValueError) as exc:
            report.add(rel, f"unexpected ZK artifact schema: {exc}")
            continue
        missing = []
        for value, is_float in expected:
            if is_float:
                ok = any(_close(value, number) for number in claimed)
            else:
                # Constraint counts are exact: a one-constraint drift is a
                # stale public figure, not a rounding difference.
                ok = any(int(number) == value for number in claimed)
            if not ok:
                missing.append(value)
        if missing:
            report.add(
                rel,
                "the frozen boundary does not report the checked-in artifact values "
                f"{missing}; regenerate/update the artifact and amend v1 rather than "
                f"hand-editing the prose",
            )


def check_float_vectors(root: Path, v1: str | None, report: Report) -> None:
    """The 8-row float boundary table v1 quotes must match the checked-in vectors."""
    if v1 is None:
        return
    raw = _read(root, FLOAT_VECTORS_REL)
    if raw is None:
        report.add(FLOAT_VECTORS_REL, f"missing {FLOAT_VECTORS_REL} cited by v1")
        return
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as exc:
        report.add(FLOAT_VECTORS_REL, f"invalid JSON: {exc}")
        return

    vectors = data.get("vectors", [])
    try:
        expected_rows = [
            (
                vector["name"],
                int(vector["bits"]),
                vector["classification"],
                vector.get("goOutcome"),
                vector.get("goTest"),
            )
            for vector in vectors
        ]
    except (KeyError, TypeError, ValueError) as exc:
        report.add(FLOAT_VECTORS_REL, f"unexpected vector schema: {exc}")
        return
    section = v1.split("### Float order boundary vectors", 1)
    if len(section) != 2:
        report.add(V1_REL, "frozen boundary has no 'Float order boundary vectors' section")
        return
    table = section[1].split("\n## ", 1)[0]
    rows = FLOAT_ROW_RE.findall(table)
    if len(rows) != len(vectors):
        report.add(
            V1_REL,
            f"frozen boundary float table has {len(rows)} rows but "
            f"{FLOAT_VECTORS_REL} has {len(vectors)}",
        )
    # Not strict: a row-count mismatch is already reported above, and a short
    # table must produce that one failure rather than a zip() traceback.
    for row_values, expected in zip(rows, expected_rows):
        name, bits, classification, go_outcome, go_test = row_values
        exp_name, exp_bits, exp_classification, exp_outcome, exp_gotest = expected
        actual = (name, int(bits), classification.strip())
        if actual != (exp_name, exp_bits, exp_classification):
            report.add(
                V1_REL,
                f"float row {name}/{bits}/{classification.strip()} does not match "
                f"{FLOAT_VECTORS_REL} ({exp_name}/{exp_bits}/{exp_classification})",
            )
        # The last two columns are copies of the vector file's own fields; the
        # v1.6 amendment corrected them once (rows 2 and 3 said "no Go test yet"
        # after both were covered), so they are gated here.
        if exp_outcome is not None and go_outcome.strip() != exp_outcome:
            report.add(
                V1_REL,
                f"float row {name} Go outcome {go_outcome.strip()!r} does not match "
                f"{FLOAT_VECTORS_REL} ({exp_outcome!r})",
            )
        if exp_gotest is None:
            if go_test.strip() and "no go test" not in go_test.lower():
                report.add(
                    V1_REL,
                    f"float row {name} names a Go test ({go_test.strip()!r}) but "
                    f"{FLOAT_VECTORS_REL} records none",
                )
        elif exp_gotest not in go_test:
            report.add(
                V1_REL,
                f"float row {name} Go test column {go_test.strip()!r} does not name "
                f"{FLOAT_VECTORS_REL}'s {exp_gotest!r}",
            )

    sanitizer = data.get("sanitizer", {})
    if (
        sanitizer.get("file") != "internal/multikrum.go"
        or sanitizer.get("function") != "validateFiniteGradients"
    ):
        report.add(
            FLOAT_VECTORS_REL,
            f"unexpected sanitizer contract: {sanitizer.get('file')}/"
            f"{sanitizer.get('function')}",
        )
    elif _read(root, "internal/multikrum.go") is None or "validateFiniteGradients" not in (
        _read(root, "internal/multikrum.go") or ""
    ):
        report.add(FLOAT_VECTORS_REL, "internal/multikrum.go no longer defines the cited sanitizer")
    if "internal/multikrum.go" not in v1 or "validateFiniteGradients" not in v1:
        report.add(V1_REL, "frozen boundary no longer cites the Go sanitizer contract")


def check_matrix_symbols(root: Path, rows: list[dict], report: Report) -> None:
    """Static proxy: every matrix symbol must occur in the Lean sources.

    The kernel-level axiom probe (``check_status_trust.py`` /
    ``check_native_decide_trust.py``) remains the authority for whether a cited
    declaration exists and carries only foundation axioms.  This check catches
    the cheaper failure -- a renamed or deleted symbol left in the matrix --
    without requiring a Lean build.  Rows pinned to an external project
    (``empirically_pinned_external``) add no claim to this repository and are
    exempt.
    """
    by_id = {row["id"]: row for row in rows}
    trust_rows, errors = trust.parse_matrix(root / MATRIX_REL)
    for error in errors:
        report.add(MATRIX_REL, error)
    corpus = "\n".join(
        path.read_text(encoding="utf-8", errors="ignore")
        for path in (root / "proofs").rglob("*.lean")
    )
    for row in trust_rows:
        if row.number not in by_id:
            continue
        if row.status_text.startswith("empirically_pinned_external"):
            continue
        for token in trust.extract_symbols(row.theorems_cell):
            if token.split(".")[-1] not in corpus:
                report.add(
                    MATRIX_REL,
                    f"row {row.number} cites symbol `{token}` which does not occur "
                    f"in proofs/**/*.lean",
                )


def check_subprocess(
    report: Report,
    root: Path,
    check: str,
    script: str,
    args: tuple[str, ...] = (),
) -> None:
    """Run one of the existing claim gates and turn a non-zero exit into a failure."""
    try:
        proc = subprocess.run(
            [sys.executable, str(root / "scripts" / "ci" / script), *args],
            cwd=str(root),
            capture_output=True,
            text=True,
            check=False,
        )
    except OSError as exc:
        report.add(check, f"could not run {script}: {exc}")
        return
    if proc.returncode != 0:
        output = (proc.stderr or proc.stdout).strip()
        lines = [line for line in output.splitlines() if line.strip()]
        head = lines[0] if lines else f"exit {proc.returncode}"
        tail = " | ".join(lines[-3:]) if len(lines) > 1 else head
        report.add(
            check,
            f"{script} failed (exit {proc.returncode}): {head} || {tail}",
        )


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo-root", default=".", help="Repository root")
    parser.add_argument("--json", action="store_true", help="Emit a JSON report.")
    args = parser.parse_args(argv)

    root = Path(args.repo_root).resolve()
    report = Report()

    rows: list[dict] = []
    matrix_text = _read(root, MATRIX_REL)
    if matrix_text is None:
        report.add(MATRIX_REL, f"missing {MATRIX_REL}")
    else:
        try:
            rows, _ = generator.parse_main_table(matrix_text)
            ids = [row["id"] for row in rows]
            if ids != list(range(1, len(rows) + 1)):
                report.add(
                    MATRIX_REL,
                    f"matrix main-table ids are not 1..N contiguous: {ids[:5]}...",
                )
        except ValueError as exc:
            report.add(MATRIX_REL, f"cannot parse the main traceability table: {exc}")

    taxonomy, taxonomy_errors = trust.load_taxonomy(root / TAXONOMY_REL)
    for error in taxonomy_errors:
        report.add(TAXONOMY_REL, error)
    taxonomy_ids = set(taxonomy)

    claims_count, claim_error = load_claim_count(root)
    if claim_error is not None:
        report.add(CLAIMS_REL, claim_error)

    if rows and taxonomy_ids:
        check_frozen_boundary(root, rows, taxonomy_ids, root / "proofs", report)

    if rows and claims_count is not None:
        check_generated_boundary(root, rows, claims_count, report)
    if rows:
        check_matrix_symbols(root, rows, report)

    check_subprocess(
        report,
        root,
        "theorem_claims_gate",
        "check_theorem_claims.py",
        ("--repo-root", str(root)),
    )
    check_subprocess(report, root, "count_pins_gate", "check_claim_counts.py")
    check_subprocess(report, root, "citation_gate", "check_claim_scope_citations.py")
    check_subprocess(
        report,
        root,
        "dp_epsilon_claims_gate",
        "check_dp_epsilon_claims.py",
        ("--repo-root", str(root)),
    )

    v1 = _read(root, V1_REL)
    check_zk_artifacts(root, v1, report)
    check_float_vectors(root, v1, report)

    if args.json:
        print(
            json.dumps(
                {
                    "ok": not report.failures,
                    "repo_root": str(root),
                    "failures": [
                        {"check": check, "message": message} for check, message in report.failures
                    ],
                },
                indent=2,
                sort_keys=True,
            )
        )
    else:
        if not report.failures:
            print(
                "claim boundary enforcement passed: frozen v1, generated boundary, "
                "theorem-claim/count/citation gates, and cited artifacts all agree"
            )
        else:
            print("claim boundary enforcement FAILED")
            for check, message in report.failures:
                print(f"  - [{check}] {message}")
    return 0 if not report.failures else 1


if __name__ == "__main__":
    raise SystemExit(main())
