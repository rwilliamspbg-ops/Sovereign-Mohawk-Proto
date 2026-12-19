# Threat Model — Sovereign Mohawk

**Status**: Real content as of 2026-12-04; reconciled with [Claim Boundary v1](../CLAIM_BOUNDARY_V1.md) and [Assurance Status](../AUDIT_ASSURANCE_STATUS.md). This is a research-prototype threat model, not an audit. Reviewed against commit `d057ee280` plus the claim-surface and assurance pass.
**Audience**: Security reviewers, external auditors, contributors.

This document expands the high-level threat model in root `SECURITY.md` into a
STRIDE-style analysis of the four-tier federation, transport, attestation, and
aggregation paths. It states explicitly what the Lean formal artifacts do and
do not cover.

## 1. System under analysis

Tiers (L1 Edge to L2 Regional to L3 Continental to L4 Global), with a control
plane (orchestrator) and monitoring (Prometheus/Grafana). See
`internal/federation/` for the tier logic.

Key components:
- **Aggregation**: `internal/federation/`, `internal/batch/aggregator.go`,
  `internal/multikrum*` (Multi-Krum filtering).
- **Transport**: `internal/transport/`, `internal/crypto/` (PQC hybrid KEX
  x25519-mlkem768, MRC multi-path spraying).
- **Attestation**: `internal/tpm/` (TPM-backed identity, XMSS).
- **ZK**: `internal/zksnark_verifier.go` (legacy genesisVK),
  `internal/zksnark_circuit_verifier.go` (circuit-derived VK + MPC setup).
- **Hybrid verifier**: `internal/hybrid/verifier.go` (SNARK + STARK
  acceptance policies, with an explicit STARK assurance class).
- **Seeded weight-update mode**: `internal/zkweight_seeded_derivation.go`,
  `internal/zkweight_seeded_circuit.go`, `internal/zkweight_seeded_proof.go`.
  See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.
- **Privacy**: `internal/rdp_accountant.go` (RDP, epsilon = 2.0 budget).
- **Formal proofs**: `proofs/` (Lean 4).

## 2. STRIDE analysis

### 2.1 Spoofing

| Threat | Mitigation | Residual / open |
|---|---|---|
| Node identity spoofing | TPM-backed attestation (`internal/tpm/`); XMSS identity | Hardware TPM only on Linux (`hardware_backend_linux_has_tpm.go`); default backend elsewhere = lower assurance |
| ZK proof forgery | Groth16 over MiMC preimage circuit (`zksnark_circuit_verifier.go`) | VK is from an in-process MPC simulation, not a distributed ceremony |
| Credential replay | mTLS + nonce in transport | Verify cert rotation schedule (open: documented but not automated) |

### 2.2 Tampering

| Threat | Mitigation | Residual |
|---|---|---|
| Gradient poisoning / model backdoor | Multi-Krum filtering (`internal/multikrum*`); Byzantine guard `n > 2f+2` (`internal/multikrum.go:23-29`; mirrored in `internal/hbft/simulator.go`) | Single-tier Multi-Krum is formalized; hierarchical composition is a surrogate |
| Aggregate tampering in transit | MRC multi-path spraying + authenticated transport | MRC provides availability, not confidentiality beyond TLS |
| Tampered proof bytes | `VerifyDataCommitmentProof` rejects (tested in `test/zksnark_circuit_verifier_test.go`) | Circuit relation is modelled; Groth16 knowledge soundness and the setup remain external assumptions |

### 2.3 Repudiation

| Threat | Mitigation |
|---|---|
| Node denies sending a gradient | TPM-signed attestation + audit logs |
| Aggregator denies a round | Evidence artifacts under `results/` + CI gates |

### 2.4 Information disclosure

| Threat | Mitigation | Residual |
|---|---|---|
| Membership inference on training data | RDP accountant enforces epsilon = 2.0 (`internal/rdp_accountant.go`) | RDP is an accounting surrogate; not a full DP proof of the aggregation |
| Gradient leakage across tiers | Tier isolation + transport encryption | Cross-tier metadata may leak round counts |
| ZK proof reveals preimage | Circuit proves knowledge only; commitment is public | Commitment = MiMC(preimage); preimage privacy holds under MiMC collision resistance (explicit hypothesis, not proved here) |

### 2.5 Denial of service

| Threat | Mitigation | Residual |
|---|---|---|
| Straggler sabotage (intentional timeouts) | Straggler handling in federation (`internal/federation/`); Theorem 4 | Timeout thresholds are config-driven; no formal bound on worst-case delay |
| QUIC UDP-buffer instability | `MOHAWK_DISABLE_QUIC=true` fallback to TCP | Documented but manual |
| Byzantine node flood | Byzantine guard + committee sizing | Requires `NodesPerCommittee > 2*f+2`; misconfiguration can panic (tested in `hbft/simulator_test.go`) |

### 2.6 Elevation of privilege

| Threat | Mitigation |
|---|---|
| Insecure verifier fallback | Fail-closed by default; `MOHAWK_ALLOW_INSECURE_WASM_FALLBACK` must be explicitly set (CI/dev only) |
| Privilege escalation via orchestrator | RBAC / auth layer (`internal/auth/`); see `docs/AUTH_LAYER_IMPLEMENTATION_GUIDE.md` |

### 2.7 Verifier assurance (hybrid and legacy paths)

| Threat | Mitigation | Residual |
|---|---|---|
| A placeholder back-end satisfies an acceptance policy | The STARK back-end declares an explicit assurance class (`sound`, `external`, `simulated`, `unspecified`). A simulated hash-commitment back-end (`simulated_fri`, `winterfell_mock`) and an undeclared back-end can never satisfy a hybrid acceptance policy on their own; undeclared assurance fails closed | The default STARK back-ends are still development simulations, not real zk-STARK verification |
| An invalid SNARK is downgraded to the STARK side | `ModeAny` / `ModePreferSNARK` never accept a supplied-but-invalid SNARK through the STARK fallback; `ModePreferSNARK` decides on the SNARK result when a SNARK proof was supplied | `ModeBoth` still requires a STARK back-end to report the proof valid, which a simulated back-end reports on a hash commitment |
| Legacy `genesisVK` used in production | The legacy verifier is **default-deny**: `VerifyProof` returns `ErrGenesisPlaceholderRejected` unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development hatch), and production mode (`MOHAWK_PRODUCTION_MODE=1` or the `production` build tag) always wins. The old fail-closed production guard remains but is not the only control | The placeholder remains in the tree behind the hatch for compatibility and local reproduction; it is not a production path |

## 3. What the Lean formal artifacts cover (and do not)

Covered (see `proofs/FORMAL_TRACEABILITY_MATRIX.md` and `proofs/theorem_claims.json`):
- BFT resilience (surrogate model; `2*f < n` spec, `n > 2*f+2` impl bridge).
- RDP privacy accounting (composition + budget).
- UF-CMA Ed25519 reduction (via discrete-log; axioms load-bearing).
- ZK circuit soundness (MiMC preimage knowledge; abstract cost model).
- Convergence / straggler refinement bridges.
- Multi-Krum single-tier selection.

NOT covered (honest scope limits):
- Full Groth16 succinctness/soundness/q-SDH (Mathlib lacks pairing machinery).
- Hierarchical BFT composition (surrogate; single-tier only).
- Real IEEE-754 floating point (axiomatized ordering; see `Refinement/MultiKrum.lean`).
- Per-round gradient commitment wiring (caller must supply `Aggregator.GradientCommitment`).
- Production MPC ceremony (in-process simulation only).
- The seeded weight-update derivation as shipped (domain-separated, secret-last chains). The Lean seeded relation now transcribes the tagged, secret-last chains over the SURROGATE hash model and proves the removed shape was length-extendable, but it is not a machine-checked security proof for MiMC; see `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.

## 4. Trust boundaries

1. Node to Regional aggregator: TPM identity + mTLS + gradient commitment.
2. Regional to Continental to Global: authenticated RPC + Byzantine guard at each tier.
3. Aggregator to ZK verifier: commitment hex routes to the circuit path; absent is rejected by default with `ErrGenesisPlaceholderRejected` (the retired `genesisVK` identity, fixed and without data binding, is reachable only through the `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` development hatch, never in production).
4. Operator to cluster: RBAC + audit logs; no direct DB access assumed.

## 5. Out of scope for this threat model

- Physical security of nodes.
- Side-channel attacks on TPM or ZK prover.
- Social engineering of operators.
- Upstream vulnerabilities in Mathlib / gnark / Go stdlib (tracked via dependabot/govulncheck).

## 6. Residual risks and explicit non-claims

**Residual risks.** (1) Global Byzantine tolerance is not established: the per-tier guard is enforced, but hierarchical deterministic composition is disproved and the probabilistic repair assumes i.i.d. committee sampling that production does not implement. (2) Privacy is an accounting model: the RDP ledger enforces a budget on the checked path, but end-to-end DP depends on noise, participation, and data-processing assumptions. (3) Cryptographic soundness is external: Groth16/q-SDH knowledge soundness and a real trusted setup are not proved; the seeded circuit has no DP guarantee. (4) Attestation is platform-dependent: TPM is stubbed/abstracted on some platforms; the production build tag requires hardware, but a deployment that does not use it has no such bound. (5) Release assurance is incomplete: CI controls and a CertiK handoff exist, but there is no completed external audit or reviewed signed GA release. (6) Operator misuse and supply-chain compromise are not prevented by role gates or CI alone.

**Explicit non-claims.** This model does not claim that the system is secure, audited, production-hardened, or compliant; a universal Byzantine bound; a proven DP guarantee for the Go runtime; Groth16 soundness; TPM independence from the host; or protection against a compromised operator or malicious dependency. Physical, side-channel, and WAN-scale adversary models are out of scope.

**Coverage gaps to close before an external review.** PQC migration (dual-signature bundle and witnessed acceptance are partially mapped; the Go equivalence is not machine-checked), ledger replay/nonce and admin abuse, supply-chain/release provenance (no signed GA release), and a red-team pass over the control plane and ZK verifier. See `reports/security_critical_paths.md` when available and `docs/AUDIT_ASSURANCE_STATUS.md` for the assurance summary.

## 7. Cross-references

- Incident response: `docs/security/INCIDENT_RESPONSE.md`
- Supply chain: `docs/security/SUPPLY_CHAIN_SECURITY.md`
- Compliance: `docs/security/COMPLIANCE.md`
- External audit scope: `docs/EXTERNAL_AUDIT_SCOPE.md`
- Root security policy: `SECURITY.md`
- Formal traceability: `proofs/FORMAL_TRACEABILITY_MATRIX.md`

## TEE backend status (2026-11-09)

- Availability probes for SGX, SEV-SNP, and TrustZone now inspect real
  `/dev` nodes instead of unconditionally returning false.
- Enclave creation, attestation, and protected aggregation remain
  unimplemented; providers return `ErrNotAvailable` (fail-closed).
- No TEE backend is currently used to protect aggregation in production.
- Simulation mode (`SimulatedProvider`) remains the CI and development path.
