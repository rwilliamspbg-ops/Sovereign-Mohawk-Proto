# Negative result: deterministic hierarchical Multi-Krum composition is false

**Status:** documented negative result, machine-checked in Lean. This is a
*reported failure of a proposed theorem*, not a limitation discovered in
deployment. Every factual claim below points to its traceability-matrix row or
to an evidence file; where an external bibliographic reference would be needed,
the text says `TODO(citation)` instead of inventing one.

## 1. The statement that was disproved

The proposed claim was the deterministic one: *if every tier of a hierarchical
Multi-Krum tree passes its local honest-majority guard, then the global
Byzantine fraction is bounded strictly below one half* (the profile number
historically quoted as 5/9 ≈ 55.5%). The refutation is the machine-checked
theorem `hierarchical_composition_counterexample` in
[`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean),
recorded in **matrix row 1** of
[`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md).
It is a concrete finite tree, not an asymptotic or probabilistic argument.

Two related claims are also corrected in row 1: an earlier unconditional
existential (`∃ f_global ≥ 555/1000`) held for any input regardless of the
system and proved nothing; the surviving single-tier results are explicitly
**guard-dependent** (`9f < 5n` or `2f < n`) arithmetic for a given tier. See
row 1's Notes column and the header of
[`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean).

`TODO(citation)`: bibliographic reference for the 5/9 profile guard and for the
original composition conjecture, if an external provenance is required. The
in-repo evidence is matrix row 1 and the theorem cited above.

## 2. The counterexample tree

The witness is defined in
[`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean)
(`hierarchical_counterexample_A`, `hierarchical_counterexample_B`,
`hierarchical_counterexample_Root`; matrix row 1):

```text
Root = node [ A, B ]
  A   = node [ honest, honest, Byzantine ]     (3 leaves, 1 Byzantine)
  B   = node [ Byzantine, Byzantine ]          (2 leaves, 2 Byzantine)
```

The predicates are `HTree.totalLeaves`, `HTree.byzantineLeaves`,
`HTree.safeLeafWeight` and `HTree.safe` in the same file (row 1). The machine
computation gives:

| Subtree | Total leaves | Byzantine leaves | Credited weight (`safeLeafWeight`) | Locally `safe`? |
| :-- | --: | --: | --: | :-- |
| `A` | 3 | 1 | 2 | yes (`2*2 = 4 > 3`) |
| `B` | 2 | 2 | 0 | no (`0 > 2` is false) |
| `Root` | 5 | 3 | 3 (all of `A`, none of `B`) | yes (`2*3 = 6 > 5`) |

Theorems `hierarchical_counterexample_A_safe`,
`hierarchical_counterexample_B_not_safe`, `hierarchical_counterexample_Root_safe`
and `hierarchical_composition_counterexample` in the same file (matrix row 1)
establish each row and the final contradiction: `Root.safe` holds while
`¬ (2 * Root.byzantineLeaves < Root.totalLeaves)` — 3 of 5 leaves, i.e. 60%,
are Byzantine.

## 3. Why local guards do not compose: full-weight credit to gate-passing committees

`HTree.safeLeafWeightList` in
[`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean)
(matrix row 1) credits a child that passes its own local majority check with
its **full** leaf count, and credits a child that fails with zero. This is the
entire mechanism of the failure, stated in **matrix row 17's Notes column**:

> `HTree.safe` credits a child that passes its local guard its FULL leaf weight
> regardless of how close to 50% Byzantine it is internally — that is the
> mechanism that breaks composition.

In the tree above, `A` passes locally with two honest leaves out of three but
is credited all three at `Root`, so its single Byzantine leaf is laundered into
"honest" weight. `B` fails locally and is credited nothing, so its two
Byzantine leaves vanish from the accounting entirely. The root is then 3/5
"safe" by credited weight while being 3/5 Byzantine by actual count. No choice
of per-tier threshold fixes this, because the credited-weight rule discards the
child's internal Byzantine count before aggregating; row 1's Notes column
records that the composition failure is independent of the threshold choice.

This is a statement about the *accounting rule*, not about Go's
`MultiKrumSelect`: the Go↔Lean correspondence remains empirical (matrix row 1,
Notes column).

## 4. What replaced it

### 4.1 A deterministic predicate that does compose

`HTree.fractionSafe t := 2 * t.byzantineLeaves < t.totalLeaves` in
[`proofs/LeanFormalization/ProtocolSafety.lean`](../proofs/LeanFormalization/ProtocolSafety.lean)
is stated about **actual counts** rather than credited weight. The theorem
`HTree.fractionSafe_node_of_forall` proves it composes over nonempty children
(strict inequalities sum), and `hierarchical_counterexample_safeButFractionUnsafe`
restates the counterexample tree showing both that `safe` holds at the root and
that `fractionSafe` does not — for the root and for child `B`. All three are
**matrix row 17** (`fully_formalized`, deterministic counting).

Scope limit stated in row 17: "`fractionSafe` composing is a statement about
counts, not a proof that the runtime computes them — the runtime does not know
which nodes are Byzantine." The module's "What is not claimed" section in
[`proofs/LeanFormalization/ProtocolSafety.lean`](../proofs/LeanFormalization/ProtocolSafety.lean)
says the same.

### 4.2 A probabilistic repair under a stated sampling model

Under an explicit model — each node independently Byzantine with probability
`p` (i.i.d. Bernoulli), which is the model `chernoff_hierarchical_bound`
already assumes — the Byzantine count in a committee of size `c` is
`Binomial(c, p)`. Go's `MultiKrumSelect` refuses to run unless `n > 2f + 2`
(`internal/multikrum.go`, cited by **matrix row 17**); `guardThreshold c =
(c-1)/2` and `guardThreshold_correct` prove this precondition fails exactly
when the realized count reaches the threshold. `multikrum_guard_failure_prob`
then bounds the probability that **any** of `T` committees violates the
runtime's own precondition, and `multikrum_guard_failure_deployment_scale`
gives `≤ 400/10^1000` at 200 committees of 50,000 nodes with a 10% Byzantine
rate. See **matrix row 17** and
[`proofs/LeanFormalization/ProtocolSafety.lean`](../proofs/LeanFormalization/ProtocolSafety.lean)
(theorems at lines 131, 155, and 167).

Row 1 separately records `chernoff_hierarchical_bound_deployment_scale`:
`≤ 200/10^1000` at the 25,000 majority-breaking threshold, in
[`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean).
Both are mathematical bounds under the stated model, not measured failure
rates.

`TODO(citation)`: bibliographic source for the Chernoff-bound inequality
instantiated by `chernoffBoundZ` (machine-checked statement in
[`proofs/LeanFormalization/Theorem4ChernoffBounds.lean`](../proofs/LeanFormalization/Theorem4ChernoffBounds.lean),
cited by matrix row 1).

### 4.3 What is still open

Selection safety — whether Multi-Krum's *selection*, not merely its
precondition, is safe — is tracked in **matrix row 19** under an explicit
clustering/separation model, and is not settled by this negative result or its
repair (row 17 Notes; module docstring in
[`proofs/LeanFormalization/ProtocolSafety.lean`](../proofs/LeanFormalization/ProtocolSafety.lean)).
The "10M" figure is a parameter in the Lean theorem statements, not a deployed
scale; the actual scale evidence is listed in the root
[`README.md`](../README.md) under "Scale, honestly stated".

## 5. Evidence index

| What | Where |
| :-- | :-- |
| Disproof, single-tier guard theorems, Chernoff repair | matrix row 1 of [`proofs/FORMAL_TRACEABILITY_MATRIX.md`](../proofs/FORMAL_TRACEABILITY_MATRIX.md); [`proofs/LeanFormalization/Theorem1BFT.lean`](../proofs/LeanFormalization/Theorem1BFT.lean) |
| Counterexample tree and credited-weight rule | `hierarchical_composition_counterexample`, `HTree.safeLeafWeightList` in `Theorem1BFT.lean` (row 1) |
| `fractionSafe`, corrected composition, probabilistic repair | matrix row 17; [`proofs/LeanFormalization/ProtocolSafety.lean`](../proofs/LeanFormalization/ProtocolSafety.lean) |
| Runtime precondition `n > 2f + 2` | `internal/multikrum.go` (row 17 runtime evidence cell) |
| Selection-safety scope limit | matrix row 19 |
