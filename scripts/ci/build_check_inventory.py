#!/usr/bin/env python3
"""Build the #699 check inventory for recent PRs (#664-#716).

Queries the pull-request status check rollups via ``gh``, classifies every
check run as required / advisory / structural-skip, and attaches the claim
the check substantiates.  Output is a CSV suitable for review and for diffing
when the gate set changes.

Usage:
    python3 scripts/ci/build_check_inventory.py --out docs/ci/check-inventory-664-716.csv

Requires ``gh`` authenticated against the repository.  This is a reporting
tool; it does not change any branch protection or workflow setting.
"""

from __future__ import annotations

import argparse
import csv
import json
import subprocess
import sys
from pathlib import Path
from typing import Any

REPO = "rwilliamspbg-ops/Sovereign-Mohawk-Proto"
LOW, HIGH = 664, 716

REQUIRED = {
    "build-and-test",
    "go-test",
    "lint",
    "markdown-link-check",
    "Analyze (CodeQL) (go)",
    "Analyze (CodeQL) (python)",
    "full-validation-fast",
    "pin-check",
    "artifact-sync-check",
    "validate-sync",
    "govulncheck",
    "trivy-fs",
    "go-vulncheck",
    "dependency-review",
}

STRUCTURAL_SKIP = {
    "Attach Performance Evidence to Release",
    "fedavg-baseline-main",
}

ADVISORY_PATH_FILTERED = {
    "fuzz",
    "mutation",
    "proof-regression-check",
    "theorem-dependency-audit",
    "ed25519-vector-gate",
    "verify-lean-formalization",
    "verify-lean-formalizations",
    "verify-links",
    "float-order-assumption-gate",
    "hbft-trace-verify",
    "seeded-circuit",
    "web-test",
    "Workflow and Script Smoke",
    "race",
    "Benchmark Evidence Check",
}

CLAIMS: dict[str, str] = {
    "build-and-test": "Go build + unit tests on the PR head; code compiles and existing tests pass.",
    "go-test": "Go test suite (non-race); behavioural tests pass.",
    "go-test-race": "Race detector over the Go suite; no data races in tested packages (not a proof).",
    "lint": "golangci-lint + Python black/flake8 + generated gRPC doc sync; style/format and doc drift.",
    "markdown-link-check": "Markdown links resolve; documentation links are not broken.",
    "Analyze (CodeQL) (go)": "CodeQL static analysis for Go; no new CodeQL alerts (not a proof).",
    "Analyze (CodeQL) (python)": "CodeQL static analysis for Python; no new CodeQL alerts (not a proof).",
    "CodeQL": "Aggregated CodeQL analysis; no new alerts across analysed languages (not a proof).",
    "full-validation-fast": "Required formal/validation job: Lean build+lint, placeholder/native_decide scans, Ed25519 vectors, claim transitions/counts, refinement alignment, correspondence vectors, FIPS and full validation suite; formal claim surface builds and matches claims.",
    "pin-check": "GitHub Actions / toolchain pins; supply-chain pinning is intact.",
    "artifact-sync-check": "Artifact manifest and summary are in sync with their generators.",
    "validate-sync": "Validation scripts/config are in sync with their inputs; no silent drift.",
    "govulncheck": "Go vulnerability scan; no known vulnerable dependencies in the build.",
    "go-vulncheck": "Go vulnerability check; no known vulnerable dependencies in the build.",
    "trivy-fs": "Trivy filesystem scan; no known filesystem vulnerabilities.",
    "dependency-review": "Dependency review of PR dependency changes; no unapproved/new vulnerable dependencies.",
    "swarm-integration-suite": "Swarm integration suite; multi-node integration behaviour.",
    "Kani formal verification (Rust)": "Kani bounded-model checks for Rust; Rust safety properties within bounds (not Lean).",
    "Generate Orchestrator OpenAPI": "Committed OpenAPI spec matches generated output; API docs are current.",
    "Performance Regression Gate": "Performance thresholds; no regression beyond declared thresholds (not a proof).",
    "Build Performance Evidence Index": "Performance evidence index builds; evidence artifacts are present and well-formed.",
    "Chaos Readiness (tpm-metrics)": "Chaos readiness smoke for tpm-metrics; component starts/responds.",
    "Chaos Readiness (orchestrator)": "Chaos readiness smoke for orchestrator; component starts/responds.",
    "Chaos Readiness (prometheus)": "Chaos readiness smoke for prometheus; component starts/responds.",
    "Chaos Readiness (grafana)": "Chaos readiness smoke for grafana; component starts/responds.",
    "Research Readiness Invariants": "Research readiness invariant assertions hold.",
    "Validate Evidence Dry Run Bundle": "Evidence bundle dry-run validation; bundle structure/integrity checks pass.",
    "fedavg-benchmark-compare": "FedAvg benchmark comparison; numbers match committed evidence.",
    "artifact-summary-stale-check": "Artifact summary freshness; summary is not stale.",
    "Benchmark Evidence Check": "Committed benchmark evidence is generated, strict JSON and host-clean (advisory per #701).",
    "proof-regression-check": "Lean proof metric regression versus base; no theorem proof-complexity regression beyond thresholds.",
    "theorem-dependency-audit": "Lean theorem dependency/import-cycle audit; dependency graph remains intended/acyclic.",
    "ed25519-vector-gate": "Ed25519 RFC 8032 vectors and negative controls; verifier vectors still pass.",
    "verify-lean-formalization": "Lean formalization verification (non-required sibling of the formal gate); build/claims.",
    "verify-lean-formalizations": "Lean formalization verification (non-required sibling of the formal gate); build/claims.",
    "verify-links": "Formal documentation links resolve.",
    "float-order-assumption-gate": "FloatOrderLaws assumption-boundary check; float assumption docs/code stay aligned.",
    "hbft-trace-verify": "HBFT trace verification; recorded traces match the simulator model.",
    "seeded-circuit": "Seeded circuit gate; seeded circuit artifact/claim consistency.",
    "web-test": "Web/UI tests; web UI tests pass.",
    "Workflow and Script Smoke": "Workflow/script smoke tests; CI scripts still parse and run.",
    "race": "Race detector in the stress workflow; race-freedom in the stressed path.",
    "mutation": "Mutation testing (advisory); does NOT establish a kill rate or mutation-score claim.",
}


def classify(name: str) -> str:
    if name in REQUIRED:
        return "required"
    if name in STRUCTURAL_SKIP:
        return "structural-skip"
    if name in ADVISORY_PATH_FILTERED:
        return "advisory (path-filtered, not required)"
    return "advisory (not required)"


def claim(name: str) -> str:
    return CLAIMS.get(name, "No dedicated claim recorded; informational status only.")


def fetch_prs() -> list[dict[str, Any]]:
    proc = subprocess.run(
        [
            "gh",
            "pr",
            "list",
            "--state",
            "all",
            "--limit",
            "100",
            "--json",
            "number,title,state,mergedAt,statusCheckRollup",
        ],
        capture_output=True,
        text=True,
        check=True,
    )
    return json.loads(proc.stdout)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--out", default="docs/ci/check-inventory-664-716.csv")
    args = parser.parse_args(argv)

    prs = [p for p in fetch_prs() if LOW <= int(p["number"]) <= HIGH]
    prs.sort(key=lambda p: int(p["number"]))

    out = Path(args.out)
    out.parent.mkdir(parents=True, exist_ok=True)
    rows = 0
    with out.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.writer(fh)
        writer.writerow(
            ["pr", "state", "check", "conclusion", "classification", "claim"]
        )
        for pr in prs:
            rollup = pr.get("statusCheckRollup") or []
            for check in rollup:
                name = check.get("name")
                if not name:
                    continue
                conclusion = check.get("conclusion") or check.get("status") or ""
                writer.writerow(
                    [
                        pr["number"],
                        pr["state"],
                        name,
                        conclusion,
                        classify(name),
                        claim(name),
                    ]
                )
                rows += 1

    print(f"wrote {rows} rows for {len(prs)} PRs to {out}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
