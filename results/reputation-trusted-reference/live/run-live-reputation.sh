#!/usr/bin/env bash
# Live 2-host validation for the optional reputation/trusted-reference layer.
#
# Runs the real orchestrator image with MOHAWK_LIVE_REPUTATION_ENABLED=true
# against 8 Docker node agents on deskmini: 7 seeded honest and (by default) one
# adaptive Byzantine at 0.95 (MOHAWK_GRADIENT_BIAS=-0.05). The orchestrator uses
# Multi-Krum F=1 M=7 batch 8 and a provisional tracker with MinHistory=4.
#
# Usage:
#   run-live-reputation.sh <name> [f] [m] [byz-index] [rounds] [byz-mode] [bias]
#
# Examples:
#   run-live-reputation.sh live-quiet-f1 1 7 7 6 adaptive -0.05
#   run-live-reputation.sh live-clean 1 7 "" 6 adaptive 0
#
# The orchestrator image must contain the reputation code and baked certs
# (mohawk/orchestrator:reputation-certs). All agents use the current
# mohawk/node-agent:reputation image: honest agents run seeded (per-round
# uniform [0,2), wide cloud) and the Byzantine runs adaptive with the supplied
# bias (0.95 for -0.05). The wide honest cloud keeps the quiet Byzantine inside
# the Multi-Krum set, so the reputation layer is the component that can remove
# it. The tight adaptive honest cluster made Multi-Krum filter the Byzantine
# before reputation could act, so it is not used for the honest side.
set -euo pipefail

NAME=${1:?usage: run-live-reputation.sh <name> [f] [m] [byz-index] [rounds] [byz-mode] [bias]}
F=${2:-1}
M=${3:-7}
BYZ=${4:-}
ROUNDS=${5:-6}
BYZ_MODE=${6:-adaptive}
BIAS=${7:--0.05}

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
cd "$ROOT"
BASE="$ROOT/results/reputation-trusted-reference/live/$NAME"
HOSTB=/home/ryan/multihost/reputation-$NAME
CERTS=/home/ryan/multihost/certs
ORCH_IMAGE=${ORCH_IMAGE:-mohawk/orchestrator:reputation-certs}
AGENT_IMAGE=${AGENT_IMAGE:-mohawk/node-agent:reputation}
BYZ_IDX=0
if [[ -n "$BYZ" ]]; then BYZ_IDX="$BYZ"; fi
WANT_QUARANTINE=0
REQUIRE_BY_ROUND=0
if [[ -n "$BYZ" ]]; then WANT_QUARANTINE=1; REQUIRE_BY_ROUND=4; fi

PARSER="$ROOT/results/reputation-trusted-reference/live/parse-reputation-run"
mkdir -p "$(dirname "$PARSER")"
go build -o "$PARSER" ./results/reputation-trusted-reference/live/parse-reputation-run.go
ssh deskmini "rm -rf '$HOSTB' && mkdir -p '$HOSTB'"
docker rm -f mh-orchestrator >/dev/null 2>&1 || true
ssh deskmini "docker rm -f $(for i in $(seq 0 7); do printf 'node-agent-%s ' "$i"; done) >/dev/null 2>&1 || true"

echo "[start] $NAME f=$F m=$M byz=${BYZ:-none} rounds=$ROUNDS mode=$BYZ_MODE bias=$BIAS orch=$ORCH_IMAGE agents=$AGENT_IMAGE"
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
  -e MOHAWK_LIVE_AGGREGATOR=multikrum \
  -e MOHAWK_LIVE_POST_KRUM_AGG=mean \
  -e MOHAWK_LIVE_POST_KRUM_TRIM_FRACTION=0 \
  -e MOHAWK_LIVE_BATCH_SIZE=8 \
  -e MOHAWK_LIVE_REPUTATION_ENABLED=true \
  -e MOHAWK_LIVE_REPUTATION_MODE=provisional \
  -e MOHAWK_LIVE_REPUTATION_WINDOW=8 \
  -e MOHAWK_LIVE_REPUTATION_MIN_HISTORY=4 \
  -e MOHAWK_LIVE_REPUTATION_MIN_CUMULATIVE_BIAS=0.02 \
  -e MOHAWK_LIVE_REPUTATION_MAX_DISPERSION=0.001 \
  -e MOHAWK_LIVE_REPUTATION_MAX_REFERENCE_RESIDUAL=1.0 \
  -e MOHAWK_LIVE_REPUTATION_DOWNWEIGHT_WEIGHT=0.1 \
  -e MOHAWK_LIVE_REPUTATION_UPDATE_REFERENCE_EVERY=0 \
  -e MOHAWK_LIVE_REPUTATION_ENABLE_REFERENCE_OUTLIER=true \
  -e MOHAWK_LIVE_REPUTATION_ENABLE_LOW_VARIANCE=true \
  -e MOHAWK_LIVE_REPUTATION_ENABLE_COLLUSION=true \
  -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
  -e MOHAWK_DISABLE_QUIC=true \
  -e MOHAWK_LIBP2P_PORT=4101 \
  "$ORCH_IMAGE" >/dev/null

for i in $(seq 0 7); do
  MODE=seeded
  AGENT_BIAS=0
  if [[ ",$BYZ," == *",$i,"* ]]; then MODE=$BYZ_MODE; AGENT_BIAS=$BIAS; fi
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
    -e MOHAWK_GRADIENT_BIAS=$AGENT_BIAS \
    -e MOHAWK_TPM_CA_CERT_FILE=/certs/mohawk_tpm_ca_cert.pem \
    -e MOHAWK_TPM_CERT_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_cert.pem \
    -e MOHAWK_TPM_KEY_FILE=/certs/node-agent-certs/mohawk_tpm_client_${i}_key.pem \
    -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
    -e MOHAWK_PRECISION=fp32 \
    -e MOHAWK_ALLOW_INSECURE_WASM_FALLBACK=false \
    -e MOHAWK_DISABLE_QUIC=true \
    -v '$CERTS:/certs:ro' \
    -v '$HOSTB/state-$i:/identity-state' \
    '$AGENT_IMAGE' >/dev/null"
done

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
{"name": "$NAME", "f": $F, "m": $M, "byzantine": $(python3 -c 'import json,sys; print(json.dumps([int(x) for x in sys.argv[1].split(",") if x.strip() != ""]))' "$BYZ"), "rounds": $ROUNDS, "aggregator": "multikrum", "post_krum_agg": "mean", "byz_mode": "$BYZ_MODE", "bias": $BIAS, "honest_mode": "seeded", "honest_bias": 0, "reputation": {"enabled": true, "mode": "provisional", "window": 8, "min_history": 4, "min_cumulative_bias": 0.02, "max_dispersion": 0.001, "max_reference_residual": 1.0, "downweight_weight": 0.1, "update_reference_every": 0}}
EOF

"$PARSER" "$BASE/orchestrator.log" "$BYZ_IDX" "$ROUNDS" "$BASE/live-summary.json" "$NAME" "$WANT_QUARANTINE" "$REQUIRE_BY_ROUND"