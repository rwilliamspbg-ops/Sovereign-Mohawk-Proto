#!/usr/bin/env python3
"""Drift gate for the Go <-> Lean correspondence vectors.

``proofs/correspondence_vectors.json`` is generated from the Lean spec by
``proofs/CorrespondenceVectors.lean`` (run with ``lake env lean --run``). The Go
correspondence tests read that JSON instead of hard-coding pinned values, so a
Lean spec change that moves any vector must fail here rather than silently
drifting from the Go tests that consume it.

``--check`` (the default when neither flag is given) regenerates the vectors and
fails if they differ from the committed file. ``--write`` regenerates and
rewrites the committed file (for an intentional spec change).

Usage:
    python3 scripts/ci/check_correspondence_vectors.py --check
    python3 scripts/ci/check_correspondence_vectors.py --write

Exit codes: 0 when the committed vectors match the regenerated ones, 1 on any
mismatch or generation failure.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
PROOFS = ROOT / "proofs"
GENERATOR = "CorrespondenceVectors.lean"
DEFAULT_VECTORS = PROOFS / "correspondence_vectors.json"


class GeneratorError(RuntimeError):
    """Raised when the Lean generator cannot be run or its output is malformed."""


def parse_tsv(text: str) -> dict[str, str]:
    """Parse ``key<TAB>value`` lines into a dict; raise on a malformed line."""
    vectors: dict[str, str] = {}
    for lineno, raw in enumerate(text.splitlines(), 1):
        line = raw.rstrip("\r")
        if not line.strip():
            continue
        if line.count("\t") != 1:
            raise GeneratorError(
                f"line {lineno}: expected exactly one TAB, found {line.count(chr(9))}: {raw!r}"
            )
        key, value = line.split("\t")
        if not key or not value:
            raise GeneratorError(f"line {lineno}: empty key or value: {raw!r}")
        if key in vectors:
            raise GeneratorError(f"line {lineno}: duplicate key {key!r}")
        vectors[key] = value
    if not vectors:
        raise GeneratorError("generator produced no vectors")
    return vectors


def regenerate() -> dict[str, str]:
    """Run the Lean generator and parse its ``key<TAB>value`` output."""
    try:
        proc = subprocess.run(
            ["lake", "env", "lean", "--run", GENERATOR],
            cwd=PROOFS,
            capture_output=True,
            text=True,
            encoding="utf-8",
            check=False,
        )
    except FileNotFoundError as exc:  # lake not on PATH
        raise GeneratorError(f"could not run `lake`: {exc}") from exc
    if proc.returncode != 0:
        raise GeneratorError(
            f"`lake env lean --run {GENERATOR}` exited {proc.returncode}\n"
            f"--- stderr ---\n{proc.stderr}"
        )
    return parse_tsv(proc.stdout)


def dump(vectors: dict[str, str]) -> str:
    """Canonical JSON rendering (sorted keys, two-space indent, trailing newline)."""
    return json.dumps(vectors, indent=2, sort_keys=True, ensure_ascii=False) + "\n"


def load_committed(path: Path) -> dict[str, str]:
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict) or not all(
        isinstance(key, str) and isinstance(value, str) for key, value in data.items()
    ):
        raise GeneratorError(f"{path} must be a JSON object mapping string keys to string values")
    return data


def compare(committed: dict[str, str], generated: dict[str, str]) -> list[str]:
    """Return one human-readable problem per missing, extra, or changed vector."""
    problems: list[str] = []
    for key in sorted(set(committed) - set(generated)):
        problems.append(
            f"missing from generator output: {key} (committed value {committed[key]!r})"
        )
    for key in sorted(set(generated) - set(committed)):
        problems.append(f"new vector not in committed file: {key} = {generated[key]!r}")
    for key in sorted(set(committed) & set(generated)):
        if committed[key] != generated[key]:
            problems.append(f"{key}: committed {committed[key]!r} != generated {generated[key]!r}")
    return problems


def check(path: Path, tsv_text: str) -> tuple[int, list[str]]:
    """Compare a ``key<TAB>value`` blob against the committed JSON at ``path``.

    Returns ``(exit_code, problems)``; ``exit_code`` is 0 iff there are no
    problems. Pure (no Lean invocation), so tests can drive it directly.
    """
    try:
        generated = parse_tsv(tsv_text)
    except GeneratorError as exc:
        return 1, [str(exc)]
    try:
        committed = load_committed(path)
    except (OSError, json.JSONDecodeError, GeneratorError) as exc:
        return 1, [f"could not read committed vectors {path}: {exc}"]
    problems = compare(committed, generated)
    return (1, problems) if problems else (0, [])


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--check",
        action="store_true",
        help="regenerate and diff against the committed JSON (default)",
    )
    parser.add_argument(
        "--write",
        action="store_true",
        help="regenerate and overwrite the committed JSON",
    )
    parser.add_argument(
        "--vectors",
        type=Path,
        default=DEFAULT_VECTORS,
        help=f"committed JSON path (default: {DEFAULT_VECTORS})",
    )
    args = parser.parse_args(argv)
    if args.write and args.check:
        parser.error("choose one of --check / --write")

    try:
        generated = regenerate()
    except GeneratorError as exc:
        print(f"correspondence vector generation failed: {exc}", file=sys.stderr)
        return 1

    if args.write:
        args.vectors.write_text(dump(generated), encoding="utf-8", newline="")
        print(f"wrote {len(generated)} vectors to {args.vectors}")
        return 0

    try:
        committed = load_committed(args.vectors)
    except (OSError, json.JSONDecodeError, GeneratorError) as exc:
        print(
            f"correspondence vector check failed: could not read {args.vectors}: {exc}",
            file=sys.stderr,
        )
        return 1

    problems = compare(committed, generated)
    if problems:
        print(f"correspondence vector check FAILED ({len(problems)} problem(s)):", file=sys.stderr)
        for problem in problems:
            print(f"  - {problem}", file=sys.stderr)
        print(
            f"\nRun `python3 scripts/ci/{Path(__file__).name} --write` to regenerate "
            f"{args.vectors.name} if the Lean spec change is intentional.",
            file=sys.stderr,
        )
        return 1

    print(f"correspondence vector check passed: {len(generated)} vectors match {args.vectors}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
