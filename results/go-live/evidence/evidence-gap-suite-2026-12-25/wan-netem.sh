#!/usr/bin/env bash
# WAN-emulation helper: apply/remove tc netem on the Host B egress path to 10.0.0.87.
# A Docker container with --network host --cap-add=NET_ADMIN performs tc in the
# Host B network namespace, so no host sudo is required. This is an inter-host
# LAN path with emulated delay/loss, not a public internet WAN.
#
# Usage:
#   wan-netem.sh up <delay_ms> <loss_pct>
#   wan-netem.sh down
set -euo pipefail

MODE=${1:-up}
DELAY=${2:-100}
LOSS=${3:-1}
IFACE=${IFACE:-$(ssh deskmini "ip route get 10.0.0.87 | awk '/dev/{print \$NF; exit}'")}

if [[ "$MODE" == up ]]; then
  ssh deskmini "docker rm -f mohawk-tc-netem >/dev/null 2>&1 || true && docker run -d --name mohawk-tc-netem --network host --cap-add=NET_ADMIN alpine:3.25 sh -c 'apk add --no-cache iproute2 >/dev/null && tc qdisc add dev ${IFACE} root netem delay ${DELAY}ms loss ${LOSS}% && echo netem-applied && sleep 100000'"
  echo "netem up: iface=$IFACE delay=${DELAY}ms loss=${LOSS}%"
elif [[ "$MODE" == down ]]; then
  ssh deskmini "docker exec mohawk-tc-netem tc qdisc del dev ${IFACE} root 2>/dev/null || true; docker rm -f mohawk-tc-netem >/dev/null 2>&1 || true"
  echo "netem down: iface=$IFACE"
else
  echo "usage: $0 up <delay_ms> <loss_pct> | down" >&2
  exit 64
fi