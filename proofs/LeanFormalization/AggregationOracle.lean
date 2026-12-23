/-! # Aggregation: executable Lean oracle for the pure aggregation core

This file is the Lean side of the Go ↔ Lean differential slice for the
aggregation half of issue #700. It models **only** the pure aggregation core
of the federation RPC path:

* `internal.SimpleAggregateMean` — the elementwise mean computed by
  `RPCHandler.simpleAggregate` (each addend is pre-divided by `n`, accumulated
  per component in input order);
* `internal.MultiKrumAggregate` — the Multi-Krum selection/mean in
  `internal/multikrum.go`, reached by `RPCHandler.multiKrumAggregateF` with an
  explicit `f` and `m`;
* the Byzantine-tolerance derivation in `RPCHandler.aggregateCommittee`
  (`int(frac * n)`, then decrement while `n <= 2*f+2`), exposed as
  `internal.DeriveByzantineF`.

Everything the RPC loop does — buffering, authentication, quorum checks,
committee election, ID/timestamp/norm stamping, rejection bookkeeping — is
**out of scope**: this is an aggregation-core oracle, not a refinement of the
RPC path. The `#707` trimmed-mean/median backend (`internal/robust_agg.go`) is
a benchmark reference, not this slice, and is deliberately not modelled.

## Float semantics

Gradients are fed as IEEE-754 binary64 **bit patterns** (`UInt64`), not
decimal strings, so the oracle cannot lose or gain precision when parsing and
the comparison is bit-exact. Lean `Float` is binary64 and its `+`, `-`, `*`,
`/` are the same hardware operations Go's `float64` uses; the differential test
compares `Float.toBits` with `math.Float64bits`. The one documented
normalization is signed zero: `-0.0` and `0.0` compare equal, and the test
treats two zero bit patterns as equal (their numeric value is identical).

## Input grammar

```
CASE <id> <mode> <n> <d> <f> <m> <fracBits>
<d> <UInt64 bits>          (repeat n times, one update per line)
RESULT <id> OK <d> <d bits...> <k> <selected indices...>
RESULT <id> ERR <tag> [<detail...>]
```

* `mode` is `mean` (simple mean; `f`, `m` ignored), `mdkrum` (explicit `f`,
  `m`; `m = 0` means the default `n-f-2`, capped at `n-f`), or `committee`
  (derive `f` from `fracBits` as `aggregateCommittee` does; the header `m` is
  ignored and the RPC default `n-f-2` is used -- see the regression case).
* `n` is the number of updates, `d` the dimension, `f` the Byzantine tolerance,
  `m` the requested selection count.
* `fracBits` is the binary64 bit pattern of `ByzantineToleranceFrac` (only read
  by `committee`).

Fail-closed error tags mirror the Go sentinels: `nonFiniteInput`,
`dimensionMismatch`, `emptyInput`, `precondition`, `scoreOverflow`,
`distanceOverflow`, `nonFiniteMean`, and `fAdjusted <f>` for the committee
rejection path.

The oracle is total, kernel-checked, and uses no `sorry`, `axiom`, or
`native_decide`. With **empty stdin** it prints the checked-in conformance
corpus (`proofs/aggregation_vectors.txt`) plus the oracle's result for every
case, in the exact input grammar consumed by the Go harness; with cases on
stdin it prints one `RESULT` line per case.
-/

namespace AggregationOracle

/-- A gradient update: `d` binary64 values modelled as Lean `Float`. -/
abbrev Vec := List Float

/-- Exact binary64 bit pattern of a `Float`. -/
def bits (v : Float) : UInt64 := v.toBits

/-- Exact `Float` from a binary64 bit pattern. -/
def ofBits (b : UInt64) : Float := Float.ofBits b

def allFinite (l : List Float) : Bool := l.all Float.isFinite

/-- A differential case: one aggregation request, carried as its input bit
patterns so the corpus rendering is exact. -/
structure Spec where
  id : String
  mode : String -- "mean" | "mdkrum" | "committee"
  n : Nat
  d : Nat
  f : Nat
  m : Nat
  fracBits : UInt64 -- only used by "committee"
  rows : List (List UInt64)
  deriving Repr

/-- The updates of a spec, decoded from their exact bit patterns. -/
def Spec.updates (s : Spec) : List Vec :=
  s.rows.map (fun r => r.map ofBits)

/-- Fail-closed aggregation outcomes. Tags mirror the Go sentinel errors of
the slice; no robustness/liveness claim is attached to them. -/
inductive OracleError where
  | nonFiniteInput
  | dimensionMismatch
  | emptyInput
  | precondition (n f : Nat)
  | scoreOverflow (finite m : Nat)
  | distanceOverflow
  | nonFiniteMean
  | fAdjusted (f : Nat)
  deriving DecidableEq, Repr

def renderError : OracleError → String
  | .nonFiniteInput => "ERR nonFiniteInput"
  | .dimensionMismatch => "ERR dimensionMismatch"
  | .emptyInput => "ERR emptyInput"
  | .precondition _ _ => "ERR precondition"
  | .scoreOverflow _ _ => "ERR scoreOverflow"
  | .distanceOverflow => "ERR distanceOverflow"
  | .nonFiniteMean => "ERR nonFiniteMean"
  | .fAdjusted f => s!"ERR fAdjusted {f}"

/-! ### Squared L2 with the Go 4-way unrolled accumulation order -/

/-- Squared Euclidean distance, accumulating exactly as
`internal.squaredL2` does: four terms per iteration in the order
`((d0² + d1²) + d2²) + d3²`, then `sum += that`, then the remainder. -/
def sqDist (a b : Vec) : Float :=
  let rec loop (a b : Vec) (sum : Float) : Float :=
    match a, b with
    | d0 :: d1 :: d2 :: d3 :: ra, e0 :: e1 :: e2 :: e3 :: rb =>
      let x0 := d0 - e0
      let x1 := d1 - e1
      let x2 := d2 - e2
      let x3 := d3 - e3
      loop ra rb (sum + (((x0 * x0 + x1 * x1) + x2 * x2) + x3 * x3))
    | d :: ra, e :: rb =>
      let x := d - e
      loop ra rb (sum + x * x)
    | [], _ | _, [] => sum
  loop a b 0.0

/-! ### Sorting and Krum scores -/

/-- Insert `x` into an ascending-sorted list (stable on ties). -/
def insertSorted (x : Float) : List Float → List Float
  | [] => [x]
  | y :: ys => if x ≤ y then x :: y :: ys else y :: insertSorted x ys

/-- Insertion sort ascending; `Float` order is the IEEE total order used by
Go's `sort.Float64s` for non-NaN values. -/
def sortAsc (l : List Float) : List Float :=
  l.foldl (fun acc x => insertSorted x acc) []

/-- The Krum score of every candidate: the sum of the `n-f-2` smallest
squared distances from that candidate, in ascending order. -/
def krumScores (updates : List Vec) (f : Nat) : List Float :=
  let n := updates.length
  let neighbors := n - f - 2
  (List.range n).map (fun i =>
    let row := (List.range n).filter (fun j => j != i)
      |>.map (fun j => sqDist (updates.getD i []) (updates.getD j []))
    (sortAsc row).take neighbors |>.foldl (fun acc x => acc + x) 0.0)

/-! ### Selection -/

/-- Order key for candidates: `(score, index)` ascending, matching Go's
`sort.Slice` tie-break by index. -/
def idxBefore (scores : List Float) (i j : Nat) : Bool :=
  let si := scores.getD i 0.0
  let sj := scores.getD j 0.0
  if si == sj then i < j else si < sj

def insertIdx (scores : List Float) (i : Nat) : List Nat → List Nat
  | [] => [i]
  | j :: js => if idxBefore scores i j then i :: j :: js else j :: insertIdx scores i js

def sortIdx (scores : List Float) : List Nat → List Nat
  | [] => []
  | i :: is => insertIdx scores i (sortIdx scores is)

/-- The `m` lowest finite `(score, index)` candidates, or `none` when fewer
than `m` candidates have a finite Krum score (Go's `errScoreOverflow`
fail-closed: an `+Inf` score does not order against another `+Inf`). -/
def selectTopM (scores : List Float) (m : Nat) : Option (List Nat) :=
  let n := scores.length
  let finite := (List.range n).filter (fun i =>
    let s := scores.getD i 0.0
    !s.isInf && !s.isNaN)
  if finite.length < m then none
  else some ((sortIdx scores finite).take m)

def countFinite (scores : List Float) : Nat :=
  scores.foldl (fun acc s => if s.isFinite then acc + 1 else acc) 0

/-! ### Mean -/

/-- One component of the selected mean, mirroring `MultiKrumAggregate`:
accumulate the selected components in selection order, scale once by `1/m`,
and recompute in a scaled domain when the plain sum overflowed. -/
def meanComp (updates : List Vec) (selected : List Nat) (m : Nat) (j : Nat) : Option Float :=
  let sum := selected.foldl (fun acc i => acc + (updates.getD i []).getD j 0.0) 0.0
  let scaled := sum * (1.0 / Float.ofNat m)
  if !scaled.isInf && !scaled.isNaN then
    some scaled
  else
    let maxAbs := selected.foldl (fun acc i => max acc ((updates.getD i []).getD j 0.0).abs) 0.0
    if maxAbs == 0.0 || maxAbs.isInf || maxAbs.isNaN then
      none
    else
      let scaledSum := selected.foldl (fun acc i => acc + ((updates.getD i []).getD j 0.0) / maxAbs) 0.0
      let v := maxAbs * (scaledSum / Float.ofNat m)
      if v.isInf || v.isNaN then none else some v

/-- Elementwise mean of the selected updates, or `none` when a component is
still non-finite after the scaled recomputation (`errNonFiniteMean`). -/
def meanOf (updates : List Vec) (selected : List Nat) (m : Nat) : Option Vec :=
  let d := (updates.head?).map (·.length) |>.getD 0
  (List.range d).mapM (fun j => meanComp updates selected m j)

/-! ### Pure cores -/

/-- `SimpleAggregateMean`: the elementwise mean with each addend pre-divided by
`n`, accumulated per component in input order. Requires non-empty, rectangular,
finite input (the RPC path guarantees all three for the mean fallback). -/
def runMean (updates : List Vec) : Except OracleError Vec :=
  let n := updates.length
  if n == 0 then .error .emptyInput
  else
    let d := (updates.head?).map (·.length) |>.getD 0
    if updates.any (fun u => u.length != d) then .error .dimensionMismatch
    else if updates.any (fun u => !allFinite u) then .error .nonFiniteInput
    else .ok ((List.range d).map (fun j =>
      updates.foldl (fun acc u => acc + u.getD j 0.0 / Float.ofNat n) 0.0))

/-- `MultiKrumAggregate` with explicit `f` and `m`: precondition `n > 2f+2`,
finite rectangular input, finite pairwise distances, at least `m` finite Krum
scores, and a finite mean. `m = 0` means `n-f-2`, capped at `n-f` exactly as
`MultiKrumSelect` does. -/
def runMdkrum (updates : List Vec) (f m : Nat) : Except OracleError (Vec × List Nat) :=
  let n := updates.length
  if n == 0 then .error .emptyInput
  else if n ≤ 2 * f + 2 then .error (.precondition n f)
  else
    let d := (updates.head?).map (·.length) |>.getD 0
    if updates.any (fun u => u.length != d) then .error .dimensionMismatch
    else if updates.any (fun u => !allFinite u) then .error .nonFiniteInput
    else
      let distanceOk := (List.range n).all (fun i =>
        (List.range n).all (fun j =>
          if i < j then (sqDist (updates.getD i []) (updates.getD j [])).isFinite else true))
      if !distanceOk then .error .distanceOverflow
      else
        let mEff := if m == 0 then n - f - 2 else min m (n - f)
        let scores := krumScores updates f
        match selectTopM scores mEff with
        | none => .error (.scoreOverflow (countFinite scores) mEff)
        | some selected =>
          match meanOf updates selected mEff with
          | none => .error .nonFiniteMean
          | some mean => .ok (mean, selected)

/-- The `aggregateCommittee` tolerance derivation: `f = int(frac * n)`, then
decrement while `n <= 2f+2` and `f > 0`. Returns the effective `f` and whether
the configured tolerance had to be reduced (in which case the RPC path rejects
the round rather than weakening the guard). -/
def deriveF (n : Nat) (frac : Float) : Nat × Bool :=
  let configured := (Float.floor (frac * Float.ofNat n)).toUInt64 |>.toNat
  let rec loop : Nat → Bool → Nat × Bool
    | 0, adjusted => (0, adjusted)
    | f + 1, adjusted =>
      if n ≤ 2 * (f + 1) + 2 then loop f true else (f + 1, adjusted)
  loop configured false

/-! ### Evaluation -/

/-- Run one spec and return the mean plus the selected indices (empty for the
mean mode, which has no selection). -/
def evalSpec (s : Spec) : Except OracleError (Vec × List Nat) :=
  let updates := s.updates
  match s.mode with
  | "mean" =>
    match runMean updates with
    | .ok mean => .ok (mean, [])
    | .error e => .error e
  | "committee" =>
    let (f, adjusted) := deriveF updates.length (ofBits s.fracBits)
    if adjusted then .error (.fAdjusted f)
    else runMdkrum updates f 0  -- committee uses the RPC default m; the header m is ignored (regression case below)
  | _ => runMdkrum updates s.f s.m

/-- Render one `RESULT` line for a spec. -/
def renderResult (s : Spec) : String :=
  match evalSpec s with
  | .error e => s!"RESULT {s.id} " ++ renderError e
  | .ok (mean, selected) =>
    let bits := mean.map bits
    s!"RESULT {s.id} OK {mean.length} " ++ String.intercalate " " (bits.map toString)
      ++ s!" {selected.length}"
      ++ (if selected.isEmpty then "" else " " ++ String.intercalate " " (selected.map toString))

/-! ### Corpus -/

/-- Build a spec from rows of UInt64 bit patterns. -/
def mkSpec (id mode : String) (n d f m : Nat) (fracBits : UInt64)
    (rows : List (List UInt64)) : Spec :=
  { id := id, mode := mode, n := n, d := d, f := f, m := m, fracBits := fracBits,
    rows := rows }

-- Binary64 bit patterns used by the corpus.
def bits0 : UInt64 := 0x0000000000000000 -- +0.0
def bitsNeg0 : UInt64 := 0x8000000000000000 -- -0.0
def bitsOne : UInt64 := 0x3FF0000000000000 -- 1.0
def bitsTwo : UInt64 := 0x4000000000000000 -- 2.0
def bitsThree : UInt64 := 0x4008000000000000 -- 3.0
def bitsNegOne : UInt64 := 0xBFF0000000000000 -- -1.0
def bitsNegTwo : UInt64 := 0xC000000000000000 -- -2.0
def bitsNegThree : UInt64 := 0xC008000000000000 -- -3.0
def bitsHalf : UInt64 := 0x3FE0000000000000 -- 0.5
def bitsOneThird : UInt64 := 0x3FD5555555555555 -- 0.333... (nearest)
def bitsHuge : UInt64 := 0x7E37E43C8800759C -- ~1e308
def bitsNegHuge : UInt64 := 0xFE37E43C8800759C -- ~-1e308
def bitsOutlier : UInt64 := 0x5F138D352E5096AF -- ~1e150 (far outlier, finite distances)
def bitsTiny : UInt64 := 0x0000000000000001 -- 5e-324 (min subnormal)
def bitsNaN : UInt64 := 0x7FF8000000000000 -- quiet NaN
def bitsInf : UInt64 := 0x7FF0000000000000 -- +Inf

/-- Honest cluster near 1 with one far outlier; f=1 selects 3 of 6. -/
def caseMdkrumOutliers : Spec :=
  mkSpec "mdkrum_outliers_n6_f1_d3" "mdkrum" 6 3 1 0 0
    [ [bitsOne, bitsOne, bitsOne]
    , [bitsOne, bitsOne, bitsOne]
    , [bitsOne, bitsOne, bitsOne]
    , [bitsOne, bitsOne, bitsOne]
    , [bitsOne, bitsOne, bitsOne]
    , [bitsOutlier, bitsOutlier, bitsOutlier] ]

/-- Symmetric configuration with an exact score tie (two points equidistant). -/
def caseMdkrumTie : Spec :=
  mkSpec "mdkrum_tie_n5_f1_d2" "mdkrum" 5 2 1 0 0
    [ [bitsNegOne, bits0]
    , [bitsOne, bits0]
    , [bits0, bitsNegOne]
    , [bits0, bitsOne]
    , [bits0, bits0] ]

/-- Explicit `m = 2` with `f = 1`. -/
def caseMdkrumExplicitM : Spec :=
  mkSpec "mdkrum_explicit_m_n6_f1_m2_d3" "mdkrum" 6 3 1 2 0
    [ [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsNegOne, bitsNegTwo, bitsNegThree]
    , [bitsOutlier, bitsOutlier, bitsOutlier] ]

/-- `m` larger than `n-f` is clamped to `n-f` (5 of 6). -/
def caseMdkrumMcClamp : Spec :=
  mkSpec "mdkrum_m_clamped_n6_f1_m99_d3" "mdkrum" 6 3 1 99 0
    [ [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsNegOne, bitsNegTwo, bitsNegThree]
    , [bitsOutlier, bitsOutlier, bitsOutlier] ]

/-- `f = 0` still drops `f+2 = 2` candidates (the default `m = n-2`). -/
def caseMdkrumF0 : Spec :=
  mkSpec "mdkrum_f0_n4_f0_d2" "mdkrum" 4 2 0 0 0
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsNegOne, bitsNegTwo]
    , [bitsOutlier, bitsOutlier] ]

/-- Precondition violation: `n = 5` with `f = 2` gives `2f+2 = 6 ≥ n`. -/
def caseMdkrumPrecondition : Spec :=
  mkSpec "mdkrum_precondition_n5_f2_d2" "mdkrum" 5 2 2 0 0
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsNegOne, bitsNegTwo]
    , [bitsOutlier, bitsOutlier] ]

/-- Non-finite input component. -/
def caseMdkrumNonFinite : Spec :=
  mkSpec "mdkrum_nonfinite_input_n6_f1_d2" "mdkrum" 6 2 1 0 0
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsNaN, bits0]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo] ]

/-- Non-finite input in the mean mode. -/
def caseMeanNonFinite : Spec :=
  mkSpec "mean_nonfinite_input_n3_d2" "mean" 3 2 0 0 0
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bits0, bitsInf] ]

/-- Dimension mismatch (one update has 3 components, header says 2). -/
def caseDimensionMismatch : Spec :=
  mkSpec "mdkrum_dimension_mismatch_n6_f1_d2" "mdkrum" 6 2 1 0 0
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo, bitsThree]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo] ]

/-- Distance overflow: finite inputs whose squared L2 exceeds `MaxFloat64`. -/
def caseDistanceOverflow : Spec :=
  mkSpec "mdkrum_distance_overflow_n6_f1_d2" "mdkrum" 6 2 1 0 0
    [ [bitsHuge, bits0]
    , [bitsNegHuge, bits0]
    , [bitsHuge, bits0]
    , [bitsNegHuge, bits0]
    , [bitsOne, bitsOne]
    , [bitsOne, bitsOne] ]

/-- Mean mode: large magnitudes that would overflow a naive sum but not the
per-addend mean. -/
def caseMeanLarge : Spec :=
  mkSpec "mean_large_magnitudes_n3_d2" "mean" 3 2 0 0 0
    [ [bitsHuge, bitsHuge]
    , [bitsHuge, bitsHuge]
    , [bitsHuge, bitsHuge] ]

/-- Mean mode: subnormals and signed zeros. -/
def caseMeanTiny : Spec :=
  mkSpec "mean_tiny_subnormals_n4_d2" "mean" 4 2 0 0 0
    [ [bitsTiny, bitsNeg0]
    , [bitsTiny, bits0]
    , [bitsNeg0, bitsTiny]
    , [bits0, bitsNeg0] ]

/-- Mean mode: five updates with non-representable fractions (per-addend
division order matters). -/
def caseMeanFractions : Spec :=
  mkSpec "mean_fractions_n5_d3" "mean" 5 3 0 0 0
    [ [bitsOneThird, bitsOne, bitsTwo]
    , [bitsOneThird, bitsOne, bitsTwo]
    , [bitsOneThird, bitsOne, bitsTwo]
    , [bitsOneThird, bitsOne, bitsTwo]
    , [bitsOneThird, bitsOne, bitsTwo] ]

/-- Mean mode: single update (identity) and a two-update exact mean. -/
def caseMeanSingle : Spec :=
  mkSpec "mean_single_n1_d3" "mean" 1 3 0 0 0
    [ [bitsOne, bitsTwo, bitsThree] ]

def caseMeanPair : Spec :=
  mkSpec "mean_pair_n2_d3" "mean" 2 3 0 0 0
    [ [bitsOne, bitsTwo, bitsThree]
    , [bitsNegOne, bitsNegTwo, bitsNegThree] ]

/-- Committee mode with `frac = 0.33` and `n = 10`: `f = 3`, `n > 2f+2`. -/
def caseCommittee33 : Spec :=
  mkSpec "committee_frac033_n10_d3" "committee" 10 3 0 0 0x3FD3333333333333 -- 0.33
    (List.replicate 5 [bitsOne, bitsOne, bitsOne] ++ List.replicate 5 [bitsOutlier, bitsOutlier, bitsOutlier])

/-- Committee mode with `frac = 0.5` and `n = 5`: `f = 2` violates the guard,
so the derivation must report `fAdjusted` (the RPC path rejects). -/
def caseCommitteeAdjusted : Spec :=
  mkSpec "committee_frac05_n5_d2" "committee" 5 2 0 0 0x3FE0000000000000 -- 0.5
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsNegOne, bitsNegTwo]
    , [bitsHuge, bitsHuge] ]

/-- Regression: committee mode must ignore the header `m` and use the RPC
default `n-f-2`. With n=3, f=0 and header m=4, the old oracle selected all
three updates (mean 1/3); the default-m oracle selects the best single
(0.0, mean 0). Non-adjusted (3 > 2*0+2). -/
def caseCommitteeDefaultMRegression : Spec :=
  mkSpec "committee_frac000_n3_d1_m4_default_m" "committee" 3 1 0 4 0
    [ [bits0], [bitsNegOne], [bitsTwo] ]

/-- Committee mode with `frac = 0.33` and `n = 6`: `f = 1`, valid. -/
def caseCommittee6 : Spec :=
  mkSpec "committee_frac033_n6_d2" "committee" 6 2 0 0 0x3FD3333333333333
    [ [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsOne, bitsTwo]
    , [bitsNegOne, bitsNegTwo]
    , [bitsOutlier, bitsOutlier] ]

def cases : List Spec :=
  [ caseMdkrumOutliers, caseMdkrumTie, caseMdkrumExplicitM, caseMdkrumMcClamp,
    caseMdkrumF0, caseMdkrumPrecondition, caseMdkrumNonFinite, caseDimensionMismatch,
    caseDistanceOverflow, caseMeanNonFinite, caseMeanLarge, caseMeanTiny,
    caseMeanFractions, caseMeanSingle, caseMeanPair, caseCommittee33,
    caseCommitteeAdjusted, caseCommittee6, caseCommitteeDefaultMRegression ]

/-! ### Text grammar -/

def renderRow (row : List UInt64) : String :=
  toString row.length ++ " " ++ String.intercalate " " (row.map toString)

/-- One `CASE` block: header, `n` update lines, and the oracle's result. -/
def renderCase (s : Spec) : List String :=
  [ "CASE " ++ s.id ++ " " ++ s.mode ++ " " ++ toString s.n ++ " " ++ toString s.d
    ++ " " ++ toString s.f ++ " " ++ toString s.m ++ " " ++ toString s.fracBits ]
    ++ s.rows.map renderRow
    ++ [renderResult s]

/-- The checked-in corpus: a header, one block per case, and the oracle's own
result line (never hand-copied). -/
def renderVectors : String :=
  let header := "# aggregation_vectors v1"
    ++ "\n# generated by: cd proofs && lake env lean --run LeanFormalization/AggregationOracle.lean < /dev/null"
    ++ "\n# grammar: CASE <id> <mode> <n> <d> <f> <m> <fracBits> | <len> <len UInt64 bits> x n | RESULT ..."
    ++ "\n# cases are generated by Lean from AggregationOracle.cases; do not edit by hand."
  header ++ "\n" ++ String.intercalate "\n" (cases.flatMap renderCase) ++ "\n"

/-! ### Parser (for stdin evaluation) -/

def tokenize (line : String) : List String :=
  (((line.split ' ').map (fun s => s.toString)).filter (fun s => !s.isEmpty)).toList

def nonEmptyLines (s : String) : List String :=
  ((((s.replace "\r" "").split '\n').map (fun s => s.toString)).filter (fun s => !s.isEmpty)).toList

def parseBits? (s : String) : Option UInt64 := (s.toNat?).map Nat.toUInt64

/-- One update line: `<len> <len UInt64 bits...>`. The leading length lets the
grammar represent a ragged row (the Go core's dimension-mismatch error) without
a separate encoding. -/
def parseRow (tokens : List String) : Option (List UInt64) := do
  match tokens with
  | lenStr :: rest =>
    let len := lenStr.toNat?.getD 0
    if rest.length != len then none
    else
      let mut out : List UInt64 := []
      for t in rest do
        let b ← parseBits? t
        out := out ++ [b]
      some out
  | [] => none

structure ParsedSpec where
  id : String
  mode : String
  n : Nat
  d : Nat
  f : Nat
  m : Nat
  fracBits : UInt64
  rows : List (List UInt64)
  deriving Repr

def withRows (p : ParsedSpec) (rows : List (List UInt64)) : ParsedSpec :=
  { id := p.id, mode := p.mode, n := p.n, d := p.d, f := p.f, m := p.m,
    fracBits := p.fracBits, rows := rows }

def mkParsed (id mode : String) (n d f m : Nat) (fracBits : UInt64) : ParsedSpec :=
  { id := id, mode := mode, n := n, d := d, f := f, m := m, fracBits := fracBits, rows := [] }

def toSpec (p : ParsedSpec) : Spec :=
  { id := p.id, mode := p.mode, n := p.n, d := p.d, f := p.f, m := p.m,
    fracBits := p.fracBits, rows := p.rows }

/-- Parse a whole case file: `CASE` headers followed by `n` rows of `d` bits;
`RESULT` lines and comments are ignored so the same file can carry expected
results. -/
def parseCases (input : String) : List ParsedSpec :=
  let rec loop (ls : List String) (acc : List ParsedSpec)
      (cur : Option (ParsedSpec × List (List UInt64))) : List ParsedSpec :=
    match ls with
    | [] =>
      acc ++ (match cur with | some (p, rows) => [withRows p rows] | none => [])
    | line :: rest =>
      match tokenize line with
      | "CASE" :: id :: mode :: nStr :: dStr :: fStr :: mStr :: fracStr :: _ =>
        loop rest (acc ++ (match cur with | some (p, rows) => [withRows p rows] | none => []))
          (some (mkParsed id mode (nStr.toNat?.getD 0) (dStr.toNat?.getD 0)
            (fStr.toNat?.getD 0) (mStr.toNat?.getD 0)
            ((fracStr.toNat?).map Nat.toUInt64 |>.getD 0), []))
      | _ =>
        match cur with
        | none => loop rest acc none
        | some (p, rows) =>
          match parseRow (tokenize line) with
          | some row => loop rest acc (some (p, rows ++ [row]))
          | none => loop rest acc cur
  loop (nonEmptyLines input) [] none

/-! ### Entry point -/

/-- Run the oracle: read a case file from stdin and print one result line per
case. With **empty stdin** it prints the checked-in corpus instead (the
regeneration entry point), so the same binary serves both corpus output and
`--eval` without command-line arguments.

No `sorry`, no `axiom`, no `native_decide`.
-/
def runStdin : IO Unit := do
  let stdin ← IO.getStdin
  let input ← stdin.readToEnd
  if input.isEmpty then
    IO.println renderVectors
  else
    for p in parseCases input do
      IO.println (renderResult (toSpec p))

def main : IO Unit := runStdin

end AggregationOracle

/-- Top-level entry point: Lean's `--run` looks for a root `main`. -/
def main : IO Unit := AggregationOracle.runStdin