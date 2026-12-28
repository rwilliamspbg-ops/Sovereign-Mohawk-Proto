#!/usr/bin/env bash
# Run one 2-host, 8-agent multihost configuration with explicit gradient modes
# and a configured Multi-Krum m. The previous 2026-12-25 run used the default
# zero gradients and m=2; this runner makes both variables explicit and parses
# the orchestrator's per-decision selected/filtered node lists.
#
# Usage:
#   run-config.sh <name> <f> <m> <byzantine-node-list> <rounds> [byz-mode] [bias]
# Example:
#   run-config.sh clean-m6 2 6 "" 11
#   run-config.sh byz-m6 2 6 6,7 11
#   run-config.sh adaptive-m6 2 6 6,7 10 adaptive 0.5
set -euo pipefail

NAME=${1:?usage: run-config.sh <name> <f> <m> <byz-list> <rounds>}
F=${2:-2}
M=${3:-6}
BYZ=${4:-}
ROUNDS=${5:-11}
BYZ_MODE=${6:-byzantine}
BIAS=${7:-0.5}
AGENT_IMAGE=${AGENT_IMAGE:-mohawk/node-agent:main}
AGGREGATOR=${AGGREGATOR:-multikrum}
ROBUST_BIAS_MAX=${ROBUST_BIAS_MAX:-0.05}
POST_KRUM_AGG=${POST_KRUM_AGG:-mean}
POST_KRUM_TRIM_FRACTION=${POST_KRUM_TRIM_FRACTION:-0}
POST_KRUM_BIAS_MAX=${POST_KRUM_BIAS_MAX:-0.05}
ORCH_IMAGE=${ORCH_IMAGE:-mohawk/orchestrator:main-certs}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE="$ROOT/$NAME"
HOSTB=/home/ryan/multihost/evidence-gap-$NAME
CERTS=/home/ryan/multihost/certs

mkdir -p "$BASE"
ssh deskmini "rm -rf '$HOSTB' && mkdir -p '$HOSTB'"
docker rm -f mh-orchestrator >/dev/null 2>&1 || true
ssh deskmini "docker rm -f $(for i in $(seq 0 7); do printf 'node-agent-%s ' "$i"; done) >/dev/null 2>&1 || true"

echo "[start] orchestrator $NAME f=$F m=$M byz=${BYZ:-none} rounds=$ROUNDS byz-mode=$BYZ_MODE bias=$BIAS agent=$AGENT_IMAGE"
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
  -e MOHAWK_LIVE_MULTIKRUM_F="$F" \
  -e MOHAWK_LIVE_MULTIKRUM_M="$M" \
  -e MOHAWK_LIVE_AGGREGATOR="$AGGREGATOR" \
  -e MOHAWK_LIVE_POST_KRUM_AGG="$POST_KRUM_AGG" \
  -e MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION="$POST_KRUM_TRIM_FRACTION" \
  -e MOHAWK_LIVE_BATCH_SIZE=8 \
  -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
  -e MOHAWK_DISABLE_QUIC=true \
  -e MOHAWK_LIBP2P_PORT=4101 \
  -e MOHAWK_PRE_KRUM_EXCLUSION="${MOHAWK_PRE_KRUM_EXCLUSION:-false}" \
  -e MOHAWK_PRE_KRUM_COSINE_TAU="${MOHAWK_PRE_KRUM_COSINE_TAU:-0.95}" \
  -e MOHAWK_PRE_KRUM_MAX_EXCLUDE_FRACTION="${MOHAWK_PRE_KRUM_MAX_EXCLUDE_FRACTION:-0.4}" \
  "$ORCH_IMAGE" >/dev/null

for i in $(seq 0 7); do
  if [[ ",$BYZ," == *",$i,"* ]]; then MODE=$BYZ_MODE; else MODE=seeded; fi
  ssh deskmini "mkdir -p '$HOSTB/state-$i' && docker rm -f node-agent-$i >/dev/null 2>&1 || true && docker run -d --name node-agent-$i --hostname node-agent-$i --restart unless-stopped \
    -e NODE_ID=node-agent-$i \
    -e ORCHESTRATOR_URL=https://10.0.0.87:8080 \
    -e ORCHESTRATOR_SERVER_NAME=10.0.0.87 \
    -e MOHAWK_TPM_IDENTITY_SIG_MODE=xmss \
    -e MOHAWK_TPM_IDENTITY_STATE_DIR=/identity-state \
    -e MOHAWK_TPM_XMSS_STATE_DIR=/identity-state \
    -e MOHAWK_STATE_DIR=/identity-state \
    -e MOHAWK_ENROLLMENT_SETTLE_MS=8000 \
    -e MOHAWK_GRADIENT_MODE=$MODE \
    -e MOHAWK_GRADIENT_BIAS=$BIAS \
    -e MOHAWK_TPM_CA_CERT_FILE=/certs/mohawk_tpm_ca_cert.pem \
    -e MOHAWK_TPM_CERT_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_cert.pem \
    -e MOHAWK_TPM_KEY_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_key.pem \
    -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
    -e MOHAWK_PRECISION=fp32 \
    -e MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=false \
    -e MOHAWK_DISABLE_QUIC=true \
    -v "$CERTS:/certs:ro" \
    -v '$HOSTB/state-$i:/identity-state' \
    '$AGENT_IMAGE' >/dev/null"
done

# Wait for the orchestrator listener.
ready=0
for _ in $(seq 1 90); do
  if docker logs mh-orchestrator 2>&1 | grep -q 'listening with mTLS'; then ready=1; break; fi
  sleep 1
done
if [[ "$ready" != 1 ]]; then
  echo "ERROR: orchestrator did not listen" >&2
  docker logs mh-orchestrator 2>&1 | tail -80 >&2
  exit 1
fi

# Wait for the requested number of complete decision batches. Counting
# decision lines avoids capturing a trailing round whose last batch is still
# in flight; last_round alone can advance before the Nth decision is emitted.
deadline=$((SECONDS + 1500))
decisions=0
while (( SECONDS < deadline )); do
  decisions=$(docker logs mh-orchestrator 2>&1 | grep -cE 'multikrum decision: batch=|robust_decision ' || true)
  if [[ "${decisions:-0}" -ge "$ROUNDS" ]]; then break; fi
  sleep 5
done
if [[ "${decisions:-0}" -lt "$ROUNDS" ]]; then
  echo "WARNING: timed out waiting for $ROUNDS decision lines (observed ${decisions:-0})" >&2
fi

docker logs mh-orchestrator > "$BASE/orchestrator.log" 2>&1 || true
curl -s --max-time 5 http://127.0.0.1:9091/metrics > "$BASE/orchestrator-metrics.txt" || true
for i in $(seq 0 7); do
  ssh deskmini "docker logs node-agent-$i 2>&1" > "$BASE/agent-$i.log" || true
  ssh deskmini "docker inspect node-agent-$i --format '{{json .Config.Env}}'" > "$BASE/agent-$i.env.json" || true
done

cat > "$BASE/meta.json" <<EOF
{"name": "$NAME", "f": $F, "m": $M, "byzantine": $(python3 -c 'import json,sys; print(json.dumps([int(x) for x in sys.argv[1].split(",") if x.strip() != ""]))' "$BYZ"), "rounds": $ROUNDS, "aggregator": "$AGGREGATOR", "post_krum_agg": "$POST_KRUM_AGG", "post_krum_trim_fraction": $POST_KRUM_TRIM_FRACTION, "post_krum_bias_threshold": $POST_KRUM_BIAS_MAX, "byz_mode": "$BYZ_MODE", "bias": $BIAS, "robust_bias_threshold": $ROBUST_BIAS_MAX}
EOF

python3 "$(cygpath -w "$ROOT")/parse-run.py" "$(cygpath -w "$BASE")" "$F" "$M" "$BYZ" "$ROUNDS" | tee "$BASE/run-summary.json"
