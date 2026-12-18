import Mathlib

/-!
# Scoped Go `float64` semantics for the MultiKrum selector

This is a **scoped model**, not a full IEEE-754 or Go runtime model. It records
the behaviours the selector actually depends on:

* the ordered classification of a `float64` as finite / `-Inf` / `+Inf` / `NaN`,
  with every comparison against `NaN` false and `-Inf < finite < +Inf`;
* NaN propagation (NaN is never equal or less than anything, including itself);
* an explicit overflow threshold `B`: a finite sum/product above `B` is modelled
  as `+Inf` (saturation, not capping at `MaxFloat64`);
* the selection rule's fail-closed cardinality behaviour: when at least `m`
  candidates have finite scores, any selected set of size `m` is contained in
  the finite-score set; when fewer than `m` are finite, no full selection exists
  and the round is rejected;
* `sort.Slice` is not stable: two different orders of equal scores are both
  sorted, so sortedness alone does not determine the order;
* a score-based selector is a function of the score list, and a separation
  property of client identities alone does not determine that selection.

**Not claimed.** This is not full IEEE-754 (no bit patterns, subnormals, signed
zero, rounding modes, or Go runtime behavior), not a real selection-rule
guarantee, not Byzantine honesty/separation, and not a stochastic process. The
finite values are modelled as rationals (every binary64 finite value is dyadic);
`B` is an explicit threshold parameter, not a claim about a particular
`MaxFloat64` literal. The real-valued core remains
`LeanFormalization.MultiKrumSelectionRule` over `ℝ`.
-/

namespace LeanFormalization.GoFloatSemantics

inductive F64 where
  | finite (x : ℚ)
  | negInf
  | posInf
  | nan
deriving DecidableEq, Repr

namespace F64

def isFinite : F64 → Bool
  | finite _ => true
  | _ => false

def isNaN : F64 → Bool
  | nan => true
  | _ => false

@[simp] theorem isFinite_fin (x : ℚ) : (finite x).isFinite = true := rfl
@[simp] theorem isFinite_negInf : negInf.isFinite = false := rfl
@[simp] theorem isFinite_posInf : posInf.isFinite = false := rfl
@[simp] theorem isFinite_nan : nan.isFinite = false := rfl
@[simp] theorem isNaN_nan : nan.isNaN = true := rfl
@[simp] theorem isNaN_fin (x : ℚ) : (finite x).isNaN = false := rfl
@[simp] theorem isNaN_negInf : negInf.isNaN = false := rfl
@[simp] theorem isNaN_posInf : posInf.isNaN = false := rfl

/-- IEEE-style `<`: false with NaN, `-Inf` below every finite value, `+Inf`
above every finite value, finite values by the rational order. -/
def lt : F64 → F64 → Prop
  | nan, _ => False
  | _, nan => False
  | negInf, negInf => False
  | negInf, _ => True
  | posInf, _ => False
  | finite x, finite y => x < y
  | finite _, posInf => True
  | finite _, negInf => False

/-- IEEE-style equality: false with NaN, finite values by rational equality,
each sentinel equals itself and nothing else. -/
def eq : F64 → F64 → Prop
  | nan, _ => False
  | _, nan => False
  | finite x, finite y => x = y
  | negInf, negInf => True
  | posInf, posInf => True
  | _, _ => False

/-- Weak order. -/
def le (x y : F64) : Prop := lt x y ∨ eq x y

/-- Boolean weak order for concrete list sorting (NaN false). -/
def leB : F64 → F64 → Bool
  | nan, _ => false
  | _, nan => false
  | negInf, negInf => true
  | negInf, _ => true
  | posInf, _ => false
  | finite x, finite y => decide (x ≤ y)
  | finite _, posInf => true
  | finite _, negInf => false

@[simp] theorem lt_nan_left (x : F64) : ¬ lt nan x := by cases x <;> simp [lt]
@[simp] theorem lt_nan_right (x : F64) : ¬ lt x nan := by cases x <;> simp [lt]
@[simp] theorem eq_nan_left (x : F64) : ¬ eq nan x := by cases x <;> simp [eq]
@[simp] theorem eq_nan_right (x : F64) : ¬ eq x nan := by cases x <;> simp [eq]

theorem lt_finite (x y : ℚ) : lt (finite x) (finite y) ↔ x < y := by simp [lt]
theorem eq_finite (x y : ℚ) : eq (finite x) (finite y) ↔ x = y := by simp [eq]
theorem lt_posInf (x : ℚ) : lt (finite x) posInf := by simp [lt]
theorem lt_negInf (x : ℚ) : lt negInf (finite x) := by simp [lt]
theorem lt_negInf_posInf : lt negInf posInf := by simp [lt]
theorem lt_posInf_not : ¬ lt posInf (finite (0 : ℚ)) := by simp [lt]
theorem lt_posInf_posInf : ¬ lt posInf posInf := by simp [lt]
theorem eq_posInf : eq posInf posInf := by simp [eq]
theorem eq_negInf : eq negInf negInf := by simp [eq]
theorem neq_posInf_finite (x : ℚ) : ¬ eq posInf (finite x) := by simp [eq]
theorem neq_finite_posInf (x : ℚ) : ¬ eq (finite x) posInf := by simp [eq]

/-- The IEEE relation is not a total order: NaN is comparable with nothing. -/
theorem not_total_lt : ¬ Std.Total lt := by
  intro h
  have := h.total nan nan
  simp [lt] at this

end F64

open F64

/-!
## 3. Overflow saturation with an explicit threshold

`B` is an explicit finite threshold. A finite rational sum/product above `B` is
modelled as `+Inf`; no capping at `MaxFloat64` is claimed. This isolates the
selector's overflow rejection/saturation behavior without asserting a particular
binary64 literal.
-/

def overflows (B : ℚ) (x : ℚ) : Prop := B < x

instance (B x : ℚ) : Decidable (overflows B x) :=
  decidable_of_iff (B < x) Iff.rfl

def satAdd (B : ℚ) (x y : ℚ) : F64 :=
  if overflows B (x + y) then posInf else finite (x + y)

theorem satAdd_overflow (B x y : ℚ) (h : overflows B (x + y)) :
    satAdd B x y = posInf := by
  simp [satAdd, h]

theorem satAdd_finite (B x y : ℚ) (h : ¬ overflows B (x + y)) :
    satAdd B x y = finite (x + y) := by
  simp [satAdd, h]

/-!
## 4. Selection cardinality and fail-closed rejection

`finiteScores` keeps indices whose score is finite. If a selected set has size
`m` and is contained in `finiteScores`, then at least `m` scores are finite;
consequently, when fewer than `m` scores are finite, no full selection exists.
This is the cardinality half of the Go rule's fail-closed behavior (the actual
ranking/`sort.Slice` tie behavior is the separate section below).
-/

def finiteScores {n : ℕ} (B : ℚ) (scores : Fin n → ℚ) : Finset (Fin n) :=
  Finset.univ.filter (fun i => ¬ overflows B (scores i))

theorem mem_finiteScores {n : ℕ} (B : ℚ) (scores : Fin n → ℚ) (i : Fin n) :
    i ∈ finiteScores B scores ↔ ¬ overflows B (scores i) := by
  simp [finiteScores]

theorem finiteScores_subset {n : ℕ} (B : ℚ) (scores : Fin n → ℚ)
    (S : Finset (Fin n)) (hS : S ⊆ finiteScores B scores) :
    ∀ i ∈ S, ¬ overflows B (scores i) := by
  intro i hi
  exact (mem_finiteScores B scores i).mp (hS hi)

theorem no_full_selection_when_fewer {n : ℕ} (B : ℚ) (scores : Fin n → ℚ)
    (m : ℕ) (h : m > (finiteScores B scores).card) :
    ¬ ∃ S : Finset (Fin n), S.card = m ∧ S ⊆ finiteScores B scores := by
  rintro ⟨S, rfl, hS⟩
  have hle := Finset.card_le_card hS
  omega

/-!
## 5. `sort.Slice` is not stable

Two different orders of equal scores are both sorted by score, so sortedness
alone does not determine the order (and a top-`m` taken by position is not
determined by the scores alone).
-/

def ScorePair := F64 × ℕ

def scoreLE (p q : ScorePair) : Prop := leB p.1 q.1 = true

def scoreLEB (p q : ScorePair) : Bool := leB p.1 q.1

def SortedB (R : ScorePair → ScorePair → Bool) : List ScorePair → Bool
  | [] => true
  | [_] => true
  | p :: q :: l => R p q && SortedB R (q :: l)

theorem sort_not_stable :
    SortedB scoreLEB [(finite 1, 0), (finite 1, 1)] = true ∧
      SortedB scoreLEB [(finite 1, 1), (finite 1, 0)] = true := by
  decide

/-!
## 6. Score-based selection and identity-only separation

A selector that takes the score list is a function of that list; changing client
identities while preserving scores cannot change the selection. Conversely, a
separation property of the identities alone can change while the scores (and
hence the score-based selection) stay fixed, so separation alone does not
determine the selection.
-/

structure Client where
  id : ℕ
  score : F64
deriving DecidableEq, Repr

def clientScores (cs : List Client) : List F64 := cs.map Client.score

theorem selection_eq_of_scores_eq (sel : List F64 → ℕ → List ℕ)
    (cs cs' : List Client) (m : ℕ)
    (h : clientScores cs = clientScores cs') :
    sel (clientScores cs) m = sel (clientScores cs') m := by
  rw [h]

def allSmallIds (cs : List Client) : Prop := ∀ c ∈ cs, c.id < 2

theorem separation_does_not_determine_selection :
    ∃ cs cs' : List Client,
      clientScores cs = clientScores cs' ∧ allSmallIds cs ∧ ¬ allSmallIds cs' := by
  refine ⟨[{ id := 0, score := finite 1}, { id := 1, score := finite 2}],
          [{ id := 2, score := finite 1}, { id := 3, score := finite 2}],
          ?_, ?_, ?_⟩
  · rfl
  · intro c hc
    simp at hc
    rcases hc with rfl | rfl <;> norm_num
  · intro h
    have h2 := h { id := 2, score := finite 1 } (by simp)
    norm_num at h2

end LeanFormalization.GoFloatSemantics