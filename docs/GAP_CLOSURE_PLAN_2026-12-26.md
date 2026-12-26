# Gap closure plan — issue #769 (AG-01..AG-16, PT-*)

Tracking issue: [#769](https://github.com/rwilliamspbg-ops/Sovereign-Mohawk-Proto/issues/769).
Supersedes the *executed* parts of `docs/GAP_REMEDIATION_EXECUTION_PLAN.md`
(PR A–F workstreams) and the root-cause table in
`docs/ADVERSARIAL_GAP_REMEDIATION_PLAN.md`.

- **Revision reviewed:** `origin/main` = `349e1794f` (merge of PR #768,
  `test/adversarial-suite-2026-12-26`).
- **Open rows at that revision:** 9 of 23 — AG-01, AG-05, AG-08, AG-09, AG-11,
  AG-12, AG-15, PT-ROOT-01, PT-GRAFANA-01.
- **Definition of done (from the issue, unchanged):** a row is DONE only with a
  current artifact *or* an explicit blocked/retired record; a green aggregate
  summary is not a decision-level pass.

This plan does two things the previous plan did not: it re-verifies every open
row against the current tree (four of the nine "blocked" labels are wrong or
incomplete), and it states what #769 can actually close on.

---

## 1. Verified state of the nine open rows

Every claim below was checked against `349e1794f` in a working tree; the
evidence is the named file, command, or read-back.

### AG-01 — coherent-bias aggregation `[~]`

| | |
|---|---|
| Verified | `internal/coherent_bias.go` exists (`CoherentBias`, `SelectReduction`, `coherentBiasMaxRobustZ = 10.0`) and states in its own header: *"This file is additive: it wires into nothing."* |
| Verified | `git grep -n "SelectReduction"` → only `internal/coherent_bias.go` and `internal/coherent_bias_test.go`. No production caller. |
| Verified | The live Stage-B reduction is `cmd/orchestrator/gradient_filter.go:494-498` → `internal.ParsePostKrumAgg(postAgg)` + `internal.PostKrumAggregate(selected, agg, postTrim)`, configured by `MOHAWK_LIVE_POST_KRUM_AGG` (`mean\|median\|trim`) and `MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION`. |
| Verified | `results/go-live/evidence/adversarial-2026-12-26/aggregation_adversarial.json` — 21 rows, 17 still `gap_low_bias_selected`. `coherent_bias_adversarial.json` — 5 rows, detector not wired. |
| Verified | `docs/POST_KRUM_AGGREGATION.md` records the 2026-12-25 live A/B: `median` → `mean_max=0.151190`, `max_batch=0.537280`; `mean` → `mean_max=0.099094`; **the 0.01 gate is red in both**, and "the adaptive value sits near the honest median in this non-IID/initial-gradient batch, so median/trim cannot separate it." |
| Gap | (a) no wiring; (b) **no live low-bias pass exists for any Stage-B reduction tried so far** — so wiring alone is not a closure. |

**Consequence for planning:** AG-01 needs a *decision point*, not just a patch.
The detector (which gates on cloud coherence, not on the reduction name) is the
only candidate that differs from what was already measured. Either it closes the
live 0.01 gate, or the row closes as a measured accepted residual with the
numbers above. Both outcomes must be recorded; neither may be averaged into a
green scorecard.

### AG-05 — Byzantine orchestrator output binding `[ ]`

| | |
|---|---|
| Verified | `git grep -n "aggregate_binding\|VerifyBinding\|OutputDigest"` → no hits. Not started. |
| Verified | `internal/hbft/liveness_committee_adversarial_test.go` case `byzantine_orchestrator` verdict: *"TRUST GAP (expected): the aggregator can select/drop/forge; the only client-side check is per-input identity binding, which is not an output/content check; no aggregate-verification exists on the path."* The test asserts a **signed forged** vector is accepted by `reg.VerifyGradient`. |
| Verified | `cmd/node-agent` contains no aggregate consumption path (`grep -n "aggregate" cmd/node-agent/*.go` → empty), so the client-side check must be added where the agent consumes a round result, not only in the HBFT model. |

### AG-08 — live two-host adaptive suite `[ ]` — **mislabelled as blocked**

| | |
|---|---|
| Verified | `results/go-live/evidence/evidence-gap-suite-2026-12-25/run-config.sh` defaults `ORCH_IMAGE=mohawk/orchestrator:main-certs`; the orchestrator `docker run` block has **no `-v $CERTS:/certs` mount** (only the agent blocks mount it), so `/certs` must be baked into the image. |
| Verified | The build path exists and is reproducible: `scripts/build-orchestrator-image.sh` builds `cmd/orchestrator/Dockerfile` → `mohawk/orchestrator:main`, then, when `MOHAWK_ORCHESTRATOR_CERTS_DIR` is set, overlays `COPY certs/ /certs/` → `mohawk/orchestrator:main-certs`. |
| Verified | Cert material is present on both hosts. Host A: `runtime-secrets/{mohawk_tpm_ca_cert.pem,mohawk_tpm_orchestrator_cert.pem,mohawk_tpm_orchestrator_key.pem,mohawk_api_token}` (also `~/ciinfra/secretsA`). Host B (`deskmini`): `/home/ryan/multihost/certs` incl. `node-agent-certs/mohawk_tpm_client_0..15_*.pem`. |
| Verified | Host B has `mohawk/node-agent:{adaptive,main,local}`; **no orchestrator image on either host** → the image must be built from current `main`. |
| Verified | The suite itself has run: `postkrum-mean-005-m6-r2/r3`, `postkrum-median-005-m6-r2`, `adaptive-lowbias-m6`, `byz-wan-m6-bidir` all exist under the evidence dir. The harness is not the blocker. |
| Gap | the `main-certs` image has not been rebuilt from current `main`; no run of the *current* orchestrator. |

### AG-09 — Kind 100/300/500 `[ ]` — **partially unblockable, ceiling is CPU not keys**

| | |
|---|---|
| Verified | `scripts/run_kind_scale_matrix.sh` (`REPLICAS_LIST=100,300,500`, `STEP=50`) uses `deploy/kubernetes/scale-test/kind-config.yaml`: single control-plane, `podSubnet 10.244.0.0/16`, `max-pods: "2000"`, `node-cidr-mask-size: "20"`. |
| Verified | `results/go-live/evidence/kind-scale-2026-12-26/kind-scale-matrix/summary.csv` contains only `50,50`; `pods_100_failed.txt` shows CrashLoopBackOff/ContainerCreating at 100. |
| Verified | Host B: `kernel.keys.maxkeys = 200`, `kernel.keys.maxbytes = 20000`; `sudo -n true` → *"interactive authentication is required"* (no passwordless sudo). `kind`/`kubectl` exist at `~/bin` (not on the non-login `PATH`). |
| Verified | Host A: Docker Desktop VM `kernel.keys.maxkeys = 10000`, `maxbytes = 700000`, **and a privileged container can raise them** — `docker run --rm --privileged alpine:3.21 sysctl -w kernel.keys.maxkeys=1000000 kernel.keys.maxbytes=25000000` returned `after: 1000000 25000000`. `kind` is **not** installed on Host A (`kubectl` is, via Docker Desktop). |
| Verified | `results/go-live/evidence/kind-scale-matrix/scale-evidence-2026-08-16.md` records **500 ready replicas** on a codespace, with the 700-replica attempt failing on `FailedScheduling` (566 running / 134 pending, "insufficient CPU") — i.e. the observed ceiling past 500 is host CPU, not the keyring quota. |

**Closure has two candidate hosts and an honest ceiling to record:**
Host B is one root command away (`sudo sysctl -w kernel.keys.maxkeys=1000000
kernel.keys.maxbytes=25000000`; needs the user's password — do not attempt auth).
Host A needs `kind` installed plus the VM sysctl above, and its 16 cores make
300/500 a CPU-scheduling question. Acceptance must be "the tier reached, with the
same artifacts as the 50 run", and if 300/500 do not reach ready, the row closes
with the measured ceiling and the reason — not with the historical 500 label.

### AG-11 — hardware TPM `[ ]` — **mislabelled: the device exists, the code does not**

| | |
|---|---|
| Verified | Host B has TPM 2.0: `/sys/class/tpm/tpm0`, `/dev/tpm0`, `/dev/tpmrm0` (`crw-rw---- tss root`). The issue's "blocked (no device)" is wrong. |
| Verified | `internal/tpm/hardware_backend_linux_has_tpm.go` (`//go:build linux && has_tpm`) returns `false` unconditionally, with the comment: *"no TPM2 client, device open, or quote code exists in this tree. The tag is reserved for future integration and must not make hardware attestation selectable."* |
| Verified | `go.mod` has no TPM dependency. `internal/tpm/backend.go` fails closed with `ErrHardwareTPMUnavailable` when `MOHAWK_ATTESTATION_BACKEND=hardware` and `hasHardwareTPMBuild()=false`. |
| Verified | Every committed attestation artifact is software-backed: `ADVERSARIAL_REPORT.md` records `backend: software` / `hardware: blocked_absent`. |

**Reclassification:** AG-11 is **not a device gap, it is an unimplemented
backend**. It needs a TPM2 client implementation (new dependency — a supply-chain
change that the trivy/dependency gates will see), device open, quote/PCR
generation and verification, then a hardware run on Host B. It is the largest
single item in this plan and should be its own tracked issue rather than a row
that sits "blocked" indefinitely.

### AG-12 — external pentest `[ ]`

Genuinely third-party. `docs/PENTEST_SCOPE.md` exists and the internal smoke
(`scripts/security_pentest_smoke.py`) is the compensating control. Closes by
explicit deferred/retired record plus a handoff package, not by work in this repo.

### AG-15 — clean Lean rebuild `[ ]` — **an artifact exists, but it is stale**

| | |
|---|---|
| Verified | `results/go-live/evidence/evidence-gap-suite-2026-12-25/lean-clean-build-2026-12-25/clean-build-evidence-2026-12-25.md` + 8 logs: clean `lake build` exit 0, **8443 jobs, 9m 43.711s, 0 errors, 91 linter warnings**, at commit `f8d1a29ff74d890a3a55cabbf53ccb3bf31252c1`. |
| Verified | The evidence states its own scope honestly: `lake exe cache get` restores upstream **precompiled Mathlib oleans** (8297 files); "a from-source Mathlib build was not attempted". That is the CI-standard method, and it is labelled as such. |
| Verified | No CI job does this: `grep -rn "cache get\|lake clean" .github/workflows/` → no hits. |
| Gap | the artifact predates current `main` by a large commit distance, so it is historical, not current. Measured cost to refresh: `lake update` 17m 22s + `lake exe cache get` 4m 30s + clean `lake build` 9m 44s ≈ **32 minutes** in a detached worktree with its own `.lake`. |

### PT-ROOT-01 — containers run as root `[~]`

| | |
|---|---|
| Verified | Committed pentest (`results/go-live/evidence/pentest-2026-12-26/PENTEST_REPORT.md` at `349e1794f`): 0 critical / 0 high / **5 medium** / 0 low. The five: `PT-CON-federated-router`, `PT-CON-ipfs`, `PT-CON-pyapi-metrics-exporter`, `PT-CON-tpm-metrics` (all `runs as root`) and `PT-CON-grafana`. |
| Verified | The check is `scripts/security_pentest_smoke.py:545` — `if not cfg.get("User"): problems.append("runs as root")` over every container in `docker ps`. |
| Verified | `federated-router`, `tpm-metrics`, `pyapi-metrics-exporter` are **repo code** run as `command: ["go","run","./cmd/..."]` on `image: golang:1.26.6-alpine` with `.:/workspace` mounted — none has its own Dockerfile (`ls cmd/*/Dockerfile` → accelerator-detect, api-dashboard, fl-aggregator, node-agent, orchestrator only). So this is **in-repo work, not an upstream image limitation**: add non-root images (or a compose `user:` with a writable `GOCACHE`/`GOPATH`). |
| Verified | `ipfs` is `ipfs/kubo:v0.28.0` (upstream); it can run non-root via `user:` with correct ownership of its repo/datastore paths. |
| Verified | `node-agent` and `orchestrator` already run as uid 10001 (`RUN adduser -D -u 10001 app` … `USER 10001`). |

### PT-GRAFANA-01 — plaintext env password fallback `[~]`

| | |
|---|---|
| Verified | `docker-compose.yml:376-405` keeps `GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_ADMIN_PASSWORD:?...}` plus an entrypoint that `unset`s it when `/run/secrets/grafana_admin_password` is non-empty. |
| Verified | The secret file **already exists**: `runtime-secrets/grafana_admin_password`, 45 bytes, gitignored (`.gitignore:4 runtime-secrets/`), wired as a top-level compose secret (`docker-compose.yml:772`, `docker-compose.full.yml:159`) and mounted at `/run/secrets/grafana_admin_password`. So the file path is provisioned and the env fallback is now dead weight. |
| Verified | Ordering pitfall: with the `file:` form compose materializes the secret at `up` time, *before* `runtime-secrets-init` (which mounts `./runtime-secrets → /run/secrets`) runs. A fresh clone therefore needs the file created **pre-`up`** (e.g. `scripts/genesis-launch.sh` or the `.example` copy step in `docs/PENTEST_INFRA_HARDENING.md`), or grafana must switch from a compose `secret` to a bind mount. |
| Verified | The monitoring smoke gate already reads the file: `.github/workflows/monitoring-smoke-gate.yml:34`. |

---

## 2. Housekeeping finding (not a row)

The working tree at review time has **uncommitted modifications** in both
evidence directories (`ADVERSARIAL_REPORT.md`, 15 adversarial JSONs, 4 logs,
`PENTEST_REPORT.md`, `findings.json`) plus untracked `.tmp-chaos-orch/`. They are
from a run against a stack whose containers were **down**: every `PT-EP-*` row
reads `connection refused`, the medium count is 1 instead of 5, and the four
root-image findings are absent because those containers were not running. That
is a *weaker* capture than the committed one. Do not commit it; regenerate from a
full stack (or discard with `git checkout -- results/`).

---

## 3. Closure strategy

Nine open rows split three ways. The issue can close when every row is in one of
these end states:

### A. Land a fix → row DONE with a current artifact (5 rows)

| Row | Fix | Acceptance | Evidence |
|---|---|---|---|
| **AG-05** | New `internal/aggregate_binding.go`: `InputDigest(sorted commitments)`, `OutputDigest(aggregate)`, `SignBinding`, `VerifyBinding`. Orchestrator signs `(round, tier, inputDigest, outputDigest)` in `cmd/orchestrator/server.go`; the consuming path in `cmd/node-agent` verifies before applying. | The `byzantine_orchestrator` case flips from `TRUST GAP` to pass (a signed forged vector is rejected); a dropped input changes `inputDigest` and fails verification; a test that fails if the check is deleted. | `internal/hbft/liveness_committee_adversarial.json` + a `cmd/orchestrator` unit test |
| **PT-GRAFANA-01** | Delete `GF_SECURITY_ADMIN_PASSWORD` and the entrypoint `unset` branch; keep `GF_SECURITY_ADMIN_PASSWORD__FILE`. Have `runtime-secrets-init` (or `genesis-launch.sh`, pre-`up`) generate the file, and keep the `.example` documented. | `docker inspect grafana` has no secret-shaped env var; `PT-CON-grafana` passes; Grafana login still works; the monitoring smoke gate stays green. | fresh `results/go-live/evidence/pentest-*/PENTEST_REPORT.md` |
| **PT-ROOT-01** | Non-root images for `federated-router`, `tpm-metrics`, `pyapi-metrics-exporter` (Dockerfiles modelled on `cmd/node-agent/Dockerfile`), and `user:` + owned volumes for `ipfs/kubo`. | `docker inspect --format '{{.Config.User}}'` non-empty for every compose container; `PT-CON-*` all pass; the full-compose smoke still passes. | same pentest report, `0/0/0` |
| **AG-15** | Fresh clean build at current `main` in a detached worktree with its own `.lake` (`lake update` → `lake exe cache get` → `rm -rf .lake/build` → `lake build`), archive log + provenance; add a scheduled CI job that does the same and uploads the log. | exit 0 with `Build completed successfully (N jobs)`, 0 errors; log + commit SHA + toolchain archived under `results/proofs/lean-clean-build-<date>/`; the precompiled-Mathlib caveat restated. | new evidence dir + workflow artifact |
| **AG-09** | Raise the key quota on the run host (Host B root one-liner, or Host A: install `kind` + the verified VM `sysctl`), then `REPLICAS_LIST=100,300,500 STEP=50 bash scripts/run_kind_scale_matrix.sh`. | each tier reaches ready with the same artifacts as the 50 run, **or** the observed ceiling (tier reached + reason: key quota vs CPU `FailedScheduling`) is recorded as the row's result. | `results/go-live/evidence/kind-scale-<date>/kind-scale-matrix/summary.csv` |

### B. Land the fix *and* a live decision point (2 rows)

| Row | Work | Decision |
|---|---|---|
| **AG-01** | Wire `internal/coherent_bias.go`'s `SelectReduction` into `cmd/orchestrator/gradient_filter.go`'s Stage-B path (default-off, `MOHAWK_LIVE_ROBUST_BIAS_MAX`), keeping Multi-Krum math and `n_used` unchanged when the guard is off; extend `internal/adversarial_aggregation_test.go` so the low-bias/colluding/near-cluster rows record the guard's selection rate. | Then run the live harness (AG-08). If the 0.01 gate goes green, the row is DONE. If it stays red — which the 2026-12-25 replays predict for median/trim — the row closes as an **explicit measured residual**: `mean_max=0.151190` vs gate `0.01`, `max_batch=0.537280`, plus the boundary-doc amendment and a follow-up issue for a genuinely separating mechanism (full BFT/consensus or a norm-based selector). |
| **AG-08** | `MOHAWK_ORCHESTRATOR_CERTS_DIR=<LAN certs dir> bash scripts/build-orchestrator-image.sh` → `mohawk/orchestrator:main-certs` from current `main`, then `POST_KRUM_AGG=median bash results/go-live/evidence/evidence-gap-suite-2026-12-25/run-config.sh adaptive-lowbias-m6 2 6 6,7 10 adaptive 0.01` and the `colluding` variant. | 10/10 complete batches with nodes 6–7 filtered every round, or the residual recorded with the per-batch bias numbers. This row produces AG-01's live evidence, so it lands **first** in that pair. |

### C. Close by explicit blocked/retired record (2 rows)

| Row | Record |
|---|---|
| **AG-11** | Retire from #769 as *unimplemented backend*, not *no device*: state that Host B has `/dev/tpm0` + `/dev/tpmrm0`, that `hardware_backend_linux_has_tpm.go` returns `false` by design, that no TPM2 client or dependency exists in the tree, and open a follow-up issue for the implementation (new dependency → supply-chain review). The artifact's `hardware: blocked_absent` label stays. |
| **AG-12** | Retire/defer: `docs/PENTEST_SCOPE.md` + the internal smoke report + the compose stack are the handoff package; a third party must sign the report. No repo work closes this row. |

Plus the residuals from A/B that do not reach their gate (most likely the
AG-01 live separation and the AG-09 300/500 tier). Each residual gets a
one-line record in a residual-risk register with the measured number, the
scenario, and the follow-up issue id — never an averaged-away green cell.

---

## 4. Work order and PR groups

`main` has advanced past the PR A–F lettering; keep the letters for continuity
with the existing plan but re-cut the order by dependency.

| # | PR | Rows | Depends on | Parallel-safe |
|---|---|---|---|---|
| 1 | `fix/pentest-residuals` | PT-GRAFANA-01, PT-ROOT-01 | — | yes (compose + Dockerfiles) |
| 2 | `feat/aggregate-binding` | AG-05 | — | yes (new file + server/agent wiring) |
| 3 | `feat/robust-aggregation-wiring` | AG-01 (wiring + unit evidence) | — | yes (orchestrator + internal) |
| 4 | `test/live-twohost-adaptive` | AG-08, AG-01 (live decision) | 3 | no — needs the built image and both hosts |
| 5 | `build/lean-clean-rebuild` | AG-15 | — | yes (worktree + workflow file) |
| 6 | `build/scale-matrix` | AG-09 | host quota unblock | yes (scripts/evidence only) |
| 7 | `docs/gap-closure-records` | AG-11, AG-12, residuals | 1–6 landed | no — writes the register last |

PRs 1, 2, 3, 5, 6 are disjoint-file and can run in parallel; 4 serializes behind
3; 7 is the final record. Per the repo's parallel-work rules: worktrees for
docs/Go, the parent's warm `proofs/.lake` for the Lean stream, and never let a
delegate run `lake` in a worktree that has no `.lake` (its first build is a full
library build).

### Gate checklist per PR (the ones that bite)

- Adding a Go test function changes the checked-in total: update `index.html` (both the evidence tile and the key-metrics grid) **and both** `scripts/ci/check_index_data.py` sites — the page-needle string and the underscore expectation integer — *after* the new files are tracked.
- A new file under `internal/` must be classified before `full-validation-fast`: add it to `NON_REFINEMENT_PREFIXES` with a real reason or `check_refinement_coverage.py --fail-on-unmapped` fails.
- New `.go` files written with LF (the blob form) come out `gofmt`-clean; do not `gofmt -w` existing CRLF files.
- Format every new Python file with the pin: `uv tool run --from black==25.11.0 black --config sdk/python/pyproject.toml …`.
- Regenerate the adversarial artifacts and the report together (`bash scripts/run_adversarial_suite.sh`), and keep `gap_*` verdicts as measured weaknesses — a probe relabelled to pass is not a fix.
- Any committed evidence must be host-clean (`python3 scripts/ci/check_benchmark_evidence.py`).
- Dockerfile/compose changes re-run `python3 scripts/security_pentest_smoke.py` against a **fully up** stack; a partially-up stack under-reports findings (see §2).

### Verification matrix (after each PR)

| Command | Expected |
|---|---|
| `bash scripts/run_adversarial_suite.sh` | all four packages PASS; report regenerated |
| `python3 scripts/security_pentest_smoke.py` | 0 critical / 0 high / 0 medium / 0 low, or each residual named |
| `python3 scripts/ci/check_index_data.py` | OK (Go test count updated) |
| `python3 scripts/ci/check_refinement_coverage.py --fail-on-unmapped` | PASS |
| `python3 scripts/ci/check_benchmark_evidence.py` | host-clean, cross-checks OK |
| `CGO_ENABLED=0 go test -count=1 ./internal ./internal/proofs ./internal/tpm ./internal/hbft ./cmd/orchestrator` | green (cgo-gated `internal/pyapi` not exercised on this host) |
| `bash scripts/verify_gap_remediation.sh` | all stages PASS |

---

## 5. What #769 closes on

The issue can close when the following are all true, in one commit set:

1. AG-05, PT-GRAFANA-01, PT-ROOT-01, AG-15, AG-09, AG-01 and AG-08 are DONE with current artifacts (or with the measured residual record where the gate is genuinely not reachable).
2. AG-11 and AG-12 carry explicit retired/deferred records naming the real blocker (unimplemented TPM2 backend; third-party engagement).
3. The residual-risk register exists and every remaining `gap_*` / `TRUST GAP` verdict in the adversarial artifacts is either closed or listed there with its measured number.
4. Follow-up issues exist for: the TPM2 backend implementation, the AG-01 residual mechanism (if it stays red), and the AG-09 tier ceiling (if 300/500 is not reached).
5. `docs/GAP_REMEDIATION_EXECUTION_PLAN.md` is amended so it no longer reads as "nothing executed yet" — its scope line, row states, and commit note must match this plan and the tree.

Rows that must **not** be closed by relabelling: AG-01 while the low-bias
selection rate is still 1.0 on the live path, AG-05 while the liveness artifact
carries `TRUST GAP`, AG-11 as "blocked (no device)" when the device is present
and the code is absent.

---

## 6. Not verified in this review

- No Go/Lean build, test, or gate was run for this plan; every statement above is
  a read of the tree, a config read-back, or a targeted probe (`sudo -n true`,
  `/dev/tpm*` listing, the privileged-container `sysctl` write). The privileged
  `sysctl` write **was** executed on Host A and reported `after: 1000000 25000000`
  — that is a live environment change to the Docker Desktop VM (it resets on VM
  restart); no other environment was modified.
- `make` and `golangci-lint` are absent on this host, so no Makefile target and no
  local lint run was exercised.
- cgo-gated packages (`internal/pyapi`) were not exercised (no C toolchain here).
- The AG-01 live outcome is unknown by construction: this plan states the decision
  point and both acceptable end states, not a predicted result.
- The 2026-08-16 "500 ready replicas" record is a different host (codespace) and
  remains historical until re-run here.
