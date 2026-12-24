#!/usr/bin/env python3
"""Regression tests for the status-taxonomy and kernel-trust gate.

The fixtures copy the real ``proofs/FORMAL_TRACEABILITY_MATRIX.md`` (all 54
numbered rows) into a temp directory and rewrite the manifest and axiom probe
there, so the real row numbering and the real Status-cell formatting are
exercised while the evidence is synthetic.

Cases:
  (a) clean fixture -> exit 0
  (b) manifest status not in the taxonomy -> exit 1
  (c) matrix Status cell disagrees with the manifest -> exit 1
  (d) top-tier row whose symbol probe carries sorryAx -> exit 1
  (e) missing probe file in strict mode -> exit 1
  (f) manifest missing a numbered row -> exit 1
  (g) --allow-missing-probe warns and exits 0 only when everything else is clean
  (h) probe file exists but omits a required symbol -> exit 1 (no silent pass)
"""

from __future__ import annotations

import json
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_status_trust.py"
TAXONOMY = REPO_ROOT / "proofs" / "status_taxonomy.json"
MATRIX = REPO_ROOT / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"

FOUNDATION = ["propext", "Classical.choice", "Quot.sound"]

# The three matrix rows that carried prose Status cells in the original
# revision.  The current matrix prefixes them with taxonomy ids; the fixture
# uses the real id when present and normalizes the cell to FIXTURE_DEFAULTS
# only for the older prose form.
FIXTURE_DEFAULTS = {
    30: "model_verified",  # expectation-shaped rational model, arithmetic step derived
    34: "gaussian_rdp_derived",  # alpha*Delta^2/(2 sigma^2) derived, no residual hypothesis
    45: "group_law_partially_formalized",  # machine-checked terms, some laws conditional
}


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def run_checker(*args: object) -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, str(CHECKER), *[str(arg) for arg in args]],
        capture_output=True,
        text=True,
    )


def load_module():
    import importlib.util

    spec = importlib.util.spec_from_file_location("check_status_trust_under_test", CHECKER)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {CHECKER}")
    module = importlib.util.module_from_spec(spec)
    # Register before exec: dataclasses resolves annotations via sys.modules.
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def build_fixture(root: Path, verbose: bool = True) -> dict[str, Path]:
    """Copy the real matrix and build a clean manifest/probe for all rows."""
    root.mkdir(parents=True, exist_ok=True)
    matrix = root / "matrix.md"
    taxonomy = root / "taxonomy.json"
    manifest_path = root / "manifest.json"
    probe_path = root / "probe.json"

    shutil.copyfile(MATRIX, matrix)
    shutil.copyfile(TAXONOMY, taxonomy)

    module = load_module()
    tax, taxonomy_errors = module.load_taxonomy(taxonomy)

    # Normalize only rows whose Status cell has no taxonomy id.  The current
    # matrix carries explicit ids for 30/34/45; older revisions had prose.
    # All 54 row numbers remain.
    lines = matrix.read_text(encoding="utf-8").splitlines(keepends=True)
    for index, line in enumerate(lines):
        match = re.match(r"^\|\s*(\d+)\s*\|", line)
        if not match:
            continue
        number = int(match.group(1))
        if number not in FIXTURE_DEFAULTS:
            continue
        cells = line.split("|", 7)
        if len(cells) != 8:
            continue
        status_text = cells[7].partition("|")[0]
        if module.status_id_from_cell(status_text, set(tax)) is not None:
            continue
        _, _, notes = cells[7].partition("|")
        cells[7] = f" {FIXTURE_DEFAULTS[number]} (fixture: prose status normalized) |{notes}"
        lines[index] = "|".join(cells)
    matrix.write_text("".join(lines), encoding="utf-8")

    rows, parse_errors = module.parse_matrix(matrix)
    if verbose:
        check(
            not parse_errors,
            f"fixture matrix parses without structural errors ({len(rows)} rows)",
        )
        check(not taxonomy_errors, "fixture taxonomy loads cleanly")
        check(len(tax) >= 19, f"fixture taxonomy exposes {len(tax)} statuses")

    entries = []
    for row in rows:
        status = module.status_id_from_cell(row.status_text, set(tax))
        if status is None:
            raise SystemExit(f"FAIL: row {row.number} maps to no taxonomy id in the clean fixture")
        entries.append(
            {
                "row": row.number,
                "status": status,
                "basis": (
                    f"test fixture: matrix row {row.number} Status cell begins "
                    f"{row.status_text[:120]!r}"
                ),
            }
        )

    manifest_path.write_text(json.dumps(entries, indent=2) + "\n", encoding="utf-8")

    probe: dict[str, dict] = {}
    for row in rows:
        status = next(entry["status"] for entry in entries if entry["row"] == row.number)
        for symbol in row.symbols:
            probe[symbol] = {
                "resolved": True,
                "axioms": list(FOUNDATION),
                "allowlisted": False,
                "reason": None,
            }
    probe_path.write_text(json.dumps(probe, indent=2) + "\n", encoding="utf-8")

    return {
        "matrix": matrix,
        "taxonomy": taxonomy,
        "manifest": manifest_path,
        "probe": probe_path,
    }


def write_json(path: Path, payload: object) -> None:
    path.write_text(json.dumps(payload, indent=2) + "\n", encoding="utf-8")


def read_json(path: Path) -> dict:
    return json.loads(path.read_text(encoding="utf-8"))


def manifest_entries(path: Path) -> list[dict]:
    payload = read_json(path)
    if not isinstance(payload, list):
        raise SystemExit(f"FAIL: {path} is not a JSON array")
    return payload


def test_clean_fixture(fx: dict[str, Path]) -> None:
    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 0, f"(a) clean fixture exits 0 (got {result.returncode})")
    check("passed" in result.stdout, "(a) clean fixture prints a pass summary")
    check("total rows: 54" in result.stdout, "(a) clean fixture exercises all 54 real rows")
    check("probe required:" in result.stdout, "(a) clean fixture reports the probe-required count")


def test_manifest_status_not_in_taxonomy(fx: dict[str, Path]) -> None:
    entries = manifest_entries(fx["manifest"])
    for entry in entries:
        if entry["row"] == 3:
            entry["status"] = "bogus_status"
    write_json(fx["manifest"], entries)

    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(b) manifest status not in taxonomy exits 1")
    check("bogus_status" in result.stdout, "(b) failure names the invalid manifest status")
    check(
        "not in the taxonomy" in result.stdout,
        "(b) failure says the status is not in the taxonomy",
    )


def test_matrix_disagrees_with_manifest(fx: dict[str, Path]) -> None:
    entries = manifest_entries(fx["manifest"])
    for entry in entries:
        if entry["row"] == 3:
            entry["status"] = "model_verified"  # matrix row 3 says fully_formalized
    write_json(fx["manifest"], entries)

    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(c) matrix/manifest disagreement exits 1")
    check("row 3" in result.stdout, "(c) failure names row 3")
    check(
        "fully_formalized" in result.stdout and "model_verified" in result.stdout,
        "(c) failure shows both the matrix and manifest statuses",
    )


def test_sorry_ax_on_top_tier_row(fx: dict[str, Path]) -> None:
    module = load_module()
    rows, _ = module.parse_matrix(fx["matrix"])
    tax, _ = module.load_taxonomy(fx["taxonomy"])
    row = next(r for r in rows if r.number == 3)
    status = next(e["status"] for e in manifest_entries(fx["manifest"]) if e["row"] == 3)
    check(tax[status]["requires_axiom_probe"], "(d) row 3 is a probe-required top-tier row")
    target = row.symbols[0]

    probe = read_json(fx["probe"])
    check(target in probe, f"(d) fixture probe contains target symbol {target!r}")
    probe[target]["axioms"] = ["sorryAx"]
    write_json(fx["probe"], probe)

    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(d) sorryAx on a top-tier symbol exits 1")
    check(target in result.stdout, "(d) failure names the offending symbol")
    check("sorryAx" in result.stdout, "(d) failure names the non-foundation axiom")


def test_missing_probe_strict(fx: dict[str, Path]) -> None:
    fx["probe"].unlink()
    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(e) missing probe in strict mode exits 1")
    check("axiom probe not found" in result.stdout, "(e) failure says the probe is missing")
    check(
        "check_native_decide_trust.py --json" in result.stdout,
        "(e) failure tells the operator how to generate the probe",
    )


def test_missing_manifest_row(fx: dict[str, Path]) -> None:
    entries = [entry for entry in manifest_entries(fx["manifest"]) if entry["row"] != 4]
    write_json(fx["manifest"], entries)
    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(f) missing manifest row exits 1")
    check("row 4" in result.stdout, "(f) failure names the missing row 4")
    check("no manifest entry" in result.stdout, "(f) failure says the manifest entry is absent")


def test_allow_missing_probe(fx: dict[str, Path]) -> None:
    fx["probe"].unlink()
    result = run_checker(
        "--allow-missing-probe",
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 0, "(g) --allow-missing-probe exits 0 on an otherwise clean fixture")
    check("WARNING" in result.stderr, "(g) prints a loud warning on stderr")
    check("--allow-missing-probe" in result.stderr, "(g) warning names the escape hatch")

    # The escape hatch must not paper over a different violation.
    entries = manifest_entries(fx["manifest"])
    for entry in entries:
        if entry["row"] == 3:
            entry["status"] = "model_verified"  # matrix row 3 says fully_formalized
    write_json(fx["manifest"], entries)
    dirty = run_checker(
        "--allow-missing-probe",
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(dirty.returncode == 1, "(g2) --allow-missing-probe still exits 1 on a dirty manifest")
    check(
        "does not contain manifest status" in dirty.stdout,
        "(g2) the reported failure is the status disagreement, not the missing probe",
    )


def test_missing_symbol_in_existing_probe(fx: dict[str, Path]) -> None:
    probe = read_json(fx["probe"])
    row = next(r for r in load_module().parse_matrix(fx["matrix"])[0] if r.number == 3)
    target = row.symbols[0]
    del probe[target]
    write_json(fx["probe"], probe)

    result = run_checker(
        "--matrix",
        fx["matrix"],
        "--taxonomy",
        fx["taxonomy"],
        "--manifest",
        fx["manifest"],
        "--axiom-probe",
        fx["probe"],
    )
    check(result.returncode == 1, "(h) missing required symbol in an existing probe exits 1")
    check(target in result.stdout, "(h) failure names the absent symbol")
    check(
        "absent from the axiom probe" in result.stdout,
        "(h) failure says the symbol is absent from the probe",
    )


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="status-trust-test-") as tmp:
        root = Path(tmp)
        print("(a) clean fixture")
        test_clean_fixture(build_fixture(root / "clean"))

        print("(b) manifest status not in taxonomy")
        test_manifest_status_not_in_taxonomy(build_fixture(root / "b", verbose=False))

        print("(c) matrix prose status disagrees with manifest")
        test_matrix_disagrees_with_manifest(build_fixture(root / "c", verbose=False))

        print("(d) top-tier row symbol probe shows sorryAx")
        test_sorry_ax_on_top_tier_row(build_fixture(root / "d", verbose=False))

        print("(e) missing probe file, strict mode")
        test_missing_probe_strict(build_fixture(root / "e", verbose=False))

        print("(f) missing manifest row")
        test_missing_manifest_row(build_fixture(root / "f", verbose=False))

        print("(g) --allow-missing-probe on an otherwise clean fixture")
        test_allow_missing_probe(build_fixture(root / "g", verbose=False))

        print("(h) probe exists but omits a required symbol")
        test_missing_symbol_in_existing_probe(build_fixture(root / "h", verbose=False))

    print("\nAll status-trust regression tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
