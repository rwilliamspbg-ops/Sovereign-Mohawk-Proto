#!/usr/bin/env python3
"""Negative-control tests for the aggregation axiom/sorry probe.

Exercises ``scripts/ci/probe_aggregation_axioms.py``'s output parser/checker
against synthetic Lean `#print axioms` output (missing/extra theorems,
forbidden axioms, custom ax_ axioms, duplicates, malformed output) and, when
Lean is available, the real committed probe and its JSON report.
"""

from __future__ import annotations

import importlib.util
import json
import os
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
PROBE = REPO_ROOT / "scripts" / "ci" / "probe_aggregation_axioms.py"
AXIOMS_FILE = REPO_ROOT / "proofs" / "AggregationOracleAxioms.lean"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location(
        "probe_aggregation_axioms_under_test", PROBE
    )
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {PROBE}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


GOOD = "\n".join(
    f"'{name}' depends on axioms: [propext, Classical.choice]"
    for name in (
        "runMean_empty_is_error",
        "runMdkrum_precondition_shortcircuit",
        "runMdkrum_dimension_mismatch",
        "runMean_dimension_mismatch",
        "renderError_tags",
        "spec_updates_length",
    )
)


def without_theorem(output: str, name: str) -> str:
    return "\n".join(line for line in output.splitlines() if f"'{name}'" not in line)


def main() -> int:
    module = load_module()

    # --- real probe file exists and is the expected shape --------------------
    check(AXIOMS_FILE.is_file(), "committed axiom probe exists")
    check(
        module.DEFAULT_PROBE == "AggregationOracleAxioms.lean",
        "default probe name is correct",
    )
    check(len(module.EXPECTED_THEOREMS) == 6, "expected theorem list has 6 entries")
    check(
        module.ALLOWED_AXIOMS
        == frozenset({"propext", "Classical.choice", "Quot.sound"}),
        "allowed axiom allow-list is correct",
    )

    # --- synthetic outputs ---------------------------------------------------
    ok, problems, report = module.check_output(GOOD)
    check(ok, f"clean six-theorem output is accepted (problems={problems})")
    check(report["schema"] == "aggregation-axiom-probe/v1", "report schema is correct")
    check(
        report["theorems"]["runMean_empty_is_error"]["allowed"] is True,
        "theorem axiom entry marked allowed",
    )

    # missing theorem
    ok, problems, _ = module.check_output(without_theorem(GOOD, "spec_updates_length"))
    check(
        not ok and any("missing theorem" in p for p in problems),
        "missing theorem is rejected",
    )

    # extra theorem
    extra = GOOD + "\n'extra_theorem' depends on axioms: [propext]\n"
    ok, problems, _ = module.check_output(extra)
    check(
        not ok and any("unexpected theorem" in p for p in problems),
        "unexpected theorem is rejected",
    )

    # forbidden axiom
    bad_ax = GOOD.replace(
        "'runMean_empty_is_error' depends on axioms: [propext, Classical.choice]",
        "'runMean_empty_is_error' depends on axioms: [sorryAx, propext]",
    )
    ok, problems, _ = module.check_output(bad_ax)
    check(
        not ok and any("unexpected axiom" in p for p in problems), "sorryAx is rejected"
    )

    # custom axiom
    bad_custom = GOOD.replace(
        "'runMean_empty_is_error' depends on axioms: [propext, Classical.choice]",
        "'runMean_empty_is_error' depends on axioms: [propext, ax_123_]",
    )
    ok, problems, _ = module.check_output(bad_custom)
    check(not ok and any("ax_" in p for p in problems), "custom ax_ axiom is rejected")

    # native_decide marker anywhere
    ok, problems, _ = module.check_output(GOOD + "\n-- native_decide used\n")
    check(
        not ok and any("forbidden marker" in p for p in problems),
        "native_decide marker is rejected",
    )

    # duplicate theorem entry
    duplicate = GOOD + "\n'runMean_empty_is_error' depends on axioms: [propext]\n"
    ok, problems, _ = module.check_output(duplicate)
    check(
        not ok and any("duplicate axiom entry" in p for p in problems),
        "duplicate theorem entry is rejected",
    )

    # empty output
    ok, problems, report = module.check_output("")
    check(
        not ok and "missing theorem" in problems[0],
        "empty output reports missing theorems",
    )
    check(
        len(report["missing_theorems"]) == 6,
        "empty output names all six missing theorems",
    )

    # malformed/partial output still flags missing theorems rather than passing
    ok, problems, _ = module.check_output(
        "'runMean_empty_is_error' depends on axioms: [propext]\n"
    )
    check(
        not ok and any("missing theorem" in p for p in problems),
        "partial output is rejected",
    )

    # theorem with no axioms is allowed (depends on nothing beyond logic)
    no_ax = "\n".join(
        f"'{name}' does not depend on axioms" for name in module.EXPECTED_THEOREMS
    )
    ok, problems, _ = module.check_output(no_ax)
    check(ok, "theorems with no axioms are accepted")

    # --- real probe end-to-end (needs Lean; skip when unavailable) -----------
    try:
        returncode, stdout, stderr = module.run_probe(
            REPO_ROOT / "proofs", "AggregationOracleAxioms.lean"
        )
    except module.ProbeError as exc:
        print(f"  skip: real probe unavailable: {exc}")
    else:
        check(returncode == 0, f"real Lean probe exits 0 (stderr: {stderr[-120:]})")
        ok, problems, report = module.check_output(stdout)
        check(ok, f"real probe output is clean (problems={problems[:2]})")
        check(
            set(report["theorems"]) == set(module.EXPECTED_THEOREMS),
            "real probe resolves all six theorems",
        )
        for name, entry in report["theorems"].items():
            check(entry["allowed"], f"real theorem {name} uses only allowed axioms")

        # JSON report round-trip
        tmp = Path(os.environ.get("TMPDIR", "/tmp")) / "agg_axiom_probe.json"
        rc = module.main(["--proofs", str(REPO_ROOT / "proofs"), "--json", str(tmp)])
        check(
            rc == 0 and json.loads(tmp.read_text())["ok"] is True,
            "CLI writes a clean JSON report",
        )

    # --- missing probe file --------------------------------------------------
    try:
        module.run_probe(REPO_ROOT / "proofs", "DoesNotExist.lean")
    except module.ProbeError:
        check(True, "missing probe file raises ProbeError")
    else:
        check(False, "missing probe file did not raise ProbeError")

    # --- MSYS-style path normalization (Windows only) -------------------------
    if os.name == "nt":
        check(
            module._native_path("/c/Users/rwill/proofs").as_posix()
            == "C:/Users/rwill/proofs",
            "MSYS /c/... path is normalized to C:/...",
        )
    else:
        print("  skip: MSYS path normalization is Windows-specific")

    print("ALL NEGATIVE CONTROLS PASSED")


if __name__ == "__main__":
    raise SystemExit(main())
