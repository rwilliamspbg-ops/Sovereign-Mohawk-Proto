# Sovereign Mohawk Proto

![Sovereign Mohawk Proto](assets/img/social-preview.png)

## MOHAWK: Mobile Offloading Heterogenous Adaptive Weights for Knowledge

**Research-first scope.** This is a formal-methods research prototype, not a certified or production-hardened system: the Lean development is axiom-free and sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations — eight pre-existing plus three new negative controls added by the Ed25519/Float boundary work (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)), but its theorems hold for stated models and hypotheses, and the Go↔Lean correspondence is empirical. Start with [Claim Boundary v1](docs/CLAIM_BOUNDARY_V1.md) (the authoritative claim surface), then the [formal claim boundary](docs/FORMAL_CLAIM_BOUNDARY.md) and the [traceability matrix](proofs/FORMAL_TRACEABILITY_MATRIX.md) for per-claim status. We do **not** claim end-to-end theorem-proved security, Groth16/q-SDH knowledge soundness, or EU AI Act certification. No 10 ms verifier is claimed — measured ZK costs are 1.703 ms verify / 55.5 ms prove ([results/zk/weight-proof-latest.json](results/zk/weight-proof-latest.json)).

[![Latest Tag](https://img.shields.io/github/v/release/rwilliamspbg-ops/Sovereign-Mohawk-Proto?display_name=tag&label=Latest%20Tag)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases)
[![Build](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/build-test.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/build-test.yml)
[![Go Test](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml)
[![Go Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Frwilliamspbg-ops%2FSovereign-Mohawk-Proto%2Fbadges%2Fgo_coverage_badge.json)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml)
[![CodeQL](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/codeql-analysis.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/codeql-analysis.yml)
[![Dependency CVE Scan](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/security-audit-gate.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/security-audit-gate.yml)
[![Security Supply Chain](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/security-supply-chain.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/security-supply-chain.yml)
[![Simulator Scale Smoke](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/simulator-scale-smoke.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/simulator-scale-smoke.yml)
[![Verify Proofs](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/verify-proofs.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/verify-proofs.yml)
[![Action Pin Check](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/workflow-action-pin-check.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/workflow-action-pin-check.yml)
[![Performance Gate](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/performance-gate.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/performance-gate.yml)
[![Latest Release Performance Gate](https://img.shields.io/endpoint?url=https://raw.githubusercontent.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/badges/results/metrics/latest_release_performance_badge.json)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/release-performance-evidence.yml)
[![Research Readiness Gate](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/mainnet-readiness-gate.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/mainnet-readiness-gate.yml)
[![Research Chaos Gate](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/mainnet-chaos-gate.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/mainnet-chaos-gate.yml)
[![GA Tag Safety](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/ga-tag-safety.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/ga-tag-safety.yml)
[![Go Version](https://img.shields.io/github/go-mod/go-version/rwilliamspbg-ops/Sovereign-Mohawk-Proto)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/blob/main/go.mod)
[![Python SDK](https://img.shields.io/pypi/v/mohawk?label=Python%20SDK)](https://pypi.org/project/mohawk/)
[![Compatibility](https://img.shields.io/badge/Compatibility-Linux%20%7C%20macOS%20%7C%20Windows-2ea043)](docs/HARDWARE_COMPATIBILITY.md)
[![Testnet Status](https://img.shields.io/website?url=https%3A%2F%2Frwilliamspbg-ops.github.io%2FSovereign-Mohawk-Proto%2F&label=Testnet%20Status)](https://rwilliamspbg-ops.github.io/Sovereign-Mohawk-Proto/)
[![PQC Transport](https://img.shields.io/badge/PQC%20Transport-x25519--mlkem768--hybrid-6f42c1)](SECURITY.md)
[![TPM Identity](https://img.shields.io/badge/TPM%20Identity-XMSS%20Enforced-6f42c1)](SECURITY.md)
[![PQC Migration](https://img.shields.io/badge/PQC%20Migration-Crypto%20After%20Epoch%20Enabled-2ea043)](docs/RELEASE_NOTES_PQC_OVERHAUL.md)
[![MRC Transport](https://img.shields.io/badge/MRC%20Transport-Multi--Path%20Spraying-FF8C00)](docs/architecture/TRANSPORT_LAYER.md)
[![Streaming Aggregator](https://img.shields.io/badge/Streaming%20Aggregator-chunk%20reassembly-green)](internal/streaming_aggregator.go)
[![Multi-Tier Federation](https://img.shields.io/badge/Federation-Regional→Continental→Global-blueviolet)](internal/federation)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE.md)

**Claim boundary:** Lean theorems verify stated mathematical models; Go ↔ Lean correspondence is empirical (pinned vectors/traces), not a machine-checked cross-language proof. `Verify Proofs` runs CI Lean builds and placeholder lint; it is not end-to-end binary verification. `Research Readiness Gate` checks monitoring/tokenomics invariants on a CI-hosted Docker stack; it is not production-readiness certification.

**Badge scope:** every workflow badge above reports only the status of its named CI job, not an independent audit or certification. In particular, *Dependency CVE Scan* runs `govulncheck ./...` (a dependency CVE scan), and *Research Readiness Gate* checks monitoring/tokenomics invariants (target health and minimum proof/hybrid verification counts) on a CI-hosted Docker stack — neither asserts production readiness. Go-live attestations are self-attested in-repo JSON (`self_attested`, `independent_review: false`), not independently audited.

Sovereign Mohawk Proto is a federated-learning **runtime** with **modeled** Byzantine resilience, RDP privacy accounting, TPM-backed attestation, and deployable observability. It is a research prototype: the Lean development is axiom-free and sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations — eight pre-existing plus three new negative controls added by the Ed25519/Float boundary work (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)), but its theorems are about stated **models**, not a machine-checked proof of the Go binary, and the Go↔Lean correspondence is empirical. The contribution includes a documented **negative result** — deterministic hierarchical Multi-Krum composition is false, with a machine-checked counterexample — a **probabilistic repair** under a stated i.i.d. Bernoulli sampling model, and a **claim-hygiene workflow** that keeps status labels tied to evidence. Start with the [per-claim traceability matrix](proofs/FORMAL_TRACEABILITY_MATRIX.md) and the two short notes: [the hierarchical Multi-Krum negative result](docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md) and [the claim-hygiene method](docs/CLAIM_HYGIENE_METHOD.md). Read each row's Notes column: "proved" here always means "proved under the row's stated hypotheses and scope". The "10M" figure is a Lean theorem parameter, not a deployed scale; see [Scale, honestly stated](#scale-honestly-stated).

## Seeking External Formal Review

We are actively seeking **independent review** of the formal claims (Lean 4 theorems,
refinement bridges, Ed25519 UF-CMA reduction, MiMC/ZK circuit, convergence and
straggler models) and the Go runtime security surface — on a **zero budget**.

- **Audit scope & how to review**: [`docs/EXTERNAL_AUDIT_SCOPE.md`](docs/EXTERNAL_AUDIT_SCOPE.md)
- **Open review issues**: [label `audit-help-wanted`](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues?q=label%3Aaudit-help-wanted)
- **Review log**: [`AUDITS.md`](AUDITS.md)
- **Rebuild & check**: `cd proofs && lake build` then
  `python3 scripts/check_refinement.py --lean proofs/Specification/System.lean --go internal/`

Contributors receive public credit, co-authorship on resulting notes, and
letters of recommendation. See the scope doc for the prioritized component list
and the full axiom/sorry inventory.

## Run Sovereign FL In Under 5 Minutes

**Goal:** Flower-level developer friendliness with *modeled* Byzantine
resilience, a documented negative result, and a probabilistic repair under a
stated sampling model (see [Formal Verification Status](#formal-verification-status)
and [the negative result](docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md) —
several claims are surrogates or empirical correspondences, not
machine-checked facts about the Go runtime), sovereign trust roots, and
quantum-ready transport.

Start from source:

```bash
git clone https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto.git
cd Sovereign-Mohawk-Proto
make build-python-lib
cd sdk/python
pip install -e .[flower]
python examples/flower_integrated/quickstart_pytorch.py --ci
```

Or install the SDK package directly from PyPI:

```bash
pip install mohawk[flower]
```

What this gives you immediately:

- A Flower-compatible client flow with Mohawk security primitives.
- End-to-end update exchange path suitable for local smoke tests.
- A fast migration lane from existing Flower workloads.

Next deployment steps:

- Local multi-node stack: `./scripts/genesis-launch.sh --all-nodes`
- Sandbox validation profile: `make sandbox-up`
- Kubernetes baseline: `./scripts/helm-install.sh`
- Kind deployment path: `make deploy-to-kind`
- Cloud bootstrap scaffolds: `deploy/cloud-templates/README.md`

Simulator-first local scaling test (1k virtual nodes — a local simulator run,
not a deployed network; source
[sdk/python/examples/flower_integrated/local_simulator.py](sdk/python/examples/flower_integrated/local_simulator.py),
target in [Makefile](Makefile)):

```bash
make simulate-fl-1k
```

Benchmarks and reproducibility entrypoint: [docs/BENCHMARKS_AND_REPRODUCIBILITY.md](docs/BENCHMARKS_AND_REPRODUCIBILITY.md)

Adoption execution tracker (30/60/90): [docs/ADOPTION_ACCELERATION_PLAN.md](docs/ADOPTION_ACCELERATION_PLAN.md)

## Formal Verification Status

**Boundary:** Lean theorems verify stated mathematical models; Go ↔ Lean correspondence is empirical (pinned vectors/traces), not a machine-checked cross-language proof. `Verify Proofs` and `Research Readiness Gate` are CI/operations gates, not end-to-end binary verification or production certification.

- Lean source of truth: [proofs/LeanFormalization.lean](proofs/LeanFormalization.lean)
- Theorem modules: [proofs/LeanFormalization/](proofs/LeanFormalization/)
- **Traceability matrix** (theorem claim → Lean module → runtime test evidence → status): [proofs/FORMAL_TRACEABILITY_MATRIX.md](proofs/FORMAL_TRACEABILITY_MATRIX.md) — _start here first; it tracks 51 rows covering the 6 top-level claims in [proofs/theorem_claims.json](proofs/theorem_claims.json), each with its own status (`fully_formalized`, `surrogate_verified_*`, `model_verified`, or `Phase 4 model`) and, where relevant, an explicit note on what is **not** yet proven. Read the Notes column, not just the Status column — several entries carry caveats that qualify the headline status._ <!-- matrix-rows: 51 -->
- **How claims stay honest:** [docs/CLAIM_HYGIENE_METHOD.md](docs/CLAIM_HYGIENE_METHOD.md) — the lint + claim-transition-log workflow, with three cases the gate caught.

### What the status labels actually mean

The Lean development is **axiom-free and sorry-free** -- no hand-written `axiom`, no `sorry` -- apart from eleven `native_decide`/`Lean.ofReduceBool` declarations -- eight pre-existing plus three new negative controls added by the Ed25519/Float boundary work (all negative controls or IEEE-754 testbed lemmas; [Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)): `#print axioms` over all
validated theorem symbols (regenerated by CI into
[results/proofs/formal_validation_report.json](results/proofs/formal_validation_report.json))
reports only Mathlib's foundation (`propext`, `Classical.choice`, `Quot.sound`),
and the placeholder scan passes with an empty allowlist. **Five** assumptions <!-- standing-assumptions: 5 -->
remain, all carried as **explicit hypotheses at each use site**, never as
axioms:

- `FloatOrderLaws` in `proofs/Refinement/MultiKrum.lean` — the IEEE-754
  non-NaN total-order laws. Lean's `Float.le` is opaque, so these cannot be
  derived; they are true of the runtime comparison, restricted to non-NaN
  values (which is load-bearing: `NaN ≤ NaN` is `false`).
- `Fact (Nat.Prime dlL)` in `proofs/LeanFormalization/DiscreteLogReduction.lean`
  — primality of the 253-bit Ed25519 subgroup order `L`. Out of scope to
  re-derive in Lean; standard and externally checkable.
- `SchnorrDLHard` in `proofs/LeanFormalization/SchnorrForking.lean` — the
  discrete-logarithm hardness assumption the Schnorr forking reduction is
  conditioned on. A `def`, not an axiom: it is the assumption the security
  statement *consumes*, not something the development asserts.
- `Ed25519GroupLaws affineBase` in
  `proofs/LeanFormalization/Ed25519VerificationEquation.lean` — four group laws
  (distributivity, composition, well-definedness,
  cancellation) for the **unaudited** `affineScalarMulImpl`/`affineAdd`. These
  are assumed, not proved; the module docstring and traceability row 26 say so,
  and `constantMul_*` are negative controls.
  **This hypothesis is refuted in its unrestricted form**: `Ed25519GroupLaws
  affineBase` fails at the 256-bit implementation (2^256·B = O while
  2^255·B + 2^255·B is finite, and the odd subgroup order L does not divide
  2^256), so every theorem carrying it — `verificationEquation_iff_ModEq`,
  `ed25519_two_equations_recover`, the six UF-CMA theorems and `DLP.lean` —
  is vacuous unless it is migrated to the canonical-exponent formulation, which
  those statements do not use. `Ed25519GroupLawsResidual` is declared but is
  **explicitly not claimed inhabited**: it needs associativity of `affineAdd`
  plus the `smulFold` recurrence, i.e. the same theorem. See
  `proofs/LeanFormalization/Ed25519GroupLawsBoundary.lean`.
- `Groth16KnowledgeSound` in `proofs/Refinement/ZKCircuit.lean` -- Groth16
  knowledge soundness in the algebraic group model, supplied as an explicit
  structure at each use site rather than an axiom. It is mechanised externally
  by Bailey and Miller (USENIX Security 2024) but not adoptable here, since
  that development pins Mathlib `v4.33.0` against this tree's `v4.30.0-rc2`
  and Lake resolves a single Mathlib. See
  `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` and `docs/EXTERNAL_AUDIT_SCOPE.md`.

"Axiom-free" is therefore a statement about the *proof tree*, not about
*trust*: these five assumptions are still assumed, and the eleven `native_decide`/`Lean.ofReduceBool` declarations ([Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)) are a toolchain trust, not a mathematical assumption. The status labels describe
how much of the system a claim covers:

| Label | Meaning |
|---|---|
| `fully_formalized` | Machine-checked, but still conditional on the theorem's own stated hypotheses. It is not a claim about the Go binary. |
| `surrogate_verified` / `surrogate_verified_*` | A simplified model or surrogate quantity is proved; the real system is not. |
| `model_verified` / `Phase 4 model` / `measure_theoretic_verified` | Proved about an abstract model (cost model, data model, probability model), not about the deployed runtime. |
| `empirically_verified` / `*_empirically_validated` | Agreement between Lean and Go observed on pinned vectors or replayed traces. Lean cannot invoke Go source, so this is **never** a machine-checked cross-language equality. |
| `fixed_vacuous_stub` | A prior `True`-stub placeholder; now a real statement, but with only formula-level Go correspondence. |

If a claim matters to you, open its row in the matrix and read the Notes
column — that is where the caveats live.
- Machine-checkable formal validation report: [results/proofs/formal_validation_report.json](results/proofs/formal_validation_report.json)
- Verification bundle manifest + archive: [results/proofs/formal-verification-bundle/bundle_manifest.json](results/proofs/formal-verification-bundle/bundle_manifest.json), [results/proofs/formal-verification-bundle.tar.gz](results/proofs/formal-verification-bundle.tar.gz)
- Independent verifier guide: [docs/FORMAL_VERIFICATION_GUIDE.md](docs/FORMAL_VERIFICATION_GUIDE.md)
- **Required** CI formal proof gate (blocks merge to `main`): [.github/workflows/full-validation-pr-gate.yml](.github/workflows/full-validation-pr-gate.yml) (`full-validation-fast`, which builds the full Lean suite and runs the vacuous-theorem lint)
- Additional, non-required Lean workflows (same checks plus artifact/bundle generation, run for visibility but do not block merge): [.github/workflows/verify-proofs.yml](.github/workflows/verify-proofs.yml) (`verify-lean-formalization`), [.github/workflows/verify-formal-proofs.yml](.github/workflows/verify-formal-proofs.yml)
- Mathlib disk-space safeguard in CI: all three jobs above run pre-build runner cleanup before Lean/Lake build steps
- Latest local verification log (build + placeholder scan): [proofs/manual_verify.log](proofs/manual_verify.log)


Formal report and bundle checks:

```bash
make refresh-formal-validation
make validate-formal
make validate-formal-tooling-tests
make validate-formal-container
make package-formal-verification-artifacts
```

---

## Documentation Index

**Complete documentation is indexed at [docs/INDEX.md](docs/INDEX.md)**

Quick Links:
- **[Architecture](docs/architecture/)** - System design (transport, streaming, federation)
- **[Deployment](docs/guides/)** - Docker, Kubernetes, Cloud deployment
- **[Operations](docs/guides/)** - Monitoring, troubleshooting, runbooks
- **[API Reference](docs/api/)** - Go packages, Python SDK, gRPC services
- **[Security](docs/security/)** - PQC, TPM, compliance, threat model
- **[Performance](docs/performance/)** - Benchmarks, tuning, profiling
- **[Archive](docs/archive/root-cleanup-2026-04/README.md)** - Historical root cleanup index and superseded docs
- **[Examples](docs/examples/)** - PyTorch, TensorFlow, Flower integration
- **[Phase 4](docs/PHASE_4_PRODUCTION_DEPLOYMENT.md)** - What's real vs. fabricated in the old "production deployment" doc


See [docs/INDEX.md](docs/INDEX.md) for complete navigation and role-based quick links.

---

## Multi-Tier Transport & Federation (Internal Packages)

**Status:** Core packages implemented and unit/integration tested; the "Phase 4"
production deployment tooling previously documented here (a dedicated
`docker-compose.phase4-prod.yml`, `deploy/kubernetes/phase4-prod/`,
`scripts/phase4/*.sh`, and specific throughput/latency numbers) does not
exist in this repository and was removed from this section rather than left
as broken instructions. Use the [Genesis Testnet](#genesis-testnet) section
above for an actual, runnable multi-node stack.

### What's real

- **`internal/transport`** — the MRC (multi-path spraying) transport
  adapter, with `go test ./internal/transport/...` passing.
- **`internal/streaming_aggregator.go`** — non-blocking chunk
  reassembly/buffering for streaming gradient ingestion, with `go test -run
  TestStreamingAggregator ./internal/` passing (chunk reassembly,
  out-of-order chunks, multi-tensor buffering, stale-buffer eviction,
  overflow rejection).
- **`internal/federation`** — Regional→Continental→Global gRPC-based
  aggregation hierarchy, with `go test ./internal/federation/...` passing,
  including a simulated 100-node scenario (`TestFederationScenario100Nodes`).
- **Byzantine filtering:** Multi-Krum, exercised via the Genesis Testnet
  stack and `internal/multikrum*_test.go`.
- **Monitoring:** Prometheus + Grafana are real and wired up by
  `./scripts/genesis-launch.sh` / `docker-compose.full.yml` (see endpoints in
  the Genesis Testnet section). Jaeger distributed tracing is not currently
  wired into the default compose stack.

### What was fabricated in the previous version of this section

- The `docker-compose.phase4-prod.yml`, `deploy/kubernetes/phase4-prod/`, and
  `scripts/phase4/{health-check,validate-federation,stress-test-federation}.sh`
  paths did not exist.
- "2,525 chunks/sec", "99.3% success rate", "160K+ ops/sec", "10K+ grad/sec",
  and "<300ms observed" were not backed by any benchmark result file in this
  repo. A real (if informal) local `go test -bench=BenchmarkMRCThroughput
  ./internal/transport` run on a development machine measured **17-40
  ops/sec** — nowhere near the previously claimed figure. Treat any specific
  throughput number as something to re-measure on your own hardware, not a
  guaranteed target.
- "All tests passing (9/9 unit + integration)" did not correspond to any
  actual test count in this repo.

For real, current performance methodology and how to reproduce numbers
yourself, see [PERFORMANCE.md](PERFORMANCE.md).

---

## EU AI Act High-Risk Control Mapping

Engineering control mapping (Articles 8-15), technical evidence pointers, and deployer logging guidance are documented in [COMPLIANCE.md](COMPLIANCE.md). This is not a conformity, certification, or CE-marking claim.

## Contributor Spotlight

- **Eddie Adams** ([`@Eddie-Adams`](https://github.com/Eddie-Adams))
- Recognized for the Apr 2026 security hardening patch set.
- Contribution focus: fail-closed verifier startup and constrained-runtime transport mitigation.
- Current awarded total: **1,000 points**.

## Runtime Quick Start (3 Nodes)

```bash
./scripts/genesis-launch.sh --all-nodes
docker compose ps
```

Stop stack:

```bash
docker compose down
```

## Flower + Mohawk Integration Quickstart

```bash
# from repo root
make build-python-lib
cd sdk/python
pip install -e .[flower]
python examples/flower_integrated/quickstart_pytorch.py --ci
```

For a live run that actually submits updates to aggregation, set `submit_updates=True` in your `MohawkFlowerClient` construction.

## TPM Production Closure (Self-Attested, Not Independently Audited)

Latest TPM production closure evidence (2026-04-11):

- Cross-platform matrix: [results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-04-11.md](results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-04-11.md)
- Closure validation: [results/go-live/evidence/tpm_attestation_closure_validation_2026-04-11.md](results/go-live/evidence/tpm_attestation_closure_validation_2026-04-11.md)
- Closure summary: [results/go-live/evidence/tpm_closure_summary_2026-04-11.md](results/go-live/evidence/tpm_closure_summary_2026-04-11.md)
- Attestation state (`self_attested`, `independent_review: false`): [results/go-live/attestations/tpm_attestation_production_closure.json](results/go-live/attestations/tpm_attestation_production_closure.json)

This is a self-attested in-repo evidence chain, not an independent audit. Literal `approved` labels retained in dated artifacts below use the pre-relabel spelling of `self_attested`.

## Published Router Integration Evidence

- Published Docker image integration validation: [results/go-live/evidence/router_integration_published_images_2026-04-11.md](results/go-live/evidence/router_integration_published_images_2026-04-11.md)

## Prominent Scaling Evidence

- Scaling evidence spotlight: [results/metrics/scaling_evidence_spotlight_2026-04-11.md](results/metrics/scaling_evidence_spotlight_2026-04-11.md)
- 500-node scale manifest: [captured_artifacts/500node_scale_test_manifest.json](captured_artifacts/500node_scale_test_manifest.json)
- Release performance evidence index: [results/metrics/release_performance_evidence.md](results/metrics/release_performance_evidence.md)

## Validation Notes

- Accelerator comparison artifacts are policy-driven backend profiles generated on the current host runtime. In this container, they are not device-attested NVIDIA, ROCm, or NPU measurements, so they should be read as supported-backend comparison evidence rather than hardware certification.
- TPM closure should be read as a two-step evidence chain: [results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.md](results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.md) captured an intermediate failure state, while [results/go-live/evidence/tpm_closure_summary_2026-03-28.md](results/go-live/evidence/tpm_closure_summary_2026-03-28.md) reflects the finalized self-attested closure with complete platform evidence.

## Artifact Governance

Generated artifacts are managed with retention + canonical-summary automation. Policy details are in [docs/ARTIFACT_GOVERNANCE.md](docs/ARTIFACT_GOVERNANCE.md).

```bash
scripts/manage_artifacts.sh --keep 3 --archive
scripts/manage_artifacts.sh --keep 3 --archive --apply
make artifact-summary
```

## WSL2 Validation Overlay

For host-specific passthrough validation on Windows 11 with WSL2, keep the base compose stack portable and layer the device mappings with [docker-compose.wsl2.yml](docker-compose.wsl2.yml).

```bash
docker compose -f docker-compose.yml -f docker-compose.wsl2.yml up -d mohawk-validator
```

This overlay only works when the host actually exposes `/dev/tpmrm0` and `/dev/accel/accel0` inside WSL2. If those devices are absent, treat the run as unsupported on that machine rather than as a repo misconfiguration.

## Synthesize.bio Training

Use the demo wrapper to train from either a real synthesize.bio dataset export or a local CSV dump and write the report under `results/demo/synthesize_bio/`:

```bash
DATASET=https://app.synthesize.bio/datasets/<dataset-id> ./scripts/run_synthesizebio_demo.sh
# or
INPUT_CSV=/path/to/export.csv ./scripts/run_synthesizebio_demo.sh
```

For a Docker-native end-to-end run that starts the stack, trains, validates, and copies artifacts into the repo, use:

```bash
DATASET=https://app.synthesize.bio/datasets/<dataset-id> VALIDATION_PROFILE=fast ./scripts/run_synthesizebio_demo_in_docker.sh
```

## Security Defaults (Current)

- Proof verifier boot path is fail-closed by default; silent runtime disable is not allowed.
- Insecure verifier fallback is opt-in for CI/dev only with `MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=true`.
- Privacy composition is standardized on RDP with a fixed target epsilon budget (`epsilon=2.0`); that is the RDP accountant's configuration, not a DP release guarantee -- no production path is a DP release path ([docs/DP_RELEASE_BOUNDARY.md](docs/DP_RELEASE_BOUNDARY.md)).
- Formal Byzantine checks are fail-closed in aggregator services when required inputs are missing.
- WASM static guardrails enforce size/function/import/local limits before module instantiation.
- Production TPM mode rejects software/fake fallback without required build tags.
- Deployment profile defaults to TCP-only libp2p by setting `MOHAWK_DISABLE_QUIC=true` in compose profiles, avoiding UDP buffer issues in constrained hosts.

## Most Used Commands

```bash
# Local mini sandbox
make sandbox-up
python3 tests/scripts/python/run_full_validation_suite.py --profile fast
make sandbox-down

# Full local 3-node stack
./scripts/launch_full_stack_3_nodes.sh --no-build

# Formal go-live checks
make go-live-gate-advisory
make golden-path-e2e
```

## Documentation Map

- Deployment flow: [DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md](docs/archive/root-cleanup-2026-07/DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md)
- Operations and incident response: [OPERATIONS_RUNBOOK.md](docs/OPERATIONS_RUNBOOK.md)
- Performance benchmarking contract and regression policy: [PERFORMANCE.md](PERFORMANCE.md)
- Security policy and threat model: [SECURITY.md](SECURITY.md)
- EU AI compliance matrix (Articles 8-15): [COMPLIANCE.md](COMPLIANCE.md)
- QMS manual: [QMS_SYSTEM_MANUAL.md](docs/QMS_SYSTEM_MANUAL.md)
- Technical documentation file structure: [TECHNICAL_DOCUMENTATION_FILE.md](docs/archive/root-cleanup-2026-07/TECHNICAL_DOCUMENTATION_FILE.md)
- Technical documentation template: [docs/tdf/TECHNICAL_FILE_TEMPLATE.md](docs/tdf/TECHNICAL_FILE_TEMPLATE.md)
- Cross-vertical federated router: [docs/CROSS_VERTICAL_FEDERATED_ROUTER.md](docs/CROSS_VERTICAL_FEDERATED_ROUTER.md)
- Artifact governance and retention policy: [docs/ARTIFACT_GOVERNANCE.md](docs/ARTIFACT_GOVERNANCE.md)
- Notified body early-engagement checklist: [docs/tdf/NOTIFIED_BODY_EARLY_ENGAGEMENT.md](docs/tdf/NOTIFIED_BODY_EARLY_ENGAGEMENT.md)
- Conformity assessment and CE path: [CONFORMITY_ASSESSMENT_AND_CE_PATH.md](docs/CONFORMITY_ASSESSMENT_AND_CE_PATH.md)
- Post-market monitoring and incident reporting: [POST_MARKET_MONITORING_AND_INCIDENT_REPORTING.md](docs/POST_MARKET_MONITORING_AND_INCIDENT_REPORTING.md)
- EU database registration plan: [docs/archive/root-cleanup-2026-04/EU_DATABASE_REGISTRATION_PLAN.md](docs/archive/root-cleanup-2026-04/EU_DATABASE_REGISTRATION_PLAN.md)
- Release checklist: [RELEASE_CHECKLIST_v1.0.0_RC.md](docs/archive/root-cleanup-2026-07/RELEASE_CHECKLIST_v1.0.0_RC.md)
- Roadmap and milestones: [ROADMAP.md](ROADMAP.md)
- Changelog: [CHANGELOG.md](CHANGELOG.md)

Naming context and attribution are documented in [NAMING.md](NAMING.md).

## 🧭 Hierarchy of Trust

```mermaid
flowchart TB
    G["Global Layer<br/>Synthesis & Ledger Finality"]
    C["Continental Layer<br/>zk-SNARK Verification"]
    R["Regional Layer<br/>Byzantine Filtering (Multi-Krum)"]
    E["Edge Layer<br/>10M design target (Local Differential Privacy: not implemented)"]

    E --> R --> C --> G
```
The "10M" label is a theorem parameter, not a measured deployment; see [Scale, honestly stated](#scale-honestly-stated) below for the 500-node, 10k-smoke and 1k-simulator evidence.

Trust and verification harden as updates move upward from edge privacy-preserving clients to global finality.

---

## 🚀 Why Mohawk?

Traditional federated learning protocols struggle with linear scaling bottlenecks, brittle trust models, and limited runtime interoperability. Sovereign-Mohawk combines machine-checked Lean formalization *models* of the protocol with deployment-grade runtime components so the protocol can be tested, monitored, and integrated instead of staying paper-only. The Lean side is not a proof of the Go binary: each claim is proved about a stated model, and where the two sides are compared at all, the comparison is empirical.

### 📊 Comparative Analysis

| Feature | NVIDIA FLARE | PySyft | **Sovereign-Mohawk** |
| :--- | :---: | :---: | :---: |
| **Lean Formalization + CI Gate** | Not presented | Not presented | **Yes (`proofs/LeanFormalization` + CI build/placeholder checks)** |
| **Byzantine Resilience Claim** | No published 55.5% theorem guarantee | No published 55.5% theorem guarantee | **Disproven as stated** — the deterministic composition claim has a machine-checked counterexample; a single-tier 5/9 guard check (`surrogate_verified`) and a probabilistic Chernoff repair are machine-checked. See [matrix row 1](proofs/FORMAL_TRACEABILITY_MATRIX.md) and [the negative-result note](docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md). |
| **Targeted Scale Envelope** | Enterprise FL deployments | Research/privacy-focused FL workflows | **10M-node design parameter** in the Lean theorems; the reproducible evidence is 500-node / 10k smoke / 1k simulator — see [Scale, honestly stated](#scale-honestly-stated). |
| **Communication Complexity** | Aggregation-centric orchestration | Aggregation-centric orchestration | **Logarithmic path-depth proxy; total bytes model-dependent** |
| **PQC Enforcement (2026 Profile)** | No default hybrid KEX + XMSS + crypto-cutover profile | No default hybrid KEX + XMSS + crypto-cutover profile | **Default-enforced PQC profile** |
| **Proof Verification Path** | No native zk proof verification baseline | No native zk proof verification baseline | **BN254 Groth16 bound to the `WeightUpdateCircuit` statement (model hashes, dataset commitment, norm bound, DP ε, gradient/noise witness), with the retired fixed-genesis placeholder default-deny (refused unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1`, a development hatch that production mode overrides) + SHA-256 commitment-backed STARK transcript path** |
| **Operational Readiness Gates** | Platform-dependent | Platform-dependent | **One-click readiness + chaos + digest artifacts** |

### Scale, honestly stated

"10M" is a parameter in the Lean theorem statements — e.g. `theorem1_global_bound_checked` and the 200×50,000 committee model in `chernoff_hierarchical_bound_deployment_scale` in [proofs/LeanFormalization/Theorem1BFT.lean](proofs/LeanFormalization/Theorem1BFT.lean), matrix rows 1 and 17 — **not** a deployment that was run. The real, reproducible evidence is smaller and each item carries its own limit:

- **500 nodes** — scale-test manifest [results/scale/500node_scale_test_manifest.json](results/scale/500node_scale_test_manifest.json); timing detail in [captured_artifacts/tpm_fl_500node_scaling_commit_record.json](captured_artifacts/tpm_fl_500node_scaling_commit_record.json).
- **10k synthetic smoke, not a 10k deployment** — [captured_artifacts/fedavg_10k_node_runtime_evaluation_2026-04-13.md](captured_artifacts/fedavg_10k_node_runtime_evaluation_2026-04-13.md) explicitly states it "does not yet demonstrate real 10k-node runtime scaling"; the raw smoke result is [test-results/swarm-runtime/fedavg_10k_byzantine_round.txt](test-results/swarm-runtime/fedavg_10k_byzantine_round.txt).
- **1k local simulator** — [sdk/python/examples/flower_integrated/local_simulator.py](sdk/python/examples/flower_integrated/local_simulator.py), run via `make simulate-fl-1k` ([Makefile](Makefile), line 214); CI smoke runs 256 virtual nodes in [.github/workflows/simulator-scale-smoke.yml](.github/workflows/simulator-scale-smoke.yml).

---

## 🎬 PySyft Integration Demo (5 Minutes)

Watch the short walkthrough showing MOHAWK orchestration + PySyft-style FL flow:

* Demo feed: [@RyanWill98382 on X](https://twitter.com/RyanWill98382)
* Search shortcut: [PySyft + Sovereign Mohawk demo posts](https://twitter.com/search?q=from%3ARyanWill98382%20PySyft%20Sovereign%20Mohawk&src=typed_query)

---

## ✨ Key Capabilities

* 🛡️ **Byzantine Fault Tolerance — *not* what the old claim said.** The
  deterministic claim "hierarchical composition of per-tier Multi-Krum guards
  gives 55.5% Byzantine fault tolerance" was **disproven**: there is a
  machine-checked counterexample (`hierarchical_composition_counterexample`)
  showing a two-tier tree in which every tier's honest-majority guard holds
  while the global Byzantine leaf fraction is 60%. What *is* machine-checked:
  single-tier, guard-dependent arithmetic (`Theorem1BFT.lean`), and a
  **probabilistic** repair — a Chernoff bound over i.i.d. Bernoulli committee
  sampling (`chernoff_hierarchical_bound_deployment_scale`). See
  [proofs/FORMAL_TRACEABILITY_MATRIX.md](proofs/FORMAL_TRACEABILITY_MATRIX.md)
  row 1, and read its Notes column: the Go↔Lean correspondence is empirical,
  not a machine-checked cross-language equality.
  Committee assignment is not a production path: the only in-tree assignment is a
  deterministic, seeded PCG shuffle in `internal/hbft/simulator.go`, used only by
  tests. The Chernoff repair is an i.i.d. idealization, not a runtime guarantee; see
  [docs/COMMITTEE_SELECTION_AUDIT.md](docs/COMMITTEE_SELECTION_AUDIT.md).
  A full walkthrough is in [docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md](docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md).
* 🐌 **Straggler Resilience:** redundancy/liveness guard claims are tracked in [internal/stragglers.md](internal/stragglers.md) and formalized as surrogate checks in [proofs/LeanFormalization/Theorem4Liveness.lean](proofs/LeanFormalization/Theorem4Liveness.lean).
* ✅ **Circuit-bound verifier (not "instant"):** the per-update Groth16 verifier in [`internal/zkweight_circuit.go`](internal/zkweight_circuit.go) binds the model hashes, dataset commitment, norm bound, DP epsilon and update hash in a `WeightStatement`; its VK is compiled from a real R1CS. The legacy `genesisVK` verifier is a **placeholder** — a fixed pairing identity with no circuit — and is not evidence of verifiability. Cost model tracked in [proofs/cryptography.md](proofs/cryptography.md) and [proofs/LeanFormalization/Theorem5Cryptography.lean](proofs/LeanFormalization/Theorem5Cryptography.lean); measured 1.703 ms verify / 55.5 ms prove ([results/zk/weight-proof-latest.json](results/zk/weight-proof-latest.json)). Setup provenance is `single_party_dev` (in-process simulation, no real trusted setup ceremony); production mode fails closed.
* 🔏 **Ed25519 UF-CMA Formalization (experimental):** an experimental, unaudited Ed25519-style verifier (field arithmetic, twisted-Edwards point operations, SHA-512) is in [proofs/LeanFormalization/Ed25519.lean](proofs/LeanFormalization/Ed25519.lean), with the UF-CMA security statement in [proofs/LeanFormalization/TheoremUF_CMA_Ed25519.lean](proofs/LeanFormalization/TheoremUF_CMA_Ed25519.lean) (conditional on an explicit discrete-log hardness hypothesis). These results are **not unconditional**: they carry the group-law hypothesis `Ed25519GroupLaws affineBase`, and that unrestricted hypothesis is refuted for the 256-bit implementation (see the §4 note above), so the UF-CMA and DLP statements are vacuous in that form; they are non-vacuous only after migration to the canonical-exponent formulation, which they do not use. **Not** a verified production implementation; message encoding and group law are simplified and unaudited.
* 🐍 **Python SDK v2:** Accelerator, gradient, hybrid-proof, and utility-ledger helpers in the `mohawk` package.
* 🔀 **Hybrid Proof Policies:** Runtime selection for SNARK-only, STARK-backed, or hybrid verification modes.
* 💰 **Utility Coin Controls:** Persistent ledger snapshots, audit chaining, nonce replay protection, and role-gated admin operations.
* 🔁 **WASM Hash Registry + Hot Reload:** Content-addressed module loading with module-hash tracking in runtime status.
* 🧭 **Cross-Vertical Federated Router:** Policy-gated discovery, TPM-gated subscriptions, schema translation, and provenance chaining for inter-domain insight routing.
* 📊 **Tokenomics Monitoring:** Pre-provisioned Grafana dashboard for supply, holders, burn/mint dynamics, and proof cost.
* 📡 **Genesis Testnet:** Regional shard bootstrap with orchestrator, node-agent, metrics exporter, Prometheus, Grafana, and IPFS.
* ⚛️ **Quantum-Ready Controls:** Hybrid transport KEX policy, XMSS attestation mode, and dual-signature migration controls enabled in default deployment profiles.

### Quantum-Ready Defaults

Default stack profiles enforce these PQC-forward controls:

* `MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid`
* `MOHAWK_TPM_IDENTITY_SIG_MODE=xmss`
* `MOHAWK_PQC_MIGRATION_ENABLED=true`
* `MOHAWK_PQC_LOCK_LEGACY_TRANSFERS=true`
* `MOHAWK_PQC_MIGRATION_EPOCH=2027-12-31T00:00:00Z`
* `MOHAWK_PQC_REQUIRE_CRYPTO_AFTER_EPOCH=true`

The hybrid KEX is the default build configuration; classical-only X25519 is
not reachable by configuration alone. It requires the build tag
`mohawk_classical_kex` **and** `MOHAWK_ALLOW_CLASSICAL_KEX=1`; without both,
the handshake fails closed with `ErrClassicalDowngradeDenied` (no silent
fallback, no cleartext). `MOHAWK_ATTESTATION_BACKEND` defaults to `software`
because the default build has `hasHardwareTPMBuild()==false`; `hardware` is
opt-in and fails closed with a typed error when the build or device is absent.
In software mode without `MOHAWK_TPM_*_STATE_DIR`, XMSS key metadata and the
replay watermark are in-memory and lost on restart (a warning is logged).
Rekeying exists as a library API (`RekeyManager`/`RekeyIdentity`: overlap
window, issuance fence, transactional rollback of index+enrollment, states
idle/rotating/active/failed/closed); automatic rotation is not yet wired into
node-agent or the orchestrator.

Migration signing flow:

* Build canonical digest: `POST /ledger/migration/digest`
* Submit cryptographic transfer: `POST /ledger/migration/migrate`

Migration transfer supports cryptographic dual-signature fields:

* Legacy path: `legacy_algo`, `legacy_pub_key`, `legacy_sig`
* PQC path: `pqc_algo`, `pqc_pub_key`, `pqc_sig`

The canonical payload digest is produced by `MigrationSigningDigest(...)` in `internal/token`.

### Quantum-Proofing Primitives In Use

The current stack pairs classical and post-quantum controls so migration can happen with explicit cryptographic continuity:

* Transport key exchange: `x25519-mlkem768-hybrid` (classical ECDH + ML-KEM 768 hybrid).
* Attestation identity signatures: XMSS mode for TPM-backed identity metadata.
* Proof path for model verification: BN254 Groth16 zk-SNARK + SHA256 commitment-backed STARK transcript path.
* Migration signing: dual-signature transfer payloads (`legacy_*` + `pqc_*`) with epoch policy enforcement.

Reference docs:

* `RELEASE_NOTES_PQC_OVERHAUL.md`
* `SECURITY.md`
* `proofs/HUMAN_READABLE_PROOFS.md`

### PQC Readiness Overhaul (Major Release)

This release closes the 2026–2027 PQC readiness program from migration scaffolding to default deployment-profile enforcement (release-candidate scope; not a production-hardening guarantee):

Full release notes: [RELEASE_NOTES_PQC_OVERHAUL.md](docs/RELEASE_NOTES_PQC_OVERHAUL.md)

* Hybrid transport negotiation is now policy-bound at runtime (`x25519-mlkem768-hybrid`) with keyshare-size enforcement.
* TPM quote identity is bound to XMSS-capable attestation metadata and payload digesting.
* Ledger migration cutover supports epoch-enforced cryptographic dual-signature transfers.
* Orchestrator exposes digest-first migration signing APIs for deterministic operator workflows.
* One-click readiness now emits structured PASS/FAIL pipeline artifacts with toolchain alignment metadata.

---

## 🛠️ Installation

### Go Runtime

Sovereign-Mohawk is built with **Go 1.27.5+**.

```bash
git clone https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto.git
cd Sovereign-Mohawk-Proto
go mod tidy
go build ./...
```

### Python SDK

The Python SDK provides a high-level interface to the MOHAWK runtime:

```bash
make build-python-lib
cd sdk/python
pip install -e .[dev]
python -c "import mohawk; print(mohawk.__version__)"
```

**Quick Python Example:**

```python
from mohawk import MohawkNode, VerificationError

node = MohawkNode()
result = node.start(config_path="capabilities.json", node_id="node-001")

# Proof verification needs a real BN254 Groth16 proof (>= 128 bytes).
# "0x1234" is a 2-byte placeholder, so this is EXPECTED to be rejected
# (outside production mode: "invalid proof size: got 2 bytes, need 128"):
try:
    node.verify_proof({"proof": "0x1234"})
except VerificationError as exc:
    print("expected rejection:", exc)

updates = [{"node_id": "n1", "gradient": [0.1, 0.2]}]
aggregation = node.aggregate(updates)

devices = node.device_info()
compressed = node.compress_gradients([0.1, 0.2, 0.3], format="fp16")

hybrid = node.verify_hybrid_proof(
    snark_proof="s" * 128,
    stark_proof="t" * 64,
    mode="both",
)

minted = node.mint_utility_coin(
    to="edge-alice",
    amount=100.0,
    actor="protocol",
    auth_token="my-service-token",
    idempotency_key="mint-001",
    nonce=1,
)

transferred = node.transfer_utility_coin(
    from_account="edge-alice",
    to_account="edge-bob",
    amount=25.0,
    memo="reward",
    auth_token="my-service-token",
    nonce=2,
)
```

See [sdk/python/README.md](sdk/python/README.md) for the complete API reference.

`node.verify_proof(...)` forwards the payload to the Go verifier
(`VerifyZKProof`). The proof must be a real BN254 Groth16 proof of at least
128 bytes; a short proof is rejected with
`ProofTooShortError` (a `VerificationError`). The legacy `genesisVK` path
ignores any `public_inputs` field (the genesis verifying key has zero public
inputs), so it attests to nothing about submitted data — it is a placeholder
verifier. It is **default-deny**: outside production mode it is refused with
`ErrGenesisPlaceholderRejected` unless the development hatch
`MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` is set, and in production mode
(`MOHAWK_PRODUCTION_MODE=1`, or the `production` build tag) it rejects the
proof outright regardless of that variable. Even when the hatch is set the
proof remains a placeholder and attests to no data. Genuine, statement-bound
proofs come from the weight-update flow (`internal/zkprover`) and are
verified against the circuit-bound verifier; per-round data commitments use
the `DataCommitmentCircuit` path (see `internal/zksnark_circuit_verifier.go`).

### Genesis Testnet

Validated startup options:

1. Regional profile (orchestrator + shard + node-agent-1):

```bash
./scripts/genesis-launch.sh

# Start orchestrator + shard + node-agent-1..3
./scripts/genesis-launch.sh --all-nodes
```

1. Full local stack (orchestrator + 3 node agents):

```bash
./scripts/launch_full_stack_3_nodes.sh --no-build
```

Native PowerShell (Windows):

```powershell
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass
./scripts/launch_full_stack_3_nodes.ps1 -NoBuild
```

Startup checks validated in this repository:

* `./scripts/genesis-launch.sh` starts `orchestrator`, `shard-us-east`, `node-agent-1`, `prometheus`, `grafana`, `ipfs`, `tpm-metrics`.
* `./scripts/launch_full_stack_3_nodes.sh --no-build` starts `orchestrator`, `shard-us-east`, `node-agent-1..3`, `prometheus`, `grafana`, `ipfs`, `tpm-metrics`, `pyapi-metrics-exporter`.

Scalable full-stack profile (single `node-agent` service with replicas):

```bash
docker compose -f docker-compose.full.yml up -d --scale node-agent=10
```

For per-replica mTLS identities, ensure the cert pool size is >= replica count:

```bash
MOHAWK_TPM_CLIENT_CERT_POOL_SIZE=10 docker compose -f docker-compose.full.yml up -d --scale node-agent=10
```

`node-agent` replicas now fail fast at startup if their per-replica cert/key is missing.

Adding nodes after genesis start:

```bash
# Add node-agent-2 and node-agent-3 to an existing regional start
./scripts/docker-compose-wrapper.sh up -d node-agent-2 node-agent-3

# Equivalent direct Compose invocation
docker compose up -d node-agent-2 node-agent-3
```

Git Bash / Windows note:

* Use `./scripts/docker-compose-wrapper.sh ...` (with the `./scripts/` path).
* Running `docker-compose-wrapper.sh ...` without the path will fail with `command not found`.

Default endpoints after startup:

* Grafana: `http://localhost:3000`
* Prometheus: `http://localhost:9090`
* TPM metrics exporter: `http://localhost:9102/metrics`
* Orchestrator control plane: `https://localhost:8080` (mTLS enforced)

### Quick-Start Sandbox (Mini-Mohawk)

For a lightweight research/dev on-ramp, use the sandbox profile:

```bash
docker compose -f docker-compose.sandbox.yml up -d --build

# or use the wrapper script
./scripts/launch_sandbox.sh

# or use Make targets
make sandbox-up
```

Sandbox topology:

* 1 orchestrator (`orchestrator`)
* 1 shard (`shard-us-east`)
* 2 node agents (`node-agent-1`, `node-agent-2`)
* bundled Hello World FL WASM task build (`wasm-hello-world-build`)

Quick checks:

```bash
docker compose -f docker-compose.sandbox.yml ps
docker logs --tail=100 node-agent-1
docker logs --tail=100 node-agent-2
```

Stop sandbox:

```bash
docker compose -f docker-compose.sandbox.yml down

# or use the wrapper script
./scripts/launch_sandbox.sh --down

# or use Make targets
make sandbox-down
```

Local forensics drill:

```bash
make forensics-drill

# optional cleanup
make forensics-drill-down

# compact rehearsal (drill + automatic cleanup)
make forensics-rehearsal
```

Quick health checks:

```bash
curl -fsS http://localhost:3000/api/health
curl -fsS http://localhost:9090/-/healthy
curl -fsS http://localhost:9102/metrics | head
```

Control-plane mTLS verification (expected behavior):

```bash
# This should fail without a client certificate.
curl -kfsS https://localhost:8080/p2p/info || echo "expected: mTLS client certificate required"
```

The orchestrator control plane enforces client-certificate authentication. A plain curl without client cert should be rejected.

Windows troubleshooting for launcher secrets:

If Docker reports mount errors (`not a directory`) or token creation/permission failures, reset runtime secret paths and retry:

```bash
rm -rf runtime-secrets/mohawk_api_token runtime-secrets/mohawk_tpm_ca_cert.pem runtime-secrets/mohawk_tpm_ca_key.pem
docker compose down
./scripts/launch_full_stack_3_nodes.sh --no-build
```

PowerShell equivalent:

```powershell
Remove-Item -Recurse -Force .\runtime-secrets\mohawk_api_token, .\runtime-secrets\mohawk_tpm_ca_cert.pem, .\runtime-secrets\mohawk_tpm_ca_key.pem
docker compose down
.\scripts\launch_full_stack_3_nodes.ps1 -NoBuild
```

Stop the stack:

```bash
./scripts/launch_full_stack_3_nodes.sh --down
```

PowerShell stop:

```powershell
./scripts/launch_full_stack_3_nodes.ps1 -Down
```

Windows GUI launcher:

`make testnet-gui-windows` is not a real Makefile target as of this
writing. `cmd/testnet-gui` (with a real `main_windows.go` build-tagged
entry point) does exist in this repo and is functionally real — it opens
a native Windows desktop window for the testnet stack, reuses
`scripts/launch_full_stack_3_nodes.ps1`/`.sh` and `genesis-launch.sh` for
start/stop, and exposes quick links to Grafana, Prometheus, and the
orchestrator control plane (all confirmed directly in
`cmd/testnet-gui/main.go`/`main_windows.go`) — but there is no verified
build or packaging script here that produces `dist/windows/testnet-gui.exe`
from it. Build it directly if you want to try it:

```bash
GOOS=windows GOARCH=amd64 go build -o dist/windows/testnet-gui.exe ./cmd/testnet-gui
```

Grafana dashboard shortlist:

* `Sovereign Mohawk | Start Here`
* `Sovereign Mohawk | Operations Overview`
* `Sovereign Mohawk | Operations Incidents`
* `Sovereign Mohawk | Security & PQC Compliance`
* `Sovereign Mohawk | Engineering Latency Drilldown`
* `Sovereign Mohawk | Engineering Node Agents`
* `Sovereign Mohawk | Executive Summary`
* `MOHAWK Live Overview`
* `TPM Metrics`

v2 dashboard implementation and metric map:

* `monitoring/grafana/README.md`

Quick-import dashboard pack for fast local/testnet setup:

* `grafana/node-health-overview.json`
* `grafana/byzantine-detection.json`
* `grafana/tokenomics-flow.json`
* `grafana/README.md`

Forensics and hardware validation quick metric links (Prometheus):

* Honest ratio (10m min): `http://localhost:9090/graph?g0.expr=min_over_time(mohawk_consensus_honest_ratio%5B10m%5D)&g0.tab=0`
* Gradient failure ratio (5m): `http://localhost:9090/graph?g0.expr=(sum(rate(mohawk_accelerator_ops_total%7Boperation%3D%22gradient_submit%22%2Cresult%3D%22failure%22%7D%5B5m%5D))%2Fclamp_min(sum(rate(mohawk_accelerator_ops_total%7Boperation%3D%22gradient_submit%22%7D%5B5m%5D))%2C1e-9))&g0.tab=0`
* Proof verification p95 (10m): `http://localhost:9090/graph?g0.expr=histogram_quantile(0.95%2Csum(rate(mohawk_proof_verification_latency_ms_bucket%5B10m%5D))%20by%20(le))&g0.tab=0`
* TPM verification failures (10m increase): `http://localhost:9090/graph?g0.expr=increase(mohawk_tpm_verifications_total%7Bresult%3D%22failure%22%7D%5B10m%5D)&g0.tab=0`

### Weekly Readiness Digest Notifications (Optional)

The weekly digest workflow can post readiness/chaos summaries to Slack, Teams, and/or Discord.

Required repository secrets:

* `SLACK_WEBHOOK_URL`
* `TEAMS_WEBHOOK_URL`
* `DISCORD_WEBHOOK_URL`

Configure in GitHub:

1. Open **Settings → Secrets and variables → Actions**
2. Add one or more webhook secrets above
3. Run `Weekly Readiness Digest` manually (or wait for schedule) to verify delivery

Notes:

* If no webhook secret is set, notification step is skipped automatically.
* Slack/Teams receive payloads with `{"text": "..."}`; Discord receives payloads with `{"content": "..."}`.
* Discord messages are split into multiple posts to fit webhook content limits.
* Digest is always published to workflow summary and uploaded as an artifact.

### Utility Coin Runtime Controls

```bash
# Default utility coin ledger (MHC)
export MOHAWK_LEDGER_STATE_PATH="/var/lib/mohawk/mhc_state.json"
export MOHAWK_LEDGER_AUDIT_PATH="/var/lib/mohawk/mhc_audit.jsonl"
export MOHAWK_UTILITY_MINTER="protocol"

# Optional per-asset overrides remain available for utility coin deployments
export MOHAWK_LEDGER_STATE_PATH_MHC="/var/lib/mohawk/mhc_state.json"
export MOHAWK_LEDGER_AUDIT_PATH_MHC="/var/lib/mohawk/mhc_audit.jsonl"
```

Utility coin controls enforce:

* Persistent ledger state and append-only audit chaining when paths are configured.
* API token authorization for mint/transfer/burn operations when enabled.
* Role-based access control through the utility role policy variables.
* Refund-to-sender executes if destination release fails.

---

## 🧪 Testing & Compliance

This repository maintains strict adherence to the MOHAWK runtime specifications.

### Lint

Run all repository lint checks locally:

```bash
make lint
```

`make lint` runs `go fmt ./...` and `go vet ./...`.

### Go Runtime Tests

```bash
make test
make verify
go test ./...
```

Large-scale integration suite (500-1k swarm + Byzantine edge cases + backend profile checks):

```bash
go test ./test -run 'TestSwarmIntegration500To1000Nodes|TestByzantineEdgeCasesOver55PercentMalicious|TestHardwareAgnosticBackendProfiles'
```

### Python SDK Tests

`test-python-sdk`, `demo-python-sdk`, and `python-all` are not real Makefile
targets as of this writing. The real invocation, matching what CI's
`build-test.yml` actually runs:

```bash
cd sdk/python
python3 -m pip install -e .[dev]
pytest -q --junitxml=../../test-results/python-sdk-junit.xml
```

### Production Readiness Check

`make production-readiness` is not a real Makefile target as of this
writing — there is no single command in this repo that runs lint + tests +
audit + strict auth/role smoke together. The closest real, individually verified pieces: `make verify`
(tests + audit), `make lint` / `make black` (Python lint/format checks),
and the go-live gate validators below.

### Formal Go-Live Gate

Run the formal production go-live gate validator (readiness + chaos + host tuning + mandatory in-repo self-attestations):

```bash
make go-live-gate
```

Run explicit modes:

```bash
make go-live-gate-strict
make go-live-gate-advisory
```

Gate report artifact:

* `results/go-live/go-live-gate-report.json`

The report now includes `host_preflight_mode`, `warnings`, and enforcement state (`host_network_tuning_enforced`) so strict vs advisory execution is machine-auditable.

### Release Checklist (Operator Quick Run)

Use this compact sequence before release/tag cut:

1. Run strict formal gate on a production-tuned host:
    * `make go-live-gate-strict`
2. Run full golden path execution and evidence generation:
    * `make golden-path-e2e`
3. Run monitoring smoke checks (local equivalent of CI gate):
    * `docker compose up -d --build orchestrator alertmanager prometheus tpm-metrics pyapi-metrics-exporter grafana`
    * `curl -fsS http://localhost:9090/-/healthy`
    * `curl -fsS -u admin:admin 'http://localhost:3000/api/search?type=dash-db' | jq '.'`
4. Regenerate benchmark sign-off index:
    * `make release-performance-evidence`

Required evidence bundle:

* `results/go-live/go-live-gate-report.json`
* `results/go-live/strict-host-evidence.md`
* `results/go-live/golden-path-report.json`
* `results/go-live/golden-path-report.md`
* `results/metrics/release_performance_evidence.md`

Attestation inputs (must be `"status": "self_attested"` with `"independent_review": false` before go-live):

* `results/go-live/attestations/security_audit.json`
* `results/go-live/attestations/penetration_test.json`
* `results/go-live/attestations/threat_model_refresh.json`
* `results/go-live/attestations/dependency_sla_baseline.json`
* `results/go-live/attestations/backup_restore_drill.json`
* `results/go-live/attestations/soak_scale_rehearsal.json`
* `results/go-live/attestations/incident_escalation_drill.json`
* `results/go-live/attestations/runbook_published.json`

### One-Click Research Readiness + PQC Contract Check

Run the full one-click pipeline (PQC config defaults, capability + contract policy gate, build/tests, strict auth, readiness gate, chaos drill, digest):

```bash
make mainnet-one-click
```

The one-click run now includes a host kernel UDP/socket preflight. If it fails, apply:

```bash
sudo sysctl -w net.core.rmem_max=8388608
sudo sysctl -w net.core.rmem_default=262144
sudo sysctl -w net.core.wmem_max=8388608
sudo sysctl -w net.core.wmem_default=262144
```

Persist these in `/etc/sysctl.conf` or `/etc/sysctl.d/*.conf`, then run `sudo sysctl --system`.

Host preflight mode defaults to strict in this release:

* Default (production): `MOHAWK_HOST_PREFLIGHT_MODE=strict`
* Dev-container override: `MOHAWK_HOST_PREFLIGHT_MODE=advisory make mainnet-one-click`

Artifacts are generated at:

* `results/readiness/readiness-report.json`
* `chaos-reports/tpm-metrics-summary.json`
* `results/readiness/readiness-digest.md`
* `results/go-live/go-live-gate-report.json`
* `results/go-live/golden-path-report.json`
* `results/go-live/golden-path-report.md`
* `results/go-live/attestations/`
* `PUBLIC_ARTIFACTS.md` (public, searchable artifact index)

---

## 📈 Benchmark Snapshot

The SDK aggregate and gradient-compression microbenchmark figures formerly tabulated here had no committed measurement artifact in this repository and are retracted, consistent with `docs/ACADEMIC_PAPER.md` §13.5 and `EVIDENCE_INDEX.md` entry L1. No latency figure is asserted here. The benchmark tests still exist and can be run locally (requires the `pytest-benchmark` plugin and a built Python shared library):

```bash
cd sdk/python
python -m pytest tests/test_benchmarks.py --benchmark-only -q
```

### FedAvg Aggregation Benchmark Matrix (Go Runtime)

Latest runtime microbenchmark matrix for `AggregateParallel` includes:

* Workloads: `32x2048`, `128x4096`, `256x8192`, `512x8192`
* Worker configs: `workers1`, `workers2`, `workers4`, `workers8`, `workersAuto`

Run locally:

```bash
TOOLROOT=/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64 \
GOROOT=$TOOLROOT PATH=$TOOLROOT/bin:$PATH GOTOOLCHAIN=local \
go test ./test -run '^$' -bench BenchmarkAggregateParallel -benchmem -benchtime=200ms
```

Generate a base-vs-current comparison report:

```bash
TOOLROOT=/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64 \
BASE_REF=origin/main BENCH_TIME=200ms BENCH_COUNT=10 \
BENCH_CPU=2 \
USE_BENCHSTAT=always BENCHSTAT_ALPHA=0.01 \
REPORT_PATH=results/metrics/fedavg_benchmark_compare.md \
./scripts/benchmark_fedavg_compare.sh
```

This enforces `benchstat` output and uses a stricter significance threshold (`alpha=0.01`).

Comparison artifact:

* `results/metrics/fedavg_benchmark_compare.md`

FedAvg scaling controls and validation artifacts:

* Semi-async, hierarchical, and weighted-trim aggregation controls are available through the aggregation API and test harness.
* `python3 scripts/validate_fedavg_scale_gates.py` validates throughput floors and pre/post counter deltas for the current runtime report (`make fedavg-scale-gate` is not a real Makefile target as of this writing — this is the real script it should have named).
* `captured_artifacts/fedavg_10k_node_runtime_evaluation_2026-04-13.md` captures the 10k-node runtime smoke evaluation and improvement notes.

CI baseline pinning behavior:

* On `main` pushes, workflow `FedAvg Benchmark Compare` captures and caches a benchmark baseline (`fedavg-main-*`) and uploads `fedavg-baseline-main`.
* On PRs, the same workflow restores the cached main baseline and diffs against PR benchmark output using `benchstat`.

### Scaled Swarm Runtime Benchmarks (500-1500 Node Profiles, Router-On)

Run the swarm runtime matrix workflow (safe and edge Byzantine profiles) and publish CI artifacts:

```bash
gh workflow run swarm-runtime-matrix.yml -f node_counts='500,1000,1500' -f safe_ratio='0.44' -f edge_ratio='0.56'
```

Published CI artifacts include:

* `test-results/swarm-runtime/scaled_swarm_benchmark_report.md`
* `test-results/swarm-runtime/scaled_swarm_benchmark_report.json`
* `test-results/swarm-runtime/router_smoke.txt`
* `test-results/swarm-runtime/router_metrics_snapshot.prom`
* per-profile JSONL traces in `test-results/swarm-runtime/*_{safe,edge}.jsonl`
* `results/metrics/fedavg_scale_gate_validation.md` and `results/metrics/fedavg_scale_gate_validation.json` are produced locally by the FedAvg scale gate validator.

### CPU vs GPU vs NPU Side-by-Side Benchmark

`make benchmark-gpu` is not a real Makefile target as of this writing, and
no equivalent script was found in this repo. Treat this section's
downstream artifact claims as unverified until a real generation path is
added.

Artifacts:

* `results/metrics/accelerator_backend_compare.md`
* `results/metrics/accelerator_backend_compare.json`

Live observability companion dashboard:

* `monitoring/grafana/dashboards/v2/v2-20-eng-latency-drilldown.json`

### Bridge Compression Benchmark (JSON vs Zero-Copy)

Run the bridge compression microbenchmark and generate a comparison report:

```bash
BENCH_TIME=200ms REPORT_PATH=results/metrics/bridge_compression_benchmark_compare.md \
BENCH_COUNT=5 BENCH_CPU=2 BENCHSTAT_ALPHA=0.01 \
./scripts/benchmark_bridge_compression_compare.sh
```

This report is a JSON-vs-zero-copy format comparison on the same commit, not a base-ref regression diff.

Artifacts:

* `results/metrics/bridge_compression_benchmark_compare.md`
* `results/metrics/bridge_compression_benchmark_raw.txt`

CI baseline pinning behavior:

* On `main` pushes, workflow `Bridge Compression Benchmark` stores the raw benchmark output as cache (`bridge-main-*`) and uploads `bridge-baseline-main`.
* On PRs, the same workflow restores the cached main baseline and generates regression evidence in `bridge-compression-regression-report` (`results/metrics/bridge_compression_regression_compare.md`).

### Release Performance Evidence Index

Build a release-grade performance evidence index from benchmark artifacts:

```bash
make release-performance-evidence
```

Artifact:

* `results/metrics/release_performance_evidence.md`

---

## 🛡️ Verification & Monitoring

The system leverages a proof-driven monitoring strategy and production CI gates.

### GitHub Actions

Every push runs the CI gates listed below. "Verified" here means **the checks
ran and passed** — build, tests, lints, benchmark regression gates, and the
required Lean build + placeholder scan. It does **not** mean the formal
*claims* about the system are machine-checked end to end: per-claim status is
in the [traceability matrix](proofs/FORMAL_TRACEABILITY_MATRIX.md), and many
claims are model-level or empirically cross-checked only.

* **Build and Test:** Go build/test, Wasm module build, capability validation, and Docker stack config. The PR build/test workflow keeps benchmark-heavy Python SDK suites in the dedicated performance gate.
* **Integrity Guard - Linter:** `golangci-lint`, `black --check`, and targeted `flake8` validation.
* **Local Toolchain Consistency:** `source scripts/ensure_go_toolchain.sh` before local Go lint/test commands to confirm `go` and `compile` resolve to the same toolchain root (every real Go-related Makefile target already sources this internally).
* **Performance Gate:** Benchmark regression checks for proof verification, aggregation, and gradient compression.
* **Swarm Runtime Matrix:** 500/1000/1500-node safe+edge Byzantine runtime profiles with router-on preflight evidence and published artifacts.
* **FedAvg Benchmark Compare:** Go runtime FedAvg benchmark matrix diff against base branch with markdown artifact upload.
* **FedAvg Scale Gate:** Validates FedAvg throughput floors, runtime-report coverage, and counter deltas for async/semi-async tuning runs.
* **Bridge Compression Benchmark:** JSON-vs-zero-copy bridge compression benchmark report with artifact upload.
* **Monitoring Smoke Gate:** Compose-based Prometheus/Grafana health and dashboard registration checks.
* **Release Performance Evidence:** Aggregates benchmark artifacts into a release sign-off index.
* **Release Assets and Images:** Builds release bundles with SBOMs, benchmark reports, downloadable OCI archives, and GHCR-published tagged images.
* **Byzantine Forensics Weekly:** Runs Mini-Mohawk sandbox, extracts rejected-gradient forensics report, computes baseline deltas, and publishes artifacts.
* **Byzantine Forensics Daily Short-Run:** Lightweight daily window with stricter alert threshold for faster anomaly detection.
* **Forensics Automation Smoke:** Pull-request guard for forensics scripts/workflows and Make target command resolution.

Quick green-board verification command:

```bash
gh run list --limit 20 --json workflowName,conclusion,status \
| jq -r '.[] | "\(.workflowName): \(.status)/\(.conclusion // "in_progress")"'
```

Optional issue-routing variables for forensics threshold breaches:

* `BYZANTINE_FORENSICS_ISSUE_LABELS` (comma-separated labels, default: `security,operations,automated-alert`)
* `BYZANTINE_FORENSICS_ISSUE_ASSIGNEES` (comma-separated GitHub usernames)
* `BYZANTINE_FORENSICS_AUTO_CLOSE_HEALTHY_RUNS` (integer streak target, default: `3`)

Behavior notes:

* Breach issues are deduplicated per profile (`daily-short` vs `weekly`) and updated via comments.
* The workflow auto-applies a profile label (`byzantine-forensics-daily-short` or `byzantine-forensics-weekly`) on breach.
* Open breach issues are auto-closed after the configured count of consecutive healthy runs for the same profile.
* **Proof-Driven Design Verification:** Capability and proof audit via `scripts/audit_proofs.sh`.
* **Capability Sync Check:** Runtime capability manifest validation.

### Branch Protection Baseline

Recommended protected-branch policy for `main` requires the release and safety gates listed above.

Admin automation helper (requires repo-admin token permissions):

```bash
bash scripts/apply_branch_protection.sh
```

### Observability Stack

* [monitoring/prometheus/prometheus.yml](monitoring/prometheus/prometheus.yml)
* [monitoring/alertmanager/alertmanager.yml](monitoring/alertmanager/alertmanager.yml)
* [monitoring/grafana/dashboards/](monitoring/grafana/dashboards/)
* [grafana/](grafana/)
* [monitoring/grafana/README.md](monitoring/grafana/README.md)
* [cmd/tpm-metrics/main.go](cmd/tpm-metrics/main.go)

### Release and CI Artifacts

Stable release tags now attach a downloadable artifact bundle with:

* GHCR-published tagged images (`orchestrator`, `node-agent`, `fl-aggregator`, `api-dashboard`)
* OCI image archives and image digest files
* Source + image SBOMs (SPDX JSON)
* Runtime benchmark reports
* `sovereign-map-testnet.tar.gz`
* npm package tarballs when package manifests are present

CI workflow runs now upload:

* `test-results/` output bundle
* Swarm integration suite outputs
* Benchmark markdown/json artifacts
* Downloadable CI OCI image archives

---

## 📦 Repository Structure

```text
Sovereign-Mohawk-Proto/
├── cmd/                    # Main application entry points
│   ├── orchestrator/      # Control plane + mTLS endpoint
│   ├── node-agent/        # Edge node runtime + libp2p transport
│   └── tpm-metrics/       # Prometheus exporter
├── internal/               # Core Go implementation
│   ├── accelerator/       # Device detection + quantization
│   ├── bridge/            # Route policy engine and typed proofs
│   ├── hva/               # Hierarchical planning logic
│   ├── hybrid/            # Hybrid SNARK/STARK verification
│   ├── ipfs/              # Checkpoint backend
│   ├── network/           # libp2p transport and gradient protocol
│   ├── pyapi/             # Python SDK C-shared library exports
│   ├── token/             # Utility coin ledger
│   ├── tpm/               # TPM attestation + mTLS
│   └── wasmhost/          # WebAssembly runtime
├── monitoring/            # Prometheus and Grafana assets
├── sdk/
│   └── python/
│       ├── mohawk/        # Python package
│       ├── examples/      # Usage examples
│       └── tests/         # Unit tests and benchmarks
├── proofs/                # Formal verification documents
├── scripts/               # Build, audit, and smoke-test scripts
├── wasm-modules/          # fl_task, flower_task, pytorch_task
└── README.md
```

---

## 🎯 What's New in This Release

### Platform Upgrade (v2.2.0)

✨ **New Features:**

* Python SDK v2 with accelerator, bridge, gradient, hybrid-proof, and utility-ledger APIs.
* libp2p gradient transport between node-agents and orchestrator.
* Route-policy bridge verification with default manifest fallback.
* TPM-backed mTLS control plane and strict auth smoke validation.
* Prometheus/Grafana observability stack and genesis testnet bootstrap.

🔧 **Technical Details:**

* Exported Go bridge now includes proof batching, hybrid verification, bridge transfer, device info, gradient compression, and utility-ledger operations.
* Python package version: `2.2.0`.
* Strict CI gates: build/test, linter, performance gate, capability sync, proof audit, and pages deploy.
* The SDK aggregate/compression mean latencies formerly quoted here had no committed measurement artifact and are retracted (see `EVIDENCE_INDEX.md` entry L1). (The 10.55 ms verify figure was a `time.sleep` mock and is retracted; measured zk verification is 1.703 ms — `results/zk/weight-proof-latest.json`.)

📚 **Documentation:**

* [sdk/python/README.md](sdk/python/README.md)
* [sdk/python/mohawk/client.py](sdk/python/mohawk/client.py)
* [sdk/python/examples/](sdk/python/examples/)
* [monitoring/prometheus/prometheus.yml](monitoring/prometheus/prometheus.yml)
* [monitoring/grafana/dashboards/](monitoring/grafana/dashboards/)

See [CHANGELOG.md](CHANGELOG.md) for full release history.

---

## 🗺️ Roadmap

See [ROADMAP.md](ROADMAP.md) for detailed feature timeline and development priorities.

### Current Phase: v1.0.0 GA Closure (Q2 2026)

**Program Stage:** Go-Live *Artifacts* Complete — the go-live evidence bundle
exists and the Lean development is axiom-free and sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations — eight pre-existing plus three new negative controls added by the Ed25519/Float boundary work (all negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)). This is not a
statement that the system's security claims are machine-checked end to end;
see [Formal Verification Status](#formal-verification-status) and the
[traceability matrix](proofs/FORMAL_TRACEABILITY_MATRIX.md) for per-claim
status.

**Next Up:**

* Release-owner approval and v1.0.0 GA tag cut
* Publish TPM sign-off bundle archive as GA release asset
* Post-GA operational cadence and ecosystem expansion milestones

---

## 📖 Documentation

* [WHITE_PAPER.md](docs/WHITE_PAPER.md) - Protocol design and architecture
* [ACADEMIC_PAPER.md](docs/ACADEMIC_PAPER.md) - Theorem statements and derivations
* [proofs/LeanFormalization/](proofs/LeanFormalization/) - Lean machine-checked formalization modules
* [proofs/FORMAL_TRACEABILITY_MATRIX.md](proofs/FORMAL_TRACEABILITY_MATRIX.md) - Claim-to-proof-to-test traceability
* [sdk/python/README.md](sdk/python/README.md) - Python SDK guide
* [CONTRIBUTING.md](CONTRIBUTING.md) - Development guidelines
* [sdk/python/mohawk/client.py](sdk/python/mohawk/client.py) - Python client API reference
* [OPERATIONS_RUNBOOK.md](docs/OPERATIONS_RUNBOOK.md) - Production operations runbook
* [HARDWARE_COMPATIBILITY.md](docs/HARDWARE_COMPATIBILITY.md) - TPM/HSM compatibility matrix and proof-validation latency criteria
* [EDGE_LITE_RESOURCE_PROFILE.md](docs/EDGE_LITE_RESOURCE_PROFILE.md) - Lite node resource floors and profiling guidance
* [COMPLIANCE_MAPPING.md](docs/COMPLIANCE_MAPPING.md) - HIPAA/GDPR control mapping for healthcare deployments
* [CERTIK_AUDIT_SUMMARY.md](docs/CERTIK_AUDIT_SUMMARY.md) - CertiK audit handoff package; final external findings and remediation sign-off are pending, not a completed audit
* [DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md](docs/archive/root-cleanup-2026-07/DEPLOYMENT_GUIDE_GENESIS_TO_PRODUCTION.md) - Genesis-to-production rollout guide
* [RELEASE_CHECKLIST_v1.0.0_RC.md](docs/archive/root-cleanup-2026-07/RELEASE_CHECKLIST_v1.0.0_RC.md) - v1.0.0 release candidate sign-off checklist
* [proofs/HUMAN_READABLE_PROOFS.md](proofs/HUMAN_READABLE_PROOFS.md) - Operator-focused proof interpretation workflow
* [proofs/pyapi_bridge_auth_denial.md](proofs/pyapi_bridge_auth_denial.md) - Formal proof sketch for bridge auth denial semantics
* [proofs/THINKER_CLAUSES_CAPABILITIES.md](proofs/THINKER_CLAUSES_CAPABILITIES.md) - Thinker Clause edge-case configuration guidance
* [results/go-live/go-live-gate-report.json](results/go-live/go-live-gate-report.json) - Formal go-live gate status report
* [results/go-live/strict-host-evidence.md](results/go-live/strict-host-evidence.md) - Strict production-host gate evidence and tuning checklist
* [results/go-live/go-live-gate-report.json](results/go-live/go-live-gate-report.json) - Strict-mode go-live gate report after host tuning
* [results/go-live/golden-path-report.md](results/go-live/golden-path-report.md) - End-to-end golden path execution summary
* [captured_artifacts/ga_release_readiness_2026-04-17.md](captured_artifacts/ga_release_readiness_2026-04-17.md) - Consolidated GA readiness evidence report
* [captured_artifacts/release_package_manifest_checksums_2026-04-17.txt](captured_artifacts/release_package_manifest_checksums_2026-04-17.txt) - Release package checksum record
* [results/go-live/evidence/slo_sli_baseline_2026-03-28.md](results/go-live/evidence/slo_sli_baseline_2026-03-28.md) - Versioned SLO/SLI definitions for Phase 3 closure
* [results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md](results/go-live/evidence/failure_injection_latency_validation_2026-03-28.md) - Failure-injection latency validation report
* [results/go-live/evidence/distributed_systems_transport_evidence_2026-08-10.md](results/go-live/evidence/distributed_systems_transport_evidence_2026-08-10.md) - Single-host libp2p transport and partition-style reachability evidence
* [results/go-live/evidence/partition_probe_2026-08-10.json](results/go-live/evidence/partition_probe_2026-08-10.json) - Structured partition-style probe output
* [results/go-live/evidence/docker_transport_topology_2026-08-10.json](results/go-live/evidence/docker_transport_topology_2026-08-10.json) - Docker bridge topology transport probe output
* [results/go-live/evidence/transport_performance_metrics_2026-08-10.json](results/go-live/evidence/transport_performance_metrics_2026-08-10.json) - Single-host libp2p transport benchmark results
* [results/go-live/evidence/transport_benchmark_sweep_2026-08-10.json](results/go-live/evidence/transport_benchmark_sweep_2026-08-10.json) - Repeated local benchmark sweep for the same transport path
* [results/go-live/evidence/transport_impairment_probe_2026-08-10.json](results/go-live/evidence/transport_impairment_probe_2026-08-10.json) - Single-host dial failure probe snapshot
* [results/go-live/evidence/transport_delay_probe_2026-08-10.json](results/go-live/evidence/transport_delay_probe_2026-08-10.json) - Local transport delay-style probe output
* [results/go-live/evidence/transport_repeatability_2026-08-10.json](results/go-live/evidence/transport_repeatability_2026-08-10.json) - Five-run local repeatability sweep for the transport benchmark
* [results/go-live/evidence/transport_congestion_probe_2026-08-10.json](results/go-live/evidence/transport_congestion_probe_2026-08-10.json) - Three-pass local congestion-style probe output
* [results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-03-28.md](results/go-live/evidence/tpm_attestation_cross_platform_matrix_2026-03-28.md) - TPM production-closure cross-platform validation matrix
* [results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.md](results/go-live/evidence/tpm_attestation_closure_validation_2026-03-28.md) - TPM closure validator status report
* [results/go-live/evidence/tpm_attestation_local_sandbox_2026-03-29.md](results/go-live/evidence/tpm_attestation_local_sandbox_2026-03-29.md) - Local sandbox TPM/forensics validation snapshot for Mini-Mohawk profile
* [results/go-live/evidence/tpm_closure_summary_2026-03-28.md](results/go-live/evidence/tpm_closure_summary_2026-03-28.md) - TPM closure dashboard summary
* [results/go-live/evidence/forensics_rehearsal_validation_2026-03-29.md](results/go-live/evidence/forensics_rehearsal_validation_2026-03-29.md) - Day 2 forensics and recovery rehearsal validation record
* [results/go-live/evidence/release_candidate_evidence_checkpoint_2026-03-29.md](results/go-live/evidence/release_candidate_evidence_checkpoint_2026-03-29.md) - Consolidated release-candidate evidence checkpoint index
* [results/go-live/strict-host-evidence.md](results/go-live/strict-host-evidence.md) - Strict-host go-live baseline and environment hardening evidence
* [results/go-live/evidence/templates/windows_tpm_attestation_capture_guide.md](results/go-live/evidence/templates/windows_tpm_attestation_capture_guide.md) - Windows TPM evidence capture guide
* [results/go-live/evidence/templates/macos_tpm_attestation_capture_guide.md](results/go-live/evidence/templates/macos_tpm_attestation_capture_guide.md) - macOS TPM evidence capture guide
* [results/go-live/evidence/templates/hardware_validation_capture_template.md](results/go-live/evidence/templates/hardware_validation_capture_template.md) - Standardized hardware validation capture template
* [results/metrics/release_performance_evidence.md](results/metrics/release_performance_evidence.md) - Release benchmark evidence index

PQC migration and transport helper scripts:

* `python scripts/pqc_migration_payload_cli.py --help`
* `python scripts/validate_transport_kex_mode.py --help`
* `python scripts/render_human_readable_proof.py --help`
* `python scripts/validate_tpm_attestation_closure.py --help`
* `python scripts/generate_tpm_closure_summary.py --help`
* `python scripts/enforce_ga_tag_safety.py --tag v1.0.0`
* `bash scripts/quantum_kex_rotation_drill.sh --help`
* `bash scripts/extract_byzantine_forensics.sh --help`
* `bash scripts/launch_sandbox.sh --help`
* `make sandbox-up`
* `make sandbox-down`
* `make forensics-rehearsal`

---

## 🤝 Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for:

* Development setup
* Code style guidelines
* Testing requirements
* Pull request process

---

## 📜 License

This project is licensed under the **Apache License 2.0**. See the [LICENSE.md](LICENSE.md) file for details.

IP Notice: Portions of protocol technology are marked **Patent Pending** (U.S. provisional filing, March 2026). This notice is informational and does not modify Apache-2.0 terms.

For a consolidated legal summary, see [NOTICE.md](NOTICE.md).

---

## 🔗 Links

* **GitHub:** [Sovereign-Mohawk-Proto](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto)
* **Twitter/X:** [@RyanWill98382](https://twitter.com/RyanWill98382)
* **Bluesky:** [@sovereignmohawk.bsky.social](https://bsky.app/profile/sovereignmohawk.bsky.social)
* **Podcast:** [Deep Dive of rwilliamspbg-ops](https://open.spotify.com/show/5MrRgJoWqfOj3p68hIglo6) ([Spreaker](https://www.spreaker.com/show/7123568)) — deep dives into private infrastructure, plus *Security This Morning*, a daily briefing: headlines vs. what to actually do.
* **Issues:** [Report a Bug](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues)
* **Discussions:** [Community Forum](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/discussions)

---

## Addendum: Human Impact & Governance Sovereignty

1. The Paradox of the Sovereign Protocol
While the Sovereign Mohawk Protocol is designed to be "Sovereign"—meaning it operates via decentralized consensus rather than centralized human authority—this creates a risk of Technological Determinism.

A system that answers to no one can inadvertently become a "Master" rather than a tool. We explicitly recognize that mathematical verification does not equal moral justification. A protocol may be "correct" in its execution of code while being "wrong" in its impact on human free will.

1. The "Seventh Theorem": Resistance to Commercial Capture
Current BFT (Byzantine Fault Tolerance) models focus on "liars" (adversarial nodes). We propose a transition toward defending against "owners" (economic consolidation).

Transparency of the Genesis Block: To prevent the Genesis Block from becoming a "Digital Board of Directors," the selection criteria for the initial 1,000 nodes must be publicly auditable, diverse in geography, and inclusive of non-commercial stakeholders.

The Anti-Greed Protocol: We must implement decay functions on node influence to ensure that "Health and Wealth" promises do not lead to a "lock-in" effect where users trade long-term agency for short-term convenience.

1. Protecting the "Thinker" over the "Consensus"
Standard Federated Learning prunes outliers to achieve accuracy. However, in human systems, the "outlier" is often the innovator or the dissenter.

Dissensus Preservation: The protocol shall include "Thinker Clauses" that prevent the automatic suppression of minority data paths, ensuring that "Sovereignty" includes the right to deviate from the planetary norm.

Legibility of the Sovereign Map: The "Sovereign Map" must not remain a black box. We commit to developing "Human-Readable Proofs" where the logic of the network is accessible to the average person, not just the cryptographer.

1. Accountability in Scaleless Systems
As the system scales toward 100M+ nodes, traditional regulation becomes functionally impossible.

Algorithmic Recourse: Every automated decision within the protocol must have a defined path for human appeal, ensuring that "messy" free will remains the final fail-safe against "perfect" algorithmic errors.

Privacy as Agency: Privacy in this network is not a "shield for owners" but a sanctuary for the individual. It must be architected to protect the user from the network owners, not the owners from public scrutiny.

### Final Declaration

We build this protocol to serve humanity, not to replace its judgment. The messiness of human choice is the only metric that cannot be optimized, and it is the only metric that matters.

---
*Built for the future of Sovereign AI.*

## Prior Art & Novelty Statement

This project publicly discloses (since [earliest commit date, e.g., early 2026]) a novel combination of hierarchical federated learning with zk-SNARK verifiable aggregation, a concrete 5/9 Byzantine guard check, surrogate liveness models, and hierarchical routing-depth proxies. The repository includes Lean formalization artifacts and CI machine-check gates for the tracked theorem set; see [proofs/LeanFormalization/](proofs/LeanFormalization/) and [proofs/FORMAL_TRACEABILITY_MATRIX.md](proofs/FORMAL_TRACEABILITY_MATRIX.md). Public commits and X posts (@RyanWill98382) serve as timestamped evidence.
