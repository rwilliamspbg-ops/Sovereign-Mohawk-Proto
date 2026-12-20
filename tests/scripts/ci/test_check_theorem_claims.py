#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_theorem_claims.py.

The cross-check must pass on the clean tree and fail when a theorem_claims
status leaves the taxonomy or when status_manifest.json disagrees with the
matrix. The negative cases mutate checked-in copies and restore them in a
finally block. Run standalone:
python3 tests/scripts/ci/test_check_theorem_claims.py
"""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
CHECKER = ROOT / "scripts" / "ci" / "check_theorem_claims.py"
CLAIMS = ROOT / "proofs" / "theorem_claims.json"
MANIFEST = ROOT / "proofs" / "status_manifest.json"


def run_checker() -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, str(CHECKER), "--repo-root", str(ROOT)],
        capture_output=True,
        text=True,
        check=False,
    )


def mutate_json(path: Path, fn):
    backup = path.read_bytes()
    try:
        data = json.loads(backup.decode("utf-8"))
        fn(data)
        path.write_text(json.dumps(data, indent=2), encoding="utf-8")
        proc = run_checker()
    finally:
        path.write_bytes(backup)
    return proc


def main() -> int:
    failures: list[str] = []

    clean = run_checker()
    if clean.returncode != 0:
        failures.append(f"clean tree failed:\n{clean.stdout}\n{clean.stderr}")

    def bogus_status(data):
        data["claims"][0]["status"] = "not_a_status"

    proc = mutate_json(CLAIMS, bogus_status)
    if proc.returncode == 0:
        failures.append("bogus status unexpectedly passed")
    if "not in status_taxonomy" not in proc.stderr:
        failures.append(f"bogus status did not produce a taxonomy error:\n{proc.stderr}")

    def stale_manifest(data):
        for entry in data:
            if entry["row"] == 33:
                entry["status"] = "fully_formalized"

    proc = mutate_json(MANIFEST, stale_manifest)
    if proc.returncode == 0:
        failures.append("manifest/matrix disagreement unexpectedly passed")
    if "manifest status" not in proc.stderr:
        failures.append(f"manifest disagreement did not produce a clear error:\n{proc.stderr}")

    # Confirm the restore left the tree clean.
    restored = run_checker()
    if restored.returncode != 0:
        failures.append(f"tree failed after restore:\n{restored.stdout}\n{restored.stderr}")

    if failures:
        print("check_theorem_claims tests FAILED")
        for failure in failures:
            print(f"  - {failure}")
        return 1

    print(
        "check_theorem_claims tests passed: clean tree, bogus status, manifest disagreement, restore"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
