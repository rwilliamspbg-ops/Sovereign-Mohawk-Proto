#!/usr/bin/env python3
"""The limits the quick claim-boundary check asks about must be stated in the docs.

[Issue #786](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/786)
asks an outside reviewer, in 5-10 minutes, to "check limits are visible:
confirm README/docs state plainly: AG-01 coherent-bias guard defaults OFF
pending live validation; AG-05 orchestrator aggregate output binding open; DP
accounting approximate; no external soundness/production claim."

That step was the only part of the quick check with no machine support, and it
is the one that failed: the external audit of 2026-12-28 (F3 / issue #794) found
AG-01 and AG-05 absent from README entirely -- 0 grep hits -- while the claim
boundary described them. A reviewer cannot be asked to re-derive a presence
check by eye when the repository can do it.

This gate holds one statement per limit, in the surface a reader actually opens
(README for the operational defaults, Claim Boundary v1 for the formal and
privacy limits). It checks presence and the off/approximate qualifier, not
prose: any wording that says the flag is off, or that the claim is not made,
satisfies it. Deliberately absent is a check that the sentence is *well written*
-- that is the reviewer's job, and it is the reason the sign-off exists.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
README_REL = "README.md"
CLAIM_BOUNDARY_REL = "docs/CLAIM_BOUNDARY_V1.md"


def flag_defaults_off(flag: str) -> str:
    """A single line naming `flag` and stating that it is off / false.

    Order-independent, so either phrasing passes:
    "`FLAG` defaults to false", "FLAG: default OFF (`FLAG`=false)".
    """
    return rf"(?=[^\n]*{re.escape(flag)})(?=[^\n]*(?i:default\s*off|defaults?\s*to\s*false|=false))[^\n]*"


# name -> (why it is here, ((path relative to ROOT, regex), ...))
#
# Paths are relative and resolved inside check(), so the whole table can be
# pointed at a synthetic tree by overriding ROOT.
LIMITS: dict[str, tuple[str, tuple[tuple[str, str], ...]]] = {
    "AG-01 coherent-bias guard defaults OFF": (
        "#786 step 5; F3 found the flag absent from README entirely (0 grep hits)",
        ((README_REL, flag_defaults_off("MOHAWK_LIVE_COHERENT_BIAS_GUARD")),),
    ),
    "AG-05 orchestrator aggregate output binding defaults OFF": (
        "#786 step 5; F3 found the flag absent from README entirely",
        ((README_REL, flag_defaults_off("MOHAWK_AGGREGATE_OUTPUT_BINDING")),),
    ),
    "DP accounting is approximate and no path is a DP release path": (
        "#786 step 5; the RDP conversion is a rational bracket, not exact equality",
        (
            (README_REL, r"(?i)no production path is a DP release path"),
            (CLAIM_BOUNDARY_REL, r"(?i)rational bracket"),
            (CLAIM_BOUNDARY_REL, r"(?i)exact-equality proof"),
        ),
    ),
    "no external soundness / production-readiness claim": (
        "#786 step 5; the README scope banner and Claim Boundary non-claim 4",
        (
            (README_REL, r"(?i)not certified, independently audited, or production-hardened"),
            (CLAIM_BOUNDARY_REL, r"(?i)Groth16/q-SDH knowledge soundness"),
        ),
    ),
}


def check() -> list[str]:
    problems: list[str] = []
    for name, (why, requirements) in LIMITS.items():
        if not requirements:
            problems.append(f"{name}: no requirement listed -- the check would be vacuous ({why})")
            continue
        for rel, pattern in requirements:
            path = ROOT / rel
            if not pattern:
                problems.append(f"{name}: empty pattern for {rel} -- would match anything")
                continue
            if not path.is_file():
                problems.append(f"{name}: {rel} does not exist")
                continue
            if re.search(pattern, path.read_text(encoding="utf-8")) is None:
                problems.append(f"{name}: not stated in {rel} (no match for {pattern!r}; {why})")
    if not LIMITS:
        problems.append("no limits listed -- the check would be vacuous")
    return problems


def main() -> int:
    problems = check()
    if problems:
        print("Limit-visibility check FAILED:", file=sys.stderr)
        for problem in problems:
            print(f"- {problem}", file=sys.stderr)
        print(
            "\nThe quick check (#786) asks an outside reviewer to confirm these limits "
            "are visible. State them, do not ask the reviewer to find them.",
            file=sys.stderr,
        )
        return 1
    requirements = sum(len(reqs) for _, reqs in LIMITS.values())
    print(
        f"limit-visibility check passed: {len(LIMITS)} limits stated across "
        f"{requirements} required surface(s) (README.md, docs/CLAIM_BOUNDARY_V1.md)"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
