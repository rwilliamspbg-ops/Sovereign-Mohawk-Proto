# Full retest — 2026-12-26

Host: Windows 11 (Host A), Go 1.27.5, Lean 4.30.0-rc2, Python 3.14.9 (Hermes-bundled).
Revision: `c8e6b3250` on branch `test/full-retest-2026-12-26` (content-identical to
`origin/main` `349e1794f`, the merge of PR #768).
Stack: `bash scripts/genesis-launch.sh --all-nodes` (compose project
`sovereign-mohawk-proto`), brought up fresh for this run.

This record covers the whole local battery behind issue
[#769](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/769), not
only `scripts/verify_gap_remediation.sh`. It supersedes the uncommitted
working-tree artifacts that were present at the start of the session (a capture
taken against a stopped stack — see "Discarded capture" below).

## 1. Retest harness

`bash scripts/verify_gap_remediation.sh`, exit 0:

| Stage | Result |
|---|---|
| build | PASS |
| go-test-core | PASS |
| adversarial-suite | PASS |
| pentest-smoke | PASS |
| index-data | PASS |
| benchmark-evidence | PASS |
| refinement-coverage | PASS |
| black | PASS |
| flake8 | PASS |

## 2. Extended battery (beyond the harness)

| Check | Command (abbreviated) | Result |
|---|---|---|
| Full Go build | `CGO_ENABLED=0 go build ./...` | exit 0 |
| Core Go tests | `CGO_ENABLED=0 go test ./internal ./internal/proofs ./internal/tpm ./internal/hbft ./cmd/orchestrator ./cmd/federated-router -count=1` | all ok — internal 194.8s, proofs 0.9s, tpm 24.1s, hbft 31.2s, orchestrator 1.4s, federated-router 2.9s |
| Full Go test suite | `CGO_ENABLED=0 go test ./... -count=1` | exit 0 — no failing package (the output was filtered to failures; every remaining line was `ok` or `no test files`) |
| Lean target | `lake build LeanFormalization Specification Refinement` | `Build completed successfully (8443 jobs)`; axioms `propext, Classical.choice, Quot.sound` only |
| Formal traceability | `bash scripts/ci/validate_formal_traceability.sh` | PASS — 53 Lean modules, 812 theorem symbols, 85 runtime test references |
| Claim/formal checkers (10) | `check_no_unsafe_placeholders`, `lint_formal_proof_claims`, `check_claim_counts`, `check_claim_transitions`, `check_claim_transition_log`, `check_claim_scope_citations`, `check_theorem_runtime_consistency`, `check_theorem_claims`, `check_status_trust`, `check_workflow_action_pins` | 10/10 PASS |
| Axiom probe | `check_native_decide_trust.py --json results/proofs/axiom_probe.json` | PASS — 664/783 cited symbols resolved (85%), 51 unresolved (probe does not open those namespaces), 0 un-allowlisted trust-carrying declarations |
| Claim boundary | `generate_formal_claim_boundary.py --check` | PASS |
| Other CI checkers (12) | `check_aggregation_vectors`, `check_axiom_free_wording`, `check_claim_boundary_enforcement`, `check_committee_oracle_staleness`, `check_committee_vectors`, `check_compile_coverage`, `check_correspondence_vectors`, `check_doc_provenance`, `check_dp_epsilon_claims`, `check_float_order_assumptions`, `check_float_order_vectors`, `check_markdown_links` | 12/12 PASS |
| Checker unit tests | `for f in tests/scripts/ci/test_*.py; do python3 "$f"; done` | 32/32 PASS (one initially failed on `ModuleNotFoundError: pytest`; pytest 9.2.0 installed, then 6 passed) |

Not run: `make` targets (`make` is absent on this host) and the cgo-gated
`internal/pyapi` package tests (no C toolchain). `golangci-lint` is absent, so the
CI `lint` job is the only Go linter.

## 3. Artifact deltas

### Adversarial suite — no verdict changes

All 14 JSON artifacts were regenerated. Programmatic comparison of every
`verdict` field against `HEAD`:

| Artifact | Rows | Verdict delta |
|---|---|---|
| aggregation_adversarial.json | 21 | none (17 `gap_low_bias_selected`, 1 colluding, 1 infiltration, 1 clear-outlier, 1 backdoor) |
| leakage_and_differential_adversarial.json | 88 | none |
| committee_differential_adversarial.json | 25 | none |
| zk_matrix_adversarial.json | 10 | none (fresh gnark proof hash per run, as expected) |
| identity_adversarial.json | 6 | none |
| zk_adversarial.json | 6 | none |
| liveness_committee_adversarial.json | 5 | none (including the `byzantine_orchestrator` TRUST GAP) |
| privacy_adversarial.json | 5 | none |
| zk_vkfree_envelope_adversarial.json | 4 | none |
| gradient_inversion_adversarial.json | 3 | none |
| privacy_round_guard_adversarial.json | 3 | none |
| zk_context_adversarial.json | 3 | none |
| sidechannel_timing_adversarial.json | 2 | none |
| coherent_bias_adversarial.json | 5 | none (detector still not wired into the orchestrator) |

Only `generated_at` timestamps, one proof hash, and the embedded log timestamps
differ. The suite reproduces the committed state exactly; it does not close any
`gap_*` row.

### Pentest smoke — 5 → 6 medium, one new finding

The committed report (taken with several containers down) recorded 5 medium.
This run has the full stack up and records **6 medium / 0 high / 0 critical /
0 low**, the difference being one previously invisible finding:

| ID | Target | Severity | Observed |
|---|---|---|---|
| PT-CON-federated-router | federated-router | medium | runs as root |
| PT-CON-ipfs | ipfs | medium | runs as root |
| PT-CON-pyapi-metrics-exporter | pyapi-metrics-exporter | medium | runs as root |
| PT-CON-tpm-metrics | tpm-metrics | medium | runs as root |
| PT-CON-grafana | grafana | medium | secret-shaped env var `GF_SECURITY_ADMIN_PASSWORD` |
| **PT-CON-ops-assistant** | **ops-assistant** | **medium (new)** | **runs as root; secret-shaped env var `GRAFANA_API_TOKEN`** |

Confirmed independently of the probe: `web/ops-assistant/Dockerfile`'s final stage
is `FROM node:20-alpine` with no `USER`, so `docker inspect ops-assistant
--format '{{.Config.User}}'` is empty; and the compose service passes
`GRAFANA_API_TOKEN=${GRAFANA_API_TOKEN}` in `environment:`, so a live Grafana
service-account token (`glsa_…`) is readable from `docker inspect`.

**Consequence:** a pentest number taken while part of the stack is down
under-reports. The 0/5/0 in the issue body was measured that way; the honest
figure for a fully-up stack at this revision is 0/6/0.

## 4. Findings

### F-1 (defect, pre-existing): the compose node agents cannot attest and crash-loop

`node-agent-1/2/3` restart every ~60s with exit 1:

```
attestation verification failed node=node-1 backend=software reason=verification_failed
err="certificate identity \"node-agent\" (also [node-agent]) does not match node ID \"node-1\""
Critical Failure: Local TPM verification failed
```

Cause: `docker-compose.yml` sets `NODE_ID=node-1|node-2|node-3` for the three
services but mounts the **same** `runtime-secrets/mohawk_tpm_client_cert.pem`
(CN `node-agent`) into all three as `MOHAWK_TPM_CERT_FILE`. The agent requires the
certificate identity to equal the node ID and fails closed. This is the
documented anti-pattern ("do not reuse one certificate for every replica").

The pieces of the fix already exist in the tree:

- `runtime-secrets-init` generates a per-replica pool
  (`node-agent-certs/mohawk_tpm_client_1..128_{cert,key}.pem`, CN `node-agent-N`,
  `MOHAWK_TPM_CLIENT_CERT_POOL_SIZE`, default 128) that the base compose file
  never uses.
- The orchestrator already mounts the shared identity/state directories
  (`runtime-secrets/node-agent-state` → `/var/lib/mohawk/node-agent-state`,
  `runtime-secrets/xmss-state` → `/var/lib/mohawk/xmss-state`); the node agents
  mount neither and set neither `MOHAWK_TPM_IDENTITY_STATE_DIR` nor
  `MOHAWK_TPM_XMSS_STATE_DIR` (their logs warn "xmss key metadata is in-memory
  only").

Fix design (one compose change, verified by the agents reaching an accepted
gradient): per service, set `NODE_ID=node-agent-N`, mount pool cert/key N as
`MOHAWK_TPM_CERT_FILE`/`MOHAWK_TPM_KEY_FILE`, and add the two state-dir env vars
plus the shared `node-agent-state`/`xmss-state` mounts.

Status: **open**. Not fixed in this PR (it is a runtime change with its own
verification, and this PR is the evidence record). Pre-existing at HEAD: these
containers were already `Exited (1)` before this session began.

Effect on this run: the pentest's container checks still see all services, but
the stack does not aggregate. Nothing in this record claims a working
end-to-end gradient round.

### F-2 (hygiene): orphan container

`genesis-launch.sh` warns: `Found orphan containers (sovereign-mohawk-proto-node-agent-1)`.
A container from an earlier compose revision is left behind; `docker compose up
--remove-orphans` clears it. Harmless to the probes, but it means `docker ps`
can show two generations of node agents.

### F-3 (environment): pytest was missing

`tests/scripts/ci/test_check_float_order_assumptions.py` is the only checker unit
test that imports `pytest`; it failed with `ModuleNotFoundError` until pytest 9.2.0
was installed. Environment gap, not a repo defect — recorded because the 2026-12-25
clean-build evidence installed pytest for the same reason.

### Discarded capture

The working tree at the start of the session held uncommitted modifications to
both evidence directories from a run against a **stopped** stack (every `PT-EP-*`
row `connection refused`, medium count 1, the four root-image findings absent
because those containers were not running). That capture was backed up outside
the repository and discarded; the artifacts committed here are the fresh,
fully-up-stack run. Lesson: a pentest number is only comparable across runs when
the stack state is recorded with it.

## 5. What this proves, and what it does not

Proves: at `c8e6b3250` the Go build and the six core packages pass; the Lean
formalization builds (8443 jobs, foundation-only axioms); the traceability
validation, 22 `scripts/ci` checkers and all 32 checker unit tests pass; the
adversarial suite reproduces 211 verdicts bit-for-bit; and the pentest finding
set for a fully-up stack is 0 critical / 0 high / 6 medium / 0 low.

Does not prove: hardware TPM attestation (every artifact is
`MOHAWK_ATTESTATION_BACKEND=software`, `hasHardwareTPMBuild()=false`); an external
pentest; the 100/300/500 Kind tiers; a clean-from-empty Lean build (this run
replayed a warm `proofs/.lake`); a working end-to-end aggregation round through the
compose stack (F-1); and any row in issue #769 that this record does not name.
`coherent_bias_adversarial.json` still carries no wired detector, and the
`byzantine_orchestrator` TRUST GAP is unchanged.
