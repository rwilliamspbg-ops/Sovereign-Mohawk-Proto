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
BIDIR=${4:-no}
IFACE=${IFACE:-$(ssh deskmini "ip route get 10.0.0.87 | awk '/dev/{print \$NF; exit}'")}

if [[ "$MODE" == up ]]; then
  if [[ "$BIDIR" == "bidir" ]]; then
    # Emulate both directions on the Host B side: B->A via the egress root qdisc,
    # and A->B via an ifb/ingress redirect. The sidecar has CAP_NET_ADMIN and
    # uses the host network namespace; the unprivileged host user cannot create
    # an ifb directly.
    ssh deskmini "docker rm -f mohawk-tc-netem-bidir >/dev/null 2>&1 || true && docker run -d --name mohawk-tc-netem-bidir --network host --cap-add=NET_ADMIN alpine:3.25 sh -c 'apk add --no-cache iproute2 >/dev/null && tc qdisc add dev ${IFACE} root netem delay ${DELAY}ms loss ${LOSS}% && ip link add ifb0 type ifb 2>/dev/null || true && ip link set ifb0 up && tc qdisc add dev ifb0 root netem delay ${DELAY}ms loss ${LOSS}% && tc filter add dev ${IFACE} parent ffff: action mirred egress redirect dev ifb0 && echo netem-bidir-applied && sleep 100000'"
    echo "netem bidir up: iface=$IFACE delay=${DELAY}ms loss=${LOSS}% (B->A egress + A->B ingress/ifb)"
  else
    ssh deskmini "docker rm -f mohawk-tc-netem >/dev/null 2>&1 || true && docker run -d --name mohawk-tc-netem --network host --cap-add=NET_ADMIN alpine:3.25 sh -c 'apk add --no-cache iproute2 >/dev/null && tc qdisc add dev ${IFACE} root netem delay ${DELAY}ms loss ${LOSS}% && echo netem-applied && sleep 100000'"
    echo "netem up: iface=$IFACE delay=${DELAY}ms loss=${LOSS}%"
  fi
elif [[ "$MODE" == down ]]; then
  ssh deskmini "docker exec mohawk-tc-netem tc qdisc del dev ${IFACE} root 2>/dev/null || true; docker rm -f mohawk-tc-netem >/dev/null 2>&1 || true; docker exec mohawk-tc-netem-bidir tc qdisc del dev ${IFACE} root 2>/dev/null || true; docker exec mohawk-tc-netem-bidir tc qdisc del dev ifb0 root 2>/dev/null || true; docker exec mohawk-tc-netem-bidir tc filter del dev ${IFACE} parent ffff: 2>/dev/null || true; docker exec mohawk-tc-netem-bidir ip link del ifb0 2>/dev/null || true; docker rm -f mohawk-tc-netem-bidir >/dev/null 2>&1 || true"
  echo "netem down: iface=$IFACE"
else
  echo "usage: $0 up <delay_ms> <loss_pct> [bidir] | down" >&2
  exit 64
fi