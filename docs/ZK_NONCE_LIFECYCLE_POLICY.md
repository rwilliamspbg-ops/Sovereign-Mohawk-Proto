# Nonce Lifecycle & Replay-Protection Operational Policy

**Status:** v1.0 (policy document). Companion to `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` blocker 4: the circuit proves a statement about the supplied `RoundNonce`, not its uniqueness or replay status across accepted rounds.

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

## 6. Residual risks

- The replay table is an operational control: a lost/reloaded host resets nonce state and can accept a replayed nonce after restart unless the table is persisted (or an epoch bound is used). Persist the table or bound reuse to a short epoch window.
- A per-client nonce namespace requires the host to know the client before issuing a nonce; for anonymous clients, fall back to a global namespace with stricter rotation.
- The policy does not itself prove global nonce uniqueness; that is a deployment assurance, verified only by the multi-host evidence run.
- The seeded mode still requires a high-entropy CSPRNG client secret. The public commitment is not hiding against a low-entropy guesser, and the host-side bit-length floor is not an entropy proof.
- The circuit proves facts about a **supplied** nonce. It does not enforce that the nonce is unused, and it does not enforce uniqueness across accepted rounds.
- The domain-separated derivation (`NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`) removes the length-extension break in the seed keying. It is an engineering fix with a byte-exact reproduction, not a formal security proof of the construction. See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.
