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
schema-versioned JSON then SHA-256). Five pinned cases: a complete bundle
under the explicit classical `ed25519` PQC label is accepted; a complete
bundle with a genuine ML-DSA-65 leg (circl v1.6.3, packed FIPS 204
keys/signatures, fixed seed) is accepted too; a mutated PQC leg is rejected
with `pqc signature verification failed`; an incomplete bundle is rejected
before any crypto with
`cryptographic migration signatures were not provided`; and an otherwise
valid Ed25519 bundle relabelled `ml-dsa-65` is rejected by the ML-DSA verifier
with a packed-key-size error (`... public key is 32 bytes, want 1952 ...`),
pinning that Ed25519 material cannot satisfy an ML-DSA label and that the
label is not reported as unimplemented.

**What it does not establish.** No UF-CMA game is run and no security
reduction is exercised. ML-DSA-44/65/87 are verified for real with
github.com/cloudflare/circl v1.6.3 using packed FIPS 204 keys/signatures, but
this package pins one fixed-seed ML-DSA-65 round-trip, not a parameter-set
sweep or an ACVP-style corpus: circl's checked-in sigVer vectors pass its
internal compatibility path, not the public `Verify` API. Generic
`ml-dsa`/`mldsa` labels (no parameter set) and the deprecated
`mldsa-ed25519-compat` alias are still rejected with
`ErrMLDSANotImplemented`; Ed25519 is accepted only under the explicit
classical `ed25519` label and never satisfies an ML-DSA label. The Lean
theorem quantifies over an abstract `PQCSig`/`SignOracle`. The window
witnesses (`n`, `m`, `k`, `hqueries`, `hmsg`, `hsig`, `h_witness`,
`h_fresh`) are not discharged by the Go program; it pins the gate and the
encoding, not the theorem's hypotheses. The migration-signature tests in the
repo exercise real ECDSA P-256 + Ed25519 bundles under the explicit classical
`ed25519` label and ML-DSA-44/65/87 round-trips through circl, but the Lean
side never sees them.

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: canonical digest + accept/reject matrix for the dual-signature gate |
| `expected/go_output.json` | Pinned Go output (sha256 `bd967d19…b723`) |
| `Lean/Bridge.lean` | Theorem references, encoding-window instance, axiom provenance |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `7cb0a41c…b245`) |
| `run.sh` | Re-runs everything and diffs against the pins |

## Pinned Go results (symbol `MHC`, legacy-edge → mldsa-edge, 1.0, nonce 424242)

| case | accepted | error |
|---|---|---|
| valid dual-signature bundle (Ed25519 PQC leg) | yes | — |
| valid ML-DSA-65 bundle (circl, packed FIPS 204) | yes | — |
| tampered PQC leg | no | `pqc signature verification failed` |
| incomplete bundle | no | `cryptographic migration signatures were not provided` |
| ML-DSA-65 label on an otherwise valid Ed25519 bundle | no | `ml-dsa "ml-dsa-65" public key is 32 bytes, want 1952 (packed FIPS 204 public key)` |

Canonical digest: `db7f623751c5c6fa956e62531f743297ddde4f75e40b121081625e1d6fe3afab`.
PQC public key (fixed Ed25519 seed): `3b6a27bcceb6a42d62a3a8d02a6f0d73653215771de243a63ac048a18b59da29`.
Both PQC legs are deterministic (Ed25519; ML-DSA-65 with `randomized=false`
from a fixed seed), so their keys and signatures are pinned — the ML-DSA-65
key is 1952 bytes and its signature 3309. The legacy ECDSA key/signature are
regenerated per run (ECDSA is randomized) and only the verify/reject outcomes
are pinned.

## Verification (actual, this session)

```
$ go test ./test -run 'TestMigrationSigningDigestFieldSensitivity' -count=1
ok   …/test  0.176s
$ go test ./test -run 'TestUtilityCoinDualSignatureMigrationCryptographic' -count=1
ok   …/test  0.214s
$ bash results/refinement/pqc-oracle-trace/run.sh
… go_output.json matches (sha256 bd967d19…b723)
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
* **Not proved**: UF-CMA for the production Ed25519/ML-DSA library stack, ML-DSA
  security, or that one fixed-seed ML-DSA-65 round-trip covers the FIPS 204 /
  ACVP test vectors. circl's checked-in sigVer corpus is still not driven through
  the public Verify API here (public Verify rejects 9 of its 45 positives under
  circl v1.6.3/v1.6.5 because the public API signs 0x00 0x00 || M while the
  corpus signs M). The repo's ACVP-format ML-DSA vectors in
  `internal/token/migration_signatures_mldsa_acvp_test.go` are self-consistent
  with that public API framing, not independent official ACVP vectors, and are
  ordinary Go test coverage rather than part of this package's pinned output.
  Nor is the attestation/self-attestation path independently reviewed (it is not — see
  `docs/AUDIT_ASSURANCE_STATUS.md`, attestation integrity = **Partial**,
  `self_attested`, `independent_review: false`).