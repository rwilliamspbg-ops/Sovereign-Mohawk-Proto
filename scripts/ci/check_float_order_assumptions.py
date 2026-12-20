#!/usr/bin/env python3
"""Fail closed if the FloatOrderLaws trust boundary stops being explicit.

FloatOrderLaws is an explicit structure/hypothesis for non-NaN, non-negative
IEEE-754 doubles; it is not an axiom and it is not proved. The unrestricted
law is refuted by signed zero/NaN (SignedZeroFix). This checker enforces the
boundary that the audit flagged as "Lean FloatOrderLaws assumed":

  * FloatOrderLaws is a structure, not an axiom;
  * le_antisymm is restricted to NonNegFiniteFloat a/b (non-NaN, non-negative,
    excluding the negative-zero bit pattern);
  * the unrestricted law is refuted (old_le_antisymm_refuted) and the
    negative-zero control exists (negZero_not_nonNegFinite);
  * matrix row 12 / status manifest row 12 remain empirical/precondition
    (empirically_verified_general_m), not fully_formalized or an axiom;
  * matrix row 12 references the shared non-finite vector test.

It does not claim the order laws are proved; it fails if they are hidden as
axioms, un-restricted, or the row is overstated.
"""

from __future__ import annotations

import argparse
import json
import re
import sys
from pathlib import Path


def check(repo_root: Path) -> list[str]:
    errors: list[str] = []

    def need(condition: bool, message: str) -> None:
        if not condition:
            errors.append(message)

    multi_path = repo_root / "proofs" / "Refinement" / "MultiKrum.lean"
    signed_path = repo_root / "proofs" / "Refinement" / "SignedZeroFix.lean"
    matrix_path = repo_root / "proofs" / "FORMAL_TRACEABILITY_MATRIX.md"
    manifest_path = repo_root / "proofs" / "status_manifest.json"

    for path in (multi_path, signed_path, matrix_path, manifest_path):
        if not path.exists():
            return [f"missing required file: {path.relative_to(repo_root)}"]

    multi = multi_path.read_text(encoding="utf-8", errors="replace")
    signed = signed_path.read_text(encoding="utf-8", errors="replace")
    matrix = matrix_path.read_text(encoding="utf-8", errors="replace")

    # 1. The assumption is a structure/hypothesis, not an axiom.
    need(
        not re.search(r"^\s*axiom\s+FloatOrderLaws\b", multi, re.MULTILINE),
        "FloatOrderLaws is declared as an axiom; it must remain an explicit structure/hypothesis",
    )
    need(
        "structure FloatOrderLaws" in multi,
        "FloatOrderLaws structure declaration not found in Refinement/MultiKrum.lean",
    )

    # 2. le_antisymm is restricted to the non-negative finite domain, so the
    #    signed-zero refutation cannot invalidate the law used by the proofs.
    antisymm = re.search(
        r"le_antisymm\s*:\s*(.*?)(?=\n  \w+\s*:|\n/-)",
        multi,
        re.DOTALL,
    )
    block = antisymm.group(1) if antisymm else ""
    need(
        "NonNegFiniteFloat a" in block and "NonNegFiniteFloat b" in block,
        "le_antisymm is not restricted to NonNegFiniteFloat a/b; the signed-zero domain restriction was dropped",
    )

    # 3. The domain predicate excludes NaN and the negative-zero bit pattern.
    need(
        "¬ a.isNaN" in multi and "9223372036854775808" in multi,
        "NonNegFiniteFloat must exclude NaN and the negative-zero bit pattern",
    )

    # 4. The unrestricted law is refuted and the negative-zero control exists.
    need(
        "old_le_antisymm_refuted" in signed,
        "SignedZeroFix.old_le_antisymm_refuted (unrestricted law refutation) is missing",
    )
    need(
        "negZero_not_nonNegFinite" in signed,
        "SignedZeroFix.negZero_not_nonNegFinite (negative-zero negative control) is missing",
    )

    # 5. Row 12 stays empirical/precondition, not fully_formalized/axiom.
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except Exception as exc:  # noqa: BLE001 - report the parse failure explicitly
        return [f"status_manifest.json is not valid JSON: {exc}"]
    row12 = next(
        (entry for entry in manifest if isinstance(entry, dict) and entry.get("row") == 12),
        None,
    )
    need(row12 is not None, "status_manifest.json has no row 12")
    if row12 is not None:
        need(
            row12.get("status") == "empirically_verified_general_m",
            f"row 12 status must be empirically_verified_general_m, got {row12.get('status')!r}",
        )
        need(
            "Refinement/MultiKrum.lean" in row12.get("basis", ""),
            "row 12 basis must cite Refinement/MultiKrum.lean",
        )
        need(
            "fully_formalized" not in json.dumps(row12).lower(),
            "row 12 must not be fully_formalized; FloatOrderLaws is an explicit assumption, not discharged",
        )

    # 6. Matrix row 12 records the trust boundary and the shared vector test.
    row12_line = next((line for line in matrix.splitlines() if line.startswith("| 12 |")), "")
    need(bool(row12_line), "matrix row 12 not found")
    if row12_line:
        need(
            "FloatOrderLaws" in row12_line,
            "matrix row 12 must mention FloatOrderLaws",
        )
        need(
            "empirically_verified_general_m" in row12_line,
            "matrix row 12 status must be empirically_verified_general_m",
        )
        need(
            "multikrum_nonfinite_vectors_test.go" in row12_line,
            "matrix row 12 must reference the shared non-finite vector test",
        )

    return errors


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo-root", default=".", help="repository root (default: .)")
    args = parser.parse_args()
    errors = check(Path(args.repo_root).resolve())
    if errors:
        print("FloatOrderLaws assumption boundary check FAILED:", file=sys.stderr)
        for error in errors:
            print(f"  - {error}", file=sys.stderr)
        return 1
    print(
        "FloatOrderLaws assumption boundary check passed: explicit structure, "
        "restricted le_antisymm, refuted unrestricted law, row 12 empirical/not "
        "fully_formalized, shared vector test referenced."
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
