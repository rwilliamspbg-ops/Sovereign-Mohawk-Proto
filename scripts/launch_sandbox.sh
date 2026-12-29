#!/usr/bin/env bash

set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"
COMPOSE_CMD="$ROOT_DIR/scripts/docker-compose-wrapper.sh"
COMPOSE_FILE="docker-compose.sandbox.yml"

usage() {
  cat <<'EOF'
Usage: scripts/launch_sandbox.sh [--down] [--no-build]

Launches Mini-Mohawk sandbox:
- orchestrator
- shard-us-east
- node-agent-1
- node-agent-2
- ipfs
- runtime-secrets-init
- wasm-hello-world-build

Options:
  --down      Stop and remove sandbox
  --no-build  Start without rebuilding images
  -h, --help  Show this help
EOF
}

MODE="up"
BUILD_FLAG=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --down)
      MODE="down"
      shift
      ;;
    --no-build)
      BUILD_FLAG="--no-build"
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown argument: $1" >&2
      usage
      exit 1
      ;;
  esac
done

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is required but not installed" >&2
  exit 1
fi

if ! docker info >/dev/null 2>&1; then
  echo "docker daemon is not reachable" >&2
  exit 1
fi

MIN_RMEM_MAX="${MOHAWK_MIN_RMEM_MAX:-8388608}"
MIN_WMEM_MAX="${MOHAWK_MIN_WMEM_MAX:-8388608}"

if [[ -r /proc/sys/net/core/rmem_max && -r /proc/sys/net/core/wmem_max ]]; then
  current_rmem_max="$(cat /proc/sys/net/core/rmem_max)"
  current_wmem_max="$(cat /proc/sys/net/core/wmem_max)"
  if [[ "$current_rmem_max" -lt "$MIN_RMEM_MAX" || "$current_wmem_max" -lt "$MIN_WMEM_MAX" ]]; then
    echo "warning: host UDP buffer sysctls are below recommended values for QUIC/libp2p" >&2
    echo "warning: current net.core.rmem_max=$current_rmem_max net.core.wmem_max=$current_wmem_max" >&2
    echo "warning: recommended minimums net.core.rmem_max=$MIN_RMEM_MAX net.core.wmem_max=$MIN_WMEM_MAX" >&2
    echo "warning: to tune now: sudo bash scripts/host_tuning.sh --persist" >&2
  fi
fi

if [[ "$MODE" == "down" ]]; then
  "$COMPOSE_CMD" -f "$COMPOSE_FILE" down -v
  echo "sandbox stopped"
  exit 0
fi

# Single source of truth for the gitignored runtime secrets. The inline
# token+CA copy this replaced omitted runtime-secrets/grafana_admin_password
# (a compose secret since PT-GRAFANA-01) and the uid-10001 ownership
# normalization the non-root runtime-secrets-init needs, so this sandbox start
# failed with `runtime-secrets-init ... exit 1` (issue #795).
bash "$ROOT_DIR/scripts/ensure_runtime_secrets.sh"

export MOHAWK_TRANSPORT_KEX_MODE="${MOHAWK_TRANSPORT_KEX_MODE:-x25519-mlkem768-hybrid}"
export MOHAWK_TPM_IDENTITY_SIG_MODE="${MOHAWK_TPM_IDENTITY_SIG_MODE:-xmss}"

"$COMPOSE_CMD" -f "$COMPOSE_FILE" up -d ${BUILD_FLAG} runtime-secrets-init wasm-hello-world-build
"$COMPOSE_CMD" -f "$COMPOSE_FILE" up -d ${BUILD_FLAG} orchestrator shard-us-east ipfs node-agent-1 node-agent-2

for _ in $(seq 1 45); do
  running_count="$(docker ps --format '{{.Names}}' | grep -E '^(orchestrator|node-agent-1|node-agent-2|ipfs|shard-us-east)$' | wc -l | xargs)"
  if [[ "$running_count" == "5" ]]; then
    break
  fi
  sleep 2
done

running_count="$(docker ps --format '{{.Names}}' | grep -E '^(orchestrator|node-agent-1|node-agent-2|ipfs|shard-us-east)$' | wc -l | xargs)"
if [[ "$running_count" != "5" ]]; then
  echo "sandbox did not fully start; expected 5 running services, found $running_count" >&2
  docker ps --format 'table {{.Names}}\t{{.Status}}'
  exit 1
fi

echo "Mini-Mohawk sandbox is running"
echo "Services: orchestrator, shard-us-east, node-agent-1, node-agent-2, ipfs"
echo "Use: docker compose -f docker-compose.sandbox.yml ps"
