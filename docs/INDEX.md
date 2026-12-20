# Sovereign-Mohawk Documentation Index

**Last Updated:** 2026-12-20
**Status:** See [Documentation Status](#documentation-status) below for what's real vs. placeholder.

This documentation describes a federated-learning runtime with **modeled** Byzantine resilience, a documented negative result (deterministic hierarchical Multi-Krum composition is false, machine-checked), a probabilistic repair under a stated i.i.d. sampling model, and a lint + claim-transition-log claim-hygiene workflow. The "10M-node" figure is a Lean theorem parameter, not a deployment: see [Scale, honestly stated](../README.md#scale-honestly-stated) and the [traceability matrix](../proofs/FORMAL_TRACEABILITY_MATRIX.md).

---

## Quick Navigation

- **[Getting Started](guides/GETTING_STARTED.md)** - Installation, quickstart, first steps (real)
- **[Architecture Guide](ARCHITECTURE.md)** - System design, component overview
- **[API Reference](API_REFERENCE.md)** - Go packages, gRPC services, Python SDK
- **[Deployment Guide](DEPLOYMENT.md)** - Docker, Kubernetes, Cloud deployment
- **[Operations Guide](OPERATIONS.md)** - Monitoring, troubleshooting, runbooks
- **[Security](SECURITY.md)** - PQC, TPM, Byzantine resilience, compliance
- **[Archive Index (April 2026)](archive/root-cleanup-2026-04/README.md)** - Historical root cleanup inventory
- **[Archive Index (July 2026)](archive/root-cleanup-2026-07/README.md)** - Largest root cleanup batch (196 files)

---

## Implementation Phases

### Phase 1: Foundation & Formal Verification
- [Formal Verification Guide](FORMAL_VERIFICATION_GUIDE.md) - Lean proofs, traceability matrix
- [Formal Results Summary](FORMAL_RESULTS_SUMMARY.md) - the five headline machine-checked results, their hypotheses and their scope limits
- [Byzantine Resilience Architecture](architecture/BYZANTINE_RESILIENCE.md) - Multi-Krum filtering
- [Negative Result: Hierarchical Multi-Krum Composition](NEGATIVE_RESULT_HIERARCHICAL_KRUM.md) - machine-checked counterexample and the corrected probabilistic predicate that replaced it
- [Measured Claim Brief: Hierarchical Multi-Krum / BFT (MCP)](research/mcp_measured_claim_brief.md) - one-page research brief with ranked options, explicit non-claims, and the local/global distinction
- [Claim Boundary: Measured Hierarchical Multi-Krum / BFT (MCP)](CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md) - claim/limit/evidence table, non-claims, reading rule, and residuals for the MCP claim
- [MCP Test Report](research/mcp_measured_claim_test_report.md) - negative/positive controls, boundary sweeps, and artifact paths for the measured claim package
- [Runtime Credited-Weight Accounting vs `HTree.fractionSafe`](research/runtime_credited_weight_to_fractionSafe.md) - Go-side accounting correspondence and controls; the residual stays open (no Lean refinement)
- [MCP External Note](research/mcp_measured_claim_external_note.md) - short external summary with the same limits
- [Claim Hygiene Method](CLAIM_HYGIENE_METHOD.md) - lint + claim-transition-log workflow, with three cases the gate caught
- [Differential Privacy](architecture/DIFFERENTIAL_PRIVACY.md) - RDP accounting

### Phase 2: Streaming & Core Aggregation
- [Streaming Aggregator](architecture/STREAMING_AGGREGATOR.md) - Chunk assembly, batching
- [Transport Layer](architecture/TRANSPORT_LAYER.md) - Multi-path packet spraying
- [Integration Points](architecture/INTEGRATION_POINTS.md) - Byzantine, DP hooks

### Phase 3: Multi-Tier Federation
- [Federation Protocol](architecture/FEDERATION_PROTOCOL.md) - Tier hierarchy, RPC
- [Gossip Protocol](architecture/GOSSIP_PROTOCOL.md) - Node discovery, health monitoring
- [Routing & Topology](architecture/ROUTING_TOPOLOGY.md) - DAG consistency, failover

### Phase 4: Production Deployment
- **[Production Deployment](PHASE_4_PRODUCTION_DEPLOYMENT.md)** - What's real vs. fabricated in the old deployment guide
- [Performance Benchmarks](BENCHMARKS_AND_REPRODUCIBILITY.md) - Throughput, latency, tuning
- [Post-Deployment Validation](guides/POST_DEPLOYMENT_VALIDATION.md) - Smoke tests, runbooks (placeholder stub)

---

## Core Documentation

Documentation status is tracked in `docs/ROADMAP.md`. The historical
"5-line placeholder scaffold" note below is retained for context but many
of these files have since been expanded; verify individual files before
relying on this index.

### Architecture & Design
```
docs/architecture/
├── README.md                        - (real) directory overview
├── BYZANTINE_RESILIENCE.md          - Multi-Krum, Byzantine tolerance
├── DIFFERENTIAL_PRIVACY.md          - RDP, epsilon accounting
├── STREAMING_AGGREGATOR.md          - Hot-path ingestion, reassembly
├── TRANSPORT_LAYER.md               - MRC packet spraying
├── FEDERATION_PROTOCOL.md           - Cross-tier communication
├── GOSSIP_PROTOCOL.md               - Component discovery
├── ROUTING_TOPOLOGY.md              - DAG routing, consistency
└── INTEGRATION_POINTS.md            - Hook architecture
```

### Deployment & Operations
```
docs/guides/
├── README.md                        - (real) directory overview
├── GETTING_STARTED.md               - (real) Installation, quickstart
├── DEPLOYMENT.md                    - Docker, K8s, Cloud templates
├── OPERATIONS.md                    - Monitoring, troubleshooting
├── MONITORING_OBSERVABILITY.md      - Prometheus, Grafana, Jaeger
├── TROUBLESHOOTING.md               - Common issues, solutions
├── POST_DEPLOYMENT_VALIDATION.md    - Smoke tests, validation matrix
├── SCALING_OPERATIONS.md            - Tier scaling, auto-scaling
└── DEVELOPMENT.md                   - Development environment setup
```
Not created: `DOCKER_DEPLOYMENT.md`, `KUBERNETES_DEPLOYMENT.md`,
`CLOUD_DEPLOYMENT.md`, `FAILOVER_RECOVERY.md`.

### API & Integration
```
docs/api/
├── README.md                        - (real) directory overview
├── API_REFERENCE.md                 - Go packages, types, methods
└── PYTHON_SDK_GUIDE.md              - Python SDK examples
```
Not created: `GRPC_SERVICES.md`, `WEBHOOK_INTEGRATION.md`, `REST_API.md`,
`EXAMPLES.md`.

### Security & Compliance
```
docs/security/
├── README.md                        - (real) directory overview
├── SECURITY.md                      - PQC, TPM, XMSS
├── COMPLIANCE.md                    - EU AI Act, regulatory alignment
├── THREAT_MODEL.md                  - Attack scenarios, mitigations
├── INCIDENT_RESPONSE.md             - Response procedures
└── SUPPLY_CHAIN_SECURITY.md         - Artifact verification
```
Not created: `VULNERABILITY_DISCLOSURE.md`.

### Performance & Benchmarking
```
docs/performance/
├── README.md                        - (real) directory overview
└── PERFORMANCE_TUNING.md            - Parameter optimization
```
Not created: `LOAD_TESTING.md`, `PROFILING_GUIDE.md`,
`RESOURCE_REQUIREMENTS.md`, `PERFORMANCE_REGRESSION.md`. The real benchmark
entrypoint is [BENCHMARKS_AND_REPRODUCIBILITY.md](BENCHMARKS_AND_REPRODUCIBILITY.md)
at the docs root, not under `performance/`.

### Formal Verification & Proofs
```
docs/formal-verification/
├── README.md                        - (real) directory overview
├── FORMAL_VERIFICATION_GUIDE.md     - Lean setup, verification
└── THEOREM_SPECIFICATIONS.md        - 6 theorem claims
```
Not created: `PROOF_TRACEABILITY_MATRIX.md` (see the real
[proofs/FORMAL_TRACEABILITY_MATRIX.md](../proofs/FORMAL_TRACEABILITY_MATRIX.md)
instead), `PROOF_CHECKLIST.md`, `EXTENDING_PROOFS.md`.

### Examples & Tutorials
```
docs/examples/
├── README.md                        - (real) directory overview
└── CUSTOM_AGGREGATION.md            - Custom aggregation functions
```
Not created: `QUICKSTART_PYTORCH.md`, `QUICKSTART_TENSORFLOW.md`,
`FLOWER_INTEGRATION.md` (there is a real, differently-named
[docs/flower-integration.md](flower-integration.md) at the docs root),
`BYZANTINE_ATTACK_SIMULATION.md`, `MONITORING_SETUP.md`,
`MULTI_CLOUD_DEPLOYMENT.md`.

---

## Documentation Organization Strategy

### Root Level (`/docs/`)
Only index and quick reference files:
- `INDEX.md` (this file) - Central navigation hub
- `README.md` - Docs overview
- `ARCHITECTURE.md` - System overview (1 page)
- `PHASE_4_PRODUCTION_DEPLOYMENT.md` - Latest phase summary

### Subdirectories
- `architecture/` - System design deep dives (8-15 pages each)
- `guides/` - Step-by-step operational procedures (10-20 pages each)
- `api/` - API documentation and examples (5-10 pages each)
- `security/` - Security, compliance, threat model (5-10 pages each)
- `performance/` - Benchmarks, tuning, profiling (5-15 pages each)
- `formal-verification/` - Lean proofs, specifications (20+ pages total)
- `examples/` - Working code samples, tutorials (5-10 pages each)
- `archive/` - Deprecated/historical documentation with dated inventory pages
- `tdf/` - Trusted Datacenter Federation specifications

---

## Documentation Maintenance

### Version Control
- Major version docs: Tagged with release version
- API docs: Maintained in sync with `go.mod`
- Examples: Updated with each SDK release
- Benchmarks: Refreshed with each performance gate

### PR Review Process
1. New documentation added in appropriate `docs/` subdirectory
2. Link updated in relevant `INDEX.md` or section README
3. No documentation files should exist in repo root (except README.md)
4. Cross-references validated before merge

### Refresh Cadence
- **Weekly:** Performance benchmarks, operational metrics
- **Monthly:** Examples, tutorials, integrations
- **Quarterly:** Architecture diagrams, API reference
- **Annually:** Compliance, security audit findings

---

## Quick Lookup by Role

### For Developers
1. [Getting Started](guides/GETTING_STARTED.md)
2. [API Reference](api/API_REFERENCE.md)
3. [Architecture Overview](ARCHITECTURE.md)
4. [Examples](examples/)
5. [Testing & Development](guides/DEVELOPMENT.md)

### For DevOps / SRE
1. [Deployment Guide](guides/DEPLOYMENT.md)
2. [Operations Guide](guides/OPERATIONS.md)
3. [Monitoring & Observability](guides/MONITORING_OBSERVABILITY.md)
4. [Scaling Operations](guides/SCALING_OPERATIONS.md)
5. [Troubleshooting](guides/TROUBLESHOOTING.md)

### For Security Officers
1. [Security Overview](security/SECURITY.md)
2. [Compliance](security/COMPLIANCE.md)
3. [Threat Model](security/THREAT_MODEL.md)
4. [Incident Response](security/INCIDENT_RESPONSE.md)
5. [Supply Chain](security/SUPPLY_CHAIN_SECURITY.md)

### For Data Scientists
1. [Getting Started](guides/GETTING_STARTED.md)
2. [Python SDK Guide](api/PYTHON_SDK_GUIDE.md)
3. [Examples](examples/)
4. [Custom Aggregation](examples/CUSTOM_AGGREGATION.md)
5. [Performance Tuning](performance/PERFORMANCE_TUNING.md)

### For Researchers
1. [Formal Verification](formal-verification/FORMAL_VERIFICATION_GUIDE.md)
2. [Theorem Specifications](formal-verification/THEOREM_SPECIFICATIONS.md)
3. [Byzantine Resilience Architecture](architecture/BYZANTINE_RESILIENCE.md)
4. [Differential Privacy](architecture/DIFFERENTIAL_PRIVACY.md)
5. [Academic Paper](ACADEMIC_PAPER.md)
6. [Workshop Paper: Composition Counterexample + Rational Chernoff](WORKSHOP_PAPER.md)

---

## Documentation Status

The "Complete ✅" checklist previously here overstated what exists. A
documentation audit found two separate problems, both now corrected in this
file:

1. Files this index links to under `docs/architecture/`, `guides/`,
   `api/`, `security/`, `performance/`, `formal-verification/`, and
   `examples/` are real content, not placeholder scaffolds.
2. A minority of entries this index previously listed no longer exist and
   were removed from the trees above, called out under a "Not created" line
   per section instead of being silently dropped.

What's actually real and worth trusting:
- Formal proofs and specifications: real, see [proofs/FORMAL_TRACEABILITY_MATRIX.md](../proofs/FORMAL_TRACEABILITY_MATRIX.md) for the honest per-theorem scope.
- The Genesis Testnet deployment path in the root [README.md](../README.md) (Docker Compose, launch scripts) — actually runnable.
- `sdk/python/README.md` for the Python SDK API surface.
- [guides/GETTING_STARTED.md](guides/GETTING_STARTED.md) — real content as of this update, every command verified against actual scripts/Makefile targets/Compose files in this repo.
- **Security docs** (`docs/security/`): incident response, threat model, supply chain, security overview, compliance — all real as of 2026-11-04 (PR #253).
- **API docs** (`docs/api/`): API reference, gRPC federation service, Python SDK guide — real as of 2026-11-04 (PR #254).
- **Architecture docs** (`docs/architecture/`, `docs/ARCHITECTURE.md`): real as of 2026-11-04 (PR #255).
- **Operations docs** (`docs/guides/`): operations, deployment, monitoring, troubleshooting, scaling, post-deployment validation, development — real as of 2026-11-04 (PR #256).
- External audit scope: `docs/EXTERNAL_AUDIT_SCOPE.md`, `AUDITS.md` (PR #252).

No 5-line placeholder scaffolds remain under `docs/` (verified: `grep -rl "Scaffold document created" docs/` returns 0).

### In Progress 🔄
- Publishing guides to external wiki
- Adding video tutorials
- Community contribution examples

### Planned 📋
- Multi-language documentation (Chinese, Spanish, German)
- Academy/certification program
- Integration partner documentation

---

## Contributing to Documentation

### Adding New Documentation
1. Place file in appropriate `docs/subdirectory/`
2. Cross-reference from relevant index page
3. Submit PR with documentation changes

(There is no `docs/CONTRIBUTING_DOCS.md` template — an earlier version of
this index referenced one that was never created.)

### Updating Existing Documentation
1. Make changes in appropriate file
2. Verify all cross-references still valid
3. Run the link checker: `python3 scripts/ci/check_markdown_links.py`
   (also runs as CI in `.github/workflows/markdown-link-check.yml` on every
   PR)
4. Submit PR with documentation changes

### Documentation Standards
- **Format:** Markdown (GitHub-flavored)
- **Max Length:** 30 pages per document (split if longer)
- **Code Examples:** Must be tested and reproducible
- **Links:** Must be relative (within docs/) or absolute (to main repo)
- **Diagrams:** Use Mermaid or ASCII art, no images
- **Tables:** Use markdown format, max 10 rows per table

---

## Feedback & Issues

**Have a documentation issue?**
- Report: [GitHub Issues](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues)
- Discuss: [GitHub Discussions](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/discussions)
- Contribute: See [CONTRIBUTING.md](../CONTRIBUTING.md)

**Need something clarified?**
- Check this index first
- Search existing issues
- Open new issue with `docs` label
- Propose improvement via PR

---

## Related Resources

- **GitHub Repository:** https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto
- **Academic Paper:** [ACADEMIC_PAPER.md](ACADEMIC_PAPER.md)
- **Workshop Paper:** [WORKSHOP_PAPER.md](WORKSHOP_PAPER.md) — machine-checked disproof of deterministic hierarchical composition, and the rational Chernoff repair.
- **White Paper:** [WHITE_PAPER.md](WHITE_PAPER.md)
- **Roadmap:** [ROADMAP.md](../ROADMAP.md)
- **Gold-Standard Plan:** [GOLD_STANDARD_PLAN.md](GOLD_STANDARD_PLAN.md)
- **Contributing:** [CONTRIBUTING.md](../CONTRIBUTING.md)
- **Security Policy:** [SECURITY.md](security/SECURITY.md)

---

**Last Updated:** 2026-12-20
**Maintainer:** Sovereign-Mohawk Core Team  
**License:** Apache 2.0
