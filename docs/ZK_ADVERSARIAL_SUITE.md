# Seeded ZK Adversarial Conformance Suite

Status: implemented for `WeightUpdateCircuitSeeded` (Groth16/BN254, gnark).

This suite separates three claims that are often conflated:

1. **Relation conformance** — the seeded relation and its negative controls are
   stated and checked in Lean (`proofs/LeanFormalization/SeededWeightUpdate.lean`).
2. **Implementation conformance** — the Go production prover/verifier implements
   that relation for the tested public fields, witnesses, and boundaries
   (`test/zkweight_seeded_adversarial_test.go`).
3. **Groth16 cryptographic soundness** — the circuit relation being satisfiable
   does **not** prove Groth16 knowledge soundness. That remains an external
   assumption (`Groth16KnowledgeSound`: q-SDH/AGM plus the QAP encoding and the
   model-to-circuit correspondence). No test in this PR claims to prove it.

A Go test can attempt forgeries and can show that a real verifying key rejects a
proof from a circuit missing a constraint. It cannot prove the cryptographic
assumption or the QAP encoding. The long-running mutant differential is the
closest thing to a soundness-relevant test here: it proves that the removed
gradient-norm assertion is load-bearing for the real VK. It is still not a proof
of Groth16 soundness.

## Fast matrix (PR gate)

Test: `TestWeightProofSeededAdversarialFastMatrix` in
`test/zkweight_seeded_adversarial_test.go`.

```bash
go test ./test -run TestWeightProofSeededAdversarialFastMatrix -v -count=1 -timeout 15m
```

The test uses the production prover/verifier (`zkprover.GnarkProver` /
`internal.ProveWeightUpdateSeeded` / `internal.VerifyWeightUpdateSeeded`), one
valid setup, and writes a compact manifest to `results/zk-adversarial/latest.json`
(gitignored; CI uploads it). Last run: **22/22 passed**, 18,341 constraints,
208.95 s wall. The manifest includes per-case expected/actual, error class,
statement/proof SHA-256, and the Lean theorem where one exists.

| Group | Cases | Result | What it covers |
|---|---:|---|---|
| Public-input binding | 9 | reject | Every public field mutated by +1, both in the original envelope and in a re-encoded proof; the re-encode path exercises the Groth16 public inputs, not just an envelope equality check. |
| Replay | 2 | reject | A valid proof from client A/round N replayed against a different valid client B/round N+1 statement (different model-before, dataset commitment, nonce, secret, and bounds), both directions, envelope and re-encoded Groth16. |
| Boundaries | 7 | mixed | Baseline accept; `GradNormBound=2^62` accept; `GradNormBound=2^63` reject; zero gradients + `2^63` reject; `NoiseNormBound=2^62` accept; `NoiseNormBound=2^63` reject; one gradient `2^63-1` with bound `2^63-1` accept. |
| Groth16 soundness attack | 4 | reject | Malicious prover with the real proving key and witnesses violating the gradient norm, noise norm, gradient range, or dataset-nonzero constraint. Dataset zero is rejected at derivation; the others fail constraint satisfaction during proving. |

The boundary cases with `2^62` are **accepted** because the circuit enforces the
63-bit range, and the fixture's actual norms are far below `2^62`; that is an
in-range but vacuous bound. It is policy-dependent, not a circuit bug. If the
protocol later adopts a practical cap, the circuit/verifier and these expected
results need a deliberate update.

The negative controls map to Lean as follows: `GradNormBound`/`NoiseNormBound`
at `2^63` to `seededWeight_grad_norm_bound_out_of_range_rejected` and
`seededWeight_noise_norm_bound_out_of_range_rejected`; the small-bound and
out-of-range cases to `seededWeight_grad_norm_violation_rejected`,
`seededWeight_noise_norm_violation_rejected`, and
`seededWeight_gradient_out_of_range_rejected`; dataset zero to
`seededWeight_zero_dataset_rejected`; the maximum-gradient accept and baseline
completeness to `seededWeight_completeness`. The Go test does not invoke Lean;
these names are the expected-result oracle mapping.

The earlier boundary probe recorded the production prover's constraint indexes
for the one-past cases: `#4884` for the `2^63` gradient bound and `#6472` for
the `2^63` noise bound. The fast manifest records the stable outcome
(prover error/reject) rather than depending on gnark's internal index numbering.

## Long mutant differential (nightly/manual)

Test: `TestWeightUpdateCircuitSeeded_MutantGradientNormRejectedByRealVK` in
`internal/zkweight_seeded_circuit_adversarial_test.go`, build tag
`zkadversarial`.

```bash
go test -tags zkadversarial ./internal \
  -run TestWeightUpdateCircuitSeeded_MutantGradientNormRejectedByRealVK \
  -v -count=1 -timeout 25m
```

The mutant `weightUpdateCircuitSeededNoGradNorm` is a test-only copy of the real
`Define` with **only the gradient-norm inequality assertion removed**; the
gradient range checks, model hash, norm accumulation, noise norm, update hash,
and dataset-nonzero constraint are retained. A witness with a small
`GradNormBound` but a large gradient norm is a valid witness for the mutant and
an invalid witness for the real circuit.

Last run: real circuit 18,341 constraints, mutant 16,753; the inequality
assertion's compiled cost is 1,588 constraints. Real setup 208,382 ms, mutant
setup 197,671 ms, total 406.37 s. The mutant VK accepts the proof; the real VK
rejects it. Manifest:
`results/zk-adversarial/mutant-gradient-norm.json` (proof SHA-256
`53b91080f93494ade6b3be0f4f864a618968f2aa2fd40a7828dcd0742d7b4544`,
statement SHA-256
`d362c494e02ea067e2838836d02d71ab8448a059c004fe0997dd9609aee55941`).

This is the mutant-differential pattern: the mutant VK accepts the violating
witness (control), and the real VK rejects it. If the real VK accepted, the
constraint would not be load-bearing or the VK/circuit pairing would be wrong.
It is not a Groth16 soundness proof; it is evidence that one constraint is
enforced by the real verifier.

The mutant test is process-local and expensive (two trusted setups, ~3.5 min
each), so it is a separate nightly/manual job, not part of the fast PR matrix.
The same pattern can be repeated for the dataset-nonzero, secret-commitment, and
noise-seed assertions; each needs its own setup and one removed assertion.

## How to run

Fast (PR):

```bash
go test ./test -run TestWeightProofSeededAdversarialFastMatrix -v -count=1 -timeout 15m
```

Long (nightly/manual):

```bash
go test -tags zkadversarial ./internal \
  -run TestWeightUpdateCircuitSeeded_MutantGradientNormRejectedByRealVK \
  -v -count=1 -timeout 25m
```

The manifests are written under `results/zk-adversarial/`; that path is
gitignored by repo policy, so CI uploads it as an artifact. Curated snapshots
from these runs are committed under `docs/zk-adversarial/` for review.

## Claim surface

| Claim | Status | Evidence |
|---|---|---|
| Seeded relation and negative controls | Formal (Lean) | `SeededWeightRelation` 13 conjuncts; `seededWeight_*_rejected`/`seededWeight_completeness` in `proofs/LeanFormalization/SeededWeightUpdate.lean`. |
| Production Go implementation matches the relation on the tested inputs | Tested | 22/22 fast matrix cases; mutant differential for the gradient-norm assertion. |
| Groth16 knowledge soundness | External assumption | `Groth16KnowledgeSound` (q-SDH/AGM) plus QAP encoding and model-to-circuit correspondence; not proved here. |
| The gradient-norm assertion is load-bearing in the real VK | Tested (mutant differential) | Mutant VK accepts; real VK rejects; 18,341 vs 16,753 constraints. |

The existing Lean formalization proves the relation and negative controls; it
does not prove Groth16 soundness. `Groth16KnowledgeSound` in
`proofs/Refinement/ZKCircuit.lean` is an explicit structure hypothesis, never
an axiom. A full formal proof would need the external formal-snarks/Mathlib
stack (the repo's Mathlib 4.30.0-rc2 cannot adopt formal-snarks, which pins
Mathlib 4.33.0), the QAP encoding, and the model-to-circuit correspondence;
that is a separate, larger effort and an external-audit item.