import Mathlib
import LeanFormalization.Theorem5MiMCFormalization
import LeanFormalization.Theorem5Cryptography

/-!
# ZK Circuit Refinement: Lean Spec ↔ Go Implementation

This module formalizes the correspondence between the Lean specification of
the data-commitment relation (`ZKSpec` / `zkSpecRelation` / `zkSpecVerify`
below) and Go's `VerifyDataCommitmentProof` in
`internal/zksnark_circuit_verifier.go`, and the refinement for the
`WeightUpdateCircuit` production in `internal/zkweight_circuit.go`.

The Go side runs a real Groth16 proof against a circuit-derived verification
key (`dataCommitmentVK`, produced by the MPC setup over the compiled
`DataCommitmentCircuit` R1CS).

## How close the model is

* **MiMC** is the real construction from `Theorem5MiMCFormalization`: a
  110-round keyed block cipher (each round `m ↦ (m + key + c_i)^5`), a
  Miyaguchi–Preneel compressor, and a Merkle–Damgård chain. The statement's
  commitment is a BN254 scalar-field element, as in the circuit. The round
  constants are a parameter (gnark-crypto derives them from a seed by a sha3
  procedure this Mathlib cannot reproduce); the theorems are generic in them.
* **The verification key** is a deterministic, injective function of the
  circuit's structural description (public-input count, witness arity,
  constraint count), not a magic constant — see `deriveVK`. The honest
  derivation would hash the compiled constraint system, which needs curve
  machinery this Mathlib lacks.

## What is deliberately not claimed

The full "accepted proof ⇒ an extractable preimage" direction is Groth16
knowledge soundness for the compiled R1CS. It is NOT proved here and is not
provable in this Mathlib (no pairing or hardness machinery; see
`docs/MAJOR_WIN_PLAN.md` W2/W3). It is recorded as a gap rather than hidden
behind a surrogate hash that makes the existential trivially satisfiable.

Accordingly `zk_impl_refines_spec` carries an explicit hypothesis that the
commitment lies in the image of the one-block hash. Under the previous
identity stand-in that hypothesis was automatic (every non-zero commitment was
its own preimage), which is exactly why the old `zk_spec_verify_iff` was a
triviality theorem; the closer model removes that accident rather than
preserving it.
-/

namespace Refinement

open LeanFormalization

/-! ## `DataCommitmentCircuit` (single-scalar path) -/

/-- The BN254 scalar-field modulus the real circuits hash over. -/
def zkField : Nat := bn254Prime

/-- The MiMC round constants of the Lean model: a deterministic stand-in for
    gnark-crypto's seed-derived constants (see `mimcModelConstants`). -/
def zkMiMCConstants : List (ZMod zkField) := mimcModelConstants zkField

/-- Spec statement: a public commitment (a BN254 scalar-field element) plus the
    circuit-derived VK. -/
structure ZKSpec where
  commitment : ZMod zkField
  vk : Nat

/-- Spec witness: the secret preimage (a field element). -/
structure ZKWitness where
  preimage : ZMod zkField

/-- Spec proof carrier (mirrors Go's serialized proof + public commitment). -/
structure ZKProof where
  commitment : ZMod zkField
  vk_binding : Nat

/-- Spec relation: `Commitment = MiMC(Preimage)` under the real one-block MiMC
    hash, and the commitment is non-zero. Mirrors
    `DataCommitmentCircuit.Define`. -/
def zkSpecRelation (stmt : ZKSpec) (w : ZKWitness) : Prop :=
  mimcHashOneBlock zkField mimcExponent zkMiMCConstants w.preimage = stmt.commitment ∧
    stmt.commitment ≠ 0

/-- Spec verifier: accepts iff a witness satisfying the relation exists. -/
def zkSpecVerify (stmt : ZKSpec) : Prop :=
  ∃ w : ZKWitness, zkSpecRelation stmt w

/-- Impl verifier: mirrors Go's `VerifyDataCommitmentProof` predicate —
    commitment match, VK binding match, circuit VK, non-zero commitment. -/
def zkImplVerify (stmt : ZKSpec) (proof : ZKProof) : Bool :=
  proof.commitment = stmt.commitment &&
  proof.vk_binding = stmt.vk &&
  stmt.vk = circuitVK &&
  stmt.commitment ≠ 0

/-- Exact characterisation of the MiMC implementation predicate: it asserts
    nothing beyond commitment match, VK binding match, the circuit VK, and a
    non-zero commitment. Mirrors `weight_impl_accept_iff` for the weight path. -/
theorem zk_impl_accept_iff (stmt : ZKSpec) (proof : ZKProof) :
    zkImplVerify stmt proof = true ↔
      proof.commitment = stmt.commitment ∧ proof.vk_binding = stmt.vk ∧
      stmt.vk = circuitVK ∧ stmt.commitment ≠ 0 := by
  unfold zkImplVerify
  simp only [Bool.and_eq_true, decide_eq_true_eq]
  tauto

/-- Negative control: a proof bound to a different VK is rejected. -/
theorem zk_impl_rejects_wrong_vk (stmt : ZKSpec) (proof : ZKProof)
    (hdiff : proof.vk_binding ≠ stmt.vk) : zkImplVerify stmt proof = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [zk_impl_accept_iff] at h
  exact hdiff h.2.1

/-- Negative control: a proof for a different commitment is rejected. -/
theorem zk_impl_rejects_wrong_commitment (stmt : ZKSpec) (proof : ZKProof)
    (hdiff : proof.commitment ≠ stmt.commitment) : zkImplVerify stmt proof = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [zk_impl_accept_iff] at h
  exact hdiff h.1

/-- Negative control: a statement whose VK is not the circuit VK is rejected. -/
theorem zk_impl_rejects_wrong_circuit_vk (stmt : ZKSpec) (proof : ZKProof)
    (hdiff : stmt.vk ≠ circuitVK) : zkImplVerify stmt proof = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [zk_impl_accept_iff] at h
  exact hdiff h.2.2.1

/-- Honest prover (mirrors `ProveDataCommitment`). -/
def zkImplProve (stmt : ZKSpec) (w : ZKWitness) : ZKProof :=
  ⟨mimcHashOneBlock zkField mimcExponent zkMiMCConstants w.preimage, stmt.vk⟩

/-- Exact characterisation of the spec's existence claim: a statement is
    satisfiable iff its commitment is non-zero and is in the image of the
    one-block hash. This replaces the old identity-stand-in theorem
    (`zkSpecVerify stmt ↔ stmt.commitment ≠ 0`), which was a triviality. -/
theorem zk_spec_verify_iff (stmt : ZKSpec) :
    zkSpecVerify stmt ↔
      stmt.commitment ≠ 0 ∧
        stmt.commitment ∈ Set.range (mimcHashOneBlock zkField mimcExponent zkMiMCConstants) := by
  constructor
  · rintro ⟨w, h1, h2⟩
    exact ⟨h2, w.preimage, h1⟩
  · rintro ⟨hne, x, hx⟩
    exact ⟨⟨x⟩, hx, hne⟩

/-- Refinement (soundness): an accepted proof implies the statement is
    satisfiable, **provided the commitment lies in the image of the one-block
    hash**. That hypothesis is automatic for the old identity stand-in and is
    exactly the content Groth16 knowledge soundness would supply for the real
    circuit; it is stated, not hidden. -/
theorem zk_impl_refines_spec (stmt : ZKSpec) (proof : ZKProof)
    (h : zkImplVerify stmt proof = true)
    (himg : ∃ x : ZMod zkField,
      mimcHashOneBlock zkField mimcExponent zkMiMCConstants x = stmt.commitment) :
    zkSpecVerify stmt := by
  rw [zk_impl_accept_iff] at h
  obtain ⟨-, -, -, hne⟩ := h
  obtain ⟨x, hx⟩ := himg
  exact ⟨⟨x⟩, hx, hne⟩

/-- Completeness: an honestly-generated proof verifies. -/
theorem zk_impl_complete (stmt : ZKSpec) (w : ZKWitness)
    (h : zkSpecRelation stmt w) (hvk : stmt.vk = circuitVK) :
    zkImplVerify stmt (zkImplProve stmt w) = true := by
  obtain ⟨hcomm, hne⟩ := h
  unfold zkImplVerify zkImplProve
  rw [hcomm]
  simp [hvk, hne]

/-- Binding: two proofs verifying against the same statement bind to the
    same commitment. -/
theorem zk_impl_binding (stmt : ZKSpec) (p1 p2 : ZKProof)
    (h1 : zkImplVerify stmt p1 = true) (h2 : zkImplVerify stmt p2 = true) :
    p1.commitment = p2.commitment := by
  rw [zk_impl_accept_iff] at h1 h2
  exact h1.1.trans h2.1.symm

/-- Small-prime guard for the MiMC round function, delegating to the formalized
    result in `Theorem5MiMCFormalization`. -/
theorem zk_mimc_real_round_injective :
    Function.Injective (mimcRound 7 5 (0 : ZMod 7)) :=
  mimcRound_small_prime_guard

/-- Under the real MiMC round function, a commitment has at most one preimage
    (small-prime guard). -/
theorem zk_preimage_unique (a b : ZMod 7)
    (hh : mimcRound 7 5 (0 : ZMod 7) a = mimcRound 7 5 (0 : ZMod 7) b) :
    a = b :=
  zk_mimc_real_round_injective hh

/-- The same uniqueness at the real BN254 scalar modulus, conditional on the
    primality of the field order -- an explicit hypothesis, exactly as in
    `mimcRound_bn254_injective`. -/
theorem zk_preimage_unique_bn254 (hp : Nat.Prime bn254Prime)
    (a b : ZMod bn254Prime)
    (hh : mimcRound bn254Prime mimcExponent (0 : ZMod bn254Prime) a
        = mimcRound bn254Prime mimcExponent (0 : ZMod bn254Prime) b) :
    a = b :=
  mimcRound_bn254_injective hp hh

/-- The BN254 MiMC block cipher is a permutation, so a digest has exactly one
    preimage under it. This is the non-trivial algebraic content the identity
    stand-in lacked. -/
theorem zk_block_cipher_preimage_unique (hp : Nat.Prime zkField) (digest : ZMod zkField) :
    ∃! m, mimcEncrypt zkField mimcExponent (0 : ZMod zkField) zkMiMCConstants m = digest :=
  mimcEncrypt_preimage_unique zkField mimcExponent hp bn254Exponent_coprime (by decide)
    (0 : ZMod zkField) zkMiMCConstants digest

/-- Injectivity of the BN254 block cipher, the form the refinement needs. -/
theorem zk_block_cipher_injective_bn254 (hp : Nat.Prime zkField) (a b : ZMod zkField)
    (hh : mimcEncrypt zkField mimcExponent (0 : ZMod zkField) zkMiMCConstants a
        = mimcEncrypt zkField mimcExponent (0 : ZMod zkField) zkMiMCConstants b) :
    a = b :=
  mimcEncrypt_injective zkField mimcExponent hp bn254Exponent_coprime (by decide)
    (0 : ZMod zkField) zkMiMCConstants hh


/-! ### WeightUpdateCircuit refinement

Refinement for `internal/zkweight_circuit.go` -- the circuit production
actually verifies. The `DataCommitmentCircuit` model above is retained for the
older single-scalar path, which remains wired for backward compatibility.

**What is proved, and what is deliberately not.** The structural facts below
need no cryptographic assumption: the implementation predicate is exactly
"the proof carries this statement's derived hashes, plus the circuit VK, plus a
non-zero dataset commitment"; honestly derived statements accept their honest
proof; and two accepted proofs against one statement carry the same hashes.

The fourth property an audit would ask for --

```
weightImplVerify stmt p = true  ->  exists w, WeightRelation stmt w
```

is **Groth16 knowledge soundness** for the compiled R1CS. It is not proved here, it is not
provable in this Mathlib (no pairing or hardness machinery; see `docs/MAJOR_WIN_PLAN.md`
W2/W3), and -- as the section below records after the external audit of 2026-12-28 (F1 /
issue #792) -- stating it about `weightImplVerify` makes it *false*, because this predicate
is the debinding check, not the pairing check that enforces the relation's conjuncts. The
earlier revision of this module stated it as `weight_impl_knowledge_sound`, conditional on
an explicit `Groth16KnowledgeSound` structure; that theorem held vacuously from `False`, is
removed, and the structure is now carried by no theorem in this tree, with its
uninhabitedness machine-checked. What survives is the honest-locus composition below, whose
hypothesis bundle is itself witnessed inhabited. The property *is* mechanised externally,
in Bailey and Miller's `formal-snarks-project`, but as a statement about the deployed
verifier, so it cannot stand in for the refuted statement here; it also cannot be adopted
as a dependency because that pins Mathlib `v4.33.0` while this repository pins `v4.30.0-rc2`
(see `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md`). No surrogate hash is used to make the
existential trivially satisfiable.
-/

/-- Implementation predicate mirroring `internal.VerifyWeightProofAgainst`. -/
def weightImplVerify (stmt : WeightStatement) (proof : WeightProof) : Bool :=
  proof.model_hash_after = stmt.model_hash_after &&
  proof.update_hash = stmt.update_hash &&
  proof.vk_binding = weightCircuitVK &&
  stmt.dataset_commitment ≠ 0

/-- Honest prover mirroring `internal.ProveWeightUpdate`: the proof carries the
    statement's derived hashes and the circuit VK. -/
def weightImplProve (stmt : WeightStatement) : WeightProof :=
  ⟨stmt.model_hash_after, stmt.update_hash, weightCircuitVK⟩

/-- Exact characterisation of the implementation predicate: it asserts nothing
    beyond hash equality, the circuit VK, and a non-zero dataset commitment. -/
theorem weight_impl_accept_iff (stmt : WeightStatement) (proof : WeightProof) :
    weightImplVerify stmt proof = true ↔
      proof.model_hash_after = stmt.model_hash_after ∧
      proof.update_hash = stmt.update_hash ∧
      proof.vk_binding = weightCircuitVK ∧
      stmt.dataset_commitment ≠ 0 := by
  unfold weightImplVerify
  simp only [Bool.and_eq_true, decide_eq_true_eq]
  tauto

/-- Completeness: a statement derived from a witness, with a non-zero dataset
    commitment, accepts its honest proof. -/
theorem weight_impl_complete (i : WeightPublicInputs) (w : WeightWitness)
    (hds : i.dataset_commitment ≠ 0) :
    weightImplVerify (deriveWeightStatement i w) (weightImplProve (deriveWeightStatement i w)) = true := by
  simp [weightImplVerify, weightImplProve, deriveWeightStatement, hds]

/-- Binding: two proofs accepted against the same statement carry the same
    derived hashes -- the proof is tied to the statement, not a free-floating
    identity as `genesisVK` was. -/
theorem weight_impl_binding (stmt : WeightStatement) (p1 p2 : WeightProof)
    (h1 : weightImplVerify stmt p1 = true) (h2 : weightImplVerify stmt p2 = true) :
    p1.model_hash_after = p2.model_hash_after ∧ p1.update_hash = p2.update_hash := by
  rw [weight_impl_accept_iff] at h1 h2
  obtain ⟨h1a, h1b, _, _⟩ := h1
  obtain ⟨h2a, h2b, _, _⟩ := h2
  exact ⟨h1a.trans h2a.symm, h1b.trans h2b.symm⟩

/-- Negative control: a zero dataset commitment is rejected. -/
theorem weight_impl_rejects_zero_dataset (stmt : WeightStatement) (proof : WeightProof)
    (hzero : stmt.dataset_commitment = 0) :
    weightImplVerify stmt proof = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [weight_impl_accept_iff] at h
  exact h.2.2.2 hzero

/-- Negative control: a proof carrying a different update hash is rejected. -/
theorem weight_impl_rejects_wrong_hash (stmt : WeightStatement) (proof : WeightProof)
    (hdiff : proof.update_hash ≠ stmt.update_hash) :
    weightImplVerify stmt proof = false := by
  rw [Bool.eq_false_iff]
  intro h
  rw [weight_impl_accept_iff] at h
  exact hdiff h.2.1


/-! ## Groth16 knowledge soundness: the obligation, its refutation, and the refinement that survives

An earlier revision of this section stated the fourth property

```
weightImplVerify stmt p = true  ->  exists w, WeightRelation stmt w
```

as `weight_impl_knowledge_sound`, conditional on the explicit `Groth16KnowledgeSound` structure.
That statement was vacuous, and this section records why and what replaced it (external audit
2026-12-28, F1 / issue #792).

**The obligation as stated is refuted, not merely unproved.** `weightImplVerify` models the
*debinding* half of `internal.VerifyWeightProofAgainst`: the proof must echo the statement's two
derived hashes, carry the circuit VK, and the statement's dataset commitment must be non-zero. The
deployed verifier additionally runs the Groth16 pairing check against the compiled
`WeightUpdateCircuit` R1CS, and it is that check -- not the debinding predicate -- which enforces
`WeightRelation`'s range, norm and length conjuncts. `weight_impl_accepts_without_relation` below
exhibits an accepted `(stmt, proof)` pair for which no witness satisfies `WeightRelation`
(`grad_norm_bound = 2^63`, which the relation's 63-bit range check rejects), so
`Groth16KnowledgeSound` -- whose `extract` field is exactly that implication -- is uninhabited:
`groth16KnowledgeSound_uninhabited` is the machine-checked regression assertion, and
`groth16KnowledgeSound_iff_acceptance_implies_honest` says what the refuted structure really
asserts about this model. Its runtime counterpart is
`test/zkweight_circuit_test.go::TestWeightProof_OverBoundRejected`, where the deployed verifier
*does* reject an over-bound statement, because the R1CS enforces the bound the model predicate
ignores -- the model-to-binary gap of issue #793, visible in one comparison.

**Decision (issue #792, item (b)).** The relation assumption is not dischargeable as a proof: in
the deployed system it is Groth16 knowledge soundness for the compiled R1CS (a hardness
assumption), and in this model it is false. It is therefore discharged *from the refinement*:

* `weight_impl_knowledge_sound` -- which held vacuously from `False` -- is **removed**. It cannot be
  restated non-vacuously, because no strengthening of `weightImplVerify` expressible in this
  Mathlib recovers the pairing check;
* the soundness direction is restated in the two forms that are available:
  `weight_impl_external_soundness_composition`, which carries an external verifier's soundness as
  an ordinary argument (never an `axiom`) and requires agreement with the implementation predicate
  only on the honest locus, and
  `weight_impl_external_soundness_composition_consistent`, which exhibits a concrete `Accept` for
  which that hypothesis bundle is satisfiable, so the composition is not vacuous in the other
  direction either;
* the honest locus is not an ad hoc escape hatch: `weight_honest_statement_iff_relation` proves it
  is *exactly* the satisfiability locus of `WeightRelation`, so the restriction is the largest one
  on which the refinement can hold.

`Groth16KnowledgeSound` is retained only as the named shape of the obligation, with the refutation
above; no theorem in this tree takes it as a hypothesis any more.
-/

/-- **The Groth16 knowledge-soundness obligation, as previously stated about the implementation
    predicate. RETRACTED: this statement is refuted for this model, not merely unproved.**

    It is kept as the named shape of the obligation so that its refutation is machine-checked
    (`groth16KnowledgeSound_uninhabited`) rather than recorded in prose. It is **not** a hypothesis
    of any theorem in this tree: `weight_impl_knowledge_sound` consumed it vacuously and has been
    removed.

    **Why it is refuted here.** `weightImplVerify` is the debinding check, not the deployed
    verifier: it never inspects `grad_norm_bound`, `noise_norm_bound`, the vector lengths, the range
    checks or the hash-derivation equations of `WeightRelation`. Those conjuncts are enforced in the
    deployed system by the Groth16 pairing check over the compiled R1CS, which this model does not
    (and cannot) contain; see the section docstring.

    **Where the property does come from.** Bolton Bailey and Andrew Miller, *Formalizing Soundness
    Proofs of Linear PCP SNARKs*, USENIX Security 2024
    (`github.com/BoltonBailey/formal-snarks-project`), mechanises Groth16 knowledge soundness in the
    AGM -- `is_sound`, for both pairing types, as a tactic-proved Lean 4 theorem with no `sorry` or
    `axiom` found in its soundness sources. That development pins Mathlib `v4.33.0`; this repository
    pins `v4.30.0-rc2`, and Lake resolves a single Mathlib, so it cannot be required into this tree
    without migrating the whole development's toolchain
    (`docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md`). Because it is a statement about the *deployed*
    verifier, it is not the statement below.

    **What it is not.** It says nothing about the deployed gnark/BN254 circuit: the R1CS here is the
    model of `Theorem5Cryptography.lean`, the MiMC permutation is the `weightHash` surrogate, and
    the model-to-binary correspondence is the separate, pre-existing gap. -/
structure Groth16KnowledgeSound : Prop where
  /-- Extractability: an accepted proof yields a witness satisfying the relation. -/
  extract : ∀ (stmt : WeightStatement) (proof : WeightProof),
    weightImplVerify stmt proof = true → ∃ w : WeightWitness, WeightRelation stmt w

/-- **The assumption is load-bearing, not decoration** -- and, in this model, it is false.
    Acceptance alone does *not* imply the relation: this exhibits a statement the implementation
    predicate accepts for which **no** witness satisfies `WeightRelation`. Its `grad_norm_bound` is
    `2^63`, which the relation's 63-bit range check rejects, while `weightImplVerify` never inspects
    it -- it checks only the two hashes, the circuit VK and a non-zero commitment. It is the witness
    for `groth16KnowledgeSound_uninhabited` below, and the reason no refinement may carry
    `Groth16KnowledgeSound` as a hypothesis. -/
theorem weight_impl_accepts_without_relation :
    ∃ (stmt : WeightStatement) (proof : WeightProof),
      weightImplVerify stmt proof = true ∧ ¬ ∃ w : WeightWitness, WeightRelation stmt w := by
  refine ⟨{ model_hash_before := 0, model_hash_after := 0, dataset_commitment := 1,
            grad_norm_bound := 2 ^ 63, dp_epsilon := 0, noise_norm_bound := 0,
            update_hash := 0 },
          { model_hash_after := 0, update_hash := 0, vk_binding := weightCircuitVK }, ?_, ?_⟩
  · simp [weightImplVerify]
  · rintro ⟨w, hw⟩
    obtain ⟨-, -, -, -, -, -, -, -, -, hrange, -, -⟩ := hw
    simp only [weightBoundInRange] at hrange
    norm_num at hrange

/-- Forward half of `weight_honest_statement_iff_relation`: a `WeightRelation` witness reconstructs
    the honest locus, with the public inputs read off the statement itself. -/
theorem weight_honest_statement_of_relation (stmt : WeightStatement) (w : WeightWitness)
    (hrel : WeightRelation stmt w) : WeightHonestStatement stmt := by
  obtain ⟨hlen, hlen_noise, hha, huh, hds, hgn, hnn, hgr, hno, hgb, hnb, hsteps⟩ := hrel
  refine ⟨{ model_hash_before := stmt.model_hash_before
            dataset_commitment := stmt.dataset_commitment
            grad_norm_bound := stmt.grad_norm_bound
            dp_epsilon := stmt.dp_epsilon
            noise_norm_bound := stmt.noise_norm_bound },
          w, ?_, hlen, hlen_noise, hds, hgn, hnn, hgr, hno, hgb, hnb, hsteps⟩
  cases stmt
  simp only [deriveWeightStatement]
  rw [WeightStatement.mk.injEq]
  exact ⟨rfl, hha, rfl, rfl, rfl, rfl, huh⟩

/-- **The honest locus is exactly the satisfiability locus of `WeightRelation`** -- not a weakened
    claim chosen to dodge the refutation, but the largest statement set on which the refinement can
    hold at all. This is what makes the locus restriction below principled rather than ad hoc. -/
theorem weight_honest_statement_iff_relation (stmt : WeightStatement) :
    WeightHonestStatement stmt ↔ ∃ w : WeightWitness, WeightRelation stmt w :=
  ⟨WeightHonestStatement_has_witness stmt,
   fun ⟨w, hw⟩ => weight_honest_statement_of_relation stmt w hw⟩

/-- **Regression assertion (issue #792, item (c)): `Groth16KnowledgeSound` is not inhabited.**

    The structure's `extract` field, instantiated at the negative control's accepted pair, would
    produce a witness for a statement that has none. Machine-checked so the vacuity cannot return
    unnoticed: a future revision that re-introduces the structure as a hypothesis of the refinement
    has to delete this theorem, which is the point. -/
theorem groth16KnowledgeSound_uninhabited : ¬ Groth16KnowledgeSound := by
  intro h
  obtain ⟨stmt, proof, hacc, hno⟩ := weight_impl_accepts_without_relation
  exact hno (h.extract stmt proof hacc)

/-- **What the refuted structure actually asserts about this model.** Because
    `weight_honest_statement_iff_relation` identifies the honest locus with the satisfiability
    locus of `WeightRelation`, `Groth16KnowledgeSound` is equivalent to "acceptance implies honest
    derivation" -- a statement purely about `weightImplVerify`, which
    `weight_impl_accepts_without_relation` refutes. This is the sharpest form of the finding: the
    obligation, as stated about this predicate, is not a deferred hardness assumption but a
    falsehood. -/
theorem groth16KnowledgeSound_iff_acceptance_implies_honest :
    Groth16KnowledgeSound ↔
      ∀ (stmt : WeightStatement) (proof : WeightProof),
        weightImplVerify stmt proof = true → WeightHonestStatement stmt := by
  constructor
  · intro h stmt proof hacc
    exact (weight_honest_statement_iff_relation stmt).2 (h.extract stmt proof hacc)
  · intro h
    exact ⟨fun stmt proof hacc =>
      (weight_honest_statement_iff_relation stmt).1 (h stmt proof hacc)⟩

/-- The implementation predicate of this module is definitionally the runtime predicate of
    `Theorem5Cryptography.lean` (`verifyWeight`), so the row-21 composition theorems apply here
    verbatim and the two models cannot drift apart. -/
theorem weightImplVerify_eq_verifyWeight (stmt : WeightStatement) (proof : WeightProof) :
    weightImplVerify stmt proof = verifyWeight stmt proof := rfl

/-- **The soundness direction that is available (row 21's composition, at the implementation
    predicate).** `Accept` is any external verifier predicate and `hSound` its soundness for
    `WeightRelation`, both ordinary arguments rather than axioms; `hAgree` relates it to
    `weightImplVerify` only on the honest locus, which is the largest set where agreement is
    consistent (`weight_impl_accepts_without_relation` refutes the unrestricted form). This replaces
    the removed `weight_impl_knowledge_sound`: acceptance is consumed here, through `hAgree`,
    instead of being assumed to imply the relation outright. -/
theorem weight_impl_external_soundness_composition
    (Accept : WeightStatement → WeightProof → Prop)
    (hSound : ∀ stmt p, Accept stmt p → ∃ w : WeightWitness, WeightRelation stmt w)
    (hAgree : ∀ stmt p, WeightHonestStatement stmt →
      (Accept stmt p ↔ weightImplVerify stmt p = true))
    (stmt : WeightStatement) (p : WeightProof)
    (hHonest : WeightHonestStatement stmt) (hVerify : weightImplVerify stmt p = true) :
    ∃ w : WeightWitness, WeightRelation stmt w :=
  hSound stmt p ((hAgree stmt p hHonest).2 hVerify)

/-- The residual bundle of `weight_impl_external_soundness_composition` is inhabited -- it is not
    another vacuous hypothesis -- by instantiation at the row-21 locus predicate
    (`WeightLocusAccept`, globally sound and agreeing with the implementation predicate exactly on
    the honest locus). -/
theorem weight_impl_external_soundness_composition_consistent
    (stmt : WeightStatement) (p : WeightProof)
    (hHonest : WeightHonestStatement stmt) (hVerify : weightImplVerify stmt p = true) :
    ∃ w : WeightWitness, WeightRelation stmt w := by
  rw [weightImplVerify_eq_verifyWeight] at hVerify
  exact theorem_weight_external_soundness_composition_consistent stmt p hHonest hVerify

end Refinement