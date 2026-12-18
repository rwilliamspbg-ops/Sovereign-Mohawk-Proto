import Mathlib
import LeanFormalization.KrumSelectionAdversarial

/-!
# Selection safety under an explicit Honest/Separated predicate layer (rows 19 and 42)

This module adds a named predicate layer to the Multi-Krum selection results and
states the row 19 / row 42 conclusions **conditionally**, with the honest set,
the separated Byzantine set and the margin made explicit.

## Predicate layer

* `Honest H i` — candidate `i` is in the declared honest set `H`.
* `HonestIdentity H i` — the runtime Boolean identity label `honestIdentity H i`
  is `true`; provably equivalent to `Honest H i`.
* `SeparatedByz g H D j` — `j` is not honest and is at squared distance at least
  `D ^ 2` from every honest candidate.

## Conditional theorems (row 19 / row 42)

* `selection_safe_of_honest_and_separated` (row 19): with the honest set `H`,
  the separated Byzantine set `Far` (exactly the `SeparatedByz` candidates),
  the runtime guard `n > 2 f + 2`, the honest-cluster hypothesis and the margin
  `(n - f - 2) * 4 r ^ 2 < (n - 2 f - 1) * D ^ 2`, every honest candidate's
  Krum score is strictly below every separated Byzantine candidate's, so any
  minimizer is honest.
* `minimizer_honest_or_near_of_honest_and_separated` (row 42): under the split
  Byzantine hypothesis `Far ∪ Near = univ \ H` and the same assumptions, every
  Krum minimizer is honest or a `Near` infiltrator — never a separated
  Byzantine candidate.
* `minimizer_card_le_near`: the number of minimizers outside `H` is at most
  `Near.card` — the aggregate cardinality statement behind "the number of
  Byzantine winners is bounded by the number of infiltrators".
* `minimizer_honest_of_no_infiltrators`: if `Near = ∅`, every minimizer is
  honest.
* `neighborScoreReal_minimizer_honest_or_near`: the same classification for the
  pure ℝ model of the implementation score (`neighborScoreReal`), using
  `neighborScoreReal_eq_krumScore`; no Float ↔ Real bridge is claimed.

## Aggregate bias bounds

`honest_score_aggregate_bound` and `separated_score_aggregate_bound` state the
two sums (`k · 4 r²` and `(n - 2f - 1) · D²`) as standalone theorems, and
`aggregate_bias_gap` packages the strict gap between them.

## Separation-only obstruction (negative control)

`separationOnly_does_not_imply_honesty` and
`separationObstruction_bias_bound_fails` are machine-checked witnesses showing
that separation — with the runtime guard, the honest-set size, the split-Byz
hypothesis and the margin — does **not** by itself imply honesty or the honest
aggregate bias bound. In the witness all honest candidates are pairwise far
apart (so the honest-cluster hypothesis fails), a Byzantine candidate is
separated from every honest candidate by `D = 1000`, and that Byzantine
candidate is the unique Krum minimizer. The honest-cluster hypothesis is
therefore also load-bearing. The separate
`KrumSelectionAdversarial.krum_selection_separation_necessary` shows the
converse direction: once the honest cluster holds, dropping separation already
breaks the conclusion.

## Not claimed

* Not claimed: actual Go/Byzantine honesty, any runtime guarantee, or a
  Float ↔ Real bridge. `Honest`, `HonestIdentity` and `SeparatedByz` are model
  predicates about a declared honest set and a separation distance; they are
  not properties the protocol enforces and are not derived from Go.
* The score is the abstract normed-space `krumScore`; `Specification.neighborScore`
  is the runtime's concrete version and the correspondence is by definition.
-/

namespace LeanFormalization

open scoped BigOperators

set_option linter.unusedSectionVars false

/-! ## 1. Honest-identity predicate layer -/

section Identity

variable {α : Type*} [DecidableEq α]

/-- The honest-identity layer: the runtime Boolean label for whether client
identity `i` is in the declared honest set `H`. -/
def honestIdentity (H : Finset α) (i : α) : Bool := decide (i ∈ H)

/-- The honest-set predicate used by the selection theory: `i` lies in `H`. -/
def Honest (H : Finset α) (i : α) : Prop := i ∈ H

/-- The honest-identity predicate: the Boolean label is true. -/
def HonestIdentity (H : Finset α) (i : α) : Prop := honestIdentity H i = true

theorem honestIdentity_iff (H : Finset α) (i : α) :
    HonestIdentity H i ↔ i ∈ H := by
  simp [HonestIdentity, honestIdentity]

theorem honest_iff (H : Finset α) (i : α) : Honest H i ↔ i ∈ H := Iff.rfl

theorem honestIdentity_iff_honest (H : Finset α) (i : α) :
    HonestIdentity H i ↔ Honest H i := by
  rw [honestIdentity_iff, honest_iff]

theorem honestIdentity_of_honest (H : Finset α) (i : α) (h : Honest H i) :
    HonestIdentity H i := (honestIdentity_iff H i).mpr h

theorem honest_of_honestIdentity (H : Finset α) (i : α) (h : HonestIdentity H i) :
    Honest H i := (honest_iff H i).mpr ((honestIdentity_iff H i).mp h)

end Identity

/-! ## 2. Separated-Byzantine predicate -/

section Separation

variable {α : Type*} [DecidableEq α] [Fintype α]
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

/-- Byzantine candidate `j` separated from the honest set by at least `D`:
`j` is not honest and every honest candidate is at squared distance at least
`D ^ 2` from `j`. -/
def SeparatedByz (g : α → E) (H : Finset α) (D : ℝ) (j : α) : Prop :=
  j ∉ H ∧ ∀ i ∈ H, D ^ 2 ≤ distSq g j i

theorem separatedByz_iff (g : α → E) (H : Finset α) (D : ℝ) (j : α) :
    SeparatedByz g H D j ↔ j ∉ H ∧ ∀ i ∈ H, D ^ 2 ≤ distSq g j i :=
  Iff.rfl

theorem separatedByz_not_honest (g : α → E) (H : Finset α) (D : ℝ) (j : α)
    (h : SeparatedByz g H D j) : j ∉ H := h.1

theorem separatedByz_dist (g : α → E) (H : Finset α) (D : ℝ) (j : α)
    (h : SeparatedByz g H D j) (i : α) (hiH : i ∈ H) :
    D ^ 2 ≤ distSq g j i := h.2 i hiH

theorem separatedByz_of_not_honest (g : α → E) (H : Finset α) (D : ℝ) (j : α)
    (hjH : j ∉ H) (h : ∀ i ∈ H, D ^ 2 ≤ distSq g j i) :
    SeparatedByz g H D j := ⟨hjH, h⟩

/-- Honesty and separation are incompatible for the same candidate. -/
theorem not_honest_and_separated (g : α → E) (H : Finset α) (D : ℝ) (j : α) :
    ¬ (Honest H j ∧ SeparatedByz g H D j) := by
  rintro ⟨hH, hSep⟩
  exact hSep.1 hH

end Separation

/-! ## 3. Conditional selection safety (row 19) and minimizer classification (row 42) -/

section Conditional

variable {α : Type*} [DecidableEq α] [Fintype α]
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

/-- **Row 19, conditional on the explicit honesty/separation predicates.**
Under the row 19 hypotheses stated with `Honest` / `SeparatedByz`, where `Far`
is exactly the set of candidates separated from every honest candidate by at
least `D`, every honest candidate's Krum score is strictly below every
separated Byzantine candidate's. The guard `n > 2 f + 2`, the honest-cluster
hypothesis and the margin `(n - f - 2) * 4 r ^ 2 < (n - 2 f - 1) * D ^ 2` are
explicit. -/
theorem selection_safe_of_honest_and_separated
    (g : α → E) (H Far : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hHcard : H.card = n - f)
    (hFar_sub : Far ⊆ Finset.univ \ H)
    (hGuard : n > 2 * f + 2)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep_eq : ∀ j, j ∈ Far ↔ SeparatedByz g H D j)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2) :
    ∀ i, Honest H i → ∀ j, SeparatedByz g H D j →
      krumScore g j (n - f - 2) > krumScore g i (n - f - 2) := by
  intro i hiH j hjSep
  have hjFar : j ∈ Far := (hSep_eq j).mpr hjSep
  have hjFar_sub : j ∈ Finset.univ \ H := hFar_sub hjFar
  have hsep : ∀ i' ∈ Far, ∀ i'₀ ∈ H, D ^ 2 ≤ distSq g i' i'₀ := by
    intro i' hi' i'₀ hi'₀
    exact ((hSep_eq i').mp hi').2 i'₀ hi'₀
  exact krum_selection_safe g H Far n f r D hn hHcard hFar_sub hGuard hCluster hsep hMargin
    i hiH j hjFar

/-- **Row 42, conditional on the explicit honesty/separation predicates.**
Under the split Byzantine hypothesis `Far ∪ Near = univ \ H` and the same
honesty/separation/guard/margin assumptions, every Krum minimizer is honest or
a `Near` infiltrator — never a separated Byzantine candidate. -/
theorem minimizer_honest_or_near_of_honest_and_separated
    (g : α → E) (H Far Near : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hHcard : H.card = n - f)
    (hByz : Far ∪ Near = Finset.univ \ H)
    (hGuard : n > 2 * f + 2)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep_eq : ∀ j, j ∈ Far ↔ SeparatedByz g H D j)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2) :
    ∀ j, (∀ i, krumScore g j (n - f - 2) ≤ krumScore g i (n - f - 2)) →
      Honest H j ∨ j ∈ Near := by
  intro j hmin
  have hsepF : ∀ i ∈ Far, ∀ i₀ ∈ H, D ^ 2 ≤ distSq g i i₀ := by
    intro i hi i₀ hi₀
    exact ((hSep_eq i).mp hi).2 i₀ hi₀
  have h := krum_minimizer_in_honest_or_near g H Far Near n f r D hn hHcard hByz hGuard
    hCluster hsepF hMargin j hmin
  rcases h with hjH | hjN
  · exact Or.inl hjH
  · exact Or.inr hjN

/-- **Aggregate selection cardinality (row 42).** The number of Krum minimizers
outside the honest set is at most the number of infiltrators `Near`: every
separated Byzantine minimizer is excluded, so non-honest minimizers can only be
`Near` candidates. -/
theorem minimizer_card_le_near
    (g : α → E) (H Far Near : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hHcard : H.card = n - f)
    (hByz : Far ∪ Near = Finset.univ \ H)
    (hGuard : n > 2 * f + 2)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep_eq : ∀ j, j ∈ Far ↔ SeparatedByz g H D j)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2) :
    ((Finset.univ.filter
        (fun j => ∀ i, krumScore g j (n - f - 2) ≤ krumScore g i (n - f - 2))) \ H).card ≤
      Near.card := by
  apply Finset.card_le_card
  intro j hj
  have hjfilter : j ∈ Finset.univ.filter
      (fun j => ∀ i, krumScore g j (n - f - 2) ≤ krumScore g i (n - f - 2)) :=
    (Finset.mem_sdiff.mp hj).1
  rcases minimizer_honest_or_near_of_honest_and_separated g H Far Near n f r D hn hHcard
      hByz hGuard hCluster hSep_eq hMargin j (Finset.mem_filter.mp hjfilter).2 with
    hjH | hjN
  · exact False.elim ((Finset.mem_sdiff.mp hj).2 hjH)
  · exact hjN

/-- **Honest minimizers when there are no infiltrators.** If `Near = ∅`, every
Krum minimizer is honest, under the same row 19/42 hypotheses. -/
theorem minimizer_honest_of_no_infiltrators
    (g : α → E) (H Far Near : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hHcard : H.card = n - f)
    (hByz : Far ∪ Near = Finset.univ \ H)
    (hGuard : n > 2 * f + 2)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep_eq : ∀ j, j ∈ Far ↔ SeparatedByz g H D j)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2)
    (hNear_empty : Near = ∅) :
    ∀ j, (∀ i, krumScore g j (n - f - 2) ≤ krumScore g i (n - f - 2)) →
      Honest H j := by
  intro j hmin
  rcases minimizer_honest_or_near_of_honest_and_separated g H Far Near n f r D hn hHcard
      hByz hGuard hCluster hSep_eq hMargin j hmin with hjH | hjN
  · exact hjH
  · exfalso
    simp [hNear_empty] at hjN

/-- The row 42 classification for the pure ℝ model of the implementation score
`neighborScoreReal`. The Float ↔ Real bridge to the Go binary is not claimed;
this is the ℝ model only. -/
theorem neighborScoreReal_minimizer_honest_or_near
    (g : α → E) (H Far Near : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hHcard : H.card = n - f)
    (hByz : Far ∪ Near = Finset.univ \ H)
    (hGuard : n > 2 * f + 2)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep_eq : ∀ j, j ∈ Far ↔ SeparatedByz g H D j)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2) :
    ∀ j, (∀ i, neighborScoreReal g j (n - f - 2) ≤ neighborScoreReal g i (n - f - 2)) →
      Honest H j ∨ j ∈ Near := by
  have hk : ∀ i : α, n - f - 2 ≤ (Finset.univ.erase i).card := by
    intro i
    rw [Finset.card_erase_of_mem (Finset.mem_univ i), hn]
    omega
  intro j hmin
  rcases minimizer_honest_or_near_of_honest_and_separated g H Far Near n f r D hn hHcard
      hByz hGuard hCluster hSep_eq hMargin j (by
    intro i
    rw [← neighborScoreReal_eq_krumScore g j (n - f - 2) (hk j),
      ← neighborScoreReal_eq_krumScore g i (n - f - 2) (hk i)]
    exact hmin i) with hjH | hjN
  · exact Or.inl hjH
  · exact Or.inr hjN

end Conditional

/-! ## 4. Aggregate bias bounds -/

section Aggregate

variable {α : Type*} [DecidableEq α] [Fintype α]
variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

/-- **Aggregate honest bound.** Every honest candidate's Krum score is at most
`k · 4 r²`, the sum of its `k` nearest squared distances inside the honest
cluster, with `k = n - f - 2`. -/
theorem honest_score_aggregate_bound
    (g : α → E) (H : Finset α) (n f : ℕ) (r : ℝ)
    (hHcard : H.card = n - f)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2) :
    ∀ i ∈ H, krumScore g i (n - f - 2) ≤ (↑(n - f - 2) : ℝ) * (4 * r ^ 2) := by
  intro i hiH
  have hkle : n - f - 2 ≤ (H.erase i).card := by
    have hHcard' : (H.erase i).card = H.card - 1 := Finset.card_erase_of_mem hiH
    rw [hHcard] at hHcard'
    omega
  obtain ⟨S, hSsub, hScard⟩ := exists_subset_card_eq_of_le hkle
  have hSH : S ⊆ H := fun x hx => (Finset.mem_erase.mp (hSsub hx)).2
  have hSsub_univ : S ⊆ Finset.univ.erase i := fun x hx => by
    have h := Finset.mem_erase.mp (hSsub hx)
    exact Finset.mem_erase.mpr ⟨h.1, Finset.mem_univ x⟩
  have hHsub : H.erase i ⊆ Finset.univ.erase i := fun x hx => by
    have h := Finset.mem_erase.mp hx
    exact Finset.mem_erase.mpr ⟨h.1, Finset.mem_univ x⟩
  have hkle_univ : n - f - 2 ≤ (Finset.univ.erase i).card :=
    hkle.trans (Finset.card_le_card hHsub)
  refine krumScore_le_of_exists_subset g i (n - f - 2) hkle_univ hSsub_univ hScard ?_
  calc ∑ l ∈ S, distSq g i l ≤ ∑ l ∈ S, 4 * r ^ 2 := by
        apply Finset.sum_le_sum
        intro l hl
        exact hCluster i hiH l (hSH hl)
    _ = (↑(n - f - 2) : ℝ) * (4 * r ^ 2) := by
        rw [Finset.sum_const, nsmul_eq_mul, ← hScard]

/-- **Aggregate separated-Byzantine bound.** Every separated Byzantine
candidate's Krum score is at least `(n - 2f - 1) · D²`: at least `k - (f - 1)`
of its `k` nearest neighbours are honest and each is at squared distance at
least `D²`. -/
theorem separated_score_aggregate_bound
    (g : α → E) (Far H : Finset α) (n f : ℕ) (D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hfn : f ≤ n)
    (hHcard : H.card = n - f)
    (hFar_sub : Far ⊆ Finset.univ \ H)
    (hSep : ∀ j ∈ Far, ∀ i ∈ H, D ^ 2 ≤ distSq g j i) :
    ∀ j ∈ Far, (↑(n - 2 * f - 1) : ℝ) * D ^ 2 ≤ krumScore g j (n - f - 2) := by
  intro j hjFar
  have hjH' : j ∈ Finset.univ \ H := hFar_sub hjFar
  have hdiff : ((Finset.univ : Finset α) \ H).card = f := by
    have hHle : H.card ≤ (Finset.univ : Finset α).card :=
      Finset.card_le_card (Finset.subset_univ H)
    have hf_le_n : f ≤ n := hfn
    have h2 : ((Finset.univ : Finset α) \ H).card =
        (Finset.univ : Finset α).card - H.card := by
      rw [Finset.card_sdiff]
      simp
    rw [hn, hHcard] at h2
    omega
  have hf1 : 1 ≤ f := by
    have hpos : 0 < ((Finset.univ : Finset α) \ H).card := Finset.card_pos.mpr ⟨j, hjH'⟩
    rw [hdiff] at hpos
    omega
  have hjcard : (((Finset.univ : Finset α) \ H).erase j).card = f - 1 := by
    rw [Finset.card_erase_of_mem hjH']
    omega
  have hklower : n - f - 2 ≤ (Finset.univ.erase j).card := by
    have hmem : j ∈ Finset.univ := Finset.mem_univ j
    have hcard := Finset.card_erase_of_mem hmem
    rw [hn] at hcard
    omega
  refine le_krumScore_of_forall_subset g j (n - f - 2) hklower ?_
  intro S hSsub' hScard'
  have hSbyz : S \ H ⊆ ((Finset.univ : Finset α) \ H).erase j := by
    intro y hy
    simp only [Finset.mem_sdiff] at hy
    have hyUniv : y ∈ Finset.univ.erase j := hSsub' hy.1
    simp only [Finset.mem_erase] at hyUniv
    simp
    exact ⟨hyUniv.1, hy.2⟩
  have hbound : n - 2 * f - 1 ≤ (S ∩ H).card := by
    have h1 : (S \ H).card ≤ f - 1 := by
      have hle := Finset.card_le_card hSbyz
      rw [hjcard] at hle
      exact hle
    have h2 : (S \ H).card + (S ∩ H).card = S.card := Finset.card_sdiff_add_card_inter S H
    rw [hScard'] at h2
    calc n - 2 * f - 1
        = (n - f - 2) - (f - 1) := by omega
      _ ≤ (n - f - 2) - (S \ H).card := by omega
      _ = (S ∩ H).card := by omega
  calc (↑(n - 2 * f - 1) : ℝ) * D ^ 2
      ≤ (↑(S ∩ H).card : ℝ) * D ^ 2 := by
        apply mul_le_mul_of_nonneg_right _ (sq_nonneg D)
        exact_mod_cast hbound
    _ ≤ ∑ l ∈ S ∩ H, distSq g j l := by
        have hconst : (∑ l ∈ S ∩ H, (D ^ 2)) = (↑(S ∩ H).card : ℝ) * D ^ 2 := by
          rw [Finset.sum_const, nsmul_eq_mul]
        rw [← hconst]
        apply Finset.sum_le_sum
        intro l hl
        exact hSep j hjFar l (Finset.mem_of_mem_inter_right hl)
    _ ≤ ∑ l ∈ S, distSq g j l := by
        apply Finset.sum_le_sum_of_subset_of_nonneg (Finset.inter_subset_left)
        intro l _ _
        exact sq_nonneg _

/-- **Aggregate bias gap.** Under the row 19 hypotheses, every honest candidate's
aggregate bound is strictly below every separated Byzantine candidate's
aggregate bound, hence strictly below its score. -/
theorem aggregate_bias_gap
    (g : α → E) (H Far : Finset α) (n f : ℕ) (r D : ℝ)
    (hn : Finset.card (Finset.univ : Finset α) = n)
    (hfn : f ≤ n)
    (hHcard : H.card = n - f)
    (hFar_sub : Far ⊆ Finset.univ \ H)
    (hCluster : ∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * r ^ 2)
    (hSep : ∀ j ∈ Far, ∀ i ∈ H, D ^ 2 ≤ distSq g j i)
    (hMargin : (↑(n - f - 2) : ℝ) * (4 * r ^ 2)
        < (↑(n - 2 * f - 1) : ℝ) * D ^ 2) :
    ∀ i ∈ H, ∀ j ∈ Far,
      krumScore g i (n - f - 2) < krumScore g j (n - f - 2) := by
  intro i hiH j hjFar
  exact lt_of_le_of_lt (honest_score_aggregate_bound g H n f r hHcard hCluster i hiH)
    (lt_of_lt_of_le hMargin (separated_score_aggregate_bound g Far H n f D hn hfn hHcard
      hFar_sub hSep j hjFar))

end Aggregate

/-! ## 5. Separation-only obstruction -/

section Obstruction

variable {E : Type*} [NormedAddCommGroup E] [InnerProductSpace ℝ E]

/-- The obstruction model: honest candidates at `0, 2000, 4000, 6000`, a
separated Byzantine candidate at `1000`, and `k = 2` (so `n = 5`, `f = 1`). -/
def separationObstructionG : Fin 5 → ℝ := ![0, 2000, 4000, 6000, 1000]

/-- The honest set in the obstruction model. -/
def separationObstructionH : Finset (Fin 5) := {0, 1, 2, 3}

/-- The separated Byzantine set in the obstruction model. -/
def separationObstructionFar : Finset (Fin 5) := {4}

/-- The complement of the honest set is exactly the Byzantine candidate `4`. -/
theorem separationObstruction_univ_diff_H :
    (Finset.univ : Finset (Fin 5)) \ separationObstructionH = {4} := by
  ext x
  fin_cases x <;> simp [separationObstructionH]

/-- Distinct honest candidates are at squared distance at least `4 000 000`
(the closest pair is `0` and `2000`). -/
theorem separationObstruction_honest_pair_dist_sq_ge :
    ∀ i ∈ separationObstructionH, ∀ j ∈ separationObstructionH, i ≠ j →
      (4000000 : ℝ) ≤ distSq separationObstructionG i j := by
  intro i hi j hj hij
  fin_cases i <;> fin_cases j <;>
    simp [separationObstructionG, separationObstructionH, distSq] at hi hj hij ⊢ <;> norm_num

/-- Every honest candidate's Krum score is at least `4 000 000`: its two nearest
neighbours include an honest candidate other than itself, whose squared distance
from it is at least `4 000 000`. -/
theorem separationObstruction_honest_scores_ge :
    ∀ i ∈ separationObstructionH, (4000000 : ℝ) ≤ krumScore separationObstructionG i 2 := by
  intro i hi
  have hk : (2 : ℕ) ≤ (Finset.univ.erase i).card := by
    rw [Finset.card_erase_of_mem (Finset.mem_univ i)]
    simp
  refine le_krumScore_of_forall_subset separationObstructionG i 2 hk ?_
  intro S hS hScard
  have hS_has_H : ∃ l ∈ S, l ∈ separationObstructionH := by
    by_contra h
    push Not at h
    have hsub : S ⊆ (Finset.univ : Finset (Fin 5)) \ separationObstructionH := by
      intro l hl
      exact Finset.mem_sdiff.mpr ⟨Finset.mem_univ l, h l hl⟩
    have hcardle : S.card ≤
        ((Finset.univ : Finset (Fin 5)) \ separationObstructionH).card :=
      Finset.card_le_card hsub
    rw [separationObstruction_univ_diff_H] at hcardle
    norm_num at hcardle
    omega
  obtain ⟨l, hlS, hlH⟩ := hS_has_H
  have hne : l ≠ i := (Finset.mem_erase.mp (hS hlS)).1
  calc (4000000 : ℝ) ≤ distSq separationObstructionG i l :=
        separationObstruction_honest_pair_dist_sq_ge i hi l hlH (Ne.symm hne)
    _ ≤ ∑ l' ∈ S, distSq separationObstructionG i l' := by
        exact Finset.single_le_sum (f := distSq separationObstructionG i) (s := S)
          (fun l' _ => sq_nonneg
            (‖separationObstructionG i - separationObstructionG l'‖)) hlS

/-- The separated Byzantine candidate `4` has the 2-neighbour subset `{0, 1}` of
total squared distance `1000 ^ 2 + 1000 ^ 2 = 2 000 000`, so its Krum score is
at most that. -/
theorem separationObstruction_byzantine_score_le :
    krumScore separationObstructionG 4 2 ≤ 2000000 := by
  have hS : ({0, 1} : Finset (Fin 5)) ⊆ Finset.univ.erase 4 := by
    intro x hx
    simp only [Finset.mem_insert, Finset.mem_singleton] at hx
    rcases hx with rfl | rfl <;> simp
  have hcard : ({0, 1} : Finset (Fin 5)).card = 2 := by decide
  have hB : ∑ l ∈ ({0, 1} : Finset (Fin 5)), distSq separationObstructionG 4 l ≤ 2000000 := by
    rw [Finset.sum_insert (by simp), Finset.sum_singleton]
    simp [separationObstructionG, distSq]
    norm_num
  have hk : (2 : ℕ) ≤ ((Finset.univ : Finset (Fin 5)).erase 4).card := by
    rw [Finset.card_erase_of_mem (Finset.mem_univ 4)]
    norm_num
  exact krumScore_le_of_exists_subset separationObstructionG 4 2 hk hS hcard hB

/-- The separated Byzantine candidate `4` is the unique Krum minimizer in the
obstruction model: it is strictly better than every honest candidate. -/
theorem separationObstruction_byzantine_is_minimizer :
    ∀ i : Fin 5, krumScore separationObstructionG 4 2 ≤ krumScore separationObstructionG i 2 := by
  intro i
  by_cases hiH : i ∈ separationObstructionH
  · have hlt : krumScore separationObstructionG 4 2 < krumScore separationObstructionG i 2 :=
      lt_of_le_of_lt separationObstruction_byzantine_score_le
        (lt_of_lt_of_le (by norm_num) (separationObstruction_honest_scores_ge i hiH))
    exact le_of_lt hlt
  · have hi4 : i = 4 := by
      have : i ∈ (Finset.univ : Finset (Fin 5)) \ separationObstructionH :=
        Finset.mem_sdiff.mpr ⟨Finset.mem_univ i, hiH⟩
      rw [separationObstruction_univ_diff_H] at this
      simpa using this
    subst i
    exact le_refl _

/-- Separation holds: the Byzantine candidate `4` is at squared distance at
least `1000 ^ 2` from every honest candidate. -/
theorem separationObstruction_separated :
    ∀ i ∈ separationObstructionH, ∀ j ∈ separationObstructionFar,
      (1000 : ℝ) ^ 2 ≤ distSq separationObstructionG i j := by
  intro i hi j hj
  have hj4 : j = 4 := by
    fin_cases j <;> simp [separationObstructionFar] at hj ⊢
  subst j
  have hi_cases : i = 0 ∨ i = 1 ∨ i = 2 ∨ i = 3 := by
    simpa [separationObstructionH] using hi
  rcases hi_cases with rfl | rfl | rfl | rfl <;> simp [separationObstructionG, distSq] <;> norm_num

/-- The honest-cluster hypothesis fails: the honest candidates are not pairwise
within `4 * 0 ^ 2` (the closest distinct pair is already at `4 000 000`). -/
theorem separationObstruction_cluster_fails :
    ¬ (∀ i ∈ separationObstructionH, ∀ j ∈ separationObstructionH,
      distSq separationObstructionG i j ≤ 4 * (0 : ℝ) ^ 2) := by
  intro h
  have h01 := h 0 (by simp [separationObstructionH]) 1 (by simp [separationObstructionH])
  norm_num [separationObstructionG, distSq] at h01

/-- The row 19 safety conclusion fails: the separated Byzantine candidate `4`
beats the honest candidate `2`, so it is not true that every Byzantine
candidate's score is strictly above every honest candidate's. -/
theorem separationObstruction_safety_conclusion_fails :
    ¬ (∀ i ∈ separationObstructionH, ∀ j ∈ separationObstructionFar,
      krumScore separationObstructionG j 2 > krumScore separationObstructionG i 2) := by
  intro h
  have h2H : (2 : Fin 5) ∈ separationObstructionH := by simp [separationObstructionH]
  have h4F : (4 : Fin 5) ∈ separationObstructionFar := by simp [separationObstructionFar]
  have hgt := h 2 h2H 4 h4F
  have hlt : krumScore separationObstructionG 4 2 < krumScore separationObstructionG 2 2 :=
    lt_of_le_of_lt separationObstruction_byzantine_score_le
      (lt_of_lt_of_le (by norm_num) (separationObstruction_honest_scores_ge 2 h2H))
  linarith

/-- The honest aggregate bias bound fails: with `r = 0` and `k = 2` the bound
claims every honest score is at most `0`, but honest candidate `2` has score at
least `4 000 000`. -/
theorem separationObstruction_bias_bound_fails :
    ¬ (∀ i ∈ separationObstructionH,
      krumScore separationObstructionG i 2 ≤ ((2 : ℕ) : ℝ) * (4 * (0 : ℝ) ^ 2)) := by
  intro h
  have h2 := h 2 (by simp [separationObstructionH])
  linarith [separationObstruction_honest_scores_ge 2 (by simp [separationObstructionH])]

/-- **Separation-only obstruction.** Every row 19/42 hypothesis except the
honest-cluster hypothesis holds: the guard `5 > 2 * 1 + 2`, the honest-set size
`H.card = 4`, the split-Byz hypothesis `Far ∪ Near = univ \ H` with `Near = ∅`,
the separation `D = 1000`, and the margin all hold. The honest-cluster
hypothesis fails (honest candidates are pairwise far apart), and with it the
conclusion fails: the separated Byzantine candidate `4` is the unique Krum
minimizer, so not every minimizer is honest. Separation alone therefore does
not imply honesty — the honest cluster is also load-bearing. -/
theorem separationOnly_does_not_imply_honesty :
    ∃ (g : Fin 5 → ℝ) (H Far Near : Finset (Fin 5)),
      Finset.card (Finset.univ : Finset (Fin 5)) = 5 ∧
      H.card = 4 ∧
      Far ∪ Near = Finset.univ \ H ∧
      Near = ∅ ∧
      5 > 2 * 1 + 2 ∧
      (∀ i ∈ H, ∀ j ∈ Far, (1000 : ℝ) ^ 2 ≤ distSq g i j) ∧
      (((5 - 1 - 2 : ℕ) : ℝ) * (4 * (0 : ℝ) ^ 2)
        < ((5 - 2 * 1 - 1 : ℕ) : ℝ) * (1000 : ℝ) ^ 2) ∧
      ¬ (∀ i ∈ H, ∀ j ∈ H, distSq g i j ≤ 4 * (0 : ℝ) ^ 2) ∧
      ¬ (∀ i ∈ H, ∀ j ∈ Far, krumScore g j 2 > krumScore g i 2) := by
  refine ⟨separationObstructionG, separationObstructionH, separationObstructionFar, ∅, ?_, ?_, ?_, ?_, ?_, ?_, ?_, ?_⟩
  · simp
  · decide
  · ext x <;> simp [separationObstructionH, separationObstructionFar] <;> fin_cases x <;> simp
  · rfl
  · norm_num
  · intro i hi j hj
    exact separationObstruction_separated i hi j hj
  · norm_num
  · exact ⟨separationObstruction_cluster_fails, separationObstruction_safety_conclusion_fails⟩

end Obstruction

#print axioms selection_safe_of_honest_and_separated
#print axioms minimizer_honest_or_near_of_honest_and_separated
#print axioms minimizer_card_le_near
#print axioms minimizer_honest_of_no_infiltrators
#print axioms neighborScoreReal_minimizer_honest_or_near
#print axioms honest_score_aggregate_bound
#print axioms separated_score_aggregate_bound
#print axioms aggregate_bias_gap
#print axioms separationOnly_does_not_imply_honesty
#print axioms separationObstruction_byzantine_is_minimizer
#print axioms separationObstruction_bias_bound_fails
#print axioms separationObstruction_honest_scores_ge
