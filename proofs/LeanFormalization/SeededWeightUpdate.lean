import Mathlib
import LeanFormalization.Common
import LeanFormalization.Theorem5Cryptography
import LeanFormalization.Theorem5MiMCFormalization

/-!
# Seeded Weight-Update Circuit Relation (`WeightUpdateCircuitSeeded`)

This module formalizes the relation proved by the **production** weight-update
circuit `WeightUpdateCircuitSeeded` (gnark / Groth16 / BN254), the seeded
private-noise mode used by `internal/zkprover.GnarkProver`.

It is the seeded counterpart of the legacy `WeightUpdateCircuit` section in
`LeanFormalization/Theorem5Cryptography.lean` (traceability-matrix row 21) and
of its spec-vs-implementation refinement in `Refinement/ZKCircuit.lean`
(row 22).

## What the circuit actually constrains

`WeightUpdateCircuitSeeded.Define` (`internal/zkweight_seeded_circuit.go`)
constrains, for a public statement and a private witness:

1. `SecretCommit = MiMC(ClientSecret)` -- the public commitment to the private
   client secret.
2. `NoiseSeed = MiMC(ClientSecret, RoundNonce)` -- the private noise seed,
   derived in-circuit from the secret and the **public** round nonce.
3. every gradient component is range-checked to 64 bits in the circuit's
   `2^63`-offset encoding, i.e. the decoded signed value lies in
   `[-2^63, 2^63)`.
4. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)`.
5. `GradNormBound` is range-checked to 63 bits and
   `sum(g_i^2) <= GradNormBound^2`.
6. `raw_i = MiMC(NoiseSeed, i)`; the circuit takes the low 16 bits and centres
   them, so `noise_i = low16(raw_i) - 2^15` lies in `[-2^15, 2^15-1]`.
7. `NoiseNormBound` is range-checked to 63 bits and
   `sum(noise_i^2) <= NoiseNormBound^2`.
8. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, g_0+n_0, ..., g_7+n_7,
   DatasetCommitment)`.
9. `DatasetCommitment != 0`.

The decisive structural difference from the legacy circuit is clauses 2 and 6:
**the noise is not a witness input.** It is forced to be a deterministic
function of `(ClientSecret, RoundNonce)`. `seededWeight_noise_determined`
below proves that two witnesses agreeing on the client secret agree on the
derived noise vector, so a prover cannot select the noise independently of its
secret -- exactly the property the legacy `WeightUpdateCircuit` (whose `Noise`
was a free witness array) did not have.

The model is faithful to the Go circuit in the points that matter:

* the model hash is `MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)`, where
  the gradients are the *decoded* signed values (the circuit subtracts the
  `2^63` offset before hashing, and `DeriveWeightSeededStatement` hashes the
  raw witness gradients) -- same order, same operands;
* the update hash is `MiMC(DPEpsilon, TrainingSteps, g_i+n_i, DatasetCommitment)`,
  where `n_i` is the circuit-derived noise, not a witness input;
* the noise is the low 16 bits of `MiMC(NoiseSeed, i)` centred at `2^15`, so
  `int_low16_window` below proves the `[-2^15, 2^15-1]` window the circuit
  enforces.

## Scope limits, stated openly

* **Groth16 / q-SDH knowledge soundness is NOT formalized.** The relation below
  is the *constraint set* of the compiled R1CS. The soundness direction
  "an accepted proof implies the statement satisfies the relation" is Groth16
  knowledge soundness for that R1CS. It is not provable in the pinned Mathlib
  (no pairing or Tate-Weil machinery, no computational-hardness
  infrastructure) and it is **not** asserted here -- the same scope limit the
  legacy rows 21 and 22 record. `seeded_impl_accept_iff` characterises the
  *verifier's* acceptance predicate exactly, and says nothing beyond it.
* **No differential-privacy claim.** The noise is a deterministic centered
  truncated-PRF output, not Gaussian or Laplace sampling. This module proves
  nothing about any distribution, sensitivity, or accountant.
* **The hash is a surrogate.** `seededHash` is a fold over the canonical `Int`
  representatives, mirroring the legacy `weightHash` surrogate. The real
  construction is gnark's BN254 MiMC, whose algebra is formalized separately in
  `LeanFormalization/Theorem5MiMCFormalization.lean`. The Go-side chain is
  pinned to the circuit empirically by `test/zkweight_seeded_circuit_test.go`,
  not by a cross-language proof.
* **Host-side preconditions are not circuit constraints.** The canonicality and
  bit-length checks on `ClientSecret`, and the non-zero check on `RoundNonce`,
  are enforced by the host (`internal/zkweight_seeded_circuit.go`), not by the
  R1CS. `SeededHostPreconditions` below models them separately so the circuit
  relation is not credited with constraints it does not have.
-/

namespace LeanFormalization

/-- The BN254 scalar field the seeded circuit hashes over -- the same field as
the legacy weight circuit, so the two relations are directly comparable. -/
def seededField : Nat := bn254Prime

/-- Surrogate deterministic hash fold over canonical `Int` representatives,
mirroring the legacy `weightHash` surrogate. The real construction is the
BN254 MiMC chain of `Theorem5MiMCFormalization`. -/
def seededHash (xs : List Int) : Int :=
  xs.foldl (fun acc x => acc * 31 + x) 0

/-- The circuit's low-16-bit truncation of a hash output. `Int`'s `%` is the
Euclidean modulus, so for a positive divisor the result lies in `[0, divisor)`. -/
def seededLow16 (x : Int) : Int := x % 65536

/-- One centered-16-bit noise component, exactly as the circuit computes it:
`low16(MiMC(NoiseSeed, i)) - 2^15`. -/
def seededNoiseComponent (seed i : Int) : Int :=
  seededLow16 (seededHash [seed, i]) - 32768

/-- The eight-component centered-16-bit noise vector the circuit derives from
the private seed. -/
def seededNoiseVector (seed : Int) : List Int :=
  (List.range 8).map (fun i => seededNoiseComponent seed (i : Int))

/-- Squared L2 norm of a signed integer vector. -/
def seededSumSq (xs : List Int) : Int :=
  (xs.map (fun x => x * x)).foldl (· + ·) 0

/-- Caller-supplied public values for the seeded circuit. The derived hashes
and the secret commitment are computed, not given. -/
structure SeededWeightPublicInputs where
  modelHashBefore : Int
  datasetCommitment : Int
  gradNormBound : Int
  dpEpsilon : Int
  noiseNormBound : Int
  roundNonce : Int

/-- Private witness for the seeded circuit. Deliberately has **no** noise
field: the noise is derived in-circuit from `clientSecret` and the public
`roundNonce`, exactly as `WeightSeededWitness` in Go has no `Noise` slice. -/
structure SeededWeightWitness where
  clientSecret : Int
  noiseSeed : Int
  gradients : List Int
  trainingSteps : Int

/-- The nine-value public statement the seeded envelope frames. -/
structure SeededWeightStatement where
  modelHashBefore : Int
  modelHashAfter : Int
  datasetCommitment : Int
  gradNormBound : Int
  dpEpsilon : Int
  noiseNormBound : Int
  updateHash : Int
  secretCommit : Int
  roundNonce : Int

/-- Proof object: carries the derived hashes and the statement bindings the
seeded verifier compares, plus the circuit VK binding. -/
structure SeededWeightProof where
  modelHashAfter : Int
  updateHash : Int
  secretCommit : Int
  roundNonce : Int
  vkBinding : Nat

/-- Derive the public statement from the caller's public inputs and the
private witness. Mirrors `internal.DeriveWeightSeededStatement`. -/
def deriveSeededStatement (i : SeededWeightPublicInputs) (w : SeededWeightWitness) :
    SeededWeightStatement :=
  { modelHashBefore := i.modelHashBefore
    modelHashAfter := seededHash ([i.modelHashBefore, w.trainingSteps] ++ w.gradients)
    datasetCommitment := i.datasetCommitment
    gradNormBound := i.gradNormBound
    dpEpsilon := i.dpEpsilon
    noiseNormBound := i.noiseNormBound
    updateHash := seededHash ([i.dpEpsilon, w.trainingSteps] ++
        (List.zipWith (· + ·) w.gradients (seededNoiseVector w.noiseSeed)) ++
        [i.datasetCommitment])
    secretCommit := seededHash [w.clientSecret]
    roundNonce := i.roundNonce }

/-- The seeded circuit relation, transcribed constraint-by-constraint from
`WeightUpdateCircuitSeeded.Define`. The thirteen conjuncts are deliberately
**flat** (no nested conjunctions), so that each circuit constraint is one
destructurable fact:

    1. `SecretCommit = MiMC(ClientSecret)`;
    2. `NoiseSeed = MiMC(ClientSecret, RoundNonce)`;
    3. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, Gradients...)`;
    4. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, Gradients+Noise...,
       DatasetCommitment)`, where the noise is the *derived* vector;
    5. `DatasetCommitment != 0`;
    6. `sumSq gradients <= GradNormBound^2`;
    7. `sumSq noise <= NoiseNormBound^2`;
    8. `0 <= GradNormBound`;
    9. `GradNormBound < 2^63` (the circuit's 63-bit range check);
    10. `0 <= NoiseNormBound`;
    11. `NoiseNormBound < 2^63` (the circuit's 63-bit range check);
    12. the gradient vector has the circuit's fixed arity 8;
    13. every decoded gradient component lies in `[-2^63, 2^63)`. -/
def SeededWeightRelation (stmt : SeededWeightStatement) (w : SeededWeightWitness) : Prop :=
  stmt.secretCommit = seededHash [w.clientSecret] ∧
  w.noiseSeed = seededHash [w.clientSecret, stmt.roundNonce] ∧
  stmt.modelHashAfter = seededHash ([stmt.modelHashBefore, w.trainingSteps] ++ w.gradients) ∧
  stmt.updateHash = seededHash ([stmt.dpEpsilon, w.trainingSteps] ++
      (List.zipWith (· + ·) w.gradients (seededNoiseVector w.noiseSeed)) ++
      [stmt.datasetCommitment]) ∧
  stmt.datasetCommitment ≠ 0 ∧
  seededSumSq w.gradients ≤ stmt.gradNormBound * stmt.gradNormBound ∧
  seededSumSq (seededNoiseVector w.noiseSeed) ≤ stmt.noiseNormBound * stmt.noiseNormBound ∧
  0 ≤ stmt.gradNormBound ∧
  stmt.gradNormBound < 2 ^ 63 ∧
  0 ≤ stmt.noiseNormBound ∧
  stmt.noiseNormBound < 2 ^ 63 ∧
  w.gradients.length = 8 ∧
  (∀ g ∈ w.gradients, -(2 ^ 63) ≤ g ∧ g < 2 ^ 63)

/-- An honestly derived statement satisfies the seeded circuit relation,
provided the seed is the derived one, the dataset commitment is non-zero, the
two norm bounds hold with their 63-bit range checks, and the gradient vector
has the circuit's fixed arity with in-range components. -/
theorem seededWeight_relation_of_derived
    (i : SeededWeightPublicInputs) (w : SeededWeightWitness)
    (hns : w.noiseSeed = seededHash [w.clientSecret, i.roundNonce])
    (hds : i.datasetCommitment ≠ 0)
    (hgnorm : seededSumSq w.gradients ≤ i.gradNormBound * i.gradNormBound)
    (hnbound : 0 ≤ i.gradNormBound ∧ i.gradNormBound < 2 ^ 63)
    (hnoise : seededSumSq (seededNoiseVector w.noiseSeed) ≤
      i.noiseNormBound * i.noiseNormBound)
    (hnbound2 : 0 ≤ i.noiseNormBound ∧ i.noiseNormBound < 2 ^ 63)
    (hlen : w.gradients.length = 8)
    (hgrad : ∀ g ∈ w.gradients, -(2 ^ 63) ≤ g ∧ g < 2 ^ 63) :
    SeededWeightRelation (deriveSeededStatement i w) w := by
  unfold SeededWeightRelation deriveSeededStatement
  exact ⟨rfl, hns, rfl, rfl, hds, hgnorm, hnoise, hnbound.1, hnbound.2,
    hnbound2.1, hnbound2.2, hlen, hgrad⟩

/-- Completeness: the derived statement has the seeded relation, on the honest
locus of inputs. -/
theorem seededWeight_completeness (i : SeededWeightPublicInputs) (w : SeededWeightWitness)
    (hns : w.noiseSeed = seededHash [w.clientSecret, i.roundNonce])
    (hds : i.datasetCommitment ≠ 0)
    (hgnorm : seededSumSq w.gradients ≤ i.gradNormBound * i.gradNormBound)
    (hnbound : 0 ≤ i.gradNormBound ∧ i.gradNormBound < 2 ^ 63)
    (hnoise : seededSumSq (seededNoiseVector w.noiseSeed) ≤
      i.noiseNormBound * i.noiseNormBound)
    (hnbound2 : 0 ≤ i.noiseNormBound ∧ i.noiseNormBound < 2 ^ 63)
    (hlen : w.gradients.length = 8)
    (hgrad : ∀ g ∈ w.gradients, -(2 ^ 63) ≤ g ∧ g < 2 ^ 63) :
    SeededWeightRelation (deriveSeededStatement i w) w :=
  seededWeight_relation_of_derived i w hns hds hgnorm hnbound hnoise hnbound2 hlen hgrad

/-- The secret commitment is *forced*: a relation-satisfying witness cannot
carry an arbitrary commitment, it is the hash of the private client secret.
This is the clause that makes `SecretCommit` a binding public value rather
than a free field the prover chooses. -/
theorem seededWeight_secret_commitment_determined (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w) :
    stmt.secretCommit = seededHash [w.clientSecret] := by
  rcases hrel with ⟨hcommit, _, _, _, _, _, _, _, _, _, _, _, _⟩
  exact hcommit

/-- The noise seed is *forced*: it is the hash of the private client secret
and the public round nonce. A prover cannot present an arbitrary seed. -/
theorem seededWeight_noise_seed_determined (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w) :
    w.noiseSeed = seededHash [w.clientSecret, stmt.roundNonce] := by
  rcases hrel with ⟨_, hseed, _, _, _, _, _, _, _, _, _, _, _⟩
  exact hseed

/-- The centered-16-bit window, proved on an arbitrary residue so that no
tactic ever has to reason about a `%` term directly. -/
theorem int_low16_window_aux (r : Int) (h0 : 0 ≤ r) (h1 : r < 65536) :
    -32768 ≤ r - 32768 ∧ r - 32768 ≤ 32767 := by
  constructor <;> omega

/-- The centered-16-bit window holds by construction: the low 16 bits of a
hash output are in `[0, 2^16)`, so the centred component is in
`[-2^15, 2^15-1]`. This is the machine-checked counterpart of the Go
`DeriveWeightNoiseFromSeed` masking. -/
theorem int_low16_window (x : Int) :
    -32768 ≤ (x % 65536) - 32768 ∧ (x % 65536) - 32768 ≤ 32767 :=
  int_low16_window_aux (x % 65536)
    (Int.emod_nonneg x (by decide))
    (Int.emod_lt_of_pos x (by decide))

/-- One centered-16-bit noise component is inside the window the circuit
enforces. -/
theorem seededNoiseComponent_window (seed i : Int) :
    -32768 ≤ seededNoiseComponent seed i ∧ seededNoiseComponent seed i ≤ 32767 := by
  unfold seededNoiseComponent seededLow16
  exact int_low16_window (seededHash [seed, i])

/-- Every component of the derived noise vector lies in the centred 16-bit
window. -/
theorem seededNoiseVector_window (seed : Int) :
    ∀ n ∈ seededNoiseVector seed, -32768 ≤ n ∧ n ≤ 32767 := by
  intro n hn
  rcases List.mem_map.mp hn with ⟨i, -, rfl⟩
  exact seededNoiseComponent_window seed (i : Int)

/-- **The noise is not prover-chosen.** Two witnesses of the same statement
that agree on the client secret agree on the derived noise vector, because the
seed is the hash of `(ClientSecret, RoundNonce)` and the noise is a function
of the seed. This is the property the seeded circuit adds over the legacy
`WeightUpdateCircuit`, whose `Noise` was a free witness array. -/
theorem seededWeight_noise_determined (stmt : SeededWeightStatement)
    (w1 w2 : SeededWeightWitness)
    (h1 : SeededWeightRelation stmt w1) (h2 : SeededWeightRelation stmt w2)
    (hsec : w1.clientSecret = w2.clientSecret) :
    seededNoiseVector w1.noiseSeed = seededNoiseVector w2.noiseSeed := by
  rcases h1 with ⟨_, hs1, _, _, _, _, _, _, _, _, _, _, _⟩
  rcases h2 with ⟨_, hs2, _, _, _, _, _, _, _, _, _, _, _⟩
  have hseed : w1.noiseSeed = w2.noiseSeed := by
    calc w1.noiseSeed = seededHash [w1.clientSecret, stmt.roundNonce] := hs1
      _ = seededHash [w2.clientSecret, stmt.roundNonce] := by rw [hsec]
      _ = w2.noiseSeed := hs2.symm
  rw [hseed]

/-- Consequently, two witnesses of the same statement that agree on the client
secret, on the gradients and on the training steps produce the same noised
update: the update hash is forced by the secret and the nonce, not chosen by
the prover. The two sides are written with the *derived* seed
`MiMC(ClientSecret, RoundNonce)` on both sides, which is exactly the seed the
circuit constrains (conjunct 2). -/
theorem seededWeight_update_hash_determined (stmt : SeededWeightStatement)
    (w1 w2 : SeededWeightWitness)
    (h1 : SeededWeightRelation stmt w1) (h2 : SeededWeightRelation stmt w2)
    (hsec : w1.clientSecret = w2.clientSecret)
    (hgrad : w1.gradients = w2.gradients)
    (hsteps : w1.trainingSteps = w2.trainingSteps) :
    seededHash ([stmt.dpEpsilon, w1.trainingSteps] ++
        (List.zipWith (· + ·) w1.gradients (seededNoiseVector w1.noiseSeed)) ++
        [stmt.datasetCommitment]) =
      seededHash ([stmt.dpEpsilon, w2.trainingSteps] ++
        (List.zipWith (· + ·) w2.gradients (seededNoiseVector w2.noiseSeed)) ++
        [stmt.datasetCommitment]) := by
  -- The relation forces each witness's seed to be MiMC(ClientSecret, RoundNonce);
  -- equal secrets therefore give equal seeds, hence equal noise vectors.
  rcases h1 with ⟨_, hs1, _, _, _, _, _, _, _, _, _, _, _⟩
  rcases h2 with ⟨_, hs2, _, _, _, _, _, _, _, _, _, _, _⟩
  have hseed : w1.noiseSeed = w2.noiseSeed := by
    calc w1.noiseSeed = seededHash [w1.clientSecret, stmt.roundNonce] := hs1
      _ = seededHash [w2.clientSecret, stmt.roundNonce] := by rw [hsec]
      _ = w2.noiseSeed := hs2.symm
  have hnoise : seededNoiseVector w1.noiseSeed = seededNoiseVector w2.noiseSeed := by
    rw [hseed]
  rw [hsteps, hgrad, hnoise]

/-- Negative control: a zero dataset commitment is rejected by the relation. -/
theorem seededWeight_zero_dataset_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hzero : stmt.datasetCommitment = 0) : False := by
  rcases hrel with ⟨_, _, _, _, hds, _, _, _, _, _, _, _, _⟩
  exact hds hzero

/-- Negative control: an over-bound gradient norm is unsatisfiable. -/
theorem seededWeight_grad_norm_violation_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hviol : stmt.gradNormBound * stmt.gradNormBound < seededSumSq w.gradients) :
    False := by
  rcases hrel with ⟨_, _, _, _, _, hgnorm, _, _, _, _, _, _, _⟩
  exact (not_lt_of_ge hgnorm) hviol

/-- Negative control: an over-bound noise norm is unsatisfiable. -/
theorem seededWeight_noise_norm_violation_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hviol : stmt.noiseNormBound * stmt.noiseNormBound <
      seededSumSq (seededNoiseVector w.noiseSeed)) : False := by
  rcases hrel with ⟨_, _, _, _, _, _, hnoise, _, _, _, _, _, _⟩
  exact (not_lt_of_ge hnoise) hviol

/-- Negative control: a gradient component outside the circuit's 64-bit
offset-encoded range is unsatisfiable. -/
theorem seededWeight_gradient_out_of_range_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hviol : ∃ g ∈ w.gradients, g < -(2 ^ 63) ∨ 2 ^ 63 ≤ g) : False := by
  rcases hrel with ⟨_, _, _, _, _, _, _, _, _, _, _, _, hgrad⟩
  rcases hviol with ⟨g, hg, hbad⟩
  have hrange := hgrad g hg
  rcases hbad with hlow | hhigh
  · exact (not_lt_of_ge hrange.1) hlow
  · exact (not_lt_of_ge hhigh) hrange.2

/-- Negative control: a `GradNormBound` outside the circuit's 63-bit range
check is unsatisfiable. -/
theorem seededWeight_grad_norm_bound_out_of_range_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hviol : 2 ^ 63 ≤ stmt.gradNormBound) : False := by
  rcases hrel with ⟨_, _, _, _, _, _, _, _, hlt, _, _, _, _⟩
  exact (not_lt_of_ge hviol) hlt

/-- Negative control: a `NoiseNormBound` outside the circuit's 63-bit range
check is unsatisfiable. -/
theorem seededWeight_noise_norm_bound_out_of_range_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hviol : 2 ^ 63 ≤ stmt.noiseNormBound) : False := by
  rcases hrel with ⟨_, _, _, _, _, _, _, _, _, _, hlt, _, _⟩
  exact (not_lt_of_ge hviol) hlt

/-- Negative control: a gradient vector of the wrong arity is unsatisfiable.
The seeded circuit has fixed arity 8. -/
theorem seededWeight_length_mismatch_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hmis : w.gradients.length ≠ 8) : False := by
  rcases hrel with ⟨_, _, _, _, _, _, _, _, _, _, _, hlen, _⟩
  exact hmis hlen

/-! ## Host-side preconditions (not circuit constraints)

The canonicality and bit-length checks on `ClientSecret`, and the non-zero
check on `RoundNonce`, are enforced by the Go host in
`internal/zkweight_seeded_circuit.go`, not by the R1CS. They are modelled
here separately so that the circuit relation is not credited with constraints
it does not have. -/

/-- Host-side preconditions the Go prover enforces before proving. The
128-bit floor is stated as `2^127 <= |secret|`, which is the Go
`clientSecret.BitLen() >= 128` check written over the magnitude. -/
def SeededHostPreconditions (stmt : SeededWeightStatement) (w : SeededWeightWitness) : Prop :=
  0 ≤ w.clientSecret ∧
  2 ^ 127 ≤ w.clientSecret.natAbs ∧
  w.clientSecret.natAbs < bn254Prime ∧
  0 < stmt.roundNonce ∧ stmt.roundNonce.natAbs < bn254Prime

/-- The host rejects a zero round nonce. -/
theorem seededHost_zero_nonce_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hpre : SeededHostPreconditions stmt w) :
    stmt.roundNonce ≠ 0 := by
  rcases hpre with ⟨_, _, _, hpos, _⟩
  exact ne_of_gt hpos

/-- The host rejects a client secret below the 128-bit floor. -/
theorem seededHost_low_entropy_secret_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hpre : SeededHostPreconditions stmt w)
    (hshort : w.clientSecret.natAbs < 2 ^ 127) : False := by
  rcases hpre with ⟨_, hbits, _, _, _⟩
  exact (not_lt_of_ge hbits) hshort

/-! ## Verifier-side refinement

The seeded verifier (`internal.VerifyWeightUpdateSeeded`) compares the framed
public statement against the expected statement and then runs the Groth16
verifier. The predicate below models the *comparison* half -- the part that is
reproducible without pairing machinery -- and characterises it exactly. -/

/-- The seeded circuit's structural description: nine public inputs, eleven
witness components (8 gradients + training steps + client secret + noise
seed), and 20,981 constraints -- the last measured from the real compiled
circuit (`results/zk/weight-proof-seeded-latest.json`). -/
def seededCircuitDescription : CircuitDescription :=
  { publicInputCount := 9, witnessArity := 11, constraintCount := 20981 }

/-- The seeded circuit's verification key, derived from its structural
description exactly as the legacy `weightCircuitVK` is. -/
def seededCircuitVK : Nat := deriveVK seededCircuitDescription

/-- The seeded circuit and the legacy weight circuit are different circuits
and therefore have different verification keys, so a legacy proof can never be
accepted under the seeded key. -/
theorem seededCircuitVK_ne_weightCircuitVK : seededCircuitVK ≠ weightCircuitVK := by
  intro h
  have hdesc : seededCircuitDescription = weightCircuitDescription :=
    deriveVK_injective h
  simp [seededCircuitDescription, weightCircuitDescription] at hdesc

/-- Implementation predicate mirroring the statement-comparison half of
`internal.VerifyWeightUpdateSeeded`: the proof must echo the statement's
derived hashes, its secret commitment and its round nonce, carry the circuit
VK, and the dataset commitment must be non-zero. -/
def seededImplVerify (stmt : SeededWeightStatement) (p : SeededWeightProof) : Bool :=
  decide (p.modelHashAfter = stmt.modelHashAfter) &&
  decide (p.updateHash = stmt.updateHash) &&
  decide (p.secretCommit = stmt.secretCommit) &&
  decide (p.roundNonce = stmt.roundNonce) &&
  decide (p.vkBinding = seededCircuitVK) &&
  decide (stmt.datasetCommitment ≠ 0)

/-- Honest prover: binds the proof to the statement's derived values. -/
def seededImplProve (stmt : SeededWeightStatement) : SeededWeightProof :=
  { modelHashAfter := stmt.modelHashAfter
    updateHash := stmt.updateHash
    secretCommit := stmt.secretCommit
    roundNonce := stmt.roundNonce
    vkBinding := seededCircuitVK }

/-- Exact characterisation of the seeded verifier's comparison predicate: it
asserts nothing beyond the four statement bindings, the circuit VK, and a
non-zero dataset commitment. In particular it does **not** inspect the noise
seed, the gradient vector, or the norm bounds -- those are enforced by the
R1CS, whose soundness is an external assumption (see the module docstring). -/
theorem seeded_impl_accept_iff (stmt : SeededWeightStatement) (p : SeededWeightProof) :
    seededImplVerify stmt p = true ↔
      p.modelHashAfter = stmt.modelHashAfter ∧
      p.updateHash = stmt.updateHash ∧
      p.secretCommit = stmt.secretCommit ∧
      p.roundNonce = stmt.roundNonce ∧
      p.vkBinding = seededCircuitVK ∧
      stmt.datasetCommitment ≠ 0 := by
  unfold seededImplVerify
  simp only [Bool.and_eq_true, decide_eq_true_eq]
  tauto

/-- Completeness: an honestly derived statement accepts its honest proof. -/
theorem seeded_impl_complete (stmt : SeededWeightStatement) (p : SeededWeightProof)
    (h : p.modelHashAfter = stmt.modelHashAfter)
    (h2 : p.updateHash = stmt.updateHash)
    (h3 : p.secretCommit = stmt.secretCommit)
    (h4 : p.roundNonce = stmt.roundNonce)
    (h5 : p.vkBinding = seededCircuitVK)
    (h6 : stmt.datasetCommitment ≠ 0) :
    seededImplVerify stmt p = true := by
  rw [seeded_impl_accept_iff]
  exact ⟨h, h2, h3, h4, h5, h6⟩

/-- Binding: two proofs accepted against the same statement carry the same
derived hashes, the same secret commitment and the same round nonce. -/
theorem seeded_impl_binding (stmt : SeededWeightStatement) (p1 p2 : SeededWeightProof)
    (h1 : seededImplVerify stmt p1 = true) (h2 : seededImplVerify stmt p2 = true) :
    p1.modelHashAfter = p2.modelHashAfter ∧
    p1.updateHash = p2.updateHash ∧
    p1.secretCommit = p2.secretCommit ∧
    p1.roundNonce = p2.roundNonce := by
  rw [seeded_impl_accept_iff] at h1 h2
  exact ⟨h1.1.trans h2.1.symm, h1.2.1.trans h2.2.1.symm,
    h1.2.2.1.trans h2.2.2.1.symm, h1.2.2.2.1.trans h2.2.2.2.1.symm⟩

/-- Negative control: a proof carrying a different secret commitment is
rejected. This is the binding the seeded envelope adds over the legacy one. -/
theorem seeded_impl_rejects_wrong_secret_commit (stmt : SeededWeightStatement)
    (p : SeededWeightProof) (hdiff : p.secretCommit ≠ stmt.secretCommit) :
    seededImplVerify stmt p = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [seeded_impl_accept_iff] at h
  exact hdiff h.2.2.1

/-- Negative control: a proof carrying a different round nonce is rejected,
so a proof from one round cannot be replayed as another round's proof. -/
theorem seeded_impl_rejects_wrong_round_nonce (stmt : SeededWeightStatement)
    (p : SeededWeightProof) (hdiff : p.roundNonce ≠ stmt.roundNonce) :
    seededImplVerify stmt p = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [seeded_impl_accept_iff] at h
  exact hdiff h.2.2.2.1

/-- Negative control: a proof bound to a verification key other than the
seeded circuit's key is rejected. -/
theorem seeded_impl_rejects_legacy_vk (stmt : SeededWeightStatement)
    (p : SeededWeightProof) (hdiff : p.vkBinding ≠ seededCircuitVK) :
    seededImplVerify stmt p = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [seeded_impl_accept_iff] at h
  exact hdiff h.2.2.2.2.1

end LeanFormalization
