# Committee selection audit — i.i.d. repair has no runtime instantiation

Status: **negative result; runtime election blocked (2026-12-18)**. The probabilistic Byzantine repair in rows 1 and 17 of
`proofs/FORMAL_TRACEABILITY_MATRIX.md` is a theorem about an *idealized* i.i.d.
Bernoulli committee model. No production path in this repository assigns nodes to
Byzantine committees, and the only in-tree committee assignment is a deterministic,
seeded simulator shuffle used by tests. The requested replacement election is not
implemented: there is no production HBFT path, epoch beacon, or VRF/sortition proof
to replace the simulator baseline. Reading the tail bounds as deployment guarantees
is therefore an overclaim; the affected rows are demoted and the runtime gap is
blocked rather than faked.

## What the code does today

- Production gradient filtering is `cmd/orchestrator/gradient_filter.go:14-20`
  (`internal.MultiKrumAggregate`), with decision logs at `:87-94`. It selects
  gradients from a flat batch; it does not form committees.
- `internal/multikrum.go` contains no assignment logic (no `rand`, `Shuffle`,
  `seed`, `committee` or `assign` matches). `internal/federation/*` likewise has
  no Byzantine committee assignment.
- `internal/hbft` is imported only by `test/hbft_statistical_sanity_test.go:9`
  and `test/hbft_trace_test.go:11`. No `cmd/` or non-test `internal/` package
  imports it. The committee machinery is test-only.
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

The only randomness controller is the entity that sets `SimulatorConfig.Seed`
(`internal/hbft/simulator.go:33`), which in-tree is a test constant. No protocol
participant controls it. Byzantine identity and label are planted once
(`internal/hbft/node.go:23-27,30-35`; `simulator.go:98-100,144`) and gradients are
crafted *after* the shuffle (`simulator.go:254-269`, `adversary.go:26-27`). A
Byzantine node therefore cannot influence its own assignment — but only because
the partition is predetermined; it can predict it exactly. There is no defence
against predict-and-choose-round behaviour.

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

## What is proved in `CommitteeSelection.lean`

- `chernoffBoundZ_mono_bias`: a positive bias in the per-node Byzantine rate can
  only increase the arithmetic Chernoff bound. Uses `z ≥ 1`, `p ≥ 0`, `eps ≥ 0`.
- `biased_union_bound`: a union bound over `T` supplied per-committee tails,
  each bounded by the bias-inflated Chernoff value. `tail` is a **named input**;
  the theorem does not derive it from any sampler.
- Three machine-checked negative controls: an unbiased estimate can understate
  the tail; the per-committee tail-bound hypothesis is load-bearing; a negative
  bias reverses the monotonicity.

Not covered: hypergeometric tails (no packaged hypergeometric distribution at
this Mathlib pin), adaptive corruption, grinding, a Byzantine orchestrator, a
PMF-level adversary-vs-sampler model, and any Go↔Lean equality. The Go PRNG is
not refined by the Lean model; `docs/COMMITTEE_SELECTION_AUDIT.md` is an audit,
not a bridge proof.

TODO(citation): an external reference for hypergeometric-versus-binomial tail
comparison would strengthen the unproved model step; none is claimed here.

## Runtime committee election blocker (2026-12-18)

The requested replacement election is **not implemented**; this is a blocker, not a
partial fallback. The repository has no production committee-election path and
no beacon/VRF/sortition primitive:

1. **No production HBFT runtime entry point.** `internal/hbft` is imported only by
   `test/hbft_statistical_sanity_test.go` and `test/hbft_trace_test.go`; no `cmd/`
   or non-test `internal/` package imports it. There is no coordinator or
   hierarchical-aggregation path to wire the election into without adding new
   production architecture.
2. **No epoch randomness beacon source.** There is no drand/HTTP randomness
   service, commit-reveal beacon, or in-tree public beacon with a verifiable
   epoch digest. The only randomness is the seeded PCG shuffle in
   `internal/hbft/simulator.go`, which is test-only by construction.
3. **No VRF or signed sortition proof.** Ed25519 is used for ordinary signatures
   in batch/token paths and ML-DSA material is handled in `internal/token`, but
   neither is a VRF or a signed beacon-derived sortition proof. Using an Ed25519
   signature as a VRF/sortition output would be unvetted custom cryptography.
   `github.com/cloudflare/circl` is a dependency for ML-DSA material, but no VRF
   or sortition-proof scheme is wired.
4. **No election interface, test vectors, or runtime adapter.** Therefore no
   canonical JSON/CSV vectors can be generated from a real election, and no
   `empirically_verified` matrix row is warranted.

The simulator's PCG shuffle remains strictly `test-only deterministic baseline`.
Any implementation that supplied a beacon through a test-only mock or used an
unvetted signature-as-VRF construction would violate the fail-closed/crypto
requirement, so none was added. The exact blocker is the missing production
beacon/VRF/sortition design and the absent production HBFT runtime path.
