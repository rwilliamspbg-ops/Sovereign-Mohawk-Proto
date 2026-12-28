#!/usr/bin/env python3
"""Regression tests for the refinement symbol manifest.

The manifest in `scripts/check_refinement.py` is the drift guard for the
bridges named by matrix rows 13, 15, 21, and 22. This test fails if a row's
key Lean symbols drop out of the manifest, or if the real gate stops passing
on the current tree.
"""

from __future__ import annotations

import importlib.util
import json
import subprocess
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parents[3]
SCRIPT = REPO_ROOT / "scripts" / "check_refinement.py"
LEAN = REPO_ROOT / "proofs" / "Specification" / "System.lean"
GO = REPO_ROOT / "internal"


def load_manifest() -> dict[str, list[str]]:
    spec = importlib.util.spec_from_file_location("check_refinement", SCRIPT)
    assert spec is not None and spec.loader is not None
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module.REQUIRED_LEAN_FILES


def check(condition: bool, message: str) -> None:
    if not condition:
        raise SystemExit(f"FAIL: {message}")
    print(f"  ok: {message}")


EXPECTED = {
    "Refinement/RDPAccountant.lean": {
        "def accountantSpec",
        "def accountantImpl",
        "theorem accountant_impl_refines_spec",
        "theorem accountant_impl_append",
        "theorem accountant_impl_monotone_append",
        "theorem accountant_impl_preserves_budget",
        "theorem rdpToApproxDP_mono",
        "theorem rdp_budget_conversion_shift",
    },
    "Refinement/RDPLogBound.lean": {
        "theorem log_residual_bound",
        "theorem rdpLog_sandwich",
        "theorem rdpToApproxDP_bound",
    },
    "Refinement/Ledger.lean": {
        "def transferSpec",
        "def transferImpl",
        "theorem transfer_impl_refines_spec",
        "theorem transferSum_conserves",
        "theorem transfer_impl_conserves_total",
    },
    "LeanFormalization/Theorem5Cryptography.lean": {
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
    },
    "Refinement/ZKCircuit.lean": {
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
    },
}


def test_manifest_covers_rows_13_15_21_22() -> None:
    required = load_manifest()
    for rel_file, symbols in EXPECTED.items():
        check(rel_file in required, f"{rel_file} is in the refinement manifest")
        missing = symbols - set(required.get(rel_file, []))
        check(not missing, f"{rel_file} includes all expected symbols (missing: {sorted(missing)})")


def test_real_gate_passes() -> None:
    proc = subprocess.run(
        [
            sys.executable,
            str(SCRIPT),
            "--lean",
            str(LEAN),
            "--go",
            str(GO),
            "--json",
        ],
        capture_output=True,
        text=True,
    )
    check(proc.returncode == 0, f"real refinement gate passes (rc={proc.returncode})")
    result = json.loads(proc.stdout)
    check(result["lean_missing"] == {}, "real gate reports no missing Lean symbols")
    checked = set(result["lean_files_checked"])
    check(
        set(EXPECTED) <= checked,
        "real gate checks every row-13/15/21/22 manifest file",
    )


def main() -> int:
    print("refinement symbol manifest tests")
    test_manifest_covers_rows_13_15_21_22()
    test_real_gate_passes()
    print("refinement symbol manifest tests passed")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
