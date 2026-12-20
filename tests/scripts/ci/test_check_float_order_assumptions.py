#!/usr/bin/env python3
"""Negative/positive tests for the FloatOrderLaws assumption-boundary checker.

The clean fixture is a temporary copy of the real Lean/matrix/status files.
Each negative case mutates one boundary condition and asserts the checker
fails, so a future edit cannot quietly hide the assumption as an axiom,
drop the signed-zero restriction, remove the refutation, overstate row 12,
or drop the shared vector test reference.
"""

from __future__ import annotations

import json
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
CHECKER = REPO_ROOT / "scripts" / "ci" / "check_float_order_assumptions.py"


def run_checker(root: Path) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(CHECKER), "--repo-root", str(root)],
        capture_output=True,
        text=True,
    )


def copy_fixture(root: Path) -> None:
    (root / "proofs" / "Refinement").mkdir(parents=True, exist_ok=True)
    shutil.copy2(
        REPO_ROOT / "proofs" / "Refinement" / "MultiKrum.lean",
        root / "proofs" / "Refinement" / "MultiKrum.lean",
    )
    shutil.copy2(
        REPO_ROOT / "proofs" / "Refinement" / "SignedZeroFix.lean",
        root / "proofs" / "Refinement" / "SignedZeroFix.lean",
    )
    shutil.copy2(
        REPO_ROOT / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md",
        root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md",
    )
    shutil.copy2(
        REPO_ROOT / "proofs" / "status_manifest.json",
        root / "proofs" / "status_manifest.json",
    )


def test_clean_boundary_passes() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        result = run_checker(root)
        assert result.returncode == 0, result.stderr


def test_float_order_laws_cannot_be_an_axiom() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        path = root / "proofs" / "Refinement" / "MultiKrum.lean"
        text = path.read_text(encoding="utf-8")
        path.write_text(
            text.replace("structure FloatOrderLaws", "axiom FloatOrderLaws"),
            encoding="utf-8",
        )
        result = run_checker(root)
        assert result.returncode != 0
        assert "axiom" in result.stderr.lower()


def test_le_antisymm_must_be_restricted() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        path = root / "proofs" / "Refinement" / "MultiKrum.lean"
        text = path.read_text(encoding="utf-8")
        old = "le_antisymm : ∀ a b : Float, NonNegFiniteFloat a → NonNegFiniteFloat b →"
        assert old in text, "expected le_antisymm signature not found; fixture drifted"
        path.write_text(
            text.replace(old, "le_antisymm : ∀ a b : Float, →"),
            encoding="utf-8",
        )
        result = run_checker(root)
        assert result.returncode != 0
        assert "le_antisymm" in result.stderr


def test_unrestricted_law_refutation_must_exist() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        path = root / "proofs" / "Refinement" / "SignedZeroFix.lean"
        text = path.read_text(encoding="utf-8")
        assert "old_le_antisymm_refuted" in text, "fixture drifted: refutation missing"
        path.write_text(
            text.replace("old_le_antisymm_refuted", "refutation_removed"),
            encoding="utf-8",
        )
        result = run_checker(root)
        assert result.returncode != 0
        assert "old_le_antisymm_refuted" in result.stderr


def test_row_12_must_not_be_fully_formalized() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        path = root / "proofs" / "status_manifest.json"
        data = json.loads(path.read_text(encoding="utf-8"))
        for entry in data:
            if isinstance(entry, dict) and entry.get("row") == 12:
                entry["status"] = "fully_formalized"
        path.write_text(json.dumps(data, indent=2), encoding="utf-8")
        result = run_checker(root)
        assert result.returncode != 0
        assert "fully_formalized" in result.stderr


def test_matrix_row_12_must_reference_shared_vectors() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        copy_fixture(root)
        path = root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
        text = path.read_text(encoding="utf-8")
        lines = text.splitlines(keepends=True)
        for index, line in enumerate(lines):
            if line.startswith("| 12 |"):
                lines[index] = line.replace(
                    "multikrum_nonfinite_vectors_test.go",
                    "",
                )
                break
        else:
            raise AssertionError("fixture drifted: matrix row 12 not found")
        path.write_text("".join(lines), encoding="utf-8")
        result = run_checker(root)
        assert result.returncode != 0
        assert "shared non-finite vector test" in result.stderr


if __name__ == "__main__":
    import pytest

    raise SystemExit(pytest.main([__file__, "-q"]))
