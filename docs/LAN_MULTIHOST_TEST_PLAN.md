# Two-host LAN test plan (Zenbook Host A + Desk-Mini Host B)

**Scope.** This plan produces the repo's first real cross-host LAN evidence for
transport, registration, gradient submission, live Multi-Krum decisions and
resource/latency behaviour. It is not a WAN, multi-region or 10M-node test, and
it does **not** validate the formal probability bounds, the selection-bias
hypothesis β, or a trusted setup. See "What this does not establish" below.

## Hosts and current measured state (2026-11-28)

| | Host A (orchestrator) | Host B (agents only) |
| :--- | :--- | :--- |
| Machine | Windows 11 Zenbook, 32 GB host RAM | Ubuntu Desk-Mini, 14 GiB RAM |
| LAN IPv4 | `10.0.0.87/24` (Wi-Fi) | `10.0.0.29/24` (wlp0s20f3) |
| Docker | 29.9.3 / Compose v5.7.1 | 29.8.0 / Compose v5.8.1 |
| Docker VM memory | **3.879 GiB total** (`docker info`) | native host, ~12 GiB available |
| Containers | none running | none running |
| TPM | not probed here | `/dev/tpm0`, `/dev/tpmrm0` present |

Measured link: A→B ICMP min/avg/max 9/33/58 ms; A→B TCP:22 p50 31.1 ms,
p95 50.3 ms (20 connects). B→A ICMP min/avg/max 7.3/18.5/29.8 ms; B→A TCP to
a temporary port 9999 p50 11.1 ms, p95 27.8 ms. Wi-Fi is the dominant latency
term; quote `gradient_submit` as network-inflated, not compute.

Raw numbers and commands: [`LAN_MULTIHOST_READINESS_2026-11-28.md`](LAN_MULTIHOST_READINESS_2026-11-28.md).

**Observed 2026-11-29:** Host A's published libp2p port 4101 accepted only 8
concurrent agent connections. Phase 1 (10 agents) succeeded because submissions
are staggered; simultaneous scale-up to 25 left 17 agents unable to complete the
libp2p security handshake. Treat this as a go/no-go gate for Phase 2+: either move
the orchestrator off Windows Docker Desktop port forwarding or verify the ceiling
has been raised. Do not scale past 10 without this check.
## Go / no-go before Phase 1

1. **Docker VM memory.** 3.879 GiB is below the project's k8s evidence profile
   (13.46 GiB). Either raise it in `%USERPROFILE%\.wslconfig`:
   ```ini
   [wsl2]
   networkingMode=mirrored
   memory=8GB
   processors=4
   ```
   then `wsl --shutdown` and restart Docker Desktop (Host A), **or** cap the
   first live run at Phase 1 (10 agents) with a trimmed compose overlay. Do not
   change the host config without the operator's approval.
2. **Image identity.** Same tags have different IDs on the two hosts:
   orchestrator `13aa5a52…` (A) vs `6f37a6eb…` (B), agent `1c6afed2…` (A) vs
   `188bda41…` (B). Before agents dial in, export from A, ship to B, load and
   retag to the exact A IDs:
   ```bash
   # Host A
   mkdir -p /c/lan-artifacts/images
   docker save sovereign-mohawk-proto-orchestrator:latest sovereign-mohawk-proto-node-agent-1:latest \
     -o /c/lan-artifacts/images/lan-images.tar
   scp /c/lan-artifacts/images/lan-images.tar ryan@10.0.0.29:/home/ryan/lan-artifacts/images/
   # Host B
   docker load -i /home/ryan/lan-artifacts/images/lan-images.tar
   docker image inspect --format '{{.Id}}' sovereign-mohawk-proto-orchestrator:latest
   ```
   Compare IDs; retag with `docker tag <id> <name>:latest` if they differ.
3. **Certificate SAN.** The auto-generated orchestrator leaf only carries
   `DNS:orchestrator,DNS:localhost,IP:127.0.0.1`; a remote agent dialling
   `10.0.0.87` fails hostname verification. Re-sign against the existing CA
   with `IP:10.0.0.87` using the recipe in the repo's LAN testbed reference;
   do not rotate the CA (client leaves stay valid).

## Phase 0 — shared secrets (Host A, then copy to Host B)

```bash
# Host A, OUT_DIR must be absolute and outside the tracked checkout
MOHAWK_TPM_CLIENT_CERT_POOL_SIZE=64 \
OUT_DIR=/c/lan-artifacts/certs \
bash deploy/kubernetes/scale-test/generate-cert-pool.sh
# re-sign orchestrator leaf with SAN incl. IP:10.0.0.87 (see LAN testbed reference)
scp -r /c/lan-artifacts/certs ryan@10.0.0.29:/home/ryan/lan-artifacts/certs
# Host B: chmod 0700 dir, 0600 keys
```

Every replica needs a unique client cert index and a unique metrics port;
host-network agents collide on `:9100` otherwise.

## Phase 1 — connectivity: 5 on A + 5 on B = 10

```bash
# Host A: reduced control plane only
docker compose -f docker-compose.yml -f docker-compose.lan.yml up -d --no-deps \
  orchestrator federated-router prometheus grafana alertmanager
# Host B (agents only, no orchestrator, no localhost target)
docker compose -f docker-compose.lan-agents.yml up -d --scale node-agent=5
```

Agent minima (Host B) — all concrete, no localhost:
```yaml
environment:
  MOHAWK_ROUTER_URL: http://10.0.0.87:8087
  MOHAWK_RELAY_ADDRS: /ip4/10.0.0.87/tcp/4101
  MOHAWK_NODE_METRICS_ADDR: ":910${REPLICA_INDEX}"
  MOHAWK_GRADIENT_MODE: seeded
  MOHAWK_TOTAL_NODES: 10
  MOHAWK_LIBP2P_PORT: 40${REPLICA_INDEX}
```
Orchestrator (Host A) must advertise
`MOHAWK_LIBP2P_ANNOUNCE_ADDRS=/ip4/10.0.0.87/tcp/4101`.

## Phase 2 — stable rounds: 15 on A + 10 on B = 25

Scale gradually: `--scale node-agent=15` on A, `=10` on B. Do not jump to the
final count. Verify before advancing (below).

## Phase 3 — main evidence: 30 on A + 20 on B = 50

Only after Phase 2 is clean for a continuous 30-minute window. Record p50/p95
per host; keep ≤12 GiB available on B and watch Docker Desktop VM memory on A.

## Phase 4 — optional stress: higher counts only after Phase 3

Aggressive band is 80–120 total; do not exceed ~150 without careful monitoring.
Windows Docker Desktop I/O becomes the first ceiling, not agent RSS.

## Verification checklist (every phase, before advancing)

```bash
# Host B (Windows curl cannot present separate PEM cert/key; use B's curl)
curl --cacert certs/mohawk_tpm_ca_cert.pem \
     --cert certs/node-agent-certs/mohawk_tpm_client_1_cert.pem \
     --key  certs/node-agent-certs/mohawk_tpm_client_1_key.pem \
     https://10.0.0.87:8080/health
# Host A: live FL decision counters
docker exec orchestrator wget -qO- http://localhost:9091/metrics | \
  grep -E 'mohawk_orchestrator_gradients_received_total|mohawk_orchestrator_last_round|mohawk_orchestrator_multikrum_'
# Both hosts: agent logs
docker logs <agent> 2>&1 | grep -E 'transport KEX mode|zk-SNARK verifier|Theorem 5 Verification Status|accepted=true'
# Both hosts: resource usage
docker stats --no-stream --format 'table {{.Name}}\t{{.MemUsage}}\t{{.CPUPerc}}'
```

Pass criteria: all agents registered; mTLS from both hosts; gradient submission
from both hosts; metrics show activity from both IPs; latency p50/p95 recorded
separately for A- and B-hosted agents.

## Measurements to record

- `gradient_submit` histogram from each agent's `http://localhost:91xx/metrics`
  (`mohawk_accelerator_op_latency_ms_{sum,count}`, label
  `operation="gradient_submit"`).
- TPM quote/verification counters, proof verification successes/failures.
- `docker stats` snapshots, `free -h` on B, Docker VM memory on A.
- TCP/UDP RTT baseline in both directions (Python probes; raw arrays archived).
- Continuous-round stability for ≥30–60 minutes, plus one intentional agent
  restart and one host disruption with recovery notes.
- For a Byzantine decision test: one `MOHAWK_GRADIENT_MODE=byzantine` agent,
  `MOHAWK_LIVE_BATCH_SIZE=n`, `MOHAWK_LIVE_MULTIKRUM_M=n-1`; otherwise honest
  nodes are dropped simply for being outside the batch. Synthetic gradients
  validate the live decision path, not model accuracy under attack.

The shipped compose/helm defaults set `MOHAWK_LIVE_MULTIKRUM_F=3` (M=0, i.e.
n-f-2) and point `MOHAWK_ORCH_STATE_DIR` at a persisted volume so replay state
survives restarts. With `MOHAWK_LIVE_MULTIKRUM_F<=0` the orchestrator rejects
submissions (`accepted=false`) instead of acking unaggregated gradients, so
these measurements require f>0 to be set explicitly.

## Evidence publication

Write `results/go-live/evidence/lan_multihost_<YYYY-MM-DD>.md` plus raw JSONL
logs (outside the tracked checkout until curated), following the format of
`results/go-live/evidence/k8s_scale_deployment_test_2026-08-10.md`: exact
commands, IPs, node counts per host, latency numbers, resource usage, hardware,
commit hash, seeds, and a "What this does and does not establish" section.
State plainly that this is the **first real multi-host LAN evidence**; previous
scale results were single-host.

## What this does not establish

- No 55.5% hierarchical BFT guarantee: deterministic composition is disproven
  (matrix row 1); the Chernoff bound holds only under an idealized i.i.d.
  committee model, and no production committee assignment exists (row 48,
  `docs/COMMITTEE_SELECTION_AUDIT.md`).
- No selection-bias β is supplied by this run; row 43 remains conditional
  (`docs/MULTIKRUM_SELECTION_BIAS_OBSTRUCTION.md`).
- No real trusted setup: provenance is `single_party_dev`, fail-closed in
  production (matrix row 5, PR #460).
- No Go↔Lean machine-checked equality: every correspondence is empirical.

Highest-leverage research next step remains the PMF-level committee-sampler
model with hypergeometric tails from `powersetCard` counting. It is a separate
formal task and would still not describe the deployed path until a real
committee assignment exists; this LAN run does not create one.
