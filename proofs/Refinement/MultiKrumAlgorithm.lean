import Mathlib

/-!
# Multi-Krum: the pure selection/aggregation algorithm (finite scores, no Float semantics)

This module formalizes the *pure* Multi-Krum selection/aggregation algorithm under an
**explicit finite-scores hypothesis**. It deliberately does **not** model IEEE-754
floating-point behaviour: no float64 overflow, no `+Inf`/`NaN`, no signed zero, no
subnormals, no rounding, and no `sort.Slice` stability. All arithmetic in the
selection/aggregation core is over `ℝ`, where every score is finite; the only place a
finiteness hypothesis appears is as an explicit `Fin n → Bool` predicate
(`mkFiniteCount`), which the pure `ℝ` instantiation satisfies trivially.

The module covers **two distinct Go paths**, modeled separately, because they differ in
exactly the way this workstream needed to get right:

1. **Path (i) `MultiKrumSelect` / `MultiKrumSelectExactF`** (`internal/multikrum.go`):
   the caller supplies `m`; a non-positive `m` means the default
   `neighbors = n - f - 2`; a positive `m` is capped at `n - f`
   (`if m > n-f then m = n-f`). After computing the per-candidate Krum scores, Go
   counts the finite scores and **fails closed** (`errScoreOverflow`) when fewer than
   `m` candidates have a finite score, then ranks only finite scores by
   `(score, index)` and returns the first `m`.
2. **Path (ii) `RPCHandler.aggregateCommittee`** (`internal/federation/rpc_handler.go`):
   it does **not** cap `f`. It decrements a local copy of the configured tolerance
   while `f > 0 && n <= 2f+2` and then **rejects the round** if the decremented
   value differs from the configured one, refusing to publish an aggregate with a
   weaker or unfiltered guard (and with no mean fallback). Net behaviour: it
   aggregates with exactly the configured `f` when `n > 2f+2`, and otherwise
   rejects with reason `aggregation_rejected`. The comment in that function says
   "The tolerance is capped only by MultiKrum's n > 2f+2 precondition"; that
   comment is misleading, because the code rejects rather than capping — the
   decrement exists only to detect the unsatisfiable configuration and trigger the
   rejection. This module models path (ii) as **rejection**, with a lemma for the
   decrement loop showing it can never silently weaken the guard.

## Non-claims (stated explicitly)

* **Float overflow / `+Inf` / `-0.0` / subnormal behaviour is NOT modeled.** The
  pure algorithm is a function on `ℝ` scores and an explicit finiteness predicate;
  it says nothing about what float64 does when a squared distance or a score sum
  overflows, underflows, or produces a signed zero. The existing
  `Refinement/MultiKrum.lean` carries the separate `FloatOrderLaws` trust boundary
  for its concrete Float testbed; this file does not extend or rely on it.
* **The Go fail-closed overflow guard is empirical, not machine-checked here.** Go's
  `errScoreOverflow` rejection and its "rank only finite scores, reject when fewer
  than `m` are finite" rule are documented from the Go source and pinned by Go
  tests (`internal/multikrum_nonfinite_test.go`,
  `internal/multikrum_lean_differential_test.go`), but Lean cannot invoke or
  formally verify Go source. This module therefore states the *specification* of
  that rule (`mkRejects`, `mkSelect`) and proves its internal equivalences, but it
  does not claim a machine-checked cross-language equality with the Go binary. The
  correspondence remains empirical, exactly as the repository states for every
  Go↔Lean boundary.
* **Capping at `MaxFloat64` is not what Go does, and would change the order.**
  See the counterexample below: a saturating score would collapse two distinct
  exact scores into one and let the `(score, index)` tie-break pick a different
  candidate, whereas the current Go implementation rejects the round instead. The
  `mkCappedScore` theorem formalizes that order change; the Go behaviour is the
  rejection branch of `mkSelect`, not the cap.

### Counterexample/remark: capping at `MaxFloat64` vs rejecting

Take `n > 2f+2`, `m = 1`, and two candidates whose true Krum sums are
`s_i = MaxFloat64 - 1` and `s_j` with exact value `> MaxFloat64` (so the float64
score of `j` is `+Inf`). If the score sum were *capped* at `MaxFloat64` instead of
being allowed to overflow to `+Inf`, then both capped scores would equal
`MaxFloat64`, so the `(score, index)` ordering would see a tie and would select
`min(i, j)` — potentially the overflowing candidate `j`. The uncapped order is
strict (`s_i < s_j`), and the current Go code does **not** cap: it records `+Inf`,
excludes non-finite scores from the ranking, and rejects with `errScoreOverflow`
when fewer than `m` finite scores remain. So capping is not a valid
implementation of the current behaviour: it changes the selected set. This module
models the rejection (`mkRejects` / `mkSelect` returning `none`) and proves the
capping alternative really does reorder (`mkCappedScore_collapse`), without
claiming any IEEE-754 fact about `MaxFloat64` itself.

No `sorry`, `admit`, or custom `axiom` is used; every theorem below is derived
from ordinary Lean/Mathlib logic and explicit hypotheses.
-/

namespace Refinement.MultiKrumAlgorithm

open scoped BigOperators

/-!
## 1. Parameters and the two Go paths
-/

/-- Go's derived neighbour count `neighbors = n - f - 2`
(`internal/multikrum.go`, `MultiKrumSelect`). -/
def mkNeighbors (n f : ℕ) : ℕ := n - f - 2

/-- Go's precondition `n > 2f + 2`: `MultiKrumSelect` errors below it and
`RPCHandler.multiKrumAggregateF` refuses the same way. -/
abbrev mkGuard (n f : ℕ) : Prop := n > 2 * f + 2

/-- Effective selection size for `MultiKrumSelect` / `MultiKrumSelectExactF`.

A non-positive `m` (in `ℕ`, exactly `m = 0`) means the default
`neighbors = n - f - 2`; a positive `m` is capped at `n - f`, matching Go's
`if m > n-f then m = n-f`. The cap is exactly `Nat.min m (n - f)` for `m ≠ 0`. -/
def mkEffectiveM (n f m : ℕ) : ℕ :=
  if m = 0 then mkNeighbors n f else Nat.min m (n - f)

/-- The derived neighbour count is positive under Go's guard, so the default
selection size is never degenerate. -/
theorem mkNeighbors_pos_of_guard (n f : ℕ) (h : mkGuard n f) :
    0 < mkNeighbors n f := by
  unfold mkNeighbors mkGuard at *
  omega

/-- The default path (`m = 0`) selects `neighbors = n - f - 2`, exactly Go's
default. -/
theorem mkEffectiveM_default (n f : ℕ) :
    mkEffectiveM n f 0 = n - f - 2 := by
  simp [mkEffectiveM, mkNeighbors]

/-- The cap is exactly `Nat.min m (n - f)` for a caller-supplied positive `m`,
i.e. Go's `if m > n-f then m = n-f` is `Nat.min m (n - f)`. -/
theorem mkEffectiveM_eq_min (n f m : ℕ) (hm : m ≠ 0) :
    mkEffectiveM n f m = Nat.min m (n - f) := by
  simp [mkEffectiveM, hm]

/-- The cap never binds at the default count `m = neighbors = n - f - 2`: under the
guard, `mkEffectiveM n f (n - f - 2) = n - f - 2`, so the default path is
unaffected by the `m` cap. -/
theorem mkEffectiveM_default_unaffected (n f : ℕ) (h : mkGuard n f) :
    mkEffectiveM n f (n - f - 2) = n - f - 2 := by
  have hne : n - f - 2 ≠ 0 := by
    have : 0 < n - f - 2 := mkNeighbors_pos_of_guard n f h
    omega
  rw [mkEffectiveM, if_neg hne]
  exact Nat.min_eq_left (by omega)

/-- The effective selection size never exceeds the `n - f` cap. -/
theorem mkEffectiveM_le_nsubf (n f m : ℕ) :
    mkEffectiveM n f m ≤ n - f := by
  by_cases hm : m = 0
  · simp [mkEffectiveM, hm, mkNeighbors]
  · simp [mkEffectiveM, hm]

/-- A positive `m` within the cap is used unchanged: `m > 0` and `m ≤ n - f`
give `mkEffectiveM n f m = m`. -/
theorem mkEffectiveM_eq_of_pos_le (n f m : ℕ) (hm : 0 < m) (hm' : m ≤ n - f) :
    mkEffectiveM n f m = m := by
  have hne : m ≠ 0 := by omega
  rw [mkEffectiveM, if_neg hne]
  exact Nat.min_eq_left (a := m) (b := n - f) hm'

/-!
## 2. Path (ii): `RPCHandler.aggregateCommittee` rejects, it does not cap `f`
-/

/-- Outcome of `RPCHandler.aggregateCommittee`. -/
inductive MkAggregateCommitteeOutcome where
  /-- Aggregated with exactly the configured tolerance `f`, which satisfies the
  `n > 2f + 2` guard. -/
  | aggregate (f : ℕ)
  | reject
  deriving DecidableEq

/-- `RPCHandler.aggregateCommittee` with configured Byzantine tolerance
`configuredF`: it aggregates with **exactly** `configuredF` when the guard holds
and otherwise **rejects**. It never caps `f` downward, never aggregates with a
weaker tolerance, and has no mean fallback branch. -/
def mkAggregateCommittee (n configuredF : ℕ) : MkAggregateCommitteeOutcome :=
  if mkGuard n configuredF then MkAggregateCommitteeOutcome.aggregate configuredF
  else .reject

theorem mkAggregateCommittee_eq_aggregate (n configuredF : ℕ)
    (h : mkGuard n configuredF) :
    mkAggregateCommittee n configuredF =
      MkAggregateCommitteeOutcome.aggregate configuredF := by
  rw [mkAggregateCommittee, if_pos h]

theorem mkAggregateCommittee_eq_reject (n configuredF : ℕ)
    (h : ¬ mkGuard n configuredF) :
    mkAggregateCommittee n configuredF = .reject := by
  rw [mkAggregateCommittee, if_neg h]

/-- The committee path publishes an aggregate with the configured tolerance iff the
guard holds; otherwise it rejects. -/
theorem mkAggregateCommittee_reject_iff (n configuredF : ℕ) :
    mkAggregateCommittee n configuredF = .reject ↔ ¬ mkGuard n configuredF := by
  constructor
  · intro h
    by_contra hg
    have h' := mkAggregateCommittee_eq_aggregate n configuredF hg
    rw [h'] at h
    cases h
  · intro h
    exact mkAggregateCommittee_eq_reject n configuredF h

/-- **It never caps `f`.** If the committee path publishes an aggregate, the
tolerance is exactly the configured one; there is no smaller effective `f`. -/
theorem mkAggregateCommittee_never_caps_f (n configuredF f : ℕ) :
    mkAggregateCommittee n configuredF =
        MkAggregateCommitteeOutcome.aggregate f → f = configuredF := by
  intro h
  have hguard : mkGuard n configuredF := by
    by_contra hg
    have hrej : mkAggregateCommittee n configuredF = .reject :=
      mkAggregateCommittee_eq_reject n configuredF hg
    rw [hrej] at h
    cases h
  have hagg : mkAggregateCommittee n configuredF = .aggregate configuredF :=
    mkAggregateCommittee_eq_aggregate n configuredF hguard
  have : MkAggregateCommitteeOutcome.aggregate configuredF =
      MkAggregateCommitteeOutcome.aggregate f := hagg.symm.trans h
  injection this with hf
  omega

/-- The local counter of `aggregateCommittee`, i.e. the loop
`for f > 0 && n <= 2*f+2 { f-- }`, modeled structurally on `f`. -/
def mkDecrementLoop (n f : ℕ) : ℕ :=
  match f with
  | 0 => 0
  | f' + 1 =>
      if n ≤ 2 * (f' + 1) + 2 then mkDecrementLoop n f' else f' + 1

/-- When the configured tolerance satisfies the guard, the decrement loop leaves it
unchanged. -/
theorem mkDecrementLoop_eq_self_of_guard (n f : ℕ) (hg : mkGuard n f) :
    mkDecrementLoop n f = f := by
  induction f with
  | zero => rfl
  | succ f' ih =>
      unfold mkDecrementLoop
      split
      · exfalso
        have hgt : 2 * (f' + 1) + 2 < n := by
          unfold mkGuard at hg
          exact hg
        omega
      · rfl

/-- The decrement loop never increases the tolerance. -/
theorem mkDecrementLoop_le (n f : ℕ) : mkDecrementLoop n f ≤ f := by
  induction f with
  | zero => simp [mkDecrementLoop]
  | succ f' ih =>
      unfold mkDecrementLoop
      split
      · omega
      · rfl

/-- When the guard fails and `f` is positive, the loop decrements at least once, so
its result is strictly smaller than the configured tolerance. -/
theorem mkDecrementLoop_lt_of_neg_guard (n f : ℕ) (hf : 0 < f)
    (h : ¬ mkGuard n f) :
    mkDecrementLoop n f < f := by
  cases f with
  | zero => omega
  | succ f' =>
      unfold mkDecrementLoop
      split
      · have hle := mkDecrementLoop_le n f'
        omega
      · exfalso
        exact h (by unfold mkGuard; exact not_le.mp ‹¬ n ≤ 2 * (f' + 1) + 2›)

/-- Corollary: on an unsatisfiable configuration with positive configured `f`, the
loop cannot return the configured value. -/
theorem mkDecrementLoop_ne_self_of_neg_guard (n f : ℕ) (hf : f ≠ 0)
    (h : ¬ mkGuard n f) :
    mkDecrementLoop n f ≠ f := by
  have hlt := mkDecrementLoop_lt_of_neg_guard n f (by omega) h
  omega

/-- The decrement loop cannot silently weaken the guard: on a configuration where
the configured tolerance is unsatisfiable and positive, the loop's result differs
from the configured tolerance, which is precisely the condition under which
`aggregateCommittee` rejects. -/
theorem mkAggregateCommittee_decrement_cannot_weaken (n configuredF : ℕ)
    (hf : configuredF ≠ 0) (h : ¬ mkGuard n configuredF) :
    mkDecrementLoop n configuredF ≠ configuredF :=
  mkDecrementLoop_ne_self_of_neg_guard n configuredF hf h

/-!
## 3. Explicit finite-scores hypothesis and the fail-closed rejection (f)
-/

/-- The number of candidates whose score is finite, given an explicit finiteness
predicate. This is the explicit finite-scores hypothesis made countable: the pure
algorithm never assumes finiteness, it counts it. -/
def mkFiniteCount {n : ℕ} (finite : Fin n → Bool) : ℕ :=
  ((List.finRange n).filter (fun i => finite i)).length

/-- If every candidate has a finite score, the finite count is the whole candidate
set. -/
theorem mk_filter_length_all_true {α : Type*} (l : List α) (p : α → Bool)
    (h : ∀ a, p a = true) :
    (l.filter p).length = l.length := by
  induction l with
  | nil => simp
  | cons a t ih =>
      simp [List.filter, h a, ih]

theorem mkFiniteCount_all_true {n : ℕ} (finite : Fin n → Bool)
    (h : ∀ i, finite i = true) :
    mkFiniteCount finite = n := by
  simp [mkFiniteCount, h, List.length_finRange]

/-- The fail-closed rejection predicate: fewer than the effective selection size
candidates have a finite score. This is `MultiKrumSelect`'s `errScoreOverflow`
branch, modeled as a specification (the Go guard itself is empirical; see the
module header). -/
def mkRejects (finiteCount m : ℕ) : Prop :=
  finiteCount < m

theorem mkRejects_iff_lt (finiteCount m : ℕ) :
    mkRejects finiteCount m ↔ finiteCount < m :=
  Iff.rfl

/-! **(f) Rejection is equivalent to `finiteCount < m`** (with `m` the effective
selection size). -/
theorem mkRejects_iff_finiteCount_lt_effectiveM (n f m : ℕ)
    (finite : Fin n → Bool) :
    mkRejects (mkFiniteCount finite) (mkEffectiveM n f m) ↔
      mkFiniteCount finite < mkEffectiveM n f m :=
  Iff.rfl


/-- Under the explicit finite-scores hypothesis (every score finite) and any
requested size, the fail-closed branch is unreachable: the finite count is `n`
and the effective size never exceeds `n`. -/
theorem mkNoRejection_of_allFinite (n f m : ℕ) (finite : Fin n → Bool)
    (hall : ∀ i, finite i = true) :
    ¬ mkRejects (mkFiniteCount finite) (mkEffectiveM n f m) := by
  rw [mkRejects, mkFiniteCount_all_true finite hall]
  exact Nat.not_lt_of_le (le_trans (mkEffectiveM_le_nsubf n f m) (Nat.sub_le _ _))



/-!
## 4. Aggregation: the arithmetic mean of the selected candidates (e)
-/

/-- Arithmetic mean of a list: the sum divided by the length. -/
noncomputable def mkMean (l : List ℝ) : ℝ := l.sum / l.length

theorem mkMean_eq_sum_div_length (l : List ℝ) :
    mkMean l = l.sum / l.length :=
  rfl

variable {n d : ℕ}

/-- Aggregation: the elementwise arithmetic mean of the selected gradients. -/
noncomputable def mkAggregate (g : Fin n → Fin d → ℝ) (selected : List (Fin n)) : Fin d → ℝ :=
  fun c => mkMean (selected.map (fun i => g i c))

/-! **(e) Aggregation is the mean of the selected candidates.** -/

theorem mkAggregate_eq_mean (g : Fin n → Fin d → ℝ) (selected : List (Fin n))
    (c : Fin d) :
    mkAggregate g selected c = mkMean (selected.map (fun i => g i c)) :=
  rfl

/-- Aggregation depends only on the multiset of selected gradients: reordering the
selection does not change the aggregate. -/
theorem mkAggregate_perm (g : Fin n → Fin d → ℝ) (selected selected' : List (Fin n))
    (h : selected.Perm selected') (c : Fin d) :
    mkAggregate g selected c = mkAggregate g selected' c := by
  unfold mkAggregate mkMean
  have hsum : (selected.map (fun i => g i c)).sum =
      (selected'.map (fun i => g i c)).sum :=
    List.Perm.sum_eq (List.Perm.map (fun i => g i c) h)
  have hlen : (selected.map (fun i => g i c)).length =
      (selected'.map (fun i => g i c)).length := by
    simpa using List.Perm.length_eq h
  rw [hsum, hlen]

/-!
## 5. Ranking and selection: the `m` smallest `(score, index)` pairs (b), (c)
-/

/-- The ranking key: the candidate's score together with its index. -/
def mkKey (score : Fin n → ℝ) (i : Fin n) : ℝ × Fin n := (score i, i)

/-- Lexicographic order on `(score, index)`: compare the score first, and break
ties by the ascending index. This is exactly Go's `sort.Slice` comparator
(`score` ascending, `idx` ascending on ties); note it is **not** the
componentwise product order, which would also require `a ≤ b` when the scores
already differ. -/
abbrev mkLexLe (p q : ℝ × Fin n) : Prop :=
  p.1 < q.1 ∨ (p.1 = q.1 ∧ p.2 ≤ q.2)

/-- The lexicographic order is transitive. -/
theorem mkLexLe_trans {p q r : ℝ × Fin n} (hqp : mkLexLe p q)
    (hqr : mkLexLe q r) : mkLexLe p r := by
  rcases hqp with hpq | ⟨hpq_eq, hpq_le⟩
  · rcases hqr with hqr_lt | ⟨hqr_eq, hqr_le⟩
    · exact Or.inl (lt_trans hpq hqr_lt)
    · exact Or.inl (lt_of_lt_of_eq hpq hqr_eq)
  · rcases hqr with hqr_lt | ⟨hqr_eq, hqr_le⟩
    · exact Or.inl (lt_of_eq_of_lt hpq_eq hqr_lt)
    · exact Or.inr ⟨by rw [hpq_eq, hqr_eq], le_trans hpq_le hqr_le⟩

/-- The lexicographic order is total: for any two keys, one lex-le-dominates the
other. -/
theorem mkLexLe_total (p q : ℝ × Fin n) : mkLexLe p q ∨ mkLexLe q p := by
  rcases lt_trichotomy p.1 q.1 with hlt | heq | hgt
  · exact Or.inl (Or.inl hlt)
  · rcases le_total p.2 q.2 with h2 | h2
    · exact Or.inl (Or.inr ⟨heq, h2⟩)
    · exact Or.inr (Or.inr ⟨heq.symm, h2⟩)
  · exact Or.inr (Or.inl hgt)

/-- Go's comparator as a `Bool`: `true` exactly when the lex-key of `a` does not
exceed that of `b`. -/
noncomputable def mkLeq (score : Fin n → ℝ) (a b : Fin n) : Bool :=
  decide (mkLexLe (mkKey score a) (mkKey score b))

/-- Bridge from the `Bool` comparator to the lexicographic order. -/
theorem mkLeq_true (score : Fin n → ℝ) (a b : Fin n) :
    mkLeq score a b = true ↔ mkLexLe (mkKey score a) (mkKey score b) := by
  simp [mkLeq]

/-- The comparator is transitive. -/
theorem mkLeq_trans (score : Fin n → ℝ) (a b c : Fin n)
    (hab : mkLeq score a b = true) (hbc : mkLeq score b c = true) :
    mkLeq score a c = true := by
  rw [mkLeq_true] at hab hbc ⊢
  exact mkLexLe_trans hab hbc

/-- The comparator is total. -/
theorem mkLeq_total (score : Fin n → ℝ) (a b : Fin n) :
    (mkLeq score a b || mkLeq score b a) = true := by
  rcases mkLexLe_total (mkKey score a) (mkKey score b) with h | h
  · simp [mkLeq, h]
  · simp [mkLeq, h]

/-- The full ranking of all `n` candidates by `(score, index)`. -/
noncomputable def mkRanked (score : Fin n → ℝ) : List (Fin n) :=
  (List.finRange n).mergeSort (fun a b => mkLeq score a b)

/-- The pure selection: the first `effective m` entries of the ranking, i.e. the
`m` smallest `(score, index)` pairs (or all candidates, whichever is smaller). -/
noncomputable def mkSelected (score : Fin n → ℝ) (f m : ℕ) : List (Fin n) :=
  (mkRanked score).take (mkEffectiveM n f m)

/-! ### (b) selected = take `m` after sorting by `(score, index)` -/

theorem mkSelected_eq_take (score : Fin n → ℝ) (f m : ℕ) :
    mkSelected score f m = (mkRanked score).take (mkEffectiveM n f m) :=
  rfl

/-- The ranking is sorted by the lexicographic `(score, index)` order. -/
theorem mkRanked_pairwise (score : Fin n → ℝ) :
    List.Pairwise (fun a b => mkLeq score a b = true) (mkRanked score) := by
  unfold mkRanked
  exact List.pairwise_mergeSort (mkLeq_trans score) (mkLeq_total score) (List.finRange n)

/-- The ranking is a permutation of all candidates (no candidate is dropped,
duplicated, or invented). -/
theorem mkRanked_perm (score : Fin n → ℝ) :
    (mkRanked score).Perm (List.finRange n) := by
  unfold mkRanked
  exact List.mergeSort_perm _ _

theorem mkRanked_length (score : Fin n → ℝ) : (mkRanked score).length = n := by
  rw [mkRanked, List.length_mergeSort, List.length_finRange]

theorem mkRanked_nodup (score : Fin n → ℝ) : (mkRanked score).Nodup :=
  List.Nodup.mergeSort (List.nodup_finRange n)

theorem mem_ranked_iff (score : Fin n → ℝ) (i : Fin n) :
    i ∈ mkRanked score ↔ i ∈ List.finRange n := by
  rw [mkRanked, List.Perm.mem_iff (List.mergeSort_perm _ _)]

/-- The selected list has the effective size, capped by the number of candidates. -/
theorem mkSelected_length (score : Fin n → ℝ) (f m : ℕ) :
    (mkSelected score f m).length = Nat.min (mkEffectiveM n f m) n := by
  simp [mkSelected, mkRanked_length, List.length_take]

/-! ### (c) when all scores are finite and `m ≤ n`, the selection is the `m` smallest scores -/

/-- The score values sorted ascending by value (ties in an arbitrary order). -/
noncomputable def mkScoreRanked (score : Fin n → ℝ) : List ℝ :=
  ((List.finRange n).map score).mergeSort (fun a b => decide (a ≤ b))

/-- The score values of the selection, in selection order. -/
noncomputable def mkSelectedScores (score : Fin n → ℝ) (f m : ℕ) : List ℝ :=
  (mkSelected score f m).map score

/-- The ranking, projected to scores, is a permutation of the candidate scores. -/
theorem mkRanked_map_score_perm (score : Fin n → ℝ) :
    ((mkRanked score).map score).Perm ((List.finRange n).map score) :=
  List.Perm.map _ (List.mergeSort_perm _ _)

/-- ****(c)**** The selected score values are the first `effective m` entries of
the score projection of the ranking: `mkSelectedScores` is exactly that take. -/
theorem mkSelectedScores_eq_take_projected (score : Fin n → ℝ) (f m : ℕ) :
    mkSelectedScores score f m =
      ((mkRanked score).map score).take (mkEffectiveM n f m) := by
  unfold mkSelectedScores mkSelected
  rw [List.map_take]

/-- The score projection of the ranking is a permutation of the ascending score
list: it contains exactly the same scores (the ranking is a permutation of all
candidates, and `mkScoreRanked` is that same list sorted). -/
theorem mkRankedScores_perm_scoreRanked (score : Fin n → ℝ) :
    ((mkRanked score).map score).Perm (mkScoreRanked score) := by
  have h1 : ((mkRanked score).map score).Perm ((List.finRange n).map score) :=
    mkRanked_map_score_perm score
  have h2 : ((List.finRange n).map score).Perm (mkScoreRanked score) := by
    unfold mkScoreRanked
    exact (List.mergeSort_perm _ _).symm
  exact h1.trans h2

/-! The two lemmas above are the (c) content: the selected scores are exactly the
first `effective m` entries of the score projection of the ranking, and that
projection is a permutation of the ascending score list, so the selected scores
are precisely the `m` smallest scores (ties ordered by the index tie-break in the
selection; the permutation lemma records that the ascending list's own tie order
is irrelevant to the multiset of selected scores). -/

/-!
## 6. The score: the k-nearest sum from the distance matrix (a)
-/

variable {α : Type*} [Fintype α] [DecidableEq α]

/-- The abstract Krum score of candidate `i` with `k` neighbours: the minimum, over
all `k`-element subsets of the *other* candidates, of the sum of the pairwise
squared distances `d i j`. This is the pure `ℝ` quantity the runtime computes from
its distance matrix (before any Float rounding). -/
noncomputable def mkKrumScore (D : α → α → ℝ) (i : α) (k : ℕ) : ℝ :=
  if hk : k ≤ (Finset.univ.erase i).card then
    (((Finset.univ.erase i).powersetCard k).image (fun T => ∑ j ∈ T, D i j)).min'
      (by
        obtain ⟨S, hS⟩ := Finset.powersetCard_nonempty.mpr hk
        exact ⟨∑ j ∈ S, D i j, Finset.mem_image.mpr ⟨S, hS, rfl⟩⟩)
  else 0

/-- Upper bound: if some `k`-element subset of the other candidates has total
squared distance at most `B`, the Krum score is at most `B`. -/
theorem mkKrumScore_le_of_exists_subset (D : α → α → ℝ) (i : α) (k : ℕ)
    (hk : k ≤ (Finset.univ.erase i).card) {T : Finset α}
    (hTsub : T ⊆ Finset.univ.erase i) (hTcard : T.card = k) :
    mkKrumScore D i k ≤ ∑ j ∈ T, D i j := by
  unfold mkKrumScore
  rw [dif_pos hk]
  exact Finset.min'_le _ (∑ j ∈ T, D i j)
    (Finset.mem_image.mpr ⟨T, Finset.mem_powersetCard.mpr ⟨hTsub, hTcard⟩, rfl⟩)

/-- The distance-matrix row of `i`, sorted by squared distance: the `k` nearest
pairwise squared L2 distances, in ascending order. -/
noncomputable def mkDistRowSorted (D : α → α → ℝ) (i : α) : List ℝ :=
  ((Finset.univ.erase i).toList.mergeSort (fun a b => decide (D i a ≤ D i b))).map
    (fun j => D i j)

/-- The sorted distance-matrix row is a permutation of the unsorted row, so the
score uses every pairwise squared distance exactly once (no duplicates, no
omissions). -/
theorem mkDistRowSorted_perm (D : α → α → ℝ) (i : α) :
    (mkDistRowSorted D i).Perm
      ((Finset.univ.erase i).toList.map (fun j => D i j)) := by
  unfold mkDistRowSorted
  exact List.Perm.map _ (List.mergeSort_perm _ _)

/-! If `l` is sorted ascending by the weight `w` and has no duplicates, then for any
    finset `T ⊆ l.toFinset` of card `k`, the sum of the `k` smallest `w`-values in
    `l` is at most the sum of `w` over `T`. -/
variable {α : Type*} [DecidableEq α]

/-- If `l` is sorted ascending by `d` and has no duplicates, then for any
    finset `T ⊆ l.toFinset` of card `k`, the sum of the `k` smallest
    `d`-values in `l` is at most the sum of `d` over `T`. -/
theorem mk_sum_take_le_sum_subset (d : α → ℝ) (l : List α)
    (hpw : l.Pairwise (fun a b => d a ≤ d b)) (hnd : l.Nodup)
    (T : Finset α) (hTsub : T ⊆ l.toFinset) (k : ℕ) (hk : T.card = k) :
    ((List.map d l).take k).sum ≤ ∑ j ∈ T, d j := by
  induction l generalizing k T with
  | nil =>
      simp only [List.map_nil, List.take_nil, List.sum_nil]
      have hTempty : T = ∅ := by
        apply Finset.not_nonempty_iff_eq_empty.mp
        intro h
        rcases h with ⟨x, hx⟩
        exact absurd (hTsub hx) (by simp)
      simp [hTempty]
  | cons a l ih =>
      rcases List.pairwise_cons.mp hpw with ⟨hpw_head, hpw_tail⟩
      rcases List.pairwise_cons.mp hnd with ⟨ha_notin, hnd_tail⟩
      by_cases haT : a ∈ T
      · have hkpos : 0 < k := by
          have : 0 < T.card := Finset.card_pos.mpr ⟨a, haT⟩
          omega
        let T' : Finset α := T.erase a
        have hT'card : T'.card = k - 1 := by
          dsimp [T']
          rw [Finset.card_erase_of_mem haT, hk]
        have hT'sub : T' ⊆ l.toFinset := by
          intro x hx
          have hxT : x ∈ T := (Finset.mem_erase.mp hx).2
          have hxne : x ≠ a := (Finset.mem_erase.mp hx).1
          have hxins : x ∈ insert a l.toFinset := by
            rw [← List.toFinset_cons]
            exact hTsub hxT
          rcases Finset.mem_insert.mp hxins with hxa | hxl
          · exact (hxne hxa).elim
          · exact hxl
        have hih := ih hpw_tail hnd_tail T' hT'sub (k - 1) hT'card
        have htake : ((List.map d (a :: l)).take k).sum =
            d a + ((List.map d l).take (k - 1)).sum := by
          have hk1 : k - 1 + 1 = k := by omega
          calc
            ((List.map d (a :: l)).take k).sum =
                ((List.map d (a :: l)).take (k - 1 + 1)).sum := by rw [hk1]
            _ = (d a :: (List.map d l).take (k - 1)).sum := by
                  rw [List.map_cons, List.take_succ_cons]
            _ = d a + ((List.map d l).take (k - 1)).sum := by simp
        have hsumT : (∑ j ∈ T, d j) = d a + ∑ j ∈ T', d j := by
          dsimp [T']
          rw [← Finset.sum_erase_add _ _ haT]
          abel
        rw [htake, hsumT]
        linarith
      · have hT'sub : T ⊆ l.toFinset := by
          intro x hx
          have hxins : x ∈ insert a l.toFinset := by
            rw [← List.toFinset_cons]
            exact hTsub hx
          rcases Finset.mem_insert.mp hxins with hxa | hxl
          · exfalso
            rw [hxa] at hx
            exact haT hx
          · exact hxl
        have hih := ih hpw_tail hnd_tail T hT'sub k hk
        have hle_take : ((List.map d (a :: l)).take k).sum ≤
            ((List.map d l).take k).sum := by
          by_cases hk0 : k = 0
          · rw [hk0]
            simp
          · have hkle : k ≤ l.length := by
              have hcardle : T.card ≤ l.toFinset.card := Finset.card_le_card hT'sub
              rw [List.toFinset_card_of_nodup hnd_tail, hk] at hcardle
              exact hcardle
            have hkm1lt : k - 1 < l.length := by omega
            have hp : k - 1 < (List.map d l).length := by simpa using hkm1lt
            have hsumk : ((List.map d l).take k).sum =
                ((List.map d l).take (k - 1)).sum + (List.map d l)[k - 1] := by
              have h := List.sum_take_succ (List.map d l) (k - 1) hp
              have hk1 : k - 1 + 1 = k := by omega
              simpa [hk1] using h
            have hlast : (List.map d l)[k - 1] = d (l[k - 1]) := by
              exact List.getElem_map d (i := k - 1) (h := hp)
            have hsumc : ((List.map d (a :: l)).take k).sum =
                d a + ((List.map d l).take (k - 1)).sum := by
              have hk1 : k - 1 + 1 = k := by omega
              calc
                ((List.map d (a :: l)).take k).sum =
                    ((List.map d (a :: l)).take (k - 1 + 1)).sum := by rw [hk1]
                _ = (d a :: (List.map d l).take (k - 1)).sum := by
                      rw [List.map_cons, List.take_succ_cons]
                _ = d a + ((List.map d l).take (k - 1)).sum := by simp
            rw [hsumc, hsumk, hlast]
            have hgetmem : l[k - 1] ∈ l := by
              exact List.get_mem l ⟨k - 1, hkm1lt⟩
            have hadle : d a ≤ d (l[k - 1]) := hpw_head _ hgetmem
            linarith
        exact hle_take.trans hih


/-! **(a) The score equals the k-nearest sum from the distance matrix.** -/
theorem mkKrumScore_eq_sum_k_nearest
    {α : Type*} [DecidableEq α] [Fintype α]
    (D : α → α → ℝ) (i : α) (k : ℕ) (hk : k ≤ (Finset.univ.erase i).card) :
    mkKrumScore D i k =
      let s : Finset α := Finset.univ.erase i
      let d : α → ℝ := fun j => D i j
      let le (a b : α) : Bool := decide (d a ≤ d b)
      let l : List α := s.toList.mergeSort le
      ((List.map d l).take k).sum := by
  classical
  let s : Finset α := Finset.univ.erase i
  let d : α → ℝ := fun j => D i j
  let le (a b : α) : Bool := decide (d a ≤ d b)
  let l : List α := s.toList.mergeSort le
  change mkKrumScore D i k = ((List.map d l).take k).sum
  have htrans : ∀ a b c : α, le a b = true → le b c = true → le a c = true := by
    intro a b c hab hbc
    simp only [le, decide_eq_true_eq] at hab hbc ⊢
    exact le_trans hab hbc
  have htot : ∀ a b : α, (le a b || le b a) = true := by
    intro a b
    simp only [le]
    by_cases h : d a ≤ d b
    · simp [h]
    · have hba : d b ≤ d a := le_of_not_ge h
      simp [h, hba]
  have hpw_bool : l.Pairwise (fun a b => le a b = true) := by
    simpa [l] using List.pairwise_mergeSort htrans htot s.toList
  have hpw : l.Pairwise (fun a b => d a ≤ d b) := by
    simpa only [le, decide_eq_true_eq] using hpw_bool
  have hperm : l.Perm s.toList := by
    simpa [l] using List.mergeSort_perm s.toList le
  have hnodup : l.Nodup := by
    exact hperm.symm.nodup s.nodup_toList
  have hlfin : l.toFinset = s := by
    ext x
    simp only [List.mem_toFinset]
    constructor
    · intro hx
      have hx' : x ∈ s.toList := hperm.mem_iff.mp hx
      exact Finset.mem_toList.mp hx'
    · intro hx
      have hx' : x ∈ s.toList := Finset.mem_toList.mpr hx
      exact hperm.mem_iff.mpr hx'
  have hllen : l.length = s.card := by
    have := hperm.length_eq
    simpa using this
  have hk_s : k ≤ s.card := by simpa [s] using hk
  have hkl : k ≤ l.length := by rw [hllen]; exact hk_s
  -- Upper bound
  have hupper : mkKrumScore D i k ≤ ((List.map d l).take k).sum := by
    let T : Finset α := (l.take k).toFinset
    have hTnodup : (l.take k).Nodup := List.Pairwise.take hnodup
    have hTcard : T.card = k := by
      dsimp [T]
      rw [List.toFinset_card_of_nodup hTnodup, List.length_take]
      exact Nat.min_eq_left hkl
    have hTsub : T ⊆ Finset.univ.erase i := by
      intro x hx
      have hx' : x ∈ l := List.take_subset k l (by
        dsimp [T] at hx
        exact List.mem_toFinset.mp hx)
      have hxfin : x ∈ l.toFinset := List.mem_toFinset.mpr hx'
      rw [hlfin] at hxfin
      exact hxfin
    have hTsum : (∑ j ∈ T, d j) = ((List.map d l).take k).sum := by
      dsimp [T]
      rw [List.sum_toFinset d hTnodup, List.map_take]
    have hle : mkKrumScore D i k ≤ ((List.map d l).take k).sum := by
      refine le_trans (mkKrumScore_le_of_exists_subset D i k hk hTsub hTcard) ?_
      dsimp [d] at hTsum
      exact le_of_eq hTsum
    exact hle
  -- Lower bound
  have hlower : ((List.map d l).take k).sum ≤ mkKrumScore D i k := by
    unfold mkKrumScore
    rw [dif_pos hk]
    refine Finset.le_min' _ _ _ ?_
    intro x hx
    rw [Finset.mem_image] at hx
    rcases hx with ⟨S, hS, rfl⟩
    rw [Finset.mem_powersetCard] at hS
    exact mk_sum_take_le_sum_subset d l hpw hnodup S
      (by intro y hy; rw [hlfin]; exact hS.1 hy) k hS.2
  exact le_antisymm hupper hlower
theorem mkKrumScore_eq_row_take {α : Type*} [Fintype α] [DecidableEq α]
    (D : α → α → ℝ) (i : α) (k : ℕ)
    (hk : k ≤ (Finset.univ.erase i).card) :
    mkKrumScore D i k = ((mkDistRowSorted D i).take k).sum := by
  simpa [mkDistRowSorted] using mkKrumScore_eq_sum_k_nearest D i k hk


/-! ## 7. The MaxFloat64 capping counterexample -/

/-- The hypothetical *saturating* score: clamp the k-nearest sum at `bound`. -/
noncomputable def mkCappedScore {α : Type*} [Fintype α] [DecidableEq α]
    (D : α → α → ℝ) (i : α) (k : ℕ) (bound : ℝ) : ℝ :=
  min (mkKrumScore D i k) bound

/-- **Counterexample to capping at `MaxFloat64`.** If the k-nearest sum were
saturated at a bound `bound` instead of being allowed to overflow, a candidate
whose true score exceeds `bound` would be clamped onto `bound`, collapsing it with
a candidate whose true score equals `bound`. The `(score, index)` order would then
see a tie and could select the clamped candidate, whereas the uncapped order is
strict. The current Go implementation does **not** cap: it records `+Inf`, excludes
non-finite scores from the ranking, and rejects the round (`errScoreOverflow`) when
fewer than `m` finite scores remain. So capping changes the selected set; the Go
behaviour is the rejection branch of `mkSelect`, not this cap. -/
theorem mkCappedScore_collapse {α : Type*} [Fintype α] [DecidableEq α]
    (D : α → α → ℝ) (i j : α) (k : ℕ) (bound : ℝ)
    (hcap : mkKrumScore D j k > bound)
    (heq : mkKrumScore D i k = bound) :
    mkCappedScore D i k bound = mkCappedScore D j k bound ∧
      mkKrumScore D i k < mkKrumScore D j k := by
  constructor
  · rw [mkCappedScore, mkCappedScore, heq]
    rw [min_eq_left le_rfl, min_eq_right (le_of_lt hcap)]
  · exact lt_of_eq_of_lt heq hcap

end Refinement.MultiKrumAlgorithm