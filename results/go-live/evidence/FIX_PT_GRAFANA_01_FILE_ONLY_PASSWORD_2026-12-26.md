# PT-GRAFANA-01 fix record — file-only Grafana admin password

Date: 2026-12-26 · Base: `9cbbcecff` (the F-1 compose fix) · 13 files changed.

Closes pentest finding **PT-GRAFANA-01 (medium)** from
`results/go-live/evidence/pentest-2026-12-26/`, which the 2026-12-26 retest
(PR #770) carried as a residual.

## Before

Pentest row:

```
| PT-CON-grafana | grafana | container hardening | medium | fail | secret-shaped env vars: ['GF_SECURITY_ADMIN_PASSWORD'] |
```

The compose supported a file-based password but kept the plaintext env var as the
required default and chose between the two with an `entrypoint` override:

```yaml
    entrypoint: ["/bin/sh","-c","if [ -s /run/secrets/grafana_admin_password ]; then unset GF_SECURITY_ADMIN_PASSWORD; else unset GF_SECURITY_ADMIN_PASSWORD__FILE; fi; exec /run.sh"]
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_ADMIN_PASSWORD:?Set GRAFANA_ADMIN_PASSWORD in your .env file}
      - GF_SECURITY_ADMIN_PASSWORD__FILE=/run/secrets/grafana_admin_password
```

Three consequences, all observed on this host:

1. **The finding itself.** `docker inspect grafana` kept a plaintext admin
   password in `Config.Env`; the probe reads exactly that.
2. **Two sources of truth that had diverged.** The live password was the secret
   file's value (sha256 prefix `88315f48…`; `/api/user` → 200) while the value in
   `.env` (`3fc0eb9e…`) returned **401** — so the credential the quickstart
   pointed at was the wrong one. Both were on disk; nothing said which won.
3. **A dangling instruction.** `docs/PENTEST_INFRA_HARDENING.md` told the operator
   to `cp runtime-secrets/grafana_admin_password.example …`; no such `.example`
   file exists in the tree.

## Change

**`docker-compose.yml`** — grafana is file-only:

- `entrypoint` override removed (Grafana's own `/run.sh` handles `__FILE`);
- `GF_SECURITY_ADMIN_PASSWORD` removed; `GF_SECURITY_ADMIN_PASSWORD__FILE` kept,
  with the compose secret `grafana_admin_password` → `runtime-secrets/grafana_admin_password`.

**`docker-compose.phase3-staging.yml`** — the same treatment for `grafana-phase3`
(service-level `secrets:` + a top-level `secrets:` block). Its `GF_SECURITY_ADMIN_PASSWORD`
requirement is gone too, so no compose file in the repo needs the env var.

**`scripts/genesis-launch.sh`** — runs `bash scripts/ensure_runtime_secrets.sh`
before any compose command. That script already generated the password file
idempotently (32-byte URL-safe token, mode 0644 for the non-root Grafana uid), and
the compose `secrets:` file form is materialised at `up` time, so generating it
first is what makes a clean checkout start without a manual `cp`. The script no
longer injects a password into `.env`, and its bootstrap of the ops-assistant
Grafana API token now reads the admin password from the secret file instead of
`.env`.

**Seven workflows** (`build-test`, `byzantine-forensics-weekly`,
`full-validation-scheduled-deep`, `mainnet-chaos-gate`, `mainnet-readiness-gate`,
`weekly-readiness-digest`, `monitoring-smoke-gate`) — the job-level
`GRAFANA_ADMIN_PASSWORD: ci-runner-not-a-real-secret` placeholder existed only to
satisfy the deleted `:?` requirement and is removed. `monitoring-smoke-gate`
already authenticates with the file's value; its comment is corrected.

**`.env.example`**, **`docs/PENTEST_INFRA_HARDENING.md`**,
**`docs/guides/GETTING_STARTED.md`** — describe the file-only flow and how to
rotate the password.

## Verification

| Check | Result |
|---|---|
| `docker compose config` (base) | exit 0 |
| `docker compose -f docker-compose.phase3-staging.yml config` | exit 0 |
| `docker compose -f docker-compose.yml -f docker-compose.full.yml config` | exit 0 |
| `bash -n scripts/genesis-launch.sh` | OK |
| `python3 scripts/ci/check_workflow_action_pins.py` | PASS (parses every workflow) |
| YAML parse of the 7 edited workflows | OK; only `FORCE_JAVASCRIPT_ACTIONS_TO_NODE24` / `GOTOOLCHAIN` remain in `env` |
| `bash scripts/genesis-launch.sh --all-nodes` (the documented entry point) | completes; grafana healthy; closing hint now reads "password in runtime-secrets/grafana_admin_password" |
| `docker inspect grafana` env names matching secret/password/token | `GF_SECURITY_ADMIN_PASSWORD__FILE` only |
| `docker inspect grafana` entrypoint | `["/run.sh"]` (override gone) |
| Login with the secret file's value | `/api/user` → 200; `/api/search?type=dash-db` → 200 |
| All long-running services after recreate | grafana, ops-assistant, orchestrator, federated-router, node-agent-1/2/3 all `Up (healthy)` |
| `python3 scripts/security_pentest_smoke.py` | **5 medium** (was 6); the `PT-CON-grafana` row is gone |

Remaining medium findings after the fix, all out of scope here (PT-ROOT-01 /
container hardening, not the Grafana credential): `federated-router`, `ipfs`,
`pyapi-metrics-exporter`, `tpm-metrics` run as root, and `ops-assistant` runs as
root and carries `GRAFANA_API_TOKEN` in its environment — the same class of
finding as this one and the reason the ops-assistant token should be moved to a
file when the root-image work lands.

## Residual and not verified

- The `grafana-phase3` service was **config-validated only**; that stack was not
  brought up, so its login was not exercised. The change is the same edit as the
  base file's, on the same mechanism.
- The local `.env` on this host had its stale `GRAFANA_ADMIN_PASSWORD` line
  replaced with a pointer comment. `.env` is git-ignored, so that cleanup is not
  part of this change; any other checkout still carrying the old value is
  unaffected because nothing reads it any more.
- `GF_SECURITY_ADMIN_PASSWORD__FILE` remains in the container environment by
  design (it names the file, not the secret) and the pentest's `_FILE` exemption
  is what keeps it out of the finding.
- Not verified: hardware TPM, external pentest, Kind 100/300/500 — unchanged from
  the 2026-12-26 retest record.
