import Mathlib

/-!
# Anchor shard quorum intersection and stall-exclusion isolation (Path 3)

This module models a multi-shard state machine and proves the quorum-intersection
and stall-exclusion isolation facts that Path 3 (Completeness & Omission
Resistance) rests on.  Everything here is an abstract finite model: no concrete
hashing, no network or socket behaviour, no message-passing scheduler, and no
adversary model.

## The model

* `ShardKind` — the per-shard state: `active`, `stalled`, `excluded`.
* `ShardConfig S` — the state machine at one instant: a function from the shards
  `Fin S` to `ShardKind`.
* `IsQuorum Q` — a quorum holds strictly more than half the shards:
  `S < 2 * Q.card`, equivalently `Q.card > S / 2` over the rationals
  (`isQuorum_iff_card_gt_half`).
* `QuorumSystem Qsys` — a family of quorums, every member of which is a quorum.
* `survivingQuorums Qsys R` — the subfamily of quorums lying entirely inside `R`.
* `Justified votes Q d` — the decision `d` is justified by quorum `Q` under the
  vote assignment `votes`.
* `timeoutStep` — the explicit timeout transition: a stalled shard becomes
  excluded and every other shard is untouched.

## What is proved

* `card_inter_ge` — the exact cardinality lower bound `|Q1| + |Q2| - S` on the
  intersection of two sets of shards drawn from `S` shards.
* `quorum_intersection` — two quorums of the same shard set intersect, from the
  cardinality hypotheses alone.
* `quorum_intersection_card` — the same statement with the hypotheses written in
  the `|Q| > S / 2` rational form.
* `quorum_intersection_omission` — consequently two conflicting decisions cannot
  both be justified: a shard in the intersection would have to vote for both, and
  `votes` is a function, so it cannot.
* `timeoutStep_stalled`, `timeoutStep_active`, `timeoutStep_excluded` — the
  transition touches exactly the stalled shards.
* `timeoutStep_never_revives` — exclusion is one-way: a shard is active after the
  step only if it was active before.
* `timeoutStep_idempotent_apply` — applying the timeout twice is the same as
  applying it once.
* `timeoutStep_degrades` and `timeoutStep_degrades_mono` — the step moves shards
  down the degradation order and preserves that order between two configurations.
* `remainingShards_subset_of_timeoutStep` — exclusion only shrinks the set of
  shards that are still in play.
* `timeout_preserves_live_quorum` — a quorum that is fully active before the
  timeout stays fully active after it.
* `survivingQuorums_isQuorum`, `survivingQuorums_intersect` — restricting a quorum
  system to the shards that survive cannot create disjoint quorums: every survivor
  is still a quorum of the full shard set, so it still intersects every other
  survivor.
* `exclusion_isolates_liveness` — if a quorum was live before the timeout, then
  after the timeout that same quorum is still live and lies inside the surviving
  shard set, so the restricted quorum system still contains a live quorum.
* `exclusion_preserves_quorum_properties` — the two isolation facts together: the
  restricted system is still a quorum system and still contains a live quorum.
* `halved_quorum_not_a_quorum`, `halved_quorum_intersection_fails`,
  `not_all_half_size_quorums_intersect` — negative controls: quorums of exactly
  half the shards need not intersect, the universal half-size claim is refuted by
  an explicit witness, and the dropped hypothesis is exactly what `IsQuorum`
  adds.

## Scope, stated openly

This is a **model-level isolation statement, not a production liveness proof**.
It does not model network partitions, asynchronous timing, crash recovery,
Byzantine behaviour, or an adversary that schedules messages.  In particular:

* `exclusion_isolates_liveness` *assumes* a quorum that is already live before
  the timeout.  It does not prove that a live quorum exists, and it does not
  prove that the system makes progress.  Existence of a live quorum is an input
  assumption, not a conclusion; deriving it needs assumptions about crash
  durations, timeout configuration, and network behaviour that are outside this
  model.
* Nothing here claims Byzantine fault tolerance, safety against malicious shards,
  or liveness under arbitrary crash and partition schedules.  `stalled` is a
  per-shard state label, not a fault model with timing.
* The cardinality hypotheses are load-bearing.  `halved_quorum_intersection_fails`
  shows that quorums of exactly half the shards can be disjoint, and
  `halved_quorum_not_a_quorum` records that such a set is not a quorum at all.

Every hypothesis is explicit, and every declaration is proved from them.

-/

/-! ### Per-shard state and the configuration -/

namespace Anchor

/-- The per-shard state of the multi-shard state machine. -/
inductive ShardKind where
  /-- The shard is serving. -/
  | active
  /-- The shard missed its deadline and has not been excluded yet. -/
  | stalled
  /-- The shard has been excluded by the timeout rule. -/
  | excluded
  deriving DecidableEq, Repr

namespace ShardKind

/-- Degradation level: `0` = active, `1` = stalled, `2` = excluded. -/
def rank : ShardKind → ℕ
  | .active => 0
  | .stalled => 1
  | .excluded => 2

/-- `Degrades a b` means `b` is at least as degraded as `a`. -/
def Degrades (a b : ShardKind) : Prop := rank a ≤ rank b

end ShardKind

/-- The state of a multi-shard system at one instant, indexed by the shards
`Fin S`.  The structure carries no other state: there is no log, no view, and no
message buffer in this model. -/
structure ShardConfig (S : ℕ) where
  /-- Per-shard state. -/
  kind : Fin S → ShardKind

/-- The shards that are not excluded. -/
def remainingShards {S : ℕ} (c : ShardConfig S) : Finset (Fin S) :=
  Finset.univ.filter (fun s => c.kind s ≠ ShardKind.excluded)

/-- A quorum: a set of shards holding strictly more than half of all `S` shards.
The cardinality hypothesis is `S < 2 * Q.card`, i.e. `Q.card > S / 2`. -/
def IsQuorum {S : ℕ} (Q : Finset (Fin S)) : Prop :=
  S < 2 * Q.card

/-- A quorum system is a family of quorums. -/
def QuorumSystem {S : ℕ} (Qsys : Finset (Finset (Fin S))) : Prop :=
  ∀ Q ∈ Qsys, IsQuorum Q

/-- The subfamily of `Qsys` consisting of the quorums that lie entirely inside
the shard set `R`. -/
def survivingQuorums {S : ℕ} (Qsys : Finset (Finset (Fin S)))
    (R : Finset (Fin S)) : Finset (Finset (Fin S)) :=
  Qsys.filter (fun Q => Q ⊆ R)

/-- A quorum is live in a configuration when every shard in it is active. -/
def LiveQuorum {S : ℕ} (c : ShardConfig S) (Q : Finset (Fin S)) : Prop :=
  ∀ s ∈ Q, c.kind s = ShardKind.active

/-- The explicit timeout transition: a stalled shard becomes excluded and every
other shard is left untouched. -/
def timeoutStep {S : ℕ} (c : ShardConfig S) : ShardConfig S :=
  { kind := fun s => match c.kind s with
      | .stalled => .excluded
      | k => k }

/-- A decision `d` is justified by quorum `Q` under the vote assignment `votes`
when every member of `Q` votes for `d`. -/
def Justified {S : ℕ} {D : Type} (votes : Fin S → D) (Q : Finset (Fin S))
    (d : D) : Prop :=
  ∀ s ∈ Q, votes s = d

/-- A quorum of exactly half the shards: `Q.card = S / 2`.  This is the size
class that the `IsQuorum` hypothesis excludes. -/
def HalfQuorum {S : ℕ} (Q : Finset (Fin S)) : Prop :=
  Q.card = S / 2

/-- Config `c` is at least as degraded as `c'` at every shard. -/
def ConfigDegrades {S : ℕ} (c c' : ShardConfig S) : Prop :=
  ∀ s, ShardKind.Degrades (c.kind s) (c'.kind s)

/-! ### Quorum intersection -/

/-- The intersection of two sets of shards drawn from `S` shards has at least
`Q1.card + Q2.card - S` members.

This is the exact counting bound: the union fits in `S` shards, so the overlap
must account for the part of `Q1.card + Q2.card` that exceeds `S`. -/
theorem card_inter_ge {S : ℕ} (Q1 Q2 : Finset (Fin S))
    (h : S ≤ Q1.card + Q2.card) :
    Q1.card + Q2.card - S ≤ (Q1 ∩ Q2).card := by
  have hunion : (Q1 ∪ Q2).card ≤ S := by
    calc (Q1 ∪ Q2).card ≤ (Finset.univ : Finset (Fin S)).card :=
        Finset.card_le_card (Finset.subset_univ _)
      _ = S := by simp
  have hsplit : (Q1 ∪ Q2).card + (Q1 ∩ Q2).card = Q1.card + Q2.card :=
    Finset.card_union_add_card_inter Q1 Q2
  omega

/-- A finset of positive cardinality has an element. -/
theorem exists_mem_of_card_pos {S : ℕ} {Q : Finset (Fin S)} (h : 0 < Q.card) :
    ∃ s, s ∈ Q := by
  by_contra hex
  push Not at hex
  have hempty : Q = ∅ := by
    ext s
    simp [hex]
  rw [hempty] at h
  simp at h

/-- `IsQuorum` is the same statement as `Q.card > S / 2` over the rationals. -/
theorem isQuorum_iff_card_gt_half {S : ℕ} (Q : Finset (Fin S)) :
    IsQuorum Q ↔ (Q.card : ℚ) > (S : ℚ) / 2 := by
  unfold IsQuorum
  constructor
  · intro h
    have h' : (S : ℚ) < 2 * (Q.card : ℚ) := by exact_mod_cast h
    linarith
  · intro h
    have h' : (S : ℚ) < 2 * (Q.card : ℚ) := by linarith
    exact_mod_cast h'

/-- **Quorum intersection.**  Any two quorums of the same `S` shards intersect:
there is a shard belonging to both.

The hypotheses are exactly the cardinality conditions `S < 2 * |Q1|` and
`S < 2 * |Q2|`, i.e. each quorum holds strictly more than half the shards.  No
other property of the quorum system is used: the conclusion follows from
`card_inter_ge` alone. -/
theorem quorum_intersection {S : ℕ} {Q1 Q2 : Finset (Fin S)}
    (hQ1 : IsQuorum Q1) (hQ2 : IsQuorum Q2) :
    ∃ s, s ∈ Q1 ∧ s ∈ Q2 := by
  unfold IsQuorum at hQ1 hQ2
  have hsum : S < Q1.card + Q2.card := by omega
  have hbound := card_inter_ge Q1 Q2 (le_of_lt hsum)
  have hpos : 0 < (Q1 ∩ Q2).card := by omega
  obtain ⟨s, hs⟩ := exists_mem_of_card_pos hpos
  exact ⟨s, Finset.mem_inter.mp hs⟩

/-- **Quorum intersection, rational cardinality form.**  The same result with the
hypotheses written as `|Q1| > S / 2` and `|Q2| > S / 2` over `ℚ`. -/
theorem quorum_intersection_card {S : ℕ} {Q1 Q2 : Finset (Fin S)}
    (hQ1 : (Q1.card : ℚ) > (S : ℚ) / 2)
    (hQ2 : (Q2.card : ℚ) > (S : ℚ) / 2) :
    ∃ s, s ∈ Q1 ∧ s ∈ Q2 :=
  quorum_intersection ((isQuorum_iff_card_gt_half Q1).mpr hQ1)
    ((isQuorum_iff_card_gt_half Q2).mpr hQ2)

/-- **Omission / no conflicting justifications.**  Two conflicting decisions
cannot both be justified by quorums of the same shard set.

If `d1` is justified by `Q1` and `d2` is justified by `Q2`, and both `Q1` and `Q2`
are quorums, then the two conclusions hold together: the quorums intersect
(some shard `s` lies in both) and `d1 = d2`.  The mechanism is the intersection:
`votes s = d1` and `votes s = d2`, and a function cannot return two different
values.  This is the omission-resistance property at the level of the model: a
quorum cannot be split to justify two different decisions. -/
theorem quorum_intersection_omission {S : ℕ} {D : Type} (votes : Fin S → D)
    {Q1 Q2 : Finset (Fin S)} {d1 d2 : D}
    (hQ1 : IsQuorum Q1) (hQ2 : IsQuorum Q2)
    (h1 : Justified votes Q1 d1) (h2 : Justified votes Q2 d2) :
    (∃ s, s ∈ Q1 ∧ s ∈ Q2) ∧ d1 = d2 := by
  obtain ⟨s, hs1, hs2⟩ := quorum_intersection hQ1 hQ2
  exact ⟨⟨s, hs1, hs2⟩, (h1 s hs1).symm.trans (h2 s hs2)⟩

/-! ### The timeout transition -/

/-- A stalled shard becomes excluded. -/
theorem timeoutStep_stalled {S : ℕ} (c : ShardConfig S) (s : Fin S)
    (h : c.kind s = .stalled) :
    (timeoutStep c).kind s = .excluded := by
  simp [timeoutStep, h]

/-- An active shard is untouched by the timeout. -/
theorem timeoutStep_active {S : ℕ} (c : ShardConfig S) (s : Fin S)
    (h : c.kind s = .active) :
    (timeoutStep c).kind s = .active := by
  simp [timeoutStep, h]

/-- An already excluded shard is untouched by the timeout. -/
theorem timeoutStep_excluded {S : ℕ} (c : ShardConfig S) (s : Fin S)
    (h : c.kind s = .excluded) :
    (timeoutStep c).kind s = .excluded := by
  simp [timeoutStep, h]

/-- Exclusion is one-way: a shard is active after the timeout only if it was
active before.  The transition never revives a stalled or excluded shard. -/
theorem timeoutStep_never_revives {S : ℕ} (c : ShardConfig S) (s : Fin S) :
    (timeoutStep c).kind s = ShardKind.active → c.kind s = ShardKind.active := by
  intro h
  cases hc : c.kind s with
  | active => rfl
  | stalled => simp [timeoutStep, hc] at h
  | excluded => simp [timeoutStep, hc] at h

/-- The timeout is idempotent on the state: applying it twice is the same as
applying it once, pointwise. -/
theorem timeoutStep_idempotent_apply {S : ℕ} (c : ShardConfig S) (s : Fin S) :
    (timeoutStep (timeoutStep c)).kind s = (timeoutStep c).kind s := by
  cases hc : c.kind s <;> simp [timeoutStep, hc]

/-- The step moves a shard down the degradation order: the new state is at least
as degraded as the old one. -/
theorem timeoutStep_degrades {S : ℕ} (c : ShardConfig S) (s : Fin S) :
    ShardKind.Degrades (c.kind s) ((timeoutStep c).kind s) := by
  unfold ShardKind.Degrades
  cases hc : c.kind s <;> simp [ShardKind.rank, timeoutStep, hc]

/-- Monotonicity in the degradation order: if `c` is at least as degraded as
`c'` at every shard, then so is `timeoutStep c` as compared with `timeoutStep c'`.
Exclusion never improves a configuration relative to another one. -/
theorem timeoutStep_degrades_mono {S : ℕ} (c c' : ShardConfig S)
    (h : ConfigDegrades c c') : ConfigDegrades (timeoutStep c) (timeoutStep c') := by
  intro s
  have hs : ShardKind.rank (c.kind s) ≤ ShardKind.rank (c'.kind s) := by
    simpa [ConfigDegrades, ShardKind.Degrades] using h s
  unfold ShardKind.Degrades
  cases hc : c.kind s <;> cases hc' : c'.kind s <;>
    simp [ShardKind.rank, timeoutStep, hc, hc'] at hs ⊢

/-- Exclusion only shrinks the set of shards that are still in play: the shards
that survive the timeout are a subset of the shards that were live before it. -/
theorem remainingShards_subset_of_timeoutStep {S : ℕ} (c : ShardConfig S) :
    remainingShards (timeoutStep c) ⊆ remainingShards c := by
  intro s hs
  simp only [remainingShards, Finset.mem_filter] at hs ⊢
  exact ⟨hs.1, by
    intro hs_excluded
    exact hs.2 (by simp [timeoutStep, hs_excluded])⟩

/-! ### Liveness and the restricted quorum system -/

/-- A quorum that is fully active before the timeout stays fully active after it.
The transition only ever turns `stalled` into `excluded`, so it cannot touch an
active shard. -/
theorem timeout_preserves_live_quorum {S : ℕ} (c : ShardConfig S)
    (Q : Finset (Fin S)) (h : LiveQuorum c Q) :
    LiveQuorum (timeoutStep c) Q := by
  intro s hs
  have hs' := h s hs
  simp [timeoutStep, hs']

/-- Every member of the restricted quorum system is still a quorum of the full
shard set: restricting to a shard subset only drops quorums, it does not change
their size. -/
theorem survivingQuorums_isQuorum {S : ℕ} (Qsys : Finset (Finset (Fin S)))
    (hsys : QuorumSystem Qsys) (R : Finset (Fin S)) {Q : Finset (Fin S)}
    (h : Q ∈ survivingQuorums Qsys R) : IsQuorum Q := by
  have h' : Q ∈ Qsys ∧ Q ⊆ R := by simpa [survivingQuorums] using h
  exact hsys Q h'.1

/-- **Intersection is preserved by restriction.**  Any two quorums of the
restricted system still intersect, because each is still a quorum of all `S`
shards.  Excluding shards cannot manufacture a disjoint pair. -/
theorem survivingQuorums_intersect {S : ℕ} (Qsys : Finset (Finset (Fin S)))
    (hsys : QuorumSystem Qsys) (R : Finset (Fin S)) {Q1 Q2 : Finset (Fin S)}
    (h1 : Q1 ∈ survivingQuorums Qsys R) (h2 : Q2 ∈ survivingQuorums Qsys R) :
    ∃ s, s ∈ Q1 ∧ s ∈ Q2 :=
  quorum_intersection (survivingQuorums_isQuorum Qsys hsys R h1)
    (survivingQuorums_isQuorum Qsys hsys R h2)

/-- **Isolation of liveness.**  If a quorum is live before the timeout, then
after the timeout that same quorum is still live and lies inside the surviving
shard set, so it belongs to the restricted quorum system.

This is a preservation statement, not a liveness proof: the hypothesis that a
live quorum exists is supplied by the caller, and the theorem says the timeout
cannot destroy it.  It makes no claim that the system progresses. -/
theorem exclusion_isolates_liveness {S : ℕ} (Qsys : Finset (Finset (Fin S)))
    (c : ShardConfig S)
    (hlive : ∃ Q ∈ Qsys, LiveQuorum c Q) :
    ∃ Q ∈ Qsys, Q ⊆ remainingShards (timeoutStep c) ∧
      LiveQuorum (timeoutStep c) Q := by
  obtain ⟨Q, hQmem, hQlive⟩ := hlive
  refine ⟨Q, hQmem, ?_, timeout_preserves_live_quorum c Q hQlive⟩
  intro s hs
  have hs' : (timeoutStep c).kind s ≠ ShardKind.excluded := by
    have := hQlive s hs
    simp [timeoutStep, this]
  simpa [remainingShards, Finset.mem_filter] using hs'

/-- **Combined isolation.**  Excluding stalled shards (a) leaves the restricted
quorum system a quorum system at all, and (b) keeps at least one live quorum
inside the surviving shard set, provided one was live before the timeout.

The hypothesis is exactly "a live quorum exists before the timeout"; the
conclusion is that the same quorum survives both the intersection property and
liveness.  No existence of a live quorum, and no claim of system progress, is
derived here. -/
theorem exclusion_preserves_quorum_properties {S : ℕ}
    (Qsys : Finset (Finset (Fin S))) (hsys : QuorumSystem Qsys)
    (c : ShardConfig S) (hlive : ∃ Q ∈ Qsys, LiveQuorum c Q) :
    QuorumSystem (survivingQuorums Qsys (remainingShards (timeoutStep c))) ∧
      ∃ Q ∈ survivingQuorums Qsys (remainingShards (timeoutStep c)),
        LiveQuorum (timeoutStep c) Q := by
  constructor
  · intro Q hQ
    exact survivingQuorums_isQuorum Qsys hsys _ hQ
  · obtain ⟨Q, hQmem, hQsub, hQlive⟩ := exclusion_isolates_liveness Qsys c hlive
    refine ⟨Q, ?_, hQlive⟩
    rw [survivingQuorums]
    exact Finset.mem_filter.mpr ⟨hQmem, hQsub⟩

/-! ### Negative controls: the cardinality hypothesis is load-bearing -/

/-- At `S = 4`, the pair `{0, 1}` has exactly two shards, i.e. half the shard
set. -/
theorem halved_quorum_card : ({0, 1} : Finset (Fin 4)).card = 2 := by
  decide

/-- At `S = 4`, the pair `{2, 3}` has exactly two shards, i.e. half the shard
set. -/
theorem halved_quorum_card2 : ({2, 3} : Finset (Fin 4)).card = 2 := by
  decide

/-- A set of exactly half the shards is not a quorum: at `S = 4` the pair
`{0, 1}` has two shards, and `4 < 2 * 2` is false. -/
theorem halved_quorum_not_a_quorum :
    ¬ IsQuorum ({0, 1} : Finset (Fin 4)) := by
  unfold IsQuorum
  rw [halved_quorum_card]
  norm_num

/-- **Negative control.**  There exist two half-size shard sets that are disjoint:
at `S = 4`, `{0, 1}` and `{2, 3}` each hold exactly half the shards, their
intersection is empty, and no shard lies in both.  This is why the strict
majority cardinality hypothesis in `quorum_intersection` cannot be dropped. -/
theorem halved_quorum_intersection_fails :
    ∃ (S : ℕ) (Q1 Q2 : Finset (Fin S)),
      HalfQuorum Q1 ∧ HalfQuorum Q2 ∧ (Q1 ∩ Q2).card = 0 ∧
        ∀ s, s ∉ Q1 ∩ Q2 := by
  refine ⟨4, ({0, 1} : Finset (Fin 4)), ({2, 3} : Finset (Fin 4)), ?_, ?_, ?_, ?_⟩
  · unfold HalfQuorum
    norm_num [halved_quorum_card]
  · unfold HalfQuorum
    norm_num [halved_quorum_card2]
  · decide
  · decide

/-- The universal half-size claim is false: not every two sets of half the shards
share a shard, as the witness above shows. -/
theorem not_all_half_size_quorums_intersect :
    ¬ ∀ (S : ℕ) (Q1 Q2 : Finset (Fin S)),
      HalfQuorum Q1 → HalfQuorum Q2 → ∃ s, s ∈ Q1 ∧ s ∈ Q2 := by
  intro h
  obtain ⟨S, Q1, Q2, h1, h2, hcard, hnone⟩ := halved_quorum_intersection_fails
  obtain ⟨s, hs⟩ := h S Q1 Q2 h1 h2
  obtain ⟨hs1, hs2⟩ := hs
  exact hnone s (Finset.mem_inter.mpr ⟨hs1, hs2⟩)

/-- **Cross-shard liveness isolation.**  Excluding stalled shards preserves, at
once, (a) that the restricted quorum system is still a quorum system, (b) the
intersection property among the restricted quorums, and (c) the liveness of at
least one quorum that was live before the timeout.

The hypotheses are: `Qsys` is a quorum system, and at least one quorum of `Qsys`
is live in `c` (every member of that quorum is active).  The conclusion is about
the subfamily of quorums lying inside the shards that survive the timeout, so it
is a model-level isolation statement: it says the timeout cannot destroy a live
quorum or manufacture a disjoint pair.  It does not prove that a live quorum
exists, does not prove that the system progresses, and makes no claim about
network partitions, adversary scheduling, crash timing, or Byzantine faults. -/
theorem cross_shard_liveness_isolation {S : ℕ}
    (Qsys : Finset (Finset (Fin S))) (hsys : QuorumSystem Qsys)
    (c : ShardConfig S) (hlive : ∃ Q ∈ Qsys, LiveQuorum c Q) :
    QuorumSystem (survivingQuorums Qsys (remainingShards (timeoutStep c))) ∧
      (∀ Q ∈ survivingQuorums Qsys (remainingShards (timeoutStep c)),
        ∀ Q' ∈ survivingQuorums Qsys (remainingShards (timeoutStep c)),
          ∃ s, s ∈ Q ∧ s ∈ Q') ∧
      ∃ Q ∈ survivingQuorums Qsys (remainingShards (timeoutStep c)),
        LiveQuorum (timeoutStep c) Q := by
  obtain ⟨hsys', hQ⟩ := exclusion_preserves_quorum_properties Qsys hsys c hlive
  refine ⟨hsys', ?_, hQ⟩
  intro Q1 h1 Q2 h2
  exact survivingQuorums_intersect Qsys hsys _ h1 h2

end Anchor