# LAN multi-host XMSS enrollment evidence (2026-12-17)

- Generated (UTC): `2026-12-17`
- Environment: two physical hosts on one LAN.
  - **Host A** = `10.0.0.87`, Windows 11 + Docker Desktop: `orchestrator` (mTLS :8080, libp2p :4101), `federated-router` (:8087), Prometheus, Grafana.
  - **Host B** = `10.0.0.29`, Ubuntu Desk-Mini, rootless Docker (`unix:///run/user/1000/docker.sock`): **8 `node-agent` replicas** (`node-agent-0`..`node-agent-7`).
- Commit under test: `fix/xmss-enrollment-sync-settle` (`cmd/node-agent/main.go` + `cmd/node-agent/enrollment_settle_test.go`).
- Overall result: **8 concurrent node-agents complete cross-host XMSS attestation end-to-end** - the orchestrator's `mohawk_tpm_verifications_total{result="success"}` counter advances with **no `result="failure"` series** once the in-memory XMSS replay high-water mark is reset.

## Why this exists

The repo's default XMSS attestation is gated by a per-(nodeID, signature index)
enrollment record that the **issuing** process writes to the shared
`MOHAWK_TPM_IDENTITY_STATE_DIR` and the **verifying** process (orchestrator
workers, federated router) reads. On a single host the write and read hit the
same directory. Cross-host, the directory is replicated B->A, and replication
lags the submission: the agent provisions the record for index N and submits the
attestation for index N in the same supervised round, so a verifier reading a
replica even one index behind rejects the newest index by construction
(`xmss enrollment not provisioned ... signature index N`).

## What was fixed

`MOHAWK_ENROLLMENT_SETTLE_MS` (default `0` = disabled): a bounded pause between
`provisionQuoteEnrollment` and `submitAttestation`, in both the startup path and
`runSupervisedRound` of `cmd/node-agent/main.go`. The zero default preserves
local/single-process behaviour; a cross-host deployment sets it to cover its
replication latency. Here it was set to `3000` ms.

`TestEnrollmentSettleDelay` pins the contract (unset / positive / non-positive /
unparsable).

## Setup

- Host A control plane up via the repo's `docker-compose.full.yml` plus a local
  XMSS lab overlay; the orchestrator serves the CA-signed leaf (SAN includes
  `IP:10.0.0.87`) after the stale `:8080` listeners were killed.
- Host B agents created from `mohawk/node-agent:local` (rebuilt from the fixed
  source) with `MOHAWK_TPM_IDENTITY_SIG_MODE=xmss`,
  `MOHAWK_TPM_IDENTITY_STATE_DIR=/identity-state` (bind-mounted to a host dir),
  `MOHAWK_ENROLLMENT_SETTLE_MS=3000`, per-replica cert/key from the pool,
  `ORCHESTRATOR_URL=https://10.0.0.87:8080`.
- Shared identity store replicated B->A by a persistent `rsync` loop (~1 s).

## Results

| Signal | Value |
|---|---|
| node-agents healthy | **8 / 8** |
| `mohawk_tpm_verifications_total{result="success"}` | advancing (59 at the clean snapshot) |
| `mohawk_tpm_verifications_total{result="failure"}` | absent (0 since the replay mark was reset) |
| cross-host KEX in agent logs | `negotiated_kex="x25519-mlkem768-hybrid"` (76 occurrences) |
| agents initialised with zk-SNARK verifier | **8 / 8** |
| enrollment records (B / A) | 79 / 80 (in sync) |

## Concurrency ceiling (matches the documented gate)

`docs/LAN_MULTIHOST_TEST_PLAN.md` records that Host A's published libp2p port
4101 accepted only **8 concurrent agent connections** (a Windows Docker Desktop
port-forwarding ceiling, not a code defect). This run is at that documented
ceiling; it is **not** evidence that 9+ concurrent agents complete the handshake.

## Known residual (not fixed here)

The orchestrator's XMSS replay high-water mark (`xmssSeenIndex`, `internal/tpm/tpm.go`)
is **in-memory**. When agents restart (index resets to 0) while the orchestrator
does not, the first post-restart index is rejected as `replay index 0 <= N` until
the orchestrator is restarted too. The durable remedy is `MOHAWK_TPM_XMSS_STATE_DIR`
on the agents (persist the signer index) and/or persisting the orchestrator's mark;
neither is included in this change.

## What this does and does not establish

- **Establishes:** real cross-host XMSS enrollment + attestation verification on
  two physical hosts at the documented 8-connection ceiling, with the shared
  identity store replicated over the LAN.
- **Does not establish:** a WAN/multi-region/10M-node result; anything above the
  8-concurrent-connection ceiling; model accuracy (gradients are synthetic); a
  trusted setup; or a Byzantine threshold.
