#!/usr/bin/env python3
"""Negative-control tests for the committee-election oracle staleness gate.

Exercises ``scripts/ci/check_committee_oracle_staleness.py`` against throw-away
fixtures that copy the real scope files, so a tampered, missing, extra, or
stale fingerprint is provably detected rather than silently accepted. The
fixtures are built in temp dirs and never modify the repository; the only
tests that touch the real tree are the read-only consistency check and, when
the Lean build is present, the real regeneration/probe runs.

Cases:
  (a) clean fixture passes, with a well-formed JSON report
  (b) comment-only oracle change (corpus byte-identical) is caught
  (c) axiom file change is caught
  (d) toolchain change is caught
  (e) lakefile change is caught
  (f) dependency lock (lake-manifest.json) change is caught
  (g) corpus change without a fingerprint refresh is caught
  (h) fingerprint without the axiom entry (partial refresh) is caught
  (i) extra fingerprint entry outside the scope is caught
  (j) missing scope file on disk is caught
  (k) unreferenced extra file leaves the fingerprint unchanged (scope limit)
  (l) malformed JSON fingerprint is caught
  (m) missing fingerprint file is caught
  (n) wrong fingerprint schema is caught
  (o) malformed files entry is caught
  (p) CRLF/LF corpus equivalence passes
  (q) absolute/MSYS path arguments pass (Windows)
  (r) real regeneration/probe when the Lean build is present
  (s) real tree matches the committed fingerprint
  (t) --write refuses without a built proofs/.lake (fails fast)

Run: python3 tests/scripts/ci/test_check_committee_oracle_staleness.py
"""

from __future__ import annotations

import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_committee_oracle_staleness.py"
VECTORS_CHECKER = REPO_ROOT / "scripts" / "ci" / "check_committee_vectors.py"
PROBE_CHECKER = REPO_ROOT / "scripts" / "ci" / "probe_committee_axioms.py"
FINGERPRINT_NAME = "committee_oracle_fingerprint.json"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def skip(message: str) -> None:
    print(f"  skip: {message}")


def load_module():
    spec = importlib.util.spec_from_file_location("staleness_under_test", CHECKER)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {CHECKER}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


MODULE = load_module()


def run_gate(
    repo: Path,
    fingerprint: Path,
    *extra: str,
) -> subprocess.CompletedProcess:
    return subprocess.run(
        [
            sys.executable,
            str(CHECKER),
            "--repo",
            str(repo),
            "--fingerprint",
            str(fingerprint),
            *extra,
        ],
        check=False,
        capture_output=True,
        text=True,
    )


def expect_failure(
    name: str,
    proc: subprocess.CompletedProcess,
    *needles: str,
) -> None:
    output = proc.stdout + proc.stderr
    check(proc.returncode != 0, f"({name}) gate exits non-zero (got {proc.returncode})")
    for needle in needles:
        check(
            needle.lower() in output.lower(),
            f"({name}) failure reports {needle!r}",
        )


def expect_success(
    name: str,
    proc: subprocess.CompletedProcess,
    *needles: str,
) -> None:
    output = proc.stdout + proc.stderr
    check(
        proc.returncode == 0, f"({name}) gate exits zero (got {proc.returncode}): {output[-800:]}"
    )
    for needle in needles:
        check(
            needle.lower() in output.lower(),
            f"({name}) output reports {needle!r}",
        )


def build_fixture(root: Path, *, corpus_lf: bool = False) -> tuple[Path, Path]:
    """Copy the real scope files into ``root`` and commit a fresh fingerprint."""
    proofs = root / "proofs"
    proofs.mkdir(parents=True, exist_ok=True)
    for relative in MODULE.SCOPE:
        source = REPO_ROOT / relative
        data = source.read_bytes()
        if relative == MODULE.CORPUS and corpus_lf:
            data = data.replace(b"\r\n", b"\n")
        destination = root / relative
        destination.parent.mkdir(parents=True, exist_ok=True)
        destination.write_bytes(data)
    fingerprint = proofs / FINGERPRINT_NAME
    MODULE.write_fingerprint(MODULE.compute_fingerprint(root), fingerprint)
    return root, fingerprint


def patch_bytes(path: Path, old: bytes, new: bytes) -> None:
    data = path.read_bytes()
    if old not in data:
        raise AssertionError(f"fixture pattern not found in {path}: {old[:80]!r}")
    path.write_bytes(data.replace(old, new, 1))


def bump_corpus_score(corpus: Path) -> None:
    """Change one key score in the first case, keeping the grammar intact."""
    lines = corpus.read_bytes().splitlines(keepends=True)
    for index, line in enumerate(lines):
        if line.startswith(b"CASE "):
            key = lines[index + 1]
            tokens = key.split()
            tokens[-1] = str(int(tokens[-1]) + 1).encode()
            rebuilt = b" ".join(tokens) + key[len(b" ".join(tokens)) :]
            lines[index + 1] = rebuilt
            break
    else:
        raise AssertionError("fixture corpus has no CASE line")
    corpus.write_bytes(b"".join(lines))


def rewrite_json(path: Path, mutator) -> None:
    data = json.loads(path.read_text(encoding="utf-8"))
    mutator(data)
    path.write_text(json.dumps(data, indent=2, sort_keys=True) + "\n", encoding="utf-8")


def main() -> int:
    with tempfile.TemporaryDirectory(prefix="oracle-staleness-") as tmp:
        tmp_path = Path(tmp)

        # (a) clean fixture passes, with a well-formed JSON report.
        repo, fingerprint = build_fixture(tmp_path / "a")
        report_path = tmp_path / "a" / "report.json"
        proc = run_gate(repo, fingerprint, "--json", str(report_path))
        expect_success("(a)", proc, "fingerprint is current", "9 corpus cases")
        report = json.loads(report_path.read_text(encoding="utf-8"))
        check(report["ok"] is True, "(a) report ok=true")
        check(report["scope_file_count"] == 7, "(a) report covers 7 scope files")
        check(report["corpus_cases"] == 9, "(a) report counts 9 corpus cases")
        check(
            len(report["aggregate_sha256"]) == 64,
            "(a) report carries a 64-hex aggregate",
        )

        # (b) comment-only oracle change: the corpus is byte-identical, but the
        # fingerprint must still catch it (the gap the vector gate alone leaves).
        repo, fingerprint = build_fixture(tmp_path / "b")
        corpus_before = (repo / MODULE.CORPUS).read_bytes()
        patch_bytes(
            repo / "proofs/LeanFormalization/CommitteeElectionOracle.lean",
            b"/-- Length of the SHA-256 score prefix. -/",
            b"/-- Length of the SHA-256 score prefix (fixture edit). -/",
        )
        check(
            (repo / MODULE.CORPUS).read_bytes() == corpus_before,
            "(b) corpus is byte-identical after the oracle comment change",
        )
        proc = run_gate(repo, fingerprint)
        expect_failure(
            "(b)",
            proc,
            "CommitteeElectionOracle.lean",
            "--write",
        )

        # (c) axiom file change.
        repo, fingerprint = build_fixture(tmp_path / "c")
        patch_bytes(
            repo / "proofs/CommitteeElectionOracleAxioms.lean",
            b"#print axioms CommitteeElectionOracle.selectCommittee_ok",
            b"#print axioms CommitteeElectionOracle.selectCommittee_ok\n"
            b"#print axioms CommitteeElectionOracle.selectedIDs_length",
        )
        proc = run_gate(repo, fingerprint)
        expect_failure("(c)", proc, "CommitteeElectionOracleAxioms.lean", "--write")

        # (d) toolchain change.
        repo, fingerprint = build_fixture(tmp_path / "d")
        patch_bytes(repo / "proofs/lean-toolchain", b"v4.30.0-rc2", b"v4.30.0-rc3")
        proc = run_gate(repo, fingerprint)
        expect_failure("(d)", proc, "proofs/lean-toolchain", "--write")

        # (e) lakefile change.
        repo, fingerprint = build_fixture(tmp_path / "e")
        with (repo / "proofs/lakefile.lean").open("ab") as handle:
            handle.write(b"\n# fixture edit\n")
        proc = run_gate(repo, fingerprint)
        expect_failure("(e)", proc, "proofs/lakefile.lean", "--write")

        # (f) dependency lock change (mathlib revision).
        repo, fingerprint = build_fixture(tmp_path / "f")
        patch_bytes(
            repo / "proofs/lake-manifest.json",
            b"5450b53e5ddc75d46418fabb605edbf36bd0beb6",
            b"5450b53e5ddc75d46418fabb605edbf36bd0beb5",
        )
        proc = run_gate(repo, fingerprint)
        expect_failure("(f)", proc, "proofs/lake-manifest.json", "--write")

        # (g) corpus change without a fingerprint refresh.
        repo, fingerprint = build_fixture(tmp_path / "g")
        bump_corpus_score(repo / MODULE.CORPUS)
        proc = run_gate(repo, fingerprint)
        expect_failure(
            "(g)",
            proc,
            "committee_election_vectors.txt",
            "--write",
        )

        # (h) partial refresh: fingerprint without the axiom file entry.
        repo, fingerprint = build_fixture(tmp_path / "h")

        def drop_axiom(data: dict) -> None:
            data["files"] = [
                entry
                for entry in data["files"]
                if entry["path"] != "proofs/CommitteeElectionOracleAxioms.lean"
            ]

        rewrite_json(fingerprint, drop_axiom)
        proc = run_gate(repo, fingerprint)
        expect_failure(
            "(h)", proc, "missing from the fingerprint", "CommitteeElectionOracleAxioms.lean"
        )

        # (i) extra fingerprint entry outside the scope.
        repo, fingerprint = build_fixture(tmp_path / "i")

        def add_extra(data: dict) -> None:
            data["files"].append(
                {"path": "proofs/NotOracleRelevant.lean", "sha256": "0" * 64, "bytes": 0}
            )

        rewrite_json(fingerprint, add_extra)
        proc = run_gate(repo, fingerprint)
        expect_failure("(i)", proc, "outside the oracle scope", "NotOracleRelevant.lean")

        # (j) missing scope file on disk.
        repo, fingerprint = build_fixture(tmp_path / "j")
        (repo / "proofs/lean-toolchain").unlink()
        proc = run_gate(repo, fingerprint)
        expect_failure(
            "(j)", proc, "missing or unreadable oracle-relevant file", "proofs/lean-toolchain"
        )

        # (k) unreferenced extra file does not change the fingerprint (scope is
        # explicit and reviewed; the oracle file hash covers new imports).
        repo, fingerprint = build_fixture(tmp_path / "k")
        (repo / "proofs/LeanFormalization").mkdir(exist_ok=True)
        (repo / "proofs/LeanFormalization/NotImported.lean").write_bytes(b"-- not imported\n")
        proc = run_gate(repo, fingerprint)
        expect_success("(k)", proc, "fingerprint is current")

        # (l) malformed JSON fingerprint.
        repo, fingerprint = build_fixture(tmp_path / "l")
        fingerprint.write_text("{not json", encoding="utf-8")
        proc = run_gate(repo, fingerprint)
        expect_failure("(l)", proc, "not valid JSON")

        # (m) missing fingerprint file.
        repo, fingerprint = build_fixture(tmp_path / "m")
        fingerprint.unlink()
        proc = run_gate(repo, fingerprint)
        expect_failure("(m)", proc, "no committed oracle fingerprint", "--write")

        # (n) wrong fingerprint schema.
        repo, fingerprint = build_fixture(tmp_path / "n")

        def wrong_schema(data: dict) -> None:
            data["schema"] = "committee-oracle-staleness/v0"

        rewrite_json(fingerprint, wrong_schema)
        proc = run_gate(repo, fingerprint)
        expect_failure("(n)", proc, "schema")

        # (o) malformed files entry (missing sha256).
        repo, fingerprint = build_fixture(tmp_path / "o")

        def bad_entry(data: dict) -> None:
            data["files"][0] = {"path": "proofs/lean-toolchain"}

        rewrite_json(fingerprint, bad_entry)
        proc = run_gate(repo, fingerprint)
        expect_failure("(o)", proc, "malformed files entry")

        # (p) CRLF/LF corpus equivalence: fingerprint from CRLF, check with LF.
        repo, fingerprint = build_fixture(tmp_path / "p", corpus_lf=False)
        (repo / MODULE.CORPUS).write_bytes(
            (repo / MODULE.CORPUS).read_bytes().replace(b"\r\n", b"\n")
        )
        proc = run_gate(repo, fingerprint)
        expect_success("(p)", proc, "fingerprint is current")

        # (q) absolute/MSYS path arguments (Windows only).
        if os.name == "nt":
            repo, fingerprint = build_fixture(tmp_path / "q")

            def to_msys(path: Path) -> str:
                text = str(path).replace("\\", "/")
                if len(text) > 2 and text[1] == ":":
                    return "/" + text[0].lower() + text[2:]
                return text

            proc = run_gate(to_msys(repo), to_msys(fingerprint))
            expect_success("(q)", proc, "fingerprint is current")
        else:
            skip("(q) MSYS path normalization is Windows-only")

        # (r) real regeneration/probe when the Lean build is present.
        lean_build = (REPO_ROOT / "proofs" / ".lake" / "build").exists()
        if shutil.which("lake") and lean_build:
            vectors = subprocess.run(
                [sys.executable, str(VECTORS_CHECKER), "--check"],
                check=False,
                capture_output=True,
                text=True,
            )
            check(
                vectors.returncode == 0,
                f"(r) real vector regeneration passes: {vectors.stdout[-300:]}{vectors.stderr[-300:]}",
            )
            probe_json = tmp_path / "probe.json"
            probe = subprocess.run(
                [
                    sys.executable,
                    str(PROBE_CHECKER),
                    "--json",
                    str(probe_json),
                ],
                check=False,
                capture_output=True,
                text=True,
            )
            check(
                probe.returncode == 0,
                f"(r) real axiom probe passes: {probe.stdout[-300:]}{probe.stderr[-300:]}",
            )
            real = run_gate(REPO_ROOT, REPO_ROOT / "proofs" / FINGERPRINT_NAME)
            expect_success("(r)", real, "fingerprint is current")
        else:
            skip("(r) real regeneration/probe needs `lake` and proofs/.lake/build")

        # (s) real tree matches the committed fingerprint (no Lean needed).
        real = run_gate(REPO_ROOT, REPO_ROOT / "proofs" / FINGERPRINT_NAME)
        expect_success("(s)", real, "fingerprint is current")
        committed = json.loads(
            (REPO_ROOT / "proofs" / FINGERPRINT_NAME).read_text(encoding="utf-8")
        )
        check(len(committed["files"]) == 7, "(s) committed fingerprint lists 7 files")
        check(committed["corpus"]["cases"] == 9, "(s) committed fingerprint counts 9 corpus cases")

        # (t) --write refuses without a built proofs/.lake (fails fast).
        if not lean_build:
            write_proc = subprocess.run(
                [
                    sys.executable,
                    str(CHECKER),
                    "--repo",
                    str(REPO_ROOT),
                    "--fingerprint",
                    str(REPO_ROOT / "proofs" / FINGERPRINT_NAME),
                    "--write",
                ],
                check=False,
                capture_output=True,
                text=True,
            )
            expect_failure("(t)", write_proc, "proofs/.lake/build is absent", "--write")
        else:
            skip("(t) --write idempotence needs a built proofs/.lake (not mutated here)")

    print("\nAll committee-election oracle staleness-gate tests passed.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
