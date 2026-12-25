# Multi-host deployment evidence — F-1 fix rerun (2026-12-25)

Same two-host topology as the pre-fix run, with the orchestrator rebuilt from
`fix/replay-guard-round-key` (`a2102af66`). This is the **after** record for
F-1; the pre-fix run is `multihost_2026-12-25` (kept as the before record).
Still a modest lab run: LAN, 8 agents, software attestation — not WAN, not 1M,
not an external audit.

## Result at a glance

| Item | Observed |
|---|---|
| Fix commit | `a2102af66` (round included in the replay gradient key) |
| Orchestrator image | `mohawk/orchestrator:main-certs` `89c8812933d5` (fixed build, certs baked) |
| Agent image | `mohawk/node-agent:main` `7905e18d2e22` |
| Topology | Host A `10.0.0.87` (orchestrator) + Host B `10.0.0.29` (8 agents) |
| Run window (logs) | 2026-12-25 05:00:26–05:04:47 UTC (~4m21s) |
| Rounds | 9 (`mohawk_orchestrator_last_round 9`) |
| Gradients received | 10 per node × 8 nodes (9 accepted + 1 round-1 startup retry each) |
| Multi-Krum decisions | **9** (`batch=8 f=2 m=2 selected=2 filtered=6`, all success) |
| `duplicate_gradient` rejections | **0** (was 72 pre-fix) |
| CRITICAL aggregation failures | **0** |
| Agents initialized | 8/8 |
| Agent-side rejections | 8 × `stale_or_duplicate_round`, all round 1 (startup retries) |
| Attestation failures | 9 events: 8 × index-0 (F-2) + 1 enrollment sync lag (node-agent-1 index 6); metric shows 71 success / 18 failure (each failure logged twice) |

F-1 is fixed: the live loop now completes one Multi-Krum batch per round, and
identical vectors in later rounds are accepted instead of being rejected as
replays. The remaining attestation issue is F-2 (index-0 startup edge), which
this change did not address, plus one transient enrollment sync lag.

## F-1 fix

`cmd/orchestrator/replay_guard.go` now hashes the round together with the vector
(`gradientVectorHashForRound`, namespace `mohawk-gradient-v2`). The stale-round
check (`round <= LastRound`) and same-round replay rejection are unchanged, so
replays within a round and old rounds are still refused; a new round that reuses
a vector is a distinct gradient. The test that encoded the old behaviour was
updated, and reload coverage was added for the cross-round case.

Before → after (this topology, 8 agents, f=2/m=2/batch=8):

| | Pre-fix (`9f6d701c6`) | Post-fix (`a2102af66`) |
|---|---|---|
| Multi-Krum decisions | 1 | 9 |
| `duplicate_gradient` | 72 | 0 |
| CRITICAL aggregation failures | 1 (f=3 batch) / 0 post-fix | 0 |

Tests: `go test ./cmd/orchestrator/` passes, including
`TestReplayGuardRejectsStaleRoundAndReplayedVector`,
`TestReplayGuardPersistsAcrossReload`, and the collector tests.

## Remaining limitations (explicit)

- **F-2 (not fixed here):** each node's first attestation is rejected at
  signature index 0 (`replay index 0 <= 0`, `internal/tpm/tpm.go` replay check)
  because the enrollment record is treated as a seen signature. Fail-closed; the
  nodes continue. Suggested fix: distinguish enrollment provisioning from
  signature replay so the enrolled index is accepted on first use.
- One enrollment sync lag (`node-agent-1` index 6) from the foreground
  tar/SSH + `docker cp` sync loop; transient, not F-1.
- Eight round-1 `stale_or_duplicate_round` agent rejections are startup retries
  (same round), not cross-round duplicates.
- LAN only, 8 agents, software attestation backend (`hasHardwareTPMBuild()=false`),
  no WAN/1M claim, no external audit, no federated router (non-fatal deferred
  publishes), foreground identity sync, certs baked into the orchestrator image
  (Docker Desktop bind mounts hung in this environment).

## Reproduction

Scripts are in this directory (`run-orchestrator.sh`, `run-agents.sh`). Use the
fixed images above, `f=2 m=2 batch=8` (f=3 requires n > 8 and is invalid for
8 nodes), keep the identity sync loop running during the window, then capture
`docker logs` and `curl :9091/metrics`. The pre-fix scripts/README remain in
`../multihost_2026-12-25/`.

## Evidence index

- `orchestrator.log`, `agent-0.log` … `agent-7.log` — run logs.
- `orchestrator-metrics.txt` — `/metrics` snapshot.
- `run-orchestrator.sh`, `run-agents.sh` — launcher scripts used.
- `run-summary.json` — machine-readable counters and findings.

Verify: `grep -c 'multikrum decision' orchestrator.log` → 9;
`grep -c 'duplicate_gradient' orchestrator.log` → 0.