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

## The seeded derivation: domain separated, private element absorbed last

The seeded mode derives every private value from the client secret through
**domain-separated, secret-last** MiMC chains.  The protocol tags are ASCII
labels interpreted as big-endian field elements:

| tag label                    | field element (decimal)                                       |
| ---------------------------- | -------------------------------------------------------------- |
| `MOHAWK_SECRET_COMMIT_V2`    | 7404797800679488931254437424642314687932807724067149362       |
| `MOHAWK_NOISE_SEED_V2`       | 441360342543094690123816859007007454381842847282              |
| `MOHAWK_NOISE_COMPONENT_V2`  | 485280828665330986166540185632901313525046285138610947577394  |

so the three derivations are

    SecretCommit = MiMC(COMMIT_TAG,    ClientSecret)             -- public
    NoiseSeed    = MiMC(SEED_TAG,      RoundNonce, ClientSecret) -- private
    component_i  = MiMC(COMPONENT_TAG, i,  NoiseSeed)             -- private

(`internal/zkweight_seeded_derivation.go`, `internal/zkweight_seeded_circuit.go`).

Two structural facts are visible in those equations, and they are what this
module formalizes:

* **The private element is absorbed last.**  Every private chain absorbs its
  private element as the *final* element, so the terminal digest is produced
  by a compression whose *message* is the private element.
* **Domain separation.**  The three chains start with three different protocol
  tags, so they are three different chains, not three windows onto one chain.

## Why the previous shape was broken (negative control)

The *removed* derivation was

    oldCommit = MiMC(ClientSecret)                  -- PUBLIC
    oldSeed   = MiMC(ClientSecret, RoundNonce)      -- PRIVATE

gnark-crypto's BN254 MiMC is a zero-IV Miyaguchi-Preneel / Merkle-Damgard
chain: after absorbing `e1..ek` the internal state `s_k` **is** the digest
returned by `Sum()`, and the next element continues from that state.  Because
`MiMC(ClientSecret)` was literally the chaining state of the seed derivation,
and because both `oldCommit` and `RoundNonce` are serialized in the public
proof envelope, any observer could restore `oldCommit` as the MiMC state,
absorb the public `RoundNonce`, and reproduce the private `oldSeed`
*exactly* (classic length extension).

`seededLegacyCommitment_extendsToSeed` and `mimcLegacyCommitment_extendsToSeed`
state that break as theorems (surrogate level and generic-MiMC level), and
`seededLegacyCommitment_resumes_legacySeed` states it in the chain-state
model.  These are **negative controls**: they document the defect that was
removed.  They are not properties anyone wants.

## The chaining theorem set

The module proves the extension question at two levels, and separates the
*negative control* (the removed shape was extendable) from the *structural
result* (the new shape is not):

* **Negative control -- the removed shape was length-extendable.**
  `mimcLegacyCommitment_extendsToSeed` and
  `mimcLegacySeedDigest_keyedByPublishedCommitment` are stated over the
  **generic** MiMC chain of `Theorem5MiMCFormalization.lean`: the published
  commitment digest is the chaining state of the seed derivation, and
  absorbing the public round nonce into it reproduces the private seed digest
  exactly.  `seededLegacyCommitment_extendsToSeed`,
  `seededLegacyCommitment_resumes_legacySeed` and
  `seededLegacyCommitment_prefixOf_legacySeedChain` state the same break in
  the surrogate algebra and in the modelled chain structure.  These theorems
  exist to *document the defect*; they are not properties to keep.
* **Structural result -- the new shape is not extendable from public data.**
  `mimcChain_extends` is the generic chaining law; the new derivations are
  shown to absorb their private element as the *final message*
  (`mimcNewCommitment_absorbsSecretLast`,
  `mimcNewNoiseSeed_absorbsSecretLast`,
  `mimcNewNoiseComponent_absorbsSeedLast`,
  `mimcNewSeedDigest_messageIsPrivateSecret`).  The published commitment chain
  is shown **not** to be an absorbed-history prefix of either private chain:
  `mimcCommitmentChain_notPrefixOf_seedChain`,
  `mimcCommitmentChain_notPrefixOf_componentChain`,
  `mimcSeedChain_notPrefixOf_commitmentChain`, instantiated with the real
  protocol tags in `mimcProductionCommitment_notPrefixOf_seedChain`,
  `mimcProductionCommitment_notPrefixOf_componentChain` and
  `mimcProductionSeedChain_notPrefixOf_commitmentChain`.  At the modelled
  level the same facts are `seededCommitmentChain_notPrefixOf_noiseSeedChain`,
  `seededCommitmentChain_notPrefixOf_noiseComponentChain`,
  `seededNoiseSeedChain_notPrefixOf_commitmentChain`, together with
  `seededNoiseSeed_notResumableFromPublicState` and
  `seededNoiseComponent_notResumableFromPublicState`, which state that *no*
  public-only chaining state can finish a private derivation.
  `mimcExtensionDefectIsStructural` puts the two facts side by side: the old
  shape allows a public continuation, the new shape does not.

The domain separation used by these results is a fact about the *modelled
chain structure* (the first absorbed element identifies the chain), not a
claim that distinct tags produce distinct digests.  `seededTags_commit_ne_noiseSeed`
and its two siblings prove only that the three protocol tag *constants* are
distinct field elements.

## What the circuit actually constrains

`WeightUpdateCircuitSeeded.Define` (`internal/zkweight_seeded_circuit.go`)
constrains, for a public statement and a private witness:

1. `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)` -- the public commitment to
   the private client secret.
2. `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)` -- the private noise
   seed, derived in-circuit from the secret and the **public** round nonce.
3. every gradient component is range-checked to 64 bits in the circuit's
   `2^63`-offset encoding, i.e. the decoded signed value lies in
   `[-2^63, 2^63)`.
4. `ModelHashAfter = MiMC(ModelHashBefore, TrainingSteps, g_0..g_7)`.
5. `GradNormBound` is range-checked to 63 bits and
   `sum(g_i^2) <= GradNormBound^2`.
6. `raw_i = MiMC(COMPONENT_TAG, i, NoiseSeed)`; the circuit takes the low 16
   bits and centres them, so `noise_i = low16(raw_i) - 2^15` lies in
   `[-2^15, 2^15-1]`.
7. `NoiseNormBound` is range-checked to 63 bits and
   `sum(noise_i^2) <= NoiseNormBound^2`.
8. `UpdateHash = MiMC(DPEpsilon, TrainingSteps, g_0+n_0, ..., g_7+n_7,
   DatasetCommitment)`.
9. `DatasetCommitment != 0`.

The decisive structural difference from the legacy circuit is clauses 2 and 6:
**the noise is not a witness input.**  It is forced to be a deterministic
function of `(ClientSecret, RoundNonce)`.  `seededWeight_noise_determined`
below proves that two witnesses agreeing on the client secret agree on the
derived noise vector, so a prover cannot select the noise independently of its
secret -- exactly the property the legacy `WeightUpdateCircuit` (whose `Noise`
was a free witness array) did not have.

## Scope limits, stated openly

* **Groth16 / q-SDH knowledge soundness is NOT formalized.**  The relation below
  is the *constraint set* of the compiled R1CS.  The soundness direction
  "an accepted proof implies the statement satisfies the relation" is Groth16
  knowledge soundness for that R1CS.  It is not provable in the pinned Mathlib
  (no pairing or Tate-Weil machinery, no computational-hardness
  infrastructure) and it is **not** asserted here -- the same scope limit the
  legacy rows 21 and 22 record.  `seeded_impl_accept_iff` characterises the
  *verifier's* acceptance predicate exactly, and says nothing beyond it.
* **No differential-privacy claim.**  The noise is a deterministic centered
  truncated-PRF output, not Gaussian or Laplace sampling.  This module proves
  nothing about any distribution, sensitivity, or accountant.  There is **no**
  Gaussian/Laplace sampling guarantee here and **no** DP theorem.
* **No collision resistance, no preimage resistance, no "the new construction
  is secure" theorem.**  Nothing below shows that distinct tags give distinct
  digests, that digests are hard to invert, or that the seeded mode is safe.
  In particular the digest-level question "is the published `SecretCommit`
  equal to some intermediate digest of the noise-seed chain?" is a
  collision-resistance question and is **not** proved.  What *is* proved is
  structural: the three derivations are separate chains (different domain
  tags), the private element is absorbed last, and therefore no *public*
  element list is an absorbed-history prefix of a private derivation from
  which the private terminal digest could be reached by absorbing public
  elements only.  To keep that statement free of any collision assumption the
  chains are modelled as *tagged element lists* whose first element carries
  the domain index, and the "chaining state" questions are asked about that
  modelled structure rather than about digest equality.
* **The hash is a surrogate.**  `seededHash` is a fold over the canonical `Int`
  representatives, mirroring the legacy `weightHash` surrogate.  It is **not**
  a faithful model of gnark MiMC, and no end-to-end equivalence with
  production MiMC is claimed.  The real MiMC algebra (the Miyaguchi-Preneel
  compressor and the Merkle-Damgard chain) is formalized separately in
  `LeanFormalization/Theorem5MiMCFormalization.lean`; the chaining theorems
  below reuse that machinery and are stated about the *generic* chain.  The
  Go-side chain is pinned to the circuit empirically by
  `test/zkweight_seeded_circuit_test.go`, not by a cross-language proof.
* **No nonce-uniqueness or nonce-freshness theorem.**  The module models the
  round nonce as a public input; it says nothing about how nonces are
  generated, reused, or replayed.
* **Host-side preconditions are not circuit constraints.**  The canonicality and
  bit-length checks on `ClientSecret`, and the non-zero check on `RoundNonce`,
  are enforced by the host (`internal/zkweight_seeded_circuit.go`), not by the
  R1CS.  `SeededHostPreconditions` below models them separately so the circuit
  relation is not credited with constraints it does not have.
-/

namespace LeanFormalization

/-- The BN254 scalar field the seeded circuit hashes over -- the same field as
the legacy weight circuit, so the two relations are directly comparable. -/
def seededField : Nat := bn254Prime

/-! ## The surrogate hash and its chaining behaviour -/

/-- Surrogate deterministic hash fold over canonical `Int` representatives,
mirroring the legacy `weightHash` surrogate.  The real construction is the
BN254 MiMC chain of `Theorem5MiMCFormalization`. -/
def seededHash (xs : List Int) : Int :=
  xs.foldl (fun acc x => acc * 31 + x) 0

/-- The surrogate chain fold from an explicit initial state: the surrogate
analogue of *restoring* a MiMC state and absorbing further elements.  This is
the operation that made the removed derivation length-extendable. -/
def seededHashFrom (init : Int) (xs : List Int) : Int :=
  xs.foldl (fun acc x => acc * 31 + x) init

/-- Chaining law of the surrogate: absorbing `ys` after `xs` is the same as
restoring the state after `xs` and absorbing `ys` from there.  The generic-MiMC
version of this law is `mimcChain_extends` below. -/
theorem seededHash_append (xs ys : List Int) :
    seededHash (xs ++ ys) = seededHashFrom (seededHash xs) ys := by
  unfold seededHash seededHashFrom
  rw [List.foldl_append]

/-- The circuit's low-16-bit truncation of a hash output.  `Int`'s `%` is the
Euclidean modulus, so for a positive divisor the result lies in `[0, divisor)`. -/
def seededLow16 (x : Int) : Int := x % 65536

/-! ## Domain separation

The three protocol tags are modelled as an *indexed* domain, so that "which
chain does this state belong to" is answered structurally rather than by
comparing digests.  That is deliberate: the claim "distinct tags give distinct
digests" is a collision-resistance claim, which is **not** proved here and
must not be assumed silently. -/

/-- The three domain-separated derivations of the seeded protocol. -/
inductive SeededDomain where
  | commitment
  | noiseSeed
  | noiseComponent
  deriving Repr, DecidableEq

/-- The canonical big-endian field value of the tag label
`MOHAWK_SECRET_COMMIT_V2`. -/
def seededCommitmentTag : Nat :=
  7404797800679488931254437424642314687932807724067149362

/-- The canonical big-endian field value of the tag label
`MOHAWK_NOISE_SEED_V2`. -/
def seededNoiseSeedTag : Nat :=
  441360342543094690123816859007007454381842847282

/-- The canonical big-endian field value of the tag label
`MOHAWK_NOISE_COMPONENT_V2`. -/
def seededNoiseComponentTag : Nat :=
  485280828665330986166540185632901313525046285138610947577394

/-- The protocol tag of each domain, as the canonical big-endian field value. -/
def seededDomainTag : SeededDomain → Nat
  | .commitment => seededCommitmentTag
  | .noiseSeed => seededNoiseSeedTag
  | .noiseComponent => seededNoiseComponentTag

/-- The three protocol tags are pairwise distinct *as constants*.  This is a
statement about the tag values themselves; it says nothing about the digests
they produce (no collision-resistance claim is made or needed). -/
theorem seededDomainTags_pairwiseDistinct :
    seededCommitmentTag ≠ seededNoiseSeedTag ∧
    seededNoiseSeedTag ≠ seededNoiseComponentTag ∧
    seededCommitmentTag ≠ seededNoiseComponentTag := by
  decide

/-- Every protocol tag is a valid BN254 scalar field element (the largest tag
is 199 bits, the modulus is 254 bits). -/
theorem seededDomainTags_belowFieldPrime :
    seededCommitmentTag < bn254Prime ∧
    seededNoiseSeedTag < bn254Prime ∧
    seededNoiseComponentTag < bn254Prime := by
  decide

/-- An element absorbed by one of the seeded derivations.

* `domainTag d` is the domain-separating protocol tag of domain `d`;
* `publicValue v` is a value that appears in the public proof envelope;
* `privateValue v` is a value that does not. -/
inductive SeededElement where
  | domainTag (d : SeededDomain)
  | publicValue (v : Int)
  | privateValue (v : Int)
  deriving Repr, DecidableEq

/-- Whether an element is public, i.e. known to an observer who holds the
public proof envelope. -/
def SeededElement.IsPublic : SeededElement → Prop
  | .domainTag _ => True
  | .publicValue _ => True
  | .privateValue _ => False

/-- The integer representative an element contributes to the surrogate hash.
Domain tags contribute their canonical big-endian field value. -/
def SeededElement.value : SeededElement → Int
  | .domainTag d => (seededDomainTag d : Int)
  | .publicValue v => v
  | .privateValue v => v

/-- The surrogate digest of a list of absorbed elements. -/
def seededElementHash (els : List SeededElement) : Int :=
  seededHash (els.map SeededElement.value)

/-- `s` is an absorbed-history prefix of `d`: the chain `d` continues `s`.
Equivalently, `d = s ++ rest` for some remaining elements `rest`. -/
def SeededPrefixOf (s d : List SeededElement) : Prop :=
  ∃ rest, d = s ++ rest

/-- An observer holding the chaining state after absorbing `s` can *finish* the
derivation whose element list is `d` using public data alone exactly when the
elements still to be absorbed are all public. -/
def publiclyResumes (d s : List SeededElement) : Prop :=
  ∃ rest, d = s ++ rest ∧ ∀ e ∈ rest, e.IsPublic

/-! ## The three seeded derivations, as tagged, secret-last element lists -/

/-- The commitment derivation: the commitment tag first, the private client
secret **last**.  Its terminal digest is the public `SecretCommit`. -/
def seededCommitmentElements (secret : Int) : List SeededElement :=
  [.domainTag .commitment, .privateValue secret]

/-- The noise-seed derivation: the seed tag first, then the **public** round
nonce, then the private client secret **last**.  Its terminal digest is the
private `NoiseSeed`. -/
def seededNoiseSeedElements (nonce secret : Int) : List SeededElement :=
  [.domainTag .noiseSeed, .publicValue nonce, .privateValue secret]

/-- The noise-component derivation: the component tag first, then the public
component index, then the private noise seed **last**.  Its terminal digest is
the raw (pre-truncation) component value. -/
def seededNoiseComponentElements (index seed : Int) : List SeededElement :=
  [.domainTag .noiseComponent, .publicValue index, .privateValue seed]

/-- The public secret commitment, `MiMC(COMMIT_TAG, ClientSecret)` in the
surrogate model. -/
def seededSecretCommit (secret : Int) : Int :=
  seededElementHash (seededCommitmentElements secret)

/-- The private noise seed, `MiMC(SEED_TAG, RoundNonce, ClientSecret)` in the
surrogate model. -/
def seededNoiseSeed (nonce secret : Int) : Int :=
  seededElementHash (seededNoiseSeedElements nonce secret)

/-- One centered-16-bit noise component, exactly as the circuit computes it:
`low16(MiMC(COMPONENT_TAG, i, NoiseSeed)) - 2^15`. -/
def seededNoiseComponent (seed i : Int) : Int :=
  seededLow16 (seededElementHash (seededNoiseComponentElements i seed)) - 32768

/-- The eight-component centered-16-bit noise vector the circuit derives from
the private seed. -/
def seededNoiseVector (seed : Int) : List Int :=
  (List.range 8).map (fun i => seededNoiseComponent seed (i : Int))

/-- Squared L2 norm of a signed integer vector. -/
def seededSumSq (xs : List Int) : Int :=
  (xs.map (fun x => x * x)).foldl (· + ·) 0

/-! ## "The secret is the final message", in digest terms

The three theorems below state, in the surrogate digest algebra, the property
that makes the new derivation unlike the removed one: the private element is
the *final message* compressed into the terminal digest.  They are pure
algebra -- no hardness of the compression is claimed, and none is needed. -/

/-- **Surrogate level.**  The published commitment digest is the compression of
a public state with the private client secret as the *final message*. -/
theorem seededSecretCommit_secretIsFinalMessage (secret : Int) :
    seededSecretCommit secret
      = seededHashFrom (seededHash [(seededCommitmentTag : Int)]) [secret] := by
  unfold seededSecretCommit seededElementHash seededCommitmentElements
  simp only [List.map_cons, List.map_nil, SeededElement.value, seededDomainTag]
  have h := seededHash_append [(seededCommitmentTag : Int)] [secret]
  rw [← h]
  rfl

/-- **Surrogate level.**  The private noise-seed digest is the compression of a
state that depends only on public data (the seed tag and the round nonce),
with the private client secret as the *final message*. -/
theorem seededNoiseSeed_secretIsFinalMessage (nonce secret : Int) :
    seededNoiseSeed nonce secret
      = seededHashFrom (seededHash [(seededNoiseSeedTag : Int), nonce]) [secret] := by
  unfold seededNoiseSeed seededElementHash seededNoiseSeedElements
  simp only [List.map_cons, List.map_nil, SeededElement.value, seededDomainTag]
  have h := seededHash_append [(seededNoiseSeedTag : Int), nonce] [secret]
  rw [← h]
  rfl

/-- **Surrogate level.**  The raw noise-component digest is the compression of a
state that depends only on public data (the component tag and the component
index), with the private noise seed as the *final message*. -/
theorem seededNoiseComponent_seedIsFinalMessage (index seed : Int) :
    seededElementHash (seededNoiseComponentElements index seed)
      = seededHashFrom (seededHash [(seededNoiseComponentTag : Int), index]) [seed] := by
  unfold seededElementHash seededNoiseComponentElements
  simp only [List.map_cons, List.map_nil, SeededElement.value, seededDomainTag]
  have h := seededHash_append [(seededNoiseComponentTag : Int), index] [seed]
  rw [← h]
  rfl

/-! ## The removed derivation, kept only as a negative control

The old shape is kept in the model purely so that the length-extension break
can be stated as a theorem.  Do not read these definitions as a proposal. -/

/-- The removed commitment derivation: the bare client secret, with no domain
tag and no secret-last ordering.  Its terminal digest was *public*. -/
def seededLegacyCommitmentElements (secret : Int) : List SeededElement :=
  [.privateValue secret]

/-- The removed noise-seed derivation: the secret first, the public nonce
second.  Its terminal digest was *private*, and its chaining state after the
first absorption was the public commitment. -/
def seededLegacyNoiseSeedElements (nonce secret : Int) : List SeededElement :=
  [.privateValue secret, .publicValue nonce]

/-- The removed public commitment digest, `MiMC(ClientSecret)`. -/
def seededLegacySecretCommit (secret : Int) : Int :=
  seededHash [secret]

/-- The removed private noise-seed digest, `MiMC(ClientSecret, RoundNonce)`. -/
def seededLegacyNoiseSeed (nonce secret : Int) : Int :=
  seededHash [secret, nonce]

/-! ## Chaining states: which derivation a chaining state belongs to -/

/-- If `d = s ++ rest` and `s` is non-empty, then `d` and `s` have the same
head.  This is the elementary fact used to see that two chains with different
domain tags are different chains. -/
theorem head?_eq_of_eq_append {α} {s d : List α} {rest : List α}
    (hd : d = s ++ rest) (hs : s ≠ []) : d.head? = s.head? := by
  cases s with
  | nil => exfalso; exact absurd rfl hs
  | cons a l =>
    have hd' : d = a :: (l ++ rest) := by simpa [List.cons_append] using hd
    subst hd'
    simp

/-- **Secret absorbed last (commitment chain).**  The commitment derivation
absorbs the private client secret as its final element. -/
theorem seededCommitmentChain_secretLast (secret : Int) :
    ∃ pre, seededCommitmentElements secret = pre ++ [.privateValue secret] := by
  refine ⟨[.domainTag .commitment], ?_⟩
  simp [seededCommitmentElements]

/-- **Secret absorbed last (noise-seed chain).**  The noise-seed derivation
absorbs the private client secret as its final element, after the public tag
and the public round nonce. -/
theorem seededNoiseSeedChain_secretLast (nonce secret : Int) :
    ∃ pre, seededNoiseSeedElements nonce secret = pre ++ [.privateValue secret] := by
  refine ⟨[.domainTag .noiseSeed, .publicValue nonce], ?_⟩
  simp [seededNoiseSeedElements]

/-- **Secret absorbed last (noise-component chain).**  The component derivation
absorbs the private noise seed as its final element, after the public tag and
the public component index. -/
theorem seededNoiseComponentChain_seedLast (index seed : Int) :
    ∃ pre, seededNoiseComponentElements index seed = pre ++ [.privateValue seed] := by
  refine ⟨[.domainTag .noiseComponent, .publicValue index], ?_⟩
  simp [seededNoiseComponentElements]

/-- **Domain separation (structural).**  The commitment chain and the
noise-seed chain are different chains: they start with different protocol
tags. -/
theorem seededCommitmentChain_ne_noiseSeedChain (secret nonce : Int) :
    seededCommitmentElements secret ≠ seededNoiseSeedElements nonce secret := by
  intro h
  have h1 := congrArg List.head? h
  simp [seededCommitmentElements, seededNoiseSeedElements] at h1

/-- **Domain separation (structural).**  The noise-seed chain and the
noise-component chain are different chains: they start with different protocol
tags. -/
theorem seededNoiseSeedChain_ne_noiseComponentChain (nonce secret index seed : Int) :
    seededNoiseSeedElements nonce secret ≠ seededNoiseComponentElements index seed := by
  intro h
  have h1 := congrArg List.head? h
  simp [seededNoiseSeedElements, seededNoiseComponentElements] at h1

/-- **Domain separation (structural).**  The commitment chain and the
noise-component chain are different chains. -/
theorem seededCommitmentChain_ne_noiseComponentChain (secret index seed : Int) :
    seededCommitmentElements secret ≠ seededNoiseComponentElements index seed := by
  intro h
  have h1 := congrArg List.head? h
  simp [seededCommitmentElements, seededNoiseComponentElements] at h1

/-- **The published commitment is not a chaining state of the noise-seed
derivation.**  The two chains start with different protocol tags, so the
public commitment chain is not an absorbed-history prefix of the noise-seed
chain: there is no way to continue the noise-seed chain from the published
commitment.  This is the structural content of the fix, and it is stated over
the modelled chain structure -- no collision-resistance assumption is used. -/
theorem seededCommitmentChain_notPrefixOf_noiseSeedChain (secret nonce : Int) :
    ¬ SeededPrefixOf (seededCommitmentElements secret)
        (seededNoiseSeedElements nonce secret) := by
  rintro ⟨rest, hd⟩
  have hhead : (seededNoiseSeedElements nonce secret).head?
      = (seededCommitmentElements secret).head? :=
    head?_eq_of_eq_append hd (by simp [seededCommitmentElements])
  simp [seededNoiseSeedElements, seededCommitmentElements] at hhead

/-- **The published commitment is not a chaining state of the noise-component
derivation.** -/
theorem seededCommitmentChain_notPrefixOf_noiseComponentChain
    (secret index seed : Int) :
    ¬ SeededPrefixOf (seededCommitmentElements secret)
        (seededNoiseComponentElements index seed) := by
  rintro ⟨rest, hd⟩
  have hhead : (seededNoiseComponentElements index seed).head?
      = (seededCommitmentElements secret).head? :=
    head?_eq_of_eq_append hd (by simp [seededCommitmentElements])
  simp [seededNoiseComponentElements, seededCommitmentElements] at hhead

/-- **The noise-seed chain is not a chaining state of the commitment
derivation.** -/
theorem seededNoiseSeedChain_notPrefixOf_commitmentChain (secret nonce : Int) :
    ¬ SeededPrefixOf (seededNoiseSeedElements nonce secret)
        (seededCommitmentElements secret) := by
  rintro ⟨rest, hd⟩
  have hhead : (seededCommitmentElements secret).head?
      = (seededNoiseSeedElements nonce secret).head? :=
    head?_eq_of_eq_append hd (by simp [seededNoiseSeedElements])
  simp [seededNoiseSeedElements, seededCommitmentElements] at hhead

/-- **The private noise seed cannot be reached from a public state.**  If the
noise-seed derivation can be finished from a chaining state using public
elements alone, then the private client secret must already have been absorbed
into that state -- but the secret is absorbed *last*, so it cannot be, and a
state consisting only of public elements cannot contain it.  This is the
"private element absorbed last" property in its usable form. -/
theorem seededNoiseSeed_notResumableFromPublicState (nonce secret : Int)
    (s : List SeededElement) (hpub : ∀ e ∈ s, e.IsPublic) :
    ¬ publiclyResumes (seededNoiseSeedElements nonce secret) s := by
  intro h
  obtain ⟨rest, hd, hrest⟩ := h
  have hmem : SeededElement.privateValue secret ∈ seededNoiseSeedElements nonce secret := by
    simp [seededNoiseSeedElements]
  rw [hd] at hmem
  rcases List.mem_append.mp hmem with h1 | h2
  · exact hpub _ h1
  · exact hrest _ h2

/-- **The private noise component cannot be reached from a public state.**
Same argument for the component chain, whose private element is the noise
seed. -/
theorem seededNoiseComponent_notResumableFromPublicState (index seed : Int)
    (s : List SeededElement) (hpub : ∀ e ∈ s, e.IsPublic) :
    ¬ publiclyResumes (seededNoiseComponentElements index seed) s := by
  intro h
  obtain ⟨rest, hd, hrest⟩ := h
  have hmem : SeededElement.privateValue seed ∈ seededNoiseComponentElements index seed := by
    simp [seededNoiseComponentElements]
  rw [hd] at hmem
  rcases List.mem_append.mp hmem with h1 | h2
  · exact hpub _ h1
  · exact hrest _ h2

/-- **The published commitment cannot be extended into the noise-seed
derivation.**  The published commitment chain is not an absorbed-history
prefix of the noise-seed chain, so there is no way to continue that chain
from the published commitment -- and in particular not by absorbing the public
round nonce, which is exactly what broke the removed construction. -/
theorem seededCommitment_notPubliclyExtends_noiseSeed (secret nonce : Int) :
    ¬ publiclyResumes (seededNoiseSeedElements nonce secret)
        (seededCommitmentElements secret) := by
  intro h
  obtain ⟨rest, hd, _⟩ := h
  exact seededCommitmentChain_notPrefixOf_noiseSeedChain secret nonce ⟨rest, hd⟩

/-- **The published commitment cannot be extended into the noise-component
derivation.** -/
theorem seededCommitment_notPubliclyExtends_noiseComponent (secret index seed : Int) :
    ¬ publiclyResumes (seededNoiseComponentElements index seed)
        (seededCommitmentElements secret) := by
  intro h
  obtain ⟨rest, hd, _⟩ := h
  exact seededCommitmentChain_notPrefixOf_noiseComponentChain secret index seed ⟨rest, hd⟩

/-- **The published commitment is the terminal state of the commitment
chain.**  The commitment chain absorbs exactly the domain tag and the private
client secret, and its terminal digest is the published `SecretCommit`. -/
theorem seededCommitmentChain_isTerminal (secret : Int) :
    seededSecretCommit secret = seededElementHash (seededCommitmentElements secret) ∧
      seededCommitmentElements secret =
        [.domainTag .commitment] ++ [.privateValue secret] := by
  constructor
  · rfl
  · simp [seededCommitmentElements]

/-! ## The real MiMC chaining algebra

The theorems above are stated over the *modelled* chain structure.  The actual
Miyaguchi-Preneel / Merkle-Damgard algebra is available in
`LeanFormalization/Theorem5MiMCFormalization.lean`, and the theorems below
reuse that machinery (`mimcCompress`, `mimcHashChain`, `mimcEncrypt_injective`)
rather than reinventing it.  They are stated for the **generic** chain,
generic in the prime `p`, the exponent `e` and the round constants `cs`; the
tag values enter only as ordinary field elements, because the chaining
properties below do not depend on what the first element is. -/

/-- The MiMC chain over the empty input list is the initial state. -/
theorem mimcHashChain_nil (p e : Nat) (cs : List (ZMod p)) (init : ZMod p) :
    mimcHashChain p e cs init [] = init := rfl

/-- Absorbing one element advances the chain by exactly one compression. -/
theorem mimcHashChain_cons (p e : Nat) (cs : List (ZMod p)) (init : ZMod p)
    (x : ZMod p) (xs : List (ZMod p)) :
    mimcHashChain p e cs init (x :: xs)
      = mimcHashChain p e cs (mimcCompress p e init cs x) xs := rfl

/-- **Chaining law of the real MiMC chain.**  Absorbing `ys` after `xs` is the
same as restoring the chain state after `xs` and absorbing `ys` from there.
This is the mechanism that made the removed derivation break. -/
theorem mimcChain_extends (p e : Nat) (cs : List (ZMod p)) (init : ZMod p)
    (xs ys : List (ZMod p)) :
    mimcHashChain p e cs init (xs ++ ys)
      = mimcHashChain p e cs (mimcHashChain p e cs init xs) ys := by
  unfold mimcHashChain
  rw [List.foldl_append]

/-- **Negative control (real MiMC chain).**  In the removed shape the public
commitment digest `MiMC(ClientSecret)` *was* the chaining state of the seed
derivation, so restoring it and absorbing the public round nonce reproduced
the private noise seed exactly.  Stated over the generic chain; this is the
defect that was removed, not a property to keep. -/
theorem mimcLegacyCommitment_extendsToSeed (p e : Nat) (cs : List (ZMod p))
    (init secret nonce : ZMod p) :
    mimcHashChain p e cs init [secret, nonce]
      = mimcHashChain p e cs (mimcHashChain p e cs init [secret]) [nonce] := by
  simpa using mimcChain_extends p e cs init [secret] [nonce]

/-- **Negative control (real MiMC chain).**  Equivalently: the removed seed
digest is the compression of the *published* commitment digest with the public
nonce.  The chaining state -- the thing an observer restores -- is public, and
so is the message.  This is the "resumable from the public envelope" shape. -/
theorem mimcLegacySeedDigest_keyedByPublishedCommitment (p e : Nat)
    (cs : List (ZMod p)) (init secret nonce : ZMod p) :
    mimcHashChain p e cs init [secret, nonce]
      = mimcCompress p e (mimcHashChain p e cs init [secret]) cs nonce := by
  simp only [mimcHashChain_cons, mimcHashChain_nil]

/-- **The new commitment chain absorbs the secret last.**  The public
commitment digest is the terminal state of a chain whose final absorption
consumes the private client secret; the state before that absorption,
`MiMC(COMMIT_TAG)`, is computable from public data, but the terminal digest is
not, because the final compression consumes the secret. -/
theorem mimcNewCommitment_absorbsSecretLast (p e : Nat) (cs : List (ZMod p))
    (init tag secret : ZMod p) :
    mimcHashChain p e cs init [tag, secret]
      = mimcCompress p e (mimcHashChain p e cs init [tag]) cs secret := by
  simp only [mimcHashChain_cons, mimcHashChain_nil]

/-- **The new noise-seed chain absorbs the secret last.**  The private noise
seed digest is the terminal state of a chain whose last absorption consumes
the private client secret; the state before it,
`MiMC(SEED_TAG, RoundNonce)`, is computable from public data alone. -/
theorem mimcNewNoiseSeed_absorbsSecretLast (p e : Nat) (cs : List (ZMod p))
    (init tag nonce secret : ZMod p) :
    mimcHashChain p e cs init [tag, nonce, secret]
      = mimcCompress p e (mimcHashChain p e cs init [tag, nonce]) cs secret := by
  simp only [mimcHashChain_cons, mimcHashChain_nil]

/-- **The new noise-component chain absorbs the private seed last.** -/
theorem mimcNewNoiseComponent_absorbsSeedLast (p e : Nat) (cs : List (ZMod p))
    (init tag index seed : ZMod p) :
    mimcHashChain p e cs init [tag, index, seed]
      = mimcCompress p e (mimcHashChain p e cs init [tag, index]) cs seed := by
  simp only [mimcHashChain_cons, mimcHashChain_nil]

/-- **The new seed digest's final compression has the private secret as its
message.**  In the removed shape the final compression's *chaining state* was
the published commitment digest and its message was the public nonce (see
`mimcLegacySeedDigest_keyedByPublishedCommitment`); in the new shape the
message is the private secret.  This is the structural difference between
"resumable from the public envelope" and "not resumable".  It is a statement
about the *algebraic shape* of the chain; it claims no hardness of the
compression function and uses no collision-resistance or preimage-resistance
assumption. -/
theorem mimcNewSeedDigest_messageIsPrivateSecret (p e : Nat) (cs : List (ZMod p))
    (init tag nonce secret : ZMod p) :
    mimcHashChain p e cs init [tag, nonce, secret]
      = mimcCompress p e (mimcHashChain p e cs init [tag, nonce]) cs secret ∧
      mimcHashChain p e cs init [tag, nonce]
        = mimcCompress p e (mimcHashChain p e cs init [tag]) cs nonce := by
  refine ⟨mimcNewNoiseSeed_absorbsSecretLast p e cs init tag nonce secret, ?_⟩
  simp only [mimcHashChain_cons, mimcHashChain_nil]

/-- **The production commitment tag and the production noise-seed tag are
distinct *field elements*.**  Both constants are below the BN254 modulus, so
their canonical field representatives differ.  This is arithmetic about the
tag constants themselves; it says nothing about the digests those tags
produce (no collision-resistance claim is made). -/
theorem seededTags_commit_ne_noiseSeed :
    (seededCommitmentTag : ZMod bn254Prime) ≠ (seededNoiseSeedTag : ZMod bn254Prime) := by
  intro h
  have hv := congrArg ZMod.val h
  have hlt1 := seededDomainTags_belowFieldPrime.1
  have hlt2 := seededDomainTags_belowFieldPrime.2.1
  have hne : seededCommitmentTag = seededNoiseSeedTag := by
    simpa [ZMod.val_natCast_of_lt hlt1, ZMod.val_natCast_of_lt hlt2] using hv
  exact absurd hne seededDomainTags_pairwiseDistinct.1

/-- **The production noise-seed tag and the production noise-component tag are
distinct field elements.** -/
theorem seededTags_noiseSeed_ne_component :
    (seededNoiseSeedTag : ZMod bn254Prime) ≠ (seededNoiseComponentTag : ZMod bn254Prime) := by
  intro h
  have hv := congrArg ZMod.val h
  have hlt1 := seededDomainTags_belowFieldPrime.2.1
  have hlt2 := seededDomainTags_belowFieldPrime.2.2
  have hne : seededNoiseSeedTag = seededNoiseComponentTag := by
    simpa [ZMod.val_natCast_of_lt hlt1, ZMod.val_natCast_of_lt hlt2] using hv
  exact absurd hne seededDomainTags_pairwiseDistinct.2.1

/-- **The production commitment tag and the production noise-component tag are
distinct field elements.** -/
theorem seededTags_commit_ne_component :
    (seededCommitmentTag : ZMod bn254Prime) ≠ (seededNoiseComponentTag : ZMod bn254Prime) := by
  intro h
  have hv := congrArg ZMod.val h
  have hlt1 := seededDomainTags_belowFieldPrime.1
  have hlt2 := seededDomainTags_belowFieldPrime.2.2
  have hne : seededCommitmentTag = seededNoiseComponentTag := by
    simpa [ZMod.val_natCast_of_lt hlt1, ZMod.val_natCast_of_lt hlt2] using hv
  exact absurd hne seededDomainTags_pairwiseDistinct.2.2

/-- **Generic MiMC chain level: the commitment chain is not an absorbed-history
prefix of the noise-seed chain.**  The two derivations absorb their first
element from different protocol domains, so a state reached by the commitment
chain is not a state *on* the noise-seed chain: the commitment chain cannot be
continued into the seed derivation.  This is the generic-chain counterpart of
`seededCommitmentChain_notPrefixOf_noiseSeedChain`, and it uses only the
distinctness of the two domain tags -- no collision-resistance or
preimage-resistance assumption. -/
theorem mimcCommitmentChain_notPrefixOf_seedChain (p : Nat)
    (tagC tagS : ZMod p) (secret nonce : ZMod p) (h : tagC ≠ tagS) :
    ¬ ∃ rest : List (ZMod p), [tagS, nonce, secret] = [tagC, secret] ++ rest := by
  rintro ⟨rest, hd⟩
  have h1 := congrArg List.head? hd
  simp at h1
  exact h h1.symm

/-- **Generic MiMC chain level: the commitment chain is not an absorbed-history
prefix of the noise-component chain.** -/
theorem mimcCommitmentChain_notPrefixOf_componentChain (p : Nat)
    (tagC tagK : ZMod p) (secret index seed : ZMod p) (h : tagC ≠ tagK) :
    ¬ ∃ rest : List (ZMod p), [tagK, index, seed] = [tagC, secret] ++ rest := by
  rintro ⟨rest, hd⟩
  have h1 := congrArg List.head? hd
  simp at h1
  exact h h1.symm

/-- **Generic MiMC chain level: the noise-seed chain is not an absorbed-history
prefix of the commitment chain.**  The two derivations absorb different
numbers of elements, and in particular the commitment chain's only private
element is absorbed at its end, so it is not a continuation of the seed chain. -/
theorem mimcSeedChain_notPrefixOf_commitmentChain (p : Nat)
    (tagC tagS : ZMod p) (secret nonce : ZMod p) (h : tagC ≠ tagS) :
    ¬ ∃ rest : List (ZMod p), [tagC, secret] = [tagS, nonce, secret] ++ rest := by
  rintro ⟨rest, hd⟩
  have h1 := congrArg List.head? hd
  simp at h1
  exact h h1

/-- **Production instantiation: with the real protocol tags, the published
commitment chain is not an absorbed-history prefix of the noise-seed chain.**
This is the generic-MiMC statement that the published `SecretCommit` is not a
chaining state of the private seed derivation. -/
theorem mimcProductionCommitment_notPrefixOf_seedChain (secret nonce : ZMod bn254Prime) :
    ¬ ∃ rest : List (ZMod bn254Prime),
        [(seededNoiseSeedTag : ZMod bn254Prime), nonce, secret]
          = [(seededCommitmentTag : ZMod bn254Prime), secret] ++ rest :=
  mimcCommitmentChain_notPrefixOf_seedChain bn254Prime
    (seededCommitmentTag : ZMod bn254Prime) (seededNoiseSeedTag : ZMod bn254Prime)
    secret nonce seededTags_commit_ne_noiseSeed

/-- **Production instantiation: with the real protocol tags, the published
commitment chain is not an absorbed-history prefix of the noise-component
chain.** -/
theorem mimcProductionCommitment_notPrefixOf_componentChain
    (index seed : ZMod bn254Prime) :
    ¬ ∃ rest : List (ZMod bn254Prime),
        [(seededNoiseComponentTag : ZMod bn254Prime), index, seed]
          = [(seededCommitmentTag : ZMod bn254Prime), seed] ++ rest :=
  mimcCommitmentChain_notPrefixOf_componentChain bn254Prime
    (seededCommitmentTag : ZMod bn254Prime) (seededNoiseComponentTag : ZMod bn254Prime)
    seed index seed seededTags_commit_ne_component

/-- **Production instantiation: the noise-seed chain is not an absorbed-history
prefix of the commitment chain.** -/
theorem mimcProductionSeedChain_notPrefixOf_commitmentChain
    (secret nonce : ZMod bn254Prime) :
    ¬ ∃ rest : List (ZMod bn254Prime),
        [(seededCommitmentTag : ZMod bn254Prime), secret]
          = [(seededNoiseSeedTag : ZMod bn254Prime), nonce, secret] ++ rest :=
  mimcSeedChain_notPrefixOf_commitmentChain bn254Prime
    (seededCommitmentTag : ZMod bn254Prime) (seededNoiseSeedTag : ZMod bn254Prime)
    secret nonce seededTags_commit_ne_noiseSeed

/-- **What is NOT proved (documented, not assumed).**  The theorems above show
that the published commitment is not a chaining state of the private
derivations *at the level of the modelled chain structure*.  They do **not**
show that the published commitment digest is *different* from every
intermediate digest of the noise-seed chain: that is a collision-resistance
question and is out of scope for this module and for the pinned Mathlib.  The
structural statement is the one that matters for the length-extension defect,
because the defect was an *extension* (resumption) of a published chaining
state, not an inversion of a digest. -/
theorem mimcExtensionDefectIsStructural (p : Nat)
    (tagC tagS : ZMod p) (secret nonce : ZMod p) (h : tagC ≠ tagS) :
    (¬ ∃ rest : List (ZMod p), [tagS, nonce, secret] = [tagC, secret] ++ rest) ∧
      (∃ rest : List (ZMod p), [secret, nonce] = [secret] ++ rest) := by
  refine ⟨mimcCommitmentChain_notPrefixOf_seedChain p tagC tagS secret nonce h, ⟨[nonce], rfl⟩⟩

/-- **The cipher is injective in its message.**  Reuses
`mimcEncrypt_injective` from `Theorem5MiMCFormalization`.  This is the
algebraic reason the removed break was a *resumption* break rather than an
inversion break: the attacker never had to invert the cipher, because the
published commitment digest already **was** the chaining state and the only
remaining message (the round nonce) was public.  Uniqueness of the preimage
does not make a message computable; it only says the compression is
unambiguous. -/
theorem mimcCipher_injective_in_message (p e : Nat) (hp : Nat.Prime p)
    (he : Nat.Coprime e (p - 1)) (hepos : 0 < e) (cs : List (ZMod p))
    (key a b : ZMod p)
    (h : mimcEncrypt p e key cs a = mimcEncrypt p e key cs b) : a = b :=
  mimcEncrypt_injective p e hp he hepos key cs h

/-! ## Caller-supplied data, witness, statement, proof -/

/-- Caller-supplied public values for the seeded circuit.  The derived hashes
and the secret commitment are computed, not given. -/
structure SeededWeightPublicInputs where
  modelHashBefore : Int
  datasetCommitment : Int
  gradNormBound : Int
  dpEpsilon : Int
  noiseNormBound : Int
  roundNonce : Int

/-- Private witness for the seeded circuit.  Deliberately has **no** noise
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
private witness.  Mirrors `internal.DeriveWeightSeededStatement`. -/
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
    secretCommit := seededSecretCommit w.clientSecret
    roundNonce := i.roundNonce }

/-- The seeded circuit relation, transcribed constraint-by-constraint from
`WeightUpdateCircuitSeeded.Define`.  The thirteen conjuncts are deliberately
**flat** (no nested conjunctions), so that each circuit constraint is one
destructurable fact:

    1. `SecretCommit = MiMC(COMMIT_TAG, ClientSecret)`;
    2. `NoiseSeed = MiMC(SEED_TAG, RoundNonce, ClientSecret)`;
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
  stmt.secretCommit = seededSecretCommit w.clientSecret ∧
  w.noiseSeed = seededNoiseSeed stmt.roundNonce w.clientSecret ∧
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
    (hns : w.noiseSeed = seededNoiseSeed i.roundNonce w.clientSecret)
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
    (hns : w.noiseSeed = seededNoiseSeed i.roundNonce w.clientSecret)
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
carry an arbitrary commitment, it is `MiMC(COMMIT_TAG, ClientSecret)`.  This
is the clause that makes `SecretCommit` a binding public value rather than a
free field the prover chooses. -/
theorem seededWeight_secret_commitment_determined (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w) :
    stmt.secretCommit = seededSecretCommit w.clientSecret := by
  rcases hrel with ⟨hcommit, _, _, _, _, _, _, _, _, _, _, _, _⟩
  exact hcommit

/-- The noise seed is *forced*: it is `MiMC(SEED_TAG, RoundNonce,
ClientSecret)`.  A prover cannot present an arbitrary seed. -/
theorem seededWeight_noise_seed_determined (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w) :
    w.noiseSeed = seededNoiseSeed stmt.roundNonce w.clientSecret := by
  rcases hrel with ⟨_, hseed, _, _, _, _, _, _, _, _, _, _, _⟩
  exact hseed

/-- The centered-16-bit window, proved on an arbitrary residue so that no
tactic ever has to reason about a `%` term directly. -/
theorem int_low16_window_aux (r : Int) (h0 : 0 ≤ r) (h1 : r < 65536) :
    -32768 ≤ r - 32768 ∧ r - 32768 ≤ 32767 := by
  constructor <;> omega

/-- The centered-16-bit window holds by construction: the low 16 bits of a
hash output are in `[0, 2^16)`, so the centred component is in
`[-2^15, 2^15-1]`.  This is the machine-checked counterpart of the Go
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
  exact int_low16_window (seededElementHash (seededNoiseComponentElements i seed))

/-- Every component of the derived noise vector lies in the centred 16-bit
window. -/
theorem seededNoiseVector_window (seed : Int) :
    ∀ n ∈ seededNoiseVector seed, -32768 ≤ n ∧ n ≤ 32767 := by
  intro n hn
  rcases List.mem_map.mp hn with ⟨i, -, rfl⟩
  exact seededNoiseComponent_window seed (i : Int)

/-- **The noise is not prover-chosen.**  Two witnesses of the same statement
that agree on the client secret agree on the derived noise vector, because the
seed is `MiMC(SEED_TAG, RoundNonce, ClientSecret)` and the noise is a function
of the seed.  This is the property the seeded circuit adds over the legacy
`WeightUpdateCircuit`, whose `Noise` was a free witness array. -/
theorem seededWeight_noise_determined (stmt : SeededWeightStatement)
    (w1 w2 : SeededWeightWitness)
    (h1 : SeededWeightRelation stmt w1) (h2 : SeededWeightRelation stmt w2)
    (hsec : w1.clientSecret = w2.clientSecret) :
    seededNoiseVector w1.noiseSeed = seededNoiseVector w2.noiseSeed := by
  rcases h1 with ⟨_, hs1, _, _, _, _, _, _, _, _, _, _, _⟩
  rcases h2 with ⟨_, hs2, _, _, _, _, _, _, _, _, _, _, _⟩
  have hseed : w1.noiseSeed = w2.noiseSeed := by
    calc w1.noiseSeed = seededNoiseSeed stmt.roundNonce w1.clientSecret := hs1
      _ = seededNoiseSeed stmt.roundNonce w2.clientSecret := by rw [hsec]
      _ = w2.noiseSeed := hs2.symm
  rw [hseed]

/-- Consequently, two witnesses of the same statement that agree on the client
secret, on the gradients and on the training steps produce the same noised
update: the update hash is forced by the secret and the nonce, not chosen by
the prover.  The two sides are written with the *derived* seed
`MiMC(SEED_TAG, RoundNonce, ClientSecret)` on both sides, which is exactly the
seed the circuit constrains (conjunct 2). -/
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
  -- The relation forces each witness's seed to be
  -- MiMC(SEED_TAG, RoundNonce, ClientSecret); equal secrets therefore give
  -- equal seeds, hence equal noise vectors.
  rcases h1 with ⟨_, hs1, _, _, _, _, _, _, _, _, _, _, _⟩
  rcases h2 with ⟨_, hs2, _, _, _, _, _, _, _, _, _, _, _⟩
  have hseed : w1.noiseSeed = w2.noiseSeed := by
    calc w1.noiseSeed = seededNoiseSeed stmt.roundNonce w1.clientSecret := hs1
      _ = seededNoiseSeed stmt.roundNonce w2.clientSecret := by rw [hsec]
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

/-- Negative control: a witness carrying a noise seed that is *not* the
derived `MiMC(SEED_TAG, RoundNonce, ClientSecret)` is rejected.  The seed is
forced, so the prover cannot substitute a seed of their choosing -- least of
all a seed derived from the removed (length-extendable) shape. -/
theorem seededWeight_wrong_noise_seed_rejected (stmt : SeededWeightStatement)
    (w : SeededWeightWitness) (hrel : SeededWeightRelation stmt w)
    (hwrong : w.noiseSeed ≠ seededNoiseSeed stmt.roundNonce w.clientSecret) : False := by
  rcases hrel with ⟨_, hseed, _, _, _, _, _, _, _, _, _, _, _⟩
  exact hwrong hseed

/-- **Negative control (structural).**  The *removed* (untagged,
length-extendable) noise-seed derivation and the new (tagged, secret-last)
noise-seed derivation are different derivations: the new one absorbs the seed
tag first, the removed one absorbed the secret first.  So the two shapes are
distinguished by their structure, not by any assumption about digests. -/
theorem seededNoiseSeedShape_ne_legacyNoiseSeedShape (nonce secret : Int) :
    seededNoiseSeedElements nonce secret
      ≠ seededLegacyNoiseSeedElements nonce secret := by
  intro h
  have h1 := congrArg List.head? h
  simp [seededNoiseSeedElements, seededLegacyNoiseSeedElements] at h1

/-- **Negative control (structural, side by side).**  The removed derivation
allows a public continuation -- the published commitment chain is an
absorbed-history prefix of the seed chain and the remaining element is the
public round nonce -- whereas the new derivation allows none.  This is the
whole shape of the defect and of the repair, in one statement. -/
theorem seededShape_extensionDefectIsStructural (nonce secret : Int) :
    (∃ rest, seededLegacyNoiseSeedElements nonce secret
        = seededLegacyCommitmentElements secret ++ rest ∧
        ∀ e ∈ rest, e.IsPublic) ∧
      (¬ ∃ rest, seededNoiseSeedElements nonce secret
          = seededCommitmentElements secret ++ rest) := by
  refine ⟨⟨[SeededElement.publicValue nonce], rfl, ?_⟩, ?_⟩
  · intro e he
    rcases List.mem_cons.mp he with rfl | h
    · simp [SeededElement.IsPublic]
    · exact absurd h (by simp)
  · rintro ⟨rest, hd⟩
    have hhead := head?_eq_of_eq_append hd (by simp [seededCommitmentElements])
    simp [seededNoiseSeedElements, seededCommitmentElements] at hhead

/-! ## The removed construction, as a negative control (surrogate and chain level)

The theorems in this section exist to document the defect that was fixed.
They are *not* properties of the current construction. -/

/-- **Negative control (surrogate level).**  The removed derivation *was*
length-extendable: the public commitment digest was the chaining state of the
seed derivation, so absorbing the public round nonce into it reproduced the
private noise-seed digest exactly.  Stated as a theorem about the removed
shape, i.e. as evidence that the old construction was broken. -/
theorem seededLegacyCommitment_extendsToSeed (secret nonce : Int) :
    seededHashFrom (seededLegacySecretCommit secret) [nonce]
      = seededLegacyNoiseSeed nonce secret := by
  have h := seededHash_append [secret] [nonce]
  simp only [seededLegacySecretCommit, seededLegacyNoiseSeed]
  rw [← h]
  rfl

/-- **Negative control (chain-state level).**  In the removed shape the public
commitment's absorbed history was exactly a prefix of the private seed chain's
history, and the only remaining element was the public round nonce -- so the
private digest was reachable from public data.  The new shape has no such
prefix. -/
theorem seededLegacyCommitment_resumes_legacySeed (secret nonce : Int) :
    publiclyResumes (seededLegacyNoiseSeedElements nonce secret)
      (seededLegacyCommitmentElements secret) := by
  refine ⟨[SeededElement.publicValue nonce], ?_, ?_⟩
  · simp [seededLegacyNoiseSeedElements, seededLegacyCommitmentElements,
      List.cons_append]
  · intro e he
    rcases List.mem_cons.mp he with rfl | h
    · simp [SeededElement.IsPublic]
    · exact absurd h (by simp)

/-- **Negative control (chain-state level).**  In the removed shape the public
commitment and the private seed lived on the *same* chain, so the public
digest was literally a chaining state of the private derivation.  In the new
shape they live on different chains (see
`seededCommitmentChain_notPrefixOf_noiseSeedChain`). -/
theorem seededLegacyCommitment_prefixOf_legacySeedChain (secret nonce : Int) :
    SeededPrefixOf (seededLegacyCommitmentElements secret)
      (seededLegacyNoiseSeedElements nonce secret) := by
  refine ⟨[SeededElement.publicValue nonce], ?_⟩
  simp [seededLegacyNoiseSeedElements, seededLegacyCommitmentElements,
    List.cons_append]

/-! ## Host-side preconditions (not circuit constraints)

The canonicality and bit-length checks on `ClientSecret`, and the non-zero
check on `RoundNonce`, are enforced by the Go host in
`internal/zkweight_seeded_circuit.go`, not by the R1CS.  They are modelled
here separately so that the circuit relation is not credited with constraints
it does not have. -/

/-- Host-side preconditions the Go prover enforces before proving.  The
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
verifier.  The predicate below models the *comparison* half -- the part that is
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
non-zero dataset commitment.  In particular it does **not** inspect the noise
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
rejected.  This is the binding the seeded envelope adds over the legacy one. -/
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
