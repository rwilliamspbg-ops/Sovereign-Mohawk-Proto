# Claim Transition Log

Append-only record of every change to a `Status` column value in
[`FORMAL_TRACEABILITY_MATRIX.md`](FORMAL_TRACEABILITY_MATRIX.md) (both its
main table and its Workstream 4 table). This is the audit/sign-off
mechanism for Phase 4 of the Formal Verification Completion effort: a
claim's Status can move for good reasons (a `sorry` closed for real, a
vacuous theorem replaced, a gap honestly demoted and documented) or bad
ones (quietly inflating or weakening a claim without explanation), and
this log is what lets a reviewer tell the two apart without re-deriving
the whole history from `git blame`.

## How this is enforced

`scripts/ci/check_claim_transitions.py`, run as part of the
`full-validation-fast` required status check, diffs every row's `Status`
column between `origin/main` and the PR's working tree. Any row whose
`Status` changed must have a matching **new** heading added to this file
in the same PR -- "new" specifically, so a generic entry can't be
pre-seeded once and silently reused to wave through unrelated later
changes. The check fails the PR otherwise.

## Entry format

```
### <YYYY-MM-DD> -- Row <id> (<claim short name>): <short description>

`<old status>` -> `<new status>`

<1-3 sentences: what changed and why. Can point back to the matrix row's
own Notes column for the full technical reasoning -- this log exists to
record THAT a transition happened and its headline direction, not to
duplicate the matrix's detailed rationale.>

- **PR:** #<number>
```

`<id>` must exactly match that row's first-column value in the matrix
(`1`-`15` for the main table, `Theorem7`/`Theorem8` for the Workstream 4
table). The checker (`scripts/ci/check_claim_transitions.py`) only
requires a heading of any level starting with a real `YYYY-MM-DD` date and
mentioning `Row <id>` somewhere on that line -- a real date is what
distinguishes an actual entry from this template itself (which the
checker must NOT match; note the literal, non-date text `<YYYY-MM-DD>`
above). The `<old status>` / `<new status>` body text does not need to be
character-for-character identical to the matrix cells, but should
accurately summarize the real transition.

## Log

### 2026-08-04 -- Row 2 (RDP composition): closed adaptive composition

`surrogate_verified_with_gaussian_axiom; core composition closed for
independent mechanisms (adaptive composition out of scope)` ->
`surrogate_verified_with_gaussian_axiom; core composition closed for both
independent and adaptive mechanisms`

Closed the "adaptive composition ... out of scope" gap for real with
`RDP_adaptive_composition`, using the corrected uniform-bound formulation
(Mironov 2017, Prop. 1) after the originally-cited expectation-based chain
rule turned out not to be a valid Rényi-divergence identity. See the
matrix row's own Notes for the full derivation.

- **PR:** #145

---

*Entries above this line are backfilled for historical context (this log
did not exist yet when they landed) and were not machine-enforced at the
time. Enforcement via `check_claim_transitions.py` begins with the PR
that introduced this file.*

### 2026-08-07 -- Row 13 (RDP accountant refinement): added trace-based validation

`empirically_verified_ledger; conversion_gap_formalized_not_closed` ->
`empirically_verified_ledger; conversion_gap_formalized_not_closed;
check_budget_decision_empirically_validated_via_trace`

Additive, not a closure: `proofs/TraceValidator/RDPAccountant.lean` now
replays an arbitrary dynamic execution trace (not just the four fixed
vectors already covered) through `accountantImpl`, and separately checks
that every `CheckBudget` decision follows correctly from that exactly-
replayed ledger plus Go's own recorded conversion term. The conversion
formula itself (`Real.log`-based) remains outside what any executable can
check -- unchanged, still `formalized_not_closed`, per `rdpToApproxDP`/
`rdp_budget_conversion_shift`. See the matrix row's own Notes for the full
reasoning.

- **PR:** #153

### 2026-08-07 -- Row 1 (hierarchical BFT): added structural trace validation

`fully_formalized (single-tier); compositional claim disproven
deterministically; probabilistic repair proved AND genuinely useful at
deployment scale (Phase 3, Chernoff bound)` ->
`fully_formalized (single-tier); compositional claim disproven
deterministically; probabilistic repair proved AND genuinely useful at
deployment scale (Phase 3, Chernoff bound);
hierarchical_bookkeeping_and_selection_replay_validated_via_trace
(structural only; does not confirm the Chernoff tail bound, see Notes)`

Additive, not a closure, and explicitly NOT the same tier of guarantee as
row 13's RDP trace validation: `proofs/TraceValidator/HierarchicalBFT.lean`
replays a real, dynamic multi-tier, multi-round hierarchical Multi-Krum
execution trace, independently re-running selection (new validator-scoped
code, not a change to `multiKrumSelectImpl` -- row 12's "m=1 only" gap
stays open) and checking committee/tier bookkeeping against the same
credited-weight rule `HTree.safe` already states. This says nothing about
global resilience (`hierarchical_composition_counterexample` already
closed that negatively and permanently) and nothing about the Chernoff
tail bound itself (a probability-distribution claim; a separate,
explicitly non-machine-checked statistical sanity-check is tracked for a
later pass, not to be confused with this structural guarantee). See the
matrix row's own Notes for the full reasoning.

- **PR:** #158 (PR 4 of 6 for trace-based runtime verification of row 1;
  PR 1: #155, PR 2: #156, PR 3: #157)

### 2026-08-07 -- Row 1 (hierarchical BFT): added statistical sanity-check (Technique B)

`fully_formalized (single-tier); compositional claim disproven
deterministically; probabilistic repair proved AND genuinely useful at
deployment scale (Phase 3, Chernoff bound);
hierarchical_bookkeeping_and_selection_replay_validated_via_trace
(structural only; does not confirm the Chernoff tail bound, see Notes)` ->
same, plus `chernoff_bound_statistical_sanity_check_added (empirical
regression tripwire at CI-feasible scale, NOT machine-checked
verification of the deployment-scale bound, see Notes)`

Additive, and explicitly a different, weaker kind of check than every
other transition in this log: this does not machine-check anything new.
`proofs/TraceValidator/HierarchicalBFTBoundEval.lean` evaluates the
already-proven `chernoff_hierarchical_bound` (no new theorems) at
CI-feasible toy-scale parameters and compares it against an empirical
failure rate from 5,000 independent trials of a minimal generator
matching the theorem's literal statement (raw per-committee Byzantine
counts, deliberately not the weighted-credit `HTree.safe` mechanism the
prior transition's trace validator checks). A representative run: 776/5000
empirical vs. a proven bound of ~0.733 -- consistent with a wide margin.
This is a regression tripwire, not a proof; the underlying bound was
already machine-checked before this PR and remains so regardless of any
run's empirical outcome. See the matrix row's own Notes for the full
reasoning and why this must not be confused with the structural
guarantee the previous transition added.

- **PR:** #159 (PR 5 of 6 for trace-based runtime verification of row 1;
  PR 1: #155, PR 2: #156, PR 3: #157, PR 4: #158) -- #159 was stacked on
  #158's branch and merged into that branch after #158 itself had already
  merged into `main`, so its content never actually reached `main`; #160
  re-targets the same commit directly at `main` and is the PR that
  actually landed this transition.

- **PR:** #154 (PR 3 of 3 for trace-based runtime verification; PR 1:
  #152, PR 2: #153)

### 2026-08-07 -- Row 12 (MultiKrum refinement): closed both documented gaps

`empirically_verified_scoped (m=1 only; precondition gap documented, not
closed)` -> `empirically_verified_general_m; precondition_envelope_closed`

Both gaps this row had left open since it was written are now closed,
additively -- `multiKrumSelectImpl` itself is unchanged, so the four
original pinned `m=1` Go correspondence vectors and `go_neighbors_valid`/
`go_neighbors_no_clamp` still hold exactly as before. Two new sibling
functions in `Specification/System.lean` close the gaps instead of
touching the existing tested function. **Precondition gap**:
`multiKrumSelectSafe` gates selection behind Go's exact `n > 2f+2` check;
`multiKrumSelectSafe_eq_impl`/`multiKrumSelectSafe_none_outside_envelope`
prove its accepted-input set now equals Go's safety envelope exactly (both
inclusion directions, not just the one `go_neighbors_valid` already
covered). **`m=1`-only gap**: `multiKrumSelectManyImpl` implements
general-`m` selection (promoted from `proofs/TraceValidator/
HierarchicalBFT.lean`'s validator-scoped `selectManyLowestScoring`, which
now calls this official function instead of duplicating it -- verified to
produce identical results on a fresh real trace before and after). Two new
pinned Go correspondence vectors (`m=2`, `m=3`) extend the empirical
Go-side evidence. Critically, `multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl`
is a **real, machine-checked Lean theorem** proving the new function
agrees with `multiKrumSelectImpl` exactly at `m=1` -- not an `#eval`-pinned
vector, since both sides are Lean functions here (unlike the Go-facing
correspondence, which remains necessarily empirical). This needed a
genuine two-algorithm-correctness proof (`argminAux_spec` for the existing
`argmin?`'s loop-invariant correctness, `minFoldPair_spec` for the new
sort-based selection's structural correctness, unified via a shared
`IsMinIdx` characterization and its uniqueness lemma) and surfaced a real
finding along the way: Lean's `Float` type carries zero order axioms at
all (`floatSpec` is opaque with no asserted reflexivity, antisymmetry,
transitivity, or totality), and neither does Mathlib define any order
instance for it -- both confirmed by direct inspection, not assumed. The
proof therefore needed this repository's **first proof-relevant assumptions
beyond Mathlib's own foundations**: facts about IEEE 754 double comparison,
restricted (non-NaN-scoped), explicitly documented as a trust boundary rather
than presented as derived. **Update (PR #316): these are no longer `axiom`
declarations.** They were originally eight global axioms in
`Refinement/MultiKrum.lean`; they are now the `FloatOrderLaws` structure,
passed as an explicit hypothesis to each theorem that needs it, so the
development is axiom-free. The trust boundary itself is unchanged and remains
documented in the matrix row's own Notes, including why the non-NaN
restriction is load-bearing (an unconditional reflexivity law would be
observably false: `NaN <= NaN` evaluates to `false`).

- **PR:** #162

### 2026-08-15 -- Row 13 (RDP accountant refinement): closed the (ε, δ)-DP conversion gap via a computable bound

`empirically_verified_ledger; conversion_gap_formalized_not_closed;
check_budget_decision_empirically_validated_via_trace` ->
`empirically_verified_ledger; conversion_bound_closed_via_computable_sandwich;
check_budget_decision_empirically_validated_via_trace`

Closed the "(ε, δ)-DP conversion... formalized separately, not closed" gap
for real, not by making `Real.log` computable (impossible) but by proving
a genuine two-sided *rational bound* on it. New file
`proofs/Refinement/RDPLogBound.lean`: `rdpLog_sandwich` bounds `Real.log x`
for any `x > 0` via a power-of-2 argument reduction `x = r·2^k`,
`r ∈ [1,2)`, combining Mathlib's own already-proven `Real.log_two_near_10`
(the `k·log 2` term) with the elementary near-1 inequalities
`Real.one_sub_inv_le_log_of_pos`/`Real.log_le_sub_one_of_pos` (the residual
`log r` term) -- deliberately not a Taylor-remainder bound, which is also
available in this pinned Mathlib but converges too slowly near the `[1,2)`
window's edge for this reduction. `rdpToApproxDP_bound` specializes to
`alpha=10` (Go's fixed production value) and connects directly to
`Refinement.rdpToApproxDP`. Concrete `#eval`-pinned instances at three
representative delta values (Go's `1e-5` default, plus `1e-3`/`1e-8`) are
checked against Go's actual `math.Log`-based `GetCurrentEpsilonRat()`
output in `test/rdp_conversion_bound_test.go`, all passing, with a
negative-control pass (not itself committed) confirming the test actually
discriminates a wrong bound. See the matrix row's own Notes for the full
technical reasoning, including the explicit precision tradeoff (a coarse
but real bound, chosen because this gap's use case -- a privacy-budget
safety-margin check -- doesn't need Taylor-level tightness).

- **PR:** #174

### 2026-11-07 -- Row 6 (Surrogate convergence envelope): status promoted to measure-theoretic verified (Gaps 1-3 scaffolding)

`surrogate_verified_with_cast_bridge` ->
`measure_theoretic_verified (Gaps 1-3 scaffolding)`

Closed the measure-theoretic scaffolding gaps behind Theorem 6: discrete
filtrations and conditional-expectation (Filtration.lean), strong
measurability of stochastic-gradient operators including masked/dropout
paths (Measurability.lean), and the Robbins-Siegmund telescoping core
(RobbinsSiegmund.lean). All modules machine-checked with no `sorry` and
wired into `LeanFormalization.lean`. The full descent-inequality derivation
from smoothness/convexity remains future work.

- **PR:** #278, #279, #280

### 2026-11-07 -- Row 11 (Real-valued convergence envelope): status promoted to measure-theoretic verified (Gaps 1-4 scaffolding)

`Surrogate verified` ->
`measure_theoretic_verified (Gaps 1-4 scaffolding)`

Extended Row 6's measure-theoretic scaffolding with the async refinement
bridge (Refinement/AsyncConvergence.lean, PR #276) including the
floating-point refinement guard, plus a Go property test
(internal/federation/async_refinement_test.go, PR #277). Gaps 1-4 now
all have machine-checked modules. Full measure-theoretic descent-inequality
derivation remains future work.

- **PR:** #276, #277

### 2026-11-07 -- Row 6/11 (Convergence): full measure-theoretic descent-inequality derivation landed (PR #281)

`measure_theoretic_verified (Gaps 1-3 scaffolding)` ->
`measure_theoretic_verified (Gaps 1-4 scaffolding + descent derivation)`

Closed the remaining "full measure-theoretic derivation of the descent
inequality" item: new module `LeanFormalization/DescentInequalityFull.lean`
proves `descent_inequality_derived` (and `sgd_step_expand`) from
smoothness (L), strong convexity (μ_sc), bounded variance (σ²) and step
size (η ≤ 1/L), with the measurability of V and the inner-product
pull-out recorded as explicit hypotheses (`hVmeas`, `hpull`), consistent
with the module's other regularity assumptions. All CI checks green
(Verify Formal Proofs run 42406701459). No `sorry`/`axiom`/`admit`.

- **PR:** #281

Remaining roadmap items (not in scope here): full supermartingale
convergence (Gap 3 capstone), floating-point refinement (Gap 4
deepening), Kani (Unix-only, blocked on Windows host), and the
ed25519 UF-CMA / Forking Lemma / MiMC collision axioms (separate track).

### 2026-11-20 -- Row 2 (RDP composition): the Gaussian bound is a witness, not an axiom

`surrogate_verified_with_gaussian_axiom; core composition closed for both independent and adaptive mechanisms` ->
`surrogate_verified_gaussian_witness; core composition closed for both independent and adaptive mechanisms`

`gaussianRDPBound` is a theorem, not an axiom: it exhibits a nonnegative
`eps = alpha/(2*sigma^2)` and does not derive the Gaussian mechanism's RDP
from the density. The old status, the row's Notes and the theorem's own
docstring all described it as an axiom / as "satisfies (alpha,
alpha/(2*sigma^2))-RDP", which misdescribed a standing gap as a settled
fact and cut against the repo-wide "Declared axioms: 0" claim. Renamed and
reworded; the derivation remains roadmap work.

- **PR:** #363

### 2026-11-21 -- Row 2 (RDP composition): the Gaussian RDP bound is derived, closing the existence-witness gap

`surrogate_verified_gaussian_witness; core composition closed for both independent and adaptive mechanisms` ->
`gaussian_rdp_derived; the integer/rational additive ledger remains a surrogate; core composition closed for both independent and adaptive mechanisms`

#373 (`LeanFormalization/RenyiDivergenceMeasure.lean`) defines the measure-theoretic Rényi divergence, proves the finite-support `RenyiDivergence` is exactly its counting-measure special case, and derives `D_α = α·Δ²/(2σ²)` unconditionally (only `σ ≠ 0`, `α ≠ 1`) from the **proved** completed-square integral `gaussianRDP_integral`. The existence witness `Theorem2RDP.gaussianRDPBound` is superseded, and `theorem_claims.json`'s `blocking_gaps` entry that called the derivation impossible in the then-current framework is rewritten to record what is actually still open: the multivariate mechanism, composition across rounds in the measure-theoretic framework, and the `(ε,δ)`-DP conversion.

This transition was previously **invisible to the gate**. Row 2 has been wrapped across physical lines since #366, and `check_claim_transitions.py` parsed physical lines, so the main table's parse stopped at its first wrapped row and only row 1 plus the Workstream 4 table were checked -- a Status change on rows 2-34 required no transition entry. The parser now rejoins wrapped rows (`logical_table_rows`), and `tests/scripts/ci/test_claim_transitions.py` pins that behaviour against the real matrix and against synthetic wrapped rows.

- **PR:** #375

### 2026-11-22 -- Row 38 (Ed25519 field bridge): `fInv` bridged; all five field operations closed

"fully_formalized for `fadd`/`fsub`/`fmul` and `fPow`; **`fInv` NOT bridged** (see notes)" -> "fully_formalized - all five field operations; the curve group law remains open"

`card_units_zmod` proves `Fintype.card (ZMod p)ˣ = p - 1` for prime `p` from
`Fintype.card_units` and `ZMod.card`; `zmod_pow_sub_one` derives `a ^ (p-1) = 1`
via Lagrange (`pow_card_eq_one`); and `fmul_fInv` concludes `fInv a * a = 1` for
`a` not divisible by `p`, carrying `Fact (Nat.Prime ed25519P)` explicitly. A local
`units_val_pow` supplies the power form of `Units.val` that Mathlib omits (it has
`Units.val_mul`). The remaining Ed25519 gap is the **curve group law**, which is not a
field question; see the row's Notes for the full reasoning.

- **PR:** #388

### 2026-11-23 -- Row 40 (Ed25519 affine addition law): new row, commutativity and identity proved

`(new row)` -> `group_law_partially_formalized`

Adds `LeanFormalization/Ed25519CurveGroupLaw.lean`, the first increment on row 26's assumed group laws. `affineAdd_comm`, `affineAdd_identity`, `affineAdd_identity_left` and `affineAdd_canonical` are proved about the real implementation; associativity and the four consumed scalar-multiplication laws remain open, so row 26's assumption bundle is unchanged. Both new hypotheses (`IsConsistent`, reduced coordinates) carry machine-checked counterexamples.

- **PR:** #395

### 2026-11-23 -- Row 41 (adaptive random-oracle queries): new row, bound shown unchanged

`(new row)` -> `fully_formalized for adaptive query schedules; classical loss NOT recovered`

Adds `LeanFormalization/RenyiDivergenceAdaptiveRO.lean`. The prefix lemma shows an adaptive
adversary's queries up to the fork index depend only on the answer prefix, so its induced
accepting set lives on row 36's sample space and `roForkProb >= epsilon^2` carries over
unchanged. The classical `epsilon^2 - epsilon/N` loss is not recovered and is recorded as
the residual (it needs the forgery's own query index and a bad-event bound). Also corrects
the loss form previously quoted in row 36 and in `RenyiDivergenceBoundedRO.lean`'s docstring.

- **PR:** #396

### 2026-11-23 -- Row 42 (Multi-Krum under adversarial clustering): new row

`(new row)` -> `fully_formalized for the split-Byzantine model; the clustering assumption remains`

Adds `LeanFormalization/KrumSelectionAdversarial.lean`. `krum_selection_safe` is generalised to an
explicit separated subset `Far`, and the infiltrators `Near` are bounded: a Krum minimizer is honest
or in `Near`, so Byzantine winners <= infiltrators. The separation hypothesis is machine-checked as
load-bearing by `krum_selection_separation_necessary`, and `krum_separation_margin` makes the
sufficient condition an explicit threshold.

- **PR:** #397

### 2026-11-24 -- Row 46 (Ed25519 birational bridge): Montgomery -> Edwards direction proved

`bridge_partial` (change of variables proved; no group law inherited) -> `bridge_partial` (change of variables both ways proved; no group law inherited)

Adds `montgomeryToEdwards_edwards`: a Montgomery point `(u, v)` with `u + 1 != 0` and `Q(u) != 0`
maps back onto `-x^2 + y^2 = 1 + d*x^2*y^2`, where `Q(u) = (1+d)u^2 + 2(1-d)u + (1+d)`. Together
with #404's forward lemma this makes the two maps mutually inverse between the admissible loci.
No group law is inherited yet, so the headline status remains `bridge_partial`; the round-trip
composites, addition-law compatibility and denominator completeness stay explicitly unproved.

- **PR:** #405

### 2026-11-26 -- Row 46 (Ed25519 birational bridge): addition-law compatibility proved in row 47

`bridge_partial` (change of variables both ways proved; no group law inherited) -> `bridge_partial` (change of variables both ways proved; addition-law compatibility now proved in row 47; associativity conditional)

PR #429 proves the Edwards to Montgomery addition-law compatibility over an arbitrary field, including the x3 = 0 torsion case, and proves twisted-Edwards completeness under IsSquare (-1) plus nonsquare d. Row 46 itself still claims only the change of variables; its Status parenthetical now points at row 47 rather than denying the compatibility.

- **PR:** #429

### 2026-11-26 -- Row 47 (Edwards-Montgomery addition bridge): new row

`(new row)` -> `group_law_partially_formalized` (field-level compatibility, completeness and conditional associativity proved; concrete affineAdd associativity NOT proved)

Adds row 47 for the machine-checked Edwards to Montgomery addition bridge, twisted-Edwards completeness, the derived compatibility bundle, the conditional associativity theorem and the exact Nat/ZMod lifting statement for the concrete affineAdd. All nine changed theorems are axiom-free under #print axioms; concretely, affineAdd associativity remains an explicit gap.

- **PR:** #429

### 2026-11-26 -- Row 47 (Edwards-Montgomery addition bridge): concrete affineAdd associativity now conditional theorem

`group_law_partially_formalized` (field-level compatibility, completeness and conditional associativity proved; concrete affineAdd associativity NOT proved) -> `group_law_partially_formalized` (field-level compatibility, completeness and conditional associativity proved; concrete affineAdd associativity proved conditionally, not unconditionally)

PR #430 adds `affineAdd_associative_of_complete`, transporting the field associativity theorem through the Nat/ZMod coercion bridge. It also proves `IsSquare (-1)` from p % 4 = 1, removing one hypothesis. Unconditional associativity is still not claimed: the residual hypotheses are listed in the theorem statement.

- **PR:** #430

### 2026-11-27 -- Row 47 (Edwards-Montgomery addition bridge): base-field facts proved

`group_law_partially_formalized` (field-level compatibility, completeness and conditional associativity proved; concrete `affineAdd` associativity proved conditionally, not unconditionally) -> `group_law_partially_formalized` (base-field primality and nonsquareness now proved; concrete `affineAdd` associativity still conditionally proved)

`ed25519P_prime` is proved from a machine-checked Lucas/Pratt certificate over `ZMod ed25519P`, and `ed25519D_not_isSquare` from a kernel-checked Jacobi-symbol computation. Both are axiom-free. `affineAdd_associative_of_complete` no longer takes `Fact (Nat.Prime ed25519P)` or `¬ IsSquare ed25519D` as hypotheses. All other admissibility, on-curve, branch and distinctness hypotheses remain explicit; no unconditional group law is claimed.

- **PR:** #445

### 2026-11-28 -- Row 1 (Byzantine resilience): probabilistic repair demoted to idealized model

`fully_formalized (single-tier); compositional claim disproven deterministically; probabilistic repair proved AND genuinely useful at deployment scale (Phase 3, Chernoff bound); hierarchical_bookkeeping_and_selection_replay_validated_via_trace (structural only; does not confirm the Chernoff tail bound, see Notes); chernoff_bound_statistical_sanity_check_added (empirical regression tripwire at CI-feasible scale, NOT machine-checked verification of the deployment-scale bound, see Notes)` -> `fully_formalized (single-tier arithmetic guard and machine-checked disproof); Chernoff tail bound proved only under an idealized i.i.d. Bernoulli committee model; runtime assignment is deterministic and test-only (see row 48); hierarchical_bookkeeping_and_selection_replay_validated_via_trace (structural only; does not confirm the Chernoff tail bound, see Notes); chernoff_bound_statistical_sanity_check_added (empirical regression tripwire at CI-feasible scale, NOT machine-checked verification of the deployment-scale bound, see Notes)`

WS3 audit: no production path assigns Byzantine committees; `internal/hbft` is imported only by tests and the simulator uses a deterministic seeded shuffle (`internal/hbft/simulator.go:160,175`). The arithmetic Chernoff theorems stand, but the deployment-scale reading was an overclaim. See `docs/COMMITTEE_SELECTION_AUDIT.md` and row 48.

- **PR:** #458

### 2026-11-28 -- Row 17 (hierarchical Multi-Krum guard): i.i.d. precondition demoted

``fully_formalized` (deterministic counting) and `model_verified` (probabilistic, under the stated i.i.d. Bernoulli model)` -> ``fully_formalized` (deterministic counting) and `model_verified` (conditional on an idealized i.i.d. Bernoulli assignment; no committee assignment exists in the deployed path; see row 48)`

The guard arithmetic is unchanged; `multikrum_guard_failure_prob` specializes it to the runtime guard but is not connected to any runtime randomness source. The simulated assignment is deterministic and test-only.

- **PR:** #458

### 2026-11-28 -- Row 48 (committee-selection bias model): new row

`(new row)` -> `arithmetic_bias_bounds_proved; assignment model NOT instantiated by the runtime`

Adds `LeanFormalization/CommitteeSelection.lean` with bias-monotonicity, a union bound over supplied tails and three machine-checked negative controls. The tail is a named input; no sampler, hypergeometric tail, grinding, adaptive corruption or Byzantine orchestrator is formalized.

- **PR:** #458

### 2026-12-02 -- Row 49 (production private-seed weight circuit): formal seeded relation added

`production_path_tested; formal seeded relation absent; Groth16 soundness external; no DP guarantee` -> `circuit_relation_modeled; formal seeded relation now in Lean (surrogate hash); production_path_tested; Groth16/q-SDH soundness NOT formalized; no DP guarantee`

Row 49 previously recorded that the production `WeightUpdateCircuitSeeded` had no formal relation. `LeanFormalization/SeededWeightUpdate.lean` now transcribes `WeightUpdateCircuitSeeded.Define` constraint-by-constraint as a flat 13-conjunct relation over the two-layer witness, with the noise *derived* from `MiMC(ClientSecret, RoundNonce)` instead of supplied. The load-bearing new content is `seededWeight_noise_determined` / `seededWeight_update_hash_determined`: the noise and hence the noised update hash are forced by the client secret and the round nonce, so a prover cannot select them independently -- the property the legacy `WeightUpdateCircuit` (whose `Noise` was a free witness array) did not have. **Scope is not widened:** the hash is a surrogate fold rather than the BN254 MiMC algebra, Groth16/q-SDH knowledge soundness is still NOT formalized (the pinned Mathlib has no pairing or hardness machinery), and the noise is deterministic truncated-PRF output, so this establishes no Gaussian/Laplace distribution and no differential-privacy guarantee. See the matrix row's own Notes cell for the full reasoning.

The derivation in this entry is PR #493 as merged. The seeded length-extension break was repaired by PR #496 (2026-12-03), which changed the derivation to the tagged/secret-last form and updated row 49's Notes; the matrix Status did not change on that repair.

- **PR:** #493

### 2026-12-13 -- Row 7 (Flower-compatible client training): status label moved into the taxonomy

`Verified` -> `empirically_verified_integration`

Row 7 carried the Status string `Verified`, which appears in no other row and is not part of the
repository's status taxonomy. Because the boundary generator classifies rows by keyword-matching
their Status/Notes cells, the label made the row count as a machine-checked core in
`docs/FORMAL_CLAIM_BOUNDARY.md` even though the row's own evidence is an SDK/integration test
suite and no Lean module models the Flower client or strategy bridge. The status now says what
the evidence supports, and the generated boundary moves the row from `What is proved` to
`What is only tested` (40 -> 39 machine-checked-core rows). The assurance row in
`docs/AUDIT_ASSURANCE_STATUS.md` is updated to the same count. No proof changed; this is a
demotion of a label, not of a theorem.

- **PR:** #527

### 2026-12-13 -- Row 50 (Gaussian mechanism): new row

`(new row)` -> `fully_formalized (mechanism layer: the RDP guarantee, calibration, the attained bound and the sensitivity control); the Go pipeline is NOT refined`

Adds `LeanFormalization/GaussianMechanism.lean`. The formalization previously held the Gaussian
mechanism's algebra -- the completed-square integral, the scalar divergence, the diagonal
multivariate extension, the `(epsilon, delta)` bracket -- but no mechanism: nothing modelled
releasing `q x + Z` with `Z ~ N(0, sigma^2)`, and nothing connected a query's sensitivity to the
divergence. The new row supplies the general-mean divergence
(`gaussianRDPBound_measure_general`, with row 34's `gaussianRDPBound_measure` recovered as the
`m1 = 0` case), the mechanism guarantee `D_alpha(M(x) || M(x')) <= alpha*Delta^2/(2*sigma^2)` for
adjacent inputs, the calibration form, a witness that the bound is attained at `Delta = 1`,
`sigma = 1`, `alpha = 2`, and a machine-checked negative control showing the sensitivity
hypothesis is load-bearing. **Scope is not widened:** this is the distributional model over the
reals with a scalar query, the Go implementation in `internal/dpmechanism` is NOT refined (that
correspondence is empirical and the package remains an acknowledged open gap in the
refinement-coverage manifest), the `(epsilon, delta)` conversion is row 39's rational bracket
rather than an exact theorem, and composition is row 35. Sensitivity is an integrator input, not
derived from a clipping norm.

- **PR:** #529

### 2026-12-13 -- Row 48 (committee-selection bias model): hypergeometric sampler layer added

`arithmetic_bias_bounds_proved; assignment model NOT instantiated by the runtime` -> `arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; assignment model NOT instantiated by the runtime`

Row 48 previously consumed `tail` as a named input and said so: hypergeometric tails were not
formalized. `LeanFormalization/HypergeometricCommittee.lean` now defines the without-replacement
committee model as a count over the uniform `c`-subset draw, proves the mass function sums to
`1` (Vandermonde plus the antidiagonal reindexing), and proves the tail is a probability,
antitone in the threshold, and `1` at threshold `0`. The status records the new layer.
`hypergeometric_iid_understates` is the model-substitution control: at `N = 10`, `K = 4`,
`c = 5`, `k = 3` the without-replacement probability is `5/21` against the i.i.d. model value
`144/625`, so the i.i.d. model is optimistic there and the substitution is load-bearing.
**Scope is not widened:** a Chernoff/Hoeffding bound on the hypergeometric tail is still NOT
proved (this row continues to consume a supplied per-committee tail bound), the Go assignment
remains a deterministic seeded shuffle used only by tests so the deployed path does not
instantiate the model, and adaptive corruption, grinding, a Byzantine orchestrator and a
PMF-level adversary-versus-sampler game remain unformalized. Rows 1 and 17 stay demoted.

- **PR:** #531

### 2026-12-13 -- Row 10 (Chernoff redundancy bounds): general c-of-r quorum tail added

`Phase 3b model; redundancy-copy formula now measure-theoretically grounded` -> `Phase 3b model; redundancy-copy formula and the general c-of-r quorum tail now measure-theoretically grounded`

Row 10 proved `chernoff_bound_eq_binomial_zero_prob`: the redundancy formula is the probability
of *zero* available replicas in Mathlib's real `PMF.binomial`, covering the all-copies-fail tail
only. A quorum fails when *fewer than `c`* of `r` are available, a strictly larger event for
every `c > 1`. `LeanFormalization/QuorumLiveness.lean` supplies that tail in two views -- the
real PMF sum over the actual `Fin (r+1)` support, and the closed form over `ℚ` row 10 already
computes in -- and proves: the `c = 0` tail is `0`; the `c = 1` tail is `(1-p)^r` and equals
`PMF.binomial p hp r 0`, so row 10's all-fail case is the `c = 1` instance of the general tail;
the closed form at `c = 1` is row 10's `chernoff_bound`; monotonicity in the threshold in both
views; and that the PMF view is a probability. `quorumTailProbRat_witness` is the understatement
witness: at `r = 3`, `c = 2`, `p = 1/2` the quorum failure probability is exactly four times the
all-fail value row 10 bounds, so that result is not a bound on quorum failure for any `c > 1`.
**Scope is not widened:** no general-`c` equality lemma between the two views (proved at `c = 1`;
equal for all `c` by `PMF.binomial_apply`), no Chernoff/Hoeffding *bound* on the tail, and
monotonicity in `r` only for `c = 1`. The name is `quorumTailProb` because
`Theorem4StragglerResilience.lean` already declares `quorumFailureProb` for a different quantity.

- **PR:** #535

### 2026-12-13 -- Row 43 (biased Multi-Krum convergence): the radius is quantified

`` `measure_theoretic_verified` (real a.s. convergence via `supermartingale_convergence_ae`); **not** a statement about the deployed binary `` -> `` `measure_theoretic_verified` (real a.s. convergence via `supermartingale_convergence_ae`); the biased radius is now quantified for the descent recursion; **not** a statement about the deployed binary ``

Row 43's own header recorded the residual: under a *constant* nonzero bias the summability
hypothesis fails, and convergence is to an unquantified neighbourhood. `BiasedConvergenceRadius.lean`
names the radius. `biasFloor_cancels` shows that at `r = 4β²/μsc²` the bias term cancels the
contraction exactly, leaving only the summable noise term; `biasRecursion_tendsto_radius` proves the
noiseless recursion converges to exactly that value, using `prod_one_sub_tendsto_zero` (the product of
`1 - a_t` tends to zero whenever `∑ a_t` diverges, via `1 - x ≤ exp(-x)` and `squeeze_zero`). The
status records the new layer. **A correction to the stated target:** the roadmap names `2β²/μsc²`; the
achievable constant is `4β²/μsc²` because the contraction is `1 - ημsc/2` rather than `1 - ημsc`, and
`radius_is_four_not_two` is the machine-checked witness. **Scope is not widened:** the stochastic
`limsup` bound for `V_t` is not proved, the `σ² > 0` case is not proved, and nothing here says the real
Multi-Krum rule satisfies any particular `β`.

- **PR:** #536

### 2026-12-13 -- Row 21 (WeightUpdateCircuit: Groth16/BN254 proof bound to the per-update statement): the AGM becomes an explicit standing structure

`circuit_relation_modeled; Groth16/q-SDH soundness NOT formalized` -> `circuit_relation_modeled; Groth16/q-SDH soundness is an explicit AGM structure, mechanised externally and NOT re-formalised here (row 22)`

The AGM knowledge-soundness property becomes an explicit standing structure rather than a bare
"not formalized" gap. `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` (#537) established that the
framework exists (Bailey and Miller's `formal-snarks-project`, `is_sound`, both pairing types) but
cannot be adopted here because it pins Mathlib `v4.33.0` against this repository's `v4.30.0-rc2`
and Lake resolves a single Mathlib. `Refinement/ZKCircuit.lean` therefore carries
`Groth16KnowledgeSound` as an explicit structure supplied at each use site (never an `axiom`),
with `weight_impl_knowledge_sound` conditional on it and `weight_impl_accepts_without_relation` as
the load-bearing negative control. Nothing is proved unconditionally and the model-to-deployed
circuit correspondence remains the pre-existing gap. The generator gains a Groth16-AGM assumption
rule, so the generated boundary doc lists it as a named standing assumption on all three rows.

- **PR:** #538

### 2026-12-13 -- Row 22 (ZKCircuit spec-vs-implementation refinement): knowledge soundness is now stated, conditional on the explicit AGM structure

`structural_refinement; cryptographic soundness NOT claimed` -> `structural_refinement; knowledge soundness stated conditional on an explicit AGM structure`

The AGM knowledge-soundness property becomes an explicit standing structure rather than a bare
"not formalized" gap. `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` (#537) established that the
framework exists (Bailey and Miller's `formal-snarks-project`, `is_sound`, both pairing types) but
cannot be adopted here because it pins Mathlib `v4.33.0` against this repository's `v4.30.0-rc2`
and Lake resolves a single Mathlib. `Refinement/ZKCircuit.lean` therefore carries
`Groth16KnowledgeSound` as an explicit structure supplied at each use site (never an `axiom`),
with `weight_impl_knowledge_sound` conditional on it and `weight_impl_accepts_without_relation` as
the load-bearing negative control. Nothing is proved unconditionally and the model-to-deployed
circuit correspondence remains the pre-existing gap. The generator gains a Groth16-AGM assumption
rule, so the generated boundary doc lists it as a named standing assumption on all three rows.

- **PR:** #538

### 2026-12-13 -- Row 49 (production private-seed WeightUpdateCircuitSeeded): the AGM becomes an explicit standing structure

`circuit_relation_modeled; formal seeded relation now in Lean (surrogate hash); production_path_tested; Groth16/q-SDH soundness NOT formalized; no DP guarantee` -> `circuit_relation_modeled; formal seeded relation now in Lean (surrogate hash); production_path_tested; Groth16/q-SDH soundness is an explicit AGM structure (row 22), not re-formalised here; no DP guarantee`

The AGM knowledge-soundness property becomes an explicit standing structure rather than a bare
"not formalized" gap. `docs/GROTH16_AGM_DEPENDENCY_ASSESSMENT.md` (#537) established that the
framework exists (Bailey and Miller's `formal-snarks-project`, `is_sound`, both pairing types) but
cannot be adopted here because it pins Mathlib `v4.33.0` against this repository's `v4.30.0-rc2`
and Lake resolves a single Mathlib. `Refinement/ZKCircuit.lean` therefore carries
`Groth16KnowledgeSound` as an explicit structure supplied at each use site (never an `axiom`),
with `weight_impl_knowledge_sound` conditional on it and `weight_impl_accepts_without_relation` as
the load-bearing negative control. Nothing is proved unconditionally and the model-to-deployed
circuit correspondence remains the pre-existing gap. The generator gains a Groth16-AGM assumption
rule, so the generated boundary doc lists it as a named standing assumption on all three rows.

- **PR:** #538

### 2026-12-13 -- Row 30 (convergence rate from the descent lemma): the descent step is now derived from smoothness and convexity

`expectation-shaped rational model with the descent lemma as an explicit hypothesis; NOT measure-theoretic machinery` -> `expectation-shaped rational model; the one-step descent bound is now derived from smoothness and convexity and the arithmetic step recovered, with the expectation bridge still open; NOT measure-theoretic machinery`

`DescentLemmaHypothesis` is a record of `ℚ` arithmetic facts that never mentions a function or
the iterates, so the rate theorems were conditional on a hypothesis that is not the descent
lemma. This adds the analytic hypothesis the roadmap asks for and proves the one-step bound
from it: `Smooth f L` (the standard L-smoothness quadratic upper bound),
`smooth_one_step_bound` (one gradient step satisfies `f (x - η * deriv f x) ≤ f x - η * (deriv f x)^2 + (L/2) * η^2 * (deriv f x)^2`),
`smooth_descentStep_form` (the bound has the arithmetic step's shape with `g2 = (deriv f x)^2`),
and `descentStep_eq_shape_of_eq_sigma2_g2` (`ℚ`: the arithmetic step equals `-η * g2 + (L/2) * η^2 * g2`
when `sigma2 = g2`, the smoothness shape). Negative control `not_smooth_fourth_power`: `x^4` is
convex but not 1-smooth, and the one-step bound fails at x=0, y=1, so smoothness is
load-bearing. **Open, stated in the row:** bridging the pointwise `ℝ` bound to the
expectation-valued `g2` of the `ℚ` model needs the expectation formalism, so
`convergence_rate_uniform` still takes the arithmetic hypothesis -- it is derived at each
layer's own level rather than assumed wholesale.

- **PR:** #539

### 2026-12-14 -- Row 44 (multivariate Gaussian quadratic-form integral): density, normalisation and the negative control are in; the general-PosDef and RDP links are named as open

`measure_theoretic_verified` (change-of-variables layer only; "no Σ ↦ B factorisation is constructed") -> `measure_theoretic_verified` (change-of-variables layer, plus the density, its non-negativity, normalisation given a supplied B*B, the diagonal specialisation, and a negative control; general-PosDef normalisation without a supplied B, the gaussianRDPMeasure_diagonal recovery, and the correlated Rényi divergence D_α = (α/2)·μᵀΣ⁻¹μ named as open)

RenyiDivergenceMultivariateCovariance.lean gains mvGaussianDensity with the Matrix.PosDef hypothesis explicit and never an axiom, the B*B forms, quadraticForm_inv_mul_eq_sq, posDef_mul_mul/det_inv_ne_zero, the mvGaussianDensity_eq_mul_mul links, mvGaussianDensity_nonneg, mvGaussianDensity_integrates_to_one_of_mul_mul (reusing integral_gaussian_density_covariance on B⁻¹), mvGaussianDensity_diagonal_normalization, and the mvGaussianDensityNaive zero-matrix negative control (identically 0, integrates to 0 ≠ 1). #print axioms on all 17 new declarations: [propext, Classical.choice, Quot.sound] only; 0 sorry.

Still open, recorded in the row rather than papered over: (i) normalisation for a general Matrix.PosDef S without a supplied B is blocked -- this Mathlib has CFC.exists_sqrt_of_isSelfAdjoint_of_quasispectrumRestricts (existence only) and Matrix.PosSemidef.det_sqrt, but no Matrix.PosDef.sqrt and no sqrt_mul_sqrt_self/sq_sqrt, and det_sqrt cannot even be stated here (failed to synthesize PartialOrder (Matrix ι ι ℝ)); (ii) the full recovery of gaussianRDPMeasure_diagonal is not done, since the density is centred and that theorem needs a mean argument plus the scalar gaussianRDP_integral; (iii) the correlated Rényi divergence D_α = (α/2)·μᵀΣ⁻¹μ is explicitly not proved.

README.md and docs/EXTERNAL_AUDIT_SCOPE.md now both list Groth16KnowledgeSound as the fifth standing assumption (count marker 4 -> 5), and scripts/ci/check_claim_counts.py now keys the README section off the <!-- standing-assumptions: N --> marker instead of the literal word "Four", so the count can move without an anchor edit.

- **PR:** #541

### 2026-12-14 -- Row 44 (multivariate Gaussian quadratic-form integral): the diagonal Rényi theorem is exactly recovered

`measure_theoretic_verified` ... (ii) the full recovery of `gaussianRDPMeasure_diagonal` is not done -> `... (ii) CLOSED (PR #541): gaussianRDPMeasure_diagonal_recovered has the same type as gaussianRDPMeasure_diagonal`

RenyiDivergenceMultivariateCovariance.lean gains the shifted-mean layer: mvGaussianDensityWithMean (shifted density, PosDef explicit), mvGaussianDensityWithMean_eq_centred, mvGaussianDensityWithMean_nonneg, integral_comp_sub_right_volume (translation invariance of volume on iota -> R), integral_mvGaussianDensityWithMean_eq, mvGaussianDensityWithMean_integrates_to_one_of_mul_mul, mvGaussianDensityB_diagonal_prefactor, mvGaussianDensityWithMean_diagonal_eq_prodDensityM (at S = diagonal (sigma^2) the shifted density is the product of the scalar gaussianDensity), gaussianRDPMeasure_diagonal_shifted (RDP between mean 0 and mean Delta = sum i, alpha*(Delta i)^2/(2*(sigma i)^2)), and gaussianRDPMeasure_diagonal_recovered, whose statement is identical to the pre-existing gaussianRDPMeasure_diagonal.

Route: diagonal specialisation identifies the product densities with the shifted multivariate density, the integrand factors into scalar ratios, integral_fintype_prod_volume_eq_prod reduces to per-coordinate scalar gaussianRDP_integral, then log_prod/Finset.mul_sum/field_simp. Verified: lake build LeanFormalization exit 0; #print axioms on the four key declarations -> [propext, Classical.choice, Quot.sound] only, no sorryAx; all eight claim gates pass including the regenerated boundary --check; the zero-matrix negative control is untouched (7 references present).

Still open, unchanged and recorded: correlated (non-diagonal) Rényi divergence, and general shifted-mean normalisation without a supplied invertible Hermitian B with S = B*B (the CFC.sqrt instantiation gap). Nothing weakens the negative control.

- **PR:** #541

### 2026-12-14 -- Row 44 (multivariate Gaussian quadratic-form integral): the correlated Rényi divergence is proved given an explicit factorisation

`... (iii) the correlated Rényi divergence D_α = (α/2)·μᵀΣ⁻¹μ is explicitly not proved` -> `... (iii) the correlated Rényi divergence is proved given an explicit S = B*B with B invertible Hermitian`

RenyiDivergenceMultivariateCovariance.lean gains the general non-diagonal result: gaussianRDP_integral_correlated_of_mul_mul (the alpha-power integral equals exp(1/2·α(α−1)·muᵀS⁻¹mu)), gaussianRDPMeasure_correlated_of_mul_mul (D_α = alpha/2·(mu ⬝ᵥ S⁻¹ *ᵥ mu)), and gaussianRDPMeasure_correlated_mulMul (same with S = B*B written out, RHS in B⁻¹-sum form via quadraticForm_inv_mul_eq_sq), plus supporting lemmas dotProduct_mulVec_smul, quadraticForm_sub_eq, quadraticForm_shift_eq, quad_shift_exponent, mvGaussianDensityWithMean_pos/eq/ratio_shift.

Route: completed square via quad_shift_exponent, rpow algebra with positivity for the density ratio, then the integral using the existing mvGaussianDensityWithMean_integrates_to_one_of_mul_mul for normalization, then log_exp/field_simp with alpha ≠ 1.

This is the general non-diagonal case, not a diagonal or rotated restriction -- but it is CONDITIONAL on the explicit hypothesis S = B*B with B invertible Hermitian. The CFC.sqrt route was deliberately not attempted: this Mathlib has no Matrix.PosDef.sqrt, no sqrt_mul_sqrt_self/sq_sqrt, and Matrix.PosSemidef.det_sqrt cannot be stated (failed to synthesize PartialOrder (Matrix i i R)), so the arbitrary-PosDef-without-supplied-B case remains open.

Verified: lake env lean exit 0; lake build LeanFormalization green (8386 jobs); #print axioms on the three correlated declarations -> [propext, Classical.choice, Quot.sound] only; no sorry/admit in the file; all eight claim gates pass including the regenerated boundary --check. No existing proof was modified -- the only deletions are stale docstring text.

Also in this PR: the audit roadmap's M-3 and M-5 entries corrected to their real status (#536/#535), the P1.3/P1.4 Phase 1 rows marked done, the 'Still open from this audit' appendix updated, and AUDITOR_QUICK_REFERENCE.md given a #537-#541 section plus a 22->50 rows correction.

- **PR:** #542

### 2026-12-14 -- The `alpha != 1` side condition is NECESSARY, not incidental (refutation + punctured limit)

`gaussianRDPMeasure_correlated_of_posDef` carries `alpha != 1 ->`. Attempting to remove it is impossible as a pointwise statement: `RenyiDivergenceMeasure p q 1` has prefactor `1/(1-1) = 0` under Lean's total division while the integral is `∫ p = 1` and `log 1 = 0`, so the LHS is `0`, but the RHS `1/2 * (mu ⬝ᵥ S^-1 *ᵥ mu)` is strictly positive for `mu ≠ 0` (S is PosDef, so the quadratic form is positive on nonzero vectors). The equality is therefore false, not merely unprovable, and a continuity argument cannot fix it either -- the function has a removable discontinuity at 1, so even `Tendsto` at `𝓝 1` is false; only the punctured limit holds.

Added (pure addition, 0 deletions; existing `gaussianRDPMeasure_correlated_of_posDef` unchanged, still carrying `alpha != 1 ->`):

- `gaussianRDPMeasure_correlated_of_posDef_alpha_one` -- at `alpha = 1` the divergence is `0`.
- `gaussianRDPMeasure_correlated_of_posDef_alpha_one_refuted` -- for `mu ≠ 0` it is `≠ 1/2 * (mu ⬝ᵥ S^-1 *ᵥ mu)`.
- `gaussianRDPMeasure_correlated_of_posDef_tendsto_alpha_one` -- the genuine route (b): as `alpha → 1` with `alpha ≠ 1` (on `nhdsWithin 1 {1}ᶜ`, deliberately not `𝓝 1`), the divergence tends to `1/2 * (mu ⬝ᵥ S^-1 *ᵥ mu)`.

Route: the existing theorem at every `alpha ≠ 1` plus continuity of `alpha/2 * Q`.

Also corrected the stale "Limits" docstring (lines ~225-241) that claimed `sq_sqrt` did not exist and that the arbitrary-PosDef instantiation was not closed -- both were wrong (see #543), and the same error class appeared in row 44 (i)/(iii) of FORMAL_TRACEABILITY_MATRIX.md, the "Open:" block in AUDIT_ASSURANCE_STATUS.md, the #542 open paragraph, and AUDITOR_QUICK_REFERENCE.md.

Verified: `lake build LeanFormalization` green (8386 jobs); `#print axioms` on all three new declarations standard-only; 0 `sorry`/`admit`; pure addition.

- **PR:** #544

### 2026-12-14 -- KL-aware divergence wrapper, centred mean-zero lemma, and log-ratio identity; the KL identity itself is blocked on one Integrable lemma

Added to RenyiDivergenceMultivariateCovariance.lean (110 insertions, 0 deletions; no existing theorem modified):

- renyiDivergenceMeasureKL (p q order mu) := if order = 1 then ∫ x, p x * log (p x / q x) dmu else RenyiDivergenceMeasure p q order mu -- a definitional KL wrapper that does not modify RenyiDivergenceMeasure.
- integral_dotProduct_mul_mvGaussianDensity -- centred Gaussian mean zero: ∫ x, N(0,S)(x) * (x ⬝ᵥ c) dx = 0, proved by the x ↦ -x symmetry using integral_map and integral_neg (no Integrable hypothesis needed, since a non-integrable function has Bochner integral 0 by convention).
- log_div_mvGaussianDensityWithMean -- the pointwise log-ratio log (N(0,S)(x) / N(mu,S)(x)) = 1/2 * (-(xᵀS⁻¹mu) - (muᵀS⁻¹x) + (muᵀS⁻¹mu)), from quadraticForm_sub_eq, handling the two linear terms separately.
- dotProduct_mulVec_transpose -- mu ⬝ᵥ (S *ᵥ x) = x ⬝ᵥ (Sᵀ *ᵥ mu).

Proved in the follow-up (#546): the missing Integrable lemma is now supplied -- integrable_gaussian_mul_lin_isotropic (1-D, from integrable_mul_exp_neg_mul_sq + Integrable.fintype_prod) and integrable_mvGaussianDensity_mul_lin (general PosDef, via the x ↦ (CFC.sqrt S)⁻¹ x change of variables), plus integrable_mvGaussianDensity -- and with it integral_mul_log_mul_div_centred gives ∫ x, N(0,S)(x) * log (N(0,S)(x)/N(mu,S)(x)) dx = 1/2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu), hence the unconditional alpha = 1 theorem gaussianRDPMeasureKL_of_posDef (renyiDivergenceMeasureKL (N(0,S)) (N(mu,S)) 1 volume = 1/2 * (mu ⬝ᵥ S⁻¹ *ᵥ mu), no alpha hypothesis). The shifted-mean variant ∫ x, N(mu,S)(x) * x dx = mu still needs a translation change of variables on top of the same lemma. All new declarations are #print axioms clean (propext, Classical.choice, Quot.sound), 0 sorry/admit, and the diff is additions only (251 insertions, 0 deletions).

Verified: lake env lean on the file exits 0; #print axioms on the three new declarations standard-only; 0 sorry/admit; all eight claim gates pass; CRLF preserved; git diff --check clean.

- **PR:** #545



### 2026-12-14 -- the shifted-mean Gaussian mean lemma (completes the first-moment pair)

Added to RenyiDivergenceMultivariateCovariance.lean (138 insertions, 0 deletions; no existing theorem modified):

- integral_mul_mvGaussianDensityWithMean -- ∫ x, N(mu,S)(x) * (x ⬝ᵥ c) dx = mu ⬝ᵥ c, for every c. This is the shifted counterpart of integral_dotProduct_mul_mvGaussianDensity (centred mean zero).
- integral_mvGaussianDensityWithMean_component -- the j-th component version, ∫ x, N(mu,S)(x) * x j dx = mu j.
- integral_mvGaussianDensityWithMean -- the vector form, ∫ x, N(mu,S)(x) • x dx = mu (scalar action, since density * x does not typecheck as HMul ℝ (ι → ℝ)).

Route: translation via integral_comp_sub_right_volume (∫ f(x+mu) = ∫ f x), rewriting mvGaussianDensityWithMean S hS mu (y+mu) = mvGaussianDensity S hS y, splitting (y+mu)⬝c = y⬝c + mu⬝c, then the centred mean-zero lemma (0) + integral_mul_const + mvGaussianDensity_integrates_to_one_of_posDef (1). The vector form uses MeasureTheory.eval_integral and integrable_pi_iff, with integrability of the shifted integrand via Integrable.add and MeasurePreserving.integrable_comp_of_integrable on the translation.

Together with #546 this completes the first-moment pair (centred and shifted) and supplies the ingredient for a shifted-mean KL theorem. Verified: module build exit 0; #print axioms on the new declarations standard-only; 0 sorry/admit; 138 insertions / 0 deletions; CRLF preserved; all eight claim gates pass.

- **PR:** #547

### 2026-12-15 -- DescentStepReal is false; the corrected deterministic rate and the two-parameter limsup split (#550)

Proved in Theorem6MeasureTheoreticConvergence.lean (+173/-0):
- sgd_one_step_smoothness_expansion: the upper quadratic smoothness expansion f(x-eta.y) <= f(x) - eta<grad x,y> + (eta^2 L/2)||y||^2 (explicit hypothesis; the ambient hsmooth is its Poljak-Rohde consequence).
- sgd_one_step_gradient_descent: at y = grad x, fval(x - eta.grad x) <= fval x - eta(1 - eta L/2)||grad x||^2 -- the correct coefficient is -eta(1 - eta L/2), NOT -eta.
- descent_step_real_coefficient_gap: the refutation. f = x^2, grad = 2x, theta_0 = 1, eta = 1/L, sigma^2 = 0 satisfies every analytic ambient hypothesis (2-smooth Poljak-Rohde, 2-strongly convex, minimal at 0, eta <= 1/L, zero variance) but the t=0 DescentStepReal instance fails (f(theta_1)-f* = 0 > -1). So DescentStepReal as originally stated (coefficient -eta) is false and cannot be derived.
- rate_from_corrected_descent_step: from the corrected step + minimality + 0<eta, 0<L, etaL<=1, (1/T)sum||grad f||^2 <= 2D/(T eta) + eta L sigma^2.
- rate_from_deterministic_smoothness: unconditional deterministic GD rate from smoothness + minimality + update law alone; no DescentStepReal premise.

Proved in BiasedConvergenceRadius.lean (+372/-5, deletions are header-comment bullets only), section BiasedLimsup: the documented two-parameter split is formalised -- biasRecursion_error_step, biasRecursion_crude_bound, biasRecursion_tail_bound, biasStep_prod_shift_tendsto_zero, biasRecursion_two_param_bound, biasRecursion_tendsto_radius_noise (Tendsto to 4beta^2/mu sc^2 for EVERY sigma^2 >= 0), biasRecursion_limsup_radius, biasRecursion_sub_radius_limsup_zero. This upgrades the old sigma^2 = 0 result to arbitrary variance; the old theorem is kept, not replaced.

Proved in MultiKrumConvergenceBias.lean: biased_multikrum_limsup_ae (the explicit limsup form; note it is only the trivial implication of Tendsto V -> 0, so it is not the substantive gap).

Remaining open P1.2/M-3: DERIVING DescentStepReal is impossible (it is false); the corrected-coefficient NOISY/conditional-expectation step is not formalized (needs measurability/integrability of fval o (theta - eta g) plus condExp/integral monotonicity plumbing); upper smoothness is a separate hypothesis; the stochastic NEIGHBOURHOOD limsup in the persistent-bias regime (sum eta_t beta_t^2 = infinity) is not proved, because supermartingale_convergence_ae bounds E[M_n] using sum b_t < infinity, which fails when the bias does not decay.

Verified: library build exit 0; #print axioms standard-only on the new declarations; 0 sorry/admit; all eight claim gates pass.

- **PR:** #550

### 2026-12-15 -- noisy corrected-coefficient step proved; limsup machinery in place, one lemma short (direct to main, no PR)

Proved in Theorem6MeasureTheoreticConvergence.lean (+207/-0), section NoisyOneStep:
- noisy_sgd_one_step_descent_condExp: the stochastic one-step bound in conditional-expectation form, for a.e. omega,
  condExp (fval o (theta - eta g) - fval theta*) omega <= fval theta - fval theta* - eta(1 - eta L/2)||grad theta||^2 + (eta^2 L/2) sigma^2,
  from upper smoothness + unbiasedness (condExp g = grad theta) + variance (condExp ||g||^2 <= ||grad theta||^2 + sigma^2) + integrability.
- noisy_sgd_one_step_descent_pointwise: the literal pointwise form, needing one extra measurability hypothesis hpostcollapse.
The corrected coefficient -eta(1 - eta L/2) and the (eta^2 L/2) sigma^2 variance term are both present. One step only -- it plugs into rate_from_corrected_descent_step, no telescoping re-derived. Convexity/strong convexity not needed for the one-step inequality (only for the distance contraction). The centered variance form condExp||g-grad theta||^2 <= sigma^2 was not derived (only the hvar form). No probability/sigma-finiteness assumptions needed (a.e. pointwise, stronger than the integral form).

New file proofs/LeanFormalization/StochasticNeighbourhoodLimsup.lean (~201 lines): the two-parameter decomposition machinery for the persistent-bias regime -- prodFrom with its recurrence/positivity lemmas, corrSum_weights (telescoping weights sum a(s+1)Q_{s+2,t} = Q_{U+1,t} - Q_{1,t}), noiseSum_succ/corrSum_succ recurrences, noiseSum_eq_corrSum (decomposition), corrSum_eq_weighted (weighted-average form), and corrSum_tendsto_of_weightedAvg (from a weighted-average convergence hypothesis hAvg to corrSum -> L). All axiom-clean, no sorry.

NOT closed: the stochastic neighbourhood limsup limsup V_t <= 4B^2/mu sc^2 in the persistent-bias regime (sum eta_t beta_t^2 = infinity). The single missing lemma is weightedAvg_tendsto (the standard Toeplitz/weighted-average convergence); it is recorded as the named hypothesis hAvg in corrSum_tendsto_of_weightedAvg rather than fabricated. Two expectational routes are provably blocked: supermartingale_convergence_ae needs sum b_t < infinity (violated by constant bias per constant_bias_not_summable), and contracting the positive part needs sum (D_t)^+ < infinity which diverges a.s. since sum eta_t = infinity. A conditional-variance bound E[D_t^2|F_t] <= C eta_t^2 (with sum eta_t^2 < infinity) would supply hM_conv (unweighted martingale a.s. convergence) via L2 martingale convergence. Assembly (Z_t <= noiseSum t + Q_{0,t} Z_0 with biasRecursion_tendsto_radius_noise and biasStep_prod_shift_tendsto_zero) is not yet built.

Verified: library build exit 0; the new module builds; #print axioms standard-only on the noisy and limsup declarations; 0 sorry/admit; all eight claim gates pass.

- committed directly to main (no PR)

### 2026-12-15 -- Toeplitz lemma proved, centered variance proved, limsup assembly still open (#551)

Proved in proofs/LeanFormalization/StochasticNeighbourhoodLimsup.lean (+316/-15, deletions header bullets): weightedAvg_tendsto is now a REAL theorem (full eps/3 Toeplitz proof: head mass -> 0, tail <= eps/3 * total mass, leftover L*Q_{1,t} -> 0), corrSum_tendsto_of_weightedAvg is now UNCONDITIONAL (hAvg removed, body = weightedAvg_tendsto; the old hAvg-taking version kept verbatim as corrSum_tendsto_of_weightedAvg_avg so nothing was weakened/deleted), and recursion_bound (the pathwise induction Z_t <= noiseSum t + prodFrom a 0 t * (Z-u) 0) is added. All axiom-clean.

Proved in proofs/LeanFormalization/Theorem6MeasureTheoreticConvergence.lean (+145/-0): condExp_centered_sq_id (the cross-term identity condExp||g-v||^2 = condExp||g||^2 - 2<v,condExp g> + ||v||^2) and noisy_sgd_centered_variance_le (the bound condExp||g-v||^2 <= sigma^2 from hunbias_v + hvar_v, fixed-v form). All axiom-clean.

REMAINING OPEN, precise: (a) the stochastic neighbourhood limsup limsup V_t <= 4B^2/mu sc^2 is NOT assembled -- the analytic core is in place but the file is deterministic-only; assembling it needs the stochastic layer plus hM_conv (a.s. convergence of the unweighted martingale M_t = sum_{s<t} D_s), which is NOT derivable from the conditional-expectation bound alone (supermartingale needs summable bias; positive-part contraction needs summable D^+ which diverges since sum eta = infinity). weightedAvg_tendsto takes hQ = ALL tail products vanish (stronger than Q_{1,t}->0), which follows in the application but is not formalized. (b) The theta-indexed centered-variance form (varying centering grad(theta omega)) is NOT delivered: instantiating the fixed-v theorem at v := grad (theta omega) inside filter_upwards does not typecheck because Mathlib's a.e. lemmas produce null sets depending on v -- a Mathlib API uniformity limitation, not a mathematical one. The fixed-v theorem is the substantive result.

Verified: library build exit 0; #print axioms standard-only on weightedAvg_tendsto / corrSum_tendsto_of_weightedAvg / recursion_bound / noisy_sgd_centered_variance_le; 0 sorry/admit.

- **PR:** #551

### 2026-12-15 -- stochastic layer and hM_conv; the neighbourhood limsup is assembled (#552)

New file proofs/LeanFormalization/StochasticLayer.lean (~499 lines), added to the library root (import LeanFormalization.StochasticLayer in LeanFormalization.lean):
- NoiseMartingale: the minimal stochastic layer (probability space, filtration, adapted integrable martingale differences D, noiseMartingale M t = sum_{s<t} D s, stronglyMeasurable/integrable/condExp/martingale/submartingale).
- hM_conv_of_bdd / hM_conv_of_l2bdd: a.s. convergence of the noise martingale under L1-/L2-boundedness, via MeasureTheory.Submartingale.exists_ae_tendsto_of_bdd (M is a martingale hence submartingale). Mathlib v4.30.0-rc2 has no L2 martingale-convergence lemma, so L2 feeds L1 via eLpNorm monotonicity.
- noiseMartingale_l1_bdd_of_increments: eLpNorm(M t) 1 <= eLpNorm(M 0) 1 + sum' n, eLpNorm(D n) 2 (needs REAL summability of increment norms, not just ENNReal-summability).
- noiseSum_tendsto_zero_of_martingale_conv (Toeplitz step).
- stoch_neighbourhood_limsup: THE ASSEMBLY -- forallᵐ omega, limsup_t V_t omega <= 4*beta^2/mu sc^2, from recursion_bound + biasRecursion_tendsto_radius_noise + biasStep_prod_shift_tendsto_zero + hM_conv (Toeplitz + vanishing product). Plus stoch_neighbourhood_limsup_of_bdd / _of_l2bdd. ALL axiom-clean, no sorry.

REMAINING OPEN, precise: (a) the theta-indexed centered-variance form condExp||g - grad(theta omega')||^2 <= sigma^2 is BLOCKED, not proved. The Mathlib gap is structural: condExp_add/sub/smul/comp_condExp_comm produce null sets depending on the inner function (hence v), so forall v, forallᵐ omega, Q omega v does not imply forallᵐ omega, Q omega (grad (theta omega)). condExp_bilin_of_stronglyMeasurable_left (with innerSL) gives the pull-out, but the final identity step (expanding ||g - F omega||^2 with omega-dependent summands) hits omega-indexed null sets with no uniform-continuity lemma (v-independent null set) found. Options to close: state hpull/hident as explicit hypotheses (as per_round_of_ambient does), or a countable-indexed theorem, or add [SeparableSpace E] + a proven uniform-continuity lemma (not found). No theta-indexed theorem was added (no faking).
(b) Assembly caveats: stated for the pathwise one-step descent hstep plus V >= 0; countable-intersection bookkeeping to a fully forallᵐ-scoped recursion is not layered. noiseMartingale_l1_bdd_of_increments needs real (not just ENNReal) summability of increment norms.

Verified: library build exit 0 (StochasticLayer now in the root); #print axioms standard-only on stoch_neighbourhood_limsup / hM_conv_of_bdd / noiseMartingale_l1_bdd_of_increments; 0 sorry/admit.

- **PR:** #552

### 2026-12-15 -- theta-indexed form conditional on hident; noisy telescoping rate (#553)

Added to Theorem6MeasureTheoreticConvergence.lean (two new sections; no existing declaration modified/deleted):

SECTION ThetaIndexedCenteredVariance (CONDITIONAL on a named hypothesis hident; the unconditional uniform form is NOT proved):
- centered_variance_bound_of_ident (F g sigma2): from hunbias_F (condExp g = F) + hvar_F (condExp||g||^2 <= ||F||^2 + sigma2) + hident (the uniform centered identity for the varying centering) ==> condExp||g-F||^2 <= sigma2.
- noisy_sgd_centered_variance_theta_indexed (grad theta g sigma2): the same with F omega := grad (theta omega).
The improved route (condExp_bilin_of_stronglyMeasurable_left for the cross term + F-measurability for the constant) was attempted and does NOT close general-omega uniformity (freezed-F / parameter-dependent null set persists). The unconditional (hident-free) theta-indexed form REMAINS OPEN/BLOCKED: needs a Mathlib lemma with a v-independent null set, or a separability/continuity argument with its own uniformity gap. No unconditional theorem added (no faking).

SECTION NoisyTelescope (12 declarations; the noisy telescoping rate mirroring rate_from_corrected_descent_step):
- noisy_rate_general_seq / noisy_rate_general / noisy_rate_from_one_step (corrected coefficient c=1-etaL/2, giving (1/T)sum||grad f||^2 <= 2D/(T eta) + eta L sigma2, exact mirror of the deterministic corrected rate) / noisy_rate_unhalved (the literal D/(T eta)+eta L sigma2/2, conditional on the per-step coefficient being exactly 1) / noisy_telescope_summed / noisy_halved_bound.
- noisy_per_step_condExp / noisy_per_step_pointwise / noisy_per_step_integral_of_condExp / noisy_rate_from_condExp / noisy_rate_from_noisy_one_step(_condExp).
CAVEATS: the unhalved form D/(T eta)+eta L sigma2/2 is NOT derivable from smoothness (the corrected coefficient eta(1-eta L/2) only yields eta/2, hence the factor 2); noisy_rate_unhalved proves it only under the extra hypothesis that the per-step coefficient is exactly 1 (unattainable per descent_step_real_coefficient_gap). The pointwise end-to-end theorem needs the post-step measurability hypothesis hpostcollapse; the _condExp route avoids it (only hfcollapse for the current iterate). All axiom-clean, no sorry.

Verified: file and library build exit 0; #print axioms standard-only on centered_variance_bound_of_ident / noisy_sgd_centered_variance_theta_indexed / noisy_rate_from_one_step / noisy_rate_from_condExp; 0 sorry/admit.

- **PR:** #553

### 2026-12-17 -- Row 30 (convergence rate from the descent lemma): Status cell now carries the explicit taxonomy id

`expectation-shaped rational model; the one-step descent bound is now derived from smoothness and convexity and the arithmetic step recovered, with the expectation bridge still open; NOT measure-theoretic machinery` -> `model_verified  expectation-shaped rational model; the one-step descent bound is now derived from smoothness and convexity and the arithmetic step recovered, with the expectation bridge still open; NOT measure-theoretic machinery`

The Status cell previously carried prose; it now prefixes the canonical taxonomy id `model_verified`. The claim, its evidence and its notes are unchanged; this entry records the classification change required by the status/trust gate.

- **PR:** #592

### 2026-12-17 -- Row 34 (Gaussian completed-square / measure-theoretic Rényi divergence): Status cell now carries the explicit taxonomy id

`α·Δ²/(2σ²)`, derived — no residual hypothesis -> `gaussian_rdp_derived  `α·Δ²/(2σ²)`, derived — no residual hypothesis`

The Status cell previously carried prose; it now prefixes the canonical taxonomy id `gaussian_rdp_derived`. The claim, its evidence and its notes are unchanged; this entry records the classification change required by the status/trust gate.

- **PR:** #592

### 2026-12-17 -- Row 45 (Ed25519 affine scalar multiplication base cases): Status cell now carries the explicit taxonomy id

`Machine-checked (exact implementation terms; case analysis plus the row-40 identity/commutativity/canonical laws)` -> `group_law_partially_formalized  Machine-checked (exact implementation terms; case analysis plus the row-40 identity/commutativity/canonical laws)`

The Status cell previously carried prose; it now prefixes the canonical taxonomy id `group_law_partially_formalized`. The claim, its evidence and its notes are unchanged; this entry records the classification change required by the status/trust gate.

- **PR:** #592

### 2026-12-18 -- Row 51 (committee election runtime replacement): implemented RFC 9381 VRF election

`blocked; runtime election not implemented` -> `empirically_verified_integration`

The runtime election is implemented in internal/hbft/committee_election.go with signed epoch beacons and RFC 9381 ECVRF sortition, covered by internal/hbft/committee_election_test.go and canonical vectors in results/hbft/committee_election_vectors.json, and wired through internal/federation. This is an empirical integration, not a Lean theorem or machine-checked cross-language proof; beacon unpredictability and sybil resistance without TPM/stake binding remain assumptions, and the simulator PCG shuffle remains test-only.

- **PR:** #609

### 2026-12-20 -- Row 33 (Ed25519 UF-CMA capstone): bounded-hardness hypothesis; vacuous at affineBase

`fully_formalized (capstone composition; the group laws remain an explicit hypothesis)` -> `bridge_partial (capstone composition; vacuous at affineBase because Ed25519GroupLaws affineBase is refuted; the group laws remain an explicit hypothesis)`

The capstone's actual hypothesis is the merged per-key bound `DLPHardBoundAt dlL t ε` with `ε < 1`, and its conclusion is `ed25519SuccessProbability adv a ≤ 1/dlL + ε`. `SchnorrDLHard` is unsatisfiable (`schnorrDLHard_unsat`: the identity adversary returns its own key) and is not a hypothesis. Because `ed25519_ufcma_security` takes `Ed25519GroupLaws affineBase`, which `ed25519GroupLaws_unrestricted_false` refutes (2^256·B = O while 2^255·B + 2^255·B is finite; odd L does not divide 2^256), the capstone is vacuous at `affineBase` and is recorded as `bridge_partial`, not `fully_formalized`. The non-vacuous route is the canonical-exponent `CanonicalGroupLaws` (mod-L/canonical) with `instG`/`hadd` in `CanonicalGroupLawMigration`/`Ed25519CanonicalCapstone`, which does not use this unrestricted `affineBase` statement. The Lean file header and matrix row 33 were updated accordingly; no theorem statement was changed and no axiom/sorry/native_decide was added.

Shipped via remediation PR #659 (squash merge d2d3b1ee2).

- **PR:** #659


### 2026-12-20 -- Row 1 (hierarchical BFT): measured-claim scope recorded

`fully_formalized (single-tier arithmetic guard and machine-checked disproof); Chernoff tail bound proved only under an idealized i.i.d. Bernoulli committee model; runtime assignment is deterministic and test-only (see row 48); hierarchical_bookkeeping_and_selection_replay_validated_via_trace (structural only; does not confirm the Chernoff tail bound, see Notes); chernoff_bound_statistical_sanity_check_added (empirical regression tripwire at CI-feasible scale, NOT machine-checked verification of the deployment-scale bound, see Notes)` -> `fully_formalized (single-tier arithmetic guard and machine-checked disproof); model_verified (Chernoff tail bound proved only under an idealized i.i.d. Bernoulli committee model, not a deployment guarantee); runtime assignment is a VRF sortition approximation, not a Lean instantiation (see rows 48/51); no hypergeometric Chernoff bound is proved (row 48)`

Records the measured-claim split without changing the leading taxonomy id: the deterministic global-composition claim remains false (machine-checked counterexample), while the Chernoff bound is explicitly a model result about the i.i.d. Bernoulli committee model, not a deployment or global Byzantine-fraction guarantee. The runtime election is now a VRF approximation (row 51), not a Lean instantiation. No hypergeometric Chernoff bound is added; row 48 formalizes the sampler layer but still consumes a supplied tail. Residual items are listed in the row Notes and in docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md (adaptive corruption, grinding, Byzantine orchestrator, beacon hardness, full selection safety without clustering, sybil resistance without identity binding, VRF-to-Go refinement gap).

- **PR:** #663

### 2026-12-20 -- Row 17 (hierarchical Multi-Krum guard): measured-claim scope recorded

`fully_formalized` (deterministic counting) and `model_verified` (conditional on an idealized i.i.d. Bernoulli assignment; no committee assignment exists in the deployed path; see row 48) -> `fully_formalized` (deterministic counting) and `model_verified` (probabilistic bound on the runtime's `n > 2f+2` precondition under an idealized i.i.d. Bernoulli assignment; runtime assignment is a VRF sortition approximation, not a Lean instantiation; see rows 48/51)

The deterministic `fractionSafe` composition is unchanged. The probabilistic half is restated as the model bound on the runtime's own `n > 2f+2` precondition, not connected to a runtime randomness source, and the row now names the VRF election as an empirical approximation rather than a Lean instantiation. The row still does not claim selection safety (row 19) or that the runtime computes `fractionSafe`. Residuals are recorded in the row Notes and in the measured-claim boundary document.

- **PR:** #663

### 2026-12-20 -- Row 19 (Multi-Krum selection safety): measured-claim scope recorded

`fully_formalized` under the stated model; **not** unconditional -> `fully_formalized` under the stated model; not unconditional (the runtime election supplies committee assignment only as an empirical VRF approximation, rows 48/51, so this selection result is not about the deployed assignment)

The selection theorem remains model-conditional under the clustering/separation assumption; the update only records that the runtime election supplies assignment as an empirical VRF approximation, so this row is not about the deployed assignment. No unconditional selection safety, adversarial-cluster-placement proof, or VRF-to-Go refinement is claimed. Residuals are recorded in the row Notes and in the measured-claim boundary document.

- **PR:** #663

### 2026-12-20 -- Row 48 (committee-selection bias model): measured-claim scope recorded

`arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; assignment model NOT instantiated by the runtime` -> `arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; the runtime assignment is a VRF sortition approximation, not a Lean instantiation of this model (row 51); adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized`

The earlier runtime-election blocker note is superseded by the implemented VRF election (row 51): the Lean assignment model is still not instantiated by the runtime, and the VRF election is an empirical approximation, not a Lean instantiation. No Chernoff/Hoeffding bound on the hypergeometric tail is added; `tail` remains a supplied input. Adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized, and the residual list is recorded in the row Notes and in the measured-claim boundary document.

- **PR:** #663

### 2026-12-20 -- Row 51 (committee election runtime replacement): measured-claim scope recorded

`empirically_verified_integration` -> `empirically_verified_integration` (fail-closed election and no silent fallback; empirical only, not a Lean instantiation or VRF-to-Go refinement)

Records the runtime side of the measured claim: under-quorum rounds skip instead of falling back to an unelected set, and aggregation uses only elected nodes. The status id is unchanged; the parenthetical makes the fail-closed/no-silent-fallback behavior explicit while keeping the row at empirical integration. This is not a Lean theorem, not a VRF-to-Go refinement, and not evidence for adaptive-corruption/grinding/Byzantine-orchestrator resistance or sybil resistance without identity binding. Residuals are recorded in the row Notes and in the measured-claim boundary document.

- **PR:** #663

### 2026-12-20 -- Row 1 (hierarchical BFT): #664 runtime skip evidence recorded

`fully_formalized (single-tier arithmetic guard and machine-checked disproof); model_verified (Chernoff tail bound proved only under an idealized i.i.d. Bernoulli committee model, not a deployment guarantee); runtime assignment is a VRF sortition approximation, not a Lean instantiation (see rows 48/51); no hypergeometric Chernoff bound is proved (row 48)` -> `fully_formalized (single-tier arithmetic guard and machine-checked disproof); model_verified (Chernoff tail bound proved only under an idealized i.i.d. Bernoulli committee model, not a deployment guarantee); runtime assignment is a VRF sortition approximation, not a Lean instantiation (see rows 48/51); no hypergeometric Chernoff bound is proved (row 48); runtime #664 (empirical, not Lean) adds a committee-bounded aggregation path that skips when the local Multi-Krum guard is unsatisfiable (see row 51); this adds no Lean theorem and does not change the deterministic disproof`

Records the merged runtime #664 behavior for the row-1 guard: the committee-bounded path skips when its local Multi-Krum guard is unsatisfiable (`TestCommitteePathSkipsWhenLocalGuardUnavailable`, reason `aggregation_rejected`) and rejects non-finite/dimension-mismatched gradients. This is runtime evidence only; it adds no Lean theorem, does not change the deterministic disproof, and does not turn the Chernoff model result into a deployment or global Byzantine-fraction guarantee. Residuals are unchanged (adaptive corruption, grinding, Byzantine orchestrator, beacon hardness, full selection safety without clustering, sybil resistance without identity binding, VRF-to-Go gap, and no hypergeometric Chernoff bound).

- **PR:** #665

### 2026-12-20 -- Row 17 (hierarchical Multi-Krum guard): #664 precondition enforcement recorded

`fully_formalized` (deterministic counting) and `model_verified` (probabilistic bound on the runtime's `n > 2f+2` precondition under an idealized i.i.d. Bernoulli assignment; runtime assignment is a VRF sortition approximation, not a Lean instantiation; see rows 48/51) -> `fully_formalized` (deterministic counting) and `model_verified` (probabilistic bound on the runtime's `n > 2f+2` precondition under an idealized i.i.d. Bernoulli assignment; runtime assignment is a VRF sortition approximation, not a Lean instantiation; see rows 48/51); runtime #664 enforces the same precondition by skipping when n <= 2f+2 instead of weakening f (empirical, not Lean)`

Records that `aggregateCommittee` keeps the configured f only when n > 2f+2 and otherwise skips with `aggregation_rejected`, and that `committeeQuorum` is max(committee size, tier quorum). The deterministic `fractionSafe` composition and the model bound are unchanged; the row still does not connect the bound to a runtime randomness source, does not make the runtime compute `fractionSafe`, and leaves the credited-weight accounting unlinked to `HTree.fractionSafe`.

- **PR:** #665

### 2026-12-20 -- Row 19 (Multi-Krum selection safety): #664 runtime scope recorded

`fully_formalized` under the stated model; not unconditional (the runtime election supplies committee assignment only as an empirical VRF approximation, rows 48/51, so this selection result is not about the deployed assignment) -> `fully_formalized` under the stated model; not unconditional (the runtime election supplies committee assignment only as an empirical VRF approximation, rows 48/51, so this selection result is not about the deployed assignment); runtime #664 adds identity-bound committee aggregation and fail-closed skips, which neither instantiate nor strengthen this selection-safety result (empirical, not Lean)`

Records that #664's committee-bounded aggregation uses the same Multi-Krum selection path but only over an elected, identity-bound committee, and skips when the local guard is unsatisfiable. This does not instantiate the clustering/separation model, does not establish selection safety for the deployed assignment, and does not close the VRF-to-Go refinement gap. No unconditional selection safety or adversarial-cluster-placement proof is claimed.

- **PR:** #665

### 2026-12-20 -- Row 48 (committee-selection bias model): #664 transport-level identity binding recorded

`arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; the runtime assignment is a VRF sortition approximation, not a Lean instantiation of this model (row 51); adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized` -> `arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; the runtime assignment is a VRF sortition approximation, not a Lean instantiation of this model (row 51); adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized; runtime #664's NodeKeyRegistry/signed wire is transport-level identity binding, not a PMF-level model (empirical, not Lean)`

Records that `NodeKeyRegistry` and the signed v2 wire add transport-level identity binding (one key per NodeID, equivocation/duplicate exclusion) but no PMF-level adversary-versus-sampler model. No Chernoff/Hoeffding bound on the hypergeometric tail is added and `tail` remains a supplied input; adaptive corruption, grinding, a Byzantine orchestrator, beacon hardness, full selection safety without clustering, sybil resistance without identity binding, and the VRF-to-Go gap remain residuals.

- **PR:** #665

### 2026-12-20 -- Row 51 (committee election runtime replacement): #664 identity-bound aggregation and fail-closed skips recorded

`empirically_verified_integration` (fail-closed election and no silent fallback; empirical only, not a Lean instantiation or VRF-to-Go refinement) -> `empirically_verified_integration` (fail-closed election and no silent fallback; empirical only, not a Lean instantiation or VRF-to-Go refinement); #664 adds identity-bound committee aggregation (quorum max(committee, tier), skip when n <= 2f+2 with reason aggregation_rejected, structured evidence/stats) to the empirical runtime path (no Lean change)`

Records the merged #664 runtime surface on the empirical row-51 path: `internal/federation/committee_identity.go` (NodeKeyRegistry, signed v2 wire, equivocation/duplicate exclusion), `internal/federation/rpc_handler.go` (`aggregateCommittee` skip when n <= 2f+2, quorum max(committee, tier), structured evidence/stats), `wire.go` v2/v1 handling, and 20 passing committee-path tests plus negative controls; constructors fail closed without a registry. The status id is unchanged; the parenthetical extends the recorded runtime scope. This remains empirical integration, not a Lean theorem or VRF-to-Go refinement, and is not evidence for adaptive corruption, grinding, Byzantine-orchestrator resistance, or sybil resistance without identity binding. Residuals unchanged: beacon hardness, adaptive corruption, grinding, Byzantine orchestrator, full selection safety without clustering, sybil resistance without identity binding, and the VRF-to-Go refinement gap.

- **PR:** #665

### 2026-12-23 -- Row 48 (committee-selection bias model): hypergeometric Chernoff bound and union-bound instantiation proved

`arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; the runtime assignment is a VRF sortition approximation, not a Lean instantiation of this model (row 51); adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized; runtime #664's NodeKeyRegistry/signed wire is transport-level identity binding, not a PMF-level model (empirical, not Lean)` -> `arithmetic_bias_bounds_proved; hypergeometric_sampler_model_proved; hypergeometric_chernoff_bound_proved; hypergeometric_biased_union_bound_proved; the runtime assignment is a VRF sortition approximation, not a Lean instantiation of this model (row 51); adaptive corruption, grinding, and a Byzantine orchestrator remain unformalized; runtime #664's NodeKeyRegistry/signed wire is transport-level identity binding, not a PMF-level model (empirical, not Lean)`

Records that `LeanFormalization/HypergeometricCommittee.lean` now proves `hypergeometricTail_le_chernoff` (from the hypergeometric MGF dominance `hypergeometricMGF_le`), and `LeanFormalization/CommitteeSelection.lean: hypergeometric_biased_union_bound` instantiates `biased_union_bound` with that tail, so the row's per-committee tail is derived rather than a supplied input. `LeanFormalization/CommitteeSamplingModel.lean` adds the uniform without-replacement committee model and a labeled hypothetical non-degenerate instantiation (N = 1000, K = 100, c = 5, k = 3) where the bound is < 1; the 200-way union is vacuous at that scale. The parameterization gap is recorded: the documentation gives no distinct candidate-pool size N (the 50,000 figure is a binomial scale parameter, and c = N is degenerate), and the runtime committee size 5 vs. the 50,000 scale scenario are different models. No Status tier is promoted; the leading id remains `arithmetic_bias_bounds_proved`.

- **PR:** this pull request (integration after #719)

### 2026-12-23 -- Row 1 (single-tier Byzantine guard and hierarchical composition): status-cell clarification only

`fully_formalized ...; model_verified ...; runtime assignment is a VRF sortition approximation, not a Lean instantiation (see rows 48/51); no hypergeometric Chernoff bound is proved (row 48); runtime #664 ...; this adds no Lean theorem ...` -> `fully_formalized ...; model_verified ...; runtime assignment is a VRF sortition approximation, not a Lean instantiation (see rows 48/51); row 48 proves the hypergeometric Chernoff bound for the static uniform c-subset model (2026-12-23), not a runtime guarantee; runtime #664 ...; this adds no Lean theorem ...`

Status-cell text update only; the leading status ids (`fully_formalized`, `model_verified`) are unchanged. Row 48 now proves the hypergeometric Chernoff bound and biased union bound for the static uniform c-subset model, replacing the stale "no ... proved (row 48)" parenthetical; row 1 still does not instantiate runtime VRF assignment. No tier change.

- **PR:** this pull request (integration after #719)

### 2026-12-23 -- Row 52 (VRF-to-Go election-path refinement): structural refinement added

Not present -> `structural_refinement` (preimage/domain-separation and selection refinement under a parameterized digest; conditional `goPath_correspondence` under hHash/hRoot; SHA-256/VRF/Go-byte/String/UTF-8/length hypotheses remain; runtime row 51 is empirical).

New refinement row for the full VRF-to-Go path: Lean preimages/injectivity/domain separation and the executable oracle selection, plus a conditional correspondence theorem; the Go differential test exercises the full ElectCommittee path against an independent reference (326 subtests, 0 failures). No SHA-256/VRF/Go-binary proof; row 51 remains empirical.

- **PR:** #738

### 2026-12-23 -- Row 48 (committee-selection bias model): non-degenerate control/triple evidence and post-hoc adversary demotion

`... ; 2026-12-23 (this PR): non-degenerate tail/control/triple evidence and a labeled hypothetical N=1000 instantiation; post-hoc adaptive adversary demoted to failure probability 1, so all tail/Chernoff/union-bound claims are void for post-hoc adaptive choice and only fixed pre-draw Byzantine sets are claimed` -> same status id `arithmetic_bias_bounds_proved` with the appended control/triple/post-hoc-demotion text.

Adds the non-degenerate control triple N=10>K=4>c=3>k=1 (11/42 vs 992/3125; k=2 flip 31/42 vs 2072/3125), the T=4/T=5 union-bound threshold (max non-vacuous T = 4), the labeled hypothetical N=1000/K=100/c=5/k=3 instantiation (0.00836578 vs 0.20131375), and the explicit demotion of the post-hoc adaptive adversary: a fixed post-hoc Byzantine set has failure probability exactly 1, so all tail/Chernoff/union-bound claims are void for post-hoc adaptive choice; fixed pre-draw Byzantine sets remain the closed scope. No Status tier is promoted; the leading id remains `arithmetic_bias_bounds_proved`.

- **PR:** #741

### 2026-12-23 -- Row 53 (federation committee aggregation path): structural refinement plus fixed-vector Go differential

Not present -> `structural_refinement` (exact rational/real model for `aggregateCommittee -> MultiKrumAggregate -> mean`; `cADecrement_eq_self_of_guard`, `cA_aggregate_of_guard`, `cA_reject_of_neg_guard`, `cA_reject_iff`, `cA_aggregate_eq_configured`, `cA_aggregate_leaves_two_out`, `nodup_take_of_nodup`, `cARanked_perm`, `cARanked_length`, `cASelected_length`, `cAAggregate_eq_mean`, `cAAggregate_eq_mkAggregate`, `cAAggregate_eq_sum_div`, `cAAggregate_perm`, `cAAggregate_float_refines`, and the Lean side lemmas; `committeeGradients` opaque).

New row for the federation aggregation path: Lean compositional refinement of the configured aggregation/rejection path plus a fixed-vector Go differential test (n8/f2, n8/f1, n16/f2, n32/f14) and rejection tests. No Go-binary proof; committeeGradients opaque; float64 equality only on fixed dyadic vectors; the four fixed vectors do not exhaustively cover the n <= 2f+2 rejection boundary beyond the fixed cases.

- **PR:** #741

### 2026-12-23 -- Row 54 (adversarial robustness of the committee election/aggregation path): demoted; toy model plus empirical attack

Not present -> `model_verified` (toy PMF-level model; demoted: no runtime/formal security claim; empirical attack + toy model only).

Demotes D54 ("robust against adaptive corruption, beacon grinding, and colluding committees"): the fixed-pool wait is 1/114 per epoch vs the i.i.d. 0.026611875, adaptive success after 100 epochs exceeds 1/2 and the i.i.d. value; a trusted single-key signer can grind 12 trials to force an exact 3/5 committee; and an elected 3/5 corrupt committee publishes the corrupt mean (epoch 118 `[3.5 -2 7.25]`) while the 1-corrupt control publishes `[0 0 0]`. Retained narrow claims: malformed/under-quorum input rejected, one authenticated gradient per NodeID, no unelected fallback. No runtime proof, no production break, no liveness/skip/equivocation/partition/admission claim.

- **PR:** #741

### 2026-12-28 -- Row 22 (ZKCircuit spec-vs-implementation refinement): the AGM structure is refuted for the implementation predicate, the vacuous theorem is removed, and the refinement is restated on the honest locus

`structural_refinement; knowledge soundness stated conditional on an explicit AGM structure` -> `structural_refinement; the AGM knowledge-soundness structure is refuted for the implementation predicate (machine-checked) and the soundness direction is restated on the honest locus, where it is unconditional`

External audit 2026-12-28 (F1 / #792) established that `Groth16KnowledgeSound`, as stated about this module's `weightImplVerify`, is not merely unproved but **false**: that predicate mirrors the debinding half of `VerifyWeightProofAgainst`, not the Groth16 pairing check that enforces `WeightRelation`'s range, norm and length conjuncts, and `weight_impl_accepts_without_relation` already exhibited an accepted `(stmt, proof)` pair with no witness. `weight_impl_knowledge_sound` therefore held only vacuously from `False` and is **removed**; `groth16KnowledgeSound_uninhabited` is the new machine-checked regression assertion; the soundness direction is restated as `weight_impl_external_soundness_composition` plus its consistent instantiation; and `weight_honest_statement_iff_relation` proves the honest locus is exactly the satisfiability locus of `WeightRelation`, so the restriction is the largest one on which the refinement can hold. The AGM obligation is not discharged as a proof (it is a hardness assumption for the deployed verifier and a falsehood for this predicate) -- it is discharged from the refinement and disclosed as refuted; `Groth16KnowledgeSound` is now a standing assumption of no row and has left the README / EXTERNAL_AUDIT_SCOPE standing-assumption list (5 -> 4).

- **PR:** #797
