# Committee selection audit — i.i.d. repair has a new VRF runtime approximation

Status: **implemented (empirically tested; conditioned on beacon assumption)**. The probabilistic Byzantine repair in rows 1 and 17 of
`proofs/FORMAL_TRACEABILITY_MATRIX.md` is a theorem about an *idealized* i.i.d.
Bernoulli committee model. No production path in this repository assigns nodes to
Byzantine committees through the old simulator shuffle; the production path now
uses a signed epoch beacon and RFC 9381 VRF sortition. The Go election is a
verifiable pseudorandom approximation of that model, not a machine-checked
cross-language proof, and it remains conditioned on beacon unpredictability and
unbiasedness before epoch lock. The affected rows are demoted from deployment
guarantees and row 51 records the empirical implementation.

## What the code does today

- Production gradient filtering is `cmd/orchestrator/gradient_filter.go:14-20`
  (`internal.MultiKrumAggregate`), with decision logs at `:87-94`. It selects
  gradients from a flat batch; it does not form committees.
- `internal/multikrum.go` contains no assignment logic (no `rand`, `Shuffle`,
  `seed`, `committee` or `assign` matches). `internal/federation/*` likewise has
  no Byzantine committee assignment.
- `internal/hbft` was previously imported only by `test/hbft_statistical_sanity_test.go:9`
  and `test/hbft_trace_test.go:11`; as of 2026-12-18, `internal/federation/committee.go`
  imports it and exposes `CommitteeElection` plus `Coordinator.ElectCommittee`.
  The production election path is `internal/hbft/committee_election.go` (RFC 9381
  VRF via `github.com/tmc/vrf`) with signed beacons and fail-closed validation.
  The simulator PCG shuffle remains strictly test-only.
- The simulated assignment is `internal/hbft/simulator.go:160`
  (`rand.New(rand.NewPCG(s.cfg.Seed, uint64(s.round)))`), `:174-175`
  (`rng.Shuffle` of a copied tier pool), and `:178-180` (fixed-size slices). The
  round counter increments at `:220`. Given seed and round, the partition is
  fully determined and reproducible. There is no VRF, beacon, commit-reveal,
  threshold randomness or cryptographic entropy in this path.
- The `cmd/testnet-phase0/main.go:63-66` `topology.AssignAggregator` is
  aggregation-path placement, not Byzantine committee membership.
- The 10M-node script is also deterministic pseudo-random:
  `scripts/byzantine_10m_validation/main.go:137-139` derives a seed from
  `time.Now().UnixNano() % 1000`, recreates shards per round at `:167-178`, and
  assigns a fixed `maliciousPerShard` ratio at `:169`.

## Who controls randomness / can a node grind?

The only randomness controller for the old simulator is the entity that sets
`SimulatorConfig.Seed` (`internal/hbft/simulator.go:33`), which in-tree is a test
constant. No protocol participant controls it. The production election path is
different: an operator/trusted beacon supplies an epoch randomness output, and
candidate selection uses an RFC 9381 VRF proof bound to the epoch beacon hash and
a domain tag. The simulator seed remains test-only and is not used by the
production election. Byzantine identity and label are planted once
(`internal/hbft/node.go:23-27,30-35`; `simulator.go:98-100,144`) and gradients are
crafted *after* the shuffle (`simulator.go:254-269`, `adversary.go:26-27`). A
Byzantine node therefore cannot influence its own assignment — but only because
the partition is predetermined; it can predict it exactly. There is no defence
against predict-and-choose-round behaviour. This describes the old simulator
path; the production VRF election replaces the deterministic PCG shuffle with a
signed beacon and VRF sortition, and does not use `SimulatorConfig.Seed`.

Corruption is static in identity, adaptive in gradient content: the adversary is
given the round's honest gradients (`internal/hbft/adversary.go:19-25`) and
`CollusionAdversary.Craft` steers toward their centroid (`:62-76`). The Chernoff
model only needs a static Byzantine *set*, so behavioural adaptivity does not by
itself break the bound; the assignment model does.

## Why the bounds do not transfer

1. Deterministic PCG sequence vs i.i.d. draws (`simulator.go:160,175`).
2. Fixed population plus shuffle is sampling **without** replacement; the Lean
   tail is binomial with replacement (`Theorem1BFT.lean:339`).
3. The empirical sanity check uses a deliberately separate i.i.d. Bernoulli
   generator (`internal/hbft/statcheck.go:19-33,51-65`), called only from
   `test/hbft_statistical_sanity_test.go:29`. The simulator never calls it.
4. The Lean results are rational-arithmetic inequalities
   (`chernoffBoundZ`, `Theorem1BFT.lean:493`; `binomialTail_le_chernoffBoundZ`,
   `:499`; `chernoff_hierarchical_bound`, `:546-548`;
   `multikrum_guard_failure_prob`, `ProtocolSafety.lean:153-157`) — not
   measure-theoretic statements about a deployed sampler.
5. With seed and round fixed there is one deterministic partition; a committee
   exceeding `k` then occurs with "probability 1" under that assignment, while
   row 1 claims `≤ 200/10^1000` (`Theorem1BFT.lean:607-615`) and row 17
   `≤ 400/10^1000` (`ProtocolSafety.lean:167-199`). Read as runtime guarantees,
   those numbers are false.
6. The new production path uses VRF sortition, not Bernoulli sampling. VRF output
   is pseudorandom and verifiable, but the Lean Chernoff theorem is not a proof
   about this distribution; the election is an empirical approximation, not a
   machine-checked instantiation of the i.i.d. model.

## What is proved in `CommitteeSelection.lean`

- `chernoffBoundZ_mono_bias`: a positive bias in the per-node Byzantine rate can
  only increase the arithmetic Chernoff bound. Uses `z ≥ 1`, `p ≥ 0`, `eps ≥ 0`.
- `biased_union_bound`: a union bound over `T` supplied per-committee tails,
  each bounded by the bias-inflated Chernoff value. `tail` is a **named input**;
  the theorem does not derive it from any sampler.
- Three machine-checked negative controls: an unbiased estimate can understate
  the tail; the per-committee tail-bound hypothesis is load-bearing; a negative
  bias reverses the monotonicity.

The hypergeometric sampler layer and its Chernoff/union-bound instantiation are
now proved (`LeanFormalization/HypergeometricCommittee.lean`:
`hypergeometricMGF_le`, `hypergeometricTail_le_chernoff`;
`LeanFormalization/CommitteeSelection.lean`: `hypergeometric_biased_union_bound`),
with the `c=N` degeneracy recorded and the labeled hypothetical N=1000/K=100/c=5/k=3 instantiation (0.00836578 vs the bound 0.20131375), plus a larger labeled hypothetical N=50,000/K=5,000/c=5/k=3 instantiation (0.008556112071 vs i.i.d. 0.008560000000); the 10^1000 deployment-scale bounds are deliberately coarse (~10^-5454). See matrix row 48. Still not covered:
adaptive corruption, grinding, a Byzantine orchestrator, a PMF-level
adversary-vs-sampler model, a computational-indistinguishability bridge from VRF
sortition to the uniform model, and any Go↔Lean equality. The Go PRNG is not
refined by the Lean model; this document is an audit, not a bridge proof. VRF-to-Go (row 52, `structural_refinement`) is a separate refinement: preimage/domain-separation and selection under a parameterized digest, plus the conditional `goPath_correspondence`. SHA-256/VRF/Go-byte/String/UTF-8/length and adaptive/grinding/orchestrator residuals remain; runtime row 51 is empirical.

Parameterization gap: the documentation gives no distinct candidate-pool size
N (and K); the 50,000 figure is a binomial scale parameter and c=N is degenerate.
The runtime committee size 5 and the 50,000 scale scenario are different models.

## Implemented VRF committee election (2026-12-18)

The runtime path is implemented in `internal/hbft/committee_election.go` and wired
into a non-test federation path in `internal/federation/committee.go`:

- **VRF:** `github.com/tmc/vrf` implements RFC 9381
  `ECVRF-EDWARDS25519-SHA512-ELL2` (suite 0x04). The code does not implement curve
  arithmetic and does not use Ed25519/ML-DSA signatures as VRFs. `ElectionConfig`
  domain-separates each proof input as `epoch_id || beacon_hash || domain_tag`.
- **Beacon:** `EpochBeacon` carries a 32-byte SHA-256 beacon output, an Ed25519
  signature, signer ID, and optional issuance time. `StaticBeaconProvider` is a
  fail-closed, operator configured provider: it rejects missing beacons, zero
  randomness, untrusted signers, bad signatures, and epoch mismatches.
  `HTTPBeaconProvider` fetches `/epochs/{epoch}` over HTTPS (loopback HTTP is
  accepted only for local tests), requires a timestamp, enforces a max age and
  small future-skew window, and fails closed on transport, encoding, signer,
  signature, epoch, stale, or future-beacon errors. Production deployments
  should supply the same `BeaconProvider` interface from their beacon transport;
  no live drand HTTP dependency is added to tests.
- **Election:** `ElectCommittee` verifies every candidate proof, rejects duplicate
  or empty node IDs, requires at least `targetSize` valid candidates, selects the
  lowest scores with lexicographic tie-breaking, and emits sorted node IDs, beacon
  hash, committee root hash, and verified count. `CommitteeCoordinator` fetches
  and verifies the beacon; `federation.Coordinator.ElectCommittee` exposes the
  non-test runtime path.
- **Aggregation wiring:** `NewRPCHandlerWithCommittee` and
  `NewCoordinatorWithCommitteeElectionSource` attach the election to the RPC
  aggregation path. The handler elects the committee for the current epoch and
  aggregates only gradients from elected nodes; election, candidate-source, and
  quorum failures skip the round instead of falling back to an unelected set.
  The older `NewCoordinatorWithCommitteeElection` remains for explicit
  `Coordinator.ElectCommittee` calls only.
- **Tests/vectors:** `internal/hbft/committee_election_test.go` covers determinism
  across 120 epochs, 20 candidates, order independence, epoch replay, beacon/VRF
  corruption, duplicates, under-quorum, and untrusted signers;
  `internal/hbft/http_beacon_test.go` covers valid/stale/future/wrong-epoch/
  bad-signature/untrusted/malformed HTTP beacons through a real `httptest`
  transport; `internal/federation/committee_aggregation_test.go` checks that the
  RPC handler aggregates only elected nodes and skips under-quorum rounds;
  `internal/federation/committee_test.go` checks `Coordinator.ElectCommittee`
  wiring. Canonical vectors are in
  `results/hbft/committee_election_vectors.json`; `TestCanonicalVectors`
  recomputes and compares them. The fixture's selected set is
  `node-alpha, node-bravo, node-charlie, node-echo, node-golf` with root
  `a5f75f9da628c9a68628d67fa5d393ed005189612fa222502ee7f7291d77fc7e`.

This is an **empirical implementation**, not `fully_formalized`. The Go test does
not discharge a Lean axiom, and Lean does not prove the Go election. The simulator
PCG shuffle remains strictly `test-only deterministic baseline`.

## What remains unproved / not claimed

- Beacon unpredictability and unbiasedness before epoch lock are assumptions of
  the deployment, not proved by this repository.
- Sybil resistance without TPM/stake binding is not established; node identity and
  signer trust are operator/configuration assumptions.
- VRF sortition is a verifiable pseudorandom approximation of the Lean i.i.d.
  Bernoulli committee model. It is not a machine-checked instantiation, and the
  Chernoff bound is not a proof about the Go distribution.
- The PMF-level adversary-versus-sampler game, adaptive corruption, grinding, and
  a Byzantine orchestrator are not formalized; the tests are empirical negative
  controls, not a security proof.
- No general `E`-valued/Banach, general `Lp (p != 2)`, limit-in-norm, or
  limit-measurability claim is made. No concrete process/deployment claim is made.
- The old deterministic simulator assignment remains a test-only baseline and is
  not the production path.

## Security assumptions and sortition-vs-Chernoff benchmark (2026-12-18)

This audit does not by itself establish the assumptions the VRF election relies
on. See [COMMITTEE_SECURITY_ASSUMPTIONS.md](COMMITTEE_SECURITY_ASSUMPTIONS.md)
for (a) TPM/stake binding as the missing sybil-resistance assumption, (b)
adaptive-corruption, grinding, and Byzantine-orchestrator games and why the
i.i.d. Bernoulli/VRF sortition model does not cover them, (c) beacon
unpredictability/unbiasedness before epoch lock, (d) VRF sortition as a
verifiable pseudorandom approximation rather than a machine-checked
instantiation, and (e) the explicit no-concrete-deployment/no-general-E-valued/
no-arbitrary-family claims.

That section also records the deterministic test-only sortition-vs-Chernoff
tripwire (20 candidates, target 5, 2000 epochs, fixed seed, real
`ElectCommittee` path) with its observed counts and Chernoff/Hoeffding union
bounds, and labels it an empirical regression tripwire, not a proof or
deployment evidence. This appendix is additive: it does not alter the Status
line above, any matrix row, or any Status cell.

## Lean formal refinement of the pure committee-election control flow (2026-12-18)

A separate Lean module, `proofs/LeanFormalization/CommitteeElectionRefinement.lean`
(imported by `proofs/LeanFormalization.lean`, so `cd proofs && lake build
LeanFormalization` compiles it), models the **pure** committee-election control
flow. It is an abstraction, not a refinement of the Go runtime.

* **What is modelled.** (a) Deterministic lowest-score selection: candidates
  are ordered by `(score, nodeId)` (`CandidateKey.le`); `selectedIDs` takes
  the first `target` score-ordered keys, maps to node IDs and re-sorts those
  IDs lexicographically. `selectedIDs_length_eq_target` proves the cardinality
  is exactly `target` when `target ≤ valid.length` (in general it is
  `min target valid.length`); `selectedIDs_sortedPairwise` proves the selected
  ID list is nondecreasing; `selection_perm_eq` proves the result is
  independent of candidate input order; `selection_lowest` proves every chosen
  key is strictly below every key outside the chosen prefix when the valid
  keys are duplicate-free. (b) Verification control flow: `verifyBeacon`
  rejects a zero beacon epoch, wrong epoch, zero randomness, empty signer ID,
  missing signature, and invalid signature (`verifyBeacon_wrongEpoch`,
  `verifyBeacon_zeroRandomness`, `verifyBeacon_emptySigner`,
  `verifyBeacon_missingSignature`, `verifyBeacon_invalidSignature`);
  `checkCandidatesAux` / `verifyCandidates` reject empty node IDs, wrong
  candidate epochs, duplicate IDs, missing proofs and invalid proofs
  (`checkCandidatesAux_*`, `verifyCandidates_*`); `selectCommittee` rejects
  under-quorum with `underQuorum` and otherwise returns the selection
  (`selectCommittee_underQuorum`, `selectCommittee_ok`); `runElection`
  composes the three stages (`runElection_wrongBeaconEpoch`,
  `runElection_underQuorum`, `runElection_ok`). (c) Root dependence:
  `committeeRootHash` is a function of `(epoch, beaconHash, selected)`;
  `rootFields_inj` / `committeeRootHash_injOnInputs` prove the domain-tagged
  encoding is injective, and `root_ne_of_epoch_ne`,
  `root_ne_of_beacon_ne`, `root_ne_of_selected_ne` prove that changing any
  one input changes the root.
* **Abstractions used.** Scores, beacon randomness, signatures, hashes and
  signer IDs are `Nat` / `String` / `Option String` / `Bool` / `List UInt8`
  placeholders. `Candidate.proof` and `Beacon.signature` model presence only;
  `proofValid` / `signatureValid` are abstract verifier results. No VRF,
  Ed25519, SHA-256, or compression function is implemented or assumed.
* **Explicitly NOT proved / NOT claimed.** No VRF or beacon cryptography, no
  unforgeability/unpredictability/bias resistance, no Go↔Lean equality, and no
  claim that the Go runtime in `internal/hbft/committee_election.go` is
  refined by this module. That Go file remains an acknowledged open refinement
  gap in `scripts/ci/check_refinement_coverage.py`
  (`ACKNOWLEDGED_OPEN_GAPS`) and matrix row 51 remains
  `empirically_verified_integration`; this PR deliberately does **not** map it
  to the Lean module, because doing so would assert a Go↔Lean correspondence
  that does not exist. No `Status` cell, manifest entry, or claim-transition
  entry was changed; row 51 is not promoted.
* **Root representation.** The root is its domain-tagged canonical preimage
  (`RootField`), not a SHA-256 digest. The theorems prove dependence at the
  preimage level; SHA-256 compression and collision resistance are out of
  scope.
* **Verification.** `cd proofs && lake build LeanFormalization` succeeds;
  `#print axioms` on the key declarations returns only
  `[propext, Classical.choice, Quot.sound]`; the file contains no `sorry`,
  `admit`, `axiom`, or `native_decide`. The CI gates
  `check_no_unsafe_placeholders.py`, `check_refinement_coverage.py
  --fail-on-unmapped`, `check_claim_counts.py`, `check_status_trust.py`,
  `check_markdown_links.py` and the claim-transition checker are run in the
  PR; none is modified to accommodate this change (the coverage script needs
  no mapping because the new file is not an internal Go implementation file
  and the Go election file is deliberately left as an open gap).
