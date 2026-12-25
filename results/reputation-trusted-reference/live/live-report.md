# Live reputation/trusted-reference integration (synthetic 2-host LAN)

Status: validated for orchestration integration and fail-closed behavior. This is a synthetic LAN smoke, not WAN/BFT/liveness/scale/hardware/external evidence.

## Setup

- Orchestrator: `mohawk/orchestrator:reputation-certs` built from this branch with `/certs` mounted; 8 agents on the remote host using `mohawk/node-agent:reputation` (built from this branch; per-round `seeded`).
- Aggregation: F=1, M=7, batch 8; 4-5 rounds.
- Honest: `MOHAWK_GRADIENT_MODE=seeded` (per-round uniform [0,2), wide cloud), bias 0.
- Quiet Byzantine: `adaptive` bias -0.05 (vector 0.95), `node-agent-7`; clean: no Byzantine.
- Reputation: provisional, window 8, min_history 4, min_cumulative_bias 0.02, max_dispersion 0.001, max_reference_residual 1.0, downweight 0.1, update_reference_every 0, all three mechanisms enabled. The code is default-off; this run enabled it explicitly.
- Runner: `results/reputation-trusted-reference/live/run-live-reputation.sh`; parser: `results/reputation-trusted-reference/live/parse-reputation-run.go`; summaries: `live-quiet-f1/live-summary.json`, `live-clean/live-summary.json`.
- Threshold/image note: an earlier wide-honest run with `max_dispersion=0.01` quarantined 4 honest nodes; the 0.001 threshold is used in the validated runs. The old `main` image's constant per-node `seeded` mode also produced tracker false positives; the current `reputation` image has per-round `seeded`.

## Results

| Case | Rounds | Byzantine in first Krum selection | First quarantine | Final Byzantine action | Honest quarantined | Final aggregate error | Pass |
|---|---|---|---|---|---|---|---|
| Quiet (`node-agent-7`, adaptive -0.05) | 5 | yes | 4 | quarantine | 0 | 2.22e-16 | true |
| Clean (no Byzantine) | 4 | n/a (parser index 0 placeholder; node-agent-0 is honest) | 0 | accept | 0 | 4.44e-16 | true |

- Quiet: `node-agent-7` is in `selected_nodes` in round 1, so Multi-Krum does not remove it; reputation quarantines it at round 4 (`MinHistory=4`); final round 5 action is `quarantine`; 0 honest false quarantines; the weighted aggregate equals the Krum-kept honest mean (error 2.22e-16).
- Clean: 0 quarantines in 4 rounds; final action is `accept`; aggregate equals the Krum mean (4.44e-16). The parser's `byzantine_index 0` is a placeholder for the clean control; `node-agent-0` is honest and accepted. The clean is a FPR/clean-utility control, not a Byzantine attack.
- The quiet log has 5 `multikrum decision` lines (the runner requested 4; the orchestrator emitted a 5th); the parser was run with 5 rounds and `require-by-round 4`; the first quarantine is 4 and the final action is quarantine.
- The live 1/1 is an integration smoke, not the offline full-spectrum 0.850. The offline report is the percentage/CI evidence.

## Reproduction

```sh
bash results/reputation-trusted-reference/live/run-live-reputation.sh live-quiet-f1 1 7 7 4 adaptive -0.05
bash results/reputation-trusted-reference/live/run-live-reputation.sh live-clean 1 7 "" 4 adaptive 0
```

The runner builds the parser to `results/reputation-trusted-reference/live/parse-reputation-run`, starts/restarts the orchestrator/agents on `deskmini`, waits for the requested rounds, saves `orchestrator.log`, `meta.json`, and runs the parser. If the runner is interrupted before the parser, save `docker logs mh-orchestrator > orchestrator.log` and run the parser with the actual round count and the Byzantine index (`7` for quiet, `0` for clean) and `0` want-quarantine for clean.

## Non-claims

- Synthetic 2-host LAN, 4-5 rounds, one quiet attack and one clean control. Not WAN, not BFT/consensus, not liveness, not real scale, not hardware TPM, not external pentest.
- The live clean has no Byzantine; the `byzantine_index 0` is a parser placeholder. The live quiet is one attack, not a general detection guarantee.
- The live report does not override the offline report's 0.850 / 1.000 warm / 0 FPR / 0.8095 suppression / 0.0072–0.0189 bias for f=2 coherent-low/colluding/sign-flip; the offline CSV is the row-level evidence.
- The 0.01 threshold false positives and the old constant-seeded image are documented failures; the validated config uses 0.001 and the current per-round seeded image. A threshold or agent-image change is a behavior change; re-run both cases.