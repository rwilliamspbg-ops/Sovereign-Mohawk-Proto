# Claim Boundary: Measured Hierarchical Multi-Krum / BFT (MCP)

**Status:** measured-claim boundary for the MCP research package. This document
narrows what may be said about hierarchical Multi-Krum/BFT composition; it does
not promote any matrix row and does not amend `docs/CLAIM_BOUNDARY_V1.md`
(frozen; subagents may propose pointers, not edits).
**Date:** 2026-12-20. **Base:** `main` @ `e09320b48` (includes merged #663 docs and #664 runtime).
**PRs:** #663 (measured-claim docs), #664 (committee-bounded runtime), and this documentation integration PR.
**Companion:** `docs/research/mcp_measured_claim_brief.md` (one-page research
brief with ranked options); `docs/COMMITTEE_SELECTION_AUDIT.md` and
`docs/COMMITTEE_SECURITY_ASSUMPTIONS.md` (election/assumption records);
`docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md` (the disproof and its repair).

---

## 1. One-sentence position

Deterministic hierarchical Multi-Krum composition is **false** (a machine-checked
counterexample), so the defensible measured claim is conditional and local:
under an explicit committee-sampling model (i.i.d. Bernoulli, with the
hypergeometric without-replacement layer formalized separately but without a
Chernoff bound), the runtime's own Multi-Krum guard/precondition fails with
negligible probability at the published scale, selection safety holds only under
a stated clustering/separation assumption, and the production election is a
fail-closed RFC 9381 VRF sortition that is empirically tested but is not a
machine-checked instantiation of the Lean model.

## 2. Claim / limit / evidence table

| Row | Claim (as measured) | Limit / what is not claimed | Evidence |
| :-- | :-- | :-- | :-- |
| 1 | Single-tier 5/9 guard arithmetic and the deterministic hierarchical-composition **disproof** are machine-checked; the Chernoff tail bound is proved under an idealized i.i.d. Bernoulli committee model. | Not a global Byzantine-fraction bound, not a runtime guarantee, not a deployment-scale measurement. The credited-weight rule is the disproof mechanism. The Go↔Lean correspondence is empirical. The 200x50,000 figures are Lean parameters, not deployments. | `proofs/LeanFormalization/Theorem1BFT.lean`; row 1 Status/Notes; `docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md`; `proofs/bft_resilience.md` |
| 17 | The count-based `HTree.fractionSafe` predicate composes deterministically over nonempty children; the counterexample tree is `safe` but not `fractionSafe`. The runtime's `n > 2f+2` precondition failure probability is bounded under an idealized i.i.d. Bernoulli assignment (`≤ 400/10^1000` at 200 committees x 50,000 nodes, 10% Byzantine). | The runtime does not compute `fractionSafe` and does not know which nodes are Byzantine; the bound is not connected to a runtime randomness source; the production accounting is credited-weight, not count-based. Selection safety is row 19, not this row. | `proofs/LeanFormalization/ProtocolSafety.lean`; row 17 Status/Notes |
| 19 | Under an explicit clustering/separation model (Byzantines `Far` outside the honest cluster, separation `D`), every honest candidate's Krum score is strictly below every separated Byzantine candidate's, so any minimizer is honest. | Model-conditional only; not unconditional. A strong adversary can place gradients inside the honest cluster. Float↔Real score/minimizer-pair transfer and convergence unbiasedness remain open. The runtime election supplies assignment only as an empirical VRF approximation (rows 48/51). | `proofs/LeanFormalization/KrumSelection.lean`, `Refinement/MultiKrum.lean`; row 19 Status/Notes |
| 48 | Arithmetic bias-monotonicity of the Chernoff bound and a union bound over supplied per-committee tails, with machine-checked negative controls; the hypergeometric without-replacement sampler layer is formalized (mass sums to 1, tail is a probability and antitone), and the i.i.d. substitution is shown optimistic at the point mass `P(X=3)` (`5/21` vs `144/625`; the direction is not uniform for tails: i.i.d. understates at k=1,2 and overstates at k=3,4,5 for this triple). | The hypergeometric MGF dominance `hypergeometricMGF_le`, the general Chernoff bound `hypergeometricTail_le_chernoff`, and the union-bound instantiation `hypergeometric_biased_union_bound` are proved in Lean (2026-12-23); the non-degenerate control triple N=10>K=4>c=3>k=1 gives 11/42 vs 992/3125, with the k=2 flip 31/42 vs 2072/3125; the labeled hypothetical N=1000/K=100/c=5/k=3 instantiation gives 0.00836578 vs the bound 0.20131375 (200-way union vacuous); a larger labeled hypothetical N=50,000/K=5,000/c=5/k=3 gives 0.008556112071 vs i.i.d. 0.008560000000; the 10^1000 deployment-scale bounds are deliberately coarse (~10^-5454); the T=4 union bound is non-vacuous and T=5 is vacuous (max non-vacuous T = 4); a fixed post-hoc Byzantine set has failure probability exactly 1, so all tail/Chernoff/union-bound claims are void for post-hoc adaptive choice and only fixed pre-draw Byzantine sets are claimed. No adaptive corruption during the draw, grinding, Byzantine orchestrator, or PMF-level adversary-vs-sampler game. Parameterization gap: no distinct documented candidate-pool size N (the 50,000 figure is a binomial scale parameter; c=N is degenerate), so no production instantiation is claimed; the runtime assignment is a VRF approximation, not a Lean instantiation of this model. | `proofs/LeanFormalization/CommitteeSelection.lean`, `HypergeometricCommittee.lean`, `CommitteeSamplingModel.lean`; `proofs/Refinement/CommitteeAdaptiveCorruption.lean`; row 48 Status/Notes |
| 51 | RFC 9381 ECVRF sortition with signed epoch beacons, fail-closed beacon/candidate validation, deterministic lowest-score selection with lexicographic tie-breaking, and aggregation that skips under-quorum rounds instead of falling back to an unelected set. Empirically covered by election/aggregation tests and pinned canonical vectors. | No Lean theorem, no VRF↔Go refinement, no machine-checked cross-language equality. Beacon unpredictability/unbiasedness and sybil resistance without TPM/stake binding are deployment assumptions. Adaptive corruption, grinding, and a Byzantine orchestrator are not formalized. The simulator PCG shuffle is test-only. #664's committee-bounded aggregation is runtime evidence, not a Lean theorem: it adds identity binding (one Ed25519 key per NodeID, signed v2 wire, equivocation/duplicate exclusion), quorum `max(committee size, tier quorum)`, and a skip when the local Multi-Krum guard is unsatisfiable (`n <= 2f+2`, reason `aggregation_rejected`). That binding is transport-level only — not entity/device binding, not TPM/stake, not enrollment control — and it does not strengthen selection safety or close any residual. | `internal/hbft/committee_election.go`, `internal/federation/committee.go`, `internal/hbft/committee_election_test.go`, `internal/federation/committee_aggregation_test.go`, `results/hbft/committee_election_vectors.json`; row 51 Status/Notes |
| (tripwire) | Sortition frequency matches the i.i.d. expectation at 20 candidates / target 5 / 2000 epochs / seed `407715774446`: counts 476..521, max deviation 24 (1.2%), Chernoff union `0.00316`, Hoeffding union `0.00182`, false-failure target `< 0.01`; 250-epoch determinism digest `447790c58b18c6b9117726f9ad86d539a2542f25836614cba8f4f3172f40cc98`. | Not a Byzantine-committee failure probability; an empirical regression tripwire, not a proof or deployment evidence. Test-only. | `internal/hbft/sortition_chernoff_benchmark_test.go` (`TestSortitionVsChernoffTripwire`) |

**Reading rule for this table:** "Proved" means proved in Lean 4 about the row's
stated model and hypotheses; it does not mean proved about the Go binary and
does not mean independent of the model. "Empirically verified" means runtime
tests exercise the path; it is not a machine-checked proof and is not a
deployment assessment. The composite measured claim is the conjunction of the
row-local claims **with their limits**, not a stronger global statement.

## 3. Explicit non-claims

This repository and this package do **not** claim:

1. A deterministic 5/9, 80%, 2/3, or any fixed global Byzantine-fraction bound
   for hierarchical Multi-Krum; the deterministic composition claim is false.
2. A global high-probability Byzantine-fraction bound derived from local
   committee guards or from the runtime's `n > 2f+2` precondition.
3. That the VRF election instantiates the Lean i.i.d. Bernoulli or
   hypergeometric model; that there is a VRF↔Go refinement; or that there is a
   machine-checked Go↔Lean equality.
4. Unconditional Multi-Krum selection safety, or safety against an adversary
   that places gradients inside the honest cluster (no clustering/separation).
5. Adaptive corruption, grinding, a Byzantine orchestrator, or a PMF-level
   adversary-versus-sampler game.
6. Sybil resistance without TPM/stake/identity binding, or beacon
   unpredictability/unbiasedness before epoch lock.
7. Any concrete process, deployment, mainnet, production-hardening, or
   availability claim; any liveness guarantee from the probabilistic bound.
8. That the simulator PCG shuffle, any test-only assignment, or the 10M-node
   parameter is the production election path or a deployment.
9. That `fractionSafe` is computed by the runtime, or that the runtime's
   credited-weight accounting inherits the count-based predicate's composition.
10. That #664's `NodeKeyRegistry` provides entity/device binding, TPM or stake
    attestation, stake/lock economics, or control over enrollment into the
    candidate pool; it is transport-level identity binding (one Ed25519 key per
    NodeID, signed v2 wire, equivocation/duplicate exclusion) and makes one
    NodeID unable to contribute more than one authenticated gradient per round.
    Candidate-pool Sybil resistance remains the section 2 assumption.

## 4. Residuals (explicit open items)

1. **Adaptive corruption** — the sampling models assume a static Byzantine set
   (and the simulator plants labels once); adaptive gradient-content corruption
   is not covered by the Chernoff/hypergeometric statements.
2. **Grinding** — no proof that a Byzantine party cannot influence or retime the
   epoch/beacon to bias sortition; the VRF election binds proofs to the epoch
   beacon hash but does not formalize the adversary game.
3. **Byzantine orchestrator** — no formalization of an orchestrator that can
   choose candidate sets, epochs, or beacon authority; fail-closed validation
   is not an orchestrator-trust proof.
4. **Beacon hardness** — beacon unpredictability/unbiasedness before epoch lock
   is a deployment assumption, not a Lean theorem; the Lean model does not
   formalize beacon cryptography or a randomness beacon.
5. **Full selection safety without clustering** — row 19 requires a
   clustering/separation model; no theorem covers arbitrary Byzantine placement
   or gradients inside the honest cluster.
6. **Sybil resistance without identity binding** — no TPM/stake/attestation
   binding is checked by the election path; `CandidateProof` carries only
   `NodeID`, `EpochID`, `VRFPubKey`, and `Proof`.
7. **VRF↔Go refinement gap** — no Lean module refines the Go election; row 51
   remains `empirically_verified_integration`, and `check_refinement_coverage.py`
   records the Go election file as an acknowledged open gap. #664 adds
   `internal/federation/committee_identity.go`, `rpc_handler.go`, `wire.go`, and
   the fail-closed tests, but no Lean module and no refinement entry covers
   them, so the gap widens in file count without changing its status.
8. Also open: the parameterization gap for the hypergeometric model — no
   distinct documented candidate-pool size `N` (and hence `K`), while the
   `50,000` figure is a binomial scale parameter and `c = N` would be
   degenerate; the runtime committee size `5` and the `50,000` scale scenario
   are different models, and VRF sortition's `N` is the candidate pool, not
   necessarily `50,000`. The only instantiation is the labeled hypothetical
   one in `proofs/LeanFormalization/CommitteeSamplingModel.lean`. Also open:
   a connection from the runtime's credited-weight accounting to
   `HTree.fractionSafe` (#664 leaves the aggregation accounting unchanged, so
   the gap is not closed by the runtime work); and any cross-language or
   deployment-scale measurement of the election (the tripwire is frequency-only
   and test-only).

## 5. Change record and status discipline

Matrix rows 1, 17, 19, 48, and 51 carry measured-claim scope updates in this
package; every Status-cell text change is recorded in
`proofs/CLAIM_TRANSITIONS.md` with a dated entry and a numeric PR link, and
`proofs/status_manifest.json` / `proofs/theorem_claims.json` are reconciled by
`scripts/ci/check_theorem_claims.py`. The leading taxonomy id of each row is
unchanged except where a narrower scope is recorded; no row is promoted to a
stronger tier on the strength of this document. #664 adds no Lean claim and no
Status tier: it records runtime evidence (identity binding, quorum, skip
semantics, evidence/stats) for rows 1/17/19/48/51 without changing any leading
id, so each affected row carries a dated 2026-12-20 entry naming #664 and the
leading id is unchanged. The generated
`docs/FORMAL_CLAIM_BOUNDARY.md` is regenerated from the matrix and must not be
hand-edited.

## 6. Relation to other boundary documents

- `docs/CLAIM_BOUNDARY_V1.md` is frozen and governs the overall claim surface;
  this document addresses the MCP hierarchical/BFT claim specifically and must
  not be read as amending v1.
- `docs/FORMAL_CLAIM_BOUNDARY.md` is generated from the matrix; this document
  adds the measured-claim narrative and residuals that the generator's
  keyword classification does not carry.
- `docs/COMMITTEE_SELECTION_AUDIT.md` and
  `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md` (including section 11, added by #664)
  record the election implementation and its trust assumptions;
  `docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md` records the disproof and the
  corrected predicate. #664's `internal/federation/committee_identity.go`,
  `rpc_handler.go`, and `wire.go` are runtime-only with no Lean model and no
  refinement entry.