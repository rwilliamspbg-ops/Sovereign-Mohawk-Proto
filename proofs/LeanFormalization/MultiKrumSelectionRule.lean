import Mathlib
import LeanFormalization.MultiKrumRealBeta
import LeanFormalization.KrumSelection

/-!
# Finite Multi-Krum selection rule and the stochastic `β_t` summability hypothesis

This module builds the *finite representable core* of the real Go Multi-Krum
selection rule (`internal/multikrum.go`) and instantiates the aggregate bias bound
of `LeanFormalization.MultiKrumRealBeta` for the set it returns.  It also defines a
stochastic-looking bias sequence `β_t` and proves the summability hypothesis
`hbias_summable` of the conditional convergence theorem under explicit bounded-step
and summable-squared-bias hypotheses.

## The finite model

`goScore` is the real-valued Krum score of a candidate with the runtime neighbour
count `k = n - f - 2`: the sum of squared distances to its `k` nearest other
candidates.  It is `neighborScoreReal` from `KrumSelection.lean`, i.e. the pure
`ℝ` model of `Specification.neighborScore`, and `neighborScoreReal_eq_krumScore`
proves it equals the abstract `krumScore` whenever `k` is feasible.

`key` is the pair `(goScore g f i, i.val)`, and `goRanked` is the candidates
sorted by the *lexicographic* order on that pair: score ascending, lower index
winning ties.  This is exactly the comparator of Go's `sort.Slice` in
`MultiKrumSelect` (`score` ascending, `idx` ascending on ties).  `goSelectionOf`
takes the first `m` entries and `goSelection` applies Go's effective size
(`goEffectiveM`: `m = 0` defaults to `n - f - 2`, otherwise `min m (n - f)`,
the runtime's clamp that leaves at least one candidate out).

The selected set is the initial segment of that sorted list, so its cardinality is
`min m n` (and `m` when `m ≤ n`); this is proved from `Finset.sort_nodup`,
`List.length_take` and `List.toFinset_card_of_nodup`, not assumed.  A rank
characterisation (`mem_goSelectionOf`) records that membership is exactly "the
candidate occurs before position `m` in the ranking".

The finite-score/overflow guard is modelled explicitly as a predicate
`FiniteScore` (true for every real) and `finiteScoreGuard n m ↔ m ≤ n`: Go rejects
a round only when fewer than `m` candidates have finite scores, which in the
real-number model never happens because every real is finite.  `SelectOutcome`
keeps Go's fail-closed rejection branch visible, but the real model cannot reach
it.

## The aggregate bound

`goSelectionOf_bias_of_diameter` / `goSelectionOf_bias_of_ball` instantiate
`mean_bias_of_diameter` / `mean_bias_of_ball` from `MultiKrumRealBeta` for the
selected set at any effective size `m` with `0 < m < n`:

```
‖mkAggregate g S − mkAggregate g univ‖ ≤ ((n − m)/n) · R          (diameter)
‖mkAggregate g S − mkAggregate g univ‖ ≤ ((n − m)/n) · 2ρ          (ball)
```

With Go's default size `m = n − f − 2` this is exactly
`mkAggregate_bias_of_diameter` / `mkAggregate_bias_of_ball`, i.e.
`β = ((f+2)/n)·R` and `β = 2·((f+2)/n)·ρ`.  No hypothesis is placed on *how* `S`
was chosen, only on its cardinality and the geometry of the candidates.

## The stochastic `β_t`

`stochasticBeta n f R t` is the uniform diameter bound for the candidate geometry
observed at step `t`, with `R t` the (a.s.) diameter bound at that step.  It is a
real-valued sequence; the randomness of the candidate set and of the selection is
absorbed into `R t`.  No conditional expectation, measurability, integrability,
adaptedness or measure-theoretic stochastic process is modelled.

`hbias_summable_of_summable_beta_sq` proves the convergence theorem's hypothesis
from two explicit hypotheses: the step size is bounded by `C` and
`∑ β_t² < ∞`.  `hbias_summable_stochastic` applies this to
`β_t = stochasticBeta n f R t` under `∑ (R t)² < ∞`.  The final theorem records
the corresponding non-claim: a t-independent `β ≡ B ≠ 0` does **not** make
`∑ η_t β_t²` summable, so a fixed geometric diameter bound cannot be substituted
without decay/summability.

## Deliberate non-claims

* **Not the full Go `Float` semantics.**  No float64 overflow, NaN/±Inf handling,
  rounding, `sort.Slice` stability or `errScoreOverflow` rejection is modelled;
  the model is over `ℝ`, where every score is finite.  The overflow guard is
  recorded as the predicate `finiteScoreGuard`, and its real-instance is proved,
  but the Float-level fail-closed behaviour is not machine-checked here.
* **Not Byzantine honesty or a separation-based selection guarantee.**  The
  theorems are uniform in the selected set: they hold for every set of the right
  cardinality.  Nothing claims the real rule returns an honest set, that the
  selection is unbiased, or that a separation margin implies honesty in this
  file (that is `KrumSelection.lean`'s `krum_selection_safe`, which needs its
  cluster/separation hypotheses).
* **Not a stochastic process.**  `β_t` is a real sequence; there is no probability
  space, filtration, conditional expectation or adaptedness statement.  A
  time-indexed candidate process `g_t` and the conditional-expectation bridge are
  outside this file.
* **Not the full Go implementation.**  `MultiKrumAggregate`, the elementwise mean,
  the `m > n−f` clamping path for `m = 0` beyond the documented effective size,
  and the exact Go floating-point bit behaviour are not formalised.
* **No empirical constant.**  `R`, `ρ`, `C` and the summable `R t` are explicit
  hypotheses; nothing asserts they hold in deployment.

No `sorry`, `admit` or custom axiom is used.
-/

namespace LeanFormalization.MultiKrumSelectionRule

open scoped BigOperators
open LeanFormalization

set_option linter.unusedSectionVars false

variable {n : ℕ}

/-! ## Lexicographic order on `(score, index)` -/

/-- Lexicographic order on pairs: compare the first coordinate, then the second. -/
abbrev lexLe (p q : ℝ × ℕ) : Prop :=
  p.1 < q.1 ∨ (p.1 = q.1 ∧ p.2 ≤ q.2)

lemma lexLe_isTrans : IsTrans (ℝ × ℕ) lexLe := by
  refine ⟨fun p q r hpq hqr => ?_⟩
  rcases hpq with hpq_lt | ⟨hpq_eq, hpq_le⟩
  · rcases hqr with hqr_lt | ⟨hqr_eq, hqr_le⟩
    · exact Or.inl (lt_trans hpq_lt hqr_lt)
    · exact Or.inl (by rw [← hqr_eq]; exact hpq_lt)
  · rcases hqr with hqr_lt | ⟨hqr_eq, hqr_le⟩
    · exact Or.inl (by rw [hpq_eq]; exact hqr_lt)
    · exact Or.inr ⟨by rw [hpq_eq, hqr_eq], le_trans hpq_le hqr_le⟩

lemma lexLe_antisymm : Std.Antisymm lexLe := by
  refine ⟨fun p q hpq hqp => ?_⟩
  rcases hpq with hpq_lt | ⟨hpq_eq, hpq_le⟩
  · rcases hqp with hqp_lt | ⟨hqp_eq, _⟩
    · exfalso; linarith
    · exfalso; linarith
  · rcases hqp with hqp_lt | ⟨hqp_eq, hqp_le⟩
    · exfalso; linarith
    · exact Prod.ext (by rw [hpq_eq, hqp_eq]) (le_antisymm hpq_le hqp_le)

lemma lexLe_total : Std.Total lexLe := by
  refine ⟨fun p q => ?_⟩
  rcases lt_trichotomy p.1 q.1 with hlt | heq | hgt
  · exact Or.inl (Or.inl hlt)
  · rcases lt_trichotomy p.2 q.2 with hlt | heq2 | hgt
    · exact Or.inl (Or.inr ⟨heq, le_of_lt hlt⟩)
    · exact Or.inl (Or.inr ⟨heq, le_of_eq heq2⟩)
    · exact Or.inr (Or.inr ⟨heq.symm, le_of_lt hgt⟩)
  · exact Or.inr (Or.inl hgt)

/-- `List.take` of a nodup list is nodup. -/
lemma nodup_take {α : Type*} (l : List α) (n : ℕ) (h : l.Nodup) : (l.take n).Nodup := by
  induction l generalizing n with
  | nil => simp
  | cons x xs ih =>
    obtain ⟨hxnot, hxs⟩ := List.nodup_cons.mp h
    cases n with
    | zero => simp
    | succ n =>
      rw [List.take_succ_cons]
      exact List.Nodup.cons (by
        intro hx
        exact hxnot ((List.take_subset n xs) hx)) (ih n hxs)

variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

/-- The real-valued Krum score of a candidate with the runtime neighbour count
`n - f - 2`: the sum of squared distances to its `n - f - 2` nearest other
candidates (the real model of `Specification.neighborScore`). -/
noncomputable def goScore (g : Fin n → E) (f : ℕ) (i : Fin n) : ℝ :=
  neighborScoreReal g i (n - f - 2)

/-- The rank key of a candidate: its neighbour score and its index. -/
noncomputable def key (g : Fin n → E) (f : ℕ) (i : Fin n) : ℝ × ℕ :=
  (goScore g f i, i.val)

noncomputable instance lexDecidableRel (g : Fin n → E) (f : ℕ) :
    DecidableRel (fun i j : Fin n => lexLe (key g f i) (key g f j)) :=
  fun _ _ => inferInstance

noncomputable instance lexIsTrans (g : Fin n → E) (f : ℕ) :
    IsTrans (Fin n) (fun i j => lexLe (key g f i) (key g f j)) :=
  ⟨fun a b c h1 h2 => lexLe_isTrans.trans (key g f a) (key g f b) (key g f c) h1 h2⟩

noncomputable instance lexAntisymm (g : Fin n → E) (f : ℕ) :
    Std.Antisymm (fun i j => lexLe (key g f i) (key g f j)) :=
  ⟨fun a b h1 h2 => by
    have h : key g f a = key g f b :=
      lexLe_antisymm.antisymm (key g f a) (key g f b) h1 h2
    exact Fin.ext (congrArg Prod.snd h)⟩

noncomputable instance lexTotal (g : Fin n → E) (f : ℕ) :
    Std.Total (fun i j => lexLe (key g f i) (key g f j)) :=
  ⟨fun a b => lexLe_total.total (key g f a) (key g f b)⟩

/-- Go's deterministic ranking: all candidates sorted by
`(neighbour score, index)`, i.e. score ascending with the lower index winning
ties.  This is the order Go's `sort.Slice` comparator implements. -/
noncomputable def goRanked (g : Fin n → E) (f : ℕ) : List (Fin n) :=
  Finset.univ.sort (fun i j => lexLe (key g f i) (key g f j))

theorem goRanked_nodup (g : Fin n → E) (f : ℕ) : (goRanked g f).Nodup := by
  dsimp [goRanked]
  exact Finset.sort_nodup _ _

theorem goRanked_pairwise (g : Fin n → E) (f : ℕ) :
    (goRanked g f).Pairwise (fun i j => lexLe (key g f i) (key g f j)) := by
  dsimp [goRanked]
  exact Finset.pairwise_sort _ _

theorem goRanked_length (g : Fin n → E) (f : ℕ) : (goRanked g f).length = n := by
  dsimp [goRanked]
  rw [Finset.length_sort, Finset.card_univ, Fintype.card_fin]

/-- The selected set: the first `m` candidates in Go's ranking. -/
noncomputable def goSelectionOf (g : Fin n → E) (f m : ℕ) : Finset (Fin n) :=
  ((goRanked g f).take m).toFinset

/-- Go's effective selection size: `m = 0` defaults to the neighbour count
`n - f - 2`; a caller-controlled `m` is clamped to `n - f`, so at least one
candidate is left out and the robustness filter cannot be disabled. -/
def goEffectiveM (n f m : ℕ) : ℕ :=
  if m = 0 then n - f - 2 else min m (n - f)

/-- Go's selection with its default/clamp applied to the caller's `m`. -/
noncomputable def goSelection (g : Fin n → E) (f m : ℕ) : Finset (Fin n) :=
  goSelectionOf g f (goEffectiveM n f m)

theorem goEffectiveM_zero (n f : ℕ) : goEffectiveM n f 0 = n - f - 2 := by
  simp [goEffectiveM]

/-- The effective size never exceeds Go's clamp `n - f`: at least one candidate is
left out, so the robustness filter cannot be disabled by a caller-controlled `m`. -/
theorem goEffectiveM_le (n f m : ℕ) : goEffectiveM n f m ≤ n - f := by
  unfold goEffectiveM
  split
  · omega
  · exact Nat.min_le_right _ _

/-- With a positive caller size already below the clamp, the effective size is that
size: Go does not truncate or default it. -/
theorem goEffectiveM_of_pos_le (n f m : ℕ) (hm : 0 < m) (hm' : m ≤ n - f) :
    goEffectiveM n f m = m := by
  unfold goEffectiveM
  rw [if_neg (by omega)]
  exact Nat.min_eq_left hm'

theorem goSelection_zero (g : Fin n → E) (f : ℕ) :
    goSelection g f 0 = goSelectionOf g f (n - f - 2) := by
  simp [goSelection, goEffectiveM_zero]

/-- Cardinality of the first `m` ranked candidates: `min m n`. -/
theorem goSelectionOf_card (g : Fin n → E) (f m : ℕ) :
    (goSelectionOf g f m).card = min m n := by
  dsimp [goSelectionOf, goRanked]
  have hnodup : ((Finset.univ.sort (fun i j => lexLe (key g f i) (key g f j))).take m).Nodup :=
    nodup_take _ m (Finset.sort_nodup _ _)
  rw [List.toFinset_card_of_nodup hnodup, List.length_take, Finset.length_sort,
    Finset.card_univ, Fintype.card_fin]

theorem goSelectionOf_card_eq (g : Fin n → E) (f m : ℕ) (hm : m ≤ n) :
    (goSelectionOf g f m).card = m := by
  rw [goSelectionOf_card, Nat.min_eq_left hm]

/-- Cardinality of `goSelection` for a caller size `m` with `0 < m ≤ n - f`: the
runtime selects exactly `m` candidates. -/
theorem goSelection_card_of_le (g : Fin n → E) (f m : ℕ)
    (hm : 0 < m) (hm' : m ≤ n - f) :
    (goSelection g f m).card = m := by
  rw [goSelection, goEffectiveM_of_pos_le n f m hm hm',
    goSelectionOf_card_eq (g := g) (f := f) (m := m) (by omega)]

theorem goSelection_card_eq (g : Fin n → E) (f m : ℕ) (hm : goEffectiveM n f m = m) :
    (goSelection g f m).card = min m n := by
  rw [goSelection, hm, goSelectionOf_card]

theorem goSelection_card_default (g : Fin n → E) (f : ℕ)
    (hguard : n > 2 * f + 2) :
    (goSelection g f 0).card = n - f - 2 := by
  rw [goSelection_zero]
  exact goSelectionOf_card_eq (g := g) (f := f) (m := n - f - 2) (by omega)

theorem goSelection_default_compl_card (g : Fin n → E) (f : ℕ)
    (hguard : n > 2 * f + 2) :
    (Finset.univ \ goSelection g f 0).card = f + 2 := by
  have hm : n - f - 2 ≤ n := by omega
  rw [goSelection_zero, card_sdiff_univ, Finset.card_univ, Fintype.card_fin]
  rw [goSelectionOf_card_eq (g := g) (f := f) (m := n - f - 2) hm]
  omega

/-- Membership/rank characterisation: a candidate is selected exactly when it occurs
before position `m` in the `(score, index)` ranking. -/
theorem mem_goSelectionOf (g : Fin n → E) (f m : ℕ) {i : Fin n}
    (hi : i ∈ goRanked g f) :
    i ∈ goSelectionOf g f m ↔ List.idxOf i (goRanked g f) < m := by
  simp [goSelectionOf, List.mem_toFinset, List.mem_take_iff_idxOf_lt hi]

/-! ## Aggregate bias bound instantiated at the selected set -/

/-- Diameter bound for an arbitrary effective size `m` (`0 < m < n`):
the selected aggregate differs from the full mean by at most
`((n − m)/n) · R`.  This is `mean_bias_of_diameter` specialised to the selected
set; no hypothesis on how the set was chosen. -/
theorem goSelectionOf_bias_of_diameter (g : Fin n → E) (f m : ℕ) (R : ℝ)
    (hm : 0 < m) (hmn : m < n)
    (hR : ∀ i j : Fin n, ‖g i - g j‖ ≤ R) :
    ‖mkAggregate g (goSelectionOf g f m) - mkAggregate g Finset.univ‖ ≤
      ((n - m : ℕ) : ℝ) / (n : ℝ) * R := by
  have hScard : 0 < (goSelectionOf g f m).card := by
    rw [goSelectionOf_card]
    exact lt_of_lt_of_le hm (le_min (le_refl m) (by omega))
  have hTcard : 0 < (Finset.univ \ goSelectionOf g f m).card := by
    rw [card_sdiff_univ, Finset.card_univ, Fintype.card_fin,
      goSelectionOf_card_eq (g := g) (f := f) (m := m) (by omega)]
    omega
  have hbias := mean_bias_of_diameter (g := g) (S := goSelectionOf g f m) R hR hScard hTcard
  have hmn' : m ≤ n := by omega
  have hpref : (((Finset.univ \ goSelectionOf g f m).card : ℝ) /
      ((Finset.univ : Finset (Fin n)).card : ℝ))
      = ((n - m : ℕ) : ℝ) / (n : ℝ) := by
    rw [card_sdiff_univ, Finset.card_univ, Fintype.card_fin,
      goSelectionOf_card_eq (g := g) (f := f) (m := m) hmn']
  rw [mean_eq_mkAggregate, mean_eq_mkAggregate] at hbias
  rwa [hpref] at hbias

/-- Ball bound for an arbitrary effective size `m` (`0 < m < n`): if every
candidate lies in a ball of radius `ρ` about `c`, the selected aggregate differs
from the full mean by at most `((n − m)/n) · 2ρ`. -/
theorem goSelectionOf_bias_of_ball (g : Fin n → E) (f m : ℕ) (c : E) (ρ : ℝ)
    (hm : 0 < m) (hmn : m < n)
    (hball : ∀ i : Fin n, ‖g i - c‖ ≤ ρ) :
    ‖mkAggregate g (goSelectionOf g f m) - mkAggregate g Finset.univ‖ ≤
      ((n - m : ℕ) : ℝ) / (n : ℝ) * (2 * ρ) := by
  have hScard : 0 < (goSelectionOf g f m).card := by
    rw [goSelectionOf_card]
    exact lt_of_lt_of_le hm (le_min (le_refl m) (by omega))
  have hTcard : 0 < (Finset.univ \ goSelectionOf g f m).card := by
    rw [card_sdiff_univ, Finset.card_univ, Fintype.card_fin,
      goSelectionOf_card_eq (g := g) (f := f) (m := m) (by omega)]
    omega
  have hbias := mean_bias_of_ball (g := g) (S := goSelectionOf g f m) c ρ hball hScard hTcard
  have hmn' : m ≤ n := by omega
  have hpref : (((Finset.univ \ goSelectionOf g f m).card : ℝ) /
      ((Finset.univ : Finset (Fin n)).card : ℝ))
      = ((n - m : ℕ) : ℝ) / (n : ℝ) := by
    rw [card_sdiff_univ, Finset.card_univ, Fintype.card_fin,
      goSelectionOf_card_eq (g := g) (f := f) (m := m) hmn']
  rw [mean_eq_mkAggregate, mean_eq_mkAggregate] at hbias
  rwa [hpref] at hbias

/-- Default runtime size (`m = 0`, i.e. `n − f − 2`) and the diameter bound:
`β = ((f+2)/n) · R = betaDiameter n f R`.  This is
`mkAggregate_bias_of_diameter` applied to the set the real rule returns. -/
theorem goSelection_default_bias_of_diameter (g : Fin n → E) (f : ℕ) (R : ℝ)
    (hguard : n > 2 * f + 2)
    (hR : ∀ i j : Fin n, ‖g i - g j‖ ≤ R) :
    ‖mkAggregate g (goSelection g f 0) - mkAggregate g Finset.univ‖ ≤ betaDiameter n f R := by
  rw [goSelection_zero]
  exact mkAggregate_bias_of_diameter g (goSelectionOf g f (n - f - 2)) R f hguard
    (by rw [goSelectionOf_card_eq]; omega) hR

/-- Default runtime size and the ball bound:
`β = 2 · ((f+2)/n) · ρ = betaRadius n f ρ`. -/
theorem goSelection_default_bias_of_ball (g : Fin n → E) (f : ℕ) (c : E) (ρ : ℝ)
    (hguard : n > 2 * f + 2)
    (hball : ∀ i : Fin n, ‖g i - c‖ ≤ ρ) :
    ‖mkAggregate g (goSelection g f 0) - mkAggregate g Finset.univ‖ ≤ betaRadius n f ρ := by
  rw [goSelection_zero]
  exact mkAggregate_bias_of_ball g (goSelectionOf g f (n - f - 2)) c ρ f hguard
    (by rw [goSelectionOf_card_eq]; omega) hball

/-! ## Finite-score guard and fail-closed outcome -/

/-- The number of candidates with finite scores in the real model: all of them. -/
def finiteScoreCount (n : ℕ) : ℕ := n

/-- Go's pass condition for the finite-score guard: at least `m` candidates have
finite scores.  In the real model this is `m ≤ n`. -/
def finiteScoreGuard (n m : ℕ) : Prop := m ≤ finiteScoreCount n

theorem finiteScoreGuard_real (n m : ℕ) : finiteScoreGuard n m ↔ m ≤ n := by
  simp [finiteScoreGuard, finiteScoreCount]

theorem finiteScoreGuard_of_le {n m : ℕ} (h : m ≤ n) : finiteScoreGuard n m :=
  (finiteScoreGuard_real n m).mpr h

/-- Go's round outcome: a selection when the finite-score guard passes, otherwise
the fail-closed rejection.  The real-number model has no non-finite scores, so the
rejection branch is unreachable here; it is retained to make Go's fail-closed
semantics explicit rather than implicit. -/
inductive SelectOutcome (n : ℕ) where
  | selected (sel : Finset (Fin n))
  | rejected

/-- Go's selection under the finite-score guard: the top-`m` set when the guard
passes, `rejected` otherwise (the latter is unreachable for real scores). -/
noncomputable def goSelect (g : Fin n → E) (f m : ℕ)
    (_h : finiteScoreGuard n m) : SelectOutcome n :=
  SelectOutcome.selected (goSelection g f m)

theorem goSelect_eq_selected (g : Fin n → E) (f m : ℕ)
    (_h : finiteScoreGuard n m) :
    goSelect g f m _h = SelectOutcome.selected (goSelection g f m) := rfl

/-! ## Correspondence with the abstract Krum score -/

theorem goScore_eq_krumScore {n : ℕ} (g : Fin n → E) (f : ℕ) (i : Fin n)
    (hk : n - f - 2 ≤ (Finset.univ.erase i).card) :
    goScore g f i = krumScore g i (n - f - 2) := by
  simpa [goScore] using
    (neighborScoreReal_eq_krumScore (g := g) (i := i) (k := n - f - 2) hk)

theorem goScore_eq_krumScore_of_guard {n : ℕ} (g : Fin n → E) (f : ℕ) (i : Fin n)
    (hguard : n > 2 * f + 2) :
    goScore g f i = krumScore g i (n - f - 2) := by
  apply goScore_eq_krumScore
  have hcard : (Finset.univ.erase i).card = n - 1 := by
    rw [Finset.card_erase_of_mem (Finset.mem_univ i), Finset.card_univ, Fintype.card_fin]
  rw [hcard]
  omega

/-! ## Stochastic β_t and the `hbias_summable` hypothesis -/

/-- The stochastic Multi-Krum bias bound at time `t`: the uniform diameter bound
for the candidate geometry observed at step `t`, with `R t` the step's diameter
bound.  This is a real-valued sequence; the randomness of the candidate set and of
the selection is absorbed into `R t`.  No probability space, filtration,
conditional expectation, integrability or adaptedness is modelled. -/
noncomputable def stochasticBeta (n f : ℕ) (R : ℕ → ℝ) (t : ℕ) : ℝ :=
  betaDiameter n f (R t)

theorem stochasticBeta_const (n f : ℕ) (R : ℝ) :
    stochasticBeta n f (fun _ => R) = fun _ => betaDiameter n f R := rfl

theorem stochasticBeta_const_apply (n f : ℕ) (R : ℝ) (t : ℕ) :
    stochasticBeta n f (fun _ => R) t = betaDiameter n f R := rfl

/-- Default-size diameter bound at a step whose candidate diameter is `R t`:
the realized bias is at most `stochasticBeta n f R t`. -/
theorem default_bias_bound_at_time (g : Fin n → E) (f : ℕ) (R : ℕ → ℝ) (t : ℕ)
    (hguard : n > 2 * f + 2)
    (hR : ∀ i j : Fin n, ‖g i - g j‖ ≤ R t) :
    ‖mkAggregate g (goSelection g f 0) - mkAggregate g Finset.univ‖ ≤
      stochasticBeta n f R t := by
  have h := goSelection_default_bias_of_diameter g f (R t) hguard hR
  simpa [stochasticBeta] using h

/-- If the step size is bounded by `C` and `∑ β_t² < ∞`, then
`∑ η_t β_t² < ∞`; this is the convergence theorem's `hbias_summable` hypothesis.
Both hypotheses are explicit. -/
theorem hbias_summable_of_summable_beta_sq (c : ℝ) (t₀ : ℕ) (β : ℕ → ℝ) (C : ℝ)
    (hc : 0 ≤ c) (hC : ∀ t, diminishingStep c t₀ t ≤ C)
    (hβsq : Summable (fun t => (β t)^2)) :
    Summable (fun t => diminishingStep c t₀ t * (β t)^2) := by
  refine Summable.of_nonneg_of_le (f := fun t => C * (β t)^2)
    (g := fun t => diminishingStep c t₀ t * (β t)^2) ?_ ?_ ?_
  · intro t
    exact mul_nonneg (div_nonneg hc (Nat.cast_nonneg _)) (sq_nonneg (β t))
  · intro t
    exact mul_le_mul_of_nonneg_right (hC t) (sq_nonneg (β t))
  · exact Summable.mul_left C hβsq

/-- Same, with the bounded-step hypothesis derived from `c ≥ 0` and `t₀ > 0`
(where `η_t ≤ c / t₀`). -/
theorem hbias_summable_of_summable_beta_sq_of_pos_t0 (c : ℝ) (t₀ : ℕ) (β : ℕ → ℝ)
    (hc : 0 ≤ c) (ht₀ : 0 < t₀)
    (hβsq : Summable (fun t => (β t)^2)) :
    Summable (fun t => diminishingStep c t₀ t * (β t)^2) := by
  refine hbias_summable_of_summable_beta_sq c t₀ β (c / t₀) hc ?_ hβsq
  intro t
  dsimp [diminishingStep]
  have hle : t₀ ≤ t + t₀ := by omega
  exact div_le_div_of_nonneg_left hc (by exact_mod_cast ht₀) (by exact_mod_cast hle)

/-- The stochastic instantiation: if `∑ (R t)² < ∞`, then
`∑ η_t (stochasticBeta n f R t)² < ∞`. -/
theorem hbias_summable_stochastic (c : ℝ) (t₀ : ℕ) (n f : ℕ) (R : ℕ → ℝ)
    (hc : 0 ≤ c) (ht₀ : 0 < t₀)
    (hR2 : Summable (fun t => (R t)^2)) :
    Summable (fun t => diminishingStep c t₀ t * (stochasticBeta n f R t)^2) := by
  have hβsq : Summable (fun t => (stochasticBeta n f R t)^2) := by
    have hconst : ∀ t, stochasticBeta n f R t ^ 2 =
        ((((f + 2 : ℕ) : ℝ) / (n : ℝ)) ^ 2) * (R t) ^ 2 := by
      intro t
      simp [stochasticBeta, betaDiameter]
      ring
    rw [show (fun t => stochasticBeta n f R t ^ 2) =
        fun t => ((((f + 2 : ℕ) : ℝ) / (n : ℝ)) ^ 2) * (R t) ^ 2 from by
      funext t
      exact hconst t]
    exact Summable.mul_left ((((f + 2 : ℕ) : ℝ) / (n : ℝ)) ^ 2) hR2
  exact hbias_summable_of_summable_beta_sq_of_pos_t0 c t₀ (stochasticBeta n f R) hc ht₀ hβsq

/-- Non-claim, made machine-checked: a t-independent `β ≡ B ≠ 0` does not satisfy
the summability hypothesis (the harmonic series diverges).  A fixed geometric
diameter bound therefore cannot be substituted for `β_t` without decay or a
summable-squared hypothesis. -/
theorem not_summable_const_beta (c : ℝ) (t₀ : ℕ) (B : ℝ)
    (hc' : c ≠ 0) (hB : B ≠ 0) :
    ¬ Summable (fun t => diminishingStep c t₀ t * B ^ 2) := by
  intro h
  have h' : Summable (fun t => B ^ 2 * diminishingStep c t₀ t) := by
    simpa [mul_comm] using h
  have hη : Summable (fun t => diminishingStep c t₀ t) :=
    (summable_mul_left_iff (f := fun t => diminishingStep c t₀ t) (a := B ^ 2)
      (pow_ne_zero 2 hB)).mp h'
  exact not_summable_diminishingStep c hc' t₀ hη

end LeanFormalization.MultiKrumSelectionRule

/-!
## Axiom audit

The build log records that the main results depend only on Lean/Mathlib's standard
axioms (`propext`, `Classical.choice`, `Quot.sound`), not on any custom axiom or
`sorry`.
-/

#print axioms LeanFormalization.MultiKrumSelectionRule.goSelectionOf_card
#print axioms LeanFormalization.MultiKrumSelectionRule.goSelection_default_bias_of_diameter
#print axioms LeanFormalization.MultiKrumSelectionRule.goSelection_default_bias_of_ball
#print axioms LeanFormalization.MultiKrumSelectionRule.hbias_summable_stochastic
#print axioms LeanFormalization.MultiKrumSelectionRule.not_summable_const_beta
