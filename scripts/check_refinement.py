#!/usr/bin/env python3
"""Basic refinement alignment checks between Lean specification and Go implementation.

This script provides a machine-enforced drift check for critical symbols/files.
"""

from __future__ import annotations

import argparse
import json
import re
from pathlib import Path

REQUIRED_LEAN_FILES = {
    "Specification/System.lean": [
        "structure Node",
        "structure Swarm",
        "structure Message",
        "structure RDPState",
        "def honestGradient",
        "def multiKrumSelectImpl",
        "def totalBytes",
        "def rdpCompose",
    ],
    "Specification/Privacy.lean": [
        "def composeRDP",
        "def rdpAccountant",
        "theorem composeRDP_append",
        "theorem composeRDP_nonneg",
    ],
    "Specification/Communication.lean": [
        "def hierarchicalProtocol",
        "def communicationUpperBound",
        "theorem communication_bound",
    ],
    "Refinement/MultiKrum.lean": [
        "theorem go_neighbors_valid",
        "theorem go_neighbors_no_clamp",
    ],
    "Refinement/MultiKrumAlgorithm.lean": [
        "def mkEffectiveM",
        "def mkAggregateCommittee",
        "def mkDecrementLoop",
        "theorem mkEffectiveM_eq_min",
        "theorem mkEffectiveM_default_unaffected",
        "theorem mkAggregateCommittee_never_caps_f",
        "theorem mkDecrementLoop_ne_self_of_neg_guard",
        "theorem mkRejects_iff_finiteCount_lt_effectiveM",
        "theorem mkNoRejection_of_allFinite",
        "theorem mkSelected_eq_take",
        "theorem mkRanked_pairwise",
        "theorem mkSelectedScores_eq_take_projected",
        "theorem mkKrumScore_eq_sum_k_nearest",
        "theorem mkKrumScore_eq_row_take",
        "theorem mkCappedScore_collapse",
    ],
    "Refinement/RDPAccountant.lean": [
        "def accountantSpec",
        "def accountantImpl",
        "theorem accountant_impl_refines_spec",
        "theorem accountant_impl_append",
        "theorem accountant_impl_monotone_append",
        "theorem accountant_impl_preserves_budget",
        "theorem rdpToApproxDP_mono",
        "theorem rdp_budget_conversion_shift",
    ],
    "Refinement/RDPLogBound.lean": [
        "theorem log_residual_bound",
        "theorem rdpLog_sandwich",
        "theorem rdpToApproxDP_bound",
    ],
    "Refinement/Transport.lean": [
        "def transportSpecBytes",
        "def transportImplBytes",
        "theorem transport_impl_bounded",
    ],
    "Refinement/Straggler.lean": [
        "def stragglerSpecBound",
        "def stragglerImplCorrelated",
        "theorem straggler_impl_correlated_refines_spec",
        "theorem straggler_impl_le_spec",
        "theorem straggler_impl_le_spec_out_of_range",
        "theorem straggler_independent_refines_spec",
        "theorem straggler_independent_le_correlated",
        "theorem straggler_adversarial_matches_spec",
        "theorem stragglerChernoffEnvelope_le_one",
    ],
    "Refinement/DLP.lean": [
        "def dlpSpecVerify",
        "def dlpImplVerify",
        "theorem dlp_impl_refines_spec",
        "theorem dlp_impl_complete",
    ],
    "Refinement/Convergence.lean": [
        "def convergenceSpecEnvelope",
        "def convergenceImplEnvelope",
        "theorem effectiveThreshold_eq_envelope",
        "theorem convergence_impl_refines_spec",
        "theorem convergence_impl_floor_ge_spec",
        "theorem convergence_impl_floor_ge_zero",
        "theorem convergence_refines_spec_hhet_needed",
        "theorem convergence_floor_npos_needed",
        "theorem convergence_envelope_rounds_monotone",
    ],
    "Refinement/ZKCircuit.lean": [
        "structure ZKSpec",
        "def zkSpecRelation",
        "def zkSpecVerify",
        "def zkImplVerify",
        "def weightImplVerify",
        "def weightImplProve",
        "theorem weight_impl_accept_iff",
        "theorem weight_impl_complete",
        "theorem weight_impl_binding",
        "theorem weight_impl_rejects_zero_dataset",
        "theorem weight_impl_rejects_wrong_hash",
        "structure Groth16KnowledgeSound",
        "theorem weight_impl_accepts_without_relation",
        "theorem weight_honest_statement_of_relation",
        "theorem weight_honest_statement_iff_relation",
        "theorem groth16KnowledgeSound_uninhabited",
        "theorem groth16KnowledgeSound_iff_acceptance_implies_honest",
        "theorem weightImplVerify_eq_verifyWeight",
        "theorem weight_impl_external_soundness_composition",
        "theorem weight_impl_external_soundness_composition_consistent",
        "theorem zk_impl_accept_iff",
        "theorem zk_spec_verify_iff",
        "theorem zk_preimage_unique",
        "theorem zk_preimage_unique_bn254",
        "theorem zk_impl_rejects_wrong_vk",
        "theorem zk_impl_rejects_wrong_commitment",
        "theorem zk_impl_rejects_wrong_circuit_vk",
        "def zkField",
        "def zkMiMCConstants",
        "theorem zk_impl_refines_spec",
        "theorem zk_block_cipher_preimage_unique",
        "theorem zk_block_cipher_injective_bn254",
        "theorem zk_impl_complete",
        "theorem zk_mimc_real_round_injective",
    ],
    "LeanFormalization/Theorem5Cryptography.lean": [
        "def weightHash",
        "def sumSq",
        "structure WeightPublicInputs",
        "structure WeightWitness",
        "structure WeightStatement",
        "structure WeightProof",
        "def deriveWeightStatement",
        "def WeightRelation",
        "def proveWeight",
        "def verifyWeight",
        "theorem theorem_weight_derived_hashes",
        "theorem theorem_weight_relation_of_derived",
        "theorem theorem_weight_completeness",
        "theorem theorem_weight_binding",
        "theorem theorem_weight_norm_guard",
        "theorem theorem_weight_norm_violation_rejected",
        "theorem theorem_weight_zero_dataset_rejected",
        "theorem theorem_weight_length_mismatch_rejected",
        "theorem theorem_weight_gradient_out_of_range_rejected",
        "theorem theorem_weight_noise_out_of_range_rejected",
        "theorem theorem_weight_norm_bound_out_of_range_rejected",
        "theorem theorem_weight_noise_norm_bound_out_of_range_rejected",
        "theorem theorem_weight_acceptance_no_witness",
        "theorem theorem_weight_external_soundness_composition",
        "theorem theorem_weight_agreement_unrestricted_inconsistent",
    ],
    "LeanFormalization/CommitteeSamplingModel.lean": [
        "def Committee",
        "def byzantineCount",
        "def uniformCommitteeProb",
        "theorem committee_card",
        "theorem hypergeometricTail_self",
        "theorem hypothetical_tail_le_bound",
        "theorem hypothetical_union_bound",
    ],
    "Refinement/BFT.lean": [
        "def bftSpecSafe",
        "def bftImplSafe",
        "theorem bft_impl_refines_spec",
        "theorem bft_gap_witness",
        "theorem bft_concrete_guard",
    ],
    "Refinement/CommitteeElectionPath.lean": [
        "def beBytes",
        "def be64",
        "def be32",
        "def lp",
        "def rootPreimage",
        "def rootPreimageWithTag",
        "def beaconPreimage",
        "def alpha",
        "def score",
        "def scoreKeys",
        "def goElectPath",
        "theorem beBytes_inj",
        "theorem be64_inj",
        "theorem be32_inj",
        "theorem lp_inj",
        "theorem flatMap_lp_inj",
        "theorem rootPreimage_prefix",
        "theorem rootPreimage_suffix",
        "theorem rootPreimage_inj",
        "theorem rootPreimage_append",
        "theorem rootPreimageWithTag_ignored_tag",
        "theorem beaconPreimage_split",
        "theorem beaconPreimage_prefix",
        "theorem beaconPreimage_incl_ne",
        "theorem alpha_inj_of_hash32",
        "theorem alpha_tag_ne",
        "theorem scoreKeys_eq_32",
        "theorem goSelected_eq_oracle_of_32",
        "theorem selectCommittee_perm_eq",
        "theorem goElectPath_invalidTarget",
        "theorem goElectPath_underQuorum",
        "theorem goElectPath_ok",
        "theorem goElectPath_ok_32",
        "theorem goElectPath_perm_eq",
        "def goPath",
        "theorem goPath_correspondence",
    ],
    "Refinement/FederationCommitteeAggregation.lean": [
        "inductive cAOutcome",
        "def cA",
        "theorem cADecrement_eq_self_of_guard",
        "theorem cADecrement_lt_of_neg_guard",
        "theorem cA_aggregate_of_guard",
        "theorem cA_reject_of_neg_guard",
        "theorem cA_reject_iff",
        "theorem cA_aggregate_eq_configured",
        "theorem cA_aggregate_leaves_two_out",
        "theorem nodup_take_of_nodup",
        "theorem cARanked_perm",
        "theorem cARanked_length",
        "theorem cASelected_length",
        "theorem cASelected_nodup",
        "theorem cAAggregate_eq_mean",
        "theorem cAAggregate_eq_mkAggregate",
        "theorem cAAggregate_eq_sum_div",
        "theorem cAAggregate_perm",
        "theorem cAAggregate_float_refines",
    ],
    "Refinement/CommitteeAdaptiveCorruption.lean": [
        "def N",
        "def k",
        "def b",
        "def committeeCount",
        "def committeesContainingPool",
        "def poolPerEpoch",
        "def p",
        "def iidPerEpoch",
        "def adaptiveSuccessAfter",
        "theorem committeeCount_eq",
        "theorem committeesContainingPool_eq",
        "theorem poolPerEpoch_eq",
        "theorem iidPerEpoch_eq",
        "theorem poolPerEpoch_lt_iidPerEpoch",
        "theorem adaptiveSuccessAfter_100_gt_one_half",
        "theorem adaptiveSuccessAfter_100_gt_iidPerEpoch",
    ],
    "Refinement/Ledger.lean": [
        "def transferSpec",
        "def transferImpl",
        "theorem transfer_impl_refines_spec",
        "theorem transferSum_conserves",
        "theorem transfer_impl_conserves_total",
    ],
}

REQUIRED_GO_FILES = {
    "internal/multikrum.go": [
        r"func\s+MultiKrumSelect\s*\(\s*updates\s+\[\]\[\]float64\s*,\s*f\s+int\s*,\s*m\s+int\s*\)\s*\(\s*\[\]int\s*,\s*\[\]float64\s*,\s*error\s*\)",
        r"func\s+MultiKrumAggregate\s*\(\s*updates\s+\[\]\[\]float64\s*,\s*f\s+int\s*,\s*m\s+int\s*\)\s*\(\s*\[\]float64\s*,\s*\[\]int\s*,\s*\[\]float64\s*,\s*error\s*\)",
    ],
    "internal/rdp_accountant.go": [
        r"func\s+\(\s*a\s+\*RDPAccountant\s*\)\s+RecordStepRat\s*\(\s*epsilon\s+\*big\.Rat\s*\)",
        r"func\s+\(\s*a\s+\*RDPAccountant\s*\)\s+CheckBudget\s*\(\s*\)\s*error",
    ],
    "internal/network/transport.go": [
        r"func\s+NewHost\s*\(\s*ctx\s+context\.Context\s*,\s*cfg\s+Config\s*\)\s*\(\s*corehost\.Host\s*,\s*error\s*\)",
    ],
    "internal/token/ledger.go": [
        r"func\s+\(\s*l\s+\*Ledger\s*\)\s+TransferWithControls\s*\(\s*from\s+string\s*,\s*to\s+string\s*,\s*amount\s+float64\s*,\s*opts\s+TransferOptions\s*\)\s*\(\s*Tx\s*,\s*error\s*\)",
    ],
}


def ensure_file(path: Path) -> None:
    if not path.exists():
        raise FileNotFoundError(f"missing required file: {path}")


def check_lean_symbols(proofs_root: Path) -> dict[str, list[str]]:
    missing: dict[str, list[str]] = {}
    for rel_file, symbols in REQUIRED_LEAN_FILES.items():
        abs_file = proofs_root / rel_file
        ensure_file(abs_file)
        text = abs_file.read_text(encoding="utf-8")
        not_found = [symbol for symbol in symbols if symbol not in text]
        if not_found:
            missing[rel_file] = not_found
    return missing


def check_go_symbols(repo_root: Path) -> dict[str, list[str]]:
    missing: dict[str, list[str]] = {}
    for rel_file, patterns in REQUIRED_GO_FILES.items():
        abs_file = repo_root / rel_file
        ensure_file(abs_file)
        text = abs_file.read_text(encoding="utf-8")
        not_found = [pattern for pattern in patterns if re.search(pattern, text) is None]
        if not_found:
            missing[rel_file] = not_found
    return missing


def main() -> int:
    parser = argparse.ArgumentParser(description="Check Lean/Go refinement alignment")
    parser.add_argument("--lean", required=True, help="Path to Lean specification file")
    parser.add_argument(
        "--go",
        required=True,
        help="Path to repository root or internal directory",
    )
    parser.add_argument("--json", action="store_true", help="Emit JSON output")
    args = parser.parse_args()

    lean_file = Path(args.lean).resolve()
    ensure_file(lean_file)

    go_path = Path(args.go).resolve()
    if go_path.name == "internal":
        repo_root = go_path.parent
    else:
        repo_root = go_path

    # Expecting --lean to point to proofs/Specification/System.lean or a sibling file.
    # We use it to resolve the proofs root and validate all required spec/refinement files.
    proofs_root = lean_file.parents[1]
    lean_missing = check_lean_symbols(proofs_root)
    go_missing = check_go_symbols(repo_root)

    ok = not lean_missing and not go_missing
    result = {
        "ok": ok,
        "lean_file": str(lean_file),
        "proofs_root": str(proofs_root),
        "lean_files_checked": sorted(REQUIRED_LEAN_FILES.keys()),
        "go_files_checked": sorted(REQUIRED_GO_FILES.keys()),
        "lean_missing": lean_missing,
        "go_missing": go_missing,
    }

    if args.json:
        print(json.dumps(result, indent=2, sort_keys=True))
    else:
        if ok:
            print("refinement check passed")
        else:
            print("refinement check failed")
            if lean_missing:
                print("  missing Lean symbols:")
                for rel_file, symbols in lean_missing.items():
                    print(f"    - {rel_file}")
                    for symbol in symbols:
                        print(f"      - {symbol}")
            if go_missing:
                print("  missing Go symbols:")
                for rel_file, patterns in go_missing.items():
                    print(f"    - {rel_file}")
                    for pattern in patterns:
                        print(f"      - {pattern}")

    return 0 if ok else 1


if __name__ == "__main__":
    raise SystemExit(main())
