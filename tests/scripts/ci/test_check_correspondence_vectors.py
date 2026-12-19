#!/usr/bin/env python3
"""Negative-control tests for the correspondence-vector drift gate.

Exercises ``scripts/ci/check_correspondence_vectors.py``'s pure logic and its
``check`` entry point against the real committed
``proofs/correspondence_vectors.json`` (without invoking Lean), so a tampered,
missing, or extra vector is provably detected rather than silently accepted.
"""

from __future__ import annotations

import importlib.util
import json
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_correspondence_vectors.py"
COMMITTED = REPO_ROOT / "proofs" / "correspondence_vectors.json"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location(
        "check_correspondence_vectors_under_test", CHECKER
    )
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {CHECKER}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def write_json(path: Path, payload: object) -> None:
    path.write_text(json.dumps(payload, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def tsv_of(vectors: dict[str, str]) -> str:
    return "".join(f"{key}\t{value}\n" for key, value in vectors.items())


def main() -> int:
    module = load_module()

    check(COMMITTED.exists(), f"committed vectors exist at {COMMITTED}")
    committed = json.loads(COMMITTED.read_text(encoding="utf-8"))
    check(
        isinstance(committed, dict) and bool(committed), "committed vectors is a non-empty object"
    )
    check(
        all(isinstance(k, str) and isinstance(v, str) for k, v in committed.items()),
        "committed vectors maps string keys to string values",
    )

    tsv = tsv_of(committed)

    # (a) parse_tsv round-trips a tsv synthesized from the committed JSON.
    check(module.parse_tsv(tsv) == committed, "(a) parse_tsv round-trips the committed JSON")

    # (b) parse_tsv rejects malformed input (no tab, too many tabs, empty).
    for bad in ["novalue\n", "a\tb\tc\n", "\n"]:
        try:
            module.parse_tsv(bad)
        except module.GeneratorError:
            continue
        raise SystemExit(f"FAIL: (b) parse_tsv accepted malformed input {bad!r}")
    check(True, "(b) parse_tsv rejects malformed lines")

    # (c) check() passes when the generated tsv matches the committed JSON.
    code, problems = module.check(COMMITTED, tsv)
    check(
        code == 0 and not problems, f"(c) check() passes on a matching tsv (got {code}, {problems})"
    )

    with tempfile.TemporaryDirectory(prefix="ccv-test-") as tmp:
        tmpdir = Path(tmp)
        key = sorted(committed)[0]
        original = committed[key]

        # (d) tampered committed value -> non-zero, names the key.
        tampered = dict(committed)
        tampered[key] = original + "0"
        tampered_path = tmpdir / "tampered.json"
        write_json(tampered_path, tampered)
        code, problems = module.check(tampered_path, tsv)
        check(code == 1, "(d) tampered committed value exits non-zero")
        check(any(key in problem for problem in problems), f"(d) failure names key {key!r}")
        check(
            any(original in problem for problem in problems),
            "(d) failure shows the committed value",
        )

        # (e) a vector missing from the committed file -> non-zero.
        missing = {k: v for k, v in committed.items() if k != key}
        missing_path = tmpdir / "missing.json"
        write_json(missing_path, missing)
        code, problems = module.check(missing_path, tsv)
        check(code == 1, "(e) missing committed vector exits non-zero")
        check(
            any("new vector not in committed file" in problem for problem in problems),
            "(e) failure says the vector is absent from the committed file",
        )

        # (f) a generated vector absent from the committed file -> non-zero.
        extra_tsv = tsv + "unexpected.vector\t1\n"
        code, problems = module.check(COMMITTED, extra_tsv)
        check(code == 1, "(f) extra generated vector exits non-zero")
        check(
            any("new vector not in committed file" in problem for problem in problems),
            "(f) failure names the unexpected vector",
        )

    # (g) compare() reports missing, extra, and changed keys independently.
    problems = module.compare({"a": "1", "b": "2"}, {"a": "1", "c": "3"})
    check(
        any("missing from generator output: b" in problem for problem in problems),
        "(g) compare() reports a missing key",
    )
    check(
        any("new vector not in committed file: c" in problem for problem in problems),
        "(g) compare() reports an extra key",
    )
    problems = module.compare({"a": "1"}, {"a": "2"})
    check(
        problems == ["a: committed '1' != generated '2'"], "(g) compare() reports a changed value"
    )

    print("\nAll correspondence-vector drift-gate tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
