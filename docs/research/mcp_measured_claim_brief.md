# Measured Claim Brief: Hierarchical Multi-Krum / BFT (MCP)

**Status:** research brief for the measured claim package. Not a proof, not a
deployment assessment, and not a Status change by itself; the matrix, manifest
and transition entries are updated separately in this branch.
**Date:** 2026-12-20. **Base:** `main` @ `c577b0d6f` (after `git fetch origin main`).
**PR:** #663.
**Claim-surface impact:** adds a research summary and a boundary document; it
does not promote or demote any row on its own. Matrix edits are recorded in
`proofs/CLAIM_TRANSITIONS.md` with a numeric PR link.

---

## 1. The one-sentence position

The deterministic claim that hierarchical Multi-Krum composition preserves a
global Byzantine-fraction bound is **false** (machine-checked counterexample);
the measured claim is narrower and conditional: under an explicit
committee-sampling model (i.i.d. Bernoulli, or the formalized hypergeometric
without-replacement sampler), the probability that a committee violates the
runtime's own Multi-Krum guard/precondition is astronomically small at the
published scale, local Multi-Krum selection safety holds only under a stated
clustering/separation assumption, and the production election is a fail-closed
RFC 9381 VRF sortition that is empirically tested but is **not** a
machine-checked instantiation of the Lean model.

## 2. What was measured, and what each result actually covers

| # | Result | What it establishes | What it does not establish |
| :-- | :-- | :-- | :-- |
| 1 | `hierarchical_composition_counterexample` (matrix row 1) | A concrete 2-child tree where every local honest-majority guard passes, yet 3 of 5 leaves (60%) are Byzantine. The credited-weight rule is the mechanism, and the failure is structural, not a threshold-tuning problem. | Any global bound; any claim about the Go runtime's accounting (the Go↔Lean correspondence is empirical). |
| 2 | `HTree.fractionSafe` / `fractionSafe_node_of_forall` / `hierarchical_counterexample_safeButFractionUnsafe` (row 17) | A count-based predicate (`2*byzantineLeaves < totalLeaves`) composes over nonempty children. The counterexample tree is `safe` but not `fractionSafe` at the root and at child `B`. | That the runtime computes `fractionSafe`; the runtime does not know which nodes are Byzantine, and the production accounting is the credited-weight rule. |
| 3 | `chernoff_hierarchical_bound` / `chernoff_hierarchical_bound_deployment_scale` (row 1) and `multikrum_guard_failure_prob` / `multikrum_guard_failure_deployment_scale` (row 17) | A Chernoff tail bound under an **idealized i.i.d. Bernoulli** per-node model, and a union bound over supplied per-committee tails. At 200 committees x 50,000 nodes with a 10% Byzantine rate: row 1 `≤ 200/10^1000` at the 25,000 majority-breaking threshold; row 17 `≤ 400/10^1000` on the runtime's own `n > 2f+2` precondition. | A deployment guarantee, a runtime randomness source, or a global Byzantine-fraction bound. The numbers are rational-arithmetic statements about a model, not measurements. |
| 4 | `hypergeometricProb` / `sum_hypergeometricProb` / `hypergeometricTail_*` / `hypergeometric_iid_understates` (row 48) | The without-replacement committee model is formalized: mass sums to 1, the tail is a probability and is antitone, and the i.i.d. substitution is shown optimistic at `N=10, K=4, c=5, k=3` (`5/21` vs `144/625`). | A Chernoff/Hoeffding **bound** on the hypergeometric tail (the row still consumes a supplied tail), adaptive corruption, grinding, a Byzantine orchestrator, or a PMF-level adversary-vs-sampler game. |
| 5 | `chernoffBoundZ_mono_bias` / `biased_union_bound` + three negative controls (row 48) | Arithmetic bias monotonicity and a union bound over supplied tails, with machine-checked controls showing an unbiased estimate can understate the tail and that dropping the tail hypothesis breaks the conclusion. | Any sampler. `tail` is a named input; the theorem does not derive it. |
| 6 | `krum_selection_safe` and the score/minimizer lemmas (row 19) | Under an explicit clustering/separation model (Byzantines `Far` outside the honest cluster, separation `D`), every honest candidate's Krum score is strictly below every separated Byzantine candidate's, so any minimizer is honest. | Unconditional selection safety. A strong adversary can place gradients inside the honest cluster; the model is an assumption, not something the protocol enforces. |
| 7 | `internal/hbft/committee_election.go`, `internal/federation/committee.go`, canonical vectors (row 51) | RFC 9381 ECVRF sortition with signed epoch beacons, fail-closed beacon/candidate validation, deterministic lowest-score selection with lexicographic ties, and aggregation that skips under-quorum rounds instead of falling back to an unelected set. Empirically covered by 120-epoch determinism/distribution, order independence, replay, corruption, duplicates, under-quorum, untrusted-signer, HTTP-beacon, and aggregation tests plus `results/hbft/committee_election_vectors.json`. | Any Lean theorem, any machine-checked Go↔Lean equality, a VRF↔Go refinement, beacon unpredictability/unbiasedness, sybil resistance without TPM/stake binding, or adaptive-corruption/grinding/Byzantine-orchestrator resistance. The simulator PCG shuffle remains test-only. |
| 8 | Sortition-vs-Chernoff tripwire (`TestSortitionVsChernoffTripwire`, test-only) | At 20 candidates, target 5, 2000 epochs, seed `407715774446`, per-candidate counts range 476..521 (max deviation 24, 1.2%) against an expected 500; the observed distribution is consistent with the i.i.d. model at the stated tolerances (two-sided Chernoff union `0.00316`, Hoeffding union `0.00182`, false-failure target `< 0.01`), and the 250-epoch prefix determinism digest is `447790c58b18c6b9117726f9ad86d539a2542f25836614cba8f4f3172f40cc98`. | A Byzantine-committee failure probability. This tripwire measures sortition **frequency**, not committee corruption, and is an empirical regression check, not a proof. |

**The crucial distinction.** The probabilistic results bound *local* events:
the chance that a committee's realized Byzantine count reaches the
majority-breaking threshold, or that the runtime's `n > 2f+2` precondition
fails. They do **not** bound the global Byzantine leaf fraction, and they do
not show that the credited-weight accounting is safe. The deterministic
global-composition claim is false, and no theorem in this repository upgrades
a local high-probability guard into a global Byzantine-fraction guarantee.

## 3. Ranked options for stating the measured claim

Ranked by how much of the evidence each option uses, with the risk of each.

1. **Recommended — full measured claim (this brief).** "Deterministic
   hierarchical composition is false; probabilistic composition holds only
   under an explicit sampling model and only for local guard/precondition
   events; selection safety is model-conditional; the VRF election is a
   fail-closed empirical implementation, not a Lean instantiation."
   Uses rows 1, 17, 19, 48 and 51 plus the sortition tripwire. Risk: a
   reader must keep the model conditions attached; the sentence is longer and
   is easy to truncate in a summary.
2. **Acceptable for deployment-adjacent readers — narrower version.** Drop the
   hypergeometric layer and say "under i.i.d. Bernoulli committee sampling,
   the local Multi-Krum guard/precondition fails with negligible probability
   at the stated scale; the production election is a fail-closed VRF
   approximation." Defensible because row 17's bound is i.i.d.-only, but it
   understates row 48's formal without-replacement layer and should not be
   quoted as if the hypergeometric model were also covered by a Chernoff
   bound (it is not).
3. **Formal-only audience — strongest non-deployment statement.** "Deterministic
   hierarchical composition is false; the corrected count-based predicate
   composes; the probabilistic bound is model-level; selection safety is
   proved only under a clustering/separation assumption." Omits the VRF
   election entirely. Best for a formal-methods audience, but it discards the
   runtime evidence and must not be read as a statement that no election
   exists.

Do **not** use an option that says "hierarchical composition is proven" without
the words "deterministic" (false) or "under the stated sampling model"
(unsupported as a deployment guarantee). Do **not** describe row 51 as
`fully_formalized` or as a Lean refinement.

## 4. Explicit non-claims

This package does not claim:

1. A deterministic 5/9, 80%, 2/3, or any fixed global Byzantine-fraction bound
   for hierarchical Multi-Krum; the deterministic composition claim is false.
2. A global high-probability Byzantine-fraction bound derived from local
   committee guards.
3. That the VRF runtime instantiates the Lean i.i.d. Bernoulli or
   hypergeometric model, or that there is a VRF↔Go refinement or a
   machine-checked cross-language equality.
4. Selection safety without the clustering/separation assumption, or resistance
   to a strong adversary that places gradients inside the honest cluster.
5. Adaptive corruption, grinding, a Byzantine orchestrator, or a PMF-level
   adversary-versus-sampler game.
6. Sybil resistance without TPM/stake/identity binding, or beacon
   unpredictability/unbiasedness before epoch lock (deployment assumptions).
7. Any concrete process, deployment, mainnet, or production-hardening claim.
8. That the simulator PCG shuffle or any test-only assignment is the production
   election path.

## 5. Residuals (full list in the boundary document)

Adaptive corruption; grinding; Byzantine orchestrator; beacon hardness (the
Lean model does not formalize beacon unpredictability/unbiasedness); full
selection safety without clustering; sybil resistance without identity binding;
and the VRF↔Go refinement gap. Also open: a Chernoff/Hoeffding bound on the
hypergeometric tail, and any connection from the runtime's credited-weight
accounting to the count-based `fractionSafe` predicate.

## 6. Reading rule

"Proved" means proved in Lean 4 about the row's stated model and hypotheses.
It does not mean proved about the Go binary, and it does not mean independent
of the model. `empirically_verified_integration` means runtime tests exercise
the path; it is not a machine-checked proof. The authoritative surfaces are
`proofs/FORMAL_TRACEABILITY_MATRIX.md`, `proofs/status_manifest.json`, and the
generated `docs/FORMAL_CLAIM_BOUNDARY.md`; this brief is a research summary
that must not be read as stronger than those. See
`docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` for the claim/limit/evidence
table, non-claims, reading rule, and residuals.

## 7. Evidence paths

- `proofs/FORMAL_TRACEABILITY_MATRIX.md` rows 1, 17, 19, 48, 51
- `proofs/CLAIM_TRANSITIONS.md` (dated entries with the numeric PR link)
- `proofs/status_manifest.json`, `proofs/status_taxonomy.json`
- `proofs/LeanFormalization/Theorem1BFT.lean`, `ProtocolSafety.lean`,
  `CommitteeSelection.lean`, `HypergeometricCommittee.lean`, `KrumSelection.lean`
- `internal/hbft/committee_election.go`, `internal/federation/committee.go`,
  `internal/hbft/committee_election_test.go`,
  `internal/federation/committee_aggregation_test.go`,
  `internal/hbft/sortition_chernoff_benchmark_test.go`
- `results/hbft/committee_election_vectors.json` (local/CI artifact; `results/**`
  is git-ignored)
- `docs/COMMITTEE_SELECTION_AUDIT.md`, `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md`,
  `docs/NEGATIVE_RESULT_HIERARCHICAL_KRUM.md`
- `docs/CLAIM_BOUNDARY_V1.md` (frozen claim surface; this brief does not amend it)