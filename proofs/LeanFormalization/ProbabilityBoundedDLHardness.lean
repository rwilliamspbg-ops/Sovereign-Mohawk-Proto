/-
Copyright (c) 2026 Sovereign Mohawk contributors. Released under Apache 2.0.
A probability-bounded replacement for `SchnorrDLHard` (issue #468).

It reuses only the proved forking/algebra layer
of `LeanFormalization.SchnorrForking` (the extractor `fork_recovers_key` and the
`SchnorrAdversary` / `SuccSet` / `Extracts` model) and replaces the vacuous
hardness wrapper `SchnorrDLHard` with an explicit finite-sample probability
bound. The legacy `SchnorrDLHard` remains in `SchnorrForking.lean`; migrating
its four consumers to this model is tracked in issue #468.
-/
import Mathlib
import LeanFormalization.SchnorrForking

/-!
# A non-vacuous, probability-bounded discrete-log hardness model

The old model (still in `SchnorrForking.lean`) was

    def SchnorrDLHard : Prop := ∀ adv pk, adv pk ≠ some pk

which `schnorrDLHard_unsat` refutes with `fun x => some x`: every algorithm can
"recover" a key it is handed, so no theorem assuming it has content.

This draft keeps the sound forking algebra but changes the hardness wrapper to
the standard cryptographic shape:

* **distinct types** — a secret exponent (`SecretExponent q = ZMod q`) and a
  public key (`PublicKey q`, a structure wrapping `ZMod q`) are different types;
* **restricted adversary** — a `DLPAdversary` consumes only the public key and a
  finite random tape `RandomTape t = Fin t → Bool`;
* **hardness as a bound** — `DLPHardBound ε A` bounds the *average success
  probability* of `A` over uniformly sampled keys and tapes by a parameter
  `ε`, instead of demanding universal failure. It is satisfiable for every
  `ε ≥ 0` (the `none` adversary succeeds with probability `0`);
* **a real reduction** — `forger_success_le_forking_plus_hardness` shows a
  forger's success probability is at most the forking bound `1/N` plus the
  hardness parameter `ε`.

The assumption is now a visible resource/probability bound, never an
unsatisfiable premise, and the conclusion has the required additive form.
-/

namespace LeanFormalization

variable (q : ℕ) [Fact (Nat.Prime q)] (t : ℕ)

/-- The secret exponent (a scalar in the exponent group). -/
abbrev SecretExponent (q : ℕ) := ZMod q

/-- The public key (a group element). Deliberately a DISTINCT type from the
    secret exponent, so the two sides of the discrete-log relation cannot be
    confused. In the exponent model `pk = g^a` is identified with `⟨a⟩`. -/
structure PublicKey (q : ℕ) where
  val : ZMod q
  deriving DecidableEq

/-- A finite random tape: `t` fair coin flips. -/
abbrev RandomTape (t : ℕ) := Fin t → Bool

/-- An adversary (a putative discrete-log solver) sees only the public key and
    its own finite random tape — no secret state, no oracle. -/
abbrev DLPAdversary (q t : ℕ) := PublicKey q → RandomTape t → Option (SecretExponent q)

/-- Map a secret exponent to the corresponding public key (a bijection). -/
def pkOfSecret (a : SecretExponent q) : PublicKey q := ⟨a⟩

/-- `PublicKey q` is countably the same size as `ZMod q`. -/
def publicKeyEquiv (q : ℕ) : PublicKey q ≃ ZMod q where
  toFun := fun pk => pk.val
  invFun := fun a => ⟨a⟩
  left_inv := by intro pk; cases pk; rfl
  right_inv := by intro a; rfl

local instance : Fintype (PublicKey q) :=
  Fintype.ofEquiv (ZMod q) (publicKeyEquiv q).symm

lemma publicKey_card : Fintype.card (PublicKey q) = Fintype.card (ZMod q) :=
  Fintype.card_congr (publicKeyEquiv q)

/-- A solver succeeds on `(pk, tape)` iff it outputs the exponent underlying
    that public key. -/
def DLPSolver.succeeds (A : DLPAdversary q t) (pk : PublicKey q) (tape : RandomTape t) : Prop :=
  ∃ a : SecretExponent q, A pk tape = some a ∧ pkOfSecret q a = pk

/-- Number of `(key, tape)` pairs on which the solver succeeds. -/
noncomputable def dlpSuccessCount (A : DLPAdversary q t) : ℕ := by
  classical
  exact (Finset.univ.filter
    (fun p : PublicKey q × RandomTape t => DLPSolver.succeeds q t A p.1 p.2)).card

/-- Average success probability over uniformly sampled keys and tapes. -/
noncomputable def dlpSuccessProb (A : DLPAdversary q t) : ℚ :=
  (dlpSuccessCount q t A : ℚ) /
    ((Fintype.card (PublicKey q) : ℚ) * (Fintype.card (RandomTape t) : ℚ))

/-- **The probability-bounded hardness assumption.** It is a bound `ε` on the
    solver's average success probability — not a universal-failure claim. -/
def DLPHardBound (ε : ℚ) (A : DLPAdversary q t) : Prop :=
  dlpSuccessProb q t A ≤ ε

/-- **Non-vacuity.** For every `ε ≥ 0` there is an adversary satisfying the
    bound: the identically-failing solver succeeds on no pair at all. Contrast
    `schnorrDLHard_unsat`, which makes the old assumption unsatisfiable. -/
theorem dlp_hardness_nonvacuous (ε : ℚ) (hε : 0 ≤ ε) :
    ∃ A : DLPAdversary q t, DLPHardBound q t ε A := by
  classical
  refine ⟨fun _ _ => none, ?_⟩
  unfold DLPHardBound dlpSuccessProb dlpSuccessCount
  have hz : (Finset.univ.filter
      (fun p : PublicKey q × RandomTape t =>
        DLPSolver.succeeds q t (fun _ _ => none) p.1 p.2)).card = 0 := by
    apply Finset.card_eq_zero.mpr
    apply Finset.eq_empty_iff_forall_notMem.mpr
    intro p hp
    simp [DLPSolver.succeeds] at hp
  rw [hz]
  simpa using hε

/-- Build a tape-ignoring discrete-log solver from a Schnorr forger: on a key
    admitting a fork (two accepting transcripts under one tape), the proved
    extractor recovers the exponent. -/
noncomputable def dlogSolverOfForger (f : SchnorrAdversary q) : DLPAdversary q t := by
  classical
  exact fun pk _tape => if h : Extracts q f pk.val then some (Classical.choose h) else none

/-- The derived solver succeeds on `(pk, tape)` exactly when `pk` admits a fork.
    The tape is irrelevant; the extractor is deterministic in the key. -/
lemma dlogSolver_succeeds_iff (f : SchnorrAdversary q) (pk : PublicKey q) (tape : RandomTape t) :
    DLPSolver.succeeds q t (dlogSolverOfForger q t f) pk tape ↔ Extracts q f pk.val := by
  classical
  constructor
  · intro h
    obtain ⟨a, ha, _⟩ := h
    unfold dlogSolverOfForger at ha
    by_cases hE : Extracts q f pk.val
    · exact hE
    · rw [dif_neg hE] at ha
      cases ha
  · intro hE
    refine ⟨Classical.choose hE, ?_, ?_⟩
    · unfold dlogSolverOfForger
      rw [dif_pos hE]
    · cases pk with
      | mk v =>
          simp [pkOfSecret, ← (Classical.choose_spec hE).1]

/-- Number of public keys admitting a fork (the keys on which the derived
    solver succeeds, once for every tape). -/
noncomputable def badKeyCount (f : SchnorrAdversary q) : ℕ := by
  classical
  exact (Finset.univ.filter (fun pk : PublicKey q => Extracts q f pk.val)).card

/-- The derived solver's success probability is `badKeyCount / |PublicKey|`. -/
lemma dlpProb_forger_eq (f : SchnorrAdversary q) :
    dlpSuccessProb q t (dlogSolverOfForger q t f) =
      (badKeyCount q f : ℚ) / (Fintype.card (PublicKey q) : ℚ) := by
  classical
  unfold dlpSuccessProb dlpSuccessCount
  have hset : (Finset.univ.filter
      (fun p : PublicKey q × RandomTape t =>
        DLPSolver.succeeds q t (dlogSolverOfForger q t f) p.1 p.2)) =
      (Finset.univ.filter (fun pk : PublicKey q => Extracts q f pk.val)).product Finset.univ := by
    ext p
    constructor
    · intro hp
      exact Finset.mem_product.mpr ⟨
        Finset.mem_filter.mpr ⟨Finset.mem_univ _,
          (dlogSolver_succeeds_iff q t f p.1 p.2).mp
            (Finset.mem_filter.mp hp).2⟩,
        Finset.mem_univ _⟩
    · intro hp
      exact Finset.mem_filter.mpr ⟨Finset.mem_univ _,
        (dlogSolver_succeeds_iff q t f p.1 p.2).mpr
          (Finset.mem_filter.mp (Finset.mem_product.mp hp).1).2⟩
  rw [hset]
  unfold badKeyCount
  simp
  have hT : (Fintype.card (RandomTape t) : ℚ) ≠ 0 := by
    let tape0 : RandomTape t := fun _ => false
    have hTpos : (0 : ℚ) < (Fintype.card (RandomTape t) : ℚ) := by
      exact_mod_cast (Fintype.card_pos_iff.mpr ⟨tape0⟩ :
        0 < Fintype.card (RandomTape t))
    exact ne_of_gt hTpos
  have hPne : (Fintype.card (PublicKey q) : ℚ) ≠ 0 := by
    exact_mod_cast (ne_of_gt (by
      rw [publicKey_card q, ZMod.card]
      exact (Fact.out : Nat.Prime q).pos : 0 < Fintype.card (PublicKey q)))
  field_simp [hT, hPne]

/-- The forger's average success probability over sampled key, tape and
    challenge: `SuccSet` counts the successful `(tape, challenge)` pairs. -/
noncomputable def forgerSuccessProb (f : SchnorrAdversary q) : ℚ :=
  (∑ pk : PublicKey q, ((SuccSet q f pk.val).card : ℚ)) /
    ((Fintype.card (PublicKey q) : ℚ) * (Fintype.card (ZMod q) : ℚ) ^ 2)

/-- **The reduction.** If the solver derived from a forger meets the hardness
    bound `ε`, then the forger's success probability is at most the forking
    bound `1/N` (with `N = |ZMod q|`, the challenge-space size) plus `ε`.

    For a key without a fork the proved combinatorial lemma bounds the success
    set by `N`; keys with a fork are bounded by the hardness budget. Averaging
    the two cases gives `1/N + ε`. -/
theorem forger_success_le_forking_plus_hardness (f : SchnorrAdversary q)
    (ε : ℚ) (hHard : DLPHardBound q t ε (dlogSolverOfForger q t f)) :
    forgerSuccessProb q f ≤ 1 / (Fintype.card (ZMod q) : ℚ) + ε := by
  classical
  set Q : ℕ := Fintype.card (ZMod q) with hQ
  set P : ℕ := Fintype.card (PublicKey q) with hP
  have hPQ : P = Q := by rw [hP, hQ]; exact publicKey_card q
  have hQpos : (0 : ℚ) < (Q : ℚ) := by
    rw [hQ]
    exact_mod_cast (by rw [ZMod.card]; exact (Fact.out : Nat.Prime q).pos :
      0 < Fintype.card (ZMod q))
  have hPpos : (0 : ℚ) < (P : ℚ) := by rw [hPQ]; exact hQpos
  let sN : ℕ := badKeyCount q f
  let sQ : ℚ := (sN : ℚ)

  have hg_out : ∀ pk : PublicKey q, ¬ Extracts q f pk.val → (SuccSet q f pk.val).card ≤ Q := by
    intro pk hnot
    by_contra hgt
    have hcard : Q < (SuccSet q f pk.val).card := by omega
    have hcard' : Fintype.card (ZMod q) < (SuccSet q f pk.val).card := by
      simpa [hQ] using hcard
    exact hnot (fork_recovers_key q f pk.val hcard')
  have hg_le : ∀ pk : PublicKey q, (SuccSet q f pk.val).card ≤ Q ^ 2 := by
    intro pk
    dsimp [SuccSet]
    have hc := Finset.card_filter_le
      (s := (Finset.univ : Finset (ZMod q × ZMod q)))
      (p := fun rc => SchnorrAdversary.succeeds q f pk.val rc.1 rc.2)
    simpa [Finset.card_univ, Fintype.card_prod, pow_two, hQ] using hc

  have hsum : (∑ pk : PublicKey q, ((SuccSet q f pk.val).card : ℚ)) ≤
      (∑ pk : PublicKey q, ((Q : ℚ) + (Q : ℚ)^2 * (if Extracts q f pk.val then (1 : ℚ) else 0))) := by
    apply Finset.sum_le_sum
    intro pk hmem
    by_cases hE : Extracts q f pk.val
    · rw [if_pos hE]
      have hb : ((SuccSet q f pk.val).card : ℚ) ≤ (Q : ℚ)^2 := by exact_mod_cast hg_le pk
      nlinarith [hQpos]
    · rw [if_neg hE]
      have hb : ((SuccSet q f pk.val).card : ℚ) ≤ (Q : ℚ) := by exact_mod_cast hg_out pk hE
      linarith
  have hsum_ite : (∑ pk : PublicKey q, (if Extracts q f pk.val then (1 : ℚ) else 0)) =
      (badKeyCount q f : ℚ) := by
    unfold badKeyCount
    have hnat : (∑ pk : PublicKey q, (if Extracts q f pk.val then 1 else 0 : ℕ)) =
        (Finset.univ.filter (fun pk : PublicKey q => Extracts q f pk.val)).card := by
      exact Finset.sum_boole (fun pk : PublicKey q => Extracts q f pk.val) Finset.univ
    exact_mod_cast hnat
  have hsum_eval : (∑ pk : PublicKey q,
      ((Q : ℚ) + (Q : ℚ)^2 * (if Extracts q f pk.val then (1 : ℚ) else 0))) =
      (P : ℚ) * (Q : ℚ) + (Q : ℚ)^2 * sQ := by
    rw [Finset.sum_add_distrib, ← Finset.mul_sum]
    simp only [Finset.sum_const, Finset.card_univ, nsmul_eq_mul]
    rw [hsum_ite]
  have hnum_le : (∑ pk : PublicKey q, ((SuccSet q f pk.val).card : ℚ)) ≤
      (P : ℚ) * (Q : ℚ) + (Q : ℚ)^2 * sQ := by
    rw [← hsum_eval]
    exact hsum

  have hsQ_le_eps : sQ / (P : ℚ) ≤ ε := by
    unfold DLPHardBound at hHard
    have hd := dlpProb_forger_eq q t f
    rw [hd, ← hP] at hHard
    dsimp [sQ, sN]
    exact hHard

  have hden_nonneg : 0 ≤ (P : ℚ) * (Q : ℚ)^2 := by positivity
  calc
    forgerSuccessProb q f
        = (∑ pk : PublicKey q, ((SuccSet q f pk.val).card : ℚ)) /
            ((P : ℚ) * (Q : ℚ)^2) := by
              unfold forgerSuccessProb
              rw [← hP, ← hQ]
    _ ≤ ((P : ℚ) * (Q : ℚ) + (Q : ℚ)^2 * sQ) / ((P : ℚ) * (Q : ℚ)^2) :=
          div_le_div_of_nonneg_right hnum_le hden_nonneg
    _ = 1 / (Q : ℚ) + sQ / (P : ℚ) := by
          field_simp [ne_of_gt hQpos, ne_of_gt hPpos]
    _ ≤ 1 / (Q : ℚ) + ε := by linarith
    _ = 1 / (Fintype.card (ZMod q) : ℚ) + ε := by rw [hQ]

/-- The number of tapes on which `A` recovers the exponent of `pk`. -/
noncomputable def dlpSuccessCountAt (A : DLPAdversary q t) (pk : PublicKey q) : ℕ := by
  classical
  exact (Finset.univ.filter
    (fun tape : RandomTape t => DLPSolver.succeeds q t A pk tape)).card

/-- Per-key success probability over the finite random tape. -/
noncomputable def dlpSuccessProbAt (A : DLPAdversary q t) (pk : PublicKey q) : ℚ :=
  (dlpSuccessCountAt q t A pk : ℚ) / (Fintype.card (RandomTape t) : ℚ)

/-- Per-key hardness assumption: a rational bound on solver success for this
    public key. This is the instance of the merged model the legacy theorem
    actually needs. -/
def DLPHardBoundAt (ε : ℚ) (A : DLPAdversary q t) (pk : PublicKey q) : Prop :=
  dlpSuccessProbAt q t A pk ≤ ε

/-- The tape-ignoring derived solver succeeds on every tape exactly when the
    key admits a fork. -/
lemma dlpSuccessProbAt_forger_eq_one_of_extracts (f : SchnorrAdversary q)
    (pk : PublicKey q) (hE : Extracts q f pk.val) :
    dlpSuccessProbAt q t (dlogSolverOfForger q t f) pk = 1 := by
  classical
  unfold dlpSuccessProbAt dlpSuccessCountAt
  have hfilter : (Finset.univ.filter (fun tape : RandomTape t =>
      DLPSolver.succeeds q t (dlogSolverOfForger q t f) pk tape)) =
      (Finset.univ : Finset (RandomTape t)) := by
    refine Finset.filter_eq_self.mpr ?_
    intro tape _
    exact (dlogSolver_succeeds_iff q t f pk tape).2 hE
  rw [hfilter]
  simp

/-- **Migrated security reduction.** If the tape-ignoring discrete-log solver
    derived from `f` meets the per-key hardness bound `ε < 1` at `⟨pk⟩`, then
    `f` succeeds on at most `|ZMod q|` of the `q^2` (randomness, challenge)
    pairs. A larger success set forces a fork, making the derived solver
    succeed with probability 1 at that key, contradicting `ε < 1`. -/
theorem success_card_le_of_dl_hard (t : ℕ) (ε : ℚ)
    (f : SchnorrAdversary q) (pk : ZMod q)
    (hHard : DLPHardBoundAt q t ε (dlogSolverOfForger q t f) ⟨pk⟩) (hε : ε < 1) :
    (SuccSet q f pk).card ≤ Fintype.card (ZMod q) := by
  classical
  by_contra hgt
  have hlt : Fintype.card (ZMod q) < (SuccSet q f pk).card := by omega
  have hEX : Extracts q f pk := fork_recovers_key q f pk hlt
  have hprob : dlpSuccessProbAt q t (dlogSolverOfForger q t f) (⟨pk⟩ : PublicKey q) = 1 :=
    dlpSuccessProbAt_forger_eq_one_of_extracts q t f ⟨pk⟩ hEX
  unfold DLPHardBoundAt at hHard
  rw [hprob] at hHard
  linarith

#print axioms dlp_hardness_nonvacuous
#print axioms forger_success_le_forking_plus_hardness

end LeanFormalization
