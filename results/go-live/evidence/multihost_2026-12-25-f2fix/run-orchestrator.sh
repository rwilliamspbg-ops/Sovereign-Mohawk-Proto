#!/usr/bin/env bash
# Start the multi-host orchestrator on Host A (10.0.0.87) from current main.
# Certs are baked into mohawk/orchestrator:main-certs; the container's
# /identity-state and /tmp/orch-state are fresh per recreation.
# f=2 requires n > 2f+2 = 6, so the 8-gradient batch is valid (f=3 needs n>8).
set -euo pipefail
docker rm -f mh-orchestrator >/dev/null 2>&1 || true
docker run -d --name mh-orchestrator --hostname orchestrator \
  -p 8080:8080 -p 4101:4101/tcp -p 4101:4101/udp -p 9091:9091 \
  -e MOHAWK_TPM_IDENTITY_SIG_MODE=xmss \
  -e MOHAWK_TPM_IDENTITY_STATE_DIR=/identity-state \
  -e MOHAWK_TPM_REPLAY_WATERMARK_DIR=/replay-state \
  -e MOHAWK_ORCH_STATE_DIR=/tmp/orch-state \
  -e MOHAWK_LIBP2P_ANNOUNCE_ADDRS=/ip4/10.0.0.87/tcp/4101 \
  -e MOHAWK_TPM_CA_CERT_FILE=/certs/mohawk_tpm_ca_cert.pem \
  -e MOHAWK_TPM_CERT_FILE=/certs/mohawk_tpm_orchestrator_cert.pem \
  -e MOHAWK_TPM_KEY_FILE=/certs/mohawk_tpm_orchestrator_key.pem \
  -e MOHAWK_ADMIN_TOKEN_FILE=/certs/mohawk_api_token \
  -e MOHAWK_API_AUTH_MODE=file-only \
  -e MOHAWK_API_TOKEN_FILE=/certs/mohawk_api_token \
  -e MOHAWK_LIVE_MULTIKRUM_F=2 \
  -e MOHAWK_LIVE_MULTIKRUM_M=2 \
  -e MOHAWK_LIVE_BATCH_SIZE=8 \
  -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
  -e MOHAWK_DISABLE_QUIC=true \
  -e MOHAWK_LIBP2P_PORT=4101 \
  mohawk/orchestrator:main-certs