# Gap remediation execution plan

Tracking issue: [#769](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/769).
Source revision: `test/adversarial-suite-2026-12-26` (PR #768). Companion doc:
`docs/ADVERSARIAL_GAP_REMEDIATION_PLAN.md` (root causes) and
`docs/PENTEST_SCOPE.md` (pentest scope).

This is the concrete, file-level plan: every row names the files to change, the
commands that reproduce the gap, the fix, the acceptance test, the evidence
path, and the PR group it lands in. Nothing here is executed yet unless the row
says DONE.

## Workstreams (PRs)

| PR | Scope | Rows |
|---|---|---|
| A `fix/security-hardening` | tractable hardening + pentest medium/low | AG-02, AG-03, AG-04, AG-06, AG-07, PT-IPFS-01, PT-PORTS-01, PT-ROOT-01, PT-GRAFANA-01, PT-HDR-01, PT-ALERT-01, PT-RL-01 |
| B `feat/robust-aggregation` | model change + live evidence | AG-01, AG-08, AG-10 |
| C `feat/aggregate-binding` | model change | AG-05 |
| D `test/adversarial-probes-2` | additive probes | AG-13, AG-14, AG-16 |
| E `build/scale-and-lean` | build/scale unblock | AG-09, AG-15 |
| F `external/hardware-pentest` | external/hardware | AG-11, AG-12 |

---

## PR A — security hardening

### AG-02 Proof freshness / replay
- **Gap**: `internal/proofs/verifier.go` `VerifyHashCommitment` and the gnark path in `internal/zkweight_seeded_circuit.go` accept an identical `(root, data, salt)`/proof twice.
- **Change**: add a `ProofContext{Round, Tier, Commitment, Nonce}` argument; fold `Round/Tier/Commitment/Nonce` into the statement digest and keep a bounded per-context seen-nonce set (or require a strictly increasing per-round nonce). Callers: `cmd/orchestrator/server.go` (proof handling), `internal/pyapi/api.go` (cgo, CI-only).
- **Repro**: `go test ./internal/proofs -run Adversarial -count=1 -v` → `cross_round_replay` currently `gap_stateless_replay_accepted`.
- **Acceptance**: the same proof under a different round/tier/commitment is rejected; the exact same context is rejected after first use; `zk_adversarial.json` verdict becomes `pass_replay_rejected`.
- **Evidence**: `results/go-live/evidence/adversarial-2026-12-26/zk_adversarial.json`.

### AG-03 VK-free legacy/embedded-VK rejection
- **Change**: define envelope `magic="SWMP-SEEDED-V1"` with no VK field in `internal/zkweight_seeded_setup_export.go`; reject unknown magic or any blob carrying a VK in the parser used by `internal/zkweight_seeded_circuit.go`.
- **Acceptance**: a crafted legacy blob with an embedded VK is rejected with a clear error; valid VK-free envelopes still verify. Add the case to `internal/zkweight_adversarial_matrix_test.go`.

### AG-04 RDP accountant API
- **Change**: `internal/rdp_accountant.go` — validate `alpha>1`, `0<delta<1`, `sensitivity>0` in `NewRDPAccountant`; add `RecordRound(roster, steps)` that calls `CanRecordRDP` and updates the ledger atomically; label derived epsilon `zCDP-derived`. Consumers: `internal/dpmechanism/`, `internal/privacy/orchestrator.go`.
- **Repro**: `go test ./internal ./internal/privacy ./internal/dpbatch ./internal/dpmechanism -count=1`.
- **Acceptance**: double-spend through the public API is impossible; invalid parameters fail closed at construction; `privacy_adversarial.json` gap list shrinks.

### AG-06 Identity-bearing metric/log labels
- **Change**: add `docs/OBSERVABILITY_IDENTITY_LABELS.md` allowlisting the intentional labels (`node,task,endpoint,policy,scope,scenario,tier,verifier`) with a scope note each; add `scripts/ci/check_metric_identity_labels.py` + `tests/scripts/ci/test_check_metric_identity_labels.py` that fails on an unlisted identity label; wire it into the `check` job.
- **Acceptance**: leakage artifact reports 0 unlisted identity labels; the gate goes red on a fixture with a new label.

### AG-07 Relabel strictness as documented behaviour
- **Change**: in `internal/leakage_and_differential_adversarial_test.go`, set the non-finite/overflow/dimension/empty rejections to `verdict="documented_strictness"` and add a note; the report classifier already treats `gap` separately.
- **Acceptance**: the artifact distinguishes `documented_strictness` from `gap`.

### PT-IPFS-01 (high) IPFS API unauthenticated
- **Change**: `docker-compose.yml` `ipfs` service — drop `ports: "5001:5001"` (or bind `127.0.0.1:5001:5001`) and set `IPFS_API` to the internal interface only; if remote access is required, enable `API.HTTPHeaders.Authorization` with a docker secret.
- **Repro**: `python3 scripts/security_pentest_smoke.py` → `PT-INF-ipfs` high.
- **Acceptance**: an off-host `POST /api/v0/id` is refused; the internal compose network still resolves `ipfs:5001`.

### PT-PORTS-01 (medium) host-published sensitive ports — DONE (verified)
- **Change**: `docker-compose.yml` — orchestrator keeps `8080` as the only 0.0.0.0 HTTP ingress; libp2p `4101` is TCP-only (UDP publish dropped; QUIC disabled) with a configurable host bind via `ORCH_P2P_BIND` (default 0.0.0.0 for the base/LAN profile so documented LAN multihost works; override to 127.0.0.1 in sandbox/single-host). `ops-assistant` 3001 -> `127.0.0.1:3001:3000`. `docker-compose.sandbox.yml` orchestrator ports replaced with loopback-only (`!override`: 127.0.0.1:8080 + 127.0.0.1:4101, no 0.0.0.0, no UDP). `docker-compose.phase3-staging.yml` aggregator/p2p/prometheus/grafana ports scoped to loopback + UDP 5001 dropped. `scripts/fix-ops-assistant.sh` 3001 -> loopback (consistency). Third-party prometheus/alertmanager/grafana/ipfs were already loopback-bound/internal (and non-root via image USER / uid 1000).
- **Verification**: `docker compose config` resolves base orchestrator = 8080 ingress + 4101 TCP (no UDP, ORCH_P2P_BIND default 0.0.0.0), ops-assistant = 127.0.0.1:3001, one-shots user 10001; sandbox orchestrator = loopback-only (no 0.0.0.0/UDP); `compose config -q` green for base/full/sandbox/phase3; `security_pentest_smoke.py` PT-CON-03/04 = pass, exit 0 (gate fails on PT-CON-03/04/critical).
- **Residual**: base/LAN profile intentionally publishes 4101 on 0.0.0.0 (orchestrator libp2p) for documented multi-host LAN — intended ingress, allowlisted in PT-CON-04; sandbox/single-host/phase3 are loopback-only. Full-stack live verification (stack up): full compose resolves sensitive services (alertmanager/router/grafana/ipfs/prometheus/pyapi/tpm) to 127.0.0.1 and orchestrator 8080/4101 as the only ingress; security_pentest_smoke.py exit 0 with PT-CON-03/04 pass (endpoint probes info/inconclusive, not fail). No residual for the loopback scoping itself.

### PT-ROOT-01 (medium) containers run as root — DONE (verified; third-party via image USER)
- **Change**: build-based services already ran as uid 10001 via their Dockerfiles (node-agent/orchestrator/router from prior PT-ROOT-01). This extends non-root to the remaining owned one-shots: `cmd/accelerator-detect/Dockerfile` runtime stage -> non-root (uid 10001, no root runtime apk) and NEW `cmd/runtime-secrets-init/Dockerfile` -> non-root uid 10001 with openssl preinstalled at build (no runtime `apk add`/root); `docker-compose.yml` sets `user: "10001:10001"` on both one-shot services and builds `runtime-secrets-init` from the new image (was `alpine:3.21` + runtime root `apk add openssl`); the init `chmod 400` private keys / `644` certs+tokens after writing (was 0644 keys — world-readable); `scripts/ensure_runtime_secrets.sh` normalizes ownership/perms (guarded chown -R 10001 + chmod 0400 keys / 0644 certs+tokens / 0750 dir, tolerates no-sudo/Windows UID mapping with a warning).
- **Verification**: accelerator-detect builds (new Dockerfile) and runs as 10001 rc=0 with correct output; runtime-secrets-init builds (User=10001 + openssl) and, run as 10001 on a disposable copy with the orchestrator leaf + api token deleted, regenerates them rc=0 with the private key at 0400 (was 0644) and token 0644; `compose config -q` green; smoke PT-CON-03 (owned one-shots non-root) = pass, exit 0 (gate fails on PT-CON-03/04/critical).
- **Residual**: third-party images (prometheus/alertmanager/grafana) run non-root via their own image USER (not pinned to uid 10001) and ipfs is uid 1000:1000 — all non-root, so the root residual is clear; not force-set to 10001 to avoid breaking their volume ownership. Full-stack live verification (stack up): all 9 containers non-root via docker inspect (orchestrator/shard/node-agent/pyapi/tpm/router=10001, alertmanager/prometheus=nobody/65534, grafana=472, ipfs=1000:1000); security_pentest_smoke.py exit 0 with PT-CON-03/04 pass (endpoint probes PT-EP-*/PT-RL-01 report info/inconclusive, not fail). No service runs as root in the current config.

### PT-GRAFANA-01 (medium) Grafana admin password in env
- **Change**: `docker-compose.yml` grafana — replace `GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_ADMIN_PASSWORD}` with a docker secret mounted at `/run/secrets/grafana_admin_password` and `GF_SECURITY_ADMIN_PASSWORD__FILE=/run/secrets/grafana_admin_password`.
- **Acceptance**: the password no longer appears in `docker inspect` env; Grafana login still works.

### PT-HDR-01 (low) security headers
- **Change**: add a `securityHeaders` middleware in `cmd/federated-router/main.go` and `cmd/orchestrator/main.go` (wrap the `mux`) setting `Strict-Transport-Security`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`.
- **Acceptance**: pentest `PT-HDR-*` pass.

### PT-RL-01 (low) pre-auth rate limit
- **Change**: add a per-IP token-bucket middleware to the orchestrator HTTP server in `cmd/orchestrator/main.go` (before auth), returning 429 with `Retry-After`.
- **Acceptance**: a burst of 20 unauthenticated requests returns at least one 429; `PT-RL-01` becomes a pass (it is currently inconclusive because mTLS refuses unauthenticated requests).

---

## PR B — robust aggregation (AG-01) + live evidence

### AG-01 Coherent-bias aggregation
- **Gap**: 19 rows select low-bias/colluding/near-cluster updates at rate 1.0.
- **Change**: default the orchestrator Stage-B reduction to a robust one on the coherent-bias path — `internal/post_krum.go` (`PostKrumMedian` / `PostKrumTrim`) and `internal/robust_agg.go` (`TrimmedMean`); add a coherent-bias detector (per-coordinate MAD) in `cmd/orchestrator/gradient_filter.go` that selects robust reduction when dispersion is low; keep Multi-Krum math and `n_used` unchanged when the guard is off.
- **Config**: `MOHAWK_LIVE_POST_KRUM_AGG=median`, `MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION=0.1`, `MOHAWK_LIVE_ROBUST_BIAS_MAX=0.05`.
- **Repro (unit)**: `go test ./internal -run 'Adversarial' -count=1 -v` → low-bias rows currently rate 1.0.
- **Acceptance**: unit low-bias/colluding/near-cluster selection rate 0 with the guard on; clear-outlier/backdoor still 0; no honest false quarantine.

### AG-08 Live two-host adaptive suite (unblocks AG-01 evidence)
- **Change**: build the orchestrator image with the LAN certs: `docker build -f cmd/orchestrator/Dockerfile -t mohawk/orchestrator:main-certs .` plus a certs layer (or a compose override mounting `/home/ryan/multihost/certs`). Desk-mini already has `mohawk/node-agent:adaptive` and the certs.
- **Command**: `POST_KRUM_AGG=median bash results/go-live/evidence/evidence-gap-suite-2026-12-25/run-config.sh adaptive-lowbias-m6 2 6 6,7 10 adaptive 0.01`.
- **Acceptance**: 10/10 complete batches with nodes 6–7 filtered every round, or the residual is recorded.

### AG-10 Two-way netem partition
- **Change**: extend `benchmarks/zk_netem_orchestrator.py` with an ingress ifb redirect on the operator host (or a two-host toxiproxy pair) so both directions are shaped; grade a symmetric partition.
- **Acceptance**: symmetric partition applied and cleared; fail-closed behaviour observable, not only timeouts.

---

## PR C — aggregate output binding (AG-05)

- **Gap**: a malicious orchestrator can drop/forge the aggregate; no client-side output check.
- **Change**: new `internal/aggregate_binding.go` with `InputDigest(sorted commitments)`, `OutputDigest(aggregate)`, `SignBinding`, `VerifyBinding`; the orchestrator signs `(round, tier, inputDigest, outputDigest)` in `cmd/orchestrator/server.go`; the node-agent verifies before applying in `cmd/node-agent/main.go`.
- **Acceptance**: the `byzantine_orchestrator` case in `internal/hbft/liveness_committee_adversarial_test.go` flips from `TRUST GAP` to pass (forged output rejected); a dropped update changes the input digest and fails verification.

---

## PR D — additive probes

- **AG-13 Gradient inversion**: `internal/gradient_inversion_adversarial_test.go` — DLG-style reconstruction from the released aggregate with DP off/on; assert reconstruction error above threshold with DP on; document the DP-off gap.
- **AG-14 Timing side-channels**: `internal/sidechannel_timing_adversarial_test.go` — Welch t-test / KS over the zk prover, Multi-Krum selection, and attestation verify; assert no significant difference above the stated bound or document it.
- **AG-16 Go↔Lean committee differential fuzz**: extend `FuzzAdversarialMultiKrumDifferential` (in `internal/leakage_and_differential_adversarial_test.go`) to committee-election vectors from `internal/hbft`; run the corpus in CI.

---

## PR E — build / scale unblock

- **AG-09 Kind 100/300/500**: run on a host with `CAP_SYS_ADMIN` so `sysctl -w kernel.keys.maxkeys=1000000 kernel.keys.maxbytes=25000000` succeeds, or a multi-node kind cluster under separate users, or a runtime that does not need one session key per container. Then `REPLICAS_LIST=100,300,500 STEP=50 bash scripts/run_kind_scale_matrix.sh`.
- **AG-15 Clean Lean rebuild**: CI job `lean-clean-build` with a cached Mathlib (`lake exe cache get`) then `lake clean && lake build`; archive the log under `results/proofs/lean-clean-build-<date>/`.

---

## PR F — external / hardware

- **AG-11 Hardware TPM**: run the `internal/tpm` identity suite with `MOHAWK_ATTESTATION_BACKEND=hardware` on a TPM 2.0 host; label the artifact hardware.
- **AG-12 External pentest**: hand off `docs/PENTEST_SCOPE.md`, the compose stack, and the internal findings; require a signed report and a remediation plan.

---

## Verification matrix (run after each PR)

| Command | Expected |
|---|---|
| `bash scripts/run_adversarial_suite.sh` | all four packages PASS; report regenerated |
| `python3 scripts/security_pentest_smoke.py` | only expected findings remain; high/medium counts drop |
| `python3 scripts/ci/check_benchmark_evidence.py` | host-clean, cross-checks OK |
| `python3 scripts/ci/check_index_data.py` | OK (update the Go test count when tests are added) |
| `uv tool run --from black==25.11.0 black --check --config sdk/python/pyproject.toml sdk/python scripts tests/scripts/ci` | clean |
| `go test ./internal ./internal/proofs ./internal/tpm ./internal/hbft -count=1` | green |

## Definition of done

A row is DONE only with a current artifact or an explicit blocked/retired record;
a green aggregate summary is not a decision-level pass. Planned rows stay open.
Update issue #769 and this plan in the same commit as the landing change.
