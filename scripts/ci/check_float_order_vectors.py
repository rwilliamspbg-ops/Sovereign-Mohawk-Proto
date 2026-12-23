#!/usr/bin/env python3
"""Check the exported FloatOrder boundary vectors against the Go sanitizer contract.

Reads proofs/float_order_boundary_vectors.json, re-checks the two table
invariants that `Refinement.FloatOrderBoundary.table_contract_consistent` proves
in Lean, and verifies that every vector citing a Go test really names one that
exists in the tree (subtest paths are matched against the case table in
internal/multikrum_nonfinite_test.go).

Exit 0 = consistent, 1 = inconsistency or dangling test reference.

This does not modify the Go runtime; it only reads it and the exported JSON.
"""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
VEC = ROOT / "proofs" / "float_order_boundary_vectors.json"
NONFINITE_TEST = ROOT / "internal" / "multikrum_nonfinite_test.go"
OVERFLOW_TEST = ROOT / "internal" / "multikrum_nonfinite_test.go"
BOUNDARY_TEST = ROOT / "internal" / "multikrum_boundary_gap_test.go"

NONFINITE_CLASSES = {"NaN", "+Inf", "-Inf"}
FINITE_CLASSES = {"+0.0", "-0.0", "subnormal", "normal"}


def fail(msg: str) -> None:
    print(f"FAIL: {msg}")
    sys.exit(1)


def main() -> int:
    if not VEC.is_file():
        fail(f"missing {VEC.relative_to(ROOT)}")
    data = json.loads(VEC.read_text(encoding="utf-8"))

    vectors = data.get("vectors")
    if not isinstance(vectors, list) or not vectors:
        fail("vectors must be a non-empty list")

    required = {"name", "bits", "classification", "goOutcome", "goTest"}
    seen: set[str] = set()
    for v in vectors:
        missing = required - set(v)
        if missing:
            fail(f"{v.get('name', '?')}: missing fields {sorted(missing)}")
        if not (0 <= v["bits"] < 1 << 64):
            fail(f"{v['name']}: bits out of uint64 range")
        if v["name"] in seen:
            fail(f"duplicate vector name {v['name']!r}")
        seen.add(v["name"])

        if v["classification"] in NONFINITE_CLASSES:
            if v["goOutcome"] not in {"reject_non_finite", "score_+Inf"}:
                fail(f"{v['name']}: non-finite class must be rejected (got {v['goOutcome']})")
        elif v["classification"] in FINITE_CLASSES:
            if v["goOutcome"] != "accept_finite":
                fail(f"{v['name']}: finite class must be accepted (got {v['goOutcome']})")
        else:
            fail(f"{v['name']}: unknown classification {v['classification']!r}")

    # Every cited Go test must exist. Subtest paths are "TestFunc/case".
    source = NONFINITE_TEST.read_text(encoding="utf-8") if NONFINITE_TEST.is_file() else ""
    overflow_source = OVERFLOW_TEST.read_text(encoding="utf-8") if OVERFLOW_TEST.is_file() else ""
    boundary_source = BOUNDARY_TEST.read_text(encoding="utf-8") if BOUNDARY_TEST.is_file() else ""
    all_source = source + "\n" + overflow_source + "\n" + boundary_source

    for v in vectors:
        gt = v["goTest"]
        if not gt:
            print(
                f"  {v['name']:<24} no Go test yet ({v['classification']:>8}) -> exported for Track A/B"
            )
            continue
        top, _, sub = gt.partition("/")
        if not re.search(rf"func\s+{re.escape(top)}\s*\(", all_source):
            fail(f"{v['name']}: cites missing Go test function {top}")
        if sub and sub not in source:
            fail(f"{v['name']}: cites missing subtest {gt}")

    covered = sum(1 for v in vectors if v["goTest"])
    print(
        f"OK: {len(vectors)} vectors, {covered} backed by a Go test, {len(vectors) - covered} exported without one"
    )
    print(
        f"OK: sanitizer contract = {data['sanitizer']['function']} ({data['sanitizer']['file']}:{data['sanitizer']['line']})"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
