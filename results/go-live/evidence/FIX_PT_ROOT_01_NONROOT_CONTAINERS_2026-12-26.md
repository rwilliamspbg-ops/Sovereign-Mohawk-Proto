# PT-ROOT-01 fix record — every compose service runs as a non-root user

Date: 2026-12-26 · Base: `e1a0c7543` (`main` after #772) · 9 files changed.

Closes pentest finding **PT-ROOT-01 (medium)** — the last open row of the
2026-12-26 pentest — and a live defect it exposed in the ops-assistant
credential path.

## Before

Five medium findings, all `container hardening` / `runs as root` from
`scripts/security_pentest_smoke.py` (`if not cfg.get("User"): problems.append("runs as root")`):

```
| PT-CON-federated-router       | runs as root |
| PT-CON-ipfs                   | runs as root |
| PT-CON-ops-assistant          | runs as root; secret-shaped env vars: ['GRAFANA_API_TOKEN'] |
| PT-CON-pyapi-metrics-exporter | runs as root |
| PT-CON-tpm-metrics            | runs as root |
```

`node-agent-1/2/3`, `orchestrator` and the shard replicas were already uid 10001;
`grafana` (472), `prometheus` and `alertmanager` (nobody) were already non-root.

## Root cause — three different shapes of the same problem

1. **`federated-router`, `tpm-metrics`, `pyapi-metrics-exporter` were not
   "third-party images" at all.** They are repo code started as
   `command: ["go","run","./cmd/…"]` on a stock `golang:1.26.6-alpine` with the
   whole repository bind-mounted at `/workspace`, so the container had to be root
   to compile and to write the Go build/module caches. None of them had a
   Dockerfile.
2. **`ipfs`** (`ipfs/kubo:v0.28.0`) declares no user, so the container starts as
   root; its entrypoint then re-execs itself through `gosu ipfs`
   (`if [ "$(id -u)" -eq 0 ]; then … exec gosu "$user" "$0" "$@"`). The daemon
   was already uid 1000 — but a root phase existed, and `Config.User` was empty.
3. **`ops-assistant`** ran as root (`FROM node:20-alpine` with no `USER`) and got
   its Grafana token through `GRAFANA_API_TOKEN=${GRAFANA_API_TOKEN}` in
   `environment:`, i.e. readable from `docker inspect`.

## Change

- **New `cmd/tpm-metrics/Dockerfile`, `cmd/pyapi-metrics-exporter/Dockerfile`,
  `cmd/federated-router/Dockerfile`** — multi-stage `golang:1.27.4-alpine` →
  `alpine`, `CGO_ENABLED=0` static build, `adduser -D -u 10001 app` + `USER 10001`,
  modelled on `cmd/node-agent/Dockerfile`. `docker-compose.yml` uses `build:`
  for those three services and no longer mounts the repository into them.
- **`ipfs`**: `user: "1000:1000"` — the uid its entrypoint already dropped to and
  that owns the `ipfs-data` volume. This removes the root phase entirely.
- **`ops-assistant`**: `USER 10001` in `web/ops-assistant/Dockerfile`, and the
  `GRAFANA_API_TOKEN` environment variable is gone. The server already reads
  `/run/secrets/grafana_api_token` first (`web/ops-assistant/server/auth-manager.ts`),
  which compose mounts from `runtime-secrets/`; `genesis-launch.sh` now writes the
  real bootstrapped service-account token into that file.
- **`.gitignore`**: `!cmd/federated-router/` added before
  `!cmd/federated-router/Dockerfile`. The bare `federated-router` pattern matches
  the *directory*, and git cannot re-include a file whose parent directory is
  excluded, so the pre-existing `!cmd/federated-router/security_headers_test.go`
  negation was never effective.
- **`scripts/ensure_runtime_secrets.sh`**: `grafana_api_token` is written 0644
  (uid 10001 must read it through `/run/secrets`), and every generated secret is
  now written with a **bare LF**.

## Two defects this work uncovered

**CRLF in generated secrets (why the token bootstrap was failing).** The
generated secrets were written with `python3 -c 'print(...)'`, and python's
text-mode stdout translates `\n` to `\r\n` on Windows. `grafana_admin_password`
therefore held 43 characters + CR + LF, Grafana read that (CR included) through
`GF_SECURITY_ADMIN_PASSWORD__FILE`, and every reader that strips the CR
(`genesis-launch.sh`'s `tr -d '\r\n'`, the smoke gate's `.strip()`) computed a
different value — so the bootstrap's `POST /api/serviceaccounts` returned **401**
and no token was ever created. Fixed with a binary write
(`sys.stdout.buffer.write(... + b"\n")`), which cannot be translated.

**The bootstrap was not idempotent.** Grafana answers **409** for a duplicate
service-account name, so a second `genesis-launch.sh` run got no id back and
skipped token creation silently. It now falls back to
`GET /api/serviceaccounts/search?query=…` and reuses the existing account.

A related live defect is fixed as a side effect: the mounted
`/run/secrets/grafana_api_token` held the `ensure_runtime_secrets.sh` placeholder
while the real token sat in `.env`. Because the server prefers the file,
ops-assistant's Grafana integration had been running on a bogus credential —
its `[AuthManager] ✓ Credentials validated successfully` line did not catch it.
It now holds a real `glsa_…` token and authenticates.

## Verification

| Check | Result |
|---|---|
| `docker inspect <c> --format '{{.Config.User}}'` for every running container | all non-empty: `10001` (router, tpm-metrics, pyapi-metrics-exporter, ops-assistant, node-agents, orchestrator, shards), `1000:1000` (ipfs), `472` (grafana), `nobody` (prometheus, alertmanager) |
| `tpm-metrics:9102/metrics`, `pyapi-metrics-exporter:9104/metrics` | 200 |
| `federated-router` | healthy; **0** `publish deferred` lines from all three node agents; `data/router/provenance.json` written and growing as uid 10001 |
| node agents | `Gradient: sent round=155 … accepted=true` — the stack aggregates continuously across the recreations |
| `ipfs` | healthy; `ipfs id` answers |
| `ops-assistant` | healthy; `[AuthManager] ✓ Loaded Grafana token from secrets`, `✓ Credentials validated successfully`; `GET /api/search?type=dash-db` with the token → **200, 14 dashboards** |
| Prometheus targets | `federated-router`, `ops-assistant`, `orchestrator`, `pyapi-exporter`, `tpm-metrics`, 3 node-agents all **up** |
| `docker compose config` (base, phase3-staging, base+full override) | exit 0 |
| `bash -n` on both changed scripts; `check_workflow_action_pins.py` | OK / PASS |
| `python3 scripts/security_pentest_smoke.py` | **0 critical / 0 high / 0 medium / 0 low** — `failures by severity: {}` |

Pentest progression: `1/9/3` (pre-remediation) → `0/5/0` (partially-up-stack capture)
→ `0/6/0` (fully up, #770) → `0/5/0` (#772) → **`0/0/0`**.

`docker-compose.full.yml` extends all five services from the base file, so the
swarm path inherits the change; `docker-compose.phase3-staging.yml`'s services
were already non-root (orchestrator image, upstream prometheus/grafana).

## Operator-visible consequences

- **The Grafana admin password was regenerated** while clearing the CRLF
  contamination. Re-read it from `runtime-secrets/grafana_admin_password`
  (43 characters, single line) and use `admin` to log in at
  http://localhost:3000.
- **A Grafana brute-force lockout is easy to trip while debugging.** After a few
  failed probes Grafana blocks the admin user for 5 minutes, and every request
  then returns 401 *with the correct password*, which reads exactly like a wrong
  credential. Check `docker logs grafana | grep "temporarily blocked"` before
  concluding a password is wrong.

## Residual and not verified

- Prometheus has a stale `node-agent` (singular) scrape target that is
  permanently down; it is not a container in this stack and is unrelated to this
  change (separate cleanup).
- Compose logs `secrets.grafana_admin_password.mode: mode is not supported outside
  Swarm mode and will be ignored` — pre-existing; host file permissions govern.
- `MOHAWK_STATE_DIR` is still unset for the node agents (round state in `/tmp`) —
  unchanged from the F-1 record.
- `docker-compose.phase3-staging.yml` was config-validated only; that stack was
  not brought up.
- Not verified: hardware TPM, external pentest, Kind 100/300/500 — unchanged from
  the 2026-12-26 retest record.
