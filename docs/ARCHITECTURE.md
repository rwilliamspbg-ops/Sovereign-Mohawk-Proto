# Architecture Overview — Sovereign Mohawk

**Status**: Real content as of 2026-12-20; verified against HEAD `2b1372a90`.

## 1. What this system is

Sovereign Mohawk is a theorem-guided federated-learning runtime: edge devices
train locally, gradients flow up a four-tier hierarchy (L1 Edge -> L2 Regional
-> L3 Continental -> L4 Global; `TierLevel` covers L2-L4: Regional=1, Continental=2, Global=3; edge sits below L2), and each tier aggregates with Byzantine
filtering and privacy accounting. Lean 4 formal proofs cover *models* of the
key invariants, each with a recorded status and scope; refinement bridges
connect some of them to Go predicates, and those correspondences are
**empirical**, not machine-checked. See §5.

## 2. Tier hierarchy

```mermaid
flowchart BT
    E1[L1 Edge nodes] --> R1[L2 Regional aggregator]
    E2[L1 Edge nodes] --> R1
    R1 --> C1[L3 Continental aggregator]
    R2[L2 Regional] --> C1
    C1 --> G[L4 Global model]
```

- **L1 Edge**: local training, gradient production.
- **L2 Regional**: first aggregation, Byzantine filtering (Multi-Krum).
- **L3 Continental**: cross-regional aggregation.
- **L4 Global**: final model update.

## 3. Core components

| Component | Package | Role |
|---|---|---|
| Federation | `internal/federation/` | Tier hierarchy, gradient forwarding, streaming aggregation |
| Multi-Krum | `internal/multikrum.go` | Byzantine filtering (single-tier, formalized) |
| Streaming aggregator | `internal/streaming_aggregator.go` | Chunk assembly, batching |
| Transport | `internal/transport/` | MRC multi-path packet spraying |
| PQC crypto | `internal/network/` | Hybrid KEX X25519+ML-KEM-768 by default; classical needs build tag `mohawk_classical_kex` + `MOHAWK_ALLOW_CLASSICAL_KEX=1` |
| TPM attestation | `internal/tpm/` | Explicit `MOHAWK_ATTESTATION_BACKEND` (default `software`); hardware opt-in and fail-closed |
| RDP accounting | `internal/rdp_accountant.go` | Privacy budget (epsilon = 2.0) |
| ZK verifier (legacy) | `internal/zksnark_verifier.go` | genesisVK (fixed identity) — **default-deny** unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` |
| ZK verifier (circuit) | `internal/zksnark_circuit_verifier.go` | Circuit-derived VK + MPC setup |
| Formal proofs | `proofs/` | Lean 4 theorems + refinement bridges |

## 4. Data flow (one round)

1. Edge nodes compute gradients and submit them for aggregation. (There is no
   per-gradient "Byzantine-resilience proof" attached at the edge; Byzantine
   filtering happens at the aggregation tier.)
2. Gradients stream (gRPC `ReceiveGradients`) to the regional aggregator.
3. Regional runs Multi-Krum filtering (`n > 2f+2`), aggregates survivors.
4. Aggregated gradient forwards to continental, then global.
5. Global updates the model; new round begins.

## 5. Formal verification status

See `proofs/FORMAL_TRACEABILITY_MATRIX.md` and `docs/EXTERNAL_AUDIT_SCOPE.md`.
Key honesty notes: hierarchical BFT composition is **disproven** (there is a
machine-checked counterexample), and only single-tier Multi-Krum plus a
probabilistic Chernoff repair under an explicit sampling model are
machine-checked; the MPC trusted setup is simulated in-process; the Lean
development is axiom-free and sorry-free apart from 11 declarations whose transitive axiom set includes `Lean.ofReduceBool` via `native_decide` (all negative controls or IEEE-754 testbed lemmas; 15 syntactic `native_decide` occurrences; see [Claim Boundary v1 §4](CLAIM_BOUNDARY_V1.md) and `scripts/ci/check_native_decide_trust.py`), with the explicit hypotheses enumerated there; and no claim is a machine-checked
statement about the deployed Go binary.

## 6. Cross-references

- Byzantine resilience: `docs/architecture/BYZANTINE_RESILIENCE.md`
- Differential privacy: `docs/architecture/DIFFERENTIAL_PRIVACY.md`
- Streaming aggregator: `docs/architecture/STREAMING_AGGREGATOR.md`
- Transport: `docs/architecture/TRANSPORT_LAYER.md`
- Federation protocol: `docs/architecture/FEDERATION_PROTOCOL.md`
- Gossip: `docs/architecture/GOSSIP_PROTOCOL.md`
- Routing/topology: `docs/architecture/ROUTING_TOPOLOGY.md`
- Integration points: `docs/architecture/INTEGRATION_POINTS.md`
- API reference: `docs/api/API_REFERENCE.md`
