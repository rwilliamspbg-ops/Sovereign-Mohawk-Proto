#!/usr/bin/env bash
# Wait for monitoring HTTP endpoints to respond successfully, with diagnostics.
# Usage: wait_for_monitoring.sh [url ...]   (default: grafana + prometheus)
set -euo pipefail

timeout_s="${WAIT_TIMEOUT_SECONDS:-180}"
urls=("$@")
if [ "${#urls[@]}" -eq 0 ]; then
  urls=(http://localhost:3000/api/health http://localhost:9090/-/healthy)
fi

deadline=$((SECONDS + timeout_s))
while [ "$SECONDS" -lt "$deadline" ]; do
  ok=1
  for u in "${urls[@]}"; do
    u="${u/localhost/127.0.0.1}"
    if ! curl -fsS --max-time 3 "$u" >/dev/null 2>&1; then
      echo "  not ready: $u" >&2
      ok=0
      break
    fi
  done
  if [ "$ok" = "1" ]; then
    echo "monitoring endpoints healthy: ${urls[*]}"
    exit 0
  fi
  sleep 2
done

echo "timeout: monitoring endpoints not healthy after ${timeout_s}s: ${urls[*]}" >&2
docker compose ps --all || true
for svc in grafana prometheus orchestrator tpm-metrics pyapi-metrics-exporter ops-assistant; do
  echo "=== logs: ${svc} ===" >&2
  docker logs --tail 50 "$svc" 2>&1 || true
done
exit 1
