# PT-ROOT-01: this service used to run as root via `go run ./cmd/tpm-metrics` on
# a stock golang image with the whole repository bind-mounted at /workspace.
# Build a real image instead, so the service runs as uid 10001 and the
# repository is not mounted into the container at all.
#
# Build stage
FROM golang:1.27.4-alpine AS builder

# Force the exact toolchain go.mod requires; see cmd/node-agent/Dockerfile for
# the CI failure (a missed Go-version bump) this defends against.
ENV GOTOOLCHAIN=go1.27.4+auto
ENV GODEBUG=http2client=0

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download \
      || (sleep 10 && go mod download) \
      || (sleep 20 && go mod download) \
      || (sleep 40 && go mod download)

COPY . .

# CGO_ENABLED=0: the exporter is pure Go (prometheus client + internal/tpm), so
# a static binary is enough and the runtime stage needs no libc shim.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/tpm-metrics ./cmd/tpm-metrics

# Run stage
FROM alpine:latest

# ca-certificates for any outbound TLS, wget for compose healthchecks.
RUN apk --no-cache add ca-certificates libgcc wget

# PT-ROOT-01: drop root. The exporter only reads the process registry and writes
# to stdout, so uid 10001 needs no writable path.
RUN adduser -D -u 10001 app
USER 10001

EXPOSE 9102

COPY --from=builder /out/tpm-metrics /usr/local/bin/tpm-metrics

ENTRYPOINT ["/usr/local/bin/tpm-metrics"]
