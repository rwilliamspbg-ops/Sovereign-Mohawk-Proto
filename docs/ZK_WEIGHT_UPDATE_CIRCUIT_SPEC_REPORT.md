# ZK Weight-Update Circuit Specification and Validation Report

**Branch:** `feat/zk-private-seed-migration`
**Main merge:** `origin/main` merged locally; see repository history for the merge commit.
**Circuit reviewed:** production `WeightUpdateCircuitSeeded` (gnark/Groth16/BN254)
**Compatibility circuit:** legacy `WeightUpdateCircuit` remains a separate low-level API.
**Report status:** benchmark and test results below were produced on the merged feature branch.

## Executive summary

The production `zkprover.GnarkProver` proves the seeded circuit. The prover receives gradients and a private client secret; it does not accept caller-supplied noise. Inside the circuit, the client secret and public round nonce derive a private seed, and indexed MiMC outputs are truncated to centered 16-bit values. The public statement binds the model transition, norm bounds, DP epsilon, dataset commitment, update hash, secret commitment, and round nonce.

This proves a deterministic relation. It does **not** prove that the generated noise is sampled from a Gaussian or Laplace distribution, and it does **not** establish a differential-privacy guarantee. The Groth16 setup currently uses an in-process development simulation rather than an independent-party ceremony. The seeded circuit relation is not yet modeled in Lean.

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
8. `SecretCommit`: `MiMC(ClientSecret)`.
9. `RoundNonce`: public per-update nonce included in seed derivation.

The circuit has nine named public statement values. gnark reports ten public variables because its compiler includes the constant-one wire; the privacy test asserts that count.

### Private witness

- `ClientSecret`: private field element; the host API rejects values whose bit length is below `WeightSeededMinSecretBits` (128 bits).
- `NoiseSeed`: private field element constrained to `MiMC(ClientSecret, RoundNonce)`.
- `Gradients[8]`: signed fixed-point integer components represented in-circuit with a `2^63` offset encoding.
- `TrainingSteps`: private 32-bit Go value supplied to the circuit hash chains.

The seeded witness type intentionally has no `Noise` array. The prover rejects a nonempty legacy `PrivateInputs.Noise` slice, preventing accidental use of unconstrained caller-selected noise in this prover path.

## Circuit relation

Let `H` be gnark's BN254 MiMC hash, `C = ClientSecret`, `r = RoundNonce`, and `g_i` be the decoded signed gradient components.

1. **Client-secret commitment:**
   `SecretCommit = H(C)`.
2. **Private seed derivation:**
   `NoiseSeed = H(C, r)`.
3. **Gradient component encoding:** each witness component is range-checked after offset encoding to 64 bits, then decoded as `encoded_i - 2^63` for hashing and norm arithmetic.
4. **Model transition:**
   `ModelHashAfter = H(ModelHashBefore, TrainingSteps, g_0, ..., g_7)`.
5. **Gradient norm:**
   `sum(g_i^2) <= GradNormBound^2`; the bound is range-checked to 63 bits.
6. **Noise derivation:**
   `raw_i = H(NoiseSeed, i)`. The circuit takes the low 16 bits and centers them:
   `noise_i = low16(raw_i) - 2^15`, so `noise_i ∈ [-32768, 32767]`.
7. **Noise norm:**
   `sum(noise_i^2) <= NoiseNormBound^2`; the bound is range-checked to 63 bits.
8. **Update binding:**
   `UpdateHash = H(DPEpsilon, TrainingSteps, g_0 + noise_0, ..., g_7 + noise_7, DatasetCommitment)`.
9. **Dataset binding:** `DatasetCommitment != 0`.

The Go implementation computes the same MiMC chains and low-bit centering to derive the public statement and witness assignment. `DeriveWeightNoiseFromSeed` bounds indices to the fixed eight-component vector.

### Encoding and bounds

- Gradient components use the established signed offset encoding and 64-bit component check.
- Gradient and norm arithmetic operates on encoded integer values; `EncodeFixedPoint` scales public float bounds by `2^32`.
- Seeded noise is a centered 16-bit integer in the same integer representation as Q32.32 gradient components; the corresponding real-valued perturbation is `noise_i / 2^32`. It is not sampled as a float and then re-encoded. `NoiseNormBound` is Q32.32-scaled, so its integer bound must be interpreted in the same scaled units. The circuit enforces only this integer inequality; it does not interpret it as a calibrated DP scale.
- The host requires a nonnegative canonical field-element client secret with at least 128 bits, and a nonzero canonical field-element nonce. These checks reject field-reduction aliases but do not prove entropy, secure storage, or global/per-client nonce uniqueness.
- Eight values in the centered 16-bit range fit within the existing 64-bit component representation. A norm bound still must be selected in the same arithmetic units and large enough for the intended derived vector.

## Proof envelope and verification

The seeded proof envelope is:

```text
magic "SMSD" | version (1 byte) | arity (2-byte big-endian, value 8)
| 9 public field elements (32-byte big-endian each) | serialized Groth16 proof
```

The nine fields are ordered as listed under Public inputs. `DecodeWeightSeededProof` rejects short frames, wrong magic/version/arity, and noncanonical field elements `>= fr.Modulus()`. The seeded verifier rejects trailing bytes after Groth16 proof deserialization. `VerifyWeightSeededProofAgainst` compares all nine public values to the expected statement before pairing verification.

The aggregator-facing `WeightStatement` is used as a transport wrapper for the seeded public values. It does not contain the private secret or seed. The proof envelope does not carry either private value.

## Production path

1. A client generates a secret and per-update nonce, computes `SecretCommit = MiMC(ClientSecret)`, and retains the secret privately.
2. Client passes public commitments/metadata and gradients plus private `ClientSecret` to `GnarkProver`; caller-supplied noise is rejected.
3. `ProveWeightUpdateSeeded` derives the statement and internal noise, builds the witness, proves, and frames the result.
4. `ProduceWeightProof` decodes the seeded statement and self-verifies before returning proof plus statement.
5. `WeightSeededVerifierStatus` identifies the seeded circuit's setup provenance. The producer and aggregator select this status for seeded proof envelopes; missing or invalid proofs fail closed.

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
- Latest measurement (`2026-12-02T20:47:20Z`): 20,981 constraints; raw Groth16 proof 164 bytes; encoded envelope 459 bytes; setup 112,745.45 ms (one run); proving 3 iterations, 278.048 ms total / 92.6827 ms mean; verification 50 iterations, 66.685 ms total / 1.3337 ms mean. Prove/verify values are short-run, one-host measurements, not stable baselines.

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
- **Commitment privacy:** `SecretCommit = MiMC(ClientSecret)` is public. A low-entropy secret is vulnerable to offline guessing; the bit-length floor is not an entropy proof.
- **Setup is development-only:** `mpcSetupBN254` simulates contributions in one process. It is not a distributed trusted setup ceremony, and the process holds the toxic waste.
- **Formal gap:** Lean row 49 tracks the seeded production implementation but explicitly does not claim a formal seeded relation. Existing Theorem 5 relation covers the legacy circuit only.
- **Cryptographic soundness:** Groth16/q-SDH knowledge soundness for this compiled R1CS remains an external assumption, not a Lean theorem.
- **No independent audit or WAN evidence:** neither is created by local unit tests or benchmarks.

## Remaining release blockers

1. External security audit and independent penetration test.
2. Production-grade independent-party setup ceremony or an approved alternative.
3. Separate DP mechanism analysis and end-to-end accounting validation.
4. Multi-host/WAN deployment evidence and replay/nonce-lifecycle operational policy.
5. A Lean relation for the seeded circuit, if the project elects to claim formal correspondence.
