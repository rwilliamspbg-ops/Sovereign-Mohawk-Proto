# PQC oracle-trace migration / dual-signature gate: Lean theorem ↔ Go migration path (matrix rows 8–9, Workstream 4b)

Re-executable evidence package for
`proofs/LeanFormalization/PQCOracleMigration.lean` against
`internal/token/migration_signatures.go` and
`internal/token/ledger.go` (via `Ledger.MigrateWithDualSignatureCryptographic`).

**What this package establishes.** The Lean module migrates the abstract
`PQCSig` / `SignOracle` used by Theorems 7–8 into a bit-tape `UFCMA` scheme:
under `UFCMA (oracleTraceScheme pqc oracle n m k) ε` with `ε < 1`, a
**witnessed** PQC acceptance bit for a message outside the generated query
trace is impossible (`blocks_unwitnessed_acceptance`), and the same forgery
blocks `postEpochAccepts` and `hijackSafe`. The theorem is a migration of
the consumer, not a claim that the finite scheme covers the infinite
`List UInt8` domains: `hqueries` / `hmsg` / `hsig` place the abstract
objects in the encoded window, and outside that window no total injective
bridge exists.

Go pins the concrete gate that the theorem abstracts as `pqc.verify`:
`internal/token` requires a complete legacy+PQC bundle and re-verifies both
signatures over the canonical `MigrationSigningDigest` (domain-separated,
schema-versioned JSON then SHA-256). Four pinned cases: a complete bundle
under the explicit classical `ed25519` PQC label is accepted; a mutated PQC
leg is rejected with `pqc signature verification failed`; an incomplete
bundle is rejected before any crypto with
`cryptographic migration signatures were not provided`; and an otherwise
valid Ed25519 bundle relabelled `ml-dsa-65` is rejected with
`ML-DSA signature verification is not implemented`, pinning that the label
is refused rather than satisfied by Ed25519.

**What it does not establish.** No UF-CMA game is run and no security
reduction is exercised: the Go "PQC" leg is Ed25519 under the explicit
classical `ed25519` label, not ML-DSA, and there is no ML-DSA implementation
in this repository. Every ML-DSA label — `ml-dsa`, `ml-dsa-44`/`65`/`87`,
`mldsa`, and the former `mldsa-ed25519-compat` alias — is rejected with
`ErrMLDSANotImplemented`, so the former alias is no longer an active Go
algorithm and no ML-DSA-labelled bundle is produced as a positive case. The
Lean theorem quantifies over an abstract `PQCSig`/`SignOracle`. The window
witnesses (`n`, `m`, `k`, `hqueries`, `hmsg`, `hsig`, `h_witness`,
`h_fresh`) are not discharged by the Go program; it pins the gate and the
encoding, not the theorem's hypotheses. The migration-signature tests in the
repo exercise real ECDSA P-256 + Ed25519 bundles under the explicit classical
`ed25519` label, but the Lean side never sees them.

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: canonical digest + accept/reject matrix for the dual-signature gate |
| `expected/go_output.json` | Pinned Go output (sha256 `9dcc7b02…fde521a`) |
| `Lean/Bridge.lean` | Theorem references, encoding-window instance, axiom provenance |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `7cb0a41c…b245`) |
| `run.sh` | Re-runs everything and diffs against the pins |

## Pinned Go results (symbol `MHC`, legacy-edge → mldsa-edge, 1.0, nonce 424242)

| case | accepted | error |
|---|---|---|
| valid dual-signature bundle | yes | — |
| tampered PQC leg | no | `pqc signature verification failed` |
| incomplete bundle | no | `cryptographic migration signatures were not provided` |
| ML-DSA label on an otherwise valid Ed25519 bundle | no | `ML-DSA signature verification is not implemented` |

Canonical digest: `db7f623751c5c6fa956e62531f743297ddde4f75e40b121081625e1d6fe3afab`.
PQC public key (fixed Ed25519 seed): `3b6a27bcceb6a42d62a3a8d02a6f0d73653215771de243a63ac048a18b59da29`.
The PQC signature is pinned; the legacy ECDSA key/signature are regenerated
per run (ECDSA is randomized) and only the verify/reject outcomes are pinned.

## Verification (actual, this session)

```
$ go test ./test -run 'TestMigrationSigningDigestFieldSensitivity' -count=1
ok   …/test  0.176s
$ go test ./test -run 'TestUtilityCoinDualSignatureMigrationCryptographic' -count=1
ok   …/test  0.214s
$ bash results/refinement/pqc-oracle-trace/run.sh
… go_output.json matches (sha256 9dcc7b02…fde521a)
… Build completed successfully (N jobs).
… lean_output.txt matches
PASS: PQC oracle-trace bridge reproducible
```

`Lean/Bridge.lean` instantiates the encoding window at
`pqcDecodeSig (pqcEncodeSig 8 42) = 42` and prints axiom provenance for 5
declarations, all `[propext, Classical.choice, Quot.sound]`.

## Run it

```
bash results/refinement/pqc-oracle-trace/run.sh
```

Requirements: Go, Lean 4.30.0-rc2 with Mathlib built. Warm cache: seconds.

## Limits

* **Encoding window**: the Lean theorem requires finite `n`/`m`/`k` and the
  three window hypotheses; the pinned example only exercises 8 bits and the
  value 42. No infinite-domain claim is made.
* **Non-NaN / byte domains**: `List UInt8` and `Nat` are unbounded in the
  legacy API; the theorem's `hqueries`/`hmsg`/`hsig` are exactly the
  restrictions that make the bit-tape bridge total.
* **Model assumptions**: uniform-challenge random oracle, a fixed number `k`
  of signing queries, and `ε < 1` — not an adaptive, real-world RO model;
  the `ε²/q_H` Pointcheval–Stern loss is not recovered.
* **Not proved**: UF-CMA for the production Ed25519/PQC library stack, ML-DSA
  security, that the Go `ml-dsa-65` label means ML-DSA is implemented — it is
  not, since every ML-DSA label is rejected with `ErrMLDSANotImplemented` and
  no ML-DSA implementation exists — or that the attestation/self-attestation
  path is independently reviewed (it is not — see
  `docs/AUDIT_ASSURANCE_STATUS.md`, attestation integrity = **Partial**,
  `self_attested`, `independent_review: false`).