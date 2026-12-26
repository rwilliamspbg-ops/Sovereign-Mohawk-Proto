#!/usr/bin/env bash
# Retest harness for the adversarial + pentest remediation fixes.
# Runs build, package tests, the adversarial suite, the pentest smoke, and the
# CI gates, then prints a PASS/FAIL summary. Does not restart the compose stack;
# restart it before running this so the pentest probes see the new config.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

# Ensure gitignored runtime secrets exist (idempotent).
bash scripts/ensure_runtime_secrets.sh >/dev/null

declare -a RESULTS=()
run() {
  local name="$1"
  shift
  echo "=== ${name} ==="
  if "$@"; then
    RESULTS+=("${name}=PASS")
  else
    RESULTS+=("${name}=FAIL")
  fi
}

run "build" env CGO_ENABLED=0 go build ./...
run "go-test-core" env CGO_ENABLED=0 go test ./internal ./internal/proofs ./internal/tpm ./internal/hbft ./cmd/orchestrator ./cmd/federated-router -count=1
run "adversarial-suite" bash scripts/run_adversarial_suite.sh
run "pentest-smoke" python3 scripts/security_pentest_smoke.py
run "index-data" python3 scripts/ci/check_index_data.py
run "benchmark-evidence" python3 scripts/ci/check_benchmark_evidence.py
run "refinement-coverage" python3 scripts/ci/check_refinement_coverage.py --fail-on-unmapped
run "black" uv tool run --from black==25.11.0 black --check --config sdk/python/pyproject.toml sdk/python scripts tests/scripts/ci
run "flake8" uv tool run --from flake8 flake8 --select=E9,F63,F7,F82 sdk/python scripts tests/scripts/ci

echo
echo "=== retest summary ==="
FAILED=0
for row in "${RESULTS[@]}"; do
  echo "  $row"
  [[ "$row" == *"=FAIL" ]] && FAILED=1
done
exit "$FAILED"
