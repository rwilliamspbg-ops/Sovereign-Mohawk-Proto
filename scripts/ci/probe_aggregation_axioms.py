#!/usr/bin/env python3
"""Machine-readable axiom/sorry probe for the aggregation Lean oracle.

Runs ``proofs/AggregationOracleAxioms.lean`` (which prints ``#print axioms``
for every slice theorem), parses the transitive axiom sets, and checks that
every theorem listed in the probe is present and depends only on Lean's
standard logic axioms.  The result is written as JSON so CI can upload a
stable artifact and fail on ``sorryAx``, ``native_decide``,
``Lean.ofReduceBool``, custom ``ax_`` axioms, missing/extra theorems, or an
unexpected axiom.

Usage:
    python3 scripts/ci/probe_aggregation_axioms.py \
        --json test-results/aggregation-differential/axiom_probe.json

Exit codes: 0 when the probe is clean, 1 on any problem or probe failure.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from collections.abc import Iterable, Sequence
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PROOFS = ROOT / "proofs"
DEFAULT_PROBE = "AggregationOracleAxioms.lean"
DEFAULT_SCHEMA = "aggregation-axiom-probe/v1"

ALLOWED_AXIOMS = frozenset({"propext", "Classical.choice", "Quot.sound"})
FORBIDDEN_MARKERS = ("sorryAx", "native_decide", "ofReduceBool")
EXPECTED_THEOREMS = (
    "runMean_empty_is_error",
    "runMdkrum_precondition_shortcircuit",
    "runMdkrum_dimension_mismatch",
    "runMean_dimension_mismatch",
    "renderError_tags",
    "spec_updates_length",
)

AXIOM_LINE_RE = re.compile(r"^'(?P<name>[^']+)' depends on axioms: \[(?P<axioms>.*)\]$")
NO_AXIOMS_RE = re.compile(r"^'(?P<name>[^']+)' does not depend on axioms$")


class ProbeError(RuntimeError):
    """Raised when the Lean probe cannot be run or its output is malformed."""


def _native_path(raw: str | Path) -> Path:
    """Return a native Windows path for a POSIX-style /x/... path (MSYS/git-bash).

    On Windows, bash passes /c/... while Python sees Path("/c/...") as the
    root-relative "\\c\\..."; map /c/... to C:/... so the CLI accepts both.
    """
    text = os.fspath(raw)
    if (
        os.name == "nt"
        and len(text) > 2
        and text[0] == "/"
        and text[2] == "/"
        and text[1].isalpha()
    ):
        return Path(f"{text[1].upper()}:{text[2:]}")
    return Path(text)


def parse_print_axioms(output: str) -> list[tuple[str, list[str] | None]]:
    """Extract the `#print axioms` results as (theorem, axioms) pairs.

    Lean prints one line per theorem (`'name' depends on axioms: [...]` or
    `'name' does not depend on axioms`); there is no header line in this
    Lean version. Malformed lines are ignored, and the caller checks that
    every expected theorem is present.
    """
    entries: list[tuple[str, list[str] | None]] = []
    for raw in output.splitlines():
        line = raw.strip()
        match = AXIOM_LINE_RE.match(line)
        if match:
            name = match.group("name")
            raw_axioms = match.group("axioms").strip()
            axioms = [part.strip().strip("'") for part in raw_axioms.split(",") if part.strip()]
            entries.append((name, axioms))
            continue
        match = NO_AXIOMS_RE.match(line)
        if match:
            entries.append((match.group("name"), []))
    return entries


def check_output(
    output: str,
    expected: Sequence[str] = EXPECTED_THEOREMS,
    allowed: frozenset[str] = ALLOWED_AXIOMS,
) -> tuple[bool, list[str], dict]:
    """Check probe output; return (ok, problems, report)."""
    problems: list[str] = []
    entries = parse_print_axioms(output)

    resolved: dict[str, list[str] | None] = {}
    for name, axioms in entries:
        if name in resolved:
            problems.append(f"duplicate axiom entry for theorem {name!r}")
        resolved[name] = axioms

    missing = [name for name in expected if name not in resolved]
    extra = [name for name in resolved if name not in expected]
    if missing:
        problems.append(f"missing theorem(s): {', '.join(missing)}")
    if extra:
        problems.append(f"unexpected theorem(s) in probe: {', '.join(sorted(extra))}")

    for name in expected:
        axioms = resolved.get(name)
        if axioms is None:
            continue  # already reported as missing/malformed
        if not axioms:
            continue
        unexpected = [axiom for axiom in axioms if axiom not in allowed]
        if unexpected:
            problems.append(
                f"{name}: unexpected axiom/axioms {unexpected}; allowed: {sorted(allowed)}"
            )

    lowered = output.lower()
    for marker in FORBIDDEN_MARKERS:
        if marker.lower() in lowered:
            problems.append(f"forbidden marker in probe output: {marker}")
    if re.search(r"\bax_\d+_", output):
        problems.append("custom ax_ axiom in probe output")

    report = {
        "schema": DEFAULT_SCHEMA,
        "probe": DEFAULT_PROBE,
        "ok": not problems,
        "problems": problems,
        "expected_theorems": list(expected),
        "resolved_theorems": sorted(resolved),
        "missing_theorems": missing,
        "unexpected_theorems": sorted(extra),
        "allowed_axioms": sorted(allowed),
        "theorems": {
            name: {
                "axioms": resolved[name],
                "allowed": (all(a in allowed for a in resolved[name]) if resolved[name] else True),
            }
            for name in expected
            if name in resolved
        },
        "raw_tail": "\n".join(output.splitlines()[-20:]),
    }
    return not problems, problems, report


def ensure_oracle_olean(proofs: Path) -> None:
    """Build the oracle olean if it is not already present.

    The oracle is self-contained core Lean (no Mathlib), so it is compiled
    directly into the lake build path rather than through the mathlib-heavy
    library build. The axiom probe imports the oracle, so it needs this olean;
    the differential test invokes the oracle source with `--run` instead and
    does not need it.
    """
    olean = (
        proofs
        / ".lake"
        / "build"
        / "lib"
        / "lean"
        / "LeanFormalization"
        / "AggregationOracle.olean"
    )
    if olean.is_file():
        return
    olean.parent.mkdir(parents=True, exist_ok=True)
    try:
        proc = subprocess.run(
            ["lake", "env", "lean", "-o", str(olean), "LeanFormalization/AggregationOracle.lean"],
            cwd=proofs,
            capture_output=True,
            text=True,
            check=False,
        )
    except FileNotFoundError as exc:
        raise ProbeError(
            f"lake not found on PATH (needed to build the oracle olean): {exc}"
        ) from exc
    if proc.returncode != 0:
        nl = chr(10)
        raise ProbeError(
            "could not build the aggregation oracle olean:"
            + nl
            + "--- stdout ---"
            + nl
            + proc.stdout[-2000:]
            + nl
            + "--- stderr ---"
            + nl
            + proc.stderr[-2000:]
        )


def run_probe(proofs: Path, probe_name: str) -> tuple[int, str, str]:
    """Run the Lean probe; return (returncode, stdout, stderr)."""
    probe = proofs / probe_name
    if not probe.is_file():
        raise ProbeError(f"probe file not found: {probe}")
    ensure_oracle_olean(proofs)
    try:
        proc = subprocess.run(
            ["lake", "env", "lean", probe_name],
            cwd=proofs,
            capture_output=True,
            text=True,
            check=False,
        )
    except FileNotFoundError as exc:
        raise ProbeError(f"lake not found on PATH (needed to run the axiom probe): {exc}") from exc
    return proc.returncode, proc.stdout, proc.stderr


def main(argv: Iterable[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Probe the aggregation oracle for sorry/axioms")
    parser.add_argument(
        "--proofs",
        type=Path,
        default=PROOFS,
        help="proofs directory (default: <repo>/proofs)",
    )
    parser.add_argument(
        "--probe",
        type=Path,
        default=Path(DEFAULT_PROBE),
        help="probe Lean file (default: proofs/AggregationOracleAxioms.lean)",
    )
    parser.add_argument(
        "--json", type=Path, default=None, help="write the machine-readable report here"
    )
    args = parser.parse_args(list(argv) if argv is not None else None)

    proofs = _native_path(args.proofs)
    probe = _native_path(args.probe)
    json_path = _native_path(args.json) if args.json is not None else None

    try:
        returncode, stdout, stderr = run_probe(proofs, probe.name)
    except ProbeError as exc:
        print(f"::error::{exc}", file=sys.stderr)
        return 1

    report = {
        "schema": DEFAULT_SCHEMA,
        "probe": probe.name,
        "returncode": returncode,
        "ok": False,
        "problems": [],
        "expected_theorems": list(EXPECTED_THEOREMS),
        "allowed_axioms": sorted(ALLOWED_AXIOMS),
    }
    if returncode != 0:
        report["problems"].append(f"probe exited {returncode}")
        report["stderr_tail"] = stderr[-2000:]
        report["stdout_tail"] = stdout[-2000:]
    else:
        ok, problems, checked = check_output(stdout)
        report["problems"] = problems
        report["ok"] = ok
        report.update(
            {
                k: checked[k]
                for k in (
                    "expected_theorems",
                    "resolved_theorems",
                    "missing_theorems",
                    "unexpected_theorems",
                    "allowed_axioms",
                    "theorems",
                )
            }
        )
        report["raw_tail"] = checked["raw_tail"]

    if json_path is not None:
        try:
            json_path.parent.mkdir(parents=True, exist_ok=True)
            json_path.write_text(
                json.dumps(report, indent=2, sort_keys=True) + "\n", encoding="utf-8"
            )
        except OSError as exc:
            print(f"::error::cannot write JSON report {json_path}: {exc}", file=sys.stderr)
            return 1

    if report["ok"]:
        print(
            f"aggregation axiom probe OK: {len(EXPECTED_THEOREMS)} theorems, only {sorted(ALLOWED_AXIOMS)}"
        )
        return 0
    print("::error::aggregation axiom probe failed", file=sys.stderr)
    for problem in report["problems"]:
        print(f"  - {problem}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    raise SystemExit(main())
