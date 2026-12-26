# Build stage
FROM golang:1.27.4-alpine AS builder
# Force the exact toolchain go.mod requires; see root Dockerfile's comment
# for the observed CI failure (missed Go-version bump in this file, the
# actual root cause of the Chaos Readiness/Mainnet Readiness/Grafana and
# Prometheus Smoke CI failures this docker-compose-built image caused)
# this defends against.
ENV GOTOOLCHAIN=go1.27.4+auto
ENV GODEBUG=http2client=0
WORKDIR /app
RUN apk add --no-cache git gcc musl-dev
COPY go.mod go.sum ./
RUN go mod download \
      || (sleep 10 && go mod download) \
      || (sleep 20 && go mod download) \
      || (sleep 40 && go mod download)
COPY . .
RUN go build -o main ./cmd/orchestrator

# Run stage
FROM alpine:latest
WORKDIR /root/
RUN apk --no-cache add ca-certificates libgcc

# PT-ROOT-01: drop root. The orchestrator writes its runtime state under
# /tmp/orch-state; create/chown it and make the WORKDIR traversable so uid
# 10001 can exec the binary copied into it.
RUN adduser -D -u 10001 app \
    && mkdir -p /tmp/orch-state \
    && chown -R 10001:10001 /tmp/orch-state \
    && chmod 755 /root

COPY --from=builder /app/main .
EXPOSE 8080 4101
USER 10001
CMD ["./main"]
