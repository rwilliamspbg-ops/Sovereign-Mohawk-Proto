# ZK Weight-Update Circuit (Pillar 1)

## Status

`circuits/src/main.nr` is the **specification**: a Noir 1.0 circuit that compiles
in CI (`nargo compile` + `nargo test`, `.github/workflows/noir-circuit-check.yml`).
It is not wired to a prover and has no Go binding.

The executable circuit is **`internal/zkweight_circuit.go`**
(`WeightUpdateCircuit`, gnark / Groth16 / BN254), ported from this specification
and wired into `internal/zkprover`, `internal/batch` and `internal/pyapi`. See
`docs/ZK_FINALIZATION_PLAN.md` for the backend decision and its rationale.

## Public inputs

- `model_hash_before: Field` — hash of the model before training.
- `model_hash_after: Field` — hash of the model after training.
- `dataset_commitment: Field` — commitment to the local training batch.
- `grad_norm_bound: Field` — maximum allowed L2 norm of the gradient.
- `dp_epsilon: Field` — differential-privacy budget.
- `update_hash: Field` — hash of the compressed update sent to the aggregator.

## Private inputs

- `gradients: [Field; 8]` — the computed gradient vector.
- `noise: [Field; 8]` — DP noise added before compression.
- `training_steps: u32` — number of local SGD steps.

## Constraints (what `main.nr` actually implements)

1. **Training occurred**:
   `model_hash_after == pedersen_chain(model_hash_before, training_steps, gradients)`.
2. **Norm bound**: each `gradients[i]` is range-checked to 64 bits, and
   `sum(gradients[i]^2) <= grad_norm_bound^2` is compared in `u128`.
3. **Update hash binding**:
   `update_hash == pedersen_chain(dp_epsilon, training_steps, gradients[i]+noise[i]…, dataset_commitment)`.
4. **Dataset binding**: `dataset_commitment != 0`.

The gnark port uses MiMC instead of pedersen, and Q32.32 fixed-point components
instead of raw field elements; see the encoding contract in
`internal/zkweight_circuit.go`.

## Not implemented (do not cite)

- `dp_delta` is **not** a public input of `main.nr`. Earlier revisions of this
  README listed it; the circuit has no such parameter.
- There is **no compression step** and no
  `update_hash == hash(compress(noisy_grad))` constraint. Constraint 3 hashes
  the noised gradients directly; nothing models a compressor.
- There is **no range proof and no committed randomness seed** for the DP noise.
  Beyond the 64-bit range check, `noise` is an unconstrained private input, so
  the circuit does not verify that the noise distribution was calibrated.

## Optional seeded Go mode

`internal/zkweight_seeded_circuit.go` defines a separate
`WeightUpdateCircuitSeeded`. `internal/zkprover.GnarkProver` and
`ProduceWeightProof` use this seeded mode; the aggregator dispatches its
separate framed proof format to the seeded verifier. The legacy
`WeightUpdateCircuit` implementation and proof format remain available as a
separate low-level compatibility API. The seeded circuit keeps `ClientSecret`
and `NoiseSeed` private and constrains
`NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`. Public inputs include
`SecretCommit = MiMC(COMMIT_TAG, ClientSecret)` and `RoundNonce`. Each
derivation carries its own protocol tag (`MOHAWK_SECRET_COMMIT_V2`,
`MOHAWK_NOISE_SEED_V2`, `MOHAWK_NOISE_COMPONENT_V2`) and absorbs the private
secret last, so no public value can be length-extended into a private
derivation. The earlier untagged form was length-extendable from the public
commitment; see `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`. The seeded envelope
version byte was bumped 1 -> 2 and version-1 seeded proofs are rejected.

The optional mode truncates each MiMC-derived noise PRF output to its low 16
bits and centers it in `[-2^15, 2^15-1]`. It proves only deterministic centered
truncated-PRF noise (uniform-ish); it does not prove Gaussian or Laplace noise.
This circuit alone provides no differential-privacy guarantee. Any DP claim
requires separate analysis of the sampling distribution, sensitivity, clipping,
composition, and the complete implementation.

The seeded mode has separate proving/verifying key state and a versioned
proof envelope. Setup is an in-process development simulation, not a production
ceremony. Client secrets must come from a CSPRNG and be stored securely; the
prover checks only a minimum bit length and nonzero nonce, not entropy or global
nonce uniqueness.

The tracked seeded benchmark artifact is
`results/zk/weight-proof-seeded-latest.json`. It has been regenerated for the
domain-separated derivation: **18,341 constraints**, a 459-byte encoded
envelope, with the prove / verify / setup means recorded in the artifact (one
sample: 80.19 ms mean proving, 0.902 ms mean verification, 131.7 s setup).
These samples used a handful of prove and a few tens of verify iterations on
one host; they are not stable baselines.
Regenerate via `go run ./cmd/zkweightseededbench -out results/zk` or the
dedicated seeded CI gate.

## Verification

The seeded and legacy Groth16 verifiers use pairing checks; invalid or missing proofs fail closed. A missing or invalid
proof causes the update to be rejected (fail-closed) — see
`internal/batch/aggregator.go`.

Historical measurement of the legacy gnark circuit (8 gradients, 11,165 constraints, BN254):
verify **1.703 ms**, prove **55.50 ms**, proof **164 B** (encoded **395 B**),
one-time trusted setup **76.8 s**. Source: `results/zk/weight-proof-latest.json`, regenerated by
`cmd/zkweightbench` in `.github/workflows/zk-circuit-gate.yml`.

## Open items

- Proving time on transformer-scale models is unmeasured; scope MLP/CNN first.
- The trusted setup is an in-process MPC simulation, not a distributed ceremony.
- Formal link: `proofs/LeanFormalization/Theorem5Cryptography.lean` models the
  legacy relation only. The seeded circuit relation and Groth16/q-SDH soundness
  are not yet formalized.
- Seeded benchmark: `go run ./cmd/zkweightseededbench -out results/zk`; CI uploads
  its artifact separately from the legacy circuit measurement.
