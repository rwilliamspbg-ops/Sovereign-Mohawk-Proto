#!/usr/bin/env python3
"""Verify a curated audit bundle: required files and SHA-256 manifest.

The bundle produced by `make audit-bundle` is a curated review sample, not a
standalone build. This check enforces that every expected file is present and
that the manifest matches the bytes on disk, so a truncated or edited bundle
cannot be mistaken for the reviewed artifact.
"""

from __future__ import annotations

import argparse
import hashlib
import sys
from pathlib import Path

REQUIRED_FILES = [
    "README.md",
    "docs/EXTERNAL_AUDIT_SCOPE.md",
    "docs/FORMAL_TRACEABILITY_MATRIX.md",
    "lean/DiscreteLogReduction.lean",
    "lean/Theorem1BFT.lean",
    "lean/Theorem5Cryptography.lean",
    "lean/MultiKrum.lean",
    "lean/RDPAccountant.lean",
    "lean/Ledger.lean",
    "lean/ZKCircuit.lean",
    "go/multikrum.go",
    "go/rdp_accountant.go",
    "go/ledger.go",
    "go/zksnark_verifier.go",
    "go/simulator.go",
    "go/statcheck.go",
    "go/adversary.go",
    "go/committee.go",
    "scripts/check_refinement.py",
    "scripts/ci/check_refinement_coverage.py",
    "scripts/ci/check_claim_scope_citations.py",
    "scripts/ci/check_claim_transition_log.py",
    "scripts/ci/lint_formal_proof_claims.py",
    "scripts/ci/verify_audit_bundle.py",
    "tests/scripts/ci/test_check_refinement_manifest.py",
]


def sha256(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()


def parse_manifest(path: Path) -> dict[str, str]:
    entries: dict[str, str] = {}
    for line_no, line in enumerate(path.read_text(encoding="utf-8").splitlines(), 1):
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        parts = line.split(None, 1)
        if len(parts) != 2:
            raise ValueError(f"{path}:{line_no}: expected '<sha256>  <path>'")
        digest, rel = parts
        entries[rel.lstrip("*").lstrip("./")] = digest.lower()
    return entries


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--bundle",
        type=Path,
        default=Path("/tmp/audit-bundle"),
        help="Bundle directory to verify (default: /tmp/audit-bundle)",
    )
    args = parser.parse_args()

    bundle = args.bundle
    if not bundle.is_dir():
        print(f"audit bundle verification failed: missing directory {bundle}", file=sys.stderr)
        return 1

    missing = [rel for rel in REQUIRED_FILES if not (bundle / rel).is_file()]
    if missing:
        print("audit bundle verification failed: missing required files", file=sys.stderr)
        for rel in missing:
            print(f"  - {rel}", file=sys.stderr)
        return 1

    manifest = bundle / "BUNDLE_MANIFEST.sha256"
    if not manifest.is_file():
        print("audit bundle verification failed: missing BUNDLE_MANIFEST.sha256", file=sys.stderr)
        return 1

    try:
        entries = parse_manifest(manifest)
    except ValueError as exc:
        print(f"audit bundle verification failed: {exc}", file=sys.stderr)
        return 1

    uncovered = [rel for rel in REQUIRED_FILES if rel not in entries]
    if uncovered:
        print("audit bundle verification failed: required files not in manifest", file=sys.stderr)
        for rel in uncovered:
            print(f"  - {rel}", file=sys.stderr)
        return 1

    mismatches: list[str] = []
    for rel, expected in entries.items():
        path = bundle / rel
        if not path.is_file():
            mismatches.append(f"{rel}: missing from bundle")
            continue
        actual = sha256(path)
        if actual != expected:
            mismatches.append(f"{rel}: sha256 mismatch")

    if mismatches:
        print("audit bundle verification failed: manifest mismatch", file=sys.stderr)
        for mismatch in mismatches:
            print(f"  - {mismatch}", file=sys.stderr)
        return 1

    print(
        "audit bundle verification passed: "
        f"{len(REQUIRED_FILES)} required files, {len(entries)} manifest entries"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
