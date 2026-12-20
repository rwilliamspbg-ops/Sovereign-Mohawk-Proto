# ZK Weight-Update Circuit Specification and Validation Report

**Branch:** `feat/zk-private-seed-migration`
**Main merge:** `origin/main` merged locally; see repository history for the merge commit.
**Circuit reviewed:** production `WeightUpdateCircuitSeeded` (gnark/Groth16/BN254)
**Compatibility circuit:** legacy `WeightUpdateCircuit` remains a separate low-level API.
**Report status:** benchmark and test results below were produced on the merged feature branch.

## Executive summary

The production `zkprover.GnarkProver` proves the seeded circuit. The prover receives gradients and a private client secret; it does not accept caller-supplied noise. Inside the circuit, the client secret and public round nonce derive a private seed, and indexed MiMC outputs are truncated to centered 16-bit values. The public statement binds the model transition, norm bounds, DP epsilon, dataset commitment, update hash, secret commitment, and round nonce.

This proves a deterministic relation. It does **not** prove that the generated noise is sampled from a Gaussian or Laplace distribution, and it does **not** establish a differential-privacy guarantee. A separate DP mechanism analysis (`docs/ZK_DP_MECHANISM_ANALYSIS.md`) specifies the Gaussian/sampled-Gaussian mechanism and its accounting; it does not change the circuit's deterministic noise model or its lack of a DP proof. The Groth16 setup currently uses an in-process development simulation rather than an independent-party ceremony. The seeded circuit relation is modeled in Lean (see `docs/ZK_WEIGHT_UPDATE_COMPLETION_PLAN_FINAL.md`), and that formalization has been re-transcribed for the domain-separated, secret-last chains; it is stated over a SURROGATE hash model with no hardness assumption, so it is not a machine-checked security proof of the current construction.

## Scope and implementation map

| Concern | Implementation |
|---|---|
| Seeded circuit constraints and host helpers | `internal/zkweight_seeded_circuit.go` |
| Seeded proof framing and public-statement validation | `internal/zkweight_seeded_proof.go` |
| Production SDK-facing prover and verifier | `internal/zkprover/gnark.go` |
| Node-side producer and self-verification | `internal/zkprover/produce.go` |
| Aggregator dispatch | `internal/zkweight_circuit.go`, called from `internal/batch/aggregator.go` |
| Simulator example | `cmd/simulate/main.go` |
| Regression tests | `test/zkweight_seeded_circuit_test.go`, `internal/zkprover/gnark_test.go`, `test/zkweight_produce_test.go` |
| Seeded measurements | `cmd/zkweightseededbench`, `internal/zkprover/seeded_benchmark_test.go`, `.github/workflows/zk-seeded-circuit-gate.yml` |
| Legacy circuit | `internal/zkweight_circuit.go::WeightUpdateCircuit` and its legacy proof framing |

The seeded proof has its own magic/version and verifier setup. `VerifyWeightProof` and `VerifyWeightProofAgainst` dispatch the seeded envelope based on its magic while retaining the legacy wire format. The legacy circuit implementation and its fixtures are unchanged by the seeded implementation.

## Statement and witness

### Public inputs

The seeded circuit has nine public statement values:

1. `ModelHashBefore`: prior model state hash.
2. `ModelHashAfter`: model state hash derived by the circuit.
3. `DatasetCommitment`: nonzero commitment to the training data/batch.
4. `GradNormBound`: maximum gradient L2 norm, encoded in the existing Q32.32 integer convention.
5. `DPEpsilon`: epsilon metadata, encoded in the existing Q32.32 integer convention.
6. `NoiseNormBound`: maximum noise L2 norm, encoded in the existing Q32.32 integer convention.
7. `UpdateHash`: hash of the noised update and dataset commitment.
8. `SecretCommit`: `MiMC(COMMIT_TAG, ClientSecret)` (domain-separated; see *Circuit relation*).
9. `RoundNonce`: public per-update nonce included in seed derivation.

The circuit has nine named public statement values. gnark reports ten public variables because its compiler includes the constant-one wire; the privacy test asserts that count.

### Private witness

- `ClientSecret`: private field element; the host API rejects values whose bit length is below `WeightSeededMinSecretBits` (128 bits).
- `NoiseSeed`: private field element constrained to `MiMC(SEED_TAG, RoundNonce, ClientSecret)`.
- `Gradients[8]`: signed fixed-point integer components represented in-circuit with a `2^63` offset encoding.
- `TrainingSteps`: private 32-bit Go value supplied to the circuit hash chains.

The seeded witness type intentionally has no `Noise` array. The prover rejects a nonempty legacy `PrivateInputs.Noise` slice, preventing accidental use of unconstrained caller-selected noise in this prover path.

## Circuit relation

Let `H` be gnark's BN254 MiMC hash, `C = ClientSecret`, `r = RoundNonce`, and `g_i` be the decoded signed gradient components. The seeded mode uses three **domain-separated** MiMC chains, each of which absorbs its private value **last**:

| Derivation | Construction | Protocol tag |
|---|---|---|
| Public secret commitment | `SecretCommit = H(COMMIT_TAG, C)` | `MOHAWK_SECRET_COMMIT_V2` |
| Private per-round noise seed | `NoiseSeed = H(SEED_TAG, r, C)` | `MOHAWK_NOISE_SEED_V2` |
| Per-component noise | `raw_i = H(COMPONENT_TAG, i, NoiseSeed)` | `MOHAWK_NOISE_COMPONENT_V2` |

1. **Client-secret commitment:**
   `SecretCommit = H(COMMIT_TAG, C)`.
2. **Private seed derivation:**
   `NoiseSeed = H(SEED_TAG, r, C)`.
3. **Gradient component encoding:** each witness component is range-checked after offset encoding to 64 bits, then decoded as `encoded_i - 2^63` for hashing and norm arithmetic.
4. **Model transition:**
   `ModelHashAfter = H(ModelHashBefore, TrainingSteps, g_0, ..., g_7)`.
5. **Gradient norm:**
   `sum(g_i^2) <= GradNormBound^2`; the bound is range-checked to 63 bits.
6. **Noise derivation:**
   `raw_i = H(COMPONENT_TAG, i, NoiseSeed)`. The circuit takes the low 16 bits and centers them:
   `noise_i = low16(raw_i) - 2^15`, so `noise_i ∈ [-32768, 32767]`.
7. **Noise norm:**
   `sum(noise_i^2) <= NoiseNormBound^2`; the bound is range-checked to 63 bits.
8. **Update binding:**
   `UpdateHash = H(DPEpsilon, TrainingSteps, g_0 + noise_0, ..., g_7 + noise_7, DatasetCommitment)`.
9. **Dataset binding:** `DatasetCommitment != 0`.

The Go implementation computes the same MiMC chains and low-bit centering to derive the public statement and witness assignment. `DeriveWeightNoiseFromSeed` bounds indices to the fixed eight-component vector.

### Why the derivation is domain-separated and secret-last

The previous construction was `SecretCommit = MiMC(ClientSecret)` (public) and `NoiseSeed = MiMC(ClientSecret, RoundNonce)` (private). MiMC here is a zero-IV Miyaguchi-Preneel Merkle-Damgard chain, so the digest returned by `Sum()` is the chaining state for the next element: `digest[e1, e2] = mix(digest[e1], e2)`. `MiMC(ClientSecret)` was therefore *exactly* the chaining state of the seed derivation. Because the proof envelope serializes both the public `SecretCommit` and the public `RoundNonce`, an observer could restore `SecretCommit` as the MiMC state, absorb `RoundNonce`, and reproduce the private `NoiseSeed` byte-exactly — a length-extension break, reproduced byte-exactly. That was an eavesdropper-level break, not merely an authorized-verifier issue.

Each derivation now absorbs its own protocol tag, and each absorbs the private `ClientSecret` **last**, so no public value is a chaining state of a private derivation and no public value can be length-extended into one. The tags are protocol constants; changing them changes the public statement and invalidates previously issued proofs. See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.

### Encoding and bounds

- Gradient components use the established signed offset encoding and 64-bit component check.
- Gradient and norm arithmetic operates on encoded integer values; `EncodeFixedPoint` scales public float bounds by `2^32`.
- `EncodeFixedPoint` accepts real-valued magnitudes **strictly below** `2^31` in absolute value; `+2^31` and `-2^31` are rejected. The bound is checked against `2^31` exactly and the scaled value is converted through `big.Float`, so the `int64` range check no longer admits the overflowing boundary value `2^63`.
- Seeded noise is a centered 16-bit integer in the same integer representation as Q32.32 gradient components; the corresponding real-valued perturbation is `noise_i / 2^32`. It is not sampled as a float and then re-encoded. `NoiseNormBound` is Q32.32-scaled, so its integer bound must be interpreted in the same scaled units. The circuit enforces only this integer inequality; it does not interpret it as a calibrated DP scale.
- The host requires a nonnegative canonical field-element client secret with at least 128 bits, and a nonzero canonical field-element nonce. These checks reject field-reduction aliases but do not prove entropy, secure storage, or global/per-client nonce uniqueness.
- Eight values in the centered 16-bit range fit within the existing 64-bit component representation. A norm bound still must be selected in the same arithmetic units and large enough for the intended derived vector.

## Proof envelope and verification

The seeded proof envelope is:

```text
magic "SMSD" | version (1 byte) | arity (2-byte big-endian, value 8)
| 9 public field elements (32-byte big-endian each) | serialized Groth16 proof
```

The magic is unchanged; the **version byte is 2**. The nine fields are ordered as listed under Public inputs. `DecodeWeightSeededProof` rejects short frames, wrong magic/version/arity, and noncanonical field elements `>= fr.Modulus()`. The seeded verifier rejects trailing bytes after Groth16 proof deserialization. `VerifyWeightSeededProofAgainst` compares all nine public values to the expected statement before pairing verification.

The aggregator-facing `WeightStatement` is used as a transport wrapper for the seeded public values. It does not contain the private secret or seed. The proof envelope does not carry either private value.

### Compatibility break: seeded proof version 1 -> 2

The seeded envelope version byte was bumped from **1 to 2** alongside the derivation change. Version-1 seeded envelopes are **explicitly rejected**, with a distinct error naming the pre-domain-separation derivation; they are *not* silently reinterpreted under the new derivation, because the two derivations produce different statements for the same inputs. Consequences:

- A seeded proof issued by the pre-change code **does not verify** against the current verifier and cannot be made to; it must be regenerated by the prover.
- The magic `SMSD` is retained, so the dispatch between the legacy and the seeded envelope is unchanged; only the version byte distinguishes the two seeded generations.
- The legacy `WeightUpdateCircuit` path and its proof framing are unaffected by this bump.

No claim is made that previously issued seeded proofs remain verifiable; they do not.

## Production path

1. A client generates a secret and per-update nonce, computes `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`, and retains the secret privately.
2. Client passes public commitments/metadata and gradients plus private `ClientSecret` to `GnarkProver`; caller-supplied noise is rejected.
3. `ProveWeightUpdateSeeded` derives the statement and internal noise, builds the witness, proves, and frames the result.
4. `ProduceWeightProof` decodes the seeded statement and self-verifies before returning proof plus statement.
5. `WeightSeededVerifierStatus` identifies the seeded circuit's setup provenance. The producer and aggregator select this status for seeded proof envelopes; missing or invalid proofs fail closed. While provenance is `single_party_dev`, production mode fails closed.

The checked-in simulator uses `crypto/rand` to create a fresh secret and nonce for its sample run. The library does not persist secrets or track nonce reuse across clients/rounds; production callers must implement both controls.

## Tests and validation

Seeded tests cover:

- honest prove/verify round trip;
- binding of `SecretCommit` and `RoundNonce`;
- reflection and compiled-witness checks that `ClientSecret`/`NoiseSeed` are private and the named statement values are public;
- rejection of undersized/noncanonical secrets and zero/noncanonical nonce;
- rejection of noncanonical framed field values;
- centered 16-bit noise range;
- free-form noise rejection in the production prover;
- production producer self-check, explicit seeded aggregator route, legacy aggregator path, and tampered proof rejection.

Validation commands:

```powershell
go test ./test -run '^(TestWeightProofSeeded_.*|TestWeightUpdateCircuitSeeded_.*|TestWeightSeededProof_.*|TestDeriveWeightNoiseFromSeed.*)$' -count=1 -v
go test ./internal/zkprover ./internal/zkprovenance ./test -run '^(TestGnarkProver.*|TestProduceWeightProof.*|TestWeightProofSeeded_.*|TestWeightUpdateCircuitSeeded_.*|TestWeightSeededProof_.*|TestDeriveWeightNoiseFromSeed.*|TestBatchAggregator_ZKWeightSeededProof)$' -count=1 -v
go test ./... -count=1
go vet ./...
```

### Results on the merged feature branch

- Focused seeded/prover/producer/aggregator tests: PASS.
- `go test ./... -count=1`: PASS across all packages.
- `go vet ./...`: PASS.
- Benchmark command: `go run ./cmd/zkweightseededbench -out results/zk`.
- Latest artifact: `results/zk/weight-proof-seeded-latest.json`.
- Last tracked artifact (`2026-12-02T20:47:20Z`, **pre-domain-separation**): 20,981 constraints; raw Groth16 proof 164 bytes; encoded envelope 459 bytes; setup 112,745.45 ms (one run); proving 3 iterations, 278.048 ms total / 92.6827 ms mean; verification 50 iterations, 66.685 ms total / 1.3337 ms mean. Prove/verify values are short-run, one-host measurements, not stable baselines.
- The domain-separated derivation changed the circuit, so the tracked artifact above is **stale** for the current code. The current tracked artifact (`weight-proof-seeded-latest.json`, 2026-12-03) gives **18,341 constraints**, raw Groth16 proof 164 bytes, encoded envelope 459 bytes, setup 131,746.089 ms (single in-process run), mean prove 80.19333 ms (3 iterations), mean verify 0.90236 ms (50 iterations); the 2026-12-04 re-run gives the same constraints/proof/envelope with setup 95,418.322 ms, mean prove 65.816333 ms (3 iterations), and mean verify 0.73916 ms (50 iterations). Prove/verify/setup values remain short-run, one-host measurements, not stable baselines. Regenerate the tracked artifact with `go run ./cmd/zkweightseededbench -out results/zk`.

## Benchmark methodology and results

Run the seeded production-path benchmark command:

```powershell
go run ./cmd/zkweightseededbench -out results/zk
```

The command reports circuit constraints, complete encoded proof size, setup time, mean prove time, and mean verify time separately from the legacy-circuit artifact. It writes a latest JSON snapshot and a timestamped snapshot. The current sample is short-run and host-specific; treat it as a smoke measurement rather than a stable baseline.

The Go test benchmarks also expose `BenchmarkGnarkSeededProve` and
`BenchmarkGnarkSeededVerify`; setup has a separate `WeightSeededCircuitConstraintCount` call. Do not compare seeded results to legacy measurements as if they were the same circuit, proof format, or witness.

## Security, privacy, and trust boundaries

- **Not a DP proof:** deterministic centered truncated-MiMC output is not Gaussian or Laplace sampling. Sensitivity/clipping, distribution, accountant composition, and end-to-end implementation need independent review before claiming differential privacy.
- **Seed secrecy is not automatic:** minimum bit length does not prove entropy. Client must use a CSPRNG, secure storage, and a non-reused per-update nonce policy.
- **Nonce lifecycle is not enforced globally:** the circuit proves a statement about the supplied nonce, not uniqueness across accepted rounds.
- **Commitment privacy:** `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)` is public. A low-entropy secret is vulnerable to offline guessing; the bit-length floor is not an entropy proof. The domain tag removes the length-extension break but does not make the commitment hiding against a guesser.
- **The new derivation is not a formal security proof.** Removing the length-extension break is an engineering fix with a byte-exact reproduction and regression test behind it; it is not a machine-checked security argument for MiMC, and it says nothing about the assumptions the construction rests on.
- **Setup is development-only:** `mpcSetupBN254` simulates contributions in one process. It is not a distributed trusted setup ceremony, and the process holds the toxic waste. Production mode fails closed while provenance is `single_party_dev`, so the shipped ZK path is not production-usable yet.
- **Legacy placeholder is default-deny (2026-12-19):** the retired fixed `genesisVK` identity (zero public inputs, no circuit) is refused by `VerifyProof` with `ErrGenesisPlaceholderRejected` unless `MOHAWK_ALLOW_GENESIS_PLACEHOLDER=1`; production mode always wins. This report covers the statement-bound seeded circuit; the legacy placeholder path is not a substitute and attests to no data.
- **Typed envelope errors and the header fix (2026-12-19):** malformed/truncated envelopes return `ErrWeightMalformedProof` (bad magic/version/arity, noncanonical field elements, truncation, trailing bytes), a statement mismatch returns `ErrWeightStatementMismatch`, and a pairing failure returns `ErrWeightProofRejected`; there is no `(false, nil)` and no panic on short frames. The weight header carries 7 public inputs (previously 6), which fixes the remote panic on short frames.
- **Aggregator-supplied statement (open gap):** the aggregator verifies the proof against the caller-supplied `WeightStatement`. The circuit binds that statement, but the verifier trusts the caller's statement, so a malicious aggregator can request verification of an arbitrary well-formed statement; the proof is not an attestation that the statement is the one the client intended.
- **Cross-epoch replay (open gap):** the nonce ledger keys on `(client, epoch, nonce)` while the circuit binds only `RoundNonce` and `SecretCommit`, with no epoch, participant, or domain separation. A proof from an earlier epoch can therefore be replayed under a later epoch when the ledger sees a fresh key; cross-epoch replay is still accepted.
- **Formal scope:** Lean row 49 records a formal seeded relation re-transcribed for the tagged, secret-last chains, with a negative control proving the removed shape was length-extendable. It is stated over a SURROGATE hash model with no collision-resistance or hardness assumption, so it establishes the structural shape of the fix and NOT a machine-checked security proof for MiMC. The legacy Theorem 5 relation still covers the legacy circuit only.
- **Cryptographic soundness:** Groth16/q-SDH knowledge soundness for this compiled R1CS remains an external assumption, not a Lean theorem.
- **No independent audit or WAN evidence:** neither is created by local unit tests or benchmarks.
- **The DP mechanism is a separate layer, implemented but not production-wired.** `docs/ZK_DP_MECHANISM_ANALYSIS.md` specifies the Gaussian/sampled-Gaussian mechanism, the RDP accountant, calibration, and the tier-level/global accounting; `internal/dpmechanism` is implemented and tested, and `TestPrototypeEndToEndAccounting` passes with plan and accountant epsilon equal at `1.999999999997224` (50 steps, target 2.0, alpha 10, q 0.2, delta 1e-5). The production training/aggregation wiring, independent audit, and multi-host evidence remain. The circuit's seeded 16-bit noise is unchanged and is still not DP.

## Remaining release blockers

1. External security audit and independent penetration test.
2. Production-grade independent-party setup ceremony or an approved alternative.
3. Separate DP mechanism analysis and end-to-end accounting validation — **in progress (this PR)**: analysis, mechanism, prototype, and tests are implemented; remaining: production wiring, independent audit, and multi-host evidence.
4. Multi-host/WAN deployment evidence and replay/nonce-lifecycle operational policy.
5. ~~Re-transcription of the Lean seeded relation for the domain-separated, secret-last derivation~~ Closed 2026-12-03 (`f93a340cf`); matrix row 49 covers the shipped construction.
