#!/usr/bin/env bash
# Build the orchestrator image from cmd/orchestrator/Dockerfile, which builds
# ./cmd/orchestrator (mTLS on :8080). The root Dockerfile builds cmd/aggregator
# (the HTTP service), so it must not be used for the orchestrator image.
set -euo pipefail
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IMG="${MOHAWK_ORCHESTRATOR_IMAGE:-mohawk/orchestrator:main}"
cd "$ROOT_DIR"
docker build -f cmd/orchestrator/Dockerfile -t "$IMG" .
if [[ -n "${MOHAWK_ORCHESTRATOR_CERTS_DIR:-}" ]]; then
  CTX="$ROOT_DIR/.buildctx"
  rm -rf "$CTX"
  mkdir -p "$CTX/certs"
  cp -r "${MOHAWK_ORCHESTRATOR_CERTS_DIR}/." "$CTX/certs/"
  cat > "$CTX/Dockerfile" <<'EOF'
FROM mohawk/orchestrator:main
COPY certs/ /certs/
EOF
  cd "$CTX"
  docker build -t "${MOHAWK_ORCHESTRATOR_IMAGE_CERTS:-mohawk/orchestrator:main-certs}" .
  cd "$ROOT_DIR"
  rm -rf "$CTX"
fi
