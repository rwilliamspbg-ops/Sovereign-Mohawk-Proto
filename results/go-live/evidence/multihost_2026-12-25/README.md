# Multi-host deployment evidence — 2026-12-25 (current main)

> **Superseded for F-1** by `multihost_2026-12-25-f1fix` (fix `a2102af66`): that run shows 9 Multi-Krum batches and 0 duplicate-gradient rejections. This directory is the pre-fix before-record and remains accurate for the code at `9f6d701c6`.

Real two-host deployment: 1 orchestrator on Host A (Windows/WSL2 Docker) and 8
node agents on Host B (Ubuntu, rootless Docker) over the LAN, using images built
from `main` at `9f6d701c6`. This is a **modest-scale lab run**, not WAN, not
1M nodes, and not an external audit.

## Result at a glance

| Item | Observed |
|---|---|
| Commit under test | `9f6d701c6c99f4d7dca60d6166ac71b8c06e6036` (main) |
| Orchestrator image | `mohawk/orchestrator:main-certs` `2c519b8db8fd` (certs baked; see "Environment" notes) |
| Agent image | `mohawk/node-agent:main` `831d2740097a` |
| Topology | Host A `10.0.0.87` (orchestrator + mTLS :8080, libp2p :4101, metrics :9091) + Host B `10.0.0.29` (8 agents) |
| Run window (logs) | 2026-12-25 04:33:23–04:38:05 UTC (~4m42s) |
| Rounds observed | 10 (`mohawk_orchestrator_last_round 10`) |
| Gradients received | 11 per node × 8 nodes (metric) |
| XMSS attestations | 80 success / 16 failure (all failures are the index-0 startup edge, F-2) |
| Agents initialized | 8/8 (`successfully initialized`) |
| Multi-Krum decisions | 1 successful: `batch=8 f=2 m=2 selected=2 filtered=6` at 04:33:26 |
| Duplicate-gradient rejections | 72 (`duplicate_gradient`), root cause F-1 |
| Aggregation beyond one batch | **Not demonstrated** — later rounds with identical vectors are rejected by the replay guard (F-1) |

The data plane across the host boundary works: agents reach the orchestrator over
the LAN with the negotiated KEX `x25519-mlkem768-hybrid` (1216-byte keys), mTLS
client certs verify, XMSS quotes are accepted after the startup edge, and a real
Multi-Krum batch completes. The run does **not** demonstrate continuous
multi-round aggregation because of F-1, and it is not WAN/1M evidence.

## Findings

### F-1 (blocks multi-round aggregation): replay guard dedups without the round

`cmd/orchestrator/replay_guard.go:90` builds the dedup key as
`node + "\x00" + task` and hashes only the gradient vector; the round is used
solely for the stale-round check (`round <= st.LastRound`). When a node sends the
**same vector in a later round**, the guard rejects it:

```
gradient rejected: round=10 node=node-agent-6 task=task-init reason=duplicate_gradient
```

The agents log the same: `Gradient: sent round=10 ... accepted=false
reason="duplicate_gradient"`. The demo sends a fixed/synthetic gradient, so
rounds 5–10 collide with earlier vector hashes and are rejected. This is a false
positive for legitimate rounds; the fix is to include the round in the dedup key
(e.g. `node||task||round||hash`) while retaining the stale-round check. Until
then, only the first batch of distinct vectors aggregates. Suggested follow-up
PR, not applied here, so the evidence stays on current main.

### F-2 (startup edge): first attestation per node rejected at signature index 0

Each node's first quote is rejected with:

```
attestation quote replay rejected (signature index not advancing):
node=node-agent-i replay index 0 <= 0 (no rekey epoch recorded for node)
```

The enrollment record at index 0 is treated as a seen signature before the quote
is verified (`internal/tpm/tpm.go` replay check). The behavior is fail-closed;
the nodes continue and later attestations succeed (80 successes). Suggested
follow-up: distinguish enrollment provisioning from signature replay so the
enrolled index is accepted on first use.

### Note: f=3 is invalid for an 8-node batch

The first attempt used `f=3`; the orchestrator rejected the batch with
`multi-krum requires n > 2f+2 (n=8 f=3)`, which also caused duplicate retries.
`f=2` (requires n > 6) is the correct setting for 8 nodes; this run uses
`f=2 m=2 batch=8`.

## Environment and reproduction

- Host A: Windows 11, Docker Desktop 29.10.2 (WSL2), orchestrator container.
- Host B: Ubuntu, rootless Docker, 8 `node-agent-*` containers, `10.0.0.29`.
- Images built from `main` with `docker build -f cmd/orchestrator/Dockerfile` and
  `cmd/node-agent/Dockerfile`; the orchestrator image `main-certs` adds the
  certificates under `/certs` (see below).
- Config: XMSS attestation (`MOHAWK_TPM_IDENTITY_SIG_MODE=xmss`),
  `MOHAWK_LIVE_MULTIKRUM_F=2`, `M=2`, `MOHAWK_LIVE_BATCH_SIZE=8`,
  `MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid`,
  `MOHAWK_DISABLE_QUIC=true`, announce `/ip4/10.0.0.87/tcp/4101`.
- Certificates: CA + 16-node pool from
  `deploy/kubernetes/scale-test/generate-cert-pool.sh`; the orchestrator leaf was
  re-issued with `DNS:orchestrator,DNS:localhost,IP:10.0.0.87,IP:127.0.0.1`.
- Enrollment state: agents write `<hex(nodeID)>-<idx>.identity` and XMSS
  keymeta/watermark files to their bind-mounted `/identity-state`; a loop copies
  them to the orchestrator (`tar` over SSH to `/c/MultiHostRun/state`, then
  `docker cp` into the container's `/identity-state`). The loop ran in the
  foreground during the capture window (~0.5s interval); it is not a daemon.
- Docker Desktop note: host bind mounts hung in this environment (`docker run -v
  /c/...` blocked), so certs are baked into `main-certs` and state is copied with
  `docker cp`; on a normal Linux host, bind mounts work and the scripts can use
  them directly.
- Reproduce: `bash run-orchestrator.sh`, `bash run-agents.sh` (on Host B), keep
  the sync loop running, then capture `docker logs` and `curl :9091/metrics`.
  The scripts are in this directory. `f=3` must not be used with an 8-gradient
  batch (see above).

## What this proves / does not prove

Proves: real cross-host p2p gradient delivery with the negotiated hybrid KEX,
mTLS client authentication, XMSS quote verification (after F-2), the replay
guard's duplicate detection, and one completed Multi-Krum batch on current main.

Does not prove: continuous multi-round aggregation (F-1), WAN/geographic
distribution, 1M-node scale, hardware-TPM attestation (software backend;
`hasHardwareTPMBuild()=false`), external audit/pentest, or production trust.
The federated router was not running, so agents logged non-fatal
`router publish deferred` errors; the gradient path does not depend on it.

## Evidence index

- `orchestrator.log` — orchestrator stdout/stderr for the run.
- `agent-0.log` … `agent-7.log` — agent logs (per-host).
- `orchestrator-metrics.txt` — `/metrics` snapshot at capture time.
- `run-orchestrator.sh`, `run-agents.sh` — exact launcher scripts used.
- `run-summary.json` — machine-readable counters and findings.

Verification commands: `grep -c "multikrum decision" orchestrator.log`,
`grep -c "duplicate_gradient" orchestrator.log`, and the metric counters in
`orchestrator-metrics.txt`.