#!/usr/bin/env bash
# Wait until every Prometheus scrape target is healthy before a gate runs.
# CI stacks can start the orchestrator metrics a few seconds after Grafana/Prometheus
# are healthy; the readiness/chaos baselines should not fail on that startup skew.
set -euo pipefail

PROM_URL="${PROM_URL:-http://127.0.0.1:9090}"
TIMEOUT="${TARGET_WAIT_SECONDS:-600}"
INTERVAL="${TARGET_WAIT_INTERVAL:-5}"
QUERY='up{job=~"orchestrator|tpm-metrics|pyapi-exporter"}'

deadline=$(( $(date +%s) + TIMEOUT ))
while [ "$(date +%s)" -lt "$deadline" ]; do
  body="$(curl -fsS --max-time 5 -G "$PROM_URL/api/v1/query" --data-urlencode "query=$QUERY" 2>/dev/null || true)"
  if [ -n "$body" ] && printf '%s' "$body" | python3 -c '
import json, sys
try:
    d = json.load(sys.stdin)
except Exception:
    sys.exit(1)
res = d.get("data", {}).get("result", [])
if not res:
    sys.exit(1)
sys.exit(0 if all(float(r["value"][1]) == 1 for r in res) else 1)
' 2>/dev/null; then
    echo "all Prometheus targets up"
    exit 0
  fi
  sleep "$INTERVAL"
done

echo "timed out after ${TIMEOUT}s waiting for Prometheus targets" >&2
curl -s "$PROM_URL/api/v1/targets?state=active" 2>/dev/null | head -c 4000 >&2 || true
exit 1
