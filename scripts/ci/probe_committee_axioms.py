#!/usr/bin/env python3
"""Machine-readable axiom/sorry probe for the committee-election oracle.

Runs ``proofs/CommitteeElectionOracleAxioms.lean`` (which prints
``#print axioms`` for every slice theorem), parses the transitive axiom sets,
and checks that every theorem listed in the probe is present and depends only
on Lean's standard logic axioms.  The result is written as JSON so CI can
upload a stable artifact and fail on ``sorryAx``, ``native_decide``,
``Lean.ofReduceBool``, custom ``ax_`` axioms, missing/extra entries, or an
unexpected axiom.

Usage:
    python3 scripts/ci/probe_committee_axioms.py \
        --json test-results/committee-election-differential/axiom_probe.json

Exit codes: 0 when the probe is clean, 1 on any problem or probe failure.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
from pathlib import Path
from typing import Iterable, Sequence

ROOT = Path(__file__).resolve().parents[2]
PROOFS = ROOT / "proofs"
DEFAULT_PROBE = "CommitteeElectionOracleAxioms.lean"
DEFAULT_SCHEMA = "committee-election-axiom-probe/v1"

ALLOWED_AXIOMS = frozenset({"propext", "Classical.choice", "Quot.sound"})
FORBIDDEN_MARKERS = ("sorryAx", "native_decide", "ofReduceBool")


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


AXIOM_LINE_RE = re.compile(r"^'(?P<name>[^']+)' depends on axioms: \[(?P<axioms>.*)\]$")
NO_AXIOMS_RE = re.compile(r"^'(?P<name>[^']+)' does not depend on axioms$")
PRINT_AXIOM_RE = re.compile(r"^#print axioms (?P<name>.+?)\s*$")


class ProbeError(RuntimeError):
    """Raised when the Lean probe cannot be run or its output is malformed."""


def probe_names(probe_path: Path) -> list[str]:
    """Return the declaration names listed by ``#print axioms`` in the probe."""
    names: list[str] = []
    seen: set[str] = set()
    try:
        lines = probe_path.read_text(encoding="utf-8").splitlines()
    except OSError as exc:
        raise ProbeError(f"could not read probe {probe_path}: {exc}") from exc
    for line in lines:
        match = PRINT_AXIOM_RE.match(line.strip())
        if not match:
            continue
        name = match.group("name").strip()
        if name and name not in seen:
            seen.add(name)
            names.append(name)
    if not names:
        raise ProbeError(f"probe {probe_path} contains no #print axioms declarations")
    return names


def run_probe(
    proofs_root: Path,
    probe_rel: str,
    timeout: float = 600.0,
) -> tuple[int, str]:
    """Run the Lean probe, returning ``(returncode, combined output)``."""
    try:
        proc = subprocess.run(
            ["lake", "env", "lean", probe_rel],
            cwd=proofs_root,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        return 127, f"could not run `lake`: {exc}"
    except subprocess.TimeoutExpired as exc:
        return 124, f"probe timed out after {timeout}s: {exc}"
    return proc.returncode, proc.stdout + proc.stderr


def parse_probe(output: str) -> list[tuple[str, tuple[str, ...]]]:
    """Parse ``#print axioms`` output into ``(name, axioms)`` entries."""
    entries: list[tuple[str, tuple[str, ...]]] = []
    seen: set[str] = set()
    for raw in output.splitlines():
        line = raw.strip()
        match = AXIOM_LINE_RE.match(line)
        if match:
            name = match.group("name")
            axioms = tuple(
                part.strip().strip("'").rstrip(",")
                for part in match.group("axioms").split()
                if part.strip()
            )
        else:
            match = NO_AXIOMS_RE.match(line)
            if not match:
                continue
            name = match.group("name")
            axioms = ()
        if name in seen:
            raise ProbeError(f"duplicate #print axioms entry for {name!r}")
        seen.add(name)
        entries.append((name, axioms))
    return entries


def _has_forbidden_axiom(axiom: str) -> bool:
    return any(marker in axiom for marker in FORBIDDEN_MARKERS) or axiom.startswith("ax_")


def check_entries(
    entries: Sequence[tuple[str, tuple[str, ...]]],
    expected_names: Sequence[str],
) -> list[str]:
    """Return problems for missing/extra entries or disallowed axioms."""
    problems: list[str] = []
    expected = list(expected_names)
    seen = [name for name, _ in entries]
    if len(seen) != len(set(seen)):
        problems.append("duplicate theorem entries in probe output")
    by_name = dict(entries)
    for name in expected:
        if name not in by_name:
            problems.append(f"missing theorem entry: {name}")
    for name in seen:
        if name not in expected:
            problems.append(f"unexpected theorem entry (not in probe): {name}")
    for name, axioms in entries:
        if name not in expected:
            continue
        for axiom in axioms:
            if _has_forbidden_axiom(axiom):
                problems.append(f"{name}: forbidden axiom {axiom!r}")
            elif axiom not in ALLOWED_AXIOMS:
                problems.append(
                    f"{name}: unexpected axiom {axiom!r} (allowed: {sorted(ALLOWED_AXIOMS)})"
                )
    return problems


def build_json(
    *,
    probe: str,
    expected_names: Sequence[str],
    entries: Sequence[tuple[str, tuple[str, ...]]],
    problems: Sequence[str],
    returncode: int,
    raw_output: str,
) -> dict:
    by_name = dict(entries)
    theorems = []
    for name in expected_names:
        axioms = list(by_name.get(name, ()))
        theorems.append(
            {
                "name": name,
                "axioms": axioms,
                "allowed": all(axiom in ALLOWED_AXIOMS for axiom in axioms),
                "resolved": name in by_name,
            }
        )
    return {
        "schema": DEFAULT_SCHEMA,
        "probe": probe,
        "returncode": returncode,
        "expected_count": len(expected_names),
        "resolved_count": sum(1 for theorem in theorems if theorem["resolved"]),
        "allowed_axioms": sorted(ALLOWED_AXIOMS),
        "theorems": theorems,
        "ok": returncode == 0 and not problems,
        "problems": list(problems),
        "raw_output_tail": raw_output[-4000:],
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--proofs",
        type=str,
        default=str(PROOFS),
        help=f"proofs directory (default: {PROOFS})",
    )
    parser.add_argument(
        "--probe",
        default=DEFAULT_PROBE,
        help=f"probe file relative to --proofs (default: {DEFAULT_PROBE})",
    )
    parser.add_argument(
        "--json",
        type=str,
        default=None,
        help="write the machine-readable result here",
    )
    parser.add_argument(
        "--timeout",
        type=float,
        default=600.0,
        help="Lean probe timeout in seconds (default: 600)",
    )
    args = parser.parse_args(argv)

    proofs_root = _native_path(args.proofs)
    json_path = _native_path(args.json) if args.json is not None else None
    probe_path = proofs_root / args.probe
    try:
        expected_names = probe_names(probe_path)
    except ProbeError as exc:
        result = build_json(
            probe=args.probe,
            expected_names=[],
            entries=(),
            problems=[str(exc)],
            returncode=127,
            raw_output="",
        )
        _emit(result, json_path)
        return 1

    returncode, raw_output = run_probe(proofs_root, args.probe, timeout=args.timeout)
    if returncode != 0:
        problems = [f"Lean probe exited {returncode}"]
        if raw_output.strip():
            problems.append(raw_output.strip()[-4000:])
        result = build_json(
            probe=args.probe,
            expected_names=expected_names,
            entries=(),
            problems=problems,
            returncode=returncode,
            raw_output=raw_output,
        )
        _emit(result, json_path)
        return 1

    try:
        entries = parse_probe(raw_output)
    except ProbeError as exc:
        result = build_json(
            probe=args.probe,
            expected_names=expected_names,
            entries=(),
            problems=[str(exc)],
            returncode=returncode,
            raw_output=raw_output,
        )
        _emit(result, json_path)
        return 1

    problems = check_entries(entries, expected_names)
    result = build_json(
        probe=args.probe,
        expected_names=expected_names,
        entries=entries,
        problems=problems,
        returncode=returncode,
        raw_output=raw_output,
    )
    _emit(result, json_path)
    return 0 if result["ok"] else 1


def _emit(result: dict, json_path: Path | None) -> None:
    if json_path is not None:
        json_path.parent.mkdir(parents=True, exist_ok=True)
        json_path.write_text(
            json.dumps(result, indent=2, sort_keys=True) + "\n",
            encoding="utf-8",
            newline="\n",
        )
    if result["ok"]:
        print(
            f"committee-election axiom probe passed: "
            f"{result['resolved_count']}/{result['expected_count']} theorems "
            f"use only {', '.join(result['allowed_axioms'])}"
        )
    else:
        print("committee-election axiom probe FAILED:", file=sys.stderr)
        for problem in result["problems"]:
            print(f"  - {problem}", file=sys.stderr)


if __name__ == "__main__":
    raise SystemExit(main())
