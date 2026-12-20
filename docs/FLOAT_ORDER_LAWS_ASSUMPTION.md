# FloatOrderLaws Assumption Boundary (P2 formal/test-coverage)

**Status:** explicit hypothesis/structure — **not proved, not an axiom**.

This note records the trust boundary for `Refinement.FloatOrderLaws` in
`proofs/Refinement/MultiKrum.lean`, the item the audit listed as
"Lean `FloatOrderLaws` assumed". The assumption is real and load-bearing for
the Multi-Krum refinement; what this note and the CI check do is keep it
explicit, restricted, and un-overstated — not pretend it is a theorem.

## What is assumed

`FloatOrderLaws` is a `structure` (an explicit argument at every use site),
not a global `axiom`. Its laws are restricted to the domain where they are
actually true of IEEE-754 doubles:

* `NonNegFiniteFloat a` means `¬ a.isNaN ∧ 0 ≤ a ∧ a.toBits ≠ 9223372036854775808`.
  It excludes NaN and the negative-zero bit pattern.
* `le_antisymm` requires `NonNegFiniteFloat a` and `NonNegFiniteFloat b`, so
  mutual `≤` is only used to conclude equality on non-negative finite values.
  Without that restriction, `+0.0` and `-0.0` are mutually `≤` but have
  distinct bits and reciprocals `+Inf`/`-Inf`.
* The other laws carry non-NaN side conditions; the top-level theorems take a
  `NonNegFiniteList` hypothesis and recover `NoNaNList` where needed.

The unrestricted law is refuted, not assumed: `SignedZeroFix.old_le_antisymm_refuted`
and the negative-zero control `negZero_not_nonNegFinite` are machine-checked
negative controls (issue #471, fixed in PR #486; the restricted law was applied
in PR #634).

## What is not claimed

* The IEEE-754 order laws themselves are **not proved** in Lean. Lean's opaque
  `Float` comparison has no order axioms, and Mathlib defines no
  `LinearOrder Float`; the laws are a documented trust boundary about real
  hardware/semantic doubles, not a derivation from first principles.
* Matrix row 12 remains
  `empirically_verified_general_m; precondition_envelope_closed` in
  `proofs/status_manifest.json` and in the matrix. It is **not**
  `fully_formalized`; the assumption is not discharged.
* No matrix-cited capstone depends on `FloatOrderLaws` as an axiom. The
  native-decide/axiom trust checks allow only the enumerated negative-control
  and testbed lemmas; the capstones report only
  `propext`/`Classical.choice`/`Quot.sound`.

## Enforcement

`scripts/ci/check_float_order_assumptions.py` fails closed if any of the
following happens:

* `FloatOrderLaws` is declared as an `axiom` instead of a `structure`;
* `le_antisymm` loses its `NonNegFiniteFloat a/b` side conditions;
* `NonNegFiniteFloat` no longer excludes NaN or the negative-zero bit pattern;
* `old_le_antisymm_refuted` or `negZero_not_nonNegFinite` disappears;
* `status_manifest.json` row 12 stops being `empirically_verified_general_m`
  (or becomes `fully_formalized`/axiom), or its basis stops citing
  `Refinement/MultiKrum.lean`;
* the matrix row 12 stops mentioning `FloatOrderLaws`, its empirical status,
  or the shared non-finite vector test.

`tests/scripts/ci/test_check_float_order_assumptions.py` contains positive and
negative fixtures for each boundary (clean pass, axiom, unrestricted
antisymm, missing refutation, row overstated, matrix/vector reference dropped).

CI runs the checker and its tests in the `float-order-assumption-gate` job;
`make verify-formal-proofs` and `make audit-ready-check` also run them.

## Run

```bash
python3 scripts/ci/check_float_order_assumptions.py --repo-root .
python3 -m pytest -q tests/scripts/ci/test_check_float_order_assumptions.py
```

The check is source/status based (no Mathlib/Lean build required), so it runs
in the same CI job as the other Python gates. The Lean build remains the
separate `verify-lean-formalizations` job.