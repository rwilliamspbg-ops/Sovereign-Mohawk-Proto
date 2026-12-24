# Row 54 demotion — adaptive/grinding/colluding adversary on committee election and committee-bounded aggregation

Status: **applied 2026-12-23.** Matrix row 54 and `proofs/status_manifest.json`
entry 54 are updated; `docs/FORMAL_CLAIM_BOUNDARY.md` is regenerated;
`docs/CLAIM_BOUNDARY_V1.md` remains frozen at 51 rows; `proofs/CLAIM_TRANSITIONS.md`
has the parent entries. New files:

- `internal/hbft/committee_adversary_row54_test.go` (A1 election demo, A2+A3 grinding demo)
- `internal/federation/committee_adversary_row54_test.go` (A1 → aggregation demo + control)
- `proofs/Refinement/CommitteeAdaptiveCorruption.lean` (toy PMF-level model)
- `docs/ROW54_ADVERSARY_DEMOTION_2026-12-23.md` (this document)

Evidence rule: "empirical" means a `go test` run of the real repository code on
fixed deterministic fixtures; it is not a proof and not a deployment
measurement. "Lean" means a compiled toy model, not a theorem about the Go
binary. No production break is claimed.

## 1. Exact claim being demoted

Row 51's claim is the implemented election/aggregation path ("RFC 9381 ECVRF
sortition with signed epoch beacons; … aggregation that skips under-quorum
rounds instead of falling back to an unelected set"). Rows 48/52 record that
adaptive corruption, grinding, a Byzantine orchestrator, and a PMF-level
adversary-vs-sampler model remain unformalized. The corresponding security
claim — the one this work demotes — is the claim implied by that fail-closed /
configured-`f` framing:

> **D54 (demoted).** The committee election and committee-bounded federation
> aggregation path are robust against adaptive corruption, beacon grinding, and
> colluding committees: a corrupt or adaptively chosen committee is handled by
> the configured Multi-Krum `f`/quorum and fail-closed skips, so the published
> aggregate is the honest aggregate or the round is skipped.

D54 is false as stated. The path is fail-closed for malformed/under-quorum input
and enforces one authenticated gradient per `NodeID` (real, tested), but it does
not bound the **realized** Byzantine count, the **beacon authority**, or
**candidate admission**. Concretely:

1. An adversary with a fixed pool of keys can wait for an epoch whose elected
   committee is a Byzantine majority, then corrupt exactly that committee
   (A1; no code change, no forgery, no beacon/list control).
2. A controller of the single trusted beacon signer can grind candidate
   randomness to force an exact target committee (A2+A3; the signer key is the
   documented trust anchor, not a third-party forgery).
3. Once an elected committee has more than the configured `f` Byzantine
   members, the real committee-bounded handler publishes the corrupt mean even
   though the `f`/quorum guard passes (A1 → aggregation).

The retained (non-demoted) claims are the narrow ones: invalid beacon/proof/
epoch/duplicate/under-quorum input is rejected; an unelected or unauthenticated
NodeID does not contribute; a round that cannot meet quorum or the configured
`n > 2f+2` precondition is skipped with no unelected fallback.

## 2. Evidence ledger (what was actually run)

| Artifact | Command | Result | Status |
|---|---|---|---|
| `TestRow54AdaptiveCommitteeTargetedCorruption` | `go test ./internal/hbft -run TestRow54AdaptiveCommitteeTargetedCorruption -count=1 -v` | waited **78 epochs**; elected `[node-00 node-01 node-02 node-09 node-16]`; fixed-pool per-epoch `C(17,2)/C(20,5)=0.00877193` (1/114); i.i.d. `Bernoulli(0.15)` `P(≥3 of 5)=0.0266119`; realized `3/5` | empirical, real `ElectCommittee`, 20/20 proofs valid |
| `TestRow54BeaconGrindingForcesTargetCommittee` | same run, grinding test | **12 trials** to force exactly `[node-00 node-01 node-02]`; per-trial `1/C(10,3)=1/120`, expected 120; first un-grinded trial selected `[node-02 node-03 node-09]`; coordinator replay reproduces the same root; 10/10 proofs valid | empirical, real `ElectCommittee`/`CommitteeCoordinator`, single trusted signer |
| `TestRow54AdaptiveMajorityCommitteePublishesMaliciousAggregate` | `go test ./internal/federation -run TestRow54AdaptiveMajorityCommitteePublishesMaliciousAggregate -count=1 -v` | attack epoch **118**: elected `[node-00 node-01 node-02 node-05 node-14]` (3 corrupt, > f=1) → published `[3.5 -2 7.25]` = `v`, quorum 5/5, `multi-krum`, `local_f=1`, not skipped; control epoch **3**: elected `[node-02 node-05 node-06 node-15 node-18]` (1 corrupt ≤ f=1) → published `[0 0 0]`, quorum 5/5, `multi-krum`, `local_f=1`; unelected poison 1000 filtered | empirical, real `CommitteeElection` + `RPCHandler` + `NodeKeyRegistry` |
| `proofs/Refinement/CommitteeAdaptiveCorruption.lean` | `cd proofs && lake env lean Refinement/CommitteeAdaptiveCorruption.lean` | exit 0 (only pre-existing mathlib/batteries "local changes" warnings); `committeeCount=15504`, `committeesContainingPool=136`, `poolPerEpoch=1/114`, `iidPerEpoch=42579/1600000`, `poolPerEpoch < iidPerEpoch`, `adaptiveSuccessAfter 100 > 1/2`, `adaptiveSuccessAfter 100 > iidPerEpoch` | toy Lean model, no `sorry`/`axiom`/`native_decide` |
| Regression | `go test ./internal/hbft -count=1` | ok (20.803s) | existing tests pass |
| Regression | `go test ./internal/federation -count=1` | ok (5.471s) | existing tests pass |
| Hygiene | `go vet ./internal/hbft ./internal/federation`; `gofmt -l` on the two new test files | clean | — |

The two new Go tests take ~1.0s (hbft) and ~1.1s (federation) for the
row-54 tests; the full packages are 20.8s and 5.5s respectively.

Relationship to the prior scratch report
(`scratch/adversarial_2026-12-23`): experiments 1/2/2b cover sybil padding +
beacon grinding + a configured-`f` that is too small, and Experiment 5 covers
replay/equivocation. This work adds the A1-only fixed-pool waiting attack (no
padding, no grinding, no beacon control) and a discriminating **1-vs-3 corrupt
control** through the real handler, which the prior scratch simulations do not
have as a regression test. The prior report's own evidence rule (empirical,
not proof) is followed here.

## 3. Attack A1 — adaptive committee-targeted corruption (no beacon/list control)

Setup: 20 candidates, target 5, adversary holds a fixed pool of **3** VRF keys
(`node-00..02`) and Ed25519 identities. It does not control the beacon, the
candidate list, or any honest key; it does not forge proofs. The committee is
public, so the adversary can evaluate each epoch's elected set and skip epochs
whose committee is not a subset of its pool; when it is, it corrupts exactly
those 3 and participates.

Measured: 78 epochs to an elected committee containing all 3 pool keys
(`[node-00 node-01 node-02 node-09 node-16]`), with all 20 candidates valid.

Why the static models do not bound it:

- Fixed-pool hypergeometric (uniform 5-subset, fixed 3-pool): per-epoch
  `P(all 3 pool nodes in the elected 5) = C(17,2)/C(20,5) = 136/15504 = 1/114`.
- i.i.d. `Bernoulli(p=3/20)` on a fixed committee: `P(≥3 of 5 Byzantine) = 0.0266119`.
- Adaptive wait: per-epoch success `1/114`; after `T` epochs
  `1-(1-1/114)^T`; after 100 epochs `> 1/2` and `>` both static per-epoch
  numbers; as `T→∞` it tends to 1. The adversary conditions on the committee
  and retries, so the realized fraction in the epoch it participates in is 3/5,
  not the per-epoch tail.

Assumptions/caveats: the adversary needs public visibility of the committee and
the ability to skip unfavorable epochs (a liveness gap for the tier, not for
integrity); it needs the 3 keys (how they are obtained is the separate admission
assumption, §2 of `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md`); the fixture uses
fixed deterministic beacons as a stand-in for independent per-epoch beacons.
The measured 78 is the fixture's realization; the theoretical expected wait is
114 epochs.

## 4. Attack A2+A3 — beacon grinding with a trusted single-key signer

Setup: the adversary controls the trusted beacon signer key behind
`StaticBeaconProvider` (a single operator-configured signer set, not a
threshold/agreement protocol; `docs/COMMITTEE_SECURITY_ASSUMPTIONS.md` §4.2
records exactly this trust boundary). It signs candidate beacons, re-proves all
10 candidates per trial, runs the real `ElectCommittee`, and stops when the
selected 3 are exactly its 3 nodes.

Measured: 12 trials to force exactly `[node-00 node-01 node-02]`; per-trial
uniform-beacon probability `1/C(10,3)=1/120`, expected 120 trials. The first
un-grinded trial selected `[node-02 node-03 node-09]`; the ground beacon selects
the target, and replay through `CommitteeCoordinator.Elect` (GetBeacon →
ElectCommittee) reproduces the same committee root. All 10 proofs verified on
the winning trial.

Why the crypto does not help: VRF uniqueness, verifiability, and domain
separation make each trial verifiable, not unpredictable; the beacon is an input
to a deterministic selection, so controlling the beacon transfers directly to
the output. Mitigations are protocol-level (commit-reveal before the candidate
set is fixed, a public/unbiasable threshold beacon, a VDF/delay, or an epoch
lock before the beacon is known); the election path has none of these. This is
A3 (Byzantine orchestrator/beacon authority), not a proof forgery.

## 5. A1 → aggregation — a 3/5 corrupt elected committee publishes the corrupt mean

Setup: 20 candidates, target 5, adversary budget 3 keys, configured
`ByzantineToleranceFrac=0.33` so `n=5` gives configured `f=1` and
`5 > 2*1+2` passes. The adversary waits for an epoch whose elected 5 contains
all 3 pool keys, submits one coherent vector `v=[3.5,-2.0,7.25]` from each of
the 3 corrupt nodes and `0` from the 2 honest elected nodes; the 15 unelected
nodes submit poison `1000` to prove the handler filters to the elected set.

Measured (attack epoch 118): the real handler published `[3.5 -2 7.25]`,
evidence `selected=[node-00,node-01,node-02,node-05,node-14]`,
`participating` the same 5, `quorum=5`, `local_f=1`, `method=multi-krum`,
`skipped=false`. Multi-Krum selected the 2 corrupt vectors nearest the center
(which the 3/5 majority pulls toward `v`) and averaged them.

Measured (control epoch 3): elected `[node-02,node-05,node-06,node-15,node-18]`
(1 corrupt ≤ f=1); the same `v` from the single corrupt node, `0` from the four
honest elected nodes, poison from unelected nodes; the handler published
`[0 0 0]` with quorum 5/5, `multi-krum`, `local_f=1`, not skipped. The single
corrupt vector was excluded.

The same pool, the same `v`, the same `f=1`, and the same 20-candidate candidate
source produce `v` with 3 corrupt and `0` with 1 corrupt. The lever is the
election outcome (how many corrupt nodes were elected), not the aggregation
crypto: `aggregateCommittee` checks `n` and the configured `f`, never the
realized Byzantine count. This is the row 19/48 "actual count vs configured f"
residual, now demonstrated end-to-end through the real election and aggregation
path. The committee-bounded filter itself works: the unelected poison values did
not leak.

## 6. Lean toy model (`proofs/Refinement/CommitteeAdaptiveCorruption.lean`)

Compiled with `cd proofs && lake env lean Refinement/CommitteeAdaptiveCorruption.lean`
(exit 0). It proves, in exact rational arithmetic:

- `committeeCount = 15504` (`C(20,5)`), `committeesContainingPool = 136`
  (`C(17,2)`), `poolPerEpoch = 1/114`.
- `iidPerEpoch = 42579/1600000 = 0.026611875` (the i.i.d. `Bernoulli(3/20)`
  `P(≥3 of 5)`), and `poolPerEpoch < iidPerEpoch`: the two static models
  differ, so a proof using only a per-node marginal cannot determine the
  committee-tail; the joint/adversarial choice is load-bearing.
- `adaptiveSuccessAfter 100 > 1/2` and `adaptiveSuccessAfter 100 > iidPerEpoch`:
  after 100 independent epochs the adaptive retry has exceeded both static
  per-epoch probabilities. The geometric limit to 1 as `T→∞` is stated in the
  comment but not formalized (standard, not needed for the demotion).

What it is: a toy PMF-level model of the A1 wait/retry with a fixed pool,
uniform committee, and independent epochs. What it is not: a model of the Go
election (VRF sortition is not the uniform-subset model; row 51), the beacon
process, the federation handler, or any real deployment. It has no `sorry`, no
`axiom` declarations, and no `native_decide`; an `#print axioms` check on the
two main theorems reports only `[propext, Classical.choice, Quot.sound]`.

## 7. Matrix row 54 (applied 2026-12-23; parent bookkeeping)

| Field | Proposed content |
|---|---|
| **ID / claim** | Row 54 — **Adversarial robustness of the committee election/aggregation path (demoted)**: an adaptive adversary with a fixed key pool can wait for an elected committee that is a Byzantine majority and corrupt exactly it; a controller of the single trusted beacon signer can grind the beacon to force an exact target committee; and once an elected committee has more than the configured `f` Byzantine members, the committee-bounded handler publishes the corrupt mean. Retained narrow claim: fail-closed malformed/under-quorum input, one authenticated gradient per NodeID, no unelected fallback. |
| **Status** | `model_verified` (toy PMF model; demoted: no runtime/formal security claim; empirical attack + toy model only) — attack demonstrated empirically (fixed fixtures, real code) plus a toy Lean model; no runtime proof, no deployment claim, no production break. The parent applied row 54 with this status; the matrix row 54 is the applied record. |
| **Evidence** | New Go tests above (A1 78 epochs/1/114/0.0266119/3-5; A2+A3 12 trials/1/120/root replay; A1→aggregation epoch 118 publishes `v` with 3 corrupt vs epoch 3 publishes `0` with 1 corrupt, same f=1/quorum 5/5); Lean toy model exit 0; full packages pass. Prior `scratch/adversarial_2026-12-23` experiments 1/2/2b/5 remain empirical. |
| **Residuals** | No Lean theorem about the Go election/aggregation; the Lean file is a toy probability model (uniform committee, fixed pool, independent epochs). VRF/RFC 9381, SHA-256, Ed25519, and beacon-signature trust remain external. Demos use a single trusted signer key and deterministic fixtures; real threshold beacons, TPM/stake admission, monitored epochs, and different N/target/f may differ; no production break or deployment claim. The demos do not model liveness/skips, network partitions, cross-view equivocation, signer-set honesty, or how keys are obtained (A4/admission). The aggregation demo covers one (N=20, target=5, f=1, 3-corrupt majority) configuration, not the full parameter space. The adaptive demo assumes public committee visibility and the ability to skip epochs, and assumes the 3 keys are held. |
| **Falsification** | The Go tests are the falsification tests: a real robustness fix (realized-count check, threshold/unbiasable beacon, epoch lock, or admission binding) would make the attack round skip or publish the honest mean and fail the test; the control epoch (1 corrupt ≤ f) publishing `0` shows the test discriminates the realized count rather than passing unconditionally. The Lean model is falsified if `poolPerEpoch ≥ iidPerEpoch` or the `adaptiveSuccessAfter 100` inequalities fail; they hold. A deployment claim would require a real beacon/threshold/admission setup and measurements; none is claimed. |

## 8. What is NOT proven / no-claims

- **No production break.** The demos use fixed synthetic fixtures, a single
  operator-configured signer key, and a 3-key budget; they are not measurements
  of any deployment and do not show a real adversary can obtain keys, enroll
  candidates, or control a real beacon.
- **No formal proof about the Go binary.** There is no refinement/extraction
  from Lean to the Go election/aggregation, no machine-checked attack, and no
  VRF/SHA-256/Ed25519 security claim. The Lean file is a toy probability model.
- **No liveness/skip/equivocation/partition claim.** The demos do not model
  view changes, signer equivocation, network partitions, or the tier's liveness
  when the adversary skips epochs; they show an integrity outcome in a round.
- **No admission/identity claim.** The demos assume the adversary holds the 3
  keys and that the candidate pool includes them; they do not show how keys or
  `NodeID`s enter the pool (the §2 TPM/stake/admission assumption remains).
- **No generalization.** The aggregation demo is one configuration; the adaptive
  demo is one (N, target, budget, pool) triple. The prior report's other
  experiments (ties, f too small, replay) are separate and empirical.
- **Status applied.** Row 54 is applied in the matrix and
  `proofs/status_manifest.json` with status `model_verified` (toy PMF model;
  demoted for runtime/formal security). The parent owns the bookkeeping; this
  doc records the demotion/evidence; no runtime/formal security claim is made.

## 9. Reproduction

```bash
# row-54 Go demos (real code, fixed fixtures)
go test ./internal/hbft -run 'TestRow54' -count=1 -v
go test ./internal/federation -run 'TestRow54' -count=1 -v

# regression / hygiene
go test ./internal/hbft -count=1
go test ./internal/federation -count=1
go vet ./internal/hbft ./internal/federation
gofmt -l internal/hbft/committee_adversary_row54_test.go \
        internal/federation/committee_adversary_row54_test.go

# toy Lean model
cd proofs && lake env lean Refinement/CommitteeAdaptiveCorruption.lean
```

Observed: the two row-54 test groups pass in ~1.0s (hbft) and ~1.1s
(federation); full packages pass in 20.803s and 5.471s; `go vet` and `gofmt`
clean; the Lean file compiles with exit 0 in ~30s (Mathlib import), emitting
only the pre-existing mathlib/batteries "local changes" warnings.

## 10. Relationship to rows 48/51/52

- Row 48's hypergeometric/Chernoff bound is a static-model theorem. This note
  shows why the static per-epoch number (1/114) is not an upper bound on the
  adaptive wait, and the Go demo shows the runtime consequence; it does not
  strengthen or weaken row 48's theorem.
- Row 51 remains empirically verified integration; this adds adversarial
  demonstrations and a toy model, not a Lean theorem about the runtime.
- Row 52's preimage/domain-separation refinement is unaffected: the attacks use
  the real verified path and do not challenge the preimage composition.
- The prior adversarial report's simulations are consistent with these results;
  this adds the A1-only fixed-pool case, the 1-vs-3 corrupt aggregation control,
  and regression tests. No matrix/docs/bookkeeping file was edited.