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
list in ascending distance order. There is no NaN/Inf guard. Go's deployed path
is stricter: `MultiKrumSelect` rejects non-finite components and overflowing
distances/sums before ranking (rejection-behaviour section in §2), so the two
sides agree on the finite domain and differ on accepted inputs by design — the
Lean spec is the unguarded reference, not a claim that the deployed selector
accepts non-finite gradients.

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

### `MultiKrumSelect` — [`multikrum.go:31`](../internal/multikrum.go#L31)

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

### `MultiKrumAggregate` — [`multikrum.go:144`](../internal/multikrum.go#L144)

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

### `squaredL2` — [`multikrum.go:170`](../internal/multikrum.go#L170)

```go
func squaredL2(a []float64, b []float64) float64 {
	sum := 0.0
	i := 0
	for ; i+3 < len(a); i += 4 {
		d0 := a[i] - b[i]
		d1 := a[i+1] - b[i+1]
		d2 := a[i+2] - b[i+2]
		d3 := a[i+3] - b[i+3]
		sum += d0*d0 + d1*d1 + d2*d2 + d3*d3      // 4-way grouping
	}
	for ; i < len(a); i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	return sum
}
```

There is **no saturation and no validation** any more: an overflowing sum
returns `+Inf` and a NaN input propagates NaN, so the raw IEEE value is
observable. `MultiKrumSelect` rejects those cases before ranking (see below).
The previous implementation capped non-finite sums at `math.MaxFloat64`; that
clamp was finding F2 and has been removed.

### Rejection behaviour (added 2026-12-15)

`MultiKrumSelect` validates before it builds any distance matrix or score:

- `validateFiniteGradients` rejects any NaN/±Inf component with
  `errNonFiniteGradient`; the message names `gradient i component j is
  <NaN|+Inf|-Inf>`, so no score is ever computed from an IEEE sentinel.
- Every pairwise distance is checked: a non-finite squared distance returns
  `errDistanceOverflow` naming the pair. This also covers finite gradients
  whose *intermediate difference* overflows (e.g. `MaxFloat64 - (-MaxFloat64)`).
- A score-sum overflow is not rejected by itself. The selector records `+Inf`
  and, when at least `m` candidates have a finite score, selects the `m`
  smallest finite scores (the overflowing candidate is provably outside the
  top-m). It returns `errScoreOverflow` naming the first overflowing candidate
  only when fewer than `m` candidates have a finite score, because then any
  valid top-m would include an overflowing candidate whose `+Inf` order is not
  determined. See the reduction subsection below.

All three are fail-closed: on rejection `MultiKrumSelect`/`MultiKrumAggregate`
return nil results and a non-nil error, never a selection built on
`MaxFloat64`/Inf. This is stricter than the Lean spec, which has no guard and
propagates IEEE values ("There is no NaN/Inf guard" above); the Go↔Lean
correspondence is therefore scoped to finite, non-overflowing inputs — exactly
the domain the `FloatOrderLaws` non-NaN side conditions assume. The old
clamping behaviour was a spec deviation (finding F2) and is gone; the old
"NaN batch still selects a finite candidate" behaviour was finding F3 and is
gone too.

### Saturation semantics: when Go rejects vs saturates (added 2026-12-16)

The deployed `MultiKrumSelect` has **no saturation path**. It never clamps a
distance or a score to `math.MaxFloat64`, and it never ranks on an IEEE
sentinel. The word "saturation" here describes only (a) the removed pre-#557
`math.MaxFloat64` clamp in `squaredL2` (finding F2) and (b) the raw IEEE
`+Inf`/`NaN` that `squaredL2` returns before the selector rejects it. The
behavior is fully determined by the input class:

| Input condition | Deployed behavior | Why |
| --- | --- | --- |
| Any NaN or ±Inf component in any gradient | reject `errNonFiniteGradient`, naming gradient/component; nil results | NaN propagates into every pairwise distance; ±Inf dominates all of them; either way the ranking would be decided by sentinels, not by the updates |
| Finite gradients, but some pairwise squared distance is not finite (squared term or intermediate difference overflows float64) | reject `errDistanceOverflow`, naming the pair; nil results | the distance is not representable; capping it would fabricate a finite score for an infinite distance |
| Finite gradients, all pairwise distances finite, at least `m` candidate score sums finite, and some other sum not finite | select the `m` smallest finite scores; the overflowing candidate(s) keep `+Inf` in the returned scores; no error | a `+Inf` score is strictly greater than every finite score, so the overflowing candidate cannot be in the top-m while `m` finite scores exist; ranking on `+Inf` would let sentinels decide the winner, but it cannot here |
| Finite gradients, all pairwise distances finite, but fewer than `m` candidate score sums are finite | reject `errScoreOverflow`, naming the first overflowing candidate; nil results | any valid top-m would include an overflowing candidate; `+Inf` does not order against another `+Inf`, and the exact score is only known to exceed `MaxFloat64`, so the selection is genuinely indeterminate |
| Finite gradients, every pairwise distance finite and every candidate's `k`-nearest score sum finite | score and select exactly as the pre-#557 implementation; the three checks above are no-ops on this domain | the checks test representability only; they do not alter any value or comparison |

**Finite inputs are unaffected** in the precise sense above: whenever the
gradients are finite and every squared distance and every score sum is finite,
`MultiKrumSelect` returns the same selection and the same scores as the
pre-#557 code, bit for bit. The differential suite
(`TestMultiKrumSelect_DifferentialAgainstLeanSpec`, `...TieHeavy`,
`...EdgeRepresentableCasesAgree`, `...FiniteLargeMagnitudesAgree`) and
`TestMultiKrumSelect_LargeButFiniteStillWorks` plus the boundary tests below
pin this. Finite gradients whose distance or score sum actually overflows are
finite inputs but non-representable scores; they are rejected by design
(fail-closed) rather than capped, which is the intended boundary.

**Score-sum overflow reduction (implemented 2026-12-16; supersedes the
residual gap described below).** The score rule is no longer whole-round. The
selector computes every candidate's score, records `+Inf` for any k-nearest sum
that overflows float64, and then applies one rule:

- if at least `m` candidates have a finite score, select the `m` smallest finite
  scores (ties by ascending index). An overflowing candidate's exact score
  exceeds `MaxFloat64`, so its float64 score is `+Inf`, which is strictly
  greater than every finite score; it cannot belong in the top-m while `m`
  finite scores exist. The round proceeds and the returned scores slice keeps
  `+Inf` for those candidates, which is the honest IEEE value of their sum.
- if fewer than `m` candidates have a finite score, reject with
  `errScoreOverflow` and nil results. Any valid top-m would then have to include
  an overflowing candidate, and `+Inf` does not order against another `+Inf`;
  the exact score is only known to exceed `MaxFloat64`, so the selected set is
  genuinely indeterminate. This is fail-closed rejection the reduction cannot
  avoid, not over-rejection.

The rule is arithmetically sound for the selection: it changes the outcome only
where the old whole-round rule rejected a round whose top-m was already
determined by finite scores. All-finite inputs are untouched — with zero `+Inf`
scores the finite subset is all `n` candidates and the comparator is the same
score-then-index order, so selection and scores are bit-identical to the
pre-reduction implementation (pinned by
`TestMultiKrumSelect_AllFiniteBitIdenticalToLegacyRanking`, which compares against
a literal transcription of the old ranking, and by the F1/F2/F3 differential
suite; 5000-iteration differential runs with alternate seeds report
`selectionDivergences=0`).

Corrected and preserved tests:

- `TestMultiKrumSelect_OverflowRejected/score_sum_overflow_with_finite_distances`
  is **corrected, not removed**: the same batch (candidate 0 overflows, 3 finite
  scores, `m=2`) must now select `{2,1}`, with `scores[0] = +Inf`.
- `TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateOverRejects` is
  **renamed** `TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateSelects`
  because its expectation flipped from rejection to selection; both subtests
  (overflow at the last index and at index 0) now assert the selection
  (`{2,1,0}` and `{3,2,4}`), the `+Inf` score, and exact margins showing the
  overflowing candidate is strictly above every finite exact score.
- `TestMultiKrumSelect_BoundaryOverflowThresholdPaired` now expects the
  8e153 batch to select `{2,1,0}` with the outlier at `+Inf` (it used to
  reject); the 7e153 case still selects and the tight scores remain
  bit-identical across the pair, isolating the flip to the outlier's score
  crossing `MaxFloat64`.
- `TestMultiKrumSelect_BoundaryOverflowPotentialWinnerRejects` is **preserved
  as a genuine negative**: `n=7, f=0, m=6` has five tight finite scores and two
  tied `+Inf` outliers, so 5 finite < `m=6` and any top-6 must include one
  outlier whose order is not determined. It must still reject.
- New `TestMultiKrumSelect_ScoreOverflowBelowMFiniteRejects` pins the same
  genuine rejection as a paired boundary: one batch, `m=5` selects the five
  tight candidates, `m=6` rejects, so the rule depends on `m` and not on the
  batch.
- New `TestMultiKrumSelect_ScoreOverflowInNonSelectedCandidateSelects` covers an
  overflowing candidate at a middle index (neither first nor last) with 5 finite
  scores and `m=3`: it selects `{1,3,4}` and reports candidate 2 as `+Inf`.
- New `FuzzMultiKrumSelectReduction` checks the invariant over ~9M executions:
  select exactly the m smallest finite scores when `finite >= m`, reject with
  `errScoreOverflow` and nil results exactly when `finite < m`, never a partial
  result.

Lean correspondence scoping (score overflow). The Lean spec
(`Specification/System.lean`) has no guard: `neighborScore` propagates `+Inf`
and `sortAscByScore` orders `+Inf` last, breaking ties by ascending index. On
the `>= m` finite domain that ordering selects the same set as Go's reduction,
but this is *not* newly machine-checked and no Lean theorem was added, weakened,
or strengthened to claim it. On the `< m` finite domain the spec would still
return an index-based selection by tying `+Inf` scores, while Go rejects; Go is
strictly stricter there, and the Go-to-Lean correspondence is not claimed for
that case. The existing scoping — finite, non-overflowing inputs for the ranking
theorems, and the documented stricter Go preconditions for NaN/+-Inf gradients
and non-finite distances — is unchanged. `errScoreOverflow` therefore names a
genuinely ambiguous round rather than any overflowing candidate.

Scope note: this section covers `MultiKrumSelect`'s ranking/score path.
`MultiKrumAggregate` reuses the same rejection for selection and then accumulates
the selected updates elementwise; an overflow in that separate accumulation is
not part of this saturation contract and is not changed here.

### `accumulateFloat64Unrolled` — [`multikrum.go:223`](../internal/multikrum.go#L223)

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

The listing above is condensed: the pre-ranking validation, the per-distance
overflow check and the per-score overflow check are elided here and specified
in the rejection-behaviour section above. Inline line references in the listing
are from the original layout and have moved with the additions.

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

**The non-NaN side conditions are load-bearing, not cosmetic.** The Go path
now enforces the same scope at runtime: `MultiKrumSelect` rejects any batch
containing a NaN/±Inf component (`errNonFiniteGradient`) rather than scoring
it, so the old F3 artefact — a capped `MaxFloat64` distance letting a finite
candidate win while the spec propagated `NaN` and selected a different index —
cannot occur. The spec transcription still propagates `NaN`, which is recorded
as a precondition gap (Go is strictly stricter), not as a ranking disagreement
on a domain both accept. Any theorem that dropped the `¬ isNaN` hypotheses
would be asserting a total order the runtime does not have; the Lean theorems
remain scoped to finite inputs, and Go now refuses to rank outside that scope.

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
- `specSqDist`, `specNeighborScore` and `specMultiKrumSelectMany` are
  independent Go transcriptions of the Lean definitions (`sqDist`,
  `neighborScore`, `multiKrumSelectManyImpl` in `System.lean`); plus
  `specScores` for per-candidate scores and `exactKrumScores` (exact rational
  arithmetic via `math/big`) for the tie analysis.
- `TestMultiKrumSelect_DifferentialAgainstLeanSpec` and
  `TestMultiKrumSelect_DifferentialTieHeavy` run `*diffIterations` = 2000
  random configurations each (seed `20261118`, overridable with
  `-multikrum-diff-iterations` / `-multikrum-diff-seed`), using an integer grid
  so all distances are exactly representable. The tie-heavy variant uses
  dimension 1 and coordinates `{-1,0,1}`. Both are finite-only by construction;
  non-finite inputs are rejected by Go and are covered separately.
- `TestMultiKrumDifferential_EdgeRepresentableCasesAgree` covers ties,
  duplicates, near-equal *exactly representable* scores, float32-boundary
  values read as doubles, and float64 underflow/large-finite values — all
  require exact agreement of selection **and** score.
- `TestMultiKrumDifferential_NonGridCharacterization` runs 2000 non-exact
  binary64 vectors of dimension 5–8 and reports divergence counts without
  asserting either count (review evidence, not a contract).
- `TestMultiKrumDifferential_F1SummationOrderTieOnly` replaces the old
  `KnownSummationOrderFlip` witness: it proves with exact rationals that the
  F1 pair is an exact tie, bounds both implementations to a few ULPs of the
  exact score, and shows the differing selection is tie-break noise.
  `TestMultiKrumDifferential_F1ExactScoreDifferenceAgrees` is its control:
  when the exact scores genuinely differ, both sides select the strict winner.
- `TestMultiKrumDifferential_F2NoClampRawIEEE` replaces
  `KnownOverflowGuard`: `squaredL2` now returns the raw `+Inf` (matching
  `specSqDist`), and the selector rejects the overflowing pair/candidate with
  `errDistanceOverflow`/`errScoreOverflow` instead of ranking on a cap.
- `TestMultiKrumDifferential_F3NonFiniteRejected` replaces
  `KnownNaNDivergence`: Go rejects the NaN batch (`errNonFiniteGradient`, no
  partial results) while the spec still propagates NaN — a documented
  precondition gap, not a ranking disagreement.
- `internal/multikrum_nonfinite_test.go` holds the rejection/negative-control
  tables: `TestMultiKrumSelect_NonFiniteGradientRejected` (NaN/+-Inf in every
  position, including a candidate that is never selected, with no partial
  results), `TestMultiKrumSelect_OverflowRejected` (pairwise-distance rejection
  plus score-sum cases that select when >= m scores are finite and reject when
  < m are finite), `TestSquaredL2_DoesNotClamp`,
  `TestMultiKrumAggregate_RejectsNonFiniteAndOverflow` (genuine < m rejection
  plus an m=5 control that selects), the positive boundary test
  `TestMultiKrumSelect_LargeButFiniteStillWorks`, the reduction tests
  `TestMultiKrumSelect_ScoreOverflowInNonSelectedCandidateSelects` (middle
  index, 5 finite >= m=3), `TestMultiKrumSelect_ScoreOverflowBelowMFiniteRejects`
  (paired m=5 select / m=6 reject on one batch), and
  `TestMultiKrumSelect_AllFiniteBitIdenticalToLegacyRanking` (bit-identical
  selection and scores against a literal pre-reduction ranking, including 300
  randomized all-finite batches). The #557 boundary tests are now:
  `TestMultiKrumSelect_BoundaryOverflowLastRankedCandidateSelects` (renamed from
  ...OverRejects; selects {2,1,0} and {3,2,4} with the overflowing candidate at
  +Inf and exact margins), `TestMultiKrumSelect_BoundaryOverflowPotentialWinnerRejects`
  (rejection required: 5 finite scores < m=6 with two tied +Inf outliers),
  `TestMultiKrumSelect_BoundaryHugeFiniteLastRankedSelects` (huge finite
  last-ranked score selects), and
  `TestMultiKrumSelect_BoundaryOverflowThresholdPaired` (7e153 selects and
  8e153 now also selects as +Inf, tight scores bit-identical). The test-only
  oracle (`oracleFiniteSelect`) records `+Inf` instead of rejecting and selects
  the `m` smallest finite scores; for inputs with >= m finite scores it matches
  the deployed reduction and is used as an independent check, while for < m
  finite scores it returns `errOracleAmbiguous`, matching the deployed
  rejection. `FuzzMultiKrumSelectReduction` fuzzes the same invariant.

All are ordinary Go tests: no new workflow, no required CI gate. The harness
is non-required in CI by construction.

---

## 7. Findings — divergences, documented not papered over

All numbers below are verbatim output of
`CGO_ENABLED=0 go test ./internal -run 'TestMultiKrum.*Differential' -v -count=1`
(run after 2026-12-15; the F1–F3 witnesses were replaced as described below).

### F1 — Accumulation order reorders an EXACT TIE only (score-level FP difference, not a semantic divergence)

`dimension = 8`, `n = 4`, `f = 0` → `neighbors = 2`, `m = 1`:

```
updates[0] = [1, 1, 1, 1, 0.1, 0.1, 0.1, 0.1]
updates[1] = [1, 0.1, 0.1, 1, 0.1, 1, 1, 0.1]   // permutation of updates[0]
updates[2] = [1000]*8
updates[3] = [2000]*8
```

`updates[0]` and `updates[1]` are permutations of each other, so their exact
squared distances to the far vectors are identical. Exact rational arithmetic
(`math/big`, `exactKrumScores`) confirms the premise:

```
exact scores of 0 and 1 are equal (162080939280643139587031323544096037929/20282409603651670423947251286016)
```

Observed (current behaviour):

```
F1 (tie only): exact scores of 0 and 1 are equal (...); Go selected [1] with scores
  [7.99120728e+06 7.991207279999999e+06], spec selected [0] with scores
  [7.991207279999999e+06 7.99120728e+06]; ULP gap Go-vs-spec = 1
F1: selections differ ([1] vs [0]) on the EXACT tie; each side chose its own
  lower float64 score. This is summation-order noise on a tie, not a semantic
  divergence.
```

Cause: `squaredL2`'s four-way group
(`multikrum.go:128` originally, now in the unrolled loop, `((d0²+d1²)+d2²)+d3²`
per group, groups added to `sum`) associates differently from `sqDist`'s
sequential fold (`System.lean:41`). Because the exact scores are equal, the
flipped index is a tie broken by rounding, not a disagreement about which
candidate is better. `TestMultiKrumDifferential_F1SummationOrderTieOnly` proves
the tie, bounds both sides to ≤ 4 ULPs of the exact score, and checks that
whichever candidate each side picks is an exact minimizer and its own lower
float64 score.

**Control** (`TestMultiKrumDifferential_F1ExactScoreDifferenceAgrees`): moving
one component of `updates[1]` from `0.1` to `0.099` makes the exact scores
genuinely differ (0 = 648323757268687037132832061361164308223/81129638414606681695789005144064
vs 1 = 648323919511819064465142121955277065983/81129638414606681695789005144064),
and both implementations then select index 0. So the F1 flip is confined to
exact ties; the harness does detect a real selection difference when one exists.

The non-grid characterization still records `scoreDivergences=460` out of 2000
trials with `selectionDivergences=0` — consistent with score-level ULP noise
and no selection divergence on inputs with distinct exact scores.

### F2 — RESOLVED BY REJECTION (was: silent `MaxFloat64` cap)

`squaredL2` no longer clamps: it returns the raw IEEE value, so the distance
level now agrees with the spec's `sqDist` (`+Inf` on overflow). `MultiKrumSelect`
rejects the overflowing input instead of ranking on a fabricated finite score:

```
F2: squaredL2=+Inf (MaxFloat64=false), specSqDist=+Inf (IsInf=true)
```

Two rejection paths are pinned:

- pairwise distance not finite (finite gradients whose intermediate difference
  or squared term overflows, e.g. `1.5e154` vs `-1.5e154`):
  `errDistanceOverflow`, naming the pair;
- score-sum overflow with all pairwise distances finite (`{0}, {1e154},
  {1.1e154}, {1.2e154}`, `f=0`, `m=2`): every distance is at most 1.44e308 but
  candidate 0's two-nearest sum is `2.21e308`. Because three scores are finite
  and `m=2`, the reduction selects `{2,1}` and reports `scores[0] = +Inf`
  rather than rejecting; `errScoreOverflow` is pinned for the same condition
  when it is genuine, i.e. only 5 finite scores < `m=6` with two tied `+Inf`
  outliers (`n=7, f=0, m=6`).

The spec still propagates `+Inf` (it has no guard); that is the documented
spec-side behaviour, not a Go ranking disagreement. The reduction does not
weaken F2's no-clamp property: `squaredL2` still returns the raw `+Inf`, and the
selector still refuses to rank whenever the top-m is not determined by finite
scores. The large-but-finite control
(`{0}, {1e150}, {1.1e150}, {1.2e150}`) still scores and selects normally, so
the boundary is overflow, not magnitude.

### F3 — RESOLVED BY REJECTION (was: NaN batch still selects a finite candidate)

`n = 5`, `f = 1` → `neighbors = 2`, `updates = [{0,0},{1,1},{2,2},{3,3},{NaN,0}]`:

```
F3: Go rejects (multi-krum: non-finite gradient component: gradient 4 component 0 is NaN; refusing to score non-finite updates);
  spec transcription selects [0] with scores [NaN NaN NaN NaN NaN] (NaN propagates)
```

Go now returns `errNonFiniteGradient` and nil results before any distance or
score is computed, so the old artefact (a capped `MaxFloat64` distance letting
a finite candidate win) cannot occur. The spec transcription has no guard and
still propagates `NaN`; that is a precondition gap between the strict Go
contract and the unguarded spec, not a ranking disagreement on a domain both
accept. The non-NaN side conditions of `FloatOrderLaws` remain load-bearing and
are now enforced by Go at exactly the scope the Lean theorems assume. The old
second observation (two NaN candidates, unstable `sort.Slice` ordering) no longer
applies: such a batch is rejected wholesale.

### Resolution summary

| Question | Verdict |
| --- | --- |
| float32 vs Float(double) | Not applicable: Lean `Float` and Go `float64` are both binary64; no float32 path. Verified by the float32-boundary test. |
| Summation order | **Benign on exact ties** (F1): 1 ULP at `dim ≥ 5`, and it only reorders an exact tie. No selection divergence on inputs with distinct exact scores (control; non-grid `selectionDivergences=0/2000`). |
| Sort stability / tie-break | Agree on finite inputs (Go's explicit index tie-break = spec's stable insertion sort). NaN no longer reaches ranking: Go rejects, so the old NaN divergence is gone. |
| NaN/Inf guard | **Accepted-input divergence by design**: Go rejects (`errNonFiniteGradient`), spec propagates. Not a ranking disagreement on the shared finite domain; documented as a stricter Go precondition. |
| Overflow guard | `errDistanceOverflow` still rejects any non-finite pairwise distance. For score sums, Go selects the `m` smallest finite scores when >= m scores are finite (matching the spec's `+Inf`-last ordering on that domain, not newly machine-checked) and rejects only when < m are finite, where the spec would tie-break by index and Go refuses — Go is strictly stricter. The old silent `MaxFloat64` cap is gone. |

**Score-sum overflow reduction: implemented; no over-rejection gap remains.**
The whole-round rejection is gone: Go now selects the `m` smallest finite scores
when at least `m` candidates have a finite score and rejects only when fewer
than `m` are finite, the one case where the top-m genuinely requires an ordering
the float64 score cannot express. The corrected pinned controls, the renamed
boundary test, the added paired/fuzz coverage, and the Lean scoping note are in
the reduction subsection above. All-finite inputs remain bit-identical to the
pre-reduction ranking (targeted legacy comparison plus F1-F3), and the
n > 2f+2 precondition and its refinement bridge are untouched. No Lean theorem
was added, weakened, or strengthened.

Open review questions are drafted in
[`docs/REVIEW_QUESTIONS_MULTIKRUM.md`](REVIEW_QUESTIONS_MULTIKRUM.md) (draft
only — no issue has been filed).
