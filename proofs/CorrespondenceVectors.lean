import Specification.System
import Specification.Privacy

/-!
# Go ↔ Lean correspondence vectors (generated)

Run with `cd proofs && lake env lean --run CorrespondenceVectors.lean` to print
one `key<TAB>value` line per vector. `scripts/ci/check_correspondence_vectors.py`
captures that output, converts it to `proofs/correspondence_vectors.json`, and
its `--check` mode re-runs this generator and diffs the result, so a Lean spec
change that moves any pinned value fails CI instead of silently drifting from the
Go tests that consume the JSON (currently
`internal/multikrum_lean_correspondence_test.go` and
`test/rdp_accountant_lean_correspondence_test.go`).

Values are emitted as exact rational strings (`13/25`) and as space-separated Nat
index lists (`0 3`) -- never as `Float` literals, whose printing is lossy.

Every `multiKrum.*` vector uses the same `k = n - f - 2` neighbor-count mapping
Go's `MultiKrumSelect` derives from `f`, and the same inputs the Go
correspondence test pins, so the two sides are compared on identical data. Cases
with `m > n - f` use `multiKrumSelectManyCappedImpl` (the Lean model of Go's cap,
finding F9); the rest use `multiKrumSelectManyImpl`.
-/

open Specification

namespace CorrespondenceVectors

/-- Exact rational rendering (`num/den`, or `num` when the denominator is 1),
never a lossy `Float` literal. -/
def ratStr (q : Rat) : String :=
  if q.den == 1 then toString q.num else s!"{q.num}/{q.den}"

/-- Build the spec's `Node` list from raw Float gradients (ids 0..n-1, none
marked Byzantine -- `multiKrumSelectManyImpl` ranks `Node.gradient` only, so the
flag is irrelevant to selection). -/
def nodesOf (grads : List (List Float)) : List Node :=
  grads.mapIdx (fun i g => { id := i, gradient := g, isByzantine := false })

/-- Uncapped general-`m` selection (the raw `.take m` spec), with the neighbor
count derived from `f` exactly as Go does (`k = n - f - 2`). Used for cases with
`m <= n - f`, where the cap does not bind and this equals Go. -/
def selectUncapped (grads : List (List Float)) (f m : Nat) : List Nat :=
  multiKrumSelectManyImpl (nodesOf grads) m (grads.length - f - 2)

/-- Capped general-`m` selection: the Lean model of Go's `n - f` cap (finding
F9), used for the `m > n - f` cases so the emitted value is what Go's
`MultiKrumSelect` actually returns. -/
def selectCapped (grads : List (List Float)) (f m : Nat) : List Nat :=
  multiKrumSelectManyCappedImpl (nodesOf grads) m f

/-- Space-separated Nat index list, e.g. `[0, 3]` -> `"0 3"`. -/
def selStr (xs : List Nat) : String := String.intercalate " " (xs.map toString)

def emit (k v : String) : IO Unit := IO.println s!"{k}\t{v}"

/-- The four-step RDP ledger used by the Go correspondence test, flat. -/
def rdpFlat : List Rat := [1 / 10, 3 / 20, 7 / 100, 1 / 5]

end CorrespondenceVectors

open CorrespondenceVectors

def main : IO Unit := do
  -- RDP accountant / Gaussian step (exact rationals).
  emit "composeRDP.flat" (ratStr (composeRDP rdpFlat))
  emit "composeRDP.shard_a" (ratStr (composeRDP [1 / 10, 3 / 20]))
  emit "composeRDP.shard_b" (ratStr (composeRDP [7 / 100, 1 / 5]))
  emit "composeRDP.shard_split_total"
    (ratStr (composeRDP [1 / 10, 3 / 20] + composeRDP [7 / 100, 1 / 5]))
  emit "composeRDP.empty" (ratStr (composeRDP ([] : List Rat)))
  emit "gaussianStepRDP.alpha10_sigma2" (ratStr (gaussianStepRDP 10 2))
  -- Multi-Krum selections (k = n - f - 2). Same inputs as the Go correspondence
  -- test; m = 1 cases first (the original four pinned vectors), then m > 1.
  emit "multiKrum.n5_f1_m1_honest_cluster"
    (selStr (selectUncapped [[0.1, 0.1], [0.1, 0.1], [0.12, 0.09], [100.0, -100.0], [-99.0, 98.0]] 1 1))
  emit "multiKrum.n7_f2_m1_honest_cluster"
    (selStr (selectUncapped
      [[1.0, 1.0, 1.0], [1.1, 0.9, 1.0], [0.9, 1.1, 1.0], [1.0, 1.0, 1.1],
       [100.0, -100.0, 0.0], [-90.0, 90.0, 90.0], [0.0, 0.0, -200.0]] 2 1))
  emit "multiKrum.n4_f0_m1_all_honest"
    (selStr (selectUncapped [[2.0, 3.0], [2.1, 2.9], [1.9, 3.1], [2.0, 3.05]] 0 1))
  emit "multiKrum.n3_f0_m1_tie_break"
    (selStr (selectUncapped [[0.0], [1.0], [2.0]] 0 1))
  emit "multiKrum.n7_f1_m2_honest_cluster"
    (selStr (selectUncapped
      [[1.0, 1.0], [1.05, 0.95], [0.95, 1.05], [1.02, 0.98], [0.98, 1.02],
       [50.0, -50.0], [-50.0, 50.0]] 1 2))
  emit "multiKrum.n6_f1_m3_honest_cluster"
    (selStr (selectUncapped
      [[2.0, 2.0, 2.0], [2.1, 1.9, 2.0], [1.9, 2.1, 2.0], [2.0, 2.0, 2.1],
       [100.0, -100.0, 0.0], [-100.0, 100.0, 0.0]] 1 3))
  -- Capped cases (m > n - f), modeled by multiKrumSelectManyCappedImpl:
  emit "multiKrum.cap_n5_f1_m5"
    (selStr (selectCapped [[0.0], [0.0], [0.0], [0.0], [100.0]] 1 5))
  emit "multiKrum.cap_n7_f1_m9"
    (selStr (selectCapped [[0.0], [1.0], [2.0], [3.0], [4.0], [5.0], [6.0]] 1 9))
  emit "multiKrum.cap_tie_n6_f1_m6"
    (selStr (selectCapped [[3.0], [3.0], [3.0], [3.0], [3.0], [3.0]] 1 6))
