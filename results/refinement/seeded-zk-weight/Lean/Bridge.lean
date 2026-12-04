import LeanFormalization.SeededWeightUpdate

/-!
# Seeded ZK weight-update bridge: theorem reference and concrete checks

Lean half of `results/refinement/seeded-zk-weight/`. Go pins the MiMC digests
and the eight centred noise values produced by
`internal/zkweight_seeded_derivation.go` / `internal/zkweight_seeded_circuit.go`.

This file pins the Lean theorems that those Go values are instances of:

* `seededNoiseComponent_window` / `seededNoiseVector_window`: the derived
  noise lies in the centred 16-bit window `[-32768, 32767]` that the circuit
  enforces (`NoiseSeedBits = 16`). The two `example`s below instantiate the
  generic theorem at the concrete index 3 that Go pins.
* `seededNoiseSeed_notResumableFromPublicState` and
  `mimcNewNoiseSeed_absorbsSecretLast`: the private element is absorbed last,
  so the published commitment is not a chaining prefix of the private seed
  (the legacy length-extension defect is the negative control).
* `seededDomainTags_pairwiseDistinct`: the three protocol tags are distinct
  field elements (domain separation at the tag level only).
* `seeded_impl_accept_iff` / `seeded_impl_complete` / `seeded_impl_binding`:
  the circuit's acceptance predicate, completeness and binding at the
  modelled level. Groth16/q-SDH knowledge soundness is NOT claimed (see README).

Nothing here evaluates MiMC: the Lean development treats the round constants
as a parameter (Mathlib cannot reproduce gnark-crypto's sha3-derived
`seed`-derived constants), so the Lean side proves structure, not digests.
The concrete digests are the Go side's job, and are pinned in
`expected/go_output.json`.
-/

open LeanFormalization

/- Concrete instances of the generic 16-bit window theorem at the indices Go
   pins (index 3 is the repo golden vector). -/
example : -32768 ≤ seededNoiseComponent 0 3 ∧ seededNoiseComponent 0 3 ≤ 32767 :=
  seededNoiseComponent_window 0 3

example : ∀ n ∈ seededNoiseVector (0 : Int), -32768 ≤ n ∧ n ≤ 32767 :=
  seededNoiseVector_window 0

/- Domain separation: the three tags are distinct field elements. -/
#check seededDomainTags_pairwiseDistinct
#print axioms seededDomainTags_pairwiseDistinct

/- Private element absorbed last; the public commitment is not a prefix of the
   private seed chain. -/
#check mimcNewNoiseSeed_absorbsSecretLast
#print axioms mimcNewNoiseSeed_absorbsSecretLast

#check seededNoiseSeed_notResumableFromPublicState
#print axioms seededNoiseSeed_notResumableFromPublicState

#check seededWeight_noise_seed_determined
#print axioms seededWeight_noise_seed_determined

/- Circuit-level refinement: acceptance iff the statement/hash/VK conditions
   hold, completeness for derived statements, binding. -/
#check seeded_impl_accept_iff
#print axioms seeded_impl_accept_iff

#check seeded_impl_complete
#print axioms seeded_impl_complete

#check seeded_impl_binding
#print axioms seeded_impl_binding

/- Axiom provenance of the window instantiations above. -/
#print axioms seededNoiseComponent_window