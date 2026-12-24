import Refinement.MultiKrumAlgorithm

/-!
# Federation committee aggregation: Lean ↔ Go compositional refinement

Isolates **one** orchestration aggregation path in `internal/federation`:

    RPCHandler.AggregateLoop / flushAsync
      → committeeGradients            (committee filter: authenticated, elected,
                                       one gradient per NodeID, deterministic order)
      → RPCHandler.aggregateCommittee (DeriveByzantineF + inner `n > 2f+2` guard)
      → RPCHandler.multiKrumAggregateF
      → internal.MultiKrumAggregate(updates, f, 0)
      → internal.MultiKrumSelect(updates, f, 0) + elementwise mean

`committeeGradients` is the **filter** step and is *parameterized*, not modeled:
the refinement below is stated for an arbitrary committee list `kept` of node
indices, with the hypotheses spelled out. Everything downstream (the tolerance
derivation, the Multi-Krum selection, and the mean) is modeled.

## Parameterized assumptions (explicit; none are proved here)

* `committee` (A1): `kept` is the authenticated committee set for the round —
  one gradient per `NodeID`, `Nodup`, drawn from the buffered round. Election,
  committee root, beacon hash and signature binding are out of scope here (see
  `Refinement.CommitteeElectionPath` for the election/root preimage and
  `committee_identity.go` for key binding).
* `aggregation` (A2): the round runs Multi-Krum over `kept` with the configured
  tolerance `f` and the **default** selection size `m = n - f - 2` (the Go call
  is `MultiKrumAggregate(updates, f, 0)`, where `m = 0` means the default), then
  publishes the elementwise mean of the selected updates. There is no mean
  fallback on this path.
* `length` (A3): `n = kept.length` and `n > 2f + 2`, so the Multi-Krum
  precondition holds and `m = n - f - 2 ≥ 1`; the published selection is a
  strict subset (at least two members excluded).
* `root` (A4): this path is tier-local. Forwarding the aggregate to the parent,
  root-tier final aggregation, and RPC/hash plumbing are **not** covered.
* `hash` (A5): node identity/hash values are opaque `Fin n` indices; no SHA-256
  or committee-root computation is modeled here (that is `CommitteeElectionPath`).

## What is proved

* `cA_reject_iff` — the composite committee path publishes an aggregate with the
  configured tolerance **iff** the Multi-Krum guard holds, and rejects otherwise.
* `cA_aggregate_eq_configured` — any published aggregate uses exactly the
  configured tolerance: it never caps `f` downward and never silently weakens the
  Byzantine guard.
* `cA_aggregate_leaves_two_out` — under the guard the published selection has
  size `n - f - 2`, i.e. at least two of the `n` members are excluded (the `f+2`
  Multi-Krum slack).
* `cASelected_length`, `cASelected_nodup` — the published selection is the first
  `n - f - 2` entries of the committee's `(score, index)` ranking, with distinct
  members.
* `cAAggregate_eq_mean`, `cAAggregate_eq_sum_div` — the published aggregate is
  the elementwise mean of the selected updates, equal to the sum scaled by `1/m`
  (the exact-arithmetic form of Go's accumulate-then-scale).
* `cAAggregate_eq_mkAggregate` — bridge to the pure model in
  `Refinement.MultiKrumAlgorithm` (`mkAggregate` = mean of the selection).
* `cAAggregate_perm` — the value depends only on the selected **multiset**:
  reordering the committee (or the selection) does not change the published vector.
* `cAAggregate_float_refines` — a Go float64 mean that is a permutation of the
  Lean selection and is within `eps` of the exact mean of that selection is
  within `eps` of the Lean committee aggregate.

## Non-claims

* **No IEEE-754 fact is proved.** `cAAggregate` is an exact-ℝ/ℚ model. Go's
  float64 accumulation order, overflow to `+Inf`, the scaled recomputation in
  `internal/multikrum.go`, and the `errScoreOverflow` fail-closed rejection are
  **not** modeled. They are pinned by the Go differential test
  (`internal/federation/committee_aggregation_differential_test.go`) as an
  *empirical* correspondence, not a machine-checked one.
* No `sorry`, `admit`, or custom `axiom`.
-/

namespace Refinement.FederationCommitteeAggregation

open Refinement.MultiKrumAlgorithm

/-! ## 1. The composite tolerance path (`RPCHandler.aggregateCommittee`) -/

/-- `DeriveByzantineF`'s decrement loop, modeled structurally on `f`
(`internal/aggregation_core.go`, `RPCHandler.aggregateCommittee`). -/
abbrev cADecrement (n f : ℕ) : ℕ := mkDecrementLoop n f

/-- Outcome of `RPCHandler.aggregateCommittee`. -/
inductive cAOutcome where
  /-- Aggregated with exactly the given tolerance. -/
  | aggregate (f : ℕ)
  /-- Round rejected (`aggregation_rejected`): no aggregate is published. -/
  | reject
  deriving DecidableEq

/-- `RPCHandler.aggregateCommittee`, modeled: derive `f'` from the configured
tolerance; if the decrement changed it, reject (a weaker guard would have to be
used); otherwise require the inner `n > 2f+2` precondition and aggregate with
exactly `f'`, or reject. There is no mean-fallback branch. -/
def cA (n configuredF : ℕ) : cAOutcome :=
  let f' := cADecrement n configuredF
  if f' = configuredF then
    if n > 2 * f' + 2 then .aggregate f' else .reject
  else .reject

/-- When the configured tolerance satisfies the guard, the decrement loop leaves
it unchanged (delegates to `mkDecrementLoop_eq_self_of_guard`). -/
theorem cADecrement_eq_self_of_guard (n f : ℕ) (h : n > 2 * f + 2) :
    cADecrement n f = f :=
  mkDecrementLoop_eq_self_of_guard n f h

/-- When the guard fails with positive configured tolerance, the loop strictly
decreases it (delegates to `mkDecrementLoop_lt_of_neg_guard`), so the path cannot
hand the weaker value to the aggregator. -/
theorem cADecrement_lt_of_neg_guard (n f : ℕ) (hf : 0 < f) (h : ¬ n > 2 * f + 2) :
    cADecrement n f < f :=
  mkDecrementLoop_lt_of_neg_guard n f hf h

/-- With the guard, the composite path aggregates with exactly the configured
tolerance. -/
theorem cA_aggregate_of_guard (n f : ℕ) (h : n > 2 * f + 2) :
    cA n f = .aggregate f := by
  have hf' : cADecrement n f = f := cADecrement_eq_self_of_guard n f h
  simp [cA, hf', h]

/-- Rejection when the guard fails: with positive tolerance the decrement strictly
lowers it (so the composite rejects), and with zero tolerance the inner
precondition still fails because `n ≤ 2`. -/
theorem cA_reject_of_neg_guard (n f : ℕ) (h : ¬ n > 2 * f + 2) :
    cA n f = .reject := by
  rcases Nat.eq_zero_or_pos f with rfl | hfpos
  · have hn : n ≤ 2 := by omega
    have hdec : cADecrement n 0 = 0 := rfl
    simp [cA, hdec, hn]
  · have hlt := cADecrement_lt_of_neg_guard n f hfpos h
    have hne : cADecrement n f ≠ f := by omega
    simp [cA, hne]

/-- **Composite committee path, iff form.** It rejects exactly when the
Multi-Krum guard `n > 2f + 2` fails. -/
theorem cA_reject_iff (n f : ℕ) :
    cA n f = .reject ↔ ¬ n > 2 * f + 2 := by
  constructor
  · intro hrej
    by_contra hguard
    rw [cA_aggregate_of_guard n f hguard] at hrej
    cases hrej
  · intro h
    exact cA_reject_of_neg_guard n f h

/-- Any published aggregate carries the configured tolerance: the path never caps
`f` downward and never aggregates with a weaker tolerance. -/
theorem cA_aggregate_eq_configured (n f g : ℕ) (h : cA n f = .aggregate g) : g = f := by
  have hguard : n > 2 * f + 2 := by
    by_contra hnot
    have hrej : cA n f = .reject := cA_reject_of_neg_guard n f hnot
    rw [hrej] at h
    cases h
  rw [cA_aggregate_of_guard n f hguard] at h
  injection h with hf
  exact hf.symm

/-- Under the guard the published selection size `n - f - 2` leaves out at least
two of the `n` committee members (the `f+2` Multi-Krum slack, `f ≥ 0`). -/
theorem cA_aggregate_leaves_two_out (n f : ℕ) (h : n > 2 * f + 2) :
    n - f - 2 ≤ n - 2 := by
  omega

/-! ## 2. Committee selection and aggregation -/

variable {n d : ℕ}

/-- The `(score, index)` ranking restricted to the committee list `kept`. -/
noncomputable def cARanked (kept : List (Fin n)) (score : Fin n → ℝ) : List (Fin n) :=
  kept.mergeSort (fun a b => mkLeq score a b)

/-- The published selection: the first `m = n - f - 2` entries of the committee
ranking, exactly as `MultiKrumAggregate(updates, f, 0)` selects (`m = 0` means
the default `n - f - 2`). -/
noncomputable def cASelected (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ) : List (Fin n) :=
  (cARanked kept score).take (mkEffectiveM kept.length f 0)

/-- The committee aggregate: the elementwise mean over the selected updates. -/
noncomputable def cAAggregate (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) : Fin d → ℝ :=
  fun c => mkMean (List.map (fun i => g i c) (cASelected kept f score))

/-- A prefix of a duplicate-free list is duplicate-free. -/
theorem nodup_take_of_nodup {α : Type*} (l : List α) (m : ℕ) (h : l.Nodup) :
    (l.take m).Nodup := by
  induction l generalizing m with
  | nil => simp
  | cons a t ih =>
    cases m with
    | zero => simp
    | succ m =>
      rw [List.take_succ_cons]
      rcases List.pairwise_cons.mp h with ⟨ha, ht⟩
      refine List.Nodup.cons ?_ (ih m ht)
      intro hm
      exact (ha a (List.mem_of_mem_take hm)) rfl

/-- The committee ranking is a permutation of the committee (no member added,
dropped, or duplicated) and has the committee's length. -/
theorem cARanked_perm (kept : List (Fin n)) (score : Fin n → ℝ) :
    (cARanked kept score).Perm kept := by
  unfold cARanked
  exact List.mergeSort_perm _ _

theorem cARanked_length (kept : List (Fin n)) (score : Fin n → ℝ) :
    (cARanked kept score).length = kept.length := by
  simp [cARanked]

/-- Under the length assumption, the published selection has exactly
`n - f - 2` entries. -/
theorem cASelected_length (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (h : kept.length > 2 * f + 2) :
    (cASelected kept f score).length = kept.length - f - 2 := by
  unfold cASelected
  rw [List.length_take, mkEffectiveM_default, cARanked_length]
  exact Nat.min_eq_left (by omega)

/-- The published selection is duplicate-free when the committee is. -/
theorem cASelected_nodup (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (hnd : kept.Nodup) : (cASelected kept f score).Nodup := by
  unfold cASelected
  exact nodup_take_of_nodup (cARanked kept score) _ ((cARanked_perm kept score).symm.nodup hnd)

/-- The published aggregate is the elementwise mean of the selected updates
(`Refinement.MultiKrumAlgorithm.mkAggregate`, applied to the committee
selection). -/
theorem cAAggregate_eq_mean (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) (c : Fin d) :
    cAAggregate kept f score g c =
      mkMean (List.map (fun i => g i c) (cASelected kept f score)) :=
  rfl

/-- Bridge to the pure model: the committee aggregate is `mkAggregate` of the
selection. -/
theorem cAAggregate_eq_mkAggregate (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) :
    cAAggregate kept f score g = mkAggregate g (cASelected kept f score) := by
  funext c
  rfl

/-- The aggregate equals the sum of the selected updates divided by the selection
size `m` — the exact-arithmetic form of Go's accumulate-then-`1/m` evaluation. -/
theorem cAAggregate_eq_sum_div (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) (c : Fin d) (m : ℕ)
    (hsel : (cASelected kept f score).length = m) :
    cAAggregate kept f score g c =
      ((cASelected kept f score).map (fun i => g i c)).sum / m := by
  simp [cAAggregate, mkMean, hsel]

/-- The aggregate depends only on the selected **multiset**: reordering the
committee, or the selection, does not change the published vector. -/
theorem cAAggregate_perm (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) (sel : List (Fin n))
    (hperm : sel.Perm (cASelected kept f score)) (c : Fin d) :
    mkMean (List.map (fun i => g i c) sel) = cAAggregate kept f score g c := by
  simp only [cAAggregate, mkMean]
  rw [List.Perm.sum_eq (List.Perm.map (fun i => g i c) hperm)]
  simp [List.length_map, List.Perm.length_eq hperm]

/-- **Float correspondence (falsifiable, not bit-equality).** If the Go float64
selection is a permutation of the Lean committee selection and the Go float64
mean of the selected updates is within `eps` (relative amplification `1 + |·|`)
of the exact mean of that selection, then it is within `eps` of the Lean committee
aggregate. The remaining gap — float64 accumulation order, overflow, and the
scaled recomputation in `internal/multikrum.go` — is not a theorem; it is pinned
by the Go differential test as an empirical correspondence. -/
theorem cAAggregate_float_refines (kept : List (Fin n)) (f : ℕ) (score : Fin n → ℝ)
    (g : Fin n → Fin d → ℝ) (goSel : List (Fin n)) (goMean : Fin d → ℝ) (eps : ℝ)
    (hperm : goSel.Perm (cASelected kept f score))
    (herr : ∀ c, |goMean c - mkMean (goSel.map (fun i => g i c))| ≤
      eps * (1 + |mkMean (goSel.map (fun i => g i c))|)) :
    ∀ c, |goMean c - cAAggregate kept f score g c| ≤
      eps * (1 + |cAAggregate kept f score g c|) := by
  intro c
  let selC : List ℝ := goSel.map (fun i => g i c)
  let selAC : List ℝ := (cASelected kept f score).map (fun i => g i c)
  have hpermC : selC.Perm selAC := by
    simp only [selC, selAC]
    exact List.Perm.map (fun i => g i c) hperm
  have hsum : selC.sum = selAC.sum := List.Perm.sum_eq hpermC
  have hlen : selC.length = selAC.length := List.Perm.length_eq hpermC
  have hmean : mkMean selC = mkMean selAC := by
    simp only [mkMean, hsum, hlen]
  have h' := herr c
  change |goMean c - mkMean selC| ≤ eps * (1 + |mkMean selC|) at h'
  rw [hmean] at h'
  simpa [cAAggregate] using h'

end Refinement.FederationCommitteeAggregation