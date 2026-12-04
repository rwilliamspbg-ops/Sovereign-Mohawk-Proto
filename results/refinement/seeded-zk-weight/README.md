# Seeded weight-update circuit: Lean relation ↔ Go MiMC derivation (matrix row 49, cf. rows 21–22)

Re-executable evidence package for `proofs/LeanFormalization/SeededWeightUpdate.lean`
against `internal/zkweight_seeded_derivation.go` and
`internal/zkweight_seeded_circuit.go`.

**What this package establishes.** The production seeded mode derives
`SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`,
`NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)` and
`component_i = MiMC(COMPONENT_TAG, i, NoiseSeed)` — the private element is
absorbed last, so the published commitment is not a chaining prefix of the
private seed (the removed legacy length-extension shape is the negative
control). Go pins the concrete MiMC digests and the centred-16-bit noise
values for secret `2^200` and nonce `0xDEADBEEF`; the values match the repo's
own `TestSeededDerivationGoldenVectors` exactly. Lean proves the chain
relations (`mimcNewNoiseSeed_absorbsSecretLast`,
`seededNoiseSeed_notResumableFromPublicState`,
`seededWeight_noise_seed_determined`), the 16-bit window theorem, and the
circuit's accept/bind/refinement statements — with **no axioms** for the
tag-distinctness and non-resumability results.

The repo's Go tests additionally compile the seeded circuit and check that
the host-derived assignment satisfies it (`TestSeededCircuitMatchesHostDerivation`)
and that tampering with any of the five derived values is rejected. That is
constraint satisfaction, not a proof.

**What it does not establish.** Groth16/q-SDH knowledge soundness, the real
110-round MiMC constants (Mathlib cannot reproduce gnark-crypto's sha3-derived
`seed`-derived constants; Lean treats them as a parameter), or a real trusted
setup (in-process simulated MPC in dev; production fails closed). Lean does
not evaluate MiMC at all, so no digest is cross-checked *by Lean* — the
digests are Go-side pins, and Lean proves structure about the same derivation
shape. The 16-bit window is a Lean theorem about the model's truncated
component; the Go program pins 8 concrete instances of the same mapping, not
a proof.

## Files

| Path | Purpose |
|---|---|
| `cmd/main.go` | Go entrypoint: MiMC digests + 8 centred noise components for the pinned secret/nonce |
| `expected/go_output.json` | Pinned Go output (sha256 `707ba865…1a3c`) |
| `Lean/Bridge.lean` | Window instantiations, chain theorems, axiom provenance |
| `expected/lean_output.txt` | Pinned Lean output (sha256 `57faff5c…e268`) |
| `run.sh` | Re-runs everything and diffs against the pins |

## Pinned Go results (secret `2^200`, nonce `0xDEADBEEF`)

| value | hex / integer |
|---|---|
| `SecretCommit` | `2457bd457f3596f53587407fd55e86d327abb61af462fcd73793a85181131902` |
| `NoiseSeed` | `0a06c60615af6a53ce4a8e32886570598e24ffb33efec256f14715219227b202` |
| `component_3` full | `2bd2c82128f96ec37ad666b4e0b3f566a646cacc8d7af4191d4508817aed046e` |
| `component_3` centred | `-31634` |
| centred components 0–7 | `-22217, -10569, -27922, -31634, -12169, -12258, 22312, 25978` |

All eight are inside `[-32768, 32767]`; the seed changes when the nonce does.
The three top values match the repo golden test; the centred values are the
circuit's low-16-bit mapping (`NoiseSeedBits = 16`).

## Verification (actual, this session)

```
$ go test ./internal -run 'TestSeededDerivationGoldenVectors|TestSeededLegacyDerivationVectors' -count=1
ok   …/internal  0.184s
$ go test ./internal -run 'TestSeededCircuitMatchesHostDerivation|TestSeededCircuitRejectsTamperedDerivation' -count=1
ok   …/internal  0.236s
$ bash results/refinement/seeded-zk-weight/run.sh
… go_output.json matches (sha256 707ba865…1a3c)
… Build completed successfully (N jobs).
… lean_output.txt matches
PASS: seeded ZK weight-update bridge reproducible
```

`Lean/Bridge.lean` instantiates `seededNoiseComponent_window` at index 3 and
`seededNoiseVector_window` at seed 0, and prints axiom provenance for 7
declarations: six depend on `[propext, Classical.choice, Quot.sound]` and
`LeanFormalization.seededDomainTags_pairwiseDistinct` depends on **no axioms**.

## Run it

```
bash results/refinement/seeded-zk-weight/run.sh
```

Requirements: Go, Lean 4.30.0-rc2 with Mathlib built. Warm cache: seconds.

## Limits

* **Encoding window**: 8 concrete indices (0–7) and two abstract chain
  theorems; the circuit's `WeightGradientCount` is not exhausted.
* **Non-NaN / field elements**: all values are BN254 scalar-field elements
  (`< p`); the Lean model works over `ZMod p`, and the 16-bit window is on
  the *modelled* component, not on the 256-bit MiMC digest.
* **Model assumptions**: the real 110-round cipher's constants are a
  parameter (not reproduced); the circuit is modelled, not executed by Lean;
  the MPC ceremony is simulated in dev.
* **Not proved**: Groth16/q-SDH knowledge soundness, completeness/soundness
  of the *real* prover/verifier stack, privacy of the noise (the seeded
  noise is a deterministic PRF, not Gaussian/Laplace, and is **not** a DP
  guarantee), and any statement about production setup.