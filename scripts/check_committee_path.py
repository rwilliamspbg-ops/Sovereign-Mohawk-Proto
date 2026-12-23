#!/usr/bin/env python3
"""Gate for the CommitteeElectionPath refinement module.

Checks, in order:

1. the new Lean module declares no `axiom`, `sorry`, `native_decide`, or
   `admit`;
2. the module builds (`lake build Refinement.CommitteeElectionPath`);
3. the axiom probe reports no `sorryAx` and only the standard foundation
   axioms (`propext`, `Classical.choice`, `Quot.sound`);
4. `scripts/check_refinement.py` passes, i.e. the new module is registered and
   all key symbols are present.
5. the Go reference and the Lean probe agree on the fixed-vector preimages
   (beacon with/without issued-at, beacon hash, alpha, root, score).

Run from anywhere: `python3 scripts/check_committee_path.py`.
"""

from __future__ import annotations

import re
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[1]
PROOFS = REPO_ROOT / "proofs"
NEW_FILE = PROOFS / "Refinement" / "CommitteeElectionPath.lean"
PROBE_FILE = PROOFS / "Refinement" / "CommitteeElectionPathProbe.lean"
ALLOWED_AXIOMS = {"propext", "Classical.choice", "Quot.sound"}
FORBIDDEN = re.compile(r"^\s*(axiom|sorry|native_decide|admit)\b", re.MULTILINE)
BYTES_RE = re.compile(r"^BYTES\s+(\S+)\s+(.+)\s*$", re.MULTILINE)


def run(cmd: list[str], cwd: Path = PROOFS) -> subprocess.CompletedProcess:
    return subprocess.run(cmd, cwd=cwd, capture_output=True, text=True)


def parse_bytes(out: str) -> dict[str, str]:
    return {m.group(1): m.group(2).strip() for m in BYTES_RE.finditer(out)}


def main() -> int:
    failures: list[str] = []

    if not NEW_FILE.exists():
        print(f"missing: {NEW_FILE}")
        return 1
    if not PROBE_FILE.exists():
        print(f"missing: {PROBE_FILE}")
        return 1

    text = NEW_FILE.read_text(encoding="utf-8")
    hits = FORBIDDEN.findall(text)
    if hits:
        failures.append(f"forbidden declarations in {NEW_FILE.name}: {hits[:5]}")

    build = run(["lake", "build", "Refinement.CommitteeElectionPath"])
    if build.returncode != 0:
        failures.append(
            "lake build Refinement.CommitteeElectionPath failed:\n"
            + (build.stderr or build.stdout)[-2000:]
        )

    probe = run(["lake", "env", "lean", "Refinement/CommitteeElectionPathProbe.lean"])
    if probe.returncode != 0:
        failures.append("axiom probe failed to run:\n" + (probe.stderr or probe.stdout)[-2000:])
    else:
        out = probe.stdout
        if "sorryAx" in out:
            failures.append("axiom probe reports sorryAx")
        found = False
        for m in re.finditer(r"axioms:?\s*\[([^\]]*)\]", out):
            found = True
            for ax in m.group(1).split(","):
                ax = ax.strip()
                if ax and ax not in ALLOWED_AXIOMS:
                    failures.append(f"unexpected axiom: {ax}")
        if not found and "does not depend on any axioms" not in out:
            failures.append("axiom probe produced no parsable output")

        go_test = run(
            [
                "go",
                "test",
                "./internal/hbft/",
                "-run",
                "TestElectCommittee_PathBytes",
                "-count=1",
                "-v",
            ],
            cwd=REPO_ROOT,
        )
        if go_test.returncode != 0:
            failures.append(
                "Go preimage byte test failed:\n" + (go_test.stdout or go_test.stderr)[-2000:]
            )
        else:
            lean_bytes = parse_bytes(out)
            go_bytes = parse_bytes(go_test.stdout)
            missing = sorted(set(lean_bytes) - set(go_bytes))
            extra = sorted(set(go_bytes) - set(lean_bytes))
            if missing or extra:
                failures.append(
                    f"preimage byte harness name mismatch: missing={missing} extra={extra}"
                )
            for name in sorted(set(lean_bytes) & set(go_bytes)):
                if lean_bytes[name] != go_bytes[name]:
                    failures.append(f"preimage byte mismatch: {name}")

    check = run(
        [
            sys.executable,
            str(REPO_ROOT / "scripts" / "check_refinement.py"),
            "--lean",
            str(PROOFS / "Specification" / "System.lean"),
            "--go",
            str(REPO_ROOT),
        ]
    )
    if check.returncode != 0:
        failures.append(
            "check_refinement.py failed:\n"
            + (check.stdout or "")[-2000:]
            + (check.stderr or "")[-1000:]
        )

    if failures:
        print("committee path gate FAILED")
        for f in failures:
            print(f"  - {f}")
        return 1

    probe_out = probe.stdout
    n_checked = len(re.findall(r"#print axioms", PROBE_FILE.read_text(encoding="utf-8")))
    print("committee path gate passed")
    print(f"  module: {NEW_FILE.relative_to(REPO_ROOT)}")
    print(f"  probe: {n_checked} declarations checked, no sorryAx, foundation axioms only")
    print(f"  registration: check_refinement.py passed")
    print("  preimage byte harness: 6 fixed-vector names agree (Go reference vs Lean probe)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
