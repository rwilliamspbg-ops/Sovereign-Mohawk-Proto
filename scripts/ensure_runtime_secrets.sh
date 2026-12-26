#!/usr/bin/env bash
# Create gitignored runtime secrets for local and CI stack starts.
# Idempotent: existing files are left untouched. Used by the smoke/chaos/readiness
# workflows and scripts/verify_gap_remediation.sh so a clean checkout does not fail
# on runtime-secrets/grafana_admin_password (docker-compose.yml is the base and
# already references that secret).
set -euo pipefail

base="${1:-runtime-secrets}"
mkdir -p "$base"

hex_token() {
  python3 -c 'import secrets, sys; print(secrets.token_hex(int(sys.argv[1])))' "$1"
}

if [ ! -s "$base/mohawk_api_token" ]; then
  hex_token 24 > "$base/mohawk_api_token"
  # 0644: the orchestrator/node-agent run as uid 10001 and must read this
  # bind-mounted file; 0600 owned by the runner caused exit/crash-loops in CI.
  chmod 644 "$base/mohawk_api_token"
fi

if [ ! -s "$base/grafana_admin_password" ]; then
  python3 -c 'import secrets; print(secrets.token_urlsafe(32))' > "$base/grafana_admin_password"
  # 0644: the compose secret is mounted into Grafana (uid 472); 0600 owned by
  # the runner/user causes "Permission denied" and a crash-loop in CI.
  chmod 644 "$base/grafana_admin_password"
fi

if [ ! -s "$base/grafana_api_token" ]; then
  hex_token 24 > "$base/grafana_api_token"
  chmod 600 "$base/grafana_api_token"
fi

if [ ! -s "$base/mohawk_tpm_ca_cert.pem" ] || [ ! -s "$base/mohawk_tpm_ca_key.pem" ]; then
  openssl req -x509 -newkey rsa:3072 \
    -keyout "$base/mohawk_tpm_ca_key.pem" \
    -out "$base/mohawk_tpm_ca_cert.pem" \
    -sha256 -days 365 -nodes \
    -subj "/CN=Sovereign-Mohawk TPM Root/O=Sovereign-Mohawk" >/dev/null 2>&1
  chmod 600 "$base/mohawk_tpm_ca_key.pem"
fi

echo "runtime secrets ready in $base"
