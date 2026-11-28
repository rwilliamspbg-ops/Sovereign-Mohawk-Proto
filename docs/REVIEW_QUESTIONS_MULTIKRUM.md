# Draft: Multi-Krum review questions for external reviewers

> **DRAFT ONLY — no GitHub issue has been filed.** This file is proposed issue
> text for an external-reviewer call; it exists in the repository so the
> questions can be reviewed before anything is posted.
>
> **Proposed label (draft text only): `audit-help-wanted`**

Evidence to read first:
[`docs/REVIEW_PACKET_MULTIKRUM.md`](REVIEW_PACKET_MULTIKRUM.md), which contains
the exact Lean/Go definitions, the parameter mapping, the `FloatOrderLaws`
assumption, the pinned vectors, and three documented divergences (F1–F3) from
the extended differential harness.

---

## Title (draft)

Request for review: Multi-Krum refinement — Float order assumption and three
Go/Lean divergences

## Body (draft)

We are seeking an external reviewer's judgment on the Multi-Krum
specification↔implementation correspondence in
`Sovereign-Mohawk-Proto`. The Lean specification is
`proofs/Specification/System.lean` (`neighborScore`, `multiKrumSelectImpl`,
`multiKrumSelectSafe`, `multiKrumSelectManyImpl`); the refinement module is
`proofs/Refinement/MultiKrum.lean`; the deployed code is
`internal/multikrum.go` (`MultiKrumSelect`, `MultiKrumAggregate`,
`squaredL2`). The full review packet with file:line citations is
`docs/REVIEW_PACKET_MULTIKRUM.md`.

Background: Go's `f` is mapped to Lean's raw `k` by `k = n - f - 2` under the
envelope `n > 2f + 2`, which is machine-checked in
`Refinement.go_neighbors_valid` and `go_neighbors_no_clamp`. The Go↔Lean
correspondence itself is empirical (pinned `#eval` vectors plus a
2000-iteration differential harness), not a machine-checked equality — Lean
cannot invoke Go.

The differential harness (all ordinary Go tests, no new CI gate) was extended
with ties, duplicates, near-equal scores, large magnitudes, float32/float64
boundary values, and non-grid binary64 inputs. It surfaced three divergences
that we have pinned rather than suppressed:

1. **F1 — accumulation order flips a near-tie winner.** `squaredL2`
   (`internal/multikrum.go:120`) accumulates four squared products per
   iteration; `Specification.sqDist` (`System.lean:38`) folds sequentially. At
   dimension ≥ 5 with non-exact binary64 operands the associations differ by
   one ULP. A deterministic n=4, f=0 case (a vector and one of its
   permutations, with two far vectors) makes Go select index 1 and the spec
   transcription select index 0, with valid finite inputs throughout. The
   non-grid characterization saw score divergence in 460/2000 trials.
2. **F2 — NaN/Inf guard.** `squaredL2` clamps a NaN/Inf sum to `MaxFloat64`;
   the spec propagates the IEEE value (`+Inf`, or NaN). Distance-level
   divergence confirmed at `a = [1e200, 1e200]`.
3. **F3 — NaN changes the selected index.** With one NaN gradient component,
   Go selects index 1 (`scores = [10 4 4 10 +Inf]`), while the spec selects
   index 0 (`scores` all NaN). This is why the `¬ isNaN` side conditions in
   `FloatOrderLaws` are load-bearing.

## Questions

1. **Normative accumulation order.** Should the deployed Go `squaredL2` be
   changed to a sequential fold to match the Lean spec, or should the Lean
   `sqDist` definition be updated to the four-way unrolled grouping (and the
   pinned `#eval` vectors regenerated)? Which side is intended to be
   normative for exact reproducibility across implementations? We would
   prefer a decision that keeps the Go hot path fast without making the spec
   unfaithful.

2. **NaN/Inf semantics.** Is the `MaxFloat64` clamp in `squaredL2` a deliberate
   robustness feature that should be formalized as part of the spec, or an
   implementation detail that should be removed so spec and code agree? If it
   stays, should `Specification.sqDist` gain the same guard, and should the
   non-NaN hypotheses on `FloatOrderLaws` be relaxed accordingly?

3. **`FloatOrderLaws` trust boundary.** Is packaging IEEE-754 order laws as an
   explicit structure argument (rather than a global axiom) an acceptable
   review boundary for this project, given Lean core's opaque `floatSpec` and
   the absence of a `LinearOrder Float` instance? Is there a known Mathlib
   route to discharge any of these laws without `native_decide`?

4. **Sort stability under NaN.** Go ranks with `sort.Slice` plus an explicit
   index tie-break; the spec uses a stable insertion sort by score. They agree
   on finite non-NaN scores but not under NaN (F3). Do reviewers consider the
   tie-break rule adequately specified, or should it be stated explicitly as
   an input precondition in both the spec and the Go doc comment?

5. **Pinned-vector coverage.** The correspondence suite has four `m=1`
   vectors and two general-`m` vectors, none with a near-tie at dimension ≥ 5.
   Should the F1 witness be promoted to a pinned `#eval` vector so the
   divergence is caught by the required gate rather than only by the
   differential test? If yes, which side's expected output should be pinned?

6. **Severity / disclosure.** Do you classify F1 and F3 as correctness bugs in
   the deployed selector (they change which gradient is aggregated) or as
   documented model-boundary limitations? Any suggested wording for the
   reviewer-facing scope statement would be welcome.

Reproduce locally:

```sh
CGO_ENABLED=0 go test ./internal/... -count=1
CGO_ENABLED=0 go test ./internal -run 'TestMultiKrum.*Differential' -v -count=1
python3 scripts/ci/check_markdown_links.py
```

Please cite file:line in any finding. We will not post this draft without a
follow-up review of the wording.
