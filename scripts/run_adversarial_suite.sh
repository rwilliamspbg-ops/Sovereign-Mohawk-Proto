#!/usr/bin/env bash
# Run the adversarial test suite across aggregation, ZK/commitment, and
# TPM/identity packages, capture per-package logs and JSON artifacts, then
# aggregate a concise Markdown report.
#
# Usage: bash scripts/run_adversarial_suite.sh
# Env:   ADVERSARIAL_OUT (default results/go-live/evidence/adversarial-2026-12-26)
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT_DIR_NATIVE="$(cd "$ROOT_DIR" && pwd -W 2>/dev/null || printf '%s' "$ROOT_DIR")"
OUT_DIR="${ADVERSARIAL_OUT:-$ROOT_DIR/results/go-live/evidence/adversarial-2026-12-26}"
LOG_DIR="$OUT_DIR/logs"

mkdir -p "$OUT_DIR" "$LOG_DIR"

run_pkg() {
  local pkg="$1"
  local name="$2"
  echo "[adversarial] go test $pkg -run Adversarial"
  go test "$pkg" -count=1 -run 'Adversarial' -v 2>&1 | tee "$LOG_DIR/${name}.log"
}

run_pkg ./internal aggregation
run_pkg ./internal/proofs zk
run_pkg ./internal/tpm identity
run_pkg ./internal/hbft liveness

python3 "$ROOT_DIR_NATIVE/scripts/aggregate_adversarial_report.py"

echo "[adversarial] artifacts in $OUT_DIR"
ls -1 "$OUT_DIR" | sed 's/^/  /'
