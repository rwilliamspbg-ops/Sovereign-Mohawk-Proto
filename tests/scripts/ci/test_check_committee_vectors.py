#!/usr/bin/env python3
"""Negative-control tests for the committee-election vector drift gate.

Exercises ``scripts/ci/check_committee_vectors.py``'s pure parser/comparator
against the real committed ``proofs/committee_election_vectors.txt`` (without
invoking Lean unless the build cache is present), so tampered, missing, extra,
malformed, or internally inconsistent corpora are provably detected rather
than silently accepted.
"""

from __future__ import annotations

import importlib.util
import shutil
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_committee_vectors.py"
COMMITTED = REPO_ROOT / "proofs" / "committee_election_vectors.txt"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location(
        "check_committee_vectors_under_test", CHECKER
    )
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {CHECKER}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def lf(text: str) -> str:
    return text.replace("\r\n", "\n").replace("\r", "\n")


def split_blocks(text: str) -> tuple[str, list[str]]:
    """Split a corpus into (header, blocks); each block is CASE...RESULT."""
    lines = lf(text).splitlines()
    header: list[str] = []
    blocks: list[str] = []
    current: list[str] | None = None
    for line in lines:
        if line.startswith("CASE "):
            if current is not None:
                blocks.append("\n".join(current))
            current = [line]
        elif current is not None:
            current.append(line)
        else:
            header.append(line)
    if current is not None:
        blocks.append("\n".join(current))
    return "\n".join(header), blocks


def join_blocks(header: str, blocks: list[str]) -> str:
    return "\n".join([header, *blocks]) + "\n"


def replace_in_block(block: str, old: str, new: str) -> str:
    if old not in block:
        raise SystemExit(f"FAIL: fixture pattern not found: {old!r}")
    return block.replace(old, new, 1)


def main() -> int:
    module = load_module()

    check(COMMITTED.exists(), f"committed corpus exists at {COMMITTED}")
    committed_lf = lf(COMMITTED.read_text(encoding="utf-8"))
    cases = module.parse_corpus(committed_lf)
    check(len(cases) == 9, f"committed corpus parses to 9 cases (got {len(cases)})")
    check(
        len({case.id for case in cases}) == len(cases),
        "committed case IDs are unique",
    )
    code, problems = module.check_text(committed_lf, committed_lf)
    check(code == 0 and not problems, f"(a) matching corpus passes (got {code}, {problems})")

    # CRLF and LF must be treated as the same corpus.
    code, problems = module.check_text(COMMITTED.read_text(encoding="utf-8"), committed_lf)
    check(code == 0 and not problems, f"(b) CRLF committed vs LF generated passes (got {code})")

    header, blocks = split_blocks(committed_lf)
    check(len(blocks) == 9, f"(c) corpus splits into 9 blocks (got {len(blocks)})")

    # (d) a missing case is reported as missing.
    missing = join_blocks(header, blocks[:-1])
    code, problems = module.check_text(committed_lf, missing)
    check(code == 1, "(d) missing generated case exits non-zero")
    check(
        any("missing from generator output" in problem for problem in problems),
        "(d) failure names the missing case",
    )

    # (e) an extra case is reported as extra (rename the last block's ID).
    extra_block = blocks[-1].replace(
        "boundary_5of9_n9_t4", "boundary_5of9_n9_t4_copy"
    )
    code, problems = module.check_text(
        committed_lf, join_blocks(header, blocks + [extra_block])
    )
    check(code == 1, "(e) extra generated case exits non-zero")
    check(
        any("new case not in committed file" in problem for problem in problems),
        "(e) failure names the extra case",
    )

    # (f) a changed case (keys/result both valid, but different) is reported
    # as changed by compare().
    original = cases[-1]
    changed_keys = list(original.keys)
    first = changed_keys[0]
    new_score = bytearray(first.score)
    new_score[0] = (new_score[0] + 1) % 256
    changed_keys[0] = module.Key(node_id=first.node_id, score=bytes(new_score))
    probe = module.Case(
        original.id, original.target, tuple(changed_keys), module.OkResult(())
    )
    changed = module.Case(
        original.id,
        original.target,
        tuple(changed_keys),
        module.expected_result(probe),
    )
    problems = module.compare([changed], [original])
    check(
        any("changed" in problem and original.id in problem for problem in problems),
        f"(f) changed case is reported as changed (got {problems})",
    )

    # (g) a duplicate case ID is rejected.
    duplicate = join_blocks(header, blocks + [blocks[-1]])
    code, problems = module.check_text(duplicate, committed_lf)
    check(code == 1, "(g) duplicate case ID exits non-zero")
    check(
        any("duplicate case ID" in problem for problem in problems),
        "(g) failure reports the duplicate case ID",
    )

    # (h) a wrong declared key count is rejected.
    short_count = replace_in_block(blocks[-1], "CASE boundary_5of9_n9_t4 4 9", "CASE boundary_5of9_n9_t4 4 8")
    code, problems = module.check_text(
        join_blocks(header, blocks[:-1] + [short_count]), committed_lf
    )
    check(code == 1, "(h) wrong declared key count exits non-zero")
    check(
        any("too many keys" in problem for problem in problems),
        "(h) failure reports the key-count mismatch",
    )

    # (i) a missing RESULT is rejected.
    no_result = "\n".join(blocks[-1].splitlines()[:-1])
    code, problems = module.check_text(
        join_blocks(header, blocks[:-1] + [no_result]), committed_lf
    )
    check(code == 1, "(i) missing RESULT exits non-zero")
    check(
        any("has no RESULT line" in problem for problem in problems),
        "(i) failure reports the missing RESULT",
    )

    # (j) a byte outside 0..255 is rejected.
    block_lines = blocks[-1].splitlines()
    key_indices = [
        index
        for index, line in enumerate(block_lines)
        if not line.startswith(("CASE ", "RESULT "))
    ]
    last_key_tokens = block_lines[key_indices[-1]].split()
    last_key_tokens[-1] = "300"
    bad_byte = "\n".join(
        block_lines[:key_indices[-1]]
        + [" ".join(last_key_tokens)]
        + block_lines[key_indices[-1] + 1 :]
    )
    code, problems = module.check_text(
        join_blocks(header, blocks[:-1] + [bad_byte]), committed_lf
    )
    check(code == 1, "(j) out-of-range byte exits non-zero")
    check(
        any("out of range" in problem for problem in problems),
        "(j) failure reports the out-of-range byte",
    )

    # (k) an empty node ID is rejected.
    empty_id = replace_in_block(blocks[-1], "3 98 48 49 0 0", "0 98 48 49 0 0")
    code, problems = module.check_text(
        join_blocks(header, blocks[:-1] + [empty_id]), committed_lf
    )
    check(code == 1, "(k) empty node ID exits non-zero")
    check(
        any("empty node ID" in problem for problem in problems),
        "(k) failure reports the empty node ID",
    )

    # (l) a duplicated candidate ID with an adjusted key count is rejected.
    duplicated_key = blocks[-1].splitlines()
    # Insert a duplicate of the first key line and raise the declared count.
    first_key = next(line for line in duplicated_key if line.startswith("3 98 48 49"))
    duplicated_key.insert(1, first_key)
    duplicated_text = "\n".join(duplicated_key).replace(
        "CASE boundary_5of9_n9_t4 4 9", "CASE boundary_5of9_n9_t4 4 10"
    )
    code, problems = module.check_text(
        join_blocks(header, blocks[:-1] + [duplicated_text]), committed_lf
    )
    check(code == 1, "(l) duplicate candidate ID exits non-zero")
    check(
        any("duplicate node ID" in problem for problem in problems),
        "(l) failure reports the duplicate candidate ID",
    )

    # (m) an underQuorum count mismatch is rejected.
    bad_under = replace_in_block(
        blocks[3],
        "RESULT under_quorum_n3_t4 ERR underQuorum 3 4",
        "RESULT under_quorum_n3_t4 ERR underQuorum 4 4",
    )
    code, problems = module.check_text(
        join_blocks(header, blocks[:3] + [bad_under] + blocks[4:]), committed_lf
    )
    check(code == 1, "(m) underQuorum count mismatch exits non-zero")
    check(
        any("underQuorum valid count" in problem for problem in problems),
        "(m) failure reports the under-quorum count mismatch",
    )

    # (n) invalidTarget for a non-zero target is rejected.
    bad_zero = replace_in_block(blocks[7], "CASE zero_target 0 2", "CASE zero_target 1 2")
    code, problems = module.check_text(
        join_blocks(header, blocks[:7] + [bad_zero] + blocks[8:]), committed_lf
    )
    check(code == 1, "(n) invalidTarget with non-zero target exits non-zero")
    check(
        any("invalidTarget result but target is 1" in problem for problem in problems),
        "(n) failure reports the invalidTarget/target mismatch",
    )

    # (o) round-tripping through the renderer produces LF and still passes.
    rendered = module.render_corpus(cases)
    check("\r" not in rendered, "(o) renderer emits LF only")
    code, problems = module.check_text(rendered, committed_lf)
    check(code == 0 and not problems, f"(o) renderer round-trip passes (got {code}, {problems})")

    # (p) the real regenerated corpus matches when Lean and the build cache exist.
    if shutil.which("lake") and (REPO_ROOT / "proofs" / ".lake").exists():
        try:
            generated = module.regenerate(timeout=600)
        except module.GeneratorError as exc:
            print(f"  skip: (p) real regeneration unavailable: {exc}")
        else:
            code, problems = module.check(COMMITTED, generated)
            check(
                code == 0 and not problems,
                f"(p) regenerated corpus matches committed (got {code}, {problems})",
            )
    else:
        print("  skip: (p) real regeneration needs `lake` and proofs/.lake")

    print("\nAll committee-election vector drift-gate tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())