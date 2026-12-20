# Transport Layer — MRC Multi-Path Spraying

**Status**: Real content as of 2026-11-04; verified against commit `9d9181a22`.

## 1. What is implemented

Multi-path packet spraying (MRC) with PQC hybrid KEX for transport security.

- Implementation: `internal/transport/` (MRC adapter), `internal/network/` (hybrid KEX).
- KEX: x25519-mlkem768 hybrid (PQC).
- Health monitoring: `HealthCheckRequest` / `HealthCheckResponse` in the federation proto.

## 2. How it works

- Gradients are split into chunks and sprayed across multiple network paths for availability and throughput.
- Each path is authenticated (mTLS + PQC KEX).
- Receiver reassembles chunks (see `STREAMING_AGGREGATOR.md`).

## 3. Configuration / fallbacks

- QUIC is not enabled in the current adapter (`internal/transport/interface.go` marks it future); MRC over TCP is the path. Deployment profiles set `MOHAWK_DISABLE_QUIC`, but no in-tree Go code reads it — treat QUIC as not enabled until that is wired.
- Badge: "MRC Transport Multi-Path Spraying".

## 4. Cross-references

- Federation protocol: `docs/architecture/FEDERATION_PROTOCOL.md`
- Security: `docs/security/THREAT_MODEL.md` (tampering, DoS)
- API: `docs/api/GRPC_FEDERATION.md`
