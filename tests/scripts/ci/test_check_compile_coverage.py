#!/usr/bin/env python3
"""Regression tests for the Lean compile-coverage gate.

Each fixture is a minimal fake Lean tree built in a temporary directory: an
entry module under ``proofs/``, a few ``.lean`` files, and a quarantine/runner
manifest. The gate is then run against that tree with ``--repo-root`` so the
fixture never touches the real repository.

(a) clean tree where every file is imported                 -> exit 0
(b) unimported file under a root, not in the manifest       -> exit 1, names the file
(c) quarantined file that is imported                       -> exit 1
(d) manifest problems (missing entry, missing manifest, dangling entry, malformed JSON) -> exit 1
(e) runner entry with an empty ci_command                   -> exit 1 (and the positive control)
(f) the real repository                                     -> exit 0, 4 quarantined + 3 runners

Run with: python3 tests/scripts/ci/test_check_compile_coverage.py
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
import tempfile
from collections.abc import Sequence
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_compile_coverage.py"
MANIFEST_REL = "proofs/quarantined/manifest.json"

REAL_QUARANTINED = (
    "proofs/quarantined/Theorem2RDP_GaussianRDP.lean",
    "proofs/quarantined/Theorem2RDP_MomentAccountant.lean",
    "proofs/quarantined/AffinePointGroupLaws.lean",
    "proofs/quarantined/DescentInequalityFiltered.lean",
)
REAL_RUNNER = "proofs/LeanFormalization/Ed25519Test.lean"
AGGREGATION_ORACLE_RUNNER = "proofs/LeanFormalization/AggregationOracle.lean"
COMMITTEE_ELECTION_PATH_RUNNER = "proofs/Refinement/CommitteeElectionPathProbe.lean"


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def write(root: Path, relative: str, text: str) -> Path:
    path = root / relative
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")
    return path


def manifest_entry(
    path: str, kind: str, reason: str = "test reason", **extra: object
) -> dict[str, object]:
    entry: dict[str, object] = {"path": path, "kind": kind, "reason": reason, "added": "2026-12-17"}
    entry.update(extra)
    return entry


def write_manifest(root: Path, entries: Sequence[dict[str, object]]) -> Path:
    payload = json.dumps({"version": 1, "entries": list(entries)}, indent=2)
    return write(root, MANIFEST_REL, payload + "\n")


def make_tree(root: Path, lean_files: dict[str, str], entries: Sequence[dict[str, object]]) -> Path:
    """Create a fake repository with the given Lean files and manifest."""
    root.mkdir(parents=True, exist_ok=True)
    for relative, text in lean_files.items():
        write(root, relative, text)
    write_manifest(root, entries)
    return root


def run_gate(script: Path, repo_root: Path, *arguments: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(script), "--repo-root", str(repo_root), *arguments],
        check=False,
        capture_output=True,
        text=True,
    )


def gate_json(script: Path, repo_root: Path, *arguments: str) -> dict[str, object]:
    """Run the gate with --json and parse its report."""
    return json.loads(run_gate(script, repo_root, *arguments, "--json").stdout)


def clean_tree(root: Path, *, extra_files: dict[str, str] | None = None) -> Path:
    """A tree whose entry imports A and B; C (if given) stays unimported."""
    lean_files = {
        "proofs/LeanFormalization.lean": "import LeanFormalization.A\nimport LeanFormalization.B\n",
        "proofs/LeanFormalization/A.lean": "import Mathlib\n",
        "proofs/LeanFormalization/B.lean": "import Mathlib\n",
    }
    lean_files.update(extra_files or {})
    return make_tree(root, lean_files, [])


def test_a_clean_tree_all_imported(script: Path) -> None:
    print("(a) clean tree where every file is imported")
    with tempfile.TemporaryDirectory() as tmp:
        root = clean_tree(Path(tmp))
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 0, f"exit 0 (got {proc.returncode})")
        check("OK:" in proc.stdout, "prints an OK verdict")
        report = gate_json(script, root, "--root", "proofs/LeanFormalization")
        check(report["totals"]["files_under_roots"] == 2, "reports the 2 root files (A and B)")
        check(report["totals"]["reachable"] == 2, "reports both as reachable")
        check(report["violations"] == [], "reports no violations")


def test_b_unimported_file_not_manifested(script: Path) -> None:
    print("(b) unimported file under a root and not in the manifest")
    with tempfile.TemporaryDirectory() as tmp:
        root = clean_tree(
            Path(tmp),
            extra_files={"proofs/LeanFormalization/C.lean": "import Mathlib\n"},
        )
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"exit 1 (got {proc.returncode})")
        check("LeanFormalization/C.lean" in proc.stdout, "message names the unimported file")
        check("fix:" in proc.stdout, "message includes a suggested fix line")
        check("unimported_file" in proc.stdout, "message includes the violation code")
        report = gate_json(script, root, "--root", "proofs/LeanFormalization")
        check(report["ok"] is False, "JSON report says ok=false")
        check(
            report["unreachable_files"] == ["proofs/LeanFormalization/C.lean"],
            "JSON report lists the unreachable file",
        )


def test_c_quarantined_file_that_is_imported(script: Path) -> None:
    print("(c) quarantined file that is imported")
    with tempfile.TemporaryDirectory() as tmp:
        root = make_tree(
            Path(tmp),
            {
                "proofs/LeanFormalization.lean": (
                    "import LeanFormalization.A\nimport LeanFormalization.C\n"
                ),
                "proofs/LeanFormalization/A.lean": "import Mathlib\n",
                "proofs/LeanFormalization/C.lean": "import Mathlib\n",
            },
            [manifest_entry("proofs/LeanFormalization/C.lean", "quarantined", "draft I abandoned")],
        )
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"exit 1 (got {proc.returncode})")
        check(
            "manifest_entry_reachable" in proc.stdout,
            "message reports the reachable manifest entry",
        )
        check("LeanFormalization/C.lean" in proc.stdout, "message names the imported draft")
        report = gate_json(script, root, "--root", "proofs/LeanFormalization")
        check(
            any(v["code"] == "manifest_entry_reachable" for v in report["violations"]),
            "JSON report flags the reachable manifest entry",
        )


def test_d_manifest_entry_errors(script: Path) -> None:
    print("(d) manifest problems: missing entry, missing manifest, dangling entry, malformed JSON")
    with tempfile.TemporaryDirectory() as tmp:
        root = clean_tree(
            Path(tmp),
            extra_files={"proofs/LeanFormalization/C.lean": "import Mathlib\n"},
        )
        # 0. manifest exists but omits the unimported file.
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"manifest missing an entry exits 1 (got {proc.returncode})")
        check("LeanFormalization/C.lean" in proc.stdout, "message names the unmanifested file")

        # 1. manifest missing entirely.
        (root / MANIFEST_REL).unlink()
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"missing manifest exits 1 (got {proc.returncode})")
        check("missing_manifest" in proc.stdout, "message reports the missing manifest")
        check("fix:" in proc.stdout, "missing manifest includes a suggested fix line")

        # 2. entry points at a file that does not exist.
        write_manifest(
            root, [manifest_entry("proofs/LeanFormalization/DoesNotExist.lean", "quarantined")]
        )
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"dangling entry exits 1 (got {proc.returncode})")
        check("DoesNotExist.lean" in proc.stdout, "message names the missing entry target")
        check("manifest_entry_missing_file" in proc.stdout, "message reports the dangling entry")

        # 3. malformed JSON.
        write(root, MANIFEST_REL, '{"entries": [ , }\n')
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"malformed JSON exits 1 (got {proc.returncode})")
        check("malformed_manifest" in proc.stdout, "message reports malformed JSON")


def test_e_runner_requires_ci_command(script: Path) -> None:
    print("(e) runner entry with an empty ci_command")
    with tempfile.TemporaryDirectory() as tmp:
        root = clean_tree(
            Path(tmp),
            extra_files={"proofs/LeanFormalization/C.lean": "import Mathlib\n"},
        )
        entries = [
            manifest_entry(
                "proofs/LeanFormalization/C.lean",
                "runner",
                "kept out of the build",
                ci_command="",
            )
        ]
        write_manifest(root, entries)
        proc = run_gate(script, root, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 1, f"exit 1 (got {proc.returncode})")
        check("runner_missing_ci_command" in proc.stdout, "message reports the missing ci_command")
        check("LeanFormalization/C.lean" in proc.stdout, "message names the runner file")

        # Positive control: a runner with a real ci_command and an unimported file is fine.
        good = clean_tree(
            Path(tmp) / "good", extra_files={"proofs/LeanFormalization/C.lean": "import Mathlib\n"}
        )
        write_manifest(
            good,
            [
                manifest_entry(
                    "proofs/LeanFormalization/C.lean",
                    "runner",
                    "deliberately unimported assertion-bearing runner",
                    ci_command="lake env lean --run LeanFormalization/C.lean",
                )
            ],
        )
        proc = run_gate(script, good, "--root", "proofs/LeanFormalization")
        check(proc.returncode == 0, f"runner with a ci_command exits 0 (got {proc.returncode})")
        check("runner files:" in proc.stdout, "report lists the runner explicitly")


def test_f_real_repo(script: Path, repo_root: Path) -> None:
    print("(f) real repository")
    proc = run_gate(script, repo_root, "--json")
    check(proc.returncode == 0, f"real repo exits 0 (got {proc.returncode})")
    if proc.returncode != 0:
        print(proc.stdout)
        print(proc.stderr, file=sys.stderr)
        return

    report = json.loads(proc.stdout)
    check(report["ok"] is True, "JSON report says ok=true")
    check(report["violations"] == [], "JSON report has no violations")

    totals = report["totals"]
    check(
        totals["quarantined"] == 4, f"reports 4 quarantined entries (got {totals['quarantined']})"
    )
    check(totals["runners"] == 4, f"reports 4 runner entries (got {totals['runners']})")
    check(
        "proofs/LeanFormalization/AggregationOracle.lean" in report["runner_files"],
        "the aggregation oracle is a runner entry",
    )
    check(
        set(report["quarantined_files"]) == set(REAL_QUARANTINED),
        "quarantined files are exactly the four documented drafts",
    )
    check(
        set(report["runner_files"])
        == {
            REAL_RUNNER,
            AGGREGATION_ORACLE_RUNNER,
            COMMITTEE_ELECTION_PATH_RUNNER,
            "proofs/LeanFormalization/Anchor/VectorsMain.lean",
        },
        "runner files are Ed25519Test.lean, the aggregation oracle, the path probe, and the vector CLI runner",
    )
    check(
        not (set(report["quarantined_files"]) & set(report["runner_files"])),
        "no file is both quarantined and a runner",
    )

    # The manifest itself must carry exactly these seven entries.
    manifest = json.loads((repo_root / MANIFEST_REL).read_text(encoding="utf-8"))
    entries = manifest["entries"] if isinstance(manifest, dict) else manifest
    check(len(entries) == 8, f"manifest has exactly 8 entries (got {len(entries)})")
    check(
        {entry["path"] for entry in entries}
        == set(REAL_QUARANTINED)
        | {
            REAL_RUNNER,
            AGGREGATION_ORACLE_RUNNER,
            COMMITTEE_ELECTION_PATH_RUNNER,
            "proofs/LeanFormalization/Anchor/VectorsMain.lean",
        },
        "manifest paths match the four drafts plus all four runners",
    )
    check(
        all(
            entry["kind"] == "quarantined" for entry in entries if entry["path"] in REAL_QUARANTINED
        ),
        "all four drafts are kind=quarantined",
    )
    for runner_path in (
        REAL_RUNNER,
        AGGREGATION_ORACLE_RUNNER,
        COMMITTEE_ELECTION_PATH_RUNNER,
        "proofs/LeanFormalization/Anchor/VectorsMain.lean",
    ):
        runner = next(entry for entry in entries if entry["path"] == runner_path)
        check(runner["kind"] == "runner", f"{runner_path} is kind=runner")
        check(
            bool(runner.get("ci_command", "").strip()),
            f"runner {runner_path} carries a ci_command",
        )
    check(
        all(entry.get("added") in {"2026-12-17", "2026-12-23", "2026-12-24"} for entry in entries),
        "every entry records a known added date",
    )
    check(
        all(bool(entry.get("reason", "").strip()) for entry in entries),
        "every entry has a non-empty reason",
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--repo-root",
        type=Path,
        default=None,
        help="repository root holding scripts/ci/check_compile_coverage.py "
        f"(default: auto-detected from this file, currently {REPO_ROOT})",
    )
    parser.add_argument(
        "--gate",
        type=Path,
        default=None,
        help="path to the gate script (default: <repo-root>/scripts/ci/check_compile_coverage.py)",
    )
    args = parser.parse_args()

    repo_root = (args.repo_root or REPO_ROOT).resolve()
    script = (args.gate or repo_root / "scripts" / "ci" / "check_compile_coverage.py").resolve()
    print("compile coverage gate tests")
    check(script.is_file(), f"gate script exists: {script}")
    check(repo_root.is_dir(), f"repo root exists: {repo_root}")
    test_a_clean_tree_all_imported(script)
    test_b_unimported_file_not_manifested(script)
    test_c_quarantined_file_that_is_imported(script)
    test_d_manifest_entry_errors(script)
    test_e_runner_requires_ci_command(script)
    test_f_real_repo(script, repo_root)
    print("compile coverage gate tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
