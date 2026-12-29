# Contributing to Sovereign Mohawk Protocol (SMP)

[![Discord](https://img.shields.io/badge/Discord-Join%20Community-5865F2?logo=discord&logoColor=white)](https://discord.com/invite/raBz79CJ)

Thank you for your interest in the **Sovereign Mohawk Protocol**! We are building
a decentralized spatial operating system where data sovereignty is a right, not
a feature. By contributing, you are helping scale a coordinator-less,
privacy-preserving network to 10 million nodes.

---

## 🏆 The Audit Status & Points System

To incentivize high-integrity contributions, we use a merit-based **Audit Points** system. Earning points grants you "Audit Status" within the community and
determines eligibility for rewards within the
[Sovereign-Mohawk-Proto](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto)
ecosystem.

### Priority Tracks & Point Values

| Track | Role | Goal | Points |
| :--- | :--- | :--- | :--- |
| **🛡️ Audit & Verify** | Cryptographer | Verify Theorems 1-6 or audit zk-SNARK logic. | **100** |
| **🏗️ Hardware Port** | Edge Engineer | Port node-agent to NPUs (e.g., Jetson, Apple Silicon). | **50** |
| **🐍 SDK Expansion** | Python Dev | Build wrappers or [SDK Python examples](./sdk/python/examples). | **25** |
| **📝 Documentation** | Any | Fix typos, improve READMEs, or clarify technical specs. | **5** |

### External audit — 2026-12-28 (ZK refinement & claim boundary)

External review by **Junhao Chen** (@yisuanwang, SIGS Tsinghua) of the ZK circuit ↔ Go verifier refinement and the Claim Boundary v1 surface was completed 2026-12-28 (pinned `fc3d6189...`). Report: [results/audits/2026-12-28-zk-refinement-and-claim-boundary.md](results/audits/2026-12-28-zk-refinement-and-claim-boundary.md). Findings are tracked as issues: **F1** Groth16KnowledgeSound vacuity (blocking) [#792](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/792), **F2** model-to-circuit correspondence / 6-vs-7 public inputs [#793](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/793), **F3** claim-boundary surface drift (stale native_decide 8-vs-11, 51-row notes, missing AG-01/AG-05 default-off limits) [#794](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/794), **F4** CI reproducibility (`check_native_decide_trust.py` newline handling) [#795](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/795). All 13 local claim-hygiene/link gates pass on Python 3.11. Sign-off template: [#788](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/788); quick check: [#786](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/786).

---

## 🛠️ How to Contribute

### 1. Claim a "Master Auditor" Task

Browse our [GitHub Issues](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues)
for the `Master Auditor` or `priority` labels. We are currently seeking:

* **Theorem 5 / circuit-bound verification:** the fixed `genesisVK` identity is a retired placeholder and is **default-deny** — `VerifyProof` returns `ErrGenesisPlaceholderRejected` unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development hatch), and always rejects in production mode (`MOHAWK_PRODUCTION_MODE=1` or the `production` build tag). Statement-bound verification goes through `internal/zkweight_circuit.go` (weight proofs) and `internal/zksnark_circuit_verifier.go` (`DataCommitmentCircuit`). The scope gap that remains in [`proofs/cryptography.md`](./proofs/cryptography.md) is Lean-side — the circuit, its `groth16.Setup`, and MiMC collision resistance are not formalized — not a missing Go verifier. (There is no "Round 45" log dataset in this repo to test against -- a previous revision of this line referenced one that didn't trace to anything real.)
* **NPU Optimization:** FFI bindings for **85+ TOPS** hardware.

### 2. Use Professional Templates

Your PR must include a completed template to be eligible for points:

* [Cryptographic Audit Template](./proofs/audit_verification.md)
* [Hardware Porting Template](./proofs/hardware_port.md)

### 3. Submission & Linting

1. **Fork** the repository and create a feature branch (`git checkout -b feat/your-contribution`).
2. **Implement** your changes following the [SGP-001 Privacy Standard](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto#trust--verification).
3. **Python version**: the `scripts/` and `tests/scripts/` tooling needs **Python 3.10 or newer** (CI runs 3.12); the floor is declared in [docs/EXTERNAL_AUDIT_SCOPE.md §1](./docs/EXTERNAL_AUDIT_SCOPE.md) and enforced by `scripts/ci/check_workflow_action_pins.py`.
4. **Lint & Test**: Run `black` and `ruff` on any Python changes (`make lint`/`make black` cover `sdk/python/`; run them manually in other Python directories like `scripts/`) to ensure they pass the [CI/CD Workflow](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/actions).
5. **Submit PR**: use the [Cryptographic Audit template](./proofs/audit_verification.md) for audit-track PRs (open it as a GitHub issue via the "🛡️ Cryptographic Audit / Theorem Verification" template, which prefixes the title with `[AUDIT]` automatically) -- there is currently no CI workflow that reacts to a `[AUDIT]` tag in a PR title, so tagging alone doesn't trigger anything; the actual formal-proof verification runs automatically on every PR via `.github/workflows/verify-proofs.yml` / `verify-formal-proofs.yml`, or locally via `make verify-formal-proofs`. An outside review is logged in [`AUDITS.md`](./AUDITS.md) and signed with the [sign-off template](./docs/AUDIT_SIGNOFF_TEMPLATE.md); the maintainer records it under `results/audits/` and links it from the [claim boundary](./docs/CLAIM_BOUNDARY_V1.md).

### CI gates: what blocks a merge (required vs advisory)

`main` branch protection requires 15 checks (`build-and-test`, `go-test`,
`lint`, `markdown-link-check`, both CodeQL analyses, `full-validation-fast`,
`pin-check`, `artifact-sync-check`, `validate-sync`, `govulncheck`,
`trivy-fs`, `go-vulncheck`, `dependency-review`, and `required-gates`). All
are pinned to app 15368, `strict` is true, and `enforce_admins` is true
(verified 2026-12-22). Before 2026-12-22 the list was 14 checks and
`enforce_admins` was false, so admins could bypass required checks.

`required-gates` is a single required check because branch protection cannot
express path conditions. It runs on every PR and fails if a gate relevant to
the diff is missing, skipped, or not green:

| Change | Required via `required-gates` |
| --- | --- |
| Lean/theorem/claim-boundary (`proofs/**`, matrix/claims JSON, formal checkers) | `full-validation-fast`, `proof-regression-check`, `theorem-dependency-audit`; plus `ed25519-vector-gate` when Ed25519 paths change |
| Go runtime/library (`*.go`, `internal/**`, `cmd/**`, `go.mod`/`go.sum`) | `go-test-race` |
| Runtime/parser/wire (`internal/**`, `test/**`) | `go-test-race`, `fuzz` |
| Docs-only | `go-test-race` (always applicable) |

Rules:

- A red or **missing** formal/race/fuzz gate blocks merge. A missing gate is a
  failure, not a pass.
- Advisory green is not a proof, kill-rate, or coverage claim, and is not a
  substitute for a required gate. `mutation` and `Benchmark Evidence Check`
  are advisory; no mutation kill-rate threshold is enforced yet.
- `enforce_admins` is true, so admins are subject to the required checks;
  bypassing requires changing the protection/ruleset settings, which is
  audited. (Before 2026-12-22 admins could bypass; that gap is closed.)
- Negative proof: PR #724 (closed, branch deleted) added a data-race probe;
  `go-test` passed, `go-test-race` failed, `required-gates` failed, and merge
  was rejected with "15 of 15 required status checks are expected."
  Positive control: PR #725 is open/green with `required-gates` success.
- No gate is required while flaky. The rerun/flake log accumulates data and
  quarantines an area above 20% with at least 2 runs; a quarantined area gets
  a linked fix issue instead of becoming a required gate.

Full inventory for PRs #664–#716 and the complete per-change-type matrix
(pre-apply snapshot: the inventory classifies 14 checks as required; the
current contract is 15 with `required-gates`):
[docs/REQUIRED_GATES.md](docs/REQUIRED_GATES.md) and
[docs/ci/check-inventory-664-716.csv](docs/ci/check-inventory-664-716.csv).

### Local Run and Test Quickstart

Use these commands before opening a PR:

```bash
source scripts/ensure_go_toolchain.sh
make lint
make test
make local-validation-scripts
```

If you touched anything under `proofs/`, also run:

```bash
make verify-formal-proofs
```

This builds the Lean formalization and runs `scripts/ci/lint_formal_proof_claims.py`,
which catches vacuous theorems (declarations that conclude `True` without
proving anything about their namesake) and stale `proofs/theorem_claims.json`
metadata -- the same class of bug found in a past audit of this repo's
formal-proof claims.

**Verification defaults and escape hatches (2026-12-19).** Three behaviours
change what a green test run means:

* The retired content-free genesis verifier is **default-deny**:
  `VerifyProof` returns `ErrGenesisPlaceholderRejected` unless
  `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1` (development hatch, default off), and
  production mode (`MOHAWK_PRODUCTION_MODE=1` or the `production` build tag)
  always wins. Tests that exercise the placeholder must set the hatch
  explicitly; tests must not assume the old silent acceptance.
* Classical-only X25519 requires **both** the build tag
  `-tags mohawk_classical_kex` **and** `MOHAWK_ALLOW_CLASSICAL_KEX=1`;
  otherwise `ErrClassicalDowngradeDenied`. The default build is hybrid
  (`x25519-mlkem768-hybrid`), so a test that expects classical-only must set
  both.
* Attestation defaults to the `software` backend (`MOHAWK_ATTESTATION_BACKEND`;
  the default build has `hasHardwareTPMBuild()==false`). Durable replay state
  requires `MOHAWK_TPM_IDENTITY_STATE_DIR`; without it, software mode is
  in-memory and loses the replay watermark on restart (fail-closed on
  `RequireDurable`).

Use `make local-validation-scripts` to run:
- `scripts/validation_test.py`
- `scripts/comprehensive_local_tests.py`

These are local validation scripts and are intentionally not wired into CI workflows.

If you touched Python SDK code:

```bash
cd sdk/python
python -m pip install -e .[dev]
pytest -q
```

### Branch Naming Conventions

Use short, scoped branch names:

* `feat/<topic>` for new functionality
* `fix/<topic>` for bug fixes
* `perf/<topic>` for benchmark or latency work
* `docs/<topic>` for documentation only
* `ci/<topic>` for workflow and automation changes

### Go Toolchain Guard (Required)

This repository requires Go `1.27.5` from `go.mod`.

Before running `go`, `make lint`, `make verify`, or benchmark commands, source:

```bash
source scripts/ensure_go_toolchain.sh
```

Why:

* Prevents mixed `go`/`compile` toolchains.
* Enforces minimum required Go version.
* Automatically selects the cached repository-compatible toolchain path when available.

### 4. Optional Chat Notifications for Weekly Readiness Digest

Maintainers can wire the `Weekly Readiness Digest` workflow to Slack and/or Teams.

Configure repository secrets in **Settings → Secrets and variables → Actions**:

* `SLACK_WEBHOOK_URL`
* `TEAMS_WEBHOOK_URL`

If unset, the notification step is skipped and digest artifacts are still published.

### 5. Benchmark Workflow for Runtime Changes

If your PR changes aggregation, accelerator, or performance-critical paths, include benchmark evidence.

1. Run the Go FedAvg benchmark matrix locally:

```bash
TOOLROOT=/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64 \
GOROOT=$TOOLROOT PATH=$TOOLROOT/bin:$PATH GOTOOLCHAIN=local \
go test ./test -run '^$' -bench BenchmarkAggregateParallel -benchmem -benchtime=200ms
```

1. Generate base-vs-current benchmark comparison:

```bash
TOOLROOT=/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.27.5.linux-amd64 \
BASE_REF=origin/main BENCH_TIME=200ms BENCH_COUNT=10 \
USE_BENCHSTAT=always BENCHSTAT_ALPHA=0.01 \
REPORT_PATH=results/metrics/fedavg_benchmark_compare.md \
./scripts/benchmark_fedavg_compare.sh
```

1. Attach or reference benchmark evidence in your PR:

* Local report: `results/metrics/fedavg_benchmark_compare.md`
* CI artifact: `fedavg-benchmark-report` from workflow `FedAvg Benchmark Compare`

### 6. Run the Full 10-Node Stack Locally

Use this when validating swarm-scale behavior before opening a PR:

```bash
./scripts/genesis-launch.sh --all-nodes
docker compose -f docker-compose.full.yml up -d --scale node-agent=10
```

When scaling `node-agent`, set cert pool size to at least the replica count:

```bash
MOHAWK_TPM_CLIENT_CERT_POOL_SIZE=10 docker compose -f docker-compose.full.yml up -d --scale node-agent=10
```

The scaled profile is fail-fast: replicas exit if their per-replica cert/key is missing.

Common pitfalls and fixes:

* TPM secret material missing in Docker volume:
  * Run `docker compose run --rm runtime-secrets-init` before starting the stack.
* Port conflicts (`3000`, `8080`, `9090`, `9093`, `9102`, `9104`):
  * Run `docker compose down -v` and stop local processes already bound to those ports.
* Stale runtime secrets from previous runs:
  * Remove old files under `runtime-secrets/` and re-run `./scripts/genesis-launch.sh --all-nodes`.
* Low host UDP/socket buffers causing readiness warnings:
  * Run `scripts/validate_host_network_tuning.sh` and then apply via `sudo bash scripts/host_tuning.sh --persist`.
* Docker Desktop + TPM flow mismatch on non-Linux hosts:
  * Run `python scripts/strict_auth_smoke.py` (optionally `--lib-path`/`--token-file`) to validate the glibc path in a reproducible container.
* Windows checkout fails with `Filename too long`:
  * Enable long paths before cloning or checking out: `git config --system core.longpaths true`.
  * If the repository is still too deep for the host, clone it into a shorter path such as `C:\src\Sovereign-Mohawk-Proto`.

---

## 📜 Standards

* **Privacy First:** Never include raw data in logs. Use the [SGP-001](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto) scrubbers.
* **Complexity:** PRs must not increase the $O(d \log n)$ communication complexity verified in [PERFORMANCE.md](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/blob/main/PERFORMANCE.md).

---

## ⚖️ Licensing & IP Notice for Contributors

Contributor recognition and point awards are tracked in [CONTRIBUTORS.md](CONTRIBUTORS.md) and mirrored in [DASHBOARD.md](DASHBOARD.md).

* **Project License:** Contributions to this repository are accepted under the Apache License 2.0. See [LICENSE.md](LICENSE.md).
* **Patent Context:** The protocol includes components marked as **Patent Pending** (U.S. provisional filing, March 2026).
* **No Additional IP Grant by Docs:** This notice is informational and does not modify Apache-2.0 terms in [LICENSE.md](LICENSE.md).
* **Canonical Legal Summary:** See [NOTICE.md](NOTICE.md) for consolidated licensing, IP disclosure, and trademark guidance.
* **By submitting a PR:** You confirm you have rights to submit the contribution and that submission is under repository license terms.

---

## 🔗 Connect with the Architects

* **Bitcointalk:** [Six-Theorem Formal Verification Thread](https://bitcointalk.org/index.php?topic=5575025.0)
* **Reddit:** [r/SovereignMap Community](https://www.reddit.com/user/Famous_Aardvark_8595/)
