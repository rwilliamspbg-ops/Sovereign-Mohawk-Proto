# Secrets Handling

Rules for generating, storing, and rotating runtime secrets.

## Sources

- `runtime-secrets/` holds local development secrets (TPM CA cert/key, client
  certificate, `mohawk_api_token`). It is local state, not a production secret
  store.
- Production should use a managed secret store (Vault, Kubernetes Secrets with
  encryption at rest, or the cloud provider's secret manager) injected into the
  orchestrator/node pods.

## Permissions

- Private keys and tokens: `0600` (owner read/write) where the runtime requires
  file-based secrets.
- Certificates: `0444`/`0440` as appropriate; private keys never group/world
  readable.
- The DP ledger file must be writable only by the aggregator user (e.g. `0600`)
  because it contains privacy-budget state.

## Rotation

- `mohawk_api_token` / `FL_AGGREGATOR_AUTH_TOKEN`: rotate on a schedule and on
  any suspected exposure; update the consuming deployment and restart.
- TPM CA key: controlled rotation with re-enrollment (see `KEY_MANAGEMENT.md`).
- DP ledger: not a rotation token; back up and preserve integrity, and treat
  corruption as an incident.

## Never

- Do not commit secrets, private keys, or token files.
- Do not log secret values; redact them in error messages and traces.
- Do not reuse the development `runtime-secrets/` material in production.

## Related

- `scripts/genesis-launch.sh` and `runtime-secrets-init` for local bootstrap.
- `docs/security/KEY_MANAGEMENT.md` for rotation policy.
