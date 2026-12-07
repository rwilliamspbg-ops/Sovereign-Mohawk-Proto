# Proposal Claim Ledger — Day 1 Pre-Seed

**Status:** Pre-seeded 2026-12-07. The NSF Project Summary/Project Description has not been received. This ledger covers the repository claim surfaces and the evidence gaps that any proposal section must honor; it is not a substitute for section-by-section review of the submission.

**Authority:** `proofs/FORMAL_TRACEABILITY_MATRIX.md` (49 rows) is the source of truth for what is formalized, proven, and tested. `docs/FORMAL_CLAIM_BOUNDARY.md` is generated from it; CB v1 and the paper are display surfaces. Where a display surface conflicts with the matrix, the matrix wins and the display surface is `[STALE]`. Empirical/artifact claims resolve to `EVIDENCE_INDEX.md` and `reports/evidence_gaps.md`; the matrix does not cover scale measurements.

**Rule:** Every formal claim must resolve to a matrix row; every number must also resolve to an `EVIDENCE_INDEX.md` entry. If a formal claim resolves to neither, it is a defect until reclassified. CB v1 remains frozen as the public claim surface, but it is subordinate to the matrix: this ledger proposes corrections to CB v1 (a v1.3), not edits to the matrix.

**Matrix pin:** `proofs/FORMAL_TRACEABILITY_MATRIX.md` @ `5654dbc22`, blob `bb6ca598` — on `main`, identical to `HEAD`. The Dec 2 copies under `results/proofs/` are ignored build artifacts and predate the domain-separation and seeded-Lean changes; do not cite them.

## 1. Classes

- **[STALE CLAIM]** — references pre-Dec 2026 architecture, a superseded circuit/figure, or a superseded artifact.
- **[OVERCLAIM / BOUNDARY VIOLATION]** — asserts a guarantee the evidence does not support (deterministic composition, production SRS, measured 373 ms, external audit, 3/3 TPM platforms, etc.).
- **[MISSING FEASIBILITY HOOK]** — describes current code without framing the remaining Phase I R&D risk (Universal SRS migration, multi-host/WAN validation, TPM platform evidence, 10k/10M synthetic vs deployment).

Every row must end as **Before → After → Justification**, or as an explicit “keep” with the matrix row (or CB non-claim / evidence ID) citation.

## 2. Already reconciled — do not re-open

These were applied and verified in the working tree on 2026-12-07.

| Patch | Location | Verified state |
|---|---|---|
| P-01 | `README.md:7` | Points to `docs/CLAIM_BOUNDARY_V1.md` as authoritative |
| P-02 | `README.md:514` | “default deployment-profile enforcement (release-candidate scope; not a production-hardening guarantee)” |
| P-03 | `README.md:1324` | “audit handoff package; final external findings … pending, not a completed audit” |
| P-04 | `SECURITY.md:24` | Per-tier precondition; no global Byzantine tolerance |
| P-05/P-06 | `docs/ACADEMIC_PAPER.md:50` | “Go runtime … local and single-host research testbeds, not a production-hardened deployment”; 0 occurrences of the old phrase |
| P-07 | `docs/DoD_Alignment_Addendum.md:23` | CertiK handoff; findings/sign-off pending |
| P-08 | `docs/DoD_Alignment_Addendum.md:19` | TPM platform-specific; not a Zero Trust certification |
| P-09 | `docs/DoD_Alignment_Addendum.md:24` | Model-level Lean results; not the Go binary, Groth16 soundness, or unconditional group laws |

## 3. Pre-seeded rows

| ID | Proposal risk | Current repo evidence | Class if repeated | Required replacement / hook |
|---|---|---|---|---|
| K-01 | Which weight-update circuit is the production path? | Matrix row 49: “Production private-seed `WeightUpdateCircuitSeeded`…”, Status `production_path_tested`; Notes: “The production prover uses a separate seeded circuit and versioned envelope while legacy `WeightUpdateCircuit` APIs remain separate.” CB v1.2 says “optional, not the default,” which conflicts with the matrix and is the stale surface. Matrix status limits: `circuit_relation_modeled`, surrogate hash, Groth16/q-SDH soundness NOT formalized, no DP guarantee, setup is an in-process development simulation. | [STALE] if the proposal repeats CB’s “optional, not default”; [OVERCLAIM] if “production path” is read as production-proven/graded | Follow the matrix: the production code path uses the seeded circuit; the relation is formalized over a surrogate hash; Groth16/q-SDH soundness is an external hypothesis; there is no DP guarantee; setup is a dev simulation, not a production ceremony. Draft v1.3 is at `reports/proposal/claim_boundary_v1_3.md`; apply it only with owner sign-off, and do not edit the matrix. |
| K-02 | Deterministic hierarchical Byzantine composition | Matrix rows 1 and 17: deterministic composition is **disproved** by a machine-checked counterexample (60% Byzantine leaf); only a Chernoff-style repair is proved, for i.i.d. Bernoulli committee sampling, T=200, c=50,000. | [OVERCLAIM] if “guaranteed,” “proven composition,” or a universal 55.5%/80%/2-3 bound is implied | Say: single-tier guard arithmetic only; hierarchical composition is disproved; the probabilistic repair is model-level and not a runtime liveness guarantee. |
| K-03 | 10 ms verifier | CB v1 non-claim #7: no 10 ms verifier is claimed. `README.md:7` says the same. | [OVERCLAIM] / [STALE] if 10 ms appears as a target or achievement | Omit, or state “no 10 ms verifier is claimed; measured costs are 1.703 ms verify / 55.5 ms prove for the legacy compatibility circuit.” |
| K-04 | 10k / 10M as a deployment | CB v1: 10k is a synthetic smoke; 10M is not a deployment; largest reproducible scale is 500-node TPM-gated / 500-pod single-host Kind; 1,500 is a CI swarm profile. | [OVERCLAIM] | Label every figure by environment: synthetic, CI profile, single-host, or committed measurement. |
| K-05 | 373 ms at 1,500 nodes as measured | `reports/evidence_gaps.md` G6: Table 6’s 145/246/373 ms is a modeled per-tier breakdown, not wall-clock; measured 1,500-node profile loop is 5.17/5.25 ms per iteration in-process. | [OVERCLAIM] if presented as measured | Relabel Table 6 as modeled, or drop 373 ms from scale claims; use 5.17/5.25 ms with the in-process caveat. |
| K-06 | TPM 3/3 platforms verified | G3: the TPM closure matrix and closure reports cite `test-results/tpm-signoff/{linux,windows,macos}/…`, but that directory does not exist. Attestation is `self_attested`, `independent_review: false`. | [OVERCLAIM] | Say “closure reports 3/3; per-platform logs are absent, so platform pass is not independently inspectable.” Do not claim verified. |
| K-07 | 30.63 µs Multi-Krum as a committed measurement | G2: no committed benchmark JSON; the only record is a CI gate threshold and a test that errored (`pytest-benchmark` not installed). | [STALE] / [UNVERIFIABLE] | “Reported by the performance gate” until an artifact with a commit SHA is attached, or demote the figure. |
| K-08 | 1,024-node simulator result as measured | G5: `phase6/flower-local-sim-1k.txt` does not exist; only `make simulate-fl-1k` (stdout) and the 3,885.9 nodes/s figure in `docs/lan-multinode-final-report.md:44`. | [STALE] | “Regenerable, not captured”; mark the number unverified until a committed JSON with host/toolchain metadata exists. |
| K-09 | External CertiK audit completed | `docs/CERTIK_AUDIT_SUMMARY.md` is a handoff; final findings and remediation sign-off are PENDING. `AUDITS.md` has no reviewers. | [OVERCLAIM] | “Audit handoff delivered; final external findings pending.” Never “completed audit” or “findings.” |
| K-10 | Zero Trust certification | DoD row 1 is `Moderate`; TPM is platform-specific and partly stubbed/abstracted; fail-closed verifier boot only. | [OVERCLAIM] | “Includes TPM-backed attestation, continuous authN/authZ controls, and fail-closed verifier boot; platform-specific; not a Zero Trust certification.” |
| K-11 | Universal SRS as current capability | CB v1 / mission: a production-grade Universal SRS is a Phase I roadmap item. Current setup is in-process single-party. | [OVERCLAIM] | “Phase I R&D: migrate to a production-grade Universal SRS; current mode uses an in-process simulated setup and fails closed in production.” |
| K-12 | ZK cost without naming the circuit | `README.md:7` quotes 1.703 ms / 55.5 ms without saying “legacy compatibility”; matrix row 25 is the legacy compatibility circuit (11,165); matrix row 49 is the production seeded circuit (18,341; 0.902 ms / 80.19 ms). CB v1.2’s “optional, not default” is stale. | [STALE] / [AMBIGUOUS] | Name the circuit and path every time: row 25 legacy compatibility (11,165) vs row 49 production seeded (18,341); do not mix the two in one sentence. |
| K-13 | 500-node scale test as production | CB v1: single-host-style scale test, 100/250/500 tiers, 5 rounds, 15% Byzantine, 217 ms/round at 500; not a deployment or WAN. | [OVERCLAIM] | “Single-host-style scale test”; no production/WAN implication. |
| K-14 | 500-pod Kind cluster as multi-node production | CB v1: 500-pod **single-host** Kind; not a multi-host cluster. | [OVERCLAIM] | “Single-host Kind cluster”; never “multi-node production.” |
| K-15 | 1,500-node CI swarm as a deployment | CB v1: CI swarm/runtime profile, not a deployment. | [OVERCLAIM] | “1,500-node CI swarm profile”; keep “profile” attached. |
| K-16 | Go-live attestations as independent review | `results/go-live/attestations/*` are `self_attested`, `independent_review: false`; latest gate runs in `advisory` host-preflight mode with warnings. | [OVERCLAIM] | “Self-attested; not independently audited”; retain both fields in any public copy. |
| K-17 | Lean proofs of the Go implementation | Matrix rows 18–26 model Schnorr/Ed25519 and circuit relations; CB v1 §1: proofs are about stated models, not the Go binary; Groth16/q-SDH soundness, real cipher constants, and a real trusted setup are not formalized. | [OVERCLAIM] | “Machine-checked Lean results about stated models”; never “proved the Go implementation” or “proved soundness.” |
| K-18 | Groth16/q-SDH soundness established | Matrix rows 5, 18, 26, and 49 all state Groth16/q-SDH soundness is not formalized; CB v1 non-claim #4; Lean models the relation, not knowledge soundness or a real setup. | [OVERCLAIM] | “Groth16 soundness is an external hypothesis; the Lean result is a circuit-relation model.” |
| K-19 | DP guarantee for the Go accountant | Matrix rows 2, 20, 21, and 23 are the RDP results; CB v1 §1: RDP results are model-level; the (ε,δ) conversion is a rational bracket, not exact equality; not a proof about the Go accountant or real DP deployment. | [OVERCLAIM] | “Model-level RDP algebra; surrogate, not a proof of the Go accountant or a deployment guarantee.” |
| K-20 | Multi-host / WAN validation | CB v1 non-claim #3; `docs/LAN_MULTIHOST_READINESS_2026-11-28.md` records reachability/TCP timing only, no stack, no agents, no gradients. | [OVERCLAIM] | “Two-host LAN reachability only; no multi-host or WAN evidence.” |
| K-21 | “production_path_tested” read as “production-ready/proven” | Matrix row 49 Status is `production_path_tested`; the same row limits the result to `circuit_relation_modeled` over a surrogate hash, with Groth16/q-SDH soundness NOT formalized, no DP guarantee, and setup as an in-process development simulation. | [OVERCLAIM] if “production-proven,” “production-grade,” or “production-certified” is implied | “The production code path is tested; the formal relation is a surrogate-hash model; Groth16/q-SDH soundness and DP are not established; setup is a development simulation.” |

## 4. Proposal intake template

When the submission arrives, extract one row per technical claim:

| Section | Verbatim quote | Matrix row / CB non-claim / evidence ID | Class | Evidence | Replacement | Status |
|---|---|---|---|---|---|---|
|  |  |  |  |  |  |  |

Intake checks:

1. Every number resolves to `EVIDENCE_INDEX.md` or is labeled a model/estimate.
2. Every “proved/verified/guarantee” maps to a matrix row (or a CB §1 non-claim) or is removed.
3. Every “production/mainnet/GA/certified” is checked against CB §3 non-claims.
4. Every security/privacy claim maps to an `AUDIT_ASSURANCE_STATUS` row.
5. Every scale figure carries its environment label.

## 5. Blockers / open items

- **Proposal text not received** — the only input that unlocks section-by-section review.
- **CB v1.3 draft (K-01)** — `reports/proposal/claim_boundary_v1_3.md` records the correction; v1.2 stays frozen. Matrix row 49 is authoritative: it calls the seeded circuit the production path and records `production_path_tested`; CB v1.2’s “optional, not the default” is stale. Apply v1.3 only with owner sign-off. Evidence: matrix row 49, `gnark.go:14`, `produce.go:10-24`, `cmd/simulate/main.go:68`, paper row 26.
- **Branch reconciliation** — resolved 2026-12-07: `audit/readiness-v1` merged `origin/main` (merge `141f12777`), including PR #513 (`d99bd1c9c`) and the `cross-spawn 7.1.2` fix. The branch now differs from `main` only by the proposal ledger, the CB v1.3 draft, and the patch-manifest status.