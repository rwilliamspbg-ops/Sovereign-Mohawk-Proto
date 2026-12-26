# Build stage
FROM golang:1.27.4-alpine AS builder

# Force the exact toolchain go.mod requires; see root Dockerfile's comment
# for the observed CI failure (missed Go-version bump in this file) this
# defends against.
ENV GOTOOLCHAIN=go1.27.4+auto
ENV GODEBUG=http2client=0

WORKDIR /app

# CGO is required for both the WASM runtime and the Python ctypes bridge.
RUN apk add --no-cache git gcc musl-dev

COPY go.mod go.sum ./
RUN go mod download \
      || (sleep 10 && go mod download) \
      || (sleep 20 && go mod download) \
      || (sleep 40 && go mod download)

COPY . .

# Build the Node Agent binary.
RUN go build -o node-agent-bin ./cmd/node-agent

# Build the Python ctypes shared library so the SDK can use the real Go bridge.
RUN CGO_ENABLED=1 go build -o libmohawk.so -buildmode=c-shared ./internal/pyapi/

# Run stage
FROM alpine:latest
WORKDIR /root/

RUN apk --no-cache add ca-certificates libgcc wget

# PT-ROOT-01: drop root. The agent writes its state under /var/lib/mohawk and
# uses /tmp (world-writable); create/chown the state dir and make the WORKDIR
# traversable so uid 10001 can exec the binary copied into it.
RUN adduser -D -u 10001 app \
    && mkdir -p /var/lib/mohawk \
    && chown -R 10001:10001 /var/lib/mohawk \
    && chmod 755 /root

COPY --from=builder /app/node-agent-bin .
COPY --from=builder /app/libmohawk.so .

# Default verifier artifact for strict runtime startup.
# Exports verify_proof(i32) -> i32 and returns 0 (fail-closed default).
COPY cmd/node-agent/verifier.wasm /root/proof_verifier.wasm

# WASM module mount-point
RUN mkdir -p /app/wasm

# Tell the Python SDK where to find the compiled bridge library.
ENV MOHAWK_LIB_PATH=/root/libmohawk.so

EXPOSE 8082 4001

HEALTHCHECK --interval=10s --timeout=3s --start-period=10s --retries=5 \
	CMD wget -q -O - http://localhost:9100/metrics >/dev/null 2>&1 || exit 1

USER 10001

CMD ["./node-agent-bin"]
