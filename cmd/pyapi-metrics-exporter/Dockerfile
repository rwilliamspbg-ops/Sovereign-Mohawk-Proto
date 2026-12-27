# PT-ROOT-01: this service used to run as root via
# `go run ./cmd/pyapi-metrics-exporter` on a stock golang image with the whole
# repository bind-mounted at /workspace. Build a real image instead, so the
# service runs as uid 10001 and the repository is not mounted into the container.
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

# CGO_ENABLED=0: the exporter is pure Go (it emits synthetic hybrid/compression
# samples through internal/metrics); it does not link the cgo pyapi bridge.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" \
      -o /out/pyapi-metrics-exporter ./cmd/pyapi-metrics-exporter

# Run stage
FROM alpine:latest

RUN apk --no-cache add ca-certificates libgcc wget

# PT-ROOT-01: drop root. The exporter serves /metrics and /healthz from memory
# and writes to stdout, so uid 10001 needs no writable path.
RUN adduser -D -u 10001 app
USER 10001

EXPOSE 9104

COPY --from=builder /out/pyapi-metrics-exporter /usr/local/bin/pyapi-metrics-exporter

ENTRYPOINT ["/usr/local/bin/pyapi-metrics-exporter"]
