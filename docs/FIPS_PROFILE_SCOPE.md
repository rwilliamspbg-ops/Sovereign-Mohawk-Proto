# FIPS Profile Scope and Crypto Module Inventory

> **Scope banner (2026-12-18).** This is a planning/engineering mapping of FIPS-aligned controls, not a FIPS 140-2/140-3 validation or certificate and not a legal opinion. The repository does not claim FIPS certification; see the explicit non-claims in `docs/CLAIM_BOUNDARY_V1.md` (section 3).

## Profile Scope Statement

This repository currently enforces a transitional FIPS posture with Go runtime FIPS mode controls:

- Transitional baseline: FIPS 140-2 aligned operational controls where applicable.
- Target state: FIPS 140-3 aligned release evidence and module-boundary inventory.

Production profile requirements:

- `GODEBUG=fips140=on`
- `MOHAWK_FIPS_REQUIRED=true`
- Runtime startup gate must fail if FIPS is required and unavailable.

## Cryptographic Module Boundary Inventory

| Boundary | Primary Files | Cryptographic Role | Notes |
| --- | --- | --- | --- |
| Runtime startup FIPS gate | `internal/startup/fips.go`, `cmd/orchestrator/main.go` | Enforce runtime FIPS posture and startup policy | Blocks startup when required mode is not enabled |
| TLS control plane | `cmd/orchestrator/main.go`, `internal/tpm/tpm.go` | mTLS server/client channel security | Covered by FIPS regression TLS handshake test |
| Manifest and migration signatures | `internal/manifest/manifest.go`, `internal/token/migration_signatures.go` | Ed25519 + ECDSA signature verification paths | Migration digest/signature path fuzz and property tests included |
| TPM attestation signature path | `internal/tpm/tpm.go`, `cmd/tpm-metrics/main.go` | TPM quote signing and verification modes | XMSS mode posture tracked in readiness checks |
| WASM hot-reload integrity | `internal/pyapi/api.go`, `internal/wasmhost/integrity.go` | Required hash + signature verification before load | Rejects unsigned or hash-mismatched inline reload payloads |

## Algorithm Usage Table

| Use Case | Algorithms | Enforcement |
| --- | --- | --- |
| TLS transport and control plane | TLS 1.2+ with platform crypto provider | `test/fips_regression_test.go` |
| Legacy migration signature path | ECDSA P-256 SHA-256 | `test/pqc_migration_fuzz_test.go` and `test/utility_coin_test.go` |
| PQC migration compatibility path | Ed25519 under the explicit classical `ed25519` label; ML-DSA-44/65/87 verified for real via circl v1.6.3 (packed FIPS 204 keys/signatures), scoped to one fixed-seed round-trip rather than an ACVP/FIPS 204 corpus — public `mldsaXX.SignTo`/`Verify` frames each message as a 0x00 0x00 prefix followed by M, while circl's checked-in sigVer corpus signs M directly, so that corpus is not driven through public Verify (driving it through public Verify rejects 9 of its 45 positives under v1.6.3/v1.6.5); the ACVP-format vectors in `internal/token/migration_signatures_mldsa_acvp_test.go` are self-consistent with that public API framing, not independent official ACVP vectors, and are ordinary Go test coverage rather than pinned output; generic `ml-dsa`/`mldsa` and the deprecated `mldsa-ed25519-compat` alias still rejected with `ErrMLDSANotImplemented` | `test/pqc_migration_fuzz_test.go` |
| TPM identity signatures | XMSS mode default, RSA fallback compatibility | Readiness and TPM metrics checks |
| WASM hot-reload provenance | SHA-256 + Ed25519 | `internal/wasmhost/integrity_test.go` |

## Evidence Artifacts

- `results/go-live/evidence/fips_evidence_bundle_2026-04-05.md`
- `results/go-live/attestations/fips_evidence_bundle.json`
- `scripts/fips_runtime_check/main.go`
- `test/fips_regression_test.go`
