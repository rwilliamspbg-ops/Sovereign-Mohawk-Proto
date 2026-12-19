# Security Advisory: Seeded Weight-Update Proof — Length-Extension Break in the Noise-Seed Derivation

**Advisory ID:** ZK-SEEDED-LENEXT-2026-12-03
**Date:** 2026-12-03
**Status:** Fixed and released on `main` in commit `f93a340cf` (PR #496, merged 2026-12-03); the domain-separation tags are present in `internal/zkweight_seeded_derivation.go` (`SeededNoiseSeedTagLabel = "MOHAWK_NOISE_SEED_V2"`) with regression coverage in `internal/zkweight_seeded_privacy_test.go`.
**Severity:** High (confidentiality breach of a private witness value)

---

## 1. Affected component

The optional **seeded** private weight-update mode:

- `internal/zkweight_seeded_derivation.go` — host-side derivations (`SeededSecretCommit`, `SeededNoiseSeed`, `SeededNoiseComponent`).
- `internal/zkweight_seeded_circuit.go` — the in-circuit derivation of the same values.
- `internal/zkweight_seeded_proof.go` — the seeded proof envelope (`magic "SMSD"`).

The **legacy (non-seeded)** `WeightUpdateCircuit` is unaffected: it takes the noise vector as a free witness and never derives a seed from a client secret.

## 2. Affected versions

- Seeded proof envelope **version 1** (the `SMSD` magic with a version byte of `1`).
- All code before this change that derived the seeded values without domain separation, i.e. the derivation stated as `SecretCommit = MiMC(ClientSecret)` and `NoiseSeed = MiMC(ClientSecret, RoundNonce)`.

The seeded mode is **optional**. A deployment that never enabled seeded proofs is not affected by this advisory.

## 3. Impact

`NoiseSeed` is the private per-round seed from which every noise component is derived. Under the old derivation it was **not private against an observer of the public proof envelope**: any party who saw the envelope could recompute `NoiseSeed` byte-exactly.

Concretely, the public envelope serializes both the public `SecretCommit` and the public `RoundNonce`. From those two values an observer could reconstruct the private `NoiseSeed`, and from the seed reconstruct the entire noise vector used for the update. That reduces the seeded mode's noise contribution to a public, observer-computable quantity for that round.

This was an **eavesdropper-level** break, not merely an authorized-verifier issue: the attack required only passive observation of a published proof, and it did not require the client secret, a verifier key, or any privileged position.

Scope of the claim: this advisory does not assert any differential-privacy property, does not assert Gaussian or Laplace sampling (the noise remains deterministic truncated-PRF output), and does not assert that the fixed construction has been formally proved secure.

## 4. Root cause

MiMC, as used here, is a zero-IV Miyaguchi–Preneel construction over an explicitly chained state. After absorbing elements `e1..ek`, the internal state `s_k` is exactly the digest the hasher returns, and the next element continues from that state:

```
digest [e1, e2] = mix (digest [e1]) e2
```

The digest of a prefix is therefore **extendable**: given a digest and the elements that follow, one can continue the chain.

The old seeded construction made the public commitment the chaining state of the private derivation:

```
SecretCommit = MiMC(ClientSecret)              // public
NoiseSeed    = MiMC(ClientSecret, RoundNonce)  // private
```

`MiMC(ClientSecret)` was exactly the chaining state of `MiMC(ClientSecret, RoundNonce)`. This is a textbook length-extension break: the public value is a prefix state of the private value's chain, and the public `RoundNonce` is the remaining element needed to complete it.

## 5. Reproduction

The reproduction is deterministic and requires no credentials, no client secret, and no privileged access. In words:

1. Obtain a seeded proof envelope. It is a public artifact; it contains the `SMSD` magic, a version byte, the public statement (including `SecretCommit` and `RoundNonce`), and the proof bytes.
2. Confirm the envelope's version byte is `1` (the pre-fix format). Envelopes with version byte `2` do not carry the vulnerable derivation.
3. Initialize the MiMC hasher with its zero IV and restore the chaining state directly to the envelope's public `SecretCommit` value (the hasher's state-setting entry point).
4. Write the envelope's public `RoundNonce` into the hasher and finalize.
5. The resulting digest equals the private `NoiseSeed` of that round, byte for byte.
6. Feeding that seed into the per-component derivation reproduces the full noise vector used for the update.

The reproduction was carried out and confirmed byte-exact before the fix, and a regression test accompanies the fix so the break cannot silently return.

## 6. Fix

Each derivation now absorbs a distinct protocol domain tag, and each derivation absorbs its private value **last**:

```
SecretCommit = MiMC(COMMIT_TAG,   ClientSecret)
NoiseSeed    = MiMC(SEED_TAG,     RoundNonce, ClientSecret)
component_i  = MiMC(COMPONENT_TAG, i, NoiseSeed)
```

with the protocol constants:

| Tag | Value |
|---|---|
| `COMMIT_TAG` | `MOHAWK_SECRET_COMMIT_V2` |
| `SEED_TAG` | `MOHAWK_NOISE_SEED_V2` |
| `COMPONENT_TAG` | `MOHAWK_NOISE_COMPONENT_V2` |

Two independent properties follow:

- **Domain separation.** The commitment chain, the seed chain, and the component chain are unrelated chains; a digest from one is not a state of another.
- **Secret-last ordering.** In every derivation the private value is the final element absorbed, so the final state is produced by the private value. No public value can be a chaining state of a private derivation, and therefore no public value can be length-extended into one. In the new seed derivation the only chaining state reachable from public data is the state *before* the secret element, which is not the seed.

The change is to the **keying** of the derivation. The shape of the noise is unchanged: the noise is still the centered low 16 bits of the component digest, in `[-2^15, 2^15-1]`.

This is an engineering repair with a byte-exact reproduction and a regression test behind it. It is **not** a formal security proof, and it does not change what the circuit proves: the circuit still proves a **deterministic** relation only.

## 7. Compatibility break

- The seeded envelope keeps the magic `SMSD`, but the **version byte is bumped from 1 to 2**.
- **Version-1 seeded proofs are explicitly rejected.** They are not silently reinterpreted under the new derivation, and they are not re-verifiable: their public `SecretCommit` was computed under the old, length-extendable construction, so it no longer corresponds to the value the circuit constrains. A version-1 envelope is refused with a message pointing at regenerating the proof under version 2.
- Consequently there is **no** migration path that keeps previously issued seeded proofs valid. Any deployment that issued version-1 seeded proofs must **regenerate** them with version 2.
- Because the derivation changed, the public statement values change for the same `(ClientSecret, RoundNonce)` pair. Prover and verifier must be on the same version of this change.

## 8. Residual risks

1. **The private secret still requires a high-entropy CSPRNG secret.** `SecretCommit` is a *commitment* to a private secret, not a hiding commitment. An observer who can guess `ClientSecret` can confirm the guess by recomputing `SecretCommit`. The domain tag removes the length-extension break; it does not make the commitment hiding against a guesser. The host-side bit-length floor is a length check, not an entropy proof.
2. **The circuit proves facts about a *supplied* nonce.** It does not enforce global nonce uniqueness. That remains an operational control, described in `docs/ZK_NONCE_LIFECYCLE_POLICY.md`.
3. **The new derivation is not a formal security proof.** It removes the length-extension break, with a byte-exact reproduction and a regression test. It is not a machine-checked security argument for MiMC, and it makes no claim about the assumptions the construction rests on.
4. **The formal evidence is structural, not a security proof.** The Lean seeded relation has been re-transcribed for the tagged, secret-last chains. It proves, over a SURROGATE hash model and with no collision-resistance or hardness assumption, that each private element is the final absorbed message, that the public commitment chain is not a chaining-state prefix of either private chain, that the private seed cannot be finished from public state alone, and -- as a negative control -- that the REMOVED shape WAS length-extendable. It does **not** prove anything about the BN254 MiMC algebra, and it is not a machine-checked security argument for the shipped construction. The production repair rests on the byte-exact reproduction and the regression test.
5. **The DP perimeter is unchanged.** The circuit still carries a deterministic bounded PRF noise vector. Nothing here establishes differential privacy, Gaussian or Laplace sampling, Groth16/q-SDH knowledge soundness, or global nonce uniqueness.

## 9. Related documents

- `docs/ZK_WEIGHT_UPDATE_CIRCUIT_SPEC_REPORT.md` — circuit specification and the boundary statements.
- `docs/ZK_FINALIZATION_PLAN.md` — release framing and the compatibility break.
- `docs/ZK_CLARITY_DP_BOUNDARY.md` — what the circuit does and does not claim.
- `docs/ZK_NONCE_LIFECYCLE_POLICY.md` — nonce lifecycle as an operational control.
- `docs/DP_ANALYSIS_ROADMAP.md` — the seeded noise model and its limits.
- `circuits/README.md` — the in-circuit derivation.
