# Runtime credited-weight accounting vs Lean `HTree.fractionSafe`

**Status:** adds a Go-side accounting correspondence and a test/report. It does
**not** close the residual recorded in `docs/CLAIM_BOUNDARY_MEASURED_HIERARCHICAL_BFT.md`
(§4.8) or `docs/research/mcp_measured_claim_brief.md`: no Lean refinement, no new
Lean theorem, and no claim that the runtime computes `fractionSafe` or inherits
its composition. The residual remains open.

## Why this correspondence and not a Lean refinement

The runtime does not compute `fractionSafe`, and it cannot: it never observes
which nodes are Byzantine. What it does compute is a credited-weight accounting
(`SafeLeafWeight`) plus per-tier actual counts (`TotalLeaves`,
`ByzantineLeaves`). The Lean side has two different predicates:

* `HTree.safe` (`proofs/LeanFormalization/Theorem1BFT.lean:224`) — credited
  weight, `2 * safeLeafWeight > totalLeaves`. This is the rule that fails to
  compositionally bound the global Byzantine fraction.
* `HTree.fractionSafe` (`proofs/LeanFormalization/ProtocolSafety.lean:66`) —
  actual counts, `2 * byzantineLeaves < totalLeaves`. This one composes
  (`HTree.fractionSafe_node_of_forall`, `:86`).

The runtime's per-tier accounting is the Lean node accounting for `safe`, and
its recorded counts are exactly the inputs `fractionSafe` needs. The useful,
honest bridge is therefore an accounting correspondence: the runtime's recorded
numbers are the Lean numbers, and the runtime's verdict is `safe`, not
`fractionSafe`. This PR proves that correspondence in Go and demonstrates the
divergence; it does not turn it into a Lean theorem.

## Mapping

| Lean declaration | Go test-side port | Runtime code path | What the test asserts |
|---|---|---|---|
| `HTree.totalLeaves` (`Theorem1BFT.lean:185`) | `leanHTree.totalLeaves` | `RunRound` accumulates `len(cr.Labels)` per committee (`simulator.go:188-190`) into `TierResult.TotalLeaves` | runtime total == Lean total on real rounds and on constructed tiers |
| `HTree.byzantineLeaves` (`:196`) | `leanHTree.byzantineLeaves` | `TierResult.ByzantineLeaves` accumulates ground-truth labels (`:189`) | runtime byzantine count == Lean count |
| `HTree.safeLeafWeight` (`:210`) | `leanHTree.safeLeafWeight` | `TierResult.SafeLeafWeight` credits a committee its full leaf count only when `CommitteeResult.LocallySafe` (`simulator.go:190`) | runtime credited weight == Lean credited weight |
| `HTree.safe` (`:224`) | `leanHTree.safe` | per-tier gate `2*SafeLeafWeight > TotalLeaves` (`simulator.go:193`) | runtime per-tier gate == Lean `safe` |
| `HTree.fractionSafe` (`ProtocolSafety.lean:66`) | `leanHTree.fractionSafe` | not computed by the runtime; derived by the test from `TierResult.ByzantineLeaves`/`TotalLeaves` | derived predicate == Lean `fractionSafe`; divergence classes documented |
| `HTree.fractionSafe_node_of_forall` (`ProtocolSafety.lean:86`) | exhaustive Go sweep over n=1..7 | n/a | composition holds in the port; exact divergence counts pinned |
| `hierarchical_counterexample_safeButFractionUnsafe` (`ProtocolSafety.lean:111`) | A/B tree in the test | n/a | root safe ∧ root fraction-unsafe ∧ child B fraction-unsafe |

Two runtime details matter for the mapping:

1. `CommitteeResult.LocallySafe` (`simulator.go:278`) is the **count-based**
   rule `2*(len-labels - byz) > len`. At a committee whose children are leaves,
   `HTree.safeLeafWeight` equals the honest count, so `safe` and `fractionSafe`
   coincide there — which is why the existing comment can say `LocallySafe`
   mirrors `HTree.safe`.
2. The tier level is different: `RunRound` credits a safe committee its **full**
   leaf count (`simulator.go:190`), which is the credited-weight rule, not the
   count rule. That is where `safe` and `fractionSafe` diverge. `RootSafe`
   (`simulator.go:71-76,209`) is the conjunction of the per-tier safes, not a
   recursive fold over tiers; the topology doc (`internal/hbft/committee.go`)
   states tiers are independent groups, so a recursive root is not the runtime's
   semantics.

## Controls and results

Focused run: `go test ./internal/hbft/ -run 'TestRuntimeCreditedWeight' -v -count=1`
(all five tests pass; ~0.14s).

| Test | Control | Observed |
|---|---|---|
| `..._MatchesLeanAccountingOnRealRounds` | positive: real `Simulator.RunRound`, 3 tiers × 4 committees × 11 nodes, seed 7 | per-tier totals/credited weight equal the Lean port; per-tier gate equals Lean `safe`; `RootSafe` equals the conjunction; fractionSafe derived from runtime counts equals Lean `fractionSafe` (e.g. tier 0: 44 total, 16 byz, 33 credited, safe+ fraction-safe; root 132/44) |
| `..._SafeTierCanBeFractionUnsafe` | negative: three 11-node committees (6 honest/5 byz, 6/5, 0/11) | runtime gate `true`, `fractionSafe=false` (21/33 byz, credited 22) |
| `..._FractionSafeTierCanBeUnsafe` | negative, converse: two 11-node committees (10/1, 5/6) | runtime gate `false`, `fractionSafe=true` (7/22 byz, credited 11) |
| `..._NaturalDivergenceInRealRun` | negative, end-to-end: real seed 38, one tier of three 11-node committees at 0.6 Byzantine | runtime gate `true`, `fractionSafe=false` (19/33 byz, credited 22), `RootSafe=true` |
| `..._LeanPredicateChecksAndExhaustivePin` | positive/negative: leaf cases, the Lean A/B counterexample, the converse witness, exhaustive `fractionSafe_node_of_forall` sweep, exact counts | all pass; pin n=1..7: safe&fraction 1/1/2/4/16/45/196, safe&!fraction 0/0/0/1/2/15/36, !safe&fraction 0/0/2/6/32/87/508, neither 1/3/4/21/46/237/668 |

The exhaustive sweep covers all unordered full binary trees with 1..7 leaves and
all labelings (1,934 tree/labeling pairs in total). It pins the Go port's
behavior, not a Lean theorem: the Lean specification is the definition, and the
pin is a regression net for the port. Both divergence classes are common, not
pathological: 54 trees are `safe ∧ ¬fractionSafe` and 635 are
`¬safe ∧ fractionSafe` over n≤7, so the correspondence is not an equivalence in
either direction.

The real-run natural-divergence test is deterministic (the simulator is seeded;
`TestSimulator_DeterministicGivenSeed` covers that property) and uses a
configuration the runtime accepts: 11-node committees give `f=4` and satisfy
`n > 2f+2` (11 > 10). It records the divergence on the production accounting
path; it does not estimate how often such a draw occurs, and the 0.6 Byzantine
rate is a test parameter, not a deployment claim.

## What is claimed

* The runtime's recorded per-tier accounting (`TotalLeaves`,
  `ByzantineLeaves`, `SafeLeafWeight`) is structurally the Lean node accounting
  for `HTree.safe`, and the runtime's per-tier gate is Lean `safe` on the same
  tree.
* `RootSafe` is the conjunction of per-tier `safe`, not the recursive root safe.
* `fractionSafe` is derivable from the runtime's own recorded counts, but the
  runtime does not compute it; on the same accounting the two predicates disagree
  in both directions, including in a real seeded run.
* The Lean `fractionSafe_node_of_forall` composition property holds in the Go
  port over the exhaustive small domain, and the Lean counterexample's verdict
  reproduces exactly.

## What is not claimed

* No Lean module was added or changed, no Lean theorem was proved or cited as
  newly proved, and no `#print axioms` result is claimed.
* No claim that the runtime computes `fractionSafe`, that it should, or that it
  inherits `fractionSafe`'s composition.
* No claim that the residual is closed, narrowed, or retiered; the residual text
  in the measured-claim docs is unchanged by this PR.
* No production, deployment-scale, frequency, or probability claim: the natural
  divergence is one seeded configuration, and the synthetic controls use label
  configurations, not measured event rates.
* No claim of machine-checked cross-language equality: the Go port is a test
  oracle mirroring the Lean definitions, not a refinement.

## Residual status and what closing it would take

Open. A real closure would need a Lean module that models the runtime's
accounting (the tier aggregation and the credited-weight rule) as a refinement
and a proof connecting that model to `HTree.fractionSafe` — or a runtime change
that computes counts and a corresponding refinement. Neither is done here, and
no Lean code, matrix, status, transition, or merge-gate file was touched.

## Reproduction

```sh
go test ./internal/hbft/ -run 'TestRuntimeCreditedWeight' -v -count=1
go test ./internal/hbft/ -count=1        # full package, ~16s
go vet ./internal/hbft/
go build ./...
```

Files: `internal/hbft/runtime_credited_weight_fraction_safe_test.go` (test and
Lean port), this report. No production code changes.