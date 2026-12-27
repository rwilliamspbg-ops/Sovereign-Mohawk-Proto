#!/usr/bin/env bash
# Create gitignored runtime secrets for local and CI stack starts.
# Idempotent: existing files are left untouched. Used by the smoke/chaos/readiness
# workflows and scripts/verify_gap_remediation.sh so a clean checkout does not fail
# on runtime-secrets/grafana_admin_password (docker-compose.yml is the base and
# already references that secret).
set -euo pipefail

base="${1:-runtime-secrets}"
mkdir -p "$base"

# Write generated secrets with a bare LF, never CRLF: python's text-mode stdout
# translates "\n" to "\r\n" on Windows, which made the file's content (and so
# the value Grafana read through GF_SECURITY_ADMIN_PASSWORD__FILE) disagree with
# every reader that strips the CR. A binary write cannot be translated.
hex_token() {
  python3 -c 'import secrets, sys; sys.stdout.buffer.write(secrets.token_hex(int(sys.argv[1])).encode() + b"\n")' "$1"
}

if [ ! -s "$base/mohawk_api_token" ]; then
  hex_token 24 > "$base/mohawk_api_token"
  # 0644: the orchestrator/node-agent run as uid 10001 and must read this
  # bind-mounted file; 0600 owned by the runner caused exit/crash-loops in CI.
  chmod 644 "$base/mohawk_api_token"
fi

if [ ! -s "$base/grafana_admin_password" ]; then
  python3 -c 'import secrets, sys; sys.stdout.buffer.write(secrets.token_urlsafe(32).encode() + b"\n")' > "$base/grafana_admin_password"
  # 0644: the compose secret is mounted into Grafana (uid 472); 0600 owned by
  # the runner/user causes "Permission denied" and a crash-loop in CI.
  chmod 644 "$base/grafana_admin_password"
fi

if [ ! -s "$base/grafana_api_token" ]; then
  # Placeholder only: genesis-launch.sh replaces it with a real Grafana
  # service-account token (recognised by its `glsa_` prefix) once Grafana is up.
  hex_token 24 > "$base/grafana_api_token"
  # 0644: ops-assistant runs as uid 10001 (PT-ROOT-01) and reads this through
  # /run/secrets; 0600 owned by the runner/user is unreadable to it.
  chmod 644 "$base/grafana_api_token"
fi

if [ ! -s "$base/mohawk_tpm_ca_cert.pem" ] || [ ! -s "$base/mohawk_tpm_ca_key.pem" ]; then
  openssl req -x509 -newkey rsa:3072 \
    -keyout "$base/mohawk_tpm_ca_key.pem" \
    -out "$base/mohawk_tpm_ca_cert.pem" \
    -sha256 -days 365 -nodes \
    -subj "/CN=Sovereign-Mohawk TPM Root/O=Sovereign-Mohawk" >/dev/null 2>&1
  chmod 600 "$base/mohawk_tpm_ca_key.pem"
fi

# Bind-mounted state dirs must be writable by the non-root container users
# (orchestrator/node-agent run as uid 10001). A CI checkout is owned by the
# runner, so those mounts are not writable and the containers exit/restart.
root_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
mkdir -p "$root_dir/data/utility-ledger" "$root_dir/data/orchestrator-state" \
         "$base/node-agent-state" "$base/xmss-state"
chmod -R 0777 "$root_dir/data" "$base/node-agent-state" "$base/xmss-state" 2>/dev/null || true

# Normalize runtime-secrets ownership/permissions for the non-root
# runtime-secrets-init (uid 10001) and the workloads that read them:
# private keys 0400 owned 10001 (never world-readable), certs/tokens/
# admin-password 0644 (orchestrator 10001 and Grafana 472 read them),
# directory 0750. On Linux the chown/chmod needs root or passwordless
# sudo (CI runners have it); on Docker Desktop/Windows UID mapping makes
# it a no-op but access still works, so failure is tolerated with a
# warning instead of aborting the stack start.
if [ "$(id -u)" != "10001" ]; then
  if chown -R 10001:10001 "$base" 2>/dev/null \
     && chmod 0750 "$base" 2>/dev/null \
     && find "$base" -type f -name "*_key.pem" -exec chmod 0400 {} + 2>/dev/null \
     && find "$base" -type f ! -name "*_key.pem" \( -name "*.pem" -o -iname "*token*" -o -iname "*password*" \) -exec chmod 0644 {} + 2>/dev/null; then
    :
  elif sudo -n chown -R 10001:10001 "$base" 2>/dev/null \
        && sudo -n chmod 0750 "$base" 2>/dev/null \
        && sudo -n find "$base" -type f -name "*_key.pem" -exec chmod 0400 {} + 2>/dev/null \
        && sudo -n find "$base" -type f ! -name "*_key.pem" \( -name "*.pem" -o -iname "*token*" -o -iname "*password*" \) -exec chmod 0644 {} + 2>/dev/null; then
    :
  else
    echo "warning: could not normalize runtime-secrets ownership/perms to uid 10001; ensure the runtime-secrets-init has access (Docker Desktop/Windows UID mapping or a pre-chowned dir)" >&2
  fi
fi

echo "runtime secrets ready in $base"
