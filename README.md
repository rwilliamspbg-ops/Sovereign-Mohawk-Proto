<div align="center">

<img src="assets/img/SMP%20logo.png" alt="Sovereign Mohawk Proto logo" width="220">

# Sovereign Mohawk Proto

**A research prototype for Byzantine-aware federated learning: a Go runtime, a Python SDK, and Lean 4 models of the protocol.**

[![Build](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/build-test.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/build-test.yml)
[![Go Test](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml)
[![Go Coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Frwilliamspbg-ops%2FSovereign-Mohawk-Proto%2Fbadges%2Fgo_coverage_badge.json)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/go-test.yml)
[![Verify Proofs](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/verify-proofs.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/verify-proofs.yml)
[![CodeQL](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/codeql-analysis.yml/badge.svg)](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/workflows/codeql-analysis.yml)
![Go](https://img.shields.io/github/go-mod/go-version/rwilliamspbg-ops/Sovereign-Mohawk-Proto)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE.md)

[![Lean 4.30.0-rc2](https://img.shields.io/badge/Lean-4.30.0--rc2-blue.svg)](proofs/lean-toolchain)
[![100 LeanFormalization files](https://img.shields.io/badge/Lean-100%20LeanFormalization%20files-5b8ff9.svg)](proofs/LeanFormalization)
[![152 Lean files repo-wide](https://img.shields.io/badge/Lean-148%20Lean%20files%20repo-wide-5b8ff9.svg)](proofs)
[![62 traceability rows](https://img.shields.io/badge/Traceability-62%20rows-2da44e.svg)](proofs/FORMAL_TRACEABILITY_MATRIX.md)
[![Lean: sorry-free (11 native_decide)](https://img.shields.io/badge/Lean-sorry--free-11%20native--decide-2da44e.svg)](docs/CLAIM_BOUNDARY_V1.md#4-standing-assumptions-explicit-hypotheses-not-axioms)
[![34 GigaLean pending](https://img.shields.io/badge/GigaLean-34%20pending%20review-orange.svg)](https://gigalean.org)

[Quick start](#quick-start) · [Architecture](#architecture) · [Verification](#formal-verification) · [GigaLean](#gigalean-listing) · [Evidence](#evidence-and-artifacts) · [Docs](docs/INDEX.md)

</div>

> **Scope.** This is research software. It is not certified, independently audited, or production-hardened. Lean theorems are about stated models and hypotheses; Go ↔ Lean correspondence is empirical. [Claim Boundary v1](docs/CLAIM_BOUNDARY_V1.md) is the authoritative statement of what may be claimed. Badges report only the status of the named CI job.

## External Audit (2026-12-28) — findings tracked

External review by **Junhao Chen** (@yisuanwang, SIGS, Tsinghua University) of the ZK circuit ↔ Go verifier refinement and the Claim Boundary v1 surface was completed 2026-12-28, pinned to commit `fc3d6189641935080684adc96c125ce3ea6087a0`. Report: [results/audits/2026-12-28-zk-refinement-and-claim-boundary.md](results/audits/2026-12-28-zk-refinement-and-claim-boundary.md). Findings tracked as issues:

- **F1 (Blocking — Lean-side fix landed 2026-12-28)** — `Refinement.Groth16KnowledgeSound` was provably vacuous/uninhabited: the refinement's soundness theorem held only vacuously from `False`. The fix removes that theorem, machine-checks the refutation (`groth16KnowledgeSound_uninhabited`) and restates the refinement on the honest locus, where it is unconditional (see the disclosure under [Axioms and hypotheses](#33-axioms-and-hypotheses)); [#792](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/792)
- **F2 (Material — fixed 2026-12-29, [#798](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/798))** — `WeightRelation` omitted the fixed vector arity, the signed Q32.32 component range and the `TrainingSteps < 2^32` bound, and the `internal/zkweight_circuit.go` doc comments still said 6 public inputs. The relation now transcribes `Define` constraint-by-constraint, and `internal/zkweight_lean_correspondence_test.go` pins the Go half against the vectors Lean emits into `proofs/correspondence_vectors.json`; [#793](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/793)
- **F3 (Material — fixed 2026-12-29)** — the stale `native_decide` count (8 vs 11), the stale 51-row pointers and the float table's "no Go test yet" cells are corrected across the public surfaces (see [Claim Boundary v1.6](docs/CLAIM_BOUNDARY_V1.md)), the AG-01/AG-05 default-off limits are now stated below, and `check_claim_counts.py` / `check_claim_boundary_enforcement.py` gate both facts so they cannot drift again; [#794](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/794)
- **F4 (Low — fixed 2026-12-29, [#800](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/800))** — the thirteen `Path.write_text(..., newline=...)` call sites (a Python ≥3.10 keyword, which is what the reviewer's macOS `python3` 3.9.6 hit) now write bytes, and the supported interpreter floor is declared once in [docs/EXTERNAL_AUDIT_SCOPE.md §1](docs/EXTERNAL_AUDIT_SCOPE.md) and enforced by `check_workflow_action_pins.py`. The `Full Validation Scheduled Deep` red run at `fc3d6189` is fixed by routing `scripts/golden_path_e2e.sh`, `scripts/launch_sandbox.sh` and `scripts/quantum_kex_rotation_drill.sh` through `scripts/ensure_runtime_secrets.sh`: the stack start failed on the missing `runtime-secrets/grafana_admin_password` (PT-GRAFANA-01) and on the uid-10001 ownership of `runtime-secrets/` (PT-ROOT-01), which those scripts' pre-hardening inline copies did not provide. `check_runtime_secrets.py` gates both. Re-running the workflow also exposed a **second, independent cause** at the same target, which the audit's one-line finding had hidden behind the first: `scripts/golden_path_e2e.sh` ran three Go test selections as `docker exec tpm-metrics ... cd /workspace && /usr/local/go/bin/go test ...`, but PT-ROOT-01 rebuilt those services as alpine plus a static binary (uid 10001), so they have neither a Go toolchain nor `/workspace` and the exec could only fail with `sh: cd: can't cd to /workspace`. The three selections now run on the runner against `go.mod`'s toolchain, and the workflow is **green** on the fix branch — [run 52559447927](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/runs/52559447927), where the 2026-12-28 run failed; [#795](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/795)

### How each finding is verified

Every row is a command a reviewer can re-run on a clean checkout; nothing here rests on
prose. The fix PRs are listed so the diff can be read against the finding.

| Finding | Fix | Re-run | What must hold |
| --- | --- | --- | --- |
| **F1** (Blocking) | [#797](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/797) | `cd proofs && lake build LeanFormalization Specification Refinement` | Builds clean. `groth16KnowledgeSound_uninhabited : ¬ Groth16KnowledgeSound` is in `proofs/Refinement/ZKCircuit.lean`, and no theorem in the tree carries `Groth16KnowledgeSound` as a hypothesis (the vacuous `weight_impl_knowledge_sound` is gone). |
| **F2** (Material) | [#798](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/798) | `go test ./internal/ -run TestWeightCircuit` | Passes. The Lean-emitted `proofs/correspondence_vectors.json` is the shared probe set: corrupting it fails both this Go test and `python3 scripts/ci/check_correspondence_vectors.py`, and moving the Lean bound fails the Lean build. |
| **F3** (Material) | [#799](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/799) | `python3 scripts/ci/check_claim_counts.py` and `python3 scripts/ci/check_claim_boundary_enforcement.py` | Both pass. The `native-decide-declarations` markers equal the frozen boundary's inventory, and the boundary's float-table outcome/Go-test columns equal `proofs/float_order_boundary_vectors.json`. |
| **F4** (Low) | [#800](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/pull/800) | `python3 scripts/ci/check_runtime_secrets.py` and `make validate-formal-tooling-tests` | Both pass. Every `file: ./runtime-secrets/...` compose secret is created by `scripts/ensure_runtime_secrets.sh`, and every stack-starting script reachable from a `make` target the full-validation suite runs calls it. `Full Validation Scheduled Deep` is **green** on the fix branch ([run 52559447927](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions/runs/52559447927)); the stack starts, `runtime-secrets-init` exits 0, and the integration selections run on the runner. |

All 13 local claim-hygiene/link gates pass on Python 3.11, and the supported floor for the
`scripts/` tooling is **Python ≥3.10** (CI runs 3.12; declared in
[docs/EXTERNAL_AUDIT_SCOPE.md §1](docs/EXTERNAL_AUDIT_SCOPE.md) and enforced by
`scripts/ci/check_workflow_action_pins.py`). The completed review is recorded at [results/audits/2026-12-28-signoff-claim-boundary-quick-check.md](results/audits/2026-12-28-signoff-claim-boundary-quick-check.md) and logged in [AUDITS.md](AUDITS.md); further review is welcome via [docs/EXTERNAL_AUDIT_SCOPE.md](docs/EXTERNAL_AUDIT_SCOPE.md), signed with [docs/AUDIT_SIGNOFF_TEMPLATE.md](docs/AUDIT_SIGNOFF_TEMPLATE.md) ([#786](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/786), [#788](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/788)).

## At a glance

<div align="center">

**Byzantine-aware federated learning: a Go runtime, Python SDK, and Lean 4 models of the protocol — with a machine-checked negative result and a probabilistic repair.**

| | |
|---|---|
| **What it is** | Hierarchical FL research prototype: Multi-Krum aggregation, committee election, RDP accounting, Groth16/MiMC zk proofs, TPM attestation, and Lean 4 formal models |
| **Formal work** | 104 LeanFormalization files / 152 Lean files repo-wide; 62-row traceability matrix; sorry-free apart from 11 documented `native_decide` lemmas |
| **Testing** | Go unit/integration tests and coverage; CI build/test; Kind clusters up to 500 pods; CI swarm matrices 500–1,500 nodes; 1,000-node simulator |
| **Headline result** | Deterministic hierarchical Multi-Krum composition is **false**: every tier can keep an honest majority while 60% of leaves are Byzantine |
| **Performance** | 30.63 µs Multi-Krum aggregation; 373 ms round latency at 1,500 nodes; 1.8% CIFAR-10 accuracy gap (single-host/loopback, not WAN) |
| **GigaLean** | 34 proof snippets pending review (19 new at v4.30.0-rc2/Apache-2.0; 15 legacy at v4.16.0/MIT); 0 leaderboard entries for this repo |

</div>

### Testing and verification

| Layer | What runs | Result / limit |
|---|---|---|
| Lean 4 | `lake build`, placeholder/axiom scans, claim lint, traceability matrix | CI builds the libraries; static audit reports 0 `sorry` and 0 new axioms (foundation axioms excluded). Eleven `native_decide`/`Lean.ofReduceBool` exceptions are documented as negative controls or IEEE-754 testbed lemmas. |
| Go | `go test`, coverage, benchmarks, CI matrices | CI reports build/test/coverage; the coverage badge is generated from the Go test workflow. |
| Scale | Kind clusters up to 500 pods; CI swarm matrices 500–1,500 nodes; 1,000-node simulator | Single-host/loopback/simulation, not a multi-WAN deployment. The 10M-node figure is a model parameter. |
| Performance | Multi-Krum aggregation, round latency, CIFAR-10 Byzantine ablation | 30.63 µs aggregation, 373 ms at 1,500 nodes, 1.8% accuracy gap; point-in-time, single-host. |
| Cross-language | Pinned `#eval` vectors, replayed traces | Go ↔ Lean correspondence is empirical, not a machine-checked cross-language equality. |

## What is in the box

| Area | What it does |
|---|---|
| Aggregation | Multi-Krum filtering, FedAvg, streaming chunk reassembly, Regional → Continental → Global federation |
| Aggregation (optional) | Opt-in post-Krum trimmed mean/median on the selected set; default mean is unchanged (`docs/POST_KRUM_AGGREGATION.md`) |
| Committee election | RFC 9381 VRF with beacon verification, available as an optional federation path |
| Proofs | BN254 Groth16 bound to a weight-update statement; hybrid SNARK/STARK policy modes |
| Transport and identity | libp2p, mTLS, `x25519-mlkem768` hybrid key exchange, XMSS attestation metadata |
| Privacy accounting | Rényi DP accountant (accounting only, see [DP release boundary](docs/DP_RELEASE_BOUNDARY.md)) |
| Operations | Docker Compose, Helm, Prometheus, Alertmanager, Grafana |
| Formal models | Lean 4 development with a per-claim traceability matrix |

### Headline research result

Deterministic hierarchical composition of per-tier Multi-Krum guards is **false**. There is a machine-checked counterexample in which every tier keeps an honest majority while 60% of all leaves are Byzantine. A probabilistic repair is proved for idealized i.i.d. Bernoulli committee sampling; it is not a runtime guarantee. See the [negative result](docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md).

## Architecture

```mermaid
flowchart TB
    subgraph Clients["Edge"]
        SDK["Python SDK / Flower client"]
        NA["node-agent (WASM tasks)"]
    end
    subgraph Control["Control plane (mTLS)"]
        ORCH["orchestrator"]
        ROUTER["federated-router"]
    end
    subgraph Agg["Aggregation tiers"]
        REG["Regional: Multi-Krum"]
        CON["Continental"]
        GLO["Global"]
    end
    subgraph Trust["Verification"]
        ZK["Groth16 / hybrid verifier"]
        TPM["Attestation"]
        DP["RDP accountant"]
    end
    OBS["Prometheus · Alertmanager · Grafana"]

    SDK --> ORCH
    NA --> ORCH
    ORCH --> ROUTER
    ORCH --> REG --> CON --> GLO
    TPM -.-> ORCH
    ZK -.-> REG
    DP -.-> REG
    ORCH -.-> OBS
```

The diagram shows logical roles. Not every control is enabled on every path or deployment profile.

### Aggregation round

```mermaid
sequenceDiagram
    participant N as Node
    participant R as Regional aggregator
    participant P as Parent tier
    opt Committee election configured
        R->>R: Verify beacon and VRF proofs, select committee
    end
    N->>R: Update for round r
    R->>R: Check identity, freshness, finite values
    alt Check fails
        R-->>N: Reject (fail closed)
    else Accepted
        R->>R: Multi-Krum filter and aggregate
        R->>P: Forward tier aggregate
        P-->>N: Updated model
    end
```

## Quick start

**Requirements:** Go 1.27.5+, Python 3, a C toolchain, and Docker with Compose for the multi-node stacks.

### Python SDK with Flower

```bash
git clone https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto.git
cd Sovereign-Mohawk-Proto
make build-python-lib
cd sdk/python
pip install -e ".[flower]"
python examples/flower_integrated/quickstart_pytorch.py --ci
```

Install from source. The PyPI package named `mohawk` is an unrelated HTTP authentication library.

### Local stacks

```bash
# Sandbox: orchestrator, one shard, two node agents
make sandbox-up
make sandbox-down

# Three node agents plus monitoring
./scripts/genesis-launch.sh --all-nodes
docker compose ps
docker compose down

# Simulator: 1,000 virtual nodes on one machine
make simulate-fl-1k
```

Windows users can run `./scripts/launch_full_stack_3_nodes.ps1 -NoBuild`.

| Service | Endpoint |
|---|---|
| Grafana | `http://localhost:3000` |
| Prometheus | `http://localhost:9090` |
| TPM metrics | `http://localhost:9102/metrics` |
| Orchestrator (client certificate required) | `https://localhost:8080` |

## Formal verification

The Lean development is axiom-free and sorry-free apart from eleven `native_decide`/`Lean.ofReduceBool` declarations (negative controls or IEEE-754 testbed lemmas; see [Claim Boundary v1 §4](docs/CLAIM_BOUNDARY_V1.md)). The [traceability matrix](proofs/FORMAL_TRACEABILITY_MATRIX.md) tracks 62 rows. <!-- matrix-rows: 62 --> <!-- native-decide-declarations: 11 -->

```mermaid
flowchart LR
    C["Claim"] --> L["Lean module"]
    L --> CI["CI: build, placeholder scan, claim lint"]
    G["Go runtime"] -->|"pinned vectors, replayed traces"| E["Empirical correspondence"]
    L --> E
    CI --> M["Traceability matrix status"]
    E --> M
```

| Status | Meaning |
|---|---|
| `fully_formalized` | Machine-checked, conditional on the theorem's hypotheses |
| `surrogate_verified*` | A simplified model or quantity is proved |
| `model_verified`, `Phase 4 model`, `measure_theoretic_verified` | Proved about an abstract model |
| `empirically_verified`, `*_empirically_validated` | Lean and Go agree on exercised inputs |

### Standing assumptions

Four assumptions are carried as explicit hypotheses where used. <!-- standing-assumptions: 4 -->

- `FloatOrderLaws`: IEEE-754 total-order laws on non-NaN values.
- `Fact (Nat.Prime dlL)`: primality of the Ed25519 subgroup order.
- `SchnorrDLHard`: discrete-logarithm hardness.
- `Ed25519GroupLaws affineBase`: **refuted in unrestricted form** at the 256-bit implementation, so theorems carrying it are vacuous until migrated to canonical exponents. See [the boundary module](proofs/LeanFormalization/Ed25519GroupLawsBoundary.lean).
> **Disclosure (external audit 2026-12-28, F1 / [#792](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/792)):** The Lean `Refinement.Groth16KnowledgeSound` obligation is **refuted** for the model's implementation predicate, and the vacuity is now closed rather than merely disclosed. `weight_impl_accepts_without_relation` (`proofs/Refinement/ZKCircuit.lean`) exhibits a `(stmt, proof)` that `weightImplVerify` accepts with no `WeightRelation` witness, so the structure whose `extract` field is exactly that implication is uninhabited — machine-checked by `groth16KnowledgeSound_uninhabited : ¬ Groth16KnowledgeSound` — and `weight_impl_knowledge_sound`, which held only vacuously from `False`, is **removed**. The refinement's soundness direction is restated as `weight_impl_external_soundness_composition` (an external verifier's soundness and its honest-locus agreement with `weightImplVerify` as ordinary arguments, never an `axiom`), whose hypothesis bundle is itself witnessed satisfiable by `weight_impl_external_soundness_composition_consistent`. The locus restriction is exact, not a weakening: `weight_honest_statement_iff_relation` proves the honest locus is precisely the satisfiability locus of `WeightRelation`. Root cause: `weightImplVerify` models the *debinding* half of `internal.VerifyWeightProofAgainst`, not the Groth16 pairing check that enforces the relation's conjuncts (the runtime counterpart is `TestWeightProof_OverBoundRejected`, which rejects the over-bound statement the model accepts). Because `Groth16KnowledgeSound` is now carried by no theorem in this tree, it is no longer listed as a standing assumption; see [the audit report](results/audits/2026-12-28-zk-refinement-and-claim-boundary.md).

"Axiom-free" is therefore a statement about the proof tree, not about trust (`native_decide` also relies on the toolchain).

```bash
cd proofs && lake build && cd ..
make validate-formal
```

## GigaLean listing

The Lean development is submitted to the MIT CBA GigaLean directory as proof snippets. As of 2026-12-24, **34 snippets are pending review**: 15 legacy submissions plus 19 new entries. The 19 new entries fill the Theorem 5 gap and add prioritized supporting results:

| Contribution | Submitted snippets |
|---|---|
| Theorem 1 — BFT compositional counterexample | `Theorem1BFT` |
| Theorem 2 — RDP / privacy accounting | `Theorem2RDP` |
| Theorem 3 — communication depth | `Theorem3Communication` |
| Theorem 4 — Chernoff bounds, liveness, straggler resilience | `Theorem4ChernoffBounds`, `Theorem4Liveness`, `Theorem4StragglerResilience` |
| Theorem 6 — convergence, five variants | `Theorem6Convergence`, `Theorem6ConvergenceReals`, `Theorem6MeasureTheoreticConvergence`, `Theorem6StochasticBridge`, `Theorem6StochasticConvergence` |
| Theorem 7 — PQC migration continuity | `Theorem7PQCMigrationContinuity` |
| Theorem 8 — dual-signature non-hijack | `Theorem8DualSignatureNonHijack` |
| UF-CMA / Ed25519 | `TheoremUF_CMA_Ed25519`, `TheoremUF_CMA_Ed25519_example` |

### Theorem 5 and 19 new snippets

| # | Submission | File | Domain | GigaLean ID |
|---|---|---|---:|---|
| 1 | Theorem 5: Constant-Cost Verifier / MiMC / WeightUpdateCircuit Model | `Theorem5Cryptography.lean` | computer-science-verification | `sub-0d300024a668` |
| 2 | Schnorr UF-CMA with Signing Oracle (ROM) | `SchnorrUF_CMAWithOracle.lean` | computer-science-verification | `sub-654c903c2172` |
| 3 | Schnorr Identification UF-CMA (ROM) | `SchnorrUF_CMA.lean` | computer-science-verification | `sub-5956b1ab3954` |
| 4 | Schnorr Special-Soundness Reduction / HVZK | `SchnorrReduction.lean` | computer-science-verification | `sub-a7a6731318dd` |
| 5 | Ed25519 UF-CMA Capstone | `Ed25519UF_CMASecurity.lean` | computer-science-verification | `sub-7e31ba07e5e2` |
| 6 | Multi-Krum SGD Almost-Sure Convergence | `MultiKrumConvergence.lean` | optimization-numerical | `sub-fe9dea5eb78a` |
| 7 | Measure-Theoretic Rényi / Gaussian RDP | `RenyiDivergenceMeasure.lean` | probability-statistics | `sub-29f2b248ad5d` |
| 8 | UF-CMA Migration / Dual-Signature Continuity | `UFCMAMigrationSecurity.lean` | computer-science-verification | `sub-93d0afff417f` |
| 9 | Seeded WeightUpdateCircuit / Non-Resumability | `SeededWeightUpdate.lean` | hardware-circuits-zk | `sub-950e05583320` |
| 10 | Proved Schnorr Forking Lemma / Tightness | `SchnorrForking.lean` | computer-science-verification | `sub-9c8b05f54178` |
| 11 | MiMC over BN254 / Injectivity | `Theorem5MiMCFormalization.lean` | hardware-circuits-zk | `sub-e23974feca8c` |
| 12 | Multi-Krum without Exact Unbiasedness | `MultiKrumConvergenceBias.lean` | optimization-numerical | `sub-04371adcc5c3` |
| 13 | Multi-Krum Selection Safety | `KrumSelection.lean` | optimization-numerical | `sub-37427e006d74` |
| 14 | Rényi over Product Measures | `RenyiDivergenceCompose.lean` | probability-statistics | `sub-062ed53c55cb` |
| 15 | PQC Oracle Migration / Unwitnessed Acceptance | `PQCOracleMigration.lean` | computer-science-verification | `sub-e05ef36f2531` |
| 16 | Multi-Krum under Adversarial Clustering | `KrumSelectionAdversarial.lean` | optimization-numerical | `sub-710179c609ea` |
| 17 | Bounded-Query Programmable RO Fork Probability | `RenyiDivergenceBoundedRO.lean` | probability-statistics | `sub-f4225001e0d8` |
| 18 | Adaptive RO Queries / Prefix Hypothesis | `RenyiDivergenceAdaptiveRO.lean` | probability-statistics | `sub-f78fdc11a06b` |
| 19 | Diagonal Multivariate Gaussian Rényi | `RenyiDivergenceMultivariate.lean` | probability-statistics | `sub-1308188a0316` |

- **Metadata note:** the 15 legacy submissions use the API defaults (`leanprover/lean4:v4.16.0`, `MIT`, empty affiliation). The 19 new entries use `leanprover/lean4:v4.30.0-rc2`, `Apache-2.0`, and `Sovereign-Mohawk Core Team`, pinned to commit `8768061f64362c62ed16eb4eb305fa8a41d0dc9a`. GigaLean's intake API has no update endpoint, so the 15 legacy entries remain as submitted; the 19 new entries are the corrected metadata set.
- **Canonical source:** the full Apache-2.0 repository at `main` is the source for these snippets; a repository-level GigaLean entry is separate from the focused proof submissions.
- **Missing Lemma Leaderboard:** 0 entries for `rwilliamspbg-ops/Sovereign-Mohawk-Proto`. The leaderboard currently lists 197 `@[megatheorem]` and 178 `sorry` targets across 17 external repositories; none are owned by this project, so there is no local target to claim.
- **Audit scope:** GigaLean's per-snippet audit is a static syntax check for `sorry`, axioms, and imports. Kernel-level Lean verification is the repository's CI/build job; the two are complementary.

## Security model

- The proof verifier fails closed. The legacy genesis placeholder proof is default-deny and refused in production mode.
- Hybrid key exchange is the default build. A classical downgrade needs both a build tag and an environment opt-in.
- Attestation defaults to `software`. Hardware mode is opt-in and fails closed when unavailable.
- Trusted setup is single-party development setup, not a real ceremony.
- `epsilon=2.0` configures the RDP accountant. No production path is a DP release path.
- Local differential privacy at the edge is not implemented.
- **AG-01 coherent-bias guard: default OFF** (`MOHAWK_LIVE_COHERENT_BIAS_GUARD=false`). With it off the live batch path is plain Multi-Krum with the static post-Krum reduction, bit-identical to the baseline; with it on the orchestrator selects a robust reduction (median / trimmed mean) over the Multi-Krum-selected set when the honest cloud is coherent and fails closed on an invalid `MOHAWK_LIVE_ROBUST_BIAS_MAX` (default `10`). It is **not** a Byzantine bound: `results/go-live/evidence/evidence-gap-suite-2026-12-25/adaptive-lowbias-005-m6/run-summary.json` records an adaptive low-bias cohort selected and not filtered in 10/10 batches, and the later guard-on runs measured the same residual because a bias inside the honest spread is not separable by a post-Krum median. A pre-Krum coherent-exclusion guard is the remaining work.
- **AG-05 orchestrator aggregate output binding: default OFF** (`MOHAWK_AGGREGATE_OUTPUT_BINDING`). With it off the handler never computes an output digest, never signs, and leaves `GradientMessage.OutputBinding` nil, so a client cannot detect a dropped or substituted aggregate. Identity binding of the *inputs* to the aggregator is not aggregate integrity.

Details: [SECURITY.md](SECURITY.md) and [Claim Boundary v1](docs/CLAIM_BOUNDARY_V1.md).

## Evidence and artifacts

| Artifact | Location | Limit |
|---|---|---|
| Formal validation report | [results/proofs](results/proofs/formal_validation_report.json) | Model-level |
| Verification bundle | [archive](results/proofs/formal-verification-bundle.tar.gz) · [manifest](results/proofs/formal-verification-bundle/bundle_manifest.json) | Regenerate after proof changes |
| ZK cost: 1.703 ms verify, 55.5 ms prove | [weight-proof-latest.json](results/zk/weight-proof-latest.json) | One circuit, one machine |
| Federated/BFT benchmark suite | [report](benchmarks/artifacts/full_suite/report.json) · [summary](benchmarks/artifacts/full_suite/summary.csv) | Loopback, netem and simulation; not a multi-host deployment |
| CIFAR-10 Byzantine ablation | [harness](benchmarks/cifar10_byzantine/README.md) | Reduced scale, single host |
| 500-node scale test | [manifest](results/scale/500node_scale_test_manifest.json) | Single-host style, not WAN |
| Release performance index | [evidence](results/metrics/release_performance_evidence.md) | Point-in-time |

The "10M nodes" figure in the Lean theorems is a model parameter. No deployment of that size has been run.

```bash
python3 benchmarks/full_suite.py          # some areas need a second host and sudo tc
make release-performance-evidence
```

## Repository layout

```text
cmd/          binaries: orchestrator, node-agent, aggregator, router, benchmarks
internal/     Go core: federation, hbft, transport, tpm, zkprover, token
sdk/python/   Python SDK, examples, tests
proofs/       Lean 4 development and traceability matrix
benchmarks/   harnesses and recorded artifacts
monitoring/   Prometheus, Alertmanager, Grafana
helm/ deploy/ Kubernetes and cloud scaffolding
results/      generated evidence
```

## Development

```bash
make lint
make test
make verify
cd sdk/python && pip install -e ".[dev]" && pytest -q
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for the pull request process.

## Release status

### Platform Upgrade (v2.2.0)

Python SDK v2, libp2p gradient transport, route-policy bridge verification, mTLS control plane and the observability stack. Recent work on `main` adds VRF committee election, stricter fail-closed checks, further Ed25519 proof work and fault-injected consensus benchmarks. See [CHANGELOG.md](CHANGELOG.md), [ROADMAP.md](ROADMAP.md) and [releases](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/releases).

## External review wanted

Independent review of the proofs and the runtime security surface is welcome. Start with the [audit scope](docs/EXTERNAL_AUDIT_SCOPE.md), the [review log](AUDITS.md) and issues labelled [`audit-help-wanted`](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues?q=label%3Aaudit-help-wanted).

## Acknowledgements

[Eddie Adams](https://github.com/Eddie-Adams): April 2026 security hardening patch set.

## Further reading and community

[White paper](docs/WHITE_PAPER.md) · [Academic paper](docs/ACADEMIC_PAPER.md) · [Claim-hygiene method](docs/CLAIM_HYGIENE_METHOD.md) · [Operations runbook](docs/OPERATIONS_RUNBOOK.md) · [Compliance mapping](COMPLIANCE.md) (not a certification) · [Artifact governance](docs/ARTIFACT_GOVERNANCE.md) · [Discussions](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/discussions) · [X](https://twitter.com/RyanWill98382) · [Bluesky](https://bsky.app/profile/sovereignmohawk.bsky.social)

## License

[Apache 2.0](LICENSE.md). Portions of the protocol technology are marked **Patent Pending** (U.S. provisional filing, March 2026); this notice does not modify the license terms. See [NOTICE.md](NOTICE.md) and [NAMING.md](NAMING.md).

---

## Addendum: Human Impact & Governance Sovereignty

### 1. The Paradox of the Sovereign Protocol

While the Sovereign Mohawk Protocol is designed to be "Sovereign"—meaning it operates via decentralized consensus rather than centralized human authority—this creates a risk of Technological Determinism.

A system that answers to no one can inadvertently become a "Master" rather than a tool. We explicitly recognize that mathematical verification does not equal moral justification. A protocol may be "correct" in its execution of code while being "wrong" in its impact on human free will.

### 2. The "Seventh Theorem": Resistance to Commercial Capture

Current BFT (Byzantine Fault Tolerance) models focus on "liars" (adversarial nodes). We propose a transition toward defending against "owners" (economic consolidation).

**Transparency of the Genesis Block:** To prevent the Genesis Block from becoming a "Digital Board of Directors," the selection criteria for the initial 1,000 nodes must be publicly auditable, diverse in geography, and inclusive of non-commercial stakeholders.

**The Anti-Greed Protocol:** We must implement decay functions on node influence to ensure that "Health and Wealth" promises do not lead to a "lock-in" effect where users trade long-term agency for short-term convenience.

### 3. Protecting the "Thinker" over the "Consensus"

Standard Federated Learning prunes outliers to achieve accuracy. However, in human systems, the "outlier" is often the innovator or the dissenter.

**Dissensus Preservation:** The protocol shall include "Thinker Clauses" that prevent the automatic suppression of minority data paths, ensuring that "Sovereignty" includes the right to deviate from the planetary norm.

**Legibility of the Sovereign Map:** The "Sovereign Map" must not remain a black box. We commit to developing "Human-Readable Proofs" where the logic of the network is accessible to the average person, not just the cryptographer.

### 4. Accountability in Scaleless Systems

As the system scales toward 100M+ nodes, traditional regulation becomes functionally impossible.

**Algorithmic Recourse:** Every automated decision within the protocol must have a defined path for human appeal, ensuring that "messy" free will remains the final fail-safe against "perfect" algorithmic errors.

**Privacy as Agency:** Privacy in this network is not a "shield for owners" but a sanctuary for the individual. It must be architected to protect the user from the network owners, not the owners from public scrutiny.

### Final Declaration

We build this protocol to serve humanity, not to replace its judgment. The messiness of human choice is the only metric that cannot be optimized, and it is the only metric that matters.

---

*Built for the future of Sovereign AI.*

## Prior Art & Novelty Statement

This project publicly discloses (since [earliest commit date, e.g., early 2026]) a novel combination of hierarchical federated learning with zk-SNARK verifiable aggregation, a concrete 5/9 Byzantine guard check, surrogate liveness models, and hierarchical routing-depth proxies. The repository includes Lean formalization artifacts and CI machine-check gates for the tracked theorem set; see [proofs/LeanFormalization/](proofs/LeanFormalization/) and [proofs/FORMAL_TRACEABILITY_MATRIX.md](proofs/FORMAL_TRACEABILITY_MATRIX.md). Public commits and X posts (@RyanWill98382) serve as timestamped evidence.