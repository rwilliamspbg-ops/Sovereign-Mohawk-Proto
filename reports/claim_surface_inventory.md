# Claim Surface Inventory

**Scope:** public, claim-bearing text in README.md, SECURITY.md,
docs/ACADEMIC_PAPER.md, docs/DoD_Alignment_Addendum.md, docs/PUBLIC_ARTIFACTS.md,
index.html, and in-repo attestation language. This is a triage of the surfaces
that can imply a stronger assurance than the evidence supports; it is not a
line-by-line edit of every historical note. Classification is against
`docs/CLAIM_BOUNDARY_V1.md` (CB v1).

**Bottom line:** the main README, SECURITY.md, the academic paper's scope
sections, and index.html are broadly consistent with CB v1. The material
problems are (1) a stale DoD addendum that says the CertiK audit was
**completed**, (2) README's "external-audit findings" description of the same
handoff, (3) two "production enforcement/runtime" phrases that can imply
production hardening, and (4) badge names ("Mainnet ...") whose *scope note*
is honest but whose label still invites the wrong inference. Badge/workflow
renames are owned by the assurance-honesty pass; this inventory flags them and
does not duplicate those patches.

## Inventory

| ID | Location | Current wording (abridged) | Class | CB v1 mapping | Action |
|---|---|---|---|---|---|
| C-01 | README.md:7 | "research prototype, not a certified or production-hardened system … Start with the one-page Formal Claim Boundary" | Supported | §1, §3 | Add a pointer to CB v1 as the authority; keep the existing disclaimer. |
| C-02 | README.md:14, 21-22 | Badges "Security Audit Gate", "Mainnet Readiness Gate", "Mainnet Chaos Gate" | Needs narrowing (label) | §3.1, §5 | Badge scope note is honest, but "Mainnet" and "Security Audit" labels overpromise. Rename to Research Readiness / Research Chaos / Dependency Scan; see assurance-honesty pass. |
| C-03 | README.md:36 | Badge scope: CI jobs only; no production readiness; attestations self-attested | Supported | §3.2, §5 | Keep. |
| C-04 | README.md:38 | "research prototype … theorems about stated models … 10M is a Lean parameter" | Supported | §1, §2 | Keep. |
| C-05 | README.md:421-426 | Comparative table: BFT disproven as stated; 10M parameter; path-depth proxy; PQC default-enforced; Groth16 with deprecated fallback | Supported | §1, §2 | Keep; ensure "Default-enforced PQC profile" is read as default profile, not production-hardened. |
| C-06 | README.md:430-434 | 500-node scale test, 10k synthetic smoke, 1k simulator; explicit "not a 10k deployment" | Supported | §2 | Keep. |
| C-07 | README.md:449-461 | Hierarchical BFT disproven; single-tier guard; probabilistic repair under i.i.d. model | Supported | §1 | Keep. |
| C-08 | README.md:463-464 | Circuit-bound verifier, not "instant"; legacy genesisVK placeholder; Ed25519 experimental and unaudited | Supported | §1, §3.4 | Keep. |
| C-09 | README.md:472 | "Quantum-Ready Controls … enabled in default deployment profiles" | Supported | §1, §2 | Keep; "controls" not "proven migration". |
| C-10 | README.md:514 | "closes … from migration scaffolding to **production enforcement**" | Needs narrowing | §3.2 | Change to "default deployment-profile enforcement (release-candidate scope; not a production-hardening guarantee)". |
| C-11 | README.md:910-916 | `make production-readiness` is not a real target; lists real pieces | Supported | §5 | Keep. |
| C-12 | README.md:973-978 | "One-Click **Mainnet** + PQC Contract Readiness" | Needs narrowing (label) | §3.2 | Rename to "Research Readiness + PQC Contract Check" or add an explicit "research/local, not mainnet" line. |
| C-13 | README.md:1062 | "10k-node runtime smoke evaluation" | Supported | §2 | Keep; ensure "smoke" is not dropped in downstream copy. |
| C-14 | README.md:1069, 1155 | 500-1500 node **profiles** / swarm matrix | Supported | §2 | Keep; profiles are not deployments. |
| C-15 | README.md:1294-1306 | "v1.0.0 GA Closure"; "Go-Live Artifacts Complete"; next up is GA tag cut | Supported | §3.2 | Keep; it explicitly says not a GA statement. |
| C-16 | README.md:1324 | "CERTIK_AUDIT_SUMMARY.md - Redacted external-audit findings" | **Demote/delete** | §3.1 | Wrong: the summary records final findings and remediation sign-off as PENDING. Change to "CertiK audit handoff package; final findings pending". |
| C-17 | SECURITY.md:5-7 | Committee-assignment scope; no production path assigns Byzantine committees; Chernoff not a runtime guarantee | Supported | §1, §3 | Keep. |
| C-18 | SECURITY.md:24-28 | "Enforces n > 2f+2 at every Multi-Krum aggregation tier"; guard scope distinguishes 2f<n and TPM 55.5% boundary | Needs narrowing | §1 | "Every tier" implies a compositional guarantee. Add: per-tier precondition; hierarchical composition is disproved; no global bound. |
| C-19 | SECURITY.md:76-79 | Verification status table: model-checked single tier, surrogate RDP, model liveness, abstract integrity | Supported | §1 | Keep. |
| C-20 | SECURITY.md:91-101 | TPM stub/abstracted platforms; hardware identity raises cost, not impossibility | Supported | §1, §3.5 | Keep. |
| C-21 | SECURITY.md:118-124 | Competitive table: no global bound, model-level estimates | Supported | §1, §2 | Keep. |
| C-22 | ACADEMIC_PAPER.md:16, 50, 61 | "industrial Go production runtime"; single-host Kind up to 500 pods; CI 500-1500; 1,000 simulator | Needs narrowing | §2, §3.2 | Replace "industrial Go production runtime" with "Go runtime exercised in local/single-host research testbeds"; keep the single-host and CI distinctions. |
| C-23 | ACADEMIC_PAPER.md:1044 | Real-world WAN scaling remains future work | Supported | §2, §3.3 | Keep. |
| C-24 | ACADEMIC_PAPER.md:1068 | Conclusion pairs the formal work with "an industrial Go production runtime" | Needs narrowing | §2, §3.2 | Same replacement as C-22. |
| C-25 | index.html:126, 158, 305 | "Go-Live Attestations: 9/9 Self-Attested (not independently audited)"; badge scope note | Supported | §3.2, §5 | Keep. Badge names still need the C-02 rename. |
| C-26 | docs/DoD_Alignment_Addendum.md:23 | "Generates SBOMs per release; **external CertiK audit completed**; supply-chain CI gates enforced" | **Demote/delete** | §3.1 | Factually wrong: the audit is a handoff, findings pending. Replace and downgrade the row's strength. |
| C-27 | docs/DoD_Alignment_Addendum.md:19 | "Enforces … least-privilege at every layer via TPM-backed attestation and fail-closed policy enforcement" | Needs narrowing | §1, §3.5 | TPM is stubbed/abstracted on some platforms; this is not a Zero Trust certification. Narrow to "includes" and add the disclaimer. |
| C-28 | docs/DoD_Alignment_Addendum.md:24 | "Machine-checked Lean4 proofs for BFT (5/9 honest-majority), differential privacy, liveness, and cryptographic integrity" | Needs narrowing | §1 | List the actual model-level results and state that the Go binary, Groth16 soundness, and unconditional group laws are not proved. |
| C-29 | docs/PUBLIC_ARTIFACTS.md:10-13 | CertiK handoff pack, control matrix, baseline manifest | Supported | §3.1 | Keep; these are handoff artifacts, not findings. |
| C-30 | In-repo attestations (`results/go-live/attestations/*`) | `self_attested`, `independent_review: false` | Supported | §3.2, §5 | Keep; any public copy must retain those fields. |

## Vacuous / superseded `pqcUnforgeable`

The public paper already discloses the problem: `Common.pqcUnforgeable` is
satisfiable only by a reject-all verifier (`pqcUnforgeable_forces_reject_all`),
so the old hypothesis is vacuous; the live content is the witnessed
`UFCMAGame` and the structural `ledger_cutoverToPost_requires_pqc_query`
invariant. The legacy definitions and the original Theorem7/Theorem8
consumers remain in the Lean tree as superseded compatibility code, and the
traceability matrix carries the caveat.

**Action:** no public-doc deletion is required. Add a one-line "superseded"
marker to the matrix rows that still name the old predicate, and keep the
paper's §10.2 disclosure. Do not reintroduce the old predicate as a live
security hypothesis in any new claim.

## Patch set (for orchestrator review)

See `reports/patches/claim_surface/README.md` for the exact before/after
changes. Priority order: C-16, C-26, C-10, C-18, C-22/C-24, C-27/C-28, C-01.

**Not changed here:** badge/workflow renames (C-02, C-12) and any wording that
would alter CI behavior; those belong to the assurance-honesty pass so the
rename is applied once, with workflow and badge references updated together.