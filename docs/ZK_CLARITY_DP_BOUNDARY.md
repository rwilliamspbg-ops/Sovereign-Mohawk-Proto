# ZK Differential Privacy Boundary & Closeness Statement

**Status:** v1.1 — mechanism layer implemented and tested (`docs/ZK_DP_MECHANISM_ANALYSIS.md`, `internal/dpmechanism`, tier-level accounting, and the sensitivity-aware accountant); the circuit-side non-DP perimeter in §1 is unchanged. This closes the analysis/accounting portion of `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` blocker 3 and traceability-matrix row 49 (`model_verified` with "no DP guarantee") for the mechanism layer, not for the circuit.

**Purpose.** Make the exact DP perimeter of `WeightUpdateCircuitSeeded` unambiguous, so that no downstream claim — audit report, paper, integrator README — can drift into "this circuit proves Gaussian/Laplace noise or (ε,δ)-DP" when it does not. The mechanism layer is now implemented separately; it does not extend the circuit's claim.

---

## 1. Bottom line

`WeightUpdateCircuitSeeded` proves a **deterministic relation**. It does **not** prove that the noise is sampled from a Gaussian or Laplace distribution, and it does **not** establish a differential-privacy guarantee. Any text, badge, paper, or API contract that says or implies "DP", "differential privacy", "Gaussian noise", "Laplace noise", or "(ε,δ)-DP" with respect to the sealed weight update must be understood as referring to a **separate DP mechanism and accounting layer**, not to the circuit itself.

The circuit's noise is a **deterministic centered truncated pseudorandom function (PRF) output** — the low 16 bits of `MiMC(COMPONENT_TAG, i, NoiseSeed)`, shifted into `[-2^15, 2^15-1]`. It is fixed by (ClientSecret, RoundNonce) and the index. It is not sampled from a distribution the prover samples.

---

## 2. What the circuit actually proves (no more, no less)

The circuit relation (mirrors `WeightUpdateCircuitSeeded.Define`) is:

1. `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)` (public commitment to private secret).
2. `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)` (private seed, derived in-circuit).
3. Gradient components are offset-encoded, range-checked to 64 bits.
4. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)`.
5. `sum(g_i^2) <= GradNormBound^2`, with `GradNormBound < 2^63`.
6. `raw_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`; `noise_i = low16(raw_i) - 2^15 ∈ [-2^15, 2^15-1]`.
7. `sum(noise_i^2) <= NoiseNormBound^2`, with `NoiseNormBound < 2^63`.
8. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, g_0+noise_0, ..., g_7+noise_7, DatasetCommitment)`.
9. `DatasetCommitment != 0`.

**Domain separation.** The three seeded derivations carry distinct protocol
tags (`MOHAWK_SECRET_COMMIT_V2`, `MOHAWK_NOISE_SEED_V2`,
`MOHAWK_NOISE_COMPONENT_V2`) and absorb the private secret last, so no public
value is a chaining state of a private derivation. The previous untagged
construction was length-extendable from the public commitment; it was replaced
and seeded proofs of the old version are rejected (proof version 1 -> 2). See
`docs/ZK_SEEDED_PRIVACY_ADVISORY.md`. None of this changes the DP perimeter
stated above: the circuit still proves a deterministic relation only.

**Bound role of `NoiseNormBound`.** It is a 63-bit integer cap on the squared L2 norm of the derived noise vector, expressed in the same Q32.32 fixed-point scaling as the gradient components (`noise_i / 2^32` is the real-valued perturbation). It is an **integer inequality constraint** used by the circuit for binding; it is **not** a calibrated DP scale, and it is **not** a sensitivity-normalized noise magnitude. No distributional assumption (Gaussian/Laplace variance, sensitivity, clipping) is proved by the circuit.

---

## 3. What is NOT proven by the circuit

- Gaussian/Laplace sampling.
- Sensitivity of the clipped gradient.
- Calibrated noise scale (variance vs. sensitivity).
- Rényi/zero-concentrated/differential privacy accountant composition.
- End-to-end privacy accounting (per-client, per-round, per-client privacy loss).
- Reproducibility of the "noise distribution" beyond the PRF guarantee (each seed gives a deterministic vector; there is no per-sample randomness beyond the seed).

---

## 4. DP separation model (two layers, kept apart)

| Layer | Artifact | What it does | DP claim? |
|---|---|---|---|
| **ZK circuit** | `internal/zkweight_seeded_circuit.go` | Proves a deterministic integrity/binding relation over the noised update and bounds. | **No DP.** |
| **DP mechanism + accountant** | `docs/ZK_DP_MECHANISM_ANALYSIS.md` + `internal/dpmechanism` + `internal/rdp_accountant.go` | Clips gradients, derives calibrated noise distribution, composes privacy budget, produces (ε,δ); implemented and unit-tested, production wiring pending. | **Yes — independent.** |

These two layers are composed by the **producer/aggregator**, which is outside the circuit. The mechanism layer is implemented and unit-tested in this change (`docs/ZK_DP_MECHANISM_ANALYSIS.md`, `internal/dpmechanism`, `internal/federation/dp_tier_tracking.go`, and the sensitivity-aware `internal/rdp_accountant.go`); the production training/aggregation wiring and independent audit are still pending. The circuit carries `DPEpsilon` (metadata) and `NoiseNormBound` (integer cap), but those are transport/metadata, not proof of DP.

---

## 5. Decision rule (no-DPM claim before sign-off)

No public statement, code comment, badge, paper, or README may claim "DP", "differential privacy", "Gaussian noise", "Laplace noise", or "(ε,δ)-DP" with respect to the sealed weight update **until**:

1. A separate DP mechanism analysis (`docs/ZK_DP_MECHANISM_ANALYSIS.md`) exists, covering: sensitivity/clipping, distribution, accountant composition, end-to-end implementation. **Met for the mechanism layer** in this change: the analysis, `internal/dpmechanism`, the tier-level accountants, and the sensitivity-aware accountant are implemented and tested.
2. A prototype end-to-end accounting check runs and passes, tied to the existing RDP accountant (`proofs/LeanFormalization/Theorem2RDP.lean`, `Refinement/RDPAccountant.lean`, `Refinement/RDPLogBound.lean`). **Met for the mechanism layer**: `TestPrototypeEndToEndAccounting` passes with plan and accountant epsilon equal at `1.999999999997224` for 50 sampled-Gaussian steps (target 2.0, alpha 10, q 0.2, delta 1e-5).
3. A Go test (see `test/zkweight_seeded_circuit_test.go` additions) verifies the bound-structure mapping and fails on any drift between the DP doc and the circuit. **Already present**: `TestWeightProofSeeded_DPBoundaryBoundStructure` in the existing ZK test suite; it verifies the bound-structure mapping and makes no DP claim. The mechanism tests in this change (`TestSampledGaussianAlpha2MatchesClosedForm`, `TestPlan...`, `TestAccountant...`, `TestMechanism...`, `TestRecordAggregation...`, `TestAggregatorUsesSensitivityInAccounting`) verify the mechanism layer, not the circuit.

Until then, the zone of truth is: "deterministic bounded PRF noise + integrity binding via Groth16." After this change, the zone of truth is the same **for the circuit**; the mechanism layer additionally has its own verified accounting for the Gaussian/sampled-Gaussian mechanism it implements. A DP claim about the sealed weight update still requires the production wiring and audit items below.

---

## 6. Residual risks (seeded mode)

- **The private secret still needs a high-entropy CSPRNG secret.** `SecretCommit` is a public commitment to a private secret; it is not hiding against a low-entropy guesser. The host-side `WeightSeededMinSecretBits = 128` check is a bit-length floor, not an entropy proof.
- **The circuit proves facts about a supplied nonce.** It does not enforce global nonce uniqueness; that remains an operational control (`docs/ZK_NONCE_LIFECYCLE_POLICY.md`).
- **The domain-separated derivation is not a formal security proof.** It removes the length-extension break in the seed keying, with a byte-exact reproduction behind it; it is not a machine-checked security argument for MiMC or for the construction as a whole. See `docs/ZK_SEEDED_PRIVACY_ADVISORY.md`.
- **The mechanism layer has its own residual risks.** Integrator-supplied sensitivity is trusted; coordinator defaults (`noiseMagnitude = 0.001`, `sensitivity = 1.0`) are placeholders; per-tier caps are reporting-only with the global ledger authoritative; `DPConfig.TargetEpsilon` is hardcoded to 2.0; the mechanism is not wired into the production training/aggregation path in this change. See `docs/ZK_DP_MECHANISM_ANALYSIS.md` §7. These risks affect the mechanism layer only; they do not give the circuit a DP guarantee.

None of these residual risks changes the DP perimeter in §1: the circuit still proves a deterministic relation only.

---

## 7. Glossary

- **PRF**: pseudorandom function. A deterministic keyed function whose output is computationally indistinguishable from random to anyone who does not know the key.
- **Bounded noise vector**: a fixed-length vector of small integers whose per-coordinate range is fixed (`[-32768, 32767]` here). "Bounded" may mean "clipped to a range", not "sampled from a distribution with a bounded support".
- **Sensitivity**: the maximum change in a query's output from changing one individual's data. Not proved by the circuit.
- **Q32.32**: fixed-point format with 32 integer bits and 32 fractional bits; public float bounds are scaled by `2^32`. The circuit works on integer values.
