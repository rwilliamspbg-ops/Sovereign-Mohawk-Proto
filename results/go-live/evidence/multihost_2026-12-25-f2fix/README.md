# Multi-host evidence — F-2 fix (2026-12-25)

Supersedes the F-2 rejections recorded in `multihost_2026-12-25-f1fix/`
(that directory remains the F-1 before/after record).

## F-2
The orchestrator read the replay high-water mark from the shared issuer/enrollment
state (`MOHAWK_TPM_IDENTITY_STATE_DIR`). The agent also keeps its local watermark
there, so the orchestrator saw the issuer's watermark (already past index 0) and
rejected each node's first quote at index 0 as `replay index 0 <= 0`
("no rekey epoch recorded for node"). Fail-closed, but the startup attestation
failed for every node.

## Fix
`internal/tpm/keylifecycle.go`: `xmssWatermarkPath` now uses
`MOHAWK_TPM_REPLAY_WATERMARK_DIR` when set, falling back to the identity dir
(backwards compatible). The orchestrator runs with a separate `/replay-state`
(not synced), so the agent's local watermark in the shared enrollment dir cannot
be read as the verifier's. `internal/tpm/keylifecycle_watermark_test.go` proves
the isolation (decoy watermark in the identity dir is ignored; advancing writes
to the replay dir). Existing replay tests still reject same-quote/stale/expired
replays. Fix commit: 094f79fd2.

## Rerun (fixed orchestrator, fresh agents, 2 hosts, 8 agents)
- 0 x index-0 F-2 rejections, 0 attestation failures, 0 duplicate_gradient, 0 CRITICAL
- 8 Multi-Krum decisions in the captured log (batch=8 f=2 m=2 selected=2 filtered=6, success)
- last_round 25 (metrics), 89 gradients received, 8/8 agents initialized
- Orchestrator: fixed binary via one-off image `mohawk/orchestrator:main-certs-fixed` 3bec298a4161
  (the repo root Dockerfile builds `cmd/aggregator`, the HTTP service, so the
  orchestrator was built from `./cmd/orchestrator` with the TPM certs baked).
- Agent image: `mohawk/node-agent:main` 831d2740097a (F-2 fix is orchestrator-side;
  agent behaviour unchanged).

## Not claimed
WAN/1M scale, hardware TPM, external audit/pentest. The strict GA gate remains false.
