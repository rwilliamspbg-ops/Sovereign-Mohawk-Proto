# Multi-Host Evidence Addendum (2026-12-25)

Companion to `lan_multihost_2026-12-17.md` and its captured logs/metrics.
This addendum records repository status and exact captured values; it does not
newly run the experiment.

## Repository status

- The 2026-12-17 bundle was produced locally and was initially gitignored
  (`results/**` with only selected exceptions). It is now committed under
  `results/go-live/evidence/` so the evidence is auditable from the repository.
- Commit under test: `fix/xmss-enrollment-sync-settle`
  (merged as PR #597, `bc648bf56`).
- Hosts: Host A `10.0.0.87` (Windows 11 + Docker Desktop: orchestrator, router,
  Prometheus/Grafana) and Host B `10.0.0.29` (Ubuntu Desk-Mini, rootless Docker,
  8 `node-agent` replicas).
- Shared identity store replicated B→A with `rsync` (~1 s); agent
  `MOHAWK_ENROLLMENT_SETTLE_MS=3000`; XMSS identity mode; hybrid PQC KEX.

## Captured results (from the committed artifacts)

| Signal | Value |
| --- | --- |
| Node agents healthy | 8 / 8 |
| `mohawk_orchestrator_gradients_received_total` (per node) | 7, 7, 7, 7, 7, 7, 7, 8 (task-init) |
| `mohawk_orchestrator_last_round` | 8 |
| `mohawk_orchestrator_multikrum_filtered_total` | 0 |
| `mohawk_tpm_verifications_total{result="success"}` (TPM snapshot) | 138 |
| `mohawk_tpm_verifications_total{result="success"}` (clean snapshot in doc) | 59 |
| Cross-host KEX | `x25519-mlkem768-hybrid` in agent logs |
| Enrollment records (B / A) | 79 / 80 (in sync) |

Note: the doc's 59 is the clean post-restart snapshot; the separate
`...-tpm-metrics.txt` capture shows 138 successes at a later point. Both are
success-only; there is no `result="failure"` series after the replay watermark
was reset.

## What this establishes

- Real control-plane/data-plane operation across two physical hosts: agents on
  Host B submitted gradients that the orchestrator on Host A accepted, through
  rounds 1–8, with hybrid PQC KEX and successful TPM attestation verification.
- Cross-host XMSS enrollment + attestation verification works with a bounded
  settle delay and a replicated identity store, at the documented 8-connection
  ceiling.

## What it does not establish

- No aggregation-result artifact was captured in this run: `multikrum_selected`
  was 0 at the snapshot, so "accepted" here means the orchestrator received and
  counted the submissions, not that a finished aggregated round with selected
  weights was recorded. A clean run that captures a completed aggregation batch
  is the next increment.
- Not WAN, not multi-region, not 1M nodes, not a Byzantine-threshold result,
  not a trusted setup, and not model accuracy (gradients are synthetic).
- The clean snapshot is post-restart: the orchestrator's in-memory replay
  watermark had been reset. The residual (agent restart with index reset while
  the orchestrator keeps running → `replay index 0 <= N` until the orchestrator
  restarts) is documented in the main doc and `docs/review/STREAM_C_AUDIT_2026-12-17.md`.
- The run sits at the documented 8-concurrent-connection ceiling; it is not
  evidence for 9+ concurrent agents.

## Reproduction

The main document lists the topology, environment, certificate/SAN requirements,
and the settle-delay setting. The captured logs are the raw evidence; the
orchestrator metrics file is the Prometheus snapshot used for the table above.
A re-run should use the same commit, the same overlay/environment, and capture
both the agent logs and the orchestrator `/metrics` endpoint, including a
completed aggregation batch and `multikrum_selected > 0`.