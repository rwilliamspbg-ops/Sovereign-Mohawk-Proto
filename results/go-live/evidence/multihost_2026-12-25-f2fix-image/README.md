# Multi-host evidence — F-2 fix with the repository orchestrator image (2026-12-25)

This run supersedes the one-off orchestrator image used in `multihost_2026-12-25-f2fix/`.
The image is built from the repo's `cmd/orchestrator/Dockerfile` (which builds
`./cmd/orchestrator` and runs it with mTLS), not from the root Dockerfile (which builds
`cmd/aggregator`, the HTTP service) and not from a one-off scratch build.

## Rerun (proper orchestrator image, fresh agents, 2 hosts, 8 agents)
- 0 x index-0 F-2 rejections, 0 attestation failures, 0 `duplicate_gradient`
  (Multi-Krum), 0 CRITICAL
- 96 gradient submissions received; 88 accepted unique; 8
  `stale_or_duplicate_round` round-1 retries rejected (one per agent)
- 11 Multi-Krum decisions (batch=8 f=2 m=2 selected=2 filtered=6, success)
- last_round 11 (metrics); 8/8 agents initialized
- Orchestrator log: `orchestrator listening with mTLS on :8080`
- Images: `mohawk/orchestrator:main` 95d73dfbc3a2 (cmd/orchestrator/Dockerfile),
  certs-baked `mohawk/orchestrator:main-certs` 70f6c248d276
- Agent image: `mohawk/node-agent:main` 831d2740097a (F-2 fix is orchestrator-side)

Build: `bash scripts/build-orchestrator-image.sh` (or `make build-orchestrator`),
which builds `cmd/orchestrator/Dockerfile` and optionally the certs-baked variant.

## Not claimed
WAN/1M scale, hardware TPM, external audit/pentest. The strict GA gate remains false.
No final aggregated model/round artifact was captured; per-decision selection
counts are in the logs/metrics.
