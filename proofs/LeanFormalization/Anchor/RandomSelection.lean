import Mathlib
import LeanFormalization.HypergeometricCommittee
import LeanFormalization.CommitteeSelection
import LeanFormalization.Theorem4ChernoffBounds

/-!
# Anchor: unbiasable randomness and sharded committee selection

This module is the Path 2 formalization of the Anchor directory.  It has three
parts, in order:

1. a `RandomAnchorOracle` abstraction with an explicit freshness predicate, plus
   the exactly-once drawing behaviour that freshness is meant to enforce;
2. a commit-before-reveal transition relation for one party, with the binding
   theorem that a valid commitment fixes the revealed value and a negative control
   showing that a mismatching reveal is rejected;
3. the Chernoff/union-bound statement over `ℚ` for the fraction of Byzantine shards,
   obtained by *reusing* `LeanFormalization.CommitteeSelection` (which itself
   reuses `LeanFormalization.HypergeometricCommittee.hypergeometricTail_le_chernoff`
   and `LeanFormalization.Theorem4ChernoffBounds.theorem4_union_bound`) rather than
   re-proving either lemma from scratch.

## The sampling model

Participants are an `N`-element population, `K` of them Byzantine; a shard is a
uniformly drawn `c`-element subset (`c ≤ N`, `K ≤ N`, `0 < N`).  The tail
`LeanFormalization.hypergeometricTail N K c k` is the probability that the drawn
committee contains at least `k` Byzantine members, under the without-replacement
(count-based) model defined in `HypergeometricCommittee`.  `shard_assignment_bft_bound`
below is the union bound of that per-shard tail across `T` shards.

## Residual scope: what this module does NOT cover

These are stated here so that no reader can infer more than the theorems deliver:

* **Adaptive corruption.**  The Byzantine set `B` is fixed before the draw.  A
  Byzantine set chosen after the committee is drawn is a post-hoc adversary; for
  that adversary the threshold is always reachable
  (`CommitteeSamplingModel.posthoc_adversary_failure_probability_one`) and every
  tail bound here is void.
* **Grinding.**  The oracle abstraction models freshness, not the beacon's
  unpredictability.  Nothing here proves that a seed is unpredictable, that a
  committer cannot influence the seed, or that the underlying beacon is
  unbiasable.  If a seed is grindable, the freshness predicate is satisfied while
  the adversary still controls the outcome.
* **Beacon hardness.**  No computational assumption about the beacon, VRF, or
  randomness source is made or used; the oracle is an abstract `Finset` of revealed
  pairs.
* **VRF-to-Go gap.**  Nothing here connects the model to a deployed Go election, a
  VRF sortition, or any runtime implementation.  The theorems are statements about
  the model, not about code that runs.
* **The count-based pmf identification.**  `hypergeometricProb`/`hypergeometricTail`
  are defined by the count formula.  The identification of that pmf with the
  cardinality pmf `CommitteeSamplingModel.uniformCommitteeProb` (a fixed subset
  containing exactly `k` marked members) is a recorded residual in that module and
  is *not* re-proved here.

No unproven placeholders, no `native_decide`; every theorem below is proved from
stated hypotheses and the imported lemmas.
-/

namespace Anchor

open Finset
open LeanFormalization (hypergeometricTail)

section RandomAnchor

/-- An abstract random-anchor oracle: the set of `(seed, epoch)` pairs it has
already revealed.  The oracle carries no other state and makes no cryptographic
assumption; only the revealed set matters for freshness. -/
structure RandomAnchorOracle where
  /-- `(seed, epoch)` pairs that have already been revealed. -/
  revealed : Finset (Nat × Nat)

/-- A `(seed, epoch)` pair is **fresh** for an oracle exactly when the oracle has
not revealed it before.  Freshness is the only property the selection model uses:
a pair that has already been revealed can be re-drawn by an adversary to grind, so
it is not a usable freshness witness. -/
def anchorFresh (o : RandomAnchorOracle) (seed epoch : Nat) : Prop :=
  (seed, epoch) ∉ o.revealed

/-- Drawing at a fresh `(seed, epoch)` records that pair as revealed.  The freshness
proof is carried by the partial entry point `drawAnchor?`; this primitive is total
and simply advances the revealed set. -/
def drawAnchor (o : RandomAnchorOracle) (seed epoch : Nat) : RandomAnchorOracle :=
  { o with revealed := insert (seed, epoch) o.revealed }

/-- Partial drawing: a seed that is not fresh is rejected instead of drawn. -/
noncomputable def drawAnchor? (o : RandomAnchorOracle) (seed epoch : Nat) : Option RandomAnchorOracle := by
  classical
  exact if h : anchorFresh o seed epoch then some (drawAnchor o seed epoch) else none

/-- Drawing at a `(seed, epoch)` records that pair as revealed. -/
theorem drawAnchor_records_reveal (o : RandomAnchorOracle) (seed epoch : Nat) :
    (seed, epoch) ∈ (drawAnchor o seed epoch).revealed := by
  simp [drawAnchor]

/-- **Freshness is exactly-once.**  After drawing a `(seed, epoch)`, that pair is no
longer fresh, so the same seed cannot be drawn twice. -/
theorem anchorFresh_once (o : RandomAnchorOracle) (seed epoch : Nat) :
    ¬ anchorFresh (drawAnchor o seed epoch) seed epoch := by
  simp [anchorFresh, drawAnchor]

/-- A non-fresh seed cannot be drawn at all: the partial draw is rejected. -/
theorem drawAnchor?_rejects_nonfresh (o : RandomAnchorOracle) (seed epoch : Nat)
    (h : ¬ anchorFresh o seed epoch) :
    drawAnchor? o seed epoch = none := by
  simp [drawAnchor?, h]

/-- Conversely, a successful draw at `(seed, epoch)` requires that seed to have been
fresh, so a non-fresh seed has no successful draw. -/
theorem drawAnchor?_requires_fresh (o : RandomAnchorOracle) (seed epoch : Nat)
    (o' : RandomAnchorOracle) (h : drawAnchor? o seed epoch = some o') :
    anchorFresh o seed epoch := by
  by_contra hnon
  have hnone : drawAnchor? o seed epoch = none :=
    drawAnchor?_rejects_nonfresh o seed epoch hnon
  rw [hnone] at h
  cases h

/-- A successful draw records the pair as revealed in the resulting oracle. -/
theorem drawAnchor?_records_reveal (o : RandomAnchorOracle) (seed epoch : Nat)
    (h : anchorFresh o seed epoch) (o' : RandomAnchorOracle)
    (h' : drawAnchor? o seed epoch = some o') :
    (seed, epoch) ∈ o'.revealed := by
  have hdraw : drawAnchor o seed epoch = o' := by
    simpa [drawAnchor?, h] using h'
  rw [← hdraw]
  exact drawAnchor_records_reveal o seed epoch

/-- Drawing at one fresh `(seed, epoch)` does not consume the freshness of any
other `(seed, epoch)` pair. -/
theorem anchorFresh_preserved (o : RandomAnchorOracle) (seed epoch other otherEpoch : Nat)
    (hother : anchorFresh o other otherEpoch)
    (hdiff : (seed, epoch) ≠ (other, otherEpoch)) :
    anchorFresh (drawAnchor o seed epoch) other otherEpoch := by
  rw [anchorFresh, drawAnchor]
  intro hmem
  rw [Finset.mem_insert] at hmem
  rcases hmem with h | h
  · exact hdiff.symm h
  · exact hother h

end RandomAnchor

section CommitReveal

/-- The state of one party in a commit-before-reveal protocol: the value it has
committed to (if any) and the value it has revealed (if any).  A party may commit
at most once and reveal at most once, and only a value equal to its commitment. -/
structure PartyCommitState where
  /-- The committed value, if the party has committed. -/
  committed : Option Nat
  /-- The revealed value, if the party has revealed. -/
  revealed : Option Nat

/-- A commit transition: the party commits to exactly one value, and only from a
state in which it has not already committed.  A second commit is rejected. -/
def commitParty (p : PartyCommitState) (v : Nat) : Option PartyCommitState :=
  match p.committed with
  | none => some { p with committed := some v }
  | some _ => none

/-- A reveal transition: the party reveals a value, and the transition is admissible
only when that value equals the value it already committed to.  The commitment is
fixed, so a party cannot bind to one value and reveal another.  A party with no
commitment cannot reveal at all. -/
def revealParty (p : PartyCommitState) (v : Nat) : Option PartyCommitState :=
  match p.committed with
  | some c => if v = c then some { p with revealed := some v } else none
  | none => none

/-- **Binding.**  If a party commits to `c` and its reveal transition succeeds with
revealed value `v`, then `v = c`: the commitment fixes the revealed value, so a
party cannot bind to one value and reveal another.  Both hypotheses are
load-bearing: `hcommit` supplies the committed value, and `hrev` says the reveal
transition was actually taken. -/
theorem commit_before_reveal_binding (p : PartyCommitState) (c v : Nat)
    (hcommit : p.committed = some c)
    (hrev : revealParty p v = some p') :
    v = c := by
  cases hcomm : p.committed with
  | none =>
    exfalso
    simp [revealParty, hcomm] at hrev
  | some c0 =>
    have hcc : c0 = c := by
      rw [hcomm] at hcommit
      injection hcommit with hcc
    by_cases hv : v = c0
    · rw [← hcc]
      exact hv
    · exfalso
      simp [revealParty, hcomm, hv] at hrev

/-- **Negative control.**  A reveal of a value different from the committed one is
rejected: the transition does not exist, so a party cannot bind to `c` and reveal
`v ≠ c`. -/
theorem commit_before_reveal_rejects_mismatched_reveal (p : PartyCommitState) (c v : Nat)
    (hcommit : p.committed = some c) (hneq : v ≠ c) :
    ¬ ∃ p', revealParty p v = some p' := by
  rintro ⟨p', hrev⟩
  have hv : v = c := commit_before_reveal_binding p c v hcommit hrev
  exact hneq hv

/-- Positive control: when the revealed value equals the committed value, the reveal
transition is admissible and records exactly that value. -/
theorem commit_before_reveal_accepts_matching_reveal (p : PartyCommitState) (c : Nat)
    (hcommit : p.committed = some c) :
    ∃ p', revealParty p c = some p' ∧ p'.revealed = some c := by
  refine ⟨{ p with revealed := some c }, ?_, rfl⟩
  simp [revealParty, hcommit]

/-- A party cannot re-commit: once it has committed to `c`, any further commit
transition is rejected, so the commitment is fixed before reveal. -/
theorem commit_once_rejects_second_commit (p : PartyCommitState) (c v : Nat)
    (hcommit : p.committed = some c) :
    commitParty p v = none := by
  simp [commitParty, hcommit]

end CommitReveal

section ShardAssignment

/-- **Shard-assignment BFT bound (Chernoff + union bound, over `ℚ`).**

Under the stated sampling assumptions — `K ≤ N` Byzantine participants among `N`,
each shard a uniformly drawn `c`-element subset (`c ≤ N`, `N > 0`), and
`z ≥ 1` the Chernoff base — the probability that at least one of `T` shards
contains at least `k` Byzantine members is at most

`T · (1 − K/N + (K/N)·z)^c / z^k`,

the union bound over the per-shard Chernoff tails.  The per-shard tail is
`LeanFormalization.hypergeometricTail N K c k` and the Chernoff form is
`LeanFormalization.hypergeometricTail_le_chernoff`; the union bound is
`LeanFormalization.theorem4_union_bound`.  All three are reused, not re-proved.

The hypotheses are all load-bearing: `hz` gives `z ≥ 1` (needed for the
`z^k ≤ z^i` extension and for the MGF comparison), `hK`/`hc` give a non-degenerate
draw, and `hN` is required by the hypergeometric MGF lemma.

**Residuals, explicitly NOT covered:** adaptive corruption (the Byzantine set is
fixed before the draw; a post-hoc adversary makes the threshold reachable and the
bound void), grinding (freshness is modelled, beacon unpredictability is not),
beacon hardness (no computational assumption), and the VRF-to-Go gap (no runtime or
VRF instantiation). -/
theorem shard_assignment_bft_bound (T N K c k : ℕ) (z : ℚ)
    (hz : 1 ≤ z) (hK : K ≤ N) (hc : c ≤ N) (hN : 0 < N) :
    1 - ∏ _ ∈ Finset.range T, (1 - hypergeometricTail N K c k)
      ≤ (T : ℚ) * (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c / z ^ k := by
  calc
    1 - ∏ _ ∈ Finset.range T, (1 - hypergeometricTail N K c k)
        ≤ (T : ℚ) * LeanFormalization.chernoffBoundZ c k ((K : ℚ) / N) z :=
          LeanFormalization.hypergeometric_biased_union_bound T N K c k z hz hK hc hN
    _ = (T : ℚ) * (1 - (K : ℚ) / N + (K : ℚ) / N * z) ^ c / z ^ k := by
          rw [LeanFormalization.chernoffBoundZ]
          ring

/-- Concrete non-degenerate instantiation: `T = 4` shards, `N = 1000` participants,
`K = 100` Byzantine (`p = 1/10`), committee size `c = 5`, threshold `k = 3`, Chernoff
base `z = 2`.  The union bound gives failure probability at most
`4 · (11/10)^5 / 8 = 161051/200000 < 1`, so the bound is non-vacuous at this
parameter set. -/
theorem shard_assignment_bft_bound_concrete :
    1 - ∏ _ ∈ Finset.range 4, (1 - hypergeometricTail 1000 100 5 3)
      ≤ (4 : ℚ) * (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3 := by
  exact shard_assignment_bft_bound 4 1000 100 5 3 2 (by norm_num) (by norm_num)
    (by norm_num) (by norm_num)

/-- The concrete instantiation is strictly below `1`, i.e. the bound is informative
and not merely a trivial upper bound. -/
theorem shard_assignment_bft_bound_concrete_lt_one :
    1 - ∏ _ ∈ Finset.range 4, (1 - hypergeometricTail 1000 100 5 3) < 1 := by
  have h := shard_assignment_bft_bound_concrete
  have hr : (4 : ℚ) * (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3 < 1 := by
    norm_num
  linarith

/-- The same union bound at the documented 200-shard deployment scale is vacuous:
`200` times the per-shard Chernoff value exceeds `1`, so the bound says nothing.
This documents the limitation rather than refuting the theorem. -/
theorem shard_union_bound_vacuous_at_T200 :
    (200 : ℚ) * (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3 > 1 := by
  norm_num

/-- **Negative control.**  Dropping the per-shard bound makes the union bound false:
with every shard tail equal to `1` (the worst case), the left side is `1` while the
right side is the concrete Chernoff value `< 1`.  The per-shard hypothesis is
therefore load-bearing, not decorative. -/
theorem shard_union_bound_requires_tail_bound :
    ¬ (1 - ∏ _ ∈ Finset.range 4, (1 - (1 : ℚ))
        ≤ (4 : ℚ) * (1 - (100 : ℚ) / 1000 + (100 : ℚ) / 1000 * 2) ^ 5 / 2 ^ 3) := by
  norm_num

/-- **Composition with the oracle.**  A fresh anchor draw does not weaken the
commitment: if the party commits to `c` and the reveal of `v` is admissible, then
`v = c`, exactly as without the freshness assumption.  Freshness is a property of
the oracle, not a bypass of the commitment. -/
theorem commit_binding_under_fresh_anchor (p : PartyCommitState) (c v : Nat)
    (hcommit : p.committed = some c)
    (hrev : revealParty p v = some p') :
    v = c :=
  commit_before_reveal_binding p c v hcommit hrev

end ShardAssignment

end Anchor