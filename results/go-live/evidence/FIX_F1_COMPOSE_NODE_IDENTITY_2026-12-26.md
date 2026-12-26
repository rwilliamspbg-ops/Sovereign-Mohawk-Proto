# F-1 fix record — compose node-agent identity and verifier state

Date: 2026-12-26 · Revision: `349e1794f` + this change · File changed:
`docker-compose.yml` only (40 insertions, 9 deletions).

Fixes finding **F-1** of the 2026-12-26 full retest (recorded in PR #770 as
`results/go-live/evidence/RETEST_FULL_2026-12-26.md`): the `docker compose up`
stack's `node-agent-1/2/3` could not attest and crash-looped, so the stack never
aggregated.

## Before

Every ~60s, all three agents, exit 1:

```
attestation verification failed node=node-1 backend=software reason=verification_failed
err="certificate identity \"node-agent\" (also [node-agent]) does not match node ID \"node-1\""
Critical Failure: Local TPM verification failed
```

`node-agent-1/2/3` all mounted the same `runtime-secrets/mohawk_tpm_client_cert.pem`
(CN `node-agent`) while setting `NODE_ID=node-1|node-2|node-3`.

## Root cause — three defects, one shared state model

The node agent, the orchestrator and the federated router verify attestation in
**three separate processes**, so the identity material has to be arranged for
that:

1. **Issuer identity.** The agent requires the certificate identity to equal the
   node ID and fails closed otherwise. One shared certificate for three node IDs
   cannot satisfy that. The per-replica pool that `runtime-secrets-init` already
   generates (`node-agent-certs/mohawk_tpm_client_N_*.pem`, CN `node-agent-N`,
   128 replicas by default) was never used by the base compose file.
2. **Enrollment records.** `cmd/orchestrator/workers.go` and
   `cmd/federated-router/main.go` call `tpm.CheckEnrollmentProvisioned`, which is
   read-only by design: *"the verifier never derives the record from the quote:
   that would accept a substituted XMSS key/signature."* The record is written by
   the issuer (`cmd/node-agent/main.go` `provisionQuoteEnrollment` →
   `tpm.ProvisionEnrollmentFromQuote`) into `MOHAWK_TPM_IDENTITY_STATE_DIR`, and
   `provisionQuoteEnrollment` itself refuses to proceed for a cross-process node
   without that directory:
   *"cross-process attestation configured but MOHAWK_TPM_IDENTITY_STATE_DIR is
   not set"*. The orchestrator already mounted
   `runtime-secrets/node-agent-state`, but the agents mounted nothing and set
   neither state-dir variable — and the router had neither either.
3. **Replay watermarks.** `internal/tpm/keylifecycle.go` `xmssWatermarkPath`
   documents the trap: *"The verifier's replay watermark must be separate from
   the shared issuer/enrollment state: the issuer (agent) also keeps a local
   watermark there, and reading that as the verifier's would reject the first
   quote as a replay. `MOHAWK_TPM_REPLAY_WATERMARK_DIR` overrides the directory
   for verifiers; when unset, the identity state dir is used."* With it unset,
   the orchestrator and the router also shared one watermark per node, so the
   router rejected a quote the orchestrator had already consumed:

   ```
   attestation verification failed node=node-agent-1 backend=software reason=quote_replay
   err="attestation quote replay rejected (signature index not advancing): node=node-agent-1 replay index 49 <= 49"
   ```

## Change (`docker-compose.yml`)

`node-agent-1/2/3` (each, per replica index N):

- `hostname: node-agent-N` and `NODE_ID=node-agent-N` (certificate identity == node ID).
- `MOHAWK_TPM_CERT_FILE`/`MOHAWK_TPM_KEY_FILE` now point at the per-replica pool
  `runtime-secrets/node-agent-certs/mohawk_tpm_client_N_{cert,key}.pem`.
- `MOHAWK_TPM_IDENTITY_STATE_DIR=/var/lib/mohawk/node-agent-state` and
  `MOHAWK_TPM_XMSS_STATE_DIR=/var/lib/mohawk/xmss-state`, with both directories
  bind-mounted — the same directories the orchestrator already mounts, so the
  enrollment records the agent provisions are visible to both verifiers, and the
  XMSS key epoch/index survives a restart.

`federated-router`:

- the same two state dirs and bind mounts (it verifies quotes in its own process),
- `MOHAWK_TPM_REPLAY_WATERMARK_DIR=/var/lib/mohawk/router/replay-watermark`
  (inside its existing `data/router` volume).

`orchestrator`:

- `MOHAWK_TPM_REPLAY_WATERMARK_DIR=/var/lib/mohawk/orchestrator-state/replay-watermark`
  (inside its existing `data/orchestrator-state` volume), so each verifier keeps
  its own watermark instead of reading the issuer's from the shared identity store.

This mirrors the pattern `docker-compose.full.yml` already uses for the swarm
path (per-replica certs selected from `${HOSTNAME##*-}`, `NODE_ID=${HOSTNAME}`,
shared state mounts); the base compose file for `docker compose up` had not
received it.

## Verification (same host, full stack up)

```
node-agent-1  Gradient: sent round=1 ... accepted=false reason="stale_or_duplicate_round"   <- documented round-1 duplicate retry
node-agent-1  Gradient: sent round=2 ... accepted=true
node-agent-1  Gradient: sent round=3 ... accepted=true
node-agent-1  Gradient: sent round=4 ... accepted=true
node-agent-1  Gradient: sent round=5 ... accepted=true
node-agent-2  ... rounds 2-5 accepted=true
node-agent-3  ... rounds 2-5 accepted=true

docker compose ps:  node-agent-1/2/3, orchestrator, federated-router all "Up (healthy)"
federated-router:   0 "rejected" / "publish error" lines (previously every publish was a 400)
orchestrator:       mohawk_tpm_verifications_total{result="success"} 15
```

Evidence of the durable shared store, in the directories the orchestrator also
mounts: `runtime-secrets/node-agent-state/6e6f64652d6167656e742d31-<idx>.identity`
(`6e6f64652d6167656e742d31` = hex `node-agent-1`) and
`runtime-secrets/xmss-state/6e6f64652d6167656e742d31.xmss-index`.

Pentest smoke re-run with the fixed stack: **6 medium / 0 high / 0 critical /
0 low — unchanged** from the pre-fix capture, i.e. the change adds no finding and
removes none (the agents already ran as uid 10001).

Clean-start note: a durable orchestrator round state that is ahead of a restarted
agent makes the agent's early rounds `stale_or_duplicate_round`. Clear
`data/orchestrator-state/replay-state.json` (and the two new watermark
directories) when resetting agent state, then recreate the orchestrator and the
router before the agents — the same ordering rule as the LAN testbed.

## Residual and not verified

- `MOHAWK_STATE_DIR` is still unset for the agents, so their round state lives in
  `/tmp` and is lost on container replacement (the agent logs a WARNING). Not
  changed here: it is a durability nicety, not part of the identity defect.
- The orchestrator's environment still carries duplicate
  `MOHAWK_TPM_IDENTITY_STATE_DIR` / `MOHAWK_TPM_XMSS_STATE_DIR` keys (pre-existing;
  identical values, so benign — `docker compose config` resolves them
  consistently).
- Not verified here: hardware TPM attestation (this is `backend=software`,
  `hasHardwareTPMBuild()=false`), an external pentest, the 100/300/500 Kind tiers,
  and the swarm path in `docker-compose.full.yml` (unchanged by this fix).
- Pitfall for the next evidence commit: `go test ./...` **regenerates** the
  adversarial artifacts under `results/go-live/evidence/adversarial-2026-12-26/`
  (fresh `generated_at` and a fresh gnark proof hash), so a test run started after
  a commit dirties the tree with timestamp-only churn. Revert it or commit it
  deliberately; do not let it ride along with an unrelated change.
