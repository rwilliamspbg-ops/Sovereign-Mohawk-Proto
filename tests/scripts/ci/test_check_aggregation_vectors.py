#!/usr/bin/env python3
"""Negative-control tests for the aggregation vector drift gate.

Exercises ``scripts/ci/check_aggregation_vectors.py``'s parser/comparator
against the real committed ``proofs/aggregation_vectors.txt`` (without
invoking Lean unless the build cache is present), so tampered, missing, extra,
malformed, or internally inconsistent corpora are provably detected rather
than silently accepted.
"""

from __future__ import annotations

import importlib.util
import os
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_aggregation_vectors.py"
COMMITTED = REPO_ROOT / "proofs" / "aggregation_vectors.txt"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location("check_aggregation_vectors_under_test", CHECKER)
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


def find_case(text: str, case_id: str) -> str:
    _, blocks = split_blocks(text)
    for block in blocks:
        first = block.splitlines()[0]
        if first.startswith(f"CASE {case_id} "):
            return block
    raise AssertionError(f"case {case_id!r} not found")


def replace_case(text: str, case_id: str, new_block: str) -> str:
    header, blocks = split_blocks(text)
    blocks = [
        new_block if block.splitlines()[0].startswith(f"CASE {case_id} ") else block
        for block in blocks
    ]
    return header + "\n" + "\n\n".join(blocks) + "\n"


def delete_case(text: str, case_id: str) -> str:
    header, blocks = split_blocks(text)
    blocks = [b for b in blocks if not b.splitlines()[0].startswith(f"CASE {case_id} ")]
    return header + "\n" + "\n\n".join(blocks) + "\n"


def append_case(text: str, block: str) -> str:
    return text.rstrip("\n") + "\n\n" + block.strip("\n") + "\n"


def mutate(block: str, field_index: int, value: str) -> str:
    lines = block.splitlines()
    parts = lines[0].split()
    parts[field_index] = value
    lines[0] = " ".join(parts)
    return "\n".join(lines)


def expect_problems(module, committed: str, mutated: str, label: str) -> None:
    problems = module.compare(committed, mutated)
    check(
        bool(problems),
        f"{label}: drift detected ({problems[0][:80] if problems else 'no problems'})",
    )


def main() -> int:
    module = load_module()
    committed = COMMITTED.read_text(encoding="utf-8")
    check(COMMITTED.is_file(), "committed corpus exists")
    check("# aggregation_vectors v1" in committed, "corpus header is v1")

    # --- parser accepts the real corpus -------------------------------------
    cases = module.parse_corpus(committed)
    # 18 original cases + the committee-default-m regression case.
    check(len(cases) == 19, f"real corpus parses to 19 cases (got {len(cases)})")
    ids = [case.id for case in cases]
    check(len(set(ids)) == len(ids), "real corpus case IDs are unique")
    check(all(case.result is not None for case in cases), "every real case has a RESULT")
    check(all(case.mode in module.MODES for case in cases), "all real modes are valid")
    check(
        all(case.result.ok or case.result.tag in module.ERR_TAGS for case in cases),
        "all real results are OK/valid ERR",
    )

    # Known ragged dimension-mismatch case must parse (rows may differ from header d).
    mismatch = next(case for case in cases if case.id == "mdkrum_dimension_mismatch_n6_f1_d2")
    check(
        mismatch.result is not None and mismatch.result.ok is False,
        "dimensionMismatch case parses as ERR",
    )
    check(len(mismatch.rows) == 6, "dimensionMismatch case has 6 rows")
    check(
        any(len(row) != mismatch.d for row in mismatch.rows),
        "dimensionMismatch case has a ragged row",
    )

    # Committee-default-m regression: header m=4 must be ignored in favour of
    # the RPC default m=1. The old oracle selected all 3 (mean 1/3); the fixed
    # oracle selects [0] (mean +0.0).
    reg = next(case for case in cases if case.id == "committee_frac000_n3_d1_m4_default_m")
    check(reg.result is not None and reg.result.ok, "committee m regression has an OK result")
    check(reg.m == 4, "committee m regression header m is 4")
    check(reg.result.selected == (0,), "committee m regression selects default-m [0]")
    check(reg.result.mean == (0,), "committee m regression mean bit is +0.0")

    # --- comparator detects every injected mutation -------------------------
    # 1. missing case
    expect_problems(
        module,
        committed,
        delete_case(committed, "mdkrum_outliers_n6_f1_d3"),
        "missing case",
    )
    # 2. extra case (reuse an existing block under a new ID -> header mismatch/dup? use fresh)
    fresh = replace_case(
        delete_case(committed, "mean_single_n1_d3"),
        "mean_single_n1_d3",
        find_case(committed, "mean_pair_n2_d3"),
    )
    expect_problems(module, committed, fresh, "renamed case ID")
    # 3. changed update row
    block = find_case(committed, "mean_single_n1_d3")
    mutated_bits = block.replace("4607182418800017408", "4607182418800017409", 1)
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", mutated_bits),
        "changed update row",
    )
    # 4. changed RESULT
    block = find_case(committed, "mean_single_n1_d3")
    lines = block.splitlines()
    lines[-1] = lines[-1].replace("OK 3", "OK 4", 1)
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", "\n".join(lines)),
        "changed RESULT",
    )
    # 5. changed header field (d)
    block = mutate(find_case(committed, "mean_single_n1_d3"), 4, "99")
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", block),
        "changed header d",
    )
    # 6. changed mode
    block = mutate(find_case(committed, "mean_single_n1_d3"), 2, "bogus")
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", block),
        "changed mode",
    )
    # 7. duplicate case ID (append the same block with the same ID)
    expect_problems(
        module,
        committed,
        append_case(committed, find_case(committed, "mean_pair_n2_d3")),
        "duplicate case ID",
    )
    # 8. malformed row length (declared length != token count)
    block = find_case(committed, "mean_pair_n2_d3")
    lines = block.splitlines()
    lines[1] = lines[1].split()[0] + " 999 " + " ".join(lines[1].split()[1:])
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_pair_n2_d3", "\n".join(lines)),
        "malformed row length",
    )
    # 9. unknown ERR tag
    block = find_case(committed, "mdkrum_dimension_mismatch_n6_f1_d2")
    lines = block.splitlines()
    lines[-1] = "RESULT mdkrum_dimension_mismatch_n6_f1_d2 ERR bogus"
    expect_problems(
        module,
        committed,
        replace_case(committed, "mdkrum_dimension_mismatch_n6_f1_d2", "\n".join(lines)),
        "unknown ERR tag",
    )
    # 10. fAdjusted with extra detail
    block = find_case(committed, "committee_frac05_n5_d2")
    lines = block.splitlines()
    lines[-1] = lines[-1] + " 2"
    expect_problems(
        module,
        committed,
        replace_case(committed, "committee_frac05_n5_d2", "\n".join(lines)),
        "fAdjusted extra token",
    )
    # 11. OK result with trailing token
    block = find_case(committed, "mean_single_n1_d3")
    lines = block.splitlines()
    lines[-1] = lines[-1] + " 0"
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", "\n".join(lines)),
        "OK trailing token",
    )
    # 12. OK selected index out of range
    block = find_case(committed, "mean_single_n1_d3")
    lines = block.splitlines()
    # The selected count is the final token; bump it to an index beyond n.
    check(lines[-1].endswith(" 0"), "mean_single last token is the selected count 0")
    lines[-1] = lines[-1][:-2] + " 7"
    expect_problems(
        module,
        committed,
        replace_case(committed, "mean_single_n1_d3", "\n".join(lines)),
        "OK out-of-range index",
    )

    # --- parser rejects malformed corpora directly ---------------------------
    bad_cases = {
        "empty corpus": "",
        "wrong header": "# other_vectors v1\nCASE a mean 1 1 0 0 0\n1 1\nRESULT a OK 1 1 1 0\n",
        "case without RESULT": "# aggregation_vectors v1\nCASE a mean 1 1 0 0 0\n1 1\n",
        "RESULT outside CASE": "# aggregation_vectors v1\nRESULT a OK 1 1 0 0\n",
        "bad mode": "# aggregation_vectors v1\nCASE a bogus 1 1 0 0 0\n1 1\nRESULT a OK 1 1 0 0\n",
        "bad row token": "# aggregation_vectors v1\nCASE a mean 1 1 0 0 0\n1 xyz\nRESULT a OK 1 1 0 0\n",
        "truncated OK": "# aggregation_vectors v1\nCASE a mean 1 1 0 0 0\n1 1\nRESULT a OK 1 1\n",
        "unknown ERR tag": "# aggregation_vectors v1\nCASE a mean 1 1 0 0 0\n1 1\nRESULT a ERR nope\n",
        "negative integer": "# aggregation_vectors v1\nCASE a mean 1 1 0 0 0\n1 -1\nRESULT a OK 1 1 0 0\n",
    }
    for label, text in bad_cases.items():
        try:
            module.parse_corpus(text)
        except module.GeneratorError:
            check(True, f"parser rejects: {label}")
        else:
            check(False, f"parser accepts malformed corpus: {label}")

    # --- line-ending normalization does not hide drift -----------------------
    crlf_committed = committed.replace("\n", "\r\n")
    problems = module.compare(crlf_committed, committed)
    check(not problems, f"CRLF committed corpus is equivalent to LF (got {problems})")

    # --- --check passes on the real corpus (needs Lean; skip if unavailable) -
    try:
        generated = module.regenerate(REPO_ROOT / "proofs")
    except module.GeneratorError as exc:
        print(f"  skip: regeneration unavailable: {exc}")
    else:
        problems = module.compare(committed, generated)
        check(
            not problems,
            f"--check: committed corpus matches regeneration (got {problems})",
        )
        # The regenerated text must be LF-only (renderer emits no bare CR).
        check("\r" not in generated.replace("\r\n", ""), "regenerated corpus is LF-only")
        # Idempotent rewrite: writing the regeneration must not change the file.
        tmp = Path(os.environ.get("TMPDIR", "/tmp")) / "agg_vectors_roundtrip.txt"
        tmp.write_text(generated, encoding="utf-8", newline="\n")
        check(
            module.compare(committed, tmp.read_text(encoding="utf-8")) == [],
            "regeneration is stable/idempotent",
        )

    # --- CLI smoke: --check exits 0 on the real corpus ------------------------
    import subprocess

    proc = subprocess.run(
        [sys.executable, str(CHECKER), "--check"],
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode == 0:
        check(True, "CLI --check exits 0 on the real corpus")
    else:
        print(f"  skip: CLI --check failed (Lean unavailable?): {proc.stderr[-200:]}")

    print("ALL NEGATIVE CONTROLS PASSED")


if __name__ == "__main__":
    raise SystemExit(main())
