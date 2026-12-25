#!/usr/bin/env bash
# Recreate the 8 node agents on Host B (10.0.0.29) with fresh XMSS state.
set -euo pipefail
BASE=/home/ryan/multihost
IMG=mohawk/node-agent:main
for i in $(seq 0 7); do
  rm -f "$BASE/state-$i"/*
  docker rm -f node-agent-$i >/dev/null 2>&1 || true
  docker run -d --name node-agent-$i --hostname node-agent-$i --restart unless-stopped \
    -e NODE_ID=node-agent-$i \
    -e ORCHESTRATOR_URL=https://10.0.0.87:8080 \
    -e ORCHESTRATOR_SERVER_NAME=10.0.0.87 \
    -e MOHAWK_TPM_IDENTITY_SIG_MODE=xmss \
    -e MOHAWK_TPM_IDENTITY_STATE_DIR=/identity-state \
    -e MOHAWK_TPM_XMSS_STATE_DIR=/identity-state \
    -e MOHAWK_STATE_DIR=/identity-state \
    -e MOHAWK_ENROLLMENT_SETTLE_MS=8000 \
    -e MOHAWK_TPM_CA_CERT_FILE=/certs/mohawk_tpm_ca_cert.pem \
    -e MOHAWK_TPM_CERT_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_cert.pem \
    -e MOHAWK_TPM_KEY_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_key.pem \
    -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
    -e MOHAWK_PRECISION=fp32 \
    -e MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=false \
    -e MOHAWK_DISABLE_QUIC=true \
    -v "$BASE/certs:/certs:ro" \
    -v "$BASE/state-$i:/identity-state" \
    "$IMG" >/dev/null
done
echo "8 agents recreated on Host B"