# Security Overview — Sovereign Mohawk

**Status**: Real content as of 2026-12-19; verified against HEAD `52e01de55`.

This document is the index for the security documentation set. The canonical
security policy (vulnerability reporting, supported versions) lives in the
repository root: [`SECURITY.md`](../../SECURITY.md).

## 1. Security documentation map

| Document | Purpose |
|---|---|
| `docs/security/THREAT_MODEL.md` | STRIDE analysis of tiers, transport, attestation, aggregation |
| `docs/security/INCIDENT_RESPONSE.md` | Severity, playbooks, evidence, post-incident template |
| `docs/security/SUPPLY_CHAIN_SECURITY.md` | Artifact signing, SLSA, in-toto, dependency hygiene |
| `docs/security/COMPLIANCE.md` | Regulatory alignment (EU AI Act, FedRAMP-style) |
| `docs/EXTERNAL_AUDIT_SCOPE.md` | External audit scope and axiom inventory |
| `docs/AUDITOR_QUICK_REFERENCE.md` | Auditor verification procedures |
| `SECURITY.md` (root) | Vulnerability reporting policy, threat model summary, runtime hardening notes |

## 2. Cryptographic primitives in use

- **Transport KEX**: hybrid x25519-mlkem768 (PQC, default). See
  `internal/network/kex_hybrid.go` and `internal/network/classical_kex_gate.go`;
  classical-only X25519 requires build tag `mohawk_classical_kex` **and**
  `MOHAWK_ALLOW_CLASSICAL_KEX=1`, else `ErrClassicalDowngradeDenied`.
  Badge: "PQC Transport x25519-mlkem768-hybrid".
- **Identity / attestation**: TPM-backed, XMSS, with an explicit
  `MOHAWK_ATTESTATION_BACKEND` defaulting to `software` (hardware is opt-in and
  fail-closed when `hasHardwareTPMBuild()` is false). `internal/tpm/`.
  Badge: "TPM Identity XMSS Enforced".
- **ZK**: Groth16 over BN254, MiMC circuit. Two paths:
  - Legacy: `internal/zksnark_verifier.go` (genesisVK — fixed identity, no
    circuit). **Default-deny**: refused with `ErrGenesisPlaceholderRejected`
    unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development hatch); production
    mode always wins. Do not treat as attesting to data.
  - Circuit: `internal/zksnark_circuit_verifier.go` (real circuit-derived VK
    from an MPC trusted setup) and `internal/zkweight_circuit.go` (weight
    proofs). Treat as development/demo key (in-process simulation).
- **Privacy accounting**: RDP, epsilon = 2.0 budget. `internal/rdp_accountant.go`.
- **Hybrid SNARK/STARK**: `internal/hybrid/verifier.go`. The STARK back-end
  declares an explicit assurance class; simulated or undeclared back-ends
  cannot satisfy an acceptance policy on their own.
- **Seeded weight-update mode**: `internal/zkweight_seeded_derivation.go`.
  Advisory: `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.
- **Byzantine filtering**: Multi-Krum, guard `n > 2f+2`.
  `internal/hbft/simulator.go`, `internal/multikrum*`.

## 3. Runtime hardening (as of Apr 2026)

- Verifier boot is fail-closed by default: node-agent startup fails when the
  configured verifier module is missing/invalid.
- Insecure verifier fallback is explicit and non-default:
  `MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=true` (CI/dev only).
- Constrained-host transport profile: `MOHAWK_DISABLE_QUIC=true` falls back
  to authenticated TCP.
- The legacy `genesisVK` verifier is **default-deny**, not merely
  production-guarded: `VerifyProof` returns `ErrGenesisPlaceholderRejected`
  unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development hatch), and production
  mode (`MOHAWK_PRODUCTION_MODE=1` or the `production` build tag) always wins.
  The old fail-closed production guard remains but is no longer the only control.
- The hybrid verifier treats an undeclared STARK assurance class as unsound,
  so registering a back-end cannot silently widen what a proof set needs in
  order to be accepted.

## 4. Formal verification status

- Lean 4 proofs under `proofs/`. CI: required `full-validation-fast`
  (`full-validation-pr-gate.yml`); informational `verify-lean-formalizations`
  (`verify-formal-proofs.yml`) and `verify-links`/`verify-lean-formalization`
  (`verify-proofs.yml`).
- One-command check: `make audit-ready-check`.
- Axiom inventory: `docs/EXTERNAL_AUDIT_SCOPE.md` section 6 (0 declared axioms, 11 allowlisted negative-control declarations / 15 syntactic occurrences across 6 files as of 2026-12-19, all with written reasons; 0 `sorry`).

## 5. Cross-references

- Root security policy: `SECURITY.md`
- Threat model: `docs/security/THREAT_MODEL.md`
- Incident response: `docs/security/INCIDENT_RESPONSE.md`
- Supply chain: `docs/security/SUPPLY_CHAIN_SECURITY.md`
- Compliance: `docs/security/COMPLIANCE.md`
