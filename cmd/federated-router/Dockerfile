# PT-ROOT-01: the router used to run as root via `go run ./cmd/federated-router`
# on a stock golang image with the whole repository bind-mounted at /workspace.
# Build a real image instead, so the router runs as uid 10001 and the repository
# is not mounted into the container at all.
#
# NOTE: `.gitignore` has a bare `federated-router` pattern (it matches the
# directory as a path component), so this file needs the negation next to
# `!cmd/federated-router/security_headers_test.go`, or `git add` refuses it.
#
# Build stage
FROM golang:1.27.4-alpine AS builder

# Force the exact toolchain go.mod requires; see cmd/node-agent/Dockerfile.
ENV GOTOOLCHAIN=go1.27.4+auto
ENV GODEBUG=http2client=0

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download \
      || (sleep 10 && go mod download) \
      || (sleep 20 && go mod download) \
      || (sleep 40 && go mod download)

COPY . .

# CGO_ENABLED=0: the router is pure Go (net/http, prometheus client,
# internal/router, internal/proofs, internal/tpm). The external-STARK verifier
# exec path is basename-allowlisted and was already unreachable in the stock
# golang image, which has no node/python3/stark-verify either.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
      -o /out/federated-router ./cmd/federated-router

# Run stage
FROM alpine:latest

# ca-certificates for the TPM CA cert chain, wget for the compose healthcheck
# against the internal metrics port.
RUN apk --no-cache add ca-certificates libgcc wget

# PT-ROOT-01: drop root. The router writes only into /var/lib/mohawk/router
# (bind-mounted from ./data/router, made writable by
# scripts/ensure_runtime_secrets.sh) and the shared identity/xmss state dirs.
RUN adduser -D -u 10001 app \
    && mkdir -p /var/lib/mohawk/router \
    && chown -R 10001:10001 /var/lib/mohawk
USER 10001

EXPOSE 8087 8088

COPY --from=builder /out/federated-router /usr/local/bin/federated-router

ENTRYPOINT ["/usr/local/bin/federated-router"]
