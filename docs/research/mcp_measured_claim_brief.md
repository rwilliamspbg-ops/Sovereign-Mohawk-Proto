# Measured Claim Brief: Hierarchical Multi-Krum / BFT (MCP)

**Status:** research brief for the measured claim package; not a proof, not a
deployment assessment, and not a Status change by itself (matrix/manifest
changes are recorded separately). **Date:** 2026-12-20. **Base:** `main` @
`e09320b48`. **PRs:** #663 (measured-claim docs package), #664 (committee-bounded runtime aggregation), and this documentation integration PR.

## One-sentence position

The deterministic claim that hierarchical Multi-Krum composition preserves a
global Byzantine-fraction bound is **false** (machine-checked counterexample);
the measured claim is conditional and local: under an explicit committee-sampling
model (i.i.d. Bernoulli, with the hypergeometric without-replacement sampler
formalized separately but without a Chernoff bound), the runtime's own Multi-Krum
guard/precondition fails with negligible probability at the published scale,
selection safety holds only under a stated clustering/separation assumption, and
the production election is a fail-closed RFC 9381 VRF sortition that is
empirically tested but is **not** a machine-checked instantiation of the Lean model.

## What is measured (and the limit of each)

- **Deterministic composition is false** (row 1): a two-child tree where every
  local honest-majority guard passes has 3 of 5 leaves (60%) Byzantine; the
  credited-weight rule is the mechanism, and the failure is structural.
- **A count-based predicate composes** (row 17): `2*byzantineLeaves < totalLeaves`
  is proved to compose over nonempty children, and the counterexample tree is
  `safe` but not `fractionSafe`. The runtime does not compute it and does not know
  which nodes are Byzantine.
- **Probabilistic bounds are local model results** (rows 1/17): at 200 committees
  x 50,000 nodes and 10% Byzantine, the Chernoff union bound is `≤ 200/10^1000`
  for the majority-breaking committee count and `≤ 400/10^1000` on the runtime's
  own `n > 2f+2` precondition. These are i.i.d. Bernoulli statements, not
  deployment measurements and not a global Byzantine-fraction bound. Row 48
  formalizes the hypergeometric sampler (mass sums to 1, tail is a probability,
  antitone; i.i.d. substitution is optimistic at `N=10,K=4,c=5,k=3`: `5/21` vs
  `144/625`) but proves **no** Chernoff/Hoeffding bound on that tail.
- **Selection safety is model-conditional** (row 19): under an explicit
  clustering/separation model, every honest candidate's Krum score is strictly
  below every separated Byzantine candidate's. Without the assumption a strong
  adversary can place gradients inside the honest cluster.
- **The election is empirical** (row 51): RFC 9381 ECVRF sortition with signed
  beacons, fail-closed validation, deterministic lowest-score selection, and
  aggregation that skips under-quorum rounds instead of falling back. It is
  covered by tests and pinned vectors, but there is no Lean theorem, no VRF↔Go
  refinement, and no machine-checked Go↔Lean equality. The simulator PCG shuffle
  remains test-only.
- **#664 completes the composition path on that same empirical surface** (runtime, merged 2026-12-20; no Lean change): a committee-bounded tier elects, verifies, and aggregates only elected NodeIDs with one authenticated gradient each. `internal/federation/committee_identity.go` supplies `NodeKeyRegistry` (one pinned Ed25519 key per NodeID, key-sharing rejection) and the signed v2 wire over `epoch round || NodeID || gradient ID || dimension || exact vector bits`, with equivocation excluding the NodeID and identical retransmissions deduplicated; `internal/federation/rpc_handler.go` keeps the configured Multi-Krum `f` only when `n > 2f+2` and otherwise skips with `aggregation_rejected` (never a mean or weaker guard), uses quorum `max(committee size, tier quorum)`, and emits structured `CommitteeEvidence` plus `Stats()` skip counts. This is runtime behavior covered by 20 committee-path tests and the canonical vectors, not a Lean theorem, not a VRF↔Go refinement, and not evidence for adaptive corruption, grinding, a Byzantine orchestrator, or sybil resistance.
- **Sortition frequency tripwire** (test-only): 20 candidates, target 5, 2000
  epochs, seed `407715774446` gives counts 476..521 (max deviation 24, 1.2%)
  against expected 500, Chernoff union `0.00316`, Hoeffding union `0.00182`,
  false-failure target `< 0.01`, determinism digest
  `447790c58b18c6b9117726f9ad86d539a2542f25836614cba8f4f3172f40cc98`. This
  measures selection frequency, not Byzantine-committee failure.

## Ranked options for stating the claim

1. **Recommended (full measured claim).** "Deterministic hierarchical composition
   is false; probabilistic composition holds only under an explicit sampling
   model and only for local guard/precondition events; selection safety is
   model-conditional; the VRF election is a fail-closed empirical
   implementation, not a Lean instantiation." Uses rows 1/17/19/48/51 and the
   tripwire. Risk: the model conditions must stay attached; summaries tend to
   drop them.
2. **Acceptable for deployment-adjacent readers (narrower).** "Under i.i.d.
   Bernoulli committee sampling, the local Multi-Krum guard/precondition fails
   with negligible probability at the stated scale; the production election is a
   fail-closed VRF approximation." Defensible for row 17, but it understates row
   48's formal without-replacement layer and must not imply a hypergeometric
   Chernoff bound (there is none).
3. **Formal-only audience (strongest non-deployment statement).** "Deterministic
   hierarchical composition is false; the corrected count-based predicate
   composes; the probabilistic bound is model-level; selection safety is proved
   only under clustering/separation." Omits the VRF election. Best for a
   formal-methods audience, but it discards runtime evidence.

Do not say "hierarchical composition is proven" without "deterministic" (false)
or "under the stated sampling model" (unsupported as a deployment guarantee).
Do not describe row 51 as `fully_formalized` or as a Lean refinement.

## Explicit non-claims

No deterministic 5/9, 80%, 2/3, or fixed global Byzantine-fraction bound; no
global high-probability Byzantine-fraction bound; no VRF↔Go refinement or
machine-checked Go↔Lean equality; no selection safety without
clustering/separation; no adaptive-corruption, grinding, Byzantine-orchestrator,
or beacon-hardness proof; no sybil resistance without TPM/stake/identity
binding; no concrete deployment, mainnet, or production-hardening claim; and no
claim that the simulator shuffle or any test-only assignment is the production
election path. #664's `NodeKeyRegistry` is transport-level identity binding only:
it pins one Ed25519 key per NodeID and rejects a key shared by two NodeIDs, but
it is not entity/device binding, not stake or lock economics, not TPM
attestation, and not control over enrollment into the candidate pool. It makes
one NodeID unable to contribute more than one authenticated gradient per round
and unable to sign under a key it does not hold; it does not make the candidate
pool Sybil-resistant.

## Residuals

Adaptive corruption; grinding; Byzantine orchestrator; beacon hardness; full
selection safety without clustering; sybil resistance without identity binding;
and the VRF↔Go refinement gap. Also open: a Chernoff/Hoeffding bound on the
hypergeometric tail, and any connection from the runtime's credited-weight
accounting to `HTree.fractionSafe` (the runtime's credited-weight accounting has no
connection to it; #664 leaves that accounting unchanged). Full list:
`docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md`.

## Reading rule and evidence

"Proved" means proved in Lean 4 about the row's stated model and hypotheses, not
about the Go binary and not independent of the model; "empirically verified"
means runtime tests exercise the path, not a machine-checked proof. Authoritative
surfaces: `proofs/FORMAL_TRACEABILITY_MATRIX.md` (rows 1/17/19/48/51),
`proofs/status_manifest.json`, `proofs/CLAIM_TRANSITIONS.md` (dated entries with
PR #663 and #664), and the generated `docs/FORMAL_CLAIM_BOUNDARY.md`. Supporting:
`proofs/LeanFormalization/{Theorem1BFT,ProtocolSafety,CommitteeSelection,HypergeometricCommittee,KrumSelection}.lean`,
`internal/hbft/committee_election.go`, `internal/federation/committee.go`,
`internal/hbft/committee_election_test.go`,
`internal/federation/committee_aggregation_test.go`,
`internal/hbft/sortition_chernoff_benchmark_test.go`,
`results/hbft/committee_election_vectors.json`,
`docs/COMMITTEE_SELECTION_AUDIT.md`, `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md`,
`docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md`, and the test report
`docs/research/mcp_measured_claim_test_report.md`;
`internal/federation/committee_identity.go`, `internal/federation/rpc_handler.go`,
`internal/federation/wire.go`, `internal/federation/committee_failclosed_test.go`,
and `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md` (section 11). `docs/CLAIM_BOUNDARY_V1.md`
is frozen and is not amended by this brief.