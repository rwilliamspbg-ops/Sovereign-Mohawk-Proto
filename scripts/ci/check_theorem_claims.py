#!/usr/bin/env python3
"""Reconcile theorem_claims.json and status_manifest.json with the matrix.

The matrix is the authority for per-row status. This gate checks the two
machine-readable sidecars against it and against each other:

* ``proofs/status_manifest.json`` has exactly one entry per numbered matrix row
  (the repository's 52-row matrix), and every manifest status equals the
  matrix row's normalized taxonomy status.
* ``proofs/theorem_claims.json`` has the expected 7 top-level claim records,
  every status is a ``status_taxonomy.json`` id, non-``fully_formalized``
  records carry ``blocking_gaps``, every cited Lean module exists, and every
  runtime target pattern still resolves in its Go file.

The second half is the cross-check that was missing: ``theorem_claims.json``
previously used its own allowlist (including superseded labels) that shared no
code with the taxonomy, so a status could drift without failing anything.
Run from the repository root. Stdlib-only.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_status_trust as st  # noqa: E402  (same-directory CI helper)

EXPECTED_CLAIMS = 7
EXPECTED_ROWS = 52


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo-root", default=".", help="Repository root")
    args = parser.parse_args()

    root = Path(args.repo_root).resolve()
    failures: list[str] = []

    taxonomy, taxonomy_errors = st.load_taxonomy(root / "proofs" / "status_taxonomy.json")
    failures.extend(taxonomy_errors)
    manifest, manifest_errors = st.load_manifest(root / "proofs" / "status_manifest.json")
    failures.extend(manifest_errors)
    rows, matrix_errors = st.parse_matrix(root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md")
    failures.extend(matrix_errors)

    if len(rows) != EXPECTED_ROWS:
        failures.append(f"matrix has {len(rows)} rows, expected {EXPECTED_ROWS}")
    if len(manifest) != EXPECTED_ROWS:
        failures.append(
            f"status_manifest.json has {len(manifest)} entries, expected {EXPECTED_ROWS}"
        )

    matrix_numbers = {row.number for row in rows}
    if set(manifest) != matrix_numbers:
        missing = sorted(matrix_numbers - set(manifest))
        extra = sorted(set(manifest) - matrix_numbers)
        if missing:
            failures.append(f"status_manifest.json missing rows: {missing}")
        if extra:
            failures.append(f"status_manifest.json has non-matrix rows: {extra}")

    # Manifest status must equal the matrix row's normalized taxonomy status.
    for row in rows:
        entry = manifest.get(row.number)
        if entry is None:
            continue
        cell_id = st.status_id_from_cell(row.status_text, set(taxonomy))
        if entry["status"] != cell_id:
            failures.append(
                f"row {row.number}: manifest status {entry['status']!r} != "
                f"matrix status {cell_id!r}"
            )

    # theorem_claims.json: schema, record count, unique ids, taxonomy statuses.
    claims_path = root / "proofs" / "theorem_claims.json"
    try:
        claims = json.loads(claims_path.read_text(encoding="utf-8"))
    except (OSError, json.JSONDecodeError) as exc:
        print(
            f"theorem claims reconciliation failed: cannot read {claims_path}: {exc}",
            file=sys.stderr,
        )
        return 1

    if claims.get("schema_version") != "theorem_claims.v1":
        failures.append(
            f"theorem_claims.json: unexpected schema_version {claims.get('schema_version')!r}"
        )
    records = claims.get("claims", [])
    if len(records) != EXPECTED_CLAIMS:
        failures.append(
            f"theorem_claims.json has {len(records)} records, expected {EXPECTED_CLAIMS}"
        )

    seen_ids: set[str] = set()
    for record in records:
        claim_id = record.get("id", "<missing-id>")
        if claim_id in seen_ids:
            failures.append(f"theorem_claims.json: duplicate claim id `{claim_id}`")
        seen_ids.add(claim_id)

        status = record.get("status")
        if status not in taxonomy:
            failures.append(
                f"theorem_claims.json: claim `{claim_id}` status {status!r} is not in status_taxonomy.json"
            )
        if status != "fully_formalized" and not record.get("blocking_gaps"):
            failures.append(
                f"theorem_claims.json: claim `{claim_id}` is `{status}` but has no blocking_gaps"
            )
        if not record.get("lean_modules"):
            failures.append(f"theorem_claims.json: claim `{claim_id}` has no lean_modules")
            continue
        for module in record["lean_modules"]:
            if not (root / module).exists():
                failures.append(
                    f"theorem_claims.json: claim `{claim_id}` missing Lean module {module}"
                )

        for target in record.get("runtime_targets", []):
            rel_path = target.get("path", "")
            abs_path = root / rel_path
            if not abs_path.exists():
                failures.append(
                    f"theorem_claims.json: claim `{claim_id}` missing runtime target {rel_path}"
                )
                continue
            text = abs_path.read_text(encoding="utf-8")
            for pattern in target.get("patterns", []):
                if re.search(pattern, text, flags=re.MULTILINE) is None:
                    failures.append(
                        f"theorem_claims.json: claim `{claim_id}` pattern not found in {rel_path}: {pattern}"
                    )

    if failures:
        print("theorem claims reconciliation FAILED", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
        return 1

    print(
        "theorem claims reconciliation passed: "
        f"{len(rows)} matrix rows, {len(manifest)} manifest entries, "
        f"{len(records)} claim records; all statuses in status_taxonomy.json"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
