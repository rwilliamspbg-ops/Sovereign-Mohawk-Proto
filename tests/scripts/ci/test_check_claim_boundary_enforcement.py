#!/usr/bin/env python3
"""Regression tests for scripts/ci/check_claim_boundary_enforcement.py.

The gate is a composition guard: it must pass on a consistent tree and fail on
each single-drift case -- a stale frozen row count, a hand-edited generated
boundary, a theorem-claim status/manifest/Lean-module/runtime-target drift, a
citation without its scope caveat, a stale hand-written count marker, a retired
row-15 witness re-presented as current, a reverted row-7 status, a stale
toolchain-trust count, or ZK/float figures that no longer match their
artifacts.

The fixture mirrors the repo layout the gate composes (scripts, matrix, claims,
manifest, taxonomy, v1 frozen at 51 rows while the live matrix/boundary may be
ahead (currently 62), generated boundary regenerated, README/scope markers,
hardlinked immutable Lean and script trees, and a git index for the citation
gate).  The fixture preserves v1's frozen count; it does not align v1 to the
live matrix.  Every negative case
mutates a restored throwaway fixture under a temp directory, so the real tree
is never modified.  Run standalone:

    python3 tests/scripts/ci/test_check_claim_boundary_enforcement.py
"""

from __future__ import annotations

import importlib.util
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Callable
from pathlib import Path

REAL = Path(__file__).resolve().parents[3]
FROZEN_V1_ROW_COUNT = 51  # docs/CLAIM_BOUNDARY_V1.md is frozen at this row count
GATE = REAL / "scripts" / "ci" / "check_claim_boundary_enforcement.py"
GENERATOR = REAL / "scripts" / "ci" / "generate_formal_claim_boundary.py"

_SPEC = importlib.util.spec_from_file_location("generator", GENERATOR)
generator = importlib.util.module_from_spec(_SPEC)
_SPEC.loader.exec_module(generator)

# Files the gate (and the gates it composes) read from the repo root.
COPIED_FILES = (
    "proofs/FORMAL_TRACEABILITY_MATRIX.md",
    "proofs/theorem_claims.json",
    "proofs/status_manifest.json",
    "proofs/status_taxonomy.json",
    "proofs/float_order_boundary_vectors.json",
    "results/zk/weight-proof-latest.json",
    "results/zk/weight-proof-seeded-latest.json",
    "README.md",
    "docs/EXTERNAL_AUDIT_SCOPE.md",
    # The claim-count gate reads the toolchain-trust marker in each of these.
    "docs/AUDIT_ASSURANCE_STATUS.md",
    "docs/AUDIT_RECRUITMENT.md",
)


def run_gate(root: Path) -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, str(GATE), "--repo-root", str(root)],
        capture_output=True,
        text=True,
        check=False,
    )


def _matrix_row_count(root: Path) -> int:
    rows, _ = generator.parse_main_table(
        (root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md").read_text(encoding="utf-8")
    )
    return len(rows)


def _set_v1_row_count(root: Path, count: int) -> None:
    """Rewrite the frozen boundary's matrix-row count in place."""
    path = root / "docs" / "CLAIM_BOUNDARY_V1.md"
    patched, n = re.subn(
        rb"(FORMAL_TRACEABILITY_MATRIX\.md`[^)\n]*?)(\d+)(\s+rows)",
        lambda match: match.group(1) + str(count).encode() + match.group(3),
        path.read_bytes(),
        count=1,
    )
    assert n == 1, "could not patch the frozen boundary row count"
    path.write_bytes(patched)


def _link_tree(src: Path, dest: Path) -> None:
    """Hardlink an immutable tree into the fixture (no symlink privilege needed)."""
    dest.mkdir(parents=True, exist_ok=True)
    for item in src.rglob("*"):
        if not item.is_file():
            continue
        target = dest / item.relative_to(src)
        target.parent.mkdir(parents=True, exist_ok=True)
        try:
            os.link(item, target)
        except OSError:
            shutil.copy2(item, target)


def build_fixture(root: Path, assets: Path) -> None:
    if root.exists():
        shutil.rmtree(root)
    # Immutable trees are hardlinked from a shared assets dir so building a
    # fixture per negative case stays cheap.
    _link_tree(assets / "scripts" / "ci", root / "scripts" / "ci")
    for sub in ("LeanFormalization", "Specification", "Refinement"):
        _link_tree(assets / "proofs" / sub, root / "proofs" / sub)
    for rel in COPIED_FILES:
        dest = root / rel
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copy2(REAL / rel, dest)
    claims = json.loads((REAL / "proofs" / "theorem_claims.json").read_text(encoding="utf-8"))
    # The theorem-claims gate also checks every runtime target pattern.
    for record in claims["claims"]:
        for target in record.get("runtime_targets", []):
            rel = target.get("path")
            if rel:
                dest = root / rel
                dest.parent.mkdir(parents=True, exist_ok=True)
                shutil.copy2(REAL / rel, dest)
    dest = root / "internal" / "multikrum.go"
    dest.parent.mkdir(parents=True, exist_ok=True)
    shutil.copy2(REAL / "internal" / "multikrum.go", dest)

    docs = root / "docs"
    docs.mkdir(exist_ok=True)
    shutil.copy2(REAL / "docs" / "CLAIM_BOUNDARY_V1.md", docs / "CLAIM_BOUNDARY_V1.md")
    # v1 is frozen at 51 rows; the live matrix/boundary are regenerated at 62.
    _set_v1_row_count(root, FROZEN_V1_ROW_COUNT)

    # Regenerate the derived boundary so the clean fixture is consistent.
    subprocess.run(
        [
            sys.executable,
            str(GENERATOR),
            "--repo-root",
            str(root),
            "--output",
            "docs/FORMAL_CLAIM_BOUNDARY.md",
        ],
        check=True,
        capture_output=True,
    )

    # The citation gate enumerates git-tracked Markdown; an index is enough.
    subprocess.run(["git", "-c", "core.autocrlf=false", "init", "-q", str(root)], check=True)
    subprocess.run(["git", "-C", str(root), "config", "core.autocrlf", "false"], check=True)
    subprocess.run(["git", "-C", str(root), "add", "-A"], check=True)


def patch_json(root: Path, rel: str, mutate) -> None:
    path = root / rel
    data = json.loads(path.read_text(encoding="utf-8"))
    mutate(data)
    path.write_text(json.dumps(data, indent=2) + "\n", encoding="utf-8")


# Each mutation must produce exactly one class of gate failure; the expected
# substring pins which check fired rather than just "non-zero exit".
CASES: dict[str, tuple[str, Callable[[Path], None]]] = {}


def case(name: str, expected: str):
    def register(fn):
        CASES[name] = (expected, fn)
        return fn

    return register


@case("frozen_row_count", "frozen boundary says")
def _frozen_row_count(root: Path) -> None:
    # Simulate v1 being altered from its frozen 51-row baseline (50 here).
    _set_v1_row_count(root, FROZEN_V1_ROW_COUNT - 1)


@case("generated_stale", "is out of date")
def _generated_stale(root: Path) -> None:
    path = root / "docs" / "FORMAL_CLAIM_BOUNDARY.md"
    path.write_text(
        path.read_text(encoding="utf-8") + "\n<!-- hand-edited, not generated -->\n",
        encoding="utf-8",
    )


@case("theorem_bogus_status", "not_a_status")
def _theorem_bogus_status(root: Path) -> None:
    def mutate(data):
        data["claims"][0]["status"] = "not_a_status"

    patch_json(root, "proofs/theorem_claims.json", mutate)


@case("manifest_mismatch", "manifest status")
def _manifest_mismatch(root: Path) -> None:
    def mutate(data):
        for entry in data:
            if entry["row"] == 33:
                entry["status"] = "fully_formalized"

    patch_json(root, "proofs/status_manifest.json", mutate)


@case("missing_module", "missing Lean module")
def _missing_module(root: Path) -> None:
    def mutate(data):
        data["claims"][0]["lean_modules"] = ["proofs/DoesNotExist.lean"]

    patch_json(root, "proofs/theorem_claims.json", mutate)


@case("stale_runtime_pattern", "pattern not found")
def _stale_runtime_pattern(root: Path) -> None:
    def mutate(data):
        data["claims"][1]["runtime_targets"][0]["patterns"] = ["definitely_absent_pattern"]

    patch_json(root, "proofs/theorem_claims.json", mutate)


@case("citation_no_caveat", "public_claim.md")
def _citation_no_caveat(root: Path) -> None:
    path = root / "docs" / "public_claim.md"
    path.write_text(
        "# Public claim\n\n"
        "The Chernoff repair gives a deployment-scale bound for "
        "`chernoff_hierarchical_bound_deployment_scale` at 200 x 10^-1000 leaves.\n",
        encoding="utf-8",
    )
    subprocess.run(["git", "-C", str(root), "add", "docs/public_claim.md"], check=True)


@case("count_pin_stale", "matrix-rows marker")
def _count_pin_stale(root: Path) -> None:
    path = root / "README.md"
    path.write_text(
        path.read_text(encoding="utf-8").replace("matrix-rows: 52", "matrix-rows: 51", 1),
        encoding="utf-8",
    )


@case("row15_retired_in_status", "retired witness")
def _row15_retired_in_status(root: Path) -> None:
    matrix_path = root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
    text = matrix_path.read_text(encoding="utf-8")
    old = "mass_conservation_proved; absent_account_and_insufficient_balance_guards_closed"
    assert old in text, "row 15 status text changed in the fixture matrix"
    matrix_path.write_text(
        text.replace(old, "mass_conservation_proved; transferSpec_absent_account_drops_value", 1),
        encoding="utf-8",
    )


@case("row7_reverted", "row 7 status")
def _row7_reverted(root: Path) -> None:
    matrix_path = root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
    lines = matrix_path.read_text(encoding="utf-8").splitlines(keepends=True)
    for index, line in enumerate(lines):
        if line.startswith("| 7 |"):
            assert "empirically_verified_integration" in line
            lines[index] = line.replace("empirically_verified_integration", "model_verified", 1)
            break
    else:
        raise AssertionError("matrix row 7 not found")
    matrix_path.write_text("".join(lines), encoding="utf-8")

    def mutate_manifest(data):
        for entry in data:
            if entry["row"] == 7:
                entry["status"] = "model_verified"

    patch_json(root, "proofs/status_manifest.json", mutate_manifest)


@case("trust_count_stale", "native_decide occurrences")
def _trust_count_stale(root: Path) -> None:
    path = root / "docs" / "CLAIM_BOUNDARY_V1.md"
    # v1 quotes the same inventory in more than one place; change every occurrence.
    path.write_bytes(path.read_bytes().replace(b"**15** syntactic", b"**16** syntactic"))


@case("matrix_symbol_missing", "does not occur in proofs")
def _matrix_symbol_missing(root: Path) -> None:
    path = root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
    text = path.read_text(encoding="utf-8")
    old = "theorem1_global_bound_checked"
    assert old in text, "row 1 symbol changed in the fixture matrix"
    path.write_text(text.replace(old, "theorem1_global_bound_checked_renamed", 1), encoding="utf-8")


@case("zk_figure_stale", "does not report the checked-in artifact values")
def _zk_figure_stale(root: Path) -> None:
    def mutate(data):
        data["constraints"] = int(data["constraints"]) + 1

    patch_json(root, "results/zk/weight-proof-latest.json", mutate)


@case("float_row_stale", "does not match")
def _float_row_stale(root: Path) -> None:
    def mutate(data):
        data["vectors"][0]["bits"] = int(data["vectors"][0]["bits"]) + 1

    patch_json(root, "proofs/float_order_boundary_vectors.json", mutate)


@case("float_gotest_stale", "does not name")
def _float_gotest_stale(root: Path) -> None:
    # The v1.6 drift: the table's Go-test column stops matching the vector file.
    def mutate(data):
        for vector in data["vectors"]:
            if vector["name"] == "neg_zero":
                vector["goTest"] = "TestMultiKrumSelect_FloatBoundaryRenamed"

    patch_json(root, "proofs/float_order_boundary_vectors.json", mutate)


def main() -> int:
    failures: list[str] = []

    with tempfile.TemporaryDirectory(prefix="claim-boundary-test-") as tmp:
        root_tmp = Path(tmp)
        assets = root_tmp / "assets"
        shutil.copytree(REAL / "scripts" / "ci", assets / "scripts" / "ci")
        for sub in ("LeanFormalization", "Specification", "Refinement"):
            shutil.copytree(REAL / "proofs" / sub, assets / "proofs" / sub)

        root = root_tmp / "fixture"
        build_fixture(root, assets)
        proc = run_gate(root)
        if proc.returncode != 0:
            failures.append(f"clean fixture failed:\n{proc.stdout}\n{proc.stderr}")

        # Snapshot only the mutable inputs once, then restore those before each
        # case instead of rewriting the hardlinked Lean/scripts trees.
        mutable = set(COPIED_FILES) | {
            "docs/CLAIM_BOUNDARY_V1.md",
            "docs/FORMAL_CLAIM_BOUNDARY.md",
        }
        snapshot = {rel: (root / rel).read_bytes() for rel in mutable}

        for name, (expected, mutate) in CASES.items():
            for rel, data in snapshot.items():
                dest = root / rel
                dest.parent.mkdir(parents=True, exist_ok=True)
                dest.write_bytes(data)
            # Drop files a previous case added (the citation fixture).
            for extra in (root / "docs").iterdir():
                if extra.is_file() and extra.relative_to(root).as_posix() not in snapshot:
                    extra.unlink()
            subprocess.run(["git", "-C", str(root), "add", "-A"], check=True)

            mutate(root)
            proc = run_gate(root)
            if proc.returncode == 0:
                failures.append(f"{name}: gate unexpectedly passed")
            elif expected not in proc.stdout and expected not in proc.stderr:
                failures.append(
                    f"{name}: gate failed but did not report {expected!r}:\n"
                    f"{proc.stdout}\n{proc.stderr}"
                )
            else:
                print(f"  ok  {name} -> {expected}")


if __name__ == "__main__":
    raise SystemExit(main())
