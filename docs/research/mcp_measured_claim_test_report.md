# Test Report: Measured MCP Hierarchical/BFT Claim Package

**Status:** test report for the documentation/matrix package (docs-only; no
runtime or Lean source edited).
**Date:** 2026-12-20. **Base:** `main` @ `e09320b48` (includes merged #663 docs and #664 runtime;
detached worktree, branch `docs/mcp-runtime-integration`).
**PRs:** #663 (measured-claim docs), #664 (committee-bounded runtime), and
this documentation integration PR.
**Scope:** negative controls, positive controls, boundary sweeps, and artifact
paths for the measured claim. This report records what was executed in this
worktree; it does not certify production behavior and does not promote any
matrix Status.

---

## 1. Commands and observed results

All commands ran from `C:/Users/rwill/smp-mcp-docs2` on Go `go1.27.5 windows/amd64`
(the #663 report's `smp-mcp-docs` path is superseded by this worktree).

| Command | Result | What it covers |
| :-- | :-- | :-- |
| `go test ./internal/hbft/ -run 'TestCommitteeElection|TestCanonicalVectors|TestBeacon|TestCoordinator' -count=1` | `ok ... 1.521s` | Election determinism/distribution, order independence, replay, fail-closed corruption, coordinator beacon fetch, canonical vectors |
| `go test ./internal/federation/ -run 'Committee|Coordinator' -count=1` | `ok ... 0.222s` | `Coordinator.ElectCommittee` wiring, aggregation only from elected nodes, fail-closed under-quorum, bounded handler |
| `go test ./internal/federation/ -run 'Committee|NodeKeyRegistry|ResolveRound' -count=1 -v` | `ok ... 0.202s`; 20 `--- PASS`, 0 FAIL | #664: `NodeKeyRegistry` validation, signed v2 wire round trip/tamper rejection, equivocation exclusion and duplicate deduplication, quorum `max(committee,tier)`, skip when `n <= 2f+2` (`aggregation_rejected`), dimension/non-finite rejection, missing beacon/bad VRF/undersized candidate set/zero epoch, nil registry, async path |
| `go test ./internal/ -run 'MultiKrum|TestProcessGradientBatchWithMultiKrum|TestMultiKrumSelect' -count=1` | `ok ... 0.181s` | Local Multi-Krum selection/aggregation and precondition rejection |
| `go test ./test/ -run 'TestHBFTTrace|TestHBFTStatisticalSanityCheck|TestRunStatCheck' -count=1` | `ok ... 0.208s` | Trace replay of real Multi-Krum selection; empirical rate sanity tripwire |
| `go test ./internal/hbft/ ./internal/federation/ ./internal/ -count=1` | all `ok` (16.641s / 4.327s / 3.723s) | Full package suites, including the sortition tripwire and benchmarks-as-tests |
| `go test ./internal/hbft/ -run 'TestSortitionVsChernoffTripwire' -count=1 -v` | `PASS ... 15.35s` | 2000-epoch frequency sweep, determinism prefix, Chernoff/Hoeffding unions |
| `SMM_WRITE_SORTITION_CHERNOFF_REPORT=1 go test ./internal/hbft/ -run TestWriteSortitionChernoffReport -count=1 -v` | `PASS ... 16.25s`; wrote `results/hbft/sortition_chernoff_report.json` | Regenerated sweep artifact |
| `python3 scripts/ci/check_no_unsafe_placeholders.py` | pass: 0 `sorry`, no `admit`, 0 allowlisted axioms | Lean placeholder gate |
| `python3 scripts/ci/lint_formal_proof_claims.py` | pass | Vacuous/self-equality theorem and certification-phrase lint |
| `python3 scripts/ci/generate_formal_claim_boundary.py --check` | pass (before and after matrix edits, after regeneration) | Generated boundary matches the matrix |
| `python3 scripts/ci/check_compile_coverage.py` | pass: 111 files, 110 reachable, 4 quarantined, 1 runner | No Lean file escapes verification unnoticed |
| `python3 scripts/ci/check_claim_counts.py` | pass: 51 matrix rows, 5 standing assumptions | Hand-written row/assumption markers match the tree |
| `python3 scripts/ci/check_status_trust.py --axiom-probe results/proofs/axiom_probe.json` | pass with the axiom probe generated from the same Lean sources at this commit (the worktree-local regeneration is blocked by the worktree's Lean package cache; see §6) | Status taxonomy + manifest + axiom probe |
| `python3 scripts/ci/check_claim_transition_log.py` | pass after transitions are added | Every transition entry has a numeric PR and no placeholder |
| `python3 scripts/ci/check_claim_transitions.py` | pass after transitions are added | Every Status-cell change vs `origin/main` has a new transition entry |
| `python3 scripts/ci/check_claim_scope_citations.py` | pass | Deployment-scale citations carry scope caveats |
| `python3 scripts/ci/check_markdown_links.py` | pass after adding the new docs | Local Markdown links resolve |

## 2. Positive controls (expected to pass; each demonstrates a real property)

- **Election determinism / distribution** (`TestCommitteeElectionDeterminismAndDistribution`): 120 epochs, 20 candidates; repeated elections agree and the selection distribution matches the expected frequency within tolerance.
- **Order independence** (`TestCommitteeElectionOrderIndependent`): reordering candidates does not change the elected set.
- **Replay across epochs** (`TestCommitteeElectionReplayAcrossEpoch`): the same epoch/beacon reproduces the same committee; a different epoch does not silently reuse it.
- **Coordinator beacon fetch/verification** (`TestCommitteeCoordinatorFetchesAndVerifiesBeacon`): the coordinator obtains and verifies the signed beacon before electing.
- **Canonical vectors** (`TestCanonicalVectors`): recomputes `results/hbft/committee_election_vectors.json`; the fixture selects `node-alpha, node-bravo, node-charlie, node-echo, node-golf` with root `a5f75f9da628c9a68628d67fa5d393ed005189612fa222502ee7f7291d77fc7e`.
- **Federation wiring** (`TestCoordinatorCommitteeElectionWiring`): the non-test federation path uses the election source.
- **Aggregation only from elected nodes** (`TestRPCHandlerCommitteeAggregatesOnlyElectedNodes`): the RPC handler aggregates only gradients from elected nodes.
- **Fail-closed under quorum** (`TestRPCHandlerCommitteeFailClosedOnUnderQuorum`): an under-quorum round skips instead of falling back to an unelected set (no silent fallback).
- **Bounded handler** (`TestNewCoordinatorWithCommitteeElectionSourceUsesBoundedHandler`): the wired handler is bounded as intended.
- **Local Multi-Krum** (`TestMultiKrumSelect`, `TestProcessGradientBatchWithMultiKrum`): selection/aggregation behaves as implemented, including rejection of non-finite inputs.
- **Trace replay** (`TestHBFTTrace`): a real round trace replays the real `MultiKrumSelect` and matches the recorded selection.
- **Statistical sanity tripwire** (`TestHBFTStatisticalSanityCheck`, `TestRunStatCheck_EmpiricalRateRoughlyMatchesTheory`): the separate i.i.d. generator's empirical failure rate is consistent with the proven bound at toy scale (a regression tripwire, not a deployment measurement).
- **Sortition frequency sweep** (`TestSortitionVsChernoffTripwire`): counts 476..521 for 2000 epochs, max deviation 24 (1.2%) against expected 500; two-sided Chernoff union `0.0031617`, Hoeffding union `0.0018160`, false-failure target `< 0.01`; margin factor 4.17x; determinism prefix (250 epochs) roots match and the selection digest is `447790c58b18c6b9117726f9ad86d539a2542f25836614cba8f4f3172f40cc98`.
- **#664 identity/aggregation path** (`committee_failclosed_test.go`): 20 passing tests cover `TestNodeKeyRegistryRejectsSharedKey`, `TestNodeKeyRegistryRejectsMalformedEntries`, `TestResolveRoundAuthenticatesDeduplicatesAndOrders`, `TestResolveRoundExcludesEquivocation`, `TestResolveRoundExcludesUnsignedAndForeignSignatures`, `TestCommitteePathAggregatesOnlyElectedSignedWithEvidence`, `TestCommitteePathSkipsUnderQuorumAfterIdentityExclusion`, `TestCommitteePathSkipsWhenLocalGuardUnavailable` (skip reason `aggregation_rejected`), `TestCommitteePathRejectsDimensionMismatch`, `TestCommitteePathRejectsNonFiniteGradient`, `TestCommitteePathSkipsOnMissingBeacon`, `TestCommitteePathSkipsOnBadVrfProof`, `TestCommitteePathSkipsOnUnderSizedCandidateSet`, `TestCommitteePathSkipsWhenEpochSourceReturnsZero`, `TestCommitteeAsyncPathSkipsUnderQuorumWithoutFallback`, `TestNewRPCHandlerWithCommitteeRequiresIdentityRegistry`, `TestRPCHandlerCommitteeAggregatesOnlyElectedNodes`, `TestRPCHandlerCommitteeFailClosedOnUnderQuorum`, `TestNewCoordinatorWithCommitteeElectionSourceUsesBoundedHandler`, and `TestCoordinatorCommitteeElectionWiring`. These exercise the merged #664 implementation at `e09320b48`; no runtime or Lean source was modified by this package.

## 3. Negative controls (expected to fail closed or to falsify a hypothesis)

- **Beacon/VRF corruption** (`TestCommitteeElectionFailClosedCorruption`): bad proofs, wrong epochs, duplicates, empty IDs, untrusted signers, and related corruptions are rejected rather than silently accepted.
- **Under-quorum** (`TestRPCHandlerCommitteeFailClosedOnUnderQuorum`): the round is skipped; no unelected fallback.
- **HTTP beacon edge cases** (`internal/hbft/http_beacon_test.go`): valid, stale, future, wrong-epoch, bad-signature, untrusted, and malformed beacons are handled fail-closed (loopback HTTP only for local tests).
- **Non-finite/overflow gradients** (`TestMultiKrumSelect_NonFiniteGradientRejected`, `TestMultiKrumSelect_OverflowRejected`, and the `gradient_filter.go` fail-closed paths): non-finite inputs and Multi-Krum aggregation errors are rejected; the orchestrator logs `CRITICAL` and does not fall back to an unfiltered batch.
- **Hypergeometric model-substitution control** (`hypergeometric_iid_understates`): at `N=10, K=4, c=5, k=3`, the without-replacement probability is `5/21` while the i.i.d. Bernoulli value is `144/625`; the i.i.d. model is optimistic, so the substitution is not vacuous.
- **Bias/union-bound controls** (`bias_breaks_unbiased_chernoff_bound`, `biased_union_bound_requires_tail_bound`, `chernoff_bound_negative_bias_control`): an unbiased estimate can understate the tail; dropping the per-committee tail bound breaks the union conclusion; a negative bias reverses monotonicity.
- **Composition counterexample** (`hierarchical_composition_counterexample`, `hierarchical_counterexample_safeButFractionUnsafe`): the credited-weight tree is locally `safe` but globally 60% Byzantine; `fractionSafe` is false at the root and at child `B`. These are machine-checked falsifications, not tests that can pass vacuously.
- **Selection-model negative case**: row 19's theorem requires the separation hypothesis; without it, an adversary can place gradients inside the honest cluster (documented residual, not a Lean refutation).

## 4. Boundary sweeps

- **Epoch sweep:** 120 epochs for determinism/distribution; 2000 epochs for the sortition-vs-Chernoff tripwire; 250-epoch prefix for determinism/replay.
- **Candidate/target sweep:** 20 candidates, target 5 (25% selection rate), 2000 epochs, fixed seed `407715774446`; per-candidate counts and bounds recorded in `results/hbft/sortition_chernoff_report.json`.
- **Beacon boundary:** valid / stale / future / wrong-epoch / bad-signature / untrusted / malformed via `httptest` (HTTP provider) and in-process beacon tests.
- **Quorum boundary:** target size vs valid candidates; under-quorum skips; exactly-enough elects.
- **Numerical boundary:** non-finite/overflow gradients rejected; Multi-Krum precondition failure exercised via the local tests.
- **Lean boundary (existing, not re-run here):** the hypergeometric `N=10, K=4, c=5, k=3` substitution and the bias monotonicity negative controls are machine-checked in `HypergeometricCommittee.lean` / `CommitteeSelection.lean`; this package did not modify Lean sources.

## 5. Artifacts and paths

- `results/hbft/committee_election_vectors.json` — canonical election fixture (tracked; regenerated/compared by `TestCanonicalVectors`).
- `results/hbft/sortition_chernoff_report.json` — generated sweep artifact (git-ignored under `results/**`; regenerate with `SMM_WRITE_SORTITION_CHERNOFF_REPORT=1 go test ./internal/hbft/ -run TestWriteSortitionChernoffReport -count=1`).
- `results/proofs/axiom_probe.json` — generated `#print axioms` probe (git-ignored); `check_status_trust.py` consumes it. It was generated from the same Lean sources at this commit in the primary checkout and copied into the worktree's gitignored `results/proofs/` because the worktree's `.lake` package cache would not regenerate it (lake tried to re-fetch `batteries` and aborted on a stale index lock). The probe contains 657 cited symbols: 650 resolve foundation-only, and 7 are unresolved external `CausalMohawkBridge` symbols (row 20), which is the expected non-gating set. `python3 scripts/ci/check_native_decide_trust.py --json results/proofs/axiom_probe.json` is the regeneration command; it can take several minutes because it probes every cited symbol.
- Test logs: not checked in; the commands and results above are the record. Re-run with `-v` for per-test output.
- Matrix/transition artifacts: `proofs/FORMAL_TRACEABILITY_MATRIX.md`, `proofs/status_manifest.json`, `proofs/CLAIM_TRANSITIONS.md`.

## 6. PR #664 runtime evidence (merged 2026-12-20; no Lean change)

#664 completes the runtime half of the measured row-51 claim: a committee-bounded
tier elects, verifies, and aggregates only elected NodeIDs, each contributing
one Ed25519-authenticated gradient signed over
`(round, NodeID, gradient ID, dimension, exact vector bits)` (wire version 2;
version 1 remains the legacy unsigned unelected path). `internal/federation/committee_identity.go`
implements `NodeKeyRegistry` (one pinned key per NodeID, rejects empty IDs,
malformed keys, and keys shared by two NodeIDs) and `resolveRound`, which
authenticates, deduplicates identical retransmissions, excludes equivocating
NodeIDs, and excludes unpinned/foreign/unsigned gradients with a reason.
`internal/federation/rpc_handler.go` adds `aggregateCommittee`: it keeps the
configured `f` only when `n > 2f+2`, and otherwise skips with
`aggregation_rejected` instead of dropping to a mean or a weaker guard;
`committeeQuorum` is `max(committeeTargetSize, MinQuorumSize)`; every round
emits `CommitteeEvidence` (beacon hash, committee root, selected/participating/
excluded sets, duplicate count, quorum, local f, method, skip reason) and
increments skip counters surfaced by `Stats()` and `LastCommitteeEvidence()`.
Constructors `NewRPCHandlerWithCommittee` and
`NewCoordinatorWithCommitteeElectionSource` require the identity registry and
fail closed without one; the async path uses the same gate.

Observed here: 20/20 PASS for the #664 committee path (`0.202s`), the full
`internal/federation` suite passes (`4.313s`), and the Multi-Krum package tests
pass (`0.226s`). The negative controls (missing beacon, bad VRF proof,
undersized candidate set, zero epoch, unsigned/forged/equivocating gradients,
dimension mismatch, non-finite input, unavailable local guard, nil registry) all
skip or reject rather than fall back; the positive control aggregates only
elected signed nodes with matching root evidence and duplicate handling.

What this does not show: it is runtime behavior with tests, not a Lean theorem,
not a VRF↔Go refinement, and not evidence against adaptive corruption, grinding,
a Byzantine orchestrator, or sybil resistance; a skip is a fail-closed refusal,
not an availability/liveness guarantee. The aggregation accounting remains
credited-weight and has no connection to `HTree.fractionSafe`.

## 7. Residual / not measured here

- Lean was not rebuilt or re-proved in this worktree (no Lean source changed); the axiom probe was generated from the same Lean sources at this commit (see §5). Worktree-local probe regeneration is blocked by the worktree's Lean package cache (lake re-fetch of `batteries` / stale index lock), so the gate ran with the same-commit probe from the primary checkout; the probe is a gitignored artifact and the Lean sources are untouched by this PR. Any Lean claim remains as recorded in the matrix.
- The sortition tripwire measures **selection frequency**, not Byzantine-committee failure; it is not a security or deployment measurement.
- No end-to-end deployment, WAN, adversarial-orchestrator, adaptive-corruption, grinding, or beacon-hardness experiment was run; those are residuals listed in `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md`.
- The runtime child's #664 path was not modified by this package; tests above
  exercise the committed implementation at `e09320b48`, including the #664
  committee-bounded aggregation path in section 6. No runtime or Lean source
  was edited by this documentation PR.