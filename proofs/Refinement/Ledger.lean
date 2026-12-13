import Mathlib

/-!
# Ledger Refinement: Lean Spec ↔ Go Implementation

This module documents and partially formalizes the correspondence between
`transferSpec`/`applyTransferEntry` (the Lean spec: an integer-balance
ledger with `List (Nat × Int)` account storage) and Go's
`Ledger.TransferWithControls` (`internal/token/ledger.go`).

## Mass conservation for valid transfers: real, machine-checked, and non-trivial

Unlike Go's `map[string]int64` (which *structurally* guarantees each
account key appears at most once), Lean's `List (Nat × Int)` representation
does not — nothing prevents the same account id from appearing twice, or an
account referenced by a transfer from being absent altogether.
`transferSum_conserves` proves total-balance conservation is real but
*conditional* on exactly the invariants Go's map type gets for free: the
account-id list has no duplicates (`Nodup`) and both `sender` and
`receiver` already appear in it. Proved via composing two single-key sum
lemmas (`sum_updateKey`), not asserted.

## Input-acceptance guards: present and machine-checked

`transferSpec` carries both guards Go's `TransferWithControls` has, and the
section that previously recorded them as *open* gaps is superseded:

1. **Absent accounts are created, not dropped.** `transferSpec` calls
   `ensureAccount` for `sender` and `receiver` before mapping
   `applyTransferEntry`, so a transfer naming an account id absent from
   `s.balances` creates it at zero and applies the debit/credit -- the total is
   conserved rather than the value silently vanishing. Witnesses:
   `transferSpec_absent_receiver_creates_account` and
   `transferSpec_absent_receiver_conserves`.
2. **Insufficient balance is rejected.** `transferSpec` returns the state
   unchanged when `balanceOf sender s.balances < amount`, matching Go's
   `insufficient balance in %q` rejection. Witnesses:
   `transferSpec_insufficient_balance_guard` and the general
   `transferSpec_insufficient_balance_noop`.

An earlier revision recorded the opposite: two gaps "pinned as concrete
machine-checked (`decide`) counterexamples rather than closed", named
`transferSpec_absent_account_drops_value` and
`transferSpec_permits_insufficient_balance`. **Both names are removed.** After the
guards landed neither statement is true, so neither is provable; citing them told
a reader that machine-checked counterexamples existed when no such declarations
did. The `decide` witnesses below are the honest replacement: they pin the
*current* acceptance behaviour instead of a superseded defect.

## Go correspondence: exact match for the valid-transfer case

`internal/token/ledger_lean_correspondence_test.go` performs a real
`Ledger.Mint`/`TransferWithControls` sequence and checks `BalanceUnits`
against the same scenario computed via `transferSpec` here — exact integer
match, since both sides use exact integer arithmetic (Lean `Int`, Go
`int64` account units) once amounts are chosen to convert to whole units
with no floating-point rounding. It also directly exercises the
insufficient-balance rejection to confirm gap 2 above is real Go behavior,
not just documentation.
-/

namespace Refinement

structure LedgerState where
  balances : List (Nat × Int)


def totalBalance (entries : List (Nat × Int)) : Int :=
  entries.foldl (fun acc item => acc + item.snd) 0


def applyTransferEntry (sender receiver : Nat) (amount : Int) (entry : Nat × Int) : Nat × Int :=
  if entry.fst = sender then
    (entry.fst, entry.snd - amount)
  else if entry.fst = receiver then
    (entry.fst, entry.snd + amount)
  else
    entry


def balanceOf (acct : Nat) (entries : List (Nat × Int)) : Int :=
  match entries.find? (fun e => e.fst = acct) with
  | some e => e.snd
  | none => 0

def ensureAccount (acct : Nat) (entries : List (Nat × Int)) : List (Nat × Int) :=
  if acct ∈ entries.map Prod.fst then entries else entries ++ [(acct, 0)]

def transferSpec (sender receiver : Nat) (amount : Int) (s : LedgerState) : LedgerState :=
  if sender = receiver ∨ amount < 0 then
    s
  else if balanceOf sender s.balances < amount then
    s
  else
    let balances := ensureAccount sender (ensureAccount receiver s.balances)
    { balances := balances.map (applyTransferEntry sender receiver amount) }


def transferImpl (sender receiver : Nat) (amount : Int) (s : LedgerState) : LedgerState :=
  transferSpec sender receiver amount s


theorem transfer_impl_refines_spec (sender receiver : Nat) (amount : Int) (s : LedgerState) :
    transferImpl sender receiver amount s = transferSpec sender receiver amount s := by
  rfl

/-- Update the value at exactly the entries matching key `k` by adding `d`. -/
def updateKey (k : Nat) (d : Int) (entry : Nat × Int) : Nat × Int :=
  if entry.fst = k then (entry.fst, entry.snd + d) else entry

/-- Given `k` appears exactly once (nodup + membership), updating by `d`
    changes the total sum by exactly `d`. -/
theorem sum_updateKey (k : Nat) (d : Int) (entries : List (Nat × Int))
    (h_nodup : (entries.map Prod.fst).Nodup)
    (h_mem : k ∈ entries.map Prod.fst) :
    ((entries.map (updateKey k d)).map Prod.snd).sum = (entries.map Prod.snd).sum + d := by
  induction entries with
  | nil => simp at h_mem
  | cons e es ih =>
      rw [List.map_cons] at h_mem
      rw [List.mem_cons] at h_mem
      rw [List.map_cons] at h_nodup
      rw [List.nodup_cons] at h_nodup
      obtain ⟨h_notin, h_nodup2⟩ := h_nodup
      simp only [List.map_cons, List.sum_cons]
      by_cases hfe : e.fst = k
      · have hval : (updateKey k d e).snd = e.snd + d := by simp [updateKey, hfe]
        rw [hval]
        have h_not_mem_tail : k ∉ es.map Prod.fst := hfe ▸ h_notin
        have h_es_no_update : es.map (updateKey k d) = es := by
          have := List.map_congr_left (g := id)
            (l := es) (f := updateKey k d) (fun x hx => by
              have hxk : x.fst ≠ k := fun h => h_not_mem_tail (h ▸ List.mem_map_of_mem (f := Prod.fst) hx)
              simp [updateKey, hxk])
          simpa using this
        rw [h_es_no_update]
        ring
      · have hval : (updateKey k d e).snd = e.snd := by simp [updateKey, hfe]
        rw [hval]
        have h_mem' : k ∈ es.map Prod.fst := h_mem.resolve_left (Ne.symm hfe)
        rw [ih h_nodup2 h_mem']
        ring

theorem updateKey_preserves_fst (k : Nat) (d : Int) (entries : List (Nat × Int)) :
    (entries.map (updateKey k d)).map Prod.fst = entries.map Prod.fst := by
  induction entries with
  | nil => simp
  | cons e es ih =>
      simp only [List.map_cons, ih]
      congr 1
      unfold updateKey
      split_ifs with h <;> simp [h]

/-- `applyTransferEntry` is exactly "debit sender, then credit receiver" as
    two independent single-key updates, when sender ≠ receiver. -/
theorem applyTransferEntry_eq_compose (sender receiver : Nat) (amount : Int) (h_ne : sender ≠ receiver)
    (entry : Nat × Int) :
    applyTransferEntry sender receiver amount entry
      = updateKey receiver amount (updateKey sender (-amount) entry) := by
  unfold applyTransferEntry updateKey
  split_ifs with h1 h2 h3 <;> first | rfl | (exfalso; apply h_ne; omega)

/-- Total balance is conserved by `applyTransferEntry`, given the two
    structural invariants Go's `map[string]int64` gets for free and Lean's
    `List (Nat × Int)` does not: no duplicate account ids, and both
    accounts already present. -/
theorem transferSum_conserves
    (sender receiver : Nat) (amount : Int) (h_ne : sender ≠ receiver)
    (entries : List (Nat × Int))
    (h_nodup : (entries.map Prod.fst).Nodup)
    (h_sender : sender ∈ entries.map Prod.fst)
    (h_receiver : receiver ∈ entries.map Prod.fst) :
    ((entries.map (applyTransferEntry sender receiver amount)).map Prod.snd).sum
      = (entries.map Prod.snd).sum := by
  have hcompose : entries.map (applyTransferEntry sender receiver amount)
      = (entries.map (updateKey sender (-amount))).map (updateKey receiver amount) := by
    rw [List.map_map]
    apply List.map_congr_left
    intro x _
    exact applyTransferEntry_eq_compose sender receiver amount h_ne x
  rw [hcompose]
  have h_mid_nodup : ((entries.map (updateKey sender (-amount))).map Prod.fst).Nodup := by
    rw [updateKey_preserves_fst]; exact h_nodup
  have h_mid_receiver : receiver ∈ (entries.map (updateKey sender (-amount))).map Prod.fst := by
    rw [updateKey_preserves_fst]; exact h_receiver
  rw [sum_updateKey receiver amount _ h_mid_nodup h_mid_receiver]
  rw [sum_updateKey sender (-amount) entries h_nodup h_sender]
  ring

/-- `totalBalance` is `List.sum` of the values, restated for readability. -/
theorem totalBalance_eq_sum (entries : List (Nat × Int)) :
    totalBalance entries = (entries.map Prod.snd).sum := by
  unfold totalBalance
  suffices h : ∀ acc, entries.foldl (fun acc item => acc + item.snd) acc = acc + (entries.map Prod.snd).sum by
    rw [h]; ring
  intro acc
  induction entries generalizing acc with
  | nil => simp
  | cons x xs ih =>
      simp only [List.foldl_cons, List.map_cons, List.sum_cons]
      rw [ih]
      ring

/-- Transfer conservation restated in terms of `totalBalance`/`transferSpec`. -/
theorem transfer_impl_conserves_total
    (sender receiver : Nat) (amount : Int) (h_ne : sender ≠ receiver)
    (s : LedgerState)
    (h_nodup : (s.balances.map Prod.fst).Nodup)
    (h_sender : sender ∈ s.balances.map Prod.fst)
    (h_receiver : receiver ∈ s.balances.map Prod.fst) :
    totalBalance (transferImpl sender receiver amount s).balances = totalBalance s.balances := by
  unfold transferImpl transferSpec
  split_ifs with h h2
  · rfl
  · rfl
  · have hrecv : ensureAccount receiver s.balances = s.balances := if_pos h_receiver
    have hsend : ensureAccount sender (ensureAccount receiver s.balances) = s.balances := by
      rw [hrecv]; exact if_pos h_sender
    rw [hsend]
    simp only [totalBalance_eq_sum]
    exact transferSum_conserves sender receiver amount h_ne s.balances h_nodup h_sender h_receiver

/-- The absent-account path is closed: transferring to an account id that is not
    present in `s.balances` creates it (via `ensureAccount`) and credits it,
    rather than silently dropping the value. Replaces the removed
    `transferSpec_absent_account_drops_value`, whose statement is no longer true. -/
theorem transferSpec_absent_receiver_creates_account :
    balanceOf 1 (transferSpec 0 1 10 ⟨[(0, 100)]⟩).balances = 10 := by decide

/-- ... and the total is conserved across that account creation. -/
theorem transferSpec_absent_receiver_conserves :
    totalBalance (transferSpec 0 1 10 ⟨[(0, 100)]⟩).balances = 100 := by decide

/-- The insufficient-balance path is closed: a sender holding `10` asked to
    transfer `50` leaves the state unchanged, matching Go's rejection. Replaces
    the removed `transferSpec_permits_insufficient_balance`. -/
theorem transferSpec_insufficient_balance_guard :
    balanceOf 0 (transferSpec 0 1 50 ⟨[(0, 10), (1, 0)]⟩).balances = 10 := by decide

/-- General form of the insufficient-balance guard: the transfer is a no-op. -/
theorem transferSpec_insufficient_balance_noop (sender receiver : Nat) (amount : Int)
    (s : LedgerState) (hne : sender ≠ receiver) (hnn : ¬ amount < 0)
    (h : balanceOf sender s.balances < amount) :
    transferSpec sender receiver amount s = s := by
  unfold transferSpec
  rw [if_neg (by
        rintro (h | h)
        · exact hne h
        · exact hnn h), if_pos h]

end Refinement
