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
    "internal/aggregation_core.go": [
        "proofs/LeanFormalization/AggregationOracle.lean",
        "proofs/AggregationOracleAxioms.lean",
        "internal/aggregation_lean_differential_test.go",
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
    "internal/hbft/committee_election.go": [
        "proofs/Refinement/CommitteeElectionPath.lean",
        "internal/hbft/committee_election_path_diff_test.go",
        "internal/hbft/committee_election_lean_differential_test.go",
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
    "internal/zkweight_seeded_setup_export.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "internal/zkweight_seeded_vectors_test.go",
        "internal/zkweight_seeded_privacy_test.go",
    ],
    "internal/zksnark_circuit_verifier.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "proofs/Refinement/DLP.lean",
        "test/zksnark_circuit_verifier_test.go",
        "internal/zksnark_circuit_binding_test.go",
    ],
    "internal/proof_binding.go": [
        "proofs/Refinement/ZKCircuit.lean",
        "internal/zksnark_circuit_binding_test.go",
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

# Internal Go areas outside the refinement-coverage manifest. A new file in one
# of these areas is allowed; a new file anywhere else under internal/ is
# "unmapped" and fails --fail-on-unmapped until it is added to
# REFINEMENT_SURFACES or to one of the two tables below, with a reason.
#
# Two classes, deliberately kept apart, because conflating them is how a whole
# production surface can disappear behind a green check:
#
#   * NON_REFINEMENT_PREFIXES -- infrastructure with no proof obligation for any
#     claim this repository makes. Saying these are "not refinement-checked" is a
#     statement about scope, not a gap.
#   * ACKNOWLEDGED_OPEN_GAPS -- security, privacy or cryptographic surfaces whose
#     guarantee IS claimed somewhere (a matrix row, a policy doc, a public page)
#     but which no refinement surface covers. An entry here does not mean "no Lean
#     exists": internal/dpmechanism's mechanism layer is formalized (matrix row 50)
#     while its Go pipeline is not. These are GAPS, not non-obligations,
#     and `--audit` prints them as such so no summary line can imply coverage.
#     Removing an entry means building the Lean model, not re-labelling it.
#
# Every entry carries a reason and `_validate_reasons` fails the run on an empty
# one, so neither table can quietly degrade into a bare allowlist.
NON_REFINEMENT_PREFIXES: dict[str, str] = {
    "internal/tpm/": "TPM attestation plumbing (device I/O, quote parsing). Attestation integrity is an assurance-table row, not a Lean claim.",
    "internal/wasmhost/": "WASM host module instantiation for the verifier binary; no modelled property.",
    "internal/accelerator/": "NPU/accelerator backend detection and offload; no modelled property.",
    "internal/batch/": "Batch aggregation wire format and batch-verifier plumbing. The circuit relation it consumes is modelled separately (matrix rows 21/22).",
    "internal/router/": "HTTP routing, per-client rate limiting and request metrics; no modelled property.",
    "internal/scheduler/": "Round scheduling and tickers; no modelled property.",
    "internal/federation/": "RPC aggregation transport. Matrix row 27 refines the convergence envelope, not this RPC layer.",
    "internal/proofs/": "SHA-256 challenge-response baseline verifier used by ProcessRound; documented as unrelated to the ZK circuit.",
    "internal/hybrid/": "Verifier dispatch (STARK/SNARK backend selection); the commitment-path routing is covered by Go tests, not a Lean model.",
    "internal/zkprover/": "gnark prover wrapper; the relation it proves is modelled in Theorem5Cryptography/Refinement.ZKCircuit.",
    "internal/zkprovenance/": "Proof provenance records; no modelled property.",
    "internal/zknonce/": "Nonce lifecycle policy; no modelled property.",
    "internal/manifest/": "Manifest validation; the communication-complexity check it backs is exercised in test/manifest_test.go.",
    "internal/metrics/": "Prometheus exporters; no modelled property.",
    "internal/ipfs/": "IPFS backend adapter; no modelled property.",
    "internal/optional/": "Optional feature helpers (sampledcheck); no modelled property.",
    "internal/cluster/": "Cluster membership and topology discovery; no modelled property.",
    "internal/hva/": "Homomorphic vector-aggregation mesh transport; no modelled property.",
    "internal/pyapi/": "cgo FFI boundary; not importable from a plain Go test, which is why matrix row 14 is formula-level only.",
    "internal/startup/": "Startup sequencing and readiness gates; no modelled property.",
    "internal/network/discovery.go": "libp2p peer discovery; no modelled property.",
    "internal/network/gradient.go": "Gradient wire encoding; the byte-size convention is pinned in test/transport_byte_size_test.go (matrix row 14).",
    "internal/hbft/serialized_bench.go": "Serialized TCP committee wire benchmark and fault-injection harness; no modelled property.",
    "internal/procstats/": "Peak RSS probes (Linux VmHWM, Windows GetProcessMemoryInfo); host telemetry with no modelled property.",
    "internal/transport/": "gRPC/stream transport plumbing; no modelled property.",
    "internal/hierarchical_krum.go": "Heuristic two-level Multi-Krum composition (per-tier Krum then root Krum). No Lean refinement and no safety claim: docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md records that the compositional guard is false, and this file is an explicit runtime heuristic covered by Go tests (internal/hierarchical_krum_test.go), not a formalized surface.",
    "internal/post_krum.go": "Optional post-Krum coordinate mean/trim/median runtime policy. No Lean refinement and no safety claim: docs/POST_KRUM_AGGREGATION.md documents it as empirical runtime policy; covered by Go tests (internal/post_krum_test.go) and the live replay evidence.",
    "internal/robust_agg.go": "Mean/TrimmedMean/Median aggregations in Go matching the numpy reference (sorted-per-coordinate trim/median, NaN/+-Inf reject, n<=2f mean fallback). No Lean refinement and no safety claim: covered by Go tests (internal/robust_agg_test.go) and parity-checked against the numpy reference in experiment.py; not a formalized surface.",
    "internal/reputation/": "Optional reputation/trusted-reference runtime policy (cumulative bias/dispersion history, reference-outlier/low-variance/collusion detection, trusted-reference residuals). No Lean refinement and no safety claim: it is an opt-in empirical runtime policy, default-off and fail-closed; covered by internal/reputation/reputation_test.go, cmd/reputationbench, and the live quiet/clean runs; not a formalized surface.",
    "internal/coherent_bias.go": "Additive MAD-based coherent-bias detector (CoherentBias) and robust-reduction selector (SelectReduction) for AG-01. No Lean refinement and no safety claim: it is a default-off empirical runtime helper that wires into no path (no default behavior change) and only classifies an update cloud and names a Stage-B reduction; covered by Go tests (internal/coherent_bias_test.go) and the adversarial evidence artifact results/go-live/evidence/adversarial-2026-12-26/coherent_bias_adversarial.json; not a formalized surface.",
}

ACKNOWLEDGED_OPEN_GAPS: dict[str, str] = {
    "internal/dpmechanism/": "DP mechanism library (clipping, calibration, Gaussian and sampled-Gaussian noise, accountant). The MECHANISM is now machine-checked in Lean -- LeanFormalization/GaussianMechanism.lean, matrix row 50, gives the RDP guarantee D_alpha(M(x) || M(x')) <= alpha*Delta^2/(2*sigma^2) for adjacent inputs, the calibration form, and a sensitivity negative control -- but this Go PIPELINE is still not refined: the clipping, the Box-Muller sampler over crypto/rand, and the concurrency-serialized budget check are unmodelled. docs/DP_RELEASE_BOUNDARY.md and docs/DP_PRODUCTION_POLICY.md record the remaining non-claims.",
    "internal/dpwire/": "Fixed-participation DP release helper. docs/DP_RELEASE_BOUNDARY.md states it is additive and wired into no path, so nothing is refined yet -- but the release predicate itself is unmodelled. Its mechanism layer is now formalized (matrix row 50); the wiring and the ledger file are not.",
    "internal/dpbatch/": "Fixed-participation DP batch facade over dpwire. It adds a narrow builder/ledger API and fail-closed tests, but no Lean refinement model; the mechanism layer is formalized (matrix row 50) while this Go pipeline is not.",
    "internal/energy/": "Host energy counters (Linux RAPL, explicit unavailable meters) and power-plan/governor/link-speed host facts. No modelled property; measurements are fail-closed and report unavailable rather than zero.",
    "internal/privacy/": "Orchestrator-side privacy controls; no Lean model and no matrix row.",
    "internal/crypto/": "Batch verification and cryptographic helpers on the attestation path; no Lean model.",
    "internal/mpc/": "Additive secret-sharing MPC used by the in-process ZK setup ceremony; no Lean model of the ceremony.",
    "internal/tee/": "TEE abstraction and its simulated provider. The simulated backend is not a hardware guarantee; no Lean model.",
    "internal/hbft/http_beacon.go": "HTTP transport for timestamp-bound Ed25519-signed epoch beacons. It is implemented and covered by httptest/fail-closed Go tests, but beacon transport, timestamp freshness policy, and signature verification are not modelled in Lean; matrix row 51 remains empirically_verified_integration. This is an acknowledged open refinement gap, not a covered refinement.",
    "internal/network/kex_hybrid.go": "Hybrid X25519+ML-KEM-768 key exchange and handshake wiring, now the default. Implemented and covered by Go tests (including downgrade denial and the transport probe), but there is no Lean refinement model of the hybrid KEX or its transcript binding; the PQC profile is an assurance-table claim, not a Lean theorem. Acknowledged open refinement gap, not a covered refinement.",
    "internal/network/classical_kex.go": "Classical X25519 implementation, compiled only under build tag mohawk_classical_kex together with MOHAWK_ALLOW_CLASSICAL_KEX=1 and never the default. Implemented and covered by gated Go tests, but no Lean refinement model; the downgrade path is an acknowledged open refinement gap.",
    "internal/network/classical_kex_enabled.go": "Build-tagged wiring that activates the classical implementation when the opt-in tag and flag are both present. Same caveats as classical_kex.go: no Lean model, not a default path. Acknowledged open refinement gap.",
    "internal/network/classical_kex_gate.go": "Fail-closed downgrade gate returning ErrClassicalDowngradeDenied when classical-only is requested without the tag and flag. Implemented and covered by Go tests (including the transport-probe negative control), but the gate logic itself is not modelled in Lean. Acknowledged open refinement gap, not a covered refinement.",
}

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
    # Pre-Krum coherent-exclusion heuristic detector (cosine max-clique).
    # Heuristic, not a Lean-refined core (no proof obligation); evidence = unit
    # tests + live AG-08 A/B, not a refinement surface.
    "internal/prekrum_coherent.go",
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
    if any(rel.startswith(prefix) for prefix in ACKNOWLEDGED_OPEN_GAPS):
        return "open_gap"
    return "unmapped"


def _validate_reasons() -> list[str]:
    """Both exemption tables must carry a real reason per entry.

    Without this the tables are an un-reviewed allowlist wearing a comment that
    claims otherwise, which is exactly how the DP production surface came to be
    excluded from coverage silently.
    """
    problems: list[str] = []
    for table, name in (
        (NON_REFINEMENT_PREFIXES, "NON_REFINEMENT_PREFIXES"),
        (ACKNOWLEDGED_OPEN_GAPS, "ACKNOWLEDGED_OPEN_GAPS"),
    ):
        for prefix, reason in table.items():
            if not reason.strip() or len(reason.strip()) < 20:
                problems.append(f"{name}[{prefix!r}] has no real reason")
    return problems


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


def audit_tree() -> tuple[list[str], list[tuple[str, str]], list[str], list[str]]:
    """Classify every non-test internal Go file and check declared evidence.

    Returns (unmapped, missing_evidence, open_gap_files, non_refinement_files).
    `open_gap_files` are files inside ACKNOWLEDGED_OPEN_GAPS: NOT covered by any
    Lean surface, and reported as such rather than folded into the
    non-refinement count.
    """
    all_files: list[str] = []
    for path in (REPO_ROOT / "internal").rglob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        all_files.append(path.relative_to(REPO_ROOT).as_posix())
    all_files.sort()

    unmapped = [rel for rel in all_files if classify(rel) == "unmapped"]
    open_gap_files = [rel for rel in all_files if classify(rel) == "open_gap"]
    non_refinement_files = [rel for rel in all_files if classify(rel) == "non_refinement"]
    missing_evidence: list[tuple[str, str]] = []
    for impl, evidence in REFINEMENT_SURFACES.items():
        if not (REPO_ROOT / impl).exists():
            missing_evidence.append((impl, "<implementation missing>"))
            continue
        for ev in evidence:
            if not (REPO_ROOT / ev).exists():
                missing_evidence.append((impl, ev))
    return unmapped, missing_evidence, open_gap_files, non_refinement_files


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
        "--fail-on-open-gaps",
        action="store_true",
        help=(
            "Also fail when a security/privacy/crypto surface listed in "
            "ACKNOWLEDGED_OPEN_GAPS is touched. Off by default: the gaps are "
            "documented, and gating their every edit would block unrelated work."
        ),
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

    reason_problems = _validate_reasons()
    if reason_problems:
        print("refinement coverage check failed: exemption tables are not reasoned")
        for problem in reason_problems:
            print(f"  - {problem}")
        return 1

    unmapped, missing_evidence, open_gap_files, non_refinement_files = audit_tree()

    if args.audit:
        # A tree-level audit is a property of the working tree, not of a diff, so
        # it must not require a resolvable base ref. It used to: `git diff
        # origin/main HEAD` ran before this branch, so `--audit` died with a
        # traceback in any job that had not fetched origin/main (the
        # verify-proofs.yml Lean job does not) and outside a git checkout
        # entirely. The diff is now best-effort and only annotates the report.
        try:
            changed = git_changed_files(args.base_ref, args.head_ref)
        except RuntimeError:
            changed = []
        changed_open_gaps = sorted(
            rel for rel in set(changed) if is_internal_go(rel) and classify(rel) == "open_gap"
        )
        for rel in unmapped:
            print(f"unmapped: {rel}")
        for impl, ev in missing_evidence:
            print(f"missing evidence: {impl} -> {ev}")
        print("refinement coverage audit")
        print(f"  covered surfaces: {len(REFINEMENT_SURFACES)}")
        print(
            f"  non-refinement infrastructure (no proof obligation): "
            f"{len(non_refinement_files)} file(s)"
        )
        print(
            f"  ACKNOWLEDGED OPEN GAPS (no refinement surface covers them): "
            f"{len(open_gap_files)} file(s)"
        )
        for prefix in sorted(ACKNOWLEDGED_OPEN_GAPS):
            n = sum(1 for rel in open_gap_files if rel.startswith(prefix))
            if n:
                print(f"    - {prefix} ({n} file(s)): {ACKNOWLEDGED_OPEN_GAPS[prefix]}")
        if changed_open_gaps:
            print(f"  open-gap files touched by this change: {', '.join(changed_open_gaps)}")
        if not unmapped and not missing_evidence:
            print(
                "  no unmapped internal Go files; declared evidence present. "
                "The open gaps above are the surface this gate does NOT cover."
            )
        return 0

    changed = git_changed_files(args.base_ref, args.head_ref)
    changed_unmapped, changed_missing, evidence_not_updated = check_changed(
        changed, strict=args.strict
    )
    unmapped = sorted(set(unmapped) | set(changed_unmapped))
    missing_evidence = sorted(set(missing_evidence) | set(changed_missing))

    changed_open_gaps = sorted(
        rel for rel in set(changed) if is_internal_go(rel) and classify(rel) == "open_gap"
    )

    ok = not unmapped and not missing_evidence and not evidence_not_updated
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
                    "non_refinement_files": len(non_refinement_files),
                    "open_gap_files": open_gap_files,
                    "acknowledged_open_gaps": {
                        prefix: {
                            "files": sum(1 for rel in open_gap_files if rel.startswith(prefix)),
                            "reason": reason,
                        }
                        for prefix, reason in sorted(ACKNOWLEDGED_OPEN_GAPS.items())
                    },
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
                f"{len(non_refinement_files)} non-refinement file(s), "
                f"{len(open_gap_files)} file(s) in acknowledged open-gap areas (not covered)"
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
    if args.fail_on_open_gaps and (changed_open_gaps or open_gap_files):
        print(
            "refinement coverage check failed: acknowledged open-gap surfaces exist "
            f"({len(open_gap_files)} file(s)) -- build the Lean model or narrow the claim"
        )
        return 1
    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
