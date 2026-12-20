# P2 Formal/Test-Coverage Remediation — Status

This report tracks the four formal/test-coverage items that PR #657 explicitly
did not address (its "Notes" section): Lean `FloatOrderLaws` assumed, non-shared
differential vectors, doc drift, and 2/8 boundary rows lacking Go tests.

## 1. Lean `FloatOrderLaws` assumed — boundary made explicit and enforceable

The assumption itself is **not proved** and is not claimed to be. The work makes
the assumption visible and keeps it from being hidden or overstated:

* `scripts/ci/check_float_order_assumptions.py` — fails closed if
  `FloatOrderLaws` becomes an `axiom`, if `le_antisymm` loses its
  `NonNegFiniteFloat a/b` restriction, if the NaN/negative-zero domain predicate
  is weakened, if `SignedZeroFix.old_le_antisymm_refuted` or
  `negZero_not_nonNegFinite` disappears, if row 12 stops being
  `empirically_verified_general_m` (or becomes `fully_formalized`/axiom), or if
  the matrix row 12 stops referencing the shared vector test.
* `tests/scripts/ci/test_check_float_order_assumptions.py` — six positive/negative
  tests covering each boundary.
* `docs/FLOAT_ORDER_LAWS_ASSUMPTION.md` — what is assumed, what is not claimed,
  and how the trust boundary is enforced.
* CI job `float-order-assumption-gate` plus the `verify-formal-proofs`/
  `audit-ready-check` Makefile targets.

The unrestricted law remains refuted by signed zero/NaN; the restricted law is
the one used by the refinement. Matrix row 12 stays empirical/precondition, not
`fully_formalized`.

## 2. Non-shared differential vectors — shared corpus

Added `test/testdata/multikrum_nonfinite_vectors.json` and
`internal/multikrum_nonfinite_vectors_test.go`:

* non-finite component rejections (NaN/+Inf/−Inf in unselected and would-be-selected
  candidates) with the offending gradient/component;
* pairwise squared-distance overflow (pair identification);
* score-sum overflow with ≥ m finite scores (select the finite top-m, +Inf score
  retained on the overflowing candidate) and the ambiguous < m finite case
  (`errScoreOverflow`);
* large-but-finite and small finite controls;
* an aggregate case that pins the mean of the selected set and outlier filtering.

`TestMultiKrumNonFiniteVectors` runs every case; `..._Coverage` guards that every
category (non-finite, distance overflow, score overflow, select, aggregate) is
represented. The finite cases are the differential surface shared with the Lean
boundary vectors; the non-finite/rejection cases are Go-only domain exclusions
because the Lean spec has no fail-closed guards and is scoped to finite inputs.
Matrix row 12's test column and notes now reference the corpus and the new tests.

## 3. Doc drift — corrected and recorded

* Matrix row 42: stale `internal/krum` path corrected to
  `internal/multikrum.go` (`MultiKrumSelect`); the row's Go column now names the
  new adversarial regression tests.
* Matrix row 16: the Go column now names
  `TestMultiKrumAggregate_MeanOfSelectedSet` in addition to the by-inspection
  `MultiKrumAggregate` reference.
* Matrix row 12: test column/notes updated with the shared corpus, the new
  vector tests, the FloatOrderLaws doc/check, and the Go-only domain-exclusion
  note.
* Audit roadmap X-1 updated to say rows 16/42 remain Lean-by-inspection, but Go
  regression tests now pin the aggregate mean and the separation
  negative/positive controls; the Lean↔Go equality is still empirical, not a
  machine-checked cross-language proof.
* This report and `docs/FLOAT_ORDER_LAWS_ASSUMPTION.md` record the status and
  the remaining open items.

## 4. 2/8 boundary rows lacking Go tests — rows 16 and 42

Added `internal/multikrum_aggregate_test.go` and
`internal/multikrum_adversarial_test.go`:

* `TestMultiKrumAggregate_MeanOfSelectedSet` — the aggregate equals the mean of
  the selected set, uses the same selection as `MultiKrumSelect`, and filters
  the Byzantine outlier (row 16's Go-facing content).
* `TestKrumAdversarialSeparationNegativeControl` — the matrix row 42 witness
  (n=5, f=1, all gradients equal, Far candidate tied at score 0) shows a Far
  candidate can minimize when separation is dropped.
* `TestKrumAdversarialSeparationPositive` — with a genuinely separated Far
  candidate (honest cluster at 0, Far at 100, n=6, f=1), the Far score is
  strictly above every honest score and is not the minimizer.

These are empirical Go regression pins, not Lean theorems; rows 16/42 remain
`measure_theoretic_verified`/`fully_formalized` for their Lean models, and the
Lean↔Go correspondence is still by inspection/empirical, not a
machine-checked cross-language equality.

## Verification

```bash
go test ./internal -run 'TestMultiKrumNonFiniteVectors|TestMultiKrumAggregate_MeanOfSelectedSet|TestKrumAdversarial' -count=1
python3 scripts/ci/check_float_order_assumptions.py --repo-root .
python3 -m pytest -q tests/scripts/ci/test_check_float_order_assumptions.py
python3 -m black --check --config sdk/python/pyproject.toml \
  scripts/ci/check_float_order_assumptions.py \
  tests/scripts/ci/test_check_float_order_assumptions.py
git diff --check
```

All pass locally. The Lean build is not run locally (Mathlib fetch unavailable);
the new FloatOrderLaws gate is source/status based and runs in CI alongside the
Lean `verify-lean-formalizations` job. The P2 PR's full CI matrix is the
authoritative gate; this report does not claim a Lean build of the untouched
Multi-Krum modules beyond the existing CI.

## Remaining open items (not claimed by this PR)

* `FloatOrderLaws` itself remains an explicit assumption (IEEE-754 semantics),
  not a proved theorem. The PR makes the boundary explicit/enforced, not the
  assumption true.
* Rows 16/42 Lean↔Go equality remains empirical; the new tests pin behavior,
  not a machine-checked cross-language proof.
* The audit roadmap's Ed25519 group-law items (P2.1–P2.3) are separate, large
  proof-engineering items and are not addressed here.
* The P2.0 non-finite/overflow fail-closed behavior itself is PR #657; this PR
  adds the shared vectors, tests, and boundary enforcement around it.