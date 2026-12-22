namespace Specification

abbrev FloatArray := List Float

structure Node where
  id : Nat
  gradient : FloatArray
  isByzantine : Bool

structure Swarm where
  nodes : List Node
  krumNeighbors : Nat
  dimension : Nat

structure Message where
  sender : Nat
  payload : List UInt8
  size : Nat

structure RDPState where
  alpha : Float
  totalEpsilon : Float
  targetDelta : Float


def honestNodes (nodes : List Node) : List Node :=
  nodes.filter (fun n => not n.isByzantine)


def addVector (a b : FloatArray) : FloatArray :=
  List.zipWith (fun x y => x + y) a b


def scaleVector (c : Float) (v : FloatArray) : FloatArray :=
  v.map (fun x => c * x)


def sqDist (a b : FloatArray) : Float :=
  (List.zipWith (fun x y =>
    let d := x - y
    d * d) a b).foldl (fun acc x => acc + x) 0.0


def getAt? {a : Type} : List a -> Nat -> Option a
  | [], _ => none
  | x :: _, 0 => some x
  | _ :: xs, n + 1 => getAt? xs n


def insertSorted (x : Float) : List Float -> List Float
  | [] => [x]
  | y :: ys =>
      if x <= y then
        x :: y :: ys
      else
        y :: insertSorted x ys


def sortAsc : List Float -> List Float
  | [] => []
  | x :: xs => insertSorted x (sortAsc xs)


def honestGradient (nodes : List Node) : Option FloatArray :=
  match honestNodes nodes with
  | [] => none
  | first :: rest =>
      let sum := rest.foldl (fun acc n => addVector acc n.gradient) first.gradient
      let count := Float.ofNat (rest.length + 1)
      some (scaleVector (1.0 / count) sum)


def neighborScore (gradients : List FloatArray) (idx k : Nat) : Float :=
  match getAt? gradients idx with
  | none => 0.0
  | some g =>
      let dists := (List.range gradients.length).foldl
        (fun acc j =>
          if j = idx then acc
          else match getAt? gradients j with
               | none => acc
               | some h => sqDist g h :: acc)
        []
      let smallest := (sortAsc dists).take k
      smallest.foldl (fun acc x => acc + x) 0.0


def argminAux (rest : List Float) (bestIdx idx : Nat) (best : Float) : Nat :=
  match rest with
  | [] => bestIdx
  | x :: xs =>
      if x < best then
        argminAux xs idx (idx + 1) x
      else
        argminAux xs bestIdx (idx + 1) best


def argmin? (xs : List Float) : Option Nat :=
  match xs with
  | [] => none
  | x :: rest => some (argminAux rest 0 1 x)


def multiKrumSelectImpl (nodes : List Node) (k : Nat) : Option FloatArray :=
  let gradients := nodes.map Node.gradient
  if gradients.isEmpty then
    none
  else
    let neighbors := Nat.min k (gradients.length - 1)
    let scores := (List.range gradients.length).map (fun i => neighborScore gradients i neighbors)
    match argmin? scores with
    | none => none
    | some idx => getAt? gradients idx


/-- Row 12 gap 1 closure: a precondition-safe sibling of `multiKrumSelectImpl`
whose accepted-input set matches Go's `MultiKrumSelect` safety envelope
exactly (`n > 2f + 2`), rather than accepting any raw `k` the way
`multiKrumSelectImpl` does. See `Refinement/MultiKrum.lean` for the
correspondence theorems. `multiKrumSelectImpl` itself is intentionally left
unchanged -- this is an additive wrapper, not a signature change, so the
existing four pinned Go correspondence vectors
(`internal/multikrum_lean_correspondence_test.go`) keep working unmodified. -/
def multiKrumSelectSafe (nodes : List Node) (f : Nat) : Option FloatArray :=
  let n := nodes.length
  if n > 2 * f + 2 then multiKrumSelectImpl nodes (n - f - 2) else none


/-- Row 12 gap 2 closure: general-`m` Multi-Krum selection (`m` lowest-scoring
candidate indices, ranked ascending with lower-index-wins tie-breaking, the
same convention `argmin?`/Go's `MultiKrumSelect` already use for `m = 1`).
Promoted from `TraceValidator/HierarchicalBFT.lean`'s validator-scoped
`selectManyLowestScoring` (built independently there for the HBFT trace
effort, before this row's gap was closed) -- reuses `neighborScore`
unmodified, generalizing only the "pick the winner(s)" step. Returns indices
(matching Go's `selected []int`) rather than `multiKrumSelectImpl`'s single
`FloatArray`, since there can be more than one winner. See
`Refinement/MultiKrum.lean`'s `multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl`
for the proven `m = 1` correspondence with `multiKrumSelectImpl`. -/
def insertSortedByScore (x : Nat × Float) : List (Nat × Float) → List (Nat × Float)
  | [] => [x]
  | y :: ys => if x.2 <= y.2 then x :: y :: ys else y :: insertSortedByScore x ys

def sortAscByScore : List (Nat × Float) → List (Nat × Float)
  | [] => []
  | x :: xs => insertSortedByScore x (sortAscByScore xs)

def multiKrumSelectManyImpl (nodes : List Node) (m k : Nat) : List Nat :=
  let gradients := nodes.map Node.gradient
  let neighbors := Nat.min k (gradients.length - 1)
  let scored := (List.range gradients.length).map (fun i => (i, neighborScore gradients i neighbors))
  (sortAscByScore scored).take m |>.map Prod.fst


/-- Go's `MultiKrumSelect` `m`-selection policy (`internal/multikrum.go`): a
caller-supplied `m = 0` means the default neighbor count `n - f - 2`; otherwise
the caller's `m` is capped at `n - f`, so a caller cannot select every candidate
and thereby retain all `f` Byzantine updates. `n` is the candidate count. -/
def multiKrumClampM (n f m : Nat) : Nat :=
  if m = 0 then n - f - 2 else Nat.min m (n - f)


/-- Capped general-`m` Multi-Krum selection: the variant of
`multiKrumSelectManyImpl` that models Go's `m`-selection policy, i.e. the
`n - f` cap on how many candidates may be selected (the guard finding F9
added), and derives the neighbor count `k = n - f - 2` from the Byzantine
bound `f` exactly as Go does. `multiKrumSelectManyImpl` itself is unchanged
(a raw `.take m` with no cap); this is an additive sibling, so the existing
Refinement theorems and pinned Go correspondence vectors keep working
unmodified. See `Refinement/MultiKrum.lean`'s
`multiKrumSelectManyCappedImpl_eq_min` / `multiKrumSelectManyCappedImpl_default_eq`. -/
def multiKrumSelectManyCappedImpl (nodes : List Node) (m f : Nat) : List Nat :=
  multiKrumSelectManyImpl nodes (multiKrumClampM nodes.length f m) (nodes.length - f - 2)


def totalBytes (messages : List Message) : Nat :=
  messages.foldl (fun acc m => acc + m.size) 0


def rdpCompose (steps : List Float) : Float :=
  steps.foldl (fun acc x => acc + x) 0.0

end Specification

-- deliberate syntax error for the #699 negative-blocking demo (throwaway PR)
this is not valid lean
