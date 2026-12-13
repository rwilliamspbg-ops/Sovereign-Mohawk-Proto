# Assurance Status

> **Frozen 2026-12-04; formal-verification row amended 2026-12-13 (v1.3 toolchain-trust disclosure).** Companion to [Claim Boundary v1](CLAIM_BOUNDARY_V1.md).
> Basis: `main` at `d057ee280` plus the two documents in this PR. Every row is
> a status, not a score. A row moves only when a named artifact is added or a
> named engagement completes; CI green is not evidence of the row.

**Legend.** **Established** = a named artifact exists and says this. **Partial** =
some evidence exists but does not cover the stated scope. **None** = no evidence
of the stated kind. **Not claimed** = the repository explicitly does not assert it.

## Table

| Dimension | Status | Best evidence | What it does **not** establish |
|---|---|---|---|
| Independent external security audit | **None** | `AUDITS.md` (no reviewers); `docs/CERTIK_AUDIT_SUMMARY.md` — CertiK is a **handoff**; final findings and remediation sign-off are **PENDING** as of 2026-03-31. | That any external party reviewed, found, or cleared the code. A handoff package is not an audit. |
| Independent formal review | **None** | `README.md:40-54` — actively seeking reviewers; `AUDITS.md` has no credited reviewer. | That the Lean development has been independently checked. |
| Lean formal verification | **Established, conditional** | `docs/FORMAL_CLAIM_BOUNDARY.md` (49 rows; 39 with a machine-checked core per the generated document) and `results/proofs/formal_validation_report.json` (7 top-level claims; no-`sorry`/no-`axiom` scan). Eight declarations additionally carry the `native_decide`/`Lean.ofReduceBool` toolchain trust (all negative controls or IEEE-754 testbed lemmas; enumerated in `CLAIM_BOUNDARY_V1.md` §4 and enforced by `scripts/ci/check_native_decide_trust.py`); no matrix-cited capstone carries it. Four explicit standing hypotheses: `FloatOrderLaws`, `Fact (Nat.Prime q)`, `SchnorrDLHard`, `Ed25519GroupLaws`. | A proof of the Go binary, of the production ZK/Ed25519 libraries, or of any claim outside the stated models. |
| Go↔Lean correspondence | **Partial / empirical** | Pinned vectors and replayed traces in `proofs/` and `results/refinement/` (index: `results/refinement/README.md`; coverage: `reports/refinement_coverage.md`). | A machine-checked cross-language equality. Lean cannot invoke Go; correspondence is exercised, not proved. |
| Largest reproducible scale | **Partial** | 500-node TPM-gated FL scale test (2026-02-23; 100/250/500 tiers, 5 rounds, 15% Byzantine, 217 ms/round at 500) and a 500-pod **single-host** Kind cluster. The 1,500-node figure is a CI swarm profile; 10k is a synthetic smoke. | Production operation, WAN, 10k/10M deployment, or a general scaling law. The 500-pod cluster is single-host. |
| Multi-host / WAN evidence | **None** | `docs/LAN_MULTIHOST_READINESS_2026-11-28.md` records bidirectional reachability and TCP timing only; it explicitly states no stack was launched, no agents registered, no gradients submitted. | Any multi-host federation, cross-site latency, or WAN behaviour. |
| Performance (ZK / aggregation) | **Partial / point-in-time** | Two ZK artifacts: `results/zk/weight-proof-latest.json` (legacy compatibility `WeightUpdateCircuit`: 1.703 ms verify / 55.5 ms prove; 11,165 constraints; 2026-12-01) and `results/zk/weight-proof-seeded-latest.json` (optional seeded `WeightUpdateCircuitSeeded`, PR #496: 0.902 ms verify / 80.19 ms prove / ~131.7 s development setup; 18,341 constraints; 2026-12-03). `captured_artifacts/...`: 30.63 µs Multi-Krum; 373 ms at 1,500 CI swarm; 217 ms at 500 in the scale test. | Production hardware, sustained load, a real trusted setup, or a production-grade setup. The seeded mode is optional, not default. No 10 ms verifier is claimed. |
| Security controls in code | **Partial** | Fail-closed verifier boot by default; PQC transport/epoch defaults; TPM attestation and utility-ledger controls in `SECURITY.md` and `docs/`. TPM is stubbed/abstracted on some platforms; the legacy `genesisVK` path is a deprecated commitment-less fallback. | Absence of vulnerabilities, hardware attestation independence, or security of the production Ed25519/ZK libraries. No external red team. |
| Supply-chain / release provenance | **Partial** | CI uses mostly SHA-pinned actions, SBOM generation, Trivy/govulncheck, CodeQL, and a SLSA provenance/signing workflow (`release-assets.yml`, `slsa-provenance-and-signing.yml`). No reviewed, signed GA release artifact exists in this pass. | That a released artifact was independently built, signed, or attested. Release posture is not the same as a completed release audit. |
| Compliance (EU AI Act) | **Not claimed** | `COMPLIANCE.md` is an engineering control matrix and states it is not legal advice and asserts no conformity or CE marking. | Legal conformity, notified-body review, or certification. |
| Attestation integrity | **Partial** | Go-live attestations are `self_attested` with `independent_review: false`; the latest go-live gate runs in `advisory` host-preflight mode with warnings for UDP/sysctl tuning and unexpected public TCP listeners. | That attestations were independently verified or that the host was production-tuned. |
| Documentation consistency | **In progress** | `docs/CLAIM_BOUNDARY_V1.md` and this table are the control documents; README/SECURITY/website/paper consistency pass is the output of the claim-surface and assurance work. | That every public surface has been reconciled yet. |

## Rules for changing this table

1. Do not upgrade a row from **None** or **Partial** on the basis of a workflow,
   a badge, a self-attestation, or a plan.
2. An upgrade requires: named engagement/artifact, scope, date, and a link that a
   third party can open.
3. If evidence is weaker than the row text, narrow the row. Do not add caveats
   elsewhere to compensate.
4. This table is frozen with v1. Changes are versioned and applied with the
   consistency pass; subagents may propose rows, not edit this file.