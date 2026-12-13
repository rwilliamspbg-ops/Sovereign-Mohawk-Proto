#!/usr/bin/env python3
"""Regression tests for the refinement-coverage gate's exemption tables.

`scripts/ci/check_refinement_coverage.py` used to hold a single flat tuple of
"non-refinement" prefixes with no per-entry reason. That is how the whole
production DP surface (`internal/dpmechanism/`, `internal/dpwire/`) came to be
excluded from coverage while the gate still printed "all internal Go files
classified; evidence present" -- the exemption was invisible in the summary and
the comment claiming every entry needed "a reason" had no field to put one in.

These tests pin the fix: two tables, every entry reasoned, the DP/privacy/crypto
surfaces reported as *open gaps* rather than non-obligations, and a strict mode
that fails when they exist.
"""

from __future__ import annotations

import importlib.util
import subprocess
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "ci" / "check_refinement_coverage.py"


def load_module():
    spec = importlib.util.spec_from_file_location("check_refinement_coverage", SCRIPT)
    if spec is None or spec.loader is None:
        raise SystemExit(f"FAIL: could not load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def main() -> int:
    m = load_module()
    failures: list[str] = []

    # 1. The DP/privacy/crypto surfaces are open gaps, not non-obligations.
    for rel, expected in [
        ("internal/dpmechanism/gaussian.go", "open_gap"),
        ("internal/dpmechanism/accountant.go", "open_gap"),
        ("internal/dpwire/service.go", "open_gap"),
        ("internal/privacy/orchestrator.go", "open_gap"),
        ("internal/crypto/batch.go", "open_gap"),
        ("internal/tee/provider.go", "open_gap"),
        ("internal/mpc/mpc.go", "open_gap"),
    ]:
        got = m.classify(rel)
        if got != expected:
            failures.append(f"classify({rel!r}) = {got!r}, expected {expected!r}")

    # 2. Plain infrastructure stays non_refinement.
    for rel in [
        "internal/tpm/quote.go",
        "internal/metrics/exporter.go",
        "internal/startup/boot.go",
    ]:
        got = m.classify(rel)
        if got != "non_refinement":
            failures.append(f"classify({rel!r}) = {got!r}, expected 'non_refinement'")

    # 3. Anything else under internal/ is still unmapped (the gate's teeth).
    got = m.classify("internal/does_not_exist/whatever.go")
    if got != "unmapped":
        failures.append(f"classify of an unknown internal file = {got!r}, expected 'unmapped'")

    # 4. Every shipped entry carries a real reason.
    problems = m._validate_reasons()
    if problems:
        failures.append(f"_validate_reasons() on the shipped tables: {problems}")

    # 5. ...and a blanked reason is caught, so the tables cannot degrade into a
    #    bare allowlist.
    saved = dict(m.ACKNOWLEDGED_OPEN_GAPS)
    try:
        m.ACKNOWLEDGED_OPEN_GAPS["internal/dpwire/"] = "   "
        if not m._validate_reasons():
            failures.append("_validate_reasons() accepted a blank reason")
    finally:
        m.ACKNOWLEDGED_OPEN_GAPS.clear()
        m.ACKNOWLEDGED_OPEN_GAPS.update(saved)

    # 6. The DP surface is non-empty and is counted separately from
    #    non-refinement infrastructure.
    _unmapped, _missing, open_gaps, non_refinement = m.audit_tree()
    if not open_gaps:
        failures.append("audit_tree() reported no open-gap files; the DP surface should be there")
    dp = [rel for rel in open_gaps if rel.startswith("internal/dpmechanism/")]
    if not dp:
        failures.append("audit_tree() did not classify internal/dpmechanism/ as open gaps")
    overlap = set(open_gaps) & set(non_refinement)
    if overlap:
        failures.append(f"open-gap and non-refinement sets overlap: {sorted(overlap)}")

    # 7. --audit must name the gaps rather than print a bare all-clear.
    # `--base-ref HEAD --head-ref HEAD` keeps this hermetic: the CI Lean job does
    # not fetch origin/main, and the audit must not depend on a remote ref.
    proc = subprocess.run(
        ["python3", str(SCRIPT), "--audit", "--base-ref", "HEAD", "--head-ref", "HEAD"],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
    )
    out = proc.stdout
    if "ACKNOWLEDGED OPEN GAPS" not in out:
        failures.append("--audit output does not name the acknowledged open gaps")
    if "internal/dpmechanism/" not in out:
        failures.append("--audit output does not list internal/dpmechanism/")
    if proc.returncode != 0:
        failures.append(f"--audit exited {proc.returncode}, expected 0")

    # 8. --fail-on-open-gaps fails while those gaps exist.
    proc = subprocess.run(
        [
            "python3",
            str(SCRIPT),
            "--fail-on-open-gaps",
            "--base-ref",
            "HEAD",
            "--head-ref",
            "HEAD",
        ],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
    )
    if proc.returncode != 1:
        failures.append(f"--fail-on-open-gaps exited {proc.returncode}, expected 1")

    # 9. --audit must survive an unresolvable base ref: a tree audit is not a diff.
    #    This is the exact CI failure mode (verify-proofs.yml never fetches
    #    origin/main), and it used to abort with a traceback.
    proc = subprocess.run(
        ["python3", str(SCRIPT), "--audit", "--base-ref", "origin/definitely-missing"],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
    )
    if proc.returncode != 0:
        failures.append(
            f"--audit with an unresolvable base ref exited {proc.returncode}, expected 0 "
            f"(stderr: {proc.stderr.strip()[:200]})"
        )
    if "ACKNOWLEDGED OPEN GAPS" not in proc.stdout:
        failures.append("--audit with an unresolvable base ref did not print the gap report")

    if failures:
        print("FAIL: refinement-coverage open-gap tests")
        for f in failures:
            print(f"  - {f}")
        return 1
    print(
        f"refinement-coverage open-gap tests passed: {len(open_gaps)} open-gap file(s), "
        f"{len(m.ACKNOWLEDGED_OPEN_GAPS)} acknowledged gap area(s), "
        f"{len(m.NON_REFINEMENT_PREFIXES)} non-refinement prefix(es)"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
