# Nonce Lifecycle & Replay-Protection Operational Policy

**Status:** v1.1 (implementation; multi-host/WAN evidence pending). The control is implemented in `internal/zknonce` (`nonce.go`, `store.go`, `guard.go`) with tests; the policy below remains normative. Companion to `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` blocker 4: the circuit proves a statement about the supplied `RoundNonce`, not its uniqueness or replay status across accepted rounds.

---

## 1. Scope

This policy covers the seed-based update path (`WeightUpdateCircuitSeeded`):

- Client secret generation, storage, and lifetime.
- Per-update nonce generation and uniqueness.
- Replay/failure handling in producer, aggregator, and host.
- Multi-host/WAN evidence collection.

It does **not** cover the legacy `WeightUpdateCircuit` path, which remains a separate low-level API and is out of scope for nonce policy.

---

## 2. Client-side duties (producer)

### 2.1 Secret generation
- Generate `ClientSecret` with a **CSPRNG** (`crypto/rand` in Go, or the host's OS CSPRNG). Minimum 128 bits of entropy; enforce the bit-length floor in code (`WeightSeededMinSecretBits = 128`) but do **not** treat that as an entropy proof.
- Store the secret only in **secure storage** (OS keychain/TCM/TPM-backed store, never in process memory longer than needed). Prune from memory as soon as the proof is produced.

### 2.2 Nonce generation and uniqueness
- Generate `RoundNonce` with a CSPRNG. Enforce: **canonical field element, nonzero, < `fr.Modulus()`**.
- Enforce **uniqueness per (client, round)**: the host/aggregator maintains a **replay table** keyed by a per-client nonce namespace. A duplicate `RoundNonce` for the same client is rejected before proof production, never accepted.
- Nonce uniqueness is an **operational control**, not a circuit property. The circuit only proves that the supplied nonce was used in seed derivation (`NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`).

### 2.3 Round and epoch boundary
- Reset per-client nonce state at each **epoch boundary** only after all in-flight proofs of the prior epoch are confirmed. Never reuse a nonce across an epoch without explicit hand-off.

---

## 3. Host / aggregator duties

### 3.1 Fail-closed routing
- `VerifyWeightProof`/`VerifyWeightProofAgainst` dispatch the seeded envelope by magic. Anything with an unknown magic, version, arity, noncanonical field element, or trailing bytes must be **rejected**, not forwarded.
- The seeded proof path must be selected by `WeightSeededVerifierStatus()` only when the setup provenance is the production key. Missing/invalid proofs must fail closed.

### 3.2 Nonce replay enforcement
- On receipt of a seeded proof + `RoundNonce`, first check the per-client replay table. A duplicate nonce → reject (before any expensive pairing verification).
- If the nonce space is per-client, the host must document the namespace and rotation policy; if global, a single shared map.

### 3.3 Observability
- Emit metrics for: nonce-reuse attempts (rejected), failed self-verification, invalid envelopes, proof verification time, and the setup-provenance status. Surface in Grafana. No secrets in metrics/logs.

---

## 4. Provenance labeling

| Setup status | Meaning | Code symbol |
|---|---|---|
| `development-only` | In-process MPC simulation; key material in one process. | `WeightSeededVerifierStatus()` default. |
| `production` (pending ceremony) | Real distributed ceremony; key shares destroyed; VK pinned. | Set when Option 1/2 is elected per `docs/ZK_TRUSTED_SETUP_DISPOSITION.md`. |

Production callers must select the `production` status; anything else fails closed.

---

## 5. Multi-host / WAN evidence collection

Goals: (1) prove the seeded flow works across hosts, (2) prove nonce lifecycle enforcement, (3) produce reproducible evidence artifacts.

### 5.1 Setup
- Use the existing kind/deploy tooling (`deploy/kubernetes/`, `demo_sovereign_mohawk.sh`) or a 2-host kind cluster with an orchestrator + node agent across two control-plane nodes (or two real hosts on a LAN/WAN link).
- Pin the gnark-crypto and Go toolchain versions in the deploy manifest.

### 5.2 End-to-end run
1. Start the stack, verify `WeightSeededVerifierStatus()` reports the production/dev key as applicable.
2. Run the producer (client) on host A and aggregator on host B. Seeded update must verify end-to-end.
3. Inject a **nonce-reuse probe**: send a duplicate `RoundNonce` from the same client and assert the aggregator rejects it (replay table). Record the rejection log/metric.
4. Inject a **tampered-proof probe**: bit-flip a public field element in the envelope and assert rejection.
5. Run the existing full Go test suite on the multi-host stack and capture `go test ./... -count=1`.

### 5.3 Evidence artifacts
- `results/ops/seeded-multihost-<date>-sha.json` (statement, envelope, verify result, timings).
- `results/ops/seeded-replay-probe-<date>.log` (replay rejection).
- `results/ops/seeded-tamper-probe-<date>.log`.
- `go test ./... -count=1` summary + any failures.

### 5.4 Pass criteria
- No seeded proof rejected for a valid, nonce-unique update.
- Duplicate/nonce-unique-violation and tampered proofs are rejected.
- All Go tests pass; no new test failures on the multi-host path.

---

## 6. Implementation status (v1.1)

The control is implemented in `internal/zknonce` (`nonce.go`, `store.go`, `guard.go`) and exercised by unit, concurrency, persistence, and envelope-format tests. This section records what is shipped, what it guarantees, and what it does not.

### 6.1 Control map

| Concern | Implementation |
|---|---|
| Nonce generation and field conversion | `Generate`, `NonceFromField`, `FieldFromNonce`, `Key.Valid` (`nonce.go`) |
| Atomic per-key admission | `Store.Reserve` (`MemoryStore`, `FileStore`) |
| Durable append-only ledger | `FileStore` (JSONL, fsync per mutation, reload/validate on open) |
| Reserve/commit/reject lifecycle | `Guard`, `Token` (`guard.go`) |
| Envelope binding | `TestNonceLedgerIntegrationWithSeededEnvelope` decodes the real `SMSD` v2 envelope and extracts `RoundNonce` |

### 6.2 Semantics

- `Reserve` is atomic: exactly one caller wins a `(ClientID, Epoch, Nonce)`; all others get `ErrReplay`. A released nonce is **not** reusable; a retry must mint a fresh nonce and produce a fresh proof because the seeded noise is derived from the nonce.
- `Commit` binds a 32-byte proof hash. Committing the same hash twice is idempotent; committing a different hash is a replay. A committed proof cannot be released.
- `Release` is for a definitive verification/failure path. It is idempotent but terminal for the nonce. A forgotten reservation stays in the ledger and blocks replay (fail closed).
- `FileStore` appends and fsyncs each mutation before acknowledging; a corrupt or out-of-order log fails closed at open. It is single-writer/single-host. `MemoryStore` is for tests and ephemeral use only.
- No eviction is implemented. A bounded store fails closed with `ErrFull`; unbounded log growth is a follow-up GC/compaction task.

### 6.3 Integration contract

1. Authenticate the client and take `ClientID` from the session, never from the envelope.
2. Decode the seeded envelope, extract `RoundNonce`, and call `Guard.Begin` **before** pairing verification.
3. Verify with `VerifyWeightProofAgainst` (or the equivalent production verifier). On accept, `Token.Commit(SHA-256(encoded proof))`. On a definitive rejection, `Token.Release(reason)`.
4. Never commit on a timeout, ambiguous I/O, or "probably valid". If the process crashes between reserve and commit, the reservation blocks replay until retention/GC; that is the intended fail-closed behavior.
5. The ledger records acceptance, not validity: the caller must ensure the preceding verification actually succeeded.

### 6.4 Metrics

`Guard.Stats()` returns `Reserved`, `Committed`, `Released`, `Replays`, `Errors`, and `Size`. Map these to Prometheus counters/gauge and alert on `replays > 0`, `errors > 0`, and unbounded size growth. The package does not emit metrics itself.

### 6.5 Tests / evidence

- `go test ./internal/zknonce -count=1` — PASS: nonce generation/parsing, memory lifecycle, release terminality, 100-goroutine single-winner replay, bounded store, invalid input, file persistence/restart, corrupt/malformed log rejection, idempotent commit, guard flows, and stats.
- `go test ./test -run '^TestNonceLedgerIntegrationWithSeededEnvelope$' -count=1 -v` — PASS: envelope decode + guard commit/replay, including a different nonce accepted as a new key.
- `go vet ./internal/zknonce ./test` — PASS.
- Race detector: **not run locally** (CGO/gcc unavailable on this Windows host). `go test -race` is the CI gate; the 100-goroutine test is written for it. `NOT-YET-MEASURED` here.
- Multi-host/WAN: **NOT-YET-MEASURED.** `FileStore` is single-host; the two-host/WAN run in section 5 remains outstanding.

## 7. Production wiring (v1.1 integration)

### 7.1 Integration map

- **Producer.** `zkprover.ProduceWeightProof` returns `(encoded proof, WeightStatement)`. The statement carries the seeded public inputs, including `RoundNonce` and `SecretCommit`; it is the aggregator's expected statement. The producer only produces and self-checks the proof; it does not reserve or commit a nonce.
- **Aggregator acceptance.** `batch.Aggregator` with `NonceStore` configured exposes `ProcessRoundWithNonce(ctx, authenticatedClientID, epoch, mode)`. That method calls `SeededNonceGate.Accept` and then the existing round bookkeeping. The legacy `ProcessRound` fails closed when a nonce store is configured and a seeded proof is present; it is not a bypass. The unguarded path remains available only when no nonce store is configured (legacy/test).
- **Gate.** `SeededNonceGate.Accept` decodes the `SMSD` envelope, extracts `RoundNonce`, builds `zknonce.Key{ClientID, Epoch, Nonce}` from the **authenticated** client ID and epoch, performs an idempotent lookup, reserves before verification, verifies the proof with the existing repository verifier, commits `SHA-256(encoded proof)`, and runs the bookkeeping. On verification/commit failure it releases with `verification_failed`; a released nonce is not reusable. A repeat of the same committed proof is idempotent (lookup committed with the same hash); a different proof for the same key is rejected before verification.
- **Identity/epoch source.** The client ID must come from the authenticated RPC/transport identity (the production caller's authenticated session/`SourceNodeID` after authentication), and the epoch from the authenticated request. The aggregator does not infer them from the proof, the remote address, or an unauthenticated `SourceNodeID`. Missing/empty client ID or zero epoch is a fail-closed configuration error. The `cmd/fl-aggregator` currently accepts gradients, not weight proofs, and `rpc_handler.go` does not consume `GradientMessage.Proof` as a seeded weight proof; this wiring is at the `batch.Aggregator` acceptance boundary. Connecting a future RPC proof endpoint to `ProcessRoundWithNonce` is the remaining production integration.
- **Observability.** `mohawk_nonce_lifecycle_total{result}` (`committed`, `idempotent`, `rejected`, `replay`) and `mohawk_nonce_release_total{reason}` (`verification_failed`, `error`). Labels are fixed values. Logs use a SHA-256 prefix of the client ID and truncated nonce/proof hashes; no client secret, raw nonce, or raw proof is logged.
- **Tests.** Duplicate nonce rejection, idempotent commit, failure release, reserve-before-verify/bypass, identity/seeded-proof fail-closed, token commit idempotence, and `TestSeededNonceGate_RealProof` (tagged `zkintegration`; real Groth16 proof, ~65s including one-time setup). The tagged test exercises both the gate and `ProcessRoundWithNonce`.

### 7.2 Store requirements

- `Reserve` must be atomic and durable enough that a restart cannot silently forget a reservation. `Commit`/`Release` must be durable before they return.
- `FileStore` is an append-only, fsynced, single-writer/single-host ledger. It is suitable for a single authoritative writer. It is not a multi-host consensus store.
- `MemoryStore` is for tests and single-process ephemeral use only; it must not be the only replay protection in production.
- Multi-host deployments need an external linearizable store (etcd/Consul/consensus KV/DB unique constraint) or a single authoritative writer per client. Two independent stores can both accept the same nonce; this is the remaining multi-host gap.

### 7.3 Crash-recovery order

`Reserve` (durable) -> `Verify` -> `Commit` (durable) -> `Ack`.

- Crash after `Reserve` before `Commit`: the entry is reserved. A restart rejects the same key (fail-closed). Do not auto-release while a verification may be in flight; an operator must confirm no in-flight attempt, or the client mints a fresh nonce and proof. Auto-releasing a reservation could reopen a replay window.
- Crash after `Commit` before `Ack`: the entry is committed with the proof hash. A retry with the same encoded proof is idempotent (lookup committed same hash). A retry with a different proof for the same key is rejected as replay. If the client lost the proof/statement, mint a fresh nonce and produce a fresh proof.
- The idempotent lookup is the retry path; it does not re-verify or re-reserve for the same committed proof hash.
- A lost/reloaded host with a local-only `FileStore` loses its nonce state; the multi-host gap above applies. Persist the ledger or bind reuse to an epoch window with an external store.

## 8. Residual risks

- `FileStore` is single-writer/single-host. Two hosts with independent stores can both accept the same nonce. Multi-host production requires a linearizable shared ledger (etcd/Consul/Redis transaction/consensus KV) or a single authoritative writer per client; this is a deployment requirement, not something the file store provides.
- The ledger is only as durable as its storage. A lost host loses its local file store unless it is replicated/backed up; restart replay protection then depends on the external store or an epoch bound.
- No GC/compaction: the append-only log grows without bound in v1.1. A retention/GC policy must be added before high-volume production use, and GC must never remove a record for a nonce that can still be accepted.
- The ledger trusts the caller's commit decision. A caller that commits without a successful verification, or releases after a successful but uncommitted acceptance, breaks the guarantee.
- Client identity must be authenticated. A client can choose its own `ClientID`; the ledger prevents nonce reuse within a claimed identity, not identity spoofing.
- Released nonces require fresh proofs; this is a utility cost of fail-closed replay protection. The circuit derives noise from the nonce, so reusing it would also reuse the same noise.
- The policy does not itself prove global nonce uniqueness; that is a deployment assurance, verified only by the multi-host evidence run.
- The replay table is an operational control: the `FileStore` persists and fsyncs, but a lost host's local copy is still lost unless the external store is durable. Persist the table or bound reuse to a short epoch window.
- A per-client nonce namespace requires the host to know the client before issuing a nonce; for anonymous clients, fall back to a global namespace with stricter rotation.
- The seeded mode still requires a high-entropy CSPRNG client secret. The public commitment is not hiding against a low-entropy guesser, and the host-side bit-length floor is not an entropy proof.
- The circuit proves facts about a **supplied** nonce. It does not enforce that the nonce is unused, and it does not enforce uniqueness across accepted rounds.
- The domain-separated derivation (`NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`) removes the length-extension break in the seed keying. It is an engineering fix with a byte-exact reproduction, not a formal security proof of the construction. See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.
