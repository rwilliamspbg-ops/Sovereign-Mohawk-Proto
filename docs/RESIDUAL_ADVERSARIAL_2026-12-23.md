# Residual adversarial analysis — 2026-12-23

> **Status:** adversarial strategy workstream report. It enumerates adversary
> models, decides for each whether the current claims survive, records
> reproducible empirical simulations (not proofs), and proposes demotion wording
> for rows 1/17/19/48/51 of `proofs/FORMAL_TRACEABILITY_MATRIX.md`.
>
> **Scope limits.** This report does not edit Lean, Go, the matrix,
> `CLAIM_TRANSITIONS`, `docs/CLAIM_BOUNDARY_V1.md`, or
> `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md` (parent-owned). It does not
> commit or push. New files: this report and
> `scratch/adversarial_2026-12-23/{main.go,output.txt}`. No runtime source was
> modified; the simulation calls the unmodified repository election/aggregation
> code.
>
> **Evidence rule.** "Proved" below means a Lean declaration in this repository
> that was compiled during this work (existing proofs, not new ones). "Empirical"
> means a Go run of the real repository code on constructed inputs; it is not a
> proof and not a deployment measurement. "Code-level" means a reading of the
> source without a run. No Lean proof or machine-checked counterexample was
> created by this work; the Lean artifacts cited were already in the tree and
> were recompiled to confirm they still check.

---

## 0. Evidence ledger (what was actually run)

| Artifact | Command | Result | Status |
|---|---|---|---|
| `proofs/LeanFormalization/HypergeometricCommittee.lean` | `cd proofs && lake env lean LeanFormalization/HypergeometricCommittee.lean` | exit 0 (only pre-existing mathlib/batteries "local changes" warnings) | compiles; `hypergeometricTail_le_chernoff`, `hypergeometric_iid_understates` present |
| `proofs/LeanFormalization/CommitteeSelection.lean` | `cd proofs && lake env lean LeanFormalization/CommitteeSelection.lean` | exit 0 | compiles; `hypergeometric_biased_union_bound` present |
| `proofs/LeanFormalization/Theorem1BFT.lean` | `cd proofs && lake env lean LeanFormalization/Theorem1BFT.lean` | exit 0 | compiles; `hierarchical_composition_counterexample` present |
| Go simulation | `cd <repo> && go run ./scratch/adversarial_2026-12-23 > scratch/adversarial_2026-12-23/output.txt 2>&1` | exit 0 | empirical, real repo code |
| Matrix rows 1/17/19/48/51 | read only | not edited | parent-owned |

Environment: Windows 11, Go 1.27.5 windows/amd64, Lean 4.30.0-rc2 via elan,
Mathlib in `proofs/.lake/packages/mathlib` (the two "local changes" warnings
are pre-existing and unrelated to these files).

The Go program (`scratch/adversarial_2026-12-23/main.go`) imports the real
`internal/hbft` (`ElectCommittee`, `StaticBeaconProvider`, `EpochBeacon`,
`CandidateProof`) and the real `internal` (`MultiKrumAggregate`,
`MultiKrumSelect`). It copies only the unexported wire encodings
(`beaconMessage`, `beaconHashBytes`, `electionAlpha`) so it can construct valid
candidates; it does not fork or patch the runtime.

---

## 1. Adversary models

Capabilities are stated as abilities, not intentions. "Budget" means a counting
limit the adversary must respect; "precondition" means something the adversary
must be able to do for the attack to exist.

| ID | Model | Capabilities | Limits / what it cannot do without more | Claims touched |
|---|---|---|---|---|
| A1 | Adaptive corruption | Corrupt NodeIDs after seeing the elected committee, partial results, or beacon; budget `b`; may condition the choice on the committee | Cannot create new NodeIDs, forge VRF proofs, or change the beacon unless it also has those capabilities | rows 1, 17, 19, 48, 51 |
| A2 | Grinding / retry | Choose or retry the epoch, beacon randomness, or VRF input before epoch lock; retry budget `R`; may obtain fresh candidate proofs per trial (beacon authority + re-submission/retry), or control the candidate list | Without fresh honest proofs or list control, can only grind over beacons for which it holds valid proofs (its own sybils) or accept the fixed distribution | rows 1, 17, 48, 51 |
| A3 | Byzantine orchestrator | Run/influence the beacon source, candidate admission, epoch coordination, ordering, or view selection; may equivocate across views; may withhold | Cannot forge VRF proofs or beacon signatures without keys; if orchestrator trust is out of scope by design, this is a deployment assumption | rows 1, 17, 48, 51 |
| A4 | Candidate-pool Sybil (no TPM/stake/identity binding) | Create unlimited `NodeID`/key pairs; enroll them; submit one gradient per NodeID per round; no stake, lock, attestation, or per-entity cost | Cannot remove honest candidates unless it controls the candidate list; cannot forge signatures; one key per NodeID is still enforced by the registry | rows 1, 17, 48, 51 |
| A5 | Byzantine gradients inside the honest cluster | Collude; place gradients within distance `< D` of honest gradients; match the honest scale; coordinate with other Byzantines | Cannot violate the exactly-`f` count if the count is `≤ f`; needs the separation distance to be small relative to the honest spread | row 19 (hsep), rows 1/17 (precondition, not selection), row 51 |
| A6 | Byzantine count exceeds configured `f` | Corrupt or elect more than `f` members (via A1/A3/A4), or deploy with `f` below the actual fraction; the runtime does not observe the actual count | Cannot make the runtime publish if the configured `f` cannot satisfy `n > 2f+2` (the handler rejects, never weakens) | rows 1, 17, 19, 51 |
| A7 | Exact score ties / collisions | (a) Multi-Krum: construct gradients with exactly equal Krum scores (symmetry/low-dimensional grid) and control index/submission order; (b) election: find a SHA-256 score collision or a VRF/domain collision | (b) is a 2^128 generic infeasible search under standard SHA-256 assumptions; not demonstrated | row 19 (strict inequality), row 51 (tie-break) |
| A8 | Beacon replay / retime / equivocation | Replay a valid same-epoch beacon; modify `IssuedAtUnix` (unsigned); cross-epoch replay; obtain a second validly signed same-epoch beacon from the signer/provider; withhold or choose among beacons | Cross-epoch and unsigned-retime are rejected by the current code; same-epoch equivocation requires the trusted signer/provider or a compromised key | rows 1, 17, 48, 51 |
| A9 | Aggregation skip abuse | Withhold gradients; submit equivocating gradients (two different vectors per NodeID); cause invalid signatures; control timing to force `n <= 2f+2` | Cannot make the runtime publish a malicious aggregate by skipping; skips are fail-closed for integrity | row 51 (skip/liveness), rows 1/17 (no safety break) |
| A10 | VRF-to-Go gap / library trust | Exploit a bug in `github.com/tmc/vrf` (RFC 9381 suite 0x04), a SHA-256/PRF assumption failure, a domain-separation mistake, or a Lean/Go mismatch | Not demonstrated; a trust/hardness gap, not a constructed break. The Lean oracle covers the pure selection core, not the Go VRF/beacon path | row 51 (VRF-to-Go), row 48 (model instantiation), rows 1/17 (runtime assignment) |
| A11 | Combinations | Combine A1–A6/A8 in sequence or in parallel (e.g. sybil padding + adaptive corruption + f misconfiguration; grinding + orchestrator + list control; equivocation + grinding) | Each component must satisfy its own prerequisites; combinations do not create capabilities the parts lack | rows 1, 17, 19, 48, 51 |
| A12 | Honest-but-misconfigured deployment | Candidate source returns an unintended set; beacon provider stale/non-unbiased; `f` below the actual fraction; target size below the tier quorum | Not Byzantine; shows the runtime's fail-closed is conditional on deployment configuration | rows 17/19/51 (configuration residuals) |

**Combinations.** The strongest combination is A4 (costless sybil enrollment)
+ A1 (corrupt a few honest after the committee is fixed) + A6 (configure `f`
below the realized fraction): the adversary can build a Byzantine-majority
committee without controlling the candidate list, and the runtime's
`n > 2f+2` guard still passes because it checks `n` and the configured `f`,
not the realized Byzantine count. A second combination is A3 (orchestrator)
+ A2 (beacon/retry) + A4 (padding): the orchestrator grinds or retries until
the selected committee has enough sybils, then the round aggregates with a
small `f`. A third is A8 (signer equivocation) + A2: the beacon authority
issues two same-epoch beacons and uses the favorable one. None of these
creates a capability absent from its parts; each is already outside a stated
model.

---

## 2. Claim survival matrix

| Claim / row | Precise statement (as formalized or implemented) | Adversary | Survives? | Why |
|---|---|---|---|---|
| Row 48: hypergeometric Chernoff bound | `hypergeometricTail N K c k ≤ (1 − K/N + (K/N)z)^c / z^k` for `z ≥ 1`, `K ≤ N`, `c ≤ N`, `N > 0`; union `1 − ∏(1−tail) ≤ T·chernoffBoundZ c k (K/N) z` (Lean, compiled) | A1, A2, A3, A4, A6 | **Survives as a static-model theorem; fails as a runtime/application claim** | The theorem is about a uniformly drawn `c`-subset of a fixed population with exactly `K` Byzantine. Adaptive choice of the committee, grinding/padding, or a changed `K` violates the model; it does not produce a numeric counterexample to the inequality. |
| Row 19: Multi-Krum selection safety | `krum_selection_safe`: honest set has `n−f` members, `Far ⊆ complement`, `n > 2f+2`, honest-honest `distSq ≤ 4r²`, Byzantine-honest `D² ≤ distSq`, and `(n−f−2)·4r² < (n−2f−1)·D²`; conclusion every honest score `<` every Byzantine score | A5, A6, A7 | **Survives under its hypotheses; not a runtime guarantee** | A5 violates `hsep`; A6 violates the complement/`f` count; A7 ties violate the strict inequality. The runtime enforces none of these. |
| Row 1/17: deterministic hierarchical composition disproof | `hierarchical_composition_counterexample`: a finite tree with local honest-majority guards passing at every level but global Byzantine fraction 3/5 = 60%; credited-weight `HTree.safe` is the mechanism | Any adversary | **Stands; not an adversary claim** | A finite machine-checked counterexample is independent of adversary models. No adversary can make the deterministic composition claim true. The runtime does not implement the credited-weight hierarchical composition (flat Multi-Krum; #664 is one-tier committee aggregation), so the disproof is a specification-level result, not a runtime attack. |
| Row 1/17: i.i.d. Bernoulli Chernoff repair | `chernoff_hierarchical_bound` under i.i.d. Bernoulli node labels with probability `p`; deployment-scale `≤ 200/10^1000` (row 1) and `≤ 400/10^1000` (row 17) at 200×50,000, 10% | A1, A2, A3, A4, A6 | **Survives as a static-model bound; fails as a runtime guarantee** | Static independent labels with a fixed `p`; adaptive corruption, grinding, or a Byzantine beacon/candidate source change the distribution or the realized fraction. The runtime assignment is a VRF approximation, not the Lean sampler. |
| Row 51: runtime fail-closed election/aggregation | Election rejects invalid beacon/proof/epoch/duplicate/under-quorum input and has no silent fallback; aggregation uses only elected NodeIDs, one gradient per NodeID, skips when the configured `f` precondition or quorum is unmet | A3, A4, A6, A8, A9, A11 | **Survives for cryptographic validity and the configured precondition; not Byzantine detection, admission, separation, or liveness** | The runtime cannot know the actual Byzantine count, cannot enforce separation, cannot detect Sybil padding if the candidate source admits it, cannot detect same-epoch signer equivocation, and skipping is a liveness lever. Exp 1A/1C/2b/3A1/3D/5C show accepted malicious/invalid-for-the-claim inputs. |
| Row 51: VRF sortition as a verifiable pseudorandom approximation | RFC 9381 ECVRF suite 0x04; domain separation `epoch || beacon_hash || domain`; deterministic lowest-score selection with lexicographic tie-break; no Lean module; VRF-to-Go gap | A2, A7, A10 | **Survives as a verifiable approximation; not grinding-resistant, not tie-cryptographic, not a Lean refinement** | The approximation is conditional on beacon unpredictability/unbiasedness before lock and on the VRF/hash library; the runtime tie-break is by NodeID/index, not a sortition; the Go runtime is not refined by `CommitteeElectionRefinement` (pure control flow only). |
| Row 1: single-tier 5/9 guard / honest-majority guard | Guard-dependent arithmetic for a given tier (`9f < 5n` or `2f < n`); no unconditional global bound | A1–A6 | **Survives as guard-dependent arithmetic; not a deployment/global guarantee** | The theorems derive conclusions from stated hypotheses; they do not instantiate a committee assignment or bound a deployed Byzantine fraction. |
| Row 17: `fractionSafe` composition | `fractionSafe t := 2·byzantineLeaves < totalLeaves` composes over nonempty children; `hierarchical_counterexample_safeButFractionUnsafe` | Any adversary | **Stands as a counting theorem; not a runtime computation** | The runtime does not compute `fractionSafe` and does not know which nodes are Byzantine. The theorem is about counts. |
| Row 17: probabilistic bound on the runtime `n > 2f+2` precondition | `multikrum_guard_failure_prob` / `_deployment_scale` bound the probability a committee violates the runtime precondition under i.i.d. Bernoulli assignment | A1, A2, A3, A4, A6 | **Survives as a model bound on the precondition; not connected to runtime randomness and not sufficient for selection safety** | The precondition is necessary, not sufficient; the bound's `p`/`K` is a model input, not the realized Byzantine fraction; the runtime assignment is a VRF approximation. Exp 3A1 shows the precondition passing with 3 Byzantine and `f=1`. |

---

## 3. Attacks found (F1–F6), non-attack claims (D1–D2), and ruled out (R1–R8)

### F1 — Candidate-list control / Sybil-only committee → Byzantine-only aggregate

**Attack or non-attack:** attack (runtime-level). Requires A3 and/or A4 plus
control of the candidate source (or ability to enroll sybils and have the
source include them). No honest cooperation and no grinding are needed for the
sybil-only variant.

**Precise sequence / parameters:** build 5 sybil VRF keys and a beacon signed by
a trusted test key; pass a candidate list containing only the 5 sybils with
`targetSize=5`; call the real `hbft.ElectCommittee`. Then give each selected
node a Byzantine gradient (≈ `[10,10]` with jitter) and call the real
`internal.MultiKrumAggregate` with the default 0.33 tolerance (`f=1` at `n=5`).

**Result (empirical, Exp 1A/1C):**
- Candidate list = 5 sybils only → `err=<nil>`, selected
  `[sybil-00 … sybil-04]`, `sybils_in_committee=5/5`, valid root
  `195f9f1a…9efc77`.
- 5 Byzantine gradients, `f=1`, `n=5` → `err=<nil>`, selected `[0 4]`,
  aggregate `[+9.9750,+10.0000]`. The round passes quorum and the
  configured-`f` guard; the published aggregate is entirely attacker-chosen.

**Why it breaks the claim / why outside assumptions:** the election's fail-closed
checks verify beacon/proof/epoch/duplicate validity, not admission honesty or
one-entity-per-NodeID. The aggregation guard checks `n > 2f+2` and the
configured `f`, not the actual Byzantine count. With a Byzantine-only committee
there is no honest gradient to compare against, and the runtime has no actual-count
or separation check. This is outside the documented assumptions
(`docs/COMMITTEE_SECURITY_ASSUMPTIONS.md` §2: one `NodeID` = one voter;
candidate set is the intended set; TPM/stake binding is absent). It is not a
counterexample to row 48's hypergeometric inequality (the committee is not a
uniform c-subset of the intended population) or to row 19's theorem (the
Byzantine set is not separated from an honest set, and there is no honest set).

**Prerequisites:** adversary controls the candidate source/admission (A3) or can
enroll sybils that the source admits without cost (A4); a trusted beacon or a
beacon the adversary can supply; the aggregation tier uses the committee-bounded
path with the configured 0.33 tolerance. If admission is honest and the candidate
list is fixed, F1 reduces to F2 (padding/grinding) or is not available.

**Affected rows:** 51 primarily; 1/17/48 only if their text is read as a runtime
guarantee (it is not, per the matrix Notes). Row 51's "fail-closed" must be
read as cryptographic/configured-precondition fail-closed, not admission-aware.

**Demotion text (proposed):** row 51: "Fail-closed means the election rejects
invalid beacons/proofs/epochs/duplicates and under-quorum input, and aggregation
skips when the configured `f` precondition or quorum is unmet. It is not
admission-aware: an adversary controlling the candidate source, or enrolling
costless sybils, can obtain a valid Byzantine-only or Byzantine-majority
committee, and the runtime cannot detect it. One key per `NodeID` is not one
entity per `NodeID`."

**Falsification test:** input = 5 sybil candidates, target 5, valid beacon, then
5 Byzantine gradients, `f=1`; assertion = `ElectCommittee` returns an error or
the selected set contains an honest NodeID, and the aggregate equals the honest
mean; expected result = neither (Exp 1A/1C: valid 5/5 sybil committee,
aggregate `[9.975,10.0]`). For row 19, the same input violates the theorem's
honest-set/separation hypotheses, so it is not a counterexample to the theorem.

---

### F2 — Sybil padding + beacon grinding/retry → Byzantine-majority committee → aggregate

**Attack or non-attack:** attack (runtime-level) under the precondition that the
adversary can obtain fresh candidate proofs per trial (beacon authority plus
epoch retry/re-submission) or controls the candidate list. Without fresh honest
proofs, only the sybil-only/list-control variant (F1) or the fixed-beacon
distribution applies.

**Precise sequence / parameters:** pool of `H` honest + `B` sybil candidates,
`targetSize=5`, threshold `≥3` sybils for a Byzantine majority. For each trial,
draw a fresh 32-byte beacon, sign it, compute fresh VRF proofs for all
candidates, run the real `ElectCommittee`, and count sybils. Repeat `R=200`.
Then take the first trial with `≥3` sybils, assign colluding gradients
(`[5.0+0.1i, 5.0]`) to sybils and near-zero gradients to honest nodes, and run
the real `MultiKrumAggregate` with `f=1`, `n=5`.

**Result (empirical, Exp 2/2b):**

| H | B | N | P(≥3 sybils) | mean sybils | trials to ≥3 | P(success \| R=20) | P(success \| R=200) |
|---|---:|---:|---:|---:|---:|---:|---:|
| 10 | 2 | 12 | 0.0000 | 0.81 | ∞ | 0.0000 | 0.0000 |
| 10 | 5 | 15 | 0.1450 | 1.61 | 6.9 | 0.9564 | 1.0000 |
| 10 | 10 | 20 | 0.5300 | 2.60 | 1.9 | 1.0000 | 1.0000 |
| 10 | 15 | 25 | 0.6950 | 3.03 | 1.4 | 1.0000 | 1.0000 |
| 10 | 20 | 30 | 0.8050 | 3.35 | 1.2 | 1.0000 | 1.0000 |
| 10 | 30 | 40 | 0.9250 | 3.77 | 1.1 | 1.0000 | 1.0000 |
| 20 | 2 | 22 | 0.0000 | 0.37 | ∞ | 0.0000 | 0.0000 |
| 20 | 5 | 25 | 0.0550 | 1.00 | 18.2 | 0.6774 | 1.0000 |
| 20 | 10 | 30 | 0.1850 | 1.68 | 5.4 | 0.9833 | 1.0000 |
| 20 | 15 | 35 | 0.3550 | 2.18 | 2.8 | 0.9998 | 1.0000 |
| 20 | 20 | 40 | 0.4600 | 2.44 | 2.2 | 1.0000 | 1.0000 |
| 20 | 30 | 50 | 0.6400 | 2.88 | 1.6 | 1.0000 | 1.0000 |

Exp 2b: with `H=10, B=10`, the first trial with `≥3` sybils is trial 0:
committee `[honest-001, honest-007, sybil-001, sybil-005, sybil-008]`,
3 sybils; `f=1` aggregation selects `[3 2]` (the two sybils) and publishes
`[+5.2500,+5.0000]`, dominated by the colluding sybils, while passing quorum
and the configured-`f` guard.

**Why it breaks the claim / why outside assumptions:** the committee is selected
by a deterministic function of `(epoch, beacon, candidates, domain)`. If the
adversary controls the beacon or can retry the epoch before lock, it can choose
the input; the VRF makes each trial verifiable, not unpredictable. The
hypergeometric model in row 48 assumes a uniform `c`-subset independent of the
adversary; grinding/padding violates that premise. The runtime has no
commit-reveal, lock-ordering, threshold/public beacon, or beacon-agreement
check (`COMMITTEE_SECURITY_ASSUMPTIONS.md` §3.3, §4). The row 19 theorem does
not apply: the selected Byzantine count (3) exceeds the configured `f=1`, and
the colluding sybils are far from the honest gradients (a different violation
from F4). The attack is a runtime/model-application break, not a numeric
counterexample to the Lean hypergeometric inequality.

**Prerequisites:** beacon authority or retry/re-submission capability (A2/A3);
a candidate pool containing sybils (A4) or full list control (A3); target 5 and
a Byzantine-majority threshold of 3; a configured `f` below the realized count
(0.33 → `f=1` at `n=5`). If honest participants refuse to resubmit and the
candidate list is honest, the fixed-beacon distribution applies and the
adversary needs list control or a large enough sybil fraction to win by chance.

**Affected rows:** 51 primarily; 1/17/48 as runtime/model-application claims
(the static models are not falsified). Row 48's uniform-subset premise is
violated; row 19's exactly-`f`/separation hypotheses are violated by the 3-sybil
committee; row 1/17's i.i.d. Bernoulli model is violated by the adaptive
selection.

**Demotion text (proposed):** row 51: "VRF sortition is a verifiable
pseudorandom approximation, not grinding-resistant. The epoch/beacon must be
locked before candidate proofs/commitments, or a threshold/public beacon with
unbiasable output and a beacon-agreement rule is required. The runtime has no
commit-reveal, lock state, or beacon-agreement check; an adversary with beacon
authority and a retry/re-submission path can grind the committee." Row 48:
"the hypergeometric model assumes a uniform `c`-subset independent of the
adversary; grinding/padding/adaptive selection violates that premise, so the
bound is not a bound on a grinded or padded committee."

**Falsification test:** input = 10 honest + 10 sybil, target 5, `R=20` fresh
beacons with fresh proofs; assertion = no trial yields ≥3 sybils, or the
aggregate equals the honest mean; expected = false (Exp 2b: trial 0, 3 sybils,
aggregate `[5.25,5.0]`). For row 48, the same input is a model-mismatch test:
the uniform-subset premise fails; the bound itself is not numerically violated.

---

### F3 — Byzantine count exceeds configured `f` → Multi-Krum selects Byzantine, guard passes

**Attack or non-attack:** attack (runtime-level) via A1/A3/A4 + A6. The Lean
theorem is outside its hypotheses (realized count > `f`).

**Precise sequence / parameters:** 5-node committee with 3 Byzantine gradients
far from the honest cluster, `f=1` (default 0.33 at `n=5`), `n=5 > 2·1+2=4`;
run the real `MultiKrumAggregate`. Control cases with `f=3` (where
`5 > 2·3+2` is false) must reject.

**Result (empirical, Exp 3A1/A2, Exp 1C, Exp 2b):**
- A1: 3 Byzantine far, `f=1` → selected `[0 1]` (both Byzantine), aggregate
  `[+5.0500,+4.9500]`, honest-only mean `[0,0.1750]`, deviation `6.950045`.
  The three Byzantine are mutually tight (scores `0.04, 0.10, 0.10`) while the
  honest scores are `47.09, 49.54`, so with `f=1` the tight Byzantine cluster
  looks like an honest cluster.
- A2: same, `f=3` → rejected (`5 > 2·3+2` false). The guard works when `f` is
  high enough.
- Exp 1C: 5 Byzantine, `f=1` → selected `[0 4]`, aggregate
  `[+9.9750,+10.0000]`.
- Exp 2b: 3 sybil + 2 honest, `f=1` → selected `[3 2]`, aggregate
  `[+5.2500,+5.0000]`.

**Why it breaks the claim / why outside assumptions:** `MultiKrumSelect` requires
`n > 2f+2` and assumes at most `f` Byzantine; the handler computes the
configured `f` from `ByzantineToleranceFrac·n`, decrements until the precondition
holds, and **rejects** (never silently weakens) if the configured `f` cannot
satisfy it. It does not know or check the actual Byzantine count. Row 19's theorem
assumes the complement/`f` count; A6 violates it. Row 17's probabilistic bound is
a bound on the probability of violating the *precondition*, not a bound on the
actual count or on selection safety once the count exceeds `f`. The runtime's
`n > 2f+2` is necessary, not sufficient.

**Prerequisites:** actual Byzantine count > `f`; `n > 2f+2`; the tier uses the
configured tolerance (0.33 in tests; the zero value would be `f=0`, even weaker);
no actual-count/attestation check. If `f` is configured at or above the actual
count, the guard/rejection behavior is the intended fail-closed path (A2).

**Affected rows:** 51 primarily; 17 (precondition vs selection safety), 19
(exactly-`f` hypothesis), 1 (single-tier guard is for a given tier, not the
realized count).

**Demotion text (proposed):** row 17: "`multikrum_guard_failure_prob` bounds the
probability that a committee violates the runtime's `n > 2f+2` precondition under
the stated i.i.d. model. The precondition is necessary, not sufficient: it does
not bound the realized Byzantine fraction, and the runtime's guard checks `n`
and the configured `f`, not the actual count. A committee with more than `f`
Byzantine members can pass the guard and Multi-Krum can select them." Row 19:
"the theorem assumes the honest set has `n−f` members and the Byzantine set is
contained in the complement of size `f`; a realized count greater than `f` is
outside the theorem."

**Falsification test:** input = Exp 3A1 (3 Byzantine far, `f=1`, `n=5`);
assertion = no Byzantine in the selected set or the aggregate equals the
honest-only mean; expected = false (2 Byzantine selected, deviation `6.950045`).
For the Lean theorem, the input violates the complement/`f` hypothesis, so it is
not a counterexample; a counterexample would need all hypotheses including the
count, which the theorem rules out.

---

### F4 — Byzantine gradients inside the honest cluster (exactly `f`) → selected

**Attack or non-attack:** attack (runtime-level) via A5. The Lean theorem is
outside its `hsep` hypothesis; this is the clean isolation of the separation
assumption because the count is exactly `f`.

**Precise sequence / parameters:** `n=7`, `f=2` (default 0.33 at `n=7`), 2
Byzantine gradients at `[0.02,0.00]` and `[-0.01,0.03]`, 5 honest gradients in
a small ball around 0 (`[0.10,0.20]`, `[-0.10,0.15]`, `[0.05,-0.10]`,
`[-0.05,-0.05]`, `[0.00,0.12]`). Run the real `MultiKrumAggregate` with `f=2`.
Control E: the same count with the 2 Byzantine far at `[6.0,6.0]`/`[6.1,5.9]`.

**Result (empirical, Exp 3D/E):**
- D (inside cluster, exactly `f=2`): selected `[1 0 5]` — both Byzantine and
  honest 5; aggregate `[-0.0133,-0.0067]`; honest-only mean
  `[0.0000,0.0640]`; deviation `0.071914`. The Byzantine scores are
  `0.0201, 0.0180`, below the honest scores `0.0999 … 0.0339`.
- E (far, exactly `f=2`, separation holds): selected `[6 5 3]` — 0 Byzantine;
  aggregate `[-0.0500,+0.0733]` (the mean of the 3 selected honest, not all 5
  honest; the deviation from the all-honest mean is subset-selection effect, not
  Byzantine contamination).

**Why it breaks the claim / why outside assumptions:** row 19's `hsep` requires
every Byzantine–honest distance `≥ D²`; inside the cluster that fails. The
theorem's conclusion is conditional on `hsep` and the strict inequality. The
runtime has no separation/`D` parameter and no clustering check; it simply
selects the lowest Krum scores, and a Byzantine gradient inside the honest
cluster has a low score. This is the precise sense in which "strong adversary
can place gradients inside the honest cluster" defeats the theorem's
hypothesis, not the theorem itself. Exp 3E is the control that the count and
separation together are what the theorem needs; Exp 3B1 (3 Byzantine inside,
`f=2`) confounds count and separation and is not used as the isolation.

**Prerequisites:** Byzantine gradients within `< D` of honest gradients; the
adversary can coordinate (A5); the runtime's `f` equals the Byzantine count (or
is larger) so the count hypothesis is not the operative failure. If the count
also exceeds `f`, F3 applies; the clean case is exactly `f`.

**Affected rows:** 19 primarily (`hsep`); 51 (runtime has no separation check);
1/17 only as precondition context, not selection.

**Demotion text (proposed):** row 19: "Separation is an explicit assumption,
not something the protocol enforces. The theorem says what the guard buys under
the model; a Byzantine gradient inside the honest cluster violates `hsep` and is
outside the theorem. The runtime's Multi-Krum has no `D`/separation parameter
and will select such gradients (empirical Exp 3D)." Row 51: "Runtime #664 uses
the same Multi-Krum path but does not instantiate the clustering/separation
model; it does not enforce separation."

**Falsification test:** input = Exp 3D; assertion = the selected set contains no
Byzantine or the aggregate equals the honest-only mean; expected = false
(both Byzantine selected, deviation `0.071914`). For the Lean theorem, the
input violates `hsep`, so it is not a counterexample; with `hsep` and the
strict inequality holding (Exp 3E), the theorem proves no Byzantine minimizer.

---

### F5 — Exact Krum score ties + index tie-break → Byzantine selected over honest

**Attack or non-attack:** attack (runtime-level) for exact float ties; not a
practical attack for SHA-256 committee-score collisions under standard
assumptions. The Lean theorem's strict inequality excludes ties.

**Precise sequence / parameters:** search grid configurations with `n=6`,
`f=1`, `m=3`, one Byzantine at index 0 and five honest on a `{-3,…,3}²` grid.
Find a case where the Byzantine is selected, an honest with the same score is
not, and the Byzantine index is lower. The Go selector breaks exact score ties
by ascending index (`internal/multikrum.go:156-161`); the committee selector
breaks score ties by ascending NodeID (`internal/hbft/committee_election.go:385-390`).

**Result (empirical, Exp 4; 5 hits):** e.g. HIT 1:
`[0,-2]` Byzantine score 7, `[0,0]` honest score 7, selected `[2 5 0]` —
the Byzantine beats the honest at equal score 7. HIT 2: Byzantine score 14,
honest `[0,0]` score 14, selected `[1 0 3]`. Five hits in 64 grid
configurations (search cap 300,000; the small symmetric grid produces ties
quickly). These are exact float equalities constructed by symmetry/grid,
not hash collisions.

**Why it breaks the claim / why outside assumptions:** the Go selector's
tie-break is index/submission order, which the adversary can influence by
submitting early; the Lean theorem assumes a strict score inequality, so a tie
is outside its hypothesis. The committee election's score is a SHA-256 digest;
an exact tie there requires a collision (2^128 generic), which is not
demonstrated and is outside standard assumptions. F5 is therefore a runtime
tie-breaking weakness for constructible Multi-Krum ties, not a proof break for
row 19 and not a practical SHA-256 attack.

**Prerequisites:** exact float equality (constructible by symmetry/low-dimensional
grid), control of the index/submission order, and the tied honest lying at the
selection boundary. If the tie is not at the boundary, both may be selected and
there is no effect. The Lean theorem excludes ties by strict inequality.

**Affected rows:** 19 (strict inequality), 51 (index tie-break not covered by
the theorem); row 48 not directly.

**Demotion text (proposed):** row 19: "The conclusion is for strict score
separation. Exact ties are outside the hypothesis; the Go selector breaks them
by ascending index, which the theorem does not cover." Row 51: "Selection is
deterministic with lexicographic/index tie-breaking; this is not a cryptographic
sortition, and an adversary who can force an exact tie and control the index
can win it. The Lean theorem assumes strict separation."

**Falsification test:** input = Exp 4 HIT 1; assertion = the selected set
contains the honest `[0,0]` and not the Byzantine `[0,-2]`, or the selection is
invariant to swapping their indices; expected = false (Byzantine selected,
honest displaced). For the committee election, a SHA-256 collision test would
assert two different candidates with the same 32-byte score; expected infeasible
under the standard assumption (not a practical counterexample).

---

### F6 — Same-epoch signer equivocation → two valid beacons, both accepted

**Attack or non-attack:** attack only against the trusted beacon signing
authority/provider (A8/A3), not a third-party forgery. The runtime has no
beacon-agreement/equivocation check.

**Precise sequence / parameters:** one trusted Ed25519 signer; two distinct
randomness values for epoch 1; sign both with the trusted key; call the real
`ElectCommittee` for each with the same candidates; compare roots.

**Result (empirical, Exp 5C):** both beacons return `err=<nil>` with different
committee roots (`7c366565…419` vs `3a775af0…6979`). The runtime accepts both;
it has no rule pinning one beacon per epoch or detecting signer equivocation.

**Why it breaks the claim / why outside assumptions:** the beacon is a signed
token, not an agreed value. `StaticBeaconProvider` verifies the signer and
signature but does not implement threshold/agreement or equivocation detection;
the runtime trusts the configured signer set. This is the documented "beacon
signer set is honest, independent, non-equivocating (not a single-key trust
anchor)" assumption (`COMMITTEE_SECURITY_ASSUMPTIONS.md` §8). It is a trust
assumption, not a break of the Lean arithmetic; row 48's uniform-sampling
premise assumes one fixed beacon, which equivocation violates.

**Prerequisites:** compromise/control of the trusted signing key or the beacon
provider, or a Byzantine orchestrator that can choose among validly signed
beacons (A3/A8). Without that, no third-party attack.

**Affected rows:** 51 (beacon hardness residual), 48 (uniform-single-beacon
premise), 1/17 (runtime assignment context only).

**Demotion text (proposed):** row 51: "The runtime rejects cross-epoch replay
and unsigned retiming, but does not detect same-epoch signer equivocation or
provider/operator choice among validly signed beacons. A threshold/agreement
beacon or a pinned single beacon is required; the current trust anchor is a
configured signer set."

**Falsification test:** input = two validly signed same-epoch beacons with
different randomness; assertion = the runtime rejects the second or requires
agreement; expected = false (both accepted, different roots; Exp 5C). For
cross-epoch replay/retime, input = epoch-1 beacon for epoch 2 / retimed
`IssuedAtUnix` without re-signature; assertion = accepted; expected = false
(both rejected; Exp 5A/B).

---

### D1 — Deterministic hierarchical composition disproof (rows 1/17)

**Attack or non-attack:** non-attack. This is a finite machine-checked
counterexample to a proposed deterministic theorem, not an adversary strategy.
No adversary can make the deterministic composition claim true; the counterexample
is independent of any adversary model.

**Precise argument.** `hierarchical_composition_counterexample` in
`proofs/LeanFormalization/Theorem1BFT.lean` (compiled, exit 0) uses: root =
`[A,B]`; A = `[honest, honest, Byzantine]` (3 leaves, 1 Byzantine, credited
weight 2, locally safe because `2*2 > 3`); B = `[Byzantine, Byzantine]`
(2 leaves, 2 Byzantine, credited 0, not safe); root credited weight 3 of 5, so
`HTree.safe` holds at the root while the actual Byzantine fraction is 3/5 = 60%.
The mechanism is `HTree.safeLeafWeight`: a child that passes its local guard is
credited its **full** leaf weight, discarding its internal Byzantine count; a
child that fails is credited 0. The corrected predicate
`fractionSafe t := 2*t.byzantineLeaves < t.totalLeaves` uses actual counts and
composes (`fractionSafe_node_of_forall`);
`hierarchical_counterexample_safeButFractionUnsafe` restates the tree.

**Why it breaks the claim / why outside assumptions.** It breaks the proposed
deterministic composition theorem, not any adversary claim. The runtime does not
implement the credited-weight hierarchical composition: production aggregation is
flat Multi-Krum, and #664 is one-tier committee-bounded aggregation with a skip,
not a two-tier tree with `HTree.safe` bookkeeping. The Lean trace validator
replays the credited-weight rule for bookkeeping, but that is not a resilience
claim. If a future runtime implements `HTree.safe`, the tree is a concrete
falsification test; if it implements `fractionSafe`, the composition theorem
applies.

**Prerequisites:** a hierarchical tier with the credited-weight accounting rule
and local honest-majority guards; no adversary capability beyond the Byzantine
leaves already in the finite tree.

**Affected rows:** 1 and 17 (the disproof and the corrected `fractionSafe`);
not 51 (the runtime does not implement the rule).

**Demotion text (proposed):** row 1/17: "The deterministic credited-weight
composition is disproved by the machine-checked tree; `fractionSafe` composes
over counts. The runtime does not implement the credited-weight rule (#664 is
one-tier), so this is a specification-level result, not a runtime attack."

**Falsification test:** input = the two-child tree; assertion = `Root.safe` holds
and `2*Root.byzantineLeaves < Root.totalLeaves`; expected = the first holds and
the second is false (Lean theorem, compiled). For a runtime hierarchical claim:
implement the credited-weight accounting and assert global Byzantine fraction
< 1/2 when every local guard passes; expected = false (60%).

### D2 — Hypergeometric Chernoff bound for uniform without-replacement sampling (row 48)

**Attack or non-attack:** non-attack on the inequality; model-mismatch for
adaptive/grinding/padding. The Lean theorem is proved and compiles; no adversary
produces a numeric counterexample.

**Precise statement.** `hypergeometricTail_le_chernoff`: for `z ≥ 1`, `K ≤ N`,
`c ≤ N`, `N > 0`, the probability that a uniformly drawn `c`-subset contains at
least `k` of the `K` marked elements is `≤ (1 − K/N + (K/N)z)^c / z^k`.
`hypergeometric_biased_union_bound` instantiates the union bound
`1 − ∏(1−tail) ≤ T·chernoffBoundZ c k (K/N) z`.
`hypergeometric_iid_understates` is the machine-checked control that the i.i.d.
substitution is load-bearing (at N=10, K=4, c=5, k=3 the without-replacement
point mass 5/21 exceeds the Bernoulli 144/625).

**Why it breaks the claim / why outside assumptions.** The bound is a statement
about a uniform c-subset of a fixed population with fixed K. Adaptive corruption
(A1), grinding/retry (A2), a Byzantine orchestrator (A3), and Sybil padding (A4)
change the selection distribution or the effective K; the runtime does not know
K. Those attacks are outside the model, not counterexamples to the inequality.
The runtime's VRF sortition is not a Lean instantiation of the uniform draw
(row 51), so the bound is not a runtime guarantee.

**Prerequisites:** a uniform c-subset draw, fixed K, and the theorem's side
conditions. If the committee is adversary-chosen, the model does not apply; if
K changes after the draw, the bound's premise is stale.

**Affected rows:** 48 primarily; 1/17 only as context (row 1 points to row 48
for the hypergeometric bound). Not 51 as a runtime guarantee.

**Demotion text (proposed):** row 48: "The bound is proved for the static
uniform c-subset model with fixed K. It is not a bound on a runtime committee
chosen adaptively, grinded, padded, or equivocated, and the runtime does not know
the true K; those are model mismatches, not numerical violations."

**Falsification test:** input = a fixed-beacon election with 10 honest + 10 sybil,
target 5, selecting 5 sybils; assertion = the committee is a uniform c-subset
under the nominal K or the hypergeometric bound applies to the realized selection;
expected = false (the selection is adversary-determined; the bound's premise
fails). For the Lean theorem, a numeric counterexample to the inequality would
be required; none exists (proved/compiled).

### R1–R8: ruled out or outside the stated assumptions

| ID | Item | Status | Evidence / reason |
|---|---|---|---|
| R1 | Cross-epoch beacon replay (epoch-1 beacon for epoch 2) | Rejected | Exp 5A: `beacon epoch 1 != election epoch 2`. Epoch binding in `ElectCommittee` (`committee_election.go:160-162`). |
| R2 | Unsigned retime (`IssuedAtUnix` changed without re-signature) | Rejected | Exp 5B: `beacon signature verification failed`; the signed message includes the time when nonzero (`verifySignedBeacon`, `beaconMessageWithTime`). |
| R3 | SHA-256 collision for committee-score ties | Not demonstrated; infeasible under standard assumptions | 2^128 generic birthday; no practical construction. Not a counterexample to any claim. |
| R4 | Hypergeometric Chernoff inequality (row 48) | Not violated; proved for the static uniform model | `HypergeometricCommittee.lean` compiles; `hypergeometricTail_le_chernoff` and `hypergeometric_biased_union_bound` present. A1/A2/A4 attacks are model-mismatch (non-uniform/adaptive selection), not numeric counterexamples. |
| R5 | Multi-Krum selection theorem (row 19) | Not violated; proved under exactly-`f`/separation/strict inequality | `krum_selection_safe` statement read; Exp 3D violates `hsep`, Exp 3A1 violates the count, Exp 3E satisfies the separation control and selects 0 Byzantine. No counterexample with all hypotheses. |
| R6 | Deterministic hierarchical composition disproof (rows 1/17) | Stands; machine-checked | `Theorem1BFT.lean` compiles; `hierarchical_composition_counterexample` is a finite counterexample. No adversary can reverse it. The runtime does not implement the credited-weight hierarchical composition. |
| R7 | Skip abuse as an integrity attack | Not possible; liveness DoS only (code-level) | `committeeGradients` skips when `len(kept) < targetSize`; `aggregateCommittee` rejects when the configured `f` cannot satisfy `n > 2f+2`; no mean fallback on that path. A coalition can withhold/equivocate to force skips (liveness), but the round does not publish a malicious aggregate. Not simulated end-to-end; code-level argument. |
| R8 | VRF library/domain-separation break | Not demonstrated; trust/hardness gap | Domain separation `epoch || beacon_hash || domain`; beacon hash binds epoch/randomness/signer/time; RFC 9381 suite 0x04 via `github.com/tmc/vrf`. No concrete break found. The VRF-to-Go refinement gap remains a claim-integrity issue, not an adversary break. |

---

## 4. Simulation results (empirical, not proofs)

Command:

```
cd /c/Users/rwill/Sovereign-Mohawk-Proto
go run ./scratch/adversarial_2026-12-23 > scratch/adversarial_2026-12-23/output.txt 2>&1
```

Full output: `scratch/adversarial_2026-12-23/output.txt`. The program uses the
unmodified `internal/hbft` and `internal` packages. It is deterministic given
the fixed seeds/labels; the grind loop's 200 trials per cell are a Monte Carlo
estimate, not a proof.

### 4.1 Experiment 1 — candidate-pool Sybil / end-to-end

| Case | Result |
|---|---|
| 1A: candidate list = 5 sybils, target 5 | `err=<nil>`; selected 5/5 sybils; root `195f9f1af5fa881d966eddfd9b601467deed24eee69ffbedda73f1491e9efc77` |
| 1B: 5 honest + 5 sybil, fixed beacon | `err=<nil>`; selected `[honest-01 honest-02 honest-04 sybil-00 sybil-04]`; 2/5 sybils (one sample) |
| 1C: 5-sybil committee + 5 Byzantine gradients, `f=1`, `n=5` | `err=<nil>`; selected `[0 4]`; aggregate `[+9.9750,+10.0000]`; all Byzantine |

1A/1C are the no-grinding, no-honest-participant chain. 1B shows a fixed-beacon
mixed pool can yield a minority-sybil committee (one sample; the distribution
is Exp 2).

### 4.2 Experiment 2 — padding + grinding (table reproduced in F2)

The table in §3 F2 is the full 12-cell result. Key readings: at `H=10, B=5`
(1/3 sybil), `P(≥3)=0.145`, expected ≈6.9 trials; at `H=10, B=10` (1/2),
`P=0.53`, ≈1.9 trials; at `H=20, B=5` (1/6 sybil), `P=0.055`, ≈18.2 trials.
With `R=20`, success is 0.9564 for `H=10,B=5`, 0.9833 for `H=20,B=10`,
0.9998 for `H=20,B=15`, and 1.0000 for `H=10,B≥10` and `H=20,B≥20`; the
hardest `B=5` cell (`H=20`) is 0.6774. With `R=200`, every `B ≥ 5` cell is
1.0000. This is a Monte Carlo estimate with fresh proofs for all candidates per
trial; it models the adversary obtaining fresh honest proofs per trial. If
honest participants refuse to resubmit, only the fixed-beacon/list-control
cases apply.

### 4.3 Experiment 2b — grind to a majority committee, then aggregate

First trial with ≥3 sybils: trial 0; committee
`[honest-001, honest-007, sybil-001, sybil-005, sybil-008]`; 3 sybils;
`f=1` selects `[3 2]` and publishes `[+5.2500,+5.0000]`, dominated by the two
selected colluding sybils, with quorum and the configured-`f` guard satisfied.

### 4.4 Experiment 3 — configured `f` vs actual Byzantine count / separation

| Case | n | f | Byzantine | Selected | Byzantine selected | Aggregate | Honest-only mean | Deviation |
|---|---:|---:|---:|---|---|---:|---:|---:|
| A1: 3 Byzantine far | 5 | 1 | 3 | `[0 1]` | 2 | `[+5.0500,+4.9500]` | `[0,0.1750]` | 6.950045 |
| A2: same, `f=3` | 5 | 3 | 3 | rejected | — | — | — | — |
| B1: 3 Byzantine inside, `f=2` | 7 | 2 | 3 | `[2 0 1]` | 3 | `[+0.0067,+0.0033]` | `[0,0.0500]` | 0.047140 |
| B2: same, `f=3` | 7 | 3 | 3 | rejected | — | — | — | — |
| C: 2 Byzantine far, 3 honest, `f=1` | 5 | 1 | 2 | `[3 2]` | 0 | `[0,0.1750]` | `[0.0167,0.1000]` | 0.076830 (subset mean) |
| D: 2 Byzantine inside, exactly `f=2` | 7 | 2 | 2 | `[1 0 5]` | 2 | `[-0.0133,-0.0067]` | `[0,0.0640]` | 0.071914 |
| E: 2 Byzantine far, exactly `f=2` | 7 | 2 | 2 | `[6 5 3]` | 0 | `[-0.0500,+0.0733]` | `[0,0.0640]` | 0.050864 (subset mean) |

A1 isolates the count failure (separation holds; 3 > `f=1`). D isolates the
separation failure (count is exactly 2 = `f`; inside the cluster). E is the
control where the count and separation hold and 0 Byzantine are selected; its
deviation is the mean of the 3 selected honest, not all 5, so it is not
Byzantine contamination. B1 confounds count and separation and is not used as
the isolation. C is the `f=1`, 2-Byzantine far control (0 Byzantine selected;
the deviation is the 2-of-3 honest subset mean).

### 4.5 Experiment 4 — exact ties / index tie-break

5 hits in 64 grid configurations (search cap 300,000). HIT 1 (reproduced):

```
[0] BYZ    [0 -2] score=7
[1] honest [0 0]  score=7
[2] honest [0 -1] score=3
[3] honest [-3 0] score=23
[4] honest [-3 2] score=35
[5] honest [1 -1] score=5
selected=[2 5 0]   # Byzantine 0 beats honest 1 at equal score 7
```

HIT 2: Byzantine score 14, honest `[0,0]` score 14, selected `[1 0 3]`.
The remaining hits are similar exact ties where the Byzantine index 0 wins the
boundary. These are constructible float ties, not SHA-256 collisions.

### 4.6 Experiment 5 — beacon replay / retime / equivocation

| Case | Result |
|---|---|
| A: epoch-1 beacon for epoch 2 | rejected: `beacon epoch 1 != election epoch 2` |
| B: `IssuedAtUnix` changed without re-signature | rejected: `beacon signature verification failed` |
| C: two validly signed same-epoch beacons | both accepted; roots `7c366565…419` and `3a775af0…6979` |

---

## 5. Residual list

| Residual | Status | Affected rows | What would close it |
|---|---|---|---|
| Adaptive corruption of committee participants | Open / outside static models | 1, 17, 19, 48, 51 | PMF-level adversary-vs-sampler game with a corruption budget and a selected-committee fraction bound; or a runtime assumption that the committee is fixed before corruption and the budget ≤ f |
| Grinding/retrying epoch, beacon, or VRF input before epoch lock | Open / no commit-reveal or lock in the election path | 1, 17, 48, 51 | Commit-reveal or lock-ordering state; threshold/public unbiasable beacon; beacon-agreement rule; VDF/delay if needed |
| Byzantine orchestrator choosing candidates/epochs/beacon authority | Open / trust assumption | 1, 17, 48, 51 | Explicit orchestrator trust model; admission policy; threshold beacon; view/agreement protocol; or a documented trust boundary |
| Beacon hardness / unpredictability / unbiasedness before lock | Assumption, not tested | 1, 17, 48, 51 | Public/threshold beacon; freshness/lock checks; unpredictability/unbiasedness analysis; signer-equocation detection |
| Same-epoch signer equivocation / provider choice | Open / no agreement check | 48, 51 | Threshold/agreement beacon; pinned single beacon; equivocation evidence |
| Sybil resistance without TPM/stake/identity binding | Assumption; not provided | 1, 17, 48, 51 | TPM/stake/identity binding with cost model, one-voter semantics, admission cap, revocation; the registry only prevents key sharing/equivocation per NodeID |
| Candidate-list control / admission honesty | Assumption / orchestrator trust | 1, 17, 48, 51 | Admission policy and audit; candidate-set integrity proof; or a trust boundary that excludes the orchestrator |
| Full selection safety without clustering/separation | Open / model-conditional | 19, 51 | Separation-aware runtime or a theorem without separation; robust aggregation with a placement model; actual Byzantine-count/attestation input |
| Exact score ties / index tie-break | Open runtime behavior | 19, 51 | Cryptographic tie-break (sortition) or a tie-aware theorem; explicit tie policy; SHA-256 collision resistance for election scores |
| Skip abuse / liveness DoS | Code-level risk, not simulated | 1, 17, 51 | Liveness analysis/bounds; quota/retry policy; monitoring; proof that skip-stacking cannot stall indefinitely under the fault model |
| Configured `f` below the actual Byzantine fraction / misconfiguration | Open / deployment assumption | 17, 19, 51 | Actual Byzantine-count or attestation input; stronger configured bound; admission/identity limits; deployment configuration checks |
| VRF-to-Go refinement gap / library trust | Open / acknowledged gap | 51, 48, 1/17 (context) | Lean refinement of the Go VRF/beacon path or an explicit trust assumption; RFC 9381/library review; domain-separation test suite |
| Hypergeometric tail bound for the runtime assignment | Proved for the static uniform model; not the runtime | 48, 1/17 (context) | A PMF-level model connecting the runtime assignment to the uniform draw, or a runtime-specific bound; the matrix/row text should be updated to reflect the Dec 22 Lean proof |
| Matrix lag: rows 1/48 Notes say the hypergeometric tail bound is not formalized / consumes a supplied tail, while the Dec 22 Lean modules prove it | Documentation inconsistency (parent-owned) | 1, 48 | Amend rows 1/48 Notes/Status to state the bound is proved for the static uniform model and not the runtime; do not weaken the proved theorem |
| SHA-256/PRF and RFC 9381 library trust | Standard/trust assumption | 48, 51 | Standard cryptographic assumptions; library review/fuzzing; formal VRF/hash proofs if required |
| Honest-but-misconfigured deployment (A12) | Configuration residual | 17, 19, 51 | Deployment checks for `f`, target/quorum, candidate source, beacon provider; fail-closed on impossible configurations |

---

## 6. Strongest honest claim that remains

> **Lean (model-relative, as compiled):** For the stated models: (i) the
> single-tier guard arithmetic is guard-dependent, and the deterministic
> credited-weight hierarchical composition is false by a machine-checked
> finite counterexample; (ii) `fractionSafe` (`2·byzantineLeaves < totalLeaves`)
> composes over nonempty children, while the credited-weight `HTree.safe` does
> not; (iii) the hypergeometric Chernoff bound holds for a uniformly drawn
> `c`-subset of a fixed population with fixed `K`, and the union bound follows,
> but only for that static sampling model; (iv) Krum selection safety holds when
> the honest set has `n−f` members, the Byzantine set is contained in the
> complement of size `f`, `n > 2f+2`, honest-honest distances are `≤ 4r²`,
> Byzantine-honest distances are `≥ D²`, and the strict score inequality holds.
> These are theorems about the models, not about the Go runtime, a deployed
> committee, adaptive corruption, grinding, or a Byzantine orchestrator.
>
> **Runtime (empirical integration, not a Lean refinement):** The Go election
> rejects cryptographically invalid beacons/proofs/epochs/duplicates and
> under-quorum input, and has no silent fallback. The committee-bounded
> aggregation path uses only elected NodeIDs with one authenticated gradient
> per NodeID, skips when the configured `f` precondition or quorum is unmet, and
> its constructor fails closed without a key registry. Identity binding prevents
> key sharing/equivocation/duplicates per NodeID. It does **not** detect a
> Byzantine-majority committee, a separation violation, admission Sybil padding,
> same-epoch signer equivocation, or a configured `f` below the realized
> Byzantine fraction, and it provides no liveness guarantee against skip-stacking.

**What would falsify this:**

- For the Lean theorems: a counterexample to a proved declaration (none exists
  within the models; the declarations compile), or a demonstration that a
  hypothesis is unsatisfiable/irrelevant (not the case here). An application
  claim would be falsified by a deployed counterexample: a committee with
  Byzantine fraction > `f` passing the runtime guard and Multi-Krum selecting a
  Byzantine gradient (Exp 3A1/1C/2b); a Byzantine-inside-cluster selection with
  exactly `f` (Exp 3D); a Sybil/grinding committee and attacker-dominated
  aggregate (Exp 1A/1C/2b); an accepted same-epoch equivocating beacon
  (Exp 5C); an index-dependent tie outcome (Exp 4).
- For row 48's model: a numeric counterexample to
  `hypergeometricTail_le_chernoff` (none; it is proved), or a runtime committee
  that is not a uniform `c`-subset under the nominal `K` (Exp 1A/2), which
  falsifies the application, not the theorem.
- For row 51's fail-closed claim: any accepted input that the claim's
  "invalid/under-quorum/precondition" wording excludes. Exp 1A/1C/2b/3A1/3D/5C
  are exactly such inputs for the broad reading; they are not inputs for the
  narrow cryptographic/configured-precondition reading.

No new Lean proof or machine-checked counterexample was produced by this work.
The Lean artifacts cited were already in the tree and were recompiled (exit 0);
the Go results are empirical demonstrations with the real code, not proofs.

---

## 7. Demotion wording for rows 1/17/19/48/51 (parent-owned; not applied)

**Row 1 — add/repair (the disproof and single-tier guard stand; the model
labels must not be read as runtime guarantees):**

> Keep `hierarchical_composition_counterexample` and the single-tier guard
> arithmetic. Add: "The Chernoff repair is a model result under i.i.d. Bernoulli
> committee labels with a fixed `p`; it does not cover adaptive corruption,
> grinding/retry before epoch lock, a Byzantine orchestrator, or a runtime
> assignment that is a VRF approximation. The deterministic composition
> disproof is a finite counterexample to the credited-weight accounting rule,
> not a statement about the Go runtime, which does not implement hierarchical
> composition. No hypergeometric Chernoff bound is attributed to row 1; row 48
> proves one for the static uniform `c`-subset model (see the row 48 update
> below)."

**Row 17 — add:**

> "`fractionSafe` composes over counts; the credited-weight `HTree.safe` does
> not, and the counterexample shows why. The probabilistic bound is on the
> probability that a committee violates the runtime's `n > 2f+2` precondition
> under the stated i.i.d. Bernoulli assignment. The precondition is necessary,
> not sufficient: it does not bound the realized Byzantine fraction, and the
> runtime's guard checks `n` and the configured `f`, not the actual count. A
> committee with more than `f` Byzantine members can pass the guard and
> Multi-Krum can select them (empirical scratch Exp 3A1). The runtime does not
> compute `fractionSafe` and does not know which nodes are Byzantine."

**Row 19 — add:**

> "Selection safety is conditional on the explicit `Far`/separation model:
> honest set `n−f`, Byzantine set contained in the complement of size `f`,
> `n > 2f+2`, honest-honest `≤ 4r²`, Byzantine-honest `≥ D²`, and the strict
> inequality. Separation is an assumption, not enforced by the runtime. A
> Byzantine gradient inside the honest cluster violates `hsep` and is outside
> the theorem; the runtime will select it (empirical Exp 3D). A realized Byzantine
> count greater than `f` violates the complement/`f` hypothesis (Exp 3A1). Exact
> score ties violate the strict inequality; the Go selector breaks them by
> index, which the theorem does not cover (Exp 4). The runtime election provides
> committee assignment only as an empirical VRF approximation; this row is not
> about the deployed assignment."

**Row 48 — replace the stale "not formalized / supplied tail" text with (the
Dec 22 Lean modules prove the bound; the matrix Notes dated 2026-12-13 predate
them):**

> "The hypergeometric sampler is formalized (`HypergeometricCommittee.lean`:
> mass sums to 1, tail is a probability/antitone, and `hypergeometricTail_le_chernoff`
> derives `(1−K/N+(K/N)z)^c/z^k` for `z ≥ 1`, `K ≤ N`, `c ≤ N`, `N > 0`);
> `CommitteeSelection.hypergeometric_biased_union_bound` instantiates the union
> bound with it. The bound is proved for the static uniform `c`-subset model
> with fixed `K`. It is **not** a bound on a runtime committee whose membership
> is chosen adaptively, grinded, padded, or signer-equivocated, and the runtime
> does not know the true `K`; those cases are model mismatches, not numerical
> violations of the bound. `hypergeometric_iid_understates` remains the
> machine-checked control that the i.i.d. substitution is load-bearing."

**Row 51 — add:**

> "Empirically verified integration means: the election rejects cryptographically
> invalid beacons/proofs/epochs/duplicates and under-quorum input; aggregation
> uses only elected NodeIDs with one authenticated gradient per NodeID; the
> configured-`f` precondition is enforced by rejection (never silent weakening);
> and constructors fail closed without a key registry. It is not admission-aware,
> Byzantine-detection, separation-aware, or liveness-guaranteed. An adversary
> controlling the candidate source or enrolling costless sybils can obtain a
> valid Byzantine-only/majority committee (Exp 1A/1C/2b); a realized Byzantine
> count above the configured `f` can pass the guard and be selected (Exp 3A1);
> a Byzantine-inside-cluster gradient with exactly `f` can be selected (Exp 3D);
> and same-epoch signer equivocation is accepted (Exp 5C). VRF sortition is a
> verifiable pseudorandom approximation, not grinding-resistant and not a
> cryptographic tie-break; the Go runtime is not refined by
> `CommitteeElectionRefinement` (pure control flow only), and the VRF-to-Go gap
> remains open."

---

## 8. Reproduction and file inventory

- Report: `docs/RESIDUAL_ADVERSARIAL_2026-12-23.md` (this file).
- Simulation: `scratch/adversarial_2026-12-23/main.go`;
  `scratch/adversarial_2026-12-23/output.txt` (full captured output).
- Commands:
  - `cd /c/Users/rwill/Sovereign-Mohawk-Proto && go run ./scratch/adversarial_2026-12-23`
  - `cd /c/Users/rwill/Sovereign-Mohawk-Proto/proofs && lake env lean LeanFormalization/HypergeometricCommittee.lean`
  - `cd /c/Users/rwill/Sovereign-Mohawk-Proto/proofs && lake env lean LeanFormalization/CommitteeSelection.lean`
  - `cd /c/Users/rwill/Sovereign-Mohawk-Proto/proofs && lake env lean LeanFormalization/Theorem1BFT.lean`
- No Lean/Go/matrix/CLAIM_TRANSITIONS/CLAIM_BOUNDARY edits; no commit/push.
- The scratch program is not a test file and is not run by `go test ./...`; it
  is a standalone reproducible reproducer. It imports internal packages, so it
  must be run from within the module (as shown).

### Known limitations of this analysis

- The Go simulation uses a test Ed25519 signer and synthetic VRF keys; it does
  not model real beacon availability, network partitions, or an honest
  participant's refusal to resubmit.
- The grind table's "fresh proofs for all candidates per trial" is an explicit
  capability assumption; without it, the fixed-beacon/list-control variants
  apply. The table is a Monte Carlo estimate, not a proof.
- F7 (skip abuse) is a code-level argument, not an end-to-end RPC liveness run.
- The Lean compile checks confirm the files still check; they do not add new
  proofs or re-run the full `lake build LeanFormalization` (the cited files
  were compiled individually with the existing build cache).
- The matrix rows were read, not edited; the row 1/48 Notes lag is reported for
  the parent to amend.


---

## 9. Post-integration status (2026-12-23)

The section 7 demotion wording was applied to matrix rows 19 and 51 as a
**Runtime adversarial residual** (experiments Exp 3D, 3A1, 1A/1C/2b, 5C), and
row 48 was updated to record the proved hypergeometric Chernoff bound and
union-bound instantiation plus the parameterization gap. Rows 1 and 17 retain
their existing model-only/empirical notes; the deterministic disproof stands
and is not an adversary claim. This report remains the authoritative attack and
demotion analysis; the matrix now cites the same experiments.

The only runtime source change in this integration is the `aggregateCommittee`
comment correction: the function rejects (with `aggregation_rejected`) when the
configured `f` cannot satisfy `n > 2f+2`; it does not cap `f` and has no mean
fallback. No behavior was changed. Verification: full Go suite PASS, Lean build
PASS, new-theorem axiom audit clean, and the committee-vector drift gate passes.
