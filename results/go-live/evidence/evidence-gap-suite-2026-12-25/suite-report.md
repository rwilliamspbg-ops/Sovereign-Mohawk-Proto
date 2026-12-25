# Evidence-gap suite report — 2026-12-25

## Bottom line

The 2026-12-25 multihost run was not a valid aggregation test: it used the
default zero gradients and `MOHAWK_LIVE_MULTIKRUM_M=2`, so it selected 2 of 8
gradients every round. That is under-selection, not Byzantine filtering.

With explicit seeded gradients and `m=6` on a 2-host LAN:

- clean 8 agents: **10/10 complete batches**, selected 6/8, filtered 2, 10
  distinct selected sets, 8/8 agents.
- 6 honest + 2 clear-outlier Byzantine, `m=6`: **9/9 complete batches**, both
  Byzantine filtered in every batch, only the 6 honest selected, 8/8 agents.
- 6 honest + 2 Byzantine, `m=4`: **9/9 complete batches**, both Byzantine
  filtered, 4 honest selected, 6 distinct selected sets, 8/8 agents.
- clean `m=2`: **9/9 complete batches**, selected 2/8, filtered 6, 7 distinct
  selected sets, 8/8 agents. This is the under-selection control: with the same
  seeded gradients, m=2 uses only 2 of 8 honest gradients.
- 6 honest + 2 adaptive Byzantine at a large coherent bias (offset 2.0,
  center 3.0): **10/10 complete batches**, selected 0–5, filtered 6–7 every
  round, 8/8 agents, `ok=true`.
- 6 honest + 2 colluding Byzantine at the same large bias: **10/10 complete
  batches**, selected 0–5, filtered 6–7 every round, 8/8 agents, `ok=true`.

These are L3 multi-host LAN aggregation results. They are not L4: there is no
WAN/partition/liveness test, no full BFT/consensus run, no 1M deployment, no
clean Lean build from zero, no hardware TPM, and no external pentest.

## What was run

- Code: run commit `94aca386f` (docs-only on top of main `cc4a37403`);
  aggregation code from `094f79fd2`. The `94aca386f` docs correction is PR
  #758 and is not required for this suite.
- Orchestrator image: `mohawk/orchestrator:main-certs` (rebuilt from the current
  tree with the local test CA/orchestrator certs).
- Agent image: `mohawk/node-agent:main` (`831d2740097a`) for the clear-outlier
  runs; `mohawk/node-agent:adaptive` (built from the current tree with the
  adaptive/colluding/krum-targeting/equivocation modes) for the adaptive/colluding
  runs.
- Hosts: A `10.0.0.87`, B `10.0.0.29`; 8 agents; `f=2`, `batch=8`;
  explicit `MOHAWK_GRADIENT_MODE` per agent.
- Commands:
  - `bash run-config.sh clean-m6 2 6 "" 11` -> 10 complete batches, last_round 11.
  - `bash run-config.sh byz-m6 2 6 6,7 10` -> 9 complete batches, last_round 10.
  - `bash run-config.sh byz-m4 2 4 6,7 10` -> 9 complete batches, last_round 10.
  - `bash run-config.sh clean-m2 2 2 "" 10` -> 9 complete batches, last_round 10.
  - `bash run-config.sh adaptive-large-m6 2 6 6,7 10 adaptive 2.0` -> 10/10,
    all Byzantine filtered, `ok=true`.
  - `bash run-config.sh colluding-large-m6 2 6 6,7 10 colluding 2.0` -> 10/10,
    all Byzantine filtered, `ok=true`.
  - `bash run-config.sh adaptive-lowbias-m6 2 6 6,7 10 adaptive 0.01` -> 10/10,
    `ok=false`: both Byzantine nodes selected every round; live boundary failure
    confirmed. The 0.05+ live passing side is not run; the unit test is the
    boundary.
- Artifacts: `clean-m6/`, `byz-m6/`, `byz-m4/`, `clean-m2/` under
  `results/go-live/evidence/evidence-gap-suite-2026-12-25/`, each with
  `orchestrator.log`, `orchestrator-metrics.txt`, per-agent logs/env, and
  `run-summary.json`. `suite-summary.json` is the machine-readable aggregate.
- `smoke-clean-m6/` is a 2-round runner/parser smoke, not a claim in the table.
- The runner waits for `last_round >= N`; the Nth batch can still be in flight
  at capture. The summaries report `complete_batches` and `tail_incomplete`
  explicitly. Re-parse with the same script; the pass criterion is complete
  batches, with the tail disclosed.

## Results

| Test | Config | Complete batches | Result | Notes |
|---|---|---:|---|---|
| T0 regression | n=8, f=2, m=2/4/6/8 + clean m=6 | unit | PASS | New `internal/multikrum_selection_test.go`; m=2 selects 2/filters 6; m=4 selects 4/filters 4 (2 Byzantine + 2 honest); m=6 selects all 6 honest/filters 2 Byzantine; m=8 capped to 6; clean m=6 selects 6/filters 2 honest. `go test ./internal/...` passes all packages. |
| T1 clean m=6 | 8 seeded, 2 hosts, 11 expected | 10 | PASS (10-batch criterion) | `last_round=11`; 10 complete batches; the 11th batch was incomplete at capture; selected=6, filtered=2; 10 distinct selected sets; 8/8; all `seeded`. `run-summary.json` is the 10-batch re-parse and is `ok=true`; the launch requested 11, so the tail is disclosed rather than claimed as complete. |
| T2 Byzantine m=6 | nodes 6,7 Byzantine; 6 seeded; 10 expected | 9 | PASS (9-batch criterion) | `last_round=10`; 9 complete batches; 10th tail incomplete at capture; 9/9 decisions have 6,7 in `filtered_nodes` and neither in `selected_nodes`; selected=6/filtered=2; selected set 0-5 every batch; 8/8; modes correct. `run-summary.json` `ok=true`, `tail_incomplete=true`. |
| T3 Byzantine m=4 | nodes 6,7 Byzantine; 6 seeded; 10 expected | 9 | PASS (9-batch criterion) | `last_round=10`; 9 complete batches; 10th tail incomplete; 9/9 decisions have 6,7 filtered and neither selected; selected=4/filtered=4 (2 Byzantine + 2 honest); 6 distinct selected sets; 8/8; modes correct. `run-summary.json` `ok=true`, `tail_incomplete=true`. |
| T4 clean m=2 | 8 seeded; 10 expected | 9 | PASS (9-batch criterion) | `last_round=10`; 9 complete batches; 10th tail incomplete; selected=2/filtered=6; 7 distinct selected sets; 8/8; all `seeded`. `run-summary.json` `ok=true`, `tail_incomplete=true`. This is the under-selection control: m=2 uses 2 of 8 honest gradients. |
| T2b adaptive large | 6 seeded + 2 adaptive, offset 2.0; 10 expected | 10 | PASS | 10/10 complete batches; selected 0–5, filtered 6–7 every round; modes 6 seeded + 2 adaptive; 8/8; `ok=true`, no tail. Artifact `adaptive-large-m6/`. |
| T2c colluding large | 6 seeded + 2 colluding, offset 2.0; 10 expected | 10 | PASS | 10/10 complete batches; selected 0–5, filtered 6–7 every round; modes 6 seeded + 2 colluding; 8/8; `ok=true`, no tail. Artifact `colluding-large-m6/`. |
| T2d adaptive low bias | 6 seeded + 2 adaptive, offset 0.01 and 0.05; 10 expected each | 10 + 10 | FAIL (boundary; live 0.01 and 0.05+) | 0.01: 10/10 complete, `ok=false`, nodes 6–7 selected every round. 0.05: 10/10 complete, `ok=false`, Byzantine selected in 9/10 rounds (only round 5 filtered); `selected_counts=[6]`, `distinct_selected_sets=10`. The 0.05+ unit result (0/192) does not reproduce live; the live boundary is lower/intermittent. Unit: bias 0/0.01 selects both Byzantine in 64/64 seeds, 0.05+ filters 0/192. A robust aggregation/full BFT change is required; Multi-Krum alone is not enough live. |
| T5 WAN/latency/loss | T2 with tc netem/proxy | 9 + 9 | PASS (bidirectional WAN-emulated) | 9/9 complete batches, `ok=true`, nodes 6–7 filtered every round, `filtered_total=18`, 8/8 agents; bidirectional 100ms/1% on Host B iface 1000 (B->A egress root netem + A->B ingress via ifb/redirect), Docker NET_ADMIN sidecar, no host sudo. WAN-emulated LAN path, not public internet. Artifacts `byz-wan-m6/` (one direction) and `byz-wan-m6-bidir/` (bidirectional); `wan-netem.sh ... bidir`. |

| T6 1M scale | bftbench model | — | MODEL ONLY | `bftbench` fixed config: 486 nodes, 62,336 bytes/round, Chernoff 0.0288. Deterministic committee simulator, not a 1M deployment. The 10M Python script is a simulation with synthetic detection probabilities; not used as evidence. Real 1M blocked. |
| T7 Lean clean build | `lake build` incremental | — | PASS incremental / clean NOT RUN | 8443 jobs built successfully; lint, placeholder, and native_decide checks pass. A true `lake clean && lake build` from empty `.lake` was not run (Mathlib rebuild prohibitive). Residual gap. |
| T8 strict go-live gate | `--host-preflight-mode strict` | — | EXPECTED FAIL | Host UDP/sysctl tuning failed; unexpected public TCP listeners; strict GA gate false. Host-preflight failures, not code failures. JSON: `results/go-live/go-live-gate-report.json`. |
| T9 TPM closure | 2026-12-25 matrix + production closure attestation + per-platform logs | — | PASS (software backend) | 3/3 platform logs present (linux/windows/macos); each PASS for RSA quote/verify and XMSS replay protection; validator `ok=true`; PCR policy gate `ALL_TPM_GATE_TESTS_PASS`. Logs state `MOHAWK_ATTESTATION_BACKEND=software` and `hasHardwareTPMBuild()=false`: software-backed quote/verify/replay, not hardware TPM. Old 2026-03-28 matrix still has windows/macOS pending. Workflow run `51803324679`. |
| T10 strict auth smoke | glibc `libmohawk.so` + existing token on Desk-Mini | — | PASS | Desk-Mini at `347ffecf7`: mint/transfer/hybrid true; wrong role/token blocked; RC=0. JSON: `.../strict-auth-smoke-2026-12-25.json`. Built with gcc 15.2.0/Go 1.27.5 (glibc), not the node image musl lib. Internal auth smoke only, not an external pentest. |
| T11 chaos/failure | custom two-host kill/recover | 10/10 + 10/10 | PASS (after fix) | Agent kill: fixed4 rerun 10/10 complete, `ok=true`, Byzantine 6–7 filtered every round, 1 distinct selected set, last_round 12; killed node-agent-6 auto-restarted/started by the drill; filter regression fixed by per-node pending de-dup in the orchestrator collector. Orchestrator restart: stop/start after 3 decisions, 7 after, 10/10 `ok=true`, all Byzantine filtered, persistent state/replay; log-only parser. Artifacts `chaos-agent-fixed4/`, `chaos-orch/`; `chaos-twohost-drill.sh`. |

## Strongest justified claim

On a 2-host LAN with 8 agents, `f=2`, `m=6`, and 6 honest + 2 Byzantine
agents, the clear-outlier run selected only the 6 honest nodes over 9/9
complete batches, and the large-bias adaptive/colluding runs selected only 0–5
and filtered 6–7 over 10/10 complete batches. Clean m=6 selected 6/8 honest
across 10 distinct sets. This supports aggregation robustness for synthetic
clear-outlier and large-bias adaptive/colluding cases over 9-10 complete
batches. It does not support full BFT/consensus, WAN scale, 1M scale, general
small-bias Byzantine safety, or a claim that the 2026-12-25 run itself was
valid.

## Explicit non-claims

- Not Byzantine-safe in general, and not a proof. The clear-outlier runs used
  one fixed poisoned coordinate (`coordinate 0 = 1e6`). The large-bias adaptive/
  colluding runs filter a separable fake cluster at offset 2.0, but the unit
  test shows a small coherent bias (0.01) selects both Byzantine in 64/64 seeds;
  the live low-bias run completed 10/10 `ok=false` (both Byzantine selected every
  round). That is the boundary where
  Multi-Krum’s distance-based assumption fails.
- Not full BFT/consensus: this is live Multi-Krum aggregation filtering, not
  multi-round consensus/finality under Byzantine messages.
- Not WAN, not partition/liveness, not 9+ agents, not 1M, not production scale.
- Not a clean Lean build from zero; not hardware TPM; not external audit/pentest;
  not an attestation-success run (agents log 403 attestation deferrals; the
  orchestrator logs enrollment/replay attestation rejections, but gradients are
  accepted and there is no CRITICAL).
- The clean `m=2` control selected only 2/8 (9/9 complete batches, 7 distinct
  sets); that is under-selection, not a healthy aggregation setting.

## Evidence level

- T0: L2 targeted controls/synthetic clear outliers.
- T1–T4: L3 multi-host LAN behavior (orchestrator log, metrics, and agent logs
  agree); not L4.
- T2/T3: aggregation robustness under 2 clear-outlier Byzantine agents over
  9-10 complete batches; not full-protocol BFT.
- T2b/T2c: large-bias adaptive/colluding fake clusters filtered over 10/10
  complete batches; L3 LAN only.
- T2d: live boundary failure at small coherent bias (10/10 `ok=false`, both
  Byzantine selected every round); 0.05 live: 10/10 complete but Byzantine
  selected in 9/10 rounds; 0.05+ unit 0/192 does not reproduce live; the live
  boundary is lower/intermittent. A robust aggregation/full BFT change is
  required; Multi-Krum alone is not enough live.
- T6: model/simulation (L0/L1), not deployment.
- T7: incremental build pass; clean build not run (partial).
- T8: expected host-preflight failure; T9: software closure pass; T10:
  strict auth smoke pass; T2b/T2c: large-bias adaptive/colluding LAN pass;
  T2d: live boundary failure 10/10 `ok=false` (both Byzantine selected);
  unit boundary 64/64; T11: agent kill PASS after fix (fixed4 rerun 10/10,
  `ok=true`, all Byzantine filtered, per-node pending de-dup, drill auto-start),
  orchestrator restart PASS (10/10, all Byzantine filtered).

## Highest-risk overclaim if someone skimmed only the summary

"Byzantine-safe at 10k/1M" or "the 2026-12-25 run proves 2-Byzantine tolerance."
The old run used zero gradients and m=2 (2/8 selected); the new run is a
clear-outlier synthetic test on a LAN with 9-10 complete batches. It does not
establish adaptive Byzantine resilience, full BFT, WAN, or 1M scale.

## Next measurements that would raise the evidence level

1. WAN/latency/loss run with a toxiproxy or privileged `tc netem` path, 2
   Byzantine, m=6, repeated seeds; compare filtering/latency to the LAN baseline.
2. Adaptive/colluding Byzantine (gradients that mimic the honest distribution,
   not one fixed outlier), f=2, including the boundary where Multi-Krum's
   assumptions fail.
3. Full BFT/consensus under Byzantine messages, with partition/recovery and
   liveness, not just aggregation filtering.
4. A real scaled swarm (100+ nodes) or 1M deployment; a model is not a deployment.
5. Clean Lean build from empty `.lake`; hardware TPM; external pentest.
