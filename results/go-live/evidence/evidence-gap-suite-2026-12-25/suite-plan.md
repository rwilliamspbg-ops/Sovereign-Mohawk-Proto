# Evidence-gap test sequence — 2026-12-25

Scope: close the multihost evidence gaps that are feasible on the two-host LAN
(Host A 10.0.0.87, Host B 10.0.0.29) with the current orchestrator/agent images.
The sequence is ordered by how much each test reduces the chance of a false
external claim, not by ease.

All runs use the repo's live orchestrator (`cmd/orchestrator`), 8 agents,
`f=2`, `batch=8`, and explicit per-agent gradient modes. The previous
`multihost_2026-12-25-f2fix-image` run used the default zero gradients and
`MOHAWK_LIVE_MULTIKRUM_M=2`; this suite makes both explicit.

## Preconditions

- Current code commit: `94aca386f` (docs-only correction; aggregation code from
  `094f79fd2`).
- Orchestrator image: `mohawk/orchestrator:main-certs`, rebuilt from the current
  tree with the local test CA/orchestrator certs.
- Agent image: `mohawk/node-agent:main` (`831d2740097a`), containing the
  `MOHAWK_GRADIENT_MODE` implementation.
- 8 node certs (`node-agent-certs/mohawk_tpm_client_{0..7}_{cert,key}.pem`) and
  the orchestrator/CA certs from `/home/ryan/multihost/certs`.
- No concurrent load on either host during a run; each run uses a fresh
  orchestrator `/replay-state`, `/tmp/orch-state`, and per-agent state dirs.
- `MOHAWK_GRADIENT_MODE=seeded` for honest agents; `byzantine` for the assigned
  agents. The byzantine mode sets coordinate 0 to `1e6`.

## Tests

### T0 — regression/selection semantics (fast, local)

- Add `internal/multikrum_selection_test.go`.
- Cases: n=8, f=2, m=2/4/6/8; 6 honest + 2 clear-outlier Byzantine; and 8
  honest clean with m=6.
- Pass: m=2 selects 2 and filters 6 (2 Byzantine + 4 honest); m=4 selects 4
  honest and filters 4 (2 Byzantine + 2 honest); m=6 selects all 6 honest and
  filters the 2 Byzantine; m=8 is capped to n-f=6; clean m=6 selects 6 honest
  and filters 2 honest.
- This pins the semantics that `m` is the number selected, not a Byzantine count.
  It is a clear-outlier unit test, not a Byzantine-safety proof.

### T1 — clean multihost m=6 (baseline)

- Command used: `bash run-config.sh clean-m6 2 6 "" 11`. It produced 10 complete
  Multi-Krum batches and `last_round=11`; the 11th batch was not complete at
  capture, so the run is re-parsed with a 10-batch criterion (`run-summary-10.json`,
  `ok=true`). The clean baseline is 10/10 complete batches, not a claim that the
  11th batch finished.
- Setup: 8 seeded agents, 2 hosts, 10 complete batches.
- Pass: 10/10 Multi-Krum decisions, all `result=success`, `selected=6`,
  `filtered=2`, 8/8 agents initialized, all modes `seeded`, last_round >= 11,
  and >1 distinct selected set (seeded gradients, not zero/tied).
- Attestation caveat: agents log 403 attestation deferrals and the orchestrator
  logs enrollment/replay attestation rejections, but gradients are accepted and
  there is no CRITICAL. This is an aggregation run, not an attestation-success
  test; see T9 for the separate TPM closure check.
- Does not prove Byzantine resilience; it establishes the clean baseline and
  that the old zero-gradient/stuck-on-0,1 artifact is gone.

### T2 — Byzantine multihost m=6 (primary adversarial test)

- Command: `bash run-config.sh byz-m6 2 6 6,7 10`.
- Setup: nodes 0-5 seeded, nodes 6-7 `byzantine`, 2 hosts, 10 rounds.
- Pass: every decision has both Byzantine nodes in `filtered_nodes` and neither
  in `selected_nodes`; `selected=6`, `filtered=2`; 9/9 complete batches (the
  10th was incomplete at capture); no CRITICAL; last_round >= 10; 8/8 agents;
  modes recorded.
- Claim supported: aggregation robustness under 2 Byzantine agents over 10
  complete batches, with the two clear outliers filtered at exact-f (m=n-f).
- Attestation caveat: agents log 403 attestation deferrals and the orchestrator
  logs enrollment/replay attestation rejections, but gradients are accepted and
  there is no CRITICAL. This is an aggregation test, not an attestation-success
  or full-BFT test.
- Does not prove full BFT/consensus, liveness under partition, or arbitrary
  adaptive Byzantine behavior; Multi-Krum is not a consensus protocol.

### T3 — Byzantine multihost m=4 (conservative-m control)

- Command: `bash run-config.sh byz-m4 2 4 6,7 10`.
- Setup: same agents, m=4.
- Pass: no Byzantine selected, both Byzantine filtered, `selected=4`,
  `filtered=4` (2 Byzantine + 2 honest), 9/9 complete batches (the 10th was
  incomplete at capture), no CRITICAL, last_round >= 10, 8/8 agents, modes
  recorded.
- Shows the filter is not an artifact of m=6; m=4 is safe here but uses only 4
  of 8 gradients and discards 2 honest gradients.

### T4 — clean multihost m=2 (under-selection control)

- Command: `bash run-config.sh clean-m2 2 2 "" 10`.
- Setup: 8 seeded agents, m=2.
- Pass: 9/9 complete batches (the 10th was incomplete at capture), `selected=2`,
  `filtered=6`, >1 distinct selected set, 8/8 agents, all `seeded`, no CRITICAL.
  This is not a failure of the filter; it documents that m=2 aggregates only 2
  of 8 honest gradients. The old 2026-12-25 run's 2/6 result is reproduced with
  meaningful gradients, isolating the cause as m=2, not Byzantine filtering.

### T2b/T2c — adaptive/colluding large-bias live (DONE 2026-12-25)

- `adaptive-large-m6 2 6 6,7 10 adaptive 2.0` and `colluding-large-m6 2 6 6,7 10
  colluding 2.0` with `mohawk/node-agent:adaptive`: 10/10 complete batches,
  selected 0–5, filtered 6–7 every round, 8/8 agents, `ok=true`, no tail.
- Agent image built from the current tree with the new modes; loaded on
  Desk-Mini. Orchestrator `main-certs`; LAN/test certs.
- Boundary: `internal/hbft/multikrum_adaptive_test.go` shows coherent
  collusion at bias 0/0.01 selects both Byzantine in 64/64 seeds; 0.05+
  filters 0/192. Krum-targeting 2.0, equivocation 1.0, zero-slack 2.0 filter
  0/192.

### T2d — adaptive low-bias boundary (UNIT DONE; LIVE NOT COMPLETED)

- Live `adaptive-lowbias-m6 ... adaptive 0.01` was not completed in this pass;
  the run was still in progress when the queue was captured. The controlled
  boundary is the unit test: both Byzantine selected in 64/64 seeds at
  0.01, 0/192 at 0.05+. A completed live low-bias run is the remaining
  measurement; it should be run with a short/complete-batch criterion and
  recorded as a limitation, not a pass.

### T5 — WAN/latency/loss (blocked in this environment)

- Intended: repeat T2 with `tc netem` delay/loss on Host B (or a Docker
  `--cap-add=NET_ADMIN` sidecar) and compare filtering/round success.
- Blocked: Host B has no passwordless sudo (`sudo -n true` -> interactive
  auth required); Host A is Windows and has no `tc`. The repo docs already note
  this. Do not substitute a loopback run for a WAN run.
- Partial: `cmd/zknetemprobe` can exercise tc-netem for the ZK proof path if a
  privileged host is provided; that is not the FL multihost path.

### T6 — 1M scale (model only; real deployment blocked)

- `cmd/bftbench` is a deterministic committee simulator; run a fixed config and
  label the output as a model, not a 1M-node deployment.
- `scripts/test_byzantine_validation_10m.py` is a simulation with synthetic
  detection probabilities; running it does not measure the real protocol.
- A real 1M-node deployment is not feasible in this environment; do not present
  either as L3/L4 evidence.

### T7 — clean Lean build (partial)

- `cd proofs && lake build LeanFormalization Specification Refinement` passes
  incrementally (8443 jobs).
- A true `lake clean && lake build` from an empty `.lake` was not run: Mathlib
  is pinned and a full rebuild is prohibitive. The incremental pass does not
  prove a clean checkout builds from zero. Record as a residual gap.

### T8 — strict go-live gate (expected environment failures)

- `python3 scripts/validate_go_live_gates.py --host-preflight-mode strict`
  fails on host UDP/sysctl tuning and unexpected public TCP listeners. These
  are host-preflight failures, not code failures; the strict GA gate remains
  false. Record the JSON and do not convert the failure into a code claim.

### T9 — TPM closure and PCR policy (pass with explicit inputs)

- `validate_tpm_attestation_closure.py` with the 2026-12-25 matrix and the
  production closure attestation: PASS (Linux pass; Windows/macOS evidence
  pending in the older default matrix, which is why explicit inputs matter).
- `scripts/test_tpm_pcr_policy_gate.sh`: ALL_TPM_GATE_TESTS_PASS.
- Hardware TPM is not present in this environment; software/self-attested
  evidence only.

### T10 — strict auth smoke (DONE 2026-12-25)

- Built a glibc `libmohawk.so` on Desk-Mini with gcc/Go and ran
  `scripts/strict_auth_smoke.py` with the existing Desk-Mini token. Result:
  `ok: true`; mint/transfer/hybrid succeeded; wrong role/token blocked.
  Artifact: `strict-auth-smoke-2026-12-25.{json,md}`. This is an internal
  auth smoke, not an external pentest. The node image's musl library is a
  different artifact.

### T11 — chaos/failure (optional, custom)

- Intended: kill one Byzantine agent mid-run and verify the orchestrator
  continues and the remaining batch still filters; kill the orchestrator and
  verify agent reconnect/replay behavior. The repo's `chaos_readiness_drill.sh`
  targets a local Compose stack, not the two-host setup; a custom two-host test
  is needed. Not run in the base sequence to avoid confounding the clean
  aggregation results.

## Evidence levels

- T0: L2 (targeted negative/positive controls, synthetic clear outliers).
- T1–T4: L3 for multi-host LAN behavior (independent orchestrator log, metrics,
  and agent logs agree); not L4 (no WAN/partition/real adversarial network).
- T2/T3: aggregation robustness under 2 Byzantine agents over 10 rounds, not
  full-protocol BFT.
- T5–T11: blocked or partial; do not upgrade T1–T4 to L4 because of them.

## Outputs

Per run: `orchestrator.log`, `orchestrator-metrics.txt`, `agent-{0..7}.log`,
`agent-{0..7}.env.json`, `run-summary.json`. The suite root contains
`run-config.sh`, `parse-run.py`, this plan, and the final `suite-report.md`.
