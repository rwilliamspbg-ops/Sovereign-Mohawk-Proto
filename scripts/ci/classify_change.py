#!/usr/bin/env python3
"""Classify a pull-request change set for the required-gates aggregator.

Branch protection cannot express path conditions, so the plan is: one required
check (``required-gates``) that passes only when every gate relevant to the
changed files has a successful check run for the same head SHA.

This module is the single source of truth for that relevance decision.  The
workflows' static ``paths`` filters are deliberately *broader* than this
classifier: over-inclusion only runs a gate unnecessarily, while under-
inclusion would let a relevant gate stay silent and the aggregator would
report it as missing.

Used by ``.github/workflows/required-gates.yml``.  Pure standard library plus
``git``; no network or toolchain needed.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from pathlib import Path
from typing import Iterable

# Formal-proof paths.  Any change under ``proofs/`` can move a Lean statement,
# a claim status, or a generated boundary document, so it always takes the
# formal gate set.
FORMAL_PREFIXES = ("proofs/",)

# Exact formal inputs outside proofs/ or adjacent to them.  Keeping this list
# explicit means a doc/script edit cannot silently escape the gate.
FORMAL_EXACT_FILES = {
    "docs/FORMAL_CLAIM_BOUNDARY.md",
    "proofs/FORMAL_TRACEABILITY_MATRIX.md",
    "proofs/CLAIM_TRANSITIONS.md",
    "proofs/theorem_claims.json",
    "proofs/status_manifest.json",
    "proofs/correspondence_vectors.json",
    "proofs/float_order_boundary_vectors.json",
    "scripts/extract_lean_proof_metrics.py",
    "scripts/audit_theorem_dependencies.py",
    "scripts/check_refinement.py",
    "scripts/ci/generate_formal_claim_boundary.py",
    "scripts/ci/lint_formal_proof_claims.py",
    "scripts/ci/check_no_unsafe_placeholders.py",
    "scripts/ci/check_native_decide_trust.py",
    "scripts/ci/check_theorem_claims.py",
    "scripts/ci/check_theorem_runtime_consistency.py",
    "scripts/ci/check_correspondence_vectors.py",
    "scripts/ci/check_claim_transitions.py",
    "scripts/ci/check_claim_transition_log.py",
    "scripts/ci/check_claim_counts.py",
    "scripts/ci/check_refinement_coverage.py",
    "scripts/ci/check_claim_scope_citations.py",
    "scripts/ci/check_axiom_free_wording.py",
    "scripts/ci/check_claim_boundary_enforcement.py",
    "scripts/ci/check_float_order_assumptions.py",
    "scripts/ci/check_float_order_vectors.py",
    "tests/scripts/ci/test_check_float_order_assumptions.py",
    "tests/scripts/ci/test_claim_counts.py",
    "tests/scripts/ci/test_check_claim_boundary_enforcement.py",
    "Makefile",
}

# Workflow files that own the formal checks.  Editing them must re-run them so
# the aggregator never observes a stale gate definition.
FORMAL_WORKFLOWS = {
    ".github/workflows/proof-regression-check.yml",
    ".github/workflows/verify-formal-proofs.yml",
    # Gate-logic changes: the classifier/poller/aggregator themselves must be
    # validated by the full formal suite rather than trusted on sight.
    ".github/workflows/required-gates.yml",
}
GATE_LOGIC_FILES = {
    "scripts/ci/classify_change.py",
    "scripts/ci/poll_required_gates.py",
}

# Runtime / parser / wire-format paths.  fuzz.yml has fuzz targets for the
# internal packages and test/ tree; this is exactly the surface it covers.
RUNTIME_PREFIXES = ("internal/", "test/")
RUNTIME_WORKFLOWS = {".github/workflows/fuzz.yml"}

# Ed25519-specific sources.  The standalone ed25519-vector-gate job runs on all
# formal paths, but the task scopes the named gate to Ed25519 edits; the
# full-validation-fast job runs the same vector test on every formal PR.
ED25519_MARKERS = ("ed25519",)


def is_formal(path: str) -> bool:
    p = path.strip()
    if p in FORMAL_EXACT_FILES or p in FORMAL_WORKFLOWS or p in GATE_LOGIC_FILES:
        return True
    return p.startswith(FORMAL_PREFIXES)


def is_ed25519(path: str) -> bool:
    p = path.strip().lower()
    return any(marker in p for marker in ED25519_MARKERS)


def is_runtime(path: str) -> bool:
    p = path.strip()
    return p.startswith(RUNTIME_PREFIXES) or p in RUNTIME_WORKFLOWS


def is_go(path: str) -> bool:
    p = path.strip()
    return (
        p.endswith(".go")
        or p in {"go.mod", "go.sum"}
        or p.startswith(("internal/", "test/", "cmd/"))
    )


def changed_files(base_sha: str, head_sha: str, repo: str | None = None) -> list[str]:
    """Return changed file names between base and head (three-dot diff).

    The three-dot form diffs against the merge base, matching GitHub's PR
    "Files changed" tab and avoiding commits landed on main between branch
    creation and the push.
    """
    repo = repo or "."
    cmd = [
        "git",
        "-C",
        repo,
        "diff",
        "--name-only",
        "--diff-filter=ACMRDT",
        f"{base_sha}...{head_sha}",
    ]
    proc = subprocess.run(cmd, capture_output=True, text=True)
    if proc.returncode != 0:
        raise RuntimeError(f"git diff failed ({proc.returncode}): {proc.stderr.strip()}")
    return [line for line in proc.stdout.splitlines() if line.strip()]


def classify(paths: Iterable[str]) -> dict[str, object]:
    paths = list(paths)
    formal = any(is_formal(p) for p in paths)
    ed25519 = any(is_ed25519(p) for p in paths)
    runtime = any(is_runtime(p) for p in paths)
    go = any(is_go(p) for p in paths)

    # go-test-race runs on every pull request (no path filter in go-test.yml),
    # so it is always applicable.  The others are applicability-filtered.
    gates = ["go-test-race"]
    if formal:
        gates.extend(
            [
                "full-validation-fast",
                "proof-regression-check",
                "theorem-dependency-audit",
            ]
        )
    if ed25519:
        gates.append("ed25519-vector-gate")
    if runtime:
        gates.append("fuzz")

    return {
        "formal": formal,
        "ed25519": ed25519,
        "runtime": runtime,
        "go": go,
        "gates": gates,
        "changed_files": len(paths),
    }


def _write_github_output(path: str, values: dict[str, object]) -> None:
    with open(path, "a", encoding="utf-8") as fh:
        for key, value in values.items():
            fh.write(f"{key}={value}\n")


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--base",
        required=True,
        help="Base SHA (merge-base resolved by git three-dot diff)",
    )
    parser.add_argument("--head", required=True, help="Head SHA")
    parser.add_argument("--repo", default=".", help="Repository working tree (default: .)")
    parser.add_argument("--github-output", help="Append key=value outputs for $GITHUB_OUTPUT")
    parser.add_argument(
        "--json",
        action="store_true",
        help="Print the full classification JSON to stdout",
    )
    args = parser.parse_args(argv)

    paths = changed_files(args.base, args.head, args.repo)
    result = classify(paths)
    result["base"] = args.base
    result["head"] = args.head

    if args.github_output:
        _write_github_output(
            args.github_output,
            {
                "formal": str(result["formal"]).lower(),
                "ed25519": str(result["ed25519"]).lower(),
                "runtime": str(result["runtime"]).lower(),
                "go": str(result["go"]).lower(),
                "gates": ",".join(result["gates"]),  # type: ignore[arg-type]
                "changed_files": result["changed_files"],
            },
        )

    if args.json:
        print(json.dumps(result, indent=2, sort_keys=True))
    else:
        print(
            "change classification: "
            f"formal={result['formal']} ed25519={result['ed25519']} "
            f"runtime={result['runtime']} go={result['go']} "
            f"gates={','.join(result['gates'])}"  # type: ignore[arg-type]
        )
    return 0


if __name__ == "__main__":
    sys.exit(main())
