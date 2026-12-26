# Repository audit — next highest-priority tasks

Date: 2026-12-26
Branch: `test/adversarial-suite-2026-12-26` @ `48a705971`
PR: #768 (open, MERGEABLE) · Issue: #769 (open)

## Scope and method

Re-ran the fast CI gates, parsed every adversarial artifact JSON, re-ran targeted Go tests,
reviewed the CI check rollup, and read the current gap/plan documents. The full retest
(`scripts/verify_gap_remediation.sh`) was re-running concurrently (`proc_1780c7457ba5`); the
prior full retest was green.

## Verified state

Fast gates (all PASS at audit time):

- `check_index_data.py`: OK — 1456 Go test functions, 10 go-live attestations, 98 Lean modules / 1771 theorem symbols / 2699 keywords / 15 native_decide
- `check_benchmark_evidence.py`: OK — 54 JSON strict, 91 host-clean; WAN/netem/adaptive summaries cross-checked
- `check_refinement_coverage.py`: PASS — 169 changed files, 22 covered surfaces, 88 non-refinement, 30 in acknowledged open-gap areas
- `check_metric_identity_labels.py`: PASS — 8 allowlisted identity-shaped labels
- black (25.11): 171 files unchanged; flake8 (E9,F63,F7,F82): clean

Adversarial artifacts (`results/go-live/evidence/adversarial-2026-12-26/`):

- `aggregation_adversarial.json`: 21 rows — 17 low-bias selected, 1 colluding, 1 infiltration, 1 clear-outlier rejected
- `leakage_and_differential_adversarial.json`: 88 rows — 67 pass, 13 gap, 8 documented-strictness
- `committee_differential_adversarial.json`: 25/25 pass
- `identity_adversarial.json`: 6/6 pass
- `zk_matrix_adversarial.json`: 10/10 rejected
- `privacy_round_guard_adversarial.json`: 3/3 pass
- `sidechannel_timing_adversarial.json`: 2/2 pass
- `zk_context_adversarial.json`: 3 rows (1 documented, 1 context-bound pass, 1 replay rejected)
- `zk_vkfree_envelope_adversarial.json`: 4 rows (1 accepted documented, 3 rejected)
- `coherent_bias_adversarial.json`: 5 rows (T5 marker only; detector not wired into the orchestrator)
- `liveness_committee_adversarial.json`: 5 rows, including the documented TRUST GAP for aggregator output selection

Targeted re-runs:

- `go test ./internal -run 'TestCoherentBias|TestAdversarialProofContextReplay|TestAdversarialRDPRoundGuard|TestAdversarialVKFreeEnvelope'` — PASS
- `go test ./internal/hbft -count=1` — PASS (31s), includes `TestAdversarialCommitteeDifferentialCorpus`

Pentest (`results/go-live/evidence/pentest-2026-12-26/findings.json`): 5 medium, 0 high, 0 low.
Residual mediums: federated-router, ipfs, pyapi-metrics-exporter, tpm-metrics run as root
(third-party/stock images), and the Grafana plaintext env-password fallback (file-based
`__FILE` supported).

Docs:

- `AUDIT_OUTDATED_INFO.md` is explicitly a historical 2026-10-29 snapshot, superseded by the
  traceability matrix and `docs/FORMAL_CLAIM_BOUNDARY.md`; not current status.
- `next-round-plan.md`: R1 DONE; R2, R3, R10, R11, R12, R13 PLAN; R14 BLOCKED / separate phase.

CI (latest rollup, audit time): 38 PASS / 2 SKIP / 7 IN_PROGRESS / 0 FAILURE. `check`,
`artifact-sync-check`, and `artifact-summary-stale-check` pass; `build-and-test`, `fuzz`,
`go-test`, `go-test-race`, `rdp-trace-verify`, `seeded-circuit`, and
`verify-lean-formalizations` in progress.

## Next highest-priority tasks

### P0 — Merge PR #768 when CI is green

All remediation commits are on the branch and the fast gates pass; the remaining jobs are in
progress. Acceptance: every required check green (`required-gates` PASS), then merge and close
the done rows in #769.

### P1 — AG-01: wire the coherent-bias detector and robust selector into aggregation

`internal/coherent_bias.go` and the robust-reduction selector exist (additive, default-off) but
are not wired into the orchestrator path and have no live low-bias validation. Acceptance:
with injected low bias, the aggregator selects the robust reduction, emits identity-shaped
metrics, and the live test passes; document the switch and the residual.

### P1 — AG-05: bind aggregate output to the clients

The liveness artifact records a TRUST GAP: the aggregator can select/drop/forge and clients
only check per-input identity binding, not aggregate content. Acceptance: an authenticated
aggregate digest/signature (or commit-reveal verified by clients) rejects a substituted
aggregate in a test and on the wire.

### P2 — AG-08: build `mohawk/orchestrator:main-certs` and run the live two-host adaptive suite

Blocks the external/infra evidence rows (R14). Acceptance: suite runs, results recorded, gap
labels updated.

### P2 — Pentest residual: third-party root images and the Grafana env fallback

Options: add `user:`/image builds for federated-router, ipfs, pyapi-metrics-exporter,
tpm-metrics; decide whether the Grafana plaintext env path stays. Re-run the pentest to
0/0/0 or record an explicit accepted-risk note.

### P3 — AG-09: Kind 100/500 (host key quota)

The host kernel key quota (`unable to create session key: disk quota exceeded`) caps replicas
around 50; the harness/config are fixed. Unblock via host keyring quota/namespaced nodes
(ops), not code. 300/500 not reached.

### P3 — AG-11 / AG-12 / AG-15: hardware TPM, external pentest, clean Lean build

External/infra and expensive: device or provider, third-party engagement, and a clean
`lake build` (Mathlib rebuild). Schedule with dependencies; do not represent as done.

### P4 — AG-10: wire the two-way netem probe into a run

The symmetric-grading probe exists but has not been run end-to-end. Acceptance: baseline/5%/partition
results recorded with symmetric grading.

### P4 — Quick evidence freshness: R10, R9, R11

R10 go-live gate metadata (runner/OS/toolchain), R9 K8s image digests/kubectl-kind versions,
R11 refinement cross-check. Cheap; do after P0/P1 so the fresh artifacts are the ones cited.

### P3/P4 — R12 clean Lean build

Independent, expensive (`lake build` from empty); schedule, not a blocker for the code gates.

## Blocked / external

- AG-08: needs `mohawk/orchestrator:main-certs`.
- AG-09: host key quota (~50 replicas).
- AG-11: hardware TPM/provider.
- AG-12: external pentest engagement.
- AG-15: clean Lean rebuild.
- R14: full BFT/consensus and the larger suite remain blocked/separate phase.

## Not verified at audit time

Hardware TPM, external pentest, clean Lean build, 300/500 scale, and the final CI rollup
(was in progress). The full retest was green on the prior run and is being re-run; do not
treat this audit as final until it completes.

## Residual risks / cautions

- AG-01 is default-off and not wired; the low-bias gap remains live until P1 lands.
- AG-05 trust gap remains in the aggregator path.
- PR #768 is not merged; the fixes are on a branch.
- `scratch/zkkeys/` and `zknetemprobe_linux` are untracked/sensitive; keep out of git.
