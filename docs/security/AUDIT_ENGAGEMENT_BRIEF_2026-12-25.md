# External Security Audit & Penetration Test — Engagement Brief

- Date (UTC): 2026-12-25
- Project: Sovereign-Mohawk-Proto (Go federated-learning runtime + Lean 4 formal models)
- Repo: https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto
- Owner: repository owner (`rwilliamspbg-ops`)
- Status: **engagement package prepared; no external audit or penetration test has been performed**
- Governing claim document: [`docs/CLAIM_BOUNDARY_V1.md`](../CLAIM_BOUNDARY_V1.md)

> **Read this first.** A1 in `ROADMAP.md` is open. The CertiK handoff
> (`results/security-audit/audit_handoff_certik_2026-03-31.md`) was delivered but
> its own closure report records *"Final auditor findings received: Pending"* and
> *"Formal remediation closure signed off: Pending"* as of 2026-03-31, and no later
> evidence changes that. The 2026-03-26 internal review and the 2026-03-26
> "penetration test" report are real, but their own Method sections describe
> review/smoke validation, not independent third-party testing. Neither may be
> presented as an external audit.

---

## 1. Why a third party is required

The GA claims rest on security properties that self-review cannot establish:
Byzantine guard behaviour under adversarial input, attestation replay/restart
safety, fail-closed verifier boot, PQC key exchange, mTLS identity binding, and
the correctness of the proof-verifier path. An independent firm is the only way
to convert "we reviewed it" into "an independent party reviewed it". This brief
is written so a firm can act without re-discovering basic project facts.

## 2. Scope

### In scope

| Area | Components / entry points |
| --- | --- |
| Orchestrator & control plane | `cmd/orchestrator`, `cmd/federated-router`; HTTP/gRPC APIs on `:8080`/`:8087`; mTLS; authn/authz; aggregation and committee paths; Multi-Krum selection; DP budget/accountant enforcement |
| Node agent & data plane | `cmd/node-agent`; enrollment/attestation submission; gradient submission; verifier boot; supervisor loop; metrics on `:9100`; libp2p on `:4001`/QUIC |
| TPM / attestation | `internal/tpm` (quote/verify, enrollment, replay watermark, cross-process identity store, restart behavior), per-node identity files, `MOHAWK_TPM_*` configuration |
| Proof verification | `internal/zksnark_verifier.go`, `internal/zksnark_circuit_verifier.go`, `internal/batch/aggregator.go`, `internal/zkprover`, seeded/legacy weight circuits, fail-closed boot and WASM fallback (CI/dev opt-in) |
| Python SDK / bridge | `internal/pyapi`, the Python SDK surface, serialization/compression boundaries, aggregation integration, structured error codes |
| WASM surfaces | hash registry/hot reload, verifier fallback configuration |
| Delivery / supply chain | container images, Helm/Kubernetes manifests, `deploy/`, release provenance/signing workflows, dependency scanning, CI gates that protect the tag |

### Out of scope (unless separately scoped)

- Hardware/firmware TPM validation, endorsement-key or physical-side-channel testing.
- Cryptographic library internals below the configured API (gnark/crypto, Go stdlib), except misuse/configuration.
- Capacity/soak testing at 1M+ nodes, WAN latency characterization, or geographic distribution (separate performance/scale engagement).
- Legal/compliance conclusions, EU AI Act conformity, or certification.
- Phase 4 blockchain/incentive contracts.

### Threat model references

- `docs/security/THREAT_MODEL.md`
- `SECURITY.md` (threat model, guarantees, hardening notes, audit handoff section)
- `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md`
- `results/go-live/evidence/threat_model_refresh_2026-03-26.md`
- `docs/security/SECRETS_HANDLING.md`, `docs/security/KEY_MANAGEMENT.md`
- `docs/security/INCIDENT_RESPONSE.md` (for findings triage/remediation coordination)

### Success criteria for the engagement

1. A written report with per-finding severity, reproduction steps, affected
   component/commit, and a recommended fix.
2. Independent confirmation that fail-closed paths (verifier boot, attestation
   enrollment, aggregation rejection) actually reject rather than degrade.
3. No unresolved critical/high findings at close, or a written risk acceptance
   with owner and expiry.
4. A retest or closure note for each fixed finding.
5. A clear statement of what was **not** tested.

## 3. Evidence handoff package

Everything below is in-repo and date-stamped; no external data room is required.

**Claims and trust boundaries**

- `docs/CLAIM_BOUNDARY_V1.md` (authoritative claim surface)
- `docs/FORMAL_CLAIM_BOUNDARY.md`, `proofs/FORMAL_TRACEABILITY_MATRIX.md`
- `docs/AUDIT_ASSURANCE_STATUS.md` (row-by-row assurance status, including what each row does not establish)

**Security posture and prior work**

- `SECURITY.md`; `docs/security/THREAT_MODEL.md`; `docs/security/SECRETS_HANDLING.md`; `docs/security/KEY_MANAGEMENT.md`
- `results/go-live/evidence/security_audit_report_2026-03-26.md` (internal review; not external)
- `results/go-live/evidence/penetration_test_report_2026-03-26.md` (automated smoke validation; not a pentest)
- `results/security-audit/*` (CertiK handoff, control-to-evidence matrix, kickoff checklist, closure report with findings pending)
- `docs/review/STREAM_C_AUDIT_2026-12-17.md` (TPM/enrollment cross-host and race-coverage audit)
- `docs/CLAIM_SURFACE_AUDIT_2026-12-23.md`
- `results/go-live/evidence/lan_multihost_2026-12-17.md` (2-host, 8-agent LAN evidence; scope and residuals)

**Architecture and deployment**

- `docs/architecture/*`, `docs/api/*`, `docs/guides/*`
- `docker-compose.full.yml`, `docker-compose.phase3-staging.yml`, `deploy/kubernetes/scale-test/`, `helm/sovereign-mohawk/`
- `deploy/kubernetes/scale-test/README.md`, `docs/LAN_MULTIHOST_TEST_PLAN.md`

**Test harnesses and reproduction**

- `scripts/` (validation, evidence generation, CI checks), `internal/**/*_test.go`, `test/`
- `make audit-ready-check` (Lean build + refinement + consistency checks)
- `make go-live-gate`, `make ga-tag-ready-check`
- Reproducible commands and expected outputs are in `docs/EXTERNAL_AUDIT_SCOPE.md` §1

**Known residuals to disclose (not waivers)**

- In-memory XMSS replay watermark: an agent restart with index reset is rejected until the orchestrator restarts; durable persistence is not implemented (owner decision pending).
- Windows Docker Desktop port forwarding accepted only 8 concurrent libp2p agent connections in the 2026-12-17 run; that ceiling is environmental, not a code result.
- Legacy `genesisVK` commitment-less path is default-deny, not a working fallback (2026-12-19 amendment).
- TPM is stubbed/abstracted on some platforms; the sign-off is software quote/verify across three OS/architectures, not hardware endorsement.
- No production trusted-setup ceremony: the Groth16 setup is a single in-process `groth16.Setup`; toxic waste is momentarily held by the initializing process.
- No end-to-end DP guarantee: centered truncated-PRF noise is not a Gaussian/Laplace mechanism, and the production path does not establish RDP→(ε,δ) end-to-end.
- Scale: 500-pod single-host Kind test; 2-host LAN with 8 agents at the connection ceiling; no 1M-scale or WAN result.
- The strict go-live gate fails on host UDP/sysctl preflight (2026-03-28 snapshot).
- All go-live attestations are `self_attested` with `independent_review: false`.

## 4. Engagement options

| Option | Shape | Typical duration | Best for |
| --- | --- | --- | --- |
| A. Code audit + gray-box pentest (recommended) | Source review of the components above plus gray-box testing of orchestrator/API/agent/bridge with test credentials and a test deployment | 4–6 weeks | GA assurance; finds logic, authz, crypto misuse, and config issues |
| B. Black-box API/integration pentest | Testing against a deployed environment without source access; focuses on protocols, auth, injection, DoS surface | 2–3 weeks | Independent validation of the running system |
| C. Focused verification review | Attestation/TPM + proof-verifier fail-closed + PQC KEX only | 1–2 weeks | Targeted confidence before a narrower release |

Recommended: **A**, with **C** as a follow-on if the audit surfaces attestation
or verifier issues. Deliverables: rules of engagement, test plan, findings report,
reproduction evidence, advisory/retest, executive summary, and a closeout memo.

## 5. Timeline and rules of engagement (draft)

- **Week 0** — scoping, ROE signature, access (repo read, test deployment, test
  identities), artifact manifest and SHA-256 verification.
- **Weeks 1–2** — architecture/trust-boundary review, threat-model walkthrough,
  environment validation.
- **Weeks 2–5** — testing (manual + automated), with daily/periodic status.
- **Week 6** — findings report and debrief.
- **Week 7** — remediation by the project team.
- **Week 8** — retest and closure; or a documented risk-acceptance decision.

Remediation window: agreed at kickoff; suggested 30 days for critical/high, 60
for medium, with a written extension path. Testing must use dedicated test
identities, non-production data, and explicit rate/impact limits. Any
out-of-scope activity requires prior written approval.

## 6. Pre-engagement blockers and honest gaps

These are disclosed so the firm can scope them; they are not claims of closure.

1. No completed external audit exists; the CertiK engagement's findings are pending.
2. The XMSS replay watermark is in-memory and restart-sensitive (see §3).
3. The 8-connection ceiling is environmental and was reached in the only multi-host run.
4. TPM sign-off is software-level and self-attested; hardware attestation is unproven.
5. No production trusted-setup ceremony; setup provenance is `single_party_dev`.
6. DP claims are model-level; the production noise mechanism is not a Gaussian/Laplace mechanism.
7. Scale evidence is 500 pods on one host and 8 agents across 2 hosts; no 1M or WAN result.
8. The strict go-live gate fails on host preflight; the advisory gate passes.
9. Attestations are self-attested; no independent review exists.

Items 2–9 are the kind of thing an auditor should confirm rather than assume, and
several are also roadmap items (A4 scale, A7 trusted setup).

## 7. Ready-to-send brief (copy-paste)

> **Subject: Request for security audit and penetration test — Sovereign-Mohawk-Proto v1.0.0 GA**
>
> We are preparing a v1.0.0 release for Sovereign-Mohawk-Proto, a Go
> federated-learning runtime with Lean 4 formal models of its protocol. We are
> seeking an independent security audit and penetration test before GA. Scope
> includes the orchestrator/federated-router control plane, node agents, mTLS
> identity and attestation (TPM quote/verify, XMSS enrollment and replay
> protection), the proof-verifier paths (Groth16/seed circuits, batch
> verification, fail-closed boot), the Python SDK/bridge, WASM surfaces, and the
> release/delivery pipeline. We can provide a full evidence handoff (claim
> boundary, threat model, architecture, prior internal findings, test harnesses,
> and deployment instructions) and a test deployment with dedicated identities.
> We are looking for a code audit plus gray-box/black-box test over 4–6 weeks,
> with a findings report, reproduction, remediation support, and retest. We are
> explicit that no external audit has been completed yet; the prior CertiK
> engagement was scoped but its findings are still pending. Contact: <owner /
> email>. Repository: https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto

## 8. Tracking checklist

| # | Item | Owner | Status | Acceptance / evidence |
| --- | --- | --- | --- | --- |
| 1 | Confirm audit scope and ROE with firm | Owner | Ready | Signed ROE; this brief + handoff index |
| 2 | Complete CertiK handoff follow-up (findings/remediation) | Owner | **Open — pending external** | Closure report updated with findings and sign-off |
| 3 | Produce engagement brief + handoff package | Agent (this package) | **Done 2026-12-25** | This file; artifacts indexed in §3 |
| 4 | Stand up test deployment with mTLS and test identities | Owner/agent | Not started | Working endpoint + identity inventory |
| 5 | Remediate pre-engagement gaps that block testing (secrets/defaults/access) | Owner/agent | Partial | No blocker remains, or documented waiver |
| 6 | Execute audit/pentest; collect report | External firm | Not started | Report with severity, repro, evidence |
| 7 | Remediate findings; retest | Owner/agent | Blocked on #6 | Closure/retest notes per finding |
| 8 | Record outcome in `ROADMAP.md` A1 and `docs/AUDIT_ASSURANCE_STATUS.md` | Agent | Blocked on #6 | Row updated only with named artifact + date |
| 9 | GA gate: audit complete or written risk waiver | Owner | Blocked | Signed waiver or closure; tag remains blocked until then |