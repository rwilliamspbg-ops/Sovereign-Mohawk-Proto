#!/usr/bin/env bash
# Two-host chaos drill: agent restart or orchestrator restart/replay.
#
# Usage:
#   chaos-twohost-drill.sh <name> <agent|orchestrator> <f> <m> <byz-list> \
#       <rounds> <kill_at> <target> [byz-mode] [bias]
#
# agent: kill/restart one agent container after KILL_AT decisions and require
#        the run to reach ROUNDS complete decisions.
# orchestrator: stop/start the orchestrator with persisted identity/orch/replay
#        volumes after KILL_AT decisions, wait for the combined log to reach
#        ROUNDS decisions, and parse log-only (the metrics may reset).
#
# The orchestrator state/replay/identity volumes are persisted under $BASE so
# a restart can resume instead of starting a fresh run. The agents use their
# existing /identity-state volumes on Desk-Mini.
set -euo pipefail

NAME=${1:?usage: $0 <name> <agent|orchestrator> <f> <m> <byz-list> <rounds> <kill_at> <target> [byz-mode] [bias]}
SCENARIO=${2:?scenario must be agent or orchestrator}
F=${3:-2}
M=${4:-6}
BYZ=${5:-}
ROUNDS=${6:-10}
KILL_AT=${7:-3}
TARGET=${8:-node-agent-6}
BYZ_MODE=${9:-byzantine}
BIAS=${10:-2.0}

case "$SCENARIO" in
  agent|orchestrator) ;;
  *) echo "SCENARIO must be agent or orchestrator" >&2; exit 64 ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BASE="$ROOT/$NAME"
HOSTB="/home/ryan/multihost/chaos-$NAME"
CERTS="/home/ryan/multihost/certs"
ORCH_IMAGE="mohawk/orchestrator:main-certs"
AGENT_IMAGE="${AGENT_IMAGE:-mohawk/node-agent:adaptive}"

mkdir -p "$BASE"/{orch-state,replay-state,identity-state}
ssh deskmini "rm -rf '$HOSTB' && mkdir -p '$HOSTB'"
docker rm -f mh-orchestrator >/dev/null 2>&1 || true
ssh deskmini "docker rm -f $(for i in $(seq 0 7); do printf 'node-agent-%s ' "$i"; done) >/dev/null 2>&1 || true"

start_orch() {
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
    -e MOHAWK_LIVE_MULTIKRUM_F="$F" \
    -e MOHAWK_LIVE_MULTIKRUM_M="$M" \
    -e MOHAWK_LIVE_BATCH_SIZE=8 \
    -e MOHAWK_TRANSPORT_KEX_MODE=x25519-mlkem768-hybrid \
    -e MOHAWK_DISABLE_QUIC=true \
    -e MOHAWK_LIBP2P_PORT=4101 \
    -v "$BASE/identity-state:/identity-state" \
    -v "$BASE/orch-state:/tmp/orch-state" \
    -v "$BASE/replay-state:/replay-state" \
    "$ORCH_IMAGE" >/dev/null
}

start_agents() {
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
      -v \"$CERTS:/certs:ro\" \
      -v '$HOSTB/state-$i:/identity-state' \
      '$AGENT_IMAGE' >/dev/null"
  done
}

wait_listen() {
  local ready=0
  for _ in $(seq 1 90); do
    if docker logs mh-orchestrator 2>&1 | grep -q 'listening with mTLS'; then ready=1; break; fi
    sleep 1
  done
  if [[ "$ready" != 1 ]]; then
    docker logs mh-orchestrator 2>&1 | tail -80 >&2
    return 1
  fi
}

wait_decisions() {
  local n=$1 deadline=$((SECONDS + 900)) c=0
  while (( SECONDS < deadline )); do
    c=$(docker logs mh-orchestrator 2>&1 | grep -c 'multikrum decision' || true)
    if (( c >= n )); then return 0; fi
    sleep 2
  done
  echo "observed $c decisions, wanted $n" >&2
  return 1
}

capture_agents() {
  local i
  for i in $(seq 0 7); do
    ssh deskmini "docker logs node-agent-$i 2>&1" > "$BASE/agent-$i.log" || true
    ssh deskmini "docker inspect node-agent-$i --format '{{json .Config.Env}}'" > "$BASE/agent-$i.env.json" || true
  done
}

capture_all() {
  docker logs mh-orchestrator > "$BASE/orchestrator.log" 2>&1 || true
  curl -s --max-time 5 http://127.0.0.1:9091/metrics > "$BASE/orchestrator-metrics.txt" || true
  capture_agents
}

echo "[chaos] name=$NAME scenario=$SCENARIO f=$F m=$M byz=${BYZ:-none} rounds=$ROUNDS kill_at=$KILL_AT target=$TARGET mode=$BYZ_MODE bias=$BIAS"

start_agents
start_orch
wait_listen

if [[ "$SCENARIO" == agent ]]; then
  if ! wait_decisions "$KILL_AT"; then
    echo "RESULT: STALL_BEFORE_KILL"
    capture_all
    exit 2
  fi
  echo "[chaos] killing agent $TARGET after $KILL_AT decisions"
  ssh deskmini "docker kill $TARGET" || true
  # The agent's --restart unless-stopped policy should restart it; if the
  # daemon/restart policy did not, start it explicitly and let the orchestrator
  # filter the restarted Byzantine agent. The collector now replaces stale
  # pending rounds per node, so the restart must not create duplicate entries.
  restarted=0
  for _ in $(seq 1 30); do
    running=$(ssh deskmini "docker inspect -f '{{.State.Running}}' $TARGET 2>/dev/null || echo false")
    if [[ "$running" == "true" ]]; then restarted=1; break; fi
    sleep 1
  done
  if [[ "$restarted" != 1 ]]; then
    echo "[chaos] auto-restart did not occur; starting $TARGET"
    ssh deskmini "docker start $TARGET" || true
    sleep 2
  fi
  if wait_decisions "$ROUNDS"; then
    capture_all
    python3 "$(cygpath -w "$ROOT")/parse-run.py" "$(cygpath -w "$BASE")" "$F" "$M" "$BYZ" "$ROUNDS" | tee "$BASE/run-summary.json"
    rc=${PIPESTATUS[0]}
    echo "RESULT: AGENT_KILL_COMPLETE rc=$rc"
    exit "$rc"
  else
    echo "RESULT: AGENT_KILL_STALL"
    capture_all
    python3 "$(cygpath -w "$ROOT")/parse-run.py" "$(cygpath -w "$BASE")" "$F" "$M" "$BYZ" "$ROUNDS" > "$BASE/run-summary.json" || true
    exit 3
  fi
else
  if ! wait_decisions "$KILL_AT"; then
    echo "RESULT: STALL_BEFORE_KILL"
    capture_all
    exit 2
  fi
  docker logs mh-orchestrator > "$BASE/orchestrator-before.log" 2>&1 || true
  echo "[chaos] stopping orchestrator after $KILL_AT decisions"
  docker stop mh-orchestrator >/dev/null 2>&1 || true
  sleep 5
  echo "[chaos] restarting orchestrator with persisted state"
  start_orch
  if ! wait_listen; then
    echo "RESULT: ORCH_RESTART_NO_LISTEN"
    docker logs mh-orchestrator 2>&1 | tail -80 >&2 || true
    exit 4
  fi
  before=$(grep -c 'multikrum decision' "$BASE/orchestrator-before.log" || true)
  deadline=$((SECONDS + 900))
  while (( SECONDS < deadline )); do
    after=$(docker logs mh-orchestrator 2>&1 | grep -c 'multikrum decision' || true)
    if (( before + after >= ROUNDS )); then break; fi
    sleep 2
  done
  docker logs mh-orchestrator > "$BASE/orchestrator-after.log" 2>&1 || true
  cat "$BASE/orchestrator-before.log" "$BASE/orchestrator-after.log" > "$BASE/orchestrator.log"
  curl -s --max-time 5 http://127.0.0.1:9091/metrics > "$BASE/orchestrator-metrics.txt" || true
  capture_agents
  python3 "$(cygpath -w "$ROOT")/parse-run.py" "$(cygpath -w "$BASE")" "$F" "$M" "$BYZ" "$ROUNDS" --log-only | tee "$BASE/run-summary.json"
  rc=${PIPESTATUS[0]}
  echo "RESULT: ORCH_RESTART_COMPLETE rc=$rc (before=$before after=$(grep -c 'multikrum decision' "$BASE/orchestrator-after.log" || true))"
  exit "$rc"
fi