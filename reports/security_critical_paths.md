# Security-Critical Paths — Current Fail-Closed Status

> **Status:** 2026-12-04, against `main` at `d057ee280`. Companion to
> `SCOPE.md` and `docs/CLAIM_BOUNDARY_V1.md`. Status is a code-reading
> classification, not an audit result. “Enforced” means a code path refuses the
> operation or refuses to start when the condition is violated; it does not
> mean the path was adversarially tested or that the surrounding cryptography
> is sound.

## Table

| # | Path | Purpose | Code refs | Fail-closed status | Evidence / tests | Residual gap |
|---:|---|---|---|---|---|---|
| 1 | Verifier boot | Refuse to start without a usable verifier module | `cmd/node-agent/main.go:133`; `cmd/node-agent/main_test.go` | **Enforced (startup)** | `TestLoadVerifierModule_FailClosedWhenMissingAndFallbackDisabled` | Startup only; runtime verifier replacement/rotation and per-request selection not covered. |
| 2 | Legacy ZK verifier | Prevent the content-free `genesisVK` path from accepting proofs in production | `internal/zksnark_verifier.go:137-170`; `internal/hybrid/verifier.go:313-325`; `internal/zkverifier_production_guard_test.go` | **Enforced in production mode** | Production-guard tests; `go test ./internal/...` | Requires `MOHAWK_PRODUCTION_MODE=1` or the `production` build tag. The legacy path remains in-tree until its removal target. |
| 3 | Prover setup provenance | Refuse to emit/accept a proof whose setup is `single_party_dev` in production | `internal/zkprover/produce.go:47`; `internal/zkprovenance/provenance.go:100-104`; `internal/zkprover/provenance_test.go` | **Enforced in production mode** | `TestProduceWeightProofFailsClosedOnDevSetupInProduction` | Provenance is metadata; the dev setup is still an in-process simulation, not a real MPC ceremony. |
| 4 | TPM hardware requirement | Require a hardware TPM in production builds | `internal/tpm/hardware_policy_production.go` (`//go:build production`); `internal/tpm/hardware_backend_default.go`; `internal/tpm/tpm.go` | **Enforced only with the production build tag**; otherwise not | Build-tag behavior; `SECURITY.md:93-101` | Default builds use a non-hardware backend. A deployment that builds without the tag gets no hardware bound. TPM is stubbed/abstracted on some platforms. |
| 5 | PQC epoch configuration | Make migration/epoch policy explicit and ledger-backed | `cmd/orchestrator/main.go:327-348`; `internal/token/ledger.go:173-181`; `cmd/orchestrator/server.go:264-294` | **Enforced when configured; config-gated** | Ledger configure/read tests; orchestrator policy tests | Requires operator to set the env and call configuration; configuration drift and key lifecycle are operational risks. No automatic epoch magic. |
| 6 | PQC migration signatures and witnessed cutover | Require dual signatures and witnessed cryptographic acceptance | `internal/token/migration_signatures.go`; `proofs/LeanFormalization/Theorem7PQCMigrationContinuity.lean`; `proofs/LeanFormalization/Theorem8DualSignatureNonHijack.lean` | **Partial** | Signature-bundle tests; Lean theorem checks | The Lean witnessed invariant is not machine-checked as equivalent to the Go signature-verification call. Legacy ECDSA and PQC library assumptions remain. |
| 7 | Multi-Krum guard | Reject aggregation when `n <= 2f+2` | `internal/multikrum.go:23-29`; mirrored in `internal/hbft/simulator.go` | **Enforced per call** | `test/multikrum*_test.go`; formal matrix row 12 | Per-tier only. Hierarchical deterministic composition is disproved; global Byzantine tolerance is not established. |
| 8 | RDP privacy budget | Enforce the configured epsilon budget before aggregation | `internal/rdp_accountant.go:247-290`; `internal/aggregator.go:164-167`; `test/rdp_accountant_test.go` | **Enforced in the checked path** | Budget-exceeded tests; property tests | DP model, noise implementation, participation, and composed attacks are not proved end to end. The accountant is a ledger, not a proof about real data. |
| 9 | mTLS / transport authentication | Require and verify client certificates on the control plane; secure peer transport | `internal/tpm/tpm.go:350-365`; `internal/network/transport.go` | **Enforced where the tested configuration is used** | TLS/mTLS tests; transport tests | Deployment misconfiguration, fallback transport, and platform TLS behavior are risks. QUIC UDP availability changes the path (TCP fallback). |
| 10 | Ledger audit / nonce / tamper-evident export | Prevent replay and support tamper-evident audit | `internal/token/ledger.go`; `scripts/export_tamper_evident_events.py`; `scripts/ci/check_tamper_evident_bundle.py` | **Partial** | Ledger/nonce tests; bundle E2E test | Not independently red-teamed; depends on durable state, operator custody, and retention. |
| 11 | Supply-chain / release controls | Pin actions, generate SBOM, scan dependencies, produce provenance | `.github/workflows/security-supply-chain.yml`, `release-assets.yml`, `slsa-provenance-and-signing.yml`, `workflow-action-pin-check.yml` | **Partial** | CI runs; `DEPENDENCIES.md` | Posture exists, but there is no reviewed signed GA release artifact in this pass. Workflows are not a substitute for a release audit. |
| 12 | TEE provider | Optional hardware enclave acceleration/attestation | `internal/tee/provider.go:75`; `internal/tee/simulated.go` | **Stubbed / fail-closed; not used to protect aggregation in production** | Provider tests | Simulation is the CI/dev path. No TEE backend is currently used in production; not a security control today. |

## Reading the statuses

- **Enforced:** a code path returns an error or refuses startup when the
  condition is violated. This is necessary but not sufficient for security.
- **Enforced in production mode:** the guard depends on an explicit production
  mode/build tag. A developer or operator who does not set it gets the dev
  behavior, which may be acceptable for tests but not for a security claim.
- **Enforced when configured:** the control requires configuration; absent or
  stale configuration weakens it.
- **Partial:** the code implements part of the control, but the end-to-end
  guarantee, the Go↔Lean equivalence, or the adversarial testing is missing.
- **Stubbed / not used:** the path exists but is a simulation or is not on the
  production path.

## Gaps that must be closed before an external review can claim this scope

1. Runtime verifier rotation/replacement and a full verifier-swap attack test.
2. Production-build verification that the TPM hardware backend is actually
   selected, plus a non-TPM deployment refusal test.
3. A Go↔Lean witness test for PQC migration acceptance (not just separate Lean
   and Go tests).
4. A red-team pass over the control plane, ZK verifier, and ledger replay paths.
5. A release audit that covers signing/provenance, not just CI workflows.
6. Explicit multi-host/WAN security testing; the current evidence is single-host
   and LAN reachability only.

## Change control

Update this table only with a code or test reference and a date. Do not mark a
path “enforced” because a test exists; state which condition the test exercises.
If the scope changes, update `SCOPE.md` and the assurance table in the same
change.