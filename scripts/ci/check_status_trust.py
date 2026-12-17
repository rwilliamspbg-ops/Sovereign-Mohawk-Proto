#!/usr/bin/env python3
"""Status-taxonomy and trust gate for the formal traceability matrix.

The traceability matrix is prose: a row's Status cell can be edited from
``fully_formalized`` to ``model_verified`` without any machine-checked evidence
changing.  This gate pins each numbered row to a taxonomy id, requires a
manifest entry for every row, and -- for statuses that carry a kernel-trust
obligation -- requires an axiom probe in which every cited symbol resolves with
nothing but ``propext``, ``Classical.choice`` and ``Quot.sound``.

Design notes
------------
* Rows are parsed exactly like ``scripts/ci/validate_formal_traceability.sh``:
  the row starts with ``| <number> |``, and the line is split with a maxsplit
  of 7 so the trailing Notes column keeps its pipes.  Cell 7 is
  ``"<Status> | <Notes>"``; the status is the part before the first pipe.
* Status normalization strips backticks/emphasis, cuts at the first ``;`` or at
  a space-paren, and compares the leading text to a taxonomy id.  A few matrix
  labels are prose (``Phase 4 model``); ``STATUS_ALIASES`` maps those to their
  ids.  Everything else must match an id, optionally as a prefix followed only
  by non-alphanumerics.
* The axiom probe is the JSON emitted by
  ``scripts/ci/check_native_decide_trust.py --json PATH``: an object mapping
  each cited symbol to ``{"resolved": bool, "axioms": [...], "allowlisted": bool,
  "reason": str|null}``.
* ``--allow-missing-probe`` is a local dry-run escape hatch.  It prints a loud
  warning and must never be used in CI; the default is strict, and a missing
  probe or a missing required symbol is a failure, not a pass.

Usage:
    python3 scripts/ci/check_status_trust.py
    python3 scripts/ci/check_status_trust.py --json
    python3 scripts/ci/check_status_trust.py --allow-missing-probe

Exit codes: 0 when every check passes, 1 on any violation (including a missing
probe or manifest), 2 on command-line usage errors.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from dataclasses import dataclass
from pathlib import Path
from typing import Any

FOUNDATION_AXIOMS = ("propext", "Classical.choice", "Quot.sound")
FOUNDATION_SET = frozenset(FOUNDATION_AXIOMS)

DEFAULT_MATRIX = "proofs/FORMAL_TRACEABILITY_MATRIX.md"
DEFAULT_TAXONOMY = "proofs/status_taxonomy.json"
DEFAULT_MANIFEST = "proofs/status_manifest.json"
DEFAULT_PROBE = "results/proofs/axiom_probe.json"

BACKTICK_RE = re.compile(r"`([^`]+)`")
SYMBOL_RE = re.compile(r"^[A-Za-z_][A-Za-z0-9_'.]*$")
ROW_RE = re.compile(r"^\|\s*(\d+)\s*\|")
SPACE_PAREN_RE = re.compile(r"\s\(")

# The matrix writes some statuses in prose rather than as an enum token.  These
# are the only accepted prose -> id mappings; everything else must match a real
# taxonomy id (or an id followed only by non-alphanumerics).
STATUS_ALIASES = {
    "phase 4 model": "phase_model",
    "phase 3b model": "phase_model",
    "phase 3b": "phase_model",
    "phase 4": "phase_model",
    # The matrix writes the external-pin label with an extra "i"; the taxonomy
    # id required by the status contract is the shorter form.
    "empirically_pinned_external": "empirical_pinned_external",
}


@dataclass
class Row:
    number: int
    line: int
    claim: str
    source: str
    module: str
    theorems_cell: str
    runtime: str
    status_text: str
    notes: str
    symbols: list[str]


def extract_symbols(theorem_cell: str) -> list[str]:
    """Backticked, non-path symbols from the matrix's theorem column."""
    symbols: list[str] = []
    seen: set[str] = set()
    for token in BACKTICK_RE.findall(theorem_cell):
        token = token.strip()
        if not token or "/" in token:
            continue
        if not SYMBOL_RE.match(token):
            continue
        if token in seen:
            continue
        seen.add(token)
        symbols.append(token)
    return symbols


def parse_matrix(path: Path) -> tuple[list[Row], list[str]]:
    """Parse numbered mapping rows; returns rows and structural errors."""
    rows: list[Row] = []
    errors: list[str] = []
    try:
        text = path.read_text(encoding="utf-8")
    except OSError as exc:
        return [], [f"cannot read matrix {path}: {exc}"]

    seen_numbers: set[int] = set()
    for lineno, line in enumerate(text.splitlines(), 1):
        match = ROW_RE.match(line)
        if not match:
            continue
        cells = line.split("|", 7)
        if len(cells) != 8:
            errors.append(
                f"line {lineno}: expected 8 pipe-separated cells (maxsplit 7), "
                f"found {len(cells)}"
            )
            continue
        try:
            number = int(cells[1].strip())
        except ValueError:
            errors.append(f"line {lineno}: row number is not an integer: {cells[1]!r}")
            continue
        if number in seen_numbers:
            errors.append(f"line {lineno}: duplicate matrix row number {number}")
            continue
        seen_numbers.add(number)

        status_blob = cells[7]
        status_text, _, notes = status_blob.partition("|")
        rows.append(
            Row(
                number=number,
                line=lineno,
                claim=cells[2].strip(),
                source=cells[3].strip(),
                module=cells[4].strip().strip("`"),
                theorems_cell=cells[5].strip(),
                runtime=cells[6].strip(),
                status_text=status_text.strip(),
                notes=notes.strip(),
                symbols=extract_symbols(cells[5]),
            )
        )
    return rows, errors


def status_id_from_cell(status_text: str, taxonomy_ids: set[str]) -> str | None:
    """Normalize a matrix Status cell to a taxonomy id, or return None.

    Strips backticks/emphasis, takes the text before the first ``;`` or before
    a space-paren, then compares the leading text to an id.  A id may appear as
    a prefix before a non-alphanumeric suffix (for example a version tag).
    """
    head = status_text.strip().replace("`", "").replace("*", "")
    head = head.split(";", 1)[0]
    head = SPACE_PAREN_RE.split(head, maxsplit=1)[0].strip()
    if not head:
        return None

    candidates = [head]
    first = head.split()[0] if head.split() else ""
    if first and first != head:
        candidates.append(first)

    for candidate in candidates:
        lowered = candidate.lower()
        compact = re.sub(r"\s+", " ", lowered).strip()
        if compact in taxonomy_ids:
            return compact
        alias = STATUS_ALIASES.get(compact)
        if alias in taxonomy_ids:
            return alias
        for status_id in taxonomy_ids:
            if lowered.startswith(status_id):
                rest = lowered[len(status_id):]
                if rest and not any(ch.isalnum() for ch in rest):
                    return status_id
    return None


def load_taxonomy(path: Path) -> tuple[dict[str, dict], list[str]]:
    """Load and validate the taxonomy; returns id -> entry and errors."""
    errors: list[str] = []
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except OSError as exc:
        return {}, [f"cannot read taxonomy {path}: {exc}"]
    except json.JSONDecodeError as exc:
        return {}, [f"taxonomy {path} is not valid JSON: {exc}"]

    if isinstance(data, list):
        entries: list[Any] = data
    elif isinstance(data, dict):
        values = list(data.values())
        if values and all(isinstance(v, dict) and "id" in v for v in values):
            entries = values
        else:
            entries = []
            for key, value in data.items():
                if isinstance(value, dict):
                    entries.append({"id": key, **value})
                else:
                    entries.append({"id": key})
    else:
        return {}, [f"taxonomy {path} must be a JSON array or object"]

    taxonomy: dict[str, dict] = {}
    for index, entry in enumerate(entries):
        if not isinstance(entry, dict):
            errors.append(f"taxonomy entry {index} is not an object")
            continue
        status_id = entry.get("id")
        if not isinstance(status_id, str) or not status_id.strip():
            errors.append(f"taxonomy entry {index} has no string 'id'")
            continue
        tier = entry.get("tier")
        if not isinstance(tier, int) or isinstance(tier, bool) or not 1 <= tier <= 5:
            errors.append(f"taxonomy {status_id}: 'tier' must be an integer 1..5")
            continue
        requires = entry.get("requires_axiom_probe")
        if not isinstance(requires, bool):
            errors.append(f"taxonomy {status_id}: 'requires_axiom_probe' must be a boolean")
            continue
        description = entry.get("description")
        if not isinstance(description, str) or not description.strip():
            errors.append(f"taxonomy {status_id}: 'description' must be a non-empty string")
            continue
        if status_id in taxonomy:
            errors.append(f"taxonomy: duplicate id {status_id!r}")
            continue
        taxonomy[status_id] = {
            "id": status_id,
            "tier": tier,
            "requires_axiom_probe": requires,
            "description": description,
        }
    return taxonomy, errors


def load_manifest(path: Path) -> tuple[dict[int, dict], list[str]]:
    """Load the row manifest; accepts an array or an object with a 'rows' array."""
    errors: list[str] = []
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except OSError as exc:
        return {}, [f"cannot read manifest {path}: {exc}"]
    except json.JSONDecodeError as exc:
        return {}, [f"manifest {path} is not valid JSON: {exc}"]

    if isinstance(data, list):
        raw_entries: list[Any] = data
    elif isinstance(data, dict):
        if isinstance(data.get("rows"), list):
            raw_entries = data["rows"]
        elif data and all(isinstance(k, str) and k.isdigit() for k in data):
            raw_entries = []
            for key, value in data.items():
                if not isinstance(value, dict):
                    errors.append(f"manifest entry {key} is not an object")
                    continue
                item = dict(value)
                item.setdefault("row", int(key))
                raw_entries.append(item)
        else:
            return {}, [f"manifest {path} must be a JSON array or an object with a 'rows' array"]
    else:
        return {}, [f"manifest {path} must be a JSON array or object"]

    manifest: dict[int, dict] = {}
    for index, entry in enumerate(raw_entries):
        if not isinstance(entry, dict):
            errors.append(f"manifest entry {index} is not an object")
            continue
        row = entry.get("row")
        if not isinstance(row, int) or isinstance(row, bool):
            errors.append(f"manifest entry {index}: 'row' must be an integer")
            continue
        status = entry.get("status")
        if status is not None and not isinstance(status, str):
            errors.append(f"manifest row {row}: 'status' must be a string or null")
            continue
        basis = entry.get("basis")
        if not isinstance(basis, str) or not basis.strip():
            errors.append(f"manifest row {row}: 'basis' must be a non-empty string")
            continue
        if row in manifest:
            errors.append(f"manifest: duplicate entry for row {row}")
            continue
        manifest[row] = {"row": row, "status": status, "basis": basis}
    return manifest, errors


def load_probe(path: Path) -> tuple[dict[str, dict] | None, list[str]]:
    """Load the axiom-probe JSON; returns None when the file is missing/invalid."""
    try:
        text = path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return None, [f"axiom probe not found at {path}; run "
                      f"`python3 scripts/ci/check_native_decide_trust.py --json {path}` "
                      f"to generate it"]
    except OSError as exc:
        return None, [f"cannot read axiom probe {path}: {exc}"]
    try:
        data = json.loads(text)
    except json.JSONDecodeError as exc:
        return None, [f"axiom probe {path} is not valid JSON: {exc}"]

    if not isinstance(data, dict):
        return None, [f"axiom probe {path} must be a JSON object mapping symbols to results"]

    probe: dict[str, dict] = {}
    for symbol, entry in data.items():
        if not isinstance(entry, dict):
            probe[symbol] = {
                "resolved": False,
                "axioms": [],
                "allowlisted": False,
                "reason": "probe entry is not an object",
            }
            continue
        resolved = entry.get("resolved")
        axioms = entry.get("axioms")
        if not isinstance(resolved, bool):
            resolved = False
        if isinstance(axioms, str):
            axioms = [part.strip().strip("'") for part in axioms.split() if part.strip()]
        elif not isinstance(axioms, list):
            axioms = []
        probe[symbol] = {
            "resolved": resolved,
            "axioms": [str(axiom) for axiom in axioms],
            "allowlisted": bool(entry.get("allowlisted", False)),
            "reason": entry.get("reason"),
        }
    return probe, []


def empty_row_result(row: Row, status: str | None, tier: int | None,
                    probe: str, errors: list[str]) -> dict:
    return {
        "row": row.number,
        "status": status,
        "tier": tier,
        "probe": probe,
        "symbols": len(row.symbols),
        "errors": errors,
    }


def check(matrix_path: Path, taxonomy_path: Path, manifest_path: Path,
          probe_path: Path, allow_missing_probe: bool) -> dict:
    failures: list[str] = []
    rows, matrix_errors = parse_matrix(matrix_path)
    failures.extend(matrix_errors)

    taxonomy, taxonomy_errors = load_taxonomy(taxonomy_path)
    failures.extend(taxonomy_errors)

    manifest, manifest_errors = load_manifest(manifest_path)
    failures.extend(manifest_errors)
    malformed_rows: set[int] = set()
    for error in manifest_errors:
        match = re.match(r"manifest row (\d+):", error)
        if match:
            malformed_rows.add(int(match.group(1)))

    probe_missing_file = not probe_path.exists()
    probe: dict[str, dict] | None = None
    if probe_missing_file:
        if allow_missing_probe:
            print(
                f"WARNING: --allow-missing-probe was passed and the axiom probe is "
                f"missing at {probe_path}. This is a LOCAL DRY-RUN ESCAPE HATCH "
                f"ONLY; CI must run without it and with a real, complete probe.",
                file=sys.stderr,
            )
        else:
            failures.append(
                f"axiom probe not found at {probe_path}; run "
                f"`python3 scripts/ci/check_native_decide_trust.py --json {probe_path}` "
                f"to generate it (or pass --allow-missing-probe for a local dry run)"
            )
    else:
        probe, probe_errors = load_probe(probe_path)
        failures.extend(probe_errors)

    matrix_numbers = {row.number for row in rows}
    for extra in sorted(set(manifest) - matrix_numbers):
        failures.append(f"manifest row {extra} is not a numbered row in {matrix_path.name}")
    for missing in sorted(matrix_numbers - set(manifest) - malformed_rows):
        failures.append(
            f"row {missing}: no manifest entry (the manifest must cover every numbered row)"
        )

    tier_counts = {1: 0, 2: 0, 3: 0, 4: 0, 5: 0}
    unreviewed = 0
    probe_required_total = 0
    probe_ok_total = 0
    probe_fail_total = 0
    probe_skip_total = 0
    row_results: list[dict] = []

    for row in rows:
        entry = manifest.get(row.number)
        if entry is None:
            if row.number in malformed_rows:
                # The load error above already names the malformed entry.
                row_results.append(empty_row_result(row, None, None, "fail", []))
                continue
            message = (
                f"row {row.number}: no manifest entry "
                f"(the manifest must cover every numbered row)"
            )
            failures.append(message)
            row_results.append(empty_row_result(row, None, None, "fail", [message]))
            continue

        status = entry["status"]
        if status is None:
            message = (f"row {row.number}: manifest status is null — requires human review "
                       f"(basis: {entry['basis']})")
            failures.append(message)
            unreviewed += 1
            row_results.append(empty_row_result(row, None, None, "fail", [message]))
            continue

        if status not in taxonomy:
            message = f"row {row.number}: manifest status {status!r} is not in the taxonomy"
            failures.append(message)
            unreviewed += 1
            row_results.append(empty_row_result(row, status, None, "fail", [message]))
            continue

        cell_id = status_id_from_cell(row.status_text, set(taxonomy))
        if cell_id != status:
            failures.append(
                f"row {row.number}: matrix Status cell {row.status_text[:160]!r} does not "
                f"contain manifest status {status!r} (normalized matrix label: {cell_id!r})"
            )

        tier = taxonomy[status]["tier"]
        tier_counts[tier] += 1
        row_errors: list[str] = []

        if not row.symbols and taxonomy[status]["requires_axiom_probe"]:
            row_errors.append(
                f"row {row.number}: status {status!r} requires an axiom probe but the row's "
                f"theorem cell has no symbols"
            )

        if taxonomy[status]["requires_axiom_probe"]:
            probe_required_total += 1
            if probe is None:
                if allow_missing_probe and probe_missing_file:
                    row_probe = "skipped"
                    probe_skip_total += 1
                else:
                    row_probe = "fail"
                    probe_fail_total += 1
            else:
                ok = True
                for symbol in row.symbols:
                    symbol_entry = probe.get(symbol)
                    if symbol_entry is None:
                        row_errors.append(
                            f"row {row.number}: symbol {symbol!r} is absent from the axiom "
                            f"probe; run `python3 scripts/ci/check_native_decide_trust.py "
                            f"--json {probe_path}` to generate it"
                        )
                        ok = False
                        continue
                    if not symbol_entry["resolved"]:
                        row_errors.append(
                            f"row {row.number}: symbol {symbol!r} did not resolve in the axiom "
                            f"probe (reason: {symbol_entry['reason']})"
                        )
                        ok = False
                        continue
                    extras = sorted(set(symbol_entry["axioms"]) - FOUNDATION_SET)
                    if extras:
                        row_errors.append(
                            f"row {row.number}: symbol {symbol!r} depends on non-foundation "
                            f"axioms {extras}; only {sorted(FOUNDATION_SET)} are allowed"
                        )
                        ok = False
                if ok:
                    row_probe = "ok"
                    probe_ok_total += 1
                else:
                    row_probe = "fail"
                    probe_fail_total += 1
        else:
            row_probe = "n/a"

        failures.extend(row_errors)
        row_results.append(
            {
                "row": row.number,
                "status": status,
                "tier": tier,
                "probe": row_probe,
                "symbols": len(row.symbols),
                "errors": row_errors,
            }
        )

    summary = {
        "total_rows": len(rows),
        "by_tier": {str(tier): tier_counts[tier] for tier in (5, 4, 3, 2, 1)},
        "unreviewed_or_invalid": unreviewed,
        "probe_required": probe_required_total,
        "probe_ok": probe_ok_total,
        "probe_failed": probe_fail_total,
        "probe_skipped": probe_skip_total,
    }
    return {
        "ok": not failures,
        "matrix": str(matrix_path),
        "taxonomy": str(taxonomy_path),
        "manifest": str(manifest_path),
        "axiom_probe": str(probe_path),
        "rows": row_results,
        "summary": summary,
        "failures": failures,
    }


def render_human(report: dict) -> None:
    print(f"Status/trust check: {report['matrix']}")
    print(f"{'row':>4}  {'status':<40} {'tier':>4}  {'probe':<8}  {'symbols':>7}")
    print("-" * 70)
    for row in report["rows"]:
        status = row["status"] if row["status"] is not None else "-"
        tier = str(row["tier"]) if row["tier"] is not None else "-"
        print(
            f"{row['row']:>4}  {status:<40} {tier:>4}  {row['probe']:<8}  {row['symbols']:>7}"
        )

    summary = report["summary"]
    print()
    print("Summary by tier:")
    for tier in (5, 4, 3, 2, 1):
        print(f"  tier {tier}: {summary['by_tier'][str(tier)]}")
    print(f"  unreviewed/invalid status: {summary['unreviewed_or_invalid']}")
    print(
        f"  total rows: {summary['total_rows']} | probe required: "
        f"{summary['probe_required']} | ok: {summary['probe_ok']} | "
        f"fail: {summary['probe_failed']} | skipped: {summary['probe_skipped']}"
    )

    failures = report["failures"]
    if failures:
        print()
        print(f"Status/trust check FAILED ({len(failures)} problem(s)):")
        for failure in failures:
            print(f"  - {failure}")
    else:
        print(
            "\nStatus/trust check passed: every manifest status is a known taxonomy id, "
            "every matrix Status cell agrees, and every axiom-probe-required symbol "
            "resolves with foundation-only axioms."
        )


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Status taxonomy and kernel-trust gate for the formal traceability matrix."
    )
    parser.add_argument("--matrix", default=DEFAULT_MATRIX,
                    help=f"matrix path (default: {DEFAULT_MATRIX})")
    parser.add_argument("--taxonomy", default=DEFAULT_TAXONOMY,
                    help=f"taxonomy path (default: {DEFAULT_TAXONOMY})")
    parser.add_argument("--manifest", default=DEFAULT_MANIFEST,
                    help=f"manifest path (default: {DEFAULT_MANIFEST})")
    parser.add_argument(
        "--axiom-probe",
        default=DEFAULT_PROBE,
        help=f"axiom probe JSON path (default: {DEFAULT_PROBE})",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        help="emit a JSON report on stdout instead of the per-row table",
    )
    parser.add_argument(
        "--allow-missing-probe",
        action="store_true",
        help="LOCAL DRY RUN ONLY: allow a missing axiom probe with a loud warning; never use in CI",
    )
    args = parser.parse_args(argv)

    report = check(
        Path(args.matrix),
        Path(args.taxonomy),
        Path(args.manifest),
        Path(args.axiom_probe),
        args.allow_missing_probe,
    )
    if args.json:
        print(json.dumps(report, indent=2))
    else:
        render_human(report)
    return 0 if report["ok"] else 1


if __name__ == "__main__":
    sys.exit(main())