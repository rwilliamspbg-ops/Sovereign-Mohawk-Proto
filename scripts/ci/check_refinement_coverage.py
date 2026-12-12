#!/usr/bin/env python3
"""Enforce refinement coverage for touched runtime implementation files.

The Lean/Go refinement work in this repository is curated: a small set of
runtime implementation files has a corresponding Lean refinement module and
Go correspondence/property tests. This gate makes that curation enforceable:

- every non-test Go file under ``internal/`` is classified as either covered
  by a refinement surface or explicitly non-refinement (hardware/WASM/TEE,
  orchestration plumbing, provers, DP machinery, etc.);
- a covered file that changes must still have all of its declared evidence
  present;
- with ``--strict``, a covered implementation file that changes must also
  change at least one evidence file, so a silent behavior change cannot land
  without touching the model/test that is supposed to track it.

The manifest is deliberately auditable: ``--list`` prints it and ``--audit``
prints every unclassified internal Go file. CI runs with ``--fail-on-unmapped``
so a new internal implementation file cannot land without a decision.

This gate does not prove the refinement; it prevents the refinement surface
from silently rotting. The actual Lean build and correspondence tests remain
the evidence.
"""

from __future__ import annotations

import argparse
import json
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[2]

# Implementation file -> evidence that must exist. Evidence is not required to
# be changed unless --strict is used. The Lean refinement module is the
# machine-checked model side; the Go test files are the correspondence evidence.
REFINEMENT_SURFACES: dict[str, list[str]] = {
    "internal/multikrum.go": [
        "proofs/Refinement/MultiKrum.lean",
        "internal/multikrum_lean_correspondence_test.go",
        "internal/multikrum_lean_differential_test.go",
        "internal/multikrum_property_test.go",
    ],
    "internal/rdp_accountant.go": [
        "proofs/Refinement/RDPAccountant.lean",
        "proofs/Refinement/RDPLogBound.lean",
        "test/rdp_accountant_lean_correspondence_test.go",
        "test/rdp_accountant_trace_test.go",
        "test/rdp_accountant_property_test.go",
        "test/rdp_conversion_bound_test.go",
    ],
    "internal/network/transport.go": [
        "proofs/Refinement/Transport.lean",
        "test/transport_byte_size_test.go",
    ],
    "internal/token/ledger.go": [
        "proofs/Refinement/Ledger.lean",
        "internal/token/ledger_lean_correspondence_test.go",
    ],
    "internal/hbft/simulator.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/node.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/adversary.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/statcheck.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/chernoff.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/committee.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/hbft/trace.go": [
        "proofs/Refinement/BFT.lean",
        "proofs/TraceValidator/HierarchicalBFT.lean",
        "test/hbft_statistical_sanity_test.go",
        "test/hbft_trace_test.go",
    ],
    "internal/straggler_resilience.go": [
        "proofs/Refinement/Straggler.lean",
        "test/straggler_correlated_test.go",
    ],
    "internal/convergence.go": [
        "proofs/Refinement/Convergence.lean",
        "test/convergence_test.go",
    ],
    "internal/zkweight_circuit.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "test/zkweight_circuit_test.go",
        "test/zkweight_randomized_test.go",
    ],
    "internal/zkweight_seeded_circuit.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "test/zkweight_circuit_test.go",
        "test/zkweight_randomized_test.go",
    ],
    "internal/zksnark_circuit_verifier.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "proofs/Refinement/DLP.lean",
        "test/zksnark_circuit_verifier_test.go",
    ],
    "internal/token/migration_signatures.go": [
        "proofs/LeanFormalization/Theorem7PQCMigrationContinuity.lean",
        "proofs/LeanFormalization/Theorem8DualSignatureNonHijack.lean",
        "test/utility_coin_test.go",
        "test/utility_coin_settlement_test.go",
    ],
    "internal/token/settlement.go": [
        "proofs/LeanFormalization/Theorem7PQCMigrationContinuity.lean",
        "proofs/LeanFormalization/Theorem8DualSignatureNonHijack.lean",
        "test/utility_coin_test.go",
        "test/utility_coin_settlement_test.go",
    ],
}

# Infrastructure with no Lean refinement surface. A new file in one of these
# areas is allowed; a new file anywhere else under internal/ is unmapped and
# fails --fail-on-unmapped until it is added to REFINEMENT_SURFACES or this
# list with a reason.
NON_REFINEMENT_PREFIXES = (
    "internal/tpm/",
    "internal/wasmhost/",
    "internal/tee/",
    "internal/accelerator/",
    "internal/batch/",
    "internal/router/",
    "internal/scheduler/",
    "internal/federation/",
    "internal/proofs/",
    "internal/hybrid/",
    "internal/zkprover/",
    "internal/zkprovenance/",
    "internal/zknonce/",
    "internal/dpmechanism/",
    "internal/dpwire/",
    "internal/privacy/",
    "internal/manifest/",
    "internal/metrics/",
    "internal/ipfs/",
    "internal/optional/",
    "internal/crypto/",
    "internal/cluster/",
    "internal/hva/",
    "internal/mpc/",
    "internal/pyapi/",
    "internal/startup/",
    "internal/network/discovery.go",
    "internal/network/gradient.go",
    "internal/transport/",
)

NON_REFINEMENT_FILES = {
    "internal/streaming_aggregator.go",
    "internal/aggregator.go",
    "internal/commitment.go",
    "internal/dp_config.go",
    "internal/rdp_trace.go",
    "internal/zk_setup_status.go",
    "internal/zkweight_seeded_derivation.go",
    "internal/zkweight_seeded_proof.go",
    "internal/zksnark_verifier.go",
    "internal/token/registry.go",
    "internal/batch_verifier.go",
}


def is_internal_go(rel: str) -> bool:
    return rel.startswith("internal/") and rel.endswith(".go") and not rel.endswith("_test.go")


def classify(rel: str) -> str:
    if rel in REFINEMENT_SURFACES:
        return "covered"
    if rel in NON_REFINEMENT_FILES:
        return "non_refinement"
    if any(rel.startswith(prefix) for prefix in NON_REFINEMENT_PREFIXES):
        return "non_refinement"
    return "unmapped"


def git_changed_files(base_ref: str, head_ref: str) -> list[str]:
    proc = subprocess.run(
        ["git", "diff", "--name-only", "--diff-filter=ACMR", base_ref, head_ref],
        cwd=REPO_ROOT,
        capture_output=True,
        text=True,
        check=False,
    )
    if proc.returncode != 0:
        raise RuntimeError(f"git diff {base_ref}..{head_ref} failed: {proc.stderr.strip()}")
    return [line for line in proc.stdout.splitlines() if line]


def audit_tree() -> tuple[list[str], list[tuple[str, str]]]:
    """Classify every non-test internal Go file and check declared evidence."""
    all_files: list[str] = []
    for path in (REPO_ROOT / "internal").rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        all_files.append(path.relative_to(REPO_ROOT).as_posix())
    all_files.sort()

    unmapped = [rel for rel in all_files if classify(rel) == "unmapped"]
    missing_evidence: list[tuple[str, str]] = []
    for impl, evidence in REFINEMENT_SURFACES.items():
        if not (REPO_ROOT / impl).exists():
            missing_evidence.append((impl, "<implementation missing>"))
            continue
        for ev in evidence:
            if not (REPO_ROOT / ev).exists():
                missing_evidence.append((impl, ev))
    return unmapped, missing_evidence


def check_changed(
    changed: list[str], strict: bool = False
) -> tuple[list[str], list[tuple[str, str]], list[str]]:
    unmapped: list[str] = []
    missing_evidence: list[tuple[str, str]] = []
    evidence_not_updated: list[str] = []

    for rel in sorted(set(changed)):
        if not is_internal_go(rel):
            continue
        kind = classify(rel)
        if kind == "unmapped":
            unmapped.append(rel)
            continue
        if kind != "covered":
            continue
        for ev in REFINEMENT_SURFACES[rel]:
            if not (REPO_ROOT / ev).exists():
                missing_evidence.append((rel, ev))
        if strict and not any(ev in changed for ev in REFINEMENT_SURFACES[rel]):
            evidence_not_updated.append(rel)

    return unmapped, missing_evidence, evidence_not_updated


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--base-ref",
        default="origin/main",
        help="Base ref for the PR diff (default: origin/main).",
    )
    parser.add_argument(
        "--head-ref",
        default="HEAD",
        help="Head ref for the PR diff (default: HEAD).",
    )
    parser.add_argument("--json", action="store_true", help="Emit a JSON report.")
    parser.add_argument("--list", action="store_true", help="Print the refinement manifest.")
    parser.add_argument(
        "--audit",
        action="store_true",
        help="Print unclassified internal Go files; exit 0.",
    )
    parser.add_argument(
        "--fail-on-unmapped",
        action="store_true",
        help="Fail if any internal Go file is unmapped.",
    )
    parser.add_argument(
        "--strict",
        action="store_true",
        help="Require an evidence-file change for each covered implementation change.",
    )
    args = parser.parse_args()

    if args.list:
        print("Refinement coverage manifest:")
        for impl in sorted(REFINEMENT_SURFACES):
            print(f"  {impl}")
            for ev in REFINEMENT_SURFACES[impl]:
                print(f"    <- {ev}")
        return 0

    unmapped, missing_evidence = audit_tree()
    changed = git_changed_files(args.base_ref, args.head_ref)
    changed_unmapped, changed_missing, evidence_not_updated = check_changed(
        changed, strict=args.strict
    )
    unmapped = sorted(set(unmapped) | set(changed_unmapped))
    missing_evidence = sorted(set(missing_evidence) | set(changed_missing))

    ok = not unmapped and not missing_evidence and not evidence_not_updated
    if args.audit:
        for rel in unmapped:
            print(f"unmapped: {rel}")
        for impl, ev in missing_evidence:
            print(f"missing evidence: {impl} -> {ev}")
        if not unmapped and not missing_evidence:
            print("refinement coverage audit: all internal Go files classified; evidence present")
        return 0

    if args.json:
        print(
            json.dumps(
                {
                    "ok": ok,
                    "base_ref": args.base_ref,
                    "head_ref": args.head_ref,
                    "changed_files": len(changed),
                    "unmapped": unmapped,
                    "missing_evidence": [
                        {"implementation": impl, "evidence": ev} for impl, ev in missing_evidence
                    ],
                    "evidence_not_updated": evidence_not_updated,
                },
                indent=2,
                sort_keys=True,
            )
        )
    else:
        if ok:
            print(
                f"refinement coverage check passed: {len(changed)} changed files, "
                f"{len(REFINEMENT_SURFACES)} covered surfaces, "
                f"all internal Go files classified"
            )
        else:
            print("refinement coverage check failed")
            for rel in unmapped:
                print(f"  - unmapped internal Go file: {rel}")
            for impl, ev in missing_evidence:
                print(f"  - missing evidence for {impl}: {ev}")
            for rel in evidence_not_updated:
                print(
                    f"  - covered implementation changed without evidence update: {rel} "
                    "(re-run with --strict to require this; update the Lean/test evidence "
                    "or document why no behavior change occurred)"
                )

    if args.fail_on_unmapped and unmapped:
        return 1
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
