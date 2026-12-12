#!/usr/bin/env python3
"""Regression tests for the audit-bundle verifier."""

from __future__ import annotations

import hashlib
import importlib.util
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
VERIFIER = REPO_ROOT / "scripts" / "ci" / "verify_audit_bundle.py"


def load_verifier():
    spec = importlib.util.spec_from_file_location("verify_audit_bundle", VERIFIER)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


VERIFIER_MODULE = load_verifier()


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


def make_bundle(root: Path) -> None:
    for rel in VERIFIER_MODULE.REQUIRED_FILES:
        path = root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(f"dummy: {rel}\n", encoding="utf-8")
    lines = []
    for path in sorted(root.rglob("*")):
        if path.is_file() and path.name != "BUNDLE_MANIFEST.sha256":
            rel = path.relative_to(root).as_posix()
            digest = hashlib.sha256(path.read_bytes()).hexdigest()
            lines.append(f"{digest}  {rel}")
    (root / "BUNDLE_MANIFEST.sha256").write_text("\n".join(lines) + "\n", encoding="utf-8")


def run_verifier(bundle: Path) -> tuple[int, str]:
    proc = subprocess.run(
        [sys.executable, str(VERIFIER), "--bundle", str(bundle)],
        capture_output=True,
        text=True,
    )
    return proc.returncode, proc.stdout + proc.stderr


def test_valid_bundle_passes() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        bundle = Path(tmp) / "bundle"
        make_bundle(bundle)
        rc, out = run_verifier(bundle)
        check(rc == 0, f"valid bundle passes (rc={rc})")
        check("audit bundle verification passed" in out, "valid bundle summary is positive")


def test_missing_required_file_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        bundle = Path(tmp) / "bundle"
        make_bundle(bundle)
        (bundle / "go" / "multikrum.go").unlink()
        rc, out = run_verifier(bundle)
        check(rc == 1, f"missing required file fails (rc={rc})")
        check("missing required files" in out, "missing file is named")


def test_tampered_file_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        bundle = Path(tmp) / "bundle"
        make_bundle(bundle)
        with (bundle / "README.md").open("a", encoding="utf-8") as f:
            f.write("tampered\n")
        rc, out = run_verifier(bundle)
        check(rc == 1, f"tampered bundle fails (rc={rc})")
        check("sha256 mismatch" in out, "tampering is detected")


def test_missing_manifest_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        bundle = Path(tmp) / "bundle"
        make_bundle(bundle)
        (bundle / "BUNDLE_MANIFEST.sha256").unlink()
        rc, out = run_verifier(bundle)
        check(rc == 1, f"missing manifest fails (rc={rc})")
        check("missing BUNDLE_MANIFEST.sha256" in out, "missing manifest is named")


def test_manifest_entry_missing_from_bundle_fails() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        bundle = Path(tmp) / "bundle"
        make_bundle(bundle)
        manifest = bundle / "BUNDLE_MANIFEST.sha256"
        with manifest.open("a", encoding="utf-8") as f:
            f.write("0" * 64 + "  ghost/file.txt\n")
        rc, out = run_verifier(bundle)
        check(rc == 1, f"manifest entry for missing file fails (rc={rc})")
        check("missing from bundle" in out, "orphan manifest entry is detected")


def main() -> int:
    print("audit-bundle verifier tests")
    test_valid_bundle_passes()
    test_missing_required_file_fails()
    test_tampered_file_fails()
    test_missing_manifest_fails()
    test_manifest_entry_missing_from_bundle_fails()
    print("audit-bundle verifier tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
