# Multi-Krum external-reviewer packet (WS6)

**Scope.** This packet describes the correspondence between the Lean
specification in `proofs/Specification/System.lean`, the refinement module
`proofs/Refinement/MultiKrum.lean`, and the deployed Go implementation in
`internal/multikrum.go`. Lean cannot call Go and Go cannot call Lean, so the
Go↔Lean correspondence is **empirical** (pinned `#eval` vectors plus a
differential harness), not a machine-checked equality theorem. The one
machine-checked equivalence in this area is between two *Lean* functions
(`multiKrumSelectManyImpl` and `multiKrumSelectImpl` at `m = 1`).

Reproduce the evidence with:

```sh
CGO_ENABLED=0 go test ./internal/... -count=1
python3 scripts/ci/check_markdown_links.py
```

---

## 1. Exact Lean definitions

Source: [`proofs/Specification/System.lean`](../proofs/Specification/System.lean)
(`FloatArray` is an abbreviation for `List Float`, line 3; `Node` is
`{ id : Nat, gradient : FloatArray, isByzantine : Bool }`, lines 5–8).

Helpers used by the four definitions:

- [`sqDist` (line 38)](../proofs/Specification/System.lean#L38) — sequential
  fold of squared coordinate differences:

```lean
def sqDist (a b : FloatArray) : Float :=
  (List.zipWith (fun x y =>
    let d := x - y
    d * d) a b).foldl (fun acc x => acc + x) 0.0
```

- [`insertSorted` (line 50)](../proofs/Specification/System.lean#L50) and
  [`sortAsc` (line 59)](../proofs/Specification/System.lean#L59) — insertion
  sort, `x <= y` keeps `x` before `y` (stable on ties).
- [`getAt?` (line 44)](../proofs/Specification/System.lean#L44) — safe list
  indexing, `none` out of range.

### `neighborScore` — [`System.lean:73`](../proofs/Specification/System.lean#L73)

```lean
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
```

Note the fold direction: `dists` is built in **descending** index order
(`:: acc`), then sorted ascending; the final score fold is over the sorted
list in ascending distance order. There is no NaN/Inf guard.

### `multiKrumSelectImpl` — [`System.lean:104`](../proofs/Specification/System.lean#L104)

```lean
def multiKrumSelectImpl (nodes : List Node) (k : Nat) : Option FloatArray :=
  let gradients := nodes.map Node.gradient
  if gradients.isEmpty then
    none
  else
    let neighbors := Nat.min k (gradients.length - 1)   -- line 109
    let scores := (List.range gradients.length).map (fun i => neighborScore gradients i neighbors)
    match argmin? scores with
    | none => none
    | some idx => getAt? gradients idx
```

`argmin?` ([line 98](../proofs/Specification/System.lean#L98)) is
`argminAux` ([line 88](../proofs/Specification/System.lean#L88)): scan
indices ascending, replace the best only on **strict** `<`, so the
lowest-index minimum wins ties.

### `multiKrumSelectSafe` — [`System.lean:124`](../proofs/Specification/System.lean#L124)

```lean
def multiKrumSelectSafe (nodes : List Node) (f : Nat) : Option FloatArray :=
  let n := nodes.length
  if n > 2 * f + 2 then multiKrumSelectImpl nodes (n - f - 2) else none
```

### `multiKrumSelectManyImpl` — [`System.lean:148`](../proofs/Specification/System.lean#L148)

```lean
def insertSortedByScore (x : Nat × Float) : List (Nat × Float) → List (Nat × Float)  -- line 140
  | [] => [x]
  | y :: ys => if x.2 <= y.2 then x :: y :: ys else y :: insertSortedByScore x ys

def sortAscByScore : List (Nat × Float) → List (Nat × Float)                       -- line 144
  | [] => []
  | x :: xs => insertSortedByScore x (sortAscByScore xs)

def multiKrumSelectManyImpl (nodes : List Node) (m k : Nat) : List Nat :=
  let gradients := nodes.map Node.gradient
  let neighbors := Nat.min k (gradients.length - 1)                                 -- line 150
  let scored := (List.range gradients.length).map (fun i => (i, neighborScore gradients i neighbors))
  (sortAscByScore scored).take m |>.map Prod.fst
```

`sortAscByScore` uses `<=`, so equal scores are kept in ascending original
index order. Selection returns indices, matching Go's `selected []int`.

---

## 2. Exact Go functions

Source: [`internal/multikrum.go`](../internal/multikrum.go).

### `MultiKrumSelect` — [`multikrum.go:20`](../internal/multikrum.go#L20)

```go
func MultiKrumSelect(updates [][]float64, f int, m int) ([]int, []float64, error) {
	n := len(updates)
	if n == 0 { return nil, nil, fmt.Errorf("multi-krum requires at least one update") }
	if f < 0  { return nil, nil, fmt.Errorf("multi-krum requires non-negative f") }
	if n <= 2*f+2 {
		return nil, nil, fmt.Errorf("multi-krum requires n > 2f+2 (n=%d f=%d)", n, f)
	}
	dim := len(updates[0])
	for i := 1; i < n; i++ {
		if len(updates[i]) != dim {
			return nil, nil, fmt.Errorf("gradient %d dimension %d != %d", i, len(updates[i]), dim)
		}
	}

	neighbors := n - f - 2                                   // line 38
	if neighbors <= 0 { return nil, nil, fmt.Errorf("invalid multi-krum neighbor count") }
	if m <= 0 { m = neighbors }                              // lines 42-44
	if m > n-f { m = n-f } // safety cap: never select every (possibly Byzantine) candidate

	distMatrix := make([]float64, n*n)                       // lines 51-58
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			d := squaredL2(updates[i], updates[j])
			distMatrix[i*n+j] = d
			distMatrix[j*n+i] = d
		}
	}

	scores := make([]float64, n)
	rowBuf := make([]float64, n-1)
	for i := 0; i < n; i++ {                                 // lines 63-78
		rowIdx := 0
		for j := 0; j < n; j++ {
			if j == i { continue }
			rowBuf[rowIdx] = distMatrix[i*n+j]
			rowIdx++
		}
		sort.Float64s(rowBuf)
		sum := 0.0
		for k := 0; k < neighbors; k++ { sum += rowBuf[k] }
		scores[i] = sum
	}

	type scoredIndex struct { idx int; score float64 }
	ranked := make([]scoredIndex, 0, n)
	for i, s := range scores { ranked = append(ranked, scoredIndex{idx: i, score: s}) }
	sort.Slice(ranked, func(i, j int) bool {                   // lines 88-93
		if ranked[i].score == ranked[j].score { return ranked[i].idx < ranked[j].idx }
		return ranked[i].score < ranked[j].score
	})

	selected := make([]int, 0, m)
	for i := 0; i < m; i++ { selected = append(selected, ranked[i].idx) }
	return selected, scores, nil
}
```

### `MultiKrumAggregate` — [`multikrum.go:103`](../internal/multikrum.go#L103)

```go
func MultiKrumAggregate(updates [][]float64, f int, m int) ([]float64, []int, []float64, error) {
	selected, scores, err := MultiKrumSelect(updates, f, m)
	if err != nil { return nil, nil, nil, err }
	dim := len(updates[0])
	mean := make([]float64, dim)
	for _, idx := range selected { accumulateFloat64Unrolled(mean, updates[idx]) }
	scale := 1.0 / float64(len(selected))
	for i := range mean { mean[i] *= scale }
	return mean, selected, scores, nil
}
```

### `squaredL2` — [`multikrum.go:120`](../internal/multikrum.go#L120)

```go
func squaredL2(a []float64, b []float64) float64 {
	sum := 0.0
	i := 0
	for ; i+3 < len(a); i += 4 {
		d0 := a[i] - b[i]
		d1 := a[i+1] - b[i+1]
		d2 := a[i+2] - b[i+2]
		d3 := a[i+3] - b[i+3]
		sum += d0*d0 + d1*d1 + d2*d2 + d3*d3      // line 128: 4-way grouping
	}
	for ; i < len(a); i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	if math.IsNaN(sum) || math.IsInf(sum, 0) {    // lines 134-136
		return math.MaxFloat64
	}
	return sum
}
```

### `accumulateFloat64Unrolled` — [`multikrum.go:140`](../internal/multikrum.go#L140)

```go
func accumulateFloat64Unrolled(dst []float64, src []float64) {
	i := 0
	for ; i+3 < len(dst); i += 4 {
		dst[i] += src[i]; dst[i+1] += src[i+1]
		dst[i+2] += src[i+2]; dst[i+3] += src[i+3]
	}
	for ; i < len(dst); i++ { dst[i] += src[i] }
}
```

Signatures worth flagging for reviewers: `MultiKrumSelect` returns **three**
values `(indices, scores, err)` and `MultiKrumAggregate` returns **four**
`(mean, indices, scores, err)`.

---

## 3. Parameter mapping: `k = n - f - 2` and the safety envelope

| Go | Lean | Citation |
| --- | --- | --- |
| `n := len(updates)` | `nodes.length` | `multikrum.go:21`, `System.lean:125` |
| precondition `n > 2*f+2` | `n > 2 * f + 2` in `multiKrumSelectSafe` | `multikrum.go:28`, `System.lean:126` |
| `neighbors := n - f - 2` | raw `k = n - f - 2` passed to `multiKrumSelectImpl` | `multikrum.go:38`, `System.lean:126` |
| `m <= 0 ⇒ m = neighbors`, `m > n-f ⇒ m = n-f` (safety cap, deliberately diverges from Lean's uncapped `.take m`) | `multiKrumSelectManyImpl nodes m k` (`m` is explicit; no default) | `multikrum.go:42-56`, `System.lean:148` |
| `sort.Float64s` + sum first `neighbors` | `sortAsc ... .take k` + fold | `multikrum.go:72-77`, `System.lean:84-85` |
| `sort.Slice` with explicit index tie-break | `sortAscByScore` stable insertion sort | `multikrum.go:88-93`, `System.lean:140-150` |

The envelope's consequences are machine-checked in
[`Refinement/MultiKrum.lean:87`](../proofs/Refinement/MultiKrum.lean#L87)
(`go_neighbors_valid`: `1 ≤ n-f-2 ∧ n-f-2 < n-1`) and
[`:96`](../proofs/Refinement/MultiKrum.lean#L96)
(`go_neighbors_no_clamp`: `Nat.min (n-f-2) (n-1) = n-f-2`). So whenever Go
accepts an input, the internal Lean clamp at
[`System.lean:109`](../proofs/Specification/System.lean#L109) does **not**
fire and both sides score with exactly the same neighbor count. The
`multiKrumSelectSafe` envelope match is proved at
[`Refinement/MultiKrum.lean:109`](../proofs/Refinement/MultiKrum.lean#L109)
and `:114`. The `m = 1` equality between the two Lean selectors is proved at
[`Refinement/MultiKrum.lean:603`](../proofs/Refinement/MultiKrum.lean#L603).

**Float32 vs Float(double).** Lean's `Float` is IEEE-754 **binary64** and Go's
`float64` is binary64; there is no float32 accumulator anywhere in the
reviewed path (`grep -n float32 internal/multikrum*.go` is empty). The
boundary case
[`float32_boundary_values_are_read_as_float64`](../internal/multikrum_lean_differential_test.go#L279)
stores `math.Float32frombits(0x7f7fffff)` as a `float64` and confirms both
sides square it as a double (`1.1579207543382391e+77`, finite). The real
accumulation mismatch is **4-way unrolled vs sequential fold**, both in
double precision — see finding F1.

---

## 4. The `FloatOrderLaws` assumption and why NaN exclusion is load-bearing

[`Refinement/MultiKrum.lean:160`](../proofs/Refinement/MultiKrum.lean#L160)
declares:

```lean
structure FloatOrderLaws where
  le_refl : ∀ a : Float, ¬ a.isNaN → a ≤ a
  le_of_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → a < b → a ≤ b
  not_lt_iff_le : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a < b ↔ b ≤ a)
  not_le_iff_lt : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → (¬ a ≤ b ↔ b < a)
  le_antisymm : ∀ a b : Float, ¬ a.isNaN → ¬ b.isNaN → a ≤ b → b ≤ a → a = b
  lt_of_lt_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a < b → b ≤ c → a < c
  le_of_le_of_le : ∀ a b c : Float, ¬ a.isNaN → ¬ b.isNaN → ¬ c.isNaN →
    a ≤ b → b ≤ c → a ≤ c
  lt_irrefl : ∀ a : Float, ¬ a.isNaN → ¬ a < a
```

Why it is an explicit argument, not a global axiom: Lean core's `Float`
comparison is opaque (`floatSpec : FloatSpec` carries no properties), Mathlib
has no `LinearOrder`/`PartialOrder Float`, and IEEE-754 comparison is not a
total order once NaN is admitted (`NaN ≤ NaN` evaluates to `false`). Packaging
the laws as a structure argument makes the trust boundary visible at every
use site (`argmin?_isMinIdx` at
[`:313`](../proofs/Refinement/MultiKrum.lean#L313),
`multiKrumSelectManyImpl_one_eq_multiKrumSelectImpl` at `:603`). The repository
explicitly does **not** claim a Float↔Real bridge: the conditional
`FloatTestbedBridge` at
[`:1066`](../proofs/Refinement/MultiKrum.lean#L1066) is scoped to the
finite testbed `[0,1,2,3]` at `k = 2`.

**The non-NaN side conditions are load-bearing, not cosmetic.** Empirical
finding F3 below is a concrete divergence: with one NaN gradient component the
Go path guards it to `MaxFloat64` and still selects a finite candidate, while
the spec transcription propagates `NaN` into every score and selects a
different index. Any theorem that dropped the `¬ isNaN` hypotheses would be
asserting a total order the runtime does not have.

---

## 5. Pinned vectors

Empirical Go↔Lean correspondence (Lean outputs obtained by `#eval` on
identical inputs; `f`/`k` mapped as in §3):

`TestMultiKrumLeanCorrespondence` —
[`internal/multikrum_lean_correspondence_test.go:14`](../internal/multikrum_lean_correspondence_test.go#L14),
all `m = 1`:

| Case | Input | `n`, `f` → `k` | Lean-selected index | Lean gradient |
| --- | --- | --- | --- | --- |
| `n5_f1_honest_cluster` (line 22) | `{0.1,0.1}, {0.1,0.1}, {0.12,0.09}, {100,-100}, {-99,98}` | 5, 1 → 2 | 0 | `{0.1, 0.1}` |
| `n7_f2_honest_cluster` (line 33) | 4 points near `{1,1,1}` + 3 far outliers | 7, 2 → 3 | 0 | `{1,1,1}` |
| `n4_f0_all_honest` (line 45) | `{2,3}, {2.1,2.9}, {1.9,3.1}, {2,3.05}` | 4, 0 → 2 | 3 | `{2, 3.05}` |
| `n3_f0_tie_break` (line 55) | `{0}, {1}, {2}` | 3, 0 → 1 | 0 | `{0}` (exact 3-way tie → lowest index) |

`TestMultiKrumLeanCorrespondence_GeneralM` —
[`:104`](../internal/multikrum_lean_correspondence_test.go#L104):

| Case | Input | `n`, `f` → `k`, `m` | Lean-selected indices |
| --- | --- | --- | --- |
| `n7_f1_m2_honest_cluster` (line 113) | 5 points near `{1,1}` + 2 far outliers | 7, 1 → 4, 2 | `[0, 3]` |
| `n6_f1_m3_honest_cluster` (line 128) | 4 points near `{2,2,2}` + 2 far outliers | 6, 1 → 3, 3 | `[0, 3, 1]` |

---

## 6. Property tests and differential harness

**Property tests** —
[`internal/multikrum_property_test.go`](../internal/multikrum_property_test.go):
`TestMultiKrumSelect_Property_BelowEnvelopeAlwaysErrors`
([`:40`](../internal/multikrum_property_test.go#L40), 200 trials),
`..._AboveEnvelopeSatisfiesPostconditions`
([`:62`](../internal/multikrum_property_test.go#L62), 200 trials), and
`..._Property_Deterministic`
([`:125`](../internal/multikrum_property_test.go#L125), 100 trials). These
mirror the `@requires`/`@ensures` comments on `MultiKrumSelect` and the
machine-checked envelope theorems; they are Go-side regression nets, not
proofs.

**Differential harness** —
[`internal/multikrum_lean_differential_test.go`](../internal/multikrum_lean_differential_test.go):
- `specSqDist` (`:42`), `specNeighborScore` (`:52`),
  `specMultiKrumSelectMany` (`:84`) are independent Go transcriptions of the
  Lean definitions.
- `TestMultiKrumSelect_DifferentialAgainstLeanSpec`
  ([`:139`](../internal/multikrum_lean_differential_test.go#L139)) and
  `TestMultiKrumSelect_DifferentialTieHeavy`
  ([`:189`](../internal/multikrum_lean_differential_test.go#L189)) run
  `*diffIterations` = 2000 random configurations each (seed `20261118`,
  overridable with `-multikrum-diff-iterations` / `-multikrum-diff-seed`),
  using an integer grid so all distances are exactly representable. The
  tie-heavy variant uses dimension 1 and coordinates `{-1,0,1}`.
- WS6 additions:
  `TestMultiKrumDifferential_EdgeRepresentableCasesAgree`
  ([`:279`](../internal/multikrum_lean_differential_test.go#L279)) covers ties,
  duplicates, near-equal *exactly representable* scores, float32-boundary
  values read as doubles, and float64 underflow/large-finite values — all
  require exact agreement of selection **and** score.
  `TestMultiKrumDifferential_NonGridCharacterization`
  ([`:425`](../internal/multikrum_lean_differential_test.go#L425)) runs 2000
  non-exact binary64 vectors of dimension 5–8 and reports divergence counts.
  `KnownSummationOrderFlip` (`:352`), `KnownOverflowGuard` (`:382`) and
  `KnownNaNDivergence` (`:402`) pin findings F1–F3 below.

All are ordinary Go tests: no new workflow, no required CI gate. The harness
is non-required in CI by construction.

---

## 7. Findings — divergences, documented not papered over

All numbers below are verbatim output of
`CGO_ENABLED=0 go test ./internal -run 'TestMultiKrum.*Differential' -v -count=1`.

### F1 — Accumulation order flips a near-tie winner (selection divergence)

`dimension = 8`, `n = 4`, `f = 0` → `neighbors = 2`, `m = 1`:

```
updates[0] = [1, 1, 1, 1, 0.1, 0.1, 0.1, 0.1]
updates[1] = [1, 0.1, 0.1, 1, 0.1, 1, 1, 0.1]   // permutation of updates[0]
updates[2] = [1000]*8
updates[3] = [2000]*8
```

`updates[0]` and `updates[1]` have the same exact norm, so their exact
distances to the far vectors are identical. Observed:

```
F1 KNOWN DIVERGENCE (summation order): Go selected [1] with scores
  [7991207.2800000003 7991207.2799999993]; spec selected [0] with scores
  [7991207.2799999993 7991207.2800000003]
F1 distance-level cause: squaredL2(base,far)=7991204.04
  specSqDist(base,far)=7991204.0399999991;
  squaredL2(perm,far)=7991204.0399999991 specSqDist(perm,far)=7991204.04
```

Cause: `squaredL2`'s four-way group
(`multikrum.go:128`, `((d0²+d1²)+d2²)+d3²` per group, groups added to `sum`)
associates differently from `sqDist`'s sequential fold
(`System.lean:41`). This is a **finite-input, non-NaN** divergence: the two
implementations return different selected indices on a valid input. The
non-grid characterization recorded `scoreDivergences=460` out of 2000 trials
(`selectionDivergences=0` there; the constructed F1 input is the deliberate
selection-flip witness).

### F2 — NaN/Inf guard is a spec deviation (score/distance divergence)

```
F2 KNOWN DIVERGENCE (overflow guard): squaredL2=1.7976931348623157e+308
  (MaxFloat64=true), specSqDist=+Inf (IsInf=true)
```

`squaredL2` clamps at `multikrum.go:134-136`; `sqDist` has no guard. At
`a = [1e200, 1e200]` the squared distance overflows to `+Inf` in the spec but
becomes `MaxFloat64` in Go. With `neighbors ≥ 2` the summed scores coincide at
`+Inf`, so this specific case is a distance-level divergence; its selection
consequence appears via F3.

### F3 — NaN handling changes the winner (selection divergence)

`n = 5`, `f = 1` → `neighbors = 2`, `updates = [{0,0},{1,1},{2,2},{3,3},{NaN,0}]`:

```
F3 KNOWN DIVERGENCE (NaN): Go selected [1] with scores [10 4 4 10 +Inf];
  spec selected [0] with scores [NaN NaN NaN NaN NaN]
```

Go's guard turns the NaN distance into `MaxFloat64`, so a finite candidate
wins and `sort.Slice`'s explicit index tie-break still applies. The spec has
no guard: the NaN propagates to every score, `sort.SliceStable` keeps the
original index order, and index 0 is selected. This is the empirical reason
the `¬ isNaN` side conditions on `FloatOrderLaws` are load-bearing and why the
`NoNaNList` hypothesis appears at
[`Refinement/MultiKrum.lean:180`](../proofs/Refinement/MultiKrum.lean#L180).

A second observation (not pinned as a separate test): with two NaN candidates,
`updates = [{0,0},{NaN,0},{NaN,1},{1,1},{2,2}]`, `f = 1`, `m = 3`, Go selected
`[3 0 4]` while the spec selected `[0 1 2]`. Go's `sort.Slice` is unstable and
its comparator returns `false` for NaN scores, so no stable ordering is
guaranteed there; the spec's `sort.SliceStable` preserves index order.

### Resolution summary

| Question | Verdict |
| --- | --- |
| float32 vs Float(double) | Not applicable: Lean `Float` and Go `float64` are both binary64; no float32 path. Verified by the float32-boundary test. |
| Summation order | **Divergent** (F1), 1 ULP at `dim ≥ 5`; can flip the selected index. |
| Sort stability / tie-break | Agree on finite non-NaN inputs (Go's explicit index tie-break = spec's stable insertion sort); **diverge under NaN** (F3). |
| NaN/Inf guard | **Divergent** (F2/F3): Go clamps, spec propagates. |

Open review questions are drafted in
[`docs/REVIEW_QUESTIONS_MULTIKRUM.md`](REVIEW_QUESTIONS_MULTIKRUM.md) (draft
only — no issue has been filed).
