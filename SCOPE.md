# Scope — Sovereign Mohawk Proto

> **Status:** proposal for external-review adoption, frozen with Claim
> Boundary v1 (2026-12-04). This document says what an external review would
> be examining and what it would not be examining. It does not assert that the
> gaps listed in `reports/security_critical_paths.md` are closed.

## 1. Purpose and adoption rule

An external reviewer should be able to read this page and answer: what is in
scope, what is out, which paths must fail closed, and what would make the
review meaningless. If a package is not listed as in-scope, it is not covered
by a review that claims this scope.

The authoritative claim surface is `docs/CLAIM_BOUNDARY_V1.md`; the authoritative
evidence summary is `docs/AUDIT_ASSURANCE_STATUS.md`. This scope document
narrows *where* a review looks; it does not widen what may be claimed.

## 2. In scope: security and formal surfaces

These are the surfaces an external review should treat as in scope for
confidentiality, integrity, availability, and provenance claims:

| Area | Packages / paths | Why in scope |
|---|---|---|
| Byzantine aggregation | `internal/multikrum.go`, `internal/hbft/` (simulator and tests), aggregation call sites | The per-tier guard and the disproved hierarchical composition are central safety claims. |
| Privacy accounting | `internal/rdp_accountant.go`, `internal/dpmechanism/`, DP wiring in `internal/batch`, `internal/fl-aggregator` | The epsilon budget is a security control, not a metric. |
| Weight-update verification | `internal/zkweight_circuit.go`, `internal/zkprover/`, `internal/zksnark_verifier.go`, `internal/hybrid/verifier.go`, `internal/zkprovenance/` | The verifier is the trust decision for accepting an update. |
| Attestation and identity | `internal/tpm/`, TPM policy/build tags, identity issuance and quote handling | Attestation underwrites “one hardware, one vote” and transport/client authentication. |
| PQC migration | `internal/token/migration_signatures.go`, `internal/token/settlement.go`, `internal/token/ledger.go`, orchestrator PQC policy wiring | Crypto-after-epoch and dual-signature continuity are the main post-quantum control. |
| Ledger and audit | `internal/token/ledger.go`, nonce/replay paths, tamper-evident export scripts | Ledger integrity, replay resistance, and auditability are security properties. |
| Transport and mTLS | `internal/network/`, transport configuration, TLS/mTLS setup in `internal/tpm/tpm.go` | Peer/client authentication and downgrade resistance. |
| Formal artifacts | `proofs/LeanFormalization/`, `proofs/FORMAL_TRACEABILITY_MATRIX.md`, refinement checks | The models and the claimed correspondence are the basis for every “formal” statement. |
| Release/CI controls | `.github/workflows/`, dependency/action pinning, SBOM/provenance workflows | Supply-chain and build integrity are part of the security surface. |

## 3. Experimental, supporting, or not security-critical for this review

These may be present and may work, but an external security review should not
treat them as primary evidence without a separate scope:

- **Experimental/edge features:** WASM module hot reload, cross-vertical
  routing, tokenomics dashboards, exploratory PQC migration tooling, and
  simulator-only paths.
- **Developer/CI utilities:** test harnesses, benchmark scripts, local
  simulators, and convenience commands unless a review specifically uses them
  as evidence.
- **Operational dashboards and metrics:** useful for detection, not proof of a
  control.
- **Documentation-only claims:** narrative that is not backed by a named
  artifact or code path.

If any of these is promoted to in-scope, the scope must be versioned and the
assurance table updated.

## 4. Out of scope

- Formal proof of the Go binary, the production Ed25519/TPM/QUIC
  implementations, or Groth16/q-SDH knowledge soundness.
- A completed external audit, certification, or regulatory conformity.
- Multi-host/WAN production operation and WAN adversary models.
- Physical security, side channels, fault injection, and power analysis.
- Operational security of a production deployment beyond the documented
  runbooks (key custody, backups, incident response, onboarding).
- Feature expansion, scale-up claims, and performance marketing.

## 5. Fail-closed requirements

These are the invariants an external review should test. “Fail closed” means
the system refuses the operation or refuses to start; it does not mean it logs
and continues.

### 5.1 Verifier boot

- Node-agent startup must fail if the configured verifier module is missing,
  invalid, or unavailable (`cmd/node-agent/main.go:133` uses `log.Fatalf`).
- The insecure WASM fallback must be non-default and explicitly enabled
  (`MOHAWK_ALLOW_INSECURE_WASM_FALLBACK`) for CI/dev only.
- A missing/invalid verifier must not silently disable proof verification.

**Test/evidence:** `cmd/node-agent/main_test.go` (missing verifier with fallback
disabled). **Residual gap:** startup is covered; runtime verifier replacement,
rotation, and per-request verifier selection are not covered by this test.

### 5.2 Attestation

- Production builds must require a hardware TPM path where the deployment
  claims TPM-backed identity (`internal/tpm/hardware_policy_production.go`,
  build tag `production`).
- Default/non-production builds must not claim hardware attestation; the
  software/simulated backend is lower assurance.
- A platform without a usable TPM must fail the attestation path rather than
  silently substituting a software identity for a hardware claim.

**Test/evidence:** `internal/tpm` tests; `SECURITY.md:93-101` platform caveat.
**Residual gap:** TPM is stubbed/abstracted on some platforms; the review must
verify the actual build tag and backend, not the documentation label.

### 5.3 PQC epoch / cutover

- The PQC migration policy must be explicit: enabled flag, epoch, lock-legacy
  flag, and require-crypto-after-epoch flag (`cmd/orchestrator/main.go:327-348`;
  `internal/token/ledger.go:173`).
- A migration cutover must require the witnessed cryptographic acceptance
  invariant; the Lean `LedgerTransition.cutoverToPost` constructor requires a
  witnessed PQC signature, and the old free-`Bool` gate was removed from that
  path.
- Legacy-only transfers must be rejected when the policy requires crypto after
  the epoch.

**Test/evidence:** `internal/token/*_test.go`; `proofs/LeanFormalization/Theorem7PQCMigrationContinuity.lean`.
**Residual gap:** the Go signature-verification call is not machine-checked as
equivalent to the Lean witnessed predicate; configuration drift and the
legacy/PQC key lifecycle are operational risks.

### 5.4 VK presence and commitment

- Production proof production must fail closed when the setup provenance is
  `single_party_dev` (`internal/zkprover/produce.go:47`;
  `internal/zkprovenance/provenance.go`).
- The legacy `genesisVK` path must fail closed in production because it is a
  fixed, content-free placeholder (`internal/zksnark_verifier.go:137-170`;
  `internal/hybrid/verifier.go:313-325`).
- The production weight-update path must verify a circuit-bound statement, not
  a commitment-less placeholder.

**Test/evidence:** `internal/zkverifier_production_guard_test.go`,
`internal/zkprover/provenance_test.go`.
**Residual gap:** setup provenance is metadata; a real MPC ceremony and a
trusted-setup reference are still external requirements. The circuit relation
is modelled, not cryptographically proved.

## 6. Cross-dependencies and risky couplings

- **Verifier ↔ prover setup provenance.** A production prover can emit a
  valid-looking proof with a dev-only setup unless the provenance guard is
  enforced at the production call path. Both must be reviewed together.
- **TPM ↔ transport/mTLS.** Attestation policy and TLS client-certificate
  policy are separate; a valid TPM identity does not by itself configure the
  transport, and a valid TLS certificate does not prove hardware identity.
- **PQC epoch ↔ ledger schema/key lifecycle.** The epoch policy is only as
  strong as the ledger’s key and migration handling; a correct check with an
  unmanaged legacy key is not a migration.
- **Multi-Krum ↔ hierarchical topology.** The per-tier guard is enforced at
  each call, but the aggregate guarantee depends on topology and placement;
  the deterministic composition is disproved, so the review must not treat
  per-tier passes as global safety.
- **Lean ↔ Go.** Refinement checks are empirical. A green refinement run does
  not make the Go implementation a proved object.
- **CI ↔ release.** Pinned actions and provenance workflows reduce, but do not
  eliminate, supply-chain risk; no reviewed signed GA release exists in this
  pass.

## 7. How an external reviewer should use this document

1. Read `docs/CLAIM_BOUNDARY_V1.md` first for what may be claimed.
2. Use this page to select the in-scope packages and the fail-closed tests.
3. Use `reports/security_critical_paths.md` for the current per-path status and
   gaps.
4. Use `docs/AUDIT_ASSURANCE_STATUS.md` for the honest assurance labels.
5. Do not infer an audit, a production deployment, or multi-host operation from
   the presence of a workflow, a self-attestation, or a CI badge.

## 8. Change control

This scope is a proposal until the maintainer freezes it. Any promotion of a
package into scope, any relaxation of a fail-closed requirement, or any new
trust boundary requires a versioned diff, an assurance-table update, and a
consistency pass over the claim boundary. Subagents may propose; they may not
edit the frozen control documents.