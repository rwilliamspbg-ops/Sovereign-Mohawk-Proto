# Quarantined Lean Files

Files here are **not part of any Lake build target** (`lean_lib` in
`proofs/lakefile.lean` covers only `LeanFormalization/`, `Specification/`,
and `Refinement/` -- this directory is a sibling, deliberately outside all
three). They are not compiled by `lake build`, not checked by CI, and not
referenced by `proofs/FORMAL_TRACEABILITY_MATRIX.md` or any public claim in
`README.md` / the white paper.

They exist here (rather than being deleted outright) because the underlying
topics are legitimate roadmap items. Anyone picking that work up should treat
these files as a discarded draft, not a starting point to import: each has a
specific, documented reason it does not establish what its name claims -- see
the header comment in each file. Rewriting from the actual mathematical
statement is almost certainly less work than debugging what is here.

## Why quarantine is the fix

`proofs/lakefile.lean` declares its `lean_lib` targets with **no explicit
`globs`**, so Lake resolves the default `.submodules` glob through the **root
module's import closure**. A `.lean` file under `LeanFormalization/` that
`proofs/LeanFormalization.lean` does not import therefore has no `.olean` and is
**never type-checked by `lake build` at all** -- it is invisible to the build,
to `validate_formal_traceability.sh`, and to every other gate.

(An earlier revision of this README, and the matrix's "Quarantined Modules"
section, claimed the opposite -- that the default glob "compiles every `.lean`
file under a library's directory regardless of the import graph". That is false
for this Lake version. Verify it by diffing the source list against the `.olean`
list under `proofs/.lake/build/lib/lean/<Lib>/`.)

Quarantining to this directory is still the right move, but for a different
reason than was documented: it makes the file's status *legible* rather than
leaving it as a directory entry that looks like checked, load-bearing code.

## Contents

- **`Theorem2RDP_GaussianRDP.lean`** -- `gaussian_RDP_bound`'s statement
  compares `RenyiDivergence` between two *identical* constant functions
  (`fun _ => (1 : Real)`) rather than real Gaussian likelihoods.
  `GaussianMechanism` is defined as the identity function (`x`), per its own
  comment: "Simplified; in practice this would be `x + sample_from_gaussian(sigma)`."
  The theorem type-checks (when it compiles -- see below) but establishes
  nothing about actual Gaussian mechanisms, contradicting the doc comment's
  claim that it's "used directly in Sovereign Mohawk's accountant."
- **`Theorem2RDP_MomentAccountant.lean`** -- `moment_rdp_equivalence`
  concludes bare `True` (proved `by trivial`) despite a doc comment
  claiming it "shows the two methods are equivalent for privacy
  accounting" -- the `rdp_budget`/`moment_budget` quantities it defines via
  `let` are never actually compared. This is the same vacuous-conclusion
  pattern documented in the traceability matrix's Theorem 3 row (True-stub
  theorems that `lake build` type-checks without proving anything).
- **`AffinePointGroupLaws.lean`** (quarantined 2026-12-13) -- **does not
  compile.** Written for the "#469 track 2" group-law wiring but never imported,
  so never built; an explicit `lake build LeanFormalization.AffinePointGroupLaws`
  produces 10 errors (`dlL` not in scope, positional-vs-named argument mismatch
  on `affineAdd_associative_of_complete`, the wrong associativity hypothesis
  passed to `affineScalarMulImpl_addMul_of_laws`, and `Nat.add_lt_add'` absent at
  this pin). It is un-wired glue that makes the row-26/33/45 group-law gap
  *harder* to see: even repaired it would not close the unconditional group law,
  because the twenty `AffineAssocConditions` residuals are assumed, not
  discharged. See the file header.
- **`DescentInequalityFiltered.lean`** (quarantined 2026-12-13) -- **does not
  compile**: `unterminated comment` at line 123. It is also the only definition
  site of the name `descent_inequality_derived`, which three other artifacts cite
  as living in `DescentInequalityFull.lean` (that module declares
  `descent_inequality_derived_ambient` instead). The roadmap item it sketches --
  restating the ambient descent inequality over the round-`t` history
  sigma-algebra -- is real and is recorded in the file header.

## How they got here

The two `Theorem2RDP_*` files were added to `proofs/LeanFormalization/` in an
earlier phase (referenced in now-archived docs under
`docs/archive/root-cleanup-2026-07/PHASE_3E_*` and `PHASE_3F_*`) but were never
imported by `LeanFormalization.lean` and never added to the traceability matrix.
The two files quarantined on 2026-12-13 arrived the same way. In all four cases
the file sat in a library directory looking like part of the checked
development while never being compiled, and none was reachable from any claim.
See `proofs/FORMAL_TRACEABILITY_MATRIX.md`'s "Quarantined Modules" section.
