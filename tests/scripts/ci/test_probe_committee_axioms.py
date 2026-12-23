#!/usr/bin/env python3
"""Negative-control tests for the committee-election axiom probe.

Exercises ``scripts/ci/probe_committee_axioms.py``'s parsing/checking logic
against fixtures with allowed, missing, extra, forbidden, and unexpected
axioms, plus the real probe when the Lean build cache is present.
"""

from __future__ import annotations

import importlib.util
import json
import os
import shutil
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
PROBE = REPO_ROOT / "scripts" / "ci" / "probe_committee_axioms.py"
LEAN_PROBE = REPO_ROOT / "proofs" / "CommitteeElectionOracleAxioms.lean"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location("probe_committee_axioms_under_test", PROBE)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {PROBE}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def main() -> int:
    module = load_module()

    ok_output = """\
warning: mathlib: repository has local changes
'CommitteeElectionOracle.a' depends on axioms: [propext, Classical.choice, Quot.sound]
'CommitteeElectionOracle.b' depends on axioms: [propext]
"""
    entries = module.parse_probe(ok_output)
    check(
        entries
        == [
            ("CommitteeElectionOracle.a", ("propext", "Classical.choice", "Quot.sound")),
            ("CommitteeElectionOracle.b", ("propext",)),
        ],
        f"(a) parse_probe reads the axiom sets (got {entries})",
    )
    check(
        module.check_entries(entries, ["CommitteeElectionOracle.a", "CommitteeElectionOracle.b"]) == [],
        "(b) allowed axioms pass",
    )

    missing = module.check_entries(entries, ["CommitteeElectionOracle.a", "missing"])
    check(
        any("missing theorem entry: missing" in problem for problem in missing),
        "(c) missing theorem is reported",
    )

    extra = module.check_entries(
        entries + [("CommitteeElectionOracle.z", ("propext",))],
        ["CommitteeElectionOracle.a", "CommitteeElectionOracle.b"],
    )
    check(
        any("unexpected theorem entry" in problem for problem in extra),
        "(d) extra theorem entry is reported",
    )

    forbidden_cases = {
        "sorryAx": "forbidden axiom",
        "native_decide": "forbidden axiom",
        "Lean.ofReduceBool": "forbidden axiom",
        "ax_1_custom": "forbidden axiom",
    }
    for axiom, expected in forbidden_cases.items():
        problems = module.check_entries(
            [("CommitteeElectionOracle.bad", (axiom,))],
            ["CommitteeElectionOracle.bad"],
        )
        check(
            any(expected in problem and axiom in problem for problem in problems),
            f"(e) forbidden axiom {axiom!r} is reported",
        )

    unexpected = module.check_entries(
        [("CommitteeElectionOracle.bad", ("propext", "some.custom.axiom"))],
        ["CommitteeElectionOracle.bad"],
    )
    check(
        any("unexpected axiom 'some.custom.axiom'" in problem for problem in unexpected),
        "(f) unexpected axiom is reported",
    )

    no_axioms = module.parse_probe("'CommitteeElectionOracle.clean' does not depend on axioms")
    check(no_axioms == [("CommitteeElectionOracle.clean", ())], "(g) no-axiom form parses")
    check(
        module.check_entries(no_axioms, ["CommitteeElectionOracle.clean"]) == [],
        "(h) a theorem with no axioms passes",
    )

    try:
        module.parse_probe(
            "'CommitteeElectionOracle.a' depends on axioms: [propext]\n"
            "'CommitteeElectionOracle.a' depends on axioms: [propext]"
        )
    except module.ProbeError:
        check(True, "(i) duplicate theorem entries are rejected")
    else:
        check(False, "(i) duplicate theorem entries are rejected")

    # Malformed/warning lines are ignored; only #print axioms output counts.
    mixed = ok_output + "some unrelated lean output\n"
    check(len(module.parse_probe(mixed)) == 2, "(j) non-probe output is ignored")

    # Real probe when the Lean build cache/artifacts are present.
    build_marker = list(
        (REPO_ROOT / "proofs" / ".lake" / "build" / "lib" / "lean" / "LeanFormalization")
        .glob("CommitteeElectionOracleTheorems*.olean")
    )
    if shutil.which("lake") and build_marker:
        returncode, raw_output = module.run_probe(
            REPO_ROOT / "proofs", "CommitteeElectionOracleAxioms.lean", timeout=600
        )
        check(returncode == 0, f"(k) real Lean probe exits 0 (got {returncode})")
        expected_names = module.probe_names(LEAN_PROBE)
        real_entries = module.parse_probe(raw_output)
        problems = module.check_entries(real_entries, expected_names)
        check(
            not problems,
            f"(k) real probe has only allowed axioms and all entries (problems={problems})",
        )

        # (l) the CLI accepts absolute --proofs: native and, on Windows, the
        # MSYS/git-bash /x/... form that Python would otherwise mis-handle.
        abs_proofs = REPO_ROOT / "proofs"
        with tempfile.TemporaryDirectory() as td:
            json_path = Path(td) / "probe.json"
            rc = module.main(
                ["--proofs", str(abs_proofs), "--json", str(json_path), "--timeout", "600"]
            )
            check(rc == 0, "(l) CLI absolute native --proofs exits 0")
            data = json.loads(json_path.read_text(encoding="utf-8"))
            check(data.get("ok") is True, "(l) CLI absolute native --proofs reports ok")
        if os.name == "nt":
            native = str(abs_proofs).replace("\\", "/")
            msys = "/" + native[0].lower() + native[2:]
            with tempfile.TemporaryDirectory() as td:
                json_path = Path(td) / "probe_msys.json"
                rc = module.main(
                    ["--proofs", msys, "--json", str(json_path), "--timeout", "600"]
                )
                check(rc == 0, "(l) CLI MSYS /x/... --proofs exits 0")
                data = json.loads(json_path.read_text(encoding="utf-8"))
                check(data.get("ok") is True, "(l) CLI MSYS /x/... --proofs reports ok")
    else:
        print("  skip: (k) real Lean probe needs `lake` and proofs/.lake/packages/mathlib")

    print("\nAll committee-election axiom probe tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())