# External Note: Measured Hierarchical Multi-Krum / BFT Claim (MCP)

**Status:** short external note for reviewers, partner teams, and downstream
users of the Sovereign-Mohawk documentation. Not an audit, certification, or
deployment endorsement.
**Date:** 2026-12-20. **Base:** `main` @ `c577b0d6f`.
**PR:** #663.

---

## What we can say

Deterministic hierarchical Multi-Krum composition is **false**. We have a
machine-checked counterexample: a two-tier tree where every local
honest-majority guard passes, yet 3 of 5 leaves (60%) are Byzantine. The
mechanism is that the accounting rule credits a gate-passing child with its
full leaf weight regardless of its internal Byzantine count. This is a
structural result, not a tuning issue.

What we can measure conditionally: under an explicit committee-sampling model,
the runtime's own Multi-Krum guard/precondition fails with negligible
probability at the published scale (200 committees x 50,000 nodes, 10%
Byzantine): a Chernoff bound of at most `200/10^1000` for the majority-breaking
committee count and `400/10^1000` for the runtime's `n > 2f+2` precondition.
These are rational-arithmetic statements about a model, not measurements of a
deployment. A corrected count-based predicate (`2*byzantineLeaves <
totalLeaves`) composes deterministically in Lean, but the production accounting
is the credited-weight rule, and the runtime does not know which nodes are
Byzantine.

Selection safety is proved only under an explicit clustering/separation model;
without that assumption a strong adversary can place gradients inside the
honest cluster. The production election is a fail-closed RFC 9381 VRF sortition
with signed epoch beacons, covered by election, aggregation, and canonical-vector
tests. It is empirically tested, not machine-checked against the Lean model;
there is no VRF↔Go refinement and no claim of one.

## What we do not claim

- No deterministic 5/9, 80%, 2/3, or other fixed global Byzantine-fraction
  guarantee, and no global high-probability Byzantine-fraction bound.
- No deployment, production-hardening, availability, or mainnet claim.
- No instantiation of the Lean i.i.d./hypergeometric model by the VRF runtime,
  and no adaptive-corruption, grinding, Byzantine-orchestrator, or
  beacon-hardness proof.
- No sybil resistance without TPM/stake/identity binding; beacon
  unpredictability/unbiasedness before epoch lock remains a deployment
  assumption.

## How to check it

- Matrix and statuses: `proofs/FORMAL_TRACEABILITY_MATRIX.md` (rows 1, 17, 19,
  48, 51), `proofs/status_manifest.json`, and the generated
  `docs/FORMAL_CLAIM_BOUNDARY.md`.
- Transition record: `proofs/CLAIM_TRANSITIONS.md` (dated entries with numeric
  PR links).
- Lean: `proofs/LeanFormalization/Theorem1BFT.lean`,
  `ProtocolSafety.lean`, `CommitteeSelection.lean`,
  `HypergeometricCommittee.lean`, `KrumSelection.lean`.
- Go election: `internal/hbft/committee_election.go`,
  `internal/federation/committee.go`, and the tests/vectors cited in row 51.
- Claim-boundary docs: `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` and
  `docs/research/mcp_measured_claim_brief.md`; test report:
  `docs/research/mcp_measured_claim_test_report.md`.

If a summary you receive drops the words "deterministic", "under the stated
sampling model", or "empirically tested", it is stronger than this note and
should be corrected.